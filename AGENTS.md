# MyVideo

Go + MyGo live-streaming desktop client (Huya, Bilibili, Douyin). Verify with `go test -short ./...` and `go vet ./...`; network checks with `go run ./cmd/sitecheck <site>`.

UI follows `DESIGN.md` (section 0 overrides the Spotify base); theme tokens and pill/chip helpers live in `internal/app/theme.go`.
