package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/weakpixel/engine/support/testreport"
	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/mcp"
	"github.com/weakpixel/engine/tools/internal/runproject"
)

// maxTestLog bounds the output of one failed test in an answer.
const maxTestLog = 4000

// maxTestShots is how many pictures an answer holds; it names the files of the
// others.
const maxTestShots = 8

type runTestsArgs struct {
	Run   string `json:"run"`
	Shots bool   `json:"shots"`
}

// runTests runs the tests of a script game on the runtime it pins.
func (t *tools) runTests(ctx context.Context, a runTestsArgs) (any, error) {
	shots := ""
	if a.Shots {
		dir, err := os.MkdirTemp("", "wpix-shots-") // stays, for the caller to read
		if err != nil {
			return nil, err
		}
		shots = dir
	}
	var out, errOut bytes.Buffer
	runErr := runproject.Test(ctx, runproject.TestOptions{
		Options: runproject.Options{Dir: t.p.Root, Stdout: &out, Stderr: &errOut},
		Run:     a.Run, JSON: true, Shots: shots,
	})
	var exit *cli.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return nil, runErr
	}
	type failure struct {
		Package  string               `json:"package"`
		Test     string               `json:"test,omitempty"`
		Problems []testreport.Problem `json:"problems"`
		Log      string               `json:"log,omitempty"`
	}
	failures := []failure{}
	files := []string{}
	var end testreport.Event
	err := testreport.Read(&out, func(e testreport.Event) {
		files = append(files, e.Shots...)
		switch {
		case e.Kind == testreport.End:
			end = e
		case e.Kind == testreport.Fail:
			failures = append(failures, failure{e.Package, e.Test, e.Problems, cut(e.Log, maxTestLog)})
		}
	})
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, strings.TrimSpace(errOut.String()))
	}
	if end.Message != "" {
		return nil, errors.New(end.Message)
	}
	answer := map[string]any{
		"passed": end.Passed, "failed": end.Failed, "skipped": end.Skipped,
		"failures": failures,
	}
	if !a.Shots {
		return answer, nil
	}
	answer["shots"] = files
	return withPictures(answer, files)
}

// withPictures returns answer as JSON with the first of the PNG files after it.
func withPictures(answer any, files []string) (*mcp.Result, error) {
	res, err := mcp.JSONResult(answer)
	if err != nil {
		return nil, err
	}
	for _, file := range files[:min(len(files), maxTestShots)] {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		res.Content = append(res.Content, mcp.ImageResult(data, "image/png").Content...)
	}
	return res, nil
}

// cut returns the end of s, at most n bytes of it, where a failure shows.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "..." + strings.ToValidUTF8(s[len(s)-n:], "")
}
