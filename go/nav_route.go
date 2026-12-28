package main

import (
	"container/heap"
	"math"
)

// RouteNav returns a walkable polyline from `from` to `to`.
//
// Routing model (reworked):
//   - The pre-baked corridor polylines in idle_routes.json are the trusted
//     walkable skeleton ("全息走廊"). Their vertices and edges form the graph.
//   - A route may start/end at arbitrary points (a live seat, a chat visit
//     spot, a facility stand point, or a whale's current position during a
//     reroute). Such endpoints attach to the corridor by a single clear
//     straight hop (checked against current obstacles).
//   - There are NO free visibility shortcuts between two corridor vertices.
//     The previous implementation added all-pairs visibility edges, so Dijkstra
//     invented straight lines cutting across rows of desks & magazine columns
//     (e.g. seat s0 → visit5 used to drop straight down at x≈646 through three
//     desks). Now every intermediate hop follows the baked corridors, which
//     only bend where the office was designed to be walked.
//   - Baked corridor edges that cross a *moved* desk/prop footprint are
//     dropped so a relocated coffee machine / desk cannot be walked through.
//   - Internal endpoints sitting inside the loose desk ellipses are allowed to
//     be entered/exited by the corridor, like before.
func (w *World) RouteNav(from, to Point) []Point {
	fallback := []Point{from, to}
	if dist2d(from, to) < 0.5 {
		return []Point{from}
	}
	obs := w.navObstacles()
	boxes := w.movedObstacleBoxes()
	if w.segmentClearStrict(from, to, obs, boxes) {
		return fallback
	}

	type navNode struct {
		p   Point
		key int64
	}
	nodes := make([]navNode, 0, 512)
	index := make(map[int64]int, 512)
	keyOf := func(p Point) int64 {
		return int64(math.Round(p.X))*100000 + int64(math.Round(p.Y))
	}
	add := func(p Point) (int, bool) {
		k := keyOf(p)
		if idx, ok := index[k]; ok {
			return idx, true
		}
		nodes = append(nodes, navNode{p: p, key: k})
		index[k] = len(nodes) - 1
		return len(nodes) - 1, false
	}

	// Corridor skeleton: every vertex & consecutive pair of the pre-baked routes.
	safeEdges := make([][2]int, 0, 1024)
	if w.IdleNetwork != nil {
		for fromKey, dests := range w.IdleNetwork.Routes {
			if fromKey == "" {
				continue
			}
			for _, pts := range dests {
				prev := -1
				for _, p := range pts {
					idx, _ := add(p)
					if prev >= 0 && prev != idx {
						if !polylineHitsBoxes([]Point{nodes[prev].p, nodes[idx].p}, boxes) {
							safeEdges = append(safeEdges, [2]int{prev, idx})
						}
					}
					prev = idx
				}
			}
		}
	}

	startIdx, startExisted := add(from)
	endIdx, endExisted := add(to)
	n := len(nodes)
	if n > 800 {
		n = 800
	}
	if startIdx >= n || endIdx >= n {
		return fallback
	}

	type edge struct {
		to int
		w  float64
	}
	adj := make([][]edge, n)
	addEdge := func(a, b int, wt float64) {
		if a == b || a < 0 || b < 0 || a >= n || b >= n || math.IsNaN(wt) || math.IsInf(wt, 0) {
			return
		}
		adj[a] = append(adj[a], edge{b, wt})
	}
	for _, e := range safeEdges {
		a, b := e[0], e[1]
		if a >= n || b >= n {
			continue
		}
		d := dist2d(nodes[a].p, nodes[b].p)
		addEdge(a, b, d)
		addEdge(b, a, d)
	}

	// Attach arbitrary endpoints to the corridor with one clear straight hop.
	if !startExisted {
		for j := 0; j < n; j++ {
			if j == startIdx || j == endIdx {
				continue
			}
			if w.segmentClearStrict(from, nodes[j].p, obs, boxes) {
				addEdge(startIdx, j, dist2d(from, nodes[j].p))
			}
		}
	}
	if !endExisted {
		for i := 0; i < n; i++ {
			if i == endIdx || i == startIdx {
				continue
			}
			if w.segmentClearStrict(nodes[i].p, to, obs, boxes) {
				addEdge(i, endIdx, dist2d(nodes[i].p, to))
			}
		}
	}

	// Dijkstra
	const inf = math.MaxFloat64
	dist := make([]float64, n)
	prev := make([]int, n)
	for i := range dist {
		dist[i] = inf
		prev[i] = -1
	}
	dist[startIdx] = 0
	pq := &navHeap{{idx: startIdx, d: 0}}
	heap.Init(pq)
	for pq.Len() > 0 {
		cur := heap.Pop(pq).(navItem)
		if cur.d > dist[cur.idx] {
			continue
		}
		if cur.idx == endIdx {
			break
		}
		for _, e := range adj[cur.idx] {
			nd := cur.d + e.w
			if nd < dist[e.to] {
				dist[e.to] = nd
				prev[e.to] = cur.idx
				heap.Push(pq, navItem{idx: e.to, d: nd})
			}
		}
	}
	if prev[endIdx] == -1 {
		// The corridor is cut (e.g. a dragged prop parks on a hub). Fall back to
		// a small grid search around the current obstacles + moved footprints.
		if g := w.routeNavGrid(from, to, obs, boxes); len(g) >= 2 {
			return g
		}
		return fallback
	}
	rev := make([]Point, 0, 32)
	for cur := endIdx; cur >= 0; cur = prev[cur] {
		rev = append(rev, nodes[cur].p)
		if cur == startIdx {
			break
		}
	}
	out := make([]Point, 0, len(rev))
	for i := len(rev) - 1; i >= 0; i-- {
		p := rev[i]
		if len(out) > 0 && dist2d(out[len(out)-1], p) < 0.05 {
			continue
		}
		out = append(out, p)
	}
	if len(out) < 2 {
		return fallback
	}
	return out
}

// routeNavGrid is the last-resort router used when moved furniture has cut the
// pre-baked corridor graph. It runs an 8-direction A* on a 10-native-px grid
// over the floor, treating obstacle ellipses and moved-footprint boxes as
// blocked, then straightens the result where a strictly clear shortcut exists.
func (w *World) routeNavGrid(from, to Point, obs []navObstacle, boxes []navBox) []Point {
	const (
		x0, y0 = 220.0, 320.0
		x1, y1 = 1140.0, 710.0
		step   = 10.0
	)
	cols := int((x1-x0)/step) + 1
	rows := int((y1-y0)/step) + 1
	blocked := func(ix, iy int) bool {
		if ix < 0 || iy < 0 || ix >= cols || iy >= rows {
			return true
		}
		p := Point{X: x0 + float64(ix)*step, Y: y0 + float64(iy)*step}
		for _, o := range obs {
			if o.contains(p) {
				return true
			}
		}
		return polylineHitsBoxes([]Point{p, p}, boxes)
	}
	// nearest free cell to a point
	cellOf := func(p Point) (int, int, bool) {
		bx := int(math.Round((p.X - x0) / step))
		by := int(math.Round((p.Y - y0) / step))
		bestD := math.MaxFloat64
		bi, bj := -1, -1
		for r := 0; r <= 4; r++ {
			for iy := by - r; iy <= by+r; iy++ {
				for ix := bx - r; ix <= bx+r; ix++ {
					if blocked(ix, iy) {
						continue
					}
					cx := x0 + float64(ix)*step
					cy := y0 + float64(iy)*step
					d := (cx-p.X)*(cx-p.X) + (cy-p.Y)*(cy-p.Y)
					if d < bestD {
						bestD, bi, bj = d, ix, iy
					}
				}
			}
			if bi >= 0 {
				break
			}
		}
		return bi, bj, bi >= 0
	}
	sx, sy, ok1 := cellOf(from)
	gx, gy, ok2 := cellOf(to)
	if !ok1 || !ok2 {
		return nil
	}
	if sx == gx && sy == gy {
		return []Point{from, to}
	}
	type gnode struct {
		ix, iy int
		g, f   float64
		open   bool
		closed bool
		parent int
	}
	total := cols * rows
	nodes := make([]gnode, total)
	for iy := 0; iy < rows; iy++ {
		for ix := 0; ix < cols; ix++ {
			nodes[iy*cols+ix] = gnode{ix: ix, iy: iy, parent: -1}
		}
	}
	idx := func(ix, iy int) int { return iy*cols + ix }
	heur := func(ix, iy int) float64 {
		dx := math.Abs(float64(ix - gx))
		dy := math.Abs(float64(iy - gy))
		mn := math.Min(dx, dy)
		return (dx - mn) + mn*math.Sqrt2
	}
	// simple slice-based open list
	open := make([]int, 0, 256)
	push := func(id int) { open = append(open, id) }
	pop := func() int {
		best := 0
		for i := 1; i < len(open); i++ {
			if nodes[open[i]].f < nodes[open[best]].f {
				best = i
			}
		}
		id := open[best]
		open = append(open[:best], open[best+1:]...)
		return id
	}
	startID := idx(sx, sy)
	goalID := idx(gx, gy)
	nodes[startID].g = 0
	nodes[startID].f = heur(sx, sy)
	nodes[startID].open = true
	push(startID)
	dirs := [8][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	found := false
	for len(open) > 0 {
		cur := pop()
		if cur == goalID {
			found = true
			break
		}
		c := &nodes[cur]
		if c.closed {
			continue
		}
		c.closed = true
		for _, d := range dirs {
			nx, ny := c.ix+d[0], c.iy+d[1]
			if blocked(nx, ny) {
				continue
			}
			if d[0] != 0 && d[1] != 0 && (blocked(c.ix+d[0], c.iy) || blocked(c.ix, c.iy+d[1])) {
				continue
			}
			nid := idx(nx, ny)
			n := &nodes[nid]
			if n.closed {
				continue
			}
			cost := 1.0
			if d[0] != 0 && d[1] != 0 {
				cost = math.Sqrt2
			}
			ng := c.g + cost
			if !n.open || ng < n.g {
				n.g = ng
				n.f = ng + heur(nx, ny)
				n.parent = cur
				n.open = true
				push(nid)
			}
		}
	}
	if !found {
		return nil
	}
	raw := make([]Point, 0, 64)
	raw = append(raw, from)
	for cur := goalID; cur >= 0 && cur != startID; cur = nodes[cur].parent {
		n := nodes[cur]
		raw = append(raw, Point{X: x0 + float64(n.ix)*step, Y: y0 + float64(n.iy)*step})
	}
	// reverse (from goal back to start) while skipping the start anchor; prepend from.
	for l, r := 1, len(raw)-1; l < r; l, r = l+1, r-1 {
		raw[l], raw[r] = raw[r], raw[l]
	}
	raw = append(raw, to)
	// Greedy line-of-sight simplification with strict clearance.
	out := []Point{raw[0]}
	i := 0
	for i < len(raw)-1 {
		j := len(raw) - 1
		for j > i+1 {
			if w.segmentClearStrict(raw[i], raw[j], obs, boxes) {
				break
			}
			j--
		}
		out = append(out, raw[j])
		i = j
	}
	return out
}
