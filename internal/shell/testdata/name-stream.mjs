// A page here on a socket, and one on a device on its approved stream, on loopback: the module an app imports, as it is served.
import assert from "node:assert/strict";
import { copyFileSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const [base, origin, local, token, deviceToken] = readFileSync(0, "utf8").split("\n");
const PATH = "/.webapps/names";
class Storage {
  #all = new Map();
  getItem(k) { return this.#all.get(k) ?? null; }
  setItem(k, v) { this.#all.set(k, String(v)); }
}
/** Makes this process the page at an address: a module imported next is that page's. */
function become(href) {
  globalThis.location = new URL(href);
  globalThis.document = Object.assign(new EventTarget(), { hidden: false });
  globalThis.addEventListener = () => {};
  for (const store of ["sessionStorage", "localStorage"]) Object.defineProperty(globalThis, store, { configurable: true, value: new Storage() });
}
const heard = (app, name) => new Promise(resolve => { const stop = app.listen(name, (data, m) => { stop(); resolve([data, m]); }); });
const seen = (app, at, is) => new Promise(resolve => { const stop = app.who(at, (pages, status) => { if (is(pages, status)) { queueMicrotask(() => stop()); resolve(pages); } }); });

const Native = WebSocket;
globalThis.WebSocket = class extends Native {
  constructor(url, protocol) {
    assert.equal(url, local.replace("http:", "ws:") + PATH);
    super(base.replace("http:", "ws:") + PATH, protocol);
  }
};
become(local + "/apps/demo/#token=" + token);
const here = await import("../page/js/app.js");
const steer = heard(here, "game.1.*");
here.here("game.1", "screen");
await seen(here, "game.1", pages => pages.length === 1);

globalThis.WebSocket = class { static OPEN = 1; static CONNECTING = 0; static CLOSED = 3; constructor() { throw Error("unwrapped socket"); } };
become(origin + "/apps/demo/#token=" + deviceToken);
Object.defineProperty(navigator, "serviceWorker", { value: { controller: { scriptURL: origin + "/sw-" + "a".repeat(43) + ".js" } } });
const request = fetch;
globalThis.fetch = (path, init) => {
  assert.equal(path, PATH);
  assert.equal(init.credentials, "omit");
  assert.equal(init.redirect, "error");
  return request(base + path, init);
};
// Its own copy of the modules: one finds out how its page connects as it is loaded.
const copy = mkdtempSync(join(tmpdir(), "names-"));
process.on("exit", () => rmSync(copy, { recursive: true, force: true }));
writeFileSync(join(copy, "package.json"), '{"type":"module"}');
for (const file of ["app.js", "names.js", "qr.js"]) copyFileSync(fileURLToPath(new URL("../page/js/" + file, import.meta.url)), join(copy, file));
const there = await import(pathToFileURL(join(copy, "app.js")).href);
const state = heard(there, "game.1.state");
there.here("game.1", "pad");
const [screen, pad] = await seen(there, "game.1", pages => pages.length === 2);
assert.deepEqual([screen.about, pad.about, pad.you], ["screen", "pad", true]);
assert.equal(there.send("game.1.steer", { left: true }), true);
const [data, { name, from }] = await steer;
assert.deepEqual([data, name, from], [{ left: true }, "game.1.steer", pad.id]);
const full = new Uint8Array(200_000).fill(3);
assert.equal(here.send("game.1.state", full, { to: from }), true);
assert.deepEqual((await state)[0], full);
const revoked = seen(here, "game.1", pages => pages.length === 2 && !pages[1].connected);
const lost = seen(there, "game.1", (_, status) => status === "connecting");
process.stdout.write("connected\n");
await lost;
await revoked;
process.exit(0);
