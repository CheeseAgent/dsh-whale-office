package main

import (
	"container/heap"
	"math"
)

// chairExemptMask returns the bitmask of "own seats" that contain either
// route endpoint. A whale's own seat sits on its chair, so that chair's
// clearance ring is exempted for the route so the whale can stand up and
// leave the chair. Every desk and every other chair remains a hard obstacle.
func (w *World) chairExemptMask(from, to Point) uint8 {
	var mask uint8
	for i := 0; i < 6; i++ {
		st := &w.Stations[i]
		poly := chairFootprintAt(st.SeatX(), st.SeatY())
		if polyContains(poly, from) || polyContains(poly, to) {
			mask |= 1 << uint(i)
		}
	}
	return mask
}

// RouteNav returns a walkable polyline from `from` to `to`.
//
// Model:
//   - The walkable area is the room floor diamond minus the whale-clearance
//     neighbourhood of every measured desk, chair and visible prop footprint
//     (see nav.go / footprints.go).
//   - An 8-direction A* runs on a 4-native-px grid, refusing to cut corners,
//     then the cell path is greedily straightened with clearance-preserving
//     line-of-sight checks.
//   - The chair that contains an endpoint (the seat a whale starts from or
//     walks back to) is exempted for that route so the whale can leave/enter
//     its own chair; all desks and every other chair remain blocked.
func (w *World) RouteNav(from, to Point) []Point {
	if dist2d(from, to) < 0.5 {
		return []Point{from}
	}
	exempt := w.chairExemptMask(from, to)
	if w.segmentWalkable(from, to, exempt) {
		return []Point{from, to}
	}
	g := w.navGrid()
	start, ok1 := w.nearestWalkablePoint(from, exempt, 260)
	goal, ok2 := w.nearestWalkablePoint(to, exempt, 260)
	if !ok1 || !ok2 {
		return []Point{from, to}
	}
	cols, rows := g.cols, g.rows
	sx := int(math.Round((start.X - navX0) / navStep))
	sy := int(math.Round((start.Y - navY0) / navStep))
	gx := int(math.Round((goal.X - navX0) / navStep))
	gy := int(math.Round((goal.Y - navY0) / navStep))
	startIdx := sy*cols + sx
	goalIdx := gy*cols + gx
	if startIdx == goalIdx {
		return []Point{from, to}
	}
	total := cols * rows
	gScore := make([]float64, total)
	for i := range gScore {
		gScore[i] = math.Inf(1)
	}
	parent := make([]int32, total)
	for i := range parent {
		parent[i] = -1
	}
	closed := make([]bool, total)
	heur := func(ix, iy int) float64 {
		dx := math.Abs(float64(ix - gx))
		dy := math.Abs(float64(iy - gy))
		mn := math.Min(dx, dy)
		return (dx + dy) + (math.Sqrt2-2.0)*mn
	}
	open := &navHeap{{idx: startIdx, d: heur(sx, sy)}}
	heap.Init(open)
	gScore[startIdx] = 0
	found := false
	dirs := [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	for open.Len() > 0 {
		it := heap.Pop(open).(navItem)
		if closed[it.idx] {
			continue
		}
		closed[it.idx] = true
		if it.idx == goalIdx {
			found = true
			break
		}
		cx, cy := it.idx%cols, it.idx/cols
		for _, d := range dirs {
			nx, ny := cx+d[0], cy+d[1]
			if !g.cellWalkable(nx, ny, exempt) {
				continue
			}
			if d[0] != 0 && d[1] != 0 {
				if !g.cellWalkable(cx+d[0], cy, exempt) || !g.cellWalkable(cx, cy+d[1], exempt) {
					continue
				}
			}
			nid := ny*cols + nx
			if closed[nid] {
				continue
			}
			cost := 1.0
			if d[0] != 0 && d[1] != 0 {
				cost = math.Sqrt2
			}
			ng := gScore[it.idx] + cost
			if ng < gScore[nid] {
				gScore[nid] = ng
				parent[nid] = int32(it.idx)
				heap.Push(open, navItem{idx: nid, d: ng + heur(nx, ny)})
			}
		}
	}
	if !found {
		return []Point{from, to}
	}
	cells := make([]int, 0, 64)
	for cur := goalIdx; cur >= 0; cur = int(parent[cur]) {
		cells = append(cells, cur)
		if cur == startIdx {
			break
		}
	}
	raw := make([]Point, 0, len(cells)+2)
	raw = append(raw, from)
	for i := len(cells) - 1; i >= 0; i-- {
		c := cells[i]
		p := Point{X: navX0 + float64(c%cols)*navStep, Y: navY0 + float64(c/cols)*navStep}
		if dist2d(p, raw[len(raw)-1]) > 0.05 {
			raw = append(raw, p)
		}
	}
	if dist2d(to, raw[len(raw)-1]) > 0.05 {
		raw = append(raw, to)
	} else {
		raw[len(raw)-1] = to
	}
	// Greedy line-of-sight straightening: from each anchor jump to the
	// farthest later point still reachable with full whale clearance.
	out := make([]Point, 0, len(raw))
	out = append(out, raw[0])
	for i := 0; i < len(raw)-1; {
		j := len(raw) - 1
		for j > i+1 {
			if w.segmentWalkable(raw[i], raw[j], exempt) {
				break
			}
			j--
		}
		out = append(out, raw[j])
		i = j
	}
	return out
}
