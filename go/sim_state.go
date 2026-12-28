package main

// State-file polling with PowerShell-compatible lenient coercion (sim-spec
// §1.2/§1.3). The file is parsed only when its mtime/size signature changes,
// and the signature is committed only after a successful parse + instance
// match so a half-written JSON is retried on the next tick.

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// ReadStateFile loads the host-written state JSON into World.Sessions etc.
func (w *World) ReadStateFile() {
	path := w.Cfg.StateFile
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		return
	}
	sig := fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
	if sig == w.LastStateSig {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		logf("state read failed: %v", err)
		return
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
	}
	var payloadAny any
	if err := json.Unmarshal(raw, &payloadAny); err != nil {
		logf("state read failed: %v", err)
		return
	}
	// PowerShell: `if (-not $payload) { return }` (null/false/0/""/[]).
	if !psTruthy(payloadAny) {
		return
	}
	payload, _ := payloadAny.(map[string]any)
	if payload != nil {
		if idv, ok := payload["instanceId"]; ok && psTruthy(idv) {
			if psString(idv) != w.Cfg.InstanceID {
				logf("state instanceId mismatch; exiting old pet")
				w.RequestQuit()
				return
			}
		}
	}

	sessions := make([]*Session, 0, 8)
	if payload != nil {
		if sv, ok := payload["sessions"]; ok && psTruthy(sv) {
			var items []any
			if arr, ok := sv.([]any); ok {
				items = arr
			} else {
				items = []any{sv}
			}
			for _, it := range items {
				m, ok := it.(map[string]any)
				if !ok {
					continue
				}
				entry := &Session{
					ID:        psString(m["id"]),
					Title:     psString(m["title"]),
					State:     psString(m["state"]),
					UpdatedAt: psFloat(m["updatedAt"]),
				}
				if subv, ok := m["subagents"]; ok && psTruthy(subv) {
					var subs []any
					if arr, ok := subv.([]any); ok {
						subs = arr
					} else {
						subs = []any{subv}
					}
					for _, su := range subs {
						sm, ok := su.(map[string]any)
						if !ok {
							continue
						}
						if !psTruthy(sm["id"]) {
							continue
						}
						entry.Subagents = append(entry.Subagents, Subagent{
							ID:    psString(sm["id"]),
							State: psString(sm["state"]),
						})
					}
				}
				sessions = append(sessions, entry)
			}
		}
	}
	byID := make(map[string]*Session, len(sessions))
	for _, s := range sessions {
		byID[s.ID] = s
	}
	active := make([]string, 0, len(sessions))
	for _, s := range sessions {
		if s.EffectiveState() != "idle" {
			active = append(active, s.ID)
		}
	}
	inputFocused := false
	if payload != nil {
		inputFocused = psBool(payload["inputFocused"])
	}
	w.Sessions = sessions
	w.SessionByID = byID
	w.ActiveIDs = active
	w.InputFocused = inputFocused
	w.StateLoaded = true
	w.LastStateSig = sig
}

// psTruthy mirrors PowerShell's boolean coercion for JSON values.
func psTruthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return t != 0 && !math.IsNaN(t)
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return t.String() != ""
		}
		return f != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return true
	default:
		return true
	}
}

// psString mirrors [string]$value for the JSON scalar types we care about.
func psString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "True"
		}
		return "False"
	case float64:
		if math.IsNaN(t) || math.IsInf(t, 0) {
			return strconv.FormatFloat(t, 'g', -1, 64)
		}
		if t == math.Trunc(t) && math.Abs(t) < 1e15 {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case json.Number:
		return t.String()
	default:
		return fmt.Sprintf("%v", v)
	}
}

// psFloat mirrors [double]$value (non-numeric strings coerce to 0 here instead
// of aborting the whole read; the host always writes finite numbers).
func psFloat(v any) float64 {
	switch t := v.(type) {
	case nil:
		return 0
	case float64:
		return t
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return 0
		}
		return f
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err != nil {
			return 0
		}
		return f
	case bool:
		if t {
			return 1
		}
		return 0
	default:
		return 0
	}
}

// psBool mirrors [bool]$value.
func psBool(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case string:
		return t != ""
	case float64:
		return t != 0
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return false
		}
		return f != 0
	case []any:
		return len(t) > 0
	case map[string]any:
		return true
	default:
		return true
	}
}
