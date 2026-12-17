package tui

import (
	"image/color"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/dalugm/veer/session"
	"github.com/dalugm/veer/settings"
)

func sourceModel(t *testing.T) *Model {
	t.Helper()
	m := newTestModel(t)
	m.page, m.width, m.height = Profiles, 110, 24
	m.config.Subscriptions = []settings.Subscription{
		{
			ID:        "s1",
			Name:      "东京",
			Mode:      "tun",
			URL:       "https://example.org/SECRET",
			UpdatedAt: 1700000000,
		},
		{ID: "s2", Name: "Work", Mode: "mixed"},
	}
	m.config.Profiles = []settings.Profile{
		{ID: "a", Name: "Home", Engine: "xray", Path: "/configs/home.json"},
		{ID: "b", Name: "东京 / Tokyo 01", SubscriptionID: "s1", Path: "/configs/tokyo1.json"},
		{ID: "c", Name: "Work / Singapore", SubscriptionID: "s2", Path: "/configs/sg.json"},
		{ID: "d", Name: "东京 / Tokyo 02", SubscriptionID: "s1", Path: "/configs/tokyo2.json"},
	}
	m.config.Selected = "a"
	m.connection.info.ProxyProtocol = "socks"
	return m
}

func TestProfileSourcesCombineWithSearchAndSurviveRefresh(t *testing.T) {
	m := sourceModel(t)
	clickText(t, m, "Work")
	if !slices.Equal(m.visibleProfiles(), []int{2}) || m.profiles.cursor != 2 {
		t.Fatal("wrong source after wide text")
	}
	press(m, '[')
	if !slices.Equal(m.visibleProfiles(), []int{1, 3}) || m.profiles.cursor != 1 {
		t.Fatal("source did not preserve underlying indices")
	}
	view := ansi.Strip(m.View().Content)
	if strings.Contains(view, "SECRET") || !strings.Contains(view, "Updated") ||
		!strings.Contains(view, "TUN") {
		t.Fatalf("invalid profile details\n%s", view)
	}
	press(m, '/')
	press(m, '2')
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.profiles.cursor != 3 || len(m.visibleProfiles()) != 1 {
		t.Fatal("search ignored source")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	if len(m.visibleProfiles()) != 4 {
		t.Fatal("Escape did not clear both filters")
	}
	press(m, ']')
	if !slices.Equal(m.visibleProfiles(), []int{0}) {
		t.Fatal("local filter included a subscription")
	}
	press(m, ']')
	next := m.config
	next.Subscriptions = next.Subscriptions[1:]
	next.Profiles = []settings.Profile{next.Profiles[0], next.Profiles[2]}
	m.Update(configSavedMsg{config: next})
	if len(m.visibleProfiles()) != 2 || !m.hasFocusedProfile() {
		t.Fatal("removed source left a stale filter")
	}
}

func TestProfilesShowActualRunningSelection(t *testing.T) {
	m := sourceModel(t)
	m.connection.active = &connectionDetails{profile: m.config.Profiles[1]}
	m.connection.snapshot.State = session.Running
	m.profiles.cursor = 2
	view := ansi.Strip(m.View().Content)
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, "Running") && !strings.Contains(line, "Tokyo 01") ||
			strings.Contains(line, "Selected") && !strings.Contains(line, "Home") {
			t.Fatalf("mislabeled row %q", line)
		}
	}
	for _, want := range []string{"Selected", "● Running", "› Singapore", "Mixed", "SOCKS", "CONFIG PATH"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q\n%s", want, view)
		}
	}
}

func TestFocusedRunningProfileHighlightsFullRow(t *testing.T) {
	m := sourceModel(t)
	m.profiles.cursor = 1
	m.connection.active = &connectionDetails{profile: m.config.Profiles[m.profiles.cursor]}
	m.connection.snapshot.State = session.Running
	want := color.RGBAModel.Convert(focusRow.GetBackground())

	for _, width := range []int{58, 108} {
		var row string
		for line := range strings.SplitSeq(m.profilesView(width, 20), "\n") {
			if strings.Contains(ansi.Strip(line), "› Tokyo 01") {
				row = line
				break
			}
		}
		if !strings.Contains(ansi.Strip(row), "● Running") {
			t.Fatalf("missing focused running profile at width %d: %q", width, row)
		}
		canvas := lipgloss.NewCanvas(width, 1).Compose(lipgloss.NewLayer(row))
		// The table is inset by one border cell and one padding cell on each side.
		for x := 2; x < width-2; {
			cell := canvas.CellAt(x, 0)
			if cell == nil || cell.Style.Bg == nil ||
				color.RGBAModel.Convert(cell.Style.Bg) != want {
				t.Fatalf("missing row background at column %d of width %d: %q", x, width, row)
			}
			x += max(1, cell.Width)
		}
	}
}

func TestLocalModeInspectionIsDeferredAndRejectsStaleResults(t *testing.T) {
	m := newTestModel(t)
	path := filepath.Join(t.TempDir(), "native.json")
	m.config.Profiles = []settings.Profile{{ID: "a", Name: "Local", Path: path}}
	read := m.switchTab(Profiles)
	if err := os.WriteFile(
		path,
		[]byte(
			`{"inbounds":[{"protocol":"mixed","port":10808}],"outbounds":[{"protocol":"freedom"}]}`,
		),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	older := read()
	if older.(profileModesMsg).paths[path] != "Mixed" {
		t.Fatal("profile was inspected before the command ran")
	}
	if err := os.WriteFile(
		path,
		[]byte(`{"inbounds":[{"protocol":"tun"}],"outbounds":[{"protocol":"freedom"}]}`),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	runCommands(m, m.switchTab(Profiles))
	m.Update(older)
	if !strings.Contains(ansi.Strip(m.View().Content), "TUN") {
		t.Fatal("stale mode replaced latest one")
	}
}

func TestConnectFocusedNeverStartsHiddenProfile(t *testing.T) {
	for _, failSave := range []bool{false, true} {
		m, b := restartModel(t)
		b.state = session.Stopped
		m.page = Profiles
		p := m.config.Profiles[0]
		p.ID, p.Name = "two", "Work"
		m.config.Profiles = append(m.config.Profiles, p)
		m.profiles.filter = "Work"
		m.ensureProfileCursor()
		if failSave {
			m.path = t.TempDir()
		}
		_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Text: "c"})
		runCommands(m, cmd)
		if failSave {
			if !m.bad || b.starts != 0 || m.config.Selected != "one" {
				t.Fatal("failed save connected a profile")
			}
		} else if b.starts != 1 || m.config.Selected != "two" || m.connection.active.profile.ID != "two" {
			t.Fatal("did not connect the focused profile")
		}
		m.profiles.filter = "missing"
		m.ensureProfileCursor()
		if m.chooseFocused(true) != nil {
			t.Fatal("empty filter acted on hidden profile")
		}
	}
}

func TestCancelAfterSelectionWriteDoesNotConnect(t *testing.T) {
	m, b := restartModel(t)
	b.state = session.Stopped
	m.page = Profiles
	p := m.config.Profiles[0]
	p.ID, p.Name = "two", "Second"
	m.config.Profiles = append(m.config.Profiles, p)
	m.profiles.cursor = 1
	save := m.chooseFocused(true)
	result := save()
	m.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	_, cmd := m.Update(result)
	runCommands(m, cmd)
	if m.config.Selected != "two" || b.starts != 0 || m.op.busy {
		t.Fatal("cancel must retain the committed choice without starting Xray")
	}
}
