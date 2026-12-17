package tui

import (
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/settings"
)

func TestRemoveProfileCommitsCursorOnlyOnSuccess(t *testing.T) {
	m := newTestModel(t)
	m.config.Profiles = []settings.Profile{{ID: "a"}, {ID: "b"}}
	m.page, m.profiles.cursor, m.config.Selected = Profiles, 1, "b"
	path := m.path
	m.path = t.TempDir() // A directory cannot be replaced by the settings file.
	m.Update(m.removeProfile()())
	if !m.bad || m.op.busy || m.profiles.cursor != 1 || m.config.Selected != "b" ||
		len(m.config.Profiles) != 2 {
		t.Fatal("failed save changed the profile list, selection or cursor")
	}

	m.path = path
	m.Update(m.removeProfile()())
	if m.bad || m.op.busy || m.profiles.cursor != 0 || m.config.Selected != "a" ||
		len(m.config.Profiles) != 1 {
		t.Fatal("retry did not commit the new selection and cursor")
	}
}

func TestCancelQueuedProfileSelection(t *testing.T) {
	m := newTestModel(t)
	m.config.Profiles = []settings.Profile{{ID: "a"}, {ID: "b"}}
	m.page, m.profiles.cursor, m.config.Selected = Profiles, 1, "a"
	save := m.chooseFocused(false)
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m.Update(save())
	if m.op.busy || m.config.Selected != "a" {
		t.Fatal("cancelled selection was applied")
	}
	if _, err := os.Stat(m.path); !os.IsNotExist(err) {
		t.Fatalf("cancelled selection wrote settings: %v", err)
	}
}
