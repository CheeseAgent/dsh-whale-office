package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEffectiveStateWithSubagents(t *testing.T) {
	cases := []struct {
		name string
		s    *Session
		want string
	}{
		{"idle with typing child", &Session{State: "idle", Subagents: []Subagent{{ID: "a", State: "typing"}}}, "running"},
		{"idle with waiting child", &Session{State: "idle", Subagents: []Subagent{{ID: "a", State: "waiting_approval"}}}, "running"},
		{"idle with only unknown child state", &Session{State: "idle", Subagents: []Subagent{{ID: "a", State: "done"}}}, "idle"},
		{"idle without children", &Session{State: "idle"}, "idle"},
		{"done keeps done even if child typing", &Session{State: "done", Subagents: []Subagent{{ID: "a", State: "typing"}}}, "done"},
		{"approval unchanged", &Session{State: "approval"}, "approval"},
		{"running unchanged", &Session{State: "running"}, "running"},
		{"nil session", nil, ""},
	}
	for _, tc := range cases {
		if got := tc.s.EffectiveState(); got != tc.want {
			t.Errorf("%s: EffectiveState() = %q, want %q", tc.name, got, tc.want)
		}
	}
	if !(&Session{Subagents: []Subagent{{State: "typing"}}}).HasActiveSubagents() {
		t.Errorf("HasActiveSubagents should be true for typing child")
	}
	if (&Session{Subagents: []Subagent{{State: "done"}}}).HasActiveSubagents() {
		t.Errorf("HasActiveSubagents should be false when no child is typing/waiting")
	}
}

// Regression: main agent finished (session state "idle") while sub-agents were
// still typing. The big whale used to go idle/slacking and the little
// sub-whales vanished. It must stay seated & working with its sub-whales
// visible until the children finish, then go idle normally.
func TestIdleParentWithWorkingSubagentsStaysActive(t *testing.T) {
	w := renderTestWorld(t, false)
	w.InitSimState()
	dir := t.TempDir()
	sf := filepath.Join(dir, "state.json")
	payload := `{"instanceId":"test-inst","hostPid":0,"sessions":[{"id":"parent-1","title":"主 agent","state":"idle","updatedAt":1,"subagents":[{"id":"sub-a","state":"typing"},{"id":"sub-b","state":"waiting_approval"}]}],"inputFocused":false}`
	if err := os.WriteFile(sf, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}
	w.Cfg = Config{StateFile: sf, InstanceID: "test-inst"}
	w.ReadStateFile()
	if len(w.ActiveIDs) != 1 || w.ActiveIDs[0] != "parent-1" {
		t.Fatalf("ActiveIDs = %v, want [parent-1] (idle parent with busy subagents)", w.ActiveIDs)
	}
	idx := GetPreferredSeat("parent-1")
	now := 1000.0
	// Run well past the linger cooldown (20s): the parent must not leave.
	for k := 0; k < 60; k++ {
		now += 500
		w.UpdateSimulation(now)
	}
	seat := w.Seats[idx]
	if seat == nil || seat.ID != "parent-1" || seat.Phase != "at" {
		t.Fatalf("parent seat = %+v, want {parent-1 at}; seats=%v", seat, seatIDs(w))
	}
	if st := w.ComputeSeatedState(idx, now); st != "running" {
		t.Errorf("ComputeSeatedState = %q, want running while subagents work", st)
	}
	subs := 0
	for j := 0; j < 4; j++ {
		if slot := w.SubSlots[idx*4+j]; slot != nil {
			subs++
			if slot.Phase != "active" {
				t.Errorf("sub slot %d phase = %q, want active", j, slot.Phase)
			}
		}
	}
	if subs != 2 {
		t.Errorf("sub-whale slots = %d, want 2 (typing + waiting_approval)", subs)
	}
	if len(w.IdleTrips) != 0 {
		t.Errorf("idle trips = %d, want 0 while subagents still work", len(w.IdleTrips))
	}
	// Dock view: the same parent must count as working, not be hidden.
	if k := dockKindForState(w.SessionByID["parent-1"].EffectiveState()); k != dockKindWorking {
		t.Errorf("dock kind = %d, want working(%d)", k, dockKindWorking)
	}

	// Children finish: parent is idle again → normal idle behaviour resumes.
	payload2 := `{"instanceId":"test-inst","hostPid":0,"sessions":[{"id":"parent-1","title":"主 agent","state":"idle","updatedAt":2}],"inputFocused":false}`
	if err := os.WriteFile(sf, []byte(payload2), 0o644); err != nil {
		t.Fatal(err)
	}
	w.ReadStateFile()
	if len(w.ActiveIDs) != 0 {
		t.Fatalf("ActiveIDs after children finished = %v, want none", w.ActiveIDs)
	}
	now += 500
	w.UpdateSimulation(now)
	if seat := w.Seats[idx]; seat == nil || seat.Phase != "linger" {
		t.Errorf("after subagents finished seat = %+v, want linger", seat)
	}
	if st := w.ComputeSeatedState(idx, now); st != "idle" && st != "idle_yawn" && st != "idle_sip" {
		t.Errorf("ComputeSeatedState after subagents finished = %q, want idle-ish", st)
	}
}

func TestDockShowsIdleParentWithWorkingSubagents(t *testing.T) {
	w := dockTestWorld(t)
	w.Sessions = []*Session{
		{ID: "parent-x", Title: "主", State: "idle", Subagents: []Subagent{{ID: "c1", State: "typing"}}},
		{ID: "plain-idle", Title: "闲", State: "idle"},
		{ID: "parent-wait", Title: "等", State: "idle", Subagents: []Subagent{{ID: "c2", State: "waiting_approval"}}},
	}
	w.SessionByID = map[string]*Session{}
	for _, s := range w.Sessions {
		w.SessionByID[s.ID] = s
	}
	if !w.enterDock("right", 300, 1000) {
		t.Fatalf("enterDock returned false")
	}
	if len(w.DockItems) != 2 {
		t.Fatalf("DockItems = %d, want 2 (both idle parents with busy children)", len(w.DockItems))
	}
	for _, it := range w.DockItems {
		if it.SessionID == "plain-idle" {
			t.Errorf("truly idle session should not be docked")
		}
		if it.Kind != dockKindWorking {
			t.Errorf("item %s kind = %d, want working", it.SessionID, it.Kind)
		}
	}
}
