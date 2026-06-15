#!/bin/sh
# Runs the swift-testing suites. `swift test` does not discover swift-testing
# tests with the CommandLineTools-linked Testing.framework setup in
# Package.swift, so we build the test bundle and execute it directly.
set -e
cd "$(dirname "$0")/.."
swift build --build-tests
exec .build/debug/LazyToolPackageTests.xctest/Contents/MacOS/LazyToolPackageTests "$@"
