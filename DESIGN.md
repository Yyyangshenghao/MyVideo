# MyVideo 设计系统

> 基底：下方第 1–9 节是原样引入的 Spotify 网页端设计分析（来自 VoltAgent/awesome-design-md，MIT）。
> **本节是 MyVideo 的改写，与下文冲突时以本节为准。** 界面代码在 `internal/app`，主题 token 在 `internal/app/theme.go`。

## 0. MyVideo 改写

### 产品与原则
- 一个人用的桌面看片客户端：从虎牙 / B 站 / 抖音里挑一个直播间或视频，尽快看上。界面只为"挑"和"看"服务。
- **封面是唯一的颜色来源。** UI 本身全是无彩色的炭灰阶梯；不引入品牌绿，也不再加第二个品牌色。
- **唯一的信号色是直播红点**（`live` #FF4D5E），只出现在"正在直播"的热度角标上，像演播室的 tally 灯。不用于按钮、选中态或装饰。
- 主要操作用**近白胶囊**（Spotify 的 Light Pill），文字是近黑；次要操作是炭灰胶囊。
- 卡片没有底色、边框和阴影：封面本身就是卡片，悬停时整卡出现 `surface-hover` 底色。
- 力气只花在一处：左上角平台切换 + 大封面网格。其余保持克制。

### 颜色 token（`theme.go` 一一对应）
| token | 值 | mygo Theme 字段 / 用途 |
|---|---|---|
| canvas | `#121212` | Background：窗口底色 |
| sidebar | `#000000` | 播放器底色 |
| surface | `#1F1F1F` | Surface：输入框、次要按钮、分段控件底 |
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
- 字重只用 700 / 400 两档（Spotify 的粗细二分），600 只给分段控件选中项。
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
│ ● ● ●  (哔 哔哩哔哩 ⌄)        [🔍 搜索哔哩哔哩视频…]  (头像) │  52px，可拖动窗口
│  推荐  热门  …  直播  直播分区          ← 平台的页面标签   │
│ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐ ┌──────┐          │
│ │ 封面  │ │      │ │      │ │      │ │      │          │
│ └──────┘ └──────┘ └──────┘ └──────┘ └──────┘          │
│ 标题 14/700                                            │
│ 作者 12/400 灰                                         │
└───────────────────────────────────────────────────────┘
                     canvas #121212，无侧栏
```
- 只按**平台**区分，不再按"直播 / 视频"分组。左上角是平台胶囊（首字圆标 + 平台名 15/700 + ⌄），点开是浮层菜单：只列启用的平台（圆标 / 账号头像 + 名称 + 「直播 · 视频」能力说明，当前项打勾），底部分隔线下是「平台与账号…」。每项右侧灰字标快捷键：按菜单顺序 ⌘1–⌘9（Windows/Linux 为 Ctrl+1–9）直接切换；Esc 关闭菜单或「平台与账号」。上次选的平台记在 `settings.json`。
- 平台胶囊下方一行是该平台的页面标签：先是视频列表（推荐 / 热门 / 关注…），再是「直播 / 直播分区」；只有直播的平台（虎牙）是「推荐 / 分区」。
- 顶栏右侧是常驻的搜索胶囊（280px）和当前平台账号：已登录显示头像，点开「平台与账号」；未登录显示「登录」胶囊，点击扫码。搜索在直播页搜直播间、在视频页搜视频，回车后结果取代当前页，标题为「搜索“关键词”」；直播搜索输入纯数字时给「打开房间 12345」主按钮。
- 「平台与账号」是居中弹窗（radius 14，点遮罩关闭）：每个平台一行——圆标 / 头像、名称 + 能力、登录状态，右侧「扫码登录 / 退出」胶囊和启用开关。关掉的平台不出现在切换菜单里，至少留一个；启用状态存 `settings.json`。关掉的平台不启动后台（如抖音的隐藏网页），重新启用、切过去或登录时才启动。
- 封面卡片：悬停时整卡 `surface-hover` 底，封面在圆角裁切内放大到 1.04（240ms），中央淡入 44px 近白播放圆（与播放器同一个）。
- 首屏加载用骨架卡片（封面块 + 两条文字块，`surface` 色，静止不闪），不用居中转圈；翻页加载仍在网格末尾转圈。
- 卡片网格：最小列宽 232、间距 8、左右内边距 16；**行高按实际列宽算**（封面 16:9 + 文字区），窗口多宽都不裁卡片、不留大缝。网格顶部 14px 渐隐，滚上去的内容淡入标签栏下方而不是被硬切。
- 子页面（分区里的房间、作者主页）左上角是返回胶囊：`surface` 底、‹ 图标 + 去处（「全部分区」「返回」）。二级分区图块悬停时图标放大到 1.08。
- 搜索结果标题右侧有 28px 圆形「×」（清除搜索），回到搜索前所在的页面并清空搜索框。
- 「平台与账号」每行悬停 `surface-hover` 底，行间 1px `hairline` 分隔。
- 扫码登录卡：二维码下一行灰字说明下一步（「用哔哩哔哩手机 App 扫码登录」「已扫码，请在手机上确认」），最多两行；过期时二维码保留，盖一层 `rgba(18,18,18,0.82)`，中间是「刷新二维码」主按钮。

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
- 浏览窗口：按钮在顶栏最右；macOS 上平台胶囊从红绿灯右边开始。播放窗口：按钮在顶部 HUD 右侧，跟着 HUD 一起淡出；点播开着侧栏时按钮移到侧栏顶部单独一行。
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
│ (▶) ⏮ ⏭  0:02 / 17:18     弹 [发弹幕…] 1080P ▾ 1.0x ▾ 🔊━ ◫ 📌 ⛶ │
└──────────────────────────────────────────────┴──────────┘
```
- 画面铺到窗口顶，顶部渐变就是标题栏：可拖动窗口，macOS 红绿灯压在左边，Windows/Linux 的自绘按钮在右边并随 HUD 淡出。
- 标题和控制条叠在画面上：指针移动或暂停时淡入（180ms，只变透明度），静止 3 秒后淡出，同时隐藏指针；指针停在控制条上、正在输入弹幕、没在播放时一直显示。
- 控制按钮是 34px 圆形图标按钮，全部带提示；开关类（弹幕、侧栏、置顶）开时底色 `rgba(255,255,255,0.18)`，关时图标转灰。
- 播放/暂停是唯一的近白实心圆（36px），其余按钮无底色。
- 画面出来之前（读取、缓冲、出错），背景是这个直播间 / 视频的封面：高斯模糊 48、透明度 0.5，再压一层 40% 黑；上面居中是转圈 + 状态，或错误（最多 3 行）+「重试」。不出现纯黑空窗。
- 直播窗口同一套：顶部是标题、主播、平台和红点热度；底部是「● 直播中」胶囊、清晰度、线路、音量、刷新、置顶、全屏。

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
