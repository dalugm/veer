package tui

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

// GitHub bodies are untrusted. Keep line breaks, strip terminal sequences
// and display links as plain text without fetching any embedded resources.
func noteLines(text string, width int) []string {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r == '\t':
			return ' '
		case unicode.IsControl(r), unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, ansi.Strip(text))
	text = strings.TrimSpace(text)
	if text == "" {
		return []string{"No release notes provided."}
	}
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "#") && strings.HasPrefix(strings.TrimLeft(line, "#"), " "):
			line = strings.TrimSpace(strings.TrimLeft(line, "#"))
		case strings.HasPrefix(line, "- "), strings.HasPrefix(line, "* "):
			line = "• " + line[2:]
		}
		if rest, ok := strings.CutPrefix(line, "**"); ok {
			if label, tail, ok := strings.Cut(rest, "**"); ok {
				line = label + tail
			}
		}
		lines[i] = line
	}
	return strings.Split(ansi.Wrap(strings.Join(lines, "\n"), max(1, width), ""), "\n")
}

func (m *Model) scrollNotes(key string) {
	release := m.updates.selected()
	if release == nil {
		return
	}
	l := m.releaseLayout(m.width-2, m.height-8)
	if l.notesWidth == 0 {
		return
	}
	limit := max(0, len(noteLines(release.Notes, l.notesWidth))-l.rows)
	m.updates.notesOffset = scrollPosition(key, min(limit, m.updates.notesOffset), l.rows, limit)
}

func (m *Model) releaseNotes(width, rows int) []string {
	release := m.updates.selected()
	body := noteLines(release.Notes, width)
	start := min(m.updates.notesOffset, max(0, len(body)-rows))
	end := min(start+rows, len(body))
	title := "RELEASE NOTES  " + safe(release.Version)
	action := keyNotes.Help().Key + " expand"
	if m.updates.notesOpen {
		action = keyBack.hint()
	}
	if len(body) > rows {
		action = fmt.Sprintf("%d/%d   %s", end, len(body), action)
	}
	head := spread(strong.Render(title), faint.Render("  "+action), width)
	return append([]string{head}, body[start:end]...)
}
