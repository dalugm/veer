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
		label := "○ " + source.label
		style := faint
		if i == *index {
			label = "● " + source.label
			style = accent.Bold(true)
		}
		choices[i] = style.Render(label)
	}
	return "  " + strings.Join(choices, "   ")
}

func (m *Model) geoUpdateView(w, h int) string {
	f := m.form
	lines := make([]string, 0, 6)
	for i, label := range []string{"Ruleset", "Mirror"} {
		marker := "  "
		if f.focus == i {
			marker = accent.Render("› ")
		}
		lines = append(lines, marker+strong.Render(label)+f.geoSourceView(i))
	}
	lines = append(lines, "", faint.Render("Destination  ")+safe(m.geoDir))
	if !m.busy {
		lines = append(lines, accent.Render("Enter to download"))
	}
	return box("Update Geo assets", strings.Join(lines, "\n"), w, h)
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

func (m *Model) geoAssetsView(compact bool) string {
	lines := []string{faint.Render("Directory  " + safe(m.geoDir))}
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
		lines = append(lines, accent.Render(safe(file.Name))+"  "+status)
		if !compact && !file.Updated.IsZero() {
			lines = append(
				lines,
				faint.Render("  Updated "+file.Updated.Local().Format(time.DateTime)),
			)
		}
	}
	return strings.Join(lines, "\n")
}
