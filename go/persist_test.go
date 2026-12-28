package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type bridgeCall struct{ path, query, body string }

func newMockBridge(t *testing.T) (*httptest.Server, chan bridgeCall) {
	t.Helper()
	ch := make(chan bridgeCall, 32)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		ch <- bridgeCall{r.URL.Path, r.URL.RawQuery, string(b)}
		w.WriteHeader(200)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	t.Cleanup(ts.Close)
	return ts, ch
}

func nextCall(t *testing.T, ch chan bridgeCall) bridgeCall {
	t.Helper()
	select {
	case c := <-ch:
		return c
	case <-time.After(2 * time.Second):
		t.Fatalf("bridge did not receive a request")
		return bridgeCall{}
	}
}

// TestSaveDataFileRoutesThroughBridge verifies that when a bridge is
// configured the pet asks the host to persist data files instead of writing
// them itself (the low-integrity pet cannot write to %LOCALAPPDATA%).
func TestSaveDataFileRoutesThroughBridge(t *testing.T) {
	ts, ch := newMockBridge(t)
	dir := t.TempDir()
	w := &World{LaDataDir: dir}
	w.Cfg.BridgeURL = ts.URL
	payload := []byte(`{"s0":{"deskX":712.5,"deskY":401.2}}`)
	if err := w.saveDataFile("workstations_v1.json", payload); err != nil {
		t.Fatalf("saveDataFile via bridge: %v", err)
	}
	c := nextCall(t, ch)
	if c.path != "/persist" || c.query != "name=workstations_v1.json" {
		t.Errorf("bridge got %s?%s, want /persist?name=workstations_v1.json", c.path, c.query)
	}
	if c.body != string(payload) {
		t.Errorf("bridge body = %q, want %q", c.body, payload)
	}
	if _, err := os.Stat(filepath.Join(dir, "workstations_v1.json")); !os.IsNotExist(err) {
		t.Errorf("direct file write happened even though the bridge succeeded")
	}
	if err := w.removeDataFile("dock.json"); err != nil {
		t.Fatalf("removeDataFile via bridge: %v", err)
	}
	c = nextCall(t, ch)
	if c.path != "/forget" || c.query != "name=dock.json" {
		t.Errorf("bridge got %s?%s, want /forget?name=dock.json", c.path, c.query)
	}
	// Bridge unreachable → falls back to a direct write (standalone/tests).
	w.Cfg.BridgeURL = "http://127.0.0.1:1"
	if err := w.saveDataFile("theme.txt", []byte("default")); err != nil {
		t.Errorf("direct fallback save failed: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "theme.txt")); err != nil || string(b) != "default" {
		t.Errorf("direct fallback file = %q err=%v, want default", b, err)
	}
}

// TestAllDecorationSavesUseBridge exercises every persistence entry point
// (workstations, props, theme, window position, dock preference) and makes
// sure each goes through the host bridge when it is configured.
func TestAllDecorationSavesUseBridge(t *testing.T) {
	ts, ch := newMockBridge(t)
	w := dockTestWorld(t)
	orig := w.LaDataDir
	w.Cfg.BridgeURL = ts.URL
	if err := w.saveStations(); err != nil {
		t.Errorf("saveStations: %v", err)
	}
	if err := w.saveProps(); err != nil {
		t.Errorf("saveProps: %v", err)
	}
	w.setThemeChoice("default", time.Now())
	if !w.Docked {
		if !w.enterDock("right", 300, 1000) {
			t.Fatalf("enterDock failed in test setup")
		}
	}
	w.WinLeft, w.WinTop = 444.5, 333.25
	w.savePosition()
	w.saveDockPref()

	names := map[string]bool{}
	deadline := time.After(2 * time.Second)
	for len(names) < 5 {
		select {
		case c := <-ch:
			if c.path != "/persist" {
				t.Errorf("unexpected bridge path %s", c.path)
				continue
			}
			name := strings.TrimPrefix(c.query, "name=")
			names[name] = true
			if len(c.body) == 0 {
				t.Errorf("bridge persist %s got empty body", name)
			}
		case <-deadline:
			t.Fatalf("only saw bridge saves for %v; expected workstations_v1.json, furniture_v2.json, theme.txt, position.json, dock.json", names)
		}
	}
	for _, want := range []string{"workstations_v1.json", "furniture_v2.json", "theme.txt", "position.json", "dock.json"} {
		if !names[want] {
			t.Errorf("no bridge save for %s (saw %v)", want, names)
		}
	}
	// Nothing should have been written directly into LaDataDir for those.
	for _, f := range []string{"workstations_v1.json", "furniture_v2.json", "theme.txt", "position.json", "dock.json"} {
		if _, err := os.Stat(filepath.Join(orig, f)); !os.IsNotExist(err) {
			t.Errorf("%s was written directly despite the bridge", f)
		}
	}
}
