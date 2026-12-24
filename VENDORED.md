# 从 MyDouyin 复制的代码

以下包是从 [MyDouyin](https://github.com/margbug01/MyDouyin)（Apache-2.0）原样复制过来的，**只改了 import 路径**（`douyin/internal/` → `myvideo/internal/`）。不要在这些包里直接改 MyVideo 的需求，需要的改动都放在适配层。

`internal/media` 例外：它也来自 MyDouyin，但已经按 MyVideo 的需要改过（直播回看 `timeshift.go`、弹幕图层 `sprite_darwin.go`、建画面图层不等播放器的锁），归 MyVideo 自己维护，可以直接改，同步脚本不再覆盖它。

| 包 | 来源 | 谁可以 import |
| --- | --- | --- |
| `internal/bili` | `internal/bili` | 只有 `internal/vod/bilivod` |
| `internal/dy` | `internal/dy` | 只有 `internal/vod/dyvod` |
| `internal/sign` | `internal/sign` | 只有 `internal/dy` 和 `internal/site/douyin` |
| `internal/media` | `internal/media`（已自行维护，不再同步） | 任意（播放层） |
| `internal/netproxy` | `internal/netproxy` | 任意 |

`layers_test.go` 会检查上表的 import 规则。

## 分层

```
internal/app            界面：只认识 vod.Provider 及其可选能力（Auth、Interactor、LinkResolver、Swiper）/ site.Site
   │
internal/vod            MyVideo 自己的点播接口和数据类型
   │
internal/vod/bilivod    适配器：把 bili / dy 的类型翻译成 vod 的
internal/vod/dyvod
   │
internal/bili           原样复制的 MyDouyin 客户端
internal/dy
```

适配器对复制来的客户端只依赖一个小接口（`bilivod.client`、`dyvod.client`），并且有离线测试（`bilivod_test.go`、`dyvod_test.go`）把字段映射、候选流顺序、弹幕分段编号等固定下来。

## 同步上游

```bash
scripts/sync-mydouyin.sh ~/github/MyDouyin
go build ./... && go test -short ./...
```

同步后如果编译失败，只需要改对应的适配器（如 `internal/vod/bilivod`）；`internal/app` 不应受影响。
