package tui

import (
	"context"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/geofile"
	"github.com/dalugm/veer/settings"
)

type geoState struct {
	dir   string
	seq   uint64
	files []geofile.FileInfo
}

type geoChoice struct{ value, label string }

var (
	geoRulesets = []geoChoice{{"xray", "Xray official"}, {"loyalsoldier", "Loyalsoldier"}}
	geoSources  = []geoChoice{
		{"github", "GitHub"},
		{"cdn", "jsDelivr"},
		{"fastly", "Fastly"},
	}
)

func (m *Model) openGeo() tea.Cmd {
	m.openForm(
		"geo",
		"GEO UPDATE",
		"Download geoip.dat and geosite.dat. Existing files are retained if the update fails.",
		[]string{"Ruleset", "Download mirror"},
		[]string{"", ""},
	)
	m.notice = ""
	m.form.geoRuleset = m.geoRulesetIndex()
	return nil
}

func (m *Model) geoRulesetIndex() int {
	for i, ruleset := range geoRulesets {
		if ruleset.value == m.config.GeoRuleset {
			return i
		}
	}
	return 0
}

type geoUpdatedMsg struct {
	ruleset string
	err     error
	saveErr error
}

func (m *Model) submitGeo() tea.Cmd {
	ruleset := geoRulesets[m.form.geoRuleset].value
	source := geoSources[m.form.geoSource].value
	c, path, dir := m.config, m.path, m.geo.dir
	ctx, cancel := m.begin("Downloading and verifying Geo assets…")
	report := m.startDownload("Geo")
	return m.workers.track(func() tea.Msg {
		defer cancel()
		if err := ctx.Err(); err != nil {
			return geoUpdatedMsg{err: err}
		}
		if err := geofile.Update(ctx, ruleset, source, dir, report); err != nil {
			return geoUpdatedMsg{err: err}
		}
		c.GeoRuleset = ruleset
		return geoUpdatedMsg{ruleset: ruleset, saveErr: settings.Save(path, c)}
	})
}

func (m *Model) geoUpdated(msg geoUpdatedMsg) tea.Cmd {
	m.finishWork()
	m.bad = msg.err != nil || msg.saveErr != nil
	if msg.err != nil {
		m.notice = msg.err.Error()
		return nil
	}
	// The assets are already installed even if the preference could not be saved.
	if msg.saveErr != nil {
		m.notice = "Geo updated, but saving ruleset failed: " + msg.saveErr.Error()
	} else {
		m.config.GeoRuleset = msg.ruleset
		m.notice = "Geo assets updated."
		m.form = nil
	}
	return m.loadGeoInfo()
}

func (f *form) geoSourceField() bool { return f.kind == "geo" }

func (f *form) geoChoice(field int) (*int, []geoChoice) {
	if field == 0 {
		return &f.geoRuleset, geoRulesets
	}
	return &f.geoSource, geoSources
}

func (f *form) geoSourceView(field int) string {
	index, options := f.geoChoice(field)
	choices := make([]string, len(options))
	for i, source := range options {
		choices[i] = choiceLabel(source.label, i == *index)
	}
	return strings.Join(choices, "   ")
}

func (m *Model) geoUpdateView(w, h int) string {
	f := m.form
	lines := []string{"  " + fieldRow("Destination", profilePath(m.geo.dir, w-6-fieldWidth))}
	for i, label := range []string{"Ruleset", "Mirror"} {
		marker := "  "
		style := faint
		if f.focus == i {
			marker = accent.Render(focusMarker)
			style = strong
		}
		lines = append(lines, marker+style.Width(fieldWidth).Render(label)+f.geoSourceView(i))
	}
	if !m.op.busy {
		lines = append(
			lines,
			panelRule(w-4),
			promptBlock(w-4, h-8, actionHint("Enter", "Download Geo assets")),
		)
	}
	return box(f.title, strings.Join(lines, "\n"), w, h)
}

type geoInfoMsg struct {
	seq   uint64
	files []geofile.FileInfo
}

func (m *Model) loadGeoInfo() tea.Cmd {
	m.geo.seq++
	seq := m.geo.seq
	dir := m.geo.dir
	m.geo.files = nil
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return func() tea.Msg {
		return geoInfoMsg{seq: seq, files: geofile.Inspect(ctx, dir)}
	}
}

func (m *Model) geoAssetsView(width int) string {
	lines := []string{fieldRow("Directory", profilePath(m.geo.dir, width-fieldWidth))}
	if m.geo.files == nil {
		return strings.Join(append(lines, "Reading assets…"), "\n")
	}
	for _, file := range m.geo.files {
		status := ""
		switch {
		case os.IsNotExist(file.Err):
			status = "Not installed"
		case file.Err != nil:
			status = "Unable to read"
		case file.Version != "":
			status = file.Version
		default:
			status = "Modified " + file.Modified.Local().Format("2006-01-02 15:04")
		}
		line := accent.Width(fieldWidth).Render(safe(file.Name)) + safe(status)
		if width >= 74 && !file.Updated.IsZero() {
			line = spread(
				line,
				faint.Render("  Updated "+file.Updated.Local().Format(time.DateTime)),
				width,
			)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
