package releasecheck

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestTitle(t *testing.T) {
	tests := []struct {
		title string
		ok    bool
	}{
		{"feat(editor): capabilities in ready", true},
		{"fix: a crash on an empty level", true},
		{"feat(editor/bridge)!: rename the ready message", true},
		{"refactor!: drop the old loader", true},
		{"chore(main): release 0.0.2", true},
		{"deps: bump the ECS", true},
		{"perf(god): fewer allocations", true},
		{"feature: add tweens", false},
		{"Feat: capital type", false},
		{"feat(Editor): capital scope", false},
		{"editor/bridge: capabilities in ready", false},
		{"Ship script games with prebuilt releases (#73)", false},
		{"feat:missing space", false},
		{"feat: ", false},
		{"feat(): empty scope", false},
		{"", false},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			err := Title(tt.title)
			if (err == nil) != tt.ok {
				t.Fatalf("Title(%q) = %v, want ok %v", tt.title, err, tt.ok)
			}
			if err != nil && !strings.Contains(err.Error(), "<type>(<scope>)!: <summary>") {
				t.Fatalf("error %q does not show the form", err)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	tests := []struct {
		tag  string
		want string // substring of the error, "" for none
	}{
		{"v0.0.2", ""},
		{"v0.12.3", ""},
		{"v1.0.0", "versions stay at 0"},
		{"v2.3.4", "versions stay at 0"},
		{"0.0.2", "is not v<major>"},
		{"v0.0", "is not v<major>"},
		{"v0.01.2", "is not v<major>"},
		{"v0.0.2-rc.1", "is not v<major>"},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			err := Version(tt.tag)
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Version(%q) = %v", tt.tag, err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Version(%q) = %v, want %q", tt.tag, err, tt.want)
			}
		})
	}
}

// TestReleasePleaseConfig checks the settings of release-please-config.json
// that the release design depends on (doc/design/releases.md), so a change
// to the file cannot quietly break them.
func TestReleasePleaseConfig(t *testing.T) {
	var cfg struct {
		ReleaseType               string `json:"release-type"`
		IncludeComponentInTag     *bool  `json:"include-component-in-tag"`
		BumpMinorPreMajor         bool   `json:"bump-minor-pre-major"`
		BumpPatchForMinorPreMajor bool   `json:"bump-patch-for-minor-pre-major"`
		Draft                     bool   `json:"draft"`
		ForceTagCreation          bool   `json:"force-tag-creation"`
		IncludeCommitAuthors      bool   `json:"include-commit-authors"`
		ChangelogType             string `json:"changelog-type"`
		Header                    string `json:"pull-request-header"`
		Footer                    string `json:"pull-request-footer"`
		Sections                  []struct {
			Type   string `json:"type"`
			Hidden bool   `json:"hidden"`
		} `json:"changelog-sections"`
		Packages map[string]json.RawMessage `json:"packages"`
	}
	readJSON(t, "../../../release-please-config.json", &cfg)

	checks := []struct {
		name string
		ok   bool
	}{
		{"release-type is go", cfg.ReleaseType == "go"},
		{"tags have no component (v0.N.M)", cfg.IncludeComponentInTag != nil && !*cfg.IncludeComponentInTag},
		{"breaking changes bump the minor before 1.0", cfg.BumpMinorPreMajor},
		{"features bump the patch before 1.0", cfg.BumpPatchForMinorPreMajor},
		{"releases start as drafts", cfg.Draft},
		{"the tag is created with the draft", cfg.ForceTagCreation},
		{"no commit authors in the changelog", !cfg.IncludeCommitAuthors},
		{"the default changelog, without user names", cfg.ChangelogType == "default"},
		{"a header of its own", cfg.Header != ""},
		{"a footer of its own", cfg.Footer != ""},
		{"no generated-with line", !strings.Contains(strings.ToLower(cfg.Header+cfg.Footer), "generated with")},
		{"one package at the root", len(cfg.Packages) == 1 && cfg.Packages["."] != nil},
	}
	for _, c := range checks {
		if !c.ok {
			t.Errorf("release-please-config.json: want %s", c.name)
		}
	}

	var types, shown []string
	for _, s := range cfg.Sections {
		types = append(types, s.Type)
		if !s.Hidden {
			shown = append(shown, s.Type)
		}
	}
	if !slices.Equal(types, Types) {
		t.Errorf("changelog-sections types = %v, want Types %v", types, Types)
	}
	if want := []string{"feat", "fix", "perf"}; !slices.Equal(shown, want) {
		t.Errorf("shown changelog sections = %v, want %v", shown, want)
	}
}

// TestManifestVersion checks that the version release-please starts from is
// a valid release at major version 0.
func TestManifestVersion(t *testing.T) {
	var manifest map[string]string
	readJSON(t, "../../../.release-please-manifest.json", &manifest)
	v, ok := manifest["."]
	if !ok || len(manifest) != 1 {
		t.Fatalf(".release-please-manifest.json = %v, want one entry for \".\"", manifest)
	}
	if err := Version("v" + v); err != nil {
		t.Fatal(err)
	}
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
