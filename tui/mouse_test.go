package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/settings"
)

func clickText(t *testing.T, m *Model, text string) {
	t.Helper()
	view := ansi.Strip(m.View().Content)
	for y, line := range strings.Split(view, "\n") {
		if left, _, ok := strings.Cut(line, text); ok {
			m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: ansi.StringWidth(left), Y: y})
			return
		}
	}
	t.Fatalf("cannot find %q in view\n%s", text, view)
}

func TestProfileMouseUsesVisibleRowsAndRespectsModals(t *testing.T) {
	m := newTestModel(t)
	m.page, m.width, m.height = Profiles, 100, 19
	m.config.Profiles = []settings.Profile{
		{
			ID:   "a",
			Name: "Alpha",
		},
		{ID: "b", Name: "Beta"},
		{ID: "c", Name: "Gamma"},
		{ID: "d", Name: "Delta"},
	}
	m.config.Selected = "a"
	press(m, 'G')
	clickText(t, m, "Gamma")
	if m.profiles.cursor != 2 || m.config.Selected != "a" || m.op.busy {
		t.Fatal("click must only focus the visible row")
	}
	wheel := tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 4, Y: 9}
	m.confirmation = "remove"
	m.Update(wheel)
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 4, Y: 9})
	if m.profiles.cursor != 2 {
		t.Fatal("mouse input passed through confirmation")
	}
	m.confirmation = ""
	m.Update(wheel)
	if m.profiles.cursor != 3 {
		t.Fatal("wheel did not focus the next profile")
	}
}

func TestMouseScrollFollowsLogNavigation(t *testing.T) {
	m, _ := newLogStreamModel(t, make([]string, 120))
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelUp, X: 10, Y: 12})
	if m.logs.offset != 1 {
		t.Fatal("wheel did not scroll history")
	}
	press(m, '/')
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 10, Y: 12})
	if m.logs.offset != 1 {
		t.Fatal("scroll leaked through search")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 10, Y: 12})
	if m.logs.offset != 0 {
		t.Fatal("wheel did not return to live logs")
	}
}
