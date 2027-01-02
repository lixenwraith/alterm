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

# As root, and into a package's DESTDIR, an install is the machine's; else it is the user's alone
DESTDIR ?=
FOR_USER != [ -z '$(DESTDIR)' ] && [ "$$(id -u)" != 0 ] && echo yes || echo no
PREFIX_DEFAULT != [ '$(FOR_USER)' = yes ] && echo "$$HOME/.local" || echo /usr/local
PREFIX ?= $(PREFIX_DEFAULT)
# What an install puts under PREFIX: each file's mode, itself and where it goes
INSTALLED := 0755:$(BIN_DIR)/$(BINARY):bin/$(BINARY) \
	0644:package/alterm.desktop:share/applications/alterm.desktop \
	0644:package/alterm.svg:share/icons/hicolor/scalable/apps/alterm.svg \
	0644:package/alterm.bash:share/bash-completion/completions/alterm \
	0644:package/_alterm:share/zsh/site-functions/_alterm \
	0644:package/alterm.fish:share/fish/vendor_completions.d/alterm.fish \
	0644:package/alterm.1:share/man/man1/alterm.1 \
	0644:LICENSE:share/licenses/alterm/LICENSE \
	0644:$(BIN_DIR)/LICENSE.font:share/licenses/alterm/LICENSE.font
# Where that is, with no slash at the end of either
DEST = stage='$(DESTDIR)'; stage="$${stage%/}"; prefix='$(PREFIX)'; prefix="$${prefix%/}"; dest="$$stage$$prefix"
# A desktop reads an icon cache and not the directory it is in, until the directory is the newer
ICON_CACHE = icons="$$dest/share/icons/hicolor"; [ -n '$(DESTDIR)' ] || [ ! -f "$$icons/icon-theme.cache" ] || \
	gtk-update-icon-cache -q -t -f "$$icons" 2>/dev/null || touch "$$icons"

# An expression of the reasons for which a test may be skipped, as 'sway|xdotool': for any other a run fails. With none all
# may, and a run says at its end which were.
SKIPS ?=
# Most tests wait for a program, so more of them go at once than there are processors, and the longest suites begin ahead of
# the rest. With more room from one collection to the next they take a third less of the processors.
TEST := GOGC=400 $(GO) run ./internal/tested -skips '$(SKIPS)' $(GO) test -parallel 8 ./server ./core/clib ./client ./cmd/alterm ./...

.DEFAULT_GOAL := help
.NOTPARALLEL:

.PHONY: help release gui nested dev core install uninstall test verify clean

help:
	@echo "Usage: make [target]"
	@echo ""
	@echo "Targets:"
	@echo "  release  Build bin/alterm: nested when started from a terminal, a window when started from a desktop"
	@echo "  gui      Build bin/alterm-gui: the window wherever it is started (-nested: the terminal)"
	@echo "  nested   Build bin/alterm-nested, the terminal alone: no window, no purego (alterm_nogui)"
	@echo "  dev      Build bin/alterm with the race detector and debug symbols"
	@echo "  core     Build bin/libaltcore.so, the core in Go as a C library, by cgo (alterm_capi), and its header altcore.h"
	@echo "  install  Put what release built under $(PREFIX), with a desktop entry, an icon, completions,"
	@echo "           a manual and licenses: as root for the machine, else for you, and your settings file with it"
	@echo "  uninstall Take away what install put there, and leave every settings file"
	@echo "  test     Run the tests"
	@echo "  verify   Run the gates: every build tag and target, vet, the tests, what each build links,"
	@echo "           and with a C compiler the core's suite on bin/libaltcore.so"
	@echo "  clean    Remove bin/"
	@echo ""
	@echo "Variables: TAGS, SIMD (auto, 1, 0), GO, GO_BUILDFLAGS, GO_LDFLAGS, PREFIX, DESTDIR, SKIPS"

$(BIN_DIR):
	mkdir -p $(BIN_DIR)

# The window is in every Linux, FreeBSD and Windows build, Wayland's libraries, Xlib
# and GL loaded at run time through purego so cgo stays off: gui is the same binary
# opening it wherever it is started, for a desktop entry; nested leaves it out, for a
# machine with none of them to load.
release: $(BIN_DIR)
	CGO_ENABLED=0 $(GOEXP) $(GO) build $(GO_BUILDFLAGS) $(GUI_GCFLAGS) -tags "$(TAGS)" -ldflags="$(GO_LDFLAGS)" -o $(BIN_DIR)/$(BINARY) $(SRC)
	@dir=$$($(GO) list -m -f '{{.Dir}}' github.com/lixenwraith/terminal); \
	install -m 0644 "$${dir:-vendor/github.com/lixenwraith/terminal}/atlas/LICENSE" $(BIN_DIR)/LICENSE.font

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

# install compiles nothing and asks for no Go, which sudo may leave off PATH. The entry has the
# binary by its whole path, as a desktop's PATH may lack PREFIX's.
install:
	@set -eu; umask 022; $(DEST); \
	[ -x $(BIN_DIR)/$(BINARY) ] && [ -f $(BIN_DIR)/LICENSE.font ] || { echo "$(BIN_DIR)/$(BINARY) is not built: make release first" >&2; exit 1; }; \
	case '$(PREFIX)' in /*) ;; *) echo "PREFIX is '$(PREFIX)', and no whole path" >&2; exit 1 ;; esac; \
	case '$(PREFIX)' in *[[:space:]\"\\%\`\|\&\$$]*) echo "PREFIX is '$(PREFIX)', which no desktop entry has as it is" >&2; exit 1 ;; esac; \
	d="$$dest"; while [ ! -e "$$d" ]; do d=$$(dirname "$$d"); done; \
	[ -w "$$d" ] || { echo "$$d is not yours to write: sudo make install, or another PREFIX" >&2; exit 1; }; \
	for f in $(INSTALLED); do \
		mode=$${f%%:*}; from=$${f#*:}; from=$${from%:*}; to="$$dest/$${f##*:}"; \
		[ -d "$${to%/*}" ] || install -d -m 0755 "$${to%/*}"; \
		install -m "$$mode" "$$from" "$$to"; \
		case "$$to" in *.desktop) sed "s|@BINARY@|$$prefix/bin/$(BINARY)|" "$$from" >"$$to" ;; esac; \
		echo "install $$to"; \
	done; \
	$(ICON_CACHE); \
	[ -z '$(DESTDIR)' ] || exit 0; \
	if [ '$(FOR_USER)' = yes ]; then \
		"$$dest/bin/$(BINARY)" settings || echo "note:   the settings file is as it was"; \
		case ":$$PATH:" in *":$$dest/bin:"*) ;; *) echo "note:   $$dest/bin is not on PATH" ;; esac; \
		! command -v zsh >/dev/null || echo "note:   zsh completes alterm with fpath=($$dest/share/zsh/site-functions \$$fpath) ahead of compinit in ~/.zshrc"; \
	else \
		echo "note:   alterm settings, run by each user, makes their settings file or brings it up to date"; \
	fi; \
	echo "note:   a server and the windows that are open go on as they were: alterm update has them be this one"; \
	echo "note:   settings in Lua (alterm.lua) need Lua 5.4 or later, installed separately"

# uninstall takes the directories it empties too, but those a machine has whatever is installed
uninstall:
	@set -eu; $(DEST); top="$${stage:-$$dest}"; \
	for f in $(INSTALLED); do \
		to="$$dest/$${f##*:}"; [ -f "$$to" ] || continue; \
		rm -f "$$to"; echo "remove  $$to"; \
		d="$${to%/*}"; while [ -n "$$d" ] && [ "$$d" != "$$top" ]; do \
			case "$(DESTDIR)$(FOR_USER) $${d#"$$dest"/}" in 'no bin'|'no share'|'no share/man'|'no share/man/man1') break ;; esac; \
			rmdir "$$d" 2>/dev/null || break; d="$${d%/*}"; \
		done; \
	done; \
	$(ICON_CACHE); \
	echo "keep    every settings file, alterm/alterm.toml in its user's configuration directory"

test:
	$(TEST)

# verify covers the build-tag and target matrix a single build would miss
verify:
	@if [ "$$($(GO) env CGO_ENABLED)" = 1 ]; then \
		$(MAKE) core && $(GO) vet -tags alterm_capi ./core/capi && \
		ALTERM_TEST_CORE="$$PWD/$(BIN_DIR)/libaltcore.so" $(TEST); \
	else \
		echo "No C compiler: the core in Go is not built as a C library, nor the suite run on it"; $(TEST); \
	fi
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

clean:
	rm -rf $(BIN_DIR)
