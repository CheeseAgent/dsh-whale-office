package main

// Side dock ("侧边叠罗汉"): a slim strip snapped to the left/right screen edge
// that stacks one mini whale per visible session using the mini-side asset
// pack v1.0 (3 rows: working / waiting_approval / done_notify).

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"unsafe"
)

const (
	dockArtScale = 4.2                   // native px -> display factor per asset pack
	dockUnitDip  = dockArtScale * ScaleS // 1.05 DIP per native px
	dockCellDip  = 40.0 * dockUnitDip    // 42 DIP square cell
	dockStepBare = 10.0                  // native px between stacked bare heads
	dockStepHat  = 12.0                  // legacy fixed hat step (kept for reference; see dockGapNative)
	// Bottom edge (native row) of every mini-side frame: the lowest opaque row
	// is 30, so the silhouette's bottom edge sits at 31. Used to size the gap
	// above a hatted whale so the whale on top rests on the hat, not through it.
	dockWhaleBottomEdge = 31.0
	dockSlideMs         = 180.0
	dockDragOutDip      = 48.0   // drag this far inward from the edge to return to the office
	dockEdgeSnapDip     = 24.0   // dragging the office window this close to a side edge docks it
	dockHintExitDip     = 40.0   // once previewing, pull this far back before the hint cancels
	dockCrossSeamDip    = 44.0   // once previewing at a shared seam, drag this far past it to cross to the other monitor
	dockPreviewAlpha    = 0.55   // opacity of the drag hint stack
	noWhaleToastMs      = 1500.0 // how long "nothing to stack" toast stays before tucking into the tray
)

// DockAnimDef describes one row of whale_mini_side_spritesheet.png.
type DockAnimDef struct {
	Row          int
	Frames       int
	FPS          float64
	HeadX, HeadY float64 // hat anchor in native cell px (right-edge orientation)
	// HeadDY is the per-frame vertical head motion (native px) measured from
	// the mini-side frames: working squashes on odd frames (+1), while
	// waiting_approval / done_notify bounce up on odd frames (-1). The hat
	// overlay follows the head by adding this delta.
	HeadDY [4]float64
}

var DockAnims = [3]DockAnimDef{
	{Row: 0, Frames: 4, FPS: 8.0, HeadX: 33, HeadY: 20, HeadDY: [4]float64{0, 1, 0, 1}},   // working
	{Row: 1, Frames: 4, FPS: 6.0, HeadX: 23, HeadY: 18, HeadDY: [4]float64{0, -1, 0, -1}}, // waiting_approval
	{Row: 2, Frames: 4, FPS: 6.0, HeadX: 29, HeadY: 18, HeadDY: [4]float64{0, -1, 0, -1}}, // done_notify
}

const (
	dockKindWorking = 0
	dockKindWaiting = 1
	dockKindDone    = 2
)

// DockItem is one whale in the side stack (bottom item = index 0).
type DockItem struct {
	SessionID  string
	Kind       int
	SlideOutAt float64 // 0 = visible; > 0 = sliding off since that clock (ms)
}

func dockKindForState(state string) int {
	switch state {
	case "running":
		return dockKindWorking
	case "approval", "question", "waiting", "failed":
		return dockKindWaiting
	case "done":
		return dockKindDone
	}
	return -1
}

func spriteOpaqueBounds(sp *Sprite) (x0, y0, x1, y1 int, ok bool) {
	if sp == nil || sp.W <= 0 || sp.H <= 0 {
		return 0, 0, 0, 0, false
	}
	x0, y0, x1, y1 = sp.W, sp.H, -1, -1
	for y := 0; y < sp.H; y++ {
		for x := 0; x < sp.W; x++ {
			if sp.Pix[(y*sp.W+x)*4+3] > 8 {
				if x < x0 {
					x0 = x
				}
				if x > x1 {
					x1 = x
				}
				if y < y0 {
					y0 = y
				}
				if y > y1 {
					y1 = y
				}
			}
		}
	}
	if x1 < 0 {
		return 0, 0, 0, 0, false
	}
	return x0, y0, x1, y1, true
}

func (w *World) hasDockArt() bool {
	return w.Assets != nil && w.Assets.DockFrames[0][0] != nil
}

// dockWorkArea returns the work area of the monitor the strip belongs to.
func (w *World) dockWorkArea() (left, top, right, bottom float64) {
	if w.dockWAValid {
		return w.dockWAL, w.dockWAT, w.dockWAR, w.dockWAB
	}
	return w.workAreaDip(w.WinLeft, w.WinTop)
}

// monitorWorkRectPhysical returns the work area (physical px) of the monitor
// nearest to the given physical point.
// packPoint packs a physical pixel coordinate into the POINT value Windows
// expects for MonitorFromPoint: x in the low 32 bits, y in the high 32 bits.
// (Packing 16-bit halves made every query resolve to the right-most monitor.)
func packPoint(px, py int32) uintptr {
	return uintptr(uint32(px)) | uintptr(uint32(py))<<32
}

func monitorWorkRectPhysical(px, py int32) (rc rect, ok bool) {
	hm, _, _ := pMonitorFromPoint.Call(packPoint(px, py), 2) // MONITOR_DEFAULTTONEAREST
	if hm == 0 {
		return rc, false
	}
	var mi monitorInfo
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if r, _, _ := pGetMonitorInfoW.Call(hm, uintptr(unsafe.Pointer(&mi))); r == 0 || mi.RcWork.Right <= mi.RcWork.Left {
		return rc, false
	}
	return mi.RcWork, true
}

// workAreaDip returns the work area (excluding the taskbar) of the monitor
// nearest to the given DIP point, in DIPs using the primary DPI scale.
func (w *World) workAreaDip(cx, cy float64) (left, top, right, bottom float64) {
	scale := w.DPI
	if scale <= 0 {
		scale = 1
	}
	px := int32(math.Round(cx * scale))
	py := int32(math.Round(cy * scale))
	hm, _, _ := pMonitorFromPoint.Call(packPoint(px, py), 2) // MONITOR_DEFAULTTONEAREST
	if hm != 0 {
		var mi monitorInfo
		mi.CbSize = uint32(unsafe.Sizeof(mi))
		if r, _, _ := pGetMonitorInfoW.Call(hm, uintptr(unsafe.Pointer(&mi))); r != 0 && mi.RcWork.Right > mi.RcWork.Left {
			return float64(mi.RcWork.Left) / scale, float64(mi.RcWork.Top) / scale,
				float64(mi.RcWork.Right) / scale, float64(mi.RcWork.Bottom) / scale
		}
	}
	sw, _, _ := pGetSystemMetrics.Call(0)
	sh, _, _ := pGetSystemMetrics.Call(1)
	if sw == 0 {
		sw = 1920
	}
	if sh == 0 {
		sh = 1080
	}
	return 0, 0, float64(sw) / scale, float64(sh) / scale
}

func (w *World) dockItemHasHat(it *DockItem) bool {
	if it == nil || w.Assets == nil {
		return false
	}
	idx := GetHatIndex(it.SessionID)
	return idx >= 0 && idx < len(w.Assets.HatFrames)
}

// dockHeightDip is the strip height for the current stack: one full cell for
// the bottom whale plus one step per whale above it.
func (w *World) dockHeightDip() float64 {
	n := len(w.DockItems)
	if n <= 0 {
		return dockCellDip
	}
	h := dockCellDip
	for j := 0; j < n-1; j++ {
		h += w.dockGapNative(w.DockItems[j]) * dockUnitDip
	}
	return h
}

// dockGapNative returns the vertical step (native px) between the lower item
// and the whale stacked above it. Bare heads sit tight (10 px). With a hat on
// the lower whale the step grows with that hat's trimmed height so the whole
// hat stays visible: the whale above comes to rest on the hat's top edge.
// (The asset pack's fixed 12 px step left only the bottom 3-4 rows of most
// hats visible, which made them look like strange bands across the face.)
func (w *World) dockGapNative(lower *DockItem) float64 {
	if lower == nil || !w.dockItemHasHat(lower) {
		return dockStepBare
	}
	hs, ok := w.dockHatSprite(lower.SessionID)
	if !ok {
		return dockStepBare
	}
	def := DockAnims[lower.Kind]
	minDelta := 0.0
	for f := 0; f < def.Frames && f < len(def.HeadDY); f++ {
		if def.HeadDY[f] < minDelta {
			minDelta = def.HeadDY[f]
		}
	}
	// Topmost row the hat can occupy across all frames (native cell coords).
	hatTop := def.HeadY + minDelta + 1 - float64(hs.H)
	gap := dockWhaleBottomEdge - hatTop
	if gap < dockStepBare {
		gap = dockStepBare
	}
	return gap
}

// dockItemTops returns the window-local DIP top of every item's 40px cell
// (index 0 = bottom of the stack).
func (w *World) dockItemTops() []float64 {
	n := len(w.DockItems)
	tops := make([]float64, n)
	if n == 0 {
		return tops
	}
	H := w.dockHeightDip()
	tops[0] = H - dockCellDip
	for i := 1; i < n; i++ {
		tops[i] = tops[i-1] - w.dockGapNative(w.DockItems[i-1])*dockUnitDip
	}
	return tops
}

// layoutDockWindow updates the strip size for the current stack while
// keeping its bottom edge and docked side fixed.
func (w *World) layoutDockWindow() {
	oldH := w.WinH
	H := w.dockHeightDip()
	w.WinW = dockCellDip
	w.WinH = H
	edge := w.DockEdge
	if edge != "left" {
		edge = "right"
	}
	waL, waT, waR, waB := w.dockWorkArea()
	if edge == "left" {
		w.WinLeft = waL
	} else {
		w.WinLeft = waR - w.WinW
	}
	bottom := w.WinTop + oldH
	w.WinTop = bottom - H
	if w.WinTop < waT {
		w.WinTop = waT
	}
	if w.WinTop+H > waB {
		w.WinTop = waB - H
	}
	if w.WinTop < waT {
		w.WinTop = waT
	}
}

// syncDockItems reconciles DockItems with the latest sessions snapshot:
// new active sessions join on top, finished/hidden ones slide out and are
// dropped after the slide completes, and a viewed done_notify whale stays
// dismissed until its session becomes active again.
func (w *World) syncDockItems(now float64) {
	if w.dockDismissed == nil {
		w.dockDismissed = map[string]bool{}
	}
	states := make(map[string]string, len(w.Sessions))
	for _, s := range w.Sessions {
		if s != nil {
			states[s.ID] = s.EffectiveState()
		}
	}
	changed := false
	for _, it := range w.DockItems {
		if it.SlideOutAt > 0 {
			continue
		}
		k := -1
		if st, ok := states[it.SessionID]; ok {
			k = dockKindForState(st)
		}
		if k < 0 {
			it.SlideOutAt = now
			changed = true
			continue
		}
		if w.dockDismissed[it.SessionID] {
			if k == dockKindDone {
				it.SlideOutAt = now
			} else {
				delete(w.dockDismissed, it.SessionID)
			}
			continue
		}
		if it.Kind != k {
			it.Kind = k
			changed = true
		}
	}
	for id := range w.dockDismissed {
		st, ok := states[id]
		if !ok || dockKindForState(st) != dockKindDone {
			delete(w.dockDismissed, id)
		}
	}
	present := make(map[string]bool, len(w.DockItems))
	for _, it := range w.DockItems {
		present[it.SessionID] = true
	}
	for _, s := range w.Sessions {
		if s == nil || present[s.ID] {
			continue
		}
		k := dockKindForState(s.EffectiveState())
		if k < 0 || w.dockDismissed[s.ID] {
			continue
		}
		w.DockItems = append(w.DockItems, &DockItem{SessionID: s.ID, Kind: k})
		present[s.ID] = true
		changed = true
	}
	if len(w.DockItems) > 0 {
		out := w.DockItems[:0]
		for _, it := range w.DockItems {
			if it.SlideOutAt > 0 && now-it.SlideOutAt >= dockSlideMs {
				continue
			}
			out = append(out, it)
		}
		if len(out) != len(w.DockItems) {
			changed = true
		}
		w.DockItems = out
	}
	if changed && w.Docked {
		w.layoutDockWindow()
	}
}

// enterDock switches the pet into the side stack at edge ("left"/"right").
// topDip is the desired window top; pass NaN to centre it on the old office
// window. Returns false when there is nothing to show (no art / no sessions).
func (w *World) enterDock(edge string, topDip float64, now float64) bool {
	if edge != "left" {
		edge = "right"
	}
	if !w.hasDockArt() {
		return false
	}
	if !w.Docked {
		w.officeLeft, w.officeTop, w.officeSaved = w.WinLeft, w.WinTop, true
	}
	oldL, oldT, oldW, oldH := w.WinLeft, w.WinTop, w.WinW, w.WinH
	if w.dockDismissed == nil {
		w.dockDismissed = map[string]bool{}
	}
	wasDocked := w.Docked
	w.Docked = false
	w.DockItems = nil
	w.DockEdge = edge
	w.syncDockItems(now)
	if len(w.DockItems) == 0 {
		w.Docked = wasDocked
		return false
	}
	w.Docked = true
	w.DecorMode = false
	w.emptyMinAt = 0
	H := w.dockHeightDip()
	w.WinW = dockCellDip
	w.WinH = H
	var waL, waT, waR, waB float64
	if w.dockWAValid {
		waL, waT, waR, waB = w.dockWAL, w.dockWAT, w.dockWAR, w.dockWAB
	} else {
		waL, waT, waR, waB = w.workAreaDip(oldL+oldW/2, oldT+oldH/2)
		w.dockWAL, w.dockWAT, w.dockWAR, w.dockWAB = waL, waT, waR, waB
		w.dockWAValid = true
	}
	if math.IsNaN(topDip) {
		topDip = oldT + oldH/2 - H/2
	}
	if edge == "left" {
		w.WinLeft = waL
	} else {
		w.WinLeft = waR - w.WinW
	}
	w.WinTop = clampF(topDip, waT, math.Max(waT, waB-H))
	w.saveDockPref()
	logf("entered dock edge=%s top=%.1f items=%d", edge, w.WinTop, len(w.DockItems))
	return true
}

// finishUndock returns to office mode placing the office window at (left,top).
func (w *World) finishUndock(now float64, left, top float64) {
	if !w.Docked {
		return
	}
	w.Docked = false
	w.DockItems = nil
	w.dockWAValid = false
	w.WinW, w.WinH = WinW, WinH
	waL, waT, waR, waB := w.workAreaDip(left+WinW/2, top+WinH/2)
	w.WinLeft = clampF(left, waL, math.Max(waL, waR-WinW))
	w.WinTop = clampF(top, waT, math.Max(waT, waB-WinH))
	w.savePosition()
	w.removeDockPref()
	w.UpdateSimulation(now)
	logf("undocked to %.1f,%.1f", w.WinLeft, w.WinTop)
}

// backToOffice leaves the dock and restores the previous office placement.
func (w *World) backToOffice(now float64) {
	if !w.Docked {
		return
	}
	l, t := w.officeLeft, w.officeTop
	if !w.officeSaved {
		l, t = w.defaultPosition()
	}
	w.finishUndock(now, l, t)
}

// virtualScreenDip returns the bounding box of the virtual desktop (the union
// of every monitor) in DIPs using scale. Dragging clamps the office window to
// this box so it can cross between monitors yet can never be lost off every
// screen.
func virtualScreenDip(scale float64) (left, top, right, bottom float64) {
	if scale <= 0 {
		scale = 1
	}
	xv, _, _ := pGetSystemMetrics.Call(76)  // SM_XVIRTUALSCREEN
	yv, _, _ := pGetSystemMetrics.Call(77)  // SM_YVIRTUALSCREEN
	cxv, _, _ := pGetSystemMetrics.Call(78) // SM_CXVIRTUALSCREEN
	cyv, _, _ := pGetSystemMetrics.Call(79) // SM_CYVIRTUALSCREEN
	cx, cy := int32(cxv), int32(cyv)
	if cx <= 0 || cy <= 0 {
		sw, _, _ := pGetSystemMetrics.Call(0)
		sh, _, _ := pGetSystemMetrics.Call(1)
		if sw == 0 {
			sw = 1920
		}
		if sh == 0 {
			sh = 1080
		}
		return 0, 0, float64(sw) / scale, float64(sh) / scale
	}
	ix, iy := int32(xv), int32(yv)
	return float64(ix) / scale, float64(iy) / scale,
		float64(ix+cx) / scale, float64(iy+cy) / scale
}

// monitorHandleAtPhysical returns the HMONITOR nearest to a physical point.
func monitorHandleAtPhysical(px, py int32) uintptr {
	hm, _, _ := pMonitorFromPoint.Call(packPoint(px, py), 2) // MONITOR_DEFAULTTONEAREST
	return hm
}

// dockEdgeIsShared reports whether the work-area edge (left/right) of the
// current monitor is adjacent to another monitor at height cyDip. Docking and
// dock previews are skipped on shared seams so dragging a window across them
// carries it to the neighbouring monitor instead of snapping it to that edge.
func (w *World) dockEdgeIsShared(edge string, waL, waR, cyDip float64) bool {
	scale := w.DPI
	if scale <= 0 {
		scale = 1
	}
	cyPx := int32(math.Round(cyDip * scale))
	centerPx := int32(math.Round(((waL + waR) / 2) * scale))
	hCur := monitorHandleAtPhysical(centerPx, cyPx)
	if hCur == 0 {
		return false
	}
	var probe int32
	if edge == "left" {
		probe = int32(math.Round(waL*scale)) - 4
	} else {
		probe = int32(math.Round(waR*scale)) + 4
	}
	hOther := monitorHandleAtPhysical(probe, cyPx)
	return hOther != 0 && hOther != hCur
}

// trySnapToDock is called when an office window drag ends: releasing within
// dockEdgeSnapDip of the left/right work-area edge docks the stack.
func (w *World) trySnapToDock(now float64) bool {
	if w.Docked || !w.hasDockArt() {
		return false
	}
	cx := w.WinLeft + w.WinW/2
	cy := w.WinTop + w.WinH/2
	waL, waT, waR, waB := w.workAreaDip(cx, cy)
	w.dockWAL, w.dockWAT, w.dockWAR, w.dockWAB = waL, waT, waR, waB
	w.dockWAValid = true
	edge := ""
	if w.WinLeft <= waL+dockEdgeSnapDip {
		edge = "left"
	} else if w.WinLeft+w.WinW >= waR-dockEdgeSnapDip {
		edge = "right"
	}
	if edge == "" {
		return false
	}
	ol := clampF(w.WinLeft, waL, math.Max(waL, waR-WinW))
	ot := clampF(w.WinTop, waT, math.Max(waT, waB-WinH))
	if !w.enterDock(edge, math.NaN(), now) {
		// Nothing to stack (only idle/absent sessions): shrink into the tiny
		// always-visible whale side tab instead of vanishing to the tray.
		if w.enterMinibar(edge, now) {
			return true
		}
		// Fallback when the mini-side art is unavailable: toast, then tray.
		w.beginNoWhaleMinimize(now)
		return true
	}
	w.officeLeft, w.officeTop, w.officeSaved = ol, ot, true
	w.saveDockPref()
	return true
}

// beginNoWhaleMinimize shows a toast explaining that there is nothing to
// stack and schedules the pet to minimize to the tray (see onTimer).
func (w *World) beginNoWhaleMinimize(now float64) {
	w.HoverText = "没有正在忙的鲸鱼，先收进托盘啦"
	w.HoverAnchorX, w.HoverAnchorY = WinW-10, 20
	w.emptyMinAt = now + noWhaleToastMs
	logf("dock: no whales to stack, minimizing to tray in %.0fms", noWhaleToastMs)
}

// dockPreviewCandidate reports which edge a dragged office window at
// (left,top) is close enough to snap to ("" = none).
func (w *World) dockPreviewCandidate(left, top float64) string {
	cx := left + WinW/2
	cy := top + WinH/2
	waL, _, waR, _ := w.workAreaDip(cx, cy)
	if left <= waL+dockEdgeSnapDip {
		return "left"
	}
	if left+WinW >= waR-dockEdgeSnapDip {
		return "right"
	}
	return ""
}

// beginDockPreview morphs the dragged office window into a semi-transparent
// dock stack preview at the target edge. ox, oy are the hypothetical office
// top-left for the current drag (used to restore it on cancel / on return).
func (w *World) beginDockPreview(edge string, ox, oy, now float64) bool {
	if w.Docked || !w.hasDockArt() {
		return false
	}
	if edge != "left" {
		edge = "right"
	}
	waL, waT, waR, waB := w.workAreaDip(ox+WinW/2, oy+WinH/2)
	w.dockWAL, w.dockWAT, w.dockWAR, w.dockWAB = waL, waT, waR, waB
	w.dockWAValid = true
	w.DockEdge = edge
	w.DockItems = nil
	w.syncDockItems(now)
	if len(w.DockItems) == 0 {
		w.dockWAValid = false
		return false
	}
	H := w.dockHeightDip()
	w.DockPreview = true
	w.DockPreviewEdge = edge
	w.previewOfficeLeft, w.previewOfficeTop = ox, oy
	w.WinW, w.WinH = dockCellDip, H
	if edge == "left" {
		w.WinLeft = waL
	} else {
		w.WinLeft = waR - dockCellDip
	}
	w.WinTop = clampF(oy+WinH/2-H/2, waT, math.Max(waT, waB-H))
	return true
}

// cancelDockPreview drops the hint and puts the office window back under the
// drag at its hypothetical position.
func (w *World) cancelDockPreview() {
	if !w.DockPreview {
		return
	}
	w.DockPreview = false
	w.DockPreviewEdge = ""
	w.DockItems = nil
	w.dockWAValid = false
	w.WinW, w.WinH = WinW, WinH
	w.WinLeft, w.WinTop = w.previewOfficeLeft, w.previewOfficeTop
}

// dockHatRect returns the trimmed hat sprite and its window-local DIP rect
// for an item drawn at top (top-left of the 40-native cell).
func (w *World) dockHatRect(it *DockItem, top float64, frame int) (hs *Sprite, hl, ht float64, ok bool) {
	hs, ok = w.dockHatSprite(it.SessionID)
	if !ok {
		return nil, 0, 0, false
	}
	def := DockAnims[it.Kind]
	hx := def.HeadX
	if w.DockEdge == "left" {
		hx = 39 - hx
	}
	hy := def.HeadY
	if frame >= 0 && frame < len(def.HeadDY) {
		hy += def.HeadDY[frame]
	}
	hl = (hx - float64(hs.W)/2) * dockUnitDip
	ht = top + (hy+1-float64(hs.H))*dockUnitDip
	return hs, hl, ht, true
}

// dockHitItem returns the index of the topmost visible whale under the local
// DIP point, using the sprite alpha mask. The hat overlaid on a whale counts
// as part of its hit area too (many sessions wear wide-brimmed hats).
func (w *World) dockHitItem(xDip, yDip float64) int {
	if !w.Docked || w.Assets == nil {
		return -1
	}
	tops := w.dockItemTops()
	flip := w.DockEdge == "left"
	for i := len(w.DockItems) - 1; i >= 0; i-- {
		it := w.DockItems[i]
		// Whales that are sliding out still own their cell until removed, so a
		// quick double-click on a done whale never falls through to the whale
		// stacked underneath it.
		top := tops[i]
		frames := w.Assets.DockFrames[it.Kind]
		idx := frameIdx(w.NowMs, float64(i)*83.0, DockAnims[it.Kind].FPS, len(frames))
		fr := frames[idx]
		if fr == nil {
			fr = frames[0]
			idx = 0
		}
		dy := yDip - top
		if dy < 0 || dy >= dockCellDip || xDip < 0 || xDip >= dockCellDip {
			// fall through to the hat test below; the hat may reach outside the cell
		} else {
			sx := int(math.Floor(xDip / dockUnitDip))
			sy := int(math.Floor(dy / dockUnitDip))
			if flip {
				sx = 39 - sx
			}
			if fr != nil && sx >= 0 && sx < fr.W && sy >= 0 && sy < fr.H && fr.Pix[(sy*fr.W+sx)*4+3] > 24 {
				return i
			}
		}
		if hs, hl, ht, ok := w.dockHatRect(it, top, idx); ok {
			dx := xDip - hl
			dyh := yDip - ht
			if dx >= 0 && dx < float64(hs.W)*dockUnitDip && dyh >= 0 && dyh < float64(hs.H)*dockUnitDip {
				hx := int(math.Floor(dx / dockUnitDip))
				hy := int(math.Floor(dyh / dockUnitDip))
				if flip {
					hx = hs.W - 1 - hx
				}
				if hx >= 0 && hx < hs.W && hy >= 0 && hy < hs.H && hs.Pix[(hy*hs.W+hx)*4+3] > 24 {
					return i
				}
			}
		}
	}
	return -1
}

// dockHatSprite returns the hat for sessionID cropped to its opaque bbox.
func (w *World) dockHatSprite(sessionID string) (*Sprite, bool) {
	if w.Assets == nil {
		return nil, false
	}
	idx := GetHatIndex(sessionID)
	if idx < 0 || idx >= len(w.Assets.HatTrim) || w.Assets.HatTrim[idx] == nil {
		return nil, false
	}
	return w.Assets.HatTrim[idx], true
}

// ComposeDockFrame renders the slim dock strip at `now` into a fresh canvas
// of the current window size.
func (w *World) ComposeDockFrame(now, dpiScale float64) *Canvas {
	if dpiScale <= 0 || math.IsNaN(dpiScale) || math.IsInf(dpiScale, 0) {
		dpiScale = 1
	}
	outW := int(math.Round(w.WinW * dpiScale))
	outH := int(math.Round(w.WinH * dpiScale))
	c := newCanvas(outW, outH)
	if w.Assets == nil || w.Assets.DockFrames[0][0] == nil {
		return c
	}
	tops := w.dockItemTops()
	flip := w.DockEdge == "left"
	slideDir := 1.0
	if flip {
		slideDir = -1.0
	}
	for i, it := range w.DockItems {
		frames := w.Assets.DockFrames[it.Kind]
		fr := frames[0]
		if fr == nil {
			continue
		}
		idx := frameIdx(now, float64(i)*83.0, DockAnims[it.Kind].FPS, len(frames))
		if frames[idx] != nil {
			fr = frames[idx]
		}
		left := 0.0
		top := tops[i]
		if it.SlideOutAt > 0 {
			pr := clampF((now-it.SlideOutAt)/dockSlideMs, 0, 1)
			left += slideDir * dockCellDip * pr
		}
		c.DrawSprite(fr, left, top, dockCellDip, dockCellDip, dpiScale, DrawOpts{Nearest: true, FlipX: flip, Opacity: 1.0})
		if hs, hl0, ht, ok := w.dockHatRect(it, top, idx); ok {
			hl := left + hl0
			c.DrawSprite(hs, hl, ht, float64(hs.W)*dockUnitDip, float64(hs.H)*dockUnitDip, dpiScale, DrawOpts{Nearest: true, FlipX: flip, Opacity: 1.0})
		}
	}
	return c
}

// ---- persistence -----------------------------------------------------------

func (w *World) dockPrefPath() string {
	return filepath.Join(w.LaDataDir, "dock.json")
}

func (w *World) saveDockPref() {
	if !w.Docked {
		return
	}
	scale := w.DPI
	if scale <= 0 {
		scale = 1
	}
	raw, err := json.Marshal(map[string]any{
		"docked":  true,
		"edge":    w.DockEdge,
		"top":     round2(w.WinTop),
		"monitor": []int{int(math.Round(w.dockWAL * scale)), int(math.Round(w.dockWAT * scale)), int(math.Round(w.dockWAR * scale)), int(math.Round(w.dockWAB * scale))},
	})
	if err != nil {
		return
	}
	if err := w.saveDataFile("dock.json", raw); err != nil {
		logf("dock pref save failed: %v", err)
	}
}

func (w *World) removeDockPref() {
	_ = w.removeDataFile("dock.json")
}

// restoreDockPref re-enters the dock at startup when dock.json exists and the
// current state file has at least one dockable session.
func (w *World) restoreDockPref(now float64) bool {
	raw, err := os.ReadFile(w.dockPrefPath())
	if err != nil {
		return false
	}
	var p struct {
		Docked  bool    `json:"docked"`
		Edge    string  `json:"edge"`
		Top     float64 `json:"top"`
		Monitor []int   `json:"monitor"`
	}
	if json.Unmarshal(raw, &p) != nil || !p.Docked || math.IsNaN(p.Top) || math.IsInf(p.Top, 0) {
		return false
	}
	scale := w.DPI
	if scale <= 0 {
		scale = 1
	}
	if len(p.Monitor) == 4 && p.Monitor[2] > p.Monitor[0] && p.Monitor[3] > p.Monitor[1] {
		stored := rect{Left: int32(p.Monitor[0]), Top: int32(p.Monitor[1]), Right: int32(p.Monitor[2]), Bottom: int32(p.Monitor[3])}
		// Only use the saved monitor work area if that same area still exists.
		if cur, ok := monitorWorkRectPhysical((stored.Left+stored.Right)/2, (stored.Top+stored.Bottom)/2); ok {
			dl := cur.Left - stored.Left
			dt := cur.Top - stored.Top
			dr := cur.Right - stored.Right
			db := cur.Bottom - stored.Bottom
			if dl < 0 {
				dl = -dl
			}
			if dt < 0 {
				dt = -dt
			}
			if dr < 0 {
				dr = -dr
			}
			if db < 0 {
				db = -db
			}
			if dl <= 2 && dt <= 2 && dr <= 2 && db <= 2 {
				w.dockWAL, w.dockWAT = float64(stored.Left)/scale, float64(stored.Top)/scale
				w.dockWAR, w.dockWAB = float64(stored.Right)/scale, float64(stored.Bottom)/scale
				w.dockWAValid = true
			}
		}
	}
	return w.enterDock(p.Edge, p.Top, now)
}
