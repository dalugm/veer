package tui

import (
	"errors"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	update "github.com/dalugm/veer/engine/coreupdate"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

// Update handles terminal input and asynchronous results.
func (m *Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if m.quitting {
		if _, ok := message.(tickMsg); ok {
			m.phase++
			m.refreshSnapshot()
			return m, tick()
		}
		if result, ok := message.(sessionMsg); ok && result.quit {
			s := m.backend.Snapshot()
			if !s.CleanupPending && (s.State == session.Stopped || s.State == session.Failed) {
				return m, tea.Quit
			}
			m.quitting = false
			m.workers.resume()
			m.form, m.qr, m.search = nil, nil, nil
			m.showHelp, m.showDetails, m.updates.open = false, false, false
			m.confirmation = ""
			result.quit = false
			if result.err == nil {
				result.err = errors.New("session cleanup is incomplete")
			}
			m.sessionResult(result)
			m.notice = "Cannot quit: " + result.err.Error() + ". Press s to retry cleanup."
		}
		return m, nil
	}

	switch msg := message.(type) {
	case archiveSearchMsg:
		m.archiveSearchResult(msg)
		return m, nil
	case updateCheckedMsg:
		m.updateChecked(msg)
		return m, nil
	case channelSavedMsg:
		return m, m.channelSaved(msg)
	case updateInstalledMsg:
		m.updateInstalled(msg)
		if msg.err == nil && m.running() {
			m.confirmation = "restart-update"
		}
		return m, nil
	case restartStoppedMsg:
		cancelled := msg.ctx.Err() != nil
		// Windows prompts for elevation as the new helper launches.
		needsUAC := m.auth != nil && m.auth.windows
		if m.cancelWork != nil {
			m.cancelWork()
		}
		_ = m.sessionResult(sessionMsg{err: msg.err})
		if msg.err != nil {
			return m, nil
		}
		if cancelled {
			m.notice = "Restart cancelled. Connection stopped."
			return m, nil
		}
		if needsUAC {
			return m, m.beginAuthorization(msg.options, false)
		}
		return m, m.runStart(msg.options)
	case geoInfoMsg:
		if msg.seq == m.geoSeq {
			m.geoFiles = msg.files
		}
		return m, nil
	case pathQueryMsg:
		return m, m.readPath(msg)
	case pathResultMsg:
		return m, m.pathResult(msg)
	case qrMsg:
		m.busy = false
		m.cancelWork = nil
		m.bad = msg.err != nil
		if msg.err != nil {
			m.notice = msg.err.Error()
		} else {
			m.qr = msg.modal
			m.notice = ""
		}
		return m, nil
	case engineVersionMsg:
		if msg.binary == m.config.EnginePath && msg.seq == m.coreVersionSeq {
			m.setDiskVersion(msg.version)
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.auth != nil {
			m.auth.input.SetWidth(max(8, min(32, msg.Width-22)))
		}
		if m.search != nil {
			m.search.input.SetWidth(max(12, msg.Width-8))
		}
		if m.form != nil {
			m.form.resize(msg.Width)
		}
		return m, nil
	case tickMsg:
		m.phase++
		m.refreshSnapshot()
		m.observeTraffic(time.Time(msg))
		return m, tea.Batch(tick(), m.refreshArchiveSearch())
	case actionMsg:
		return m, m.actionResult(msg)
	case sessionMsg:
		return m, m.sessionResult(msg)
	case prepareMsg:
		return m, m.prepared(msg)
	case authorizationMsg:
		return m, m.authorizationResult(msg)
	case tea.MouseClickMsg:
		return m, m.clickTab(msg)
	case tea.KeyPressMsg:
		return m, m.handleKeyPress(msg)
	default:
		if m.auth != nil {
			return m, m.updateAuthorization(msg)
		}
		if m.search != nil {
			return m, m.updateSearch(msg)
		}
		if m.form != nil {
			return m, m.updateForm(msg)
		}
	}
	return m, nil
}

func (m *Model) actionResult(msg actionMsg) tea.Cmd {
	var refresh tea.Cmd
	m.downloads = nil
	m.busy = false
	m.cancelWork = nil
	m.bad = msg.err != nil
	if msg.err != nil {
		m.notice = msg.err.Error()
	} else {
		m.notice = msg.notice
		if msg.config != nil {
			changedCore := m.config.EnginePath != msg.config.EnginePath
			changedChannel := m.config.CoreUpdateChannel != msg.config.CoreUpdateChannel
			m.config = *msg.config
			if msg.geoDir != "" && m.geoDir != msg.geoDir {
				m.geoDir = msg.geoDir
				msg.geoUpdated = true
			}
			if msg.focusID != "" {
				if index := slices.IndexFunc(
					m.config.Profiles,
					func(p settings.Profile) bool { return p.ID == msg.focusID },
				); index >= 0 {
					m.cursor = index
				}
			}
			m.ensureProfileCursor()
			m.info = msg.info
			if changedCore {
				m.version = "Checking…"
				m.updates.current = "Checking…"
				m.updates.restartPending = false
				refresh = m.loadVersion()
			}
			if changedChannel || changedCore {
				m.resetReleases()
			}
		}
		if msg.closeForm {
			m.form = nil
		}
		if msg.version != "" {
			m.coreVersionSeq++
			m.setDiskVersion(msg.version)
		}
	}
	if msg.err == nil && msg.geoUpdated {
		refresh = tea.Batch(refresh, m.loadGeoInfo())
	}
	return refresh
}

func (m *Model) sessionResult(msg sessionMsg) tea.Cmd {
	m.auth = nil
	m.busy = false
	m.cancelWork = nil
	m.refreshSnapshot()
	m.observeTraffic(time.Now())
	if msg.started && msg.err == nil && m.snapshot.State == session.Running {
		m.runningVersion = msg.version
		details := m.selectedDetails()
		m.activeConnection = &details
		if m.updates.recentInstall {
			if update.ParseVersion(msg.version) == m.updates.current {
				m.updates.status = "Updated to " + m.updates.current + ". Active."
			} else {
				m.updates.recentInstall = false
				m.updates.status = "Press r to check."
			}
		}
	}
	m.bad = msg.err != nil
	if msg.err != nil {
		m.notice = msg.err.Error()
	} else if m.snapshot.State == session.Running {
		m.notice = "Connected. Open Logs to inspect engine output."
	} else {
		m.notice = "Disconnected."
	}
	if msg.quit {
		return tea.Quit
	}
	return nil
}

// Clear the running details on both an explicit stop and an unexpected exit.
func (m *Model) refreshSnapshot() {
	m.snapshot = m.backend.Snapshot()
	m.refreshLogPin()
	if m.snapshot.State != session.Stopped && m.snapshot.State != session.Failed {
		return
	}
	if m.updates.recentInstall {
		if m.updates.restartPending {
			m.updates.status = "Updated to " + m.updates.current + ". Ready to connect."
		} else if m.activeConnection != nil {
			m.updates.recentInstall = false
			m.updates.status = "Press r to check."
		}
	}
	m.updates.restartPending = false
	m.runningVersion, m.activeConnection = "", nil
}
