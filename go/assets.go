package main

// Asset loading for the Go port: decodes the PNG sheets from PetDir once and
// slices every animation/effect frame into sprites (see loadPNG / Sprite.crop
// in gfx.go).

import (
	"fmt"
	"os"
	"path/filepath"
)

// Assets holds every decoded sprite sheet frame plus the paths of the
// non-bitmap resources (tray icon and UI font).
type Assets struct {
	PetDir string
	BGs    map[string]*Sprite // key = theme name (default/christmas/...)
	// WhaleFrames: Animations (6) + SeatedFidgetAnims (3), 40x40 frames.
	WhaleFrames       map[string][]*Sprite
	HatFrames         []*Sprite            // hats_spritesheet.png, 11 frames of 40x40
	HatTrim           []*Sprite            // each hat cropped to its opaque bbox (side dock overlay)
	DockFrames        [3][4]*Sprite        // whale_mini_side_spritesheet.png: working / waiting_approval / done_notify
	EffectFrames      map[string]*Sprite   // effects_spritesheet.png, 16x16
	EffectExtraFrames map[string]*Sprite   // effects_extra_spritesheet.png, 16x16
	AmbientFrames     map[string][]*Sprite // office_ambient_extras.png, 16x16
	OverlayFrames     map[string][]*Sprite // screen_overlays.png, 80x90
	SubFrames         map[string][]*Sprite // sub_whale_spritesheet.png, 28x24
	IdleFrames        map[string][]*Sprite // IdleAnims + IdleExtraAnims, 40x40
	DoorFrames        []*Sprite            // door_anim.png, 3 frames of 240x320
	Chair             *Sprite              // empty_chair.png, 40x40
	DeskPlant         *Sprite              // desk_plant.png
	DeskClean         *Sprite              // desk_clean.png
	PropSprites       map[string]*Sprite   // PropDefs[id].File, keyed by prop id
	TrayIconPath      string
	FontPath          string
}

// loadAssetPNG loads petDir/name. Missing-file errors are returned as-is
// (os.ReadFile already carries the path); other decode errors are annotated
// with the file name.
func loadAssetPNG(petDir, name string) (*Sprite, error) {
	sp, err := loadPNG(filepath.Join(petDir, filepath.FromSlash(name)))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, err
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return sp, nil
}

// loadAssets loads every PNG required by the renderer/simulation from petDir.
// Any missing required PNG fails the whole load with an error naming the file.
func loadAssets(petDir string) (*Assets, error) {
	a := &Assets{
		PetDir:            petDir,
		BGs:               make(map[string]*Sprite, len(ThemeFiles)),
		WhaleFrames:       make(map[string][]*Sprite, len(Animations)+len(SeatedFidgetAnims)),
		EffectFrames:      make(map[string]*Sprite, 4),
		EffectExtraFrames: make(map[string]*Sprite, len(EffectExtraNames)),
		AmbientFrames:     make(map[string][]*Sprite, 2),
		OverlayFrames:     make(map[string][]*Sprite, len(OverlayAnims)),
		SubFrames:         make(map[string][]*Sprite, len(SubAnims)),
		IdleFrames:        make(map[string][]*Sprite, len(IdleAnims)+len(IdleExtraAnims)),
		PropSprites:       make(map[string]*Sprite, len(PropDefs)),
		TrayIconPath:      filepath.Join(petDir, "whale-tray.ico"),
		FontPath:          filepath.Join(petDir, "fonts", "fusion-pixel-12px-proportional-sc.ttf"),
	}

	// Theme backgrounds: 1344x756, keyed by concrete theme name.
	for _, theme := range ThemeOrder {
		if theme == "auto" {
			continue
		}
		file, ok := ThemeFiles[theme]
		if !ok {
			continue
		}
		sp, err := loadAssetPNG(petDir, file)
		if err != nil {
			return nil, err
		}
		a.BGs[theme] = sp
	}

	// Main whale sheet: 240x240, 6x6 cells of 40x40.
	whaleSheet, err := loadAssetPNG(petDir, "whale_spritesheet.png")
	if err != nil {
		return nil, err
	}
	for name, def := range Animations {
		frames := make([]*Sprite, 0, def.Frames)
		for f := 0; f < def.Frames; f++ {
			frames = append(frames, whaleSheet.crop((def.ColStart+f)*40, def.Row*40, 40, 40))
		}
		a.WhaleFrames[name] = frames
	}

	// Seated fidget sheet: 160x120, 4x3 cells of 40x40.
	fidgetSheet, err := loadAssetPNG(petDir, "whale_seated_fidget_spritesheet.png")
	if err != nil {
		return nil, err
	}
	for name, def := range SeatedFidgetAnims {
		frames := make([]*Sprite, 0, def.Frames)
		for f := 0; f < def.Frames; f++ {
			frames = append(frames, fidgetSheet.crop((def.ColStart+f)*40, def.Row*40, 40, 40))
		}
		a.WhaleFrames[name] = frames
	}

	// Hats: 440x40 strip, 11 frames of 40x40 (the 12th "none" style has no frame).
	hatsSheet, err := loadAssetPNG(petDir, "hats_spritesheet.png")
	if err != nil {
		return nil, err
	}
	a.HatFrames = make([]*Sprite, 0, 11)
	for f := 0; f < 11; f++ {
		a.HatFrames = append(a.HatFrames, hatsSheet.crop(f*40, 0, 40, 40))
	}
	a.HatTrim = make([]*Sprite, len(a.HatFrames))
	for i, hf := range a.HatFrames {
		if x0, y0, x1, y1, ok := spriteOpaqueBounds(hf); ok {
			a.HatTrim[i] = hf.crop(x0, y0, x1-x0+1, y1-y0+1)
		}
	}

	// Side-dock mini whale sheet (assets v1.0): 160x120, 4x3 cells of 40x40.
	// Row 0 working, row 1 waiting_approval, row 2 done_notify. Loaded
	// optionally so an old asset tree still boots in office mode.
	if dockSheet, derr := loadAssetPNG(petDir, "whale_mini_side_spritesheet.png"); derr == nil {
		for row := 0; row < 3; row++ {
			for col := 0; col < 4; col++ {
				a.DockFrames[row][col] = dockSheet.crop(col*40, row*40, 40, 40)
			}
		}
	}

	// Effects: 64x16, four fixed 16x16 cells.
	effectSheet, err := loadAssetPNG(petDir, "effects_spritesheet.png")
	if err != nil {
		return nil, err
	}
	a.EffectFrames["alert_bubble"] = effectSheet.crop(0, 0, 16, 16)
	a.EffectFrames["unread_dot"] = effectSheet.crop(16, 0, 16, 16)
	a.EffectFrames["slack_bubble"] = effectSheet.crop(32, 0, 16, 16)
	a.EffectFrames["music_note"] = effectSheet.crop(48, 0, 16, 16)

	// Extra chat emotes: 128x16, eight 16x16 cells in EffectExtraNames order.
	effectsExtraSheet, err := loadAssetPNG(petDir, "effects_extra_spritesheet.png")
	if err != nil {
		return nil, err
	}
	for i, name := range EffectExtraNames {
		a.EffectExtraFrames[name] = effectsExtraSheet.crop(i*16, 0, 16, 16)
	}

	// Ambient extras: 64x16, cooler_bubble at x=0/16, dust at x=32/48.
	ambientSheet, err := loadAssetPNG(petDir, "office_ambient_extras.png")
	if err != nil {
		return nil, err
	}
	a.AmbientFrames["cooler_bubble"] = []*Sprite{
		ambientSheet.crop(0, 0, 16, 16),
		ambientSheet.crop(16, 0, 16, 16),
	}
	a.AmbientFrames["dust"] = []*Sprite{
		ambientSheet.crop(32, 0, 16, 16),
		ambientSheet.crop(48, 0, 16, 16),
	}

	// Monitor overlays: 320x270, 4x3 cells of 80x90, row = Row, x = f*80.
	overlaySheet, err := loadAssetPNG(petDir, "screen_overlays.png")
	if err != nil {
		return nil, err
	}
	for name, def := range OverlayAnims {
		frames := make([]*Sprite, 0, def.Frames)
		for f := 0; f < def.Frames; f++ {
			frames = append(frames, overlaySheet.crop(f*80, def.Row*90, 80, 90))
		}
		a.OverlayFrames[name] = frames
	}

	// Sub-agent sheet: 112x96, 4x4 cells of 28x24.
	subSheet, err := loadAssetPNG(petDir, "sub_whale_spritesheet.png")
	if err != nil {
		return nil, err
	}
	for name, def := range SubAnims {
		frames := make([]*Sprite, 0, def.Frames)
		for f := 0; f < def.Frames; f++ {
			frames = append(frames, subSheet.crop((def.ColStart+f)*28, def.Row*24, 28, 24))
		}
		a.SubFrames[name] = frames
	}

	// Off-duty whale: idle sheet 160x120 rows 0..2, extra sheet 160x160 rows 0..3.
	idleSheet, err := loadAssetPNG(petDir, "whale_idle_spritesheet.png")
	if err != nil {
		return nil, err
	}
	for name, def := range IdleAnims {
		frames := make([]*Sprite, 0, def.Frames)
		for f := 0; f < def.Frames; f++ {
			frames = append(frames, idleSheet.crop((def.ColStart+f)*40, def.Row*40, 40, 40))
		}
		a.IdleFrames[name] = frames
	}
	idleExtraSheet, err := loadAssetPNG(petDir, "whale_idle_extra_spritesheet.png")
	if err != nil {
		return nil, err
	}
	for name, def := range IdleExtraAnims {
		frames := make([]*Sprite, 0, def.Frames)
		for f := 0; f < def.Frames; f++ {
			frames = append(frames, idleExtraSheet.crop((def.ColStart+f)*40, def.Row*40, 40, 40))
		}
		a.IdleFrames[name] = frames
	}

	// Sliding door: 720x320, three frames of 240x320.
	doorSheet, err := loadAssetPNG(petDir, "door_anim.png")
	if err != nil {
		return nil, err
	}
	a.DoorFrames = []*Sprite{
		doorSheet.crop(0, 0, 240, 320),
		doorSheet.crop(240, 0, 240, 320),
		doorSheet.crop(480, 0, 240, 320),
	}

	// Chair and desks.
	chairSheet, err := loadAssetPNG(petDir, "empty_chair.png")
	if err != nil {
		return nil, err
	}
	a.Chair = chairSheet.crop(0, 0, 40, 40)
	a.DeskPlant, err = loadAssetPNG(petDir, "desk_plant.png")
	if err != nil {
		return nil, err
	}
	a.DeskClean, err = loadAssetPNG(petDir, "desk_clean.png")
	if err != nil {
		return nil, err
	}

	// Props: load each PropDefs[id].File in PropOrder.
	for _, id := range PropOrder {
		def, ok := PropDefs[id]
		if !ok {
			continue
		}
		sp, err := loadAssetPNG(petDir, def.File)
		if err != nil {
			return nil, err
		}
		a.PropSprites[id] = sp
	}

	return a, nil
}
