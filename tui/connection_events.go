package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/session"
)

type sessionMsg struct {
	err     error
	started bool
	version string
}

type restartStoppedMsg struct {
	err     error
	ctx     context.Context
	options engine.Options
}

type prepareMsg struct {
	options engine.Options
	info    engine.Info
	restart bool
	ctx     context.Context
	err     error
}

type quitMsg struct{ err error }

func (m *Model) restartStopped(msg restartStoppedMsg) tea.Cmd {
	cancelled := msg.ctx.Err() != nil
	// Windows prompts for elevation as the new helper launches.
	needsUAC := m.auth != nil && m.auth.windows
	if m.op.cancel != nil {
		m.op.cancel()
	}
	m.sessionResult(sessionMsg{err: msg.err})
	if msg.err != nil {
		return nil
	}
	if cancelled {
		m.notice = "Restart cancelled. Connection stopped."
		return nil
	}
	if needsUAC {
		return m.beginAuthorization(msg.options, false)
	}
	return m.runStart(msg.options)
}

// Stay in the terminal until the backend has finished restoring the network.
func (m *Model) quitResult(result quitMsg) tea.Cmd {
	if !m.running() {
		return tea.Quit
	}
	m.quitting = false
	m.workers.resume()
	m.form, m.qr, m.search = nil, nil, nil
	m.showHelp, m.showDetails, m.updates.open = false, false, false
	m.confirmation = ""
	if result.err == nil {
		result.err = errors.New("session cleanup is incomplete")
	}
	m.sessionResult(sessionMsg{err: result.err})
	m.notice = "Cannot quit: " + result.err.Error() + ". Press s to retry cleanup."
	return nil
}

func (m *Model) sessionResult(msg sessionMsg) {
	m.auth = nil
	m.finishWork()
	m.refreshSnapshot()
	m.observeTraffic(time.Now())
	if msg.started && msg.err == nil && m.connection.snapshot.State == session.Running {
		details := m.selectedDetails()
		details.version = msg.version
		m.connection.active = &details
		m.updates.started(msg.version, m.installedVersion())
	}
	m.bad = msg.err != nil
	if msg.err != nil {
		m.notice = msg.err.Error()
	} else if m.connection.snapshot.State == session.Running {
		m.notice = "Connected. Open Logs to inspect engine output."
	} else {
		m.notice = "Disconnected."
	}
}

// Clear the running details on both an explicit stop and an unexpected exit.
func (m *Model) refreshSnapshot() {
	m.connection.snapshot = m.backend.Snapshot()
	m.logs.observe(m.connection.snapshot, m.logWidth(), m.logHeight())
	if m.connection.snapshot.State != session.Stopped && m.connection.snapshot.State != session.Failed {
		return
	}
	m.connection.active = nil
	m.updates.stopped()
}
