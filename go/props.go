package main

// Props (摆件): draggable decoration/facilities on the 78-slot isometric grid.
// Mirrors Get-PropFootprintSlots / Find-NearestFreeSlot / Resolve-PropCollisions
// and the furniture_v2.json persistence semantics.

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
)

func (w *World) propVisible(id string) bool {
	def, ok := PropDefs[id]
	if !ok {
		return false
	}
	if def.Kind == "holiday" {
		return def.Theme == w.ThemeName
	}
	return true
}

// propDrawOffset returns the native-pixel offset from the anchor tile to the
// sprite reference point. The mooncakes table's two-tile footprint is centred
// half a tile up-left (up-right when flipped) of its anchor tile, while the
// sprite pivot sits on the anchor tile centre; shifting the sprite by this
// offset puts the table's base over the footprint midpoint. DrawOffX mirrors
// together with the sprite flip.
func propDrawOffset(def PropDef, flip bool) (ox, oy float64) {
	ox = def.DrawOffX
	if flip {
		ox = -ox
	}
	return ox, def.DrawOffY
}

func nearestTileIndexRaw(x, y float64) int {
	bi := -1
	bd := math.MaxFloat64
	for si := range PlacementSlots {
		dx := PlacementSlots[si].X - x
		dy := PlacementSlots[si].Y - y
		d := dx*dx + dy*dy
		if d < bd {
			bd = d
			bi = si
		}
	}
	return bi
}

func slotIndexAt(x, y float64) int {
	for k := range PlacementSlots {
		if math.Abs(PlacementSlots[k].X-x) <= 1.0 && math.Abs(PlacementSlots[k].Y-y) <= 1.0 {
			return k
		}
	}
	return -1
}

// propFootprintSlots returns the occupied tile slots of a prop anchored at
// (x,y) with the given flip. Empty result means invalid footprint.
func (w *World) propFootprintSlots(id string, x, y float64, flip bool) []int {
	base := slotIndexAt(x, y)
	if base < 0 {
		base = nearestTileIndexRaw(x, y)
	}
	out := []int{base}
	if id == "mooncakes_table" {
		dx := -55.5
		if flip {
			dx = 55.5
		}
		extra := slotIndexAt(x+dx, y-27.75)
		if extra < 0 {
			return nil
		}
		if extra != base {
			out = append(out, extra)
		}
	}
	return out
}

// standPoint returns the live interaction point of a facility (prop anchor +
// interact offset).
func (w *World) standPoint(id string) (Point, bool) {
	def, ok := PropDefs[id]
	if !ok || !def.HasInteract {
		return Point{}, false
	}
	pos, ok := w.PropState[id]
	if !ok {
		return Point{}, false
	}
	first := Point{X: pos.X + def.InteractX, Y: pos.Y + def.InteractY}
	if len(PlacementSlots) == 0 || def.InteractX == 0 {
		if sp, ok := w.snapWalkPoint(first); ok {
			return sp, true
		}
		return first, true
	}
	// A dragged facility can end up against the opposite wall (e.g. the coffee
	// machine parked at the far-left slot 60). Its default stand offset then
	// points outside the walkable floor, making the whale stand half inside the
	// wall / overlapping the machine sprite. Fall back to the mirrored side
	// when the original side is outside the floor core.
	minX, maxX := PlacementSlots[0].X, PlacementSlots[0].X
	minY, maxY := PlacementSlots[0].Y, PlacementSlots[0].Y
	for _, sp := range PlacementSlots {
		if sp.X < minX {
			minX = sp.X
		}
		if sp.X > maxX {
			maxX = sp.X
		}
		if sp.Y < minY {
			minY = sp.Y
		}
		if sp.Y > maxY {
			maxY = sp.Y
		}
	}
	const coreMargin = 46.0
	inCore := func(p Point) bool {
		return p.X >= minX+coreMargin && p.X <= maxX-coreMargin && p.Y >= minY+coreMargin && p.Y <= maxY-coreMargin
	}
	firstWalkable := func(p Point) bool {
		// Prefer the side whose stand point has real whale clearance; if the
		// nominal point is clear but only barely (e.g. next to the machine's
		// footprint), snapping would move the whale slightly — that is fine
		// and keeps it out of the sprite.
		return w.pointClear(p, 0)
	}
	// Pick the side that keeps the whale inside the floor core; within that
	// side prefer the exact interact point when it has full clearance,
	// otherwise snap it slightly (e.g. a few px away from a nearby desk).
	if inCore(first) {
		if firstWalkable(first) {
			return first, true
		}
		if sp, ok := w.snapWalkPoint(first); ok {
			return sp, true
		}
	}
	mirror := Point{X: pos.X - def.InteractX, Y: pos.Y + def.InteractY}
	if inCore(mirror) {
		if firstWalkable(mirror) {
			return mirror, true
		}
		if sp, ok := w.snapWalkPoint(mirror); ok {
			return sp, true
		}
	}
	if sp, ok := w.snapWalkPoint(first); ok {
		return sp, true
	}
	if sp, ok := w.snapWalkPoint(mirror); ok {
		return sp, true
	}
	return first, true
}

func (w *World) isFixedOccupied(slot int) bool {
	for _, s := range w.FixedOccupiedSlots {
		if s == slot {
			return true
		}
	}
	return false
}

// findNearestFreeSlot picks the nearest candidate slot whose whole footprint
// avoids fixed occupied tiles and every other visible prop's footprint.
func (w *World) findNearestFreeSlot(x, y float64, excludeID string) int {
	blocked := map[int]bool{}
	for _, s := range w.FixedOccupiedSlots {
		blocked[s] = true
	}
	for _, id := range PropOrder {
		if id == excludeID || !w.propVisible(id) {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			continue
		}
		for _, s := range w.propFootprintSlots(id, pos.X, pos.Y, pos.Flip) {
			blocked[s] = true
		}
	}
	flip := false
	if ex, ok := w.PropState[excludeID]; ok {
		flip = ex.Flip
	}
	best := -1
	bestD := math.MaxFloat64
	for si := range PlacementSlots {
		if blocked[si] {
			continue
		}
		sp := PlacementSlots[si]
		fp := w.propFootprintSlots(excludeID, sp.X, sp.Y, flip)
		if len(fp) == 0 {
			continue
		}
		ok := true
		for _, fs := range fp {
			if blocked[fs] {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		dx := sp.X - x
		dy := sp.Y - y
		d := dx*dx + dy*dy
		if d < bestD {
			bestD = d
			best = si
		}
	}
	return best
}

// nearestOccupiedAwareSlot is used when loading saved furniture: nearest slot
// ignoring fixed occupancy distance check is applied by the caller.
func (w *World) nearestFreeSlotWithin(x, y float64, excludeID string, maxDist float64) int {
	blocked := map[int]bool{}
	for _, s := range w.FixedOccupiedSlots {
		blocked[s] = true
	}
	for _, id := range PropOrder {
		if id == excludeID || !w.propVisible(id) {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			continue
		}
		for _, s := range w.propFootprintSlots(id, pos.X, pos.Y, pos.Flip) {
			blocked[s] = true
		}
	}
	best := -1
	bestD := math.MaxFloat64
	for si := range PlacementSlots {
		if blocked[si] {
			continue
		}
		sp := PlacementSlots[si]
		dx := sp.X - x
		dy := sp.Y - y
		d := dx*dx + dy*dy
		if d <= maxDist*maxDist && d < bestD {
			bestD = d
			best = si
		}
	}
	return best
}

// resolvePropCollisions walks PropOrder and moves any visible prop whose
// footprint collides with fixed-occupied or earlier props' footprints.
func (w *World) resolvePropCollisions() {
	occupied := map[int]bool{}
	for _, s := range w.FixedOccupiedSlots {
		occupied[s] = true
	}
	for _, id := range PropOrder {
		if !w.propVisible(id) {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			continue
		}
		fp := w.propFootprintSlots(id, pos.X, pos.Y, pos.Flip)
		conflict := len(fp) == 0
		for _, s := range fp {
			if occupied[s] {
				conflict = true
				break
			}
		}
		if conflict {
			ns := w.findNearestFreeSlot(pos.X, pos.Y, id)
			if ns >= 0 {
				sp := PlacementSlots[ns]
				pos.Slot = ns
				pos.X = sp.X
				pos.Y = sp.Y
				w.PropState[id] = pos
				fp = w.propFootprintSlots(id, pos.X, pos.Y, pos.Flip)
			} else {
				fp = nil
			}
		}
		for _, s := range fp {
			occupied[s] = true
		}
	}
}

func (w *World) propsSavePath() string {
	return filepath.Join(w.LaDataDir, "furniture_v2.json")
}

// initProps sets default slots then applies furniture_v2.json overrides.
func (w *World) initProps() {
	w.PropState = map[string]PropState{}
	for _, id := range PropOrder {
		def := PropDefs[id]
		slot := def.DefaultSlot
		if slot < 0 || slot >= len(PlacementSlots) {
			slot = 0
		}
		sp := PlacementSlots[slot]
		w.PropState[id] = PropState{Slot: slot, X: sp.X, Y: sp.Y}
	}
	raw, err := os.ReadFile(w.propsSavePath())
	if err == nil {
		raw = []byte(strings.TrimPrefix(string(raw), "\ufeff"))
		var saved map[string]struct {
			Slot *int     `json:"slot"`
			Flip *bool    `json:"flip"`
			X    *float64 `json:"x"`
			Y    *float64 `json:"y"`
		}
		if jerr := json.Unmarshal(raw, &saved); jerr == nil {
			for _, id := range PropOrder {
				if !w.propVisible(id) {
					continue // invisible holiday props don't participate until theme matches; still load below
				}
				_ = id
			}
			// Apply in PropOrder; dynamic occupancy must be ready before this.
			for _, id := range PropOrder {
				sv, ok := saved[id]
				if !ok {
					continue
				}
				def := PropDefs[id]
				slot := def.DefaultSlot
				usedXY := false
				if sv.X != nil && sv.Y != nil && !math.IsNaN(*sv.X) && !math.IsNaN(*sv.Y) && !math.IsInf(*sv.X, 0) && !math.IsInf(*sv.Y, 0) {
					ns := w.nearestFreeSlotWithin(*sv.X, *sv.Y, id, 48.0)
					if ns >= 0 {
						slot = ns
						usedXY = true
					}
				}
				if !usedXY && sv.Slot != nil && *sv.Slot >= 0 && *sv.Slot < len(PlacementSlots) {
					slot = *sv.Slot
				}
				if slot < 0 || slot >= len(PlacementSlots) {
					slot = def.DefaultSlot
				}
				sp := PlacementSlots[slot]
				flip := sv.Flip != nil && *sv.Flip
				w.PropState[id] = PropState{Slot: slot, X: sp.X, Y: sp.Y, Flip: flip}
			}
		} else {
			logf("furniture load failed: %v", jerr)
		}
	}
	w.resolvePropCollisions()
}

// saveProps writes all 8 prop states atomically.
func (w *World) saveProps() error {
	out := map[string]map[string]any{}
	for _, id := range PropOrder {
		pos := w.PropState[id]
		out[id] = map[string]any{
			"slot": pos.Slot,
			"flip": pos.Flip,
			"x":    round2(pos.X),
			"y":    round2(pos.Y),
		}
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return err
	}
	return w.saveDataFile("furniture_v2.json", raw)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// resetProps restores default slots for all props and persists.
func (w *World) resetProps() {
	for _, id := range PropOrder {
		def := PropDefs[id]
		slot := def.DefaultSlot
		if slot < 0 || slot >= len(PlacementSlots) {
			slot = 0
		}
		sp := PlacementSlots[slot]
		w.PropState[id] = PropState{Slot: slot, X: sp.X, Y: sp.Y}
	}
	w.resolvePropCollisions()
	w.rebuildAllStationPaths()
	w.syncIdleDrinkTrips("water_cooler", w.NowMs)
	w.syncIdleDrinkTrips("coffee_machine", w.NowMs)
	w.rerouteAfterLayoutChange(w.NowMs)
	if err := w.saveProps(); err != nil {
		logf("prop save failed: %v", err)
	}
}

// syncIdleDrinkTrips re-routes whales currently going to / staying at the
// moved facility, starting from their current pixel position.
func (w *World) syncIdleDrinkTrips(facilityID string, now float64) {
	if w.IdleTrips == nil {
		return
	}
	for i, trip := range w.IdleTrips {
		if trip == nil || trip.FacilityID != facilityID || trip.Activity != "drink_water" {
			continue
		}
		stand, ok := w.standPoint(facilityID)
		if !ok {
			continue
		}
		switch trip.Mode {
		case "walk":
			var cur Point
			if p, ok := w.IdleTripCurrentPos(i, now); ok {
				cur = p
			} else if len(trip.Points) > 0 {
				cur = trip.Points[len(trip.Points)-1]
			} else {
				continue
			}
			// Keep the network gateway as destination, then final leg to stand.
			var gateway Point
			if gw, ok := w.IdleNodePoint(trip.DestNode); ok {
				gateway = gw
			}
			var pts []Point
			if trip.DestNode != "" && w.IdleNetwork != nil {
				pts = w.RouteNav(cur, gateway)
				leg := w.RouteNav(gateway, stand)
				if len(leg) > 1 {
					pts = joinSegments(pts, leg, true)
				} else if x := dist2d(gateway, stand); x > 0.5 {
					pts = append(pts, stand)
				}
			} else {
				pts = w.RouteNav(cur, stand)
			}
			if len(pts) < 1 {
				continue
			}
			trip.Points = pts
			trip.Total = pathTotal(pts)
			trip.StartedAt = now
			trip.Duration = math.Max(90.0, trip.Total/IdleWalkSpeed*1000.0)
			logf("idle drink retargeted visitor=%s facility=%s", trip.SessionID, facilityID)
		case "stay":
			trip.StayAt = &stand
			if n := len(trip.Points); n > 0 {
				trip.Points = append([]Point(nil), trip.Points...)
				trip.Points[n-1] = stand
			}
			logf("idle drink spot moved visitor=%s facility=%s", trip.SessionID, facilityID)
		}
	}
}

// propAtPointNative returns the topmost visible prop containing native point
// (nx, ny), or "".
func (w *World) propAtPointNative(nx, ny float64) string {
	for pi := len(PropOrder) - 1; pi >= 0; pi-- {
		id := PropOrder[pi]
		if !w.propVisible(id) {
			continue
		}
		def, ok := PropDefs[id]
		if !ok {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			continue
		}
		sc := def.Scale
		if sc == 0 {
			sc = 1
		}
		ox, oy := propDrawOffset(def, pos.Flip)
		l := pos.X + ox - def.PivotX*sc
		t := pos.Y + oy - def.PivotY*sc
		ww := def.Width * sc
		hh := def.Height * sc
		if nx >= l && nx <= l+ww && ny >= t && ny <= t+hh {
			return id
		}
	}
	return ""
}

func (w *World) standPointOrZero(id string) Point {
	if p, ok := w.standPoint(id); ok {
		return p
	}
	return Point{}
}
