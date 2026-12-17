package tui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"github.com/charmbracelet/x/ansi"
)

// A binding owns its aliases and the short label used by both help and footers.
type shortcut struct{ key.Binding }

func bind(keys, label, action string) shortcut {
	return shortcut{
		key.NewBinding(key.WithKeys(strings.Fields(keys)...), key.WithHelp(label, action)),
	}
}

type stroke string

func (s stroke) String() string { return string(s) }

func (b shortcut) matches(k string) bool { return key.Matches(stroke(k), b.Binding) }

func (b shortcut) styledHint() string { return b.action(b.Help().Desc) }

func (b shortcut) action(label string) string {
	return actionHint(b.Help().Key, label)
}

func (b shortcut) hint() string {
	h := b.Help()
	return strings.TrimSpace(h.Key + " " + h.Desc)
}

var (
	keyHelp       = bind("?", "?", "help")
	keyFieldHelp  = bind("f1", "F1", "help")
	keyConfirm    = bind("y enter", "y / Enter", "confirm")
	keyDecline    = bind("n esc", "n / Esc", "cancel")
	keyQuit       = bind("q", "q", "quit")
	keyExit       = bind("ctrl+c", "Ctrl+C", "stop and quit")
	keyCancel     = bind("esc", "Esc", "cancel")
	keyBack       = bind("esc q", "Esc", "back")
	keyTab        = bind("1 2 3 4 5", "1–5", "switch pages")
	keyLeft       = bind("left h", "←/h", "previous")
	keyRight      = bind("right l", "→/l", "next")
	keyUp         = bind("up k", "↑/k", "up")
	keyDown       = bind("down j", "↓/j", "down")
	keyHalfUp     = bind("ctrl+u", "Ctrl+U", "half page up")
	keyHalfDown   = bind("ctrl+d", "Ctrl+D", "half page down")
	keyPageUp     = bind("ctrl+b pgup", "Ctrl+B/PgUp", "page up")
	keyPageDown   = bind("ctrl+f pgdown", "Ctrl+F/PgDn", "page down")
	keyHome       = bind("home", "Home", "first")
	keyEnd        = bind("end G", "End/G", "last")
	keyTop        = bind("g", "gg", "first")
	keyConnect    = bind("c", "c", "connect")
	keyRestart    = bind("r", "r", "restart")
	keyStop       = bind("s", "s", "stop")
	keyQR         = bind("y", "y", "QR")
	keyLatency    = bind("t", "t", "TCP test")
	keyPause      = bind("p", "p", "pause/resume")
	keyDetails    = bind("i", "i", "details")
	keyAdd        = bind("a", "a", "add")
	keyEdit       = bind("e", "e", "edit")
	keyRemove     = bind("d delete", "d", "del")
	keySelect     = bind("enter", "Enter", "select")
	keySubscribe  = bind("u", "u", "subscribe")
	keyRefresh    = bind("r", "r", "refresh subscription")
	keySourcePrev = bind("[", "[", "previous source")
	keySourceNext = bind("]", "]", "next source")
	keySearch     = bind("/", "/", "search")
	keyApply      = bind("enter", "Enter", "apply search")
	keyClear      = bind("ctrl+u", "Ctrl+U", "clear")
	keyOpenTool   = bind("enter", "Enter", "open")
	keyVersion    = bind("v", "v", "Xray version")
	keyCheck      = bind("r", "r", "refresh")
	keyNotes      = bind("i", "i", "notes")
	keyInstall    = bind("enter", "Enter", "install")
	keyRestore    = bind("b", "b", "restore")
	keySubmit     = bind("ctrl+s", "Ctrl+S", "submit")
	keyDownload   = bind("enter ctrl+s", "Enter", "download")
	keyReveal     = bind("ctrl+r", "Ctrl+R", "show/hide URL")
	keyNextField  = bind("tab", "Tab", "next field")
	keyPrevField  = bind("shift+tab", "Shift+Tab", "previous field")
)

func hints(keys ...shortcut) string {
	labels := make([]string, len(keys))
	for i, b := range keys {
		labels[i] = b.hint()
	}
	return strings.Join(labels, "  ")
}

func (m *Model) footer(width int) string {
	if width < 82 {
		return " " + keyHelp.hint()
	}
	if m.op.busy && m.op.label != "" {
		return " " + hints(keyCancel, keyExit)
	}
	if m.confirmation != "" {
		return " " + hints(keyConfirm, keyDecline)
	}
	if m.search != nil {
		return " " + hints(keyApply, keyClear, keyCancel)
	}
	if f := m.form; f != nil {
		switch {
		case f.geoSourceField():
			return " ↑/↓ field   ←/→ choose   " + hints(keyDownload, keyHelp, keyBack)
		case f.subscriptionModeField():
			return " h/l or ←/→ configuration   " + hints(keySubmit, keyCancel)
		case f.subscriptionURLField():
			return " " + hints(keyReveal, keyNextField, keySubmit, keyCancel)
		case f.pathField():
			return " ↑/↓ choose  Tab complete  Enter next  " + keyCancel.hint()
		default:
			return " " + hints(keyNextField, keySubmit, keyCancel)
		}
	}
	if m.updates.open {
		if m.updates.notesOpen {
			return " ↑/↓ scroll   PgUp/PgDn page   " + hints(keyHelp, keyBack)
		}
		if m.updates.checking() {
			return " ←/→ channel   " + hints(keyHelp, keyCancel)
		}
		main := " ←/→ channel   " + keyCheck.hint()
		if m.updates.selected() != nil {
			main = " ↑/↓ version  " + main + "   " + hints(keyNotes, keyInstall)
		}
		return main + "   " + hints(keyHelp, keyBack)
	}
	var actions []shortcut
	switch m.page {
	case Profiles:
		actions = []shortcut{
			keySelect,
			keyConnect,
			keyAdd,
			keySubscribe,
			keyEdit,
			keyRemove,
			keySearch,
			keyHelp,
		}
	case Logs:
		return " j/k scroll  gg/G ends  " + keySearch.hint() + "  Esc clear  " + keyPause.hint() + "  " + hints(
			keyHelp,
			keyQuit,
		)
	case Tools:
		return " ↑/↓ or j/k choose   " + hints(keyOpenTool, keyHelp, keyQuit)
	case Settings:
		actions = []shortcut{keyEdit, keyVersion, keyHelp, keyQuit}
	default:
		actions = []shortcut{keyConnect, keyRestart, keyStop, keyQR, keyDetails, keyHelp, keyQuit}
	}
	line := " " + hints(actions...)
	if m.page == Profiles && ansi.StringWidth(line)+5 <= width {
		line = " ↑/↓ " + line
	}
	return line
}
