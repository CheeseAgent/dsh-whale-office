# dsh-whale-office 交互 / UI 规格（Go + Win32 迁移）

> **取证基线**：`plugins/dsh-whale-office`，`HEAD = bee4e53`，分析时工作区 `pet/desktop-pet-modular.ps1` 已有未提交改动（`git diff --stat`：104 insertions，4603 行）。  
> **行号口径**：除非另注，均指 **18:30 快照**（4603 行，mtime 18:30:45，已包含工作区里已落下的 P0-1/P0-3 类改动）；函数名同时给出，便于并发改动后按名定位。`tests/pet-tests.ps1:51` 实际测的是旧脚本 `pet/desktop-pet.ps1`，不是本文件分析的 `desktop-pet-modular.ps1`（详见 §8）。
> 文中“原生坐标”指办公室底图 `1344×756` 像素；窗口逻辑坐标（WPF DIP）见 §0。

---

## 0. 画布、缩放与坐标系

| 常量 | 值 | 位置 |
|---|---|---|
| 房间底图 | `1344×756` RGBA，7 张主题背景（`room_empty_*.png`） | `desktop-pet-modular.ps1:45-53` |
| 窗口裁切区 | `CropX=152, CropY=0, CropW=1039, CropH=756` | `:35-38` |
| 缩放 | `S=0.25` | `:34` |
| 窗口逻辑尺寸 | `W=259.75, H=189.0`（DIP；`1039*0.25=259.75, 756*0.25=189`） | `:32-33` |
| 鲸鱼 | `WhaleScale=4.4`，40×40 帧，锚点（枢轴）`(20,32)`；显示 176×176 原生 ×0.25=44×44 DIP | `:39-41` |
| 特效 | `EffectSize=16, EffectScale=3.5` → 显示 56×56 原生（14×14 DIP） | `:42-43` |
| 子鲸鱼 | 28×24 帧，`SubScale=3.4`，pivot `(14,18)`；4 个落点相对座位：`(-56,20),(54,18),(-38,44),(40,42)` | `:84-105` |

换算（`Get-PropAtPoint` `:1084-1102`、`Get-DeskAtPoint` `:4074-4088`、`Get-PropVisual` `:1031-1078`）：
- 窗口本地 DIP → 原生：`nx = local.X / S + CropX = local.X*4 + 152`，`ny = local.Y*4`。
- 原生 → 画布 DIP：`x = (native.x - 152) * 0.25`，`y = native.y * 0.25`；贴图左上角用 `(nativeX - pivotX*scale - CropX)*S` 等。
- Win32/Go 建议以 **原生 1039×756 坐标**做全部布局/命中/仿真，仅渲染/输入边界乘 `S*DPI`；窗口客户区物理像素 `= round(259.75*DPI_S)` 或按窗口 rect 缩放。不要混用 DIP 与原生。

WPF 窗口属性（`window` 构造 `:3356-3383`）：`WindowStyle=None`、`ResizeMode=NoResize`、`AllowsTransparency=true`、背景 Transparent、`Topmost=true`、`ShowInTaskbar=false`、`ShowActivated=false`、`UseLayoutRounding=true`、`SnapsToDevicePixels=true`，标题 `DSH Whale Pet`；逐像素 alpha 分层窗口（`SourceInitialized` 日志 `per-pixel alpha layered window ready`）。**Go 用 `WS_POPUP | WS_EX_LAYERED | WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE` + `UpdateLayeredWindow`（32bpp 预乘 BGRA）**，不要调用 `SetWindowRgn`（脚本 `Apply-OfficeRegion` `:3189-3200` 仍有定义但未被调用，`Test-InteractivePoint` 也未接线）。`W` 为 DIP，Win32 需按 `GetDpiForWindow` 把 `W/H` 乘 DPI 得到物理窗口尺寸；`W/H` 在 load position 和 hitbox 中均按 DIP 使用。

---

## 1. 摆件（`props_v32`，8 个）

### 1.1 定义表（`$script:PropDefs` `:376-411`，取值/图片尺寸已核对）

| id | kind / theme | 中文 label | PNG（`pet/props_v32/`，实际像素） | width×height | pivot (X,Y) | scale | defaultSlot → 坐标（0-based） | interact 偏移 / 文案 |
|---|---|---|---|---|---:|---:|---|---|
| `water_cooler` | facility / — | 饮水机 | `prop_water_cooler.png`（68×126） | 68×126 | (34,113) | 1.0 | **8** → (1111.5, 492.2) | `(-48,+16)`；drinkLabel 接水中 / walkLabel 去接水中 |
| `coffee_machine` | facility / — | 咖啡机 | `prop_coffee_machine.png`（94×126） | 94×126 | (47,113) | 1.0 | **27** → (554.5, 378.8) | `(-52,+16)`；喝咖啡中 / 去喝咖啡 |
| `christmas_tree` | holiday / `christmas` | 圣诞树 | `prop_christmas_tree.png`（92×134） | 92×134 | (46,123) | 1.0 | **60** → (278.5, 460.8) | — |
| `kumquat_tree` | holiday / `lunar_new_year` | 年橘盆栽 | `prop_kumquat_tree.png`（94×120） | 94×120 | (47,109) | 1.0 | **60** → (278.5, 460.8) | — |
| `jack_o_lantern` | holiday / `halloween` | 南瓜灯 | `prop_jack_o_lantern.png`（78×70） | 78×70 | (39,59) | 1.0 | **60** → (278.5, 460.8) | — |
| `mooncakes_table` | holiday / `mid_autumn` | 月饼茶几 | `prop_mooncakes_table.png`（139×102） | 139×102 | (69.5,89) | 1.0 | **61** → (334.5, 488.8)；`footprint=[{dx:-55.5,dy:-27.75}]`，**实际会冲突重排到 slot 71 (335.5,544.2)**，见 §1.4 | — |
| `rose_bouquet` | holiday / `valentine` | 玫瑰花瓶 | `prop_rose_bouquet.png`（92×106） | 92×106 | (46,93) | 1.0 | **60** → (278.5, 460.8) | — |
| `sakura_bonsai` | holiday / `sakura_spring` | 樱花盆景 | `prop_sakura_bonsai.png`（108×116） | 108×116 | (54,103) | 1.0 | **60** → (278.5, 460.8) | — |

- `PropOrder`（加载/命中/占格/遍历顺序，后者覆盖前者于命中结果）：`:412` `water_cooler, coffee_machine, christmas_tree, kumquat_tree, jack_o_lantern, mooncakes_table, rose_bouquet, sakura_bonsai`。
- `FacilityIds = ['water_cooler','coffee_machine']`（`:413`）；`ThemeHolidayProp`（`:414-417`）：`christmas→christmas_tree, lunar_new_year→kumquat_tree, halloween→jack_o_lantern, mid_autumn→mooncakes_table, valentine→rose_bouquet, sakura_spring→sakura_bonsai`。
- **可见性**：facility 恒显示；holiday 仅当 `def.theme == ThemeName`（`Update-PropVisual :1035-1045`、`Resolve-PropCollisions :1147-1151`、`Get-PropAtPoint` 以 `Visibility=Visible` 过滤）。`default` 主题下无节日摆件，最多 2 设施 + 1 节日摆件 = 3 个可见。
- 资源目录为 `AssetsDir/props_v32/*.png`。旧文件 `pet/props/*.png` 是 v3.1 低清资产（36×52 等），不用于 modular 脚本；`docs/DETAIL.md:33` 的旧尺寸为历史描述，已过时。
- pivotX 均为宽度一半（镜像不漂移，测试 `pet-tests.ps1:597` 对此有断言，但仅针对旧脚本）；pivotY 为贴图底边略上（距底 13/13/11/11/11/13/13/13 px）。

### 1.2 地板网格：14 / 78 / 81 的真相（报告与 prompt 需核对）

- **当前脚本 `PlacementSlots` 是 78 格，不是 79 格**：`:292-371` 共 78 条 `@{x;y}`（`# 1`..`# 78`）；`:288-291` 注释明写 “ALL floor tiles inside the room floor polygon (**78 tiles**)”。第 1 项 (663.5,268.2)、第 78 项 (671.5,712.2)。用正则统计与实际数组长度均为 **78**。
- **“14 个用户可选地板格”来自旧 v3.1 脚本 `pet/desktop-pet.ps1:309-324`**（地图 #1,#2,#22,#29,#37,#45,#46,#54,#61,#67,#72,#76,#79,#81；见 `docs/DETAIL.md:32`、`README.md:51`、`tests/run.test.mjs:373-393`）。它不是 modular 的格表；`tests/pet-tests.ps1:573-678` 仍按旧脚本断言 14 格、旧摆件尺寸/scale/默认格，属于 **过时测试**。
- **81 格来源**：`deliverables/whale-floor-picker/floor-tiles-81.json`（`pet/` 目录外）是 81 个编号等距砖块，格心 `x=872+53u, y=531+26v`（`u=-12..4, v` 等，例 #1 `u=-4,v=-10 → (660,271)`；#81 `(660,687)`），配套 `whale-floor-picker.html` / `.png`。旧 14 格是人工从这 81 格红笔勾选后再删 #53、#4 得到的。
- **78 格来源**：modular v3.4 房间换了更大底图（1344×756，`room_empty_*.png`），由手量/脚本作者直接列在 `:292-371`，间距约 `55.5×27.75` 原生 px（两族等距步长 `(±55.5,±27.75)`，行内坐标如 663.5,268.2 → 719.5,296.2 有 0.5px 取整抖动；`Get-StationFootprintSlots` 用 `±1.0` 容差匹配）。**“79 格”在当前源码/历史提交（78：a268b0a 之后；35：057b08a）中均不存在**，应向报告作者更正为 78（或指出其把其他网格数混入）。`idle_routes.json` 是 27 节点（s0-s5, water, nap0-2, loop0-9, door, visit0-5）的**闲置行走网络**，不是放置网格。
- `PlacementSlots` 的每个下标是摆件/工位的唯一格位 ID（`slot`）。

### 1.3 占用格与冲突算法

- `FixedOccupiedSlots`：脚本定义 `:375 = @(11,13,25,53,55,57,20,22,24,62,64,66)`（旧 12 个桌/椅落地砖），但**启动时在 `:649` 立刻被 `Update-DynamicOccupiedSlots`（`:585-602`）覆盖**为 6 个工位各自 3×3 足迹的并集。默认布局实测并集 45 格，空闲 33 格：`0,6,7,8,9,18,27,28,29,30,31,35,36,37,38,39,40,41,42,50,51,59,60,68,69,70,71,72,73,74,75,76,77`。工位拖动/归位后、鼠标松开时均重算（`:4205,4334,4406`）。
- `Get-PropFootprintSlots(propId, slotIndex, flip)`（`:867-889`）：结果含锚点格本身；若 def 有 `footprint` 则对每个偏移 `(dx,dy)` 计算 `tx = base.x + dx*(flip?-1:1)`、`ty = base.y + dy`，在 `PlacementSlots` 中找 `|x-tx|<=1 && |y-ty|<=1` 的格；任一脚印格找不到（或 slot 越界）→ 返回空数组（表示该锚点非法）。单格摆件返回 `[slot]`；月饼茶几未翻转 = `[slot, 左上邻格]`（slot 61 时为 `{61,60}`），翻转 = `[slot, 右上邻格]`。
- `Find-NearestSlot(x,y)`（`:891-905`）：在 **排除 `FixedOccupiedSlots`** 的全部 78 格中选最近格（平方距离），只用于加载存档坐标时的吸附；无可选返回 -1。
- `Find-NearestFreeSlot(x,y,exceptId)`（`:907-938`）：构造占用集合 = `FixedOccupiedSlots`（当前所有工位 3×3）∪ 所有 `PropOrder` 中当前 `Visibility=Visible` 且 `id != exceptId` 的摆件完整足迹（用各摆件当前 slot/flip）；然后对每个候选 anchor 计算被拖摆件在当前 flip 下的足迹，任一格被占或足迹为空则跳过；在剩余候选中取到 `(x,y)` 平方距离最近者。**拖拽吸附时摆件保持当前 flip，不自动翻转。**
- `Resolve-PropCollisions`（`:1134-1186`）：`used` = `FixedOccupiedSlots`；按 `PropOrder` 遍历，只处理当前可见摆件：若其当前 slot 越界回退 `def.defaultSlot`；若足迹为空或任一格已在 `used` 中 → 在全部 78 格中找“足迹非空且全部格未被占”的合法锚点，按到**原锚点格坐标**的平方距离取最近；若找不到（`best=-1`）则保持原状态（但仍把其原足迹格加入 used）。然后 `st.slot=slot; st.x=sp.x; st.y=sp.y;`（不改变 flip），把足迹加入 `used`。
  - 默认布局下：`water_cooler` slot 8 (1111.5,492.2)、`coffee_machine` slot 27 (554.5,378.8) 都合法；6 个节日摆件默认 slot 60 (278.5,460.8) 合法；**但 `mooncakes_table` 的 defaultSlot=61 落在默认工位 3（其 3×3 = 43,52,61,44,53,62,45,54,63）内**，`mid_autumn` 主题首次 `Resolve-PropCollisions` 时会把它挪到最近的合法锚点 **slot 71 = (335.5, 544.2)**，足迹 `{71,70}`（未翻转）。提交 ea66ada 描述里的“(336,544)”即指这一实际落点；def 里 `defaultSlot` 仍是 61。若用户已存档合法 slot/flip，则按存档；只有冲突/非法才重排。
  - 主题切换时 `Set-PetThemeChoice`（`:813-849`）在换背景后必调 `Resolve-PropCollisions` + `Update-PropVisuals` + `Update-SlotVisuals`：新节日摆件变可见并占格；若空闲格被别的摆件占用则挪到最近合法锚点。`Reset-PropPositions`（`:1118-1132`）把 8 个摆件直接重置为 `defaultSlot`、`flip=false`（**不在这里调用 Resolve**；下一次主题切换或初始化才解决；但保存发生在设置后，所以家具存档可能含 mooncakes slot 61，加载时经 Resolve 才到 71——设计 Go 时建议 reset 后立即 resolve 再存）。
  - `Sync-IdleDrinkTrips`：拖动设施松手后按设施 id 重算在途接水/咖啡行程（`:4418-4419`，实现 `:1920-1942`）；`Reset-PropPositions` 对两个设施也调用。

### 1.4 翻转、拖动、点击

- 翻转是**视觉+足迹镜像**：`Update-PropVisual` 里 `pos.flip` 时 `$img.RenderTransform = PropFlipX = ScaleTransform(-1,1)`，以图像中心为原点（`pivotX=width/2` 所以锚点不变）；`Get-PropFootprintSlots(..., flip)` 把 dx 取反。翻转后若有冲突，`Resolve-PropCollisions` 可能把它挪到最近合法锚点。
- 拖动（仅装修模式）：MouseDown 记录 `PropDragOffX/Y = 指针原生坐标 - prop.x/y`；MouseMove 得到 `wantX/Y`，仅当 `|wantX-pos.x|>2.0 || |wantY-pos.y|>2.0`（**2 原生 px 阈值**）才置 `PropDragging=true, Dragging=true`；拖动中 `target = Find-NearestFreeSlot(wantX,wantY,dragId)`，若 `target>=0` 则更新 `slot/x/y`、`SlotTarget=target`、`Update-PropVisual`、`Update-SlotVisuals`。MouseUp：若 `wasPropDragging` → `Save-PropPositions`、`Sync-IdleDrinkTrips`；否则是单击 → `flip = !flip`、`Resolve-PropCollisions`、`Update-PropVisuals`、`Update-SlotVisuals`、`Save-PropPositions`。
- 交互优先级（装修模式 MouseDown）：`Get-PropAtPoint(local)` 有结果则只启动摆件拖动；否则 `Get-DeskAtPoint(local)>=0` 启动工位拖动；两者都无则走普通窗口拖动/点击逻辑。普通模式完全不检测摆件/工位，按住摆件拖动等于拖窗口，单击落在鲸鱼热区则打开会话。
- `Get-PropAtPoint`（`:1084-1102`）：按 `PropOrder` 顺序遍历可见摆件，命中盒为 `x∈[pos.x-pivotX*scale, pos.x-pivotX*scale+width*scale]`、`y∈[pos.y-pivotY*scale, pos.y-pivotY*scale+height*scale]`（原生坐标），**后遍历到的摆件覆盖先前的**（即 sakura_bonsai 优先级最高，water_cooler 最低），无遮挡/alpha 判定。
- `Reset-PropPositions`：8 个 prop 回到 `defaultSlot`、`flip=false`；更新视觉/格子；保存；同步两设施的在途饮品行程。

### 1.5 摆件渲染细节（WPF → Go）

- Image：`Width=def.width*scale*S`、`Height=def.height*scale*S`（DIP）、`Stretch=Fill`、`RenderTransformOrigin=(0.5,0.5)`、`IsHitTestVisible=false`、`HighQuality` 重采样；初始 Collapsed，`Update-PropVisual` 设 Visible/Collapsed。
- 位置：`left=round((pos.x - pivotX*scale - CropX)*S)`，`top=round((pos.y - pivotY*scale - CropY)*S)`（取整到整数 DIP，原生底边对齐）；ZIndex = `int(round(pos.y))`；阴影 ZIndex = `z-1`。
- 阴影（P0-1 修复后 `:1064-1076`）：Ellipse，fill `rgba(88,8,13,20)`，stroke 0；`sw=max(8.0, round(def.width*scale*S*0.72,1))`，`shH=max(4.0, round(sw*0.32,1))`；`left=round((pos.x-CropX)*S - sw/2)`，`top=round((pos.y-2-CropY)*S - shH/2)`；Visibility 跟随 prop；**必须设置 `shadow.Width=sw, shadow.Height=shH`**（修复前 Ellipse 默认 0×0，永远不可见）。
- 工位/摆件/鲸鱼共用 ground-anchor Y 排序（经典 2.5D Z 序）：摆件 Z=round(prop.y)；桌 Z=round(deskY)；空椅 Z=round(seatZ)-1；座姿鲸鱼 Z=seatZ（=seatY+30）；帽子 Z=seatZ；显示器 overlay Z=seatZ+10；`BubbleImgs` Z=1000、`DotImgs` Z=1001；`QueueBadge` 1500；聊天泡泡 host 1600；`IdleEmotes` 1550；`SlotShapes` 默认 3 / 绿色 4 / 金色 1850；`DecorHint` 1900；`TipBorder` 2000；子鲸鱼 Z=round(seatZ+subOffset.y)，其阴影 Z=round(cy)-1。

### 1.6 摆件持久化 `furniture_v2.json`

- 路径：`%LOCALAPPDATA%\dsh-whale-pet\furniture_v2.json`（`:424`，`PropPosFile`；不是旧的 `props.json`）。
- 格式（`Save-PropPositions :1104-1116`，compressed 单行 JSON，UTF-8；.NET Framework 下 `Encoding.UTF8` 带 BOM，读取应容错 BOM）：
  ```json
  {"water_cooler":{"slot":8,"flip":false,"x":1111.5,"y":492.2},"coffee_machine":{...},...}
  ```
  键为全部 8 个 `PropOrder` id；`x,y` 为 `Round(...,2)` 的原生坐标；加载只认 `x/y`，不认 JSON 中旧式只含 `slot` 的对象？
  **加载规则**（`Initialize-Props :1188-1323`）：默认 slot = `def.defaultSlot`（越界回退 0）；若存档有该 id 且 `x,y` 均为有限数（NaN 拒绝）→ 用 `Find-NearestSlot(x,y)`（排除当前动态占用格）找最近格，且 `dx²+dy² <= 2304`（**48 原生 px**）才采用该格；否则若存档有 `slot`（整数字符串可解析、`0<=slot<78`）→ 用它；`flip` 有则读布尔；随后 x/y 取 `PlacementSlots[slot]`。未知 id、缺字段、解析失败都回退默认。
- 保存时机：① 拖动摆件松手且确实拖动过；② 装修模式单击摆件翻转后；③ 菜单“摆件归位”。非原子 `File.WriteAllText`（无临时文件/无锁；Go 应改为临时文件+原子替换，见 §6/P1-7）。

---

## 2. 工位（6 个）

### 2.1 默认锚点与派生几何

`$script:Stations` `:515-522`（默认 `deskX, deskY` 顺序）：

| 工位 i | deskX, deskY | seatX, seatY | seatZ | monX, monY | 默认桌型 | 默认 path（door→…→seat） |
|---:|---|---|---|---|---|---|
| 0 | 700, 372 | 638, 368 | 398 | 712, 251 | `desk_plant.png` 188×181 pivotY=158（偶） | (455,360)→(560,405)→(590,395)→(638,368) |
| 1 | 825, 434 | 763, 430 | 460 | 837, 313 | `desk_clean.png` 188×184 pivotY=161（奇） | (455,360)→(560,430)→(720,450)→(763,430) |
| 2 | 950, 497 | 888, 493 | 523 | 962, 376 | plant | (455,360)→(640,480)→(860,510)→(888,493) |
| 3 | 435, 498 | 373, 494 | 524 | 447, 377 | clean | (455,360)→(385,445)→(373,494) |
| 4 | 560, 561 | 498, 557 | 587 | 572, 440 | plant | (455,360)→(385,445)→(470,530)→(498,557) |
| 5 | 685, 623 | 623, 619 | 649 | 697, 502 | clean | (455,360)→(385,445)→(520,590)→(623,619) |

- `Set-StationGeometry(i, dx, dy)`（`:525-535`）：
  `deskX=dx; deskY=dy; seatX=dx-62.0; seatY=dy-4.0; seatZ=seatY+30.0 (=dy+26); monX=dx+12.0; monY=dy-121.0`。
  **与 `:510-512` 注释不一致（P1-4 核实为真）**：注释写 `seat = recommended desk pivot + (-55,+20)`、“20 native px below the desk anchor”，代码实际 `(-62,-4)` 且 `seatZ=seatY+30`（比桌 y 大 26）。表格数值与代码公式一致；Go 应以代码为准并修正注释。
- `Set-StationPathFromDoor(i)`（`:537-541`）：`path = [(455,360), (seatX-78, seatY-6), (seatX, seatY)]`（三折点直线，**不使用障碍寻路**）。`enterMs = total/240*1000`（入场 240 原生 px/s），`exitMs = total/100*1000`（离场 100 px/s）；`revPath` 是 path 倒序；`total` 为折线总长（`:635-647` 初始化，`Update-StationLayout :3955-3965` 重算）。加载存档时的路径直接写 `[(455,360),(dx-62-78,dy-4-6),(dx-62,dy-4)]`（`:619`）。
- 默认对象还带 `defaultDeskX/defaultDeskY`（`:606`，在加载存档前记录，供“工位归位”）。
- 鲸鱼热区（每个工位，`:649-659` 与 `Update-StationLayout :3972-3978`）：`L=(seatX-64-CropX)*S`，`T=(seatY-118-CropY)*S`，`W=128*S=32`，`H=150*S=37.5`（窗口 DIP 坐标）。
- 座位/桌/显示器渲染：桌贴图左上 `(deskX-94, deskY-dpy)`（dpy 偶 158 / 奇 161），Z=round(deskY)；椅子左上 `(seatX-PivotX*WhaleScale, seatY-PivotY*WhaleScale)`，Z=round(seatZ)-1；显示器 overlay 左上 `(monX-40, monY-45)`，尺寸 80×90 原生（×S），Z=round(seatZ)+10；子鲸鱼基点由 `seatX/Y + SubFloorOffsets[j]` 更新（`:3993-4005`），子鲸鱼图 Z=round(seatZ+offset.y)。

### 2.2 `Test-StationAnchor(i,x,y)` 全部约束（`:4090-4130`，按代码顺序）

候选 `(x,y)` 为某个 `PlacementSlots` 的坐标（`Find-NearestStationAnchor` 只遍历这 78 个）。依次：
1. **整体边界**：`284 <= x <= 1080` 且 `360 <= y <= 684`（超出 false）。
2. **桌贴图不出房间裁剪区**：`x-92 >= 156` 且 `x+92 <= 1188`。
3. 令 `sx=x-62, sy=y-4`（座位锚）。**座位/鲸鱼/椅子不出界**：`sx-86 >= 156 && sx+86 <= 1188`；`sy-130 >= 0 && sy+20 <= 756`。
4. **门口净空**：桌锚到门 `(455,360)` 欧氏距离 `>=165`（`<165` false）；座位锚到门 `(455,360)` 距离 `>=150`（`<150` false）。
5. **与其他工位间距/防重叠**：对每个 `j != i`：若 `|x - Stations[j].deskX| < 150 && |y - Stations[j].deskY| < 82` → false（“避免同行重叠并留 Z 序垂直间距”）。
6. **3×3 地砖全可见**：`Get-StationFootprintSlots(i,x,y,minCount=9)` 必须非空（9 格全部能在 `PlacementSlots` 中以 ±1.0px 匹配到；当前 78 格中有 **44** 个格可作为完整 3×3 中心）。**注意**：默认工位的 3×3 块互相有重叠（0∩1、3∩4、4∩5 等），并且 `Test-StationAnchor` 并不以 `FixedOccupiedSlots` 判占，而是自己重建 `used`。
7. **与其他工位 3×3 足迹不重叠**：对每个 `j != i`，取 `Get-StationFootprintSlots(j, Stations[j].deskX, deskY, 1)`；若为空则回退为 `[nearestSlot(deskX,deskY), nearestSlot(seatX,seatY)]`；把结果格加入 `used`。
8. **与当前可见摆件的完整足迹不重叠**：遍历 `PropOrder` 中 `PropImgs[id].Visibility == Visible` 且 `PropState[id]` 存在的摆件，加入其 `Get-PropFootprintSlots(id, slot, flip)` 所有格。
9. 若候选 3×3 任一格在 `used` 中 → false；否则 true。
- **不存在**独立的“子鲸鱼基点 15px 落地余量”检查：提交 68dc08b 曾加入、bee4e53 已撤回，恢复为“整组 3×3 全部为可见地板格”规则（当前源码确无该检查）。加载存档也只检查边界 + 完整 3×3（§2.5），不检查门/其它工位/摆件重叠。
- **实测后果（默认布局、摆件未动时）**：各工位可用的合法锚点数 = 0号 **0**、1号 **0**、2号 **2**（slot 25,33）、3号 **1**（slot 61）、4号 **0**、5号 **3**（slot 49,58,67）；若移走两设施（不占格）则为 0/0/3(16,25,33)/1/0/3。**默认工位自身反而不通过 `Test-StationAnchor`**（因与相邻工位 3×3 重叠）。Go 迁移时须明确这是有意规则还是需先修 grid/重叠判定，否则 0/1/4 号工位实际拖不动（`Find-NearestStationAnchor` 返回 -1），且任何拖动都可能把工位挤到远处少数锚点。
- `Find-NearestStationAnchor(i,wantX,wantY)`（`:4132-4146`）：遍历 0..77，对通过 `Test-StationAnchor` 的候选按 `(x-wantX)²+(y-wantY)²` 取最小，返回 slot 下标或 -1。

### 2.3 占用格维护与高亮

- `Get-StationFootprintSlots(i, deskX, deskY, minCount)`（`:561-581`）：先 `Get-NearestTileIndexRaw(deskX,deskY)` 得最近格（全 78 格最近邻平方距离，不含占用过滤）；以它为 base，对 `ii,jj∈{-1,0,1}` 计算 `tx = base.x + 55.5*(ii-jj)`，`ty = base.y + 27.75*(ii+jj)`，在 `PlacementSlots` 中找 `|x-tx|<=1 && |y-ty|<=1` 的格；去重收集；若数量 `< minCount` 返回空。这是 3×3 等距砖块（9 格）生成器。默认工位足迹见上方实测（0号：1,10,19,2,11,20,3,12,21；1号：3,12,21,4,13,22,5,14,23；2号：15,24,32,16,25,33,17,26,34；3号：43,52,61,44,53,62,45,54,63；4号：45,54,63,46,55,64,47,56,65；5号：47,56,65,48,57,66,49,58,67）。
- `Update-DynamicOccupiedSlots`（`:585-602`）：对每个工位计算完整足迹（`minCount=1`；若为空回退最近桌格+最近座格），记录 `st.footprintSlots`、`st.deskSlot=tiles[0]`、`st.seatSlot=nearestSlot(seatX,seatY)`；把全部 grid 格并入 `FixedOccupiedSlots`（排序后的并集）。**它既是摆件占用的固定障碍，也是 `Update-SlotVisuals` 的占用底色来源。**
- 调用点：启动 `:649`；工位归位菜单 `:4205`；工位拖动改为新锚点时 `:4334`；工位拖动松手 `:4406`。
- 装修模式地板高亮（`Update-SlotVisuals :940-995`）：`SlotShapes` 为每格菱形（本地点 `(13.875,0),(27.75,6.9375),(13.875,13.875),(0,6.9375)`，Canvas 左上 `cx-13.875, cy-6.9375`，cx/cy 为格心 DIP）；普通模式全部 Collapsed；装修模式全部 Visible。优先级从高到低：
  1. **金色目标**：`si == SlotTarget`（拖动摆件的目标格）或 `si ∈ targetFoot`（被拖摆件的完整新足迹，读当前 flip）或 `si ∈ StationTargetSlots`（被拖工位整组 3×3）→ Z=1850，填充 `rgba(118,255,205,84)`，描边 `rgb(255,244,200)`，线宽 1.9。
  2. **绿色合法锚点**（工位拖动时）：`si ∈ StationValidSlots`（顶层层高 4），填充 `rgba(120,64,220,130)`，描边 `rgba(245,170,255,200)`，线宽 1.6。**代码里“合法锚点”是偏绿的青绿色，不是纯绿**；按 prompt/报告可称绿色。
  3. **占用格**：`si ∈ occupied`（除被拖摆件外的可见摆件足迹 ∪ `FixedOccupiedSlots`）→ Z=3，填充 `rgba(22,120,150,160)`（暗淡蓝灰），描边 `rgba(95,140,170,180)`，线宽 1.0。
  4. **默认空格**：Z=3，填充 `rgba(64,58,204,190)`（半透明青），描边 `rgba(225,150,240,230)`，线宽 1.0。
  - `DecorHint`（`:1292-1314`）：左上 (4,4)，Z=1900，半透明深底 `rgba(232,16,24,34)`，边 `rgba(230,100,220,200)`，圆角 4，padding (5,1,5,2)；文案 `装修模式：拖动摆放到格位 · 单击摆件翻转 · 右键或 Esc 完成`，字号 10，色 `rgb(196,246,236)`；仅装修模式可见。
  - 注：普通模式 `Update-SlotVisuals` 只负责收起 `SlotShapes`，不重绘；`Update-SlotVisuals` 每次 `Set-DecorMode`/拖动/抬起/换主题/复位时调用。

### 2.4 工位拖动流程（装修模式）

MouseDown（`:4253-4274`）：若 `Get-PropAtPoint(local)` 命中则摆件优先；否则 `hitDesk = Get-DeskAtPoint(local)`（命中矩形 `x∈[deskX-88, deskX+88], y∈[deskY-150, deskY+24]` 原生；多个命中取 `deskY` 最大即最前；返回 0..5 或 -1）。记录 `DeskDragId`、`DeskDragOffX/Y = 指针原生 - Stations[i].(deskX,deskY)`；无论如何都 `Mouse.Capture(window)`、收起 TipBorder、Handled=true。

MouseMove（`:4304-4343`）：仅当 `DeskDragId>=0 && !PropDragId`：非装修模式直接 return；`wantDeskX = nx - OffX`、`wantDeskY = ny - OffY`；未进入拖动时若 `|wantDeskX-deskX|>2.0 || |wantDeskY-deskY|>2.0`（**2 原生 px**）→ `DeskDragging=true, Dragging=true`。进入拖动后：
- 首次懒计算 `StationValidSlots`：遍历 78 格，`Test-StationAnchor(id, slot.x, slot.y)` 为真则收集。
- `targetSlot = Find-NearestStationAnchor(id, wantDeskX, wantDeskY)`；若 `>=0`：`StationTargetSlots = Get-StationFootprintSlots(id, target.x, target.y, 1)`（整组足迹，**完成 3×3 必须全部存在？** 此处 minCount=1，只要部分交集就算；但 Find-NearestStationAnchor 用 Test-StationAnchor 已要求完整 9 格）。若 target 与当前 `(deskX,deskY)` 任一分量相差 >0.01：`Update-StationLayout(id,target.x,target.y)`（桌/椅/显示器/热区/子鲸鱼基点/在座跟随同步更新，见 §2.1），`Update-DynamicOccupiedSlots`，置 `Dragging=true`；随后 `Update-SlotVisuals`。
- 因此拖动时桌子**不跟随鼠标连续移动**，而是按合法锚点跳格吸附；找不到合法锚点（-1）时桌面停在原位，仅高亮绿色合法点；松手后 `Update-DynamicOccupiedSlots`、`Save-StationPositions`、写日志；清 `SlotTarget/StationValidSlots/StationTargetSlots`、`Update-SlotVisuals`。未拖动过的单击（点击桌子）不改变任何东西。

`Update-StationLayout(i,dx,dy)`（`:3931-4072`，工作区新增）：先记录旧 seatX/seatY 与在途 in/out 的进度比例（用 `PhaseStarts["i|id|phase"]` 和旧 enterMs/exitMs）；重算几何/路径/长度/时长/hitbox/桌图/椅子/overlay/子鲸鱼基点/Z；若该工位座位处于 `at`/`linger` 且 seat 位移非零，则把当前可见的 WhaleImgs[i]、HatImgs[i] 的 Canvas Left/Top 平移 `(ΔseatX*S, ΔseatY*S)` 并设 Z=round(seatZ)，把可见的 BubbleImgs[i]、DotImgs[i] 同样平移（P0-3 的工作区修复）；若 `Seats[i]` 正在 `in`/`out` walk，按保存的进度比例重设 `PhaseStarts`（让新路径保持相同完成百分比）；若处于 `return`（IdleTrips[i].mode=='return'），取当前位置到 `s$i` 节点的两点直线作为新路径并重算 total/duration（重设 startedAt）。

### 2.5 工位持久化 `workstations_v1.json`

- 路径：`%LOCALAPPDATA%\dsh-whale-pet\workstations_v1.json`（`:523`）。
- 写格式（`Save-StationPositions :3917-3929`，compressed JSON，UTF-8）：
  ```json
  {"s0":{"deskX":700,"deskY":372},"s1":{"deskX":825,"deskY":434},...,"s5":{"deskX":685,"deskY":623}}
  ```
  仅存 `deskX/deskY`（double）；seat/mon/seatZ/path 全部由几何公式派生。
- 加载时机与校验（`:604-633`，在 `Update-DynamicOccupiedSlots`/hitbox 构建之前）：文件存在则按 UTF8 读 JSON；对 `li=0..5` 取 `s0..s5`：缺项跳过；`dx,dy` 为 NaN 跳过；**边界校验** `dx<284 || dx>1080 || dy<360 || dy>684` → 记日志 `workstation save s$li rejected: out of bounds`、标记 dirty、保留默认；**完整 3×3 校验** `Get-StationFootprintSlots(li,dx,dy,9).Count == 0` → 记日志 `... no full 3x3 floor block for sub-whales`、dirty、保留默认；通过则 `Set-StationGeometry` + 写直接路径（`:619`），`LoadedStationPositions=true`。只要任一工位 dirty，就把全部 6 个当前（含默认回退）`deskX/Y` 以同样格式重写文件（sanitize）。加载**不做** `Test-StationAnchor` 的门口净空/工位间距/与摆件重叠校验（仅有边界与 3×3 完整）；文件解析异常整体 catch 记 `workstation positions load failed` 并保留全部默认。
- 保存时机：工位拖动真正移动过松手（`:4405-4410`）；菜单“工位归位”结束（`:4209`）。拖动过程中不落盘；启动不写（除非 dirty sanitize）。
- 菜单“工位归位”：对 6 个工位执行 `Update-StationLayout(i, defaultDeskX, defaultDeskY)`，然后 `Update-DynamicOccupiedSlots` → `Resolve-PropCollisions` → `Update-PropVisuals` → `Update-SlotVisuals` → `Save-StationPositions`，日志 `workstations reset to defaults`（`:4200-4211`）。

---

## 3. 交互事件（普通 / 装修）与 Win32 映射

### 3.1 状态与阈值总表

| 输入 | 条件/阶段 | 行为（源码） |
|---|---|---|
| 左键按下 | 任意模式；`MouseLeftButtonDown` `:4232-4279` | `Down=true, Dragging=false`；记录 `DownLocal`、`DownScreen=Window.PointToScreen(local)`、`DownLeft/Top=Window.Left/Top`；清空 prop/desk 拖动状态；**仅装修模式**判定 `PropDragId`（`Get-PropAtPoint` 优先）或 `DeskDragId`（否则 `Get-DeskAtPoint`），并记录各自原生偏移；`Mouse.Capture(window)`；收起 TipBorder；`Handled=true` |
| 左键移动（未按下） | hover | 计算 `hoverSeat = Get-HoverSeat(pos)`；`hoverProp = Get-PropAtPoint(pos)`；`hoverDesk = DecorMode && !hoverProp ? Get-DeskAtPoint(pos) : -1`；鼠标形状设为 **Hand** 当 `hoverSeat>=0 || (DecorMode && (hoverProp || hoverDesk>=0))`，否则 null/default（`:4291-4301`） |
| 左键移动（按下） | 工位拖动分支 | 见 §2.4；2 原生 px 阈值；`Handled=true` |
| 左键移动（按下） | 摆件拖动分支 | 见 §1.4；2 原生 px 阈值；`Handled=true` |
| 左键移动（按下） | 普通窗口拖动 | `screen=Window.PointToScreen(local)`；`dx=screen.X-DownScreen.X`，`dy=...`；首次 `|dx|>4 || |dy|>4`（**4 物理像素**屏幕阈值）→ `Dragging=true`；之后 `Window.Left = DownLeft + dx/dpi.X`，`Top = DownTop + dy/dpi.Y`（`Get-DpiScale` `:1325-1332`）；`Handled=true`（`:4373-4384`） |
| 左键抬起 | `MouseLeftButtonUp` `:4387-4453` | 未 `Down` 直接返回；保存并清 down/drag 状态与 id；`ReleaseMouseCapture()`；分支：A) `DeskDragId>=0`：若 `wasDeskDragging` → 重算占用 + 存工位；清 `SlotTarget/StationValidSlots/StationTargetSlots` + Update-SlotVisuals。B) `PropDragId` 非空：装修模式下若拖动过 → 存家具 + 同步饮品行程；否则（单击）翻转 + Resolve + 更新视觉 + 存家具；清 `SlotTarget` + Update-SlotVisuals。C) `wasDragging` → `Save-Position`。D) 普通单击（未拖动，无 prop/desk 拖动）：`hit = Get-HoverSeat(downLocal)`（注意用**按下点**，不是抬起点）；`hit>=0` 且 `Seats[hit]` 存在 → 日志 `pet clicked seat=... session=...` + `Open-Session(seat.id)`；否则无操作。 |
| 右键 | 任意位置（WPF ContextMenu） | WPF 在 `MouseRightButtonUp`（或键盘菜单键）弹出 window.ContextMenu，菜单项见 §4；菜单的“装修模式/完成装修”调用 `Set-DecorMode(-not DecorMode)`；“右键或 Esc 完成”提示语。右键本身不直接切模式。 |
| Esc | 仅 `DecorMode=true` | `Set-DecorMode false`，`Handled=true`（`:4281-4287`）；普通模式 Esc 无动作。`Set-DecorMode(false)` 同时清 `PropDragId/PropDragging/SlotTarget/DeskDragId/DeskDragging/StationValidSlots/StationTargetSlots`，更新菜单/高亮/提示 |
| 窗口关闭 | `Closing` | `Save-Position`，日志 `window closing`（`:4455-4459`）；`Closed` → `Remove-TrayIcon` |
| 其他键盘 | — | 无快捷键（除 Esc）；无滚轮处理；无双击处理 |
| 悬停 Tooltip | 每个鲸鱼 Image 上 | `Set-PetTooltip`（`:1618-1650`）给鲸鱼 `Image.ToolTip` 赋 WPF ToolTip：font 12px 像素字体，前景白，背景 `rgba(245,18,24,34)`，边框 `rgb(255,96,165,250)` 1px，padding (6,2,6,2)；文本：座姿 `"{状态} · {title}"`（`:3001`，状态见 `StatusLabels` 或 linger 的“玩一会儿”），travel `"赶来中/下班中 · {title}"`（`:2941`），离席/闲置有各自 tip。`Render-IdleWhale`/`Render-SneakOutAt` 也设置（`:1728,1783`）。ToolTip 对象按 image 缓存复用（`$PetTooltipCache`）。 |

补充：
- `StatusLabels`（`:495-506`）：approval 等你审批；question 等你回答；waiting 等你处理；running 干活中；done 完工待看；failed 出错待看；idle 空闲；chat_respond 回话中；idle_yawn 打哈欠；idle_sip 喝口水。`StateVisuals`（`:475-486`）：running→typing/overlay typing_cyan；approval/question/waiting→waiting_approval+alert_bubble+waiting_amber；done→slacking+slack_bubble+slacking_snake；failed→waiting_approval+alert_bubble+dot unread_dot+waiting_amber；idle→cooldown_play+music_note；chat_respond→seated_look_around；idle_yawn→seated_yawn_stretch；idle_sip→seated_sip_cup。`EffectOffsets`（`:488-493`）：alert_bubble (0,-110)、unread_dot (44,-92)、slack_bubble (26,-104)、music_note (26,-104)。`StatusLabels` 查找 key 为 item.state。
- `Get-HoverSeat(point)`（`:1463-1473`）：按 i=0..5（不是 Z 序/视觉遮挡）返回第一个 `Seats[i]` 非空、`SessionById[seat.id]` 存在且点在手型矩形内的工位；无 → -1。`Get-DeskAtPoint` 见 §2.4。
- `Open-Session(id)`（`:1475-1491`）：GET `{BridgeUrl}/open?id={urlencode(id)}`，超时 3s，记录 HTTP 状态/失败日志；随后用 `Get-Process -Name 'DeepSeek Harness'` 取首个有主窗口的进程，若最小化则 `ShowWindow(SW_RESTORE=9)`，再 `SetForegroundWindow`。Go 侧：网络请求异步不阻塞 UI 线程；仅此显式用户操作才允许把 DSH 主窗口带到前台，其它任何交互/弹出托盘/恢复显示都不应抢焦点。
- **Tooltip 现状（Go 需要决定）**：底部状态条 `TipBorder/TipText`（`:3730-3755`，宽 W-20、高 18、左 10、上 H-22、圆角 6、背景 `rgba(225,12,17,29)`、padding(4,1,4,1)、Z 2000、字号 12、白字、字符省略）与 `Update-Tooltip`（`:3081-3141`，按装修模式摆件→工位→座位的顺序生成中文提示）**在 4603 行快照里只有定义，没有任何调用点**（grep 仅 1 次命中）；因此当前实际显示的是 WPF Image 自带 ToolTip（上面那条）。Go 版建议：按规范把 `Update-Tooltip` 接到每帧/鼠标移动（补全预期交互），或者明确不做底部条、只在悬停鲸鱼时显示等价 tooltip；两处不能同时忘了实现。`Test-InteractivePoint(x,y)`（`:1446-1461`，先查 6 个 HitBox，再查 prop，再查背景 alpha>24 的 `BgHitBitmap`）同样只有定义、未调用，可复用于 Go 的命中/穿透判断。

### 3.2 Win32 / Go 事件循环实现建议

- **窗口**：`CreateWindowEx(WS_EX_LAYERED|WS_EX_TOPMOST|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE, "WhalePetWnd", ..., WS_POPUP, x,y, wPx,hPx, ...)`；`ShowWindow(SW_SHOWNOACTIVATE)` 首次显示，避免抢走用户正在用的窗口焦点；`SetWindowPos(HWND_TOPMOST, x,y,0,0, SWP_NOSIZE|SWP_NOACTIVATE)` 更新位置/置顶；拖动用 `SetWindowPos(..., SWP_NOSIZE|SWP_NOZORDER|SWP_NOACTIVATE)`（或 `SWP_NOSIZE|SWP_NOZORDER`）。`UpdateLayeredWindow` 用 `UpdateLayeredWindow(hwnd,0,&ptScreen,&size,&memDC,&ptSrc,0,&blend,ULW_ALPHA)`，每帧按需（动态降帧，见 §6 P1-6）；不需要 `SetLayeredWindowAttributes`。
- **命中与穿透**：`WM_NCHITTEST` 返回 `HTCLIENT` 仅在交互像素（座位 HitBoxes / 装修模式的 prop/desk 命中矩形 / 背景 alpha>24 区域）；其它返回 `HTTRANSPARENT`（让鼠标穿过透明区域到下层窗口）。也可以不设透明穿透、整窗接收 WM_LBUTTONDOWN 再用同一套 native 命中逻辑判断。普通模式拖动可从背景任意非交互区开始；透明 alpha 命中用背景预乘位图按 `floor(x/w*CropW)` 等比例换算（`Test-InteractivePoint :1449-1453` 的 `alpha>24` 阈值）。
- **按下/捕获**：`WM_LBUTTONDOWN`：`SetFocus` 不要做（保持 NOACTIVATE）；`SetCapture(hwnd)`；记录 `GetCursorPos`/`ClientToScreen` 起点的屏幕坐标、窗口左上角（`GetWindowRect`）、`DownLocal`；设 `dragging=false`，按模式/命中初始化 `DragKind`；`InvalidateRect` 或立即重绘并返回 0。**`WM_CAPTURECHANGED`/`WM_CANCELMODE` 必须把 Down/Drag 状态复位**（原 WPF 依赖 `Mouse.Capture` 自动释放；Go 需显式处理失焦/捕获丢失，避免卡在拖动状态）。`WM_LBUTTONUP`：若未 Down 返回；按 `DragKind` 分支保存/翻转/点击；`ReleaseCapture()`；清状态。
- **移动**：`WM_MOUSEMOVE` 用 `GET_X_LPARAM/GET_Y_LPARAM(lParam)` 得客户区物理坐标，换算到 DIP（`/dpi`）再走现有公式；`GetCursorPos` 得屏幕物理坐标用于窗口拖动 dx/dy（与 `DownScreen` 相减，阈值 4 物理 px）；阈值到达前不要移动窗口（避免抖动/避免吞掉普通点击）。鼠标形状：`WM_SETCURSOR` 根据当前 hover 命中返回 `SetCursor(LoadCursor(NULL, IDC_HAND))` 或 `IDC_ARROW`（不要用系统忙等）。
- **右键菜单**：`WM_RBUTTONUP` 或 `WM_CONTEXTMENU`：用 `CreatePopupMenu/AppendMenuW` 或自绘弹出层；推荐 `TrackPopupMenuEx(hMenu, TPM_RETURNCMD|TPM_RIGHTBUTTON|TPM_NOICON, x,y,hwnd,NULL)`（在窗口坐标/屏幕坐标对齐）。TrackPopupMenu 需要前台归属以正确关闭：调用前 `SetForegroundWindow(hwnd)`，结束后 `PostMessage(hwnd, WM_NULL, 0,0)`（经典托盘菜单惯例）；或者使用自建的分层子窗口菜单避免焦点切换（但需自己处理键盘/点击外部关闭）。菜单项动态文本/勾选由 `DecorMode`/`ThemeChoice` 决定。弹出菜单期间不调用 `SetCapture` 于主窗口；菜单结束恢复普通消息。
- **托盘**：`Shell_NotifyIconW(NIM_ADD, &nid)`，`nid.uCallbackMessage = WM_APP + 1`（如 `WM_WHALE_TRAY`），`hIcon` 用 `whale-tray.ico`（失败回退系统 Application 图标），`szTip = "鲸鱼工位 · 点击重新打开"`；`NIF_MESSAGE|NIF_ICON|NIF_TIP`。`WM_WHALE_TRAY` 中 `lParam==WM_LBUTTONUP`（或 `NIN_SELECT`）→ Show-PetFromTray；`WM_RBUTTONUP`/`WM_CONTEXTMENU` → 设置 `hMenu` 为当前托盘菜单再 `TrackPopupMenuEx`。隐藏时首次 `NIM_MODIFY` + `NIF_INFO` 气泡（`szInfo="桌宠已收到托盘，点右下角的小鲸鱼图标就能重新打开。"`, `szInfoTitle="鲸鱼工位"`, `dwInfoFlags=NIIF_INFO`, `uTimeout=1800` 或 `szInfo` 支持）。退出/关闭时 `NIM_DELETE`，`DestroyIcon`（若自建图标）、`DestroyMenu`。隐藏时 `ShowWindow(hwnd, SW_HIDE)` + 停掉帧定时器（`KillTimer` 或暂停 goroutine ticker）；进程/HTTP bridge 保持。托盘双击/左键/“显示鲸鱼工位” → `ShowWindow(hwnd, SW_SHOWNOACTIVATE)` + `SetWindowPos(HWND_TOPMOST, ... SWP_NOMOVE|SWP_NOSIZE|SWP_NOACTIVATE)` + 恢复定时器。不要调用 `SetForegroundWindow`（原 WPF `Show-PetFromTray` 会 `Activate()`；Go 为“不打断桌面”建议改为不激活）。
- **定时器与线程**：原实现 WPF `DispatcherTimer` 40ms 固定；Go 建议单 UI goroutine 用 `MsgWaitForMultipleObjects`/window timer + 可变超时，或 `time.Ticker` + `PostMessage` 唤醒。所有状态（dragging、mode、layout）只在 UI 线程读写；后台只负责 state 文件轮询/HTTP。帧调度见 §6 P1-6。
- **Esc**：`WM_KEYDOWN VK_ESCAPE` 仅在 DecorMode 时退出装修；由于窗口为 NOACTIVATE，只有拥有键盘焦点时才会收到，通常右键菜单打开后按 Esc 由菜单自己处理。若要全局 Esc 需 `RegisterHotKey` 但会抢占系统按键，不建议；保留“右键或 Esc 完成”的行为等价为：菜单打开时 Esc 关菜单；若窗口激活/焦点在窗口内 Esc 退出装修。Go 版可通过右键菜单的“完成装修”和提示条覆盖主要路径。

---

## 4. 托盘与右键菜单

### 4.1 窗口右键菜单（上下文菜单，`:4148-4226`）

| 顺序 | Header（动态） | 可见性 | 点击行为 |
|---:|---|---|---|
| 1 | `主题`（子菜单） | 恒显示 | 展开 8 项（见下） |
| 2 | `装修模式` / `完成装修` | 恒显示，文字随 `$DecorMode` 切换 | `Set-DecorMode(-not DecorMode)` |
| 3 | `摆件归位` | 仅 `DecorMode=true`（否则 Collapsed；`Set-DecorMode :1012-1015`） | `Reset-PropPositions` |
| 4 | `工位归位` | 仅 `DecorMode=true`（`:1016-1019`） | 六工位归位流程（§2.5） |
| 5 | `回到右下角` | 恒显示 | `Reset-PetPosition`（见 §5） |
| 6 | `收起桌宠（托盘）` | 恒显示 | `Hide-PetToTray`（隐藏窗口停表 + 首次气泡） |

主题子菜单（`:4164-4177`）：`auto 自动（按节日）`、`default 默认`、`christmas 圣诞`、`lunar_new_year 春节`、`halloween 万圣节`、`mid_autumn 中秋`、`valentine 情人节`、`sakura_spring 樱花春日`。每项 Header = `'* ' + label`（当前 `ThemeChoice`）或 `'  ' + label`（非当前，两空格占位）；**不用 IsCheckable/复选框**（旧 WPF 主题下 IsCheckable 会全部显示勾选；且 PowerShell 大小写不敏感会 alias，所以循环变量是 `$choiceKey`）；`Update-ThemeChecks`（`:802-811`）只改 Header 文本来刷新单星。点击 → `Set-PetThemeChoice(item.Tag)`。当前选择是原始 choice（`auto` 也算一项，高亮 `* 自动（按节日）`）。

外观模板：
- `pet/context-menu-template.xaml`：`Border Background=#FAFAFA BorderBrush=#C4C4C4 BorderThickness=1 Padding=2`，内仅 `ItemsPresenter`（平铺、无左图标列；脚本测试要求 context template 不含 `Separator` 视觉）。脚本把 `$menu.Template = ContextMenuTemplate`，并对 `$menu` 设 `FontFamily=UiFont, FontSize=13.0`，TextFormattingMode=Display、TextRenderingMode=Aliased。
- `pet/menu-template.xaml`（每个 MenuItem 的 ControlTemplate）：RootBorder Transparent/0；两列 Grid（`*` + Auto）；HeaderPresenter 列 0，Margin `10,4,12,4`（**左对齐**，无 icon gutter）；右侧子菜单箭头列 1，Path `M 0 0 L 4 4 L 0 8 Z`，Fill `#333333`，Margin `0,0,8,0`，仅 `HasItems=True` 显示；Popup `Placement=Right, VerticalOffset=-3, AllowsTransparency=True, PopupAnimation=None`，其 Border `Background=#FAFAFA BorderBrush=#BFBFBF BorderThickness=1 Padding=2`；`IsHighlighted` → RootBorder.Background `#E5F1FB`；`IsEnabled=False` → Opacity 0.45。
- 字体：`$UiFont` 从 `AssetsDir/fonts` 的 `fusion-pixel-12px-proportional-sc.ttf` 以 WPF 字体 URI `./#Fusion Pixel 12px Proportional zh_hans` 加载（`:3381-3388`）；失败回退 `Microsoft YaHei UI`。菜单文字 13.0 DIP，ToolTip 12，装修提示 10，状态栏 12，聊天气泡 11，队列徽标 12 加粗。

### 4.2 托盘（`NotifyIcon`，`:4539-4592`）

- 图标：`AssetsDir/whale-tray.ico`（`pet/whale-tray.ico`，14,477 字节）；缺失回退 `System.Drawing.SystemIcons.Application`。
- Tooltip：`tray.Text = '鲸鱼工位 · 点击重新打开'`。
- 托盘菜单（ContextMenuStrip，GDI 像素字体 12px，来自同一 ttf 的 PrivateFontCollection）：
  1. `显示鲸鱼工位` → `Show-PetFromTray`
  2. `回到右下角` → `Reset-PetPosition; Show-PetFromTray`
  3. 分隔线
  4. `退出桌宠（彻底）` → `Close-Pet`
- 左键单击托盘图标（`MouseButtons.Left`）→ `Show-PetFromTray`；右键→托盘菜单。
- `Hide-PetToTray`（`:1417-1431`）：`Window.Hide()`；`Timer.Stop()`（停掉 40ms 主循环，隐藏期间约 0% CPU；bridge 仍在跑、状态文件仍可更新）；首次隐藏显示气泡 `ShowBalloonTip(1800, '鲸鱼工位', '桌宠已收到托盘，点右下角的小鲸鱼图标就能重新打开。', Info)`（`$TrayTipShown` 只显示一次/进程生命周期）。
- `Show-PetFromTray`（`:1433-1444`）：`Window.Show()`、`WindowState=Normal`、`Topmost=true`、`Window.Activate()`（原实现会激活；Go 建议不抢焦点）、若 Timer 未启用则 `Timer.Start()`；日志 `pet shown from tray`。
- `Close-Pet`（`:1401-1405`）：`Timer.Stop()`、`Remove-TrayIcon`（Visible=false、Dispose）、`Window.Close()`；窗口关闭前 `Add_Closing` 保存位置，关闭后 `Add_Closed` 移除托盘；进程结束。托盘菜单的“退出桌宠（彻底）”是唯一退出入口；窗口右键菜单只有“收起桌宠（托盘）”，没有退出项。
- 外部生命周期：`Update-Simulation :2706-2709` 每 1000ms 检查 `HostPid` 进程是否存活，不在则 `Close-Pet`；`Read-StateFile` 若 `payload.instanceId` 与启动 `-InstanceId` 不匹配则日志 `state instanceId mismatch; exiting old pet` 并 `Close-Pet`。

---

## 5. 持久化（主题、位置与全部文件）

### 5.1 主题 `theme.txt` 与自动节日规则

- 文件：`%LOCALAPPDATA%\dsh-whale-pet\theme.txt`（`:55`）。内容：原始选择字符串，`auto` 或 7 个主题 key 之一（`default`, `christmas`, `lunar_new_year`, `halloween`, `mid_autumn`, `valentine`, `sakura_spring`）；`Set-PetThemeChoice` 写入的是 `$choice`（不是解析后的主题名）。启动时（`:3411-3416`）：读文件并 `.Trim()`；若为 `auto` 或 `ThemeFiles` 的 key 则采用，否则 `ThemeChoice` 保持 `auto`。随后 `ThemeName = Resolve-ThemeChoice(ThemeChoice)`。
- `Get-HolidayTheme(date)`（`:432-450`）按以下顺序返回（`Resolve-ThemeChoice('auto')` 仅启动时解析一次，日期变化不会在运行中自动切换；手动主题跨启动保留）：
  1. 圣诞：12月18日–27日 → `christmas`。
  2. 万圣节：10月25日–31日 或 11月1日–2日 → `halloween`。
  3. 樱花春日：3月20日–31日 或 4月1日–15日 → `sakura_spring`。
  4. 情人节：2月12日–16日 → `valentine`（固定公历窗口；放在农历之前，与春节重叠时情人节优先）。
  5. 农历（`ChineseLunisolarCalendar`；闰月处理：`leapMonth>0 && lunarMonth>=leapMonth` 时 `lunarMonth-=1`）：
     - 腊月（12月）廿八至三十 或 正月（1月）初一至十五 → `lunar_new_year`；
     - 八月（8月）十二至十八 → `mid_autumn`。
  6. 其它 → `default`。
- 主题文件映射（`:45-53`）：`default→room_empty_base.png`、`christmas→room_empty_christmas.png`、`lunar_new_year→room_empty_lunar_new_year.png`、`halloween→room_empty_halloween.png`、`mid_autumn→room_empty_mid_autumn.png`、`valentine→room_empty_valentine.png`、`sakura_spring→room_empty_sakura_spring.png`（均在 `AssetsDir`）。
- 切换动作（`Set-PetThemeChoice :813-849`）：`resolved=Resolve-ThemeChoice(choice)`；若不在 ThemeFiles 则返回；加载新背景 Bitmap 设置 `BgImage.Source`；刷新命中位图 `BgHitBitmap`（从新文件 clone，旧图 Dispose）；更新 `ThemeChoice=choice`、`ThemeName=resolved`、`BgPath=path`；`Resolve-PropCollisions` → `Update-PropVisuals` → `Update-SlotVisuals`；确保主题目录存在后 `WriteAllText(ThemePrefFile, choice, UTF8)`；`Update-ThemeChecks`；日志。失败只记日志 `theme switch failed`，不改变旧状态（除已加载前状态外）。

### 5.2 窗口位置 `position.json`

- 文件：`%LOCALAPPDATA%\dsh-whale-pet\position.json`（`:1334`）；格式 `{"left":<double>,"top":<double>}`（compressed JSON，UTF-8；WPF `Window.Left/Top`，单位 DIP；无版本号）。
- 默认位置 `Get-DefaultPosition`（`:1336-1339`）：`wa = SystemParameters.WorkArea`（主屏工作区，DIP）；`Left = wa.Right - W - 24.0`、`Top = wa.Bottom - H - 24.0` → 相对主屏工作区右下角留 24 DIP 边距。
- 加载 `Load-Position`（`:1341-1378`）：读 `left/top` 为 double；**校验窗口中心** `(left+W/2, top+H/2)` 是否落在任一显示器的工作区内；换算：`scale = PrimaryScreen.Bounds.Width (物理px) / SystemParameters.PrimaryScreenWidth (DIP)`，对 `Screen.AllScreens` 每个 `WorkingArea` 的 Left/Top/Right/Bottom 都除以 `scale` 后与中心点比较（闭区间）。校验通过返回保存值；文件缺失/解析失败/中心不在任何工作区 → 默认位置。**多显示器校验刻意不用所有屏幕的并集矩形**（避免不同尺寸/偏移屏幕间死角和拔掉副屏后保存到不存在位置）。
- 保存 `Save-Position`（`:1380-1388`）：确保目录存在，写 `Window.Left/Top` 的 compressed JSON。**触发时机**：① 窗口拖动结束的 MouseUp 且 `wasDragging`（`:4437-4438`）；② 菜单/托盘“回到右下角”的 `Reset-PetPosition`（`:1394-1399`：设默认位置并 `Save-Position`）；③ `Window.Closing`（`:4455-4459`，包括托盘退出/主进程退出）。启动不保存；单纯点击、打开会话、托盘隐藏、装修拖动都不保存位置。
- DPI 换算：`Get-DpiScale` 用 `VisualTreeHelper.GetDpi(window)` 得 `DpiScaleX/Y`；窗口拖动位移 `dx/dy` 是屏幕物理像素，因此 `Left = DownLeft + dx/dpi.X`、`Top = DownTop + dy/dpi.Y`（`:4378-4382`）。WPF `Left/Top` 语义按 DPI 缩放；Go 建议保存窗口左上角的**物理屏幕像素**或同时存 monitor/DPI，再做相同的工作区校验（用 `MonitorFromWindow/GetMonitorInfo` 的 `rcWork` 物理像素），避免混合 DIP。

### 5.3 全部落盘文件速查

| 文件（均在 `%LOCALAPPDATA%\dsh-whale-pet\` 除非注明） | 写入者 | 格式/关键字段 | 触发 | 当前写方式 |
|---|---|---|---|---|
| `theme.txt` | pet | 纯文本 choice（`auto`/key） | 主题菜单点击 | `File.WriteAllText` 非原子 |
| `position.json` | pet | `{left,top}` DIP | 窗口拖动松手/回到右下角/窗口 Closing | `File.WriteAllText` 非原子 |
| `furniture_v2.json` | pet | map id→`{slot,flip,x,y}` | 摆件拖动松手/单击翻转/摆件归位 | `File.WriteAllText` 非原子 |
| `workstations_v1.json` | pet | map `s0..s5`→`{deskX,deskY}` | 工位拖动松手/工位归位；加载脏数据时回写 | `File.WriteAllText` 非原子 |
| 状态文件：`%TEMP%\dsh-whale-pet-<hostPid>-<instanceId前8位>.json` | DSH 插件 `index.js:113,116-138`（node 侧）；pet 只读 | `{instanceId, hostPid, bridgePort, sessions:[{id,title,state,updatedAt,subagents:[{id,state}]}], inputFocused, updatedAt}` | host 状态更新时；pet 启动时传入 `-StateFile` | win32 下**原地覆写**（注释称避免 rename-over-existing 的 EPERM）；pet `FileShare.ReadWrite\|Delete` 读取 |
| 日志 `%TEMP%\dsh-whale-pet.log`（可由 `-LogFile` 指定） | pet | `[timestamp] message\r\n` 追加 | 运行时/错误 | `AppendAllText` 非原子，吞异常 |

---

## 6. 体检报告问题逐条核实（当前源码证据）

> “报告”指任务消息 §6 列表与工作区 4603 行快照（含未提交修复）对比；对 HEAD `bee4e53` 的差异另标。

### P0-1 摆件阴影必须设 Width/Height — **属实（HEAD）；工作区已修**
- HEAD：`Update-PropVisual` 只设 `$shadow` 的 Canvas Left/Top/ZIndex/Visibility，未设 Width/Height；`Initialize-Props :1252-1257` 新建 `Ellipse` 未给尺寸 → WPF `Ellipse` 默认 Width/Height 0（FrameworkElement 默认 0），阴影定位正确但完全不可见。**报告结论与 HEAD 一致**。
- 工作区快照 `:1064-1076` 已新增 `$shadow.Width = $sw; $shadow.Height = $shH`（`sw=max(8,round(width*scale*S*0.72,1))`，`shH=max(4,round(sw*0.32,1))`）。Go 渲染需按此尺寸绘制椭圆阴影（见 §1.5），不要沿用 0 尺寸。
- 备注：`Set-IdleShadow`（`:1652-1666`）给鲸鱼阴影设了 Width/Height；`SubShadow` 在创建时设。受影响仅 prop 阴影。

### P0-2 拖动工位松手后要重算在途行程（in/return/walk），路径不能只是死直线穿桌 — **属实；工作区仅部分修复**
- 现状（工作区）：
  - `Set-StationPathFromDoor`（`:537-541`）仍硬编码 `door(455,360) → (seatX-78, seatY-6) → (seatX,seatY)` 的 3 点直线；默认工位/移动到任何锚点都不绕行，路径会穿过其它桌/摆件（Go 迁移时不能用这条直线）。
  - `Update-StationLayout` 新增了两部分：① `:3936-3951,4052-4055` 对 `in/out` 阶段按旧路径进度比例重设 `PhaseStarts`，让新路径从相同百分比继续（但路径本身仍是新 3 点直线，不是障碍绕行）；② `:4056-4068` 对 `return` 阶段直接取“当前点到 `s$i`”两点直线并重算 total/duration。**没有**对 `away` 的 `walk`（去喝水/闲逛/聊天途中）重新寻路；`Get-IdleRoutePoints` 仅重写端点坐标（`:1834-1842`），静态 `idle_routes.json` 内部点不更新；`Get-IdleDrinkRoute` 等仍走静态路径。
  - 另外 `Update-StationLayout` 在拖动 MouseMove 每次换目标锚点时就被调用（`:4332-4335`），不是只在松手；所以 `in/out` 进度比例保持逻辑会频繁重置 PhaseStarts，可能造成偏移，但总位移不突变（Go 建议在松手提交时一次性重算路径并保留已完成比例）。
- Go 要求（基于 `PlacementSlots` 的轻量动态寻路，障碍=桌/摆件足迹）：
  1. 节点 = 78 个可见地砖格（可再加 door、各 seat/stand 端点作为临时端点）；边 = 两个格子中心差属于等距邻接 `(±55.5,±27.75)` / `(±111,0)` / `(0,±55.5)`（即 3×3 生成式 `ii,jj∈{-1,0,1}` 的 8 邻域，容差 ±1.0px）——注意这 8 个方向在屏幕上是斜向/正交混合，不要用普通四邻域曼哈顿距离。代价用欧氏边长（或等权，均为约 62 或 111 原生 px，取真实距离）。
  2. 障碍集合：所有其它工位的完整 3×3 足迹（`footprintSlots`）∪ 所有当前可见摆件足迹（包括设施/节日摆件，按当前 slot/flip）∪ 对“去自己新座位”的行程可排除目标工位自己的新 3×3（否则目标座位落在其 3×3 内会不可达）；旧驻留点已释放。移动中可对被拖工位旧足迹解除障碍、新足迹加入。空闲行走网络节点 s0..s5 动态取 `seatX/seatY`；若能，可把 door/stand/chat spot 映射到最近的可通行格再连边，避免静态路径穿桌。
  3. 重算触发：工位拖动**提交/松手**（也可每帧但不改变顶点的中间跳变），以及摆件放置导致障碍变化时（至少 `Sync-IdleDrinkTrips` 的饮品途程目标设施足迹变化）；输入行程类型：`in`（door→新 seat）、`out`（新 seat→door 反向）、`return`（当前位置→新 seat）、`away walk`（当前 activity 目的地；若目的地是旧工位或被挡，重算到同一活动目标/最近可通行格，并保留活动计时）、`stay`（饮水停留点/打盹点不变，仅位置基准随工位更新）。保留已走距离/进度：用 `travelled / oldTotal` 或按剩余时间重算 `duration = newTotal/speed*1000`，并设置 `startedAt = now - oldTravelled/newSpeed`（或保留进度比例）；已处于 `stay` 的直接把 stayAt 迁到新座位/设施落点。
  4. 路径平滑：A* 输出格心序列，首尾连接 door/stand/seat 时用最近可通行格；至少保证不穿过 `footprintSlots` 和摆件矩形/足迹。
- 当前源码还缺 `walk` 重算和格子障碍寻路（仅端点和直线），**不能认为 P0-2 已修完**。

### P0-3 拖动工位期间在座鲸鱼/帽子/气泡/dot 要同步跟随 — **属实（HEAD）；工作区已加等价实现**
- HEAD：`Update-StationLayout` 只移动桌、椅、overlay、子鲸鱼基点；`Render-Seated`（`:2981-3078`）在下一个 40ms tick 才按 `station.seatX/Y` 重画 WhaleImgs/HatImgs/BubbleImgs/DotImgs；拖动时 MouseMove 连续调用 Update-StationLayout，屏幕上的在座鲸鱼/帽/气泡/dot 会滞后到下一 tick（拖太快看得到脱节）；`Render-Seated` 本身位置来源正确（`station.seatX/Y` + `EffectOffsets`）。
- 工作区快照 `:4006-4044`：当 `Seats[i]` 处于 `at`/`linger`，按 `ΔseatX*S, ΔseatY*S` 平移可见的 `WhaleImgs[i]`、`HatImgs[i]`（并设 Z=round(seatZ)）、`BubbleImgs[i]`、`DotImgs[i]`；下一次 `Render-Seated` 会用新 station 坐标重新设定一致位置。**go 版应在 `UpdateStationLayout` 内同步重算/重绘这些 sprite 位置（或直接每帧从座位锚点推导位置，不依赖增量平移**，避免累计误差；每次拖拽跳格都应用 delta 也可，但用绝对位置更稳）。
- 残余观察：子鲸鱼 sprite 当前位置在 `Update-StationLayout` 里只更新 `SubBaseX/Y` 与 Z，不立即平移已可见的 `SubImgs`（等 `Render-Subwhales` tick）；overlay/椅子通过 `Set-ImagePosition` 立即移动。若要求“所有附属物”同步，Go 一并按绝对坐标即时重排。

### P1-4 `Set-StationGeometry` 偏移与注释不一致 — **属实**
- 代码 `:525-535`：`seatX=dx-62, seatY=dy-4, seatZ=seatY+30, monX=dx+12, monY=dy-121`。
- 注释 `:510-512`：`seat = recommended desk pivot + (-55,+20)`、“20 native px below the desk anchor”；与代码 `(-62,-4)`、seatZ 比 deskY 大 26 不一致。默认 Stations 数值按代码公式生成，`monitor` 注释 `(12,-121)` 与代码一致。报告结论成立；Go 以代码公式为准并改注释/文档。

### P1-5 42 处空 catch 改日志 — **属实（42 处）**
- 对 4603 行快照全文正则 `\bcatch\b` 共 63 处，其中空内联 `catch\s*\{\s*\}` 共 **42** 处（HEAD 同为 42）。许多是 `try { ... } catch { }`（如 `Write-PetLog` 自身 `:23`、注册表/UI 初始化、`Set-PetThemeChoice` 内刷新命中位图、`Update-Simulation` 内部分逻辑、菜单事件等）。其余 catch 已有日志或返回默认值。
- Go 无异常，改为显式 `if err != nil { log... }` / 错误返回；禁止静默丢弃错误（至少带操作名、错误文本节流写日志；图像/资源失败回退并记 warning）。建议日志采样/限速避免 40ms tick 刷屏。

### P1-6 固定 40ms 主循环改动态降帧 — **属实（HEAD/工作区均为固定 40ms，隐藏停表已存在）**
- 快照 `:4465-4466`：`DispatcherTimer.Interval = 40ms`（25fps），启动 `Timer.Start()`（`:4596`）；`Hide-PetToTray :1422` 已 `Timer.Stop()`，`Show-PetFromTray :1440` 恢复；所以“隐藏到托盘停表”已实现，不是待做项（Go 保持）。无基于状态的动态间隔：行走/门动画/拖拽/切换主题仍 40ms，全员静坐待机也 40ms。
- Go 目标：动态帧间隔——有鲸鱼在行走进出（`enter_run/sneak_out` 或 idle trip walk/leave）、门动画非 closed/opening/closing、正在拖动窗口/摆件/工位、正在切换主题/重载资源、座位退场/入场时用 40ms（25fps）；全员静坐待机（6 席均 at/linger 且无门动画/拖动/主题切换）降为 125ms（8fps）；隐藏到托盘停帧定时器（仅托盘/消息泵运行）；状态文件变化/鼠标按下/菜单操作/托盘显示唤醒。实现：`SetTimer(hwnd, ID, intervalMs, NULL)` 动态改 interval，或 `MsgWaitForMultipleObjects` 超时随状态切换；切换后重设定时器并记录下一帧时间。

### P1-7 状态文件读写竞态 — **属实（固有）**
- 宿主 `index.js:116-138`：Windows 下 `fs.writeFileSync(stateFile, payload,'utf8')` **原地截断+写**（不是 tmp+rename；非 Windows 才 rename）。因为 pet `FileStream` 以 `FileShare.ReadWrite|Delete` 打开（`:3149`），rename-over-existing 会 EPERM，故宿主选择原地写。
- pet `Read-StateFile`（`:3143-3188`）：每 tick 先 `Get-Item` 取 `LastWriteTimeUtc.Ticks:Length` 作为 sig；相同则跳过；读取用 `FileStream` + `StreamReader` 全读，然后 `ConvertFrom-Json`；解析成功且 `instanceId` 匹配后才更新 `LastStateSig`；解析失败 catch 记 `state read failed: ...`，下个 tick 因 sig 未更新会重试（这点已可自愈）。但读取瞬间仍可能读到半截 JSON（无锁；`FileShare` 允许多写）；`instanceId` 不匹配则退出旧进程；`payload.sessions` 非数组/缺字段时 PowerShell 的宽松处理可能丢字段。
- 宿主持久化文件（theme/position/furniture/workstations）都是 `File.WriteAllText` 直接覆盖，崩溃/并发时可能截断或留半文件（多实例同时写会互相覆盖）。
- Go 侧要求：① 读状态：单次 `os.ReadFile` 后 `json.Unmarshal` + 结构校验（instanceId/sessions 类型、限长，失败则保留上次有效快照并在下个 tick 重试，不更新签名；或 3 次 5-20ms 退避重试）；文件打开用 `FILE_SHARE_READ|WRITE|DELETE`（`CreateFileW` 或 Go `os.Open` 在 Windows 默认共享读/写/删除，实际 Go `os.Open` 使用 `FILE_SHARE_READ|WRITE|DELETE`）。首次读取失败/文件暂缺显示空场景不崩溃；监听变化用 mtime+size 或 USN/ReadDirectoryChangesW 均可（简单轮询每 40-125ms 检查 stat 即可）。② 写主题/位置/家具/工位：写临时文件（同目录 `*.tmp.<pid>`，`CreateFile`）→ `Sync`/关闭 → `MoveFileExW(tmp, dst, MOVEFILE_REPLACE_EXISTING|MOVEFILE_WRITE_THROUGH)`（或用 `ReplaceFileW`）；失败保留旧文件并记日志；读容忍 UTF-8 BOM/空白。多实例用互斥/单实例锁（如命名 Mutex 或锁文件）避免同时写同一 `%LOCALAPPDATA%` 文件。③ 状态文件由宿主写，Go pet 只读；若未来 Go 也负责写状态，需与宿主约定同样使用原子写或原子 rename 并调整共享标志（否则回到 EPERM 问题）。

### 6.8 报告未列但取证发现的问题（供修复/排期）
1. **`tests/pet-tests.ps1` 测错脚本且断言过时**：`:51` `$petc = Join-Path $petDir 'desktop-pet.ps1'`，不是 `desktop-pet-modular.ps1`。其 `v3.1 deco props`（`:573-678`）断言 14 格、water 36×52/2.9×/defaultSlot 5、coffee 42×52/3.0×/defaultSlot 2、polygon 13.25/6.5 等；当前 modular 为 78 格、props_v32（68×126/94×126 等）、默认 slot 8/27、polygon 13.875/6.9375。`tests/run.test.mjs:361-415` 也只测旧 `desktop-pet.ps1`。**现有 “v3.1 deco props” 测试不能作为 Go UI 回归基线**；Go 需新建针对上述 modular 数据的单测（或先修测试）。
2. **`Update-Tooltip` 和 `Test-InteractivePoint` 是未接线的死代码**（各只出现 1 次定义；详见 §3.1）。WPF Image ToolTip 才是现状；底部状态栏/装修悬停提示实际不刷新。Go 规格应明确采用哪种，别误以为底部提示已生效。
3. **默认工位在 `Test-StationAnchor` 下几乎不可拖**：默认布局下合法锚点 0/0/2/1/0/3，默认工位自身因相邻 3×3 重叠全不通过（§2.2 实测）。若这是最新 bee4e53 规则的预期效果，需要产品确认；否则应重新设计 3×3 预留与工位间距/重叠规则，或把“子鲸鱼预留”从硬性 9 格改为仅排除真实占地格。
4. **`mooncakes_table` 默认锚点与工位冲突**：`defaultSlot=61` 落在默认工位 3 的 3×3 内，靠 `Resolve-PropCollisions` 才挪到 slot 71 (335.5,544.2)；`Reset-PropPositions` 先写 61 再等下次 resolve，且加载时 `Find-NearestSlot` 排除 `FixedOccupiedSlots`（会把 61 排除）→ 存档坐标路径与 slot 路径可能行为不一，Go 应以“先算合法锚点再落盘”的确定性流程重写。
5. `Get-DefaultPosition` 使用主屏 `WorkArea`，Load-Position 校验用所有屏幕工作区（除以主屏 scale）；混合 DPI 多屏时 DIP 语义不完全一致，Go 需明确坐标单位（建议物理像素）。
6. `Hide-PetToTray` 的 `Window.Hide()` 在 WPF 中是否触发 `Closing` 不会（Hide 不等于 Close），位置不会因隐藏保存——与 Save-Position 触发时机一致（仅拖动/归位/Close）。

---

## 7. Go 包设计建议（输入/交互层 vs 渲染/仿真边界）

### 7.1 分层与职责
```
cmd/whalepet/main.go            参数解析(-state-file/-bridge-url/-instance-id/-host-pid/-assets-dir/-log-file)、单实例、装配、消息循环
internal/model/                纯数据结构与常量(PropDef, PropState, Station, Tile, Theme, Seat, Session, DragState...)
internal/layout/               78 格数据、3×3 足迹、占格/冲突解决、TestStationAnchor、FindNearestFreeSlot/StationAnchor、A* 寻路
internal/sim/                  座位协调、闲置行程、门动画、动画帧选择、z 序计算；纯函数 Tick(now, state) 无 Win32
internal/persist/              theme/position/furniture/workstations 的原子读写 + 校验；state JSON 轮询/校验
internal/bridge/               GET /open（异步）、state 文件读取；不含 UI
internal/win32/                user32/gdi32/shell32/kernel32 syscall：LayeredWindow、Tray、PopupMenu、Timer、DPI、显示器工作区
internal/render/               软件 RGBA 合成 (预乘 BGRA)、PNG/ICO/TTF 像素字体光栅化、场景快照 -> DIB -> UpdateLayeredWindow
internal/input/                原生命中检测、鼠标/键盘/菜单/托盘事件 -> 语义 Command；拖动状态机
```
- **单一 UI goroutine 拥有全部可变状态**（mode、props、stations、拖拽、窗口位置、菜单状态）；后台 goroutine 仅读 state 文件并通过 channel 投递快照/错误；`/open` 请求在点击时异步发出（超时 3s），不阻塞 UI。
- 事件层只产生语义事件：`PointerDown{Pos,Button}`, `PointerMove{Pos}`, `PointerUp{Pos}`, `Key{Esc}`, `MenuCommand{ID}`, `TrayCommand{ID}`, `ThemeChanged`, `Tick{Now}`。`layout` 负责坐标与约束；`sim` 负责时间推进；`render` 只读一个 `Scene` 快照（每项 `{Sprite, SrcRect, DstRect, Z, Opacity, Flip, Clip}`，按 Z 稳定排序；UI 叠加物如 Slot 高亮/提示/菜单由 renderer 分别处理）。不要让 `sim` 直接操作 HWND/菜单，也不要让 Win32 命中逻辑重复 layout 的公式（每帧由 render/layout 生成 hit 区域供 input 用）。
- 依赖只允许 Go 标准库 + `syscall.NewLazyDLL`（离线工具链要求见 `docs/go-port/toolchain.md`：GOPROXY=off, CGO_ENABLED=0, go1.27.5）。PNG 解码用 `image/png`；像素字体若需忠实还原，可用 `golang.org/x/image/font` 不可用 → 需自带 TTF 光栅器或简化点阵渲染（或退化为 GDI `TextOutW` 在内存 DC 画字再合成）；托盘菜单若用原生 `TrackPopupMenuEx` 则字体是系统菜单字体，若要像素字体需自绘弹出菜单（参考 menu-template.xaml 的 10,4,12,4 布局与颜色）。

### 7.2 建议数据结构（字段与源码一一对应）
```go
type Point struct{ X, Y float64 } // 原生 1039x756 坐标
type PropDef struct {
    ID, Kind, Theme, Label, File string
    Width, Height, PivotX, PivotY, Scale float64
    DefaultSlot int
    Footprint []Point          // mooncakes: {{-55.5,-27.75}}
    InteractX, InteractY float64
    DrinkLabel, WalkLabel string
}
type PropState struct { Slot int; X, Y float64; Flip bool }
type Station struct {
    DeskX, DeskY, SeatX, SeatY, SeatZ, MonX, MonY float64
    DefaultDeskX, DefaultDeskY float64
    Path, RevPath []Point
    Total, EnterMs, ExitMs float64
    FootprintSlots []int
    DeskSlot, SeatSlot int
}
type DragKind int // DragNone, DragWindow, DragProp, DragDesk
type DragState struct {
    Kind DragKind; Active bool; StartedMoving bool
    PropID string; DeskID int
    OffX, OffY float64             // 原生偏移（prop/desk）
    DownLocal Point; DownScreen Point // DIP 本地 / 物理屏幕 px
    DownLeft, DownTop float64      // 窗口左上（DIP 或统一物理px）
}
type UIState struct {
    DecorMode bool
    Drag DragState
    SlotTarget int                 // -1
    StationValidSlots, StationTargetSlots []int
    HoverSeat, HoverDesk int
    HoverProp string
    ThemeChoice, ThemeName string
}
type SceneSprite struct { Asset string; Src image.Rectangle; Dst RectF; Z int; Flip bool; Opacity float32 }
type Config struct { StateFile, BridgeURL, InstanceID, AssetsDir, LogFile string; HostPID int }
```
- 布局常量表直接由脚本抄成 Go 常量/表：`PlacementSlots [78]Tile`、`StationDefaults [6]Station`、`PropDefs [8]PropDef`、`ThemeFiles/ThemeLabels`、`TrayMenu/ContextMenu` 定义；避免运行时从 PS1 解析。把 78 个坐标顺序编号（0-based = 源码下标），单元测试校验 `len==78`、各 defaultSlot 解析、footprint 期望等。
- 动画：鲸鱼/子鲸鱼/表情/门/背景均可先按脚本状态机实现；主循环 `Tick(now)` 用 `dt` 限幅 200ms（`Update-Simulation :2591-2592`）。动画帧相位 `idx = floor((now + i*83ms)/frameMs) % frames`（鲸鱼/子鲸鱼/闲置区别见各 Render 函数），帽子按 `HatOffsets`/`HatFrameDeltas` 跟随头部。
- 命中检测函数（纯函数）：
  `HitSeat(x,y DIP) int`（6 个 HitBox 顺序）、`HitProp(x,y native) string`（PropOrder 后者覆盖）、`HitDesk(x,y native) int`（y 最大）、`HitInteractive(x,y DIP) bool`（含背景 alpha>24，如启用透明穿透）。拖动阈值常量：窗口 4 物理 px；prop/desk 2 原生 px；位置判等 0.01 原生 px；加载坐标吸附 ≤48 原生 px（平方 2304）。
- 保存/恢复：启动顺序须复刻——读取工位存档并校验（只接受边界+完整 3×3）→ 派生几何/path/时长 → `UpdateDynamicOccupiedSlots` → 初始化 props（读 furniture、x/y→最近格≤48 或 slot、Resolve、建 SlotShapes）→ 读取主题（启动前）→ 建窗口/字体/菜单/事件 → 载入位置 → 显示。
- 测试基线建议：为 layout/persist 写表驱动测试（78 格、8 props 默认 slot/坐标、mooncakes 冲突→71、工位 6 默认坐标、TestStationAnchor 边界/门清/3×3/重叠、load 校验脏回写、状态 JSON 半截重试、原子写）；UI 层用假时钟渲染 PNG 对比（沿用旧测试思路但更新到 modular 脚本数据）。

### 7.3 实现优先级与验收清单
1. 先做纯 Go 的 `model/layout/persist/sim`（可单测、无窗口），把 §1-§2 的表与算法、§5 文件、§6 P0-2 寻路落下来。
2. 再做 `win32/render/input`：分层窗口（透明像素穿透/或整窗命中）、拖动、点击打开会话、右键菜单、托盘隐藏/恢复、位置保存；用假时钟+截图/像素 diff 与 WPF 版对照。
3. 性能：全员静坐无拖动时 125ms tick；行走/门/拖拽/主题切换 40ms；隐藏托盘停帧定时器；日志限流；避免每帧重读/解码资源（字体/位图/菜单缓存复用，ToolTip 对象缓存可映射为状态缓存）。
4. 回归：确认未改坏旧的托盘、主题、位置校验、`Open-Session` 行为；修掉 §6.8 的测试错指/死代码/工位可拖锚点问题或在 Go 里明确采用新规则并记录差异。
