# MyVideo

Go + MyGo live-streaming desktop client (Huya, Bilibili, Douyin). Verify with `go test -short ./...` and `go vet ./...`; network checks with `go run ./cmd/sitecheck <site>`.

UI follows `DESIGN.md` (section 0 overrides the Spotify base); theme tokens and pill/chip helpers live in `internal/app/theme.go`.

Developer handbook (layout, env vars, CI, release flow, update policy): `docs/DEVELOPMENT.md` — keep it in sync when changing those. Never re-enable `updates` in `mygo.json` (MyGo self-update gets the unsigned Windows exe flagged by Defender).
