# Mimi Build System
# Version information (can be overridden)

VERSION := `git describe --tags --always --dirty 2>/dev/null || echo "dev"`
# The nearest release tag without its v, for the bundle version numbers.
SHORT_VERSION := `git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//' | grep . || echo "0.0.0"`
GIT_COMMIT := `git rev-parse --short HEAD 2>/dev/null || echo "unknown"`
BUILD_DATE := `date -u +"%Y-%m-%dT%H:%M:%SZ"`

# Ldflags for version injection

LDFLAGS := "-s -w -X github.com/y3owk1n/mimi/cmd/mimi/cmd.Version=" + VERSION + " -X github.com/y3owk1n/mimi/cmd/mimi/cmd.GitCommit=" + GIT_COMMIT + " -X github.com/y3owk1n/mimi/cmd/mimi/cmd.BuildDate=" + BUILD_DATE

# Default build
default: build

# Build the binary
build:
    @echo "Building Mimi..."
    @echo "Version: {{ VERSION }}"
    {{ if os() == "windows" { "CGO_ENABLED=0" } else { "CGO_ENABLED=1" } }} go build -ldflags="{{ LDFLAGS }}" -o bin/mimi{{ if os() == "windows" { ".exe" } else { "" } }} ./cmd/mimi
    @echo "✓ Build complete: bin/mimi"

build-darwin:
    @echo "Building Mimi for macOS..."
    mkdir -p bin
    CGO_ENABLED=1 go build -ldflags="{{ LDFLAGS }}" -o bin/mimi-darwin ./cmd/mimi
    @echo "✓ Build complete: bin/mimi-darwin"

release:
    @echo "Building release version..."
    @echo "Version: {{ VERSION }}"
    @echo "Commit: {{ GIT_COMMIT }}"
    @echo "Date: {{ BUILD_DATE }}"
    CGO_ENABLED=1 go build -ldflags="{{ LDFLAGS }}" -trimpath -o bin/mimi ./cmd/mimi
    @echo "✓ Release build complete: bin/mimi"

# Usage: just release-ci-darwin arm64 v1.2.3
release-ci-darwin ARCH VERSION_OVERRIDE:
    @echo "Building release artifact (darwin/{{ ARCH }}) for CI..."
    @echo "Version: {{ VERSION_OVERRIDE }}"
    @echo "Commit: {{ GIT_COMMIT }}"
    @echo "Date: {{ BUILD_DATE }}"
    mkdir -p bin
    CGO_ENABLED=1 GOOS=darwin GOARCH={{ ARCH }} go build -ldflags="-s -w -X github.com/y3owk1n/mimi/cmd/mimi/cmd.Version={{ VERSION_OVERRIDE }} -X github.com/y3owk1n/mimi/cmd/mimi/cmd.GitCommit={{ GIT_COMMIT }} -X github.com/y3owk1n/mimi/cmd/mimi/cmd.BuildDate={{ BUILD_DATE }}" -trimpath -o bin/mimi-darwin-{{ ARCH }} ./cmd/mimi
    @echo "✓ Release artifact for darwin/{{ ARCH }} built successfully"

# Bundle the application
bundle: release
    @echo "Bundling Mimi..."
    mkdir -p build/Mimi.app/Contents/{MacOS,Resources}

    cp -r bin/mimi build/Mimi.app/Contents/MacOS/mimi

    cp resources/icon.icns build/Mimi.app/Contents/Resources/icon.icns
    cp resources/Mimi.entitlements build/Mimi.app/Contents/Resources/Mimi.entitlements

    sed \
        -e "s/BUNDLE_VERSION/{{ SHORT_VERSION }}/g" \
        -e "s/SHORT_VERSION/{{ SHORT_VERSION }}/g" \
        -e "s/BUILD_ID/{{ VERSION }}/g" \
        resources/Info.plist.template > build/Mimi.app/Contents/Info.plist

    codesign --force --deep --sign - --entitlements resources/Mimi.entitlements --options runtime build/Mimi.app

    @echo "✓ Bundle complete: build/Mimi.app"

# Rebuild resources/icon.icns from resources/icon.svg. macOS 27 draws a grey
# plate behind an icon file that has 16 or 32 point sizes, so this makes only
# the larger ones.
icon:
    rm -rf build/icon.iconset
    mkdir -p build/icon.iconset
    for size in 128 256 512; do \
        sips -s format png -z $size $size resources/icon.svg --out build/icon.iconset/icon_${size}x${size}.png; \
        sips -s format png -z $((size * 2)) $((size * 2)) resources/icon.svg --out build/icon.iconset/icon_${size}x${size}@2x.png; \
    done
    iconutil -c icns -o resources/icon.icns build/icon.iconset

# Run tests
#
# A build tag adds files to a build, it never narrows the build to them, so the
# `integration` build already contains every unit test. `test` therefore runs
# the tagged pass alone: one pass, both tiers, each test exactly once. This
# holds only while nothing carries a negated constraint — a `//go:build
# !integration` file would drop out of that pass and stop being run at all.
#
# Only the running of the tier is skipped without an Accessibility grant. The
# tagged files still compile here and are still vetted by `just vet`.

# Run every test once (unit tier + integration tier)
test: test-integration
    @echo "✓ All tests complete"

# Run the unit tier alone — no Accessibility grant needed
test-unit:
    @echo "Running unit tests..."
    go test -v ./...

# Run every test with the integration tier enabled
test-integration:
    @echo "Running tests with the integration tier enabled..."
    go test -tags=integration -v ./...

# Run every test once under the race detector (unit tier + integration tier)
test-race: test-race-integration
    @echo "✓ All race-detected tests complete"

# Run the unit tier alone under the race detector
test-race-unit:
    @echo "Running unit tests with race detection..."
    go test -race -v ./...

# Run every test with the integration tier enabled, under the race detector
test-race-integration:
    @echo "Running tests with the integration tier enabled, with race detection..."
    go test -tags=integration -race -v ./...

test-all: test test-race

fmt-check:
    #!/usr/bin/env bash
    echo "Not checking formatting for go files... It will be checked in lint"
    echo "Checking Objective-C file formatting..."
    EXIT_CODE=0
    while IFS= read -r -d '' file; do
        case "$file" in *.c) af=file.c;; *) af=file.m;; esac
        OUTPUT=$(clang-format --dry-run -Werror --style=file --assume-filename="$af" "$file" 2>&1)
        RESULT=$?
        # Filter out the "does not support C++" warnings
        FILTERED=$(echo "$OUTPUT" | grep -v "Configuration file(s) do(es) not support C++")
        if [ -n "$FILTERED" ]; then
            echo "$FILTERED"
        fi
        if [ $RESULT -ne 0 ] && [ -n "$FILTERED" ]; then
            EXIT_CODE=1
        fi
    done < <(find internal/native internal/systray internal/permissions \( -name "*.h" -o -name "*.m" -o -name "*.c" \) -print0)
    if [ $EXIT_CODE -ne 0 ]; then
        echo "Some Objective-C files are not properly formatted. Run 'just fmt' to fix them."
        exit 1
    fi
    echo "✓ All Objective-C files are properly formatted"

# Generate man pages
genman OUTPUT_DIR="build/man":
    @echo "Generating man pages..."
    go run -ldflags="-X github.com/y3owk1n/mimi/cmd/mimi/cmd.Version={{ VERSION }}" ./cmd/genman {{ OUTPUT_DIR }}
    @echo "✓ Man pages generated in {{ OUTPUT_DIR }}/"

# Clean build artifacts
clean:
    @echo "Cleaning build artifacts..."
    rm -rf bin/
    rm -rf build/
    rm -rf *.app
    @echo "✓ Clean complete"

# Format code
fmt:
    @echo "Formatting Go files..."
    golangci-lint fmt
    golangci-lint run --fix
    @echo "Formatting Objective-C files..."
    @find internal/native internal/systray internal/permissions \( -name "*.h" -o -name "*.m" -o -name "*.c" \) -exec sh -c 'case "$1" in *.c) af=file.c;; *) af=file.m;; esac; clang-format -i --style=file --assume-filename="$af" "$1"' _ {} \;
    @echo "✓ Format complete"

# Lint code
lint:
    @echo "Linting code..."
    golangci-lint run
    @echo "Linting Objective-C files..."
    echo "Skipping Objective-C linting due to header issues"
    @echo "✓ Lint complete"

# Two passes: the tagged build is the only one that sees `//go:build
# integration` files at all, and the untagged build is the one everything
# else — `just build`, `just test-unit`, every editor — compiles under.

# Vet
vet:
    @echo "Vetting code..."
    go vet ./...
    go vet -tags=integration ./...
    @echo "✓ Vet complete"

# Download dependencies
deps:
    @echo "Downloading dependencies..."
    go mod download
    go mod tidy
    @echo "✓ Dependencies updated"

# Verify dependencies
verify:
    @echo "Verifying dependencies..."
    go mod verify
    @echo "✓ Dependencies verified"
