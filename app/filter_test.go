package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

type drop struct {
	gem                        int
	base, class, rarity        string
	ut, quality, sockets, area int
	stack, way                 int
}

// Petit moteur de filtre : première règle qui correspond, comme en jeu.
func verdict(t *testing.T, text string, d drop) (show bool, line string) {
	if d.area == 0 {
		d.area = 80
	}
	if d.stack == 0 {
		d.stack = 1
	}
	num := map[string]int{"UnidentifiedItemTier": d.ut, "WaystoneTier": d.way, "GemLevel": d.gem, "Quality": d.quality, "Sockets": d.sockets, "AreaLevel": d.area, "StackSize": d.stack, "ItemLevel": 80, "DropLevel": 65, "Width": 2, "Height": 2}
	cmp := func(v int, op string, w int) bool {
		switch op {
		case ">=":
			return v >= w
		case "<=":
			return v <= w
		case ">":
			return v > w
		case "<":
			return v < w
		}
		return v == w
	}
	head, ok, kind := "", false, ""
	for l := range strings.Lines(text + "\nShow\n") {
		s := strings.TrimSpace(l)
		if i := strings.Index(s, " #"); i >= 0 && !strings.Contains(s, `"`) {
			s = strings.TrimSpace(s[:i])
		}
		if s == "" || s[0] == '#' {
			continue
		}
		f := strings.Fields(s)
		if f[0] == "Show" || f[0] == "Hide" {
			if ok {
				return kind == "Show", head
			}
			head, kind, ok = strings.TrimSpace(l), f[0], true
			continue
		}
		var names []string
		for _, m := range quoted.FindAllStringSubmatch(s, -1) {
			names = append(names, m[1])
		}
		exact := len(f) > 1 && f[1] == "=="
		has := func(v string) bool {
			return slices.ContainsFunc(names, func(n string) bool { return n == v || !exact && strings.Contains(v, n) })
		}
		switch f[0] {
		case "BaseType":
			ok = ok && has(d.base)
		case "Class":
			ok = ok && has(d.class)
		case "Rarity":
			ok = ok && slices.Contains(f[1:], d.rarity)
		case "Corrupted", "Mirrored", "Identified", "AnyEnchantment", "TwiceCorrupted", "IsVaalUnique", "HasVaalUniqueMod":
			ok = ok && f[1] == "False"
		case "HasExplicitMod", "BaseArmour", "BaseEvasion", "BaseEnergyShield":
			ok = false
		case "WaystoneTier", "GemLevel", "UnidentifiedItemTier", "Quality", "Sockets", "AreaLevel", "StackSize", "ItemLevel", "DropLevel", "Width", "Height":
			op, v := "=", f[len(f)-1]
			if len(f) == 3 {
				op = f[1]
			}
			w, err := strconv.Atoi(v)
			if err != nil {
				t.Fatal(s)
			}
			ok = ok && cmp(num[f[0]], op, w)
		case "Continue":
			ok = false
		default:
			if !strings.HasPrefix(f[0], "Set") && !strings.HasPrefix(f[0], "Play") && f[0] != "MinimapIcon" && f[0] != "DisableDropSound" && f[0] != "AlwaysShow" {
				t.Fatal("mot inconnu : ", s)
			}
		}
	}
	return true, "aucune règle"
}

func TestFilter(t *testing.T) {
	f, err := loadBaseFilter()
	if err != nil {
		t.Fatal(err)
	}
	b := &Book{Prices: map[string]Price{}}
	for n, v := range map[string]float64{"Divine Orb": 1, "Chaos Orb": .055, "Exalted Orb": .0031, "Orb of Annulment": .47, "Orb of Alchemy": .0034, "Greater Exalted Orb": .01, "Mirror of Kalandra": 3500, "Nom inventé": 9, "Vaal Orb": .004} {
		b.Prices[n] = Price{n, n, "Currency", v, ""}
	}
	b.Prices["r"] = Price{"r", "Greater Rune of Alacrity", "Runes", 5.5, ""}
	b.Prices["e"] = Price{"e", "Essence of Horror", "Essences", 3, ""}
	u := &UniqBook{Bases: map[string]float64{"Cursed Blade": 90, "Crone Knife": .002, "Knight Armour": 7, "Ornate Belt": 40}}
	x := f.build(b, u)
	if strings.Contains(x, "Nom inventé") {
		t.Error("nom inconnu du jeu écrit dans le filtre")
	}
	cur := "Stackable Currency"
	for _, c := range []struct {
		n    string
		d    drop
		want bool
	}{
		{"Divine", drop{base: "Divine Orb", class: cur, rarity: "Normal"}, true},
		{"Annul", drop{base: "Orb of Annulment", class: cur, rarity: "Normal"}, true},
		{"Chaos", drop{base: "Chaos Orb", class: cur, rarity: "Normal"}, true},
		{"Greater Transmutation", drop{base: "Greater Orb of Transmutation", class: cur, rarity: "Normal"}, true},
		{"Perfect Regal", drop{base: "Perfect Regal Orb", class: cur, rarity: "Normal"}, true},
		{"Greater Jeweller", drop{base: "Greater Jeweller's Orb", class: cur, rarity: "Normal"}, true},
		{"Exalted simple", drop{base: "Exalted Orb", class: cur, rarity: "Normal"}, false},
		{"Regal simple", drop{base: "Regal Orb", class: cur, rarity: "Normal"}, false},
		{"Transmutation simple", drop{base: "Orb of Transmutation", class: cur, rarity: "Normal"}, false},
		{"Alchemy", drop{base: "Orb of Alchemy", class: cur, rarity: "Normal"}, false},
		{"Lesser Essence", drop{base: "Lesser Essence of the Body", class: cur, rarity: "Normal"}, false},
		{"Perfect Essence", drop{base: "Perfect Essence of the Body", class: cur, rarity: "Normal"}, false},
		{"Essence simple", drop{base: "Essence of the Body", class: cur, rarity: "Normal"}, false},
		{"Essence chère", drop{base: "Essence of Horror", class: cur, rarity: "Normal"}, false},
		{"Bloodbound Essence", drop{base: "Bloodbound Essence", class: cur, rarity: "Normal"}, false},
		{"Expedition Tablet", drop{base: "Expedition Tablet", class: "Tablet", rarity: "Magic"}, false},
		{"Ritual Tablet", drop{base: "Ritual Tablet", class: "Tablet", rarity: "Magic"}, true},
		{"Expedition Logbook", drop{base: "Expedition Logbook", class: "Map Fragments", rarity: "Normal"}, true},
		{"Greater Rune", drop{base: "Greater Iron Rune", class: "Augment", rarity: "Normal"}, true},
		{"Rune chère", drop{base: "Greater Rune of Alacrity", class: "Augment", rarity: "Normal"}, true},
		{"Exalted en campagne", drop{base: "Exalted Orb", class: cur, rarity: "Normal", area: 30}, true},
		{"Jewel unique", drop{base: "Diamond", class: "Jewels", rarity: "Unique"}, true},
		{"Jewel unique 2", drop{base: "Timeless Jewel", class: "Jewels", rarity: "Unique"}, true},
		{"Unique T1", drop{base: "Heavy Belt", class: "Belts", rarity: "Unique"}, true},
		{"Unique T1 prix", drop{base: "Knight Armour", class: "Body Armours", rarity: "Unique"}, true},
		{"Utility Belt", drop{base: "Utility Belt", class: "Belts", rarity: "Unique"}, true},
		{"Ornate Belt", drop{base: "Ornate Belt", class: "Belts", rarity: "Unique"}, false},
		{"Mail Belt", drop{base: "Mail Belt", class: "Belts", rarity: "Unique"}, false},
		{"Heavy Belt blanche", drop{base: "Heavy Belt", class: "Belts", rarity: "Normal"}, true},
		{"Utility Belt blanche", drop{base: "Utility Belt", class: "Belts", rarity: "Normal"}, true},
		{"Fine Belt blanche", drop{base: "Fine Belt", class: "Belts", rarity: "Normal"}, false},
		{"Heavy Belt rare T3", drop{base: "Heavy Belt", class: "Belts", rarity: "Rare", ut: 3}, false},
		{"Uncut Skill 20", drop{base: "Uncut Skill Gem", class: "Uncut Skill Gems", rarity: "Normal", gem: 20}, true},
		{"Uncut Spirit 20", drop{base: "Uncut Spirit Gem", class: "Uncut Spirit Gems", rarity: "Normal", gem: 20}, true},
		{"Uncut Skill 19", drop{base: "Uncut Skill Gem", class: "Uncut Skill Gems", rarity: "Normal", gem: 19}, false},
		{"Uncut Spirit 19", drop{base: "Uncut Spirit Gem", class: "Uncut Spirit Gems", rarity: "Normal", gem: 19}, false},
		{"Uncut Spirit 14", drop{base: "Uncut Spirit Gem", class: "Uncut Spirit Gems", rarity: "Normal", gem: 14}, false},
		{"Uncut Support 5", drop{base: "Uncut Support Gem", class: "Uncut Support Gems", rarity: "Normal", gem: 5}, false},
		{"Support simple", drop{base: "Bitter Dead", class: "Support Gems", rarity: "Normal", gem: 1}, false},
		{"Lineage", drop{base: "Dialla's Desire", class: "Support Gems", rarity: "Normal", gem: 1}, true},
		{"Uncut Skill 5 en campagne", drop{base: "Uncut Skill Gem", class: "Uncut Skill Gems", rarity: "Normal", gem: 5, area: 20}, true},
		{"Waystone 15", drop{base: "Waystone (Tier 15)", class: "Waystones", rarity: "Rare", way: 15}, true},
		{"Waystone 16", drop{base: "Waystone (Tier 16)", class: "Waystones", rarity: "Magic", way: 16}, true},
		{"Waystone 14", drop{base: "Waystone (Tier 14)", class: "Waystones", rarity: "Rare", way: 14}, false},
		{"Waystone 1", drop{base: "Waystone (Tier 1)", class: "Waystones", rarity: "Normal", way: 1}, false},
		{"Unique nul", drop{base: "Crone Knife", class: "Daggers", rarity: "Unique"}, false},
		{"Blanc qualité 25", drop{base: "Vile Robe", class: "Body Armours", rarity: "Normal", quality: 25}, true},
		{"Blanc 3 sockets", drop{base: "Vile Robe", class: "Body Armours", rarity: "Normal", sockets: 3}, true},
		{"Blanc 2 sockets gants", drop{base: "Sirenscale Gloves", class: "Gloves", rarity: "Normal", sockets: 2}, true},
		{"Blanc 2 sockets armure", drop{base: "Vile Robe", class: "Body Armours", rarity: "Normal", sockets: 2}, false},
		{"Blanc simple", drop{base: "Vile Robe", class: "Body Armours", rarity: "Normal"}, false},
		{"Bleu T5", drop{base: "Vile Robe", class: "Body Armours", rarity: "Magic", ut: 5}, true},
		{"Bleu T4 ring", drop{base: "Iron Ring", class: "Rings", rarity: "Magic", ut: 4}, true},
		{"Bleu T3", drop{base: "Vile Robe", class: "Body Armours", rarity: "Magic", ut: 3}, false},
		{"Rare T5", drop{base: "Vile Robe", class: "Body Armours", rarity: "Rare", ut: 5}, true},
		{"Rare T4", drop{base: "Vile Robe", class: "Body Armours", rarity: "Rare", ut: 4}, false},
		{"Jewel rare", drop{base: "Ruby", class: "Jewels", rarity: "Rare"}, true},
		{"Omen", drop{base: "Omen of Light", class: "Omen", rarity: "Normal"}, true},
		{"Gros tas d'or", drop{base: "Gold", class: cur, rarity: "Normal", stack: 9000}, false},
		{"Bleu campagne", drop{base: "Iron Ring", class: "Rings", rarity: "Magic", area: 20}, true},
	} {
		if got, l := verdict(t, x, c.d); got != c.want {
			t.Errorf("%s : montré=%v, règle %q", c.n, got, l)
		}
	}
	lin := []string{"Lineage ajoutée plus tard"}
	for _, k := range []string{"s", "a", "b", "c"} {
		lin = append(lin, f.tier("$type->gems->lineage $tier->"+k)...)
	}
	for _, n := range lin {
		if got, l := verdict(t, x, drop{base: n, class: "Support Gems", rarity: "Normal", gem: 1}); !got {
			t.Errorf("%s cachée par %q", n, l)
		}
	}
	t.Log(len(lin)-1, "Lineage montrées")
	// Sans prix, le filtre reste valable.
	if got, _ := verdict(t, f.build(nil, nil), drop{base: "Divine Orb", class: cur, rarity: "Normal"}); !got {
		t.Error("Divine caché sans prix")
	}
	t.Log(strings.Count(x, "\nShow"), "règles Show,", len(f.known), "noms ;", len(f.tier("$type->uniques $tier->t1")), "bases T1")
}
