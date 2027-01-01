package mcpserver

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/weakpixel/engine/support/testreport"
	"github.com/weakpixel/engine/tools/internal/cli"
	"github.com/weakpixel/engine/tools/internal/runproject"
)

// maxTestLog bounds the output of one failed test in an answer.
const maxTestLog = 4000

type runTestsArgs struct {
	Run string `json:"run"`
}

// runTests runs the tests of a script game on the runtime it pins.
func (t *tools) runTests(ctx context.Context, a runTestsArgs) (any, error) {
	var out, errOut bytes.Buffer
	runErr := runproject.Test(ctx, runproject.TestOptions{
		Options: runproject.Options{Dir: t.p.Root, Stdout: &out, Stderr: &errOut},
		Run:     a.Run, JSON: true,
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
	var end testreport.Event
	err := testreport.Read(&out, func(e testreport.Event) {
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
	return map[string]any{
		"passed": end.Passed, "failed": end.Failed, "skipped": end.Skipped,
		"failures": failures,
	}, nil
}

// cut returns the end of s, at most n bytes of it, where a failure shows.
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "..." + strings.ToValidUTF8(s[len(s)-n:], "")
}
