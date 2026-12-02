package game

import (
	"testing"
	"time"
)

func TestAssetDefaults(t *testing.T) {
	for _, tt := range []struct {
		name        string
		cfg         Config
		wantWorkers bool
		wantBudget  time.Duration
	}{
		{"zero", Config{}, true, 2 * time.Millisecond},
		{"own", Config{Workers: 3, CommitBudget: time.Millisecond}, true, time.Millisecond},
		{"inline", Config{InlineAssets: true, Workers: 3, CommitBudget: time.Millisecond}, false, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := tt.cfg.withDefaults()
			if (c.Workers > 0) != tt.wantWorkers || c.CommitBudget != tt.wantBudget {
				t.Fatalf("Workers %d, CommitBudget %v; want workers %v, budget %v",
					c.Workers, c.CommitBudget, tt.wantWorkers, tt.wantBudget)
			}
		})
	}
}
