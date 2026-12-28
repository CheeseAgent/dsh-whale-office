package main

// Minimal Win32 bindings via the standard library (no golang.org/x/sys).
// Only what the desktop pet needs: layered window, timers, tray icon, popup
// menu, cursor/window positioning, DPI, and GDI+ text rendering.

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdiplus  = syscall.NewLazyDLL("gdiplus.dll")

	pRegisterClassExW        = user32.NewProc("RegisterClassExW")
	pUnregisterClassW        = user32.NewProc("UnregisterClassW")
	pCreateWindowExW         = user32.NewProc("CreateWindowExW")
	pDefWindowProcW          = user32.NewProc("DefWindowProcW")
	pGetMessageW             = user32.NewProc("GetMessageW")
	pTranslateMessage        = user32.NewProc("TranslateMessage")
	pDispatchMessageW        = user32.NewProc("DispatchMessageW")
	pPostQuitMessage         = user32.NewProc("PostQuitMessage")
	pDestroyWindow           = user32.NewProc("DestroyWindow")
	pShowWindow              = user32.NewProc("ShowWindow")
	pUpdateWindow            = user32.NewProc("UpdateWindow")
	pSetTimer                = user32.NewProc("SetTimer")
	pKillTimer               = user32.NewProc("KillTimer")
	pGetCursorPos            = user32.NewProc("GetCursorPos")
	pSetCapture              = user32.NewProc("SetCapture")
	pReleaseCapture          = user32.NewProc("ReleaseCapture")
	pGetDpiForWindow         = user32.NewProc("GetDpiForWindow")
	pSetProcessDpiAwareness  = user32.NewProc("SetProcessDpiAwarenessContext")
	pMonitorFromWindow       = user32.NewProc("MonitorFromWindow")
	pGetMonitorInfoW         = user32.NewProc("GetMonitorInfoW")
	pEnumDisplayMonitors     = user32.NewProc("EnumDisplayMonitors")
	pGetWindowRect           = user32.NewProc("GetWindowRect")
	pMoveWindowOrSetWindowPos = user32.NewProc("SetWindowPos")
	pSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	pTrackPopupMenuEx        = user32.NewProc("TrackPopupMenuEx")
	pCreatePopupMenu         = user32.NewProc("CreatePopupMenu")
	pAppendMenuW             = user32.NewProc("AppendMenuW")
	pDestroyMenu             = user32.NewProc("DestroyMenu")
	pFillRect                = user32.NewProc("FillRect")
	pGetSysColor             = user32.NewProc("GetSysColor")
	pGetSysColorBrush        = user32.NewProc("GetSysColorBrush")
	pDrawFrameControl        = user32.NewProc("DrawFrameControl")
	pGetMessagePos           = user32.NewProc("GetMessagePos")
	pGetSystemMetrics        = user32.NewProc("GetSystemMetrics")
	pLoadCursorW             = user32.NewProc("LoadCursorW")
	pSetCursor               = user32.NewProc("SetCursor")
	pLoadImageW              = user32.NewProc("LoadImageW")
	pDestroyIcon             = user32.NewProc("DestroyIcon")
	pSetCursorPos            = user32.NewProc("SetCursorPos")
	pGetKeyState             = user32.NewProc("GetKeyState")
	pCallWindowProcW         = user32.NewProc("CallWindowProcW")
	pIsWindowVisible         = user32.NewProc("IsWindowVisible")
	pGetForegroundWindow     = user32.NewProc("GetForegroundWindow")
)

var (
	pCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	pCreateSolidBrush       = gdi32.NewProc("CreateSolidBrush")
	pCreateDIBSection       = gdi32.NewProc("CreateDIBSection")
	pSelectObject           = gdi32.NewProc("SelectObject")
	pDeleteObject           = gdi32.NewProc("DeleteObject")
	pDeleteDC               = gdi32.NewProc("DeleteDC")
	pGetDeviceCaps          = gdi32.NewProc("GetDeviceCaps")
	pGetStockObject         = gdi32.NewProc("GetStockObject")

	pUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	pGetDC               = user32.NewProc("GetDC")
	pReleaseDC           = user32.NewProc("ReleaseDC")

	pShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")

	pGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	pGetCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")
)

const (
	wsPopup       = 0x80000000
	wsExTopmost   = 0x00000008
	wsExToolWin   = 0x00000080
	wsExLayered   = 0x00080000
	wsExNoActivate = 0x08000000
	swShowNoActivate = 4
	swHide        = 0
	acSrcOver     = 0x00
	acSrcAlpha    = 0x01
	ulwAlpha      = 0x02

	wmDestroy = 0x0002
	wmClose   = 0x0010
	wmTimer   = 0x0113
	wmKeyDown = 0x0100
	wmMouseMove = 0x0200
	wmLButtonDown = 0x0201
	wmLButtonUp   = 0x0202
	wmRButtonUp   = 0x0205
	wmRButtonDown = 0x0204

	wmApp       = 0x8000
	wmTray      = wmApp + 1
	wmCommand   = 0x0111
	wmContextMenu = 0x007B
	wmDisplayChange = 0x007E
	wmDrawItem    = 0x002B
	wmMeasureItem = 0x002C

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	mfString    = 0x00000000
	mfChecked   = 0x00000008
	mfPopup     = 0x00000010
	mfGrayed    = 0x00000001
	mfSeparator = 0x00000800
	mfOwnerDraw = 0x00000100
	tpmRightButton = 0x0002
	tpmBottomAlign = 0x0020
	tpmReturnCmd   = 0x0100

	imageIcon    = 1
	lrLoadFromFile = 0x00000010
	lrDefaultSize = 0x00000040

	swpNoZOrder  = 0x0004
	swpNoActivate = 0x0010
	swpNoSize    = 0x0001
	swpNoMove    = 0x0002
	swpShowWindow = 0x0040

	idcArrow = 32512

	dibtRGBColors = 0
	biRGB         = 0

	// Owner-drawn menu items (WM_MEASUREITEM / WM_DRAWITEM).
	odtMenu             = 1
	odsSelected         = 0x0001
	odsGrayed           = 0x0002
	odsDisabled         = 0x0004
	odsHotlight         = 0x0080
	colorMenu           = 4
	colorMenuText       = 7
	colorHighlight      = 13
	colorHighlightText  = 14
	colorGrayText       = 17
	dfcMenu             = 2
	dfcsMenuArrow       = 0x0000
)

type measureItemStruct struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemWidth  uint32
	ItemHeight uint32
	ItemData   uintptr
}

type drawItemStruct struct {
	CtlType    uint32
	CtlID      uint32
	ItemID     uint32
	ItemAction uint32
	ItemState  uint32
	HwndItem   uintptr
	HDC        uintptr
	RcItem     rect
	ItemData   uintptr
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct{ X, Y int32 }
type size struct{ CX, CY int32 }
type rect struct{ Left, Top, Right, Bottom int32 }

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	LPrivate uint32
}

type bitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

type blendFunction struct {
	BlendOp             byte
	BlendFlags          byte
	SourceConstantAlpha byte
	AlphaFormat         byte
}

type notifyIconDataW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         [16]byte
	HBalloonIcon     uintptr
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor rect
	RcWork    rect
	DwFlags   uint32
}

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type gdiplusStartupInput struct {
	GdiplusVersion           uint32
	DebugEventCallback       uintptr
	SuppressBackgroundThread int32
	SuppressExternalCodecs   int32
}

func utf16Ptr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		// fall back to a NUL pointer; callers only pass our own strings
		z := uint16(0)
		return &z
	}
	return p
}

func wstr(s string) string { return s } // placeholder for readability

func loword(v uintptr) int { return int(int16(v & 0xffff)) }
func hiword(v uintptr) int { return int(int16((v >> 16) & 0xffff)) }

func getCursorPos() point {
	var p point
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

func getModuleHandle() uintptr {
	h, _, _ := pGetModuleHandleW.Call(0)
	return h
}

func screenToClientWork(hwnd uintptr) (int, int) {
	// not needed yet; cursor position is used for window moves
	return 0, 0
}
