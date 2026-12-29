package bridge

import (
	"errors"
	"slices"
	"testing"
)

// TestPostEffectsMessage: the handler of the build gets the list as it was
// sent, and its error goes to the host.
func TestPostEffectsMessage(t *testing.T) {
	f := newFixture(t)
	var got []string
	var fail error
	f.b.OnPostEffects(func(list []byte) error {
		got = append(got, string(list))
		return fail
	})
	f.recv(`{"type":"postEffects","effects":[{"name":"crt"}]}`)
	ready := f.host.take("ready")
	if len(ready) != 1 || !slices.Contains(ready[0]["capabilities"].([]any), any(CapPostLive)) {
		t.Fatalf("ready = %v, want %s", ready, CapPostLive)
	}
	if want := []string{`[{"name":"crt"}]`}; !slices.Equal(got, want) {
		t.Errorf("the handler got %q, want %q", got, want)
	}
	if errs := f.host.take("error"); len(errs) != 0 {
		t.Errorf("errors %v", errs)
	}
	fail = errors.New("no such effect")
	f.recv(`{"type":"postEffects","effects":[]}`)
	if errs := f.host.take("error"); len(errs) != 1 || errs[0]["message"] != "bridge: postEffects: no such effect" {
		t.Errorf("errors %v", errs)
	}
}

// TestPostEffectsNeedAGameConfig: a build that reads no game.json says so.
func TestPostEffectsNeedAGameConfig(t *testing.T) {
	f := newFixture(t)
	f.recv(`{"type":"postEffects","effects":[]}`)
	if errs := f.host.take("error"); len(errs) != 1 || errs[0]["message"] != "bridge: postEffects: this build does not read game.json" {
		t.Errorf("errors %v", errs)
	}
}
