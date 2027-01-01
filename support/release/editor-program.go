package release

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// EditorProgram is an editor that runs natively in a window of its own. A
// release has one file of it per platform.
type EditorProgram struct {
	name string // of the asset, without the platform
	pkg  string // in an engine checkout
	tags string
}

// The native editors.
var (
	// LevelEditor is the level editor of script games: the wpix-runtime built
	// with the editor tag.
	LevelEditor = EditorProgram{"wpix-level-editor", "./tools/wpix-runtime", "editor"}
	// ToolEditor is wpix-editor, with the editors and previews of single
	// files.
	ToolEditor = EditorProgram{"wpix-editor", "./tools/wpix-editor", ""}
)

// Asset is the name of the release asset for this machine, such as
// wpix-level-editor_linux_amd64.
func (p EditorProgram) Asset() string {
	return programAsset(p.name, runtime.GOOS+"_"+runtime.GOARCH)
}

// Ensure returns the path of the program of a release, which the first call
// downloads; see [Ensure].
func (p EditorProgram) Ensure(version string) (string, error) { return Ensure(version, p.Asset()) }

// FromSource builds the program of the engine checkout at engineDir into
// <engineDir>/build/editor-source/ and returns its path. Like
// [EditorFromSource] it builds every time, and it needs Go.
func (p EditorProgram) FromSource(ctx context.Context, engineDir string) (string, error) {
	if _, err := os.Stat(filepath.Join(engineDir, "go.mod")); err != nil {
		return "", fmt.Errorf("%s=%s is not an engine checkout: %w", EnvEngineDir, engineDir, err)
	}
	engineDir, err := filepath.Abs(engineDir)
	if err != nil {
		return "", err
	}
	name := p.name
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(engineDir, "build", "editor-source", name)
	cmd := exec.CommandContext(ctx, "go", "build", "-tags", p.tags, "-o", bin, p.pkg)
	cmd.Dir = engineDir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("build %s: %w\n%s", p.pkg, err, strings.TrimSpace(out.String()))
	}
	return bin, nil
}
