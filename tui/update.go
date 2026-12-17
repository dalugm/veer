package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/download"
	update "github.com/dalugm/veer/engine/coreupdate"
)

type releaseUpdater interface {
	Check(context.Context, string, update.Channel) ([]update.Release, error)
	Install(
		context.Context,
		string,
		string,
		update.Release,
		func(download.Progress),
	) (update.Result, error)
	Restore(context.Context, string, string, string) (update.Result, error)
}

type activationState uint8

const (
	noInstall activationState = iota
	awaitingRestart
	readyToConnect
	updateActive
)

type appUpdate struct {
	notesOpen      bool
	notesOffset    int
	client         releaseUpdater
	status, binary string
	releases       []update.Release
	cursor         int
	open           bool
	activation     activationState
	pendingChannel string
	checkAfterSave bool
	seq            uint64
	cancel         context.CancelFunc
}

// Only a core installed in this process can transition to active.
func (u *appUpdate) started(running, installed string) {
	if u.activation == noInstall {
		return
	}
	if update.ParseVersion(running) == installed {
		u.activation = updateActive
	} else {
		u.activation = noInstall
	}
}

func (u *appUpdate) stopped() {
	switch u.activation {
	case awaitingRestart:
		u.activation = readyToConnect
	case updateActive:
		u.activation = noInstall
	}
}

func (u *appUpdate) checking() bool { return u.cancel != nil }

func (u *appUpdate) cancelCheck() {
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	u.seq++
}

func (u *appUpdate) reset() {
	u.cancelCheck()
	u.releases, u.cursor = nil, 0
	u.notesOpen, u.notesOffset = false, 0
	u.status, u.binary, u.activation = "", "", noInstall
}

func (m *Model) updateKey(key string) tea.Cmd {
	if m.op.busy && m.updates.pendingChannel == "" {
		if keyCancel.matches(key) {
			m.cancelOperation()
		}
		return nil
	}
	if m.updates.notesOpen {
		if keyBack.matches(key) || keyNotes.matches(key) {
			m.updates.notesOpen, m.updates.notesOffset = false, 0
		} else {
			m.scrollNotes(key)
		}
		return nil
	}
	switch {
	case keyBack.matches(key):
		m.updates.checkAfterSave = false
		if m.updates.checking() {
			m.updates.cancelCheck()
			m.updates.status = "Update check cancelled."
			return nil
		}
		m.updates.open = false
	case keyCheck.matches(key):
		if m.updates.pendingChannel != "" {
			m.updates.checkAfterSave = true
		} else if !m.updates.checking() {
			return m.checkUpdate()
		}
	case keyRestore.matches(key):
		if !m.op.busy && m.availableBackup() != "" {
			m.confirmation = "restore-update"
		}
	case keyLeft.matches(key):
		return m.chooseChannel("stable")
	case keyRight.matches(key):
		return m.chooseChannel("preview")
	case keyNotes.matches(key):
		if m.updates.selected() != nil {
			m.updates.notesOpen, m.updates.notesOffset = true, 0
		}
	case keyInstall.matches(key):
		if m.updates.checking() || m.updates.selected() == nil {
			return nil
		}
		m.confirmation = "update"
	default:
		if m.updates.selected() != nil {
			l := m.releaseLayout(m.width-2, m.height-8)
			m.updates.focus(
				scrollPosition(key, m.updates.cursor, l.rows, len(m.updates.releases)-1),
			)
		}
	}
	return nil
}

func (u *appUpdate) selected() *update.Release {
	if u.cursor < 0 || u.cursor >= len(u.releases) {
		return nil
	}
	return &u.releases[u.cursor]
}

func (u *appUpdate) focus(index int) {
	if index >= 0 && index < len(u.releases) && index != u.cursor {
		u.cursor, u.notesOffset = index, 0
	}
}
