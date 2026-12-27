// See LICENSE file in the project root for license information.

package cmd

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rstreamlabs/rstream-go"
)

func TestUIUpdateNoticeLayout(t *testing.T) {
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	store := newUIStore("sse")
	store.setConnectionState(true, "")
	app := &uiApp{activePage: uiPageInventory, state: uiState{Message: "Inventory warning"}, viewChosen: true}
	app.buildInventoryPage()
	page := app.inventoryPage()
	draw := func(width int, want bool) {
		t.Helper()
		screen.SetSize(width, 16)
		page.SetRect(0, 0, width, 16)
		app.refreshSnapshot(store.snapshot())
		page.Draw(screen)
		screen.Show()
		cells, _, _ := screen.GetContents()
		if simulationScreenContains(cells, "Please update!") != want || !simulationScreenContains(cells[15*width:], "Inventory warning") {
			t.Fatalf("notice or footer mismatch for %s at width %d, want notice %v", app.state.View, width, want)
		}
		tabRow := 1
		if want {
			tabRow++
			if color, _, _ := cells[width].Style.Decompose(); color != tcell.ColorYellow {
				t.Fatalf("notice color = %v, want yellow", color)
			}
			if !simulationScreenContains(cells[width:2*width], "[red] Please update!") {
				t.Fatal("notice lost literal formatting or was split across rows")
			}
		}
		if !simulationScreenContains(cells[tabRow*width:(tabRow+1)*width], "WebTTY") {
			t.Fatalf("inventory tabs missing at row %d", tabRow)
		}
	}
	apply := func(object map[string]any) {
		t.Helper()
		if err := store.applyEvent(rstream.Event{Type: "state.initial", Object: mustJSON(t, object)}); err != nil {
			t.Fatal(err)
		}
	}
	draw(80, false)
	notice := map[string]any{"update": "\x1b[31m[red]\nPlease update!\x1b[0m"}
	apply(notice)
	for _, view := range []uiView{uiViewWebTTY, uiViewClients, uiViewTunnels} {
		app.state.View = view
		draw(32, true)
		draw(100, true)
	}
	if err := store.applyEvent(rstream.Event{Type: "client.created", Object: mustJSON(t, rstream.ClientProperties{ID: "one"})}); err != nil {
		t.Fatal(err)
	}
	draw(80, true)
	app.switchingTo = "another"
	draw(80, false)
	app.switchingTo = ""
	draw(80, true)
	store.setConnectionState(false, "disconnected")
	draw(80, false)
	store.setConnectionState(true, "")
	for _, value := range []any{nil, true, "  ", "\x1b[31m", strings.Repeat("x", 2048) + "Please update!"} {
		apply(notice)
		apply(map[string]any{"update": value})
		draw(80, false)
	}
	apply(notice)
	apply(map[string]any{})
	draw(80, false)
}
