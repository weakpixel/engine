# Editor drops

How the level editor turns a file dropped on the view into an object, and which layer a new object lands on.
The `drop` message itself is in [editor-protocol.md](editor-protocol.md).

## Drops

The file's suffix gives the asset kind of the field it usually goes into (`AssetKinds`, [file-kinds.md](file-kinds.md#what-a-field-takes)).
Candidates are the features with a component of their own that has an asset field of that kind (a clip fits Animation, not the Sprite it requires).
Only when no feature fits are they the registered components that are not internal and have such a field, so a game's own asset components still drop.
A `drop` whose `option` names such a component uses it, so a host may offer components itself.
Exactly one candidate creates an object; several ask the host to choose; none is an error.
A feature creates an object (id `<feature name>-<n>`) with a `Transform` and the components `god.ToggleFeature` adds, requirements included; a component creates an object with a `Transform` and that component (id `<component name>-<n>`).
The new object is written without the fields at their defaults as files hold it, with the `Transform` at the drop point and the file's key in the asset field (the component's `ID` if it is of that kind, else the first by name; a file with several parts gives one of them, such as the default clip of an `*.anim.json`).
A `*.prefab.json` (asset kind `prefab`) is not a field value: it becomes `{"id": "<prefab name>-<n>", "prefab", "components": {"Transform": <position override>}}`.
Go code names the key `editor.TransformKey`.

## Default layer

When the level has a Tiled backdrop whose map has an object layer, a new object lands between the map's tile layers as it would in Tiled: every drawn component it has (`Sprite`, `NineSlice`, `Label`, `ParticleEmitter`) gets `Layer` set to the render layer of the nearest tile or image layer below the map's topmost object layer (so `BaseLayer` and the game's `LayerFor` are respected), or the map's lowest render layer when none is below.
With several maps (a world) the map containing the drop point is used, else the first.
A prefab instance gets it too, as an override written only when it differs from the prefab's own `Layer`.
Without a backdrop map or an object layer nothing changes (`Session.DefaultLayer` reports which).

In a room of a native world the band replaces the render layer: a new object, dropped or created, gets `"layer"` set to the current band (`settings.band`), else to the document's `editor.defaultLayer` (`Session.DefaultBand`), and its drawn components keep `Layer` 0, the bottom of that band.
Its `Transform` position is room-local ([coordinates](editor-world-protocol.md#coordinates)).
With neither band the object gets no `"layer"`, and if it draws the editor warns (`world: ... draws (Sprite) but has no layer`).
The overview has no objects, so a drop or create there answers `error`.
