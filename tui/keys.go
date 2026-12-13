package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/settings"
)

func (m *Model) handleKeyPress(msg tea.KeyPressMsg) tea.Cmd {
	if keyExit.matches(msg.String()) {
		return m.quit()
	}
	if m.auth != nil {
		return m.updateAuthorization(msg)
	}
	if m.showDetails {
		m.detailsKey(msg.String())
		return nil
	}
	if m.showHelp {
		if keyBack.matches(msg.String()) || keyHelp.matches(msg.String()) ||
			keyFieldHelp.matches(msg.String()) {
			m.showHelp = false
		}
		return nil
	}
	if m.qr == nil &&
		(keyFieldHelp.matches(msg.String()) || m.confirmation != "" && keyHelp.matches(msg.String())) {
		m.pendingG, m.showHelp = false, true
		return nil
	}
	if m.search != nil {
		return m.updateSearch(msg)
	}
	if m.qr != nil {
		m.qrKey(msg.String())
		return nil
	}
	if m.confirmation != "" {
		m.pendingG = false
		switch {
		case keyConfirm.matches(msg.String()):
			choice := m.confirmation
			m.confirmation = ""
			switch choice {
			case "quit":
				return m.quit()
			case "remove":
				return m.removeProfile()
			case "update":
				return m.installUpdate()
			case "restore-update":
				return m.restoreUpdate()
			case "restart-update":
				return m.restart()
			}
		case keyDecline.matches(msg.String()):
			m.confirmation = ""
		}
		return nil
	}
	if m.form != nil {
		m.pendingG = false
		return m.updateForm(msg)
	}
	switch {
	case keyTab.matches(msg.String()):
		return m.switchTab(Page(msg.String()[0] - '1'))
	case keyHelp.matches(msg.String()):
		m.pendingG, m.showHelp = false, true
		return nil
	}
	if m.updates.open {
		m.pendingG = false
		return m.updateKey(msg.String())
	}
	if m.busy {
		m.pendingG = false
		if keyCancel.matches(msg.String()) && m.cancelWork != nil {
			// The selection may already be on disk with its result still queued.
			m.pendingConnect = ""
			m.cancelWork()
			m.notice = "Cancelling…"
		}
		return nil
	}
	return m.pageKey(msg.String())
}

func (m *Model) pageKey(key string) tea.Cmd {
	if handled, cmd := m.navigateArchivedLogs(key); handled {
		return cmd
	}
	previousPage := m.page
	if m.navigate(key) {
		if m.page != previousPage {
			return m.switchTab(m.page)
		}
		return nil
	}
	switch {
	case keyDetails.matches(key):
		if m.page == Overview || m.page == Profiles {
			m.showDetails = true
			m.detailOffset = 0
		}
	case keySearch.matches(key):
		return m.startSearch()
	case keyCancel.matches(key):
		switch m.page {
		case Profiles:
			m.profileFilter, m.profileSource = "", sourceFilter{}
			m.ensureProfileCursor()
		case Logs:
			m.logs.filter, m.logs.offset = "", 0
			m.logs.archive.clear()
		}
	case keyQR.matches(key):
		return m.openQR()
	case keyQuit.matches(key):
		if m.running() {
			m.confirmation = "quit"
			return nil
		}
		return m.quit()
	case keyAdd.matches(key):
		m.openImport()
	case keyEdit.matches(key):
		switch m.page {
		case Settings:
			return m.openSettings()
		case Profiles:
			if m.running() {
				m.bad = true
				m.notice = "Disconnect before editing a profile."
			} else {
				return m.openEdit()
			}
		}
	case keyConnect.matches(key):
		if m.page == Profiles {
			return m.connectFocused()
		}
		return m.connect()
	case keyStop.matches(key):
		return m.stop()
	case m.page == Overview && keyRestart.matches(key):
		return m.restart()
	case m.page == Profiles && keyRefresh.matches(key):
		return m.refreshSubscription()
	case m.page == Profiles && keySourcePrev.matches(key):
		m.moveSource(-1)
	case m.page == Profiles && keySourceNext.matches(key):
		m.moveSource(1)
	case keyVersion.matches(key):
		return m.probeVersion(true)
	case keyGeo.matches(key):
		if m.page == Tools {
			return m.openGeo()
		}
	case m.page == Profiles && keySubscribe.matches(key):
		m.openSubscription(settings.Subscription{})
	case m.page == Tools && keyUpdate.matches(key):
		m.updates.open = true
		m.notice, m.bad = "", false
	case keySelect.matches(key):
		if m.page == Profiles {
			return m.selectProfile()
		}
		if m.page == Settings {
			return m.openSettings()
		}
		if m.page == Overview {
			return m.connect()
		}
	case keyRemove.matches(key):
		if m.page == Profiles && m.hasFocusedProfile() {
			if m.running() {
				m.bad = true
				m.notice = "Disconnect before removing a profile."
			} else {
				m.confirmation = "remove"
			}
		}
	}
	return nil
}

func (m *Model) switchTab(page Page) tea.Cmd {
	m.pendingG = false
	m.updates.open, m.updates.notesOpen, m.updates.notesOffset = false, false, 0
	m.page = page
	if page == Profiles {
		return m.loadProfileModes()
	}
	if page == Tools {
		return m.loadGeoInfo()
	}
	return nil
}

func (m *Model) tabsClickable() bool {
	return m.width >= 60 && m.height >= 18 && !m.quitting && !m.showHelp && !m.showDetails &&
		m.auth == nil && m.qr == nil && m.search == nil && m.form == nil && m.confirmation == ""
}

func (m *Model) clickTab(msg tea.MouseClickMsg) tea.Cmd {
	if !m.tabsClickable() || msg.Button != tea.MouseLeft || msg.Y != 2 || msg.X >= m.width {
		return nil
	}
	start := 1
	for i := range pageNames {
		end := start + ansi.StringWidth(tabLabel(i))
		if msg.X >= start && msg.X < end {
			return m.switchTab(Page(i))
		}
		start = end + 1
	}
	return nil
}
