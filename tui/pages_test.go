package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

func TestPagesRemainSeparateAtEverySize(t *testing.T) {
	m := newTestModel(t)
	m.config.Profiles = []settings.Profile{
		{ID: "one", Name: "Home", Path: "/profiles/home.json", Engine: "xray"},
	}
	m.config.Selected = "one"
	m.connection.snapshot.Logs = []string{"log-only-marker"}
	for _, size := range [][2]int{{160, 48}, {120, 36}, {80, 24}, {60, 18}} {
		m.page = Overview
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := ansi.Strip(m.View().Content)
		if strings.Contains(view, "ENGINE LOGS") || strings.Contains(view, "log-only-marker") ||
			strings.Contains(view, "/profiles/home.json") {
			t.Fatal("overview contains secondary detail")
		}
		if !strings.Contains(view, "TRAFFIC") || !strings.Contains(view, "Home") ||
			!strings.Contains(view, "? help") {
			t.Fatal(view)
		}
		for line := range strings.SplitSeq(view, "\n") {
			if ansi.StringWidth(line) > size[0] {
				t.Fatal("overflow")
			}
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
		if m.page != Profiles {
			t.Fatal("Tab must switch pages at every size")
		}
		if !strings.Contains(m.View().Content, "/profiles/home.json") {
			t.Fatal("focused path missing")
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
		if m.page != Overview {
			t.Fatal("Shift+Tab must return to Overview")
		}
	}
}

func TestEmptyAndSettingsPanelsAtMinimumSize(t *testing.T) {
	m, _ := updaterModel(t)
	m.Update(tea.WindowSizeMsg{Width: 60, Height: 18})
	m.path = "/path/to/a/very/long/veer/settings/directory/settings.json"
	for _, tc := range []struct {
		page Page
		want []string
	}{
		{Overview, []string{"Add config", "Open Profiles"}},
		{Profiles, []string{"Add config", "Import subscription"}},
		{Tools, []string{"Update Xray", "Update Geo assets"}},
		{Settings, []string{"Installed", "TUN DNS", "Service", "settings.json"}},
	} {
		m.page = tc.page
		view := ansi.Strip(m.View().Content)
		for _, want := range tc.want {
			if !strings.Contains(view, want) {
				t.Fatalf("missing %q on %s\n%s", want, pageNames[tc.page], view)
			}
		}
	}
	m.page = Tools
	press(m, 'u')
	if view := ansi.Strip(
		m.View().Content,
	); !strings.Contains(view, "Check for releases") ||
		!strings.Contains(view, "Stable releases only") {
		t.Fatalf("missing manual check at minimum size\n%s", view)
	}
}

func TestNarrowFooterOnlyShowsHelp(t *testing.T) {
	m := newTestModel(t)
	for _, page := range []Page{Overview, Profiles, Logs, Tools, Settings} {
		m.page = page
		m.Update(tea.WindowSizeMsg{Width: 60, Height: 18})
		view := ansi.Strip(m.View().Content)
		if !strings.Contains(view, "? help") {
			t.Fatalf("missing help prompt on %v:\n%s", page, view)
		}
		for _, hidden := range []string{"a add", "e edit", "d delete", "j/k scroll", "g Geo assets", "v Xray version"} {
			if strings.Contains(view, hidden) {
				t.Fatalf("narrow footer leaked %q on %v:\n%s", hidden, page, view)
			}
		}
	}
	// Workflow screens use the same compact footer; their shortcuts are
	// documented by the help view instead of consuming narrow-screen space.
	m.openImport()
	if view := ansi.Strip(m.View().Content); !strings.HasSuffix(strings.TrimSpace(view), "? help") {
		t.Fatalf("form footer leaked on narrow screen:\n%s", view)
	}
	m.form = nil
	m.search = &listSearch{}
	view := ansi.Strip(m.View().Content)
	if !strings.Contains(view, "? help") || strings.Contains(view, "apply search") {
		t.Fatalf("search footer leaked on narrow screen:\n%s", view)
	}
	m.search = nil
	m.updates.open = true
	if view := ansi.Strip(m.View().Content); !strings.HasSuffix(strings.TrimSpace(view), "? help") {
		t.Fatalf("update footer leaked on narrow screen:\n%s", view)
	}
	m.updates.open = false
	m.op.busy = true
	if view := ansi.Strip(m.View().Content); !strings.HasSuffix(strings.TrimSpace(view), "? help") {
		t.Fatalf("busy footer leaked on narrow screen:\n%s", view)
	}
	m.op.busy = false
	for _, size := range [][2]int{{82, 24}, {100, 32}} {
		m.page = Profiles
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := ansi.Strip(m.View().Content)
		for _, want := range []string{"add", "edit", "del", "connect", "Enter", "search", "? help"} {
			if !strings.Contains(view, want) {
				t.Fatalf("missing %q at %v:\n%s", want, size, view)
			}
		}
	}
}

func TestProfilesShowSelectionAndFocusedConfig(t *testing.T) {
	m := newTestModel(t)
	m.page = Profiles
	path := "/configs/" + strings.Repeat("海外节点/", 12) + "office.json"
	m.config.Profiles = []settings.Profile{
		{ID: "home", Name: "Home", Engine: "xray", Path: "/configs/home.json"},
		{ID: "office", Name: "Office", Engine: "xray", Path: path},
	}
	m.config.Selected = "home"
	press(m, 'j')

	for _, size := range [][2]int{{60, 19}, {120, 36}} {
		m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := ansi.Strip(m.View().Content)
		for _, want := range []string{"CONFIG PATH", "› Office", "Focused  Office", "office.json"} {
			if !strings.Contains(view, want) {
				t.Fatalf("missing %q at %v:\n%s", want, size, view)
			}
		}
		for line := range strings.SplitSeq(view, "\n") {
			if ansi.StringWidth(line) > size[0] {
				t.Fatalf("line overflow at %v: %s", size, line)
			}
			if strings.Contains(line, "Selected") && !strings.Contains(line, "Home") {
				t.Fatalf("cursor was displayed as the selected profile: %s", line)
			}
		}
		if !strings.Contains(view, "Selected") {
			t.Fatalf("selected profile not marked at %v:\n%s", size, view)
		}
	}
	press(m, 'i')
	if !m.showDetails || !strings.Contains(strings.Join(m.detailLines(240), "\n"), path) {
		t.Fatal("details did not show the full focused path")
	}
}

func TestProfileSearchUsesOriginalIndices(t *testing.T) {
	m := newTestModel(t)
	m.page = Profiles
	m.config.Profiles = []settings.Profile{
		{ID: "a", Name: "Home"},
		{ID: "b", Name: "Work"},
		{ID: "c", Name: "Weekend"},
	}
	press(m, '/')
	for _, r := range "we" {
		press(m, r)
	}
	if m.profiles.cursor != 2 || len(m.visibleProfiles()) != 1 {
		t.Fatal("search did not find original profile")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	_, cmd := m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("no selection action")
	}
	m.Update(cmd())
	if m.config.Selected != "c" {
		t.Fatal("selected hidden profile")
	}
	press(m, '/')
	m.Update(tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl})
	for _, r := range "missing" {
		press(m, r)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.profiles.cursor != -1 {
		t.Fatal("empty results have an actionable cursor")
	}
	for _, r := range "edy" {
		_, cmd = m.Update(tea.KeyPressMsg{Code: r, Text: string(r)})
		if cmd != nil || m.form != nil || m.confirmation != "" {
			t.Fatal("empty result acted on hidden profile")
		}
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if len(m.visibleProfiles()) != 3 {
		t.Fatal("escape did not clear filter")
	}
	press(m, '/')
	press(m, 'q')
	if m.quitting {
		t.Fatal("search swallowed normal text as a command")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.profiles.filter != "" {
		t.Fatal("cancel did not restore filter")
	}
}

func TestStructuredLogsWrapAndSanitize(t *testing.T) {
	got := parseLog("2026/09/08 12:34:56.123 [Warning] [123] proxy/vless: hello")
	if got.time != "12:34:56" || got.level != "WARN" || got.source != "proxy/vless" ||
		got.message != "[123] hello" {
		t.Fatalf("parsed: %#v", got)
	}
	raw := parseLog("unrecognized output stays visible")
	if raw.message != "unrecognized output stays visible" {
		t.Fatal("lost raw output")
	}
	m := newTestModel(t)
	m.connection.snapshot.Logs = []string{
		"2026/09/08 12:34:56 [Error] proxy: " + strings.Repeat("中文消息", 20) + "\x1b[2J",
	}
	rows := m.logLines(56)
	if len(rows) < 2 {
		t.Fatal("long line not wrapped")
	}
	for i, row := range rows {
		clean := ansi.Strip(row)
		if ansi.StringWidth(row) > 56 || strings.Contains(row, "\x1b[2J") {
			t.Fatal("unsafe or overflowing row")
		}
		if i > 0 && !strings.HasPrefix(clean, strings.Repeat(" ", logPrefixWidth)) {
			t.Fatal("continuation not aligned")
		}
	}
}

func TestHelpClosesWithoutQuitting(t *testing.T) {
	m := newTestModel(t)
	m.width, m.height = 60, 18
	m.page = Profiles
	press(m, '?')
	view := ansi.Strip(m.View().Content)
	for _, want := range []string{"KEYBOARD", "/ search", "e edit", "Esc / q"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing help %q\n%s", want, view)
		}
	}
	press(m, 'q')
	if m.showHelp || m.quitting {
		t.Fatal("q should close help only")
	}
}

func TestConnectionDetailsAreExplicit(t *testing.T) {
	m := newTestModel(t)
	m.width, m.height = 60, 18
	path := "/profiles/" + strings.Repeat("long-directory/", 15) + "home.json"
	m.config.Profiles = []settings.Profile{{ID: "one", Name: "Home", Path: path, Engine: "xray"}}
	m.config.Selected = "one"
	press(m, 'i')
	if !m.showDetails {
		t.Fatal("missing details")
	}
	press(m, 'G')
	if !strings.Contains(ansi.Strip(m.View().Content), "home.json") {
		t.Fatal("path tail inaccessible")
	}
	press(m, 'q')
	if m.showDetails || m.quitting {
		t.Fatal("q must close details only")
	}
}

func TestOverviewListenerAfterConfigRefresh(t *testing.T) {
	m := newTestModel(t)
	m.config.Profiles = []settings.Profile{{ID: "node", Name: "Node", Engine: "xray"}}
	m.config.Selected = "node"
	m.page = Overview
	m.connection.info.Endpoints = []string{"127.0.0.1:10809"}
	m.connection.snapshot.Endpoints = []string{"127.0.0.1:10808"}
	for _, tc := range []struct {
		state          session.State
		want, unwanted string
	}{
		{session.Running, "10808", "10809"}, {session.Stopped, "10809", "10808"},
	} {
		m.connection.snapshot.State = tc.state
		for _, view := range []string{m.overviewView(100, 20), strings.Join(m.detailLines(100), "\n")} {
			if !strings.Contains(view, tc.want) || strings.Contains(view, tc.unwanted) {
				t.Fatalf("%s listener mismatch: %s", tc.state, view)
			}
		}
	}
}

func TestClickRenderedTabs(t *testing.T) {
	m := newTestModel(t)
	m.op.busy = true
	row := strings.Split(ansi.Strip(m.View().Content), "\n")[2]
	if m.View().MouseMode != tea.MouseModeCellMotion {
		t.Fatal("mouse disabled")
	}
	for i, name := range pageNames {
		x := strings.Index(row, name)
		_, cmd := m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: x, Y: 2})
		if x < 0 || m.page != Page(i) || !m.op.busy || (cmd != nil) != (Page(i) == Tools) {
			t.Fatalf("click %s", name)
		}
	}
	m.confirmation = "quit"
	m.Update(tea.MouseClickMsg{Button: tea.MouseLeft, X: 2, Y: 2})
	if m.page != Settings {
		t.Fatal("clicked through confirmation")
	}
}
