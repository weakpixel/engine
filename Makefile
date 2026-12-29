.PHONY: all
all: gen
	go build ./...
	go test ./...
	go vet ./...
	$(MAKE) test-ebiten

.PHONY: gen
gen:
	go generate ./...
	go fmt ./...

# Pixel-reading tests that need a display (xvfb-run on a headless machine).
.PHONY: test-ebiten
test-ebiten:
	go test -tags ebitentest ./...

.PHONY: modtidy
modtidy:
	go mod tidy

.PHONY: race
race:
	go test -race ./...

.PHONY: vet
vet:
	go vet ./...

# Benchmarks of god: `make bench name=baseline`, then after a change
# `make bench name=phase1 && make benchcmp new=phase1`.
name ?= current
new ?= current
count ?= 10

.PHONY: mcp-sandbox
# A game made by wpix new --go that uses this checkout, for the MCP server of
# .mcp.json (skill mcp). It is build output: delete build/mcp-sandbox to start over.
mcp-sandbox:
	go run ./tools/wpix new --go --replace "$(CURDIR)" --no-git build/mcp-sandbox

.PHONY: bench
bench:
	mkdir -p bench
	go test ./runtime/god/... -run '^$$' -bench . -benchmem -count $(count) | tee bench/$(name).txt

.PHONY: benchcmp
benchcmp:
	@test -f bench/baseline.txt || { echo "benchcmp: no bench/baseline.txt, run make bench name=baseline first"; exit 1; }
	benchstat bench/baseline.txt bench/$(new).txt

# Benchmarks of the engine packages (bench/engine-baseline.txt is the reference).
.PHONY: engine-bench
engine-bench:
	mkdir -p bench
	go test ./... -run '^$$' -bench . -benchmem -count $(count) | tee bench/engine-$(name).txt

# The merged project GOD (god.out in .weakpixel.json, under the ignored
# build/) and the documentation of all Game Objects and Components in
# god.specs, as one HTML page and one Markdown file in godDoc.out.
.PHONY: god-doc
god-doc:
	go run ./tools/wpix doc --format god
	go run ./tools/wpix doc
	go run ./tools/wpix doc --format md

.PHONY: build-tools
build-tools:
	go build -o ./build/wpix ./tools/wpix

# js/wasm. WASM_ENV runs go test under go_js_wasm_exec (Node): it puts the
# exec wrapper on PATH and starts from an empty environment, because Node
# refuses a command line plus environment over its size limit, which a
# large CI or container environment exceeds.
WASM_ENV = env -i HOME="$(HOME)" PATH="$(shell go env GOROOT)/lib/wasm:$(PATH)" \
	GOPATH="$(shell go env GOPATH)" GOMODCACHE="$(shell go env GOMODCACHE)" \
	GOCACHE="$(shell go env GOCACHE)" GOTOOLCHAIN="$(shell go env GOTOOLCHAIN)" \
	GOFLAGS=-mod=mod GOOS=js GOARCH=wasm

.PHONY: wasm
wasm: wasm-build wasm-test editor-smoke

# Cross-compiles the module for the browser (doc/guide/engine/web.md), and the
# editor test game with the editor tag.
.PHONY: wasm-build
wasm-build:
	GOOS=js GOARCH=wasm go build ./...
	GOOS=js GOARCH=wasm go build -tags editor -o build/editor-testgame.wasm ./tools/wpix-editor/testdata/game
	GOOS=js GOARCH=wasm go build -tags editor -o build/editor-level.wasm ./tools/wpix-runtime

# Runs the tests that work without a browser under js/wasm (needs Node; slow,
# so not part of all).
.PHONY: wasm-test
wasm-test:
	@command -v node >/dev/null || { echo "wasm-test: node not found, skipped"; exit 0; }
	$(WASM_ENV) go test ./runtime/god/...
	$(WASM_ENV) go test ./runtime/asset/library/... ./formats/animfile ./formats/tiled ./input ./gfx ./runtime/sound ./runtime/tween ./editor/hostlink

# Builds the editor files from this checkout (release.EditorFromSource, the
# files of a release) and loads them in headless Chromium behind a fake host
# page. Skipped without Node and Playwright.
.PHONY: editor-smoke
editor-smoke:
	@command -v node >/dev/null && node -e "require('playwright')" 2>/dev/null || { echo "editor-smoke: node or playwright not found, skipped"; exit 0; }
	go run ./tools/release/editor-files build/editor-smoke/level build/editor-smoke/tools
	node tools/release/editor-smoke.cjs build/editor-smoke/level build/editor-smoke/tools game/scriptgame/testdata/game
