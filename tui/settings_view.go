package tui

import (
	"runtime"
	"strings"
)

func (m *Model) dnsDescription() string {
	if runtime.GOOS == "linux" && m.connection.info.TUN && m.connection.info.TUNSystemDNS {
		return "Core-managed · TUN gateway"
	}
	switch m.config.DNSMode {
	case "off":
		return "Off (system unchanged)"
	case "custom":
		return "Custom · " + safe(m.config.DNS)
	default:
		if runtime.GOOS == "windows" {
			return "Automatic · core-managed (system unchanged)"
		}
		return "Automatic · 1.1.1.1, 8.8.8.8"
	}
}

func (m *Model) toolsView(w, h int) string {
	width := w - 4
	version := strong.Render(m.versionLabel(m.version))
	update := actionHint("u", "Update Xray")
	lines := []string{spread(version, "  "+update, width)}
	if h >= 12 {
		lines = []string{
			spread(strong.Render("XRAY"), update, width),
			fieldRow("Installed", version),
			fieldRow("Channel", m.updateChannelLabel()),
		}
	}
	if h >= 14 {
		lines = append(lines, "")
	}
	lines = append(lines, panelRule(width))
	if h >= 14 {
		lines = append(lines, "")
	}
	lines = append(
		lines,
		spread(strong.Render("GEO ASSETS"), actionHint("g", "Update Geo assets"), width),
		m.geoAssetsView(width),
	)
	return box("TOOLS", strings.Join(lines, "\n"), w, h)
}

func (m *Model) settingsView(w, h int) string {
	width := w - 4
	service := safe(m.config.NetworkService)
	if service == "" {
		service = "Automatic (active default route)"
	}
	lines := []string{}
	if h >= 13 {
		lines = append(lines, strong.Render("XRAY"))
	}
	lines = append(lines,
		fieldRow("Executable", profilePath(m.config.EnginePath, width-fieldWidth)),
		fieldRow("Installed", strong.Render(m.versionLabel(m.version))),
		fieldRow("Geo assets", profilePath(m.geo.dir, width-fieldWidth)),
	)
	if h >= 13 {
		heading := strong.Render("NETWORK")
		if m.connection.active != nil {
			heading = spread(heading, faint.Render("Applies on next connection"), width)
		}
		lines = append(lines, panelRule(width), heading)
	}
	lines = append(lines,
		fieldRow("TUN DNS", m.dnsDescription()),
		fieldRow("Service", service),
	)
	if h >= 14 {
		lines = append(lines, panelRule(width))
	}
	lines = append(lines, fieldRow("Saved to", profilePath(m.path, width-fieldWidth)))
	return box("SETTINGS", strings.Join(lines, "\n"), w, h)
}
