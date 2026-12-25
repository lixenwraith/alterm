BINARY := alterm
SRC := ./cmd/alterm
BIN_DIR := bin
# Not GOFLAGS/LDFLAGS: the go command and the C linker read those themselves.
GO_BUILDFLAGS ?= -trimpath
GO_LDFLAGS ?= -s -w
TAGS ?=
# FreeBSD packages each Go release under its own name: go.mod's 1.27 is go127.
GO_DEFAULT != uname -s | grep -q FreeBSD && sed -n 's/^go \([0-9]*\)\.\([0-9]*\).*/go\1\2/p' go.mod 2>/dev/null | grep . || echo go
GO ?= $(GO_DEFAULT)
# SIMD builds with GOEXPERIMENT=simd, under which lixenwraith/terminal's cell
# diff runs on AVX2 or NEON: auto where the toolchain takes the experiment, 1 to
# insist on it, 0 to leave it out.
SIMD ?= auto
GOEXP != case '$(SIMD)' in 1) ;; auto) GOEXPERIMENT=simd $(GO) env GOEXPERIMENT >/dev/null 2>&1 || exit 0 ;; *) exit 0 ;; esac; \
	e='$(GOEXPERIMENT)'; echo "GOEXPERIMENT=$${e:+$$e,}simd"
# purego's FreeBSD port builds its fakecgo as std to link without cgo
GUI_GCFLAGS != goos=$$($(GO) env GOOS 2>/dev/null || uname -s | tr '[:upper:]' '[:lower:]'); \
	[ "$$goos" != freebsd ] || echo '-gcflags=github.com/ebitengine/purego/internal/fakecgo=-std'
FREEBSD_GCFLAGS := -gcflags=github.com/ebitengine/purego/internal/fakecgo=-std

.DEFAULT_GOAL := help
.NOTPARALLEL:

.PHONY: help release gui nested dev core test verify clean

help:
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  release  Build bin/alterm: nested when started from a terminal, a window when started from a desktop"
	@echo "  gui      Build bin/alterm-gui: the window wherever it is started (-nested: the terminal)"
	@echo "  nested   Build bin/alterm-nested, the terminal alone: no window, no purego (alterm_nogui)"
	@echo "  dev      Build bin/alterm with the race detector and debug symbols"
	@echo "  core     Build bin/libaltcore.so, the core in Go as a C library, by cgo (alterm_capi), and its header altcore.h"
	@echo "  test     Run the tests"
	@echo "  verify   Run the gates: every build tag and target, vet, the tests, what each build links,"
	@echo "           and with a C compiler the core's suite on bin/libaltcore.so"
	@echo "  clean    Remove bin/"
	@echo ""
	@echo "Variables: TAGS, SIMD (auto, 1, 0), GO, GO_BUILDFLAGS, GO_LDFLAGS"

$(BIN_DIR):
	mkdir -p $(BIN_DIR)

# The window is in every Linux, FreeBSD and Windows build, Xlib and GL loaded at
# run time through purego so cgo stays off: gui is the same binary opening it
# wherever it is started, for a desktop entry; nested leaves it out, for a
# machine with no X to load.
release: $(BIN_DIR)
	CGO_ENABLED=0 $(GOEXP) $(GO) build $(GO_BUILDFLAGS) $(GUI_GCFLAGS) -tags "$(TAGS)" -ldflags="$(GO_LDFLAGS)" -o $(BIN_DIR)/$(BINARY) $(SRC)

gui: $(BIN_DIR)
	CGO_ENABLED=0 $(GOEXP) $(GO) build $(GO_BUILDFLAGS) $(GUI_GCFLAGS) -tags "alterm_gui $(TAGS)" -ldflags="$(GO_LDFLAGS)" -o $(BIN_DIR)/$(BINARY)-gui $(SRC)

nested: $(BIN_DIR)
	CGO_ENABLED=0 $(GOEXP) $(GO) build $(GO_BUILDFLAGS) -tags "alterm_nogui $(TAGS)" -ldflags="$(GO_LDFLAGS)" -o $(BIN_DIR)/$(BINARY)-nested $(SRC)

dev: $(BIN_DIR)
	$(GOEXP) $(GO) build -race -tags "$(TAGS)" -o $(BIN_DIR)/$(BINARY) $(SRC)

# alterm's only cgo, behind a tag no other build has: for a program in C, and for the
# suite on a library. The libaltcore.h beside it is Go's own; altcore.h is the header.
core: $(BIN_DIR)
	CGO_ENABLED=1 $(GO) build $(GO_BUILDFLAGS) -buildmode=c-shared -tags alterm_capi -ldflags="$(GO_LDFLAGS) -extldflags=-Wl,-soname,libaltcore.so" -o $(BIN_DIR)/libaltcore.so ./core/capi
	cp core/altcore.h $(BIN_DIR)/

test:
	$(GO) test ./...

# verify covers the build-tag and target matrix a single build would miss
verify: test
	$(GO) build ./...
	$(GO) build -tags alterm_nogui ./...
	$(GO) build -tags alterm_gui ./...
	CGO_ENABLED=0 $(GO) build $(GUI_GCFLAGS) ./...
	GOEXPERIMENT=simd $(GO) build ./...
	CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 $(GO) build $(FREEBSD_GCFLAGS) ./...
	CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 $(GO) build -tags alterm_nogui ./...
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build ./...
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 $(GO) build -tags alterm_nogui ./...
	@if GOOS=linux GOARCH=amd64 $(GO) list -deps -tags alterm_nogui $(SRC) | grep -Eq 'ebitengine/purego|lixenwraith/terminal/window$$|lixenwraith/font'; then \
		echo "FAIL: alterm_nogui links purego, the window or font, so it is not the terminal alone"; exit 1; \
	fi
	@if ! GOOS=linux GOARCH=amd64 $(GO) list -deps $(SRC) | grep -q 'lixenwraith/terminal/window$$'; then \
		echo "FAIL: the build of both front ends links no window"; exit 1; \
	fi
	@if GOOS=windows GOARCH=amd64 $(GO) list -deps $(SRC) | grep -q 'ebitengine/purego'; then \
		echo "FAIL: the Windows build links purego"; exit 1; \
	fi
	@if CGO_ENABLED=1 $(GO) list -f '{{if .CgoFiles}}{{.ImportPath}}{{end}}' ./... | grep .; then \
		echo "FAIL: cgo is compiled without alterm_capi"; exit 1; \
	fi
	@if $(GO) list -deps ./core/... ./wire | grep -Eq 'lixenwraith/alterm/(server|client|view|pty|cmd)'; then \
		echo "FAIL: the core or the wire imports what stands above it"; exit 1; \
	fi
	$(GO) vet ./...
	GOOS=windows GOARCH=amd64 $(GO) vet ./...
	@if [ "$$($(GO) env CGO_ENABLED)" = 1 ]; then \
		$(MAKE) core && $(GO) vet -tags alterm_capi ./core/capi && \
		ALTERM_TEST_CORE="$$PWD/$(BIN_DIR)/libaltcore.so" $(GO) test -count=1 ./core/clib; \
	else \
		echo "No C compiler: the core in Go is not built as a C library, nor the suite run on it"; \
	fi

clean:
	rm -rf $(BIN_DIR)
