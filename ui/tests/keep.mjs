// What a device's home does with what the computer says is kept. The pages it frames at each app's address, and what
// they say, are the test's own.
import assert from "node:assert/strict";
import test from "node:test";
import { isKept, keepUp } from "../../internal/shell/page/js/keep.js";

/** The home's page, as much of it as is used: asked are the addresses it framed or fetched, and its home the apps that the kept one opens. */
function home(t) {
  const asked = [], on = new Set(), notes = new Map();
  const say = (frame, data) => { for (const heard of on) heard({ source: frame, origin: new URL(frame.src).origin, data }); };
  const all = {
    caches: { keys: async () => asked.home ? ["webapps-kept-1"] : [], open: async () => ({ match: async () => Response.json({ build: "1", apps: asked.home.map((id) => ({ id })) }) }) },
    localStorage: { getItem: (key) => notes.get(key) ?? null, setItem: (key, value) => notes.set(key, value) },
    navigator: { serviceWorker: { register: async () => {} }, locks: { request: (_name, run) => run() } },
    addEventListener: (_type, fn) => on.add(fn), removeEventListener: (_type, fn) => on.delete(fn),
    document: {
      createElement: () => ({ setAttribute(key, value) { this[key] = value; }, remove() {}, get contentWindow() { return this; } }),
      body: { append: (frame) => {
        asked.push(frame.src);
        setImmediate(() => say(frame, frame.src.endsWith("/drop") ? "webapps:dropped" : "webapps:kept 1"));
      } },
    },
  };
  const before = Object.fromEntries(Object.keys(all).map((key) => [key, Object.getOwnPropertyDescriptor(globalThis, key)]));
  for (const [key, value] of Object.entries(all)) Object.defineProperty(globalThis, key, { configurable: true, value });
  t.after(() => { for (const [key, had] of Object.entries(before)) had ? Object.defineProperty(globalThis, key, had) : delete globalThis[key]; });
  t.mock.method(globalThis, "fetch", async (path) => { asked.push(path); throw new TypeError("offline"); });
  return asked;
}

test("the home stores what is kept and drops what isn't, and leaves an app that can't be read as it is", async (t) => {
  const asked = home(t);
  const app = (id, port) => ({ id, keep: { origin: "https://10.0.0.2:" + port, build: "1" } });
  const a = app("a", 1), b = app("b", 2);
  const said = async (apps, build) => { asked.length = 0; await keepUp(apps, build, () => {}); return asked.splice(0); };
  assert.deepEqual(await said([a, b], ""), ["https://10.0.0.2:1/.webapps/keeping", "https://10.0.0.2:2/.webapps/keeping"]);
  assert.ok(isKept(a) && isKept(b));
  asked.home = ["a", "b"];
  assert.deepEqual(await said([b], "2 a"), []);
  assert.deepEqual(await said([], " a b"), []);
  asked.home = ["b"];
  assert.deepEqual(await said([b], "3 a"), ["/.webapps/keep"]); // a new one opens as much, and what was kept since
  asked.home = undefined;
  assert.deepEqual(await said([b], "2 a"), ["/.webapps/keep"]); // none is here yet to open b
  assert.deepEqual(await said([a, b], ""), []);
  assert.ok(isKept(a) && isKept(b));
  assert.deepEqual(await said([b], ""), ["https://10.0.0.2:1/.webapps/drop"]);
  assert.ok(!isKept(a) && isKept(b));
});
