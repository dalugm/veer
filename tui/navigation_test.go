package tui

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

func press(m *Model, key rune) { m.Update(tea.KeyPressMsg{Code: key, Text: string(key)}) }

type logStreamBackend struct {
	idleBackend
	snapshot session.Snapshot
}

func (b *logStreamBackend) Snapshot() session.Snapshot { return b.snapshot }

func newLogStreamModel(t *testing.T, lines []string) (*Model, *logStreamBackend) {
	t.Helper()
	backend := &logStreamBackend{snapshot: session.Snapshot{
		State:    session.Running,
		Logs:     lines,
		LogCount: uint64(len(lines)),
	}}
	m, err := New(t.Context(), filepath.Join(t.TempDir(), "settings.json"), backend)
	if err != nil {
		t.Fatal(err)
	}
	m.page = Logs
	return m, backend
}

func TestVimPagesAndProfileNavigation(t *testing.T) {
	m := newTestModel(t)
	press(m, 'h')
	if m.page != Settings {
		t.Fatal("h did not wrap to previous page")
	}
	press(m, 'l')
	press(m, 'l')
	if m.page != Profiles {
		t.Fatal("l did not select Profiles")
	}
	m.config.Profiles = make([]settings.Profile, 30)
	press(m, 'j')
	press(m, 'j')
	press(m, 'k')
	if m.profiles.cursor != 1 {
		t.Fatal("j/k did not move cursor")
	}
	press(m, 'G')
	if m.profiles.cursor != 29 {
		t.Fatal("G did not select last row")
	}
	press(m, 'g')
	if m.profiles.cursor != 29 {
		t.Fatal("single g jumped")
	}
	press(m, 'g')
	if m.profiles.cursor != 0 {
		t.Fatal("gg did not select first row")
	}
	m.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	if m.profiles.cursor != 7 {
		t.Fatalf("half page moved to %d", m.profiles.cursor)
	}
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	if m.profiles.cursor != 0 {
		t.Fatal("ctrl+u did not return to top")
	}
}

func TestNumberTabsKeepBackgroundOperationsRunning(t *testing.T) {
	for _, state := range []string{"idle", "updater", "busy", "installing"} {
		t.Run(state, func(t *testing.T) {
			m := newTestModel(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			m.op.cancel, m.updates.cancel = cancel, cancel
			for page := Overview; page <= Settings; page++ {
				m.op.busy = state == "busy" || state == "installing"
				m.updates.open = state == "updater" || state == "installing"
				busy := m.op.busy
				key := '1' + rune(page)
				_, cmd := m.Update(tea.KeyPressMsg{Code: key, Text: string(key)})
				if m.page != page || m.updates.open || m.op.busy != busy || ctx.Err() != nil {
					t.Fatalf("%c failed to switch tabs without cancelling the operation", key)
				}
				if page == Tools && cmd == nil {
					t.Fatal("Tools did not refresh Geo information")
				}
				runCommands(m, cmd)
			}
		})
	}
}

func TestVimLogNavigation(t *testing.T) {
	m := newTestModel(t)
	m.page = Logs
	m.connection.snapshot.Logs = make([]string, 100)
	press(m, 'g')
	press(m, 'g')
	if m.logs.offset != 81 {
		t.Fatalf("gg should show a full first page, offset=%d", m.logs.offset)
	}
	m.Update(tea.KeyPressMsg{Code: 'd', Mod: tea.ModCtrl})
	if m.logs.offset != 72 {
		t.Fatal("ctrl+d did not move half page down")
	}
	m.Update(tea.KeyPressMsg{Code: 'f', Mod: tea.ModCtrl})
	if m.logs.offset != 53 {
		t.Fatal("ctrl+f did not move a full page down")
	}
	press(m, 'G')
	if m.logs.offset != 0 {
		t.Fatal("G did not follow latest logs")
	}
	m.connection.snapshot.Logs = nil
	press(m, 'g')
	press(m, 'g')
	press(m, 'k')
	if m.logs.offset != 0 {
		t.Fatal("empty logs scrolled out of bounds")
	}
}

func TestScrolledLogsHoldStillWhileStreaming(t *testing.T) {
	lines := make([]string, 100)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %03d", i)
	}
	m, backend := newLogStreamModel(t, lines)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(tickMsg{})
	press(m, 'k')
	if m.logs.offset != 1 {
		t.Fatalf("k did not scroll up, offset=%d", m.logs.offset)
	}
	before := m.logBody(m.logWidth(), m.navigationRows()+1)
	for i := range 10 {
		backend.snapshot.Logs = append(backend.snapshot.Logs, fmt.Sprintf("streamed %02d", i))
	}
	backend.snapshot.LogCount += 10
	m.Update(tickMsg{})
	if m.logs.offset != 11 {
		t.Fatalf("offset should grow with 10 streamed rows, got %d", m.logs.offset)
	}
	if after := m.logBody(m.logWidth(), m.navigationRows()+1); after != before {
		t.Fatal("streaming logs moved the view the user is reading")
	}
	press(m, 'G')
	if m.logs.offset != 0 {
		t.Fatal("G no longer returns to the live tail")
	}
}

func TestLiveLogsKeepFollowingTail(t *testing.T) {
	m, backend := newLogStreamModel(t, []string{"start"})
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(tickMsg{})
	backend.snapshot.Logs = append(backend.snapshot.Logs, "tail entry")
	backend.snapshot.LogCount++
	m.Update(tickMsg{})
	if m.logs.offset != 0 {
		t.Fatal("live view should stay at the tail")
	}
	if !strings.Contains(m.logBody(m.logWidth(), m.navigationRows()+1), "tail entry") {
		t.Fatal("live view does not show the newest line")
	}
}

func TestScrolledLogsStayVisibleAfterBufferEviction(t *testing.T) {
	for _, added := range []int{20, 500} {
		t.Run(fmt.Sprint(added), func(t *testing.T) {
			lines := make([]string, 400)
			for i := range lines {
				lines[i] = fmt.Sprintf("line %04d", i)
			}
			m, backend := newLogStreamModel(t, lines)
			m.width, m.height = 80, 24
			m.refreshSnapshot()
			m.pageKey("home")
			for i := 400; i < 400+added; i++ {
				backend.snapshot.Logs = append(backend.snapshot.Logs, fmt.Sprintf("line %04d", i))
			}
			backend.snapshot.Logs = backend.snapshot.Logs[added:]
			backend.snapshot.LogCount += uint64(added)
			m.refreshSnapshot()
			body := m.logBody(m.logWidth(), m.navigationRows()+1)
			if !strings.Contains(body, fmt.Sprintf("line %04d", added)) {
				t.Fatalf("oldest retained page is not visible: offset=%d", m.logs.offset)
			}
			press(m, 'G')
			if m.logs.offset != 0 ||
				!strings.Contains(
					m.logBody(m.logWidth(), m.navigationRows()+1),
					fmt.Sprintf("line %04d", 399+added),
				) {
				t.Fatal("G did not resume following the live tail")
			}
		})
	}
}

func TestScrolledLogsCountWrappedRows(t *testing.T) {
	lines := make([]string, 20)
	for i := range lines {
		lines[i] = fmt.Sprintf("line %02d", i)
	}
	m, backend := newLogStreamModel(t, lines)
	m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	m.Update(tickMsg{})
	press(m, 'k')
	// At 80 columns the message column is 48 wide, so this line wraps to 3 rows.
	backend.snapshot.Logs = append(backend.snapshot.Logs, strings.Repeat("x", 100))
	backend.snapshot.LogCount++
	m.Update(tickMsg{})
	if m.logs.offset != 4 {
		t.Fatalf("wrapped line should add 3 rows, got offset %d", m.logs.offset)
	}
}

func TestVimPrefixCancelsAndFormsKeepText(t *testing.T) {
	m := newTestModel(t)
	m.page = Profiles
	m.config.Profiles = make([]settings.Profile, 10)
	m.profiles.cursor = 5
	press(m, 'g')
	press(m, 'j')
	press(m, 'g')
	if m.profiles.cursor != 6 {
		t.Fatal("interrupted gg still jumped")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	press(m, 'g')
	if m.profiles.cursor != 6 {
		t.Fatal("escape did not cancel gg")
	}
	m.openImport()
	for _, key := range "hjklggG12345" {
		press(m, key)
	}
	if got := m.form.inputs[0].Value(); got != "hjklggG12345" {
		t.Fatalf("navigation stole form text %q", got)
	}
	if m.page != Profiles || m.profiles.cursor != 6 {
		t.Fatal("form input changed navigation")
	}
}

func TestToolsFocusAndOpen(t *testing.T) {
	m, updater := updaterModel(t)
	for _, key := range "iug" {
		press(m, key)
	}
	press(m, 'j')
	if m.form != nil || m.updates.open ||
		!strings.Contains(m.View().Content, "› Update Geo assets") {
		t.Fatal("expected focus on Geo without opening either updater")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.form == nil || m.form.kind != "geo" || m.op.busy {
		t.Fatal("Enter should open Geo options before downloading")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !strings.Contains(m.View().Content, "› Update Geo assets") {
		t.Fatal("lost tool focus on return")
	}
	press(m, 'k')
	_, check := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	runCommands(m, check)
	if !m.updates.open || updater.checks != 1 || updater.installs != 0 {
		t.Fatal("Enter should check releases once without installing")
	}
	_, refresh := m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
	runCommands(m, refresh)
	if updater.checks != 2 || updater.installs != 0 {
		t.Fatal("r should refresh the list without installing")
	}
}

func TestToolsMouseFocus(t *testing.T) {
	m, _ := updaterModel(t)
	for _, size := range [][2]int{{60, 18}, {80, 20}, {120, 32}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		clickText(t, m, "Update Geo assets")
		if size[1] >= 20 {
			clickText(t, m, "Channel")
			if m.toolCursor != toolXray {
				t.Fatal("channel should belong to the Xray section")
			}
			clickText(t, m, "Directory")
		}
		if m.toolCursor != toolGeo || m.form != nil {
			t.Fatal("click should only focus Geo")
		}
		m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: bodyLeft, Y: bodyTop})
		if m.toolCursor != toolXray || m.updates.open {
			t.Fatal("wheel should only focus Xray")
		}
	}
}
