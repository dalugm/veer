package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	update "github.com/dalugm/veer/engine/coreupdate"
)

func TestUpdaterHelpPreservesSelectionAndOperation(t *testing.T) {
	for _, busy := range []bool{false, true} {
		m, f := updaterModel(t)
		m.width, m.height = 70, 24
		m.updates.open, m.op.busy = true, busy
		m.updates.releases = []update.Release{{Version: "v1.2.0"}, {Version: "v1.1.0"}}
		m.updates.cursor = 1
		cancelled := false
		m.op.cancel = func() { cancelled = true }
		if view := ansi.Strip(m.View().Content); !strings.Contains(view, "? help") {
			t.Fatal("narrow updater has no help hint")
		}
		press(m, '?')
		if !m.showHelp {
			t.Fatal("updater did not open help")
		}
		view := ansi.Strip(m.View().Content)
		for _, text := range []string{"XRAY UPDATE", "Refresh releases", "Stable / Preview", "Confirm download", "Restore previous", "Cancel operation"} {
			if !strings.Contains(view, text) {
				t.Fatalf("missing %q in help:\n%s", text, view)
			}
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if m.showHelp || !m.updates.open || m.updates.cursor != 1 || m.op.busy != busy ||
			cancelled ||
			f.checks != 0 ||
			f.installs != 0 {
			t.Fatal("closing help changed the updater or running operation")
		}
	}
}

func TestTextFieldHelpPreservesQuestionMarks(t *testing.T) {
	m := newTestModel(t)
	m.page = Profiles
	press(m, 'u')
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	press(m, '?')
	if m.showHelp || m.form.inputs[1].Value() != "?" {
		t.Fatal("URL question mark opened help")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyF1})
	if !m.showHelp || !strings.Contains(ansi.Strip(m.View().Content), keyReveal.hint()) {
		t.Fatal("missing subscription field help")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.showHelp || m.form.inputs[1].Value() != "?" {
		t.Fatal("help changed URL input")
	}
}
