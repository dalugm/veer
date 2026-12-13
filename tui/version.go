package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"
	update "github.com/dalugm/veer/engine/coreupdate"
)

type engineVersionMsg struct {
	binary, version string
	seq             uint64
	manual          bool
	err             error
}

// Manual probes own the foreground operation. A startup probe must not
// change the notice or finish an unrelated operation.
func (m *Model) probeVersion(manual bool) tea.Cmd {
	ctx := m.ctx
	var cancel context.CancelFunc
	if manual {
		ctx, cancel = m.begin("Checking Xray version…")
	}
	m.coreVersionSeq++
	seq, binary, read := m.coreVersionSeq, m.config.EnginePath, m.readVersion
	return m.workers.track(func() tea.Msg {
		if cancel != nil {
			defer cancel()
		}
		v, err := read(ctx, binary)
		return engineVersionMsg{
			binary:  binary,
			version: v,
			seq:     seq,
			manual:  manual,
			err:     err,
		}
	})
}

func (m *Model) versionResult(msg engineVersionMsg) {
	if msg.manual {
		m.busy, m.cancelWork = false, nil
		m.bad, m.notice = msg.err != nil, msg.version
		if msg.err != nil {
			m.notice = msg.err.Error()
			return
		}
	}
	if msg.binary != m.config.EnginePath || msg.seq != m.coreVersionSeq {
		return
	}
	if msg.err != nil {
		msg.version = "Unavailable"
	}
	if m.version != "Checking…" &&
		update.ParseVersion(m.version) != update.ParseVersion(msg.version) {
		m.updates.reset()
	}
	m.version = msg.version
}

// Derive the install target and label from the same version output.
func (m *Model) installedVersion() string {
	if m.version == "Checking…" {
		return m.version
	}
	if version := update.ParseVersion(m.version); version != "" {
		return version
	}
	return "Unavailable"
}

// Keep release status by version so installing a new core does not relabel
// a running connection. Only explicit checks and installations populate it.
func (m *Model) rememberVersionChannel(output string, channel update.Channel) {
	version := update.ParseVersion(output)
	if version == "" || (channel != update.Stable && channel != update.Preview) {
		return
	}
	if m.versionChannels == nil {
		m.versionChannels = make(map[string]update.Channel)
	}
	m.versionChannels[version] = channel
}

func (m *Model) versionChannelLabel(output string) string {
	channel := update.LocalChannel(output)
	if channel == "" {
		channel = m.versionChannels[update.ParseVersion(output)]
	}
	switch channel {
	case update.Stable:
		return "Stable"
	case update.Preview:
		return "Preview"
	default:
		return "Unknown"
	}
}

func (m *Model) coreLabel() string {
	version := m.version
	if m.running() {
		version = "Unavailable"
		if m.activeConnection != nil {
			version = m.activeConnection.version
		}
	}
	return m.versionLabel(version)
}

func (m *Model) versionLabel(version string) string {
	if parsed := update.ParseVersion(version); parsed != "" {
		return "Xray " + strings.TrimPrefix(parsed, "v") + " · " + m.versionChannelLabel(version)
	}
	fields := strings.Fields(safe(version))
	if len(fields) >= 2 && strings.EqualFold(fields[0], "Xray") {
		return "Xray " + fields[1]
	}
	return "Xray · " + safe(version)
}
