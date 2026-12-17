package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/settings"
)

type configSavedMsg struct {
	config    settings.Config
	info      engine.Info
	geoDir    string
	focusID   string
	notice    string
	closeForm bool
	err       error
}

func inspectSelected(c settings.Config) engine.Info {
	if p, ok := c.Active(); ok {
		info, _ := engine.Inspect(p.Path)
		return info
	}
	return engine.Info{}
}

// Apply edits to a draft off the event loop. An edit that changes a slice
// must copy it before writing so the UI keeps showing the committed state.
func (m *Model) saveConfig(label, notice string, edit func(*settings.Config) error) tea.Cmd {
	ctx, cancel := m.begin(label)
	c, path := m.config, m.path
	closeForm := m.form != nil
	refreshGeo := closeForm && m.form.kind == "settings"
	return m.workers.track(func() tea.Msg {
		defer cancel()
		if err := ctx.Err(); err != nil {
			return configSavedMsg{err: err}
		}
		if err := edit(&c); err != nil {
			return configSavedMsg{err: err}
		}
		if err := ctx.Err(); err != nil {
			return configSavedMsg{err: err}
		}
		if err := settings.Save(path, c); err != nil {
			return configSavedMsg{err: err}
		}
		msg := configSavedMsg{
			config:    c,
			notice:    notice,
			closeForm: closeForm,
			info:      inspectSelected(c),
		}
		if refreshGeo {
			msg.geoDir = engine.GeoDirectory(c.EnginePath, settings.GeoDirectory(path))
		}
		return msg
	})
}

func (m *Model) configSaved(msg configSavedMsg) tea.Cmd {
	connect := m.op.afterSelection
	m.finishWork()
	m.bad = msg.err != nil
	if msg.err != nil {
		m.notice = msg.err.Error()
		return nil
	}
	m.profiles.latencies = nil
	changedCore := m.config.EnginePath != msg.config.EnginePath
	if changedCore || m.config.CoreUpdateChannel != msg.config.CoreUpdateChannel {
		m.updates.reset()
	}
	m.config, m.connection.info, m.notice = msg.config, msg.info, msg.notice
	if msg.closeForm {
		m.form = nil
	}
	if len(m.config.Subscriptions) == 0 {
		m.profiles.source = sourceFilter{}
	} else if m.profiles.source.id != "" {
		if _, ok := m.config.Subscription(m.profiles.source.id); !ok {
			m.profiles.source = sourceFilter{}
		}
	}
	m.restoreProfileCursor(msg.focusID)
	if connect != nil && connect.id == m.config.Selected {
		return connect.start()
	}

	var refresh, reloadGeo tea.Cmd
	if changedCore {
		m.version = "Checking…"
		refresh = m.probeVersion(false)
	}
	if msg.geoDir != "" && m.geo.dir != msg.geoDir {
		m.geo.dir = msg.geoDir
		reloadGeo = m.loadGeoInfo()
	}
	var modes tea.Cmd
	if m.page == Profiles && msg.closeForm {
		modes = m.loadProfileModes()
	}
	return tea.Batch(refresh, reloadGeo, modes)
}
