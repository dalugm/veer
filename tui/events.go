package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// Update handles terminal input and asynchronous results.
func (m *Model) Update(message tea.Msg) (tea.Model, tea.Cmd) {
	if m.quitting {
		switch msg := message.(type) {
		case tickMsg:
			m.phase++
			m.refreshSnapshot()
			return m, tick()
		case channelSavedMsg:
			m.finishChannelSave(msg)
			return m, m.stop()
		case quitMsg:
			return m, m.quitResult(msg)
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
	case replacementStoppedMsg:
		return m, m.replacementStopped(msg)
	case geoUpdatedMsg:
		return m, m.geoUpdated(msg)
	case geoInfoMsg:
		if msg.seq == m.geo.seq {
			m.geo.files = msg.files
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
	case latencyMsg:
		m.latencyResult(msg)
	case profileModesMsg:
		if msg.seq == m.profiles.modes.seq {
			m.profiles.modes.paths = msg.paths
			m.profiles.modes.cancel = nil
			m.ensureProfileCursor()
		}
	case configSavedMsg:
		return m, m.configSaved(msg)
	case sessionMsg:
		m.sessionResult(msg)
	case prepareMsg:
		return m, m.prepared(msg)
	case authorizationMsg:
		return m, m.authorizationResult(msg)
	case tea.MouseClickMsg:
		return m, m.click(msg)
	case tea.MouseWheelMsg:
		return m, m.wheel(msg)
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
