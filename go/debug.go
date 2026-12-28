package main

import (
	"math"
	"os"
	"path/filepath"
	"strings"
)

// runDebugRender mirrors the -DebugRenderPath flow of the PowerShell script:
// no window, no tray, deterministic clock injection, output 1039x756 PNG
// (= 259.75x189 DIP at 384 DPI / 4x).
func runDebugRender(w *World) int {
	logf("debug render to %s", w.Cfg.DebugRenderPath)
	w.ReadStateFile()
	w.LastTickMs = nowMs()
	if w.Cfg.DebugTravel {
		w.Hydrated = true
	}
	debugNow := w.Cfg.DebugNowMs
	if debugNow < 0 {
		debugNow = nowMs()
	}
	finalNow := debugNow
	w.UpdateSimulation(debugNow)

	if w.Cfg.DebugTravel {
		w.UpdateDoorAnimation(nowMs() + 250.0)
		realNow := nowMs()
		w.UpdateSimulation(realNow)
		finalNow = realNow
	}
	if w.Cfg.DebugLeaveAtMs >= 0 {
		for _, s := range w.Sessions {
			s.Subagents = nil
		}
		w.UpdateSimulation(debugNow)
		leave := w.Cfg.DebugLeaveAtMs
		if leave > 0 {
			stepDone := math.Min(leave, SubDoneMs)
			w.UpdateSimulation(debugNow + stepDone)
			if leave > stepDone {
				w.UpdateSimulation(debugNow + leave)
			}
		}
		finalNow = debugNow + leave + 200.0
		w.UpdateSimulation(finalNow)
	}
	if w.Cfg.DebugIdleAfterMs >= 0 {
		keep := map[string]bool{}
		for _, id := range strings.Split(w.Cfg.DebugIdleWorkingIDs, ",") {
			if id != "" {
				keep[id] = true
			}
		}
		var active []string
		for _, s := range w.Sessions {
			if keep[s.ID] {
				s.State = "running"
				active = append(active, s.ID)
			} else {
				s.State = "idle"
			}
		}
		w.ActiveIDs = active
		w.UpdateSimulation(debugNow)
		finalNow = debugNow
		idleSteps := int(math.Ceil(w.Cfg.DebugIdleAfterMs / 200.0))
		for step := 1; step <= idleSteps; step++ {
			finalNow = debugNow + float64(step)*200.0
			w.UpdateSimulation(finalNow)
		}
	}
	if w.Cfg.DebugDecorMode {
		w.DecorMode = true
	}

	canvas := w.ComposeFrame(finalNow, 4.0)
	if canvas == nil {
		logf("debug render failed: nil canvas")
		return 1
	}
	if dir := filepath.Dir(w.Cfg.DebugRenderPath); dir != "" {
		_ = os.MkdirAll(dir, 0o755)
	}
	if err := canvas.savePNG(w.Cfg.DebugRenderPath); err != nil {
		logf("debug render save failed: %v", err)
		return 1
	}
	logf("debug render done (%dx%d)", canvas.W, canvas.H)
	return 0
}
