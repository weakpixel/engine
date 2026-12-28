package release

import "path/filepath"

// EditorFiles are the files of each editor zip: the editor's module, named
// game.wasm because that is what the host page of an editor loads, and the
// wasm_exec.js of the Go toolchain that built it (the two must match).
var EditorFiles = []string{"game.wasm", "wasm_exec.js"}

// EnsureEditor returns the folders with the unpacked editor files of version:
// levelDir (the level editor of script games, [LevelAsset]) and toolsDir (the
// tool editors, [ToolsAsset]), each holding [EditorFiles]. They are
// <cache>/<version>/editor-level and <cache>/<version>/editor-tools.
//
// The first call downloads both zips, checks them against the release's
// checksums.txt and unpacks them; later calls make no network call, so a
// cached version works offline. Callers serve the folders and never change
// them. An empty version is an error (see [Ensure]); use [EditorFromSource]
// for a checkout.
func EnsureEditor(version string) (levelDir, toolsDir string, err error) {
	levelDir, err = ensureUnpacked(version, LevelAsset, "editor-level", EditorFiles)
	if err != nil {
		return "", "", err
	}
	toolsDir, err = ensureUnpacked(version, ToolsAsset, "editor-tools", EditorFiles)
	if err != nil {
		return "", "", err
	}
	return levelDir, toolsDir, nil
}

// editorDirs returns the folders of the editor files under root.
func editorDirs(root string) (levelDir, toolsDir string) {
	return filepath.Join(root, "editor-level"), filepath.Join(root, "editor-tools")
}
