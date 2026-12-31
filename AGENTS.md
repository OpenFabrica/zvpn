# Repository Guidelines

## Project Structure & Module Organization

ZVPN is a macOS and Windows VPN client built with Go and MyGo. Start with `main.go` for the application lifecycle and `view.go` for the native UI. The profile editor, gateway inspection, preferences, and menu bar live in separate files at the repository root.

- `internal/profile/` reads and edits UniVPN INI files.
- `internal/tunnel/` manages login, gateway inspection, and packet forwarding.
- `internal/network/` handles split routes, macOS utun interfaces, and Windows Wintun adapters. `cmd/zvpn-net/` contains the privileged helper.
- `third_party/univpn/` contains adapted protocol, proxy, and network stack code. Document local adaptations in its README and retain the license.
- `artwork/` holds SVG sources. `resources/` holds generated PNGs and brand SVGs.
- `README.md` is in English and `README.zh-CN.md` is in Chinese. Change them together.
- `designs/` holds interactive HTML mockups. The app does not use them.

## Build, Test, and Development Commands

Use macOS with Go 1.27.3 or automatic toolchain selection. Run commands from the repository root.

- `go run .` starts the UI with local proxy support only.
- `make app` builds the helper, embeds it in the app, packages the app, signs it with Developer ID, and verifies the signature. Pass `SIGN_IDENTITY=-` to sign ad hoc.
- `make windows` builds the Windows installer on macOS or Linux. It needs NSIS.
- `make run` builds and opens `build/darwin-<arch>/ZVPN.app` with system tunnel support.
- `make test` runs `go test -race ./...` and `go vet ./...`.
- `make release` checks the release rules, then notarizes and uploads a draft GitHub release. 发版时先读 docs/release.md。
- `make icons` regenerates PNGs using librsvg’s `rsvg-convert`.

## Coding Style & Naming Conventions

Run `gofmt -w` on changed Go files. Use tabs for indentation, lowercase package names, and Go’s mixed-case identifiers. Keep initialisms uppercase, as in `VIP` and `DialTLS`. Use `_darwin.go` and `_windows.go` for platform-specific code.

## Testing Guidelines

Place `TestXxx` functions in adjacent `*_test.go` files. Use Go’s `testing` package, MyGo’s `ui.NewTester` for interactions, and loopback gateways for protocol tests. Run `go test -run TestEditRoundTrip ./internal/profile` for a focused check. Cover failure and cleanup paths. No numeric coverage threshold is configured. See [validation notes](docs/validation.md) for opt-in checks.

## Security & Configuration

Keep credentials, certificates, private INI files, and logs out of commits. Test edits on temporary copies. Preserve certificate checks and verify that disconnecting removes only routes created by ZVPN.

## Commit & Pull Request Guidelines

Prefer short imperative subjects such as `Preserve comments when editing profiles`. Describe the change, link relevant issues, list tests run, and include redacted screenshots for UI changes.
