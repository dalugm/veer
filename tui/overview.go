package tui

import (
	"fmt"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

// Keep only the display data for the active connection. Settings and
// subscription refreshes can change the next launch while Xray is running.
type connectionDetails struct {
	profile              settings.Profile
	source               settings.Subscription
	info                 engine.Info
	binary, dns, version string
}

func (m *Model) selectedDetails() connectionDetails {
	p, _ := m.config.Active()
	source, _ := m.config.Subscription(p.SubscriptionID)
	source.URL = ""
	return connectionDetails{
		profile: p,
		source:  source,
		info:    m.connection.info,
		binary:  m.config.EnginePath,
		dns:     m.dnsDescription(),
	}
}

func (m *Model) overviewDetails() connectionDetails {
	if m.connection.snapshot.State == session.Running && m.connection.active != nil {
		return *m.connection.active
	}
	return m.selectedDetails()
}

func (m *Model) overviewView(w, h int) string {
	name := ""
	details := m.overviewDetails()
	p := details.profile
	selected := p.ID != ""
	if selected {
		name = faint.Render(" · ") + strong.Render(safe(p.Name))
	}
	title := spread(
		m.connectionStatus()+name,
		faint.Render(m.coreLabel()),
		w,
	)
	mode, endpoint := "No profile selected", ""
	if selected {
		mode = details.mode(m.connection.snapshot.State)
		endpoint = "No listener configured"
		if endpoints := m.overviewEndpoints(); len(endpoints) > 0 {
			label := "Configured listeners  "
			if m.connection.snapshot.State == session.Running {
				label = "LISTEN  "
			}
			endpoint = label + safe(strings.Join(endpoints, " · "))
		}
	}
	if m.connection.snapshot.Error != "" {
		endpoint = safe(m.connection.snapshot.Error)
	}
	summary := faint.Render(clip(mode, w)) + "\n" + faint.Render(clip(endpoint, w))
	gap := ""
	reserve := 3
	if h >= 14 {
		gap = "\n"
		reserve = 5
	}
	return title + "\n" + gap + m.trafficView(w, h-reserve) + "\n" + gap + summary
}

func (m *Model) overviewEndpoints() []string {
	if m.connection.snapshot.State == session.Running {
		return m.connection.snapshot.Endpoints
	}
	return m.connection.info.Endpoints
}

func (d connectionDetails) mode(state session.State) string {
	mode := "Local proxy · DNS System"
	if d.info.TUN {
		mode = "TUN · DNS " + d.dns
	}
	if state != session.Running {
		mode = "Selected profile · " + mode
	}
	return mode
}

func (m *Model) detailLines(w int) []string {
	lines := []string{}
	details := m.overviewDetails()
	p, ok := details.profile, details.profile.ID != ""
	if m.page == Profiles {
		details.binary = m.config.EnginePath
		ok = m.hasFocusedProfile()
		if ok {
			p = m.config.Profiles[m.profiles.cursor]
			details.source, _ = m.config.Subscription(p.SubscriptionID)
		}
	}
	if ok {
		lines = append(lines, "PROFILE  "+safe(p.Name))
	}
	if m.page == Overview {
		lines = append(lines, "CORE     "+m.coreLabel())
		if m.connection.snapshot.PID > 0 {
			lines = append(
				lines,
				fmt.Sprintf(
					"PROCESS  PID %d · %s",
					m.connection.snapshot.PID,
					time.Since(m.connection.snapshot.Since).Truncate(time.Second),
				),
			)
		}
		if ok {
			lines = append(lines, "MODE     "+details.mode(m.connection.snapshot.State))
		}
		if ok && details.info.TUN {
			routes := "Manual"
			switch {
			case details.info.TUNIPv4 && details.info.TUNIPv6:
				routes = "IPv4 + IPv6"
			case details.info.TUNIPv4:
				routes = "IPv4 only"
			case details.info.TUNIPv6:
				routes = "IPv6 only"
			}
			lines = append(lines, "ROUTES   "+routes)
		}
		if ok {
			for _, endpoint := range m.overviewEndpoints() {
				label := "LISTEN   "
				if m.connection.snapshot.State != session.Running {
					label = "CONFIGURED LISTEN   "
				}
				lines = append(lines, label+safe(endpoint))
			}
		}
	}
	lines = append(lines, "BINARY   "+safe(details.binary))
	if ok {
		lines = append(lines, "CONFIG   "+safe(p.Path))
		if source := details.source; source.ID != "" {
			lines = append(
				lines,
				"SOURCE   "+safe(source.Name),
				"PRESET   "+safe(source.ConfigMode()),
			)
			if source.UpdatedAt > 0 {
				lines = append(
					lines,
					"UPDATED  "+time.Unix(source.UpdatedAt, 0).Format(time.DateTime),
				)
			}
			if source.ConfigMode() == "custom" {
				lines = append(lines, "BASE     "+safe(source.Template))
				if source.OutboundTag != "" {
					lines = append(lines, "OUTBOUND "+safe(source.OutboundTag))
				}
			}
		}
	}
	var rows []string
	for _, line := range lines {
		rows = append(rows, strings.Split(ansi.Hardwrap(line, w, false), "\n")...)
	}
	return rows
}
func (m *Model) detailsRows() int  { return max(1, m.height-8) }
func (m *Model) detailsWidth() int { return max(1, min(m.width-2, 100)-4) }
func (m *Model) detailsKey(key string) {
	m.pendingG = false
	limit := max(0, len(m.detailLines(m.detailsWidth()))-m.detailsRows())
	if keyBack.matches(key) || keyDetails.matches(key) {
		m.showDetails = false
		return
	}
	m.detailOffset = scrollPosition(key, m.detailOffset, m.detailsRows(), limit)
}

func (m *Model) detailsView(w, h int) string {
	lines := m.detailLines(m.detailsWidth())
	rows := m.detailsRows()
	start := min(m.detailOffset, max(0, len(lines)-rows))
	body := fit(
		strings.Join(lines[start:min(len(lines), start+rows)], "\n"),
		m.detailsWidth(),
		rows,
	)
	body += "\n\n" + faint.Render("j/k scroll · G end · Esc/q close")
	content := box("CONNECTION DETAILS", body, min(w-2, 100), h-2)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}

// Connection status distinguishes listener readiness from merely having a process.
func (m *Model) connectionStatus() string {
	if m.auth != nil {
		return accent.Render("◌ Authorizing")
	}
	switch m.connection.snapshot.State {
	case session.Validating, session.Starting:
		return accent.Render("◌ Connecting")
	case session.Running:
		if m.connection.snapshot.Ready {
			return accent.Render("● Connected")
		}
		return faint.Render("○ Core running")
	case session.Stopping:
		return faint.Render("◌ Disconnecting")
	case session.Failed:
		return lipgloss.NewStyle().Foreground(rose).Render("● Failed")
	default:
		return faint.Render("○ Disconnected")
	}
}
