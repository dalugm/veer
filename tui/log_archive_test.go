package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func appendArchiveLines(t *testing.T, path string, first, end int) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	for i := first; i < end; i++ {
		if _, err := fmt.Fprintf(f, "needle %04d\n", i); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResetLogSessionDiscardsQueuedPage(t *testing.T) {
	m := newTestModel(t)
	path := filepath.Join(t.TempDir(), "session.log")
	appendArchiveLines(t, path, 0, 10)
	m.connection.snapshot.LogArchive, m.connection.snapshot.LogCount, m.logs.filter = path, 10, "needle"
	queued := m.searchArchive(0)()
	m.logs.offset = 2
	m.logs.resetSession()
	m.Update(queued)
	if m.archivedLogs() || m.logs.archive.loading() || m.logs.offset != 0 {
		t.Fatal("a previous session's result changed the new log page")
	}
	if m.logs.filter != "needle" {
		t.Fatal("new session lost the search query")
	}
}

func TestScrolledArchiveKeepsItsPageAndPaginationWhileStreaming(t *testing.T) {
	for _, tc := range []struct{ skip, offset int }{{0, 42}, {400, 42}, {400, 0}} {
		t.Run(fmt.Sprintf("skip%d-offset%d", tc.skip, tc.offset), func(t *testing.T) {
			m := newTestModel(t)
			m.page, m.width, m.height = Logs, 120, 30
			path := filepath.Join(t.TempDir(), "session.log")
			appendArchiveLines(t, path, 0, 1001)
			m.connection.snapshot.LogArchive, m.connection.snapshot.LogCount, m.logs.filter = path, 1001, "needle"
			m.Update(m.searchArchive(tc.skip)())
			m.logs.offset = tc.offset
			before := m.logBody(m.logWidth(), m.navigationRows()+1)
			appendArchiveLines(t, path, 1001, 1011)
			m.connection.snapshot.LogCount = 1011
			if cmd := m.refreshArchiveSearch(); cmd != nil {
				m.Update(cmd())
			}
			if m.logBody(m.logWidth(), m.navigationRows()+1) != before {
				t.Fatal("new matches moved the page being read")
			}
			apply := func(cmd tea.Cmd) {
				t.Helper()
				if cmd == nil {
					t.Fatal("missing archive page command")
				}
				m.Update(cmd())
			}
			apply(m.pageKey("home"))
			appendArchiveLines(t, path, 1011, 1021)
			m.connection.snapshot.LogCount = 1021
			var matches []string
			for {
				matches = append(matches, m.logs.archive.result.Lines...)
				if m.logs.archive.result.Skip == 0 {
					break
				}
				m.logs.offset = 0
				apply(m.pageKey("j"))
			}
			if len(matches) != 1001 {
				t.Fatalf("pagination changed its snapshot: got %d matches", len(matches))
			}
			for i, line := range matches {
				if line != fmt.Sprintf("needle %04d", i) {
					t.Fatalf("match %d was skipped or repeated: %q", i, line)
				}
			}
			apply(m.pageKey("G"))
			if m.logs.offset != 0 || m.logs.archive.result.Skip != 0 ||
				m.logs.archive.result.Matches != 1021 ||
				!strings.Contains(m.logBody(m.logWidth(), m.navigationRows()+1), "needle 1020") {
				t.Fatal("G did not resume following the latest matches")
			}
		})
	}
}

func TestScrollingDiscardsAnInflightArchiveRefresh(t *testing.T) {
	m := newTestModel(t)
	m.page, m.width, m.height = Logs, 120, 30
	path := filepath.Join(t.TempDir(), "session.log")
	appendArchiveLines(t, path, 0, 1001)
	m.connection.snapshot.LogArchive, m.connection.snapshot.LogCount, m.logs.filter = path, 1001, "needle"
	m.Update(m.searchArchive(0)())
	appendArchiveLines(t, path, 1001, 1011)
	m.connection.snapshot.LogCount = 1011
	pending := m.refreshArchiveSearch()
	if pending == nil {
		t.Fatal("live search did not refresh")
	}
	// The scan may already have completed while its result waits in Tea's queue.
	result := pending()
	press(m, 'k')
	before := m.logBody(m.logWidth(), m.navigationRows()+1)
	m.Update(result)
	if m.logs.archive.loading() || m.logs.archive.result.Matches != 1001 ||
		m.logBody(m.logWidth(), m.navigationRows()+1) != before {
		t.Fatal("an earlier live refresh replaced the scrolled page")
	}
	if m.refreshArchiveSearch() != nil {
		t.Fatal("a paused search started refreshing again")
	}
}

func TestPauseFreezesLiveBufferAndResumesAtTail(t *testing.T) {
	m, b := newLogStreamModel(t, []string{"original entry"})
	m.width, m.height = 100, 30
	m.Update(tickMsg{})
	press(m, 'p')
	b.snapshot.Logs[0] = "newest entry"
	b.snapshot.LogCount += 500
	m.Update(tickMsg{})
	view := m.logsView(96, 20)
	if !strings.Contains(view, "original entry") || !strings.Contains(view, "+500 new") ||
		strings.Contains(view, "newest entry") {
		t.Fatal(view)
	}
	press(m, 'G')
	if m.logs.paused != nil || !strings.Contains(m.logsView(96, 20), "newest entry") {
		t.Fatal("G did not follow")
	}
}

func TestPauseSearchKeepsArchiveBoundary(t *testing.T) {
	m := newTestModel(t)
	m.page, m.width, m.height = Logs, 120, 30
	path := filepath.Join(t.TempDir(), "archive.log")
	appendArchiveLines(t, path, 0, 401)
	m.connection.snapshot.LogArchive, m.connection.snapshot.LogCount, m.logs.filter = path, 401, "needle"
	m.Update(m.searchArchive(0)())
	press(m, 'p')
	appendArchiveLines(t, path, 401, 411)
	m.connection.snapshot.LogCount = 411
	if m.refreshArchiveSearch() != nil {
		t.Fatal("paused scan restarted")
	}
	m.Update(m.pageKey("p")())
	if m.logs.archive.result.Matches != 411 || m.logs.paused != nil {
		t.Fatal("resume missed entries")
	}
}
