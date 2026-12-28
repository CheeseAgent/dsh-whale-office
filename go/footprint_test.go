package main

import (
	"math"
	"testing"
)

// mooncakeLegSprites are the four floor-contact points of the mooncakes table
// in sprite pixels (139x102 image): left, right and nearest leg foot centres
// measured from the opaque mask; the hidden back leg completes the isometric
// base parallelogram (left + right - nearest).
var mooncakeLegSprites = [4]Point{
	{X: 19.5, Y: 59.0},
	{X: 119.0, Y: 71.0},
	{X: 81.0, Y: 90.0},
	{X: 57.5, Y: 40.0},
}

// TestMooncakesFootprintCoversAllFourLegs guards the reported bug: the two
// highlighted tiles must run along the table's long axis AND all four table
// legs must fall inside them. It exercises both flip states and several
// anchors.
func TestMooncakesFootprintCoversAllFourLegs(t *testing.T) {
	w := &World{}
	def := PropDefs["mooncakes_table"]
	for _, flip := range []bool{false, true} {
		for _, anchor := range []int{44, 61, 45, 35, 36, 43} {
			pos := PlacementSlots[anchor]
			fp := w.propFootprintSlots("mooncakes_table", pos.X, pos.Y, flip)
			if len(fp) == 0 {
				continue // anchor near an edge: the second tile is off the floor
			}
			if len(fp) != 2 {
				t.Fatalf("flip=%v anchor=%d footprint=%v, want 2 tiles", flip, anchor, fp)
			}
			// Long-axis orientation: unflipped runs "\" (down-right), flipped "/".
			d := PlacementSlots[fp[1]]
			dx, dy := d.X-pos.X, d.Y-pos.Y
			if flip && dx*dy >= 0 {
				t.Errorf("flipped footprint %v is not along \"/\" from anchor %d", fp, anchor)
			}
			if !flip && dx*dy <= 0 {
				t.Errorf("unflipped footprint %v is not along \"\\\" from anchor %d", fp, anchor)
			}
			ox, oy := propDrawOffset(def, flip)
			for li, sp := range mooncakeLegSprites {
				sx := sp.X
				if flip {
					sx = def.Width - sx
				}
				fx := sx - def.PivotX + ox
				fy := sp.Y - def.PivotY + oy
				inside := false
				for _, s := range fp {
					tile := PlacementSlots[s]
					if math.Abs(fx-(tile.X-pos.X))/55.5+math.Abs(fy-(tile.Y-pos.Y))/27.75 <= 1.0 {
						inside = true
						break
					}
				}
				if !inside {
					t.Errorf("flip=%v anchor=%d leg %d (%.1f,%.1f) outside footprint tiles %v",
						flip, anchor, li, fx, fy, fp)
				}
			}
		}
	}
}
