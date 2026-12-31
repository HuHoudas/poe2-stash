package main

import (
	"os/exec"
	"runtime"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

var (
	u32     = syscall.NewLazyDLL("user32.dll")
	k32     = syscall.NewLazyDLL("kernel32.dll")
	pSeq    = u32.NewProc("GetClipboardSequenceNumber")
	pOpen   = u32.NewProc("OpenClipboard")
	pClose  = u32.NewProc("CloseClipboard")
	pGet    = u32.NewProc("GetClipboardData")
	pBeep   = u32.NewProc("MessageBeep")
	pBox    = u32.NewProc("MessageBoxW")
	pLock   = k32.NewProc("GlobalLock")
	pUnlock = k32.NewProc("GlobalUnlock")
	pSize   = k32.NewProc("GlobalSize")
	pMove   = k32.NewProc("RtlMoveMemory")
)

// Lecture seule du presse-papiers : rien n'est envoyé au jeu.
func watchClipboard(on func(string)) {
	runtime.LockOSThread()
	last, _, _ := pSeq.Call()
	for {
		time.Sleep(80 * time.Millisecond)
		seq, _, _ := pSeq.Call()
		if seq == last {
			continue
		}
		s, ok := readClip()
		if !ok {
			continue // occupé par un autre programme : on réessaie
		}
		last = seq
		if s != "" {
			on(s)
		}
	}
}

func readClip() (string, bool) {
	if r, _, _ := pOpen.Call(0); r == 0 {
		return "", false
	}
	defer pClose.Call()
	h, _, _ := pGet.Call(13) // CF_UNICODETEXT
	if h == 0 {
		return "", true
	}
	size, _, _ := pSize.Call(h)
	if size < 2 || size > 200000 {
		return "", true
	}
	p, _, _ := pLock.Call(h)
	if p == 0 {
		return "", true
	}
	defer pUnlock.Call(h)
	buf := make([]uint16, size/2)
	pMove.Call(uintptr(unsafe.Pointer(&buf[0])), p, uintptr(len(buf)*2))
	for i, c := range buf {
		if c == 0 {
			buf = buf[:i]
			break
		}
	}
	return string(utf16.Decode(buf)), true
}

func beep(ok bool) {
	k := uintptr(0x40)
	if !ok {
		k = 0x30
	}
	pBeep.Call(k)
}

func openBrowser(u string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", u).Start()
}

func fatal(msg string) {
	t, _ := syscall.UTF16PtrFromString(msg)
	c, _ := syscall.UTF16PtrFromString("Valeur du stash PoE 2")
	pBox.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x10)
}
