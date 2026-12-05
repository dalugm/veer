// Package tui implements Veer screens, forms and asynchronous user actions.
package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/download"
	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/geofile"
	"github.com/dalugm/veer/settings"
)

type form struct {
	subscriptionID           string
	subscriptionMode         int
	subscriptionTemplate     string
	subscriptionTag          string
	kind, title, description string
	labels                   []string
	inputs                   []textinput.Model
	focus                    int
	geoSource, geoRuleset    int
	pathSeq                  uint64
	pathItems                []string
	pathIndex                int
	pathLoading              bool
	pathAccept               bool
}

func (m *Model) openForm(kind, title, description string, labels, values []string) {
	m.clearPathCompletion()
	f := &form{kind: kind, title: title, description: description, labels: labels}
	for i := range labels {
		in := textinput.New()
		in.Prompt = "  "
		in.CharLimit = 2048
		in.SetValue(values[i])
		f.inputs = append(f.inputs, in)
	}
	f.inputs[0].Focus()
	f.resize(m.width)
	m.form = f
	m.notice = "Tab / Enter next field · Ctrl+S submit · Esc cancel"
	m.bad = false
}

func (f *form) resize(width int) {
	for i := range f.inputs {
		f.inputs[i].SetWidth(max(12, min(width-16, 76)))
	}
}

func (m *Model) openImport() {
	m.openForm(
		"import",
		"Add a profile",
		"Use an existing Xray JSON config. Its file and relative assets stay in place.",
		[]string{"Profile name", "Xray config path"},
		[]string{"", ""},
	)
}

func (m *Model) openEdit() tea.Cmd {
	if !m.hasFocusedProfile() {
		return nil
	}
	p := m.config.Profiles[m.cursor]
	if source, ok := m.config.Subscription(p.SubscriptionID); ok {
		m.openSubscription(source)
		return nil
	}
	m.openForm(
		"edit",
		"Edit profile",
		"Change the profile name or Xray JSON config path.",
		[]string{"Profile name", "Xray config path"},
		[]string{p.Name, p.Path},
	)
	return m.requestPathCompletion()
}

func (m *Model) openSettings() tea.Cmd {
	m.openForm(
		"settings",
		"Engine settings",
		"Xray runs as an external process. Geo assets use the directory shown in Tools.",
		[]string{
			"Xray executable (name in PATH or full path)",
			"TUN DNS mode: auto / custom / off",
			"Custom DNS servers, comma-separated",
			"macOS network service (blank = automatic)",
		},
		[]string{
			m.config.EnginePath,
			m.config.DNSMode,
			m.config.DNS,
			m.config.NetworkService,
		},
	)
	return m.requestPathCompletion()
}

func (m *Model) openGeo() tea.Cmd {
	m.openForm(
		"geo",
		"GEO UPDATE",
		"Download geoip.dat and geosite.dat. Existing files are retained if the update fails.",
		[]string{"Ruleset", "Download mirror"},
		[]string{"", ""},
	)
	m.notice = ""
	if m.config.GeoRuleset == "loyalsoldier" {
		m.form.geoRuleset = 1
	}
	return nil
}

func (m *Model) updateForm(message tea.Msg) tea.Cmd {
	f := m.form
	if key, ok := message.(tea.KeyPressMsg); ok {
		if key.String() == "?" && f.geoSourceField() {
			m.showHelp = true
			return nil
		}
		if key.String() == "esc" {
			if m.busy {
				if m.cancelWork != nil {
					m.cancelWork()
					m.notice = "Cancelling…"
				}
				return nil
			}
			m.clearPathCompletion()
			m.form = nil
			m.notice = "Cancelled."
			m.bad = false
			return nil
		}
		if m.busy {
			return nil
		}
		if f.subscriptionURLField() && key.String() == "ctrl+r" {
			f.toggleSubscriptionURL()
			return nil
		}
		if handled, cmd := m.pathKey(key.String()); handled {
			return cmd
		}
		if f.geoSourceField() {
			index, choices := f.geoChoice(f.focus)
			switch key.String() {
			case "down", "j":
				f.focus = 1
				return nil
			case "up", "k":
				f.focus = 0
				return nil
			case "enter":
				return m.submitForm()
			case "right", "l":
				*index = (*index + 1) % len(choices)
				return nil
			case "left", "h":
				*index = (*index + len(choices) - 1) % len(choices)
				return nil
			}
		}
		if f.subscriptionModeField() {
			switch key.String() {
			case "right", "down", "l", "j":
				f.setSubscriptionMode((f.subscriptionMode+1)%len(subscriptionModes), m.width)
				return nil
			case "left", "up", "h", "k":
				f.setSubscriptionMode(
					(f.subscriptionMode+len(subscriptionModes)-1)%len(subscriptionModes),
					m.width,
				)
				return nil
			}
		}
		switch key.String() {
		case "ctrl+s":
			return m.submitForm()
		case "enter":
			if f.focus == len(f.inputs)-1 {
				return m.submitForm()
			}
			fallthrough
		case "tab":
			m.clearPathCompletion()
			f.inputs[f.focus].Blur()
			f.focus = (f.focus + 1) % len(f.inputs)
			return tea.Batch(f.inputs[f.focus].Focus(), m.requestPathCompletion())
		case "shift+tab":
			m.clearPathCompletion()
			f.inputs[f.focus].Blur()
			f.focus = (f.focus + len(f.inputs) - 1) % len(f.inputs)
			return tea.Batch(f.inputs[f.focus].Focus(), m.requestPathCompletion())
		}
	}
	if m.busy || f.geoSourceField() || f.subscriptionModeField() {
		return nil
	}
	before, pos := f.inputs[f.focus].Value(), f.inputs[f.focus].Position()
	var cmd tea.Cmd
	f.inputs[f.focus], cmd = f.inputs[f.focus].Update(message)
	if f.pathField() &&
		(before != f.inputs[f.focus].Value() || pos != f.inputs[f.focus].Position()) {
		return tea.Batch(cmd, m.requestPathCompletion())
	}
	return cmd
}

func (m *Model) submitForm() tea.Cmd {
	f := m.form
	if f == nil || m.busy {
		return nil
	}
	m.clearPathCompletion()
	if f.kind == "subscription" {
		return m.submitSubscription()
	}
	values := make([]string, len(f.inputs))
	for i := range values {
		values[i] = strings.TrimSpace(f.inputs[i].Value())
	}
	if f.kind == "geo" {
		values[0], values[1] = geoRulesets[f.geoRuleset].value, geoSources[f.geoSource].value
	}
	label := "Saving…"
	if f.kind == "geo" {
		label = "Downloading and verifying Geo assets…"
	}
	ctx, cancel := m.begin(label)
	var report func(download.Progress)
	if f.kind == "geo" {
		report = m.startDownload("Geo")
	}
	c := m.config
	c.Profiles = append([]settings.Profile(nil), c.Profiles...)
	path := m.path
	cursor := m.cursor
	kind := f.kind
	geoDir := m.geoDir
	return m.workers.track(func() tea.Msg {
		defer cancel()
		if err := ctx.Err(); err != nil {
			return actionMsg{err: err}
		}
		switch kind {
		case "import":
			if err := c.AddProfile(values[0], cleanPath(values[1])); err != nil {
				return actionMsg{err: err}
			}
		case "edit":
			if values[0] == "" {
				return actionMsg{err: fmt.Errorf("enter a profile name")}
			}
			path := cleanPath(values[1])
			if path == "" {
				return actionMsg{err: fmt.Errorf("enter an Xray config path")}
			}
			path, err := filepath.Abs(path)
			if err != nil {
				return actionMsg{err: err}
			}
			if _, err := engine.Inspect(path); err != nil {
				return actionMsg{err: err}
			}
			for i, profile := range c.Profiles {
				if i != cursor && profile.Path == path {
					return actionMsg{err: fmt.Errorf("this config is already in Profiles")}
				}
			}
			c.Profiles[cursor].Name = values[0]
			c.Profiles[cursor].Path = path
		case "settings":
			if values[0] == "" {
				return actionMsg{err: fmt.Errorf("enter an Xray executable")}
			}
			c.EnginePath = cleanPath(values[0])
			if strings.ContainsAny(c.EnginePath, `/\`) {
				p, err := filepath.Abs(c.EnginePath)
				if err != nil {
					return actionMsg{err: err}
				}
				c.EnginePath = p
			}
			c.DNSMode = strings.ToLower(values[1])
			c.DNS = values[2]
			c.NetworkService = values[3]
			if _, err := c.DNSServers(); err != nil {
				return actionMsg{err: err}
			}
		case "geo":
			err := geofile.Update(ctx, values[0], values[1], geoDir, report)
			if err != nil {
				return actionMsg{err: err}
			}
			c.GeoRuleset = values[0]
			if err := settings.Save(path, c); err != nil {
				return actionMsg{err: fmt.Errorf("geo updated, but saving ruleset failed: %w", err)}
			}
			return actionMsg{
				config: &c, info: inspectSelected(c),
				notice:     "Geo assets updated.",
				closeForm:  true,
				geoUpdated: true,
			}
		}
		if kind == "settings" {
			geoDir = engine.GeoDirectory(c.EnginePath, settings.GeoDirectory(path))
		}
		err := settings.Save(path, c)
		return actionMsg{
			geoDir:    geoDir,
			err:       err,
			config:    &c,
			notice:    "Saved.",
			closeForm: err == nil,
			info:      inspectSelected(c),
		}
	})
}

func cleanPath(s string) string {
	return settings.ExpandPath(strings.Trim(strings.TrimSpace(s), "\"'"))
}
