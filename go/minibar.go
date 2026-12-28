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

// ComposeMinibarFrame renders the small always-visible side tab: a rounded
// dark badge with the mini whale centred in it and a little "z".
func (w *World) ComposeMinibarFrame(now, dpiScale float64) *Canvas {
	if dpiScale <= 0 || math.IsNaN(dpiScale) || math.IsInf(dpiScale, 0) {
		dpiScale = 1
	}
	c := newCanvas(int(math.Round(w.WinW*dpiScale)), int(math.Round(w.WinH*dpiScale)))
	c.FillStrokeRoundRect(3, 3, 36, 36, 11, 1.2, 0xF5121822, 0xFF60A5FA)
	if w.Assets == nil || w.Assets.DockFrames[0][0] == nil {
		return c
	}
	flip := w.MinibarEdge == "left"
	frames := w.Assets.DockFrames[0]
	idx := frameIdx(now, 0, 3.0, len(frames))
	fr := frames[idx]
	if fr == nil {
		fr = frames[0]
	}
	// The working whale occupies native x21..39, y20..30 inside the 40x40
	// frame. Offset the full frame so the whale's own centre sits at the
	// centre of the 42 DIP badge (flipping mirrors it inside the rect).
	left := -11.0
	if flip {
		left = 11.0
	}
	top := -5.775
	c.DrawSprite(fr, left, top, minibarSizeDip, minibarSizeDip, dpiScale, DrawOpts{Nearest: true, FlipX: flip, Opacity: 1.0})
	if w.Text != nil {
		zx := 26.0
		if flip {
			zx = 6.0
		}
		opt := TextOptions{PixelFont: true, SizeDip: 9.0, ColorARGB: 0xFF9AD8FF}
		c.drawText(w.Text, "z", zx, 1.5, 12, 12, dpiScale, opt)
	}
	return c
}
