package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
)

func (m *Model) updateChannelLabel() string {
	channel := m.config.CoreUpdateChannel
	if m.updates.pendingChannel != "" {
		channel = m.updates.pendingChannel
	}
	if channel == "preview" {
		return "Preview"
	}
	return "Stable"
}

func (m *Model) updateDetails(h int) []string {
	preview := m.updateChannelLabel() == "Preview"
	version := strong.Render(
		"Xray " + safe(m.installedVersion()) + " · " + m.versionChannelLabel(m.version),
	)
	channel := choiceLabel("Stable", !preview) + "   " + choiceLabel("Preview", preview)
	details := []string{fieldRow("Installed", version)}
	if m.connection.active != nil && h >= 12 {
		details = append(details, fieldRow("Running", m.versionLabel(m.connection.active.version)))
	}
	details = append(details, fieldRow("Channel", channel))
	if m.availableBackup() != "" {
		details = append(details, fieldRow("Backup", keyRestore.action("Restore previous version")))
	}
	return details
}

type releaseLayout struct {
	listWidth, notesWidth int
	first, rows, top      int
}

func (m *Model) releaseLayout(w, h int) releaseLayout {
	width := w - 4
	if m.updates.notesOpen {
		return releaseLayout{notesWidth: max(1, width), rows: max(1, h-5), top: 1}
	}
	top := len(m.updateDetails(h)) + 2 // separator and column heading
	rows := max(1, h-4-top)
	l := releaseLayout{
		listWidth: width,
		first:     max(0, m.updates.cursor-rows+1),
		rows:      rows,
		top:       top,
	}
	if width >= 88 && rows >= 3 {
		l.listWidth = min(46, width*2/5)
		l.notesWidth = width - l.listWidth - 3
	}
	return l
}

func (m *Model) updateView(w, h int) string {
	width := w - 4
	l := m.releaseLayout(w, h)
	if m.updates.notesOpen && m.updates.selected() != nil {
		return box("XRAY UPDATE", strings.Join(m.releaseNotes(l.notesWidth, l.rows), "\n"), w, h)
	}
	details := append(m.updateDetails(h), panelRule(width))
	if count := len(m.updates.releases); count > 0 {
		heading := fmt.Sprintf("RELEASES  %d/%d", m.updates.cursor+1, count)
		actions := keyInstall.styledHint()
		if l.notesWidth == 0 {
			actions = keyCheck.hint() + "  " + keyNotes.hint() + "  " + actions
		}
		head := spread(strong.Render(heading), "  "+actions, l.listWidth)
		list := append([]string{head}, m.releaseList(l)...)
		if l.notesWidth > 0 {
			notes := m.releaseNotes(l.notesWidth, l.rows)
			for i := 0; i <= l.rows; i++ {
				var left, right string
				if i < len(list) {
					left = list[i]
				}
				if i < len(notes) {
					right = notes[i]
				}
				details = append(
					details,
					lipgloss.NewStyle().Width(l.listWidth).Render(left)+faint.Render(" │ ")+right,
				)
			}
		} else {
			details = append(details, list...)
		}
	} else {
		details = append(
			details,
			m.releasePrompt(width, h-4-len(details), m.updateChannelLabel() == "Preview"),
		)
	}
	return box("XRAY UPDATE", strings.Join(details, "\n"), w, h)
}

func (m *Model) releasePrompt(width, rows int, preview bool) string {
	status := safe(m.updates.status)
	switch m.updates.activation {
	case awaitingRestart:
		status = "Updated to " + m.installedVersion() + ". Restart connection to apply."
	case readyToConnect:
		status = "Updated to " + m.installedVersion() + ". Ready to connect."
	case updateActive:
		status = "Updated to " + m.installedVersion() + ". Active."
	}
	switch {
	case m.op.busy && m.op.downloads != nil:
		return promptBlock(width, rows, accent.Render(safe(m.op.label)))
	case m.updates.checking():
		return promptBlock(width, rows, accent.Render(status))
	case status == "":
		scope := "Stable releases only"
		if preview {
			scope = "Stable and pre-release versions"
		}
		return promptBlock(width, rows, keyCheck.action("Check for releases"), faint.Render(scope))
	default:
		return promptBlock(width, rows, strong.Render(status), keyCheck.action("Check again"))
	}
}

func (m *Model) releaseList(l releaseLayout) []string {
	count := len(m.updates.releases)
	width, rows, start := l.listWidth, l.rows, l.first
	focused := focusRow.Width(width)
	var lines []string
	for i := start; i < min(count, start+rows); i++ {
		release := m.updates.releases[i]
		channel := "Stable"
		if release.Prerelease {
			channel = "Preview"
		}
		row := fmt.Sprintf("%-18s  %s", safe(release.Version), channel)
		if i == m.updates.cursor {
			row = focused.Render(clip(focusMarker+row, width))
		} else {
			row = "  " + row
		}
		lines = append(lines, row)
	}
	return lines
}
