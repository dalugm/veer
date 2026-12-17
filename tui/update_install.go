package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	update "github.com/dalugm/veer/engine/coreupdate"
	"github.com/dalugm/veer/settings"
)

type updateInstalledMsg struct {
	result  update.Result
	err     error
	saveErr error
}

func (m *Model) installUpdate() tea.Cmd {
	if m.quitting || m.op.busy || m.updates.selected() == nil ||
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
		return persistCoreUpdate(result, err, config, path)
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
	if m.quitting || m.op.busy || backup == "" {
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

func installedOutput(result update.Result) string {
	if result.VersionOutput != "" {
		return result.VersionOutput
	}
	return "Xray " + strings.TrimPrefix(result.Version, "v")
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
	m.version = installedOutput(msg.result)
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
