package main

// Deterministic geometry / hash helpers shared by simulation and rendering.
// All hashes are SHA1-based and little-endian, matching the PowerShell
// implementation exactly so seats, hats and idle decisions stay reproducible.

import (
	"crypto/sha1"
	"encoding/binary"
	"math"
)

// pathTotal returns the polyline length.
func pathTotal(points []Point) float64 {
	total := 0.0
	for i := 1; i < len(points); i++ {
		dx := points[i].X - points[i-1].X
		dy := points[i].Y - points[i-1].Y
		total += math.Sqrt(dx*dx + dy*dy)
	}
	return total
}

// pointAlong walks a polyline by arc length at clamped progress.
func pointAlong(points []Point, total, progress float64) Point {
	if len(points) == 0 {
		return Point{}
	}
	if len(points) == 1 || total <= 0 {
		return points[0]
	}
	p := clampF(progress, 0, 1)
	dist := p * total
	acc := 0.0
	for i := 1; i < len(points); i++ {
		dx := points[i].X - points[i-1].X
		dy := points[i].Y - points[i-1].Y
		seg := math.Sqrt(dx*dx + dy*dy)
		if acc+seg >= dist && seg > 0 {
			t := (dist - acc) / seg
			if t < 0 {
				t = 0
			}
			if t > 1 {
				t = 1
			}
			return Point{X: points[i-1].X + dx*t, Y: points[i-1].Y + dy*t}
		}
		acc += seg
	}
	return points[len(points)-1]
}

// routeForwardSegment extracts the sub-polyline between two arc distances,
// keeping internal vertices whose cumulative distance falls strictly inside.
func routeForwardSegment(points []Point, total, fromDist, toDist float64) []Point {
	if len(points) == 0 {
		return nil
	}
	if fromDist > toDist {
		fromDist, toDist = toDist, fromDist
	}
	fromDist = clampF(fromDist, 0, total)
	toDist = clampF(toDist, 0, total)
	out := []Point{pointAlong(points, total, safeDiv(fromDist, total))}
	acc := 0.0
	for i := 1; i < len(points); i++ {
		dx := points[i].X - points[i-1].X
		dy := points[i].Y - points[i-1].Y
		acc += math.Sqrt(dx*dx + dy*dy)
		if acc > fromDist+0.5 && acc < toDist-0.5 {
			n := len(out)
			if math.Abs(points[i-1].X-out[n-1].X)+math.Abs(points[i-1].Y-out[n-1].Y) > 0.01 {
				out = append(out, points[i-1])
			}
			if math.Abs(points[i].X-out[n-1].X)+math.Abs(points[i].Y-out[n-1].Y) > 0.01 {
				out = append(out, points[i])
			}
		}
	}
	end := pointAlong(points, total, safeDiv(toDist, total))
	if len(out) == 0 || math.Abs(end.X-out[len(out)-1].X)+math.Abs(end.Y-out[len(out)-1].Y) > 0.01 {
		out = append(out, end)
	}
	return out
}

func safeDiv(a, b float64) float64 {
	if b <= 0 {
		return 0
	}
	return a / b
}

// testMovesLeft samples the path around progress and reports whether the
// whale is heading left (mirror the sprite).
func testMovesLeft(points []Point, total, progress float64) bool {
	p0 := clampF(progress-0.02, 0, 1)
	p1 := clampF(progress+0.02, 0, 1)
	a := pointAlong(points, total, p0)
	b := pointAlong(points, total, p1)
	return b.X-a.X < -0.01
}

// joinSegments concatenates the first polyline with the second, optionally
// dropping the second's first point.
func joinSegments(first, second []Point, skipFirst bool) []Point {
	out := make([]Point, 0, len(first)+len(second))
	out = append(out, first...)
	for i := range second {
		if i == 0 && skipFirst {
			continue
		}
		out = append(out, second[i])
	}
	return out
}

// hashLE32 returns the little-endian uint32 of the first 4 SHA1 bytes.
func hashLE32(s string) uint32 {
	sum := sha1.Sum([]byte(s))
	return binary.LittleEndian.Uint32(sum[:4])
}

// idleRoll is the deterministic [0,1) roll used for every idle decision.
func idleRoll(id string, serial, step int, salt string) float64 {
	u := hashLE32(id + "|idle|" + itoa(serial) + "|" + itoa(step) + "|" + salt)
	return float64(u) / 4294967296.0
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [24]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// GetHatIndex mirrors the PS helper: SHA1_LE32(id) % 12 (11 = no hat).
func GetHatIndex(id string) int { return int(hashLE32(id) % 12) }

// GetPreferredSeat mirrors the PS helper: SHA1_LE32(id) % 6.
func GetPreferredSeat(id string) int { return int(hashLE32(id) % 6) }

// GetIdlePersonality mirrors the PS helper: SHA1_LE32(id+":personality") % 4.
func GetIdlePersonality(id string) string {
	names := []string{"explorer", "hydrator", "sleeper", "homebody"}
	return names[int(hashLE32(id+":personality")%4)]
}

// TestWorkingState reports the working states counted as queue demand.
func TestWorkingState(state string) bool {
	switch state {
	case "running", "approval", "question", "waiting":
		return true
	}
	return false
}
