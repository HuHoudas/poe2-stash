package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/draw"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"poe2stash/internal/webp"
)

// Fenêtre « Favours » des Ritual : grille de 12 x 10, uniques et objets empilables (omens, currency...).

const (
	favTop, favLeft = 140, 10 // place de la grille dans la zone lue une fois la fenêtre trouvée
	favW, favH      = 652, 680
)

// StackIcon : dessin d'un objet empilable, tel que poe.ninja le fournit (108 x 108).
type StackIcon struct {
	Items []Price // plusieurs si Greater / Perfect partagent le dessin
	forms []stackForm
}
type stackForm struct {
	w, h int
	pts  []int16
	v    []float32
}

func NewStackIcon(im image.Image) *StackIcon {
	src := image.NewNRGBA(image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy()))
	draw.Draw(src, src.Bounds(), im, im.Bounds().Min, draw.Src)
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	if sw < 60 || sh < 60 || sw > 120 || sh > 120 {
		return nil
	}
	ic := &StackIcon{}
	for _, k := range []float64{.48, .4953} { // un peu plus petit quand l'objet a un nombre
		f := stackForm{w: int(math.Round(float64(sw) * k)), h: int(math.Round(float64(sh) * k))}
		col := make([]float64, f.w*f.h*3)
		op := make([]float64, f.w*f.h)
		for y := range f.h {
			for x := range f.w {
				var s [4]float64
				for j := range 3 {
					for i := range 3 {
						c := sampleNRGBA(src, (float64(x)+(float64(i)+.5)/3)*float64(sw)/float64(f.w)-.5, (float64(y)+(float64(j)+.5)/3)*float64(sh)/float64(f.h)-.5)
						for q := range 3 {
							s[q] += c[q] * c[3]
						}
						s[3] += c[3]
					}
				}
				op[y*f.w+x] = s[3] / 9
				for q := range 3 {
					if s[3] > 0 {
						col[(y*f.w+x)*3+q] = s[q] / s[3]
					}
				}
			}
		}
		for y := range f.h {
			for x := range f.w {
				if op[y*f.w+x] < .86 || y < 22 && x < 28 { // le coin porte le nombre
					continue
				}
				f.pts = append(f.pts, int16(x), int16(y))
				for q := range 3 { // même flou que sur l'écran
					s, n := 0., 0.
					for j := max(0, y-1); j <= min(f.h-1, y+1); j++ {
						for i := max(0, x-1); i <= min(f.w-1, x+1); i++ {
							s += col[(j*f.w+i)*3+q]
							n++
						}
					}
					f.v = append(f.v, float32(s/n))
				}
			}
		}
		if len(f.v) < 180 {
			return nil
		}
		ic.forms = append(ic.forms, f)
	}
	return ic
}

// blurred : flou 3 x 3, pour tolérer les petits écarts de rendu.
func (v *BagView) blurred() *BagView {
	o := &BagView{v.W, v.H, slices.Clone(v.RGB)}
	for y := 1; y < v.H-1; y++ {
		for x := 1; x < v.W-1; x++ {
			for q := range 3 {
				s := 0
				for j := -1; j <= 1; j++ {
					p := ((y+j)*v.W + x) * 3
					s += int(v.RGB[p-3+q]) + int(v.RGB[p+q]) + int(v.RGB[p+3+q])
				}
				o.RGB[(y*v.W+x)*3+q] = uint8(s / 9)
			}
		}
	}
	return o
}

// score : ressemblance (forme et couleurs), puis écart de couleur pour départager.
func (f *stackForm) score(v *BagView, x0, y0 int) (float64, float64) {
	if x0 < 0 || y0 < 0 || x0+f.w > v.W || y0+f.h > v.H {
		return 0, 9
	}
	var c [3]corr
	n := len(f.v) / 3
	for i := range n {
		p := ((y0+int(f.pts[i*2+1]))*v.W + x0 + int(f.pts[i*2])) * 3
		for q := range 3 {
			c[q].add(float64(v.RGB[p+q]), float64(f.v[i*3+q]))
		}
	}
	var t corr
	var ab, aa, bb float64
	for q := range 3 {
		t.n += c[q].n
		t.a += c[q].a
		t.b += c[q].b
		t.aa += c[q].aa
		t.bb += c[q].bb
		t.ab += c[q].ab
		ab += c[q].ab - c[q].a*c[q].b/c[q].n
		aa += c[q].aa - c[q].a*c[q].a/c[q].n
		bb += c[q].bb - c[q].b*c[q].b/c[q].n
	}
	if aa < 1 || bb < 1 {
		return 0, 9
	}
	return (t.val() + ab/math.Sqrt(aa*bb)) / 2, 1 - t.ab*t.ab/(t.aa*t.bb)
}

type stackHit struct {
	ic         *StackIcon
	score, res float64
}

func findStack(blur *BagView, cx, cy float64, icons []*StackIcon) (hits []stackHit) {
	for _, ic := range icons {
		b := stackHit{ic, 0, 9}
		for i := range ic.forms {
			f := &ic.forms[i]
			x, y := int(math.Round(cx-float64(f.w)/2)), int(math.Round(cy-float64(f.h)/2))
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					if s, r := f.score(blur, x+dx, y+dy); s > b.score {
						b.score, b.res = s, r
					}
				}
			}
		}
		if b.score > .7 {
			hits = append(hits, b)
		}
	}
	if len(hits) == 0 {
		return nil
	}
	top := slices.MaxFunc(hits, func(a, b stackHit) int { return cmpF(a.score, b.score) }).score
	hits = slices.DeleteFunc(hits, func(h stackHit) bool { return h.score < top-.05 })
	slices.SortFunc(hits, func(a, b stackHit) int { return cmpF(a.res, b.res) })
	if hits[0].score < .8 || hits[0].res > .06 {
		return nil
	}
	return hits
}

func cmpF(a, b float64) int {
	if a < b {
		return -1
	} else if a > b {
		return 1
	}
	return 0
}

// orbTier lit les barres II (Greater) ou III (Perfect) en bas à droite de l'icône.
func orbTier(v *View, x, y int) int {
	var n [4]int
	for r := y + 28; r < y+54; r++ {
		runs, on := 0, false
		for c := x + 28; c < x+53; c++ {
			w := c >= 0 && r >= 0 && c < v.W && r < v.H && v.Min[r*v.W+c] > 200
			if w && !on {
				runs++
			}
			on = w
		}
		if runs < 4 {
			n[runs]++
		}
	}
	switch {
	case n[3] >= 6:
		return 3
	case n[2] >= 6:
		return 2
	}
	return 1
}

func pickTier(ps []Price, tier int) []Price {
	want := map[int]string{2: "Greater ", 3: "Perfect "}[tier]
	var out []Price
	for _, p := range ps {
		tiered := strings.HasPrefix(p.Name, "Greater ") || strings.HasPrefix(p.Name, "Perfect ")
		if tier > 1 && strings.HasPrefix(p.Name, want) || tier == 1 && !tiered {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return ps
	}
	return out
}

type FavoursReader struct {
	feat [][4]float64 // x, y, valeur, groupe
	grid *BagReader
	rd   *Reader // chiffres
	seen map[uint64][]Tag
}

func NewFavoursReader(rd *Reader) (*FavoursReader, error) {
	b, err := assets.ReadFile("assets/favours.bin.gz")
	if err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	var n uint32
	if err = binary.Read(z, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	p := make([][4]uint16, n)
	if err = binary.Read(z, binary.LittleEndian, p); err != nil {
		return nil, err
	}
	f := &FavoursReader{rd: rd, seen: map[uint64][]Tag{}, grid: &BagReader{cols: gridX, rows: 10, x: favLeft, y: favTop, seen: map[uint64][]Found{}, settle: true}}
	for _, q := range p {
		f.feat = append(f.feat, [4]float64{float64(q[0]) - 400, float64(q[1]) - 400, float64(q[2]) / 16, float64(q[3])})
	}
	return f, nil
}

func integral(rgb []uint8, w, h int) []uint32 {
	s := make([]uint32, (w+1)*(h+1))
	for y := range h {
		row := uint32(0)
		for x := range w {
			i := (y*w + x) * 3
			row += (uint32(rgb[i]) + uint32(rgb[i+1]) + uint32(rgb[i+2])) / 3
			s[(y+1)*(w+1)+x+1] = s[y*(w+1)+x+1] + row
		}
	}
	return s
}

// match : titre et haut du cadre, chacun doit ressembler.
func (f *FavoursReader) match(sum []uint32, w, h, gx, gy, step int) float64 {
	var c [2]corr
	for i := 0; i < len(f.feat); i += step {
		q := &f.feat[i]
		x, y := gx+int(q[0]), gy+int(q[1])
		if x < 0 || y < 0 || x+4 > w || y+4 > h {
			return 0
		}
		s := sum[(y+4)*(w+1)+x+4] - sum[y*(w+1)+x+4] - sum[(y+4)*(w+1)+x] + sum[y*(w+1)+x]
		c[int(q[3])].add(q[2], float64(s)/16)
	}
	return min(c[0].val(), c[1].val())
}

// find cherche la fenêtre dans tout l'écran ; renvoie le coin de la grille.
func (f *FavoursReader) find(rgb []uint8, w, h int) (int, int, bool) {
	sum := integral(rgb, w, h)
	best, bx, by := 0., 0, 0
	for gy := 140; gy <= h-560; gy += 2 {
		for gx := 20; gx <= w-650; gx += 2 {
			if s := f.match(sum, w, h, gx, gy, 13); s > best {
				best, bx, by = s, gx, gy
			}
		}
	}
	if best < .5 {
		return 0, 0, false
	}
	cx, cy := bx, by
	best = 0
	for y := cy - 3; y <= cy+3; y++ {
		for x := cx - 3; x <= cx+3; x++ {
			if s := f.match(sum, w, h, x, y, 1); s > best {
				best, bx, by = s, x, y
			}
		}
	}
	return bx, by, best >= .75
}

// Read lit une zone favW x favH déjà centrée sur la fenêtre. ok=false si elle est fermée.
func (f *FavoursReader) Read(v *BagView, icons []*BagIcon, book *UniqBook, stacks []*StackIcon) (tags []Tag, ok bool) {
	sum := integral(v.RGB, v.W, v.H)
	if f.match(sum, v.W, v.H, favLeft, favTop, 1) < .7 {
		return nil, false
	}
	found := f.grid.items(v, icons)
	if f.grid.wait {
		return nil, true
	}
	key := f.grid.hash ^ uint64(len(stacks))<<32 ^ uint64(book.At.Unix())
	if t, ok := f.seen[key]; ok {
		return t, true
	}
	occ := f.grid.occ
	for _, q := range found {
		for y := q.Y; y < q.Y+q.Icon.H; y++ {
			for x := q.X; x < q.X+q.Icon.W; x++ {
				occ[y][x] = false
			}
		}
		if u := book.Items[q.Icon.Key]; u != nil {
			tags = append(tags, uniqTag(q, u))
		}
	}
	blur := v.blurred()
	mv := &View{W: v.W, H: v.H, Min: make([]uint8, v.W*v.H)}
	for i := range mv.Min {
		mv.Min[i] = min(v.RGB[i*3], v.RGB[i*3+1], v.RGB[i*3+2])
	}
	for gy := range f.grid.rows {
		for gx := range f.grid.cols {
			if !occ[gy][gx] {
				continue
			}
			x, y := f.grid.cell(float64(gx), float64(gy))
			st, n := f.rd.number(mv, x-1, y-2) // un objet empilable porte toujours un nombre
			if st != stOK {
				continue
			}
			hits := findStack(blur, float64(x)+cellPx/2, float64(y)+cellPx/2, stacks)
			if len(hits) == 0 {
				continue
			}
			ps := pickTier(hits[0].ic.Items, orbTier(mv, x, y))
			t := Tag{X: gx, Y: gy, W: 1, H: 1}
			if len(hits) > 1 && hits[1].res < hits[0].res*1.4 { // deux dessins presque identiques
				ps = append(slices.Clone(ps), hits[1].ic.Items...)
				t.Unsure = true
			}
			t.Min, t.Max = math.Inf(1), 0
			var names []string
			for _, p := range ps {
				names = append(names, p.Name)
				t.Min, t.Max = min(t.Min, p.Div*float64(n)), max(t.Max, p.Div*float64(n))
			}
			t.Name = strings.Join(names, " ou ")
			if n > 1 {
				t.Name = fmt.Sprintf("%d × %s", n, t.Name)
			}
			tags = append(tags, t)
		}
	}
	slices.SortStableFunc(tags, func(a, b Tag) int { return cmpF(b.Max, a.Max) }) // le plus cher en premier
	if len(f.seen) > 20 {
		clear(f.seen)
	}
	f.seen[key] = tags
	return tags, true
}

func (a *App) watchFavours() {
	defer func() {
		if e := recover(); e != nil {
			a.setUniqMsg(fmt.Sprint("Lecture des Favours arrêtée : ", e))
		}
	}()
	r, err := NewFavoursReader(a.rd)
	if err != nil {
		a.setUniqMsg(err.Error())
		return
	}
	var ov *overlay
	shown := ""
	gx, gy, known, tick := 0, 0, false, 0
	hide := func() {
		if shown != "" {
			ov.hide()
			shown = ""
		}
	}
	for ; ; time.Sleep(300 * time.Millisecond) {
		a.mu.Lock()
		off, icons, book, stacks := a.s.NoUniq, a.icons, a.uniq, a.stacks
		a.mu.Unlock()
		if off || len(icons) == 0 || book == nil || !gameInFront() {
			hide()
			continue
		}
		var tags []Tag
		ok := false
		var s *Shot
		if known {
			if s = grabRef(gx-favLeft, gy-favTop, favW, favH); s != nil {
				v := &BagView{favW, favH, resample(s.BGRA, s.W, s.H, s.Full, favW, favH)}
				tags, ok = r.Read(v, icons, book, stacks)
			}
		}
		if !ok {
			hide()
			if tick++; tick%4 != 0 {
				continue
			}
			if s = grabRef(0, 0, 5000, 1080); s == nil {
				continue
			}
			w := min(s.W*1080/s.Full, 3900)
			gx, gy, known = r.find(resampleFast(s.BGRA, s.W, s.H, s.Full, w, 1080), w, 1080)
			known = known && gx >= favLeft && gy >= favTop
			continue
		}
		if len(tags) == 0 {
			hide()
			continue
		}
		id := fmt.Sprint(s.X, s.Y, s.Full, book.At.Unix(), tags)
		if id == shown {
			continue
		}
		if ov == nil {
			ov = newOverlay()
		}
		m, x, y := drawOverlay(tags, "Favours", 10, true, favLeft, favTop, float64(s.Full)/1080, ov.tags)
		ov.show(m, s.X+x, s.Y+y)
		shown = id
	}
}

// resampleFast : un seul point par pixel, assez pour chercher la fenêtre.
func resampleFast(bgra []byte, srcW, srcH, h, W, H int) []uint8 {
	out := make([]uint8, W*H*3)
	for y := range H {
		sy := min(y*h/1080, srcH-1)
		for x := range W {
			p := (sy*srcW + min(x*h/1080, srcW-1)) * 4
			i := (y*W + x) * 3
			out[i], out[i+1], out[i+2] = bgra[p+2], bgra[p+1], bgra[p]
		}
	}
	return out
}

var stackHost = "https://assets.poe.ninja/"

// Icônes des objets empilables : prises une fois chez poe.ninja, gardées sur ce PC.
func (a *App) watchStackIcons() {
	loaded := map[string]*StackIcon{}
	dir := filepath.Join(a.dir, "icones")
	var last *Book
	var retry time.Time
	for ; ; time.Sleep(5 * time.Second) {
		a.mu.Lock()
		off, b := a.s.NoUniq, a.book
		a.mu.Unlock()
		if off || b == nil || b == last && (retry.IsZero() || time.Now().Before(retry)) {
			continue
		}
		last, retry = b, time.Time{}
		os.MkdirAll(dir, 0o700)
		group := map[string][]Price{}
		for _, p := range b.Prices {
			if strings.HasPrefix(p.Icon, stackHost) && p.Type != "UncutGems" && p.Type != "LineageSupportGems" {
				group[p.Icon] = append(group[p.Icon], p)
			}
		}
		failed := 0
		var out []*StackIcon
		for u, ps := range group {
			ic := loaded[u]
			if ic == nil && failed < 10 {
				h := sha256.Sum256([]byte(u))
				file := filepath.Join(dir, hex.EncodeToString(h[:12])+".webp")
				d, err := os.ReadFile(file)
				if err != nil {
					if d, err = download(u, 1<<20, ""); err == nil {
						time.Sleep(120 * time.Millisecond)
					}
				}
				if err == nil {
					var c image.Config
					if c, err = webp.DecodeConfig(bytes.NewReader(d)); err == nil && c.Width <= 400 && c.Height <= 800 {
						var im image.Image
						if im, err = webp.Decode(bytes.NewReader(d)); err == nil {
							os.WriteFile(file, d, 0o600)
							if ic = NewStackIcon(im); ic == nil {
								ic = &StackIcon{} // format inattendu : ignoré
							}
							loaded[u] = ic
						}
					}
				}
				if err != nil {
					failed++
				}
			}
			if ic != nil && len(ic.forms) > 0 {
				out = append(out, &StackIcon{ps, ic.forms})
			}
		}
		if failed > 0 {
			retry = time.Now().Add(5 * time.Minute)
		}
		slices.SortFunc(out, func(x, y *StackIcon) int { return strings.Compare(x.Items[0].Icon, y.Items[0].Icon) })
		a.mu.Lock()
		a.stacks = out
		a.mu.Unlock()
	}
}

var iconSlots = make(chan struct{}, 3) // téléchargements en même temps, au plus

// iconFile rend une icône de poe.ninja, téléchargée une seule fois puis gardée sur le PC.
func (a *App) iconFile(u string) ([]byte, error) {
	h := sha256.Sum256([]byte(u))
	file := filepath.Join(a.dir, "icones", hex.EncodeToString(h[:12])+".webp")
	if d, err := os.ReadFile(file); err == nil {
		return d, nil
	}
	iconSlots <- struct{}{}
	defer func() { <-iconSlots }()
	d, err := download(u, 1<<20, "")
	if err != nil {
		return nil, err
	}
	if _, err = webp.DecodeConfig(bytes.NewReader(d)); err != nil {
		return nil, err
	}
	os.MkdirAll(filepath.Dir(file), 0o700)
	os.WriteFile(file, d, 0o600)
	return d, nil
}
