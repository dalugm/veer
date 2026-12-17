package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/session"
)

type profileState struct {
	cursor    int
	filter    string
	source    sourceFilter
	modes     profileModes
	latencies map[string]time.Duration
}

func (m *Model) visibleProfiles() []int {
	query := strings.ToLower(strings.TrimSpace(m.profiles.filter))
	indices := make([]int, 0, len(m.config.Profiles))
	for i, p := range m.config.Profiles {
		if !m.profiles.source.matches(p.SubscriptionID) {
			continue
		}
		if query != "" {
			mode, source := m.profileLabels(p)
			if !strings.Contains(
				strings.ToLower(
					safe(strings.Join([]string{p.Name, p.Engine, p.Path, source, mode}, " ")),
				),
				query,
			) {
				continue
			}
		}
		indices = append(indices, i)
	}
	return indices
}

func (m *Model) restoreProfileCursor(id string) {
	m.profiles.cursor = min(m.profiles.cursor, len(m.config.Profiles)-1)
	if id != "" {
		for i, p := range m.config.Profiles {
			if p.ID == id {
				m.profiles.cursor = i
				break
			}
		}
	}
	m.ensureProfileCursor()
}

func (m *Model) ensureProfileCursor() {
	indices := m.visibleProfiles()
	if len(indices) == 0 {
		m.profiles.cursor = -1
		return
	}
	if !slices.Contains(indices, m.profiles.cursor) {
		m.profiles.cursor = indices[0]
	}
}

func (m *Model) hasFocusedProfile() bool {
	return m.profiles.cursor >= 0 && m.profiles.cursor < len(m.config.Profiles) &&
		slices.Contains(m.visibleProfiles(), m.profiles.cursor)
}

func (m *Model) profileHeader(w, total int) (string, []sourceHit) {
	count := fmt.Sprintf("%d profiles", total)
	if total == 1 {
		count = "1 profile"
	}
	if m.profiles.filter != "" || m.profiles.source != (sourceFilter{}) {
		count = fmt.Sprintf("%d/%d", total, len(m.config.Profiles))
	}
	if m.profiles.filter != "" {
		count = clip("/ "+safe(m.profiles.filter), w/3) + "  " + count
	}
	left := keySearch.action("Search profiles")
	var hits []sourceHit
	if len(m.config.Subscriptions) != 0 {
		left, hits = m.sourceBar(w - ansi.StringWidth(count) - 2)
	}
	return spread(left, faint.Render("  "+count), w), hits
}

func (m *Model) profileWindow(indices []int, rows int) []int {
	position := slices.Index(indices, m.profiles.cursor)
	start := max(0, position-rows+1)
	return indices[start:min(len(indices), start+rows)]
}

func (m *Model) profileBody(w, h int) string {
	indices := m.visibleProfiles()
	header, _ := m.profileHeader(w, len(indices))
	lines := []string{header}
	if len(indices) == 0 {
		if len(m.config.Profiles) == 0 {
			lines = append(
				lines,
				promptBlock(
					w,
					h-1,
					strong.Render("No profiles yet"),
					"",
					keyAdd.action("Add config")+"   "+keySubscribe.action("Import subscription"),
				),
			)
		} else {
			lines = append(
				lines,
				promptBlock(w, h-1, "No matching profiles.", keyCancel.action("Clear filters")),
			)
		}
		return strings.Join(lines, "\n")
	}
	nameWidth := min(34, w*24/100)
	sourceWidth := min(24, max(8, w/7))
	const modeWidth, statusWidth = 6, 9
	pathWidth := w - nameWidth - modeWidth - statusWidth - sourceWidth - 8
	showTCP := w >= 90 && len(m.profiles.latencies) > 0
	const tcpWidth = 10
	if showTCP {
		pathWidth -= tcpWidth + 2
	}
	latency := func(id string) string {
		if elapsed, ok := m.profiles.latencies[id]; ok {
			return fmt.Sprintf("%.1f ms", float64(elapsed)/float64(time.Millisecond))
		}
		return ""
	}
	column := func(text string, width int) string {
		return lipgloss.NewStyle().Width(width).Render(clip(text, width))
	}
	columns := func(name, mode, status, tcp, source, path string) string {
		fields := []string{
			column(name, nameWidth),
			column(mode, modeWidth),
			column(status, statusWidth),
		}
		if showTCP {
			fields = append(fields, column(tcp, tcpWidth))
		}
		fields = append(fields, column(source, sourceWidth), profilePath(path, pathWidth))
		return strings.Join(fields, "  ")
	}
	lines = append(
		lines,
		faint.Render(columns("  NAME", "MODE", "STATUS", "TCP", "SOURCE", "CONFIG PATH")),
	)
	focused := focusRow.Width(w)
	for _, i := range m.profileWindow(indices, max(1, h-5)) {
		p := m.config.Profiles[i]
		mode, source := m.profileLabels(p)
		isFocused := i == m.profiles.cursor
		status := ""
		if m.connection.active != nil && m.connection.snapshot.State == session.Running &&
			p.ID == m.connection.active.profile.ID {
			status = "● Running"
			// A nested style resets the row's background after the status.
			if !isFocused {
				status = accent.Render(status)
			}
		} else if p.ID != "" &&
			p.ID == m.config.Selected {
			status = "Selected"
		}
		mark := "  "
		if isFocused {
			mark = focusMarker
		}
		name := safe(p.Name)
		if p.SubscriptionID != "" {
			name = strings.TrimPrefix(name, source+" / ")
		}
		line := columns(mark+name, mode, status, latency(p.ID), source, p.Path)
		if isFocused {
			line = focused.Render(line)
		}
		lines = append(lines, line)
	}
	if slices.Contains(indices, m.profiles.cursor) {
		p := m.config.Profiles[m.profiles.cursor]
		label := faint.Render("Focused  ") + strong.Render(safe(p.Name))
		actions := keyLatency.styledHint() + "   " + keyDetails.styledHint()
		if value := latency(p.ID); !showTCP && value != "" {
			actions = accent.Render("TCP "+value) + "   " + actions
		}
		if source, ok := m.config.Subscription(p.SubscriptionID); ok {
			if source.UpdatedAt > 0 {
				label += faint.Render(
					" · Updated " + time.Unix(source.UpdatedAt, 0).Format("2006-01-02 15:04"),
				)
			}
			actions += "   " + keyRefresh.styledHint()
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
