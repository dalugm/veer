package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/engine"
	update "github.com/dalugm/veer/engine/coreupdate"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

type restartBackend struct {
	startedConfig     string
	state             session.State
	starts, stops     int
	stopErr, startErr error
	cleanupPending    bool
}

func (b *restartBackend) Snapshot() session.Snapshot {
	return session.Snapshot{State: b.state, CleanupPending: b.cleanupPending}
}

func (b *restartBackend) Stop(context.Context) error {
	b.stops++
	if b.stopErr == nil {
		b.state = session.Stopped
		b.cleanupPending = false
	}
	return b.stopErr
}

func TestRestorationFailureCanBeRetriedFromTUI(t *testing.T) {
	m, b := restartModel(t)
	b.state, b.cleanupPending = session.Failed, true
	if !m.running() {
		t.Fatal("unrestored settings treated as an idle session")
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
	if cmd != nil || !m.bad {
		t.Fatal("reconnected while restoration was pending")
	}
	_, cmd = m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	runCommands(m, cmd)
	if b.stops != 1 || b.starts != 0 || m.running() || m.bad {
		t.Fatalf("restoration retry: stops=%d starts=%d notice=%s", b.stops, b.starts, m.notice)
	}
}

func (b *restartBackend) Start(_ context.Context, options engine.Options) error {
	b.startedConfig = options.Config
	b.starts++
	if b.startErr != nil {
		b.state = session.Failed
		return b.startErr
	}
	b.state = session.Running
	return nil
}

func restartModel(t *testing.T) (*Model, *restartBackend) {
	t.Helper()
	m := newTestModel(t)
	b := &restartBackend{state: session.Running}
	m.backend = b
	m.preflight = func(_ context.Context, o engine.Options) (engine.Info, error) {
		return engine.Inspect(o.Config)
	}
	m.version = "Xray 1.0.0"
	m.rememberVersionChannel(m.version, update.Stable)
	path := filepath.Join(t.TempDir(), "profile.json")
	if err := os.WriteFile(
		path,
		[]byte(
			`{"inbounds":[{"protocol":"socks","port":1080}],"outbounds":[{"protocol":"freedom"}]}`,
		),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	m.config.Profiles = []settings.Profile{{ID: "one", Name: "Home", Engine: "xray", Path: path}}
	m.config.Selected = "one"
	m.connection.info = inspectSelected(m.config)
	m.Update(sessionMsg{started: true, version: m.version})
	m.readVersion = func(context.Context, string) (string, error) { return "Xray 1.1.0", nil }
	return m, b
}

func TestUpdatePromptsAndKeepsRunningVersionUntilRestart(t *testing.T) {
	for _, immediately := range []bool{true, false} {
		m, b := restartModel(t)
		_, cmd := m.Update(
			updateInstalledMsg{
				channel: update.Preview,
				result:  update.Result{Version: "v1.1.0", VersionOutput: "Xray 1.1.0"},
			},
		)
		if cmd != nil || b.stops != 0 || m.confirmation != "restart-update" ||
			m.coreLabel() != "Xray 1.0.0 · Stable" {
			t.Fatal("installation restarted or changed running version")
		}
		// A subsequent disk version probe must not change the running version.
		runCommands(m, m.probeVersion(true))
		if m.coreLabel() != "Xray 1.0.0 · Stable" {
			t.Fatal("disk version replaced running version")
		}
		if !immediately {
			press(m, 'n')
			if b.stops != 0 || m.coreLabel() != "Xray 1.0.0 · Stable" {
				t.Fatal("declining restarted the connection")
			}
			_, cmd = m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
		} else {
			_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		}
		runCommands(m, cmd)
		if b.stops != 1 || b.starts != 1 || m.coreLabel() != "Xray 1.1.0 · Preview" || m.op.busy {
			t.Fatalf(
				"restart: stops=%d starts=%d version=%s notice=%s",
				b.stops,
				b.starts,
				m.coreLabel(),
				m.notice,
			)
		}
		if !strings.Contains(m.updateView(100, 20), "Active.") {
			t.Fatal("update status did not reflect successful restart")
		}
		runCommands(m, m.stop())
		if !strings.Contains(m.updateView(100, 20), "Check for releases") {
			t.Fatal("active update notice remained after disconnect")
		}
	}
}

func TestRestartFailureAndCancellationDoNotStartAnotherCore(t *testing.T) {
	for _, kind := range []string{"stop failure", "cancel", "start failure"} {
		m, b := restartModel(t)
		if kind == "stop failure" {
			b.stopErr = errors.New("stop failed")
		}
		if kind == "start failure" {
			b.startErr = errors.New("start failed")
		}
		cmd := m.restart()
		msg := cmd()
		if kind == "cancel" {
			m.op.cancel()
		}
		_, next := m.Update(msg)
		runCommands(m, next)
		if kind != "start failure" && b.starts != 0 {
			t.Fatal("started after cancellation or stop failure")
		}
		if kind == "stop failure" && m.coreLabel() != "Xray 1.0.0 · Stable" {
			t.Fatal("failed stop lost running version")
		}
		if kind == "start failure" && (m.connection.active != nil || !m.bad) {
			t.Fatal("failed new core shown as running")
		}
	}
}

func TestOverviewPreservesRunningPrereleaseVersion(t *testing.T) {
	m, _ := restartModel(t)
	m.connection.active.version = "Xray 1.2.0 (Xray, Penetrates Everything.) v1.2.0-rc.2 (go1.27 darwin/arm64)"
	m.Update(
		updateInstalledMsg{result: update.Result{Version: "v1.2.0", VersionOutput: "Xray 1.2.0"}},
	)
	press(m, 'n')
	if m.coreLabel() != "Xray 1.2.0-rc.2 · Preview" {
		t.Fatalf("running prerelease lost: %s", m.coreLabel())
	}
}

func TestRestartPreflightPreservesLiveConnection(t *testing.T) {
	for _, kind := range []string{"missing", "invalid", "geo", "rejected", "cancel"} {
		t.Run(kind, func(t *testing.T) {
			m, b := restartModel(t)
			p := &m.config.Profiles[0]
			switch kind {
			case "missing":
				p.Path = filepath.Join(t.TempDir(), "missing.json")
			case "invalid":
				if err := os.WriteFile(p.Path, []byte("{"), 0o600); err != nil {
					t.Fatal(err)
				}
			case "geo":
				p.SubscriptionID = "feed"
				m.config.Subscriptions = []settings.Subscription{{ID: "feed", Mode: "mixed"}}
			case "rejected":
				m.preflight = func(context.Context, engine.Options) (engine.Info, error) {
					return engine.Info{}, errors.New("validation failed")
				}
			}
			_, cmd := m.Update(tea.KeyPressMsg{Code: 'r', Text: "r"})
			result := cmd()
			if kind == "cancel" {
				m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
			}
			_, next := m.Update(result)
			runCommands(m, next)
			if b.stops != 0 || b.starts != 0 || !m.running() || m.op.busy ||
				m.bad != (kind != "cancel") {
				t.Fatalf("preflight disrupted connection: %+v, notice %q", b, m.notice)
			}
		})
	}
}

func TestOverviewRetainsLaunchDetailsUntilDisconnect(t *testing.T) {
	m, b := restartModel(t)
	m.config.Profiles[0].Name = "Current"
	m.config.DNSMode = "auto"
	m.connection.info = engine.Info{TUN: true, TUNIPv4: true}
	m.Update(sessionMsg{started: true, version: "Xray 1.0.0"})
	if !strings.Contains(m.updateView(100, 20), "Check for releases") {
		t.Fatalf("ordinary start reported an update: %s", m.updates.status)
	}
	before := strings.Join(m.detailLines(200), "\n")
	next := m.config
	next.Profiles = []settings.Profile{{ID: "one", Name: "Next", Path: "next.json", Engine: "xray"}}
	next.DNSMode = "off"
	m.Update(configSavedMsg{config: next, info: engine.Info{TUN: true, TUNIPv6: true}})
	if details := strings.Join(m.detailLines(200), "\n"); details != before ||
		!strings.Contains(details, "IPv4 only") || !strings.Contains(details, "Current") {
		t.Fatalf("saved settings changed live details: %s", details)
	}
	if !strings.Contains(m.settingsView(120, 25), "Off (system unchanged)") {
		t.Fatal("settings should show saved DNS")
	}
	b.state = session.Stopped
	m.Update(sessionMsg{})
	if !strings.Contains(strings.Join(m.detailLines(200), "\n"), "next.json") ||
		m.connection.active != nil {
		t.Fatal("disconnected view retained the old configuration")
	}
}
