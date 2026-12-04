package tui

import "testing"

func TestFileLogsPreserveSourceAndComponent(t *testing.T) {
	got := parseLog("[error] 2026/10/05 01:28:00.123 [Warning] proxy/vless: failed")
	if got.time != "01:28:00" || got.level != "WARN" || got.source != "error" ||
		got.message != "proxy/vless: failed" {
		t.Fatalf("%+v", got)
	}
}

func TestConsoleAccessLog(t *testing.T) {
	const message = "from tcp:10.0.0.2:63182 accepted tcp:111.6.193.43:443 [tun -> direct]"
	got := parseLog("2026/12/04 11:38:52 " + message)
	if got.time != "11:38:52" || got.source != "access" || got.level != "—" ||
		got.message != message {
		t.Fatalf("%+v", got)
	}
}
