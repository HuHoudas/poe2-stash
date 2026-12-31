package main

import (
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	g32      = syscall.NewLazyDLL("gdi32.dll")
	pFore    = u32.NewProc("GetForegroundWindow")
	pText    = u32.NewProc("GetWindowTextW")
	pPid     = u32.NewProc("GetWindowThreadProcessId")
	pClient  = u32.NewProc("GetClientRect")
	pToScr   = u32.NewProc("ClientToScreen")
	pCursor  = u32.NewProc("GetCursorPos")
	pGetDC   = u32.NewProc("GetDC")
	pRelDC   = u32.NewProc("ReleaseDC")
	pDpi     = u32.NewProc("SetProcessDpiAwarenessContext")
	pOpenP   = k32.NewProc("OpenProcess")
	pCloseH  = k32.NewProc("CloseHandle")
	pImage   = k32.NewProc("QueryFullProcessImageNameW")
	pMemDC   = g32.NewProc("CreateCompatibleDC")
	pBitmap  = g32.NewProc("CreateCompatibleBitmap")
	pSelect  = g32.NewProc("SelectObject")
	pBlt     = g32.NewProc("BitBlt")
	pDIBits  = g32.NewProc("GetDIBits")
	pDelObj  = g32.NewProc("DeleteObject")
	pDelDC   = g32.NewProc("DeleteDC")
	lastHwnd uintptr
	lastGame bool
)

func init() {
	// Sans cela, Windows donne des coordonnées mises à l'échelle.
	if pDpi.Find() == nil {
		pDpi.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2 (-4)
	}
}

var (
	pKnown = syscall.NewLazyDLL("shell32.dll").NewProc("SHGetKnownFolderPath")
	pFree  = syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree")
)

// documents : le vrai dossier Documents, même déplacé dans OneDrive.
func documents() (string, error) {
	id := syscall.GUID{Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF, Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}}
	var p *uint16
	r, _, _ := pKnown.Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if p == nil {
		return "", syscall.Errno(r)
	}
	defer pFree.Call(uintptr(unsafe.Pointer(p)))
	return syscall.UTF16ToString(unsafe.Slice(p, 1000)[:wlen(p)]), nil
}

func wlen(p *uint16) int {
	n := 0
	for ; *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0; n++ {
	}
	return n
}

type rect struct{ L, T, R, B int32 }
type point struct{ X, Y int32 }

func title(h uintptr) string {
	var b [256]uint16
	pText.Call(h, uintptr(unsafe.Pointer(&b[0])), 256)
	return strings.TrimSpace(syscall.UTF16ToString(b[:]))
}

var hwndMu sync.Mutex

func gameWindow() uintptr {
	hwndMu.Lock()
	defer hwndMu.Unlock()
	h, _, _ := pFore.Call()
	if h == 0 || title(h) != "Path of Exile 2" {
		return 0
	}
	if h == lastHwnd {
		if lastGame {
			return h
		}
		return 0
	}
	lastHwnd, lastGame = h, true
	var pid uint32
	pPid.Call(h, uintptr(unsafe.Pointer(&pid)))
	if p, _, _ := pOpenP.Call(0x1000, 0, uintptr(pid)); p != 0 {
		var b [1024]uint16
		n := uint32(len(b))
		if r, _, _ := pImage.Call(p, 0, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n))); r != 0 {
			exe := strings.ToLower(filepath.Base(syscall.UTF16ToString(b[:])))
			lastGame = strings.HasPrefix(exe, "pathofexile")
		}
		pCloseH.Call(p)
	}
	if lastGame {
		return h
	}
	return 0
}

func gameInFront() bool { return gameWindow() != 0 }

func clientArea(h uintptr) (x, y, w, ht int, ok bool) {
	var r rect
	var p point
	a, _, _ := pClient.Call(h, uintptr(unsafe.Pointer(&r)))
	b, _, _ := pToScr.Call(h, uintptr(unsafe.Pointer(&p)))
	return int(p.X), int(p.Y), int(r.R), int(r.B), a != 0 && b != 0 && r.B >= 600 && r.R >= 800
}

type bmiHeader struct {
	Size                   uint32
	W, H                   int32
	Planes, Bits           uint16
	Comp, SizeImage        uint32
	XP, YP                 int32
	Used, Important, extra uint32
}

// grab : zone de lecture du stash, à gauche de l'écran.
func grab() *Shot {
	return grabZone(func(cw, ch int) (int, int, int, int) {
		y := viewY * ch / 1080
		return viewX, y, min(viewW*ch/1080+2, cw), min(viewH*ch/1080+2, ch-y)
	})
}

// grabBag : zone du sac, collée au bord droit.
func grabBag() *Shot {
	return grabZone(func(cw, ch int) (int, int, int, int) {
		w, y := bagW*ch/1080, bagTop*ch/1080
		return cw - w, y, w, min(bagH*ch/1080, ch-y)
	})
}

// grabRef : zone donnée à l'échelle 1080, depuis le coin haut gauche du jeu.
func grabRef(x, y, w, h int) *Shot {
	return grabZone(func(cw, ch int) (int, int, int, int) {
		x0, y0 := x*ch/1080, y*ch/1080
		if x0 < 0 || y0 < 0 || x0 >= cw || y0 >= ch {
			return -1, 0, 0, 0
		}
		return x0, y0, min((x+w)*ch/1080, cw) - x0, min((y+h)*ch/1080, ch) - y0
	})
}

func grabZone(zone func(cw, ch int) (x, y, w, h int)) *Shot {
	h := gameWindow()
	if h == 0 {
		return nil
	}
	x, y, cw, ch, ok := clientArea(h)
	if !ok {
		return nil
	}
	x0, y0, w, ht := zone(cw, ch)
	if x0 < 0 {
		return nil
	}
	dc, _, _ := pGetDC.Call(0)
	if dc == 0 {
		return nil
	}
	defer pRelDC.Call(0, dc)
	mem, _, _ := pMemDC.Call(dc)
	bmp, _, _ := pBitmap.Call(dc, uintptr(w), uintptr(ht))
	if mem == 0 || bmp == 0 {
		return nil
	}
	defer pDelDC.Call(mem)
	defer pDelObj.Call(bmp)
	old, _, _ := pSelect.Call(mem, bmp)
	r, _, _ := pBlt.Call(mem, 0, 0, uintptr(w), uintptr(ht), dc, uintptr(x+x0), uintptr(y+y0), 0x00CC0020)
	pSelect.Call(mem, old)
	if r == 0 {
		return nil
	}
	hd := bmiHeader{Size: 40, W: int32(w), H: -int32(ht), Planes: 1, Bits: 32}
	buf := make([]byte, w*ht*4)
	n, _, _ := pDIBits.Call(dc, bmp, 0, uintptr(ht), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&hd)), 0)
	if int(n) != ht {
		return nil
	}
	return &Shot{buf, w, ht, ch, x + x0, y + y0}
}

// Position de la souris à l'échelle 1080.
func cursor() (int, int, bool) {
	h := gameWindow()
	if h == 0 {
		return 0, 0, false
	}
	x, y, _, ch, ok := clientArea(h)
	var p point
	r, _, _ := pCursor.Call(uintptr(unsafe.Pointer(&p)))
	if !ok || r == 0 {
		return 0, 0, false
	}
	return (int(p.X) - x) * 1080 / ch, (int(p.Y) - y) * 1080 / ch, true
}
