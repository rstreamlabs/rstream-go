// See LICENSE file in the project root for license information.

package cmd

import (
	"context"
	"errors"
	"fmt"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/rundocker"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/reconciler"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/runmodel"
	"github.com/rstreamlabs/rstream-go/config"
)

func TestRunLoopDoesNotStartDesiredStateAfterCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	starter := &runLoopStarter{}
	recon := reconciler.New(ctx, starter, nil)
	defer recon.Stop()
	source := &runLoopSource{listFunc: func(context.Context) ([]runmodel.DesiredTunnel, error) {
		cancel()
		return []runmodel.DesiredTunnel{{Name: "api", Forward: runmodel.ForwardTarget{Host: "127.0.0.1", Port: "8080"}}}, nil
	}}
	err := runLoop(ctx, source, recon, false, slog.Default())
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("runLoop() error = %v, want context.Canceled", err)
	}
	if got := starter.startCount("api"); got != 0 {
		t.Fatalf("started tunnels = %d, want 0 after cancellation", got)
	}
}

func TestRunLoopPropagatesListAndReconcileErrorsOutsideWatchMode(t *testing.T) {
	listErr := errors.New("list failed")
	ctx := context.Background()
	starter := &runLoopStarter{}
	recon := reconciler.New(ctx, starter, nil)
	source := &runLoopSource{listFunc: func(context.Context) ([]runmodel.DesiredTunnel, error) {
		return nil, listErr
	}}
	if err := runLoop(ctx, source, recon, false, slog.Default()); !errors.Is(err, listErr) {
		t.Fatalf("runLoop(list error) = %v, want %v", err, listErr)
	}
	source = &runLoopSource{listFunc: func(context.Context) ([]runmodel.DesiredTunnel, error) {
		return []runmodel.DesiredTunnel{{Forward: runmodel.ForwardTarget{Host: "127.0.0.1", Port: "8080"}}}, nil
	}}
	if err := runLoop(ctx, source, recon, false, slog.Default()); err == nil || !strings.Contains(err.Error(), "tunnel name is required") {
		t.Fatalf("runLoop(invalid desired) = %v, want tunnel name error", err)
	}
}

func TestRunLoopRetriesDockerInventoryWithoutEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		starter := &runLoopStarter{}
		recon := reconciler.New(ctx, starter, nil)
		defer recon.Stop()
		events := make(chan error)
		calls := 0
		source := &runLoopSource{
			listFunc: func(context.Context) ([]runmodel.DesiredTunnel, error) {
				calls++
				if calls == 1 {
					return nil, fmt.Errorf("%w: temporary failure", rundocker.ErrInventoryUnavailable)
				}
				return []runmodel.DesiredTunnel{{Name: "web"}}, nil
			},
			watchFunc: func(ctx context.Context) (<-chan error, error) {
				go func() { <-ctx.Done(); close(events) }()
				return events, nil
			},
		}
		ended := make(chan error, 1)
		go func() { ended <- runLoop(ctx, source, recon, true, slog.Default()) }()
		time.Sleep(2 * time.Minute)
		synctest.Wait()
		if calls != 2 || starter.startCount("web") != 1 {
			t.Errorf("list calls=%d, starts=%d", calls, starter.startCount("web"))
		}
		cancel()
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
	})
}

func TestRunLoopRelistsAfterWatchStreamEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		starter := &runLoopStarter{}
		recon := reconciler.New(ctx, starter, nil)
		defer recon.Stop()
		watches := 0
		source := &runLoopSource{
			listFunc: func(context.Context) ([]runmodel.DesiredTunnel, error) {
				tunnels := []runmodel.DesiredTunnel{{Name: "original"}}
				if watches == 2 {
					tunnels = append(tunnels, runmodel.DesiredTunnel{Name: "added-while-disconnected"})
				}
				return tunnels, nil
			},
			watchFunc: func(ctx context.Context) (<-chan error, error) {
				watches++
				events := make(chan error)
				if watches == 1 {
					close(events)
				} else {
					go func() { <-ctx.Done(); close(events) }()
				}
				return events, nil
			},
		}
		done := make(chan error, 1)
		go func() { done <- runLoop(ctx, source, recon, true, slog.Default()) }()
		time.Sleep(time.Minute)
		synctest.Wait()
		if watches != 2 || starter.startCount("original") != 1 || starter.startCount("added-while-disconnected") != 1 {
			t.Errorf("watches=%d, starts=%v", watches, starter.starts)
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}

func TestRunLoopWatchErrorIsReturned(t *testing.T) {
	watchErr := errors.New("watch failed")
	ctx := context.Background()
	starter := &runLoopStarter{}
	recon := reconciler.New(ctx, starter, nil)
	source := &runLoopSource{
		listFunc: func(context.Context) ([]runmodel.DesiredTunnel, error) {
			return []runmodel.DesiredTunnel{{Name: "api", Forward: runmodel.ForwardTarget{Host: "127.0.0.1", Port: "8080"}}}, nil
		},
		watchFunc: func(context.Context) (<-chan error, error) {
			return nil, watchErr
		},
	}
	if err := runLoop(ctx, source, recon, true, slog.Default()); !errors.Is(err, watchErr) {
		t.Fatalf("runLoop(watch error) = %v, want %v", err, watchErr)
	}
}

func TestResolveNamedContextRequiresEngineAndToken(t *testing.T) {
	command := runtimeFlagsCommand(t)
	mustSetFlag(t, command, "api-url", "https://api.example.com")
	cfg := config.Config{Contexts: []config.Context{{Name: "prod", APIURL: "https://api.example.com", Engine: "engine.example.com:443"}}}
	resolved, err := resolveNamedContext(cfg, config.EnvSettings{Token: "env-token"}, command, "prod")
	if err != nil {
		t.Fatalf("resolveNamedContext() error = %v", err)
	}
	if resolved.Engine != "engine.example.com:443" || resolved.Token != "env-token" {
		t.Fatalf("unexpected resolved context: %#v", resolved)
	}
	if _, err := resolveNamedContext(cfg, config.EnvSettings{}, command, "prod"); err == nil || !strings.Contains(err.Error(), "authentication is required") {
		t.Fatalf("resolveNamedContext(missing auth) = %v, want auth error", err)
	}
}

type runLoopSource struct {
	listFunc  func(context.Context) ([]runmodel.DesiredTunnel, error)
	watchFunc func(context.Context) (<-chan error, error)
}

func (s *runLoopSource) List(ctx context.Context) ([]runmodel.DesiredTunnel, error) {
	if s.listFunc == nil {
		return nil, nil
	}
	return s.listFunc(ctx)
}

func (s *runLoopSource) Watch(ctx context.Context) (<-chan error, error) {
	if s.watchFunc == nil {
		return nil, errors.New("watch not configured")
	}
	return s.watchFunc(ctx)
}

type runLoopStarter struct {
	mu     sync.Mutex
	starts map[string]int
}

func (s *runLoopStarter) Start(ctx context.Context, desired runmodel.DesiredTunnel) (runmodel.Handle, error) {
	_ = ctx
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.starts == nil {
		s.starts = make(map[string]int)
	}
	s.starts[desired.Name]++
	return runLoopHandle{}, nil
}

func (s *runLoopStarter) startCount(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starts[name]
}

type runLoopHandle struct{}

func (runLoopHandle) Stop() error {
	return nil
}
