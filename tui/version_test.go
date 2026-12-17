package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	update "github.com/dalugm/veer/engine/coreupdate"
)

func TestVersionDisplayAfterReleaseCheck(t *testing.T) {
	m, f := updaterModel(t)
	m.config.CoreUpdateChannel = "preview"
	f.releases = append(f.releases, update.Release{Version: "v1.0.1", Prerelease: true})
	runCommands(m, m.checkUpdate())
	for _, page := range []Page{Overview, Settings, Tools} {
		m.page = page
		view := ansi.Strip(m.View().Content)
		if !strings.Contains(view, "Xray 1.0.0") || strings.Contains(view, "Xray 1.0.0 ·") {
			t.Fatalf("unexpected version on %s:\n%s", pageNames[page], view)
		}
	}
	m.updates.open = true
	view := ansi.Strip(m.View().Content)
	text := strings.Join(strings.Fields(view), " ")
	if !strings.Contains(text, "Xray 1.0.0") || strings.Contains(text, "Xray 1.0.0 ·") ||
		!strings.Contains(
			text,
			"v1.1.0 Stable",
		) || !strings.Contains(text, "v1.0.1 Preview") || f.checks != 1 {
		t.Fatalf("unexpected release list:\n%s", view)
	}
}

func TestRunningAndInstalledVersionsStaySeparate(t *testing.T) {
	m, _ := restartModel(t)
	m.Update(updateInstalledMsg{
		result: update.Result{Version: "v1.1.0", VersionOutput: "Xray 1.1.0"},
	})
	press(m, 'n')
	m.page = Overview
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Xray 1.0.0") ||
		strings.Contains(view, "Xray 1.1.0") {
		t.Fatalf("running version was relabeled after download:\n%s", view)
	}
	m.page = Settings
	if view := ansi.Strip(m.View().Content); !strings.Contains(view, "Xray 1.1.0") {
		t.Fatalf("settings do not show installed version:\n%s", view)
	}
}

func TestActivationTracksOnlyTheInstalledBuild(t *testing.T) {
	u := appUpdate{activation: awaitingRestart}
	u.stopped()
	if u.activation != readyToConnect {
		t.Fatal("stop should keep the installed build ready")
	}
	u.started("Xray 1.0.0", "v1.1.0")
	if u.activation != noInstall {
		t.Fatal("different build reported as updated")
	}
	u.started("Xray 1.1.0", "v1.1.0")
	if u.activation != noInstall {
		t.Fatal("ordinary connection reported an installation")
	}
	u.activation = readyToConnect
	u.started("Xray 1.1.0", "v1.1.0")
	if u.activation != updateActive {
		t.Fatal("matching installed version did not become active")
	}
	u.stopped()
	if u.activation != noInstall {
		t.Fatal("disconnected build still active")
	}
}

func TestVersionProbeDoesNotRestoreStaleReleases(t *testing.T) {
	m, f := updaterModel(t)
	old := m.probeVersion(false)()
	runCommands(m, m.checkUpdate())
	if m.updates.selected() == nil {
		t.Fatal("missing release")
	}
	m.readVersion = func(context.Context, string) (string, error) { return "Xray 2.0.0", nil }
	runCommands(m, m.probeVersion(true))
	m.Update(old)
	if m.installedVersion() != "v2.0.0" || m.updates.selected() != nil || m.op.busy ||
		f.checks != 1 {
		t.Fatalf("stale probe restored an old release or changed status: %s", m.notice)
	}
}
