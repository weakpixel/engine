// Package scriptgame runs a game written in goscript only: a game.gs file
// whose main function describes the game, an optional game.json with its
// settings (package gameconfig), and an asset folder.
//
//	package main
//
//	func main() {
//		engine.Resolution(320, 180)
//		engine.System(engine.Simulate, "movement", "global/lib/moves", "Movement")
//		engine.StartWorld("start/start.world.json", "", "start")
//	}
//
// [Load] runs main once, before any engine exists. main only describes the
// game through the engine namespace (see the guide, script-games.md), and
// Load returns the description, a [Game]. The game's [Game.Config] then
// gives the game.Config for the engine, [Game.Setup] adds the systems the
// description names, and [Game.Start] loads its first room. A Go game can
// call the same functions and add its own systems after Setup, so the
// script-only and the Go mode share one engine.
//
// The package imports no Ebiten; the window belongs to the command
// tools/wpix-runtime.
package scriptgame
