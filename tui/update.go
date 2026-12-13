package tui

import (
	"context"
	"errors"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/download"
	update "github.com/dalugm/veer/engine/coreupdate"
	"github.com/dalugm/veer/settings"
)

type releaseUpdater interface {
	Check(context.Context, string, update.Channel) ([]update.Release, error)
	InstalledChannel(context.Context, string) (update.Channel, error)
	Install(
		context.Context,
		string,
		string,
		update.Release,
		func(download.Progress),
	) (update.Result, error)
	Restore(context.Context, string, string, string) (update.Result, error)
}

type activationState uint8

const (
	noInstall activationState = iota
	awaitingRestart
	readyToConnect
	updateActive
)

type appUpdate struct {
	client         releaseUpdater
	status, binary string
	releases       []update.Release
	cursor         int
	open           bool
	activation     activationState
	pendingChannel string
	checkAfterSave bool
	seq            uint64
	cancel         context.CancelFunc
}

// Only a core installed in this process can transition to active.
func (u *appUpdate) started(running, installed string) {
	if u.activation == noInstall {
		return
	}
	if update.ParseVersion(running) == installed {
		u.activation = updateActive
	} else {
		u.activation = noInstall
	}
}

func (u *appUpdate) stopped() {
	switch u.activation {
	case awaitingRestart:
		u.activation = readyToConnect
	case updateActive:
		u.activation = noInstall
	}
}

type updateCheckedMsg struct {
	seq              uint64
	channel          update.Channel
	installedChannel update.Channel
	binary, version  string
	releases         []update.Release
	err              error
}

type updateInstalledMsg struct {
	channel update.Channel
	result  update.Result
	err     error
	saveErr error
}

func (u *appUpdate) checking() bool { return u.cancel != nil }

func (u *appUpdate) cancelCheck() {
	if u.cancel != nil {
		u.cancel()
		u.cancel = nil
	}
	u.seq++
}

func (u *appUpdate) reset() {
	u.cancelCheck()
	u.releases, u.cursor = nil, 0
	u.status, u.binary, u.activation = "", "", noInstall
}

func (m *Model) checkUpdate() tea.Cmd {
	if m.updates.client == nil {
		return nil
	}
	m.updates.reset()
	m.updates.status = "Checking GitHub releases…"
	ctx, cancel := context.WithCancel(m.ctx)
	m.updates.cancel = cancel
	seq, channel := m.updates.seq, update.Channel(m.config.CoreUpdateChannel)
	client, binary, read := m.updates.client, m.config.EnginePath, m.readVersion
	return m.workers.track(func() tea.Msg {
		defer cancel()
		v, err := read(ctx, binary)
		var releases []update.Release
		var installedChannel update.Channel
		if err == nil {
			installedChannel, _ = client.InstalledChannel(ctx, v)
			releases, err = client.Check(ctx, v, channel)
		}
		return updateCheckedMsg{
			seq:              seq,
			channel:          channel,
			installedChannel: installedChannel,
			releases:         releases,
			err:              err,
			binary:           binary,
			version:          v,
		}
	})
}

func (m *Model) updateChecked(msg updateCheckedMsg) {
	if msg.seq != m.updates.seq || string(msg.channel) != m.config.CoreUpdateChannel ||
		msg.binary != m.config.EnginePath {
		return
	}
	m.updates.checked(msg)
	if msg.version != "" {
		m.coreVersionSeq++
		m.version = msg.version
		m.rememberVersionChannel(msg.version, msg.installedChannel)
	}
}

func (u *appUpdate) checked(msg updateCheckedMsg) {
	u.cancelCheck()
	u.releases, u.cursor = msg.releases, 0
	if msg.err != nil {
		u.releases = nil
	}
	u.binary = msg.binary
	switch {
	case errors.Is(msg.err, update.ErrUnknownVersion):
		u.status = "Check the Xray path/version in Settings."
	case errors.Is(msg.err, context.Canceled):
		u.status = "Update check cancelled."
	case msg.err != nil:
		u.status = "Check failed: " + msg.err.Error()
	case len(u.releases) > 0:
		u.status = "Choose a version to install."
	case msg.channel == update.Stable:
		u.status = "No newer stable release."
	default:
		u.status = "No newer release."
	}
}

type channelSavedMsg struct {
	channel string
	err     error
}

// Only one settings write may run at a time. Keep the last channel choice
// visible and remember an explicit refresh while the write is in flight.
func (m *Model) chooseChannel(channel string) tea.Cmd {
	if m.updates.pendingChannel != "" {
		if m.updates.pendingChannel != channel {
			m.updates.pendingChannel = channel
			m.updates.checkAfterSave = false
		}
		return nil
	}
	if channel == m.config.CoreUpdateChannel {
		return nil
	}
	m.updates.reset()
	ctx, cancel := m.begin("")
	m.updates.pendingChannel = channel
	c, path := m.config, m.path
	c.CoreUpdateChannel = channel
	return m.workers.track(func() tea.Msg {
		defer cancel()
		if err := ctx.Err(); err != nil {
			return channelSavedMsg{channel, err}
		}
		return channelSavedMsg{channel, settings.Save(path, c)}
	})
}

func (m *Model) finishChannelSave(msg channelSavedMsg) {
	m.updates.pendingChannel = ""
	m.finishWork()
	if msg.err == nil {
		m.config.CoreUpdateChannel = msg.channel
	}
}

func (m *Model) channelSaved(msg channelSavedMsg) tea.Cmd {
	want := m.updates.pendingChannel
	m.finishChannelSave(msg)
	if msg.err != nil {
		m.updates.checkAfterSave = false
		m.bad, m.notice = true, "Cannot save update channel: "+msg.err.Error()
		return nil
	}
	if want != msg.channel {
		return m.chooseChannel(want)
	}
	if m.updates.checkAfterSave {
		m.updates.checkAfterSave = false
		return m.checkUpdate()
	}
	return nil
}

func (m *Model) updateKey(key string) tea.Cmd {
	if m.busy && m.updates.pendingChannel == "" {
		if key == "esc" && m.cancelWork != nil {
			m.cancelWork()
			m.notice = "Cancelling…"
		}
		return nil
	}
	switch key {
	case "esc", "q":
		m.updates.checkAfterSave = false
		if m.updates.checking() {
			m.updates.cancelCheck()
			m.updates.status = "Update check cancelled."
			return nil
		}
		m.updates.open = false
	case "r":
		if m.updates.pendingChannel != "" {
			m.updates.checkAfterSave = true
		} else if !m.updates.checking() {
			return m.checkUpdate()
		}
	case "b":
		if !m.busy && m.availableBackup() != "" {
			m.confirmation = "restore-update"
		}
	case "h", "left":
		return m.chooseChannel("stable")
	case "l", "right":
		return m.chooseChannel("preview")
	case "j", "down":
		m.updates.move(1)
	case "k", "up":
		m.updates.move(-1)
	case "home":
		m.updates.move(-len(m.updates.releases))
	case "end":
		m.updates.move(len(m.updates.releases))
	case "ctrl+d":
		m.updates.move(max(1, (m.height-17)/2))
	case "ctrl+u":
		m.updates.move(-max(1, (m.height-17)/2))
	case "pgdown", "ctrl+f":
		m.updates.move(max(1, m.height-17))
	case "pgup", "ctrl+b":
		m.updates.move(-max(1, m.height-17))
	case "enter", "u":
		if m.updates.checking() || m.updates.selected() == nil {
			return nil
		}
		m.confirmation = "update"
	}
	return nil
}

func (m *Model) installUpdate() tea.Cmd {
	if m.quitting || m.busy || m.updates.selected() == nil ||
		m.updates.checking() {
		return nil
	}
	if m.updates.binary != m.config.EnginePath {
		return nil
	}
	ctx, cancel := m.begin("Downloading and verifying Xray…")
	report := m.startDownload("Xray")
	m.updates.cancelCheck()
	client, current, binary, release := m.updates.client, m.installedVersion(), m.config.EnginePath, *m.updates.selected()
	config, path := m.config, m.path
	return m.workers.track(func() tea.Msg {
		defer cancel()
		if err := ctx.Err(); err != nil {
			return updateInstalledMsg{err: err}
		}
		result, err := client.Install(ctx, binary, current, release, report)
		msg := persistCoreUpdate(result, err, config, path)
		msg.channel = update.Stable
		if release.Prerelease {
			msg.channel = update.Preview
		}
		return msg
	})
}

func persistCoreUpdate(
	result update.Result,
	err error,
	config settings.Config,
	path string,
) updateInstalledMsg {
	msg := updateInstalledMsg{result: result, err: err}
	if err == nil {
		recordBackup(&config, result)
		msg.saveErr = settings.Save(path, config)
	}
	return msg
}

func recordBackup(config *settings.Config, result update.Result) {
	config.CoreBackupPath, config.CoreBackupFor = result.BackupPath, config.EnginePath
	config.CoreBackupTarget = result.TargetPath
}

func (m *Model) availableBackup() string {
	if m.config.CoreBackupFor == m.config.EnginePath {
		return m.config.CoreBackupPath
	}
	return ""
}

func (m *Model) restoreUpdate() tea.Cmd {
	backup := m.availableBackup()
	if m.quitting || m.busy || backup == "" {
		return nil
	}
	m.updates.cancelCheck()
	ctx, cancel := m.begin("Restoring previous Xray…")
	client, config, path := m.updates.client, m.config, m.path
	return m.workers.track(func() tea.Msg {
		defer cancel()
		if err := ctx.Err(); err != nil {
			return updateInstalledMsg{err: err}
		}
		result, err := client.Restore(ctx, config.EnginePath, backup, config.CoreBackupTarget)
		return persistCoreUpdate(result, err, config, path)
	})
}

func (m *Model) updateInstalled(msg updateInstalledMsg) {
	m.finishWork()
	m.bad = msg.err != nil
	if msg.err != nil {
		m.updates.activation = noInstall
		m.notice = "Update failed: " + msg.err.Error()
		m.updates.status = m.notice
		return
	}
	m.updates.reset()
	recordBackup(&m.config, msg.result)
	m.coreVersionSeq++
	m.version = msg.result.VersionOutput
	if m.version == "" {
		m.version = "Xray " + strings.TrimPrefix(msg.result.Version, "v")
	}
	m.rememberVersionChannel(m.version, msg.channel)
	if m.running() {
		m.updates.activation = awaitingRestart
		m.confirmation = "restart-update"
		m.notice = "Xray updated. Current connection is unchanged; restart it to apply."
	} else {
		m.updates.activation = readyToConnect
		m.notice = "Xray updated. The next connection will use the new core."
	}
	if msg.saveErr != nil {
		m.bad = true
		m.notice = "Core changed, but backup settings could not be saved: " + msg.saveErr.Error() + ". Backup: " + msg.result.BackupPath
	}
}

func (u *appUpdate) selected() *update.Release {
	if u.cursor < 0 || u.cursor >= len(u.releases) {
		return nil
	}
	return &u.releases[u.cursor]
}

func (u *appUpdate) move(delta int) {
	if len(u.releases) == 0 {
		return
	}
	u.cursor = max(0, min(len(u.releases)-1, u.cursor+delta))
}
