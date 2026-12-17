package tui

import (
	"fmt"
	"regexp"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/session"
)

// logState owns the visible page, ongoing search and live scroll position.
type logState struct {
	filter  string
	offset  int
	archive archiveSearch
	pin     logPinState
}

func (l *logState) resetSession() {
	l.archive.clear()
	l.offset, l.pin = 0, logPinState{}
}

func (l *logState) entries(s session.Snapshot) []string {
	if l.archive.matches(s.LogArchive, l.filter) {
		return l.archive.result.Lines
	}
	return s.Logs
}

type logEntry struct{ time, level, source, message string }

var (
	logTime = regexp.MustCompile(
		`^(?:\d{4}[/-]\d{2}[/-]\d{2}[ T])?(\d{2}:\d{2}:\d{2})(?:[.,]\d+)?(?:Z|[+-]\d{2}:\d{2})?\s+`,
	)
	logLevel  = regexp.MustCompile(`(?i)^\[(debug|info|warning|warn|error|fatal|panic|trace)\]\s*`)
	logAccess = regexp.MustCompile(`^from \S+ (?:accepted|rejected) \S+`)
	logSource = regexp.MustCompile(`^(\[\d+\]\s*)?([A-Za-z][A-Za-z0-9_./-]*):\s*`)
)

const logPrefixWidth = 32

func parseLog(raw string) logEntry {
	entry := logEntry{time: "—", level: "—", source: "—"}
	text := safe(raw)
	for _, source := range []string{"access", "error", "access/error"} {
		if rest, ok := strings.CutPrefix(text, "["+source+"] "); ok {
			entry.source, text = source, rest
			break
		}
	}
	if match := logTime.FindStringSubmatch(text); match != nil {
		entry.time = match[1]
		text = text[len(match[0]):]
	}
	if match := logLevel.FindStringSubmatch(text); match != nil {
		entry.level = strings.ToUpper(match[1])
		if entry.level == "WARNING" {
			entry.level = "WARN"
		}
		text = text[len(match[0]):]
	}
	if entry.source == "—" && logAccess.MatchString(text) {
		entry.source = "access"
	}
	if match := logSource.FindStringSubmatch(text); match != nil {
		if entry.source == "—" {
			entry.source = match[2]
			text = match[1] + text[len(match[0]):]
		}
	}
	entry.message = text
	return entry
}

func (m *Model) logLines(w int) []string {
	logs := m.logs.entries(m.connection.snapshot)
	var rows []string
	for _, raw := range logs {
		rows = append(rows, m.logs.rows(raw, w)...)
	}
	return rows
}

// rows renders one raw log line as zero or more wrapped view rows.
func (l *logState) rows(raw string, w int) []string {
	if !l.matches(raw) {
		return nil
	}
	entry := parseLog(raw)
	shade := faint
	switch entry.level {
	case "ERROR", "FATAL", "PANIC":
		shade = lipgloss.NewStyle().Foreground(rose)
	case "WARN":
		shade = lipgloss.NewStyle().Foreground(lipgloss.Color("#E9C46A"))
	case "INFO":
		shade = accent
	}
	prefix := fmt.Sprintf("%-8s %-5s %-16s ", entry.time, entry.level, clip(entry.source, 16))
	var rows []string
	for i, part := range strings.Split(ansi.Hardwrap(entry.message, max(1, w-logPrefixWidth), false), "\n") {
		lead := strings.Repeat(" ", logPrefixWidth)
		if i == 0 {
			lead = shade.Render(prefix)
		}
		rows = append(rows, lead+base.Render(part))
	}
	return rows
}

func (m *Model) logBody(w, h int) string {
	rows := m.logLines(w)
	end := max(0, len(rows)-m.logs.offset)
	start := max(0, end-max(0, h-1))
	header := faint.Render("TIME     LEVEL SOURCE           MESSAGE")
	if m.connection.snapshot.LogError != "" {
		header += "\n" + faint.Render(safe(m.connection.snapshot.LogError))
	}
	if len(rows) == 0 {
		if m.logs.filter != "" {
			return header + "\n\n" + faint.Render("No matching logs. Press / to edit the search.")
		}
		return header + "\n\n" + faint.Render("No engine logs yet. Connect a profile.")
	}
	return header + "\n" + strings.Join(rows[start:end], "\n")
}

func (m *Model) logsView(w, h int) string {
	mode := "LIVE"
	if m.logs.offset > 0 || (m.archivedLogs() && m.logs.archive.result.Skip > 0) {
		mode = "SCROLLED · G follow"
	}
	if m.logs.filter != "" {
		matches := 0
		total := len(m.connection.snapshot.Logs)
		if m.archivedLogs() {
			matches = m.logs.archive.result.Matches
			total = int(m.logs.archive.count)
		} else {
			for _, line := range m.connection.snapshot.Logs {
				if m.logs.matches(line) {
					matches++
				}
			}
		}
		mode += fmt.Sprintf(
			" · / %s · %d/%d",
			clip(safe(m.logs.filter), 24),
			matches,
			total,
		)
		if m.archivedLogs() && matches > 0 {
			end := matches - m.logs.archive.result.Skip
			mode += fmt.Sprintf(" · %d–%d", max(1, end-len(m.logs.archive.result.Lines)+1), end)
		}
		if m.logs.archive.loading() {
			mode += " · Searching…"
		}
	}
	return box("ENGINE LOGS  /  "+mode, m.logBody(w-4, h-4), w, h)
}

func (l *logState) matches(line string) bool {
	return strings.Contains(
		strings.ToLower(safe(line)),
		strings.ToLower(strings.TrimSpace(l.filter)),
	)
}

// logPinState remembers the tail of the log buffer already accounted for by
// the current scroll offset, so later refreshes can measure what was appended.
type logPinState struct {
	count uint64
	width int
}

// Keep scrolled logs pinned as new rows arrive. At offset zero the view
// follows the live tail.
func (l *logState) observe(s session.Snapshot, width, height int) {
	pin := l.pin
	l.pin = logPinState{count: s.LogCount, width: width}
	if l.offset <= 0 || l.archive.matches(s.LogArchive, l.filter) {
		return
	}
	if width == pin.width && s.LogCount >= pin.count {
		added := min(uint64(len(s.Logs)), s.LogCount-pin.count)
		l.offset += l.countRows(s.Logs[len(s.Logs)-int(added):], width)
	}
	// Once pinned entries are evicted, show the oldest retained page.
	l.offset = min(l.offset, l.maxOffset(s, width, height))
}

func (l *logState) maxOffset(s session.Snapshot, width, height int) int {
	return max(0, l.countRows(l.entries(s), width)-height)
}

func (l *logState) countRows(lines []string, w int) int {
	rows := 0
	for _, raw := range lines {
		rows += len(l.rows(raw, w))
	}
	return rows
}
