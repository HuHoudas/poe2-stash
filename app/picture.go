package main

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"slices"
	"strings"
	"time"
)

// Zone du panneau montrée dans la page (échelle 1080).
const picX, picY, picW, picH = 4, 116, 638, 636

func (a *App) picFile(tab string) string {
	return strings.TrimSuffix(a.cache(a.s.League+"_"+tab), ".json") + ".jpg"
}

// L'image n'est remplacée que si aucune case n'est cachée et si le contenu a changé.
func (a *App) savePicture(r *TabResult, v *View) {
	t := a.s.Tabs[a.s.League][r.Tab.ID]
	if t == nil || v == nil {
		return
	}
	hash := fingerprint(r)
	if t.Pic != 0 && (t.Hidden > 0 || t.PicOf == hash) {
		return
	}
	m := image.NewRGBA(image.Rect(0, 0, picW, picH))
	for y := range picH {
		for x := range picW {
			sx, sy := x+picX+r.DX-viewX, y+picY+r.DY-viewY
			o := y*m.Stride + x*4
			m.Pix[o+3] = 255
			if sx >= 0 && sy >= 0 && sx < viewW && sy < viewH {
				copy(m.Pix[o:o+3], v.RGB[(sy*viewW+sx)*3:])
			}
		}
	}
	var b bytes.Buffer
	if jpeg.Encode(&b, m, &jpeg.Options{Quality: 95}) != nil || os.WriteFile(a.picFile(r.Tab.ID), b.Bytes(), 0o600) != nil {
		return
	}
	t.Pic, t.PicOf = time.Now().UnixMilli(), hash
	a.changed()
}

func fingerprint(r *TabResult) uint64 {
	h := uint64(14695981039346656037)
	mix := func(x uint64) { h = (h ^ x) * 1099511628211 }
	for _, s := range r.Slots {
		mix(uint64(s.State))
		mix(uint64(s.Qty))
		for i := 0; i < len(s.Sig); i += 9 {
			mix(uint64(s.Sig[i] >> 5))
		}
	}
	return h
}

type SlotView struct {
	Key   string  `json:"key,omitempty"` // copie : supprimable
	X     int     `json:"x"`
	Y     int     `json:"y"`
	W     int     `json:"w"`
	H     int     `json:"h"`
	Name  string  `json:"name"`
	Qty   int64   `json:"qty"`
	Div   float64 `json:"div"`
	State string  `json:"state"`
}

func (a *App) copies() []SlotView {
	out := []SlotView{}
	for k, e := range a.items() {
		v := SlotView{Key: k, W: 1, H: 1, Name: e.Name, Qty: e.Qty, State: "none"}
		if a.book != nil {
			if p, ok := a.book.Prices[a.resolve(k)]; ok {
				v.State, v.Div = "ok", p.Div
			}
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(x, y SlotView) int { return strings.Compare(x.Key, y.Key) })
	return out
}

func (a *App) showTab() map[string]any {
	id := a.s.Show
	if id == "copies" {
		if c := a.copies(); len(c) > 0 {
			return map[string]any{"id": id, "label": "Ctrl+C", "slots": c, "pic": 0, "w": picW, "h": picH}
		}
		id = ""
	}
	if id == "" {
		id = a.rd.tabs[0].ID
	}
	for _, t := range a.rd.tabs {
		if t.ID != id {
			continue
		}
		out := []SlotView{}
		tr := a.s.Tabs[a.s.League][id]
		for i, s := range t.Slots {
			v := SlotView{X: s.X - picX, Y: s.Y - picY, W: s.W, H: s.H, State: "none"}
			if tr == nil {
				continue
			}
			e, ok := tr.Slots[i]
			if !ok || e.Name == "" && e.Qty == 0 {
				continue
			}
			v.Name, v.Qty = e.Name, e.Qty
			if e.Name == "" {
				v.State = "unknown"
			} else if a.book != nil {
				if p, ok := a.book.Prices[a.resolve(norm(e.Name))]; ok {
					v.State, v.Div = "ok", p.Div
				}
			}
			out = append(out, v)
		}
		pic := int64(0)
		if tr != nil {
			pic = tr.Pic
		}
		return map[string]any{"id": id, "label": t.Label, "slots": out, "pic": pic, "w": picW, "h": picH}
	}
	return nil
}

func (a *App) picture(tab string) []byte {
	for _, t := range a.rd.tabs {
		if t.ID == tab {
			b, _ := os.ReadFile(a.picFile(tab))
			return b
		}
	}
	return nil
}
