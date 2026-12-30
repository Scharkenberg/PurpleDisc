BIN     := purpledisc
PKG     := ./cmd/purpledisc
MCPBIN  := purpledisc-mcp
MCPPKG  := ./cmd/purpledisc-mcp
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)
DIST    := dist

.PHONY: build mcp run test vet tidy clean cross pgo

# The profile go build reads is kept once, in corelib.
pgo:
	cp corelib/default.pgo cmd/purpledisc/default.pgo

build: pgo
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) $(PKG)
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(MCPBIN) $(MCPPKG)

# Build only the MCP server.
mcp:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(MCPBIN) $(MCPPKG)

run: build
	./$(BIN)

test:
	go test -race ./...

vet:
	go vet ./...

tidy:
	go mod tidy

clean:
	rm -rf $(BIN) $(MCPBIN) $(DIST) cmd/purpledisc/default.pgo

# The terminal app for Windows, cross-built with mingw-w64 (`brew install mingw-w64` /
# `apt install gcc-mingw-w64-x86-64`). The decoders and the audio output are C (cgo) on
# every OS, so macOS and Linux are built natively (.github/workflows/build-tui.yml).
cross: pgo
	@rm -rf $(DIST) && mkdir -p $(DIST)
	@command -v x86_64-w64-mingw32-gcc >/dev/null 2>&1 || \
		{ echo "error: the Windows build needs a C compiler for the decoders and the audio output; install mingw-w64 (x86_64-w64-mingw32-gcc)" >&2; exit 1; }
	CGO_ENABLED=1 CC=x86_64-w64-mingw32-gcc GOOS=windows GOARCH=amd64 \
		go build -trimpath -ldflags "$(LDFLAGS) -extldflags=-static" -o $(DIST)/$(BIN)-windows-amd64.exe $(PKG)
	@echo "built: $(DIST)/"
