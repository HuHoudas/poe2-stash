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
	U          *Uniq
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

func (u *Uniq) price() string {
	a, b := price(u.Min), price(u.Max)
	if a == b {
		return a
	}
	return a + " à " + b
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

// drawOverlay dessine la liste à gauche du sac et, si possible, un prix sur chaque unique.
// Renvoie aussi la position de l'image par rapport au coin de la zone capturée.
func drawOverlay(tags []Tag, gx, gy int, k float64, onItems bool) (*image.RGBA, int, int) {
	px := func(v float64) int { return int(math.Round(v * k)) }
	const panelW, rowH, maxRows, gap = 290, 24, 14, 34
	rows := tags[:min(len(tags), maxRows)]
	h := float64(52 + rowH*len(rows))
	if len(tags) > len(rows) {
		h += rowH
	}
	bag := math.Round(gridY*cellPx) + 2
	W := px(panelW + gap)
	if onItems {
		W = px(panelW + gap + math.Round(gridX*cellPx) + 2)
	}
	p := &pen{image.NewRGBA(image.Rect(0, 0, W, px(max(h, bag)))), k, map[string]font.Face{}}

	pw := px(panelW)
	p.box(image.Rect(0, 0, pw, px(h)), cLine)
	p.box(image.Rect(1, 1, pw-1, px(h)-1), cPanel)
	lo, hi := 0., 0.
	for _, t := range tags {
		lo += t.U.Min
		hi += t.U.Max
	}
	sum := (&Uniq{Min: lo, Max: hi}).price() + " div"
	title, big, row, rowB := p.f(false, 14), p.f(true, 19), p.f(false, 13), p.f(true, 13)
	p.text(title, cMute, px(12), px(28), "Uniques du sac")
	p.text(big, cGold, pw-px(12)-p.width(big, sum), px(29), sum)
	p.box(image.Rect(px(1), px(42), pw-px(1), px(42)+1), cLine)
	for i, t := range rows {
		y := px(float64(62 + i*rowH))
		v := t.U.price() + " div"
		vw := p.width(rowB, v)
		name := t.U.Name
		for room := pw - px(12) - vw - px(22); p.width(row, name) > room && len(name) > 3; {
			r := []rune(strings.TrimSuffix(name, "…"))
			name = strings.TrimSpace(string(r[:len(r)-1])) + "…"
		}
		p.text(row, cText, px(12), y, name)
		p.text(rowB, cGold, pw-px(12)-vw, y, v)
	}
	if n := len(tags) - len(rows); n > 0 {
		p.text(row, cMute, px(12), px(float64(62+len(rows)*rowH)), "et "+strconv.Itoa(n)+" autres")
	}
	if onItems {
		small := p.f(true, 12)
		for _, t := range tags {
			s := price(t.U.Min)
			if s != price(t.U.Max) {
				s += "+"
			}
			x0 := panelW + gap + math.Round(float64(t.X)*cellPx)
			y1 := math.Round(float64(t.Y+t.H) * cellPx)
			w := p.width(small, s) + px(10)
			cx := px(x0 + float64(t.W)*cellPx/2)
			r := image.Rect(cx-w/2, px(y1-18), cx-w/2+w, px(y1-1))
			p.box(r, cLine)
			p.box(r.Inset(1), cPanel)
			p.text(small, cGold, r.Min.X+px(5), px(y1-5), s)
		}
	}
	return p.m, px(float64(gx) - panelW - gap), px(float64(gy))
}
