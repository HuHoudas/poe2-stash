package main

import "testing"

func TestParse(t *testing.T) {
	for _, c := range []struct {
		in, name string
		qty      int64
		ok, st   bool
	}{
		{"Item Class: Stackable Currency\r\nRarity: Currency\r\nDivine Orb\r\n--------\r\nStack Size: 1,234/10\r\n--------\r\nRandomises\r\n", "Divine Orb", 1234, true, true},
		{"Classe d'objet: Monnaie\nRareté: Monnaie\nOrbe divin\n--------\nTaille de la pile : 1\u202f234/10\n", "Orbe divin", 1234, true, true},
		{"Item Class: Uncut\nRarity: Currency\nUncut Skill Gem\n--------\nLevel: 19\n", "Uncut Skill Gem", 1, true, false},
		{"bonjour\ntest: 3/4", "", 0, false, false},
	} {
		g, ok := parseItem(c.in)
		if ok != c.ok || ok && (g.Name != c.name || g.Qty != c.qty || g.Stack != c.st) {
			t.Errorf("%q => %+v %v", c.in, g, ok)
		}
	}
}

func TestFlow(t *testing.T) {
	a, _ := newApp(t.TempDir())
	a.s.League = "L"
	a.s.Mute = true
	b := &Book{Prices: map[string]Price{"divine": {"divine", "Divine Orb", "Currency", 1, ""}, "g": {"g", "Uncut Skill Gem (Level 19)", "UncutGems", 2, ""}}}
	a.setBook(b)
	cp := func(n, body string) { a.lastTxt = ""; a.onCopy("C: x\nR: y\n" + n + "\n--------\n" + body) }
	cp("Orbe divin", "Pile: 5/10")
	cp("Divine Orb", "Stack Size: 7/10")
	if len(a.items()) != 1 || a.state()["total"].(float64) != 7 {
		t.Fatal("remplacement FR/EN", a.items())
	}
	a.do(Cmd{Op: "mode", On: true})
	cp("Divine Orb", "Stack Size: 3/10")
	cp("Uncut Skill Gem", "Level: 19")
	cp("Epic Sword", "Quality: 3")
	if a.state()["total"].(float64) != 12 {
		t.Fatal("addition", a.items())
	}
	a.do(Cmd{Op: "undo"})
	if a.state()["total"].(float64) != 10 {
		t.Fatal("undo")
	}
	// prix de référence autre que le divine
	var o overview
	o.Core.Primary, o.Core.Rates, o.Items = "exalted", map[string]float64{"divine": 0.01}, []meta{{"x", "X", ""}}
	o.Lines = append(o.Lines, struct {
		ID    string  `json:"id"`
		Value float64 `json:"primaryValue"`
	}{"x", 50})
	addOverview(b, "Currency", o)
	if b.Prices["x"].Div != 0.5 {
		t.Fatal("conversion", b.Prices["x"])
	}
}

// Les Ctrl+C sont provisoires : relire le stash les retire.
func TestCopiesGone(t *testing.T) {
	a, _ := newApp(t.TempDir())
	a.s.League, a.s.Mute = "L", true
	a.setBook(&Book{Prices: map[string]Price{"divine": {"divine", "Divine Orb", "Currency", 1, ""}}})
	tab := a.rd.tabs[0]
	div := -1
	for i, s := range tab.Slots {
		if s.Name == "Divine Orb" {
			div = i
		}
	}
	read := func(tab *Tab, q int64) {
		for range 2 {
			r := &TabResult{Tab: tab, Slots: make([]SlotRead, len(tab.Slots))}
			if tab == a.rd.tabs[0] {
				r.Slots[div].State, r.Slots[div].Qty = stOK, q
			}
			a.onRead(r, nil)
		}
	}
	cp := func() { a.lastTxt = ""; a.onCopy("C: x\nR: y\nDivine Orb\n--------\nStack Size: 3/10") }
	want := func(step string, v float64) {
		t.Helper()
		if g := a.state()["total"].(float64); g != v {
			t.Errorf("%s : %v au lieu de %v", step, g, v)
		}
	}
	read(tab, 5)
	want("lecture", 5)
	a.onRead(nil, nil)
	cp()
	want("copie, stash fermé", 8)
	a.onRead(nil, nil)
	want("toujours fermé", 8)
	read(tab, 8)
	want("stash rouvert", 8)
	cp()
	read(tab, 8)
	want("copie, onglet inchangé", 11)
	read(tab, 11)
	want("dépôt dans l'onglet ouvert", 11)
	a.onRead(nil, nil)
	cp()
	read(a.rd.tabs[1], 0)
	want("autre onglet ouvert", 11)
}
