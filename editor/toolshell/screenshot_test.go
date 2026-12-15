package toolshell

import (
	"strings"
	"testing"
	"time"
)

// answers returns and forgets the screenshot messages sent so far.
func (t *fakeTransport) answers() []map[string]any {
	var out, rest []map[string]any
	for _, m := range t.msgs {
		if m["type"] == "screenshot" {
			out = append(out, m)
		} else {
			rest = append(rest, m)
		}
	}
	t.msgs = rest
	return out
}

func TestScreenshotBadTarget(t *testing.T) {
	tr := &fakeTransport{}
	f := newFixture(t, Config{Transport: tr})
	f.tick(time.Millisecond)
	tr.answers()
	f.send(`{"type":"screenshot","id":"s1","target":"moon"}`)
	f.tick(time.Millisecond)
	got := tr.answers()
	if len(got) != 1 || got[0]["id"] != "s1" || !strings.Contains(got[0]["error"].(string), `unknown target "moon"`) {
		t.Fatalf("answers = %v", got)
	}
	for _, typ := range tr.types() {
		if typ == "error" {
			t.Error("a screenshot error must not also send an error message")
		}
	}
}

// TestViewGroupHasScreenshotAction: every tool's view group offers the
// action, and InvokeView takes it.
func TestViewGroupHasScreenshotAction(t *testing.T) {
	f := newFixture(t, Config{})
	f.tick(time.Millisecond)
	found := false
	for _, c := range f.s.ViewGroup().Controls {
		found = found || c.ID == IDViewScreenshot && c.Kind == KindAction
	}
	if !found {
		t.Fatal("no view.screenshot action")
	}
	if !f.s.InvokeView(IDViewScreenshot) {
		t.Fatal("InvokeView did not take view.screenshot")
	}
}
