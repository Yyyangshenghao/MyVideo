# MyVideo 设计系统

> 基底：下方第 1–9 节是原样引入的 Spotify 网页端设计分析（来自 VoltAgent/awesome-design-md，MIT）。
> **本节是 MyVideo 的改写，与下文冲突时以本节为准。** 界面代码在 `internal/app`，主题 token 在 `internal/app/theme.go`。

## 0. MyVideo 改写

### 产品与原则
- 一个人用的桌面看片客户端：从虎牙 / B 站 / 抖音里挑一个直播间或视频，尽快看上。界面只为"挑"和"看"服务。
- **封面是唯一的颜色来源。** UI 本身全是无彩色的炭灰阶梯；不引入品牌绿，也不再加第二个品牌色。
- **唯一的信号色是直播红点**（`live` #FF4D5E），只出现在"正在直播"的热度角标上，像演播室的 tally 灯。不用于按钮、选中态或装饰。
- **按钮只用图标，不写字**：34px 圆形 `iconPill`（`theme.go`），名称放悬停提示和无障碍标签。主要操作近白底、近黑图标；次要操作炭灰底；已赞 / 已收藏 / 已关注这类"已做"状态也用近白底。
- 卡片没有底色、边框和阴影：封面本身就是卡片，悬停时整卡出现 `surface-hover` 底色。
- 力气只花在一处：左上角平台切换 + 大封面网格。其余保持克制。

### 颜色 token（`theme.go` 一一对应）
| token | 值 | mygo Theme 字段 / 用途 |
|---|---|---|
| canvas | `#121212` | Background：窗口底色 |
| sidebar | `#000000` | 播放器底色 |
| surface | `#1F1F1F` | Surface：输入框、次要按钮 |
| surface-hover | `#2A2A2A` | SurfaceHover：卡片 / 行悬停 |
| surface-pressed | `#333333` | SurfacePressed：按下、选中行 |
| hairline | `#2E2E2E` | Border：只在必须分隔时用 |
| ink | `#F5F5F5` | Text |
| ink-muted | `#A7A7A7` | TextMuted：作者、时间、计数 |
| primary | `#F5F5F5` / hover `#FFFFFF` / pressed `#D6D6D6` | Accent：主按钮、选中、开关、滑块 |
| on-primary | `#121212` | AccentText |
| live | `#FF4D5E` | 只给直播红点 |
| danger | `#F3727F` | Danger（Spotify negative red） |
| warning | `#FFA42B` | Warning |
| scrim | `rgba(0,0,0,0.62)` | 弹窗遮罩、封面角标底 |

### 字体
- 用系统字体（macOS 上是苹方 / SF），不内嵌字体；中文界面不做全大写、不加字距。
- 字重只用 700 / 400 两档（Spotify 的粗细二分）。
- 字号阶梯（DIP）：页面标题 22/700 · 卡片标题 14/700 · 正文 13/400 · 元信息 12/400 · 角标 11/700。
- 数字（时长、热度、进度）开 `tnum` 等宽数字。

### 形状与间距
- 8 的倍数间距；主题 Spacing 4、Radius 8。
- 按钮、搜索框、筛选标签：胶囊（radius ≥ 高度一半）。
- 封面 radius 8，弹窗 radius 14，头像圆形。
- 阴影只给浮层（弹窗、菜单）：`0 8 24 rgba(0,0,0,0.5)`。

### 布局
```
┌───────────────────────────────────────────────────────┐
│ ● ● ●  (哔 哔哩哔哩 ⌄)  视频 影视 直播 我的 搜索      (头像) │  52px 标题行，可拖动窗口
│ (推荐) (热门) (排行榜) …                ← 该组的页面胶囊   │  44px，高度恒定
│ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐          │
│ │ 封面  │ │      │ │      │ │      │ │      │          │
│ └──────┘ └──────┘ └──────┘ └──────┘ └──────┘          │
│ 标题 14/700                                            │
│ 作者 12/400 灰                                         │
└───────────────────────────────────────────────────────┘
                     canvas #121212，无侧栏
```
- 只按**平台**区分，不再按"直播 / 视频"分组。左上角是平台胶囊（首字圆标 + 平台名 15/700 + ⌄），点开是浮层菜单：只列启用的平台（圆标 / 账号头像 + 名称 + 「直播 · 视频」能力说明，当前项打勾），底部分隔线下是「设置…」（右侧灰字 ⌘,）。每项右侧灰字标快捷键：按菜单顺序 ⌘1–⌘9（Windows/Linux 为 Ctrl+1–9）直接切换；Esc 关闭菜单或「设置」。上次选的平台记在 `settings.json`。
- 顶栏（`browser.go` 的 `topBar`）结构恒定：切换页面 / 分组时只有标签下划线横向滑动、下面的内容换掉，顶栏本身不增减行、不变高，为以后「固定 / 隐藏顶栏」留好单一高度（`titleBarH` 52 + `subBarH` 44）。
  - 52px 标题行：平台胶囊右边直接是一级标签（16 号字，每个标签按 700 字重预留宽度，选中只换字重不挤动邻居；选中 ink 700 + 16×3 近白短线贴行底滑动，其余 ink-muted）。页面多的平台（B 站、抖音，`vod.Feed.Group` 有值）一级是「视频 · 影视 · 直播 · 我的 · 搜索」分组；只有直播的平台（虎牙）直接是「推荐 / 关注 / 历史 / 分区」，没有第二行。
  - 分组平台的第二行固定 44px：该组的胶囊（选中原地变近白底，不滑动；按下缩到 0.94；推荐 / 热门…；直播组里简写为推荐 / 关注 / 分区），换组时新旧胶囊原地交叉淡入；只有一页的组（搜索）这一行留空但不收起。只含需登录列表的组（我的）排在最后；切回某组时回到该组上次看的页。
- 顶栏右侧是关注、观看记录、播放窗口和当前平台账号：已登录显示头像，点开「我的」；未登录显示人像图标按钮，点击扫码。顶栏没有搜索框，搜索在各平台的「搜索」标签里。
- 「我的」（`mine.go`）是锚在头像下方的浮层（宽 264，样式同平台菜单）：顶部 44px 头像（右下角平台 logo）+ 昵称 15/700 + 「平台名 · 大会员」12 灰；分隔线下是当前平台只有登录才有的页面（需登录的视频列表，以及直播关注 / 历史），每行 18px 灰色线性图标 + 名称 14，当前页加粗打勾，点击直接跳过去；再下面是「设置…」（右侧灰字 ⌘,）和「退出登录」。Esc 或点外面关闭。
- 「设置」（`settings.go`、`settingsplatform.go`）⌘,（Ctrl+,）开关，入口在平台菜单和「我的」底部（两处都打开当前平台的页），托盘打开「播放」：居中弹窗，随窗口变大（约窗口 86%，最小 720×480、最大 1080×780，且离窗口边至少 24px；radius 14，点遮罩或 Esc 关闭）。左侧 220px canvas 底的导航（标题「设置」17/700，可滚动）分两组，组名 12/700 灰：「通用」是「播放」「弹幕」「外观」「全局快捷键」「关于」（图标 + 名称）；「平台」每个平台一行（20px 平台 logo + 名称，右侧灰字「未登录 / 已关闭」，已登录显示 18px 头像）。行 36px，选中 `surface-pressed` 底、ink 700，其余 ink-muted。右侧通用分区是标题 22/700 + 说明 12 灰；内容行最宽 760（再宽名称和控件就离太远），按小组排（组名 12/700 灰），滚动条走卡片右缘留白；关闭按钮浮在卡片右上角距边 12px：28px 圆、16px ×，平时 ink-muted 无底，悬停 `surface-hover` 底并提亮。再开时回到上次的分区或平台页。
- 「设置 › 播放」：开关「点击就新开窗口」（默认关，存 `settings.json` 的 `multiWindow`）。关着时，凡是点了会去播放的地方（封面卡片、关注 / 观看记录浮层的行、打开房间号、播放窗口里的选集 / 相关 / 作者作品）都在最近在前的播放窗口里换着看（统一走 `play.go` 的 `playOnClick`）——新窗口开在旧窗口的位置和大小上（最大化 / 全屏也照旧），旧的关掉；⌘ 点击（Ctrl 点击）或鼠标中键总是新开窗口。已在播的同一个直播间 / 视频只是调到最前；抖音刷视频仍是每个平台一个窗口。
- 「设置 › 播放」其余各行同一种 `settingRow`（名称 14/700 + 说明 12 灰，右侧开关或 chip）：「菜单栏图标」（Windows/Linux 叫「托盘图标」，默认关）、「视频播完后」（连播合集 / 合集和推荐 / 停止）、「后台直播省流」（默认关）。分组为「窗口」「视频」「直播」；各平台的清晰度不在这里，在各自的平台页。全部存 `settings.json`。
- 「设置 › 弹幕」：「默认显示弹幕」开关，「不透明度 / 字号 / 滚动速度 / 显示区域」四个 chip 行，「合并重复弹幕」开关（5 秒内相同内容只显示一条）；「屏蔽词」右侧是 180 宽胶囊输入框（回车添加），下面一行行排开已加的词：26 高胶囊、`surface-pressed` 底（悬停 `surface-hover`）、词 12 + 灰色 ×，点了移除；`/正则/` 照原样显示。
- 「设置 › 关于」（`about.go`）：首行「MyVideo 版本号」；下面每行右侧都是 34px 图标按钮（名称在提示里）：诊断信息（复制、打开日志文件夹）、图片缓存（清空）、设置备份（导出、导入）、数据文件夹（打开，路径里的家目录写成 ~）。
- 菜单栏 / 托盘图标（`tray.go`）是 32×32 模板图（圆角屏幕里一个播放标），macOS 按菜单栏着色；菜单：打开 MyVideo；「关注的直播（N）」下按热度最多 10 个（主播名、副标题是直播标题、角标是平台，点开直播间）；「播放窗口（N）」下全部暂停 / 继续、全部静音 / 取消；设置…；退出 MyVideo。
- 提示条（`toast.go`）：浏览窗口底部居中 28px 处，近白底（`Inverse`）近黑 13/700 字，胶囊、浮层阴影，最多两行、最宽 520，2.5 秒后消失，不接收点击。只用来回应不在当前页留下结果的操作：打开链接的过程和失败、⌘L 剪贴板里没有链接、⇧⌘F 没输入词、复制诊断信息、清空缓存、导入 / 导出设置。
- 「设置 › 平台 › 某平台」：顶部是 56px 平台 logo（已登录右下角叠头像）、名称 22/700、「能力 · 登录状态」12 灰，右侧扫码登录（近白主按钮）/ 退出图标按钮和启用开关（最后一个启用的平台开关置灰），下面 1px `hairline`。再往下按能力分组：有直播的「直播 › 默认清晰度」、有视频的「视频 › 默认清晰度」、推荐能过滤的（抖音）「推荐 › 推荐过滤」。新平台或某平台独有的设置项只需在 `settingsplatform.go` 的 `platformSettings` 加一条（组名 + 能力判断 + 行），平台有这项能力就自动出现。关掉的平台不出现在切换菜单里，至少留一个；启用状态存 `settings.json`。关掉的平台不启动后台（如抖音的隐藏网页），重新启用、切过去或登录时才启动。
- 封面卡片：悬停时整卡 `surface-hover` 底，封面在圆角裁切内放大到 1.04（240ms），中央淡入 44px 近白播放圆。
- 直播卡（`browser.go` 的 `roomCard`）：与视频卡同一套——封面底部压黑色渐变，上面左边是在播的红点 + 热度（12/700 白字 tnum），下播是「未开播」（封面再压 50% 黑、标题转灰）；右边是分区名（12/400 白字，分区页里不显示）。封面上不放 scrim 小角标。右上是关注标记——特别关注是近白底近黑实心星，已关注是 scrim 底白色实心心，没关注不标（「关注」页里只标特别关注）。封面下留 10px 再接头像 + 标题 / 主播名。
- 直播「关注 / 历史」分三段：特别关注 / 直播中 / 未开播（标题 16/700 + 「N 位主播」12 灰），段内保持接口顺序，空段不显示。
- 视频卡封面底部 42% 压一层黑色渐变（0→0.66），上面左边是播放量、弹幕数（15px 线性图标 + 12/400 白字），右边是时长；不再用小黑底角标。B 站视频的作者名前加描边小字「UP」。
- 排行榜（`Feed.Ranked`）封面左上角是名次：前三名近白底 14/700，其余 scrim 底 12/700——仍不加颜色。
- 番剧 / 影视（`Feed.Poster`）用 3:4 竖版海报，最小列宽 156；右下角大号评分，右上角近白「独家 / 会员」标签，下面一行标题、一行更新进度。
- UP 主页（`authorpage.go`）：左上圆形返回，下面 208px 横幅（radius 14）：有空间头图用头图，没有就用模糊头像；底部渐变上是 92px 头像（3px 白描边）、名字 24/700 + 描边 LV 等级、盾牌图标 + 认证 13、签名 13 最多两行；右侧粉丝 / 关注 / 获赞 数字 18/700 在上、标签灰字在下（资料读取中是半透明灰条），最右是关注按钮（同「简介」作者行：未关注近白底 +人，已关注炭灰底 ✓人；未登录打开扫码；成功后粉丝数 ±1 并提示）。横幅下一行「作品 N」（B 站「投稿」）16/700 + 灰色计数，右侧 `sortSwitch`「最新 · 最热」：B 站最热用平台的最多播放，抖音按已读到的作品（最多续读到 60 个）点赞数排序。抖音作品用 9:16 竖版卡片（左上「置顶」），B 站 16:9。
- 「我的」分组（`minepages.go`，`vod.Feed` 的 Portrait / Timeline / Queue / Folders 决定版式）：账号头在顶栏下方、页面内容最上面（属于页面，随「我的」淡入，不改顶栏；从中打开 UP 主页时不显示）：60px 圆头像、昵称 18/700 + 描边 LV + 近白「大会员」、签名 12 灰，右侧 关注 / 粉丝 / 获赞 /（B 站）硬币 / 投稿或作品，数字 17/700 tnum 在上、标签 12 灰在下；资料读取中是灰色骨架。各菜单：
  - B 站「历史」：时间线，按 今天 / 昨天 / 近一周 / 一个月内 / 更早 分段（标题 16/700 + 「N 个视频」12 灰，段只往前不重复）；封面底边 3px 进度条（白 22% 轨道 + 近白填充），右下「看到 / 总长」，看完的左上「已看完」角标；署名行右侧是观看时刻。
  - B 站「稍后再看」：「待看 · N 个视频」下的序号行（112 高，序号 14/700 灰 + 168 宽封面 + 标题两行 / UP / 播放·弹幕·发布时间），悬停整行 surface-hover 并淡入右侧垃圾桶图标按钮，点了先从列表拿掉再请求，失败放回并提示。
  - 收藏：收藏夹书架（最小列宽 200），封面上方两道错开的浅边像一叠，右下数量，下面名称 14/700（私密加锁）+「N 个内容 · 公开 / 私密」；点开后顶部是返回按钮 + 收藏夹名 18/700 + 数量，Esc 返回。抖音的收藏顶部多一个「全部视频 / 收藏夹」分段胶囊（选中近白底）。
  - 抖音「作品 / 喜欢 / 收藏 / 历史 / 稍后再看」：9:16 竖版封面（最小列宽 168），底部渐变上左边心形 + 获赞数、右边时长，置顶作品左上近白「置顶」，下面两行标题 13/700 + 作者 12 灰。
- 抖音的两级导航：「视频 · 精选 · 直播 · 我的」——视频是推荐（刷视频）/ 关注，精选是全部 / 游戏 / 二次元 / 影视 / 知识 / 美食 / 生活vlog，直播是推荐 / 关注 / 分区，我的是作品 / 喜欢 / 收藏 / 历史 / 稍后再看。
- 抖音刷视频页右侧是抖音式互动栏（`actionrail.go`，照 MyDouyin），跟控制条一起淡入淡出（淡入时上浮 8px）：50px 头像（2px 白描边）底部正中压 22px 抖音红「+」关注（1.5px 白描边），下面点赞 / 评论 / 收藏 / 分享：34px 实心白图标（画面高不足 680 时 28px、间距 8），无底圆，悬停出现 50px 灰色 20% 软圆，按下图标缩到 0.88；下面 14/600 白 90% 计数带深色投影。**例外**：已赞的心用抖音红 `#FE2C55`、已收藏的星用 `#FFB802`，只在抖音页出现。点赞先变色再请求，失败回滚；评论打开侧栏「评论」，评论已打开时再点收起侧栏；分享复制视频链接。
- 抖音刷视频页左下角是抖音式文案（`caption.go`，照 MyDouyin），跟控制条一起淡入淡出：整条压一层自带的黑色渐变（0→0.55），「@作者」16/700（悬停下划线，点开侧栏作者页）+「· 3小时前」12.5 白 60%，下面文案 14 白 88%，`#话题` 抖音黄 `#F1C941`、`@某人` 纯白，默认两行，点击展开 / 收起；右侧让出互动栏，底边停在控制条上方。浏览窗口里的刷视频页是圆角 12 的卡片，上下左右各留 16px（不贴着顶栏），侧栏与卡片顶边对齐；独立刷视频窗口和全屏时铺满。顶栏不再重复标题和作者，只留「N / M」。翻页中的相邻封面也带同样的文案。
- 抖音刷视频页控制条全屏按钮左侧只有一个叠窗图标「在独立窗口中播放」：把推荐整页移到独立窗口，从当前进度接着播，侧栏开关照搬页面里的状态；窗口首次 560×860，之后记住上次的位置和大小（`StateKey: swipe-window`）。标题栏右侧只有「放回主窗口」（房子图标：关掉独立窗口、主窗口调到最前）和「置顶」。主窗口原处显示「正在独立窗口中刷视频」空状态 + 「切到刷视频窗口」按钮；独立窗口不论怎么关，主窗口都从窗口刷到的那条、那个进度接着播。滚轮 / 触控板一个手势只翻一条：同一手势（间隔 < 180ms）里多余的刻度和惯性被丢弃，连续转滚轮每 600ms 最多翻一条。
- **例外**：B 站播放窗口带一点 B 站粉 `#FB7299`（hover `#FC8BAB`、按下 `#E3628A`，`actionrail.go` 的 `colBiliPink`），只用在：已点赞 / 已投币 / 已收藏的圆底（白图标）和长按三连的填充、投币弹窗（选中卡片描边、亮起的硬币、确认按钮）、侧栏标签下的短线、评论里的搜索词链接。其它地方仍是无彩色。
- 播放器侧栏（所有播放窗口，照 MyDouyin 评论面板，`videoside.go`）：画面旁一张圆角 12 的浮动卡片（`#181818` 底），离窗口边 16px；窗口放不下「画面 360 + 侧栏」时盖在画面上。从右侧滑入（180ms）；拖动窗口大小时（直到尺寸停住 0.4 秒，`resizeHold`）画面和侧栏都直接跟随窗口，不做滑动，否则拖动的每一步都会让侧栏拖在后面晃。左边缘可拖宽（300–720，双击复原，存 `settings.json` 的 `sideWidth`），默认按窗口宽 340 / 380 / 420。顶部一行标签：13.5 号字，选中纯白 700，其余 ink-muted 500；选中项下方 14×2 短线滑过去（抖音窗口抖音红，其它窗口近白）；右端圆形 × 关闭。普通窗口是「简介 / 选集 / 评论 N / 相关」，抖音刷视频是「评论 N / 选集 / 相关推荐」（不显示简介）。
- 侧栏「选集」：「分P」「合集」各有标题 15/700 + faint 数量（合集名 12 灰字在下）。分P 行：28px 圆角方块序号（`surface` 底、灰色 tnum 数字），正在播放的方块变近白底 + 播放图标；标题 13 最多两行，右侧 faint 时长；当前行 `surface` 底、标题 ink 700，悬停 `surface-hover`。合集行：112×63 缩略图（右下时长角标，悬停放大）+ 标题两行 + faint 播放量；当前项缩略图压 scrim 和近白播放圆，下面写「正在播放」。只有一个分P且没有合集时不显示「选集」标签（视频读出来之前也不显示），停在它上面时回到「简介」。
- 播放器侧栏「简介」（`videoside.go`，照 Bili.Copilot）：标题 17/700（与简介重复时最多 3 行），下面一行灰色元信息（15px 播放 / 弹幕图标 + 计数 12、「12-9 发布」）→ 作者行（42px 头像、名字 14/700、「31.5万 粉丝 · 24 个作品」12 灰，悬停 `surface-hover`，点开作者页；右侧关注按钮：未关注近白底 +人，已关注炭灰底 ✓人——这里例外，「去做」的关注用近白，和 B 站一致）→ 操作栏：点赞 / 投币 / 收藏 / 分享等分四列，44px 圆（`surface` 底，已做近白底）+ 下面计数 12 灰（已做 ink 700），按下图标缩 0.88；**长按点赞 0.8 秒一键三连**，圆从底部充满；点投币打开投币弹窗（`coin.go`，照 B 站）：压 62% 黑，中间 380 宽、radius 16 的 `#181818` 面板——「给 UP 主投币」17/700 + 灰字「每个视频最多投 2 枚 · 余额 N」（已投过写「已投 1 枚，还能再投 1 枚」），右上 ×；两张并排选择卡「1 枚 / 2 枚」（132 高、radius 12、`surface` 底，硬币画成圆里一个「币」，选中卡 1.5px 近白描边 + 硬币变近白底；超过上限或余额不足的卡变淡并写原因），下面「同时点赞」开关（默认开，已赞时不显示）和右侧 44px 近白 ✓ 确认；按 1 / 2 选择、回车确认、Esc 关闭；已投满 2 枚时只提示不打开；分享复制链接；未登录也照常显示，按下打开扫码登录 → `surface` 简介卡（radius 12，正文 13 行高 1.65，超过 4 行折叠，底部居中 ⌄ / ⌃ 展开收起，话题标签在展开后或短简介时显示）。不再用 7 格数据卡（评论数写在标签上）。
- 侧栏「相关」：136×76 缩略图（radius 8，右下时长角标）+ 标题 13/700 两行，底部对齐「UP」小标 + 作者 12 灰、播放 / 弹幕图标计数 11 灰；行悬停 `surface-hover`、radius 10。
- 侧栏「评论」（`comments.go`，排版照 Threads）：每个楼一块，不用卡片和色块，楼与楼之间一条白 7% 的 1px 细线。顶部一行：左边是平台建议的搜索词（抖音「🔍 大家都在搜：词」，13 号，提示 faint、词用链接色，悬停白 6% 底，点击在浏览窗口里搜它），右边「最热 · 最新」（`sortSwitch`），总数写在标签上。正文里平台标出的搜索词（抖音、B 站的 🔍 词）用链接色 + 行尾小放大镜，点击同样去搜索；链接色在抖音窗口是 `#F9CC66`，其它窗口按无彩色规则用 ink-muted，悬停变 ink。每条评论左右 16px、上下 16px：36px 圆头像**顶端与名字齐平**，右侧依次是同一行的名字 14/600 白（悬停下划线，点开作者页）、faint 13 的「相对时间 · 属地」和「作者 / 置顶」小标 → 正文 15 行高 1.5、`@某人` 加粗，抖音 `[赞]` / B 站 `[doge]` 这类表情画成行内小图（字号 1.3 倍宽）→ 图片和表情包（单张 160、多张 96，圆角 12，保持比例）→ 正文下方左对齐的操作行：♡ 赞数、登录后再加回复图标 + 回复数（17px 图标 + 13 号字，ink-muted，悬停变亮并出现白 6% 胶囊底）。楼中楼的 28px 头像与主评论正文左对齐（64px），名字、正文与主评论同号。楼中楼照 Threads 排：直接回复主评论的是一级回复（28px 头像，与主评论正文对齐）。一级回复下面的整段对话（回复它的、以及回复这些回复的）**不再缩进**，排在它同一列、同样大小的头像，按对话顺序：每条在它回复的那条后面（按平台给的被回复 ID，抖音 `reply_to_reply_id`、B 站 `parent`；没有就按「▸ 名字」找前面最近的那人），同一条的几个回复之间按时间；上下相邻的头像之间用一段竖线相连（离头像各留 4px），直接回复紧挨在上面那条的省掉「▸ 名字」，否则用 ▸ 接名字。主评论的竖线只在一级回复处分出圆角弯进头像（最后一条处就此结束），经过对话里的回复时只从旁边穿过。线用不透明的 `#383838`（侧栏 `#181818` 上白 14% 的颜色），分叉处重叠也不会变亮。一级回复下的对话默认整段收起，成一行「查看 N 条回复」：叠 3 个 20px 小头像，第一个正对竖线，竖线连下来；每点一次原地多显示 3 条（`subBatch`），这一行随之变成「另有 N 条回复」，不会一次全部展开、把后面的一级回复挤到很远。楼的「展开」每次多显示 5 条一级回复，不算它们下面的对话，所以不会把别人之间的来回一起展开。自己回复了某段对话里的人，那段对话自动展开，好看到自己的回复。主评论头像下有一条白 14% 的 1.5px 竖线，经过各条回复，在最后一条回复（或「展开 N 条回复 / 展开」那行）处圆角弯进去。「展开 N 条回复 / 展开」13/600 灰字（悬停变亮），每次 5 条，展开时竖线像在往下长：新出现的每一行按顺序把自己那段线从上往下画出来（每行 45ms，`lineStep`，下一行等上一行画完；一次出现很多行时最多排 6 个节拍，再多的一起出现），经过头像时弯进去；线到达头像时这一行的内容才淡入上浮（6px，150ms）。只有用户点开的行才这样长出来：刚加载的列表、预览里的「查看 N 条回复」、打开回复框时下面的「展开」都直接画好。原来停在某行的线要接着往下走时，先把这段延长线画出来；下面的「查看/另有 N 条回复」「展开」最后才连上。行本身不做位移动画，线不会断开。一旦展开就不再收起；读取中写「载入中…」。首屏骨架行，滚到底自动续页。点图片、表情包或行内表情打开图片查看器（`picviewer.go`）：窗口压 78% 黑，中间圆角 14 的深色面板，顶行「N / M」+ 复制链接 / 浏览器打开 / 关闭图标，图片按窗口放大（小表情至少放到 160），多张时两侧圆形 ‹ ›，← → 切换，Esc 或点外面关闭。输入区：顶部 1px 白 6% 分隔，`surface` 底、圆角 10、40 高的输入条（占位「善语结善缘，恶言伤人心」），发送按钮在条内右端；未登录写「登录后发表评论」+ 右侧登录图标按钮。点某条的回复：底部输入区消失，同一个输入条（Match + Fly）飞到被回复那条的正下方并获得焦点，占位「回复 @名字」，条内多一个 ×；回复主评论时与回复头像对齐，回复某条回复时与那条的正文对齐，并从被回复人的头像下方画出一根 `#626262`（侧栏上白 32% 的颜色）的线弯进输入条（飞行开始 120ms 后、320ms 画完），表示回复会挂在他下面。Esc、× 或发送成功后输入条飞回底部；被回复的楼不在列表里了（重读或换排序）也退回底部。回复的草稿和底部评论的草稿分开存：底部写了一半的话不会带进回复框；换一个回复对象时回复框清空。发送途中发送按钮变灰，回车和再点都不会重复发送；结果回来时只清空发出去的那份草稿，若已滑到别的视频或改了回复对象，就不动当前的输入。
- 点作者头像（互动栏头像、「简介」作者行）先在播放器侧栏里打开作者主页，取代分段标签：顶部圆形 ‹ 回到标签、↗ 进浏览页的作者页；112px 头图（无头图用模糊头像）压 56px 白描边头像 + 名字，下面签名（最多 3 行）、`surface` 数据卡（粉丝 / 关注 / 获赞 / 作品），再是作品网格——抖音竖版 3:4 三列，B 站 16:9 两列带标题，滚到底自动续页；点作品按作者的作品列表播放。同一作者再点一次头像收起侧栏。
- 首屏加载用骨架卡片（封面块 + 两条文字块，`surface` 色，静止不闪），不用居中转圈；翻页加载仍在网格末尾转圈。
- 卡片网格：最小列宽 232、间距 8、左右内边距 16；**行高按实际列宽算**（封面 16:9 + 文字区），窗口多宽都不裁卡片、不留大缝。网格顶部 14px 渐隐，滚上去的内容淡入标签栏下方而不是被硬切。
- 子页面（分区里的房间、作者主页）左上角是圆形返回按钮：`surface` 底、只有 ‹ 图标，去处写在悬停提示里。二级分区是横向小卡片（最小列宽 184、高 64、`surface` 底 radius 10，悬停 `surface-hover`）：左侧 44px 圆角图标、右侧名称 13/700，悬停时图标放大到 1.08；进入分区后标题前带 32px 分区图标。
- 每个平台的页面标签最后都有「搜索」（B 站、抖音是一级标签，虎牙是最后一个胶囊），各搜各的平台（`searches.go`）；⌘F / ⌘K 从任意页跳到这里并聚焦搜索框（从直播页进来搜直播，从视频页进来搜视频）。页内第一行：44 高胶囊搜索框（15 号字，随宽度伸缩、最宽 560，占位「搜索哔哩哔哩视频，或粘贴链接」/「搜索虎牙直播间或房间号」，粘贴链接直接打开），右边是结果类型标签（`wordSwitch` 15 号，见下条「搜索标签」）；最右是直播纯数字时的「→」主按钮（打开房间）。没有全平台搜索。第二行（有记录时）：faint 12/700「最近」+ 本平台该类的搜索记录胶囊（30 高，`surface` 底 13 字，最宽 220 省略；当前那条近白底 700；悬停 / 选中时右侧出现 20px 圆形 ×，点了删除），末尾 faint 垃圾桶「清空搜索记录」。下面是当前那条的结果；什么都没搜过时是搜索空状态。记录按平台 + 视频 / 直播分开，最新在前、同词去重、每类最多 12 条，存数据目录的 `searches.json`（数据，不进 `settings.json`）；结果在本次运行内缓存，切走再回来、点旧记录都直接显示当时的结果，回车同一个词才重新搜，⌘R 重读当前结果；重启后不恢复上次的结果，进「搜索」先看到发现页（记录胶囊仍在）。⌘[ 回到进搜索前的页面。
- B 站、抖音的「搜索」（`searchaids.go`，`vod.HotSearcher` / `vod.Suggester`）：没在看哪条结果时是发现页——左边「大家都在看」（16/700 + 「平台名 · 列表名」12 灰，右侧 → 图标按钮进该列表页），下面是该平台「热门」（没有就取第一个不需登录的 16:9 列表，抖音是精选「全部」）的封面网格，与列表页共用缓存；右边 320 宽热搜卡（`surface` 底 radius 12，标题行趋势图标 + 「平台名热搜」15/700 + 刷新图标按钮，列表在卡内单独滚动）：每行 38 高（悬停 `surface-hover`，radius 8），名次 22px 方块（前三近白底近黑 13/700、词 700；其余 faint 数字；抖音置顶词用图钉）、词 13、热度 11 灰（`count`，B 站无热度不显示）；点一行按当前「视频 / 直播」搜该词。热搜 10 分钟内不重取，失败 30 秒后可重试。离开「搜索」再回来，搜索框显示正在显示结果的那个词（不是清空，也不是上次打了一半的字）。「最近」行首是带趋势图标的「热搜」胶囊（选中＝正在看发现页），点了回发现页、记录保留。热词提示：搜索框为空时占位改成「大家都在搜：热词」，在热搜前 10 个里每 6 秒换一个，空框直接回车就搜这个词（热搜没取到时仍是原占位）。联想：搜索框聚焦且有输入时，框下 6px 弹出同宽浮层（`ui.Overlay` 贴在搜索框下，`surface` 底、hairline 边、radius 14、浮层阴影）：先是含该词的搜索记录（时钟图标，最多 3 条），再是平台联想（放大镜图标），共最多 10 行，每行 36 高，已输入的前缀灰、补全部分 ink 700；停止输入 250ms 后取。↑↓ 选中（`surface-hover` 底），回车搜选中项（未选则搜输入的词），点击直接搜（`KeepFocus`，按下不抢焦点），Esc 收起到词变化为止，失焦即收起。
- 搜索标签（`searchtabs.go`，B 站、抖音）：搜索框右边是 `wordSwitch`（15 号，每个词按 700 字重预留宽度，选中只换字重不挤动邻居；`sortSwitch` 同样如此）「综合 · 视频 · 番剧影视 · 直播 · 用户」（抖音没有番剧影视；平台有 `vod.SeasonSearcher` 才有番剧影视、有 `vod.UserSearcher` 才有用户），一个词在各标签间共用：切到直播用当前视频搜索词搜直播间，从直播切回用直播的词。综合：照平台自己的排序（B 站 `search/all/v2`，抖音网页综合 `general/search/single`；`vod.TopSearcher`），平台把什么顶在视频上面就显示什么、按它的顺序，我们不自己猜「最佳匹配」——同名小号不会被顶上来：UP主卡（宽度随内容，不撑满整行：64 圆头像、名字 18/700、在播时名字旁「直播中」徽标可点进直播间，「N粉丝 · N个视频　认证说明」13 灰，悬停 `surface-hover`，点整块进作者页）+ 下面一行他的视频（综合给的不够一行时用他主页最新投稿补满）；下方视频网格不再重复顶部已出现的视频；番剧影视卡（宽屏两张一行：132 宽 3:4 海报 + 角标「大会员」，右侧类型小框「电视剧/番剧」+ 标题 17/700、「类型 · 日期 · 全N集」12 灰、简介 3 行、底部近白播放圆钮「立即观看」+ 评分 20/700 +「N人评分」，点整张卡播放）；正在直播的房间一行。顶部卡片先于视频读完再一起出现（读取中是骨架），不会把视频往下挤；平台什么都没顶上时综合就是视频网格；有顶部卡片时视频前加「视频」16/700 标题，随滚动续页。抖音综合目前只有博主卡（搜博主名就顶出该博主 + 他的作品），和下面的视频来自同一次请求（`dyvod.general` 让 SearchTop 与 Search 首页共用），不为卡片多发请求。视频标签：结果上方一行两个 `sortSwitch`，排序（B 站 综合排序 / 最多播放 / 最新发布 / 最多弹幕 / 最多收藏；抖音 综合排序 / 最多点赞 / 最新发布）| 时长（B 站 全部 / 10分钟以下 / 10-30 / 30-60 / 60分钟以上；抖音 全部 / 1分钟以下 / 1-5 / 5分钟以上），1px 竖线隔开；筛选按平台记住，每种组合的结果在本次运行内各自缓存。番剧影视是海报网格；用户是卡片网格（最窄 176）：88 圆头像（在播底部压「直播中」）、名字 14/700、「N粉丝 · N个视频」12 灰，点开在播进直播间、否则作者页。⌘R 只重读当前标签（综合重读全部）。
- 设置的每行悬停 `surface-hover` 底；平台页头和内容之间 1px `hairline` 分隔。
- 「播放窗口」（`windows.go`）不分平台：顶栏搜索框右侧的叠窗图标按钮，右上角近白数字角标是打开的窗口数；⇧⌘P（Ctrl+Shift+P）开关，Esc 关闭。点开是锚在右上的浮层（宽 400，样式同平台菜单）：标题「播放窗口」+ faint 数量，右侧 28px 圆形按钮依次是全部暂停/继续、全部静音、声音独占（开启时近白底：只有最前面的窗口出声，其余自动静音，记在 `settings.json`）、平铺（按主窗口所在屏幕排成网格）、全部关闭。第二行同「观看记录」：「全部 · 直播 · 视频」、平台筛选（有两个以上平台在播时），最右是列表样式切换；标题栏的全部暂停 / 静音 / 平铺 / 关闭只作用于筛出的窗口。下面每个窗口一行，两种样式（存 `settings.json` 的 `windowsDetailed`）：紧凑（浮层宽 400）是平台 logo、标题 13/700 单行、「作者 · 状态」12 灰；详细（浮层宽 480）同观看记录的行——96×54 封面（直播压「● 直播」小标，`mediaThumb`）、标题最多两行、平台小 logo +「作者 · 状态」。右侧都是暂停、静音、关闭；点整行切到该窗口。直播的暂停是断开直播流，继续时重新拉到最新画面。浏览页里嵌着的刷视频页不算窗口。每个播放窗口顶部标题栏右侧有房子图标按钮「回到主窗口」，把主窗口调到最前（隐藏、最小化的也会恢复）。
- 「关注」（`follows.go`）不分平台：顶栏搜索框右侧的心形图标按钮，角标是正在直播的关注数。浮层（宽 420）样式同「播放窗口」：标题「关注」+ faint「N 人在直播」，右侧刷新；第二行左边是 `sortSwitch` 的「全部 · 直播中 · 未开播 · 特别关注」，右边是平台筛选——28px 圆钮「全」和各平台 logo，选中项描边。列表是虚拟列表（`ui.List`）：「全部」下分「特别关注 / 直播中 / 未开播」三段，段标题 12/700 灰 + 数量；直播中按热度排。每行 36px 头像（右下角平台 logo）、主播名 13/700 + 直播红点、标题 12 faint，右侧热度；未开播的头像半透明、名字灰、副标题「未开播 · 上次标题」。右端星标「特别关注」（近白底；非特别关注的行悬停才出现），特别关注的行在星标左边多一个铃铛「开播提醒」（开 / 划掉的铃铛），设为特别关注时默认开启提醒。特别关注是 MyVideo 自己的（不同步到平台），连同名字、头像、提醒开关存 `settings.json` 的 `special`，所以平台列表里读不到时也照样列出。未开播的关注滚到底才一页页读；抖音只能列出正在直播的关注（底部 faint 说明），未登录 / 读取失败的平台也写在底部。每 2 分钟后台读一次各平台的直播中关注（读到第一个未开播为止），打开浮层时超过 30 秒也会重读；开了提醒的特别关注新开播时弹系统通知，点通知打开直播间。B 站、抖音的关注直播由点播账号提供，平台页标签里叫「直播关注」。
- 「观看记录」（`history.go`、`watchlog.go`）不分平台：顶栏时钟图标按钮，浮层同上，标题右侧「清空」（筛选时只清空筛出的）。第二行同「关注」：左边 `sortSwitch` 的「全部 · 直播 · 视频」，右边平台筛选（`platformPicker`，「全」+ 有记录的各平台 logo，只有一个平台时不显示）；筛不出时写「没有符合的记录」。每行 96×54 封面（直播压 scrim「● 直播」小标，视频底部 3px 近白进度条）、标题 13/700 最多两行、平台 logo +「作者 · 时间 · 看到 12:34 / 已看完」；悬停出现删除按钮；点行重新打开，视频从上次位置续播（平台自己没给进度时用本地的，含分P）。记录存 `history.json`，最多 200 条；浏览页里刷到的抖音视频看满 10 秒才记。
- 「全局快捷键」（`hotkeys.go`）在应用后台时也生效：显示/隐藏主窗口 ⌥⇧M、全部暂停/继续 ⌥⇧空格、全部静音 ⌥⇧S（Windows/Linux 写作 Alt+Shift+…）。在「设置 › 全局快捷键」里：每项一行，名称 14/700 + 说明 12 灰（冲突或注册失败时说明变 danger 色），右侧胶囊按键框（`surface-pressed` 底、按键 13/700），点击后变成描边框「按下组合键…」，按下的组合即生效，Esc 取消；必须带 ⌃/⌥/⌘（F 键除外）。后面两个 28px 圆按钮：恢复默认、不使用。存在 `settings.json`。
- 扫码登录卡：二维码下一行灰字说明下一步（「用哔哩哔哩手机 App 扫码登录」「已扫码，请在手机上确认」），最多两行；过期时二维码保留，盖一层 `rgba(18,18,18,0.82)`，中间是刷新图标主按钮。

### 动效（`theme.go` 的 `hoverFade` / `pageEnter` / `menuMotion`）
- 颜色渐变，位移用弹簧（`ui.Snappy`）；尊重系统「减弱动态效果」。
- 悬停底色 140ms 淡入淡出（卡片、胶囊、菜单项），不硬切。
- 封面卡片按下缩到 0.97 再弹回；悬停时中央播放圆从 0.8 弹到 1 并淡入。
- 页面标签：选中的近白底是一块，切换时从旧标签**滑到**新标签，文字颜色 160ms 过渡。视频页与直播页之间用 1px `hairline` 竖线分组。
- 网格、空状态出现时从下方 10px 淡入（220ms）；骨架卡淡出（160ms）与内容交叉，骨架本身仍静止。
- 平台菜单从胶囊下方展开：由 0.97、上移 6px、透明进入（180ms），收起更快（120ms）；胶囊的 ⌄ 同时转 180°。
- 平台圆标：头像没到或取不到时显示首字圆标，不出现空灰圈。
- 空状态：56px `surface` 圆里一个 24px 灰色线性图标（直播 / 视频 / 搜索 / 登录 / 出错），下面一句话，需要时再跟一个胶囊按钮。

### 窗口框（`internal/app/chrome.go`）
- MyVideo 跨平台（macOS / Windows / Linux），核心诉求是**高级**：所有窗口都隐藏系统标题栏，由界面自己画标题栏；阴影、圆角、拖边缩放仍交给系统。
- **macOS**：保留系统红绿灯，放左上角并在标题栏内垂直居中；标题、字标从红绿灯右边开始（`leadingInset`）。
- **Windows / Linux**：隐藏系统按钮，右上角画我们自己的「最小化 / 最大化(还原) / 关闭」：40×30 点击区、8px 圆角、1.4px 细线图标；平时 72% 白，悬停亮成白字 + `rgba(255,255,255,0.1)` 底，**只有关闭悬停时变红**（`#E5484D`）。全屏时不画。
- 浏览窗口：按钮在顶栏最右；macOS 上平台胶囊从红绿灯右边开始。播放窗口：按钮在顶部 HUD 右侧，跟着 HUD 一起淡出；开着侧栏时按钮移到侧栏卡片上方单独一行。
- 在 Mac 上看 Windows/Linux 的样子：`MYVIDEO_WINDOW_CONTROLS=own go tool mygo dev -sign - .`

### 播放窗口（`internal/app/hud.go`）
```
┌──────────────────────────────────────────────┬──────────┐
│ ● ● ●  标题 16/700                 ░渐变 0.72 │ 简介 选集 │
│        作者  P2 分P名  3 / 20                  │ 评论 相关 │
│                                              │          │
│              画面铺满，弹幕在上                 │  侧栏     │
│                                              │  340px   │
│ ░░░░░░░░░░░░░░░░░░░░░░░░░░░░ 渐变 0.78 ░░░░░░ │          │
│ ━━━━━━━━━━━●──────────────────────────────── │          │
│ ▶ ⏮ ⏭  0:02 / 17:18  弹 [发弹幕…]      1080P  倍速  🔊  ◫  ⛶ │
└──────────────────────────────────────────────┴──────────┘
```
- 画面铺到窗口顶，顶部渐变就是标题栏：可拖动窗口，macOS 红绿灯压在左边，Windows/Linux 的自绘按钮在右边并随 HUD 淡出。
- 播放窗口里（控制条和标题栏）所有图标一律 20px（`barIconSize`），按钮 34px 圆、播放键 38px，图标居中；同组图标共用同一外框（如三个弹幕图标的气泡都在 3.5–20.5 × 5–19），附加元素（弹幕设置的齿轮）不超出外框，保证并排时等高对齐。
- 标题和控制条叠在画面上：指针移动或暂停时淡入（180ms，只变透明度），静止 3 秒后淡出，同时隐藏指针；指针停在控制条上、正在输入弹幕、没在播放时一直显示。
- 底部控制栏（`controlbar.go`，直播 / 视频 / 刷视频页共用）只放播放控制；「回到主窗口」「置顶」「截图（S）」「小窗（P）」这类管窗口的按钮放在顶部标题栏右侧（Windows/Linux 在自绘窗口按钮左边），浏览页里嵌着的刷视频页没有。截图存成 PNG 到「图片/MyVideo」并在画面中央闪一下；小窗把窗口缩到屏幕右下角、按画面比例、置顶，再按一次回到原来的位置和大小。
- 进度条（只有视频）通栏，平时 3px，指针移上去 5px 并出现 13px 圆点和上方的时间提示；按下或拖动跳转，松手才 seek；底下压一圈 25% 黑边，亮画面上也看得见。
- 下面一行高 44：左边是「播放什么」——播放/暂停（38px 圆、22px 图标，无底色）、上一条/下一条或下一P、时间（tnum）或「● 直播中 / 已暂停」、线路胶囊（直播）、弹幕开关 + 发弹幕框；右边是「怎么播放」——清晰度、倍速（1.0x 时写「倍速」）用文字胶囊（28 高、13/700，悬停白 16%，展开白 24%），点开是向上弹出的菜单（`surface` 底、radius 12、当前项 700 + 勾），倍速菜单只列常用档（3 / 2 / 1.5 / 1.25 / 1 / 0.75 / 0.5x，超过视频上限的不列），分隔线下是「− 当前倍速 +」一行（28px 圆按钮，按 0.1 档细调，不关菜单），音量（悬停向上弹出竖滑条和百分比）、侧栏 / 刷新、全屏。
- 窗口窄时按顺序让位：发弹幕框 → 倍速 → 线路 → 清晰度 → 弹幕开关；播放、时间、音量、全屏始终在。
- 弹幕开关靠形状区分而不是深浅：开启是近白实心弹幕框（线条镂空），关闭是灰色空心框加一道斜杠；提示写「关闭弹幕（D）/ 开启弹幕（D）」，中央反馈用同一对图标。
- 其余按钮是 34px 圆形图标按钮，全部带提示（写快捷键）；开关类（侧栏、置顶）开时底色 `rgba(255,255,255,0.18)`，关时图标转灰。
- 快捷键：空格 播放/暂停、← → 5 秒、M 静音、F 全屏、D 弹幕；↑ ↓ 在刷视频里是上/下一条，其余是音量 ±10%。输入弹幕时字母键归输入框。按键和点击的结果在画面中央闪一下（64px scrim 圆 + 图标，音量 / 快进 / 弹幕附一行文字），0.7 秒淡出。
- 画面出来之前（读取、缓冲、出错），背景是这个直播间 / 视频的封面：高斯模糊 48、透明度 0.5，再压一层 40% 黑；上面居中是转圈 + 状态，或错误（最多 3 行）+「重试」。不出现纯黑空窗。
- 视频播完（最后一P）且「视频播完后」不是停止时，画面压 scrim，居中是下一个：128×72 封面 + 标题 15/700 两行 + 作者 12 灰，上面「N 秒后播放下一个」13 灰（5 秒），下面一排「立即播放」「取消连播」「重新播放」图标按钮；取消后只留「播放结束」17/700 和重新播放。
- 直播断线时画面上是封面模糊底 + 「连接中断，N 秒后重连（第 K 次）…」，主播下播时写「主播未开播」并在后台等开播，开播自动接上。
- 直播窗口同一套：顶部是标题、主播、平台和红点热度；底部是播放/暂停（暂停即断流，继续时拉到最新画面）、「● 直播中」、线路、弹幕、清晰度、音量、刷新、全屏。

### 文案
- 动作按钮说清楚会发生什么："扫码登录""重新播放""加载更多"。
- 空状态给下一步，不卖萌、不道歉。

---

# Design System Inspired by Spotify

## 1. Visual Theme & Atmosphere

Spotify's web interface is a dark, immersive music player that wraps listeners in a near-black cocoon (`#121212`, `#181818`, `#1f1f1f`) where album art and content become the primary source of color. The design philosophy is "content-first darkness" — the UI recedes into shadow so that music, podcasts, and playlists can glow. Every surface is a shade of charcoal, creating a theater-like environment where the only true color comes from the iconic Spotify Green (`#1ed760`) and the album artwork itself.

The typography uses SpotifyMixUI and SpotifyMixUITitle — proprietary fonts from the CircularSp family (Circular by Lineto, customized for Spotify) with an extensive fallback stack that includes Arabic, Hebrew, Cyrillic, Greek, Devanagari, and CJK fonts, reflecting Spotify's global reach. The type system is compact and functional: 700 (bold) for emphasis and navigation, 600 (semibold) for secondary emphasis, and 400 (regular) for body. Buttons use uppercase with positive letter-spacing (1.4px–2px) for a systematic, label-like quality.

What distinguishes Spotify is its pill-and-circle geometry. Primary buttons use 500px–9999px radius (full pill), circular play buttons use 50% radius, and search inputs are 500px pills. Combined with heavy shadows (`rgba(0,0,0,0.5) 0px 8px 24px`) on elevated elements and a unique inset border-shadow combo (`rgb(18,18,18) 0px 1px 0px, rgb(124,124,124) 0px 0px 0px 1px inset`), the result is an interface that feels like a premium audio device — tactile, rounded, and built for touch.

**Key Characteristics:**
- Near-black immersive dark theme (`#121212`–`#1f1f1f`) — UI disappears behind content
- Spotify Green (`#1ed760`) as singular brand accent — never decorative, always functional
- SpotifyMixUI/CircularSp font family with global script support
- Pill buttons (500px–9999px) and circular controls (50%) — rounded, touch-optimized
- Uppercase button labels with wide letter-spacing (1.4px–2px)
- Heavy shadows on elevated elements (`rgba(0,0,0,0.5) 0px 8px 24px`)
- Semantic colors: negative red (`#f3727f`), warning orange (`#ffa42b`), announcement blue (`#539df5`)
- Album art as the primary color source — the UI is achromatic by design

## 2. Color Palette & Roles

### Primary Brand
- **Spotify Green** (`#1ed760`): Primary brand accent — play buttons, active states, CTAs
- **Near Black** (`#121212`): Deepest background surface
- **Dark Surface** (`#181818`): Cards, containers, elevated surfaces
- **Mid Dark** (`#1f1f1f`): Button backgrounds, interactive surfaces

### Text
- **White** (`#ffffff`): `--text-base`, primary text
- **Silver** (`#b3b3b3`): Secondary text, muted labels, inactive nav
- **Near White** (`#cbcbcb`): Slightly brighter secondary text
- **Light** (`#fdfdfd`): Near-pure white for maximum emphasis

### Semantic
- **Negative Red** (`#f3727f`): `--text-negative`, error states
- **Warning Orange** (`#ffa42b`): `--text-warning`, warning states
- **Announcement Blue** (`#539df5`): `--text-announcement`, info states

### Surface & Border
- **Dark Card** (`#252525`): Elevated card surface
- **Mid Card** (`#272727`): Alternate card surface
- **Border Gray** (`#4d4d4d`): Button borders on dark
- **Light Border** (`#7c7c7c`): Outlined button borders, muted links
- **Separator** (`#b3b3b3`): Divider lines
- **Light Surface** (`#eeeeee`): Light-mode buttons (rare)
- **Spotify Green Border** (`#1db954`): Green accent border variant

### Shadows
- **Heavy** (`rgba(0,0,0,0.5) 0px 8px 24px`): Dialogs, menus, elevated panels
- **Medium** (`rgba(0,0,0,0.3) 0px 8px 8px`): Cards, dropdowns
- **Inset Border** (`rgb(18,18,18) 0px 1px 0px, rgb(124,124,124) 0px 0px 0px 1px inset`): Input border-shadow combo

## 3. Typography Rules

### Font Families
- **Title**: `SpotifyMixUITitle`, fallbacks: `CircularSp-Arab, CircularSp-Hebr, CircularSp-Cyrl, CircularSp-Grek, CircularSp-Deva, Helvetica Neue, helvetica, arial, Hiragino Sans, Hiragino Kaku Gothic ProN, Meiryo, MS Gothic`
- **UI / Body**: `SpotifyMixUI`, same fallback stack

### Hierarchy

| Role | Font | Size | Weight | Line Height | Letter Spacing | Notes |
|------|------|------|--------|-------------|----------------|-------|
| Section Title | SpotifyMixUITitle | 24px (1.50rem) | 700 | normal | normal | Bold title weight |
| Feature Heading | SpotifyMixUI | 18px (1.13rem) | 600 | 1.30 (tight) | normal | Semibold section heads |
| Body Bold | SpotifyMixUI | 16px (1.00rem) | 700 | normal | normal | Emphasized text |
| Body | SpotifyMixUI | 16px (1.00rem) | 400 | normal | normal | Standard body |
| Button Uppercase | SpotifyMixUI | 14px (0.88rem) | 600–700 | 1.00 (tight) | 1.4px–2px | `text-transform: uppercase` |
| Button | SpotifyMixUI | 14px (0.88rem) | 700 | normal | 0.14px | Standard button |
| Nav Link Bold | SpotifyMixUI | 14px (0.88rem) | 700 | normal | normal | Navigation |
| Nav Link | SpotifyMixUI | 14px (0.88rem) | 400 | normal | normal | Inactive nav |
| Caption Bold | SpotifyMixUI | 14px (0.88rem) | 700 | 1.50–1.54 | normal | Bold metadata |
| Caption | SpotifyMixUI | 14px (0.88rem) | 400 | normal | normal | Metadata |
| Small Bold | SpotifyMixUI | 12px (0.75rem) | 700 | 1.50 | normal | Tags, counts |
| Small | SpotifyMixUI | 12px (0.75rem) | 400 | normal | normal | Fine print |
| Badge | SpotifyMixUI | 10.5px (0.66rem) | 600 | 1.33 | normal | `text-transform: capitalize` |
| Micro | SpotifyMixUI | 10px (0.63rem) | 400 | normal | normal | Smallest text |

### Principles
- **Bold/regular binary**: Most text is either 700 (bold) or 400 (regular), with 600 used sparingly. This creates a clear visual hierarchy through weight contrast rather than size variation.
- **Uppercase buttons as system**: Button labels use uppercase + wide letter-spacing (1.4px–2px), creating a systematic "label" voice distinct from content text.
- **Compact sizing**: The range is 10px–24px — narrower than most systems. Spotify's type is compact and functional, designed for scanning playlists, not reading articles.
- **Global script support**: The extensive fallback stack (Arabic, Hebrew, Cyrillic, Greek, Devanagari, CJK) reflects Spotify's 180+ market reach.

## 4. Component Stylings

### Buttons

**Dark Pill**
- Background: `#1f1f1f`
- Text: `#ffffff` or `#b3b3b3`
- Padding: 8px 16px
- Radius: 9999px (full pill)
- Use: Navigation pills, secondary actions

**Dark Large Pill**
- Background: `#181818`
- Text: `#ffffff`
- Padding: 0px 43px
- Radius: 500px
- Use: Primary app navigation buttons

**Light Pill**
- Background: `#eeeeee`
- Text: `#181818`
- Radius: 500px
- Use: Light-mode CTAs (cookie consent, marketing)

**Outlined Pill**
- Background: transparent
- Text: `#ffffff`
- Border: `1px solid #7c7c7c`
- Padding: 4px 16px 4px 36px (asymmetric for icon)
- Radius: 9999px
- Use: Follow buttons, secondary actions

**Circular Play**
- Background: `#1f1f1f`
- Text: `#ffffff`
- Padding: 12px
- Radius: 50% (circle)
- Use: Play/pause controls

### Cards & Containers
- Background: `#181818` or `#1f1f1f`
- Radius: 6px–8px
- No visible borders on most cards
- Hover: slight background lightening
- Shadow: `rgba(0,0,0,0.3) 0px 8px 8px` on elevated

### Inputs
- Search input: `#1f1f1f` background, `#ffffff` text
- Radius: 500px (pill)
- Padding: 12px 96px 12px 48px (icon-aware)
- Focus: border becomes `#000000`, outline `1px solid`

### Navigation
- Dark sidebar with SpotifyMixUI 14px weight 700 for active, 400 for inactive
- `#b3b3b3` muted color for inactive items, `#ffffff` for active
- Circular icon buttons (50% radius)
- Spotify logo top-left in green

## 5. Layout Principles

### Spacing System
- Base unit: 8px
- Scale: 1px, 2px, 3px, 4px, 5px, 6px, 8px, 10px, 12px, 14px, 15px, 16px, 20px

### Grid & Container
- Sidebar (fixed) + main content area
- Grid-based album/playlist cards
- Full-width now-playing bar at bottom
- Responsive content area fills remaining space

### Whitespace Philosophy
- **Dark compression**: Spotify packs content densely — playlist grids, track lists, and navigation are all tightly spaced. The dark background provides visual rest between elements without needing large gaps.
- **Content density over breathing room**: This is an app, not a marketing site. Every pixel serves the listening experience.

### Border Radius Scale
- Minimal (2px): Badges, explicit tags
- Subtle (4px): Inputs, small elements
- Standard (6px): Album art containers, cards
- Comfortable (8px): Sections, dialogs
- Medium (10px–20px): Panels, overlay elements
- Large (100px): Large pill buttons
- Pill (500px): Primary buttons, search input
- Full Pill (9999px): Navigation pills, search
- Circle (50%): Play buttons, avatars, icons

## 6. Depth & Elevation

| Level | Treatment | Use |
|-------|-----------|-----|
| Base (Level 0) | `#121212` background | Deepest layer, page background |
| Surface (Level 1) | `#181818` or `#1f1f1f` | Cards, sidebar, containers |
| Elevated (Level 2) | `rgba(0,0,0,0.3) 0px 8px 8px` | Dropdown menus, hover cards |
| Dialog (Level 3) | `rgba(0,0,0,0.5) 0px 8px 24px` | Modals, overlays, menus |
| Inset (Border) | `rgb(18,18,18) 0px 1px 0px, rgb(124,124,124) 0px 0px 0px 1px inset` | Input borders |

**Shadow Philosophy**: Spotify uses notably heavy shadows for a dark-themed app. The 0.5 opacity shadow at 24px blur creates a dramatic "floating in darkness" effect for dialogs and menus, while the 0.3 opacity at 8px blur provides a more subtle card lift. The unique inset border-shadow combination on inputs creates a recessed, tactile quality.

## 7. Do's and Don'ts

### Do
- Use near-black backgrounds (`#121212`–`#1f1f1f`) — depth through shade variation
- Apply Spotify Green (`#1ed760`) only for play controls, active states, and primary CTAs
- Use pill shape (500px–9999px) for all buttons — circular (50%) for play controls
- Apply uppercase + wide letter-spacing (1.4px–2px) on button labels
- Keep typography compact (10px–24px range) — this is an app, not a magazine
- Use heavy shadows (`0.3–0.5 opacity`) for elevated elements on dark backgrounds
- Let album art provide color — the UI itself is achromatic

### Don't
- Don't use Spotify Green decoratively or on backgrounds — it's functional only
- Don't use light backgrounds for primary surfaces — the dark immersion is core
- Don't skip the pill/circle geometry on buttons — square buttons break the identity
- Don't use thin/subtle shadows — on dark backgrounds, shadows need to be heavy to be visible
- Don't add additional brand colors — green + achromatic grays is the complete palette
- Don't use relaxed line-heights — Spotify's typography is compact and dense
- Don't expose raw gray borders — use shadow-based or inset borders instead

## 8. Responsive Behavior

### Breakpoints
| Name | Width | Key Changes |
|------|-------|-------------|
| Mobile Small | <425px | Compact mobile layout |
| Mobile | 425–576px | Standard mobile |
| Tablet | 576–768px | 2-column grid |
| Tablet Large | 768–896px | Expanded layout |
| Desktop Small | 896–1024px | Sidebar visible |
| Desktop | 1024–1280px | Full desktop layout |
| Large Desktop | >1280px | Expanded grid |

### Collapsing Strategy
- Sidebar: full → collapsed → hidden
- Album grid: 5 columns → 3 → 2 → 1
- Now-playing bar: maintained at all sizes
- Search: pill input maintained, width adjusts
- Navigation: sidebar → bottom bar on mobile

## 9. Agent Prompt Guide

### Quick Color Reference
- Background: Near Black (`#121212`)
- Surface: Dark Card (`#181818`)
- Text: White (`#ffffff`)
- Secondary text: Silver (`#b3b3b3`)
- Accent: Spotify Green (`#1ed760`)
- Border: `#4d4d4d`
- Error: Negative Red (`#f3727f`)

### Example Component Prompts
- "Create a dark card: #181818 background, 8px radius. Title at 16px SpotifyMixUI weight 700, white text. Subtitle at 14px weight 400, #b3b3b3. Shadow rgba(0,0,0,0.3) 0px 8px 8px on hover."
- "Design a pill button: #1f1f1f background, white text, 9999px radius, 8px 16px padding. 14px SpotifyMixUI weight 700, uppercase, letter-spacing 1.4px."
- "Build a circular play button: Spotify Green (#1ed760) background, #000000 icon, 50% radius, 12px padding."
- "Create search input: #1f1f1f background, white text, 500px radius, 12px 48px padding. Inset border: rgb(124,124,124) 0px 0px 0px 1px inset."
- "Design navigation sidebar: #121212 background. Active items: 14px weight 700, white. Inactive: 14px weight 400, #b3b3b3."

### Iteration Guide
1. Start with #121212 — everything lives in near-black darkness
2. Spotify Green for functional highlights only (play, active, CTA)
3. Pill everything — 500px for large, 9999px for small, 50% for circular
4. Uppercase + wide tracking on buttons — the systematic label voice
5. Heavy shadows (0.3–0.5 opacity) for elevation — light shadows are invisible on dark
6. Album art provides all the color — the UI stays achromatic
