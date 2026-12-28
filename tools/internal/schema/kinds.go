package schema

import (
	"slices"
	"strings"

	"github.com/weakpixel/engine/support/gameconfig"
	"github.com/weakpixel/engine/runtime/god"
	"github.com/weakpixel/engine/input"
	"github.com/weakpixel/engine/formats/worldfile"
)

// kind is one JSON file kind with a fixed shape.
type kind struct {
	// name is the output file's stem: <name>.schema.json.
	name  string
	title string
	desc  string
	// build returns the shape as a GOD TypeSchema.
	build func() (*god.TypeSchema, error)
	// raw is a ready JSON Schema for a shape TypeSchema cannot express; used
	// instead of build.
	raw map[string]any
}

// Small constructors keep the descriptions below readable.
func obj(desc string, required []string, props map[string]*god.TypeSchema) *god.TypeSchema {
	slices.Sort(required)
	return &god.TypeSchema{Type: "object", Description: desc, Properties: props, Required: required}
}

func str(desc string) *god.TypeSchema { return &god.TypeSchema{Type: "string", Description: desc} }
func boolean(desc string) *god.TypeSchema {
	return &god.TypeSchema{Type: "boolean", Description: desc}
}

func integer(desc string, min float64) *god.TypeSchema {
	return &god.TypeSchema{Type: "integer", Description: desc, Minimum: &min}
}

func number(desc string) *god.TypeSchema {
	return &god.TypeSchema{Type: "number", Description: desc}
}

func list(item *god.TypeSchema) *god.TypeSchema {
	return &god.TypeSchema{Type: "array", Items: item}
}

func point(desc string) *god.TypeSchema {
	return obj(desc, []string{"x", "y"}, map[string]*god.TypeSchema{"x": {Type: "integer"}, "y": {Type: "integer"}})
}

func rect(desc string) *god.TypeSchema {
	i := &god.TypeSchema{Type: "integer"}
	return obj(desc, []string{"x", "y", "w", "h"}, map[string]*god.TypeSchema{"x": i, "y": i, "w": i, "h": i})
}

// kinds lists the fixed-shape kinds. The Go types that load them are named
// in each description; tests check the shipped sample files against them.
func kinds() []kind {
	return []kind{
		{name: "runtime/anim", title: "weakpixel animation definition (*.anim.json)", build: animShape,
			desc: "Gameplay data layered over an Aseprite export (animfile.File)."},
		{name: "atlas", title: "weakpixel atlas (*.atlas.json, TexturePacker)", raw: atlasShape(),
			desc: "TexturePacker JSON, hash or array form. Only the fields the engine reads are described."},
		{name: "bindings", title: "weakpixel input bindings (bindings.json)", build: bindingsShape,
			desc: "Default input bindings (input.BindingsFile)."},
		{name: "game", title: "weakpixel script game settings (game.json)", build: gameShape,
			desc: "The settings of a script game (package gameconfig)."},
		{name: "library", title: "weakpixel asset library config (library.json)", build: libraryShape,
			desc: "Optional overrides at the library root (library.Config)."},
		{name: "weakpixel", title: "weakpixel project settings (.weakpixel.json)", build: projectShape,
			desc: "Where the tools and the editor find the project's files (package project)."},
	}
}

func animShape() (*god.TypeSchema, error) {
	shape := obj("A hit or hurt box over a range of frames.", []string{"kind", "rect"}, map[string]*god.TypeSchema{
		"kind": str(`"hit" or "hurt".`),
		"id":   str("Names the shape for game code."),
		"frames": obj("Frame range in play order; absent means every frame.", []string{"from"}, map[string]*god.TypeSchema{
			"from": integer("First frame.", 0), "to": integer("Last frame; absent means the last one.", 0),
		}),
		"rect": rect("Rectangle relative to the pivot, y down."),
	})
	clip := obj("Overrides of one clip.", nil, map[string]*god.TypeSchema{
		"loop":      boolean("Loop the clip."),
		"speed":     number("Playback speed factor."),
		"fps":       integer("Frames per second; replaces the sheet's durations.", 1),
		"durations": list(integer("Milliseconds.", 1)),
		"pivot":     point("Pivot in the trimmed sprite image."),
		"shapes":    list(shape),
	})
	return obj("", []string{"version", "sheet"}, map[string]*god.TypeSchema{
		"version":     {Type: "integer", Description: "Format version, 1.", Minimum: god.Ptr(1.0), Maximum: god.Ptr(1.0)},
		"sheet":       str("Aseprite export, relative to this file."),
		"pivot":       point("Default pivot in the trimmed sprite image."),
		"defaultClip": str("Clip played when none is asked for."),
		"body":        list(rect("Body rectangle relative to the pivot.")),
		"clips":       {Type: "object", Description: "Clip overrides by tag name, in play order.", AdditionalProperties: clip},
	}), nil
}

// atlasShape is TexturePacker's JSON: "frames" is an object keyed by frame
// name or an array with a "filename" each, which TypeSchema cannot express.
func atlasShape() map[string]any {
	num := map[string]any{"type": "number"}
	rectS := map[string]any{
		"type": "object", "required": []string{"x", "y", "w", "h"},
		"properties": map[string]any{"x": num, "y": num, "w": num, "h": num},
	}
	frame := map[string]any{
		"type": "object", "required": []string{"frame"},
		"properties": map[string]any{
			"filename":         map[string]any{"type": "string", "description": "Frame name (array form)."},
			"frame":            rectS,
			"rotated":          map[string]any{"type": "boolean"},
			"trimmed":          map[string]any{"type": "boolean"},
			"spriteSourceSize": rectS,
			"sourceSize":       map[string]any{"type": "object", "properties": map[string]any{"w": num, "h": num}},
			"pivot":            map[string]any{"type": "object", "properties": map[string]any{"x": num, "y": num}},
		},
	}
	return map[string]any{
		"type": "object", "required": []string{"frames", "meta"},
		"properties": map[string]any{
			"frames": map[string]any{"oneOf": []any{
				map[string]any{"type": "object", "additionalProperties": frame},
				map[string]any{"type": "array", "items": frame},
			}},
			"meta": map[string]any{
				"type": "object", "required": []string{"image"},
				"properties": map[string]any{"image": map[string]any{"type": "string", "description": "Texture, relative to this file."}},
			},
		},
	}
}

func bindingsShape() (*god.TypeSchema, error) { return parseTypeSchema(input.BindingsSchema()) }

// gameShape describes game.json. Tests check it covers gameconfig.Keys()
// exactly.
func gameShape() (*god.TypeSchema, error) {
	players := integer("Number of player slots (default 1).", 1)
	players.Maximum = god.Ptr(float64(gameconfig.MaxPlayers))
	background := str("Clear color, #rrggbb or #rrggbbaa.")
	background.Format = god.FormatColor
	zoom := number("Zoom of the camera, greater than 0 (default 1).")
	zoom.Minimum = god.Ptr(0.0)
	params := list(&god.TypeSchema{Type: "number"})
	params.Description = "Up to 4 numbers the shader reads as Params."
	blend := str("How the layer is put on the picture below: " + strings.Join(worldfile.BlendNames, ", ") + " (default normal).")
	clearColor := str("#rrggbb or #rrggbbaa the layer starts as in every frame.")
	clearColor.Format = god.FormatColor
	seconds := func(desc string) *god.TypeSchema {
		s := number(desc)
		s.Minimum = god.Ptr(0.0)
		return s
	}
	amount := func(desc string, most float64) *god.TypeSchema {
		s := seconds(desc)
		s.Maximum = god.Ptr(most)
		return s
	}
	glow := func(desc string) *god.TypeSchema {
		return obj(desc, nil, map[string]*god.TypeSchema{
			"threshold": amount("Brightness above which a pixel glows (default 0.7).", 1),
			"strength":  amount("Scales the glow; 0 is none (default 1).", worldfile.MaxGlowStrength),
			"radius":    amount("How far it reaches: 1 is about 8 pixels (default 1).", worldfile.MaxGlowRadius),
		})
	}
	collisionLayer := integer("Number of the layer, the bit in a collider's Layer and Mask.", 0)
	collisionLayer.Maximum = god.Ptr(float64(gameconfig.MaxCollisionLayer))
	return obj("", nil, map[string]*god.TypeSchema{
		"screenLayers": list(obj("A layer above every world. The list is back to front.", []string{"id"}, map[string]*god.TypeSchema{
			"id": str("Name that prefabs, scenes and scripts use."),
			"effect": obj("Draw the layer into its own image and composite it.", nil, map[string]*god.TypeSchema{
				"shader": str("Asset key of a Kage shader."), "params": params, "blend": blend, "clear": clearColor,
				"sampleBelow": boolean("The shader reads what is drawn below the layer."),
				"glow":        glow("The bright parts of the layer shine over what is around them."),
			}),
		})),
		"collisionLayers": list(obj("The name of a collision layer.", []string{"name", "layer"}, map[string]*god.TypeSchema{
			"name": str("Name that the tile layers of worlds and scripts use."), "layer": collisionLayer,
		})),
		"post": list(obj("An effect over the finished picture, the HUD included. The list is in the order they run.", []string{"name"}, map[string]*god.TypeSchema{
			"name":   str("Name that scripts switch it by."),
			"shader": str("Asset key of a Kage shader. An effect has a shader or a bloom."), "params": params,
			"bloom": glow("The bright parts of the whole picture glow."),
			"off":   boolean("Start switched off."),
			"final": boolean("Run the shader at the resolution of the window, for scanlines; only the last effect."),
		})),
		"transitions": list(obj("A room transition drawn by a shader.", []string{"name", "shader"}, map[string]*god.TypeSchema{
			"name":   str("Name that exits and scripts choose it by."),
			"shader": str("Asset key of a Kage shader."),
			"out":    seconds("Seconds to cover the old room; left out, the game's default."),
			"in":     seconds("Seconds to uncover the new room; left out, the game's default."),
		})),
		"defaultTransition": str("Transition of exits that name none (default fade)."),
		"scripts": obj("How scripts run.", nil, map[string]*god.TypeSchema{
			"objects": str("Stage in which the root runs the Script components of the objects: " + strings.Join(gameconfig.ObjectScriptStages, ", ") +
				" (default simulate); none runs no object scripts. engine.Behaviors in game.gs sets it too, at the place of its call."),
		}),
		"title": str("Title of the window."),
		"window": obj("Size of the window.", []string{"width", "height"}, map[string]*god.TypeSchema{
			"width": integer("Width in device-independent pixels (default 1280).", 1), "height": integer("Height (default 720).", 1),
		}),
		"screen": obj("The screen the game draws on. width and height come together.", nil, map[string]*god.TypeSchema{
			"width": integer("Width in game pixels (default 320).", 1), "height": integer("Height in game pixels (default 180).", 1),
			"integerScale": boolean("Scale the screen by whole numbers only."),
			"zoom":         zoom, "background": background,
		}),
		"tps":           integer("Ticks per second (default 60).", 1),
		"startupScreen": boolean("Show the engine's startup screen (default true)."),
		"input": obj("Input.", nil, map[string]*god.TypeSchema{
			"bindings": str("Asset key of the bindings file."),
			"mappings": list(str("Input mapping every player starts with.")),
			"players":  players,
		}),
		"start": obj("The room the game opens with.", []string{"world"}, map[string]*god.TypeSchema{
			"world": str("Asset key of the world (*.world.json)."),
			"runtime/room":  str("Id of the room; left out, the world's default room."),
			"spawn": str("Spawn point the hero arrives on."),
		}),
	}), nil
}

func libraryShape() (*god.TypeSchema, error) {
	return obj("", nil, map[string]*god.TypeSchema{
		"entries": {
			Type:                 "object",
			Description:          "Extra entry keys by group name: a font size to preload, or a file that should load on its own.",
			AdditionalProperties: list(str("Asset key, for example global/fonts/ui.ttf#16.")),
		},
	}), nil
}

// projectShape describes .weakpixel.json. Tests check it covers
// project.Keys() exactly.
func projectShape() (*god.TypeSchema, error) {
	section := func(desc string, props map[string]*god.TypeSchema) *god.TypeSchema {
		return obj(desc, nil, props)
	}
	min0 := god.Ptr(0.0)
	return obj("", nil, map[string]*god.TypeSchema{
		"engine": {Type: "string", Description: "The engine release a script game runs on, such as v0.1.0 (ignored with a go.mod)."},
		"runtime/god": section("Game Object definition files.", map[string]*god.TypeSchema{
			"specs": str("Folder of the per-package GOD files."),
			"out":   str("The merged project GOD."),
		}),
		"godDoc": section("Rendered GOD documentation.", map[string]*god.TypeSchema{"out": str("Output folder.")}),
		"schema": section("JSON schemas for editors.", map[string]*god.TypeSchema{"out": str("Folder wpix schema writes into.")}),
		"assets": section("The asset library.", map[string]*god.TypeSchema{
			"root":    str("Library root; asset keys are relative to it."),
			"prefabs": str("Folder of new prefabs under the root."),
		}),
		"editor": section("The level editor in an editor host such as Weakpixel Studio.", map[string]*god.TypeSchema{
			"game":        str("Directory of the package the editor builds to WebAssembly."),
			"tags":        list(str("Build tag.")),
			"tools":       str("Directory of the game's own wpix-editor main, built instead of the engine's for the tools and the prefab stage."),
			"snap":        str("How drags round positions: pixel (whole world units, the default), grid (the grid of the world, or editor.prefab.grid in a prefab) or free (no rounding)."),
			"grid":        {Type: "number", Description: "No effect: the grids of a world are in its document.", Minimum: min0},
			"screenshots": str("Folder screenshots are saved to, relative to this file."),
			"runtime/prefab": section("The prefab stage.", map[string]*god.TypeSchema{
				"background": str("Background colour as #rrggbb."),
				"grid":       {Type: "number", Description: "Grid step in world units, greater than 0 (default 16).", Minimum: min0},
			}),
			"rate": section("Tick rates of the editor build, in ticks per second.", map[string]*god.TypeSchema{
				"idle":   integer("Rate while nothing happens in edit mode (default 10).", 0),
				"active": integer("Rate while the user works in the view (default 60).", 1),
				"hidden": integer("Rate while the view is not on screen; 0 stops ticks (default 0).", 0),
			}),
		}),
	}), nil
}
