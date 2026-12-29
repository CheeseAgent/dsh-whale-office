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

// assertRouteHasClearance samples the polyline every pixel and verifies that
// it stays inside the floor and outside every footprint's whale-clearance
// zone, except for the exempted own seat (chair + desk clearance ring).
func assertRouteHasClearance(t *testing.T, w *World, pts []Point, exempt uint8, label string) {
	t.Helper()
	if len(pts) < 2 {
		t.Errorf("%s: route has %d points", label, len(pts))
		return
	}
	obs := w.navObstacles()
	for k := 0; k+1 < len(pts); k++ {
		a, b := pts[k], pts[k+1]
		L := dist2d(a, b)
		n := int(L/1.0) + 1
		for s := 0; s <= n; s++ {
			tt := float64(s) / float64(n)
			p := Point{X: a.X + (b.X-a.X)*tt, Y: a.Y + (b.Y-a.Y)*tt}
			if floorDistScaled(p) < 0 {
				t.Errorf("%s: point %v leaves the room floor", label, p)
				return
			}
			for _, o := range obs {
				if o.kind == navObsDesk && polyContains(o.poly, p) {
					t.Errorf("%s: point %v is inside %s", label, p, o.name)
					return
				}
				if o.kind == navObsChair && exempt&(1<<uint(o.index)) != 0 {
					continue
				}
				if o.kind == navObsDesk && exempt&(1<<uint(o.index)) != 0 {
					// The whale sits 23.7 scaled px from its own desk, so the
					// seat point and the few pixels right next to it are
					// inside the nominal desk clearance. Allow only that tiny
					// endpoint neighbourhood, never the rest of the desk edge.
					st := &w.Stations[o.index]
					if dist2d(p, Point{X: st.SeatX(), Y: st.SeatY()}) < 24.0 {
						continue
					}
				}
				// The raster grid is 4 px, so allow ~4 px of sampling slack on
				// top of the exact clearance requirement.
				if d := polyDistScaled(o.poly, p); d < navClearance-4.5 {
					t.Errorf("%s: point %v has clearance %.1f to %s (need %.1f)", label, p, d, o.name, navClearance)
					return
				}
			}
		}
	}
}

// TestRouteNavAvoidsAllFootprints is the regression guard for "小鲸鱼钻到桌子
// 底下/穿模": every desk, chair and visible prop now contributes a measured
// floor polygon, and every route between any two live idle nodes must keep
// the whale's clearance from all of them.
func TestRouteNavAvoidsAllFootprints(t *testing.T) {
	w := navTestWorld(t, "default")
	if len(w.navObstacles()) < 12+2 {
		t.Fatalf("expected 6 desks + 6 chairs + visible props obstacles, got %d", len(w.navObstacles()))
	}
	// Node positions must themselves be valid standing spots (snapped out of
	// footprints when an authored node is covered by furniture).
	for _, k := range w.IdleNetwork.NodeOrder {
		p, ok := w.IdleNodePoint(k)
		if !ok {
			t.Fatalf("IdleNodePoint(%s) failed", k)
		}
		if k == "s0" || k == "s1" || k == "s2" || k == "s3" || k == "s4" || k == "s5" {
			continue // seats sit on their own (exempt) chair
		}
		if !w.pointClear(p, 0) {
			t.Errorf("idle node %s at %v has no whale clearance", k, p)
		}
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
				continue
			}
			pts := w.RouteNav(from, to)
			if len(pts) < 2 {
				t.Errorf("RouteNav(%s->%s) returned %d points", a, b, len(pts))
				continue
			}
			if dist2d(pts[0], from) > 0.05 || dist2d(pts[len(pts)-1], to) > 0.05 {
				t.Errorf("RouteNav(%s->%s) endpoints %v..%v, want %v..%v", a, b, pts[0], pts[len(pts)-1], from, to)
			}
			assertRouteHasClearance(t, w, pts, w.chairExemptMask(from, to), a+"->"+b)
			checked++
		}
	}
	if checked < 650 {
		t.Errorf("only checked %d node pairs, expected the full network", checked)
	}
}

// TestStationPathsAvoidDesksAndProps: every door->seat route (used for both
// entering and leaving) must stay out of all desk footprints and keep whale
// clearance from every non-own obstacle.
func TestStationPathsAvoidDesksAndProps(t *testing.T) {
	for _, theme := range []string{"default", "mid_autumn", "christmas"} {
		w := navTestWorld(t, theme)
		for i := 0; i < 6; i++ {
			st := &w.Stations[i]
			seat := Point{X: st.SeatX(), Y: st.SeatY()}
			door := Point{X: 455, Y: 360}
			if dist2d(st.Path[0], door) > 0.05 || dist2d(st.Path[len(st.Path)-1], seat) > 0.05 {
				t.Errorf("theme=%s station %d path endpoints %v..%v, want door..seat", theme, i, st.Path[0], st.Path[len(st.Path)-1])
			}
			assertRouteHasClearance(t, w, st.Path, 1<<uint(i), "theme="+theme+" station="+itoa(i))
			// The old baked door->seat polylines are gone: no segment may cut
			// through the desk's footprint interior.
			obs := w.navObstacles()
			for k := 0; k+1 < len(st.Path); k++ {
				a, b := st.Path[k], st.Path[k+1]
				for s := 0; s <= int(dist2d(a, b)); s++ {
					tt := float64(s) / float64(int(dist2d(a, b))+1)
					p := Point{X: a.X + (b.X-a.X)*tt, Y: a.Y + (b.Y-a.Y)*tt}
					for _, o := range obs {
						if o.kind == navObsDesk && polyContains(o.poly, p) {
							t.Errorf("theme=%s station %d path touches desk %s at %v", theme, i, o.name, p)
							return
						}
					}
				}
			}
		}
	}
}

// TestMovedPropOnCorridorForcesDetour: a visible prop parked on a corridor hub
// must be routed around with whale clearance instead of through its base.
func TestMovedPropOnCorridorForcesDetour(t *testing.T) {
	w := navTestWorld(t, "default")
	cm := w.PropState["coffee_machine"]
	cm.Slot = 9
	cm.X, cm.Y = 930.0, 550.0
	cm.Flip = false
	w.PropState["coffee_machine"] = cm
	for _, pair := range [][2]string{{"loop5", "water"}, {"loop6", "water"}, {"door", "water"}, {"water", "loop5"}} {
		pts := w.IdleRoutePoints(pair[0], pair[1])
		if len(pts) < 2 {
			t.Errorf("%s->%s returned too few points", pair[0], pair[1])
			continue
		}
		from, _ := w.IdleNodePoint(pair[0])
		to, _ := w.IdleNodePoint(pair[1])
		assertRouteHasClearance(t, w, pts, w.chairExemptMask(from, to), pair[0]+"->"+pair[1])
	}
}

// TestMovedCoffeeMachineStandAndDrinkRoute: after dragging the coffee machine
// to the far-left slot its stand point must remain a valid standing spot with
// whale clearance, and the drink route must end there.
func TestMovedCoffeeMachineStandAndDrinkRoute(t *testing.T) {
	w := navTestWorld(t, "default")
	sp, ok := w.standPoint("coffee_machine")
	if !ok {
		t.Fatalf("coffee_machine has no stand point")
	}
	if !w.pointClear(sp, 0) {
		t.Errorf("coffee stand %v has no whale clearance", sp)
	}
	if sp.X < 300 || sp.X > 360 || sp.Y < 460 || sp.Y > 500 {
		t.Errorf("moved coffee stand = (%v,%v), want a spot right beside the machine at (278.5,460.8)", sp.X, sp.Y)
	}
	ws, ok := w.standPoint("water_cooler")
	if !ok || !w.pointClear(ws, 0) {
		t.Errorf("water cooler stand = (%v,%v) invalid", ws, ok)
	}
	if math.Abs(ws.X-1063.5) > 0.01 || math.Abs(ws.Y-508.2) > 0.01 {
		t.Errorf("water cooler stand = (%v,%v), default left-side stand should be unchanged", ws, ok)
	}
	// Coffee at its original default slot 27 keeps a valid stand too.
	w2 := stationTestWorld(t, "default", navTestStations, `{"coffee_machine":{"slot":27,"flip":false,"x":554.5,"y":378.8}}`)
	if sp2, ok := w2.standPoint("coffee_machine"); !ok || !w2.pointClear(sp2, 0) {
		t.Errorf("default-position coffee stand = (%v,%v) invalid", sp2, ok)
	}
	w.IdleNetwork, _ = loadIdleNetwork(filepath.Join("..", "pet"))
	plan, ok := w.GetIdleDrinkRoute("nap1", "coffee_machine")
	if !ok || plan == nil {
		t.Fatalf("GetIdleDrinkRoute(nap1, coffee_machine) failed")
	}
	if d := dist2d(plan.Points[len(plan.Points)-1], sp); d > 0.01 {
		t.Errorf("drink route ends at %v, want stand %v", plan.Points[len(plan.Points)-1], sp)
	}
	from, _ := w.IdleNodePoint("nap1")
	// The nap1 node is not a seat, so no chair exemption applies to the final
	// stand; store/snap leaves a tiny slack at the destination cell.
	for k := 0; k+1 < len(plan.Points); k++ {
		a, b := plan.Points[k], plan.Points[k+1]
		n := int(dist2d(a, b)) + 1
		for s := 0; s <= n; s++ {
			tt := float64(s) / float64(n)
			p := Point{X: a.X + (b.X-a.X)*tt, Y: a.Y + (b.Y-a.Y)*tt}
			for _, o := range w.navObstacles() {
				if o.kind == navObsDesk && polyContains(o.poly, p) {
					t.Errorf("drink route point %v inside %s", p, o.name)
					return
				}
				if o.kind == navObsProp && polyDistScaled(o.poly, p) < navClearance-4.5 {
					t.Errorf("drink route point %v too close to %s (%.1f)", p, o.name, polyDistScaled(o.poly, p))
					return
				}
			}
		}
	}
	_ = from
}

// TestIdleNodesSnapOutOfFootprints verifies that authored nodes covered by a
// desk/chair/prop footprint are moved to the nearest walkable cell instead of
// letting whales walk into furniture.
func TestIdleNodesSnapOutOfFootprints(t *testing.T) {
	w := navTestWorld(t, "default")
	for _, k := range []string{"loop6", "nap0", "nap1", "loop0", "loop7"} {
		raw := w.IdleNetwork.Nodes[k]
		p, ok := w.IdleNodePoint(k)
		if !ok {
			t.Fatalf("IdleNodePoint(%s) failed", k)
		}
		if dist2d(p, raw) > 70 {
			t.Errorf("%s snapped too far: %v -> %v", k, raw, p)
		}
		if !w.pointClear(p, 0) {
			t.Errorf("%s snapped to %v without whale clearance", k, p)
		}
	}
	for i := 0; i < 6; i++ {
		v := w.visitPoint(i)
		if !w.pointClear(v, 0) {
			t.Errorf("visitPoint(%d)=%v has no whale clearance", i, v)
		}
		seat := Point{X: w.Stations[i].SeatX(), Y: w.Stations[i].SeatY()}
		if dist2d(v, seat) > 80 {
			t.Errorf("visitPoint(%d)=%v too far from seat %v", i, v, seat)
		}
	}
}

// TestWhaleApproachZKeepsWhaleInFrontOfOwnDesk guards the render-depth fix:
// a walking whale at its own seat approach zone must not be drawn behind its
// own desk/chair (the "whale dives under the desk" look), while a whale far
// from its seat keeps the normal ground-depth ordering.
func TestWhaleApproachZKeepsWhaleInFrontOfOwnDesk(t *testing.T) {
	w := &World{}
	w.Stations[0].DeskX, w.Stations[0].DeskY = 700, 372
	cp := &renderComposer{w: w}
	st := &w.Stations[0]
	seat := Point{X: st.SeatX(), Y: st.SeatY()}
	if z := cp.whaleApproachZ(0, seat); z != st.SeatZ() || z <= st.DeskY {
		t.Errorf("z at own seat = %.1f, want seated depth %.1f (> DeskY %.1f)", z, st.SeatZ(), st.DeskY)
	}
	near := Point{X: seat.X + 20, Y: seat.Y + 10}
	if z := cp.whaleApproachZ(0, near); z != st.SeatZ() {
		t.Errorf("z in own approach zone = %.1f, want %.1f", z, st.SeatZ())
	}
	far := Point{X: 500, Y: 500}
	if z := cp.whaleApproachZ(0, far); z != far.Y {
		t.Errorf("z far from seat = %.1f, want %.1f", z, far.Y)
	}
}
