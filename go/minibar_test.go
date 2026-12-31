package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func minibarTestWorld(t *testing.T, active bool) *World {
	t.Helper()
	w := dockTestWorld(t)
	w.WinW, w.WinH = WinW, WinH
	w.WinLeft, w.WinTop = 300, 200
	if !active {
		w.Sessions = []*Session{
			{ID: "idle-only-1", Title: "空闲的一只", State: "idle"},
			{ID: "idle-only-2", Title: "空闲的另一只", State: "idle"},
		}
		w.SessionByID = map[string]*Session{}
		for _, s := range w.Sessions {
			w.SessionByID[s.ID] = s
		}
	}
	return w
}

func TestMinibarShrinkRenderAndRestore(t *testing.T) {
	w := minibarTestWorld(t, false)
	_, _, waR, _ := w.workAreaDip(w.WinLeft+WinW/2, w.WinTop+WinH/2)
	// Put the office window at the right edge (as after a drag) and release.
	w.WinLeft = waR - WinW
	w.WinTop = 220
	if !w.trySnapToDock(1000) {
		t.Fatalf("trySnapToDock returned false")
	}
	if !w.Minimized || w.Docked {
		t.Fatalf("expected minimized side tab, got minimized=%v docked=%v", w.Minimized, w.Docked)
	}
	if w.WinW != minibarSizeDip || w.WinH != minibarSizeDip {
		t.Errorf("side tab size = %.1fx%.1f DIP, want %.0fx%.0f", w.WinW, w.WinH, minibarSizeDip, minibarSizeDip)
	}
	if math.Abs(w.WinLeft-(waR-minibarSizeDip)) > 0.01 {
		t.Errorf("side tab left = %.1f, want %.1f (right work-area edge)", w.WinLeft, waR-minibarSizeDip)
	}
	if w.WinTop < 0 || w.WinTop+minibarSizeDip > 900 {
		t.Errorf("side tab top out of range: %.1f", w.WinTop)
	}
	if !w.officeSaved || math.Abs(w.officeLeft-(waR-WinW)) > 0.01 {
		t.Errorf("office position not remembered: saved=%v left=%.1f want %.1f", w.officeSaved, w.officeLeft, waR-WinW)
	}
	// Render the badge: must contain visible pixels and save a preview.
	c := w.ComposeMinibarFrame(1250, 2.0)
	if c.W != int(minibarSizeDip*2) || c.H != int(minibarSizeDip*2) {
		t.Fatalf("badge canvas = %dx%d", c.W, c.H)
	}
	alphaSum := 0
	opaque := 0
	for i := 3; i < len(c.Pix); i += 4 {
		alphaSum += int(c.Pix[i])
		if c.Pix[i] > 24 {
			opaque++
		}
	}
	if alphaSum < 50000 {
		t.Errorf("badge looks empty: alpha sum %d", alphaSum)
	}
	// No box / fill: corners and edges of the 42 DIP canvas stay transparent.
	for _, pt := range [][2]int{{0, 0}, {c.W - 1, 0}, {0, c.H - 1}, {c.W - 1, c.H - 1}, {4, c.H / 2}, {c.W / 2, 4}, {c.W - 5, c.H / 2}} {
		if a := c.Pix[(pt[1]*c.W+pt[0])*4+3]; a != 0 {
			t.Errorf("minibar background not transparent at %v: alpha=%d", pt, a)
		}
	}
	// Only the small sleeping whale (plus its z) is drawn: well under a
	// quarter of the badge is opaque, so no monitor/desk/laptop silhouette.
	if opaque > c.W*c.H/4 {
		t.Errorf("minibar too full for a lone sleeping whale: %d opaque px of %d", opaque, c.W*c.H)
	}
	// Animation runs: a later time picks another nap frame.
	c2 := w.ComposeMinibarFrame(1250+1000, 2.0)
	diff := 0
	for i := range c.Pix {
		if c.Pix[i] != c2.Pix[i] {
			diff++
		}
	}
	if diff == 0 {
		t.Errorf("minibar sleeping whale does not animate")
	}
	// Left-edge orientation keeps the body centred and the sprite unflipped.
	// Both edges face the sleeping whale INTO the screen: the right-edge tab
	// (the default here) shows it facing left with its pink cheek on the left
	// half; the left-edge tab shows it facing right with the cheek on the right.
	wLeft := *w
	wLeft.MinibarEdge = "left"
	cl := wLeft.ComposeMinibarFrame(1250, 2.0)
	if cl.W != c.W || cl.H != c.H {
		t.Fatalf("left badge canvas = %dx%d", cl.W, cl.H)
	}
	centred := func(cv *Canvas) bool {
		leftSum, rightSum := 0, 0
		for y := 0; y < cv.H; y++ {
			for x := 0; x < cv.W/2; x++ {
				leftSum += int(cv.Pix[(y*cv.W+x)*4+3])
			}
			for x := cv.W / 2; x < cv.W; x++ {
				rightSum += int(cv.Pix[(y*cv.W+x)*4+3])
			}
		}
		return leftSum > 0 && rightSum > 0
	}
	if !centred(c) || !centred(cl) {
		t.Errorf("minibar body off-centre on one of the edges")
	}
	cheekMeanX := func(cv *Canvas) (float64, int) {
		sum, n := 0.0, 0
		for y := 0; y < cv.H; y++ {
			for x := 0; x < cv.W; x++ {
				i := (y*cv.W + x) * 4
				r, g, b, a := int(cv.Pix[i]), int(cv.Pix[i+1]), int(cv.Pix[i+2]), int(cv.Pix[i+3])
				// Pre-multiplied pink cheek of nap_lounge (straight 255,145,175).
				if a > 128 && r > 180 && r > g+30 && b > g && b < r {
					sum += float64(x)
					n++
				}
			}
		}
		if n == 0 {
			return 0, 0
		}
		return sum / float64(n), n
	}
	rightEdgeMean, rightN := cheekMeanX(c)
	leftEdgeMean, leftN := cheekMeanX(cl)
	if rightN == 0 || leftN == 0 {
		t.Fatalf("no cheek pixels found: right-edge=%d left-edge=%d", rightN, leftN)
	}
	if rightEdgeMean >= float64(c.W)/2 {
		t.Errorf("right-edge minibar whale faces outward: cheek mean x = %.1f, want left half (< %.1f)", rightEdgeMean, float64(c.W)/2)
	}
	if leftEdgeMean <= float64(cl.W)/2 {
		t.Errorf("left-edge minibar whale faces outward: cheek mean x = %.1f, want right half (> %.1f)", leftEdgeMean, float64(cl.W)/2)
	}
	if raw, err := c.pngBytes(); err == nil {
		dir := filepath.Join("..", "docs", "go-port")
		if err := os.MkdirAll(dir, 0o755); err == nil {
			_ = os.WriteFile(filepath.Join(dir, "minibar-tab.png"), raw, 0o644)
		}
	}
	// Clicking the badge restores the office at the remembered position.
	w.restoreFromMinibar(2000, math.NaN(), math.NaN())
	if w.Minimized {
		t.Fatalf("still minimized after restoreFromMinibar")
	}
	if w.WinW != WinW || w.WinH != WinH {
		t.Errorf("office size after restore = %.1fx%.1f", w.WinW, w.WinH)
	}
	if math.Abs(w.WinLeft-(waR-WinW)) > 0.01 || math.Abs(w.WinTop-220) > 0.01 {
		t.Errorf("office restored at (%.1f,%.1f), want (%.1f,220)", w.WinLeft, w.WinTop, waR-WinW)
	}
}

func TestMinibarRejectsActiveSessions(t *testing.T) {
	w := minibarTestWorld(t, true)
	_, _, waR, _ := w.workAreaDip(w.WinLeft+WinW/2, w.WinTop+WinH/2)
	w.WinLeft = waR - WinW
	w.WinTop = 220
	if !w.trySnapToDock(1000) {
		t.Fatalf("trySnapToDock returned false")
	}
	if w.Minimized || !w.Docked {
		t.Fatalf("with active sessions expected dock, got minimized=%v docked=%v", w.Minimized, w.Docked)
	}
}

func TestMinibarUnfoldsToDockWhenWhaleBecomesActive(t *testing.T) {
	w := minibarTestWorld(t, false)
	_, _, waR, _ := w.workAreaDip(w.WinLeft+WinW/2, w.WinTop+WinH/2)
	w.WinLeft = waR - WinW
	w.WinTop = 220
	if !w.trySnapToDock(1000) || !w.Minimized {
		t.Fatalf("setup: expected minimized tab")
	}
	// A session becomes active again: the same logic as onTimer's minimized
	// branch should unfold the tab into the full dock strip.
	w.Sessions = append(w.Sessions, &Session{ID: "new-active-1", Title: "开始干活", State: "running"})
	w.SessionByID["new-active-1"] = w.Sessions[len(w.Sessions)-1]
	w.DockItems = nil
	w.syncDockItems(2000)
	if len(w.DockItems) == 0 {
		t.Fatalf("syncDockItems found no active items")
	}
	ol, ot, saved := w.officeLeft, w.officeTop, w.officeSaved
	edge := w.MinibarEdge
	w.Minimized = false
	if !w.enterDock(edge, w.WinTop, 2000) {
		t.Fatalf("enterDock failed while unfolding from tab")
	}
	w.officeLeft, w.officeTop, w.officeSaved = ol, ot, saved
	if !w.Docked || w.WinW != dockCellDip {
		t.Errorf("tab did not unfold to dock: docked=%v width=%.1f", w.Docked, w.WinW)
	}
	if w.officeSaved != saved || math.Abs(w.officeLeft-ol) > 0.01 {
		t.Errorf("office return position was overwritten by unfolding")
	}
}
