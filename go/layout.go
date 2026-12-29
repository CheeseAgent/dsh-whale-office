package main

// Workstation layout, persistence, validation and layout-aware drag commits.

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// visitOffsets are the former visit0..5 grazing spots relative to each
// workstation's seat anchor; they follow dragged workstations in the Go port.
var visitOffsets = [6]Point{
	{X: -40, Y: -11}, {X: -39, Y: -13}, {X: -38, Y: -16},
	{X: -23, Y: 17}, {X: -13, Y: 14}, {X: -36, Y: 12},
}

var stationDefaults = [6]struct {
	DeskX, DeskY float64
	Path         []Point
}{
	{700, 372, []Point{{455, 360}, {560, 405}, {590, 395}, {638, 368}}},
	{825, 434, []Point{{455, 360}, {560, 430}, {720, 450}, {763, 430}}},
	{950, 497, []Point{{455, 360}, {640, 480}, {860, 510}, {888, 493}}},
	{435, 498, []Point{{455, 360}, {385, 445}, {373, 494}}},
	{560, 561, []Point{{455, 360}, {385, 445}, {470, 530}, {498, 557}}},
	{685, 623, []Point{{455, 360}, {385, 445}, {520, 590}, {623, 619}}},
}

func (w *World) stationSavePath() string {
	return filepath.Join(w.LaDataDir, "workstations_v1.json")
}

// InitLayout sets up default stations (or saved overrides), props and derived
// occupancy. w.IdleNetwork must already be loaded for routing.
func (w *World) InitLayout() {
	for i := range stationDefaults {
		d := stationDefaults[i]
		st := &w.Stations[i]
		st.DeskX = d.DeskX
		st.DeskY = d.DeskY
		st.DefaultDeskX = d.DeskX
		st.DefaultDeskY = d.DeskY
		st.Path = append([]Point(nil), d.Path...)
		st.recomputeDerived()
	}
	w.updateDynamicOccupiedSlots()
	w.loadSavedStations()
	w.updateDynamicOccupiedSlots()
	w.initProps()
	w.updateDynamicOccupiedSlots()
	w.resolvePropCollisions()
	w.rebuildAllStationPaths()
}

// recomputeDerived fills RevPath/Total/EnterMs/ExitMs from Path.
func (s *Station) recomputeDerived() {
	rev := make([]Point, len(s.Path))
	for i := range s.Path {
		rev[i] = s.Path[len(s.Path)-1-i]
	}
	s.RevPath = rev
	s.Total = pathTotal(s.Path)
	s.EnterMs = s.Total / 240.0 * 1000.0
	s.ExitMs = s.Total / 100.0 * 1000.0
}

// rebuildStationPath generates the door->seat route for station i from the
// current measured furniture footprints. The old hand-drawn default polylines
// cut straight through desks (and under the tabletop), so every station is
// routed through RouteNav regardless of whether it sits at its default spot.
func (w *World) rebuildStationPath(i int) {
	st := &w.Stations[i]
	door := Point{X: 455, Y: 360}
	seat := Point{X: st.SeatX(), Y: st.SeatY()}
	pts := w.RouteNav(door, seat)
	if len(pts) < 2 {
		pts = []Point{door, {X: st.SeatX() - 78, Y: st.SeatY() - 6}, seat}
	}
	st.Path = pts
	st.recomputeDerived()
}

// rebuildAllStationPaths refreshes all six door->seat routes after any
// layout or furniture change (desks, props, theme visibility).
func (w *World) rebuildAllStationPaths() {
	for i := 0; i < 6; i++ {
		w.rebuildStationPath(i)
	}
}

// loadSavedStations applies workstations_v1.json (bounds + full 3x3 only) and
// rewrites sanitized data when an entry is rejected.
func (w *World) loadSavedStations() {
	path := w.stationSavePath()
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
	var saved map[string]struct {
		DeskX *float64 `json:"deskX"`
		DeskY *float64 `json:"deskY"`
	}
	if err := json.Unmarshal(raw, &saved); err != nil {
		logf("workstation positions load failed: %v", err)
		return
	}
	dirty := false
	for li := 0; li < 6; li++ {
		sv, ok := saved["s"+itoa(li)]
		if !ok || sv.DeskX == nil || sv.DeskY == nil {
			continue
		}
		dx, dy := *sv.DeskX, *sv.DeskY
		if math.IsNaN(dx) || math.IsNaN(dy) || math.IsInf(dx, 0) || math.IsInf(dy, 0) {
			continue
		}
		if dx < 284.0 || dx > 1080.0 || dy < 360.0 || dy > 684.0 {
			logf("workstation save s%d rejected: out of bounds (%v,%v)", li, dx, dy)
			dirty = true
			continue
		}
		if len(getStationFootprintSlots(dx, dy, 9)) == 0 {
			logf("workstation save s%d rejected: no full 3x3 floor block for sub-whales (%v,%v)", li, dx, dy)
			dirty = true
			continue
		}
		st := &w.Stations[li]
		st.DeskX = dx
		st.DeskY = dy
		w.rebuildStationPath(li)
	}
	if dirty {
		_ = w.saveStations()
		logf("workstation positions sanitized to defaults where edge anchors were invalid")
	}
}

func (w *World) saveStations() error {
	out := map[string]map[string]float64{}
	for i := range w.Stations {
		st := &w.Stations[i]
		out["s"+itoa(i)] = map[string]float64{"deskX": round2(st.DeskX), "deskY": round2(st.DeskY)}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return w.saveDataFile("workstations_v1.json", raw)
}

// getStationFootprintSlots returns the 3x3 block of PlacementSlots centred on
// the tile nearest (deskX,deskY), or nil when fewer than minCount exist.
func getStationFootprintSlots(deskX, deskY float64, minCount int) []int {
	ci := nearestTileIndexRaw(deskX, deskY)
	if ci < 0 {
		return nil
	}
	base := PlacementSlots[ci]
	list := make([]int, 0, 9)
	seen := map[int]bool{}
	for ii := -1; ii <= 1; ii++ {
		for jj := -1; jj <= 1; jj++ {
			tx := base.X + 55.5*float64(ii-jj)
			ty := base.Y + 27.75*float64(ii+jj)
			for k := range PlacementSlots {
				sp := PlacementSlots[k]
				if math.Abs(sp.X-tx) <= 1.0 && math.Abs(sp.Y-ty) <= 1.0 {
					if !seen[k] {
						seen[k] = true
						list = append(list, k)
					}
					break
				}
			}
		}
	}
	if len(list) < minCount {
		return nil
	}
	return list
}

// updateDynamicOccupiedSlots refreshes each station's footprint and the union
// FixedOccupiedSlots used for prop placement / grid highlight.
func (w *World) updateDynamicOccupiedSlots() {
	set := map[int]bool{}
	for i := range w.Stations {
		st := &w.Stations[i]
		tiles := getStationFootprintSlots(st.DeskX, st.DeskY, 1)
		if len(tiles) == 0 {
			di := nearestTileIndexRaw(st.DeskX, st.DeskY)
			siSeat := nearestTileIndexRaw(st.SeatX(), st.SeatY())
			if di >= 0 {
				tiles = append(tiles, di)
			}
			if siSeat >= 0 {
				tiles = append(tiles, siSeat)
			}
		}
		st.FootprintSlots = tiles
		if len(tiles) > 0 {
			st.DeskSlot = tiles[0]
		}
		st.SeatSlot = nearestTileIndexRaw(st.SeatX(), st.SeatY())
		for _, t := range tiles {
			set[t] = true
		}
	}
	keys := make([]int, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Ints(keys)
	w.FixedOccupiedSlots = keys
}

// testStationAnchor validates a candidate anchor for drag/drop.
func (w *World) testStationAnchor(i int, x, y float64) bool {
	if x < 284.0 || x > 1080.0 || y < 360.0 || y > 684.0 {
		return false
	}
	if (x-92.0) < 156.0 || (x+92.0) > 1188.0 {
		return false
	}
	sx := x - 62.0
	sy := y - 4.0
	if (sx-86.0) < 156.0 || (sx+86.0) > 1188.0 {
		return false
	}
	if (sy-130.0) < 0.0 || (sy+20.0) > 756.0 {
		return false
	}
	// Keep a small clear zone around the door, but not so large that it
	// rejects the designed default anchor of station 3 (435,498), which is
	// ~139 px from the door point. (The old 165 px radius did reject it.)
	if math.Sqrt((x-455)*(x-455)+(y-360)*(y-360)) < 120.0 {
		return false
	}
	if math.Sqrt((sx-455)*(sx-455)+(sy-360)*(sy-360)) < 105.0 {
		return false
	}
	for j := range w.Stations {
		if j == i {
			continue
		}
		o := &w.Stations[j]
		// Reject anchors that would sit on top of (or right behind) another
		// station. The designed default layout spaces diagonal neighbours
		// 125 x 62 native px apart and the saved layout has neighbours at
		// 65 x 113, so the old 150 x 82 exclusion rejected four of the six
		// default anchors (pairs 0/1 and 3/4) and one moved anchor. Dragging
		// such a desk teleported it to a far-away "valid" slot and it could
		// never come back. 100 x 112 keeps the default/saved layouts legal
		// while still blocking stacked placements that would hide a desk.
		if math.Abs(x-o.DeskX) < 100.0 && math.Abs(y-o.DeskY) < 112.0 {
			return false
		}
	}
	foot := getStationFootprintSlots(x, y, 9)
	if len(foot) == 0 {
		return false
	}
	// visible prop footprints block candidates
	used := map[int]bool{}
	for _, id := range PropOrder {
		if !w.propVisible(id) {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			continue
		}
		for _, s := range w.propFootprintSlots(id, pos.X, pos.Y, pos.Flip) {
			used[s] = true
		}
	}
	for _, s := range foot {
		if used[s] {
			return false
		}
	}
	// NOTE: the PowerShell version also forbade overlap between two stations'
	// 3x3 blocks, which left stations 0/1/4 with zero legal anchors under the
	// default layout (their blocks overlap by design). The row-spacing rule
	// above already keeps stations apart, so Go only checks full 9-tile
	// visibility + prop conflicts here.
	return true
}

func (w *World) stationValidSlotsFor(i int) []int {
	out := make([]int, 0, 16)
	for si := range PlacementSlots {
		sp := PlacementSlots[si]
		if w.testStationAnchor(i, sp.X, sp.Y) {
			out = append(out, si)
		}
	}
	return out
}

func (w *World) findNearestStationAnchor(i int, wantX, wantY float64) int {
	best := -1
	bestD := math.MaxFloat64
	for si := range PlacementSlots {
		sp := PlacementSlots[si]
		if !w.testStationAnchor(i, sp.X, sp.Y) {
			continue
		}
		dx := sp.X - wantX
		dy := sp.Y - wantY
		d := dx*dx + dy*dy
		if d < bestD {
			bestD = d
			best = si
		}
	}
	return best
}

// stationDropChoice picks the anchor for a workstation being dragged to
// (wantX,wantY). Candidates: the nearest legal PlacementSlot, the anchor the
// drag started from (always allowed, so a desk can return exactly where the
// drag began) and the station's designed default anchor (when still legal, so
// a desk can always be dragged back to its original spot). Whichever is
// closest to the pointer wins; useAnchor=true means the returned anchorX,
// anchorY should be used instead of a PlacementSlot.
func (w *World) stationDropChoice(i int, wantX, wantY, homeX, homeY float64) (slot int, anchorX, anchorY float64, useAnchor bool) {
	slot = w.findNearestStationAnchor(i, wantX, wantY)
	bestD := math.MaxFloat64
	if slot >= 0 {
		sp := PlacementSlots[slot]
		bestD = (sp.X-wantX)*(sp.X-wantX) + (sp.Y-wantY)*(sp.Y-wantY)
	}
	if d := (homeX-wantX)*(homeX-wantX) + (homeY-wantY)*(homeY-wantY); slot < 0 || d < bestD {
		bestD, anchorX, anchorY, useAnchor, slot = d, homeX, homeY, true, -1
	}
	if i >= 0 && i < len(stationDefaults) {
		def := stationDefaults[i]
		if w.testStationAnchor(i, def.DeskX, def.DeskY) {
			if d := (def.DeskX-wantX)*(def.DeskX-wantX) + (def.DeskY-wantY)*(def.DeskY-wantY); d < bestD {
				anchorX, anchorY, useAnchor, slot = def.DeskX, def.DeskY, true, -1
			}
		}
	}
	return slot, anchorX, anchorY, useAnchor
}

// CommitStationMove snaps station i to slotIdx and re-routes in-flight walks
// from their current positions. Returns true if the anchor changed.
func (w *World) CommitStationMove(i, slotIdx int, now float64) bool {
	if i < 0 || i >= 6 || slotIdx < 0 || slotIdx >= len(PlacementSlots) {
		return false
	}
	sp := PlacementSlots[slotIdx]
	return w.commitStationAnchor(i, sp.X, sp.Y, now)
}

// CommitStationMoveTo moves station i to an explicit anchor point. Used for
// snapping back to the anchor a drag started from (default anchors are not
// PlacementSlots coordinates).
func (w *World) CommitStationMoveTo(i int, x, y, now float64) bool {
	if i < 0 || i >= 6 {
		return false
	}
	return w.commitStationAnchor(i, x, y, now)
}

func (w *World) commitStationAnchor(i int, x, y, now float64) bool {
	st := &w.Stations[i]
	if math.Abs(st.DeskX-x) < 0.01 && math.Abs(st.DeskY-y) < 0.01 {
		return false
	}
	st.DeskX = x
	st.DeskY = y
	w.updateDynamicOccupiedSlots()
	w.rebuildAllStationPaths()
	w.ApplyStationMoveEffects(i, now)
	w.rerouteAfterLayoutChange(now)
	return true
}

// ResetStations restores all six default anchors and paths.
func (w *World) ResetStations(now float64) {
	for i := range w.Stations {
		st := &w.Stations[i]
		d := stationDefaults[i]
		st.DeskX = d.DeskX
		st.DeskY = d.DeskY
	}
	w.updateDynamicOccupiedSlots()
	w.resolvePropCollisions()
	w.rebuildAllStationPaths()
	for i := range w.Stations {
		w.ApplyStationMoveEffects(i, now)
	}
	w.rerouteAfterLayoutChange(now)
	w.saveStations()
	logf("workstations reset to defaults")
}

// stationForSeat returns the station bound to seat index i.
func (w *World) stationForSeat(i int) *Station { return &w.Stations[i] }

// seatHitBoxDip returns the hand cursor rectangle in DIPs for seat i.
func (w *World) seatHitBoxDip(i int) (l, t, ww, hh float64) {
	st := &w.Stations[i]
	return (st.SeatX() - 64.0 - CropX) * ScaleS, (st.SeatY() - 118.0 - CropY) * ScaleS, 128.0 * ScaleS, 150.0 * ScaleS
}

// hoverSeat returns the first seated session seat under a DIP point.
func (w *World) hoverSeat(xDip, yDip float64) int {
	for i := 0; i < 6; i++ {
		seat := w.Seats[i]
		if seat == nil {
			continue
		}
		if _, ok := w.SessionByID[seat.ID]; !ok {
			continue
		}
		l, t, ww, hh := w.seatHitBoxDip(i)
		if xDip >= l && xDip <= l+ww && yDip >= t && yDip <= t+hh {
			return i
		}
	}
	return -1
}

// deskAtPointNative returns the front-most desk index under native point.
func (w *World) deskAtPointNative(nx, ny float64) int {
	best := -1
	bestY := -1e9
	for i := range w.Stations {
		st := &w.Stations[i]
		if nx >= st.DeskX-88.0 && nx <= st.DeskX+88.0 && ny >= st.DeskY-150.0 && ny <= st.DeskY+24.0 {
			if st.DeskY > bestY {
				bestY = st.DeskY
				best = i
			}
		}
	}
	return best
}

// atomicWriteFile writes via temp + rename to avoid half-written files.
func atomicWriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		// Windows rename can fail briefly if another process holds the target;
		// fall back to direct overwrite.
		os.Remove(name)
		return os.WriteFile(path, data, 0o644)
	}
	return nil
}
