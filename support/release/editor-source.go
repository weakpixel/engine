package release

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// EnvEngineDir names an engine checkout whose editor files are built from
// source ([EditorFromSource]) instead of downloaded: engine development.
const EnvEngineDir = "WPIX_ENGINE_DIR"

// editorBuilds are the two editor modules: the package that is built and the
// folder (under the editor files root, see [editorDirs]) it goes to. The
// level editor is the script game runtime with the editor tag; the tool
// editors are wpix-editor, whose js build needs no tag.
var editorBuilds = []struct {
	pkg  string
	tags string
}{
	{"./tools/wpix-runtime", "editor"},
	{"./tools/wpix-editor", ""},
}

// BuildEditorFiles builds the editor files of the checkout at engineDir:
// the level editor into levelDir and the tool editors into toolsDir, each
// with the files [EditorFiles] names. It needs the Go toolchain, which also
// provides wasm_exec.js, and writes only to the two folders (and Go's build
// cache). tools/release/build.sh builds the release assets with it, so a
// release and a checkout produce the same files.
func BuildEditorFiles(engineDir, levelDir, toolsDir string) error {
	for i, dir := range []string{levelDir, toolsDir} {
		b := editorBuilds[i]
		// go build runs in engineDir, so -o needs a path that does not
		// depend on it.
		dir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		args := []string{"build", "-trimpath", "-ldflags", "-s -w", "-o", filepath.Join(dir, "game.wasm")}
		if b.tags != "" {
			args = append(args, "-tags", b.tags)
		}
		args = append(args, b.pkg)
		if err := goCmd(engineDir, args...); err != nil {
			return fmt.Errorf("build %s: %w", b.pkg, err)
		}
		if err := copyWasmExec(engineDir, dir); err != nil {
			return err
		}
	}
	return nil
}

// goCmd runs the go command in dir for js/wasm.
func goCmd(dir string, args ...string) error {
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go %s: %w\n%s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// copyWasmExec copies the wasm_exec.js of the Go toolchain used in dir to
// dest.
func copyWasmExec(dir, dest string) error {
	var out bytes.Buffer
	cmd := exec.Command("go", "env", "GOROOT")
	cmd.Dir = dir
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("go env GOROOT: %w", err)
	}
	goroot := strings.TrimSpace(out.String())
	for _, rel := range []string{filepath.Join("lib", "wasm"), filepath.Join("misc", "wasm")} {
		data, err := os.ReadFile(filepath.Join(goroot, rel, "wasm_exec.js"))
		if err == nil {
			return os.WriteFile(filepath.Join(dest, "wasm_exec.js"), data, 0o644)
		}
	}
	return errors.New("wasm_exec.js not found in " + goroot)
}

// EditorFromSource builds the editor files of the engine checkout at
// engineDir with [BuildEditorFiles] into <engineDir>/build/editor-source/
// and returns the folders, like [EnsureEditor]. It rebuilds every time (Go's
// build cache keeps that quick) so the files always match the checkout, and
// writes nothing outside the checkout's build folder. It needs Go.
func EditorFromSource(engineDir string) (levelDir, toolsDir string, err error) {
	if _, err := os.Stat(filepath.Join(engineDir, "go.mod")); err != nil {
		return "", "", fmt.Errorf("%s=%s is not an engine checkout: %w", EnvEngineDir, engineDir, err)
	}
	levelDir, toolsDir = editorDirs(filepath.Join(engineDir, "build", "editor-source"))
	if err := BuildEditorFiles(engineDir, levelDir, toolsDir); err != nil {
		return "", "", err
	}
	return levelDir, toolsDir, nil
}
