package tui

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/settings"
)

func TestFocusedProfileTCPTest(t *testing.T) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	path := filepath.Join(t.TempDir(), "test.json")
	data := fmt.Sprintf(
		`{"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"127.0.0.1","port":%d}]}}]}`,
		l.Addr().(*net.TCPAddr).Port,
	)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	m := newTestModel(t)
	m.config.Profiles = []settings.Profile{
		{ID: "a", Name: "first"},
		{ID: "b", Name: "second", Path: path},
	}
	m.page, m.profiles.cursor, m.config.Selected = Profiles, 1, "a"
	cmd := m.pageKey("t")
	if cmd == nil || !m.op.busy {
		t.Fatal("missing TCP test")
	}
	m.Update(cmd())
	view := ansi.Strip(m.profileBody(100, 12))
	if m.bad || m.op.busy || m.config.Selected != "a" || !strings.Contains(view, " ms") ||
		strings.Contains(view, "127.0.0.1") {
		t.Fatalf("%s %s", view, m.notice)
	}
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, " ms") && !strings.Contains(line, "second") {
			t.Fatal("latency not on tested row", view)
		}
	}
	if !strings.Contains(ansi.Strip(m.profileBody(72, 12)), " ms") {
		t.Fatal("missing compact latency")
	}
	m.profiles.cursor = 0
	if strings.Contains(ansi.Strip(m.profileBody(72, 12)), " ms") {
		t.Fatal("result moved with cursor")
	}
	m.profiles.cursor = 1
	cmd = m.pageKey("t")
	m.op.cancel()
	m.Update(cmd())
	if m.bad || m.op.busy || len(m.profiles.latencies) > 0 {
		t.Fatalf("cancelled: %s", m.notice)
	}
}
