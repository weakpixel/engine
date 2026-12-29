// Smoke test of the editor files of a release (tools/release/build.sh editor,
// or release.EditorFromSource): loads each in headless Chromium behind a fake
// host page, the way the Studio does, and checks the protocol.
//
//   node editor-smoke.cjs <game-build-dir> <tools-dir> <game-dir>
//
// game-build-dir and tools-dir hold game.wasm and wasm_exec.js (release.EditorFiles).
// game-dir is a script game (a game.gs and an assets folder, such as
// game/scriptgame/testdata/game) the level editor opens. The checks:
//
//   world:   "ready" carries the protocol version and the game.script and game.config capabilities; the world opens ("applied"
//            without an error); new post effects are taken and a bad list is an error; Play runs a script system (the game's pause
//            scene appears in "status"); a game.gs that does not compile, and
//            a game.json with a bad key, show no game and send their errors
//            with positions.
//   tools:   "ready" carries the protocol version, the tool and its capabilities.
//
// Needs Node and Playwright, like web/smoke.cjs.
"use strict";
const http = require("http");
const fs = require("fs");
const path = require("path");
const { chromium } = require("playwright");

const types = { ".html": "text/html", ".js": "text/javascript", ".wasm": "application/wasm", ".json": "application/json" };

// list answers the listing endpoint of a host page (doc/design/tool-shell.md):
// the folders and files in the folder dir of root as asset keys, with all of
// what is below them too.
function list(root, dir, all) {
  const out = { dirs: [], files: [] };
  for (const e of fs.readdirSync(path.join(root, dir), { withFileTypes: true })) {
    const key = path.posix.join(dir, e.name);
    (e.isDirectory() ? out.dirs : out.files).push(key);
    if (all && e.isDirectory()) {
      const below = list(root, key, true);
      out.dirs.push(...below.dirs);
      out.files.push(...below.files);
    }
  }
  return out;
}

// serve serves the editor files at /, the game's assets at /assets/ and their
// listing at /list.
function serve(editorDir, assetsDir, page) {
  const server = http.createServer((req, res) => {
    const url = new URL(req.url, "http://x");
    const name = decodeURIComponent(url.pathname);
    if (name === "/") {
      res.writeHead(200, { "Content-Type": "text/html" }).end(page);
      return;
    }
    if (name === "/list") {
      const dir = url.searchParams.get("dir") || ".";
      if (!fs.existsSync(path.join(assetsDir, dir))) {
        res.writeHead(404).end();
        return;
      }
      res.writeHead(200, { "Content-Type": types[".json"] }).end(JSON.stringify(list(assetsDir, dir, url.searchParams.get("depth") === "all")));
      return;
    }
    const [root, rel] = name.startsWith("/assets/") ? [assetsDir, name.slice("/assets/".length)] : [editorDir, name.slice(1)];
    const file = path.join(root, rel);
    if (!root || !file.startsWith(root) || !fs.existsSync(file) || fs.statSync(file).isDirectory()) {
      res.writeHead(404).end();
      return;
    }
    res.writeHead(200, { "Content-Type": types[path.extname(file)] || "application/octet-stream" });
    fs.createReadStream(file).pipe(res);
  });
  return new Promise((resolve) => server.listen(0, "127.0.0.1", () => resolve(server)));
}

// pageHTML is the host page: it defines weakpixelHost from host (a JSON
// object; assetBase is filled in from the page's origin), collects the game's
// messages in window.fromGame and starts game.wasm.
function pageHTML(host) {
  return `<!doctype html><meta charset="utf-8"><body>
<script src="wasm_exec.js"></script>
<script>
window.fromGame = [];
window.weakpixelHost = Object.assign(${JSON.stringify(host)}, {
  assetBase: location.origin + "/assets/",
  assetList: location.origin + "/list",
  fromGame(text) { window.fromGame.push(JSON.parse(text)); },
});
window.sendToGame = (msg) => window.weakpixelHost.toGame(JSON.stringify(msg));
const go = new Go();
WebAssembly.instantiateStreaming(fetch("game.wasm"), go.importObject).then((r) => go.run(r.instance));
</script>`;
}

// session opens a page and returns helpers to wait for and send messages.
async function session(browser, editorDir, assetsDir, host, problems) {
  const server = await serve(editorDir, assetsDir, pageHTML(host));
  const page = await browser.newPage({ viewport: { width: 960, height: 540 } });
  page.on("pageerror", (err) => problems.push(`page error: ${err.message}`));
  let panic = false;
  page.on("console", (msg) => {
    const text = msg.text();
    if (/^(panic: |fatal error: |exit code: [1-9])/.test(text)) panic = true;
    if (panic) problems.push(text);
  });
  await page.goto(`http://127.0.0.1:${server.address().port}/`);
  const s = {
    // wait returns the first message from the game for which match is true.
    async wait(what, match, timeout = 60000) {
      try {
        const h = await page.waitForFunction((src) => {
          const m = window.fromGame.find(new Function("m", "return (" + src + ")"));
          return m ? JSON.stringify(m) : null;
        }, match.toString().replace(/^\(?m\)?\s*=>\s*/, ""), { timeout });
        return JSON.parse(await h.jsonValue());
      } catch (e) {
        const seen = await page.evaluate(() => window.fromGame.map((m) => m.type));
        problems.push(`no ${what} (messages seen: ${seen.join(", ") || "none"})`);
        return null;
      }
    },
    send: (msg) => page.evaluate((m) => window.sendToGame(m), msg),
    all: () => page.evaluate(() => window.fromGame),
    close: async () => { await page.close(); server.close(); },
  };
  return s;
}

// protocolVersion is hostlink.Version of the engine.
const protocolVersion = 3;

async function checkWorld(browser, gameBuildDir, gameDir, problems) {
  const assets = path.join(gameDir, "assets");
  const gameScript = fs.readFileSync(path.join(gameDir, "game.gs"), "utf8");
  const worldKey = "start/start.world.json";
  const host = { stage: "world", path: worldKey, god: [], gameScript, gameConfig: '{"input": {"players": 2}}' };

  let s = await session(browser, gameBuildDir, assets, host, problems);
  const ready = await s.wait("ready", (m) => m.type === "ready");
  if (ready && ready.version !== protocolVersion) problems.push(`world ready: version ${ready.version}, want ${protocolVersion}`);
  for (const name of ["game.script", "game.config", "game.post-live", "game.run-world"]) {
    if (ready && !(ready.capabilities || []).includes(name)) problems.push(`world ready lacks the ${name} capability`);
  }
  await s.send({ type: "open", path: worldKey, text: fs.readFileSync(path.join(assets, worldKey), "utf8") });
  const applied = await s.wait("applied", (m) => m.type === "applied");
  if (applied && applied.error) problems.push(`world did not open: ${applied.error}`);
  // New post effects without a new page. A bad list is an error of its own.
  await s.send({ type: "postEffects", effects: [{ name: "tint", shader: "global/shaders/tint.kage" }, { name: "glow", bloom: {} }] });
  await s.send({ type: "postEffects", effects: [{ name: "none" }] });
  await s.wait("error of a bad post effect", (m) => m.type === "error" && m.message.startsWith("bridge: postEffects: "));
  await s.send({ type: "play" });
  await s.wait("mode with play", (m) => m.type === "mode" && m.play);
  // The mover system pushes the pause scene on its third tick.
  let paused = null;
  for (let i = 0; i < 40 && !paused; i++) {
    await s.send({ type: "status" });
    await new Promise((r) => setTimeout(r, 250));
    paused = (await s.all()).find((m) => m.type === "status" && m.play && (m.scenes || []).includes("pause"));
  }
  if (!paused) problems.push("Play did not run the script system: the pause scene never appeared in status");
  const errors = (await s.all()).filter((m) => m.type === "error" && !m.message.startsWith("bridge: postEffects: "));
  if (errors.length) problems.push(`world errors: ${errors.map((e) => e.message).join("; ")}`);
  await s.close();

  // A game.gs that does not compile: no game, errors with positions.
  s = await session(browser, gameBuildDir, assets, { ...host, gameScript: "package main\n\nfunc main() {\n\tx := \n}\n" }, problems);
  if (await s.wait("ready of the failed game", (m) => m.type === "ready")) {
    const r = (await s.all()).find((m) => m.type === "ready");
    if (!(r.capabilities || []).includes("game.script")) problems.push("a failed game's ready lacks game.script");
    const e = await s.wait("error with a position", (m) => m.type === "error" && /game\.gs:\d+:\d+/.test(m.message));
    if (!e) problems.push("a broken game.gs sent no error with a position");
  }
  await s.close();

  s = await session(browser, gameBuildDir, assets, { ...host, gameConfig: '{\n  "titel": "A"\n}' }, problems);
  const bad = await s.wait("error of game.json", (m) => m.type === "error" && /game\.json:2:3/.test(m.message));
  if (!bad) problems.push("a broken game.json sent no error with a position");
  await s.close();
}

async function checkTools(browser, toolsDir, gameDir, problems) {
  const assets = path.join(gameDir, "assets");
  // A new particle effect: an untitled document needs no file.
  const host = { stage: "world", path: "untitled.fx.json", untitled: true, god: [] };
  const s = await session(browser, toolsDir, assets, host, problems);
  const ready = await s.wait("tool ready", (m) => m.type === "ready");
  if (ready) {
    if (ready.version !== protocolVersion) problems.push(`tools ready: version ${ready.version}, want ${protocolVersion}`);
    if (!ready.tool) problems.push("tools ready names no tool");
    if (!ready.capabilities || typeof ready.capabilities !== "object") problems.push("tools ready has no capabilities");
  }
  await s.close();
}

(async () => {
  const [gameBuildDir, toolsDir, gameDir] = process.argv.slice(2).map((p) => path.resolve(p));
  if (!gameDir) {
    console.error("usage: node editor-smoke.cjs <game-build-dir> <tools-dir> <game-dir>");
    process.exit(2);
  }
  const browser = await chromium.launch({ args: ["--enable-unsafe-swiftshader", "--use-angle=swiftshader"] });
  const problems = [];
  try {
    await checkWorld(browser, gameBuildDir, gameDir, problems);
    await checkTools(browser, toolsDir, gameDir, problems);
  } finally {
    await browser.close();
  }
  if (problems.length) {
    console.error("editor smoke test FAILED:\n  " + problems.join("\n  "));
    process.exit(1);
  }
  console.log("editor smoke test ok");
})();
