package tui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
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
		if result, ok := message.(quitMsg); ok {
			return m, m.quitResult(result)
		}
		return m, nil
	}

	switch msg := message.(type) {
	case archiveSearchMsg:
		m.archiveSearchResult(msg)
	case updateCheckedMsg:
		m.updateChecked(msg)
	case channelSavedMsg:
		return m, m.channelSaved(msg)
	case updateInstalledMsg:
		m.updateInstalled(msg)
	case restartStoppedMsg:
		return m, m.restartStopped(msg)
	case geoUpdatedMsg:
		return m, m.geoUpdated(msg)
	case geoInfoMsg:
		if msg.seq == m.geoSeq {
			m.geoFiles = msg.files
		}
	case pathQueryMsg:
		return m, m.readPath(msg)
	case pathResultMsg:
		return m, m.pathResult(msg)
	case qrMsg:
		m.qrResult(msg)
	case engineVersionMsg:
		m.versionResult(msg)
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
	case tickMsg:
		m.phase++
		m.refreshSnapshot()
		m.observeTraffic(time.Time(msg))
		return m, tea.Batch(tick(), m.refreshArchiveSearch())
	case actionMsg:
		return m, m.actionResult(msg)
	case sessionMsg:
		m.sessionResult(msg)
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
	var refresh, reloadGeo tea.Cmd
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
				reloadGeo = m.loadGeoInfo()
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
				refresh = m.probeVersion(false)
			}
			if changedChannel || changedCore {
				m.updates.reset()
			}
		}
		if msg.closeForm {
			m.form = nil
		}
	}
	return tea.Batch(refresh, reloadGeo)
}
