package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/settings"
)

type channelSavedMsg struct {
	channel string
	err     error
}

// Only one settings write may run at a time. Keep the last channel choice
// visible and remember an explicit refresh while the write is in flight.
func (m *Model) chooseChannel(channel string) tea.Cmd {
	if m.updates.pendingChannel != "" {
		if m.updates.pendingChannel != channel {
			m.updates.pendingChannel = channel
			m.updates.checkAfterSave = false
		}
		return nil
	}
	if channel == m.config.CoreUpdateChannel {
		return nil
	}
	m.updates.reset()
	ctx, cancel := m.begin("")
	m.updates.pendingChannel = channel
	c, path := m.config, m.path
	c.CoreUpdateChannel = channel
	return m.workers.track(func() tea.Msg {
		defer cancel()
		if err := ctx.Err(); err != nil {
			return channelSavedMsg{channel, err}
		}
		return channelSavedMsg{channel, settings.Save(path, c)}
	})
}

func (m *Model) finishChannelSave(msg channelSavedMsg) {
	m.updates.pendingChannel = ""
	m.finishWork()
	if msg.err == nil {
		m.config.CoreUpdateChannel = msg.channel
	}
}

func (m *Model) channelSaved(msg channelSavedMsg) tea.Cmd {
	want := m.updates.pendingChannel
	m.finishChannelSave(msg)
	if msg.err != nil {
		m.updates.checkAfterSave = false
		m.bad, m.notice = true, "Cannot save update channel: "+msg.err.Error()
		return nil
	}
	if want != msg.channel {
		return m.chooseChannel(want)
	}
	if m.updates.checkAfterSave {
		m.updates.checkAfterSave = false
		return m.checkUpdate()
	}
	return nil
}
