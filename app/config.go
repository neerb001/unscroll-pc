package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// Instellingen kan het kind zelf aanpassen in het tabblad Systeem.
// Ze staan in ~/.config/unscroll/instellingen.json.
type Instellingen struct {
	Computer string `json:"computer"`
	Naam     string `json:"naam"`
	Maatje   string `json:"maatje"`
	Gezicht  int    `json:"gezicht"`
	Thema    string `json:"thema"`
	Taal     string `json:"taal"`
	// NieuwsGezien: tot en met welke versie het kind het "wat is er nieuw"-kaartje heeft gezien.
	NieuwsGezien string `json:"nieuws_gezien,omitempty"`
}

func standaardInstellingen() Instellingen {
	naam := "UNSCROLL"
	if h, err := os.Hostname(); err == nil && h != "" && h != "localhost" {
		naam = strings.ToUpper(h)
		if len(naam) > 9 {
			naam = naam[:9]
		}
	}
	return Instellingen{Computer: naam, Maatje: "Bliep", Thema: "nacht", Taal: standaardTaal()}
}

func instellingenPad() string {
	if p := os.Getenv("UNSCROLL_INSTELLINGEN"); p != "" {
		return p
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "unscroll", "instellingen.json")
}

func laadInstellingen() Instellingen {
	i := standaardInstellingen()
	data, err := os.ReadFile(instellingenPad())
	if err == nil {
		_ = json.Unmarshal(data, &i)
	}
	if strings.TrimSpace(i.Maatje) == "" {
		i.Maatje = "Bliep"
	}
	if _, ok := themas[i.Thema]; !ok {
		i.Thema = "nacht"
	}
	if _, ok := teksten[i.Taal]; !ok {
		i.Taal = standaardTaal()
	}
	if i.Gezicht < 0 || i.Gezicht >= len(gezichten) {
		i.Gezicht = 0
	}
	return i
}

func (i Instellingen) bewaar() error {
	pad := instellingenPad()
	if err := os.MkdirAll(filepath.Dir(pad), 0o755); err != nil {
		return err
	}
	data, _ := json.MarshalIndent(i, "", "  ")
	return veiligSchrijven(pad, data, 0o644)
}

// Ouders bevat de instellingen van de ouders. Dit bestand is van root,
// het kind kan het lezen maar niet wijzigen: /etc/unscroll/ouders.yaml.
type Ouders struct {
	Avondslot struct {
		Schooldagen    string `yaml:"schooldagen"`
		Weekend        string `yaml:"weekend"`
		Open           string `yaml:"open"`
		LezenMag       bool   `yaml:"lezen_mag"`
		LuisterboekMag bool   `yaml:"luisterboek_mag"`
		Stil           string `yaml:"stil"`         // vanaf deze tijd is alles uit, ook het geluid ("" = niet)
		StilWeekend    string `yaml:"stil_weekend"` // idem op vrijdag- en zaterdagavond ("" = als stil)
	} `yaml:"avondslot"`
	PinSHA256 string `yaml:"pin_sha256"`
	MaxVolume int    `yaml:"max_volume"`
	Ntfy      struct {
		URL   string `yaml:"url"`
		Topic string `yaml:"topic"`
	} `yaml:"ntfy"`
	Maatje MaatjeGrenzen `yaml:"maatje"`

	// EerstOefenen: elke dag eerst een aantal sommen goed, dan gaat de rest van de computer open.
	EerstOefenen eerstOefenen `yaml:"eerst_oefenen"`
	Radio        []Zender     `yaml:"radio"`

	// Vandaag: de plek voor het weer (sudo unscroll-ouder zoekt de coördinaten op bij een plaatsnaam)
	Vandaag struct {
		Plaats       string  `yaml:"plaats"`
		Breedtegraad float64 `yaml:"breedtegraad"`
		Lengtegraad  float64 `yaml:"lengtegraad"`
	} `yaml:"vandaag"`

	// Spotify: alleen deze albums en playlists (links uit de Spotify-app), zonder expliciete nummers.
	Spotify struct {
		Goedgekeurd  []string `yaml:"goedgekeurd"`
		ExplicietMag bool     `yaml:"expliciet_mag"`
		Zoeken       bool     `yaml:"zoeken"`      // zelf artiesten en albums zoeken en favorieten bewaren
		Geblokkeerd  []string `yaml:"geblokkeerd"` // links of namen van artiesten en albums die er nooit in komen
	} `yaml:"spotify"`
}

// MaatjeGrenzen zijn de grenzen van het AI-maatje. De standaardwaarden zitten in de app
// en worden met updates bijgesteld; wat in ouders.yaml staat, gaat altijd voor.
type MaatjeGrenzen struct {
	Aan                   bool `yaml:"aan"`
	HuiswerkSessiesPerDag int  `yaml:"huiswerk_sessies_per_dag"`
	BeurtenPerHuiswerk    int  `yaml:"beurten_per_huiswerksessie"`
	VerhaalSessiesPerDag  int  `yaml:"verhaal_sessies_per_dag"`
	BeurtenPerVerhaal     int  `yaml:"beurten_per_verhaalsessie"`
	VrijeVragenPerDag     int  `yaml:"vrije_vragen_per_dag"`
	MaxMinutenPerDag      int  `yaml:"max_minuten_per_dag"`
	PauzeNaMinuten        int  `yaml:"pauze_na_minuten"`

	Leeftijd      int    `yaml:"leeftijd"`       // zodat het maatje op het goede niveau praat
	Model         string `yaml:"model"`          // het model dat antwoordt
	ControleModel string `yaml:"controle_model"` // het snelle model dat vragen en antwoorden controleert
}

func standaardMaatje() MaatjeGrenzen {
	return MaatjeGrenzen{Aan: true, HuiswerkSessiesPerDag: 2, BeurtenPerHuiswerk: 40, VerhaalSessiesPerDag: 1,
		BeurtenPerVerhaal: 30, VrijeVragenPerDag: 15, MaxMinutenPerDag: 45, PauzeNaMinuten: 20,
		Leeftijd: 11, Model: "claude-opus-5-5", ControleModel: "claude-haiku-5-5"}
}

func standaardOuders() Ouders {
	var o Ouders
	o.Avondslot.Schooldagen = "20:00"
	o.Avondslot.Weekend = "20:30"
	o.Avondslot.Open = "07:00"
	o.Avondslot.LezenMag = true
	o.Avondslot.LuisterboekMag = true
	o.MaxVolume = 70
	o.Ntfy.URL = "https://ntfy.sh"
	o.Maatje = standaardMaatje()
	return o
}

func oudersPad() string {
	if p := os.Getenv("UNSCROLL_OUDERS"); p != "" {
		return p
	}
	return "/etc/unscroll/ouders.yaml"
}

func laadOuders() (Ouders, error) {
	o := standaardOuders()
	data, err := os.ReadFile(oudersPad())
	if err != nil {
		return o, err
	}
	err = yaml.Unmarshal(data, &o)
	s := standaardMaatje()
	if o.Maatje.Model == "" {
		o.Maatje.Model = s.Model
	}
	if o.Maatje.ControleModel == "" {
		o.Maatje.ControleModel = s.ControleModel
	}
	if o.Maatje.Leeftijd < 6 || o.Maatje.Leeftijd > 18 {
		o.Maatje.Leeftijd = s.Leeftijd
	}
	if o.MaxVolume <= 0 || o.MaxVolume > 100 {
		o.MaxVolume = 70
	}
	return o, err
}

func pinHash(pin string) string {
	h := sha256.Sum256([]byte("unscroll:" + strings.TrimSpace(pin)))
	return hex.EncodeToString(h[:])
}

func (o Ouders) pinKlopt(pin string) bool {
	return o.PinSHA256 != "" && strings.EqualFold(o.PinSHA256, pinHash(pin))
}

// eerstOefenen: elke dag eerst een aantal sommen goed, dan gaat de rest van de computer open.
type eerstOefenen struct {
	Sommen int `yaml:"sommen"` // 0: uit
	Tafel  int `yaml:"tafel"`  // 1 tot en met 12, of 0: de tafels 1 tot en met 10 door elkaar
	// ElkeMinuten: zoveel minuten nadat de computer openging, komt er een nieuwe ronde.
	// 0: alleen de eerste keer van de dag.
	ElkeMinuten int `yaml:"elke_minuten"`
}
