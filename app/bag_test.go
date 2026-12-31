package main

import (
	"encoding/json"
	"image"
	"os"
	"testing"
	"time"
)

func bagIcons(t testing.TB, dir string, uniq bool) (ic []*BagIcon) {
	b, err := os.ReadFile(dir + "/liste.json")
	if err != nil {
		t.Skip("pas d'icônes")
	}
	var l []struct {
		File, Name string
		W, H       int
		Uniq       bool
	}
	json.Unmarshal(b, &l)
	for _, e := range l {
		if uniq && !e.Uniq {
			continue
		}
		f, _ := os.Open(dir + "/" + e.File)
		im, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if i := NewBagIcon(e.Name, im, e.W, e.H); i != nil {
			ic = append(ic, i)
		}
	}
	return
}

func bagShot(im image.Image, ox, oy, h int) *BagView {
	p := screen(im, ox, oy, h, 1)
	W := 1920 * h / 1080
	vw, vh, y0 := bagW*h/1080, bagH*h/1080, bagTop*h/1080
	o := make([]byte, 0, vw*vh*4)
	for y := range vh {
		o = append(o, p[((y0+y)*W+W-vw)*4:(y0+y+1)*W*4]...)
	}
	return NewBagView(o, vw, vh, h)
}

func TestBag(t *testing.T) {
	dir := os.Getenv("ICONES")
	ic := bagIcons(t, dir, true)
	open := func(p string) image.Image {
		f, err := os.Open(p)
		if err != nil {
			t.Skip(err)
		}
		im, _, _ := image.Decode(f)
		return im
	}
	full, empty := open(os.Getenv("SAC_PLEIN")), open(os.Getenv("SAC_VIDE"))
	for _, h := range []int{1080, 1440, 2160} {
		r, err := NewBagReader()
		if err != nil {
			t.Fatal(err)
		}
		t0 := time.Now()
		if f, ok := r.Read(bagShot(full, 1920-693, 530, h), ic); !ok {
			t.Error(h, "sac non trouvé")
		} else {
			t.Logf("%d : grille %d,%d, %d icônes, %v", h, r.x, r.y, len(ic), time.Since(t0))
			for _, q := range f {
				t.Logf("   case %d,%d  %-22s %.3f", q.X, q.Y, q.Icon.Key, q.Score)
			}
			for _, q := range r.all[:min(9, len(r.all))] {
				t.Logf("      candidat %d,%d  %-22s %.3f", q.X, q.Y, q.Icon.Key, q.Score)
			}
		}
		if f, ok := r.Read(bagShot(empty, 1920-681, 552, h), ic); !ok || len(f) != 0 {
			t.Error(h, "sac vide :", ok, f)
		}
		if _, ok := r.Read(bagShot(image.NewGray(image.Rect(0, 0, 1, 1)), 0, 0, h), ic); ok {
			t.Error(h, "sac vu alors qu'il est fermé")
		}
	}
}

// Sacs fabriqués : tous les uniques, et des objets de base comme pièges.
func TestManyBags(t *testing.T) {
	b, err := os.ReadFile(os.Getenv("SACS") + "/liste.json")
	if err != nil {
		t.Skip("pas de sacs")
	}
	ic := bagIcons(t, os.Getenv("ICONES"), true)
	var ss []struct {
		File  string
		Items []struct {
			X, Y, W, H int
			Name       string
			Uniq       bool
		}
	}
	json.Unmarshal(b, &ss)
	nu, good, wrong, miss, fp, nb := 0, 0, 0, 0, 0, 0
	for _, s := range ss {
		f, _ := os.Open(s.File)
		im, _, _ := image.Decode(f)
		f.Close()
		r, _ := NewBagReader()
		fs, ok := r.Read(bagShot(im, 1920-681, 552, 1080), ic)
		if !ok {
			t.Error("sac non trouvé", s.File)
			continue
		}
		at := map[[2]int]Found{}
		for _, q := range fs {
			at[[2]int{q.X, q.Y}] = q
		}
		for _, it := range s.Items {
			q, hit := at[[2]int{it.X, it.Y}]
			delete(at, [2]int{it.X, it.Y})
			if it.Uniq {
				nu++
				switch {
				case !hit:
					miss++
					t.Logf("raté  %s", it.Name)
				case q.Icon.Key != it.Name:
					wrong++
					t.Logf("faux  %s -> %s %.3f", it.Name, q.Icon.Key, q.Score)
				default:
					good++
				}
			} else {
				nb++
				if hit {
					fp++
					t.Logf("piège %s -> %s %.3f", it.Name, q.Icon.Key, q.Score)
				}
			}
		}
		for _, q := range at {
			fp++
			t.Logf("fantôme %s %.3f", q.Icon.Key, q.Score)
		}
	}
	t.Logf("uniques : %d bons, %d ratés, %d faux sur %d ; pièges : %d sur %d", good, miss, wrong, nu, fp, nb)
}
