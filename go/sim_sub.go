package main

// Sub-whale lifecycle (PS Render-Subwhales / Hide-Subwhales / Clear-SubSlot):
// each seat owns 4 slots (slotKey = seat*4 + j). Children enter from the door,
// sit at their floor base while typing/waiting_approval, then play a brief
// 'done' pose and exit-run back to the door when removed from the payload.

import "math"

// subBase returns the resting floor anchor of slot j for seat i.
func (w *World) subBase(i, j int) (float64, float64) {
	st := &w.Stations[i]
	off := SubFloorOffsets[j]
	return st.SeatX() + off.X, st.SeatY() + off.Y
}

// HideSubwhales clears the four sub-whale slots of seat i.
func (w *World) HideSubwhales(i int) {
	if i < 0 || i >= 6 {
		return
	}
	for j := 0; j < 4; j++ {
		w.SubSlots[i*4+j] = nil
	}
}

// UpdateSubwhales advances the four sub-whale slots of seat i to `now` from
// the parent session's current subagents. Call it for seated seats (the
// equivalent of Render-Seated -> Render-Subwhales). On the first hydrated tick
// (SubBootstrapTick) existing children appear directly as active; later
// children run in from SubEntrance.
func (w *World) UpdateSubwhales(i int, item *Session, now float64) {
	if i < 0 || i >= 6 {
		return
	}
	activeByID := make(map[string]string, 4)
	desiredOrder := make([]string, 0, 4)
	if item != nil {
		for _, sub := range item.Subagents {
			if sub.ID == "" {
				continue
			}
			if sub.State != "typing" && sub.State != "waiting_approval" {
				continue
			}
			if _, seen := activeByID[sub.ID]; !seen {
				activeByID[sub.ID] = sub.State
				desiredOrder = append(desiredOrder, sub.ID)
			}
		}
	}
	present := make(map[string]bool, 4)
	for j := 0; j < 4; j++ {
		if slot := w.SubSlots[i*4+j]; slot != nil && slot.ID != "" {
			present[slot.ID] = true
		}
	}
	for j := 0; j < 4; j++ {
		slotKey := i*4 + j
		slot := w.SubSlots[slotKey]
		baseX, baseY := w.subBase(i, j)
		if slot == nil {
			nextID := ""
			for _, wanted := range desiredOrder {
				if !present[wanted] {
					nextID = wanted
					break
				}
			}
			if nextID == "" {
				continue
			}
			present[nextID] = true
			slot = &SubSlot{ID: nextID, Phase: "active", State: activeByID[nextID], StartedAt: now}
			if !w.SubBootstrapTick {
				slot.Phase = "enter"
				slot.FromX = SubEntranceX
				slot.FromY = SubEntranceY
				slot.ToX = baseX
				slot.ToY = baseY
				dist := math.Hypot(slot.ToX-slot.FromX, slot.ToY-slot.FromY)
				slot.Duration = math.Max(120.0, dist/SubEnterSpeed*1000.0)
			}
			w.SubSlots[slotKey] = slot
		}

		if state, ok := activeByID[slot.ID]; ok {
			slot.State = state
			if slot.Phase == "enter" {
				elapsed := now - slot.StartedAt
				if elapsed < slot.Duration {
					// Still walking in; the renderer interpolates from/to.
					continue
				}
			}
			slot.Phase = "active"
			continue
		}

		// The child left the active payload: brief done pose, then exit_run.
		if slot.Phase == "active" || slot.Phase == "enter" {
			if slot.Phase == "enter" {
				elapsed := now - slot.StartedAt
				p := 1.0
				if slot.Duration > 0 {
					p = clampF(elapsed/slot.Duration, 0, 1)
				}
				slot.FromX = slot.FromX + (slot.ToX-slot.FromX)*p
				slot.FromY = slot.FromY + (slot.ToY-slot.FromY)*p
			} else {
				slot.FromX = baseX
				slot.FromY = baseY
			}
			slot.Phase = "done"
			slot.StartedAt = now
		}
		if slot.Phase == "done" {
			elapsed := now - slot.StartedAt
			if elapsed < SubDoneMs {
				continue
			}
			slot.Phase = "exit"
			slot.StartedAt = now
			slot.ToX = SubEntranceX
			slot.ToY = SubEntranceY
			dist := math.Hypot(slot.ToX-slot.FromX, slot.ToY-slot.FromY)
			slot.Duration = math.Max(150.0, dist/SubExitSpeed*1000.0)
		}
		if slot.Phase == "exit" {
			elapsed := now - slot.StartedAt
			if elapsed < slot.Duration {
				continue
			}
			w.SubSlots[slotKey] = nil
		}
	}
}
