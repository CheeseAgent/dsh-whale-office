package main

import (
	"math"
	"path/filepath"
	"testing"
)

// Layout snapshot taken 2026-12-28 after the user decorated: stations reset to
// defaults, coffee machine dragged to slot 60 (far left), mooncakes table to
// slot 71; resolved theme was "default" (coffee + water visible).
const navTestStations = `{"s0":{"deskX":700,"deskY":372},"s1":{"deskX":825,"deskY":434},"s2":{"deskX":950,"deskY":497},"s3":{"deskX":435,"deskY":498},"s4":{"deskX":560,"deskY":561},"s5":{"deskX":685,"deskY":623}}`

const navTestFurniture = `{"water_cooler":{"slot":8,"flip":false,"x":1111.5,"y":492.2},"coffee_machine":{"slot":60,"flip":false,"x":278.5,"y":460.8},"christmas_tree":{"slot":60,"flip":false,"x":278.5,"y":460.8},"kumquat_tree":{"slot":60,"flip":false,"x":278.5,"y":460.8},"jack_o_lantern":{"slot":60,"flip":false,"x":278.5,"y":460.8},"mooncakes_table":{"slot":71,"flip":false,"x":335.5,"y":544.2},"rose_bouquet":{"slot":60,"flip":false,"x":278.5,"y":460.8},"sakura_bonsai":{"slot":60,"flip":false,"x":278.5,"y":460.8}}`

func navTestWorld(t *testing.T, theme string) *World {
	t.Helper()
	w := stationTestWorld(t, theme, navTestStations, navTestFurniture)
	net, err := loadIdleNetwork(filepath.Join("..", "pet"))
	if err != nil {
		t.Fatalf("loadIdleNetwork: %v", err)
	}
	w.IdleNetwork = net
	return w
}

func navEdgeKey(a, b Point) [4]int {
	return [4]int{int(math.Round(a.X)), int(math.Round(a.Y)), int(math.Round(b.X)), int(math.Round(b.Y))}
}

// TestRouteNavFollowsCorridors is the regression guard for the "寻路算法很怪、
// 经常穿模" bug: RouteNav used to add all-pairs visibility shortcuts between the
// 244 baked route vertices, so Dijkstra invented straight lines cutting across
// rows of desks (seat s0→visit5 dropped straight down at x≈646 through three
// desks; chat legs did the same). Now every intermediate segment must be a
// pre-baked corridor edge; arbitrary endpoints may only add one clear straight
// attachment hop at the start / end of the route.
func TestRouteNavFollowsCorridors(t *testing.T) {
	w := navTestWorld(t, "default")
	edge := map[[4]int]bool{}
	for _, dests := range w.IdleNetwork.Routes {
		for _, pts := range dests {
			for i := 0; i+1 < len(pts); i++ {
				edge[navEdgeKey(pts[i], pts[i+1])] = true
				edge[navEdgeKey(pts[i+1], pts[i])] = true
			}
		}
	}
	obs := w.navObstacles()
	boxes := w.movedObstacleBoxes()
	if len(boxes) == 0 {
		t.Fatalf("expected the moved coffee machine to be reported as a moved obstacle")
	}
	checked := 0
	for _, a := range w.IdleNetwork.NodeOrder {
		for _, b := range w.IdleNetwork.NodeOrder {
			if a == b {
				continue
			}
			from, _ := w.IdleNodePoint(a)
			to, _ := w.IdleNodePoint(b)
			if dist2d(from, to) < 0.5 {
				// loop0 and nap1 share the same floor spot → single-point route.
				continue
			}
			pts := w.RouteNav(from, to)
			if len(pts) < 2 {
				t.Errorf("RouteNav(%s->%s) returned %d points", a, b, len(pts))
				continue
			}
			if _, _, _ = obs, boxes, edge; len(pts) == 2 && !edge[navEdgeKey(pts[0], pts[1])] {
				if !w.segmentClearStrict(from, to, obs, boxes) {
					t.Errorf("RouteNav(%s->%s) fell back to an unchecked straight line: %v", a, b, pts)
				}
				checked++
				continue
			}
			for k := 0; k+1 < len(pts); k++ {
				if edge[navEdgeKey(pts[k], pts[k+1])] {
					continue
				}
				firstHop := k == 0 && dist2d(pts[0], from) < 0.11 && w.segmentClearStrict(from, pts[1], obs, boxes)
				lastHop := k+1 == len(pts)-1 && dist2d(pts[k+1], to) < 0.11 && w.segmentClearStrict(pts[k], to, obs, boxes)
				if !firstHop && !lastHop {
					t.Errorf("RouteNav(%s->%s) uses an off-corridor shortcut %v -> %v (full: %v)", a, b, pts[k], pts[k+1], pts)
				}
			}
			checked++
		}
	}
	if checked < 650 {
		t.Errorf("only checked %d node pairs, expected the full 27x26 network", checked)
	}
	// Concrete old-regression sample: seat s0 -> visit5 must not take the
	// former vertical column shortcut (x≈646..647 straight through the desks).
	from, _ := w.IdleNodePoint("s0")
	to, _ := w.IdleNodePoint("visit5")
	pts := w.RouteNav(from, to)
	for _, p := range pts {
		if math.Abs(p.X-646) < 3 && p.Y > 430 && p.Y < 600 {
			t.Errorf("s0->visit5 still passes through the old vertical shortcut vertex %v (route %v)", p, pts)
		}
	}
}

// TestMovedCoffeeMachineStandAndDrinkRoute covers the other half of the
// clipping complaint: after dragging the coffee machine to the far-left slot
// 60, its default left-side stand point was outside the floor, so whales stood
// half inside the wall / overlapped the machine. The stand now mirrors to the
// right side when the default side is outside the walkable floor.
func TestMovedCoffeeMachineStandAndDrinkRoute(t *testing.T) {
	w := navTestWorld(t, "default")
	sp, ok := w.standPoint("coffee_machine")
	if !ok {
		t.Fatalf("coffee_machine has no stand point")
	}
	if math.Abs(sp.X-330.5) > 0.01 || math.Abs(sp.Y-476.8) > 0.01 {
		t.Errorf("moved coffee machine stand = (%.1f,%.1f), want mirrored right-side stand (330.5,476.8)", sp.X, sp.Y)
	}
	ws, ok := w.standPoint("water_cooler")
	if !ok || math.Abs(ws.X-1063.5) > 0.01 || math.Abs(ws.Y-508.2) > 0.01 {
		t.Errorf("water cooler stand = (%v,%v), default left-side stand should be unchanged", ws, ok)
	}
	// Coffee at its default slot 27 keeps the original left stand (502.5,394.8).
	w2 := stationTestWorld(t, "default", `{"s0":{"deskX":700,"deskY":372},"s1":{"deskX":825,"deskY":434},"s2":{"deskX":950,"deskY":497},"s3":{"deskX":435,"deskY":498},"s4":{"deskX":560,"deskY":561},"s5":{"deskX":685,"deskY":623}}`, `{"coffee_machine":{"slot":27,"flip":false,"x":554.5,"y":378.8}}`)
	if sp2, ok := w2.standPoint("coffee_machine"); !ok || math.Abs(sp2.X-502.5) > 0.01 || math.Abs(sp2.Y-394.8) > 0.01 {
		t.Errorf("default-position coffee stand = (%v,%v), want (502.5,394.8)", sp2, ok)
	}
	w.IdleNetwork, _ = loadIdleNetwork(filepath.Join("..", "pet"))
	plan, ok := w.GetIdleDrinkRoute("nap1", "coffee_machine")
	if !ok || plan == nil {
		t.Fatalf("GetIdleDrinkRoute(nap1, coffee_machine) failed")
	}
	if d := dist2d(plan.Points[len(plan.Points)-1], sp); d > 0.01 {
		t.Errorf("drink route ends at %v, want stand %v", plan.Points[len(plan.Points)-1], sp)
	}
	// The last hop (gateway -> stand) must not cut through the coffee machine
	// sprite (native box x232..326, y348..474).
	coffeeBox := []navBox{{232, 348, 326, 474}}
	if len(plan.Points) >= 2 && polylineHitsBoxes(plan.Points[len(plan.Points)-2:], coffeeBox) {
		t.Errorf("final drink leg cuts through the coffee machine: %v -> %v", plan.Points[len(plan.Points)-2], plan.Points[len(plan.Points)-1])
	}
	// All route points stay inside the room's floor area.
	for _, p := range plan.Points {
		if p.X < 223 || p.X > 1146 || p.Y < 300 || p.Y > 720 {
			t.Errorf("drink route point %v leaves the room floor", p)
		}
	}
}

// TestMovedPropOnCorridorForcesDetour: when a visible prop is parked right on a
// corridor hub, the baked corridor routes through that hub must be rejected and
// the router must produce a detour (grid fallback) that does not cut through
// the prop's footprint — instead of falling back to a straight穿模 line.
func TestMovedPropOnCorridorForcesDetour(t *testing.T) {
	w := navTestWorld(t, "default")
	// Put the coffee machine on the busy corridor hub (930,550).
	cm := w.PropState["coffee_machine"]
	cm.Slot = 9
	cm.X, cm.Y = 930.0, 550.0
	cm.Flip = false
	w.PropState["coffee_machine"] = cm
	boxes := w.movedObstacleBoxes()
	found := false
	for _, b := range boxes {
		// coffee visual footprint around (930,550): x 883..977, y 437..563
		if b.l < 910 && b.r > 950 && b.t < 520 && b.b > 540 {
			found = true
		}
	}
	if !found {
		t.Fatalf("moved coffee machine hub not detected in moved obstacle boxes: %v", boxes)
	}
	for _, pair := range [][2]string{{"loop5", "water"}, {"loop6", "water"}, {"door", "water"}, {"water", "loop5"}} {
		pts := w.IdleRoutePoints(pair[0], pair[1])
		if len(pts) < 2 {
			t.Errorf("%s->%s returned too few points", pair[0], pair[1])
			continue
		}
		if polylineHitsBoxes(pts, boxes) {
			t.Errorf("%s->%s still cuts through the moved prop footprint: %v", pair[0], pair[1], pts)
		}
	}
	// A static corridor not obstructed by the moved prop keeps its baked shape.
	pts := w.IdleRoutePoints("door", "loop1")
	baked := w.IdleNetwork.Routes["door"]["loop1"]
	if len(pts) != len(baked) {
		t.Errorf("door->loop1 route was re-routed unnecessarily: %d pts vs baked %d", len(pts), len(baked))
	}
}
