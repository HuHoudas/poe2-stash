package main

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Loot filter : nos règles d'abord, puis le filtre STRICT de NeverSink pour tout le reste.
// En jeu, la première règle qui correspond gagne.
const filterName = "Stash-Valeur"

const (
	topDiv    = 1.0  // très mis en avant
	goodDiv   = 0.05 // mis en avant
	junkDiv   = 0.01 // currency cachée en dessous
	uniqueDiv = 5.0  // base d'unique mise en avant si un de ses uniques vaut au moins ça
)

const (
	twoHand   = `"Body Armours" "Bows" "Crossbows" "Quarterstaves" "Staves" "Talismans" "Traps" "Two Hand Maces" "Two Hand Swords"`
	oneHand   = `"Boots" "Bucklers" "Crest Shields" "Daggers" "Foci" "Gloves" "Helmets" "One Hand Maces" "One Hand Swords" "Sceptres" "Spears" "Targes" "Tower Shields" "Wands"`
	jewellery = `"Amulets" "Belts" "Rings"`
	gear      = twoHand + " " + oneHand + ` "Quivers" ` + jewellery
)

var quoted = regexp.MustCompile(`"([^"]+)"`)

type baseFilter struct {
	text  string
	known map[string]bool // noms acceptés par le jeu : un nom inconnu ferait refuser tout le filtre
}

func loadBaseFilter() (*baseFilter, error) {
	b, err := assets.ReadFile("assets/neversink.filter.gz")
	if err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	t, err := io.ReadAll(z)
	if err != nil {
		return nil, err
	}
	f := &baseFilter{strings.ReplaceAll(string(t), "\r", ""), map[string]bool{}}
	for l := range strings.Lines(f.text) {
		if strings.HasPrefix(strings.TrimSpace(l), "BaseType == ") {
			for _, m := range quoted.FindAllStringSubmatch(l, -1) {
				f.known[m[1]] = true
			}
		}
	}
	return f, nil
}

// tier renvoie les bases d'une règle de NeverSink, retrouvée par son étiquette.
func (f *baseFilter) tier(tag string) (out []string) {
	_, rest, ok := strings.Cut(f.text, tag+" ")
	if !ok {
		return nil
	}
	for l := range strings.Lines(rest) {
		if s := strings.TrimSpace(l); strings.HasPrefix(s, "BaseType") {
			for _, m := range quoted.FindAllStringSubmatch(s, -1) {
				out = append(out, m[1])
			}
			return
		} else if s == "" {
			return
		}
	}
	return
}

func (f *baseFilter) build(b *Book, u *UniqBook) string {
	var o strings.Builder
	list := func(set map[string]bool) string {
		var n []string
		for _, k := range slices.Sorted(maps.Keys(set)) {
			if f.known[k] {
				n = append(n, `"`+k+`"`)
			}
		}
		return strings.Join(n, " ")
	}
	rule := func(title, show string, lines ...string) {
		for _, l := range lines {
			if strings.HasSuffix(l, "== ") { // liste vide : règle inutile
				return
			}
		}
		fmt.Fprintf(&o, "# %s\n%s\n\t%s\n\n", title, show, strings.Join(lines, "\n\t"))
	}
	const (
		top  = "SetFontSize 45\n\tSetTextColor 255 0 0 255\n\tSetBorderColor 255 0 0 255\n\tSetBackgroundColor 255 255 255 255\n\tPlayAlertSound 6 300\n\tPlayEffect Red\n\tMinimapIcon 0 Red Star"
		good = "SetFontSize 45\n\tSetTextColor 255 255 255 255\n\tSetBorderColor 255 255 255 255\n\tSetBackgroundColor 245 105 90 255\n\tPlayAlertSound 1 300\n\tPlayEffect Yellow\n\tMinimapIcon 0 Yellow Circle"
		mid  = "SetFontSize 40\n\tSetTextColor 0 0 0 255\n\tSetBorderColor 0 0 0 255\n\tSetBackgroundColor 240 180 100 255\n\tPlayAlertSound 2 200\n\tPlayEffect White Temp\n\tMinimapIcon 2 White Circle"
		uniq = "SetFontSize 45\n\tSetTextColor 255 255 255 255\n\tSetBorderColor 255 255 255 255\n\tSetBackgroundColor 188 96 37 255\n\tPlayAlertSound 3 300\n\tPlayEffect Brown\n\tMinimapIcon 0 Brown Star"
		exc  = "SetFontSize 45\n\tSetTextColor 0 0 0 255\n\tSetBorderColor 0 240 190 255\n\tSetBackgroundColor 225 225 225 255\n\tPlayAlertSound 3 300\n\tPlayEffect Cyan\n\tMinimapIcon 0 Cyan Diamond"
		mag5 = "SetFontSize 45\n\tSetTextColor 255 255 255 255\n\tSetBorderColor 120 170 255 255\n\tSetBackgroundColor 20 60 200 255\n\tPlayAlertSound 2 300\n\tPlayEffect Blue\n\tMinimapIcon 0 Blue Diamond"
		mag4 = "SetFontSize 40\n\tSetTextColor 150 190 255 255\n\tSetBorderColor 80 130 255 255\n\tSetBackgroundColor 10 20 80 255\n\tPlayEffect Blue Temp\n\tMinimapIcon 1 Blue Diamond"
		rare = "SetFontSize 36\n\tSetTextColor 240 220 90 255\n\tSetBorderColor 120 110 40 255"
	)

	// 1. Au prix du jour
	tops, goods, junk := map[string]bool{}, map[string]bool{}, map[string]bool{}
	tiered := func(n string) bool { return strings.HasPrefix(n, "Greater ") || strings.HasPrefix(n, "Perfect ") }
	if b != nil {
		for _, p := range b.Prices {
			switch {
			case p.Div >= topDiv:
				tops[p.Name] = true
			case p.Div >= goodDiv:
				goods[p.Name] = true
			case p.Div < junkDiv && p.Type == "Currency" && !tiered(p.Name) && p.Name != "Chaos Orb":
				junk[p.Name] = true
			}
		}
	}
	// 0. Jamais montrés en maps, quel que soit leur prix
	rule("Or", "Hide", "AreaLevel >= 65", `BaseType == "Gold"`)
	rule("Essences", "Hide", "AreaLevel >= 65", `Class == "Stackable Currency"`, `BaseType "Essence"`)
	rule("Expedition Tablet", "Hide", "AreaLevel >= 65", `BaseType == "Expedition Tablet"`)
	rule("Uncut gems sous le niveau 20", "Hide", "AreaLevel >= 65", "GemLevel <= 19", `BaseType "Uncut Skill Gem" "Uncut Spirit Gem"`)
	rule("Uncut Support Gems", "Hide", "AreaLevel >= 65", `BaseType "Uncut Support Gem"`)
	special := map[string]bool{}
	for _, n := range f.tier("$type->gems->special $tier->c") {
		special[n] = true
	}
	rule("Support gems, sauf Lineage", "Hide", "AreaLevel >= 65", `Class == "Support Gems"`, "BaseType == "+list(special))

	rule(fmt.Sprintf("Vaut au moins %g div", topDiv), "Show", "BaseType == "+list(tops), top)
	rule(fmt.Sprintf("Vaut au moins %g div", goodDiv), "Show", "BaseType == "+list(goods), good)

	// 2. Currency et runes : Greater et plus
	up, low := map[string]bool{}, map[string]bool{}
	for n := range f.known {
		if tiered(n) && (strings.Contains(n, "Orb") || strings.HasSuffix(n, " Rune")) {
			up[n] = true
			_, plain, _ := strings.Cut(n, " ")
			for _, q := range []string{plain, "Lesser " + plain} {
				if f.known[q] && q != "Chaos Orb" && !tops[q] && !goods[q] {
					low[q] = true
				}
			}
		}
	}
	for n := range junk {
		low[n] = true
	}
	rule("Greater et Perfect", "Show", "BaseType == "+list(up), mid)
	rule("Versions inférieures et petite currency", "Hide", "AreaLevel >= 65", "BaseType == "+list(low))

	// 3. Uniques : tous les jewels, sinon les plus rares
	t1 := map[string]bool{"Ring": true}
	for _, n := range append(f.tier("$type->uniques $tier->t1"), f.tier("$type->uniques $tier->multispecialhigh")...) {
		t1[n] = true
	}
	if u != nil {
		for n, v := range u.Bases {
			if v >= uniqueDiv {
				t1[n] = true
			}
		}
	}
	rule("Jewels uniques", "Show", "Rarity Unique", `Class == "Jewels"`, uniq)
	rule("Belts uniques : Heavy et Utility seulement", "Show", "Rarity Unique", `BaseType == "Heavy Belt" "Utility Belt"`, top)
	rule("Autres belts uniques", "Hide", "AreaLevel >= 65", "Rarity Unique", `Class == "Belts"`)
	rule("Uniques les plus rares", "Show", "Rarity Unique", "BaseType == "+list(t1), top)
	rule("Autres uniques", "Hide", "AreaLevel >= 65", "Rarity Unique")

	// 4. Waystones : tier 15 et plus
	rule("Waystones sous le tier 15", "Hide", "AreaLevel >= 65", "WaystoneTier <= 14", `Class == "Waystones"`)

	// 5. Équipement
	rule("Base blanche exceptionnelle : qualité au-dessus de 20", "Show", "Corrupted False", "Quality >= 21", "Rarity Normal", "Class == "+gear, exc)
	rule("Base blanche exceptionnelle : socket en plus", "Show", "Corrupted False", "Sockets >= 3", "Rarity Normal", "Class == "+twoHand, exc)
	rule("Base blanche exceptionnelle : socket en plus", "Show", "Corrupted False", "Sockets >= 2", "Rarity Normal", "Class == "+oneHand, exc)
	rule("Heavy et Utility Belt blanches, à chancer", "Show", "Mirrored False", "Corrupted False", "Rarity Normal", `BaseType == "Heavy Belt" "Utility Belt"`, exc)
	rule("Magic tier 5", "Show", "UnidentifiedItemTier >= 5", "Rarity Magic", "Class == "+gear, mag5)
	rule("Magic tier 4", "Show", "UnidentifiedItemTier >= 4", "Rarity Magic", "Class == "+gear, mag4)
	rule("Rare tier 5, discret", "Show", "UnidentifiedItemTier >= 5", "Rarity Rare", "Class == "+gear, rare)
	rule("Reste de l'équipement", "Hide", "AreaLevel >= 65", "Rarity Normal Magic Rare", `Class == `+gear+` "Charms" "Life Flasks" "Mana Flasks"`)

	return "# Stash-Valeur : fichier réécrit par le programme, tes changements ici seraient perdus.\n# Règles du dessus : https://github.com/HuHoudas/poe2-stash. Le reste : filtre STRICT de NeverSink (licence MIT).\n\n" + o.String() + f.text
}

func (a *App) setFilterMsg(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.filterMsg != s {
		a.filterMsg = s
		a.notify()
	}
}

func (a *App) watchFilter() {
	f, err := loadBaseFilter()
	if err != nil {
		a.setFilterMsg(err.Error())
		return
	}
	for ; ; time.Sleep(5 * time.Second) {
		a.mu.Lock()
		off, b, u, league := a.s.NoFilter, a.book, a.uniq, a.s.League
		a.mu.Unlock()
		if off {
			a.setFilterMsg("")
			continue
		}
		if b == nil || b.League != league || u == nil || u.League != league {
			continue
		}
		docs, err := documents()
		if err != nil {
			a.setFilterMsg("Dossier Documents introuvable : " + err.Error())
			continue
		}
		dir := filepath.Join(docs, "My Games", "Path of Exile 2")
		if _, err := os.Stat(dir); err != nil {
			a.setFilterMsg("Dossier de PoE 2 introuvable : " + dir)
			continue
		}
		path := filepath.Join(dir, filterName+".filter")
		text := []byte(strings.ReplaceAll(f.build(b, u), "\n", "\r\n"))
		if old, err := os.ReadFile(path); err != nil || !bytes.Equal(old, text) {
			if err = os.WriteFile(path+".tmp", text, 0o644); err == nil {
				err = os.Rename(path+".tmp", path)
			}
			if err != nil {
				a.setFilterMsg("Filtre non écrit : " + err.Error())
				continue
			}
		}
		if st, err := os.Stat(path); err == nil {
			a.setFilterMsg("Filtre « " + filterName + " » mis à jour le " + st.ModTime().Format("02/01 à 15:04"))
		}
	}
}
