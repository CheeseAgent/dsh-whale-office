package main

// dsh-whale-pet: native Go port of the dsh-whale-office desktop pet.
// Single binary, standard library only, offline build (see tools/go-env.ps1).
//
// It accepts the same command line as pet/desktop-pet-modular.ps1 so the
// Node host can switch runtimes without protocol changes.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var (
	logFilePath string
	stopWatch   = time.Now()
)

func nowMs() float64 { return float64(time.Since(stopWatch).Microseconds()) / 1000.0 }

func logf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	line := fmt.Sprintf("[%s] %s\r\n", time.Now().Format("2006-01-02T15:04:05.0000000-07:00"), msg)
	if logFilePath == "" {
		logFilePath = filepath.Join(os.TempDir(), "dsh-whale-pet.log")
	}
	f, err := os.OpenFile(logFilePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		// The low-integrity pet cannot append to the host-owned log file; send
		// the line through the bridge so it still shows up in the host log.
		forwardLogToBridge(line)
		return
	}
	_, _ = f.WriteString(line)
	_ = f.Close()
}

// parseConfig accepts PowerShell-style single-dash parameters case
// insensitively, plus --long forms and =value.
func parseConfig(args []string) Config {
	cfg := Config{
		DebugNowMs:       -1,
		DebugLeaveAtMs:   -1,
		DebugIdleAfterMs: -1,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "" {
			continue
		}
		key := strings.TrimLeft(a, "-/")
		val := ""
		hasVal := false
		if eq := strings.IndexByte(key, '='); eq >= 0 {
			val = key[eq+1:]
			key = key[:eq]
			hasVal = true
		}
		lk := strings.ToLower(key)
		nextVal := func() string {
			if hasVal {
				return val
			}
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch lk {
		case "statefile":
			cfg.StateFile = nextVal()
		case "bridgeurl":
			cfg.BridgeURL = strings.TrimRight(nextVal(), "/")
		case "instanceid":
			cfg.InstanceID = nextVal()
		case "hostpid":
			cfg.HostPID, _ = strconv.Atoi(nextVal())
		case "assetsdir":
			cfg.AssetsDir = nextVal()
		case "logfile":
			cfg.LogFile = nextVal()
		case "debugrenderpath":
			cfg.DebugRenderPath = nextVal()
		case "debugtravel":
			cfg.DebugTravel = true
		case "debugnowms":
			cfg.DebugNowMs, _ = strconv.ParseFloat(nextVal(), 64)
		case "debugleaveatms":
			cfg.DebugLeaveAtMs, _ = strconv.ParseFloat(nextVal(), 64)
		case "debugidleafterms":
			cfg.DebugIdleAfterMs, _ = strconv.ParseFloat(nextVal(), 64)
		case "debugidleworkingids":
			cfg.DebugIdleWorkingIDs = nextVal()
		case "debugdecormode":
			cfg.DebugDecorMode = true
		}
	}
	return cfg
}

func main() {
	cfg := parseConfig(os.Args[1:])
	if cfg.LogFile != "" {
		logFilePath = cfg.LogFile
	} else {
		logFilePath = filepath.Join(os.TempDir(), "dsh-whale-pet.log")
	}
	bridgeBaseURL = cfg.BridgeURL
	if cfg.AssetsDir == "" {
		if exe, err := os.Executable(); err == nil {
			cfg.AssetsDir = filepath.Dir(exe)
		}
	}
	logf("starting go desktop pet state=%s bridge=%s hostPid=%d", cfg.StateFile, cfg.BridgeURL, cfg.HostPID)

	// DPI awareness must be set before creating any window.
	enableDPIAwareness()

	w := &World{Cfg: cfg}
	lad := os.Getenv("LOCALAPPDATA")
	if lad == "" {
		lad = os.TempDir()
	}
	w.LaDataDir = filepath.Join(lad, "dsh-whale-pet")
	w.WinW = WinW
	w.WinH = WinH
	w.DPI = primaryDPI()
	w.DoorMode = "closed"
	w.SlotTarget = -1
	w.DeskDragID = -1

	assets, err := loadAssets(cfg.AssetsDir)
	if err != nil {
		logf("asset load failed: %v", err)
		os.Exit(1)
	}
	w.Assets = assets
	w.Text = newTextEngine(cfg.AssetsDir)
	net, err := loadIdleNetwork(cfg.AssetsDir)
	if err != nil {
		logf("idle routes load failed: %v", err)
	} else {
		w.IdleNetwork = net
		logf("idle network ready: nodes=%d", len(net.Nodes))
	}
	w.InitSimState()
	w.InitLayout()
	w.ThemeChoice = w.loadThemeChoice()
	w.ThemeName = resolveThemeChoice(w.ThemeChoice, time.Now())
	logf("theme choice=%s resolved=%s", w.ThemeChoice, w.ThemeName)

	if cfg.DebugRenderPath != "" {
		code := runDebugRender(w)
		if w.Text != nil {
			w.Text.close()
		}
		os.Exit(code)
	}

	w.loadPosition()
	code := runGUI(w)
	if w.Text != nil {
		w.Text.close()
	}
	os.Exit(code)
}
