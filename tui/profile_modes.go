package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/settings"
)

type profileModes struct {
	seq    uint64
	cancel context.CancelFunc
	paths  map[string]string
}

type profileModesMsg struct {
	seq   uint64
	paths map[string]string
}

func (p *profileModes) stop() {
	p.seq++
	if p.cancel != nil {
		p.cancel()
		p.cancel = nil
	}
}

// Built-in subscriptions already describe their mode. Inspect only local files
// and custom templates, and never retain addresses or credentials in the cache.
func (m *Model) loadProfileModes() tea.Cmd {
	m.profiles.modes.stop()
	paths := make(map[string]string)
	for _, p := range m.config.Profiles {
		if s, ok := m.config.Subscription(p.SubscriptionID); ok && s.ConfigMode() != "custom" {
			continue
		}
		if p.Path != "" {
			paths[p.Path] = "—"
		}
	}
	if len(paths) == 0 {
		m.profiles.modes.paths = nil
		return nil
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.profiles.modes.cancel = cancel
	seq := m.profiles.modes.seq
	return m.workers.track(func() tea.Msg {
		defer cancel()
		for path := range paths {
			if ctx.Err() != nil {
				return nil
			}
			if info, err := engine.Inspect(path); err == nil {
				paths[path] = modeLabel(info)
			}
		}
		return profileModesMsg{seq: seq, paths: paths}
	})
}

func modeLabel(info engine.Info) string {
	if info.TUN {
		return "TUN"
	}
	switch info.ProxyProtocol {
	case "mixed":
		return "Mixed"
	case "socks":
		return "SOCKS"
	case "http":
		return "HTTP"
	case "proxy":
		return "Proxy"
	default:
		return "Custom"
	}
}

func (m *Model) profileLabels(p settings.Profile) (mode, source string) {
	source = "Local"
	if s, ok := m.config.Subscription(p.SubscriptionID); ok {
		source = safe(s.Name)
		switch s.ConfigMode() {
		case "mixed":
			return "Mixed", source
		case "tun":
			return "TUN", source
		}
	}
	if label, ok := m.profiles.modes.paths[p.Path]; ok {
		return label, source
	}
	if p.ID != "" && p.ID == m.config.Selected {
		return modeLabel(m.connection.info), source
	}
	return "—", source
}
