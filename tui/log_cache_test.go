package tui

import (
	"fmt"
	"strings"
	"testing"
)

func BenchmarkLogBody(b *testing.B) {
	for _, mode := range []string{"idle", "append", "filtered"} {
		b.Run(mode, func(b *testing.B) {
			m := &Model{}
			line := func(i int) string {
				return fmt.Sprintf(
					"2026/10/10 12:00:00 [Info] app/dispatcher: request %d for example.org",
					i,
				)
			}
			for i := range 400 {
				m.connection.snapshot.Logs = append(m.connection.snapshot.Logs, line(i))
			}
			if mode == "filtered" {
				m.logs.filter = "REQUEST"
			}
			m.logBody(96, 24)
			b.ReportAllocs()
			for b.Loop() {
				if mode == "append" {
					m.connection.snapshot.LogCount++
					m.connection.snapshot.Logs = append(
						m.connection.snapshot.Logs[1:],
						line(int(m.connection.snapshot.LogCount)+400),
					)
				}
				m.logBody(96, 24)
			}
		})
	}
}

func TestLogBodyChangesWithContentWidthAndFilter(t *testing.T) {
	m := newTestModel(t)
	m.connection.snapshot.Logs = []string{"first", "second unique long message", "first"}
	if got := m.logBody(96, 24); strings.Count(got, "first") != 2 {
		t.Fatal(got)
	}
	m.connection.snapshot.Logs[0] = "replacement"
	got := m.logBody(96, 24)
	if strings.Count(got, "first") != 1 || !strings.Contains(got, "replacement") {
		t.Fatal(got)
	}
	m.logs.filter = "UNIQUE"
	got = m.logBody(96, 24)
	if strings.Contains(got, "first") || !strings.Contains(got, "second") {
		t.Fatal(got)
	}
	if len(m.logLines(40)) <= 1 {
		t.Fatal("did not rewrap after resize")
	}
	m.logs.filter = ""
	if len(m.logLines(96)) != 3 {
		t.Fatal("clearing filter did not restore hidden lines")
	}
	m.logs.filter = "UNIQUE"
	m.logs.resetSession()
	if len(m.logLines(96)) != 1 {
		t.Fatal("session reset lost filter")
	}
}
