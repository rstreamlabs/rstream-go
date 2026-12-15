// See LICENSE file in the project root for license information.

package rundocker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/runmodel"
)

var ErrInventoryUnavailable = errors.New("container inventory unavailable")

func IsPermanentAPIError(err error) bool {
	return errdefs.IsPermissionDenied(err) || errdefs.IsUnauthorized(err) || errdefs.IsInvalidArgument(err) || errdefs.IsNotImplemented(err)
}

type ContextLookup func(name string) (runmodel.ResolvedContext, error)

type Options struct {
	Socket             string
	Network            string
	Watch              bool
	AllowContextLabels bool
}

type Source struct {
	client   *client.Client
	fallback runmodel.ResolvedContext
	lookup   ContextLookup
	options  Options
	logger   *slog.Logger
}

func NewSource(options Options, fallback runmodel.ResolvedContext, lookup ContextLookup, logger *slog.Logger) (*Source, error) {
	if logger == nil {
		logger = slog.Default()
	}
	cli, err := client.New(client.WithHost(options.Socket))
	if err != nil {
		return nil, err
	}
	return &Source{
		client:   cli,
		fallback: fallback,
		lookup:   lookup,
		options:  options,
		logger:   logger,
	}, nil
}

func (s *Source) List(ctx context.Context) ([]runmodel.DesiredTunnel, error) {
	listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	result, err := s.client.ContainerList(listCtx, client.ContainerListOptions{})
	if err != nil {
		if ctx.Err() == nil && !IsPermanentAPIError(err) {
			return nil, fmt.Errorf("%w: %w", ErrInventoryUnavailable, err)
		}
		return nil, err
	}
	// A successful daemon snapshot is authoritative even when a particular
	// container cannot be published. A nil slice above denotes a failed read.
	out := []runmodel.DesiredTunnel{}
	var retryErr error
	for _, c := range result.Items {
		desired, err := s.containerTunnels(c)
		if err != nil {
			if !s.options.Watch {
				return nil, fmt.Errorf("container %q: %w", containerName(c), err)
			}
			s.logger.Warn("Skipping Docker tunnels for container", "container", containerName(c), "error", err)
			if errors.Is(err, runmodel.ErrProjectUnavailable) {
				retryErr = errors.Join(retryErr, err)
			}
			continue
		}
		out = append(out, desired...)
	}
	if s.options.Watch {
		// Container and label names compose a tunnel name. Distinct containers
		// can produce the same name; neither may claim the route.
		counts := make(map[string]int, len(out))
		for _, d := range out {
			counts[d.Name]++
			if counts[d.Name] == 2 {
				s.logger.Warn("Skipping ambiguous Docker tunnel name", "tunnel", d.Name)
			}
		}
		if len(counts) < len(out) {
			out = slices.DeleteFunc(out, func(d runmodel.DesiredTunnel) bool { return counts[d.Name] > 1 })
		}
	}
	s.logger.Info("Docker configuration loaded", "tunnels", len(out))
	return out, retryErr
}

func (s *Source) containerTunnels(c container.Summary) ([]runmodel.DesiredTunnel, error) {
	labelled := false
	for key := range c.Labels {
		if strings.HasPrefix(key, "rstream.tunnel.") {
			labelled = true
			break
		}
	}
	if !labelled {
		return nil, nil
	}
	info := ContainerInfo{ID: c.ID, Name: containerName(c), Labels: c.Labels, Networks: containerNetworks(c)}
	ctxResolved := s.fallback
	if labelCtx := strings.TrimSpace(c.Labels["rstream.context"]); labelCtx != "" {
		if !s.options.AllowContextLabels {
			return nil, errors.New("uses rstream.context but Docker context labels are disabled")
		}
		if s.lookup == nil {
			return nil, errors.New("requires context lookup")
		}
		resolved, err := s.lookup(labelCtx)
		if err != nil {
			return nil, err
		}
		ctxResolved = resolved
	} else if strings.TrimSpace(ctxResolved.Engine) == "" || !ctxResolved.HasAuthentication() {
		return nil, errors.New("requires a default context")
	}
	return ParseDesiredTunnels(info, s.options.Network, ctxResolved)
}

func (s *Source) Watch(ctx context.Context) (<-chan error, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	// Bound the subscription handshake while leaving a healthy event stream open.
	timer := time.AfterFunc(30*time.Second, cancel)
	result := s.client.Events(streamCtx, client.EventsListOptions{Filters: make(client.Filters).Add("type", "container", "network")})
	timer.Stop()
	out := make(chan error, 1)
	go func() {
		defer close(out)
		refresh := time.NewTicker(time.Minute)
		defer refresh.Stop()
		defer func() {
			cancel()
			for range result.Err {
			}
		}()
		for {
			select {
			case <-ctx.Done():
				return
			case err := <-result.Err:
				if err != nil {
					select {
					case out <- err:
					case <-ctx.Done():
					}
				}
				return
			case msg, ok := <-result.Messages:
				if !ok {
					return
				}
				if !shouldTriggerDockerEvent(msg) {
					continue
				}
			case <-refresh.C:
				// Recover changes missed by an otherwise healthy event stream.
			}
			// One pending inventory read covers all preceding changes.
			select {
			case out <- nil:
			default:
			}
		}
	}()
	return out, nil
}

func (s *Source) Close() error {
	if s == nil || s.client == nil {
		return nil
	}
	return s.client.Close()
}

func containerName(c container.Summary) string {
	if len(c.Names) > 0 {
		name := strings.TrimPrefix(c.Names[0], "/")
		if name != "" {
			return name
		}
	}
	if c.ID != "" {
		if len(c.ID) > 12 {
			return c.ID[:12]
		}
		return c.ID
	}
	return "unknown"
}

func containerNetworks(c container.Summary) map[string]string {
	if c.NetworkSettings == nil || c.NetworkSettings.Networks == nil {
		return nil
	}
	out := make(map[string]string, len(c.NetworkSettings.Networks))
	for name, settings := range c.NetworkSettings.Networks {
		if settings == nil {
			continue
		}
		if settings.IPAddress.IsValid() {
			out[name] = settings.IPAddress.String()
		} else if settings.GlobalIPv6Address.IsValid() {
			out[name] = settings.GlobalIPv6Address.String()
		}
	}
	return out
}

func shouldTriggerDockerEvent(msg events.Message) bool {
	if msg.Type == "network" {
		return msg.Action == "connect" || msg.Action == "disconnect"
	}
	if msg.Type != "container" {
		return false
	}
	switch msg.Action {
	case "start", "stop", "die", "destroy", "rename", "update", "create", "pause", "unpause":
		return true
	default:
		return false
	}
}
