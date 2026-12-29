package main

// Mouse interaction on the layered window: decor-mode prop/workstation drag,
// normal window drag, seat click -> open session, hover hints.

import (
	"fmt"
	"math"
)

func (g *guiState) nowOrPanic() float64 { return nowMs() }

func (g *guiState) localDipFromLParam(lParam uintptr) (float64, float64) {
	x := float64(loword(lParam)) / g.w.DPI
	y := float64(hiword(lParam)) / g.w.DPI
	return x, y
}

func (g *guiState) setCursorForHover(hover bool) {
	if hover {
		h, _, _ := pLoadCursorW.Call(0, idcHand)
		if h != 0 {
			pSetCursor.Call(h)
		}
	}
}

func (g *guiState) updateHover(xDip, yDip float64) {
	w := g.w
	text := ""
	seatIdx := w.hoverSeat(xDip, yDip)
	nx := xDip/ScaleS + CropX
	ny := yDip/ScaleS + CropY
	hand := seatIdx >= 0
	if seatIdx >= 0 {
		seat := w.Seats[seatIdx]
		if seat != nil {
			if item, ok := w.SessionByID[seat.ID]; ok {
				status := StatusLabels[item.EffectiveState()]
				if status == "" {
					status = "空闲"
				}
				if seat.Phase == "linger" {
					status = "玩一会儿"
				}
				title := item.Title
				if title == "" {
					title = "未命名会话"
				}
				text = status + " · " + title
			}
		}
	}
	if w.DecorMode && seatIdx < 0 {
		if pid := w.propAtPointNative(nx, ny); pid != "" {
			hand = true
			if text == "" {
				text = pid + "：拖动移动 · 单击翻转"
			}
		} else if di := w.deskAtPointNative(nx, ny); di >= 0 && text == "" {
			hand = true
			text = fmt.Sprintf("工位 %d：拖动移动 · 松手吸附地砖", di+1)
		}
	}
	if w.Down {
		text = ""
	}
	w.HoverText = text
	if text != "" {
		ax := xDip + 12
		ay := yDip + 16
		if ax > WinW-120 {
			ax = WinW - 120
		}
		if ax < 2 {
			ax = 2
		}
		if ay > WinH-24 {
			ay = yDip - 22
		}
		if ay < 2 {
			ay = 2
		}
		w.HoverAnchorX = ax
		w.HoverAnchorY = ay
	}
	g.setCursorForHover(hand)
}

func (g *guiState) onMouseDown(lParam uintptr) {
	w := g.w
	now := nowMs()
	xDip, yDip := g.localDipFromLParam(lParam)
	cp := getCursorPos()
	w.Down = true
	w.Dragging = false
	w.DownLocalX = xDip
	w.DownLocalY = yDip
	w.DownScreenX = cp.X
	w.DownScreenY = cp.Y
	w.DownLeft = w.WinLeft
	w.DownTop = w.WinTop
	w.PropDragID = ""
	w.PropDragging = false
	w.DeskDragID = -1
	w.DeskDragging = false
	w.DeskDragOffX = 0
	w.DeskDragOffY = 0
	w.StationValidSlots = nil
	w.StationTargetSlots = nil
	if w.DecorMode && !w.Docked && !w.Minimized {
		nx := xDip/ScaleS + CropX
		ny := yDip/ScaleS + CropY
		if pid := w.propAtPointNative(nx, ny); pid != "" {
			w.PropDragID = pid
			pos := w.PropState[pid]
			w.PropDragOffX = nx - pos.X
			w.PropDragOffY = ny - pos.Y
		} else if di := w.deskAtPointNative(nx, ny); di >= 0 {
			w.DeskDragID = di
			st := &w.Stations[di]
			w.DeskDragOffX = nx - st.DeskX
			w.DeskDragOffY = ny - st.DeskY
			w.DeskDragStartX = st.DeskX
			w.DeskDragStartY = st.DeskY
		}
	}
	w.HoverText = ""
	w.emptyMinAt = 0
	w.dockBypass = false
	pSetCapture.Call(g.hwnd)
	g.render(now)
}

func (g *guiState) onMouseMove(wParam, lParam uintptr) {
	w := g.w
	now := nowMs()
	xDip, yDip := g.localDipFromLParam(lParam)
	if !w.Down {
		if w.Docked || w.Minimized {
			w.HoverText = ""
			return
		}
		g.updateHover(xDip, yDip)
		g.render(now)
		return
	}
	if w.Docked {
		cp := getCursorPos()
		dx := float64(cp.X-w.DownScreenX) / w.DPI
		dy := float64(cp.Y-w.DownScreenY) / w.DPI
		if !w.Dragging && (math.Abs(dx) > 4 || math.Abs(dy) > 4) {
			w.Dragging = true
		}
		if !w.Dragging {
			return
		}
		// Moving toward the middle of the screen means "drag me out": left for
		// a right-edge dock, right for a left-edge dock.
		inward := -dx
		if w.DockEdge == "left" {
			inward = dx
		}
		if inward > dockDragOutDip {
			mx := float64(cp.X) / w.DPI
			my := float64(cp.Y) / w.DPI
			// Put the office window beside the cursor with its dock-side edge
			// pulled clear of the screen edge, so releasing the drag does not
			// immediately snap it back into the dock.
			left := mx + 10 - WinW
			if w.DockEdge == "left" {
				left = mx - 10
			}
			w.finishUndock(now, left, my-WinH/2)
			w.DownLeft = w.WinLeft
			w.DownTop = w.WinTop
			w.DownScreenX = cp.X
			w.DownScreenY = cp.Y
			logf("dock drag-out undocked at %.1f,%.1f", w.WinLeft, w.WinTop)
			g.render(now)
			return
		}
		_, waT, _, waB := w.workAreaDip(float64(cp.X)/w.DPI, float64(cp.Y)/w.DPI)
		top := w.DownTop + dy
		top = clampF(top, waT, math.Max(waT, waB-w.WinH))
		w.WinTop = top
		g.render(now)
		return
	}
	if w.Minimized {
		cp := getCursorPos()
		dx := float64(cp.X-w.DownScreenX) / w.DPI
		dy := float64(cp.Y-w.DownScreenY) / w.DPI
		if !w.Dragging && (math.Abs(dx) > 4 || math.Abs(dy) > 4) {
			w.Dragging = true
		}
		if !w.Dragging {
			return
		}
		leftDir := -dx
		if w.MinibarEdge == "left" {
			leftDir = dx
		}
		if leftDir > dockDragOutDip {
			mx := float64(cp.X) / w.DPI
			my := float64(cp.Y) / w.DPI
			left := mx + 10 - WinW
			if w.MinibarEdge == "left" {
				left = mx - 10
			}
			w.restoreFromMinibar(now, left, my-WinH/2)
			w.DownLeft, w.DownTop = w.WinLeft, w.WinTop
			w.DownScreenX, w.DownScreenY = cp.X, cp.Y
			logf("dragged out of side tab at %.1f,%.1f", w.WinLeft, w.WinTop)
			g.render(now)
			return
		}
		// Drag along the edge to slide the little badge up/down.
		_, waT, _, waB := w.workAreaDip(float64(cp.X)/w.DPI, float64(cp.Y)/w.DPI)
		w.WinTop = clampF(w.DownTop+dy, waT, math.Max(waT, waB-w.WinH))
		g.render(now)
		return
	}
	nx := xDip/ScaleS + CropX
	ny := yDip/ScaleS + CropY

	if w.DeskDragID >= 0 && w.PropDragID == "" {
		if !w.DecorMode {
			return
		}
		id := w.DeskDragID
		wantX := nx - w.DeskDragOffX
		wantY := ny - w.DeskDragOffY
		st := &w.Stations[id]
		if !w.DeskDragging {
			if math.Abs(wantX-st.DeskX) > 2.0 || math.Abs(wantY-st.DeskY) > 2.0 {
				w.DeskDragging = true
				w.Dragging = true
			}
		}
		if w.DeskDragging {
			if len(w.StationValidSlots) == 0 {
				w.StationValidSlots = w.stationValidSlotsFor(id)
			}
			// Candidates: nearest legal slot, the drag-start anchor (always
			// allowed, so the desk can return exactly where the drag began)
			// and the designed default anchor. Full coordinates (not just
			// PlacementSlots) are supported by CommitStationMoveTo.
			targetSlot, ax, ay, useAnchor := w.stationDropChoice(id, wantX, wantY, w.DeskDragStartX, w.DeskDragStartY)
			if useAnchor {
				w.StationTargetSlots = getStationFootprintSlots(ax, ay, 1)
				if math.Abs(ax-st.DeskX) > 0.01 || math.Abs(ay-st.DeskY) > 0.01 {
					w.CommitStationMoveTo(id, ax, ay, now)
					w.Dragging = true
				}
			} else {
				sp := PlacementSlots[targetSlot]
				w.StationTargetSlots = getStationFootprintSlots(sp.X, sp.Y, 1)
				if math.Abs(sp.X-st.DeskX) > 0.01 || math.Abs(sp.Y-st.DeskY) > 0.01 {
					w.CommitStationMove(id, targetSlot, now)
					w.Dragging = true
				}
			}
		}
		g.render(now)
		return
	}

	if w.PropDragID != "" {
		id := w.PropDragID
		wantX := nx - w.PropDragOffX
		wantY := ny - w.PropDragOffY
		pos := w.PropState[id]
		if !w.PropDragging {
			if math.Abs(wantX-pos.X) > 2.0 || math.Abs(wantY-pos.Y) > 2.0 {
				w.PropDragging = true
				w.Dragging = true
			}
		}
		if w.PropDragging {
			target := w.findNearestFreeSlot(wantX, wantY, id)
			if target >= 0 {
				sp := PlacementSlots[target]
				pos = w.PropState[id]
				pos.Slot = target
				pos.X = sp.X
				pos.Y = sp.Y
				w.PropState[id] = pos
				w.SlotTarget = target
			}
		}
		g.render(now)
		return
	}

	// normal window drag
	cp := getCursorPos()
	dx := cp.X - w.DownScreenX
	dy := cp.Y - w.DownScreenY
	if !w.Dragging && (absI(dx) > 4 || absI(dy) > 4) {
		w.Dragging = true
	}
	if w.Dragging {
		ox := w.DownLeft + float64(dx)/w.DPI
		oy := w.DownTop + float64(dy)/w.DPI
		// Keep the office window reachable by clamping it to the whole virtual
		// desktop (union of all monitors), NOT to one monitor's work area:
		// clamping to a single screen made it impossible to drag the window
		// across to another display. Dock previews / snapping only happen on
		// outer edges that are not shared with a neighbouring monitor.
		vl, vt, vr, vb := virtualScreenDip(w.DPI)
		ox = clampF(ox, vl, math.Max(vl, vr-WinW))
		oy = clampF(oy, vt, math.Max(vt, vb-WinH))
		w.HoverText = ""
		if w.DockPreview {
			// Keep tracking the hypothetical office position; cancel the
			// preview if the drag moves back away from the edge.
			w.previewOfficeLeft, w.previewOfficeTop = ox, oy
			waL, _, waR, _ := w.dockWorkArea()
			away := 1e9
			if w.DockPreviewEdge == "left" {
				// Signed distance back into the screen: positive only when
				// pulling the window inward. Pushing further past the edge
				// must NOT cancel the preview (that caused preview/cancel
				// flicker while dragging towards the screen border).
				away = ox - waL
			} else {
				away = waR - (ox + WinW)
			}
			if away > dockHintExitDip {
				w.cancelDockPreview()
				w.WinLeft, w.WinTop = ox, oy
				logf("dock preview cancelled")
			} else if away < -dockCrossSeamDip {
				// Dragged on past a shared seam into the neighbouring monitor:
				// drop the preview and continue as a normal window drag. Suppress
				// re-preview at this seam until the pointer leaves the edge zone.
				w.cancelDockPreview()
				w.WinLeft, w.WinTop = ox, oy
				w.dockBypass = true
				logf("dock preview crossed seam")
			}
		} else {
			w.WinLeft = ox
			w.WinTop = oy
			if edge := w.dockPreviewCandidate(w.WinLeft, w.WinTop); edge != "" {
				if w.dockBypass {
					// Just crossed a seam: keep dragging through without re-previewing.
				} else if w.beginDockPreview(edge, w.WinLeft, w.WinTop, now) {
					logf("dock preview edge=%s", edge)
				} else if w.hasDockArt() {
					// Nothing to stack: hint that releasing will tuck the pet away.
					w.HoverText = "没有正在忙的鲸鱼，松手先缩成小鲸鱼"
					w.HoverAnchorX, w.HoverAnchorY = WinW-10, 20
				}
			} else {
				w.dockBypass = false
			}
		}
		g.render(now)
	}
}

func absI(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

func (g *guiState) onMouseUp(lParam uintptr) {
	w := g.w
	if !w.Down {
		return
	}
	now := nowMs()
	if w.Docked {
		downX, downY := w.DownLocalX, w.DownLocalY
		wasDragging := w.Dragging
		w.Down = false
		w.Dragging = false
		pReleaseCapture.Call()
		if wasDragging {
			w.saveDockPref()
			g.render(now)
			return
		}
		if idx := w.dockHitItem(downX, downY); idx >= 0 {
			it := w.DockItems[idx]
			if it.SlideOutAt > 0 {
				// Already leaving after its first click: swallow the repeat
				// click instead of re-opening or hitting the whale underneath.
				g.render(now)
				return
			}
			logf("dock click session=%s kind=%d", it.SessionID, it.Kind)
			if it.Kind == dockKindDone {
				it.SlideOutAt = now
				if w.dockDismissed == nil {
					w.dockDismissed = map[string]bool{}
				}
				w.dockDismissed[it.SessionID] = true
			}
			w.openSession(it.SessionID)
		}
		g.render(now)
		return
	}
	if w.Minimized {
		// Click (or release a short slide along the edge) on the little tab:
		// unfold the office again at the position remembered before shrinking.
		w.Down = false
		w.Dragging = false
		pReleaseCapture.Call()
		w.restoreFromMinibar(now, math.NaN(), math.NaN())
		g.render(now)
		return
	}
	wasDragging := w.Dragging
	wasPropDragging := w.PropDragging
	dragID := w.PropDragID
	deskDragID := w.DeskDragID
	wasDeskDragging := w.DeskDragging
	downX, downY := w.DownLocalX, w.DownLocalY

	w.Down = false
	w.Dragging = false
	w.PropDragging = false
	w.PropDragID = ""
	w.DeskDragID = -1
	w.DeskDragging = false
	pReleaseCapture.Call()

	switch {
	case deskDragID >= 0:
		if wasDeskDragging {
			w.updateDynamicOccupiedSlots()
			if err := w.saveStations(); err != nil {
				logf("workstation positions save failed: %v", err)
			}
			st := &w.Stations[deskDragID]
			logf("station moved id=%d desk=%.1f,%.1f", deskDragID, st.DeskX, st.DeskY)
		}
		w.SlotTarget = -1
		w.StationValidSlots = nil
		w.StationTargetSlots = nil
		g.render(now)
	case dragID != "":
		if w.DecorMode {
			if wasPropDragging {
				if err := w.saveProps(); err != nil {
					logf("prop save failed: %v", err)
				}
				w.syncIdleDrinkTrips(dragID, now)
				w.rebuildAllStationPaths()
				w.rerouteAfterLayoutChange(now)
			} else {
				pos := w.PropState[dragID]
				pos.Flip = !pos.Flip
				w.PropState[dragID] = pos
				w.resolvePropCollisions()
				if err := w.saveProps(); err != nil {
					logf("prop save failed: %v", err)
				}
				w.rebuildAllStationPaths()
				w.rerouteAfterLayoutChange(now)
				logf("prop flip=%v id=%s", pos.Flip, dragID)
			}
		}
		w.SlotTarget = -1
		g.render(now)
	case wasDragging:
		// A drag hint ("no busy whales...", etc.) must not linger after the
		// drop; the tray-toast path below sets its own text again.
		w.HoverText = ""
		if w.DockPreview {
			edge := w.DockPreviewEdge
			ol, ot := w.previewOfficeLeft, w.previewOfficeTop
			top := w.WinTop
			w.DockPreview = false
			w.DockPreviewEdge = ""
			if w.enterDock(edge, top, now) {
				waL, waT, waR, waB := w.dockWorkArea()
				ol = clampF(ol, waL, math.Max(waL, waR-WinW))
				ot = clampF(ot, waT, math.Max(waT, waB-WinH))
				w.officeLeft, w.officeTop, w.officeSaved = ol, ot, true
				w.saveDockPref()
				g.render(now)
				return
			}
			// Nothing dockable after all: fall back to a normal office drop.
			w.WinW, w.WinH = WinW, WinH
			w.WinLeft, w.WinTop = ol, ot
		}
		if w.trySnapToDock(now) {
			g.render(now)
			return
		}
		w.savePosition()
		g.render(now)
	default:
		if hit := w.hoverSeat(downX, downY); hit >= 0 {
			if seat := w.Seats[hit]; seat != nil {
				logf("pet clicked seat=%d session=%s", hit, seat.ID)
				w.openSession(seat.ID)
			}
		}
	}
}

func (g *guiState) onCaptureLost() {
	w := g.w
	if !w.Down {
		return
	}
	if w.DockPreview {
		w.cancelDockPreview()
		g.render(nowMs())
	}
	w.Down = false
	w.Dragging = false
	w.PropDragging = false
	w.PropDragID = ""
	w.DeskDragID = -1
	w.DeskDragging = false
	w.StationValidSlots = nil
	w.StationTargetSlots = nil
	w.SlotTarget = -1
}
