package main

// Persistence helpers.
//
// Under DSH the pet process is spawned with a low-integrity token, so it cannot
// write to %LOCALAPPDATA%\dsh-whale-pet (medium integrity) or append to the
// host's log file. All direct saves silently failed that way (decoration
// layouts, theme, dock preference and window position were lost on restart).
// When a bridge URL is configured (i.e. running under the plugin host), data
// files are therefore sent to the host process, which owns the data directory
// and performs the write; logging falls back to the host log via the bridge as
// well. Direct file writes remain the fallback (and what tests / standalone
// runs use).

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// bridgeBaseURL is the plugin host bridge (set in main from -BridgeUrl).
var bridgeBaseURL string

var persistClient = &http.Client{Timeout: 1500 * time.Millisecond}

func (w *World) persistViaBridge(name string, data []byte) error {
	if w.Cfg.BridgeURL == "" {
		return fmt.Errorf("no bridge configured")
	}
	req, err := http.NewRequest(http.MethodPost, w.Cfg.BridgeURL+"/persist?name="+url.QueryEscape(name), bytes.NewReader(data))
	if err != nil {
		return err
	}
	resp, err := persistClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bridge persist %s: HTTP %d", name, resp.StatusCode)
	}
	return nil
}

func (w *World) forgetViaBridge(name string) error {
	if w.Cfg.BridgeURL == "" {
		return fmt.Errorf("no bridge configured")
	}
	req, err := http.NewRequest(http.MethodPost, w.Cfg.BridgeURL+"/forget?name="+url.QueryEscape(name), nil)
	if err != nil {
		return err
	}
	resp, err := persistClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("bridge forget %s: HTTP %d", name, resp.StatusCode)
	}
	return nil
}

// saveDataFile writes one of the pet's data files. With a host bridge it asks
// the (medium-integrity) host to write it; otherwise, or if the bridge call
// fails, it writes directly to LaDataDir.
func (w *World) saveDataFile(name string, data []byte) error {
	if w.Cfg.BridgeURL != "" {
		if err := w.persistViaBridge(name, data); err == nil {
			return nil
		}
	}
	if err := os.MkdirAll(w.LaDataDir, 0o755); err != nil {
		return err
	}
	return atomicWriteFile(filepath.Join(w.LaDataDir, name), data)
}

// removeDataFile deletes a data file (e.g. dock.json when leaving the dock).
func (w *World) removeDataFile(name string) error {
	if w.Cfg.BridgeURL != "" {
		if err := w.forgetViaBridge(name); err == nil {
			return nil
		}
	}
	err := os.Remove(filepath.Join(w.LaDataDir, name))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// forwardLogToBridge appends a log line to the host log through the bridge.
// Used only when the direct file append failed (low-integrity pet cannot open
// the medium-integrity log file the host created).
func forwardLogToBridge(line string) {
	if bridgeBaseURL == "" {
		return
	}
	req, err := http.NewRequest(http.MethodPost, bridgeBaseURL+"/petlog", strings.NewReader(line))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	resp, err := persistClient.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
}
