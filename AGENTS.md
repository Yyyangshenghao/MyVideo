# MyVideo

Go + MyGo live-streaming desktop client (Huya, Bilibili, Douyin). Verify with `go test -short ./...` and `go vet ./...`; network checks with `go run ./cmd/sitecheck <site>`.

UI follows `DESIGN.md`; theme tokens (incl. per-platform accents, `themeFor`) and pill/chip helpers live in `internal/app/theme.go`.

Developer handbook (layout, env vars, CI, release flow, update policy): `docs/DEVELOPMENT.md` — keep it in sync when changing those. Never re-enable `updates` in `mygo.json` (MyGo self-update gets the unsigned Windows exe flagged by Defender).

Tests are mandatory, not optional: every behavior change or bug fix ships with a test that fails without it (check by reverting). Player-window layering (ZIndex, HitTest, PassThrough, shades, HUD layout) must keep `TestHUDControlsReachable` (`internal/app/hudreach_test.go`) passing, and new overlays or controls get a scenario there — it builds each player window whole and checks every control is clickable and not dimmed.
