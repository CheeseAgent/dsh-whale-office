package main

// Vector shape helpers for the compositor: bordered rounded rectangles (chat
// bubbles, queue badge, decor hint, hover tip) and antialiased polygons
// (decor floor tiles / bubble tails). Everything composites straight into the
// premultiplied Canvas using coverage values, matching WPF Border/Polygon
// semantics (background fills the whole rounded rect; border is drawn inside
// the outer edge).

import (
	"math"
)

// argbParts splits 0xAARRGGBB into straight (a, r, g, b) floats.
func argbParts(c uint32) (a, r, g, b float64) {
	a = float64((c >> 24) & 0xff)
	r = float64((c >> 16) & 0xff)
	g = float64((c >> 8) & 0xff)
	b = float64(c & 0xff)
	return
}

// blendCoverage composites a straight colour with an extra coverage value.
func (c *Canvas) blendCoverage(px, py int, cr, cg, cb, ca, cov float64) {
	if cov <= 0 || ca <= 0 {
		return
	}
	if cov > 1 {
		cov = 1
	}
	di := (py*c.W + px) * 4
	a := (ca / 255.0) * cov
	blendSrcOver(c.Pix, di, cr*a, cg*a, cb*a, a)
}

// sdRoundBox returns the signed distance to a rounded rectangle centred at
// (cx, cy) with half extents (hx, hy) and corner radius r. Negative = inside.
func sdRoundBox(px, py, cx, cy, hx, hy, r float64) float64 {
	if r < 0 {
		r = 0
	}
	if r > hx {
		r = hx
	}
	if r > hy {
		r = hy
	}
	qx := math.Abs(px-cx) - (hx - r)
	qy := math.Abs(py-cy) - (hy - r)
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Sqrt(ox*ox+oy*oy) + math.Min(math.Max(qx, qy), 0) - r
}

// FillStrokeRoundRect draws a rounded rectangle with optional interior border.
// All coordinates and the radius/stroke width are in device pixels.
// fillARGB/strokeARGB use straight 0xAARRGGBB (alpha 0 = skip).
func (c *Canvas) FillStrokeRoundRect(x, y, w, h, radius, strokeW float64, fillARGB, strokeARGB uint32) {
	if w <= 0 || h <= 0 {
		return
	}
	x0 := int(math.Floor(x - 1))
	y0 := int(math.Floor(y - 1))
	x1 := int(math.Ceil(x + w + 1))
	y1 := int(math.Ceil(y + h + 1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.W {
		x1 = c.W
	}
	if y1 > c.H {
		y1 = c.H
	}
	fa, fr, fg, fb := argbParts(fillARGB)
	sa, sr, sg, sb := argbParts(strokeARGB)
	cx := x + w/2
	cy := y + h/2
	hx := w / 2
	hy := h / 2
	if strokeW < 0 {
		strokeW = 0
	}
	for py := y0; py < y1; py++ {
		fy := float64(py) + 0.5
		for px := x0; px < x1; px++ {
			fx := float64(px) + 0.5
			d := sdRoundBox(fx, fy, cx, cy, hx, hy, radius)
			covOuter := 0.5 - d
			if covOuter <= 0 {
				continue
			}
			if covOuter > 1 {
				covOuter = 1
			}
			if fillARGB>>24 != 0 {
				c.blendCoverage(px, py, fr, fg, fb, fa, covOuter)
			}
			if strokeW > 0 && strokeARGB>>24 != 0 {
				covInner := 0.5 - (d + strokeW)
				if covInner < 0 {
					covInner = 0
				}
				if covInner > 1 {
					covInner = 1
				}
				cov := covOuter - covInner
				if cov > 0 {
					c.blendCoverage(px, py, sr, sg, sb, sa, cov)
				}
			}
		}
	}
}

// FillStrokePolygon draws a filled polygon with an optional stroked outline.
// pts are device-pixel vertices. Coverage is estimated with 3x3 supersampling
// for fill and analytic distance-to-segment for the stroke.
func (c *Canvas) FillStrokePolygon(pts [][2]float64, fillARGB, strokeARGB uint32, strokeW float64) {
	n := len(pts)
	if n < 3 {
		return
	}
	minX, maxX := pts[0][0], pts[0][0]
	minY, maxY := pts[0][1], pts[0][1]
	for _, p := range pts {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	pad := strokeW/2 + 1.5
	x0 := int(math.Floor(minX - pad))
	y0 := int(math.Floor(minY - pad))
	x1 := int(math.Ceil(maxX + pad))
	y1 := int(math.Ceil(maxY + pad))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.W {
		x1 = c.W
	}
	if y1 > c.H {
		y1 = c.H
	}
	fa, fr, fg, fb := argbParts(fillARGB)
	sa, sr, sg, sb := argbParts(strokeARGB)
	const sub = 3
	const inv = 1.0 / (sub * sub)
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			// fill coverage
			if fillARGB>>24 != 0 {
				inside := 0
				for sy := 0; sy < sub; sy++ {
					fy := float64(py) + (float64(sy)+0.5)/sub
					for sx := 0; sx < sub; sx++ {
						fx := float64(px) + (float64(sx)+0.5)/sub
						if pointInPoly(fx, fy, pts) {
							inside++
						}
					}
				}
				if inside > 0 {
					c.blendCoverage(px, py, fr, fg, fb, fa, float64(inside)*inv)
				}
			}
			// stroke coverage: distance from pixel centre to nearest edge
			if strokeW > 0 && strokeARGB>>24 != 0 {
				fx := float64(px) + 0.5
				fy := float64(py) + 0.5
				minD := math.MaxFloat64
				for i := 0; i < n; i++ {
					a := pts[i]
					b := pts[(i+1)%n]
					d := distPointSegment(fx, fy, a[0], a[1], b[0], b[1])
					if d < minD {
						minD = d
					}
				}
				// WPF strokes are centred on the geometry edge.
				cov := strokeW/2 + 0.5 - minD
				if cov > 0 {
					c.blendCoverage(px, py, sr, sg, sb, sa, cov)
				}
			}
		}
	}
}

func pointInPoly(x, y float64, pts [][2]float64) bool {
	inside := false
	n := len(pts)
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := pts[i][0], pts[i][1]
		xj, yj := pts[j][0], pts[j][1]
		if (yi > y) != (yj > y) {
			xint := (xj-xi)*(y-yi)/(yj-yi) + xi
			if x < xint {
				inside = !inside
			}
		}
		j = i
	}
	return inside
}

func distPointSegment(px, py, ax, ay, bx, by float64) float64 {
	dx := bx - ax
	dy := by - ay
	l2 := dx*dx + dy*dy
	if l2 <= 1e-12 {
		return math.Hypot(px-ax, py-ay)
	}
	t := ((px-ax)*dx + (py-ay)*dy) / l2
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(ax+t*dx), py-(ay+t*dy))
}

// FillPolygon fills an antialiased polygon with a straight ARGB colour.
func (c *Canvas) FillPolygon(pts [][2]float64, fillARGB uint32) {
	c.FillStrokePolygon(pts, fillARGB, 0, 0)
}
