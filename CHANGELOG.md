# Changelog

## [0.7.6](https://github.com/weakpixel/engine/compare/v0.7.5...v0.7.6) (2027-01-02)


### Features

* steady pixel art while the camera moves zoomed out, with pixelSnap in game.json ([#219](https://github.com/weakpixel/engine/issues/219)) ([5fa9573](https://github.com/weakpixel/engine/commit/5fa9573a9d75e79043fd6c30b9605fc05bcd67d2))

## [0.7.5](https://github.com/weakpixel/engine/compare/v0.7.4...v0.7.5) (2027-01-02)


### Features

* **editor:** clear, labeled camera gizmos and camera zones that are easy to move ([#217](https://github.com/weakpixel/engine/issues/217)) ([337cab8](https://github.com/weakpixel/engine/commit/337cab820b4aa3b1614968940554a3e5840ad012))
* look-ahead, dead zone, smoothing and zoom modes in camera zones ([#215](https://github.com/weakpixel/engine/issues/215)) ([06c555e](https://github.com/weakpixel/engine/commit/06c555e29d7f220fa49b19198107337bfa4131b0))
* scripts and Go code know which camera zone the camera is in ([#218](https://github.com/weakpixel/engine/issues/218)) ([1014f8d](https://github.com/weakpixel/engine/commit/1014f8dc0e876efdc34fa1ac363b0ee14c220810))

## [0.7.4](https://github.com/weakpixel/engine/compare/v0.7.3...v0.7.4) (2027-01-01)


### Features

* camera zones, a place for a static camera, and camera settings in scripts ([#214](https://github.com/weakpixel/engine/issues/214)) ([75f282b](https://github.com/weakpixel/engine/commit/75f282bbe4be7a7ed528db321a8f19c4676dadef))
* check an area for entities and solid tiles ([#210](https://github.com/weakpixel/engine/issues/210)) ([b8dd68e](https://github.com/weakpixel/engine/commit/b8dd68ed01088a14872396e7f1f4e7f816dbf021))
* gravity, impact speed and time scale in scripts ([#212](https://github.com/weakpixel/engine/issues/212)) ([d2323f1](https://github.com/weakpixel/engine/commit/d2323f13521bea6d9e53601ad42fd29a7acabb34))
* rooms remember opened chests and collected items ([#211](https://github.com/weakpixel/engine/issues/211)) ([3461da8](https://github.com/weakpixel/engine/commit/3461da83cbeda2cac8df8a18f8ac85a9f52a8011))


### Bug Fixes

* **editor:** Play right after opening a room waits for its prefabs ([#213](https://github.com/weakpixel/engine/issues/213)) ([b750142](https://github.com/weakpixel/engine/commit/b750142f7d8917fb2705fc3053d29faf8a7b2fed))
* rays between two solid tiles hit them ([#208](https://github.com/weakpixel/engine/issues/208)) ([8efc96d](https://github.com/weakpixel/engine/commit/8efc96de8e6885b1ff9103873b87fcd62d0f55c7))

## [0.7.3](https://github.com/weakpixel/engine/compare/v0.7.2...v0.7.3) (2027-01-01)


### Features

* **mcp:** open rooms, prefabs and tools of a script game ([#207](https://github.com/weakpixel/engine/issues/207)) ([9a6efbe](https://github.com/weakpixel/engine/commit/9a6efbe0d356b175a3a14eca171e85bc6b432ed2))
* run a game with a script from outside ([#205](https://github.com/weakpixel/engine/issues/205)) ([660d611](https://github.com/weakpixel/engine/commit/660d611b7fc84786a287c36c172e04ee2fa2c935))
* take pictures in the tests of a script game ([#206](https://github.com/weakpixel/engine/issues/206)) ([98e0f85](https://github.com/weakpixel/engine/commit/98e0f85e62f16c46db6610e258cd0988dce81a72))
* take screenshots of a game from the command line ([#203](https://github.com/weakpixel/engine/issues/203)) ([98ec965](https://github.com/weakpixel/engine/commit/98ec965be08c602dd6886e3af4b7b877a968a5b1))

## [0.7.2](https://github.com/weakpixel/engine/compare/v0.7.1...v0.7.2) (2027-01-01)


### Bug Fixes

* **script:** keep the memory of wpix test flat and find travelers ([#201](https://github.com/weakpixel/engine/issues/201)) ([0406b37](https://github.com/weakpixel/engine/commit/0406b3725612c424e572a7d36726964f6c1360c8))

## [0.7.1](https://github.com/weakpixel/engine/compare/v0.7.0...v0.7.1) (2027-01-01)


### Features

* **script:** write tests of a script game in goscript ([#199](https://github.com/weakpixel/engine/issues/199)) ([f03c11d](https://github.com/weakpixel/engine/commit/f03c11d31d0b23f076f9ca189e38c97ef3cdd451))
* **wpix:** run the tests of a script game with wpix test ([#200](https://github.com/weakpixel/engine/issues/200)) ([6d5efcb](https://github.com/weakpixel/engine/commit/6d5efcb32445ea6a8dabc6ca3e8b70ee54a1b405))


### Bug Fixes

* **editor:** make edits in big rooms faster ([#197](https://github.com/weakpixel/engine/issues/197)) ([b5ea273](https://github.com/weakpixel/engine/commit/b5ea273479bdf10120e9df16bfb9f521c2c8131a))

## [0.7.0](https://github.com/weakpixel/engine/compare/v0.6.0...v0.7.0) (2026-12-31)


### ⚠ BREAKING CHANGES

* say what a collider is with Category and ReactsTo names ([#194](https://github.com/weakpixel/engine/issues/194))

### Features

* give a tile its own collision category ([#196](https://github.com/weakpixel/engine/issues/196)) ([7cf9cc0](https://github.com/weakpixel/engine/commit/7cf9cc0a6e5f7c362b8a82033925512719b03ca5))
* say what a collider is with Category and ReactsTo names ([#194](https://github.com/weakpixel/engine/issues/194)) ([b66ca5c](https://github.com/weakpixel/engine/commit/b66ca5c925bbd2c917b85320674e2b581a492111))

## [0.6.0](https://github.com/weakpixel/engine/compare/v0.5.2...v0.6.0) (2026-12-31)


### ⚠ BREAKING CHANGES

* **goscript:** name the Rect type and add Vec2 and Rect methods ([#191](https://github.com/weakpixel/engine/issues/191))

### Features

* **editor:** copy rooms, and create objects at the mouse ([#192](https://github.com/weakpixel/engine/issues/192)) ([96e6934](https://github.com/weakpixel/engine/commit/96e69344e3adb54a58f4d61bd820ad1357d67ee0))
* **editor:** copy, paste and duplicate objects ([#190](https://github.com/weakpixel/engine/issues/190)) ([fa15d64](https://github.com/weakpixel/engine/commit/fa15d64843a7d5b3bf524f1f210f2f674fc5ff2d))
* **editor:** select and move several rooms in the world overview ([#189](https://github.com/weakpixel/engine/issues/189)) ([12eed96](https://github.com/weakpixel/engine/commit/12eed96f7d818defb526c6388601c5852b8f346a))
* **editor:** show each room's name and size in the world overview ([#188](https://github.com/weakpixel/engine/issues/188)) ([f6de3f0](https://github.com/weakpixel/engine/commit/f6de3f082fb536dc24ada18ad93c87da1ce4ebf1))
* **goscript:** name the Rect type and add Vec2 and Rect methods ([#191](https://github.com/weakpixel/engine/issues/191)) ([1d8f7df](https://github.com/weakpixel/engine/commit/1d8f7dfb962682567aca1080588114907b345edf))


### Bug Fixes

* **editor:** play a room at the game's resolution ([#186](https://github.com/weakpixel/engine/issues/186)) ([bb5ded0](https://github.com/weakpixel/engine/commit/bb5ded0b0bb24c8dc5c2f6845a47922bc2ade8f5))
* **goscript:** compare Vec2 values correctly with == ([#193](https://github.com/weakpixel/engine/issues/193)) ([bbe83e0](https://github.com/weakpixel/engine/commit/bbe83e0b9dd210726599ea03ee40344659fa4476))

## [0.5.2](https://github.com/weakpixel/engine/compare/v0.5.1...v0.5.2) (2026-12-31)


### Features

* **script:** declare game-wide resources in script libraries ([#184](https://github.com/weakpixel/engine/issues/184)) ([54c3927](https://github.com/weakpixel/engine/commit/54c3927813afe2419a463fc0b7f8bf4ad55eb70c))

## [0.5.1](https://github.com/weakpixel/engine/compare/v0.5.0...v0.5.1) (2026-12-30)


### Features

* **script:** move an entity without interpolation with Transform.Teleport ([#181](https://github.com/weakpixel/engine/issues/181)) ([13dec3f](https://github.com/weakpixel/engine/commit/13dec3f693879567bc85d48bfd6f145be707bad1))


### Bug Fixes

* draw still objects at exactly their position between ticks ([#183](https://github.com/weakpixel/engine/issues/183)) ([2820cd4](https://github.com/weakpixel/engine/commit/2820cd44cb12481838afe9a6401b597fb2b79eae))

## [0.5.0](https://github.com/weakpixel/engine/compare/v0.4.2...v0.5.0) (2026-12-30)


### ⚠ BREAKING CHANGES

* define screen layers in the world ([#180](https://github.com/weakpixel/engine/issues/180))
* let a script build what is in a world ([#179](https://github.com/weakpixel/engine/issues/179))
* **game:** change post effects while the game runs ([#175](https://github.com/weakpixel/engine/issues/175))

### Features

* define screen layers in the world ([#180](https://github.com/weakpixel/engine/issues/180)) ([dfd01f0](https://github.com/weakpixel/engine/commit/dfd01f0cce8a888b9e14605bff64720c59881225))
* **game:** change post effects while the game runs ([#175](https://github.com/weakpixel/engine/issues/175)) ([3007641](https://github.com/weakpixel/engine/commit/3007641bb447df5594c7e1f1d02d12bfd204123f))
* let a script build what is in a world ([#179](https://github.com/weakpixel/engine/issues/179)) ([e09cbd7](https://github.com/weakpixel/engine/commit/e09cbd72f521f1cc7a34107893e96fe9a3e6c72d))


### Bug Fixes

* keep room objects that are fixed to the screen in place in every room ([#178](https://github.com/weakpixel/engine/issues/178)) ([130e73a](https://github.com/weakpixel/engine/commit/130e73a04c52dedd0f4c5caed20a62394399c6af))

## [0.4.2](https://github.com/weakpixel/engine/compare/v0.4.1...v0.4.2) (2026-12-29)


### Bug Fixes

* **editor:** repair the regressions of the world change classification ([#172](https://github.com/weakpixel/engine/issues/172)) ([0c31471](https://github.com/weakpixel/engine/commit/0c314710fef05b83c61ba928a942864bd4b4c915))

## [0.4.1](https://github.com/weakpixel/engine/compare/v0.4.0...v0.4.1) (2026-12-29)


### Features

* **engine:** add shared semantic asset change classification ([#168](https://github.com/weakpixel/engine/issues/168)) ([f2c086c](https://github.com/weakpixel/engine/commit/f2c086c7fd3c7f36b4db8d8f1090ec54da7a1219))


### Bug Fixes

* **release:** restore the download address of the releases ([#170](https://github.com/weakpixel/engine/issues/170)) ([c033990](https://github.com/weakpixel/engine/commit/c0339903ab3c090db50f50a18a8174c03911e82e))
* repair CI after the package move ([#169](https://github.com/weakpixel/engine/issues/169)) ([162c621](https://github.com/weakpixel/engine/commit/162c6212ae6493a827989f448a08bff500fe0525))

## [0.4.0](https://github.com/weakpixel/engine/compare/v0.3.0...v0.4.0) (2026-12-28)


### ⚠ BREAKING CHANGES

* reorganize public engine package tree
* reorganize public engine package tree ([#166](https://github.com/weakpixel/engine/issues/166))
* **tilemap:** tile layers draw in chunks by default ([#137](https://github.com/weakpixel/engine/issues/137))
* native worlds are the only level format ([#113](https://github.com/weakpixel/engine/issues/113))

### Features

* Add camera functionality to world and room management ([#98](https://github.com/weakpixel/engine/issues/98)) ([187de01](https://github.com/weakpixel/engine/commit/187de014dd8cf1a59ea422a10db9bbdd03df3c67))
* add collider circle support in editor ([f265671](https://github.com/weakpixel/engine/commit/f2656710723abcb68515fa041eb4a657889623d9))
* add collider resize handles and open enum schemas ([f71c91d](https://github.com/weakpixel/engine/commit/f71c91d4d3969f3c68abdc31ac5fa6c77a4ea474))
* add missing fields to the camera settings ([1f34a00](https://github.com/weakpixel/engine/commit/1f34a009eaa520848f4e680c14567f039f66e84a))
* audio preview ([47c233d](https://github.com/weakpixel/engine/commit/47c233d170fe2631abc58605ee0965e473837f00))
* Define actions in keybinding json ([#100](https://github.com/weakpixel/engine/issues/100)) ([fbf746e](https://github.com/weakpixel/engine/commit/fbf746ea6c77fd8f000096c9392617a57e4ad8a0))
* **editor/bridge:** capabilities in the level editor's ready ([#79](https://github.com/weakpixel/engine/issues/79)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **editor:** capabilities for the map and world previews, fx presets, restart, save as and document.open ([#77](https://github.com/weakpixel/engine/issues/77)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **editor:** click through overlapping objects, current layer first ([#154](https://github.com/weakpixel/engine/issues/154)) ([8c51d7c](https://github.com/weakpixel/engine/commit/8c51d7c129558475c689f6b0e3cc6444ae8570e0))
* **editor:** edit tileset settings with a live preview ([#161](https://github.com/weakpixel/engine/issues/161)) ([ab368ec](https://github.com/weakpixel/engine/commit/ab368ecfe3b0619b4a611bd67c860909f6b20db3))
* **editor:** implement prefab cycle detection and validation in the editor ([e594710](https://github.com/weakpixel/engine/commit/e5947102e15426b22676f58e0f75643de0258281))
* **editor:** keep rooms from overlapping in the overview ([#117](https://github.com/weakpixel/engine/issues/117)) ([9a1a624](https://github.com/weakpixel/engine/commit/9a1a624a8ccc514f0356237dc2b1e0c842021211))
* **editor:** objects message carries layer, parent and components ([536f42a](https://github.com/weakpixel/engine/commit/536f42aa88b216e40b5a893eb3a1857a06c6f735))
* **editor:** paint tiles with stamps, fills, shapes and lines ([#162](https://github.com/weakpixel/engine/issues/162)) ([bcaa807](https://github.com/weakpixel/engine/commit/bcaa8070a5ddb37ae9c56c114f245494de6525a6))
* **editor:** Play walks from the open room into the next one ([#120](https://github.com/weakpixel/engine/issues/120)) ([79ae2a4](https://github.com/weakpixel/engine/commit/79ae2a42a63614236750342f0d75327cd64de860))
* **editor:** select, copy and move tiles ([#164](https://github.com/weakpixel/engine/issues/164)) ([afcf228](https://github.com/weakpixel/engine/commit/afcf2285046d49ef6d40195872d6e91af088f7a2))
* **editor:** semantic tool controls with set, invoke and capabilities ([#76](https://github.com/weakpixel/engine/issues/76)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **editor:** turn layer effects off in edit mode ([#155](https://github.com/weakpixel/engine/issues/155)) ([f8456ff](https://github.com/weakpixel/engine/commit/f8456ff831e1a5608a79e4730d93677fc09f0ac5))
* **gfx:** a parallax panel draws through a shader ([#149](https://github.com/weakpixel/engine/issues/149)) ([0dde974](https://github.com/weakpixel/engine/commit/0dde97410de43fde0d2c6b5d30e23c2d594df9e5))
* glow of a layer, and post effects in game.json ([#153](https://github.com/weakpixel/engine/issues/153)) ([dc3afe8](https://github.com/weakpixel/engine/commit/dc3afe8cc278eeb1bc88ab98b4ba5d306454acf3))
* **goscript:** collections and fuller goscript API documentation ([#74](https://github.com/weakpixel/engine/issues/74)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **goscript:** dot access for dicts and maybe chains ([#83](https://github.com/weakpixel/engine/issues/83)) ([2004a7d](https://github.com/weakpixel/engine/commit/2004a7d1f465b89d59f49aa1d4d4fadaa34d5608))
* **goscript:** gradual static typing ([#82](https://github.com/weakpixel/engine/issues/82)) ([015c3b6](https://github.com/weakpixel/engine/commit/015c3b6849510e0899fa5088c242bb7eb4e3da94))
* helper package for external editors to read atlas file types ([b8c2488](https://github.com/weakpixel/engine/commit/b8c2488e60a713ccb1a130e38189a7faa176f315))
* Implement Snap Mode Functionality in Editor ([cb44d1f](https://github.com/weakpixel/engine/commit/cb44d1fc48a8f133cfd087a4640e6e144122871d))
* improve room navigation in world editor ([7706cc8](https://github.com/weakpixel/engine/commit/7706cc815f1877af410257fcc2368a37457a808e))
* Improve world editor ([53f60fd](https://github.com/weakpixel/engine/commit/53f60fdd573d1e46480c02b1426f07481c1f74d9))
* Improve world editor ([#96](https://github.com/weakpixel/engine/issues/96)) ([53f60fd](https://github.com/weakpixel/engine/commit/53f60fdd573d1e46480c02b1426f07481c1f74d9))
* keep tiles on the tile grid, and check a layer's tilesets ([#148](https://github.com/weakpixel/engine/issues/148)) ([1d0f185](https://github.com/weakpixel/engine/commit/1d0f185792e2a561e66fd6b37f9b02b949fd25b8))
* **library:** open editor pages without listing whole packages ([#104](https://github.com/weakpixel/engine/issues/104)) ([a56dfd4](https://github.com/weakpixel/engine/commit/a56dfd40046726647e05cf131df383ccc846c0f1))
* mcp for tools ([f7ccb7b](https://github.com/weakpixel/engine/commit/f7ccb7baa370c7fbc928e397bf4dd3a1bb0d9a73))
* **mcp:** list_live_objects returns part, layer, parent and components, with filters ([b21e9ab](https://github.com/weakpixel/engine/commit/b21e9ab791e2dac9661f3e39cb465a974720d599))
* named screen layers above every world ([#127](https://github.com/weakpixel/engine/issues/127)) ([36abb51](https://github.com/weakpixel/engine/commit/36abb515717ee43e1f78eda95950bc9dcda1cb8e))
* names for collision layers in game.json, and duplicating a world layer ([#134](https://github.com/weakpixel/engine/issues/134)) ([5b46eaf](https://github.com/weakpixel/engine/commit/5b46eafd862806740ae73457a9774e9f988bf0cc))
* native worlds are the only level format ([#113](https://github.com/weakpixel/engine/issues/113)) ([17ad0e8](https://github.com/weakpixel/engine/commit/17ad0e8d1607394c19028eb84fd54a6060aaa9f2))
* one table of supported file kinds ([#107](https://github.com/weakpixel/engine/issues/107)) ([649fa36](https://github.com/weakpixel/engine/commit/649fa36da57f79d4bdcb4eed37d3cd587cbd988f))
* parallax panel with up to four images, and scrolling image layers ([#144](https://github.com/weakpixel/engine/issues/144)) ([b307f56](https://github.com/weakpixel/engine/commit/b307f5695aec19af92842a2361634df1cb15a270))
* Particles, allow to overwrite all emitters ([8de36b7](https://github.com/weakpixel/engine/commit/8de36b77abff69bd6d505ff1f1b264fbb018ef43))
* read shader param hints from other modules ([#129](https://github.com/weakpixel/engine/issues/129)) ([30af934](https://github.com/weakpixel/engine/commit/30af934a3df8f1e812c96e158f4e1832879ae7df))
* **release:** editor files in releases and game.gs in the browser editor ([#78](https://github.com/weakpixel/engine/issues/78)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* Resizing of Panels/NineSlices in Editor ([bcb74da](https://github.com/weakpixel/engine/commit/bcb74da91e7a9354db6076dd393ca3ccc0277ad5))
* room transitions in game.json, with their own times ([#132](https://github.com/weakpixel/engine/issues/132)) ([76941c6](https://github.com/weakpixel/engine/commit/76941c64df558a1d25d2af48b37c5c509d7d39f9))
* **room:** a room overrides the values of a layer effect ([#130](https://github.com/weakpixel/engine/issues/130)) ([2904301](https://github.com/weakpixel/engine/commit/2904301b859890f7fe9d9affb693b48634d974f1))
* **room:** a room sets its own effect of a layer ([#138](https://github.com/weakpixel/engine/issues/138)) ([6975327](https://github.com/weakpixel/engine/commit/6975327208ba7c1e7f269e1459fa35887203948b))
* **room:** change a layer's effect while the game runs ([#125](https://github.com/weakpixel/engine/issues/125)) ([451a973](https://github.com/weakpixel/engine/commit/451a9735d46e7b5aa71cd18237ea1c645f77cf1d))
* **room:** RoomLeave on unload, one-way tile layers and eased layer effects ([#151](https://github.com/weakpixel/engine/issues/151)) ([693ced5](https://github.com/weakpixel/engine/commit/693ced5e86d48a17a4b5c8bf8f87094ca2092487))
* **room:** scroll between rooms with open borders ([#119](https://github.com/weakpixel/engine/issues/119)) ([ea01863](https://github.com/weakpixel/engine/commit/ea01863ce4b9f4a86aff9bf2196d8a92f54dbb36))
* **room:** shader transitions see the old room; engine.Transition in game.gs ([68e0eed](https://github.com/weakpixel/engine/commit/68e0eed8a2e5a09c438f20481248196f70ef4430))
* **room:** slide from screen to screen across borders ([#121](https://github.com/weakpixel/engine/issues/121)) ([6db23bb](https://github.com/weakpixel/engine/commit/6db23bbfd184facdc27f40846a14ca4aa991554a))
* **script:** catalog of every name the script API registers ([#112](https://github.com/weakpixel/engine/issues/112)) ([af33164](https://github.com/weakpixel/engine/commit/af33164c6c72357ba0c8cec2490b41c5e9cb7bfa))
* **script:** completion metadata for built-ins and the ebiten namespace ([#110](https://github.com/weakpixel/engine/issues/110)) ([c3636ad](https://github.com/weakpixel/engine/commit/c3636ad7e2f0eaadef287a2af20c7eeb33b4a78b))
* **script:** Ebiten window, cursor and raw input calls for scripts ([#87](https://github.com/weakpixel/engine/issues/87)) ([2b0bf27](https://github.com/weakpixel/engine/commit/2b0bf27b4bb8f6903ba3cb049d15504f26dc5b21))
* **script:** game.json and running a chosen world ([#124](https://github.com/weakpixel/engine/issues/124)) ([1fd5a5d](https://github.com/weakpixel/engine/commit/1fd5a5dc57cfd10e09f67195051d96f021187ca8))
* **scriptgame:** engine setup calls in game.gs ([#85](https://github.com/weakpixel/engine/issues/85)) ([877c095](https://github.com/weakpixel/engine/commit/877c0951821f3b7632a98c8faec7b41d14aac687))
* **script:** room.Layer finds a world layer by name ([#136](https://github.com/weakpixel/engine/issues/136)) ([faf0d23](https://github.com/weakpixel/engine/commit/faf0d23820644a8f6f82dbaf419a6799118ae24c))
* sniff file format for .json and .xml files ([768ae6b](https://github.com/weakpixel/engine/commit/768ae6b7b3a7535905cf9a9ab59eaecd8396e46e))
* support .tsx tiles format ([865c990](https://github.com/weakpixel/engine/commit/865c9902feebd56efe45d15230e0639ed1bc3a21))
* support for Starling/ShoeBox TextureAtlas ([507bfc2](https://github.com/weakpixel/engine/commit/507bfc2ce7f3f4575bcffa0c16e309cb02b17715))
* **tilemap:** tile layers draw in chunks by default ([#137](https://github.com/weakpixel/engine/issues/137)) ([f5f80f9](https://github.com/weakpixel/engine/commit/f5f80f95888fa78145b9170911eafe7593dd2a83))
* Weakpixel World format ([#90](https://github.com/weakpixel/engine/issues/90)) ([2d80e20](https://github.com/weakpixel/engine/commit/2d80e20b7f5db33ea4374adb8d9ec731c025f08d))
* **worldmap:** layers are defined once on the world ([#94](https://github.com/weakpixel/engine/issues/94)) ([ecefa42](https://github.com/weakpixel/engine/commit/ecefa4223e53f5479df56b04837fca6ccce702ca))
* **worldmap:** one effect over several layers ([#152](https://github.com/weakpixel/engine/issues/152)) ([55b71ba](https://github.com/weakpixel/engine/commit/55b71ba78c9710c241280a2ae5a997847d4bd5e7))
* **worldmap:** room, map layer and tileset edits for hosts ([#92](https://github.com/weakpixel/engine/issues/92)) ([9d04526](https://github.com/weakpixel/engine/commit/9d04526143bf2a302d52b4f179ab501eddddb29a))


### Bug Fixes

* add room selection to editor protocol ([b8cb718](https://github.com/weakpixel/engine/commit/b8cb718e2f95600341de514bca7470a06933812f))
* allow to load worlds with missing tilesets ([59dcf8f](https://github.com/weakpixel/engine/commit/59dcf8fef1a58ac93eca6fa9e2745c573566ba99))
* asset loading performance improvements ([6ea7902](https://github.com/weakpixel/engine/commit/6ea7902be71f4eca831b71b646a393b38378dbfa))
* attach objects created in a prefab stage to the root ([#53](https://github.com/weakpixel/engine/issues/53)) ([83f5a5a](https://github.com/weakpixel/engine/commit/83f5a5ab6d5dd1fe2a4edc505145abc69f120858))
* cleanup and claude skills for mcp ([cb70731](https://github.com/weakpixel/engine/commit/cb7073128fd200fc05b0148c64555a28c78099de))
* **editor:** answer with an error when a world opens without a loaded game ([#115](https://github.com/weakpixel/engine/issues/115)) ([c710c21](https://github.com/weakpixel/engine/commit/c710c2174871694609ce0e312bb31618b0427d96))
* **editor:** implement parent link validation for documents ([eaf9164](https://github.com/weakpixel/engine/commit/eaf9164f16cad0b41360caf6c6937233a5359ff8))
* **editor:** implement root handling for prefab stages and update related documentation ([0da99b2](https://github.com/weakpixel/engine/commit/0da99b279de78cbc49bd9fd9651db223c77f57f2))
* **editor:** keep the grid of a world visible at every zoom ([#146](https://github.com/weakpixel/engine/issues/146)) ([e1c0564](https://github.com/weakpixel/engine/commit/e1c05647cdad62439b80f0b5abc4681f5654656a))
* **editor:** keep the world view still while an edit applies ([#116](https://github.com/weakpixel/engine/issues/116)) ([15c946d](https://github.com/weakpixel/engine/commit/15c946d6cacc6834e277b96bbf4bd2f9a34c3500))
* **editor:** Play brings the hero into a room that does not place it ([#160](https://github.com/weakpixel/engine/issues/160)) ([c8c3c50](https://github.com/weakpixel/engine/commit/c8c3c5074e0192ae55c682837cf95fe246869abc))
* **editor:** resizing a panel in a room keeps its Layer ([#147](https://github.com/weakpixel/engine/issues/147)) ([336180c](https://github.com/weakpixel/engine/commit/336180c801842455a51ba061f50409192341a9c0))
* **editor:** script errors reach the host, and print reaches the console ([#158](https://github.com/weakpixel/engine/issues/158)) ([132cac3](https://github.com/weakpixel/engine/commit/132cac3a6173524d279e45b5dab2f0f1375bf26b))
* **editor:** Stop closes the scenes the game opened during Play ([#157](https://github.com/weakpixel/engine/issues/157)) ([7bebdc2](https://github.com/weakpixel/engine/commit/7bebdc28bafb1c437a83c70ed6696c24cc17e56d))
* on demand loading of assets to be able to work with big projects ([be215d0](https://github.com/weakpixel/engine/commit/be215d0c4a792ba2575de69d92527b5eb2e030df))
* prefab editor links every engine component package ([#50](https://github.com/weakpixel/engine/issues/50)) ([3fc5f39](https://github.com/weakpixel/engine/commit/3fc5f39b42954f561bc0dace79f50e99364969cf))
* read ungrouped GOD files as data only in the prefab stage ([#58](https://github.com/weakpixel/engine/issues/58)) ([8337a9e](https://github.com/weakpixel/engine/commit/8337a9e4b79c7f5dd316925795b3513133ad9ba3))
* **render:** a glow draws until its edge leaves the screen ([#133](https://github.com/weakpixel/engine/issues/133)) ([aaea6d3](https://github.com/weakpixel/engine/commit/aaea6d3491a30583e16ff62eb6922b5e141499a1))
* **render:** a world layer's shader also runs while the layer is empty ([#139](https://github.com/weakpixel/engine/issues/139)) ([c1b060d](https://github.com/weakpixel/engine/commit/c1b060dd8dfa74e064b8fab25b89fcf8d514f790))
* **room:** a transition's new room takes the camera at the swap ([7d0de90](https://github.com/weakpixel/engine/commit/7d0de9092dfca12bf0d59ccbdd46c00783882570))
* **room:** layers follow a reload and change worlds at the swap ([#128](https://github.com/weakpixel/engine/issues/128)) ([14d7958](https://github.com/weakpixel/engine/commit/14d79583c29b613cb66e904dcc2b8ca040f6fe97))
* **room:** shader transitions keep the game's post passes ([#122](https://github.com/weakpixel/engine/issues/122)) ([0758b9d](https://github.com/weakpixel/engine/commit/0758b9d7a3e3132699243414b0ec20c2b22f4369))
* send only the thumbnails the emitter rows use ([#55](https://github.com/weakpixel/engine/issues/55)) ([eb395a8](https://github.com/weakpixel/engine/commit/eb395a8737d5e9ed70b620db122da0cff26db52f))
* skip bindings files in the library without actions ([#52](https://github.com/weakpixel/engine/issues/52)) ([6177f4c](https://github.com/weakpixel/engine/commit/6177f4cf6b9bac860019836833c87e0c226868e8))
* the prefab stage fills the window without letterbox bars ([#29](https://github.com/weakpixel/engine/issues/29)) ([4119771](https://github.com/weakpixel/engine/commit/41197713f928a2678ab4dccf05d1b0901e7bd393))
* world camera settings are not always applied ([4a0dae4](https://github.com/weakpixel/engine/commit/4a0dae44f5a559062bfc44b12ffdd980ec1b6c4b))
* zoom to fit when prefab is opened ([5064304](https://github.com/weakpixel/engine/commit/50643049ef9c55ffaa4ac46ae4957403dfc9eb60))


### Performance

* bump Weakpixel ECS for faster view iteration ([#142](https://github.com/weakpixel/engine/issues/142)) ([02564ad](https://github.com/weakpixel/engine/commit/02564ad530beb91eb3d3a666dae61402ca85887f))


### Refactoring

* reorganize public engine package tree ([aeef509](https://github.com/weakpixel/engine/commit/aeef509cfe713ec1812c5ce304f0f28b89913dfb))
* reorganize public engine package tree ([#166](https://github.com/weakpixel/engine/issues/166)) ([aeef509](https://github.com/weakpixel/engine/commit/aeef509cfe713ec1812c5ce304f0f28b89913dfb))

## [0.3.0](https://github.com/weakpixel/engine/compare/v0.2.6...v0.3.0) (2026-12-28)


### ⚠ BREAKING CHANGES

* reorganize public engine package tree
* reorganize public engine package tree ([#166](https://github.com/weakpixel/engine/issues/166))

### Features

* add collider circle support in editor ([f265671](https://github.com/weakpixel/engine/commit/f2656710723abcb68515fa041eb4a657889623d9))
* add collider resize handles and open enum schemas ([f71c91d](https://github.com/weakpixel/engine/commit/f71c91d4d3969f3c68abdc31ac5fa6c77a4ea474))


### Refactoring

* reorganize public engine package tree ([aeef509](https://github.com/weakpixel/engine/commit/aeef509cfe713ec1812c5ce304f0f28b89913dfb))
* reorganize public engine package tree ([#166](https://github.com/weakpixel/engine/issues/166)) ([aeef509](https://github.com/weakpixel/engine/commit/aeef509cfe713ec1812c5ce304f0f28b89913dfb))

## [0.2.6](https://github.com/weakpixel/engine/compare/v0.2.5...v0.2.6) (2026-12-27)


### Features

* **editor:** paint tiles with stamps, fills, shapes and lines ([#162](https://github.com/weakpixel/engine/issues/162)) ([bcaa807](https://github.com/weakpixel/engine/commit/bcaa8070a5ddb37ae9c56c114f245494de6525a6))
* **editor:** select, copy and move tiles ([#164](https://github.com/weakpixel/engine/issues/164)) ([afcf228](https://github.com/weakpixel/engine/commit/afcf2285046d49ef6d40195872d6e91af088f7a2))

## [0.2.5](https://github.com/weakpixel/engine/compare/v0.2.4...v0.2.5) (2026-12-26)


### Features

* **editor:** edit tileset settings with a live preview ([#161](https://github.com/weakpixel/engine/issues/161)) ([ab368ec](https://github.com/weakpixel/engine/commit/ab368ecfe3b0619b4a611bd67c860909f6b20db3))


### Bug Fixes

* **editor:** Play brings the hero into a room that does not place it ([#160](https://github.com/weakpixel/engine/issues/160)) ([c8c3c50](https://github.com/weakpixel/engine/commit/c8c3c5074e0192ae55c682837cf95fe246869abc))
* **editor:** script errors reach the host, and print reaches the console ([#158](https://github.com/weakpixel/engine/issues/158)) ([132cac3](https://github.com/weakpixel/engine/commit/132cac3a6173524d279e45b5dab2f0f1375bf26b))

## [0.2.4](https://github.com/weakpixel/engine/compare/v0.2.3...v0.2.4) (2026-12-26)


### Features

* **editor:** click through overlapping objects, current layer first ([#154](https://github.com/weakpixel/engine/issues/154)) ([8c51d7c](https://github.com/weakpixel/engine/commit/8c51d7c129558475c689f6b0e3cc6444ae8570e0))
* **editor:** turn layer effects off in edit mode ([#155](https://github.com/weakpixel/engine/issues/155)) ([f8456ff](https://github.com/weakpixel/engine/commit/f8456ff831e1a5608a79e4730d93677fc09f0ac5))


### Bug Fixes

* **editor:** Stop closes the scenes the game opened during Play ([#157](https://github.com/weakpixel/engine/issues/157)) ([7bebdc2](https://github.com/weakpixel/engine/commit/7bebdc28bafb1c437a83c70ed6696c24cc17e56d))

## [0.2.3](https://github.com/weakpixel/engine/compare/v0.2.2...v0.2.3) (2026-12-26)


### Features

* **gfx:** a parallax panel draws through a shader ([#149](https://github.com/weakpixel/engine/issues/149)) ([0dde974](https://github.com/weakpixel/engine/commit/0dde97410de43fde0d2c6b5d30e23c2d594df9e5))
* glow of a layer, and post effects in game.json ([#153](https://github.com/weakpixel/engine/issues/153)) ([dc3afe8](https://github.com/weakpixel/engine/commit/dc3afe8cc278eeb1bc88ab98b4ba5d306454acf3))
* keep tiles on the tile grid, and check a layer's tilesets ([#148](https://github.com/weakpixel/engine/issues/148)) ([1d0f185](https://github.com/weakpixel/engine/commit/1d0f185792e2a561e66fd6b37f9b02b949fd25b8))
* **room:** RoomLeave on unload, one-way tile layers and eased layer effects ([#151](https://github.com/weakpixel/engine/issues/151)) ([693ced5](https://github.com/weakpixel/engine/commit/693ced5e86d48a17a4b5c8bf8f87094ca2092487))
* **worldmap:** one effect over several layers ([#152](https://github.com/weakpixel/engine/issues/152)) ([55b71ba](https://github.com/weakpixel/engine/commit/55b71ba78c9710c241280a2ae5a997847d4bd5e7))

## [0.2.2](https://github.com/weakpixel/engine/compare/v0.2.1...v0.2.2) (2026-12-26)


### Features

* parallax panel with up to four images, and scrolling image layers ([#144](https://github.com/weakpixel/engine/issues/144)) ([b307f56](https://github.com/weakpixel/engine/commit/b307f5695aec19af92842a2361634df1cb15a270))


### Bug Fixes

* **editor:** keep the grid of a world visible at every zoom ([#146](https://github.com/weakpixel/engine/issues/146)) ([e1c0564](https://github.com/weakpixel/engine/commit/e1c05647cdad62439b80f0b5abc4681f5654656a))
* **editor:** resizing a panel in a room keeps its Layer ([#147](https://github.com/weakpixel/engine/issues/147)) ([336180c](https://github.com/weakpixel/engine/commit/336180c801842455a51ba061f50409192341a9c0))

## [0.2.1](https://github.com/weakpixel/engine/compare/v0.2.0...v0.2.1) (2026-12-26)


### Features

* **editor:** objects message carries layer, parent and components ([536f42a](https://github.com/weakpixel/engine/commit/536f42aa88b216e40b5a893eb3a1857a06c6f735))
* mcp for tools ([f7ccb7b](https://github.com/weakpixel/engine/commit/f7ccb7baa370c7fbc928e397bf4dd3a1bb0d9a73))
* **mcp:** list_live_objects returns part, layer, parent and components, with filters ([b21e9ab](https://github.com/weakpixel/engine/commit/b21e9ab791e2dac9661f3e39cb465a974720d599))


### Bug Fixes

* add room selection to editor protocol ([b8cb718](https://github.com/weakpixel/engine/commit/b8cb718e2f95600341de514bca7470a06933812f))
* cleanup and claude skills for mcp ([cb70731](https://github.com/weakpixel/engine/commit/cb7073128fd200fc05b0148c64555a28c78099de))


### Performance

* bump Weakpixel ECS for faster view iteration ([#142](https://github.com/weakpixel/engine/issues/142)) ([02564ad](https://github.com/weakpixel/engine/commit/02564ad530beb91eb3d3a666dae61402ca85887f))

## [0.2.0](https://github.com/weakpixel/engine/compare/v0.1.4...v0.2.0) (2026-12-25)


### ⚠ BREAKING CHANGES

* **tilemap:** tile layers draw in chunks by default ([#137](https://github.com/weakpixel/engine/issues/137))

### Features

* names for collision layers in game.json, and duplicating a world layer ([#134](https://github.com/weakpixel/engine/issues/134)) ([5b46eaf](https://github.com/weakpixel/engine/commit/5b46eafd862806740ae73457a9774e9f988bf0cc))
* **room:** a room sets its own effect of a layer ([#138](https://github.com/weakpixel/engine/issues/138)) ([6975327](https://github.com/weakpixel/engine/commit/6975327208ba7c1e7f269e1459fa35887203948b))
* **script:** room.Layer finds a world layer by name ([#136](https://github.com/weakpixel/engine/issues/136)) ([faf0d23](https://github.com/weakpixel/engine/commit/faf0d23820644a8f6f82dbaf419a6799118ae24c))
* **tilemap:** tile layers draw in chunks by default ([#137](https://github.com/weakpixel/engine/issues/137)) ([f5f80f9](https://github.com/weakpixel/engine/commit/f5f80f95888fa78145b9170911eafe7593dd2a83))


### Bug Fixes

* **render:** a world layer's shader also runs while the layer is empty ([#139](https://github.com/weakpixel/engine/issues/139)) ([c1b060d](https://github.com/weakpixel/engine/commit/c1b060dd8dfa74e064b8fab25b89fcf8d514f790))

## [0.1.4](https://github.com/weakpixel/engine/compare/v0.1.3...v0.1.4) (2026-12-25)


### Features

* read shader param hints from other modules ([#129](https://github.com/weakpixel/engine/issues/129)) ([30af934](https://github.com/weakpixel/engine/commit/30af934a3df8f1e812c96e158f4e1832879ae7df))
* room transitions in game.json, with their own times ([#132](https://github.com/weakpixel/engine/issues/132)) ([76941c6](https://github.com/weakpixel/engine/commit/76941c64df558a1d25d2af48b37c5c509d7d39f9))
* **room:** a room overrides the values of a layer effect ([#130](https://github.com/weakpixel/engine/issues/130)) ([2904301](https://github.com/weakpixel/engine/commit/2904301b859890f7fe9d9affb693b48634d974f1))


### Bug Fixes

* **render:** a glow draws until its edge leaves the screen ([#133](https://github.com/weakpixel/engine/issues/133)) ([aaea6d3](https://github.com/weakpixel/engine/commit/aaea6d3491a30583e16ff62eb6922b5e141499a1))
* **room:** layers follow a reload and change worlds at the swap ([#128](https://github.com/weakpixel/engine/issues/128)) ([14d7958](https://github.com/weakpixel/engine/commit/14d79583c29b613cb66e904dcc2b8ca040f6fe97))

## [0.1.3](https://github.com/weakpixel/engine/compare/v0.1.2...v0.1.3) (2026-12-25)


### Features

* named screen layers above every world ([#127](https://github.com/weakpixel/engine/issues/127)) ([36abb51](https://github.com/weakpixel/engine/commit/36abb515717ee43e1f78eda95950bc9dcda1cb8e))
* **room:** change a layer's effect while the game runs ([#125](https://github.com/weakpixel/engine/issues/125)) ([451a973](https://github.com/weakpixel/engine/commit/451a9735d46e7b5aa71cd18237ea1c645f77cf1d))


### Bug Fixes

* **room:** a transition's new room takes the camera at the swap ([7d0de90](https://github.com/weakpixel/engine/commit/7d0de9092dfca12bf0d59ccbdd46c00783882570))

## [0.1.2](https://github.com/weakpixel/engine/compare/v0.1.1...v0.1.2) (2026-12-25)


### Features

* **script:** game.json and running a chosen world ([#124](https://github.com/weakpixel/engine/issues/124)) ([1fd5a5d](https://github.com/weakpixel/engine/commit/1fd5a5dc57cfd10e09f67195051d96f021187ca8))


### Bug Fixes

* **room:** shader transitions keep the game's post passes ([#122](https://github.com/weakpixel/engine/issues/122)) ([0758b9d](https://github.com/weakpixel/engine/commit/0758b9d7a3e3132699243414b0ec20c2b22f4369))

## [0.1.1](https://github.com/weakpixel/engine/compare/v0.1.0...v0.1.1) (2026-12-24)


### Features

* **editor:** keep rooms from overlapping in the overview ([#117](https://github.com/weakpixel/engine/issues/117)) ([9a1a624](https://github.com/weakpixel/engine/commit/9a1a624a8ccc514f0356237dc2b1e0c842021211))
* **editor:** Play walks from the open room into the next one ([#120](https://github.com/weakpixel/engine/issues/120)) ([79ae2a4](https://github.com/weakpixel/engine/commit/79ae2a42a63614236750342f0d75327cd64de860))
* **room:** scroll between rooms with open borders ([#119](https://github.com/weakpixel/engine/issues/119)) ([ea01863](https://github.com/weakpixel/engine/commit/ea01863ce4b9f4a86aff9bf2196d8a92f54dbb36))
* **room:** shader transitions see the old room; engine.Transition in game.gs ([68e0eed](https://github.com/weakpixel/engine/commit/68e0eed8a2e5a09c438f20481248196f70ef4430))
* **room:** slide from screen to screen across borders ([#121](https://github.com/weakpixel/engine/issues/121)) ([6db23bb](https://github.com/weakpixel/engine/commit/6db23bbfd184facdc27f40846a14ca4aa991554a))

## [0.1.0](https://github.com/weakpixel/engine/compare/v0.0.19...v0.1.0) (2026-12-24)


### ⚠ BREAKING CHANGES

* native worlds are the only level format ([#113](https://github.com/weakpixel/engine/issues/113))

### Features

* native worlds are the only level format ([#113](https://github.com/weakpixel/engine/issues/113)) ([17ad0e8](https://github.com/weakpixel/engine/commit/17ad0e8d1607394c19028eb84fd54a6060aaa9f2))


### Bug Fixes

* **editor:** answer with an error when a world opens without a loaded game ([#115](https://github.com/weakpixel/engine/issues/115)) ([c710c21](https://github.com/weakpixel/engine/commit/c710c2174871694609ce0e312bb31618b0427d96))
* **editor:** keep the world view still while an edit applies ([#116](https://github.com/weakpixel/engine/issues/116)) ([15c946d](https://github.com/weakpixel/engine/commit/15c946d6cacc6834e277b96bbf4bd2f9a34c3500))

## [0.0.19](https://github.com/weakpixel/engine/compare/v0.0.18...v0.0.19) (2026-12-22)


### Features

* **script:** catalog of every name the script API registers ([#112](https://github.com/weakpixel/engine/issues/112)) ([af33164](https://github.com/weakpixel/engine/commit/af33164c6c72357ba0c8cec2490b41c5e9cb7bfa))
* **script:** completion metadata for built-ins and the ebiten namespace ([#110](https://github.com/weakpixel/engine/issues/110)) ([c3636ad](https://github.com/weakpixel/engine/commit/c3636ad7e2f0eaadef287a2af20c7eeb33b4a78b))

## [0.0.18](https://github.com/weakpixel/engine/compare/v0.0.17...v0.0.18) (2026-12-22)


### Features

* add missing fields to the camera settings ([1f34a00](https://github.com/weakpixel/engine/commit/1f34a009eaa520848f4e680c14567f039f66e84a))
* helper package for external editors to read atlas file types ([b8c2488](https://github.com/weakpixel/engine/commit/b8c2488e60a713ccb1a130e38189a7faa176f315))
* Particles, allow to overwrite all emitters ([8de36b7](https://github.com/weakpixel/engine/commit/8de36b77abff69bd6d505ff1f1b264fbb018ef43))
* Resizing of Panels/NineSlices in Editor ([bcb74da](https://github.com/weakpixel/engine/commit/bcb74da91e7a9354db6076dd393ca3ccc0277ad5))


### Bug Fixes

* world camera settings are not always applied ([4a0dae4](https://github.com/weakpixel/engine/commit/4a0dae44f5a559062bfc44b12ffdd980ec1b6c4b))

## [0.0.17](https://github.com/weakpixel/engine/compare/v0.0.16...v0.0.17) (2026-12-22)


### Features

* Add camera functionality to world and room management ([#98](https://github.com/weakpixel/engine/issues/98)) ([187de01](https://github.com/weakpixel/engine/commit/187de014dd8cf1a59ea422a10db9bbdd03df3c67))
* audio preview ([47c233d](https://github.com/weakpixel/engine/commit/47c233d170fe2631abc58605ee0965e473837f00))
* Define actions in keybinding json ([#100](https://github.com/weakpixel/engine/issues/100)) ([fbf746e](https://github.com/weakpixel/engine/commit/fbf746ea6c77fd8f000096c9392617a57e4ad8a0))
* **editor/bridge:** capabilities in the level editor's ready ([#79](https://github.com/weakpixel/engine/issues/79)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **editor:** capabilities for the map and world previews, fx presets, restart, save as and document.open ([#77](https://github.com/weakpixel/engine/issues/77)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **editor:** implement prefab cycle detection and validation in the editor ([e594710](https://github.com/weakpixel/engine/commit/e5947102e15426b22676f58e0f75643de0258281))
* **editor:** semantic tool controls with set, invoke and capabilities ([#76](https://github.com/weakpixel/engine/issues/76)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **goscript:** collections and fuller goscript API documentation ([#74](https://github.com/weakpixel/engine/issues/74)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **goscript:** dot access for dicts and maybe chains ([#83](https://github.com/weakpixel/engine/issues/83)) ([2004a7d](https://github.com/weakpixel/engine/commit/2004a7d1f465b89d59f49aa1d4d4fadaa34d5608))
* **goscript:** gradual static typing ([#82](https://github.com/weakpixel/engine/issues/82)) ([015c3b6](https://github.com/weakpixel/engine/commit/015c3b6849510e0899fa5088c242bb7eb4e3da94))
* Implement Snap Mode Functionality in Editor ([cb44d1f](https://github.com/weakpixel/engine/commit/cb44d1fc48a8f133cfd087a4640e6e144122871d))
* improve room navigation in world editor ([7706cc8](https://github.com/weakpixel/engine/commit/7706cc815f1877af410257fcc2368a37457a808e))
* Improve world editor ([53f60fd](https://github.com/weakpixel/engine/commit/53f60fdd573d1e46480c02b1426f07481c1f74d9))
* Improve world editor ([#96](https://github.com/weakpixel/engine/issues/96)) ([53f60fd](https://github.com/weakpixel/engine/commit/53f60fdd573d1e46480c02b1426f07481c1f74d9))
* **library:** open editor pages without listing whole packages ([#104](https://github.com/weakpixel/engine/issues/104)) ([a56dfd4](https://github.com/weakpixel/engine/commit/a56dfd40046726647e05cf131df383ccc846c0f1))
* one table of supported file kinds ([#107](https://github.com/weakpixel/engine/issues/107)) ([649fa36](https://github.com/weakpixel/engine/commit/649fa36da57f79d4bdcb4eed37d3cd587cbd988f))
* **release:** editor files in releases and game.gs in the browser editor ([#78](https://github.com/weakpixel/engine/issues/78)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **script:** Ebiten window, cursor and raw input calls for scripts ([#87](https://github.com/weakpixel/engine/issues/87)) ([2b0bf27](https://github.com/weakpixel/engine/commit/2b0bf27b4bb8f6903ba3cb049d15504f26dc5b21))
* **scriptgame:** engine setup calls in game.gs ([#85](https://github.com/weakpixel/engine/issues/85)) ([877c095](https://github.com/weakpixel/engine/commit/877c0951821f3b7632a98c8faec7b41d14aac687))
* sniff file format for .json and .xml files ([768ae6b](https://github.com/weakpixel/engine/commit/768ae6b7b3a7535905cf9a9ab59eaecd8396e46e))
* support .tsx tiles format ([865c990](https://github.com/weakpixel/engine/commit/865c9902feebd56efe45d15230e0639ed1bc3a21))
* support for Starling/ShoeBox TextureAtlas ([507bfc2](https://github.com/weakpixel/engine/commit/507bfc2ce7f3f4575bcffa0c16e309cb02b17715))
* Weakpixel World format ([#90](https://github.com/weakpixel/engine/issues/90)) ([2d80e20](https://github.com/weakpixel/engine/commit/2d80e20b7f5db33ea4374adb8d9ec731c025f08d))
* **worldmap:** layers are defined once on the world ([#94](https://github.com/weakpixel/engine/issues/94)) ([ecefa42](https://github.com/weakpixel/engine/commit/ecefa4223e53f5479df56b04837fca6ccce702ca))
* **worldmap:** room, map layer and tileset edits for hosts ([#92](https://github.com/weakpixel/engine/issues/92)) ([9d04526](https://github.com/weakpixel/engine/commit/9d04526143bf2a302d52b4f179ab501eddddb29a))


### Bug Fixes

* allow to load worlds with missing tilesets ([59dcf8f](https://github.com/weakpixel/engine/commit/59dcf8fef1a58ac93eca6fa9e2745c573566ba99))
* asset loading performance improvements ([6ea7902](https://github.com/weakpixel/engine/commit/6ea7902be71f4eca831b71b646a393b38378dbfa))
* attach objects created in a prefab stage to the root ([#53](https://github.com/weakpixel/engine/issues/53)) ([83f5a5a](https://github.com/weakpixel/engine/commit/83f5a5ab6d5dd1fe2a4edc505145abc69f120858))
* **editor:** implement parent link validation for documents ([eaf9164](https://github.com/weakpixel/engine/commit/eaf9164f16cad0b41360caf6c6937233a5359ff8))
* **editor:** implement root handling for prefab stages and update related documentation ([0da99b2](https://github.com/weakpixel/engine/commit/0da99b279de78cbc49bd9fd9651db223c77f57f2))
* on demand loading of assets to be able to work with big projects ([be215d0](https://github.com/weakpixel/engine/commit/be215d0c4a792ba2575de69d92527b5eb2e030df))
* prefab editor links every engine component package ([#50](https://github.com/weakpixel/engine/issues/50)) ([3fc5f39](https://github.com/weakpixel/engine/commit/3fc5f39b42954f561bc0dace79f50e99364969cf))
* read ungrouped GOD files as data only in the prefab stage ([#58](https://github.com/weakpixel/engine/issues/58)) ([8337a9e](https://github.com/weakpixel/engine/commit/8337a9e4b79c7f5dd316925795b3513133ad9ba3))
* send only the thumbnails the emitter rows use ([#55](https://github.com/weakpixel/engine/issues/55)) ([eb395a8](https://github.com/weakpixel/engine/commit/eb395a8737d5e9ed70b620db122da0cff26db52f))
* skip bindings files in the library without actions ([#52](https://github.com/weakpixel/engine/issues/52)) ([6177f4c](https://github.com/weakpixel/engine/commit/6177f4cf6b9bac860019836833c87e0c226868e8))
* the prefab stage fills the window without letterbox bars ([#29](https://github.com/weakpixel/engine/issues/29)) ([4119771](https://github.com/weakpixel/engine/commit/41197713f928a2678ab4dccf05d1b0901e7bd393))
* zoom to fit when prefab is opened ([5064304](https://github.com/weakpixel/engine/commit/50643049ef9c55ffaa4ac46ae4957403dfc9eb60))

## [0.0.16](https://github.com/weakpixel/engine/compare/v0.0.15...v0.0.16) (2026-12-22)


### Features

* improve room navigation in world editor ([7706cc8](https://github.com/weakpixel/engine/commit/7706cc815f1877af410257fcc2368a37457a808e))
* one table of supported file kinds ([#107](https://github.com/weakpixel/engine/issues/107)) ([649fa36](https://github.com/weakpixel/engine/commit/649fa36da57f79d4bdcb4eed37d3cd587cbd988f))

## [0.0.15](https://github.com/weakpixel/engine/compare/v0.0.14...v0.0.15) (2026-12-22)


### Features

* **library:** open editor pages without listing whole packages ([#104](https://github.com/weakpixel/engine/issues/104)) ([a56dfd4](https://github.com/weakpixel/engine/commit/a56dfd40046726647e05cf131df383ccc846c0f1))

## [0.0.14](https://github.com/weakpixel/engine/compare/v0.0.13...v0.0.14) (2026-12-22)


### Bug Fixes

* allow to load worlds with missing tilesets ([59dcf8f](https://github.com/weakpixel/engine/commit/59dcf8fef1a58ac93eca6fa9e2745c573566ba99))
* asset loading performance improvements ([6ea7902](https://github.com/weakpixel/engine/commit/6ea7902be71f4eca831b71b646a393b38378dbfa))

## [0.0.13](https://github.com/weakpixel/engine/compare/v0.0.12...v0.0.13) (2026-12-22)


### Features

* audio preview ([47c233d](https://github.com/weakpixel/engine/commit/47c233d170fe2631abc58605ee0965e473837f00))
* support for Starling/ShoeBox TextureAtlas ([507bfc2](https://github.com/weakpixel/engine/commit/507bfc2ce7f3f4575bcffa0c16e309cb02b17715))


### Bug Fixes

* on demand loading of assets to be able to work with big projects ([be215d0](https://github.com/weakpixel/engine/commit/be215d0c4a792ba2575de69d92527b5eb2e030df))

## [0.0.12](https://github.com/weakpixel/engine/compare/v0.0.11...v0.0.12) (2026-12-22)


### Features

* Define actions in keybinding json ([#100](https://github.com/weakpixel/engine/issues/100)) ([fbf746e](https://github.com/weakpixel/engine/commit/fbf746ea6c77fd8f000096c9392617a57e4ad8a0))
* sniff file format for .json and .xml files ([768ae6b](https://github.com/weakpixel/engine/commit/768ae6b7b3a7535905cf9a9ab59eaecd8396e46e))
* support .tsx tiles format ([865c990](https://github.com/weakpixel/engine/commit/865c9902feebd56efe45d15230e0639ed1bc3a21))

## [0.0.11](https://github.com/weakpixel/engine/compare/v0.0.10...v0.0.11) (2026-12-21)


### Features

* Add camera functionality to world and room management ([#98](https://github.com/weakpixel/engine/issues/98)) ([187de01](https://github.com/weakpixel/engine/commit/187de014dd8cf1a59ea422a10db9bbdd03df3c67))

## [0.0.10](https://github.com/weakpixel/engine/compare/v0.0.9...v0.0.10) (2026-12-20)


### Features

* Improve world editor ([53f60fd](https://github.com/weakpixel/engine/commit/53f60fdd573d1e46480c02b1426f07481c1f74d9))
* Improve world editor ([#96](https://github.com/weakpixel/engine/issues/96)) ([53f60fd](https://github.com/weakpixel/engine/commit/53f60fdd573d1e46480c02b1426f07481c1f74d9))

## [0.0.9](https://github.com/weakpixel/engine/compare/v0.0.8...v0.0.9) (2026-12-20)


### Features

* **worldmap:** layers are defined once on the world ([#94](https://github.com/weakpixel/engine/issues/94)) ([ecefa42](https://github.com/weakpixel/engine/commit/ecefa4223e53f5479df56b04837fca6ccce702ca))

## [0.0.8](https://github.com/weakpixel/engine/compare/v0.0.7...v0.0.8) (2026-12-20)


### Features

* **worldmap:** room, map layer and tileset edits for hosts ([#92](https://github.com/weakpixel/engine/issues/92)) ([9d04526](https://github.com/weakpixel/engine/commit/9d04526143bf2a302d52b4f179ab501eddddb29a))

## [0.0.7](https://github.com/weakpixel/engine/compare/v0.0.6...v0.0.7) (2026-12-19)


### Features

* Weakpixel World format ([#90](https://github.com/weakpixel/engine/issues/90)) ([2d80e20](https://github.com/weakpixel/engine/commit/2d80e20b7f5db33ea4374adb8d9ec731c025f08d))

## [0.0.6](https://github.com/weakpixel/engine/compare/v0.0.5...v0.0.6) (2026-12-19)


### Features

* Implement Snap Mode Functionality in Editor ([cb44d1f](https://github.com/weakpixel/engine/commit/cb44d1fc48a8f133cfd087a4640e6e144122871d))

## [0.0.5](https://github.com/weakpixel/engine/compare/v0.0.4...v0.0.5) (2026-12-19)


### Features

* **editor:** implement prefab cycle detection and validation in the editor ([e594710](https://github.com/weakpixel/engine/commit/e5947102e15426b22676f58e0f75643de0258281))


### Bug Fixes

* **editor:** implement parent link validation for documents ([eaf9164](https://github.com/weakpixel/engine/commit/eaf9164f16cad0b41360caf6c6937233a5359ff8))
* **editor:** implement root handling for prefab stages and update related documentation ([0da99b2](https://github.com/weakpixel/engine/commit/0da99b279de78cbc49bd9fd9651db223c77f57f2))

## [0.0.4](https://github.com/weakpixel/engine/compare/v0.0.3...v0.0.4) (2026-12-18)


### Features

* **script:** Ebiten window, cursor and raw input calls for scripts ([#87](https://github.com/weakpixel/engine/issues/87)) ([2b0bf27](https://github.com/weakpixel/engine/commit/2b0bf27b4bb8f6903ba3cb049d15504f26dc5b21))
* **scriptgame:** engine setup calls in game.gs ([#85](https://github.com/weakpixel/engine/issues/85)) ([877c095](https://github.com/weakpixel/engine/commit/877c0951821f3b7632a98c8faec7b41d14aac687))

## [0.0.3](https://github.com/weakpixel/engine/compare/v0.0.2...v0.0.3) (2026-12-16)


### Features

* **goscript:** dot access for dicts and maybe chains ([#83](https://github.com/weakpixel/engine/issues/83)) ([2004a7d](https://github.com/weakpixel/engine/commit/2004a7d1f465b89d59f49aa1d4d4fadaa34d5608))
* **goscript:** gradual static typing ([#82](https://github.com/weakpixel/engine/issues/82)) ([015c3b6](https://github.com/weakpixel/engine/commit/015c3b6849510e0899fa5088c242bb7eb4e3da94))

## [0.0.2](https://github.com/weakpixel/engine/compare/v0.0.1...v0.0.2) (2026-12-16)


### Features

* **editor/bridge:** capabilities in the level editor's ready ([#79](https://github.com/weakpixel/engine/issues/79)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **editor:** capabilities for the map and world previews, fx presets, restart, save as and document.open ([#77](https://github.com/weakpixel/engine/issues/77)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **editor:** semantic tool controls with set, invoke and capabilities ([#76](https://github.com/weakpixel/engine/issues/76)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **goscript:** collections and fuller goscript API documentation ([#74](https://github.com/weakpixel/engine/issues/74)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))
* **release:** editor files in releases and game.gs in the browser editor ([#78](https://github.com/weakpixel/engine/issues/78)) ([1883171](https://github.com/weakpixel/engine/commit/1883171607e9ee2c7af90f72f90916ad9b587bc8))

## 0.0.1 (2026-12-13)

The first release: `wpix` and `wpix-runtime` for linux, darwin and windows on amd64 and arm64, the browser runtime `wpix-runtime_web.zip`, and `checksums.txt`.
