package main

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
)

//go:embed assets
var assets embed.FS

// Coordonnées de référence : écran de 1080 lignes. Zone utile = gauche de l'écran.
const (
	viewX, viewY, viewW, viewH = 0, 60, 740, 760
	refX, refY, refW, refH     = 10, 124, 624, 620
	digW, digH                 = 12, 16
	searchX, searchY           = 88, 56 // décalage toléré du panneau
)

type Slot struct {
	X, Y, W, H int
	Name       string // vide : case libre
	ring       []int32
}
type Tab struct {
	ID, Label string
	Slots     []Slot
	pts       []pt
}
type pt struct {
	x, y int
	v    float64
}

func (s *Slot) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&s.X, &s.Y, &s.W, &s.H, &s.Name})
}

type digit struct {
	v   []float64
	idx []int
	hi  []bool
	lo  []bool
	nv  float64
}

// View est la zone gauche de l'écran, ramenée à l'échelle 1080.
type View struct {
	W, H      int
	Min, Gray []uint8
	RGB       []uint8
	sum       []uint32
}

const (
	stEmpty = iota
	stOK
	stHidden // masquée (infobulle...) ou illisible : on garde l'ancienne valeur
)

type SlotRead struct {
	State int
	Qty   int64
	Sig   []byte
}
type TabResult struct {
	Tab   *Tab
	DX    int
	DY    int
	Slots []SlotRead
}
type Reader struct {
	tabs   []*Tab
	digits [10]digit
	dx, dy int
	locked bool
	tick   int
}

func NewReader() (*Reader, error) {
	r := &Reader{}
	b, err := assets.ReadFile("assets/tabs.json")
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &r.tabs); err != nil {
		return nil, err
	}
	// Mesures du décor (niveaux de gris de quelques points), pas d'image du jeu.
	if b, err = assets.ReadFile("assets/mesures.bin.gz"); err != nil {
		return nil, err
	}
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	next := func() ([][3]uint16, error) {
		var n uint32
		if err := binary.Read(z, binary.LittleEndian, &n); err != nil {
			return nil, err
		}
		p := make([][3]uint16, n)
		return p, binary.Read(z, binary.LittleEndian, p)
	}
	for _, t := range r.tabs {
		ps, err := next()
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			t.pts = append(t.pts, pt{int(p[0]), int(p[1]), float64(p[2]) / 16})
		}
		for i := range t.Slots {
			if ps, err = next(); err != nil {
				return nil, err
			}
			for _, p := range ps {
				t.Slots[i].ring = append(t.Slots[i].ring, int32(p[0]), int32(p[1]), int32(p[2]))
			}
		}
	}
	var ds []struct{ M, W []int }
	if b, err = assets.ReadFile("assets/digits.json"); err != nil {
		return nil, err
	}
	if err = json.Unmarshal(b, &ds); err != nil {
		return nil, err
	}
	for d, q := range ds {
		g := &r.digits[d]
		m, n := 0.0, 0.0
		for i, w := range q.W {
			if w != 0 {
				g.idx = append(g.idx, i)
				m += float64(q.M[i])
				n++
			}
		}
		for _, i := range g.idx {
			v := float64(q.M[i])
			g.v = append(g.v, v-m/n)
			g.hi = append(g.hi, v > 150)
			g.lo = append(g.lo, v < 60)
			g.nv += (v - m/n) * (v - m/n)
		}
	}
	return r, nil
}

// resample ramène une capture BGRA à l'échelle 1080, en RGB.
func resample(bgra []byte, srcW, srcH, h, W, H int) []uint8 {
	out := make([]uint8, W*H*3)
	sc := float64(h) / 1080
	for y := range H {
		for x := range W {
			var b, g, r float64
			if h == 1080 {
				if x < srcW && y < srcH {
					p := (y*srcW + x) * 4
					b, g, r = float64(bgra[p]), float64(bgra[p+1]), float64(bgra[p+2])
				}
			} else {
				// moyenne sur 3x3 points interpolés : suffisant dans les deux sens
				for j := range 3 {
					for i := range 3 {
						fx := (float64(x)+(float64(i)+.5)/3)*sc - .5
						fy := (float64(y)+(float64(j)+.5)/3)*sc - .5
						bb, gg, rr := bilinear(bgra, srcW, srcH, fx, fy)
						b, g, r = b+bb/9, g+gg/9, r+rr/9
					}
				}
			}
			i := (y*W + x) * 3
			out[i], out[i+1], out[i+2] = uint8(r+.5), uint8(g+.5), uint8(b+.5)
		}
	}
	return out
}

// NewView convertit une capture BGRA de srcW x srcH, dont la hauteur de jeu est h
// et dont le coin haut gauche correspond à viewY*h/1080.
func NewView(bgra []byte, srcW, srcH, h int) *View {
	v := &View{W: viewW, H: viewH, Min: make([]uint8, viewW*viewH), Gray: make([]uint8, viewW*viewH), RGB: resample(bgra, srcW, srcH, h, viewW, viewH)}
	for i := range v.Min {
		r, g, b := v.RGB[i*3], v.RGB[i*3+1], v.RGB[i*3+2]
		v.Min[i] = min(b, g, r)
		v.Gray[i] = uint8((int(b) + int(g) + int(r)) / 3)
	}
	v.sum = make([]uint32, (viewW+1)*(viewH+1))
	for y := range viewH {
		row := uint32(0)
		for x := range viewW {
			row += uint32(v.Gray[y*viewW+x])
			v.sum[(y+1)*(viewW+1)+x+1] = v.sum[y*(viewW+1)+x+1] + row
		}
	}
	return v
}

func bilinear(p []byte, w, h int, x, y float64) (b, g, r float64) {
	x, y = max(0, min(x, float64(w-1))), max(0, min(y, float64(h-1)))
	x0, y0 := int(x), int(y)
	x1, y1 := min(x0+1, w-1), min(y0+1, h-1)
	fx, fy := x-float64(x0), y-float64(y0)
	for _, q := range [4]struct {
		x, y int
		k    float64
	}{{x0, y0, (1 - fx) * (1 - fy)}, {x1, y0, fx * (1 - fy)}, {x0, y1, (1 - fx) * fy}, {x1, y1, fx * fy}} {
		i := (q.y*w + q.x) * 4
		b += q.k * float64(p[i])
		g += q.k * float64(p[i+1])
		r += q.k * float64(p[i+2])
	}
	return
}

func (v *View) Black() bool {
	for _, g := range v.Gray {
		if g > 6 {
			return false
		}
	}
	return true
}

type corr struct{ n, a, b, aa, bb, ab float64 }

func (c *corr) add(a, b float64) {
	c.n++
	c.a += a
	c.b += b
	c.aa += a * a
	c.bb += b * b
	c.ab += a * b
}
func (c *corr) val() float64 {
	if c.n < 6 {
		return 0
	}
	va, vb := c.aa-c.a*c.a/c.n, c.bb-c.b*c.b/c.n
	if va <= 1 || vb <= 1 {
		return 0
	}
	return (c.ab - c.a*c.b/c.n) / math.Sqrt(va*vb)
}

// Le décor est comparé par zones (4 x 4) : une infobulle peut en cacher la moitié.
func (t *Tab) match(v *View, dx, dy, step int) float64 {
	var c [16]corr
	for i := 0; i < len(t.pts); i += step {
		p := t.pts[i]
		x, y := p.x+dx-viewX, p.y+dy-viewY
		if x < 0 || y < 0 || x+4 > viewW || y+4 > viewH {
			continue
		}
		const w = viewW + 1
		s := v.sum[(y+4)*w+x+4] - v.sum[y*w+x+4] - v.sum[(y+4)*w+x] + v.sum[y*w+x]
		c[(p.y-refY)*4/refH*4+(p.x-refX)*4/refW].add(p.v, float64(s)/16)
	}
	var q [16]float64
	for i := range c {
		q[i] = c[i].val()
	}
	slices.Sort(q[:])
	n := 0.0
	for _, x := range q[8:] {
		n += x / 8
	}
	return n
}

// Chaque côté du cadre doit être visible : on garde le plus mauvais.
func (r *Reader) ringScore(v *View, s *Slot, dx, dy int) float64 {
	var c [4]corr
	for i := 0; i < len(s.ring); i += 3 {
		x, y := int(s.ring[i]), int(s.ring[i+1])
		var k int
		switch {
		case y < s.Y:
			k = 0
		case y >= s.Y+s.H:
			k = 1
		case x < s.X:
			k = 2
		default:
			k = 3
		}
		x, y = x+dx-viewX, y+dy-viewY
		if x < 0 || y < 0 || x >= viewW || y >= viewH {
			continue
		}
		c[k].add(float64(s.ring[i+2]), float64(v.Gray[y*viewW+x]))
	}
	m := 1.0
	for i := range c {
		if c[i].n >= 30 {
			m = min(m, c[i].val())
		}
	}
	return m
}

const (
	minMatch = .8
	minRing  = .7
)

func (r *Reader) bestAt(v *View, dx, dy int) (*Tab, float64) {
	var bt *Tab
	bs := 0.0
	for _, t := range r.tabs {
		if s := t.match(v, dx, dy, 3); s > bs {
			bt, bs = t, s
		}
	}
	return bt, bs
}

// Read renvoie nil si aucun onglet connu n'est ouvert.
func (r *Reader) Read(v *View) *TabResult {
	t, s := r.bestAt(v, r.dx, r.dy)
	dx, dy := r.dx, r.dy
	if s < minMatch {
		// Recherche large, plus rare une fois la position connue.
		r.tick++
		if r.locked && r.tick%8 != 0 {
			return nil
		}
		for y := -searchY; y <= searchY; y += 4 {
			for x := -searchX; x <= searchX; x += 4 {
				for _, q := range r.tabs {
					if c := q.match(v, x, y, 12); c > s {
						t, s, dx, dy = q, c, x, y
					}
				}
			}
		}
	}
	if t == nil || s < .4 {
		return nil
	}
	cx, cy := dx, dy
	s = t.match(v, dx, dy, 1)
	rad := 4
	if r.locked && dx == r.dx && dy == r.dy {
		rad = 1
	}
	for y := cy - rad; y <= cy+rad; y++ {
		for x := cx - rad; x <= cx+rad; x++ {
			if c := t.match(v, x, y, 1); c > s {
				s, dx, dy = c, x, y
			}
		}
	}
	if t, s = r.bestAt(v, dx, dy); s < minMatch {
		return nil
	}
	res := &TabResult{Tab: t, DX: dx, DY: dy, Slots: make([]SlotRead, len(t.Slots))}
	seen := 0
	for i := range t.Slots {
		sl := &t.Slots[i]
		o := &res.Slots[i]
		ring := r.ringScore(v, sl, dx, dy) >= minRing
		if ring {
			seen++
		}
		x, y := sl.X+dx-viewX, sl.Y+dy-viewY
		st, n := r.number(v, x, y)
		// Le jeu met un fond bleu nuit derrière un objet possédé : deux indices
		// doivent concorder, sinon la case est considérée comme masquée.
		blue := v.blue(x, y, sl.W, sl.H)
		switch {
		case st == stOK && (ring || blue > .2):
			o.State, o.Qty, o.Sig = stOK, n, v.sig(x, y)
		case st == stEmpty && blue < .1 && ring:
			o.State = stEmpty
		default:
			o.State = stHidden
		}
	}
	// Les cadres des cases ne sont pas là : autre sous-onglet avec le même décor.
	if seen*10 < len(t.Slots)*6 {
		return nil
	}
	r.dx, r.dy, r.locked = dx, dy, true
	return res
}

func (r *Reader) digitAt(v *View, d, x, y int) float64 {
	if x < 0 || y < 0 || x+digW > v.W || y+digH > v.H {
		return 0
	}
	g := &r.digits[d]
	var s, ss, ab, hi, lo, nh, nl float64
	for k, i := range g.idx {
		p := float64(v.Min[(y+i/digW)*v.W+x+i%digW])
		s += p
		ss += p * p
		ab += p * g.v[k]
		if g.hi[k] {
			hi += p
			nh++
		}
		if g.lo[k] {
			lo += p
			nl++
		}
	}
	if hi/nh-lo/nl < 70 {
		return 0
	}
	return ab / math.Sqrt((ss-s*s/float64(len(g.idx)))*g.nv+1e-6)
}

func (r *Reader) bestDigit(v *View, x0, x1, y0, y1 int) (s float64, d, bx, by int) {
	for q := range 10 {
		for y := y0; y <= y1; y++ {
			for x := x0; x <= x1; x++ {
				if c := r.digitAt(v, q, x, y); c > s {
					s, d, bx, by = c, q, x, y
				}
			}
		}
	}
	return
}

const digitOK = .84

func (r *Reader) number(v *View, x, y int) (int, int64) {
	s, d, cx, cy := r.bestDigit(v, x+4, x+10, y+2, y+7)
	if s < digitOK || d == 0 {
		if s > .62 {
			return stHidden, 0
		}
		return stEmpty, 0
	}
	n := int64(d)
	for k := 1; k < 5; k++ {
		a, b := 6, 10
		if d == 1 {
			a, b = 3, 7
		}
		if s, d, cx, _ = r.bestDigit(v, cx+a, cx+b, cy-1, cy+1); s < digitOK {
			if s > .7 {
				return stHidden, 0 // chiffre suivant douteux : ne pas tronquer
			}
			break
		}
		n = n*10 + int64(d)
	}
	return stOK, n
}

// Part de pixels bleutés sur le bord intérieur de la case.
func (v *View) blue(x, y, w, h int) float64 {
	n, k := 0, 0
	for j := y + 6; j < y+h-3; j++ {
		for i := x + 3; i < x+w-3; i++ {
			if !(j >= y+h-7 && i >= x+6 && i < x+w-6) && !(i >= x+w-7 && j < y+h-6) && !(i < x+6 && j >= y+24 && j < y+h-6) {
				continue
			}
			if i < 0 || j < 0 || i >= viewW || j >= viewH {
				continue
			}
			p := (j*viewW + i) * 3
			n++
			if int(v.RGB[p+2])-int(v.RGB[p]) > 8 {
				k++
			}
		}
	}
	return float64(k) / float64(max(n, 1))
}

// Empreinte de l'icône, sous le nombre.
func (v *View) sig(x, y int) []byte {
	out := make([]byte, 0, 11*6*3)
	for j := range 6 {
		for i := range 11 {
			var c [3]int
			for b := range 4 {
				for a := range 4 {
					p := ((y+25+j*4+b)*viewW + x + 6 + i*4 + a) * 3
					if p >= 0 && p+2 < len(v.RGB) {
						c[0] += int(v.RGB[p])
						c[1] += int(v.RGB[p+1])
						c[2] += int(v.RGB[p+2])
					}
				}
			}
			out = append(out, byte(c[0]/16), byte(c[1]/16), byte(c[2]/16))
		}
	}
	return out
}

func sameIcon(a, b []byte) float64 {
	if len(a) != len(b) {
		return 0
	}
	var c corr
	for i := range a {
		c.add(float64(a[i]), float64(b[i]))
	}
	return c.val()
}
