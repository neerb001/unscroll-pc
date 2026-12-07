package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStiltijd(t *testing.T) {
	o := standaardOuders() // open 07:00
	ams := time.FixedZone("CET", 3600)
	op := func(u, mi int) time.Time { return time.Date(2026, 11, 9, u, mi, 0, 0, ams) }
	if isStil(o, op(23, 0)) {
		t.Error("zonder stiltijd is het nooit stil")
	}
	o.Avondslot.Stil = "21:00"
	for _, g := range []struct {
		u, mi int
		stil  bool
	}{{20, 59, false}, {21, 0, true}, {23, 30, true}, {3, 0, true}, {6, 59, true}, {7, 0, false}, {12, 0, false}} {
		if got := isStil(o, op(g.u, g.mi)); got != g.stil {
			t.Errorf("%02d:%02d: stil=%v, wil %v", g.u, g.mi, got, g.stil)
		}
	}
	if d, ok := totStil(o, op(20, 50)); !ok || d != 10*time.Minute {
		t.Errorf("totStil om 20:50 = %v %v", d, ok)
	}
	if _, ok := totStil(o, op(22, 0)); ok {
		t.Error("na de stiltijd is er geen 'nog even'")
	}
	// vrijdag en zaterdag later; de nacht erna hoort nog bij die avond
	o.Avondslot.StilWeekend = "22:00"
	vr := func(dag, u, mi int) time.Time { return time.Date(2026, 11, dag, u, mi, 0, 0, ams) } // 13 = vrijdag
	for _, g := range []struct {
		dag, u, mi int
		stil       bool
	}{{13, 21, 30, false}, {13, 22, 0, true}, {14, 2, 0, true}, {14, 21, 30, false}, {14, 22, 0, true},
		{15, 21, 0, true}, {15, 20, 59, false}, {12, 21, 0, true}, {16, 6, 0, true}} {
		if got := isStil(o, vr(g.dag, g.u, g.mi)); got != g.stil {
			t.Errorf("%s: stil=%v, wil %v", vr(g.dag, g.u, g.mi).Format("Mon 15:04"), got, g.stil)
		}
	}
	if d, ok := totStil(o, vr(13, 21, 0)); !ok || d != time.Hour || stilTijd(o, vr(14, 1, 0)) != "22:00" {
		t.Errorf("vrijdag 21:00: nog %v %v", d, ok)
	}
	o.Avondslot.StilWeekend = ""
	if !isStil(o, vr(13, 21, 0)) {
		t.Error("zonder weekendtijd geldt de gewone stiltijd")
	}
	o.Avondslot.Stil = "00:30" // na middernacht
	if isStil(o, op(23, 0)) || !isStil(o, op(1, 0)) {
		t.Error("stiltijd na middernacht klopt niet")
	}

	// de instelling: een tijd of uit
	i, _ := zoekInstelling("avondslot.stil")
	if w, _, err := i.controleer("uit"); err != nil || w != "" {
		t.Errorf("uit: %q %v", w, err)
	}
	if _, _, err := i.controleer("bla"); err == nil {
		t.Error("bla hoort geen tijd te zijn")
	}
	j, _ := zoekInstelling("avondslot.schooldagen")
	if _, _, err := j.controleer("uit"); err == nil {
		t.Error("het avondslot zelf kan niet uit")
	}
}

func TestStiltijdInDeApp(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m, _ := testModel(t, Geheimen{})
	m.inst.Taal = "nl"
	m.breed, m.hoog = 112, 30
	m.ontgrendeld = time.Time{}
	m.ouders.Avondslot.Stil = "21:00"
	m.nu = time.Date(2026, 11, 9, 20, 55, 0, 0, time.Local) // avondslot, nog geen stiltijd

	// een luisterboek speelt: tien minuten van tevoren een seintje, de slaaptimer niet langer dan 21:00
	m.l.nu = &afspelen{soort: soortBoek}
	m.l.slaapTot = m.nu.Add(30 * time.Minute)
	m.luisterSlot()
	if !strings.Contains(m.melding, "21:00") || !m.l.slaapTot.Equal(m.nu.Add(5*time.Minute)) {
		t.Errorf("voor de stiltijd: %q, slaap tot %v", m.melding, m.l.slaapTot)
	}
	if m.naarTab(tabLezen); m.tab != tabLezen {
		t.Error("voor de stiltijd mag lezen nog")
	}

	// 21:00: het geluid stopt, alles dicht behalve het slaapscherm
	m.nu = time.Date(2026, 11, 9, 21, 0, 0, 0, time.Local)
	m.luisterSlot()
	if m.l.nu != nil {
		t.Error("na de stiltijd hoort het geluid uit te zijn")
	}
	m.naarTab(tabLuisteren)
	if m.tab != tabStart {
		t.Error("na de stiltijd gaat luisteren niet meer open")
	}
	if v := m.View(); !strings.Contains(v, "Bedtijd") || strings.Contains(v, "luisterboek met slaaptimer") {
		t.Errorf("slaapscherm:\n%s", v)
	}

	// een ouder kan het slot pauzeren: dan ook geen stiltijd
	m.ontgrendeld = m.nu.Add(time.Hour)
	if m.stil() {
		t.Error("met de pauze van de ouders is het niet stil")
	}
}

func TestPauzeOveral(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	m, _ := testModel(t, Geheimen{})
	m.inst.Taal = "nl"
	m.ouders.EerstOefenen.Sommen = 5 // er staan sommen op het scherm
	m.nu = time.Date(2026, 11, 9, 15, 0, 0, 0, time.Local)
	m.tab = tabStart

	m = toets(m, pauzeToets)
	if m.melding != m.t("pause.nothing") {
		t.Errorf("niets aan het spelen: %q", m.melding)
	}
	m.l.nu = &afspelen{soort: soortBoek}
	m = toets(m, pauzeToets)
	if !m.l.nu.stand.Pauze || m.melding != m.t("pause.on") || m.poort.antwoord != "" {
		t.Errorf("pauze bij de sommen: %v %q", m.l.nu.stand.Pauze, m.melding)
	}
	m = toets(m, pauzeToets)
	if m.l.nu.stand.Pauze {
		t.Error("nog een keer: verder")
	}
}

func TestFootToetsen(t *testing.T) {
	home := t.TempDir()
	if zorgVoorFootToetsen(home) {
		t.Error("zonder foot.ini niets doen")
	}
	pad := filepath.Join(home, ".config", "foot", "foot.ini")
	_ = os.MkdirAll(filepath.Dir(pad), 0o755)
	_ = os.WriteFile(pad, []byte("font=x\n"), 0o644)
	if !zorgVoorFootToetsen(home) || zorgVoorFootToetsen(home) {
		t.Error("één keer aanvullen, daarna niet meer")
	}
	data, _ := os.ReadFile(pad)
	if !strings.HasPrefix(string(data), "font=x\n") || strings.Count(string(data), "Shift+Return") != 1 {
		t.Errorf("foot.ini:\n%s", data)
	}
	// het meegeleverde foot.ini heeft de toets al
	if eigen, err := os.ReadFile("../config/foot.ini"); err != nil || !strings.Contains(string(eigen), `\x1b[24~ = Shift+Return`) {
		t.Error("config/foot.ini mist de pauzetoets")
	}
}
