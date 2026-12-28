package main

// Port of the constant and table section of pet/desktop-pet-modular.ps1.
// Only data lives here: no drawing or simulation logic.

// Window / crop geometry (script lines 32-44).
const (
	WinW        = 259.75
	WinH        = 189.0
	ScaleS      = 0.25
	CropX       = 152.0
	CropY       = 0.0
	CropW       = 1039.0
	CropH       = 756.0
	WhaleScale  = 4.4
	PivotX      = 20.0
	PivotY      = 32.0
	EffectScale = 3.5
	EffectSize  = 16.0
	SubScale    = 3.4
	SubPivotX   = 14.0
	SubPivotY   = 18.0
	CooldownMs  = 20000.0
)

// Sub-agent and off-duty timing / speed constants (script lines 88-156).
const (
	SubDoneMs       = 1500.0
	SubEntranceX    = 455.0
	SubEntranceY    = 360.0
	SubEnterSpeed   = 280.0
	SubExitSpeed    = 180.0
	IdleWakeMs      = 800.0
	IdleWalkSpeed   = 115.0
	IdleLeaveSpeed  = 150.0
	IdleReturnSpeed = 170.0
	IdleChatLineMs  = 1700.0
)

// Door frame interval. The script computes $frameMs = 1000.0 / 8.0 (line 1515).
const DoorFrameMs = 125.0

// Theme menu and background files (script lines 45-54).
var ThemeFiles = map[string]string{
	"default":        "room_empty_base.png",
	"christmas":      "room_empty_christmas.png",
	"lunar_new_year": "room_empty_lunar_new_year.png",
	"halloween":      "room_empty_halloween.png",
	"mid_autumn":     "room_empty_mid_autumn.png",
	"valentine":      "room_empty_valentine.png",
	"sakura_spring":  "room_empty_sakura_spring.png",
}

// ThemeOrder is the menu order: auto followed by the seven concrete themes.
var ThemeOrder = []string{
	"auto",
	"default",
	"christmas",
	"lunar_new_year",
	"halloween",
	"mid_autumn",
	"valentine",
	"sakura_spring",
}

var ThemeLabels = map[string]string{
	"auto":           "自动（按节日）",
	"default":        "默认",
	"christmas":      "圣诞",
	"lunar_new_year": "春节",
	"halloween":      "万圣节",
	"mid_autumn":     "中秋",
	"valentine":      "情人节",
	"sakura_spring":  "樱花春日",
}

// Hats: 11 frames plus the 12th "none" style (script line 62).
var HatNames = []string{
	"santa", "lunar_cap", "witch", "crown", "propeller", "hard_hat",
	"chef", "sprout", "rabbit_ears", "heart_band", "sakura_pin", "none",
}

// HatOffsets holds offsets for the six main animations. At load time the
// script also copies typing's offset/deltas onto the three seated fidget
// animations (lines 3558-3560); those runtime entries are included here.
var HatOffsets = map[string][2]float64{
	"enter_run":           {0, 14},
	"typing":              {4, -2},
	"waiting_approval":    {0, 2},
	"slacking":            {0, 2},
	"cooldown_play":       {0, 2},
	"sneak_out":           {0, 18},
	"seated_yawn_stretch": {4, -2},
	"seated_sip_cup":      {4, -2},
	"seated_look_around":  {4, -2},
}

// HatFrameDeltas are per-frame head-follow deltas in sprite pixels, relative
// to frame 0 (script lines 74-81, plus the fidget copies from lines 3559-3560).
var HatFrameDeltas = map[string][]Point{
	"enter_run":           {{0, 0}, {1, -2}, {2, 0}, {1, 3}},
	"typing":              {{0, 0}, {0, 0}, {0.5, 1}, {0, 0}},
	"waiting_approval":    {{0, 0}, {0, -1}, {0, 0}, {0, 0}},
	"slacking":            {{0, 0}, {-1, 0}, {-1, -1}, {0, -1}, {1, 0}, {0, 0}},
	"cooldown_play":       {{0, 0}, {0, -1}, {0, 0}, {0, -1}},
	"sneak_out":           {{0, 0}, {-1, 0}, {0, 1}, {1, 0}},
	"seated_yawn_stretch": {{0, 0}, {0, 0}, {0.5, 1}, {0, 0}},
	"seated_sip_cup":      {{0, 0}, {0, 0}, {0.5, 1}, {0, 0}},
	"seated_look_around":  {{0, 0}, {0, 0}, {0.5, 1}, {0, 0}},
}

// Idle hats (script lines 132-144).
var IdleHatOffsets = map[string][2]float64{
	"walk_idle":    {0, 14},
	"drink_water":  {4, 14},
	"nap_lounge":   {0, 30},
	"wake_stretch": {0, 27},
	"chat_talk":    {0, 14},
	"chat_listen":  {0, 14},
	"curious_look": {-4, 14},
}

var IdleHatFrameDeltas = map[string][]Point{
	"walk_idle":    {{0, 0}, {0, -1}, {0, 0}, {0, -1}},
	"drink_water":  {{0, 0}, {0, 0}, {0, -1}, {0, 0}},
	"nap_lounge":   {{0, 0}, {0, 0}, {0, 0}, {0, 0}},
	"wake_stretch": {{0, 0}, {0, -1}, {0, -4}, {0, -3}},
	"chat_talk":    {{0, 0}, {0, 1}, {0, 0}, {0, 0}},
	"chat_listen":  {{0, 0}, {0, 0}, {0, 1}, {0, 0}},
	"curious_look": {{0, 0}, {1, 0}, {2, 0}, {1, 0}},
}

// Sub-agent animations (script lines 93-105).
var SubAnims = map[string]AnimDef{
	"enter_run":        {Row: 0, ColStart: 0, Frames: 4, FPS: 10.0},
	"typing":           {Row: 1, ColStart: 0, Frames: 4, FPS: 8.0},
	"done":             {Row: 2, ColStart: 0, Frames: 2, FPS: 2.0},
	"waiting_approval": {Row: 2, ColStart: 2, Frames: 2, FPS: 4.0},
	"exit_run":         {Row: 3, ColStart: 0, Frames: 4, FPS: 8.0},
}

var SubFloorOffsets = []Point{
	{-56.0, 20.0},
	{54.0, 18.0},
	{-38.0, 44.0},
	{40.0, 42.0},
}

// Off-duty whale animations (script lines 112-127).
var IdleAnims = map[string]AnimDef{
	"walk_idle":   {Row: 0, ColStart: 0, Frames: 4, FPS: 6.0},
	"drink_water": {Row: 1, ColStart: 0, Frames: 4, FPS: 4.0},
	"nap_lounge":  {Row: 2, ColStart: 0, Frames: 4, FPS: 3.0},
}

var IdleExtraAnims = map[string]AnimDef{
	"wake_stretch": {Row: 0, ColStart: 0, Frames: 4, FPS: 4.0},
	"chat_talk":    {Row: 1, ColStart: 0, Frames: 4, FPS: 6.0},
	"chat_listen":  {Row: 2, ColStart: 0, Frames: 4, FPS: 4.0},
	"curious_look": {Row: 3, ColStart: 0, Frames: 4, FPS: 3.0},
}

var SeatedFidgetAnims = map[string]AnimDef{
	"seated_yawn_stretch": {Row: 0, ColStart: 0, Frames: 4, FPS: 4.0},
	"seated_sip_cup":      {Row: 1, ColStart: 0, Frames: 4, FPS: 4.0},
	"seated_look_around":  {Row: 2, ColStart: 0, Frames: 4, FPS: 3.0},
}

// Idle personalities (script lines 157-182). Weights order:
// wander, drink_water, nap_lounge, chat.
var IdlePersonas = map[string]Persona{
	"explorer": {
		Weights:     [4]float64{0.52, 0.17, 0.12, 0.19},
		BudgetMinMs: 65000.0, BudgetMaxMs: 115000.0,
		DrinkMsMin: 2600.0, DrinkMsMax: 5600.0,
		NapMsMin: 6000.0, NapMsMax: 11000.0,
	},
	"hydrator": {
		Weights:     [4]float64{0.28, 0.44, 0.10, 0.18},
		BudgetMinMs: 55000.0, BudgetMaxMs: 95000.0,
		DrinkMsMin: 3800.0, DrinkMsMax: 7800.0,
		NapMsMin: 6500.0, NapMsMax: 11000.0,
	},
	"sleeper": {
		Weights:     [4]float64{0.22, 0.20, 0.44, 0.14},
		BudgetMinMs: 60000.0, BudgetMaxMs: 105000.0,
		DrinkMsMin: 2600.0, DrinkMsMax: 5200.0,
		NapMsMin: 10000.0, NapMsMax: 18000.0,
	},
	"homebody": {
		Weights:     [4]float64{0.28, 0.24, 0.32, 0.16},
		BudgetMinMs: 40000.0, BudgetMaxMs: 70000.0,
		DrinkMsMin: 3000.0, DrinkMsMax: 6000.0,
		NapMsMin: 8000.0, NapMsMax: 14000.0,
	},
}

// IdleChatScripts: 13 groups, 58 lines total (script lines 184-269).
var IdleChatScripts = [][]ChatLine{
	{
		{Who: "visitor", Text: "你在干嘛呢？", Emote: "ellipsis"},
		{Who: "target", Text: "忙着呢，别吵", Emote: "angry_vein"},
		{Who: "visitor", Text: "等会吃啥？", Emote: "question"},
		{Who: "target", Text: "等忙完再说", Emote: "sweat_drop"},
	},
	{
		{Who: "visitor", Text: "摸鱼呢？", Emote: "ellipsis"},
		{Who: "target", Text: "活还没干完", Emote: "sweat_drop"},
		{Who: "visitor", Text: "中午吃啥？", Emote: "question"},
		{Who: "target", Text: "你先想", Emote: "ellipsis"},
	},
	{
		{Who: "visitor", Text: "忙不忙呀？", Emote: "ellipsis"},
		{Who: "target", Text: "忙，赶进度", Emote: "sweat_drop"},
		{Who: "visitor", Text: "等会喝奶茶吗？", Emote: "question"},
		{Who: "target", Text: "再说吧", Emote: "heart"},
	},
	{
		{Who: "visitor", Text: "咖啡续杯？", Emote: "question"},
		{Who: "target", Text: "已第三杯", Emote: "sweat_drop"},
		{Who: "visitor", Text: "不困吗？", Emote: "question"},
		{Who: "target", Text: "腿在抖", Emote: "exclaim"},
		{Who: "visitor", Text: "悠着点", Emote: "heart"},
		{Who: "target", Text: "就快好了", Emote: "sparkle"},
	},
	{
		{Who: "visitor", Text: "周末去哪？", Emote: "question"},
		{Who: "target", Text: "想去看海", Emote: "sparkle"},
		{Who: "visitor", Text: "带我一个！", Emote: "exclaim"},
		{Who: "target", Text: "那就一起", Emote: "heart"},
	},
	{
		{Who: "visitor", Text: "那个 bug？", Emote: "question"},
		{Who: "target", Text: "复现了", Emote: "sweat_drop"},
		{Who: "visitor", Text: "找到原因没？", Emote: "question"},
		{Who: "target", Text: "差一行", Emote: "ellipsis"},
		{Who: "visitor", Text: "马上就好", Emote: "sparkle"},
		{Who: "target", Text: "嗯嗯快了", Emote: "heart"},
	},
	{
		{Who: "visitor", Text: "看下这报错？", Emote: "question"},
		{Who: "target", Text: "等我跑完", Emote: "ellipsis"},
		{Who: "visitor", Text: "很急吗？", Emote: "question"},
		{Who: "target", Text: "先排队哈", Emote: "sweat_drop"},
	},
	{
		{Who: "visitor", Text: "空调好冷", Emote: "sweat_drop"},
		{Who: "target", Text: "披件外套", Emote: "heart"},
		{Who: "visitor", Text: "你有多的吗？", Emote: "question"},
		{Who: "target", Text: "我借你", Emote: "heart"},
	},
	{
		{Who: "visitor", Text: "新同桌是谁呀？", Emote: "question"},
		{Who: "target", Text: "刚来的小鲸", Emote: "heart"},
		{Who: "visitor", Text: "会喷水吗？", Emote: "question"},
		{Who: "target", Text: "还会吐泡", Emote: "sparkle"},
	},
	{
		{Who: "visitor", Text: "午饭吃啥？", Emote: "question"},
		{Who: "target", Text: "不想排队", Emote: "ellipsis"},
		{Who: "visitor", Text: "点外卖？", Emote: "question"},
		{Who: "target", Text: "配送好慢", Emote: "sweat_drop"},
		{Who: "visitor", Text: "要不便利店", Emote: "ellipsis"},
		{Who: "target", Text: "饭团也行", Emote: "heart"},
	},
	{
		{Who: "visitor", Text: "下班一起走？", Emote: "question"},
		{Who: "target", Text: "得加会儿班", Emote: "sweat_drop"},
		{Who: "visitor", Text: "又加班呀", Emote: "ellipsis"},
		{Who: "target", Text: "快了快了", Emote: "heart"},
	},
	{
		{Who: "visitor", Text: "分享个好消息！", Emote: "exclaim"},
		{Who: "target", Text: "啥好消息？", Emote: "question"},
		{Who: "visitor", Text: "需求全过了！", Emote: "exclaim"},
		{Who: "target", Text: "太棒了！", Emote: "heart"},
	},
	{
		{Who: "visitor", Text: "记得喝水呀", Emote: "water_drop"},
		{Who: "target", Text: "这就去接", Emote: "sparkle"},
		{Who: "visitor", Text: "一起？", Emote: "question"},
		{Who: "target", Text: "走，摸鱼去", Emote: "heart"},
	},
}

// Off-duty fixed points (script lines 273-281).
var WaterCoolerStand = Point{1071.0, 511.0}

var WanderWaypoints = []Point{
	{575.0, 388.0}, {700.0, 450.0}, {820.0, 515.0}, {930.0, 550.0},
	{720.0, 620.0}, {520.0, 610.0}, {450.0, 560.0},
}

var NapSpots = []Point{
	{965.0, 530.0}, {575.0, 388.0}, {850.0, 540.0},
}

// Ambient dust bases used by Update-AmbientLife (script lines 2526-2566).
var AmbientDustBases = []Point{
	{560.0, 318.0}, {760.0, 398.0}, {890.0, 505.0},
}

// PlacementSlots: 78 floor tiles (script lines 292-371), in script order.
var PlacementSlots = []Point{
	{663.5, 268.2}, {719.5, 296.2}, {775.5, 324.2}, {831.5, 352.2},
	{887.5, 380.2}, {943.5, 408.2}, {999.5, 436.2}, {1055.5, 464.2},
	{1111.5, 492.2}, {608.5, 295.8}, {664.5, 323.8}, {720.5, 351.8},
	{776.5, 379.8}, {832.5, 407.8}, {888.5, 435.8}, {944.5, 463.8},
	{1000.5, 491.8}, {1056.5, 519.8}, {553.5, 323.2}, {609.5, 351.2},
	{665.5, 379.2}, {721.5, 407.2}, {777.5, 435.2}, {833.5, 463.2},
	{889.5, 491.2}, {945.5, 519.2}, {1001.5, 547.2}, {554.5, 378.8},
	{610.5, 406.8}, {666.5, 434.8}, {722.5, 462.8}, {778.5, 490.8},
	{834.5, 518.8}, {890.5, 546.8}, {946.5, 574.8}, {499.5, 406.2},
	{555.5, 434.2}, {611.5, 462.2}, {667.5, 490.2}, {723.5, 518.2},
	{779.5, 546.2}, {835.5, 574.2}, {891.5, 602.2}, {444.5, 433.8},
	{500.5, 461.8}, {556.5, 489.8}, {612.5, 517.8}, {668.5, 545.8},
	{724.5, 573.8}, {780.5, 601.8}, {836.5, 629.8}, {333.5, 433.2},
	{389.5, 461.2}, {445.5, 489.2}, {501.5, 517.2}, {557.5, 545.2},
	{613.5, 573.2}, {669.5, 601.2}, {725.5, 629.2}, {781.5, 657.2},
	{278.5, 460.8}, {334.5, 488.8}, {390.5, 516.8}, {446.5, 544.8},
	{502.5, 572.8}, {558.5, 600.8}, {614.5, 628.8}, {670.5, 656.8},
	{726.5, 684.8}, {223.5, 488.2}, {279.5, 516.2}, {335.5, 544.2},
	{391.5, 572.2}, {447.5, 600.2}, {503.5, 628.2}, {559.5, 656.2},
	{615.5, 684.2}, {671.5, 712.2},
}

// FixedOccupiedSlots is the script's initial 0-based list (line 375). The
// simulation rebuilds it dynamically from workstation footprints at runtime.
var FixedOccupiedSlots = []int{11, 13, 25, 53, 55, 57, 20, 22, 24, 62, 64, 66}

// Prop definitions (script lines 376-411). Paths use forward slashes.
// HasInteract marks the facility stand-point offsets; every prop gets the
// soft contact shadow in the script, hence ShadowAlpha is true for all eight.
var PropDefs = map[string]PropDef{
	"water_cooler": {
		ID: "water_cooler", Kind: "facility", Theme: "",
		File:  "props_v32/prop_water_cooler.png",
		Width: 68.0, Height: 126.0, PivotX: 34.0, PivotY: 113.0,
		Scale: 1.0, DefaultSlot: 8,
		InteractX: -48.0, InteractY: 16.0, HasInteract: true,
		DrinkLabel: "接水中", WalkLabel: "去接水中",
		FootprintDx: 0.0, FootprintDy: 0.0, ShadowAlpha: true,
	},
	"coffee_machine": {
		ID: "coffee_machine", Kind: "facility", Theme: "",
		File:  "props_v32/prop_coffee_machine.png",
		Width: 94.0, Height: 126.0, PivotX: 47.0, PivotY: 113.0,
		Scale: 1.0, DefaultSlot: 27,
		InteractX: -52.0, InteractY: 16.0, HasInteract: true,
		DrinkLabel: "喝咖啡中", WalkLabel: "去喝咖啡",
		FootprintDx: 0.0, FootprintDy: 0.0, ShadowAlpha: true,
	},
	"christmas_tree": {
		ID: "christmas_tree", Kind: "holiday", Theme: "christmas",
		File:  "props_v32/prop_christmas_tree.png",
		Width: 92.0, Height: 134.0, PivotX: 46.0, PivotY: 123.0,
		Scale: 1.0, DefaultSlot: 60, ShadowAlpha: true,
	},
	"kumquat_tree": {
		ID: "kumquat_tree", Kind: "holiday", Theme: "lunar_new_year",
		File:  "props_v32/prop_kumquat_tree.png",
		Width: 94.0, Height: 120.0, PivotX: 47.0, PivotY: 109.0,
		Scale: 1.0, DefaultSlot: 60, ShadowAlpha: true,
	},
	"jack_o_lantern": {
		ID: "jack_o_lantern", Kind: "holiday", Theme: "halloween",
		File:  "props_v32/prop_jack_o_lantern.png",
		Width: 78.0, Height: 70.0, PivotX: 39.0, PivotY: 59.0,
		Scale: 1.0, DefaultSlot: 60, ShadowAlpha: true,
	},
	"mooncakes_table": {
		ID: "mooncakes_table", Kind: "holiday", Theme: "mid_autumn",
		File:  "props_v32/prop_mooncakes_table.png",
		Width: 139.0, Height: 102.0, PivotX: 69.5, PivotY: 89.0,
		Scale: 1.0, DefaultSlot: 61,
		DrawOffX: -27.75, DrawOffY: 10.0,
		FootprintDx: -55.5, FootprintDy: -27.75, ShadowAlpha: true,
	},
	"rose_bouquet": {
		ID: "rose_bouquet", Kind: "holiday", Theme: "valentine",
		File:  "props_v32/prop_rose_bouquet.png",
		Width: 92.0, Height: 106.0, PivotX: 46.0, PivotY: 93.0,
		Scale: 1.0, DefaultSlot: 60, ShadowAlpha: true,
	},
	"sakura_bonsai": {
		ID: "sakura_bonsai", Kind: "holiday", Theme: "sakura_spring",
		File:  "props_v32/prop_sakura_bonsai.png",
		Width: 108.0, Height: 116.0, PivotX: 54.0, PivotY: 103.0,
		Scale: 1.0, DefaultSlot: 60, ShadowAlpha: true,
	},
}

var PropOrder = []string{
	"water_cooler", "coffee_machine", "christmas_tree", "kumquat_tree",
	"jack_o_lantern", "mooncakes_table", "rose_bouquet", "sakura_bonsai",
}

var FacilityIds = []string{"water_cooler", "coffee_machine"}

var ThemeHolidayProp = map[string]string{
	"christmas":      "christmas_tree",
	"lunar_new_year": "kumquat_tree",
	"halloween":      "jack_o_lantern",
	"mid_autumn":     "mooncakes_table",
	"valentine":      "rose_bouquet",
	"sakura_spring":  "sakura_bonsai",
}

// Main whale animations (script lines 460-467). ColStart is always 0.
var Animations = map[string]AnimDef{
	"enter_run":        {Row: 0, ColStart: 0, Frames: 4, FPS: 10.0},
	"typing":           {Row: 1, ColStart: 0, Frames: 4, FPS: 8.0},
	"waiting_approval": {Row: 2, ColStart: 0, Frames: 4, FPS: 4.0},
	"slacking":         {Row: 3, ColStart: 0, Frames: 6, FPS: 4.0},
	"cooldown_play":    {Row: 4, ColStart: 0, Frames: 4, FPS: 5.0},
	"sneak_out":        {Row: 5, ColStart: 0, Frames: 4, FPS: 6.0},
}

// Monitor screen overlays (script lines 469-473).
var OverlayAnims = map[string]AnimDef{
	"typing_cyan":    {Row: 0, ColStart: 0, Frames: 2, FPS: 4.0},
	"waiting_amber":  {Row: 1, ColStart: 0, Frames: 2, FPS: 3.0},
	"slacking_snake": {Row: 2, ColStart: 0, Frames: 4, FPS: 4.0},
}

// State -> anim / bubble / dot / overlay (script lines 475-486). Empty string
// means the PowerShell $null (element hidden).
var StateVisuals = map[string]StateVisual{
	"running":      {Anim: "typing", Bubble: "", Dot: "", Overlay: "typing_cyan"},
	"approval":     {Anim: "waiting_approval", Bubble: "alert_bubble", Dot: "", Overlay: "waiting_amber"},
	"question":     {Anim: "waiting_approval", Bubble: "alert_bubble", Dot: "", Overlay: "waiting_amber"},
	"waiting":      {Anim: "waiting_approval", Bubble: "alert_bubble", Dot: "", Overlay: "waiting_amber"},
	"done":         {Anim: "slacking", Bubble: "slack_bubble", Dot: "", Overlay: "slacking_snake"},
	"failed":       {Anim: "waiting_approval", Bubble: "alert_bubble", Dot: "unread_dot", Overlay: "waiting_amber"},
	"idle":         {Anim: "cooldown_play", Bubble: "music_note", Dot: "", Overlay: ""},
	"chat_respond": {Anim: "seated_look_around", Bubble: "", Dot: "", Overlay: ""},
	"idle_yawn":    {Anim: "seated_yawn_stretch", Bubble: "", Dot: "", Overlay: ""},
	"idle_sip":     {Anim: "seated_sip_cup", Bubble: "", Dot: "", Overlay: ""},
}

// Effect anchors relative to the whale/desk anchor (script lines 488-493).
var EffectOffsets = map[string]Point{
	"alert_bubble": {0, -110},
	"unread_dot":   {44, -92},
	"slack_bubble": {26, -104},
	"music_note":   {26, -104},
}

// EffectExtraNames maps the eight 16x16 frames of effects_extra_spritesheet.png
// in x order (script line 3570).
var EffectExtraNames = []string{
	"sweat_drop", "ellipsis", "heart", "water_drop",
	"angry_vein", "question", "exclaim", "sparkle",
}

// Tooltip/status labels (script lines 495-506).
var StatusLabels = map[string]string{
	"approval":     "等你审批",
	"question":     "等你回答",
	"waiting":      "等你处理",
	"running":      "干活中",
	"done":         "完工待看",
	"failed":       "出错待看",
	"idle":         "空闲",
	"chat_respond": "回话中",
	"idle_yawn":    "打哈欠",
	"idle_sip":     "喝口水",
}
