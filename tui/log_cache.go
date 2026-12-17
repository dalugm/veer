package tui

import (
	"slices"
	"strings"

	"github.com/dalugm/veer/session"
)

// logLayout retains only the current live buffer or one archive page.
// starts maps source boundaries to wrapped rows, including filtered entries.
type logLayout struct {
	width   int
	query   string
	lines   []string
	starts  []int
	rows    []string
	matches int
	byText  map[string]*cachedLog
}

// Filtering uses the whole sanitized line, including time, level and source.
// A resize only invalidates wrapping. A new query can reuse both layers.
type cachedLog struct {
	entry      logEntry
	searchable string
	width      int
	rows       []string
}

func (line *cachedLog) render(raw, query string, width int) []string {
	if query != "" {
		if line.searchable == "" {
			line.searchable = strings.ToLower(safe(raw))
		}
		if !strings.Contains(line.searchable, query) {
			return nil
		}
	}
	if line.rows == nil {
		line.entry = parseLog(raw)
	}
	if line.rows == nil || line.width != width {
		line.width = width
		line.rows = line.entry.wrap(width)
	}
	return line.rows
}

func (l *logState) layout(s session.Snapshot, width int) *logLayout {
	lines := l.entries(s)
	query := strings.ToLower(strings.TrimSpace(l.filter))
	old := &l.cache
	if old.width == width && old.query == query && slices.Equal(old.lines, lines) &&
		old.starts != nil {
		return old
	}
	next := logLayout{
		width: width, query: query, lines: slices.Clone(lines),
		starts: make([]int, len(lines)+1), rows: make([]string, 0, len(lines)),
		byText: make(map[string]*cachedLog, len(lines)),
	}
	for i, raw := range lines {
		next.starts[i] = len(next.rows)
		line := old.byText[raw]
		if line == nil {
			line = next.byText[raw]
			if line == nil {
				line = &cachedLog{}
			}
		}
		next.byText[raw] = line
		rows := line.render(raw, query, width)
		if len(rows) > 0 {
			next.matches++
		}
		next.rows = append(next.rows, rows...)
	}
	next.starts[len(lines)] = len(next.rows)
	l.cache = next
	return &l.cache
}
