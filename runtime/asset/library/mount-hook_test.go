package library

import (
	"io/fs"
	"slices"
	"testing"

	"github.com/weakpixel/asset"
)

// TestMountHook checks that the hooks run for the used packages and then
// the package, once its files are readable and before its entries start,
// for loose and for packed packages.
func TestMountHook(t *testing.T) {
	tests := []struct {
		name string
		open func(t *testing.T) (*Library, *asset.Server)
	}{
		{"loose", func(t *testing.T) (*Library, *asset.Server) { return open(t, fixture()) }},
		{"packed", func(t *testing.T) (*Library, *asset.Server) {
			lib, srv, _ := packed(t)
			return lib, srv
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lib, srv := tt.open(t)
			var log []string
			lib.OnMount(func(sc *asset.Scope, pkg *Package) {
				// The package's files are readable in the hook.
				for _, f := range pkg.Files {
					if _, err := fs.ReadFile(lib.FS(), f); err != nil {
						t.Errorf("hook of %s: %v", pkg.Name, err)
					}
				}
				log = append(log, "mount "+pkg.Name)
			})
			lib.SetLoader(KindSound, func(sc *asset.Scope, key string) { log = append(log, "entry "+key) })
			lib.SetLoader(KindMusic, func(sc *asset.Scope, key string) { log = append(log, "entry "+key) })
			ld := lib.LoadPackage(srv.NewScope("forest"), "forest")
			settle(t, lib, srv, ld)
			if err := ld.Err(); err != nil {
				t.Fatal(err)
			}
			want := []string{"mount global", "mount trees", "mount forest", "entry forest/music/theme.ogg"}
			if !slices.Equal(log, want) {
				t.Fatalf("log = %q, want %q", log, want)
			}
		})
	}
}

// TestMountHookLate checks that a hook added after packages became readable
// is called for each of them at once, once per package.
func TestMountHookLate(t *testing.T) {
	lib, srv := open(t, fixture())
	ld := lib.LoadPackage(srv.NewScope("forest"), "forest")
	settle(t, lib, srv, ld)
	ld2 := lib.LoadPackage(srv.NewScope("forest 2"), "forest")
	settle(t, lib, srv, ld2)
	var log []string
	lib.OnMount(func(sc *asset.Scope, pkg *Package) { log = append(log, pkg.Name) })
	if want := []string{"global", "trees", "forest"}; !slices.Equal(log, want) {
		t.Fatalf("late hook saw %q, want %q", log, want)
	}
}

// TestUnmountHook checks that releasing the scope of a packed package runs
// the unmount hooks for it and the packages it used, and that a later load
// runs the mount hooks again.
func TestUnmountHook(t *testing.T) {
	lib, srv, _ := packed(t)
	var log []string
	lib.OnMount(func(sc *asset.Scope, pkg *Package) { log = append(log, "mount "+pkg.Name) })
	lib.OnUnmount(func(pkg string) { log = append(log, "unmount "+pkg) })
	sc := srv.NewScope("forest")
	settle(t, lib, srv, lib.LoadPackage(sc, "forest"))
	sc.Release()
	srv.Update()
	slices.Sort(log[3:])
	want := []string{"mount global", "mount trees", "mount forest", "unmount forest", "unmount global", "unmount trees"}
	if !slices.Equal(log, want) {
		t.Fatalf("log = %q, want %q", log, want)
	}
	log = nil
	lib.OnMount(func(*asset.Scope, *Package) {}) // nothing readable to catch up on
	settle(t, lib, srv, lib.LoadPackage(srv.NewScope("forest 2"), "forest"))
	if want := []string{"mount global", "mount trees", "mount forest"}; !slices.Equal(log, want) {
		t.Fatalf("second load: log = %q, want %q", log, want)
	}
}
