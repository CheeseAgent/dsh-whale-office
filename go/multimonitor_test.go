package main

import (
	"math"
	"testing"
)

// TestDockSeamsAndCrossing rules for multi-monitor dragging:
//   - the drag clamp is the virtual desktop (all monitors), not one screen;
//   - the seam between two adjacent monitors is a valid dock edge (preview +
//     release-to-dock, on either side of the seam);
//   - once a preview is active at a seam, continuing to drag past it by more
//     than dockCrossSeamDip turns the preview back into a normal window drag so
//     the window can continue into the neighbouring monitor;
//   - outer edges of the virtual desktop stay valid dock edges.
//
// The assertions derive geometry from the monitors actually present; the
// seam-specific part is skipped on a single-monitor machine.
func TestDockSeamsAndCrossing(t *testing.T) {
	enableDPIAwareness()
	w := &World{DPI: primaryDPI()}
	scale := w.DPI
	waL, waT, waR, waB := w.workAreaDip(100, 100)
	vl, vt, vr, vb := virtualScreenDip(scale)
	if vl > waL+0.5 || vt > waT+0.5 || vr < waR-0.5 || vb < waB-0.5 {
		t.Errorf("virtual desktop (%.1f,%.1f,%.1f,%.1f) does not cover primary work area (%.1f,%.1f,%.1f,%.1f)",
			vl, vt, vr, vb, waL, waT, waR, waB)
	}
	cy := (waT + waB) / 2
	hCur := monitorHandleAtPhysical(int32(math.Round(((waL+waR)/2)*scale)), int32(math.Round(cy*scale)))
	hRight := monitorHandleAtPhysical(int32(math.Round(waR*scale))+4, int32(math.Round(cy*scale)))
	if hRight == 0 || hRight == hCur {
		t.Skip("single-monitor (or no monitor to the right): seam assertions need two side-by-side monitors")
	}
	// The primary's right edge is the seam to the next monitor.
	if !w.dockEdgeIsShared("right", waL, waR, cy) {
		t.Errorf("primary right edge should be reported as shared with the neighbouring monitor")
	}
	if w.dockEdgeIsShared("left", waL, waR, cy) {
		t.Errorf("primary left edge should be an outer edge (not shared)")
	}
	// Dropping the office near the seam (window center still on the primary)
	// shows the dock preview there and docks to the primary's right edge.
	if edge := w.dockPreviewCandidate(waR-WinW+10, waT+50); edge != "right" {
		t.Errorf("dock preview at shared right seam = %q, want right", edge)
	}
	if edge := w.dockPreviewCandidate(waL+10, waT+50); edge != "left" {
		t.Errorf("dock preview at outer left edge = %q, want left", edge)
	}
	w2 := dockTestWorld(t)
	w2.DPI = scale
	w2.WinW, w2.WinH = WinW, WinH
	w2.WinLeft, w2.WinTop = waR-WinW+10, waT+50
	if !w2.trySnapToDock(5000) {
		t.Fatalf("trySnapToDock returned false at the shared seam")
	}
	if !w2.Docked || w2.DockEdge != "right" {
		t.Errorf("dock at shared seam: docked=%v edge=%q, want docked right", w2.Docked, w2.DockEdge)
	}
	if math.Abs(w2.WinLeft-(waR-dockCellDip)) > 0.02 {
		t.Errorf("seam dock strip left = %.2f DIP, want %.2f (flush against the seam)", w2.WinLeft, waR-dockCellDip)
	}

	// The virtual desktop extends past the primary's right edge, so the drag
	// clamp range lets the ordinary office window reach the next monitor.
	if vr <= waR+1 {
		t.Fatalf("virtual desktop right = %.1f, want beyond primary right %.1f", vr, waR)
	}
	if vr-WinW < waR {
		t.Errorf("rightmost dragged window left = %.1f < primary right edge %.1f: cannot cross", vr-WinW, waR)
	}
	// Cross-seam release: dragging more than dockCrossSeamDip past the seam
	// leaves the preview (away = -(past amount) < -dockCrossSeamDip). The
	// window position then exceeds the primary's right edge and still lies
	// inside the virtual desktop clamp → it can be carried into the secondary.
	if dockCrossSeamDip <= 0 || dockCrossSeamDip >= WinW/2 {
		t.Errorf("dockCrossSeamDip = %.1f looks wrong", dockCrossSeamDip)
	}
	crossedLeft := waR - WinW + dockCrossSeamDip + 5 // hypothetical office left after crossing
	if crossedLeft+WinW <= waR+10 {
		t.Errorf("crossing target %.1f has not passed the seam %.1f", crossedLeft+WinW, waR)
	}
	if crossedLeft+WinW > vr {
		t.Errorf("crossing target %.1f is beyond the virtual desktop right %.1f", crossedLeft+WinW, vr)
	}

	// Secondary monitor to the right: its left edge is the shared seam and is
	// dockable from the secondary side.
	bL, _, bR, _ := w.workAreaDip(waR+80, cy)
	if bL > waR-1 && bL < vr-1 {
		if !w.dockEdgeIsShared("left", bL, bR, cy) {
			t.Errorf("secondary monitor left edge (%.1f) should be reported as shared with primary", bL)
		}
		w3 := dockTestWorld(t)
		w3.DPI = scale
		w3.WinW, w3.WinH = WinW, WinH
		w3.WinLeft, w3.WinTop = bL+10, cy-40
		if edge := w.dockPreviewCandidate(w3.WinLeft, w3.WinTop); edge != "left" {
			t.Errorf("preview from secondary side near seam = %q, want left", edge)
		}
		if !w3.trySnapToDock(5000) || !w3.Docked || w3.DockEdge != "left" {
			t.Errorf("dock from secondary side at seam failed: docked=%v edge=%q", w3.Docked, w3.DockEdge)
		} else if math.Abs(w3.WinLeft-bL) > 0.02 {
			t.Errorf("secondary-side seam dock strip left = %.2f DIP, want %.2f (flush left of the secondary)", w3.WinLeft, bL)
		}
		// If the secondary's right side is the outer edge of the desktop, it
		// remains a valid dock edge.
		hBeyond := monitorHandleAtPhysical(int32(math.Round(bR*scale))+4, int32(math.Round(cy*scale)))
		hSec := monitorHandleAtPhysical(int32(math.Round(((bL+bR)/2)*scale)), int32(math.Round(cy*scale)))
		if hBeyond == 0 || hBeyond == hSec {
			if edge := w.dockPreviewCandidate(bR-WinW+10, cy-20); edge != "right" {
				t.Errorf("dock preview at secondary right outer edge = %q, want right", edge)
			}
		}
	}
}
