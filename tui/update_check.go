package tui

import (
	"context"
	"errors"

	tea "charm.land/bubbletea/v2"
	update "github.com/dalugm/veer/engine/coreupdate"
)

type updateCheckedMsg struct {
	seq             uint64
	channel         update.Channel
	binary, version string
	releases        []update.Release
	err             error
}

func (m *Model) checkUpdate() tea.Cmd {
	if m.updates.client == nil {
		return nil
	}
	m.updates.reset()
	m.updates.status = "Checking GitHub releases…"
	ctx, cancel := context.WithCancel(m.ctx)
	m.updates.cancel = cancel
	seq, channel := m.updates.seq, update.Channel(m.config.CoreUpdateChannel)
	client, binary, read := m.updates.client, m.config.EnginePath, m.readVersion
	return m.workers.track(func() tea.Msg {
		defer cancel()
		v, err := read(ctx, binary)
		var releases []update.Release
		if err == nil {
			releases, err = client.Check(ctx, v, channel)
		}
		return updateCheckedMsg{
			seq:      seq,
			channel:  channel,
			releases: releases,
			err:      err,
			binary:   binary,
			version:  v,
		}
	})
}

func (m *Model) updateChecked(msg updateCheckedMsg) {
	if msg.seq != m.updates.seq || string(msg.channel) != m.config.CoreUpdateChannel ||
		msg.binary != m.config.EnginePath {
		return
	}
	m.updates.checked(msg)
	if msg.version != "" {
		m.coreVersionSeq++
		m.version = msg.version
	}
}

func (u *appUpdate) checked(msg updateCheckedMsg) {
	u.cancelCheck()
	u.releases, u.cursor = msg.releases, 0
	u.notesOpen, u.notesOffset = false, 0
	if msg.err != nil {
		u.releases = nil
	}
	u.binary = msg.binary
	switch {
	case errors.Is(msg.err, update.ErrUnknownVersion):
		u.status = "Check the Xray path/version in Settings."
	case errors.Is(msg.err, context.Canceled):
		u.status = "Update check cancelled."
	case msg.err != nil:
		u.status = "Check failed: " + msg.err.Error()
	case len(u.releases) > 0:
		u.status = "Choose a version to install."
	case msg.channel == update.Stable:
		u.status = "No newer stable release."
	default:
		u.status = "No newer release."
	}
}
