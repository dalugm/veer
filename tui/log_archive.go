package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/session"
)

type archiveSearch struct {
	seq         uint64
	cancel      context.CancelFunc
	ready       bool
	top         bool
	path, query string
	count       uint64
	result      session.LogSearchResult
}

type archiveSearchMsg struct {
	seq    uint64
	count  uint64
	result session.LogSearchResult
	err    error
}

func (a *archiveSearch) clear() {
	a.pause()
	*a = archiveSearch{seq: a.seq}
}

func (a *archiveSearch) matches(path, query string) bool {
	return a.ready && a.path == path && a.query == query && query != ""
}

func (a *archiveSearch) loading() bool { return a.cancel != nil }

// Pause invalidates even a completed scan waiting in Bubble Tea's queue.
func (a *archiveSearch) pause() {
	if a.cancel != nil {
		a.cancel()
		a.cancel = nil
	}
	a.seq++
	a.top = false
}

func (m *Model) searchArchive(skip int) tea.Cmd {
	return m.searchArchivePage(session.LogSearchOptions{Skip: skip}, m.connection.snapshot.LogCount)
}

func (m *Model) searchArchivePage(options session.LogSearchOptions, count uint64) tea.Cmd {
	if strings.TrimSpace(m.logs.filter) == "" || m.connection.snapshot.LogArchive == "" {
		m.logs.archive.clear()
		return nil
	}
	scan := m.logs.archive.scan(
		m.ctx,
		m.connection.snapshot.LogArchive,
		m.logs.filter,
		options,
		count,
	)
	return m.workers.track(scan)
}

func (a *archiveSearch) scan(
	parent context.Context,
	path, query string,
	options session.LogSearchOptions,
	count uint64,
) tea.Cmd {
	a.pause()
	if a.matches(path, query) && count >= a.count {
		previous := a.result
		options.Previous = &previous
	}
	if a.path != path || a.query != query {
		a.ready = false
	}
	a.path, a.query = path, query
	ctx, cancel := context.WithCancel(parent)
	a.cancel = cancel
	seq := a.seq
	return func() tea.Msg {
		defer cancel()
		result, err := session.SearchLogs(ctx, path, query, options)
		return archiveSearchMsg{seq: seq, count: count, result: result, err: err}
	}
}

func (m *Model) refreshArchiveSearch() tea.Cmd {
	if m.logs.paused != nil || m.page != Logs || m.logs.filter == "" ||
		m.connection.snapshot.LogArchive == "" ||
		m.logs.archive.loading() {
		return nil
	}
	// Scrolled pages retain their file boundary, including across pagination.
	// Returning to the live tail explicitly opens a fresh archive snapshot.
	if m.archivedLogs() && (m.logs.offset > 0 || m.logs.archive.result.Skip > 0) {
		return nil
	}
	if m.logs.archive.path == m.connection.snapshot.LogArchive &&
		m.logs.archive.query == m.logs.filter &&
		m.logs.archive.count == m.connection.snapshot.LogCount {
		return nil
	}
	return m.searchArchive(0)
}

func (m *Model) archiveSearchResult(msg archiveSearchMsg) {
	a := &m.logs.archive
	if msg.seq != a.seq {
		return
	}
	a.cancel, a.count = nil, msg.count
	if msg.err != nil {
		m.bad, m.notice = true, "Log search failed: "+msg.err.Error()
		return
	}
	a.result, a.ready = msg.result, true
	maximum := m.maxLogOffset()
	m.logs.offset = min(m.logs.offset, maximum)
	if a.top {
		m.logs.offset = maximum
	}
}

func (m *Model) archivedLogs() bool {
	return m.logs.archive.matches(m.connection.snapshot.LogArchive, m.logs.filter)
}

func (m *Model) navigateArchivedLogs(key string) (bool, tea.Cmd) {
	if m.page != Logs || !m.archivedLogs() {
		return false, nil
	}
	first := keyHome.matches(key) || (keyTop.matches(key) && m.pendingG)
	last := keyEnd.matches(key)
	if first || last {
		m.pendingG = false
		m.logs.offset = 0
		skip := 0
		if first {
			skip = -1
		}
		var cmd tea.Cmd
		if first {
			cmd = m.searchArchivePage(
				session.LogSearchOptions{Skip: skip, Before: m.logs.archive.result.Before},
				m.logs.archive.count,
			)
		} else {
			cmd = m.searchArchive(skip)
		}
		m.logs.archive.top = first
		if first {
			m.logs.offset = m.maxLogOffset()
		}
		return true, cmd
	}
	if delta := scrollDelta(key, m.navigationRows()); delta != 0 {
		old := m.logs.offset
		m.pendingG = false
		m.moveNavigation(delta)
		if old != m.logs.offset {
			if m.logs.offset > 0 || m.logs.archive.result.Skip > 0 {
				m.logs.archive.pause()
			}
			return true, nil
		}
		older := delta < 0
		skip := m.logs.archive.result.Skip
		if older && skip+len(m.logs.archive.result.Lines) < m.logs.archive.result.Matches {
			m.logs.offset = 0
			return true, m.searchArchivePage(
				session.LogSearchOptions{
					Skip:   skip + session.LogSearchPageSize,
					Before: m.logs.archive.result.Before,
				},
				m.logs.archive.count,
			)
		}
		if !older && skip > 0 {
			cmd := m.searchArchivePage(
				session.LogSearchOptions{
					Skip:   max(0, skip-session.LogSearchPageSize),
					Before: m.logs.archive.result.Before,
				},
				m.logs.archive.count,
			)
			m.logs.archive.top = true
			return true, cmd
		}
		return true, nil
	}
	return false, nil
}
