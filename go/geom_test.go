package main

import (
	"math"
	"testing"
)

func TestHashGoldenVectors(t *testing.T) {
	// Golden vectors measured from the PowerShell original (sim-spec §8.2).
	seatCases := map[string]int{
		"session-demo-0": 0, "idle-demo-0": 3, "idle-demo-1": 3, "idle-demo-7": 4,
		"idle-demo-13": 5, "s0": 1, "s1": 2, "s2": 2, "s3": 3, "s4": 3, "s5": 5,
		"s6": 0, "work-0": 4, "work-6": 2, "new7": 5,
	}
	for id, want := range seatCases {
		if got := GetPreferredSeat(id); got != want {
			t.Errorf("seat(%s)=%d want %d", id, got, want)
		}
	}
	hatCases := map[string]int{
		"idle-demo-0": 9, "idle-demo-1": 3, "idle-demo-7": 10, "idle-demo-13": 5,
		"new7": 11, "session-demo-parent": 7,
	}
	for id, want := range hatCases {
		if got := GetHatIndex(id); got != want {
			t.Errorf("hat(%s)=%d want %d", id, got, want)
		}
	}
	persCases := map[string]string{
		"idle-demo-0": "sleeper", "idle-demo-1": "homebody", "idle-demo-7": "explorer",
		"idle-demo-13": "hydrator", "s0": "hydrator", "s1": "homebody", "s2": "sleeper",
		"s3": "homebody", "s4": "homebody", "s5": "hydrator",
	}
	for id, want := range persCases {
		if got := GetIdlePersonality(id); got != want {
			t.Errorf("personality(%s)=%s want %s", id, got, want)
		}
	}
	rolls := []struct {
		serial, step int
		salt         string
		want         float64
	}{
		{1, 0, "budget", 0.300353564},
		{1, 0, "energy", 0.378571607},
		{1, 0, "thirst", 0.386147627},
		{1, 0, "activity", 0.446545031},
		{1, 1, "activity", 0.829992768},
	}
	for _, c := range rolls {
		got := idleRoll("idle-demo-0", c.serial, c.step, c.salt)
		if math.Abs(got-c.want) > 1e-6 {
			t.Errorf("roll(%s,%d,%d)=%.9f want %.9f", c.salt, c.serial, c.step, got, c.want)
		}
	}
}

func TestPointAlongLength(t *testing.T) {
	pts := []Point{{0, 0}, {100, 0}, {100, 100}}
	total := pathTotal(pts)
	if math.Abs(total-200) > 1e-9 {
		t.Fatalf("total=%v", total)
	}
	p := pointAlong(pts, total, 0.25)
	if p.X != 50 || p.Y != 0 {
		t.Errorf("p=%+v", p)
	}
	p = pointAlong(pts, total, 0.75)
	if p.X != 100 || p.Y != 50 {
		t.Errorf("p=%+v", p)
	}
	// moving right on the first horizontal leg
	if testMovesLeft(pts, total, 0.1) {
		t.Errorf("expected rightward movement")
	}
}
