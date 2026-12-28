package main

// Idle (off-duty) whale state machine: deterministic decisions driven by
// idleRoll, the idle_routes.json node network, dynamic station/visit anchors,
// drink/chat/nap stays, returns and leaving. Mirrors PS §5 functions
// (Start-IdleTrip .. Update-IdleLeave, Test-IdleChatTargetSpeaking).

import "math"

// isDynamicIdleNode reports whether key is a station node (s0..s5) or a chat
// visit spot (visit0..visit5), whose live positions follow the stations.
func isDynamicIdleNode(key string) bool {
	if len(key) == 2 && key[0] == 's' && key[1] >= '0' && key[1] <= '5' {
		return true
	}
	if len(key) == 6 && key[:5] == "visit" && key[5] >= '0' && key[5] <= '5' {
		return true
	}
	return false
}

// stationsAtDefaultLayout reports whether all six stations sit at their
// original anchors (so pre-baked static routes remain valid).
func (w *World) stationsAtDefaultLayout() bool {
	for i := 0; i < 6 && i < len(stationDefaults); i++ {
		st := &w.Stations[i]
		if math.Abs(st.DeskX-stationDefaults[i].DeskX) > 0.001 || math.Abs(st.DeskY-stationDefaults[i].DeskY) > 0.001 {
			return false
		}
	}
	return true
}

// IdleNodePoint / GetIdleNodePoint return the live position of a network node.
// s0..s5 follow the station seats; visit0..5 follow seat + visitOffsets.
func (w *World) IdleNodePoint(key string) (Point, bool) {
	if w.IdleNetwork == nil {
		return Point{}, false
	}
	if _, ok := w.IdleNetwork.Nodes[key]; !ok {
		return Point{}, false
	}
	if len(key) == 2 && key[0] == 's' && key[1] >= '0' && key[1] <= '5' {
		st := &w.Stations[int(key[1]-'0')]
		return Point{X: st.SeatX(), Y: st.SeatY()}, true
	}
	if len(key) == 6 && key[:5] == "visit" && key[5] >= '0' && key[5] <= '5' {
		i := int(key[5] - '0')
		st := &w.Stations[i]
		off := visitOffsets[i]
		return Point{X: st.SeatX() + off.X, Y: st.SeatY() + off.Y}, true
	}
	return w.IdleNetwork.Nodes[key], true
}

func (w *World) GetIdleNodePoint(key string) (Point, bool) { return w.IdleNodePoint(key) }

// IdleRoutePoints returns the polyline from node `fromKey` to `toKey`.
// Default layout with only static endpoints uses the pre-baked table verbatim
// (PS parity); any station/visit endpoint or moved layout re-routes live
// through RouteNav so the path cannot cut through moved furniture.
func (w *World) IdleRoutePoints(fromKey, toKey string) []Point {
	net := w.IdleNetwork
	if net == nil {
		return nil
	}
	fromMap := net.Routes[fromKey]
	if fromMap == nil {
		return nil
	}
	pts := fromMap[toKey]
	if len(pts) < 1 {
		return nil
	}
	if !isDynamicIdleNode(fromKey) && !isDynamicIdleNode(toKey) && w.stationsAtDefaultLayout() {
		// Trust the pre-baked corridor only while nothing was dragged onto it.
		if !polylineHitsBoxes(pts, w.movedObstacleBoxes()) {
			out := make([]Point, len(pts))
			copy(out, pts)
			return out
		}
	}
	a, okA := w.IdleNodePoint(fromKey)
	b, okB := w.IdleNodePoint(toKey)
	if !okA || !okB {
		out := make([]Point, len(pts))
		copy(out, pts)
		return out
	}
	out := w.RouteNav(a, b)
	if len(out) == 0 {
		out = []Point{a, b}
	}
	return out
}

func (w *World) GetIdleRoutePoints(fromKey, toKey string) []Point {
	return w.IdleRoutePoints(fromKey, toKey)
}

// GetIdleNearestNodeKey returns the nearest node (live positions) using the
// deterministic NodeOrder for ties. Empty string when no network.
func (w *World) GetIdleNearestNodeKey(x, y float64) string {
	net := w.IdleNetwork
	if net == nil {
		return ""
	}
	bestKey := ""
	bestD := math.MaxFloat64
	for _, nk := range net.NodeOrder {
		np, ok := w.IdleNodePoint(nk)
		if !ok {
			continue
		}
		dx := np.X - x
		dy := np.Y - y
		d := dx*dx + dy*dy
		if d < bestD {
			bestD = d
			bestKey = nk
		}
	}
	return bestKey
}

type idleDrinkPlan struct {
	Points     []Point
	Total      float64
	Gateway    string
	FacilityID string
	Stand      Point
}

// GetIdleDrinkRoute plans a drink trip from `fromKey` to the facility's live
// stand point: route to the nearest network gateway, then RouteNav the final
// gateway->stand leg and append it without duplicating the joint.
func (w *World) GetIdleDrinkRoute(fromKey, facilityID string) (*idleDrinkPlan, bool) {
	if w.IdleNetwork == nil {
		return nil, false
	}
	stand, ok := w.standPoint(facilityID)
	if !ok {
		return nil, false
	}
	gateway := w.GetIdleNearestNodeKey(stand.X, stand.Y)
	if gateway == "" {
		return nil, false
	}
	base := w.IdleRoutePoints(fromKey, gateway)
	if len(base) < 1 {
		return nil, false
	}
	pts := make([]Point, 0, len(base)+2)
	pts = append(pts, base...)
	last := pts[len(pts)-1]
	if math.Abs(last.X-stand.X)+math.Abs(last.Y-stand.Y) > 0.5 {
		leg := w.RouteNav(last, stand)
		if len(leg) == 0 {
			leg = []Point{last, stand}
		}
		pts = joinSegments(pts, leg, true)
	}
	return &idleDrinkPlan{Points: pts, Total: pathTotal(pts), Gateway: gateway, FacilityID: facilityID, Stand: stand}, true
}

// StartIdleDrinkTrip rolls the facility preference (64% water cooler) and
// starts walking; returns false without modifying the trip when no plan exists.
func (w *World) StartIdleDrinkTrip(trip *IdleTrip, now float64) bool {
	if trip == nil {
		return false
	}
	preferred := [2]string{"water_cooler", "coffee_machine"}
	facRoll := idleRoll(trip.SessionID, trip.Serial, trip.Step, "drink_facility")
	trip.Step++
	if facRoll >= 0.64 {
		preferred = [2]string{"coffee_machine", "water_cooler"}
	}
	for _, fid := range preferred {
		plan, ok := w.GetIdleDrinkRoute(trip.Node, fid)
		if !ok || plan == nil {
			continue
		}
		trip.Mode = "walk"
		trip.Activity = "drink_water"
		trip.FacilityID = plan.FacilityID
		trip.DestNode = plan.Gateway
		trip.Points = plan.Points
		trip.Total = plan.Total
		trip.StartedAt = now
		trip.Duration = math.Max(90.0, plan.Total/IdleWalkSpeed*1000.0)
		logf("idle drink start visitor=%s facility=%s stand=%d,%d gateway=%s dist=%d",
			trip.SessionID, trip.FacilityID, int(plan.Stand.X), int(plan.Stand.Y), plan.Gateway, int(plan.Total))
		return true
	}
	return false
}

// UpdateIdleNeeds drifts energy down and thirst up since the last update.
func UpdateIdleNeeds(trip *IdleTrip, now float64) {
	if trip == nil {
		return
	}
	if trip.NeedsAt == 0 {
		if trip.Energy == 0 {
			trip.Energy = 0.7
		}
		if trip.Thirst == 0 {
			trip.Thirst = 0.4
		}
		trip.NeedsAt = now
		return
	}
	elapsedMs := now - trip.NeedsAt
	if elapsedMs < 0 {
		elapsedMs = 0
	}
	if elapsedMs <= 0 {
		return
	}
	dtSec := elapsedMs / 1000.0
	trip.NeedsAt = now
	trip.Energy = clampF(trip.Energy-dtSec*0.0065, 0.0, 1.0)
	trip.Thirst = clampF(trip.Thirst+dtSec*0.0075, 0.0, 1.0)
}

// CompleteIdleActivity applies the recovery effects of a finished stay.
func CompleteIdleActivity(trip *IdleTrip) {
	if trip == nil {
		return
	}
	switch trip.Activity {
	case "drink_water":
		trip.Thirst = math.Max(0.05, trip.Thirst*0.18)
		trip.Energy = math.Min(1.0, trip.Energy+0.04)
	case "nap_lounge":
		trip.Energy = math.Min(1.0, trip.Energy+0.58)
		trip.Thirst = math.Min(1.0, trip.Thirst+0.06)
	case "chat":
		trip.Energy = math.Max(0.0, trip.Energy-0.02)
	}
}

// SelectIdleActivity picks wander / drink_water / nap_lounge / chat using the
// personality weights, current needs and the deterministic activity roll.
func (w *World) SelectIdleActivity(trip *IdleTrip) string {
	if trip == nil {
		return ""
	}
	persona, ok := IdlePersonas[trip.Personality]
	if !ok {
		return ""
	}
	keys := [4]string{"wander", "drink_water", "nap_lounge", "chat"}
	energyNow := trip.Energy
	thirstNow := trip.Thirst
	eligible := make([]string, 0, 4)
	weights := make([]float64, 0, 4)
	total := 0.0
	for idx, key := range keys {
		if key != "wander" && key == trip.LastActivity {
			continue
		}
		var drive float64
		switch key {
		case "wander":
			drive = 0.78 + 0.72*energyNow
		case "drink_water":
			drive = 0.35 + 1.80*thirstNow
		case "nap_lounge":
			drive = 0.25 + 2.00*(1.0-energyNow)
		case "chat":
			drive = 0.45 + 0.80*energyNow + 0.35*(1.0-thirstNow)
		}
		weight := persona.Weights[idx] * drive
		if weight > 0.0 {
			eligible = append(eligible, key)
			weights = append(weights, weight)
			total += weight
		}
	}
	roll := idleRoll(trip.SessionID, trip.Serial, trip.Step, "activity")
	trip.Step++
	acc := 0.0
	for j := range eligible {
		acc += weights[j]
		if roll < acc/total || j == len(eligible)-1 {
			return eligible[j]
		}
	}
	if len(eligible) > 0 {
		return eligible[0]
	}
	return ""
}

// GetIdleWanderNode picks a scenic loop node (never the current node).
func (w *World) GetIdleWanderNode(trip *IdleTrip) string {
	if trip == nil || w.IdleNetwork == nil {
		return ""
	}
	loopKeys := w.IdleNetwork.LoopKeys
	n := len(loopKeys)
	if n == 0 {
		return ""
	}
	roll := idleRoll(trip.SessionID, trip.Serial, trip.Step, "wander_node")
	idx := int(math.Floor(roll*float64(n))) % n
	nodeKey := loopKeys[idx]
	if nodeKey == trip.Node {
		idx = (idx + 1) % n
		nodeKey = loopKeys[idx]
	}
	trip.Step++
	return nodeKey
}

// SetIdleWalkTo starts a walk/leave leg toward destKey using trip.Node as the
// source node. Returns false (trip untouched) when no route exists.
func (w *World) SetIdleWalkTo(trip *IdleTrip, destKey, activity string, now float64) bool {
	if trip == nil {
		return false
	}
	routePoints := w.IdleRoutePoints(trip.Node, destKey)
	if len(routePoints) < 1 {
		return false
	}
	routeTotal := pathTotal(routePoints)
	speed := IdleWalkSpeed
	mode := "walk"
	if activity == "leave" {
		speed = IdleLeaveSpeed
		mode = "leave"
	}
	trip.Mode = mode
	trip.Activity = activity
	trip.DestNode = destKey
	trip.Points = routePoints
	trip.Total = routeTotal
	trip.StartedAt = now
	trip.Duration = math.Max(90.0, routeTotal/speed*1000.0)
	return true
}

// StartIdleNextDecision picks the next activity (or heads out when the budget
// is spent) and starts the corresponding leg.
func (w *World) StartIdleNextDecision(trip *IdleTrip, now float64) bool {
	if trip == nil {
		return false
	}
	net := w.IdleNetwork
	if net == nil {
		return false
	}
	UpdateIdleNeeds(trip, now)
	if now-trip.TripStartAt >= trip.BudgetMs {
		logf("idle budget spent -> heading out seat=%s personality=%s elapsedMs=%d nowMs=%d",
			trip.SessionID, trip.Personality, int(now-trip.TripStartAt), int(now))
		return w.SetIdleWalkTo(trip, net.DoorKey, "leave", now)
	}
	activity := w.SelectIdleActivity(trip)
	destKey := ""
	switch activity {
	case "wander":
		destKey = w.GetIdleWanderNode(trip)
	case "drink_water":
		if w.StartIdleDrinkTrip(trip, now) {
			trip.LastActivity = "drink_water"
			return true
		}
		activity = "wander"
		destKey = w.GetIdleWanderNode(trip)
	case "chat":
		busyTargets := make(map[int]bool)
		for _, other := range w.IdleTrips {
			if other == nil || other.SessionID == trip.SessionID {
				continue
			}
			if other.Activity == "chat" && (other.Mode == "walk" || other.Mode == "stay") {
				busyTargets[other.ChatTargetSeat] = true
			}
		}
		targets := make([]int, 0, 6)
		for seatIdx := 0; seatIdx < 6; seatIdx++ {
			if seatIdx == trip.SeatIndex {
				continue
			}
			if busyTargets[seatIdx] {
				continue
			}
			targetSeat := w.Seats[seatIdx]
			if targetSeat == nil || targetSeat.Phase != "at" {
				continue
			}
			if targetSeat.ID == trip.SessionID {
				continue
			}
			targetItem := w.SessionByID[targetSeat.ID]
			if targetItem == nil {
				continue
			}
			if !TestWorkingState(targetItem.EffectiveState()) {
				continue
			}
			targets = append(targets, seatIdx)
		}
		if len(targets) > 0 {
			targetRoll := idleRoll(trip.SessionID, trip.Serial, trip.Step, "chat_target")
			trip.Step++
			targetSeatIdx := targets[int(math.Floor(targetRoll*float64(len(targets))))%len(targets)]
			scriptRoll := idleRoll(trip.SessionID, trip.Serial, trip.Step, "chat_script")
			trip.Step++
			scriptCount := len(IdleChatScripts)
			chosenScript := 0
			if scriptCount > 0 {
				chosenScript = int(math.Floor(scriptRoll*float64(scriptCount))) % scriptCount
				if scriptCount > 1 && trip.LastChatScript == chosenScript {
					chosenScript = (chosenScript + 1) % scriptCount
				}
			}
			trip.ChatTargetSeat = targetSeatIdx
			trip.ChatScriptIndex = chosenScript
			destKey = "visit" + itoa(targetSeatIdx)
		} else {
			activity = "wander"
			destKey = w.GetIdleWanderNode(trip)
		}
	default: // nap_lounge (and any unknown activity)
		napKeys := net.NapKeys
		n := len(napKeys)
		if n == 0 {
			return false
		}
		roll := idleRoll(trip.SessionID, trip.Serial, trip.Step, "nap_node")
		trip.Step++
		nidx := int(math.Floor(roll*float64(n))) % n
		destKey = napKeys[nidx]
		if destKey == trip.Node {
			nidx = (nidx + 1) % n
			destKey = napKeys[nidx]
		}
	}
	if destKey == "" {
		return false
	}
	if w.SetIdleWalkTo(trip, destKey, activity, now) {
		trip.LastActivity = activity
		if activity == "chat" {
			logf("idle chat target seat=%d visitor=%s script=%d", trip.ChatTargetSeat, trip.SessionID, trip.ChatScriptIndex)
		}
		return true
	}
	return false
}

// EnterIdleStay switches the trip to its stay phase at the current leg's end.
func (w *World) EnterIdleStay(trip *IdleTrip, activity string, now float64) {
	if trip == nil {
		return
	}
	UpdateIdleNeeds(trip, now)
	trip.StayStartAt = now
	if activity == "chat" {
		trip.Mode = "stay"
		trip.StayAnim = "walk_idle"
		trip.StayLabel = "闲聊中"
		if n := len(trip.Points); n > 0 {
			p := trip.Points[n-1]
			trip.StayAt = &p
		} else {
			trip.StayAt = nil
		}
		script := idleChatScriptFor(trip)
		trip.ChatLineCount = len(script)
		trip.LastChatScript = trip.ChatScriptIndex
		trip.ChatStartAt = now
		trip.StayUntil = now + float64(trip.ChatLineCount)*IdleChatLineMs
		logf("idle chat start visitor=%s targetSeat=%d script=%d nowMs=%d",
			trip.SessionID, trip.ChatTargetSeat, trip.ChatScriptIndex, int(now))
		return
	}
	persona, ok := IdlePersonas[trip.Personality]
	if !ok {
		persona = Persona{}
	}
	roll := idleRoll(trip.SessionID, trip.Serial, trip.Step, "stay_"+activity)
	trip.Step++
	var stayMin, stayMax float64
	if activity == "drink_water" {
		trip.Mode = "stay"
		trip.StayAnim = "drink_water"
		drinkLabel := "接水中"
		if def, ok := PropDefs[trip.FacilityID]; ok && def.DrinkLabel != "" {
			drinkLabel = def.DrinkLabel
		}
		trip.StayLabel = drinkLabel
		stayMin, stayMax = persona.DrinkMsMin, persona.DrinkMsMax
	} else {
		trip.Mode = "stay"
		trip.StayAnim = "nap_lounge"
		trip.StayLabel = "打盹中"
		stayMin, stayMax = persona.NapMsMin, persona.NapMsMax
	}
	if n := len(trip.Points); n > 0 {
		p := trip.Points[n-1]
		trip.StayAt = &p
	} else {
		trip.StayAt = nil
	}
	trip.StayUntil = now + stayMin + roll*(stayMax-stayMin)
	logf("idle stay activity=%s visitor=%s nowMs=%d untilMs=%d", activity, trip.SessionID, int(now), int(trip.StayUntil))
}

// idleChatScriptFor returns the current dialogue script for a trip (mod len).
func idleChatScriptFor(trip *IdleTrip) []ChatLine {
	n := len(IdleChatScripts)
	if trip == nil || n == 0 {
		return nil
	}
	idx := trip.ChatScriptIndex % n
	if idx < 0 {
		idx += n
	}
	return IdleChatScripts[idx]
}

// idleChatLineIndexFor mirrors the bubble clamp algorithm.
func idleChatLineIndexFor(trip *IdleTrip, scriptLen int, now float64) int {
	lineIdx := int(math.Floor((now - trip.ChatStartAt) / IdleChatLineMs))
	if lineIdx < 0 {
		lineIdx = 0
	}
	if lineIdx >= scriptLen {
		lineIdx = scriptLen - 1
	}
	return lineIdx
}

// IdleChatLine returns the dialogue line a chatting trip is showing at `now`.
func (w *World) IdleChatLine(trip *IdleTrip, now float64) (ChatLine, bool) {
	script := idleChatScriptFor(trip)
	if len(script) == 0 {
		return ChatLine{}, false
	}
	return script[idleChatLineIndexFor(trip, len(script), now)], true
}

// IdleTripCurrentPos returns the current native position of seat i's idle
// whale (PS Get-IdleTripCurrentPos); false when there is no trip/position.
func (w *World) IdleTripCurrentPos(i int, now float64) (Point, bool) {
	trip := w.IdleTrips[i]
	if trip == nil {
		return Point{}, false
	}
	switch trip.Mode {
	case "stay", "wake", "look":
		if trip.StayAt == nil {
			return Point{}, false
		}
		return *trip.StayAt, true
	}
	if len(trip.Points) < 1 {
		return Point{}, false
	}
	elapsed := now - trip.StartedAt
	if elapsed < 0 {
		elapsed = 0
	}
	p := 1.0
	if trip.Duration > 0 {
		p = elapsed / trip.Duration
		if p > 1.0 {
			p = 1.0
		}
	}
	return pointAlong(trip.Points, trip.Total, p), true
}

// TestIdleChatTargetSpeaking reports whether a seated chat target is currently
// on a "target" line of some visitor's dialogue (drives chat_respond).
func (w *World) TestIdleChatTargetSpeaking(seatIdx int, now float64) bool {
	for _, trip := range w.IdleTrips {
		if trip == nil || trip.Mode != "stay" || trip.Activity != "chat" {
			continue
		}
		if trip.ChatTargetSeat != seatIdx {
			continue
		}
		if now >= trip.StayUntil {
			continue
		}
		script := idleChatScriptFor(trip)
		if len(script) == 0 {
			continue
		}
		line := script[idleChatLineIndexFor(trip, len(script), now)]
		if line.Who == "target" {
			return true
		}
	}
	return false
}

// hideIdleChatBubble / hideIdleEmote are no-ops: idle bubble/emote visuals are
// derived by the renderer from IdleTrips and cleared when a trip leaves chat/stay.
func (w *World) hideIdleChatBubble(i int) {}
func (w *World) hideIdleEmote(i int)      {}

// UpdateIdleTrip advances seat i's idle trip state machine (mode transitions).
// Rendering is derived from the trip fields by the renderer. At most 8 loop
// iterations per call, like the PS guard.
func (w *World) UpdateIdleTrip(i int, seat *Seat, now float64) {
	trip := w.IdleTrips[i]
	if trip == nil {
		return
	}
	title := "未命名会话"
	if item := w.SessionByID[seat.ID]; item != nil && item.Title != "" {
		title = item.Title
	}
	for guard := 0; guard < 8; guard++ {
		switch trip.Mode {
		case "return":
			p := simWalkProgress(trip.StartedAt, trip.Duration, now)
			if p >= 1.0 {
				delete(w.IdleTrips, i)
				seat.Phase = "at"
				if w.Seats[i] != nil {
					w.Seats[i].Phase = "at"
				}
				return
			}
			return
		case "look":
			if now >= trip.LookUntil {
				if !w.StartIdleNextDecision(trip, now) {
					w.SetIdleWalkTo(trip, w.IdleNetwork.doorKey(), "leave", now)
				}
				continue
			}
			return
		case "wake":
			wakeElapsed := now - trip.WakeStartedAt
			if wakeElapsed < 0 {
				wakeElapsed = 0
			}
			if wakeElapsed >= IdleWakeMs {
				if !w.StartIdleNextDecision(trip, now) {
					w.SetIdleWalkTo(trip, w.IdleNetwork.doorKey(), "leave", now)
				}
				continue
			}
			return
		case "stay":
			if now >= trip.StayUntil {
				w.hideIdleEmote(i)
				CompleteIdleActivity(trip)
				if trip.Activity == "chat" {
					w.hideIdleChatBubble(i)
					logf("idle chat finished visitor=%s", trip.SessionID)
				}
				if trip.Activity == "nap_lounge" {
					// One-shot 800ms wake stretch, timed from the stay end.
					trip.Mode = "wake"
					trip.WakeStartedAt = trip.StayUntil
					continue
				}
				if !w.StartIdleNextDecision(trip, now) {
					w.SetIdleWalkTo(trip, w.IdleNetwork.doorKey(), "leave", now)
				}
				continue
			}
			if trip.Activity == "chat" {
				targetIdx := trip.ChatTargetSeat
				var targetSeat *Seat
				if targetIdx >= 0 && targetIdx < 6 {
					targetSeat = w.Seats[targetIdx]
				}
				var targetItem *Session
				if targetSeat != nil {
					targetItem = w.SessionByID[targetSeat.ID]
				}
				stillListening := targetSeat != nil && targetSeat.Phase == "at" && targetItem != nil &&
					TestWorkingState(targetItem.EffectiveState())
				if !stillListening {
					w.hideIdleChatBubble(i)
					if !w.StartIdleNextDecision(trip, now) {
						w.SetIdleWalkTo(trip, w.IdleNetwork.doorKey(), "leave", now)
					}
					continue
				}
				return
			}
			return
		case "walk", "leave":
			p := simWalkProgress(trip.StartedAt, trip.Duration, now)
			if p >= 1.0 {
				arrivedActivity := trip.Activity
				trip.Node = trip.DestNode
				if trip.Mode == "leave" {
					logf("idle whale left office seat=%d id=%s personality=%s title=%s nowMs=%d",
						i, seat.ID, trip.Personality, title, int(now))
					delete(w.IdleTrips, i)
					w.Seats[i] = nil
					w.hideSeat(i)
					return
				}
				switch arrivedActivity {
				case "drink_water", "nap_lounge", "chat":
					w.EnterIdleStay(trip, arrivedActivity, now)
					continue
				case "wander":
					lookRoll := idleRoll(trip.SessionID, trip.Serial, trip.Step, "look")
					trip.Step++
					trip.Mode = "look"
					if n := len(trip.Points); n > 0 {
						p := trip.Points[n-1]
						trip.StayAt = &p
					}
					trip.LookUntil = now + 700.0 + lookRoll*900.0
					continue
				default:
					delete(w.IdleTrips, i)
					w.Seats[i] = nil
					w.hideSeat(i)
					return
				}
			}
			return
		default:
			return
		}
	}
}

// idleDoorKey returns the network's door key (fallback "door").
func (net *IdleNetwork) doorKey() string {
	if net != nil && net.DoorKey != "" {
		return net.DoorKey
	}
	return "door"
}

// StartIdleTrip begins an off-duty excursion for seat i (PS Start-IdleTrip).
// The serial counter is consumed even when no route can be planned.
func (w *World) StartIdleTrip(i int, seat *Seat, now float64) bool {
	if w.IdleNetwork == nil || seat == nil {
		return false
	}
	w.ensureSimMaps()
	sid := seat.ID
	personality := GetIdlePersonality(sid)
	persona, ok := IdlePersonas[personality]
	if !ok {
		return false
	}
	serial := w.IdleTripSerials[sid] + 1
	w.IdleTripSerials[sid] = serial
	budget := persona.BudgetMinMs + idleRoll(sid, serial, 0, "budget")*(persona.BudgetMaxMs-persona.BudgetMinMs)
	energyStart := 0.55 + idleRoll(sid, serial, 0, "energy")*0.35
	thirstStart := 0.22 + idleRoll(sid, serial, 0, "thirst")*0.36
	trip := &IdleTrip{
		SessionID:       sid,
		Personality:     personality,
		Serial:          serial,
		Step:            0,
		SeatIndex:       i,
		ChatTargetSeat:  -1,
		ChatScriptIndex: 0,
		LastChatScript:  -1,
		Energy:          energyStart,
		Thirst:          thirstStart,
		NeedsAt:         now,
		TripStartAt:     now,
		StartedAt:       now,
		BudgetMs:        budget,
		Node:            "s" + itoa(i),
		Mode:            "idle",
		Duration:        1.0,
	}
	if !w.StartIdleNextDecision(trip, now) {
		return false
	}
	w.IdleTrips[i] = trip
	seat.Phase = "away"
	logf("idle trip start seat=%d id=%s personality=%s serial=%d budgetMs=%d", i, sid, personality, serial, int(budget))
	return true
}

// StartIdleReturn sends an away whale back to its seat (to the live s_i node).
func (w *World) StartIdleReturn(i int, seat *Seat, now float64) {
	trip := w.IdleTrips[i]
	if trip == nil || trip.Mode == "return" {
		return
	}
	w.hideIdleChatBubble(i)
	w.hideIdleEmote(i)
	goal := "s" + itoa(i)
	points := trip.Points
	total := trip.Total
	elapsed := now - trip.StartedAt
	if elapsed < 0 {
		elapsed = 0
	}
	p := 1.0
	if trip.Duration > 0 {
		p = elapsed / trip.Duration
		if p > 1.0 {
			p = 1.0
		}
	}
	dist := p * total
	if trip.Mode == "stay" || trip.Mode == "wake" || trip.Mode == "look" {
		dist = total
	}
	startNode := trip.Node
	destNode := trip.DestNode
	type candidate struct {
		pts []Point
		len float64
	}
	candidates := make([]candidate, 0, 2)
	// A: walk back along the current leg to its start node, then network home.
	if routeA := w.IdleRoutePoints(startNode, goal); len(routeA) >= 1 {
		segA := routeForwardSegment(points, total, 0.0, dist)
		revA := make([]Point, 0, len(segA))
		for k := len(segA) - 1; k >= 0; k-- {
			revA = append(revA, segA[k])
		}
		fullA := joinSegments(revA, routeA, true)
		candidates = append(candidates, candidate{fullA, pathTotal(fullA)})
	}
	// B: finish the current leg to destNode, then network home.
	if routeB := w.IdleRoutePoints(destNode, goal); len(routeB) >= 1 {
		segB := routeForwardSegment(points, total, dist, total)
		fullB := joinSegments(segB, routeB, true)
		candidates = append(candidates, candidate{fullB, pathTotal(fullB)})
	}
	if len(candidates) == 0 {
		return
	}
	best := candidates[0]
	for _, cand := range candidates[1:] {
		if cand.len < best.len {
			best = cand
		}
	}
	back := best.pts
	if len(back) < 2 {
		curPos, ok1 := w.IdleTripCurrentPos(i, now)
		seatPoint, ok2 := w.IdleNodePoint(goal)
		if !ok1 || !ok2 {
			return
		}
		back = []Point{curPos, seatPoint}
	}
	trip.Mode = "return"
	trip.Activity = "return"
	trip.Points = back
	trip.Total = pathTotal(back)
	trip.StartedAt = now
	trip.Duration = math.Max(150.0, trip.Total/IdleReturnSpeed*1000.0)
	seat.Phase = "return"
	if w.Seats[i] != nil {
		w.Seats[i].Phase = "return"
	}
}

// UpdateIdleLeave releases seat i immediately: the whale is recalled off-screen
// (evicted while away, or its session vanished from the state file).
func (w *World) UpdateIdleLeave(i int, seat *Seat, now float64) {
	w.hideIdleChatBubble(i)
	delete(w.IdleTrips, i)
	if i >= 0 && i < 6 {
		w.Seats[i] = nil
	}
	w.hideSeat(i)
}
