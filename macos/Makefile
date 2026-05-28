GO_SRC := ../cmd/server
GO_BIN := LazyTool/Resources/lazy-tool-server
APP_BUNDLE := build/LazyTool.app
ARCH := $(shell uname -m)

.PHONY: build-go build-go-dev build run clean bundle

build-go:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -o $(GO_BIN)-arm64 $(GO_SRC)
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -o $(GO_BIN)-amd64 $(GO_SRC)
	lipo -create -output $(GO_BIN) $(GO_BIN)-arm64 $(GO_BIN)-amd64
	rm -f $(GO_BIN)-arm64 $(GO_BIN)-amd64

build-go-dev:
	go build -o $(GO_BIN) $(GO_SRC)

build: build-go-dev
	swift build

bundle: build
	mkdir -p $(APP_BUNDLE)/Contents/MacOS
	mkdir -p $(APP_BUNDLE)/Contents/Resources
	cp .build/arm64-apple-macosx/debug/LazyTool $(APP_BUNDLE)/Contents/MacOS/LazyTool
	cp $(GO_BIN) $(APP_BUNDLE)/Contents/Resources/lazy-tool-server
	cp Info.plist $(APP_BUNDLE)/Contents/Info.plist

run: bundle
	open $(APP_BUNDLE)

clean:
	rm -f $(GO_BIN)
	rm -rf build/
	swift package clean
