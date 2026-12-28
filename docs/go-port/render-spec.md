# dsh-whale-office 渲染规格（WPF → Go + Win32 UpdateLayeredWindow）

> 分析对象：`pet/desktop-pet-modular.ps1`（UTF-8 BOM，PowerShell 5.1 + WPF）。
> 本文行号以 **2026-12-23 18:30 的工作树快照**为准：4603 行，SHA-256 `FED5A60471162AED10F7DCD870AA17BF5685458B36ABA71A66D1A7B9B9F0AD64`。
> 该快照相对 `git HEAD`（4501 行）已有队友的未提交修复：摆了阴影宽高、工位拖动同步、路线节点跟随工位、BOM 保持。HEAD 行号换算：原 1068 行后 `+4`，原 1864 行后 `+17`，原 4003 行后 `+36`，原 4069 行后 `+102`。读写时若文件继续变化，请以函数名定位。
> 约定：`原生坐标/native` = 1344×756 房间逻辑坐标；`DIP` = WPF 设备无关像素；`S=0.25`。`ok`。

---

## 1. 逻辑画布、裁剪、缩放、DPI、分层窗口

### 1.1 核心常量（脚本 32-53、39-43）

| 名称 | 值 | 含义 |
|---|---|---|
| `W` | `259.75` DIP | 窗口/Canvas 宽 |
| `H` | `189.0` DIP | 窗口/Canvas 高 |
| `S` | `0.25` DIP/原生像素 | 原生房间坐标 → Canvas DIP |
| `CropX, CropY` | `152.0, 0.0` | 裁剪原点（原图像素） |
| `CropW, CropH` | `1039.0, 756.0` | 裁剪区域（原图像素） |
| `WhaleScale` | `4.4` | 鲸鱼/帽子 40×40 帧的显示倍率（相对原生帧像素） |
| `PivotX, PivotY` | `20.0, 32.0` DIP | 鲸鱼/帽子帧内锚点（帧像素；与 `WhaleScale` 相乘） |
| `EffectScale` | `3.5` | 16×16 状态气泡/圆点倍率 |
| `EffectSize` | `16.0` | 效果帧边长 |
| `SubScale, SubPivotX, SubPivotY` | `3.4, 14.0, 18.0` | 子鲸鱼 28×24 帧倍率与锚点 |
| `CooldownMs` | `20000.0` | 空闲 20 s 冷却（DebugIdleAfterMs 相关） |

校验：`259.75 / 0.25 = 1039`，`189.0 / 0.25 = 756`，因此 **DIP 坐标 ×4 = 原生房间坐标**。

### 1.2 坐标换算

设房间原生点 `(nx, ny)`：

```
DIP:        dx = (nx - 152.0) * 0.25 ;  dy = (ny - 0.0) * 0.25
屏幕物理px: px = (nx - 152.0) * 0.25 * (dpi/96)
           py =  ny          * 0.25 * (dpi/96)
反算:       nx = dx / 0.25 + 152.0 ;  ny = dy / 0.25 + 0.0
```

- 96 DPI（dpiScale=1）：窗口约 **260×189 物理像素**（WPF 布局 259.75×189 DIP，物理尺寸由窗口管理器按设备像素取整；`round(259.75)=260`、`189`）。每 4 个原生像素压成 1 个物理像素。
- 192 DPI（200%）：约 519.5×378 → 520×378 物理像素；384 DPI（400%）时恰为 **1039×756**，与离线调试 PNG 1:1。
- 所有精灵的 `Canvas.Left/Top` 都是 DIP；`Stretch=Fill`，宽高写死为“源帧像素 × 倍率 × S” DIP。
- `Window.UseLayoutRounding=true`、`SnapsToDevicePixels=true`（3353-3354 旧行，现 3353-3354+0 同）：WPF 会把布局原点吸附到整设备像素；在 384 DPI 调试渲染中等价于按 1 原生像素量化。Go 可直接用浮点坐标，允许 ±1 逻辑像素差异。
- DPI 只在两处显式读取（`Get-DpiScale` 1325-1332）：拖动窗口时 `Window.Left = DownLeft + dx/dpi.X`、`Top = DownTop + dy/dpi.Y`（4380-4382）；其余渲染全部用 DIP，由 WPF 统一乘 `dpi/96`。`Load-Position`（1341-1378）用主屏物理宽 / `SystemParameters.PrimaryScreenWidth` 推 `scale` 校验保存的中心点，默认位置 `WorkArea.Right - W - 24`、`WorkArea.Bottom - H - 24`（DIP）。

### 1.3 裁剪

- Canvas 固定 `259.75×189` DIP（3356-3360 区域、现 3373-3377），内容超出窗口即被裁剪；没有显式 `Clip`，裁剪边界 = `(0,0)-(259.75,189)` DIP，即原生 `(152,0)-(1191,756)`。
- 背景 `room_empty_*.png` 是完整 **1344×756** 图，不是 1039×756 裁剪图：绘制尺寸 `1344*0.25 = 336` × `756*0.25 = 189` DIP，位置 `((0-152)*0.25, (0-0)*0.25) = (-38.0, 0.0)` DIP（3482-3492），因此左侧 38 DIP（152 原生像素）被窗口左边界裁掉。`pet/office_bg_*_cutout.png`（940×688）是旧素材，当前脚本**不加载**；`pet/props/`（旧低清）也**不加载**，实际加载 `props_v32/`（376-411）。

### 1.4 分层窗口与逐像素 alpha

- WPF 窗口：`WindowStyle=None`、`ResizeMode=NoResize`、`Topmost=true`、`ShowInTaskbar=false`、`ShowActivated=false`、`AllowsTransparency=true`、`Background=Transparent`、`UseLayoutRounding=true`、`SnapsToDevicePixels=true`（3339-3354 旧 / 现 3356-3371）。`AllowsTransparency` 让 WPF 使用 `WS_EX_LAYERED` 的逐像素 alpha 合成（内部 `UpdateLayeredWindow`，`Pbgra32` 预乘 BGRA），不再用 1-bit `SetWindowRgn`。
- `Apply-OfficeRegion` / `WhalePetRegion`（3189 起）与 `Test-InteractivePoint`（1446 起）只是保留的未调用代码；`WhalePetRegion` 类仍被 Add-Type 编译但从未调用。Go 版**不要** `SetWindowRgn`，直接 `UpdateLayeredWindow`。
- 逐像素 alpha 表现：整窗每帧输出预乘 BGRA；背景 PNG 自带抗锯齿 alpha（房间外 alpha=0），alpha=0 像素在分层窗口上点击穿透；合成时按 `Out = Src + Dst*(1-Src.a)`（源已预乘）从下到上叠加。窗口本身没有额外不透明度（全 1.0）；个别元素用自身 opacity（见 §3）。
- 调试渲染用 `RenderTargetBitmap(1039, 756, 384, 384, Pbgra32)` 再 `PngBitmapEncoder` 存 PNG（4529-4534）。也就是 **DIP 布局 ×4 设备缩放 = 1039×756 原生分辨率**，PNG 为直通（非预乘）RGBA。离线测试应直接把“输出像素/ DIP”设为 4.0 复现该效果。

---

## 2. 资源清单

加载器：`Load-Bitmap`（786-794，`BitmapImage`，`CacheOption=OnLoad`，`Freeze`）；`New-Crop`（796-800，`CroppedBitmap`）。全部 PNG 为 8-bit RGBA（color type 6，非隔行）。

### 2.1 主题背景（`ThemeFiles` 45-53；加载 3423/3482-3492）

| 主题键 | 文件（pet/ 下） | 尺寸 | 绘制尺寸 | 位置/裁剪 | 缩放 |
|---|---|---|---|---|---|
| default | `room_empty_base.png` | 1344×756 | 336×189 DIP | (-38,0) DIP；z=0 | HighQuality |
| christmas | `room_empty_christmas.png` | 1344×756 | 同上 | 同上 | HighQuality |
| lunar_new_year | `room_empty_lunar_new_year.png` | 1344×756 | 同上 | 同上 | HighQuality |
| halloween | `room_empty_halloween.png` | 1344×756 | 同上 | 同上 | HighQuality |
| mid_autumn | `room_empty_mid_autumn.png` | 1344×756 | 同上 | 同上 | HighQuality |
| valentine | `room_empty_valentine.png` | 1344×756 | 同上 | 同上 | HighQuality |
| sakura_spring | `room_empty_sakura_spring.png` | 1344×756 | 同上 | 同上 | HighQuality |

`auto` 判定（`Get-HolidayTheme` 432-450，仅启动解析一次）：圣诞 12-18~12-27；万圣 10-25~11-02；樱花 03-20~04-15；情人节 02-12~02-16（优先于春节）；农历用 `ChineseLunisolarCalendar`：腊月≥28 或正月≤15 → 春节，八月十二~十八 → 中秋；否则 default。手动主题存 `%LOCALAPPDATA%\dsh-whale-pet\theme.txt`（55）。仅当前主题的节日摆件可见（`def.theme == ThemeName`，1036-1039）。

### 2.2 鲸鱼与角色

| 文件 | 尺寸 | 网格 / 帧 | 用途 | 显示倍率/尺寸 | 过滤 | 备注 |
|---|---|---|---|---|---|---|
| `whale_spritesheet.png` | 240×240 | 6 列×6 行，40×40 | 在座/进出/溜走主表 | ×4.4 → 176 原生px = **44 DIP** 方图 | NearestNeighbor | 行 0-5 见 §3 动画表；仅 slacking 用满 6 列 |
| `empty_chair.png` | 40×40 | 单帧 | 空转椅 | 同鲸鱼 44 DIP | NearestNeighbor | 锚点/位置同鲸鱼（`seatX,seatY`），z=round(seatZ)-1 |
| `whale_idle_spritesheet.png` | 160×120 | 4 列×3 行，40×40 | 离席 idle：walk/drink/nap | 44 DIP | NearestNeighbor | 行 0 walk_idle、1 drink_water、2 nap_lounge |
| `whale_idle_extra_spritesheet.png` | 160×160 | 4 列×4 行，40×40 | 离席扩展：唤醒/聊天/张望 | 44 DIP | NearestNeighbor | 行 0 wake_stretch、1 chat_talk、2 chat_listen、3 curious_look |
| `whale_seated_fidget_spritesheet.png` | 160×120 | 4 列×3 行，40×40 | 在座小动作 | 44 DIP | NearestNeighbor | 行 0 yawn、1 sip、2 look_around；并入 `WhaleFrames`/`Animations`（3534-3544） |
| `chat_*.png` | — | — | 不存在；聊天气泡为 WPF 矢量/文字 | — | — | 见 §4 |
| `sub_whale_spritesheet.png` | 112×96 | 4 列×4 行，28×24 | 子代理小鲸鱼 | ×3.4 → 95.2×81.6 原生px = **23.8×20.4 DIP** | NearestNeighbor | 进出/打字/等待/完工，见 §3.6 |
| `hats_spritesheet.png` | 440×40 | 11 帧×40×40 横排 | 帽子 | 44 DIP（同鲸鱼帧/锚点） | NearestNeighbor | 帧 0..10；12 种风格中的第 12 种 `none` 无帧直接隐藏 |
| `door_anim.png` | 720×320 | 3 帧×240×320 横排 | 滑动玻璃门 | ×S → **60×80 DIP** | NearestNeighbor | 帧 x=0/240/480，y=0；放在原生左上 `(360,150)` → DIP `(52.0,37.5)`；z=1 |

### 2.3 效果、环境、overlay

| 文件 | 尺寸 | 网格 / 帧 | 用途 | 显示尺寸 | 过滤 |
|---|---|---|---|---|---|
| `effects_spritesheet.png` | 64×16 | 4 帧×16×16 | `alert_bubble`(x0) `unread_dot`(x16) `slack_bubble`(x32) `music_note`(x48) | ×3.5 → 56 原生px = **14 DIP** | NearestNeighbor |
| `effects_extra_spritesheet.png` | 128×16 | 8 帧×16×16 | 顺序：0 `sweat_drop`、1 `ellipsis`、2 `heart`、3 `water_drop`、4 `angry_vein`、5 `question`、6 `exclaim`、7 `sparkle`（3553-3556） | 聊天表情标 14×14 DIP | NearestNeighbor |
| `office_ambient_extras.png` | 64×16 | 4 帧×16×16 | 0/1 = `cooler_bubble` 2 帧；2/3 = `dust` 2 帧（x=0,16,32,48；3557-3560） | 气泡 14×14 DIP；浮尘 **11×11 DIP** | NearestNeighbor |
| `screen_overlays.png` | 320×270 | 4 列×3 行，80×90 | 显示器状态条屏：行 0 typing_cyan（2 帧）；行 1 waiting_amber（2 帧）；行 2 slacking_snake（4 帧）（469-473、3562-3570） | ×S → **20×22.5 DIP** | NearestNeighbor |

### 2.4 桌子、摆件（`props_v32/`）

| 文件 | 尺寸（原生px） | 显示（DIP，scale=1） | 用途 |
|---|---|---|---|
| `desk_plant.png` | 188×181 | 47 × 45.25 DIP | 偶数工位 i=0,2,4；pivot `(94,158)` 原生px；z=round(deskY)（3480-3499） |
| `desk_clean.png` | 188×184 | 47 × 46 DIP | 奇数工位 i=1,3,5；pivot `(94,161)`；z=round(deskY) |
| `props_v32/prop_water_cooler.png` | 68×126 | 17×31.5 | 设施，defaultSlot 8，pivot(34,113)，`interact (-48,+16)`，drinkLabel `接水中`，walkLabel `去接水中` |
| `props_v32/prop_coffee_machine.png` | 94×126 | 23.5×31.5 | 设施，defaultSlot 27，pivot(47,113)，`interact (-52,+16)`，drinkLabel `喝咖啡中`，walkLabel `去喝咖啡` |
| `props_v32/prop_christmas_tree.png` | 92×134 | 23×33.5 | 主题 christmas，defaultSlot 60，pivot(46,123) |
| `props_v32/prop_kumquat_tree.png` | 94×120 | 23.5×30 | lunar_new_year，slot 60，pivot(47,109) |
| `props_v32/prop_jack_o_lantern.png` | 78×70 | 19.5×17.5 | halloween，slot 60，pivot(39,59) |
| `props_v32/prop_mooncakes_table.png` | 139×102 | 34.75×25.5 | mid_autumn，slot 61，pivot(69.5,89)，footprint `{dx:-55.5, dy:-27.75}`（翻转时 dx 取反） |
| `props_v32/prop_rose_bouquet.png` | 92×106 | 23×26.5 | valentine，slot 60，pivot(46,93) |
| `props_v32/prop_sakura_bonsai.png` | 108×116 | 27×29 | sakura_spring，slot 60，pivot(54,103) |

`PropDefs` 376-411，`PropOrder` 412（`water_cooler, coffee_machine, christmas_tree, kumquat_tree, jack_o_lantern, mooncakes_table, rose_bouquet, sakura_bonsai`）。所有摆件 `scale=1.0`、`Stretch=Fill`、**HighQuality**（1244）。`props_v32` 的 path 用反斜杠拼接（1236），Go 侧统一 `/`。

### 2.5 其他

- `pet/fonts/fusion-pixel-12px-proportional-sc.ttf`（5,897,176 B；OFL 文本同目录）：WPF 字体族 URI `./#Fusion Pixel 12px Proportional zh_hans`（3387）；不可用时回退 `Microsoft YaHei UI`。用于菜单、ToolTip、底栏、角标、聊天气泡、浮字、装修提示。
- `pet/idle_routes.json`（3.3 版）：`nodes` 27 个（s0..s5、water、nap0..2、loop0..9、door、visit0..5），`routes` 27×27 全连接；`loopKeys` 10、`napKeys` 3、`waterKey=water`、`doorKey=door`。工作树修复（1831-1858）让 `s0..s5` 实时取 `Stations[i].seatX/seatY`，路线首尾点也改写为实时节点；`water/nap/loop/visit/door` 仍用静态表。仅用于行走/停留位置，不产生新纹理。
- `whale-tray.ico`、`menu-template.xaml`、`context-menu-template.xaml`：OS 托盘/右键菜单，不属于分层窗口位图。
- **不用的素材**：`pet/office_bg_*_cutout.png`（940×688）、`pet/props/*.png`（旧尺寸）、`pet/desk_*` 以外的散图、`docs/preview.png`。

### 2.6 效果的 WPF 机制与 Go 替代

脚本中 **没有任何 `DropShadowEffect` / `BlurEffect` / `BitmapEffect` / `OpacityMask`**。所有“阴影/柔边”都是：

1. `Ellipse` + 纯色或 `RadialGradientBrush` 的矢量自绘（鲸鱼、子鲸鱼、摆件接触阴影）；
2. `Border`/`Path` 圆角矩形、菱形、三角（文字气泡、角标、网格）；
3. 位图 PNG 自带 alpha。

Go 侧替代：软件光栅化（椭圆径向渐变按覆盖率 alpha 混合；圆角矩形/多边形用 4×4 或解析 AA；位图双线性/Bicubic/区域平均用于 HighQuality 三件套，其余 NearestNeighbor 逐点采样）。可选 GDI+/GDI 只负责文字与圆角路径，但最稳妥是纯 Go 光栅器 + GDI 只输字。

---

## 3. 绘制顺序、定位、动画、可见性

### 3.1 WPF ZIndex 语义与全局层级

Canvas 按 `ZIndex` 升序绘制，同值按 `Children` 插入顺序（后加入者覆盖）。工位/摆件/鲸鱼共用“地面锚点 Y”，`z = round(y)`（.NET `Math.Round` 为 **银行家舍入 ToEven**；Go 用 `math.RoundToEven`）。

插入顺序（决定同 Z 的先后，所有 `+=` 对应下表序号）：

1. 背景图（z=0）
2. 6 张桌子 i=0..5（z=round(deskY)）
3. 门（z=1）
4. `Initialize-Props`：按 `PropOrder` 每个摆件先加 **Image** 再加 **Ellipse 阴影**（初始 Collapsed）
5. 78 个地砖 `Polygon`（初始 Collapsed）→ `DecorHint` Border（初始 Collapsed）
6. 每个工位 i=0..5 依次：`OverlayImg`、`ChairImg`、`WhaleImg`、`HatImg`、`BubbleImg`、`DotImg`，然后 `j=0..3` 各 `SubImg`、`SubShadow`
7. `TipBorder`（底栏）
8. `QueueBadge`
9. 每个 i=0..5：`WhaleShadow Ellipse`、`IdleEmote TextBlock`
10. 每个 i=0..5：`ChatHost StackPanel`（气泡 Border + 尾巴 Path）
11. 6 个 `ChatEmoteImg`
12. `AmbientBubbleImg`、3 个 `AmbientDustImg`

动态 ZIndex 一览：

| 元素 | ZIndex | 备注 |
|---|---|---|
| 背景 | 0 | 3490 |
| 桌子 i | round(deskY) | 3513 / 拖动时 3970 |
| 门 | 1 | 3532 |
| 地砖高亮 | 3（空/占用普通）、4（工位可放）、1850（金色目标） | 仅装修模式可见；974-993 |
| `DecorHint` | 1900 | 装修模式可见 |
| 摆件 Image | round(pos.y) | 1059-1060 |
| 摆件阴影 | round(pos.y) - 1 | 1075 |
| Overlay（条屏） | round(seatZ)+10 | 3641；拖动 3991 |
| 空椅子 | round(seatZ)-1 | 3655 |
| 在座鲸鱼/帽子 | round(seatZ) | 3010 / 3027 |
| 在座状态气泡 Bubble | 1000（固定，不随 Y） | 3686 |
| 在座红点 Dot | 1001（固定） | 3696 |
| 行动/离席鲸鱼、帽子 | round(pos.y) | 1749/1774/2948 |
| 鲸鱼阴影 | round(pos.y)-1 | 1677 |
| 子鲸鱼 | round(seatZ + floorOffset.y) | 3716；拖动时 4001 |
| 子鲸鱼阴影 | round(cy)-1 | 2748 |
| QueueBadge | 1500 | 3784 |
| IdleEmote 浮字 | 1550 | 3823 |
| ChatEmote 表情贴纸 | 1590 | 3886 |
| ChatBubble 聊天气泡 | 1600 | 3869 |
| TipBorder 底栏 | 2000 | 3740（当前未接线，见 §4.6） |
| AmbientBubble | 3，运行时改写为 round(waterPos.y)+1 | 3896 / 2561 |
| AmbientDust ×3 | 4 | 3908 |

### 3.2 门动画（`Update-DoorAnimation` 1493-1540，调用点 2704）

- 帧：`DoorFrames = [crop(240×320 @ (0,0)), (240,0), (480,0)]`（3520-3534）；显示 60×80 DIP @ `(52.0, 37.5)` DIP；NearestNeighbor；z=1。
- `traveling` 为真当且仅当：
  1. 任一 `Seats` 非空且 phase 为 `in` 或 `out`；
  2. 否则任一 `IdleTrips` 的 `mode=='leave'` 且 `total - clamp(elapsed/duration,0..1)*total ≤ 190.0` 原生px（距门口 190px 内开始开门）；
  3. 否则任一 `SubSlots` 非空且 phase 为 `enter` 或 `exit`。
- 状态机（`DoorMode` 初始 `closed`/`DoorFrame=0`）：`frameMs = 1000/8 = 125 ms`。
  - traveling：若当前非 `opening/open` → `opening`, `DoorSince=now`, frame=1；否则若 `opening` 且 `now-DoorSince ≥ 125` → `open`, frame=2（之后保持 2）。
  - 非 traveling：若 `open` 或 `opening` → `closing`, `DoorSince=now`, frame=1；否则若 `closing` 且 `now-DoorSince ≥ 125` → `closed`, frame=0；否则 closed frame=0。
  - 仅状态切换瞬间更新图片帧；每 tick 末尾也赋值当前帧。
- 在座入座门控：phase `in` 若 `DoorMode != 'open'` 则 `Hide-Seat` 不画鲸鱼（2635-2639 HEAD / 现 2635 起）；门完全打开后鲸鱼才开始沿路径走来。`out` 不受此门控。

### 3.3 桌子（3496-3516）

- 每个工位 i（0-based）：`desk_plant.png`（i 偶数）或 `desk_clean.png`（i 奇数）；宽×高 `188*S = 47 DIP` × `(181|184)*S = 45.25|46 DIP`；pivot `(94,158)` 或 `(94,161)` 原生px。
- `left = ((deskX - 94.0) - 152.0) * 0.25`，`top = ((deskY - pivotY) - 0.0) * 0.25`；`z = round(deskY)`；HighQuality；不随装修模式翻转。拖动时同公式（`dpy = 158 if even else 161`，3966-3971）。
- 默认锚点（515-522）：

| i | deskX,deskY | seatX,seatY（deskX-62, deskY-4） | seatZ（seatY+30） | monX,monY（deskX+12, deskY-121） | 初始 path |
|---|---|---|---|---|---|
| 0 | 700,372 | 638,368 | 398 | 712,251 | (455,360)→(560,405)→(590,395)→(638,368) |
| 1 | 825,434 | 763,430 | 460 | 837,313 | (455,360)→(560,430)→(720,450)→(763,430) |
| 2 | 950,497 | 888,493 | 523 | 962,376 | (455,360)→(640,480)→(860,510)→(888,493) |
| 3 | 435,498 | 373,494 | 524 | 447,377 | (455,360)→(385,445)→(373,494) |
| 4 | 560,561 | 498,557 | 587 | 572,440 | (455,360)→(385,445)→(470,530)→(498,557) |
| 5 | 685,623 | 623,619 | 649 | 697,502 | (455,360)→(385,445)→(520,590)→(623,619) |

- `Set-StationGeometry`（525-535）：`seatX=deskX-62`、`seatY=deskY-4`、`seatZ=seatY+30`、`monX=deskX+12`、`monY=deskY-121`。
- 移动/载入后 `Set-StationPathFromDoor`（537-541）改为 3 点路径：`(455,360) → (seatX-78, seatY-6) → (seatX, seatY)`；`total=Σ段长`、`enterMs=total/240*1000`、`exitMs=total/100*1000`、`revPath=反向点列`（635-647、3955-3965）。默认 6 条多段路径仅用于从未拖动/无存档的初始渲染。

### 3.4 空椅子（3645-3657）

- 源 `empty_chair.png` 整图（40×40）填入 44×44 DIP；`left=((seatX - 20*4.4) - 152)*0.25`，`top=((seatY - 32*4.4) - 0)*0.25`；z=`round(seatZ)-1`；NearestNeighbor。与鲸鱼同锚点、同尺寸。
- 可见性：初始可见；`Hide-Seat` 设为可见；`Render-Seated` 设为 Collapsed（在座 4 行帧自带椅子）；`Render-Travel`、`Render-IdleWhale`、`Render-SneakOutAt` 均显式 Visible。因此“离席/进出/空席”时椅子留在工位，“在座”时由帧内椅子替代。

### 3.5 在座鲸鱼、帽子、状态特效（`Render-Seated` 2981-3079）

调用链：`Update-Simulation` 2585-2710 → 对每席若 phase 为 `at`/`linger` 计算 state 后调 `Render-Seated(i,state,now,item)`。state 解析（2652-2701 区域）：

1. 默认 `idle`；若 `phase != 'linger'` 且 `item.state != 'idle'` → `item.state`。
2. 若 `Test-IdleChatTargetSpeaking(i,now)`（有访客 chat 停留且当前台词 `who=='target'`）→ 覆盖为 `chat_respond`。
3. 否则若 state 仍为 `idle`：`fidgetPhase = (now + (Get-StringHashUInt32(item.id) % 24000)) % 24000.0`；`[6000,6960)` → `idle_yawn`；`[16000,16960)` → `idle_sip`。
4. 状态映射 `StateVisuals`（475-486、483-485）：

| state | anim | bubble | dot | overlay |
|---|---|---|---|---|
| running | typing | — | — | typing_cyan |
| approval / question / waiting | waiting_approval | alert_bubble | — | waiting_amber |
| done | slacking | slack_bubble | — | slacking_snake |
| failed | waiting_approval | alert_bubble | unread_dot | waiting_amber |
| idle | cooldown_play | music_note | — | — |
| chat_respond | seated_look_around | — | — | — |
| idle_yawn | seated_yawn_stretch | — | — | — |
| idle_sip | seated_sip_cup | — | — | — |

未知 state 回退 `idle` 的视觉（2965-2966 旧 / 现 2983-2984）。

- 帧：`idx = floor((now + i*83.0) / (1000.0/fps)) % frames`（2970 旧）。鲸鱼图 `Stretch=Fill`，44×44 DIP，`left=((seatX - 88) - 152)*0.25`，`top=((seatY - 140.8) - 0)*0.25`；`RenderTransform=Identity`（不翻转）；z=`round(seatZ)`；椅子 Collapsed；`Hide-IdleShadow`（在座使用帧内阴影/无需地面椭圆）。
- 帽子：`Get-HatIndex(item.id)`（692-700）：`SHA1(UTF8(id))` 取前 4 字节小端 `UInt32 % 12`。`hatIdx < 11` 时取 `HatFrames[hatIdx]`（3572-3575，11 帧），源 40×40 → 44×44 DIP，NearestNeighbor；`hatIdx==11` 为 `none` 隐藏（脚本 2952 注释写“8 是无帽”已过期，以 `HatFrames.Count==11` 为准）。位置：`hatX = seatX + HatOffsets[anim][0] + HatFrameDeltas[anim][idx].x * 4.4`；`hatY = seatY + HatOffsets[anim][1] + delta.y*4.4`；再按鲸鱼同锚点换算 `left=((hatX-88)-152)*0.25`, `top=((hatY-140.8)-0.0)*0.25`；z=`round(seatZ)`（与鲸鱼同 Z，插入顺序晚于鲸鱼 → 在鲸鱼上方）；不翻转；不透明度 1。
- 帽子偏移表（63-81；`HatOffsets`×`HatFrameDeltas`，delta 单位=帧像素×4.4 原生px）：
  - `enter_run` off(0,14)：[(0,0),(1,-2),(2,0),(1,3)]
  - `typing` off(4,-2)：[(0,0),(0,0),(0.5,1),(0,0)]
  - `waiting_approval` off(0,2)：[(0,0),(0,-1),(0,0),(0,0)]
  - `slacking` off(0,2)：[(0,0),(-1,0),(-1,-1),(0,-1),(1,0),(0,0)]
  - `cooldown_play` off(0,2)：[(0,0),(0,-1),(0,0),(0,-1)]
  - `sneak_out` off(0,18)：[(0,0),(-1,0),(0,1),(1,0)]
  - `seated_yawn_stretch / seated_sip_cup / seated_look_around`（3542-3543）直接复制 `typing` 的 offset 与 4 帧 delta。
- Overlay：若 `visual.overlay` 非空，`ovIdx = floor((now + i*61.0)/(1000/fps)) % frames`（3023 旧）；源 `screen_overlays` 裁 `(f*80, row*90, 80, 90)`；显示 20×22.5 DIP，`left=((monX-40)-152)*0.25`，`top=((monY-45)-0)*0.25`，z=`round(seatZ)+10`（3641、3988-3991），NearestNeighbor。monX/monY 按 `Set-StationGeometry` 推导，随工位拖动。否则 Collapsed。
- 状态气泡（BubbleImgs）：`visual.bubble` 非空时取 `EffectFrames[name]` 的 16×16 帧，显示 14×14 DIP（`16*3.5*S`）。中心 `cx=seatX+EffectOffsets[b].x`、`cy=seatY+EffectOffsets[b].y + bob`，`half = 16*3.5/2 = 28` 原生px；`left=((cx-28)-152)*0.25`，`top=((cy-28)-0)*0.25`；z=1000；NearestNeighbor。bob：`alert_bubble` `sin(now/190+i)*2.6`；`slack_bubble` `sin(now/420+i)*2.4`；`music_note` `sin(now/380+i*1.4)*2.8`；其他 0（3036-3041）。偏移表（488-493）：alert_bubble (0,-110)、unread_dot (44,-92)、slack_bubble (26,-104)、music_note (26,-104)。
- Dot：仅 `failed` 有 `unread_dot`，同样 14×14 DIP，中心 `(seatX+44, seatY-92)`，无 bob，z=1001；否则 Collapsed。
- `Render-Seated` 末尾调用 `Render-Subwhales(i,item,now)`（3061 旧）。Overlay/Bubble/Dot 在其它渲染分支（idle/travel/sneak/`Hide-Seat`）统一 Collapsed。

鲸鱼帧表（`Animations` 460-467；fps → 帧时长）：

| anim | 表/行 | 帧数 | fps | 帧时长 ms |
|---|---|---|---|---|
| enter_run | whale row0 | 4 | 10 | 100 |
| typing | whale row1 | 4 | 8 | 125 |
| waiting_approval | whale row2 | 4 | 4 | 250 |
| slacking | whale row3 | 6 | 4 | 250 |
| cooldown_play | whale row4 | 4 | 5 | 200 |
| sneak_out | whale row5 | 4 | 6 | 166.67 |
| seated_yawn_stretch | fidget row0 | 4 | 4 | 250 |
| seated_sip_cup | fidget row1 | 4 | 4 | 250 |
| seated_look_around | fidget row2 | 4 | 3 | 333.33 |

### 3.6 子鲸鱼与子阴影（2775-2914；初始化 3699-3726；偏移 100-105）

- 每席 4 个槽位 `j=0..3`，`slotKey = i*4+j`。底点 `base = (seatX + off.x, seatY + off.y)`，`off = [(-56,20),(54,18),(-38,44),(40,42)]` 原生px。
- 图像 23.8×20.4 DIP，NearestNeighbor，`left=((cx - 14*3.4) - 152)*0.25 = ((cx-47.6)-152)*0.25`，`top=((cy - 18*3.4) - 0)*0.25 = ((cy-61.2))*0.25`；z=`round(seatZ + off.y)`；`RenderTransformOrigin=(0.5,0.5)`，向左跑时 `ScaleTransform(-1,1)`（水平围绕图像中心镜像；因 pivotX=14=帧宽一半，镜像中心即 `cx`）。
- 帧：`idx = floor((now + slotKey*37.0)/(1000/fps)) % frames`（2752-2757）。表（93-99，sheet 112×96，行×列）：

| anim | 行,列起始 | 帧数 | fps | 时长 ms |
|---|---|---|---|---|
| enter_run | row0,col0 | 4 | 10 | 100 |
| typing | row1,col0 | 4 | 8 | 125 |
| done | row2,col0 | 2 | 2 | 500（完整4帧循环但不截断，只按 2 帧取模） |
| waiting_approval | row2,col2 | 2 | 4 | 250 |
| exit_run | row3,col0 | 4 | 8 | 125 |

注意 `done` 表 `frames=2, fps=2`，idx 取模 2，帧时长 500ms；done 状态只持续 `SubDoneMs=1500` ms，每 500ms 换帧。`waiting_approval` 取 row2 的 x=56,84 两帧。

- 生命周期（`Render-Subwhales`）：
  - `desiredOrder`：来自 `item.subagents`，只收 `state ∈ {typing, waiting_approval}`，按 id 去重保序。活跃子代理不足时旧槽位进入结束流程。空槽按 `desiredOrder` 第一未出现 id 分配。
  - 新槽：`SubBootstrapTick`（首次 hydrated tick，2581/2598 旧）为真 → `phase='active'` 直接出现在工位；否则 `phase='enter'`，`from=(455,360)`，`to=base`，`duration=max(120, dist/280*1000)`，沿直线匀速。
  - `active` 分支：若 phase enter 且 `elapsed<duration` → `p=clamp(elapsed/duration)`，`x,y = lerp(from,to,p)`，帧 `enter_run`，opacity 1，`flip = to.x < from.x`（向左才镜像），阴影 `(x,y,1.0)`，`continue`。否则（进入完成或已在 active）→ `phase='active'`，帧由 `slot.state`（typing/waiting_approval）决定，位置固定 base，不翻转，opacity 1，阴影 `(baseX,baseY,1.0)`。
  - 不再在活跃列表：若 phase 为 active 或 enter → 若为 enter，先把 `from` 冻结为当前插值点（按 elapsed 推 p 后 lerp）；否则 `from=base`；然后 `phase='done'`、`startedAt=now`。
  - done：`elapsed < 1500` → 帧 `done`，位置 `(fromX,fromY)`，opacity 1，不翻转，阴影同位 1.0；否则 `phase='exit'`，`startedAt=now`，`to=(455,360)`，`duration=max(150, dist/180*1000)`。
  - exit：`p=clamp(elapsed/duration)`；`eased=p*p`；`x=lerp(from.x,to.x,eased)`；`y=lerp(from.y,to.y,eased) - sin(p*π)*4.0`；帧 `exit_run`；`opacity = p<0.75 ? 1.0 : max(0,(1-p)/0.25)`；`flip = to.x < from.x`；位置 `(x,y)`；阴影在 `(x, y + sin(p*π)*4.0)`，**opacity 跟随后精灵 opacity**（阴影不跟着抛物线上浮，而是落在地面点）。`elapsed≥duration` → `Clear-SubSlot`。
  - `Clear-SubSlot`：Collapsed，`Set-SubShadow(...,0.0,0.0,0)`（隐藏），opacity=1，Transform=Identity，位置重置 base，从 `SubSlots` 移除。
- 子阴影：每个槽位一个 `Ellipse`，固定 `Width=15.0 DIP`, `Height=3.2 DIP`，纯色 `ARGB(68,4,8,14)`（3702-3706）。位置 `left=((cx-152)*0.25)-7.5`，`top=((cy-2.0)*0.25)-1.6`；`z=round(cy)-1`；`Opacity=opacity`（≤0.01 时 Collapsed）。注意：宽高是 DIP，即逻辑 60×12.8 原生px，并非 S 缩放后的 15 原生px。
- 子鲸鱼只在 `Render-Seated` 分支绘制；`Render-IdleWhale`/`SneakOutAt`/`Render-Travel`/`Hide-Seat` 末尾调用 `Hide-Subwhales(i)`（清空 i 的 4 槽）。

### 3.7 离席/游走鲸鱼与阴影（`Render-IdleWhale` 1715-1772、`Render-SneakOutAt` 1774-1821、帽子表 129-153）

适用：`Update-IdleTrip`（2350-2500）驱动 `phase ∈ {away,return}` 的席位（有 `IdleTrips[i]`）；或 `Hide-Seat` 前离场。鲸鱼从工位椅子位置沿 `idle_routes.json`（s0..s5 实时锚点）行走。

- 公共位置：`left=((pos.x - 20*4.4) - 152)*0.25`，`top=((pos.y + bob - 32*4.4) - 0)*0.25`；`pos` 来自 `Get-PointAlong(points,total,p)` 原生坐标。z=`round(pos.y)`；椅子 Visible；Overlay/Bubble/Dot Collapsed；`Hide-Subwhales`。
- 阴影 `Set-IdleShadow(i,pos,w,h,opacity)`（1652-1666）：`w,h` 是 **DIP**，`width<=0.01` 隐藏；位置 `left=((pos.x-152)*0.25)-w/2`，`top=((pos.y-2.0-0)*0.25)-h/2`；`z=round(pos.y)-1`；`Opacity=opacity`。`Ellipse.Fill` 为 `RadialGradientBrush`：offset0 `ARGB(122,5,9,16)` → offset1 `ARGB(0,5,9,16)`（3781-3787），默认按包围盒映射到椭圆，无描边。
  - `Render-IdleWhale`：`w=24.0, h=5.5, opacity=0.95`（1737）。
  - `Render-SneakOutAt`：`w=30.0, h=6.2, opacity=max(0, opacity*0.95)`（1789）。
  - `Render-Travel`：`w=40.0, h=8.0, opacity=0.95`（2949）。
- 离席渲染模式（`Update-IdleTrip`）：
  - `return`：帧 `walk_idle`；`p=clamp((now-startedAt)/duration)`，位置沿 `trip.points`；`flip=Test-MovesLeft(points,total,p)`；tip `回工位 · title`；`p>=1` 时移除 trip、座位 `at`（2341-2353 旧）。
  - `look`（游走到景观点后）：帧 `curious_look`，位置 `stayAt`，不翻转，tip `东张西望 · title`（2355-2363）。
  - `wake`：帧 `wake_stretch`，`frameOverride = min(3, floor((now - wakeStartedAt)/(800/4)))`（每 200ms 一帧，共 800ms），位置 `stayAt`，不翻转，tip `伸个懒腰 · title`；`Render-IdleWhale` 收到 `frameOverride>=0` 时 `idx=min(frames.Count-1, override)`（1718-1722 旧）。
  - `stay/chat`：调用 `Update-IdleChatBubble`；`chatFlip = (targetStation.seatX < stayAt.x)`；当前台词 `who=='visitor'` → 帧 `chat_talk`，否则 `chat_listen`；位置 `stayAt`；tip `闲聊中 · title`。
  - `stay/drink_water`：`Update-IdleEmote(i,trip,now,'咕噜咕噜',$false)`；帧 `drink_water`；位置 `stayAt`；不翻转；tip `$stayLabel · title`（`接水中`/`喝咖啡中`）。
  - `stay/nap_lounge`：帧 `nap_lounge`；位置 `stayAt`；不翻转；tip `打盹中 · title`；不叠加任何 zZ 文字（帧内自带）；`stayUntil` 后进入 800ms `wake`。
  - `walk` / `leave`：`p=clamp(elapsed/duration)`；`pos=Get-PointAlong(points,total,p)`；`flip=Test-MovesLeft(points,total,p)`。
    - `leave`：`remainingPx=total*(1-p)`；`opacity = remainingPx<=34 ? max(0,remainingPx/34) : 1.0`；`Render-SneakOutAt(now,pos,flip,"悄悄溜走中 · title",opacity)`：帧 `sneak_out`（whale row5，公式 `floor((now+i*83)/(1000/6))%4`），鲸鱼/帽子 opacity 同值；阴影按上面 30×6.2*opacity；p≥1 时移除 trip、清空 `Seats[i]`、`Hide-Seat`。
    - `walk`：帧 `walk_idle`，tip 依 activity：drink_water → `walkLabel`（`去接水中`/`去喝咖啡`）、nap_lounge `去找地方打盹`、chat `去找人聊天`、否则 `闲逛中`；`walk_idle` 额外 **bob**：`bob = -abs(sin(now/115.0 + i*1.7)) * 2.4`（原生px，加在鲸鱼与帽子的 y 上，不入阴影）；`p>=1` 后按 activity 进入 stay（drink/nap/chat）、look（wander，`lookUntil = now + 700 + roll*900`，roll 为 `Get-IdleRoll(...'look')`）或移除。
- `Render-IdleWhale` 细节：
  - 帧 `idx=floor((now + i*83.0)/(1000/fps))%frames`（若 override 则直接取 override 帧）。
  - `flip` 为真时 `RenderTransform = ScaleTransform(-1,1)`（Origin 0.5,0.5），否则 Identity。`Opacity=1.0`（1722-1723 旧两次赋值）。
  - 帽子：`sessionId` 取 `Seats[i].id`，否则 `IdleTrips[i].sessionId`；`hatIdx=Get-HatIndex(sessionId)`；<11 可见，`Source=HatFrames[hatIdx]`，`Opacity=1.0`，`RenderTransform=img.RenderTransform`；`hatOff=IdleHatOffsets[anim]`，`hatDelta=IdleHatFrameDeltas[anim][idx]`；`hatOffX=(off.x + delta.x*4.4)`，`hatOffY=(off.y + delta.y*4.4)`；若 flip 则 `hatOffX=-hatOffX`；`hatX=pos.x+hatOffX`；`hatY=pos.y+bob+hatOffY`；位置同鲸鱼锚点公式；z=`round(pos.y)`。≥11 或无 sessionId → Collapsed。
  - 帽子表（IdleHatOffsets 132-144，IdleHatFrameDeltas 145-153；每项 4 帧）：
    - `walk_idle` off(0,14)：[(0,0),(0,-1),(0,0),(0,-1)]
    - `drink_water` off(4,14)：[(0,0),(0,0),(0,-1),(0,0)]
    - `nap_lounge` off(0,30)：[(0,0),(0,0),(0,0),(0,0)]
    - `wake_stretch` off(0,27)：[(0,0),(0,-1),(0,-4),(0,-3)]
    - `chat_talk` off(0,14)：[(0,0),(0,1),(0,0),(0,0)]
    - `chat_listen` off(0,14)：[(0,0),(0,0),(0,1),(0,0)]
    - `curious_look` off(-4,14)：[(0,0),(1,0),(2,0),(1,0)]
- `Render-SneakOutAt` 细节：帧 `sneak_out`；鲸鱼 opacity=`opacity`；帽子 `Get-HatIndex(seat.id)`，`Opacity=opacity`，`RenderTransform=img.RenderTransform`，`HatOffsets['sneak_out'](0,18)+HatFrameDeltas` 同公式，无 bob；阴影 30×6.2×opacity*0.95；其余同。若帽子 idx≥11 隐藏。
- `Test-MovesLeft(points,total,progress)`（2916-2923）：`p0=clamp(progress-0.02,0,1)`、`p1=clamp(progress+0.02,0,1)`；取两点，`b.x - a.x < -0.01` 为向左（flip=true）。

### 3.8 进出工位鲸鱼（`Render-Travel` 2925-2979）

- 用于 phase `in`（途中）与 `out`（途中）：
  - `in`：只有 `DoorMode=='open'` 后才保存 `PhaseStarts[key]` 并开始计时（否则 Hide-Seat）。`duration=station.enterMs`；`progress=(now-start)/duration` clamp 1；`points=station.path`，`anim='enter_run'`。
  - `out`：`duration=station.exitMs`；`points=station.revPath`，`anim='sneak_out'`。
  - `progress>=1`：`in` → 转为 `at`（之后同 tick 继续渲染在座）；`out` → 清空席位并 `Hide-Seat`。否则 `pos=Get-PointAlong(points,total,progress)`，`flip=Test-MovesLeft(points,total,progress)`，调 `Render-Travel`。
  - 特殊：冷却 `linger` 到期且 `Start-IdleTrip` 失败时，立即置 `out` 并把 `PhaseStarts["i|id|out"]=now`，先以 `sneak_out` 在 `(seatX,seatY)` 画一帧（2662-2666 旧 / 现 2679-2683）。
- `Render-Travel`：帧 `idx=floor((now+i*83)/(1000/fps))%frames`；`flip` → ScaleTransform(-1,1)；位置同鲸鱼锚点（无 bob）；z=`round(pos.y)`；椅子 Visible；`Hide-Subwhales`；tip：`enter_run`→`赶来中 · title`，`sneak_out`→`下班中 · title`（无 item 则清空）；阴影 40×8 DIP、0.95（2949 旧）；帽子：`sessionId=Seats[i].id`，可见则 `Source=HatFrames[hatIdx]`、`Opacity=1.0`、`RenderTransform=img.RenderTransform`、`HatOffsets[anim]+HatFrameDeltas[anim][idx]`（不镜像偏移量以外不 flipped 镜像）；`flip` 时 hatOffX 取反；位置同公式；z=`round(pos.y)`；≥11 或无 seat 隐藏。Overlay/Bubble/Dot Collapsed。**不设置鲸鱼 opacity**（保持上次的 1.0；SneakOutAt 结束后会 Hide-Seat 重置为 1.0）。

### 3.9 摆件与接触阴影（`Update-PropVisual` 1031-1078；`Initialize-Props` 1188-1323）

- 可见性：`kind=='holiday'` 仅 `def.theme == ThemeName` 时可见；设施（water_cooler/coffee_machine）始终可见（1035-1046）。不可见时 Image 与阴影都 Collapsed。
- 摆件 Image：初始 `Width=def.width*def.scale*S`、`Height=def.height*def.scale*S`、`Stretch=Fill`、`RenderTransformOrigin=(0.5,0.5)`、`IsHitTestVisible=false`、**HighQuality**（1237-1247 旧 / 现 1241-1251）。
  - `left = round( ((pos.x - pivotX*scale) - CropX) * S )`，`top = round( ((pos.y - pivotY*scale) - CropY) * S )`（Round 到整 DIP，银行家舍入；1052-1054）。
  - 横向翻转：`pos.flip` 为真 → `ScaleTransform(-1,1)`（Origin 0.5,0.5，围绕图像中心镜像；因 pivotX=width/2，中心 x 恰为 pos.x，落点不变）；否则 Identity（1057-1058）。
  - `z = round(pos.y)`（1059-1060）；`Visible`。
- 接触阴影：`Ellipse`，纯色 `ARGB(88,8,13,20)`，`IsHitTestVisible=false`（1252-1258 旧 / 现 1252-1258 附近）。**工作树已修复的 P0：必须设置 `Width/Height`**（1067-1070）：
  ```
  sw  = max(8.0,  round(def.width  * scale * S * 0.72, 1))   // DIP
  shH = max(4.0,  round(sw * 0.32, 1))                       // DIP
  sLeft = round( ((pos.x - CropX) * S) - sw/2 )              // DIP
  sTop  = round( ((pos.y - 2.0 - CropY) * S) - shH/2 )       // DIP
  z     = round(pos.y) - 1
  ```
  各摆件阴影 DIP 尺寸（按当前定义计算）：water_cooler sw=12.2/sh=4.0；coffee_machine 16.9/5.4；christmas_tree 16.6/5.3；kumquat_tree 16.9/5.4；jack_o_lantern 14.0/4.5；mooncakes_table 25.0/8.0；rose_bouquet 16.6/5.3；sakura_bonsai 19.4/6.2。注意 `Math.Round(x,1)` 为 ToEven。
- 位置来源 `PropState[propId] = {slot, x, y, flip}`：x,y 为地面锚点 = `PlacementSlots[slot]` 的中心；碰撞由 `Resolve-PropCollisions`（1130-1182 旧 / 现 1134-1186）在启动/主题切换/拖动松手时处理，不在渲染层移动。默认槽：water_cooler 8、coffee_machine 27、christmas_tree/kumquat_tree/jack_o_lantern/rose_bouquet/sakura_bonsai 60、mooncakes_table 61（376-411）。存档 `%LOCALAPPDATA%\dsh-whale-pet\furniture_v2.json`（424），坐标优先于 slot（距格位 ≤48 原生px 才接受，1219-1225 旧）。
- 装修拖动：只在 `DecorMode`；吸附到最近的空槽 `Find-NearestFreeSlot`；松手保存并 `Sync-IdleDrinkTrips`。非装修模式不捕获摆件拖动。

### 3.10 装修网格高亮与提示（`Update-SlotVisuals` 940-995；`Initialize-Props` 1258-1314）

- 78 个地砖（`PlacementSlots` 292-371）每个一个 `Polygon`，菱形顶点本地坐标 `(13.875,0),(27.75,6.9375),(13.875,13.875),(0,6.9375)` DIP（即全宽 27.75 DIP × 全高 13.875 DIP = 111×55.5 原生px 的等距砖）；中心 `cx=((slot.x-152)*0.25)`，`cy=((slot.y-0)*0.25)`；`Canvas.Left=cx-13.875`，`Top=cy-6.9375`；`StrokeThickness=1.0` DIP。初始 Fill/Stroke 全透明 (0,0,0,0)、Collapsed。**仅在 DecorMode 为真时可见**；否则全部 Collapsed（941-949）。
- 着色优先级（967-993）：
  1. 金色目标：`si==SlotTarget` 或 si 在拖动摆件当前 foot（含翻转）或 `StationTargetSlots` 中 → z=1850，Fill `ARGB(118,255,205,84)`，Stroke `ARGB(255,255,244,200)`，1.9 DIP。
  2. 工位合法槽 `StationValidSlots` → z=4，Fill `ARGB(120,64,220,130)`，Stroke `ARGB(245,170,255,200)`，1.6 DIP。
  3. 已占用（`occupied`：除正在拖动的摆件外，所有可见摆件 footprint；加上动态 `FixedOccupiedSlots`，即各工位 3×3 footprint 与 chair 槽）→ z=3，Fill `ARGB(22,120,150,160)`，Stroke `ARGB(95,140,170,180)`，1.0 DIP。
  4. 空闲 → z=3，Fill `ARGB(64,58,204,190)`，Stroke `ARGB(225,150,240,230)`，1.0 DIP。
- `DecorHint`（1288-1314 旧 / 现 1292-1318）：Border 位于 DIP `(4,4)`，z=1900，Background `ARGB(232,16,24,34)`，BorderBrush `ARGB(230,100,220,200)`，BorderThickness 1，CornerRadius 4，Padding `(5,1,5,2)`；TextBlock 10 DIP，Foreground `RGB(196,246,236)`，UiFont，Display/Aliased；文本 `装修模式：拖动摆放到格位 · 单击摆件翻转 · 右键或 Esc 完成`。仅 DecorMode 可见。自动尺寸（Border 包裹文本）。

### 3.11 环境微动（`Update-AmbientLife` 2543-2583，每 tick 由 Update-Simulation 调用）

- 饮水机气泡 `AmbientBubbleImg`（14×14 DIP，16×16 源，NearestNeighbor）：
  - 帧 `ci = floor(now/550.0) % 2`，`Source = cooler_bubble[ci]`（x=0/16）。
  - `waterPos = PropState['water_cooler']`；若存在 `cx=waterPos.x-2.0`、`cy=waterPos.y-68.0`，并设置 ZIndex `round(waterPos.y)+1`；否则静态 `(1088,392)`、z 保持初始 3。
  - `cy += sin(now/780.0)*5.0`；位置 `left=((cx-152)*0.25)-7.0`，`top=((cy-0)*0.25)-7.0`；`Opacity=0.78`。始终可见（不随主题/装修隐藏）。
- 浮尘 3 个 `AmbientDustImgs`（11×11 DIP，16×16 源，NearestNeighbor；z=4；初始 Opacity 0.5）：
  - 基点 `dq=0:(560,318)`、`1:(760,398)`、`2:(890,505)`。
  - 帧 `idx = floor((now/650.0)+dq) % 2`，`Source = dust[idx]`（x=32/48）。
  - `dpx = base.x + sin(now/5200.0 + dq*1.9)*20.0`
  - `dpy = base.y + cos(now/4100.0 + dq*1.3)*12.0 - ((now/9000.0 + dq*0.3) % 1.0)*14.0`
  - `left=((dpx-152)*0.25)-5.5`，`top=((dpy-0)*0.25)-5.5`；`Opacity = 0.28 + 0.25*abs(sin(now/2600.0+dq))`。始终可见。

### 3.12 队列徽章（`Update-QueueBadge` 2515-2541；构建 3760-3787）

- 显示条件：`waitingWorking > 0` 且 **所有 6 席**均非空、phase 都等于 `at`、且每席会话 `Test-WorkingState(state)` 为真（`running/approval/question/waiting`）。`waitingWorking` = `ActiveIds` 中不在 `Seated`（任意非空席位）且会话状态为工作态的个数。
- 文本 `+$waitingWorking`。固定位置 `Left=(606.0-152.0)*0.25 = 113.5 DIP`，`Top=(275.0-0)*0.25 = 68.75 DIP`，z=1500。
- 样式：Border Background `ARGB(240,245,158,11)`，BorderBrush White，BorderThickness 1.5，CornerRadius 10，Padding `(6,1,6,1)`，MinWidth 26 DIP；TextBlock 白色、UiFont、Bold、FontSize 12 DIP、Display/Aliased、水平/垂直居中。自动宽度（取 max(26, 文本宽+12) DIP），高度约 12 + 2*1 边框 + 2*1 内边距 ≈ 18 DIP。不命中鼠标。

### 3.13 ToolTip、底栏、提示条

- **WPF ToolTip 弹窗**（不在 Canvas 位图内）：`Set-PetTooltip`（1618-1650）为每张鲸鱼 Image 懒创建并缓存 `ToolTip`：FontFamily UiFont、FontSize 12 DIP、Background `ARGB(245,18,24,34)`、Foreground White、BorderBrush `ARGB(255,96,165,250)`、BorderThickness 1、Padding `(6,2,6,2)`、Display/Aliased。由系统在鼠标悬停 Image 时以独立弹层显示；文本来源见 §4.4。Go 版若用 `UpdateLayeredWindow` 主画面则**不包含**该弹层；可用 Win32 `TOOLTIPS_CLASS` 或另建小 popup 窗口实现，或首版省略（不影响主合成与离线 PNG）。
- **底部状态栏 `TipBorder`**（3730-3756）：`Border`，宽 `W-20 = 239.75 DIP`，高 18 DIP，Left=10，Top=`H-22 = 167.0 DIP`，CornerRadius 6，Background `ARGB(225,12,17,29)`，Padding `(4,1,4,1)`，z=2000，初始 Collapsed；子 TextBlock 白字、UiFont、12 DIP、Display/Aliased、`TextTrimming=CharacterEllipsis`、居中、垂直居中。**注意：`Update-Tooltip`（3081-3141 旧 / 现 3081 起）已定义但全脚本无任何调用点（定时器/事件都未接线），因此当前实际运行中该底栏永远不可见（死代码）**。Go 首版应保持不可见；若以后要启用，其状态与文案逻辑照 `Update-Tooltip` 实现（见 §4.5）。
- **`IdleEmote` 浮字**（6 个 TextBlock，1684-1709、3813-3825）：仅离席 `drink_water` 停留在设施时调用 `Update-IdleEmote(i,trip,now,'咕噜咕噜',false)`：FontSize = sleepy?12.0:10.5 → 实际 **10.5 DIP**；Foreground sleepy?`RGB(255,243,176)`:`RGB(191,233,255)` → 实际**淡蓝 RGB(191,233,255)**；UiFont、Display/Aliased、无背景、z=1550。时间：`stayT=max(0,now-stayStartAt)`；`frac=((stayT/1000.0)%1.7)/1.7`；`Opacity = frac<0.18 ? frac/0.18 : max(0,(1-frac)/0.82)`；`left=((stayAt.x-152)*0.25)+6.0+frac*5.0`；`top=((stayAt.y-0)*0.25)-18.0-frac*11.0`；再夹取 `left ∈ [2, W-emW-2]`（非睡 emW=48 → 上界 209.75），`top >= 2`（无下界夹取）；自动宽度、不换行。`Hide-IdleEmote` 只设 Collapsed；隐藏发生在停留结束、Hide-Seat、Update-IdleLeave 等处；`Render-IdleWhale` 本身不隐藏 emote（由 Update-IdleTrip 的 stay 分支每帧更新；离开 stay 后 `Hide-IdleEmote` 在 2380 旧 / 现 2397 处调用）。实际模式仅非 sleepy，sleepy 分支为死路径。

---

## 4. 文字渲染规格

### 4.1 字体

- 主字体：随包 `pet/fonts/fusion-pixel-12px-proportional-sc.ttf`，WPF 以 `FontFamily(new Uri(fontDir+"/"), "./#Fusion Pixel 12px Proportional zh_hans")` 加载（3379-3390 区域，现 3387）；加载失败回退 `Microsoft YaHei UI`。
- 所有 WPF 文本统一 `TextFormattingMode=Display` + `TextRenderingMode=Aliased`（关闭 ClearType/灰度 AA，像素字清晰）。
- WPF `FontSize` 单位是 DIP（1/96 英寸 = 1 px @96 DPI）。在 96 DPI 窗口下字号即像素高度；在 384 DPI 调试位图中 12 DIP 字号渲染约 48 px 高。

### 4.2 文本元素样式与布局

| 元素 | 字体/字号/字重 | 颜色/背景/边框 | 布局算法 | 层级/位置 |
|---|---|---|---|---|
| 状态标签（ToolTip 文本） | UiFont 12 DIP | 颜色见各元素 | 单行；标题可能很长，由系统 ToolTip 自动宽度 | WPF 弹层 |
| `IdleEmote` | UiFont 10.5 DIP | RGB(191,233,255)；无背景 | 自动宽度单行；不换行；位置公式 + 夹取 | z=1550 |
| `ChatBubble` 文本 | UiFont 11 DIP；居中；`TextWrapping=Wrap` | 字 RGB(43,33,18)；气泡底 RGB(255,246,216)；边框 RGB(90,74,42) 1.5 DIP；圆角 4；内边距 (4,1,4,1) | 固定宽 96 DIP；文字自动换行；气泡 Border 自测高 → StackPanel = Border + Tail（`M0,0 L5,6 L10,0 Z`，Fill RGB(255,246,216)，Stroke RGB(90,74,42) 1.2，顶边距 -1，水平居中；高约 5–6 DIP）。整体高 `bh=DesiredSize.Height`（兜底 22） | z=1600；见下公式 |
| `QueueBadge` 文本 | UiFont 12 DIP，**Bold**，居中 | 白字；底 ARGB(240,245,158,11)；白边 1.5 DIP；圆角 10；Padding(6,1,6,1)；MinWidth 26 | 自动宽高，单行 `+N` | z=1500，(113.5,68.75) DIP |
| `DecorHint` | UiFont 10 DIP | RGB(196,246,236)；底 ARGB(232,16,24,34)；边 ARGB(230,100,220,200) 1 DIP；圆角 4；Padding(5,1,5,2) | 自动尺寸单行 | z=1900，(4,4) DIP |
| `TipBorder`（死代码） | UiFont 12 DIP，居中 | 白字；底 ARGB(225,12,17,29)；圆角 6；Padding(4,1,4,1) | 固定宽 239.75、高 18 DIP；单行 `CharacterEllipsis` | z=2000，Left 10，Top 167 DIP |
| 右键菜单/托盘 | UiFont（菜单 13 DIP；托盘 12 px GDI 字体） | 系统/WPF | OS 弹层 | 不在 Canvas |

### 4.3 聊天气泡布局算法（`Update-IdleChatBubble` 2275-2334 旧 / 现 2275 起）

1. 当前台词：`chatScript = IdleChatScripts[trip.chatScriptIndex % 13]`；`lineIdx = clamp(floor((now - trip.chatStartAt)/1700.0), 0, chatScript.Count-1)`；文本=line.text，表情=line.emote（缺省 `ellipsis`）。
2. 锚点（原生房间坐标）：若 `line.who=='target'` → `anchorX=targetStation.seatX`，`anchorY=targetStation.seatY - 142.0`；否则（visitor）→ `anchorX=trip.stayAt.x`，`anchorY=trip.stayAt.y - 68.0`。
3. 叠放错位：`stackCount` = 其他同时 `mode=='stay' && activity=='chat' && seatIndex < i` 的 trip 数；`anchorY -= stackCount * 118.0`。
4. `bw = 96.0`（DIP，固定）；测量气泡（StackPanel，宽 96）得 `bh = DesiredSize.Height`（>0，否则 22.0）。
5. `left = ((anchorX - 152.0) * 0.25) - bw/2.0`；夹取 `left ∈ [4.0, W - bw - 4.0] = [4.0, 159.75]`。
6. `top = ((anchorY - 0.0) * 0.25) - bh`；夹取 `top ∈ [4.0, H - bh - 4.0]`（当 `bh > H-8` 时上界小于下界，按代码顺序先 MIN→4 后 MAX→可能 <4；Go 需保持同一顺序 `if top<4 top=4; if top>maxTop top=maxTop`）。
7. 可见性：`Hide-IdleChatBubble` 于停留结束/目标离开/离席/`Hide-Seat` 时 Collapsed；`Hide-Seat` 也清 ChatEmote。每 tick 在活跃聊天 stay 时重新显示并更新。12 个 `ChatBubble` 按 seat i 独享。
8. 表情贴纸 `ChatEmoteImgs[i]`：14×14 DIP（16×16 源 NearestNeighbor），取 `EffectExtraFrames[emote]`；位置：`who=='target'` → 中心 `(targetStation.seatX+42, targetStation.seatY-108)`；visitor → `(trip.stayAt.x+26, trip.stayAt.y-54)`；`left=((emX-152)*0.25)-7`，`top=((emY-0)*0.25)-7`；z=1590。未知 emote → Collapsed。

### 4.4 文本来源清单

1. **状态文案 `StatusLabels`（495-506）**：`approval 等你审批`、`question 等你回答`、`waiting 等你处理`、`running 干活中`、`done 完工待看`、`failed 出错待看`、`idle 空闲`、`chat_respond 回话中`、`idle_yawn 打哈欠`、`idle_sip 喝口水`。缺失/空回退 `空闲`。
2. **在座鲸鱼 ToolTip（`Render-Seated` 2977-2987 旧）**：`$tipStatus · $tipTitle`；`tipStatus` 在 `phase=='linger'` 时强制 `玩一会儿`，否则 `StatusLabels[state]`；`tipTitle=item.title` 或 `未命名会话`。
3. **进出工位 ToolTip（`Render-Travel` 2920-2927 旧）**：`enter_run → 赶来中 · $title`；`sneak_out → 下班中 · $title`。
4. **离席 ToolTip（`Update-IdleTrip` 2350-2500）**：回程 `回工位`；张望 `东张西望`；唤醒 `伸个懒腰`；闲聊 `$trip.stayLabel`（`闲聊中`）；饮水 `$trip.stayLabel`（设施 `drinkLabel`：`接水中`/`喝咖啡中`）；打盹 `打盹中`；离开 `悄悄溜走中`；行走 `$walkLabel`（设施 `walkLabel`：`去接水中`/`去喝咖啡`；否则 `去喝咖啡`仅用于旧 activity `drink_coffee`；nap `去找地方打盹`；chat `去找人聊天`；其余 `闲逛中`）。格式均为 `$label · $title`。缺 title → `未命名会话`。
5. **底栏（死代码 `Update-Tooltip` 3081-3141）**：`$status · $title`；status：phase `in→赶来中`、`linger→玩一会儿`、`away→trip.stayLabel 否则 activity drink_water→去接水中 / drink_coffee→去喝咖啡 / 否则 溜达中；仍空→离席中`，否则 `StatusLabels[item.state]`，空→`空闲`。装修模式悬停摆件：`$hname：拖动移动 · 单击翻转`（label 缺失 `摆件`）；悬停桌子：`工位 $($hd+1)：拖动移动 · 松手吸附地砖`（1-based）。拖动中隐藏。
6. **离席饮水浮字**：`咕噜咕噜`（仅 drink stay，sleepy=false）。
7. **聊天气泡台词**：`IdleChatScripts`（184-269），共 **13 组**，每组 4 或 6 句（测试要求 ≥13 组、含 6 句组 ≥3），`who` 严格 visitor/target 交替，每句带 `text`（≤8 字）与 `emote ∈ {ellipsis, angry_vein, question, sweat_drop, heart, sparkle, exclaim, water_drop}`；每句 1700 ms（`IdleChatLineMs` 183）。例：`你在干嘛呢？`/`忙着呢，别吵`/`等会吃啥？`/`等忙完再说` 等。选组 `floor(roll*13)%13`，与 `lastChatScript` 相同则顺延 +1（2118-2123 旧）。
8. **状态气泡/圆点/表情**：无文字（纯精灵帧，见 §2.3、§3.5）。
9. **装修提示**：见 §3.10 固定文案。
10. **队列徽章**：`+N`（N=waitingWorking）。
11. **菜单/托盘/通知（OS UI，不进 Canvas）**：主题项 `ThemeLabels`（54）：`auto 自动（按节日）`、`default 默认`、`christmas 圣诞`、`lunar_new_year 春节`、`halloween 万圣节`、`mid_autumn 中秋`、`valentine 情人节`、`sakura_spring 樱花春日`（当前项前缀 `* `，其他 `  `）；`装修模式`↔`完成装修`；`摆件归位`、`工位归位`、`回到右下角`、`收起桌宠（托盘）`；托盘 `显示鲸鱼工位`、`回到右下角`、`退出桌宠（彻底）`、`鲸鱼工位 · 点击重新打开`、气泡 `鲸鱼工位` / `桌宠已收到托盘，点右下角的小鲸鱼图标就能重新打开。`。
12. **标题**：`item.title`（会话标题，动态任意文本）或 `未命名会话`。
13. **Latency**：脚本中搜索不到任何 latency/延迟文案或数值显示；无需实现。

### 4.5 Go 文字渲染建议

- 固定短文案（状态、提示、浮字、角标、菜单）可在构建期从 TTF 预烘成 glyph atlas/整句位图（Fusion Pixel 12 px 为点阵风格，预烘 1×/2×/4× 最省运行时依赖）；会话标题与聊天气泡含动态文本，需运行时排字。
- 运行时首选 **GDI `DrawTextW`**（`gdi32.dll` 经 `syscall.NewLazyDLL`）：启动 `AddFontResourceExW(fontPath, FR_PRIVATE=0x10, 0)` 私载字体，`CreateFontW(-pxHeight, 0,0,0, weight, 0,0,0, DEFAULT_CHARSET, ..., NONANTIALIASED_QUALITY, 0, faceName)`；先 `SelectObject` 到 1bpp/8bpp top-down DIB，`SetBkMode(TRANSPARENT)`、`SetTextColor(RGB(255,255,255))`，`DrawTextW` 用 `DT_CALCRECT` 测高/宽，再按对齐（`DT_CENTER|DT_VCENTER|DT_SINGLELINE`；聊天 `DT_WORDBREAK|DT_CENTER`；底栏 `DT_END_ELLIPSIS|DT_CENTER|DT_VCENTER|DT_SINGLELINE`）画白字；把亮度当覆盖度，用目标颜色乘覆盖度得到预乘 BGRA 再 SourceOver 到 Surface。也可用 GDI+ `GdipDrawString` + `TextRenderingHintSingleBitPerPixelGridFit`（需绑定 `gdiplus.dll` 扁平导出）。
- 关键参数映射：`pxHeight = round(fontSizeDIP * outPixelsPerDIP)`。在线输出 `outPixelsPerDIP = dpi/96`（96 DPI → 10.5/11/12 px）；离线调试 `= 4.0`（12 DIP → 48 px）。宽度测量必须用同一字号与 GDI 度量，否则聊天气泡高度/底栏截断会偏。字体族名先用 `AddFontResourceExW` 后创建 `LOGFONT` 查询实际 face（TTF 家族名可能是 `Fusion Pixel 12px Proportional SC` 或 `... zh_hans`），失败回退 `Microsoft YaHei UI`。
- 圆角矩形/气泡尾/菱形/椭圆：先写到 A8 覆盖度蒙版再着色混合；ChatBubble 的 Border 高度 = Padding 上下 2*1 + TextBlock 测量高度 + BorderThickness 2*1.5 = `textH + 5` DIP；StackPanel 总高再加尾形高（Path 几何 0..6 高，Margin Top -1 → 约 +5）→ 用于 `bh`。建议直接按 WPF 结构累加，或提供 `MeasureChatBubble(text)` 单测。
- 防抖/缓存：文字层按 `(element, text, size, state)` 缓存 DIB；聊天每 1700ms 才变一次；Tooltip/标题每 tick 可能不变。

---

## 5. 体检报告 P0 问题在渲染层必须做对的点

### 5.1 摆件接触阴影漏设 Width/Height（HEAD 可复现）

- HEAD 现象：`Initialize-Props` 创建 `Ellipse` 未给宽高（WPF Shape 默认 0×0），`Update-PropVisual` 只设置 Fill/Left/Top/ZIndex/Visibility，没有设置 `Width/Height`，结果阴影位置正确但**永远不可见**。
- 工作树已修（1067-1070）：在 `Update-PropVisual` 计算 `sw/shH` 后立即 `$shadow.Width=$sw; $shadow.Height=$shH`。
- Go 要求：摆件阴影为**有尺寸**的纯色椭圆：宽 `sw = max(8.0, round1(def.width*scale*S*0.72))` DIP、高 `shH = max(4.0, round1(sw*0.32))` DIP，色 `ARGB(88,8,13,20)`，中心在 `DIP(pos.x, pos.y-2.0)`（`sLeft/sTop` 用 round 到整 DIP 后作为左上角），z=`round(pos.y)-1`，与摆件同显隐（不可见主题摆件阴影也隐藏）。回归测试：渲染 default 主题时 water_cooler/coffee_machine 下方应出现阴影像素；渲染圣诞主题时圣诞树阴影出现；非当前主题节日阴影为 0。8 个摆件 sw/shH 数值见 §3.9。

### 5.2 拖动工位时在座 WhaleImgs/HatImgs/BubbleImgs/DotImgs 滞后

- HEAD 现象：拖动中 `Update-StationLayout` 只更新 `DeskImgs`、`ChairImgs`、`OverlayImgs`、HitBoxes 与 `SubBaseX/Y`、ZIndex；`WhaleImgs/HatImgs/BubbleImgs/DotImgs` 的 Canvas.Left/Top 只在下一轮 40ms timer 的 `Render-Seated` 才按新 `Stations[i]` 重算，于是拖动时鲸鱼/帽子/气泡比桌子晚一帧，视觉脱节；`Render-Seated` 的 ZIndex、Chair、Overlay 已即时，但鲸鱼/帽子自身的 ZIndex 也滞后。
- 工作树已修（4006-4044）：当 `Seats[i]` 存在且 phase 为 `at`/`linger` 时，计算 `shiftX=(newSeatX-prevSeatX)*S`、`shiftY=(newSeatY-prevSeatY)*S`（DIP），对 Visible 的 WhaleImgs[i]/HatImgs[i] 加位移并把 ZIndex 设为 `round(seatZ)`；对 Visible 的 BubbleImgs[i]/DotImgs[i] 加位移（Z 固定 1000/1001）。同时 4045-4071 把在途 `in/out` 阶段进度按比例保留并重写 `PhaseStarts`，`return` 模式重算到新 seat 的路径。
- Go 要求（根治）：**不要维护增量精灵位置缓存**。每帧渲染都以当前 `Stations[i]`（deskX/deskY 派生的 seat/mon/Z）和 `now` 重新计算所有元素的位置、Z、可见性；拖动锚点变更只是一个状态写入，下一帧（以及同一事件里的同步重绘）自然整体一致；或用统一的 `Layout.Station(i)` 派生对象，任何引用 `seatX/seatY/seatZ/monX/monY` 的绘制都现场读取。需要重绘触发：拖动/吸附导致模板状态变化后立即 `Invalidate`+合成一次（不等 40ms 定时器）。多次拖动同一工位在途的 `in/out/return` 路径、子鲸鱼 base 位置、鲸鱼阴影、地毯高亮也应使用派生值；Go 里这些全部由 `Station` 现算即可，无需补丁式 shift。

---

## 6. Debug 模式与离线渲染测试

参数定义 7-14：`-DebugRenderPath <png>`、`-DebugNowMs <double>`（默认 -1）、`-DebugTravel`（switch）、`-DebugLeaveAtMs <double>`（默认 -1）、`-DebugIdleAfterMs <double>`（默认 -1）、`-DebugIdleWorkingIds <string>`、`-DebugDecorMode`（switch）。入口 4480-4537（工作树）。

执行顺序（仅当 `-DebugRenderPath` 非空；不显示窗口、不启动 Timer/托盘）：

1. `Read-StateFile`（4482）：读 `-StateFile` JSON（`instanceId/inputFocused/sessions[{id,title,state,updatedAt,subagents[{id,state}]}]`）；`instanceId` 必须等于 `-InstanceId` 否则关窗。
2. `LastTickMs = Stopwatch.Elapsed.TotalMilliseconds`；若 `-DebugTravel` 则先置 `Hydrated=true`（平时首 tick 由 `!wasHydratedBefore` 产生 `SubBootstrapTick`）。
3. `debugNow = DebugNowMs >= 0 ? DebugNowMs : Stopwatch.Elapsed.TotalMilliseconds + ClockOffsetMs`（4485）。
4. `Update-Simulation -NowOverride debugNow`（4486）。
5. 若 `-DebugTravel`：`Update-DoorAnimation(Stopwatch.Elapsed.TotalMilliseconds + 250.0)` 然后 `Update-Simulation`（**无 NowOverride，使用真实时钟**）再模拟一次（4487-4490）——用来截图完全打开的门；测试未见调用。
6. 若 `-DebugLeaveAtMs >= 0`（4491-4508）：把所有 session 的 `subagents=@()`；`Update-Simulation debugNow`；若 leave>0：先 `Update-Simulation debugNow + min(leave, SubDoneMs=1500)`（让 done→exit 转换发生），若 leave>1500 再 `Update-Simulation debugNow + leave`；最后 `Update-Simulation debugNow + leave + 200` 让门完全关闭/子鲸鱼消失。用于测试 `done`/`exit_run`/消失三阶段。
7. 若 `-DebugIdleAfterMs >= 0`（4509-4524）：解析 `DebugIdleWorkingIds`（逗号分隔，空串→空数组）；所有 session：id 在保留列表 → state=`running`，否则 state=`idle`；`ActiveIds = keepWorking`；`Update-Simulation debugNow`；`idleSteps = ceil(DebugIdleAfterMs/200.0)`，对 step=1..idleSteps 依次 `Update-Simulation debugNow + step*200.0`。用于把演示会话在 20s 冷却（`CooldownMs=20000`，`inputFocused=false` 时每 tick 按 dt（≤200ms）递减，且先进入 `linger`）后推进到离席游走/饮水/打盹/聊天；`keepWorking` 会话保持 `running` 以便渲染 chat 对象。想要进入 idle 短途，`DebugIdleAfterMs` 至少 >20000（加余量控制目标时刻）。
8. 若 `-DebugDecorMode`：`Set-DecorMode $true`（显示 78 格高亮与装修提示；无目标槽时全部按 occupied/free 颜色）。
9. `canvas.Measure(W,H)` → `Arrange(Rect(0,0,W,H))` → `UpdateLayout()`。
10. `RenderTargetBitmap(1039, 756, 384, 384, Pbgra32)` → `Render(canvas)` → `PngBitmapEncoder` 写 `DebugRenderPath`，日志 `debug render done`，`exit 0`（4529-4536）。输出 **1039×756 RGBA PNG，内容 = 原生房间坐标 1:1（原点为 CropX=152）**。

已存在的端到端渲染测试（`tests/pet-tests.ps1` 680-777）：

- `Invoke-PetRender(stateFile,out,nowMs,leaveAtMs)`（705-720）：以 `powershell.exe -NoLogo -NoProfile -STA -ExecutionPolicy Bypass -File desktop-pet-modular.ps1 -StateFile ... -BridgeUrl http://127.0.0.1:39599 -InstanceId test-instance -HostPid 20724 -AssetsDir petDir -LogFile ... -DebugRenderPath out -DebugNowMs nowMs` 启动，若 leaveAtMs≥0 追加 `-DebugLeaveAtMs`。**注意：718 行仍断言输出为 `940x688`（旧 cutout 尺寸），与当前 RenderTargetBitmap 1039×756 不符，是过期测试；Go 移植以脚本 1039×756 为准，并应修正测试期望。** 测试设置 `LOCALAPPDATA` 到临时目录并在 `dsh-whale-pet\theme.txt` 写 `default`，因此默认主题、无摆件存档。
- 743-746：`active-5000.png`（3 个 subagents：typing/waiting_approval/typing）与 `none-5000.png` 像素差 >200。
- 748-751：`done-5000.png`（subagent state=done，不属于 typing/waiting_approval，不应出现在新会话）与 `none-5000.png` 差 ==0。
- 753-759：`leave-500.png`（5000+500，done 阶段）与 none-5700 差 >30；`leave-2500.png`（+2500，exit_run）与 none-7700 差 >30；`leave-4500.png` 与 none-9700 差 ==0。
- 762-766：`leave-4500.png` 与 none-9700 差 ==0（所有子鲸鱼消失、门关闭后与无 sub 基线逐像素一致）。
- 768-771：6 个 running 会话 vs 7 个 running 会话，在 `-DebugNowMs 5000` 下差 >200（第 7 个出现 `+1` 队列徽章）。
- 相关静态断言：179-186（`AllowsTransparency=$true`、背景 Transparent、不得 `try { Apply-OfficeRegion }`、`slot.toX -lt slot.fromX` 决定翻转、`$subImg.RenderTransform = $script:FlipX`）；78-99 素材尺寸（props 仍按旧 `props/` 期望，已过期）；573-678 为旧 v3.1 的 14 槽/旧 props 断言，与当前 78 槽/props_v32 不一致，移植时以脚本为准。

Go 侧离线测试建议：

- 提供 `whale-render -state state.json -assets pet/ -now 5000 -out out.png [--travel] [--leave-at 500] [--idle-after 22000 --idle-working id1,id2] [--decor]`，实现同一套时钟驱动与模拟顺序；渲染直接输出 1039×756（等价 dpiScale=4）。绝不在渲染路径调用 `time.Now()`。
- 复刻上述差分断言：`diffPixels(a,b) > N` / `==0`；基线（none）与 active/leave/seven 对比。注意 Go 与 WPF 的 HighQuality 缩放/文字抗锯齿不会逐字节相同，因此跨实现只比较结构和阈值（如 changed-pixel 数量、包围盒、alpha 轮廓）；字节级 golden 应使用 Go 自身基线并在 CI 允许容差。WPF 输出可作为人工对照图，重点核对：背景裁切位置、6 桌/6 椅/帽子位置、子鲸鱼 4 槽位置、队列徽章位置、门三帧、摆件阴影可见。

---

## 7. Go 包设计建议

### 7.1 包/文件划分（仅标准库，`CGO_ENABLED=0`，Win32 走 `syscall.NewLazyDLL`）

```
cmd/whale-pet/main.go            // 进程入口：参数、单实例、窗口、定时器(40ms)、状态文件轮询、托盘/菜单
cmd/whale-render/main.go         // 离线调试渲染 CLI（复刻 -Debug*，输出 PNG）
internal/spec/
    constants.go                 // W,H,S,Crop*,WhaleScale,Pivot*,Effect*,Sub*,CooldownMs,IdleWakeMs...
    anim.go                      // Anim{Row,ColStart,Frames,FPS} 各表 + 帽子 offset/delta 表
    stations.go                  // Station 默认 6 组 + SetGeometry/SetPath 派生
    props.go                     // PropDefs(8)、PropOrder、PlacementSlots(78)、Footprint、ThemeFiles、主题日期
    text.go                      // StatusLabels、ChatScripts(13 组)、提示/菜单字符串
    layout.go                    // 坐标换算：NativeToDIP、NativeToDevice、RoundHalfEven、GetPointAlong、TestMovesLeft
internal/assets/
    assets.go                    // 加载 pet/ 下 PNG（image/png + NRGBA/RGBA）、私有字体句柄
    sprites.go                   // 帧切片（40×40/28×24/80×90/16×16/整图），预乘 & 直通缓存
internal/sim/
    world.go                     // World{Stations,Seats,IdleTrips,SubSlots,SessionByID,ActiveIds,Door,Theme,PropState,...}
    seats.go                     // ReconcileSeats / 偏好座位与帽子 SHA1 哈希
    idle.go                      // 性格、roll、路线、决定、trip 状态机（只产状态，不画像素）
    subwhales.go                 // 子鲸鱼 slot 状态机
    door.go                      // DoorMode 状态机
    update.go                    // Update(now) 顺序：读状态→Seats→QueueBadge→Ambient→每席渲染状态解析→门
internal/scene/
    drawlist.go                  // BuildDrawList(w World, now float64, scale float64, ui UIState) []DrawCmd
    shedulevisuals.go            // 各元素定位/动画帧号/可见性/z/seq（本文 §3 的全部规则）
    textlayout.go                // 气泡/浮字/角标尺寸与位置（调用 text.Measurer）
internal/raster/
    surface.go                   // Surface{W,H int; Pix []byte} 预乘 BGRA；Clear、BlitSprite、SourceOver
    resample.go                  // 最近邻；双线性/Bicubic 或面积预滤波（HighQuality 缩放）、x 镜像
    shapes.go                    // 椭圆径向渐变、纯色椭圆、圆角矩形、边框、菱形 AA、三角尾巴
internal/text/
    gdi.go                       // DrawTextW 测宽高/渲染覆盖度蒙版；字体加载/回退
    cache.go                     // 文本蒙版缓存（按字符串/字号/宽度）
internal/platform/win32/
    layered.go                   // CreateWindowExW + UpdateLayeredWindow(PBGRA DIB)
    dpi.go                       // SetProcessDpiAwarenessContext / GetDpiForWindow / 坐标换算
    input.go                     // 鼠标命中(席位/摆件/工位/拖动/右键)、窗口拖动、托盘 NotifyIcon、PopupMenu
internal/debugrender/
    render.go                    // 驱动 sim.Update 的 Debug 时序，Compose→PNG
```

### 7.2 核心数据结构

```go
type Vec2 struct{ X, Y float64 }          // 原生坐标或 DIP，用字段名/注释区分
type Anim struct{ Sheet SheetID; Row, ColStart, Frames int; FPS float64 }

type Station struct {                     // 只存 deskX/deskY（+默认值）；其余现算
    DeskX, DeskY float64
    DefaultDeskX, DefaultDeskY float64
    Path, RevPath []Vec2
    Total, EnterMs, ExitMs float64
}
func (s *Station) SeatX() float64 { return s.DeskX - 62 }
func (s *Station) SeatY() float64 { return s.DeskY - 4 }
func (s *Station) SeatZ() float64 { return s.SeatY() + 30 }
func (s *Station) MonX() float64  { return s.DeskX + 12 }
func (s *Station) MonY() float64  { return s.DeskY - 121 }

type Seat struct{ ID, Phase string; Since float64 }
type SubSlot struct{ ID, Phase, State string; StartedAt, FromX, FromY, ToX, ToY, Duration float64 }
type PropState struct{ Slot int; X, Y float64; Flip bool }
type DoorState struct{ Mode string; Frame int; Since float64 }
type World struct {
    Seats [6]*Seat; IdleTrips map[int]*Trip; SubSlots map[int]*SubSlot
    Stations [6]Station; PropState map[string]PropState
    Sessions map[string]Session; ActiveIDs []string
    Door DoorState; ThemeName string; DecorMode bool
    SubSlots [24]SubSlot; SubBootstrap bool /* 等 */
    HitBoxes [6]Rect
}

type DrawKind int
const ( KindSprite DrawKind = iota; KindEllipseGradient; KindEllipseSolid; KindRoundRect; KindPolygon; KindText )
type DrawCmd struct {
    Z, Seq int                  // WPF ZIndex 与插入顺序（稳定排序用）
    Kind DrawKind
    Dst Rect                    // DIP 坐标/尺寸（左上角 + 宽高）
    Src SpriteRef               // 帧引用（sheet + sx,sy,sw,sh）；或颜色
    FlipX bool
    Alpha float64               // 元素整体不透明度
    Filter FilterKind           // Nearest / HighQuality
    // 形状/文字专用字段：Fill, Stroke, CornerRadius, Padding, Text, FontSize, TextAlign/Wrap/Trim...
}
```

`BuildDrawList` 每帧生成约 6 桌+1 门+8 摆件(2 阴影)+最多 18 地砖可见（装修时 78）+6*(overlay/chair/whale/hat/bubble/dot)=36+24 子+6 阴影+6 emote+6 气泡+6 贴纸+角标/提示+环境 4，<200 条命令；按 `(Z, Seq)` 稳定排序后交给 raster。

### 7.3 每帧合成流程（伪代码）

```go
func ComposeFrame(w *World, nowMs float64, dpiScale float64, ui UIOverrides, out *raster.Surface) {
    // dpiScale = 窗口 DPI / 96（96 DPI → 1.0；离线调试固定 4.0，输出 1039×756）
    outW := int(math.Round(spec.W * dpiScale))   // 259.75*4 = 1039
    outH := int(math.Round(spec.H * dpiScale))   // 189*4 = 756
    out.Reset(outW, outH)                        // 清零为全透明预乘 BGRA

    cmds := scene.BuildDrawList(w, nowMs, dpiScale, ui) // 纯函数；内部按 §3 计算 Z/Seq/DIP 矩形
    sort.SliceStable(cmds, func(i, j int) bool {
        if cmds[i].Z != cmds[j].Z { return cmds[i].Z < cmds[j].Z }
        return cmds[i].Seq < cmds[j].Seq
    })
    for _, c := range cmds {
        pxRect := c.Dst.Scale(dpiScale)           // DIP × outPixelsPerDIP
        switch c.Kind {
        case KindSprite:
            out.BlitSprite(c.Src, pxRect, c.FlipX, c.Alpha, c.Filter)
        case KindEllipseGradient:                 // 鲸鱼阴影：径向 alpha 122→0, RGB(5,9,16)
            out.FillEllipseRadial(pxRect, c.Alpha, c.Colors)
        case KindEllipseSolid:                    // 摆件/子鲸鱼阴影：纯色 ARGB
            out.FillEllipseSolid(pxRect, c.Color, c.Alpha)
        case KindRoundRect:                       // 气泡/角标/底栏/提示：填充+圆角描边
            out.FillRoundRect(pxRect, c.Radius*dpiScale, c.Fill, c.Stroke, c.StrokeW*dpiScale)
        case KindPolygon:                         // 地砖菱形
            out.StrokeFillPolygon(pxRect, c.Pts, c.Fill, c.Stroke, c.StrokeW*dpiScale)
        case KindText:
            out.DrawText(c)                       // GDI 蒙版→覆盖度×颜色→预乘 SourceOver
        }
    }
}
```

各元素 `DIP` 矩形按 §3 公式直接从当前 `w.Stations/PropState/Seats/...` 与 `nowMs` 计算（不要缓存位置），`Z = roundToEven(anchorY)` 等遵守 WPF 舍入；`Seq` 使用 §3.1 的插入序号常量。窗口层：

```go
// 每 40ms tick：读状态文件(变更才解析) → w.Update(now) → ComposeFrame(w, now, dpi/96) → present
func present(hwnd HWND, s *raster.Surface, screenDipX, screenDipY, dpiScale float64) {
    memDC := CreateCompatibleDC(0)
    bmp := CreateDIBSection32TopDown(s.W, s.H)     // biHeight 为负；BGRA 预乘
    copy(dibBytes, s.Pix)
    ptDst := POINT{int32(math.Round(screenDipX*dpiScale)), int32(math.Round(screenDipY*dpiScale))}
    size := SIZE{int32(s.W), int32(s.H)}
    UpdateLayeredWindow(hwnd, 0, &ptDst, &size, memDC, &POINT{0,0}, 0,
        &BLENDFUNCTION{BlendOp: AC_SRC_OVER, SourceConstantAlpha: 255, AlphaFormat: AC_SRC_ALPHA}, ULW_ALPHA)
}
```

窗口样式建议：`WS_POPUP`（无边框、无标题栏），扩展 `WS_EX_LAYERED | WS_EX_TOPMOST | WS_EX_TOOLWINDOW | WS_EX_NOACTIVATE`；`ShowWindow(hwnd, SW_SHOWNOACTIVATE)`；`SetLayeredWindowAttributes` 不需要（用 `UpdateLayeredWindow` 的 `ULW_ALPHA`）；`WM_NCHITTEST`/鼠标消息按 `Test-InteractivePoint` 同款规则做命中（席位矩形、摆件包围盒、装修命中；透明区域交给系统穿透）。DPI 变化（`WM_DPICHANGED` 或定时检查）时按新 `dpiScale` 重合成并调整窗口位置（保存的 Left/Top 为 DIP）。

### 7.4 性能与确定性

- 96 DPI 主窗口仅 260×189 像素，整帧预乘合成极轻；最高 400% 时 1039×756×25fps 仍 <20 MPix/s。背景/桌子/摆件的高质量缩放可按 `(dpiScale, 素材, 目标尺寸)` 预计算缓存；主题/工位/摆件变化时失效。动态位图（鲸鱼/帽子/子鲸鱼/overlay）用最近邻逐点缩放，直接预乘源图后混合即可。
- `BuildDrawList` 与 `sim.Update(now)` 必须为 `now` 的纯函数（除明确的模拟状态推进），不读系统时钟/随机数，才能复用 `-DebugNowMs/-DebugLeaveAtMs/-DebugIdleAfterMs` 离线对比；SHA1 种子（帽子、座位、idle rolls）用标准库 `crypto/sha1`。
- 与 WPF 的已知可接受偏差：HighQuality（背景/桌/摆件）的采样核、文字 hinting、WPF 的布局取整（UseLayoutRounding）可能造成 ±1 像素边缘差；结构、位置、颜色、alpha 语义必须以本文公式为准。优先写 Go 端的单元测试：坐标换算、帧号取模、帽子偏移、气泡夹取、队列徽章条件、Debug 时序，再写 PNG 差分回归。

---

## 附：关键行号索引（工作树 4603 行）

| 内容 | 行号 |
|---|---|
| 参数（Debug*） | 1-15 |
| 核心常量、主题、帽子表 | 32-81 |
| 子鲸鱼常量/表 | 83-105 |
| 离席动画/帽子表 | 107-156 |
| IdleChatScripts | 183-269 |
| PlacementSlots / PropDefs / PropOrder | 292-417 |
| Animations / OverlayAnims / StateVisuals / EffectOffsets / StatusLabels | 458-506 |
| Stations / Set-StationGeometry / Set-StationPathFromDoor | 515-541 |
| HitBoxes 初始计算 | 650-659 |
| Load-Bitmap / New-Crop | 786-800 |
| Update-SlotVisuals / Set-DecorMode | 940-1022 |
| Update-PropVisual（含阴影修复 1067-1070） | 1031-1078 |
| Initialize-Props | 1188-1323 |
| Get-DpiScale / Set-ImagePosition | 1325-1392 |
| Update-DoorAnimation | 1493-1540 |
| Set-PetTooltip | 1618-1650 |
| Set-IdleShadow / Update-IdleEmote / Render-IdleWhale / Render-SneakOutAt | 1652-1821 |
| Update-IdleChatBubble / Hide-IdleChatBubble / Update-IdleTrip | 2264-2500 |
| Update-QueueBadge / Update-AmbientLife | 2515-2583 |
| Update-Simulation / Hide-Seat | 2585-2734 |
| Set-SubShadow / Set-SubFrame / Render-Subwhales | 2736-2914 |
| Render-Travel / Render-Seated / Update-Tooltip | 2925-3141 |
| 窗口/Canvas/字体/背景/桌子/门/帧裁剪/6 席对象/文字 UI | 3356-3911 |
| Update-StationLayout（含 4006-4044 拖动同步修复） | 3931-4071 |
| Get-DeskAtPoint / Test-StationAnchor | 4077-4130 起 |
| 定时器 40ms / Debug 渲染入口 | 4466-4537 |

