package main

import (
	"image"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	pRegister  = u32.NewProc("RegisterClassExW")
	pCreateWin = u32.NewProc("CreateWindowExW")
	pDefProc   = u32.NewProc("DefWindowProcW")
	pShowWin   = u32.NewProc("ShowWindow")
	pSetPos    = u32.NewProc("SetWindowPos")
	pPeek      = u32.NewProc("PeekMessageW")
	pTranslate = u32.NewProc("TranslateMessage")
	pDispatch  = u32.NewProc("DispatchMessageW")
	pLayered   = u32.NewProc("UpdateLayeredWindow")
	pAffinity  = u32.NewProc("SetWindowDisplayAffinity")
	pModule    = k32.NewProc("GetModuleHandleW")
	pSection   = g32.NewProc("CreateDIBSection")
)

type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	IconSm                             uintptr
}
type winMsg struct {
	Hwnd           uintptr
	Message        uint32
	WParam, LParam uintptr
	Time           uint32
	X, Y           int32
	Private        uint32
}
type overlayCmd struct {
	img  *image.RGBA // nil : cacher
	x, y int
}

// Fenêtre transparente au-dessus du jeu : les clics la traversent et elle ne prend jamais le clavier.
type overlay struct {
	tags bool // faux si Windows ne sait pas l'exclure de nos captures
	ch   chan overlayCmd
}

func newOverlay() *overlay {
	o := &overlay{ch: make(chan overlayCmd, 8)}
	ready := make(chan bool)
	go o.run(ready)
	o.tags = <-ready
	return o
}
func (o *overlay) hide()                        { o.send(overlayCmd{}) }
func (o *overlay) show(m *image.RGBA, x, y int) { o.send(overlayCmd{m, x, y}) }
func (o *overlay) send(c overlayCmd) {
	select {
	case o.ch <- c:
	default:
	}
}

func (o *overlay) run(ready chan bool) {
	runtime.LockOSThread()
	inst, _, _ := pModule.Call(0)
	name, _ := syscall.UTF16PtrFromString("PoE2StashValeurPrix")
	wc := wndClass{Proc: pDefProc.Addr(), Instance: inst, Name: name}
	wc.Size = uint32(unsafe.Sizeof(wc))
	pRegister.Call(uintptr(unsafe.Pointer(&wc)))
	// LAYERED | TRANSPARENT | TOPMOST | TOOLWINDOW | NOACTIVATE, style POPUP
	hwnd, _, _ := pCreateWin.Call(0x80000|0x20|0x8|0x80|0x08000000, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)),
		0x80000000, 0, 0, 1, 1, 0, 0, inst, 0)
	excluded := uintptr(0)
	if hwnd != 0 && pAffinity.Find() == nil {
		excluded, _, _ = pAffinity.Call(hwnd, 0x11) // WDA_EXCLUDEFROMCAPTURE
	}
	ready <- excluded != 0
	var m winMsg
	for {
		for {
			if r, _, _ := pPeek.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, 1); r == 0 {
				break
			}
			pTranslate.Call(uintptr(unsafe.Pointer(&m)))
			pDispatch.Call(uintptr(unsafe.Pointer(&m)))
		}
		select {
		case c := <-o.ch:
			if hwnd == 0 {
				continue
			}
			if c.img == nil {
				pShowWin.Call(hwnd, 0)
			} else if paint(hwnd, c) {
				pShowWin.Call(hwnd, 4)                                    // sans l'activer
				pSetPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x1|0x2|0x10) // au premier plan
			}
		case <-time.After(30 * time.Millisecond):
		}
	}
}

func paint(hwnd uintptr, c overlayCmd) bool {
	w, h := c.img.Rect.Dx(), c.img.Rect.Dy()
	scr, _, _ := pGetDC.Call(0)
	if scr == 0 {
		return false
	}
	defer pRelDC.Call(0, scr)
	mem, _, _ := pMemDC.Call(scr)
	if mem == 0 {
		return false
	}
	defer pDelDC.Call(mem)
	hd := bmiHeader{Size: 40, W: int32(w), H: -int32(h), Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	bmp, _, _ := pSection.Call(mem, uintptr(unsafe.Pointer(&hd)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return false
	}
	defer pDelObj.Call(bmp)
	dst := unsafe.Slice((*byte)(bits), w*h*4)
	for i := 0; i+3 < len(dst) && i+3 < len(c.img.Pix); i += 4 { // RGBA prémultiplié -> BGRA
		dst[i], dst[i+1], dst[i+2], dst[i+3] = c.img.Pix[i+2], c.img.Pix[i+1], c.img.Pix[i], c.img.Pix[i+3]
	}
	old, _, _ := pSelect.Call(mem, bmp)
	defer pSelect.Call(mem, old)
	pos, zero := point{int32(c.x), int32(c.y)}, point{}
	size := point{int32(w), int32(h)}
	blend := [4]byte{0, 0, 255, 1} // SRC_OVER, opacité pleine, alpha par pixel
	r, _, _ := pLayered.Call(hwnd, scr, uintptr(unsafe.Pointer(&pos)), uintptr(unsafe.Pointer(&size)), mem,
		uintptr(unsafe.Pointer(&zero)), 0, uintptr(unsafe.Pointer(&blend)), 2)
	return r != 0
}
