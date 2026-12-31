package main

import (
	"image"
	"image/color"
	"image/draw"
	"math"
	"strconv"
	"strings"

	"poe2stash/internal/fixed"
	"poe2stash/internal/font"
	"poe2stash/internal/truetype"
	"poe2stash/internal/ttf"
)

// Tag : un unique reconnu et sa place dans le sac.
type Tag struct {
	X, Y, W, H int
	Name       string
	Min, Max   float64
	Unsure     bool // deux objets possibles
}

var (
	cPanel = color.RGBA{16, 18, 20, 235}
	cLine  = color.RGBA{54, 58, 62, 255}
	cText  = color.RGBA{232, 230, 225, 255}
	cMute  = color.RGBA{160, 167, 173, 255}
	cGold  = color.RGBA{224, 181, 101, 255}

	fMedium, _ = truetype.Parse(ttf.Medium)
	fBold, _   = truetype.Parse(ttf.Bold)
)

func price(v float64) string {
	d := 0
	switch {
	case v < .01:
		return "<0,01"
	case v < 1:
		d = 2
	case v < 100:
		d = 1
	}
	s := strconv.FormatFloat(v, 'f', d, 64)
	if d == 1 {
		s = strings.TrimSuffix(s, ".0")
	}
	return strings.Replace(s, ".", ",", 1)
}

func priceRange(lo, hi float64) string {
	a, b := price(lo), price(hi)
	if a == b {
		return a
	}
	return a + " à " + b
}

func uniqTag(f Found, u *Uniq) Tag {
	return Tag{X: f.X, Y: f.Y, W: f.Icon.W, H: f.Icon.H, Name: u.Name, Min: u.Min, Max: u.Max}
}

type pen struct {
	m    *image.RGBA
	k    float64
	face map[string]font.Face
}

func (p *pen) f(bold bool, size float64) font.Face {
	key := strconv.FormatBool(bold) + strconv.FormatFloat(size, 'f', 1, 64)
	if p.face[key] == nil {
		t := fMedium
		if bold {
			t = fBold
		}
		p.face[key] = truetype.NewFace(t, &truetype.Options{Size: size * p.k, DPI: 72, Hinting: font.HintingFull})
	}
	return p.face[key]
}
func (p *pen) width(f font.Face, s string) int { return font.MeasureString(f, s).Ceil() }
func (p *pen) text(f font.Face, c color.Color, x, base int, s string) {
	d := font.Drawer{Dst: p.m, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, base)}
	d.DrawString(s)
}
func (p *pen) box(r image.Rectangle, c color.Color) {
	draw.Draw(p.m, r, image.NewUniform(c), image.Point{}, draw.Src)
}

// drawOverlay dessine la liste à côté de la grille et, si possible, un prix sur chaque objet.
// Renvoie aussi la position de l'image par rapport au coin de la zone capturée.
func drawOverlay(tags []Tag, title string, rowsN int, right bool, gx, gy int, k float64, onItems bool) (*image.RGBA, int, int) {
	px := func(v float64) int { return int(math.Round(v * k)) }
	const panelW, rowH, maxRows, gap = 290, 24, 14, 34
	rows := tags[:min(len(tags), maxRows)]
	h := float64(52 + rowH*len(rows))
	if len(tags) > len(rows) {
		h += rowH
	}
	bag := math.Round(float64(rowsN)*cellPx) + 2
	grid := math.Round(gridX*cellPx) + 2
	x0, panelX := float64(panelW+gap), 0. // coin de la grille, coin de la liste
	if right {
		x0, panelX = 0, grid+gap
	}
	W := px(panelW + gap + grid)
	p := &pen{image.NewRGBA(image.Rect(0, 0, W, px(max(h, bag)))), k, map[string]font.Face{}}

	pl := px(panelX)
	pw := pl + px(panelW)
	p.box(image.Rect(pl, 0, pw, px(h)), cLine)
	p.box(image.Rect(pl+1, 1, pw-1, px(h)-1), cPanel)
	lo, hi := 0., 0.
	for _, t := range tags {
		lo += t.Min
		hi += t.Max
	}
	sum := priceRange(lo, hi) + " div"
	small14, big, row, rowB := p.f(false, 14), p.f(true, 19), p.f(false, 13), p.f(true, 13)
	p.text(small14, cMute, pl+px(12), px(28), title)
	p.text(big, cGold, pw-px(12)-p.width(big, sum), px(29), sum)
	p.box(image.Rect(pl+px(1), px(42), pw-px(1), px(42)+1), cLine)
	for i, t := range rows {
		y := px(float64(62 + i*rowH))
		v := priceRange(t.Min, t.Max) + " div"
		vw := p.width(rowB, v)
		name := t.Name
		for room := pw - pl - px(12) - vw - px(22); p.width(row, name) > room && len(name) > 3; {
			r := []rune(strings.TrimSuffix(name, "…"))
			name = strings.TrimSpace(string(r[:len(r)-1])) + "…"
		}
		p.text(row, cText, pl+px(12), y, name)
		p.text(rowB, cGold, pw-px(12)-vw, y, v)
	}
	if n := len(tags) - len(rows); n > 0 {
		p.text(row, cMute, pl+px(12), px(float64(62+len(rows)*rowH)), "et "+strconv.Itoa(n)+" autres")
	}
	if onItems {
		small := p.f(true, 12)
		for _, t := range tags {
			s := price(t.Min)
			if t.Unsure {
				s = "?"
			} else if s != price(t.Max) {
				s += "+"
			}
			tx := x0 + math.Round(float64(t.X)*cellPx)
			y1 := math.Round(float64(t.Y+t.H) * cellPx)
			w := p.width(small, s) + px(10)
			cx := px(tx + float64(t.W)*cellPx/2)
			r := image.Rect(cx-w/2, px(y1-18), cx-w/2+w, px(y1-1))
			p.box(r, cLine)
			p.box(r.Inset(1), cPanel)
			p.text(small, cGold, r.Min.X+px(5), px(y1-5), s)
		}
	}
	return p.m, px(float64(gx) - x0), px(float64(gy))
}
