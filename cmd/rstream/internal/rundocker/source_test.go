// See LICENSE file in the project root for license information.

package rundocker

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/api/types/network"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/runmodel"
)

func TestDockerSourceAcceptsMTLSWithoutToken(t *testing.T) {
	identity := &tls.Config{GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &tls.Certificate{}, nil }}
	resolved := runmodel.ResolvedContext{Engine: "engine.example:443", TLSClientConfig: identity, CredentialID: "pin"}
	for _, named := range []bool{false, true} {
		labels := map[string]string{"rstream.tunnel.web.forward": "8080"}
		if named {
			labels["rstream.context"] = "device"
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("API-Version", "1.48")
			if strings.HasSuffix(r.URL.Path, "/_ping") {
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode([]container.Summary{{ID: "fixture", Names: []string{"/fixture"}, Labels: labels, NetworkSettings: &container.NetworkSettingsSummary{Networks: map[string]*network.EndpointSettings{"default": {IPAddress: netip.MustParseAddr("10.0.0.2")}}}}})
		}))
		t.Cleanup(server.Close)
		source, err := NewSource(Options{Socket: "tcp://" + server.Listener.Addr().String(), AllowContextLabels: true}, resolved, func(string) (runmodel.ResolvedContext, error) { return resolved, nil }, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = source.Close() })
		desired, err := source.List(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if len(desired) != 1 || desired[0].Context.TLSClientConfig != identity || desired[0].Context.Token != "" || desired[0].Context.CredentialID != "pin" {
			t.Fatal("Docker discovery did not preserve its selected mTLS identity")
		}
	}
}

func TestContainerNameFallbacks(t *testing.T) {
	if got := containerName(container.Summary{Names: []string{"/web"}}); got != "web" {
		t.Fatalf("containerName(name) = %q, want web", got)
	}
	longID := strings.Repeat("a", 64)
	if got := containerName(container.Summary{Names: []string{"/"}, ID: longID}); got != longID[:12] {
		t.Fatalf("containerName(long id) = %q, want %q", got, longID[:12])
	}
	if got := containerName(container.Summary{ID: "short"}); got != "short" {
		t.Fatalf("containerName(short id) = %q, want short", got)
	}
	if got := containerName(container.Summary{}); got != "unknown" {
		t.Fatalf("containerName(empty) = %q, want unknown", got)
	}
}

func TestContainerNetworksSkipsNilEndpointSettings(t *testing.T) {
	if got := containerNetworks(container.Summary{}); got != nil {
		t.Fatalf("containerNetworks(empty) = %#v, want nil", got)
	}
	networks := containerNetworks(container.Summary{NetworkSettings: &container.NetworkSettingsSummary{Networks: map[string]*network.EndpointSettings{
		"backend": &network.EndpointSettings{IPAddress: netip.MustParseAddr("10.0.0.2")},
		"broken":  nil,
	}}})
	if len(networks) != 1 || networks["backend"] != "10.0.0.2" {
		t.Fatalf("unexpected networks: %#v", networks)
	}
}

func TestShouldTriggerDockerEventFiltersContainerLifecycle(t *testing.T) {
	cases := []struct {
		name string
		msg  events.Message
		want bool
	}{
		{name: "start", msg: events.Message{Type: "container", Action: "start"}, want: true},
		{name: "connect", msg: events.Message{Type: "network", Action: "disconnect"}, want: true},
		{name: "image ignored", msg: events.Message{Type: "image", Action: "start"}, want: false},
		{name: "empty action ignored", msg: events.Message{Type: "container"}, want: false},
		{name: "exec ignored", msg: events.Message{Type: "container", Action: "exec_create"}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldTriggerDockerEvent(tc.msg); got != tc.want {
				t.Fatalf("shouldTriggerDockerEvent() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestContainerNetworksPreservesIPv6OnlyEndpoints(t *testing.T) {
	networks := containerNetworks(container.Summary{NetworkSettings: &container.NetworkSettingsSummary{Networks: map[string]*network.EndpointSettings{
		"v6":   {GlobalIPv6Address: netip.MustParseAddr("2001:db8::1")},
		"dual": {IPAddress: netip.MustParseAddr("192.0.2.1"), GlobalIPv6Address: netip.MustParseAddr("2001:db8::2")},
	}}})
	if networks["v6"] != "2001:db8::1" || networks["dual"] != "192.0.2.1" {
		t.Fatalf("unexpected network selection: %#v", networks)
	}
}

func TestDockerAPIDisconnectionAndInventoryClassification(t *testing.T) {
	var listStatus atomic.Int32
	var subscriptions atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("API-Version", "1.48")
		switch {
		case strings.HasSuffix(r.URL.Path, "/_ping"):
		case strings.HasSuffix(r.URL.Path, "/containers/json"):
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(int(listStatus.Load()))
			_, _ = io.WriteString(w, `{"message":"fixture"}`)
		case strings.HasSuffix(r.URL.Path, "/events"):
			w.Header().Set("Content-Type", "application/x-ndjson")
			_, _ = io.WriteString(w, `{"Type":"container","Action":"start"}`+"\n")
			w.(http.Flusher).Flush()
			if subscriptions.Add(1) > 1 {
				<-r.Context().Done()
			}
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	source, err := NewSource(Options{Socket: "tcp://" + server.Listener.Addr().String()}, runmodel.ResolvedContext{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	for _, status := range []int{503, 403} {
		listStatus.Store(int32(status))
		_, err := source.List(t.Context())
		if errors.Is(err, ErrInventoryUnavailable) != (status == 503) || IsPermanentAPIError(err) != (status == 403) {
			t.Fatalf("list status=%d, err=%v", status, err)
		}
	}
	for attempt := 1; attempt <= 2; attempt++ {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		changes, err := source.Watch(ctx)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		select {
		case err, ok := <-changes:
			if !ok || err != nil {
				cancel()
				t.Fatalf("expected lifecycle event, got %v", err)
			}
		case <-ctx.Done():
			cancel()
			t.Fatal("event stream stalled")
		}
		if attempt == 1 {
			if err = <-changes; !errors.Is(err, io.EOF) {
				cancel()
				t.Fatalf("expected end of stream, got %v", err)
			}
		}
		cancel()
		for range changes {
		}
	}
}

func TestWatchListsPublishablePeersDuringContainerErrors(t *testing.T) {
	good := container.Summary{
		ID: "working", Labels: map[string]string{"rstream.tunnel.web.forward": "8080"},
		NetworkSettings: &container.NetworkSettingsSummary{Networks: map[string]*network.EndpointSettings{
			"bridge": {IPAddress: netip.MustParseAddr("10.0.0.1")},
		}},
	}
	other := func(id string, labels map[string]string) container.Summary {
		return container.Summary{ID: id, Labels: labels, NetworkSettings: good.NetworkSettings}
	}
	for _, tc := range []struct {
		name          string
		peer          container.Summary
		lookupErr     error
		allowContexts bool
		wantLookup    int
		wantStrictErr bool
	}{
		{"detached", container.Summary{ID: "detached", Labels: good.Labels}, nil, false, 0, true},
		{"invalid labels", other("invalid", map[string]string{"rstream.tunnel.web.forward": "invalid"}), nil, false, 0, true},
		{"irrelevant container", other("unrelated", map[string]string{"rstream.context": "other"}), nil, false, 0, false},
		{"disabled context", other("denied", map[string]string{"rstream.context": "other", "rstream.tunnel.web.forward": "8080"}), nil, false, 0, true},
		{"unknown context", other("unknown", map[string]string{"rstream.context": "other", "rstream.tunnel.web.forward": "8080"}), errors.New("unknown context"), true, 1, true},
		{"temporary project failure", other("pending", map[string]string{"rstream.context": "other", "rstream.tunnel.web.forward": "8080"}), runmodel.ErrProjectUnavailable, true, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("API-Version", "1.48")
				if strings.HasSuffix(r.URL.Path, "/_ping") {
					return
				}
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode([]container.Summary{tc.peer, good}); err != nil {
					t.Error(err)
				}
			}))
			defer server.Close()
			for _, watch := range []bool{false, true} {
				calls := 0
				lookup := func(string) (runmodel.ResolvedContext, error) {
					calls++
					return runmodel.ResolvedContext{}, tc.lookupErr
				}
				source, err := NewSource(Options{Socket: "tcp://" + server.Listener.Addr().String(), Watch: watch, AllowContextLabels: tc.allowContexts}, runmodel.ResolvedContext{Engine: "test:443", Token: "fixture"}, lookup, nil)
				if err != nil {
					t.Fatal(err)
				}
				desired, err := source.List(t.Context())
				if closeErr := source.Close(); closeErr != nil {
					t.Fatal(closeErr)
				}
				if calls != tc.wantLookup {
					t.Fatalf("watch=%t: lookups=%d", watch, calls)
				}
				if !watch && tc.wantStrictErr {
					if err == nil || desired != nil {
						t.Fatalf("one-shot returned an applicable inventory on error: %v", err)
					}
					continue
				}
				if (err != nil && !errors.Is(err, runmodel.ErrProjectUnavailable)) || errors.Is(err, runmodel.ErrProjectUnavailable) != errors.Is(tc.lookupErr, runmodel.ErrProjectUnavailable) || len(desired) != 1 || desired[0].Name != "working-web" {
					t.Fatalf("watch=%t: expected only the working tunnel, count=%d error=%v", watch, len(desired), err)
				}
			}
		})
	}
}

func TestWatchIsolatesAmbiguousDockerTunnelNames(t *testing.T) {
	workload := func(name, tunnel string) container.Summary {
		return container.Summary{
			Names: []string{"/" + name}, Labels: map[string]string{"rstream.tunnel." + tunnel + ".forward": "8080"},
			NetworkSettings: &container.NetworkSettingsSummary{Networks: map[string]*network.EndpointSettings{"bridge": {IPAddress: netip.MustParseAddr("10.0.0.1")}}},
		}
	}
	var collision atomic.Bool
	collision.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("API-Version", "1.48")
		if strings.HasSuffix(r.URL.Path, "/_ping") {
			return
		}
		w.Header().Set("Content-Type", "application/json")
		items := []container.Summary{workload("app", "blue-web"), workload("peer", "web")}
		if collision.Load() {
			items = append(items, workload("app-blue", "web"))
		}
		if err := json.NewEncoder(w).Encode(items); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	src, err := NewSource(Options{Socket: "tcp://" + server.Listener.Addr().String(), Watch: true}, runmodel.ResolvedContext{Engine: "test:443", Token: "fixture"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	desired, err := src.List(t.Context())
	if err != nil || len(desired) != 1 || desired[0].Name != "peer-web" {
		t.Fatalf("ambiguous inventory: count=%d err=%v", len(desired), err)
	}
	collision.Store(false)
	desired, err = src.List(t.Context())
	if err != nil || len(desired) != 2 || desired[0].Name != "app-blue-web" || desired[1].Name != "peer-web" {
		t.Fatalf("resolved inventory: count=%d err=%v", len(desired), err)
	}
}
