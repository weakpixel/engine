package release

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// WebFiles are the files of the web build in [WebAsset]: the page, Go's
// loader and the runtime module.
var WebFiles = []string{"index.html", "wasm_exec.js", "wpix-runtime.wasm"}

// EnsureWeb returns the folder with the unpacked web build of version
// (<cache>/<version>/web), downloading and unpacking [WebAsset] on first
// use. The folder is written under a temporary name and renamed, so an
// existing folder is complete. Callers copy from it or serve it and never
// change it.
func EnsureWeb(version string) (string, error) {
	return ensureUnpacked(version, WebAsset, "web", WebFiles)
}

// ensureUnpacked downloads asset (a zip that holds files), unpacks it into
// <cache>/<version>/<name> and returns that folder. The folder is written
// under a temporary name and renamed, and an archive without one of files is
// an error that leaves no folder.
func ensureUnpacked(version, asset, name string, files []string) (string, error) {
	zipPath, err := Ensure(version, asset)
	if err != nil {
		return "", err
	}
	dest := filepath.Join(filepath.Dir(zipPath), name)
	if _, err := os.Stat(dest); err == nil {
		return dest, nil
	}
	tmp, err := os.MkdirTemp(filepath.Dir(zipPath), name+".part")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	data, err := os.ReadFile(zipPath)
	if err != nil {
		return "", err
	}
	if err := unzip(data, tmp); err != nil {
		return "", fmt.Errorf("%s: %w", zipPath, err)
	}
	for _, f := range files {
		if _, err := os.Stat(filepath.Join(tmp, f)); err != nil {
			return "", fmt.Errorf("%s: no %s in the archive", zipPath, f)
		}
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return dest, nil
}

// unzip extracts data into dir. An entry that would leave dir is an error.
func unzip(data []byte, dir string) error {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		name := path.Clean(f.Name)
		if path.IsAbs(name) || name == ".." || strings.HasPrefix(name, "../") || strings.Contains(name, `\\`) {
			return fmt.Errorf("unsafe path %q", f.Name)
		}
		target := filepath.Join(dir, filepath.FromSlash(name))
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			rc.Close()
			return err
		}
		_, err = io.Copy(out, rc)
		rc.Close()
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	return nil
}
