package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// klokMinuten zet "20:30" om naar minuten na middernacht.
func klokMinuten(s string, standaard int) int {
	var u, m int
	if _, err := fmt.Sscanf(s, "%d:%d", &u, &m); err != nil || u < 0 || u > 23 || m < 0 || m > 59 {
		return standaard
	}
	return u*60 + m
}

// bedtijd geeft de sluittijd voor de avond van t.
// Vrijdag- en zaterdagavond zijn weekendavonden: de dag erna is er geen school.
func bedtijd(o Ouders, t time.Time) string {
	switch t.Weekday() {
	case time.Friday, time.Saturday:
		return o.Avondslot.Weekend
	}
	return o.Avondslot.Schooldagen
}

// isDicht zegt of het avondslot op tijdstip t actief is.
func isDicht(o Ouders, t time.Time) bool {
	nu := t.Hour()*60 + t.Minute()
	open := klokMinuten(o.Avondslot.Open, 7*60)
	dicht := klokMinuten(bedtijd(o, t), 20*60)
	return nu < open || nu >= dicht
}

// magTijdensSlot zegt welke tabbladen tijdens het avondslot open blijven.
func magTijdensSlot(o Ouders, tab int) bool {
	switch tab {
	case tabLezen:
		return o.Avondslot.LezenMag
	case tabLuisteren:
		return o.Avondslot.LuisterboekMag
	}
	return false
}

// volgendeOpening geeft het eerstvolgende moment (vanaf t) waarop alles weer open gaat.
func volgendeOpening(o Ouders, t time.Time) time.Time {
	open := klokMinuten(o.Avondslot.Open, 7*60)
	d := time.Date(t.Year(), t.Month(), t.Day(), open/60, open%60, 0, 0, t.Location())
	if !d.After(t) {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// pauzeUit betekent: avondslot uit tot een ouder hem weer aanzet.
var pauzeUit = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

// De pauze wordt bewaard, zodat hij een herstart van de app overleeft.
func pauzePad() string { return filepath.Join(filepath.Dir(instellingenPad()), "pauze.json") }

func laadPauze() time.Time {
	var p struct {
		Tot time.Time `json:"tot"`
	}
	if data, err := os.ReadFile(pauzePad()); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	return p.Tot
}

func bewaarPauze(tot time.Time) {
	_ = os.MkdirAll(filepath.Dir(pauzePad()), 0o755)
	data, _ := json.Marshal(struct {
		Tot time.Time `json:"tot"`
	}{tot})
	_ = veiligSchrijven(pauzePad(), data, 0o644)
}

// De stiltijd (avondslot.stil): vanaf dan is alles uit tot de opening, ook lezen en luisteren:
// het is echt tijd om te slapen. Leeg: geen stiltijd. Vrijdag- en zaterdagavond kan een eigen
// tijd hebben (stil_weekend); leeg betekent: net als doordeweeks.

// avondVan: bij welke avond hoort tijdstip t? Na middernacht, voor de opening, nog bij gisteravond.
func avondVan(o Ouders, t time.Time) time.Time {
	if t.Hour()*60+t.Minute() < klokMinuten(o.Avondslot.Open, 7*60) {
		return t.AddDate(0, 0, -1)
	}
	return t
}

// stilTijd: de stiltijd van de avond van t, als tekst ("" = geen).
func stilTijd(o Ouders, t time.Time) string {
	switch avondVan(o, t).Weekday() {
	case time.Friday, time.Saturday:
		if o.Avondslot.StilWeekend != "" {
			return o.Avondslot.StilWeekend
		}
	}
	return o.Avondslot.Stil
}

func isStil(o Ouders, t time.Time) bool {
	s := klokMinuten(stilTijd(o, t), -1)
	if s < 0 {
		return false
	}
	nu := t.Hour()*60 + t.Minute()
	open := klokMinuten(o.Avondslot.Open, 7*60)
	if nu < open { // na middernacht: stil sinds gisteravond, of sinds een tijd na middernacht
		return s >= open || nu >= s
	}
	return s >= open && nu >= s
}

// totStil: hoe lang het nog duurt tot de stiltijd van deze avond (false als er geen is of als
// het al stil is).
func totStil(o Ouders, t time.Time) (time.Duration, bool) {
	s := klokMinuten(stilTijd(o, t), -1)
	if s < 0 || isStil(o, t) {
		return 0, false
	}
	d := time.Date(t.Year(), t.Month(), t.Day(), s/60, s%60, 0, 0, t.Location())
	if s < klokMinuten(o.Avondslot.Open, 7*60) && !d.After(t) {
		d = d.AddDate(0, 0, 1) // na middernacht
	}
	return d.Sub(t), true
}
