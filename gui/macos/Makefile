# Build the macOS SwiftUI app. `make app` produces PurpleDisc.app; `make run` opens it.
ROOT    := ../..
CONFIG  := release
APP     := PurpleDisc.app
BIN     := PurpleDisc
SWIFT_FLAGS := -c $(CONFIG) --arch arm64 --arch x86_64
# As Package.swift and Info.plist, so the Go archive and the Swift link target agree.
export MACOSX_DEPLOYMENT_TARGET := 13.0

.PHONY: all corelib fonts build app run clean

all: app

# Compile the Go engine to a universal (arm64 + x86_64) C static archive so the
# app runs on both Apple Silicon and Intel Macs.
# The audio backend is GOOS-selected: macOS uses oto automatically (malgo's
# CoreAudio callback is unreliable here — choppy playback), so no build tag is
# needed. Trade-off: no output-device selection on macOS (Linux/Windows keep it).
corelib:
	cd $(ROOT) && CGO_ENABLED=1 GOOS=darwin GOARCH=arm64 go build -buildmode=c-archive \
		-o gui/macos/Clib/libdeezercore-arm64.a ./corelib
	cd $(ROOT) && CGO_ENABLED=1 GOOS=darwin GOARCH=amd64 go build -buildmode=c-archive \
		-o gui/macos/Clib/libdeezercore-amd64.a ./corelib
	lipo -create Clib/libdeezercore-arm64.a Clib/libdeezercore-amd64.a \
		-output Clib/libdeezercore.a
	cp Clib/libdeezercore-arm64.h Clib/libdeezercore.h

# Inter is kept once, in assets/fonts; SwiftPM bundles only what is under the package.
fonts:
	mkdir -p Sources/PurpleDisc/Resources/Fonts
	cp $(ROOT)/assets/fonts/InterVariable.ttf $(ROOT)/assets/fonts/Inter-OFL.txt Sources/PurpleDisc/Resources/Fonts/
	cp $(ROOT)/internal/audio/cdec/faad2/COPYING Sources/PurpleDisc/Resources/Fonts/FAAD2-COPYING.txt
	cp $(ROOT)/internal/audio/cdec/faac/COPYING Sources/PurpleDisc/Resources/Fonts/FAAC-COPYING.txt

# The signing identity: - signs ad hoc; a "Developer ID Application: …" name signs for distribution.
SIGN_ID ?= -

build: corelib fonts
	swift build $(SWIFT_FLAGS)

# Assemble a double-clickable universal .app bundle.
app: build
	rm -rf $(APP)
	mkdir -p $(APP)/Contents/MacOS $(APP)/Contents/Resources
	cp Info.plist $(APP)/Contents/Info.plist
	# SwiftPM names its products folder, which differs between its build systems.
	cp "$$(swift build $(SWIFT_FLAGS) --show-bin-path)/$(BIN)" $(APP)/Contents/MacOS/$(BIN)
	# Both architectures, each for the oldest macOS supported.
	lipo -archs $(APP)/Contents/MacOS/$(BIN) | grep arm64 | grep x86_64
	test "$$(vtool -show-build $(APP)/Contents/MacOS/$(BIN) | grep -c 'minos $(MACOSX_DEPLOYMENT_TARGET)')" -eq 2
	# NowPlaying came with macOS 27: linked weakly, or the app would not start on an older one.
	otool -l $(APP)/Contents/MacOS/$(BIN) | grep -A2 'cmd LC_LOAD_WEAK_DYLIB' | grep /NowPlaying.framework/
	cp $(ROOT)/assets/PurpleDisc.icns $(APP)/Contents/Resources/PurpleDisc.icns
	# Localized resources (Bundle.module). Its generated accessor searches
	# Bundle.main.resourceURL, so the .bundle must sit in Contents/Resources —
	# without this copy Bundle.module fatalErrors at runtime.
	cp -R "$$(swift build $(SWIFT_FLAGS) --show-bin-path)/PurpleDisc_PurpleDisc.bundle" \
		$(APP)/Contents/Resources/
	# Signed with the hardened runtime (ad hoc unless SIGN_ID names a Developer ID), so
	# Gatekeeper and `codesign --verify` accept the bundle; notarize a Developer ID build.
	codesign --force --deep --options runtime --entitlements PurpleDisc.entitlements -s "$(SIGN_ID)" $(APP)
	codesign --verify --strict $(APP)
	@echo "built $(APP) (universal, signed as $(SIGN_ID))"

run: app
	open $(APP)

clean:
	rm -rf .build $(APP) Clib/libdeezercore*.a Clib/libdeezercore*.h Sources/PurpleDisc/Resources/Fonts
