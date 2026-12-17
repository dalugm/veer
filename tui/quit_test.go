package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

func TestQuitFailurePreservesRestorationRetry(t *testing.T) {
	for _, state := range []session.State{session.Failed, session.Stopping} {
		t.Run(string(state), func(t *testing.T) {
			m, b := restartModel(t)
			b.state, b.cleanupPending = state, state == session.Failed
			b.stopErr = errors.New("DNS restoration failed: denied")
			_, cmd := m.Update(m.quit()())
			if cmd != nil || m.quitting || !m.bad || !strings.Contains(m.notice, "Press s") {
				t.Fatalf("lost recovery: quitting=%v notice=%s", m.quitting, m.notice)
			}
			b.stopErr = nil
			runCommands(m, m.pageKey("s"))
			if m.running() || m.bad || b.stops != 2 {
				t.Fatalf("retry failed: stops=%d notice=%s", b.stops, m.notice)
			}
			// The work fence must permit a fresh connection after recovery.
			runCommands(m, m.connect())
			if b.starts != 1 || !m.running() {
				t.Fatal("new connection remained fenced after recovery")
			}
			_, cmd = m.Update(m.quit()())
			if cmd == nil {
				t.Fatal("successful cleanup did not quit")
			}
			if _, ok := cmd().(tea.QuitMsg); !ok {
				t.Fatal("missing quit message")
			}
		})
	}
}

func TestQuitKeepsPollingUntilCleanupCompletes(t *testing.T) {
	m, b := restartModel(t)
	cmd := m.quit()
	_, poll := m.Update(tickMsg(time.Now()))
	if poll == nil {
		t.Fatal("quitting broke the polling chain needed after a failed quit")
	}
	b.state, b.cleanupPending = session.Failed, true
	b.stopErr = context.DeadlineExceeded
	m.Update(cmd())
	if m.quitting || !m.bad {
		t.Fatal("timeout disabled cleanup retry")
	}
}

func TestQuitWaitsForItsOwnStopResult(t *testing.T) {
	m, _ := restartModel(t)
	disconnect := m.stop()
	quit := m.quit()
	if _, cmd := m.Update(disconnect()); cmd != nil || !m.quitting {
		t.Fatal("a queued disconnect completed the quit request")
	}
	if _, cmd := m.Update(quit()); cmd == nil {
		t.Fatal("quit did not complete after the shutdown result")
	}
}

func TestFailedQuitReconcilesChannelSave(t *testing.T) {
	for _, tc := range []struct {
		name, want string
		saved      bool
	}{
		{name: "queued", want: "stable"},
		{name: "written", want: "preview", saved: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, b := restartModel(t)
			m.config.Profiles[0].Name = "Home"
			b.state, b.cleanupPending, b.stopErr = session.Failed, true, context.DeadlineExceeded
			save := m.chooseChannel("preview")
			m.updateKey("r")
			var result tea.Msg
			if tc.saved {
				result = save()
			}
			if m.quit() != nil {
				t.Fatal("quit closed the worker queue before receiving the pending save")
			}
			if !tc.saved {
				result = save()
			}
			_, quit := m.Update(result)
			if quit == nil {
				t.Fatal("quit never attempted cleanup")
			}
			m.Update(quit())
			if b.stops != 1 || m.quitting || m.op.busy || !m.bad {
				t.Fatal("failed quit did not return to cleanup retry")
			}
			if m.updates.pendingChannel != "" || m.updates.checkAfterSave || m.updates.checking() ||
				m.config.CoreUpdateChannel != tc.want {
				t.Fatal("failed quit left an unfinished channel save or a queued update check")
			}
			disk, err := settings.Load(m.path)
			if err != nil || disk.CoreUpdateChannel != tc.want {
				t.Fatalf(
					"saved channel = %q, want %q, err = %v",
					disk.CoreUpdateChannel,
					tc.want,
					err,
				)
			}
		})
	}
}

func TestQuitAllowsStoppedFailureWithoutPendingCleanup(t *testing.T) {
	m, b := restartModel(t)
	b.state, b.stopErr = session.Failed, errors.New("core already exited")
	_, cmd := m.Update(m.quit()())
	if cmd == nil {
		t.Fatal("terminal could not exit after a core failure without pending cleanup")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("missing quit message")
	}
}
