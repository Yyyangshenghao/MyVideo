# MyVideo 开发手册

面向改代码和发版的人。功能和快捷键见 [README](../README.md)，界面规范见 [DESIGN.md](../DESIGN.md)，从 MyDouyin 复制的代码见 [VENDORED.md](../VENDORED.md)。

## 环境

- Go 版本以 `go.mod` 为准。MyGo 的命令行是 Go tool（`go tool mygo …`），不用另装。
- MyGo 用的是 MyDouyin 同款 fork（`go.mod` 的 `replace github.com/egoist/mygo => github.com/margbug01/mygo …`），带 D3D11 / Media Foundation 的视频修复和 `internal/media` 读的画面计数。升级时两边一起换。
- 没有 cgo，任何平台都能交叉编译其他平台；打 .dmg 需要 macOS，打 Windows 安装包需要 NSIS（`brew install makensis`），打 AppImage 需要 mksquashfs（`brew install squashfs`）。

## 运行

```bash
go tool mygo dev -sign - .     # 开发版，带开发监控
go run .                       # 不经 MyGo CLI 直接跑
go run . <链接>                # 启动后直接打开直播间 / 视频链接
```

数据文件夹是 `os.UserConfigDir()/MyVideo/`（macOS 为 `~/Library/Application Support/MyVideo/`），里面有各平台的登录、`settings.json`、抖音推荐刷到过的视频（`douyin/shown.json`，最近 3000 条，推荐不再放出）、日志 `logs/`（`app.log`、崩溃时的 `crash.log`，开发监控的报告在 `logs/dev/`）。开启「直播回看」后，直播录制写在 `os.UserCacheDir()/MyVideo/timeshift/`（每个直播间一个子文件夹；最多回看 30 分钟，所有直播间合计上限 7 GB，磁盘至少留 2 GB 空闲，不够时删最旧的、再不够就停录；等待写盘的内存上限 64 MB）。关窗、退出、下次启动都会删，且只删 `room-*` 文件夹里的 `*.seg` 和删空的文件夹，别的文件一律不动；Windows 卸载器按同样规则删（`packaging/installer.nsh`，由 `mygo.json` 的 `windows.installerInclude` 引入）。

## 目录与分层

```
main.go                 入口，调 internal/app.Run
internal/app            界面：主窗口、播放窗口、设置等，只认识 site.Site 和 vod.Provider
internal/sites          平台列表（虎牙、B 站、抖音），顺序即界面里的顺序
internal/site           直播站点接口，每个平台一个包（huya、bilibili、douyin）
internal/vod            点播接口和类型；bilivod、dyvod 是 B 站、抖音的适配器
internal/webpage        隐藏在窗口下的站点网页（WebKit），登录和需要签名的写操作经它走
internal/pics           网络图片：MyGo ui/netimage 的副本，解码后图片的内存上限从 128 MB 降到 16 MB，同时解码的原图合计不超过 32 MB
internal/bili, dy, sign, media, netproxy   从 MyDouyin 原样复制，规则见 VENDORED.md
internal/devtools       开发监控插件，只在开发版编译
cmd/sitecheck           命令行调站点接口，检查接口是否还能用
scripts/icon.go         由 resources/icon.png 生成各尺寸图标
scripts/sync-mydouyin.sh  从 MyDouyin 重新复制 vendored 包
scripts/package.sh      把 mygo build 的产物收成发版文件，加上便携版、macOS zip、AppImage 和 SHA256SUMS
scripts/appimage.sh     把一个 Linux 架构打成 AppImage
```

`internal/app` 的主要文件：

| 范围 | 文件 |
|---|---|
| 入口与存储 | `app.go`（`Run`、窗口生命周期）、磁盘上的设置与记录 `store.go` |
| 主窗口 | `browser.go`、`vodbrowser.go`、作者主页 `authorpage.go`、页面快捷键 `navkeys.go`、分页 `pager.go`、提示 `toast.go` |
| 主窗口各页 | 我的 `mine.go`、`minepages.go`，关注 `follows.go`，观看记录 `history.go`、`watchlog.go`，搜索记录 `searches.go`、热搜与联想 `searchaids.go` |
| 图片 | 封面与头像加载 `covers.go`、`pictures.go`（经 `internal/pics`，别再 import MyGo 的 `ui/netimage`），平台 logo `logos.go` |
| 直播窗口 | `player.go`、画面 `stream.go`、弹幕 `livedanmaku.go`、后台省流 `saver.go`、直播回看 `timeshift.go`（录制与回放在 `internal/media/timeshift.go`） |
| 播放窗口通用 | 窗口管理 `windows.go`、画面上的控件 `hud.go`、控制条 `controlbar.go`、清晰度 `quality.go`、倍速 `speed.go`、音量记忆 `sound.go`、弹幕屏蔽 `dmfilter.go`、小窗 `pip.go`、macOS 原生画面 `native.go`（播放器状态在后台读取、操作在后台排队执行 `liveclock.go`，主线程不等 AVPlayer）、macOS 弹幕图层 `dmfly.go`（每条弹幕只画一次成图片，由系统移动，窗口不用逐帧重画；每 100ms 校准一次；其他平台和像素模式照旧由窗口画）、后台自动暂停 `frontplay.go`（macOS 遮挡判断 `occlusion_*.go`）、红绿灯 `lights_*.go` |
| 视频窗口 | `videoplayer.go`、侧栏 `videoside.go`、作者页 `authorside.go`、评论 `comments.go`（回复串的排布与连线在 `commentthreads.go`，评论点赞在 `commentlike.go`）、`danmaku.go`、`autoplay.go`、点赞收藏等 `interact.go`、投币 `coin.go`、图片查看 `picviewer.go` |
| 抖音刷视频 | `swipe.go`、视频预加载（设置 › 抖音，默认关；预开几条、留住上一条，数量见 `swipeReach`）`swipesmooth.go`、右侧按钮列 `actionrail.go`、左下文案 `caption.go` |
| 登录 / 验证 | `login.go`、`verify.go` |
| 设置 | `settings.go`、`about.go`、`dmsettings.go`，偏好的读写在 `platforms.go`（`prefs`） |
| 更新检查 | `update.go` |
| 主题与通用控件 | `theme.go`（颜色 token、`iconPill` 等）、窗口框 `chrome.go` |
| 开发监控接入 | `devhooks.go`、`devtools_on.go` / `devtools_off.go` |
| 内存 | `gc.go`：Go 的 GC 力度（GOGC 默认 50，环境变量 `GOGC` 可覆盖），播放窗口关闭或播放器释放 5 秒后把空闲堆还给系统（`trimSoon`）；看不见的播放器暂停满 3 分钟后释放，露出来时按原位置重开（`frontplay.go` 的 `park` / `unpark`，主窗口刷视频页是 `swipe.go` 的 `releaseLater`） |
| 便携版 | `portable.go`（Windows 版 exe 旁有 `portable.txt` 时，数据都存到旁边的 `data`） |
| 其他 | 链接解析 `links.go`、托盘 `tray.go`、快捷键 `hotkeys.go`、日志 `applog.go`、错误文案 `errors.go` |

## UI 约定

- 以 `DESIGN.md` 为准。颜色、动效都用 `theme.go` 里的 token；强调色随平台（`themeFor`），新平台在 `brandColors` 加品牌色。
- 主题（`appearance.go`）：播放窗口根部用 `mediaTheme`（永远深色），侧栏和弹窗用 `themeFor`；颜色取法见 `DESIGN.md`「主题」。`MYVIDEO_LIGHT=1 MYVIDEO_SHOTS=<目录> go test ./internal/app` 出浅色截图（少数写死深色像素的测试会失败，正常）。
- 每个窗口的 `view` 第一行调 `App.fitContent`（`zoom.go`），整窗内容按「界面大小」缩放；代码里的字号、尺寸照 100% 写。新窗口也要调，并加进 `TestWindowsZoomTheirContent`。
- macOS 菜单栏是自己的（`appMenu`）：MyGo 默认「显示」菜单里的重新载入 / 缩放对原生界面无效，却会先吃掉 ⌘R、⌘+、⌘-、⌘0。加窗口快捷键前先确认菜单里没有同样的键。
- 按钮只用图标、不写字：`iconPill` 加悬停提示（同时是无障碍标签，测试按它点击）。
- macOS 保留红绿灯；Windows / Linux 自己画窗口按钮。在 Mac 上看自绘按钮：`MYVIDEO_WINDOW_CONTROLS=own`。

## 验证

```bash
go vet ./...
go test -short ./...                  # 不联网的单元测试，提交前必跑
go tool mygo vet .                    # MyGo 的 UI 生命周期检查
go test ./internal/site/...           # 加上联网的站点测试
go run ./cmd/sitecheck huya           # 分区与推荐；用法见 cmd/sitecheck/main.go 开头
go run ./cmd/sitecheck huya room 10188
```

- 界面测试用 `ui.NewTester` 画出来再按提示文字点击、查文字。设 `MYVIDEO_SHOTS=<目录>` 时，调用 `shotTo` 的测试会把画面存成 PNG，方便看效果。开发监控面板用 `MYVIDEO_SHOT=<文件.png>`。
- 每个功能改动、每个 bug 修复都要带测试，并确认去掉改动后测试会失败。
- `hudreach_test.go` 把各播放窗口（抖音刷视频、B 站视频带弹幕、直播）整个画出来，检查 HUD、控制条、文案、按钮列的每个控件都点得到、没被遮罩压暗。改层级（ZIndex、HitTest、PassThrough、遮罩）或加控件时必须保持它通过，新的浮层要在里面加场景。播放器在测试里用 `fakeLive` 代替（`streamPlayer.live` 是 `liveSource` 接口）；MyGo 的 `Window` 方法在测试里没有主循环会卡住，所以场景里窗口传 nil。
- `layers_test.go` 检查 vendored 包只被各自的适配器 import；`devtools_test.go` 检查 release 构建不带开发监控。
- vendored 包（`bili`、`dy`、`sign`、`media`、`netproxy`）保持 MyDouyin 的格式，不跑 gofmt。

## 开发监控（只在开发版）

`go tool mygo dev`、`go run .`、`mygo build -debug` 的构建带 `internal/devtools`。`mygo build` 打 release 时会加 `mygo_noinspector` 标签，这时编译的是 `devtools_off.go`。⇧⌘M 打开它的独立窗口：

- 进程内存 / Go 堆 / goroutine / CPU / 主线程延迟 / GC 的 5 分钟曲线；活着的对象（播放窗口、播放器、原生图层、直播弹幕连接）和各窗口帧率。
- 主线程超过 250ms 没响应时自动保存所有 goroutine 栈；最后一个播放窗口关掉 5 秒后自动查泄漏；不在播放时 CPU 一直很高、或内存超过 1.5 GB 也会告警。严重问题会在主窗口底部提示。
- 一键 GC、堆快照、CPU 采样 10 秒、goroutine 栈；报告在 `logs/dev/`，用 `go tool pprof -http=: <文件>` 打开。pprof 地址 http://127.0.0.1:6060/debug/pprof/（端口被占时随机）。
- `MYVIDEO_DEVTOOLS=off` 关掉，`MYVIDEO_DEVTOOLS=open` 启动即打开面板。每帧耗时看 MyGo 检查器（F12）或设 `MYGO_FRAME_STATS=1`。

## 环境变量

| 变量 | 作用 |
|---|---|
| `MYVIDEO_OPEN=<链接>` | 启动后打开这个链接（和命令行参数一样） |
| `MYVIDEO_PIXELS=1` | macOS 不用原生 AVPlayerLayer，改回像素拷贝 |
| `MYVIDEO_DANMAKU_PAINT=1` | macOS 不用弹幕图层，改回窗口逐帧画弹幕（对比用） |
| `MYVIDEO_WINDOW_CONTROLS=own` | macOS 上也画自己的窗口按钮 |
| `MYVIDEO_DEVTOOLS=off` / `open` | 关掉开发监控 / 启动即打开 |
| `MYVIDEO_SHOTS=<目录>` | 界面测试把截图存到这里 |
| `MYVIDEO_LIGHT=1` | 界面测试用浅色主题画（配合 `MYVIDEO_SHOTS` 看浅色效果） |
| `MYVIDEO_SHOT=<文件>` | 开发监控面板测试的截图 |
| `SITECHECK_DOUYIN_DIR=<目录>` | sitecheck 抖音弹幕用的登录资料副本 |

## 同步 MyDouyin 的代码

```bash
scripts/sync-mydouyin.sh ~/github/MyDouyin
go build ./... && go test -short ./...
```

脚本只改 import 路径；编译或测试出问题，就在适配器（`internal/vod/bilivod`、`dyvod`、`internal/site/douyin`）里修，不改 vendored 包本身。`internal/media` 已归 MyVideo 自己维护，不在同步之列（见 `VENDORED.md`）。

## CI

`.github/workflows/ci.yml`：每次推送在 Linux、Windows 上跑 gofmt（Linux）、go vet、mygo vet、`go test -short`；Linux 还交叉 vet macOS 和 release 构建（`-tags mygo_nodownload,mygo_noinspector`），并打一个 AppImage 检查能解开。macOS 只在 Actions › CI › Run workflow 手动触发时跑。只改文档（`*.md`、LICENSE、NOTICE）不触发。

## 打包与发版

本地打包：

```bash
export LC_ALL=en_US.UTF-8   # shell 没设 UTF-8 locale 时 makensis 会崩（bad_alloc）
go tool mygo build -platform darwin/universal,darwin/arm64,darwin/amd64,windows/amd64,windows/arm64,linux/amd64,linux/arm64
scripts/package.sh dist
```

产物在 `build.noindex/<平台>/`：macOS 是 .app 和 .dmg（ad hoc 签名，未公证），Windows 是 `MyVideo.exe` 和 NSIS 安装包 `myvideo-setup-<版本>-<架构>.exe`，Linux 是 tar.gz、deb、rpm。`scripts/package.sh` 把它们收到 `dist/`（必须为空），再加上 Windows 便携版 zip、macOS 通用版 dmg 和 zip、AppImage。AppImage 的 runtime 固定到带日期的版本并校验 SHA-256，升级时在 `scripts/appimage.sh` 里两处一起改。新的数据或缓存路径必须经 `dataDir` 或 `portableDir`，否则便携版会写到系统目录（`portable_test.go` 检查）；例外是 MyGo 自己的着色器缓存 `%LOCALAPPDATA%\MyGo`。图标改 `resources/icon.png` 后跑 `go run scripts/icon.go`。

发版流程：

1. 改 `mygo.json` 的 `version`，提交。
2. 打带说明的 tag 并推送，tag 说明就是 Release 说明（应用的更新弹窗会显示它的列表项）：
   ```bash
   git tag -a v0.2.3 -F notes.md && git push origin master v0.2.3
   ```
3. `.github/workflows/release.yml` 会检查 tag 和 `version` 是否一致，跑测试，分两段打包：Linux runner 打 Windows、Linux 的包（NSIS 用 apt 装），macOS runner（Intel，ARM 的常排不上）打 macOS 的包，再用 `scripts/package.sh` 收好所有文件和 SHA256SUMS，发布到这个 tag 的 Release。如果 Release 已经手动建好，只补传文件。也可以在 Actions › Release › Run workflow 手动指定 tag 重跑；勾选 `dry_run` 只打包不发布，文件在这次运行的 `dist` 产物里（留 7 天），核对后再运行一次、`from_run` 填那次运行的 ID，就直接发布那批文件，不重新打包。脚本用的是 tag 里的版本，流程文件用的是所选分支的。

## 更新检查与杀软误报

应用内更新**只检查、不安装**（`update.go`）：读 GitHub 最新 Release，版本更新时标题栏出现按钮；点下载后把本平台安装包的直链交给浏览器（Windows 是 setup.exe，便携版是便携版 zip，macOS 是 .dmg，Linux 打开 Release 页面），由用户自己运行安装。没有版本号的构建（`go run`）不检查。

不要重新启用 `mygo.json` 的 `updates`（MyGo 自更新）。0.2.2 启用后，未签名的 exe 因为包含"下载并替换自身"的原生代码，被 Windows Defender 报为 `Trojan:Win32/Bearfoos.B!ml`；去掉后就不再报。只有给 Windows 包做了代码签名，才值得重新考虑。发版后如果被误报，到 https://www.microsoft.com/wdsi/filesubmission 提交误报。
