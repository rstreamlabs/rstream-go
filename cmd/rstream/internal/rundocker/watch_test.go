// See LICENSE file in the project root for license information.

package rundocker

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
	"testing/synctest"
	"time"

	"github.com/moby/moby/api/types/events"
	"github.com/moby/moby/client"
)

func TestShouldTriggerDockerEvent(t *testing.T) {
	cases := []struct {
		name string
		msg  events.Message
		want bool
	}{
		{
			name: "container start",
			msg:  events.Message{Type: "container", Action: "start"},
			want: true,
		},
		{
			name: "container update",
			msg:  events.Message{Type: "container", Action: "update"},
			want: true,
		},
		{
			name: "network connect",
			msg:  events.Message{Type: "network", Action: "connect"},
			want: true,
		},
		{
			name: "missing action",
			msg:  events.Message{Type: "container"},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldTriggerDockerEvent(tc.msg); got != tc.want {
				t.Fatalf("expected %v, got %v", tc.want, got)
			}
		})
	}
}

// The Docker connection remains open without delivering any events.
func TestWatchRefreshesSilentInventory(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		reader, writer := io.Pipe()
		transport := dockerTransport(func(r *http.Request) (*http.Response, error) {
			var filters client.Filters
			if err := json.Unmarshal([]byte(r.URL.Query().Get("filters")), &filters); err != nil || !filters["type"]["container"] || !filters["type"]["network"] {
				t.Errorf("unexpected Docker event filters %v, error %v", filters, err)
			}
			go func() { <-r.Context().Done(); _ = writer.Close() }()
			return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/x-ndjson"}}, Body: reader}, nil
		})
		cli, err := client.New(client.WithAPIVersion("1.48"), client.WithHTTPClient(&http.Client{Transport: transport}))
		if err != nil {
			t.Fatal(err)
		}
		source := &Source{client: cli}
		defer source.Close()
		changes, err := source.Watch(ctx)
		if err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		for minute := 1; minute <= 3; minute++ {
			time.Sleep(time.Minute)
			synctest.Wait()
			select {
			case err, ok := <-changes:
				if !ok || err != nil {
					t.Fatalf("watch ended at minute %d: %v", minute, err)
				}
			default:
				t.Fatalf("silent watch did not request an inventory by minute %d", minute)
			}
		}
		cancel()
		for range changes {
		}
	})
}

type dockerTransport func(*http.Request) (*http.Response, error)

func (f dockerTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
