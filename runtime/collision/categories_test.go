package collision

import (
	"strings"
	"testing"
)

func mustPanic(t *testing.T, want string, f func()) {
	t.Helper()
	defer func() {
		r := recover()
		if r == nil {
			t.Fatalf("expected panic containing %q", want)
		}
		if msg, _ := r.(string); !strings.Contains(msg, want) {
			t.Fatalf("panic %v does not contain %q", r, want)
		}
	}()
	f()
}

func TestCategories(t *testing.T) {
	player, enemy, wall := Category(1), Category(2), Category(4)
	both := CategoriesOf(enemy, wall)
	tests := []struct {
		name string
		got  any
		want any
	}{
		{"Category(0) is the default", Category(0), DefaultCategory},
		{"Category(31)", Category(31), Categories(1 << 31)},
		{"CategoriesOf", both, Categories(0b10100)},
		{"CategoriesOf none", CategoriesOf(), NoCategories},
		{"Has all", both.Has(enemy | wall), true},
		{"Has partial", both.Has(enemy | player), false},
		{"Any partial", both.Any(enemy | player), true},
		{"Any none", both.Any(player), false},
		{"With", both.With(player), Categories(0b10110)},
		{"Without", both.Without(wall), enemy},
		{"IsEmpty", NoCategories.IsEmpty(), true},
		{"not IsEmpty", player.IsEmpty(), false},
		{"String numbers", CategoriesOf(DefaultCategory, Category(3), Category(4)).String(), "default|3|4"},
		{"String none", NoCategories.String(), "none"},
		{"AllCategories", AllCategories.Has(Category(31) | DefaultCategory), true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Errorf("got %v, want %v", tc.got, tc.want)
			}
		})
	}
	mustPanic(t, "collision: category 32 out of range 0..31", func() { Category(32) })
	mustPanic(t, "collision: category -1 out of range 0..31", func() { Category(-1) })
}

func TestColliderDetects(t *testing.T) {
	player, pickup := Category(1), Category(3)
	hero := Collider{Category: player, ReactsTo: CategoriesOf(pickup)}
	coin := Collider{Category: pickup}
	plain := Collider{} // on the default category, reacts to nothing
	if !hero.Detects(&coin) || coin.Detects(&hero) {
		t.Error("hero should detect the coin, the coin nothing")
	}
	if !coin.DetectedBy(&hero) {
		t.Error("coin should be detected by the hero")
	}
	if plain.CategoryOrDefault() != DefaultCategory {
		t.Error("zero Category should be the default category")
	}
	all := Collider{ReactsTo: AllCategories}
	if !all.Detects(&plain) {
		t.Error("AllCategories should detect a zero-Category collider")
	}
}
