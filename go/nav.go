package main

// Footprint-based navigation model.
//
// Every desk, every chair and every visible prop contributes a measured
// convex ground polygon (see footprints.go). The whale's ground contact is
// an ellipse about 62 native px wide, which becomes a circle of radius
// navClearance in "iso-scaled" space (x unchanged, y doubled so the 2:1
// isometric floor is metric). A cell is walkable when its centre is inside
// the room floor diamond and at least navClearance away from every obstacle
// polygon.
//
// Chairs are special: a whale sits *on* its own chair, so chair footprints
// are tracked per-chair (bitmask) and the chair at a route endpoint is
// exempted for that route. Everything else is a hard obstacle regardless of
// whether the furniture was moved.

import (
	"fmt"
	"math"
	"strings"
)

const (
	navStep       = 4.0
	navClearance  = 27.0
	navFloorInset = 10.0
	navX0         = 156.0
	navY0         = 228.0
	navX1         = 1180.0
	navY1         = 752.0
)

// walkFloorPoly is the room's walkable 9x9-tile diamond (tile half diagonals
// 55.5 x 27.75), measured from the union of the PlacementSlots grid.
var walkFloorPoly = []Point{
	{X: 168.0, Y: 490.2}, {X: 667.5, Y: 240.45},
	{X: 1167.0, Y: 490.2}, {X: 667.5, Y: 739.95},
}

type navObsKind uint8

const (
	navObsDesk navObsKind = iota
	navObsChair
	navObsProp
)

type navObstacle struct {
	name  string
	kind  navObsKind
	index int // station index for desks / chairs, -1 for props
	poly  []Point
}

// navObstacles returns the measured ground footprint of every desk, chair
// and visible prop in the current layout.
func (w *World) navObstacles() []navObstacle {
	obs := make([]navObstacle, 0, 12+len(PropOrder))
	for i := 0; i < 6; i++ {
		st := &w.Stations[i]
		obs = append(obs, navObstacle{
			name:  "desk" + itoa(i),
			kind:  navObsDesk,
			index: i,
			poly:  deskFootprintAt(st.DeskX, st.DeskY),
		})
	}
	for i := 0; i < 6; i++ {
		st := &w.Stations[i]
		obs = append(obs, navObstacle{
			name:  "chair" + itoa(i),
			kind:  navObsChair,
			index: i,
			poly:  chairFootprintAt(st.SeatX(), st.SeatY()),
		})
	}
	for _, id := range PropOrder {
		if !w.propVisible(id) {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			continue
		}
		if poly := propFootprintPoly(id, pos); len(poly) >= 3 {
			obs = append(obs, navObstacle{name: id, kind: navObsProp, index: -1, poly: poly})
		}
	}
	return obs
}

// polyContains reports whether p lies inside the convex polygon (edges
// included).
func polyContains(poly []Point, p Point) bool {
	inside := false
	n := len(poly)
	for i := 0; i < n; i++ {
		a, b := poly[i], poly[(i+1)%n]
		if (a.Y > p.Y) != (b.Y > p.Y) {
			xi := a.X + (p.Y-a.Y)*(b.X-a.X)/(b.Y-a.Y)
			if p.X < xi {
				inside = !inside
			}
		}
	}
	return inside
}

// polyDistScaled returns the distance from p to the polygon in iso-scaled
// space (x native, y doubled). Zero when p is inside.
func polyDistScaled(poly []Point, p Point) float64 {
	if polyContains(poly, p) {
		return 0
	}
	px, py := p.X, p.Y*2.0
	best := math.Inf(1)
	n := len(poly)
	for i := 0; i < n; i++ {
		a, b := poly[i], poly[(i+1)%n]
		ax, ay := a.X, a.Y*2.0
		bx, by := b.X, b.Y*2.0
		dx, dy := bx-ax, by-ay
		l2 := dx*dx + dy*dy
		t := 0.0
		if l2 > 1e-9 {
			t = ((px-ax)*dx + (py-ay)*dy) / l2
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
		}
		ddx, ddy := px-(ax+t*dx), py-(ay+t*dy)
		d := math.Sqrt(ddx*ddx + ddy*ddy)
		if d < best {
			best = d
		}
	}
	return best
}

// floorDistScaled returns the signed distance (iso-scaled px) from p to the
// room floor diamond border; positive inside.
func floorDistScaled(p Point) float64 {
	dx := math.Abs(p.X - 667.5)
	dy := math.Abs(p.Y-490.2) * 2.0
	return (499.5 - dx - dy) / math.Sqrt2
}

// navGrid is the cached per-layout walkability raster. other marks cells
// blocked by the floor border, by any desk body + desk clearance rim or by
// any prop clearance zone (all permanently blocking). chairs marks the chair
// clearance zones (bit i = chair i): a whale sitting on its own chair may
// walk through that chair's ring, so the ring is exempted for the chair that
// contains a route endpoint.
type navGrid struct {
	key       string
	cols      int
	rows      int
	other     []bool
	chairs    []uint8
	deskPolys [][]Point
}

func (w *World) navLayoutKey() string {
	var b strings.Builder
	b.WriteString(w.ThemeName)
	for i := 0; i < 6; i++ {
		st := &w.Stations[i]
		fmt.Fprintf(&b, "|s%d:%.2f,%.2f", i, st.DeskX, st.DeskY)
	}
	for _, id := range PropOrder {
		pos, ok := w.PropState[id]
		if !ok {
			b.WriteString("|" + id + ":x")
			continue
		}
		fmt.Fprintf(&b, "|%s:%.2f,%.2f,%t", id, pos.X, pos.Y, pos.Flip)
	}
	return b.String()
}

func (w *World) navGrid() *navGrid {
	key := w.navLayoutKey()
	if w.navCache != nil && w.navCache.key == key {
		return w.navCache
	}
	cols := int(math.Round((navX1-navX0)/navStep)) + 1
	rows := int(math.Round((navY1-navY0)/navStep)) + 1
	g := &navGrid{
		key:    key,
		cols:   cols,
		rows:   rows,
		other:  make([]bool, cols*rows),
		chairs: make([]uint8, cols*rows),
	}
	obs := w.navObstacles()
	for i := range obs {
		if obs[i].kind == navObsDesk {
			g.deskPolys = append(g.deskPolys, obs[i].poly)
		}
	}
	for iy := 0; iy < rows; iy++ {
		y := navY0 + float64(iy)*navStep
		for ix := 0; ix < cols; ix++ {
			x := navX0 + float64(ix)*navStep
			idx := iy*cols + ix
			p := Point{X: x, Y: y}
			if floorDistScaled(p) < navFloorInset {
				g.other[idx] = true
				continue
			}
			for oi := range obs {
				o := &obs[oi]
				if o.kind == navObsChair {
					if polyDistScaled(o.poly, p) < navClearance {
						g.chairs[idx] |= 1 << uint(o.index)
					}
					continue
				}
				// Desks and props are permanent obstacles: the desk body hull
				// plus the whale clearance ring (which also gives a 2.5px
				// safety rim so grid segments can never graze the desk hull).
				if polyDistScaled(o.poly, p) < navClearance {
					g.other[idx] = true
					break
				}
			}
		}
	}
	w.navCache = g
	return g
}

func (g *navGrid) cellWalkable(ix, iy int, exempt uint8) bool {
	if ix < 0 || iy < 0 || ix >= g.cols || iy >= g.rows {
		return false
	}
	i := iy*g.cols + ix
	if g.other[i] {
		return false
	}
	return g.chairs[i]&^exempt == 0
}

// pointWalkable reports whether the grid cell containing p is walkable.
func (g *navGrid) pointWalkable(p Point, exempt uint8) bool {
	ix := int(math.Round((p.X - navX0) / navStep))
	iy := int(math.Round((p.Y - navY0) / navStep))
	return g.cellWalkable(ix, iy, exempt)
}

// pointWalkableNav is the grid test plus an exact desk-body/clearance test,
// so a sample point that rasterises into an exempted chair-ring cell near a
// desk can never sneak into the desk's footprint or its clearance rim.
func (w *World) pointWalkableNav(g *navGrid, p Point, exempt uint8) bool {
	for _, dp := range g.deskPolys {
		if polyDistScaled(dp, p) < navClearance-2.0 {
			return false
		}
	}
	return g.pointWalkable(p, exempt)
}

// pointClear is the exact geometric clearance test (no rasterisation).
// Desks and props always keep the full clearance; a chair's ring is skipped
// for the exempted own seat i (bit i set).
func (w *World) pointClear(p Point, exempt uint8) bool {
	if floorDistScaled(p) < navFloorInset {
		return false
	}
	for _, o := range w.navObstacles() {
		if o.kind == navObsChair && exempt&(1<<uint(o.index)) != 0 {
			continue
		}
		if polyDistScaled(o.poly, p) < navClearance {
			return false
		}
	}
	return true
}

// nearestWalkablePoint finds the closest walkable grid cell centre around p.
func (w *World) nearestWalkablePoint(p Point, exempt uint8, maxRadius float64) (Point, bool) {
	g := w.navGrid()
	bx := int(math.Round((p.X - navX0) / navStep))
	by := int(math.Round((p.Y - navY0) / navStep))
	if g.cellWalkable(bx, by, exempt) {
		return Point{X: navX0 + float64(bx)*navStep, Y: navY0 + float64(by)*navStep}, true
	}
	maxR := int(math.Ceil(maxRadius / navStep))
	bestD := math.Inf(1)
	var best Point
	found := false
	for r := 1; r <= maxR; r++ {
		for iy := by - r; iy <= by+r; iy++ {
			for ix := bx - r; ix <= bx+r; ix++ {
				if absInt(ix-bx) != r && absInt(iy-by) != r {
					continue
				}
				if !g.cellWalkable(ix, iy, exempt) {
					continue
				}
				cx := navX0 + float64(ix)*navStep
				cy := navY0 + float64(iy)*navStep
				d := (cx-p.X)*(cx-p.X) + (cy-p.Y)*(cy-p.Y)
				if d < bestD {
					bestD = d
					best = Point{X: cx, Y: cy}
					found = true
				}
			}
		}
		if found {
			return best, true
		}
	}
	return Point{}, false
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// snapWalkPoint returns p unchanged when it has full whale clearance;
// otherwise it snaps to the nearest walkable cell centre.
func (w *World) snapWalkPoint(p Point) (Point, bool) {
	if w.pointClear(p, 0) {
		return p, true
	}
	return w.nearestWalkablePoint(p, 0, 240)
}

// polylineWalkable samples a polyline every ~2 native px against the cached
// walkability grid.
func (w *World) polylineWalkable(pts []Point, exempt uint8) bool {
	if len(pts) == 0 {
		return true
	}
	g := w.navGrid()
	if !w.pointWalkableNav(g, pts[0], exempt) {
		return false
	}
	for k := 0; k+1 < len(pts); k++ {
		a, b := pts[k], pts[k+1]
		l := dist2d(a, b)
		n := int(l/2.0) + 1
		for s := 1; s <= n; s++ {
			t := float64(s) / float64(n)
			p := Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
			if !w.pointWalkableNav(g, p, exempt) {
				return false
			}
		}
	}
	return true
}

// segmentWalkable checks one segment against the cached walkability grid.
func (w *World) segmentWalkable(a, b Point, exempt uint8) bool {
	g := w.navGrid()
	if !w.pointWalkableNav(g, a, exempt) || !w.pointWalkableNav(g, b, exempt) {
		return false
	}
	l := dist2d(a, b)
	n := int(l/2.0) + 1
	for s := 1; s < n; s++ {
		t := float64(s) / float64(n)
		p := Point{X: a.X + (b.X-a.X)*t, Y: a.Y + (b.Y-a.Y)*t}
		if !w.pointWalkableNav(g, p, exempt) {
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
