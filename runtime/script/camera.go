package script

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/weakpixel/engine/formats/worldfile"
	"github.com/weakpixel/engine/goscript"
)

// addCamera registers camera.SetFollow. It is here and not with
// a script:export marker, because its argument is a dict: a field that is not in it
// keeps following the room, which a struct literal could not say.
func (rt *Runtime) addCamera(env *goscript.Env) {
	const fn = "camera.SetFollow"
	env.TypedFunc(fn, goscript.Signature{Params: []goscript.ValueType{{Kind: goscript.KindDict}}}, func(c *goscript.Call) error {
		block, err := cameraBlock(c.Arg(0))
		if err == nil {
			err = rt.engine.SetCameraFollow(block)
		}
		if err != nil {
			return fmt.Errorf("%s: %w", fn, err)
		}
		return nil
	})
}

// cameraBlock reads a dict with the names and units of the camera block of a
// world file.
func cameraBlock(v goscript.Value) (worldfile.Camera, error) {
	var block worldfile.Camera
	if _, ok := v.AsDict(); !ok {
		return block, fmt.Errorf("argument 1: want dict, got %s", kindName(v))
	}
	var text bytes.Buffer
	if err := writeJSON(&text, v, "camera"); err != nil {
		return block, err
	}
	dec := json.NewDecoder(&text)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&block); err != nil {
		// "json: unknown field "zom"" names the mistake, the package does not
		// help.
		return block, fmt.Errorf("%s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return block, nil
}
