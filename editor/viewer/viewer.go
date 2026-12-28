// Package viewer is the "view" tool of wpix-editor: it previews every file
// kind of package filekind that is not edited, with the engine's own
// loaders. A texture is shown on a grid with pan and zoom; an atlas
// (*.atlas.json) shows its frames over the texture, and a font (*.ttf, *.otf) shows sample text at the sizes the
// project uses. A Tiled map (*.tmj, *.tmx) shows its layers and objects, a tileset
// (*.tsj, *.tsx) its tiles with ids, collision shapes and animations. A shader (*.kage) is drawn
// on a texture with a control per +shader:param marker. An Aseprite export
// (*.aseprite.json, *.ase.json) plays its clips in the anim tool's read-only
// layout, a voice or a dialogue is spoken by the voice tool, and a sound or
// music file (*.wav, *.ogg, *.mp3) is played, with sound.
package viewer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/weakpixel/asset"
	"github.com/weakpixel/engine/editor/animedit"
	"github.com/weakpixel/engine/editor/filekind"
	"github.com/weakpixel/engine/editor/toolshell"
	"github.com/weakpixel/engine/editor/voiceview"
	"github.com/weakpixel/engine/formats/tiled"
	"github.com/weakpixel/engine/worldmap/tiledimport"
)

// kindOf returns the kind of the file at asset key of fsys, which must be one
// the viewer previews: a kind of [filekind.All] that is not edited. A plain
// *.json or *.xml is recognized by its content ([filekind.OfFile]).
func kindOf(fsys fs.FS, key string) (filekind.Kind, error) {
	info, err := filekind.OfFile(fsys, key)
	if err != nil {
		return "", fmt.Errorf("view: %w", err)
	}
	if info.Edits {
		return "", fmt.Errorf("view: %s opens in the %s editor, not in the preview", path.Base(key), info.Kind)
	}
	return info.Kind, nil
}

// Viewer is the "view" tool, the preview of every kind of [filekind.All]
// that is not edited: it picks the previewer of its file when it opens, and
// passes everything on to it. It is a [toolshell.Tool] without a document, a
// [toolshell.Closer] (the host can switch it to another file) and a
// [toolshell.Initializer]: when its first file is a voice or a dialogue it
// installs package speech, and only then can it show those kinds. A page or
// window that starts without sound reloads to show them. An audio file
// needs no installation (it plays through the audio device, if there is
// one), but its page or window also starts with sound.
type Viewer struct {
	inner toolshell.Tool
	// voice is the voice and dialogue previewer, set by Init when the first
	// file has sound. It is kept across files: speech is installed once.
	voice *voiceview.Tool
	// scope holds the assets of the file shown, so switching files unloads
	// the previous ones instead of keeping them in the global scope.
	scope *asset.Scope
}

// The shell finds these interfaces of the viewer with type assertions, and
// the viewer those of its previewers: each previewer that spawns entities is
// a closer, and each that moves things every tick a Syncer.
var (
	_ toolshell.Initializer = (*Viewer)(nil)
	_ toolshell.Closer      = (*Viewer)(nil)
	_ toolshell.Syncer      = (*Viewer)(nil)
	_ toolshell.Checker     = (*Viewer)(nil)
	_ toolshell.Capable     = (*Viewer)(nil)

	_ toolshell.TextPreviewer = (*Viewer)(nil)
	_ toolshell.TextPreviewer = (*tilesetView)(nil)

	_ closer           = (*textureView)(nil)
	_ toolshell.Syncer = (*textureView)(nil)
	_ closer           = (*atlasView)(nil)
	_ toolshell.Syncer = (*atlasView)(nil)
	_ closer           = (*shaderView)(nil)
	_ toolshell.Syncer = (*shaderView)(nil)
	_ closer           = (*mapView)(nil)
	_ closer           = (*tilesetView)(nil)
	_ toolshell.Syncer = (*tilesetView)(nil)
	_ closer           = (*asepritePreview)(nil)
	_ toolshell.Syncer = (*asepritePreview)(nil)
	_ closer           = (*audioView)(nil)
	_ toolshell.Syncer = (*audioView)(nil)
	_ closer           = voicePreview{}
	_ toolshell.Syncer = voicePreview{}
	_ toolshell.Tool   = (*fontView)(nil)
)

// closer is a previewer that spawned entities.
type closer interface {
	close(s *toolshell.Shell)
}

// New returns a viewer.
func New() toolshell.Tool { return &Viewer{inner: idle{}} }

// idle is the previewer before Open and after a file that cannot be shown.
type idle struct{}

func (idle) Open(*toolshell.Shell, string) error       { return nil }
func (idle) Update(*toolshell.Shell)                   {}
func (idle) Draw(*toolshell.Shell, ebiten.FinalScreen) {}
func (idle) State() toolshell.State                    { return toolshell.State{Title: "view"} }
func (idle) Set(id string, _ json.RawMessage) error {
	return fmt.Errorf("view: unknown control %q", id)
}
func (idle) Invoke(string, json.RawMessage) (json.RawMessage, error) {
	return nil, fmt.Errorf("view: %w", toolshell.ErrUnknownCommand)
}

// Check reports whether the viewer can show the file at asset key of fsys.
// The command calls it before opening a window.
func (*Viewer) Check(fsys fs.FS, key string) error {
	_, err := kindOf(fsys, key)
	return err
}

// Init implements [toolshell.Initializer]: a first file with sound installs
// the voice previewer, which installs package speech.
func (v *Viewer) Init(s *toolshell.Shell) {
	if info, err := filekind.OfFile(s.FS(), s.Key()); err == nil && (info.Kind == filekind.Voice || info.Kind == filekind.Dialogue) && v.voice == nil {
		v.voice = voiceview.New().(*voiceview.Tool)
		v.voice.Init(s)
	}
}

// Open implements [toolshell.Tool].
func (v *Viewer) Open(s *toolshell.Shell, key string) error {
	k, err := kindOf(s.FS(), key)
	if err != nil {
		return err
	}
	if v.scope == nil {
		v.scope = s.Engine().Assets().NewScope("view")
		asset.Register(s.Engine().Assets(), convertLoader{}, tiledimport.Result{Map: &tiled.Map{}})
	}
	switch k {
	case filekind.Voice, filekind.Dialogue:
		if v.voice == nil {
			return fmt.Errorf("view: %s has sound: it shows in a page or window that starts with it", path.Base(key))
		}
		v.inner = voicePreview{v.voice}
	case filekind.Audio:
		v.inner = &audioView{scope: v.scope}
	case filekind.Aseprite:
		v.inner = &asepritePreview{Tool: animedit.NewPreview(v.scope)}
	case filekind.Atlas:
		v.inner = &atlasView{textureView: textureView{scope: v.scope}}
	case filekind.Font:
		v.inner = &fontView{scope: v.scope}
	case filekind.Map:
		v.inner = &mapView{tiledBase: tiledBase{scope: v.scope}}
	case filekind.Tileset:
		v.inner = &tilesetView{tiledBase: tiledBase{scope: v.scope}}
	case filekind.Shader:
		v.inner = &shaderView{textureView: textureView{scope: v.scope}}
	default:
		v.inner = &textureView{scope: v.scope}
	}
	return v.inner.Open(s, key)
}

// Close implements [toolshell.Closer]: it removes the previewer's entities
// and releases the file's assets; they unload at the engine's next asset
// update unless the next file holds them again.
func (v *Viewer) Close(s *toolshell.Shell) {
	if c, ok := v.inner.(closer); ok {
		c.close(s)
	}
	v.inner = idle{}
	if v.scope != nil {
		v.scope.Release()
	}
}

// Update implements [toolshell.Tool].
func (v *Viewer) Update(s *toolshell.Shell) { v.inner.Update(s) }

// Sync implements [toolshell.Syncer] for the previewers that need it.
func (v *Viewer) Sync(s *toolshell.Shell) {
	if sy, ok := v.inner.(toolshell.Syncer); ok {
		sy.Sync(s)
	}
}

// Draw implements [toolshell.Tool].
func (v *Viewer) Draw(s *toolshell.Shell, screen ebiten.FinalScreen) { v.inner.Draw(s, screen) }

// State implements [toolshell.Tool].
func (v *Viewer) State() toolshell.State { return v.inner.State() }

// Set implements [toolshell.Tool].
func (v *Viewer) Set(id string, val json.RawMessage) error { return v.inner.Set(id, val) }

// Invoke implements [toolshell.Tool].
func (v *Viewer) Invoke(command string, args json.RawMessage) (json.RawMessage, error) {
	return v.inner.Invoke(command, args)
}

// WantsText implements [toolshell.TextPreviewer]: a tileset shows the host's
// unsaved text.
func (v *Viewer) WantsText() bool {
	p, ok := v.inner.(toolshell.TextPreviewer)
	return ok && p.WantsText()
}

// ShowText implements [toolshell.TextPreviewer].
func (v *Viewer) ShowText(text []byte) error {
	p, ok := v.inner.(toolshell.TextPreviewer)
	if !ok {
		return errors.New("view: this file is shown from disk")
	}
	return p.ShowText(text)
}

// Capabilities implements [toolshell.Capable]: those of the previewer of
// the open file, if it has any.
func (v *Viewer) Capabilities() []string {
	if c, ok := v.inner.(toolshell.Capable); ok {
		return c.Capabilities()
	}
	return nil
}
