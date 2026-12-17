package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/profile"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

const confirmProfileSwitch = "switch-profile"

type profileConnect struct {
	id    string
	start func() tea.Cmd
}

// The focused row may differ from the saved selection after filtering.
// Both Enter and c must confirm a switch before stopping a running session.
func (m *Model) chooseFocused(connect bool) tea.Cmd {
	if !m.hasFocusedProfile() {
		return nil
	}
	p := m.config.Profiles[m.profiles.cursor]
	if m.running() {
		m.confirmSwitch(p)
		return nil
	}
	if !connect {
		return m.saveSelection(p.ID, nil)
	}
	if p.ID == m.config.Selected {
		return m.connect()
	}
	return m.saveSelection(p.ID, m.connect)
}

func (m *Model) saveSelection(id string, start func() tea.Cmd) tea.Cmd {
	cmd := m.saveConfig("Saving selection…", "Profile selected.", func(c *settings.Config) error {
		c.Selected = id
		return nil
	})
	if start != nil {
		m.op.afterSelection = &profileConnect{id: id, start: start}
	}
	return cmd
}

func (m *Model) runningProfile() settings.Profile {
	if m.connection.active != nil {
		return m.connection.active.profile
	}
	p, _ := m.config.Active()
	return p
}

func (m *Model) confirmSwitch(target settings.Profile) {
	snapshot := m.backend.Snapshot()
	if snapshot.CleanupPending || snapshot.State == session.Stopping {
		m.bad, m.notice = true, "Press s to finish disconnecting before switching profiles."
		return
	}
	if snapshot.State == session.Running && target.ID == m.runningProfile().ID {
		m.bad, m.notice = false, "This profile is already connected."
		return
	}
	m.connection.target = target
	m.confirmation = confirmProfileSwitch
	m.bad, m.notice = false, ""
}

func (m *Model) removeProfile() tea.Cmd {
	if !m.hasFocusedProfile() {
		return nil
	}
	index := m.profiles.cursor
	notice := "Profile removed. Original config file retained."
	if m.config.Profiles[index].SubscriptionID != "" {
		notice = "Subscription removed. Generated config files retained."
	}
	return m.saveConfig("Removing profile…", notice, func(c *settings.Config) error {
		return profile.Remove(c, index)
	})
}
