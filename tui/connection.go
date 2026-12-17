package tui

import (
	"context"
	"fmt"
	"runtime"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/geofile"
	"github.com/dalugm/veer/privilege"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

type connectionState struct {
	snapshot session.Snapshot
	active   *connectionDetails
	target   settings.Profile
	info     engine.Info
}

type connectionRequest struct {
	options  engine.Options
	replace  bool
	switchTo string
}

func (m *Model) connect() tea.Cmd {
	p, ok := m.config.Active()
	if !ok {
		m.page = Profiles
		m.openImport()
		return nil
	}
	return m.prepareConnection(p, connectionRequest{})
}

func (m *Model) prepareConnection(p settings.Profile, request connectionRequest) tea.Cmd {
	if p.Engine != "xray" {
		m.bad = true
		m.notice = "This version supports Xray profiles only."
		return nil
	}
	if !request.replace && m.running() {
		m.bad = true
		m.notice = "Disconnect the current session first."
		return nil
	}
	o := engine.Options{
		Binary:         m.config.EnginePath,
		Config:         p.Path,
		GeoDir:         m.geo.dir,
		NetworkService: m.config.NetworkService,
	}
	dns, err := m.config.DNSServers()
	if err != nil {
		m.bad = true
		m.notice = err.Error()
		return nil
	}
	if runtime.GOOS == "windows" && m.config.DNSMode != "custom" {
		dns = nil
	}
	o.DNS = dns
	request.options = o
	source, subscribed := m.config.Subscription(p.SubscriptionID)
	needsGeo := subscribed && source.ConfigMode() != "custom"
	preflight := m.preflight
	ctx, _ := m.begin("Inspecting configuration…")
	return m.workers.track(func() tea.Msg {
		result := prepareMsg{connectionRequest: request, ctx: ctx}
		if err := ctx.Err(); err != nil {
			result.err = err
			return result
		}
		if needsGeo {
			for _, file := range geofile.Inspect(ctx, o.GeoDir) {
				if err := ctx.Err(); err != nil {
					result.err = err
					return result
				}
				if file.Err != nil {
					result.err = fmt.Errorf(
						"geo assets are unavailable in %s. Open Tools and press g to download them",
						o.GeoDir,
					)
					return result
				}
			}
		}
		if request.replace {
			result.info, result.err = preflight(ctx, o)
		} else {
			result.info, result.err = engine.Inspect(o.Config)
		}
		return result
	})
}

func (m *Model) prepared(msg prepareMsg) tea.Cmd {
	cancelled := msg.ctx.Err() != nil
	m.op.cancel()
	m.finishWork()
	if cancelled {
		m.notice = "Connection attempt cancelled."
		if msg.switchTo != "" {
			m.notice = "Profile switch cancelled."
		}
		return nil
	}
	if msg.err != nil {
		m.bad = true
		m.notice = msg.err.Error()
		if msg.switchTo != "" {
			m.notice = "Profile switch blocked. " + m.notice
		} else if msg.replace {
			m.notice = "Restart blocked. " + m.notice
		}
		return nil
	}
	if msg.switchTo == "" {
		m.connection.info = msg.info
	}
	if msg.info.TUN && !privilege.Elevated() {
		return m.beginAuthorization(msg.connectionRequest)
	}
	return m.startPrepared(msg.connectionRequest)
}

func (m *Model) runStart(o engine.Options) tea.Cmd {
	m.logs.resetSession()
	ctx, cancel := m.begin("Starting Xray…")
	read := m.readVersion
	return m.workers.track(func() tea.Msg {
		version, versionErr := read(ctx, o.Binary)
		if versionErr != nil || version == "" {
			version = "Unavailable"
		}
		if err := ctx.Err(); err != nil {
			cancel()
			return sessionMsg{err: err}
		}
		err := m.backend.Start(ctx, o)
		if err != nil {
			cancel()
		}
		return sessionMsg{err: err, started: true, version: version}
	})
}

func (m *Model) restart() tea.Cmd {
	if m.quitting || m.op.busy {
		return nil
	}
	if !m.running() {
		return m.connect()
	}
	p, ok := m.config.Active()
	if !ok {
		m.bad, m.notice = true, "Choose a profile before restarting."
		return nil
	}
	return m.prepareConnection(p, connectionRequest{replace: true})
}

func (m *Model) startPrepared(request connectionRequest) tea.Cmd {
	if !request.replace {
		return m.runStart(request.options)
	}
	label := "Restarting Xray…"
	if request.switchTo != "" {
		label = "Switching profiles…"
	}
	ctx, _ := m.begin(label)
	return m.workers.track(func() tea.Msg {
		result := replacementStoppedMsg{connectionRequest: request, ctx: ctx}
		if ctx.Err() == nil && m.running() {
			// Finish process shutdown and network rollback even if the user cancels.
			result.err = m.stopBackend()
		}
		return result
	})
}

func (m *Model) stopBackend() error {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return m.backend.Stop(ctx)
}

func (m *Model) stop() tea.Cmd {
	quit := m.quitting
	m.op = operationState{busy: true, label: "Stopping Xray…"}
	m.notice = m.op.label
	return func() tea.Msg {
		if quit {
			m.workers.close()
			return quitMsg{err: m.stopBackend()}
		}
		return sessionMsg{err: m.stopBackend()}
	}
}

func (m *Model) quit() tea.Cmd {
	m.profiles.modes.stop()
	m.updates.cancelCheck()
	m.updates.checkAfterSave = false
	m.logs.archive.clear()
	m.clearPathCompletion()
	m.quitting = true
	if m.auth != nil {
		m.auth.input.SetValue("")
	}
	if m.op.cancel != nil {
		m.op.cancel()
	}
	// Consume an outstanding channel write before closing the worker queue.
	// If cleanup fails, the UI must resume with the preference saved on disk.
	if m.updates.pendingChannel != "" {
		return nil
	}
	return m.stop()
}
