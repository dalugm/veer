package tui

import "slices"

// navigate handles normal-mode navigation only. Forms and confirmations receive
// their keys before this function, so text input never becomes a Vim command.
func (m *Model) navigate(key string) bool {
	if keyTop.matches(key) && (m.page == Profiles || m.page == Logs || m.page == Tools) {
		if m.pendingG {
			m.jumpNavigation(false)
		}
		m.pendingG = !m.pendingG
		return true
	}
	m.pendingG = false
	rows := m.navigationRows()
	switch {
	case keyLeft.matches(key), keyPrevField.matches(key):
		m.page = (m.page + Page(len(pageNames)) - 1) % Page(len(pageNames))
	case keyRight.matches(key), keyNextField.matches(key):
		m.page = (m.page + 1) % Page(len(pageNames))
	case keyEnd.matches(key):
		m.jumpNavigation(true)
	case keyHome.matches(key):
		m.jumpNavigation(false)
	default:
		delta := scrollDelta(key, rows)
		if delta == 0 {
			return false
		}
		m.moveNavigation(delta)
	}
	return true
}

func (m *Model) navigationRows() int {
	if m.page == Logs {
		return m.logHeight()
	}
	return max(1, m.height-17)
}

func (m *Model) logHeight() int { return max(1, m.height-13) }

func (m *Model) maxLogOffset() int {
	return m.logs.maxOffset(m.connection.snapshot, m.logWidth(), m.logHeight())
}

func (m *Model) logWidth() int {
	return m.width - 6
}

func (m *Model) moveNavigation(delta int) {
	switch m.page {
	case Tools:
		m.toolCursor = min(toolCount-1, max(0, m.toolCursor+delta))
	case Profiles:
		indices := m.visibleProfiles()
		if len(indices) == 0 {
			m.profiles.cursor = -1
			return
		}
		pos := max(0, slices.Index(indices, m.profiles.cursor))
		m.profiles.cursor = indices[min(len(indices)-1, max(0, pos+delta))]
	case Logs:
		m.logs.offset = min(
			m.maxLogOffset(),
			max(0, m.logs.offset-delta),
		)
	}
}

func (m *Model) jumpNavigation(last bool) {
	switch m.page {
	case Tools:
		m.toolCursor = 0
		if last {
			m.toolCursor = toolCount - 1
		}
	case Profiles:
		indices := m.visibleProfiles()
		if len(indices) == 0 {
			m.profiles.cursor = -1
			return
		}
		m.profiles.cursor = indices[0]
		if last {
			m.profiles.cursor = indices[len(indices)-1]
		}
	case Logs:
		m.logs.offset = 0
		if !last {
			m.logs.offset = m.maxLogOffset()
		}
	}
}

func scrollDelta(key string, rows int) int {
	switch {
	case keyDown.matches(key):
		return 1
	case keyUp.matches(key):
		return -1
	case keyHalfDown.matches(key):
		return max(1, rows/2)
	case keyHalfUp.matches(key):
		return -max(1, rows/2)
	case keyPageDown.matches(key):
		return rows
	case keyPageUp.matches(key):
		return -rows
	}
	return 0
}

// scrollPosition handles a bounded list or document whose offset grows downwards.
func scrollPosition(key string, position, rows, limit int) int {
	switch {
	case keyHome.matches(key), keyTop.matches(key):
		return 0
	case keyEnd.matches(key):
		return limit
	}
	return max(0, min(limit, position+scrollDelta(key, rows)))
}
