package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

func (m *Model) helpView(w, h int) string {
	title := "KEYBOARD · " + pageNames[m.page]
	var lines []string
	if m.form != nil && m.form.kind == "geo" {
		title = "KEYBOARD · GEO UPDATE"
		lines = []string{
			"↑/↓ or j/k   Move between ruleset and mirror",
			"←/→ or h/l   Change the focused option",
			"Enter / Ctrl+S   Download selected ruleset",
			"Esc          Cancel operation / back",
		}
	} else if m.updates.open {
		title = "KEYBOARD · XRAY UPDATE"
		lines = []string{
			"Click / 1–5  Switch pages; keep operation running",
			"↑/↓ or j/k   Move between versions",
			"←/→ or h/l   Stable / Preview channel",
			"r            Check releases",
			"Home / End   First / last version",
			"Ctrl+d/u     Half page down/up",
			"Ctrl+f/b     Full page down/up",
			"Enter        Confirm download and install",
			"b            Restore previous core",
			"Esc          Cancel operation / back",
		}
	} else {
		lines = []string{
			"h/l or 1–5   Switch pages",
			"Tab/Shift+Tab  Switch to next/previous page",
			"↑/↓ or j/k   Move row or scroll current page",
			"gg / G       First / last row; G follows logs",
			"Ctrl+d/u     Half page down/up",
			"Ctrl+f/b     Full page down/up",
			"",
		}
		switch m.page {
		case Profiles:
			lines = append(lines, "/ search · Enter select · Esc clear search",
				"a add · u subscribe · r refresh subscription",
				"e edit · d remove profile/subscription · y QR · i details",
				"c connect selected profile · s stop")
		case Logs:
			lines = append(lines, "/ search · Enter apply · Esc clear search",
				"c connect · s stop · a add profile",
				"Log messages wrap inside the message column.",
				"G resumes following the latest output.")
		case Tools:
			lines = append(lines, "g update Geo assets · u update Xray",
				"c connect · s stop · a add profile",
				"v check core version")
		case Settings:
			lines = append(lines, "e edit settings · v check core version",
				"c connect · s stop · a add profile",
				"Forms: Tab next · Ctrl+S save · Esc cancel")
		default:
			lines = append(lines, "c connect · r restart · s stop · a add profile",
				"y share active profile as QR · v core version",
				"i connection details · Tab next page")
		}
	}
	lines = append(lines, "Esc / q / ? close help · Ctrl+C stop and quit")
	content := box(
		title,
		strings.Join(lines, "\n"),
		min(w-2, 76),
		16,
	)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}
