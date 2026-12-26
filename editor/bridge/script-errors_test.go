package bridge

import (
	"errors"
	"fmt"
	"testing"
)

func TestReportScriptErrorIsBounded(t *testing.T) {
	b := &Bridge{} // before "ready", so the errors are held in early
	for range 3 {
		b.ReportScriptError(errors.New("same"))
	}
	if len(b.early) != 1 {
		t.Fatalf("%d errors for one text, want 1", len(b.early))
	}
	for i := range 2 * maxScriptErrors {
		b.ReportScriptError(fmt.Errorf("entity %d", i))
	}
	if len(b.early) != maxScriptErrors {
		t.Errorf("%d errors, want at most %d", len(b.early), maxScriptErrors)
	}
}
