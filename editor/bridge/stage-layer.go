package bridge

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // backdrops may be JPEG files
	_ "image/png"  // and PNG files

	"github.com/weakpixel/engine/editor"
)

// keepBackdrop is the "backdrop" that keeps the picture shown.
const keepBackdrop = "same"

// SetStageLayer gives the bridge of a prefab stage what
// "settings.stage.layer" changes; the host package calls it.
func (b *Bridge) SetStageLayer(l *editor.StageLayer) { b.stageLayer = l }

// showStageLayer applies a "settings.stage.layer". A bad part is an error
// and changes nothing.
func (b *Bridge) showStageLayer(p stageLayerSetting) error {
	if b.stageLayer == nil {
		return errors.New("the build has no stage layer")
	}
	if p.Effect != nil {
		if err := p.Effect.Check(); err != nil {
			return fmt.Errorf("effect: %w", err)
		}
	}
	if p.Backdrop != keepBackdrop {
		var img image.Image
		if p.Backdrop != "" {
			data, err := base64.StdEncoding.DecodeString(p.Backdrop)
			if err != nil {
				return fmt.Errorf("backdrop: %w", err)
			}
			if img, _, err = image.Decode(bytes.NewReader(data)); err != nil {
				return fmt.Errorf("backdrop: %w", err)
			}
		}
		b.stageLayer.SetBackdrop(img)
	}
	b.stageLayer.SetEffect(p.Effect)
	return nil
}
