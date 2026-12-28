package main

// Obstacle model + moved-furniture checks for the dynamic router (see
// nav_route.go for the corridor-following RouteNav itself). Obstacles are
// ellipses for loose visibility tests plus exact sprite-footprint boxes for
// furniture dragged away from its default spot.

import (
	"math"
)

type navObstacle struct {
	cx, cy, rx, ry float64
}

func (w *World) navObstacles() []navObstacle {
	obs := make([]navObstacle, 0, 6+len(PropOrder))
	for i := range w.Stations {
		st := &w.Stations[i]
		// desk body (native px). Seat point sits outside this ellipse.
		obs = append(obs, navObstacle{cx: st.DeskX, cy: st.DeskY - 38.0, rx: 86.0, ry: 34.0})
	}
	for _, id := range PropOrder {
		def, ok := PropDefs[id]
		if !ok {
			continue
		}
		if def.Kind == "holiday" && def.Theme != w.ThemeName {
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
		rx := def.Width * sc * 0.30
		ry := 24.0
		cy := pos.Y - 10.0
		if def.Kind == "facility" {
			// Facilities are tall upright sprites (cooler / coffee machine):
			// cover their real visual body so whales cannot walk through them
			// or stand inside them.
			rx = def.Width * sc * 0.36
			ry = def.Height * sc * 0.30
			cy = pos.Y - def.Height*sc*0.30
		}
		if id == "mooncakes_table" {
			rx = 50.0
			ry = 24.0
		}
		if rx < 18 {
			rx = 18
		}
		obs = append(obs, navObstacle{cx: pos.X, cy: cy, rx: rx, ry: ry})
	}
	return obs
}

// navBox is an axis-aligned native-pixel visual footprint (desk / prop sprite
// bounds) used for obstacles that were moved away from their default spot.
type navBox struct{ l, t, r, b float64 }

// movedObstacleBoxes returns visual footprints of desks and visible props that
// are no longer at the position the pre-baked corridor routes were designed
// for. Baked routes are trusted around default furniture (they were authored
// for it), but must be rejected when something was dragged onto them.
func (w *World) movedObstacleBoxes() []navBox {
	boxes := make([]navBox, 0, 8)
	for i := 0; i < 6 && i < len(stationDefaults); i++ {
		st := &w.Stations[i]
		if math.Abs(st.DeskX-stationDefaults[i].DeskX) < 0.5 && math.Abs(st.DeskY-stationDefaults[i].DeskY) < 0.5 {
			continue
		}
		boxes = append(boxes, navBox{st.DeskX - 88, st.DeskY - 152, st.DeskX + 88, st.DeskY + 10})
	}
	for _, id := range PropOrder {
		def, ok := PropDefs[id]
		if !ok || !w.propVisible(id) {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			continue
		}
		defSlot := def.DefaultSlot
		if defSlot < 0 || defSlot >= len(PlacementSlots) {
			continue
		}
		defPos := PlacementSlots[defSlot]
		if pos.Slot == defSlot && !pos.Flip && math.Abs(pos.X-defPos.X) < 0.5 && math.Abs(pos.Y-defPos.Y) < 0.5 {
			continue
		}
		sc := def.Scale
		if sc == 0 {
			sc = 1
		}
		ox, oy := propDrawOffset(def, pos.Flip)
		left := pos.X + ox - def.PivotX*sc
		top := pos.Y + oy - def.PivotY*sc
		boxes = append(boxes, navBox{left + 6, top + 8, left + def.Width*sc - 6, top + def.Height*sc - 6})
	}
	return boxes
}

// polylineHitsBoxes reports whether any segment passes through the interior of
// a visual footprint box (sampled every ~5 native px).
func polylineHitsBoxes(pts []Point, boxes []navBox) bool {
	if len(boxes) == 0 || len(pts) < 2 {
		return false
	}
	for k := 0; k+1 < len(pts); k++ {
		a, b := pts[k], pts[k+1]
		L := dist2d(a, b)
		n := int(L/5.0) + 1
		if n > 400 {
			n = 400
		}
		for s := 0; s <= n; s++ {
			t := float64(s) / float64(n)
			x := a.X + (b.X-a.X)*t
			y := a.Y + (b.Y-a.Y)*t
			for _, bx := range boxes {
				if x > bx.l && x < bx.r && y > bx.t && y < bx.b {
					return true
				}
			}
		}
	}
	return false
}

func (w *World) segClearForNav(a, b Point, obs []navObstacle, boxes []navBox) bool {
	if !w.segmentClear(a, b, obs) {
		return false
	}
	return !polylineHitsBoxes([]Point{a, b}, boxes)
}

// segmentClearStrict is used for visibility hops (endpoint attachments and
// direct point-to-point shortcuts): unlike segmentClear it also rejects a
// segment whose endpoint lies inside an obstacle. Otherwise a point could
// "teleport" to a corridor vertex hidden inside a desk ellipse and carve a
// straight line across several desks from there.
func (w *World) segmentClearStrict(a, b Point, obs []navObstacle, boxes []navBox) bool {
	for _, o := range obs {
		if o.contains(a) || o.contains(b) {
			return false
		}
		if segmentHitsEllipse(a, b, o) {
			return false
		}
	}
	return !polylineHitsBoxes([]Point{a, b}, boxes)
}

func (o navObstacle) contains(p Point) bool {
	dx := (p.X - o.cx) / o.rx
	dy := (p.Y - o.cy) / o.ry
	return dx*dx+dy*dy < 1.0
}

// segmentHitsEllipse reports whether the open segment a-b passes through the
// ellipsoid-scaled circle. Endpoints inside the obstacle are allowed (drink
// stands and seats sit right next to furniture).
func segmentHitsEllipse(a, b Point, o navObstacle) bool {
	if o.rx <= 0 || o.ry <= 0 {
		return false
	}
	if o.contains(a) || o.contains(b) {
		return false
	}
	ax := (a.X - o.cx) / o.rx
	ay := (a.Y - o.cy) / o.ry
	bx := (b.X - o.cx) / o.rx
	by := (b.Y - o.cy) / o.ry
	dx := bx - ax
	dy := by - ay
	A := dx*dx + dy*dy
	if A < 1e-9 {
		return false
	}
	B := 2 * (ax*dx + ay*dy)
	C := ax*ax + ay*ay - 1
	disc := B*B - 4*A*C
	if disc < 0 {
		return false
	}
	sq := math.Sqrt(disc)
	t1 := (-B - sq) / (2 * A)
	t2 := (-B + sq) / (2 * A)
	// any intersection with the interior of the segment counts
	if (t1 > 0.02 && t1 < 0.98) || (t2 > 0.02 && t2 < 0.98) {
		return true
	}
	// segment fully inside obstacle
	if t1 <= 0 && t2 >= 1 {
		return true
	}
	return false
}

func (w *World) segmentClear(a, b Point, obs []navObstacle) bool {
	for _, o := range obs {
		if segmentHitsEllipse(a, b, o) {
			return false
		}
	}
	return true
}

func dist2d(a, b Point) float64 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	return math.Sqrt(dx*dx + dy*dy)
}

type navItem struct {
	idx int
	d   float64
}
type navHeap []navItem

func (h navHeap) Len() int           { return len(h) }
func (h navHeap) Less(i, j int) bool { return h[i].d < h[j].d }
func (h navHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *navHeap) Push(x any)        { *h = append(*h, x.(navItem)) }
func (h *navHeap) Pop() any {
	old := *h
	n := len(old)
	it := old[n-1]
	*h = old[:n-1]
	return it
}
