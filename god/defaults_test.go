package god

import (
	"encoding/json"
	"os"
	"testing"
)

// TestFillAndPrune runs the shared cases of testdata/defaults.json (the
// VSCode extension runs the same file against its own fill and prune).
func TestFillAndPrune(t *testing.T) {
	data, err := os.ReadFile("testdata/defaults.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name                  string
			Schema                *TypeSchema
			Input, Filled, Pruned json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	for _, tc := range fixture.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			filled, err := tc.Schema.Fill(tc.Input)
			if err != nil {
				t.Fatal(err)
			}
			if eq, _ := jsonEqual(filled, tc.Filled); !eq {
				t.Errorf("Fill = %s, want %s", filled, tc.Filled)
			}
			pruned, err := tc.Schema.Prune(tc.Input)
			if err != nil {
				t.Fatal(err)
			}
			if eq, _ := jsonEqual(pruned, tc.Pruned); !eq {
				t.Errorf("Prune = %s, want %s", pruned, tc.Pruned)
			}
			// Reading then writing gives what writing gives.
			again, err := tc.Schema.Prune(filled)
			if err != nil {
				t.Fatal(err)
			}
			if eq, _ := jsonEqual(again, pruned); !eq {
				t.Errorf("Prune(Fill) = %s, want %s", again, pruned)
			}
		})
	}
}

// TestFillCompleteReturnsInput: a value that misses nothing comes back as is.
func TestFillCompleteReturnsInput(t *testing.T) {
	s := MustParseSchema(`{"type":"object","properties":{"X":{"type":"number"},"Y":{"type":"number","default":1}}}`)
	raw := json.RawMessage(`{"X": 1, "Y": 2}`)
	got, err := s.Fill(raw)
	if err != nil {
		t.Fatal(err)
	}
	if &got[0] != &raw[0] {
		t.Errorf("Fill returned a copy: %s", got)
	}
}

func TestFillPruneBadJSON(t *testing.T) {
	s := MustParseSchema(`{"type":"object","properties":{"X":{"type":"number"}}}`)
	if _, err := s.Fill(json.RawMessage(`{`)); err == nil {
		t.Error("Fill: no error for bad JSON")
	}
	if _, err := s.Prune(json.RawMessage(`{`)); err == nil {
		t.Error("Prune: no error for bad JSON")
	}
}
