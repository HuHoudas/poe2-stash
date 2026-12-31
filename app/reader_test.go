package main

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/png"
	"math"
	"os"
	"testing"
	"time"
)

type sample struct {
	Tab, File string
	OX, OY    int
	Want      map[string]int64 // "x,y" absolus -> quantité
}

// Rejoue de vraies captures (hors dépôt) dans un faux écran.
func screen(im image.Image, ox, oy, h int, gain float64) []byte {
	W, H := 1920*h/1080, h
	p := make([]byte, W*H*4)
	for y := range H {
		for x := range W {
			i := (y*W + x) * 4
			p[i], p[i+1], p[i+2] = byte(x*7^y*3), byte((x+y)*5), byte(y*11^x)
		}
	}
	b := im.Bounds()
	sc := float64(h) / 1080
	src := make([]byte, b.Dx()*b.Dy()*4)
	for y := range b.Dy() {
		for x := range b.Dx() {
			r, g, bl, _ := im.At(x, y).RGBA()
			i := (y*b.Dx() + x) * 4
			src[i], src[i+1], src[i+2] = byte(bl>>8), byte(g>>8), byte(r>>8)
		}
	}
	for y := range H {
		for x := range W {
			fx, fy := (float64(x)+.5)/sc-.5-float64(ox), (float64(y)+.5)/sc-.5-float64(oy)
			if fx < 0 || fy < 0 || fx > float64(b.Dx()-1) || fy > float64(b.Dy()-1) {
				continue
			}
			B, G, R := bilinear(src, b.Dx(), b.Dy(), fx, fy)
			i := (y*W + x) * 4
			q := func(f float64) byte { return byte(min(255, 255*math.Pow(f/255, gain)) + .5) }
			p[i], p[i+1], p[i+2] = q(B), q(G), q(R)
		}
	}
	return p
}
func cut(p []byte, h int) *View {
	W := 1920 * h / 1080
	y0, vw, vh := viewY*h/1080, viewW*h/1080, viewH*h/1080
	o := make([]byte, 0, vw*vh*4)
	for y := range vh {
		o = append(o, p[(y0+y)*W*4:((y0+y)*W+vw)*4]...)
	}
	return NewView(o, vw, vh, h)
}

func TestScreens(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("SAMPLES"))
	if err != nil {
		t.Skip("pas de captures")
	}
	var ss []sample
	json.Unmarshal(b, &ss)
	for _, m := range []struct {
		n      string
		h, sh  int
		gain   float64
		strict bool
	}{{"1080", 1080, 0, 1, true}, {"1080 décalé", 1080, 13, 1, true}, {"1080 clair", 1080, 0, .8, true}, {"1080 sombre", 1080, 0, 1.25, true}, {"1440", 1440, 0, 1, false}, {"2160", 2160, 0, 1, false}} {
		r, err := NewReader()
		if err != nil {
			t.Fatal(err)
		}
		bad, hid, tot := 0, 0, 0
		var dur time.Duration
		for _, s := range ss {
			f, _ := os.Open(s.File)
			im, _, err := image.Decode(f)
			if err != nil {
				t.Fatal(err)
			}
			v := cut(screen(im, s.OX+m.sh, s.OY-m.sh, m.h, m.gain), m.h)
			t0 := time.Now()
			res := r.Read(v)
			for i := 0; res == nil && i < 8; i++ {
				res = r.Read(v)
			}
			dur += time.Since(t0)
			if res == nil || res.Tab.ID != s.Tab {
				t.Errorf("%s: onglet %s non reconnu (%v)", m.n, s.Tab, res)
				continue
			}
			for i, sl := range res.Tab.Slots {
				want := s.Want[key(sl.X, sl.Y)]
				g := res.Slots[i]
				tot++
				if g.State == stHidden {
					hid++
					if m.strict {
						t.Logf("%s %s %s masquée (cadre %.2f)", m.n, s.Tab, sl.Name, r.ringScore(v, &sl, res.DX, res.DY))
					}
				} else if g.Qty != want {
					bad++
					t.Logf("%s %s %q : %d au lieu de %d", m.n, s.Tab, sl.Name, g.Qty, want)
				}
			}
		}
		t.Logf("%s : %d cases, %d fausses, %d masquées, %v par lecture", m.n, tot, bad, hid, dur/time.Duration(len(ss)))
		if bad > 0 && m.strict {
			t.Fail()
		}
	}
	// Infobulle noire par-dessus, stash fermé, et autre sous-onglet (cases déplacées).
	r, _ := NewReader()
	f, _ := os.Open(ss[0].File)
	im, _, _ := image.Decode(f)
	p := screen(im, ss[0].OX, ss[0].OY, 1080, 1)
	for y := 150; y < 330; y++ {
		for x := 200; x < 520; x++ {
			i := (y*1920 + x) * 4
			p[i], p[i+1], p[i+2] = 4, 4, 4
		}
	}
	res := r.Read(cut(p, 1080))
	if res == nil {
		t.Fatal("infobulle : onglet perdu")
	}
	hid := 0
	for i, sl := range res.Tab.Slots {
		if g := res.Slots[i]; g.State == stHidden {
			hid++
		} else if g.Qty != ss[0].Want[key(sl.X, sl.Y)] {
			t.Errorf("infobulle %s : %d", sl.Name, g.Qty)
		}
	}
	t.Logf("infobulle : %d masquées", hid)
	if r.Read(cut(make([]byte, 1920*1080*4), 1080)) != nil || r.Read(cut(screen(image.NewGray(image.Rect(0, 0, 1, 1)), 0, 0, 1080, 1), 1080)) != nil {
		t.Error("stash fermé reconnu à tort")
	}
	// Plus mauvais score de cadre sur de vraies cases visibles.
	for _, s := range ss {
		r, _ := NewReader()
		f, _ := os.Open(s.File)
		im, _, _ := image.Decode(f)
		v := cut(screen(im, s.OX, s.OY, 1440, 1), 1440)
		res := r.Read(v)
		w := 1.0
		for i := range res.Tab.Slots {
			w = min(w, r.ringScore(v, &res.Tab.Slots[i], res.DX, res.DY))
		}
		o := ""
		for _, q := range r.tabs {
			if q != res.Tab {
				if m := q.match(v, res.DX, res.DY, 1); m > .3 {
					o += fmt.Sprintf(" %s %.2f", q.ID, m)
				}
			}
		}
		t.Logf("%s : décor %.2f, pire cadre %.2f, autres onglets :%s", s.Tab, res.Tab.match(v, res.DX, res.DY, 1), w, o)
	}
}
func key(x, y int) string { b, _ := json.Marshal([]int{x, y}); return string(b) }
