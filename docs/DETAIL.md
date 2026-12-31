# 鲸鱼工位 · 桌面宠物

浮在 DSH 窗口之外的像素鲸鱼办公室桌宠（插件代码 v0.6.2，原生 Go 运行时；素材：DSH Pixel Whale Office Assets v3.1.0 + mini-side assets v1.0）。它是一个独立的、无边框、置顶、不占任务栏的 Windows 窗口；背景按办公室轮廓镂空，透明处鼠标可直接点到后面的桌面或其它窗口。

## 架构

- **Host 半 `index.js`**：在 `127.0.0.1` 的 39527–39540 中选一个空闲端口起桥接 HTTP 服务（`/health`、`/state`、`/events`、`/open`），把 Web 半发布的会话状态写到临时状态文件，并启动桌宠进程 `powershell.exe -STA -File pet/desktop-pet.ps1`。插件卸载或 DSH 退出时自动关闭桌宠并清理状态文件；桌宠也会在 Host 进程消失后自行退出。
- **Web 半 `client.js`**：不再注册 `shell.overlay`，DSH 窗口内不再有任何工位面板。它探测本机桥接端口，订阅 `sessions.list`、`workspaces.list`、`uiSession.sessionStatus` 及输入框焦点，把排行后的主会话列表（id、标题、状态、更新时间）POST 给 `/state`（事件触发加 1.2 秒心跳）；同时订阅 `/events`，收到 `whale-open` 时调用 `uiWorkspace.openSession(id)`。
- **桌宠进程 `pet/desktop-pet.ps1`**：Windows PowerShell 5.1 + WPF 运行；定时读取状态文件，驱动座位分配、冷却、出入路径、门动画、帧动画，以及拖动/点击/右键菜单/提示。

## 窗口与外观

- 窗口 `WindowStyle=None`、`ResizeMode=NoResize`、`Topmost=True`、`ShowInTaskbar=False`、`ShowActivated=False`；v0.1.4 起使用 `AllowsTransparency=True` + `Background=Transparent` 的 WPF **逐像素 alpha 分层窗口**呈现办公室轮廓，不再调用 1 位 `SetWindowRgn`（它对斜边只能做阶梯裁剪，是之前背景毛刺的来源）。背景图自带 2× 超采样抗锯齿 alpha，经高质量缩放到 294×215 物理像素后由 DWM 直接与该 alpha 混合，轮廓平滑；实测透明角点 `WindowFromPoint` 返回下层 DSH 窗口、房间内部返回桌宠窗口，点击穿透和主鲸鱼点击都保留。`WhalePetRegion` 类仅保留为未调用的历史实现。
- 窗口按 1344×756 原生坐标的 1/4 布局，显示尺寸 235×172 DIP；系统 DPI 缩放 125% 时客户区为 294×215 物理像素。
- v1.3.0 的 `office_bg.png` **本身已经预切好 2× 超采样抗锯齿的等距六边形透明蒙版**（1344×756 RGBA，alpha 0–255）。`pet/office_bg_cutout.png` 直接取它的 alpha 包围盒 (201,35)–(1141,723)，裁成 940×688，不再做二次颜色去底；墙边更干净，没有旧版采样噪点。
- v1.3.0 素材共 6 张 PNG：`office_bg.png`、`whale_spritesheet.png`、`empty_chair.png`、`effects_spritesheet.png`、`screen_overlays.png`、`door_anim.png`；全部以内容哈希文件名同时存放在 `lib/assets/`，经 `./assets/*` 导出：`office_bg-02cd6f97cf52.png`、`whale_spritesheet-3d81770ef69a.png`、`empty_chair-69346c45d89c.png`、`effects_spritesheet-06d9dffd9efe.png`、`screen_overlays-d29adb830f67.png`、`door_anim-7c61ee22b906.png`。
- v1.2 起背景就是**无静态椅子**版本；6 把可旋转办公椅分别是独立 `empty_chair.png` 与鲸鱼落座动画帧的一部分。v1.3.0 继续沿用这一结构，并重绘了鲸鱼立绘（更大的白肚皮、更干净的外轮廓、实心飞行员墨镜、白色咖啡杯，去掉脸边彩色噪点）。

## v2.1.0 更新（插件 0.1.5）

- **子代理小鲸鱼新骨骼** `sub_whale_spritesheet.png`（112×96，4 行 ×4 列，28×24 帧，3.4×，枢轴 (14,18)）：Row 0 `enter_run`（4 帧 10fps，280px/s，新派发从门口 `(455,360)` 小跑进场）、Row 1 `typing`（4 帧 8fps，30° 轴测敲笔记本）、Row 2 cols 0–1 `done`（2 帧 2fps，完工后合上笔记本打盹 1.5 秒）、Row 2 cols 2–3 `waiting_approval`（2 帧 4fps，红 `!`）、Row 3 `exit_run`（4 帧 8fps，180px/s，跑向门口并在后 25% 淡出）。主机只发布 `typing`/`waiting_approval`；桌宠在子代理从发布列表消失后本地走 `done` → `exit_run` 并回收槽位。子代理进场/退场期间门也参与开合；向左移动时水平翻转。首次启动已在运行的子代理直接落位（不补跑进场）。
- **主鲸鱼闲置性格** `whale_idle_spritesheet.png`（160×120，4 列 ×3 行，40×40 帧，4.2×，枢轴 (20,32)）：Row 0 `walk_idle`（4 帧 6fps，115px/s）、Row 1 `drink_water`（4 帧 4fps）、Row 2 `nap_lounge`（4 帧 3fps）。`personality = SHA1(sessionId + ':personality') % 4` → `wander | drink_water | nap_lounge | leave_door`。20 秒缓冲结束且没有第 7 个活跃会话等待时，按性格开始外出：`wander` 先走 `(520,405)→(665,465)→(820,515)→(965,510)→(785,555)→(600,485)→(520,405)` 循环；`drink_water` 走到饮水机 `(1032,488)` 播接水；`nap_lounge` 按 `SHA1(id + ':nap') % 3` 选 `(965,530)/(575,388)/(850,540)` 打盹；`leave_door` 走原来的 `sneak_out` 路径离场。外出期间原工位 `empty_chair` 显示、席位保留、帽子收起。会话重新活跃时立即沿 `walk_idle` 走回自己的座位（170px/s），到达后恢复在岗动画。第 7 个活跃会话等位时，外出鲸鱼会被优先选为腾位对象，沿 `sneak_out` 走向大门后释放工位。
- **第 7 活跃会话抢占与排队角标**：`Reconcile-Seats` 接收 `states` 映射。六席全满且有活跃会话等位时，腾位优先级为 **`away`（闲逛/接水/打盹）> `linger`（最久的 20 秒缓冲）> `done`/`failed`（slacking 完工未读）**；`running`/`approval`/`question`/`waiting` 的在岗鲸鱼不会被抢占。空出席位要等旧鲸鱼离场结束后才交给下一位。六席全部处于在岗状态且还有 working 会话等位时，在推拉门旁显示琥珀色圆角 **`+N`** 角标（`QueueBadge`，不参与鼠标命中）；等待者含 done/failed 时不计入 `+N`。
- **v0.1.6 路线与字体**：外出/接水/打盹的全程路线改由 `pet/idle_routes.json` 提供（离线 A* 在 `office_bg_cutout.png` 的纯地板区域求解，2px 净空，避开桌/显示器/花盆；绕开 v2.1 配置里落在桌面上的 W0/W1/W4/W5 点）。闲逛是从自己座位出发绕安全环线一圈的闭合折线（约 1700–1800 点、长度约 2060 原生像素）；接水/三处打盹各有一条约 100–900 长度的多段折线。返程由 `Get-RouteBackFromDistance` 截取已走路线的反向部分，保证不切桌；外出被第 7 会话抢占时直接收回并释放座位（不再硬走穿桌直线）。UI 字体随包附带 `pet/fonts/fusion-pixel-12px-proportional-sc.ttf`（由 Fontsource 的 Fusion Pixel 12px Proportional SC WOFF 转回 TTF，5.9MB，OFL-1.1 许可文本同目录）：右键菜单及各子菜单、`Set-PetTooltip` 生成的悬停提示、底部提示条与 `+N` 角标都使用该字体并设为 `Display + Aliased`；字体不可用时回退 Microsoft YaHei UI。
- **v0.1.7 返程与入口**：`idle_routes.json` 每条外出路线新增 `wanderReturn / drinkReturn / napReturn` 采样表（约每 60 原生像素一个点）；`Start-IdleReturn` 取离当前进度最近的采样点，用 `Get-RouteForwardSegment` 沿原路线短距离对齐，再走该采样点到自己工位的 A* 最短地板捷径（不再倒放整圈）。主题子菜单不再用 WPF `IsCheckable` 复选框，改为标题前单星号 `* ` 单选标记（`Update-ThemeChecks` 只改 Header）；v0.1.8 修复 PowerShell 变量名大小写不敏感造成的别名冲突：遍历变量改为 `$choiceKey`，不再与 `$script:ThemeChoice` 撞名，否则所有菜单行都会误显示星号/勾选；右键「收起桌宠（托盘）」调用 `Hide-PetToTray`（窗口 `Hide()`，进程/桥接/计时器继续），系统托盘 `NotifyIcon`（`pet/whale-tray.ico`）左键或「显示鲸鱼工位」调用 `Show-PetFromTray`；托盘菜单「退出桌宠（彻底）」才 `Close-Pet`。
- **v0.2.0 闲置自由串联与聊天**：`idle_routes.json` 3.3 版是 27 个地板节点全连接网络（`s0..s5`、`water=(1071,511)`、`nap0..2`、`loop0..9`、`visit0..5`、`door`）；`IdlePersonas` 4 种会话哈希性格（explorer 闲不住 / hydrator 水搭子 / sleeper 瞌睡虫 / homebody 恋家鲸），各带 wander/drink/nap/chat 权重、饮水/打盹停留时长与耐心预算区间；`Get-IdleRoll(id,serial,step,salt)` 用 SHA1 产生可复现随机；`Start-IdleNextDecision` 串联活动，`Set-IdleWalkTo` 走网络最短路，`Enter-IdleStay` 产生随机饮水/打盹/聊天停留，预算耗尽走 `leave` 到门口淡出并释放座位；`Update-IdleChatBubble` 在 6 个带下指尖角的像素气泡里每 1.7 秒切一句（气泡锚定在说话者正上方、尖角指向说话者），3 套对白覆盖「你在干嘛呢？/忙着呢，别吵/等会吃啥？/等忙完再说」等；聊天对象仅限其他正在干活的就座鲸鱼，站在桌边侧面 `visit0..5`（`(598,357) (724,417) (850,477) (350,511) (485,571) (587,631)`）；`Start-IdleReturn` 比较当前路段回起点或到终点后再走网络最短路两条候选。饮水点从圣诞树/金桔树/南瓜灯所在的 `(1032,488)` 挪到 `(965,490)`；`context-menu-template.xaml` + `menu-template.xaml` 去掉默认菜单的图标列、分隔线和竖条。
- **v0.3.0 生命感**：`Select-IdleActivity` 在 `IdlePersonas` 基线权重上乘身体驱动（wander `0.78+0.72*energy`、drink `0.35+1.80*thirst`、nap `0.25+2.00*(1-energy)`、chat `0.45+0.80*energy+0.35*(1-thirst)`）；`Update-IdleNeeds` 让体力按 0.0065/s 下降、口渴按 0.0075/s 上升，`Complete-IdleActivity` 喝水后口渴 ×0.18、打盹 +0.58 体力。`WhaleShadows` 是 6 个径向渐变椭圆，`Set-IdleShadow` 用于 `Render-IdleWhale`/`Render-SneakOutAt`/`Render-Travel`，`Render-Seated`/`Hide-Seat` 隐藏；`SubShadows` 24 个给子代理用，`Set-SubShadow` 在各渲染分支更新、`Clear-SubSlot` 隐藏。`Render-IdleWhale` 对 `walk_idle` 加 2.4px 上下颠动；`IdleEmotes` 文本只在喝水时显示 `咕噜咕噜`；打盹素材自带 zZ，v0.3.1 起不再叠加额外 `z z` 文字（最后 650ms 改为清醒姿势）；`Test-IdleChatTargetSpeaking` 让目标鲸鱼在回话句时切换 `StateVisuals.chat_respond`（anim=`cooldown_play`，无气泡），`Start-IdleNextDecision` 的 `$busyTargets` 保证同一目标只接待一个访客，聊天气泡按座位序号向上错开 118px。
- **v0.4.0 素材扩充接入（Gemini v2.2.0 + 节日背景 v2.4）**：新增 `pet/whale_idle_extra_spritesheet.png`（160×160，4×4×40×40；`IdleExtraAnims`: wake_stretch/chat_talk/chat_listen/curious_look）、`pet/whale_seated_fidget_spritesheet.png`（160×120，4×3×40×40；`SeatedFidgetAnims`: seated_yawn_stretch/seated_sip_cup/seated_look_around，运行时并入 `WhaleFrames`/`Animations` 并复制 typing 的帽子偏移/逐帧 deltas）、`pet/effects_extra_spritesheet.png`（128×16，8 个 16×16 表情）与 `pet/office_ambient_extras.png`（64×16，水桶气泡 2 帧 + 浮尘 2 帧）。行为：`Update-IdleTrip` 增加 `wake`（`IdleWakeMs=800`，Render-IdleWhale 支持 `frameOverride` 播放一次性 wake_stretch 4 帧）与 `look`（到景观点后 `curious_look` 停留 700–1600ms）模式；聊天访客按当前台词说话者切 `chat_talk`/`chat_listen`，目标回话用 `chat_respond → seated_look_around`；`Update-Simulation` 在 `state=idle` 时按会话 ID 哈希的 24s 周期在 6–6.96s 触发 `idle_yawn`（seated_yawn_stretch）、16–16.96s 触发 `idle_sip`（seated_sip_cup）。`Update-IdleChatBubble` 在说话者旁画 16×16 反应贴纸（按脚本/台词映射 rage/sweat/question/ellipsis/heart，`ChatEmoteImgs`），`Hide-IdleChatBubble` 同步隐藏；`Update-AmbientLife` 每帧驱动 `AmbientBubbleImg`（饮水机处蓝泡，ZIndex 3）与 3 个 `AmbientDustImgs`（ZIndex 4，低透明度缓慢正弦漂移）。v2.4 节日背景 `office_bg_christmas_cutout.png`/`office_bg_lunar_new_year_cutout.png` 重新从 1344×756 原图的 (201,35)-(1141,723) alpha bbox 切出 940×688，树/盆栽移到左下角、饮水机右侧走道清空。`lib/assets` 现为 16 张哈希 PNG（4 张 v2.2 新增 + 两张节日背景替换为 v2.4 哈希）。测试 49 例（30 Node + 19 pet）。
- **v0.4.1 帽子与离场修复**：`IdleHatOffsets`/`IdleHatFrameDeltas` 为 7 个闲置动画提供逐帧帽子偏移（以亮蓝头部 bbox 测量；walk_idle `(0,14)`、drink_water `(4,14)`、nap_lounge `(0,30)`（v0.4.2 从 18 下移贴合横躺头部）、wake_stretch `(0,27)`（v0.4.2 从 18 下移）、chat_talk/chat_listen `(0,14)`、curious_look `(-4,14)`，每帧 4 组 deltas）；`Render-IdleWhale` 不再折叠帽子，而是按 `Get-HatIndex(sessionId)` 显示并跟随翻转/走路 bob/各帧头部起伏；`Render-SneakOutAt` 用 `HatOffsets['sneak_out']` + deltas，并让帽子 Opacity 跟着 `$opacity` 渐隐；`Render-Seated`/`Render-Travel` 显示帽子时重置 Opacity=1。`Update-DoorAnimation` 检查 `$script:IdleTrips.Values` 中 mode='leave' 的剩余路程 ≤190px 时开门，离开后门关闭；`Update-IdleTrip` 的离场淡出改为剩余路程 ≤34px 才渐隐（替换旧的 80% 路程开始淡出），并把 `nowMs` 写入 budget spent / left office 日志便于调试。测试 50 例（30 Node + 20 pet）。
- **v0.4.3 聊天台词库扩充**：`IdleChatScripts` 由 3 组（12 句）扩至 13 组（58 句），每组 4 或 6 句，visitor/target 交替；每句新增 `emote` 字段（ellipsis / angry_vein / question / sweat_drop / heart / sparkle / exclaim / water_drop），`Update-IdleChatBubble` 直接读取 `$line.emote` 而不再用按 scriptIndex 硬编码的小表情表，支持 4/6 句变长对话；`Enter-IdleStay` 的 `stayUntil = chatLineCount * IdleChatLineMs` 与 `Test-IdleChatTargetSpeaking` 原本就按行数计算，6 句对话完整播放两轮来回。trip 新增 `lastChatScript=-1`，`Start-IdleNextDecision` 选到与上次相同的组时顺延到下一组，避免连续重复。测试 51 例（30 Node + 21 pet）。
- **v0.5.0 素材接入 + 装修模式（Gemini v3.1.0）**：7 张 1344×756 RGBA 底图（默认、圣诞、春节、万圣节、中秋、情人节、樱花春日）alpha bbox 同为 (201,35)–(1141,723)，统一裁成 940×688 的 `office_bg*_cutout.png`，底图不再内置地面摆件与饮水机。`ThemeFiles`/`ThemeLabels` 增加 `mid_autumn`、`valentine`、`sakura_spring`，主题菜单遍历 8 项（auto + 7 主题）；`Get-HolidayTheme` 增加 03/20–04/15 樱花、02/12–02/16 情人节（固定日期主题优先于春节窗口）、农历八月十二至十八中秋，其余沿用圣诞 12/18–12/27、万圣节 10/25–11/02、春节腊月廿八至正月十五。
  - **14 个由起司勾选/删减的格位**：办公室地砖是 106×52 原生像素的等距菱形，格心满足 `(872 + 53*(i+j), 531 + 26*(i-j))`。AI 连续三版（按距离筛→全铺→按颜色/遮挡自动筛）都不合她的空间预期，最后把办公室地面范围内全部 81 格编号画成总览图（`deliverables/whale-floor-picker/`）交给她亲手勾选。`PlacementSlots` 严格照抄她的红笔勾选（地图编号→格位下标）：`1→0 (660,271)`、`2→1 (607,297)`、`22→2 (342,427)`、`29→3 (289,453)`、`37→4 (236,479)`、`45→5 (1084,479)`、`46→6 (289,505)`、`54→7 (342,531)`、`61→8 (395,557)`、`67→9 (448,583)`、`72→10 (501,609)`、`76→11 (554,635)`、`79→12 (607,661)`、`81→13 (660,687)`。随后她指出 `#53 (1031,505)`（饮水机正前方）与饮水机容易打架，要求不可摆放，已删除；之后把咖啡机默认放在 `#4 (554,323)` 时渲染出来整台机器浮空——放大底图核对确认 `#4` 的菱形落在墙裙/门框边缘而非可见地砖上，同时 `#1/#2` 也压在顶排桌子/墙裙上（需等 Gemini 拆桌子/墙裙图层后才有正确的遮挡），故 `#4` 也已从格表删除，咖啡机默认改到 `#22 (342,427)`（左墙边、圣诞树右侧可见地砖，渲染核对底座落地）。不得再用任何启发式覆盖她的选择。
  - **摆件（8 个，v3.1 等距重绘）**：`PropDefs`（有序字典）保存 `width/height/pivotX/pivotY/scale/defaultSlot`，设施另有 `interactX/interactY`、`drinkLabel`、`walkLabel`；水平枢轴恰好是宽度一半，用于镜像对称不挪格。v3.1 数值：饮水机 36×52、2.9×、枢轴 18,45、默认格 5（右墙角 `(1084,479)`）、交互偏移 -48,+16；咖啡机 42×52、3.0×、枢轴 21,45、默认格 2（地图 #22 `(342,427)`，左墙边、圣诞树右侧可见地砖；原 #4 在墙裙/门框边会浮空、#53 在饮水机正前方会打架，均已从格表删除）、交互偏移 -52,+16；节日摆件圣诞树 38×50、年橘 34×46、南瓜灯 34×34、月饼茶几 40×38、玫瑰 34×42、樱花盆景 38×46，默认格 3（左墙角 `(289,453)`），枢轴均为宽度一半。`PropOrder` 定义加载/命中/占格顺序，`ThemeHolidayProp` 把 6 个节日主题映射到各自摆件。
  - **装修模式**：`$script:DecorMode` 由右键菜单项 `DecorMenuItem`（`装修模式` ↔ `* 完成装修`）切换 `Set-DecorMode`。`Initialize-Props` 在画布上为每个格位建立一个 106×52 原生像素（26.5×13 DIP）的 `Polygon` 菱形（ZIndex=3，仅在装修模式显示），并加一条顶部提示条 `DecorHint`（“装修模式：拖到格子 · 点摆件翻转”，ZIndex=1900）。`Update-SlotVisuals` 绘制空位（青色半透明）、已占用（暗淡）与拖动目标（金色高亮）。普通模式下鼠标按在摆件上不捕获拖动、也不打开背后的鲸鱼会话；只有 `DecorMode` 为真时 `MouseMove` 才把摆件量移到最近空格 `Find-NearestFreeSlot`（跳过其它可见摆件占用的格）并把预览吸附到该格；`MouseLeftButtonUp` 写 `props.json` 并 `Sync-IdleDrinkTrips`；未移动的单击则翻转该摆件的 `flip`（`RenderTransformOrigin=(0.5,0.5)` + `ScaleTransform(-1,1)`，镜像不改落点）。同屏可见的 2 个设施 + 当前主题节日摆件同格冲突时由 `Resolve-PropCollisions` 把后到的节日摆件顺延到最近空格。
  - **持久化与迁移**：`props.json` 每项存 `{"slot":N,"flip":bool,"x":..,"y":..}`。加载时若带 `x/y` 就优先按坐标 `Find-NearestSlot`（48 原生像素内才采纳），这样以后再次改格位列表也不会把旧存档按旧 `slot` 下标错认到别的格子；旧版 v3.0 自由坐标离当前任何格位都远则回退 `defaultSlot`；只有 `slot` 没有 `x/y` 的旧开发存档按索引读取。`Reset-PropPositions`（右键「摆件归位」）恢复默认格位、`flip=false` 并让在外喝水的鲸鱼重新寻路。
  - **动态接水/喝咖啡**：`Get-StandPoint` 返回 `facility.pos + interact_offset_native`（饮水机默认格 5 → `(1036,495)`、咖啡机默认格 2 → `(290,443)`）。`Get-IdleNearestNodeKey` 在 27 个网络节点里找离动态落点最近的安全网关，`Get-IdleDrinkRoute` 把「网络最短路到网关」与「网关到动态落点的一小段直线」拼成路线；`Start-IdleDrinkTrip` 用会话/趟数/步数哈希 `drink_facility` 决定先去饮水机（约 2/3）还是咖啡机（约 1/3），失败则换另一个。到达后仍进入 `stay` 播 `drink_water` 动画并显示对应标签（接水中／喝咖啡中），`trip.facilityId` 记录设施；设施换格/归位后 `Sync-IdleDrinkTrips` 让正在步行前往的鲸鱼按新落点重新生成路线、把已站定的 `stayAt` 与路线末点挪到新落点。饮水机处环境气泡 `Update-AmbientLife` 改为跟随 `PropState['water_cooler']`（默认 +10,-80）。镜像仅改外观，不改交互偏移。
  - **主题显隐**：`Update-PropVisual` 与 `Resolve-PropCollisions` 用 `def.theme -eq $script:ThemeName` 判定节日摆件可见性（修复了早前拿摆件 id 去比主题 key 导致节日摆件始终不显示的 bug）；6 个节日主题各只显示自己的摆件，设施两件常驻。
  - **帽子**：`hats_spritesheet.png` 440×40 共 11 帧（`santa, lunar_cap, witch, crown, propeller, hard_hat, chef, sprout, rabbit_ears, heart_band, sakura_pin`），`HatFrames` 裁 11 帧；`HatNames` 末尾保留 `none` 共 12 种造型，`Get-HatIndex` 改为 `% 12`。`lib/assets/` 同步为 27 张内容哈希 PNG（7 张 1344×756 源底图 + 12 张非道具原素材 + 8 张 v3.1 等距道具原图），旧 4 张背景、320×40 帽子表与 v3.0 平面道具哈希已移除。测试 53 例（31 Node + 22 pet）。
- `lib/assets/` 同步到 v2.1.0 的 12 张 PNG（新增 `whale_idle_spritesheet`，`sub_whale_spritesheet` 新哈希 `a18b709cc047`）。- **v0.1.9 菜单与托盘图标**：`pet/menu-template.xaml` 提供无图标列的紧凑 `MenuItem` ControlTemplate（含 `PART_Popup` 子菜单、HasItems 箭头、IsHighlighted 高亮）；脚本用 XamlReader.Parse 加载并赋给 `主题` 父项、5 个主题子项、`回到右下角`、`收起桌宠（托盘）`，移除 Aero2 默认模板保留的左侧图标列空白。`pet/whale-tray.ico` 改为从 `icon.png` 的 alpha 包围盒 (28,48)-(96,100) 裁切后按 92% 宽度居中放大，重新生成 16/20/24/32/40/48/64 多尺寸 ICO。
测试扩充至 **51 个**：`tests/run.test.mjs` 30 个 + `tests/pet-tests.ps1` 21 个（新增 4 种闲置性格哈希、抢占优先级、`+N` 角标渲染、子代理 `done → exit_run` 时序、像素字体/许可与安全路线文件、单星主题菜单/平铺菜单模板/托盘入口/最短返程网络/四性格加权随机与聊天台词/体力口渴驱动/阴影与表情/回话姿态等）。

## v2.0.0 新增：节日主题、帽子与小跟班

- **4 套办公室背景**（全部 1344×756 RGBA 透明，alpha 包围盒同为 (201,35)–(1141,723)，坐标零偏移）：默认 `office_bg.png`、圣诞 `office_bg_christmas.png`（彩灯、花环、雪天、圣诞树）、春节 `office_bg_lunar_new_year.png`（红灯笼、福字、金桔树）、万圣节 `office_bg_halloween.png`（紫橙灯串、蛛网、蝙蝠、南瓜灯）。桌宠按 alpha 包围盒分别裁成 940×688 的 `*_cutout.png`，启动时按日期自动选择：圣诞 12/18–12/27、万圣节 10/25–11/02、春节按中国农历腊月廿八至正月十五（`ChineseLunisolarCalendar`），其余默认。右键 → **主题** 可手动切换并写入 `%LOCALAPPDATA%\dsh-whale-pet\theme.txt`；选“自动（按节日）”恢复日期规则。窗口轮廓与坐标四套完全一致，所以切换主题不需要重建窗口形状。
- **会话专属帽子** `hats_spritesheet.png`（320×40，8 个 40×40 帧，4.2×，枢轴 (20,32)）：索引顺序 `santa, lunar_cap, witch, crown, propeller, hard_hat, chef, sprout`，另加第 9 种 `none`（素颜，不绘制帽子）。`hatIndex = SHA1(sessionId)` 首个 uint32 `% 9`；0–7 对应上述 8 顶帽子，8 为 `none`，同一会话永远同一造型；帽子在第 0/5 行跑动时也按 `per_animation_head_offset_native`（enter 0,14 / sneak_out 0,18）对齐头部，落座/等审批/摸鱼/玩一会儿按 `typing (4,-2)`、`waiting_approval/slacking/cooldown_play (0,2)` 偏移绘制在鲸鱼帧之后。**逐帧跟头**：从 `whale_spritesheet.png` 每帧亮蓝头部区域量得相对第 0 帧的偏移（精灵像素，乘 4.2 换算为原生坐标），加到上述基础偏移上：`typing` 第 2 帧右移 0.5、下移 1；`waiting_approval` 第 1 帧上移 1；`slacking` 按 0,-1,-1,0,+1,0 左右摇摆并带 1 像素上下起伏；`cooldown_play` 第 1/3 帧上移 1；`enter_run` 为 (0,0),(1,-2),(2,0),(1,3)；`sneak_out` 为 (0,0),(-1,0),(0,1),(1,0)。鲸鱼向左走被水平翻转时，帽子的基础偏移和逐帧横向偏移一起取反并翻转图帧，继续贴在头上。
- **子代理小鲸鱼** `sub_whale_spritesheet.png`（112×48，28×24 帧 ×3.4×，枢轴 (14,18)）：每个父会话最多带 4 只，围在父工位地板的 4 个偏移点（v0.1.2 收紧到父桌脚边）：(-56,20)、(54,18)、(-38,44)、(40,42)。`typing` 用第 0 行 4 帧 8fps（敲发光小笔记本）；`waiting_approval` 用第 1 行第 2–3 列 2 帧 4fps（举红色 `!`）；`done`（第 1 行第 0–1 列打盹）不再是活动状态。**v0.1.3 起子代理完工即跑走**：`client.js` 不再把 `completionUnread` 子代理发布为 `done`，Host 白名单也只接收 `typing` / `waiting_approval`；桌宠为每个工位维护 4 个按子代理 id 固定的槽位，某个 id 从列表消失后，该槽位保留 900ms 退场动画：复用第 0 行跑步帧（12fps）沿抛物线朝办公室门口入口 (470,372) 加速小跑，65% 后开始淡出，900ms 后隐藏并清槽。新来的子代理只会填进空槽，不会导致已有小鲸鱼换位；同一 id 恢复运行可取消退场。若状态中意外收到旧的 `done`，也按“已完工”处理触发退场，绝不停在原地打盹。
- **子代理数据来源**：Web 半遍历 DSH 会话列表中的 `origin === 'subagent'` 条目（`parentId` 指向父会话；`sessionStatus` 的 `running` / `pendingInteraction` / `completionUnread` 决定状态为 `typing` / `waiting_approval` / `done`），同一父会话按更新时间排序取前 4 只随父会话发布；Host 清洗后写入状态文件。父鲸鱼出现或逗留时小鲸鱼在工位旁，父鲸鱼移动/离席或小鲸鱼空闲时收起。

## 玻璃大门动画

v1.3.0 新增 `door_anim.png`（720×320，3 帧 240×320 横排，8fps）。**2026-12-30 重制**：v1.3 的蓝色走廊板是按旧 `office_bg.png` 的门框画的，换用 v3.4 `room_empty_*.png` 空房底图后门框位置/尺寸都变了，开门时走廊板会错位成一块浮在门上的蓝板；已用 `tools/make_door_anim.py` 按 v3.4 新门框重新生成三帧（底板 `room_empty_base.png` 上门洞平行四边形：x 420→498，上沿 `y=187.7-0.525(x-440)`，下沿 `y=351-0.525(x-440)`），三帧语义与绘制位置 `(360,150)` 不变、7 套主题底图通用：

- **Frame 0 `closed`**：全透明，显示 `room_empty_*.png` 里原本画着的静态双开玻璃门。
- **Frame 1 `half_open`**：右侧门扇向左滑到一半，门洞右半（原生 x 459→498）露出蓝色走廊并在地面投下柔和光。
- **Frame 2 `full_open`**：门完全滑开，整个门洞（原生 x 420→498）露出走廊/门洞（底部带 14px 门槛条），并在地砖上洒下一道更亮的斜向光楔（复用 v1.3 走廊光层平移对齐到新门底）。

绘制位置与 README v1.3.0 一致：原生 top-left `(360,150)`，尺寸 `240×320`（显示为 60×80 DIP），层级在背景之上、显示器覆盖层/空椅/鲸鱼/气泡之下。运行时由桌宠脚本的 `Update-DoorAnimation` 驱动：

- 只要有任何工位处于 `in`（`enter_run` 赶来）或 `out`（`sneak_out` 溜走），门立刻显示 `half_open`；经过 1/8 秒（8fps 一帧）变成 `full_open` 并保持打开，直到所有在途鲸鱼都进门/出门。
- **赶来的鲸鱼要等门完全打开才出现**：处于 `in` 的工位在 `full_open` 之前只显示空椅子和正在打开的门，不会提前露出鲸鱼，也不会从半开的门里钻进来。门全开后鲸鱼才从门洞起步；离开的鲸鱼从工位出发时门就开始打开，等它走到门口时门早已全开。
- 没有在途鲸鱼后，门先回到 `half_open`，再过 1/8 秒回到 `closed`（透明，露出背景里的关闭大门）。
- 连续多只鲸鱼进出时门保持打开，不会中途夹到鲸鱼。其他状态（敲键盘、等审批、摸鱼、玩一会儿）门都保持关闭。

## 状态与动作

v1.3.0 鲸鱼表为 240×240（6 列 × 6 行，40×40 帧），`native_render_scale = 4.2`，枢轴 (20,32)（显示 42 DIP）；第 1–4 行鲸鱼帧**包含旋转椅**，第 0/5 行（进出跑动）是**不带椅子的纯鲸鱼**。`empty_chair.png` 为 40×40、同样 4.2× 与枢轴 (20,32)。

| 会话状态 | 鲸鱼动画（含椅子） | 屏幕与气泡 |
| --- | --- | --- |
| 正在运行 | `typing`：坐进朝桌的旋转椅里敲键盘，椅背遮住下背与尾巴 | `typing_cyan`：滚动代码行，2 帧 4fps |
| 等你审批 / 回答 / 处理 | `waiting_approval`：旋转椅转向观众、举着小手 | 红色感叹号气泡 + `waiting_amber` 脉冲琥珀卡片，2 帧 3fps |
| 已完工、你还没看 | `slacking`：鲸鱼和椅子一起左右摇摆，戴实心墨镜、端白咖啡杯 | 青色 `z` 气泡 + `slacking_snake` 复古贪吃蛇（追红苹果），4 帧 4fps |
| 已结束但出错、你还没看 | `waiting_approval` | 红色感叹号气泡 + 未读红点 + `waiting_amber` 覆盖层 |
| 看完了，正在“玩一会儿” | `cooldown_play`：椅子轻轻转动，鲸鱼眨眼 | 飘着蓝色音符 |
| 从门口赶来 | `enter_run`：不带椅子的鲸鱼沿通道路径从门口跑向空工位（240 像素/秒）；大门滑开 | —（门动画 + 工位上的空椅子留在原处） |
| 看完后溜走 | `sneak_out`：不带椅子的鲸鱼沿原路反向慢慢溜回门口（100 像素/秒）；大门滑开 | —（空椅子留在工位） |
| 空位 | `empty_chair.png` 单独绘制在工位上 | 待机深色显示器 |

- 绘制顺序：主题背景 `*_cutout.png` → `door_anim` 当前帧 → 活跃工位的显示器覆盖层（中心 `monitor_center`，80×90×1×）→ 每个工位的空椅子（仅当该工位为空或鲸鱼正在移动时）与鲸鱼帧 → 帽子 → 工位地板上的子代理小鲸鱼 → 头顶特效图标。落座后鲸鱼帧自带椅子，独立空椅子隐藏，不会出现两把椅子；帽子与子代理图片均不参与鼠标命中和提示。
- 鲸鱼层级按 Y 坐标排序，保证前后排遮挡自然；门在屏幕覆盖层/鲸鱼之下；特效图标保持顶层。特效按 3.5×（16×16 图标显示约 14 DIP），偏移取 v1.3.0 配置：`alert_bubble (0,-110)`、`unread_dot (44,-92)`、`slack_bubble (26,-104)`、`music_note (26,-104)`，带轻微上下漂浮。
- 帧率/帧数取自 v1.3.0 `config.json`：`enter_run` 10fps/4 帧、`typing` 8fps/4 帧、`waiting_approval` 4fps/4 帧、`slacking` 4fps/6 帧、`cooldown_play` 5fps/4 帧、`sneak_out` 6fps/4 帧；屏幕覆盖层 `typing_cyan` 4fps/2 帧、`waiting_amber` 3fps/2 帧、`slacking_snake` 4fps/4 帧；门 8fps。
- 座位/显示器/通道路径沿用 v1.2/v1.3 配置（座位 0 为 665,356，显示器中心 736,236；座位 5 为 669,630）。v1.3 的 `door_anim.png` 是右侧门扇向左滑到左扇后面的单扇开合，`full_open` 的门洞中心在原生 x≈470；配置里的 `entrance_point` 是 455,360，略靠双门中缝，所以桌宠把各条 `path_from_door` 的起终点从 455 校正到 **470,360**，让鲸鱼正对滑开的门洞出入。

## 进出与冷却

- 新会话开始干活时，门先半开→全开（约 1/8 秒），随后小鲸鱼才从打开的玻璃门洞（470,360）沿对应工位的 `path_from_door` 以纯鲸鱼帧跑进来（“赶来中”）。
- **稳定工位偏好**：对会话 id 的 SHA-1 摘要取前 4 字节模 6，作为该会话的首选工位；首选被别的鲸鱼占着就按 0→5 循环顺序探测下一个空位，不占别人的座。六席坐满时，让“玩一会儿”里最久的那只提前离开，新来的或跑回来的鲸鱼再坐进空出的位子；全部在干活就等在门口。因此同一会话即使已经溜走，下次开工仍会优先回到同一个工位，被占时自动换别的空位，不会总挤在第一排第一个座位。
- 看完一个会话、它变成空闲后，鲸鱼先留在工位上玩 20 秒（`post_read_cooldown_seconds`）。倒计时在聊天输入框获得焦点时暂停，失焦后继续；满 20 秒才沿原路反向溜回大门（门打开、溜出去后合上）。期间有新任务直接回到“干活中”。
- 页面刷新或桌宠重开后，已经在运行的会话直接就座（不带进场动画）；空闲会话不占工位；子代理、空白、已归档会话不显示。只迭代 Web 半只读取 DSH 会话数据，不写会话记录。

## 交互

- **点鲸鱼**：请求桥接 `/open?id=...` → Web 半调用 `uiWorkspace.openSession` 打开该会话；桌宠随后尝试恢复并把 DSH 主窗口带到前台。若 DSH 未打开，只记录日志，不报错。
- **拖动与装修**：普通模式下按住摆件不会移动它（也不会误触背后的鲸鱼会话），按住办公室轮廓其它位置拖动（阈值约 4 物理像素）移动整个桌宠窗口，松手保存到 `%LOCALAPPDATA%\dsh-whale-pet\position.json`。右键「装修模式」进入后，地面显示 14 个等距地板格（占用格暗淡、拖动目标格金色高亮），按住摆件移动超过 2 原生像素即按锚点吸附到最近的空闲格，松手保存 `slot` 到 `props.json`；不移动的单击切换该摆件的 `flip` 左右镜像。右键「完成装修」退出并收起格子；右键「摆件归位」恢复默认格位并取消镜像。
- 鲸鱼在进出路径上按行进方向自动左右翻面：向左走时水平翻转精灵，不再出现倒着走的画面（只翻纯鲸鱼帧，已落座带椅子的帧不翻）。
- **悬停**：主鲸鱼有 WPF 工具提示“状态 · 会话标题”，同时鼠标光标变成手型指针（`Cursors.Hand`，表示可点击打开会话）；移到空白/无会话处恢复普通指针。帽子、小鲸鱼和特效图标都不拦截鼠标，不改变命中区域。
- **右键**菜单：`主题` 子菜单（自动（按节日）／默认／圣诞／春节／万圣节／中秋／情人节／樱花春日，当前项带单星号 `* `）、`装修模式／* 完成装修`、`摆件归位`、`回到右下角`、`收起桌宠（托盘）`、`退出桌宠（彻底）`。
- 透明区域由分层窗口的逐像素 alpha（alpha=0 像素）直接穿透，不会挡住后面的窗口；点击鲸鱼以外的办公室内部只会开始拖动，不会触发打开。

## 说明与限制

- “完工待看 / 玩一会儿 / 溜走”依赖 DSH 自带的未读完成状态；Host 重启会清零。
- 实时会话状态由 DSH 的 Web 渲染进程发布；如果 DSH 把窗口完全关闭到不再渲染页面，桌宠会保留最后一次状态（窗口仍在桌面）；重新打开 DSH 页面后自动恢复同步。Host 进程退出时桌宠随之退出。
- 状态文件与桥接日志位于系统临时目录（`dsh-whale-pet-*.json`、`dsh-whale-pet-host.log`）；桌宠日志同一个 host 文件。临时文件随插件卸载/退出清理。
- 门动画只在有鲸鱼 `in`/`out` 时播放；`door_anim.png` 的 Frame 0 是透明的，关闭状态实际显示的是 `office_bg.png` 里原本画着的玻璃门。
- 节日主题自动切换只在启动时解析一次日期；手动主题选择跨启动保留。摆件只能在 14 个预设地板格内移动（不可放桌面/墙面），格位按当前底图手工量取，换更大办公室需重新量格；接水/送咖啡路线最后一段是「最近安全网络节点 → 动态落点」直线，设施放在靠墙的第 12/11 格等远端时最后一段不保证严格绕开桌角。子代理小鲸鱼只显示运行中或等待审批的子代理；子代理完工后 900ms 内跑向门口并淡出，空闲/被丢弃的也收起；父会话不在前排 6 席之一时，其子代理也不单独显示。测试：`tests/run.test.mjs`（31 例）与 `tests/pet-tests.ps1`（22 例，含 v3.0 七个主题日期规则、8 个摆件定义与动态落点/边界夹取、12 种帽子哈希、逐像素 alpha 检查、7 个活跃会话的抢占规则、4 种闲置性格、单星主题菜单/平铺菜单模板/托盘入口/最短返程网络/四性格加权随机与聊天台词/体力口渴驱动/阴影与表情/回话姿态/扩充动作与环境微动/闲置帽子与离场开门修复/13 组聊天台词库、`+N` 角标与固定时钟的 WPF 渲染回归），共 53 例。
- 仅支持 Windows（WPF + PowerShell 5.1）；系统开启减少动效时桌宠目前不额外降级动画（WPF 帧动画仍运行）。
- `pet/desktop-pet.ps1` 必须以 UTF-8 BOM 保存，供 Windows PowerShell 5.1 正确解析中文。
