package main

// Measured ground footprints (native room pixels: the same coordinate frame
// as PlacementSlots and the 1344x756 room background; y grows downward).
//
// Every polygon below was measured from the real sprite pixels, not guessed:
//
//   - deskFootprintPoly: convex hull of the floor-contact pixels of the left
//     leg board and drawer pedestal from desk_plant.png (188x181, draw pivot
//     y=158) unioned with desk_clean.png (188x184, pivot y=161), converted
//     relative to the station anchor (DeskX, DeskY). The hull spans the knee
//     hole between the left leg and the drawer pedestal. Blocking the knee
//     hole is intentional: a whale whose feet enter that area is drawn
//     behind the desk and disappears under the tabletop.
//
//   - chairFootprintPoly: hull of the wheel base of empty_chair.png (40x40
//     sprite drawn at 4.4x with pivot (20,32)), relative to the seat anchor
//     (SeatX, SeatY).
//
//   - propFootprintOfs: convex hull of the opaque + contact-shadow pixels in
//     the bottom base band of each props_v32 sprite (alpha > 24), converted
//     to native offsets from the prop anchor with PropDefs pivot/scale. The
//     mooncakes table is the exception: its base is four thin legs, so the
//     polygon is the parallelogram through the four measured leg feet (long
//     axis along the two-tile footprint). Because every prop has PivotX =
//     Width/2 and no DrawOffX (and mooncakes mirrors symmetrically around
//     its anchor), a flipped prop's footprint is simply the x-negation of
//     the unflipped offsets.

var deskFootprintPoly = []Point{
	{X: -81, Y: -33}, {X: -57, Y: -41}, {X: -1, Y: -41}, {X: 80, Y: -15},
	{X: 78, Y: -13}, {X: 33, Y: 10}, {X: 29, Y: 12}, {X: 26, Y: 12},
	{X: 23, Y: 11}, {X: -78, Y: -24}, {X: -81, Y: -27},
}

var chairFootprintPoly = []Point{
	{X: -30.8, Y: 4.4}, {X: -22, Y: 0}, {X: -4.4, Y: -4.4}, {X: 4.4, Y: -4.4},
	{X: 22, Y: 0}, {X: 30.8, Y: 4.4}, {X: 30.8, Y: 13.2}, {X: 22, Y: 17.6},
	{X: -22, Y: 17.6}, {X: -30.8, Y: 13.2},
}

var propFootprintOfs = map[string][]Point{
	"water_cooler": {
		{-22, -13}, {21, -13}, {21, -11}, {20, -5}, {19, -3}, {17, -1}, {14, 1},
		{4, 6}, {-4, 6}, {-14, 1}, {-17, -1}, {-19, -3}, {-20, -5}, {-22, -11},
	},
	"coffee_machine": {
		{-34, -19}, {33, -19}, {33, -16}, {32, -11}, {31, -9}, {29, -7}, {20, -2},
		{4, 6}, {-4, 6}, {-20, -2}, {-29, -7}, {-31, -9}, {-32, -11}, {-34, -18},
	},
	"christmas_tree": {
		{-23, -4}, {-19, -8}, {-13, -13}, {12, -13}, {21, -4}, {21, 2}, {17, 6},
		{13, 8}, {10, 9}, {6, 10}, {-8, 10}, {-12, 9}, {-15, 8}, {-19, 6}, {-23, 2},
	},
	"kumquat_tree": {
		{-25, -4}, {-22, -7}, {-14, -11}, {13, -11}, {15, -10}, {20, -7}, {23, -4},
		{23, 2}, {20, 5}, {14, 8}, {6, 10}, {-8, 10}, {-16, 8}, {-22, 5}, {-25, 2},
	},
	"jack_o_lantern": {
		{-25, -2}, {-24, -4}, {22, -4}, {23, -2}, {23, 1}, {22, 3}, {19, 6},
		{11, 10}, {-13, 10}, {-21, 6}, {-24, 3}, {-25, 1},
	},
	"mooncakes_table": {
		{-77.75, -20}, {-39.75, -39}, {21.75, -8}, {-16.75, 11},
	},
	"rose_bouquet": {
		{-20, -6}, {-19, -7}, {17, -7}, {18, -6}, {18, -5}, {17, -3}, {15, -1},
		{8, 3}, {2, 6}, {-4, 6}, {-10, 3}, {-17, -1}, {-19, -3}, {-20, -5},
	},
	"sakura_bonsai": {
		{-32, -11}, {31, -11}, {32, -10}, {31, -8}, {28, -5}, {7, 4}, {2, 6},
		{-5, 6}, {-8, 5}, {-14, 2}, {-27, -5}, {-30, -7}, {-32, -9},
	},
}

// propFootprintPoly returns the native-pixel ground polygon of prop id at
// position pos (already including flip). Nil when the prop has no measured
// footprint.
func propFootprintPoly(id string, pos PropState) []Point {
	ofs, ok := propFootprintOfs[id]
	if !ok {
		return nil
	}
	sc := 1.0
	if def, ok := PropDefs[id]; ok && def.Scale > 0 {
		sc = def.Scale
	}
	poly := make([]Point, len(ofs))
	for i, o := range ofs {
		x := o.X * sc
		if pos.Flip {
			x = -x
		}
		poly[i] = Point{X: pos.X + x, Y: pos.Y + o.Y*sc}
	}
	return poly
}

// deskFootprintAt returns the desk footprint polygon for a station anchor.
func deskFootprintAt(deskX, deskY float64) []Point {
	poly := make([]Point, len(deskFootprintPoly))
	for i, o := range deskFootprintPoly {
		poly[i] = Point{X: deskX + o.X, Y: deskY + o.Y}
	}
	return poly
}

// chairFootprintAt returns the chair footprint polygon for a seat anchor.
func chairFootprintAt(seatX, seatY float64) []Point {
	poly := make([]Point, len(chairFootprintPoly))
	for i, o := range chairFootprintPoly {
		poly[i] = Point{X: seatX + o.X, Y: seatY + o.Y}
	}
	return poly
}
