# dsh-whale-office 桌宠 Go 迁移：仿真 / 状态规格

> 基准：`pet/desktop-pet-modular.ps1`（PowerShell 5.1 + WPF）**HEAD `bee4e53` 的 4501 行版本**。本文所有行号均指该版本；文中路径相对插件根 `plugins/dsh-whale-office/`。
> 注意：本文写作时工作树正被并行修改（已 +105/-3 行，内容涉及工位拖动 P0-2/P0-3），本文行号仍以 HEAD 为准；工作树增量见 §10。
> 同目录 `tests/pet-tests.ps1` 解析的是旧单文件 `pet/desktop-pet.ps1`（第 51 行 `$petc`），对模块版的直接覆盖有限；其可复用的行为断言见 §9。

---

## 0. 总体数据流与坐标约定

- 宿主 `index.js` 在 `%TEMP%\dsh-whale-pet-<pid>-<uuid8>.json` 写状态文件，拉起 PowerShell 桌宠；桌宠每 40 ms 轮询该文件并推进仿真，绘制 259.75×189 DIP 的无边框透明置顶窗口（WPF；Go 版改为 Win32 软件合成）。
- 原生场景坐标：裁剪源 `CropX=152, CropY=0, CropW=1039, CropH=756`，缩放 `S=0.25`。原生点 `(x,y)` → 窗口 DIP `((x-152)*0.25, y*0.25)`。
- 鲸鱼精灵：`WhaleScale=4.4`，枢轴 `PivotX=20, PivotY=32`（源精灵像素）；鲸鱼左上角 DIP `((x - 20*4.4 - 152)*0.25, (y - 32*4.4 - 0)*0.25)`，即 `((x-240)*0.25, (y-140.8)*0.25)`。`z = round(y)`（地面锚点的 y）。
- 影子椭圆默认 24×5.5、透明渐变；子鲸鱼 `SubScale=3.4`、`SubPivotX=14, SubPivotY=18`；特效 `EffectSize=16, EffectScale=3.5`，半宽 `16*3.5/2=28`。
- 仿真与渲染共享的唯一时钟：`$script:Watch`（Stopwatch，启动于 3321）+ `$script:ClockOffsetMs`（初始 0，从未被修改），见 `Get-PetNowMs` 859-861；`Update-Simulation -NowOverride` 可绕过（2569-2570）。

---

## 1. 命令行、State 文件与读取语义

### 1.1 命令行参数（1-15；由 `index.js:242-251` 传入）

| 参数 | 类型 | 必填 | 默认 | 含义 |
|---|---|---|---|---|
| `-StateFile` | string | 是 | — | 宿主状态 JSON 路径；缺失时 `Read-StateFile` 直接返回（3128） |
| `-BridgeUrl` | string | 是 | — | 桥地址（去除末尾 `/`，27）；点击在座鲸鱼时 GET `<BridgeUrl>/open?id=<urlenc>`，3 s 超时（1471-1478） |
| `-InstanceId` | string | 是 | — | 与状态文件 `instanceId` 比对，不一致则退出（3137-3141） |
| `-HostPid` | int | 是 | — | 每 1000 ms 检查该进程是否存活，不在则 `Close-Pet`（2689-2692） |
| `-AssetsDir` | string | 是 | — | 资源目录 `pet/` |
| `-LogFile` | string | 否 | `%TEMP%\dsh-whale-pet.log` | 追加日志（18、20-24） |
| `-DebugRenderPath` | string | 否 | `''` | 非空则进入一次性离屏渲染模式并 `exit 0`（4378-4435） |
| `-DebugTravel` | switch | 否 | false | 调试渲染：预置 `Hydrated=true`（座位直接按 `in` 进屋），并在第一帧后重跑门+仿真（4382、4385-4388） |
| `-DebugNowMs` | double | 否 | -1 | 调试时钟；≥0 时作为第一次 `Update-Simulation` 的 `NowOverride`（4383-4384） |
| `-DebugLeaveAtMs` | double | 否 | -1 | 调试：清空所有 `subagents`，模拟子鲸鱼离场；见 4389-4406 |
| `-DebugIdleAfterMs` | double | 否 | -1 | 调试：除 `-DebugIdleWorkingIds` 外全部置 `idle`，以 200 ms 步进推进该时长（4407-4422） |
| `-DebugIdleWorkingIds` | string | 否 | `''` | 逗号分隔的保持 `running` 的 session id（4412） |
| `-DebugDecorMode` | switch | 否 | false | 渲染前 `Set-DecorMode $true`（4423） |

运行方式：`DispatcherTimer` 40 ms（4363-4376），每 tick 顺序 `Read-StateFile` → `Update-Simulation`；异常最多每 5 s 记一次日志。

- `index.js` 桥：端口 39527..39540（14 个，30、270-280）；`/state` POST 会 `sanitizeSessions` 后立即写状态文件（174-180）；`/state` GET 返回内存 `latest`；`/health`；`/open` 广播 SSE `whale-open`；`/events`；宿主退出时删除状态文件（319）。
- 调试模式完整流程（4378-4435）：`Read-StateFile` → `LastTickMs=Watch.Elapsed` → `DebugTravel` 时 `Hydrated=true` → `Update-Simulation(debugNow)` →（Travel）`Update-DoorAnimation(Watch+250)` + `Update-Simulation()` →（LeaveAt≥0）清空所有 sessions 的 `subagents`，再 `Update-Simulation(debugNow)`；若 LeaveAt>0：先推进 `min(LeaveAt, SubDoneMs)`（1500）再推进剩余；最后 `Update-Simulation(debugNow+LeaveAt+200)`（让门关完）→（IdleAfter≥0）覆写状态并 `Update-Simulation(debugNow)`，然后 `ceil(DebugIdleAfterMs/200)` 次、每次 +200 ms → 渲染 `RenderTargetBitmap(1039,756,384,384,Pbgra32)` 到 PNG，退出码 0。

### 1.2 状态文件 schema

宿主写入（`index.js:112-138、167-185`）：

```json
{
  "instanceId": "<uuid>",
  "hostPid": 12345,
  "bridgePort": 39527,
  "sessions": [
    { "id": "字符串 1..200", "title": "≤240 字符", "state": "running|approval|question|waiting|done|failed|idle",
      "updatedAt": 1730000000000,
      "subagents": [ { "id": "字符串 1..200", "state": "typing|waiting_approval" } ] }
  ],
  "inputFocused": false,
  "updatedAt": 1730000000000
}
```

宿主侧 `sanitizeSessions`（44-69）：
- 非数组 → `[]`；最多 100 个 session，按原顺序。
- 跳过非对象、`id` 非 string/空/>200 的项；`state` 不在 `KNOWN_STATES`（31 行）→ `idle`；`title` 非 string → `''`，否则截断 240；`updatedAt` 非有限 number → 0。
- `subagents` 为数组时最多取 4 个合法项：`id` string 1..200 且 `state ∈ {typing, waiting_approval}`（32 行 `KNOWN_SUB_STATES`），其余丢弃；为空则整个 `subagents` 字段省略。
- `inputFocused` 仅 `=== true` 才算 true（176）。
- `updatedAt` 顶层为 `Date.now()`；桌宠不使用它。

桌宠侧 `Read-StateFile`（3126-3170）的容错：
- 文件必须可打开并 `ConvertFrom-Json` 成功；解析异常仅记日志（3167-3169），`LastStateSig` **不更新**，下一 tick 重试；解析结果为假值直接 return（3136）。
- `payload.instanceId` 为真且 `!= InstanceId` → 记日志并 `Close-Pet`（旧实例退出；3137-3141）。
- `sessions` 缺失/假 → 空数组；每项取 `id/title/state` 强转 string，`updatedAt` 强转 double（缺失→0），`subagents`：仅保留 `sub` 为真且 `sub.id` 为真的项，取 `id/state` 为 string（3145-3159）。重复 id 不去重（map 后者覆盖，`sessions` 列表仍含重复）。桌宠不校验 state 枚举。
- `ActiveIds` = `sessions` 中 `state != 'idle'` 的 id，保持文件顺序（3162-3164）。即 `done`、`failed` 也算 active，需要占座（slacking）。
- `InputFocused = [bool]$payload.inputFocused`（3165）。
- 成功后更新 `Sessions`、`SessionById`、`ActiveIds`、`InputFocused`、`StateLoaded=true`、`LastStateSig=sig`（3142-3166）。

### 1.3 读取时机、缓存与变化检测

- 轮询：每 40 ms tick 进入 `Read-StateFile`。
- 变化签名 `"<LastWriteTimeUtc.Ticks>:<Length>"`（3129-3131）。相同直接返回（不解析）；**仅成功解析并实例匹配后**才写 `LastStateSig`（3142）。
- 读取用 `FileShare.ReadWrite | Delete`（3132）；宿主 Windows 侧原地覆写而非原子 rename（`index.js:124-134`），故可能读到半截 → 解析失败 → 下 tick 重试（签名未提交）。风险：同长度且同一文件时间戳粒度内的两次写入会漏检；Go 版建议「mtime(ns)+size 快速跳过，命中变化再读内容并比对内容哈希」，或宿主改写版本号/原子替换。
- 无其它缓存/节流；`StateLoaded` 一旦置真不再清除。`Read-StateFile` 也可由调试分支在 timer 启动前显式调用一次（4380）。
- `Hydrated` 不是文件字段：它表示「已完成首次 `Update-Simulation`」；在此之前 `Read-StateFile` 可能已读，但仿真不跑（2571）。首次 tick 新建座位直接落 `at`（见 §2.4）。

### 1.4 主题、工位、摆件持久化（启动期）

- 主题菜单 `auto + default/christmas/lunar_new_year/halloween/mid_autumn/valentine/sakura_spring`（45-56、4062）；`theme.txt` 位于 `%LOCALAPPDATA%\dsh-whale-pet\theme.txt`，`Trim()` 后仅接受 `auto` 或 `ThemeFiles` 键，否则保持 `auto`（3393-3399）。
- 工位存档 `%LOCALAPPDATA%\dsh-whale-pet\workstations_v1.json`：`{"s0":{"deskX":..,"deskY":..},…,"s5":{…}}`（607-633、3900-3911）；摆件存档同目录 `furniture_v2.json`（1100-1111、1188-1259）。

---

## 2. 工位、座位、帽子与会话分配

### 2.1 主题选择（432-456、802-858）

`Get-HolidayTheme([datetime] date)`（432-450），按**本地日期**、严格按以下顺序返回：

1. 圣诞 `christmas`：12 月 18–27 日（含）。
2. 万圣 `halloween`：10 月 25–31 日，或 11 月 1–2 日。
3. 樱花 `sakura_spring`：3 月 20–31 日，或 4 月 1–15 日。
4. 情人节 `valentine`：2 月 12–16 日（固定太阳历窗口优先于农历，会覆盖与其重叠的春节）。
5. 农历（`System.Globalization.ChineseLunisolarCalendar`，异常则跳过 448）：
   - `lunarYear=GetYear(date)`，`lunarMonth=GetMonth(date)`，`leapMonth=GetLeapMonth(lunarYear)`；若 `leapMonth>0 && lunarMonth>=leapMonth` 则 `lunarMonth-=1`；`lunarDay=GetDayOfMonth(date)`。
   - 春节 `lunar_new_year`：`lunarMonth==12 && day>=28` 或 `lunarMonth==1 && day<=15`。
   - 中秋 `mid_autumn`：`lunarMonth==8 && 12<=day<=18`。
6. 其它 `default`。

`Resolve-ThemeChoice(choice)`（452-456）：`choice=='auto'` → `Get-HolidayTheme(Get-Date)`；否则若 `ThemeFiles.ContainsKey(choice)` 返回之；否则 `default`。

`ThemeFiles`（45-53）：`default→room_empty_base.png, christmas→room_empty_christmas.png, lunar_new_year→room_empty_lunar_new_year.png, halloween→room_empty_halloween.png, mid_autumn→room_empty_mid_autumn.png, valentine→room_empty_valentine.png, sakura_spring→room_empty_sakura_spring.png`。

`Set-PetThemeChoice(choice)`（813-849）：解析→加载对应背景图→更新 `ThemeChoice`（原始 choice，可为 auto）/`ThemeName`（解析后）/`BgPath`→刷新点击透明位图→`Resolve-PropCollisions`→`Update-PropVisuals`→`Update-SlotVisuals`→把原始 `choice` 原样写入 `theme.txt`→刷新菜单前缀。菜单选中标记为 `'* '` 或 `'  '`（802-811）。`auto` 不随午夜自动重算，仅启动或再次选 auto 时解析。

### 2.2 工位几何与默认值（515-535）

`Set-StationGeometry(i,dx,dy)`：`deskX=dx, deskY=dy, seatX=dx-62, seatY=dy-4, seatZ=seatY+30, monX=dx+12, monY=dy-121`。`Stations` 每项另有 `path/revPath/total/enterMs/exitMs/footprintSlots/deskSlot/seatSlot/defaultDeskX/defaultDeskY`。

| i | deskX,deskY | seatX,seatY | seatZ | monX,monY | 初始手绘 path（455,360 起） |
|---|---|---|---|---|---|
| 0 | 700,372 | 638,368 | 398 | 712,251 | (455,360),(560,405),(590,395),(638,368) |
| 1 | 825,434 | 763,430 | 460 | 837,313 | (455,360),(560,430),(720,450),(763,430) |
| 2 | 950,497 | 888,493 | 523 | 962,376 | (455,360),(640,480),(860,510),(888,493) |
| 3 | 435,498 | 373,494 | 524 | 447,377 | (455,360),(385,445),(373,494) |
| 4 | 560,561 | 498,557 | 587 | 572,440 | (455,360),(385,445),(470,530),(498,557) |
| 5 | 685,623 | 623,619 | 649 | 697,502 | (455,360),(385,445),(520,590),(623,619) |

默认路径总长 / `enterMs=total/240*1000` / `exitMs=total/100*1000`：s0 200.9321 / 837.22 / 2009.32；s1 334.8631 / 1395.26 / 3348.63；s2 475.3035 / 1980.43 / 4753.03；s3 160.5616 / 669.01 / 1605.62；s4 269.2190 / 1121.75 / 2692.19；s5 415.2344 / 1730.14 / 4152.34。

- 载入存档时（607-633）：逐 s0..s5 读取；`dx/dy` 为 NaN 跳过；越界 `dx<284||dx>1080||dy<360||dy>684` 拒绝；`Get-StationFootprintSlots i dx dy 9` 为空拒绝；任一拒绝则置 `StationSaveDirty`，最终把当前（已接受项已应用）布局重写回文件。通过时 `Set-StationGeometry` 并把 path 设为 `[(455,360), (seatX-78, seatY-6), (seatX,seatY)]`（619）。
- `Set-StationPathFromDoor(i)`（537-541）：三点头发路径同上。`Update-StationLayout`（3914-3970）在拖动时用它并把 total/enterMs/exitMs/revPath 重算。
- 初始启动（635-647）：对每站计算 `total`（折线长度）、`revPath`（反转点列）、`enterMs/exitMs`。
- `HitBoxes[i]`（650-659、3936-3942）：`L=(seatX-64-152)*0.25, T=(seatY-118)*0.25, W=32, H=37.5`。

### 2.3 地板格（292-371）与 3×3 占位

- `PlacementSlots` 共 78 格（292-371），每格地面锚点 `(x,y)`；用于摆件/工位落点。
- `Get-NearestTileIndexRaw(x,y)`（543-554）：遍历 78 格取欧氏平方距离最小（严格 `<`，并列取索引小者）。
- `Get-StationFootprintSlots(i, deskX, deskY, minCount=1)`（561-581）：取最近格 `ci` 为基准中心，对 `ii,jj∈{-1,0,1}` 计算 `tx=base.x+55.5*(ii-jj), ty=base.y+27.75*(ii+jj)`，在 78 格中找 `|dx|<=1 && |dy|<=1` 的格，收集去重；若收集数 `< minCount` 返回空。拖动/存档要求 `minCount=9`（完整 3×3 可见 9 格）。
- `Update-DynamicOccupiedSlots`（585-602）：对 6 站以其 footprint（`minCount=1`；空则退化为最近 desk 格 + 最近 seat 格）写 `st.footprintSlots`、`st.deskSlot=tiles[0]`、`st.seatSlot=最近 seat 格`；所有站的格并集排序后成为 `$script:FixedOccupiedSlots`（动态，非旧硬编码）。
- 摆件 footprint（867-889）：默认只有锚点格；`mooncakes_table` 额外一格 `(dx=-55.5, dy=-27.75)`（翻转时 dx 取反）；任一格不在 78 格内 → 空（非法）。

### 2.4 会话 → 座位分配（`Reconcile-Seats` 702-784）

输入：`previous`（上一 tick 的 `Seats`，6 元素，可为 `$null`）、`activeIds`、`hydrated`（调用方传当前 `$script:Hydrated`）、`now`、`states`（id→state）。

1. **复制旧座位**（703-709）：对 i=0..5，`seats[i]` = 旧值的 `{id, phase, since}` 拷贝（旧值为空则 null）。注意只保留这三个字段。
2. **按 phase 局部更新**（710-730）：
   - 构建 `activeSet`（activeIds）。
   - `phase=='in'`：原样保留（即使该 id 已不 active）。
   - `phase=='at'`：若 id 不在 activeSet → `{id, phase:'linger', since: now}`；否则不变。
   - `phase=='linger'`：若 id 回到 activeSet → `{id, phase:'at'}`（丢弃 since）；否则不变。
   - `phase=='away'` / `'return'`：原样保留（注释明确：离岗/回程由仿真层处理）。
   - `phase=='out'`：原样保留（等待离场动画结束；允许在途的活跃 low-priority slacking 被第 7 个挤掉而其离场不取消）。
   - 其它未知 phase → 座位清空为 null。
3. `occupied` = 当前所有非空座位的 id 集合（含 in/linger/away/return/out）（731-732）。
4. **等待者检测**（733-734）：`waiting = ∃ id∈activeIds 且 id∉occupied`。
5. **无空位时的驱逐**（若 waiting 且 6 座全占；735-768）：按优先级找**第一个**可驱逐者 `evict`：
   - 优先级 1：`phase=='away'` 且其 id **不在** activeSet（在途离岗且已无工作）→ 第一个索引。
   - 优先级 2：所有 `phase=='linger'` 中 `since` 最小者（最早进入 linger）；无 linger 再往下。
   - 优先级 3：`phase=='at'` 且 `states[id]` 为 `'done'` 或 `'failed'` → 第一个索引。
   - `running`/`approval`/`question`/`waiting` 等活跃工作态不驱逐；`'in'`、`'return'`、`'out'` 不参与驱逐。
   - 命中则 `seats[evict] = {id, phase:'out'}`（不带 since）；本 tick 该 id 仍占 `occupied`，不会立即放给新人。
   - 无 evict → 不动作，等待者继续等。
6. **给等待者分配**（769-782）：按 `activeIds` 顺序，跳过已在 `occupied` 的 id；对每个未入座 id：
   - `preferred = SHA1_LE32(UTF8(id)) % 6`（`Get-PreferredSeat` 680-690）。
   - 从 `(preferred + step) % 6, step=0..5` 线性探测第一个空位（`seats[slot]==null`）；找不到（`free<0`）→ `break`（后续等待者也不再尝试）。
   - 新座位 `phase = hydrated ? 'in' : 'at'`；无 `since`。写入 `seats[free]` 并更新 `occupied`。
   - 关键：被驱逐成 `'out'` 的座位仍非空；只有该离场结束后（仿真层置 null）之后某 tick 才会把座位给等待者，且新人以 `'in'` 从门走入职。

**座位 index 即工位 index**：`Seats[i]` 绑定 `Stations[i]`；会话入座后桌面位置由座位号决定，不是由「工位号」独立字段。会话离开后若再回来，重新按哈希+空位分配（可换座）。

**Hydration**：`Seats` 初值 6 个 null（3312），`Hydrated=false`（3318）。首次成功 `Update-Simulation` 时 `wasHydratedBefore=false` → `Reconcile` 收到 `hydrated=false` → 所有新会话直接 `'at'`（无入场动画）；随后 `Hydrated=true`。此后新入座一律 `'in'`。

### 2.5 会话座位状态机与时间常量（仿真层，2568-2693）

时间常量：`CooldownMs=20000`（44）；tick 40 ms；每帧 `dt = clamp(now - LastTickMs, 0, 200)`（2572-2575），仅用于 linger 冷却扣减。

| 状态 | 含义 | 进入条件 | 计时/行为 | 退出条件 → 去向 |
|---|---|---|---|---|
| `in` | 从门走到工位入座 | `Reconcile` 分配且 `Hydrated=true`（779） | 须等 `DoorMode=='open'` 才开始计时（2618-2623）；`PhaseStarts["i\|id\|in"]` 首次=now；`progress=(now-start)/station.enterMs`；`Get-PointAlong(station.path)`，动画 `enter_run`，朝向 `Test-MovesLeft` | progress≥1 → `Seats[i]={id,phase:'at'}`（无 since），删除 PhaseStarts 键；同一 tick 继续按 `at` 渲染 seated |
| `at` | 在座 | 入座/lingering 回归/return 到座 | 按 state 选择 seated 动画；无计时 | id 仍 active → 保持；id 不再 active（含从 state 文件消失）→ `linger`（since=now） |
| `linger` | 空闲后的 20 s 冷却/“玩一会儿” | 上一 tick 为 `at` 且 id 不在 activeIds | 键 `"i\|id\|linger"`；首次未初始化则 `Cooldown[key]=20000`；每 tick 若 `!InputFocused && dt>0` 则 `remain -= dt`；期间 state 固定按 `'idle'` 渲染（`cooldown_play`+音乐符），tooltip 状态“玩一会儿” | ① id 重新 active → 回 `at`（Reconcile；**Cooldown 表中的旧值不会清除**，下次 linger 会沿用剩余量，属原实现 quirk）；② `remain<=0`：删 Cooldown 键与 PhaseStarts 键 → 尝试 `Start-IdleTrip`：成功则 `away`（内部置位），失败则兜底 `out`（置 `Seats[i]={id,out}`、`PhaseStarts["i\|id\|out"]=now`，并当场用 `sneak_out` 渲染在座位置） |
| `away` | 离岗游玩中（座位保留） | `Start-IdleTrip` 成功（2189） | 由 `IdleTrips[i]` 驱动，见 §5；id 仍 active 时下一 tick 自动召回 | ① id 回到 activeIds → `Start-IdleReturn` → `return`；② 会话从 `SessionById` 消失 → `Seats[i].phase='out'` + `Update-IdleLeave`（清 trip、`Seats[i]=null`、Hide-Seat）；③ 被驱逐（Reconcile 在 away 且 id 不 active 时置 out）→ 仿真层见 `out`+有 trip → `Update-IdleLeave` → 直接空出座位；④ `IdleTrips` 缺失 → 仅 `Hide-Seat`，座位仍保留原 phase（原实现死角）；⑤ trip 内部走完 leave 离场 → `Seats[i]=null` + Hide-Seat |
| `return` | 接到新工作走回工位 | `phase=='away' && id∈activeIds` 时 `Start-IdleReturn`（2604-2605、2194-2245） | trip.mode=`return`；`duration=max(150,total/170*1000)`；`Get-PointAlong`，`walk_idle` | progress≥1 → 删 `IdleTrips[i]`，`seat.phase='at'`；会话消失 → 同 away ②；被驱逐不会发生在 return（Reconcile 不动 return，等待满员时也不选它） |
| `out` | 离场（无 IdleTrip 时走回门）或待释放 | ① Reconcile 驱逐；② linger 超时且 idle trip 起不来；③ away/return 会话消失时 | 有 IdleTrips[i] → 立即 `Update-IdleLeave`（见下）；否则同 `in` 的行走判定，使用 `station.revPath`、`station.exitMs`、动画 `sneak_out`，`progress=(now-PhaseStarts["i\|id\|out"])/exitMs` | progress≥1 → `Seats[i]=null`、`Hide-Seat`、删 PhaseStarts；下一 tick 空位可分配；有 trip 的 out 在本次 tick 立刻清空 |

- `Hide-Seat(i)`（2695-2711）：隐藏聊天气泡/emote/影子/鲸鱼、清 tooltip、重置变换与 opacity、隐藏帽子、显示空椅、隐藏 overlay/bubble/dot、`IdleTrips.Remove(i)`、`Hide-Subwhales(i)`。
- 备注：`at` 座位上会话若已在 state 文件中消失，仍会先经 `at→linger`（因不在 activeSet），若无等待者不会被立刻驱逐；20 s 后可能开始 idle 游玩并以 `'s' + i` 为起点直到离场。Go 版建议按「会话消失」快速释放，但若要像素级复刻保留该行为。

### 2.6 第 7 个及以后：队列徽章（`Test-WorkingState` 2494-2496、`Update-QueueBadge` 2498-2524）

- 工作态集合 `{running, approval, question, waiting}`（不含 done/failed/idle）。
- 每个 tick 在 `Reconcile-Seats` 之后、座位渲染之前计算：
  - `seatedSet` = 所有非空座位的 id（任意 phase，含 out）。
  - `waitingWorking` = `ActiveIds` 中未在 `seatedSet` 且 `SessionById[id]` 存在且 `Test-WorkingState(state)` 的个数。
  - `show = waitingWorking>0`，且**必须** 6 个座位全非空、phase 全为 `'at'`、每个座位对应 session 存在且工作态；任一不满足 → 不显示。
  - 显示：文本 `"+{waitingWorking}"`，可见；否则 Collapsed。原生锚点 (606,275)（`QueueBadge` 左上，z=1500，黄底圆角、白边 1.5、MinWidth 26、字号 12、粗体；3743-3767）。
- 因此：6 人都在座且都在工作、第 7 个非空闲会话等待（或被 `in/out/linger/away/return` 占用导致非 at）时：只有六座全 at+working 才亮 `+N`；有座位处于 `at` 但 state=done/idle 等也不显示。第七个会话通过 §2.4 的驱逐获得座位后，从 `in` 到 `at` 期间徽章不显示 `+N`（因为它已被 occupied，不再计入 waitingWorking）。

### 2.7 帽子哈希（692-700、62-81）

- `Get-HatIndex(id) = SHA1_LE32(UTF8(id)) % 12`。11 帧 `hats_spritesheet.png`（440×40，每帧 40×40，索引 0..10），索引 11 对应 `none`（无帽，不显示）；代码以 `hatIdx < HatFrames.Count(11)` 判定。
- 名称顺序：`santa, lunar_cap, witch, crown, propeller, hard_hat, chef, sprout, rabbit_ears, heart_band, sakura_pin, none`。
- 站立/移动姿态帽子偏移 `(ox,oy)` 与每帧头部偏移（源像素，乘以 `WhaleScale=4.4` 加到地面锚点；翻转时 `ox` 取负）：
  - `enter_run` off(0,14) deltas[(0,0),(1,-2),(2,0),(1,3)]
  - `typing` off(4,-2) deltas[(0,0),(0,0),(0.5,1),(0,0)]
  - `waiting_approval` off(0,2) deltas[(0,0),(0,-1),(0,0),(0,0)]
  - `slacking` off(0,2) deltas[(0,0),(-1,0),(-1,-1),(0,-1),(1,0),(0,0)]
  - `cooldown_play` off(0,2) deltas[(0,0),(0,-1),(0,0),(0,-1)]
  - `sneak_out` off(0,18) deltas[(0,0),(-1,0),(0,1),(1,0)]
  - 坐姿扩展动画 `seated_yawn_stretch/seated_sip_cup/seated_look_around` 继承 `typing` 的 offset 与 deltas（3542-3543）。
- 离岗姿态帽子偏移/帧偏移见 §5.2。

---

## 3. 子鲸鱼生命周期（`Render-Subwhales` 2758-2897；仅在父鲸鱼 seated 时运行）

- 存储：每座位 4 槽，`slotKey = seatIndex*4 + j`（0..23）。`SubSlots` 为稀疏 map：slotKey → `{id, phase, state, startedAt, fromX, fromY, toX, toY, duration}`。基座固定点 `SubBaseX/Y[slotKey] = station.seatX/Y + SubFloorOffsets[j]`（3683-3710）：j=0 (-56,+20)、j=1 (+54,+18)、j=2 (-38,+44)、j=3 (+40,+42)；该数组在 `Update-StationLayout` 时随工位重算（3957-3969）。子鲸鱼图像 28×24 源、scale 3.4；枢轴 (14,18)；左上 DIP `((cx-14*3.4-152)*0.25, (cy-18*3.4)*0.25)`。
- 输入 `item.subagents`：按数组顺序取 `state ∈ {typing, waiting_approval}` 且 id 非空的项，按 id 首次出现去重，`desiredOrder`。**只有这两个状态由实时 payload 驱动**；`done/exit_run` 是本地过渡阶段。
- 每个 tick 对 j=0..3 顺序处理：
  1. 槽为空：从 `desiredOrder` 选第一个尚未 `present` 的 id；没有则隐藏图像/影子并清样式，继续。新槽：`phase='active', state=activeById[id], startedAt=now, from=0…`。若 `SubBootstrapTick` 为假（非首个仿真 tick）：`phase='enter'`，起点 `SubEntrance=(455,360)`，终点基座，`duration=max(120, dist/280*1000)`（`SubEnterSpeed=280`）。若为首个 tick：直接 `active` 在基座显示。
  2. 若 `slot.id` 仍在 active payload：`slot.state=activeById[id]`。若 `phase=='enter'` 且 `elapsed=now-startedAt < duration`：`p=clamp(elapsed/duration)`，线性插值 `from→to`；动画 `enter_run`（row0,col0,4帧,10 fps）；`opacity=1`；`toX<fromX` 时镜像（FlipX）；画在 `(x,y)`，影子 opacity 1.0。否则 `phase='active'`，画在基座，动画为 `slot.state`（`typing`: row1,col0,4帧,8 fps；`waiting_approval`: row2,col2,2帧,4 fps），不翻转，影子 1.0。continue。
  3. 若 `slot.id` 不在 active payload（子代理结束/被移除/state 变成其它）：
     - 若当前 `phase` 为 `active` 或 `enter`：`enter` 时先按当前 p 线性求当前位置写入 `from`；`active` 时 `from=基座`；然后 `phase='done'`，`startedAt=now`。
     - `phase=='done'`：若 `elapsed<SubDoneMs(1500)`：动画 `done`（row2,col0,2帧,2 fps），位置停在 `(fromX,fromY)`，影子 1.0；否则转入 `exit`：`phase='exit'`，`startedAt=now`，`to=SubEntrance=(455,360)`，`duration=max(150, dist(from,to)/180*1000)`（`SubExitSpeed=180`）。
     - `phase=='exit'`：若 `elapsed<duration`：`p=clamp(elapsed/duration)`；`eased=p*p`；`x=fromX+(toX-fromX)*eased`；`y=fromY+(toY-fromY)*eased - sin(p*π)*4`；动画 `exit_run`（row3,col0,4帧,8 fps）；`opacity = p<0.75 ? 1 : max(0,(1-p)/0.25)`；`toX<fromX` 镜像；图像画在 `(x,y)`；影子画在 `(x, y+sin(p*π)*4)`（即去跳跃项的地面位置），影子 opacity=图像 opacity；否则 `Clear-SubSlot`（隐藏图像、隐藏影子、重置 transform/opacity、位置复位基座、从 map 删除）。
  4. 其它情况 `Clear-SubSlot`。
- 帧索引：`floor((now + slotKey*37) / (1000/fps)) % frames`（`Set-SubFrame` 2735-2740）。`Clear-SubSlot`（2742-2750）。
- 生命周期总结：`enter_run(280px/s) → typing|waiting_approval → [payload 移除] → done(1500ms) → exit_run(180px/s, 渐隐最后25%) → 消失`。子代理状态在 payload 里变为 `done` 等非白名单值时被宿主 `index.js` 过滤掉，等价于移除。
- 父鲸鱼在 `in/out/linger with idle walk/away/return/stay/leave` 时调用 `Hide-Subwhales`（`Render-Travel` 2918、`Render-IdleWhale` 1767、`Hide-Seat` 2710）→ 直接清空 4 槽；父鲸鱼重新 seated 后，仍在 payload 的子代理会按新槽重新从门 `enter_run`（首个仿真 tick 除外）。子鲸鱼不占用父座位的 `PhaseStarts`/`IdleTrips`。

---

## 4. 父鲸鱼状态映射与座位渲染契约（`StateVisuals` 475-486、`StatusLabels` 495-506、`Render-Seated` 2964-3062）

- 帧动画表 `Animations`（458-467）：`enter_run` row0 4帧 10fps；`typing` row1 4帧 8fps；`waiting_approval` row2 4帧 4fps；`slacking` row3 6帧 4fps；`cooldown_play` row4 4帧 5fps；`sneak_out` row5 4帧 6fps。`whale_spritesheet.png` 240×240，每帧 40×40，行=row、列=帧（6 列）。
- 坐姿扩展表（123-127、3534-3543）：`seated_yawn_stretch` row0 4帧 4fps；`seated_sip_cup` row1 4帧 4fps；`seated_look_around` row2 4帧 3fps；来源 `whale_seated_fidget_spritesheet.png`（160×120）。
- `StateVisuals`：

| 状态 | anim | bubble | overlay | dot | 状态标签 |
|---|---|---|---|---|---|
| running | typing | — | typing_cyan | — | 干活中 |
| approval | waiting_approval | alert_bubble | waiting_amber | — | 等你审批 |
| question | waiting_approval | alert_bubble | waiting_amber | — | 等你回答 |
| waiting | waiting_approval | alert_bubble | waiting_amber | — | 等你处理 |
| done | slacking | slack_bubble | slacking_snake | — | 完工待看 |
| failed | waiting_approval | alert_bubble | waiting_amber | unread_dot | 出错待看 |
| idle | cooldown_play | music_note | — | — | 空闲 |
| chat_respond | seated_look_around | — | — | — | 回话中 |
| idle_yawn | seated_yawn_stretch | — | — | — | 打哈欠 |
| idle_sip | seated_sip_cup | — | — | — | 喝口水 |

未知 state 在 `Render-Seated` 回退 `idle` 视觉（2965-2966）；tooltip 标签查不到时回退 `'空闲'`（2982）。

- 每帧 seated 帧索引：`floor((now + i*83) / (1000/fps)) % frames`（2970）。overlay 帧索引：`floor((now + i*61)/(1000/fps)) % frames`（3023）。overlay 帧表（469-473）：`typing_cyan` row0 2帧 4fps；`waiting_amber` row1 2帧 3fps；`slacking_snake` row2 4帧 4fps；`screen_overlays.png` 每帧 80×90，位置 `(monX-40, monY-45)`，z `round(seatZ)+10`。
- 气泡/点（488-493、3030-3060）：`alert_bubble (0,-110)`、`slack_bubble (26,-104)`、`music_note (26,-104)`、`unread_dot (44,-92)`，相对 `(seatX,seatY)`；bob：alert `sin(now/190+i)*2.6`，slack `sin(now/420+i)*2.4`，music `sin(now/380+i*1.4)*2.8`；中心 `(seatX+offx, seatY+offy+bob)`；显示左上 = `((cx-28-152)*0.25, (cy-28)*0.25)`；bubble z=1000，dot z=1001。
- 坐姿鲸鱼：左上 `((seatX-240)*0.25, (seatY-140.8)*0.25)`，identity 不翻转，z=`round(seatZ)`；椅子隐藏；影子隐藏；帽子用 offset/delta 表，位置 `(seatX + offx + delta.x*4.4, seatY + offy + delta.y*4.4)`（不翻转），z=`round(seatZ)`。
- 仿真层每 tick 计算 seated 的 **state**（2670-2683），按顺序：
  1. `state='idle'`；
  2. 若 `phase != 'linger'` 且 `item` 存在且 `item.state != 'idle'` → `state = item.state`；
  3. 若 `item` 存在且 `state != 'linger'`（实际恒真）且 `Test-IdleChatTargetSpeaking(i, now)`（§5.9）→ `state='chat_respond'`（会覆盖工作态/完成态，仅本 tick 渲染用，不改 item.state）；
  4. `elseif` `item` 存在且 `state == 'idle'` → 坐姿小动作：`seed = hash32(item.id) % 24000`；`phase=(now+seed)%24000`；`[6000,6960)` → `idle_yawn`；`[16000,16960)` → `idle_sip`；
  5. `Render-Seated(i, state, now, item)`。
- 非 seated 渲染：
  - `Render-Travel`（2908-2962）：`enter_run`/`sneak_out` 帧索引 `floor((now+i*83)/(1000/fps))%frames`；`flip=Test-MovesLeft(points,total,progress)`（2899-2906：在 p±0.02 处采样，`b.x-a.x < -0.01` 则镜像）；鲸鱼位置 `(pos - pivot*4.4)`；影子 40×8、opacity .95；显示空椅；隐藏 subwhales/overlay/bubble/dot；帽子用对应姿态偏移+del、翻转取反；tooltip `赶来中 · title` / `下班中 · title`（title 空则 未命名会话）。
  - `Render-IdleWhale`（1711-1768）与 `Render-SneakOutAt`（1770-1817）见 §5.2。

---

## 5. 离岗鲸鱼（Idle）完整规格

### 5.1 常量与人格（107-182）

- 动画：
  - `IdleAnims`（`whale_idle_spritesheet.png` 160×120，每帧 40×40）：`walk_idle` row0 4帧 6fps；`drink_water` row1 4帧 4fps；`nap_lounge` row2 4帧 3fps。
  - `IdleExtraAnims`（`whale_idle_extra_spritesheet.png` 160×160，4×4）：`wake_stretch` row0 4帧 4fps；`chat_talk` row1 4帧 6fps；`chat_listen` row2 4帧 4fps；`curious_look` row3 4帧 3fps。
- 常量（128-156）：`IdleWakeMs=800`；`IdleWalkSpeed=115`；`IdleLeaveSpeed=150`；`IdleReturnSpeed=170`；`IdleChatLineMs=1700`；`SubEntrance=(455,360)` 亦为 idle 网络 `door` 节点。
- 固定点位（273-281，v3 后多半仅作旧数据/测试）：`WaterCoolerStand=(1071,511)`；`WanderWaypoints` 7 个：`(575,388),(700,450),(820,515),(930,550),(720,620),(520,610),(450,560)`；`NapSpots` 3 个：`(965,530),(575,388),(850,540)`。实际运行使用 `idle_routes.json` 与动态饮品点。
- 人格（157-182），4 类由 `Get-IdlePersonality(id)` 决定（1546-1550）：`names=['explorer','hydrator','sleeper','homebody']`，`index = SHA1_LE32(UTF8(id + ':personality')) % 4`。

| 人格 | 标签 | weights（wander / drink_water / nap_lounge / chat） | budget min–max (ms) | drinkMs min–max (ms) | napMs min–max (ms) |
|---|---|---|---|---|---|
| explorer | 闲不住 | .52 / .17 / .12 / .19 | 65000–115000 | 2600–5600 | 6000–11000 |
| hydrator | 水搭子 | .28 / .44 / .10 / .18 | 55000–95000 | 3800–7800 | 6500–11000 |
| sleeper | 瞌睡虫 | .22 / .20 / .44 / .14 | 60000–105000 | 2600–5200 | 10000–18000 |
| homebody | 恋家鲸 | .28 / .24 / .32 / .16 | 40000–70000 | 3000–6000 | 8000–14000 |

### 5.2 Idle 渲染 / 离岗姿态（`Render-IdleWhale` 1711-1768、`Render-SneakOutAt` 1770-1817、`Update-IdleEmote` 1680-1705）

- 帧索引（无 override）：`floor((now + i*83) / (1000/fps)) % frames`，`i`=座位号，`fps` 查 `IdleAnims`/已合并的 `IdleExtraAnims`（`$script:IdleAnims` 在 3594-3602 把扩展动画补进去）。`wake_stretch` 用显式 `frameOverride=wakeIdx`（`min(3, floor(wakeElapsed/200))`）。
- 位置：`left=((pos.x - 20*4.4 -152)*0.25)`，`top=((pos.y + bob - 32*4.4 -0)*0.25)`，`z=round(pos.y)`；`walk_idle` 有 bob：`bob = -abs(sin(now/115.0 + i*1.7)) * 2.4`；其它姿态 bob=0。阴影 24×5.5 opacity .95；空椅显式显示（`ChairImgs[i].Visible`）；隐藏 overlay/bubble/dot/subwhales；tooltip 由调用方传纯文本（无状态前缀）。
- 朝向：`flip` 参数控制 `FlipX`；idle 姿态中 stay/chat/look/wake 传 false（chat 用 `chatFlip = targetStation.seatX < stayAt.x`）；walk/leave 用 `Test-MovesLeft`。
- 帽子（在座 id 优先，否则取 `IdleTrips[i].sessionId`）：`IdleHatOffsets`：`walk_idle(0,14)`、`drink_water(4,14)`、`nap_lounge(0,30)`、`wake_stretch(0,27)`、`chat_talk(0,14)`、`chat_listen(0,14)`、`curious_look(-4,14)`；`IdleHatFrameDeltas`：`walk_idle[(0,0),(0,-1),(0,0),(0,-1)]`、`drink_water[(0,0),(0,0),(0,-1),(0,0)]`、`nap_lounge` 全 0、`wake_stretch[(0,0),(0,-1),(0,-4),(0,-3)]`、`chat_talk[(0,0),(0,1),(0,0),(0,0)]`、`chat_listen[(0,0),(0,0),(0,1),(0,0)]`、`curious_look[(0,0),(1,0),(2,0),(1,0)]`。`hatX=pos.x + ox + dx*4.4`（翻转取负），`hatY=pos.y + bob + oy + dy*4.4`；z 同鲸鱼；opacity 1.0。
- `Render-SneakOutAt(i, now, pos, flip, tip, opacity)`：动画固定 `sneak_out`（row5,4帧,6fps），帧偏移 `i*83`；鲸鱼/帽子 opacity=`opacity`（帽子 `hatOff=(0,18)`+`sneak_out` deltas，翻转取反，z 同鲸鱼）；阴影 30×6.2 opacity `max(0, opacity*0.95)`，z=round(y)-1；空椅可见；隐藏 overlay/bubble/dot/subwhales。
- `Update-IdleEmote(i, trip, now, text, sleepy=false)`：用于喝水 `text='咕噜咕噜'`；不用于打盹（精灵自带 zZ，2427-2429 注释）。`stayT=max(0, now - trip.stayStartAt)`；`frac=((stayT/1000) % 1.7)/1.7`；`opacity = frac<0.18 ? frac/0.18 : max(0,(1-frac)/0.82)`（周期 1.7 s，线性淡入 0.18 段、淡出 0.82 段）；字号 `sleepy?12:10.5`；颜色非睡 `rgb(191,233,255)`、睡 `rgb(255,243,176)`；emW `sleepy?22:48`；`left=((stayAt.x-152)*0.25)+6+frac*5`，`top=((stayAt.y-0)*0.25)-18-frac*11`；clamp left∈[2, W-emW-2]，top≥2；z=1550。隐藏用 `Hide-IdleEmote`（1672-1678）。**`Hide-IdleEmote` 仅在 stay 结束/回程开始/Hide-Seat 调用，喝水结束后由下一次 stay 重新显示。**

### 5.3 节点网络 `pet/idle_routes.json`

- 元数据：`version="3.3"`，`generated="floor-only A* node network 3.3: water=(1071,511) at cooler front via hand-checked floor corridor from loop4; all other nodes A* clearance >=2px"`，`waterKey="water"`（v3.0 起饮品不再使用该固定点，仅保留兼容），`doorKey="door"`。
- 根字段：`loopKeys`（10 个：`loop0..loop9`）、`napKeys`（3 个：`nap0,nap1,nap2`）、`nodes`（27 个键，值为 `[x,y]`）、`routes`（27 个源键，每个值对象含全部 27 个目标键；每条值为折线点数组 `[[x,y],…]`，至少 1 点，首点为源节点、末点等于目标节点（容差断言 ≤2，源数据精确相等）；测试对 27×27 全连接与末点做了断言 256-265）。
- 节点坐标（27）：

| 键 | 坐标 | 键 | 坐标 | 键 | 坐标 |
|---|---|---|---|---|---|
| s0 | 665,356 | s1 | 791,416 | s2 | 917,476 |
| s3 | 417,510 | s4 | 543,570 | s5 | 669,630 |
| water | 1071,511 | nap0 | 965,530 | nap1 | 575,388 |
| nap2 | 850,540 | loop0 | 575,388 | loop1 | 700,450 |
| loop2 | 770,470 | loop3 | 820,515 | loop4 | 930,550 |
| loop5 | 850,580 | loop6 | 720,620 | loop7 | 620,650 |
| loop8 | 520,610 | loop9 | 450,560 | door | 455,360 |
| visit0 | 598,357 | visit1 | 724,417 | visit2 | 850,477 |
| visit3 | 350,511 | visit4 | 485,571 | visit5 | 587,631 |

- 读取（3438-3463）：`nodes` 每个属性 `[x,y]`→double；`routes[from][to]` 经 `ConvertTo-RoutePoints`（1561-1568，逐点 `pt[0],pt[1]`）→ `[{x,y}]`；`loopKeys/napKeys` 转 string 数组；保留 `waterKey/doorKey`。缺失/异常仅日志，`IdleNetwork=null`（此时 `Start-IdleTrip` 直接失败 → 走 `out` 离场）。
- 静态语义：**坐标是写死的静态点**。`s0..s5` 是旧默认工位附近的「座位节点」，`visit0..5` 是旧默认工位旁「聊天站位」；`loop0..9` 闲逛；`nap0..2` 打盹；`water` 旧饮水点；`door` 门。`s0..s5`/`visit*` 并不等于 `Stations` 的 `seatX/seatY`（例：s0 节点 (665,356) vs 默认座位 (638,368)）。工位移动后坐标不会自动更新（P0-2 根因之一，见 §7）。
- 节点/路线辅助（1824-1889）：
  - `Get-IdleRoutePoints(from,to)`：取 `routes[from][to]`，无/空 → null（原样返回预计算折线）。
  - `Get-IdleNodePoint(key)`：`nodes[key]` → `{x,y}` 或 null。
  - `Get-IdleNearestNodeKey(x,y)`：遍历所有节点取平方距离最小（严格 `<`；并列取决于哈希表枚举顺序，**未定义**；Go 版应固定为 JSON 键顺序）。
  - `Get-IdleDrinkRoute(fromKey, facilityId)`：`stand=Get-StandPoint(facilityId)`；`gateway=NearestNode(stand)`；`base=RoutePoints(fromKey,gateway)` 空→null；复制 base 点；若末点与 stand 的曼哈顿距离 `>0.5` 再追加 stand；返回 `{points,total=Get-PathTotal(points),gateway,facilityId,stand}`。**gateway→stand 的最后一小段是直线，可能穿桌/穿摆件（P0-2 也涉及）。**
  - `Get-StandPoint(facilityId)`（1024-1029）：`PropState[facilityId]` 当前 `(x,y)` + `PropDefs[facilityId].interactX/interactY`；`water_cooler: (-48,+16)`，`coffee_machine: (-52,+16)`。返回 null 条件：无 def/pos/无 interactX。**翻转 `flip` 只影响视觉，不影响 stand 点**（`Get-StandPoint` 不读 flip）。
- 摆件定义（376-413，v3.2 资源 `props_v32\…`）：`water_cooler`: kind facility, width68 height126 pivot(34,113) scale1.0 defaultSlot 8 interact(-48,16) drinkLabel `接水中` walkLabel `去接水中`；`coffee_machine`: facility 94×126 pivot(47,113) defaultSlot 27 interact(-52,16) drinkLabel `喝咖啡中` walkLabel `去喝咖啡`；节日摆件（仅主题匹配可见）：`christmas_tree`(christmas, defaultSlot 60)、`kumquat_tree`(lunar_new_year,60)、`jack_o_lantern`(halloween,60)、`mooncakes_table`(mid_autumn, defaultSlot 61, footprint dx=-55.5,dy=-27.75)、`rose_bouquet`(valentine,60)、`sakura_bonsai`(sakura_spring,60)。`PropOrder` 固定顺序（412）：water_cooler, coffee_machine, christmas_tree, kumquat_tree, jack_o_lantern, mooncakes_table, rose_bouquet, sakura_bonsai。`defaultSlot` 是 78 格数组的 0-based 索引。初始 `PropState` 可被 `furniture_v2.json` 中有效保存坐标（离当前格 ≤48px，`dx²+dy²<=2304`）覆盖，否则用 defaultSlot；加载后 `Resolve-PropCollisions`（1134-1186）按 `PropOrder` 让可见摆件避让 `FixedOccupiedSlots` 与先占摆件（冲突时移到最近的合法空位）。摆件拖动落点用 `Find-NearestFreeSlot`（907-938），松手 `Save-PropPositions` + `Sync-IdleDrinkTrips(dragId, Get-PetNowMs())`（4313-4317）；重置摆件同样同步两个 facility（1114-1132）。

### 5.4 随机数：`Get-IdleRoll`（1819-1822）

- 无 `Get-Random` / 无状态 RNG；全部是**位置确定性哈希**：
  `u = Get-StringHashUInt32("$id|idle|$serial|$step|$salt")` = SHA1(UTF8) 前 4 字节按 **little-endian uint32**；`roll = u / 4294967296.0 ∈ [0,1)`。
- `id`=sessionId；`serial`=该 sessionId 的离岗序号（`IdleTripSerials[id]` 每次 `Start-IdleTrip` 自增，从 1 起，跨 trip 累加，2189/2169-2172）；`step`=本次 trip 内从 0 起、每次 roll 成功后自增（个别 roll 不自增见下）；`salt` 列表：
  - trip 初始化：`budget`、`energy`、`thirst`（均 step=0，不自增）。
  - 活动：`activity`（自增）；`wander_node`（自增）；`stay_<activity>`（`stay_drink_water` / `stay_nap_lounge`，自增；chat 不走 roll）；`look`（wander 到达后，自增）；`drink_facility`（自增）；`chat_target`（自增）；`chat_script`（自增）；`nap_node`（自增）。
- 由此同 `(id, serial, step, salt)` 永远同结果；测试可完全复现序列。

### 5.5 Trip 数据与初始化（`Start-IdleTrip` 2163-2192）

- 前置：`IdleNetwork` 存在、人格存在；否则 false。
- `serial = ++IdleTripSerials[sid]`；`budget = budgetMin + roll(sid,serial,0,'budget')*(budgetMax-budgetMin)`；`energyStart = 0.55 + roll(...,'energy')*0.35`；`thirstStart = 0.22 + roll(...,'thirst')*0.36`。
- 初始 trip 字段：`sessionId, personality, serial, step=0, seatIndex=i, chatTargetSeat=-1, chatScriptIndex=0, chatLineCount=0, chatStartAt=0, lastChatScript=-1, energy, thirst, needsAt=now, stayStartAt=0, tripStartAt=now, startedAt=now, budgetMs, node="s$i", destNode='', activity='', lastActivity='', facilityId='', points=[], total=0, duration=1, mode='idle', stayAnim='', stayLabel='', stayAt=null, stayUntil=0`。
- 调用 `Start-IdleNextDecision(trip, now)`；失败返回 false 且**不写入** `IdleTrips`（serial 已消耗）；成功写入 `IdleTrips[i]=trip`，`seat.phase='away'`（调用方 `$seat` 是 `Seats[i]` 对象自身）。
- 注意起点节点是 `"s" + seatIndex`，**不是**会话哈希或座位历史。

### 5.6 需求漂移与恢复（`Update-IdleNeeds` 2002-2012、`Complete-IdleActivity` 2014-2025）

- 缺字段初始化：`energy=0.7`、`thirst=0.4`；无 `needsAt` → `needsAt=now` 后返回（不漂移）；`elapsedMs=max(0, now-needsAt)`；`<=0` 返回；`dtSec=elapsedMs/1000`；`needsAt=now`。
- `energy = clamp(energy - dtSec*0.0065, 0, 1)`；`thirst = clamp(thirst + dtSec*0.0075, 0, 1)`。
- 完成活动：
  - `drink_water`：`thirst = max(0.05, thirst*0.18)`；`energy = min(1, energy+0.04)`。
  - `nap_lounge`：`energy = min(1, energy+0.58)`；`thirst = min(1, thirst+0.06)`。
  - `chat`：`energy = max(0, energy-0.02)`。
  - 其它（含 wander）：不变。
- 调用时机：`Start-IdleNextDecision` 开头先 `Update-IdleNeeds(now)`；`Enter-IdleStay` 开头再调一次；因此 stay 的 `needsAt=now` 后，整个 stay 期间不漂移（直到 stay 结束后的下一次 decision 才按 `now-needsAt` 一次性结算；打盹醒来→look/wake→next decision 亦然）。

### 5.7 活动选择（`Select-IdleActivity` 1938-1971）

- `activityKeys=['wander','drink_water','nap_lounge','chat']`；`energyNow/thirstNow` 默认 0.7/0.4；`last = trip.lastActivity`。
- 合格条件：若 `key != 'wander' && key == last` → 跳过（drink/nap/chat 不立即重复；wander 可连续）。
- 驱动力 `drive`：
  - wander：`0.78 + 0.72*energy`
  - drink_water：`0.35 + 1.80*thirst`
  - nap_lounge：`0.25 + 2.00*(1-energy)`
  - chat：`0.45 + 0.80*energy + 0.35*(1-thirst)`
- `weight = persona.weights[key] * drive`；`weight>0` 才进入 `(key,weight)` 列表；`total=Σweight`。
- `roll = roll(sid, serial, step, 'activity')`，`step++`；按列表顺序累加 `acc`，若 `roll < acc/total` 或已到最后一个权重项 → 返回该 key；兜底返回第一项。
- 测试断言（pet-tests 378-413）：每个 120 serial（step=0，无 lastActivity、默认 energy/thirst）四类都出现且人格偏好占优（explorer wander>chat；hydrator drink>wander；sleeper nap>wander）；相同 id+serial+step 可复现、不同 serial 序列不同；非 wander 不连续重复（条件里 chat 也禁止立即重复）。needs 测试（427-456）：thirst 高→drink 多；energy 低→nap 多；energy 高 →wander 多；`Update-IdleNeeds` 从 energy .7/thirst .4、经 10000 ms → energy≈.635、thirst≈.475；喝后 thirst<0.3×之前且≥.05；nap 后 energy∈[.78,1]；chat 后 energy 下降。

### 5.8 决策流程 `Start-IdleNextDecision`（2069-2149）

1. `if !IdleNetwork return false`。
2. `Update-IdleNeeds(trip, now)`。
3. 耐心耗尽：`now - trip.tripStartAt >= trip.budgetMs` → `Set-IdleWalkTo(trip, net.doorKey="door", 'leave', now)` 并返回其结果（成功即 `mode='leave'`，activity='leave'，lastActivity 不变）。
4. `activity = Select-IdleActivity(trip)`。
5. 按 activity 决定目的地：
   - **wander**：`Get-IdleWanderNode(trip)`（1973-1985）：`roll(sid,serial,step,'wander_node')`；`idx=floor(roll*10)%10`；`nodeKey=loopKeys[idx]`；若 `nodeKey==trip.node` 则 `idx=(idx+1)%10`；`step++`；返回 key。若 loopKeys 空 → null。
   - **drink_water**：`Start-IdleDrinkTrip(trip, now)`（1877-1901）：
     - `preferred=['water_cooler','coffee_machine']`；`facRoll=roll(sid,serial,step,'drink_facility')`，`step++`；若 `facRoll >= 0.64` 则 `preferred=['coffee_machine','water_cooler']`（≈64% 首选水机 / 36% 首选咖啡机）。
     - 依次对 preferred 中 facility 调 `Get-IdleDrinkRoute(trip.node, fid)`，取首个成功 plan。
     - 无 plan → 返回 false（**不修改 trip**，调用方回退为 wander 并调用 `Get-IdleWanderNode`）。
     - 成功：`mode='walk'`；`activity='drink_water'`；`facilityId=plan.facilityId`；`destNode=plan.gateway`；`points=plan.points`；`total=plan.total`；`startedAt=now`；`duration=max(90, total/115*1000)`；返回 true。调用方随后置 `lastActivity='drink_water'` 并 return true。
   - **chat**：挑目标（2089-2128）：
     - `busyTargets` = 其它 trip 中 `activity=='chat' && mode∈{walk,stay}` 的 `chatTargetSeat`（同一 tick 内已被别人选中聊天的座位不再被选；注意不含 return/wake/look）。
     - 候选：`seatIdx` 0..5 中 `seatIdx != trip.seatIndex`、未被 busy、`Seats[seatIdx]` 非空且 `phase=='at'`、`targetSeat.id != trip.sessionId`、`SessionById[targetSeat.id]` 存在、`Test-WorkingState(targetItem.state)` 为真（running/approval/question/waiting）。按座位号升序加入 `targets`。
     - 有候选：`targetRoll=roll(...,'chat_target')`，step++；`targetSeatIdx=targets[floor(targetRoll*count)%count]`；`scriptRoll=roll(...,'chat_script')`，step++；`chosenScript=floor(scriptRoll*13)%13`；若 `IdleChatScripts.Count>1 && lastChatScript==chosenScript` 则 `chosenScript=(chosenScript+1)%13`；写 `trip.chatTargetSeat=targetSeatIdx`、`trip.chatScriptIndex=chosenScript`；`destKey="visit"+targetSeatIdx`。
     - 无候选：`activity='wander'`；`destKey=Get-IdleWanderNode`（消耗一次 `wander_node` roll）。
   - **nap_lounge**（else 分支）：`napKeys=net.napKeys`；`roll(...,'nap_node')`，step++；`nidx=floor(roll*3)%3`；若 `napKeys[nidx]==trip.node` 则 `nidx=(nidx+1)%3`；`destKey=napKeys[nidx]`。
6. 若 `destKey` 为空 → return false。
7. `Set-IdleWalkTo(trip, destKey, activity, now)`（1987-2000）：`routePoints=Get-IdleRoutePoints(trip.node, destKey)`；空/无 → false；`total=Get-PathTotal`；`speed=(activity=='leave')?150:115`；`mode=(activity=='leave')?'leave':'walk'`；`activity=activity`；`destNode=destKey`；`points=routePoints`；`total`；`startedAt=now`；`duration=max(90, total/speed*1000)`；返回 true。成功则 `trip.lastActivity=activity`（若 chat 记日志）并 return true。
8. 失败返回 false（调用点若来自 stay/look/wake，兜底尝试 `Set-IdleWalkTo(door,'leave',now)`；来自 Start-IdleTrip 则初始化失败）。

### 5.9 停留、闲聊、打盹、喝水（`Enter-IdleStay` 2027-2067、`Update-IdleTrip` 2333-2483、气泡 2258-2331）

`Enter-IdleStay(trip, activity, now)`（到达后由 Update-IdleTrip 调用）：
1. `Update-IdleNeeds(now)`；`trip.stayStartAt=now`。
2. 若 `activity=='chat'`：
   - `mode='stay'`；`stayAnim='walk_idle'`；`stayLabel='闲聊中'`；`stayAt=trip.points[last]`。
   - `chatScript=IdleChatScripts[chatScriptIndex % 13]`；`chatLineCount=script.Count`；`lastChatScript=chatScriptIndex`；`chatStartAt=now`；`chatLineIdx=-1`；`stayUntil=now + chatLineCount*1700`；return。
3. 其它：`persona`；`roll=roll(sid,serial,step,'stay_'+activity)`，step++。
   - drink：`mode='stay'`；`stayAnim='drink_water'`；`stayLabel` 取 `PropDefs[facilityId].drinkLabel`（水机 `接水中`、咖啡机 `喝咖啡中`；缺省 `接水中`）；`stayMin/Max=persona.drinkMsMin/Max`。
   - 其它（nap_lounge）：`mode='stay'`；`stayAnim='nap_lounge'`；`stayLabel='打盹中'`；`stayMin/Max=persona.napMsMin/Max`。
   - `stayAt=points[last]`；`stayUntil=now + stayMin + roll*(stayMax-stayMin)`。

`Update-IdleTrip(i, seat, now)`：`trip=IdleTrips[i]`，无则返回；`title=SessionById[seat.id].title` 或 `未命名会话`；`guard` 最多 8 次循环，按 `trip.mode` 分派：

- **return**（2341-2354）：`p=min(1,max(0,now-startedAt)/duration)`（duration>0 否则 1）；`p>=1` → `IdleTrips.Remove(i)`；`seat.phase='at'`；`Seats[i].phase='at'`；return。否则 `pos=Get-PointAlong(points,total,p)`；`flip=Test-MovesLeft(points,total,p)`；`Render-IdleWhale(i,'walk_idle',now,pos,flip,"回工位 · title")`；return。
- **look**（2355-2364）：若 `now >= trip.lookUntil` → `Start-IdleNextDecision(trip,now)`，失败则 `Set-IdleWalkTo(door,'leave',now)`；`continue`。否则 `Render-IdleWhale(i,'curious_look',now,stayAt,false,"东张西望 · title")`；return。
- **wake**（2365-2377）：`wakeElapsed=max(0, now - wakeStartedAt)`；`>=800` → 尝试下一决策（失败→leave door）；`continue`。否则 `wakeIdx=min(3, floor(wakeElapsed/200))`；`Render-IdleWhale(i,'wake_stretch',now,stayAt,false,"伸个懒腰 · title", wakeIdx)`；return。
- **stay**（2378-2431）：
  - 若 `now >= stayUntil`：`Hide-IdleEmote(i)`；`Complete-IdleActivity(trip)`；若 activity==chat → `Hide-IdleChatBubble(i)` 并日志；若 activity==nap_lounge → `mode='wake'`，`wakeStartedAt=trip.stayUntil`（注意用 stayUntil 而非 now），`continue`；否则（drink/chat）尝试 `Start-IdleNextDecision(trip,now)`，失败 → `Set-IdleWalkTo(door,'leave',now)`；`continue`。
  - 未到 `stayUntil`：
    - **chat**：目标是否仍可聊（2397-2410）：`targetIdx=trip.chatTargetSeat` 须在 0..5；`targetSeat=Seats[targetIdx]`；`targetItem=SessionById[targetSeat.id]`；`stillListening = targetSeat && targetSeat.phase=='at' && targetItem && Test-WorkingState(targetItem.state)`。若否则 `Hide-IdleChatBubble(i)`，尝试下一决策/失败 leave，`continue`（不调用 `Complete-IdleActivity`，不结算能量）。若是：`Update-IdleChatBubble(i,trip,now)`；`chatFlip = Stations[targetIdx].seatX < trip.stayAt.x`；取当前行（同气泡算法）；`visitorAnim = 当前行 who=='visitor' ? 'chat_talk' : 'chat_listen'`；`Render-IdleWhale(i, visitorAnim, now, trip.stayAt, chatFlip, "闲聊中 · title")`；return。
    - **drink_water**：`Update-IdleEmote(i,trip,now,'咕噜咕噜',false)`；`Render-IdleWhale(i, trip.stayAnim, now, trip.stayAt, false, trip.stayLabel+" · "+title)`；return。
    - **nap_lounge**（及未知）：不叠 emote；`Render-IdleWhale(i, trip.stayAnim, now, trip.stayAt, false, trip.stayLabel+" · "+title)`；return。
- **walk / leave**（2432-2480）：
  - `p=min(1, max(0,now-startedAt)/duration)`；`p>=1`：`arrivedActivity=trip.activity`；`trip.node=trip.destNode`；
    - `mode=='leave'`：日志；`IdleTrips.Remove(i)`；`Seats[i]=null`；`Hide-Seat(i)`；return。
    - `arrivedActivity ∈ {drink_water, nap_lounge, chat}` → `Enter-IdleStay(trip, arrivedActivity, now)`；`continue`。
    - `arrivedActivity=='wander'`：`lookRoll=roll(sid,serial,step,'look')`，step++；`mode='look'`；`stayAt=points[last]`；`lookUntil=now + 700 + lookRoll*900`；`continue`。
    - 其它（不该发生）：`IdleTrips.Remove(i)`；`Seats[i]=null`；`Hide-Seat(i)`；return。
  - `p<1`：`pos=Get-PointAlong(points,total,p)`；`flip=Test-MovesLeft(points,total,p)`；
    - `mode=='leave'`：`remainingPx=total*(1-p)`；`opacity = remainingPx<=34 ? max(0,remainingPx/34) : 1.0`；`Render-SneakOutAt(i, now, pos, flip, "悄悄溜走中 · "+title, opacity)`；return。
    - 否则 walk：`walkLabel`：activity==drink_water → `PropDefs[facilityId].walkLabel`（缺省 `去接水中`；咖啡机 `去喝咖啡`）；nap_lounge→`去找地方打盹`；chat→`去找人聊天`；其它（wander）→`闲逛中`。`Render-IdleWhale(i,'walk_idle',now,pos,flip, walkLabel+" · "+title)`；return。
- 其它 mode（`'idle'` 等）：return。

**闲聊气泡 `Update-IdleChatBubble(i,trip,now)`**（2258-2317）：
- `script=IdleChatScripts[trip.chatScriptIndex % 13]`；`lineIdx=floor((now-chatStartAt)/1700)`，clamp 到 `[0, script.Count-1]`；`line=script[lineIdx]`；`ChatTexts[i].Text=line.text`；`ChatBubbles[i].Visible`。
- emote 贴图：`line.emote`（缺省 `ellipsis`）取 `EffectExtraFrames`；若存在：source 对应 16×16 帧，Visible；位置：`who=='target'` → `(targetStation.seatX+42, targetStation.seatY-108)`；visitor → `(trip.stayAt.x+26, trip.stayAt.y-54)`；左上 `((emX-152)*0.25 - 7, (emY-0)*0.25 - 7)`，显示尺寸 14×14，z=1590。不存在则隐藏。
- 气泡锚点：`who=='target'` → `(targetStation.seatX, targetStation.seatY-142)`；visitor → `(trip.stayAt.x, trip.stayAt.y-68)`。堆叠：遍历所有其它 trip，若 `other.mode=='stay' && other.activity=='chat' && other.seatIndex < i` 则 `stackCount++`；`anchorY -= stackCount*118`。
- 尺寸：气泡宽 96；`bubble.Measure` 后高度 `bh = DesiredSize.Height>0 ? 该值 : 22`；`left=((anchorX-152)*0.25) - 96/2`，clamp `[4, W-96-4]`（W=259.75）；`top=((anchorY-0)*0.25)-bh`，clamp `[4, H-bh-4]`（H=189）。样式：96 宽浅黄底 `rgb(255,246,216)`、深棕边 `rgb(90,74,42)` 1.5、圆角 4、padding(4,1,4,1)、文字 `rgb(43,33,18)` 11px、居中换行；下方尾 `M 0,0 L 5,6 L 10,0 Z`；z=1600。隐藏用 `Hide-IdleChatBubble`（2247-2256，同时隐藏 ChatEmoteImgs[i]）。
- `Test-IdleChatTargetSpeaking(seatIdx, now)`（2319-2331）：遍历所有 IdleTrips，存在 `mode=='stay' && activity=='chat' && chatTargetSeat==seatIdx && now < stayUntil` 且当前行（同 clamp 算法）`who=='target'` → true。座位的 `Render-Seated` 状态因此被覆写为 `chat_respond`（面向哪边固定 seated_look_around，不翻转）。

**对话脚本 `IdleChatScripts`**（184-269）：**13 组、58 句**。每组偶数句，4 句或 6 句（组 4、6、10 为 6 句，其余 10 组 4 句）；`who` 严格按 `visitor,target,visitor,target…` 交替（visitor 先开口）；每句 `{who,text,emote}`，text 长度 ≤8 字符（96px 气泡可容纳）；emote 仅允许 `ellipsis|angry_vein|question|sweat_drop|heart|sparkle|exclaim|water_drop`（测试 546-559 断言；实际分布：question 18、heart 11、ellipsis 9、sweat_drop 9、sparkle 5、exclaim 4、angry_vein 1、water_drop 1）。`lastChatScript` 防止连续两次同组（命中则 +1 mod 13）。逐组文本（供 Go 内嵌黄金数据，务必与脚本 184-269 逐字核对）：

| 组 | 句数 | 内容（who: text [emote]） |
|---|---|---|
| 0 | 4 | visitor: 你在干嘛呢？[ellipsis] / target: 忙着呢，别吵[angry_vein] / visitor: 等会吃啥？[question] / target: 等忙完再说[sweat_drop] |
| 1 | 4 | visitor: 摸鱼呢？[ellipsis] / target: 活还没干完[sweat_drop] / visitor: 中午吃啥？[question] / target: 你先想[ellipsis] |
| 2 | 4 | visitor: 忙不忙呀？[ellipsis] / target: 忙，赶进度[sweat_drop] / visitor: 等会喝奶茶吗？[question] / target: 再说吧[heart] |
| 3 | 6 | visitor: 咖啡续杯？[question] / target: 已第三杯[sweat_drop] / visitor: 不困吗？[question] / target: 腿在抖[exclaim] / visitor: 悠着点[heart] / target: 就快好了[sparkle] |
| 4 | 4 | visitor: 周末去哪？[question] / target: 想去看海[sparkle] / visitor: 带我一个！[exclaim] / target: 那就一起[heart] |
| 5 | 6 | visitor: 那个 bug？[question] / target: 复现了[sweat_drop] / visitor: 找到原因没？[question] / target: 差一行[ellipsis] / visitor: 马上就好[sparkle] / target: 嗯嗯快了[heart] |
| 6 | 4 | visitor: 看下这报错？[question] / target: 等我跑完[ellipsis] / visitor: 很急吗？[question] / target: 先排队哈[sweat_drop] |
| 7 | 4 | visitor: 空调好冷[sweat_drop] / target: 披件外套[heart] / visitor: 你有多的吗？[question] / target: 我借你[heart] |
| 8 | 4 | visitor: 新同桌是谁呀？[question] / target: 刚来的小鲸[heart] / visitor: 会喷水吗？[question] / target: 还会吐泡[sparkle] |
| 9 | 6 | visitor: 午饭吃啥？[question] / target: 不想排队[ellipsis] / visitor: 点外卖？[question] / target: 配送好慢[sweat_drop] / visitor: 要不便利店[ellipsis] / target: 饭团也行[heart] |
| 10 | 4 | visitor: 下班一起走？[question] / target: 得加会儿班[sweat_drop] / visitor: 又加班呀[ellipsis] / target: 快了快了[heart] |
| 11 | 4 | visitor: 分享个好消息！[exclaim] / target: 啥好消息？[question] / visitor: 需求全过了！[exclaim] / target: 太棒了！[heart] |
| 12 | 4 | visitor: 记得喝水呀[water_drop] / target: 这就去接[sparkle] / visitor: 一起？[question] / target: 走，摸鱼去[heart] |

（组 12 共 4 句；总数 4+4+4+6+4+6+4+4+4+6+4+4+4=58。）

### 5.10 回程 `Start-IdleReturn`（2194-2245）

触发：`Update-Simulation` 中座位 `phase=='away'` 且 id 进入 `activeIds`（2604-2605）。若 trip 缺失直接返回；若 `trip.mode=='return'` 直接返回；先 `Hide-IdleChatBubble(i)`、`Hide-IdleEmote(i)`。
- 当前进度：`elapsed=max(0,now-startedAt)`；`p=min(1, elapsed/duration)`（duration>0 否则 1）；`dist=p*total`；若 `trip.mode ∈ {stay,wake,look}` 则 `dist=total`。`startNode=trip.node`；`destNode=trip.destNode`；`goal="s"+i`。
- 候选 A（回到本段起点节点再走网络）：`routeA=Get-IdleRoutePoints(startNode,goal)` 存在且 ≥1 点：`segA=Get-RouteForwardSegment(points,total,0,dist)`；反转 `segA` 得 `revA`；`fullA=Join-IdleSegments(revA, routeA, skipFirst=true)`（丢弃 `routeA[0]`，避免与当前位置/起点重复）；`lenA=Get-PathTotal(fullA)`。
- 候选 B（先走完本段到 destNode 再走网络）：`routeB=Get-IdleRoutePoints(destNode,goal)` 存在且 ≥1 点：`segB=Get-RouteForwardSegment(points,total,dist,total)`；`fullB=Join-IdleSegments(segB, routeB, skipFirst=true)`；`lenB=Get-PathTotal(fullB)`。
- 取长度较小者（严格 `<`，并列保留 A）；两者都无 → 返回（不改状态）。
- 若选中路径点数 `<2`：回退 `back=[当前 trip 位置(Get-IdleTripCurrentPos), Get-IdleNodePoint(goal)]`；任一缺失 → 返回。否则用选中折线。
- 写：`mode='return'`；`activity='return'`；`points=back`；`total=Get-PathTotal(back)`；`startedAt=now`；`duration=max(150, total/170*1000)`；`seat.phase='return'`（若 seat 与 `Seats[i]` 同对象则同时生效）。
- 相关辅助：`Get-PathTotal`（1552-1559，折线长度）；`Get-PointAlong(points,total,progress)`（661-678，clamp p、按累计弧长线性插值，空→(0,0)，单点/总长≤0→首点）；`Get-RouteForwardSegment(points,total,fromDist,toDist)`（1588-1611，clamp/必要时交换，起点 `PointAt(from)`，保留累计长度 `acc` 满足 `from+0.5 < acc < to-0.5` 的内部顶点，终点 `PointAt(to)`，相邻点曼哈顿距离 ≤0.01 去重）；`Get-RouteBackFromDistance`（1570-1586）仅定义、无调用（死代码）。`Join-IdleSegments`（1927-1936）：拼接 first 全部点 + second 从索引 `skipFirst?1:0` 起。

### 5.11 离岗被驱逐/会话消失 `Update-IdleLeave`（2485-2492）

`Hide-IdleChatBubble(i)`；`IdleTrips.Remove(i)`；`Seats[i]=null`；`Hide-Seat(i)`。在 Update-Sim 中触发于：phase `out` 且仍存在 `IdleTrips[i]`（2610-2613，覆盖 away 被驱逐与会话从 state 消失置 out 两种情况）；返回前无额外动画/日志。

### 5.12 门动画（`Update-DoorAnimation` 1489-1536）

在每 tick 座位循环之后调用（2687）。
- `traveling=true` 若：①任一 `Seats` 非空且 `phase ∈ {in,out}`；②任一 IdleTrip `mode=='leave'` 且 `total - p*total <= 190.0`（`p=min(1,(now-startedAt)/duration)`，`elapsed=max(0,now-startedAt)`）；③任一 `SubSlots` 槽 `phase ∈ {enter,exit}`。
- `frameMs = 1000/8 = 125 ms`；状态机：
  - traveling：若 `DoorMode` 不是 `opening`/`open` → `DoorMode='opening'`, `DoorSince=now`, `DoorFrame=1`；否则若 `opening && now-DoorSince>=125` → `DoorMode='open'`, `DoorFrame=2`。
  - 不 traveling：若 `open` 或 `opening` → `closing`, `DoorSince=now`, `DoorFrame=1`；否则若 `closing && now-DoorSince>=125` → `closed`, `DoorFrame=0`；否则（`closed` 或 `closing` 未到）`DoorFrame=0`（注意 closing 第一帧已置 1，下一 tick 未满 125ms 时会被 else 分支改回 0，属原实现细节）。
- 图片 3 帧：`door_anim.png` 720×320，裁 (0/240/480, 0, 240,320)，显示于原生左上 (360,150)、60×80 DIP、z=1、最近邻。
- 入座关联：`in` 座位只有在 `DoorMode=='open'` 后才开始走（2618-2623）。`out` 不要求门状态。

---

## 6. 每帧 `Update-Simulation` 执行顺序（2568-2693，逐行）

1. **时钟**（2569-2570）：`now = NowOverride>=0 ? NowOverride : Watch.Elapsed.TotalMilliseconds + ClockOffsetMs`。
2. **状态门**（2571）：`!StateLoaded` → return（本 tick 不产生任何仿真/渲染变化）。
3. **dt**（2572-2575）：`dt=now-LastTickMs`；`LastTickMs=now`；`dt<0→0`；`dt>200→200`。
4. **座位对账准备**（2577-2579）：`wasHydratedBefore=Hydrated`；由 `Sessions` 建 `stateMap(id→state)`。
5. **座位对账**（2580）：`Seats = Reconcile-Seats(Seats, ActiveIds, Hydrated, now, stateMap)`（§2.4）。
6. **水合标志**（2581-2582）：`SubBootstrapTick = !wasHydratedBefore`；`Hydrated=true`。
7. **队列徽章**（2583）：`Update-QueueBadge`（§2.6）。
8. **环境动态**（2584）：`Update-AmbientLife(now)`（2526-2566，纯视觉：水机气泡位置跟随 `PropState['water_cooler']`，中心 `(wx-2, wy-68+sin(now/780)*5)`，帧 `floor(now/550)%2`，opacity .78；3 个尘埃基座 `(560,318),(760,398),(890,505)`，帧 `floor(now/650+dq)%2`，位置 `(bx+sin(now/5200+dq*1.9)*20, by+cos(now/4100+dq*1.3)*12 - ((now/9000+dq*0.3)%1)*14)`，opacity `0.28+0.25*abs(sin(now/2600+dq))`）。
9. **本 tick active 集合**（2585-2586）：`activeSetNow` 由 `ActiveIds` 建表。
10. **座位循环 i=0..5**（2588-2685）：
    - a. `seat=Seats[i]`；空 → `Hide-Seat(i)`；continue（2589-2590）。
    - b. `phase=seat.phase`；`key="$i|$seat.id|$phase"`；`station=Stations[i]`（2591-2593）。
    - c. **away/return 分支**（2595-2609）：若 `IdleTrips` 无 i → `Hide-Seat(i)`；continue。`itemAway=SessionById[seat.id]`；无 → `seat.phase='out'`；`Seats[i].phase='out'`；`Update-IdleLeave(i,seat,now)`；continue。若 `phase=='away'` 且 `activeSetNow` 含 seat.id → `Start-IdleReturn(i,seat,now)`。然后 `Update-IdleTrip(i,seat,now)`；continue。
    - d. **out+在途 idle**（2610-2613）：`phase=='out' && IdleTrips.ContainsKey(i)` → `Update-IdleLeave`；continue。
    - e. **in/out 行走**（2615-2646）：见 §2.5。关键顺序：先门等待（仅 in）；`PhaseStarts[key]` 缺失则 `=now`；duration=station.enterMs/exitMs；progress clamp；≥1 时 in→`Seats[i]={id,at}`（继续向下执行 seated）、out→清空 `Seats[i]=null` + `Hide-Seat` + continue；<1 时取 `station.path`（in）或 `station.revPath`（out），`Get-PointAlong(points,station.total,progress)`，动画 `enter_run`/`sneak_out`，`Render-Travel`，continue。
    - f. **linger 冷却**（2648-2668）：见 §2.5。`remain=Cooldown[key]` 缺失则初始化 20000；`!InputFocused && dt>0` 时扣减；`remain<=0`：删 Cooldown[key]、PhaseStarts.Remove(key)；`Start-IdleTrip(i,seat,now)` 成功 → `Update-IdleTrip(i,seat,now)`；continue。失败 → `Seats[i]={id,out}`；`PhaseStarts["$i|$id|out"]=now`；`flip=Test-MovesLeft(station.revPath,station.total,0.0)`；`Render-Travel(i,{x:station.seatX,y:station.seatY},'sneak_out',now,flip)`；continue。
    - g. **在座状态与渲染**（2670-2684）：见 §4（item/state/chat_respond/fidget/`Render-Seated(i,state,now,item)`）。Render-Seated 内部再调 `Render-Subwhales(i,item,now)`。
11. **门动画**（2687）：`Update-DoorAnimation(now)`（§5.12）。
12. **宿主存活检查**（2689-2692）：`now - LastHostCheck > 1000` → `LastHostCheck=now`；`Get-Process -Id HostPid` 不存在 → `Close-Pet`。

**仿真 → 渲染变量契约**（Go 版应物化为结构体字段）：
- 输入：`Sessions[]`（id,title,state,subagents[]）、`SessionById` map、`ActiveIds[]`、`InputFocused`、`StateLoaded`、`Hydrated`、`NowOverride`、鼠标/拖动/装修模式（影响 Station/Prop 布局，见 §7）。
- 输出/可变：`Seats[6]`（`{id,phase,since?}`；渲染读 id/phase 决定 seated/travel/idle 走位、tooltip）；`PhaseStarts` map；`Cooldown` map；`IdleTrips` map[i]；`IdleTripSerials` map；`SubSlots` map[0..23]；`SubBootstrapTick`；`DoorMode/DoorSince/DoorFrame`；`QueueBadgeText/Visible`；`Seats` 内对象被 `Start-IdleTrip`/`Start-IdleReturn` 直接改 phase。
- 渲染层自身：`Render-Seated` 调用 `Render-Subwhales` 写 `SubSlots` 并同步 `SubImgs/SubShadows` 可见性；`Render-IdleWhale` 读取 `Seats[i]` 与 `IdleTrips[i].sessionId` 选帽子；`Hide-Seat` 清 `IdleTrips[i]`；`Render-Travel` 调 `Hide-Subwhales`。帧动画均由 `now` 与 `i/slotKey` 纯函数计算；渲染不修改 `Seats`/`IdleTrips`（除上述清理）也不推进计时状态。
- 布局变量：`Stations[6]`、`IdleNetwork`、`IdleTrips`、`SubSlots` 中坐标由 `Update-StationLayout`/`Update-DynamicOccupiedSlots`、摆件拖放回调修改（§7）。

---

## 7. 体检报告 P0-2 / P0-3 的仿真层正确做法（Go 设计建议）

### 7.1 现状根因（对照 HEAD 行号）

- **P0-2 穿桌**：
  - `Set-StationPathFromDoor`（537-541）与存档加载（619）及 `Update-StationLayout`（3918）只生成「门(455,360) → (seatX-78, seatY-6) → (seatX, seatY)」的**三段直线**，不检测任何桌子/摆件/墙壁；默认 6 站手绘 path（516-521）是离线人肉避障，新位置没有等价数据。
  - 座位/节点网络割裂：`idle_routes.json` 的所有 27×27 折线是静态写死的（§5.3）；`Start-IdleTrip` 起点 `node="s$i"`（2183）和 `Start-IdleReturn` 终点 `goal="s$i"`（2200）都用静态 `s0..s5` 坐标（665,356 等），与可拖动工位 `Stations[i].seatX/seatY` 无关；`visit0..5` 同为静态点，会停在旧位置；`Get-IdleDrinkRoute` 从 gateway 到 stand 追加的是无避障直线（1871-1872）。
  - 拖工位时不重算任何在途行程：`Update-StationLayout`（3914-3970）只改几何/路径/桌子/命中框/椅子/显示器/子鲸鱼基座数组，`PhaseStarts`、`IdleTrips`、在途 `points` 不变。在途 `in/out` 下一 tick 以 `(now-start)/新duration` 投影到**新路径同比例位置** → 瞬移；`return` 的完成点/目标仍是静态 `s{i}`，会走到旧桌位。
- **P0-3 在座元素滞后**：
  - 拖动鼠标事件（4287-4309、4202-4240）在 `MouseMove` 里直接 `Update-StationLayout`，只更新：桌图、命中框、空椅、overlay、`SubBaseX/Y` 与子鲸鱼图像 z（3930-3969）。**没有同步**：鲸鱼图位置、帽子图、bubble/dot、影子、子鲸鱼图像位置/阴影、聊天 visitor 气泡/emote、tooltip 锚点；这些要等下一次 40 ms 定时器 `Update-Simulation` 的渲染才按新 `Stations` 重画 → 拖拽帧里在座鲸鱼与桌子分离（40 ms+ 调度抖动）。
  - `Render-Seated` 的鲸鱼/帽子/bubble 位置是每 tick 由 `Stations` 现算的，所以根本上不需要“增量平移”；问题来自**状态与渲染缓存分离**：`Update-StationLayout` 想让同一帧一致却只改了一半对象。

### 7.2 建议：`GPlacementSlots` 作为唯一几何事实源

```go
type GPlacementSlots struct {
    Slots    [78]Point            // 292-371 的固定格，只读
    Props    map[string]PropGeom  // slot/x/y/flip + footprint(idx[])
    Stations [6]StationGeom       // desk/seat/seatZ/mon + footprint[9]/deskSlot/seatSlot
    Claims   map[int]TileClaim    // slotIdx -> {Station i | Prop id | FixedProp?}
    Nav      *NavField            // 当前可行走栅格/多边形 + 避障栅格(含 clearance)
}
```

- `RebuildLayout(intent)`：所有改动先复制旧 snapshot，在副本上原子修改 → 重算派生量 → 交换并发布新版本号。派生量至少：`Set-StationGeometry` 派生坐标；`Get-StationFootprintSlots` 3×3 格；`Update-DynamicOccupiedSlots`（`FixedOccupiedSlots`）；摆件足迹与 `Resolve-PropCollisions`；每站 `path/revPath/total/enterMs/exitMs`；驻留/子鲸鱼锚点；命中框。
- 静态默认值保留：工位未移动时保留 516-521 手绘 path（像素一致）；仅对移动后工位/新路径用寻路生成。
- 时长仍由 `total` 派生：`enterMs=total/240*1000`，`exitMs=total/100*1000`（644-645）。但**在途行程必须把 `points/total/startedAt/duration` 快照化**，不能再每 tick 用 `Stations[i].path`+`PhaseStarts` 倒推位置（否则布局变更即瞬移）。

### 7.3 门到工位路径生成

1. 建 `NavField`：可行走区域 = 办公室地板（用背景 alpha/地板多边形离线栅格化，或复用生成 `idle_routes.json` 的同一 A* 脚本），所有坐标原生像素；避开：墙体/家具背景非地板、每站桌子占地（至少 3×3 格 + 桌子/椅子的地面接触，等价于现有 footprint 声明）、每个可见摆件的 footprint、以及安全边距 `clearance>=2px`（与 `generated` 字符串一致）。门洞 `(455,360)` 为入口。
2. `Route(from,to)`：A*（8 邻域，禁止穿角；代价优先路径长度，可选再平滑）→ 折线点列 `[from,…,to]`。缓存 `(fromNode,toNode,layoutVersion)`。
3. 工位 `i`：`DoorToSeatRoute[i] = Nav.Route(door, seatAnchor_i)`；`Stations[i].path` 用它；`revPath=reverse(path)`；`total=Σseg`；`enterMs/exitMs` 按上式。默认位置未改时用原手绘 path（可选：对比 A* 长度，默认站不走 A*）。
4. 回程/进站走同一 route：`in` 用 `DoorToSeatRoute[i]`；`out` 用其逆序。`out` 方向 `Test-MovesLeft(revPath...)` 自动得到面向门。
5. 建路时把 `(455,360)` 作为显式端点；`Nav` 瓦片与 `PlacementSlots` 的 78 个地面锚点保持同一坐标空间。

### 7.4 拖动事务（松手提交）与需重算的状态清单

建议两阶段：**拖动中**只更新 Ghost/吸附高亮（`Find-NearestStationAnchor(i, wantX, wantY)` 在通过 `Test-StationAnchor` 的 78 格中选最近；`Test-StationAnchor` 3988-4028 的约束全部保留并基于 `GPlacementSlots`：边界 284..1080/360..684、桌/椅包围盒、门净空 dist≥165/150、与它桌 |dx|<150&&|dy|<82 禁止、9 格 footprint 完整、不与他站/可见摆件 footprint 重叠）；**松手**或吸附变化时一次提交 `CommitStationMove(i, slotIdx, nowMs)`：

1. 校验候选合法；在副本上 `Set-StationGeometry` + `Update-StationLayout` + `Update-DynamicOccupiedSlots` + （如需要）`Resolve-PropCollisions`；重算新 `path/total/enterMs/exitMs/revPath` 与 `Nav`（或延迟到有路线查询）。
2. **逐类重算/重锚在途状态**（核心）：
   - 座位 `in` 行走：取当前位置 `cur=PointAt(oldPath, oldTotal, (now-oldStart)/oldEnterMs)`；新路径 `newPts = Nav.Route(cur, newSeat)`（前面补 `cur`，避免瞬移与穿桌），`newTotal=PathTotal`，`PhaseStarts[key]=now`，但**该座位的行走改用独立记录 `Walk{points,total,startedAt,duration=newTotal/240*1000}`**（或保留在 `PhaseStarts` + 每相位 duration 表，推荐前者）。若 `cur` 已在旧路径终点则退化为 `Nav.Route(seatOld,newSeat)`。
   - 座位 `out` 行走：`cur=PointAt(oldRevPath,…)`；`newPts=Nav.Route(cur, door)`；`startedAt=now`，`duration=newTotal/100*1000`。若本身是 linger 超时兜底的 `out`（没有在途），直接以新 `revPath` 起步。
   - 离岗 `return`：`cur=Get-IdleTripCurrentPos(i, now)`；`newPts = Nav.Route(cur, newSeatAnchor_i)`（或把 cur 接到最近网络节点后拼 `Nav route(node, s_i)`）；`startedAt=now`，`duration=max(150, total/170*1000)`；`trip.points/total` 更新；`activity` 仍为 return。
   - 离岗 `away`：判断 trip 当前活动：
     - `mode` 为 `walk`（去 wander/visit/drink/nap）：仅当其 `points` 折线穿过**新**障碍或目的地依赖被移动工位时需要改：wander/nap 目的地为静态节点，可保留剩余段；但若剩余折线进入新工位/摆件占用区，应 `cur→(原 destNode)` 用 `Nav.Route` 重算（`destNode` 逻辑键保留，`points/total/startedAt/duration` 更新；`node` 仍是起始逻辑节点，到达时赋 `trip.node=destNode`）。`drink_water`：重新 `Get-IdleDrinkRoute(trip.node, facilityId)`（设施未动则通常不变；若新工位挡住 gateway→stand 直连段，需对这段也走 `Nav`；将 `Get-IdleDrinkRoute` 改为 `Nav.Route(fromNode, gateway)` + `Nav.Route(gateway, stand)`，再去重拼接）。`chat`：若 `chatTargetSeat==i`（被移动的正是聊天对象），目的 `visit_i` 变了 → 取消/改派：重新走 `Start-IdleNextDecision`（`mode='walk'`→可先 `Hide-IdleChatBubble`，清 chat 状态后重新选目标），或让 visitor 先走回最近节点再重决策。
     - `mode` 为 `stay`：`drink_water` 的 `stayAt` 是设施 stand（不随工位变，除非新工位与 stand 重叠则由摆件碰撞/合法性约束排除）；`nap_lounge` 的 `stayAt` 是静态 nap 节点（若被新工位占用，提前结束并重决策）；`chat` 且 `chatTargetSeat==i`：把 `trip.stayAt` 及 `points[last]` 重锚到新 `visit_i`（建议 `visit_i = station.seat + 席位相对偏移`），若不可达则结束 chat 并 `Start-IdleNextDecision`；其它座位的 chat 不受影响。
     - `mode` 为 `look`/`wake`：`stayAt` 是静态节点或 `visit_i`；若停在旧 `visit_i` 且目标为 i，则同 chat 处理；否则仅当节点被新工位覆盖时需要迁移到最近可行走点。
     - `mode` 为 `leave`：目的地是 `door`（静态）；若剩余折线穿新工位/摆件 → `cur→Nav.Route(cur,door)`，`startedAt=now`，`duration=max(90,total/150*1000)`。
   - `IdleTrips` 的**逻辑网络节点**：`s0..s5` 改为动态 `StationNodePos(i) = newSeatAnchor_i`（或定义每站固定偏移的 idle anchor）；`visit0..5` 改为 `VisitPos(i) = stationAnchor + 每席偏移`（当前默认数据 visit−seat 各席不同：v0(-40,-11), v1(-39,-13), v2(-38,-16), v3(-23,+17), v4(-13,+14), v5(-36,+12)，建议迁为配置表；若该点被占则取最近可行走点）。`loop*/nap*/door` 保持静态坐标。**不要只改端点坐标而继续用旧折线**（旧折线会穿过新工位）：Go 版应让所有网络边查询走 `Nav.Route(nodePos(from), nodePos(to))` 的缓存（布局版本+两端变化才失效），或在提交时仅失效/重算涉及 i 的行列（s_i、visit_i 与所有起点），并重算包含新障碍的边；首次可保留 `idle_routes.json` 折线作为「默认布局预烘焙缓存」，布局变动后回退 A*。
3. **在座/停留渲染同步**：
   - 最佳：`Render(frame, now)` 完全由 (`Seats`,`IdleTrips`,`Stations`,`GPlacementSlots`) 每帧重算，不保留可漂移的精灵坐标缓存；拖动提交后请求一次立即绘制（或下一 vsync 与桌面坐标同帧更新），从而 seated 鲸鱼/帽子/影子/气泡/dot/overlay/子鲸鱼全部同帧跟随；mouse move 期间也持续以同一 now 重绘。
   - 若必须保留增量缓存：提交事务内同步更新 `WhaleImgs[i]`、`HatImgs[i]`、`ChairImgs[i]`、`OverlayImgs[i]`（视 seat/mon）、`BubbleImgs[i]`、`DotImgs[i]`、`WhaleShadows[i]`（seated 时隐藏）、所有 4 个 `SubImgs/SubShadows`（含其 `from/to` 已在途的像素位置与 z）、以及一切 `chatTargetSeat==i` 的 visitor 的 `ChatBubbles/ChatTexts/ChatEmoteImgs`（锚点与 `chatFlip`）；`HitBoxes[i]`、tooltip 命中同步。不要只平移鲸鱼（hat/bubble/sub 会脱节）；不要等到 40 ms timer。
4. `Update-DynamicOccupiedSlots`（或新 `RebuildLayout`）；`Save-StationPositions` 写 `workstations_v1.json`；`SlotTarget=-1` 清理装修高亮（4302-4312）。
5. 日志 `"station moved id=$i desk=…"`；重置工位（4098-4109）同理：6 站全部几何恢复默认→重建→一次提交并保存。摆件拖动（P0 相关联动）：`Sync-IdleDrinkTrips(facilityId, now)` 当前只处理 `activity=='drink_water'` 且 `facilityId` 相同的 trip：`mode=='walk'` 时从 `trip.node` 重新规划（`startedAt=now` 会让鲸鱼回到本段起点，属于同类瞬时跳变，Go 版应改为从当前像素位置 `cur` 出发 + `Nav.Route(cur, newStand)`）、`mode=='stay'` 时更新 `stayAt` 与 `points[last]`（1903-1925）；设施移动还应使导航缓存失效（若挡路）。

**“离岗 idle 路径节点是否受工位影响”结论**：`s0..s5`（离岗起点/回程目标）与 `visit0..5`（闲聊站位）必须随工位动态重算；`loop0..9`、`nap0..2`、`door` 为纯地板静态点，不需要随工位移动，但连接它们的预烘焙折线在工位移动后可能失效（新桌/椅/新 3×3 占位压到旧路线），必须用当前 `Nav` 重新校验/重算受影响的边与在途腿；`water` 节点已退役，饮水点由设施 `PropState+interact` 实时决定（`Get-StandPoint`），在途饮水 trip 在设施拖放后由 `Sync-IdleDrinkTrips` 重定向。

---

## 8. 随机性 / 确定性测试接口建议（Go）

### 8.1 保留原语义

- 所有「随机」都已是**纯函数**：`roll(sessionID, serial, step, salt) = uint32LE(SHA1(sessionID+"|idle|"+serial+"|"+step+"|"+salt)[0:4]) / 2^32`。Go 默认实现 `LegacyHashRoller` 即可与 PowerShell 逐位一致；不要用 `math/rand` 替代，否则选择序列、人格、帽子、座位都会漂移。
- `seat(id)=uint32LE(SHA1(id)[0:4])%6`；`hat(id)=…%12`；`personality(id)=…(id+":personality")%4`；全部小端。
- 任何排序/枚举必须确定：节点并列（`Get-IdleNearestNodeKey`）在 Go 里按 `idle_routes.json` 键的固定顺序（建议字典序）取最小距离，原 PS 的哈希表顺序不保证；`targets` 按座位 0..5；`activityKeys` 固定；`PropOrder` 固定；session 分配按状态文件顺序。
- 时间相关：仿真只依赖注入的 `nowMs`；其中 `walk_idle` bob、fidget、环境粒子、帧动画用 `now` 的实数运算；所有位置/缓动公式按本文频率逐项复刻，避免用整型取模导致的 ±1 帧差。

### 8.2 接口设计

```go
type Clock interface { NowMs() float64 }          // 生产：Stopwatch(ms)+ClockOffsetMs；测试：FakeClock 可 Set/Advance
type Roller interface { Roll(sessionID string, serial, step int, salt string) float64 }
type Engine struct {
    Clock Clock
    Roll  Roller
    // 可注入：Nav 寻路器、文本测量（气泡高度）、进程存活检查、Logf、随机种子(可选)
}
```

- `Engine.Step(nowMs float64)` 对应 `Update-Simulation -NowOverride`；`Engine.ReadState(raw []byte)` 对应 `Read-StateFile`（分层的 `StateSource` 便于单测签名/变化检测与容错）；实际运行 `Ticker(40ms)` 调 `ReadState` → `Step(Clock.NowMs())`。
- 调试 CLI 参数等价保留：`-DebugNowMs/-DebugTravel/-DebugLeaveAtMs/-DebugIdleAfterMs/-DebugIdleWorkingIds/-DebugDecorMode`，映射为 `Harness` 驱动（§1.1 流程），输出同尺寸 PNG 作为回归截图。建议 Go 直接提供 `--state-file --bridge-url --instance-id --host-pid --assets-dir --log-file` 与同名 `--debug-*`。
- 可测性扩展（不改变默认行为）：
  - `-Seed`/`Options.Seed uint64`：仅当非 0 时启用替代 roller（如 `splitmix64` 以 `SHA1(id+"|idle|"+serial+"|"+step+"|"+salt+"|"+seed)` 混合）；默认 0 = legacy hash，保证测试与旧版一致。保留 `salt` 维度使每个决策点可独立定位。
  - `Engine.Snapshot()` 导出纯数据状态（Seats phases、PhaseStarts、Cooldown、IdleTrips 全字段、SubSlots、DoorMode/Frame、QueueBadge、Deferred actions）供断言与调试；`LoadSnapshot` 支持回放。
  - 把布局事务 `CommitStationMove`、`CommitPropMove` 暴露为纯函数 `(layout, events, now) → (newLayout, stateChanges)`，便于表驱动测试。
- 建议黄金向量（PowerShell 原版实测，小端 SHA1）：
  - `seat`: `session-demo-0→0`, `idle-demo-0→3`, `idle-demo-1→3`, `idle-demo-7→4`, `idle-demo-13→5`, `s0→1,s1→2,s2→2,s3→3,s4→3,s5→5,s6→0`, `work-0→4,work-6→2`, `new7→5`。
  - `hat`: `idle-demo-0→9`, `idle-demo-1→3`, `idle-demo-7→10`, `idle-demo-13→5`, `new7→11(none)`, `session-demo-parent→7`。
  - `personality`: `idle-demo-0→sleeper`, `idle-demo-1→homebody`, `idle-demo-7→explorer`, `idle-demo-13→hydrator`, `s0→hydrator,s1→homebody,s2→sleeper,s3→homebody,s4→homebody,s5→hydrator`。
  - `roll('idle-demo-0', serial=1, step=0, salt)`：`budget=0.300353564`, `energy=0.378571607`, `thirst=0.386147627`；`activity` step0=0.446545031, step1=0.829992768, step2=0.946102127, step3=0.625882609。
  - 需求漂移：`energy .70, thirst .40, needsAt 1000` → `now=11000` 得 `energy≈0.635, thirst≈0.475`（测试 447-450）。

---

## 9. `tests/pet-tests.ps1` 中可迁移的行为断言

> 注意该测试 `$petc = pet/desktop-pet.ps1`（旧单文件），因此直接 `Get-FunctionText` 多数来自旧脚本；但 `tests` 的期望值对模块版同样有参考意义（模块版已同步部分常量）。模块版差异：`PlacementSlots` 78 格（旧测试断言 14 格）、水机/咖啡机尺寸与 defaultSlot 已变（旧测试 36×52/scale2.9/slot5/slot2 vs 模块版 68×126/scale1.0/slot8/slot27）、渲染输出模块版 1039×756（旧测试 940×688）——这些旧断言不可直接搬。

可复用的核心断言：
1. **主题**（102-118）：日期边界全表（含 `2027-02-12/16→valentine`、`2027-02-11/17→lunar_new_year`、`2026-02-15→valentine`、`2026-09-22..28→mid_autumn`、`2027-02-06..20→lunar_new_year` 含春节窗口；`2026-12-18..27→christmas`；`10-25..11-02`；`03-20..04-15`）。
2. **帽子**（120-138）：`Get-HatIndex` 对 400 个 id 确定且 12 类全覆盖；`HatNames[8]=rabbit_ears,[9]=heart_band,[10]=sakura_pin,[11]=none`；`HatFrameDeltas` 每动画条目数=帧数（140-150）。
3. **子鲸鱼配置**（152-177）：5 个动画行/列起点：enter_run(row0,col0), typing(row1,col0), done(row2,col0), waiting_approval(row2,col2), exit_run(row3,col0)；`SubFloorOffsets` 4 项且 |x|≤60, y≤50；`SubDoneMs=1500, SubEnterSpeed=280, SubExitSpeed=180, SubEntrance=(455,360)`。
4. **座位逻辑**（188-222）：7 个 active、未水合 → 6 个 `at`，第 7 个等待；已水合时等待者不扰动 6 个在座；无等待者时变为 idle 的座位 `linger`；有第 7 个等待时刚 idle 的座位立即 `out`、等待者不立刻入座且另 5 个保持 `at`；离场完成后（座位 null）第 7 个以 `in` 进入，其它座位 id 不迁移。
5. **人格与网络**（224-279）：`idle-demo-0/1/7/13` 覆盖 4 人格；`IdleAnims` rows walk_idle0/drink_water1/nap_lounge2；`idle_routes.json` `version 3.3`、27 节点、27 源×27 目标全连接、每条 ≥1 点、末点=目标节点（±2）；`loopKeys` 10、`napKeys` 3；`nodes.water=(1071,511)`、`visit5=(587,631)`。
6. **驱逐优先级**（281-328）：构造 6 座 `away(idle) / linger(since500) / at(done) / 3×at(running…)` + 第 7 个 `new7 running`：先驱逐 away→out，linger 与 done 座保留；无 away 时先驱逐 linger；只有 done slacking 时驱逐该座；六座全 running 时无人被驱逐、第7个仍等待。
7. **Idle 加权链**（360-413）：四人格 weights 精确字符串（.52/.17/.12/.19 等）；120 serial 分布门槛 `wander>15, drink>8, nap>5, chat>5`，explorer wander>chat，hydrator drink>wander，sleeper nap>wander；同 id+serial+step 复现、不同 serial 不同；40 次连续选择非 wander 不立即重复。
8. **需求/情绪**（415-457）：`Update-IdleNeeds` 漂移、饮料/打盹/聊天恢复公式；`chat_respond` 动画 `seated_look_around`；`idle_yawn→seated_yawn_stretch`；`idle_sip→seated_sip_cup`；标签；nap 不额外叠 'z z' 文字。
9. **Idle 扩展动画**（459-508）：`IdleExtraAnims` 4 项（wake_stretch/chat_talk/chat_listen/curious_look 各 4 帧）；`SeatedFidgetAnims` 3 项各 4 帧；`IdleHatOffsets['nap_lounge'][1]=30`、`wake_stretch[1]=27`；`Render-SneakOutAt` 用 `sneak_out` 帽子偏移并随 opacity 淡出。
10. **门/离场**（511-540）：`IdleTrips` 的 leave 且距门 ≤190 触发；departing 鲸鱼剩余 ≤34px 才淡出；不存在 `p<0.8` 整段消失。
11. **对话数据**（542-571）：≥13 组；每组 4 或 6 句（6 句组 ≥3）；who 偶位 visitor/奇位 target；text 非空且长度 ≤8；emote 必填且 ∈ 8 种白名单；组间不重复；防连续同组 `(idx+1)%13`；样例文本存在。
12. **端到端渲染**（722-771，旧脚本）：活动子鲸鱼与无子基线差异 >200 像素；payload 只有 `done` 子代理时与无子基线完全相同（不把过时 done 当打盹）；移除子代理后 500 ms 仍见（done 阶段），2500 ms 仍在（exit 阶段），4500 ms 后与无子基线逐像素相同；6 个 running+第 7 个 running 时比 6 个多出 >200 像素（`+1` 队列徽章）。模块版复刻时需生成等价黄金截图（并注意模块版窗口/输出尺寸不同）。

---

## 10. 并行工作树增量（写作时观测，2026-12-23 18:30，供合并参考）

编写本文期间 `pet/desktop-pet-modular.ps1` 工作树由 4501 行变为 4603 行（`git diff --stat`: +105/-3，未提交，非本文修改）；其改动正是对 §7 的局部修补，迁移时请以最终合并版为准并复核以下点：
1. `Get-IdleNodePoint` 对 `^s([0-5])$` 返回 `Stations[i].seatX/seatY`；`Get-IdleRoutePoints` 每次读取把折线首点/末点替换为动态节点坐标；`Get-IdleNearestNodeKey` 改用 `Get-IdleNodePoint`。→ 只改端点，**中间折线仍是旧布局烘焙的**，仍可能穿过移动后的工位/摆件。
2. `Update-StationLayout` 新增 `prevWalkProgress`：按旧 enterMs/exitMs 计算当前比例，重新设置 `PhaseStarts[key]=nowSync - prevProgress*newWalkDur`。→ 仍保持「同比例投影」，世界位置会跳到新路径的不同点；未从当前世界位置重新寻路。
3. `Update-StationLayout` 末尾对 `return` 直接用 `[当前位置, 新 seat 节点]` 两点直线替换 `trip.points` 并重置 `startedAt`。→ 仍可能直线穿桌；且未处理 away 中 chat/visit/drink/leave 及全网络边失效。
4. 新增「在座/linger 同步平移」：对可见的 `WhaleImgs[i]/HatImgs[i]` 及 `BubbleImgs[i]/DotImgs[i]` 按 `(newSeat-oldSeat)*S` 增量平移并更新 z。→ 未覆盖 `SubImgs/SubShadows`、chat visitor 的气泡/emote、影子及 `from/to` 目标；增量平移在「布局已先变而图像未按旧布局渲染过」时依赖旧坐标，不如每帧纯渲染可靠。
5. 该 diff 还移除了文件头 UTF-8 BOM（首行 `param(` 前无 `EF BB BF`）并在 `Update-PropVisual` 补了影子宽高；与仿真规格无冲突，但 BOM 是旧测试 `pet script has valid BOM` 的检查项，合并时注意。
6. 本文 §1–§9 的行号/行为均按 HEAD `bee4e53`（4501 行）记录；若最终以工作树为基线，请把上述改动并入 §7 后再冻结规格。

---

## 11. Go 结构体字段清单（从本文可直接落表）

- `Config{StateFile,BridgeUrl,InstanceID,HostPID,AssetsDir,LogFile,Debug…}`。
- `StatePayload{InstanceID,HostPID?,BridgePort?,Sessions []Session,InputFocused bool,UpdatedAt}`；`Session{ID,Title,State,UpdatedAt float64,Subagents []Subagent}`；`Subagent{ID,State}`。
- `Point{X,Y float64}`；`SessionItem` 同 Session；`Seat{ID string, Phase SeatPhase, Since float64}`；`Station{DeskX,DeskY,SeatX,SeatY,SeatZ,MonX,MonY float64; Path,RevPath []Point; Total,EnterMs,ExitMs float64; FootprintSlots []int; DeskSlot,SeatSlot int; DefaultDeskX,DefaultDeskY float64}`。
- `IdleTrip{SessionID,Personality string; Serial,Step,SeatIndex,ChatTargetSeat,ChatScriptIndex,ChatLineCount int; ChatStartAt,LastChatScript? (`LastChatScript int`),Energy,Thirst,NeedsAt,StayStartAt,TripStartAt,StartedAt,BudgetMs float64; Node,DestNode,Activity,LastActivity,FacilityID string; Points []Point; Total,Duration float64; Mode string; StayAnim,StayLabel string; StayAt *Point; StayUntil float64; LookUntil,WakeStartedAt float64}`。
- `SubSlot{ID,Phase,State string; StartedAt,FromX,FromY,ToX,ToY,Duration float64}`。
- `SimState{Seats [6]*Seat; Sessions []*SessionItem; SessionByID map[string]*SessionItem; ActiveIDs []string; InputFocused,StateLoaded,Hydrated,SubBootstrapTick bool; PhaseStarts map[string]float64; Cooldown map[string]float64; IdleTrips map[int]*IdleTrip; IdleTripSerials map[string]int; SubSlots map[int]*SubSlot; DoorMode string; DoorSince float64; DoorFrame int; QueueBadgeText string; QueueBadgeVisible bool; LastTickMs,LastHostCheck float64; LastStateSig string}`。
- 常量：§0/§2/§5.1 全部明文（`CooldownMs=20000, SubDoneMs=1500, SubEnterSpeed=280, SubExitSpeed=180, IdleWalkSpeed=115, IdleLeaveSpeed=150, IdleReturnSpeed=170, IdleWakeMs=800, IdleChatLineMs=1700, S=0.25, W=259.75, H=189, WhaleScale=4.4, EffectSize=16, EffectScale=3.5` 等）。
