// See LICENSE file in the project root for license information.

package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rstreamlabs/rstream-go"
	"github.com/rstreamlabs/rstream-go/fileserver"
)

func forwardScreenRows(screen tcell.SimulationScreen) []string {
	cells, width, height := screen.GetContents()
	var rows []string
	for y := 0; y < height; y++ {
		var row strings.Builder
		for x := 0; x < width; x++ {
			row.WriteString(string(cells[y*width+x].Runes))
		}
		rows = append(rows, strings.TrimSpace(row.String()))
	}
	return rows
}

func TestForwardUITCellStatusOutput(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("screen Init() error = %v", err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(80, 24)
	ui := &forwardUITCell{screen: screen}
	status := newForwardStatus(&rstream.ServerDetails{
		Version:  rstream.StringPtr("2.3.4"),
		Channel:  rstream.StringPtr("preview"),
		Update:   rstream.StringPtr("available"),
		Plan:     rstream.StringPtr("pro"),
		Provider: rstream.StringPtr("aws"),
		Region:   rstream.StringPtr("eu-west-1"),
	})
	status.Status = rstream.StringPtr("online")
	status.TunnelID = rstream.StringPtr("tun-1")
	status.Forwarding = rstream.StringPtr("https://demo.example.com")
	status.Forwarded = rstream.StringPtr("localhost:8080")
	ui.SetStatus(status)
	ui.draw()
	screen.Show()
	got := strings.Join(forwardScreenRows(screen), "\n")
	wantStatus := fmt.Sprintf("version     : %s\n"+
		"update      : available\n"+
		"status      : online\n"+
		"plan        : pro\n"+
		"provider    : aws\n"+
		"region      : eu-west-1\n"+
		"tunnel ID   : tun-1\n"+
		"forwarding  : https://demo.example.com\n"+
		"forwarded   : localhost:8080\n\n"+
		"incoming connections:\n\nno connection", formatVersion(rstream.Version, rstream.Channel))
	if !strings.Contains(got, wantStatus) {
		t.Fatalf("screen output =\n%s\nwant status:\n%s", got, wantStatus)
	}
	for _, label := range []string{"client version", "server version", "transport configured", "transport selected"} {
		if strings.Contains(got, label) {
			t.Errorf("screen output contains diagnostic label %q", label)
		}
	}
}

func TestForwardUITCellStableLayout(t *testing.T) {
	for _, tc := range []struct {
		name, heading, access, username string
	}{
		{"forward", "incoming connections:", "", ""},
		{"files", "file activity:", "token", ""},
		{"files with password", "file activity:", "password", "developer"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(screen.Fini)
			screen.SetSize(112, 24)
			ui := &forwardUITCell{screen: screen}
			ctx := &forwardCtx{OutputFormat: forwardOutputFormatXTerm, UI: ui, Logger: slog.Default()}
			online := newForwardStatus(&rstream.ServerDetails{Update: rstream.StringPtr("Please update!")})
			online.Status = rstream.StringPtr("online")
			online.Forwarding = rstream.StringPtr("https://demo.example.com")
			if tc.access != "" {
				info := fileserver.Info{Backend: "webdav", Username: tc.username, Access: "public"}
				ui.SetFilesMode(info)
				info.Access = tc.access
				online.Files = &info
			}
			headingRow := -1
			for _, phase := range []string{"initial", "connecting", "connected", "online", "disconnected", "connection failed", "connecting", "online"} {
				access, url := "-", "-"
				switch phase {
				case "initial":
					// The first draw can precede the first status from the connection loop.
				case "online":
					ctx.setStatus(online)
					access, url = tc.access, *online.Forwarding
				default:
					ctx.setStatus(forwardStatus{Status: &phase})
				}
				ui.draw()
				screen.Show()
				rows := forwardScreenRows(screen)
				row := slices.Index(rows, tc.heading)
				if row < 0 || (headingRow >= 0 && row != headingRow) {
					t.Fatalf("%s: %q at row %d, want %d", phase, tc.heading, row, headingRow)
				}
				headingRow = row
				want := []string{"forwarding  : " + url}
				if tc.access != "" {
					want = append(want, "backend     : webdav", "mode        : read-only", "access      : "+access)
				}
				if tc.username != "" {
					want = append(want, "username    : "+tc.username)
				}
				for _, line := range want {
					if !slices.Contains(rows, line) {
						t.Fatalf("%s: missing %q in %v", phase, line, rows)
					}
				}
			}
		})
	}
}

func TestForwardUITCellUpdateWarning(t *testing.T) {
	for _, command := range []string{"forward", "files"} {
		t.Run(command, func(t *testing.T) {
			screen := tcell.NewSimulationScreen("UTF-8")
			if err := screen.Init(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(screen.Fini)
			screen.SetSize(80, 24)
			ui := &forwardUITCell{screen: screen}
			if command == "files" {
				ui.SetFilesMode(fileserver.Info{Backend: "webdav"})
			}
			ctx := &forwardCtx{OutputFormat: forwardOutputFormatXTerm, UI: ui, Logger: slog.Default()}
			check := func(update *string, want string) {
				t.Helper()
				ctx.setStatus(newForwardStatus(&rstream.ServerDetails{Update: update}))
				ui.draw()
				screen.Show()
				cells, _, _ := screen.GetContents()
				var yellow strings.Builder
				for _, cell := range cells {
					if color, background, _ := cell.Style.Decompose(); color == tcell.ColorYellow {
						if background != tcell.ColorBlack {
							t.Fatalf("warning background = %v, want black", background)
						}
						yellow.WriteString(string(cell.Runes))
					}
				}
				if got := yellow.String(); got != want {
					t.Fatalf("yellow text = %q, want %q", got, want)
				}
				if want == "" && !simulationScreenContains(cells, "update      : -") {
					t.Fatal("missing neutral update placeholder")
				}
			}
			check(rstream.StringPtr("Please update!"), "update      : Please update!")
			check(nil, "")
			check(rstream.StringPtr("\x1b[31mAvailable\ntoday\x1b[0m"), "update      : Available today")
			check(rstream.StringPtr(" \t "), "")
			screen.SetSize(31, 24)
			check(rstream.StringPtr("A newer rstream version is available"), "update      : A newer rstream")
			check(rstream.StringPtr(""), "")
		})
	}
}

func TestForwardUITCellFilesModeShowsBoundedTransferHistory(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("screen Init() error = %v", err)
	}
	t.Cleanup(screen.Fini)
	screen.SetSize(100, 28)
	ui := &forwardUITCell{screen: screen}
	status := newForwardStatus(&rstream.ServerDetails{
		Version:  rstream.StringPtr("2.3.4"),
		Channel:  rstream.StringPtr("preview"),
		Update:   rstream.StringPtr("available"),
		Plan:     rstream.StringPtr("pro"),
		Provider: rstream.StringPtr("aws"),
		Region:   rstream.StringPtr("eu-west-1"),
	})
	status.Status = rstream.StringPtr("online")
	status.TunnelID = rstream.StringPtr("tun-1")
	status.Forwarding = rstream.StringPtr("https://files.example.com")
	status.Forwarded = rstream.StringPtr("/Users/developer/project")
	status.Files = &fileserver.Info{Backend: "webdav", Access: "password", Username: "developer"}
	ui.SetFilesMode(*status.Files)
	ui.SetStatus(status)
	for i := 0; i < maxFileActivities+3; i++ {
		ui.AddFileActivity(filesActivityEvent{
			Date: time.Date(2026, 9, 27, 10, 0, i%60, 0, time.UTC), Backend: "webdav",
			Method: "GET", Path: fmt.Sprintf("/report-%03d.csv", i), Status: 200,
			Bytes: 2048, DurationMS: 17, Outcome: "success",
		})
	}
	snapshot, _, activity := ui.snapshot()
	if snapshot.Files == nil || len(activity) != maxFileActivities || activity[0].Path != "/report-003.csv" {
		t.Fatalf("files snapshot = files:%v len:%d first:%q", snapshot.Files, len(activity), activity[0].Path)
	}
	ui.draw()
	screen.Show()
	got := strings.Join(forwardScreenRows(screen), "\n")
	wantStatus := fmt.Sprintf("version     : %s\n"+
		"update      : available\n"+
		"status      : online\n"+
		"forwarding  : https://files.example.com\n"+
		"forwarded   : /Users/developer/project\n"+
		"backend     : webdav\n"+
		"access      : password\n"+
		"username    : developer\n"+
		"mode        : read-only", formatVersion(rstream.Version, rstream.Channel))
	if !strings.Contains(got, wantStatus) {
		t.Fatalf("files screen output =\n%s\nwant status:\n%s", got, wantStatus)
	}
	for _, want := range []string{"file activity:", "/report-202.csv", "200", "2.0KiB", "17ms"} {
		if !strings.Contains(got, want) {
			t.Fatalf("files screen missing %q in:\n%s", want, got)
		}
	}
	for _, unwanted := range []string{"plan", "provider", "region", "tunnel ID", "incoming connections", "no connection"} {
		if strings.Contains(got, unwanted) {
			t.Fatalf("files screen contains irrelevant %q label:\n%s", unwanted, got)
		}
	}
}

func TestForwardUITCellFinalizesScreenOnce(t *testing.T) {
	tests := []struct {
		name string
		exit func(t *testing.T, ui *forwardUITCell, screen tcell.Screen, cancel context.CancelFunc)
	}{
		{
			name: "stop",
			exit: func(t *testing.T, ui *forwardUITCell, _ tcell.Screen, _ context.CancelFunc) {
				t.Helper()
				if err := ui.Stop(); err != nil {
					t.Fatalf("Stop() error = %v", err)
				}
			},
		},
		{
			name: "context canceled",
			exit: func(_ *testing.T, _ *forwardUITCell, _ tcell.Screen, cancel context.CancelFunc) {
				cancel()
			},
		},
		{
			name: "q key",
			exit: func(t *testing.T, _ *forwardUITCell, screen tcell.Screen, _ context.CancelFunc) {
				t.Helper()
				if err := screen.PostEvent(tcell.NewEventKey(tcell.KeyRune, 'q', tcell.ModNone)); err != nil {
					t.Fatalf("PostEvent(q) error = %v", err)
				}
			},
		},
		{
			name: "control-c key",
			exit: func(t *testing.T, _ *forwardUITCell, screen tcell.Screen, _ context.CancelFunc) {
				t.Helper()
				if err := screen.PostEvent(tcell.NewEventKey(tcell.KeyCtrlC, 0, tcell.ModCtrl)); err != nil {
					t.Fatalf("PostEvent(Ctrl-C) error = %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := newCountingForwardScreen(t)
			ui := &forwardUITCell{
				screen: screen,
				stop:   make(chan struct{}),
				done:   make(chan struct{}),
				conns:  make([]forwardConnInfo, 0),
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := ui.Start(ctx)

			tt.exit(t, ui, screen, cancel)
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("UI did not stop")
			}
			if err := ui.Stop(); err != nil {
				t.Fatalf("second Stop() error = %v", err)
			}
			if got := screen.finiCalls.Load(); got != 1 {
				t.Fatalf("screen Fini() calls = %d, want 1", got)
			}
		})
	}
}

func TestForwardUITCellStopBeforeStartDoesNotBlock(t *testing.T) {
	screen := newCountingForwardScreen(t)
	ui := &forwardUITCell{screen: screen, stop: make(chan struct{}), done: make(chan struct{}), conns: make([]forwardConnInfo, 0)}
	stopDone := make(chan error, 1)
	go func() { stopDone <- ui.Stop() }()
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Stop() error = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Stop() blocked before Start()")
	}
	done := ui.Start(t.Context())
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Start() did not observe the prior stop")
	}
	if got := screen.finiCalls.Load(); got != 1 {
		t.Fatalf("screen Fini() calls = %d, want 1", got)
	}
}

type countingForwardScreen struct {
	tcell.Screen
	finiCalls atomic.Int32
}

func newCountingForwardScreen(t *testing.T) *countingForwardScreen {
	t.Helper()
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatalf("screen Init() error = %v", err)
	}
	return &countingForwardScreen{Screen: screen}
}

func (s *countingForwardScreen) Fini() {
	s.finiCalls.Add(1)
	s.Screen.Fini()
}
