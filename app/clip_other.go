//go:build !windows

package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"time"
)

// Pour les tests hors Windows : un fichier joue le rôle du presse-papiers.
func watchClipboard(on func(string)) {
	f := os.Getenv("CLIP_FILE")
	var last time.Time
	for f != "" {
		time.Sleep(50 * time.Millisecond)
		if st, err := os.Stat(f); err == nil && st.ModTime() != last {
			last = st.ModTime()
			d, _ := os.ReadFile(f)
			on(string(d))
		}
	}
}

// Faux écran : fichier brut BGRA 740 x 760 à l'échelle 1080 ; "SCREEN_FILE.xy" donne la souris.
func gameInFront() bool {
	_, err := os.Stat(os.Getenv("SCREEN_FILE"))
	return err == nil
}
func grab() *Shot {
	d, err := os.ReadFile(os.Getenv("SCREEN_FILE"))
	if err != nil || len(d) != viewW*viewH*4 {
		return nil
	}
	return &Shot{BGRA: d, W: viewW, H: viewH, Full: 1080}
}
func documents() (string, error) { return os.Getenv("DOCS_DIR"), nil }
func grabBag() *Shot {
	d, err := os.ReadFile(os.Getenv("BAG_FILE"))
	if err != nil || len(d) != bagW*bagH*4 {
		return nil
	}
	return &Shot{d, bagW, bagH, 1080, 1920 - bagW, bagTop}
}

// Écran entier 1920 x 1080 dans FULL_FILE.
func grabRef(x, y, w, h int) *Shot {
	d, err := os.ReadFile(os.Getenv("FULL_FILE"))
	if err != nil || len(d) != 1920*1080*4 || x < 0 || y < 0 {
		return nil
	}
	w, h = min(w, 1920-x), min(h, 1080-y)
	o := make([]byte, 0, w*h*4)
	for j := y; j < y+h; j++ {
		o = append(o, d[(j*1920+x)*4:(j*1920+x+w)*4]...)
	}
	return &Shot{o, w, h, 1080, x, y}
}

type overlay struct{ tags bool }

func newOverlay() *overlay { return &overlay{tags: true} }
func (o *overlay) hide()   { os.Remove(os.Getenv("OVERLAY_FILE")) }
func (o *overlay) show(m *image.RGBA, x, y int) {
	if f, err := os.Create(os.Getenv("OVERLAY_FILE")); err == nil {
		png.Encode(f, m)
		f.Close()
		os.WriteFile(os.Getenv("OVERLAY_FILE")+".xy", []byte(fmt.Sprint(x, " ", y)), 0o600)
	}
}
func cursor() (x, y int, ok bool) {
	d, err := os.ReadFile(os.Getenv("SCREEN_FILE") + ".xy")
	if err != nil {
		return
	}
	n, _ := fmt.Sscan(string(d), &x, &y)
	return x, y, n == 2
}
func beep(bool)          {}
func openBrowser(string) {}
func fatal(m string)     { fmt.Println(m) }
