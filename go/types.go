package main

// Shared data model for the Go port. Constants are grouped with their tables
// in data.go; assets in assets.go; simulation in sim_*.go; rendering in
// render.go. Everything is in package main to keep the tables and the
// renderer/simulator tightly coupled, mirroring the original single script.

import (
	"math"
)

// Point is a position in native room coordinates (1344x756) unless a name
// explicitly says Dip.
type Point struct {
	X, Y float64
}

type AnimDef struct {
	Row      int
	ColStart int
	Frames   int
	FPS      float64
}

type StateVisual struct {
	Anim    string
	Bubble  string
	Dot     string
	Overlay string
}

type ChatLine struct {
	Who   string
	Text  string
	Emote string
}

type Persona struct {
	Weights     [4]float64 // wander, drink_water, nap_lounge, chat
	BudgetMinMs float64
	BudgetMaxMs float64
	DrinkMsMin  float64
	DrinkMsMax  float64
	NapMsMin    float64
	NapMsMax    float64
}

type PropDef struct {
	ID     string
	Kind   string // facility | holiday
	Theme  string
	File   string
	Width  float64
	Height float64
	PivotX float64
	PivotY float64
	// DrawOffX/DrawOffY shift the sprite (and its contact shadow) away from
	// the anchor tile in native pixels; DrawOffX mirrors with Flip. Used by
	// props whose footprint midpoint is not the anchor tile (mooncakes table).
	DrawOffX    float64
	DrawOffY    float64
	Scale       float64
	DefaultSlot int
	InteractX   float64
	InteractY   float64
	HasInteract bool
	DrinkLabel  string
	WalkLabel   string
	FootprintDx float64
	FootprintDy float64
	ShadowAlpha bool
}

type PropState struct {
	Slot int
	X, Y float64
	Flip bool
}

type Station struct {
	DeskX, DeskY float64
	// Default anchor kept for "工位归位".
	DefaultDeskX, DefaultDeskY float64
	// Door -> seat polyline and its reverse, derived from desk anchor.
	Path, RevPath          []Point
	Total, EnterMs, ExitMs float64
	FootprintSlots         []int
	DeskSlot, SeatSlot     int
}

func (s *Station) SeatX() float64 { return s.DeskX - 62.0 }
func (s *Station) SeatY() float64 { return s.DeskY - 4.0 }
func (s *Station) SeatZ() float64 { return s.SeatY() + 30.0 }
func (s *Station) MonX() float64  { return s.DeskX + 12.0 }
func (s *Station) MonY() float64  { return s.DeskY - 121.0 }

type Seat struct {
	ID    string
	Phase string // in, at, linger, away, return, out
	Since float64
}

type Subagent struct {
	ID    string
	State string
}

type Session struct {
	ID        string
	Title     string
	State     string
	UpdatedAt float64
	Subagents []Subagent
}

// HasActiveSubagents reports whether any child agent is still typing or
// waiting for approval.
func (s *Session) HasActiveSubagents() bool {
	if s == nil {
		return false
	}
	for _, sub := range s.Subagents {
		if sub.State == "typing" || sub.State == "waiting_approval" {
			return true
		}
	}
	return false
}

// EffectiveState is the state used for seating, animation, dock and hover
// hints. A parent whose own turn finished ("idle") but which still has
// subagents working counts as "running": the big whale keeps working at its
// desk and the little sub-whales stay visible, instead of the whale slipping
// into slacking/idle while its children are still busy.
func (s *Session) EffectiveState() string {
	if s == nil {
		return ""
	}
	if s.State == "idle" && s.HasActiveSubagents() {
		return "running"
	}
	return s.State
}

type IdleTrip struct {
	SessionID       string
	Personality     string
	Serial          int
	Step            int
	SeatIndex       int
	ChatTargetSeat  int
	ChatScriptIndex int
	ChatLineCount   int
	ChatStartAt     float64
	LastChatScript  int
	Energy          float64
	Thirst          float64
	NeedsAt         float64
	StayStartAt     float64
	TripStartAt     float64
	StartedAt       float64
	BudgetMs        float64
	Node            string
	DestNode        string
	Activity        string
	LastActivity    string
	FacilityID      string
	Points          []Point
	Total           float64
	Duration        float64
	Mode            string // idle, walk, leave, stay, look, wake, return
	StayAnim        string
	StayLabel       string
	StayAt          *Point
	StayUntil       float64
	LookUntil       float64
	WakeStartedAt   float64
}

type SubSlot struct {
	ID        string
	Phase     string // active, enter, done, exit
	State     string
	StartedAt float64
	FromX     float64
	FromY     float64
	ToX       float64
	ToY       float64
	Duration  float64
}

// WalkSnapshot holds an in-flight door<->seat walk. The original script stores
// only the start time and samples the station's current path every tick; a
// snapshot lets CommitStationMove re-route from the whale's actual position.
type WalkSnapshot struct {
	Points    []Point
	Total     float64
	StartedAt float64
	Duration  float64
}

type Config struct {
	StateFile           string
	BridgeURL           string
	InstanceID          string
	HostPID             int
	AssetsDir           string
	LogFile             string
	DebugRenderPath     string
	DebugTravel         bool
	DebugNowMs          float64
	DebugLeaveAtMs      float64
	DebugIdleAfterMs    float64
	DebugIdleWorkingIDs string
	DebugDecorMode      bool
}

// World is the whole pet state shared by simulation, renderer and UI.
type World struct {
	Cfg       Config
	Assets    *Assets
	Text      *TextEngine
	LaDataDir string // %LOCALAPPDATA%\dsh-whale-pet

	// Layout / decor
	Stations           [6]Station
	PropState          map[string]PropState
	FixedOccupiedSlots []int
	ThemeChoice        string
	ThemeName          string
	DecorMode          bool
	IdleNetwork        *IdleNetwork
	navCache           *navGrid

	// Pointer / drag state
	Down         bool
	DownLocalX   float64
	DownLocalY   float64
	DownScreenX  int32
	DownScreenY  int32
	DownLeft     float64
	DownTop      float64
	Dragging     bool
	DeskDragID   int
	DeskDragging bool
	DeskDragOffX float64
	DeskDragOffY float64
	// Anchor of the dragged workstation when the drag started: always kept as
	// a snap-back candidate so a desk can return exactly where it came from.
	DeskDragStartX     float64
	DeskDragStartY     float64
	PropDragID         string
	PropDragging       bool
	PropDragOffX       float64
	PropDragOffY       float64
	StationValidSlots  []int
	StationTargetSlots []int
	SlotTarget         int

	// Window (DIPs) and tray
	WinLeft                    float64
	WinTop                     float64
	WinW                       float64
	WinH                       float64
	DPI                        float64
	Hidden                     bool
	HoverText                  string
	HoverAnchorX, HoverAnchorY float64
	HoverKind                  string

	// Simulation state
	Seats             [6]*Seat
	Sessions          []*Session
	SessionByID       map[string]*Session
	ActiveIDs         []string
	InputFocused      bool
	StateLoaded       bool
	Hydrated          bool
	SubBootstrapTick  bool
	PhaseStarts       map[string]float64
	Cooldown          map[string]float64
	Walks             [6]*WalkSnapshot // in/out walks that own a snapshot (optional)
	IdleTrips         map[int]*IdleTrip
	IdleTripSerials   map[string]int
	SubSlots          [24]*SubSlot
	DoorMode          string
	DoorSince         float64
	DoorFrame         int
	QueueBadgeText    string
	QueueBadgeVisible bool
	LastTickMs        float64
	LastHostCheck     float64
	LastStateSig      string
	NowMs             float64

	// Render cache (background per theme+dpi is handled in render.go)
	zeroCloseOnce bool

	// Side dock ("侧边叠罗汉"): a slim strip snapped to a screen edge while
	// Docked is true. Window geometry fields above hold the dock strip size.
	Docked        bool
	DockEdge      string // "right" | "left"
	DockItems     []*DockItem
	officeLeft    float64
	officeTop     float64
	officeSaved   bool
	dockDismissed map[string]bool
	// Work area (DIP) of the monitor the strip is docked to. Remembered in
	// dock.json so a restart on a multi-monitor setup returns to the same edge.
	dockWAValid      bool
	dockWAL, dockWAT float64
	dockWAR, dockWAB float64
	// "Minimized" side tab: nothing active to stack → the office shrinks to a
	// tiny always-visible whale badge on the edge instead of hiding to tray.
	Minimized   bool
	MinibarEdge string
	// Drag hint: while an office-window drag brings the window close to a
	// side edge, the window shows a semi-transparent dock preview at that
	// edge. Releasing the mouse commits it; dragging away cancels.
	DockPreview       bool
	DockPreviewEdge   string
	previewOfficeLeft float64
	previewOfficeTop  float64
	// Set after dragging on past a shared monitor seam so the preview does not
	// immediately re-trigger at the same seam; cleared once the pointer leaves
	// the edge zone or a new drag starts.
	dockBypass bool
	// When dragging with nothing to stack reaches an edge, a toast tells the
	// user and the pet tucks itself into the tray at emptyMinAt (ms clock).
	emptyMinAt float64
}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// roundHalfEven implements .NET Math.Round (banker's rounding) used by WPF
// ZIndex/rounded DIP coordinates.
func roundHalfEven(v float64) float64 { return math.RoundToEven(v) }

// round1 mirrors PowerShell [Math]::Round(x, 1).
func round1(v float64) float64 {
	return math.RoundToEven(v*10.0) / 10.0
}
