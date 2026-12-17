package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	update "github.com/dalugm/veer/engine/coreupdate"
)

func TestReleaseNotesFollowSelectionWithoutFetchingOrInstalling(t *testing.T) {
	m, f := updaterModel(t)
	f.releases = []update.Release{
		{
			Version: "v1.2.0",
			Notes: "## Fixes\r\n- First change\x1b]52;c;SECRET\a\n" + strings.Repeat(
				"更新 details\n",
				32,
			) + "Last change",
		},
		{Version: "v1.1.0", Notes: "Older release"},
		{Version: "v1.0.1"},
	}
	m.width, m.height = 110, 24
	_, check := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	runCommands(m, check)
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "RELEASE NOTES") || !strings.Contains(view, "• First change") ||
		strings.Contains(m.View().Content, "SECRET") {
		t.Fatalf("unsafe or missing preview\n%s", view)
	}
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 74, Y: 13})
	if m.updates.cursor != 0 || m.updates.notesOffset != 1 {
		t.Fatal("scrolling the preview moved the release list")
	}
	press(m, 'i')
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	if !strings.Contains(m.View().Content, "Last change") {
		t.Fatal("notes did not scroll to end")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.confirmation != "" {
		t.Fatal("reading notes started an installation")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if !m.updates.open || m.updates.notesOpen {
		t.Fatal("Esc did not return to releases")
	}
	clickText(t, m, "v1.1.0")
	if !strings.Contains(m.View().Content, "Older release") || m.updates.cursor != 1 ||
		m.updates.notesOffset != 0 {
		t.Fatal("click did not update the notes preview")
	}
	m.Update(tea.MouseWheelMsg{Button: tea.MouseWheelDown, X: 6, Y: 12})
	if !strings.Contains(m.View().Content, "No release notes") {
		t.Fatal("missing fallback for empty notes")
	}
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 18})
	press(m, 'k')
	press(m, 'i')
	if !strings.Contains(m.View().Content, "Older release") || f.checks != 1 || f.installs != 0 {
		t.Fatal("narrow notes missing or extra network action")
	}
	press(m, 'i')
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.confirmation != "update" ||
		!strings.Contains(ansi.Strip(m.View().Content), "v1.0.0 → v1.1.0") {
		t.Fatal("wrong release after returning from notes")
	}
}

func TestNoteLinesWrapPlainTextAndDropControls(t *testing.T) {
	raw := "Hello\x1b[2J\x00\u202e\r\n" + strings.Repeat("节点", 40)
	for _, line := range noteLines(raw, 13) {
		if strings.ContainsAny(line, "\x1b\x00\r\u202e") || ansi.StringWidth(line) > 13 {
			t.Fatalf("bad line %q", line)
		}
	}
}
