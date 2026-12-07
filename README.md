# MyVideo

用 Go 和 [MyGo](https://github.com/egoist/mygo) 写的原生桌面直播客户端，支持虎牙、哔哩哔哩、抖音。

主窗口只用来选：直播的推荐、分区、搜索、房间号；B 站视频的推荐、热门、排行榜、动态、稍后再看、番剧/国创/电影/电视剧/纪录片、搜索（可直接粘贴 BV 号、ss 号或视频/番剧链接）和 UP 主页；抖音视频的推荐、关注、精选及其分区、搜索和作者主页。每个直播间、每个 B 站视频都在自己的独立窗口里播放，可以同时开多个。关掉一个播放窗口不影响其他窗口；关掉主窗口会退出整个应用。

B 站视频窗口：分P与合集、清晰度、倍速、进度拖动、分段弹幕、评论（最热/最新）、相关推荐、简介与标签，空格暂停、方向键快进快退；扫码登录后可看高清和动态，回报观看进度、从上次位置续播，并能点赞、投币、一键三连、收藏、关注 UP 主、发评论和回复、发弹幕。番剧按集播放，选集列出全部剧集。

抖音「推荐」直接在主窗口里竖着刷：滚轮/触控板或 ↑↓ 一条一条吸附切换，拿到第一页就开播，后台预取下一页；切走自动暂停，回来接着播，全屏按钮或 Esc 进出全屏。抖音刷视频窗口：从其他列表里点开一条后，在同一个窗口里用 ↑↓ 或「上一条/下一条」往下刷，播完自动下一条，列表到底自动加载；清晰度、倍速、弹幕、评论、相关推荐、合集、作者资料都有。扫码登录抖音后可以搜索、看关注和作者作品，并能点赞、收藏、关注作者、发评论和弹幕；登录和这些写操作都经抖音自己的网页（隐藏在主窗口下）签名，和 MyDouyin 一样。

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
```

## 目录

- `internal/site`：站点接口，每个平台一个包（`huya`、`bilibili`、`douyin`）
- `internal/media`、`internal/netproxy`：从 MyDouyin 复制来的硬解播放层
- `internal/sign`：抖音 a_bogus 签名，来自 MyDouyin
- `internal/vod`：MyVideo 自己的点播接口；`internal/vod/bilivod` 是 B 站适配器
- `internal/vod/dyvod`：抖音适配器（登录与签名页在 `auth.go`、`signpage.go`）
- `internal/webpage`：隐藏在窗口下的站点网页（WebKit），登录和签名写操作经它走
- `internal/bili`、`internal/dy`：从 MyDouyin 原样复制的 B 站、抖音客户端，只能经各自的适配器使用（见 [VENDORED.md](VENDORED.md)）
- `internal/app`：主窗口（`browser.go`、`vodbrowser.go`）、直播窗口（`player.go`）、视频窗口（`videoplayer.go`、`danmaku.go`，抖音的刷视频在 `swipe.go`）、登录（`login.go`）

## 已知限制

- 未登录时：B 站最高只到「超清」，分区房间列表被风控（-352），抖音搜索需要登录。
- 直播还没有弹幕。
- 抖音：列表里的图文帖、直播间和广告会被跳过；还不能按链接打开视频；抖音要求的额外验证（滑块等）在登录、搜索和评论时会弹出抖音的页面让你完成，其他读取被拦下时只会报错。
- 会员剧集需账号有大会员才能播。
- macOS 上画面走像素拷贝（AVPlayer 输出到 Bitmap），还没接 MyDouyin 的原生 AVPlayerLayer 路径，1080p 内存占用偏高。

## 许可证

GPL-3.0，详见 [NOTICE](NOTICE) 里的第三方来源。
