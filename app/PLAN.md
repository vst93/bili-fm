# mygo 原生重构 · 计划与进度

分支：`main` = mygo 原生版；`tauri` = 旧 Tauri 版备份（可随时对照/回退）

## 最终目标（用户指令）

1. **界面样式复刻原版，用原生实现**（mygo `ui` 包，不用 webview）
2. **视频播放走临时 webview 弹窗窗口**（H.264 没有可用的纯 Go 解码器）
3. **整个重构完成后，用 workflow 发一个新预览版**

## 3.1.3 功能迭代（2026-10-21）

在 3.1.2 稳定版基础上新增 6 项功能，版本号不跨大版本，发版只把 GitHub Release
标成 prerelease（版本号 / tag 本身不带 `preview`）：

- 章节导航：复用 `x/player/v2` 的 `view_points`，章节页 + 进度条分界。
- 字幕文稿：复用 `subtitle.subtitles`，按需下载 BCC，字幕页跟随/点击跳转。
- 桌面字幕：字幕正文就绪后创建无边框置顶小窗，不抢焦点、不依赖 webview。
- 顺着听：以当前视频为种子拉 `archive/related`，队列尾部自动补相关推荐。
- 弹幕热力：按时间桶聚合弹幕，进度条热力线 + 右键跳到下一个高能。
- Windows SMTC：窗口创建后 AttachWindow，补齐 Windows 系统媒体中心
  （标题/封面/播放状态/媒体键/时间轴），macOS Now Playing / Linux MPRIS 保持原实现。

验证：`./check.sh`（vet + 全包测试 + 六平台编译）全绿。

## 当前观看人数「N 人在看」（2026-10-29）

右栏 UP 主行行尾新增一块实时在线人数，数据源是 B 站给网页播放器用的
`x/player/online/total`（`count` = 此刻正在看**这一集**的人数，`total` = 已格式化
的累计观看文本，`show_switch` = B 站自己的展示开关）。与已有的 `View`
（累计播放量，随详情一次性拿到）是两个不同的数，所以要**周期刷新**。

- 接口实测：未登录可取、几十字节；同一视频 3s 内 12 → 152 → 13（真·实时）。
  **不用 `x/player/v2` 的 `online_count`**：那是播放器配置快照字段，未登录时
  实测一部百万播放的视频也恒为 1，拿来显示就是永远「1 人在看」。
- 刷新：起播 / 换集立刻打一枪（`startCurrent` 的更新回合里），之后 30s 轮询
  （`app/viewers.go`）；主窗不可见（收托盘 / 迷你 / 最小化）时不打接口。
- 陈旧策略：换集先清空（绝不把上一集的数挂到新视频上，界面侧还有一道
  `OnlineCid` 归属校验）；单轮失败保留旧数，连着 3 轮（≈90s）失败才退回不显示；
  B 站关掉 `show_switch.count` 或 `count ≤ 0` 时整块不画（不写误导的「0 人在看」）。
- 展示：**纯文字，不加任何装饰**（无底色 / 描边 / 投影 / 圆点），12px / 500 字重 /
  `--studio-faint`。先前那版胶囊 + 玫瑰红圆点在 366 宽的右栏里过于扎眼，已全部
  撤掉。文案「N 人在看」，与 B 站网页播放器那个气泡同一口径（中途试过
  「同时在线 N 人」，用户最终仍要「在看」）。
- 位置：**选集胶囊（`.video-part-pill`）里、分集标题之后**。那颗胶囊写的就是
  「这一集在播什么」（来源 + 分集标题），在线人数是同一件事的另一面，读作
  「● 当前选集 P1 · 152 人在看」。它有自己的边界、文字在内部随内容排布，不像
  「贴到某一行行尾」那样孤零零地飘在右缘（用户试了五轮：UP 主行行尾 / kicker
  后面 / 操作行行尾都不满意）。
- 退路：单 P 视频没有分集标题 → 胶囊整块省略（`partPillShown`）→ 在线人数退到
  操作行行尾，不能因为这个数没地方挂就消失。
- 布局：右栏是固定 366 高的盒，新加一行会把下方整体顶下去，所以挂在 UP 主行
  **行尾**（行内唯一常年空着的横向空间）。为此给名字那层加了 `Shrink(1)+MinWidth(0)`：
  窄窗 + 长 UP 名时是名字先让位（实测 400 宽下不加就是名字撞进胶囊 40px），
  没有胶囊时名字仍是原版 240。
- 测试：`internal/view/viewers_test.go`（无头渲染：有数/无数、归属校验、像素可读性、
  不顶动下方布局、不与名字重叠）+ `viewers_test.go`（刷新决策的纯函数）+
  `internal/bilibili/online_test.go`（真实响应样本与容错解析）。
- 门槛：`./check.sh` 全绿。

## 第 3 条的前置问题

现有的 `release-tauri.yml` 是**构建 Tauri 版**的（tauri-action + Rust 工具链），
构建不了 mygo 版。发 mygo 预览版需要新 workflow —— 已建好
（`.github/workflows/release-mygo.yml`），见下面的「发版」一节。

## 接手快照（2026-10-09，换机用）

```sh
cd app
go tool mygo dev                      # 开发运行（CLI 由 go.mod 的 tool 指令带，不用全局装）
go build ./... && go test ./...        # 编译 + 跑 internal/media 的测试
go tool mygo build                     # 出本机安装包到 build/（正式构建加 -tags=nethttpomithttp2）
```

- **分支模型**：原生版全在 `mygo` 分支的 `app/` 里（Go + mygo，不用 webview）；
  同一分支的 `src/`、`src-tauri/` 还是 Tauri 版，没动过，可以随时对照/回退。
  `main` 保持 Tauri 版。
- **进度与计划就是这个文件**，代码注释也按「为什么这么做」写。三个参照系：
  `src/`（旧版前端，界面还原的参照）、`src-tauri/src/bilibili.rs`（旧版接口）、
  `main` 分支（当前线上版）。
- **已发预览版**：`mygo-v3.0.0-preview.{1,2,3,4}`（preview.4 起带应用内更新）。
  这批界面还原**还没发**，下一个 tag 是 `mygo-v3.0.0-preview.5`。
- **更新签名私钥不在仓库里**：只在 GitHub secret `MYGO_UPDATER_PRIVATE_KEY`
  （本机 `~/.config/mygo/update-keys/` 已经没有了）。**不要重新 keygen** ——
  换密钥对等于断掉存量用户的更新通道。
- **无头调试开关**：`-shot <png>` 截图、`-load-info` 拉队列首条详情填右栏、
  `-drawer <key>` 直接开某个抽屉、`-no-tray -no-keys` 免托盘/免全局热键。
  禁止 GUI 自动化，验证靠截图 + 代码推导。
- **下一步优先级**见「还没做（下一批）」（界面）和「还没做的（已知缺口）」（功能）。

## 里程碑

### M1 骨架（已完成）
- [x] 分支 `mygo`
- [x] `internal/bilibili`：B 站 API 客户端，自 Wails 版 `service/bl.go` 移植（2136 行，零外部依赖）
- [x] `internal/store`：本地键值存储，与旧版 dkv 同格式（老用户登录态无缝迁移）
- [x] `internal/view/backdrop.go`：11 个时段的窗口背景渐变（自 globals.css 生成）
- [x] `internal/view/theme.go`：玻璃/文字/面板令牌 + 深色时段判定
- [x] `internal/view/shell.go`：主窗口外壳（背景渐变 + 标题栏 + 卡片列表 + 播放栏）
- [x] 能构建、能启动、截图验证背景渐变与标题栏正确
- [x] 搜索接通真实数据（50 条 / 385ms）并在界面上渲染卡片
- [x] 封面图片：`internal/imagecache` 抓取 + `@240w.webp` 服务端下采样 + LRU 缓存
- [x] 截图验证完整布局（标题栏 / 3 行卡片 / 播放栏）

### 移植时发现的两个 bug（两个版本都有，都已修）
- [x] **搜索时长角标不显示**：B 站现在把时长放在 `duration` 字段（"32:25"），
      `length` 已不存在。Tauri 版 `bilibili.rs:846` 只读 `length`，所以搜索卡片
      的时长角标一直是空的。Go 版已修（`duration` 优先、`length` 兜底）；
      Tauri 版在 main 上单独修（39168ee）。
- [x] **部分封面 URL 拼错**：`pic` 有时是完整 URL（`https://archive.biliimg.com/...`），
      直接拼 `https:` 会得到 `https:https://...`。同样两边都已修（Tauri 版 39168ee）。

### M2 播放（核心已完成）
- [x] `internal/media/wsola.go`：**WSOLA 变速不变调**，自写。
      实测：440Hz 输入 → 输出 439.995Hz（各速度一致）；长度误差 <8%；
      **吞吐 13.7x 实时**（单核，无 SIMD）。对比 nanowarp 相位声码器 3x 倍速
      要 0.75 个核心且需 cgo —— 这就是选 WSOLA 的理由。
- [x] `internal/media/remote.go`：HTTP Range 读成 io.ReadSeeker（256KB 块缓冲）
- [x] `internal/media/player.go`：解码 → WSOLA → 均衡 → oto 的流水线
- [x] `internal/media/eq.go`：压缩器，参数与旧版 DynamicsCompressor 一致
      （threshold -50 / knee 40 / ratio 12 / release 0.25，带过渡）
- [x] `internal/media/resample.go`：采样率转换（oto 不支持多 context）
- [x] **端到端实测**：真实 B 站视频（1944s）1.0x 与 3.0x + 均衡均正常出声
- [x] `internal/proxy`：图片 / 音频代理（127.0.0.1:4654，Range + Referer）
- [x] `internal/video`：视频弹窗（临时 webview + `PageOptions.Autoplay`）

### M3 功能对齐
- [x] 六个分区：推荐 / 热门 / 动态 / 收藏 / 历史 / 稍后再看
      （界面还原时改成旧版的 4 个入口抽屉，见「界面还原」一节的第二批）
- [x] 卡片网格 + 封面（`@240w.webp` 服务端下采样 + LRU 缓存）
- [x] 播放栏：封面 / 标题 / 上一集 / 播放暂停 / 下一集 / 可拖动进度 / 倍速档位 /
      均衡 / 跳过赞助 / 弹幕 / 分集 / 详情 / 小窗 / 音量
- [x] 分集面板、弹幕面板（点弹幕跳转）、详情面板
- [x] 点赞 / 投币 / 收藏 / 关注
- [x] 评论
- [x] SponsorBlock 自动跳过（含会话缓存，见旧版教训）
- [x] 键盘快捷键（空格 / ←→ / ↑↓ / Esc）
- [x] 迷你模式（400×155 置顶小窗，三平台都可用 —— 原生窗口不受
      webkit2gtk 无法运行时改尺寸的限制）
- [x] 系统托盘 + 关闭到托盘
- [x] 全局媒体键（macOS 走系统 Now Playing 派发，见下）
- [x] ~~播放队列持久化（`mygo_queue` / `mygo_index`）~~（用户要求去掉启动恢复，已整体移除落盘/恢复）
- [x] 系统媒体中心（macOS Now Playing + Linux MPRIS；Windows SMTC 待做）
- [x] 播放进度上报到 B 站（见「界面还原」一节的第三批 / `app/progress.go`）

### M4 发版
- [x] `app/mygo.json`（mygo 构建配置）
- [x] `.github/workflows/release-mygo.yml`：macOS(dmg) / Windows(NSIS) /
      Linux(deb + tar.gz + install.sh)，另用 nfpm 补 rpm、手工 tar 补 pacman
- [x] 本地验证：`go tool mygo build` 四平台全部通过
      （linux deb 5.8MB / windows exe 14.3MB / darwin universal app 27.7MB）
- [x] 发预览版：`mygo-v3.0.0-preview.1`
      https://github.com/vst93/bili-fm/releases/tag/mygo-v3.0.0-preview.1

      | 平台 | 产物 |
      |---|---|
      | macOS | dmg 8.8MB、app.zip 11.2MB（universal） |
      | Windows | setup.exe 4.5/3.8MB、免安装 exe 14.3/13.0MB |
      | Linux | deb 5.2/5.8MB、rpm 5.2/5.7MB、pkg.tar.zst 5.7MB、tar.gz 5.2/5.7MB、install.sh |

      比 Tauri 版（2.8~4.6MB）大，是 Go 运行时的体积代价。

## 界面还原：布局与交互（进行中）

用户反馈：mygo 版的界面和旧版「完全是两个应用」。根因是原生重写只搬了颜色令牌
（theme.go / backdrop.go），布局和组件结构是另起一套（分区药丸行 + 卡片网格 +
两行播放栏），而旧版是「居中搜索药丸 + 封面圆盘 + 视频信息两栏 + 单行播放栏 +
底部抽屉」。下面按旧版的结构重排。

### 已完成

- **窗口**：改回旧版的 800×600（`src-tauri/src/lib.rs` 的 `inner_size`）、固定
  尺寸（`resizable(false)` → `DisableResize`）、居中。窗口控件改用 mygo 的
  `TitleBarHidden`：macOS 是原生红绿灯、Windows/Linux 是原生标题栏按钮 ——
  旧版在 macOS 上就是 `decorations + TitleBarStyle::Overlay`。
- **标题栏**（36px，`.app-title-bar`）：品牌居中（logo 24×24 + 文字），
  左右按 `ui.Context.TitleBar()` 留出原生控件的宽度。**hover-to-reveal**：静息时
  整条退到背景里（子元素 .32、品牌 .70、顶沿投影 .52、无白玻璃），鼠标落到标题栏上
  或里面的控件拿到焦点才亮起（.82 / 1 / .78 / 1）并浮出一层白玻璃（见
  `titleBarReveal` + `titleBarLayer`）。
- **搜索药丸**（`.home-searchbar`）：max-width 520 / 高 46 / 圆角 13 / 内边距 4，
  内容是「白底输入内腔（含放大镜提交键）+ 四个内容入口图标 + 头像」。
  分区不再是单独一行药丸，而是回到搜索栏里的四个入口。
- **主区**（`.home-stage` + `.home-now-playing`）：两栏 grid 304px + 1fr、间距 28，
  左栏是 292px 封面圆盘（播放时 22s 转一圈，点一下暂停/播放），右栏是
  「UP 主行 / 标题 22px / 简介 3 行 / 选集胶囊 / 操作行（含计数）/ 工具条」。
- **播放栏**（`#player`）：改成单行 56px，列宽 80 / 56 / 1fr / 56 / 34 / 40 / 34 / 40，
  依次是 切曲 / 当前时间 / 进度 / 时长 / 音量 / 倍速 / 均衡 / 跳过赞助。
  旧版的播放栏里没有封面和标题，那些在主区。
- **抽屉**（HeroUI Drawer）：底部对齐、上圆角 18、高 min(92vh, 100vh-54px)、
  头部 48px，列表是 3 列卡片网格。搜索结果 / 四个分区 / 选集 / 弹幕 / 详情
  都走同一个抽屉组件，同一时刻只开一个。
- **迷你模式**：按 `body.mini-mode` 重排为 24（标题栏）+ 88（封面 64 + 标题 +
  右侧窗口控制）+ 43（播放栏）。补齐入口和出口：标题栏右侧的「切换到迷你模式」
  （旧版 `#switch-window-mode`，Linux 上不显示）、迷你窗里的「还原大窗」和「置顶」
  —— 之前这三处一个都没有（`Act.SetMini` 根本没接线，只有 `-mini` 启动参数能进，
  进去也出不来）。
- **数据**：`VideoInfo` 补上 `stat`（点赞/投币/收藏/播放数），主区右栏才有计数；
  详情（简介 / UP 主头像 / 分集）在起播时一次拉回来，右栏不用等选集抽屉。

### 第二批：抽屉表头 tab、UP 空间 / 合集

参照系：**tauri 分支**（旧 Tauri 版；不是 wails —— wails 的前端少 17849 行，是更旧版本）。
工作区的 `src/` 与 main 完全一致。

- **分区模型改成 4 个入口抽屉**（旧版就是 4 个，不是 6 个分区）：
  动态 / 热门与推荐（内含 热门·推荐 两个 tab）/ 收藏 / 历史（内含 观看历史·稍后再看）。
- **抽屉表头 tab**（`[data-slot="wrapper"] header [data-slot="tab"]`：高 32、
  内边距 0 14、圆角 8、字号 13/600，选中填充 rgba(255,255,255,0.52) + 文字 #0369a1）：
  - 搜索：综合 / 最多播放 / 最新发布（排序参数真的传给 SearchVideo）
  - 热门与推荐：热门（GetBLPopularList）/ 推荐（GetBLRCMDList）
  - 历史：观看历史 / 稍后再看 + **隐身开关**（原版 `.history-incognito-switch`）
  - 收藏：收藏夹胶囊「名字 (条数)」
  - 每个列表抽屉表头都有刷新键。
- **列表按抽屉各存一份**（`App.Lists`）。之前所有抽屉共用 `a.Cards`，切抽屉会
  互相覆盖、还会闪上一个抽屉的内容 —— 旧版每个抽屉有自己的 state。
- **UP 空间抽屉**（点主区 UP 头像/名字进）：`「名字」的空间` + 粉丝数 + 关注/已关注
  + 视频/合集两个 tab。空间接口返回的是**动态卡片**，视频在
  `modules.module_dynamic.major.archive`（播放量是已经格式化好的字符串），
  所以单写了 `toUpCards`。
- **合集抽屉**：从 UP 空间的「合集」tab 选一个进（胶囊「名字 (条数)」），
  表头有「播放全部」；主区工具条补上了「合集」键（旧版四个键齐了）。
- 顺带修了 `follow()`：原来用的是本地存的 mid —— 那是**登录用户自己**，
  等于在关注自己。改成当前视频的 UP（或 UP 空间里那个）。

### 第三批：对齐 main 的进度同步

`internal/bilibili` 的接口面本来就覆盖了 main 的 Rust（只差 `get_play_progress`），
但**行为**缺了进度同步。按 `src/components/player.tsx` 移植（`app/progress.go`）：

- **云端进度读取**：`x/player/v2` 的 `last_play_time`（先认 `last_play_cid`），
  失败再翻最多 5 页观看历史找 aid+cid 匹配的那条（`GetPlayProgress`）。
- **本地断点**（不依赖账号）：每 5 秒落盘，暂停/切歌/跳转时补写，7 天过期，
  最多 50 条。
- **续播点取 max(云端, 本地)**：本地可能比云端新。云端最多等 800ms
  （`CLOUD_PROGRESS_STARTUP_BUDGET_MS`），超时就用本地断点，晚到的响应丢掉，
  免得把已经在播的曲目跳走。跳转放在**起播之前** —— `media.Player.Seek` 会重建
  解码器，起播后再跳会卡一下。
- **上报**：播放中每 30 秒一次（`PLAY_PROGRESS_REPORT_INTERVAL_MS`），
  暂停/跳转/切歌立刻补报。
- **隐身模式**：读和写都不碰云端，只用本地断点。

### 已完成（2026-10 本机重构轮）

这一轮把界面与交互继续拉齐到旧版（参照 `main` 分支），并修了一批 bug：

- **删除 Tauri 前端**：`src/`、`src-tauri/` 及 Node/Vite/Tailwind/MSIX/aur
  打包配置全部删掉，main 分支从此是纯 Go + mygo 原生应用。
- **通知**：新增 toast（原来 28 处 `Status` 文案没有任何显示），自定义成
  旧版的白玻璃卡片（类型色条 + 关闭键）。
- **对话框**：扫码登录（真二维码，修了 `GetLoginQRCodeStatus` 永不返回的
  守卫 bug 与阻塞 sleep）、关于应用、快捷键、更新（走 mygo updater 窗口）。
- **标题栏**：新增「设置」下拉（关于/快捷键/检查更新/退出）。
- **封面**：碟片/封面模式 + 封面背景（氛围光）+ 高级质感三个开关，全部落盘。
- **播放列表**：我的列表 + 合集列表、顺序/单曲循环/随机、添加/全部添加/
  删除/上移下移/清空/定位当前，落盘。
- **选集面板**：三列卡片 + 每集「添加到播放列表」+ 全部添加。
- **弹幕/评论**：合成一个抽屉两个 tab，评论分页 + 楼中楼预览，弹幕自动跟随。
- **互动状态**：起播时异步拉点赞/投币/收藏/关注，修了关注判断拿错 mid 的 bug。
- **SponsorBlock**：状态点、进度条广告段标记、跳过 toast（频控）、
  `FetchSponsorSegments` 区分失败与无分段。
- **交互对齐**：点列表卡片打开选集面板（不直接起播）；搜索框粘 B 站链接
  直接打开；「浏览器打开」接上系统浏览器；迷你窗音量弹层；迷你窗位置记忆。

### 细节对齐轮·第三批（实测反馈驱动）

- **进度条拖动**：松手后连发多次 seek（Slider 每帧写回值、Changed 每帧触发，
  而状态机在 Changed 里清 seekSent）→ 拖动中不再动 seekSent，松手对
  最终位置发一次 seek；拖动中零网络请求。
- **seek 后时间归零**：pipeline.seek 重建 WSOLA 而 SourcePosition 从
  WSOLA 累计——NewWSOLA 增加 startSample，seek 把目标位置传进去。
- **播放栏整体点不动**：广告段标记的 Absolute 定位容器把整个播放栏的
  命中吃了 → 删掉（标记暂缺，宁可没视觉也不能点不动）。
- **视频弹窗唯一性**：Manager.Open 加 opening 标志，快速连点不再多开。
- **Buffering 期间 seek**：对齐原版 safeSeek 的 readyState 保护——
  记 PendingSeek，起播完成后执行（排队不丢弃）。
- **seek 后时间接续（引擎层）**：配合 WSOLA startSample，
  pipeline.seek 用 SeekSample 一次定位（见下）。
- **go-m4a：Reader.SeekSample/SampleCount**（fork vst93/go-m4a v0.5.1，
  上游 PR tphakala/go-m4a#69）：seek 从「逐帧 ReadFrame（每帧一个
  HTTP Range 请求，一小时 ≈ 15 万个）」改为 O(chunks) 定位。
- **三键计数格式**：对齐 formatCompactCount（≥1亿 x.x亿 / ≥100万 整数 w /
  ≥1万 x.x w）；列表播放量对齐 formatViewCount（≥100万 整数万）。
- **图标重绘**：PlayOne/Pause/GoEnd/VolumeNotice/Mute/Comment/DoubleUp/
  ThumbsUp/HandleB/Star/VideoTwo 等，对齐 icon-park outline 风格。
- **相对时间阶梯**：对齐 dateFormLadder——今天/昨天/N天前/MM-DD(当年)/
  yyyy-MM-DD(跨年)/N个月前/N年前，单测覆盖。
- **状态圆点**：播放列表模式玫红（--studio-rose），主区胶囊 + mini 窗
  （含外圈光晕）。
- **收藏夹表头**：左右滚动键（collect-scroll-btn，每次 200px）。

### 细节对齐轮·第二批（组件+状态机级对照，未用截图）

逐个抽屉组件数 hook（danmakuList 20 个、upVideoList 9 个、historyList 8 个…）
比照内部逻辑，补了这些**行为**差异：

- **弹幕列表**（原版 505 行 / 20 hooks，差距最大）：按秒分组、同秒同文本合并
  `×N`、组内按次数排序、组头「时间 + N 条」、文字用弹幕自身颜色
  （YIQ 亮度换对比色）。抽成 `groupDanmaku`/`danmakuInk` 纯函数 + 单测。
- **无限滚动**：所有列表抽屉都是「距底 80px（评论 100px）自动翻页」，
  不是「加载更多」按钮。用 mygo `ui.Scroll.TrackScroll` 读 Y/MaxY 实现，
  滚动位置同时记在 `List.Scroll`（顺带解决切抽屉回不来的问题）。
- **评论时间倒序**（原版 sortedReplies）。
- **请求代号**：搜索（`SearchRequestID`）与起播（`PlaybackRequestID`）都加了
  代号，慢的旧响应不得覆盖新的 —— 原版 `searchRequestIdRef` /
  `playbackRequestIdRef`。起播在「取地址后」还多校验一次，连点不串台。
- **搜索**：结果上限 160（原版 MAX_RETAINED_LIST_ITEMS）、空关键词清结果关抽屉。
- **稍后再看**：移除按钮请求中置灰防连点（原版 pendingAids）。
- **UP 空间**：刷新同时重查关注状态与粉丝数（原版 handleRefresh）。

### 细节对齐轮（2026-10 第一批，逐区域比照 tauri:src）

- **操作行**：图标+计数横排（原是竖排）、激活色按动作（点赞红 `#e11d48`、
  投币黄 `#ca8a04`、收藏黄 `#eab308`）、无视频时禁用。
- **dock**：播放列表数量角标（>99 → 99+，合集来源紫色 `#a855f7`）、
  选集非播放列表时蓝色、搜索/合集无数据禁用。
- **标题栏**：品牌 macOS 居中 / Windows/Linux 靠左 + 设置在旁（≤600px 隐藏）。
- **播放栏**：顶边渐隐（`#player::before` 的 10px 渐变）。
- **迷你窗**：整行可拖动 + 封面高光。
- **抽屉表头**：分割线加白高光（玻璃截面两层）。
- **音量**：弹层内独立静音键、播放栏音量键图标随静音变化。
- **卡片 meta**：发布时间三来源（view_at/pubdate/ctime）、播放量缺失回退弹幕数、
  搜索卡补第三列发布时间、1970 占位不显示、标题单行截断。
- **快捷键**：Esc 关视频弹窗/模态框（原版视频模式的屏蔽规则）。
- **倍速档位**：去掉 2.5（原版是 0.5/0.75/1/1.25/1.5/2/3）。
- **其他**：骨架屏、卡片 meta 按宽度隐藏字段、tab 记忆、标题/简介可选中、
  列表有界滑动窗口（上限 160）。
- **测试**：`internal/view` 与 `main` 包新增 Go 单测（`go test -race ./...` 里
  `internal/media` 的吞吐断言会因 -race 变慢而失败，是测试自身的前提不成立，
  不是代码问题；不带 -race 全绿）。
- **系统媒体中心（Linux）**：`internal/mediactl` 用 MPRIS 暴露曲目/状态/位置，
  桌面环境与媒体键可以直接控制；实测 Play/Pause/Next 与元数据都对。
  Volume / Rate / LoopStatus / Shuffle 还是**可写属性**，系统媒体控件可以直接
  调音量、倍速、切循环/随机（introspection 声明 readwrite，gdbus 实测生效）。
  非 Linux 是 no-op。

### 本轮修的 bug（都是实测/审码发现的）

- `GetLoginQRCodeStatus` 用 `LoginStatus` 当守卫，而 `LoginStatus` 只在登录
  成功后为真 —— 轮询永远返回 false（二维码扫了也登不上）；另去掉了阻塞 sleep。
- 视频弹窗的 IPC 服务名错了：mygo 按**类型名**绑定，`video.Service` 绑成
  `Service`，而页面调 `Video.Log/Report/Close/Ended` → 全部静默失败（弹窗状态
  回不来、关不掉、播完不续）。改 `BindAs("Video", …)`。
- 从选集抽屉点分集播不动：`playIndex` 只认列表卡片，而选集不在卡片列表里；
  现在以 `a.Info` 的分集为准建队列。
- 互动状态（点赞/投币/收藏/关注）从未被加载；且关注判断用的是**自己**的 mid
  （等于关注自己）。
- 普通队列只有一条（单集视频）时「下一集」会自我重播 → 现在无下一首就停/
  禁用按钮。
- 动态（feed）列表用 `toCards` 解析，而接口返的是动态卡片 → 登录下也是空的；
  改用 `toUpCards`，且翻页改用 offset 游标（之前用页码会重复追加第一页）。
- 收藏夹「加载更多」永远为真 → 不足一页时停止。
- 本地存储写入非原子（并发/崩溃可能读到半个文件）→ 临时文件 + 改名，读加锁。
- WSOLA / 均衡器与播放器回调的**数据竞争**（oto 取数、上报、界面三条 goroutine）；
  `-race` 下全链路无竞争。
- 「浏览器打开」是空实现；URL 链接不会直开；迷你音量键点了没反应。
- 视频弹窗页面错误处理里先取不存在的 `#err` 元素会抛异常。

### 框架能力限制：唱片旋转做不了（2026-10 定论）

原版 `#video-cover.record-disc` 是 22s 一圈的 CSS 动画（转整个位图）。
mygo 的 `Rotate` **只对矢量图标生效**：`paint.go` 里只有 `kindIcon` 分支把
rotate 传给 `drawIcon`，`kindImage`（位图）走 `p.image()` 完全不带旋转；
`drawBitmap` 也没有角度参数。SVG 渲染器（`internal/svg`）又不支持
`<image>` 元素，所以「位图包进 SVG 再转」也走不通。

试过的替代方案都卡在同一处：
- 高光弧 Icon 叠在封面 Button 里 → Button 的 `Clip()`（圆形裁剪必需，
  否则方形封面）会把旋转后的边界框裁掉，弧线看不见；
- Icon 提到 ring 层用 Absolute 叠放 → Absolute 的参照与层叠不可控，
  且 `Loop()` 驱动的动画元素偶发不绘制。

**结论**：封面圆盘保持静止，`spinDisc`/`iconDiscSheen` 已回退。
等 mygo 支持位图旋转（或给出位图元素的变换 API）再做。

### 浮窗 UI/UX 细节轮（2026-10-28）

用户要求「优化当前应用 UI / UX 细节，注意这是桌面浮窗应用」。这一轮开始**不再逐像素
复刻原版**：凡是原版在 800×600 浮窗里明显不成立的地方（占位文案、被截断的数字、
窗口位置不记忆），按浮窗场景重做，并写清理由，后面不要按原版「修回去」。

- **空态不再把占位当内容画**：没有详情也没有当前曲目时，右栏只留一句标题
  「还没有正在听的内容」+ 一句可执行引导；不再画「神秘的UP主 / 暂无播放内容 /
  无描述 / 当前选集 无选集标题」以及一排全禁用的计数键。工具条保留（播放列表
  往往已经有歌，是空态里唯一能点的入口）。宽窗空态不再锁 366 的固定盒高
  （没有内容可排，固定盒高会把三行字顶在盒顶）。见 `home.go` 的 `emptyInfo` /
  `idle()`。
- **迷你窗空态**：第二行不再显示「无选集标题」，改成「播放列表 N 首」/「回到主窗
  开始搜索」，圆点用中性色，不冒充来源色。见 `mini.go`。
- **单 P 视频不再画「当前选集 无选集标题」**：`partTitle()` 没有分集就返回空串，
  胶囊只在有分集标题或从播放列表播入时出现。
- **搜索卡片两处数据缺陷**：
  - 发布时间全变 1970-01-01 —— `searchResultCards` 把展示文案塞进了只认 Unix 秒的
    `pubdate`，`pickInt` 的 `Sscanf("%d")` 把年份当秒。新增 `metaDateUnix` 供数值
    使用，展示仍走 `metaDateText`。
  - 播放量被截成「6652…」—— 接口给的是「665.2万」，解析回 6652000 再直出，窄列
    放不下。`toCards` 新增 `views_text`（接口文案直出）。
- **搜索抽屉表头带关键词**：抽屉会盖住主窗搜索药丸，标题从「搜索」改成
  `搜索「关键词」`（长词 10 字截断）。
- **主窗位置记忆**：此前只有 `miniWindowPosition`，主窗每次启动、每次退出迷你模式
  都居中。新增 `mainWindowPosition`，启动时恢复、退出迷你时回到上次位置
  （`restoreMainWindow` 一次 `SetBounds`，无记录才居中）；位置轮询主窗 / 迷你窗
  共用，隐藏与最小化时停（避免把 Windows 最小化的 -32000 当成用户选择存下来）。
- **关于对话框**文案压到一行，消除「工具。」孤行。
- 验证：`go test .` 全绿；`internal/view` 全量测试与改动前逐条对比无新增失败
  （24 条既有失败与本机字体/标题栏渲染相关，改动前同样失败）；`-shot` 截图核对
  空态、迷你空态、搜索结果（日期 / 播放量 / 表头）、关于对话框。
- 未验证：多显示器下主窗位置恢复的真实落点（本机无屏幕采集权限）、迷你↔主窗
  切换的实机过渡。

### 还没做（下一批）

- **玻璃材质**：已用上 `plugins/glass`（真 Liquid Glass）——搜索药丸、播放栏、
  弹窗、toast、迷你窗都是 `glass.Glass{}`；只有抽屉面板为性能降级成半透明填充
  （原版那层 `backdrop-filter` 在软件光栅下每帧重算，见「材质策略」一节）。
- ~~**合作视频 badge / 选择合作 UP 主**~~：**已完成**（`collabPicker`）：详情页
  `staff > 1` 时在 UP 名字旁画 `Peoples` 图标键，菜单列出全部参与者（主 UP +
  联合投稿者），选一个就把面板显示的 UP 主换成 TA 并打开 TA 的空间 —— 对齐原版
  `videoInfo` 的 `displayedOwner`。
- ~~**播放缓冲指示**~~：**已完成**（`Player.Buffered()` + 进度条缓冲层）。

### 调试开关（为了截图对照）

`-shot` 截图、`-load-info` 拉当前队列第一条的详情填右栏、`-drawer <key>` 直接
打开某个抽屉、`-modal about|shortcuts|login`、`-toast <文本>`、`-play <n>`、
`-addall`、`-video`、`-playlist`（预填播放列表）、`-danmaku N`（注入假弹幕）、
`-window-pos X,Y`、`-series <id>`。都只在开发时用。

注意：视频弹窗的页面是 `mygo build` 时才内嵌的；普通 `go build` 出的二进制
没有前端资源，弹窗会加载不出来（只有原生 UI 能跑）。要测弹窗用
`go tool mygo build` 或 `go tool mygo dev`。

## 还没做的（已知缺口）

- ~~**外观「跟随系统」深色**~~：**已完成**（2026-11-13）：外观面板第四档
  `system` 读 `mygo.Theme.IsDark()` 并在 `Theme.OnUpdated` 里跟进；落盘的仍是
  `system`（不是解析出的 light/dark，与 auto 同一条规矩），系统读数未知时退回
  按时间（auto）的旧行为。解析函数 `resolveAppearance` 是无头可测的纯函数。

- **系统媒体中心**：**Linux 已接**（`internal/mediactl`，MPRIS：桌面「正在播放」卡片、
  媒体键、锁屏控件，用 `godbus/dbus`）。macOS Now Playing / Windows SMTC 还是
  no-op，接口已留好（`Callbacks`/`Controller`），接上层不用改。
  **为什么没直接写**：两块都是几百行平台 FFI（WinRT COM / ObjC runtime），
  这台机器上既编译不了也跑不了，盲写上去出问题没法定位 —— 要做需要能起
  Windows/macOS 环境的人配合验证；状态帧等纯逻辑已抽出来可以单测
  （`smtcState.same`）。
- **macOS 全局媒体键**：mygo 的 Carbon 热键没有媒体键码，注册会失败（已静默降级）。
- ~~应用内更新~~：**已接**（3.0.0-preview.4）。见下面的「应用内更新」一节。
- ~~评论只有第一页~~：**已修**（弹幕/评论抽屉支持加载更多）。
- **MS Store(MSIX)**：mygo 不产出，应用商店那条链路要单独做。
- **首页/推荐未登录是空的**：B 站接口如此，原版也一样。
- **`PageOptions.Autoplay` 依赖 fork**：mygo PR #167 合入后，把 go.mod 里的
  `replace` 删掉即可。

## 发版：`release-mygo.yml`（已建好）

`release-tauri.yml` 用 tauri-action 构建 Rust 版，mygo 版走不通，所以另建了
`.github/workflows/release-mygo.yml`（推 `mygo-v*` tag 或
`gh workflow run release-mygo.yml -f version=...`）。
各平台产出对比：

| 平台 | mygo `build` 直接产出 | 现有 Tauri 版产出 | 缺口 |
|---|---|---|---|
| macOS | `.app` + `.dmg` | dmg ×2（arm64 / x64） | 无 |
| Windows | NSIS `Setup.exe` | nsis ×2 + MS Store(MSIX) | **MSIX / 应用商店** |
| Linux | `.deb` + `tar.gz` + `install.sh` | deb / rpm / pkg.tar.zst | **rpm、pacman** |

- 需要 Go 1.27+（`GOTOOLCHAIN=go1.27.1` 或 setup-go）
- 需要 `mygo` CLI（`go tool mygo build`）或直接 `go build` + 手工打包
- rpm / pacman 是 workflow 里补的（nfpm + 手工 tar），deb 由 mygo 原生产出
- **应用内更新不兼容**：mygo 用自己的签名格式（`mygo keygen`），与 Tauri 的
  minisign 不同 → 存量用户**无法应用内升级到 mygo 版**，必须手动重装。
  预览版正好可以先验证这一点。

## 已知的取舍

- **`PageOptions.Autoplay` 还没合入上游**（mygo PR #167）。在它合入前，`go.mod`
  用 `replace` 指向 fork；合入后删掉 replace、改回 `github.com/egoist/mygo`。
- mygo 目前 **v0.3.4**，仓库很新，API 会变。`v0.3.0` 对 `ui` 包是破坏性更新。
- 原生 UI 画不了 `backdrop-filter`：液态玻璃靠「半透明填充 + 1px 亮边 + 阴影」
  近似，窗口材质用 mygo 的 `Vibrancy`（Windows 11 / macOS 支持）。


## 安装包体积分析（3.0.0-preview.2 实测）

### 与 Tauri 版对比

| 平台 | Tauri 2.0.37 | mygo 3.0.0-preview.2 | 倍数 |
|---|---|---|---|
| macOS Apple Silicon dmg | 4.05 MB | **4.01 MB** | **0.99x** |
| macOS Intel dmg | 4.30 MB | 4.83 MB | 1.12x |
| Windows x86_64 setup | 3.07 MB | 4.36 MB | 1.42x |
| Windows ARM64 setup | 2.81 MB | 3.66 MB | 1.30x |
| Linux x86_64 deb | 4.61 MB | 5.55 MB | 1.20x |
| Arch pkg.tar.zst | 3.62 MB | 5.43 MB | 1.50x |

### 已经做的优化

1. **macOS 按架构分开出包**（最大的一笔）。原来出 universal 单包 8.77MB，
   里面塞了两个架构的二进制；改成 amd64 / arm64 两个 dmg 后各 4.01 / 4.83MB，
   用户只下自己架构那个。Tauri 版也是分开出的。
2. **`-tags=nethttpomithttp2`**：去掉 net/http 的 HTTP/2 实现。B 站 API 与
   CDN 用 HTTP/1.1 完全够（旧版 Tauri 的 reqwest 也特意 `ForceAttemptHTTP2=false`）。
   每个安装包省约 0.2MB。
3. `-s -w` 已经是 mygo build 的默认行为。

### 剩下的差距来自 Go 本身，不建议再压

按包拆解未 strip 的二进制（21MB → strip 后 14MB）：

| 大小 | 内容 | 能不能省 |
|---|---|---|
| 8.13 MB | `go:func.*` 函数元数据（GC 栈扫描/反射/panic 恢复用） | **不能**。`-s -w` 只删符号表，删不掉元数据 |
| 4.32 MB | mygo 框架（UI 工具包 + 文字排版 + 几百个 purego FFI 绑定） | 不能，都是用到的 |
| 2.59 MB | `crypto`（TLS） | 不能，HTTPS 必需 |
| 1.12 MB | `net` | 不能 |
| 0.61 MB | 我们自己的代码 | — |

**UPX 能做到 2MB 级安装包，但不建议**：UPX 是恶意软件常用的壳，Windows
Defender 等会误报，而且启动要解压。对一个已经上架应用商店的产品不划算。

**结论**：1.2~1.5x 是这个技术栈的合理区间；macOS 已经和 Tauri 持平。


## Linux 包格式验证（3.0.0-preview.2 实测）

mygo 原生只出 **deb**（`cmd/mygo/deb.go` 是唯一的 Linux 打包器），rpm 和
pacman 是 workflow 里自己补的。三种格式逐个验证过：

| 格式 | 来源 | 验证方式 | 结果 |
|---|---|---|---|
| `.deb` | mygo 原生 | `dpkg-deb -I` / `-c` | ✅ 依赖 `libgtk-3-0 \| libgtk-3-0t64, libwebkit2gtk-4.1-0`，装到 `/opt/bili-fm` |
| `.rpm` | nfpm | `bsdtar -tvf` + 手工解析 header | ✅ magic/版本/架构/header 结构合法，文件清单正确 |
| `.pkg.tar.zst` | 手工 tar | `pacman -Qip` / `-Qlp` | **❌→✅ 一开始是无效的**，见下 |
| `.tar.gz` + `install.sh` | mygo 原生 | 假 HOME 沙箱实装 | ✅ 装到 `~/.local/bili-fm.app`，命令与桌面项都建好 |

### 踩到的坑：pacman 版本号不能含 `-`

第一次生成的包 pacman 直接拒绝：

```
错误：软件包 bili-fm-3.0.0-preview.2-1 的元数据无效（软件包版本包含无效字符）
```

pacman 的版本格式是 `pkgver-pkgrel`，**pkgver 里不允许 `-`**；Arch 也没有
Debian / rpm 那种 `~` 预发布约定。改用 `.`（`3.0.0.preview.2-1`）后正常。
顺带补了 `.MTREE`（pacman 的文件完整性清单，缺了会警告）。

顺带记录：deb 用 `~`（mygo 自己处理的），rpm 用 `~`（nfpm 自动把 `-preview`
规范成 `~preview`），pacman 用 `.` —— 三家的预发布约定各不相同。


## 应用内更新（3.0.0-preview.4 起可用）

### 密钥

- **算法**：Ed25519（`mygo keygen` 生成）。公钥 `ziZNrW3/2vAI+e+geB6RTlQ/dYvBgEiqdWAbu0cwJjY=`，
  写在 `mygo.json` 的 `updates.publicKey`，**可以公开**（它本来就编译进应用）。
- **私钥**：只在本机 `~/.config/mygo/update-keys/mygo-update.key`（权限 600）
  和 CI secret `MYGO_UPDATER_PRIVATE_KEY` 里。**绝不能进仓库**（已核对全历史无泄漏）。
- **丢了会怎样**：存量用户再也收不到更新（应用只认这把公钥签的包）。

为什么不用 SSH 密钥：`~/.ssh/id_rsa` 是 **RSA 3072**，两个更新器都只支持
Ed25519，算法都不同；而且 SSH 私钥是身份凭证（能推代码、登服务器），把它放进
构建环境风险太大，轮换 SSH 密钥还会直接断掉更新通道。

为什么不用 Tauri 那把：都是 Ed25519，技术上能转换，但清单格式不同（Tauri 是
`latest.json`，mygo 是 `update-<target>.json`），复用省不了任何事，反而一旦
转换出错两条通道一起坏。

### 更新源

`updates.github: vst93/bili-fm` + `tagPrefix: mygo-v`。tagPrefix 是必须的 ——
仓库里还有 Tauri 版的 release（tag 形如 `2.0.37`，而且是最新 release），
不加前缀 mygo 会去找错 release。

### 哪些安装方式能自更新

| 安装方式 | 装到哪 | 自更新 |
|---|---|---|
| macOS dmg | `/Applications` | ✅ |
| Windows NSIS setup | `%LOCALAPPDATA%\Programs` | ✅ |
| Linux tar.gz + install.sh | `~/.local/bili-fm.app` | ✅ |
| Linux deb / rpm / pacman | `/opt/bili-fm` | ❌ 由包管理器负责 |

不能自更新时 `Updater.Enabled()` 返回 false，用户点「检查更新」会看到原因。

### 验证

发布流程里加了自动校验：逐个读 `update-*.json` 的 url，确认对应文件真的在
release 里，不在就直接让 workflow 失败。

加这道校验是因为踩过一次：第一版把 Linux 归档改名、又漏传了 darwin/windows
的归档，结果 **6 个清单全部指向不存在的文件**，应用内更新会在所有平台 404，
而且只有用户点了更新才会发现。

## 给框架补了「位图旋转」能力（2026-10）

唱片 22s 一圈的旋转在 mygo 里本来做不了（`Rotate` 只对矢量图标生效：
`paint.go` 只在 `kindIcon` 分支把角度传给渲染器，位图那条分支收不到）。
给框架打了补丁：`scene.Op` 新增 `Rotation`，CPU 渲染器的 `raster.image`
遍历旋转后包围盒、逐像素做逆变换取源像素（裁剪仍用原始 Rect 的 Radii，
所以旋转的封面依然是圆的），`Element.Rotate` 同时设置 Icon 与 Image 的角度。

**已作为 PR egoist/mygo#201 提交上游，等合并。**
本地 fork 已放弃（框架发版很频繁，维护 fork 的成本大于收益），
`go.mod` 的 `replace` 指回官方版本；等上游合并后直接用官方能力，
在那之前唱片保持静止。GPU 渲染器暂时忽略 `Rotation`（本机是 CPU 渲染）。

## 进度条这一块踩过的坑（2026-10，重要）

底部进度条前后回归过四五次，根因全是**对框架 API 的理解错了**，
不是逻辑写错。记在这里免得再犯：

1. **`Element.Dragging()` 不是指针拖动。** 它是 HTML5 拖放
   （`rt.drag`，只有调用 `ui.Drag()` 建立拖放源时才非空）的接口，
   对 Slider **永远返回 false**。用它判断「用户是否在拖进度条」=
   点击和拖动全都不触发。
2. **`Element.Pressed()` 不能用于「是否按住」。** 它要求指针在元素
   矩形内（`Rect{s.vx,s.vy,s.vw,s.vh}.Contains(pointerX,pointerY)`），
   而进度条轨道只有 6px 高——拖动时指针稍一偏离就返回 false，
   会被误判成松手（表现为「拖到一半失效/跳回」）。
   **正确信号是 `Element.Dragged()` 的 `ok`**：它就是 `st.pressed`，
   与元素矩形无关。
3. **框架的输入处理在「每帧构建之后」跑**（`runtime.go` 里
   `rt.view()` 之后才 `rt.applyInputs()`）。所以应用侧在构建阶段写
   绑定的 `*value` 是安全的（会在 `applyInputs` 里被指针位置覆盖）；
   但**不能用旧值去覆盖它**——松手当帧必须先读值发 seek、再做跟随，
   顺序反了就是「松手跳回原地」。
4. **「跟随播放位置」和「用户拖动」争同一个 `*value`**：用
   `SeekBusy`（seek 在跑）+ 一个 250ms 的交接窗口把两者错开，
   否则每 500ms 的进度上报会把滑块拽回去。

现在这段逻辑抽成了纯函数 `progressPlan`（`internal/view/state.go`），
四条不变量由 `TestProgressPlan` 的 7 个子测试钉住。

## 进度条视觉：自绘而不是用现成控件

原版这条轨道是纯 CSS 的：6px 高、左右内缩 7px（= 滑块半径）、1px 白边、
已播部分 90° 青 `#2dd4bf` → 蓝 `#0284c7` 渐变、滑块 14 圆 + 白边 + 蓝投影。
框架默认的 `Slider` 只有一条素色轨道，达不到这个质感，所以改用
`SliderBase`（只提供取值，不带外观）+ `Element.Draw` 自绘轨道/滑块/填充。

`SliderBase` 与 `Slider` 共用同一个 `sliderInput`，输入行为完全不变
（`Dragged()` / `Changed()` 照旧）。`PaddingX(7)` 让取值区间两端各缩进
一个滑块半径，滑块圆心才能走到轨道的两个端点（原生 range 的行为）。

## 端到端验证进度条（Xvfb + xdotool）

进度条的交互光看代码判断不出来，`./check-e2e.sh` 会在 Xvfb 里真跑一遍：
用 xdotool 按下拖动再松手，然后检查日志里有没有出现 seek 的痕迹
（`flushProgress` 会打「上报播放进度失败」或「跳转失败」）。
需要 `Xvfb`、`xdotool`、`imagemagick`。**只用于本地排查，CI 里不跑。**

## 一个**有意为之**的平台差异：Linux 上的玻璃质感

原版在 Linux 上把玻璃材质整体降级成近乎不透明的白：

```css
body.platform-linux #root {
    --glass-bg: rgba(255, 255, 255, 0.92);
    --glass-blur: none;
    --liquid-bg: rgba(255, 255, 255, 0.9);
    --liquid-blur: none;
}
```

注释写明了原因：Linux 的窗口管理器渲染不了外层圆角，而 webkit2gtk 上做
backdrop-filter 代价太高（原版在别处也写了「去掉全窗 blur 滤镜（GPU 最大
单项）」）。

**mygo 没有这个限制**——它的 CPU/GPU 渲染器能正常做背景模糊，本机在
Xvfb 里跑出来的截图里玻璃层是真模糊的。所以这里**保留玻璃质感**，
不回退到 Linux 那份不透明白：那份是给 webkit2gtk 打的补丁，不是设计意图，
照搬只会让界面比原版在该平台上的**意图外观**更差。

（macOS / Windows 上原版用的就是半透明 + 模糊，与我们的取值一致。）

## 原版 CSS 里「后面的规则覆盖前面的」要注意

`#video-desc` 在 globals.css 里出现了两次（717 行和 2326 行），
后者生效：`#9ca3af` → `var(--studio-muted)`、`margin-top: 6px` → `14px`、
加 3 行截断。对照尺寸时**必须往后看有没有覆盖规则**，否则会照抄到已经
失效的旧值。对照抽屉表头、卡片等其它样式时同理。

## 材质策略：用框架的 Liquid Glass，不复刻原版手搓玻璃（2026-10）

原版那套玻璃是「半透明白底 + 1px 白边 + inset 亮线/暗线 +
`backdrop-filter: blur()`」，本质是在 CSS 里手搓玻璃。mygo 有真正的
Liquid Glass（`plugins/glass`）：边缘折射、1px 描光聚光、可选的按下生长，
在 GPU 与 CPU 上由同一套着色器画出来，各平台一致。

所以**材质这一层不再照抄原版**，改用：

| 场景 | 用什么 |
|---|---|
| 结构面（播放栏、mini 播放栏、抽屉、模态框、Toast、弹层、搜索药丸、卡片、tab） | `glass.Glass{}` |
| 有「激活」色的小控件（EQ/恰饭开、tab 选中、卡片在播） | `glass.Glass{Tint: …}` |
| 主操作（播放键） | `glass.Glass{Interactive: true}` —— 按下时玻璃会长大，这是原版手搓 inset 想表达而做不到的 |
| 压在封面/照片上的小键 | `glass.Glass{Style: glass.Clear, Tint: 深色}` —— Clear 几乎不染色，只做轻微折射 |
| 常态无框的小图标键（内容操作行、dock、顶部分区） | **常态透明**，只在悬停/激活时铺玻璃 |

最后一条是实测调出来的：原版 `.nav-icon-btn` 常态是「透明 + 一点径向高光」，
给每颗都铺一块玻璃会显得"每个图标都套了个盒子"。判断依据就是
**原版有没有常驻底色/描边**：有（播放栏按钮、抽屉表头按钮、tab）就常驻玻璃，
没有（内容操作行、dock、顶部分区）就只在悬停/激活时铺。

另外玻璃面上**不要再叠手搓的 1px 边框与 inset 亮/暗线**——玻璃自带描光，
两层描边会显脏。

### 踩坑：`fill` 只有一个，Material 与 Background / LinearGradient 互相覆盖

`Element.Material` 设 `fill = fillMaterial`；`Background` 只在
`fill == fillGradient` 时才改回 `fillColor`；`LinearGradient` 直接设
`fill = fillGradient`（**会把 Material 整个顶掉**）。后果：

- `Material(glass.Glass{}).Background(白 .82)` 里的底色是**空操作**（被静默忽略）；
- 之前 Toast 写成 `Material(...).LinearGradient(...)`，等于一直没玻璃。

所以「一层颜色 + 一层玻璃」必须拆成两个元素（外层玻璃 + 内层
`PassThrough` 的颜色叠加），不能靠链式调用堆在同一层。

### 性能

实测应用是**按需重绘**（20 秒里不到 60 帧，多数是图片到位时触发的），
空闲时 0% CPU。所以玻璃的着色器成本可以忽略。若以后加入常驻动画
（例如封面旋转），需要重新测。

## 「锁里做 I/O」这一类卡顿（2026-10，修了两处 22 秒）

界面卡顿不一定在界面代码里。实测抓到两处**22.4 秒**的冻结，根因是同一个
模式：**某个锁在持有期间做了网络 I/O，而 UI 线程上的操作要拿同一把锁**。

1. `Player.Play` 握着 `p.mu` 调 `newPipeline()`，而它里面
   `m4a.NewReader(rf)` 要走 HTTP 解析 MP4 头。UI 上的 SetSpeed/SetVolume
   全卡住。→ 改成「锁外建流水线、锁内只做交换」，建好后用**当前值**重新
   套一遍 speed/eqOn（建的那几秒里用户的改动不能被快照吃掉）。
2. `pipeline.setEQ` 要拿流水线的锁，而 `Read`（oto 取数据的 goroutine）
   会在 `io.ReadFull` 网络读时长期持有它。→ `Compressor` 自己就有锁，
   那层流水线锁纯属多余，删掉。

同一模式还顺手修了 `reportLoop`：它握着 `p.mu` 调 `cur.state()`
（要拿流水线锁），每 500ms 就可能把 UI 挡一次。

**教训**：排查界面卡顿先看有没有「锁 + I/O」，而不是先怀疑渲染。

### 怎么查这类问题

`prefs.go` 里的 `dbgSlow(name, fn)` 会给一段操作打点，超过 30ms 才打印。
播放栏的所有操作都套了它。配合 `xdotool` 脚本依次点击各控件，日志里
出现 `[slow]` 就直接指到具体哪一步 —— 比盯着代码猜快得多。

## 音频流水线的设计（2026-10 重整）

这一块出过几次问题（倍速卡死、EQ 卡 22 秒、均衡把声音压没），根因都是
**局部补丁**式的改法。这里把整套设计写清楚，以后按这套判断。

### 数据流

```
HTTP Range 流
  └─ go-m4a 解封装（m4a.Reader，支持 SeekSample 直接定位到帧）
      └─ AAC 解码（aacpcm → s16le 交错）
          └─ WSOLA 变速不变调
              └─ 压缩器（音量均衡）
                  └─ 重采样（仅当流的采样率 ≠ 输出上下文采样率）
                      └─ s16le 字节 → oto 声卡输出
```

### 锁的模型（三把，各管一块）

| 锁 | 保护 | 谁在用 |
|---|---|---|
| `Player.mu` | `cur`/`op`/`speed`/`eqOn`/`vol` 这些**指针与标量** | 所有 Player 方法 |
| `pipeline.mu` | 解码器、输入输出缓冲、seek 重建 | `Read`（oto goroutine）、`seek` |
| `pipeline.wsMu` | **只有 `ws` 这一个指针** | `position()`、`setWS()` |
| `Compressor.mu` / `WSOLA.mu` | 各自的内部状态 | 各自的方法 |

**铁律：不许握着任何一把锁做网络 I/O。**

- `Play` 在锁外建流水线（`m4a.NewReader` 要发 HTTP），进锁只做交换；
  建好后用**当前值**重新套一遍 speed/eqOn（建的那几秒里用户的改动不能被
  快照吃掉）。
- `Read`/`seek` 里的网络读必须在 `pipeline.mu` 内（要与重建互斥），
  所以**任何会被 UI 线程或上报循环调用的读写都不能用这把锁**——
  `setEQ` 因此走 `Compressor.mu`，`position()` 因此走 `wsMu`。
- 违反这条的后果不是"慢一点"：实测 UI 卡过 22 秒。

### WSOLA 的游标：必须增量推进

合成端的标称分析游标 `pos` **只按 `hop × 当帧速度` 增量前进**，不写成
`frame × step`：

- `frame × step` 里 `step` 含 speed，改一次倍速会把**过去所有帧**也按新
  速度重算 —— 播 1 分钟后切 2x，游标一次性向前跳 1 分钟的源音频，输入
  永远跟不上，`produce()` 再也产不出东西 → **音频卡死、进度乱跳**。
- 增量推进时，改速度只影响**之后**每帧前进的距离，游标连续。
- 原来的写法是为了防漂移（不能用 `posPrev + step` 递推，因为互相关每帧
  能挪 ±search）。现在两者兼顾：**游标走标称值，互相关只决定"实际取哪
  一段"，不进游标**。`posPrev` 保留下来只作相似度模板。

改速度的契约：**任何时刻改速度都必须连续、不许停顿、不许让源位置回退**。
`TestWSOLASpeedChangeMidStream` / `TestWSOLAManySpeedChanges` 钉住这条
（含 0.5x/0.75x/2x/3x、以及连点档位）。

### 音量均衡：压缩 + **补偿增益**

原版用 Web Audio 的 `DynamicsCompressorNode`（threshold -50 / knee 40 /
ratio 12 / attack 0 / release 0.25）。它自带**自动补偿增益**（让 0 dBFS
输入仍是 0 dBFS）—— 只抄压缩曲线不抄补偿，就是"一开均衡所有声音变小"。
起音必须是瞬时的（原版 attack: 0）：用平滑包络会在峰值处停在"较低电平
对应的高增益"上，把满幅内容抬过 1.0 造成削波。

**2026-10-15 用户要求升级（已实现，有意偏离原版）**：「音量均衡效果太差，
感觉基本就是把小音量调大」。根因就是上面那条**固定**补偿增益 —— 它对安静
内容是一记 +45.8 dB 的常数抬升、对响亮内容几乎不动，压缩曲线等于没起作用。
现在改成 RMS 检测（200ms 滑动平均）+ 按目标响度（-5 dBFS RMS）反算 makeup
（`target - curve(target)`，不再是常数）+ 一级硬限幅保住不削波；threshold
由原版的 -50 提到 **-40**，让目标响度附近的内容几乎原样输出。切换过渡的
0.06s 也顺手对齐了原版 `EQ_TRANSITION_SECONDS`（此前写死的 0.12 是错的）。
均衡键图标同时按用户要求**换回 mygo 版自带的 16 画布竖线**（不跟原版的
icon-park Equalizer，见 `state.go` 的 iconEQ 注释与 `TestEQIconStaysMygoBars`）。

## mygo v0.4.6 升级评估（2026-10）

`app/go.mod` 从 v0.4.5 升到 **v0.4.6**（`require` 与 `replace` 同步，`go mod tidy`
后 go.sum 只多两行）。逐条读 release notes 对应 PR 的源码后，本项目实际能用上
的只有 **#258/#259（裁剪遮罩）**；其余是「用不上」——不是没读，是读完后确认
自然用点不存在：

| PR | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| #273 | `package audio` 播放音频 | 我们有自己的 `internal/media`（WSOLA 变速不变调 + 均衡/压缩器 + oto 输出）。`audio` 的 `SetSpeed` 是**变速变调**（像唱片），没有均衡/压缩，替不了核心；`OpenStream` 只吃 `io.ReadSeeker` 的已解码流。只拿它当输出汇，得把整条流水线包成自定义 `Decoder`——大改、无头验证不了（CI 没声卡）、用户可感知收益为零。**不采用** |
| #258 | 只给需要 transform 的 clip 打遮罩 | **采用（升级即生效）**：抽屉面板/卡片/圆角胶囊数量多，v0.4.5 里只要画面里**任何**一个元素带 transform（比如播放中旋转的唱片），整帧所有圆角 clip 都会被 mask。 |
| #259 | 遮罩按 run 光栅化、跨帧保留 | **采用（升级即生效）**：实测见下。 |
| #248 | 文本布局缓存按「最近使用的工作集」保留 | 本项目布局工作集远小于旧的 8MB 预算（300 张卡 + 抽屉实测每帧只新建 0~3 个布局），不触发旧版「顺序复用互相驱逐」。**不采用（无收益）** |
| #254 | `OnScroll` 让终端接管滚轮 | 只在 `plugins/terminal`，本项目不用终端。**不适用** |
| #252 | 进场元素跟随不参与动画的布局 | 本项目没有用 `ui.Transition` / `Enter`（抽屉走布局位移、卡片走 `AnimatePose`）。**不适用** |
| #250 | toast 出现时恢复 popover 焦点 | 音量/倍速弹层是**手绘**的（absolute + scrim），没用 `ui.Popover`；`corePopover` 的焦点恢复不涉及。**不适用** |
| #247 | Windows 恢复最大化窗口内容 | 主窗没用 `StateKey`（不做窗口状态持久化）。**不适用** |
| #257 | 只在视图显示焦点时才因焦点变化重绘 | `home.go` 搜索框用了 `FocusWithin()`，`focusRead` 为真，焦点变化仍重绘——对我们无差别。 |

### #258/#259 实测（改前 vs 改后）

无头 `ui.Tester` 用的是**纯 Go 软件光栅器**（`internal/raster`），它不走 GPU 的
裁剪遮罩路径，所以 app 级的 build/layout/paint/present 看不到这两个 PR 的收益。
下表是 300 张卡、抽屉滚动、scale 1/2、逐帧帧日志（`MYGO_FRAME_STATS=all
go test -tags perfmeasure -run TestPerfNoCovers`）的聚合：

| 版本 | present avg / p50 | build avg | layout avg | paint avg | scroll（一次 Scroll 含 settle） |
|---|---|---|---|---|---|
| v0.4.5 | 65.0 / 53.9 ms | 0.30 | 0.40 | 0.17 | 695.9 / 808.5 ms |
| v0.4.6 | 56.0 / 43.5 ms | 0.26 | 0.34 | 0.15 | 639.0 / 793.8 ms |

差异在噪声范围内（软件光栅器两版逐字节一致）。

这两个 PR 真正改的是 GPU 路径（`internal/gpu`）里 `raster.ClipMask` 的光栅化
算法。用 mygo 自己的 `BenchmarkClipMaskRoundedCard`（同机同场景：3400×2000 圆角
卡 @2x + 嵌套 cell）对两版源码直接实测：

| 遮罩 | v0.4.5（逐像素） | v0.4.6（按 run） | 提速 |
|---|---|---|---|
| 圆角卡 3400×2000 | 123.3 ms | 1.94 ms | ~63× |
| 嵌套 cell 1900×64 | 4.12 ms | 0.011 ms | ~370× |

复现（在模块缓存里直接跑，不改仓库；v0.4.5 需先把同场景 benchmark 拷进源码副本）：

```sh
(cd "$(go env GOMODCACHE)/github.com/egoist/mygo@v0.4.6" && \
  GOFLAGS=-mod=mod GOPROXY=off go test -run x -bench BenchmarkClipMaskRoundedCard -benchtime 20x ./internal/raster/)
```

`#259` 的「跨帧保留」在 GPU 里是 `idleMaskBytes = 32MB` 的 LRU 遮罩槽：变换元素
来了又走时不再重光栅化，slot 也从「按下标」改成「按 shape+area」，抽屉开合导致
clip 顺序变化时不会整批失效。

### 顺手修的测量 bug

`perf_measure_test.go` 原来把 `tst.Scroll(...)` 之后那次 `tst.Frame()` 计时——
但 `Scroll` 自己已经 settle（真的渲染了那一帧），后面那次 Frame 是场景没变的
**空帧**（实测 ~0.5ms）。所以旧的 scroll 数字（1.4ms）其实什么都没量。现在计时
包住 `Scroll` 本身，scroll 数字变成真实的渲染成本（~640–800ms，软件光栅）。

## mygo v0.4.7 升级评估（2026-10）

`app/go.mod` 从 v0.4.6 升到 **v0.4.7**（`require` 与 `replace` 同步；`go mod tidy`
顺手清掉 go.sum 里残留的 v0.4.5 行）。逐条读 release notes 对应 PR 的源码后，
**没有自然用点**，只升级不改代码：

| PR | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| #275 | `Bitmap.Pixelated` 放大时按像素方块画 | 本项目没有像素画。唯一「像素状」内容是登录二维码，但原版（Tauri）用 `QRCode.toDataURL({width:200})` 生成 200px 图再显示到 160px——是**缩小**，而 Pixelated 只在放大时生效（doc: “Where it shows smaller, it is as smooth as any”）。强行改成「按模块分辨率生成 + 放大」反而偏离原版。 | **不适用** |
| #276 | `Painter.ImageRegion` 画位图子区域（+ FlipX/Y/Tint） | 本项目没有雪碧图/图集，封面一律 `Fit(Cover)` 整图裁切，无子区域需求。 | **不适用** |
| #277 | `Painter.Transform` 在 `Draw` 回调里变换所画内容 | 本项目唯一的 `Draw` 回调是播放进度条（`paintTimeline`，纯矢量路径，无变换需求）；唱片旋转走元素级 `AnimatePose`（且刻意避免每帧重建视图，见 home.go 注释）。 | **不适用** |
| #286 | `ui.Canvas` 离屏画布（画一次、每帧当图显示） | 最接近的候选是窗口背景那 4 条时段渐变。但（a）mygo 的 GPU 渲染器把同帧所有 op 批进一个 scene pass，渐变只是片元着色器，改成纹理采样收益很小；（b）画布按窗口设备像素分配（1400×900@2x ≈ 20MB 常驻），比 4 条渐变昂贵；（c）软件光栅路径下 image op 是逐像素 4 抽样双线性（见 .pending-bugs.md 的实测），可能比渐变填充还慢——本项目 Linux 正是软件光栅瓶颈；（d）还要处理 resize/时段切换重建。**无收益** |
| #285 | `audio.Player.SetLoopRange` 循环片段 | 本项目的「单曲循环三态」是切歌级循环（`internal/media`），不是片段循环。 | **不适用** |
| #278/#282/#283/#284/#287 | sprite benchmark / farm·mayoi 示例 / gamepad / `game.View`·`game.Camera` | 只在 `plugins/game` 与 examples，本项目非游戏。 | **不适用** |

升级本身无行为变化（v0.4.7 对 `ui`/`scene`/`raster` 的改动全是新增 API，没有改
现有语义），`./check.sh` 全绿。

## mygo v0.6.3 升级评估（2026-10）

`app/go.mod` 从 v0.6.2 升到 **v0.6.3**（`go mod tidy` 后 go.sum 只多/换了 mygo 两行，
顺手把 mygo 自己也要的 `golang.org/x/net` 记成 indirect）。逐条读 release notes
对应 PR 的源码后：**能用上的都是「升级即生效」的框架侧改动**，业务代码没有新的
自然用点；额外做了四处应用侧分配优化（见下）。

| PR | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| #640 | 文本布局缓存给「大段落」留出**与最近几帧共存的预算**（8MB 以上、最多 32MB，只看 8 帧内没被用到的条目来腾地方）+ 绘制一段文本时 `inlineTransforms` 只查一次 | 视频简介、长评论正文是大段落；按旧规则超过 8MB 的布局**永不缓存**，每次重建都要重新断行成型（抽屉翻页/滚动时正好每帧都在重排）。 | **采用（升级即生效）** |
| #610 | Windows/D3D11：**这一帧画出来和上一帧一样**（动画移动不足一像素）时，不再以主线程能跑多快就多快地重画，而是等显示器下一次刷新 | 唱片旋转、氛围光/洗光过渡里经常出现亚像素位移。此前这些帧在 Windows 上是空转（CPU 拉满、帧率虚高、别的窗口被抢），现在按 60Hz  paced。 | **采用（升级即生效）** |
| #624 | `ui`：隐藏状态的滚动条**不吞点击**（按上一帧是否真的画了滚动条判断），命中直接穿到下面的内容 | 本项目的列表滚动条只在悬停/拖动时显示；此前贴着右缘点最后一行/卡片时会被那条看不见的轨道吃掉，点了没反应。 | **采用（升级即生效）** |
| #650 | Metal：字形图集显式按 mip 0 采样 | macOS 上文字更锐（此前图集有 mip 时按级别插值，小字号发糊）。 | **采用（升级即生效）** |
| #658 | 文本框自己消费按键，Windows 上 Edit › Paste 的 Ctrl+V 不会再粘贴两次 | 主窗搜索框、迷你窗标题都用文本框；修的是「一次粘贴出现两遍」。 | **采用（升级即生效）** |
| #647 | Windows：WebView2 事件回调的 token 地址**随调用传**，不留在会移动的栈上 | 视频弹窗（`internal/video`）就是 WebView2 窗口，事件回调（导航/关闭/状态回传）正是这条路径。 | **采用（升级即生效）** |
| #621 | `mygo.CompileContentRules` + `PageOptions.ContentRules`：WebKit 内容拦截规则（拦加载 + `css-display-none` 隐藏元素） | 唯一的页面是视频弹窗，它加载的是**本地 `video.html`**，`src` 走本地代理的 MP4（`internal/proxy`），页面上没有任何第三方广告/追踪请求可拦。为它造规则只会拦到自己。 | **不适用** |
| #606 / #605 / #658 之外的 diff 视图与 ConPTY | 差异视图折叠、终端清屏 | 本项目不用 `ui/editor` 的 diff 视图、不用终端插件。 | **不适用** |
| #612 | Windows：隐藏标题栏 + 有窗口材质时，最大化窗口不再冒出 DWM 的 caption 键 | 主窗在 Windows 上是 Frameless + 自绘键、且 `DisableMaximize`，根本不会最大化；视频弹窗 Frameless 但不用材质。 | **无影响** |
| #627 | `ui.Table` 最后一列不再给一条「拖了也没用」的拉伸边 | 本项目没用 `ui.Table`。 | **不适用** |
| #641 | `DocumentsOptions.Equal` 在文档锁放下之后再调用（原来会死锁） | 本项目没用 `mygo.Document`。 | **不适用** |

### 应用侧：每一帧都在建的「聚光描边路径」改成缓存（本轮）

升级后顺手用**精确**的分配计数（不是 `-memprofile` 的采样估计）量了一帧的成本：

```sh
go test -tags perfmeasure -run XXX -bench BenchmarkDrawerFrameAllocs -benchtime 60x ./internal/view/
```

场景是稳态抽屉卡片网格（300 卡、虚拟化、无封面），每轮上下各滚一行（每次都真的重绘）。
改前/改后：

| 指标 | v0.6.3 原样 | 本轮改后 |
|---|---|---|
| 每帧分配字节 | 911,802 B | **267,530 B**（−71%） |
| 每帧分配对象 | 12,241 | **7,740**（−37%） |

四处改动（都是纯应用侧，像素结果不变 —— 描边/卡片/日期的既有像素测试全绿）：

1. `playerbar.go` 的聚光环路径缓存（`rimPathCache`）。描边画在 `Draw`/`DrawOver`
   回调里，**每一帧都跑**（唱片旋转这种只重绘不重建的帧也一样）：一圈环是外圈 +
   内圈两条闭合路径（20 条 pathCmd），大表面还要拆成 12 块各建一条。改前
   `ui.(*Path).CubeTo` 一项就占总分配量的 22%、`playerRimRingParts` 再占 14%。
   现在按 `(rect, radius, width)` 缓存几何（不缓存颜色 —— conic 停靠点随 opacity
   变），上限 64 条/每种、合计常驻 ≈150KB，超出按 map 随机淘汰。
2. `playerRimConicStops` 按 opacity 缓存，基色提到包级（不再每次 `ui.Hex` 解析）。
3. `drawer.go` 的 `(*App).card` 不再让整张 `Card`（≈340 字节）逃逸：闭包只捕获
   `bvid`。`cardSpec.Fields` 从切片改成内联 `[4]cardField` —— `spec` 里存闭包必然
   逃逸，切片字段就等于**每张卡每帧**多一次底层数组分配。
4. `state.go` 的 `pubdateCandidates` 加长度/格式快路径：`time.ParseInLocation` 的
   layout 只接受正好 10 位的 `YYYY-MM-DD`，而卡片上的时间绝大多数是 `09-11` /
   `昨天` / `3天前` —— 改前每张卡每帧都白建一个 `time.ParseError`（fmt 级别的
   分配 + 格式化），占总对象数的 ~11%。

墙钟时间：这台机器上（软件光栅 + 其他负载）逐次波动 ±30%，量不出可信差异；
分配数才是可比的 —— 它直接决定 GC 频率，而 GC 是「播放中 60fps 动画」这类
常驻重绘场景里最常见的掉帧来源。新增 `BenchmarkDrawerFrameAllocs`（`perfmeasure`
tag，不进 `./check.sh`）与 `playerrim_cache_test.go`（`AllocsPerRun` 钉住稳态
零分配、键包含 rect/radius、缓存封顶）。

## mygo v0.7.0 升级评估（2026-10）

`app/go.mod` 从 v0.6.4 升到 **v0.7.0**（go.sum 只换 mygo 两行）。逐条读
release notes 对应 PR 的源码后：**能用上的仍然是「升级即生效」的框架侧改动**，
业务代码只有**配置**和**发版脚本**两处必须动，其余读完后确认没有自然用点。

先给结论：`go vet` / `go tool mygo vet` / 全包测试 / 六平台编译全绿；
`-shot` 截图与升级前一致；每帧分配（`BenchmarkDrawerFrameAllocs`，300 卡稳态
滚动）**268,533 B / 7,740 objects**，与 v0.6.3 那轮记录（267,530 B / 7,740）
持平 —— 升级本身没有引入每帧开销。

| PR | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| #759 | **只重绘「要求重绘」的那几个图元**：一帧如果只有动画在动（`AnimatePose` / `Painter.AnimationFrame`），只跑那几个回调，把结果替换进上一帧的 scene，不再整窗重画 | 本项目到处是「只动不重建」的动画：唱片自转（`home.go` 的 `AnimatePose`）、卡片悬停上浮 / 按压（`theme.go` 的 `pressScale`）、设置菜单条目、合作 UP 主选择器、播放列表行。这些帧此前要把整窗的背景/光罩/氛围光/播放栏重新跑一遍。 | **采用（升级即生效）** |
| #754 | GPU 上**按多个损伤矩形分别重绘**，不再取它们的并集 | 列表滚动：上下两行的损伤矩形并集是整条横带（含背景、播放栏），分开重绘只碰两行。 | **采用（升级即生效）** |
| #726 / #795 | **只做平移的 clip 折叠成普通矩形**，不再每帧打遮罩 | 抽屉卡片列表、播放列表行都在一个滚动容器里（clip 只跟着滚动平移）；此前每帧给整块打一次遮罩。 | **采用（升级即生效）** |
| #758 / #756 | 画在内存里的帧（GDI / CPU 渲染）**按显示器刷新率节流** | 本项目给用户的 CPU 渲染开关（`BILIFM_LOW_MEMORY=1` / `BILIFM_GPU=0`，见 `memory.go`）在 Windows 上就是「画在内存里」：此前动画帧会跑成每秒上千帧，现在跟着刷新率走。 | **采用（升级即生效）** |
| #757 | 圆环与阴影按圆角分带绘制（band 跟着圆角走） | 播放栏的圆角描边、卡片阴影、玻璃面板投影都是圆角阴影。 | **采用（升级即生效）** |
| #769 | 磁盘镜像与 Windows 安装器**按 slug 命名**：`mygo build` 产出 `bili-fm-setup-<ver>-<arch>.exe` | `release-mygo.yml` 的收集步骤按 `*Setup*.exe`（大小写敏感）找安装包 —— 0.7.0 之后**匹配不到**，安装包会静默漏传，同 workflow 的 store / Tauri 迁移 job 再硬失败。 | **必须改**（已改：两代名字都收，且找不到就 exit 1） |
| #768 | 新增 `slug` 配置项（CJK 名转拼音） | 本项目 `name` 是 ASCII（推导值就是 `bili-fm`），但显式钉死它，避免以后改名或改推导规则把已发布文件名换掉。 | **采用**（`mygo.json` 加 `"slug": "bili-fm"`） |
| #782 | Windows `windows.displayName`（可执行文件名与显示名分离）+ `publisher` | `publisher` 之前是空的（Windows「设置 → 应用」与文件属性里没有发布者）。`displayName` 用不上（名字本来就是 ASCII）。 | **采用 `publisher`** |
| #727 | Linux Wayland：无边框窗 / 隐藏标题栏窗开始带 GTK 的 CSD（投影 + 描边 + 从边缩放） | 主窗在 Linux 上是 `Frameless`、非透明 → 0.7.0 起会多一圈 GTK 投影/描边（原 Tauri 版 `decorations:false` 没有）。透明窗（桌面字幕）、panel、X11 不受影响。 | **先保持框架默认**；判定与原版不符时给主窗加 `DisableShadow: true` 即可回到 0.6.4 观感 |
| #765 | macOS：拖拽区**轻按即拖**（不必先等双击判定） | 标题栏、迷你窗标题栏、桌面字幕都是 `DragWindow()`。 | **采用（升级即生效）** |
| #800 | Linux：原生 UI 支持触摸屏滚动 / 捏合 / 点按 | Linux 平板/触摸本上列表可滚。 | **采用（升级即生效）** |
| #805 / #806 / #747 | 退出竞态、macOS 更新替换 bundle 后 Dock 图标保留、经 Launch Services 重启 | 应用内更新走 `up.Install` + `App.Relaunch`（`prefs.go`）。 | **采用（升级即生效）** |
| #654 | **`mygo.NowPlaying`**：一套代码覆盖 MPRIS / SMTC / MPNowPlayingInfoCenter + 媒体键 | 能替掉 `internal/mediactl` 那 ~1300 行平台代码。**不迁**，两个硬理由：① 它只给 Play/Pause/Stop/Next/Previous/Seek，本项目 MPRIS 还实现了 `Volume`/`Rate`/`LoopStatus`/`Shuffle` 四个**可写**属性（`playerctl volume` / `loop` / `shuffle` 能用），迁过去是功能倒退；② 它要 `Artwork []byte`（应用自己抓图），现实现传 `ArtURL` 让系统去取。真要迁，先定「MPRIS 扩展属性」的替代方案。 | **不采用（本轮）** |
| #761 | `Updater.SetPrereleases`：让选了 beta 的用户收到 prerelease | 本项目预览版发的就是 GitHub **prerelease**，所以预览版用户现在其实收不到更新。但 `update_source.go` 的「Gitee 优先」传输层把 `/repos/.../releases` 列表请求**合成成一条最新正式版**，开了也拿不到预览版。要做先让传输层透出 prerelease 列表。 | **不采用（本轮）** |
| #739 | `Context.SetZoom`：整窗内容按比例缩放（矢量重排，不是放大的位图） | 可以补一个界面缩放（Ctrl/Cmd +/-/0）。但界面是原版的**逐像素复刻**，缩放会改掉所有断点行为，且原版没有这个入口。 | **不采用（等用户提）** |
| #760 | `Element.Cache`：把静止子树烘成一张位图 | 本项目最贵的三块（`bloom.go` 的光罩、`shell.go` 的氛围光、播放栏洗光）**已经**是「一张预烘位图 + 一个 `DrawOver`」，再 Cache 一层只多一次拷贝；唱片自转是单张 `ui.Image` 的 `AnimatePose`，同理。 | **不采用（无收益）** |
| #717 | `Bitmap.ReleasePixels`：`DecodeBitmap` 造的位图在 GPU 上传后可丢 CPU 像素 | 本项目封面走 `ui.NewBitmap(image.Image)`（`imagecache.download` 刻意避免解两遍，见那里的注释），没有原始字节可重解，用不上。 | **不适用** |
| #748 | `install.ps1` + `SHA256SUMS`：Windows 一行命令安装 | 白送一个安装入口，但它按 `bili-fm-setup-<ver>-<arch>.exe` 这个**原名**去 release 里找包，而本 workflow 会把安装包改名成 `bili-FM-<ver>-windows-<arch>-setup.exe`（release 说明表格与 store job 都按这个名走）。要做需先定改名策略。 | **不采用（本轮）** |
| #772 | `Element.Hidden`：`display:none` 式隐藏且保留内部状态 | 本项目所有「条件显示」都已经按 mygo 的元素 id 规则处理（`titleBar` 的 `showBrand` 只不填子节点、`shell.go` 的注释写了原因），没有需要「保留滚动位置/编辑中文本」的隐藏点。 | **不适用** |
| #774 | `Path.Cap/Join/MiterLimit/Dash` | 本项目描边（播放栏聚光环、弹幕热力多边形、章节刻线）都是闭合/实线，默认的圆头圆角正是原版要的；没有虚线需求。 | **不适用** |
| #753 | `Painter.AnimationFrameRate`：让自绘动画降帧 | 本项目唯一的 `AnimationFrame()` 用法（`playlist.go`）是「保证下一帧一定到来」，不是持续动画循环。 | **不适用** |
| #724 / #728 / #737 / #781 / #778 / #777 / #787 / #776 / #766 / #764 / #723 / #721 / #722 / #734 / #804 / #719 | UI Automation 零分配、编辑器着色、Markdown 行内公式、`Page.IsAudible`/`ThemeColor`/`ProcessID`、flyout/窗口 FitContent、菜单图标、macOS 托盘标题定宽、子窗跟随父窗、最大化/顶部缩放/无边框材质/DWM caption、Linux 隐藏标题栏菜单栏、Liquid Glass | 视频弹窗已经用频道把 `muted` 推给页面（`video.html`），不需要 `SetAudioMuted`；本项目不用编辑器/Markdown/flyout/系统菜单图标/终端；主窗 `DisableResize` + `DisableMaximize`，不最大化、不从边缩放；不用窗口材质（玻璃是自己画的）。 | **不适用 / 无影响** |

## mygo v0.7.1 升级评估（2026-10）

`app/go.mod` 从 v0.7.0 升到 **v0.7.1**（go.sum 只换 mygo 两行）。v0.7.1 是
两个改动的小版本，逐条对照源码后没有 API 破坏，也没有必须改的业务代码。

| PR | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| #811 | macOS：用拖拽区（`DragWindow()` / `--app-region: drag`）拖窗口时不再抖动 | 主窗标题栏、迷你窗标题栏、桌面字幕整块面板都是 `DragWindow()`。0.7.0 的「原生拖拽 / 框架手动移动」竞态会在 macOS 上表现为窗口拖动时来回抖一下。 | **采用（升级即生效）**；桌面字幕的位置落盘也依赖 `OnMove`，抖动修掉后保存的坐标更稳定 |
| #808 / #807 | `Font.LineHeight`：`ShapeText` / `ShapeRichText` 也按字号倍数设置行高 | 本项目自绘多行文本（`multilinetext.go` 的 `paintTextLines` / `paintHangingLines`）是**逐行成型 + 显式 linePitch**：原版 CSS 的行高可以小于字体自然行盒（如 22px 字号配 1.18），而框架的行高仍被夹在 `max(指定值, ascent+descent)`，`Font.LineHeight` 只能放大、不能压矮，替不掉现有逐行落点。`commentwrap` 等单行元素已用 `Element.LineHeight`，也不需要改。 | **不采用（现有自绘路径更准）** |

升级门槛：`./check.sh`（vet + 全包测试 + linux/windows/darwin ×
amd64/arm64 六平台编译）全绿。`-shot` 无需重截：两个改动都不改布局/绘制。

## mygo v0.7.2 / v0.7.3 升级评估（2026-10-29）

`app/go.mod` 从 v0.7.1 升到 **v0.7.3**（go.sum 只多 mygo 两行）。这两个版本
没有删除任何我们用的 API（编译 / vet 直接过），但 **0.7.2 的 #799 把
`update_source.go` 的整套「Gitee 优先」机制打死了**，必须改，见下表第一行。

结论：`./check.sh`（vet + 全包测试 + 六平台编译）全绿；`internal/view` 的
无头像素测试全过（升级没改布局/绘制结果），不需要重截 `-shot`。

| PR | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| #799 | **新增 `netproxy` 包**：mygo 自己的 HTTP 请求（更新器、fetch/websocket 插件）改走系统代理（WinHTTP / CFNetwork / GIO + PAC） | 两个致命影响：① updater 不再用 `http.DefaultClient`，`update_source.go` 那层套在 `http.DefaultTransport` 上的「Gitee 优先」传输层**根本收不到请求**，国内用户等于退回 GitHub 单源；② `netproxy.Transport()` 会 `http.DefaultTransport.(*http.Transport)` 断言（`netproxy.go:84`），我们换进去的 `*giteeFirstTransport` 会让它**直接 panic** —— 一检查更新就崩。已用 `_test.go` 里的探针实测确认 panic。 | **必须改**（已改：见下一行） |
| #820 | **`Updater.SetSource(UpdateSource)`**：官方扩展点，替换「清单从哪来 / 文件从哪下」 | 把 `update_source.go` 从「劫持全局 transport」重写成实现 `mygo.UpdateSource` 的 `giteeFirstSource`：`Manifest` 先问 Gitee release 列表 → 取 `update-<GOOS>-<GOARCH>.json`；`Open` 把清单里的 GitHub 资产 URL 换成 Gitee 同名路径先下。回落顺序、HTML 伪 200 校验、只改写本仓库资产这些老约定全部保留，测试同步重写（`update_source_test.go`，11 个用例）。请求仍走 `netproxy.Transport()`，与框架自己的更新请求同一条代理链路。 | **采用（本轮适配核心）** |
| #846 | **破坏性**：捏合缩放 / 触摸板滑动前进后退**默认关闭**（Windows / Linux 原本默认开，现在三平台都关；要用得显式设 `PageOptions.PinchZoom` / `SwipeNavigation`） | 视频弹窗（`internal/video`）只设了 `UserAgentSuffix`，没设这两项 → 0.7.1 在 Windows/Linux 上可以捏合放大整个播放页，0.7.3 起不行了。 | **采用新默认**：播放页不需要页面缩放，误触捏合把 `<video>` 连同控件一起放大反而是回归；真要开，在 `video.go` 的 `PageOptions` 加一行即可 |
| #856 | `PageOptions.Autoplay: AutoplayAllow`：隐藏窗口也能自动播放有声媒体 | 视频弹窗是**可见**窗口，起播走页面里的 `video.play()`，当前正常。`AutoplayAllow` 的用点是「纯原生壳 + 隐藏 webview 出声」那种结构，本项目音频走纯 Go 引擎，不适用。 | **不采用** |
| #831 | Windows：隐藏的窗口不再把 webview 留在屏幕上挡点击 | 视频弹窗最小化 / 被主窗挡住时不再留一层透明 webview 吃鼠标。 | **采用（升级即生效）** |
| #877 | Linux：窗口自己隐藏后再显示不再空白 | 桌面字幕开关（隐藏 → 显示）、迷你模式切回主窗都走这条路径。 | **采用（升级即生效）** |
| #889 | macOS：没有输入框聚焦时，窗口级 Cmd+C/V/X/A/Z、Cmd+Shift+Z 也生效 | 搜索框 / 设置里的输入框失焦后仍能粘贴（0.7.1 会没反应）。 | **采用（升级即生效）** |
| #818 | macOS：Control+点击托盘图标打开右键菜单 | 托盘有「显示主窗 / 播放暂停 / 退出」菜单。 | **采用（升级即生效）** |
| #827 | 滚轮越过不吃滚动的元素（编辑器标注、悬停卡片）继续交给外层 | 抽屉卡片列表、播放列表、弹幕列表都是滚动容器 + 内部有悬停卡片。 | **采用（升级即生效）** |
| #826 | 屏幕阅读器按行内控件标签朗读整行（如勾选行读「完成」） | 设置菜单的复选框行、播放列表行。 | **采用（升级即生效）** |
| #660 | Windows：透明原生 UI 窗口露出背后的内容，不再是纯黑 | 桌面字幕窗是 `Transparent: true`，Windows 上本来就靠 `Panel: true`（WS_POPUP、无重定向位图）绕开黑底（`lyrics.go` 有注释）。框架修好了普通透明窗，但**不改**现有方案：Panel 路径已稳定，换回去只会引入定位/焦点差异。 | **保持现状（无影响）** |
| #893 / #855 | Windows：缩放原生 UI 窗口时内容不再放大错位、边缘不再黑 | 主窗固定尺寸（`DisableResize`），视频弹窗是纯 webview 窗，都不走「原生 UI 窗口缩放」。 | **无影响** |
| #842 | `PageOptions.PictureInPicture` + `Page.TogglePictureInPicture`（macOS / Windows） | 可以给视频弹窗补一个画中画按钮（后台听歌时把画面钉在角落）。属于新功能，不混进升级轮。 | **候选（下轮功能）** |
| #844 / #848 / #847 | 页面会话状态（前进后退 / 滚动 / 表单）、独立 session（cookie/存储隔离）、`BackgroundThrottling` | 视频弹窗是临时窗口、每次换源只改 `<video>.src`，不恢复表单/滚动；登录态在原生侧 KV，视频页不登录；也没有「隐藏窗口持续播放」场景。 | **不采用** |
| #849 / #852 / #886 / #884 | 页面右键菜单回调、主题内绘制 `PopoverMenu` / `PopoverMenuButton`、`SearchField` 占位符 | 右键菜单（进度条「跳到下一个高能」）是自绘的液态玻璃面板；搜索框是自绘 `ui.Input`，没有菜单按钮/占位符需求。 | **不采用（现有自绘更贴原版）** |
| #853 / #850 | 排版增强：`TextLayout.Lines`、`TextShape.Justify/Indent`、软连字符、`Span.BaselineShift`、段落间距 | 多行文本（`multilinetext.go`）刻意逐行成型 + 显式 linePitch，理由同 v0.7.1 的 `Font.LineHeight` 一条：CSS 行高可以小于字体自然行盒，框架行高会被夹到 ascent+descent。 | **不采用（现有自绘路径更准）** |
| #839 / #868 / #858 | `ui.Video`（先支持 GIF）、`DecodeImage`/`ImageSize`（含 SVG）、释放像素后无 GPU 绘制不再崩 | 视频仍必须走 webview（H.264 无纯 Go 解码器）；封面是 B 站位图，没有 SVG；封面用 `ui.NewBitmap(image.Image)`，不用 `ReleasePixels`。 | **不适用** |
| #819 / #854 / #833 | `windows.installerInclude`、`windows.installDirName`、`macos.icon` 收 `.icns` | 安装包名 / 安装目录维持现状（改 `installDirName` 会换安装路径，影响自更新定位与存量用户）；图标用单张 `resources/icon.png` 够用。 | **不采用** |
| #851 / #891 / #880 / #874 / #859 / #829 / #843 / #845 / #871 | automation 插件、终端滚动倍率、diff 删除条、日历箭头、更新窗错误详情、`Untrusted` 页面、采集状态、HTTP 认证/证书回调、`PreloadAllFrames` | 本项目没有终端 / diff / 日历 / 独立更新窗（更新走应用内液态玻璃对话框），视频页只加载自己的本地 HTML。 | **不适用 / 无影响** |

升级门槛：`./check.sh`（vet + 全包测试 + linux/windows/darwin ×
amd64/arm64 六平台编译）全绿。

## mygo v0.7.4 升级评估（2026-11-01）

`app/go.mod` 从 v0.7.3 升到 **v0.7.4**（go.sum 只多 mygo 两行）。没有删除我们
用的任何 API，`go build` / `go vet` 直接过；**0.7.4 新增了
`Painter.FillRadialGradient` / `Element.RadialGradient`**，而这个仓库此前有
8 处「mygo 没有径向渐变接口 → 逐像素烘位图」的绕法，其中**正圆**的那几条
现在可以直画，本轮已改（见下表「采用」几行）。

结论：`./check.sh`（vet + 全包测试 + 六平台编译）全绿；`internal/view` 的无头
像素测试全过（含改写后的光晕/滑块/迷你窗断言）。

| PR | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| #910 | **`Painter.FillRadialGradient` / `Element.RadialGradient`**：正圆径向渐变（Center 是盒宽高的分数、Radius 是 DIP、0 = farthest-corner，停靠点按 CSS 的预乘 alpha 插值） | 卡片指针光晕（`cardglow.go`，原来烘 3 张 384² = **1.7MB** 位图）、按下态两个径向高光、滑块玻璃高光（`rangeslider.go`，原来按皮肤各烘一张 384²）、迷你窗背景两条光晕（`minibg.go`，原来整块 400×155 位图 = 248KB）。全部改为框架渐变后：**位图从常驻内存里消失**，且任意半径都是解析的（位图拉伸到 200px 半径有采样误差）。 | **采用（本轮主要优化，省约 2.6MB 常驻 + 更准）** |
| #910 | 同上 | **椭圆**径向渐变（`radial-gradient(ellipse 72% 62% …)`：氛围光的两条径向暗角 `shell.go`、`bloom.go` 的光场、`btnlight.go` 的按钮聚光）仍走位图：新接口的 Radius 只有一个值，只能画正圆，椭圆得自己上 `Painter.Transform` 做非等比缩放 —— 那会把整块全窗图层从「一个 Image 图元」变成「逐像素反变换」，是负优化。 | **不采用（保持位图，理由已写进代码注释）** |
| #895 / #918 | Windows：原生 UI 窗口缩放时边缘不再黑；Win10 无边框窗口内容铺到边、不再有一圈白线 | 桌面字幕窗（`Frameless` + `Transparent` + `DisableResize`）会随字号变高变矮；Win10 上那圈白线此前被误当成「边框」。 | **采用（升级即生效）** |
| #913 / #915 | 原生 UI 窗口「画好第一帧才显示」；`Hidden: true` 创建的窗口在隐藏期间就画第一帧，`OnReadyToShow` 可用来「画好再 Show」 | 桌面字幕窗用 `Hidden: true` + `ShowInactive()` 显示 —— 0.7.4 起 Windows 上不会先闪一帧空白。 | **采用（升级即生效，无需改代码）** |
| #928 | macOS：空闲原生 UI 窗口的唤醒从 ~135 次/秒降到 ~13 次/秒（CPU 0.8% → 0.3%） | 迷你模式 / 主窗静止时。 | **采用（升级即生效）** |
| #941 | 大应用的增量包（bsdiff）能算完了（匹配长度加了 64KB 上限，避免二次复杂度） | 发版流水线的 `.delta` 生成；我们的包 8MB 级，本来没触发，但这是纯收益。 | **采用（升级即生效）** |
| #934 | `mygo build` 会在 Linux 归档旁写一份 `PKGBUILD`（`makepkg -si` 可用） | 发布产物里我们手搓 `.pkg.tar.zst`（`release-mygo.yml`）。新 PKGBUILD 是**给用户自己 makepkg** 用的，不替代我们的产物；要不要一起发是产品决定。 | **暂不采用（产物清单不变）** |
| #972 / #927 / #969 | `Element.Scrollbars(false)`（隐藏滚动条但保留滚轮）、`Element.IgnoreInput`（鼠标穿透但读屏仍可点）、`PlaceholderColor` / `CaretWidth` / `DottedUnderline` / `Context.Instant` | 我们的滚动容器都按主题画 6px 细滚动条，不需要隐藏；悬停卡片用 `PassThrough` 已够；输入框是自绘 `ui.Input`，占位色/光标宽度现状即原版。 | **不采用（现状即原版）** |
| #932 | `ui.Themed(c, t)`：给窗口的一部分单独套主题 | 目前只有「播放栏深色 / 正文浅色」这一处双主题，已经由 `Theme.Dark` 分支处理，不需要第二套 ui.Theme。 | **不适用** |
| #971 | 原生 UI 的编辑菜单（撤销/剪切/复制…）跟随焦点自动启用/禁用 | 我们有「全选」这一项（`menu.go`），此前恒可用；升级后没有焦点内容时会自动变灰。 | **采用（升级即生效）** |
| #960 | `updater.AvailableVersion()`：拿到上次检查发现的版本号 | 「检查更新」目前只有弹窗结论，没有常驻展示位。属新功能，不混进升级轮。 | **候选（下轮功能）** |
| #937 / #903 / #949 / #967 / #944 / #935 / #947 / #911 / #920 / #923 / #975 / #950 / #942 / #938 / #925 / #953 / #662 / #900 / #902 / #943 | `DecimalInput`、日历翻页、`ui.Scrollbar`、`HandleInput` 的读屏改写、编辑器/终端/富文本滚动条与 diff 修复、Win11 高缩放下菜单文字截断、页面首帧就按强制明暗渲染、macOS 首次点击、托盘图标副本、对话框 Esc 取消、macOS 27 dmg、病毒扫描占位、安装器复选框本地化、`linux.command` 列表、`-skip-installer`、`WebViewOptions.ScrollToContainer` | 本项目没有金额输入 / 日历 / 终端 / diff / 代码编辑器；菜单是自绘液态玻璃面板（不是系统菜单）；视频页只加载自己的本地 HTML，且是独立窗口，没有「webview 嵌在原生滚动容器里」的结构；`linux.command` 保持单个 `bili-fm`。 | **不适用 / 无影响** |

升级门槛：`./check.sh`（vet + 全包测试 + linux/windows/darwin ×
amd64/arm64 六平台编译）全绿。

## mygo v0.8.0 升级评估（2026-11-06）

`app/go.mod` 从 v0.7.4 升到 **v0.8.0**（go.sum 删掉 v0.7.1 / v0.7.3 / v0.7.4 六行
旧校验、加 v0.8.0 两行）。**没有删除任何我们用到的 API**（逐函数名 diff 0.7.4 → 0.8.0：ui 包 2905 个函数名只少了 5 个
内部实现辅助函数 `animateMatches` / `choosable` / `dragCount` / `rowAtPointer`，
公共面一个没少），`go build` / `go vet` 直接过 —— 但 0.8.0 有**一批行为变更**
必须逐条核对（见下表「Breaking」几行），否则会出「测试全绿、用户实机不对」的
静默回归。

本轮同时按用户 issue #37 的两条交互反馈做了改进（见本节末尾）。

结论：`./check.sh` 等价门禁（vet + 全包测试 30m 超时 + 六平台编译）全绿；
`internal/view` 无头测试 760s 全过。

### Breaking changes 与行为变更（逐条核对的结论）

| 变更 | 内容 | 本项目受影响点 | 结论 |
|---|---|---|---|
| #1328 | **`InputEvent.Code` + 每个键都到 `HandleInput`**（含 `KeyUnknown` 的锁键 / 小键盘 / 第 102 键；单独按修饰键也会到） | 本仓库**没有** `HandleInput` / `ObserveInput` 处理器（全局快捷键全走 `OnShortcut` / `Context.OnShortcut`，是 `switch` 取键），所以「按键按位置命名」「修饰键单独触发」都碰不到我们。逐条 grep 确认 0 处 `HandleInput`。 | **无影响（已核对）** |
| #1022 | **非活动窗口的强调色淡成灰**（`Theme.InactiveAccent`，默认给一个灰） | 本仓库绝大多数强调色是**自绘**的（直写 `t.Blue`），不会跟着灰 —— 若不显式设置，后台窗口会出现「框架控件（输入框 / 滚动条 / 焦点环 / 复选框）变灰、自绘控件仍蓝」的半灰界面。这是常驻托盘的浮窗应用，窗口失焦（去浏览器挑视频）是常态。 | **已修：`uiTheme()` 显式 `th.InactiveAccent = th.Accent`**（三个时段都断言，见 `inactiveaccent_test.go`） |
| #1321 | **`Opacity` 把元素与子树当一个整体淡出**（CSS 语义，重叠子元素不再互相叠暗） | 本仓库的父级淡出都是「整组淡入淡出」（标题栏 hover-to-reveal、封面开关组、抽屉遮罩、toast 入场），没有「父淡 + 子各自半透明」的重叠叠加。禁用节点的 .5 减半是另一条路径（`paint.go`），已由下一条的 `DimDisabled` 接管。 | **无影响（已核对）** |
| #1156 | **按下 / 拖动只跟主键**（`Pressed` / `Dragged` / `DragVelocity` / `DragEnded` 不再由右键或中键起；`PressedButton` 报告是哪个键） | 进度条、音量条、播放列表拖拽排序都只该响应主键 —— 升级前右键拖也能拖动进度条。这是**修好了**一个隐患。 | **采用（升级即生效）** |
| #1365 | **被系统取消的按下什么都不提交**（无 click / 无 `DragEnded` / 无右键菜单；`InputEvent.Canceled` + `PressCanceled` 用于回滚预览） | **进度条有实际影响**：`progressPlan` 用 `wasHeld && !held` 判「松手」，而取消时 `held` 也会变假 —— 会把「窗口失去鼠标捕获 / 菜单拿走释放」误判成松手，提交一次用户**根本没选**的 seek。 | **已修：`progressInput` 加 `cancel` 字段，取消时回落到真实播放位置、不提交**（含两条子测试，见 `view_test.go` 的 `TestProgressPlan`） |
| #1165 | **`ui.Shape` 在 Windows 上给视觉顺序的字形**（与 macOS/Linux 一致） | 本仓库只用 `ui.ShapeText`（折行 / 量宽 / `TextLayout`），没有直接用 `ui.Shape` + `Painter.Glyphs`。 | **无影响（已核对）** |
| #1063 / #1167 | **`mygo build` 不再把 `resources/` 里的 Go 源码打进包**；`resourcesExclude` 支持路径模式；资源目录里的点文件会打进去 | 我们的 `resources/` 只有三张图（`icon.png` / `tray.png` / `tray-template.png`），`mygo.json` **没有** `resourcesExclude`，也没有 `//go:embed` 读自身资源的包。 | **无影响（已核对）** |
| #1064 / #1369 | **toast 的计时在后台继续走**（托盘应用主窗隐藏时不再显示过期 toast） | 本仓库 toast 是应用内自绘（`toast.go` 的 `ui.ToastViewportBase` + 2s 时长），不是系统通知；主窗隐藏时 `Shell` 直接不构建。 | **无影响（已核对）** |
| #1325 | Linux/Windows 上「只做动画的帧」在最小化时也停 | 主窗隐藏时本来就 `Background` 早退（不构建），这是纯收益。 | **采用（升级即生效）** |
| #1211 | 不带通道名的 `Transition` 也淡阴影 | 我们的 `ElementTransition` 只有 toast 与音量弹层两处，都显式写了 Enter/Exit。 | **无影响** |
| #1012 / #1318 / #1333 | Windows 每帧 GPU 时间约减半；macOS 文本重排 CPU 约减半；字形图集按内容定尺寸（各平台文本内存下降） | 三平台纯收益，无需改代码。 | **采用（升级即生效）** |

### 新能力：采用

| 能力 | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| **`Element.DimDisabled(false)`** | 禁用元素保持自身与子树的不透明度，由调用方自己写禁用态的样子 | 直接**删掉了本仓库整套「.5 补偿」体系**：`disabledDim()` / `frameworkDisabledDim` 整块删除，`disableNav` / `disablePlayerButton` / 进度条 / 迷你窗控制键改为 `Disabled + DimDisabled(false) + 原版绝对值`。**「稍后再看」的移除键**（原版 `.55`）此前因为 .55 > .5 补不回来，只能放弃框架 `Disabled`、自己挡交互 —— 现在可以真正用框架的禁用语义了。 | **采用（本轮主要收益，见 `disabled.go`）** |
| **`Context.WindowHidden`** | 窗口什么都没显示（最小化 / 隐藏 / 别的 Space / **被其他窗口挡住**），语义同 `document.hidden` | 在线人数轮询（`viewers.go`）此前只判 `Win.IsVisible()`：用户去浏览器挑视频、主窗被盖住时 30s 一轮的接口照打（这一栏只在主窗右栏画）。改为 `shouldPollOnlineViewers(WindowHidden, IsVisible)`。`Shell` / `MiniShell` 在 `Background` 早退**之前**记录它（框架的规矩是「隐藏时构建一次、显示时再构建一次」，从它第一次被问开始）。 | **采用（省后台请求 + 更准）；接线实测 `TestWindowHiddenReachesAppState`：把读取挪到早退之后会红** |
| **`Context.ShortcutRepeated`** | 报告「这个快捷键是按住不放的自动重复」 | 全局快捷键此前**全都吃重复**：按住空格会把播放/暂停来回切十几次、按住 ← 会一路退回整个队列。现在按语义分两类：音量 ↑↓ 连续步进（吃重复，与原生 range 一致）、空格与 ←→ 只吃首次按下。 | **采用（修了实机手感 bug）** |
| **`Element.TextShadow`** | 文字投影（字形轮廓 + 偏移 + 模糊） | **桌面字幕**（`lyrics.go`）：字幕窗背景透明度可调到 0（纯文字浮在任意画面上），那时白字压在浅色内容上几乎看不见。新增 `lyricsTextShadowInk`：只在「面板够透 + 文字够浅」时画，alpha 随两者单调走，上限 .55。 | **采用（可读性刚需）** |
| **`Element.HitTest`** | 元素只在你说的地方吃指针（如圆按钮的圆内） | 唱片（263px 正圆）与 UP 头像（44px 正圆）此前命中区是整个**方盒**：四角点到空白也在按唱片（用户报的「点封面边角也能暂停」）。`circleHitTest` 让它们只在圆内吃指针。 | **采用（修了误触）；行为实测：点唱片方盒右上角不再触发播放** |
| **`Theme.TooltipDelay`** | tooltip 的等待时长（0 = 0.6s 框架默认） | 本仓库 55 处 tooltip，全是播放栏 / 抽屉表头的一排图标键。浮窗应用里鼠标顺手划过去要等 0.6s，用起来就当成「没有 tooltip」。收到 **0.35s**（仍留 250ms 的「停一下」，不误触）。 | **采用；`TestTooltipDelayReachesFrameTheme` 验证它确实进了帧内主题（框架就是在构建时读这个值）** |
| **`Element.KeepScrollbars(true)`** | 内容溢出时滚动条常驻（不再只在悬停时出现） | 卡片网格靠「滚到底自动翻页」、播放列表可能上百条 —— 拇指一闪一闪看不出位置，也判断不了「到底了没有」。只对这两种**长列表**开，短列表保持原版的悬停行为。 | **采用；绘制实测 `TestKeepScrollbarsShowsWithoutHover`（悬停为否时右缘拇指像素 140 vs 0）** |
| **`Element.Balance` / `Element.Pretty`** | 两行等长折行 / 正文最后一行不留孤字（CSS `text-wrap: balance` / `pretty`） | 合集标题（两行截断）用 `Balance`：原来常出现「第一行顶满、第二行只剩两三个字」；简介正文（三行截断）用 `Pretty`。 | **采用；`Balance` 有绘制实测 `TestBalanceMakesTwoLinesEven`（两行墨迹差 70px → 15px）；`Pretty` 是同一机制的正文变体，由「折行不丢字」的渲染回归 `TestWrapTextKeepsFullText` 覆盖** |
| **`MaxWidth` + `MaxWidthPercent` 同时生效** | 两种上限同时生效、取更小者，等价 CSS 的 `max-width: min(78%, 34rem)` | 选集胶囊是 `MaxWidth(430)` 的定宽盒，而右栏内容区在最窄窗（`MinWidth: 400`）里只有 ~366 —— 会横向溢出到栏外。补一条 `MaxWidthPercent(100)` 后：宽窗仍是 430、窄窗自动收到可用宽度。 | **采用（`home.go` 的 partPill，含三档窗宽的绘制实测）** |
| **`App.SetDMABUFRenderer`** | Linux 上 WebKitGTK 的 DMA-BUF 渲染器：mygo 默认**关**（NVIDIA 驱动 / 虚拟机 / 容器里会画空白窗），能用的主机上开着滚动帧率是数倍、CPU 更低；`Auto` 只在已知能用的主机（Wayland + Mesa GPU + 非容器/虚拟机）上开 | 视频弹窗是**唯一**用 WebKitGTK 的地方（主窗是原生 UI）。Linux 默认 `Auto`，`BILIFM_DMABUF=off/on` 可强制（排查「视频弹窗白屏」时最有用）。**必须在 `mygo.App.Run()` 之前调用**：框架把这项设置随 AppOptions 交给后端，Linux 后端在 `Init` 里据此设 `WEBKIT_DISABLE_DMABUF_RENDERER`，之后再改字段没有任何地方会读（第一版写在 `WhenReady` 里就是静默失效，已加调用时机测试）。 | **采用（`memory.go` 的 `applyDMABUFRenderer`，调用点在 `Run` 之前）** |

### 新能力：评估后不采用

| 能力 | 内容 | 本项目情况 | 结论 |
|---|---|---|---|
| `NotificationOptions.Image` | 通知显示一张图（macOS 附件 / Linux 通知图 / Windows 大图标） | 本仓库**不发系统通知**：播放状态走媒体中心（Windows SMTC / Linux MPRIS / macOS NowPlaying），应用内提示走自绘 toast。 | **不适用** |
| `audio.Player.SetPreservesPitch` | 框架音频播放器的变速不变调 | 我们的音频引擎是**自研**的（`internal/media`，WSOLA 变速不变调 + 均衡 + oto 输出），根本不经过 `audio.Player`。 | **不适用（自研引擎已覆盖）** |
| `Theme.WindowButtons` | 桌面自己标题栏里有哪些窗口键（gtk-decoration-layout） | **评估后不采用，而且是刻意的**：这个 API 描述的是**桌面自己标题栏**里的键，而本仓库窗口是 `Frameless` —— 合成器根本不提供标题栏。Linux 平铺合成器（Hyprland / Sway）会返回「一个键都没有」，跟着不画就等于重新引入用户 2026-10-17 报告 ③ 的回归（「Wayland 下合成器不给原生按钮 → 关闭/最小化消失」）。无边框窗口必须自绘这两颗键，决定权不在桌面布局上。 | **不采用（Frameless 必须自绘）** |
| `Element.Sticky` | 像 CSS `position: sticky` 那样在滚动容器里保持可见 | 弹幕时间分组 / 字幕行是**虚拟化列表的行**，`Sticky` 对 `List` 的行不生效（行的定位由 `ListState` 接管）；做成「分组标题粘顶」得改成非虚拟化，代价远大于收益。 | **不采用（虚拟化冲突）** |
| `ScrollSnap` / `SnapAlign` | 滚动容器吸附到元素标记的位置 | 本仓库没有轮播 / 分页画廊。抽屉是底部滑入的单面板。 | **不适用** |
| `Element.ZIndex` | 同级元素的绘制顺序（CSS `z-index`） | 现有叠层（遮罩 / 面板 / 关闭键 / 封面角标）靠**建序**就已经正确，没有需要插队的地方。 | **不采用（现状即正确）** |
| `ClipInset` / `MaskLinearGradient` / `MaskRadialGradient` / `Masks` / `ObjectPosition` | 裁剪与遮罩系列 | 我们的裁切都靠 `Clip()` + `Radius`（圆角/正圆），遮罩需求由**框架 Liquid Glass** 与自绘渐变满足；没有「按渐变淡出图片」这类用法。 | **不采用** |
| `Element.TextStroke` | 文字描边 | 桌面字幕用 `TextShadow` 就够（描边会让中文字形变粗、糊边）。 | **不采用（投影更合适）** |
| `PreserveSpaces` | 保留连续空格（`white-space: break-spaces`） | 本仓库没有需要保留空格的文本（简介 / 标题都按自然折行）。 | **不适用** |
| `Element.NoShadow` | 去掉元素已有的投影 | 我们的投影都是逐处显式写的，没有「helper 返回带影子的卡片」这种结构。 | **不适用** |
| 菜单 `Icon` / `Subtitle` / `Tooltip` | 原生菜单项带图标 / 副标题 / 提示 | 只有 macOS 的原生菜单栏（`menu.go`）用到 `mygo.MenuItem`，那里是与原版逐项对齐的四项纯文字动作；Windows/Linux 的菜单是自绘液态玻璃面板。 | **暂不采用（无对应原版设计）** |
| `MenuBase` / `ContextMenuBase` / `AccordionBase` / `TreeBase` / `ComboboxBase` / `SelectBase.SetOpen` | 自定义外观的菜单 / 手风琴 / 树 / 组合框 | 本仓库的菜单（`settingsmenu.go`）、下拉（`collabpicker.go`）都是自绘面板，不依赖这些 Base。 | **不适用** |
| `Context.SetMenuPresentation(PopoverMenus)` | 所有菜单都画在窗口内 | 我们的菜单本来就是自绘在窗口内。 | **不适用（已是现状）** |
| `Context.KeyDown` / `KeysDown` / `OnWindowShortcut` | 窗口当前按住的键；从树里任意位置声明窗口快捷键 | `OnWindowShortcut` 的语义我们已由 `Context.OnShortcut`（在根处注册）达到；没有「快捷键速查表要高亮按住的键」这类界面。 | **不采用（现状已等价）** |
| `TabStop(false)` / `FocusLeft` / `LabelledBy` / `FocusTakesText` | 焦点与无障碍细化 | 本仓库的可聚焦元素都靠 `ButtonBase` 自带语义；没有「可聚焦但不在 Tab 序」的自定义控件。 | **不适用** |
| `InViewMargin` / `InViewAmount` | 元素是否在视野内（带边距 / 按面积比例），如提前加载缩略图 | 封面预取已由**虚拟化列表的可见窗口**（`ListState.Visible()`）+ 连续两帧稳定的闸门（`prefetchGate`）实现，比 IntersectionObserver 更精确（我们要的就是「哪几行在屏上」）。 | **不采用（现有机制更准）** |
| `Local` 的 `io.Closer` 生命周期 | 元素消失时关闭 `Local` 里的 `io.Closer` | 本仓库的逐元素资源（缩略图请求）由 `imagecache` 的 `BeginFrame` / `Retain` / `Cancel` 管；没有需要 `Closer` 的逐元素句柄。 | **不适用** |
| `Preferences.Pointer` / `AnyPointer` / `NoHover` | 指针是否粗粒度 / 能否悬停（CSS 媒体查询） | 桌面应用，指针恒为精细且可悬停；本仓库也没有触屏布局分支。 | **不适用** |
| `TranslateZ` / `Translation3D` / `Magic Move`（`ElementTransition.Fly`）/ `ContentTransition.Morph` | 3D 位移与共享元素飞行转场 | 界面是单窗口、无页面路由（`Router` 也没用），没有「卡片打开成详情页」的转场。 | **不适用** |
| `Flyouts` 的 `FitContent` / `Modal` | 弹出层按内容定尺寸；窗口以 flyout 为父 | 我们的浮层都是自绘（`ui.PopoverBase` / 自绘面板），没有系统 flyout。 | **不适用** |
| `plugins/permissionflow` / `plugins/sfsymbols` / `plugins/automation` | 权限引导 / SF Symbols / AI 代理自动化 | 本仓库不需要系统权限（无麦克风/摄像头/录屏）；图标是逐字拷贝的 icon-park 路径（三平台一致，不用 SF Symbols）；没有自动化脚本需求。 | **不适用** |
| `markdown.Options.LinkMenu` / `markdown.Revealed` | markdown 链接右键菜单 / 流式回复结束通知 | 本仓库不用 `ui.Markdown`（简介是纯文本 `ui.Text`）。 | **不适用** |
| `terminal` / `code-editor` / `diff-viewer` 系列（`CellWidth`、`HoverDelay`、`SplitPercent`、`KeepScrollbars`…） | 编辑器 / 终端 / diff 的新选项 | 本仓库没有代码编辑器 / 终端 / diff。 | **不适用** |
| `plugins/glass` 的 `Native: true` / `glass.Group` | macOS 26 原生 Liquid Glass、多面板合并 | 我们的玻璃是自绘材质（`glass.Glass{}` / `glass.Blur`）＋逐处烘焙的令牌；macOS 26 原生玻璃是另一套观感，与原版 CSS 对齐的目标冲突。 | **不采用（观感不符原版）** |
| `Theme.SetGTKCSS` | Linux 上给 GTK 自身的控件（标题栏 / 标题按钮）上样式 | 主窗在 Linux 上是 `Frameless` + 全自绘标题栏，没有 GTK 自带控件可上样式；视频弹窗是无边框的纯 WebView。 | **不采用（无 GTK 控件）** |
| `ListState.HeaderCell` / `CellsStyle` / `DragRows` | 表头单元格 / 电子表格单元格样式 / 行拖出 | 播放列表的拖拽排序已用 `ui.Draggable` 自绘实现；没有表格。 | **不适用** |
| `Theme.InactiveAccent`（作为「淡成灰」的默认行为） | 见 Breaking 表 | 已显式关掉。 | **不采用（见上）** |

### 用户 issue #37 的两条交互改进（同轮落地）

用户在 2026-11-05 报（维护者回「下个版本优化上」）：

1. **动态 / 收藏 / 历史等页面增加返回功能，点返回回到前面滚动到的位置** ——
   这样想连续加歌时不用重复点开列表并滚到对应位置。
2. **播放列表里有视频时，播放键应该是可操作状态**，不需要先点开播放列表选一条。

实现要点：

- 新增 `App.DrawerBack`（来源抽屉）与 `partsBackTarget()`：只有**列表类**抽屉
  （动态 / 热门与推荐 / 收藏 / 历史 / 搜索 / UP 空间 / 合集 / 播放列表）进选集后
  才长出「返回」键；从主区 / 托盘进来的选集没有。
- `backToDrawer()` 返回普通**已初始化**来源时**不重拉第一页** —— 滚动位置本来
  就存在 `List.GridScroll` / `List.Scroll` 里，一重拉就会被 `ResetScroll` 抹掉，
  那正是用户说的「要重新滚到对应位置」的根因。例外：来源已被换账号作废
  （列表清空、`Initialized=false`）时按 `NeedsLoad` 惰性重载一次，不能把用户
  丢在一个空壳列表上。

- **所有关闭路径统一走 `closeDrawer()`**：关闭键 / `Esc` / 点遮罩 / 下滑关闭 /
  各入口「再点一次关掉」/ 装配层 `playIndex`（选集里点一集播放，走导出的
  `CloseDrawer()`）。从列表进来的选集「关掉」= 回到列表，而不是落回主区。

- **`playIndex` 里必须「先起播、再关面板」**：`startCurrent` 自己也会按
  `keepDrawerOnPlay` 决定抽屉去留，而它只把「选集 / 播放列表」当成要保留的。
  先 `CloseDrawer()` 会把从列表进来的选集恢复成 `history`，紧接着 `startCurrent`
  看不到 `DrawerParts`，又把刚恢复的列表关掉 —— 用户点一集播放后落回主区。
  这条有时序陷阱，所以加了**行为**测试（把起播那一步换成忠实复刻
  `keepDrawerOnPlay` 副作用的替身），顺序写反会红。

- **残留自愈**：`DrawerBack` 只在「选集」这一层有意义。`Shell` 每帧开头有一条
  不变量 —— `if a.Drawer != DrawerParts { a.DrawerBack = "" }`。原因是抽屉的关闭
  路径不止一条（上面那串），漏掉任何一条都会让下一次从主区打开选集时错误地长出
  「返回上一层」，点了还会跳到那个早就不相关的列表。入口处（`openSection` /
  `openParts` / `openSeries` / `openDanmaku` / 播放列表键 / `seriesChip`）另外显式
  清一次，保证**同一帧内**就正确。
- 播放键：`hasSource()` 改为 `Current() != nil || playlistPlayable(...)`；
  `PlaylistStart()` 决定从哪个列表、第几条开始（当前 tab 非空就用它，否则退到
  另一个非空的）；控制器 `togglePlay` 在 `Current() == nil` 时走 `resumePlaylist()`。

测试：`issue37_test.go`（含滚动位置保留的强断言：`GridScroll` / `Scroll` / 页码 /
卡片数逐个钉住；绘制实测点返回键；反证「从主区进来不该有返回键」；
`TestDrawerBackResidueIsCleared` 覆盖残留自愈的四条抽屉值；
`TestAllDrawerClosePathsShareOneEntry` 逐个入口验证「从列表进选集 → 再触发同一
入口 = 回到列表」）、`playlist_test.go` 的 `TestResumePlaylist*` 与源码级契约
`TestTogglePlayFallsBackToPlaylist`。

## 抽屉会话、搜索入口与生产图片磁盘缓存（2026-11-10）

关闭抽屉或切到其他分区后，再次打开会恢复本次运行中的列表和滚动位置。
图片另用内存与磁盘两层缓存，浏览状态只保存卡片元数据和封面 URL。

### 抽屉返回与搜索入口

- 每个固定抽屉保留最后一次浏览上下文，分区 A → B → A 不再因全局 Section
  改变而重拉第一页。成功的空列表也标记已初始化；同一上下文正在加载时不重复
  请求，首页失败后重新打开可重试。手动刷新、切 tab / 收藏夹仍回到第一页。
- 浏览状态只保留到应用退出，不跨重启恢复；每个列表最多 128 条。裁头时复制
  保留部分，释放被丢弃卡片的底层数组引用。切换账号清空浏览状态和分页游标，
  请求代号阻止旧账号、旧上下文或刷新前的响应覆盖新数据。
- 普通已初始化列表的返回（`backToDrawer`）继续保留卡片、页码、`GridScroll` /
  `Scroll`，不触发第一页请求。换账号把来源列表作废后，返回时按
  `List.NeedsLoad` 惰性重载；播放列表是本地数据，不参与重载。
- 搜索结果入口不再用 `len(Cards)==0` 禁用，只要求输入框有非空关键词。点击时
  先切回搜索抽屉：已初始化（含空结果）与在途请求只复用；失败 / 被账号作废 /
  上下文变了才走一次 `Reload`。搜索提交键仍是显式刷新，每次提交都会重拉第一页。
- UP 空间的关注状态与合集列表（`SeriesList`）除了 mid / 账号代号，还捕获发起
  时的 UP 列表 `Context + Gen` 并在落地前复核。A→B→A、刷新、视频/合集 tab
  切换后旧辅助响应不会覆盖新数据；新关注请求会置 pending，只有当前代号的响应
  能清掉它。
- 搜索翻页在抽屉隐藏后仍可完成并清除 Loading；清空关键词会作废在途搜索。
  网络结果经窗口 Update 回到 UI 线程，再由 `acceptListResult` /
  `acceptSearchResult` / `upAuxCurrent` 校验请求归属。

### 图片磁盘缓存（生产策略）

- `view.NewApp` 仍是纯 RAM（`imagecache.New`），测试 / 无头不会碰用户缓存目录。
  生产只在 `main` 的窗口创建前显式换成 `imagecache.NewPersistent(repaint)`，
  复用同一个重绘回调；构造时同步扫一次目录（只读文件头，不 decode）。
- 磁盘只存**下载到的压缩字节**，不存解码位图；默认 128MiB / 7 天 / 8192 条，
  按最近使用淘汰，读命中不续期。目录为 `os.UserCacheDir()/bili-fm/images-v1`，
  文件名使用实际缩略图 URL 的 SHA-256。启动时清理，使用中每隔 10 分钟有机会
  触发后台维护，写入时检查容量；不在每次重启时清空全部缓存。
- RAM LRU 保留 64 条 / 12MiB 的基础位图预算，氛围光派生图也计入并立即淘汰。
  窗口隐藏时 Purge 仅清 RAM 和在途请求；恢复后按需从磁盘解码。Purge 后旧请求
  和旧氛围光结果不能重新填回 RAM。
- 整条读取 / 下载 / 解码 / 写入管线最多 16 路，解码最多 2 路，避免压缩数据
  在解码前无界积压。压缩响应超过 4MiB、图片超过 4Mi 像素或单边超过 8192
  会在完整解码前被拒绝。动图 WebP 的 JPEG 兜底图同样可从磁盘离线恢复。
- 目录不可写、扫描失败、坏文件等只降级为纯网络，不影响抓图；启动时用
  `DiskInfo().Err` 记一条日志，不弹 UI 警告。窗口创建前扫描意味着启动会有一次
  目录遍历（条目上限约束下可控），这是为「不阻塞首个窗口之后的交互」做的取舍。

### 验证与已知限制

- 新增无头整窗会话回归（`drawer_session_test.go`，浅色 / 深色各跑一遍）：
  - `TestDrawerSessionPartsReturnRenderedAToBToASameScroll`：既有 #37 路径，
    90 张卡片真实滚动 → 进选集 → 点返回键。
  - `TestDrawerSessionSectionAToBToASameScroll`：固定分区经 `openSection` 做
    feed → popular（预置已初始化的第二份上下文，不联网）→ feed，两次切换
    都真实渲染并推进抽屉入场动画。
  - `TestDrawerSessionCloseSettledReopenRestoresSameScroll`：再点同一入口关闭，
    等退场动画完整结束、抽屉真正卸载（`drawerShown` 清空）后，再经
    `openSection` 重开，证明恢复的是列表会话而不是抽屉 key 残留。
  三条都断言可见行、锚点卡片、`GridScroll` 不变且 `Loading=false` / 不触发
  reload。fixture 只记录图片请求，画面仍是占位图，不声称真图已加载。设置
  `BILI_DRAWER_SESSION_SHOTS=<目录>` 可导出 `section-*` / `close-reopen-*` /
  `parts-return-*` 的 before/after PNG（关闭路径另有 `hidden`）供人工对照。
- 独立运行 `./check.sh`：vet 与 linux/windows/darwin × amd64/arm64 六平台
  编译通过；全量测试仅有已在修改前复现的 `TestDrawerPanelClip`、
  `TestChapterMarksAreTicks`、`TestSettingsMenuIncognitoGone` 三条失败，无新增失败。
- 独立运行 `go test -race -count=1 -timeout=5m ./internal/imagecache` 通过；
  覆盖离线重启复用、TTL、容量与文件数淘汰、坏文件与目录不可用回退、取消与
  Purge 竞态、解码限制，以及 120 张 480×270 封面的连续轮换。
- 独立重跑三条黑白主题无头会话测试并检查 PNG，滚动锚点与偏移恢复正确。
  缓存预算不包括框架的 mipmap、GPU 纹理和视频窗口；未测量实机 RSS 降幅、
  用户数据下的命中率或启动耗时。无头回归和六平台编译不能替代实机验证。

## HE-AAC 稿件「音频解码失败」→ 回退 DASH AAC-LC 音轨（2026-10-30）

用户报 BV1k3411f7mX（许嵩歌曲 151 首精选）起播即「音频解码失败」。查实不是网络、
不是链接过期，而是**编码 profile**：

- `GetUrlByCid` 走的是 `platform=html5` 的 360P 合流 mp4，这一稿的音频是
  **HE-AAC**（ffprobe：`profile=HE-AAC`、`mp4a.40.5`、49.9 kbps；ASC `2b920800`
  = 显式 AOT 5 / SBR，核心 22.05 kHz）。纯 Go 的 `go-aac v0.7.0` 只做 AAC-LC，
  `NewDecoder` 直接报 `ErrUnsupportedSBR`（显式 ASC 和帧内 fill element 两条路
  都拒绝），所以起播必然失败。
- 同一集 DASH 音轨里 30232/30280 是正常 AAC-LC（`mp4a.40.2`，117/185 kbps），
  只有 30216 是 HE-AAC。B 站这样编码是为了给 360P 合流省码率。
- 抽样 30 条热门视频的 `qn=0` 合流全是 AAC-LC，说明 HE-AAC 不是主流，但一撞上
  就是整条视频播不了，必须兜住。

修法（**不改主路径**：正常稿件仍走原来的 360P 合流，行为和带宽不变）：

1. `media`：`aacpcm.ErrUnsupportedSBR` → 打上 `media.ErrHEAAC` 标记（`aacProfileErr`），
   解码器建不起来 / 播放中途 / seek 重建三条路都覆盖；原始错误链保留，日志照旧。
   顺带补上 `Player.Play` 建流水线失败时 `rf.Close()` —— 换流重试会连着失败两次，
   不关会把 HTTP 连接挂到 30s 超时。
2. `bilibili.GetDashAudioByCid`：`fnval=16` 取 `data.dash.audio[]`，**只认
   `mp4a.40.2`**（HE-AAC 40.5/40.29、Dolby ec-3、Hi-Res fLaC 全部跳过），同 codec
   取码率最高；没有可用的返回空（调用方退回合流地址）。挑轨抽成纯函数
   `pickDashAudioURL`，脱网可测。
3. `main.startCurrent`：起播返回 `ErrHEAAC` 时静默换 DASH 音轨重试（期间有
   `stale()` 复核，快速切歌不会误播）。换流成功时用户只看到「起播中…」多停
   一下，不会先弹「音频解码失败」。`blprobe info/play` 同路径，便于抓日志。

实测（BV1k3411f7mX P1）：合流起播报 `media: HE-AAC（SBR）暂不支持`，
DASH 音轨建流水线 1.3 s、时长 238.3 s、解码 3 s 无欠载。

已知代价（记录在案，不改）：go-m4a 读 fMP4 要扫完所有 moof 才能建样本表，
所以 DASH 音轨**起播**会先把整条音轨 m4s 拉一遍（4 分钟约 5.3 MB；`readHigh`
在定位回 0 后会回落，缓冲条不会假装 100%）。**seek 不再重扫**：fMP4 的
Reader 支持原地 SeekTime（go-m4a 文档明确允许 EOF 之后重定位，实测原地
seek 与全新 Reader 取到的帧逐字节一致），所以 `pipeline.seek` 对
`fragmentedBrand`（iso5/iso6/dash/cmfc…）不重开 reader，4 分钟的歌从
~1.4 s 降到 ~3 ms；合流 mp4 仍是原来的「重开 + 重解析」路径。长视频撞上
HE-AAC 时「先下完整条音轨」的代价已在 2026-11-02 的流式 fMP4 一节解决
（有 sidx 的 DASH 音轨不再走 go-m4a 的全量扫描）。

测试：`media/errors_test.go`（HE-AAC 标记与不误标、类别仍为 KindDecode）、
`media/seektime_test.go` 的 `TestFragmentedBrand`（fMP4 走原地 seek）、
`bilibili/dash_audio_test.go`（只挑 LC、取最高码率、空地址/全不可解码）、
`main_test.go` 的接线反证扩到「起播失败必须换 DASH 重试」。
门槛：`go vet` + 相关包测试 + 六平台编译。`./check.sh fast` 在本机因
`internal/view` 的 mygo 光栅测试偶发超时（HEAD 同样复现，与本次改动无关），
媒体/接口/主包测试均全绿。


## DASH fMP4 流式起播：长视频不再整条下载（2026-11-02）

用户报 3 条音乐合集（`BV1oceneaEdv` 40 分钟、`BV1vr421w7iS` 54 分钟、
`BV1ARMUzJEih` 42 分钟）「解析还是不行」。三条共同点：360P 合流都是
HE-AAC，都会走 DASH AAC-LC 回退；而上一轮的 HE-AAC 修法在 DASH 上仍用
go-m4a 的 `NewReader`，它要扫完**每一个 moof** 才能建样本表。按 192 kbps
算，1 小时音频约 75MB；`scanTopLevel` 虽然只读 box 头，但每个 moof 都夹在
mdat 中间，`remoteFile` 的 512KB 块会把整条音轨都拉下来。实测起播
16.4s / 26.3s / 31.9s（本机千兆），慢网就是「一直起播中」，还容易在某个
Range 请求上撞到 30 秒超时后报「音频格式不支持或加载失败」。

### 修法

1. 新增 `internal/media/fmp4.go`：只对**带 sidx 的 fMP4** 走流式解封装。
   - 从头读 `ftyp/moov/sidx`（B 站实测 <10KB），从 sidx 拿到每条
     reference 的 `[offset, size, duration]` 与总时长。
   - 播放时按分片读 `moof/mdat`，按 `tfhd/trun`（含 trun 的逐样本
     duration/size、tfhd 默认值、trex 默认值）展开 AAC access unit，再用
     现有 `aacpcm` 解码；`RawStream` 输出与 go-m4a 相同的「2 字节长度 +
     access unit」格式。
   - seek 用 sidx 二分定位分片，再按 trun 的采样时长丢弃目标前采样；
     不再重开解析器。
   - 分片里允许以 `styp` 开头（CMAF 常见），`findMoof` 会跳过。
   - 初始化段的格式信息复用 go-m4a：把 `moov` 里的 `mvex` 去掉后按普通
     moov 解析，取 `SampleRate/Channels/ASC`；`Duration` 用 sidx 覆盖。
2. `pipeline` 把 `rd *m4a.Reader` 抽成 `streamDemuxer` 接口；`openDemuxer`
   先尝试 `fmp4Stream`，不是带 sidx 的 fMP4（或解析失败）再退回原
   `m4a.NewReader`，没有 sidx 的流行为不变。`pipeline.fragmented` 明确
   标记原地 seek（B 站 DASH 的 ftyp brand 常是 `isom`，只看 brand 会误判）。
3. `remoteFile` 增加 `chunk` 字段（默认 512KB）；fMP4 路径改为 128KB，
   慢网下不会为了一次 512KB Range 等到 30 秒超时。顺序读时预取仍然有效
   （预取的起点正好是当前块的末尾）。

### 实测（同一网络，blprobe play）

| 视频 | 修改前起播 | 修改后起播 | seek 1200s / 300s / 2400s / 60s |
|---|---|---|---|
| `BV1oceneaEdv` (2411s) | 15.8s | 4.2s（冷 CDN，复测 4.9s） | 均正常，位置落在目标 ±0.1s |
| `BV1vr421w7iS` (3221s) | 26.3s | 1.5s | 均正常 |
| `BV1ARMUzJEih` (2535s) | 31.9s | 1.2s | 均正常 |

连续播放 20 秒跨多个分片无欠载；2x 变速 20 秒（消费分片速度翻倍）也正常。
普通 AAC-LC 合流（`BV1xx411c7mD`）仍走原路径，2.6s 起播，无回归。

### 测试与边界

- `media/fmp4_test.go`：sidx v0 解析、层级 reference 拒绝、moof/trun
  展开、`styp` 跳过、用 go-m4a `FragmentWriter` 生成真实 init+分片后验证
  读取与 seek、无 sidx 的回归。
- `./check.sh fast` 全绿；linux/windows/darwin × amd64/arm64 六平台编译全绿。
- 只支持 `reference_type=0` 的 sidx；层级 sidx、无 sidx、损坏 box 一律退回
  go-m4a（慢但不错）。单个分片上限 32MB；B 站 5 秒分片约 50–130KB。
- 初始化段仍要求 go-m4a 能解析（`mvex` 去掉后）；解析失败同样退回旧路径。

## mygo v0.8.1 – v0.8.3 升级评估（2026-11-10）

`app/go.mod` 从 v0.8.0 升到 **v0.8.3**（`go.sum` 删 v0.8.0 两行、加 v0.8.3
两行）。0.8.1 / 0.8.2 / 0.8.3 之间共 26 个提交，绝大多数是框架内部的渲染与
内存修复；**公共 API 只增不减**（逐函数名 diff：ui 包只多了
`MenuItem.Danger/Subtitle/Trailing/Content/ID/Highlighted/IconColor`、
`Menu.MaxWidth`、`ListState.HoldPlace`、`SVG.Image`、`PopoverMenuButtonOptions`，
mygo 包多了 `NewMenuIconSVG` 与 `Page.GPUProcessID`；没有任何我们用到的 API
被删），`go build` / `go vet` 直接过，需要改写的调用点为零。

本轮在升级之外落了两处「用得上」的改动（下详）：菜单条目副标题写落点时刻、
桌面字幕「鼠标穿透」。其余都是升级即生效的无条件收益。

### 逐 PR 能不能用上

| PR | 内容 | 本项目情况 | 结论 |
|---|---|---|---|
| #1388 / #1421 | tsgen 两处修正（保留内建类型名、不遮蔽 runtime 调用） | 本仓库没有 TypeScript 产物（`mygo.json` 的 `bindings` 只是历史遗留壳） | 不适用 |
| #1390 | `ListState.FollowEnd` 每次布局重读；新增 `HoldPlace` | 本仓库**没有一处**设 `FollowEnd`（逐文件 grep 0 处）：弹幕/字幕的跟随是自建状态机 + `ScrollTo`（drawer.go 的 `danmakuScrollPending` 一整套） | 不适用（已核对） |
| #1391 | 手绘菜单条目加 `Danger` / `Subtitle` / `Trailing` / `Content` / `ID` / `Highlighted`；`Menu.MaxWidth` | 本仓库的菜单是自绘面板或系统原生，只有 `Subtitle` 在**系统菜单**上也显示（macOS 14 第二行，其余平台「标签 — 副标题」）→ 用在进度条右键的「跳到下一个高能」上 | **采用（采用 1）** |
| #1392 | `PopoverMenuButton` 的 `At/Self/Open`、`NewMenuIconSVG`、`MenuItem.IconColor` | 本仓库菜单要么是手绘（设置 / 合作 UP / 外观），要么是系统原生（托盘 / macOS 菜单栏）；没有 `PopoverMenuButton` 调用点，菜单图标也不在原版设计里 | 不采用 |
| #1393 / #1394 | macOS / Windows 渲染器改成「距上次清扫过了 120 帧」就清扫空闲纹理（原来只在帧号是 120 的倍数时扫，动画帧常常错过，纹理越攒越多） | 视频弹窗、桌面字幕、悬停动画都产生持续帧 —— 纯内存收益（macOS 的 Metal 位图，见 memory.go） | 自动收益 |
| #1400 | 升级器按安装目录里的 `.mygo-files` 删掉「旧版装过、新版没有」的文件 | 与 `mygo build` 同源：release workflow 用 `go tool mygo build`，包/安装器/归档里自带清单，无需改代码。**老安装第一次更新不会删任何东西**（它们没有清单） | 自动收益（记入发布说明） |
| #1401 | `Page.GPUProcessID`（macOS/Windows 的 WebView GPU 进程） | 本仓库只有视频弹窗一个 webview，音频由自研引擎（oto）输出，不做进程级音频抓取 | 不适用 |
| #1404 | macOS 上输入法提交后补发被扣下的按键（韩文 2-Set 的 Return） | 搜索框在 macOS 上用中文/日文输入法时走同一条 `doCommandBySelector:` 路径 | 自动收益 |
| #1405 | 韩文按词断行（CSS `word-break: keep-all`），别在音节间断 | 本仓库界面是中文/拉丁，没有韩文文案，也没有 `Lang("ko")` 的文本 | 不适用 |
| #1408 / #1428 | 空闲裁剪遮罩的内存预算按 `cap(Pix)` 计；**增长的裁剪框复用上一帧的遮罩**，不再每帧新分配（一张「从封面抽出到满窗」的卡片 40 帧要 190MB） | 卡片抽出 / 抽屉 lift 动画正是「圆角裁剪逐帧变大」的形状；linebox.go 那套「负内边距替代 transform」的规避仍然是省遮罩的好办法，不必回退 | 自动收益（省 CPU + 内存） |
| #1409 | 透视变换在「窗口原点落在转向平面之后」时不再翻转符号、把整块内容丢掉 | 本仓库没有 `Perspective` / 3D 转头动画 | 不适用 |
| #1411 | 焦点在「取文本的控件」里时，空格不再翻页滚动视图（Shift+Space 同理） | 本仓库两个文本输入（主搜索、选集搜索）都不在 `Scroll` 容器里，且编辑器本来就先吃掉可打印字符 | 不影响（已核对） |
| #1415 | 分栏 diff 的 hunk 头不再越过中线 | 没有代码编辑器 / diff | 不适用 |
| #1416 | `Tester.RightClick` 能命中「行内容」上挂的菜单 | 测试面收益：进度条右键菜单的接线现在可以无头断言（本轮用上了，见 highlight_test.go） | 采用（测试） |
| #1420 | 嵌套的裁剪框伸进外层圆角时改用外层遮罩（GPU 之前会把内层内容画到圆角外面） | 本仓库大量「圆角面板 + 内部裁剪列」的结构，属于被修好的那类视觉缺陷；不用改代码 | 自动收益 |
| #1423 | markdown 支持 GitHub alerts / mentions / issue references | 本仓库简介是纯文本 `ui.Text`，没有 `ui.Markdown` | 不适用 |
| #1424 | 官网 showcase | 与代码无关 | 不适用 |
| #1425 + 0.8.3 回退 | 原生模块（Go 接口用 Swift 实现）在 0.8.3 被整体 revert | 不涉及 | 不适用 |
| #1419 | **Linux 的 `SetIgnoreMouseEvents` 从空实现变成真的生效**（给窗口一个空 input shape；X11 与 Wayland 的 layer surface 都吃） | 桌面字幕窗是三平台置顶的 Panel，一直挡着下面的鼠标手势；这条 API 在 Linux 上现在才真的能用 | **采用（采用 2）** |

### 采用 1：进度条右键菜单写出「下一个高能」的落点

- 选点规则原本只有控制器里一份（`player_extras.go` 的 `nextHighlight`：
  `At > pos+1 && Value >= 0.25`）。抽成 `view.NextHighlightPoint`
  （`internal/view/highlight.go`），控制器与菜单共用 —— 菜单显示的落点与
  真正 `seek` 的落点从此不可能漂开。
- 菜单项的副标题用 `MenuItem.Subtitle`（0.8.1）：有落点写 `m:ss` /
  `h:mm:ss`，没有则写「后面没有更多高能」。此前用户点下去才知道白点
  （等 toast）。主窗与迷你窗共用 `nextHighlightMenu`，两边文案/动作一致。
- 测试：`highlight_test.go`（选点规则的边界：`pos+1`、0.25 阈值、空数据、
  副标题两种文案；无头右键进度条 → 菜单里有该项 → 选中真的调到
  `Act.NextHighlight`）。

### 采用 2：桌面字幕「鼠标穿透」

- 桌面字幕窗压在别的窗口上，鼠标手势会被它整块吃掉。0.8.2 起 Linux 的
  `SetIgnoreMouseEvents` 真的生效（此前是空实现），于是这条开关三平台一致。
- `App.LyricsClickThrough` + 落盘键 `desktopSubtitlesClickThrough`；控制器
  `syncLyricsClickThrough` 把它应用到窗口，`lyricsIgnoreMouse(click, config)`
  保证**设置页永不穿透**（那是窗口里唯一需要点的地方）。
- **入口只在主窗**：标题栏设置下拉的「字幕鼠标穿透」行 + macOS 原生菜单里
  同一个复选框。穿透后字幕窗收不到鼠标，齿轮、拖动都不响应 —— 把关闭入口
  放在它自己身上等于锁死。窗口创建、重新显示、显示页/设置页切换时都会重新
  同步一次。
- 测试：`lyrics_test.go` 的纯函数优先级表与跨重启保留；`settingsmenu_test.go`
  的开关回调；`menu_test.go` 的原生复选框 + 勾选回调落盘。

### 门槛

`./check.sh`（vet + 全包测试 + linux/windows/darwin × amd64/arm64 六平台编译）
与 HEAD 对比：`internal/view` 失败清单逐条一致（HEAD 既有失败）。升级本身
不需要改任何调用点。

## mygo v0.9.0 升级评估（2026-11-13）

`app/go.mod` 从 v0.8.3 升到 **v0.9.0**（go-aac 0.7.0 → 0.7.1；新增间接依赖
`mewkiz/flac`、`klauspost/compress`、`ulikunitz/xz`、`digitalxero/rpm`、
`x/crypto` 等）。**公共 API 只增不减**（逐函数名 diff：ui 包与根包一个导出函数
都没少），`go build` / `go vet` 直接过，需要改写的调用点为零 —— 但 0.9.0 有一批
**行为变更**，逐条核对如下，随后两处「用得上」的新能力在同轮落地。

本轮落地的两件事：外观第四档「跟随系统」（`daf0c7f`）、桌面字幕穿透统一改用
`Window.SetInputRegion`（`87cfce9`，删掉 Linux 自拼的 GDK 输入形状与
Windows/macOS 逐 tick 的 `SetIgnoreMouseEvents`）。

### Breaking changes 与行为变更（逐条核对的结论）

| 变更 | 内容 | 本项目受影响点 | 结论 |
|---|---|---|---|
| sqlite 插件 | **`sqlite.LibraryPath` 与 `MYGO_SQLITE_LIBRARY` 移除**（改用 `MYGO_NATIVE_SQLITECORE`） | 本仓库**没有** sqlite 插件：`app/**/*.go` 与 `mygo.json` 里 grep 不到任何 `sqlite` / `MYGO_SQLITE` 引用。 | **无影响（已核对）** |
| `Focus()` 滚入视野 | **元素获得键盘焦点时，框架会把包住它的滚动容器滚到刚好露出它**（同 web 的 `focus()`；按住指针键时不滚） | 本仓库的 `Element.Focus()` 只有两处：① 抽屉 tab 箭头选择（`tabArrowSelect`）—— 抽屉表头的 tab 排在普通 `Row` 里、**不在滚动体**；但**收藏夹胶囊那一排在 `ui.ScrollHorizontal` 里**，左右方向键移到屏外的胶囊时会被自动滚进来；② 主搜索框点内腔聚焦（`home.go`）—— 搜索药丸在主区 `homeStage` 的 `Column` 里（窄窗的滚动只在它下面的 `nowPlaying`），不在滚动体。 | **收藏夹胶囊排「受影响且是收益」**（键盘换夹子不再需要先点左/右键）；其余两处不受影响 |
| 会话结束退出语义 | **注销 / 关机时 `OnBeforeQuit` / `OnClose` / `OnWillQuit` 也会被调用且不可取消**，监听器必须**同步完成**（不能弹窗 / 不能等 goroutine）；`OnQuit` 改到窗口状态保存**之后** | 本仓库 `OnBeforeQuit` 只置 `c.quitting = true`（同步、无对话框、无 goroutine）—— 正是要求的形状。主窗 `OnClose` 在 `quitting` 时直接放行；字幕窗 `OnClose` 在 `quitting` 时同步 `saveLyricsPos`（KV 原子写，小且快）。`OnQuit` 我们**没注册**；窗口位置自己用 KV + 轮询管，不用 `StateKey` → 顺序变化无关。 | **无影响（已核对）**。已知代价：系统结束会话不走 `c.quit()`，所以最后不到 5s 的本地断点可能丢（`trackResume` 每 5s 落盘）、云端那一笔不上报 —— 注销场景可接受，见下「后续跟进」 |
| #1542 | **macOS 最小化算可见**（`IsVisible()` 在最小化窗口上返回 true） | 本仓库读 `IsVisible()` 的地方：`OnActivate`（Dock 点击恢复主窗）、进迷你前存位置、字幕窗 `OnMove` 存位置、`viewers` 的轮询闸门、`taskbar`（Windows-only）。最小化现在算「可见」，`OnActivate` 会早退 —— 而 macOS 的 Dock 图标点击本来就会还原最小化窗口，不需要我们再 `Show`/`Focus`。轮询闸门以 `Context.WindowHidden` 为主判据，不受影响。 | **采用（升级即生效）**；macOS「最小化后点 Dock 图标」的实际手感列入真机确认 |
| macOS popover 跟随外观 | 状态栏 popover 用应用的 `effectiveAppearance`（不再跟系统菜单栏的对比度） | 本仓库的菜单要么自绘（液态玻璃面板），要么是 macOS 原生菜单栏 / 托盘右键临时菜单，**没有系统 popover**。 | **不适用** |
| #1591（隐藏窗立即绘制） | 通过 DirectComposition 显示的窗，首帧要等 DWM 真的合成完再 uncloak（用 `DwmFlush` 等，不再直接显示） | 主窗正是「`Hidden: true` 建 → `setupTaskbar` 装好消息钩子 → `Show`」，这条修掉的正是「Show 之后先露一帧黑/底层像素」的启动闪烁。 | **采用（升级即生效）** |
| Windows 透明窗渲染策略 | 透明窗的内容透明处不再被不透明 redirection bitmap 盖住；并且对「无边框 + 透明 + 无材质 / 无阴影」的窗口设 `DWMNCRP_DISABLED`，DWM/GDI 不再往它上面画 NC 装饰 | ① 唯一的 webview 是视频弹窗 —— 独立的普通窗口、**不是透明窗**，所以「透明 WebView 背景」那条碰不到我们；② 主窗正是 `Transparent + Frameless + 无 Vibrancy/Shadow`（Windows），会命中新的 `plainTransparentFrame` 策略 —— 与我们对 `DwmSetWindowAttribute` 的 `tuneWindowFrame`（边框 `COLOR_NONE` + `DoNotRound`）是同一件事的框架侧收口。 | **采用（升级即生效，与 `windowframe_windows.go` 互补）** |
| Windows 中文单字体 | DirectWrite 路径上，没有语言写汉字的 Han 字符仍取用户区域语言的那一套字体（此前逐字回退会把中文拆成多套字体混排） | 本仓库是全中文自绘界面（文字都走 mygo 的文本引擎）。 | **采用（升级即生效，中文观感更统一）** |
| Linux 托盘模板图标 | `IconIsTemplate` 的模板图在深色桌面自动染白（此前 Linux 不处理模板） | 本仓库 Linux/Windows 用的是**彩色** `tray.png`，`trayIconFor` 只对 macOS 传模板标（`IconIsTemplate: false`）。 | **不适用（Linux 不走模板图路径）**；以后若给 Linux 换模板图，这条才生效 |

### 新能力：采用

| 能力 | 内容 | 本项目用点 | 结论 |
|---|---|---|---|
| **`Theme.IsDark()` + `Theme.OnUpdated`** | 读桌面当前是否为深色外观；外观变化时回调 | 外观面板第四档 **`system`「跟随系统」**（`daf0c7f`）：`main` 启动读一次 `IsDark()`，之后只在 `OnUpdated` 回调里再读一次；`App.SetSystemDark` 值没变返回 false 且不重建主题。**只读值 + 订阅，不调 `SetSource`**（那会把 `IsDark()` 变成我们自己选的值）。落盘的是档位名 `system`，不是解析出的 light/dark；系统读数未知时退回 `auto` 的按时间行为。 | **采用（已落地）**；验证：`app/appearance_test.go` 三档 round-trip（含新增 `TestAppearancePrefsSystemRoundTrip`）、`internal/view/appearance_test.go` 的 `TestAppearanceSystemResolves` / `TestAppearanceSystemDarkUpdatesTheme` / `TestAppearanceSystemSurvivesRebuilds` / 四档弹层高度稳定 |
| **`Window.SetInputRegion`** | 窗口只在给定矩形里收鼠标，其余部分把指针让给下面的窗口（三平台统一） | 桌面字幕穿透（`87cfce9`）：输入区域矩形 = `lyricsInputRegionRects(lyricsGearShapeRect(...))`，与画出来的设置键同源；删掉 Linux 自拼的 cairo/GDK 输入形状与 Windows/macOS 逐 tick 的 `SetIgnoreMouseEvents`（它优先级高于 `SetInputRegion`，留着新 API 会失效）。窗口尺寸变化用 `OnResize` 重新下发，不再只设一次。**带回退**：`lyricsClickThroughRouteFor` 在区域不可用（Linux dlopen 不到 libgtk-3/libgdk-3、窗口未 realize）时退回整窗穿透 + 指针轮询。 | **采用（已落地）**；验证：`lyrics_clickthrough_test.go` 七条（矩形随缩放/夹窗/最小尺寸、选路两态、首选/回退路径、未布局回退、重下发判据、与设置键热区同源）。真机确认 Windows/macOS 的穿透手感 |

### 新能力：评估后不采用

| 能力 | 内容 | 本项目情况 | 结论 |
|---|---|---|---|
| **音频 AAC / FLAC / ALAC 解码** | 0.9.0 的 `audio` 包把解码内建了：`audio.Decoder`（float32 交错样本 + 按帧 `SetPosition`）、`audio.OpenStream` / `NewPlayer`（自带 WSOLA `SetPreservesPitch` + 变速 + 混音）、`audio/mp4` 的 `ReadTrack` 与 packet 级 `Codec.Decode(dst, packet)`、`audio/aac.NewCodec/NewADTSDecoder`、`audio/flac.NewDecoder` | 核过导出面：**有 packet 级解码，但没有把 packet 交给调用方的 demux** —— `mp4.ReadTrack` 只给 codec / config / duration（样本表、分片与 Range 拉取都在框架内部），也没有 EQ、`Buffered()`（缓冲条要）、HE-AAC 探测（`audio/aac` 明确不解 SBR）。这些 `internal/media` 全有（EQ + WSOLA 变速 + `Buffered()` + `ErrHEAAC` + sidx 流式 fMP4），接过去等于把自己的引擎拆掉且拿不到 packet 来源。 | **不采用（替不掉 `internal/media`）**；上游需要 packet 级 demux API（把 access unit 交给调用方）才谈得上替换 |
| `ListState.Choose` | 程序化选中某一行 | 本仓库列表不用 `ListState.Selected`（选中态是自绘的 `headerState` / 状态字段）。 | **不适用** |
| `SplitButton` | 主键 + 下拉的主次按钮 | 原版界面没有这种组件（设置/合集都是独立键 + 自绘面板）。 | **不适用（无对应原版设计）** |
| 滚动条新样式 / `ScrollbarAxes` 分轴隐藏 | 逐容器改滚动条外观；单独隐藏水平/垂直条 | 长列表已用 `KeepScrollbars(true)`；观感走主题令牌（与原版对齐），没有需要逐容器改样式或只隐一轴的场景。 | **不采用（现状够用）** |
| `FocusOptions.PreventScroll` | 移动焦点但保持容器滚动位置 | 我们唯一聚焦到滚动体内的调用（收藏夹胶囊）**要的正是滚入视野**；搜索框不在滚动体。 | **不采用（语义相反）** |
| `App.Relaunch` | 重启应用（0.9.0 多了 `Relaunch(args ...string)`） | 0.8.x 就在用（更新装好后「立即重启」）；带参数重启用不上（我们不需要换命令行参数重启）。 | **不采用（参数版用不上）** |
| `App.ClearWindowStates` | 忘掉框架记的窗口状态 | 本仓库窗口位置/尺寸自己用 KV 管，**不设 `StateKey`**。 | **不适用** |
| `App.ChosenLocale` | 用户在系统里选的语言 | 界面只有中文，没有语言设置。 | **不适用** |
| `Power.KeepRunning` | 无窗口显示时也保持满速（防 App Nap 等） | 音频是自研 oto 输出，不是 mygo 的音频引擎；隐藏到托盘时我们**主动**停帧省电，没有需要保活的后台计算。 | **不采用（与省电设计冲突）** |
| `ClipboardOptions.Concealed` | 剪贴板内容标记为机密（macOS / Linux 剪贴板管理器尊重） | 只复制视频链接，没有密码类内容。 | **不适用** |
| `Shell.DefaultApp` / `PreviewItem` | 查默认打开程序 / Quick Look 预览 | 没有「用默认程序打开」「快速预览」入口（只 `Shell.OpenExternal` 开浏览器）。 | **不适用** |
| 终端 `Options.OnDrop` | 拖文件到终端 | 本仓库没有终端。 | **不适用** |
| 更新器改进 | HTTP 429/5xx 按 `Retry-After` 重试、盘符根目录（`D:\`）的工作目录命名（#1529） | 我们走 `mygo.Updater`，这些是升级即生效的健壮性修复。 | **自动收益（无需改代码）** |
| native modules（实验性） | Go 接口用 Swift/Rust/Zig 实现 | 本仓库没有需要跨语言实现的原生模块，也不引入额外工具链。 | **不采用（实验性、无需求）** |

`ui/video` 原生视频替代 webview —— **已评估并落地**，见下一节。

### 门槛与后续跟进

- `./check.sh`（vet + 全包测试 + linux/windows/darwin × amd64/arm64 六平台编译）
  与 HEAD 对比无新增失败；升级本身不改任何调用点。
- 需要真机确认：① 收藏夹胶囊排键盘换夹子的自动滚动手感；② Windows/macOS
  字幕窗「设置键可点、其余穿透」的实际手感（`87cfce9` 记录里已列）；
  ③ macOS 最小化主窗后点 Dock 图标的恢复。
- 已知代价（记录在案，本轮不改）：系统注销/关机路径不走 `c.quit()`，
  最多丢不到 5s 的本地断点，云端进度那一笔不上报。

## `ui/video` 原生视频评估（微轮 D，2026-11-14）

**结论：可行，且已实施「原生为主 + webview 回退」。** 本机无头实测（Linux +
GStreamer 1.x）跑通真实 B 站流：起播 368ms、seek 到 60s 落地、2 倍速生效、
640×360 非黑像素 225998/230400（99.7%）、音量/静音可下发。

### 关键发现：不需要 mux DASH

`internal/bilibili` 的 `GetUrlByCid` 走的是 playurl 的 **`platform=html5`**
分支，返回 `data.durl[]` —— 这是 **渐进式 MP4**（视频 + 音频复用在一个
`mdat` 里），不是 DASH。ffprobe 核实（BV1bkW86bEij / cid 43466689456）：

```
video h264 High 30 640x360 30/1
audio aac  LC        2ch
format mov,mp4,m4a,3gp,3g2,mj2 152.996s 9634640B
```

也就是说：现在 webview 里 `<video src=...>` 播的就是「自带音轨的单一媒体源」，
正好是 `ui/video` 吃的形状。**音视频分离只发生在 `internal/media`（纯 Go 音频
引擎，走 DASH 音轨）**，与视频弹窗是两条独立的路。

所以 §2 里的三条路径，实际只在「拿不到 durl、只能拿到 DASH」时才需要：

| 路径 | 音画同步 | seek | 倍速 | 音量/静音 | 结论 |
|---|---|---|---|---|---|
| **A. durl 渐进式 MP4 直接交给 `ui/video`**（本轮采用） | 框架内建（单一时间轴，一个引擎既解码又出声） | `VideoPlayer.Seek`，Range 续传 | `SetRate`（GStreamer 挂 `scaletempo` 保音高；MF 设 `PlaybackRate`；AVF 设 `rate`） | `SetVolume` / `SetMuted`，三平台原生实现 | **采用**：零 mux 成本，四行为全由框架保证 |
| B. 自己 mux 成 fMP4 再交给 `ui/video` | 同 A（mux 后仍单一时间轴），但 **mux 本身要重写时间戳**：DASH 两条轨的 `sidx` 起点不一致，必须按 `tfdt`/`baseMediaDecodeTime` 对齐，错一帧就是长期唇音不同步 | 要先在临时文件里建索引，否则 seek 只能从头解 | 同 A | 同 A | **不采用**：`internal/media/fmp4.go` 只解**音轨**（AAC access unit + `sidx`），没有视频轨解析，也没有 muxer；补一套「视频轨解析 + muxer + 时间戳对齐」是数千行 + 一类新的 A/V 漂移 bug，换来的只是「在 durl 拿不到时也能原生播」这个罕见场景 |
| C. 视频 `ui/video` + 音频继续走 oto | **两条时钟**：GStreamer/MF/AVF 各有自己的播放时钟，oto 是另一个。要同步只能「以视频位置为准，每 N 帧把音频引擎 `Seek` 一次」——每次 seek 都会断音（`internal/media` 的 seek 要重建解码位置），实测这类补偿在倍速下必然产生周期性咔哒 | 两边都要 seek，且要重新对齐 | 两边都要变速，且 WSOLA 与 `scaletempo` 的相位不同 → 持续漂移 | 两套音量，静音要下发两次 | **不采用**：同步是「猜」出来的，而 A 是框架保证的 |

结论一句话：**B 站这条链路根本不需要 mux**，A 是唯一既正确又便宜的路径。

### 回退（必须，且由用户决定）

WebView 那条路、`frontend/video.html`、设置里的「原生视频播放」开关与 `nativeVideoPlayer` 键**全部保留**。命中下面几道闸门时，**不自动回退**：原生不可用就弹应用内对话框问用户，由用户自己选「切换到 WebView 播放」还是「取消」（`video_fallback.go`）。

1. **设置项**：设置菜单里「原生视频播放」开关（默认开，键
   `nativeVideoPlayer`，只有明确写 `"false"` 才关 —— 老版本没有这个键，
   升级后不会被静默降级）。关掉立即生效（`Manager.SetNativeEnabled`），不用重启。
   开关=webview 时就算原生可用也老老实实走 webview（不擅自改用户的选择）。
2. **缺媒体框架**：`ui/video.OpenURL` 返回 `ErrUnsupported`（Linux 缺
   GStreamer 1.x / `gst-plugins-base` 的 playbin+appsink，或系统版本太老）
   → `Open` 返回 `*FallbackPrompt`（此时连窗口都没开，不存在「先黑一下再弹」）。
   对话框说明**为什么**（「当前系统无法使用原生视频播放：…」，平台文案在
   `internal/video/nativehint_<os>.go`：Linux 写明缺哪些插件，macOS / Windows
   给通用兜底文案）和**怎么修**（Linux 给可直接复制的 apt / dnf / pacman 命令，
   包名覆盖 playbin/appsink、MP4 解复用与 H.264/AAC 解码器）。
3. **起播失败**（解码器缺失 / 流断了 / 起播超时）→ `onFailed` 关原生窗
   （走既有的「退出视频播放」收尾），再弹**同一个**询问。判据是播放器真的
   `Err()`，还在加载 / 缓冲时不会弹。
4. **地址不合法**（空 / 自定义协议）→ 静默走 webview（不是故障，不问）。

用户选「切换到 WebView 播放」→ `nativeVideoPlayer=false` 落盘 + `SetNativeEnabled(false)`，
并用 webview **立即重开当前这一集**（进度取原生窗回传的位置，没有则用请求
自带的续播点），此后不再问。用户选「取消」→ 不播（回主窗），开关保持原样，
下次起播仍会再问。没有「不再询问」这类会悄悄吃掉用户选择的选项。

这意味着**不再有「一次判定失败就本次运行不再重试」的闩锁**：修好 GStreamer
之后下一集就会用上原生（不需要重启）。

### 代价

| 项 | 值 |
|---|---|
| 新增 Go 依赖 | **0**（`ui/video` 在 mygo v0.9.0 里，已依赖；不 import 的包不链接任何代码） |
| 新增运行时依赖 | **仅 Linux**：`libgstreamer-1.0.so.0` + `libgstapp-1.0.so.0` + `libgstvideo-1.0.so.0` + 插件 `playbin`/`appsink`（`gst-plugins-base`）+ 实际解码器（`gst-libav` 或 `gst-plugins-bad` 的 `openh264`/VA-API）。纯 dlopen，**不需要 CGO、不需要编译期头文件** |
| 安装包体积 | **不变**（不静态链接 GStreamer，只是运行时 dlopen）。用户机器上没装 = 回退，不是启动失败 |
| 启动路径复杂度 | +1 次 dlopen 探测（只在第一次开视频时）+ 一次 `OpenURL`（异步，不阻塞界面） |
| 内存 | 原生窗无 WebView2 那套进程（Windows 实测 webview 弹窗 ~450MB 增量）。原生窗只有解码器 + 一帧纹理。**这是本轮的第二个动机**（第一个是音画同步由框架保证） |
| 平台退化 | Linux：GNOME 默认不装 gst-libav → 能起播但**没有 H.264 解码器** → 命中闸门 3，弹对话框让用户选「切换到 WebView 播放」（可感知，不是黑屏）。Ubuntu 24.04 的 `gstreamer1.0-libav` 不在默认安装里，README 的 Linux 依赖说明需要补一句（见下「需要跟进」） |

### 已无头验证 / 需要真机确认

**已无头验证**（`go test ./internal/video/`，Linux + GStreamer）：

- `TestNativeEligible` / `TestSpeedStep` / `TestSeekTarget` / `TestClockText` /
  `TestNativeFallbackPrompt`：地址判据、倍速档位循环（与主窗 `speedOptions` 同值）、
  进度条夹取、时间文案、询问文案（为什么 + 怎么修）。
- `TestNativeUnavailableAsksInsteadOfFallingBack` /
  `TestSwitchToWebViewReopensSameEpisode` / `TestCancelFallbackKeepsNativeChoice` /
  `TestNativeStartFailureAsksUser` / `TestNativeReportWaitsForFailure` /
  `TestNativeAvailableOpensNativeWithoutAsking` /
  `TestManagerWebViewChoiceRespected` / `TestManagerFallbackNotifies` /
  `TestManagerNativeActive`：询问式回退的两支（切换 / 取消）、不擅自改开关、
  原生可用时不问、加载中不误判失败、状态查询。
- `TestNativeFixHintLinuxCommands`（`nativehint_linux_test.go`）：Linux 安装命令
  与包名覆盖实际解码需求。
- `TestVideoFallbackPromptShowsDialogWithoutSwitching` /
  `TestVideoFallbackSwitchPersistsWebView` / `TestVideoFallbackCancelKeepsNative` /
  `TestVideoFallbackPromptNotStacked` / `TestVideoOpenErrorPromptMapping`（根包）：
  对话框文案与两个按钮、「切换」落盘 webview、「取消」保持不变、同一条询问不叠层。
- `TestNativePlaysRGB`：**真解码**（mygo 的 rgb.mp4，H.264 + AAC）——
  起播、首帧像素为红、seek 到 0.9s 落地、`SetRate`/`SetVolume`/`SetMuted`
  真的下发（不是空实现）、时长非零。
- `TestNativeViewControls` / `TestNativeViewSeek` / `TestNativeViewEndedReplaysFromZero`：
  渲染原生窗视图（`ui.NewTester`），点「暂停」/「倍速」/「静音」/进度条都真的
  调到播放器；播完再点播放先 `Seek(0)`（否则 AVF 停在末尾是空操作）。
- `TestNativePlaysRealBili`（`BILI_FM_TEST_VIDEO_URL=…` 时启用）：**真实 B 站流**
  —— 640×360、时长 2m33s、seek 到 60s 落地。
- `TestSettingsMenuNativeVideoToggle`（`internal/view`）：设置项存在、点击回调、
  菜单不收起、默认开。
- `TestPrefNativeVideoDefaultOn`（根包）：`""`/`"true"` → 开，`"false"` → 关。

**需要真机确认**：

1. **Windows / macOS 的音画同步与起播**：本机只有 Linux，Media Foundation 与
   AVFoundation 的引擎只做了交叉编译验证。
2. **Linux 上的实际解码器覆盖**：本机 `gst-inspect-1.0` 有 `avdec_h264` /
   `openh264dec` / `vah264dec`（274 插件）。GNOME/KDE 默认安装可能只有
   `gst-plugins-base` → 命中回退。需要在「干净 Ubuntu 24.04」「干净 Fedora」
   各跑一次。
3. **倍速下的音高**：Linux 用 `scaletempo`（框架内建），macOS 的
   `AVPlayer.rate` 在 0.5x/2x 的音高行为、Windows 的 `PlaybackRate` 是否需要
   `MFPROPERTY` 才保音高 —— 都要人耳听。
4. **视频窗的观感**：标题栏悬停唤出（顶部 36px）、控件条的玻璃/暗底、拖动区、
   三平台的窗口阴影与圆角。无头测试只能证明控件存在且接线正确。
5. **全屏 / 画中画 / 系统媒体键**：本轮**没有**接（webview 路径靠浏览器自带，
   原生路径需要自己接 `SetFullScreen` 与系统媒体中心）。这是已知功能差集，
   见下。

### 功能差集（相对 webview，明确不做）

| 功能 | webview | 原生 | 说明 |
|---|---|---|---|
| 弹幕覆盖层 | 页面 CSS 可叠 | 基本弹幕 | 原生窗已做滚动 + 顶部/底部固定（见文末「视频窗基本弹幕」）；webview 回退路径不注入 |
| 画中画 / 系统媒体键 | 浏览器自带 | 无 | 后续：接 `SetFullScreen` + `mediacenter`（主窗已有） |
| WebM / VP9 | 有 | 视系统解码器 | 本仓库只播 B 站 MP4，不受影响 |
| 内嵌字幕轨 | 浏览器渲染 | 无 | B 站字幕走 `player_extra.go` 的独立字幕窗，与弹窗无关 |

### 上游需要补什么（如果要继续收敛）

1. `ui/video` 目前**没有**「播放中切换音轨 / 字幕轨」与「全屏」API。前者我们
   不需要（音轨在 `internal/media`），后者要自己调 `Window.SetFullScreen` +
   自绘控件（已做）。
2. `VideoPlayer` 没有暴露 `Buffering`（`ui.VideoPlayer` 有 `Buffering()`，但
   `ui/video` 的引擎把 `media.Buffering` 状态吞在内部）。缓冲条只能靠
   `Ready()` 的翻转近似 —— 本轮没画缓冲条。
3. GStreamer 的 `appsink` 路径是「拉 NV12 到 Go 内存再交给渲染器」，**没有**
   用 `GLMemory`/`dmabuf`。4K 下会有一次全帧拷贝；360P 无感。

## 视频窗基本弹幕（微轮 E，2026-11-14）

### 复用了哪条链路

弹幕数据没有在视频窗里再写一遍：新增 `internal/danmaku.Store` 把原先
**弹幕抽屉**（`startDanmakuFetch`）与**热力条**（`startDanmakuHeat`）各自
`GetDanmakuList` 的两条请求收成一份 —— 按 cid 并发去重、有界缓存（4 条
视频）、结果排序后只读共享。抽屉、热力、视频覆盖层现在都走它；请求/解析
仍是 `internal/bilibili.GetDanmakuList`（XML + gzip/deflate），没有第二套。

排版与时间轴在 `internal/danmaku.Overlay`（无 ui 依赖，可无头测试）；
`internal/view.VideoChrome` 只把 `Sprites()` 画成文字元素。

### 做了什么

- **滚动弹幕**：从右向左、右侧入场、按轨道分配。
- **顶部 / 底部固定弹幕**：停留 4s、水平居中；有固定弹幕时从上下各预留
  最多 2 行，滚动弹幕不会盖在它们上面。
- **时间轴**：本地时钟按 `dt × 倍速` 推进，以播放器位置为准做校正
  （偏差 > 0.4s 视为 seek → 对齐并重建可视集）。暂停不推进；seek 后只保留
  `[pos - 最长存活, pos]` 的条目；播完清空；换集 `SetItems` 立刻清空。
- **性能护栏**：同屏上限默认 **60**（设置可调 30 / 60 / 100）；满了丢弃
  新条目（计数），不重排已有条目。每帧只做「过期回收 + 到点入场」，
  按位置滑窗，不遍历全表。
- **开关**：视频窗控件条的弹幕键 = 总开关；主窗设置菜单有同名
  `settingsToggle`；macOS 原生菜单也有「弹幕」复选框。三处同一事实源。
- **基本设置**（主窗设置菜单 →「弹幕设置」子面板，改完立即下发到已开着的
  视频窗，不需要重开）：不透明度 30/50/70/100%、字号 小/中/大（18/24/30）、
  显示区域 铺满整屏/上方 1/2、同屏上限 30/60/100。

### 轨道分配算法

- 速度只由屏宽决定：`speed = max(屏宽/7.5, 100px/s)`，**与文本长度无关**。
  所以同一轨道里后入场的弹幕永远不会追上先入场的（追上是「短文本更快」才会
  发生的事）。
- 滚动轨道空闲判据：前一条的**尾巴离开右沿**（`enter + 文本宽/速度`）后，
  该轨才可复用。固定弹幕占轨 `停留 4s`。
- 长弹幕占轨更久，紧随其后的短弹幕会被挤到别的轨道（测试
  `TestLongItemBlocksLaneLonger`）。文本按 60 字符截断，保证一条弹幕的
  存活时长有上界，seek 重建的滑窗宽度才有上界。
- seek 重建只回看 `(屏宽 + 60 字符宽)/速度`（≈ 8~16s），在窗口内用同一套
  贪心重新分配轨道；不是每帧全表重排。

### 实测数字（Linux，无头）

| 项 | 数字 |
|---|---|
| `Overlay.Sync` 单帧（2 万条弹幕、600 帧、同屏 100） | **≈ 0.4µs/帧**；同条件「每帧扫全表」≈ 20µs/帧，**约 55×**（`TestWindowCostVsFullScan`） |
| 视频窗整帧（640×360、Tester 复用运行时、强制重建+重绘） | 上限 60（同屏 60）：**0.83ms/帧**，关弹幕 0.37ms（净增 **0.45ms**）；上限 100（同屏 100）：1.19ms，关 0.26ms（净增 **0.94ms**）（`TestDanmakuRenderCost`） |
| 同屏上限默认 / 可选 | 60 / 30、60、100 |
| 缓存 | 最多 4 条 cid；失败不缓存（可重试），成功空结果也缓存 |

### 设置键（KV 只增不改）

`danmakuOn`（true/false）、`danmakuOpacity`（0.3~1）、`danmakuFontSize`
（0~2）、`danmakuArea`（full/half）、`danmakuMaxOnScreen`（10~200，界面
三档）。键不存在时用默认值（开 / 100% / 中 / 整屏 / 60）。

### 没做的（本轮明确不做）

- 弹幕**发送 / 点赞 / 举报**、屏蔽词、关键词高亮、智能防挡脸、逆向弹幕的
  独立方向、高级/代码弹幕（type 7/8/9 直接跳过）。
- **webview 回退路径**没有弹幕覆盖层：只有原生窗有。没有媒体框架的机器
  仍然能看视频，但看不到弹幕。
- 弹幕与字幕的避让、按用户等级/池类型过滤、按时间轴拖拽预览。

## 视频窗关闭语义（微轮 4a，2026-11-14）

用户实机报的四条（原生视频窗）：

1. 上下各有一个关闭按钮 —— 重复；
2. 右上角那个关闭会**退出整个应用**；
3. 顶栏需要且只需要三颗：弹幕 / 最小化 / 退出视频播放；
4. 播放中退出视频 → 音频接力续播（预期），但主窗播放按钮**没有变成「播放中」**。

### 语义（定死，不再讨论）

- 视频窗只有两种「离开」：
  - **退出视频播放**（顶栏第三颗键 / 窗口态 Esc）：关视频窗 → 回主窗；是否
    续播音频按既有 `video.RelayOnClose`（播放中→接力续播；暂停/播完→不续播）。
    **不退应用。**
  - **最小化**（顶栏第二颗键 / Ctrl+W）：窗口最小化，播放继续、声音继续
    （**最小化 ≠ 暂停**），恢复后画面与进度接续。
- **退出应用只能从主窗发起**。视频窗里任何按钮都不许走 `quit()` /
  `OnQuit` / 主窗的窗口关闭回调；唯一能退出应用的还是键盘 Ctrl/Cmd+Q
  （系统级，与 macOS 应用菜单同一个动作，不是按钮）。
- 底部控件条**不再有关闭键**（与顶栏重复）；弹幕键按用户要求上移到顶栏，
  同一个开关不做两处入口。控件条现在是：播放 / 时间 / 进度 / 倍速 / 音量 / 全屏。

### 误退应用的根因

顶栏那颗关闭键接的是**窗口拆除链**，不是「退出视频播放」这条语义链：

```
VideoChrome.close() → OnClose → nativeWindow.close() → mygo.Window.Close()
   → 主线程上同步 destroy → OnClosed → 关播放器 → 主窗收尾（Win.Update）
```

也就是说，视频窗的关闭键走进了应用级的「关窗」链条（主窗的 `OnClose` 是
「关窗=隐藏到托盘」，`App.OnWindowAllClosed` 是「别退出」的兜底）—— 而
`Window.Close()` 在 mygo 里是**主线程同步**的，于是「在窗口自己的视图帧里
把窗口拆掉」：帧还没画完，`native` 已经销毁，同一个帧继续用已销毁的窗口
（`internal/video` 的 `onFailed` 早就因为这个原因把「关窗 + 建窗」丢到
goroutine 上）。窗口消失得比主窗收尾还快，看起来就是整个应用没了。

修法两条：

1. **动作链改名换义**：顶栏第三颗键是「退出视频播放」（`video-exit`），只调
   `close()` → `OnClose`；`OnQuit` 在 `videochrome.go` 里只剩 `do(videoKeyQuit)`
   一处（键盘），按钮一个都碰不到。
2. **关窗延迟到这一帧之后**：`chromeFor` 的 `OnClose` 改成 `go n.close()`。
   点击是在视图构建里读出来的，先让这一帧画完再拆窗口。

### 接力状态怎么同步（用户第 4 条）

`applyVideoClose` 的判据没变（`video.RelayOnClose`），但**只采一次**引擎状态
不够：`Resume()` 只是「请求」—— 音频引擎在重建流水线时 `p.op` 还是 `nil`
（与 `openVideo` 那次起播竞态同一个窗口），这一枪是空操作，而引擎会在几十~
几百毫秒后自己开始出声。采样落在过渡态，就把「引擎在放、按钮还是暂停」
写死在了界面上（用户报的正是这一格）。

所以离开视频窗之后记一段**跟随窗口**（`videoPlayingSettle` = 2s）：
`syncPlayingFromEngine()` 在窗口期内把主窗 `Playing` 继续从引擎读回，挂点是
音频引擎已有的心跳（`wirePlayer` 的 `OnProgress`，500ms 一次），不另起定时器
（测试里会留后台 goroutine，界面线程上也会和播放键抢状态）。窗口期过了就
彻底退出跟随，`Playing` 回到由播放键 / 起播收尾维护。

不变式（测试逐条钉）：**任何离开路径执行完之后 `主窗 Playing` == 音频引擎的
实际状态**。`app.Playing` 就是播放按钮的图标与 tooltip 的唯一来源
（`playerbar.go` 的 `transport`），所以「按钮状态 == 引擎状态」是同一句话。

### 视频窗开着时主窗播放栏显示什么（结论）

**保持暂停态**，不新造「视频播放中」。

- 原版（tauri）的视频是主窗内的浮层，`playerVideo` 盖住整窗、播放栏根本
  不可见 —— 等价于「不显示」。原生版是两个窗口，主窗看得见，那就按**引擎的
  真实状态**显示：视频占着声音时音频引擎确实在暂停，按钮显示暂停不撒谎。
- 本轮钉死的不变式是「按钮 == 音频引擎」，显示「视频播放中」会立刻违反它
  （引擎没在放）。要显示视频态，得先把 `Playing` 的语义改成「当前在响的那个
  引擎」，那是控件条复用那一轮（4b）的事。
- 已知取舍：视频窗开着时主窗的播放键图标是「播放」，但点它实际控制的是
  视频（`togglePlay` 的 `VideoOpen` 分支）。4b 若给播放栏加「视频播放中」
  标签，这条取舍就自然消掉。

### 最小化（mygo API 与平台差异）

`mygo.Window.Minimize()`（v0.9.0，`window.go:1043`）：

| 平台 | 实现 | 备注 |
|---|---|---|
| macOS | `[window miniaturize:]` | 系统动画异步；`IsMinimized()` 读 `isMiniaturized` |
| Windows | `ShowWindow(hwnd, SW_MINIMIZE)` | 同步 |
| Linux/GTK | `gtk_window_iconify` | **Wayland 没有 iconify 协议**，合成器可能不响应 |

最小化只动窗口、不碰播放器：声音与进度照常走（`ui/video` 用系统媒体框架，
与窗口可见性无关），恢复后画面从当前位置接上。Wayland 上 iconify 无效时
**不**退化成隐藏 —— 视频窗没有托盘入口，藏了就回不来，宁可窗口保持原样。

### 测试

| 测试 | 钉住什么 |
|---|---|
| `TestVideoChromeTitleBarHasThreeKeys`（view） | 顶栏恰好三颗；关闭键全窗只有一颗；320×200 窄窗也不丢键 |
| `TestVideoChromeExitVideoDoesNotQuit`（view） | 真实点击「退出视频播放」→ `OnClose` 1 次、`OnQuit` **0** 次；Cmd+Q 仍走 `OnQuit`（证明这条不是空转） |
| `TestVideoChromeMinimizeKeepsPlayback`（view） | 点最小化 → `OnMinimize` 1 次、播放器零动作、几帧后状态不变 |
| `TestVideoChromeButtonsNeverReachQuit`（view） | 源码契约：`v.OnQuit` 只出现在 `do(videoKeyQuit)` |
| `TestVideoExitClickLeavesMainWindowMatchingEngine`（main） | **真实点击** × 三条路径（播放中/暂停中/自然播完）→ 主窗 `Playing` == 引擎，且值符合接力规则 |
| `TestVideoExitClickNeverQuitsApp`（main） | 点关闭 → `OnQuit` 0 次、`quitting` 不置位 |
| `TestVideoMinimizeKeepsStateAndEngine`（main） | 最小化不是关闭：`VideoOpen` 仍真、引擎零调用、恢复后状态不变 |
| `TestVideoCloseFollowsLateEngineStart`（main） | 引擎晚一步出声时，跟随窗口把它对平；窗口期过后不再插手 |
| `TestVideoCloseSyncWiredToEngineHeartbeat`（main） | 跟随挂在 `OnProgress` 上，不起定时器 / goroutine |
| `TestNativeViewControls`（video） | 原生窗整帧：三颗顶栏键 + 控件条无关闭键 |

### 需真机确认

- 三平台点「退出视频播放」后**主窗还在**（这是本轮的核心修复，无头测试只
  能证明动作链走对了，不能证明窗口/进程层面的行为）。
- macOS 最小化后再点 Dock 图标恢复视频窗，画面与进度接续。
- Linux/Wayland（GNOME / Sway）：`gtk_window_iconify` 是否响应；不响应时
  窗口保持原样（已知限制）。
- Windows：`SW_MINIMIZE` 后任务栏点击恢复，视频解码不停。

### 没做的（本轮明确不做）

- **控件条复用**（与主窗播放栏共用一套控件）—— 下一轮 4b。
- 视频窗开着时主窗播放栏的「视频播放中」标签（见上面的结论，等 4b）。
- 视频窗的视觉重做（键位、间距、材质一律沿用上一轮）。

## 视频窗控件分工（微轮 4b，2026-11-14）

视频窗底部不再自绘另一套控件条：`playerbar_shared.go` 里的
`playerTransportItems` / `playerTimelineItems` / `playerSettingsItems` 是
**主窗播放栏与视频窗共用的一份代码**，靠 `PlayerBarBind` 区分控制谁。
主窗的绑定是 `appPlayerBind`（音频引擎 + `Act`），视频窗的绑定是
`videoPlayerBind`（`VideoPlayer` + 自己的时间轴）。

### 共享 / 独立 / 不放

| 项 | 归属 | 为什么 |
| --- | --- | --- |
| 音量、静音 | 共享（`PlayerSettings`） | 两个窗口是同一个应用的两种输出；静音就是音量 0，取消静音回到上次音量。任一侧改动都会通知另一侧的引擎。 |
| 倍速 | 共享 | 同一集内容在两边切换播放时不该变调；档位表只有一份（`speedOptions`，`VideoSpeeds` 指向它）。 |
| 音量均衡（EQ） | 共享（仅主窗有入口） | 共享布尔值本身不动，主窗照常读写并由主窗监听落到音频引擎；视频窗**没有这颗键、也没有面板项**——原生视频的 PCM 在系统媒体框架内部，点了也不生效（用户 2026-11 裁决，见下文「原生视频里的广告跳过 / 音量均衡」）。 |
| 广告跳过（SponsorBlock） | 共享（开关 + 状态 + 分段） | 开关、状态点（loading/ok/empty/error、段数、原因）都在 `PlayerSettings`；分段由主窗查询后 `Manager.SetSponsorSegments` 同步，视频窗进度条画标记并在开关打开时真的跳过。 |
| 播放 / 暂停 | **独立** | 视频窗那颗只控制视频播放器，主窗那颗只控制音频引擎；状态不互相镜像（一边暂停不改变另一边的按钮）。 |
| 进度 / 当前时间 / 总时长 / 缓冲 | **独立** | 两个引擎各有自己的时间轴；视频窗的缓冲只有 `Buffering()` 布尔，所以只画「正在缓冲」的呼吸描边，不假装有预读区间。 |
| 上一集 / 下一集 | 独立（视频窗置灰） | 主窗的「下一个视频」走播放列表；视频窗本轮没有换集能力（换集要回主窗解析下一集地址并重开窗口），所以这颗键在视频窗置灰，tooltip 写明「视频窗没有换集：回主窗用播放列表」。上一首在主窗本来只有快捷键，两边的控件条都没有上一集键。 |
| 收藏 / 喜欢 / 歌词 | 不放 | 主窗这些键跟随「正在播放的曲目」与主窗的详情栏；视频窗是临时播放窗口，没有自己的收藏/歌词面板，放进去只会产生第二套入口。 |
| 全屏 | 视频窗独有 | 主窗没有画面可全屏；这是窗口动作，不属于播放栏。 |
| 弹幕 / 最小化 / 退出视频播放 | 顶栏三颗（视频窗独有） | 用户明确要求顶栏只保留这三颗；控件条里不再有关闭键。 |

### 绑定目标与同步

- `PlayerSettings` 是共享的**同一份内存**：`main.openVideo` 把
  `&c.app.PlayerSettings` 经 `video.Options.Shared` 交给原生窗。
- 每个窗口注册一个 `OnChange` 监听：主窗的落到音频引擎 / 媒体中心 / KV /
  webview 回退；视频窗的落到自己的 `VideoPlayer`。`VideoChrome.Detach`
  在关窗时注销，避免闭包挂在设置对象上。
- 主窗改设置时调用 `Manager.Invalidate` 叫醒视频窗重画一帧（它可能正暂停、
  没有自己的动画帧）。

### 渐进收纳（320×200 起）

`videoChromeLayoutFor` 的阶梯：

1. `< 900` 收起内联音量滑块（滑块搬进与主窗同一个音量弹层，键始终在）；
2. `< 720` 收起总时长；
3. `< 560` 收起下一集 / 跳过广告（下一集在视频窗本来就没有目标；均衡键不在视频窗的控件集合里）；
4. `< 520` 进度条独占一行（两行布局）；
5. `< 400` 收起当前时间，只留进度条。

键的尺寸 / 间距 / 圆角 / 进度条粗细 / 字号全部对齐主窗播放栏（播放键 42、
下一集 32、设置键统一 34×32（2026-12-23 起音量/倍速/均衡/恰饭/全屏同宽）、
时间列 56、间距 8）。浅色面板上的
键底换成墨色淡底（白玻璃压在白 Panel 上看不见），深色面板直接复用播放栏的
玻璃值。

### 测试

- `TestPlayerBindTargetsPlayIndependently`：同一份控件条在两个绑定下，播放键
  只动各自的目标（桩断言）。
- `TestPlayerBindPlayStateNotMirrored`：主窗暂停不影响视频；视频恢复/暂停也不
  改主窗状态。
- `TestPlayerSettingsSharedTwoWay`：视频窗改音量/倍速/广告跳过 → 主窗状态
  跟着变；主窗改音量/倍速/广告跳过 → 视频播放器/共享状态跟着变。
- `TestVideoBarEqualsMainPlusFullscreenMinusEQ`：视频窗控件集合 == 主窗控件
  集合 + 全屏键 − 均衡键；`TestMainEQKeyStillWorks` 反证主窗均衡键仍可切换。
- `TestVideoChromeNarrowLayout` + `TestVideoChromeLayoutRules`：320/480/720/900
  四档的可见性、边界与两两不重叠；上一轮的自动隐藏、全屏状态机、单击/双击
  仲裁测试全部保留。

### 需真机确认

- 三平台上视频窗内联音量滑块（>=900）与音量弹层的手感；
- 视频窗广告跳过的实际落点（seek 的音频/画面是否干净）；
- 小窗 320×200 下弹层是否被合成器裁切；
- 浅色桌面上视频面板的对比度与深色画面下的文字可读性。

## 视频窗顶栏置顶键（微轮 5，2026-11-15）

顶栏最前面（最左）加了一颗「置顶」键。上一轮「顶栏只需要三颗」（弹幕 /
最小化 / 退出视频播放）是那一条的用户要求；本轮用户要求再加这颗并排在最前，
所以现在是从左到右四颗：**置顶 / 弹幕 / 最小化 / 退出视频播放**。

### 对齐主窗迷你模式的固定

迷你模式的固定是 `controller.togglePin` → `App.Pinned` →
`Win.SetAlwaysOnTop(Pinned)`（`main.go`），**默认 false**（`setMini(true)` 时
`a.Win.SetAlwaysOnTop(a.Pinned)` 就是 false），退出迷你模式强制复位、**不落盘**。
按钮是 `view.miniControl(...)`：30×30 键、`miniPinIcon(Pinned)`（未置顶是
icon-park 描边图钉 `iconPin`、置顶是实心变体 `iconPinFilled`）、激活态走
`titleBarButtonStyle`（--glass-bg-hover 底 + --studio-blue 图标 + 不透明度 1）。

视频窗这颗：

- **图标同一枚函数**：`miniPinIcon(v.Pinned)`，不另画；键尺寸同为 30×30
  （`VideoChromeKey`）。字形按顶栏这一行的 15px 画（迷你窗那颗 16px —— 四颗
  键同一行，单独抬 1px 会凸出来）。
- **激活态**：复用顶栏键的 `playerBarTitleKey(..., active)`（浅色 蓝图标 +
  蓝 .14 底、深色走 `titleBarButtonStyle`），并把 `Pinned` 作为
  `RoleToggleButton + Checked` 交给读屏（原版置顶键是 `aria-pressed`）。
- **tooltip / 名字**随状态切：「置顶」↔「取消置顶」。
- **默认值与迷你模式一致**：false。落盘用**新键** `videoPinned`（只认字面量
  `"true"`），`prefs.go` 的 `prefVideoPinned` 读回、`controller.setVideoPinned`
  写入。**各记各的**：迷你模式的固定退出迷你模式就复位（主窗正常尺寸不该
  常驻置顶）、本身也不落盘；视频窗是独立窗口，置顶要跟用户走（下次开视频仍
  置顶）。所以不复用 `App.Pinned`，也不给迷你模式新增落盘。
- webview 回退路径不接（那个窗口没有自绘顶栏，也就没有改动它的入口，不把
  一个退不回来的置顶强塞给用户）。

### 全屏关系（结论）

置顶与全屏是两条**独立**的窗口属性：进全屏**保留**置顶（不取消），退出全屏
**恢复**同一个置顶状态；并且每次全屏状态真的变化后都**重新下发**一次
`SetAlwaysOnTop`（`VideoChrome.View` 用 `pinFull` 记住上次下发时的全屏值）。
理由：Windows 的全屏会重设窗口 style、macOS 的独立全屏 Space 会重建层级、
GTK 的 keep-above hint 在 window-state-event 之后可能被清掉 —— 只靠进全屏前
那一次调用，退出全屏后不一定还是置顶。macOS 全屏 Space 里置顶本身没有可见
作用，这是系统的语义，不是丢失状态。

**兜底**：`SetAlwaysOnTop` 各平台都只是尽力（Linux/Wayland 合成器可能直接
忽略 keep-above，框架只记住「请求过的状态」），没有返回值可判。置顶失败
**不影响**播放与其它键：这颗键翻的是一个窗口属性，画面、声音、进度、控件条
都不依赖它，也没有任何状态机以 `IsAlwaysOnTop` 为闸；键的按压态跟随用户的
请求（不是窗口的回报），所以「点了没置顶」不会把界面置于自相矛盾的状态。

### 测试

- `TestVideoPinKeyTogglesWindow`（view）：点一下 `SetAlwaysOnTop(true)`、再点
  一下 false（桩逐次记录），状态 / 名字 / `Checked` 同步切换。
- `TestVideoPinStateIsVisible`（view）：两态在同一个键矩形里有足量像素差异；
  置顶态是实心图钉（封闭空洞 0），把 `miniPinIcon` 换成描边图钉后空洞出现
  —— 反证渲染链用的是迷你窗那枚图标。
- `TestVideoPinKeyMatchesMini`（view）：键矩形与迷你窗固定键同为 30×30。
- `TestVideoTitleBarKeyOrder`（view）：置顶是第一颗、四颗从左到右顺序固定，
  且这一行**只有**这四颗键。
- `TestVideoPinSurvivesFullScreen`（view）：置顶状态在进出全屏后保留，并在
  全屏状态变化后重新下发；非置顶时任何一次下发都是 false。
- `TestVideoPinRejectionKeepsPlayback`（view）：窗口忽略置顶时播放、弹幕、
  暂停、最小化照常。
- `TestNativeViewPinWiring`（video）：外壳状态 ↔ `nativeWindow.pinned` 同源，
  点击一路回到 `Manager.OnPinToggle`。
- `TestVideoPinnedPrefsRoundTrip` / `TestVideoPinnedDefaultMatchesMiniPin`
  （main）：`videoPinned` 落盘并能读回、默认 false 与迷你模式一致、只有
  `"true"` 算开。

### 需真机确认

- 三平台上置顶的实际效果与层级（尤其另一个进程的独占全屏）；
- Linux/Wayland（Sway/Hyprland/GNOME）下 keep-above 是否被合成器接受；
- macOS 全屏 Space 进出后浮窗等级是否如预期（代码里已补一次重下发）；
- 深色画面 + 深色主题下这颗键的激活态是否够明显。

## 原生视频里的广告跳过 / 音量均衡（微轮 6，2026-11-15）

两个问题各一个结论、一条依据链：

- **广告跳过：生效**（接入本来就在，缺的是断言）。
- **音量均衡：不生效**，视频窗不提供入口（用户 2026-11 裁决：控件条与设置面板里都删掉，主窗保留）。

### 广告跳过：生效

分段来源与主窗完全是同一条链：

1. `internal/bilibili.FetchSponsorSegments`（SponsorBlock 镜像 `bsbsb.top`
   的 `GET /api/skipSegments?videoID=BV..&cid=..`，社区标记的时间段，不是 B 站
   自有接口）→ `controller.sponsor` → `toViewSegments`；
2. 开窗时进 `video.Options.SponsorSegments`，之后查询完成走
   `Manager.SetSponsorSegments` → `nativeWindow.segments` → 每帧写进
   `VideoChrome.SponsorSegments`（`internal/video/native.go` 的 `view`）。

跳过判据只写在一处：`view.VideoChrome.skipSponsor`（`videochrome.go`），与主窗
`controller.maybeSkipSponsor` 同值 —— 提前 0.25s、落点 `end+0.05s`、时长容差
2s、只在播放中判；视频窗多一个 1s 时间闩（没有主窗那张 `skipped` 表）。

「有没有真的对 `ui/video` 播放器发起 seek」：`VideoChrome.Pl` 在原生窗里是
`uiPlayer{*ui.VideoPlayer}`（`native.go` 的 `playerAPI` 适配），
`skipSponsor → seekTo → Pl.Seek` → `ui.VideoPlayer.Seek` → `videoEngine.seek`
→ `media.Engine.Seek`，即系统媒体引擎的 seek（音频与画面一起）。系统框架每来
一帧会 `SetWake` 唤醒窗口重建视图，所以判据按帧跑，不是靠轮询。

此前这条链路一个断言都没有（主窗路径有 `TestSponsor*` 四条）。本轮补的断言：

- `internal/video/sponsor_test.go`：原生窗到点 `Seek(45.05s)`；开关关闭不 seek；
  提前量 0.25s 的边界；时长偏差 >2s 丢弃；暂停不跳；`SetSponsorSegments`
  后补的分段照样跳。
- `internal/view/videoeq_test.go`：视频窗外壳路径到点 seek、关闭不 seek、
  seek 不连发。
- `main_test.go`：主窗路径开关关闭时不 seek、不标记（`TestSponsorOffNoSeek`）。

### 音量均衡：不生效（PCM 不在进程里）

1. 均衡器的实现层：`internal/media/eq.go` 的 `Compressor`（逐样本复刻 Web
   Audio 的 `DynamicsCompressorNode`），挂在 `internal/media/player.go` 的
   `pipeline.finish`：「oto 解码 → 变速/WSOLA → 重采样 → 均衡 → s16le →
   声卡」。它拿到的输入是**本仓库自己解码出来的 PCM**。
2. `ui/video` 的导出面（v0.9.0）：`Open/OpenURL/OpenData` 与
   `ui.VideoPlayer` 的 `Play/Pause/Playing/Ended/Ready/Buffering/Err/
   Duration/Position/Seek/SetRate/SetVolume/SetMuted/Close`。**没有**任何音频
   数据、输出设备或滤波器钩子。`videoEngine.SetVolume` 只是把增益交给系统
   播放器（GStreamer `volume` 属性 / MF `engineSetVolume` / `AVPlayer
   setVolume:`），拿不到采样。
3. 因此原生视频的 PCM 在 AVFoundation / Media Foundation / GStreamer 内部就
   送去声卡了，进程拿不到那路数据 —— 不是「没接上」，是**没有可接的钩子**。
   调 `set.SetEQ` 只会改主窗音频引擎，对视频声音零影响。

**UI 呈现（微轮 7 起：直接删掉，不留死入口）**：

上一版的做法是「保留但置灰 + 不适用说明」。用户 2026-11 裁决：「先不动吧，
视频窗口去掉 音量均衡 按钮。」—— 一个永远不生效的入口，即使置灰也仍然是
死入口，所以这一轮：

- 控件条：视频窗**没有**均衡键（不是 `Disabled`，是不画）。绑定层用共享的
  `PlayerBarBind.ShowEQ` 可选开关：主窗传 `true`，视频窗不传（false），
  没有给视频窗复制第二套控件代码。视频窗控件集合 == 主窗控件集合 + 全屏键
  − 均衡键。
- 设置面板：播放组**没有**「音量均衡」项（连「不适用」行与说明一起删掉），
  剩下的倍速 / 广告跳过保持原样。
- 共享的 `PlayerSettings.EQ` 与主窗的均衡键**一律不动**：主窗照常切换、
  落盘、下发音频引擎；音量 / 倍速的双向同步链路不受影响。

### 上游需要什么能力才能支持

`ui/video` 至少要给其中一种（当前都没有）：

1. **音频输出钩子**：如 `VideoPlayer.SetAudioTap(func(pcm []float32, ch, rate int))`
   （GStreamer `appsink` / MF 的音视频取样 / AVPlayerItem 的音频输出），本仓库
   在那路 PCM 上跑 `media.Compressor` 再自己输出；或
2. **引擎内滤波器**：如 `SetAudioFilter(...)`，把均衡下放给框架的音频链；或
3. **音频轨交给应用**（视频只出画面），代价是打破框架内建的音画同步。

在那之前，注释与文档都不要把「视频窗共享 EQ」写成「生效」：
`PlayerSettings.EQ` 是**主窗音频链路**的设置，视频窗只是共享同一个值。

### 测试口径

`Loud|Eq` 一组断言主窗链路不变：`internal/media` 的 `TestCompressor*` /
`TestPipelineEQSwitchLatency`；视频窗那侧断言「禁用 / 不 Checked / 点击不改
共享值」（`TestVideoEQKeyUnavailable`、`TestVideoSettingsSharedPlayback`、
`TestPlayerBindTargetsSharedSettings`）。倍速与广告跳过的双向同步保持原样。

## mygo v0.9.0 → v0.9.1（微轮 7，2026-11-15）

依赖：`app/go.mod` 的 `github.com/egoist/mygo` v0.9.0 → **v0.9.1**
（commit `13a0b3e`，2026-11-15）。`go mod tidy` 只在这一条命令上临时带代理，
其余全部 `GOPROXY=off`。release 说「Go API 无破坏性变更」——自己
`go build ./...` 验证过：编译、vet 全绿，**新增面**（不涉及既有签名）有三项：

- `WindowOptions.IgnoreMouseEvents bool`（创建时声明整窗穿透）；
- `Window.IgnoresMouseEvents() bool`（读回穿透状态）；
- `Window.CornerRadius() float64`（窗口圆角半径，本轮不用）。

### 三条结论表（五条变更逐条）

| 变更 | 结论 | 一句依据 |
| --- | --- | --- |
| #1864 Linux/Wayland 无边框置顶窗压住其它窗 | **采用** | 本仓库从来没有自写 keep-above / layer-shell（置顶只有 `Window.SetAlwaysOnTop` 一条，本轮补源码级断言）；Wayland 下置顶现在由框架保证（创建时带 `AlwaysOnTop+SkipTaskbar+Frameless` 的窗直接是 overlay 层 surface），本仓库不再手写、也不需要手写。 |
| #1758 创建时声明穿透 + 读回是否生效 | **采用（简化了两处）** | 字幕窗创建时就带 `IgnoreMouseEvents`（关掉 `ShowInactive` → 第一次下发区域之间的点击空档）；下发区域后读回 `IgnoresMouseEvents()`，仍是 true 就当后端没吃下区域、当场退回旧 API。 |
| #1754 Windows 按路径打开文件（非 ASCII 路径） | **不采用（无路径场景）** | 我们给播放器的永远是本地代理的 **http URL**（`proxy.AudioURL`，上游地址经 `url.QueryEscape` 全 ASCII，代理解开后与上游一字不差），从不走文件路径 / `file://`；新测试钉住了这一点。 |
| #1832/#1743 macOS 首帧唤醒、不在主线程读 asset tracks | **不采用（无需改代码，已确认）** | 起播失败判据是事件式的 `pl.Err() != nil`，没有任何「等 N 帧 / N 秒还没画面」的计时器；`openPlayer` 的 10s 超时套在「建播放器」这一步（0.9.1 之后这一步**更短**）；闩锁一次性。新测试跑 240 帧「还没就绪」不判失败、真报错只回退一次。 |
| #499 音频免分配 / 少唤醒 + #1688 `ReadSound` 边界 | **不采用（无影响）** | 改动全在 mygo 的 `audio` 包（web 页面的 `<audio>` 那条链路），本仓库不 import 它；主窗声音走自己的 oto 管线（`internal/media`），EQ / 倍速 / 增益一条都没动。 |

### 改了什么

- `lyrics_clickthrough.go`：`lyricsRegionTarget` 多一个 `IgnoresMouseEvents()`
  （读回）；`lyricsApplyClickThrough` 变成「下发区域 → 关整窗穿透 → **读回** →
  没接住就重走回退路径」。回退路径（`SetIgnoreMouseEvents` + 指针轮询）原样保留。
- `lyrics.go`：字幕窗的 `WindowOptions` 加 `IgnoreMouseEvents:
  lyricsIgnoreMouse(a.LyricsClickThrough, false)`（与开关同源，不是常量）。
- `internal/view/videochrome.go`：`applyPin` 的注释改成「Wayland 置顶由框架保证，
  本仓库不再手写」，并写清视频窗**刻意不**进 overlay 形态的理由。
- `internal/video/native.go`：建窗处注释写明为什么不在这里声明
  `AlwaysOnTop / SkipTaskbar`。
- 测试：`lyrics_clickthrough_test.go` 补「读回不一致就回退」「创建时声明穿透」
  「仓库里没有手写平台抬窗符号」三条；`internal/video` 补「给播放器的是全 ASCII
  的代理 URL」「首帧快慢不影响失败判定 + 闩锁一次」两条。

### 为什么视频窗不进 Wayland overlay（明知能更稳）

overlay 只看**创建时**的窗口选项，而且一旦成了 layer surface 就永远在上：框架里
`SetAlwaysOnTop` 对 overlay 是空操作（`gtk-layer-shell` 没有「退出图层」的回头路）。
视频窗的置顶是运行时可切的（顶栏图钉，落盘 `videoPinned`），把它声明成 overlay
等于在 Wayland 上把「取消置顶」变成不可用 —— 比「置顶尽力而为（合成器可能忽略
keep-above）」更糟。它也要留在任务栏里（overlay 的判据之一是 `SkipTaskbar`）。
桌面字幕窗是 `Panel`（框架自己建的 layer surface），本来就吃到框架保证。

### 测试口径

- 置顶：`go test ./internal/view -run 'Pin|Chrome'` 全绿（改的是注释，行为不变）；
  新增 `TestNoHandwrittenWindowRaiseFallback`（app 包，go/scanner 跳过注释扫源码：
  不许出现 `gtk_window_set_keep_above` / `gtk_layer_*` / `HWND_TOPMOST` /
  `setLevel:` 这类自写抬窗符号）。
- 字幕穿透：`TestLyricsApplyClickThroughReadsBackRegion`（读回 false → 区域路径；
  读回 true → 收回区域 + 整窗穿透；读回 true + 齿轮热区 → 回退后仍能点齿轮）、
  `TestLyricsClickThroughDeclaredAtCreation`（源码级：选项由开关算出来）；
  原有区域 / 回退 / 尺寸重算一组照旧全绿。
- 视频：起播失败判定、询问式回退、广告跳过 seek、关闭语义、接力状态全绿
  （`internal/video` 全套）。
- 音频：主窗播放 / EQ / 倍速全绿（`internal/media` + app 的 `Loud|Eq|Player` 一组）；
  与 v0.9.0 相比**无行为差异**（mygo 的 audio 包没进本仓库的构建图）。

### 需真机确认

- Linux/Wayland（Sway/Hyprland/KDE）：字幕窗（Panel，layer surface）的置顶与
  输入区域仍然正常；GNOME（没有 layer-shell）下穿透退回整窗那条路。
- Windows / macOS：字幕窗在创建那一刻不再截获一次点击（穿透开着时）。
- macOS：首帧更快之后，原生窗起播到画面出现这一段观感（黑底 → 首帧）没变差。
- 三平台中文标题的视频：`Src` 仍是 `127.0.0.1` 代理 URL，不涉及按路径打开。

### 门槛（本机实跑，2026-11-15）

- `GOPROXY=off go build ./...` + `go vet ./...`：**通过**。
- `go test ./internal/video ./internal/view -run 'Video|Native|Chrome|Pin|Sponsor|Eq|Lyrics|ClickThrough|Fallback'`：**通过**
  （video 4.96s、view 54.5s）。
- `go test -count=1 -timeout=60m ./...`：**全绿**（app 1.0s、media 27.8s、
  view 1544.6s、其余各包 ok）。
- 六平台 `go build ./...`（linux/arm64 / amd64、darwin/amd64 / arm64、
  windows/amd64 / arm64）：**全部通过**；另用 CI 的 `-tags=nethttpomithttp2`
  + `CGO_ENABLED=0` 复核同样六个目标，也全过。

## mygo v0.9.1 → v0.9.2（微轮 8，2026-11-16）

依赖：`app/go.mod` 的 `github.com/egoist/mygo` v0.9.1 → **v0.9.2**
（commit `25ce62f4`，2026-11-16）。`go mod tidy` 只在这一条命令上临时带代理
（`GOPROXY=https://goproxy.cn,direct`，proxy.golang.org 本机不通），其余全部
`GOPROXY=off`。release 说「Go API 无破坏性变更」——自己 `go build ./...` +
`go vet ./...` 复核过，编译零改动；`ui/api_gen.go` 的既有签名一处没动，只多出
新增面（见下）。

### 逐条结论表（23 个 commit，按「能不能用上」归类）

| 变更 | 结论 | 一句依据 |
| --- | --- | --- |
| #1909 单实例锁持有到进程退出 | **采用（写进约定 + 源码断言）** | 我们只有一条重启路径 `mygo.App.Relaunch()`（`prefs.go` 的 `updateReadyModal`），本来就吃这条；但语义变了：以前锁在 OnQuit 就放，现在跟到进程退出，自己拼启动会撞上仍持锁的旧进程。新增 `single_instance_test.go`（go/parser 读 AST）钉住「prefs/update_*/main 里不许出现 `os.StartProcess` / `exec.Command` / `syscall.Exec`，且必须还有一条 `mygo.App.Relaunch`」。 |
| #1904 `ListState.MoveAnimation` 行滑动 | **采用（播放列表）** | 播放列表的 `ListState.Key` 早就是记录 ID（拖拽排序要它稳定），正好是这条的硬前提。删一条 / 拖一条换位置后其余行滑到新位置，不再是硬跳。动画令牌 `playlistRowMoveAnim` = 200ms 曲线（不用弹簧：连续删两条会攒速度、越滑越远）。滚动与系统「减少动态效果」由框架自己降级成瞬移，这里不判。 |
| #1924 Now Playing 列出每位艺术家 + MPRIS 可抬窗 | **部分采用（抬窗）** | 艺术家：我们用**自己的** `internal/mediactl`（MPRIS / SMTC / MPNowPlayingInfoCenter 全自己实现），不 import `mygo.NowPlaying`，`Artists` 字段无从用起 —— 我们本来就是一个 UP 主一个 `Artist`，无「多艺术家」场景。抬窗：MPRIS 的 `CanRaise` 以前**恒 false**（rootIface.Raise 是空实现），GNOME 的媒体卡片因此不显示跳转键；本轮补 `Callbacks.Raise` → `CanRaise` 与回调同源，接到 `c.showWindow()`（与托盘「显示主窗口」同一条路，先把后台标记关掉再 Show）。 |
| #1793 半透明 web view 的页面跟着元素淡出 | **不采用（本仓库没有 web view）** | 原生版没有 `ui.WebView`（视频走 `ui/video` 原生窗，不是 HTML `<video>`）。 |
| #1781 页面用 AbortSignal 取消绑定调用 | **不采用（没有前端桥）** | 同上：没有 `frontendDist` 页面在跑绑定调用（`bindings` 只在旧 WebView 版存在，原生版不加载）。 |
| #1884/#1907 多点触控 `Element.Touches` + `Tester.TouchDown` | **不采用（无手势需求）** | 本应用没有白板 / 多指手势；单指点击与滚动仍走框架默认的指针事件。将来要做「双指调音量」再回来看。 |
| #1889 `PopoverMenu` 接 `PopoverMenuOptions` | **不采用（无右键菜单）** | 仓库里没有 `PopoverMenu` / `ContextMenu` 的调用点（唯一的 `ui.Menu` 是 `home.go` 的 `ContextMenu`，用的是框架默认主题样式，本来就与 ⋯ 菜单一致）。 |
| #741/#1913 macOS 菜单 `KeepOpen` + 彩色角标 | **不采用（macOS 菜单栏无此场景）** | 我们的菜单（`menu.go` / `tray.go`）没有「连续点几项不关闭」的交互，也没有延迟角标。 |
| #1882 macOS 托盘标题等宽 | **不采用（托盘无文字标题）** | `TrayOptions` 只有 ID/Icon/ToolTip，没有 Title。 |
| #1883 macOS 视频每帧精确时长 | **不采用（影响在框架内）** | 修在 mygo 的 `plugins/render`（macOS 视频 sink）里，本仓库不 import 该插件；`ui/video` 的对外 API 没变，帧率正确的收益自动吃到。 |
| #1896/#1897 Windows 退出前销毁窗口 | **采用（无需改代码）** | 我们在 `quit()` 里自己先 Close 视频窗 / 字幕窗再 `mygo.App.Quit`，框架这层是兜底；输入法（豆包等）钉住进程导致 exe 换不掉的老问题从此由框架兜住。 |
| #1908 `mygo dev` 只同步变化的资源 | **采用（开发体验）** | 只用 `mygo dev` 时的行为，不影响产物。 |
| #1890/#1891/#1892 Linux 原生菜单 / 快捷键对话框 / `Shell.*` 打开的应用到前台 | **采用（无需改代码）** | 我们调 `Shell.OpenExternal`（`main.go` 的「在浏览器打开」）在 GNOME 下现在会真的到前台；菜单与快捷键对话框同理由框架修好。 |
| #1898 macOS 公证打两次包 | **不采用（发布流程差异）** | `mygo.json` 没有 `macos.notarize`（我们走 CI 的 `release-mygo.yml` + 自己的签名流程），本轮不变。 |
| #1914 自定义 scheme 的跨源 iframe | **不采用（无 iframe）** | 没有 WebView。 |

### 改了什么

- `app/go.mod` / `app/go.sum`：v0.9.1 → v0.9.2（tidy 只动这两行 mygo 记录）。
- `app/internal/mediactl/mediactl.go`：`Callbacks` 加 `Raise func()`。
- `app/internal/mediactl/mpris_linux.go`：`CanRaise` 改成 `canRaise(cb)`（与回调
  同源，没有回调必须 false），`rootIface.Raise` 真的转给回调。
- `app/mediacenter.go`：`Raise` 接到 `c.showWindow()`（界面线程）。
- `app/tray.go`：`showWindow` 的注释扩到「托盘 + MPRIS Raise 共用」，日志挪到
  两个调用点（`trayAction` 已打一条，媒体中心那条自带）。
- `app/internal/view/playlist.go`：`playlistBody` 设 `st.MoveAnimation =
  &playlistRowMoveAnim`（200ms 曲线，声明成 var 便于测试反证）。
- `app/main.go` / `app/prefs.go`：单实例锁与 `Relaunch` 的注释写清 0.9.2 的新语义。
- 测试：
  - `app/single_instance_test.go`（新）：go/parser 扫 AST —— 更新/启动路径不许
    自拼启动、必须走 `mygo.App.Relaunch`（注释里提到那些名字不算）。
  - `app/internal/mediactl/mpris_test.go`：`TestCanRaise`（同源）、
    `TestRootRaiseCallsCallback`（真的调回调 + 无回调不 panic）。
  - `app/internal/view/playlist_test.go`：`TestPlaylistRowMoveAnimationTokens`
    （200ms 曲线、不是弹簧）、`TestPlaylistRowMoveGlides`（无头实测：删除当帧行
    仍在旧位置，300ms 后落在被删那一行的位置）。
- `AGENT.md`：依赖版本、单实例锁语义、`MoveAnimation` 两条约定。

### 踩到的坑（测试侧）

`ListState.MoveAnimation` 只在「这一帧布局」里认得出「行变了」。`tt.Frame()`
会 settle（连跑到不再请求帧），所以「删掉一行 → `tt.Frame()` → 采样」读到的是
**动画走完**的位置，断言会假红。正确写法是 `tt.Frame()`（记下删除当帧）后
`tt.Advance(300ms)` 再采样；反证时把 `MoveAnimation` 摘掉，第一帧就跳到新位置。

### 测试口径

- `GOPROXY=off go build ./...` + `go vet ./...`：**通过**。
- focused：`go test ./internal/mediactl`（全绿）、`./internal/view -run
  'TestPlaylist'`（140.5s 全绿）、`go test . -run 'TestRelaunch|TestStartup'`
  （通过）。
- 门槛见 `.pending-bugs.md` 同名一节（全量 `go test ./...` 与六平台编译）。

### 需真机确认

- Linux（GNOME / KDE）：媒体控制卡片上的「打开播放器」键出现了，点了能把主窗
  从托盘 / 最小化调回前台（`CanRaise` 从 false 变 true 是这条的前提）。
- 更新装好后点「立即重启」：新版本起得来、旧进程不留残影（0.9.2 的锁语义是
  这条的保证）；Windows 上顺带确认输入法没把进程钉住。
- 播放列表删一条 / 拖一条换位置：其余行滑上来而不是跳；系统开了「减少动态效果」
  时应是瞬移。

## issue #42：起播 / 缓冲的真实反馈（2026-11-17）

用户要的是「播放键上能看出到底在等什么」；反馈之外，本轮只改了**音轨起点选择**
（见下），`internal/media` 的 Range / fMP4 sidx / WSOLA / EQ / 重采样 /
200ms ready 队列与所有调参都**没动**。

### 状态怎么分

- `App.Buffering` 仍是**起播初始化**（取地址、建流水线）的唯一闸门。`c.seek`
  只在 `Buffering && !VideoOpen` 时排队：初始化期间记 PendingSeek，初始化完成
  补一次；视频窗占着输出时 seek 归视频。**不能**拿它表示播放中的欠载，否则
  正常缓冲期间用户一拖进度条就会被永久排住。
- 新增 `App.Waiting`：播放中的等待。`media.pipeline` 增加只读原子 `waiting`：
  创建流水线、`seek` 清空就绪队列、`Read` 等满 `readWait` 仍没有数据时为真；
  `take` 取到**任意** PCM 字节（全零的安静段也算）即为假。`media.Player.Buffering()`
  = oto `IsPlaying()` && 当前流水线 waiting，暂停/播完/出错恒 false。它只拿
  `p.mu` 读指针 + 原子位，不碰 `procMu`/`outMu`，界面线程不会被网络读卡住。
  流水线另有原子 `terminal`（EOF / error / close 置真，seek 复位）：
  `waitingForData` 是**只读谓词**，先看 `stopped()` 与 `terminal`，但**不回写**
  waiting —— 并发 seek 可能刚在 `p.mu` 里复位 terminal 并置上 waiting，界面
  观察不能把这个新信号清掉。seek 的复位与 `take` 的清位都在 `p.mu` 临界区内，
  顺序不会反转。
- `main.wirePlayer` 的 500ms 心跳把 `Player.Buffering()` 写进 `App.Waiting`；
  起播收尾、暂停、恢复、seek 完成、切歌、出错、播完都显式复位。起播收尾的
  闭包里补了**第二次 stale 复核**（`finishPlaybackInit`）：旧请求的成功/失败
  不能把新请求刚置上的 Buffering/Waiting 清掉。

### 音轨选择（issue #42 后续证据）

- 复现样本：BV1BFsA6TERt（v3.1.19，aid 117624373577490 / cid 43646192976，
  duration 5252s）。合流 html5 MP4 179,509,885B，moov 在 offset 32、
  6,546,892B；旧路径先由 `newFMP4Stream` 读完整 moov，再退回 go-m4a 重读一次，
  首块 PCM 前读约 26MB。DASH 最高 AAC-LC audio 30280 是 54,383,143B
  （ftyp 32 / moov 805 / sidx 12616 / 首个 moof 964 + mdat 57087，首分片
  止于 71504）。
- `startCurrent` 现在先 `GetDashAudioByCid`（沿用既有 AAC-LC 挑轨与 sidx
  流水线）；没有可用 URL 或首次 Play 失败才回退一次 `GetUrlByCid`。同一个
  URL 不重播，stale / `ErrSuperseded` 在每次查找和 Play 前后立即退出。两条
  都空只报本地空地址哨兵（沿用旧的「暂时无法播放」warning），有实际 Play
  错误则报最后一条。合流报 HE-AAC 时不再重复查 DASH（DASH 已经先试过），
  直接走既有 `audioErrorMessage`。视频窗源选择仍是合流 `GetUrlByCid`。
- 实测探针（临时、已删）：DASH 首块 PCM 0.26s / 3 次 Range（第 3 次为预取）/ 131KB；合流
  首块 PCM 9.72s / 203 次 Range / 26.3MB。数字受网络影响，只证明量级与重复
  读，不当作固定延迟。

### 视觉

- `App.playerBusy` 先看 `VideoOpen`（输出归属），再看音频 `Buffering` /
  `Waiting`：视频占着声音时，后台残留的音频初始化不能把播放键卡在「加载中」。
- 播放键忙态是共享 `view.PlayerBusy`：主窗/迷你窗/原生视频窗都只换**这一颗
  42px（mini 28px）键里的图标与 tooltip**，不铺遮罩、不加行、不伪造百分比。
  图标复用原版 `ringSpinner`（细环 + 顶弧，42px 键 18/2、mini 16/2）；文案
  「加载中…」/「缓冲中 · 点击暂停」，同时置 accessibility busy。普通播放/暂停
  文案与图标在忙态结束后立即恢复。
- 视频窗直接读播放器：`Playing` 且 `Buffering()` → 缓冲中；`Playing` 且还没
  `Ready()` → 加载中；暂停/片尾不忙。`view.VideoPlayer` 没有 Err：原生错误
  由 `internal/video` 的 `onFailed` 走失败/回退路径，忙态不负责检测错误。
  缓冲/未就绪时控件条不自动隐藏。
  旧的全轨道呼吸描边 `videoBufferingPulse` 删除（不再有「圆环 + 呼吸」双提示）。
- 视频窗 `View` 先问 `Context.WindowHidden`；隐藏时**仍构建 Content**（生产
  路径是 `ui.Video`，框架要靠它每帧 `advance` 去轮询 State、更新
  Ready/Buffering，并保留框架自己的媒体推进 / hold（遮挡暂停）处理）。这只
  保证框架的处理照常发生，**不**承诺隐藏后 muted 视频会继续播（框架会故意
  hold 被遮挡的 muted 视频）。隐藏分支只跳过控件条 / 忙态圆环 / 弹幕 / 点击层。
  忙态圆环的 Loop 不会驱动隐藏窗口重画；视频引擎自己的帧请求保留。
  ReduceMotion 沿用既有 spinner 策略（Loop 是「还在忙」的指示，照常转）。

### 接线

- `video.State` 新增 `Buffering bool`：原生路径来自 `ui.VideoPlayer.Buffering()`；
  webview 回退路径只回传 `readyState`，保持 false，`Ready` 语义不变（原生
  0/1、webview 0..4 不能混用）。主窗在视频占用声音期间用 `OnState` 回传的
  `Playing` / `Buffering` / `Ready` 落到 `App.Playing` / `App.VideoBusy`；关窗、
  静默切歌、开窗失败、取消回退都清掉。音频引擎的 500ms 心跳在 `VideoOpen`
  时本来就早退，不会覆盖视频状态。
- 起播初始化期间播放键直接忽略（`togglePlay` 的 `App.Buffering` 守卫）：新
  流水线还没装上时 `Resume()` 只会去恢复旧/空 oto player。起播收尾在**界面
  线程**读当前的 Speed / EQ / Volume 再下发（`applyCurrentPlaybackSettings`），
  不再用起播开始时抓的快照覆盖加载中做的改动；音量复用 `c.applyVolume`，
  静音时统一折成 0。启动时 `loadPrefs` 只把音量下发到引擎，所以在
  `startCurrent` 派生后台工作**之前**也先用同一个函数把保存的 Speed/EQ/Volume
  补进 Player，第一声起播就是保存的设置（UI 字段只在界面线程读）。
- 原生 `report` 的位置 / 时长仍按 1s 心跳节流；暂停 / Buffering / Ready 一变
  就立刻回传（比较上一次快照），主窗播放键不用再等 1s。错误不走 `onState`：
  先交给 `onFailed` 的失败/回退路径。

### 测试与证据

- `internal/media/pipeline_test.go`：欠载→signal、取到数据→clear、全零 PCM 是
  数据、EOF/error/close/stopped 不忙且观察 terminal 不清 waiting（复位后
  waiting 重新可见）、seek 清队列后 waiting、零长度 Read、拿住
  `procMu`/`outMu` 读等待位不阻塞、`bufferingNow` 的暂停/无流水线闸门。
- `busy_test.go`（app）：初始化期间点播放不 Resume 旧引擎、初始化 vs 运行中
  等待的 seek 行为、视频占输出时的 seek 判据、stale 收尾保护、视频→主窗忙态
  回传、关窗复位、起播收尾用当前 Speed/EQ/Volume、静音时记住的非零音量仍下发 0。
- `audio_start_test.go`（app）：DASH 成功不取合流、DASH 缺失/失败回退一次、
  两条都失败保留最后错误、stale / `ErrSuperseded` 不查找/不播放回退、同一
  URL 不重播、两条都空用本地哨兵；`main_test.go` 的接线反证改为 DASH 优先
  + 合流回退。
- `internal/video`：原生 `State.Buffering` 回传；webview `Report` 保持
  `Buffering=false`、`Ready` 原值；状态位变化即时回传、未变化仍按 1s 节流。
- `internal/view/issue42_busy_test.go`：主窗/迷你窗加载与缓冲文案、accessibility
  busy、播放键几何不变、缓冲中仍可暂停、设置键不变、视频输出优先于音频初始化；
  视频窗加载/缓冲/暂停/片尾判据、忙态保持控件条、隐藏时 Content 仍构建但
  不画忙态控件、ReduceMotion 沿用 spinner 策略。
- `internal/view/view_test.go`：唱片在 Waiting / VideoBusy 时停转。
- 人工对照图（env 开关，默认跳过）：
  `BILI_ISSUE42_SHOTS=/tmp/bili-fm-issue42-shots go test ./internal/view -run TestIssue42BusyShots`
  导出 800×600 主窗、400×155 迷你窗、320×200 原生视频窗的
  normal/loading/buffering × light/dark 对照图（18 张，父级核对了主窗浅色
  loading、mini 深色 loading、视频窗深色 buffering）。

### 独立复验（父级）

- 最新音轨选择补丁后 `go vet ./...` 通过；`go test . ./internal/bilibili
  ./internal/media ./internal/video -count=1` 通过。
- 完整 `./check.sh`（/tmp/bili-fm-issue42-check.log）：vet 通过、view 之外
  全部包通过；view 单进程到 30m 超时（`TestUpFollowButtonDisabledWhilePending`，
  无断言失败）；六平台 linux/windows/darwin × amd64/arm64 用 `CGO_ENABLED=0
  -tags=nethttpomithttp2` 全部编译通过。脚本整体 exit 1 只来自 view 超时。
- view 套件共 945 项顶层测试（超时前已跑 820 项，包内无 `t.Parallel`）；
  剩余 125 项（含被中断的那条）按 60/60/5 分 3 批独立重跑全过
  （/tmp/bili-fm-issue42-view-batch-{1,2,3}.jsonl，含子测试的通过计数
  66/78/5）：**view 单进程 30m 超时，剩余 125 项分 3 批全过，已补齐覆盖**，
  不算作常规门禁全绿。
- `go test -race ./internal/media -count=1 -timeout=5m` 通过（249.653s，同一份
  media 代码；Range/fMP4/WSOLA/EQ 源码模块未改，waiting 只在 player.go，
  音轨顺序改动在 app/audio_start.go）。
- 未启动真实 GUI / 音频设备。

### 已知限制

- 本轮解决的是**已知大 moov 的起播浪费**：优先 DASH 音轨，合流只在 DASH
  不可用/失败时回退。绝对网络耗时仍取决于 CDN；探针是同一台机器上的一次
  实测，含 HTTP 取流、解复用与解码，**不是 UI 完整起播延迟**，只证明大 moov
  的重复读与量级，不声称对所有视频固定提速。流式 Range 预取、块大小、
  WSOLA/EQ/seek 与调参均未改。
- webview 回退路径页面只回传 `readyState`，运行中 `readyState 1/2` 不会让
  主窗播放栏转圈（初始 `0` 与原生 `Ready=0` 一样显示加载中）。原生视频窗
  自身是完整覆盖的。
- 视频窗 `OnState` 的位置 / 时长仍约每秒一次；忙态状态位已改为变化即报。
  原生视频窗自己的控件条每帧直读播放器。

## issue #42 后续：视频起播（DASH 分片 → 本地 HLS，2026-11-17）

接着上一节（音频优先 DASH + 三窗忙态）做**视频**那一半。上一节的结论里
「视频源仍是合流」这一条到此结束。

### 瓶颈（实测，不是推测）

BV1BFsA6TERt（aid 117624373577490 / cid 43646192976，5252s）的
`platform=html5` 合流 MP4 是 179,509,885B，`ftyp` 32B、`moov` 在 offset 32、
**6,546,892B**，第一个视频包在 6,546,940。GStreamer 的顺序拉流要先把这块
索引读完才解得第一帧：

| 路径 | 首帧前 CDN 字节 | 首帧（无窗口探针） |
|---|---:|---:|
| 合流 MP4 | 6,884,770 | 776.7ms（3 次中位） |
| 合流 MP4 @1MiB/s | 6,643,106 | 6,565ms |
| 本地 HLS（本轮） | 476–593KB | 568 / 569 / 994ms |

### 为什么是 HLS，不是「自己封装成一个 fMP4」

先做过的原型（`/tmp/bili-proto`，未进产品）证明单文件虚拟 fMP4 能跑通：首帧
630ms、230,821B、seek 稀疏。但它有三条代价：

1. **Linux 上要自写 pull 源**。qtdemux 在 push 模式下**忽略**分片 MP4 的 seek
   （日志 `ignoring seek in push mode in current state`），而 mygo 的 Linux
   视频是 `playbin` + `souphttpsrc`（push）。原型靠一个临时 C 的 `GstBaseSrc`
   才拿到 pull 模式 —— 那东西进不了产品。没有它，单个 fMP4 在 Linux 上拖不动。
2. **要手写 muxer**：合并 moov、改 tkhd/trex 的 track ID、重算 sidx、生成
   mfra/tfra，约 600 行二进制改写；出错的表现是静默花屏或音画漂移。
3. 只在 Linux 验证过。

HLS 把这三条全绕开：分片字节**原样**转发，seek 与音画同步由平台框架负责，
三个平台的播放器都原生支持。代价是首帧字节比单文件多一倍（~500KB vs ~230KB），
相对现状仍是 20 倍节省。

### 实现要点（`internal/dashhls`）

- `Start(video, audio Track, duration)`：并发取两条轨道的 init+sidx，解析出
  分片表，算好两份播放列表放内存，然后监听 `127.0.0.1:0`。
- master：`#EXT-X-MEDIA:TYPE=AUDIO` + `#EXT-X-STREAM-INF`（带 `CODECS` 与
  `RESOLUTION`；AVPlayer 靠 `CODECS` 挑解码器）。
- 媒体播放列表：`#EXT-X-MAP` 指 init 区间，每个分片一行 `#EXTINF` + 一条
  `seg?k=v&r=<start>-<end>`。
- 分片 handler：按查询串的区间去上游要那一段，回 `200` + 精确 `Content-Length`。
  上游 `Range`、UA、Referer 全带；失败退备用地址。
- 时长取 `max(视频, 音频)` 的 sidx 累计；接口给的值只兜底。

### 三个踩过的坑

1. **`#EXT-X-BYTERANGE` 无效**。hlsdemux 忽略它，请求回来不带 `Range`，代理
   只好把整条流吐出来 —— 首帧 11s、读了 187MB。区间必须编进 URL。
2. **分片必须复用连接**。每次新建 TLS 时握手成本直接进首帧：实测视频那台 CDN
   主机握手 3.5s，把首帧推到 11s（比旧路径还慢）。修掉后 568ms。
3. **`#EXT-X-MAP` 会被越界检查拒掉**。init 区间（0-933）在媒体区间之前，
   按「分片必须在 media 区间内」判就回 416，hlsdemux 直接
   `Requested Range Not Satisfiable`。init 要单独放行。

### 接线

- `main.openVideo`：先取合流地址（兜底 + webview 用），再
  `startVideoHLS(aid, cid)`；成功则 `Src=session.URL()`、
  `SrcFallback=合流`；任何一步不成立都静默退回合流。
- 会话随窗口走：`c.hls` 在关窗 / 切集 / 退出时 `Close`（`closeHLSSession`）。
- `video.Options.SrcFallback`：分片源起播失败时自动用合流重开**一次**，仍失败
  才弹「要不要改用 WebView」；`ErrUnsupported` 不重试。换集复位。
- webview 回退：`openWeb` 进去之前把 `Src` 换成 `SrcFallback`（页面播不了
  m3u8 + 分片）。

### 顺手修的两个既有缺陷

1. `openVideo` 的 goroutine 直接读 `a.Pos / Speed / Muted / Volume /
   VideoPinned`（界面线程写的字段）→ 数据竞争。改为界面线程取快照。
2. 「点击播放 → 窗口开出来」没有忙态（`VideoOpen` 还是假，没有播放器能回传）
   → 新增 `App.VideoOpening`，`playerBusy()` 优先级 VideoOpen > VideoOpening >
   音频；五条出口统一 `finishVideoOpen()`；`videoOpenID` 代号防止切集后旧请求
   把上一集开出来。

### 验证

- 新包 `internal/dashhls` 单测：sidx v0/v1、分层引用拒绝、截断、timescale 0、
  区间解析、播放列表文本 / TARGETDURATION 向上取整、分片越界 416、init 放行、
  备用地址、**keep-alive 连接计数**、`Close` 幂等。
- `internal/bilibili`：AVC 优先、绝不选 HEVC/AV1、360P 优先、缺 SegmentBase
  不选、AAC-LC 判据。
- `internal/video`：SrcFallback 只重试一次 / ErrUnsupported 不重试 / 成功后不
  问人 / 两次都失败才问 / 换集复位 / webview 用合流源。
- `app`：VideoOpening 五条出口、stale 代号、界面字段快照的源码契约。
- `internal/view`：playerBusy 优先级、主窗 + 迷你窗都画圆环。
- 真实 CDN 端到端（临时测试，用后删除）：Go 服务 + `gst-launch playbin`
  首帧 568/569/994ms、211–252 视频帧 + 307–371 音频样本、时长 5251.37s、
  seek 60s/3000s 落点正确、无管线错误。
- 门禁：`go vet ./...` 通过；除 `internal/view` 外全包通过；
  `internal/view` 单进程 30m 超时（**改动前同样超时**，已 `git stash` 对照），
  947 项分 318/311/318 三批全过（730s / 557s / 973s）；六平台编译通过。

### 未验证

- Windows（IMFMediaEngine）与 macOS（AVPlayer）上的真实播放：无 GUI 权限。
  设计上两者都原生支持 HLS（含音轨分离的 master 播放列表），但没有实测数据。
- 真机限速下的首帧（探针是同一台机器的一次实测，受网络影响）。
- 视频窗内拖动进度条的手感：只验证了 seek 返回 true 与落点正确。

## mygo v0.9.2 → v0.10.0（微轮 9，2026-11-18）

依赖：`app/go.mod` 的 `github.com/egoist/mygo` v0.9.2 → **v0.10.0**
（2026-11-17 发布）。`go get` / `go mod tidy` 只在这两条命令上临时带代理
（`GOPROXY=https://goproxy.cn,direct`，proxy.golang.org 本机不通），其余全部
`GOPROXY=off`。release 说「Go API 无破坏性变更」—— 复核属实：`ui/api_gen.go`
的既有签名一处没动，**没有删除任何导出符号**，只多出新增面（手机端 / 触摸 /
安全区 / `DecodeBitmapScaled` / `KeepState` / `App.OnMemoryWarning`）。

这一版的主轴是 **iPhone / iPad / Android**（#940）：整个 `ui` 包的构建标签都加了
`!android` / `!ios`，新增 `ui/mobile`、`ui/netimage`、`Touch*` 一族、`SafeArea`、
`Router` 的系统栈、`PullToRefresh`、`Element.LongPressed` 等。桌面端的可见变化
只有下面几条，其中**只有一条把我们弄坏了**。

### 逐条结论表（按「能不能用上」归类）

| 变更 | 结论 | 一句依据 |
| --- | --- | --- |
| **#1958 附着式弹层永不高过窗口** | **采用（并修好副作用）** | 唯一真正影响我们的一条，详见下节。框架把 `attachTo` 的 `h = min(h, roomAlong(...))` 从「只对 `flagScrollY` 元素」放开到**所有 AttachTo 元素**。设置菜单因此被裁到窗口内、但内容不会滚 —— 最末两项变成点不到。已改成「面板自己 `MaxHeight` + 内容 `ui.Scroll().Shrink(1)`」。 |
| #1943 三击选中整段 | 采用（无需改代码） | 我们只有一处 `.Selectable()`（`home.go` 的简介），多行文本三击选中整段正是用户期望；`ui/richtext` / 代码编辑器同规则。 |
| #1911 Windows 触摸屏单指滚动 | 采用（无需改代码） | 框架内部按 `ev.Touch` 分流；我们用 `DragWindow()` 的标题栏 / 迷你窗标题行 / 字幕面板仍在 `dragRegionAt` 里优先判为拖窗，行为不变。 |
| #1934 Linux 托盘按程序名 + 序号命名 | **不采用（我们本来就给了 ID）** | `tray.go` 显式 `TrayOptions.ID = "bili-fm"`，正是这条要的「稳定身份」，无需改动。 |
| #1919 指针斜向移向子菜单不收起 | 不采用（没有子菜单） | 我们不用 `PopoverMenu` / `MenuBase` / `ContextMenuBase`。 |
| #1929 阿拉伯/波斯附加符号、`BaselineShift` 抬升 | 采用（无需改代码） | 我们不做 RTL 也不做 `BaselineShift`；渲染层修正在框架内，中文/拉丁不受影响。 |
| #1921 抓帧时字形图集被别的窗口挤掉 | 采用（无需改代码） | 修在 `windowHost.capture`（按 `atlasGenerations` 决定是否重画）。我们用 `Win.CapturePage()`（`main.go` 的 `-shot`）直接受益。 |
| #1975/#1928 布局快 12–20% | 采用（无需改代码） | 框架内部（`resolveFlexible` 单遍求和、`layoutStyle` 重排缓存行、自动外边距缓存在 `flexItem`）。我们的每帧预算直接变好。 |
| #1965/#1971/#1966 编辑器 `ScrollMargin` / `DiffState` / 标题行高 | 不采用（不用这些控件） | 仓库里没有 `ui/editor`、`ui/richtext`、`DiffState`。 |
| #1918 粘贴含孤立 `\r` 的多行文本 | 采用（无需改代码） | 搜索框 / 评论输入都是单行或多行 `ui.TextInput`，修正在框架内。 |
| #1941 页面从 bfcache 回来重发事件 / 半个 emoji 的调用 / 自定义 scheme panic | **不采用（本仓库没有 WebView 页面）** | 原生版没有 `frontendDist` 页面在跑绑定；`internal/video` 的 webview 回退只 `Eval` 不 `Call`。`protocol.go` 的 panic 兜底在框架内。 |
| #1957 `Page.Eval` 在导航离开时立即返回 | 采用（无需改代码） | 视频窗 webview 回退会 `Eval`，以前那次可能一直挂着。 |
| #1932 macOS 关窗时内容一起淡出 | 采用（无需改代码） | 修在框架的 macOS 后端。 |
| #1922 macOS 非活动应用的弹层仍可悬停 / tooltip | 采用（无需改代码） | 我们所有面板都是原生 UI 弹层。 |
| #1935 macOS 菜单角标留白 / 整行高亮 | 不采用（菜单项没有角标） | 我们的菜单（`menu.go` / `tray.go`）没有 badge。 |
| #1917 Windows `Shell.OpenExternal` 打开 `file://` 卡住 | 采用（无需改代码） | 我们只用 `Shell.OpenExternal` 开 https（`main.go` 的「在浏览器打开」），但同一条路径被修好，将来开本地文件不会踩。 |
| #1927 Windows Media Foundation 偶发崩溃（`plugins/render` + `ui/video`） | **采用（无需改代码，但价值最高之一）** | `ui/video` 的 `call` 补了 `//go:uintptrescapes`：`args ...uintptr` 里的 COM 指针在调用期间不会被 GC 挪走/回收。Windows 视频窗的偶发崩溃就来自这里。 |
| `App.OnMemoryWarning` / `App.OnSaveState` / `KeepState` | 不采用（桌面不触发） | 三者的价值都在手机上；桌面上 `OnMemoryWarning` 永不调用、`OnSaveState` 只在 `mygo dev` 里每秒跑。我们的内存治理走自己的 `memory.go`（`Purge` / `trimMemory`）。 |
| `ui/netimage` | **不采用（有意）** | 它的缓存策略（按服务端 `Cache-Control`）替不了我们的 `internal/imagecache`：我们需要 **Referer** 头（B 站图床防盗链）、`@<n>w.webp` 服务端下采样、氛围光派生图、按窗口可见性 `Purge`。`netimage.SetClient` 可以塞自定义 client，但缓存目录与淘汰策略仍由它说了算，收益抵不上重写成本。 |
| `DecodeBitmapScaled(data, maxSide)` | **不采用（我们已经有更合适的路）** | 我们从 `image.Decode` 出来的 `image.Image` 直接 `ui.NewBitmap` + 自己 `downscale`（`imagecache/ambient.go`），一次解码派生出位图与氛围光小图。`DecodeBitmapScaled` 只接受压缩字节、且不保留 data，正好是我们**不用**的形态。 |
| `ui/mobile`、`Element.Keyboard/ReturnKey/Autofill/Capitalize/Autocorrect`、`Tester.Finger*`、`SetInsets`、`PullToRefresh`、`Element.LongPressed`、`Element.Touches` | 不采用（桌面无手势需求） | 与 v0.9.2 的评估一致：本应用没有白板 / 双指手势 / 触摸屏滚动需求。将来做「双指调音量」再回来。 |
| `ui/golden` | 不采用（我们已有像素口径） | 仓库里的断言是「采样几个点 / 比差异像素数」（`inkLeft` / `darkestIn` / `videobar_material_test.go`），比整图 golden 更抗字体差异。`internal/view` 的像素测试本来就依赖 Noto Sans CJK SC，整图比对会在别的机器上假红。 |
| `mygo vet` 的 UI 生命周期检查（`go tool mygo vet`） | **采用（本机复核过）** | `go tool mygo vet .` 与 `go tool mygo vet ./internal/view` 都零输出 —— 我们没有把 `ui.Element` 存进结构体字段、也没有跨帧持有。`check.sh` 保持 `go vet`（CI 无 `mygo` CLI 的构建依赖），这条只作为本地复核。 |
| `go tool mygo migrate-ui`（`Element.Key` → `Context.Key`、`*ui.Element` → `ui.Element`） | **采用（只挑有意义的）** | 见下节。 |

### 改了什么

- `app/go.mod` / `app/go.sum`：v0.9.2 → v0.10.0（tidy 只动这两行 mygo 记录）。
- `app/internal/view/settingsmenu.go`：设置菜单自己封顶 + 内容进滚动区（#1958 的
  副作用修复）。新增 `settingsMenuMaxH(windowH)` 与 `settingsMenuAnchorBottom`，
  把原来的条目循环抽成 `settingsMenuBody`。
- `app/internal/view/settingsmenu_test.go`：新增
  `TestSettingsMenuShortWindowScrolls`（矮窗滚到底，量法用 `AccessAll` 的提交
  矩形）与 `TestSettingsMenuHeightNotCapped`（窗高够时上限不生效、几何不变）。

### #1958 的副作用：唯一真正弄坏我们的一条

v0.10.0 之前，`attachTo` 只给**滚动容器**封顶：

```go
if c.flags&flagScrollY != 0 {
    h = min(h, roomAlong(...))
}
```

v0.10.0 去掉了这个条件，**所有** `AttachTo` 元素都封顶。release notes 的说法是
「面板不会高过窗口，长列表在内部滚」—— 但那个「内部滚」是**你的责任**：框架只
把外框裁到窗口里，内容不会跟着滚。

我们的设置菜单是一个普通 `Column`（`MinWidth(268)` + 四个条目 + 四条分隔 + 四个
开关行，自然高 322），于是：

| 窗口高 | v0.9.2 面板高 | v0.10.0 面板高 | 末项「顺着听」 |
| --- | --- | --- | --- |
| 300 | 322（越出窗口底） | **256（被夹）** | y=319，**在面板外** |
| 340 | 322 | **296（被夹）** | y=319，**在面板外** |
| 600 | 322 | 322 | 正常 |

主窗最小高是 155（`main.go` 的 `MinHeight`），用户把窗口拉矮就会撞上。被夹掉的
那两项**既看不见也点不到**，滚轮也不动 —— 因为它不是滚动容器。

修法两条一起上（缺一条都不行）：

1. 面板 `MaxHeight(settingsMenuMaxH(winH))` —— 让框架的夹取与我们的上限一致，
   几何可预测；
2. 内容包进 `ui.Scroll(c).FillWidth().Shrink(1)` —— **`Shrink(1)` 是硬需求**：
   列里的子元素默认 `shrink:1`，滚动区不显式 `Shrink(1)` 就不会跟着缩，也就
   滚不动。

窗高够（≥360）时上限不生效，面板仍是自然 322，几何与原版一致 —— 这条由
`TestSettingsMenuHeightNotCapped` 钉住。

**同一类排查过的其它弹层**（都**没有**受影响，不需要改）：

- 视频窗设置面板（`videosettings.go`）：早就是 `MaxHeight(videoSettingsScrollH(h))`
  + 内部 `ui.Scroll`，v0.9.2 与 v0.10.0 实测一致（320×200 滚得到最后一项）。
- 合作 UP 主下拉（`collabpicker.go`）：早就是 `MaxHeight(220)` + 内部 `ui.Scroll`。
- 外观弹层（`appearance.go`）：自然高 253，`attachTo` 的 `alongTarget` 在放不下时
  会翻到上方，实测 420~700 窗高下都完整可见。
- 播放栏的倍速 / 音量弹层（`playerbar_shared.go` / `playerbar.go` 的裸 `AttachTo`）：
  都很矮（≤44），且挂在窗口底部那一列上，`alongTarget` 的翻转让它们始终在窗内。

### 踩到的坑（测试侧）

**`Tester.Find` 给的是裁剪后的矩形，`Tester.AccessAll` 给的是提交矩形。** 用
`Find` 量「被夹掉的内容」会得到 `h=0`，既分不清「滚不到」与「根本没画」，也让
「滚到底后可见」这类断言永远红（元素 y 不变、h 恒 0）。凡是验证「面板内的可达性」
一律走 `AccessAll`（新加的 `popupCommitBounds` / `accessRect` / `insidePanel` 三个
小助手就是干这个的）。

另一个坑：`tt.Wheel()` 只发给**指针下面**的滚动容器，而 `Tester` 的指针默认在
(0,0)。矮窗里必须先把指针 `Move` 到滚动区里（`AccessAll` 量出来的第一行中心最
稳），否则滚轮事件落到别处，`ScrollState.Y` 一直是 0。

### codemod 的结果（`go tool mygo migrate-ui`）

`go tool mygo migrate-ui .` 报了 16 个文件，`-write` 之后的差异分三类，只采纳
第三类：

1. **`ui.X(c).Key(k)` → `ui.X(c.Key(k))`**（`drawer.go` / `playlist.go` /
   `playerbar.go` / `playerbar_shared.go`）：v0.10.0 的文档说 `Key` 要在控件
   **构造前**给（`Context.Key`），`Element.Key` 对已初始化状态的控件会 panic。
   我们这些调用点都是 `Row` / `Column` / `Box`（无状态容器），**两种写法等价**，
   采纳只是跟上推荐写法、省一次 `rekey`。
2. **`*ui.Element` → `ui.Element`**（`playerSettingsItems` 的
   `volumeSlot, speedSlot`）：`Element` 现在是 16 字节的受检句柄，传值即可。
   采纳（去掉 `&`）。
3. **纯 gofmt 噪音**（`linebox.go` / `ownerface.go` / `mini.go` 的注释缩进与
   复合字面量对齐）：**不采纳** —— 那是 codemod 自带的 formatter 版本差异，
   与升级无关，留着只会让 diff 变脏。

### 测试口径

- `go vet ./...`：**通过**。
- `go test ./...`：除 `internal/view` 外全绿。`internal/view` 单进程 40m 超时 ——
  **改动前同样超时**（本轮开工第一件事就是拿 v0.10.0 未改代码跑了一遍，1300s 处
  卡在 `TestReplyBodyHangingIndent`，与 v0.9.2 的既有记录一致）。放宽到 40m 后
  全量 813 passed / 0 failed。
- focused：`go test ./internal/view -run 'TestSettingsMenu|TestVideoSettings|TestVideoBar|TestVideoChrome|TestAppearance|TestCollab'`
  全绿（108 + 22 项）。
- 反证：把 `settingsmenu.go` 的 `ui.Scroll` 去掉，`TestSettingsMenuShortWindowScrolls`
  在 h=300 / h=340 两档都变红（「顺着听」停在 y=319，面板 256 / 296）。
- 六平台 linux/windows/darwin × amd64/arm64 用 `CGO_ENABLED=0
  -tags=nethttpomithttp2` 全部编译通过。

### 需真机确认

- 主窗拉矮到 ~300 高时点设置键：菜单贴着窗口底、能在里面滚到最后一项；关闭
  设置后窗口恢复原样。
- Windows 视频窗的偶发崩溃（#1927 的 `go:uintptrescapes`）：长时间播放 / 反复
  开合视频窗，看还会不会掉。


## mygo v0.10.0 → 最新 main + 统一补丁分支（2026-11-24）

上游与 fork 的 `main` 均为 `49fb992c3ae2de5b9484b5089bba945a884abc35`。
通过普通 merge 将其并入 `bili-fm-patches`，应用固定合并提交伪版本。
未改框架 `go.mod` / `go.sum`，本轮没有额外间接依赖升级。
旧分支逐项处理、上游证据及维护方式见 [MYGO_PATCHES.md](MYGO_PATCHES.md)。

上游这段历史共 164 个提交，按每个提交 / PR 评估如下。
本轮保留现有应用 API 用法；视频运行时的三个文件在上游仍与 v0.10.0 相同，
macOS 倍速 / 起播及 Windows 缓冲修复继续由唯一补丁分支提供。

| 上游提交 / PR | 应用判断 | 依据 |
| --- | --- | --- |
| `ea632323` darwin: drops reach the page of a web view in native UI (#1946) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `fc0ae412` fix(ui): keep a canvas's glyphs and masks for renderers that draw it later (#1977) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `5be633ac` Ask WebView2 once for a web view it is creating, and free what the Linux backend left behind (#1978) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `e88574c8` ui: Painter.RichText stops re-encoding the spans of an unchanged frame (#1979) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `76516b5f` ui: flicking again and again keeps touch content scrolling (#2005) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `6b66daee` mobile: pace frames by the display rather than wait for a drawable on the main thread (#2009) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `b528dac4` mobile: the iOS display link ticks at the frame rate the content asks for (#2008) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `a1f55783` fix(dev): keep rebuilt apps' windows where they were, and behind the editor under -background (#2010) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `aad9dbc4` cli: ios.extensions embeds and signs prebuilt app extensions (#2006) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `d8fc2b07` cli: android.extractNativeLibs extracts an app's native libraries on install (#2007) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `513885ed` render: draw frames on several cores at once (Options.Workers) (#2036) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `e8aa66f0` docs: an Android executable shipped as a native library is linked for 16 KB pages (#2015) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `e1e4364c` fix(cli): sign simulator apps with their application identifier, which the keychain needs (#2014) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `ad4cba43` fix(android): register the fonts an app's main adds before App.Run (#2011) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `ffa1faf1` fix(android): keep every face registered under a family (#2012) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `992cb284` fix(ui): name the months of the date wheels in the app's language (#2013) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `24806022` ui/editor: a diff's find matches the lines it shows (#2001) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `91835a12` windows: folder dialogs no longer freeze on WSL shares (#2029) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `e75b3448` ui, text: keep parallel Testers' frame stats setting and inline objects apart (#2042) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `8d72678c` metal: give back the drawables of windows out of sight half a second after their last frame (#2040) (#2048) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `b3c62a5d` ui: clip Tester.AccessInfo.Bounds to visible rect (#1999) | 采用并适配测试 | AccessAll 的 Bounds 现与 Find 一样裁剪；矮窗设置菜单测试改用完整可见行高和边界判断，不能沿用未裁剪矩形假设 |
| `9665e789` ui: DottedUnderline draws dots, as text resolving its style and text morphing dropped them for a solid line (#2026) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `9eec79ae` editor: cut the last line whole, and comment a blank line (#2039) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `aa1d3a10` ui: report Element.Key after state reads, panicking in Tester (#1993) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `3aab9bbc` ui: keep what the layout reads of a child in the item it makes of it (#2020) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `c805346c` editor: the horizontal scroll follows lines that get narrower (#2047) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `23b3b8d5` fix(mobile): run a script of statements in Page.Eval on iOS and Android (#2023) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `df45c969` render: frames that hold still are neither drawn nor encoded again (#2052) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `f5b6e55f` render: a video without motion blur draws on one worker (#2058) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `400ba3b1` fix(darwin): draw a popover flyout's held frame as it shows again (#2054) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `c23e036c` text: browsers get a registered font's weights, widths and style, and lay out again once it loads (#2070) (#2071) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `e20d2031` fix(editor): move what Select Smaller and a drag return to with the text (#2072) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `f168b778` fix(mobile): type a hardware keyboard's letters into native UI on iOS (#2074) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `3873650f` mobile/android: a hardware keyboard's letters type into native UI's text inputs (#2077) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `4ba6e647` fix(android): leave the text as it is when the keyboard reports a correction (#2079) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `d25ed916` ui: clip a text field's text to its rounded corners (#2069) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `0b66bc5b` mobile/android: ship gradlew.bat so Android builds run on Windows (#2063) (#2065) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `20d551d1` mobile/android: build with JDK 17 through 25 (#2064) (#2066) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `6ad8e710` mobile: Eval runs on Android in a page whose Content Security Policy forbids eval (#2035) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `119426eb` richtext: keep scrolled text inside the editor's box (#2031) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `6f1eab78` fix(build): keep delta work beside the stage, out of %TEMP% (#2046) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `61ea5567` fix(ui): follow the Mac's keys on iOS, where Cmd is Command (#2076) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `49c8bc4c` Treat an unset badge alignment as the right default, on macOS (#2038) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `1bf621c1` fix(android): ask for the next frame early, vote harder for 120 Hz, hold the splash until Go's frame shows (#2059) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `ecc89aef` fix(ui): let a Tester take the text system an ended Tester left (#2087) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `9af06548` fix(examples): take Enter from the focused input in the launcher and the flyout, and let the launcher quit (#2092) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `5da883c0` fix(windows): normalize Unicode clipboard and drag text line endings (#2021) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `e55cec57` fix(richtext): a <br> that ends a block adds no empty paragraph (#2095) (#2096) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `7d87cf65` windows: take a window full screen when its page goes full screen (#1872) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `ceb1b992` fix(darwin): let the Korean input method take Backspace back a jamo (#2100) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `9d250927` feat: PageOptions.ZoomControl, the user's zoom, off by default (#2097) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `a937351b` fix(ui): show an app-set NumberInput value on the next build (#2102) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `84c83bb7` Size a staying-open menu by its widest row, and give a boxed badge 12pt (#2049) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `641de152` Skip a menu relayout when an update changes only a check mark (#2050) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `f8a45e37` fix: write the panic that ends the app to crash.log, and show it on phones (#2116) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `9bfaa2c4` darwin: WasOpenedAtLogin tells a login item's launch (#2033) | 可选 API 暂不接入 | 现有无边框窗口、激活与焦点行为保持现有配置 |
| `bab1ea50` windows: keep the alpha of images on the clipboard (#2032) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `5615dcaa` ui: accept FocusOptions in AutoFocus and Handle.FocusWith (#1995) | 可选 API 暂不接入 | 现有无边框窗口、激活与焦点行为保持现有配置 |
| `993b4590` ui: show a disabled drawn menu item's tooltip, reaching it per platform (#1372) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `bf9b5cbf` test(permissionflow): expect the name macOS 27 gives Accessibility (#2086) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `89e2d883` ui: leave a button its click in a row DragRows leaves out (#2062) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `98311208` feat(editor): show a panel below the caret, and expose the caret's Rect (#1972) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `75d4e155` markdown: Options.LinkColor colors a link's text by its destination (#2022) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `f8f8a8df` ui: keep moving text locked to its resting pixel phase (#2017) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `ee97486b` ui: add SplitGap for spaced or flush Split panes without a divider line (#1997) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `17c67272` ui.Table: column virtualization and frozen columns (#1973) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `f098a223` editor: show elements between lines (#1662) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `5778d86f` text: keep one copy of an app's font, not one an engine or registration (#1948) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `3a6ad8db` darwin: a panel takes the keyboard on Show while another app is active (#1284) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `4b1aa44e` ui,terminal: pass unhandled zoom and horizontal scroll to outer handlers (#2117) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `8edef676` windows: add a thumbnail toolbar under the taskbar preview (#2084) | 暂不迁移 | 应用已有自定义任务栏工具栏，本轮保留现有路径 |
| `7ba76ed9` text: add each app font file to fontconfig once a process on Linux (#1947) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `024dd334` terminal: report a sideways wheel to a program that takes the mouse (#2118) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `fd23e445` test(windows): find a trashed item in the recycle bin by its path, not by counting (#2119) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `71f6c08b` ui/editor: bring a fitted viewer's find and go to line into view (#2105) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `c3bc3a99` test(ui): find decorations drawn faint, as GTK draws them on Pango 1.50 (#2121) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `aa6875f0` test(d3d11): never settle the swap chain in TestUncappedHeldFrameGivenUp (#2122) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `96dcfd62` fix(page): an Eval pending in a page left returns an error (#1811) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `cf6e3605` fix(windows): a tray icon the notification area refuses stays unadded, and the log says so (#2125) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `9976b9bc` fix(text): mirror brackets in right-to-left runs in browsers and on Android (#2129) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `a87592ba` fix(ui): ask for the next frame ahead when the view animates as it builds (#2135) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `c29d682e` metal: keep two drawables on displays of 60 Hz or less (#2132) | 已被撤回 | 后续 044e6ca9 已撤回，此升级没有这项行为 |
| `044e6ca9` Revert "metal: keep two drawables on displays of 60 Hz or less (#2132)" | 采用撤回后的状态 | 上游已撤回双 drawable 调整，不另行恢复 |
| `1a89ba22` richtext: hit links only where their text is drawn (#2134) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `af21abe5` fix(android): toolbars follow the system's theme, and fit their title under the status bar (#2141) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `e04a7798` text: draw a variable font's weights between its named instances on Windows (#2142) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `2ca120e9` shell: report where the trash put an item on Windows and Linux (#2147) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `54bca49c` ui: Enter clicks a button inside a list's rows, and Tab reaches sortable headers (#2149) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `f7076071` fix(darwin): tray 的 flyout 开在图标下方，而不是点击落点 (#2136) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `66963e44` window: support WindowOptions.ConsumeActivationClick on Windows and macOS (#1888) (#2094) | 可选 API 暂不接入 | 现有无边框窗口、激活与焦点行为保持现有配置 |
| `da283c39` fix: mark browser touch pointer events for UI gestures (#2133) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `8ab52a39` terminal: link a Windows path as a whole, from its drive (#2120) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `2d814ef1` ui/editor: show lines deleted after a final newline in a unified diff (#2124) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `2956c3cf` fix(examples): open the dialog the Text page's email field promises on that page (#2152) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `2ec1ac2d` linux: let a hidden title bar decorate itself on KDE Plasma (#2153) (#2154) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `3611b55b` fix(web): show ⌘D, not Ctrl+D, for Cmd+D in a browser on a Mac (#2155) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `7aaf69f5` fix(android): pause a web view that native UI doesn't show (#2156) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `00bd763d` docs: say in the native modules skill that Kotlin implements views too (#2157) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `1384cfab` fix(android): don't pause a ThrottlingOff page native UI doesn't show (#2158) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `352daf0d` fix(examples): keep the legend of Users by platform inside its card (#2159) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `11e3c673` fix(ui): preserve HoldModifiers across pointer events (#2160) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `84b3bd6d` feat(editor): split lines on multi-cursor paste (#2161) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `26a1657f` fix(web): only prevent default wheel when scroll is consumed (#2162) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `3f787aca` fix(ui,text): avoid ellipsis overflow at zero or narrow widths (#2164) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `a40c02ef` fix(android): serve Range requests of the app's schemes (video seeking) (#2166) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `b8249d84` fix(richtext): don't carry a Markdown mark closed at the end into the next list (#2167) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `f98751c6` fix(markdown): indent code blocks with tabs of 4 columns on every system (#2168) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `edf2ac39` fix(darwin,ui): accept text inserted while window is non-key (Character Viewer) (#2170) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `efb83d98` fix(android): lay a piece of a word out within the word, in its run's direction (#2173) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `8414e12d` fix(linux): give web pages a sane screen resolution when GDK has none (#2180) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `15c6cf6e` windows: round the corners of transparent Windows 10 windows (#2176) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `e6d1f440` fix(text): keep kashidas and ayah numbers in their words, ligatures on Android, and Core Text's widths of right-to-left lines (#2174) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `e1a96e8e` fix(protocol): handlers see the length of a request's body (#2181) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `93c5b897` test(updater): don't miss the download's progress in TestInstallAndRelaunch (#2182) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `abb4de88` fix(ipc): start and stop streaming calls with AbortSignal (#1960) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `6284bd92` fix(darwin): keep Dock.SetIcon's icon when the app turns regular (#2185) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `21b016d7` fix(examples): pad the Right-click me card on its start side, right to left too (#2187) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `3021dee3` d3d11: release textures of collected images when idle (#1926) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `628ce8c0` fix(linux): drop the hidden title bar's empty title, so the controls' room is the buttons (#2189) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `0802b26f` editor: highlight Astro files, their frontmatter as TypeScript (#2190) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `9b0ae9ef` markdown: escape the raw tags a browser reads to their end, as GitHub's tagfilter does (#2193) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `4628106e` platform: say what a backend cannot do, and still be ErrUnsupported (#2196) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `a665dd70` power: keep a Windows app at full speed while it runs out of sight (#2197) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `a7ffb51a` i18n: write the quarter of a date, not the letters of its pattern (#2200) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `827e680f` tray: say what an empty Bounds means (#2201) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `dc4a7ea9` fix(i18n): keep a quarter in words when a number of it is asked, as ICU does (#2202) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `15d9bc0e` fix(ui): keep the caret of a text area inside its box at the right edge (#2203) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `41f31d50` fix(ui): let a keyboard move a selection made with Shift and the arrows (#2204) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `8e5c8f9d` ui: forward Radius and Padding from inline Text elements to their spans (#2211) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `d5503941` fix(richtext): let an on-screen keyboard move the editor's selection (#2210) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `67bf9295` fix(ui): Space holds a focused button down and clicks it as it goes up (#2212) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `94fda721` fix(editor): let an on-screen keyboard move the editor's selection (#2214) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `13f2d99f` fix(darwin): a two-finger swipe between pages goes back and forward (#2218) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `ef0b2517` mobile: draw again after an Android surface resizes, on a new EGL surface (#2221) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `a0eaaaaf` fix(cli): pass the inherited environment to process.execve (#2222) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `35fe218c` fix(ui): keep End on the visual line it was pressed on in a wrapped text area (#2223) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `082eb0cc` raster: draw transformed shapes' interiors and shadows without per-pixel work they share (#2225) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `3a7c10de` fix(windows): use current monitor DPI for tray and windowless popup menus (#2226) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `ee2f2e9d` ui: handle reset list state in accessibility snapshots (#2228) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `1eea25d4` fix(ui,richtext): make a paste its own step of undo (#2232) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `c4ba0d7f` ui: links show the elements inside them in the accessibility tree (#2234) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `73ad7d67` fix(richtext): redo puts the caret where a paste over a selection left it (#2233) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `dc99135e` ui: setting a ScrollState's offset stops its ScrollTo (#2235) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `cf1e0690` e2e: say where the keys went when an Escape leaves a flyout open (#2238) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `1f690f29` raster: sample a moved layer's covered pixels inline (#2239) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `7e5c5ae7` fix(imagepicker): open the camera on Android 11 and later (#2243) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `da81e0ca` fix(ui): take Escape and back that a dialog closes on (#2242) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `c9d61147` fix(ui): Copy with nothing selected in selectable text goes to the shortcuts (#2245) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `16efab09` fix(ui): give the focus back to what opened an overlay, from a dialog too (#2246) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `e2674dac` fix(ui): keep the focus off the page behind a dialog with nothing to focus (#2247) | 随框架采用 | WebView 视频回退或框架内置页面路径受益，无应用 API 迁移 |
| `da8a9a1a` fix(windows): uncloak native UI before window becomes a child (#2248) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `5fe46f2d` ui: hide phones' edit menu once its input goes (#2249) (#2252) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `72943b63` cli: android.abis builds an Android app for some ABIs only (#2250) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `813afb80` cli: android.v1Signing signs an Android app with the JAR signature too (#2251) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `402e8e2a` test(e2e): add BenchmarkPageEvent's listener before emitting its events (#2253) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `b602b22b` richtext: project ParseMarkdown directly without intermediate paragraphs (#2254) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `c16fc5b6` darwin: a menu shortcut with Shift and a letter takes the shifted press alone (#2258) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `f86fbd26` darwin: a titled window's CornerRadius, drawn by AppKit and widened near a display's rounded corners (#2261) | 可选 API 暂不接入 | 现有无边框窗口、激活与焦点行为保持现有配置 |
| `245cdf91` test(d3d11): check the calls of TestUncappedResizePaced's frames, not their time (#2262) | 验证工具更新 | 测试、诊断或无头渲染隔离改善，随框架采用 |
| `470ed78e` fix(richtext): a rich paste with no text falls back to plain text (#2259) | 本应用暂不使用 | 不依赖该控件、插件或新增可选接口，随上游保留 |
| `3104cb79` android: toolbars keep clear of the navigation bar and cutouts at the sides (#2265) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |
| `4f67450b` linux: take APPIMAGE for the app's own only from its own mount (#2267) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `07df0659` fix(ui): cancel active pointer press and drags on window blur (#2273) | 随框架采用 | 桌面平台、渲染、输入或构建内部修复，无需应用侧改 API |
| `49fb992c` android: keys typed while the keyboard marks a word stay in order (#2264) (#2274) | 本应用暂不使用 | 当前仅发布 Windows / macOS / Linux 桌面原生应用 |

## mygo v0.11.0 / v0.11.1（2026-12-02）

上轮已评估到 `49fb992c`。本轮新增 288 个非合并提交，其中到 v0.11.0 有 278 个，到 v0.11.1 有 6 个，之后的 main 有 4 个。fork 的 `main` 对齐 `8c4d40af`，应用使用包含这三个区间的补丁提交 `1b858dcf`。[增量对照](https://github.com/egoist/mygo/compare/49fb992c...8c4d40af) · [补丁判定与切回条件](MYGO_PATCHES.md)

| 上游 PR | BiliFM 的处理 |
| --- | --- |
| #2186 `WindowOptions.Position` | 主窗在创建时使用经屏幕工作区校正的存盘坐标，`-window-pos` 优先。主窗和桌面字幕都能显式指定 `(0,0)`。Wayland 下实际顶层窗口位置仍由合成器管理。 |
| #2269 `mygo build -version` | 正式包和 Store 包直接传入工作流的 `VERSION`，安装器、更新清单、二进制共用构建版本。`-max-size` 留待各架构有发布体积预算后使用。 |
| #2349、#2368、#2376、#2377、#2381、#2399 | 采用 macOS HLS 片尾通知、无视频轨 / 缺解码器 / 播完无画面的失败状态和容器识别。Linux 解码失败也能及时走应用已有回退。fork 对每次高倍速重建的播放项重新订阅片尾事件。 |
| #2367、#2391、#2445、#2628、#2668 | Linux 连续跳转落在最后一次请求，短 WebM 可按文件缓冲，暂停后 seek 改善。Windows 首帧唤醒与本地缓冲恢复共同生效。v0.11.1 的 #2668 修正 `TestVideoSeeker` 计帧起点。 |
| #1955、#1974、#2397、#2595、#2597、#2667 | 原生弹层、列表行身份、视频休眠恢复、列表重排及定高行测量自动受益，由应用 `internal/view` 回归覆盖。 |
| #2544、#2437、#2594、#2596 | 第二实例播放请求等应用就绪后交付，KWin 的被动字幕层保留键盘焦点给当前应用，Windows 共享 D3D11 设备。 |
| #2270、#2490、#2546、#2599、#2623 | 接入框架的归档、安装回滚和版本比较修复。`SetHTTPClient` 针对框架默认更新源，自定义 `UpdateSource` 自行发请求。Gitee 优先和 GitHub 逐请求回落继续走 `app/update_source.go`。 |
| #2084、#2144、#2663 | Windows 播放按钮已接入 `SetThumbBar`，由框架在 Explorer 创建和重建预览时注册。按钮沿用原字形、系统深浅色和队列导航规则。旧版及测试已保存在 [backup/windows-taskbar-before-mygo](https://github.com/vst93/bili-fm/tree/backup/windows-taskbar-before-mygo)。当前视频窗支持自由缩放，桌面字幕是透明 Panel，这两处保留现有窗口配置。 |
| #2643、#2662、#2665、#2669、#2670、#2671 | Markdown、编辑器及 `ui.Local` 所有的 WebView 的更新与本应用现有调用无交集。 |

### 其余增量 PR 按调用路径核对

下表按本次变更涉及的模块合并同类项。发布提交和网站素材由上面的版本区间定位。

| 路径 | 上游 PR | 应用判断 |
| --- | --- | --- |
| 原生 UI 与可选控件 | #615、#1612、#1933、#1953、#1961、#1967、#1968、#1969、#1980、#1981、#1982、#2051、#2227、#2279、#2280、#2281、#2282、#2283、#2284、#2285、#2286、#2289、#2292、#2293、#2294、#2295、#2299、#2300、#2306、#2324、#2356、#2358、#2363、#2369、#2385、#2402、#2406、#2409、#2436、#2467、#2475、#2476、#2477、#2478、#2479、#2482、#2483、#2492、#2505、#2510、#2522、#2536、#2537、#2539、#2568、#2574、#2581、#2612、#2613、#2656 | 已有组件使用框架新实现，按需链接的组件继续按应用调用选择。 |
| 构建与安装 | #1608、#1800、#2082、#2312、#2318、#2319、#2354、#2547、#2655 | 对应操作系统的框架打包路径随 CLI 更新。 |
| 编辑器、插件和原生模块 | #489、#1772、#1773、#1810、#1861、#1939、#2163、#2172、#2179、#2192、#2194、#2195、#2231、#2276、#2278、#2287、#2288、#2291、#2296、#2301、#2311、#2328、#2342、#2357、#2370、#2378、#2380、#2383、#2384、#2386、#2389、#2390、#2392、#2393、#2394、#2398、#2410、#2411、#2446、#2466、#2469、#2471、#2472、#2480、#2481、#2484、#2502、#2513、#2516、#2569、#2570、#2609、#2625、#2626、#2654 | 保留现有依赖范围，应用使用自己的视图、缓存和数据层。 |
| 测试、CI 与生成代码 | #2290、#2298、#2308、#2329、#2362、#2365、#2374、#2387、#2388、#2416、#2417、#2418、#2421、#2426、#2427、#2428、#2429、#2430、#2431、#2433、#2434、#2435、#2438、#2440、#2441、#2442、#2444、#2447、#2448、#2449、#2450、#2451、#2452、#2453、#2454、#2455、#2457、#2458、#2460、#2488、#2578、#2579、#2583、#2584、#2585、#2586、#2587、#2588、#2589、#2590、#2591、#2622、#2640 | 随框架更新，应用门禁仍使用各平台原生解码器。 |
| 页面、IPC 和网络 | #2148、#2150、#2151、#2198、#2302、#2305、#2309、#2323、#2408、#2540、#2610、#2614、#2624 | 现有视频回退页继续使用已绑定的 Video 服务。 |
| 桌面平台、文本与应用生命周期 | #1398、#1903、#1952、#1963、#2081、#2143、#2307、#2348、#2350、#2364、#2414、#2419、#2443、#2464、#2465、#2503、#2534、#2541、#2542、#2543、#2545、#2573、#2593、#2606、#2615、#2619、#2621 | 随原生桌面后端采用。 |
| 框架音频包 | #2191、#2500、#2504、#2601、#2602、#2603、#2608、#2616 | B 站音轨继续使用 internal/media 的 DASH 分片、解码和变速链路。 |
| 移动平台 | #1987、#2061、#2338、#2340、#2341、#2347、#2355、#2403、#2404、#2405、#2425、#2582 | 当前发布目标为 Windows、macOS、Linux。 |
| 文档、标签页和文件监视 | #2268、#2313、#2314、#2315、#2316、#2317、#2320、#2321、#2325、#2326、#2327、#2330、#2331、#2332、#2334、#2412、#2413、#2415 | 播放器使用单实例、独立视频窗及自己的状态持久化。 |

## mygo v1.0.0-beta.15（2026-12-23）

官方最新 tag 为 **`v1.0.0-beta.15`**（`646d637b8`），距上轮基线 `v1.0.0-beta.14` 有 244 个提交；
`upstream/main` 仅多 1 个发布后提交 `0c8b909ae`，本次仍 pin 在 tag 上。补丁线同步到
`bili-fm-patches-1.0-b15`，当前标签 **`v1.0.0-beta.15-bili.3`**（`6717a8f69`，在
`bili.2` 的 `8b283a0c5` 上补 `ui.Element.FocusVisibleWithin()`），应用 `go.mod` 用官方
`v1.0.0-beta.15` + `replace => github.com/vst93/mygo v1.0.0-beta.15-bili.3`。补丁重建细节见
`MYGO_PATCHES.md` 的 2026-12-23 一节。

### 破坏性变更与行为变化（逐项适配）

| 上游变化 | BiliFM 的处理 |
| --- | --- |
| `ui.VideoEngine` 公开、`ui/video` 播放器重构（#2400/#4067 等） | 应用只通过 `ui.Video` 使用原生播放器，不直接碰引擎；`internal/video` 的回退/状态测试继续全过。fork 的 `avf_darwin.go`、`mf_windows.go` 及回归按 `ui.Video*` 类型重放，保留 Windows 缓冲恢复、macOS fast-rate / fast-start。 |
| `mygo_updates` build tag 门控更新器 HTTP（`updater_start.go`） | 正式包用 `go tool mygo build`（自动带 `mygo_updates`），`release-mygo.yml` / `release-store.yml` 无需改。应用只调用 `Updater.Check/Enabled/SetSource`，这些不受 tag 门控；`check.sh` 的交叉编译仅验证可编译，仍全过。 |
| 自定义 protocol handler 移到 `package protocol`；`Element.Access` 移除，改用 `AccessText` / `AccessChildren` | 应用没有自定义协议 handler；无障碍测试通过 `Tester.AccessAll` / `AccessInfo`，未直接调 `Element.Access`。fork 测试 `ui/access_retained_test.go` 改用 `accessTree()`。 |
| Linux GTK4 文字度量改为无 hinting（Pango 规则与 GTK4 label 一致） | 14px 自然行盒由 22 降到 20.27，三处像素断言需要适配：`drawer_list.go` 徽标 `badgeShift` 补偿 1→2px、`shell.go` 设置齿轮微调 0.75→0.125、`home_nowplaying.go` 简介加 `LineHeight(1.55)`+`MaxHeight(60)`。其它视图测试全过。 |
| `ui/markdown` 的 `OnLink` 改为返回 bool；列表/表格/编辑器若干信号 API 变化 | 应用未使用 `ui.Markdown` 的 OnLink 或编辑器组件，无需迁移。 |
| `ui/wheel` 上游增加 `wheelIn` 目标夹取、滚轮滑行减速到终点 | fork 的滚轮滑行 / 带 key 容器布局后落位补丁与上游夹取合并（`ui/wheel.go` 同时保留 `wheelIn` 与 `key`），应用列表/播放栏滚轮行为测试通过。 |
| 原生视频接口细节：MF 缓冲改 `VideoLoading \|\| VideoBuffering → VideoReady`；macOS `Duration/Position` 仍按 `retime` 缩放 | 按 beta.15 代码为基重放 fork 补丁；保留 `Duration()/Position()` 的 `e.factor` 换算与 `pending` 期间不 `setRate` 的 fast-start 语义，回归测试通过。 |

### 新特性 / 修复接入判断

| 上游能力或修复 | BiliFM 的处理 |
| --- | --- |
| `ui.VideoEngine`（#4067） | 由框架原生视频链路内部采用，应用侧无需新增接入。 |
| `TextInput.InputMethod(false)`（#3595） | 暂不接入：应用输入框需要中文输入法。 |
| `Placement.SwallowOutside`、`DragStartDistance` / `DragLook`、`List.Toggles`/`ToggleAt` | 暂不接入：弹层继续用现有「点外关闭」语义，列表与拖拽沿用现有交互。 |
| `RefreshCoalesced`（#4076）、`Async.Err` / `AsyncSource.Stale` 等异步改进 | 暂不接入：应用未使用 `ui.Async`，状态更新走现有岛 key / 信号。 |
| `ScrollState.Target`、列表滚动位置修复（#4129 等） | 暂不新增用途：应用滚动由虚拟列表与抽屉观察器管理，现有 `ScrollToRowAt` 兼容补丁保留。 |
| `Tester.Now` / `Texts` / `UnclippedBounds`、`AccessInfo.UnclippedBounds`、`FontMetrics` 的 cap/x-height | 暂不接入：现有测试已按裁剪后边界与固定字体验证，升级后只做上述三处度量适配。 |
| 窗口尺寸限制 / Wayland 滚动 / Flyout FitContent / overlay 退场子节点 / 焦点归还 / D3D11 NV12 超限缩放等修复 | 随框架自动受益（应用窗口、视频窗、弹层、焦点与 Windows 视频链路均直接使用这些路径）。 |

### 其余增量 PR 按调用路径核对

| 路径 | 上游 PR | 应用判断 |
| --- | --- | --- |
| 原生 UI 控件 | #3217、#3598、#3615、#3931、#3997、#4003、#4004、#4010、#4011、#4031、#4035、#4039、#4040、#4044、#4054、#4087、#4092、#4097、#4105、#4108、#4111、#4114、#4129、#4130、#4133、#4147、#4159、#4162、#4163、#4176、#4181、#4186、#4321 | 已有组件随上游采用，按需链接的控件继续按应用调用选择；视频空像素缓冲格式修复等自动受益。 |
| 框架内部（渲染、文本、窗口、视频、平台后端） | #245、#2220、#2237、#3130、#3133、#3166、#3244、#3299、#3307、#3349、#3354、#3377、#3384、#3611、#4002、#4009、#4012、#4015、#4016、#4018、#4019、#4020、#4022、#4023、#4029、#4043、#4051、#4055、#4057、#4066、#4069、#4075、#4079、#4085、#4095、#4099、#4101、#4102、#4113、#4126、#4135、#4154、#4155、#4160、#4166、#4167、#4191、#4206、#4210、#4211、#4212、#4214、#4215、#4219、#4220、#4250、#4316、#4318 | 随框架采用，应用现有 `internal/video`、`internal/view` 与六平台编译门禁覆盖关键路径。 |
| CLI / 打包 / 安装 | #1887、#3286、#3462、#4013、#4025、#4038、#4149、#4165、#4226、#4246、#4258 | 发布继续用框架打包与 `mygo build`，应用不接新 CLI 子命令。 |
| 原生编辑器 | #3283、#3325、#3953、#4045、#4056、#4063、#4064、#4104、#4152、#4158、#4188、#4213、#4231 | 本应用暂不使用原生编辑器，随上游保留。 |
| Markdown / 富文本 | #4052、#4089、#4119、#4141、#4209、#4320、#4325；#4017、#4171、#4193、#4197、#4199 | 本应用暂不使用对应控件，随上游保留。 |
| 插件 / 示例 / 音频 | #1244、#3617、#3927、#4034、#4053、#4157、#4207、#4208、#4232；#4032、#4049、#4068；#4026、#4109、#4170 | 保留现有依赖范围，应用音频继续走 `internal/media` 的 DASH 解码与变速链路。 |
| 文档与站点素材 | #1246、#2372、#2400、#2485、#3008、#3262、#3293、#3308、#3313、#3316、#3322、#3371、#3372、#3386、#3387、#3390、#3391、#3407、#3409、#3410、#3411、#3412、#3413、#3414、#3415、#3416、#3417、#3586、#3595、#3613、#3747、#3823、#3930、#4001、#4005、#4014、#4021、#4024、#4036、#4041、#4046、#4047、#4048、#4058、#4059、#4065、#4067、#4073、#4074、#4076、#4078、#4080、#4093、#4094、#4103、#4106、#4110、#4112、#4116、#4117、#4121、#4124、#4125、#4127、#4128、#4142、#4145、#4153、#4164、#4168、#4169、#4174、#4175、#4184、#4189、#4198、#4201、#4202、#4203、#4205、#4216、#4218、#4221、#4225、#4227、#4236、#4259、#4272、#4324 | 随框架文档更新，不影响应用代码。 |

验证：`./check.sh fast` 与 `./check.sh`（vet + 全量测试 + linux/windows/darwin ×
amd64/arm64 六平台编译）均全部通过；测试计时与完整 log 见 `.pending-bugs.md` 的
2026-12-23 升级节。fork 干净 beta.15 的 4 个既有测试失败（drag-select 短列表、
span padding/radius、table row height/rows）与本补丁线无关，已在 `MYGO_PATCHES.md` 记录。
