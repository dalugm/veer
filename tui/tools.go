package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

const (
	toolXray = iota
	toolGeo
	toolCount
)

func (m *Model) openTool() tea.Cmd {
	m.notice, m.bad = "", false
	switch m.toolCursor {
	case toolXray:
		m.updates.open = true
		if !m.updates.checking() {
			return m.checkUpdate()
		}
	case toolGeo:
		return m.openGeo()
	}
	return nil
}

// Heights are relative to the inside of the Tools panel.
func toolLayout(rows int) (xrayRows, geoStart int) {
	switch {
	case rows >= 10:
		return 3, 6
	case rows >= 8:
		return 3, 4
	default:
		return 1, 2
	}
}

func (m *Model) toolsView(w, h int) string {
	width := w - 4
	xrayRows, geoStart := toolLayout(h - 4)
	heading := func(index int, label, detail string) string {
		if index == m.toolCursor {
			return focusRow.Render(spread(focusMarker+label, detail, width))
		}
		return spread(strong.Render("  "+label), faint.Render(detail), width)
	}

	lines := make([]string, geoStart)
	version := versionLabel(m.version)
	channel := m.updateChannelLabel()
	if xrayRows == 1 {
		detail := clip(version, width-ansi.StringWidth(channel)-20) + "  /  " + channel
		lines[0] = heading(toolXray, "Update Xray", detail)
	} else {
		lines[0] = heading(toolXray, "Update Xray", "")
		lines[1] = fieldRow("Installed", strong.Render(version))
		lines[2] = fieldRow("Channel", channel)
	}
	lines[(xrayRows+geoStart)/2] = panelRule(width)
	lines = append(lines,
		heading(toolGeo, "Update Geo assets", geoRulesets[m.geoRulesetIndex()].label),
		m.geoAssetsView(width),
	)
	return box("TOOLS", strings.Join(lines, "\n"), w, h)
}
