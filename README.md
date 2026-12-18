# 鲸鱼工位 · Whale Desks

[![DeepSeek Harness](https://img.shields.io/badge/DeepSeek%20Harness-plugin-4c6ef5)](#安装)
[![Windows](https://img.shields.io/badge/platform-Windows-0078d4)](#运行环境)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

一个住在 DSH（DeepSeek Harness）窗口之外的**无边框像素鲸鱼办公室桌宠**。它不占任务栏、不挡透明处的鼠标点击；六只小鲸鱼坐在会旋转的办公椅上，实时显示你最关心的会话有没有在干活、在等你审批，还是已经完工但还没看。每只鲸鱼按会话 ID 戴一顶专属帽子，还带着自己的小跟班（子代理小鲸鱼）；鲸鱼进出时，玻璃门会滑开并洒下一道走廊光。

A borderless pixel-art whale-office desktop pet for DeepSeek Harness on Windows. It lives outside the DSH window, shows live session states on six swivel-chair workstations, opens a sliding glass door when whales come and go, and quietly sneaks out after you've read a finished session.

![鲸鱼工位桌宠预览：像素鲸鱼在办公室里工作、等审批、摸鱼、溜走](docs/preview.png)

> **版本说明**：插件代码版本 **0.4.3**；美术素材来自 **DSH Pixel Whale Office Assets v2.1.0 + v2.2.0 补充动作/表情包 + 节日背景 v2.4**（由 Gemini 协助生成）。素材版本和代码分开记。

## 它能做什么

- **不嵌在 DSH 里**：独立的桌面顶层窗口，靠**逐像素 alpha 分层窗口**按办公室轮廓呈现（v0.1.4 起，不再用 1 位 `SetWindowRgn` 硬裁），没有矩形底板和标题栏；边缘保留素材自带的抗锯齿过渡，不会一圈毛刺，透明处仍可直接点到后面的窗口。
- **六只鲸鱼实时映射会话状态**
  - 正在运行：坐进朝桌的旋转椅里敲键盘，显示器滚动青色代码行；
  - 等你审批／回答／处理：转椅转过来面对你、举小手，红色感叹号和琥珀色提示屏；
  - 已完工但还没看：和椅子一起左右摇摆，戴墨镜、端白咖啡杯，显示器上玩贪吃蛇追红苹果；
  - 看完了，正在“玩一会儿”：转椅轻转、眨眼、飘音符，默认 20 秒（你聚焦在聊天输入框时计时暂停）；
  - 玩够了：按会话 ID 哈希的“下班性格”各玩各的——`wander` 沿 6 个休息点溜达、`drink_water` 去饮水机接水、`nap_lounge` 找 3 个打盹点之一蜷着睡、`leave_door` 沿原路从大门溜走；新消息一到会立刻走回自己的工位继续敲键盘。
- **真的会开的门**：有鲸鱼赶来或离开时，右侧玻璃门扇滑开（半开→全开，带走廊光），确认完全打开后才让鲸鱼从门洞通过；所有在途鲸鱼都进出完，门再缓缓合上。
- **点击、拖动和提示**：点鲸鱼在 DSH 里打开对应会话并前置窗口；拖动办公室可移动并记住位置；悬停鲸鱼有“状态 · 会话标题”提示；右键可“回到右下角”或“退出桌宠”。
- **稳定又讲义气的工位（v2.1 抢占规则）**：按会话 ID 的 SHA-1 稳定分配首选工位；原座位被别的鲸鱼占了就顺延找空位。第 7 个活跃会话到来且六席全满时，按优先级腾位：**外面闲逛／接水／打盹的（away）→ “玩一会儿”缓冲中的（cooldown）→ 完工未读（done/failed 的 slacking）**；正在敲键盘或等审批的不会被赶。腾出的席位要等旧鲸鱼离场后才交给新鲸鱼；六席全在干活时，新来的安静等待，并在推拉门旁显示 **`+N` 琥珀色排队角标**。
- **会自己走对方向**：后来居上的鲸鱼沿路径向左走时自动水平翻面，不会再看到倒车出场。
- **节日限定办公室（v2.0）**：默认自动按日期换主题——圣诞（12/18–12/27，彩灯、花环、雪天、圣诞树）、万圣节（10/25–11/02，紫橙灯串、蛛网、蝙蝠、南瓜灯）、春节（农历腊月廿八到正月十五，红灯笼、福字、金桔树）、其余时间默认办公室。右键 → **主题** 可以手动切换（自动／默认／圣诞／春节／万圣节）并记住选择。
- **按会话发帽子（v2.0）**：8 顶帽子 + **素颜（不戴帽子）** 共 9 种造型，按会话 ID 哈希固定分配（圣诞帽、瓜皮帽、女巫帽、皇冠、竹蜻蜓、安全帽、厨师帽、嫩芽、none）；同一会话每次回来都是同一造型，打字、等审批、摸鱼、玩一会儿、跑进跑出都逐帧跟着鲸鱼头部的上下弹动/左右摇摆移动（向左走时一起翻面），不会固定悬在原地。
- **子代理小鲸鱼（v2.1 新骨骼）**：父会话正在跑的子代理会变成最多 4 只小鲸鱼，**贴着父鲸鱼自己的工位脚边**坐着（偏移 ±56 原生像素内）。新派发时从门口以 280px/s 小跑进场（`enter_run`），工作中用 30° 轴测角度敲发光小笔记本（`typing`），等审批举红 `!`（`waiting_approval`）；完工后先开心地合上电脑打个 1.5 秒的小盹（`done`），再以 180px/s 沿 `exit_run` 朝大门 `(455,360)` 跑走并淡出，退场途中门会打开。父鲸鱼移动/离席时立即收起。
- **闲置出门自由串联（v0.2.0）**：缓冲结束且没有第 7 个会话等位时，鲸鱼按 `SHA1(sessionId + ':personality') % 4` 绑定 4 种性格：**闲不住 explorer／水搭子 hydrator／瞌睡虫 sleeper／恋家鲸 homebody**。性格决定行动权重（闲逛 / 接水 / 打盹 / 找同事聊天），每次决定用 `sessionId + 本次出门序号 + 步数` 的哈希做可复现的伪随机，所以同一只鲸鱼不同趟也会换顺序，而不是一直只做一件事；接水/打盹不会立刻重复。比如水搭子会接水 → 逛到别的安全点位 → 打盹 → 再逛；每次打盹/喝水都有随机停留时长。每趟出门有看性格的耐心预算（约 40–115 秒，叠加会话哈希）；预算花完还没有新活，就沿安全路线走向门口、在最后 25% 淡出并释放工位，彻底“跑路”。会话重新开工时（哪怕它正在打盹或去门口路上）就近取安全网络最短路线回工位。第 7 个活跃会话到来时，在外面闲逛的鲸鱼仍会被优先收回腾位。
- **找干活的同事聊天**：闲置鲸鱼会按权重走到另一只**正在干活（running/approval/question/waiting）**的鲸鱼桌边侧面（`visit0..visit5`，不挡桌/不叠人），用像素字体气泡轮流说四句台词，如「你在干嘛呢？」→「忙着呢，别吵」→「等会吃啥？」→「等忙完再说」；共 3 套对白按会话哈希选。对方离席或不再干活会提前结束聊天。对话气泡底部带小尖角，始终指向当前说话的那只鲸鱼；同时支持多只访客各用一个。
- **安全路线网络（v0.2.0）**：`pet/idle_routes.json` 升级为 27 个地板节点的全连接网络（6 工位 + 饮水机点 + 3 打盹点 + 10 个闲逛景观点 + 6 个聊天站位 + 门口），离线用办公室背景深色地板掩码做 A\*（2px 净空）并简化成折线；任意两节点之间都有直连最短安全路径，路线只走地板，不会踩到别人桌子。**接水点已从 `(1032,488)`（圣诞树/金桔树/南瓜灯的位置）挪到饮水机正前下方的地板 `(1071,511)`（从 loop4 `(930,550)` 沿经人工逐像素核对的地板走廊走到树下沿，不踩桌角）**，饮水动画不再和节日装饰打架。
- **生命感升级（v0.3.0）**：
  - **身体驱动**：每只外出的鲸鱼带有隐藏的体力与口渴值（由会话 id + 趟数哈希初始化）。走路会慢慢消耗体力、增加口渴；接水真正解渴、打盹恢复体力、聊天只耗一点点。选下一步时用 **性格基线 × 当前身体状态** 加权：越渴越想去喝水，越累越想打盹，精力足又不太渴时更爱闲逛或找同事聊天。因此会自然出现“逛累了去喝水 → 解渴后闲逛 → 犯困打盹 → 睡饱醒来继续逛”的因果链，每次随机仍可按会话+趟数复现。
  - **落地阴影**：主鲸鱼上下班跑动、闲置鲸鱼走路/聊天/喝水/打盹都会在脚下画一团柔和的径向渐变椭圆影子（随淡出一起变淡）；每只子代理小鲸鱼也有小投影，不再像贴图浮在半空。
  - **小动作与表情**：闲置鲸鱼走路/聊天时有轻微上下颠动（不改变脚点与安全路径）；打盹素材本身已自带 zZ，不再额外叠加文字（v0.3.1 修正）；睡醒后用 v2.2 的 `wake_stretch` 伸懒腰 0.8 秒再起身；接水时旁边漂 `咕噜咕噜`。聊天气泡错开排布，同一目标同时只接待一位访客；工作鲸鱼轮到回话时会暂停打字、换成放松的 `chat_respond` 姿态（复用现有帧，帽子继续跟头），说完再继续敲屏幕。
- **v2.2 素材接入（v0.4.0）**：
  - **闲置补充动作表** `whale_idle_extra_spritesheet.png`（160×160，4×4 格，每格 40×40）：`wake_stretch` 睡醒伸懒腰（一次性 0.8 秒）、`chat_talk` 站着说话、`chat_listen` 歪头倾听、`curious_look` 到景观点后东张西望 0.7–1.6 秒再决定下一站。
  - **工位小动作** `whale_seated_fidget_spritesheet.png`（160×120，4×3 格，40×40，已含转椅）：`seated_look_around` 用于工作鲸鱼回话时暂停打字；`seated_yawn_stretch`、`seated_sip_cup` 让空闲坐在工位的鲸鱼在 24 秒周期里偶尔打哈欠/捧杯喝水（帽子继续跟着头动）。
  - **补充表情** `effects_extra_spritesheet.png`（128×16，8 个 16×16 图标）：聊到相应台词时在说话者旁边显示愤怒青筋/汗滴/问号/省略号/爱心小图标。
  - **环境微动** `office_ambient_extras.png`（64×16）：饮水机水桶气泡 2 帧浮动 + 3 颗柔和浮尘缓慢漂移，使用独立画布层，不挡鼠标。
- **节日背景 v2.4（v0.4.0）**：更新 `office_bg_christmas.png` 与 `office_bg_lunar_new_year.png`（1344×756 → 940×688 镂空切图）；圣诞树/金桔盆栽移到左下角，饮水机与右侧走道完全露出来，旧版“树挡住接水鲸鱼”的问题从美术源头解决。`lib/assets` 同步为 16 张内容哈希 PNG（12 张基线 + 4 张补充，节日背景换成 v2.4 哈希）。
- **v0.4.1 修复**：
  - **外出也戴帽子**：闲置鲸鱼不再隐藏帽子；走路、接水、打盹、聊天、醒来伸懒腰、东张西望以及溜出办公室都按各自帧的头部位置戴着原来的哈希帽子，左右翻转时镜像并跟着走路的 2.4px 轻颠，离场淡出时帽子和鲸鱼一起渐隐；无人格帽子（none）照常不显示。
  - **溜走会开门**：闲置鲸鱼走到离玻璃门约 190px 时 `Update-DoorAnimation` 开始开门，关门等它真正穿过门框后才触发；同时把原先从路程 80% 就开始的“半路隐身”淡出改为到门口最后 34px 才渐隐，不再像走一半凭空消失。
- **v0.4.2 睡帽贴合修正**：`nap_lounge` 的鲸鱼是横躺的，亮蓝头部顶在源像素 y=22（站立/走路是 y=18），原先沿用 sneak_out 的 y=18 偏移会让帽子悬在头上方约 9–13px。把打盹帽子下移到 `(0,30)`，`wake_stretch` 首帧（头顶 y=21）下移到 `(0,27)`，仍按帧跟随头部起伏，帽子底沿贴住睡着的头。
- **更多聊天台词（v0.4.3）**：聊天台词库从 3 组扩到 **13 组**，共 58 句；除了原来的日常斗嘴，新增咖啡续杯、周末看海、找 bug、排队看报错、借外套、新同桌小鲸鱼、午饭选择、加班下班、需求通过的好消息、记得喝水等 4 句或 6 句的小对话。每句自带对应的小表情（问号/省略号/青筋/汗滴/爱心/闪光/感叹号/水滴），6 句对话会完整演两轮来回；同一只鲸鱼连续找人聊天时不会立刻重复上一组。
- **紧凑平铺菜单（v0.1.9）**：WPF 的自绘 `MenuItem` 模板去掉图标列，`ContextMenu` 换成只含 `ItemsPresenter` 的扁平淡框模板并移除默认分隔线，菜单左侧不再残留白色空栏或竖条印子；主题子菜单仍保留。
- **像素风 UI（v0.1.6）**：随包附带 OFL 许可的 **Fusion Pixel 12px Proportional SC**（`pet/fonts/…ttf` + OFL 文本）；右键菜单、主题子菜单、悬停提示条、托盘菜单和 `+N` 排队角标统一用像素字体，`Display + Aliased` 渲染保持点阵边缘。字体缺失时自动回退系统字体。**v0.1.7** 主题子菜单改用标题前的单个 `*` 标记当前项（去掉 WPF 复选框列）；**v0.1.8** 修掉真正根因：PowerShell 变量名大小写不敏感，原来的遍历变量 `$themeChoice` 与 `$script:ThemeChoice` 实际是同一个变量，导致每一行都等于“当前主题”，现在改用 `$choiceKey`，只有当前主题那一项带 `*`。**v0.1.9** 换成自绘紧凑 `MenuItem` 模板（`pet/menu-template.xaml`，无图标列）和扁平的 `ContextMenu` 模板（`pet/context-menu-template.xaml`），去掉系统模板在菜单左侧保留的白色图标列空栏/竖条印子；默认分隔线也移除了，主题子菜单、悬停高亮与点击逻辑保留。
- **托盘入口（v0.1.7）**：右键菜单的「收起桌宠（托盘）」把窗口藏到系统托盘，不退出进程；点托盘小鲸鱼图标（或右键 →「显示鲸鱼工位」）随时重新打开。要彻底退出请用托盘右键菜单的「退出桌宠（彻底）」。托盘图标在收起到通知区域溢出区时，Windows 11 可能默认折叠在 `^` 里。**v0.1.9** 托盘图标改为裁切小鲸鱼脸部并放大约 1.7 倍（鲸鱼实际占图标宽度约 92%），不再缩在透明画布中间显得很小。
- **说关就关**：插件列表里有开关。关掉时桌宠窗口关闭、本机桥接端口释放、临时状态文件清理；打开时重新启动并自动连接 Web 端状态流。

## 安装

要求：Windows 10/11 桌面版 DeepSeek Harness（在 DSH Desktop 上开发和测试；版本 0.3.0-rc.2 时代）。不需要管理员权限，也不需要额外装 Node 包或 PowerShell 模块——WPF 和 Windows PowerShell 5.1 是系统自带的。

**npm（推荐）**

1. 打开 DSH 的 **插件（Plugins）→ 添加插件（Add plugin）**，输入 `dsh-whale-office` 安装；或命令行 `dsh plugin --profile <你的 profile> add dsh-whale-office`。
2. 在插件列表里找到 **鲸鱼工位 / Whale desks**，确认开关打开。桌宠应出现在桌面右下角（`%LOCALAPPDATA%\dsh-whale-pet\position.json` 会记住之后拖动的位置）。
3. 如需重新加载：在插件列表关一下再打开即可。

**本地目录（开发用）**

1. 把本仓库下载/克隆到本地一个**不会被随手删掉**的目录（`git clone https://github.com/CheeseAgent/dsh-whale-office.git`）。
2. 打开 DSH 的 **插件（Plugins）→ 添加插件（Add plugin）→ 选择本地目录**，选中包含 `package.json` 的仓库根目录；或者让 DSH 里的 agent 用插件管理器的 `install_bundle` 指向这个目录。
3. 在插件列表里找到 **鲸鱼工位 / Whale desks**，确认开关打开。

> 本项目通过 npm（`dsh-whale-office`）和 GitHub 分发。桌面版 DSH 的 profile 由应用自己的插件管理器管理，命令行安装时请确认 profile 名称对得上。卸载/删除前请先在插件列表关闭。

## 使用

| 操作 | 效果 |
| --- | --- |
| 左键点鲸鱼 | 在 DSH 中打开该会话，并尝试把 DSH 主窗口带到前台 |
| 按住办公室内部拖动 | 移动桌宠位置，松手保存 |
| 鼠标悬停主鲸鱼 | 光标变成**手型指针**（可点击），并显示“当前状态 · 会话标题”；移到空白处恢复普通指针 |
| 右键 | `主题` 子菜单（自动／默认／圣诞／春节／万圣节）、`回到右下角`、`退出桌宠` |
| 插件列表开关 | 关闭：桌宠退出、桥接释放、临时状态清理；打开：重新出现并恢复同步 |

**没有在干活的时候鲸鱼都在哪？** 空闲会话不占工位；你刚看完的会话会让鲸鱼留在原位玩 20 秒再溜走。点开一个还在运行的会话不会让它停止敲键盘——只有会话真正结束/空闲后，它才进入“玩一会儿”。

## 运行环境

- **Windows 10/11**：桌宠是 Windows PowerShell 5.1 + WPF 写的独立进程（`powershell.exe -STA`），用 `AllowsTransparency=True` 的逐像素 alpha 分层窗口呈现办公室轮廓（v0.1.4 前是硬的 `SetWindowRgn`，会在斜边产生阶梯毛刺）；不依赖浏览器渲染。
- **DSH Desktop**：Host 半在 `127.0.0.1:39527–39540` 中找一个可用端口起本机桥接，并监听 DSH 的关闭/插件卸载；Web 渲染端运行时发布会话列表与输入框焦点。DSH 完全退出时桌宠跟着退出。
- **没有第三方依赖**，全部美术资源已经随包附带（`pet/` 与 `lib/assets/`）；运行时不联网（只在本机回环通信）。

## 目录结构

```text
dsh-whale-office/
├─ index.js                  Host half: loopback bridge + spawn pet process
├─ client.js                 Web half: publish session states, receive open commands
├─ cordis.patch.yml          DSH bundle patch (row id: whale-office)
├─ package.json              DSH plugin/bundle manifest, version 0.1.0
├─ locale/{zh,en}.json       Plugin list title/description; detail preview pointers
├─ icon.png                  Plugin icon
├─ pet/
│  ├─ desktop-pet.ps1        Windows PowerShell 5.1 + WPF desktop pet
│  ├─ office_bg_cutout.png + office_bg_{christmas,lunar_new_year,halloween}_cutout.png
│  │                           default + 3 holiday offices, each cropped 940×688
│  ├─ whale_spritesheet.png  working whale+chair frames (240×240, 40×40 cells)
│  ├─ whale_idle_spritesheet.png  off-duty walk_idle / drink_water / nap_lounge (160×120, 40×40 cells)
│  ├─ empty_chair.png        swivel chair (40×40)
│  ├─ hats_spritesheet.png   8 session-hashed hats (320×40, 40×40 cells)
│  ├─ sub_whale_spritesheet.png  sub-agent baby whales v2.1 (112×96, 28×24 cells: enter/typing/done+waiting/exit)
│  ├─ effects_spritesheet.png / screen_overlays.png
│  └─ door_anim.png          sliding glass door, 3 frames (720×320)
├─ lib/assets/               Shipped PNG assets (v2.1 base + v2.2 extras + v2.4 holiday bg), content-hashed, exported via ./assets/*
├─ docs/
│  ├─ DETAIL.md              Full architecture and behavior notes (中文)
│  ├─ PREVIEW.md / PREVIEW.zh.md / preview.png
└─ LICENSE                   MIT
```

## 实现小抄

- **Host ↔ Web**：`client.js` 只订阅会话列表、工作区列表、会话状态与输入框焦点，把 `{sessions,inputFocused}` 同步给本机桥接；点击鲸鱼时 Host 通过 SSE `whale-open` 把会话 ID 广播回 Web 端，由 `uiWorkspace.openSession(id)` 打开。
- **状态来源**：运行中、等待审批/回答、完工未读/失败均来自 DSH 提供的会话状态；子代理不占主工位，而是聚在所属父会话工位的脚边（最多 4 只）；空白/已归档会话不显示。它只读取会话数据，不写会话记录。
- **桌宠渲染**：窗口 235×172 DIP；鲸鱼/椅子 42 DIP（40px × 4.2 × 0.25）；显示器覆盖层 80×90 → 20×22.5 DIP；门 240×320 → 60×80 DIP；全部最近邻采样保持像素感。角色/道具保持像素硬边；**办公室背景轮廓**走 WPF 逐像素 alpha 分层窗口 + 高质量缩放，避免轮廓锯齿。帧率/帧数/坐标来自素材 `config.json`，详见 [docs/DETAIL.md](docs/DETAIL.md)。
- **已知限制**：只支持 Windows；主题只在节日窗口内自动生效（其他日期请用右键 → 主题手动选）；子代理小鲸鱼只展示运行中、等待审批的子代理，完工后先 1.5s `done` 再 `exit_run` 跑向门口淡出、空闲的会收起；闲置鲸鱼在外出期间摘帽且不占鼠标命中，只保留工位预约；若 DSH 关闭到没有页面渲染，桌宠保留最后状态，重新打开页面后恢复同步；“玩一会儿”的 20 秒倒计时会在聊天输入框聚焦时暂停。

## 测试

- `node --test tests/run.test.mjs`：30 个用例，覆盖 `client.js` 的子代理状态归类／父会话聚合／4 只上限／归档与空白过滤，Host `sanitizeSessions` 的状态白名单（`done` 会被丢弃）、截断与坏数据，以及素材尺寸、像素字体与安全路线等不变量。
- `powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File tests/pet-tests.ps1`：16 个用例，覆盖 BOM/语法、v2.1 素材完整性、节日日期规则、9 种帽子哈希、逐帧跟头偏移表、逐像素 alpha 分层窗口、7 个活跃会话的排队/让座与 v2.1 抢占优先级、4 种闲置性格哈希、单星主题菜单/平铺菜单模板/托盘入口/最短返程网络/四性格加权随机与聊天台词/体力口渴驱动/阴影与表情/回话姿态/v2.2 扩充动作与环境微动/闲置帽子与离场开门修复/13 组聊天台词库，以及固定时钟下的真实 WPF 渲染回归（子代理入场/完工先 `done` 再 `exit_run` 跑走并消失、+N 排队角标等）。
- `npm test` 依次跑上面两套；合计 **51 个用例**。

## 许可

- **代码**：MIT，见 [LICENSE](LICENSE)。
- **像素素材**：DSH Pixel Whale Office Assets **v2.1.0 + v2.2.0 补充包 + 节日背景 v2.4**（随包附带，含 4 套办公室背景（其中圣诞/新年背景为 v2.4 新版）、在岗/休闲/补充动作三套鲸鱼精灵、工位小动作表、8 顶帽子、4 行子代理小鲸鱼、空椅、显示器覆盖层、特效与补充表情图标、环境微动图标和滑动门帧）。素材由本项目的作者通过 Gemini 生成并随插件分发。

欢迎提 Issue 或 PR 一起把这只小鲸鱼养得更好。
