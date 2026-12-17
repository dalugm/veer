package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/profile"
	"github.com/dalugm/veer/settings"
)

func (m *Model) selectProfile() tea.Cmd {
	if !m.hasFocusedProfile() {
		return nil
	}
	if m.running() {
		m.bad = true
		m.notice = "Disconnect before selecting another profile."
		return nil
	}
	id := m.config.Profiles[m.profiles.cursor].ID
	return m.saveConfig("Saving selection…", "Profile selected.", func(c *settings.Config) error {
		c.Selected = id
		return nil
	})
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

// A focused row may differ from the saved selection, particularly after filtering.
func (m *Model) connectFocused() tea.Cmd {
	if !m.hasFocusedProfile() {
		return nil
	}
	if m.config.Profiles[m.profiles.cursor].ID == m.config.Selected {
		return m.connect()
	}
	save := m.selectProfile()
	if save != nil {
		m.op.afterSelection = m.config.Profiles[m.profiles.cursor].ID
	}
	return save
}
