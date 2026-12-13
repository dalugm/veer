package tui

import (
	"fmt"
	"strings"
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

func (m *Model) updateView(w, h int) string {
	width := w - 4
	preview := m.updateChannelLabel() == "Preview"
	version := strong.Render(
		"Xray " + safe(m.installedVersion()) + " · " + m.versionChannelLabel(m.version),
	)
	channel := choiceLabel("Stable", !preview) + "   " + choiceLabel("Preview", preview)
	details := []string{fieldRow("Installed", version)}
	if m.activeConnection != nil && h >= 12 {
		details = append(details, fieldRow("Running", m.versionLabel(m.activeConnection.version)))
	}
	details = append(details, fieldRow("Channel", channel))
	if m.availableBackup() != "" {
		details = append(details, fieldRow("Backup", actionHint("b", "Restore previous version")))
	}
	details = append(details, panelRule(width))
	rows := h - 4 - len(details)
	if count := len(m.updates.releases); count > 0 {
		heading := fmt.Sprintf("RELEASES    %d/%d", m.updates.cursor+1, count)
		actions := actionHint("r", "check") + "   " + actionHint("Enter", "install")
		details = append(details, spread(strong.Render(heading), actions, width))
		details = append(details, m.releaseList(width, rows-1)...)
	} else {
		details = append(details, m.releasePrompt(width, rows, preview))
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
	case m.busy && m.downloads != nil:
		return promptBlock(width, rows, accent.Render(safe(m.busyLabel)))
	case m.updates.checking():
		return promptBlock(width, rows, accent.Render(status))
	case status == "":
		scope := "Stable releases only"
		if preview {
			scope = "Stable and pre-release versions"
		}
		return promptBlock(width, rows, actionHint("r", "Check for releases"), faint.Render(scope))
	default:
		return promptBlock(width, rows, strong.Render(status), actionHint("r", "Check again"))
	}
}

func (m *Model) releaseList(width, rows int) []string {
	count := len(m.updates.releases)
	rows = max(1, rows)
	start := max(0, m.updates.cursor-rows+1)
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
