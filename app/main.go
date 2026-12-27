// Unscroll: een rustige luister- en ontdekcomputer voor kinderen.
// Draait als volledig-scherm terminal-app op oude laptops, netbooks en Raspberry Pi's.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var versie = "dev" // wordt bij het bouwen gezet met -ldflags

const (
	tabStart = iota
	tabLuisteren
	tabLezen
	tabLeren
	tabMaatje
	tabOntdekken
	tabDenksport
	tabSchrijfhoek
	tabVandaag
	tabSysteem
)

// sleutels in de vertalingen per tabblad
var tabSleutels = []string{"tab.start", "tab.listen", "tab.read", "tab.learn", "", "tab.discover", "tab.puzzles", "tab.write", "tab.today", "tab.system"}
var menuSleutels = []string{"", "menu.listen", "menu.read", "menu.learn", "menu.buddy", "menu.discover", "menu.puzzles", "menu.write", "menu.today", "menu.system"}
var straksSleutels = map[int]string{}

type tickMsg time.Time
type statusMsg struct {
	wifi, accu string
	vol        int
}

const (
	veldComputer = iota
	veldNaam
	veldMaatje
	veldGezicht
	veldThema
	veldTaal
	aantalVelden
)

type model struct {
	inst       Instellingen
	ouders     Ouders
	oudersFout error

	tab, sel     int
	breed, hoog  int
	nu           time.Time
	velden       []textinput.Model // computer, naam, maatje
	focus        int               // -1 niets, anders een veld* constante
	pin          textinput.Model
	pinOpen      bool
	ouderModus   bool
	ontgrendeld  time.Time
	laatsteToets time.Time
	nieuw        string       // een nieuwe versie die klaarstaat maar nog niet draait
	nieuws       []nieuwsItem // wat er nieuw is sinds het kind het laatst keek
	diag         *diagStaat   // diagnose in de ouderstand
	melding      string
	bewaarFout   string // blijft staan zolang bewaren niet lukt
	meldingTot   time.Time
	wifi, accu   string
	vol          int
	l            *luister
	mj           *maatjeStaat
	ls           *leesStaat
	od           *ontdekStaat
	vd           *vandaagStaat
	sh           *schrijfStaat
	oi           *ouderInstStaat
	ouderPin     string // alleen zolang de ouderstand aan is, voor het wijzigen van instellingen
	bijwerken    bool   // de ouder liet nu bijwerken (U) en dat loopt nog

	afsluiten         string // "poweroff" of "reboot": gevraagd, wacht op een tweede druk
	afsluitenGevraagd time.Time
	dk                *denkStaat
	lr                *lerenStaat
	poort             *poortStaat // eerst oefenen, dan de computer
}

func nieuwModel() model {
	o, err := laadOuders()
	hadInstellingen := bestaatBestand(instellingenPad())
	m := model{inst: laadInstellingen(), ouders: o, oudersFout: err, nu: time.Now(), focus: -1, vol: -1, wifi: "…", accu: "…", ontgrendeld: laadPauze()}
	for _, w := range []struct {
		waarde string
		max    int
	}{{m.inst.Computer, 9}, {m.inst.Naam, 14}, {m.inst.Maatje, 12}} {
		ti := textinput.New()
		ti.SetValue(w.waarde)
		ti.CharLimit = w.max
		ti.Prompt = ""
		m.velden = append(m.velden, ti)
	}
	geheim := laadGeheimen()
	m.l = nieuwLuister(geheim)
	m.mj = nieuwMaatjeStaat(geheim, o)
	m.ls = &leesStaat{}
	m.od = nieuweOntdek()
	m.vd = &vandaagStaat{}
	m.sh = nieuweSchrijfhoek()
	m.oi = nieuweOuderInst()
	m.dk = nieuweDenksport()
	m.lr = nieuwLeren()
	m.poort = &poortStaat{}
	m.pin = textinput.New()
	m.pin.EchoMode = textinput.EchoPassword
	m.pin.CharLimit = 8
	m.diag = &diagStaat{}
	m.zetTaalteksten()
	m.nieuwsBijStart(hadInstellingen)
	return m
}

func (m *model) t(sleutel string, args ...any) string { return tr(m.inst.Taal, sleutel, args...) }

func (m *model) zetTaalteksten() {
	m.velden[veldComputer].Placeholder = m.t("sys.ph.computer")
	m.velden[veldNaam].Placeholder = m.t("sys.ph.name")
	m.velden[veldMaatje].Placeholder = m.t("sys.ph.buddy")
	m.pin.Prompt = m.t("sys.pin")
}

func tick() tea.Cmd {
	return tea.Tick(20*time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func leesStatus(taal string) tea.Cmd {
	return func() tea.Msg { return statusMsg{wifiStatus(taal), accu(taal), volume()} }
}

func (m model) Init() tea.Cmd { return tea.Batch(tick(), leesStatus(m.inst.Taal)) }

func (m model) dicht() bool {
	return (isDicht(m.ouders, m.nu) || isStil(m.ouders, m.nu)) && m.nu.After(m.ontgrendeld)
}

// stil: na de stiltijd is alles uit, ook lezen en luisteren.
func (m model) stil() bool { return isStil(m.ouders, m.nu) && m.nu.After(m.ontgrendeld) }

// magNu: mag dit tabblad open tijdens het avondslot (en niets meer na de stiltijd)?
func (m model) magNu(tab int) bool { return !m.stil() && magTijdensSlot(m.ouders, tab) }

func (m *model) zeg(s string) { m.melding = s; m.meldingTot = time.Now().Add(4 * time.Second) }

func (m *model) naarTab(t int) tea.Cmd {
	if t != tabStart && t != tabSysteem && m.poortDicht() {
		m.zeg(m.t("gate.first"))
		m.poort.vanTab, t = t, tabStart // na de sommen gaat het daarheen
	}
	if m.dicht() && t != tabStart && t != tabSysteem && !m.magNu(t) {
		if m.stil() {
			m.zeg(m.t("lock.sleeping"))
		} else {
			m.zeg(m.t("lock.only"))
		}
		t = tabStart
	}
	m.tab = t
	m.tabOpen(t)
	m.focusOp(-1)
	m.pinOpen = false
	if t == tabLuisteren {
		return m.luisterOpen()
	}
	if t == tabLezen {
		return m.lezenOpen()
	}
	if t == tabVandaag {
		return m.vandaagOpen()
	}
	if t == tabSchrijfhoek && !m.sh.typen {
		m.sh.taken = laadTaken()
	}
	return nil
}

func (m *model) focusOp(f int) {
	m.focus = f
	for i := range m.velden {
		if i == f {
			m.velden[i].Focus()
		} else {
			m.velden[i].Blur()
		}
	}
}

// bewaar neemt de velden over en zet de instellingen veilig op schijf.
func (m *model) bewaar() {
	m.neemVeldenOver()
	if err := m.inst.bewaar(); err != nil {
		m.bewaarFout = m.t("msg.saveerr", err.Error())
		m.zeg(m.bewaarFout)
	} else {
		m.bewaarFout = ""
	}
}

// neemVeldenOver: wat er in de velden staat, meteen gebruiken (nog zonder te bewaren).
func (m *model) neemVeldenOver() {
	m.inst.Computer = strings.TrimSpace(m.velden[veldComputer].Value())
	if m.inst.Computer == "" {
		m.inst.Computer = standaardInstellingen().Computer
	}
	m.inst.Naam = strings.TrimSpace(m.velden[veldNaam].Value())
	m.inst.Maatje = strings.TrimSpace(m.velden[veldMaatje].Value())
	if m.inst.Maatje == "" {
		m.inst.Maatje = "Bliep"
	}
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	klop()
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.breed, m.hoog = msg.Width, msg.Height
		return m, nil
	case tickMsg:
		m.nu = time.Time(msg)
		m.maatjeTik(m.nu)
		if m.ouderModus && m.nu.Sub(m.laatsteToets) > 10*time.Minute {
			m.ouderModus, m.ouderPin, m.oi.open, m.diag.open = false, "", false, false
			m.zeg(m.t("msg.parentauto"))
		}
		if m.dicht() && m.tab != tabSysteem && !m.magNu(m.tab) {
			m.tab = tabStart
		}
		if m.tab != tabSysteem && m.tab != tabStart && m.poortDicht() { // nieuwe ronde, of na de ouderstand
			m.poort.vanTab, m.tab = m.tab, tabStart // na de sommen terug naar waar het kind was
		}
		if m.nieuw = nieuweVersieKlaar(); m.nieuw != "" && m.rustigMoment() {
			return m, m.herstart()
		}
		var luister tea.Cmd
		if m.tab == tabLuisteren {
			luister = m.luisterOpen() // ook: een lijst die niet laadde, opnieuw proberen
		}
		var weer tea.Cmd
		if m.tab == tabVandaag {
			weer = m.vandaagOpen() // elk half uur vers weer zolang het scherm open is
		}
		slot := m.luisterSlot()
		return m, tea.Batch(tick(), leesStatus(m.inst.Taal), slot, luister, weer)
	case statusMsg:
		m.wifi, m.accu, m.vol = msg.wifi, msg.accu, msg.vol
		return m, nil
	case meldingMsg:
		m.zeg(string(msg))
		return m, nil
	case hedyUitMsg, hedyKlaarMsg:
		cmd := m.hedyBericht(msg)
		return m, cmd
	case issMsg:
		m.hemelBericht(msg)
		return m, nil
	case instMsg:
		cmd := m.instBericht(msg)
		return m, cmd
	case motorZetMsg:
		cmd := m.schaakBericht(msg)
		return m, cmd
	case sudokuMsg:
		m.sudokuBericht(msg)
		return m, nil
	case woordMsg:
		m.woordBericht(msg)
		return m, nil
	case diagMsg:
		m.diagnoseBericht(msg)
		return m, nil
	case weerMsg:
		m.vandaagBericht(msg)
		return m, nil
	case dierMsg:
		m.ontdekBericht(msg)
		return m, nil
	case eboekenMsg, boekMsg:
		cmd := m.lezenBericht(msg)
		return m, cmd
	case maatjeMsg:
		cmd := m.maatjeBericht(msg)
		return m, cmd
	case updateMsg:
		m.updateBericht(msg)
		return m, nil
	case afsluitMsg:
		m.afsluitBericht(msg)
		return m, nil
	case flitsMsg:
		m.flitsBericht(msg)
		return m, nil
	case lijstMsg, startMsg, spelerMsg:
		cmd := m.luisterBericht(msg)
		return m, cmd
	case tea.KeyMsg:
		return m.toets(msg)
	}
	return m, nil
}

func (m model) toets(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	k := msg.String()
	m.laatsteToets = time.Now()
	if k == "ctrl+c" || k == "ctrl+z" || k == "ctrl+\\" {
		return m, nil // in de kioskstand kun je de app niet zomaar afsluiten
	}
	if k == pauzeToets { // overal, ook bij de sommen of de pincode: even pauze
		return m, m.pauzeOveral()
	}

	// pincode voor de ouders
	if m.pinOpen {
		switch k {
		case "esc":
			m.pinOpen = false
			m.pin.Blur()
		case "enter":
			switch {
			case m.ouders.pinKlopt(m.pin.Value()):
				m.ouderModus, m.ouderPin = true, m.pin.Value()
				m.zeg(m.t("msg.parenton"))
				if m.nieuw = nieuweVersieKlaar(); m.nieuw != "" {
					m.zeg(m.t("msg.parenton") + " " + m.t("msg.updateready", m.nieuw))
				}
			case m.ouders.PinSHA256 == "":
				m.zeg(m.t("msg.nopin"))
			default:
				m.zeg(m.t("msg.badpin"))
			}
			m.pin.SetValue("")
			m.pinOpen = false
			m.pin.Blur()
		default:
			var cmd tea.Cmd
			m.pin, cmd = m.pin.Update(msg)
			return m, cmd
		}
		return m, nil
	}

	// eerst oefenen: dan gaan alle toetsen naar de sommen (behalve bij Systeem, voor de ouders)
	if m.tab != tabSysteem && m.poortDicht() {
		return m, m.toetsPoort(msg)
	}

	// typen in een tekstveld bij Systeem
	if m.tab == tabSysteem && m.focus >= 0 && m.focus < len(m.velden) {
		switch k {
		case "esc", "enter":
			m.bewaar()
			m.focusOp(-1)
			return m, nil
		case "tab", "down":
			m.bewaar()
			m.focusOp(m.focus + 1)
			return m, nil
		case "shift+tab", "up":
			m.bewaar()
			if m.focus > 0 {
				m.focusOp(m.focus - 1)
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.velden[m.focus], cmd = m.velden[m.focus].Update(msg)
		m.neemVeldenOver() // bewaard wordt bij Enter, esc of naar een ander veld gaan
		return m, cmd
	}

	if m.tab == tabSysteem && m.diag.open && m.ouderModus {
		return m, m.toetsDiagnose(k)
	}
	if m.tab == tabSysteem && m.oi.open && m.ouderModus {
		if cmd, ok := m.toetsOuderInst(msg); ok {
			return m, cmd
		}
	}
	if m.tab == tabLuisteren {
		if cmd, ok := m.toetsLuisteren(msg); ok {
			return m, cmd
		}
	}
	if m.tab == tabVandaag && k == "r" && !m.vd.laden {
		m.vd.laden = true
		return m, haalWeer(m.ouders)
	}
	if m.tab == tabLeren {
		if cmd, ok := m.toetsLeren(msg); ok {
			return m, cmd
		}
	}
	if m.tab == tabDenksport {
		if cmd, ok := m.toetsDenk(msg); ok {
			return m, cmd
		}
	}
	if m.tab == tabSchrijfhoek {
		if cmd, ok := m.toetsSchrijf(msg); ok {
			return m, cmd
		}
	}
	if m.tab == tabOntdekken {
		if cmd, ok := m.toetsOntdek(msg); ok {
			return m, cmd
		}
	}
	if m.tab == tabLezen {
		if cmd, ok := m.toetsLezen(msg); ok {
			return m, cmd
		}
	}
	if m.tab == tabMaatje {
		if cmd, ok := m.toetsMaatje(msg); ok {
			return m, cmd
		}
	}
	if len(k) == 1 && k[0] >= '0' && k[0] <= '9' {
		cmd := m.naarTab(int(k[0] - '0'))
		return m, cmd
	}
	if k == "esc" {
		m.afsluiten = ""
		cmd := m.naarTab(tabStart)
		return m, cmd
	}

	switch m.tab {
	case tabStart:
		n := len(menuSleutels) - 1
		switch k {
		case "x":
			m.nieuwsGelezen()
		case "up", "k":
			m.sel = (m.sel - 1 + n) % n
		case "down", "j":
			m.sel = (m.sel + 1) % n
		case "enter":
			cmd := m.naarTab(m.sel + 1)
			return m, cmd
		}
	case tabSysteem:
		return m.toetsSysteem(k)
	}
	return m, nil
}

func draaiKeuze(lijst []string, huidig string, d int) string {
	i := 0
	for j, n := range lijst {
		if n == huidig {
			i = j
		}
	}
	return lijst[(i+d+len(lijst))%len(lijst)]
}

func (m model) toetsSysteem(k string) (tea.Model, tea.Cmd) {
	if m.afsluiten != "" && k != "z" && k != "r" {
		m.afsluiten = "" // een andere toets: toch niet uitzetten
		m.zeg(m.t("sys.offcancel"))
		if k == "esc" {
			return m, nil
		}
	}
	switch k {
	case "z":
		return m, m.vraagAfsluiten(afsluitUit)
	case "r":
		return m, m.vraagAfsluiten(afsluitOpnieuw)
	case "tab", "down":
		m.focusOp((m.focus + 1) % aantalVelden)
	case "shift+tab", "up":
		if m.focus <= 0 {
			m.focusOp(aantalVelden - 1)
		} else {
			m.focusOp(m.focus - 1)
		}
	case "left", "right":
		d := 1
		if k == "left" {
			d = -1
		}
		switch m.focus {
		case veldGezicht:
			m.inst.Gezicht = (m.inst.Gezicht + d + len(gezichten)) % len(gezichten)
		case veldThema:
			m.inst.Thema = draaiKeuze(themaVolgorde, m.inst.Thema, d)
		case veldTaal:
			m.inst.Taal = draaiKeuze(talen, m.inst.Taal, d)
			m.zetTaalteksten()
		}
		m.bewaar()
	case "+", "=":
		m.vol = zetVolume(5, m.ouders.MaxVolume)
		if m.vol >= m.ouders.MaxVolume {
			m.zeg(m.t("msg.maxvol", m.ouders.MaxVolume))
		}
	case "-":
		m.vol = zetVolume(-5, m.ouders.MaxVolume)
	case "h":
		m.zeg(m.t("msg.sending"))
		return m, hulpVragen(m.ouders, m.inst.Naam, m.inst.Taal)
	case "o":
		if m.ouderModus {
			m.ouderModus, m.ouderPin, m.oi.open, m.diag.open = false, "", false, false
			m.zeg(m.t("msg.parentoff"))
		} else {
			m.pinOpen = true
			m.pin.Focus()
		}
	case "t", "u", "m", "x", "a":
		if !m.ouderModus {
			break
		}
		nu := time.Now()
		switch k {
		case "t":
			m.ontgrendeld = nu.Add(30 * time.Minute)
		case "u":
			m.ontgrendeld = nu.Add(2 * time.Hour)
		case "m":
			m.ontgrendeld = volgendeOpening(m.ouders, nu)
		case "x":
			m.ontgrendeld = pauzeUit
		case "a":
			m.ontgrendeld = time.Time{}
		}
		bewaarPauze(m.ontgrendeld)
		m.nu = nu
		m.zeg(m.pauzeTekst())
	case "i":
		if m.ouderModus {
			m.oi.open, m.oi.melding = true, ""
		}
	case "d":
		if m.ouderModus {
			m.diag.open, m.diag.verslag, m.diag.scroll = true, false, 0
			return m, m.diagnoseStart()
		}
	case "Q":
		if m.ouderModus {
			return m, tea.Sequence(m.stopHuidig(true), tea.Quit)
		}
	case "U":
		if m.ouderModus {
			return m, m.nuBijwerken()
		}
	case "R":
		if m.ouderModus {
			if m.nieuw = nieuweVersieKlaar(); m.nieuw != "" {
				return m, m.herstart()
			}
			m.zeg(m.t("msg.noupdate", versie))
		}
	}
	return m, nil
}

/* ---------------- weergave ---------------- */

func (m model) View() string {
	if m.breed == 0 {
		return ""
	}
	p := themas[m.inst.Thema]
	zetTerminalKleuren(p)

	var inhoud string
	switch {
	case m.tab != tabSysteem && m.poortDicht():
		inhoud = m.viewPoort(p)
	case m.dicht() && m.tab == tabStart:
		inhoud = m.viewSlot(p)
	case m.tab == tabStart:
		inhoud = m.viewStart(p)
	case m.tab == tabSysteem && m.diag.open && m.ouderModus:
		inhoud = m.viewDiagnose(p)
	case m.tab == tabSysteem && m.oi.open && m.ouderModus:
		inhoud = m.viewOuderInst(p)
	case m.tab == tabSysteem:
		inhoud = m.viewSysteem(p)
	case m.tab == tabLuisteren:
		inhoud = m.viewLuisteren(p)
	case m.tab == tabMaatje:
		inhoud = m.viewMaatje(p)
	case m.tab == tabLezen:
		inhoud = m.viewLezen(p)
	case m.tab == tabOntdekken:
		inhoud = m.viewOntdek(p)
	case m.tab == tabVandaag:
		inhoud = m.viewVandaag(p)
	case m.tab == tabSchrijfhoek:
		inhoud = m.viewSchrijf(p)
	case m.tab == tabLeren:
		inhoud = m.viewLeren(p)
	case m.tab == tabDenksport:
		inhoud = m.viewDenk(p)
	default:
		inhoud = m.viewStraks(p)
	}
	h := m.hoog - 1
	boven := 1
	if m.volScherm() {
		boven = 0 // het schaakbord gebruikt elke regel
	}
	body := lipgloss.NewStyle().Padding(boven, 2).Width(m.breed).Height(h).MaxHeight(h).Render(inhoud)
	return body + "\n" + m.viewStatus(p)
}

var vorigeKleur string

// zetTerminalKleuren past de achter- en voorgrondkleur van de terminal aan (OSC 10/11).
func zetTerminalKleuren(p palet) {
	sleutel := string(p.bg) + string(p.fg)
	if sleutel == vorigeKleur {
		return
	}
	vorigeKleur = sleutel
	fmt.Fprintf(os.Stdout, "\x1b]11;%s\x07\x1b]10;%s\x07", p.bg, p.fg)
}

func paneel(p palet, titel, inhoud string, breed int, actief bool) string {
	rand := p.lijn
	if actief {
		rand = p.acc
	}
	kop := lipgloss.NewStyle().Foreground(p.acc).Bold(true).Render(titel)
	return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(rand).Padding(0, 1).Width(breed).Render(kop + "\n" + inhoud)
}

func (m model) groet() string {
	u := m.nu.Hour()
	g := m.t("greet.evening")
	switch {
	case u < 6:
		g = m.t("greet.night")
	case u < 12:
		g = m.t("greet.morning")
	case u < 18:
		g = m.t("greet.afternoon")
	}
	if m.inst.Naam != "" {
		g += ", " + m.inst.Naam
	}
	return g + "!"
}

func (m model) menuNaam(tab int) string {
	if tab == tabMaatje {
		return m.t(menuSleutels[tab], m.inst.Maatje)
	}
	return m.t(menuSleutels[tab])
}

func (m model) viewStart(p palet) string {
	dim := lipgloss.NewStyle().Foreground(p.dim)
	links := []string{
		lipgloss.NewStyle().Foreground(p.acc).Bold(true).Render(blokletters(m.inst.Computer)),
		"",
		dim.Render(m.t("start.subtitle", versie)),
		lipgloss.NewStyle().Foreground(p.groen).Render(m.groet() + " " + m.t("start.hint")),
		"",
	}
	rbreed := 38
	if m.breed < 110 {
		rbreed = 30
	}
	// de uitleg achter een menu-item inkorten in plaats van over twee regels laten lopen
	infoRuimte := max(m.breed-rbreed-10-24, 8)
	for tab := 1; tab < len(menuSleutels); tab++ {
		naam, info := m.menuNaam(tab), m.t(menuSleutels[tab]+".d")
		if r := []rune(info); len(r) > infoRuimte {
			info = strings.TrimRight(string(r[:infoRuimte-1]), " ,") + "…"
		}
		if tab-1 == m.sel {
			links = append(links, lipgloss.NewStyle().Background(p.sel).Foreground(p.acc).Bold(true).Render(fmt.Sprintf(" %d  %-16s ", tab, naam))+lipgloss.NewStyle().Background(p.sel).Foreground(p.dim).Render(info+" "))
		} else {
			links = append(links, fmt.Sprintf(" %d  %-16s %s ", tab, naam, dim.Render(info)))
		}
	}
	slot := m.t("start.lock", bedtijd(m.ouders, m.nu), m.ouders.Avondslot.Open)
	if m.oudersFout != nil {
		slot += "\n" + lipgloss.NewStyle().Foreground(p.geel).Width(rbreed-4).Render(m.t("start.noparent"))
		if !os.IsNotExist(m.oudersFout) {
			slot += "\n" + lipgloss.NewStyle().Foreground(p.rood).Width(rbreed-4).Render(m.oudersFout.Error())
		}
	}
	rechts := lipgloss.JoinVertical(lipgloss.Left,
		paneel(p, m.t("start.today"), slot, rbreed, false),
		paneel(p, m.t("start.now"), dim.Render(m.nuKort()), rbreed, false),
		paneel(p, m.t("start.buddy"), lipgloss.NewStyle().Foreground(p.acc).Render(gezichten[m.inst.Gezicht])+"  "+m.inst.Maatje, rbreed, false),
		paneel(p, m.t("start.todo"), lipgloss.NewStyle().Width(rbreed-4).Render(m.takenKort(3)), rbreed, false),
	)
	if len(m.nieuws) > 0 {
		// het nieuws bovenaan; het maatje-paneel maakt zolang plaats
		rechts = lipgloss.JoinVertical(lipgloss.Left,
			m.nieuwsPaneel(p, rbreed),
			paneel(p, m.t("start.today"), slot, rbreed, false),
			paneel(p, m.t("start.todo"), lipgloss.NewStyle().Width(rbreed-4).Render(m.takenKort(3)), rbreed, false),
		)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(m.breed-rbreed-10).Render(strings.Join(links, "\n")), rechts)
}

func (m model) viewSlot(p palet) string {
	dim := lipgloss.NewStyle().Foreground(p.dim)
	regels := []string{
		lipgloss.NewStyle().Foreground(p.acc).Bold(true).Render(gezichten[m.inst.Gezicht]),
		"",
		lipgloss.NewStyle().Bold(true).Render(m.t("lock.title", bedtijd(m.ouders, m.nu))),
		dim.Render(m.t("lock.sub", m.ouders.Avondslot.Open)),
		"",
	}
	switch {
	case m.stil():
		regels[2] = lipgloss.NewStyle().Bold(true).Render(m.t("lock.sleeptitle", stilTijd(m.ouders, m.nu)))
		regels[3] = dim.Render(m.t("lock.sleepsub", m.ouders.Avondslot.Open))
	default:
		if m.ouders.Avondslot.LezenMag {
			regels = append(regels, m.t("lock.read"))
		}
		if m.ouders.Avondslot.LuisterboekMag {
			regels = append(regels, m.t("lock.listen"))
		}
		if _, ok := totStil(m.ouders, m.nu); ok {
			regels = append(regels, "", dim.Render(m.t("lock.silentat", stilTijd(m.ouders, m.nu))))
		}
	}
	regels = append(regels, dim.Render(m.t("lock.help")), "", dim.Render(m.t("lock.night")))
	if m.melding != "" && time.Now().Before(m.meldingTot) {
		regels = append(regels, "", lipgloss.NewStyle().Foreground(p.geel).Render(m.melding))
	}
	return lipgloss.Place(m.breed-4, m.hoog-3, lipgloss.Center, lipgloss.Center, lipgloss.JoinVertical(lipgloss.Center, regels...))
}

func (m model) viewStraks(p palet) string {
	regels := strings.Split(m.t(straksSleutels[m.tab]), "\n")
	var b strings.Builder
	for _, r := range regels[1:] {
		b.WriteString("• " + r + "\n")
	}
	kop := lipgloss.NewStyle().Bold(true).Render(m.menuNaam(m.tab))
	return kop + "\n\n" + paneel(p, m.t("soon.in", regels[0]), strings.TrimRight(b.String(), "\n"), min(m.breed-8, 90), true) +
		"\n\n" + lipgloss.NewStyle().Foreground(p.dim).Render(m.t("soon.building"))
}

func (m model) viewSysteem(p palet) string {
	dim := lipgloss.NewStyle().Foreground(p.dim)
	keuze := func(actief bool, s string) string {
		if actief {
			return lipgloss.NewStyle().Background(p.acc).Foreground(p.bg).Bold(true).Render(" " + s + " ")
		}
		return dim.Render(" " + s + " ")
	}
	label := func(i int, s string) string {
		st := lipgloss.NewStyle().Width(16)
		if m.focus == i {
			st = st.Foreground(p.acc).Bold(true)
			s = "▸ " + s
		} else {
			s = "  " + s
		}
		return st.Render(s)
	}
	var gz, th, tl []string
	for i, g := range gezichten {
		gz = append(gz, keuze(i == m.inst.Gezicht, g))
	}
	for _, n := range themaVolgorde {
		th = append(th, keuze(n == m.inst.Thema, m.t("theme."+n)))
	}
	for _, c := range talen {
		tl = append(tl, keuze(c == m.inst.Taal, taalNamen[c]))
	}
	eigen := strings.Join([]string{
		label(veldComputer, m.t("sys.computer")) + m.velden[veldComputer].View(),
		label(veldNaam, m.t("sys.name")) + m.velden[veldNaam].View(),
		label(veldMaatje, m.t("sys.buddy")) + m.velden[veldMaatje].View(),
		label(veldGezicht, m.t("sys.face")) + strings.Join(gz, ""),
		label(veldThema, m.t("sys.colors")) + strings.Join(th, ""),
		label(veldTaal, m.t("sys.lang")) + strings.Join(tl, ""),
		"",
		dim.Render(m.t("sys.keys")),
		dim.Render(m.t("sys.saved")),
	}, "\n")
	if m.bewaarFout != "" {
		eigen += "\n\n" + lipgloss.NewStyle().Foreground(p.rood).Width((m.breed-10)/2).Render(m.bewaarFout+" "+m.t("msg.saveask"))
	}

	vol := m.t("sys.unknown")
	if m.vol >= 0 {
		balk := m.vol / 5
		vol = lipgloss.NewStyle().Foreground(p.acc).Render(strings.Repeat("█", balk)) + dim.Render(strings.Repeat("░", 20-balk)) + fmt.Sprintf(" %d%%", m.vol) + m.t("sys.maxvol", m.ouders.MaxVolume)
	}
	kol := func(s string) string { return lipgloss.NewStyle().Width(9).Render(s) }
	apparaat := strings.Join([]string{
		kol(m.t("sys.wifi")) + m.wifi,
		kol(m.t("sys.battery")) + m.accu,
		kol(m.t("sys.volume")) + vol,
		kol(m.t("sys.version")) + versie + m.versieExtra(dim),
		"",
		m.t("sys.actions"),
		m.t("sys.power"),
		m.t("sys.parent"),
	}, "\n")
	if m.pinOpen {
		apparaat += "\n\n" + m.pin.View()
	}
	if m.ouderModus {
		a := m.ouders.Avondslot
		jn := func(b bool) string {
			if b {
				return m.t("yes")
			}
			return m.t("no")
		}
		apparaat += "\n\n" + lipgloss.NewStyle().Foreground(p.geel).Bold(true).Render(m.t("sys.parentmode")) + "\n" +
			m.t("sys.p.lock", a.Schooldagen, a.Weekend, a.Open) + "\n" +
			m.t("sys.p.after", jn(a.LezenMag), jn(a.LuisterboekMag)) + "\n" +
			lipgloss.NewStyle().Foreground(p.acc).Render(m.pauzeTekst()) + "\n" +
			dim.Render(m.t("sys.p.edit")) + "\n" + m.t("sys.p.keys")
		switch {
		case m.bijwerken:
			apparaat += "\n" + lipgloss.NewStyle().Foreground(p.acc).Render(m.t("sys.p.updating"))
		case m.nieuw != "":
			apparaat += "\n" + lipgloss.NewStyle().Foreground(p.acc).Render(m.t("sys.p.restart", m.nieuw))
		}
	}
	breed := (m.breed - 10) / 2
	return lipgloss.JoinHorizontal(lipgloss.Top,
		paneel(p, m.t("sys.own"), eigen, breed+6, true),
		" ",
		paneel(p, m.t("sys.device"), apparaat, breed-6, false),
	)
}

func (m model) viewStatus(p palet) string {
	sessie := strings.ToLower(strings.TrimSpace(m.inst.Computer))
	if sessie == "" {
		sessie = "unscroll"
	}
	// links: de tabbladen. Op een smal scherm eerst korter, dan alleen nummers (het open tabblad
	// houdt zijn naam), zodat de balk altijd op één regel past en de klok nooit wegvalt.
	links := func(stand int) string {
		var delen []string
		if stand < 3 {
			delen = append(delen, lipgloss.NewStyle().Background(p.groen).Foreground(p.bg).Bold(true).Render(" "+sessie+" "))
		}
		for i, s := range tabSleutels {
			n := strings.ToLower(m.inst.Maatje)
			if s != "" {
				n = m.t(s)
			}
			lengte := []int{8, 4, 0, 0}[stand]
			if i == m.tab {
				lengte = 8
			}
			if len([]rune(n)) > lengte {
				n = string([]rune(n)[:lengte])
			}
			t := fmt.Sprintf(" %d:%s ", i, n)
			if n == "" {
				t = fmt.Sprintf(" %d ", i)
				if stand == 3 {
					t = fmt.Sprintf("%d ", i)
				}
			}
			if i == m.tab {
				delen = append(delen, lipgloss.NewStyle().Background(p.acc).Foreground(p.bg).Bold(true).Render(t))
			} else {
				delen = append(delen, lipgloss.NewStyle().Foreground(p.dim).Render(t))
			}
		}
		return strings.Join(delen, "")
	}
	klok := m.nu.Format("15:04")
	if m.dicht() {
		klok = lipgloss.NewStyle().Foreground(p.geel).Render(m.t("lock.status")) + " · " + klok
	}
	melding := ""
	if m.melding != "" && time.Now().Before(m.meldingTot) {
		melding = m.melding
	}
	past := func(l string, melding string) bool {
		w := lipgloss.Width(l) + lipgloss.Width(klok) + 2
		if melding != "" {
			w += lipgloss.Width(melding) + 2
		}
		return w <= m.breed
	}
	stand := 0
	for stand < 3 && !past(links(stand), melding) {
		stand++
	}
	l := links(stand)
	if melding != "" && !past(l, melding) {
		// nog steeds te lang: de melding inkorten
		ruimte := m.breed - lipgloss.Width(l) - lipgloss.Width(klok) - 5
		r := []rune(melding)
		if ruimte < 6 {
			melding = ""
		} else if len(r) > ruimte {
			melding = string(r[:ruimte]) + "…"
		}
	}
	rechts := klok
	if melding != "" {
		rechts = lipgloss.NewStyle().Foreground(p.geel).Render(melding) + "  " + klok
	}
	ruimte := max(m.breed-lipgloss.Width(l)-lipgloss.Width(rechts)-1, 1)
	return lipgloss.NewStyle().Background(p.bg2).Width(m.breed).MaxWidth(m.breed).Render(l + strings.Repeat(" ", ruimte) + rechts)
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v":
			fmt.Println(versie)
			return
		case "--spotify-login":
			if len(os.Args) < 3 {
				fmt.Fprintln(os.Stderr, "usage: unscroll --spotify-login CLIENT_ID")
				os.Exit(2)
			}
			if err := spotifyInloggen(os.Args[2], os.Stdin, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "Spotify login failed:", err)
				os.Exit(1)
			}
			return
		case "--ouder-update":
			// als root, via sudo: na controle van de pincode nu bijwerken (zie bijwerken.go)
			if err := ouderUpdate(os.Stdin, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "unscroll:", err)
				os.Exit(1)
			}
			return
		case "--ouder-zet":
			// als root, via sudo: wijzigt ouders.yaml na controle van de pincode (zie ouderinstellingen.go)
			if err := ouderZet(os.Stdin); err != nil {
				fmt.Fprintln(os.Stderr, "unscroll:", err)
				os.Exit(1)
			}
			return
		case "--pin-hash":
			if len(os.Args) < 3 {
				fmt.Fprintln(os.Stderr, "usage: unscroll --pin-hash 1234")
				os.Exit(2)
			}
			fmt.Println(pinHash(os.Args[2]))
			return
		}
	}
	// niet de terminal naar de achtergrondkleur vragen: niet elke console antwoordt
	lipgloss.SetHasDarkBackground(true)
	if home, err := os.UserHomeDir(); err == nil {
		// Shift+Enter als pauzetoets, ook op oudere installaties. foot leest zijn instellingen alleen
		// bij het starten: net aangevuld, dan meteen stoppen, zodat de kiosk foot opnieuw start
		// (een tel zwart scherm, één keer).
		if zorgVoorFootToetsen(home) && os.Getenv("TERM") == "foot" {
			return
		}
	}
	begin := nieuwModel()
	p := tea.NewProgram(begin, tea.WithAltScreen())
	startWaakhond(func() {
		// eerst netjes proberen; lukt dat niet binnen 5 seconden, dan hard stoppen
		go p.Kill()
		time.Sleep(5 * time.Second)
		klaar := make(chan struct{})
		go func() { wachtOpSchijf(); close(klaar) }()
		select {
		case <-klaar:
		case <-time.After(3 * time.Second):
		}
		begin.l.sp.Afsluiten()
		begin.l.lspot.Stop()
		os.Exit(3)
	})
	_, err := p.Run()
	wachtOpSchijf()                                   // alles wat bewaard is staat nu echt op de schijf
	begin.l.sp.Afsluiten()                            // mpv stoppen
	begin.l.lspot.Stop()                              // librespot stoppen
	fmt.Fprint(os.Stdout, "\x1b]110\x07\x1b]111\x07") // terminalkleuren terug
	if err != nil {
		fmt.Fprintln(os.Stderr, "unscroll:", err)
		os.Exit(1)
	}
}

// pauzeTekst beschrijft de huidige stand van het avondslot.
func (m model) pauzeTekst() string {
	nu := time.Now()
	switch {
	case !m.ontgrendeld.Before(pauzeUit):
		return m.t("sys.p.state.off")
	case m.ontgrendeld.After(nu):
		klok := m.ontgrendeld.Format("15:04")
		if m.ontgrendeld.YearDay() != nu.YearDay() || m.ontgrendeld.Year() != nu.Year() {
			klok = m.t("time.tomorrow", klok)
		}
		return m.t("sys.p.state.paused", klok)
	}
	return m.t("sys.p.state.on", bedtijd(m.ouders, nu))
}
