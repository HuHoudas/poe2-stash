package main

import (
	"encoding/json"
	"image"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestFavours(t *testing.T) {
	dir := os.Getenv("PILES")
	b, err := os.ReadFile(dir + "/liste.json")
	if err != nil {
		t.Skip("pas d'icônes")
	}
	open := func(p string) image.Image {
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		im, _, err := image.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return im
	}
	var l []struct {
		File  string
		Names []string
	}
	json.Unmarshal(b, &l)
	var st []*StackIcon
	for _, e := range l {
		if ic := NewStackIcon(open(e.File)); ic != nil {
			for i, n := range e.Names {
				ic.Items = append(ic.Items, Price{Name: n, Div: 1 + float64(i)})
			}
			st = append(st, ic)
		}
	}
	rd, _ := NewReader()
	// 1. Cases du stash dont le nom et la quantité sont connus.
	var cs []struct {
		Img, Name string
		X, Y      int
		Qty       int64
	}
	b, _ = os.ReadFile(dir + "/cases.json")
	json.Unmarshal(b, &cs)
	type pic struct{ v, blur *BagView }
	pics := map[string]pic{}
	good, none, unsure := 0, 0, 0
	for _, c := range cs {
		p, ok := pics[c.Img]
		if !ok {
			im := open("/tmp/w/" + c.Img + ".png")
			w, h := im.Bounds().Dx(), im.Bounds().Dy()
			v := &BagView{w, h, make([]uint8, w*h*3)}
			for y := range h {
				for x := range w {
					r, g, b, _ := im.At(x, y).RGBA()
					i := (y*w + x) * 3
					v.RGB[i], v.RGB[i+1], v.RGB[i+2] = uint8(r>>8), uint8(g>>8), uint8(b>>8)
				}
			}
			p = pic{v, v.blurred()}
			pics[c.Img] = p
		}
		mv := &View{W: p.v.W, H: p.v.H, Min: make([]uint8, p.v.W*p.v.H)}
		for i := range mv.Min {
			mv.Min[i] = min(p.v.RGB[i*3], p.v.RGB[i*3+1], p.v.RGB[i*3+2])
		}
		s, n := rd.number(mv, c.X, c.Y)
		if s != stOK || n != c.Qty {
			t.Errorf("%s : nombre %d", c.Name, n)
		}
		h := findStack(p.blur, float64(c.X)+28, float64(c.Y)+28, st)
		if len(h) == 0 {
			none++
			t.Logf("non reconnu : %s", c.Name)
			continue
		}
		ps := pickTier(h[0].ic.Items, orbTier(mv, c.X, c.Y))
		am := len(h) > 1 && h[1].res < h[0].res*1.4
		is := func(ps []Price) bool { return slices.ContainsFunc(ps, func(p Price) bool { return p.Name == c.Name }) }
		switch {
		case is(ps) && len(ps) == 1 && !am:
			good++
		case is(ps) || am && is(h[1].ic.Items):
			unsure++
			t.Logf("hésite : %s %v", c.Name, len(ps))
		default:
			t.Errorf("faux : %s -> %s (%.2f, %.4f)", c.Name, ps[0].Name, h[0].score, h[0].res)
		}
	}
	t.Logf("piles : %d bonnes, %d hésitations, %d non reconnues sur %d", good, unsure, none, len(cs))

	// 2. Vraie fenêtre Favours, à plusieurs endroits et résolutions.
	ic := bagIcons(t, os.Getenv("ICONES"), true)
	book := &UniqBook{Items: map[string]*Uniq{}}
	for _, i := range ic {
		book.Items[i.Key] = &Uniq{Key: i.Key, Name: i.Key, Min: 2, Max: 2}
	}
	fav := open(os.Getenv("FAVOURS"))
	for _, m := range []struct{ h, ox, oy int }{{1080, 165, 100}, {1080, 481, 60}, {1440, 165, 100}} {
		p := screen(fav, m.ox, m.oy, m.h, 1)
		W := 1920 * m.h / 1080
		f, err := NewFavoursReader(rd)
		if err != nil {
			t.Fatal(err)
		}
		t0 := time.Now()
		gx, gy, ok := f.find(resampleFast(p, W, m.h, m.h, 1920, 1080), 1920, 1080)
		t.Logf("%d : fenêtre %v à %d,%d (attendu %d,%d) en %v", m.h, ok, gx, gy, 163+m.ox, 170+m.oy, time.Since(t0))
		if !ok {
			t.Error("fenêtre non trouvée")
			continue
		}
		k := func(v int) int { return v * m.h / 1080 }
		o := []byte{}
		for y := k(gy - favTop); y < k(gy-favTop)+k(favH); y++ {
			o = append(o, p[(y*W+k(gx-favLeft))*4:(y*W+k(gx-favLeft)+k(favW))*4]...)
		}
		v := &BagView{favW, favH, resample(o, k(favW), k(favH), m.h, favW, favH)}
		var tags []Tag
		for range 5 {
			tags, ok = f.Read(v, ic, book, st)
		}
		var got []string
		for _, g := range tags {
			got = append(got, g.Name)
		}
		t.Log(ok, got)
		for _, w := range []string{"The Three Dragons", "Pariah's Embrace", "Hoghunt", "Omen of Refreshment", "Omen of Sinistral Exaltation"} {
			if !strings.Contains(strings.Join(got, "|"), w) {
				t.Error("manque ", w)
			}
		}
	}
	// 3. Pas de fausse détection sur les autres écrans.
	f, _ := NewFavoursReader(rd)
	for _, q := range []string{os.Getenv("SAC_PLEIN"), "/mnt/user-data/uploads/eb0b7a15-image.png", "/tmp/w/15019760.png"} {
		if _, _, ok := f.find(resampleFast(screen(open(q), 0, 10, 1080, 1), 1920, 1080, 1080, 1920, 1080), 1920, 1080); ok {
			t.Error("fausse fenêtre Favours sur ", q)
		}
	}
}
