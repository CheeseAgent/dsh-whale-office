package main

import (
	"math"
	"path/filepath"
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

// assertPointsInFootprint checks that every pixel coordinate (native offsets
// relative to the anchor) lies inside the convex footprint polygon with a
// small tolerance.
func assertPointsInFootprint(t *testing.T, label string, poly, pts []Point) {
	t.Helper()
	for _, p := range pts {
		if !polyContains(poly, p) && polyDistScaled(poly, p) > 1.6 {
			t.Errorf("%s: sprite base pixel (%.1f,%.1f) is outside its footprint polygon", label, p.X, p.Y)
			return
		}
	}
}

// TestFootprintsCoverSpriteBase guards the measured ground polygons against
// drifting away from the actual art: every opaque pixel of the selected base
// band of each sprite must fall inside its footprint polygon.
func TestFootprintsCoverSpriteBase(t *testing.T) {
	pet := filepath.Join("..", "pet")
	// prop base bands (sprite rows y >= ymin) and their draw pivots.
	propSpecs := map[string]struct {
		file string
		ymin int
		pivX float64
		pivY float64
	}{
		"water_cooler":   {"props_v32/prop_water_cooler.png", 100, 34, 113},
		"coffee_machine": {"props_v32/prop_coffee_machine.png", 94, 47, 113},
		"christmas_tree": {"props_v32/prop_christmas_tree.png", 110, 46, 123},
		"kumquat_tree":   {"props_v32/prop_kumquat_tree.png", 98, 47, 109},
		"jack_o_lantern": {"props_v32/prop_jack_o_lantern.png", 55, 39, 59},
		"rose_bouquet":   {"props_v32/prop_rose_bouquet.png", 86, 46, 93},
		"sakura_bonsai":  {"props_v32/prop_sakura_bonsai.png", 92, 54, 103},
	}
	for id, sp := range propSpecs {
		spr, err := loadPNG(filepath.Join(pet, sp.file))
		if err != nil {
			t.Fatalf("load %s: %v", id, err)
		}
		poly := propFootprintOfs[id]
		if len(poly) < 3 {
			t.Fatalf("%s has no measured footprint", id)
		}
		pts := make([]Point, 0, 256)
		for y := sp.ymin; y < spr.H; y++ {
			for x := 0; x < spr.W; x++ {
				if spr.Pix[(y*spr.W+x)*4+3] > 24 {
					pts = append(pts, Point{X: float64(x) - sp.pivX, Y: float64(y) - sp.pivY})
				}
			}
		}
		if len(pts) == 0 {
			t.Fatalf("%s base band produced no pixels", id)
		}
		assertPointsInFootprint(t, id, poly, pts)
	}

	// Mooncakes table: the four leg foot centres must be inside the quad.
	def := PropDefs["mooncakes_table"]
	ox, oy := propDrawOffset(def, false)
	moon := make([]Point, 0, 4)
	for _, sp := range mooncakeLegSprites {
		moon = append(moon, Point{X: ox + sp.X - def.PivotX, Y: oy + sp.Y - def.PivotY})
	}
	assertPointsInFootprint(t, "mooncakes_table", propFootprintOfs["mooncakes_table"], moon)

	// Desk: bottom-most opaque pixel of every leg / pedestal column of both
	// desk sprites must be covered by deskFootprintPoly.
	for _, sp := range []struct {
		file   string
		pivX   float64
		pivY   float64
		minCol int
		maxCol int
	}{
		{"desk_plant.png", 94, 158, 12, 176},
		{"desk_clean.png", 94, 161, 12, 176},
	} {
		spr, err := loadPNG(filepath.Join(pet, sp.file))
		if err != nil {
			t.Fatalf("load %s: %v", sp.file, err)
		}
		pts := make([]Point, 0, 128)
		for x := sp.minCol; x <= sp.maxCol; x++ {
			bottom := -1
			for y := 0; y < spr.H; y++ {
				if spr.Pix[(y*spr.W+x)*4+3] > 128 {
					bottom = y
				}
			}
			// Only the left leg board (x<=40) and right pedestal (x>=92) reach
			// the floor; between them is the open knee hole.
			if bottom >= 120 && (x <= 40 || x >= 92) {
				pts = append(pts, Point{X: float64(x) - sp.pivX, Y: float64(bottom) - sp.pivY})
			}
		}
		if len(pts) < 20 {
			t.Fatalf("%s: only %d base pixels found", sp.file, len(pts))
		}
		assertPointsInFootprint(t, sp.file, deskFootprintPoly, pts)
	}

	// Chair wheel base.
	chairSpr, err := loadPNG(filepath.Join(pet, "empty_chair.png"))
	if err != nil {
		t.Fatalf("load chair: %v", err)
	}
	cpts := make([]Point, 0, 128)
	for y := 31; y < chairSpr.H; y++ {
		for x := 0; x < chairSpr.W; x++ {
			if chairSpr.Pix[(y*chairSpr.W+x)*4+3] > 24 {
				cpts = append(cpts, Point{X: (float64(x) - 20) * WhaleScale, Y: (float64(y) - 32) * WhaleScale})
			}
		}
	}
	assertPointsInFootprint(t, "empty_chair", chairFootprintPoly, cpts)
}

// TestDeskFootprintBlocksKneeHole guards the fix for whales disappearing
// under the desk: the space between the left leg and the pedestal is part
// of the desk footprint, while the chair seat stays outside it.
func TestDeskFootprintBlocksKneeHole(t *testing.T) {
	// Knee hole / under the tabletop (desk-anchor relative offsets).
	for _, p := range []Point{{-40, -20}, {0, -15}, {30, -20}, {-60, -20}} {
		if !polyContains(deskFootprintPoly, p) {
			t.Errorf("desk footprint should cover under-desk point %v", p)
		}
	}
	// Seat anchor sits just outside the front-left edge of the desk.
	seat := Point{X: -62, Y: -4}
	if polyContains(deskFootprintPoly, seat) {
		t.Errorf("desk footprint must not contain the seat anchor %v", seat)
	}
}

// TestPropFlipMirrorsFootprint checks that flipping a prop mirrors its
// measured footprint around the anchor x axis (used by mooncakes/others).
func TestPropFlipMirrorsFootprint(t *testing.T) {
	for id := range propFootprintOfs {
		if id == "mooncakes_table" {
			continue
		}
		pos := PropState{X: 500, Y: 400, Flip: false}
		flipped := PropState{X: 500, Y: 400, Flip: true}
		a := propFootprintPoly(id, pos)
		b := propFootprintPoly(id, flipped)
		if len(a) != len(b) {
			t.Fatalf("%s: flip changed polygon vertex count %d -> %d", id, len(a), len(b))
		}
		for i := range a {
			if math.Abs((a[i].X-500)+(b[i].X-500)) > 0.01 || math.Abs(a[i].Y-b[i].Y) > 0.01 {
				t.Errorf("%s: vertex %d not mirrored: %v vs %v", id, i, a[i], b[i])
				break
			}
		}
	}
}
