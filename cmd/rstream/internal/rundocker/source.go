// See LICENSE file in the project root for license information.

package rundocker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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

type Source struct {
	client             *client.Client
	fallback           runmodel.ResolvedContext
	lookup             ContextLookup
	network            string
	logger             *slog.Logger
	allowContextLabels bool
}

func NewSource(socket, network string, fallback runmodel.ResolvedContext, lookup ContextLookup, allowContextLabels bool, logger *slog.Logger) (*Source, error) {
	if logger == nil {
		logger = slog.Default()
	}
	cli, err := client.New(client.WithHost(socket))
	if err != nil {
		return nil, err
	}
	return &Source{
		client:             cli,
		fallback:           fallback,
		lookup:             lookup,
		network:            network,
		logger:             logger,
		allowContextLabels: allowContextLabels,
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
	out := []runmodel.DesiredTunnel{}
	for _, c := range result.Items {
		info := ContainerInfo{
			ID:       c.ID,
			Name:     containerName(c),
			Labels:   c.Labels,
			Networks: containerNetworks(c),
		}
		ctxResolved := s.fallback
		if labelCtx := strings.TrimSpace(info.Labels["rstream.context"]); labelCtx != "" {
			if !s.allowContextLabels {
				return nil, fmt.Errorf("container %q uses rstream.context but Docker context labels are disabled", info.Name)
			}
			if s.lookup == nil {
				return nil, fmt.Errorf("container %q requires context lookup", info.Name)
			}
			resolved, err := s.lookup(labelCtx)
			if err != nil {
				return nil, fmt.Errorf("container %q: %w", info.Name, err)
			}
			ctxResolved = resolved
		} else {
			if strings.TrimSpace(ctxResolved.Engine) == "" || !ctxResolved.HasAuthentication() {
				return nil, fmt.Errorf("container %q requires a default context", info.Name)
			}
		}
		desired, err := ParseDesiredTunnels(info, s.network, ctxResolved)
		if err != nil {
			return nil, fmt.Errorf("container %q: %w", info.Name, err)
		}
		out = append(out, desired...)
	}
	s.logger.Info("Docker configuration loaded", "tunnels", len(out))
	return out, nil
}

func (s *Source) Watch(ctx context.Context) (<-chan error, error) {
	streamCtx, cancel := context.WithCancel(ctx)
	// Bound the subscription handshake while leaving a healthy event stream open.
	timer := time.AfterFunc(30*time.Second, cancel)
	result := s.client.Events(streamCtx, client.EventsListOptions{Filters: make(client.Filters).Add("type", "container")})
	timer.Stop()
	out := make(chan error, 1)
	go func() {
		defer close(out)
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
				if shouldTriggerDockerEvent(msg) {
					select {
					case out <- nil:
					default:
					}
				}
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
	if msg.Type != "container" {
		return false
	}
	if msg.Action == "" {
		return false
	}
	switch msg.Action {
	case "start", "stop", "die", "destroy", "rename", "update", "create", "connect", "disconnect", "pause", "unpause":
		return true
	default:
		return false
	}
}
