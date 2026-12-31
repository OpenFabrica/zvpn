.PHONY: app notices windows-helper windows test run icons release

SIGN_IDENTITY ?= Developer ID Application
PLATFORMS ?= $(shell go env GOOS)/$(shell go env GOARCH)
RELEASE_PLATFORMS := darwin/arm64,darwin/amd64,windows/amd64
WINTUN_VERSION := 0.14.1
WINTUN_SHA256 := 07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51
MYGO_BUILD_FLAGS ?= -skip-dmg -skip-notarize
UPDATE_KEY ?= $(HOME)/Library/Application Support/mygo/update-keys/zvpn/mygo-update.key

app: notices
	mkdir -p .work
	for arch in arm64 amd64; do CGO_ENABLED=0 GOOS=darwin GOARCH=$$arch go build -trimpath -ldflags="-s -w" -o ".work/zvpn-net-$$arch" ./cmd/zvpn-net || exit 1; done
	lipo -create -output .work/zvpn-net .work/zvpn-net-arm64 .work/zvpn-net-amd64
	@set -eu; \
	helper=internal/network/zvpn-net; \
	generated=internal/network/helper_generated_darwin.go; \
	trap 'rm -f "$$helper" "$$generated"' EXIT; \
	cp .work/zvpn-net "$$helper"; \
	printf 'package network\n\nimport _ "embed"\n\n//go:embed zvpn-net\nvar builtHelper []byte\n\nfunc init() { embeddedHelper = builtHelper }\n' >"$$generated"; \
	go tool mygo build -platform "$(PLATFORMS)" -sign "$(SIGN_IDENTITY)" $(MYGO_BUILD_FLAGS); \
	for platform in $$(echo "$(PLATFORMS)" | tr ',' ' '); do \
	  case "$$platform" in darwin/*) codesign --verify --deep --strict "build/$$(echo "$$platform" | tr / -)/ZVPN.app";; esac; \
	done

notices:
	mkdir -p .work
	@set -eu; \
	{ cat third_party/univpn/LICENSE; \
	  printf '\n\nWintun\n'; cat third_party/wintun/LICENSE.txt; \
	  printf '\n\nLucide\n'; cat resources/icons/LICENSE; \
	  for system in darwin windows; do \
	    GOOS=$$system GOARCH=amd64 go list -deps -f '{{if and .Module (not .Module.Main)}}{{.Module.Dir}}{{end}}' . ./cmd/zvpn-net; \
	  done | sort -u | \
	    while IFS= read -r dir; do printf '\n\n%s\n' "$$(basename "$$dir")"; cat "$$dir/LICENSE" 2>/dev/null || cat "$$dir/COPYING"; done; \
	} >.work/ThirdPartyNotices.txt

windows-helper:
	@command -v makensis >/dev/null || { echo "缺少 NSIS，先运行 brew install makensis" >&2; exit 1; }
	mkdir -p .work resources/windows-amd64
	@set -eu; \
	archive=.work/wintun-$(WINTUN_VERSION).zip; \
	test -f "$$archive" || curl -sSfL -o "$$archive" "https://www.wintun.net/builds/wintun-$(WINTUN_VERSION).zip"; \
	echo "$(WINTUN_SHA256)  $$archive" | shasum -a 256 -c -; \
	unzip -q -o -j "$$archive" wintun/bin/amd64/wintun.dll -d resources/windows-amd64
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o resources/windows-amd64/zvpn-net.exe ./cmd/zvpn-net

windows: notices windows-helper
	go tool mygo build -platform windows/amd64 -skip-notarize

run: app
	open "build/$$(go env GOOS)-$$(go env GOARCH)/ZVPN.app"

test:
	go test -race ./...
	go vet ./...

icons:
	for name in icon tray online; do rsvg-convert "artwork/$$name.svg" -o "resources/$$name.png"; done
	for name in tray online; do sed 's/#000/#fff/g' "artwork/$$name.svg" | rsvg-convert -o "resources/$$name-light.png"; done

release: windows-helper
	@set -eu; \
	version=$$(python3 -c 'import json; print(json.load(open("mygo.json"))["version"])'); \
	case "$$version" in *-dev*) echo "版本号 $$version 带开发标记，不能发版" >&2; exit 1;; esac; \
	test -z "$$(git status --porcelain --untracked-files=no)" || { echo "有未提交的改动" >&2; exit 1; }; \
	test "$$(git rev-parse "v$$version^{commit}")" = "$$(git rev-parse HEAD)" || { echo "标签 v$$version 不在当前提交上" >&2; exit 1; }; \
	git merge-base --is-ancestor "v$$version" origin/main || { echo "标签 v$$version 不在 origin/main 上" >&2; exit 1; }; \
	grep -q "^## $$version" CHANGELOG.md || { echo "CHANGELOG.md 缺少 $$version" >&2; exit 1; }; \
	MYGO_UPDATER_PRIVATE_KEY=$$(cat "$(UPDATE_KEY)") $(MAKE) app PLATFORMS="$(RELEASE_PLATFORMS)" MYGO_BUILD_FLAGS=-upload
