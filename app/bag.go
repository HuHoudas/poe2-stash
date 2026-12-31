package main

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"image"
	"image/draw"
	"math"
	"runtime"
	"slices"
	"sync"
)

// Sac : grille de 12 x 5 cases, en bas à droite. Échelle 1080.
const (
	bagW, bagH = 800, 460 // zone capturée, collée au bord droit
	bagTop     = 460
	cellPx     = 52.63
	gridX      = 12
	gridY      = 5
	maxRow     = 10
	minIcon    = .88
	minClear   = .78
)

type BagView struct {
	W, H int
	RGB  []uint8
}

func NewBagView(bgra []byte, srcW, srcH, h int) *BagView {
	return &BagView{bagW, bagH, resample(bgra, srcW, srcH, h, bagW, bagH)}
}

func (v *BagView) gray(x, y int) float64 {
	i := (y*v.W + x) * 3
	return float64((int(v.RGB[i]) + int(v.RGB[i+1]) + int(v.RGB[i+2])) / 3)
}

// Icon : dessin officiel d'un unique, à la taille affichée en jeu.
type BagIcon struct {
	Key   string // chemin du dessin
	W, H  int    // en cases
	forms []iconForm
}
type iconForm struct {
	w, h   int
	pts    []int16 // x, y des points opaques
	v      []int16 // couleurs centrées, r g b
	sample []int32 // quelques indices pour le tri rapide
}

func NewBagIcon(key string, im image.Image, w, h int) *BagIcon {
	src := image.NewNRGBA(image.Rect(0, 0, im.Bounds().Dx(), im.Bounds().Dy()))
	draw.Draw(src, src.Bounds(), im, im.Bounds().Min, draw.Src)
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	ic := &BagIcon{Key: key, W: w, H: h}
	for _, k := range []float64{.4953, .5} { // selon l'objet, le jeu arrondit différemment
		size := func(n int) int { return int(math.Round(k * (104*math.Round(float64(n)/47) + 4))) }
		f := iconForm{w: size(sw), h: size(sh)}
		var sum [3]float64
		for y := range f.h {
			for x := range f.w {
				// Le site réduit le dessin d'origine à 45 % et rogne le bord ; le jeu à 50 %.
				u, w := .4475*((float64(x)+.5)/k-.5)-.274, .4503*((float64(y)+.5)/k-.5)-.262
				if u < -.5 || w < -.5 || u > float64(sw)-.5 || w > float64(sh)-.5 {
					continue
				}
				c := sampleNRGBA(src, u, w)
				if c[3] < .88 {
					continue
				}
				f.pts = append(f.pts, int16(x), int16(y))
				for i := range 3 {
					f.v = append(f.v, int16(c[i]+.5))
					sum[i] += c[i]
				}
			}
		}
		n := len(f.v) / 3
		if n < 60 {
			return nil
		}
		for i := range f.v {
			f.v[i] -= int16(sum[i%3] / float64(n))
		}
		f.pts, f.v = slices.Clip(f.pts), slices.Clip(f.v)
		for i := range 160 {
			f.sample = append(f.sample, int32(i*n/160))
		}
		ic.forms = append(ic.forms, f)
	}
	return ic
}

func sampleNRGBA(m *image.NRGBA, x, y float64) (o [4]float64) {
	w, h := m.Rect.Dx(), m.Rect.Dy()
	x, y = max(0, min(x, float64(w-1))), max(0, min(y, float64(h-1)))
	x0, y0 := int(x), int(y)
	x1, y1 := min(x0+1, w-1), min(y0+1, h-1)
	fx, fy := x-float64(x0), y-float64(y0)
	for _, q := range [4]struct {
		x, y int
		k    float64
	}{{x0, y0, (1 - fx) * (1 - fy)}, {x1, y0, fx * (1 - fy)}, {x0, y1, (1 - fx) * fy}, {x1, y1, fx * fy}} {
		p := m.Pix[q.y*m.Stride+q.x*4:]
		a := q.k * float64(p[3]) / 255
		o[3] += a
		for i := range 3 {
			o[i] += a * float64(p[i])
		}
	}
	if o[3] > 0 {
		for i := range 3 {
			o[i] /= o[3]
		}
	}
	return
}

func (f *iconForm) score(v *BagView, x0, y0 int, quick bool) float64 {
	if x0 < 0 || y0 < 0 || x0+f.w > v.W || y0+f.h > v.H {
		return 0
	}
	var s, ss [3]float64
	var ab, tn float64
	var tt [3]float64
	n := len(f.v) / 3
	do := func(i int) {
		p := ((y0+int(f.pts[i*2+1]))*v.W + x0 + int(f.pts[i*2])) * 3
		for c := range 3 {
			a, t := float64(v.RGB[p+c]), float64(f.v[i*3+c])
			s[c] += a
			ss[c] += a * a
			ab += a * t
			tt[c] += t
			tn += t * t
		}
	}
	if quick {
		for _, i := range f.sample {
			do(int(i))
		}
		n = len(f.sample)
	} else {
		for i := range n {
			do(i)
		}
	}
	var va float64
	for c := range 3 {
		va += ss[c] - s[c]*s[c]/float64(n)
		ab -= s[c] * tt[c] / float64(n)
		tn -= tt[c] * tt[c] / float64(n)
	}
	if va < 1 || tn < 1 {
		return 0
	}
	return ab / math.Sqrt(va*tn)
}

type Found struct {
	Icon  *BagIcon
	X, Y  int // case
	Score float64
}

type BagReader struct {
	cols, rows int
	frame      []int32
	x, y       int // coin de la grille dans la zone
	ok         bool
	tick       int
	hash       uint64
	seen       map[uint64][]Found
	settle     bool
	pending    uint64
	waits      int
	wait       bool // image pas encore stable
	occ        [maxRow][gridX]bool
	last       []Found
	all        []Found // candidats, pour les tests
}

func NewBagReader() (*BagReader, error) {
	b, err := assets.ReadFile("assets/sac.bin.gz")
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
	p := make([]uint16, n*3)
	if err = binary.Read(z, binary.LittleEndian, p); err != nil {
		return nil, err
	}
	r := &BagReader{cols: gridX, rows: gridY, seen: map[uint64][]Found{}}
	for i := 0; i < len(p); i += 3 {
		r.frame = append(r.frame, int32(p[i])-100, int32(p[i+1])-100, int32(p[i+2]))
	}
	return r, nil
}

// Ressemblance du cadre du sac, haut et bas séparés.
func (r *BagReader) frameAt(v *BagView, x0, y0, step int) float64 {
	var c [2]corr
	for i := 0; i < len(r.frame); i += 3 * step {
		x, y := x0+int(r.frame[i]), y0+int(r.frame[i+1])
		if x < 0 || y < 0 || x >= bagW || y >= bagH {
			continue
		}
		k := 0
		if r.frame[i+1] > 130 {
			k = 1
		}
		c[k].add(float64(r.frame[i+2]), v.gray(x, y))
	}
	return min(c[0].val(), c[1].val())
}

const minFrame = .75

func (r *BagReader) locate(v *BagView) bool {
	best := func(x0, x1, y0, y1, st, step int) (float64, int, int) {
		s, bx, by := -1., 0, 0
		for y := y0; y <= y1; y += st {
			for x := x0; x <= x1; x += st {
				if q := r.frameAt(v, x, y, step); q > s {
					s, bx, by = q, x, y
				}
			}
		}
		return s, bx, by
	}
	if r.ok {
		if s, x, y := best(r.x-1, r.x+1, r.y-1, r.y+1, 1, 5); s >= minFrame {
			r.x, r.y = x, y
			return true
		}
	}
	if r.tick++; r.ok && r.tick%8 != 0 {
		return false
	}
	s, x, y := best(40, bagW-633, 20, bagH-265, 1, 61)
	if s < .5 {
		return false
	}
	if s, x, y = best(x-2, x+2, y-2, y+2, 1, 1); s < minFrame {
		return false
	}
	r.x, r.y, r.ok = x, y, true
	return true
}

func (r *BagReader) cell(gx, gy float64) (int, int) {
	return r.x + int(math.Round(gx*cellPx)), r.y + int(math.Round(gy*cellPx+.5))
}

// Une case libre est grise ; un objet lui donne un fond bleu ou rouge.
func (r *BagReader) occupied(v *BagView) (o [maxRow][gridX]bool, hash uint64) {
	hash = 14695981039346656037
	for gy := range r.rows {
		for gx := range r.cols {
			x0, y0 := r.cell(float64(gx), float64(gy))
			n, k := 0, 0
			for y := y0 + 4; y < y0+48; y += 2 {
				for x := x0 + 4; x < x0+48; x += 2 {
					p := (y*v.W + x) * 3
					if p < 0 || p+2 >= len(v.RGB) {
						continue
					}
					a, b, c := v.RGB[p], v.RGB[p+1], v.RGB[p+2]
					n++
					if int(max(a, b, c))-int(min(a, b, c)) > 12 {
						k++
					}
					hash = (hash ^ uint64(a>>4)<<8 ^ uint64(b>>4)<<4 ^ uint64(c>>4)) * 1099511628211
				}
			}
			o[gy][gx] = k*10 > n
		}
	}
	return
}

// Read : ok=false si le sac est fermé.
func (r *BagReader) Read(v *BagView, icons []*BagIcon) (found []Found, ok bool) {
	if !r.locate(v) {
		return nil, false
	}
	return r.items(v, icons), true
}

// items cherche les uniques dans une grille déjà trouvée.
func (r *BagReader) items(v *BagView, icons []*BagIcon) (found []Found) {
	r.wait = false
	occ, h := r.occupied(v)
	r.occ = occ
	h ^= uint64(len(icons))
	if h == r.hash {
		return r.last
	}
	if f, ok := r.seen[h]; ok {
		r.hash, r.last = h, f
		return f
	}
	// On attend que l'image soit stable, sans attendre indéfiniment.
	if r.settle && h != r.pending && r.waits < 3 {
		r.pending = h
		r.waits++
		r.wait = true
		return nil
	}
	r.waits = 0
	var all []Found
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := make(chan *BagIcon, len(icons))
	for _, ic := range icons {
		next <- ic
	}
	close(next)
	for range max(1, runtime.NumCPU()/2) {
		wg.Go(func() {
			for ic := range next {
				if f := r.try(v, ic, &occ); len(f) > 0 {
					mu.Lock()
					all = append(all, f...)
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	slices.SortFunc(all, func(a, b Found) int {
		if a.Score > b.Score {
			return -1
		} else if a.Score < b.Score {
			return 1
		}
		return 0
	})
	overlap := func(a, b Found) bool {
		return a.X < b.X+b.Icon.W && b.X < a.X+a.Icon.W && a.Y < b.Y+b.Icon.H && b.Y < a.Y+a.Icon.H
	}
pick:
	for i, f := range all {
		if f.Score < minClear {
			break
		}
		for _, q := range found {
			if overlap(f, q) {
				continue pick
			}
		}
		if f.Score < minIcon { // moins net : accepté seulement si aucun autre ne s'en approche
			for _, q := range all[i+1:] {
				if f.Score-q.Score >= .12 {
					break
				}
				if overlap(f, q) && q.Icon != f.Icon {
					continue pick
				}
			}
		}
		found = append(found, f)
	}
	slices.SortFunc(found, func(a, b Found) int { return (a.X-b.X)*10 + a.Y - b.Y })
	r.hash, r.last, r.all = h, found, all
	if len(r.seen) > 20 {
		clear(r.seen)
	}
	r.seen[h] = found
	return found
}

// try cherche une icône partout où il y a assez de cases occupées.
func (r *BagReader) try(v *BagView, ic *BagIcon, occ *[maxRow][gridX]bool) (all []Found) {
	for gy := 0; gy+ic.H <= r.rows; gy++ {
	next:
		for gx := 0; gx+ic.W <= r.cols; gx++ {
			for y := gy; y < gy+ic.H; y++ {
				for x := gx; x < gx+ic.W; x++ {
					if !occ[y][x] {
						continue next
					}
				}
			}
			b := 0.
			for i := range ic.forms {
				f := &ic.forms[i]
				cx := float64(r.x) + (float64(gx)+float64(ic.W)/2)*cellPx - float64(f.w)/2
				cy := float64(r.y) + .5 + (float64(gy)+float64(ic.H)/2)*cellPx - float64(f.h)/2
				q, qx, qy := 0., 0, 0
				for dy := -2; dy <= 2; dy++ {
					for dx := -2; dx <= 2; dx++ {
						x, y := int(math.Round(cx))+dx, int(math.Round(cy))+dy
						if s := f.score(v, x, y, true); s > q {
							q, qx, qy = s, x, y
						}
					}
				}
				if q > .7 {
					for dy := -1; dy <= 1; dy++ {
						for dx := -1; dx <= 1; dx++ {
							b = max(b, f.score(v, qx+dx, qy+dy, false))
						}
					}
				}
			}
			if b >= .5 {
				all = append(all, Found{ic, gx, gy, b})
			}
		}
	}
	return
}
