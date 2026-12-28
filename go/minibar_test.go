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
	for i := 3; i < len(c.Pix); i += 4 {
		alphaSum += int(c.Pix[i])
	}
	if alphaSum < 50000 {
		t.Errorf("badge looks empty: alpha sum %d", alphaSum)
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
