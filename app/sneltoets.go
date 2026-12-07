package main

import (
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// Overal pauze. Iemand roept "het eten is klaar!": dan moet het geluid meteen stil kunnen,
// ook als er net sommen op het scherm staan of de pincode gevraagd wordt.
//
// De sneltoets is Shift+Enter. Een terminal stuurt voor Shift+Enter hetzelfde als voor Enter,
// dus de terminal (foot) vertaalt Shift+Enter naar F12, en de app luistert naar F12. Op de
// gewone tekstconsole (als de kiosk niet start) werkt F12 zelf.
const pauzeToets = "f12"

func (m *model) pauzeOveral() tea.Cmd {
	a := m.l.nu
	if a == nil {
		m.zeg(m.t("pause.nothing"))
		return nil
	}
	a.stand.Pauze = !a.stand.Pauze
	if a.stand.Pauze {
		m.zeg(m.t("pause.on"))
	} else {
		m.zeg(m.t("pause.off"))
	}
	return m.pauzeCmd(a.stand.Pauze)
}

// footToetsen: dit hoort in foot.ini, zodat Shift+Enter als F12 binnenkomt.
const footToetsen = `
[text-bindings]
# Shift+Enter pauses everything: the app sees it as F12
\x1b[24~ = Shift+Return Shift+KP_Enter
`

// zorgVoorFootToetsen: oudere installaties hebben een foot.ini zonder de pauzetoets. De app
// vult hem aan; foot leest hem bij de volgende start van de app (na een update of herstart).
// Geeft true als het bestand is aangevuld.
func zorgVoorFootToetsen(home string) bool {
	pad := filepath.Join(home, ".config", "foot", "foot.ini")
	data, err := os.ReadFile(pad)
	if err != nil || strings.Contains(string(data), "[text-bindings]") {
		return false
	}
	return veiligSchrijven(pad, append(data, footToetsen...), 0o644) == nil
}
