package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

type sourceFilter struct {
	local bool
	id    string
}

func (f sourceFilter) matches(id string) bool {
	if f.local {
		return id == ""
	}
	return f.id == "" || f.id == id
}

type sourceChoice struct {
	filter sourceFilter
	name   string
}

func (m *Model) sources() ([]sourceChoice, int) {
	choices := []sourceChoice{{name: "All"}, {name: "Local", filter: sourceFilter{local: true}}}
	active := 0
	if m.profiles.source.local {
		active = 1
	}
	for _, source := range m.config.Subscriptions {
		if m.profiles.source.id == source.ID {
			active = len(choices)
		}
		choices = append(choices, sourceChoice{sourceFilter{id: source.ID}, safe(source.Name)})
	}
	return choices, active
}

func (m *Model) setSource(filter sourceFilter) {
	m.profiles.source = filter
	m.pendingG = false
	m.ensureProfileCursor()
}

func (m *Model) moveSource(delta int) {
	if len(m.config.Subscriptions) == 0 {
		return
	}
	choices, active := m.sources()
	m.setSource(choices[(active+delta+len(choices))%len(choices)].filter)
}

type sourceHit struct {
	start, end int
	filter     sourceFilter
}

// Use terminal cell widths for rendering and hit testing, including CJK names.
func (m *Model) sourceBar(width int) (string, []sourceHit) {
	choices, active := m.sources()
	prefix := "Source " + keySourcePrev.Help().Key + " " + keySourceNext.Help().Key + "  "
	available := max(1, width-len(prefix))
	labels := make([]string, len(choices))
	for i, choice := range choices {
		labels[i] = choiceLabel(clip(choice.name, min(24, max(1, available-2))), i == active)
	}
	first := active
	used := ansi.StringWidth(labels[first])
	for first > 0 && used+2+ansi.StringWidth(labels[first-1]) <= available {
		first--
		used += 2 + ansi.StringWidth(labels[first])
	}
	var bar strings.Builder
	bar.WriteString(faint.Render(prefix))
	x := len(prefix)
	var hits []sourceHit
	for i := first; i < len(choices); i++ {
		end := x + ansi.StringWidth(labels[i])
		if end > width {
			break
		}
		if i != first {
			bar.WriteString("  ")
		}
		bar.WriteString(labels[i])
		hits = append(hits, sourceHit{x, end, choices[i].filter})
		x = end + 2
	}
	return bar.String(), hits
}
