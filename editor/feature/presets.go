package feature

import "github.com/weakpixel/engine/runtime/collision"

// SpritePreset is an image at a position.
// +game:preset:name=Sprite,label="Sprite"
type SpritePreset struct {
	Sprite
}

// AnimatedSpritePreset is a sprite that plays clips.
// +game:preset:name=AnimatedSprite,label="Animated sprite"
type AnimatedSpritePreset struct {
	Animation
}

// TextPreset is a string at a position.
// +game:preset:name=Text,label="Text"
type TextPreset struct {
	Text
}

// PanelPreset is a nine-slice frame.
// +game:preset:name=Panel,label="Panel"
type PanelPreset struct {
	Panel
}

// ParallaxPanelPreset is a frame with up to four parallax images.
// +game:preset:name=ParallaxPanel,label="Parallax panel"
type ParallaxPanelPreset struct {
	ParallaxPanel
}

// ParticlesPreset is a particle effect at a position.
// +game:preset:name=Particles,label="Particles"
type ParticlesPreset struct {
	Particles
}

// SoundPreset is a sound at a position.
// +game:preset:name=Sound,label="Sound"
type SoundPreset struct {
	Sound
}

// Crate is a box that falls and can be pushed around.
// +game:preset:label="Physics crate",category=Physics
type Crate struct {
	Sprite
	DynamicBody
}

// Platform is a static sprite that others stand on.
// +game:preset:label="Platform",category=Physics
type Platform struct {
	Sprite
	Collision
	// +game:component
	// +game:init:Static=true
	Collider *collision.Collider
}

// MovingPlatform is a platform that glides back and forth, carrying what
// stands on it.
// +game:preset:label="Moving platform",category=Physics
type MovingPlatform struct {
	Sprite
	DrivenByTweens
	TweenMotion
}

// Character is an animated mover: the start of a hero or an enemy.
// +game:preset:label="Character",category=Physics
type Character struct {
	Animation
	Mover
}

// Talker is a text that speaks in a voice, fixed to the screen.
// +game:preset:label="Talker",category=Speech
type Talker struct {
	Voice
	FixedToScreen
}

// DialogueBoxPreset is a text fixed to the screen that plays a dialogue file.
// +game:preset:name=DialogueBox,label="Dialogue box",category=Speech
type DialogueBoxPreset struct {
	Dialogue
	FixedToScreen
}

// RoomExitPreset is an exit area.
// +game:preset:name=RoomExit,label="Room exit",category=Rooms
type RoomExitPreset struct {
	RoomExit
}

// SpawnPointPreset is an arrival point.
// +game:preset:name=SpawnPoint,label="Spawn point",category=Rooms
type SpawnPointPreset struct {
	SpawnPoint
}
