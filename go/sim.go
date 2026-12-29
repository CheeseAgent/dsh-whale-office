package main

// Simulation core: session->seat reconciliation, seat state machine, queue
// badge, door animation, layout-move re-anchoring and the read-only helpers the
// renderer uses to reconstruct in-flight positions from World state.

import "math"

// ensureSimMaps lazily initializes the simulation maps so a zero-valued World
// (tests, early callers) behaves like InitSimState.
func (w *World) ensureSimMaps() {
	if w.SessionByID == nil {
		w.SessionByID = map[string]*Session{}
	}
	if w.PhaseStarts == nil {
		w.PhaseStarts = map[string]float64{}
	}
	if w.Cooldown == nil {
		w.Cooldown = map[string]float64{}
	}
	if w.IdleTrips == nil {
		w.IdleTrips = map[int]*IdleTrip{}
	}
	if w.IdleTripSerials == nil {
		w.IdleTripSerials = map[string]int{}
	}
	if w.DoorMode == "" {
		w.DoorMode = "closed"
	}
}

// InitSimState resets all mutable simulation state (seats, maps, door, timers).
// Layout (Stations/PropState/IdleNetwork) is owned by InitLayout.
func (w *World) InitSimState() {
	w.Seats = [6]*Seat{}
	w.Sessions = nil
	w.SessionByID = map[string]*Session{}
	w.ActiveIDs = nil
	w.InputFocused = false
	w.StateLoaded = false
	w.Hydrated = false
	w.SubBootstrapTick = false
	w.PhaseStarts = map[string]float64{}
	w.Cooldown = map[string]float64{}
	w.Walks = [6]*WalkSnapshot{}
	w.IdleTrips = map[int]*IdleTrip{}
	w.IdleTripSerials = map[string]int{}
	w.SubSlots = [24]*SubSlot{}
	w.DoorMode = "closed"
	w.DoorSince = 0
	w.DoorFrame = 0
	w.QueueBadgeText = ""
	w.QueueBadgeVisible = false
	w.LastTickMs = 0
	w.LastHostCheck = 0
	w.LastStateSig = ""
	w.NowMs = 0
}

// simWalkProgress mirrors the PS progress formulas: duration<=0 counts as
// complete, otherwise clamp elapsed/duration at 1 (no lower clamp; pointAlong
// clamps negative progress to the start).
func simWalkProgress(startedAt, duration, now float64) float64 {
	if duration <= 0 {
		return 1.0
	}
	p := (now - startedAt) / duration
	if p > 1.0 {
		p = 1.0
	}
	return p
}

// UpdateSimulation advances the whole pet simulation to time `now` (ms).
// Mirrors PS Update-Simulation -NowOverride: a negative now means "reuse the
// last clock" (the caller normally passes an absolute ms time).
func (w *World) UpdateSimulation(now float64) {
	if now < 0 {
		now = w.NowMs
	}
	if !w.StateLoaded {
		return
	}
	w.ensureSimMaps()

	// (3) dt for the linger cooldown, clamped to [0,200].
	dt := now - w.LastTickMs
	w.LastTickMs = now
	if dt < 0 {
		dt = 0
	}
	if dt > 200 {
		dt = 200
	}
	w.NowMs = now

	// (4)-(5) reconcile seats.
	wasHydratedBefore := w.Hydrated
	stateMap := make(map[string]string, len(w.Sessions))
	for _, sess := range w.Sessions {
		if sess == nil {
			continue
		}
		stateMap[sess.ID] = sess.EffectiveState()
	}
	w.reconcileSeats(w.ActiveIDs, w.Hydrated, now, stateMap)

	// (6) hydration flags.
	w.SubBootstrapTick = !wasHydratedBefore
	w.Hydrated = true

	// (7) queue badge.
	w.updateQueueBadge()

	// (9) active set for this tick.
	activeSetNow := make(map[string]bool, len(w.ActiveIDs))
	for _, id := range w.ActiveIDs {
		activeSetNow[id] = true
	}

	// (10) per-seat loop.
	for i := 0; i < 6; i++ {
		seat := w.Seats[i]
		if seat == nil {
			w.Walks[i] = nil
			w.hideSeat(i)
			continue
		}
		phase := seat.Phase
		key := itoa(i) + "|" + seat.ID + "|" + phase
		st := &w.Stations[i]

		// (c) away / return: driven by IdleTrips.
		if phase == "away" || phase == "return" {
			// Render-IdleWhale / Hide-Seat hide the sub-whales while off desk.
			w.HideSubwhales(i)
			if w.IdleTrips[i] == nil {
				w.hideSeat(i)
				continue
			}
			itemAway := w.SessionByID[seat.ID]
			if itemAway == nil {
				seat.Phase = "out"
				if w.Seats[i] != nil {
					w.Seats[i].Phase = "out"
				}
				w.UpdateIdleLeave(i, seat, now)
				continue
			}
			if phase == "away" && activeSetNow[seat.ID] {
				w.StartIdleReturn(i, seat, now)
			}
			w.UpdateIdleTrip(i, seat, now)
			continue
		}

		// (d) out while still carrying an idle trip (evicted away / session gone).
		if phase == "out" && w.IdleTrips[i] != nil {
			w.UpdateIdleLeave(i, seat, now)
			continue
		}

		// (e) in / out door walk.
		if phase == "in" || phase == "out" {
			if phase == "in" && w.DoorMode != "open" {
				w.hideSeat(i)
				continue
			}
			snap := w.Walks[i]
			if snap == nil {
				start, ok := w.PhaseStarts[key]
				if !ok {
					start = now
					w.PhaseStarts[key] = start
				}
				pts := st.Path
				dur := st.EnterMs
				if phase == "out" {
					pts = st.RevPath
					dur = st.ExitMs
				}
				ptsCopy := append([]Point(nil), pts...)
				total := pathTotal(ptsCopy)
				if len(ptsCopy) == 0 {
					total = st.Total
				}
				snap = &WalkSnapshot{Points: ptsCopy, Total: total, StartedAt: start, Duration: dur}
				w.Walks[i] = snap
			}
			progress := simWalkProgress(snap.StartedAt, snap.Duration, now)
			if progress >= 1.0 {
				delete(w.PhaseStarts, key)
				w.Walks[i] = nil
				if phase == "in" {
					w.Seats[i] = &Seat{ID: seat.ID, Phase: "at"}
					phase = "at"
					key = itoa(i) + "|" + seat.ID + "|at"
					// fall through to the seated state below (same tick)
				} else {
					w.Seats[i] = nil
					w.hideSeat(i)
					continue
				}
			} else {
				// Render-Travel hides the sub-whales while walking.
				w.HideSubwhales(i)
				continue
			}
		}

		// (f) linger cooldown.
		if phase == "linger" {
			remain, ok := w.Cooldown[key]
			if !ok {
				remain = CooldownMs
				w.Cooldown[key] = remain
			}
			if !w.InputFocused && dt > 0 {
				remain -= dt
				w.Cooldown[key] = remain
			}
			if remain <= 0 {
				delete(w.Cooldown, key)
				delete(w.PhaseStarts, key)
				if w.StartIdleTrip(i, seat, now) {
					w.HideSubwhales(i)
					w.UpdateIdleTrip(i, seat, now)
					continue
				}
				// No idle route available: sneak straight out from the seat.
				w.Seats[i] = &Seat{ID: seat.ID, Phase: "out"}
				w.Walks[i] = nil
				w.PhaseStarts[itoa(i)+"|"+seat.ID+"|out"] = now
				w.HideSubwhales(i)
				continue
			}
		}

		// (g) seated state (also resolves chat_respond / fidget, used by the
		// renderer via ComputeSeatedState) and the sub-whale lifecycle.
		_ = w.ComputeSeatedState(i, now)
		var item *Session
		if cur := w.Seats[i]; cur != nil {
			item = w.SessionByID[cur.ID]
		}
		w.UpdateSubwhales(i, item, now)
	}

	// (11) door animation.
	w.UpdateDoorAnimation(now)

	// (12) host liveness, at most once per second.
	if now-w.LastHostCheck > 1000.0 {
		w.LastHostCheck = now
		if !w.IsHostAlive() {
			w.RequestQuit()
		}
	}
}

// hideSeat mirrors PS Hide-Seat: releases the idle trip and sub-whale slots of
// seat i. Pure visuals are derived by the renderer from Seats/Walks fields.
func (w *World) hideSeat(i int) {
	if i < 0 || i >= 6 {
		return
	}
	delete(w.IdleTrips, i)
	w.HideSubwhales(i)
}

// reconcileSeats mirrors Reconcile-Seats (sim-spec §2.4). It mutates w.Seats
// and drops stale walk snapshots whose seat no longer matches.
func (w *World) reconcileSeats(activeIDs []string, hydrated bool, now float64, states map[string]string) {
	prev := w.Seats
	var seats [6]*Seat
	for i := 0; i < 6; i++ {
		if p := prev[i]; p != nil {
			seats[i] = &Seat{ID: p.ID, Phase: p.Phase, Since: p.Since}
		}
	}
	activeSet := make(map[string]bool, len(activeIDs))
	for _, id := range activeIDs {
		activeSet[id] = true
	}
	for i := 0; i < 6; i++ {
		seat := seats[i]
		if seat == nil {
			continue
		}
		switch seat.Phase {
		case "in", "away", "return", "out":
			// kept verbatim
		case "at":
			if !activeSet[seat.ID] {
				seats[i] = &Seat{ID: seat.ID, Phase: "linger", Since: now}
			}
		case "linger":
			if activeSet[seat.ID] {
				seats[i] = &Seat{ID: seat.ID, Phase: "at"}
			}
		default:
			seats[i] = nil
		}
	}
	occupied := make(map[string]bool, 6)
	for _, s := range seats {
		if s != nil {
			occupied[s.ID] = true
		}
	}
	waiting := false
	for _, id := range activeIDs {
		if !occupied[id] {
			waiting = true
			break
		}
	}
	if waiting {
		hasFree := false
		for _, s := range seats {
			if s == nil {
				hasFree = true
				break
			}
		}
		if !hasFree {
			evict := -1
			// priority 1: away whale whose session is no longer active
			for i := 0; i < 6; i++ {
				s := seats[i]
				if s != nil && s.Phase == "away" && !activeSet[s.ID] {
					evict = i
					break
				}
			}
			// priority 2: oldest linger
			if evict < 0 {
				oldest := math.MaxFloat64
				for i := 0; i < 6; i++ {
					s := seats[i]
					if s != nil && s.Phase == "linger" && s.Since < oldest {
						oldest = s.Since
						evict = i
					}
				}
			}
			// priority 3: at-seat finished/failed slacker
			if evict < 0 {
				for i := 0; i < 6; i++ {
					s := seats[i]
					if s != nil && s.Phase == "at" {
						if st := states[s.ID]; st == "done" || st == "failed" {
							evict = i
							break
						}
					}
				}
			}
			if evict >= 0 {
				seats[evict] = &Seat{ID: seats[evict].ID, Phase: "out"}
			}
		}
	}
	// assign waiting active ids in file order.
	for _, id := range activeIDs {
		if occupied[id] {
			continue
		}
		preferred := GetPreferredSeat(id)
		free := -1
		for step := 0; step < 6; step++ {
			slot := (preferred + step) % 6
			if seats[slot] == nil {
				free = slot
				break
			}
		}
		if free < 0 {
			break
		}
		ph := "in"
		if !hydrated {
			ph = "at"
		}
		seats[free] = &Seat{ID: id, Phase: ph}
		occupied[id] = true
	}
	// A walk snapshot only belongs to an uninterrupted in/out walk of the
	// same session in the same slot.
	for i := 0; i < 6; i++ {
		if w.Walks[i] == nil {
			continue
		}
		s := seats[i]
		p := prev[i]
		if s == nil || p == nil || (s.Phase != "in" && s.Phase != "out") ||
			(p.Phase != "in" && p.Phase != "out") || p.ID != s.ID {
			w.Walks[i] = nil
		}
	}
	w.Seats = seats
}

// updateQueueBadge mirrors Update-QueueBadge (sim-spec §2.6).
func (w *World) updateQueueBadge() {
	seatedSet := make(map[string]bool, 6)
	for _, s := range w.Seats {
		if s != nil {
			seatedSet[s.ID] = true
		}
	}
	waitingWorking := 0
	for _, id := range w.ActiveIDs {
		if seatedSet[id] {
			continue
		}
		it := w.SessionByID[id]
		if it != nil && TestWorkingState(it.EffectiveState()) {
			waitingWorking++
		}
	}
	show := false
	if waitingWorking > 0 {
		show = true
		for _, s := range w.Seats {
			if s == nil || s.Phase != "at" {
				show = false
				break
			}
			it := w.SessionByID[s.ID]
			if it == nil || !TestWorkingState(it.EffectiveState()) {
				show = false
				break
			}
		}
	}
	if show {
		w.QueueBadgeText = "+" + itoa(waitingWorking)
		w.QueueBadgeVisible = true
	} else {
		w.QueueBadgeVisible = false
	}
}

// ComputeSeatedState resolves the visual state for a seated whale (sim-spec
// §4): work state / idle, chat_respond override, and the 24s fidget windows.
func (w *World) ComputeSeatedState(i int, now float64) string {
	if i < 0 || i >= 6 {
		return "idle"
	}
	seat := w.Seats[i]
	phase := ""
	var item *Session
	if seat != nil {
		phase = seat.Phase
		item = w.SessionByID[seat.ID]
	}
	state := "idle"
	if phase != "linger" && item != nil {
		if es := item.EffectiveState(); es != "idle" {
			state = es
		}
	}
	if item != nil && state != "linger" && w.TestIdleChatTargetSpeaking(i, now) {
		state = "chat_respond"
	} else if item != nil && state == "idle" {
		fidgetSeed := float64(hashLE32(item.ID) % 24000)
		fidgetPhase := math.Mod(now+fidgetSeed, 24000.0)
		if fidgetPhase >= 6000.0 && fidgetPhase < 6960.0 {
			state = "idle_yawn"
		} else if fidgetPhase >= 16000.0 && fidgetPhase < 16960.0 {
			state = "idle_sip"
		}
	}
	return state
}

// TravelRenderState is the read-only contract for the renderer: for a seat in
// phase in/out it returns the current native position and facing. `in` waits
// for DoorMode=="open" and a started walk; `out` without a snapshot (linger
// fallback first frame) reports the seat position.
func (w *World) TravelRenderState(i int, now float64) (phase string, pos Point, flip bool, ok bool) {
	if i < 0 || i >= 6 {
		return "", Point{}, false, false
	}
	seat := w.Seats[i]
	if seat == nil {
		return "", Point{}, false, false
	}
	phase = seat.Phase
	st := &w.Stations[i]
	key := itoa(i) + "|" + seat.ID + "|" + phase
	switch phase {
	case "in":
		if w.DoorMode != "open" {
			return phase, Point{}, false, false
		}
		snap := w.Walks[i]
		var pts []Point
		var total, start, dur float64
		if snap != nil {
			pts, total, start, dur = snap.Points, snap.Total, snap.StartedAt, snap.Duration
		} else {
			s, exists := w.PhaseStarts[key]
			if !exists {
				return phase, Point{}, false, false
			}
			pts, total, start, dur = st.Path, st.Total, s, st.EnterMs
		}
		p := clampF(simWalkProgress(start, dur, now), 0, 1)
		return phase, pointAlong(pts, total, p), testMovesLeft(pts, total, p), true
	case "out":
		snap := w.Walks[i]
		var pts []Point
		var total, start, dur float64
		if snap != nil {
			pts, total, start, dur = snap.Points, snap.Total, snap.StartedAt, snap.Duration
		} else {
			pts, total = st.RevPath, st.Total
			if len(pts) == 0 {
				pts = []Point{{X: st.SeatX(), Y: st.SeatY()}}
				total = 0
			}
			s, exists := w.PhaseStarts[key]
			if !exists {
				// fallback out just started: first frame at the seat
				pos = pointAlong(pts, total, 0)
				return phase, pos, testMovesLeft(pts, total, 0), true
			}
			start, dur = s, st.ExitMs
		}
		p := clampF(simWalkProgress(start, dur, now), 0, 1)
		return phase, pointAlong(pts, total, p), testMovesLeft(pts, total, p), true
	}
	return phase, Point{}, false, false
}

// UpdateDoorAnimation mirrors Update-DoorAnimation (sim-spec §5.12).
func (w *World) UpdateDoorAnimation(now float64) {
	traveling := false
	for _, s := range w.Seats {
		if s != nil && (s.Phase == "in" || s.Phase == "out") {
			traveling = true
			break
		}
	}
	if !traveling {
		for _, trip := range w.IdleTrips {
			if trip == nil || trip.Mode != "leave" {
				continue
			}
			elapsed := now - trip.StartedAt
			if elapsed < 0 {
				elapsed = 0
			}
			p := 1.0
			if trip.Duration > 0 {
				p = elapsed / trip.Duration
				if p > 1 {
					p = 1
				}
			}
			if trip.Total-p*trip.Total <= 190.0 {
				traveling = true
				break
			}
		}
	}
	if !traveling {
		for _, slot := range w.SubSlots {
			if slot != nil && (slot.Phase == "enter" || slot.Phase == "exit") {
				traveling = true
				break
			}
		}
	}
	if traveling {
		if w.DoorMode != "opening" && w.DoorMode != "open" {
			w.DoorMode = "opening"
			w.DoorSince = now
			w.DoorFrame = 1
		} else if w.DoorMode == "opening" && now-w.DoorSince >= DoorFrameMs {
			w.DoorMode = "open"
			w.DoorFrame = 2
		}
		return
	}
	if w.DoorMode == "open" || w.DoorMode == "opening" {
		w.DoorMode = "closing"
		w.DoorSince = now
		w.DoorFrame = 1
	} else if w.DoorMode == "closing" {
		if now-w.DoorSince >= DoorFrameMs {
			w.DoorMode = "closed"
			w.DoorFrame = 0
		}
	} else {
		w.DoorFrame = 0
	}
}

// UpdateAmbientLife is purely visual (water-cooler bubbles and dust motes are
// derived from `now` and PropState by the renderer); no state is stored.
func (w *World) UpdateAmbientLife(now float64) {}

// setTripLeg re-anchors a trip leg starting at `now` from a fresh polyline.
func (w *World) setTripLeg(trip *IdleTrip, pts []Point, now, speed, minDur float64) {
	if trip == nil || len(pts) == 0 {
		return
	}
	trip.Points = pts
	trip.Total = pathTotal(pts)
	trip.StartedAt = now
	trip.Duration = math.Max(minDur, trip.Total/speed*1000.0)
}

// tripRemainingClear reports whether the not-yet-walked part of the trip's
// current polyline still has full whale clearance from every current desk,
// chair and prop footprint. The whale's own chair is exempted so the final
// step into its seat stays valid.
func (w *World) tripRemainingClear(trip *IdleTrip, now float64) bool {
	if trip == nil || len(trip.Points) < 2 {
		return true
	}
	p := simWalkProgress(trip.StartedAt, trip.Duration, now)
	if p < 0 {
		p = 0
	}
	dist := p * trip.Total
	rest := routeForwardSegment(trip.Points, trip.Total, dist, trip.Total)
	var exempt uint8
	if trip.SeatIndex >= 0 && trip.SeatIndex < 6 {
		exempt = 1 << uint(trip.SeatIndex)
	}
	return w.polylineWalkable(rest, exempt)
}

// ApplyStationMoveEffects re-anchors every in-flight journey after station i's
// desk anchor/path has been updated (P0-2, sim-spec §7.4). `now` is the commit
// time; journeys restart from their current pixel position via RouteNav.
func (w *World) ApplyStationMoveEffects(i int, now float64) {
	if i < 0 || i >= 6 {
		return
	}
	w.ensureSimMaps()
	st := &w.Stations[i]
	seatPt := Point{X: st.SeatX(), Y: st.SeatY()}
	door := Point{X: 455.0, Y: 360.0}
	if seat := w.Seats[i]; seat != nil {
		switch seat.Phase {
		case "in":
			inKey := itoa(i) + "|" + seat.ID + "|in"
			snap := w.Walks[i]
			var cur Point
			have := false
			if snap != nil {
				p := clampF(simWalkProgress(snap.StartedAt, snap.Duration, now), 0, 1)
				cur = pointAlong(snap.Points, snap.Total, p)
				have = true
			} else if start, ok := w.PhaseStarts[inKey]; ok {
				// Walk started without a snapshot (legacy): estimate from the
				// station path, then re-route from that position.
				p := 1.0
				if st.EnterMs > 0 {
					p = clampF((now-start)/st.EnterMs, 0, 1)
				}
				cur = pointAlong(st.Path, st.Total, p)
				have = true
			}
			if have {
				pts := w.RouteNav(cur, seatPt)
				if len(pts) == 0 {
					pts = []Point{cur, seatPt}
				}
				total := pathTotal(pts)
				w.Walks[i] = &WalkSnapshot{Points: pts, Total: total, StartedAt: now, Duration: total / 240.0 * 1000.0}
				w.PhaseStarts[inKey] = now
				logf("station move reroute in seat=%d cur=(%.1f,%.1f) total=%.1f", i, cur.X, cur.Y, total)
			}
		case "out":
			outKey := itoa(i) + "|" + seat.ID + "|out"
			if snap := w.Walks[i]; snap != nil {
				p := clampF(simWalkProgress(snap.StartedAt, snap.Duration, now), 0, 1)
				cur := pointAlong(snap.Points, snap.Total, p)
				pts := w.RouteNav(cur, door)
				if len(pts) == 0 {
					pts = []Point{cur, door}
				}
				total := pathTotal(pts)
				w.Walks[i] = &WalkSnapshot{Points: pts, Total: total, StartedAt: now, Duration: total / 100.0 * 1000.0}
				w.PhaseStarts[outKey] = now
				logf("station move reroute out seat=%d cur=(%.1f,%.1f) total=%.1f", i, cur.X, cur.Y, total)
			} else {
				// linger-fallback out that has not started rolling yet
				pts := append([]Point(nil), st.RevPath...)
				if len(pts) == 0 {
					pts = []Point{seatPt, door}
				}
				total := pathTotal(pts)
				w.Walks[i] = &WalkSnapshot{Points: pts, Total: total, StartedAt: now, Duration: total / 100.0 * 1000.0}
				w.PhaseStarts[outKey] = now
				logf("station move rebuild out seat=%d total=%.1f", i, total)
			}
		}
	}
	// Keep in-flight/resting sub-whale children attached to the moved station:
	// an entering child retargets to the new floor base, a 'done' child rests at
	// the new base. Active children derive their base from Stations at render
	// time; 'exit' children already head for the door.
	for j := 0; j < 4; j++ {
		slot := w.SubSlots[i*4+j]
		if slot == nil {
			continue
		}
		baseX, baseY := w.subBase(i, j)
		switch slot.Phase {
		case "enter":
			slot.ToX, slot.ToY = baseX, baseY
			dist := math.Hypot(slot.ToX-slot.FromX, slot.ToY-slot.FromY)
			slot.Duration = math.Max(120.0, dist/SubEnterSpeed*1000.0)
		case "done":
			slot.FromX, slot.FromY = baseX, baseY
		}
	}

	for j := 0; j < 6; j++ {
		trip := w.IdleTrips[j]
		if trip == nil {
			continue
		}
		seatJ := w.Seats[j]
		if seatJ == nil || seatJ.Phase == "out" {
			continue
		}
		// The moved station's own returning whale walks to the new seat.
		if j == i && trip.Mode == "return" {
			cur, ok := w.IdleTripCurrentPos(j, now)
			if !ok {
				continue
			}
			pts := w.RouteNav(cur, seatPt)
			if len(pts) == 0 {
				pts = []Point{cur, seatPt}
			}
			w.setTripLeg(trip, pts, now, IdleReturnSpeed, 150.0)
			trip.Mode = "return"
			trip.Activity = "return"
			logf("station move reroute return seat=%d total=%.1f", j, trip.Total)
			continue
		}
		// A visitor chatting with (or walking to) seat i: retarget visit_i.
		if trip.Activity == "chat" && trip.ChatTargetSeat == i && trip.Mode != "return" && trip.Mode != "leave" {
			visit := w.visitPoint(i)
			switch trip.Mode {
			case "walk":
				cur, ok := w.IdleTripCurrentPos(j, now)
				if !ok {
					continue
				}
				pts := w.RouteNav(cur, visit)
				if len(pts) == 0 {
					pts = []Point{cur, visit}
				}
				w.setTripLeg(trip, pts, now, IdleWalkSpeed, 90.0)
				trip.DestNode = "visit" + itoa(i)
				logf("station move reroute chat-walk seat=%d dest=%s", j, trip.DestNode)
				continue
			case "stay":
				v := visit
				trip.StayAt = &v
				if n := len(trip.Points); n > 0 {
					np := append([]Point(nil), trip.Points...)
					np[n-1] = visit
					trip.Points = np
				}
				logf("station move reanchor chat-stay seat=%d", j)
				continue
			}
		}
		// Any other moving journey: only reroute when its remaining polyline
		// now crosses an obstacle (e.g. the moved desk).
		if trip.Mode == "walk" || trip.Mode == "leave" || trip.Mode == "return" {
			if w.tripRemainingClear(trip, now) {
				continue
			}
			cur, ok := w.IdleTripCurrentPos(j, now)
			if !ok {
				continue
			}
			switch trip.Mode {
			case "return":
				own := &w.Stations[j]
				dest := Point{X: own.SeatX(), Y: own.SeatY()}
				pts := w.RouteNav(cur, dest)
				if len(pts) == 0 {
					pts = []Point{cur, dest}
				}
				w.setTripLeg(trip, pts, now, IdleReturnSpeed, 150.0)
			case "leave":
				pts := w.RouteNav(cur, door)
				if len(pts) == 0 {
					pts = []Point{cur, door}
				}
				w.setTripLeg(trip, pts, now, IdleLeaveSpeed, 90.0)
			case "walk":
				dest, ok2 := w.IdleNodePoint(trip.DestNode)
				if !ok2 {
					continue
				}
				pts := w.RouteNav(cur, dest)
				if len(pts) == 0 {
					pts = []Point{cur, dest}
				}
				if trip.Activity == "drink_water" {
					if stand, sok := w.standPoint(trip.FacilityID); sok {
						leg := w.RouteNav(dest, stand)
						if len(leg) == 0 {
							leg = []Point{dest, stand}
						}
						pts = joinSegments(pts, leg, true)
					}
				}
				w.setTripLeg(trip, pts, now, IdleWalkSpeed, 90.0)
			}
			logf("station move reroute trip seat=%d id=%s mode=%s dest=%s", j, trip.SessionID, trip.Mode, trip.DestNode)
		}
	}
}

// rerouteAfterLayoutChange is called after desks, props or the visible theme
// change. Any active door walk or idle trip whose remaining polyline lost
// its whale clearance is re-routed from the whale's current position with
// the new footprint set.
func (w *World) rerouteAfterLayoutChange(now float64) {
	door := Point{X: 455, Y: 360}
	for i := 0; i < 6; i++ {
		seat := w.Seats[i]
		if seat == nil || (seat.Phase != "in" && seat.Phase != "out") {
			continue
		}
		snap := w.Walks[i]
		if snap == nil || len(snap.Points) < 2 {
			continue
		}
		p := clampF(simWalkProgress(snap.StartedAt, snap.Duration, now), 0, 1)
		cur := pointAlong(snap.Points, snap.Total, p)
		rest := routeForwardSegment(snap.Points, snap.Total, p*snap.Total, snap.Total)
		exempt := uint8(1) << uint(i)
		if w.polylineWalkable(rest, exempt) {
			continue
		}
		st := &w.Stations[i]
		dest := door
		speed := 100.0
		if seat.Phase == "in" {
			dest = Point{X: st.SeatX(), Y: st.SeatY()}
			speed = 240.0
		}
		pts := w.RouteNav(cur, dest)
		if len(pts) < 2 {
			continue
		}
		total := pathTotal(pts)
		w.Walks[i] = &WalkSnapshot{Points: pts, Total: total, StartedAt: now, Duration: math.Max(1.0, total/speed*1000.0)}
		w.PhaseStarts[itoa(i)+"|"+seat.ID+"|"+seat.Phase] = now
		logf("layout change reroute %s seat=%d total=%.1f", seat.Phase, i, total)
	}
	for j, trip := range w.IdleTrips {
		if trip == nil {
			continue
		}
		if trip.Mode != "walk" && trip.Mode != "leave" && trip.Mode != "return" {
			continue
		}
		if w.tripRemainingClear(trip, now) {
			continue
		}
		cur, ok := w.IdleTripCurrentPos(j, now)
		if !ok {
			continue
		}
		var pts []Point
		switch trip.Mode {
		case "return":
			own := &w.Stations[j]
			dest := Point{X: own.SeatX(), Y: own.SeatY()}
			pts = w.RouteNav(cur, dest)
			if len(pts) >= 2 {
				w.setTripLeg(trip, pts, now, IdleReturnSpeed, 150.0)
			}
		case "leave":
			pts = w.RouteNav(cur, door)
			if len(pts) >= 2 {
				w.setTripLeg(trip, pts, now, IdleLeaveSpeed, 90.0)
			}
		case "walk":
			dest, ok2 := w.IdleNodePoint(trip.DestNode)
			if !ok2 {
				continue
			}
			pts = w.RouteNav(cur, dest)
			if trip.Activity == "drink_water" {
				if stand, sok := w.standPoint(trip.FacilityID); sok {
					leg := w.RouteNav(dest, stand)
					if len(leg) >= 2 {
						pts = joinSegments(pts, leg, true)
					}
				}
			}
			if len(pts) >= 2 {
				w.setTripLeg(trip, pts, now, IdleWalkSpeed, 90.0)
			}
		}
	}
}
