package main

import (
	"fmt"
	"runtime"
	"time"
)

// Capture : nil si le jeu n'est pas au premier plan.
type Shot struct {
	BGRA       []byte
	W, H, Full int // Full : hauteur de la zone de jeu
	X, Y       int // position à l'écran
}

func (a *App) setStatus(s string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.status != s {
		a.status = s
		a.notify()
	}
}

func (a *App) watchScreen() {
	runtime.LockOSThread()
	defer func() {
		if e := recover(); e != nil {
			a.setStatus(fmt.Sprint("Lecture d'écran arrêtée : ", e))
		}
	}()
	for {
		time.Sleep(350 * time.Millisecond)
		a.mu.Lock()
		off := a.s.NoRead || a.s.League == ""
		a.mu.Unlock()
		if off {
			a.setStatus("Lecture d'écran désactivée")
			continue
		}
		if !gameInFront() { // aucune capture tant que PoE 2 n'est pas devant
			a.mu.Lock()
			a.cur, a.prev = nil, nil
			a.mu.Unlock()
			a.setStatus("En attente : PoE 2 n'est pas au premier plan")
			continue
		}
		s := grab()
		if s == nil {
			a.setStatus("Capture impossible")
			continue
		}
		v := NewView(s.BGRA, s.W, s.H, s.Full)
		if v.Black() {
			a.setStatus("L'image du jeu est noire : passe PoE 2 en « fenêtré plein écran »")
			continue
		}
		a.onRead(a.rd.Read(v), v)
	}
}

func sameRead(x, y *TabResult) bool {
	if x == nil || y == nil || x.Tab != y.Tab {
		return false
	}
	for i := range x.Slots {
		if x.Slots[i].State != y.Slots[i].State || x.Slots[i].Qty != y.Slots[i].Qty {
			return false
		}
	}
	return true
}

func (a *App) slotName(t *Tab, i int, sig []byte) string {
	if n := a.s.Names[fmt.Sprintf("%s:%d", t.ID, i)]; n != "" {
		return n
	}
	if n := t.Slots[i].Name; n != "" {
		return n
	}
	best, name := .93, ""
	for _, ic := range a.s.Icons {
		if c := sameIcon(ic.Sig, sig); c > best {
			best, name = c, ic.Name
		}
	}
	return name
}

func (a *App) onRead(r *TabResult, v *View) {
	a.mu.Lock()
	defer a.mu.Unlock()
	st := "Stash fermé, ou onglet non pris en charge"
	if r != nil {
		st = "Onglet lu : " + r.Tab.Label
	}
	if a.status != st {
		a.status = st
		a.notify()
	}
	// Deux lectures identiques de suite avant d'enregistrer.
	ok := sameRead(a.prev, r)
	a.prev = r
	if r == nil {
		a.cur = nil
		return
	}
	opened := a.cur == nil || a.cur.Tab != r.Tab
	if opened {
		a.opened = true
	}
	if opened && a.s.Show != r.Tab.ID { // la page suit l'onglet ouvert en jeu
		a.s.Show = r.Tab.ID
		a.notify()
	}
	a.cur, a.curAt = r, time.Now()
	if ok {
		// Le stash est relu : les Ctrl+C d'avant compteraient en double.
		if moved := a.commit(r); moved || a.opened {
			a.opened = false
			if len(a.items()) > 0 {
				delete(a.s.Items, a.s.League)
				a.undo = nil
				a.changed()
			}
		}
		a.savePicture(r, v)
	}
}

// commit enregistre l'onglet ; moved : une quantité a changé.
func (a *App) commit(r *TabResult) (moved bool) {
	l := a.s.League
	if a.s.Tabs[l] == nil {
		a.s.Tabs[l] = map[string]*TabRead{}
	}
	t := a.s.Tabs[l][r.Tab.ID]
	diff := t == nil
	if diff {
		t = &TabRead{Slots: map[int]Entry{}}
		a.s.Tabs[l][r.Tab.ID] = t
	}
	hidden := 0
	for i, s := range r.Slots {
		if s.State == stHidden {
			hidden++
			continue
		}
		e := Entry{Qty: s.Qty}
		if s.State == stOK || r.Tab.Slots[i].Name != "" {
			e.Name = a.slotName(r.Tab, i, s.Sig)
		}
		if t.Slots[i] != e {
			moved = moved || t.Slots[i].Qty != e.Qty
			t.Slots[i], diff = e, true
		}
	}
	if hidden != t.Hidden {
		t.Hidden, diff = hidden, true
	}
	if diff || time.Since(t.At) > time.Minute {
		t.At = time.Now()
		a.changed()
	}
	return
}

// Ctrl+C sur une case d'un onglet déjà lu : sert à nommer la case, pas à ajouter.
func (a *App) copyOnScreen(c Copied, key string) bool {
	if a.cur == nil || time.Since(a.curAt) > 3*time.Second {
		return false
	}
	x, y, ok := cursor()
	if !ok {
		return false
	}
	for i, s := range a.cur.Tab.Slots {
		sx, sy := s.X+a.cur.DX, s.Y+a.cur.DY
		if x < sx || y < sy || x >= sx+s.W || y >= sy+s.H {
			continue
		}
		r := a.cur.Slots[i]
		old := a.slotName(a.cur.Tab, i, r.Sig)
		id := a.resolve(key)
		switch {
		case s.Name == "" && old != c.Name && r.Sig != nil:
			a.s.Icons = append([]Icon{{c.Name, r.Sig}}, a.s.Icons...)
		case s.Name != "" && id != "" && id != "-" && id != a.resolve(norm(old)):
			a.s.Names[fmt.Sprintf("%s:%d", a.cur.Tab.ID, i)] = c.Name // corrige la grille
		}
		a.log = append([]string{fmt.Sprintf("%s : reconnu dans %s", c.Name, a.cur.Tab.Label)}, a.log...)
		a.log = a.log[:min(len(a.log), 6)]
		if !a.s.Mute {
			go beep(true)
		}
		a.commit(a.cur)
		a.changed()
		return true
	}
	return false
}
