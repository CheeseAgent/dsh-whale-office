package main

// Platform helpers shared by the window layer: DPI awareness, position
// persistence, host liveness, "open session" HTTP call and Win32 activation.

import (
	"encoding/json"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	pSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	pGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	pMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	pSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	pPostMessageW                  = user32.NewProc("PostMessageW")
	pEnumWindows                   = user32.NewProc("EnumWindows")
	pGetWindowTextW                = user32.NewProc("GetWindowTextW")
	pIsWindowVisibleAPI            = user32.NewProc("IsWindowVisible")
	pIsIconicAPI                   = user32.NewProc("IsIconic")
	pSetForegroundWindowAPI        = user32.NewProc("SetForegroundWindow")

	pOpenProcess        = kernel32.NewProc("OpenProcess")
	pGetExitCodeProcess = kernel32.NewProc("GetExitCodeProcess")
	pCloseHandle        = kernel32.NewProc("CloseHandle")

	pLoadIconW = user32.NewProc("LoadIconW")
)

// gui is non-nil only in interactive window mode (nil in debug renders).
var gui *guiState

func enableDPIAwareness() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	r, _, _ := pSetProcessDpiAwarenessContext.Call(^uintptr(3))
	if r == 0 {
		user32.NewProc("SetProcessDPIAware").Call()
	}
}

// primaryDPI returns the system DPI scale factor (1.0 at 96 DPI).
func primaryDPI() float64 {
	dpi, _, _ := pGetDpiForSystem.Call()
	if dpi == 0 {
		dpi = 96
	}
	return float64(dpi) / 96.0
}

func (w *World) positionPath() string {
	return filepath.Join(w.LaDataDir, "position.json")
}

// defaultPosition = primary work area bottom-right minus window size and 24
// DIP margin (same formula as Get-DefaultPosition).
func (w *World) defaultPosition() (float64, float64) {
	var rc rect
	ok, _, _ := pSystemParametersInfoW.Call(0x0030, 0, uintptr(unsafe.Pointer(&rc)), 0)
	scale := w.DPI
	if scale <= 0 {
		scale = 1
	}
	if ok == 0 || rc.Right <= rc.Left {
		return 1200, 620
	}
	waRight := float64(rc.Right) / scale
	waBottom := float64(rc.Bottom) / scale
	return waRight - w.WinW - 24.0, waBottom - w.WinH - 24.0
}

// centerOnSomeMonitor validates a DIP centre against the nearest monitor's
// work area (physical -> DIP using the primary scale, like Load-Position).
func (w *World) centerOnSomeMonitor(cx, cy float64) bool {
	scale := w.DPI
	if scale <= 0 {
		scale = 1
	}
	px := int32(math.Round(cx * scale))
	py := int32(math.Round(cy * scale))
	hm, _, _ := pMonitorFromPoint.Call(packPoint(px, py), 2) // MONITOR_DEFAULTTONEAREST
	if hm == 0 {
		return true // cannot verify; accept
	}
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	r, _, _ := pGetMonitorInfoW.Call(hm, uintptr(unsafe.Pointer(&mi)))
	if r == 0 {
		return true
	}
	left := float64(mi.RcWork.Left) / scale
	top := float64(mi.RcWork.Top) / scale
	right := float64(mi.RcWork.Right) / scale
	bottom := float64(mi.RcWork.Bottom) / scale
	return cx >= left && cx <= right && cy >= top && cy <= bottom
}

func (w *World) loadPosition() {
	dl, dt := w.defaultPosition()
	w.WinLeft, w.WinTop = dl, dt
	raw, err := os.ReadFile(w.positionPath())
	if err != nil {
		return
	}
	raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
	var saved struct {
		Left *float64 `json:"left"`
		Top  *float64 `json:"top"`
	}
	if json.Unmarshal(raw, &saved) != nil || saved.Left == nil || saved.Top == nil {
		return
	}
	l, t := *saved.Left, *saved.Top
	if math.IsNaN(l) || math.IsNaN(t) || math.IsInf(l, 0) || math.IsInf(t, 0) {
		return
	}
	cx := l + w.WinW/2.0
	cy := t + w.WinH/2.0
	if w.centerOnSomeMonitor(cx, cy) {
		w.WinLeft, w.WinTop = l, t
	}
}

func (w *World) savePosition() {
	out := map[string]float64{"left": round2(w.WinLeft), "top": round2(w.WinTop)}
	raw, err := json.Marshal(out)
	if err != nil {
		return
	}
	if err := w.saveDataFile("position.json", raw); err != nil {
		logf("position save failed: %v", err)
	}
}

// IsHostAlive reports whether the DSH host process is still running.
func (w *World) IsHostAlive() bool {
	if w.Cfg.HostPID <= 0 || w.Cfg.DebugRenderPath != "" {
		return true
	}
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(uint32(w.Cfg.HostPID)))
	if h == 0 {
		return true
	}
	defer pCloseHandle.Call(h)
	var code uint32
	r, _, _ := pGetExitCodeProcess.Call(h, uintptr(unsafe.Pointer(&code)))
	if r == 0 {
		return true
	}
	return code == 259 // STILL_ACTIVE
}

// RequestQuit closes the pet cleanly; a no-op in one-shot debug renders.
func (w *World) RequestQuit() {
	if gui == nil || gui.hwnd == 0 {
		return
	}
	pPostMessageW.Call(gui.hwnd, uintptr(wmClose), 0, 0)
}

// openSession asks the DSH bridge to open the clicked session and brings the
// Harness main window forward (explicit user click only).
func (w *World) openSession(id string) {
	bridge := w.Cfg.BridgeURL
	if bridge == "" {
		return
	}
	go func() {
		client := http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get(bridge + "/open?id=" + url.QueryEscape(id))
		if err != nil {
			logf("open requested for %s failed: %v", id, err)
			return
		}
		_ = resp.Body.Close()
		logf("open requested for %s -> HTTP %d", id, resp.StatusCode)
		activateHarnessWindow()
	}()
}

var (
	harnessTitle = "DeepSeek Harness"
	harnessHwnd  uintptr
)

var enumWndProc = syscall.NewCallback(func(hwnd, lParam uintptr) uintptr {
	var buf [256]uint16
	n, _, _ := pGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 256)
	if n > 0 {
		title := syscall.UTF16ToString(buf[:n])
		if strings.Contains(title, harnessTitle) {
			vis, _, _ := pIsWindowVisibleAPI.Call(hwnd)
			if vis != 0 {
				harnessHwnd = hwnd
				return 0 // stop enumeration
			}
		}
	}
	return 1
})

func activateHarnessWindow() {
	harnessHwnd = 0
	pEnumWindows.Call(enumWndProc, 0)
	h := harnessHwnd
	if h == 0 {
		return
	}
	if ic, _, _ := pIsIconicAPI.Call(h); ic != 0 {
		pShowWindow.Call(h, 9) // SW_RESTORE
	}
	pSetForegroundWindowAPI.Call(h)
}
