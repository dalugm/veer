package tui

import (
	"fmt"
	"slices"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func (m *Model) visibleProfiles() []int {
	query := strings.ToLower(strings.TrimSpace(m.profileFilter))
	indices := make([]int, 0, len(m.config.Profiles))
	for i, p := range m.config.Profiles {
		if query == "" ||
			strings.Contains(strings.ToLower(safe(p.Name+" "+p.Engine+" "+p.Path)), query) {
			indices = append(indices, i)
		}
	}
	return indices
}

func (m *Model) restoreProfileCursor(id string) {
	m.cursor = min(m.cursor, len(m.config.Profiles)-1)
	if id != "" {
		for i, p := range m.config.Profiles {
			if p.ID == id {
				m.cursor = i
				break
			}
		}
	}
	m.ensureProfileCursor()
}

func (m *Model) ensureProfileCursor() {
	indices := m.visibleProfiles()
	if len(indices) == 0 {
		m.cursor = -1
		return
	}
	if !slices.Contains(indices, m.cursor) {
		m.cursor = indices[0]
	}
}

func (m *Model) hasFocusedProfile() bool {
	return m.cursor >= 0 && m.cursor < len(m.config.Profiles) &&
		slices.Contains(m.visibleProfiles(), m.cursor)
}

func (m *Model) profileBody(w, h int) string {
	indices := m.visibleProfiles()
	count := fmt.Sprintf("%d profiles", len(indices))
	if len(indices) == 1 {
		count = "1 profile"
	}
	search := actionHint("/", "Search profiles")
	if m.profileFilter != "" {
		search = "/ " + safe(m.profileFilter) + "  · Esc clear"
		count = fmt.Sprintf("%d of %d profiles", len(indices), len(m.config.Profiles))
	}
	lines := []string{spread(faint.Render(search), faint.Render("  "+count), w)}
	if len(indices) == 0 {
		if len(m.config.Profiles) == 0 {
			lines = append(
				lines,
				promptBlock(
					w,
					h-1,
					strong.Render("No profiles yet"),
					"",
					actionHint("a", "Add config")+"   "+actionHint("u", "Import subscription"),
				),
			)
		} else {
			lines = append(
				lines,
				promptBlock(w, h-1, "No matching profiles.", actionHint("Esc", "Clear search")),
			)
		}
		return strings.Join(lines, "\n")
	}
	nameWidth := min(38, w/3)
	const engineWidth, statusWidth = 6, 8
	pathWidth := w - nameWidth - engineWidth - statusWidth - 6
	nameColumn := lipgloss.NewStyle().Width(nameWidth)
	engineColumn := lipgloss.NewStyle().Width(engineWidth)
	statusColumn := lipgloss.NewStyle().Width(statusWidth)
	columns := func(name, engine, status, path string) string {
		return nameColumn.Render(clip(safe(name), nameWidth)) + "  " +
			engineColumn.Render(clip(safe(engine), engineWidth)) + "  " +
			statusColumn.Render(status) + "  " + profilePath(path, pathWidth)
	}
	lines = append(lines, faint.Render(columns("  NAME", "ENGINE", "STATUS", "CONFIG PATH")))
	rows := max(1, h-5)
	position := slices.Index(indices, m.cursor)
	start := max(0, position-rows+1)
	focused := focusRow.Width(w)
	for _, i := range indices[start:min(len(indices), start+rows)] {
		p := m.config.Profiles[i]
		status := ""
		if p.ID == m.config.Selected {
			status = "Selected"
		}
		mark := "  "
		if i == m.cursor {
			mark = focusMarker
		}
		line := columns(mark+p.Name, p.Engine, status, p.Path)
		if i == m.cursor {
			line = focused.Render(line)
		}
		lines = append(lines, line)
	}
	if position >= 0 {
		p := m.config.Profiles[indices[position]]
		label := faint.Render("Focused  ") + strong.Render(safe(p.Name))
		actions := actionHint("i", "details")
		if source, ok := m.config.Subscription(p.SubscriptionID); ok {
			label += faint.Render(" · " + safe(source.Name))
			actions += "   " + actionHint("r", "refresh subscription")
		}
		lines = append(lines,
			panelRule(w),
			spread(label, "  "+actions, w),
			faint.Render("Config   "+profilePath(p.Path, w-9)),
		)
	}
	return strings.Join(lines, "\n")
}

func profilePath(path string, width int) string {
	path = safe(path)
	if overflow := ansi.StringWidth(path) - width; overflow > 0 {
		prefix := min(16, width/3)
		return ansi.Truncate(path, prefix, "") + ansi.TruncateLeft(path, overflow+prefix+1, "…")
	}
	return path
}

func (m *Model) profilesView(w, h int) string {
	return box("PROFILES", m.profileBody(w-4, h-4), w, h)
}
