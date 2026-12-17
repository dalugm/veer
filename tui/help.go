package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
)

func (m *Model) helpView(w, h int) string {
	title := "KEYBOARD · " + pageNames[m.page]
	var lines []string
	switch {
	case m.confirmation != "":
		lines = []string{hints(keyConfirm, keyDecline)}
	case m.search != nil:
		title = "KEYBOARD · SEARCH"
		lines = []string{hints(keyApply, keyClear, keyCancel)}
	case m.form != nil && !m.form.geoSourceField():
		title = "KEYBOARD · " + strings.ToUpper(m.form.title)
		lines = []string{
			hints(keyNextField, keyPrevField),
			hints(keySubmit, keyCancel),
			"Enter   Next field or submit on last field",
		}
		if m.form.kind == "subscription" {
			lines = append(lines, keyReveal.hint()+" in URL field", "←/→    Choose configuration")
		}
		if m.form.pathField() {
			lines = append(lines, "↑/↓    Choose a path · Tab complete")
		}
	case m.form != nil:
		title = "KEYBOARD · GEO UPDATE"
		lines = []string{
			"↑/↓ or j/k   Move between ruleset and mirror",
			"←/→ or h/l   Change the focused option",
			keyDownload.Help().Key + " / " + keySubmit.Help().Key + "   Download selected ruleset",
			keyCancel.Help().Key + "          Cancel operation / back",
		}
	case m.updates.open:
		title = "KEYBOARD · XRAY UPDATE"
		lines = []string{
			keyTab.hint() + " · Click a tab to switch",
			"↑/↓ or j/k   Choose a version · Wheel to move",
			"←/→ or h/l   Stable / Preview channel",
			keyCheck.Help().Key + "            Refresh releases",
			keyNotes.Help().Key + "            Read release notes · Esc back",
			hints(keyHome, keyEnd) + " · PgUp/PgDn page",
			"Ctrl+d/u     Half page · Ctrl+f/b full page",
			keyInstall.Help().Key + "        Confirm download and install",
			keyRestore.Help().Key + "            Restore previous core",
			keyCancel.Help().Key + "          Cancel operation / back",
		}
	default:
		lines = []string{
			keyTab.hint() + " · h/l or Tab/Shift+Tab",
			hints(keyUp, keyDown) + " · Mouse wheel to scroll",
			hints(keyTop, keyEnd) + " · G follows logs",
			hints(keyHalfUp, keyHalfDown),
			hints(keyPageUp, keyPageDown),
			"",
		}
		switch m.page {
		case Profiles:
			lines = append(
				lines,
				hints(keySearch, keySelect)+"  Esc clear filters",
				keySourcePrev.Help().Key+" / "+keySourceNext.Help().Key+" source  "+hints(
					keyAdd,
					keySubscribe,
					keyRefresh,
				),
				hints(keyEdit, keyRemove, keyQR, keyDetails, keyLatency),
				keyConnect.hint()+"/switch focused profile  "+keyStop.hint(),
			)
		case Logs:
			lines = append(lines, hints(keySearch, keyApply)+"  Esc clear search",
				hints(keyConnect, keyStop, keyAdd),
				"Log messages wrap inside the message column.",
				keyPause.hint()+" · G resumes following the latest output.")
		case Tools:
			lines = append(
				lines,
				keyOpenTool.hint()+" selected tool  "+keyVersion.hint(),
				hints(keyConnect, keyStop, keyAdd),
			)
		case Settings:
			lines = append(lines, hints(keyEdit, keyVersion), hints(keyConnect, keyStop, keyAdd),
				"Forms   "+hints(keyNextField, keySubmit, keyCancel))
		default:
			lines = append(
				lines,
				hints(keyConnect, keyRestart, keyStop, keyAdd),
				hints(keyQR, keyVersion, keyDetails),
			)
		}
	}
	lines = append(lines, "Esc / q / ? close help · "+keyExit.hint())
	content := box(title, strings.Join(lines, "\n"), min(w-2, 76), 16)
	return lipgloss.Place(w, h, lipgloss.Center, lipgloss.Center, content)
}
