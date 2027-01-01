package mcpserver

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// TestRunDiagnostics: diagnostics go to stderr, and nowhere when that is the
// stdout of the protocol.
func TestRunDiagnostics(t *testing.T) {
	dir := scriptGame(t)
	const ping = `{"jsonrpc":"2.0","id":1,"method":"ping"}` + "\n"
	for _, tt := range []struct {
		name string
		same bool
	}{{"own stderr", false}, {"stderr is stdout", true}} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.same && runtime.GOOS == "windows" {
				t.Skip("sameFile is always false")
			}
			out, err := os.Create(filepath.Join(t.TempDir(), "out"))
			if err != nil {
				t.Fatal(err)
			}
			defer out.Close()
			var log bytes.Buffer
			stderr := io.Writer(&log)
			if tt.same {
				stderr = out
			}
			opts := Options{ProjectOptions: ProjectOptions{Dir: dir}}
			if err := Run(context.Background(), opts, strings.NewReader(ping), out, stderr); err != nil {
				t.Fatal(err)
			}
			text, err := os.ReadFile(out.Name())
			if err != nil {
				t.Fatal(err)
			}
			if s := string(text); !strings.HasPrefix(s, "{") || strings.Count(s, "\n") != 1 {
				t.Errorf("stdout is not one answer: %q", s)
			}
			if got := strings.Contains(log.String(), "wpix mcp: project"); got == tt.same {
				t.Errorf("stderr: %q", log.String())
			}
		})
	}
}
