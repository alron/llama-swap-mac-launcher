# Build settings. BUNDLE_ID is permanent (see CLAUDE.md), so it's defined
# only here.
APP_NAME       := Llama Swap Launcher
BUNDLE_ID      := com.my-wang.llama-swap-launcher
EXE            := llama-swap-launcher
VERSION        ?= 0.3.10
MIN_MACOS      := 15.0
SIGN_IDENTITY  ?= Developer ID Application: Dean Bailey (P56KW9H72P)
NOTARY_PROFILE ?= my-wang
# The team that signs the app, from SIGN_IDENTITY ("… (TEAMID)"); empty for
# an ad-hoc build. The wired limit's helper and the app require each other
# to be signed by it (TODO item 51).
TEAM = $(shell echo '$(SIGN_IDENTITY)' | sed -n 's/.*(\([A-Z0-9]*\))$$/\1/p')
# Shown in the About panel. UTC, so it doesn't depend on where it's built.
BUILD_DATE     := $(shell date -u +%Y-%m-%d)

DEV_APP := build/$(APP_NAME) Dev.app
DEV_ID  := $(BUNDLE_ID).dev
REL_APP := build/release/$(APP_NAME).app
REL_ZIP := build/release/Llama-Swap-Launcher-$(VERSION).zip
# Developer ID provisioning profiles, named <bundle id>.provisionprofile.
PROFILES ?= packaging/profiles
# The Homebrew tap's clone, which make publish updates (milestone 7).
TAP ?= ../homebrew-llama-swap-mac-launcher
# EXTRA_LDFLAGS adds to the app's link flags, for test builds only: say,
# -X github.com/alron/llama-swap-mac-launcher/internal/update.Caskroom=<dir>
# to try a restart on update (TODO item 65) without Homebrew.
EXTRA_LDFLAGS ?=

export GOOS        := darwin
export GOARCH      := arm64
export CGO_ENABLED := 1
# Without these, cgo targets the build machine's macOS version, and the app
# won't launch on anything older than that.
export CGO_CFLAGS  := -O2 -g -mmacosx-version-min=$(MIN_MACOS)
export CGO_LDFLAGS := -mmacosx-version-min=$(MIN_MACOS)

.PHONY: dev run release publish tap icons screenshots test vet lint sec vuln clean

# dev builds "Llama Swap Launcher Dev.app": the .dev bundle ID, signed with
# the Developer ID certificate, not notarized. The .app path contains
# spaces, so it can't be a make target; dev always rebuilds (go build's
# cache keeps that quick).
dev: build/AppIcon.icns
	$(call bundle,$(DEV_APP),$(DEV_ID),$(APP_NAME) Dev,--timestamp=none)

# The app icon, in every size macOS asks for: 16 and 32 pt from
# AppIcon-small.png (the centre llama alone), the rest from AppIcon.png.
build/AppIcon.icns: packaging/AppIcon.png packaging/AppIcon-small.png
	rm -rf build/AppIcon.iconset
	mkdir -p build/AppIcon.iconset
	for s in 16 32 128 256 512; do \
		src=packaging/AppIcon.png; [ $$s -le 32 ] && src=packaging/AppIcon-small.png; \
		sips -z $$s $$s $$src --out build/AppIcon.iconset/icon_$${s}x$${s}.png >/dev/null && \
		sips -z $$((s*2)) $$((s*2)) $$src --out build/AppIcon.iconset/icon_$${s}x$${s}@2x.png >/dev/null || exit 1; \
	done
	iconutil -c icns build/AppIcon.iconset -o $@

# icons regenerates both icon masters from the source art; see
# packaging/mkicon. Commit the results.
icons:
	cd packaging/mkicon && CGO_ENABLED=0 GOOS= GOARCH= go run . -src ../art/llama-swap-launcher.png -out ..

# run launches the dev app through LaunchServices, which is how it gets its
# own Local Network permission. Note that `open` passes this shell's
# environment to the app; a Finder launch doesn't.
# The README's screenshots (docs/screenshots.md): each PNG in DIR that the
# README uses, converted to sRGB and re-encoded without metadata, into
# docs/images. Look every one over before committing it.
screenshots:
	@test -n "$(DIR)" || { echo "usage: make screenshots DIR=<folder with the new captures>" >&2; exit 2; }
	go run ./packaging/screenshots convert -out docs/images "$(DIR)"

run: dev
	open "$(DEV_APP)"

# release builds the app under the release bundle ID with a secure
# timestamp, has Apple notarize it, staples the ticket, and zips the result
# for distribution (the zip is zipped again after stapling, so it carries
# the ticket). It ends with Gatekeeper's own assessment and the zip's
# SHA-256, which a Homebrew cask needs.
release: build/AppIcon.icns
	$(call bundle,$(REL_APP),$(BUNDLE_ID),$(APP_NAME),--timestamp)
	rm -f "$(REL_ZIP)"
	ditto -c -k --norsrc --noextattr --keepParent "$(REL_APP)" "$(REL_ZIP)"
	packaging/notarize.sh "$(REL_ZIP)" "$(REL_APP)" "$(NOTARY_PROFILE)"
	rm -f "$(REL_ZIP)"
	# Without --norsrc --noextattr, ditto adds ._ files for extended
	# attributes, which unzip leaves in the bundle, breaking its seal.
	ditto -c -k --norsrc --noextattr --keepParent "$(REL_APP)" "$(REL_ZIP)"
	spctl --assess --type execute --verbose=2 "$(REL_APP)"
	packaging/check-zip.sh "$(REL_ZIP)" "$(APP_NAME)"
	shasum -a 256 "$(REL_ZIP)"

# publish puts the release built above on GitHub, with CHANGELOG.md's notes
# for this version, then points the Homebrew cask in the tap at it (tap).
# packaging/publish.sh and tap.sh say what they check first; with DRY_RUN=1
# they stop after the checks and show the notes and the cask's change. The
# signing keys never leave this Mac, so releases are built here, not in
# GitHub Actions.
publish:
	DRY_RUN="$(DRY_RUN)" packaging/publish.sh "$(VERSION)" "$(REL_ZIP)" "$(APP_NAME)" "$(EXE)"
	DRY_RUN="$(DRY_RUN)" packaging/tap.sh "$(VERSION)" "$(REL_ZIP)" "$(TAP)"

# tap points the cask at this version's release, which must be on GitHub:
# what publish does last, again, if that step failed (milestone 7).
tap:
	DRY_RUN="$(DRY_RUN)" packaging/tap.sh "$(VERSION)" "$(REL_ZIP)" "$(TAP)"

test:
	go test ./...

vet:
	go vet ./...

lint: vet
	@unformatted=$$(gofmt -l cmd internal packaging); \
	if [ -n "$$unformatted" ]; then echo "gofmt: not formatted: $$unformatted" >&2; exit 1; fi
	staticcheck ./...

# sec runs gosec, which catches things vet and staticcheck don't. Run it at
# stable points; CLAUDE.md records which findings are accepted and why.
sec:
	gosec -quiet ./...

# vuln reports known vulnerabilities in the code the app actually calls.
vuln:
	govulncheck ./...

clean:
	rm -rf build

# bundle <app path>,<bundle id>,<display name>,<extra codesign flags>
# It refuses to replace an app that's running, whose bundle it would delete.
define bundle
	@if pgrep -f "$(1)/Contents/MacOS/" >/dev/null; then \
		echo "$(1) is running; quit it before rebuilding" >&2; exit 1; fi
	rm -rf "$(1)"
	mkdir -p "$(1)/Contents/MacOS" "$(1)/Contents/Helpers" "$(1)/Contents/Resources"
	cp build/AppIcon.icns "$(1)/Contents/Resources/AppIcon.icns"
	go build -trimpath -ldflags "-X main.bundleID=$(2) -X main.version=$(VERSION) -X main.buildDate=$(BUILD_DATE) -X main.teamID=$(TEAM) $(EXTRA_LDFLAGS)" \
		-o "$(1)/Contents/MacOS/$(EXE)" ./cmd/llama-swap-launcher
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.bundleID=$(2) -X main.version=$(VERSION)" \
		-o "$(1)/Contents/Helpers/llsl" ./cmd/llsl
	@# The GPU wired memory limit's helper, run as root by launchd once the
	@# user approves it (TODO item 51), and its LaunchDaemon plist.
	go build -trimpath -ldflags "-X main.client=$(2) -X main.team=$(TEAM)" \
		-o "$(1)/Contents/Helpers/wired-limit" ./cmd/wired-limit
	mkdir -p "$(1)/Contents/Library/LaunchDaemons"
	sed -e 's/@BUNDLE_ID@/$(2)/g' packaging/wired-limit.plist.in > "$(1)/Contents/Library/LaunchDaemons/$(2).wired-limit.plist"
	plutil -lint -s "$(1)/Contents/Library/LaunchDaemons/$(2).wired-limit.plist"
	sed -e 's/@BUNDLE_ID@/$(2)/' -e 's/@APP_NAME@/$(3)/' -e 's/@EXE@/$(EXE)/' \
		-e 's/@VERSION@/$(VERSION)/' -e 's/@MIN_MACOS@/$(MIN_MACOS)/' \
		packaging/Info.plist.in > "$(1)/Contents/Info.plist"
	plutil -lint -s "$(1)/Contents/Info.plist"
	@# With its Developer ID provisioning profile (git-ignored; TODO item 60),
	@# the app is signed with the entitlements the profile grants, which
	@# time-sensitive notifications need. Without one (ad-hoc builds, CI),
	@# it's signed without, and they post at the ordinary level.
	@rm -f "build/$(2).entitlements"
	@if [ "$(SIGN_IDENTITY)" != "-" ] && [ -f "$(PROFILES)/$(2).provisionprofile" ]; then \
		echo "embedding $(PROFILES)/$(2).provisionprofile"; \
		install -m 644 "$(PROFILES)/$(2).provisionprofile" "$(1)/Contents/embedded.provisionprofile" && \
		packaging/entitlements.sh "$(PROFILES)/$(2).provisionprofile" $(2) "$(SIGN_IDENTITY)" "build/$(2).entitlements"; \
	else \
		echo "note: no provisioning profile for $(2), so notifications won't be time-sensitive"; \
	fi
	codesign --force --options runtime $(4) --identifier $(2).llsl \
		--sign "$(SIGN_IDENTITY)" "$(1)/Contents/Helpers/llsl"
	codesign --force --options runtime $(4) --identifier $(2).wired-limit \
		--sign "$(SIGN_IDENTITY)" "$(1)/Contents/Helpers/wired-limit"
	codesign --force --options runtime $(4) \
		$$([ -f "build/$(2).entitlements" ] && echo --entitlements "build/$(2).entitlements") \
		--sign "$(SIGN_IDENTITY)" "$(1)"
	codesign --verify --strict "$(1)"
	packaging/check-build.sh "$(1)" $(MIN_MACOS)
	@echo "built $(1)"
endef
