package tui

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/session"
)

type listSearch struct {
	input          textinput.Model
	page           Page
	previous       string
	cursor, offset int
	skip           int
	before         int64
	count          uint64
	edited         bool
}

func (m *Model) startSearch() tea.Cmd {
	if m.page != Profiles && m.page != Logs {
		return nil
	}
	input := textinput.New()
	input.Prompt = "/ "
	input.Placeholder = "Search name, source, mode or path"
	previous := m.profiles.filter
	if m.page == Logs {
		input.Placeholder = "Search current session logs"
		previous = m.logs.filter
	}
	input.CharLimit = 200
	input.SetWidth(max(12, m.width-8))
	input.SetValue(previous)
	m.search = &listSearch{
		input:    input,
		page:     m.page,
		previous: previous,
		cursor:   m.profiles.cursor,
		offset:   m.logs.offset,
		skip:     m.logs.archive.result.Skip,
		before:   m.logs.archive.result.Before,
		count:    m.logs.archive.count,
	}
	m.pendingG = false
	return m.search.input.Focus()
}

func (m *Model) updateSearch(msg tea.Msg) tea.Cmd {
	if key, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case keyApply.matches(key.String()):
			m.search = nil
			if m.page == Logs {
				return m.refreshArchiveSearch()
			}
			return nil
		case keyCancel.matches(key.String()):
			options := session.LogSearchOptions{Skip: m.search.skip, Before: m.search.before}
			count := m.search.count
			if options.Before == 0 {
				count = m.connection.snapshot.LogCount
			}
			changed := m.search.edited
			if m.search.page == Logs {
				m.logs.filter, m.logs.offset = m.search.previous, m.search.offset
			} else {
				m.profiles.filter, m.profiles.cursor = m.search.previous, m.search.cursor
				m.ensureProfileCursor()
			}
			m.search = nil
			if m.page == Logs {
				if changed {
					return m.searchArchivePage(options, count)
				}
				return nil
			}
			return nil
		case keyClear.matches(key.String()):
			m.search.input.SetValue("")
		}
	}
	var cmd tea.Cmd
	m.search.input, cmd = m.search.input.Update(msg)
	if m.search.page == Logs {
		if value := m.search.input.Value(); value != m.logs.filter {
			m.logs.paused = nil
			m.search.edited = true
			m.logs.filter, m.logs.offset = value, 0
			return tea.Batch(cmd, m.searchArchive(0))
		}
	} else {
		m.profiles.filter = m.search.input.Value()
		m.ensureProfileCursor()
	}
	return cmd
}
