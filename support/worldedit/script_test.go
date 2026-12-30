package worldedit

import (
	"bytes"
	"testing"
)

func TestSetWorldScript(t *testing.T) {
	doc := []byte(testWorld)
	next, err := SetWorldScript(doc, "caves/lib/setup")
	if err != nil {
		t.Fatal(err)
	}
	if f := mustWorld(t, next); f.Script != "caves/lib/setup" {
		t.Errorf("script %q", f.Script)
	}
	if back, err := SetWorldScript(next, ""); err != nil || !bytes.Equal(back, doc) {
		t.Errorf("removing it gave different text (err %v):\n%s", err, back)
	}
	_, err = SetWorldScript(doc, "caves/setup.gs")
	wantErr(t, err, `script: "caves/setup.gs" is not a script library`)
}
