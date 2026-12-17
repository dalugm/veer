package tui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/engine"
)

type latencyMsg struct {
	id      string
	elapsed time.Duration
	err     error
}

func (m *Model) testLatency() tea.Cmd {
	if !m.hasFocusedProfile() {
		return nil
	}
	p := m.config.Profiles[m.profiles.cursor]
	delete(m.profiles.latencies, p.ID)
	ctx, cancel := m.begin("Testing TCP latency…")
	return m.workers.track(func() tea.Msg {
		defer cancel()
		elapsed, err := engine.VLESSLatency(ctx, p.Path)
		return latencyMsg{p.ID, elapsed, err}
	})
}

func (m *Model) latencyResult(msg latencyMsg) {
	m.finishWork()
	m.notice = ""
	if errors.Is(msg.err, context.Canceled) {
		return
	}
	if msg.err != nil {
		m.bad, m.notice = true, msg.err.Error()
		return
	}
	if m.profiles.latencies == nil {
		m.profiles.latencies = make(map[string]time.Duration)
	}
	m.profiles.latencies[msg.id] = msg.elapsed
}
