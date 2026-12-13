package goscript

import "testing"

func TestCollectionSpecs(t *testing.T) {
	if len(collectionSpecs) != 2 {
		t.Fatalf("got %d collection specs, want 2", len(collectionSpecs))
	}
	if collectionSpecs[0].name != "The `list` type" || collectionSpecs[1].name != "The `dict` type" {
		t.Fatalf("unexpected collection specs: %q, %q", collectionSpecs[0].name, collectionSpecs[1].name)
	}
}
