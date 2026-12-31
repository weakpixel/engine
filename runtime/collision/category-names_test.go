package collision

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

// freshNames starts a test without names and leaves none behind.
func freshNames(t *testing.T) {
	t.Helper()
	resetNames()
	t.Cleanup(resetNames)
}

func mustCategory(t *testing.T, name string) Categories {
	t.Helper()
	c, err := CategoryFor(name)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNameCategories(t *testing.T) {
	freshNames(t)
	own := map[Categories]string{Category(1): "player", Category(4): "wall"}
	NameCategories(own)
	NameCategories(own) // the same again is fine
	if got := CategoriesOf(Category(1), Category(2), Category(4)).String(); got != "player|2|wall" {
		t.Errorf("String = %q", got)
	}
	if got := CategoryNames(); !slices.Equal(got, []string{"default", "player", "wall"}) {
		t.Errorf("CategoryNames = %v", got)
	}
	for want, names := range map[string]map[Categories]string{
		"6 is not a single category":      {Category(1) | Category(2): "x"},
		"0 is not a single category":      {NoCategories: "x"},
		"category 2: the name is empty":   {Category(2): ""},
		`"wall" is category 4 already`:    {Category(5): "wall"},
		`category 4 is "wall" already`:    {Category(4): "floor"},
		`category 0 is "default" already`: {DefaultCategory: "things"},
		`"default" is category 0 already`: {Category(3): "default"},
	} {
		mustPanic(t, "collision: NameCategories: "+want, func() { NameCategories(names) })
	}
}

func TestCategoryFor(t *testing.T) {
	freshNames(t)
	NameCategories(map[Categories]string{Category(1): "player", Category(31): "top"})
	if _, ok := CategoryNamed("gem"); ok {
		t.Fatal("CategoryNamed added a name")
	}
	for _, tt := range []struct {
		name string
		want Categories
	}{{"player", Category(1)}, {"gem", Category(30)}, {"spike", Category(29)}, {"gem", Category(30)}, {"default", DefaultCategory}} {
		if got := mustCategory(t, tt.name); got != tt.want {
			t.Errorf("CategoryFor(%q) = %d, want %d", tt.name, got, tt.want)
		}
	}
	if _, err := CategoryFor(""); err == nil {
		t.Error("an empty name is a category")
	}
	for i := len(CategoryNames()); i < maxCategories; i++ {
		mustCategory(t, fmt.Sprintf("n%d", i))
	}
	if _, err := CategoryFor("one too many"); err == nil || !strings.Contains(err.Error(), `no category left for "one too many", at most 32: default, player,`) {
		t.Errorf("err = %v", err)
	}
	if got := mustCategory(t, "gem"); got != Category(30) {
		t.Errorf("a known name with all numbers taken = %d", got)
	}
}

// TestCategoryForConcurrent: assets decode on workers, and a word is one
// category whoever reads it first.
func TestCategoryForConcurrent(t *testing.T) {
	freshNames(t)
	var got [8][10]Categories
	var wg sync.WaitGroup
	for w := range got {
		wg.Go(func() {
			for i := range got[w] {
				got[w][i], _ = CategoryFor(fmt.Sprintf("n%d", (i+w)%10))
			}
		})
	}
	wg.Wait()
	for w := range got {
		for i, c := range got[w] {
			if want, _ := CategoryNamed(fmt.Sprintf("n%d", (i+w)%10)); c != want {
				t.Fatalf("worker %d got %v for n%d, want %v", w, c, (i+w)%10, want)
			}
		}
	}
}

func TestCategoriesJSON(t *testing.T) {
	freshNames(t)
	NameCategories(map[Categories]string{Category(1): "wall", Category(2): "player"})
	for _, tt := range []struct {
		name, in, out, err string
	}{
		{"one", `["player"]`, `["player"]`, ""},
		{"sorted", `["wall", "player"]`, `["player","wall"]`, ""},
		{"twice", `["wall", "wall"]`, `["wall"]`, ""},
		{"new name", `["gem"]`, `["gem"]`, ""},
		{"empty", `[]`, `[]`, ""},
		{"number", `4`, "", `want a list of category names, such as ["player"], got 4`},
		{"one word", `"player"`, "", "want a list of category names"},
		{"numbers", `[1]`, "", "want a list of category names"},
		{"empty name", `["wall", ""]`, "", "the name of a category is empty"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var c Categories
			err := json.Unmarshal([]byte(tt.in), &c)
			if tt.err != "" {
				if err == nil || !strings.Contains(err.Error(), tt.err) {
					t.Fatalf("err = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			out, err := json.Marshal(Collider{Category: c})
			if err != nil || !strings.Contains(string(out), `"Category":`+tt.out) {
				t.Errorf("wrote %s, %v; want %s", out, err, tt.out)
			}
		})
	}
	if _, err := json.Marshal(Category(7)); err == nil || !strings.Contains(err.Error(), "category 7 has no name: name it with collision.NameCategories") {
		t.Errorf("unnamed: %v", err)
	}
}
