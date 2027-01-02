package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"maps"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed ui.html
var page []byte

// Identifie cette version du programme : la page se recharge quand elle change.
var build = func() string {
	h := fnv.New64a()
	if p, err := os.Executable(); err == nil {
		if f, err := os.Open(p); err == nil {
			defer f.Close()
			io.Copy(h, f)
		}
	}
	return fmt.Sprintf("%x", h.Sum64())
}()

const addr = "127.0.0.1:47823"

type Entry struct {
	Name string `json:"name"`
	Qty  int64  `json:"qty"`
}
type Save struct {
	League   string                         `json:"league"`
	Leagues  []string                       `json:"leagues"`
	Add      bool                           `json:"add"` // true : additionne les piles
	Mute     bool                           `json:"mute"`
	Contact  string                         `json:"contact"`
	Alias    map[string]string              `json:"alias"` // nom en jeu -> id poe.ninja, "-" = sans prix
	Items    map[string]map[string]Entry    `json:"items"` // ligue -> nom normalisé -> pile (copies)
	Tabs     map[string]map[string]*TabRead `json:"tabs"`  // ligue -> onglet -> cases lues
	Names    map[string]string              `json:"names"` // "onglet:case" -> nom corrigé
	Icons    []Icon                         `json:"icons"` // icônes apprises (cases libres)
	NoFilter bool                           `json:"noFilter"`
	NoUniq   bool                           `json:"noUniq"` // pas de prix par-dessus le jeu
	NoRead   bool                           `json:"noRead"`
	Show     string                         `json:"show"` // onglet affiché
	Zeros    bool                           `json:"zeros"`
}
type TabRead struct {
	At     time.Time     `json:"at"`
	Hidden int           `json:"hidden"`
	Pic    int64         `json:"pic"`
	PicOf  uint64        `json:"picOf"`
	Slots  map[int]Entry `json:"slots"`
}
type Icon struct {
	Name string `json:"name"`
	Sig  []byte `json:"sig"`
}
type App struct {
	rd        *Reader
	status    string
	cur       *TabResult // dernier onglet vu à l'écran
	curAt     time.Time
	prev      *TabResult
	opened    bool // onglet ouvert depuis le dernier Ctrl+C
	mu        sync.Mutex
	dir       string
	s         Save
	book      *Book
	byName    map[string]string
	err       string
	saveErr   string
	loading   bool
	log       []string
	uniq      *UniqBook
	icons     []*BagIcon
	stacks    []*StackIcon
	uniqMsg   string
	filterMsg string
	upd       string // état des mises à jour du programme
	undo      []map[string]Entry
	lastTxt   string
	lastAt    time.Time
	subs      map[chan struct{}]bool
	lastSeen  time.Time
}

// Noms français les plus courants ; les autres s'associent une fois dans la page.
var defaultAlias = map[string]string{"orbe divin": "divine", "orbe exalté": "exalted", "orbe du chaos": "chaos"}

func newApp(dir string) (*App, error) {
	a := &App{dir: dir, subs: map[chan struct{}]bool{}, byName: map[string]string{}, lastSeen: time.Now()}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if d, err := os.ReadFile(a.file()); err == nil {
		if err := json.Unmarshal(d, &a.s); err != nil {
			// On garde le fichier abîmé au lieu de l'écraser.
			os.Rename(a.file(), a.file()+".abime")
			a.s = Save{}
		}
	}
	if a.s.Alias == nil {
		a.s.Alias = maps.Clone(defaultAlias)
	}
	if a.s.Names == nil {
		a.s.Names = map[string]string{}
	}
	if a.s.Tabs == nil {
		a.s.Tabs = map[string]map[string]*TabRead{}
	}
	var err error
	if a.rd, err = NewReader(); err != nil {
		return nil, err
	}
	if a.s.Items == nil {
		a.s.Items = map[string]map[string]Entry{}
	}
	return a, nil
}
func (a *App) file() string { return filepath.Join(a.dir, "stash.json") }

func (a *App) items() map[string]Entry {
	m := a.s.Items[a.s.League]
	if m == nil {
		m = map[string]Entry{}
		a.s.Items[a.s.League] = m
	}
	return m
}
func (a *App) resolve(key string) string {
	if id, ok := a.s.Alias[key]; ok {
		return id
	}
	return a.byName[key]
}

// Un même objet (nom français / anglais) ne doit avoir qu'une seule ligne.
func (a *App) keyFor(key string) string {
	id := a.resolve(key)
	if id == "" || id == "-" {
		return key
	}
	for k := range a.items() {
		if a.resolve(k) == id {
			return k
		}
	}
	return key
}
func (a *App) snapshot() {
	a.undo = append(a.undo, maps.Clone(a.items()))
	if len(a.undo) > 50 {
		a.undo = a.undo[1:]
	}
}
func (a *App) changed() {
	a.saveErr = ""
	if err := writeJSON(a.file(), a.s); err != nil {
		a.saveErr = "Sauvegarde impossible : " + err.Error()
	}
	a.notify()
}
func (a *App) notify() {
	for c := range a.subs {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

func (a *App) onCopy(text string) {
	c, ok := parseItem(text)
	if !ok {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.s.League == "" {
		return
	}
	// Un seul Ctrl+C peut modifier plusieurs fois le presse-papiers.
	if text == a.lastTxt && time.Since(a.lastAt) < 400*time.Millisecond {
		a.lastAt = time.Now()
		return
	}
	a.lastTxt, a.lastAt = text, time.Now()

	key := norm(c.Name)
	if a.copyOnScreen(c, key) {
		return
	}
	if a.resolve(key) == "" {
		for _, n := range c.Nums { // gemmes brutes : "Uncut Skill Gem (Level 19)"
			if id := a.byName[key+" (level "+n+")"]; id != "" {
				c.Name += " (Level " + n + ")"
				key = norm(c.Name)
				break
			}
		}
	}
	known := a.resolve(key) != ""
	if !c.Stack && !known {
		return // équipement, carte... : pas de la monnaie
	}
	key = a.keyFor(key)
	a.snapshot()
	old, had := a.items()[key]
	e := Entry{c.Name, c.Qty}
	if had && (a.s.Add || !c.Stack) {
		e.Qty += old.Qty
	}
	a.items()[key] = e
	a.opened = false
	msg := fmt.Sprintf("%s : %d", c.Name, e.Qty)
	if had && e.Qty != old.Qty {
		msg += fmt.Sprintf(" (avant : %d)", old.Qty)
	}
	a.log = append([]string{msg}, a.log...)
	if len(a.log) > 6 {
		a.log = a.log[:6]
	}
	if !a.s.Mute {
		go beep(known)
	}
	a.changed()
}

func (a *App) setBook(b *Book) {
	a.book = b
	a.byName = map[string]string{}
	if b != nil {
		for id, p := range b.Prices {
			a.byName[norm(p.Name)] = id
		}
	}
}
func (a *App) cache(league string) string {
	safe := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, league)
	return filepath.Join(a.dir, "prix_"+safe+".json")
}

const fresh = 30 * time.Minute

func (a *App) refresh() { a.refreshOlder(fresh) }

func (a *App) refreshOlder(maxAge time.Duration) {
	a.mu.Lock()
	if a.loading {
		a.mu.Unlock()
		return
	}
	a.loading = true
	contact, league, known := a.s.Contact, a.s.League, len(a.s.Leagues) > 0
	a.notify()
	a.mu.Unlock()

	var ls []meta
	var lerr error
	if !known || time.Since(leaguesAt) > 6*time.Hour {
		if lerr = getJSON("/poe2/api/economy/leagues", contact, &ls); lerr == nil && len(ls) > 0 {
			leaguesAt = time.Now()
		}
	}
	if league == "" && len(ls) > 0 {
		league = ls[0].ID // la première est la ligue en cours
	}
	var b *Book
	err := lerr
	if league != "" {
		var old Book
		if d, e := os.ReadFile(a.cache(league)); e == nil && json.Unmarshal(d, &old) == nil && len(old.Prices) > 0 && old.Prices["divine"].Icon != "" {
			b = &old
		}
		if b == nil || time.Since(b.At) > maxAge {
			nb, e := fetchBook(league, contact)
			err = e
			if e == nil {
				b = nb
				writeJSON(a.cache(league), b)
			}
		} else {
			err = nil
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.loading = false
	if len(ls) > 0 {
		a.s.Leagues = nil
		for _, l := range ls {
			a.s.Leagues = append(a.s.Leagues, l.ID)
		}
	}
	if a.s.League == "" {
		a.s.League = league
	}
	if a.s.League != league { // ligue changée pendant le chargement
		go a.refresh()
		return
	}
	a.err = ""
	if err != nil {
		a.err = "Prix non mis à jour : " + err.Error()
	}
	a.setBook(b)
	a.changed()
}

var leaguesAt time.Time

type Row struct {
	Key   string  `json:"key"`
	Name  string  `json:"name"`
	Ninja string  `json:"ninja"`
	Type  string  `json:"type"`
	Where string  `json:"where"`
	Qty   int64   `json:"qty"`
	Copy  bool    `json:"copy"` // vient (aussi) d'un Ctrl+C
	Edit  bool    `json:"edit"` // vient seulement d'un Ctrl+C
	Div   float64 `json:"div"`
	State string  `json:"state"` // ok, unknown, none
}
type TabView struct {
	ID     string  `json:"id"`
	Label  string  `json:"label"`
	Read   bool    `json:"read"`
	At     string  `json:"at"`
	Hidden int     `json:"hidden"`
	NoName int     `json:"noName"`
	Div    float64 `json:"div"`
}

func (a *App) state() map[string]any {
	by := map[string]*Row{}
	where := map[string][]string{}
	total, zeros := 0.0, a.s.Zeros
	add := func(name string, qty int64, src string, copied bool) float64 {
		k := norm(name)
		id := a.resolve(k)
		g := k
		if id != "" && id != "-" {
			g = "id:" + id
		}
		r := by[g]
		if r == nil {
			r = &Row{Key: k, Name: name, State: "unknown", Edit: true}
			if id == "-" || !copied {
				r.State = "none" // nom sûr, mais absent de poe.ninja
			}
			if a.book != nil {
				if p, ok := a.book.Prices[id]; ok {
					r.State, r.Ninja, r.Div = "ok", p.Name, p.Div
					if r.Type = typeFR[p.Type]; r.Type == "" {
						r.Type = p.Type
					}
				}
			}
			by[g] = r
		}
		r.Qty += qty
		if copied {
			r.Copy, r.Key = true, k
		} else {
			r.Edit = false
		}
		if qty > 0 {
			where[g] = append(where[g], fmt.Sprintf("%s %d", src, qty))
		}
		total += r.Div * float64(qty)
		return r.Div * float64(qty)
	}
	for _, e := range a.items() {
		add(e.Name, e.Qty, "Ctrl+C", true)
	}
	tabs := []TabView{}
	for _, t := range a.rd.tabs {
		v := TabView{ID: t.ID, Label: t.Label}
		if tr := a.s.Tabs[a.s.League][t.ID]; tr != nil {
			v.Read, v.At, v.Hidden = true, tr.At.Format(time.RFC3339), tr.Hidden
			for _, e := range tr.Slots {
				if e.Name == "" {
					if e.Qty > 0 {
						v.NoName++
					}
				} else if e.Qty > 0 || zeros {
					v.Div += add(e.Name, e.Qty, t.Label, false)
				}
			}
		}
		tabs = append(tabs, v)
	}
	if len(a.items()) > 0 {
		v := TabView{ID: "copies", Label: "Ctrl+C", Read: true}
		for _, s := range a.copies() {
			v.Div += s.Div * float64(s.Qty)
		}
		tabs = append(tabs, v)
	}
	rows := []Row{}
	for g, r := range by {
		if w := where[g]; len(w) > 1 {
			slices.Sort(w)
			r.Where = strings.Join(w, " + ")
		} else if len(w) == 1 && !r.Edit {
			r.Where = w[0][:strings.LastIndex(w[0], " ")]
		}
		rows = append(rows, *r)
	}
	slices.SortFunc(rows, func(x, y Row) int {
		dx, dy := x.Div*float64(x.Qty), y.Div*float64(y.Qty)
		if dx > dy {
			return -1
		} else if dx < dy {
			return 1
		} else if x.Div != y.Div && x.Qty == y.Qty {
			if x.Div > y.Div {
				return -1
			}
			return 1
		}
		return strings.Compare(x.Key, y.Key)
	})
	m := map[string]any{"build": build, "uniq": !a.s.NoUniq, "uniqMsg": a.uniqMsg, "filter": !a.s.NoFilter, "filterMsg": a.filterMsg, "version": version, "upd": a.upd, "rows": rows, "total": total, "league": a.s.League, "leagues": a.s.Leagues, "add": a.s.Add,
		"mute": a.s.Mute, "contact": a.s.Contact, "log": a.log, "loading": a.loading, "show": a.showTab(), "tabs": tabs, "read": !a.s.NoRead, "zeros": a.s.Zeros, "status": a.status, "canUndo": len(a.undo) > 0}
	errs := []string{}
	for _, e := range []string{a.err, a.saveErr} {
		if e != "" {
			errs = append(errs, e)
		}
	}
	if a.book != nil {
		m["at"] = a.book.At
		m["ex"] = a.book.Prices["exalted"].Div
		m["chaos"] = a.book.Prices["chaos"].Div
		if len(a.book.Missing) > 0 {
			errs = append(errs, "Catégories sans prix : "+strings.Join(a.book.Missing, ", "))
		}
	}
	m["errors"] = errs
	return m
}

type Cmd struct {
	Op, Key, Name, Value string
	Qty                  int64
	On                   bool
}

func (a *App) do(c Cmd) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch c.Op {
	case "qty":
		e, ok := a.items()[c.Key]
		if !ok || c.Qty < 0 {
			return "Quantité invalide"
		}
		a.snapshot()
		e.Qty = c.Qty
		a.items()[c.Key] = e
	case "del":
		a.snapshot()
		delete(a.items(), c.Key)
	case "add":
		k := norm(c.Name)
		if k == "" || c.Qty < 1 {
			return "Indique un nom et une quantité"
		}
		if a.resolve(k) == "" {
			return "Nom introuvable sur poe.ninja : choisis-le dans la liste"
		}
		k = a.keyFor(k)
		a.snapshot()
		e, had := a.items()[k]
		if !had {
			e.Name = strings.TrimSpace(c.Name)
		}
		e.Qty += c.Qty
		a.items()[k] = e
	case "alias":
		id := "-"
		if c.Value != "-" {
			if id = a.byName[norm(c.Value)]; id == "" {
				return "Nom introuvable sur poe.ninja : choisis-le dans la liste"
			}
			for k := range a.items() {
				if k != c.Key && a.resolve(k) == id {
					return "Cet objet est déjà dans la liste. Supprime d'abord l'autre ligne."
				}
			}
		}
		a.s.Alias[c.Key] = id
	case "unalias":
		delete(a.s.Alias, c.Key)
	case "undo":
		if n := len(a.undo); n > 0 {
			a.s.Items[a.s.League] = a.undo[n-1]
			a.undo = a.undo[:n-1]
		}
	case "clear":
		a.snapshot()
		a.s.Items[a.s.League] = map[string]Entry{}
		delete(a.s.Tabs, a.s.League)
		a.prev = nil
	case "show":
		if c.Key != "copies" && !slices.ContainsFunc(a.rd.tabs, func(t *Tab) bool { return t.ID == c.Key }) {
			return "Onglet inconnu"
		}
		a.s.Show = c.Key
	case "forget":
		delete(a.s.Tabs[a.s.League], c.Key)
		a.prev = nil
	case "read":
		a.s.NoRead = !c.On
		a.status, a.cur = "", nil
	case "filter":
		a.s.NoFilter = !c.On
	case "uniq":
		a.s.NoUniq = !c.On
	case "zeros":
		a.s.Zeros = c.On
	case "mode":
		a.s.Add = c.On
	case "mute":
		a.s.Mute = c.On
	case "contact":
		a.s.Contact = strings.Join(strings.Fields(c.Value), " ")
	case "league":
		if !slices.Contains(a.s.Leagues, c.Value) {
			return "Ligue inconnue"
		}
		a.s.League, a.undo, a.log = c.Value, nil, nil
		a.cur, a.prev = nil, nil
		a.setBook(nil)
		go a.refresh()
	case "update":
		go a.checkUpdate()
		return ""
	case "refresh": // le bouton : poe.ninja garde ses réponses 5 minutes
		go a.refreshOlder(5 * time.Minute)
		return ""
	default:
		return "Commande inconnue"
	}
	a.changed()
	return ""
}

func (a *App) handler(quit func()) http.Handler {
	mux := http.NewServeMux()
	js := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(bytes.Replace(page, []byte("__BUILD__"), []byte(build), 1))
	})
	mux.HandleFunc("GET /ping", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("poe2stash " + build)) })
	mux.HandleFunc("GET /state", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		s := a.state()
		a.mu.Unlock()
		js(w, s)
	})
	mux.HandleFunc("GET /pic/{tab}", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		b := a.picture(r.PathValue("tab"))
		a.mu.Unlock()
		if b == nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(b)
	})
	mux.HandleFunc("GET /names", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		n := []string{}
		if a.book != nil {
			for _, p := range a.book.Prices {
				n = append(n, p.Name)
			}
		}
		a.mu.Unlock()
		slices.Sort(n)
		js(w, n)
	})
	mux.HandleFunc("GET /lineage", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		l := lineage(a.book)
		a.mu.Unlock()
		type gem struct {
			Price
			Info json.RawMessage `json:"info,omitempty"`
		}
		out := []gem{}
		for _, p := range l {
			out = append(out, gem{p, lineageInfo[p.Name]})
		}
		js(w, out)
	})
	mux.HandleFunc("GET /gem/{id}", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		p := Price{}
		if a.book != nil {
			p = a.book.Prices[r.PathValue("id")]
		}
		a.mu.Unlock()
		if p.Type != "LineageSupportGems" || !strings.HasPrefix(p.Icon, stackHost) {
			http.NotFound(w, r)
			return
		}
		d, err := a.iconFile(p.Icon)
		if err != nil { // le navigateur essaie alors directement chez poe.ninja
			w.Header().Set("Cache-Control", "no-store")
			http.Redirect(w, r, p.Icon, http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "image/webp")
		w.Header().Set("Cache-Control", "max-age=86400")
		w.Write(d)
	})
	mux.HandleFunc("GET /events", func(w http.ResponseWriter, r *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok {
			return
		}
		ch := make(chan struct{}, 1)
		a.mu.Lock()
		a.subs[ch] = true
		a.mu.Unlock()
		defer func() {
			a.mu.Lock()
			delete(a.subs, ch)
			a.lastSeen = time.Now()
			a.mu.Unlock()
		}()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		fmt.Fprint(w, "data: x\n\n")
		f.Flush()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-ch:
				fmt.Fprint(w, "data: x\n\n")
			case <-time.After(20 * time.Second):
				fmt.Fprint(w, ": \n\n")
			}
			f.Flush()
		}
	})
	mux.HandleFunc("POST /cmd", func(w http.ResponseWriter, r *http.Request) {
		var c Cmd
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 10000)).Decode(&c) != nil {
			http.Error(w, "bad", 400)
			return
		}
		if c.Op == "quit" {
			js(w, map[string]string{"error": ""})
			go func() { time.Sleep(300 * time.Millisecond); quit() }()
			return
		}
		js(w, map[string]string{"error": a.do(c)})
	})
	// Seule cette page, sur ce PC, peut parler au programme.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != addr || r.Method == "POST" && r.Header.Get("X-App") != "1" {
			http.Error(w, "refusé", 403)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func main() {
	if v := os.Getenv("NINJA_URL"); v != "" {
		ninja = v
	}
	base := "http://" + addr + "/"
	ln, err := net.Listen("tcp", addr)
	quiet := slices.Contains(os.Args[1:], "--maj") // lancé par une mise à jour : la page est déjà ouverte
	if err != nil {
		c := http.Client{Timeout: 2 * time.Second}
		if r, e := c.Get(base + "ping"); e == nil && r.StatusCode == 200 {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 100))
			r.Body.Close()
			if string(b) == "poe2stash "+build {
				if quiet {
					return
				}
				openBrowser(base) // déjà lancé : on rouvre juste la page
				time.Sleep(time.Second)
				return
			}
			if strings.HasPrefix(string(b), "poe2stash") { // autre version : on prend sa place
				q, _ := http.NewRequest("POST", base+"cmd", strings.NewReader(`{"op":"quit"}`))
				q.Header.Set("X-App", "1")
				if r, e := c.Do(q); e == nil {
					r.Body.Close()
				}
				for i := 0; i < 50 && err != nil; i++ {
					time.Sleep(100 * time.Millisecond)
					ln, err = net.Listen("tcp", addr)
				}
			}
		}
		if err != nil {
			fatal("Impossible de démarrer : " + err.Error())
			return
		}
	}
	cfg, err := os.UserConfigDir()
	if err != nil {
		fatal(err.Error())
		return
	}
	a, err := newApp(filepath.Join(cfg, "PoE2StashValeur"))
	if err != nil {
		fatal(err.Error())
		return
	}
	go a.refresh()
	go func() {
		for range time.Tick(time.Minute) {
			playing := gameInFront()
			a.mu.Lock()
			if playing { // les prix en jeu servent même page fermée
				a.lastSeen = time.Now()
			}
			idle := len(a.subs) == 0 && time.Since(a.lastSeen) > time.Hour
			stale := a.book == nil || time.Since(a.book.At) > fresh
			a.mu.Unlock()
			if idle {
				os.Exit(0) // ni page ouverte ni partie depuis une heure
			}
			if stale && time.Now().Minute()%5 == 0 {
				a.refresh()
			}
		}
	}()
	go watchClipboard(a.onCopy)
	go a.watchScreen()
	go a.watchUniques()
	go a.watchBag()
	go a.watchStackIcons()
	go a.watchFavours()
	go a.watchFilter()
	if !quiet {
		openBrowser(base)
	}
	go a.watchUpdates()
	fatal((http.Serve(ln, a.handler(func() { os.Exit(0) }))).Error())
}
