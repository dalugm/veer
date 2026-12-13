package tui

import (
	"context"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/geofile"
)

type geoChoice struct{ value, label string }

var (
	geoRulesets = []geoChoice{{"xray", "Xray official"}, {"loyalsoldier", "Loyalsoldier"}}
	geoSources  = []geoChoice{
		{"github", "GitHub"},
		{"cdn", "jsDelivr"},
		{"fastly", "Fastly"},
	}
)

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
	lines := []string{"  " + fieldRow("Destination", profilePath(m.geoDir, w-6-fieldWidth))}
	for i, label := range []string{"Ruleset", "Mirror"} {
		marker := "  "
		style := faint
		if f.focus == i {
			marker = accent.Render(focusMarker)
			style = strong
		}
		lines = append(lines, marker+style.Width(fieldWidth).Render(label)+f.geoSourceView(i))
	}
	if !m.busy {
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
	m.geoSeq++
	seq := m.geoSeq
	dir := m.geoDir
	m.geoFiles = nil
	ctx := m.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return func() tea.Msg {
		return geoInfoMsg{seq: seq, files: geofile.Inspect(ctx, dir)}
	}
}

func (m *Model) geoAssetsView(width int) string {
	lines := []string{fieldRow("Directory", profilePath(m.geoDir, width-fieldWidth))}
	if m.geoFiles == nil {
		return strings.Join(append(lines, "Reading assets…"), "\n")
	}
	for _, file := range m.geoFiles {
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
