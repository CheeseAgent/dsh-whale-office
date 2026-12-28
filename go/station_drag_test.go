package main

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

// live layout snapshot (mid_autumn, 2026-12-26) that showed the problem:
// s2 and s5 were moved, the other four remain at their designed default anchors.
const liveStationsJSON = `{"s0":{"deskX":700,"deskY":372},"s1":{"deskX":825,"deskY":434},"s2":{"deskX":890.5,"deskY":546.8},"s3":{"deskX":435,"deskY":498},"s4":{"deskX":560,"deskY":561},"s5":{"deskX":725.5,"deskY":629.2}}`

const liveFurnitureJSON = `{"water_cooler":{"slot":8,"flip":false,"x":1111.5,"y":492.2},"coffee_machine":{"slot":27,"flip":false,"x":554.5,"y":378.8},"christmas_tree":{"slot":60,"flip":false,"x":278.5,"y":460.8},"kumquat_tree":{"slot":60,"flip":false,"x":278.5,"y":460.8},"jack_o_lantern":{"slot":60,"flip":false,"x":278.5,"y":460.8},"mooncakes_table":{"slot":44,"flip":false,"x":500.5,"y":461.8},"rose_bouquet":{"slot":60,"flip":false,"x":278.5,"y":460.8},"sakura_bonsai":{"slot":60,"flip":false,"x":278.5,"y":460.8}}`

func stationTestWorld(t *testing.T, theme, stationsJSON, furnitureJSON string) *World {
	t.Helper()
	petDir := filepath.Join("..", "pet")
	assets, err := loadAssets(petDir)
	if err != nil {
		t.Fatalf("loadAssets(%s): %v", petDir, err)
	}
	te := newTextEngine(petDir)
	t.Cleanup(func() { te.close() })
	dir := t.TempDir()
	if stationsJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, "workstations_v1.json"), []byte(stationsJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if furnitureJSON != "" {
		if err := os.WriteFile(filepath.Join(dir, "furniture_v2.json"), []byte(furnitureJSON), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := &World{LaDataDir: dir, Assets: assets, Text: te, ThemeName: theme, DoorMode: "closed", SlotTarget: -1, DeskDragID: -1}
	w.WinW, w.WinH = WinW, WinH
	w.InitSimState()
	w.InitLayout()
	return w
}

// TestStationAnchorsKeepCurrentPositionsValid is the regression test for
// "装修模式拖桌子打架、拖出来就拖不回去": four of the six default anchors were
// rejected by testStationAnchor, so dragging those desks teleported them to a
// far-away "valid" slot and they could never return near their old place.
func TestStationAnchorsKeepCurrentPositionsValid(t *testing.T) {
	w := stationTestWorld(t, "mid_autumn", liveStationsJSON, liveFurnitureJSON)
	want := map[int][2]float64{
		0: {700, 372}, 1: {825, 434}, 2: {890.5, 546.8},
		3: {435, 498}, 4: {560, 561}, 5: {725.5, 629.2},
	}
	for i := 0; i < 6; i++ {
		st := &w.Stations[i]
		if math.Abs(st.DeskX-want[i][0]) > 0.01 || math.Abs(st.DeskY-want[i][1]) > 0.01 {
			t.Fatalf("station %d loaded at (%.1f,%.1f), want (%v,%v)", i, st.DeskX, st.DeskY, want[i][0], want[i][1])
		}
		if !w.testStationAnchor(i, st.DeskX, st.DeskY) {
			t.Errorf("station %d: its own current anchor (%.1f,%.1f) is rejected by testStationAnchor", i, st.DeskX, st.DeskY)
		}
		valid := w.stationValidSlotsFor(i)
		if len(valid) < 4 {
			t.Errorf("station %d: only %d legal anchors; dragging will feel janky", i, len(valid))
		}
		// The nearest legal slot to the current anchor must be nearby, so a
		// small drag does not teleport the desk across the room.
		slot := w.findNearestStationAnchor(i, st.DeskX, st.DeskY)
		if slot < 0 {
			t.Errorf("station %d: no legal anchor at all", i)
			continue
		}
		sp := PlacementSlots[slot]
		if d := math.Hypot(sp.X-st.DeskX, sp.Y-st.DeskY); d > 60 {
			t.Errorf("station %d: nearest legal anchor is %.1f px away (slot %d at %.1f,%.1f)", i, d, slot, sp.X, sp.Y)
		}
		// A tiny nudge keeps the desk at its own anchor: either an anchor
		// (home/default) wins or the chosen slot is the exact same point.
		ns, ax, ay, useAnchor := w.stationDropChoice(i, st.DeskX+5, st.DeskY+3, st.DeskX, st.DeskY)
		if useAnchor {
			if math.Abs(ax-st.DeskX) > 0.01 || math.Abs(ay-st.DeskY) > 0.01 {
				t.Errorf("station %d: a 5px nudge moved the anchor to (%.1f,%.1f)", i, ax, ay)
			}
		} else if ns < 0 || math.Abs(PlacementSlots[ns].X-st.DeskX) > 0.01 || math.Abs(PlacementSlots[ns].Y-st.DeskY) > 0.01 {
			t.Errorf("station %d: a 5px nudge should not move the desk (slot=%d anchor=%v)", i, ns, useAnchor)
		}
		// The designed default anchor is always reachable by dragging to it
		// (this is what "拖回原位" means for stations that were moved).
		def := stationDefaults[i]
		if _, dx, dy, use := w.stationDropChoice(i, def.DeskX, def.DeskY, st.DeskX, st.DeskY); !use || math.Abs(dx-def.DeskX) > 0.01 || math.Abs(dy-def.DeskY) > 0.01 {
			t.Errorf("station %d: designed default anchor (%.1f,%.1f) is not reachable", i, def.DeskX, def.DeskY)
		}
	}
}

func TestStationDragOutAndBack(t *testing.T) {
	cases := []struct {
		name, theme, stations, furniture string
	}{
		{"live_mid_autumn", "mid_autumn", liveStationsJSON, liveFurnitureJSON},
		{"default_mid_autumn", "mid_autumn", "", ""},
		{"default_theme", "default", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := stationTestWorld(t, tc.theme, tc.stations, tc.furniture)
			for i := 0; i < 6; i++ {
				st := &w.Stations[i]
				origX, origY := st.DeskX, st.DeskY
				if !w.testStationAnchor(i, origX, origY) {
					t.Errorf("station %d: original anchor (%.1f,%.1f) invalid", i, origX, origY)
				}
				// Pick a far-away legal anchor to drag the desk to.
				farSlot, farD := -1, 0.0
				for _, si := range w.stationValidSlotsFor(i) {
					sp := PlacementSlots[si]
					if d := math.Hypot(sp.X-origX, sp.Y-origY); d > farD {
						farD, farSlot = d, si
					}
				}
				if farSlot < 0 || farD < 80 {
					t.Fatalf("station %d: no far legal anchor (farD=%.1f)", i, farD)
				}
				far := PlacementSlots[farSlot]
				// 1) drag out: the desk follows to a legal anchor near the pointer.
				slot, _, _, useAnchor := w.stationDropChoice(i, far.X, far.Y, origX, origY)
				if useAnchor || slot < 0 {
					t.Fatalf("station %d: dragging out toward slot %d chose an anchor (useAnchor=%v, slot %d)", i, farSlot, useAnchor, slot)
				}
				w.CommitStationMove(i, slot, 2000)
				st = &w.Stations[i]
				sp := PlacementSlots[slot]
				if math.Abs(st.DeskX-sp.X) > 0.01 || math.Abs(st.DeskY-sp.Y) > 0.01 {
					t.Fatalf("station %d: not at slot %d after commit: (%.1f,%.1f)", i, slot, st.DeskX, st.DeskY)
				}
				if math.Hypot(st.DeskX-origX, st.DeskY-origY) < 60 {
					t.Fatalf("station %d: test setup — far slot only moved %.1f px", i, math.Hypot(st.DeskX-origX, st.DeskY-origY))
				}
				// 2) within the same drag, moving back over the start point
				// restores the exact original anchor.
				s3, ax3, ay3, useAnchor := w.stationDropChoice(i, origX, origY, origX, origY)
				if !useAnchor {
					if s3 < 0 {
						t.Errorf("station %d: dragging back over its origin found neither anchor nor slot", i)
					} else if math.Abs(PlacementSlots[s3].X-origX) > 0.01 || math.Abs(PlacementSlots[s3].Y-origY) > 0.01 {
						t.Errorf("station %d: dragging back over its origin chose slot %d (%.1f,%.1f)", i, s3, PlacementSlots[s3].X, PlacementSlots[s3].Y)
					}
				} else if math.Abs(ax3-origX) > 0.01 || math.Abs(ay3-origY) > 0.01 {
					t.Errorf("station %d: dragging back over its origin chose anchor (%.1f,%.1f), want (%.1f,%.1f)", i, ax3, ay3, origX, origY)
				}
				w.CommitStationMoveTo(i, origX, origY, 2001)
				if math.Abs(st.DeskX-origX) > 0.01 || math.Abs(st.DeskY-origY) > 0.01 {
					t.Errorf("station %d: CommitStationMoveTo did not restore (%.1f,%.1f), got (%.1f,%.1f)", i, origX, origY, st.DeskX, st.DeskY)
				}
				// 3) release at the far slot, grab again and drag back near the
				// original spot: it must land within one tile-ish of the origin.
				w.CommitStationMove(i, slot, 2002)
				newX, newY := w.Stations[i].DeskX, w.Stations[i].DeskY
				nearSlot, ax4, ay4, useAnchor := w.stationDropChoice(i, origX, origY, newX, newY)
				if useAnchor {
					if d := math.Hypot(ax4-origX, ay4-origY); d > 70 {
						t.Errorf("station %d: second drag back chose anchor (%.1f,%.1f), %.1f px from origin", i, ax4, ay4, d)
					}
				} else if nearSlot < 0 {
					t.Errorf("station %d: second drag back found neither slot nor anchor", i)
				} else {
					ns := PlacementSlots[nearSlot]
					if d := math.Hypot(ns.X-origX, ns.Y-origY); d > 70 {
						t.Errorf("station %d: dragging back near (%.1f,%.1f) snaps %.1f px away (slot %d at %.1f,%.1f)", i, origX, origY, d, nearSlot, ns.X, ns.Y)
					}
				}
				// restore for the next station's turn
				w.CommitStationMoveTo(i, origX, origY, 2003)
			}
		})
	}
}
