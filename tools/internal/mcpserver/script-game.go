package mcpserver

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/weakpixel/engine/godspecs"
	"github.com/weakpixel/engine/support/release"
	"github.com/weakpixel/engine/tools/internal/gen"
	"github.com/weakpixel/engine/tools/internal/goddoc"
	"github.com/weakpixel/engine/tools/internal/runproject"
)

// scriptEditor returns the native editor prog for a script game and how long it
// took to download or build it. The project file is read again, because the
// engine it pins may have changed.
func (p *Project) scriptEditor(ctx context.Context, prog release.EditorProgram) (string, time.Duration, error) {
	began := time.Now()
	found, err := runproject.Find(p.Root)
	if err != nil {
		return "", 0, err
	}
	bin, err := runproject.EditorPath(ctx, found, prog)
	return bin, time.Since(began), err
}

// scriptGOD returns the definitions of a script game: the engine's own, and
// what the script libraries under assets declare.
func scriptGOD(assets string) (goddoc.Definitions, error) {
	files, err := fs.Glob(godspecs.Files, "*.god.json")
	if err != nil {
		return goddoc.Definitions{}, err
	}
	var sources []goddoc.Source
	for _, name := range files {
		data, err := godspecs.Files.ReadFile(name)
		if err != nil {
			return goddoc.Definitions{}, err
		}
		sources = append(sources, goddoc.Source{Name: "engine " + name, Data: data})
	}
	if assets != "" {
		data, err := gen.ScriptsGOD(assets)
		if err != nil {
			return goddoc.Definitions{}, err
		}
		if data != nil {
			sources = append(sources, goddoc.Source{Name: "script libraries", Data: data})
		}
	}
	return goddoc.Merge(sources)
}

// scriptStamp lists the files of the script libraries with their size and
// time, as godStamp does for GOD files.
func scriptStamp(assets string) string {
	files, _ := gen.ScriptFiles(assets)
	var b strings.Builder
	b.WriteString("scripts\n") // never equal to the stamp of nothing loaded
	for _, file := range files {
		if fi, err := os.Stat(file); err == nil {
			fmt.Fprintf(&b, "%s %d %d\n", file, fi.Size(), fi.ModTime().UnixNano())
		}
	}
	return b.String()
}
