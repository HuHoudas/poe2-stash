package main

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"
)

var ninja = "https://poe.ninja"

var types = []string{"Currency", "Fragments", "Abyss", "UncutGems", "LineageSupportGems", "Essences", "SoulCores",
	"Idols", "Runes", "Ritual", "Expedition", "Delirium", "Breach", "Verisium", "Forgemarks"}

var typeFR = map[string]string{"Currency": "Monnaie", "UncutGems": "Gemmes brutes", "LineageSupportGems": "Gemmes de lignée",
	"SoulCores": "Noyaux d'âme", "Idols": "Idoles", "Ritual": "Rituel", "Expedition": "Expédition", "Breach": "Brèche",
	"Abyss": "Abysse", "Delirium": "Délire"}

type Price struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Type string  `json:"type"`
	Div  float64 `json:"div"`
	Icon string  `json:"icon"`
}
type Book struct {
	League  string
	At      time.Time
	Prices  map[string]Price // par id
	Missing []string
}
type meta struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Icon string `json:"image"`
}
type overview struct {
	Core struct {
		Items   []meta             `json:"items"`
		Rates   map[string]float64 `json:"rates"`
		Primary string             `json:"primary"`
	} `json:"core"`
	Lines []struct {
		ID    string  `json:"id"`
		Value float64 `json:"primaryValue"`
	} `json:"lines"`
	Items []meta `json:"items"`
}

var client = &http.Client{Timeout: 20 * time.Second}

func getJSON(path, contact string, v any) error {
	req, err := http.NewRequest("GET", ninja+path, nil)
	if err != nil {
		return err
	}
	ua := "poe2-stash-valeur/1.0 (personal desktop tool"
	if contact != "" {
		ua += "; contact: " + contact
	}
	req.Header.Set("User-Agent", ua+")")
	r, err := client.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return fmt.Errorf("poe.ninja a répondu %d", r.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(r.Body, 20<<20)).Decode(v)
}

func addOverview(b *Book, typ string, o overview) error {
	rate := 1.0
	if o.Core.Primary != "divine" {
		rate = o.Core.Rates["divine"]
		if rate <= 0 {
			return errors.New("taux du divine absent")
		}
	}
	names := map[string]meta{}
	for _, m := range append(o.Core.Items, o.Items...) {
		names[m.ID] = m
	}
	for _, l := range o.Lines {
		if n := names[l.ID]; n.Name != "" {
			if _, dup := b.Prices[l.ID]; !dup {
				b.Prices[l.ID] = Price{l.ID, n.Name, typ, l.Value * rate, n.Icon}
			}
		}
	}
	return nil
}

func fetchBook(league, contact string) (*Book, error) {
	b := &Book{League: league, At: time.Now(), Prices: map[string]Price{}}
	var last error
	for i, t := range types {
		if i > 0 {
			time.Sleep(200 * time.Millisecond)
		}
		var o overview
		err := getJSON("/poe2/api/economy/exchange/current/overview?league="+url.QueryEscape(league)+"&type="+t, contact, &o)
		if err == nil {
			err = addOverview(b, t, o)
		}
		if err != nil {
			if i == 0 { // sans la monnaie de base, rien n'est exploitable
				return nil, err
			}
			last = err
			b.Missing = append(b.Missing, t)
		}
	}
	if len(b.Prices) == 0 {
		return nil, errors.Join(errors.New("aucun prix pour cette ligue"), last)
	}
	return b, nil
}

func writeJSON(path string, v any) error {
	d, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	if err = os.WriteFile(path+".tmp", d, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// lineage donne les Lineage Support Gems, de la plus chère à la moins chère.
func lineage(b *Book) []Price {
	l := []Price{}
	if b == nil {
		return l
	}
	for _, p := range b.Prices {
		if p.Type == "LineageSupportGems" {
			l = append(l, p)
		}
	}
	slices.SortFunc(l, func(a, b Price) int {
		return cmp.Or(cmp.Compare(b.Div, a.Div), strings.Compare(a.Name, b.Name))
	})
	return l
}

//go:embed assets/lineage.json
var lineageJSON []byte

// lineageInfo décrit l'effet de chaque Lineage, avec le texte du jeu (outils/lineage.py).
var lineageInfo = func() (m map[string]json.RawMessage) {
	json.Unmarshal(lineageJSON, &m)
	return
}()
