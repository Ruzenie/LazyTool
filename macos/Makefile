GO_SRC := ../cmd/server
GO_BIN := LazyTool/Resources/lazy-tool-server
SCREEN_CAPTURE_BIN := LazyToolScreenCapture
APP_BUNDLE := build/LazyTool.app
APP_LOGO := LazyTool/Assets/AppLogo.png
APP_ICON := LazyTool/Resources/AppIcon.icns
APP_MARK := LazyTool/Resources/AppMark.png
APP_AGENT_AVATARS := LazyTool/Resources/AgentAvatars
ARCH := $(shell uname -m)

.PHONY: build-go build-go-dev build-icon build run clean bundle

build-go:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -o $(GO_BIN)-arm64 $(GO_SRC)
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -o $(GO_BIN)-amd64 $(GO_SRC)
	lipo -create -output $(GO_BIN) $(GO_BIN)-arm64 $(GO_BIN)-amd64
	rm -f $(GO_BIN)-arm64 $(GO_BIN)-amd64

build-go-dev:
	go build -o $(GO_BIN) $(GO_SRC)

build-icon:
	CLANG_MODULE_CACHE_PATH=/private/tmp/clang-module-cache TMPDIR=/private/tmp swift Scripts/build-app-icon.swift $(APP_LOGO) $(APP_ICON) $(APP_MARK)

build: build-go-dev
	swift build
	swift build --target LazyToolScreenCapture

bundle: build-icon build
	mkdir -p $(APP_BUNDLE)/Contents/MacOS
	mkdir -p $(APP_BUNDLE)/Contents/Resources/configs
	cp .build/arm64-apple-macosx/debug/LazyTool $(APP_BUNDLE)/Contents/MacOS/LazyTool
	cp $(APP_ICON) $(APP_BUNDLE)/Contents/Resources/AppIcon.icns
	cp $(APP_MARK) $(APP_BUNDLE)/Contents/Resources/AppMark.png
	rm -rf $(APP_BUNDLE)/Contents/Resources/AgentAvatars
	rm -rf $(APP_BUNDLE)/Contents/Resources/data
	mkdir -p $(APP_BUNDLE)/Contents/Resources/AgentAvatars
	cp $(APP_AGENT_AVATARS)/*.png $(APP_BUNDLE)/Contents/Resources/AgentAvatars/
	rm -f $(APP_BUNDLE)/Contents/Resources/AppLogo.png
	cp $(GO_BIN) $(APP_BUNDLE)/Contents/Resources/lazy-tool-server
	cp .build/arm64-apple-macosx/debug/$(SCREEN_CAPTURE_BIN) $(APP_BUNDLE)/Contents/Resources/$(SCREEN_CAPTURE_BIN)
	cp ../configs/server.yaml $(APP_BUNDLE)/Contents/Resources/configs/server.yaml
	cp ../configs/rules.yaml $(APP_BUNDLE)/Contents/Resources/configs/rules.yaml
	cp Info.plist $(APP_BUNDLE)/Contents/Info.plist
	codesign --force --deep --sign - $(APP_BUNDLE)

run: bundle
	open $(APP_BUNDLE)

clean:
	rm -f $(GO_BIN)
	rm -rf build/
	swift package clean
