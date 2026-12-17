package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

func profileSwitchModel(t *testing.T) (*Model, *restartBackend, settings.Profile) {
	t.Helper()
	m, backend := restartModel(t)
	target := settings.Profile{
		ID: "two", Name: "Work", Engine: "xray",
		Path: filepath.Join(t.TempDir(), "work.json"),
	}
	if err := os.WriteFile(
		target.Path,
		[]byte(
			`{"inbounds":[{"protocol":"mixed","port":10808}],"outbounds":[{"protocol":"freedom"}]}`,
		),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	m.page, m.profiles.cursor = Profiles, 1
	m.config.Profiles = append(m.config.Profiles, target)
	if err := settings.Save(m.path, m.config); err != nil {
		t.Fatal(err)
	}
	return m, backend, target
}

func TestProfileSwitchRequiresConfirmation(t *testing.T) {
	for _, trigger := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, {Code: 'c', Text: "c"}} {
		t.Run(trigger.String(), func(t *testing.T) {
			m, backend, target := profileSwitchModel(t)
			m.preflight = func(_ context.Context, options engine.Options) (engine.Info, error) {
				if backend.stops != 0 || options.Config != target.Path {
					t.Fatal("target must be checked while the current session is running")
				}
				return engine.Inspect(options.Config)
			}
			_, cmd := m.Update(trigger)
			view := ansi.Strip(m.View().Content)
			if cmd != nil || !strings.Contains(view, "Switch profile?") ||
				!strings.Contains(
					view,
					"Current   Home",
				) || !strings.Contains(view, "Next      Work") {
				t.Fatalf("missing switch confirmation:\n%s", view)
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
			if m.confirmation != "" || backend.stops != 0 || m.config.Selected != "one" {
				t.Fatal("declining the switch touched the current connection")
			}
			m.Update(trigger)
			// A background mode inspection can move the cursor when filtering.
			m.profiles.cursor = 0
			_, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			runCommands(m, cmd)
			saved, err := settings.Load(m.path)
			if err != nil || saved.Selected != target.ID || m.config.Selected != target.ID ||
				backend.stops != 1 || backend.starts != 1 || backend.startedConfig != target.Path ||
				m.connection.active == nil || m.connection.active.profile.ID != target.ID || m.bad || m.op.busy {
				t.Fatalf("switch failed: backend=%+v selected=%q notice=%q saveErr=%v",
					backend, m.config.Selected, m.notice, err)
			}
		})
	}
}

func TestProfileSwitchDoesNotStartAfterFailure(t *testing.T) {
	for _, failure := range []string{"preflight", "cleanup", "save"} {
		t.Run(failure, func(t *testing.T) {
			m, backend, _ := profileSwitchModel(t)
			oldPath := m.path
			switch failure {
			case "preflight":
				m.preflight = func(context.Context, engine.Options) (engine.Info, error) {
					return engine.Info{}, errors.New("invalid target configuration")
				}
			case "cleanup":
				backend.stopErr = errors.New("DNS restoration failed")
			case "save":
				m.path = t.TempDir()
			}
			m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
			runCommands(m, cmd)
			saved, err := settings.Load(oldPath)
			if err != nil || saved.Selected != "one" || m.config.Selected != "one" ||
				backend.starts != 0 || m.op.busy || !m.bad {
				t.Fatalf(
					"failure advanced the switch: backend=%+v selected=%q notice=%q saveErr=%v",
					backend,
					m.config.Selected,
					m.notice,
					err,
				)
			}
			if failure == "preflight" && backend.stops != 0 {
				t.Fatal("invalid configuration disconnected the current session")
			}
			if failure == "cleanup" {
				backend.state, backend.cleanupPending = session.Failed, true
				backend.stopErr = nil
				_, cmd := m.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
				runCommands(m, cmd)
				if m.running() || m.bad || backend.starts != 0 {
					t.Fatal("cleanup retry unexpectedly resumed the switch")
				}
			}
		})
	}
}

func TestCancelProfileSwitchDuringStop(t *testing.T) {
	for _, stopped := range []bool{false, true} {
		m, backend, _ := profileSwitchModel(t)
		m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		_, prepare := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
		_, stop := m.Update(prepare())
		if stop == nil {
			t.Fatalf("switch did not reach shutdown: %q", m.notice)
		}
		var result tea.Msg
		if stopped {
			result = stop()
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
		if !stopped {
			result = stop()
		}
		_, next := m.Update(result)
		if next != nil || backend.starts != 0 || (backend.stops != 0) != stopped ||
			m.config.Selected != "one" || m.op.busy || m.bad || m.running() == stopped {
			t.Fatalf("cancelled switch continued: backend=%+v notice=%q", backend, m.notice)
		}
	}
}
