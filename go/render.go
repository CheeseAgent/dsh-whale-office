package main

// Renderer / compositor for the Go port (see docs/go-port/render-spec.md
// §3-§4). ComposeFrame builds a layered draw list from the current World
// state (pure in `now`, never mutating the world) and rasterises it onto a
// premultiplied RGBA Canvas.
//
// All positions stored on renderCmd are in DIPs; the composer multiplies by
// dpi when rasterising, exactly like the WPF canvas at DPI/96.

import (
	"math"
	"sort"
	"sync"
)

const (
	renderWhaleSizeDip  = 40.0 * WhaleScale * ScaleS        // 44 DIP
	renderSubWDip       = 28.0 * SubScale * ScaleS          // 23.8 DIP
	renderSubHDip       = 24.0 * SubScale * ScaleS          // 20.4 DIP
	renderEffectSizeDip = EffectSize * EffectScale * ScaleS // 14 DIP
	renderChatWidthDip  = 96.0
	renderChatPadX      = 4.0
	renderChatPadY      = 1.0
	renderChatBorder    = 1.5
	renderDecorHintText = "装修模式：拖动摆放到格位 · 单击摆件翻转 · 右键或 Esc 完成"

	// straight ARGB colours
	colPropShadow  = 0x58080D14 // ARGB(88,8,13,20)
	colSubShadow   = 0x4404080E // ARGB(68,4,8,14)
	colWhaleShadow = 0x7A050910 // ARGB(122,5,9,16)
)

// renderDebugOpts lets tests toggle individual layers to measure their pixel
// contribution; ComposeFrame always uses the zero value.
type renderDebugOpts struct {
	skipPropShadows bool
	skipSeats       bool
}

type renderKind int

const (
	rkSprite renderKind = iota
	rkEllipseRadial
	rkEllipseSolid
	rkRoundRect
	rkPolygon
	rkText
)

type renderCmd struct {
	z    float64
	seq  int
	kind renderKind

	// sprite
	sprite  *Sprite
	x, y    float64
	w, h    float64
	nearest bool
	flip    bool
	opacity float64

	// ellipses (DIP centre and radii)
	cx, cy, rx, ry float64
	color          uint32

	// round rect / polygon
	fill, stroke uint32
	radius       float64
	strokeW      float64
	pts          [][2]float64

	// text
	text string
	opt  TextOptions
}

type renderComposer struct {
	w    *World
	now  float64
	dpi  float64
	opts renderDebugOpts
	cmds []renderCmd
}

func (cp *renderComposer) add(cmd renderCmd) {
	if cmd.z < renderMinZ {
		cmd.z = renderMinZ
	}
	cp.cmds = append(cp.cmds, cmd)
}

const renderMinZ = -1 << 30

// ---------------------------------------------------------------------------
// Background cache (HighQuality scaled per theme + output size).

type bgCacheKey struct {
	theme string
	w, h  int
}

var (
	bgCacheMu sync.Mutex
	bgCache   = map[bgCacheKey]*Sprite{}
)

// ResetRenderCaches drops cached scaled backgrounds (theme switch / tests).
func ResetRenderCaches() {
	bgCacheMu.Lock()
	bgCache = map[bgCacheKey]*Sprite{}
	bgCacheMu.Unlock()
}

func getScaledBG(theme string, src *Sprite, w, h int) *Sprite {
	key := bgCacheKey{theme: theme, w: w, h: h}
	bgCacheMu.Lock()
	defer bgCacheMu.Unlock()
	if s, ok := bgCache[key]; ok {
		return s
	}
	tmp := newCanvas(w, h)
	tmp.DrawSpritePixels(src, 0, 0, w, h, false, false, 1.0)
	s := &Sprite{W: w, H: h, Pix: tmp.Pix}
	if len(bgCache) > 32 {
		bgCache = map[bgCacheKey]*Sprite{}
	}
	bgCache[key] = s
	return s
}

// ComposeFrame renders the whole layered window at `now` (milliseconds) into
// a fresh Canvas of round(WinW*dpiScale) x round(WinH*dpiScale) device pixels.
func (w *World) ComposeFrame(now float64, dpiScale float64) *Canvas {
	return w.composeFrameEx(now, dpiScale, renderDebugOpts{})
}

func (w *World) composeFrameEx(now float64, dpiScale float64, opts renderDebugOpts) *Canvas {
	if dpiScale <= 0 || math.IsNaN(dpiScale) || math.IsInf(dpiScale, 0) {
		dpiScale = 1.0
	}
	outW := int(math.Round(WinW * dpiScale))
	outH := int(math.Round(WinH * dpiScale))
	c := newCanvas(outW, outH)
	if w == nil {
		return c
	}
	cp := &renderComposer{w: w, now: now, dpi: dpiScale, opts: opts}
	cp.drawBackground(c)
	if w.Assets != nil {
		cp.build()
	}
	cp.render(c)
	return c
}

func (cp *renderComposer) drawBackground(c *Canvas) {
	w := cp.w
	a := w.Assets
	if a == nil {
		return
	}
	theme := w.ThemeName
	bg := a.BGs[theme]
	if bg == nil {
		bg = a.BGs["default"]
	}
	if bg == nil || bg.W <= 0 || bg.H <= 0 {
		return
	}
	dpi := cp.dpi
	dstX := int(math.Round((0.0 - CropX) * ScaleS * dpi))
	dstY := int(math.Round((0.0 - CropY) * ScaleS * dpi))
	dw := int(math.Round(float64(bg.W) * ScaleS * dpi))
	dh := int(math.Round(float64(bg.H) * ScaleS * dpi))
	scaled := getScaledBG(theme, bg, dw, dh)
	c.DrawSpritePixels(scaled, dstX, dstY, dw, dh, true, false, 1.0)
}

// ---------------------------------------------------------------------------
// Draw-list builders.

func (cp *renderComposer) build() {
	cp.addDesks()
	cp.addDoor()
	cp.addProps()
	cp.addDecor()
	if !cp.opts.skipSeats {
		for i := 0; i < 6; i++ {
			cp.addSeat(i)
		}
	}
	cp.addQueueBadge()
	cp.addAmbient()
	cp.addHover()
}

// --- small geometry helpers -------------------------------------------------

func (cp *renderComposer) addSprite(src *Sprite, left, top, width, height float64, nearest, flip bool, opacity, z float64, seq int) {
	if src == nil || src.W <= 0 || src.H <= 0 || opacity <= 0 || width <= 0 || height <= 0 {
		return
	}
	cp.add(renderCmd{kind: rkSprite, sprite: src, x: left, y: top, w: width, h: height,
		nearest: nearest, flip: flip, opacity: opacity, z: z, seq: seq})
}

func (cp *renderComposer) addWhaleShadow(i int, pos Point, wDip, hDip, opacity float64) {
	if opacity <= 0.01 || wDip <= 0.01 || hDip <= 0.01 {
		return
	}
	left := ((pos.X - CropX) * ScaleS) - wDip/2
	top := ((pos.Y - 2.0 - CropY) * ScaleS) - hDip/2
	cp.add(renderCmd{kind: rkEllipseRadial, cx: left + wDip/2, cy: top + hDip/2, rx: wDip / 2, ry: hDip / 2,
		color: colWhaleShadow, opacity: opacity, z: roundHalfEven(pos.Y) - 1, seq: 210 + i*2})
}

func (cp *renderComposer) addWhaleFrame(frames []*Sprite, idx int, x, y float64, flip bool, opacity, z float64, seq int) {
	if len(frames) == 0 {
		return
	}
	if idx < 0 || idx >= len(frames) {
		idx = ((idx % len(frames)) + len(frames)) % len(frames)
	}
	left := ((x - PivotX*WhaleScale) - CropX) * ScaleS
	top := ((y - PivotY*WhaleScale) - CropY) * ScaleS
	cp.addSprite(frames[idx], left, top, renderWhaleSizeDip, renderWhaleSizeDip, true, flip, opacity, z, seq)
}

func (cp *renderComposer) addHat(sessionID, animName string, idx int, x, y float64, flip bool, opacity, z float64, seq int, idle bool) {
	if sessionID == "" || opacity <= 0 {
		return
	}
	a := cp.w.Assets
	if a == nil {
		return
	}
	hatIdx := GetHatIndex(sessionID)
	if hatIdx < 0 || hatIdx >= len(a.HatFrames) {
		return
	}
	var off [2]float64
	var deltas []Point
	if idle {
		o, ok := IdleHatOffsets[animName]
		if !ok {
			return
		}
		off = o
		deltas = IdleHatFrameDeltas[animName]
	} else {
		o, ok := HatOffsets[animName]
		if !ok {
			off = HatOffsets["typing"]
			deltas = HatFrameDeltas["typing"]
		} else {
			off = o
			deltas = HatFrameDeltas[animName]
		}
	}
	var d Point
	if len(deltas) > 0 {
		di := idx
		if di < 0 {
			di = 0
		}
		if di >= len(deltas) {
			di = len(deltas) - 1
		}
		d = deltas[di]
	}
	ox := off[0] + d.X*WhaleScale
	oy := off[1] + d.Y*WhaleScale
	if flip {
		ox = -ox
	}
	hatX := x + ox
	hatY := y + oy
	left := ((hatX - PivotX*WhaleScale) - CropX) * ScaleS
	top := ((hatY - PivotY*WhaleScale) - CropY) * ScaleS
	cp.addSprite(a.HatFrames[hatIdx], left, top, renderWhaleSizeDip, renderWhaleSizeDip, true, flip, opacity, z, seq)
}

func (cp *renderComposer) addChairAt(i int, sx, sy, sz float64) {
	w := cp.w
	if w.Assets == nil || w.Assets.Chair == nil {
		return
	}
	left := ((sx - PivotX*WhaleScale) - CropX) * ScaleS
	top := ((sy - PivotY*WhaleScale) - CropY) * ScaleS
	cp.addSprite(w.Assets.Chair, left, top, renderWhaleSizeDip, renderWhaleSizeDip, true, false, 1.0, roundHalfEven(sz)-1, 30+i*16+1)
}

func frameIdx(now, offset, fps float64, frames int) int {
	if frames <= 0 || fps <= 0 {
		return 0
	}
	idx := int(math.Floor((now + offset) / (1000.0 / fps)))
	idx %= frames
	if idx < 0 {
		idx += frames
	}
	return idx
}

func animFrameCount(def AnimDef, n int) int {
	if def.Frames > 0 && def.Frames <= n {
		return def.Frames
	}
	return n
}

func (cp *renderComposer) whaleAnim(name string) (AnimDef, []*Sprite, bool) {
	a := cp.w.Assets
	if a == nil {
		return AnimDef{}, nil, false
	}
	frames := a.WhaleFrames[name]
	if len(frames) == 0 {
		return AnimDef{}, nil, false
	}
	if d, ok := Animations[name]; ok {
		return d, frames, true
	}
	if d, ok := SeatedFidgetAnims[name]; ok {
		return d, frames, true
	}
	return AnimDef{}, nil, false
}

// --- desks / door / props / decor -------------------------------------------

func (cp *renderComposer) addDesks() {
	w := cp.w
	a := w.Assets
	for i := 0; i < 6; i++ {
		st := &w.Stations[i]
		var src *Sprite
		pivotY := 158.0
		if i%2 == 0 {
			src = a.DeskPlant
		} else {
			src = a.DeskClean
			pivotY = 161.0
		}
		if src == nil || src.W <= 0 || src.H <= 0 {
			continue
		}
		left := ((st.DeskX - 94.0) - CropX) * ScaleS
		top := ((st.DeskY - pivotY) - CropY) * ScaleS
		cp.addSprite(src, left, top, float64(src.W)*ScaleS, float64(src.H)*ScaleS, false, false, 1.0, roundHalfEven(st.DeskY), 1)
	}
}

func (cp *renderComposer) addDoor() {
	w := cp.w
	a := w.Assets
	if len(a.DoorFrames) == 0 {
		return
	}
	frame := w.DoorFrame
	if frame < 0 || frame >= len(a.DoorFrames) {
		frame = 0
	}
	left := (360.0 - CropX) * ScaleS
	top := (150.0 - CropY) * ScaleS
	cp.addSprite(a.DoorFrames[frame], left, top, 240.0*ScaleS, 320.0*ScaleS, true, false, 1.0, 1, 2)
}

// propShadowDims returns the contact shadow width/height in DIP per §3.9.
func propShadowDims(def PropDef) (sw, shH float64) {
	sc := def.Scale
	if sc == 0 {
		sc = 1.0
	}
	sw = math.Max(8.0, round1(def.Width*sc*ScaleS*0.72))
	shH = math.Max(4.0, round1(sw*0.32))
	return
}

func (cp *renderComposer) addProps() {
	w := cp.w
	a := w.Assets
	for k, id := range PropOrder {
		def, ok := PropDefs[id]
		if !ok {
			continue
		}
		if def.Kind == "holiday" && def.Theme != w.ThemeName {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			slot := def.DefaultSlot
			if slot < 0 || slot >= len(PlacementSlots) {
				slot = 0
			}
			if len(PlacementSlots) > 0 {
				sp := PlacementSlots[slot]
				pos = PropState{Slot: slot, X: sp.X, Y: sp.Y}
			}
		}
		sc := def.Scale
		if sc == 0 {
			sc = 1.0
		}
		if src := a.PropSprites[id]; src != nil {
			ox, oy := propDrawOffset(def, pos.Flip)
			left := roundHalfEven(((pos.X + ox - def.PivotX*sc) - CropX) * ScaleS)
			top := roundHalfEven(((pos.Y + oy - def.PivotY*sc) - CropY) * ScaleS)
			cp.addSprite(src, left, top, def.Width*sc*ScaleS, def.Height*sc*ScaleS, false, pos.Flip, 1.0, roundHalfEven(pos.Y), 3+k*2)
		}
		if !cp.opts.skipPropShadows && def.ShadowAlpha {
			sw, shH := propShadowDims(def)
			ox, oy := propDrawOffset(def, pos.Flip)
			sLeft := roundHalfEven(((pos.X + ox - CropX) * ScaleS) - sw/2)
			sTop := roundHalfEven(((pos.Y + oy - 2.0 - CropY) * ScaleS) - shH/2)
			_, r, g, b := splitARGB(colPropShadow)
			cp.add(renderCmd{kind: rkEllipseSolid, cx: sLeft + sw/2, cy: sTop + shH/2, rx: sw / 2, ry: shH / 2,
				color: uint32(r)<<16 | uint32(g)<<8 | uint32(b) | 0xff000000, opacity: 88.0 / 255.0,
				z: roundHalfEven(pos.Y) - 1, seq: 4 + k*2})
		}
	}
}

func (cp *renderComposer) addDecor() {
	w := cp.w
	if !w.DecorMode {
		return
	}
	occupied := map[int]bool{}
	for _, s := range w.FixedOccupiedSlots {
		occupied[s] = true
	}
	for _, id := range PropOrder {
		if id == w.PropDragID || !w.propVisible(id) {
			continue
		}
		pos, ok := w.PropState[id]
		if !ok {
			continue
		}
		for _, s := range w.propFootprintSlots(id, pos.X, pos.Y, pos.Flip) {
			occupied[s] = true
		}
	}
	targetFoot := map[int]bool{}
	if w.SlotTarget >= 0 && w.SlotTarget < len(PlacementSlots) && w.PropDragID != "" {
		flip := false
		if st, ok := w.PropState[w.PropDragID]; ok {
			flip = st.Flip
		}
		sp := PlacementSlots[w.SlotTarget]
		for _, s := range w.propFootprintSlots(w.PropDragID, sp.X, sp.Y, flip) {
			targetFoot[s] = true
		}
	}
	stationValid := map[int]bool{}
	for _, s := range w.StationValidSlots {
		stationValid[s] = true
	}
	stationTarget := map[int]bool{}
	for _, s := range w.StationTargetSlots {
		stationTarget[s] = true
	}
	for si, sp := range PlacementSlots {
		gold := si == w.SlotTarget || targetFoot[si] || stationTarget[si]
		var fill, stroke uint32
		var strokeW, z float64
		switch {
		case gold:
			fill, stroke, strokeW, z = 0x76FFCD54, 0xFFFFF4C8, 1.9, 1850
		case stationValid[si]:
			fill, stroke, strokeW, z = 0x7840DC82, 0xF5AAFFC8, 1.6, 4
		case occupied[si]:
			fill, stroke, strokeW, z = 0x167896A0, 0x5F8CAAB4, 1.0, 3
		default:
			fill, stroke, strokeW, z = 0x403ACCBE, 0xE196F0E6, 1.0, 3
		}
		cx := (sp.X - CropX) * ScaleS
		cy := (sp.Y - CropY) * ScaleS
		pts := [][2]float64{
			{cx, cy - 6.9375},
			{cx + 13.875, cy},
			{cx, cy + 6.9375},
			{cx - 13.875, cy},
		}
		cp.add(renderCmd{kind: rkPolygon, pts: pts, fill: fill, stroke: stroke, strokeW: strokeW, z: z, seq: 20})
	}
	// DecorHint (auto-sized, z=1900).
	opt := TextOptions{PixelFont: true, SizeDip: 10.0, ColorARGB: 0xFFC4F6EC, Align: 0, VAlign: 0}
	tw, th := cp.measure(renderDecorHintText, 0, opt)
	if tw <= 0 {
		tw = float64(len([]rune(renderDecorHintText))) * 10.0
	}
	if th <= 0 {
		th = 13.0
	}
	bw := tw + 12.0
	bh := th + 5.0
	cp.add(renderCmd{kind: rkRoundRect, x: 4.0, y: 4.0, w: bw, h: bh, radius: 4.0, strokeW: 1.0,
		fill: 0xE8101822, stroke: 0xE664DCC8, z: 1900, seq: 21})
	cp.add(renderCmd{kind: rkText, text: renderDecorHintText, opt: opt, x: 10.0, y: 6.0, w: tw + 1, h: th + 1, z: 1900, seq: 22})
}

// --- seats ------------------------------------------------------------------

func (cp *renderComposer) addSeat(i int) {
	w := cp.w
	st := &w.Stations[i]
	sx, sy, sz := st.SeatX(), st.SeatY(), st.SeatZ()
	seat := w.Seats[i]
	if seat == nil {
		cp.addChairAt(i, sx, sy, sz)
		return
	}
	switch seat.Phase {
	case "at", "linger":
		item := w.SessionByID[seat.ID]
		state := "idle"
		if seat.Phase != "linger" && item != nil {
			if es := item.EffectiveState(); es != "" && es != "idle" {
				state = es
			}
		}
		if cp.chatTargetSpeaking(i) {
			state = "chat_respond"
		} else if state == "idle" && item != nil {
			fidget := math.Mod(cp.now+float64(hashLE32(item.ID)%24000), 24000.0)
			if fidget >= 6000 && fidget < 6960 {
				state = "idle_yawn"
			} else if fidget >= 16000 && fidget < 16960 {
				state = "idle_sip"
			}
		}
		cp.addSeated(i, st, state, item)
		cp.addSubwhales(i, sx, sy, sz)
	case "in", "out":
		_, pos, flip, ok := w.TravelRenderState(i, cp.now)
		if !ok {
			cp.addChairAt(i, sx, sy, sz)
			return
		}
		cp.addChairAt(i, sx, sy, sz)
		animName := "enter_run"
		if seat.Phase == "out" {
			animName = "sneak_out"
		}
		cp.addTravelWhale(i, pos, animName, flip, 1.0, false, seat.ID)
	case "away", "return":
		cp.addChairAt(i, sx, sy, sz)
		if trip := w.IdleTrips[i]; trip != nil {
			cp.addIdleTrip(i, trip, seat)
		}
	default:
		cp.addChairAt(i, sx, sy, sz)
	}
}

func (cp *renderComposer) addSeated(i int, st *Station, state string, item *Session) {
	w := cp.w
	a := w.Assets
	sx, sy, sz := st.SeatX(), st.SeatY(), st.SeatZ()
	base := 30 + i*16
	visual, ok := StateVisuals[state]
	if !ok || visual.Anim == "" {
		visual = StateVisuals["idle"]
	}
	animName := visual.Anim
	def, frames, ok := cp.whaleAnim(animName)
	if !ok {
		animName = "cooldown_play"
		def, frames, ok = cp.whaleAnim(animName)
	}
	if !ok {
		return
	}
	idx := frameIdx(cp.now, float64(i)*83.0, def.FPS, animFrameCount(def, len(frames)))
	z := roundHalfEven(sz)
	cp.addWhaleFrame(frames, idx, sx, sy, false, 1.0, z, base+2)
	if item != nil {
		cp.addHat(item.ID, animName, idx, sx, sy, false, 1.0, z, base+3, false)
	}
	if visual.Overlay != "" {
		if od, ok := OverlayAnims[visual.Overlay]; ok {
			if fr := a.OverlayFrames[visual.Overlay]; len(fr) > 0 {
				oi := frameIdx(cp.now, float64(i)*61.0, od.FPS, animFrameCount(od, len(fr)))
				left := ((st.MonX() - 40.0) - CropX) * ScaleS
				top := ((st.MonY() - 45.0) - CropY) * ScaleS
				cp.addSprite(fr[oi], left, top, 80.0*ScaleS, 90.0*ScaleS, true, false, 1.0, roundHalfEven(sz)+10, base+0)
			}
		}
	}
	if visual.Bubble != "" {
		if fr := a.EffectFrames[visual.Bubble]; fr != nil {
			off, ok := EffectOffsets[visual.Bubble]
			if ok {
				bob := 0.0
				switch visual.Bubble {
				case "alert_bubble":
					bob = math.Sin(cp.now/190.0+float64(i)) * 2.6
				case "slack_bubble":
					bob = math.Sin(cp.now/420.0+float64(i)) * 2.4
				case "music_note":
					bob = math.Sin(cp.now/380.0+float64(i)*1.4) * 2.8
				}
				cx := sx + off.X
				cy := sy + off.Y + bob
				half := EffectSize * EffectScale / 2.0
				left := ((cx - half - CropX) * ScaleS)
				top := ((cy - half - CropY) * ScaleS)
				cp.addSprite(fr, left, top, renderEffectSizeDip, renderEffectSizeDip, true, false, 1.0, 1000, base+4)
			}
		}
	}
	if visual.Dot != "" {
		if fr := a.EffectFrames[visual.Dot]; fr != nil {
			if off, ok := EffectOffsets[visual.Dot]; ok {
				cx := sx + off.X
				cy := sy + off.Y
				half := EffectSize * EffectScale / 2.0
				left := ((cx - half - CropX) * ScaleS)
				top := ((cy - half - CropY) * ScaleS)
				cp.addSprite(fr, left, top, renderEffectSizeDip, renderEffectSizeDip, true, false, 1.0, 1001, base+5)
			}
		}
	}
}

// addSubwhales draws (read-only) the four sub-slots of seat i from w.SubSlots.
func (cp *renderComposer) addSubwhales(i int, seatX, seatY, seatZ float64) {
	w := cp.w
	a := w.Assets
	now := cp.now
	base := 30 + i*16
	for j := 0; j < 4; j++ {
		if j >= len(SubFloorOffsets) {
			break
		}
		slotKey := i*4 + j
		slot := w.SubSlots[slotKey]
		if slot == nil || slot.ID == "" {
			continue
		}
		off := SubFloorOffsets[j]
		baseX := seatX + off.X
		baseY := seatY + off.Y
		z := roundHalfEven(seatZ + off.Y)
		seqImg := base + 6 + 2*j
		seqSh := base + 7 + 2*j

		draw := func(animName string, cx, cy float64, flip bool, opacity float64, shadowCY float64) {
			frames := a.SubFrames[animName]
			def, ok := SubAnims[animName]
			if !ok || len(frames) == 0 {
				return
			}
			idx := frameIdx(now, float64(slotKey)*37.0, def.FPS, animFrameCount(def, len(frames)))
			left := ((cx - SubPivotX*SubScale) - CropX) * ScaleS
			top := ((cy - SubPivotY*SubScale) - CropY) * ScaleS
			cp.addSprite(frames[idx], left, top, renderSubWDip, renderSubHDip, true, flip, opacity, z, seqImg)
			if opacity > 0.01 {
				sLeft := ((shadowCY - CropX) * ScaleS) - 7.5
				sTop := ((shadowCY - 2.0 - CropY) * ScaleS) - 1.6
				_, r, g, b := splitARGB(colSubShadow)
				cp.add(renderCmd{kind: rkEllipseSolid, cx: sLeft + 7.5, cy: sTop + 1.6, rx: 7.5, ry: 1.6,
					color: uint32(r)<<16 | uint32(g)<<8 | uint32(b) | 0xff000000, opacity: float64(68) / 255.0 * opacity,
					z: roundHalfEven(shadowCY) - 1, seq: seqSh})
			}
		}

		switch slot.Phase {
		case "enter":
			elapsed := now - slot.StartedAt
			if slot.Duration > 0 && elapsed < slot.Duration {
				p := clampF(elapsed/slot.Duration, 0, 1)
				x := slot.FromX + (slot.ToX-slot.FromX)*p
				y := slot.FromY + (slot.ToY-slot.FromY)*p
				draw("enter_run", x, y, slot.ToX < slot.FromX, 1.0, y)
				continue
			}
			// Enter finished: render the resting active pose.
			anim := slot.State
			if anim != "typing" && anim != "waiting_approval" {
				anim = "typing"
			}
			draw(anim, baseX, baseY, false, 1.0, baseY)
		case "active":
			anim := slot.State
			if anim != "typing" && anim != "waiting_approval" {
				anim = "typing"
			}
			draw(anim, baseX, baseY, false, 1.0, baseY)
		case "done":
			elapsed := now - slot.StartedAt
			if elapsed < SubDoneMs {
				draw("done", slot.FromX, slot.FromY, false, 1.0, slot.FromY)
			} else {
				// Fallback if sim hasn't flipped done->exit yet.
				cp.drawSubExit(slotKey, slot, base, seqImg, seqSh, z, slot.StartedAt+SubDoneMs, a, now)
			}
		case "exit":
			cp.drawSubExit(slotKey, slot, base, seqImg, seqSh, z, slot.StartedAt, a, now)
		}
	}
}

func (cp *renderComposer) drawSubExit(slotKey int, slot *SubSlot, base, seqImg, seqSh int, z, startedAt float64, a *Assets, now float64) {
	fromX, fromY := slot.FromX, slot.FromY
	toX, toY := slot.ToX, slot.ToY
	if toX == 0 && toY == 0 {
		toX, toY = SubEntranceX, SubEntranceY
	}
	dur := slot.Duration
	if dur <= 0 {
		dist := math.Hypot(toX-fromX, toY-fromY)
		dur = math.Max(150.0, dist/SubExitSpeed*1000.0)
	}
	elapsed := now - startedAt
	if elapsed >= dur {
		return
	}
	p := clampF(elapsed/dur, 0, 1)
	eased := p * p
	lift := math.Sin(p*math.Pi) * 4.0
	x := fromX + (toX-fromX)*eased
	y := fromY + (toY-fromY)*eased - lift
	opacity := 1.0
	if p >= 0.75 {
		opacity = math.Max(0, (1-p)/0.25)
	}
	frames := a.SubFrames["exit_run"]
	def, ok := SubAnims["exit_run"]
	if !ok || len(frames) == 0 {
		return
	}
	idx := frameIdx(now, float64(slotKey)*37.0, def.FPS, animFrameCount(def, len(frames)))
	left := ((x - SubPivotX*SubScale) - CropX) * ScaleS
	top := ((y - SubPivotY*SubScale) - CropY) * ScaleS
	cp.addSprite(frames[idx], left, top, renderSubWDip, renderSubHDip, true, toX < fromX, opacity, z, seqImg)
	if opacity > 0.01 {
		shadowCY := y + lift
		sLeft := ((shadowCY - CropX) * ScaleS) - 7.5
		sTop := ((shadowCY - 2.0 - CropY) * ScaleS) - 1.6
		_, r, g, b := splitARGB(colSubShadow)
		cp.add(renderCmd{kind: rkEllipseSolid, cx: sLeft + 7.5, cy: sTop + 1.6, rx: 7.5, ry: 1.6,
			color: uint32(r)<<16 | uint32(g)<<8 | uint32(b) | 0xff000000, opacity: float64(68) / 255.0 * opacity,
			z: roundHalfEven(shadowCY) - 1, seq: seqSh})
	}
}

// whaleApproachZ lifts a walking whale's depth to the seated depth while it
// is in the approach zone of its own chair. Without this the desk (drawn at
// z=DeskY) covers the whale for the last few pixels of the walk to the seat
// (SeatY=DeskY-4) and the first pixels of leaving it, which looked like the
// whale diving under the desk.
func (cp *renderComposer) whaleApproachZ(i int, pos Point) float64 {
	if i < 0 || i >= 6 {
		return pos.Y
	}
	st := &cp.w.Stations[i]
	if math.Abs(pos.X-st.SeatX()) <= 72.0 && math.Abs(pos.Y-st.SeatY()) <= 40.0 {
		if sz := st.SeatZ(); sz > pos.Y {
			return sz
		}
	}
	return pos.Y
}

// addTravelWhale renders a whale walking between the door and its seat (or
// sneaking out in an idle trip).
func (cp *renderComposer) addTravelWhale(i int, pos Point, animName string, flip bool, opacity float64, sneak bool, sessionID string) {
	a := cp.w.Assets
	def, ok := Animations[animName]
	if !ok {
		return
	}
	frames := a.WhaleFrames[animName]
	idx := frameIdx(cp.now, float64(i)*83.0, def.FPS, animFrameCount(def, len(frames)))
	z := roundHalfEven(cp.whaleApproachZ(i, pos))
	base := 30 + i*16
	cp.addWhaleFrame(frames, idx, pos.X, pos.Y, flip, opacity, z, base+2)
	if sneak {
		cp.addWhaleShadow(i, pos, 30.0, 6.2, math.Max(0, opacity*0.95))
		if opacity > 0.01 {
			cp.addHat(sessionID, animName, idx, pos.X, pos.Y, flip, opacity, z, base+3, false)
		}
	} else {
		cp.addWhaleShadow(i, pos, 40.0, 8.0, 0.95)
		cp.addHat(sessionID, animName, idx, pos.X, pos.Y, flip, 1.0, z, base+3, false)
	}
}

func tripProgress(trip *IdleTrip, now float64) float64 {
	elapsed := math.Max(0, now-trip.StartedAt)
	if trip.Duration > 0 {
		return math.Min(1.0, elapsed/trip.Duration)
	}
	return 1.0
}

func tripStayPoint(trip *IdleTrip) Point {
	if trip.StayAt != nil {
		return *trip.StayAt
	}
	if len(trip.Points) > 0 {
		return trip.Points[len(trip.Points)-1]
	}
	return Point{}
}

// addIdleWhale draws an off-duty whale from the idle sheets.
func (cp *renderComposer) addIdleWhale(i int, pos Point, animName string, flip bool, sessionID string, override int) {
	a := cp.w.Assets
	frames := a.IdleFrames[animName]
	def, ok := IdleAnims[animName]
	if !ok {
		def, ok = IdleExtraAnims[animName]
	}
	if !ok || len(frames) == 0 {
		return
	}
	var idx int
	if override >= 0 {
		idx = override
		if idx >= len(frames) {
			idx = len(frames) - 1
		}
	} else {
		idx = frameIdx(cp.now, float64(i)*83.0, def.FPS, animFrameCount(def, len(frames)))
	}
	bob := 0.0
	if animName == "walk_idle" {
		bob = -math.Abs(math.Sin(cp.now/115.0+float64(i)*1.7)) * 2.4
	}
	z := roundHalfEven(cp.whaleApproachZ(i, pos))
	base := 30 + i*16
	cp.addWhaleFrame(frames, idx, pos.X, pos.Y+bob, flip, 1.0, z, base+2)
	cp.addWhaleShadow(i, pos, 24.0, 5.5, 0.95)
	cp.addHat(sessionID, animName, idx, pos.X, pos.Y+bob, flip, 1.0, z, base+3, true)
}

func (cp *renderComposer) addIdleTrip(i int, trip *IdleTrip, seat *Seat) {
	w := cp.w
	now := cp.now
	sessionID := ""
	if seat != nil && seat.ID != "" {
		sessionID = seat.ID
	}
	if sessionID == "" {
		sessionID = trip.SessionID
	}
	currentPos := func(p float64) Point {
		if pp, ok := w.IdleTripCurrentPos(i, now); ok {
			return pp
		}
		return pointAlong(trip.Points, trip.Total, p)
	}
	switch trip.Mode {
	case "return":
		p := tripProgress(trip, now)
		pos := currentPos(p)
		flip := testMovesLeft(trip.Points, trip.Total, p)
		cp.addIdleWhale(i, pos, "walk_idle", flip, sessionID, -1)
	case "look":
		cp.addIdleWhale(i, tripStayPoint(trip), "curious_look", false, sessionID, -1)
	case "wake":
		wakeElapsed := math.Max(0, now-trip.WakeStartedAt)
		override := int(math.Min(3, math.Floor(wakeElapsed/200.0)))
		if override < 0 {
			override = 0
		}
		cp.addIdleWhale(i, tripStayPoint(trip), "wake_stretch", false, sessionID, override)
	case "stay":
		pos := tripStayPoint(trip)
		if trip.Activity == "chat" {
			line, ok := cp.chatLineAt(trip)
			animName := "chat_listen"
			if ok && line.Who == "visitor" {
				animName = "chat_talk"
			}
			flip := false
			if trip.ChatTargetSeat >= 0 && trip.ChatTargetSeat < 6 {
				flip = w.Stations[trip.ChatTargetSeat].SeatX() < pos.X
			}
			cp.addIdleWhale(i, pos, animName, flip, sessionID, -1)
			if ok && now < trip.StayUntil && cp.chatStillListening(trip) {
				cp.addChatBubble(i, trip, line)
				cp.addChatEmote(i, trip, line)
			}
			return
		}
		animName := trip.StayAnim
		if animName == "" {
			switch trip.Activity {
			case "drink_water", "drink_coffee":
				animName = "drink_water"
			case "nap_lounge":
				animName = "nap_lounge"
			default:
				animName = "walk_idle"
			}
		}
		cp.addIdleWhale(i, pos, animName, false, sessionID, -1)
		if trip.Activity == "drink_water" && now < trip.StayUntil {
			cp.addIdleEmote(i, trip)
		}
	case "walk", "leave":
		p := tripProgress(trip, now)
		pos := currentPos(p)
		flip := testMovesLeft(trip.Points, trip.Total, p)
		if trip.Mode == "leave" {
			remaining := trip.Total * (1 - p)
			opacity := 1.0
			if remaining <= 34.0 {
				opacity = math.Max(0, remaining/34.0)
			}
			cp.addTravelWhale(i, pos, "sneak_out", flip, opacity, true, sessionID)
		} else {
			cp.addIdleWhale(i, pos, "walk_idle", flip, sessionID, -1)
		}
	}
}

// --- chat / emote / badge / ambient -----------------------------------------

func (cp *renderComposer) chatLineAt(trip *IdleTrip) (ChatLine, bool) {
	if trip == nil || len(IdleChatScripts) == 0 {
		return ChatLine{}, false
	}
	si := trip.ChatScriptIndex % len(IdleChatScripts)
	if si < 0 {
		si += len(IdleChatScripts)
	}
	script := IdleChatScripts[si]
	if len(script) == 0 {
		return ChatLine{}, false
	}
	lineIdx := int(math.Floor((cp.now - trip.ChatStartAt) / IdleChatLineMs))
	if lineIdx < 0 {
		lineIdx = 0
	}
	if lineIdx >= len(script) {
		lineIdx = len(script) - 1
	}
	return script[lineIdx], true
}

func (cp *renderComposer) chatStillListening(trip *IdleTrip) bool {
	w := cp.w
	ti := trip.ChatTargetSeat
	if ti < 0 || ti >= 6 {
		return false
	}
	ts := w.Seats[ti]
	if ts == nil || ts.Phase != "at" {
		return false
	}
	item := w.SessionByID[ts.ID]
	if item == nil {
		return false
	}
	return TestWorkingState(item.EffectiveState())
}

func (cp *renderComposer) chatTargetSpeaking(seatIdx int) bool {
	for _, trip := range cp.w.IdleTrips {
		if trip == nil || trip.Mode != "stay" || trip.Activity != "chat" {
			continue
		}
		if trip.ChatTargetSeat != seatIdx {
			continue
		}
		if cp.now >= trip.StayUntil {
			continue
		}
		if line, ok := cp.chatLineAt(trip); ok && line.Who == "target" {
			return true
		}
	}
	return false
}

func (cp *renderComposer) addChatBubble(i int, trip *IdleTrip, line ChatLine) {
	w := cp.w
	var anchorX, anchorY float64
	if line.Who == "target" {
		ti := trip.ChatTargetSeat
		if ti < 0 || ti >= 6 {
			return
		}
		ts := &w.Stations[ti]
		anchorX = ts.SeatX()
		anchorY = ts.SeatY() - 142.0
	} else {
		stay := tripStayPoint(trip)
		anchorX = stay.X
		anchorY = stay.Y - 68.0
	}
	stack := 0
	for _, other := range w.IdleTrips {
		if other == nil || other == trip || other.SessionID == trip.SessionID {
			continue
		}
		if other.Mode == "stay" && other.Activity == "chat" && other.SeatIndex < i {
			stack++
		}
	}
	anchorY -= float64(stack) * 118.0

	bw := renderChatWidthDip
	optM := TextOptions{PixelFont: true, SizeDip: 11.0, ColorARGB: 0xFF2B2112, Align: 1, VAlign: 0, Wrap: true}
	innerW := bw - 2*renderChatBorder - 2*renderChatPadX
	_, textH := cp.measure(line.Text, innerW, optM)
	if textH <= 0 {
		textH = 15.0
	}
	borderH := textH + 5.0
	bh := borderH + 5.0
	if bh <= 0 {
		bh = 22.0
	}
	left := ((anchorX - CropX) * ScaleS) - bw/2
	if left < 4.0 {
		left = 4.0
	}
	if maxL := WinW - bw - 4.0; left > maxL {
		left = maxL
	}
	top := ((anchorY - CropY) * ScaleS) - bh
	if top < 4.0 {
		top = 4.0
	}
	if maxT := WinH - bh - 4.0; top > maxT {
		top = maxT
	}
	seq := 230 + i*4
	cp.add(renderCmd{kind: rkRoundRect, x: left, y: top, w: bw, h: borderH, radius: 4.0, strokeW: renderChatBorder,
		fill: 0xFFFFF6D8, stroke: 0xFF5A4A2A, z: 1600, seq: seq})
	y0 := top + borderH - 1.0
	cx := left + bw/2
	pts := [][2]float64{{cx - 5.0, y0}, {cx + 5.0, y0}, {cx, y0 + 6.0}}
	cp.add(renderCmd{kind: rkPolygon, pts: pts, fill: 0xFFFFF6D8, stroke: 0xFF5A4A2A, strokeW: 1.2, z: 1600, seq: seq + 1})
	optDraw := TextOptions{PixelFont: true, SizeDip: 11.0, ColorARGB: 0xFF2B2112, Align: 1, VAlign: 0, Wrap: true}
	cp.add(renderCmd{kind: rkText, text: line.Text, opt: optDraw,
		x: left + renderChatBorder + renderChatPadX, y: top + renderChatBorder + renderChatPadY,
		w: innerW, h: textH, z: 1600, seq: seq + 2})
}

func (cp *renderComposer) addChatEmote(i int, trip *IdleTrip, line ChatLine) {
	a := cp.w.Assets
	name := line.Emote
	if name == "" {
		name = "ellipsis"
	}
	fr := a.EffectExtraFrames[name]
	if fr == nil {
		return
	}
	var emX, emY float64
	if line.Who == "target" {
		ti := trip.ChatTargetSeat
		if ti < 0 || ti >= 6 {
			return
		}
		ts := &cp.w.Stations[ti]
		emX = ts.SeatX() + 42.0
		emY = ts.SeatY() - 108.0
	} else {
		stay := tripStayPoint(trip)
		emX = stay.X + 26.0
		emY = stay.Y - 54.0
	}
	left := ((emX - CropX) * ScaleS) - 7.0
	top := ((emY - CropY) * ScaleS) - 7.0
	cp.addSprite(fr, left, top, 14.0, 14.0, true, false, 1.0, 1590, 270+i)
}

func (cp *renderComposer) addIdleEmote(i int, trip *IdleTrip) {
	stay := tripStayPoint(trip)
	stayT := math.Max(0, cp.now-trip.StayStartAt)
	frac := math.Mod(stayT/1000.0, 1.7) / 1.7
	if frac < 0 {
		frac += 1.0
	}
	var opacity float64
	if frac < 0.18 {
		opacity = frac / 0.18
	} else {
		opacity = math.Max(0, (1-frac)/0.82)
	}
	if opacity <= 0.001 {
		return
	}
	left := ((stay.X - CropX) * ScaleS) + 6.0 + frac*5.0
	top := ((stay.Y - CropY) * ScaleS) - 18.0 - frac*11.0
	if left > WinW-48.0-2.0 {
		left = WinW - 48.0 - 2.0
	}
	if left < 2.0 {
		left = 2.0
	}
	if top < 2.0 {
		top = 2.0
	}
	opt := TextOptions{PixelFont: true, SizeDip: 10.5, ColorARGB: 0xFFBFE9FF, Align: 0, VAlign: 0, Wrap: false}
	const text = "咕噜咕噜"
	tw, th := cp.measure(text, 0, opt)
	if tw <= 0 {
		tw = 42.0
	}
	if th <= 0 {
		th = 13.0
	}
	a := uint32(clampF(opacity, 0, 1)*255.0 + 0.5)
	opt.ColorARGB = (a << 24) | 0x00BFE9FF
	cp.add(renderCmd{kind: rkText, text: text, opt: opt, x: left, y: top, w: tw + 2.0, h: th + 2.0, z: 1550, seq: 220 + i})
}

func (cp *renderComposer) addQueueBadge() {
	w := cp.w
	if !w.QueueBadgeVisible || w.QueueBadgeText == "" {
		return
	}
	opt := TextOptions{PixelFont: true, SizeDip: 12.0, Bold: true, ColorARGB: 0xFFFFFFFF, Align: 1, VAlign: 1}
	tw, th := cp.measure(w.QueueBadgeText, 0, opt)
	if th <= 0 {
		th = 14.0
	}
	bw := math.Max(26.0, tw+12.0)
	bh := th + 5.0
	x, y := 113.5, 68.75
	cp.add(renderCmd{kind: rkRoundRect, x: x, y: y, w: bw, h: bh, radius: 10.0, strokeW: 1.5,
		fill: 0xF0F59E0B, stroke: 0xFFFFFFFF, z: 1500, seq: 200})
	cp.add(renderCmd{kind: rkText, text: w.QueueBadgeText, opt: opt, x: x, y: y, w: bw, h: bh, z: 1500, seq: 201})
}

func (cp *renderComposer) addAmbient() {
	w := cp.w
	a := w.Assets
	now := cp.now
	if cf := a.AmbientFrames["cooler_bubble"]; len(cf) > 0 {
		ci := int(math.Floor(now/550.0)) % len(cf)
		if ci < 0 {
			ci += len(cf)
		}
		cx, cy := 1088.0, 392.0
		z := 3.0
		if pos, ok := w.PropState["water_cooler"]; ok {
			cx = pos.X - 2.0
			cy = pos.Y - 68.0
			z = roundHalfEven(pos.Y) + 1
		}
		cy += math.Sin(now/780.0) * 5.0
		left := ((cx - CropX) * ScaleS) - 7.0
		top := ((cy - CropY) * ScaleS) - 7.0
		cp.addSprite(cf[ci], left, top, 14.0, 14.0, true, false, 0.78, z, 300)
	}
	if df := a.AmbientFrames["dust"]; len(df) > 0 && len(AmbientDustBases) >= 3 {
		for dq := 0; dq < 3; dq++ {
			base := AmbientDustBases[dq]
			idx := int(math.Floor(now/650.0+float64(dq))) % len(df)
			if idx < 0 {
				idx += len(df)
			}
			dpx := base.X + math.Sin(now/5200.0+float64(dq)*1.9)*20.0
			dpy := base.Y + math.Cos(now/4100.0+float64(dq)*1.3)*12.0 - math.Mod(now/9000.0+float64(dq)*0.3, 1.0)*14.0
			left := ((dpx - CropX) * ScaleS) - 5.5
			top := ((dpy - CropY) * ScaleS) - 5.5
			op := 0.28 + 0.25*math.Abs(math.Sin(now/2600.0+float64(dq)))
			cp.addSprite(df[idx], left, top, 11.0, 11.0, true, false, op, 4, 301+dq)
		}
	}
}

func (cp *renderComposer) addHover() {
	w := cp.w
	text := w.HoverText
	if text == "" {
		return
	}
	opt := TextOptions{PixelFont: true, SizeDip: 12.0, ColorARGB: 0xFFFFFFFF, Align: 0, VAlign: 0}
	tw, th := cp.measure(text, 0, opt)
	if tw <= 0 || th <= 0 {
		return
	}
	bw := tw + 12.0
	bh := th + 4.0
	x := w.HoverAnchorX
	y := w.HoverAnchorY - bh - 4.0
	if w.HoverAnchorX == 0 && w.HoverAnchorY == 0 {
		x = 6.0
		y = WinH - bh - 6.0
	}
	if x < 2.0 {
		x = 2.0
	}
	if x+bw > WinW-2.0 {
		x = WinW - bw - 2.0
	}
	if x < 2.0 {
		x = 2.0
	}
	if y < 2.0 {
		y = 2.0
	}
	if y+bh > WinH-2.0 {
		y = WinH - bh - 2.0
	}
	cp.add(renderCmd{kind: rkRoundRect, x: x, y: y, w: bw, h: bh, radius: 4.0, strokeW: 1.0,
		fill: 0xF5121822, stroke: 0xFF60A5FA, z: 2500, seq: 400})
	cp.add(renderCmd{kind: rkText, text: text, opt: opt, x: x + 6.0, y: y + 2.0, w: tw + 1, h: th + 1, z: 2500, seq: 401})
}

// --- text measuring & rasterisation -----------------------------------------

func (cp *renderComposer) measure(text string, widthDip float64, opt TextOptions) (float64, float64) {
	if cp.w.Text != nil {
		w, h := cp.w.Text.measure(0, text, widthDip, cp.dpi, opt)
		if w > 0 || h > 0 {
			return w, h
		}
	}
	// Fallback when GDI/font is unavailable: approximate metrics so layouts
	// stay sane instead of collapsing to zero.
	runes := float64(len([]rune(text)))
	if runes <= 0 {
		return 0, 0
	}
	size := opt.SizeDip
	if size <= 0 {
		size = 12.0
	}
	lineW := runes * size * 0.95
	lines := 1.0
	if opt.Wrap && widthDip > 0 && lineW > widthDip {
		lines = math.Ceil(lineW / widthDip)
		lineW = widthDip
	}
	return lineW, lines * size * 1.35
}

func splitARGB(c uint32) (a, r, g, b byte) {
	return byte((c >> 24) & 0xff), byte((c >> 16) & 0xff), byte((c >> 8) & 0xff), byte(c & 0xff)
}

func (cp *renderComposer) render(c *Canvas) {
	sort.SliceStable(cp.cmds, func(i, j int) bool {
		if cp.cmds[i].z != cp.cmds[j].z {
			return cp.cmds[i].z < cp.cmds[j].z
		}
		return cp.cmds[i].seq < cp.cmds[j].seq
	})
	dpi := cp.dpi
	for k := range cp.cmds {
		cmd := &cp.cmds[k]
		switch cmd.kind {
		case rkSprite:
			c.DrawSprite(cmd.sprite, cmd.x, cmd.y, cmd.w, cmd.h, dpi, DrawOpts{Nearest: cmd.nearest, FlipX: cmd.flip, Opacity: cmd.opacity})
		case rkEllipseRadial:
			a, r, g, b := splitARGB(cmd.color)
			aa := byte(clampF(float64(a)*cmd.opacity, 0, 255) + 0.5)
			c.FillEllipseRadial(cmd.cx*dpi, cmd.cy*dpi, cmd.rx*dpi, cmd.ry*dpi, r, g, b, aa)
		case rkEllipseSolid:
			a, r, g, b := splitARGB(cmd.color)
			aa := byte(clampF(float64(a)*cmd.opacity, 0, 255) + 0.5)
			c.FillEllipse(cmd.cx*dpi, cmd.cy*dpi, cmd.rx*dpi, cmd.ry*dpi, r, g, b, aa)
		case rkRoundRect:
			c.FillStrokeRoundRect(cmd.x*dpi, cmd.y*dpi, cmd.w*dpi, cmd.h*dpi, cmd.radius*dpi, cmd.strokeW*dpi, cmd.fill, cmd.stroke)
		case rkPolygon:
			pts := make([][2]float64, len(cmd.pts))
			for i, p := range cmd.pts {
				pts[i] = [2]float64{p[0] * dpi, p[1] * dpi}
			}
			c.FillStrokePolygon(pts, cmd.fill, cmd.stroke, cmd.strokeW*dpi)
		case rkText:
			c.drawText(cp.w.Text, cmd.text, cmd.x, cmd.y, cmd.w, cmd.h, dpi, cmd.opt)
		}
	}
}
