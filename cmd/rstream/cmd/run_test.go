// See LICENSE file in the project root for license information.

package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/reconciler"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/runapply"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/rundocker"
	"github.com/rstreamlabs/rstream-go/cmd/rstream/internal/runmodel"
	"github.com/rstreamlabs/rstream-go/config"
	"github.com/rstreamlabs/rstream-go/controlplane"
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
	stops  map[string]int
}

func (s *runLoopStarter) Start(ctx context.Context, desired runmodel.DesiredTunnel) (runmodel.Handle, error) {
	_ = ctx
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.starts == nil {
		s.starts = make(map[string]int)
		s.stops = make(map[string]int)
	}
	s.starts[desired.Name]++
	return runLoopHandle(func() error {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.stops[desired.Name]++
		return nil
	}), nil
}

func (s *runLoopStarter) startCount(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starts[name]
}

func (s *runLoopStarter) activeCount(name string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starts[name] - s.stops[name]
}

type runLoopHandle func() error

func (stop runLoopHandle) Stop() error { return stop() }

func TestDockerEventsRespectInventoryBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		events := make(chan error, 32)
		for range cap(events) {
			events <- nil
		}
		var calls atomic.Int32
		var available atomic.Bool
		done := make(chan error, 1)
		go func() {
			done <- applyWatchedState(ctx, events, slog.Default(), func() error {
				calls.Add(1)
				if !available.Load() {
					return rundocker.ErrInventoryUnavailable
				}
				return nil
			})
		}()
		synctest.Wait()
		if got := calls.Load(); got != 1 {
			t.Errorf("inventory was listed %d times before the first retry", got)
		}
		available.Store(true)
		time.Sleep(40 * time.Second)
		synctest.Wait()
		if got := calls.Load(); got != 2 {
			t.Errorf("inventory calls after recovery = %d, want 2", got)
		}
		events <- nil
		synctest.Wait()
		if got := calls.Load(); got != 3 {
			t.Errorf("inventory calls after a healthy change = %d, want 3", got)
		}
		close(events)
		if err := <-done; !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
	})
}

func TestWatchedApplyRecoversRegionalProjectLookup(t *testing.T) {
	clearRstreamTestEnv(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = io.WriteString(w, `{"endpoint":"project","routing":"global","regionalEndpoints":[{"provider":"aws","region":"eu-west-3","domain":"eu.test","enginePort":443}]}`)
	}))
	defer server.Close()
	cfg := config.Config{Contexts: []config.Context{{Name: "prod", Engine: "project.global.test:443", APIURL: server.URL, ProjectEndpoint: "project", Region: "eu-west-3"}}}
	command := runtimeFlagsCommand(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	command.SetContext(ctx)
	path := filepath.Join(t.TempDir(), "tunnels.yaml")
	if err := os.WriteFile(path, []byte("version: 1\ntunnels:\n  - name: web\n    context: prod\n    forward: '8080'\n    tunnel:\n      publish: true\ncontexts:\n  prod:\n    external: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	source := runapply.NewSource(path, runmodel.ResolvedContext{}, func(name string) (runmodel.ResolvedContext, error) {
		res, err := resolveNamedContext(cfg, config.EnvSettings{Token: "test-token"}, command, name)
		return runmodel.ResolvedContext{Name: name, Engine: res.Engine, Token: res.Token}, err
	}, nil)
	events := make(chan error)
	err := applyWatchedState(ctx, events, slog.Default(), func() error {
		desired, err := source.List(ctx)
		if err != nil {
			t.Logf("list: %v", err)
			return err
		}
		if len(desired) != 1 || desired[0].Context.Engine != "project.eu.test:443" {
			t.Fatal("expected one tunnel on the resolved regional engine")
		}
		close(events)
		return nil
	})
	if !errors.Is(err, io.EOF) || calls.Load() != 2 {
		t.Fatalf("watch returned %v after %d project lookups", err, calls.Load())
	}
}

func TestDockerDefaultContextRetryPolicy(t *testing.T) {
	for _, tc := range []struct {
		name     string
		watch    bool
		failure  error
		attempts int
	}{
		{"unavailable", true, &controlplane.APIError{StatusCode: 503, Err: errors.New("outage")}, 2},
		{"rate limited", true, &controlplane.APIError{StatusCode: 429, Err: errors.New("slow down")}, 2},
		{"attempt deadline", true, context.DeadlineExceeded, 2},
		{"attempt canceled with active owner", true, context.Canceled, 2},
		{"not watching", false, context.DeadlineExceeded, 1},
		{"forbidden", true, &controlplane.APIError{StatusCode: 403, Err: errors.New("denied")}, 1},
		{"invalid config", true, errors.New("invalid"), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				res, err := resolveDockerDefaultContext(t.Context(), "prod", func(string) (runmodel.ResolvedContext, error) {
					calls++
					if calls == 1 {
						return runmodel.ResolvedContext{}, runProjectLookupError(tc.failure)
					}
					return runmodel.ResolvedContext{Name: "prod"}, nil
				}, tc.watch, slog.Default())
				if calls != tc.attempts {
					t.Fatalf("calls = %d, want %d", calls, tc.attempts)
				}
				if tc.attempts == 1 && !errors.Is(err, tc.failure) {
					t.Fatalf("error = %v, want %v", err, tc.failure)
				}
				if tc.attempts == 2 && (err != nil || res.Name != "prod") {
					t.Fatalf("retry returned %q, %v", res.Name, err)
				}
			})
		})
	}
}

func TestDockerDefaultContextCancellationInterruptsBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan error, 1)
		var calls atomic.Int32
		go func() {
			_, err := resolveDockerDefaultContext(ctx, "prod", func(string) (runmodel.ResolvedContext, error) {
				calls.Add(1)
				return runmodel.ResolvedContext{}, runProjectLookupError(context.DeadlineExceeded)
			}, true, slog.Default())
			done <- err
		}()
		synctest.Wait()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) || calls.Load() != 1 {
			t.Fatalf("canceled lookup returned %v after %d calls", err, calls.Load())
		}
	})
}

func TestInventoryBackoffInterruptsOnWatchTermination(t *testing.T) {
	for _, event := range []string{"closed", "failed", "canceled"} {
		t.Run(event, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				events := make(chan error, 1)
				var calls atomic.Int32
				done := make(chan error, 1)
				go func() {
					done <- applyWatchedState(ctx, events, slog.Default(), func() error {
						calls.Add(1)
						return rundocker.ErrInventoryUnavailable
					})
				}()
				synctest.Wait()
				var want error
				start := time.Now()
				switch event {
				case "closed":
					close(events)
					want = io.EOF
				case "failed":
					want = errors.New("watch failed")
					events <- want
				case "canceled":
					cancel()
					want = context.Canceled
				}
				if err := <-done; !errors.Is(err, want) || calls.Load() != 1 || time.Since(start) != 0 {
					t.Fatalf("watch returned %v after %v and %d inventories", err, time.Since(start), calls.Load())
				}
			})
		})
	}
}

func TestRunLoopJoinsSubscriptionsAndKeepsActiveInventory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		starter := &runLoopStarter{}
		recon := reconciler.New(ctx, starter, nil)
		defer recon.Stop()
		subscriptions := make(chan chan error, 1)
		var live, overlap atomic.Int32
		var outage, removed atomic.Bool
		source := &runLoopSource{
			listFunc: func(context.Context) ([]runmodel.DesiredTunnel, error) {
				if outage.Load() {
					return nil, rundocker.ErrInventoryUnavailable
				}
				desired := []runmodel.DesiredTunnel{{Name: "stable"}}
				if !removed.Load() {
					desired = append(desired, runmodel.DesiredTunnel{Name: "peer"})
				}
				return desired, nil
			},
			watchFunc: func(ctx context.Context) (<-chan error, error) {
				if live.Add(1) > 1 {
					overlap.Add(1)
				}
				stream := make(chan error)
				subscriptions <- stream
				go func() {
					<-ctx.Done()
					// A replacement subscription must wait for asynchronous cleanup.
					time.Sleep(3 * time.Second)
					live.Add(-1)
					close(stream)
				}()
				return stream, nil
			},
		}
		done := make(chan error, 1)
		go func() { done <- runLoop(ctx, source, recon, true, slog.Default()) }()
		stream := <-subscriptions
		synctest.Wait()
		outage.Store(true)
		stream <- nil
		synctest.Wait()
		if starter.activeCount("stable") != 1 || starter.activeCount("peer") != 1 {
			t.Error("failed inventory stopped a working tunnel")
		}
		removed.Store(true)
		outage.Store(false)
		for range 16 {
			stream <- io.ErrUnexpectedEOF
			stream = <-subscriptions
			synctest.Wait()
			if starter.activeCount("stable") != 1 || starter.activeCount("peer") != 0 {
				t.Error("full inventory did not preserve the surviving worker and remove its peer")
			}
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		recon.Stop()
		if live.Load() != 0 || overlap.Load() != 0 || starter.startCount("stable") != 1 || starter.activeCount("stable") != 0 {
			t.Fatalf("watchers=%d overlaps=%d stable starts=%d remaining=%d", live.Load(), overlap.Load(), starter.startCount("stable"), starter.activeCount("stable"))
		}
	})
}

func TestWatchReportsRecoveryAction(t *testing.T) {
	for _, tc := range []struct {
		cause     error
		message   string
		scheduled bool
	}{
		{rundocker.ErrInventoryUnavailable, "retrying", true}, {errors.New("invalid context"), "waiting for a change", false},
	} {
		t.Run(tc.message, func(t *testing.T) {
			events := make(chan error)
			close(events)
			var output strings.Builder
			logger := slog.New(slog.NewTextHandler(&output, nil))
			err := applyWatchedState(t.Context(), events, logger, func() error { return tc.cause })
			log := output.String()
			if !errors.Is(err, io.EOF) || !strings.Contains(log, tc.cause.Error()) || !strings.Contains(log, tc.message) || strings.Contains(log, "retry_in=") != tc.scheduled {
				t.Fatalf("watch returned %v, logged %s", err, log)
			}
		})
	}
}

func TestRunLoopAppliesDockerInventoryWhileProjectIsPending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		starter := &runLoopStarter{}
		recon := reconciler.New(ctx, starter, nil)
		defer recon.Stop()
		changes := make(chan error)
		var lists atomic.Int32
		source := &runLoopSource{
			watchFunc: func(ctx context.Context) (<-chan error, error) {
				go func() { <-ctx.Done(); close(changes) }()
				return changes, nil
			},
			listFunc: func(context.Context) ([]runmodel.DesiredTunnel, error) {
				switch lists.Add(1) {
				case 1:
					return []runmodel.DesiredTunnel{{Name: "removed"}, {Name: "stable"}}, nil
				case 2:
					return []runmodel.DesiredTunnel{{Name: "stable"}, {Name: "added"}}, runmodel.ErrProjectUnavailable
				default:
					return []runmodel.DesiredTunnel{{Name: "stable"}, {Name: "added"}, {Name: "recovered"}}, nil
				}
			},
		}
		done := make(chan error, 1)
		go func() { done <- runLoop(ctx, source, recon, true, slog.Default()) }()
		synctest.Wait()
		changes <- nil
		synctest.Wait()
		if lists.Load() != 2 || starter.activeCount("removed") != 0 || starter.activeCount("added") != 1 || starter.activeCount("recovered") != 0 {
			t.Fatal("a pending project held back an unrelated creation or removal")
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if lists.Load() != 3 || starter.startCount("stable") != 1 || starter.activeCount("recovered") != 1 {
			t.Fatal("project retry failed to converge independently")
		}
		cancel()
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
}
