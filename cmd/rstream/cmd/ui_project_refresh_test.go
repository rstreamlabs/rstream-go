// See LICENSE file in the project root for license information.

package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
	"github.com/rstreamlabs/rstream-go/config"
	"github.com/rstreamlabs/rstream-go/controlplane"
)

func newProjectPicker(t *testing.T, apiURL, token string) (*uiApp, tcell.SimulationScreen) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg := config.Config{}
	if token != "" {
		cfg.Environments = []config.Environment{{APIURL: apiURL, Auth: testUIInlineAuth(token)}}
	}
	if err := config.WriteAtomic(path, cfg); err != nil {
		t.Fatal(err)
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	app := &uiApp{
		ctx: ctx, cancel: cancel, screen: screen, app: tview.NewApplication(), pages: tview.NewPages(),
		runtime:  &resolvedRuntime{ConfigPath: path, Config: cfg, Resolved: config.Resolved{APIURL: apiURL}},
		resolver: newUIRuntimeResolver(path, uiRuntimeOptions{}),
	}
	app.app.SetScreen(screen).SetRoot(app.pages, true)
	screen.SetSize(60, 14)
	app.initUpdates()
	t.Cleanup(func() {
		cancel()
		app.async.StopAndWait()
		screen.Fini()
	})
	app.showTargetPicker()
	waitForProjectPicker(t, app)
	return app, screen
}

func waitForProjectPicker(t *testing.T, app *uiApp) {
	t.Helper()
	select {
	case update := <-app.updates:
		update.apply()
	case <-time.After(3 * time.Second):
		t.Fatal("no project discovery result")
	}
	app.app.ForceDraw()
}

func TestUIProjectPickerLoginAtSixtyColumns(t *testing.T) {
	app, screen := newProjectPicker(t, config.DefaultAPIURL(), "")
	cells, width, height := screen.GetContents()
	if !simulationScreenContains(cells[:width*(height-2)], "rstream login") || simulationScreenContains(cells, "Projects unavailable") {
		t.Fatal("missing sign-in command in the Projects pane")
	}
	app.captureInput(tcell.NewEventKey(tcell.KeyRune, '1', tcell.ModNone))
	if app.targetPicker.mode != uiTargetContext || app.app.GetFocus() != app.targetPicker.table {
		t.Fatal("local contexts inaccessible from login prompt")
	}
}

func TestUIProjectPickerRefresh(t *testing.T) {
	var status atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/workspaces" {
			_ = json.NewEncoder(w).Encode(controlplane.ListWorkspacesResponse{})
			return
		}
		if code := status.Load(); code != 0 {
			w.WriteHeader(int(code))
			_ = json.NewEncoder(w).Encode(map[string]string{"error": strings.Repeat("Long message ", 70) + "[red]retry_later"})
			return
		}
		_ = json.NewEncoder(w).Encode(controlplane.ListProjectsResponse{Projects: []controlplane.Project{
			{ID: "one", Name: "Atelier", Endpoint: "one", Routing: "regional"}, {ID: "two", Name: "Atelier", Endpoint: "two", Routing: "regional"},
		}})
	}))
	defer server.Close()
	app, screen := newProjectPicker(t, server.URL, "account")
	picker := app.targetPicker
	press := func(r rune) {
		t.Helper()
		app.captureInput(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	refresh := func(code int32) {
		t.Helper()
		status.Store(code)
		press('r')
		waitForProjectPicker(t, app)
	}
	assertSelection := func() {
		t.Helper()
		target, ok := selectedTargetPickerTarget(picker)
		if !ok || target.Project.ID != "two" || len(picker.filtered) != 2 || app.app.GetFocus() != picker.table {
			t.Fatalf("lost project selection after refresh: %q, %d rows", target.Project.ID, len(picker.filtered))
		}
	}
	picker.table.Select(2, 0)
	assertSelection()
	_, _, _, height := picker.table.GetRect()
	refresh(http.StatusServiceUnavailable)
	assertSelection()
	cells, width, rows := screen.GetContents()
	if !simulationScreenContains(cells[(rows-1)*width:], "last known projects") || !simulationScreenContains(cells[(rows-2)*width:], "Error details") {
		t.Fatal("missing compact refresh error or details shortcut")
	}
	if _, _, _, h := picker.table.GetRect(); h != height || h != rows-4 {
		t.Fatal("error reduced the table height")
	}
	press('d')
	app.captureInput(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone))
	if app.switchGen != 0 || app.targetPicker != picker {
		t.Fatal("accepted a stale project")
	}
	press('e')
	app.app.ForceDraw()
	detail, ok := app.app.GetFocus().(*tview.TextView)
	if !ok {
		t.Fatal("expected a scrollable error")
	}
	detail.InputHandler()(tcell.NewEventKey(tcell.KeyEnd, 0, tcell.ModNone), func(p tview.Primitive) { app.app.SetFocus(p) })
	app.app.ForceDraw()
	cells, _, _ = screen.GetContents()
	if !simulationScreenContains(cells, "[red]retry_later") {
		t.Fatal("end of error is not readable as literal text")
	}
	app.captureInput(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone))
	assertSelection()
	refresh(0)
	assertSelection()
	if strings.TrimSpace(picker.status.GetText(true)) != "" {
		t.Fatal("successful retry left an error on screen")
	}
	refresh(http.StatusForbidden)
	if len(picker.filtered) != 0 {
		t.Fatal("retained projects after an access denial")
	}
	refresh(0)
	cfg := config.Config{Environments: []config.Environment{{APIURL: server.URL, Auth: testUIInlineAuth("another-account")}}}
	if err := config.WriteAtomic(app.runtime.ConfigPath, cfg); err != nil {
		t.Fatal(err)
	}
	refresh(http.StatusServiceUnavailable)
	if len(picker.filtered) != 0 {
		t.Fatal("retained projects across logins")
	}
}
