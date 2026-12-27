// See LICENSE file in the project root for license information.

package cmd

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rstreamlabs/rstream-go/fileserver"
)

type forwardUITCell struct {
	mu           sync.Mutex
	screen       tcell.Screen
	startOnce    sync.Once
	stopOnce     sync.Once
	stop         chan struct{}
	done         chan struct{}
	status       forwardStatus
	conns        []forwardConnInfo
	localFiles   *fileserver.Info
	activity     []filesActivityEvent
	activityNext int
	started      bool
}

const maxFileActivities = 200

var forwardScreenStyle = tcell.StyleDefault.Background(tcell.ColorBlack).Foreground(tcell.ColorWhite)

func newForwardUITCell() (forwardUI, error) {
	s, err := tcell.NewScreen()
	if err != nil {
		return nil, err
	}
	if err = s.Init(); err != nil {
		return nil, err
	}
	s.SetStyle(forwardScreenStyle)
	return &forwardUITCell{
		screen: s,
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
		status: forwardStatus{},
		conns:  make([]forwardConnInfo, 0),
	}, nil
}

func (u *forwardUITCell) Start(ctx context.Context) <-chan struct{} {
	u.startOnce.Do(func() {
		u.mu.Lock()
		u.started = true
		u.mu.Unlock()
		go u.run(ctx)
	})
	return u.done
}

func (u *forwardUITCell) run(ctx context.Context) {
	events := make(chan tcell.Event, 8)
	eventsDone := make(chan struct{})
	go func() {
		u.screen.ChannelEvents(events, u.stop)
		close(eventsDone)
	}()
	defer func() {
		u.stopOnce.Do(func() { close(u.stop) })
		<-eventsDone
		u.screen.Fini()
		close(u.done)
	}()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		u.draw()
		u.screen.Show()
		select {
		case <-ctx.Done():
			return
		case <-u.stop:
			return
		case event, ok := <-events:
			if !ok {
				return
			}
			switch event := event.(type) {
			case *tcell.EventKey:
				switch event.Key() {
				case tcell.KeyCtrlC:
					return
				case tcell.KeyRune:
					if event.Rune() == 'q' || event.Rune() == 'Q' {
						return
					}
				}
			case *tcell.EventResize:
				u.screen.Sync()
			}
		case <-tick.C:
		}
	}
}

func (u *forwardUITCell) Stop() error {
	u.stopOnce.Do(func() { close(u.stop) })
	u.mu.Lock()
	started := u.started
	u.mu.Unlock()
	if started {
		<-u.done
	}
	return nil
}

func (u *forwardUITCell) SetStatus(s forwardStatus) {
	if s.Update != nil {
		notice := terminalSafe(*s.Update)
		s.Update = &notice
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.status = s
}

func (u *forwardUITCell) AddConn(ci forwardConnInfo) int {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.conns = append(u.conns, ci)
	idx := len(u.conns) - 1
	return idx
}

func (u *forwardUITCell) CloseConn(idx int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if idx >= 0 && idx < len(u.conns) {
		u.conns[idx].Active = false
	}
}

func (u *forwardUITCell) SetFilesMode(info fileserver.Info) {
	// Only an active tunnel confirms the effective access policy.
	info.Access = "-"
	u.mu.Lock()
	u.localFiles = &info
	u.mu.Unlock()
}

func (u *forwardUITCell) AddFileActivity(event filesActivityEvent) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.activity) == maxFileActivities {
		u.activity[u.activityNext] = event
		u.activityNext = (u.activityNext + 1) % maxFileActivities
		return
	}
	u.activity = append(u.activity, event)
}

func (u *forwardUITCell) draw() {
	s := u.screen
	status, conns, activity := u.snapshot()
	files := status.Files != nil
	s.Clear()
	sw, sh := s.Size()
	if sw <= 0 || sh <= 0 {
		return
	}
	top, bottom, left, right := 1, 1, 1, 1
	foot := sh - bottom - 1
	if foot < top {
		foot = top
	}
	maxRow := foot - 1
	row := top
	row = printWrappedLine(s, row, left, right, "rstream - https://rstream.io/ - serverless networking", maxRow)
	row++
	row = printWrappedLine(s, row, left, right, "this program is part of rstream (https://rstream.io/download) and was created using rstream Go SDK", maxRow)
	row++
	rows := forwardUIStatusRows(status)
	labelWidth := 12
	for _, r := range rows {
		if len(r[0]) > labelWidth {
			labelWidth = len(r[0])
		}
	}
	for _, r := range rows {
		if row > maxRow {
			break
		}
		label, value := r[0], r[1]
		style := tcell.StyleDefault
		if label == "update" && value != "-" {
			style = forwardScreenStyle.Foreground(uiColorWarning)
		}
		printStyledLineTruncated(s, row, left, right, fmt.Sprintf("%-*s: %s", labelWidth, label, value), style)
		row++
	}
	if row+1 <= maxRow {
		heading := "incoming connections:"
		if files {
			heading = "file activity:"
		}
		printLineTruncated(s, row+1, left, right, heading)
	}
	row += 3
	if files {
		if len(activity) == 0 && row <= maxRow {
			printLineTruncated(s, row, left, right, "no file activity yet")
			row++
		}
		for i := len(activity) - 1; i >= 0 && row <= maxRow; i-- {
			event := activity[i]
			printLineTruncated(s, row, left, right, fmt.Sprintf("[%s %s %s %d %s %dms %s]", event.Date.UTC().Format("15:04:05"), event.Method, event.Path, event.Status, formatFileBytes(event.Bytes), event.DurationMS, event.Backend))
			row++
		}
	} else if len(conns) == 0 {
		if row <= maxRow {
			printLineTruncated(s, row, left, right, "no connection")
			row++
		}
	} else {
		showConns := func(conns []forwardConnInfo) {
			for i := len(conns) - 1; i >= 0; i-- {
				if row > maxRow {
					break
				}
				c := conns[i]
				streamID := "unknown"
				if c.StreamID != nil {
					streamID = *c.StreamID
				}
				sourceIP := "unknown"
				if c.SourceIP != nil {
					sourceIP = c.SourceIP.String()
				}
				printLineTruncated(s, row, left, right, fmt.Sprintf("[date: %s, stream_id: %s, source_ip: %s, active:%t]", c.Date.UTC().Format("2006-01-02 15:04:05.000 UTC"), streamID, sourceIP, c.Active))
				row++
			}
		}
		var actives, inactives []forwardConnInfo
		for _, c := range conns {
			if c.Active {
				actives = append(actives, c)
			} else {
				inactives = append(inactives, c)
			}
		}
		showConns(actives)
		showConns(inactives)
	}
	if foot >= 0 && foot < sh {
		clearLine(s, foot-1, left, sw-right)
		printLineTruncated(s, foot, left, right, "press 'q' or 'Ctrl-C' to exit")
	}
}

func forwardUIStatusRows(status forwardStatus) [][2]string {
	val := func(p *string) string {
		if p == nil || *p == "" {
			return "-"
		}
		return *p
	}
	rows := [][2]string{{"version", val(status.Version)}, {"update", val(status.Update)}, {"status", val(status.Status)}}
	if status.Files == nil {
		rows = append(rows, [2]string{"plan", val(status.Plan)}, [2]string{"provider", val(status.Provider)}, [2]string{"region", val(status.Region)}, [2]string{"tunnel ID", val(status.TunnelID)})
	}
	rows = append(rows, [2]string{"forwarding", val(status.Forwarding)}, [2]string{"forwarded", val(status.Forwarded)})
	if info := status.Files; info != nil {
		rows = append(rows, [2]string{"backend", info.Backend}, [2]string{"access", info.Access})
		if info.Username != "" {
			rows = append(rows, [2]string{"username", info.Username})
		}
		rows = append(rows, [2]string{"mode", filesMode(info)})
	}
	return rows
}

func (u *forwardUITCell) snapshot() (forwardStatus, []forwardConnInfo, []filesActivityEvent) {
	u.mu.Lock()
	defer u.mu.Unlock()
	status := u.status
	if status.Files == nil {
		status.Files = u.localFiles
	}
	activity := make([]filesActivityEvent, 0, len(u.activity))
	activity = append(activity, u.activity[u.activityNext:]...)
	activity = append(activity, u.activity[:u.activityNext]...)
	return status, append([]forwardConnInfo(nil), u.conns...), activity
}

func formatFileBytes(value int64) string {
	const unit = int64(1024)
	if value < unit {
		return fmt.Sprintf("%dB", value)
	}
	div, exp := unit, 0
	for n := value / unit; n >= unit && exp < 3; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f%ciB", float64(value)/float64(div), "KMGT"[exp])
}

func printWrappedLine(s tcell.Screen, start, left, right int, text string, maxRow int) int {
	sw, _ := s.Size()
	if sw <= left+right {
		return start
	}
	row, col := start, left
	end := sw - right
	for _, r := range text {
		if col >= end {
			row++
			col = left
		}
		if row > maxRow {
			return row
		}
		s.SetContent(col, row, r, nil, tcell.StyleDefault)
		col++
	}
	return row + 1
}

func printLineTruncated(s tcell.Screen, row, left, right int, text string) {
	printStyledLineTruncated(s, row, left, right, text, tcell.StyleDefault)
}

func printStyledLineTruncated(s tcell.Screen, row, left, right int, text string, style tcell.Style) {
	sw, _ := s.Size()
	start := left
	end := sw - right
	if end < start {
		return
	}
	w := end - start
	rs := []rune(text)
	if len(rs) > w {
		rs = rs[:w]
	}
	col := start
	for _, r := range rs {
		s.SetContent(col, row, r, nil, style)
		col++
	}
}

func clearLine(s tcell.Screen, row, start, end int) {
	if end < start {
		return
	}
	for c := start; c < end; c++ {
		s.SetContent(c, row, ' ', nil, tcell.StyleDefault)
	}
}
