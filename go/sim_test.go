package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newSimTestWorld() *World {
	w := &World{}
	w.InitSimState()
	for i := 0; i < 6; i++ {
		st := &w.Stations[i]
		st.DeskX, st.DeskY = 700+float64(i)*40, 372+float64(i)*30
		seat := Point{X: st.SeatX(), Y: st.SeatY()}
		door := Point{X: 455, Y: 360}
		st.Path = []Point{door, seat}
		st.RevPath = []Point{seat, door}
		st.Total = pathTotal(st.Path)
		st.EnterMs = st.Total / 240.0 * 1000.0
		st.ExitMs = st.Total / 100.0 * 1000.0
	}
	return w
}

func seatIDs(w *World) []string {
	out := make([]string, 0, 6)
	for _, s := range w.Seats {
		if s == nil {
			out = append(out, "-")
		} else {
			out = append(out, s.ID+":"+s.Phase)
		}
	}
	return out
}

func setSeats(w *World, ids, phases []string, since []float64) {
	for i := 0; i < 6; i++ {
		if ids[i] == "" {
			w.Seats[i] = nil
			continue
		}
		var sn float64
		if since != nil {
			sn = since[i]
		}
		w.Seats[i] = &Seat{ID: ids[i], Phase: phases[i], Since: sn}
	}
}

func TestReconcileUnhydratedAndWaiting(t *testing.T) {
	w := newSimTestWorld()
	active := []string{"a", "b", "c", "d", "e", "f", "g"}
	w.reconcileSeats(active, false, 1000, map[string]string{})
	atCount := 0
	seated := map[string]bool{}
	for _, s := range w.Seats {
		if s == nil {
			continue
		}
		if s.Phase != "at" {
			t.Fatalf("unhydrated seat %s phase=%s want at", s.ID, s.Phase)
		}
		atCount++
		seated[s.ID] = true
	}
	if atCount != 6 {
		t.Fatalf("atCount=%d want 6 (%v)", atCount, seatIDs(w))
	}
	if seated["g"] {
		t.Fatalf("7th session g should be waiting, seats=%v", seatIDs(w))
	}
	// preferred seat hash for g decides if g should have been placed somewhere;
	// it is enough that exactly 6 of 7 are seated.
	// A 7th active session with a full house and hydrated walk-in must not
	// disturb existing seats.
	before := seatIDs(w)
	w.reconcileSeats(active, true, 1040, map[string]string{})
	after := seatIDs(w)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("seated seats disturbed: %v -> %v", before, after)
		}
	}
}

func TestReconcileLingerToAtAndEviction(t *testing.T) {
	w := newSimTestWorld()
	// six at seats; s3 goes idle while new7 waits -> linger then evicted to out.
	ids := []string{"s0", "s1", "s2", "s3", "s4", "s5"}
	ph := []string{"at", "at", "at", "at", "at", "at"}
	setSeats(w, ids, ph, nil)
	states := map[string]string{"s0": "running", "s1": "running", "s2": "running", "s3": "running", "s4": "running", "s5": "running"}
	active := []string{"s0", "s1", "s2", "s4", "s5", "new7"}
	states["new7"] = "running"
	w.reconcileSeats(active, true, 5000, states)
	if w.Seats[3] == nil || w.Seats[3].ID != "s3" || w.Seats[3].Phase != "out" {
		t.Fatalf("expected s3 evicted to out, got %v", seatIDs(w))
	}
	if w.Seats[3].Since != 0 {
		t.Fatalf("evicted seat should not carry since, got %v", w.Seats[3].Since)
	}
	// new7 must not be seated while the evicted seat is still occupied.
	for _, s := range w.Seats {
		if s != nil && s.ID == "new7" {
			t.Fatalf("new7 assigned too early: %v", seatIDs(w))
		}
	}
	// after the out animation releases slot 3, new7 joins with phase in at s3's preferred probe.
	w.Seats[3] = nil
	w.reconcileSeats(active, true, 5040, states)
	var got *Seat
	for _, s := range w.Seats {
		if s != nil && s.ID == "new7" {
			got = s
		}
	}
	if got == nil || got.Phase != "in" {
		t.Fatalf("new7 should enter with phase in, seats=%v", seatIDs(w))
	}
	// idle seat with no waiter: at -> linger, and linger -> at when active returns.
	w2 := newSimTestWorld()
	setSeats(w2, []string{"x", "", "", "", "", ""}, []string{"at", "", "", "", "", ""}, nil)
	w2.reconcileSeats(nil, true, 6000, map[string]string{"x": "idle"})
	if w2.Seats[0] == nil || w2.Seats[0].Phase != "linger" || w2.Seats[0].Since != 6000 {
		t.Fatalf("expected linger since 6000, got %v", seatIDs(w2))
	}
	w2.reconcileSeats([]string{"x"}, true, 6040, map[string]string{"x": "running"})
	if w2.Seats[0] == nil || w2.Seats[0].Phase != "at" {
		t.Fatalf("expected linger->at, got %v", seatIDs(w2))
	}
}

func TestReconcileEvictionPriorityOrder(t *testing.T) {
	states := map[string]string{"run0": "running", "run1": "running", "run2": "running", "run3": "running", "run4": "running", "run5": "running", "done1": "done", "new7": "running"}
	active := []string{"run0", "run1", "run2", "run3", "run4", "done1", "new7"}

	checkEvict := func(name string, ids, phases []string, since []float64, wantIdx int, wantID string) {
		t.Helper()
		w := newSimTestWorld()
		setSeats(w, ids, phases, since)
		w.reconcileSeats(active, true, 1000, states)
		if wantIdx < 0 {
			for _, s := range w.Seats {
				if s != nil && s.ID == "new7" {
					t.Fatalf("%s: new7 should not be seated: %v", name, seatIDs(w))
				}
			}
			return
		}
		s := w.Seats[wantIdx]
		if s == nil || s.ID != wantID || s.Phase != "out" {
			t.Fatalf("%s: want seat %d (%s) evicted to out, got %v", name, wantIdx, wantID, seatIDs(w))
		}
	}

	// priority 1: away whale that is no longer active
	checkEvict("away first",
		[]string{"away1", "linger1", "done1", "run0", "run1", "run2"},
		[]string{"away", "linger", "at", "at", "at", "at"},
		[]float64{0, 500, 0, 0, 0, 0}, 0, "away1")
	// priority 2: oldest linger among possibly several
	checkEvict("linger second",
		[]string{"lingerA", "lingerB", "done1", "run0", "run1", "run2"},
		[]string{"linger", "linger", "at", "at", "at", "at"},
		[]float64{700, 500, 0, 0, 0, 0}, 1, "lingerB")
	// priority 3: done/failed slacker at desk
	checkEvict("done third",
		[]string{"done1", "run0", "run1", "run2", "run3", "run4"},
		[]string{"at", "at", "at", "at", "at", "at"},
		nil, 0, "done1")
	// nobody evictable: all six running
	statesNoDone := map[string]string{"run0": "running", "run1": "running", "run2": "running", "run3": "running", "run4": "running", "run5": "running", "new7": "running"}
	activeNoDone := []string{"run0", "run1", "run2", "run3", "run4", "run5", "new7"}
	{
		w := newSimTestWorld()
		setSeats(w, []string{"run0", "run1", "run2", "run3", "run4", "run5"}, []string{"at", "at", "at", "at", "at", "at"}, nil)
		w.reconcileSeats(activeNoDone, true, 1000, statesNoDone)
		for _, s := range w.Seats {
			if s != nil && s.ID == "new7" {
				t.Fatalf("no evict: new7 should wait, got %v", seatIDs(w))
			}
		}
	}
}

func TestIdleGoldenRolls(t *testing.T) {
	cases := []struct {
		salt string
		step int
		want float64
	}{
		{"budget", 0, 0.300353564},
		{"energy", 0, 0.378571607},
		{"thirst", 0, 0.386147627},
		{"activity", 0, 0.446545031},
		{"activity", 1, 0.829992768},
		{"activity", 2, 0.946102127},
		{"activity", 3, 0.625882609},
	}
	for _, c := range cases {
		got := idleRoll("idle-demo-0", 1, c.step, c.salt)
		if math.Abs(got-c.want) > 1e-9 {
			t.Errorf("roll(%s step %d)=%.9f want %.9f", c.salt, c.step, got, c.want)
		}
	}
	// needs drift: energy .70, thirst .40, needsAt 1000, now 11000
	tr := &IdleTrip{Energy: 0.70, Thirst: 0.40, NeedsAt: 1000}
	UpdateIdleNeeds(tr, 11000)
	if math.Abs(tr.Energy-0.635) > 1e-6 || math.Abs(tr.Thirst-0.475) > 1e-6 {
		t.Errorf("needs drift energy=%.6f thirst=%.6f", tr.Energy, tr.Thirst)
	}
}

func TestReadStateFileTolerant(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "state.json")
	w := &World{Cfg: Config{StateFile: file, InstanceID: "inst-1"}}
	w.InitSimState()

	// half-written JSON: no state commit, signature unchanged
	if err := os.WriteFile(file, []byte(`{"instanceId":"inst-1","sessions":[`), 0o644); err != nil {
		t.Fatal(err)
	}
	w.ReadStateFile()
	if w.StateLoaded || w.LastStateSig != "" {
		t.Fatalf("half JSON must not commit state (loaded=%v sig=%q)", w.StateLoaded, w.LastStateSig)
	}

	payload := `{
	  "instanceId":"inst-1","hostPid":1,"updatedAt":1730000000000,
	  "sessions":[
	    {"id":"a","title":"Alpha","state":"running","updatedAt":1730000000000,
	     "subagents":[{"id":"c1","state":"typing"},{"id":"","state":"typing"},{"id":"c2","state":"weird"}]},
	    {"id":"b","state":"idle","updatedAt":1730000000001},
	    {"id":"c","title":"Gamma","state":"done","updatedAt":1730000000002}
	  ],
	  "inputFocused": true
	}`
	if err := os.WriteFile(file, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	w.ReadStateFile()
	if !w.StateLoaded || w.LastStateSig == "" {
		t.Fatalf("valid state should load (loaded=%v sig=%q)", w.StateLoaded, w.LastStateSig)
	}
	if len(w.Sessions) != 3 {
		t.Fatalf("sessions=%d want 3", len(w.Sessions))
	}
	if w.Sessions[1].Title != "" || w.Sessions[1].State != "idle" || w.Sessions[1].UpdatedAt != 1730000000001 {
		t.Fatalf("session b parsed wrong: %+v", *w.Sessions[1])
	}
	if len(w.Sessions[0].Subagents) != 2 || w.Sessions[0].Subagents[0].ID != "c1" || w.Sessions[0].Subagents[1].ID != "c2" {
		t.Fatalf("subagents filter wrong: %+v", w.Sessions[0].Subagents)
	}
	if strings.Join(w.ActiveIDs, ",") != "a,c" {
		t.Fatalf("ActiveIDs=%v want [a c]", w.ActiveIDs)
	}
	if !w.InputFocused {
		t.Fatalf("inputFocused should be true")
	}
	if w.SessionByID["a"] != w.Sessions[0] {
		t.Fatalf("SessionByID map not pointing at sessions entry")
	}
	oldSig := w.LastStateSig

	// same file unchanged: signature matches and nothing is re-parsed
	w.ReadStateFile()
	if w.LastStateSig != oldSig {
		t.Fatalf("signature changed on unchanged file")
	}

	// instance mismatch: RequestQuit (no-op in tests), no state update
	w2 := &World{Cfg: Config{StateFile: file, InstanceID: "inst-other"}}
	w2.InitSimState()
	w2.ReadStateFile()
	if w2.StateLoaded || w2.LastStateSig != "" || len(w2.Sessions) != 0 {
		t.Fatalf("instance mismatch must not load state")
	}
}

func TestTravelRenderStateAndInOut(t *testing.T) {
	w := newSimTestWorld()
	sess := &Session{ID: "a", Title: "A", State: "running"}
	w.Sessions = []*Session{sess}
	w.SessionByID = map[string]*Session{"a": sess}
	w.ActiveIDs = []string{"a"}
	w.StateLoaded = true

	w.UpdateSimulation(1000)
	idxA := -1
	for i, s := range w.Seats {
		if s != nil && s.ID == "a" {
			idxA = i
		}
	}
	if idxA < 0 || w.Seats[idxA].Phase != "at" || !w.Hydrated || !w.SubBootstrapTick {
		t.Fatalf("first tick should seat a at an at seat: %v hydrated=%v boot=%v", seatIDs(w), w.Hydrated, w.SubBootstrapTick)
	}

	// add a second running session -> enters with phase in once hydrated
	sess2 := &Session{ID: "b", Title: "B", State: "running"}
	w.Sessions = append(w.Sessions, sess2)
	w.SessionByID["b"] = sess2
	w.ActiveIDs = append(w.ActiveIDs, "b")
	w.UpdateSimulation(1040)
	inIdx := -1
	for i, s := range w.Seats {
		if s != nil && s.ID == "b" {
			inIdx = i
		}
	}
	if inIdx < 0 || w.Seats[inIdx].Phase != "in" {
		t.Fatalf("b should be in, got %v", seatIDs(w))
	}
	if _, _, _, ok := w.TravelRenderState(inIdx, 1040); ok {
		t.Fatalf("in must not render before door open")
	}
	// door opens at 1040+125; walk starts on the next tick
	w.UpdateSimulation(1165)
	if w.DoorMode != "open" {
		t.Fatalf("door mode=%s want open at 1165", w.DoorMode)
	}
	w.UpdateSimulation(1200)
	if w.Walks[inIdx] == nil {
		t.Fatalf("in walk should have a snapshot after starting")
	}
	phase, pos, _, ok := w.TravelRenderState(inIdx, 1200)
	if !ok || phase != "in" || math.Abs(pos.X-455) > 0.01 || math.Abs(pos.Y-360) > 0.01 {
		t.Fatalf("in render at start: ok=%v phase=%s pos=%+v", ok, phase, pos)
	}
	// snapshot-based position at p=0.5 allowed runtime-based progress
	half := 1200 + w.Walks[inIdx].Duration/2
	_, pos2, _, ok2 := w.TravelRenderState(inIdx, half)
	if !ok2 || math.Abs(pos2.X-455) < 1 {
		t.Fatalf("mid walk should have moved off the door: pos=%+v ok=%v", pos2, ok2)
	}

	// Move station while walking in: snapshot re-anchors from current position.
	cur := pos2
	oldSeat := Point{X: w.Stations[inIdx].SeatX(), Y: w.Stations[inIdx].SeatY()}
	w.Stations[inIdx].DeskX += 40
	w.Stations[inIdx].DeskY += 10
	newSeat := Point{X: w.Stations[inIdx].SeatX(), Y: w.Stations[inIdx].SeatY()}
	w.RefreshStationPathForTest(inIdx)
	w.ApplyStationMoveEffects(inIdx, half)
	snap := w.Walks[inIdx]
	if snap == nil || len(snap.Points) < 2 || snap.StartedAt != half {
		t.Fatalf("in snapshot not re-anchored: %+v", snap)
	}
	if math.Abs(snap.Points[0].X-cur.X) > 1e-6 || math.Abs(snap.Points[0].Y-cur.Y) > 1e-6 {
		t.Fatalf("rerouted walk must start at current pos %+v, got %+v", cur, snap.Points[0])
	}
	last := snap.Points[len(snap.Points)-1]
	if last.X != newSeat.X || last.Y != newSeat.Y {
		t.Fatalf("rerouted in must end at new seat %+v got %+v (old %+v)", newSeat, last, oldSeat)
	}
	if w.PhaseStarts[itoa(inIdx)+"|b|in"] != half {
		t.Fatalf("PhaseStarts not synced to re-anchor time")
	}
	// arrive
	w.UpdateSimulation(half + snap.Duration + 1)
	if w.Seats[inIdx] == nil || w.Seats[inIdx].Phase != "at" {
		t.Fatalf("b should be at after rerouted walk finishes, got %v", seatIDs(w))
	}
	if w.Walks[inIdx] != nil {
		t.Fatalf("walk snapshot should be cleared on arrival")
	}
}

// RefreshStationPathForTest mimics layout.rebuildStationPath for test stations.
func (w *World) RefreshStationPathForTest(i int) {
	st := &w.Stations[i]
	seat := Point{X: st.SeatX(), Y: st.SeatY()}
	door := Point{X: 455, Y: 360}
	st.Path = []Point{door, seat}
	st.RevPath = []Point{seat, door}
	st.Total = pathTotal(st.Path)
	st.EnterMs = st.Total / 240.0 * 1000.0
	st.ExitMs = st.Total / 100.0 * 1000.0
}

func TestLingerCooldownAndOutFallback(t *testing.T) {
	w := newSimTestWorld() // IdleNetwork nil -> linger timeout falls back to out
	sess := &Session{ID: "a", Title: "A", State: "running"}
	w.Sessions = []*Session{sess}
	w.SessionByID = map[string]*Session{"a": sess}
	w.ActiveIDs = []string{"a"}
	w.StateLoaded = true
	w.UpdateSimulation(1000)
	idx := -1
	for i, s := range w.Seats {
		if s != nil && s.ID == "a" {
			idx = i
		}
	}
	if idx < 0 || w.Seats[idx].Phase != "at" {
		t.Fatalf("want at: %v", seatIDs(w))
	}
	// session idles: reconcile makes it linger; countdown paused while InputFocused
	sess.State = "idle"
	w.ActiveIDs = nil
	w.InputFocused = true
	w.UpdateSimulation(1040)
	if w.Seats[idx] == nil || w.Seats[idx].Phase != "linger" {
		t.Fatalf("want linger: %v", seatIDs(w))
	}
	prefix := itoa(idx) + "|a|"
	key := prefix + "linger"
	w.UpdateSimulation(4040)
	if got := w.Cooldown[key]; math.Abs(got-20000.0) > 1e-9 {
		t.Fatalf("cooldown must not tick while input focused, got %v", got)
	}
	// dt clamp: jump 100000ms only subtracts 200
	w.InputFocused = false
	w.UpdateSimulation(100000)
	if got := w.Cooldown[key]; math.Abs(got-19800.0) > 1e-9 {
		t.Fatalf("dt should clamp to 200, cooldown=%v", got)
	}
	// tick down to timeout in 200ms steps (no idle network -> out fallback)
	now := 100000.0
	for i := 0; i < 110 && w.Seats[idx] != nil && w.Seats[idx].Phase == "linger"; i++ {
		now += 200
		w.UpdateSimulation(now)
	}
	if w.Seats[idx] == nil || w.Seats[idx].Phase != "out" {
		t.Fatalf("linger timeout should fall back to out: %v", seatIDs(w))
	}
	if _, exists := w.Cooldown[key]; exists {
		t.Fatalf("cooldown key should be deleted on timeout")
	}
	outKey := prefix + "out"
	start, ok := w.PhaseStarts[outKey]
	if !ok || start != now {
		t.Fatalf("out PhaseStarts=%v ok=%v want %v", w.PhaseStarts[outKey], ok, now)
	}
	if w.Walks[idx] != nil {
		t.Fatalf("fallback out first frame has no snapshot yet")
	}
	// TravelRenderState on the fallback first frame reports the seat position
	phase, pos, flip, ok2 := w.TravelRenderState(idx, now)
	seatPt := Point{X: w.Stations[idx].SeatX(), Y: w.Stations[idx].SeatY()}
	if !ok2 || phase != "out" || math.Abs(pos.X-seatPt.X) > 1e-6 || math.Abs(pos.Y-seatPt.Y) > 1e-6 {
		t.Fatalf("fallback out render: ok=%v phase=%s pos=%+v want %+v", ok2, phase, pos, seatPt)
	}
	_ = flip
	// next tick starts the real out snapshot; completes after ExitMs
	now += 40
	w.UpdateSimulation(now)
	if w.Walks[idx] == nil {
		t.Fatalf("out should get a walk snapshot on next tick")
	}
	now += w.Stations[idx].ExitMs + 1
	w.UpdateSimulation(now)
	if w.Seats[idx] != nil {
		t.Fatalf("seat should be released after out completes: %v", seatIDs(w))
	}
	if w.Walks[idx] != nil {
		t.Fatalf("walk snapshot should be cleared after out")
	}
}
func makeTestIdleNetwork(w *World) {
	net := &IdleNetwork{
		Nodes:    map[string]Point{},
		Routes:   map[string]map[string][]Point{},
		LoopKeys: []string{"loop0", "loop1", "loop2"},
		NapKeys:  []string{"nap0", "nap1", "nap2"},
		WaterKey: "water",
		DoorKey:  "door",
	}
	static := map[string]Point{
		"loop0": {575, 388}, "loop1": {700, 450}, "loop2": {770, 470},
		"nap0": {965, 530}, "nap1": {575, 388}, "nap2": {850, 540},
		"door": {455, 360}, "water": {1071, 511},
	}
	for k, v := range static {
		net.Nodes[k] = v
	}
	for i := 0; i < 6; i++ {
		net.Nodes["s"+itoa(i)] = Point{}
		net.Nodes["visit"+itoa(i)] = Point{}
	}
	for _, k := range netNavSortedKeys(net) {
		net.NodeOrder = append(net.NodeOrder, k)
	}
	for a := range net.Nodes {
		m := map[string][]Point{}
		for b := range net.Nodes {
			m[b] = []Point{{0, 0}, {1, 1}}
		}
		net.Routes[a] = m
	}
	w.IdleNetwork = net
	w.PropState = map[string]PropState{}
}

func netNavSortedKeys(net *IdleNetwork) []string {
	keys := make([]string, 0, len(net.Nodes))
	for k := range net.Nodes {
		keys = append(keys, k)
	}
	// deterministic insertion sort
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
			keys[j], keys[j-1] = keys[j-1], keys[j]
		}
	}
	return keys
}

func TestIdleRoutePointsAndTripLifecycle(t *testing.T) {
	w := newSimTestWorld()
	makeTestIdleNetwork(w)
	// Put all stations at their original anchors so static routes stay baked.
	for i := range w.Stations {
		w.Stations[i].DeskX = stationDefaults[i].DeskX
		w.Stations[i].DeskY = stationDefaults[i].DeskY
	}
	// dynamic node positions
	p, ok := w.IdleNodePoint("s0")
	if !ok || p.X != w.Stations[0].SeatX() || p.Y != w.Stations[0].SeatY() {
		t.Fatalf("IdleNodePoint(s0)=%+v ok=%v want %v,%v", p, ok, w.Stations[0].SeatX(), w.Stations[0].SeatY())
	}
	v1, ok := w.IdleNodePoint("visit1")
	off := visitOffsets[1]
	if !ok || v1.X != w.Stations[1].SeatX()+off.X || v1.Y != w.Stations[1].SeatY()+off.Y {
		t.Fatalf("IdleNodePoint(visit1)=%+v", v1)
	}
	// static->static route on default layout returns the baked polyline verbatim
	r := w.IdleRoutePoints("loop0", "loop1")
	if len(r) != 2 || r[0] != (Point{0, 0}) || r[1] != (Point{1, 1}) {
		t.Fatalf("static route should be baked, got %+v", r)
	}
	// dynamic endpoint routes via RouteNav (endpoints are the dynamic nodes)
	r2 := w.IdleRoutePoints("s0", "loop0")
	if len(r2) < 1 || r2[0] != (Point{w.Stations[0].SeatX(), w.Stations[0].SeatY()}) {
		t.Fatalf("dynamic route should start at live seat: %+v", r2)
	}

	// Drive a session through linger -> idle trip -> recall -> return -> at.
	sess := &Session{ID: "idle-demo-0", Title: "Demo", State: "running"}
	w.Sessions = []*Session{sess}
	w.SessionByID = map[string]*Session{"idle-demo-0": sess}
	w.ActiveIDs = []string{"idle-demo-0"}
	w.StateLoaded = true
	w.UpdateSimulation(1000)
	seatIdx := -1
	for i, s := range w.Seats {
		if s != nil && s.ID == "idle-demo-0" {
			seatIdx = i
		}
	}
	if seatIdx < 0 || w.Seats[seatIdx].Phase != "at" {
		t.Fatalf("want seat at: %v", seatIDs(w))
	}
	sess.State = "idle"
	w.ActiveIDs = nil
	now := 1000.0
	// enter linger
	now += 40
	w.UpdateSimulation(now)
	if w.Seats[seatIdx] == nil || w.Seats[seatIdx].Phase != "linger" {
		t.Fatalf("want linger: %v", seatIDs(w))
	}
	// tick down cooldown in 200ms steps
	for i := 0; i < 110 && w.Seats[seatIdx] != nil && w.Seats[seatIdx].Phase == "linger"; i++ {
		now += 200
		w.UpdateSimulation(now)
	}
	if w.Seats[seatIdx] == nil || w.Seats[seatIdx].Phase != "away" {
		t.Fatalf("want away after idle trip started: %v (trips=%v)", seatIDs(w), w.IdleTrips)
	}
	trip := w.IdleTrips[seatIdx]
	if trip == nil {
		t.Fatalf("missing idle trip")
	}
	if trip.Serial != 1 || w.IdleTripSerials["idle-demo-0"] != 1 {
		t.Fatalf("serial=%d serials=%v", trip.Serial, w.IdleTripSerials)
	}
	if trip.Personality != "sleeper" { // golden: idle-demo-0 -> sleeper
		t.Fatalf("personality=%s want sleeper", trip.Personality)
	}
	if len(trip.Points) < 2 {
		t.Fatalf("trip should have points: %+v", trip)
	}
	if trip.Mode != "walk" && trip.Mode != "leave" {
		t.Fatalf("fresh trip should be walking or leaving, mode=%s activity=%s", trip.Mode, trip.Activity)
	}

	// Recall the session: next tick must switch to return and walk home.
	sess.State = "running"
	w.ActiveIDs = []string{"idle-demo-0"}
	now += 40
	w.UpdateSimulation(now)
	trip = w.IdleTrips[seatIdx]
	if trip == nil || w.Seats[seatIdx] == nil || w.Seats[seatIdx].Phase != "return" {
		t.Fatalf("want return phase, seats=%v trip=%+v", seatIDs(w), trip)
	}
	if trip.Mode != "return" || trip.Activity != "return" {
		t.Fatalf("trip should be returning: mode=%s activity=%s", trip.Mode, trip.Activity)
	}
	// return must end at the (live) seat of the trip's station
	lastPt := trip.Points[len(trip.Points)-1]
	seatPt := Point{X: w.Stations[seatIdx].SeatX(), Y: w.Stations[seatIdx].SeatY()}
	if lastPt != seatPt {
		t.Fatalf("return should end at seat %+v, got %+v", seatPt, lastPt)
	}
	now += trip.Duration + 1
	w.UpdateSimulation(now)
	if w.Seats[seatIdx] == nil || w.Seats[seatIdx].Phase != "at" || w.IdleTrips[seatIdx] != nil {
		t.Fatalf("return should finish at desk: seats=%v", seatIDs(w))
	}
}
func TestSubwhaleLifecycle(t *testing.T) {
	w := newSimTestWorld()
	item := &Session{ID: "p", State: "running", Subagents: []Subagent{{ID: "c1", State: "typing"}}}
	w.SubBootstrapTick = true // first hydrated tick: direct active
	w.UpdateSubwhales(0, item, 1000)
	slot := w.SubSlots[0]
	if slot == nil || slot.ID != "c1" || slot.Phase != "active" || slot.State != "typing" {
		t.Fatalf("bootstrap slot wrong: %+v", slot)
	}
	w.SubBootstrapTick = false
	item.Subagents = append(item.Subagents, Subagent{ID: "c2", State: "waiting_approval"})
	w.UpdateSubwhales(0, item, 2000)
	s1 := w.SubSlots[1]
	if s1 == nil || s1.ID != "c2" || s1.Phase != "enter" || s1.FromX != SubEntranceX || s1.FromY != SubEntranceY {
		t.Fatalf("second child should enter from door: %+v", s1)
	}
	baseX, baseY := w.subBase(0, 1)
	if math.Abs(s1.ToX-baseX) > 1e-9 || math.Abs(s1.ToY-baseY) > 1e-9 {
		t.Fatalf("enter target not base: %+v want (%v,%v)", s1, baseX, baseY)
	}
	// mid-enter, remove c2 -> done at current interpolated position
	mid := 2000 + s1.Duration/2
	w.UpdateSubwhales(0, &Session{ID: "p", State: "running", Subagents: []Subagent{{ID: "c1", State: "typing"}}}, mid)
	s1 = w.SubSlots[1]
	if s1 == nil || s1.Phase != "done" || s1.StartedAt != mid {
		t.Fatalf("removed child should be done: %+v", s1)
	}
	if s1.FromX <= SubEntranceX || s1.FromY <= SubEntranceY {
		t.Fatalf("done should hold interpolated position: %+v", s1)
	}
	// after done ms -> exit
	w.UpdateSubwhales(0, &Session{ID: "p", State: "running", Subagents: []Subagent{{ID: "c1", State: "typing"}}}, mid+SubDoneMs)
	s1 = w.SubSlots[1]
	if s1 == nil || s1.Phase != "exit" || s1.ToX != SubEntranceX || s1.ToY != SubEntranceY {
		t.Fatalf("done should transition to exit: %+v", s1)
	}
	exitDone := mid + SubDoneMs + s1.Duration + 1
	w.UpdateSubwhales(0, &Session{ID: "p", State: "running", Subagents: []Subagent{{ID: "c1", State: "typing"}}}, exitDone)
	if w.SubSlots[1] != nil {
		t.Fatalf("exit slot should be cleared: %+v", w.SubSlots[1])
	}
	w.HideSubwhales(0)
	if w.SubSlots[0] != nil {
		t.Fatalf("HideSubwhales should clear c1")
	}
}

func TestDoorAnimationStateMachine(t *testing.T) {
	w := newSimTestWorld()
	w.Seats[0] = &Seat{ID: "a", Phase: "in"}
	w.UpdateDoorAnimation(1000)
	if w.DoorMode != "opening" || w.DoorFrame != 1 || w.DoorSince != 1000 {
		t.Fatalf("door open start: %s/%d/%v", w.DoorMode, w.DoorFrame, w.DoorSince)
	}
	w.UpdateDoorAnimation(1100)
	if w.DoorMode != "opening" || w.DoorFrame != 1 {
		t.Fatalf("door should stay opening before 125ms: %s/%d", w.DoorMode, w.DoorFrame)
	}
	w.UpdateDoorAnimation(1125)
	if w.DoorMode != "open" || w.DoorFrame != 2 {
		t.Fatalf("door should be open at 125ms: %s/%d", w.DoorMode, w.DoorFrame)
	}
	w.Seats[0] = nil
	w.UpdateDoorAnimation(2000)
	if w.DoorMode != "closing" || w.DoorFrame != 1 {
		t.Fatalf("door should start closing: %s/%d", w.DoorMode, w.DoorFrame)
	}
	w.UpdateDoorAnimation(2124)
	if w.DoorMode != "closing" {
		t.Fatalf("door closing too early: %s", w.DoorMode)
	}
	w.UpdateDoorAnimation(2125)
	if w.DoorMode != "closed" || w.DoorFrame != 0 {
		t.Fatalf("door should be closed: %s/%d", w.DoorMode, w.DoorFrame)
	}
}

func TestQueueBadge(t *testing.T) {
	w := newSimTestWorld()
	w.StateLoaded = true
	for i := 0; i < 6; i++ {
		id := "w" + itoa(i)
		s := &Session{ID: id, State: "running"}
		w.Sessions = append(w.Sessions, s)
		w.SessionByID[id] = s
		w.ActiveIDs = append(w.ActiveIDs, id)
		w.Seats[i] = &Seat{ID: id, Phase: "at"}
	}
	// seventh working session waiting
	s7 := &Session{ID: "w7", State: "running"}
	w.Sessions = append(w.Sessions, s7)
	w.SessionByID["w7"] = s7
	w.ActiveIDs = append(w.ActiveIDs, "w7")
	now := 1000.0
	w.UpdateSimulation(now)
	if !w.QueueBadgeVisible || w.QueueBadgeText != "+1" {
		t.Fatalf("badge want +1 visible, got %q %v seats=%v", w.QueueBadgeText, w.QueueBadgeVisible, seatIDs(w))
	}
	// a seat lingers -> badge hidden
	w.SessionByID["w0"].State = "idle"
	w.ActiveIDs = w.ActiveIDs[1:]
	now += 40
	w.UpdateSimulation(now)
	if w.QueueBadgeVisible {
		t.Fatalf("badge should hide when any seat is not at+working: %v %q", seatIDs(w), w.QueueBadgeText)
	}
}

func TestApplyStationMoveEffectsReturnAndChat(t *testing.T) {
	w := newSimTestWorld()
	makeTestIdleNetwork(w)
	// own returning whale re-anchors to the new seat
	w.Seats[0] = &Seat{ID: "a", Phase: "return"}
	w.Seats[1] = &Seat{ID: "b", Phase: "at"}
	item := &Session{ID: "b", State: "running"}
	w.Sessions = []*Session{item}
	w.SessionByID = map[string]*Session{"b": item}
	w.IdleTrips[0] = &IdleTrip{SessionID: "a", SeatIndex: 0, Mode: "return", Activity: "return",
		Points: []Point{{0, 0}, {100, 0}}, Total: 100, StartedAt: 1000, Duration: 1000}
	w.IdleTrips[1] = &IdleTrip{SessionID: "b", SeatIndex: 1, Mode: "walk", Activity: "chat", ChatTargetSeat: 0,
		ChatScriptIndex: 0, Points: []Point{{0, 0}, {10, 0}}, Total: 10, StartedAt: 1000, Duration: 1000}
	w.Stations[0].DeskX += 50
	w.Stations[0].DeskY += 20
	w.RefreshStationPathForTest(0)
	w.ApplyStationMoveEffects(0, 1500)

	tr := w.IdleTrips[0]
	if tr.Mode != "return" || tr.StartedAt != 1500 {
		t.Fatalf("return trip not re-anchored: %+v", tr)
	}
	newSeat := Point{X: w.Stations[0].SeatX(), Y: w.Stations[0].SeatY()}
	last := tr.Points[len(tr.Points)-1]
	if last != newSeat {
		t.Fatalf("return goal %+v want new seat %+v", last, newSeat)
	}
	if want := math.Max(150.0, tr.Total/IdleReturnSpeed*1000.0); math.Abs(tr.Duration-want) > 1e-6 {
		t.Fatalf("return duration=%v want %v", tr.Duration, want)
	}
	chat := w.IdleTrips[1]
	if chat.Activity != "chat" || chat.ChatTargetSeat != 0 || chat.DestNode != "visit0" || chat.StartedAt != 1500 {
		t.Fatalf("chat trip not retargeted: %+v", chat)
	}
	visit := Point{X: newSeat.X + visitOffsets[0].X, Y: newSeat.Y + visitOffsets[0].Y}
	if chat.Points[len(chat.Points)-1] != visit {
		t.Fatalf("chat walk should end at new visit %+v, got %+v", visit, chat.Points[len(chat.Points)-1])
	}
	// chat stay re-anchors StayAt
	chat.Mode = "stay"
	chat.StayAt = &Point{X: 1, Y: 2}
	chat.Points = []Point{{5, 5}, {1, 2}}
	w.Stations[0].DeskX += 10
	w.RefreshStationPathForTest(0)
	w.ApplyStationMoveEffects(0, 2000)
	if chat.StayAt == nil {
		t.Fatalf("chat StayAt cleared")
	}
	visit2 := Point{X: w.Stations[0].SeatX() + visitOffsets[0].X, Y: w.Stations[0].SeatY() + visitOffsets[0].Y}
	if *chat.StayAt != visit2 || chat.Points[len(chat.Points)-1] != visit2 {
		t.Fatalf("chat stay re-anchor failed: stay=%+v last=%+v want %+v", chat.StayAt, chat.Points[len(chat.Points)-1], visit2)
	}
}
