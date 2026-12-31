package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

var uniqTypes = []string{"UniqueWeapons", "UniqueArmours", "UniqueAccessories", "UniqueJewels", "UniqueCharms", "UniqueFlasks"}

// Uniq : un dessin d'unique et son prix (plusieurs uniques peuvent partager un dessin).
type Uniq struct {
	Key, Name, URL string
	W, H           int
	Min, Max       float64 // en divine
	Count          int     // annonces
}
type UniqBook struct {
	League string
	At     time.Time
	Items  map[string]*Uniq
	Bases  map[string]float64 // base -> prix de son unique le plus cher
}

type uniqLine struct {
	Name      string  `json:"name"`
	Base      string  `json:"baseType"`
	Icon      string  `json:"icon"`
	Value     float64 `json:"primaryValue"`
	Count     int     `json:"listingCount"`
	Corrupted bool    `json:"corrupted"`
}

var iconHost = "https://web.poecdn.com/gen/image/"

// L'adresse d'une icône contient son chemin dans le jeu et sa taille en cases.
func iconInfo(u string) (key string, w, h int, ok bool) {
	rest, found := strings.CutPrefix(u, iconHost)
	if !found {
		return
	}
	code, _, _ := strings.Cut(rest, "/")
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(strings.NewReplacer("+", "-", "/", "_").Replace(code), "="))
	if err != nil {
		return
	}
	var a []json.RawMessage
	var o struct {
		F    string
		W, H int
	}
	if json.Unmarshal(b, &a) != nil || len(a) < 3 || json.Unmarshal(a[2], &o) != nil {
		return
	}
	return o.F, o.W, o.H, o.F != "" && o.W >= 1 && o.W <= 2 && o.H >= 1 && o.H <= 4
}

func addUniques(b *UniqBook, primary string, rates map[string]float64, lines []uniqLine) error {
	rate := 1.0
	if primary != "divine" {
		if rate = rates["divine"]; rate <= 0 {
			return errors.New("taux du divine absent")
		}
	}
	normal := map[string]bool{}
	for _, l := range lines {
		if !l.Corrupted {
			normal[l.Name] = true
		}
	}
	for _, l := range lines {
		// Versions Runeforged / Runemastered ignorées : même dessin, autre prix.
		if strings.HasPrefix(l.Base, "Runeforged ") || strings.HasPrefix(l.Base, "Runemastered ") || l.Corrupted && normal[l.Name] || l.Value <= 0 {
			continue
		}
		key, w, h, ok := iconInfo(l.Icon)
		if !ok {
			continue
		}
		v := l.Value * rate
		b.Bases[l.Base] = max(b.Bases[l.Base], v)
		u := b.Items[key]
		if u == nil {
			b.Items[key] = &Uniq{key, l.Name, l.Icon, w, h, v, v, l.Count}
			continue
		}
		if !slices.Contains(strings.Split(u.Name, " / "), l.Name) {
			u.Name += " / " + l.Name
		}
		u.Min, u.Max, u.Count = min(u.Min, v), max(u.Max, v), max(u.Count, l.Count)
	}
	return nil
}

func fetchUniques(league, contact string) (*UniqBook, error) {
	b := &UniqBook{League: league, At: time.Now(), Items: map[string]*Uniq{}, Bases: map[string]float64{}}
	var last error
	for _, t := range uniqTypes {
		var o struct {
			Core struct {
				Primary string             `json:"primary"`
				Rates   map[string]float64 `json:"rates"`
			} `json:"core"`
			Lines []uniqLine `json:"lines"`
		}
		err := getJSON("/poe2/api/economy/stash/current/item/overview?league="+url.QueryEscape(league)+"&type="+t, contact, &o)
		if err == nil {
			err = addUniques(b, o.Core.Primary, o.Core.Rates, o.Lines)
		}
		if err != nil {
			last = err
		}
		time.Sleep(300 * time.Millisecond)
	}
	if last != nil {
		return nil, last // liste incomplète : on garde l'ancienne
	}
	if len(b.Items) == 0 {
		return nil, errors.New("aucun unique pour cette ligue")
	}
	return b, nil
}

func (a *App) setUniqMsg(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.uniqMsg != s {
		a.uniqMsg = s
		a.notify()
	}
}

func (a *App) watchUniques() {
	loaded := map[string]*BagIcon{}
	var retry time.Time
	for ; ; time.Sleep(3 * time.Second) {
		a.mu.Lock()
		off, league, contact, cur := a.s.NoUniq, a.s.League, a.s.Contact, a.uniq
		a.mu.Unlock()
		if off || league == "" || time.Now().Before(retry) {
			continue
		}
		if cur != nil && cur.League == league && time.Since(cur.At) < time.Hour {
			continue
		}
		path := a.cache("uniques_" + league)
		var b *UniqBook
		var old UniqBook
		if d, err := os.ReadFile(path); err == nil && json.Unmarshal(d, &old) == nil && len(old.Items) > 0 && len(old.Bases) > 0 {
			b = &old
		}
		if b == nil || time.Since(b.At) > time.Hour {
			nb, err := fetchUniques(league, contact)
			if err == nil {
				b = nb
				writeJSON(path, b)
			} else {
				retry = time.Now().Add(5 * time.Minute)
				if b == nil {
					a.setUniqMsg("Prix des uniques indisponibles : " + err.Error())
					continue
				}
			}
		}
		a.mu.Lock()
		a.uniq = b
		a.mu.Unlock()
		if n := a.loadIcons(b, loaded); n > 0 {
			retry = time.Now().Add(5 * time.Minute)
			a.mu.Lock()
			again := *b
			again.At = time.Time{} // on réessaiera les icônes manquantes
			a.uniq = &again
			a.mu.Unlock()
		}
	}
}

// Les icônes sont prises une seule fois sur le site du jeu, puis gardées sur ce PC.
func (a *App) loadIcons(b *UniqBook, loaded map[string]*BagIcon) (missing int) {
	dir := filepath.Join(a.dir, "icones")
	os.MkdirAll(dir, 0o700)
	n := 0
	publish := func() {
		var ic []*BagIcon
		for k := range b.Items {
			if i := loaded[k]; i != nil {
				ic = append(ic, i)
			}
		}
		slices.SortFunc(ic, func(x, y *BagIcon) int { return strings.Compare(x.Key, y.Key) })
		a.mu.Lock()
		a.icons = ic
		a.mu.Unlock()
	}
	failed := 0
	for k, u := range b.Items {
		n++
		if loaded[k] != nil {
			continue
		}
		h := sha256.Sum256([]byte(k))
		file := filepath.Join(dir, hex.EncodeToString(h[:12])+".png")
		d, err := os.ReadFile(file)
		if err != nil {
			if failed >= 10 { // site en panne : inutile d'insister
				missing++
				continue
			}
			if d, err = download(u.URL, 2<<20, ""); err != nil {
				failed++
				missing++
				continue
			}
			time.Sleep(120 * time.Millisecond)
		}
		c, err := png.DecodeConfig(bytes.NewReader(d))
		if err != nil || c.Width > 400 || c.Height > 800 {
			missing++
			continue
		}
		im, err := png.Decode(bytes.NewReader(d))
		if err != nil {
			missing++
			continue
		}
		os.WriteFile(file, d, 0o600)
		if i := NewBagIcon(k, im, u.W, u.H); i != nil {
			loaded[k] = i
		}
		if n%25 == 0 {
			a.setUniqMsg(fmt.Sprintf("Premier lancement : préparation des icônes, %d sur %d…", n, len(b.Items)))
		}
	}
	publish()
	msg := fmt.Sprintf("%d uniques connus, prix de %s", len(b.Items)-missing, b.At.Format("15:04"))
	if missing > 0 {
		msg += fmt.Sprintf(" (%d icônes manquantes, nouvel essai plus tard)", missing)
	}
	a.setUniqMsg(msg)
	return missing
}

func (a *App) watchBag() {
	defer func() {
		if e := recover(); e != nil {
			a.setUniqMsg(fmt.Sprint("Affichage en jeu arrêté : ", e))
		}
	}()
	r, err := NewBagReader()
	if err != nil {
		a.setUniqMsg(err.Error())
		return
	}
	r.settle = true
	var ov *overlay
	shown := ""
	hide := func() {
		if shown != "" {
			ov.hide()
			shown = ""
		}
	}
	for ; ; time.Sleep(300 * time.Millisecond) {
		a.mu.Lock()
		off, icons, book := a.s.NoUniq, a.icons, a.uniq
		a.mu.Unlock()
		if off || len(icons) == 0 || !gameInFront() {
			if ov != nil {
				hide()
			}
			continue
		}
		s := grabBag()
		if s == nil {
			continue
		}
		if ov == nil {
			ov = newOverlay()
		}
		found, ok := r.Read(NewBagView(s.BGRA, s.W, s.H, s.Full), icons)
		var tags []Tag
		for _, f := range found {
			if u := book.Items[f.Icon.Key]; u != nil {
				tags = append(tags, uniqTag(f, u))
			}
		}
		if !ok || len(tags) == 0 {
			hide()
			continue
		}
		id := fmt.Sprint(s.X, s.Y, s.Full, r.x, r.y, book.At.Unix())
		for _, t := range tags {
			id += fmt.Sprint("|", t.X, t.Y, t.Name)
		}
		if id == shown {
			continue
		}
		m, x, y := drawOverlay(tags, "Uniques du sac", gridY, false, r.x, r.y, float64(s.Full)/1080, ov.tags)
		ov.show(m, s.X+x, s.Y+y)
		shown = id
	}
}
