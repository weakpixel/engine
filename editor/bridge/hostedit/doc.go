// Package hostedit applies the world messages the level editor's game sends
// to a host to the world text the host owns.
//
// [Apply] decodes a message by its type and calls the matching function of
// worldmap/worldedit, so a host (Studio, a test) turns every message into
// text with one call instead of its own path logic. The package imports the
// standard library, worldmap/worldedit and jsonedit only.
package hostedit
