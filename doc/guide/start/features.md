# What do you want to do?

Find a task on the left.
**Try first** is the shortest way in, and **All about it** is the reference page.
The recipes are written in Go; the components and files in them work the same in a script game.

- [Levels](#levels)
- [Characters and objects](#characters-and-objects)
- [Picture](#picture)
- [Sound and talking](#sound-and-talking)
- [Controls, menus and text](#controls-menus-and-text)
- [Running the game](#running-the-game)
- [Features that belong together](#features-that-belong-together)
- [Extending the engine](#extending-the-engine)

## Levels

| Task | Try first | All about it |
| --- | --- | --- |
| Make a level | [The world document](../engine/worlds.md#the-document) | [Worlds and rooms](../engine/worlds.md) |
| Paint with tiles | [Layers](../engine/worlds.md#layers) of kind `tiles` | [Tilesets](../engine/tiled.md), [tilemaps](../engine/tilemaps.md) |
| Go through a door | [A door to another room](../recipes/door-to-room.md) | [Rooms and transitions](../engine/rooms.md) |
| Give each world its own hero | [A hero for each world](../recipes/hero-per-world.md) | [The world script](../engine/worlds.md#the-world-script) |
| Scroll from room to room | [Walk from room to room](../recipes/walk-between-rooms.md) | [Open borders](../engine/rooms.md#open-borders) |
| React to the kind of tile | [Slow down on mud](../recipes/tile-properties.md) | [Tile properties](../engine/tiled.md#tile-properties) |
| Keep a chest open, a coin collected | [Rooms that remember](../engine/rooms.md#rooms-that-remember) | [Rooms and transitions](../engine/rooms.md) |
| Give a room extra data | [Custom properties](../engine/worlds.md#custom-properties) | [Worlds and rooms](../engine/worlds.md) |

## Characters and objects

| Task | Try first | All about it |
| --- | --- | --- |
| Script one object | [Your first game, step 3](first-game.md#3-give-the-hero-its-own-script) | [Behaviors](../engine/scripting.md#behaviors) |
| Rules over many objects | [A script system](../engine/scripting.md#running-a-script-system) | [Queries](../engine/scripting.md#queries) |
| Count lives and points for the whole game | [A resource in a library](../engine/scripting.md#declaring-a-resource-in-a-library) | [Resources](../engine/scripting.md#resources) |
| Place or spawn copies | [Your first game, step 4](first-game.md#4-add-gems) | [Prefabs](../engine/game-objects.md#prefabs) |
| Shoot | [Spawn bullets](../recipes/spawn-bullets.md) | [World calls](../engine/scripting.md#world) |
| Notice a touch | [Your first game, step 4](first-game.md#4-add-gems) | [Collision](../engine/collision.md) |
| Stop at walls | [The Mover component](../engine/physics.md#the-mover-component) | [`MoveAndSlide`](../engine/physics.md#moveandslide) |
| Run and jump | [A platformer character](../recipes/platformer-character.md) | [Physics](../engine/physics.md) |
| Fall, bounce, push | [Physics bodies](../engine/physics.md#body) | [Physics](../engine/physics.md) |
| Move a platform | [A moving platform](../recipes/moving-platform.md) | [Kinematic targets](../engine/physics.md#kinematictarget-tweened-platforms) |
| Hold a sword, wear a hat | [Attach in a room](../engine/hierarchy.md#attach-in-a-room) | [Hierarchy](../engine/hierarchy.md) |
| See what is around | [Collision queries](../engine/collision.md#queries) | [Collision](../engine/collision.md) |

## Picture

| Task | Try first | All about it |
| --- | --- | --- |
| Show a picture | [`Sprite`](../engine/components.md) | [Rendering](../engine/rendering.md) |
| Animate a character | [Export from Aseprite](../engine/animation.md#export-from-aseprite) | [Animation](../engine/animation.md) |
| Move, fade or pulse something | [Tween motion](../engine/tweens.md#tween-motion) without code, or [script tweens](../engine/scripting.md#tweens) | [Tweens](../engine/tweens.md) |
| Sparks, smoke, rain | [The component](../engine/particles.md#the-component) | [Particles](../engine/particles.md) |
| Follow the hero | [Camera quick start](../engine/camera.md#quick-start) | [Camera](../engine/camera.md) |
| Give a part of a room its own camera | [Camera zones](../engine/camera.md#camera-zones) | [Camera](../engine/camera.md) |
| Close a door or change the music when the camera enters a zone | [Which zone the camera is in](../engine/camera.md#which-zone-the-camera-is-in) | [Camera](../engine/camera.md) |
| Shake the screen | [A hit reaction](../recipes/hit-reaction.md) | [Shake](../engine/camera.md#shake) |
| Flash, outline, dissolve | [Shader examples](../engine/shaders.md#examples) | [Shaders](../engine/shaders.md) |
| Light, fog, bloom | [Light maps](../engine/post-processing.md#light-maps) | [Layer groups and post-processing](../engine/post-processing.md) |

## Sound and talking

| Task | Try first | All about it |
| --- | --- | --- |
| Play a sound or music | [Audio in scripts](../engine/audio.md#in-scripts) | [Audio](../engine/audio.md) |
| A sound that comes from a place | [`SoundEmitter`](../engine/audio.md#soundemitter) | [Positional sound](../engine/audio.md#positional-sound) |
| Let someone talk | [Speaking entities](../engine/speech.md#speaking-entities) | [Speech and dialogues](../engine/speech.md) |

## Controls, menus and text

| Task | Try first | All about it |
| --- | --- | --- |
| Add an action | [Your first game, step 7](first-game.md#7-add-a-door-and-an-ending) | [Bindings files](../engine/input.md#bindings-files) |
| Gamepad, touch, several players | [Players and devices](../engine/input.md#players-and-devices) | [Input](../engine/input.md) |
| Let the player change the keys | [Rebinding and profiles](../engine/input.md#rebinding-and-profiles) | [Input](../engine/input.md) |
| Show a score or a life bar | [Your first game, step 5](first-game.md#5-show-the-count) | [Screen layers](../engine/screen-layers.md) |
| A pause menu | [A menu room and a pause overlay](../recipes/menu-and-overlay.md) | [Scenes](../engine/engine.md#scenes) |
| A window with a moving sky behind it | `ParallaxPanel` in [components](../engine/components.md#parallaxpanel) | [Components](../engine/components.md) |
| A window frame that stretches | `NineSlice` in [components](../engine/components.md) | [Components](../engine/components.md) |

## Running the game

| Task | Try first | All about it |
| --- | --- | --- |
| Change title, window, screen size | [`game.json`](../engine/game-config.md) | Go: [`Config`](../engine/engine.md#config) |
| Start in another room to test it | [Running a chosen room](../engine/script-games.md#running-a-chosen-room) | [`wpix run`](../tools.md#run) |
| Find out why it stutters | [Timing](../engine/dev-tools.md#timing) | [Development tools](../engine/dev-tools.md) |
| Test the game without a window | [Tests of a script game](../engine/script-tests.md) | Go: [`gametest`](../engine/getting-started.md#test) |
| Take a picture when the game reaches a state | [A script from outside](../engine/script-from-outside.md) | `wpix run --script` |
| Save a picture from a script or a CI job | [`wpix run --shot`](../engine/dev-tools.md#from-the-command-line) | [Screenshots](../engine/dev-tools.md#screenshots) |
| Give it to others | [Ship a game](shipping.md) | [`wpix export`](../tools.md#export) |
| Save progress | Not built. Go code can write its own files; scripts cannot store data between two runs | |

## Features that belong together

Most effects in a game are two or three features joined by a component or an event:

| You want | Combine |
| --- | --- |
| A coin that sparkles and rings when taken | A [collision](../engine/collision.md) `Enter` with `sound.Play`, `particles.Play`, `world.Despawn` in a [behavior](../engine/scripting.md#behaviors) |
| An enemy that can be hit only during some frames | [Boxes per frame](../engine/animation.md#boxes-per-frame) of an animation, read by your own check |
| A platform that carries the hero | A [tween](../engine/tweens.md#tween-motion) that moves a [kinematic body](../engine/physics.md#moving-platforms) |
| Slow motion or a short freeze on a hit | `time.SetScale` and `time.Freeze` ([time](../engine/engine.md#time)), with [unscaled](../engine/tweens.md#options) tweens for the interface |
| A dark cave with a lamp | A [layer effect](../engine/worlds.md#layers) or a [light map](../engine/post-processing.md#light-maps), and a light sprite attached with [`Parent`](../engine/hierarchy.md) |
| A talking character that stops the game | [Dialogue boxes](../engine/speech.md#dialogue-boxes) in a [scene](../engine/engine.md#scenes) |
| Different music in each area | The room hooks [`OnEnter`](../engine/script-games.md#rooms-and-speech) and `sound.PlayMusic` |

## Extending the engine

| Task | Page |
| --- | --- |
| Share code between scripts, declare components in goscript | [Script libraries](../engine/scripting.md#script-libraries) |
| Move from a script game to Go | [Go mode](../engine/script-games.md#go-mode), [`wpix eject`](../tools.md#eject) |
| Write a system in Go | [Game systems](../engine/engine.md#game-systems) |
| Declare a component in Go | [Game Objects](../god/api-game-object.md) |
| Call Go from scripts | [Exporting Go functions](../engine/scripting.md#exporting-go-functions) |
| Draw something of your own | [Writing your own extract system](../engine/rendering.md#writing-your-own) |
| Add a kind of asset | [Custom kinds](../engine/asset-kinds.md) |
| Add a room transition | [Custom transitions](../engine/rooms.md#custom-transitions) |
| Change how things collide | [Replacing the broad and narrow phase](../engine/collision.md#replacing-the-broad-and-narrow-phase) |
| Add building blocks to the editor | [Features and presets](../god/features.md) |
