package main

import "math"

// "Minimized" side-tab state: when the office window is dragged to a screen
// edge while there is nothing active to stack, instead of vanishing to the
// tray (which looked like a crash and depended on finding a tray icon) the pet
// shrinks into a tiny always-visible whale badge on that edge. Clicking it or
// dragging it inward restores the office; when a session becomes active again
// it unfolds into the full dock strip (see onTimer).

const minibarSizeDip = 42.0

// enterMinibar shrinks the office into the side tab on edge ("left"/"right").
// The office position is remembered so restoring returns to the same spot.
func (w *World) enterMinibar(edge string, now float64) bool {
	if !w.hasDockArt() {
		return false
	}
	if edge != "left" {
		edge = "right"
	}
	waL, waT, waR, waB := w.dockWorkArea()
	ol := clampF(w.WinLeft, waL, math.Max(waL, waR-WinW))
	ot := clampF(w.WinTop, waT, math.Max(waT, waB-WinH))
	w.officeLeft, w.officeTop, w.officeSaved = ol, ot, true
	w.dockWAL, w.dockWAT, w.dockWAR, w.dockWAB = waL, waT, waR, waB
	w.dockWAValid = true
	w.Docked = false
	w.DockItems = nil
	w.DockPreview = false
	w.DockPreviewEdge = ""
	w.DecorMode = false
	w.Minimized = true
	w.MinibarEdge = edge
	w.HoverText = ""
	w.emptyMinAt = 0
	w.WinW, w.WinH = minibarSizeDip, minibarSizeDip
	if edge == "left" {
		w.WinLeft = waL
	} else {
		w.WinLeft = waR - minibarSizeDip
	}
	w.WinTop = clampF(ot+(WinH-minibarSizeDip)/2, waT, math.Max(waT, waB-minibarSizeDip))
	w.Down = false
	w.Dragging = false
	logf("minimized to side tab edge=%s at %.1f,%.1f", edge, w.WinLeft, w.WinTop)
	return true
}

// restoreFromMinibar returns to the office window. NaN left/top → use the
// position remembered when the tab was created.
func (w *World) restoreFromMinibar(now, left, top float64) {
	if !w.Minimized {
		return
	}
	waL, waT, waR, waB := w.dockWorkArea()
	w.Minimized = false
	w.WinW, w.WinH = WinW, WinH
	if math.IsNaN(left) || math.IsNaN(top) {
		left, top = w.officeLeft, w.officeTop
		if !w.officeSaved {
			left, top = w.defaultPosition()
		}
	}
	left = clampF(left, waL, math.Max(waL, waR-WinW))
	top = clampF(top, waT, math.Max(waT, waB-WinH))
	w.WinLeft, w.WinTop = left, top
	w.dockWAValid = false
	w.savePosition()
	w.UpdateSimulation(now)
	logf("restored from side tab to %.1f,%.1f", left, top)
}

// ComposeMinibarFrame renders the small always-visible side tab: no badge box
// or background fill, just a sleeping whale (nap_lounge frames carry their own
// rising "z") centred on a transparent 42 DIP canvas. The tab only exists when
// nothing is active, so it deliberately shows the off-duty whale — no laptop,
// no desk, no monitor frame.
func (w *World) ComposeMinibarFrame(now, dpiScale float64) *Canvas {
	if dpiScale <= 0 || math.IsNaN(dpiScale) || math.IsInf(dpiScale, 0) {
		dpiScale = 1
	}
	c := newCanvas(int(math.Round(w.WinW*dpiScale)), int(math.Round(w.WinH*dpiScale)))
	if w.Assets == nil {
		return c
	}
	frames := w.Assets.IdleFrames["nap_lounge"]
	if len(frames) == 0 {
		return c
	}
	idx := frameIdx(now, 0, IdleAnims["nap_lounge"].FPS, len(frames))
	fr := frames[idx]
	if fr == nil {
		fr = frames[0]
	}
	if fr == nil {
		return c
	}
	// In the 40x40 nap_lounge cell the lying whale faces right. Its body
	// covers native x9..28, y21..33 (the floating z stays in x22..29, y8..18).
	// Mirror it so it always faces INTO the screen: unflipped (facing right)
	// for the left-edge tab, flipped (facing left) for the right-edge tab —
	// the same inward-facing convention as the working mini-side frames.
	// Unflipped body centre is native 19; mirrored it sits at 21.
	scale := dockUnitDip
	flip := w.MinibarEdge != "left"
	bodyCenterX := 19.0
	if flip {
		bodyCenterX = 21.0
	}
	left := minibarSizeDip/2 - bodyCenterX*scale
	top := minibarSizeDip/2 - 27.5*scale
	c.DrawSprite(fr, left, top, float64(fr.W)*scale, float64(fr.H)*scale, dpiScale, DrawOpts{Nearest: true, FlipX: flip, Opacity: 1.0})
	return c
}
