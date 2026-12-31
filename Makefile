.PHONY: app test run icons release

SIGN_IDENTITY ?= Developer ID Application
MYGO_BUILD_FLAGS ?= -skip-dmg -skip-notarize
UPDATE_KEY ?= $(HOME)/Library/Application Support/mygo/update-keys/zvpn/mygo-update.key

app:
	mkdir -p .work
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o .work/zvpn-net ./cmd/zvpn-net
	@set -eu; \
	{ cat third_party/univpn/LICENSE; \
	  go list -deps -f '{{if and .Module (not .Module.Main)}}{{.Module.Dir}}{{end}}' . | sort -u | \
	    while IFS= read -r dir; do printf '\n\n%s\n' "$$(basename "$$dir")"; cat "$$dir/LICENSE"; done; \
	} >.work/ThirdPartyNotices.txt
	@set -eu; \
	helper=internal/network/zvpn-net; \
	generated=internal/network/helper_generated.go; \
	trap 'rm -f "$$helper" "$$generated"' EXIT; \
	cp .work/zvpn-net "$$helper"; \
	printf 'package network\n\nimport _ "embed"\n\n//go:embed zvpn-net\nvar builtHelper []byte\n\nfunc init() { embeddedHelper = builtHelper }\n' >"$$generated"; \
	go tool mygo build -sign "$(SIGN_IDENTITY)" $(MYGO_BUILD_FLAGS); \
	codesign --verify --deep --strict "build/$$(go env GOOS)-$$(go env GOARCH)/ZVPN.app"

run: app
	open "build/$$(go env GOOS)-$$(go env GOARCH)/ZVPN.app"

test:
	go test -race ./...
	go vet ./...

icons:
	for name in icon tray online; do rsvg-convert "artwork/$$name.svg" -o "resources/$$name.png"; done

release:
	@set -eu; \
	version=$$(python3 -c 'import json; print(json.load(open("mygo.json"))["version"])'); \
	case "$$version" in *-dev*) echo "版本号 $$version 带开发标记，不能发版" >&2; exit 1;; esac; \
	test -z "$$(git status --porcelain --untracked-files=no)" || { echo "有未提交的改动" >&2; exit 1; }; \
	test "$$(git rev-parse "v$$version^{commit}")" = "$$(git rev-parse HEAD)" || { echo "标签 v$$version 不在当前提交上" >&2; exit 1; }; \
	git merge-base --is-ancestor "v$$version" origin/main || { echo "标签 v$$version 不在 origin/main 上" >&2; exit 1; }; \
	grep -q "^## $$version" CHANGELOG.md || { echo "CHANGELOG.md 缺少 $$version" >&2; exit 1; }; \
	MYGO_UPDATER_PRIVATE_KEY=$$(cat "$(UPDATE_KEY)") $(MAKE) app MYGO_BUILD_FLAGS=-upload
