// Package scriptfmt formats goscript source files with Go's source formatter.
package scriptfmt

import (
	"bytes"
	"errors"
	"fmt"
	"go/format"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Format formats each explicit .gs file and each .gs file found recursively
// under the supplied directories. Non-.gs files found in directories are
// skipped. With no paths, Format uses the current directory.
//
// Files that already have canonical formatting are not rewritten. Errors are
// collected across paths and name the file or directory that caused them.
func Format(paths []string) error {
	if len(paths) == 0 {
		paths = []string{"."}
	}

	var files []string
	var errs []error
	seen := map[string]bool{}
	add := func(path string) {
		abs, err := filepath.Abs(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			return
		}
		if !seen[abs] {
			seen[abs] = true
			files = append(files, path)
		}
	}

	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if !info.IsDir() {
			if filepath.Ext(path) != ".gs" {
				errs = append(errs, fmt.Errorf("%s: expected a .gs file or directory", path))
				continue
			}
			if !info.Mode().IsRegular() {
				errs = append(errs, fmt.Errorf("%s: not a regular file", path))
				continue
			}
			add(path)
			continue
		}

		err = filepath.WalkDir(path, func(file string, entry fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				errs = append(errs, fmt.Errorf("%s: %w", file, walkErr))
				return nil
			}
			if entry.IsDir() || filepath.Ext(file) != ".gs" {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", file, err))
				return nil
			}
			if !info.Mode().IsRegular() {
				errs = append(errs, fmt.Errorf("%s: not a regular file", file))
				return nil
			}
			add(file)
			return nil
		})
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
		}
	}

	slices.Sort(files)
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		formatted, err := format.Source(src)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if bytes.Equal(src, formatted) {
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		if err := os.WriteFile(path, formatted, info.Mode().Perm()); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
		}
	}
	return errors.Join(errs...)
}
