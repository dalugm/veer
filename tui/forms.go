// Package tui implements Veer screens, forms and asynchronous user actions.
package tui

import (
	"errors"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/dalugm/veer/profile"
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
	p := m.config.Profiles[m.profiles.cursor]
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

func (m *Model) updateForm(message tea.Msg) tea.Cmd {
	f := m.form
	if key, ok := message.(tea.KeyPressMsg); ok {
		if keyHelp.matches(key.String()) && f.geoSourceField() {
			m.showHelp = true
			return nil
		}
		if keyCancel.matches(key.String()) {
			if m.op.busy {
				if m.op.cancel != nil {
					m.op.cancel()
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
		if m.op.busy {
			return nil
		}
		if f.subscriptionURLField() && keyReveal.matches(key.String()) {
			f.toggleSubscriptionURL()
			return nil
		}
		if handled, cmd := m.pathKey(key.String()); handled {
			return cmd
		}
		if f.geoSourceField() {
			index, choices := f.geoChoice(f.focus)
			switch {
			case keyDown.matches(key.String()):
				f.focus = 1
				return nil
			case keyUp.matches(key.String()):
				f.focus = 0
				return nil
			case keyDownload.matches(key.String()):
				return m.submitForm()
			case keyRight.matches(key.String()):
				*index = (*index + 1) % len(choices)
				return nil
			case keyLeft.matches(key.String()):
				*index = (*index + len(choices) - 1) % len(choices)
				return nil
			}
		}
		if f.subscriptionModeField() {
			switch {
			case keyRight.matches(key.String()), keyDown.matches(key.String()):
				f.setSubscriptionMode((f.subscriptionMode+1)%len(subscriptionModes), m.width)
				return nil
			case keyLeft.matches(key.String()), keyUp.matches(key.String()):
				f.setSubscriptionMode(
					(f.subscriptionMode+len(subscriptionModes)-1)%len(subscriptionModes),
					m.width,
				)
				return nil
			}
		}
		switch {
		case keySubmit.matches(key.String()):
			return m.submitForm()
		case keySelect.matches(key.String()):
			if f.focus == len(f.inputs)-1 {
				return m.submitForm()
			}
			fallthrough
		case keyNextField.matches(key.String()):
			m.clearPathCompletion()
			f.inputs[f.focus].Blur()
			f.focus = (f.focus + 1) % len(f.inputs)
			return tea.Batch(f.inputs[f.focus].Focus(), m.requestPathCompletion())
		case keyPrevField.matches(key.String()):
			m.clearPathCompletion()
			f.inputs[f.focus].Blur()
			f.focus = (f.focus + len(f.inputs) - 1) % len(f.inputs)
			return tea.Batch(f.inputs[f.focus].Focus(), m.requestPathCompletion())
		}
	}
	if m.op.busy || f.geoSourceField() || f.subscriptionModeField() {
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
	if f == nil || m.op.busy {
		return nil
	}
	m.clearPathCompletion()
	switch f.kind {
	case "subscription":
		return m.submitSubscription()
	case "geo":
		return m.submitGeo()
	}
	values := make([]string, len(f.inputs))
	for i := range values {
		values[i] = strings.TrimSpace(f.inputs[i].Value())
	}
	kind, cursor := f.kind, m.profiles.cursor
	return m.saveConfig("Saving…", "Saved.", func(c *settings.Config) error {
		switch kind {
		case "import":
			return profile.AddLocal(c, values[0], cleanPath(values[1]))
		case "edit":
			return profile.EditLocal(c, cursor, values[0], cleanPath(values[1]))
		case "settings":
			return applySettings(c, values)
		default:
			return errors.New("unknown form")
		}
	})
}

func applySettings(c *settings.Config, values []string) error {
	c.EnginePath = cleanPath(values[0])
	if c.EnginePath == "" {
		return errors.New("enter an Xray executable")
	}
	if strings.ContainsAny(c.EnginePath, `/\`) {
		p, err := filepath.Abs(c.EnginePath)
		if err != nil {
			return err
		}
		c.EnginePath = p
	}
	c.DNSMode = strings.ToLower(values[1])
	c.DNS = values[2]
	c.NetworkService = values[3]
	_, err := c.DNSServers()
	return err
}

func cleanPath(s string) string {
	return settings.ExpandPath(strings.Trim(strings.TrimSpace(s), "\"'"))
}
