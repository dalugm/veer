package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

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

// The first content cell follows the tab bar, box border, title and blank line.
const (
	bodyLeft = 2
	bodyTop  = 7
)

func (m *Model) inBody(x, y int) bool {
	return x >= bodyLeft && x < bodyLeft+m.width-6 && y >= bodyTop && y < bodyTop+m.height-12
}

func (m *Model) click(msg tea.MouseClickMsg) tea.Cmd {
	if !m.tabsClickable() || msg.Button != tea.MouseLeft {
		return nil
	}
	if msg.Y == 2 {
		return m.clickTab(msg)
	}
	if m.op.busy || !m.inBody(msg.X, msg.Y) {
		return nil
	}
	x, y := msg.X-bodyLeft, msg.Y-bodyTop
	m.pendingG = false
	switch {
	case m.updates.open:
		l := m.releaseLayout(m.width-2, m.height-8)
		if !m.updates.notesOpen && x < l.listWidth && y >= l.top && y < l.top+l.rows {
			m.updates.focus(l.first + y - l.top)
		}
	case m.page == Tools:
		xrayRows, geoStart := toolLayout(m.height - 12)
		geoRows := 2 + len(m.geo.files)
		if m.geo.files == nil {
			geoRows++ // Reading assets…
		}
		switch {
		case y < xrayRows:
			m.toolCursor = toolXray
		case y >= geoStart && y < geoStart+geoRows:
			m.toolCursor = toolGeo
		}
	case m.page == Profiles:
		indices := m.visibleProfiles()
		if y == 0 {
			_, hits := m.profileHeader(m.width-6, len(indices))
			for _, hit := range hits {
				if x >= hit.start && x < hit.end {
					m.setSource(hit.filter)
					break
				}
			}
			return nil
		}
		window := m.profileWindow(indices, m.navigationRows())
		if row := y - 2; row >= 0 && row < len(window) {
			m.profiles.cursor = window[row]
		}
	}
	return nil
}

func (m *Model) wheel(msg tea.MouseWheelMsg) tea.Cmd {
	var direction string
	switch msg.Button {
	case tea.MouseWheelUp:
		direction = "up"
	case tea.MouseWheelDown:
		direction = "down"
	default:
		return nil
	}
	if m.showDetails && !m.quitting {
		m.detailsKey(direction)
		return nil
	}
	if !m.tabsClickable() || m.op.busy || !m.inBody(msg.X, msg.Y) {
		return nil
	}
	m.pendingG = false
	switch {
	case m.updates.open:
		l := m.releaseLayout(m.width-2, m.height-8)
		if m.updates.notesOpen || (l.notesWidth > 0 && msg.X-bodyLeft >= l.listWidth+3) {
			m.scrollNotes(direction)
		} else {
			return m.updateKey(direction)
		}
	case m.page == Logs || m.page == Profiles || m.page == Tools:
		return m.pageKey(direction)
	}
	return nil
}
