# Scripts in the level editor

How the level editor's bridge (`editor/bridge`) runs goscript and answers `scriptParams` ([editor-protocol.md](editor-protocol.md)).
Scripting itself is in [scripting.md](scripting.md).

The bridge imports `script`, so every editor build registers `Script` and `ScriptData`.
A prefab stage installs scripts and the behaviors runner itself unless `Game.Prefab` did. A world build that did not install scripts by the bridge's first tick gets a runtime from the bridge, so documents with behaviors load and `scriptParams` works; a game that runs scripts installs them in its setup.
The errors of the runtime, the game's own included, go to the host as `error` messages besides the game's `Config.OnError` (`Runtime.AlsoReport`, `Bridge.ReportScriptError`).
A script that fails does so on every tick, so the same text is sent once until Play starts again, and at most 50 different ones.
What scripts of a script game `print` goes to standard output, which is the console of the web view in a browser.
The schema comes from the game because the game compiles the script against its own components: a host reading the file itself could not tell the type of a default that is an expression.
Loading for the schema runs the script's top-level initializers outside a script call, so one that touches the world fails with an error instead of changing the document.
`assetField` on `Script.Params.<name>` checks the file against that parameter of the object's script, because `Params` itself has no fields.
