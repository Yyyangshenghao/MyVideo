<div align="center">

<img src="resources/icon.png" width="112" alt="MyVideo">

# MyVideo

**一个原生桌面客户端，看虎牙、哔哩哔哩、抖音的直播和视频。**

用 Go 和 [MyGo](https://github.com/egoist/mygo) 写成，无 cgo、无 Electron，macOS / Windows / Linux 通用。

[![Release](https://img.shields.io/github/v/release/Yyyangshenghao/MyVideo)](https://github.com/Yyyangshenghao/MyVideo/releases/latest)
[![CI](https://github.com/Yyyangshenghao/MyVideo/actions/workflows/ci.yml/badge.svg)](https://github.com/Yyyangshenghao/MyVideo/actions/workflows/ci.yml)
[![License: GPL-3.0](https://img.shields.io/badge/license-GPL--3.0-blue)](LICENSE)

</div>

---

## 特点

- **一个窗口挑，多个窗口看** —— 主窗口只负责浏览和搜索；每个直播间、每个视频都在自己的独立窗口里播放，可以同时开多个，互不影响。
- **三个平台，一套操作** —— 虎牙、B 站、抖音的推荐、分区、搜索、关注、观看记录统一在一个界面里，快捷键处处一致。
- **登录后功能完整** —— 扫码登录 B 站、抖音后可以看高清、续播进度，点赞、投币、收藏、关注、发评论和弹幕。
- **省心** —— 粘贴任意链接直接打开、断线自动重连、主播下播后自动等开播、记住每个平台的清晰度和音量。

## 下载安装

到 [Releases](https://github.com/Yyyangshenghao/MyVideo/releases/latest) 下载对应平台的安装包：

| 平台 | 文件 |
|---|---|
| macOS（Apple 芯片） | `myvideo-<版本>-arm64.dmg` |
| macOS（Intel） | `myvideo-<版本>-amd64.dmg` |
| macOS（通用，两种芯片都能用，体积更大） | `myvideo-<版本>-universal.dmg` / `myvideo-<版本>-macos-universal.zip` |
| Windows 安装版（x64 / ARM64） | `myvideo-setup-<版本>-amd64.exe` / `-arm64.exe` |
| Windows 便携版（x64 / ARM64） | `myvideo-<版本>-windows-amd64-portable.zip` / `-arm64-portable.zip` |
| Linux（x64 / ARM64） | `.AppImage` / `.deb` / `.rpm` / `.tar.gz` |

> [!NOTE]
> macOS 包未经公证，首次打开时需在「系统设置 › 隐私与安全性」里允许。Windows 安装包未签名，SmartScreen 可能提示，选「仍要运行」。
>
> 「设置 › 关于」可检查更新：有新版本时会在浏览器里下载安装包，运行后覆盖安装。
>
> Windows 便携版解压即用，登录、设置和缓存都在旁边的 `data` 文件夹里；更新时用新版 zip 覆盖原文件夹。`data` 含登录信息，不要发给别人。
>
> AppImage 加执行权限后直接运行，但仍使用系统的 GTK 3、WebKitGTK 和 GStreamer，没有的话先用包管理器安装。

## 功能

### 直播（虎牙 · B 站 · 抖音）

- 推荐、分区、搜索、房间号直达；三个平台都能看弹幕，登录后都能发弹幕（抖音经直播间网页签名发送）。
- 断线按 2 → 4 → 8 → 16 → 30 秒退避重连，主播下播后自动等待开播。
- 开两个以上直播时可开「后台直播省流」：不在最前的直播间稍后降到最低清晰度。

### B 站视频

- 推荐、热门、排行榜、动态、稍后再看、番剧 / 国创 / 电影 / 电视剧 / 纪录片、UP 主主页；搜索框可直接粘贴 BV 号、ss 号或链接。
- 播放窗口：分P与合集、清晰度、倍速、分段弹幕、评论（最热 / 最新）、相关推荐、简介与标签。
- 登录后：高清、回报观看进度并续播、点赞 / 投币 / 一键三连 / 收藏、关注 UP 主、发评论、回复、给评论点赞和发弹幕。
- 番剧按集播放，选集列出全部剧集。

### 抖音

- 「推荐」直接在主窗口竖着刷：滚轮、触控板或 ↑↓ 一条一条吸附切换，后台预取下一页；也能移到独立的竖屏「刷视频」窗口（可置顶）。
- 从任意列表点开一条后在同一窗口继续往下刷，播完自动下一条；清晰度、倍速、弹幕、评论、相关推荐、合集、作者资料齐全。
- 登录后：搜索、关注、作者作品，点赞、收藏、关注作者、发评论、给评论点赞和发弹幕。登录和写操作经抖音自己的网页签名。
- 图文帖按幻灯片播放：每张 3.5 秒自动翻页，← → 或两侧箭头翻页，空格暂停，配乐循环；实况图暂只显示静态图。
- 评论、简介和文案里的 @某人 打开主页，#话题 直接搜索，链接能播放的在应用内打开，其他交给浏览器。

### 通用

- **打开链接**：在任何搜索框粘贴直播间、视频链接或 b23.tv / v.douyin.com 短链直接打开；⌘L 打开剪贴板里的链接；命令行 `MyVideo <链接>`（已在运行时交给正在运行的实例）。
- **搜索**：每个平台有自己的搜索页和搜索记录（视频、直播分开保存），B 站和抖音带热搜与联想。
- **播放窗口**：截图（存到「图片/MyVideo」）、小窗（置顶缩到屏幕右下角）、记住音量 / 静音 / 倍速。
- **连播**：视频播完自动连播合集下一个，可设为包含相关推荐或停止，5 秒倒计时可取消。
- **弹幕过滤**：屏蔽词（支持 `/正则/`，直播还能按发送者屏蔽）、合并重复弹幕。
- **后台自动暂停**（默认开，设置 › 窗口）：最小化或被完全挡住的播放窗口自动暂停，露出来时接着播（暂停超过 3 分钟会先释放内存，回来时从原位置重新加载）；最前面的和平铺在旁边的照常播放。直播间在后台 10 秒后暂停并停止加载，回来时从最新画面播放。
- **托盘 / 菜单栏图标**：打开后关闭主窗口只是隐藏，播放窗口继续播放。
- **诊断**：「设置 › 关于」可复制诊断信息、打开日志和数据文件夹、清空图片缓存、导入 / 导出设置。

## 快捷键

Windows / Linux 上把 ⌘ 换成 Ctrl。

| 范围 | 按键 | 作用 |
|---|---|---|
| 主窗口 | ⌘1 – ⌘9 | 切换平台 |
| 主窗口 | ⌘F / ⌘K | 当前平台搜索 |
| 主窗口 | ⌘R / ⌘[ | 刷新 / 返回 |
| 主窗口 | ⌘L | 打开剪贴板里的链接 |
| 主窗口 | ⇧⌘P | 播放窗口列表 |
| 主窗口 | ⌘, | 设置 |
| 所有窗口 | ⌘+ / ⌘- / ⌘0 | 界面调大 / 调小 / 恢复默认 |
| 播放窗口 | 空格 / M / F / D | 暂停 / 静音 / 全屏 / 弹幕开关 |
| 播放窗口 | ↑ ↓ | 音量（抖音刷视频里是上一条 / 下一条） |
| 播放窗口 | S / P | 截图 / 小窗 |
| 视频窗口 | ← → | 快退 / 快进 5 秒（按住 → 倍速播放） |
| 视频窗口 | [ ] = | 减速 / 加速 / 恢复 1 倍 |

## 从源码运行

需要 `go.mod` 里指定的 Go 版本，不需要 cgo。MyGo 命令行通过 `go tool mygo` 调用，无需另装。

```bash
git clone https://github.com/Yyyangshenghao/MyVideo.git
cd MyVideo
go run .                    # 直接运行
go run . <链接>             # 启动后打开某个直播间 / 视频
go tool mygo dev -sign - .  # 开发模式（带开发监控）
```

验证与打包：

```bash
go vet ./... && go test -short ./...
go tool mygo build -platform darwin/arm64,darwin/amd64,windows/amd64,windows/arm64,linux/amd64,linux/arm64
```

目录结构、环境变量、CI、发版流程见 [开发手册](docs/DEVELOPMENT.md)；界面规范见 [DESIGN.md](DESIGN.md)；从 MyDouyin 复制的代码见 [VENDORED.md](VENDORED.md)。

## 数据与日志

数据都存在本机：`os.UserConfigDir()/MyVideo/`（macOS 为 `~/Library/Application Support/MyVideo/`），包括各平台的登录信息、`settings.json`、观看与搜索记录，日志在 `logs/`（`app.log`、崩溃时的 `crash.log`）。

## 已知限制

- 未登录时：B 站最高只到「超清」；抖音搜索需要登录。
- 抖音推荐默认跳过广告和直播间，可在「设置 › 抖音 › 推荐过滤」里分别开关直播、图文（广告总是跳过）（不过滤直播时，直播间在原地播放，看满 15 秒自动刷到下一条，想接着看、发弹幕、换线路点「进入直播间」）；抖音要求额外验证（滑块等）时，登录、搜索和评论会弹出抖音页面让你完成，其他请求被拦下时只会报错。
- 抖音推荐支持「设置 › 抖音 › 视频预加载」（默认关闭）：预加载后续视频并保留上一条，减少切换时的等待，内存占用和流量消耗相应增加；显卡解码能力不足时自动改为仅预加载下一条。网络较慢或连续快速切换时仍可能出现加载。
- 会员剧集需要账号本身有大会员。
- macOS 默认用原生 AVPlayerLayer 渲染；遇到画面问题可设环境变量 `MYVIDEO_PIXELS=1` 改用像素拷贝（1080p 下内存占用较高）。

## 致谢

- [MyGo](https://github.com/egoist/mygo) —— UI 与应用框架（MIT）
- [MyDouyin](https://github.com/margbug01/MyDouyin) —— 播放、B 站 / 抖音接口等代码来源（Apache-2.0）
- [Simple Live](https://github.com/xiaoyaocz/dart_simple_live) —— 直播站点解析的参考实现（GPL-3.0）

## 许可证

[GPL-3.0](LICENSE)。第三方来源见 [NOTICE](NOTICE)。

本项目仅供学习交流，所有内容版权归各平台及原作者所有。
