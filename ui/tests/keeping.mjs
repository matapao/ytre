// What a device keeps, and the worker that answers with it while the computer is away. The browser's storage and the
// computer's answers are the test's own.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import vm from "node:vm";

const js = new URL("../../internal/shell/page/js/", import.meta.url);
const HOME = "https://10.0.0.2:4000";

/** The browser's Cache Storage, as much of it as is used. */
function storage() {
  const all = new Map();
  const cacheOf = (files) => ({
    match: async (path) => files.get(path)?.clone(),
    put: async (path, res) => { files.set(path, res); },
  });
  return {
    all,
    has: async (name) => all.has(name),
    keys: async () => [...all.keys()],
    open: async (name) => {
      if (!all.has(name)) all.set(name, new Map());
      return cacheOf(all.get(name));
    },
    delete: async (name) => all.delete(name),
  };
}

function worker(t, caches, fetch) {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: 1_000_000 });
  const on = {};
  let gone = 0;
  const self = { addEventListener: (type, fn) => { on[type] = fn; }, skipWaiting: async () => {}, location: new URL(HOME + "/.webapps/keep.js"),
    registration: { unregister: async () => { gone++; } } };
  vm.runInNewContext(readFileSync(new URL("keep-worker.js", js), "utf8"),
    { self, caches, fetch, URL, Response, Headers, Date, setTimeout, Promise, Number, Math, String });
  return {
    /** by is the page that asks, and opens the page that the answer becomes. */
    ask(path, { mode = "no-cors", headers = {}, method = "GET", by = "", opens = "" } = {}) {
      let answer;
      on.fetch({ request: { url: HOME + path, method, mode, headers: new Headers(headers) }, clientId: by, resultingClientId: opens,
        respondWith: (r) => { answer = r; } });
      return answer;
    },
    gone: () => gone,
  };
}

async function filled() {
  const caches = storage();
  const whole = await caches.open("webapps-kept-1");
  await whole.put("/apps/a/", new Response("page"));
  await whole.put("/apps/a/s.mp3", new Response("0123456789", { headers: { "Content-Type": "audio/mpeg" } }));
  await whole.put("/apps/a/F%23%20(1).txt", new Response("sharp"));
  await whole.put("/.webapps/keep", Response.json({ build: "1" }));
  await (await caches.open("webapps-kept-2")).put("/apps/a/", new Response("half")); // begun, not whole
  return caches;
}

test("the computer's answer comes first, also when it says no", async (t) => {
  const answers = [new Response("new"), new Response("no", { status: 403 })];
  const w = worker(t, await filled(), async () => answers.shift());
  assert.equal(await (await w.ask("/apps/a/", { mode: "navigate" })).text(), "new");
  assert.equal((await w.ask("/apps/a/", { mode: "navigate" })).status, 403);
});

test("while the computer is away, only what is whole and kept is answered", async (t) => {
  let asked = 0;
  const w = worker(t, await filled(), async () => { asked++; throw new TypeError("offline"); });
  assert.equal(await (await w.ask("/apps/a/", { mode: "navigate" })).text(), "page");
  const before = asked;
  assert.equal(await (await w.ask("/apps/a/s.mp3")).text(), "0123456789");
  assert.equal(asked, before, "a page's other files wait for nothing");
  const part = await w.ask("/apps/a/s.mp3", { headers: { Range: "bytes=2-4" } });
  assert.deepEqual([part.status, part.headers.get("Content-Range"), await part.text()], [206, "bytes 2-4/10", "234"]);
  assert.equal((await w.ask("/apps/a/s.mp3", { headers: { Range: "bytes=10-" } })).status, 416);
  assert.equal(await (await w.ask("/apps/a/F%23%20%281%29.txt")).text(), "sharp");
  await assert.rejects(w.ask("/apps/a/other.js"), TypeError);
  // The API is the computer's alone.
  assert.equal(w.ask("/shell/apps"), undefined);
  assert.equal(w.ask("/apps/a/", { headers: { Authorization: "Bearer x" } }), undefined);
  assert.equal(w.ask("/apps/a/", { method: "POST" }), undefined);
});

test("the next build is stored from the computer, never from the one before", async (t) => {
  const { store } = await import(new URL("keeping.js", js));
  const caches = await filled();
  const w = worker(t, caches, async () => { throw new TypeError("offline"); });
  assert.equal(await (await w.ask("/apps/a/", { mode: "navigate" })).text(), "page"); // the computer was away just now
  globalThis.caches = caches;
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: {
    locks: { request: (_name, run) => run() }, serviceWorker: { register: async () => {} } } });
  t.after(() => { delete globalThis.caches; });
  // As a browser has it: what the page asks for goes by the worker.
  t.mock.method(globalThis, "fetch", async (path, init = {}) => await w.ask(path, { headers: init.headers })
    ?? (path === "/.webapps/keep" ? Response.json({ build: "3", files: { "/apps/a/": "/apps/a/" } }) : new Response("new")));
  assert.equal(await store(), "3");
  assert.equal(await caches.all.get("webapps-kept-3").get("/apps/a/").text(), "new");
});

test("a computer that is asleep, or a gateway in its place, is away too", async (t) => {
  let answer = () => new Promise(() => {});
  const w = worker(t, await filled(), () => answer());
  const got = w.ask("/apps/a/", { mode: "navigate" });
  for (let i = 0; i < 20; i++) await Promise.resolve();
  t.mock.timers.tick(3000);
  assert.equal(await (await got).text(), "page");
  answer = async () => new Response("", { status: 502 });
  assert.equal(await (await w.ask("/apps/a/", { mode: "navigate" })).text(), "page");
});

test("once the computer answers again, a page's files come from it too", async (t) => {
  let away = true;
  const w = worker(t, await filled(), async () => { if (away) throw new TypeError("offline"); return new Response("new"); });
  assert.equal(await (await w.ask("/apps/a/", { mode: "navigate" })).text(), "page");
  away = false;
  assert.equal(await (await w.ask("/apps/a/", { mode: "navigate" })).text(), "new");
  assert.equal(await (await w.ask("/apps/a/s.mp3")).text(), "new");
});

test("a page kept here that asks again and again hears from the computer within 10 seconds", async (t) => {
  let away = true;
  const w = worker(t, await filled(), async () => { if (away) throw new TypeError("offline"); return new Response("new"); });
  assert.equal(await (await w.ask("/apps/a/", { mode: "navigate" })).text(), "page");
  away = false;
  const heard = [];
  for (let i = 0; i < 3; i++) {
    t.mock.timers.tick(5000);
    heard.push(await (await w.ask("/apps/a/s.mp3")).text());
  }
  assert.deepEqual(heard, ["0123456789", "new", "new"]);
});

test("a page from the computer has its files from there too, and one stored here only when that fails", async (t) => {
  let answer = async () => new Response("new");
  const w = worker(t, await filled(), () => answer());
  for (const [path, page] of [["/apps/a/", "a"], ["/apps/a/new.html", "b"]]) {
    answer = async () => new Response("new");
    assert.equal(await (await w.ask(path, { mode: "navigate", opens: page })).text(), "new");
    // Another page, kept here, finds the computer away for a moment.
    answer = async () => { throw new TypeError("offline"); };
    assert.equal(await (await w.ask("/apps/a/", { mode: "navigate", opens: "kept" })).text(), "page");
    assert.equal(await (await w.ask("/apps/a/s.mp3", { by: "kept" })).text(), "0123456789");
    let send;
    answer = () => new Promise((resolve) => { send = resolve; });
    const got = w.ask("/apps/a/s.mp3", { by: page });
    for (let i = 0; i < 20; i++) await Promise.resolve();
    t.mock.timers.tick(5000);
    send?.(new Response("new too"));
    assert.equal(await (await got).text(), "new too");
    answer = async () => { throw new TypeError("offline"); };
    assert.equal(await (await w.ask("/apps/a/s.mp3", { by: page })).text(), "0123456789");
  }
});

test("asked to drop, the worker drops all of it and itself, once the computer keeps none of it here or can't be reached", async (t) => {
  for (const answer of [
    async () => { throw new TypeError("offline"); },
    async () => new Response("", { status: 502 }),
    async () => new Response("", { status: 404 }), // not kept any more
    async () => new Response("", { status: 401 }), // not a device any more
    () => new Promise(() => {}),
  ]) {
    const caches = await filled();
    await caches.open("the-apps-own");
    const w = worker(t, caches, answer);
    const got = w.ask("/.webapps/drop", { mode: "navigate" });
    for (let i = 0; i < 20; i++) await Promise.resolve();
    t.mock.timers.tick(3000);
    assert.match(await (await got).text(), /webapps:dropped/);
    assert.deepEqual([...caches.all.keys()], ["the-apps-own"]);
    assert.equal(w.gone(), 1);
    t.mock.timers.reset();
  }
});

test("a page that opens the address to drop at drops nothing the computer still lists", async (t) => {
  const caches = await filled();
  const w = worker(t, caches, async (path) => path === "/.webapps/keep" ? Response.json({ build: "1", files: {} }) : new Response("new"));
  assert.doesNotMatch(await (await w.ask("/.webapps/drop", { mode: "navigate" })).text(), /webapps:dropped/);
  assert.deepEqual([...caches.all.keys()], ["webapps-kept-1", "webapps-kept-2"]);
  assert.equal(w.gone(), 0);
});

test("a build takes the place of the one before once it is whole", async (t) => {
  const caches = storage();
  let registered = 0;
  globalThis.caches = caches;
  Object.defineProperty(globalThis, "navigator", { configurable: true, value: {
    locks: { request: (_name, run) => run() }, serviceWorker: { register: async () => { registered++; } } } });
  t.after(() => { delete globalThis.caches; });
  const { store, kept } = await import(new URL("keeping.js", js));
  let build = "1", broken = "";
  t.mock.method(globalThis, "fetch", async (path) => {
    if (path === "/.webapps/keep") return Response.json({ build, files: { "/": "/index.html", "/a.js": "/a.js" } });
    return path === broken ? new Response("", { status: 404 }) : new Response(path + build);
  });
  assert.equal(await store(), "1");
  assert.equal((await kept()).build, "1");
  build = "2";
  broken = "/a.js";
  await assert.rejects(store());
  assert.deepEqual([...caches.all.keys()], ["webapps-kept-1"]);
  broken = "";
  assert.equal(await store(), "2");
  assert.deepEqual([...caches.all.keys()], ["webapps-kept-2"]);
  assert.equal(await caches.all.get("webapps-kept-2").get("/").text(), "/index.html2");
  assert.equal(registered, 2);
});
