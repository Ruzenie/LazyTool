GO_SRC := ../cmd/server
GO_BIN := LazyTool/Resources/lazy-tool-server
ARCH := $(shell uname -m)

.PHONY: build-go build run clean

build-go:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -o $(GO_BIN)-arm64 $(GO_SRC)
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -o $(GO_BIN)-amd64 $(GO_SRC)
	lipo -create -output $(GO_BIN) $(GO_BIN)-arm64 $(GO_BIN)-amd64
	rm -f $(GO_BIN)-arm64 $(GO_BIN)-amd64

build-go-dev:
	go build -o $(GO_BIN) $(GO_SRC)

build: build-go-dev
	swift build

run: build-go-dev
	swift run LazyTool

clean:
	rm -f $(GO_BIN)
	swift package clean
