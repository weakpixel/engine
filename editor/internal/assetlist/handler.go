package assetlist

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strings"
)

// SkippedFolder reports whether a folder of this name is left out of the
// listing, with everything below it: names starting with "." and
// node_modules.
func SkippedFolder(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules"
}

// Handler serves the listing endpoint over fsys: the reference
// implementation of the contract in doc/design/tool-shell.md (Studio serves
// the same answers from the disk). The query has dir (a folder key, "." for
// the root) and depth ("1", the default, or "all"); the answer is a
// [Response], sorted, without skipped folders ([SkippedFolder]). It answers
// 400 for a dir that is not a valid path and 404 for one that is not a
// folder.
func Handler(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dir := r.URL.Query().Get("dir")
		if dir == "" {
			dir = "."
		}
		if !fs.ValidPath(dir) {
			http.Error(w, "bad dir", http.StatusBadRequest)
			return
		}
		all := r.URL.Query().Get("depth") == "all"
		if st, err := fs.Stat(fsys, dir); err != nil || !st.IsDir() {
			http.NotFound(w, r)
			return
		}
		out := Response{Dirs: []string{}, Files: []string{}}
		_ = fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			case p == dir:
				return nil
			case d.IsDir():
				if SkippedFolder(d.Name()) {
					return fs.SkipDir
				}
				out.Dirs = append(out.Dirs, p)
				if !all {
					return fs.SkipDir
				}
			case d.Type().IsRegular():
				out.Files = append(out.Files, p)
			}
			return nil
		})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(out)
	})
}
