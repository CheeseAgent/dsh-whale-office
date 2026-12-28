package main

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func dockTestWorld(t *testing.T) *World {
	t.Helper()
	w := renderTestWorld(t, false)
	now := 1000.0
	w.NowMs = now
	w.Sessions = []*Session{
		{ID: "dock-sess-working-1", Title: "写代码", State: "running"},
		{ID: "dock-sess-approval-2", Title: "等审批", State: "approval"},
		{ID: "dock-sess-done-3", Title: "完工了", State: "done"},
		{ID: "dock-sess-idle-4", Title: "空闲", State: "idle"},
		{ID: "dock-sess-running-5", Title: "再跑一个", State: "running"},
	}
	w.SessionByID = map[string]*Session{}
	for _, s := range w.Sessions {
		w.SessionByID[s.ID] = s
	}
	return w
}

func TestDockKindMapping(t *testing.T) {
	cases := map[string]int{
		"running":  dockKindWorking,
		"approval": dockKindWaiting, "question": dockKindWaiting, "waiting": dockKindWaiting, "failed": dockKindWaiting,
		"done": dockKindDone,
		"idle": -1, "": -1,
	}
	for st, want := range cases {
		if got := dockKindForState(st); got != want {
			t.Errorf("dockKindForState(%q) = %d, want %d", st, got, want)
		}
	}
}

func TestDockSyncLayoutAndRender(t *testing.T) {
	w := dockTestWorld(t)
	if !w.hasDockArt() {
		t.Fatal("mini side spritesheet not loaded")
	}
	if !w.enterDock("right", 300, 1000) {
		t.Fatal("enterDock returned false")
	}
	if len(w.DockItems) != 4 {
		t.Fatalf("DockItems = %d (%v), want 4 visible sessions", len(w.DockItems), w.DockItems)
	}
	wantKinds := []int{dockKindWorking, dockKindWaiting, dockKindDone, dockKindWorking}
	for i, want := range wantKinds {
		if w.DockItems[i].Kind != want {
			t.Errorf("item %d (%s) kind = %d, want %d", i, w.DockItems[i].SessionID, w.DockItems[i].Kind, want)
		}
	}
	if w.WinW != dockCellDip {
		t.Errorf("docked WinW = %.2f, want %.2f", w.WinW, dockCellDip)
	}
	if want := w.dockHeightDip(); w.WinH != want || w.WinH <= dockCellDip {
		t.Errorf("docked WinH = %.2f, dockHeightDip = %.2f", w.WinH, want)
	}
	tops := w.dockItemTops()
	if len(tops) != len(w.DockItems) {
		t.Fatalf("tops len = %d", len(tops))
	}
	if tops[len(tops)-1] < -0.01 {
		t.Errorf("topmost item top = %.2f, want >= 0", tops[len(tops)-1])
	}
	for i := 1; i < len(tops); i++ {
		if tops[i] >= tops[i-1] {
			t.Errorf("tops not decreasing: %v", tops)
		}
		delta := tops[i-1] - tops[i]
		if want := w.dockGapNative(w.DockItems[i-1]) * dockUnitDip; math.Abs(delta-want) > 0.01 {
			t.Errorf("gap %.2f between items %d and %d, want %.2f", delta, i-1, i, want)
		}
	}
	canvas := w.ComposeDockFrame(1250, 4.0)
	if canvas.W != int(dockCellDip*4) && canvas.W != int(roundF(dockCellDip*4)) {
		t.Errorf("dock canvas width = %d", canvas.W)
	}
	if canvas.H < int(dockCellDip*4) {
		t.Errorf("dock canvas height = %d, too small", canvas.H)
	}
	opaque := 0
	for i := 3; i < len(canvas.Pix); i += 4 {
		if canvas.Pix[i] > 200 {
			opaque++
		}
	}
	if opaque < 500 {
		t.Errorf("dock frame opaque pixels = %d, want >= 500", opaque)
	}

	// Persisted dock preference restores the dock on the next start.
	if _, err := os.Stat(w.dockPrefPath()); err != nil {
		t.Errorf("dock.json not written: %v", err)
	}
	w2 := dockTestWorld(t)
	w2.LaDataDir = w.LaDataDir
	if !w2.restoreDockPref(1000) || !w2.Docked || w2.DockEdge != "right" {
		t.Errorf("restoreDockPref failed: docked=%v edge=%q", w2.Docked, w2.DockEdge)
	}
	if !w2.dockWAValid {
		t.Errorf("restored dock did not keep the saved monitor work area")
	}

	// Save a preview for human inspection next to the other Go port renders.
	preview := w.ComposeDockFrame(1250, 4.0)
	dst := filepath.Join("..", "docs", "go-port", "dock-preview.png")
	if data, err := preview.pngBytes(); err == nil {
		_ = os.WriteFile(dst, data, 0o644)
	}
}

func (c *Canvas) pngBytes() ([]byte, error) {
	tmp, err := os.CreateTemp("", "dock-*.png")
	if err != nil {
		return nil, err
	}
	name := tmp.Name()
	tmp.Close()
	defer os.Remove(name)
	if err := c.savePNG(name); err != nil {
		return nil, err
	}
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// Round-trip through PNG decode config only to ensure it is a valid PNG.
	if _, err := png.DecodeConfig(f); err != nil {
		return nil, err
	}
	f.Seek(0, 0)
	buf := make([]byte, 0, 4096)
	tmpBuf := make([]byte, 4096)
	for {
		n, rerr := f.Read(tmpBuf)
		buf = append(buf, tmpBuf[:n]...)
		if rerr != nil {
			break
		}
	}
	return buf, nil
}

func TestDockLeftEdgeMirrors(t *testing.T) {
	right := dockTestWorld(t)
	right.enterDock("right", 300, 1000)
	left := dockTestWorld(t)
	left.enterDock("left", 300, 1000)
	if left.DockEdge != "left" || !left.Docked {
		t.Fatalf("left dock state wrong: %+v", left.DockEdge)
	}
	a := right.ComposeDockFrame(1250, 2.0)
	b := left.ComposeDockFrame(1250, 2.0)
	if a.W != b.W || a.H != b.H {
		t.Fatalf("left/right canvas mismatch: %dx%d vs %dx%d", a.W, a.H, b.W, b.H)
	}
	if pixelDiffCount(a, b) == 0 {
		t.Errorf("left-edge dock frame is identical to right-edge frame (no mirror)")
	}
}

func TestDockDoneNotifyDismissAndSlide(t *testing.T) {
	w := dockTestWorld(t)
	w.enterDock("right", 300, 1000)
	var done *DockItem
	for _, it := range w.DockItems {
		if it.Kind == dockKindDone {
			done = it
		}
	}
	if done == nil {
		t.Fatal("no done_notify item in dock")
	}
	// User clicks the done_notify whale: it is dismissed and slides out.
	done.SlideOutAt = 2000
	w.dockDismissed = map[string]bool{done.SessionID: true}
	w.syncDockItems(2050)
	found := false
	for _, it := range w.DockItems {
		if it.SessionID == done.SessionID {
			found = true
		}
	}
	if !found {
		t.Errorf("done_notify item disappeared before its slide finished")
	}
	// While sliding out it still owns its hit cell: a rapid second click must
	// resolve to the same done whale, not to the whale stacked beneath it.
	for i, it := range w.DockItems {
		if it.SessionID != done.SessionID {
			continue
		}
		tops := w.dockItemTops()
		fr := w.Assets.DockFrames[it.Kind][0]
		hit := -1
		// Use the lowest opaque row of the done whale: it is the part not
		// covered by the whale stacked above it.
		for sy := fr.H - 1; sy >= 0 && hit < 0; sy-- {
			for sx := fr.W - 1; sx >= 0; sx-- {
				if fr.Pix[(sy*fr.W+sx)*4+3] > 200 {
					x := (float64(sx) + 0.5) * dockUnitDip
					y := tops[i] + (float64(sy)+0.5)*dockUnitDip
					hit = w.dockHitItem(x, y)
					break
				}
			}
		}
		if hit != i {
			t.Errorf("click on sliding-out done whale hit %d, want %d", hit, i)
		}
	}
	w.syncDockItems(2000 + dockSlideMs + 1)
	for _, it := range w.DockItems {
		if it.SessionID == done.SessionID {
			t.Errorf("done_notify item still present after slide")
		}
	}
	// The dismissed session must not come back while it is still "done"...
	w.syncDockItems(3000)
	for _, it := range w.DockItems {
		if it.SessionID == done.SessionID {
			t.Errorf("dismissed done_notify item reappeared")
		}
	}
	// ...but does come back if the same session starts running again.
	w.SessionByID[done.SessionID].State = "running"
	w.syncDockItems(3500)
	back := false
	for _, it := range w.DockItems {
		if it.SessionID == done.SessionID && it.Kind == dockKindWorking {
			back = true
		}
	}
	if !back {
		t.Errorf("re-activated session did not rejoin the stack")
	}
	// New sessions join on top and grow the strip.
	beforeH := w.WinH
	w.Sessions = append(w.Sessions, &Session{ID: "dock-sess-new-9", Title: "新任务", State: "running"})
	w.SessionByID["dock-sess-new-9"] = w.Sessions[len(w.Sessions)-1]
	w.syncDockItems(4000)
	last := w.DockItems[len(w.DockItems)-1]
	if last.SessionID != "dock-sess-new-9" {
		t.Errorf("new session not appended on top: %v", last.SessionID)
	}
	if w.WinH <= beforeH {
		t.Errorf("strip height did not grow: %.2f -> %.2f", beforeH, w.WinH)
	}
	// A session that goes idle triggers a slide-out then removal.
	w.SessionByID["dock-sess-new-9"].State = "idle"
	w.syncDockItems(4100)
	removed := true
	for _, it := range w.DockItems {
		if it.SessionID == "dock-sess-new-9" {
			removed = false
		}
	}
	if removed {
		t.Errorf("idle session removed before slide-out finished")
	}
	w.syncDockItems(4100 + dockSlideMs + 1)
	for _, it := range w.DockItems {
		if it.SessionID == "dock-sess-new-9" {
			t.Errorf("idle session still present after slide-out")
		}
	}
}

func TestDockHitTestAndHatAssets(t *testing.T) {
	w := dockTestWorld(t)
	w.enterDock("right", 300, 1000)
	tops := w.dockItemTops()
	// Find an opaque pixel in the bottom whale and click it.
	fr := w.Assets.DockFrames[w.DockItems[0].Kind][0]
	hit := -1
	for sy := 0; sy < fr.H && hit < 0; sy++ {
		for sx := 0; sx < fr.W; sx++ {
			if fr.Pix[(sy*fr.W+sx)*4+3] > 200 {
				x := (float64(sx) + 0.5) * dockUnitDip
				y := tops[0] + (float64(sy)+0.5)*dockUnitDip
				hit = w.dockHitItem(x, y)
				break
			}
		}
	}
	if hit < 0 {
		t.Errorf("dockHitItem found no whale at an opaque bottom-item pixel")
	}
	// Hat trimming: every hat frame has an opaque bbox, and at least one
	// test session picks a real hat.
	trimmed := 0
	for _, h := range w.Assets.HatTrim {
		if h != nil {
			trimmed++
		}
	}
	if trimmed == 0 {
		t.Errorf("no hat sprites were trimmed")
	}
	_ = trimmed
}

func TestDockHatHitArea(t *testing.T) {
	w := dockTestWorld(t)
	// Make sure the topmost item wears a hat (11 of 12 hashes do).
	for k := 0; k < 50; k++ {
		id := fmt.Sprintf("dock-hat-probe-%d", k)
		if GetHatIndex(id) < 11 {
			w.Sessions[len(w.Sessions)-1].ID = id
			break
		}
	}
	w.enterDock("right", 300, 1000)
	n := len(w.DockItems)
	top := w.DockItems[n-1]
	tops := w.dockItemTops()
	idx := frameIdx(w.NowMs, float64(n-1)*83.0, DockAnims[top.Kind].FPS, 4)
	hs, hl, ht, ok := w.dockHatRect(top, tops[n-1], idx)
	if !ok {
		t.Fatalf("top item %s has no hat sprite", top.SessionID)
	}
	tested := false
	for sy := 0; sy < hs.H && !tested; sy++ {
		for sx := 0; sx < hs.W; sx++ {
			if hs.Pix[(sy*hs.W+sx)*4+3] <= 200 {
				continue
			}
			x := hl + (float64(sx)+0.5)*dockUnitDip
			y := ht + (float64(sy)+0.5)*dockUnitDip
			if got := w.dockHitItem(x, y); got != n-1 {
				t.Errorf("clicking hat pixel (%d,%d) of top item hit %d, want %d", sx, sy, got, n-1)
			}
			tested = true
			break
		}
	}
	if !tested {
		t.Fatalf("hat sprite of top item is empty")
	}
}

func TestDockDragPreviewAndOpacity(t *testing.T) {
	w := dockTestWorld(t)
	w.WinW, w.WinH = WinW, WinH
	w.WinLeft, w.WinTop = 200, 200
	_, waT, waR, _ := w.workAreaDip(200+WinW/2, 200+WinH/2)
	ox := waR - WinW + 8 // within 24 DIP of the right work-area edge
	edge := w.dockPreviewCandidate(ox, 200)
	if edge != "right" {
		t.Fatalf("dockPreviewCandidate = %q, want right", edge)
	}
	if !w.beginDockPreview(edge, ox, 200, 1000) {
		t.Fatalf("beginDockPreview returned false")
	}
	if !w.DockPreview || w.DockEdge != "right" || w.WinW != dockCellDip {
		t.Fatalf("preview state wrong: preview=%v edge=%q winW=%.2f", w.DockPreview, w.DockEdge, w.WinW)
	}
	if w.WinLeft != waR-dockCellDip || w.WinTop < waT {
		t.Errorf("preview geometry wrong: left=%.1f top=%.1f waR=%.1f", w.WinLeft, w.WinTop, waR)
	}
	if len(w.DockItems) != 4 {
		t.Errorf("preview items = %d, want 4", len(w.DockItems))
	}
	c := w.ComposeDockFrame(1250, 2.0)
	alphaSumBefore := 0
	for i := 3; i < len(c.Pix); i += 4 {
		alphaSumBefore += int(c.Pix[i])
	}
	applyCanvasOpacity(c, dockPreviewAlpha)
	alphaSumAfter := 0
	for i := 3; i < len(c.Pix); i += 4 {
		alphaSumAfter += int(c.Pix[i])
	}
	if alphaSumBefore < 1000 {
		t.Fatalf("preview frame has no visible pixels: alpha sum %d", alphaSumBefore)
	}
	ratio := float64(alphaSumAfter) / float64(alphaSumBefore)
	if ratio < dockPreviewAlpha-0.05 || ratio > dockPreviewAlpha+0.05 {
		t.Errorf("preview opacity ratio = %.3f, want ~%.2f", ratio, dockPreviewAlpha)
	}
	w.cancelDockPreview()
	if w.DockPreview || w.WinW != WinW || w.WinH != WinH || w.WinLeft != ox || w.WinTop != 200 {
		t.Errorf("cancelDockPreview did not restore the office drag state: preview=%v size=%.1fx%.1f pos=%.1f,%.1f",
			w.DockPreview, w.WinW, w.WinH, w.WinLeft, w.WinTop)
	}
	if len(w.DockItems) != 0 {
		t.Errorf("preview items not cleared on cancel")
	}
}

func TestDockHatFollowsHeadFrame(t *testing.T) {
	w := dockTestWorld(t)
	for k := 0; k < 50; k++ {
		id := fmt.Sprintf("dock-hat-follow-%d", k)
		if GetHatIndex(id) < 11 {
			w.Sessions[0].ID = id
			break
		}
	}
	w.enterDock("right", 300, 1000)
	if len(w.DockItems) == 0 || w.DockItems[0].Kind != dockKindWorking {
		t.Fatalf("bottom item is not a working whale")
	}
	it := w.DockItems[0]
	_, _, ht0, ok0 := w.dockHatRect(it, 10, 0)
	_, _, ht1, ok1 := w.dockHatRect(it, 10, 1)
	if !ok0 || !ok1 {
		t.Fatalf("working whale hat missing")
	}
	if d := ht1 - ht0; math.Abs(d-dockUnitDip) > 0.01 {
		t.Errorf("working hat frame delta = %.2f DIP, want +%.2f (follows the +1 native squash)", d, dockUnitDip)
	}
	// waiting_approval / done_notify bounce the other way: odd frames -1 native.
	for kind := dockKindWaiting; kind <= dockKindDone; kind++ {
		it2 := &DockItem{SessionID: it.SessionID, Kind: kind}
		_, _, a0, ok := w.dockHatRect(it2, 10, 0)
		_, _, a1, ok2 := w.dockHatRect(it2, 10, 1)
		if !ok || !ok2 {
			t.Fatalf("kind %d hat missing", kind)
		}
		if d := a1 - a0; math.Abs(d+dockUnitDip) > 0.01 {
			t.Errorf("kind %d hat frame delta = %.2f DIP, want -%.2f", kind, d, dockUnitDip)
		}
	}
}

// TestDockHatsStayVisibleInStack guards the regression where a tall hat on a
// lower whale was mostly hidden behind the whale stacked above it (only the
// brim peeked out like a stray band across the face).
func TestDockHatsStayVisibleInStack(t *testing.T) {
	w := dockTestWorld(t)
	w.enterDock("right", 300, 1000)
	tops := w.dockItemTops()
	hatted := 0
	for i := 1; i < len(w.DockItems); i++ {
		lower := w.DockItems[i-1]
		upper := w.DockItems[i]
		if !w.dockItemHasHat(lower) {
			continue
		}
		hatted++
		hs, ok := w.dockHatSprite(lower.SessionID)
		if !ok {
			t.Fatalf("item %d has no hat sprite", i-1)
		}
		def := DockAnims[lower.Kind]
		hatTopNative := math.MaxFloat64
		for f := 0; f < def.Frames && f < len(def.HeadDY); f++ {
			v := def.HeadY + def.HeadDY[f] + 1 - float64(hs.H)
			if v < hatTopNative {
				hatTopNative = v
			}
		}
		// Lowest opaque row of the upper whale across all its frames → bottom edge.
		upperBottomEdge := 0.0
		for _, fr := range w.Assets.DockFrames[upper.Kind] {
			if fr == nil {
				continue
			}
			for y := fr.H - 1; y >= 0; y-- {
				found := false
				for x := 0; x < fr.W; x++ {
					if fr.Pix[(y*fr.W+x)*4+3] > 24 {
						found = true
						break
					}
				}
				if found {
					if e := float64(y + 1); e > upperBottomEdge {
						upperBottomEdge = e
					}
					break
				}
			}
		}
		gapNative := (tops[i-1] - tops[i]) / dockUnitDip
		if need := upperBottomEdge - hatTopNative; gapNative < need-0.01 {
			t.Errorf("item %d (%s) covers the hat of item %d (%s): gap %.2f native < %.2f needed",
				i, upper.SessionID, i-1, lower.SessionID, gapNative, need)
		}
	}
	if hatted == 0 {
		t.Skip("test sessions happen to wear no hats")
	}
}
