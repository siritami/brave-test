package main

// Window creation and message pump. Borderless resizable window with a custom
// title area, dark GDI+ rendering, no cgo.

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	gApp                        *app
	curArrow, curIBeam, curHand uintptr
)

func wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	a := gApp
	if a == nil {
		r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
		return r
	}
	switch msg {
	case wmNcHitTest:
		x, y := mousePos(lp)
		pc := screenToClient(hwnd, point{x, y})
		var rc rect
		pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		b := dp(6)
		leftEdge := pc.x < b
		rightEdge := pc.x >= rc.right-b
		topEdge := pc.y < b
		bottomEdge := pc.y >= rc.bottom-b
		switch {
		case topEdge && leftEdge:
			return htTopLeft
		case topEdge && rightEdge:
			return htTopRight
		case bottomEdge && leftEdge:
			return htBottomLeft
		case bottomEdge && rightEdge:
			return htBottomRight
		case leftEdge:
			return htLeft
		case rightEdge:
			return htRight
		case topEdge:
			return htTop
		case bottomEdge:
			return htBottom
		}
		if pc.y < dp(70) {
			return htCaption
		}
		return htClient

	case wmGetMinMaxInfo:
		mmi := (*minMaxInfo)(uintptrToPointer(lp))
		mmi.ptMinTrackSize = point{dp(880), dp(700)}
		return 0

	case wmEraseBkgnd:
		return 1

	case wmPaint:
		var ps paintStruct
		hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			var rc rect
			pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			mem, bmp, old := allocBackBuffer(hdc, rc.right, rc.bottom)
			if mem != 0 {
				a.paint(mem, rc.right, rc.bottom)
				pBitBlt.Call(hdc, 0, 0, uintptr(rc.right), uintptr(rc.bottom), mem, 0, 0, srccopy)
			}
			freeBackBuffer(mem, bmp, old)
			pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0

	case wmSize:
		a.invalidate()
		return 0

	case wmTimer:
		switch wp {
		case 1:
			a.poll()
		case 2:
			a.caretOn = !a.caretOn
			a.invalidate()
		}
		return 0

	case wmSetFocus:
		a.caretOn = true
		if a.editFocused {
			a.startCaretTimer()
		}
		a.invalidate()
		return 0

	case wmKillFocus:
		a.stopCaretTimer()
		a.caretOn = false
		a.invalidate()
		return 0

	case wmMouseMove:
		x, y := mousePos(lp)
		a.onMouseMove(x, y)
		tme := trackMouseEvent{cbSize: uint32(unsafe.Sizeof(trackMouseEvent{})), dwFlags: tmeLeave, hwndTrack: hwnd}
		pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
		return 0

	case wmMouseLeave:
		a.hover = hitNone
		a.invalidate()
		return 0

	case wmLButtonDown:
		x, y := mousePos(lp)
		a.onLButtonDown(x, y)
		return 0

	case wmLButtonUp:
		x, y := mousePos(lp)
		a.onLButtonUp(x, y)
		return 0

	case wmMouseWheel:
		delta := int32(int16((wp >> 16) & 0xFFFF))
		a.onMouseWheel(delta)
		return 0

	case wmKeyDown:
		a.onKeyDown(int32(wp))
		return 0

	case wmChar:
		a.onChar(rune(wp))
		return 0

	case wmDpiChanged:
		if newDpi := int32(wp & 0xFFFF); newDpi > 0 {
			rebuildFonts(newDpi)
		}
		if lp != 0 {
			r := (*rect)(uintptrToPointer(lp))
			pSetWindowPos.Call(hwnd, 0,
				uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()),
				swpNoZOrder)
		}
		a.invalidate()
		return 0

	case wmClose:
		a.shutdown()
		pDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		a.stopCaretTimer()
		pKillTimer.Call(hwnd, 1)
		destroyFonts()
		shutdownGDIPlus()
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func enableDpiAwareness() {
	if procAddr(pSetDpiAwareness) != 0 {
		// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 == -4
		if r, _, _ := pSetDpiAwareness.Call(^uintptr(3)); r != 0 {
			return
		}
	}
	pSetProcessDpiAware.Call()
}

func systemDpi() int32 {
	if procAddr(pGetDpiForSystem) != 0 {
		if dpi, _, _ := pGetDpiForSystem.Call(); dpi != 0 {
			return int32(dpi)
		}
	}
	return 96
}

func main() {
	runtime.LockOSThread()

	enableDpiAwareness()
	if !initGDIPlus() {
		messageBox(0, "GDI+ could not be initialised.", "TuiBrave", mbOK|mbIconError)
		return
	}

	gDpi = systemDpi()
	curArrow, _, _ = pLoadCursor.Call(0, idcArrow)
	curIBeam, _, _ = pLoadCursor.Call(0, idcIBeam)
	curHand, _, _ = pLoadCursor.Call(0, idcHand)

	a := newApp()
	gApp = a

	className := utf16ptr("TuiBraveWindow")
	inst, _, _ := pGetModule.Call(0)
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		style:         csHRedraw | csVRedraw,
		lpfnWndProc:   windows.NewCallback(wndProc),
		hInstance:     inst,
		hCursor:       curArrow,
		lpszClassName: className,
	}
	if atom, _, err := pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		messageBox(0, "Could not register the window class: "+err.Error(), "TuiBrave", mbOK|mbIconError)
		return
	}

	w, h := dp(980), dp(840)
	sw, _, _ := pGetSystemMetrics.Call(smCXScreen)
	sh, _, _ := pGetSystemMetrics.Call(smCYScreen)
	x := (int32(sw) - w) / 2
	y := (int32(sh) - h) / 2
	if y < 0 {
		y = 0
	}
	hwnd, _, err := pCreateWindowEx.Call(
		wsExAppWindow,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16ptr("TuiBrave"))),
		wsPopup|wsThickFrame|wsMinimize|wsMaximize|wsSysMenu,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		0, 0, inst, 0,
	)
	if hwnd == 0 {
		messageBox(0, "Could not create the window: "+err.Error(), "TuiBrave", mbOK|mbIconError)
		return
	}
	a.hwnd = hwnd

	rebuildFonts(getDpi(hwnd))
	corner := int32(dwmcpRound)
	pDwmSetWindowAttr.Call(hwnd, dwmwaWindowCornerPreference, uintptr(unsafe.Pointer(&corner)), 4)

	a.bootstrap()
	pShowWindow.Call(hwnd, swShow)
	user32.NewProc("UpdateWindow").Call(hwnd)
	pSetTimer.Call(hwnd, 1, 500, 0)

	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
