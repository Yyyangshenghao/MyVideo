# MyVideo

用 Go 和 [MyGo](https://github.com/egoist/mygo) 写的原生桌面直播客户端，支持虎牙、哔哩哔哩、抖音。

主窗口只用来选：直播的推荐、分区、搜索、房间号；B 站视频的推荐、热门、排行榜、动态、稍后再看、番剧/国创/电影/电视剧/纪录片、搜索（可直接粘贴 BV 号、ss 号或视频/番剧链接）和 UP 主页；抖音视频的推荐、关注、精选及其分区、搜索和作者主页。每个直播间、每个 B 站视频都在自己的独立窗口里播放，可以同时开多个。关掉一个播放窗口不影响其他窗口；关掉主窗口会退出整个应用（打开「设置 › 播放 › 菜单栏图标」（Windows/Linux 叫托盘图标）后，关主窗口只是隐藏，播放窗口继续，从图标菜单里退出）。

B 站视频窗口：分P与合集、清晰度、倍速、进度拖动、分段弹幕、评论（最热/最新）、相关推荐、简介与标签，空格暂停、方向键快进快退；扫码登录后可看高清和动态，回报观看进度、从上次位置续播，并能点赞、投币、一键三连、收藏、关注 UP 主、发评论和回复、发弹幕。番剧按集播放，选集列出全部剧集。

抖音「推荐」直接在主窗口里竖着刷：滚轮/触控板或 ↑↓ 一条一条吸附切换，拿到第一页就开播，后台预取下一页；切走自动暂停，回来接着播，全屏按钮或 Esc 进出全屏；一次滚轮/一次触控板滑动只切一条。控制条的叠窗按钮可把推荐移到独立的「刷视频」窗口里刷（竖屏尺寸，可置顶），关掉窗口后主窗口从刷到的那条接着播。抖音刷视频窗口：从其他列表里点开一条后，在同一个窗口里用 ↑↓ 或「上一条/下一条」往下刷，播完自动下一条，列表到底自动加载；清晰度、倍速、弹幕、评论、相关推荐、合集、作者资料都有。扫码登录抖音后可以搜索、看关注和作者作品，并能点赞、收藏、关注作者、发评论和弹幕；登录和这些写操作都经抖音自己的网页（隐藏在主窗口下）签名，和 MyDouyin 一样。

直播窗口：虎牙、B 站、抖音都能看弹幕，虎牙和 B 站登录后能发弹幕；断线按 2→4→8→16→30 秒退避重连，主播下播后自动等开播；每个平台记住上次选的清晰度。播放窗口记住上次的音量和静音，视频还记住倍速。开两个以上直播时可开「后台直播省流」，不在最前的直播间稍后降到最低清晰度。

通用：

- 在任何搜索框粘贴直播间、B 站 / 抖音视频链接或 b23.tv、v.douyin.com 短链直接打开，⌘L 打开剪贴板里的链接；也可以 `MyVideo <链接>` 从命令行打开（已开着时交给正在运行的那个）。
- 每个平台都有自己的「搜索」标签：保留本平台的搜索记录（视频、直播分开，重启后仍在），随时点回去看当时的结果。
- 全平台搜索（⇧⌘F）一次搜遍已启用平台的直播和视频。
- 播放窗口右上角：截图（S，存到「图片/MyVideo」）、小窗（P，置顶缩到屏幕右下角）。
- 视频播完自动连播合集下一个（「设置 › 播放 › 视频播完后」可含相关推荐或停止），5 秒倒计时可取消。
- 弹幕屏蔽词（支持 `/正则/`，直播还按发送者屏蔽）和合并重复弹幕，在「设置 › 弹幕」。
- 「设置 › 关于」：版本、复制诊断信息、打开日志 / 数据文件夹、清空图片缓存、导入 / 导出设置。日志在数据文件夹的 `logs/` 下（`app.log`、崩溃时的 `crash.log`）。

## 快捷键

| 范围 | 键 | 作用 |
|---|---|---|
| 主窗口 | ⌘1–⌘9 | 切换平台 |
| 主窗口 | ⌘F / ⌘K | 打开当前平台的搜索页并聚焦搜索框 |
| 主窗口 | ⇧⌘F | 全平台搜索 |
| 主窗口 | ⌘R / ⌘[ | 刷新当前页 / 返回 |
| 主窗口 | ⌘L | 打开剪贴板里的链接 |
| 主窗口 | ⇧⌘P | 播放窗口列表 |
| 主窗口 | ⌘, | 设置 |
| 播放窗口 | 空格 / M / F / D | 暂停 / 静音 / 全屏 / 弹幕开关 |
| 播放窗口 | ↑ ↓ | 音量（抖音刷视频里是上一条 / 下一条） |
| 视频窗口 | ← → | 快退 / 快进 5 秒（按住 → 倍速） |
| 视频窗口 | [ ] = | 减速 / 加速 / 恢复 1 倍 |
| 播放窗口 | S / P | 截图 / 小窗 |

Windows / Linux 上 ⌘ 换成 Ctrl。

## 运行

```bash
go tool mygo dev -sign - .
```

## 验证

```bash
go test -short ./...                 # 单元测试，不联网
go test ./internal/site/...          # 加上联网的站点测试
go run ./cmd/sitecheck huya          # 分区与推荐
go run ./cmd/sitecheck huya room 10188   # 详情、清晰度、取流
go tool mygo vet .                   # MyGo 的 UI 生命周期检查
```

CI（`.github/workflows/ci.yml`）每次推送在 Linux、Windows 上跑 gofmt、go vet、mygo vet 和 `go test -short`，Linux 上还交叉 vet macOS 和 release 构建；macOS 上的测试按分钟计费贵 10 倍，只在 Actions › CI › Run workflow 手动触发时跑。只改文档不触发。

## 开发监控（只在开发版）

`go tool mygo dev`、`go run .`、`mygo build -debug` 的构建带一个监控插件（`internal/devtools`）；`mygo build` 打的 release 会加 `mygo_noinspector` 标签，插件不会编译进去（`devtools_test.go` 守着这一点）。⇧⌘M 打开它的独立窗口：

- 进程内存 / Go 堆 / goroutine / CPU / 主线程延迟 / GC 的 5 分钟曲线；活着的对象（播放窗口、播放器、原生图层、直播弹幕连接）和各窗口每秒帧数。
- 主线程超过 250ms 没响应时自动存下全部 goroutine 栈；最后一个播放窗口关掉 5 秒后自动查泄漏（对象没关、goroutine 和堆比基线多），附报告；没在播放却持续占 CPU、内存超过 1.5 GB 也会告警。严重的问题会在主窗口底部提示。
- 一键 GC、写堆快照、CPU 采样 10 秒、写 goroutine 栈；报告都在数据文件夹的 `logs/dev/` 下，用 `go tool pprof -http=: <文件>` 打开。pprof 地址是 http://127.0.0.1:6060/debug/pprof/（端口被占时随机）。
- `MYVIDEO_DEVTOOLS=off` 关掉，`MYVIDEO_DEVTOOLS=open` 启动时直接打开面板。每帧耗时看 MyGo 自带的检查器（F12）或设 `MYGO_FRAME_STATS=1`。

## 打包

```bash
go tool mygo build -platform darwin/arm64,windows/amd64,linux/amd64
```

macOS 得到 .app 和 .dmg（默认 ad hoc 签名），Windows 得到可执行文件和 NSIS 安装包，Linux 得到 tar.gz 与 deb / rpm。

发版：改 `mygo.json` 的 `version`，提交后推送带说明的 tag（`git tag -a v0.2.3 -F notes.md && git push origin v0.2.3`）。`.github/workflows/release.yml` 会在 macOS runner 上打包三个平台，并把安装包和 SHA256SUMS 发布到这个 tag 的 Release，tag 说明就是 Release 说明；如果已经手动建好 Release，只补传文件。应用内的检查更新读的就是最新 Release。图标是 `resources/icon.png`，由 `go run scripts/icon.go` 生成。

## 目录

- `internal/site`：站点接口，每个平台一个包（`huya`、`bilibili`、`douyin`）
- `internal/media`、`internal/netproxy`：从 MyDouyin 复制来的硬解播放层
- `internal/sign`：抖音 a_bogus 签名，来自 MyDouyin
- `internal/vod`：MyVideo 自己的点播接口；`internal/vod/bilivod` 是 B 站适配器
- `internal/vod/dyvod`：抖音适配器（登录与签名页在 `auth.go`、`signpage.go`）
- `internal/webpage`：隐藏在窗口下的站点网页（WebKit），登录和签名写操作经它走
- `internal/bili`、`internal/dy`：从 MyDouyin 原样复制的 B 站、抖音客户端，只能经各自的适配器使用（见 [VENDORED.md](VENDORED.md)）
- `internal/devtools`：开发监控插件，只有 `internal/app/devtools_on.go`（release 不编译）引用它
- `internal/app`：主窗口（`browser.go`、`vodbrowser.go`，分页在 `pager.go`）、直播窗口（`player.go`、`livedanmaku.go`）、视频窗口（`videoplayer.go`、侧栏 `videoside.go`、`comments.go`、`danmaku.go`、`autoplay.go`，抖音的刷视频在 `swipe.go`）、登录（`login.go`）、设置（`settings.go`、`about.go`）、链接（`links.go`）、全平台搜索（`globalsearch.go`）、菜单栏图标（`tray.go`）、日志与错误提示（`applog.go`、`errors.go`）

## 已知限制

- 未登录时：B 站最高只到「超清」，分区房间列表被风控（-352），抖音搜索需要登录。
- 抖音直播只能看弹幕、不能发。
- 抖音：列表里的图文帖、直播间和广告会被跳过；抖音要求的额外验证（滑块等）在登录、搜索和评论时会弹出抖音的页面让你完成，其他读取被拦下时只会报错。
- 会员剧集需账号有大会员才能播。
- macOS 上画面默认走原生 AVPlayerLayer（移植自 MyDouyin）；遇到画面问题可设环境变量 `MYVIDEO_PIXELS=1` 回到像素拷贝（1080p 内存占用偏高）。
- macOS 包未公证（需要自己的 Developer ID，见 `mygo build -h`）。「设置 › 关于」可检查更新，有新版本时点下载会在浏览器里下载安装包，运行后覆盖安装。

## 许可证

GPL-3.0，详见 [NOTICE](NOTICE) 里的第三方来源。
