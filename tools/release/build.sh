#!/bin/sh
# Builds the assets of an engine release into <outdir> (doc/design/script-games.md,
# "Releases"). CI runs it once per runner; it works the same on a developer machine:
#
#   tools/release/build.sh <version> <outdir> [part ...]
#
# <version> is the release tag, such as v0.1.0; it is compiled into the programs
# (wpix writes it to .weakpixel.json and downloads the runtime of that version).
# Parts:
#
#   wpix                 wpix_<os>_<arch>[.exe] for linux, darwin and windows on amd64 and
#                        arm64: pure Go, cross-compiled.
#   runtime_<os>_<arch>  wpix-runtime_<os>_<arch>[.exe]. Linux needs cgo for Ebiten, so
#                        build it on a machine of that os and arch; darwin and windows
#                        cross-compile.
#   editor_<os>_<arch>   wpix-editor_<os>_<arch>[.exe], the native editor (the tools of
#                        wpix-editor in a window). Built like the runtime: linux needs
#                        cgo for Ebiten, so build it on a machine of that os and arch;
#                        darwin and windows cross-compile.
#   web                  wpix-runtime_web.zip: wpix-runtime.wasm, wasm_exec.js, index.html.
#   editor               wpix-editor_level.zip (the level editor of script games) and
#                        wpix-editor_tools.zip (the tool editors): each game.wasm and
#                        wasm_exec.js, built for js/wasm by release.BuildEditorFiles.
#   checksums            checksums.txt, the SHA-256 of every file in <outdir>, in the
#                        format of sha256sum. Run it last.
#
# Without parts it builds wpix, web, editor and the runtime and native editor of this
# machine, then checksums.
set -eu

if [ $# -lt 2 ]; then
	echo "usage: build.sh <version> <outdir> [wpix|runtime_<os>_<arch>|editor_<os>_<arch>|web|editor|checksums ...]" >&2
	exit 2
fi
version=$1
out=$2
shift 2
case $version in
v[0-9]*.[0-9]*.[0-9]*) ;;
*)
	echo "build.sh: version $version is not a tag like v0.1.0" >&2
	exit 2
	;;
esac
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../.." && pwd)
mkdir -p "$out"
out=$(cd "$out" && pwd)
cd "$root"

ldflags="-s -w -X github.com/weakpixel/engine/release.Version=$version"
targets="linux_amd64 linux_arm64 darwin_amd64 darwin_arm64 windows_amd64 windows_arm64"

# exe_suffix prints ".exe" for a windows target.
exe_suffix() {
	case $1 in windows_*) printf '.exe' ;; esac
}

# build_go <target> <package> <output prefix>: one program, without cgo.
build_go() {
	goos=${1%_*}
	goarch=${1#*_}
	name=$3_$1$(exe_suffix "$1")
	echo "build $name"
	CGO_ENABLED=0 GOOS=$goos GOARCH=$goarch go build -trimpath -ldflags "$ldflags" -o "$out/$name" "$2"
}

build_wpix() {
	for t in $targets; do
		build_go "$t" ./tools/wpix wpix
	done
}

# build_native <target> <package> <output prefix>: a program that links Ebiten.
# Linux needs cgo for it, so it builds only on a machine of that os and arch;
# darwin and windows cross-compile without cgo.
build_native() {
	t=$1
	case $t in
	linux_*)
		host="$(go env GOOS)_$(go env GOARCH)"
		if [ "$t" != "$host" ]; then
			echo "build.sh: $3 for $t needs cgo: build it on a $t machine (this one is $host)" >&2
			exit 1
		fi
		name=$3_$t
		echo "build $name"
		CGO_ENABLED=1 go build -trimpath -ldflags "$ldflags" -o "$out/$name" "$2"
		;;
	darwin_* | windows_*)
		build_go "$t" "$2" "$3"
		;;
	*)
		echo "build.sh: unknown target $t for $3" >&2
		exit 2
		;;
	esac
}

build_runtime() { build_native "$1" ./tools/wpix-runtime wpix-runtime; }

build_editor_native() { build_native "$1" ./tools/wpix-editor wpix-editor; }

# make_zip <zip> <dir>: zips the files of dir without a folder level.
make_zip() {
	rm -f "$1"
	if command -v zip >/dev/null 2>&1; then
		(cd "$2" && zip -q -X "$1" -- *)
	else
		python3 - "$1" "$2" <<'PY'
import os, sys, zipfile
dest, src = sys.argv[1:3]
with zipfile.ZipFile(dest, "w", zipfile.ZIP_DEFLATED) as z:
    for name in sorted(os.listdir(src)):
        z.write(os.path.join(src, name), name)
PY
	fi
}

build_web() {
	echo "build wpix-runtime_web.zip"
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	GOOS=js GOARCH=wasm go build -trimpath -ldflags "$ldflags" -o "$tmp/wpix-runtime.wasm" ./tools/wpix-runtime
	cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" "$tmp/"
	# The shell is the engine's web page, pointed at the runtime module.
	sed 's|<meta name="wasm" content="game.wasm">|<meta name="wasm" content="wpix-runtime.wasm">|' web/index.html >"$tmp/index.html"
	grep -q 'content="wpix-runtime.wasm"' "$tmp/index.html" || {
		echo "build.sh: web/index.html has no wasm meta tag" >&2
		exit 1
	}
	make_zip "$out/wpix-runtime_web.zip" "$tmp"
}

build_editor() {
	echo "build wpix-editor_level.zip and wpix-editor_tools.zip"
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	go run ./tools/release/editor-files "$tmp/level" "$tmp/tools"
	make_zip "$out/wpix-editor_level.zip" "$tmp/level"
	make_zip "$out/wpix-editor_tools.zip" "$tmp/tools"
}

build_checksums() {
	echo "write checksums.txt"
	(
		cd "$out"
		rm -f checksums.txt
		files=$(ls | grep -v '^checksums.txt$' | LC_ALL=C sort)
		if command -v sha256sum >/dev/null 2>&1; then
			sha256sum $files
		else
			shasum -a 256 $files
		fi >checksums.txt
	)
}

if [ $# -eq 0 ]; then
	set -- wpix web editor "runtime_$(go env GOOS)_$(go env GOARCH)" "editor_$(go env GOOS)_$(go env GOARCH)" checksums
fi
for part in "$@"; do
	case $part in
	wpix) build_wpix ;;
	web) build_web ;;
	editor) build_editor ;;
	checksums) build_checksums ;;
	runtime_*) build_runtime "${part#runtime_}" ;;
	editor_*) build_editor_native "${part#editor_}" ;;
	*)
		echo "build.sh: unknown part $part" >&2
		exit 2
		;;
	esac
done
