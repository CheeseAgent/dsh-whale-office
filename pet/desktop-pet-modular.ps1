param(
  [Parameter(Mandatory = $true)][string]$StateFile,
  [Parameter(Mandatory = $true)][string]$BridgeUrl,
  [Parameter(Mandatory = $true)][string]$InstanceId,
  [Parameter(Mandatory = $true)][int]$HostPid,
  [Parameter(Mandatory = $true)][string]$AssetsDir,
  [string]$LogFile = '',
  [string]$DebugRenderPath = '',
  [switch]$DebugTravel,
  [double]$DebugLeaveAtMs = -1.0,
[double]$DebugNowMs = -1.0,
[double]$DebugIdleAfterMs = -1.0,
[string]$DebugIdleWorkingIds = '',
[switch]$DebugDecorMode
)

$ErrorActionPreference = 'Stop'
if (-not $LogFile) { $LogFile = Join-Path $env:TEMP 'dsh-whale-pet.log' }

function Write-PetLog([string]$message) {
  try {
    [System.IO.File]::AppendAllText($LogFile, ("[{0:o}] {1}`r`n" -f (Get-Date), $message))
  } catch { }
}

$script:StateFile = $StateFile
$script:BridgeUrl = $BridgeUrl.TrimEnd('/')
$script:InstanceId = $InstanceId
$script:HostPid = $HostPid
$script:AssetsDir = $AssetsDir
$script:LogFile = $LogFile
$script:W = 259.75
$script:H = 189.0
$script:S = 0.25
$script:CropX = 152.0
$script:CropY = 0.0
$script:CropW = 1039.0
$script:CropH = 756.0
$script:WhaleScale = 4.4
$script:PivotX = 20.0
$script:PivotY = 32.0
$script:EffectScale = 3.5
$script:EffectSize = 16.0
$script:CooldownMs = 20000.0
$script:ThemeFiles = @{
  default        = 'room_empty_base.png'
  christmas      = 'room_empty_christmas.png'
  lunar_new_year = 'room_empty_lunar_new_year.png'
  halloween      = 'room_empty_halloween.png'
  mid_autumn     = 'room_empty_mid_autumn.png'
  valentine      = 'room_empty_valentine.png'
  sakura_spring  = 'room_empty_sakura_spring.png'
}
$script:ThemeLabels = @{ auto = '自动（按节日）'; default = '默认'; christmas = '圣诞'; lunar_new_year = '春节'; halloween = '万圣节'; mid_autumn = '中秋'; valentine = '情人节'; sakura_spring = '樱花春日' }
$script:ThemePrefFile = Join-Path $env:LOCALAPPDATA 'dsh-whale-pet\theme.txt'
$script:ThemeChoice = 'auto'
$script:ThemeName = 'default'

# v3.0 hats: 11 session-hashed 40x40 frames in a 440x40 strip (rabbit_ears,
# heart_band and sakura_pin added).  Going bare-headed ("none") stays valid
# as the 12th style so the old no-hat look is not lost.
$script:HatNames = @('santa', 'lunar_cap', 'witch', 'crown', 'propeller', 'hard_hat', 'chef', 'sprout', 'rabbit_ears', 'heart_band', 'sakura_pin', 'none')
$script:HatOffsets = @{
  enter_run        = @(0, 14)
  typing           = @(4, -2)
  waiting_approval = @(0, 2)
  slacking         = @(0, 2)
  cooldown_play    = @(0, 2)
  sneak_out        = @(0, 18)
}
# Per-frame head-follow deltas in sprite pixels, relative to frame 0. Measured
# from the bright-blue whale head bbox of each whale_spritesheet frame so hats
# bob/sway with the typing, approval, slacking, cooldown and travel poses.
$script:HatFrameDeltas = @{
  enter_run        = @(@{ x = 0.0; y = 0.0 }, @{ x = 1.0; y = -2.0 }, @{ x = 2.0; y = 0.0 }, @{ x = 1.0; y = 3.0 })
  typing           = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.5; y = 1.0 }, @{ x = 0.0; y = 0.0 })
  waiting_approval = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = -1.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 0.0 })
  slacking         = @(@{ x = 0.0; y = 0.0 }, @{ x = -1.0; y = 0.0 }, @{ x = -1.0; y = -1.0 }, @{ x = 0.0; y = -1.0 }, @{ x = 1.0; y = 0.0 }, @{ x = 0.0; y = 0.0 })
  cooldown_play    = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = -1.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = -1.0 })
  sneak_out        = @(@{ x = 0.0; y = 0.0 }, @{ x = -1.0; y = 0.0 }, @{ x = 0.0; y = 1.0 }, @{ x = 1.0; y = 0.0 })
}

# v2.0 sub-agent baby whales: 4x2 frames of 28x24, scale 3.4, pivot (14,18).
$script:SubScale = 3.4
$script:SubPivotX = 14.0
$script:SubPivotY = 18.0
# v2.1 sub-whales: enter_run -> typing/waiting_approval -> brief done -> exit_run.
$script:SubDoneMs = 1500.0
$script:SubEntranceX = 455.0
$script:SubEntranceY = 360.0
$script:SubEnterSpeed = 280.0
$script:SubExitSpeed = 180.0
$script:SubAnims = @{
  enter_run        = @{ row = 0; col_start = 0; frames = 4; fps = 10.0 }
  typing           = @{ row = 1; col_start = 0; frames = 4; fps = 8.0 }
  done             = @{ row = 2; col_start = 0; frames = 2; fps = 2.0 }
  waiting_approval = @{ row = 2; col_start = 2; frames = 2; fps = 4.0 }
  exit_run         = @{ row = 3; col_start = 0; frames = 4; fps = 8.0 }
}
$script:SubFloorOffsets = @(
  @{ x = -56.0; y = 20.0 }
  @{ x = 54.0; y = 18.0 }
  @{ x = -38.0; y = 44.0 }
  @{ x = 40.0; y = 42.0 }
)

# v3.0 off-duty whale (whale_idle_spritesheet.png): after the 20s cooldown an
# idle whale follows a session-bound personality and chains weighted-random
# wander / drink / nap episodes on a floor-only node network, then eventually
# walks out of the door if no new work arrives. It keeps its desk reservation
# while away and takes the shortest safe route back when new work appears.
$script:IdleAnims = @{
  walk_idle  = @{ row = 0; frames = 4; fps = 6.0 }
  drink_water = @{ row = 1; frames = 4; fps = 4.0 }
  nap_lounge = @{ row = 2; frames = 4; fps = 3.0 }
}
$script:IdleExtraAnims = @{
  wake_stretch = @{ row = 0; frames = 4; fps = 4.0 }
  chat_talk    = @{ row = 1; frames = 4; fps = 6.0 }
  chat_listen  = @{ row = 2; frames = 4; fps = 4.0 }
  curious_look = @{ row = 3; frames = 4; fps = 3.0 }
}
$script:SeatedFidgetAnims = @{
  seated_yawn_stretch = @{ row = 0; frames = 4; fps = 4.0 }
  seated_sip_cup      = @{ row = 1; frames = 4; fps = 4.0 }
  seated_look_around  = @{ row = 2; frames = 4; fps = 3.0 }
}
$script:IdleWakeMs = 800.0
# v0.4.1: hats now follow the off-duty whale through every idle pose. Offsets
# are measured in native output pixels from the same (20,32) pivot as the
# standing/lying whale head; per-frame deltas follow the bright-blue head bbox.
$script:IdleHatOffsets = @{
  walk_idle    = @(0, 14)
  drink_water  = @(4, 14)
  # Lying/sleeping frames have the blue head top at source y=22 (nap) and
  # y=21 (wake frame 0), much lower than the standing/travel pose (y=18).
  # The old 18 offset copied from sneak_out left an ~9-13px air gap above the
  # sleeper; 30 / 27 drop the hat's bottom brim onto the actual head.
  nap_lounge   = @(0, 30)
  wake_stretch = @(0, 27)
  chat_talk    = @(0, 14)
  chat_listen  = @(0, 14)
  curious_look = @(-4, 14)
}
$script:IdleHatFrameDeltas = @{
  walk_idle    = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = -1.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = -1.0 })
  drink_water  = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = -1.0 }, @{ x = 0.0; y = 0.0 })
  nap_lounge   = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 0.0 })
  wake_stretch = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = -1.0 }, @{ x = 0.0; y = -4.0 }, @{ x = 0.0; y = -3.0 })
  chat_talk    = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 1.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 0.0 })
  chat_listen  = @(@{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 0.0 }, @{ x = 0.0; y = 1.0 }, @{ x = 0.0; y = 0.0 })
  curious_look = @(@{ x = 0.0; y = 0.0 }, @{ x = 1.0; y = 0.0 }, @{ x = 2.0; y = 0.0 }, @{ x = 1.0; y = 0.0 })
}
$script:IdleWalkSpeed = 115.0
$script:IdleLeaveSpeed = 150.0
$script:IdleReturnSpeed = 170.0
$script:IdlePersonas = @{
  explorer = @{
    label = '闲不住'
    weights = @{ wander = 0.52; drink_water = 0.17; nap_lounge = 0.12; chat = 0.19 }
    budgetMinMs = 65000.0; budgetMaxMs = 115000.0
    drinkMsMin = 2600.0; drinkMsMax = 5600.0; napMsMin = 6000.0; napMsMax = 11000.0
  }
  hydrator = @{
    label = '水搭子'
    weights = @{ wander = 0.28; drink_water = 0.44; nap_lounge = 0.10; chat = 0.18 }
    budgetMinMs = 55000.0; budgetMaxMs = 95000.0
    drinkMsMin = 3800.0; drinkMsMax = 7800.0; napMsMin = 6500.0; napMsMax = 11000.0
  }
  sleeper = @{
    label = '瞌睡虫'
    weights = @{ wander = 0.22; drink_water = 0.20; nap_lounge = 0.44; chat = 0.14 }
    budgetMinMs = 60000.0; budgetMaxMs = 105000.0
    drinkMsMin = 2600.0; drinkMsMax = 5200.0; napMsMin = 10000.0; napMsMax = 18000.0
  }
  homebody = @{
    label = '恋家鲸'
    weights = @{ wander = 0.28; drink_water = 0.24; nap_lounge = 0.32; chat = 0.16 }
    budgetMinMs = 40000.0; budgetMaxMs = 70000.0
    drinkMsMin = 3000.0; drinkMsMax = 6000.0; napMsMin = 8000.0; napMsMax = 14000.0
  }
}
$script:IdleChatLineMs = 1700.0
$script:IdleChatScripts = @(
  ,@(
    @{ who = 'visitor'; text = '你在干嘛呢？'; emote = 'ellipsis' },
    @{ who = 'target'; text = '忙着呢，别吵'; emote = 'angry_vein' },
    @{ who = 'visitor'; text = '等会吃啥？'; emote = 'question' },
    @{ who = 'target'; text = '等忙完再说'; emote = 'sweat_drop' }
  )
  ,@(
    @{ who = 'visitor'; text = '摸鱼呢？'; emote = 'ellipsis' },
    @{ who = 'target'; text = '活还没干完'; emote = 'sweat_drop' },
    @{ who = 'visitor'; text = '中午吃啥？'; emote = 'question' },
    @{ who = 'target'; text = '你先想'; emote = 'ellipsis' }
  )
  ,@(
    @{ who = 'visitor'; text = '忙不忙呀？'; emote = 'ellipsis' },
    @{ who = 'target'; text = '忙，赶进度'; emote = 'sweat_drop' },
    @{ who = 'visitor'; text = '等会喝奶茶吗？'; emote = 'question' },
    @{ who = 'target'; text = '再说吧'; emote = 'heart' }
  )
  ,@(
    @{ who = 'visitor'; text = '咖啡续杯？'; emote = 'question' },
    @{ who = 'target'; text = '已第三杯'; emote = 'sweat_drop' },
    @{ who = 'visitor'; text = '不困吗？'; emote = 'question' },
    @{ who = 'target'; text = '腿在抖'; emote = 'exclaim' },
    @{ who = 'visitor'; text = '悠着点'; emote = 'heart' },
    @{ who = 'target'; text = '就快好了'; emote = 'sparkle' }
  )
  ,@(
    @{ who = 'visitor'; text = '周末去哪？'; emote = 'question' },
    @{ who = 'target'; text = '想去看海'; emote = 'sparkle' },
    @{ who = 'visitor'; text = '带我一个！'; emote = 'exclaim' },
    @{ who = 'target'; text = '那就一起'; emote = 'heart' }
  )
  ,@(
    @{ who = 'visitor'; text = '那个 bug？'; emote = 'question' },
    @{ who = 'target'; text = '复现了'; emote = 'sweat_drop' },
    @{ who = 'visitor'; text = '找到原因没？'; emote = 'question' },
    @{ who = 'target'; text = '差一行'; emote = 'ellipsis' },
    @{ who = 'visitor'; text = '马上就好'; emote = 'sparkle' },
    @{ who = 'target'; text = '嗯嗯快了'; emote = 'heart' }
  )
  ,@(
    @{ who = 'visitor'; text = '看下这报错？'; emote = 'question' },
    @{ who = 'target'; text = '等我跑完'; emote = 'ellipsis' },
    @{ who = 'visitor'; text = '很急吗？'; emote = 'question' },
    @{ who = 'target'; text = '先排队哈'; emote = 'sweat_drop' }
  )
  ,@(
    @{ who = 'visitor'; text = '空调好冷'; emote = 'sweat_drop' },
    @{ who = 'target'; text = '披件外套'; emote = 'heart' },
    @{ who = 'visitor'; text = '你有多的吗？'; emote = 'question' },
    @{ who = 'target'; text = '我借你'; emote = 'heart' }
  )
  ,@(
    @{ who = 'visitor'; text = '新同桌是谁呀？'; emote = 'question' },
    @{ who = 'target'; text = '刚来的小鲸'; emote = 'heart' },
    @{ who = 'visitor'; text = '会喷水吗？'; emote = 'question' },
    @{ who = 'target'; text = '还会吐泡'; emote = 'sparkle' }
  )
  ,@(
    @{ who = 'visitor'; text = '午饭吃啥？'; emote = 'question' },
    @{ who = 'target'; text = '不想排队'; emote = 'ellipsis' },
    @{ who = 'visitor'; text = '点外卖？'; emote = 'question' },
    @{ who = 'target'; text = '配送好慢'; emote = 'sweat_drop' },
    @{ who = 'visitor'; text = '要不便利店'; emote = 'ellipsis' },
    @{ who = 'target'; text = '饭团也行'; emote = 'heart' }
  )
  ,@(
    @{ who = 'visitor'; text = '下班一起走？'; emote = 'question' },
    @{ who = 'target'; text = '得加会儿班'; emote = 'sweat_drop' },
    @{ who = 'visitor'; text = '又加班呀'; emote = 'ellipsis' },
    @{ who = 'target'; text = '快了快了'; emote = 'heart' }
  )
  ,@(
    @{ who = 'visitor'; text = '分享个好消息！'; emote = 'exclaim' },
    @{ who = 'target'; text = '啥好消息？'; emote = 'question' },
    @{ who = 'visitor'; text = '需求全过了！'; emote = 'exclaim' },
    @{ who = 'target'; text = '太棒了！'; emote = 'heart' }
  )
  ,@(
    @{ who = 'visitor'; text = '记得喝水呀'; emote = 'water_drop' },
    @{ who = 'target'; text = '这就去接'; emote = 'sparkle' },
    @{ who = 'visitor'; text = '一起？'; emote = 'question' },
    @{ who = 'target'; text = '走，摸鱼去'; emote = 'heart' }
  )
)
# v0.2.0: stand right in front of the water cooler, connected by a hand-checked
# floor corridor below the holiday tree/pumpkin so the whale no longer drinks
# at the desk corner or inside the tree.
$script:WaterCoolerStand = @{ x = 1071.0; y = 511.0 }
$script:WanderWaypoints = @(
  @{ x = 575.0; y = 388.0 }, @{ x = 700.0; y = 450.0 }, @{ x = 820.0; y = 515.0 }
  @{ x = 930.0; y = 550.0 }, @{ x = 720.0; y = 620.0 }, @{ x = 520.0; y = 610.0 }
  @{ x = 450.0; y = 560.0 }
)
$script:NapSpots = @(
  @{ x = 965.0; y = 530.0 }, @{ x = 575.0; y = 388.0 }, @{ x = 850.0; y = 540.0 }
)

# EXPERIMENTAL modular build (Gemini v3.4 themed empty rooms + v3.3 desks +
# v3.2 high-res props). Fixed furniture anchors come from the pack config; the
# old 14 user-picked tile slots were calibrated to the old smaller room and do
# not apply here. For this first try the prop system keeps only the three
# default anchors below, and decor/grid mode is disabled (see Set-DecorMode).
# ALL floor tiles inside the room floor polygon (78 tiles). Tiles under a desk's
# or chair's overhanging artwork stay usable; only the ground-contact tiles in
# FixedOccupiedSlots (desk pivots + chair/whale feet) are blocked. Z-order still
# uses groundAnchorY so a prop placed behind a desk is naturally occluded.
$script:PlacementSlots = @(
  @{ x = 663.5; y = 268.2 }   # 1
  @{ x = 719.5; y = 296.2 }   # 2
  @{ x = 775.5; y = 324.2 }   # 3
  @{ x = 831.5; y = 352.2 }   # 4
  @{ x = 887.5; y = 380.2 }   # 5
  @{ x = 943.5; y = 408.2 }   # 6
  @{ x = 999.5; y = 436.2 }   # 7
  @{ x = 1055.5; y = 464.2 }   # 8
  @{ x = 1111.5; y = 492.2 }   # 9
  @{ x = 608.5; y = 295.8 }   # 10
  @{ x = 664.5; y = 323.8 }   # 11
  @{ x = 720.5; y = 351.8 }   # 12
  @{ x = 776.5; y = 379.8 }   # 13
  @{ x = 832.5; y = 407.8 }   # 14
  @{ x = 888.5; y = 435.8 }   # 15
  @{ x = 944.5; y = 463.8 }   # 16
  @{ x = 1000.5; y = 491.8 }   # 17
  @{ x = 1056.5; y = 519.8 }   # 18
  @{ x = 553.5; y = 323.2 }   # 19
  @{ x = 609.5; y = 351.2 }   # 20
  @{ x = 665.5; y = 379.2 }   # 21
  @{ x = 721.5; y = 407.2 }   # 22
  @{ x = 777.5; y = 435.2 }   # 23
  @{ x = 833.5; y = 463.2 }   # 24
  @{ x = 889.5; y = 491.2 }   # 25
  @{ x = 945.5; y = 519.2 }   # 26
  @{ x = 1001.5; y = 547.2 }   # 27
  @{ x = 554.5; y = 378.8 }   # 28
  @{ x = 610.5; y = 406.8 }   # 29
  @{ x = 666.5; y = 434.8 }   # 30
  @{ x = 722.5; y = 462.8 }   # 31
  @{ x = 778.5; y = 490.8 }   # 32
  @{ x = 834.5; y = 518.8 }   # 33
  @{ x = 890.5; y = 546.8 }   # 34
  @{ x = 946.5; y = 574.8 }   # 35
  @{ x = 499.5; y = 406.2 }   # 36
  @{ x = 555.5; y = 434.2 }   # 37
  @{ x = 611.5; y = 462.2 }   # 38
  @{ x = 667.5; y = 490.2 }   # 39
  @{ x = 723.5; y = 518.2 }   # 40
  @{ x = 779.5; y = 546.2 }   # 41
  @{ x = 835.5; y = 574.2 }   # 42
  @{ x = 891.5; y = 602.2 }   # 43
  @{ x = 444.5; y = 433.8 }   # 44
  @{ x = 500.5; y = 461.8 }   # 45
  @{ x = 556.5; y = 489.8 }   # 46
  @{ x = 612.5; y = 517.8 }   # 47
  @{ x = 668.5; y = 545.8 }   # 48
  @{ x = 724.5; y = 573.8 }   # 49
  @{ x = 780.5; y = 601.8 }   # 50
  @{ x = 836.5; y = 629.8 }   # 51
  @{ x = 333.5; y = 433.2 }   # 52
  @{ x = 389.5; y = 461.2 }   # 53
  @{ x = 445.5; y = 489.2 }   # 54
  @{ x = 501.5; y = 517.2 }   # 55
  @{ x = 557.5; y = 545.2 }   # 56
  @{ x = 613.5; y = 573.2 }   # 57
  @{ x = 669.5; y = 601.2 }   # 58
  @{ x = 725.5; y = 629.2 }   # 59
  @{ x = 781.5; y = 657.2 }   # 60
  @{ x = 278.5; y = 460.8 }   # 61
  @{ x = 334.5; y = 488.8 }   # 62
  @{ x = 390.5; y = 516.8 }   # 63
  @{ x = 446.5; y = 544.8 }   # 64
  @{ x = 502.5; y = 572.8 }   # 65
  @{ x = 558.5; y = 600.8 }   # 66
  @{ x = 614.5; y = 628.8 }   # 67
  @{ x = 670.5; y = 656.8 }   # 68
  @{ x = 726.5; y = 684.8 }   # 69
  @{ x = 223.5; y = 488.2 }   # 70
  @{ x = 279.5; y = 516.2 }   # 71
  @{ x = 335.5; y = 544.2 }   # 72
  @{ x = 391.5; y = 572.2 }   # 73
  @{ x = 447.5; y = 600.2 }   # 74
  @{ x = 503.5; y = 628.2 }   # 75
  @{ x = 559.5; y = 656.2 }   # 76
  @{ x = 615.5; y = 684.2 }   # 77
  @{ x = 671.5; y = 712.2 }   # 78
)
# Floor tiles occupied by fixed furniture ground contacts only. Values below are
# 0-based indices into PlacementSlots (printed slot numbers 12,14,26,54,56,58 for
# desks; 21,23,25,63,65,67 for chair/whale feet).
$script:FixedOccupiedSlots = @(11, 13, 25, 53, 55, 57, 20, 22, 24, 62, 64, 66)
$script:PropDefs = [ordered]@{
  water_cooler = @{
    id = 'water_cooler'; kind = 'facility'; label = '饮水机'; file = 'props_v32\prop_water_cooler.png'
    width = 68.0; height = 126.0; pivotX = 34.0; pivotY = 113.0; scale = 1.0; defaultSlot = 8
    interactX = -48.0; interactY = 16.0; drinkLabel = '接水中'; walkLabel = '去接水中'
  }
  coffee_machine = @{
    id = 'coffee_machine'; kind = 'facility'; label = '咖啡机'; file = 'props_v32\prop_coffee_machine.png'
    width = 94.0; height = 126.0; pivotX = 47.0; pivotY = 113.0; scale = 1.0; defaultSlot = 27
    interactX = -52.0; interactY = 16.0; drinkLabel = '喝咖啡中'; walkLabel = '去喝咖啡'
  }
  christmas_tree = @{
    id = 'christmas_tree'; kind = 'holiday'; theme = 'christmas'; label = '圣诞树'; file = 'props_v32\prop_christmas_tree.png'
    width = 92.0; height = 134.0; pivotX = 46.0; pivotY = 123.0; scale = 1.0; defaultSlot = 60
  }
  kumquat_tree = @{
    id = 'kumquat_tree'; kind = 'holiday'; theme = 'lunar_new_year'; label = '年橘盆栽'; file = 'props_v32\prop_kumquat_tree.png'
    width = 94.0; height = 120.0; pivotX = 47.0; pivotY = 109.0; scale = 1.0; defaultSlot = 60
  }
  jack_o_lantern = @{
    id = 'jack_o_lantern'; kind = 'holiday'; theme = 'halloween'; label = '南瓜灯'; file = 'props_v32\prop_jack_o_lantern.png'
    width = 78.0; height = 70.0; pivotX = 39.0; pivotY = 59.0; scale = 1.0; defaultSlot = 60
  }
  mooncakes_table = @{
    id = 'mooncakes_table'; kind = 'holiday'; theme = 'mid_autumn'; label = '月饼茶几'; file = 'props_v32\prop_mooncakes_table.png'
    width = 139.0; height = 102.0; pivotX = 69.5; pivotY = 89.0; scale = 1.0; defaultSlot = 61; footprint = @(@{ dx = -55.5; dy = -27.75 })
  }
  rose_bouquet = @{
    id = 'rose_bouquet'; kind = 'holiday'; theme = 'valentine'; label = '玫瑰花瓶'; file = 'props_v32\prop_rose_bouquet.png'
    width = 92.0; height = 106.0; pivotX = 46.0; pivotY = 93.0; scale = 1.0; defaultSlot = 60
  }
  sakura_bonsai = @{
    id = 'sakura_bonsai'; kind = 'holiday'; theme = 'sakura_spring'; label = '樱花盆景'; file = 'props_v32\prop_sakura_bonsai.png'
    width = 108.0; height = 116.0; pivotX = 54.0; pivotY = 103.0; scale = 1.0; defaultSlot = 60
  }
}
$script:PropOrder = @('water_cooler', 'coffee_machine', 'christmas_tree', 'kumquat_tree', 'jack_o_lantern', 'mooncakes_table', 'rose_bouquet', 'sakura_bonsai')
$script:FacilityIds = @('water_cooler', 'coffee_machine')
$script:ThemeHolidayProp = @{
  christmas = 'christmas_tree'; lunar_new_year = 'kumquat_tree'; halloween = 'jack_o_lantern'
  mid_autumn = 'mooncakes_table'; valentine = 'rose_bouquet'; sakura_spring = 'sakura_bonsai'
}
$script:PropState = @{}
$script:PropImgs = @{}
$script:PropDragId = ''
$script:PropDragging = $false
$script:PropDragOffX = 0.0
$script:PropDragOffY = 0.0
$script:PropPosFile = Join-Path $env:LOCALAPPDATA 'dsh-whale-pet\furniture_v2.json'
$script:DecorMode = $false
$script:DecorMenuItem = $null
$script:DecorHint = $null
$script:SlotShapes = @()
$script:SlotTarget = -1
$script:PropFlipX = $null

function Get-HolidayTheme([datetime]$date) {
  if ($date.Month -eq 12 -and $date.Day -ge 18 -and $date.Day -le 27) { return 'christmas' }
  if (($date.Month -eq 10 -and $date.Day -ge 25) -or ($date.Month -eq 11 -and $date.Day -le 2)) { return 'halloween' }
  if (($date.Month -eq 3 -and $date.Day -ge 20) -or ($date.Month -eq 4 -and $date.Day -le 15)) { return 'sakura_spring' }
  # Valentine's fixed solar window wins over the lunar New Year window when
  # they overlap (CNY can fall anywhere from late Jan to mid/late Feb).
  if ($date.Month -eq 2 -and $date.Day -ge 12 -and $date.Day -le 16) { return 'valentine' }
  try {
    $cal = New-Object System.Globalization.ChineseLunisolarCalendar
    $lunarYear = $cal.GetYear($date)
    $lunarMonth = $cal.GetMonth($date)
    $leapMonth = $cal.GetLeapMonth($lunarYear)
    if ($leapMonth -gt 0 -and $lunarMonth -ge $leapMonth) { $lunarMonth -= 1 }
    $lunarDay = $cal.GetDayOfMonth($date)
    if (($lunarMonth -eq 12 -and $lunarDay -ge 28) -or ($lunarMonth -eq 1 -and $lunarDay -le 15)) { return 'lunar_new_year' }
    if ($lunarMonth -eq 8 -and $lunarDay -ge 12 -and $lunarDay -le 18) { return 'mid_autumn' }
  } catch { }
  return 'default'
}

function Resolve-ThemeChoice([string]$choice) {
  if ($choice -eq 'auto') { return (Get-HolidayTheme (Get-Date)) }
  if ($script:ThemeFiles.ContainsKey($choice)) { return $choice }
  return 'default'
}

# v1.2: 240x240 sheet, 40x40 frames, 6 columns x 6 rows. Rows 1-4 include the
# swivel chair; rows 0 and 5 (travel) are chairless whales.
$script:Animations = @{
  enter_run        = @{ row = 0; frames = 4; fps = 10.0 }
  typing           = @{ row = 1; frames = 4; fps = 8.0 }
  waiting_approval = @{ row = 2; frames = 4; fps = 4.0 }
  slacking         = @{ row = 3; frames = 6; fps = 4.0 }
  cooldown_play    = @{ row = 4; frames = 4; fps = 5.0 }
  sneak_out        = @{ row = 5; frames = 4; fps = 6.0 }
}

$script:OverlayAnims = @{
  typing_cyan     = @{ row = 0; frames = 2; fps = 4.0 }
  waiting_amber   = @{ row = 1; frames = 2; fps = 3.0 }
  slacking_snake  = @{ row = 2; frames = 4; fps = 4.0 }
}

$script:StateVisuals = @{
  running  = @{ anim = 'typing'; overlay = 'typing_cyan' }
  approval = @{ anim = 'waiting_approval'; bubble = 'alert_bubble'; overlay = 'waiting_amber' }
  question = @{ anim = 'waiting_approval'; bubble = 'alert_bubble'; overlay = 'waiting_amber' }
  waiting  = @{ anim = 'waiting_approval'; bubble = 'alert_bubble'; overlay = 'waiting_amber' }
  done     = @{ anim = 'slacking'; bubble = 'slack_bubble'; overlay = 'slacking_snake' }
  failed   = @{ anim = 'waiting_approval'; bubble = 'alert_bubble'; dot = 'unread_dot'; overlay = 'waiting_amber' }
  idle     = @{ anim = 'cooldown_play'; bubble = 'music_note' }
  chat_respond = @{ anim = 'seated_look_around'; bubble = $null; overlay = $null }
  idle_yawn    = @{ anim = 'seated_yawn_stretch'; bubble = $null; overlay = $null }
  idle_sip     = @{ anim = 'seated_sip_cup'; bubble = $null; overlay = $null }
}

$script:EffectOffsets = @{
  alert_bubble  = @(0, -110)
  unread_dot    = @(44, -92)
  slack_bubble  = @(26, -104)
  music_note    = @(26, -104)
}

$script:StatusLabels = @{
  approval = '等你审批'
  question = '等你回答'
  waiting  = '等你处理'
  running  = '干活中'
  done     = '完工待看'
  failed   = '出错待看'
  idle     = '空闲'
  chat_respond = '回话中'
  idle_yawn    = '打哈欠'
  idle_sip     = '喝口水'
}

function New-Point([double]$x, [double]$y) { return @{ x = $x; y = $y } }

# v3.4 modular workstation anchors: seat = recommended desk pivot + (-55,+20)
# so the whale's ground anchor is 20 native px below the desk anchor and sorts
# in front of it (WhaleScale 4.4 per 起司). Monitor center = desk pivot + (12,-121).
# v3.5 workstation drag: deskX/deskY are the ONLY stored anchors; seat, monitor,
# hit box, sub-whale bases and occupied tiles are derived by Update-StationLayout.
$script:Stations = @(
  @{ deskX = 700.0; deskY = 372.0; seatX = 638.0; seatY = 368.0; seatZ = 398.0; monX = 712.0; monY = 251.0; path = @((New-Point 455 360), (New-Point 560 405), (New-Point 590 395), (New-Point 638 368)) }
  @{ deskX = 825.0; deskY = 434.0; seatX = 763.0; seatY = 430.0; seatZ = 460.0; monX = 837.0; monY = 313.0; path = @((New-Point 455 360), (New-Point 560 430), (New-Point 720 450), (New-Point 763 430)) }
  @{ deskX = 950.0; deskY = 497.0; seatX = 888.0; seatY = 493.0; seatZ = 523.0; monX = 962.0; monY = 376.0; path = @((New-Point 455 360), (New-Point 640 480), (New-Point 860 510), (New-Point 888 493)) }
  @{ deskX = 435.0; deskY = 498.0; seatX = 373.0; seatY = 494.0; seatZ = 524.0; monX = 447.0; monY = 377.0; path = @((New-Point 455 360), (New-Point 385 445), (New-Point 373 494)) }
  @{ deskX = 560.0; deskY = 561.0; seatX = 498.0; seatY = 557.0; seatZ = 587.0; monX = 572.0; monY = 440.0; path = @((New-Point 455 360), (New-Point 385 445), (New-Point 470 530), (New-Point 498 557)) }
  @{ deskX = 685.0; deskY = 623.0; seatX = 623.0; seatY = 619.0; seatZ = 649.0; monX = 697.0; monY = 502.0; path = @((New-Point 455 360), (New-Point 385 445), (New-Point 520 590), (New-Point 623 619)) }
)
$script:StationSaveFile = Join-Path $env:LOCALAPPDATA 'dsh-whale-pet\workstations_v1.json'

function Set-StationGeometry([int]$i, [double]$dx, [double]$dy) {
  $st = $script:Stations[$i]
  if (-not $st) { return }
  $st.deskX = $dx
  $st.deskY = $dy
  $st.seatX = $dx - 62.0
  $st.seatY = $dy - 4.0
  $st.seatZ = $st.seatY + 30.0
  $st.monX = $dx + 12.0
  $st.monY = $dy - 121.0
}

function Set-StationPathFromDoor([int]$i) {
  $st = $script:Stations[$i]
  if (-not $st) { return }
  $st.path = @((New-Point 455 360), (New-Point ($st.seatX - 78.0) ($st.seatY - 6.0)), (New-Point $st.seatX $st.seatY))
}

function Get-NearestTileIndexRaw([double]$x, [double]$y) {
  $bi = -1
  $bd = [double]::MaxValue
  for ($si = 0; $si -lt $script:PlacementSlots.Count; $si++) {
    $sp = $script:PlacementSlots[$si]
    $dx = [double]$sp.x - $x
    $dy = [double]$sp.y - $y
    $d = $dx * $dx + $dy * $dy
    if ($d -lt $bd) { $bd = $d; $bi = $si }
  }
  return $bi
}

# A workstation occupies a full 3x3 block of iso tiles centred on the tile
# nearest its desk anchor (dx = 55.5*(i-j), dy = 27.75*(i+j), i,j in -1..1).
# The 9 tiles include the space kept for the sub-whales: drag candidates require
# all 9 to be valid visible floor tiles (minCount=9), so a workstation can never
# be parked half off the floor edge. Returns matching PlacementSlots indices.
function Get-StationFootprintSlots([int]$i, [double]$deskX, [double]$deskY, [int]$minCount = 1) {
  $ci = Get-NearestTileIndexRaw $deskX $deskY
  if ($ci -lt 0) { return @() }
  $base = $script:PlacementSlots[$ci]
  $list = New-Object System.Collections.ArrayList
  for ($ii = -1; $ii -le 1; $ii++) {
    for ($jj = -1; $jj -le 1; $jj++) {
      $tx = [double]$base.x + 55.5 * ($ii - $jj)
      $ty = [double]$base.y + 27.75 * ($ii + $jj)
      for ($k = 0; $k -lt $script:PlacementSlots.Count; $k++) {
        $sp = $script:PlacementSlots[$k]
        if ([Math]::Abs([double]$sp.x - $tx) -le 1.0 -and [Math]::Abs([double]$sp.y - $ty) -le 1.0) {
          if (-not $list.Contains($k)) { [void]$list.Add($k) }
          break
        }
      }
    }
  }
  if ($list.Count -lt $minCount) { return @() }
  return @($list.ToArray())
}

# Occupied tiles of every current workstation (its 3x3 block) plus the chair
# foot tile; replaces the old hard-coded 12-slot list, refreshed after moves.
function Update-DynamicOccupiedSlots {
  $set = @{}
  for ($wi = 0; $wi -lt $script:Stations.Count; $wi++) {
    $st = $script:Stations[$wi]
    $tiles = @(Get-StationFootprintSlots $wi ([double]$st.deskX) ([double]$st.deskY) 1)
    if ($tiles.Count -eq 0) {
      $di = Get-NearestTileIndexRaw ([double]$st.deskX) ([double]$st.deskY)
      $siSeat = Get-NearestTileIndexRaw ([double]$st.seatX) ([double]$st.seatY)
      if ($di -ge 0) { $tiles += $di }
      if ($siSeat -ge 0) { $tiles += $siSeat }
    }
    $st.footprintSlots = $tiles
    $st.deskSlot = $tiles[0]
    $st.seatSlot = Get-NearestTileIndexRaw ([double]$st.seatX) ([double]$st.seatY)
    foreach ($t in $tiles) { $set[[int]$t] = $true }
  }
  $script:FixedOccupiedSlots = @($set.Keys | Sort-Object)
}

# Restore saved workstation anchors (if any) before derived paths/hitboxes are built.
$script:LoadedStationPositions = $false
foreach ($st in $script:Stations) { $st.defaultDeskX = [double]$st.deskX; $st.defaultDeskY = [double]$st.deskY }
try {
  if (Test-Path -LiteralPath $script:StationSaveFile) {
    $sj = [System.IO.File]::ReadAllText($script:StationSaveFile, [System.Text.Encoding]::UTF8) | ConvertFrom-Json
    for ($li = 0; $li -lt 6; $li++) {
      $sv = $sj.PSObject.Properties[('s' + $li)]
      if (-not $sv -or -not $sv.Value) { continue }
      $dx = [double]$sv.Value.deskX
      $dy = [double]$sv.Value.deskY
      if ($dx -ne $dx -or $dy -ne $dy) { continue }
      if ($dx -lt 284.0 -or $dx -gt 1080.0 -or $dy -lt 360.0 -or $dy -gt 684.0) { Write-PetLog "workstation save s$li rejected: out of bounds ($dx,$dy)"; $script:StationSaveDirty = $true; continue }
      if (@(Get-StationFootprintSlots $li $dx $dy 9).Count -eq 0) { Write-PetLog "workstation save s$li rejected: no full 3x3 floor block for sub-whales ($dx,$dy)"; $script:StationSaveDirty = $true; continue }
      Set-StationGeometry $li $dx $dy
      $script:Stations[$li].path = @((New-Point 455 360), (New-Point ($dx - 62.0 - 78.0) ($dy - 4.0 - 6.0)), (New-Point ($dx - 62.0) ($dy - 4.0)))
      $script:LoadedStationPositions = $true
    }
  }
  if ($script:StationSaveDirty) {
    # Rewrite the sanitized layout so rejected edge positions don't come back.
    $cleanOut = [ordered]@{}
    for ($ci2 = 0; $ci2 -lt 6; $ci2++) {
      $cst = $script:Stations[$ci2]
      $cleanOut['s' + $ci2] = [ordered]@{ deskX = [double]$cst.deskX; deskY = [double]$cst.deskY }
    }
    [System.IO.File]::WriteAllText($script:StationSaveFile, ($cleanOut | ConvertTo-Json -Depth 4 -Compress), [System.Text.Encoding]::UTF8)
    Write-PetLog 'workstation positions sanitized to defaults where edge anchors were invalid'
  }
} catch { Write-PetLog "workstation positions load failed: $($_.Exception.Message)" }

foreach ($station in $script:Stations) {
  $pts = $station.path
  $total = 0.0
  for ($j = 1; $j -lt $pts.Count; $j++) {
    $total += [Math]::Sqrt([Math]::Pow($pts[$j].x - $pts[$j - 1].x, 2) + [Math]::Pow($pts[$j].y - $pts[$j - 1].y, 2))
  }
  $rev = @()
  for ($j = $pts.Count - 1; $j -ge 0; $j--) { $rev += $pts[$j] }
  $station.total = $total
  $station.enterMs = ($total / 240.0) * 1000.0
  $station.exitMs = ($total / 100.0) * 1000.0
  $station.revPath = $rev
}

Update-DynamicOccupiedSlots
$script:HitBoxes = @()
for ($i = 0; $i -lt 6; $i++) {
  $st = $script:Stations[$i]
  $script:HitBoxes += @{
    L = (($st.seatX - 64.0) - $script:CropX) * $script:S
    T = (($st.seatY - 118.0) - $script:CropY) * $script:S
    W = 128.0 * $script:S
    H = 150.0 * $script:S
  }
}

function Get-PointAlong($points, [double]$total, [double]$progress) {
  if (-not $points -or $points.Count -eq 0) { return @{ x = 0.0; y = 0.0 } }
  if ($points.Count -eq 1 -or $total -le 0) { return @{ x = [double]$points[0].x; y = [double]$points[0].y } }
  $p = [Math]::Max(0.0, [Math]::Min(1.0, $progress))
  $remaining = $p * $total
  for ($j = 1; $j -lt $points.Count; $j++) {
    $a = $points[$j - 1]
    $b = $points[$j]
    $seg = [Math]::Sqrt([Math]::Pow($b.x - $a.x, 2) + [Math]::Pow($b.y - $a.y, 2))
    if ($remaining -le $seg -or $j -eq $points.Count - 1) {
      $t = if ($seg -gt 0) { [Math]::Min(1.0, $remaining / $seg) } else { 0.0 }
      return @{ x = $a.x + ($b.x - $a.x) * $t; y = $a.y + ($b.y - $a.y) * $t }
    }
    $remaining -= $seg
  }
  $last = $points[$points.Count - 1]
  return @{ x = [double]$last.x; y = [double]$last.y }
}

function Get-PreferredSeat([string]$id) {
  $sha = [System.Security.Cryptography.SHA1]::Create()
  try {
    $bytes = [System.Text.Encoding]::UTF8.GetBytes($id)
    $digest = $sha.ComputeHash($bytes)
    $value = [BitConverter]::ToUInt32($digest, 0)
    return [int]($value % 6)
  } finally {
    $sha.Dispose()
  }
}

function Get-HatIndex([string]$id) {
  $sha = [System.Security.Cryptography.SHA1]::Create()
  try {
    $digest = $sha.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($id))
    return [int]([BitConverter]::ToUInt32($digest, 0) % 12)
  } finally {
    $sha.Dispose()
  }
}

function Reconcile-Seats($previous, $activeIds, [bool]$hydrated, [double]$now, $states = @{}) {
  $seats = New-Object System.Collections.ArrayList
  for ($i = 0; $i -lt 6; $i++) {
    $prev = $null
    if ($previous -and $previous.Count -gt $i) { $prev = $previous[$i] }
    if ($prev) { [void]$seats.Add(@{ id = $prev.id; phase = $prev.phase; since = $prev.since }) }
    else { [void]$seats.Add($null) }
  }
  $activeSet = @{}
  foreach ($id in $activeIds) { $activeSet[[string]$id] = $true }
  for ($i = 0; $i -lt 6; $i++) {
    $seat = $seats[$i]
    if (-not $seat) { continue }
    if ($seat.phase -eq 'in') { continue }
    if ($seat.phase -eq 'at') {
      if (-not $activeSet.ContainsKey([string]$seat.id)) { $seats[$i] = @{ id = $seat.id; phase = 'linger'; since = $now } }
    } elseif ($seat.phase -eq 'linger') {
      if ($activeSet.ContainsKey([string]$seat.id)) { $seats[$i] = @{ id = $seat.id; phase = 'at' } }
    } elseif ($seat.phase -eq 'away') {
      # Out on an idle excursion (wander / water / nap); the slot stays reserved.
    } elseif ($seat.phase -eq 'return') {
      # Walking back to the reserved desk after new work arrived.
    } elseif ($seat.phase -eq 'out') {
      # Let an exit finish. This also lets an active low-priority slacking whale
      # be evicted for a seventh working session without cancelling its exit.
    } else {
      $seats[$i] = $null
    }
  }
  $occupied = @{}
  for ($i = 0; $i -lt 6; $i++) { if ($seats[$i]) { $occupied[[string]$seats[$i].id] = $true } }
  $waiting = $false
  foreach ($id in $activeIds) { if (-not $occupied.ContainsKey([string]$id)) { $waiting = $true; break } }
  if ($waiting) {
    $hasFree = $false
    for ($i = 0; $i -lt 6; $i++) { if (-not $seats[$i]) { $hasFree = $true; break } }
    if (-not $hasFree) {
      $evict = -1
      # v2.1 eviction policy: idle excursion first, then cooldown linger,
      # then finished-but-unread slacking. Running / waiting whales are kept.
      for ($i = 0; $i -lt 6; $i++) {
        if ($seats[$i] -and $seats[$i].phase -eq 'away' -and -not $activeSet.ContainsKey([string]$seats[$i].id)) { $evict = $i; break }
      }
      if ($evict -lt 0) {
        $oldest = [double]::MaxValue
        for ($i = 0; $i -lt 6; $i++) {
          $s = $seats[$i]
          if ($s -and $s.phase -eq 'linger') {
            $since = [double]$s.since
            if ($since -lt $oldest) { $oldest = $since; $evict = $i }
          }
        }
      }
      if ($evict -lt 0) {
        for ($i = 0; $i -lt 6; $i++) {
          $s = $seats[$i]
          if ($s -and $s.phase -eq 'at') {
            $st = ''
            $sid = [string]$s.id
            if ($states.ContainsKey($sid)) { $st = [string]$states[$sid] }
            if ($st -eq 'done' -or $st -eq 'failed') { $evict = $i; break }
          }
        }
      }
      if ($evict -ge 0) { $seats[$evict] = @{ id = $seats[$evict].id; phase = 'out' } }
    }
  }
  foreach ($id in $activeIds) {
    $idText = [string]$id
    if ($occupied.ContainsKey($idText)) { continue }
    $preferred = Get-PreferredSeat $idText
    $free = -1
    for ($step = 0; $step -lt 6; $step++) {
      $slot = ($preferred + $step) % 6
      if (-not $seats[$slot]) { $free = $slot; break }
    }
    if ($free -lt 0) { break }
    $phase = if ($hydrated) { 'in' } else { 'at' }
    $seats[$free] = @{ id = $idText; phase = $phase }
    $occupied[$idText] = $true
  }
  return ,($seats.ToArray())
}

function Load-Bitmap([string]$path) {
  $bi = New-Object System.Windows.Media.Imaging.BitmapImage
  $bi.BeginInit()
  $bi.CacheOption = [System.Windows.Media.Imaging.BitmapCacheOption]::OnLoad
  $bi.UriSource = New-Object System.Uri($path, [System.UriKind]::Absolute)
  $bi.EndInit()
  $bi.Freeze()
  return $bi
}

function New-Crop([System.Windows.Media.Imaging.BitmapSource]$sheet, [int]$x, [int]$y, [int]$w, [int]$h) {
  $crop = New-Object System.Windows.Media.Imaging.CroppedBitmap($sheet, (New-Object System.Windows.Int32Rect($x, $y, $w, $h)))
  $crop.Freeze()
  return $crop
}

function Update-ThemeChecks {
  foreach ($entry in $script:ThemeMenuEntries) {
    try {
      # Single-select marker drawn in the header (pixel font); no WPF check-box
      # column, which rendered every IsCheckable item as checked on this theme.
      $mark = if ($entry.choice -eq $script:ThemeChoice) { '* ' } else { '  ' }
      $entry.item.Header = $mark + [string]$entry.label
    } catch { }
  }
}

function Set-PetThemeChoice([string]$choice) {
  $resolved = Resolve-ThemeChoice $choice
  if (-not $script:ThemeFiles.ContainsKey($resolved)) { return }
  try {
    $path = Join-Path $script:AssetsDir $script:ThemeFiles[$resolved]
    $sheet = Load-Bitmap $path
    $script:ThemeChoice = $choice
    $script:ThemeName = $resolved
    $script:BgPath = $path
    $script:BgImage.Source = $sheet
    # Refresh the click-through alpha bitmap together with the visible room.
    try {
      $hs = New-Object System.IO.FileStream($path, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, ([System.IO.FileShare]::ReadWrite -bor [System.IO.FileShare]::Delete))
      try {
        $hb = New-Object System.Drawing.Bitmap($hs)
        try { $newHit = New-Object System.Drawing.Bitmap($hb) } finally { $hb.Dispose() }
      } finally { $hs.Close() }
      $oldHit = $script:BgHitBitmap
      $script:BgHitBitmap = $newHit
      if ($oldHit) { try { $oldHit.Dispose() } catch { } }
    } catch { Write-PetLog "theme hit bitmap refresh failed: $($_.Exception.Message)" }
    # v3.1: holiday props follow the active theme; resolve a tile clash if a
    # facility was parked on this theme's saved holiday tile.
    Resolve-PropCollisions
    Update-PropVisuals
    Update-SlotVisuals
    try {
      $dir = Split-Path -Parent $script:ThemePrefFile
      if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
      [System.IO.File]::WriteAllText($script:ThemePrefFile, $choice, [System.Text.Encoding]::UTF8)
    } catch { }
    Update-ThemeChecks
    Write-PetLog "theme choice=$choice resolved=$resolved"
  } catch {
    Write-PetLog "theme switch failed: $($_.Exception.Message)"
  }
}

# ---------------------------------------------------------------------------
# v3.1 deco props: two always-on facilities (water cooler, coffee machine) and
# six theme-bound holiday props. Props only ever stand on clean floor tiles
# from PlacementSlots (no free-floating, no dragging onto walls/desks); a
# dedicated 装修模式 shows those tiles and lets the player drag a prop from
# tile to tile (snapping to the nearest free tile) or click a prop to mirror
# it. Whales and props share ZIndex = round(anchorY) so depth stays natural.
# ---------------------------------------------------------------------------
function Get-PetNowMs {
  return $script:Watch.Elapsed.TotalMilliseconds + $script:ClockOffsetMs
}

# Returns every tile index occupied by a prop anchored at $slotIndex. Most
# props cover a single tile; wide props (mooncakes_table) declare footprint
# offsets in native tile units (dx/dy from the anchor tile centre). If any
# footprint tile is not a legal floor tile the anchor is invalid -> empty array.
function Get-PropFootprintSlots([string]$propId, [int]$slotIndex, [bool]$flip = $false) {
  $result = New-Object System.Collections.ArrayList
  if ($slotIndex -lt 0 -or $slotIndex -ge $script:PlacementSlots.Count) { return @() }
  [void]$result.Add($slotIndex)
  $def = $script:PropDefs[$propId]
  if (-not $def -or -not $def.footprint) { return @($result.ToArray()) }
  $base = $script:PlacementSlots[$slotIndex]
  $dir = 1.0
  if ($flip) { $dir = -1.0 }
  foreach ($off in @($def.footprint)) {
    # Mirror the footprint around the (centered) anchor when the sprite is flipped.
    $tx = [double]$base.x + [double]$off.dx * $dir
    $ty = [double]$base.y + [double]$off.dy
    $found = -1
    for ($i = 0; $i -lt $script:PlacementSlots.Count; $i++) {
      $sp = $script:PlacementSlots[$i]
      if ([Math]::Abs([double]$sp.x - $tx) -le 1.0 -and [Math]::Abs([double]$sp.y - $ty) -le 1.0) { $found = $i; break }
    }
    if ($found -lt 0) { return @() }
    if (-not $result.Contains($found)) { [void]$result.Add($found) }
  }
  return @($result.ToArray())
}

function Find-NearestSlot([double]$x, [double]$y) {
  $occupied = @{}
  foreach ($fo in $script:FixedOccupiedSlots) { $occupied[[int]$fo] = $true }
  $best = -1
  $bestD = [double]::MaxValue
  for ($si = 0; $si -lt $script:PlacementSlots.Count; $si++) {
    if ($occupied.ContainsKey($si)) { continue }
    $sp = $script:PlacementSlots[$si]
    $dx = [double]$sp.x - $x
    $dy = [double]$sp.y - $y
    $d = $dx * $dx + $dy * $dy
    if ($d -lt $bestD) { $bestD = $d; $best = $si }
  }
  return $best
}

function Find-NearestFreeSlot([double]$x, [double]$y, [string]$exceptId) {
  $occupied = @{}
  foreach ($fo in $script:FixedOccupiedSlots) { $occupied[[int]$fo] = $true }
  foreach ($propId in $script:PropOrder) {
    if ($propId -eq $exceptId) { continue }
    $img = $script:PropImgs[$propId]
    if (-not $img -or [string]$img.Visibility -ne 'Visible') { continue }
    $st = $script:PropState[$propId]
    if ($st) {
      foreach ($fs in @(Get-PropFootprintSlots $propId ([int]$st.slot) ([bool]$st.flip))) { $occupied[[int]$fs] = $true }
    }
  }
  $dragFlip = $false
  $dragSt = $script:PropState[$exceptId]
  if ($dragSt) { $dragFlip = [bool]$dragSt.flip }
  $best = -1
  $bestD = [double]::MaxValue
  for ($si = 0; $si -lt $script:PlacementSlots.Count; $si++) {
    if ($occupied.ContainsKey($si)) { continue }
    $candTiles = @(Get-PropFootprintSlots $exceptId $si $dragFlip)
    if ($candTiles.Count -eq 0) { continue }
    $bad = $false
    foreach ($ct in $candTiles) { if ($occupied.ContainsKey([int]$ct)) { $bad = $true; break } }
    if ($bad) { continue }
    $sp = $script:PlacementSlots[$si]
    $dx = [double]$sp.x - $x
    $dy = [double]$sp.y - $y
    $d = $dx * $dx + $dy * $dy
    if ($d -lt $bestD) { $bestD = $d; $best = $si }
  }
  return $best
}

function Update-SlotVisuals {
  if ($script:DecorHint) {
    if ($script:DecorMode) { $script:DecorHint.Visibility = [System.Windows.Visibility]::Visible }
    else { $script:DecorHint.Visibility = [System.Windows.Visibility]::Collapsed }
  }
  if (-not $script:SlotShapes -or $script:SlotShapes.Count -eq 0) { return }
  if (-not $script:DecorMode) {
    foreach ($poly in $script:SlotShapes) { $poly.Visibility = [System.Windows.Visibility]::Collapsed }
    return
  }
  $occupied = @{}
  foreach ($propId in $script:PropOrder) {
    if ($propId -eq $script:PropDragId) { continue }
    $img = $script:PropImgs[$propId]
    if (-not $img -or $img.Visibility -ne [System.Windows.Visibility]::Visible) { continue }
    $st = $script:PropState[$propId]
    if ($st) {
      foreach ($fs in @(Get-PropFootprintSlots $propId ([int]$st.slot) ([bool]$st.flip))) { $occupied[[int]$fs] = $true }
    }
  }
  foreach ($fo in $script:FixedOccupiedSlots) { $occupied[[int]$fo] = $true }
  $targetFoot = @()
  if ([int]$script:SlotTarget -ge 0 -and $script:PropDragId) { $tst = $script:PropState[$script:PropDragId]; $tflip = $false; if ($tst) { $tflip = [bool]$tst.flip }; $targetFoot = @(Get-PropFootprintSlots ([string]$script:PropDragId) ([int]$script:SlotTarget) $tflip) }
  $stationValid = @()
  if ($script:StationValidSlots) { $stationValid = @($script:StationValidSlots) }
  $stationTarget = @()
  if ($script:StationTargetSlots) { $stationTarget = @($script:StationTargetSlots) }
  for ($si = 0; $si -lt $script:SlotShapes.Count; $si++) {
    $poly = $script:SlotShapes[$si]
    $poly.Visibility = [System.Windows.Visibility]::Visible
    $isGold = (($si -eq [int]$script:SlotTarget) -or ($targetFoot -contains $si) -or ($stationTarget -contains $si))
    if ($isGold) {
      # Draw target cells above props/workstations so every occupied cell of a
      # multi-tile footprint is visible even when covered by the sprite itself.
      [System.Windows.Controls.Panel]::SetZIndex($poly, 1850)
      $poly.Fill = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(118, 255, 205, 84))
      $poly.Stroke = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(255, 255, 244, 200))
      $poly.StrokeThickness = 1.9
    } elseif ($stationValid -contains $si) {
      [System.Windows.Controls.Panel]::SetZIndex($poly, 4)
      $poly.Fill = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(120, 64, 220, 130))
      $poly.Stroke = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(245, 170, 255, 200))
      $poly.StrokeThickness = 1.6
    } elseif ($occupied.ContainsKey($si)) {
      [System.Windows.Controls.Panel]::SetZIndex($poly, 3)
      $poly.Fill = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(22, 120, 150, 160))
      $poly.Stroke = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(95, 140, 170, 180))
      $poly.StrokeThickness = 1.0
    } else {
      [System.Windows.Controls.Panel]::SetZIndex($poly, 3)
      $poly.Fill = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(64, 58, 204, 190))
      $poly.Stroke = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(225, 150, 240, 230))
      $poly.StrokeThickness = 1.0
    }
  }
}

function Set-DecorMode([bool]$on) {
  $script:DecorMode = [bool]$on
  if (-not $script:DecorMode) {
    $script:PropDragId = ''
    $script:PropDragging = $false
    $script:SlotTarget = -1
    $script:DeskDragId = -1
    $script:DeskDragging = $false
    $script:StationValidSlots = @()
    $script:StationTargetSlots = @()
  }
  if ($script:DecorMenuItem) {
    if ($script:DecorMode) { $script:DecorMenuItem.Header = '完成装修' }
    else { $script:DecorMenuItem.Header = '装修模式' }
  }
  if ($script:ResetPropsMenuItem) {
    if ($script:DecorMode) { $script:ResetPropsMenuItem.Visibility = [System.Windows.Visibility]::Visible }
    else { $script:ResetPropsMenuItem.Visibility = [System.Windows.Visibility]::Collapsed }
  }
  if ($script:ResetStationsMenuItem) {
    if ($script:DecorMode) { $script:ResetStationsMenuItem.Visibility = [System.Windows.Visibility]::Visible }
    else { $script:ResetStationsMenuItem.Visibility = [System.Windows.Visibility]::Collapsed }
  }
  Update-SlotVisuals
  Write-PetLog "decor mode=$($script:DecorMode)"
}

function Get-StandPoint([string]$facilityId) {
  $def = $script:PropDefs[$facilityId]
  $pos = $script:PropState[$facilityId]
  if (-not $def -or -not $pos -or -not $def.ContainsKey('interactX')) { return $null }
  return @{ x = [double]$pos.x + [double]$def.interactX; y = [double]$pos.y + [double]$def.interactY }
}

function Update-PropVisual([string]$propId) {
  $def = $script:PropDefs[$propId]
  $img = $script:PropImgs[$propId]
  if (-not $def -or -not $img) { return }
  $visible = $true
  if ([string]$def.kind -eq 'holiday') {
    # Holiday props carry their theme key (e.g. christmas_tree -> 'christmas').
    $visible = ([string]$def.theme -eq [string]$script:ThemeName)
  }
  $shadow = $null
  if ($script:PropShadows) { $shadow = $script:PropShadows[$propId] }
  if (-not $visible) {
    $img.Visibility = [System.Windows.Visibility]::Collapsed
    if ($shadow) { $shadow.Visibility = [System.Windows.Visibility]::Collapsed }
    return
  }
  $pos = $script:PropState[$propId]
  if (-not $pos) { return }
  $sc = [double]$def.scale
  # Round to whole WPF device-independent pixels so HighQuality resampling keeps
  # the bottom edge sharp (Canvas DIPs are quarter-native-pixel units here).
  $left = [Math]::Round((([double]$pos.x - [double]$def.pivotX * $sc) - $script:CropX) * $script:S)
  $top = [Math]::Round((([double]$pos.y - [double]$def.pivotY * $sc) - $script:CropY) * $script:S)
  Set-ImagePosition $img $left $top
  # Mirror horizontally around the sprite centre; pivots are exactly centred,
  # so the ground anchor and hit box stay in the same tile.
  if ([bool]$pos.flip -and $script:PropFlipX) { $img.RenderTransform = $script:PropFlipX }
  else { $img.RenderTransform = [System.Windows.Media.Transform]::Identity }
  $z = [int][Math]::Round([double]$pos.y)
  [System.Windows.Controls.Panel]::SetZIndex($img, $z)
  $img.Visibility = [System.Windows.Visibility]::Visible
  # Soft contact shadow on the floor tile directly under the ground anchor;
  # drawn one Z level behind its prop so high-res props visually sit on tiles.
  if ($shadow) {
    $sw = [Math]::Max(8.0, [Math]::Round([double]$def.width * $sc * $script:S * 0.72, 1))
    $shH = [Math]::Max(4.0, [Math]::Round($sw * 0.32, 1))
    # WPF Ellipse defaults to 0x0: without these two lines the contact shadow
    # was positioned correctly but never visible.
    $shadow.Width = $sw
    $shadow.Height = $shH
    $sLeft = [Math]::Round((([double]$pos.x - [double]$script:CropX) * $script:S) - $sw / 2.0)
    $sTop = [Math]::Round((([double]$pos.y - 2.0 - [double]$script:CropY) * $script:S) - $shH / 2.0)
    [System.Windows.Controls.Canvas]::SetLeft($shadow, $sLeft)
    [System.Windows.Controls.Canvas]::SetTop($shadow, $sTop)
    [System.Windows.Controls.Panel]::SetZIndex($shadow, $z - 1)
    $shadow.Visibility = [System.Windows.Visibility]::Visible
  }
}

function Update-PropVisuals {
  foreach ($propId in $script:PropOrder) { Update-PropVisual $propId }
}

function Get-PropAtPoint([System.Windows.Point]$point) {
  $nx = $point.X / $script:S + $script:CropX
  $ny = $point.Y / $script:S + $script:CropY
  $hit = ''
  foreach ($propId in $script:PropOrder) {
    $img = $script:PropImgs[$propId]
    if (-not $img -or $img.Visibility -ne [System.Windows.Visibility]::Visible) { continue }
    $def = $script:PropDefs[$propId]
    $pos = $script:PropState[$propId]
    if (-not $def -or -not $pos) { continue }
    $sc = [double]$def.scale
    $l = [double]$pos.x - [double]$def.pivotX * $sc
    $t = [double]$pos.y - [double]$def.pivotY * $sc
    $w = [double]$def.width * $sc
    $h = [double]$def.height * $sc
    if ($nx -ge $l -and $nx -le ($l + $w) -and $ny -ge $t -and $ny -le ($t + $h)) { $hit = $propId }
  }
  return $hit
}

function Save-PropPositions {
  try {
    $dir = Split-Path -Parent $script:PropPosFile
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
    $doc = [ordered]@{}
    foreach ($propId in $script:PropOrder) {
      $p = $script:PropState[$propId]
      if ($p) { $doc[$propId] = [ordered]@{ slot = [int]$p.slot; flip = [bool]$p.flip; x = [Math]::Round([double]$p.x, 2); y = [Math]::Round([double]$p.y, 2) } }
    }
    $json = $doc | ConvertTo-Json -Depth 4 -Compress
    [System.IO.File]::WriteAllText($script:PropPosFile, $json, [System.Text.Encoding]::UTF8)
  } catch { Write-PetLog "prop save failed: $($_.Exception.Message)" }
}

function Reset-PropPositions {
  foreach ($propId in $script:PropOrder) {
    $def = $script:PropDefs[$propId]
    if (-not $def) { continue }
    $slot = [int]$def.defaultSlot
    $sp = $script:PlacementSlots[$slot]
    $script:PropState[$propId] = @{ slot = $slot; x = [double]$sp.x; y = [double]$sp.y; flip = $false }
  }
  Update-PropVisuals
  Update-SlotVisuals
  Save-PropPositions
  $nowNow = Get-PetNowMs
  foreach ($fid in $script:FacilityIds) { Sync-IdleDrinkTrips $fid $nowNow }
  Write-PetLog 'props reset to defaults'
}

function Resolve-PropCollisions {
  # Only props visible right now (2 facilities + the active theme's holiday
  # prop) can occupy floor tiles at once. A prop claims every tile in its
  # footprint (mooncakes_table claims two adjacent tiles); fixed desk/chair
  # ground contacts are pre-reserved. Earlier props win; a later holiday prop
  # pushed off its saved tiles is moved to the nearest anchor whose full
  # footprint is still free.
  $used = @{}
  foreach ($fo in $script:FixedOccupiedSlots) { $used[[int]$fo] = $true }
  foreach ($propId in $script:PropOrder) {
    $def = $script:PropDefs[$propId]
    $st = $script:PropState[$propId]
    if (-not $def -or -not $st) { continue }
    $isVisible = $true
    if ([string]$def.kind -eq 'holiday') {
      $isVisible = ([string]$def.theme -eq [string]$script:ThemeName)
    }
    if (-not $isVisible) { continue }
    $slot = [int]$st.slot
    if ($slot -lt 0 -or $slot -ge $script:PlacementSlots.Count) { $slot = [int]$def.defaultSlot }
    $tiles = @(Get-PropFootprintSlots $propId $slot ([bool]$st.flip))
    $conflict = ($tiles.Count -eq 0)
    if (-not $conflict) {
      foreach ($t in $tiles) { if ($used.ContainsKey([int]$t)) { $conflict = $true; break } }
    }
    if ($conflict) {
      $base = $script:PlacementSlots[$slot]
      $best = -1
      $bestD = [double]::MaxValue
      for ($si = 0; $si -lt $script:PlacementSlots.Count; $si++) {
        $ct = @(Get-PropFootprintSlots $propId $si ([bool]$st.flip))
        if ($ct.Count -eq 0) { continue }
        $bad = $false
        foreach ($t in $ct) { if ($used.ContainsKey([int]$t)) { $bad = $true; break } }
        if ($bad) { continue }
        $sp2 = $script:PlacementSlots[$si]
        $dx = [double]$sp2.x - [double]$base.x
        $dy = [double]$sp2.y - [double]$base.y
        $d = $dx * $dx + $dy * $dy
        if ($d -lt $bestD) { $bestD = $d; $best = $si }
      }
      if ($best -ge 0) {
        $slot = $best
        $tiles = @(Get-PropFootprintSlots $propId $slot ([bool]$st.flip))
      }
    }
    $sp = $script:PlacementSlots[$slot]
    $st.slot = $slot
    $st.x = [double]$sp.x
    $st.y = [double]$sp.y
    foreach ($t in $tiles) { $used[[int]$t] = $true }
  }
}

function Initialize-Props {
  $script:PropState = @{}
  $script:PropImgs = @{}
  $script:PropShadows = @{}
  $savedProps = $null
  try {
    if (Test-Path -LiteralPath $script:PropPosFile) {
      $savedProps = [System.IO.File]::ReadAllText($script:PropPosFile, [System.Text.Encoding]::UTF8) | ConvertFrom-Json
    }
  } catch { Write-PetLog "prop positions load failed: $($_.Exception.Message)" }
  foreach ($propId in $script:PropOrder) {
    $def = $script:PropDefs[$propId]
    $slot = [int]$def.defaultSlot
    if ($slot -lt 0 -or $slot -ge $script:PlacementSlots.Count) { $slot = 0 }
    $flip = $false
    if ($savedProps) {
      try {
        $sv = $savedProps.PSObject.Properties[$propId]
        if ($sv -and $sv.Value) {
          $val = $sv.Value
          $lx = $null
          $ly = $null
          if ($val.PSObject.Properties['x'] -and $val.PSObject.Properties['y']) {
            try {
              $cx = [double]$val.x
              $cy = [double]$val.y
              if ($cx -eq $cx -and $cy -eq $cy) { $lx = $cx; $ly = $cy }
            } catch { }
          }
          if ($null -ne $lx) {
            # Saved coordinates win over the slot index: the slot list is
            # authored by hand and may be re-ordered/re-selected between
            # builds. Accept only spots within 48 native px of a current tile;
            # anything else (old free-drag "in the sky" saves, removed tiles)
            # falls back to this prop's default slot.
            $ni = Find-NearestSlot $lx $ly
            if ($ni -ge 0) {
              $nsp = $script:PlacementSlots[$ni]
              $ddx = [double]$nsp.x - $lx
              $ddy = [double]$nsp.y - $ly
              if (($ddx * $ddx + $ddy * $ddy) -le 2304.0) { $slot = $ni }
            }
          } elseif ($val.PSObject.Properties['slot']) {
            $ci = 0
            if ([int]::TryParse([string]$val.slot, [ref]$ci) -and $ci -ge 0 -and $ci -lt $script:PlacementSlots.Count) { $slot = $ci }
          }
          if ($val.PSObject.Properties['flip']) { $flip = [bool]$val.flip }
        }
      } catch { }
    }
    $sp = $script:PlacementSlots[$slot]
    $script:PropState[$propId] = @{ slot = $slot; x = [double]$sp.x; y = [double]$sp.y; flip = [bool]$flip }
    $imgPath = Join-Path $script:AssetsDir ([string]$def.file)
    $pimg = New-Object System.Windows.Controls.Image
    $pimg.Source = Load-Bitmap $imgPath
    $pimg.Width = [double]$def.width * [double]$def.scale * $script:S
    $pimg.Height = [double]$def.height * [double]$def.scale * $script:S
    $pimg.Stretch = [System.Windows.Media.Stretch]::Fill
    $pimg.RenderTransformOrigin = New-Object System.Windows.Point(0.5, 0.5)
    $pimg.IsHitTestVisible = $false
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($pimg, [System.Windows.Media.BitmapScalingMode]::HighQuality)
    $pimg.Visibility = [System.Windows.Visibility]::Collapsed
    [void]$canvas.Children.Add($pimg)
    $script:PropImgs[$propId] = $pimg
    $shadow = New-Object System.Windows.Shapes.Ellipse
    $shadow.Fill = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(88, 8, 13, 20))
    $shadow.StrokeThickness = 0.0
    $shadow.IsHitTestVisible = $false
    $shadow.Visibility = [System.Windows.Visibility]::Collapsed
    [void]$canvas.Children.Add($shadow)
    $script:PropShadows[$propId] = $shadow
  }
  Resolve-PropCollisions
  Update-PropVisuals
  # Deco-mode floor layer: one translucent isometric tile per legal slot.
  if (-not $script:PropFlipX) { $script:PropFlipX = New-Object System.Windows.Media.ScaleTransform(-1.0, 1.0) }
  $script:SlotShapes = @()
  foreach ($slotDef in $script:PlacementSlots) {
    $poly = New-Object System.Windows.Shapes.Polygon
    $pts = New-Object System.Windows.Media.PointCollection
    # WPF Polygon points live in the shape's local box: keep every point
    # NON-NEGATIVE inside (0..26.5, 0..13) so the Canvas.Left/Top below
    # (centre - half size) places the diamond centre exactly at (cx, cy).
    # Do not go back to points centred on (0,0): Canvas then subtracts the
    # half-size twice and every tile renders one isometric step (-53,-26
    # native px) up-left, which looked like the whole grid was off by one.
    [void]$pts.Add((New-Object System.Windows.Point(13.875, 0.0)))
    [void]$pts.Add((New-Object System.Windows.Point(27.75, 6.9375)))
    [void]$pts.Add((New-Object System.Windows.Point(13.875, 13.875)))
    [void]$pts.Add((New-Object System.Windows.Point(0.0, 6.9375)))
    $poly.Points = $pts
    $poly.StrokeThickness = 1.0
    $poly.Fill = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(0, 0, 0, 0))
    $poly.Stroke = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(0, 0, 0, 0))
    $poly.IsHitTestVisible = $false
    $poly.Visibility = [System.Windows.Visibility]::Collapsed
    $cx = ([double]$slotDef.x - $script:CropX) * $script:S
    $cy = ([double]$slotDef.y - $script:CropY) * $script:S
    [System.Windows.Controls.Canvas]::SetLeft($poly, $cx - 13.875)
    [System.Windows.Controls.Canvas]::SetTop($poly, $cy - 6.9375)
    [System.Windows.Controls.Panel]::SetZIndex($poly, 3)
    [void]$canvas.Children.Add($poly)
    $script:SlotShapes += $poly
  }
  $hintBorder = New-Object System.Windows.Controls.Border
  $hintBorder.Background = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(232, 16, 24, 34))
  $hintBorder.BorderBrush = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(230, 100, 220, 200))
  $hintBorder.BorderThickness = New-Object System.Windows.Thickness(1.0)
  $hintBorder.CornerRadius = New-Object System.Windows.CornerRadius(4)
  $hintBorder.Padding = New-Object System.Windows.Thickness(5, 1, 5, 2)
  $hintBorder.IsHitTestVisible = $false
  $hintBorder.Visibility = [System.Windows.Visibility]::Collapsed
  $hintText = New-Object System.Windows.Controls.TextBlock
  $hintText.Text = '装修模式：拖动摆放到格位 · 单击摆件翻转 · 右键或 Esc 完成'
  $hintText.Foreground = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(196, 246, 236))
  $hintText.FontFamily = if ($script:UiFont) { $script:UiFont } else { New-Object System.Windows.Media.FontFamily('Microsoft YaHei UI') }
  $hintText.FontSize = 10.0
  try {
    [System.Windows.Media.TextOptions]::SetTextFormattingMode($hintText, [System.Windows.Media.TextFormattingMode]::Display)
    [System.Windows.Media.TextOptions]::SetTextRenderingMode($hintText, [System.Windows.Media.TextRenderingMode]::Aliased)
  } catch { }
  $hintBorder.Child = $hintText
  [System.Windows.Controls.Canvas]::SetLeft($hintBorder, 4.0)
  [System.Windows.Controls.Canvas]::SetTop($hintBorder, 4.0)
  [System.Windows.Controls.Panel]::SetZIndex($hintBorder, 1900)
  [void]$canvas.Children.Add($hintBorder)
  $script:DecorHint = $hintBorder
  Update-SlotVisuals
  $visibleLog = @()
  foreach ($propId in $script:PropOrder) {
    $pimgNow = $script:PropImgs[$propId]
    $pstNow = $script:PropState[$propId]
    if ($pimgNow -and $pstNow -and [string]$pimgNow.Visibility -eq 'Visible') { $visibleLog += "$propId@$($pstNow.slot)/flip=$($pstNow.flip)" }
  }
  Write-PetLog "props ready: count=$($script:PropOrder.Count) slots=$($script:PlacementSlots.Count) theme=$($script:ThemeName) visible=$($visibleLog -join ',')"
}

function Get-DpiScale {
  try {
    $dpi = [System.Windows.Media.VisualTreeHelper]::GetDpi($script:Window)
    return @{ X = $dpi.DpiScaleX; Y = $dpi.DpiScaleY }
  } catch {
    return @{ X = 1.0; Y = 1.0 }
  }
}

$script:PosFile = Join-Path $env:LOCALAPPDATA 'dsh-whale-pet\position.json'

function Get-DefaultPosition {
  $wa = [System.Windows.SystemParameters]::WorkArea
  return @{ Left = ($wa.Right - $script:W - 24.0); Top = ($wa.Bottom - $script:H - 24.0) }
}

function Load-Position {
  try {
    if (Test-Path -LiteralPath $script:PosFile) {
      $saved = [System.IO.File]::ReadAllText($script:PosFile, [System.Text.Encoding]::UTF8) | ConvertFrom-Json
      $left = [double]$saved.left
      $top = [double]$saved.top
      # Require the saved window centre to lie on a real monitor's working area.
      # A plain union-of-all-screens bound would wrongly accept dead corners
      # between differently sized/offset monitors or after a secondary screen
      # was unplugged.
      $valid = $false
      try {
        Add-Type -AssemblyName System.Windows.Forms
        $scale = 1.0
        try {
          $pW = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds.Width
          $dW = [double][System.Windows.SystemParameters]::PrimaryScreenWidth
          if ($pW -gt 0 -and $dW -gt 0) { $scale = [double]$pW / $dW }
        } catch { }
        if ($scale -le 0.1) { $scale = 1.0 }
        $cx = $left + [double]$script:W / 2.0
        $cy = $top + [double]$script:H / 2.0
        foreach ($scr in [System.Windows.Forms.Screen]::AllScreens) {
          $wa = $scr.WorkingArea
          $sl = [double]$wa.Left / $scale
          $st = [double]$wa.Top / $scale
          $sr = [double]$wa.Right / $scale
          $sb = [double]$wa.Bottom / $scale
          if ($cx -ge $sl -and $cx -le $sr -and $cy -ge $st -and $cy -le $sb) { $valid = $true; break }
        }
      } catch { $valid = $false }
      if ($valid) {
        return @{ Left = $left; Top = $top }
      }
    }
  } catch { }
  return (Get-DefaultPosition)
}

function Save-Position {
  try {
    $dir = Split-Path -Parent $script:PosFile
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
    $json = @{ left = [double]$script:Window.Left; top = [double]$script:Window.Top } | ConvertTo-Json -Compress
    [System.IO.File]::WriteAllText($script:PosFile, $json, [System.Text.Encoding]::UTF8)
  } catch { }
}

function Set-ImagePosition($image, [double]$left, [double]$top) {
  [System.Windows.Controls.Canvas]::SetLeft($image, $left)
  [System.Windows.Controls.Canvas]::SetTop($image, $top)
}

function Reset-PetPosition {
  $pos = Get-DefaultPosition
  $script:Window.Left = $pos.Left
  $script:Window.Top = $pos.Top
  Save-Position
}

function Close-Pet {
  try { $script:Timer.Stop() } catch { }
  Remove-TrayIcon
  try { $script:Window.Close() } catch { }
}

function Remove-TrayIcon {
  try {
    if ($script:TrayIcon) {
      $script:TrayIcon.Visible = $false
      $script:TrayIcon.Dispose()
      $script:TrayIcon = $null
    }
  } catch { }
}

function Hide-PetToTray {
  try {
    if ($script:Window) { $script:Window.Hide() }
    # No visible pixels while tucked in the tray: pause the 25 fps UI timer so
    # the hidden pet costs ~0% CPU; Show-PetFromTray restarts it.
    try { if ($script:Timer) { $script:Timer.Stop() } } catch { }
    Write-PetLog 'pet hidden to tray'
    if ($script:TrayIcon -and -not $script:TrayTipShown) {
      $script:TrayTipShown = $true
      try {
        $script:TrayIcon.ShowBalloonTip(1800, '鲸鱼工位', '桌宠已收到托盘，点右下角的小鲸鱼图标就能重新打开。', [System.Windows.Forms.ToolTipIcon]::Info)
      } catch { }
    }
  } catch { Write-PetLog "hide to tray failed: $($_.Exception.Message)" }
}

function Show-PetFromTray {
  try {
    if ($script:Window) {
      $script:Window.Show()
      $script:Window.WindowState = [System.Windows.WindowState]::Normal
      $script:Window.Topmost = $true
      try { [void]$script:Window.Activate() } catch { }
      try { if ($script:Timer -and -not $script:Timer.IsEnabled) { $script:Timer.Start() } } catch { }
      Write-PetLog 'pet shown from tray'
    }
  } catch { Write-PetLog "show from tray failed: $($_.Exception.Message)" }
}

function Test-InteractivePoint([double]$x, [double]$y) {
  if ($x -lt 0 -or $y -lt 0 -or $x -ge $script:W -or $y -ge $script:H) { return $false }
  foreach ($hb in $script:HitBoxes) {
    if ($x -ge $hb.L -and $x -le ($hb.L + $hb.W) -and $y -ge $hb.T -and $y -le ($hb.T + $hb.H)) { return $true }
  }
  try { if (Get-PropAtPoint (New-Object System.Windows.Point($x, $y))) { return $true } } catch { }
  try {
    $bx = [int][Math]::Floor($x / $script:W * $script:CropW)
    $by = [int][Math]::Floor($y / $script:H * $script:CropH)
    if ($bx -ge 0 -and $by -ge 0 -and $bx -lt $script:CropW -and $by -lt $script:CropH) {
      $alpha = $script:BgHitBitmap.GetPixel($bx, $by).A
      return ($alpha -gt 24)
    }
  } catch { }
  return $false
}

function Get-HoverSeat([System.Windows.Point]$point) {
  for ($i = 0; $i -lt 6; $i++) {
    $seat = $script:Seats[$i]
    if (-not $seat) { continue }
    $item = $script:SessionById[$seat.id]
    if (-not $item) { continue }
    $hb = $script:HitBoxes[$i]
    if ($point.X -ge $hb.L -and $point.X -le ($hb.L + $hb.W) -and $point.Y -ge $hb.T -and $point.Y -le ($hb.T + $hb.H)) { return $i }
  }
  return -1
}

function Open-Session([string]$id) {
  try {
    $uri = "$($script:BridgeUrl)/open?id=$([System.Uri]::EscapeDataString($id))"
    $response = Invoke-WebRequest -Uri $uri -UseBasicParsing -TimeoutSec 3
    Write-PetLog "open requested for $id -> HTTP $($response.StatusCode)"
  } catch {
    Write-PetLog "open request failed: $($_.Exception.Message)"
  }
  try {
    $proc = Get-Process -Name 'DeepSeek Harness' -ErrorAction SilentlyContinue | Where-Object { $_.MainWindowHandle -ne [System.IntPtr]::Zero } | Select-Object -First 1
    if ($proc) {
      $hwnd = $proc.MainWindowHandle
      if ([WhalePetNative]::IsIconic($hwnd)) { [void][WhalePetNative]::ShowWindow($hwnd, 9) }
      [void][WhalePetNative]::SetForegroundWindow($hwnd)
    }
  } catch { }
}

function Update-DoorAnimation([double]$now) {
  $traveling = $false
  foreach ($s in $script:Seats) {
    if ($s -and ($s.phase -eq 'in' -or $s.phase -eq 'out')) { $traveling = $true; break }
  }
  # Idle whales leave through the same sliding door: start sliding it open
  # once a departing excursion is within ~190 native px of the doorway.
  if (-not $traveling) {
    foreach ($trip in @($script:IdleTrips.Values)) {
      if (-not $trip -or [string]$trip.mode -ne 'leave') { continue }
      $total = [double]$trip.total
      $elapsed = [Math]::Max(0.0, $now - [double]$trip.startedAt)
      $duration = [double]$trip.duration
      $p = if ($duration -gt 0) { [Math]::Min(1.0, $elapsed / $duration) } else { 1.0 }
      if (($total - $p * $total) -le 190.0) { $traveling = $true; break }
    }
  }
  if (-not $traveling) {
    foreach ($subSlot in $script:SubSlots.Values) {
      if ($subSlot -and ($subSlot.phase -eq 'enter' -or $subSlot.phase -eq 'exit')) { $traveling = $true; break }
    }
  }
  $frameMs = 1000.0 / 8.0
  if ($traveling) {
    if ($script:DoorMode -ne 'opening' -and $script:DoorMode -ne 'open') {
      $script:DoorMode = 'opening'
      $script:DoorSince = $now
      $script:DoorFrame = 1
    } elseif ($script:DoorMode -eq 'opening' -and ($now - $script:DoorSince) -ge $frameMs) {
      $script:DoorMode = 'open'
      $script:DoorFrame = 2
    }
  } else {
    if ($script:DoorMode -eq 'open' -or $script:DoorMode -eq 'opening') {
      $script:DoorMode = 'closing'
      $script:DoorSince = $now
      $script:DoorFrame = 1
    } elseif ($script:DoorMode -eq 'closing') {
      if (($now - $script:DoorSince) -ge $frameMs) {
        $script:DoorMode = 'closed'
        $script:DoorFrame = 0
      }
    } else {
      $script:DoorFrame = 0
    }
  }
  if ($script:DoorImg) { $script:DoorImg.Source = $script:DoorFrames[$script:DoorFrame] }
}

function Get-StringHashUInt32([string]$text) {
  $sha = [System.Security.Cryptography.SHA1]::Create()
  try {
    $digest = $sha.ComputeHash([System.Text.Encoding]::UTF8.GetBytes($text))
    return [BitConverter]::ToUInt32($digest, 0)
  } finally { $sha.Dispose() }
}

function Get-IdlePersonality([string]$id) {
  $names = @('explorer', 'hydrator', 'sleeper', 'homebody')
  $index = [int]((Get-StringHashUInt32 ($id + ':personality')) % 4)
  return $names[$index]
}

function Get-PathTotal($points) {
  $total = 0.0
  for ($j = 1; $j -lt $points.Count; $j++) {
    $a = $points[$j - 1]; $b = $points[$j]
    $total += [Math]::Sqrt([Math]::Pow([double]$b.x - [double]$a.x, 2) + [Math]::Pow([double]$b.y - [double]$a.y, 2))
  }
  return $total
}

function ConvertTo-RoutePoints($rawPoints) {
  $route = @()
  foreach ($pt in @($rawPoints)) {
    if ($null -eq $pt) { continue }
    $route += @{ x = [double]$pt[0]; y = [double]$pt[1] }
  }
  return ,$route
}

function Get-RouteBackFromDistance($points, [double]$total, [double]$travelled) {
  $dist = [Math]::Max(0.0, [Math]::Min($total, $travelled))
  $acc = 0.0
  for ($j = 1; $j -lt $points.Count; $j++) {
    $a = $points[$j - 1]; $b = $points[$j]
    $seg = [Math]::Sqrt([Math]::Pow([double]$b.x - [double]$a.x, 2) + [Math]::Pow([double]$b.y - [double]$a.y, 2))
    if ($acc + $seg -ge $dist -or $j -eq $points.Count - 1) {
      $remain = [Math]::Max(0.0, [Math]::Min($seg, $dist - $acc))
      $t = if ($seg -gt 0) { $remain / $seg } else { 0.0 }
      $back = @(@{ x = [double]$a.x + ([double]$b.x - [double]$a.x) * $t; y = [double]$a.y + ([double]$b.y - [double]$a.y) * $t })
      for ($r = $j - 1; $r -ge 0; $r--) { $back += $points[$r] }
      return ,$back
    }
    $acc += $seg
  }
  return ,@($points[0])
}

function Get-RouteForwardSegment($points, [double]$total, [double]$fromDist, [double]$toDist) {
  $from = [Math]::Max(0.0, [Math]::Min($total, $fromDist))
  $to = [Math]::Max(0.0, [Math]::Min($total, $toDist))
  if ($to -lt $from) { $tmp = $from; $from = $to; $to = $tmp }
  $out = @()
  $fromProg = if ($total -gt 0) { $from / $total } else { 0.0 }
  $toProg = if ($total -gt 0) { $to / $total } else { 0.0 }
  $out += (Get-PointAlong $points $total $fromProg)
  $acc = 0.0
  for ($j = 1; $j -lt $points.Count; $j++) {
    $a = $points[$j - 1]; $b = $points[$j]
    $seg = [Math]::Sqrt([Math]::Pow([double]$b.x - [double]$a.x, 2) + [Math]::Pow([double]$b.y - [double]$a.y, 2))
    $acc += $seg
    if ($acc -gt $from + 0.5 -and $acc -lt $to - 0.5) { $out += $b }
  }
  $out += (Get-PointAlong $points $total $toProg)
  $clean = @()
  foreach ($p in $out) {
    if ($clean.Count -eq 0 -or ([Math]::Abs([double]$p.x - [double]$clean[$clean.Count - 1].x) + [Math]::Abs([double]$p.y - [double]$clean[$clean.Count - 1].y)) -gt 0.01) {
      $clean += $p
    }
  }
  return ,$clean
}

$script:PetTooltipCache = @{}
function Set-PetTooltip($img, [string]$text) {
  if (-not $img) { return }
  $key = [System.Runtime.CompilerServices.RuntimeHelpers]::GetHashCode($img).ToString()
  if (-not $text) {
    if ($script:PetTooltipCache.ContainsKey($key)) {
      $script:PetTooltipCache[$key].Content = ''
    }
    if ($img.ToolTip) { $img.ToolTip = $null }
    return
  }
  $tipObj = $script:PetTooltipCache[$key]
  if ($tipObj) {
    # Reuse the existing ToolTip: only update its text when it actually changes.
    if ([string]$tipObj.Content -ne $text) { $tipObj.Content = $text }
    if ($img.ToolTip -ne $tipObj) { $img.ToolTip = $tipObj }
    return
  }
  $tipObj = New-Object System.Windows.Controls.ToolTip
  $tipObj.Content = $text
  if ($script:UiFont) { $tipObj.FontFamily = $script:UiFont }
  $tipObj.FontSize = 12.0
  $tipObj.Background = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(245, 18, 24, 34))
  $tipObj.Foreground = [System.Windows.Media.Brushes]::White
  $tipObj.BorderBrush = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(255, 96, 165, 250))
  $tipObj.BorderThickness = New-Object System.Windows.Thickness(1.0)
  $tipObj.Padding = New-Object System.Windows.Thickness(6, 2, 6, 2)
  try {
    [System.Windows.Media.TextOptions]::SetTextFormattingMode($tipObj, [System.Windows.Media.TextFormattingMode]::Display)
    [System.Windows.Media.TextOptions]::SetTextRenderingMode($tipObj, [System.Windows.Media.TextRenderingMode]::Aliased)
  } catch { }
  $script:PetTooltipCache[$key] = $tipObj
  $img.ToolTip = $tipObj
}

function Set-IdleShadow([int]$i, $pos, [double]$width, [double]$height, [double]$opacity) {
  try {
    if (-not $script:WhaleShadows -or $script:WhaleShadows.Count -le $i) { return }
    $shadow = $script:WhaleShadows[$i]
    if (-not $shadow) { return }
    if ($opacity -le 0.01) { $shadow.Visibility = [System.Windows.Visibility]::Collapsed; return }
    $shadow.Width = $width; $shadow.Height = $height; $shadow.Opacity = $opacity
    $shadow.Visibility = [System.Windows.Visibility]::Visible
    $left = (([double]$pos.x - [double]$script:CropX) * [double]$script:S) - $width / 2.0
    $top = (([double]$pos.y - 2.0 - [double]$script:CropY) * [double]$script:S) - $height / 2.0
    [System.Windows.Controls.Canvas]::SetLeft($shadow, $left)
    [System.Windows.Controls.Canvas]::SetTop($shadow, $top)
    [System.Windows.Controls.Panel]::SetZIndex($shadow, [int][Math]::Round([double]$pos.y) - 1)
  } catch { }
}

function Hide-IdleShadow([int]$i) {
  try {
    if ($script:WhaleShadows -and $script:WhaleShadows.Count -gt $i -and $script:WhaleShadows[$i]) {
      $script:WhaleShadows[$i].Visibility = [System.Windows.Visibility]::Collapsed
    }
  } catch { }
}

function Hide-IdleEmote([int]$i) {
  try {
    if ($script:IdleEmotes -and $script:IdleEmotes.Count -gt $i -and $script:IdleEmotes[$i]) {
      $script:IdleEmotes[$i].Visibility = [System.Windows.Visibility]::Collapsed
    }
  } catch { }
}

function Update-IdleEmote([int]$i, $trip, [double]$now, [string]$text, [bool]$sleepy) {
  try {
    if (-not $script:IdleEmotes -or $script:IdleEmotes.Count -le $i) { return }
    $emote = $script:IdleEmotes[$i]
    if (-not $emote) { return }
    if ([string]$emote.Text -ne $text) { $emote.Text = $text }
    $emote.FontSize = if ($sleepy) { 12.0 } else { 10.5 }
    $emote.Foreground = if ($sleepy) {
      New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(255, 243, 176))
    } else {
      New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(191, 233, 255))
    }
    $stayT = [Math]::Max(0.0, $now - [double]$trip.stayStartAt)
    $frac = (($stayT / 1000.0) % 1.7) / 1.7
    $emote.Opacity = if ($frac -lt 0.18) { $frac / 0.18 } else { [Math]::Max(0.0, (1.0 - $frac) / 0.82) }
    $emote.Visibility = [System.Windows.Visibility]::Visible
    $emW = if ($sleepy) { 22.0 } else { 48.0 }
    $left = (([double]$trip.stayAt.x - [double]$script:CropX) * [double]$script:S) + 6.0 + $frac * 5.0
    $top = (([double]$trip.stayAt.y - [double]$script:CropY) * [double]$script:S) - 18.0 - $frac * 11.0
    if ($left -gt ([double]$script:W - $emW - 2.0)) { $left = [double]$script:W - $emW - 2.0 }
    if ($left -lt 2.0) { $left = 2.0 }
    if ($top -lt 2.0) { $top = 2.0 }
    [System.Windows.Controls.Canvas]::SetLeft($emote, $left)
    [System.Windows.Controls.Canvas]::SetTop($emote, $top)
  } catch { }
}

function Hide-PetShadow([int]$i) {
  Hide-IdleShadow $i
}

function Render-IdleWhale([int]$i, [string]$animName, [double]$now, $pos, [bool]$flip, [string]$tip, [int]$frameOverride = -1) {
  $anim = $script:IdleAnims[$animName]
  $frames = $script:IdleFrames[$animName]
  if ($frameOverride -ge 0) {
    $idx = [int][Math]::Min($frames.Count - 1, $frameOverride)
  } else {
    $idx = [int]([Math]::Floor(($now + $i * 83.0) / (1000.0 / $anim.fps))) % $anim.frames
  }
  $img = $script:WhaleImgs[$i]
  $img.Source = $frames[$idx]
  $img.Visibility = [System.Windows.Visibility]::Visible
  $img.Opacity = 1.0
  $img.Opacity = 1.0
  Set-PetTooltip $img $tip
  if ($flip) { $img.RenderTransform = $script:FlipX } else { $img.RenderTransform = [System.Windows.Media.Transform]::Identity }
  # A tiny walk bob makes the idle gait feel less like a sliding sticker.
  $bob = 0.0
  if ($animName -eq 'walk_idle') { $bob = -[Math]::Abs([Math]::Sin(($now / 115.0) + $i * 1.7)) * 2.4 }
  $left = (($pos.x - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
  $top = (($pos.y + $bob - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
  Set-ImagePosition $img $left $top
  [System.Windows.Controls.Panel]::SetZIndex($img, [int][Math]::Round($pos.y))
  Set-IdleShadow $i $pos 24.0 5.5 0.95
  $script:ChairImgs[$i].Visibility = [System.Windows.Visibility]::Visible
  $hatImg = $script:HatImgs[$i]
  $seatNow = $script:Seats[$i]
  $hatSessionId = ''
  if ($seatNow) { $hatSessionId = [string]$seatNow.id }
  if (-not $hatSessionId -and $script:IdleTrips[$i]) { $hatSessionId = [string]$script:IdleTrips[$i].sessionId }
  if ($hatSessionId) {
    $hatIdx = Get-HatIndex $hatSessionId
    if ($hatIdx -lt $script:HatFrames.Count) {
      $hatImg.Source = $script:HatFrames[$hatIdx]
      $hatImg.Visibility = [System.Windows.Visibility]::Visible
      $hatImg.Opacity = 1.0
      $hatImg.RenderTransform = $img.RenderTransform
      $hatOff = $script:IdleHatOffsets[$animName]
      $hatDelta = $script:IdleHatFrameDeltas[$animName][$idx]
      $hatOffX = [double]$hatOff[0] + [double]$hatDelta.x * $script:WhaleScale
      $hatOffY = [double]$hatOff[1] + [double]$hatDelta.y * $script:WhaleScale
      if ($flip) { $hatOffX = -$hatOffX }
      $hatX = $pos.x + $hatOffX
      $hatY = $pos.y + $bob + $hatOffY
      $hatLeft = (($hatX - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
      $hatTop = (($hatY - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
      Set-ImagePosition $hatImg $hatLeft $hatTop
      [System.Windows.Controls.Panel]::SetZIndex($hatImg, [int][Math]::Round($pos.y))
    } else {
      $hatImg.Visibility = [System.Windows.Visibility]::Collapsed
    }
  } else {
    $hatImg.Visibility = [System.Windows.Visibility]::Collapsed
  }
  $script:OverlayImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:BubbleImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:DotImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  Hide-Subwhales $i
}

function Render-SneakOutAt([int]$i, [double]$now, $pos, [bool]$flip, [string]$tip, [double]$opacity) {
  $anim = $script:Animations['sneak_out']
  $frames = $script:WhaleFrames['sneak_out']
  $idx = [int]([Math]::Floor(($now + $i * 83.0) / (1000.0 / $anim.fps))) % $anim.frames
  $img = $script:WhaleImgs[$i]
  $img.Source = $frames[$idx]
  $img.Visibility = [System.Windows.Visibility]::Visible
  $img.Opacity = 1.0
  $img.Opacity = $opacity
  Set-PetTooltip $img $tip
  if ($flip) { $img.RenderTransform = $script:FlipX } else { $img.RenderTransform = [System.Windows.Media.Transform]::Identity }
  $left = (($pos.x - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
  $top = (($pos.y - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
  Set-ImagePosition $img $left $top
  [System.Windows.Controls.Panel]::SetZIndex($img, [int][Math]::Round($pos.y))
  Set-IdleShadow $i $pos 30.0 6.2 ([Math]::Max(0.0, $opacity * 0.95))
  $script:ChairImgs[$i].Visibility = [System.Windows.Visibility]::Visible
  $hatImg = $script:HatImgs[$i]
  $seatNow = $script:Seats[$i]
  if ($seatNow) {
    $hatIdx = Get-HatIndex ([string]$seatNow.id)
    if ($hatIdx -lt $script:HatFrames.Count) {
      $hatImg.Source = $script:HatFrames[$hatIdx]
      $hatImg.Visibility = [System.Windows.Visibility]::Visible
      $hatImg.Opacity = $opacity
      $hatImg.RenderTransform = $img.RenderTransform
      $hatOff = $script:HatOffsets['sneak_out']
      $hatDelta = $script:HatFrameDeltas['sneak_out'][$idx]
      $hatOffX = [double]$hatOff[0] + [double]$hatDelta.x * $script:WhaleScale
      $hatOffY = [double]$hatOff[1] + [double]$hatDelta.y * $script:WhaleScale
      if ($flip) { $hatOffX = -$hatOffX }
      $hatX = $pos.x + $hatOffX
      $hatY = $pos.y + $hatOffY
      $hatLeft = (($hatX - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
      $hatTop = (($hatY - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
      Set-ImagePosition $hatImg $hatLeft $hatTop
      [System.Windows.Controls.Panel]::SetZIndex($hatImg, [int][Math]::Round($pos.y))
    } else {
      $hatImg.Visibility = [System.Windows.Visibility]::Collapsed
    }
  } else {
    $hatImg.Visibility = [System.Windows.Visibility]::Collapsed
  }
  $script:OverlayImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:BubbleImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:DotImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  Hide-Subwhales $i
}

function Get-IdleRoll([string]$id, [int]$serial, [int]$step, [string]$salt) {
  $u = Get-StringHashUInt32 ("$id|idle|$serial|$step|$salt")
  return ([double]$u / 4294967296.0)
}

function Get-IdleRoutePoints([string]$fromKey, [string]$toKey) {
  if (-not $script:IdleNetwork) { return $null }
  $fromMap = $script:IdleNetwork.routes[$fromKey]
  if (-not $fromMap) { return $null }
  $pts = $fromMap[$toKey]
  if (-not $pts -or @($pts).Count -lt 1) { return $null }
  # Workstation nodes s0..s5 follow the draggable desks: the network table is
  # static, so rewrite its endpoints to the live seat anchors on every read.
  $out = @()
  foreach ($p in @($pts)) { $out += @{ x = [double]$p.x; y = [double]$p.y } }
  $a = Get-IdleNodePoint $fromKey
  if ($a) { $out[0] = @{ x = [double]$a.x; y = [double]$a.y } }
  $b = Get-IdleNodePoint $toKey
  if ($b) { $out[$out.Count - 1] = @{ x = [double]$b.x; y = [double]$b.y } }
  return ,$out
}

function Get-IdleNodePoint([string]$key) {
  if ($script:IdleNetwork -and $script:IdleNetwork.nodes.ContainsKey($key)) {
    if ($key -match '^s([0-5])$') {
      $stNode = $script:Stations[[int]$Matches[1]]
      if ($stNode) { return @{ x = [double]$stNode.seatX; y = [double]$stNode.seatY } }
    }
    $node = $script:IdleNetwork.nodes[$key]
    return @{ x = [double]$node.x; y = [double]$node.y }
  }
  return $null
}

# v3.0: drink destinations are no longer the fixed "water" node. The whale
# picks whichever facility (water cooler / coffee machine) is cheaper to reach
# from its current node: route to the nearest safe network gateway, then one
# short final leg to facility_pos + interact_offset_native. Both endpoints stay
# live, so dragging a facility relocates the drinking spot.
function Get-IdleNearestNodeKey([double]$x, [double]$y) {
  if (-not $script:IdleNetwork) { return '' }
  $bestKey = ''
  $bestD = [double]::MaxValue
  foreach ($nk in @($script:IdleNetwork.nodes.Keys)) {
    $np = Get-IdleNodePoint ([string]$nk)
    if (-not $np) { continue }
    $dx = [double]$np.x - $x
    $dy = [double]$np.y - $y
    $d = $dx * $dx + $dy * $dy
    if ($d -lt $bestD) { $bestD = $d; $bestKey = [string]$nk }
  }
  return $bestKey
}

function Get-IdleDrinkRoute([string]$fromKey, [string]$facilityId) {
  if (-not $script:IdleNetwork) { return $null }
  $stand = Get-StandPoint $facilityId
  if (-not $stand) { return $null }
  $gateway = Get-IdleNearestNodeKey ([double]$stand.x) ([double]$stand.y)
  if (-not $gateway) { return $null }
  $base = Get-IdleRoutePoints $fromKey $gateway
  if (-not $base -or @($base).Count -lt 1) { return $null }
  $pts = @()
  foreach ($p in @($base)) { $pts += @{ x = [double]$p.x; y = [double]$p.y } }
  $last = $pts[$pts.Count - 1]
  if (([Math]::Abs([double]$last.x - [double]$stand.x) + [Math]::Abs([double]$last.y - [double]$stand.y)) -gt 0.5) {
    $pts += @{ x = [double]$stand.x; y = [double]$stand.y }
  }
  return @{ points = $pts; total = (Get-PathTotal $pts); gateway = $gateway; facilityId = $facilityId; stand = $stand }
}

function Start-IdleDrinkTrip($trip, [double]$now) {
  # v3.0: both facilities serve drinks. A session/step-seeded roll makes the
  # water cooler the habitual stop (~2/3) and the coffee machine an occasional
  # treat (~1/3); if the first choice has no valid route, fall back to the other.
  $preferred = @('water_cooler', 'coffee_machine')
  $facRoll = Get-IdleRoll ([string]$trip.sessionId) ([int]$trip.serial) ([int]$trip.step) 'drink_facility'
  $trip.step = [int]$trip.step + 1
  if ($facRoll -ge 0.64) { $preferred = @('coffee_machine', 'water_cooler') }
  $best = $null
  foreach ($fid in $preferred) {
    $plan = Get-IdleDrinkRoute ([string]$trip.node) ([string]$fid)
    if ($plan) { $best = $plan; break }
  }
  if (-not $best) { return $false }
  $trip.mode = 'walk'
  $trip.activity = 'drink_water'
  $trip.facilityId = [string]$best.facilityId
  $trip.destNode = [string]$best.gateway
  $trip.points = $best.points
  $trip.total = [double]$best.total
  $trip.startedAt = $now
  $trip.duration = [Math]::Max(90.0, ([double]$best.total / [double]$script:IdleWalkSpeed) * 1000.0)
  Write-PetLog "idle drink start visitor=$($trip.sessionId) facility=$($trip.facilityId) stand=$([int]$best.stand.x),$([int]$best.stand.y) gateway=$($best.gateway) dist=$([int]$best.total)"
  return $true
}

function Sync-IdleDrinkTrips([string]$facilityId, [double]$now) {
  if (-not $script:IdleTrips) { return }
  foreach ($tripKey in @($script:IdleTrips.Keys)) {
    $trip = $script:IdleTrips[$tripKey]
    if (-not $trip -or [string]$trip.facilityId -ne $facilityId -or [string]$trip.activity -ne 'drink_water') { continue }
    if ($trip.mode -eq 'walk') {
      $plan = Get-IdleDrinkRoute ([string]$trip.node) $facilityId
      if (-not $plan) { continue }
      $trip.points = $plan.points
      $trip.total = [double]$plan.total
      $trip.destNode = [string]$plan.gateway
      $trip.startedAt = $now
      $trip.duration = [Math]::Max(90.0, ([double]$trip.total / [double]$script:IdleWalkSpeed) * 1000.0)
      Write-PetLog "idle drink retargeted visitor=$($trip.sessionId) facility=$facilityId"
    } elseif ($trip.mode -eq 'stay') {
      $stand = Get-StandPoint $facilityId
      if (-not $stand) { continue }
      $trip.stayAt = $stand
      if ($trip.points -and @($trip.points).Count -ge 1) { $trip.points[$trip.points.Count - 1] = $stand }
      Write-PetLog "idle drink spot moved visitor=$($trip.sessionId) facility=$facilityId"
    }
  }
}

function Join-IdleSegments($first, $second, [bool]$skipFirst = $false) {
  $out = @()
  foreach ($pt in @($first)) { if ($pt) { $out += $pt } }
  $startAt = if ($skipFirst) { 1 } else { 0 }
  if ($second) {
    $arr = @($second)
    for ($j = $startAt; $j -lt $arr.Count; $j++) { if ($arr[$j]) { $out += $arr[$j] } }
  }
  return ,$out
}

function Select-IdleActivity($trip) {
  $persona = $script:IdlePersonas[[string]$trip.personality]
  $activityKeys = @('wander', 'drink_water', 'nap_lounge', 'chat')
  $last = [string]$trip.lastActivity
  $energyNow = if ($trip.ContainsKey('energy') -and $null -ne $trip.energy) { [double]$trip.energy } else { 0.7 }
  $thirstNow = if ($trip.ContainsKey('thirst') -and $null -ne $trip.thirst) { [double]$trip.thirst } else { 0.4 }
  $eligible = @()
  $total = 0.0
  foreach ($activityKey in $activityKeys) {
    # No immediate repeat of drinking or napping; wandering may continue to
    # another scenic node. Weights are renormalised over the eligible choices.
    if ($activityKey -ne 'wander' -and $activityKey -eq $last) { continue }
    # Personality sets the baseline appetite; the whale's current energy and
    # thirst bend it: tired whales nap more, thirsty ones drink more, and
    # well-rested, not-too-thirsty whales wander/chat more.
    $drive = switch ($activityKey) {
      'wander' { 0.78 + 0.72 * $energyNow }
      'drink_water' { 0.35 + 1.80 * $thirstNow }
      'nap_lounge' { 0.25 + 2.00 * (1.0 - $energyNow) }
      'chat' { 0.45 + 0.80 * $energyNow + 0.35 * (1.0 - $thirstNow) }
      default { 1.0 }
    }
    $weight = [double]$persona.weights[$activityKey] * [double]$drive
    if ($weight -gt 0.0) { $eligible += $activityKey; $eligible += $weight; $total += $weight }
  }
  $roll = Get-IdleRoll ([string]$trip.sessionId) ([int]$trip.serial) ([int]$trip.step) 'activity'
  $trip.step = [int]$trip.step + 1
  $acc = 0.0
  for ($j = 0; $j -lt $eligible.Count; $j += 2) {
    $acc += [double]$eligible[$j + 1]
    if ($roll -lt ($acc / $total) -or $j -ge ($eligible.Count - 2)) { return [string]$eligible[$j] }
  }
  return [string]$eligible[0]
}

function Get-IdleWanderNode($trip) {
  $loopKeys = @($script:IdleNetwork.loopKeys)
  if ($loopKeys.Count -eq 0) { return $null }
  $roll = Get-IdleRoll ([string]$trip.sessionId) ([int]$trip.serial) ([int]$trip.step) 'wander_node'
  $idx = [int]([Math]::Floor($roll * $loopKeys.Count)) % $loopKeys.Count
  $nodeKey = [string]$loopKeys[$idx]
  if ($nodeKey -eq [string]$trip.node) {
    $idx = ($idx + 1) % $loopKeys.Count
    $nodeKey = [string]$loopKeys[$idx]
  }
  $trip.step = [int]$trip.step + 1
  return $nodeKey
}

function Set-IdleWalkTo($trip, [string]$destKey, [string]$activity, [double]$now) {
  $routePoints = Get-IdleRoutePoints ([string]$trip.node) $destKey
  if (-not $routePoints -or @($routePoints).Count -lt 1) { return $false }
  $routeTotal = Get-PathTotal $routePoints
  $speed = if ($activity -eq 'leave') { [double]$script:IdleLeaveSpeed } else { [double]$script:IdleWalkSpeed }
  $trip.mode = if ($activity -eq 'leave') { 'leave' } else { 'walk' }
  $trip.activity = $activity
  $trip.destNode = $destKey
  $trip.points = $routePoints
  $trip.total = $routeTotal
  $trip.startedAt = $now
  $trip.duration = [Math]::Max(90.0, ($routeTotal / $speed) * 1000.0)
  return $true
}

function Update-IdleNeeds($trip, [double]$now) {
  if (-not $trip.ContainsKey('energy')) { $trip.energy = 0.7 }
  if (-not $trip.ContainsKey('thirst')) { $trip.thirst = 0.4 }
  if (-not $trip.ContainsKey('needsAt')) { $trip.needsAt = $now; return }
  $elapsedMs = [Math]::Max(0.0, $now - [double]$trip.needsAt)
  if ($elapsedMs -le 0.0) { return }
  $dtSec = $elapsedMs / 1000.0
  $trip.needsAt = $now
  $trip.energy = [Math]::Max(0.0, [Math]::Min(1.0, [double]$trip.energy - $dtSec * 0.0065))
  $trip.thirst = [Math]::Max(0.0, [Math]::Min(1.0, [double]$trip.thirst + $dtSec * 0.0075))
}

function Complete-IdleActivity($trip) {
  $activity = [string]$trip.activity
  if ($activity -eq 'drink_water') {
    $trip.thirst = [Math]::Max(0.05, [double]$trip.thirst * 0.18)
    $trip.energy = [Math]::Min(1.0, [double]$trip.energy + 0.04)
  } elseif ($activity -eq 'nap_lounge') {
    $trip.energy = [Math]::Min(1.0, [double]$trip.energy + 0.58)
    $trip.thirst = [Math]::Min(1.0, [double]$trip.thirst + 0.06)
  } elseif ($activity -eq 'chat') {
    $trip.energy = [Math]::Max(0.0, [double]$trip.energy - 0.02)
  }
}

function Enter-IdleStay($trip, [string]$activity, [double]$now) {
  Update-IdleNeeds $trip $now
  $trip.stayStartAt = $now
  if ($activity -eq 'chat') {
    $trip.mode = 'stay'
    $trip.stayAnim = 'walk_idle'
    $trip.stayLabel = '闲聊中'
    $trip.stayAt = $trip.points[$trip.points.Count - 1]
    $chatScript = @($script:IdleChatScripts[([int]$trip.chatScriptIndex % $script:IdleChatScripts.Count)])
  $trip.chatLineCount = $chatScript.Count
  $trip.lastChatScript = [int]$trip.chatScriptIndex
  $trip.chatStartAt = $now
    $trip.chatLineIdx = -1
    $trip.stayUntil = $now + [double]$trip.chatLineCount * [double]$script:IdleChatLineMs
    Write-PetLog "idle chat start visitor=$($trip.sessionId) targetSeat=$($trip.chatTargetSeat) script=$($trip.chatScriptIndex) nowMs=$([int]$now)"
    return
  }
  $persona = $script:IdlePersonas[[string]$trip.personality]
  $roll = Get-IdleRoll ([string]$trip.sessionId) ([int]$trip.serial) ([int]$trip.step) ('stay_' + $activity)
  $trip.step = [int]$trip.step + 1
  if ($activity -eq 'drink_water') {
    $trip.mode = 'stay'
    $trip.stayAnim = 'drink_water'
    $drinkLabel = '接水中'
    $drinkDef = $null
    if ([string]$trip.facilityId -and $script:PropDefs.Contains([string]$trip.facilityId)) { $drinkDef = $script:PropDefs[[string]$trip.facilityId] }
    if ($drinkDef -and $drinkDef.drinkLabel) { $drinkLabel = [string]$drinkDef.drinkLabel }
    $trip.stayLabel = $drinkLabel
    $stayMin = [double]$persona.drinkMsMin
    $stayMax = [double]$persona.drinkMsMax
  } else {
    $trip.mode = 'stay'
    $trip.stayAnim = 'nap_lounge'
    $trip.stayLabel = '打盹中'
    $stayMin = [double]$persona.napMsMin
    $stayMax = [double]$persona.napMsMax
  }
  $trip.stayAt = $trip.points[$trip.points.Count - 1]
  $trip.stayUntil = $now + $stayMin + $roll * ($stayMax - $stayMin)
  Write-PetLog "idle stay activity=$activity visitor=$($trip.sessionId) nowMs=$([int]$now) untilMs=$([int]$trip.stayUntil)"
}

function Start-IdleNextDecision($trip, [double]$now) {
  $net = $script:IdleNetwork
  if (-not $net) { return $false }
  Update-IdleNeeds $trip $now
  if (($now - [double]$trip.tripStartAt) -ge [double]$trip.budgetMs) {
    Write-PetLog "idle budget spent -> heading out seat=$($trip.sessionId) personality=$($trip.personality) elapsedMs=$([int]($now - [double]$trip.tripStartAt)) nowMs=$([int]$now)"
    return (Set-IdleWalkTo $trip ([string]$net.doorKey) 'leave' $now)
  }
  $activity = Select-IdleActivity $trip
  $destKey = $null
  if ($activity -eq 'wander') {
    $destKey = Get-IdleWanderNode $trip
  } elseif ($activity -eq 'drink_water') {
    # v3.0: choose the nearer draggable facility and follow its live stand point.
    if (Start-IdleDrinkTrip $trip $now) {
      $trip.lastActivity = 'drink_water'
      return $true
    }
    $activity = 'wander'
    $destKey = Get-IdleWanderNode $trip
  } elseif ($activity -eq 'chat') {
    # Visit another whale that is currently working at its desk. If nobody is
    # working (or the target just left), fall back to a scenic stroll.
    $targets = @()
    $busyTargets = @{}
    foreach ($otherTrip in @($script:IdleTrips.Values)) {
      if (-not $otherTrip -or $otherTrip.sessionId -eq $trip.sessionId) { continue }
      if ($otherTrip.activity -eq 'chat' -and ($otherTrip.mode -eq 'walk' -or $otherTrip.mode -eq 'stay')) {
        $busyTargets[[int]$otherTrip.chatTargetSeat] = $true
      }
    }
    for ($seatIdx = 0; $seatIdx -lt 6; $seatIdx++) {
      if ($seatIdx -eq [int]$trip.seatIndex) { continue }
      if ($busyTargets.ContainsKey($seatIdx)) { continue }
      $targetSeat = $script:Seats[$seatIdx]
      if (-not $targetSeat -or $targetSeat.phase -ne 'at') { continue }
      if ([string]$targetSeat.id -eq [string]$trip.sessionId) { continue }
      $targetItem = $script:SessionById[[string]$targetSeat.id]
      if (-not $targetItem) { continue }
      if (-not (Test-WorkingState ([string]$targetItem.state))) { continue }
      $targets += $seatIdx
    }
    if ($targets.Count -gt 0) {
      $targetRoll = Get-IdleRoll ([string]$trip.sessionId) ([int]$trip.serial) ([int]$trip.step) 'chat_target'
      $trip.step = [int]$trip.step + 1
      $targetSeatIdx = [int]$targets[[int]([Math]::Floor($targetRoll * $targets.Count)) % $targets.Count]
      $scriptRoll = Get-IdleRoll ([string]$trip.sessionId) ([int]$trip.serial) ([int]$trip.step) 'chat_script'
      $trip.step = [int]$trip.step + 1
      $trip.chatTargetSeat = $targetSeatIdx
    $chosenScript = [int]([Math]::Floor($scriptRoll * $script:IdleChatScripts.Count)) % $script:IdleChatScripts.Count
    if ($script:IdleChatScripts.Count -gt 1 -and $trip.ContainsKey('lastChatScript') -and [int]$trip.lastChatScript -eq $chosenScript) {
      # Prefer a different dialogue group next time this whale stops to chat.
      $chosenScript = ($chosenScript + 1) % $script:IdleChatScripts.Count
    }
    $trip.chatScriptIndex = $chosenScript
      $destKey = "visit$targetSeatIdx"
    } else {
      $activity = 'wander'
      $destKey = Get-IdleWanderNode $trip
    }
  } else {
    $napKeys = @($net.napKeys)
    $roll = Get-IdleRoll ([string]$trip.sessionId) ([int]$trip.serial) ([int]$trip.step) 'nap_node'
    $trip.step = [int]$trip.step + 1
    $nidx = [int]([Math]::Floor($roll * $napKeys.Count)) % $napKeys.Count
    $destKey = [string]$napKeys[$nidx]
    if ($destKey -eq [string]$trip.node) {
      $nidx = ($nidx + 1) % $napKeys.Count
      $destKey = [string]$napKeys[$nidx]
    }
  }
  if (-not $destKey) { return $false }
  if (Set-IdleWalkTo $trip $destKey $activity $now) {
    $trip.lastActivity = $activity
    if ($activity -eq 'chat') {
      Write-PetLog "idle chat target seat=$($trip.chatTargetSeat) visitor=$($trip.sessionId) script=$($trip.chatScriptIndex)"
    }
    return $true
  }
  return $false
}

function Get-IdleTripCurrentPos([int]$i, [double]$now) {
  $trip = $script:IdleTrips[$i]
  if (-not $trip) { return $null }
  if ($trip.mode -eq 'stay' -or $trip.mode -eq 'wake' -or $trip.mode -eq 'look') { return $trip.stayAt }
  if (-not $trip.points -or @($trip.points).Count -lt 1) { return $null }
  $total = [double]$trip.total
  $elapsed = [Math]::Max(0.0, $now - [double]$trip.startedAt)
  $duration = [double]$trip.duration
  $p = if ($duration -gt 0) { [Math]::Min(1.0, $elapsed / $duration) } else { 1.0 }
  return (Get-PointAlong $trip.points $total $p)
}

function Start-IdleTrip([int]$i, $seat, [double]$now) {
  if (-not $script:IdleNetwork) { return $false }
  $sid = [string]$seat.id
  $personality = Get-IdlePersonality $sid
  $persona = $script:IdlePersonas[$personality]
  if (-not $persona) { return $false }
  $serial = 0
  if ($script:IdleTripSerials.ContainsKey($sid)) { $serial = [int]$script:IdleTripSerials[$sid] }
  $serial++
  $script:IdleTripSerials[$sid] = $serial
  $roll = Get-IdleRoll $sid $serial 0 'budget'
  $budgetMin = [double]$persona.budgetMinMs
  $budget = $budgetMin + $roll * ([double]$persona.budgetMaxMs - $budgetMin)
  $energyStart = 0.55 + (Get-IdleRoll $sid $serial 0 'energy') * 0.35
  $thirstStart = 0.22 + (Get-IdleRoll $sid $serial 0 'thirst') * 0.36
  $trip = @{
    sessionId = $sid; personality = $personality; serial = $serial; step = 0
    seatIndex = $i; chatTargetSeat = -1; chatScriptIndex = 0; chatLineCount = 0; chatStartAt = 0.0; lastChatScript = -1
    energy = $energyStart; thirst = $thirstStart; needsAt = $now; stayStartAt = 0.0
    tripStartAt = $now; startedAt = $now; budgetMs = $budget
    node = ("s$i"); destNode = ''; activity = ''; lastActivity = ''; facilityId = ''
    points = @(); total = 0.0; duration = 1.0
    mode = 'idle'; stayAnim = ''; stayLabel = ''; stayAt = $null; stayUntil = 0.0
  }
  if (-not (Start-IdleNextDecision $trip $now)) { return $false }
  $script:IdleTrips[$i] = $trip
  $seat.phase = 'away'
  Write-PetLog "idle trip start seat=$i id=$sid personality=$personality serial=$serial budgetMs=$([int]$budget)"
  return $true
}

function Start-IdleReturn([int]$i, $seat, [double]$now) {
  $trip = $script:IdleTrips[$i]
  if (-not $trip) { return }
  if ($trip.mode -eq 'return') { return }
  Hide-IdleChatBubble $i
  Hide-IdleEmote $i
  $goal = "s$i"
  $points = $trip.points
  $total = [double]$trip.total
  $elapsed = [Math]::Max(0.0, $now - [double]$trip.startedAt)
  $duration = [double]$trip.duration
  $p = if ($duration -gt 0) { [Math]::Min(1.0, $elapsed / $duration) } else { 1.0 }
  $dist = $p * $total
  if ($trip.mode -eq 'stay' -or $trip.mode -eq 'wake' -or $trip.mode -eq 'look') { $dist = $total }
  $startNode = [string]$trip.node
  $destNode = [string]$trip.destNode
  $candidates = @()
  $routeA = Get-IdleRoutePoints $startNode $goal
  if ($routeA -and @($routeA).Count -ge 1) {
    # Back along the current leg to its start node, then the shortest network
    # route home. This also covers an interrupted 'leave' leg.
    $segA = Get-RouteForwardSegment $points $total 0.0 $dist
    $revA = @()
    if ($segA) { $arrA = @($segA); for ($k = $arrA.Count - 1; $k -ge 0; $k--) { $revA += $arrA[$k] } }
    $fullA = Join-IdleSegments $revA $routeA $true
    $candidates += @{ pts = $fullA; len = (Get-PathTotal $fullA) }
  }
  $routeB = Get-IdleRoutePoints $destNode $goal
  if ($routeB -and @($routeB).Count -ge 1) {
    # Or finish the current leg to its destination node, then network home.
    $segB = Get-RouteForwardSegment $points $total $dist $total
    $fullB = Join-IdleSegments $segB $routeB $true
    $candidates += @{ pts = $fullB; len = (Get-PathTotal $fullB) }
  }
  if ($candidates.Count -eq 0) { return }
  $best = $candidates[0]
  foreach ($cand in $candidates) { if ([double]$cand.len -lt [double]$best.len) { $best = $cand } }
  $back = $best.pts
  if (-not $back -or @($back).Count -lt 2) {
    $curPos = Get-IdleTripCurrentPos $i $now
    $seatPoint = Get-IdleNodePoint $goal
    if (-not $curPos -or -not $seatPoint) { return }
    $back = @($curPos, $seatPoint)
  }
  $trip.mode = 'return'
  $trip.activity = 'return'
  $trip.points = $back
  $trip.total = Get-PathTotal $back
  $trip.startedAt = $now
  $trip.duration = [Math]::Max(150.0, ([double]$trip.total / $script:IdleReturnSpeed) * 1000.0)
  $seat.phase = 'return'
}

function Hide-IdleChatBubble([int]$i) {
  try {
    if ($script:ChatBubbles -and $script:ChatBubbles.Count -gt $i -and $script:ChatBubbles[$i]) {
      $script:ChatBubbles[$i].Visibility = [System.Windows.Visibility]::Collapsed
    }
    if ($script:ChatEmoteImgs -and $script:ChatEmoteImgs.Count -gt $i -and $script:ChatEmoteImgs[$i]) {
      $script:ChatEmoteImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
    }
  } catch { }
}

function Update-IdleChatBubble([int]$i, $trip, [double]$now) {
  if (-not $script:ChatBubbles -or $script:ChatBubbles.Count -le $i) { return }
  $bubble = $script:ChatBubbles[$i]
  $chatText = $script:ChatTexts[$i]
  if (-not $bubble -or -not $chatText) { return }
  $chatScript = @($script:IdleChatScripts[([int]$trip.chatScriptIndex % $script:IdleChatScripts.Count)])
  $lineIdx = [int]([Math]::Floor(($now - [double]$trip.chatStartAt) / [double]$script:IdleChatLineMs))
  if ($lineIdx -lt 0) { $lineIdx = 0 }
  if ($lineIdx -ge $chatScript.Count) { $lineIdx = $chatScript.Count - 1 }
  $line = $chatScript[$lineIdx]
  $lineText = [string]$line.text
  if ([string]$chatText.Text -ne $lineText) { $chatText.Text = $lineText }
  $bubble.Visibility = [System.Windows.Visibility]::Visible
  $targetIdx = [int]$trip.chatTargetSeat
  $targetStation = $script:Stations[$targetIdx]
  # A tiny transparent-pixel reaction sticker (v2.2 effects extra sheet) rides
  # beside the current speaker: question / ellipsis / angry vein / sweat drop / heart.
  if ($script:ChatEmoteImgs -and $script:ChatEmoteImgs.Count -gt $i -and $script:ChatEmoteImgs[$i] -and $script:EffectExtraFrames) {
    $chatEmote = $script:ChatEmoteImgs[$i]
    $emoteName = if ($line.ContainsKey('emote')) { [string]$line.emote } else { 'ellipsis' }
    if ($script:EffectExtraFrames.ContainsKey($emoteName)) {
      $chatEmote.Source = $script:EffectExtraFrames[$emoteName]
      $chatEmote.Visibility = [System.Windows.Visibility]::Visible
      $emX = if ([string]$line.who -eq 'target') { [double]$targetStation.seatX + 42.0 } else { [double]$trip.stayAt.x + 26.0 }
      $emY = if ([string]$line.who -eq 'target') { [double]$targetStation.seatY - 108.0 } else { [double]$trip.stayAt.y - 54.0 }
      [System.Windows.Controls.Canvas]::SetLeft($chatEmote, (($emX - [double]$script:CropX) * [double]$script:S) - 7.0)
      [System.Windows.Controls.Canvas]::SetTop($chatEmote, (($emY - [double]$script:CropY) * [double]$script:S) - 7.0)
    } else {
      $chatEmote.Visibility = [System.Windows.Visibility]::Collapsed
    }
  }
  if ([string]$line.who -eq 'target') {
    $anchorX = [double]$targetStation.seatX
    $anchorY = [double]$targetStation.seatY - 142.0
  } else {
    $anchorX = [double]$trip.stayAt.x
    $anchorY = [double]$trip.stayAt.y - 68.0
  }
  # If several visitors are chatting at once, stagger their bubbles upward
  # by seat order so they do not print on top of each other.
  $stackCount = 0
  foreach ($otherTrip in @($script:IdleTrips.Values)) {
    if (-not $otherTrip -or $otherTrip.sessionId -eq $trip.sessionId) { continue }
    if ($otherTrip.mode -eq 'stay' -and $otherTrip.activity -eq 'chat' -and [int]$otherTrip.seatIndex -lt $i) { $stackCount++ }
  }
  $anchorY -= $stackCount * 118.0
  $bw = [double]$bubble.Width
  try { $bubble.Measure((New-Object System.Windows.Size($bw, 1000.0))) } catch { }
  $bh = if ($bubble.DesiredSize.Height -gt 0) { [double]$bubble.DesiredSize.Height } else { 22.0 }
  $left = (($anchorX - [double]$script:CropX) * [double]$script:S) - $bw / 2.0
  $maxLeft = [double]$script:W - $bw - 4.0
  if ($left -lt 4.0) { $left = 4.0 }
  if ($left -gt $maxLeft) { $left = $maxLeft }
  $top = (($anchorY - [double]$script:CropY) * [double]$script:S) - $bh
  $maxTop = [double]$script:H - $bh - 4.0
  if ($top -lt 4.0) { $top = 4.0 }
  if ($top -gt $maxTop) { $top = $maxTop }
  [System.Windows.Controls.Canvas]::SetLeft($bubble, $left)
  [System.Windows.Controls.Canvas]::SetTop($bubble, $top)
}

function Test-IdleChatTargetSpeaking([int]$seatIdx, [double]$now) {
  foreach ($trip in $script:IdleTrips.Values) {
    if (-not $trip -or $trip.mode -ne 'stay' -or $trip.activity -ne 'chat') { continue }
    if ([int]$trip.chatTargetSeat -ne $seatIdx) { continue }
    if ($now -ge [double]$trip.stayUntil) { continue }
    $chatScript = @($script:IdleChatScripts[([int]$trip.chatScriptIndex % $script:IdleChatScripts.Count)])
    $lineIdx = [int]([Math]::Floor(($now - [double]$trip.chatStartAt) / [double]$script:IdleChatLineMs))
    if ($lineIdx -lt 0) { $lineIdx = 0 }
    if ($lineIdx -ge $chatScript.Count) { $lineIdx = $chatScript.Count - 1 }
    if ([string]$chatScript[$lineIdx].who -eq 'target') { return $true }
  }
  return $false
}

function Update-IdleTrip([int]$i, $seat, [double]$now) {
  $trip = $script:IdleTrips[$i]
  if (-not $trip) { return }
  $item = $script:SessionById[$seat.id]
  $title = if ($item -and $item.title) { [string]$item.title } else { '未命名会话' }
  $guard = 0
  while ($guard -lt 8) {
    $guard++
    if ($trip.mode -eq 'return') {
      $elapsed = [Math]::Max(0.0, $now - [double]$trip.startedAt)
      $p = if ([double]$trip.duration -gt 0) { [Math]::Min(1.0, $elapsed / [double]$trip.duration) } else { 1.0 }
      if ($p -ge 1.0) {
        $script:IdleTrips.Remove($i)
        $seat.phase = 'at'
        $script:Seats[$i].phase = 'at'
        return
      }
      $pos = Get-PointAlong $trip.points ([double]$trip.total) $p
      $flip = Test-MovesLeft $trip.points ([double]$trip.total) $p
      Render-IdleWhale $i 'walk_idle' $now $pos $flip "回工位 · $title"
      return
    }
    if ($trip.mode -eq 'look') {
      if ($now -ge [double]$trip.lookUntil) {
        if (-not (Start-IdleNextDecision $trip $now)) {
          [void](Set-IdleWalkTo $trip ([string]$script:IdleNetwork.doorKey) 'leave' $now)
        }
        continue
      }
      Render-IdleWhale $i 'curious_look' $now $trip.stayAt $false "东张西望 · $title"
      return
    }
    if ($trip.mode -eq 'wake') {
      $wakeElapsed = [Math]::Max(0.0, $now - [double]$trip.wakeStartedAt)
      if ($wakeElapsed -ge [double]$script:IdleWakeMs) {
        if (-not (Start-IdleNextDecision $trip $now)) {
          [void](Set-IdleWalkTo $trip ([string]$script:IdleNetwork.doorKey) 'leave' $now)
        }
        continue
      }
      $wakeIdx = [int][Math]::Floor($wakeElapsed / ([double]$script:IdleWakeMs / 4.0))
      if ($wakeIdx -gt 3) { $wakeIdx = 3 }
      Render-IdleWhale $i 'wake_stretch' $now $trip.stayAt $false "伸个懒腰 · $title" $wakeIdx
      return
    }
    if ($trip.mode -eq 'stay') {
      if ($now -ge [double]$trip.stayUntil) {
        Hide-IdleEmote $i
        Complete-IdleActivity $trip
        if ($trip.activity -eq 'chat') {
          Hide-IdleChatBubble $i
          Write-PetLog "idle chat finished visitor=$($trip.sessionId)"
        }
        if ($trip.activity -eq 'nap_lounge') {
          # One-shot 800ms wake stretch from the v2.2 idle-expansion sheet.
          $trip.mode = 'wake'
          $trip.wakeStartedAt = [double]$trip.stayUntil
          continue
        }
        if (-not (Start-IdleNextDecision $trip $now)) {
          [void](Set-IdleWalkTo $trip ([string]$script:IdleNetwork.doorKey) 'leave' $now)
        }
        continue
      }
      if ($trip.activity -eq 'chat') {
        # The coworker may have left their desk or started working on a new
        # task; stop chatting early if the listener is no longer there/working.
        $targetIdx = [int]$trip.chatTargetSeat
        $targetSeat = if ($targetIdx -ge 0 -and $targetIdx -lt 6) { $script:Seats[$targetIdx] } else { $null }
        $targetItem = if ($targetSeat) { $script:SessionById[[string]$targetSeat.id] } else { $null }
        $stillListening = ($targetSeat -and $targetSeat.phase -eq 'at' -and $targetItem -and (Test-WorkingState ([string]$targetItem.state)))
        if (-not $stillListening) {
          Hide-IdleChatBubble $i
          if (-not (Start-IdleNextDecision $trip $now)) {
            [void](Set-IdleWalkTo $trip ([string]$script:IdleNetwork.doorKey) 'leave' $now)
          }
          continue
        }
        Update-IdleChatBubble $i $trip $now
        $targetStation = $script:Stations[$targetIdx]
        $chatFlip = ([double]$targetStation.seatX -lt [double]$trip.stayAt.x)
        $chatScript = @($script:IdleChatScripts[([int]$trip.chatScriptIndex % $script:IdleChatScripts.Count)])
        $chatLineIdx = [int]([Math]::Floor(($now - [double]$trip.chatStartAt) / [double]$script:IdleChatLineMs))
        if ($chatLineIdx -lt 0) { $chatLineIdx = 0 }
        if ($chatLineIdx -ge $chatScript.Count) { $chatLineIdx = $chatScript.Count - 1 }
        $visitorAnim = if ([string]$chatScript[$chatLineIdx].who -eq 'visitor') { 'chat_talk' } else { 'chat_listen' }
        Render-IdleWhale $i $visitorAnim $now $trip.stayAt $chatFlip "$($trip.stayLabel) · $title"
        return
      }
      if ($trip.activity -eq 'drink_water') {
        Update-IdleEmote $i $trip $now '咕噜咕噜' $false
        Render-IdleWhale $i ([string]$trip.stayAnim) $now $trip.stayAt $false "$($trip.stayLabel) · $title"
        return
      }
      # nap_lounge sprite frames already include their own zZ; do not overlay
      # another Zzz text here. The wake stretch starts once stayUntil elapses.
      Render-IdleWhale $i ([string]$trip.stayAnim) $now $trip.stayAt $false "$($trip.stayLabel) · $title"
      return
    }
    if ($trip.mode -eq 'walk' -or $trip.mode -eq 'leave') {
      $elapsed = [Math]::Max(0.0, $now - [double]$trip.startedAt)
      $p = if ([double]$trip.duration -gt 0) { [Math]::Min(1.0, $elapsed / [double]$trip.duration) } else { 1.0 }
      if ($p -ge 1.0) {
        $arrivedActivity = [string]$trip.activity
        $trip.node = [string]$trip.destNode
        if ($trip.mode -eq 'leave') {
          Write-PetLog "idle whale left office seat=$i id=$($seat.id) personality=$($trip.personality) nowMs=$([int]$now)"
          $script:IdleTrips.Remove($i)
          $script:Seats[$i] = $null
          Hide-Seat $i
          return
        }
        if ($arrivedActivity -eq 'drink_water' -or $arrivedActivity -eq 'nap_lounge' -or $arrivedActivity -eq 'chat') {
          Enter-IdleStay $trip $arrivedActivity $now
          continue
        }
        if ($arrivedActivity -eq 'wander') {
          # Pause at the new scenic spot to look around before the next thought.
          $lookRoll = Get-IdleRoll ([string]$trip.sessionId) ([int]$trip.serial) ([int]$trip.step) 'look'
          $trip.step = [int]$trip.step + 1
          $trip.mode = 'look'
          $trip.stayAt = $trip.points[$trip.points.Count - 1]
          $trip.lookUntil = $now + 700.0 + $lookRoll * 900.0
          continue
        }
        $script:IdleTrips.Remove($i)
        $script:Seats[$i] = $null
        Hide-Seat $i
        return
      }
      $pos = Get-PointAlong $trip.points ([double]$trip.total) $p
      $flip = Test-MovesLeft $trip.points ([double]$trip.total) $p
      if ($trip.mode -eq 'leave') {
        # Stay fully visible until the whale is right at the doorway, then
        # fade over the last 34 native px instead of vanishing mid-office.
        $remainingPx = [double]$trip.total * (1.0 - $p)
        $opacity = if ($remainingPx -le 34.0) { [Math]::Max(0.0, $remainingPx / 34.0) } else { 1.0 }
        Render-SneakOutAt $i $now $pos $flip "悄悄溜走中 · $title" $opacity
        return
      }
      $walkLabel = if ($trip.activity -eq 'drink_water') {
        $walkDef = $null
        if ([string]$trip.facilityId -and $script:PropDefs.Contains([string]$trip.facilityId)) { $walkDef = $script:PropDefs[[string]$trip.facilityId] }
        if ($walkDef -and $walkDef.walkLabel) { [string]$walkDef.walkLabel } else { '去接水中' }
      } elseif ($trip.activity -eq 'nap_lounge') { '去找地方打盹' } elseif ($trip.activity -eq 'chat') { '去找人聊天' } else { '闲逛中' }
      Render-IdleWhale $i 'walk_idle' $now $pos $flip "$walkLabel · $title"
      return
    }
    return
  }
}

function Update-IdleLeave([int]$i, $seat, [double]$now) {
  # Evicted while out on an idle excursion: recall off-screen instead of
  # cutting across other desks; release the reserved desk immediately.
  Hide-IdleChatBubble $i
  $script:IdleTrips.Remove($i)
  $script:Seats[$i] = $null
  Hide-Seat $i
}

function Test-WorkingState([string]$st) {
  return ($st -eq 'running' -or $st -eq 'approval' -or $st -eq 'question' -or $st -eq 'waiting')
}

function Update-QueueBadge {
  if (-not $script:QueueBadge) { return }
  $seatedSet = @{}
  foreach ($s in $script:Seats) { if ($s) { $seatedSet[[string]$s.id] = $true } }
  $waitingWorking = 0
  foreach ($id in $script:ActiveIds) {
    $sid = [string]$id
    if ($seatedSet.ContainsKey($sid)) { continue }
    $it = $script:SessionById[$sid]
    if ($it -and (Test-WorkingState ([string]$it.state))) { $waitingWorking++ }
  }
  $show = $false
  if ($waitingWorking -gt 0) {
    $show = $true
    foreach ($s in $script:Seats) {
      if (-not $s -or $s.phase -ne 'at') { $show = $false; break }
      $it = $script:SessionById[$s.id]
      if (-not $it -or -not (Test-WorkingState ([string]$it.state))) { $show = $false; break }
    }
  }
  if ($show) {
    $script:QueueBadgeText.Text = "+$waitingWorking"
    $script:QueueBadge.Visibility = [System.Windows.Visibility]::Visible
  } else {
    $script:QueueBadge.Visibility = [System.Windows.Visibility]::Collapsed
  }
}

function Update-AmbientLife([double]$now) {
  try {
    if ($script:AmbientBubbleImg -and $script:AmbientFrames -and $script:AmbientFrames.ContainsKey('cooler_bubble')) {
      $cf = @($script:AmbientFrames['cooler_bubble'])
      $ci = [int]([Math]::Floor($now / 550.0)) % $cf.Count
      $script:AmbientBubbleImg.Source = $cf[$ci]
      $cx = 1088.0
      $cy = 392.0
      # v3.0: the cooler is a draggable prop now, so its bubbles float from
      # wherever the water cooler currently stands.
      $waterPos = $script:PropState['water_cooler']
      # v3.2 high-res water cooler: sprite is 68x126 pivot(34,114); bottle/spout
      # is near local (32..44, 42..70) -> keep the bubble over the cooler body
      # (was +10,-80 which rendered beside/outside the new sprite silhouette).
      if ($waterPos) {
        $cx = [double]$waterPos.x - 2.0
        $cy = [double]$waterPos.y - 68.0
        # Bubble must draw in front of the cooler, not behind the sprite.
        [System.Windows.Controls.Panel]::SetZIndex($script:AmbientBubbleImg, [int][Math]::Round([double]$waterPos.y) + 1)
      }
      $cy = $cy + [Math]::Sin($now / 780.0) * 5.0
      [System.Windows.Controls.Canvas]::SetLeft($script:AmbientBubbleImg, (($cx - [double]$script:CropX) * [double]$script:S) - 7.0)
      [System.Windows.Controls.Canvas]::SetTop($script:AmbientBubbleImg, (($cy - [double]$script:CropY) * [double]$script:S) - 7.0)
      $script:AmbientBubbleImg.Opacity = 0.78
    }
    if ($script:AmbientDustImgs -and $script:AmbientFrames -and $script:AmbientFrames.ContainsKey('dust')) {
      $df = @($script:AmbientFrames['dust'])
      $bases = @(@{ x = 560.0; y = 318.0 }, @{ x = 760.0; y = 398.0 }, @{ x = 890.0; y = 505.0 })
      for ($dq = 0; $dq -lt $script:AmbientDustImgs.Count; $dq++) {
        $dimg = $script:AmbientDustImgs[$dq]
        if (-not $dimg) { continue }
        $dimg.Source = $df[[int]([Math]::Floor(($now / 650.0) + $dq)) % $df.Count]
        $dpx = [double]$bases[$dq].x + [Math]::Sin($now / 5200.0 + $dq * 1.9) * 20.0
        $dpy = [double]$bases[$dq].y + [Math]::Cos($now / 4100.0 + $dq * 1.3) * 12.0 - (($now / 9000.0 + $dq * 0.3) % 1.0) * 14.0
        [System.Windows.Controls.Canvas]::SetLeft($dimg, (($dpx - [double]$script:CropX) * [double]$script:S) - 5.5)
        [System.Windows.Controls.Canvas]::SetTop($dimg, (($dpy - [double]$script:CropY) * [double]$script:S) - 5.5)
        $dimg.Opacity = 0.28 + 0.25 * [Math]::Abs([Math]::Sin($now / 2600.0 + $dq))
      }
    }
  } catch { }
}

function Update-Simulation {
  param([double]$NowOverride = -1.0)
  $now = if ($NowOverride -ge 0.0) { $NowOverride } else { $script:Watch.Elapsed.TotalMilliseconds + $script:ClockOffsetMs }
  if (-not $script:StateLoaded) { return }
  $dt = $now - $script:LastTickMs
  $script:LastTickMs = $now
  if ($dt -lt 0) { $dt = 0.0 }
  if ($dt -gt 200.0) { $dt = 200.0 }

  $wasHydratedBefore = $script:Hydrated
  $stateMap = @{}
  foreach ($sess in $script:Sessions) { $stateMap[[string]$sess.id] = [string]$sess.state }
  $script:Seats = Reconcile-Seats $script:Seats $script:ActiveIds $script:Hydrated $now $stateMap
  $script:SubBootstrapTick = -not $wasHydratedBefore
  $script:Hydrated = $true
  Update-QueueBadge
  Update-AmbientLife $now
  $activeSetNow = @{}
  foreach ($aid in $script:ActiveIds) { $activeSetNow[[string]$aid] = $true }

  for ($i = 0; $i -lt 6; $i++) {
    $seat = $script:Seats[$i]
    if (-not $seat) { Hide-Seat $i; continue }
    $phase = $seat.phase
    $key = "$i|$($seat.id)|$phase"
    $station = $script:Stations[$i]

    if ($phase -eq 'away' -or $phase -eq 'return') {
      if (-not $script:IdleTrips.ContainsKey($i)) { Hide-Seat $i; continue }
      $itemAway = $script:SessionById[$seat.id]
      if (-not $itemAway) {
        $seat.phase = 'out'
        $script:Seats[$i].phase = 'out'
        Update-IdleLeave $i $seat $now
        continue
      }
      if ($phase -eq 'away' -and $activeSetNow.ContainsKey([string]$seat.id)) {
        Start-IdleReturn $i $seat $now
      }
      Update-IdleTrip $i $seat $now
      continue
    }
    if ($phase -eq 'out' -and $script:IdleTrips.ContainsKey($i)) {
      Update-IdleLeave $i $seat $now
      continue
    }

    if ($phase -eq 'in' -or $phase -eq 'out') {
      # An arriving whale must wait until the sliding door has reached its
      # fully open frame, otherwise it would pop out of a half-open door.
      if ($phase -eq 'in' -and $script:DoorMode -ne 'open') {
        Hide-Seat $i
        continue
      }
      $start = $script:PhaseStarts[$key]
      if ($null -eq $start) { $start = $now; $script:PhaseStarts[$key] = $start }
      $duration = if ($phase -eq 'in') { $station.enterMs } else { $station.exitMs }
      $progress = if ($duration -le 0) { 1.0 } else { ($now - [double]$start) / $duration }
      if ($progress -gt 1.0) { $progress = 1.0 }
      if ($progress -ge 1.0) {
        $script:PhaseStarts.Remove($key)
        if ($phase -eq 'in') {
          $script:Seats[$i] = @{ id = $seat.id; phase = 'at' }
          $phase = 'at'
          $key = "$i|$($seat.id)|at"
        } else {
          $script:Seats[$i] = $null
          Hide-Seat $i
          continue
        }
      } else {
        $points = if ($phase -eq 'in') { $station.path } else { $station.revPath }
        $pos = Get-PointAlong $points $station.total $progress
        $anim = if ($phase -eq 'in') { 'enter_run' } else { 'sneak_out' }
        $flip = Test-MovesLeft $points $station.total $progress
        Render-Travel $i $pos $anim $now $flip
        continue
      }
    }

    if ($phase -eq 'linger') {
      $remain = $script:Cooldown[$key]
      if ($null -eq $remain) { $remain = $script:CooldownMs; $script:Cooldown[$key] = $remain }
      if (-not $script:InputFocused -and $dt -gt 0.0) {
        $remain -= $dt
        $script:Cooldown[$key] = $remain
      }
      if ($remain -le 0.0) {
        $script:Cooldown.Remove($key)
        $script:PhaseStarts.Remove($key)
        if (Start-IdleTrip $i $seat $now) {
          Update-IdleTrip $i $seat $now
          continue
        }
        $script:Seats[$i] = @{ id = $seat.id; phase = 'out' }
        $script:PhaseStarts["$i|$($seat.id)|out"] = $now
        $flip = Test-MovesLeft $station.revPath $station.total 0.0
        Render-Travel $i @{ x = $station.seatX; y = $station.seatY } 'sneak_out' $now $flip
        continue
      }
    }

    $item = $script:SessionById[$seat.id]
    $state = 'idle'
    if ($phase -ne 'linger' -and $item -and $item.state -ne 'idle') { $state = [string]$item.state }
    if ($item -and $state -ne 'linger' -and (Test-IdleChatTargetSpeaking $i $now)) {
      $state = 'chat_respond'
    } elseif ($item -and $state -eq 'idle') {
      # While idling at the desk, occasionally yawn/stretch or sip a cup
      # (v2.2 seated fidget frames, one-shot inside each 24s cycle).
      $fidgetHash = Get-StringHashUInt32 ([string]$item.id)
      $fidgetSeed = [double]($fidgetHash % [uint32]24000)
      $fidgetPhase = ($now + $fidgetSeed) % 24000.0
      if ($fidgetPhase -ge 6000.0 -and $fidgetPhase -lt 6960.0) { $state = 'idle_yawn' }
      elseif ($fidgetPhase -ge 16000.0 -and $fidgetPhase -lt 16960.0) { $state = 'idle_sip' }
    }
    Render-Seated $i $state $now $item
  }

  Update-DoorAnimation $now

  if ($now - $script:LastHostCheck -gt 1000.0) {
    $script:LastHostCheck = $now
    if (-not (Get-Process -Id $script:HostPid -ErrorAction SilentlyContinue)) { Close-Pet }
  }
}

function Hide-Seat([int]$i) {
  Hide-IdleChatBubble $i
  Hide-IdleEmote $i
  Hide-IdleShadow $i
  $script:WhaleImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:WhaleImgs[$i].ToolTip = $null
  $script:WhaleImgs[$i].RenderTransform = [System.Windows.Media.Transform]::Identity
  $script:WhaleImgs[$i].Opacity = 1.0
  $script:HatImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:HatImgs[$i].ToolTip = $null
  $script:ChairImgs[$i].Visibility = [System.Windows.Visibility]::Visible
  $script:OverlayImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:BubbleImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:DotImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:IdleTrips.Remove($i)
  Hide-Subwhales $i
}

function Set-SubImagePosition($img, [double]$cx, [double]$cy) {
  $l = (($cx - $script:SubPivotX * $script:SubScale) - $script:CropX) * $script:S
  $t = (($cy - $script:SubPivotY * $script:SubScale) - $script:CropY) * $script:S
  Set-ImagePosition $img $l $t
}

function Set-SubShadow([int]$slotKey, [double]$cx, [double]$cy, [double]$opacity) {
  try {
    if (-not $script:SubShadows -or $script:SubShadows.Count -le $slotKey) { return }
    $shadow = $script:SubShadows[$slotKey]
    if (-not $shadow) { return }
    if ($opacity -le 0.01) { $shadow.Visibility = [System.Windows.Visibility]::Collapsed; return }
    $shadow.Opacity = $opacity
    $shadow.Visibility = [System.Windows.Visibility]::Visible
    $left = (($cx - [double]$script:CropX) * [double]$script:S) - $shadow.Width / 2.0
    $top = (($cy - 2.0 - [double]$script:CropY) * [double]$script:S) - $shadow.Height / 2.0
    [System.Windows.Controls.Canvas]::SetLeft($shadow, $left)
    [System.Windows.Controls.Canvas]::SetTop($shadow, $top)
    [System.Windows.Controls.Panel]::SetZIndex($shadow, [int][Math]::Round($cy) - 1)
  } catch { }
}

function Set-SubFrame($subImg, [string]$animName, [double]$now, [int]$slotKey) {
  $subAnim = $script:SubAnims[$animName]
  $childFrames = $script:SubFrames[$animName]
  $subIdx = [int]([Math]::Floor(($now + $slotKey * 37.0) / (1000.0 / $subAnim.fps))) % $subAnim.frames
  $subImg.Source = $childFrames[$subIdx]
}

function Clear-SubSlot([int]$slotKey) {
  $subImg = $script:SubImgs[$slotKey]
  $subImg.Visibility = [System.Windows.Visibility]::Collapsed
  Set-SubShadow $slotKey 0.0 0.0 0.0
  $subImg.Opacity = 1.0
  $subImg.RenderTransform = [System.Windows.Media.Transform]::Identity
  Set-SubImagePosition $subImg $script:SubBaseX[$slotKey] $script:SubBaseY[$slotKey]
  $script:SubSlots.Remove($slotKey)
}

function Hide-Subwhales([int]$i) {
  for ($j = 0; $j -lt 4; $j++) {
    Clear-SubSlot ($i * 4 + $j)
  }
}

function Render-Subwhales([int]$i, $item, [double]$now) {
  $activeById = @{}
  $desiredOrder = @()
  if ($item -and $item.subagents) {
    foreach ($sub in @($item.subagents)) {
      if (-not $sub -or -not $sub.id) { continue }
      $wantId = [string]$sub.id
      $wantState = [string]$sub.state
      # Only working children are driven by the live payload. done/exit_run
      # are short local lifecycle phases after the child leaves the payload.
      if ($wantState -ne 'typing' -and $wantState -ne 'waiting_approval') { continue }
      if (-not $activeById.ContainsKey($wantId)) {
        $activeById[$wantId] = $wantState
        $desiredOrder += $wantId
      }
    }
  }
  $present = @{}
  for ($j = 0; $j -lt 4; $j++) {
    $slot = $script:SubSlots[$i * 4 + $j]
    if ($slot -and $slot.id) { $present[[string]$slot.id] = $true }
  }
  for ($j = 0; $j -lt 4; $j++) {
    $slotKey = $i * 4 + $j
    $subImg = $script:SubImgs[$slotKey]
    $slot = $script:SubSlots[$slotKey]
    if (-not $slot) {
      # A newly arrived active child takes the first empty slot.
      $nextId = ''
      foreach ($wantedId in $desiredOrder) {
        if (-not $present.ContainsKey($wantedId)) { $nextId = $wantedId; break }
      }
      if (-not $nextId) {
        $subImg.Visibility = [System.Windows.Visibility]::Collapsed
        $subImg.Opacity = 1.0
        $subImg.RenderTransform = [System.Windows.Media.Transform]::Identity
        Set-SubShadow $slotKey 0.0 0.0 0.0
        continue
      }
      $present[$nextId] = $true
      $slot = @{
        id = $nextId; phase = 'active'; state = [string]$activeById[$nextId]; startedAt = $now
        fromX = 0.0; fromY = 0.0; toX = 0.0; toY = 0.0; duration = 0.0
      }
      if (-not $script:SubBootstrapTick) {
        # Existing children are shown in place on the first hydration tick;
        # children dispatched later run in from the door at 280 px/s.
        $slot.phase = 'enter'
        $slot.fromX = $script:SubEntranceX
        $slot.fromY = $script:SubEntranceY
        $slot.toX = [double]$script:SubBaseX[$slotKey]
        $slot.toY = [double]$script:SubBaseY[$slotKey]
        $dist = [Math]::Sqrt([Math]::Pow($slot.toX - $slot.fromX, 2) + [Math]::Pow($slot.toY - $slot.fromY, 2))
        $slot.duration = [Math]::Max(120.0, ($dist / $script:SubEnterSpeed) * 1000.0)
      }
      $script:SubSlots[$slotKey] = $slot
    }

    $slotId = [string]$slot.id
    if ($activeById.ContainsKey($slotId)) {
      $slot.state = [string]$activeById[$slotId]
      if ($slot.phase -eq 'enter') {
        $elapsed = $now - [double]$slot.startedAt
        if ($elapsed -lt [double]$slot.duration) {
          $p = [Math]::Max(0.0, [Math]::Min(1.0, $elapsed / [double]$slot.duration))
          $x = [double]$slot.fromX + ([double]$slot.toX - [double]$slot.fromX) * $p
          $y = [double]$slot.fromY + ([double]$slot.toY - [double]$slot.fromY) * $p
          Set-SubFrame $subImg 'enter_run' $now $slotKey
          $subImg.Opacity = 1.0
          if ([double]$slot.toX -lt [double]$slot.fromX) { $subImg.RenderTransform = $script:FlipX } else { $subImg.RenderTransform = [System.Windows.Media.Transform]::Identity }
          Set-SubImagePosition $subImg $x $y
          $subImg.Visibility = [System.Windows.Visibility]::Visible
          Set-SubShadow $slotKey $x $y 1.0
          continue
        }
      }
      # Active (again): typing or waiting_approval, sitting on the floor spot.
      $slot.phase = 'active'
      Set-SubFrame $subImg ([string]$slot.state) $now $slotKey
      $subImg.Opacity = 1.0
      $subImg.RenderTransform = [System.Windows.Media.Transform]::Identity
      Set-SubImagePosition $subImg $script:SubBaseX[$slotKey] $script:SubBaseY[$slotKey]
      $subImg.Visibility = [System.Windows.Visibility]::Visible
      Set-SubShadow $slotKey $script:SubBaseX[$slotKey] $script:SubBaseY[$slotKey] 1.0
      continue
    }

    # The child is no longer typing/waiting: brief happy done, then exit_run.
    if ($slot.phase -eq 'active' -or $slot.phase -eq 'enter') {
      if ($slot.phase -eq 'enter') {
        $elapsed = $now - [double]$slot.startedAt
        $p = [Math]::Max(0.0, [Math]::Min(1.0, $elapsed / [double]$slot.duration))
        $slot.fromX = [double]$slot.fromX + ([double]$slot.toX - [double]$slot.fromX) * $p
        $slot.fromY = [double]$slot.fromY + ([double]$slot.toY - [double]$slot.fromY) * $p
      } else {
        $slot.fromX = [double]$script:SubBaseX[$slotKey]
        $slot.fromY = [double]$script:SubBaseY[$slotKey]
      }
      $slot.phase = 'done'
      $slot.startedAt = $now
    }
    if ($slot.phase -eq 'done') {
      $elapsed = $now - [double]$slot.startedAt
      if ($elapsed -lt $script:SubDoneMs) {
        Set-SubFrame $subImg 'done' $now $slotKey
        $subImg.Opacity = 1.0
        $subImg.RenderTransform = [System.Windows.Media.Transform]::Identity
        Set-SubImagePosition $subImg ([double]$slot.fromX) ([double]$slot.fromY)
        $subImg.Visibility = [System.Windows.Visibility]::Visible
        Set-SubShadow $slotKey ([double]$slot.fromX) ([double]$slot.fromY) 1.0
        continue
      }
      $slot.phase = 'exit'
      $slot.startedAt = $now
      $slot.toX = $script:SubEntranceX
      $slot.toY = $script:SubEntranceY
      $dist = [Math]::Sqrt([Math]::Pow($slot.toX - $slot.fromX, 2) + [Math]::Pow($slot.toY - $slot.fromY, 2))
      $slot.duration = [Math]::Max(150.0, ($dist / $script:SubExitSpeed) * 1000.0)
    }
    if ($slot.phase -eq 'exit') {
      $elapsed = $now - [double]$slot.startedAt
      if ($elapsed -lt [double]$slot.duration) {
        $p = [Math]::Max(0.0, [Math]::Min(1.0, $elapsed / [double]$slot.duration))
        $eased = $p * $p
        $x = [double]$slot.fromX + ([double]$slot.toX - [double]$slot.fromX) * $eased
        $y = [double]$slot.fromY + ([double]$slot.toY - [double]$slot.fromY) * $eased - [Math]::Sin($p * [Math]::PI) * 4.0
        Set-SubFrame $subImg 'exit_run' $now $slotKey
        $subImg.Opacity = if ($p -lt 0.75) { 1.0 } else { [Math]::Max(0.0, (1.0 - $p) / 0.25) }
        if ([double]$slot.toX -lt [double]$slot.fromX) { $subImg.RenderTransform = $script:FlipX } else { $subImg.RenderTransform = [System.Windows.Media.Transform]::Identity }
        Set-SubImagePosition $subImg $x $y
        $subImg.Visibility = [System.Windows.Visibility]::Visible
        Set-SubShadow $slotKey $x ($y + [Math]::Sin($p * [Math]::PI) * 4.0) ([double]$subImg.Opacity)
      } else {
        Clear-SubSlot $slotKey
      }
      continue
    }
    Clear-SubSlot $slotKey
  }
}

function Test-MovesLeft($points, [double]$total, [double]$progress) {
  $p0 = [Math]::Max(0.0, $progress - 0.02)
  $p1 = [Math]::Min(1.0, $progress + 0.02)
  if ($p1 -le $p0) { return $false }
  $a = Get-PointAlong $points $total $p0
  $b = Get-PointAlong $points $total $p1
  return (($b.x - $a.x) -lt -0.01)
}

function Render-Travel([int]$i, $pos, [string]$animName, [double]$now, [bool]$flip) {
  $anim = $script:Animations[$animName]
  $frames = $script:WhaleFrames[$animName]
  $idx = [int]([Math]::Floor(($now + $i * 83.0) / (1000.0 / $anim.fps))) % $anim.frames
  $img = $script:WhaleImgs[$i]
  $img.Source = $frames[$idx]
  $img.Visibility = [System.Windows.Visibility]::Visible
  if ($flip) { $img.RenderTransform = $script:FlipX } else { $img.RenderTransform = [System.Windows.Media.Transform]::Identity }
  # Travel frames are chairless: keep the empty swivel chair waiting at the desk.
  $script:ChairImgs[$i].Visibility = [System.Windows.Visibility]::Visible
  Hide-Subwhales $i
  $seatNow = $script:Seats[$i]
  if ($seatNow) {
    $travelItem = $script:SessionById[$seatNow.id]
    if ($travelItem) {
      $travelTitle = if ($travelItem.title) { [string]$travelItem.title } else { '未命名会话' }
      $travelTip = if ($animName -eq 'enter_run') { "赶来中 · $travelTitle" } else { "下班中 · $travelTitle" }
      Set-PetTooltip $img $travelTip
    } else { Set-PetTooltip $img '' }
  } else { Set-PetTooltip $img '' }
  $left = (($pos.x - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
  $top = (($pos.y - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
  Set-ImagePosition $img $left $top
  [System.Windows.Controls.Panel]::SetZIndex($img, [int][Math]::Round($pos.y))
  Set-IdleShadow $i $pos 40.0 8.0 0.95
  $hatImg = $script:HatImgs[$i]
  if ($seatNow) {
    $hatIdx = Get-HatIndex ([string]$seatNow.id)
    if ($hatIdx -lt $script:HatFrames.Count) {
      $hatImg.Source = $script:HatFrames[$hatIdx]
      $hatImg.Visibility = [System.Windows.Visibility]::Visible
      $hatImg.Opacity = 1.0
      $hatImg.RenderTransform = $img.RenderTransform
      $hatOff = $script:HatOffsets[$animName]
      $hatDelta = $script:HatFrameDeltas[$animName][$idx]
      $hatOffX = [double]$hatOff[0] + [double]$hatDelta.x * $script:WhaleScale
      $hatOffY = [double]$hatOff[1] + [double]$hatDelta.y * $script:WhaleScale
      if ($flip) { $hatOffX = -$hatOffX }
      $hatX = $pos.x + $hatOffX
      $hatY = $pos.y + $hatOffY
      $hatLeft = (($hatX - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
      $hatTop = (($hatY - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
      Set-ImagePosition $hatImg $hatLeft $hatTop
      [System.Windows.Controls.Panel]::SetZIndex($hatImg, [int][Math]::Round($pos.y))
    } else {
      # hatIndex 8 is the "no hat" style.
      $hatImg.Visibility = [System.Windows.Visibility]::Collapsed
    }
  } else {
    $hatImg.Visibility = [System.Windows.Visibility]::Collapsed
  }
  $script:OverlayImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:BubbleImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  $script:DotImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
}

function Render-Seated([int]$i, [string]$state, [double]$now, $item) {
  $visual = $script:StateVisuals[$state]
  if (-not $visual) { $visual = $script:StateVisuals['idle'] }
  $animName = [string]$visual.anim
  $anim = $script:Animations[$animName]
  $frames = $script:WhaleFrames[$animName]
  $idx = [int]([Math]::Floor(($now + $i * 83.0) / (1000.0 / $anim.fps))) % $anim.frames
  $img = $script:WhaleImgs[$i]
  $img.Source = $frames[$idx]
  $img.Visibility = [System.Windows.Visibility]::Visible
  $img.RenderTransform = [System.Windows.Media.Transform]::Identity
  # Seated frames (rows 1-4) include the chair, so hide the standalone empty chair.
  $script:ChairImgs[$i].Visibility = [System.Windows.Visibility]::Collapsed
  if ($item) {
    $seatPhase = ''
    $seatNow = $script:Seats[$i]
    if ($seatNow) { $seatPhase = [string]$seatNow.phase }
    $tipStatus = if ($seatPhase -eq 'linger') { '玩一会儿' } else { [string]$script:StatusLabels[$state] }
    if (-not $tipStatus) { $tipStatus = '空闲' }
    $tipTitle = if ($item.title) { [string]$item.title } else { '未命名会话' }
    Set-PetTooltip $img "$tipStatus · $tipTitle"
  } else {
    Set-PetTooltip $img ''
  }

  $station = $script:Stations[$i]
  $left = (($station.seatX - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
  $top = (($station.seatY - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
  Set-ImagePosition $img $left $top
  [System.Windows.Controls.Panel]::SetZIndex($img, [int]$station.seatZ)
  Hide-IdleShadow $i
  $hatImg = $script:HatImgs[$i]
  if ($item) {
    $hatIdx = Get-HatIndex ([string]$item.id)
    if ($hatIdx -lt $script:HatFrames.Count) {
      $hatImg.Source = $script:HatFrames[$hatIdx]
      $hatImg.Visibility = [System.Windows.Visibility]::Visible
      $hatImg.Opacity = 1.0
      $hatImg.RenderTransform = [System.Windows.Media.Transform]::Identity
      $hatOff = $script:HatOffsets[$animName]
      $hatDelta = $script:HatFrameDeltas[$animName][$idx]
      $hatX = $station.seatX + [double]$hatOff[0] + [double]$hatDelta.x * $script:WhaleScale
      $hatY = $station.seatY + [double]$hatOff[1] + [double]$hatDelta.y * $script:WhaleScale
      $hatLeft = (($hatX - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
      $hatTop = (($hatY - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
      Set-ImagePosition $hatImg $hatLeft $hatTop
      [System.Windows.Controls.Panel]::SetZIndex($hatImg, [int]$station.seatZ)
    } else {
      $hatImg.Visibility = [System.Windows.Visibility]::Collapsed
    }
  } else {
    $hatImg.Visibility = [System.Windows.Visibility]::Collapsed
  }

  $overlayImg = $script:OverlayImgs[$i]
  if ($visual.overlay) {
    $ovName = [string]$visual.overlay
    $ovAnim = $script:OverlayAnims[$ovName]
    $ovFrames = $script:OverlayFrames[$ovName]
    $ovIdx = [int]([Math]::Floor(($now + $i * 61.0) / (1000.0 / $ovAnim.fps))) % $ovAnim.frames
    $overlayImg.Source = $ovFrames[$ovIdx]
    $overlayImg.Visibility = [System.Windows.Visibility]::Visible
  } else {
    $overlayImg.Visibility = [System.Windows.Visibility]::Collapsed
  }

  $bubbleImg = $script:BubbleImgs[$i]
  if ($visual.bubble) {
    $bubName = [string]$visual.bubble
    $bubbleImg.Source = $script:EffectFrames[$bubName]
    $bubbleImg.Visibility = [System.Windows.Visibility]::Visible
    $offset = $script:EffectOffsets[$bubName]
    $bob = 0.0
    if ($bubName -eq 'alert_bubble') { $bob = [Math]::Sin($now / 190.0 + $i) * 2.6 }
    elseif ($bubName -eq 'slack_bubble') { $bob = [Math]::Sin($now / 420.0 + $i) * 2.4 }
    elseif ($bubName -eq 'music_note') { $bob = [Math]::Sin($now / 380.0 + $i * 1.4) * 2.8 }
    $cx = $station.seatX + [double]$offset[0]
    $cy = $station.seatY + [double]$offset[1] + $bob
    $half = ($script:EffectSize * $script:EffectScale) / 2.0
    Set-ImagePosition $bubbleImg (($cx - $half - $script:CropX) * $script:S) (($cy - $half - $script:CropY) * $script:S)
  } else {
    $bubbleImg.Visibility = [System.Windows.Visibility]::Collapsed
  }

  $dotImg = $script:DotImgs[$i]
  if ($visual.dot) {
    $dotName = [string]$visual.dot
    $dotImg.Source = $script:EffectFrames[$dotName]
    $dotImg.Visibility = [System.Windows.Visibility]::Visible
    $offset = $script:EffectOffsets[$dotName]
    $cx = $station.seatX + [double]$offset[0]
    $cy = $station.seatY + [double]$offset[1]
    $half = ($script:EffectSize * $script:EffectScale) / 2.0
    Set-ImagePosition $dotImg (($cx - $half - $script:CropX) * $script:S) (($cy - $half - $script:CropY) * $script:S)
  } else {
    $dotImg.Visibility = [System.Windows.Visibility]::Collapsed
  }
  Render-Subwhales $i $item $now
}

function Update-Tooltip {
  if ($script:Dragging) {
    if ($script:TipBorder.Visibility -ne [System.Windows.Visibility]::Collapsed) { $script:TipBorder.Visibility = [System.Windows.Visibility]::Collapsed }
    return
  }
  $point = [System.Windows.Input.Mouse]::GetPosition($script:Window)
  # 装修模式：hovering a prop explains its controls.
  if ($script:DecorMode) {
    $hp = ''
    try { $hp = Get-PropAtPoint $point } catch { }
    if ($hp) {
      $hdef = $script:PropDefs[$hp]
      $hname = if ($hdef -and $hdef.label) { [string]$hdef.label } else { '摆件' }
      $ptext = "$hname：拖动移动 · 单击翻转"
      if ($script:TipText.Text -ne $ptext) { $script:TipText.Text = $ptext }
      if ($script:TipBorder.Visibility -ne [System.Windows.Visibility]::Visible) { $script:TipBorder.Visibility = [System.Windows.Visibility]::Visible }
      return
    }
    $hd = -1
    try { $hd = Get-DeskAtPoint $point } catch { }
    if ($hd -ge 0) {
      $dtext = "工位 $($hd + 1)：拖动移动 · 松手吸附地砖"
      if ($script:TipText.Text -ne $dtext) { $script:TipText.Text = $dtext }
      if ($script:TipBorder.Visibility -ne [System.Windows.Visibility]::Visible) { $script:TipBorder.Visibility = [System.Windows.Visibility]::Visible }
      return
    }
  }
  $hover = Get-HoverSeat $point
  if ($hover -lt 0) {
    if ($script:TipText.Text -ne '') {
      $script:TipText.Text = ''
      $script:TipBorder.Visibility = [System.Windows.Visibility]::Collapsed
    }
    return
  }
  $seat = $script:Seats[$hover]
  $item = $script:SessionById[$seat.id]
  $status = ''
  $phase = [string]$seat.phase
  if ($phase -eq 'in') { $status = '赶来中' }
  elseif ($phase -eq 'linger') { $status = '玩一会儿' }
  elseif ($phase -eq 'away') {
    $trip = $script:IdleTrips[$hover]
    if ($trip) {
      if ($trip.stayLabel) { $status = [string]$trip.stayLabel }
      elseif ([string]$trip.activity -eq 'drink_water') { $status = '去接水中' }
      elseif ([string]$trip.activity -eq 'drink_coffee') { $status = '去喝咖啡' }
      else { $status = '溜达中' }
    }
    if (-not $status) { $status = '离席中' }
  } else {
    $status = [string]$script:StatusLabels[[string]$item.state]
  }
  if (-not $status) { $status = '空闲' }
  $title = if ($item.title) { [string]$item.title } else { '未命名会话' }
  $text = "$status · $title"
  if ($script:TipText.Text -ne $text) {
    $script:TipText.Text = $text
    $script:TipBorder.Visibility = [System.Windows.Visibility]::Visible
  }
}

function Read-StateFile {
  try {
    if (-not (Test-Path -LiteralPath $script:StateFile)) { return }
    $info = Get-Item -LiteralPath $script:StateFile -ErrorAction Stop
    $sig = "$($info.LastWriteTimeUtc.Ticks):$($info.Length)"
    if ($sig -eq $script:LastStateSig) { return }
    $stream = New-Object System.IO.FileStream($script:StateFile, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, ([System.IO.FileShare]::ReadWrite -bor [System.IO.FileShare]::Delete))
    $reader = New-Object System.IO.StreamReader($stream, [System.Text.Encoding]::UTF8)
    try { $raw = $reader.ReadToEnd() } finally { $reader.Close(); $stream.Close() }
    $payload = $raw | ConvertFrom-Json
    if (-not $payload) { return }
    if ($payload.instanceId -and [string]$payload.instanceId -ne $script:InstanceId) {
      Write-PetLog 'state instanceId mismatch; exiting old pet'
      Close-Pet
      return
    }
    $script:LastStateSig = $sig
    $sessions = @()
    $map = @{}
    if ($payload.sessions) {
      foreach ($item in $payload.sessions) {
        $subagents = @()
        if ($item.subagents) {
          foreach ($sub in @($item.subagents)) {
            if ($sub -and $sub.id) {
              $subagents += @{ id = [string]$sub.id; state = [string]$sub.state }
            }
          }
        }
        $entry = @{ id = [string]$item.id; title = [string]$item.title; state = [string]$item.state; updatedAt = [double]$item.updatedAt; subagents = $subagents }
        $sessions += $entry
        $map[$entry.id] = $entry
      }
    }
    $script:Sessions = $sessions
    $script:SessionById = $map
    $active = @()
    foreach ($s in $sessions) { if ($s.state -ne 'idle') { $active += $s.id } }
    $script:ActiveIds = $active
    $script:InputFocused = [bool]$payload.inputFocused
    $script:StateLoaded = $true
  } catch {
    Write-PetLog "state read failed: $($_.Exception.Message)"
  }
}

function Apply-OfficeRegion {
  try {
    $helper = New-Object System.Windows.Interop.WindowInteropHelper($script:Window)
    $info = ''
    $ok = [WhalePetRegion]::Apply($script:BgPath, $helper.Handle, [byte]24, [ref]$info)
    $script:RegionInfo = $info
    Write-PetLog ("office region applied ok={0} info={1}" -f $ok, $info)
  } catch {
    Write-PetLog "office region failed: $($_.Exception.Message)"
  }
}

Add-Type -AssemblyName PresentationFramework
Add-Type -AssemblyName PresentationCore
Add-Type -AssemblyName WindowsBase
Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName System.Windows.Forms

if (-not ('WhalePetNative' -as [type])) {
  Add-Type @"
using System;
using System.Runtime.InteropServices;
public static class WhalePetNative {
  [StructLayout(LayoutKind.Sequential)] public struct POINT { public int X; public int Y; }
  [DllImport("user32.dll")] public static extern bool GetCursorPos(out POINT lpPoint);
  [DllImport("user32.dll")] public static extern int GetWindowLong(IntPtr hWnd, int nIndex);
  [DllImport("user32.dll")] public static extern int SetWindowLong(IntPtr hWnd, int nIndex, int dwNewLong);
  [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr hWnd, int nCmdShow);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr hWnd);
  [DllImport("user32.dll")] public static extern bool IsIconic(IntPtr hWnd);
  public static readonly IntPtr HTCLIENT = new IntPtr(2);
  public static readonly IntPtr HTTRANSPARENT = new IntPtr(-1);
}
"@
}

if (-not ('WhalePetRegion' -as [type])) {
  Add-Type -ReferencedAssemblies System.Drawing @"
using System;
using System.Drawing;
using System.Runtime.InteropServices;
public static class WhalePetRegion {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int Left, Top, Right, Bottom; }
  [StructLayout(LayoutKind.Sequential)] public struct POINT { public int X, Y; }
  [DllImport("gdi32.dll")] static extern IntPtr CreateRectRgn(int l, int t, int r, int b);
  [DllImport("gdi32.dll")] static extern int CombineRgn(IntPtr dst, IntPtr src1, IntPtr src2, int mode);
  [DllImport("gdi32.dll")] static extern bool DeleteObject(IntPtr h);
  [DllImport("gdi32.dll")] static extern int OffsetRgn(IntPtr rgn, int x, int y);
  [DllImport("user32.dll")] static extern int SetWindowRgn(IntPtr hwnd, IntPtr rgn, bool redraw);
  [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr hwnd, out RECT r);
  [DllImport("user32.dll")] static extern bool GetClientRect(IntPtr hwnd, out RECT r);
  [DllImport("user32.dll")] static extern bool ClientToScreen(IntPtr hwnd, ref POINT p);
  public static bool Apply(string pngPath, IntPtr hwnd, byte threshold, out string info) {
    try {
      RECT wr, cr;
      GetWindowRect(hwnd, out wr);
      GetClientRect(hwnd, out cr);
      POINT origin = new POINT();
      ClientToScreen(hwnd, ref origin);
      int offX = origin.X - wr.Left;
      int offY = origin.Y - wr.Top;
      int w = cr.Right - cr.Left;
      int h = cr.Bottom - cr.Top;
      if (w <= 0 || h <= 0) { info = "zero client"; return false; }
      IntPtr rgn = CreateRectRgn(0, 0, 0, 0);
      using (var bmp = new Bitmap(pngPath)) {
        int sw = bmp.Width;
        int sh = bmp.Height;
        for (int y = 0; y < h; y++) {
          int sy = (int)((long)y * sh / h);
          bool inRun = false;
          int start = 0;
          for (int x = 0; x <= w; x++) {
            bool opaque = false;
            if (x < w) {
              int sx = (int)((long)x * sw / w);
              opaque = bmp.GetPixel(sx, sy).A > threshold;
            }
            if (opaque && !inRun) { inRun = true; start = x; }
            else if (!opaque && inRun) {
              inRun = false;
              IntPtr run = CreateRectRgn(start, y, x, y + 1);
              CombineRgn(rgn, rgn, run, 2);
              DeleteObject(run);
            }
          }
        }
      }
      if (offX != 0 || offY != 0) OffsetRgn(rgn, offX, offY);
      SetWindowRgn(hwnd, rgn, true);
      info = w + "x" + h + " offset=" + offX + "," + offY;
      return true;
    } catch (Exception e) {
      info = e.Message;
      return false;
    }
  }
}
"@
}

$script:WhaleImgs = @()
$script:ChairImgs = @()
$script:HatImgs = @()
$script:SubImgs = @()
$script:SubShadows = @()
$script:SubBaseX = @()
$script:SubBaseY = @()
$script:SubSlots = @{}
$script:SubBootstrapTick = $false
$script:IdleTrips = @{}
$script:IdleTripSerials = @{}
$script:IdleNetwork = $null
$script:IdleFrames = @{}
$script:TrayIcon = $null
$script:TrayTipShown = $false
$script:TrayPfc = $null
$script:ChatBubbles = @()
$script:ChatTexts = @()
$script:WhaleShadows = @()
$script:SubShadows = @()
$script:IdleEmotes = @()
$script:ChatEmoteImgs = @()
$script:AmbientDustImgs = @()
$script:AmbientBubbleImg = $null
$script:OverlayImgs = @()
$script:BubbleImgs = @()
$script:DotImgs = @()
$script:DoorImg = $null
$script:DoorFrames = @()
$script:DoorMode = 'closed'
$script:DoorFrame = 0
$script:DoorSince = 0.0
$script:BgImage = $null
$script:ThemeMenuEntries = @()
$script:TipBorder = $null
$script:TipText = $null
$script:QueueBadge = $null
$script:QueueBadgeText = $null
$script:Timer = $null
$script:Seats = @($null, $null, $null, $null, $null, $null)
$script:Sessions = @()
$script:SessionById = @{}
$script:ActiveIds = @()
$script:InputFocused = $false
$script:StateLoaded = $false
$script:Hydrated = $false
$script:PhaseStarts = @{}
$script:Cooldown = @{}
$script:Watch = [System.Diagnostics.Stopwatch]::StartNew()
$script:ClockOffsetMs = 0.0
$script:LastTickMs = 0.0
$script:LastStateSig = ''
$script:LastHostCheck = 0.0
$script:Down = $false
$script:Dragging = $false
$script:DownScreen = $null
$script:DownLeft = 0.0
$script:DownTop = 0.0
$script:DownLocal = $null

try {
  Write-PetLog "starting desktop pet state=$StateFile bridge=$BridgeUrl hostPid=$HostPid"

  $app = New-Object System.Windows.Application
  $app.ShutdownMode = [System.Windows.ShutdownMode]::OnMainWindowClose

  $window = New-Object System.Windows.Window
  $script:Window = $window
  $window.Title = 'DSH Whale Pet'
  $window.Width = $script:W
  $window.Height = $script:H
  $window.WindowStyle = [System.Windows.WindowStyle]::None
  # Per-pixel alpha layered window: anti-aliased background edges stay smooth
  # (SetWindowRgn is 1-bit and produced stair-stepped/jagged borders).
  $window.AllowsTransparency = $true
  $window.Background = [System.Windows.Media.Brushes]::Transparent
  $window.Topmost = $true
  $window.ShowInTaskbar = $false
  $window.ResizeMode = [System.Windows.ResizeMode]::NoResize
  $window.ShowActivated = $false
  $window.UseLayoutRounding = $true
  $window.SnapsToDevicePixels = $true

  $canvas = New-Object System.Windows.Controls.Canvas
  $canvas.Background = [System.Windows.Media.Brushes]::Transparent
  $canvas.Width = $script:W
  $canvas.Height = $script:H
  $window.Content = $canvas

  # Bundled OFL pixel font (Fusion Pixel 12px Proportional SC) for all menus,
  # tooltips and the +N badge. Fall back to the system UI font if unavailable.
  $script:UiFont = $null
  try {
    $fontDir = Join-Path $AssetsDir 'fonts'
    if (Test-Path -LiteralPath $fontDir) {
      $fontPath = (Resolve-Path -LiteralPath $fontDir).Path
      $fontUri = New-Object System.Uri(($fontPath.Replace('\', '/') + '/'))
      $script:UiFont = New-Object System.Windows.Media.FontFamily($fontUri, './#Fusion Pixel 12px Proportional zh_hans')
    }
  } catch { Write-PetLog "pixel font unavailable: $($_.Exception.Message)" }

  # Compact MenuItem template: no icon/check gutter on the left. The default
  # Aero2 template reserves an icon column even when IsCheckable is false.
  $script:MenuTemplate = $null
  $script:ContextMenuTemplate = $null
  try {
    $menuTemplatePath = Join-Path $AssetsDir 'menu-template.xaml'
    if (Test-Path -LiteralPath $menuTemplatePath) {
      $menuTemplateXaml = Get-Content -Raw -LiteralPath $menuTemplatePath -Encoding UTF8
      $script:MenuTemplate = [System.Windows.Markup.XamlReader]::Parse($menuTemplateXaml)
      Write-PetLog 'compact menu template ready'
    }
    $contextTemplatePath = Join-Path $AssetsDir 'context-menu-template.xaml'
    if (Test-Path -LiteralPath $contextTemplatePath) {
      $contextTemplateXaml = Get-Content -Raw -LiteralPath $contextTemplatePath -Encoding UTF8
      $script:ContextMenuTemplate = [System.Windows.Markup.XamlReader]::Parse($contextTemplateXaml)
      Write-PetLog 'flat context menu template ready'
    }
  } catch { Write-PetLog "menu template unavailable: $($_.Exception.Message)" }

  $script:ThemeChoice = 'auto'
  try {
    if (Test-Path -LiteralPath $script:ThemePrefFile) {
      $savedTheme = (Get-Content -LiteralPath $script:ThemePrefFile -Raw -Encoding UTF8).Trim()
      if ($savedTheme -eq 'auto' -or $script:ThemeFiles.ContainsKey($savedTheme)) { $script:ThemeChoice = $savedTheme }
    }
  } catch { }
  $script:ThemeName = Resolve-ThemeChoice $script:ThemeChoice
  Write-PetLog "theme choice=$($script:ThemeChoice) resolved=$($script:ThemeName)"
  $bgPath = Join-Path $AssetsDir $script:ThemeFiles[$script:ThemeName]
  $script:BgPath = $bgPath
  $whalePath = Join-Path $AssetsDir 'whale_spritesheet.png'
  $effectPath = Join-Path $AssetsDir 'effects_spritesheet.png'
  $overlayPath = Join-Path $AssetsDir 'screen_overlays.png'
  $chairPath = Join-Path $AssetsDir 'empty_chair.png'
  $doorPath = Join-Path $AssetsDir 'door_anim.png'
  $hatsPath = Join-Path $AssetsDir 'hats_spritesheet.png'
  $subPath = Join-Path $AssetsDir 'sub_whale_spritesheet.png'
  $idlePath = Join-Path $AssetsDir 'whale_idle_spritesheet.png'
  $idleExtraPath = Join-Path $AssetsDir 'whale_idle_extra_spritesheet.png'
  $fidgetExtraPath = Join-Path $AssetsDir 'whale_seated_fidget_spritesheet.png'
  $effectsExtraPath = Join-Path $AssetsDir 'effects_extra_spritesheet.png'
  $ambientExtraPath = Join-Path $AssetsDir 'office_ambient_extras.png'
  # Clone through a non-locking stream so hot-swapping pet assets never hits a file lock.
  $bgStream = New-Object System.IO.FileStream($bgPath, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, ([System.IO.FileShare]::ReadWrite -bor [System.IO.FileShare]::Delete))
  try {
    $bgTmp = New-Object System.Drawing.Bitmap($bgStream)
    try { $script:BgHitBitmap = New-Object System.Drawing.Bitmap($bgTmp) } finally { $bgTmp.Dispose() }
  } finally { $bgStream.Close() }

  $bgSheet = Load-Bitmap $bgPath
  $whaleSheet = Load-Bitmap $whalePath
  $effectSheet = Load-Bitmap $effectPath
  $overlaySheet = Load-Bitmap $overlayPath
  $chairSheet = Load-Bitmap $chairPath
  $doorSheet = Load-Bitmap $doorPath
  $hatsSheet = Load-Bitmap $hatsPath
  $subSheet = Load-Bitmap $subPath
  $idleSheet = Load-Bitmap $idlePath
  $idleExtraSheet = Load-Bitmap $idleExtraPath
  $fidgetExtraSheet = Load-Bitmap $fidgetExtraPath
  $effectsExtraSheet = Load-Bitmap $effectsExtraPath
  $ambientExtraSheet = Load-Bitmap $ambientExtraPath
  # Safe floor-only node network (offline A* on the office background mask)
  # so chained idle excursions never cut across desks or decorations.
  $script:IdleNetwork = $null
  try {
    $routeFile = Join-Path $AssetsDir 'idle_routes.json'
    if (Test-Path -LiteralPath $routeFile) {
      $routeDoc = Get-Content -Raw -LiteralPath $routeFile -Encoding UTF8 | ConvertFrom-Json
      $netNodes = @{}
      foreach ($nodeProp in $routeDoc.nodes.PSObject.Properties) {
        $netNodes[[string]$nodeProp.Name] = @{ x = [double]$nodeProp.Value[0]; y = [double]$nodeProp.Value[1] }
      }
      $netRoutes = @{}
      foreach ($fromProp in $routeDoc.routes.PSObject.Properties) {
        $destMap = @{}
        foreach ($toProp in $fromProp.Value.PSObject.Properties) {
          $destMap[[string]$toProp.Name] = ConvertTo-RoutePoints $toProp.Value
        }
        $netRoutes[[string]$fromProp.Name] = $destMap
      }
      $loopKeys = @($routeDoc.loopKeys | ForEach-Object { [string]$_ })
      $napKeys = @($routeDoc.napKeys | ForEach-Object { [string]$_ })
      $script:IdleNetwork = @{
        nodes = $netNodes; routes = $netRoutes; loopKeys = $loopKeys; napKeys = $napKeys
        waterKey = [string]$routeDoc.waterKey; doorKey = [string]$routeDoc.doorKey
      }
      Write-PetLog "idle network ready: nodes=$($netNodes.Count) fromNodes=$($netRoutes.Count) loops=$($loopKeys.Count)"
    }
  } catch { Write-PetLog "idle routes load failed: $($_.Exception.Message)" }

  $bgImage = New-Object System.Windows.Controls.Image
  $bgImage.Source = $bgSheet
  $bgImage.Width = 1344.0 * $script:S
  $bgImage.Height = 756.0 * $script:S
  $bgImage.Stretch = [System.Windows.Media.Stretch]::Fill
  [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($bgImage, [System.Windows.Media.BitmapScalingMode]::HighQuality)
  [System.Windows.Controls.Canvas]::SetLeft($bgImage, (0.0 - $script:CropX) * $script:S)
  [System.Windows.Controls.Canvas]::SetTop($bgImage, (0.0 - $script:CropY) * $script:S)
  [System.Windows.Controls.Panel]::SetZIndex($bgImage, 0)
  [void]$canvas.Children.Add($bgImage)
  $script:BgImage = $bgImage

  # EXPERIMENTAL v3.4 modular desks: six fixed desk sprites anchored at the
  # pack's recommended pivots, z-index = ground anchor Y (same list as props/whales).
  $deskDefs = @()
  for ($di = 0; $di -lt 6; $di++) {
    $dst = $script:Stations[$di]
    if (($di % 2) -eq 0) { $ddesc = @{ file = 'desk_plant.png'; width = 188.0; height = 181.0; pivotY = 158.0 } }
    else { $ddesc = @{ file = 'desk_clean.png'; width = 188.0; height = 184.0; pivotY = 161.0 } }
    $deskDefs += @{ file = [string]$ddesc.file; x = [double]$dst.deskX; y = [double]$dst.deskY; width = [double]$ddesc.width; height = [double]$ddesc.height; pivotX = 94.0; pivotY = [double]$ddesc.pivotY }
  }
  $script:DeskImgs = @()
  foreach ($dd in $deskDefs) {
    $dimg = New-Object System.Windows.Controls.Image
    $dimg.Source = Load-Bitmap (Join-Path $script:AssetsDir ([string]$dd.file))
    $dimg.Width = [double]$dd.width * $script:S
    $dimg.Height = [double]$dd.height * $script:S
    $dimg.Stretch = [System.Windows.Media.Stretch]::Fill
    $dimg.IsHitTestVisible = $false
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($dimg, [System.Windows.Media.BitmapScalingMode]::HighQuality)
    Set-ImagePosition $dimg (([double]$dd.x - [double]$dd.pivotX - $script:CropX) * $script:S) (([double]$dd.y - [double]$dd.pivotY - $script:CropY) * $script:S)
    [System.Windows.Controls.Panel]::SetZIndex($dimg, [int][Math]::Round([double]$dd.y))
    [void]$canvas.Children.Add($dimg)
    $script:DeskImgs += $dimg
  }

  # v1.3 sliding glass door: 3 frames (240x320 each) on top of background,
  # below screen overlays / chairs / whales, at native top-left (360,150).
  $script:DoorFrames = @(
    (New-Crop $doorSheet 0 0 240 320),
    (New-Crop $doorSheet 240 0 240 320),
    (New-Crop $doorSheet 480 0 240 320)
  )
  $doorImg = New-Object System.Windows.Controls.Image
  $doorImg.Source = $script:DoorFrames[0]
  $doorImg.Width = 240.0 * $script:S
  $doorImg.Height = 320.0 * $script:S
  $doorImg.Stretch = [System.Windows.Media.Stretch]::Fill
  [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($doorImg, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
  Set-ImagePosition $doorImg ((360.0 - $script:CropX) * $script:S) ((150.0 - $script:CropY) * $script:S)
  [System.Windows.Controls.Panel]::SetZIndex($doorImg, 1)
  [void]$canvas.Children.Add($doorImg)
  $script:DoorImg = $doorImg

  # v3.0 draggable facilities + holiday props, loaded once the canvas exists.
  Initialize-Props

  $script:WhaleFrames = @{}
  foreach ($name in $script:Animations.Keys) {
    $def = $script:Animations[$name]
    $frames = @()
    for ($f = 0; $f -lt $def.frames; $f++) {
      $frames += New-Crop $whaleSheet ($f * 40) ($def.row * 40) 40 40
    }
    $script:WhaleFrames[$name] = $frames
  }
  # v2.2 expansion: seated yawn / sip / look-around frames from the fidget
  # sheet; same 40x40 cell + pivot as the typing row, so hats copy its follow
  # table and switch with zero positional jump.
  foreach ($fidgetName in $script:SeatedFidgetAnims.Keys) {
    $fidgetDef = $script:SeatedFidgetAnims[$fidgetName]
    $fidgetFrames = @()
    for ($f = 0; $f -lt $fidgetDef.frames; $f++) {
      $fidgetFrames += New-Crop $fidgetExtraSheet ($f * 40) ($fidgetDef.row * 40) 40 40
    }
    $script:WhaleFrames[$fidgetName] = $fidgetFrames
    $script:Animations[$fidgetName] = @{ row = $fidgetDef.row; frames = $fidgetDef.frames; fps = $fidgetDef.fps }
    $script:HatOffsets[$fidgetName] = @($script:HatOffsets['typing'])
    $script:HatFrameDeltas[$fidgetName] = @($script:HatFrameDeltas['typing'])
  }

  $script:EffectFrames = @{
    alert_bubble = New-Crop $effectSheet 0 0 16 16
    unread_dot   = New-Crop $effectSheet 16 0 16 16
    slack_bubble = New-Crop $effectSheet 32 0 16 16
    music_note   = New-Crop $effectSheet 48 0 16 16
  }
  $script:EffectExtraFrames = @{}
  $fxExtraNames = @('sweat_drop', 'ellipsis', 'heart', 'water_drop', 'angry_vein', 'question', 'exclaim', 'sparkle')
  for ($fxIdx = 0; $fxIdx -lt $fxExtraNames.Count; $fxIdx++) {
    $script:EffectExtraFrames[$fxExtraNames[$fxIdx]] = New-Crop $effectsExtraSheet ($fxIdx * 16) 0 16 16
  }
  $script:AmbientFrames = @{
    cooler_bubble = @((New-Crop $ambientExtraSheet 0 0 16 16), (New-Crop $ambientExtraSheet 16 0 16 16))
    dust = @((New-Crop $ambientExtraSheet 32 0 16 16), (New-Crop $ambientExtraSheet 48 0 16 16))
  }

  $script:OverlayFrames = @{}
  foreach ($ovName in $script:OverlayAnims.Keys) {
    $ovAnim = $script:OverlayAnims[$ovName]
    $ovFrames = @()
    for ($f = 0; $f -lt $ovAnim.frames; $f++) {
      $ovFrames += New-Crop $overlaySheet ($f * 80) ($ovAnim.row * 90) 80 90
    }
    $script:OverlayFrames[$ovName] = $ovFrames
  }

  $script:HatFrames = @()
  for ($f = 0; $f -lt 11; $f++) {
    $script:HatFrames += New-Crop $hatsSheet ($f * 40) 0 40 40
  }
  $script:SubFrames = @{}
  foreach ($subName in $script:SubAnims.Keys) {
    $subAnim = $script:SubAnims[$subName]
    $frameList = @()
    for ($f = 0; $f -lt $subAnim.frames; $f++) {
      $frameList += New-Crop $subSheet (($subAnim.col_start + $f) * 28) ($subAnim.row * 24) 28 24
    }
    $script:SubFrames[$subName] = $frameList
  }
  foreach ($idleName in $script:IdleAnims.Keys) {
    $idleAnim = $script:IdleAnims[$idleName]
    $idleList = @()
    for ($f = 0; $f -lt $idleAnim.frames; $f++) {
      $idleList += New-Crop $idleSheet ($f * 40) ($idleAnim.row * 40) 40 40
    }
    $script:IdleFrames[$idleName] = $idleList
  }
  # v2.2 expansion: idle action sheet 160x160 (4x4 cells, each 40x40).
  foreach ($idleName in $script:IdleExtraAnims.Keys) {
    $idleDef = $script:IdleExtraAnims[$idleName]
    $idleList = @()
    for ($f = 0; $f -lt $idleDef.frames; $f++) {
      $idleList += New-Crop $idleExtraSheet ($f * 40) ($idleDef.row * 40) 40 40
    }
    $script:IdleFrames[$idleName] = $idleList
    $script:IdleAnims[$idleName] = @{ row = $idleDef.row; frames = $idleDef.frames; fps = $idleDef.fps }
  }

  $whaleSize = 40.0 * $script:WhaleScale * $script:S
  $subW = 28.0 * $script:SubScale * $script:S
  $subH = 24.0 * $script:SubScale * $script:S
  $overlayW = 80.0 * $script:S
  $overlayH = 90.0 * $script:S
  $effectDisplay = $script:EffectSize * $script:EffectScale * $script:S
  $script:FlipX = New-Object System.Windows.Media.ScaleTransform(-1.0, 1.0)

  for ($i = 0; $i -lt 6; $i++) {
    $station = $script:Stations[$i]

    $ov = New-Object System.Windows.Controls.Image
    $ov.Width = $overlayW
    $ov.Height = $overlayH
    $ov.Stretch = [System.Windows.Media.Stretch]::Fill
    $ov.Visibility = [System.Windows.Visibility]::Collapsed
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($ov, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
    $ovLeft = (($station.monX - 40.0) - $script:CropX) * $script:S
    $ovTop = (($station.monY - 45.0) - $script:CropY) * $script:S
    Set-ImagePosition $ov $ovLeft $ovTop
    [System.Windows.Controls.Panel]::SetZIndex($ov, ([int]$station.seatZ + 10))
    [void]$canvas.Children.Add($ov)
    $script:OverlayImgs += $ov

    $chair = New-Object System.Windows.Controls.Image
    $chair.Source = $chairSheet
    $chair.Width = $whaleSize
    $chair.Height = $whaleSize
    $chair.Stretch = [System.Windows.Media.Stretch]::Fill
    $chair.Visibility = [System.Windows.Visibility]::Visible
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($chair, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
    $chairLeft = (($station.seatX - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
    $chairTop = (($station.seatY - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
    Set-ImagePosition $chair $chairLeft $chairTop
    [System.Windows.Controls.Panel]::SetZIndex($chair, ([int]$station.seatZ - 1))
    [void]$canvas.Children.Add($chair)
    $script:ChairImgs += $chair

    $whale = New-Object System.Windows.Controls.Image
    $whale.Width = $whaleSize
    $whale.Height = $whaleSize
    $whale.RenderTransformOrigin = New-Object System.Windows.Point(0.5, 0.5)
    $whale.Stretch = [System.Windows.Media.Stretch]::Fill
    $whale.Visibility = [System.Windows.Visibility]::Collapsed
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($whale, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
    [void]$canvas.Children.Add($whale)
    $script:WhaleImgs += $whale

    $hat = New-Object System.Windows.Controls.Image
    $hat.Width = $whaleSize
    $hat.Height = $whaleSize
    $hat.Stretch = [System.Windows.Media.Stretch]::Fill
    $hat.RenderTransformOrigin = New-Object System.Windows.Point(0.5, 0.5)
    $hat.Visibility = [System.Windows.Visibility]::Collapsed
    $hat.IsHitTestVisible = $false
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($hat, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
    [void]$canvas.Children.Add($hat)
    $script:HatImgs += $hat

    $bubble = New-Object System.Windows.Controls.Image
    $bubble.Width = $effectDisplay
    $bubble.Height = $effectDisplay
    $bubble.Stretch = [System.Windows.Media.Stretch]::Fill
    $bubble.Visibility = [System.Windows.Visibility]::Collapsed
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($bubble, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
    [System.Windows.Controls.Panel]::SetZIndex($bubble, 1000)
    [void]$canvas.Children.Add($bubble)
    $script:BubbleImgs += $bubble

    $dot = New-Object System.Windows.Controls.Image
    $dot.Width = $effectDisplay
    $dot.Height = $effectDisplay
    $dot.Stretch = [System.Windows.Media.Stretch]::Fill
    $dot.Visibility = [System.Windows.Visibility]::Collapsed
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($dot, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
    [System.Windows.Controls.Panel]::SetZIndex($dot, 1001)
    [void]$canvas.Children.Add($dot)
    $script:DotImgs += $dot

    for ($j = 0; $j -lt 4; $j++) {
      $subImg = New-Object System.Windows.Controls.Image
      $subImg.Width = $subW
      $subImg.Height = $subH
      $subImg.Stretch = [System.Windows.Media.Stretch]::Fill
      $subImg.Visibility = [System.Windows.Visibility]::Collapsed
      $subImg.IsHitTestVisible = $false
      $subImg.RenderTransformOrigin = New-Object System.Windows.Point(0.5, 0.5)
      $subImg.RenderTransform = [System.Windows.Media.Transform]::Identity
      [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($subImg, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
      $subOff = $script:SubFloorOffsets[$j]
      $subCX = $station.seatX + [double]$subOff.x
      $subCY = $station.seatY + [double]$subOff.y
      $script:SubBaseX += $subCX
      $script:SubBaseY += $subCY
      Set-SubImagePosition $subImg $subCX $subCY
      [System.Windows.Controls.Panel]::SetZIndex($subImg, [int][Math]::Round($station.seatZ + [double]$subOff.y))
      [void]$canvas.Children.Add($subImg)
      $script:SubImgs += $subImg
      $subShadow = New-Object System.Windows.Shapes.Ellipse
      $subShadow.Width = 15.0
      $subShadow.Height = 3.2
      $subShadow.Fill = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(68, 4, 8, 14))
      $subShadow.IsHitTestVisible = $false
      $subShadow.Visibility = [System.Windows.Visibility]::Collapsed
      [void]$canvas.Children.Add($subShadow)
      $script:SubShadows += $subShadow
    }
  }

  $tipBorder = New-Object System.Windows.Controls.Border
  $tipBorder.Width = ($script:W - 20.0)
  $tipBorder.Height = 18.0
  $tipBorder.CornerRadius = New-Object System.Windows.CornerRadius(6)
  $tipBorder.Background = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(225, 12, 17, 29))
  $tipBorder.Padding = New-Object System.Windows.Thickness(4, 1, 4, 1)
  $tipBorder.IsHitTestVisible = $false
  $tipBorder.Visibility = [System.Windows.Visibility]::Collapsed
  [System.Windows.Controls.Canvas]::SetLeft($tipBorder, 10.0)
  [System.Windows.Controls.Canvas]::SetTop($tipBorder, ($script:H - 22.0))
  [System.Windows.Controls.Panel]::SetZIndex($tipBorder, 2000)
  $tipText = New-Object System.Windows.Controls.TextBlock
  $tipText.Text = ''
  $tipText.Foreground = [System.Windows.Media.Brushes]::White
  $tipText.FontFamily = if ($script:UiFont) { $script:UiFont } else { New-Object System.Windows.Media.FontFamily('Microsoft YaHei UI') }
  $tipText.FontSize = 12.0
  try {
    [System.Windows.Media.TextOptions]::SetTextFormattingMode($tipText, [System.Windows.Media.TextFormattingMode]::Display)
    [System.Windows.Media.TextOptions]::SetTextRenderingMode($tipText, [System.Windows.Media.TextRenderingMode]::Aliased)
  } catch { }
  $tipText.TextTrimming = [System.Windows.TextTrimming]::CharacterEllipsis
  $tipText.TextAlignment = [System.Windows.TextAlignment]::Center
  $tipText.VerticalAlignment = [System.Windows.VerticalAlignment]::Center
  $tipBorder.Child = $tipText
  [void]$canvas.Children.Add($tipBorder)
  $script:TipBorder = $tipBorder
  $script:TipText = $tipText

  # v2.1 overflow badge: shown beside the door when all six seats are busy
  # with working whales and additional working sessions are queued.
  $queueBadge = New-Object System.Windows.Controls.Border
  $queueBadge.Background = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromArgb(240, 245, 158, 11))
  $queueBadge.BorderBrush = [System.Windows.Media.Brushes]::White
  $queueBadge.BorderThickness = New-Object System.Windows.Thickness(1.5)
  $queueBadge.CornerRadius = New-Object System.Windows.CornerRadius(10)
  $queueBadge.Padding = New-Object System.Windows.Thickness(6, 1, 6, 1)
  $queueBadge.MinWidth = 26.0
  $queueBadge.IsHitTestVisible = $false
  $queueBadge.Visibility = [System.Windows.Visibility]::Collapsed
  $queueBadgeText = New-Object System.Windows.Controls.TextBlock
  $queueBadgeText.Text = '+1'
  $queueBadgeText.Foreground = [System.Windows.Media.Brushes]::White
  $queueBadgeText.FontFamily = if ($script:UiFont) { $script:UiFont } else { New-Object System.Windows.Media.FontFamily('Microsoft YaHei UI') }
  $queueBadgeText.FontWeight = [System.Windows.FontWeights]::Bold
  $queueBadgeText.FontSize = 12.0
  try {
    [System.Windows.Media.TextOptions]::SetTextFormattingMode($queueBadgeText, [System.Windows.Media.TextFormattingMode]::Display)
    [System.Windows.Media.TextOptions]::SetTextRenderingMode($queueBadgeText, [System.Windows.Media.TextRenderingMode]::Aliased)
  } catch { }
  $queueBadgeText.HorizontalAlignment = [System.Windows.HorizontalAlignment]::Center
  $queueBadgeText.VerticalAlignment = [System.Windows.VerticalAlignment]::Center
  $queueBadge.Child = $queueBadgeText
  [System.Windows.Controls.Canvas]::SetLeft($queueBadge, ((606.0 - $script:CropX) * $script:S))
  [System.Windows.Controls.Canvas]::SetTop($queueBadge, ((275.0 - $script:CropY) * $script:S))
  [System.Windows.Controls.Panel]::SetZIndex($queueBadge, 1500)
  [void]$canvas.Children.Add($queueBadge)
  $script:QueueBadge = $queueBadge
  $script:QueueBadgeText = $queueBadgeText

  # Soft grounding shadows for walking/standing/traveling whales and tiny
  # floating pixel-font emotes (咕噜咕噜 for water; nap zZ is already drawn in
  # the nap_lounge sprite frames, so no extra text is overlaid for sleep).
  $script:WhaleShadows = @()
  $script:IdleEmotes = @()
  for ($fxIdx = 0; $fxIdx -lt 6; $fxIdx++) {
    $shadowEllipse = New-Object System.Windows.Shapes.Ellipse
    $shadowBrush = New-Object System.Windows.Media.RadialGradientBrush
    $shadowStopA = New-Object System.Windows.Media.GradientStop
    $shadowStopA.Color = [System.Windows.Media.Color]::FromArgb(122, 5, 9, 16)
    $shadowStopA.Offset = 0.0
    $shadowStopB = New-Object System.Windows.Media.GradientStop
    $shadowStopB.Color = [System.Windows.Media.Color]::FromArgb(0, 5, 9, 16)
    $shadowStopB.Offset = 1.0
    [void]$shadowBrush.GradientStops.Add($shadowStopA)
    [void]$shadowBrush.GradientStops.Add($shadowStopB)
    $shadowEllipse.Fill = $shadowBrush
    $shadowEllipse.Width = 24.0
    $shadowEllipse.Height = 5.5
    $shadowEllipse.IsHitTestVisible = $false
    $shadowEllipse.Visibility = [System.Windows.Visibility]::Collapsed
    [void]$canvas.Children.Add($shadowEllipse)
    $script:WhaleShadows += $shadowEllipse

    $emoteText = New-Object System.Windows.Controls.TextBlock
    $emoteText.FontFamily = if ($script:UiFont) { $script:UiFont } else { New-Object System.Windows.Media.FontFamily('Microsoft YaHei UI') }
    $emoteText.FontSize = 11.0
    $emoteText.Foreground = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(255, 243, 176))
    $emoteText.IsHitTestVisible = $false
    $emoteText.Visibility = [System.Windows.Visibility]::Collapsed
    try {
      [System.Windows.Media.TextOptions]::SetTextFormattingMode($emoteText, [System.Windows.Media.TextFormattingMode]::Display)
      [System.Windows.Media.TextOptions]::SetTextRenderingMode($emoteText, [System.Windows.Media.TextRenderingMode]::Aliased)
    } catch { }
    [System.Windows.Controls.Panel]::SetZIndex($emoteText, 1550)
    [void]$canvas.Children.Add($emoteText)
    $script:IdleEmotes += $emoteText
  }

  # One pixel-font speech bubble per idle visitor seat; shown only while that
  # whale is chatting with a working coworker. Bubbles follow the speaker.
  $script:ChatBubbles = @()
  $script:ChatTexts = @()
  for ($bubbleIdx = 0; $bubbleIdx -lt 6; $bubbleIdx++) {
    $chatBorder = New-Object System.Windows.Controls.Border
    $chatBorder.Width = 96.0
    $chatBorder.Background = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(255, 246, 216))
    $chatBorder.BorderBrush = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(90, 74, 42))
    $chatBorder.BorderThickness = New-Object System.Windows.Thickness(1.5)
    $chatBorder.CornerRadius = New-Object System.Windows.CornerRadius(4)
    $chatBorder.Padding = New-Object System.Windows.Thickness(4, 1, 4, 1)
    $chatBorder.IsHitTestVisible = $false
    $chatTb = New-Object System.Windows.Controls.TextBlock
    $chatTb.Foreground = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(43, 33, 18))
    $chatTb.FontFamily = if ($script:UiFont) { $script:UiFont } else { New-Object System.Windows.Media.FontFamily('Microsoft YaHei UI') }
    $chatTb.FontSize = 11.0
    $chatTb.TextAlignment = [System.Windows.TextAlignment]::Center
    $chatTb.TextWrapping = [System.Windows.TextWrapping]::Wrap
    try {
      [System.Windows.Media.TextOptions]::SetTextFormattingMode($chatTb, [System.Windows.Media.TextFormattingMode]::Display)
      [System.Windows.Media.TextOptions]::SetTextRenderingMode($chatTb, [System.Windows.Media.TextRenderingMode]::Aliased)
    } catch { }
    $chatBorder.Child = $chatTb
    # Small downward tail: the bubble is always centred just above the whale
    # that is currently speaking, so the tip points at that speaker.
    $chatTail = New-Object System.Windows.Shapes.Path
    $chatTail.Data = [System.Windows.Media.Geometry]::Parse('M 0,0 L 5,6 L 10,0 Z')
    $chatTail.Fill = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(255, 246, 216))
    $chatTail.Stroke = New-Object System.Windows.Media.SolidColorBrush([System.Windows.Media.Color]::FromRgb(90, 74, 42))
    $chatTail.StrokeThickness = 1.2
    $chatTail.HorizontalAlignment = [System.Windows.HorizontalAlignment]::Center
    $chatTail.Margin = New-Object System.Windows.Thickness(0, -1, 0, 0)
    $chatTail.IsHitTestVisible = $false
    $chatHost = New-Object System.Windows.Controls.StackPanel
    $chatHost.Width = 96.0
    $chatHost.Orientation = [System.Windows.Controls.Orientation]::Vertical
    $chatHost.IsHitTestVisible = $false
    $chatHost.Visibility = [System.Windows.Visibility]::Collapsed
    [void]$chatHost.Children.Add($chatBorder)
    [void]$chatHost.Children.Add($chatTail)
    [System.Windows.Controls.Panel]::SetZIndex($chatHost, 1600)
    [void]$canvas.Children.Add($chatHost)
    $script:ChatBubbles += $chatHost
    $script:ChatTexts += $chatTb
  }

  # v2.2 extra effects: a tiny emotional icon beside each spoken chat line,
  # plus ambient cooler bubbles and slow dust motes over the office.
  $script:ChatEmoteImgs = @()
  for ($emIdx = 0; $emIdx -lt 6; $emIdx++) {
    $emImg = New-Object System.Windows.Controls.Image
    $emImg.Width = 14.0
    $emImg.Height = 14.0
    $emImg.Stretch = [System.Windows.Media.Stretch]::Fill
    $emImg.IsHitTestVisible = $false
    $emImg.Visibility = [System.Windows.Visibility]::Collapsed
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($emImg, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
    [System.Windows.Controls.Panel]::SetZIndex($emImg, 1590)
    [void]$canvas.Children.Add($emImg)
    $script:ChatEmoteImgs += $emImg
  }
  $ambientBubble = New-Object System.Windows.Controls.Image
  $ambientBubble.Width = 14.0
  $ambientBubble.Height = 14.0
  $ambientBubble.Stretch = [System.Windows.Media.Stretch]::Fill
  $ambientBubble.IsHitTestVisible = $false
  [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($ambientBubble, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
  [System.Windows.Controls.Panel]::SetZIndex($ambientBubble, 3)
  [void]$canvas.Children.Add($ambientBubble)
  $script:AmbientBubbleImg = $ambientBubble
  $script:AmbientDustImgs = @()
  for ($dustIdx = 0; $dustIdx -lt 3; $dustIdx++) {
    $dustImg = New-Object System.Windows.Controls.Image
    $dustImg.Width = 11.0
    $dustImg.Height = 11.0
    $dustImg.Stretch = [System.Windows.Media.Stretch]::Fill
    $dustImg.IsHitTestVisible = $false
    $dustImg.Opacity = 0.5
    [System.Windows.Media.RenderOptions]::SetBitmapScalingMode($dustImg, [System.Windows.Media.BitmapScalingMode]::NearestNeighbor)
    [System.Windows.Controls.Panel]::SetZIndex($dustImg, 4)
    [void]$canvas.Children.Add($dustImg)
    $script:AmbientDustImgs += $dustImg
  }

# ---------------------------------------------------------------------------
# v3.5 draggable workstations: anchors snap to floor tile centres; every
# dependent sprite/hit-box is refreshed through Update-StationLayout.
# ---------------------------------------------------------------------------
function Save-StationPositions {
  try {
    $dir = Split-Path -Parent $script:StationSaveFile
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Force -Path $dir | Out-Null }
    $out = [ordered]@{}
    for ($si = 0; $si -lt 6; $si++) {
      $st = $script:Stations[$si]
      $out['s' + $si] = [ordered]@{ deskX = [double]$st.deskX; deskY = [double]$st.deskY }
    }
    $json = $out | ConvertTo-Json -Depth 4 -Compress
    [System.IO.File]::WriteAllText($script:StationSaveFile, $json, [System.Text.Encoding]::UTF8)
  } catch { Write-PetLog "workstation positions save failed: $($_.Exception.Message)" }
}

function Update-StationLayout([int]$i, [double]$deskX, [double]$deskY) {
  if ($i -lt 0 -or $i -ge 6) { return }
  $prevSt = $script:Stations[$i]
  $prevSeatX = [double]$prevSt.seatX
  $prevSeatY = [double]$prevSt.seatY
  # Remember how far an in-flight enter/exit walk had progressed along the OLD
  # path so it keeps the same fraction of the NEW path after a desk move.
  $prevWalkProgress = -1.0
  $prevSeatBefore = if ($script:Seats) { $script:Seats[$i] } else { $null }
  if ($prevSeatBefore -and $script:PhaseStarts) {
    $pph = [string]$prevSeatBefore.phase
    if ($pph -eq 'in' -or $pph -eq 'out') {
      $pkey = "$i|$($prevSeatBefore.id)|$pph"
      if ($script:PhaseStarts.ContainsKey($pkey)) {
        $oldWalkDur = if ($pph -eq 'in') { [double]$prevSt.enterMs } else { [double]$prevSt.exitMs }
        if ($oldWalkDur -gt 0.0) {
          $prevWalkProgress = [Math]::Max(0.0, [Math]::Min(1.0, ((Get-PetNowMs) - [double]$script:PhaseStarts[$pkey]) / $oldWalkDur))
        }
      }
    }
  }
  Set-StationGeometry $i $deskX $deskY
  $st = $script:Stations[$i]
  Set-StationPathFromDoor $i
  $pts = $st.path
  $total = 0.0
  for ($j = 1; $j -lt $pts.Count; $j++) {
    $total += [Math]::Sqrt([Math]::Pow($pts[$j].x - $pts[$j - 1].x, 2) + [Math]::Pow($pts[$j].y - $pts[$j - 1].y, 2))
  }
  $rev = @()
  for ($j = $pts.Count - 1; $j -ge 0; $j--) { $rev += $pts[$j] }
  $st.total = $total
  $st.enterMs = ($total / 240.0) * 1000.0
  $st.exitMs = ($total / 100.0) * 1000.0
  $st.revPath = $rev
  $dpy = if (($i % 2) -eq 0) { 158.0 } else { 161.0 }
  if ($script:DeskImgs -and $script:DeskImgs.Count -gt $i) {
    $dimg = $script:DeskImgs[$i]
    Set-ImagePosition $dimg ((($st.deskX - 94.0) - $script:CropX) * $script:S) ((($st.deskY - $dpy) - $script:CropY) * $script:S)
    [System.Windows.Controls.Panel]::SetZIndex($dimg, [int][Math]::Round([double]$st.deskY))
  }
  $hb = @{
    L = (($st.seatX - 64.0) - $script:CropX) * $script:S
    T = (($st.seatY - 118.0) - $script:CropY) * $script:S
    W = 128.0 * $script:S
    H = 150.0 * $script:S
  }
  if ($script:HitBoxes -and $script:HitBoxes.Count -gt $i) { $script:HitBoxes[$i] = $hb }
  if ($script:ChairImgs -and $script:ChairImgs.Count -gt $i) {
    $chair = $script:ChairImgs[$i]
    $chairLeft = (($st.seatX - $script:PivotX * $script:WhaleScale) - $script:CropX) * $script:S
    $chairTop = (($st.seatY - $script:PivotY * $script:WhaleScale) - $script:CropY) * $script:S
    Set-ImagePosition $chair $chairLeft $chairTop
    [System.Windows.Controls.Panel]::SetZIndex($chair, ([int][Math]::Round([double]$st.seatZ) - 1))
  }
  if ($script:OverlayImgs -and $script:OverlayImgs.Count -gt $i) {
    $ov = $script:OverlayImgs[$i]
    $ovLeft = (($st.monX - 40.0) - $script:CropX) * $script:S
    $ovTop = (($st.monY - 45.0) - $script:CropY) * $script:S
    Set-ImagePosition $ov $ovLeft $ovTop
    [System.Windows.Controls.Panel]::SetZIndex($ov, [int][Math]::Round([double]$st.seatZ) + 10)
  }
  if ($script:SubFloorOffsets -and $script:SubBaseX -and $script:SubBaseY) {
    for ($j = 0; $j -lt $script:SubFloorOffsets.Count; $j++) {
      $idx = $i * $script:SubFloorOffsets.Count + $j
      if ($idx -lt $script:SubBaseX.Count) {
        $so = $script:SubFloorOffsets[$j]
        $script:SubBaseX[$idx] = [double]$st.seatX + [double]$so.x
        $script:SubBaseY[$idx] = [double]$st.seatY + [double]$so.y
        if ($script:SubImgs -and $script:SubImgs.Count -gt $idx) {
          [System.Windows.Controls.Panel]::SetZIndex($script:SubImgs[$idx], [int][Math]::Round([double]$st.seatZ + [double]$so.y))
        }
      }
    }
  }
  # Dragging a workstation must move the seated whale, its hat and its
  # state bubbles in the same frame as the desk; otherwise they trail one
  # 40ms tick behind and look detached while dragging.
  $seatNow = $script:Seats[$i]
  if ($seatNow -and ([string]$seatNow.phase -eq 'at' -or [string]$seatNow.phase -eq 'linger')) {
    $shiftX = ([double]$st.seatX - $prevSeatX) * $script:S
    $shiftY = ([double]$st.seatY - $prevSeatY) * $script:S
    if ([Math]::Abs($shiftX) -gt 0.0001 -or [Math]::Abs($shiftY) -gt 0.0001) {
      $zSeat = [int][Math]::Round([double]$st.seatZ)
      foreach ($pair in @(@($script:WhaleImgs, $i, $zSeat), @($script:HatImgs, $i, $zSeat))) {
        $arr = $pair[0]
        if ($arr -and $arr.Count -gt [int]$pair[1]) {
          $im = $arr[[int]$pair[1]]
          if ($im -and $im.Visibility -eq [System.Windows.Visibility]::Visible) {
            $cl = [System.Windows.Controls.Canvas]::GetLeft($im)
            $ct = [System.Windows.Controls.Canvas]::GetTop($im)
            if (-not [double]::IsNaN($cl) -and -not [double]::IsNaN($ct)) {
              [System.Windows.Controls.Canvas]::SetLeft($im, $cl + $shiftX)
              [System.Windows.Controls.Canvas]::SetTop($im, $ct + $shiftY)
              [System.Windows.Controls.Panel]::SetZIndex($im, $zSeat)
            }
          }
        }
      }
      foreach ($arr in @($script:BubbleImgs, $script:DotImgs)) {
        if ($arr -and $arr.Count -gt $i) {
          $im = $arr[$i]
          if ($im -and $im.Visibility -eq [System.Windows.Visibility]::Visible) {
            $cl = [System.Windows.Controls.Canvas]::GetLeft($im)
            $ct = [System.Windows.Controls.Canvas]::GetTop($im)
            if (-not [double]::IsNaN($cl) -and -not [double]::IsNaN($ct)) {
              [System.Windows.Controls.Canvas]::SetLeft($im, $cl + $shiftX)
              [System.Windows.Controls.Canvas]::SetTop($im, $ct + $shiftY)
            }
          }
        }
      }
    }
  }
  # Retarget journeys that were heading to/from this desk so a freshly moved
  # workstation never leaves a whale walking to its old anchor.
  if ($script:Seats) {
    $seatSync = $script:Seats[$i]
    $nowSync = Get-PetNowMs
    if ($seatSync) {
      $phSync = [string]$seatSync.phase
      if (($phSync -eq 'in' -or $phSync -eq 'out') -and $prevWalkProgress -ge 0.0) {
        $syncKey = "$i|$($seatSync.id)|$phSync"
        $newWalkDur = if ($phSync -eq 'in') { [double]$st.enterMs } else { [double]$st.exitMs }
        if ($script:PhaseStarts) { $script:PhaseStarts[$syncKey] = $nowSync - $prevWalkProgress * $newWalkDur }
      } elseif ($phSync -eq 'return' -and $script:IdleTrips -and $script:IdleTrips.ContainsKey($i)) {
        $retTrip = $script:IdleTrips[$i]
        if ($retTrip -and [string]$retTrip.mode -eq 'return') {
          $curRet = Get-IdleTripCurrentPos $i $nowSync
          $goalRet = Get-IdleNodePoint "s$i"
          if ($curRet -and $goalRet) {
            $retPts = @(@{ x = [double]$curRet.x; y = [double]$curRet.y }, @{ x = [double]$goalRet.x; y = [double]$goalRet.y })
            $retTrip.points = $retPts
            $retTrip.total = Get-PathTotal $retPts
            $retTrip.startedAt = $nowSync
            $retTrip.duration = [Math]::Max(150.0, ([double]$retTrip.total / [double]$script:IdleReturnSpeed) * 1000.0)
          }
        }
      }
    }
  }
}

function Get-DeskAtPoint([System.Windows.Point]$point) {
  $nx = $point.X / $script:S + $script:CropX
  $ny = $point.Y / $script:S + $script:CropY
  $best = -1
  $bestY = -1e9
  for ($i = 0; $i -lt 6; $i++) {
    $st = $script:Stations[$i]
    if (-not $st) { continue }
    # Desks are drawn behind whales/chairs; pick the front-most desk (largest Y).
    if ($nx -ge ([double]$st.deskX - 88.0) -and $nx -le ([double]$st.deskX + 88.0) -and $ny -ge ([double]$st.deskY - 150.0) -and $ny -le ([double]$st.deskY + 24.0)) {
      if ([double]$st.deskY -gt $bestY) { $bestY = [double]$st.deskY; $best = $i }
    }
  }
  return $best
}

function Test-StationAnchor([int]$i, [double]$x, [double]$y) {
  # Bounds: desk sprite and whale/chair must stay inside the 1344x756 room crop.
  if ($x -lt 284.0 -or $x -gt 1080.0 -or $y -lt 360.0 -or $y -gt 684.0) { return $false }
  if (($x - 92.0) -lt 156.0 -or ($x + 92.0) -gt 1188.0) { return $false }
  $sx = $x - 62.0
  $sy = $y - 4.0
  if (($sx - 86.0) -lt 156.0 -or ($sx + 86.0) -gt 1188.0) { return $false }
  if (($sy - 130.0) -lt 0.0 -or ($sy + 20.0) -gt 756.0) { return $false }
  # Door clearance: keep the entrance + approach free for all whales.
  if ([Math]::Sqrt([Math]::Pow($x - 455.0, 2) + [Math]::Pow($y - 360.0, 2)) -lt 165.0) { return $false }
  if ([Math]::Sqrt([Math]::Pow($sx - 455.0, 2) + [Math]::Pow($sy - 360.0, 2)) -lt 150.0) { return $false }
  # Other workstations: avoid overlapping rows and keep vertical spacing for Z order.
  for ($j = 0; $j -lt 6; $j++) {
    if ($j -eq $i) { continue }
    $o = $script:Stations[$j]
    if ([Math]::Abs($x - [double]$o.deskX) -lt 150.0 -and [Math]::Abs($y - [double]$o.deskY) -lt 82.0) { return $false }
  }
  $candFoot = @(Get-StationFootprintSlots $i $x $y 9)
  if ($candFoot.Count -eq 0) { return $false }
  $used = @{}
  for ($j = 0; $j -lt 6; $j++) {
    if ($j -eq $i) { continue }
    $o = $script:Stations[$j]
    $oft = @(Get-StationFootprintSlots $j ([double]$o.deskX) ([double]$o.deskY) 1)
    if ($oft.Count -eq 0) {
      $oft = @((Get-NearestTileIndexRaw ([double]$o.deskX) ([double]$o.deskY)), (Get-NearestTileIndexRaw ([double]$o.seatX) ([double]$o.seatY)))
    }
    foreach ($fs in $oft) { $used[[int]$fs] = $true }
  }
  if ($script:PropImgs -and $script:PropState) {
    foreach ($propId in $script:PropOrder) {
      $img = $script:PropImgs[$propId]
      if (-not $img -or [string]$img.Visibility -ne 'Visible') { continue }
      $pst = $script:PropState[$propId]
      if (-not $pst) { continue }
      foreach ($fs in @(Get-PropFootprintSlots $propId ([int]$pst.slot) ([bool]$pst.flip))) { $used[[int]$fs] = $true }
    }
  }
  foreach ($fs in $candFoot) { if ($used.ContainsKey([int]$fs)) { return $false } }
  return $true
}

function Find-NearestStationAnchor([int]$i, [double]$wantX, [double]$wantY) {
  $best = -1
  $bestD = [double]::MaxValue
  for ($si = 0; $si -lt $script:PlacementSlots.Count; $si++) {
    $sp = $script:PlacementSlots[$si]
    $x = [double]$sp.x
    $y = [double]$sp.y
    if (-not (Test-StationAnchor $i $x $y)) { continue }
    $dx = $x - $wantX
    $dy = $y - $wantY
    $d = $dx * $dx + $dy * $dy
    if ($d -lt $bestD) { $bestD = $d; $best = $si }
  }
  return $best
}

  $window.ContextMenu = $null
  $menu = New-Object System.Windows.Controls.ContextMenu
  if ($script:ContextMenuTemplate) { $menu.Template = $script:ContextMenuTemplate }
  if ($script:UiFont) { $menu.FontFamily = $script:UiFont; $menu.FontSize = 13.0 }
  try {
    [System.Windows.Media.TextOptions]::SetTextFormattingMode($menu, [System.Windows.Media.TextFormattingMode]::Display)
    [System.Windows.Media.TextOptions]::SetTextRenderingMode($menu, [System.Windows.Media.TextRenderingMode]::Aliased)
  } catch { }
  $menuTheme = New-Object System.Windows.Controls.MenuItem
  $menuTheme.Header = '主题'
  if ($script:UiFont) { $menuTheme.FontFamily = $script:UiFont }
  if ($script:MenuTemplate) { $menuTheme.Template = $script:MenuTemplate }
  $script:ThemeMenuEntries = @()
  # NOTE: never name this loop variable $themeChoice: PowerShell variable names
  # are case-insensitive, so it would alias $script:ThemeChoice and make every
  # row compare equal to the active theme (all checked / all starred).
  foreach ($choiceKey in @('auto', 'default', 'christmas', 'lunar_new_year', 'halloween', 'mid_autumn', 'valentine', 'sakura_spring')) {
    $themeItem = New-Object System.Windows.Controls.MenuItem
    if ($script:UiFont) { $themeItem.FontFamily = $script:UiFont }
    if ($script:MenuTemplate) { $themeItem.Template = $script:MenuTemplate }
    $themeLabel = [string]$script:ThemeLabels[$choiceKey]
    $themeMark = if ($choiceKey -eq $script:ThemeChoice) { '* ' } else { '  ' }
    $themeItem.Header = $themeMark + $themeLabel
    $themeItem.Tag = $choiceKey
    $themeItem.Add_Click({
      param($sender, $evt)
      Set-PetThemeChoice ([string]$sender.Tag)
    })
    [void]$menuTheme.Items.Add($themeItem)
    $script:ThemeMenuEntries += @{ item = $themeItem; choice = $choiceKey; label = $themeLabel }
  }
  [void]$menu.Items.Add($menuTheme)
  $menuDecor = New-Object System.Windows.Controls.MenuItem
  if ($script:UiFont) { $menuDecor.FontFamily = $script:UiFont }
  if ($script:MenuTemplate) { $menuDecor.Template = $script:MenuTemplate }
  $menuDecor.Header = '装修模式'
  $menuDecor.Add_Click({ Set-DecorMode (-not $script:DecorMode) })
  $script:DecorMenuItem = $menuDecor
  [void]$menu.Items.Add($menuDecor)
  $menuResetProps = New-Object System.Windows.Controls.MenuItem
  if ($script:UiFont) { $menuResetProps.FontFamily = $script:UiFont }
  if ($script:MenuTemplate) { $menuResetProps.Template = $script:MenuTemplate }
  $menuResetProps.Header = '摆件归位'
  $menuResetProps.Visibility = [System.Windows.Visibility]::Collapsed
  $menuResetProps.Add_Click({ Reset-PropPositions })
  $script:ResetPropsMenuItem = $menuResetProps
  [void]$menu.Items.Add($menuResetProps)
  $menuResetStations = New-Object System.Windows.Controls.MenuItem
  if ($script:UiFont) { $menuResetStations.FontFamily = $script:UiFont }
  if ($script:MenuTemplate) { $menuResetStations.Template = $script:MenuTemplate }
  $menuResetStations.Header = '工位归位'
  $menuResetStations.Visibility = [System.Windows.Visibility]::Collapsed
  $menuResetStations.Add_Click({
    for ($ri = 0; $ri -lt 6; $ri++) {
      $rst = $script:Stations[$ri]
      Update-StationLayout $ri ([double]$rst.defaultDeskX) ([double]$rst.defaultDeskY)
    }
    Update-DynamicOccupiedSlots
    Resolve-PropCollisions
    Update-PropVisuals
    Update-SlotVisuals
    Save-StationPositions
    Write-PetLog 'workstations reset to defaults'
  })
  $script:ResetStationsMenuItem = $menuResetStations
  [void]$menu.Items.Add($menuResetStations)
  $menuBack = New-Object System.Windows.Controls.MenuItem
  if ($script:UiFont) { $menuBack.FontFamily = $script:UiFont }
  if ($script:MenuTemplate) { $menuBack.Template = $script:MenuTemplate }
  $menuBack.Header = '回到右下角'
  $menuBack.Add_Click({ Reset-PetPosition })
  $menuQuit = New-Object System.Windows.Controls.MenuItem
  if ($script:UiFont) { $menuQuit.FontFamily = $script:UiFont }
  if ($script:MenuTemplate) { $menuQuit.Template = $script:MenuTemplate }
  $menuQuit.Header = '收起桌宠（托盘）'
  $menuQuit.Add_Click({ Hide-PetToTray })
  [void]$menu.Items.Add($menuBack)
  [void]$menu.Items.Add($menuQuit)
  $window.ContextMenu = $menu

  $window.Add_SourceInitialized({
    Write-PetLog 'per-pixel alpha layered window ready'
  })

  $window.Add_MouseLeftButtonDown({
    param($s, $e)
    $script:Down = $true
    $script:Dragging = $false
    $local = $e.GetPosition($script:Window)
    $script:DownLocal = $local
    $script:DownScreen = $script:Window.PointToScreen($local)
    $script:DownLeft = [double]$script:Window.Left
    $script:DownTop = [double]$script:Window.Top
    $script:PropDragId = ''
    $script:PropDragging = $false
    $script:DeskDragId = -1
    $script:DeskDragging = $false
    $script:DeskDragOffX = 0.0
    $script:DeskDragOffY = 0.0
    $script:StationValidSlots = @()
    $script:StationTargetSlots = @()
    try {
      # Only 装修模式 captures props/workstations. In normal mode they must never
      # swallow the press: dragging over one moves the whole pet window and a
      # plain click falls through to the whale seat behind it.
      if ($script:DecorMode) {
        $hitProp = Get-PropAtPoint $local
        if ($hitProp) {
          $script:PropDragId = $hitProp
          $pp = $script:PropState[$hitProp]
          $nx = ($local.X / $script:S) + $script:CropX
          $ny = ($local.Y / $script:S) + $script:CropY
          $script:PropDragOffX = $nx - [double]$pp.x
          $script:PropDragOffY = $ny - [double]$pp.y
        } else {
          # Props have priority; otherwise grab the front-most desk.
          $hitDesk = Get-DeskAtPoint $local
          if ($hitDesk -ge 0) {
            $script:DeskDragId = [int]$hitDesk
            $ds = $script:Stations[$hitDesk]
            $nx = ($local.X / $script:S) + $script:CropX
            $ny = ($local.Y / $script:S) + $script:CropY
            $script:DeskDragOffX = $nx - [double]$ds.deskX
            $script:DeskDragOffY = $ny - [double]$ds.deskY
          }
        }
      }
    } catch { }
    [void][System.Windows.Input.Mouse]::Capture($script:Window)
    if ($script:TipBorder) { $script:TipBorder.Visibility = [System.Windows.Visibility]::Collapsed }
    $e.Handled = $true
  })

  $window.Add_KeyDown({
    param($s, $e)
    if ($e.Key -eq [System.Windows.Input.Key]::Escape -and $script:DecorMode) {
      Set-DecorMode $false
      $e.Handled = $true
    }
  })

  $window.Add_MouseMove({
    param($s, $e)
    if (-not $script:Down) {
      try {
        $hoverPos = $e.GetPosition($script:Window)
        $hoverSeat = Get-HoverSeat $hoverPos
        $hoverProp = Get-PropAtPoint $hoverPos
        $hoverDesk = -1
        if ($script:DecorMode -and -not $hoverProp) { $hoverDesk = Get-DeskAtPoint $hoverPos }
        $hoverCursor = if ($hoverSeat -ge 0 -or ($script:DecorMode -and ($hoverProp -or $hoverDesk -ge 0))) { [System.Windows.Input.Cursors]::Hand } else { $null }
        if ($script:Window.Cursor -ne $hoverCursor) { $script:Window.Cursor = $hoverCursor }
      } catch { }
      return
    }
    $local = $e.GetPosition($script:Window)
    if ($script:DeskDragId -ge 0 -and -not $script:PropDragId) {
      if (-not $script:DecorMode) { $e.Handled = $true; return }
      $dId = [int]$script:DeskDragId
      $nx = ($local.X / $script:S) + $script:CropX
      $ny = ($local.Y / $script:S) + $script:CropY
      $wantDeskX = $nx - [double]$script:DeskDragOffX
      $wantDeskY = $ny - [double]$script:DeskDragOffY
      $stNow = $script:Stations[$dId]
      if (-not $script:DeskDragging) {
        if (([Math]::Abs($wantDeskX - [double]$stNow.deskX) -gt 2.0) -or ([Math]::Abs($wantDeskY - [double]$stNow.deskY) -gt 2.0)) {
          $script:DeskDragging = $true
          $script:Dragging = $true
        }
      }
      if ($script:DeskDragging) {
        if (-not $script:StationValidSlots -or $script:StationValidSlots.Count -eq 0) {
          # All floor tiles bold-green = valid anchors for this workstation's 3x3 block.
          $validList = New-Object System.Collections.ArrayList
          for ($vsi = 0; $vsi -lt $script:PlacementSlots.Count; $vsi++) {
            $vsp = $script:PlacementSlots[$vsi]
            if (Test-StationAnchor $dId ([double]$vsp.x) ([double]$vsp.y)) { [void]$validList.Add($vsi) }
          }
          $script:StationValidSlots = @($validList.ToArray())
        }
        $targetSlot = Find-NearestStationAnchor $dId $wantDeskX $wantDeskY
        if ($targetSlot -ge 0) {
          $tsp = $script:PlacementSlots[$targetSlot]
          $script:StationTargetSlots = @(Get-StationFootprintSlots $dId ([double]$tsp.x) ([double]$tsp.y) 1)
          if (([Math]::Abs([double]$tsp.x - [double]$stNow.deskX) -gt 0.01) -or ([Math]::Abs([double]$tsp.y - [double]$stNow.deskY) -gt 0.01)) {
            Update-StationLayout $dId ([double]$tsp.x) ([double]$tsp.y)
            Update-DynamicOccupiedSlots
            # Let active sub-whales / seated followers re-anchor immediately.
            $script:Dragging = $true
          }
          Update-SlotVisuals
        }
      }
      $e.Handled = $true
      return
    }
    if ($script:PropDragId) {
      # PropDragId is only ever set inside 装修模式 (see MouseLeftButtonDown).
      $dragId = [string]$script:PropDragId
      $nx = ($local.X / $script:S) + $script:CropX
      $ny = ($local.Y / $script:S) + $script:CropY
      $wantX = $nx - [double]$script:PropDragOffX
      $wantY = $ny - [double]$script:PropDragOffY
      if (-not $script:PropDragging) {
        if (([Math]::Abs($wantX - [double]$script:PropState[$dragId].x) -gt 2.0) -or ([Math]::Abs($wantY - [double]$script:PropState[$dragId].y) -gt 2.0)) {
          $script:PropDragging = $true
          $script:Dragging = $true
        }
      }
      if ($script:PropDragging) {
        # Snap the dragged prop's ground anchor to the nearest free floor tile.
        $target = Find-NearestFreeSlot $wantX $wantY $dragId
        if ($target -ge 0) {
          $sp = $script:PlacementSlots[$target]
          $script:PropState[$dragId].slot = $target
          $script:PropState[$dragId].x = [double]$sp.x
          $script:PropState[$dragId].y = [double]$sp.y
          $script:SlotTarget = $target
          Update-PropVisual $dragId
          Update-SlotVisuals
        }
      }
      $e.Handled = $true
      return
    }
    $screen = $script:Window.PointToScreen($local)
    $dx = $screen.X - $script:DownScreen.X
    $dy = $screen.Y - $script:DownScreen.Y
    if (-not $script:Dragging -and ([Math]::Abs($dx) -gt 4 -or [Math]::Abs($dy) -gt 4)) {
      $script:Dragging = $true
    }
    if ($script:Dragging) {
      $dpi = Get-DpiScale
      $script:Window.Left = $script:DownLeft + ($dx / $dpi.X)
      $script:Window.Top = $script:DownTop + ($dy / $dpi.Y)
    }
    $e.Handled = $true
  })

  $window.Add_MouseLeftButtonUp({
    param($s, $e)
    try {
      if (-not $script:Down) { return }
      $wasDragging = $script:Dragging
      $wasPropDragging = $script:PropDragging
      $dragId = [string]$script:PropDragId
      $deskDragId = [int]$script:DeskDragId
      $wasDeskDragging = $script:DeskDragging
      $downLocal = $script:DownLocal
      $script:Down = $false
      $script:Dragging = $false
      $script:PropDragging = $false
      $script:PropDragId = ''
      $script:DeskDragId = -1
      $script:DeskDragging = $false
      try { $script:Window.ReleaseMouseCapture() } catch { }
      if ($deskDragId -ge 0) {
        if ($wasDeskDragging) {
          Update-DynamicOccupiedSlots
          Save-StationPositions
          $dst = $script:Stations[$deskDragId]
          Write-PetLog "station moved id=$deskDragId desk=$([Math]::Round([double]$dst.deskX,1)),$([Math]::Round([double]$dst.deskY,1))"
        }
        $script:SlotTarget = -1
        $script:StationValidSlots = @()
        $script:StationTargetSlots = @()
        Update-SlotVisuals
      } elseif ($dragId) {
        if ($script:DecorMode) {
          if ($wasPropDragging) {
            Save-PropPositions
            Sync-IdleDrinkTrips $dragId (Get-PetNowMs)
          } else {
            # A simple click on a prop inside 装修模式 toggles mirror symmetry.
            $propSlot = $script:PropState[$dragId]
            if ($propSlot) {
              $propSlot.flip = -not [bool]$propSlot.flip
              # Footprint mirrors with the sprite; if the flipped footprint now
              # clashes with a fixed/other tile, Resolve moves it to a free anchor.
              Resolve-PropCollisions
              Update-PropVisuals
              Update-SlotVisuals
              Save-PropPositions
              Write-PetLog "prop flip=$($propSlot.flip) id=$dragId"
            }
          }
        }
        $script:SlotTarget = -1
        Update-SlotVisuals
      } elseif ($wasDragging) {
        Save-Position
      } else {
        $hit = Get-HoverSeat $downLocal
        if ($hit -ge 0) {
          $seat = $script:Seats[$hit]
          if ($seat) {
            Write-PetLog "pet clicked seat=$hit session=$($seat.id)"
            Open-Session ([string]$seat.id)
          }
        }
      }
      $e.Handled = $true
    } catch {
      Write-PetLog "mouse up error: $($_.Exception.Message)"
    }
  })

  $window.Add_Closing({
    param($s, $e)
    Save-Position
    Write-PetLog 'window closing'
  })

  $pos = Load-Position
  $window.Left = $pos.Left
  $window.Top = $pos.Top

  $script:Timer = New-Object System.Windows.Threading.DispatcherTimer
  $script:Timer.Interval = [TimeSpan]::FromMilliseconds(40)
  $script:Timer.Add_Tick({
    try {
      Read-StateFile
      Update-Simulation
    } catch {
      $nowErr = Get-Date
      if (-not $script:LastErrorLog -or ($nowErr - $script:LastErrorLog).TotalSeconds -gt 5) {
        $script:LastErrorLog = $nowErr
        Write-PetLog "tick error: $($_.Exception.ToString())"
      }
    }
  })

  if ($DebugRenderPath) {
    Write-PetLog "debug render to $DebugRenderPath"
    Read-StateFile
    $script:LastTickMs = $script:Watch.Elapsed.TotalMilliseconds
    if ($DebugTravel) { $script:Hydrated = $true }
    $debugNow = if ($DebugNowMs -ge 0.0) { $DebugNowMs } else { $script:Watch.Elapsed.TotalMilliseconds + $script:ClockOffsetMs }
    Update-Simulation -NowOverride $debugNow
    if ($DebugTravel) {
      Update-DoorAnimation ($script:Watch.Elapsed.TotalMilliseconds + 250.0)
      Update-Simulation
    }
    if ($DebugLeaveAtMs -ge 0.0) {
      # Test hook: take a snapshot after every sub-agent has finished, then
      # advance the clock by DebugLeaveAtMs. Step through the done -> exit
      # transition at SubDoneMs so a single large jump still starts exit_run
      # at the proper moment.
      foreach ($sessionItem in $script:Sessions) { $sessionItem.subagents = @() }
      Update-Simulation -NowOverride $debugNow
      if ($DebugLeaveAtMs -gt 0.0) {
        $stepDone = if ($DebugLeaveAtMs -gt $script:SubDoneMs) { $script:SubDoneMs } else { $DebugLeaveAtMs }
        Update-Simulation -NowOverride ($debugNow + $stepDone)
        if ($DebugLeaveAtMs -gt $stepDone) {
          Update-Simulation -NowOverride ($debugNow + $DebugLeaveAtMs)
        }
      }
      # Let the sliding door finish closing after the last exit_run so the
      # final frame can be compared pixel-for-pixel with a no-sub baseline.
      Update-Simulation -NowOverride ($debugNow + $DebugLeaveAtMs + 200.0)
    }
    if ($DebugIdleAfterMs -ge 0.0) {
      # Test hook: turn every demo session idle, let the 20s cooldown elapse
      # in 200ms ticks, then advance DebugIdleAfterMs into the idle excursion.
      # Optional DebugIdleWorkingIds keeps those sessions working/seated so
      # chat-to-a-busy-coworker episodes can be rendered in isolation.
      $keepWorking = @($DebugIdleWorkingIds -split ',' | Where-Object { $_ -ne '' })
      foreach ($sessionItem in $script:Sessions) {
        if ($keepWorking -contains [string]$sessionItem.id) { $sessionItem.state = 'running' } else { $sessionItem.state = 'idle' }
      }
      $script:ActiveIds = @($keepWorking)
      Update-Simulation -NowOverride $debugNow
      $idleSteps = [int][Math]::Ceiling($DebugIdleAfterMs / 200.0)
      for ($step = 1; $step -le $idleSteps; $step++) {
        Update-Simulation -NowOverride ($debugNow + $step * 200.0)
      }
    }
    if ($DebugDecorMode) { Set-DecorMode $true }
    $canvas.Measure((New-Object System.Windows.Size($script:W, $script:H)))
    $canvas.Arrange((New-Object System.Windows.Rect(0, 0, $script:W, $script:H)))
    $canvas.UpdateLayout()
    $rtb = New-Object System.Windows.Media.Imaging.RenderTargetBitmap(1039, 756, 384, 384, [System.Windows.Media.PixelFormats]::Pbgra32)
    $rtb.Render($canvas)
    $encoder = New-Object System.Windows.Media.Imaging.PngBitmapEncoder
    [void]$encoder.Frames.Add([System.Windows.Media.Imaging.BitmapFrame]::Create($rtb))
    $stream = [System.IO.File]::Create($DebugRenderPath)
    try { $encoder.Save($stream) } finally { $stream.Close() }
    Write-PetLog 'debug render done'
    exit 0
  }

  # System-tray entry: the desk pet can be tucked away and reopened from the
  # notification area at any time (the bridge keeps running while hidden).
  try {
    Add-Type -AssemblyName System.Windows.Forms
    Add-Type -AssemblyName System.Drawing
    $tray = New-Object System.Windows.Forms.NotifyIcon
    $trayIconPath = Join-Path $AssetsDir 'whale-tray.ico'
    if (Test-Path -LiteralPath $trayIconPath) {
      $tray.Icon = New-Object System.Drawing.Icon($trayIconPath)
    } else {
      $tray.Icon = [System.Drawing.SystemIcons]::Application
    }
    $tray.Text = '鲸鱼工位 · 点击重新打开'
    $trayMenu = New-Object System.Windows.Forms.ContextMenuStrip
    $trayFont = $null
    try {
      $gdiFontFile = Join-Path (Join-Path $AssetsDir 'fonts') 'fusion-pixel-12px-proportional-sc.ttf'
      if (Test-Path -LiteralPath $gdiFontFile) {
        $pfc = New-Object System.Drawing.Text.PrivateFontCollection
        $pfc.AddFontFile($gdiFontFile)
        if ($pfc.Families.Count -gt 0) {
          $trayFont = New-Object System.Drawing.Font($pfc.Families[0], 12.0, [System.Drawing.FontStyle]::Regular, [System.Drawing.GraphicsUnit]::Pixel)
          $script:TrayPfc = $pfc
        }
      }
    } catch { }
    $trayShow = New-Object System.Windows.Forms.ToolStripMenuItem
    $trayShow.Text = '显示鲸鱼工位'
    if ($trayFont) { $trayShow.Font = $trayFont }
    $trayShow.Add_Click({ Show-PetFromTray })
    $trayBack = New-Object System.Windows.Forms.ToolStripMenuItem
    $trayBack.Text = '回到右下角'
    if ($trayFont) { $trayBack.Font = $trayFont }
    $trayBack.Add_Click({ Reset-PetPosition; Show-PetFromTray })
    $traySep = New-Object System.Windows.Forms.ToolStripSeparator
    $trayExit = New-Object System.Windows.Forms.ToolStripMenuItem
    $trayExit.Text = '退出桌宠（彻底）'
    if ($trayFont) { $trayExit.Font = $trayFont }
    $trayExit.Add_Click({ Close-Pet })
    [void]$trayMenu.Items.Add($trayShow)
    [void]$trayMenu.Items.Add($trayBack)
    [void]$trayMenu.Items.Add($traySep)
    [void]$trayMenu.Items.Add($trayExit)
    $tray.ContextMenuStrip = $trayMenu
    $tray.Add_MouseClick({
      param($sender, $e)
      if ($e.Button -eq [System.Windows.Forms.MouseButtons]::Left) { Show-PetFromTray }
    })
    $tray.Visible = $true
    $script:TrayIcon = $tray
    $script:TrayMenu = $trayMenu
    $script:Window.Add_Closed({ Remove-TrayIcon })
    Write-PetLog 'tray icon ready'
  } catch { Write-PetLog "tray icon init failed: $($_.Exception.Message)" }

  Write-PetLog 'showing window'
  $window.Show()
  $script:Timer.Start()
  $app.Run() | Out-Null
  Write-PetLog 'dispatcher exited'
} catch {
  Write-PetLog "FATAL: $($_.Exception.ToString())"
  Write-PetLog "STACK: $($_.ScriptStackTrace)"
  exit 1
}
