package main

// Win32 layered window, message loop, timer, tray icon and popup menus.

import (
	"math"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmNull         = 0x0000
	wmCaptureChanged = 0x0215
	wmCancelMode   = 0x001F
	wmDpiChanged   = 0x02E0
	wmNCHitTest    = 0x0084
	nifInfo        = 0x00000010
	niifInfo       = 0x00000001
	idcHand        = 32649
)

type guiState struct {
	w            *World
	hwnd         uintptr
	hInstance    uintptr
	menuEntries  []menuEntry
	memDC        uintptr
	dibBmp       uintptr
	dibOld       uintptr
	dibBits      []byte
	dibW, dibH   int
	trayAdded    bool
	trayIcon     uintptr
	trayOwnIcon  bool
	trayTipShown bool
	timerOn      bool
	timerMs      int
	lastPaintMs  float64
	frameCount   int64
}

// menuEntry is the display data of one owner-drawn popup menu item. The
// 1-based index into guiState.menuEntries is passed to AppendMenuW as the
// item data and handed back in MEASUREITEMSTRUCT / DRAWITEMSTRUCT.
type menuEntry struct {
	label   string
	submenu bool
	marker  bool // reserve a fixed gutter for the single-select marker
	marked  bool // draw '*' in the gutter
}

var wndProcCallback = syscall.NewCallback(wndProc)

func runGUI(w *World) int {
	runtime.LockOSThread()
	g := &guiState{w: w}
	gui = g
	g.timerMs = 0

	hInst := getModuleHandle()
	g.hInstance = hInst
	className := utf16Ptr("WhalePetGoWnd")
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		style:         0,
		lpfnWndProc:   wndProcCallback,
		hInstance:     hInst,
		hCursor:       0,
		lpszClassName: className,
	}
	atom, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		logf("RegisterClassExW failed")
		return 1
	}
	pxW := int32(roundF(w.WinW * w.DPI))
	pxH := int32(roundF(w.WinH * w.DPI))
	pxX := int32(roundF(w.WinLeft * w.DPI))
	pxY := int32(roundF(w.WinTop * w.DPI))
	exStyle := uintptr(wsExLayered | wsExTopmost | wsExToolWin | wsExNoActivate)
	hwnd, _, _ := pCreateWindowExW.Call(exStyle, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(utf16Ptr("DSH Whale Pet (Go)"))),
		uintptr(wsPopup), uintptr(pxX), uintptr(pxY), uintptr(pxW), uintptr(pxH), 0, 0, hInst, 0)
	if hwnd == 0 {
		logf("CreateWindowExW failed: %d", syscall.GetLastError())
		return 1
	}
	g.hwnd = hwnd
	w.Hidden = false

	// Seed present before showing so the first frame is not a white box.
	now := nowMs()
	w.NowMs = now
	w.ReadStateFile()
	w.restoreDockPref(now)
	w.UpdateSimulation(now)
	g.render(now)
	pShowWindow.Call(hwnd, swShowNoActivate)
	logf("showing go pet window")

	g.addTray()
	g.ensureTimer(g.decideInterval())
	g.render(now)

	var msg msg
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	w.Text.close()
	logf("dispatcher exited")
	return 0
}

func wndProc(hwnd, message, wParam, lParam uintptr) uintptr {
	g := gui
	if g == nil {
		r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
		return r
	}
	switch uint32(message) {
	case wmTimer:
		g.onTimer()
		return 0
	case wmMouseMove:
		g.onMouseMove(wParam, lParam)
		return 0
	case wmLButtonDown:
		g.onMouseDown(lParam)
		return 0
	case wmLButtonUp:
		g.onMouseUp(lParam)
		return 0
	case wmRButtonUp:
		g.showContextMenu()
		return 0
	case wmCaptureChanged, wmCancelMode:
		g.onCaptureLost()
		return 0
	case wmKeyDown:
		if wParam == 0x1B {
			if g.w.DockPreview {
				g.w.DockPreview = false
				g.w.DockPreviewEdge = ""
				g.w.DockItems = nil
				g.w.dockWAValid = false
				g.w.WinW, g.w.WinH = WinW, WinH
				g.w.WinLeft, g.w.WinTop = g.w.previewOfficeLeft, g.w.previewOfficeTop
				g.w.Down = false
				g.w.Dragging = false
				pReleaseCapture.Call()
				g.render(g.w.NowMs)
			} else if g.w.DecorMode {
				g.setDecorMode(false)
			}
		}
		return 0
	case wmDpiChanged:
		newDpi := float64(hiword(wParam)) / 96.0
		if newDpi > 0 {
			g.w.DPI = newDpi
			// WM_DPICHANGED: lParam is a POINTER to the suggested window RECT
			// (not a packed loword/hiword coordinate pair — reading it as the
			// latter sent the window to the top-left corner on DPI change).
			if lParam != 0 {
				suggested := (*rect)(unsafe.Pointer(uintptr(lParam)))
				g.w.WinLeft = float64(suggested.Left) / newDpi
				g.w.WinTop = float64(suggested.Top) / newDpi
			}
			// Crossing a monitor seam with a different DPI rescales the drag
			// coordinates mid-drag. Rebase the drag origin onto the suggested
			// rect/cursor so the window keeps following the pointer smoothly.
			if g.w.Down && g.w.Dragging && g.w.DeskDragID < 0 && g.w.PropDragID == "" {
				g.w.DownLeft, g.w.DownTop = g.w.WinLeft, g.w.WinTop
				cp := getCursorPos()
				g.w.DownScreenX, g.w.DownScreenY = cp.X, cp.Y
			}
			g.w.dockWAValid = false
			if g.w.Docked || g.w.DockPreview {
				g.w.layoutDockWindow()
			}
			g.render(g.w.NowMs)
		}
		return 0
	case wmTray:
		ev := uint32(lParam) & 0xffff
		switch ev {
		// NIN_SELECT = WM_USER+0 (0x0400), NIN_KEYSELECT = WM_USER+1,
		// NIN_BALLOONUSERCLICK = WM_USER+5. Do NOT treat NIN_BALLOONSHOW
		// (0x0402) as a click: the hide-to-tray balloon would immediately
		// re-open the window.
		case wmLButtonUp, 0x0400, 0x0401, 0x0405:
			g.showFromTray()
		case wmRButtonUp, 0x007B:
			g.showTrayMenu()
		}
		return 0
	case wmMeasureItem:
		return g.onMeasureMenuItem(lParam)
	case wmDrawItem:
		return g.onDrawMenuItem(lParam)
	case wmClose:
		g.w.savePosition()
		logf("window closing")
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		g.killTimer()
		g.removeTray()
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return r
}

// ---- timer / rendering ---------------------------------------------------

func (g *guiState) decideInterval() int {
	w := g.w
	if w.Docked {
		return 40
	}
	if w.Minimized {
		return 125
	}
	if w.Down || w.Dragging {
		return 40
	}
	if w.DoorMode != "closed" {
		return 40
	}
	if len(w.IdleTrips) > 0 {
		return 40
	}
	for i := range w.Seats {
		s := w.Seats[i]
		if s != nil && (s.Phase == "in" || s.Phase == "out" || s.Phase == "return" || s.Phase == "away" || s.Phase == "linger") {
			if s.Phase == "linger" {
				// cooling down: state only changes at 20s boundary or input;
				// keep the low rate, next tick still counts down dt.
				continue
			}
			return 40
		}
	}
	for i := range w.SubSlots {
		if w.SubSlots[i] != nil {
			return 40
		}
	}
	return 125
}

func (g *guiState) ensureTimer(ms int) {
	if g.timerOn && g.timerMs == ms {
		return
	}
	g.killTimer()
	g.timerMs = ms
	g.timerOn = true
	pSetTimer.Call(g.hwnd, 1, uintptr(ms), 0)
}

func (g *guiState) killTimer() {
	if g.timerOn {
		pKillTimer.Call(g.hwnd, 1)
		g.timerOn = false
	}
}

func (g *guiState) onTimer() {
	w := g.w
	if w.Hidden {
		return
	}
	now := nowMs()
	w.NowMs = now
	w.ReadStateFile()
	if w.Docked {
		w.syncDockItems(now)
		if len(w.DockItems) == 0 && !w.Down {
			w.backToOffice(now)
		}
	} else if w.Minimized {
		// Stay as the little side tab while nothing is active; unfold into the
		// full dock strip as soon as an active whale shows up again.
		w.DockItems = nil
		w.syncDockItems(now)
		if len(w.DockItems) > 0 && !w.Down {
			ol, ot, osaved := w.officeLeft, w.officeTop, w.officeSaved
			edge := w.MinibarEdge
			w.Minimized = false
			if !w.enterDock(edge, w.WinTop, now) {
				// keep the tab if the dock could not be built
				w.Minimized = true
				w.WinW, w.WinH = minibarSizeDip, minibarSizeDip
				w.officeLeft, w.officeTop, w.officeSaved = ol, ot, osaved
			}
		}
	} else {
		w.UpdateSimulation(now)
		if w.emptyMinAt > 0 && now >= w.emptyMinAt {
			w.emptyMinAt = 0
			w.HoverText = ""
			logf("no whales in office; minimizing to tray")
			g.hideToTray()
			return
		}
	}
	want := g.decideInterval()
	if want != g.timerMs || !g.timerOn {
		g.ensureTimer(want)
	}
	g.render(now)
}

func (g *guiState) ensureDIB(w, h int) bool {
	if g.dibBmp != 0 && g.dibW == w && g.dibH == h {
		return true
	}
	if g.memDC == 0 {
		dc, _, _ := pCreateCompatibleDC.Call(0)
		if dc == 0 {
			return false
		}
		g.memDC = dc
	}
	if g.dibBmp != 0 {
		if g.dibOld != 0 {
			pSelectObject.Call(g.memDC, g.dibOld)
		}
		pDeleteObject.Call(g.dibBmp)
		g.dibBmp = 0
		g.dibOld = 0
	}
	var bmi bitmapInfoHeader
	bmi.BiSize = 40
	bmi.BiWidth = int32(w)
	bmi.BiHeight = -int32(h)
	bmi.BiPlanes = 1
	bmi.BiBitCount = 32
	bmi.BiCompression = biRGB
	var bits uintptr
	bmp, _, _ := pCreateDIBSection.Call(g.memDC, uintptr(unsafe.Pointer(&bmi)), uintptr(dibtRGBColors), uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == 0 {
		return false
	}
	old, _, _ := pSelectObject.Call(g.memDC, bmp)
	g.dibBmp = bmp
	g.dibOld = old
	g.dibBits = unsafe.Slice((*byte)(unsafe.Pointer(bits)), w*h*4)
	g.dibW, g.dibH = w, h
	return true
}

func (g *guiState) render(now float64) {
	w := g.w
	if g.hwnd == 0 {
		return
	}
	var canvas *Canvas
	if w.Docked || w.DockPreview {
		canvas = w.ComposeDockFrame(now, w.DPI)
		if w.DockPreview && !w.Docked {
			applyCanvasOpacity(canvas, dockPreviewAlpha)
		}
	} else if w.Minimized {
		canvas = w.ComposeMinibarFrame(now, w.DPI)
	} else {
		canvas = w.ComposeFrame(now, w.DPI)
	}
	if canvas == nil {
		return
	}
	if !g.ensureDIB(canvas.W, canvas.H) {
		return
	}
	// RGBA -> BGRA premultiplied
	dst := g.dibBits
	src := canvas.Pix
	n := canvas.W * canvas.H
	for i := 0; i < n; i++ {
		di := i * 4
		dst[di] = src[di+2]
		dst[di+1] = src[di+1]
		dst[di+2] = src[di]
		dst[di+3] = src[di+3]
	}
	ptDst := point{X: int32(roundF(w.WinLeft * w.DPI)), Y: int32(roundF(w.WinTop * w.DPI))}
	sz := size{CX: int32(canvas.W), CY: int32(canvas.H)}
	ptSrc := point{}
	blend := blendFunction{BlendOp: acSrcOver, BlendFlags: 0, SourceConstantAlpha: 255, AlphaFormat: acSrcAlpha}
	pUpdateLayeredWindow.Call(g.hwnd, 0, uintptr(unsafe.Pointer(&ptDst)), uintptr(unsafe.Pointer(&sz)), g.memDC, uintptr(unsafe.Pointer(&ptSrc)), 0, uintptr(unsafe.Pointer(&blend)), uintptr(ulwAlpha))
	g.lastPaintMs = now
	g.frameCount++
}

// ---- tray -----------------------------------------------------------------

func copyUTF16(dst []uint16, s string) {
	u := syscall.StringToUTF16(s)
	for i := 0; i < len(dst)-1 && i < len(u); i++ {
		dst[i] = u[i]
	}
}

func (g *guiState) addTray() {
	w := g.w
	var icon uintptr
	if w.Assets != nil && w.Assets.TrayIconPath != "" {
		icon, _, _ = pLoadImageW.Call(0, uintptr(unsafe.Pointer(utf16Ptr(w.Assets.TrayIconPath))), imageIcon, 0, 0, lrLoadFromFile|lrDefaultSize)
		if icon != 0 {
			g.trayOwnIcon = true
		}
	}
	if icon == 0 {
		icon, _, _ = pLoadIconW.Call(0, 32512) // IDI_APPLICATION
	}
	g.trayIcon = icon
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.HWnd = g.hwnd
	nid.UID = 1
	nid.UFlags = nifMessage | nifIcon | nifTip
	nid.UCallbackMessage = wmTray
	nid.HIcon = icon
	copyUTF16(nid.SzTip[:], "鲸鱼工位 · 点击重新打开")
	r, _, _ := pShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	if r != 0 {
		g.trayAdded = true
		logf("tray icon ready")
	} else {
		logf("tray icon init failed")
	}
}

func (g *guiState) removeTray() {
	if g.trayAdded {
		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = g.hwnd
		nid.UID = 1
		pShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
		g.trayAdded = false
	}
	if g.trayOwnIcon && g.trayIcon != 0 {
		pDestroyIcon.Call(g.trayIcon)
		g.trayOwnIcon = false
		g.trayIcon = 0
	}
}

func (g *guiState) hideToTray() {
	w := g.w
	w.Hidden = true
	w.emptyMinAt = 0
	w.HoverText = ""
	pShowWindow.Call(g.hwnd, swHide)
	g.killTimer()
	logf("pet hidden to tray")
	if !g.trayTipShown && g.trayAdded {
		g.trayTipShown = true
		var nid notifyIconDataW
		nid.CbSize = uint32(unsafe.Sizeof(nid))
		nid.HWnd = g.hwnd
		nid.UID = 1
		nid.UFlags = nifInfo
		copyUTF16(nid.SzInfo[:], "桌宠已收到托盘，点右下角的小鲸鱼图标就能重新打开。")
		copyUTF16(nid.SzInfoTitle[:], "鲸鱼工位")
		nid.UVersion = 1800
		nid.DwInfoFlags = niifInfo
		pShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	}
}

func (g *guiState) showFromTray() {
	w := g.w
	w.Hidden = false
	pShowWindow.Call(g.hwnd, swShowNoActivate)
	pMoveWindowOrSetWindowPos.Call(g.hwnd, 0xFFFFFFFFFFFFFFF8, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow) // HWND_TOPMOST
	if !g.timerOn {
		g.ensureTimer(g.decideInterval())
	}
	logf("pet shown from tray")
	g.render(w.NowMs)
}

// ---- popup menus ----------------------------------------------------------

const (
	menuFontDip      = 13.0
	menuPadXDip      = 12.0
	menuPadYDip      = 4.0
	menuArrowDip     = 16.0
	menuMinHeightDip = 24.0
	menuMarkerDip    = 14.0
)

// Menu colours: keep the native light "paper" for normal items but replace
// the system highlight blue with the pet's own teal selection colour.
const (
	menuSelBgColor = 0x767E2F // COLORREF (BGR) of #2F7E76
	menuSelText    = 0xFFFFFF
)

func (g *guiState) menuDPI() float64 {
	if g.w != nil && g.w.DPI > 0 {
		return g.w.DPI
	}
	return 1.0
}

func (g *guiState) menuFontOpt() TextOptions {
	return TextOptions{PixelFont: true, SizeDip: menuFontDip}
}

// addMenuEntry registers a menu item's display data and returns the item data
// to pass to AppendMenuW (1-based so 0 stays "no entry").
func (g *guiState) addMenuEntry(label string, submenu bool) uintptr {
	g.menuEntries = append(g.menuEntries, menuEntry{label: label, submenu: submenu})
	return uintptr(len(g.menuEntries))
}

func (g *guiState) appendThemeItem(hMenu, id uintptr, label string, marked bool) {
	g.menuEntries = append(g.menuEntries, menuEntry{label: label, marker: true, marked: marked})
	data := uintptr(len(g.menuEntries))
	pAppendMenuW.Call(hMenu, mfOwnerDraw, id, data)
}

func (g *guiState) appendOwnerItem(hMenu, id uintptr, label string) {
	data := g.addMenuEntry(label, false)
	pAppendMenuW.Call(hMenu, mfOwnerDraw, id, data)
}

func (g *guiState) appendOwnerPopup(hMenu, hSub uintptr, label string) {
	data := g.addMenuEntry(label, true)
	pAppendMenuW.Call(hMenu, mfPopup|mfOwnerDraw, hSub, data)
}

func (g *guiState) menuEntryFor(itemData uintptr) (menuEntry, bool) {
	if itemData == 0 || int(itemData) > len(g.menuEntries) {
		return menuEntry{}, false
	}
	return g.menuEntries[itemData-1], true
}

// onMeasureMenuItem sizes an owner-drawn menu item in device pixels using the
// bundled pixel font, so the menu keeps its compact pixel look at any DPI.
func (g *guiState) onMeasureMenuItem(lParam uintptr) uintptr {
	mi := (*measureItemStruct)(unsafe.Pointer(lParam))
	if mi.CtlType != odtMenu {
		return 0
	}
	e, ok := g.menuEntryFor(mi.ItemData)
	if !ok {
		return 0
	}
	dpi := g.menuDPI()
	opt := g.menuFontOpt()
	tw, th := 0.0, 0.0
	if g.w != nil && g.w.Text != nil {
		tw, th = g.w.Text.measure(0, e.label, 0, dpi, opt)
	}
	textW := int32(roundF(tw * dpi))
	textH := int32(roundF(th * dpi))
	if textW <= 0 {
		textW = int32(roundF(float64(len([]rune(e.label))) * menuFontDip * dpi))
	}
	if textH <= 0 {
		textH = int32(roundF(menuFontDip * dpi))
	}
	padX := int32(roundF(menuPadXDip * dpi))
	arrow := int32(0)
	if e.submenu {
		arrow = int32(roundF(menuArrowDip * dpi))
	}
	marker := int32(0)
	if e.marker {
		marker = int32(roundF(menuMarkerDip * dpi))
	}
	height := int32(roundF(menuMinHeightDip * dpi))
	if textH+int32(roundF(2*menuPadYDip*dpi)) > height {
		height = textH + int32(roundF(2*menuPadYDip*dpi))
	}
	mi.ItemWidth = uint32(padX + marker + textW + padX + arrow)
	mi.ItemHeight = uint32(height)
	return 1
}

// onDrawMenuItem paints one owner-drawn menu item with the bundled Fusion
// Pixel face (non-antialiased) at 13 DIP. Normal items keep the native menu
// paper/text colours; the selection uses the pet's teal instead of system blue.
func (g *guiState) onDrawMenuItem(lParam uintptr) uintptr {
	di := (*drawItemStruct)(unsafe.Pointer(lParam))
	if di.CtlType != odtMenu {
		return 0
	}
	e, ok := g.menuEntryFor(di.ItemData)
	if !ok {
		return 0
	}
	selected := di.ItemState&(odsSelected|odsHotlight) != 0
	disabled := di.ItemState&(odsGrayed|odsDisabled) != 0
	var bgBrush, fg uintptr
	var ownedBrush uintptr
	if selected && !disabled {
		ownedBrush, _, _ = pCreateSolidBrush.Call(uintptr(menuSelBgColor))
		bgBrush = ownedBrush
		fg = uintptr(menuSelText)
	} else {
		bgBrush, _, _ = pGetSysColorBrush.Call(colorMenu)
		if disabled {
			fg, _, _ = pGetSysColor.Call(colorGrayText)
		} else {
			fg, _, _ = pGetSysColor.Call(colorMenuText)
		}
	}
	rc := di.RcItem
	if bgBrush != 0 {
		pFillRect.Call(di.HDC, uintptr(unsafe.Pointer(&rc)), bgBrush)
	}
	dpi := g.menuDPI()
	opt := g.menuFontOpt()
	padX := roundF(menuPadXDip * dpi)
	arrow := 0.0
	if e.submenu {
		arrow = menuArrowDip * dpi
	}
	marker := 0.0
	if e.marker {
		marker = menuMarkerDip * dpi
	}
	textRc := rect{
		Left:   rc.Left + int32(padX+marker),
		Top:    rc.Top,
		Right:  rc.Right - int32(padX+arrow),
		Bottom: rc.Bottom,
	}
	if g.w != nil && g.w.Text != nil {
		if hfont := g.w.Text.font(opt, dpi); hfont != 0 {
			old, _, _ := pSelectObject.Call(di.HDC, hfont)
			pSetBkMode.Call(di.HDC, 1) // TRANSPARENT
			pSetTextColor.Call(di.HDC, fg)
			if e.marker && e.marked {
				starRc := rect{Left: rc.Left + int32(padX), Top: rc.Top, Right: rc.Left + int32(padX+marker), Bottom: rc.Bottom}
				star := syscall.StringToUTF16("*")
				if len(star) > 1 {
					pDrawTextW.Call(di.HDC,
						uintptr(unsafe.Pointer(&star[0])), uintptr(len(star)-1),
						uintptr(unsafe.Pointer(&starRc)), uintptr(textFlags(opt)|dtVCenter))
				}
			}
			u16 := syscall.StringToUTF16(e.label)
			if len(u16) > 1 {
				pDrawTextW.Call(di.HDC,
					uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1),
					uintptr(unsafe.Pointer(&textRc)), uintptr(textFlags(opt)|dtVCenter))
			}
			pSelectObject.Call(di.HDC, old)
		}
	}
	if ownedBrush != 0 {
		pDeleteObject.Call(ownedBrush)
	}
	return 1
}

func (g *guiState) showContextMenu() {
	w := g.w
	hMenu, _, _ := pCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer pDestroyMenu.Call(hMenu)
	g.menuEntries = g.menuEntries[:0]
	if w.Minimized {
		g.appendOwnerItem(hMenu, 6, "回到工位")
		g.appendOwnerItem(hMenu, 5, "收起桌宠（托盘）")
		pt := getCursorPos()
		pSetForegroundWindow.Call(g.hwnd)
		cmd, _, _ := pTrackPopupMenuEx.Call(hMenu, tpmRightButton|tpmReturnCmd, uintptr(uint32(pt.X)), uintptr(uint32(pt.Y)), g.hwnd, 0)
		pPostMessageW.Call(g.hwnd, wmNull, 0, 0)
		g.handleMenuCommand(int(cmd))
		return
	}
	if w.Docked {
		g.appendOwnerItem(hMenu, 6, "回到工位")
		g.appendOwnerItem(hMenu, 5, "收起桌宠（托盘）")
		pt := getCursorPos()
		pSetForegroundWindow.Call(g.hwnd)
		cmd, _, _ := pTrackPopupMenuEx.Call(hMenu, tpmRightButton|tpmReturnCmd, uintptr(uint32(pt.X)), uintptr(uint32(pt.Y)), g.hwnd, 0)
		pPostMessageW.Call(g.hwnd, wmNull, 0, 0)
		g.handleMenuCommand(int(cmd))
		return
	}
	hSub, _, _ := pCreatePopupMenu.Call()
	for i, key := range ThemeOrder {
		g.appendThemeItem(hSub, uintptr(100+i), ThemeLabels[key], key == w.ThemeChoice)
	}
	g.appendOwnerPopup(hMenu, hSub, "主题")
	decorLabel := "装修模式"
	if w.DecorMode {
		decorLabel = "完成装修"
	}
	g.appendOwnerItem(hMenu, 1, decorLabel)
	if w.DecorMode {
		g.appendOwnerItem(hMenu, 2, "摆件归位")
		g.appendOwnerItem(hMenu, 3, "工位归位")
	}
	g.appendOwnerItem(hMenu, 4, "回到右下角")
	g.appendOwnerItem(hMenu, 5, "收起桌宠（托盘）")

	pt := getCursorPos()
	pSetForegroundWindow.Call(g.hwnd)
	cmd, _, _ := pTrackPopupMenuEx.Call(hMenu, tpmRightButton|tpmReturnCmd, uintptr(uint32(pt.X)), uintptr(uint32(pt.Y)), g.hwnd, 0)
	pPostMessageW.Call(g.hwnd, wmNull, 0, 0)
	g.handleMenuCommand(int(cmd))
}

func (g *guiState) showTrayMenu() {
	hMenu, _, _ := pCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer pDestroyMenu.Call(hMenu)
	g.menuEntries = g.menuEntries[:0]
	g.appendOwnerItem(hMenu, 201, "显示鲸鱼工位")
	g.appendOwnerItem(hMenu, 202, "回到右下角")
	pAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	g.appendOwnerItem(hMenu, 203, "退出桌宠（彻底）")
	pt := getCursorPos()
	pSetForegroundWindow.Call(g.hwnd)
	cmd, _, _ := pTrackPopupMenuEx.Call(hMenu, tpmRightButton|tpmReturnCmd, uintptr(uint32(pt.X)), uintptr(uint32(pt.Y)), g.hwnd, 0)
	pPostMessageW.Call(g.hwnd, wmNull, 0, 0)
	g.handleMenuCommand(int(cmd))
}

func (g *guiState) handleMenuCommand(cmd int) {
	w := g.w
	now := nowMs()
	switch {
	case cmd >= 100 && cmd < 100+len(ThemeOrder):
		w.setThemeChoice(ThemeOrder[cmd-100], time.Now())
		g.render(now)
	case cmd == 1:
		g.setDecorMode(!w.DecorMode)
	case cmd == 2:
		w.resetProps()
		g.render(now)
	case cmd == 3:
		w.ResetStations(now)
		g.render(now)
	case cmd == 4:
		g.resetPosition()
	case cmd == 5:
		g.hideToTray()
	case cmd == 6:
		if w.Minimized {
			w.restoreFromMinibar(now, math.NaN(), math.NaN())
		} else {
			w.backToOffice(now)
		}
		g.ensureTimer(g.decideInterval())
		g.render(now)
	case cmd == 201:
		g.showFromTray()
	case cmd == 202:
		g.resetPosition()
		g.showFromTray()
	case cmd == 203:
		w.savePosition()
		logf("tray exit requested")
		pDestroyWindow.Call(g.hwnd)
	}
}

func (g *guiState) resetPosition() {
	w := g.w
	if w.Minimized {
		w.Minimized = false
		w.WinW, w.WinH = WinW, WinH
	}
	if w.Docked {
		w.Docked = false
		w.DockItems = nil
		w.WinW, w.WinH = WinW, WinH
		w.removeDockPref()
	}
	w.WinLeft, w.WinTop = w.defaultPosition()
	w.savePosition()
	g.render(w.NowMs)
}

// applyCanvasOpacity scales a premultiplied RGBA canvas by alpha (used for
// the semi-transparent dock drag preview).
func applyCanvasOpacity(c *Canvas, alpha float64) {
	if c == nil || alpha >= 1 {
		return
	}
	if alpha < 0 {
		alpha = 0
	}
	for i := 0; i+3 < len(c.Pix); i += 4 {
		c.Pix[i] = byte(float64(c.Pix[i])*alpha + 0.5)
		c.Pix[i+1] = byte(float64(c.Pix[i+1])*alpha + 0.5)
		c.Pix[i+2] = byte(float64(c.Pix[i+2])*alpha + 0.5)
		c.Pix[i+3] = byte(float64(c.Pix[i+3])*alpha + 0.5)
	}
}

func (g *guiState) setDecorMode(on bool) {
	w := g.w
	if w.DockPreview {
		w.cancelDockPreview()
	}
	w.DecorMode = on
	logf("decor mode=%v", on)
	w.Down = false
	w.Dragging = false
	w.DeskDragID = -1
	w.DeskDragging = false
	w.PropDragID = ""
	w.PropDragging = false
	w.SlotTarget = -1
	w.StationValidSlots = nil
	w.StationTargetSlots = nil
	g.render(w.NowMs)
}
