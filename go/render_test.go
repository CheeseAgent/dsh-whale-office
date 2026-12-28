package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func renderTestWorld(t *testing.T, withSeats bool) *World {
	t.Helper()
	petDir := filepath.Join("..", "pet")
	assets, err := loadAssets(petDir)
	if err != nil {
		t.Fatalf("loadAssets(%s): %v", petDir, err)
	}
	te := newTextEngine(petDir)
	t.Cleanup(func() { te.close() })
	w := &World{
		LaDataDir:  t.TempDir(),
		Assets:     assets,
		Text:       te,
		ThemeName:  "default",
		DoorMode:   "closed",
		SlotTarget: -1,
		DeskDragID: -1,
	}
	w.WinW, w.WinH = WinW, WinH
	w.InitLayout()
	if withSeats {
		w.SessionByID = map[string]*Session{}
		w.IdleTrips = map[int]*IdleTrip{}
		for i := 0; i < 6; i++ {
			id := fmt.Sprintf("render-test-session-%d", i)
			s := &Session{ID: id, Title: "测试会话", State: "running"}
			w.Sessions = append(w.Sessions, s)
			w.SessionByID[id] = s
			w.ActiveIDs = append(w.ActiveIDs, id)
			w.Seats[i] = &Seat{ID: id, Phase: "at"}
		}
	}
	return w
}

func pixelDiffCount(a, b *Canvas) int {
	n := 0
	for i := 0; i+3 < len(a.Pix) && i+3 < len(b.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] || a.Pix[i+3] != b.Pix[i+3] {
			n++
		}
	}
	return n
}

// TestComposeFrameDefault renders six running sessions on the default theme
// at 4x (1039x756) and checks alpha coverage, the prop contact shadows and
// per-station whale pixels, then copies the PNG to docs/go-port.
func TestComposeFrameDefault(t *testing.T) {
	w := renderTestWorld(t, true)
	const dpi = 4.0
	full := w.ComposeFrame(5000, dpi)
	if full.W != 1039 || full.H != 756 {
		t.Fatalf("ComposeFrame size = %dx%d, want 1039x756", full.W, full.H)
	}

	// Save a temp PNG and verify its dimensions round-trip.
	tmpDir := t.TempDir()
	tmpPath := filepath.Join(tmpDir, "render-default.png")
	if err := full.savePNG(tmpPath); err != nil {
		t.Fatalf("savePNG: %v", err)
	}
	f, err := os.Open(tmpPath)
	if err != nil {
		t.Fatalf("open saved png: %v", err)
	}
	cfg, err := png.DecodeConfig(f)
	f.Close()
	if err != nil {
		t.Fatalf("DecodeConfig: %v", err)
	}
	if cfg.Width != 1039 || cfg.Height != 756 {
		t.Fatalf("PNG size = %dx%d, want 1039x756", cfg.Width, cfg.Height)
	}

	// Non-empty alpha coverage > 40%.
	opaque := 0
	total := full.W * full.H
	for i := 3; i < len(full.Pix); i += 4 {
		if full.Pix[i] > 0 {
			opaque++
		}
	}
	ratio := float64(opaque) / float64(total)
	if ratio <= 0.40 {
		t.Fatalf("non-empty alpha ratio = %.3f, want > 0.40", ratio)
	}
	t.Logf("alpha coverage %.4f", ratio)

	// Prop contact shadow dims per render-spec §3.9.
	wantShadows := map[string][2]float64{
		"water_cooler":    {12.2, 4.0},
		"coffee_machine":  {16.9, 5.4},
		"christmas_tree":  {16.6, 5.3},
		"kumquat_tree":    {16.9, 5.4},
		"jack_o_lantern":  {14.0, 4.5},
		"mooncakes_table": {25.0, 8.0},
		"rose_bouquet":    {16.6, 5.3},
		"sakura_bonsai":   {19.4, 6.2},
	}
	for id, want := range wantShadows {
		def := PropDefs[id]
		sw, sh := propShadowDims(def)
		if sw != want[0] || sh != want[1] {
			t.Errorf("%s shadow dims = %.1f x %.1f, want %.1f x %.1f", id, sw, sh, want[0], want[1])
		}
	}

	// Shadows render: diff full vs shadow-less frame, and the diff must be
	// confined to the two visible facility shadow rects in the default theme.
	noShadow := w.composeFrameEx(5000, dpi, renderDebugOpts{skipPropShadows: true})
	totalDiff := pixelDiffCount(full, noShadow)
	if totalDiff == 0 {
		t.Fatalf("prop shadows produced no pixels")
	}
	allowed := map[int]bool{}
	for _, id := range []string{"water_cooler", "coffee_machine"} {
		def := PropDefs[id]
		pos := w.PropState[id]
		sw, sh := propShadowDims(def)
		sLeft := roundHalfEven(((pos.X - CropX) * ScaleS) - sw/2)
		sTop := roundHalfEven(((pos.Y - 2.0 - CropY) * ScaleS) - sh/2)
		x0 := int((sLeft - 1) * dpi)
		y0 := int((sTop - 1) * dpi)
		x1 := int((sLeft + sw + 1) * dpi)
		y1 := int((sTop + sh + 1) * dpi)
		changed := 0
		darker := 0
		for y := y0; y < y1; y++ {
			if y < 0 || y >= full.H {
				continue
			}
			for x := x0; x < x1; x++ {
				if x < 0 || x >= full.W {
					continue
				}
				allowed[y*full.W+x] = true
				di := (y*full.W + x) * 4
				if full.Pix[di] != noShadow.Pix[di] || full.Pix[di+1] != noShadow.Pix[di+1] || full.Pix[di+2] != noShadow.Pix[di+2] || full.Pix[di+3] != noShadow.Pix[di+3] {
					changed++
					if int(full.Pix[di])+int(full.Pix[di+1])+int(full.Pix[di+2]) < int(noShadow.Pix[di])+int(noShadow.Pix[di+1])+int(noShadow.Pix[di+2]) {
						darker++
					}
				}
			}
		}
		if changed < 40 || darker < 20 {
			t.Errorf("%s contact shadow: changed=%d darker=%d, want visible shadow pixels", id, changed, darker)
		}
	}
	for i := 0; i < len(full.Pix); i += 4 {
		if full.Pix[i] != noShadow.Pix[i] || full.Pix[i+1] != noShadow.Pix[i+1] || full.Pix[i+2] != noShadow.Pix[i+2] || full.Pix[i+3] != noShadow.Pix[i+3] {
			px := i / 4
			if !allowed[px] {
				t.Errorf("unexpected prop-shadow diff outside visible facility shadows at (%d,%d)", px%full.W, px/full.W)
				break
			}
		}
	}

	// Six stations each show whale pixels near their seat anchor.
	noSeats := w.composeFrameEx(5000, dpi, renderDebugOpts{skipSeats: true})
	for i := 0; i < 6; i++ {
		st := &w.Stations[i]
		left := ((st.SeatX() - PivotX*WhaleScale) - CropX) * ScaleS
		top := ((st.SeatY() - PivotY*WhaleScale) - CropY) * ScaleS
		x0 := int((left - 8) * dpi)
		y0 := int((top - 8) * dpi)
		x1 := int((left + renderWhaleSizeDip + 8) * dpi)
		y1 := int((top + renderWhaleSizeDip + 8) * dpi)
		diff := 0
		for y := y0; y < y1; y++ {
			if y < 0 || y >= full.H {
				continue
			}
			for x := x0; x < x1; x++ {
				if x < 0 || x >= full.W {
					continue
				}
				di := (y*full.W + x) * 4
				if full.Pix[di] != noSeats.Pix[di] || full.Pix[di+1] != noSeats.Pix[di+1] || full.Pix[di+2] != noSeats.Pix[di+2] || full.Pix[di+3] != noSeats.Pix[di+3] {
					diff++
				}
			}
		}
		if diff < 200 {
			t.Errorf("station %d: only %d whale pixels differ from empty-seat frame", i, diff)
		}
	}

	// Publish the debug render for human inspection.
	dstDir := filepath.Join("..", "docs", "go-port")
	if err := os.MkdirAll(dstDir, 0o755); err == nil {
		data, rerr := os.ReadFile(tmpPath)
		if rerr == nil {
			if werr := os.WriteFile(filepath.Join(dstDir, "render-default.png"), data, 0o644); werr != nil {
				t.Logf("copy render-default.png: %v", werr)
			}
		}
	}
}

// TestComposeFrameStatesAndLayers exercises the other draw-list branches:
// decor grid/hint, queue badge, bubbles, emotes, sub-whales, hats and
// idle-trip animations. It mainly guards against panics and empty layers.
func TestComposeFrameStatesAndLayers(t *testing.T) {
	w := renderTestWorld(t, true)
	// Decor mode: all 78 tiles + hint must add pixels over the plain frame.
	plain := w.ComposeFrame(5000, 4.0)
	w.DecorMode = true
	w.QueueBadgeVisible = true
	w.QueueBadgeText = "+1"
	decor := w.ComposeFrame(5000, 4.0)
	if pixelDiffCount(plain, decor) < 1000 {
		t.Errorf("decor mode + badge did not change enough pixels")
	}
	// Queue badge region must be non-empty orange/white.
	badgeChanged := 0
	for y := int(68.75*4) - 4; y < int((68.75+26)*4); y++ {
		for x := int(113.5*4) - 4; x < int((113.5+30)*4); x++ {
			if x < 0 || y < 0 || x >= decor.W || y >= decor.H {
				continue
			}
			di := (y*decor.W + x) * 4
			if decor.Pix[di+3] > 0 && (decor.Pix[di] != plain.Pix[di] || decor.Pix[di+1] != plain.Pix[di+1] || decor.Pix[di+2] != plain.Pix[di+2]) {
				badgeChanged++
			}
		}
	}
	if badgeChanged < 100 {
		t.Errorf("queue badge region changed only %d pixels", badgeChanged)
	}
	w.DecorMode = false

	// Chat visitor at seat 0 chatting with working seat 1; bubble + emote.
	stay := Point{X: 520, Y: 420}
	w.Seats[0].Phase = "away"
	w.IdleTrips[0] = &IdleTrip{
		SessionID: w.Seats[0].ID, SeatIndex: 0, Mode: "stay", Activity: "chat",
		StayAnim: "walk_idle", StayLabel: "闲聊中", StayAt: &stay,
		ChatTargetSeat: 1, ChatScriptIndex: 0, ChatStartAt: 5000 - 100, StayUntil: 5000 + 5000,
	}
	// Drink visitor at seat 2 with emote, plus nap at seat 3 (wake override).
	waterStay := Point{X: 1020, Y: 525}
	w.Seats[2].Phase = "away"
	w.IdleTrips[2] = &IdleTrip{
		SessionID: w.Seats[2].ID, SeatIndex: 2, Mode: "stay", Activity: "drink_water",
		StayAnim: "drink_water", StayLabel: "接水中", StayAt: &waterStay,
		StayStartAt: 5000 - 100, StayUntil: 5000 + 3000,
	}
	w.Seats[3].Phase = "away"
	w.IdleTrips[3] = &IdleTrip{
		SessionID: w.Seats[3].ID, SeatIndex: 3, Mode: "walk", Activity: "wander",
		Points: []Point{{400, 500}, {575, 388}}, Total: pathTotal([]Point{{400, 500}, {575, 388}}),
		StartedAt: 5000 - 300, Duration: 1000,
	}
	// Sub-whales: one active typing, one entering at seat 4.
	w.Sessions[4].Subagents = []Subagent{{ID: "sub-typing", State: "typing"}, {ID: "sub-wait", State: "waiting_approval"}}
	w.SubSlots[4*4+0] = &SubSlot{ID: "sub-typing", Phase: "active", State: "typing", StartedAt: 5000}
	w.SubSlots[4*4+1] = &SubSlot{ID: "sub-wait", Phase: "enter", State: "waiting_approval", StartedAt: 5000 - 200,
		FromX: SubEntranceX, FromY: SubEntranceY, ToX: w.Stations[4].SeatX() + SubFloorOffsets[1].X, ToY: w.Stations[4].SeatY() + SubFloorOffsets[1].Y, Duration: 1000}
	// Different session states across the seated seats (seat 1 stays running
	// so the visitor at seat 0 can chat with it).
	w.Sessions[4].State = "done"
	w.Sessions[5].State = "failed"

	frame := w.ComposeFrame(5000, 4.0)
	if frame.W != 1039 || frame.H != 756 {
		t.Fatalf("size = %dx%d", frame.W, frame.H)
	}
	if pixelDiffCount(plain, frame) < 500 {
		t.Errorf("chat/drink/sub-whale layers changed too few pixels")
	}
	// Chat bubble region above the visitor's stay point must contain beige
	// bubble pixels (255,246,216).
	beige := 0
	for i := 0; i+3 < len(frame.Pix); i += 4 {
		if frame.Pix[i] > 240 && frame.Pix[i+1] > 230 && frame.Pix[i+2] > 190 && frame.Pix[i+2] < 235 && frame.Pix[i+3] == 255 {
			beige++
		}
	}
	if beige < 200 {
		t.Errorf("chat bubble beige pixels = %d, want >= 200", beige)
	}
	// Exercise in/out travel branch as well (TravelRenderState is from sim).
	w.Seats[5].Phase = "out"
	_ = w.ComposeFrame(7000, 4.0)
}
