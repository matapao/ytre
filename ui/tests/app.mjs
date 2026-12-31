// The module most apps import, as the pages of one app have it: each page here has its own tab, sockets and visibility, a
// browser's pages share what it keeps, and all meet by names kept as internal/names keeps them (names-fixture.js).
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test, { after } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";
import { names } from "./names-fixture.js";

const built = fileURLToPath(new URL("../../internal/shell/page/js/", import.meta.url));
const FILES = ["app.js", "names.js", "qr.js", "operations.js", "mlkem.js"].map(f => [f, readFileSync(join(built, f), "utf8")]);
const NAMES = ["document", "location", "navigator", "sessionStorage", "localStorage", "addEventListener", "removeEventListener", "WebSocket", "fetch",
  "setTimeout", "setInterval", "caches"];
const folder = mkdtempSync(join(tmpdir(), "app-"));
const pages = globalThis.pages = [];
after(() => {
  for (const p of pages) p.close();
  rmSync(folder, { recursive: true, force: true });
});

// Where the app is on the person's computer, with its token, and at a public address.
const HOME = "http://demo.localhost:4721/apps/demo/", OWN = "#token=t0k3n", PUBLIC = "https://demo.example/apps/demo/";

class Storage {
  #all = new Map();
  getItem(k) { return this.#all.get(k) ?? null; }
  setItem(k, v) { this.#all.set(k, String(v)); }
}

/** The Web Locks a browser's pages share. */
class Locks {
  held = new Map(); // by name, the page that has it
  of(page) {
    return {
      request: async (name, { ifAvailable }, fn) => {
        assert.ok(ifAvailable);
        await new Promise(setImmediate); // a browser takes what pages ask and let go of in order
        if (this.held.has(name)) return fn(null);
        this.held.set(name, page);
        try {
          await fn({ name });
        } finally {
          if (this.held.get(name) === page) this.held.delete(name);
        }
      },
    };
  }
  drop(page) { for (const [name, by] of [...this.held]) if (by === page) this.held.delete(name); }
}

const newBrowser = () => ({ storage: new Storage(), locks: new Locks(), kept: [] });

/** A page of the app: its module, and what a browser does to it. */
async function page(server, { of = newBrowser(), at = "", tab = new Storage(), shell = reach } = {}) {
  const n = pages.length, events = new EventTarget(), doc = new EventTarget(), sockets = [];
  const href = Object.assign(new URL(at, HOME), { reload: () => { me.reloads++; } });
  const timers = new Set();
  let closed = false;
  const timed = (start) => (fn, ms) => {
    if (closed) return;
    const timer = start(fn, ms);
    timers.add(timer);
    return timer;
  };
  const me = {
    tab, of, sockets, reloads: 0, errors: [],
    document: Object.assign(doc, { hidden: false }),
    location: href,
    navigator: { locks: of.locks.of(n) },
    sessionStorage: tab,
    localStorage: of.storage,
    caches: { keys: async () => of.kept },
    addEventListener: (type, fn) => events.addEventListener(type, fn),
    removeEventListener: (type, fn) => events.removeEventListener(type, fn),
    fetch: (url, init) => shell(new URL(url, href), init),
    // What the module reports as a page's own error comes here.
    setTimeout: (fn, ms) => timed(setTimeout)(() => { try { fn(); } catch (err) { me.errors.push(err); } }, ms),
    setInterval: timed(setInterval),
    WebSocket: server && class extends server.WebSocket { constructor(url, protocol) { super(url, protocol); sockets.push(this); } },
    show(on) {
      doc.hidden = !on;
      doc.dispatchEvent(new Event("visibilitychange"));
    },
    go(hash) {
      href.hash = hash;
      events.dispatchEvent(new Event("hashchange"));
    },
    stored(key) { events.dispatchEvent(Object.assign(new Event("storage"), { key })); },
    /** The page goes, as when it is closed or loaded again: this browser and tab can open another. */
    close() {
      closed = true;
      for (const timer of timers) clearTimeout(timer);
      for (const s of sockets) s.cut();
      of.locks.drop(n);
    },
  };
  pages.push(me);
  const dir = join(folder, String(n));
  mkdirSync(dir);
  writeFileSync(join(dir, "package.json"), '{"type":"module"}');
  for (const [name, text] of FILES) writeFileSync(join(dir, name), `const { ${NAMES.join(", ")} } = globalThis.pages[${n}];\n${text}`);
  me.app = await import(pathToFileURL(join(dir, "app.js")).href);
  return me;
}

const reach = async (url) => url.pathname === "/.webapps/reach" ? Response.json({ app: "https://demo.example" }) : new Response("", { status: 404 });
const settled = async () => { for (let i = 0; i < 40; i++) await new Promise(setImmediate); };

/** Who is here in a namespace, as a page's app has it: with and status as last told, and until resolves once is holds. */
function watch(p, namespace) {
  let more = () => {};
  const w = { pages: [], status: "", told: 0, stop: p.app.who(namespace, (pages, status) => { Object.assign(w, { pages, status }); w.told++; more(); }),
    get you() { return w.pages.find(x => x.you); },
    async until(is) { while (!is(w)) await new Promise(r => { more = r; }); return w; } };
  return w;
}
/** The next message on a name, as [data, name, from]. */
const next = (p, name) => new Promise(resolve => { const stop = p.app.listen(name, (data, m) => { stop(); resolve([data, m.name, m.from]); }); });
/** The next link an invitation gives, which is still given. */
const linkOf = (p, namespace = "wall.1", to = "pad.html") =>
  new Promise(resolve => { const stop = p.app.invite(namespace, to, (link, picture) => resolve({ link, picture, stop })); });
const hashOf = (link) => new URL(link).hash;

/** A screen that others may come to: in wall.1, here itself. */
async function screen(server, { from = HOME + OWN, ...o } = {}) {
  const p = await page(server, { at: from, ...o });
  p.app.here("wall.1", "screen");
  const seen = watch(p, "wall.1"), given = await linkOf(p);
  await seen.until(w => w.you?.connected);
  return { ...given, p, seen, at: "pad.html" + hashOf(given.link) };
}
/** A page that an invitation opened, here in the namespace. */
async function phone(server, at, { about, max, ...o } = {}) {
  const p = await page(server, { at, ...o });
  p.app.here(p.app.invited, about, { max });
  return { p, seen: watch(p, p.app.invited) };
}
const open = (w) => w.status === "open" && w.you;

// ------------------------------------------------------------- names ---

for (const [where, from] of [["the person's computer", HOME + OWN], ["a public address", PUBLIC]]) {
  test(`pages meet by names: a screen at ${where}, and phones that scan`, async () => {
    const server = names(), { p, seen, link, picture, at } = await screen(server, { from });
    assert.match(link, /^https:\/\/demo\.example\/apps\/demo\/pad\.html#webapps\.join=/);
    assert.match(picture, /^data:image\/svg\+xml/);
    const base = new URL(at, from).href;
    const a = await phone(server, base, { about: { name: "Ada" } });
    assert.equal(a.p.app.invited, "wall.1");
    await a.seen.until(open);
    const b = await phone(server, base);
    await b.seen.until(open);
    await seen.until(w => w.pages.length === 3);
    assert.deepEqual(seen.pages.map(x => [x.n, x.you, x.connected, x.about]),
      [[1, true, true, "screen"], [2, false, true, { name: "Ada" }], [3, false, true, null]]);
    assert.deepEqual([a.seen.you.n, a.seen.you.id, b.seen.you.n], [2, seen.pages[1].id, 3]);

    // To all who listen, to one of them, and to those a pattern takes.
    const id = seen.you.id, ada = seen.pages[1].id;
    let heard = Promise.all([next(p, "wall.1.steer"), next(p, "wall.*.steer"), next(p, "wall.>"), next(b.p, "wall.1.steer")]);
    await settled();
    assert.equal(a.p.app.send("wall.1.steer", { x: 1 }), true);
    assert.deepEqual(await heard, Array(4).fill([{ x: 1 }, "wall.1.steer", ada]));
    heard = next(a.p, "wall.1.map");
    let other = false;
    b.p.app.listen("wall.1.map", () => { other = true; });
    p.app.listen("wall.1.map", () => { other = true; });
    await settled();
    assert.equal(p.app.send("wall.1.map", new Uint8Array([1, 2, 3]), { to: ada }), true);
    const [bytes, ...of] = await heard;
    assert.deepEqual([bytes, ...of], [new Uint8Array([1, 2, 3]), "wall.1.map", id]);
    assert.equal(bytes.buffer.byteLength, 3, "and nothing else in what they are in");
    heard = next(a.p, "wall.1.map");
    await settled();
    p.app.send("wall.1.map", null, { to: ada, droppable: true });
    assert.deepEqual(await heard, [null, "wall.1.map", id]);
    assert.equal(other, false, "neither another page's nor its own");

    // What a page says of itself reaches those who come later.
    a.p.app.here("wall.1", { name: "Ada", ready: true });
    await seen.until(w => w.pages[1].about.ready);
    const c = await phone(server, base);
    await c.seen.until(w => open(w) && w.pages.length === 4);
    assert.deepEqual(c.seen.pages[1].about, { name: "Ada", ready: true });

    // Two strangers have no names in common but those they were invited to.
    heard = false;
    b.p.app.listen("talk", () => { heard = true; });
    const talk = watch(b.p, "talk");
    a.p.app.here("talk");
    await settled();
    assert.equal(a.p.app.send("talk", "psst"), true);
    await settled();
    assert.deepEqual([heard, talk.pages.length, talk.status], [false, 0, "open"]);
    assert.deepEqual([p, a.p, b.p, c.p].flatMap(x => x.errors), []);

    const sent = server.sockets.flatMap(s => s.raw).map(d => typeof d === "string" ? d : Buffer.from(d).toString("latin1")).join("\n");
    const readable = ["screen", "Ada", "ready", '"x"', "psst"].filter(word => sent.includes(word));
    assert.deepEqual(readable, from === PUBLIC ? [] : ["screen", "Ada", "ready", '"x"'], "what the computer can read");
    if (from === PUBLIC) assert.ok(!sent.includes(at.split(":").at(-1)), "the key stays with the pages");
  });
}

test("whoever has been connected the longest is first, for every page alike", async () => {
  const server = names(), { p, seen, link, at } = await screen(server, {});
  const base = new URL(at, HOME).href, of = newBrowser();
  const a = await phone(server, base, { about: "a", of });
  await a.seen.until(open);
  const b = await phone(server, base, { about: "b" });
  await b.seen.until(open);
  const all = [seen, a.seen, b.seen], order = async (...want) => {
    for (const w of all) await w.until(x => x.pages.filter(y => y.connected).map(y => y.about ?? "").join() === want.join());
  };
  await order("screen", "a", "b");
  a.p.app.here("wall.1", "A");
  await order("screen", "A", "b");
  // Its connection goes, and it is back with the number it had.
  server.sockets.find(s => s.id === seen.you.id && s.readyState === 1).cut();
  await order("A", "b", "screen");
  assert.equal(seen.you.n, 1);
  // The computer still has the connection of a page that is loaded again.
  a.p.sockets.length = 0;
  a.p.close();
  const again = await phone(server, base, { about: "again", of, tab: a.p.tab });
  all[1] = again.seen;
  await order("b", "screen", "again");
  assert.deepEqual([again.seen.you.n, again.seen.you.id === seen.pages.at(-1).id], [2, true]);
  assert.ok(link && p.errors.length === 0);
});

test("a list that is open has this page too, from the first time and once it is back", async () => {
  const server = names(), { at } = await screen(server), a = await page(server, { at }), told = [];
  let more = () => {};
  const open = async (times) => { while (told.filter(([is], i) => is && !told[i - 1]?.[0]).length < times) await new Promise(r => { more = r; }); };
  a.app.here("wall.1");
  a.app.who("wall.1", (pages, status) => { told.push([status === "open", pages.some(x => x.you && x.connected)]); more(); });
  await open(1);
  a.sockets[0].cut();
  await open(2);
  assert.deepEqual(told.filter(([is, there]) => is !== there), []);
});

test("the person's own pages use a namespace with no invitation, and two at a public address don't", async () => {
  const server = names(), of = newBrowser();
  const one = await page(server, { at: OWN, of }), two = await page(server, { at: "board.html" + OWN });
  const seen = watch(two, "wall.1");
  one.app.here("wall.1");
  await seen.until(w => w.pages.length === 1);
  const far = await page(server, { at: PUBLIC }), farther = await page(server, { at: PUBLIC }), there = watch(farther, "wall.1");
  far.app.here("wall.1");
  await there.until(w => w.status === "open");
  await settled();
  assert.deepEqual([seen.pages.length, there.pages.length], [1, 0]);
});

test("a page that is loaded again is the same, with the same invitation, and so is one opened again soon", async () => {
  const server = names(), { p, seen, link, at } = await screen(server, { from: PUBLIC });
  const a = await phone(server, PUBLIC + at, { about: "a" });
  await a.seen.until(open);
  await seen.until(w => w.pages.length === 2);
  const was = a.seen.you.id, screenId = seen.you.id;
  a.p.close();
  await seen.until(w => !w.pages[1].connected);
  assert.equal(seen.pages[1].about, "a", "what it said last");
  const again = await phone(server, PUBLIC + at, { of: a.p.of, tab: a.p.tab });
  await again.seen.until(open);
  assert.deepEqual([again.seen.you.id, again.seen.you.n], [was, 2]);
  await seen.until(w => w.pages[1].connected && w.pages[1].about === null);

  // The screen too, in this tab and in another: the same link opens the same namespace, and the phone stays.
  p.close();
  await again.seen.until(w => !w.pages[0].connected);
  const back = await screen(server, { from: PUBLIC, of: p.of, tab: p.tab });
  assert.deepEqual([back.link, back.seen.you.id, back.seen.pages.length], [link, screenId, 2]);
  await again.seen.until(w => w.pages[0].connected);
  back.p.close();
  const third = await screen(server, { from: PUBLIC, of: p.of });
  assert.deepEqual([third.link, third.seen.you.id], [link, screenId]);
  const heard = next(third.p, "wall.1.steer");
  await settled();
  again.p.app.send("wall.1.steer", 1);
  assert.deepEqual(await heard, [1, "wall.1.steer", was]);
});

test("a page opened again much later is a new one, and its invitations are new", async (t) => {
  t.mock.timers.enable({ apis: ["Date"], now: Date.now() });
  const server = names(), { p, seen, link } = await screen(server);
  p.close();
  t.mock.timers.tick(21 * 60_000);
  const back = await screen(server, { of: p.of, tab: p.tab });
  assert.notEqual(back.seen.you.id, seen.you.id);
  assert.notEqual(back.link, link);
});

test("a phone that scans again goes on in the page that is shown, and two windows side by side are two pages", async () => {
  const server = names(), { seen, at } = await screen(server), of = newBrowser();
  const old = await phone(server, at, { of });
  await old.seen.until(open);
  const { id } = old.seen.you;
  old.p.show(false);
  const now = await phone(server, at, { of });
  await now.seen.until(open);
  assert.equal(now.seen.you.id, id);
  await old.seen.until(w => w.status === "connecting");
  assert.equal(seen.pages.length, 2);

  // Back in the first tab, it is that one again.
  now.p.show(false);
  old.p.show(true);
  await old.seen.until(open);
  assert.equal(old.seen.you.id, id);
  await now.seen.until(w => w.status === "connecting");

  // Shown together, they are two.
  now.p.show(true);
  await now.seen.until(open);
  assert.deepEqual([old.seen.you.n, now.seen.you.n], [2, 3]);
  await seen.until(w => w.pages.length === 3 && w.pages.every(x => x.connected));
});

test("a phone that scans another screen's code for the same namespace is the same page there, and another one elsewhere", async () => {
  const server = names(), one = await screen(server), two = await page(server, { at: OWN }), of = newBrowser();
  const again = await linkOf(two), other = await linkOf(two, "wall.2");
  assert.notEqual(hashOf(again.link), hashOf(one.link));
  const comes = async (link) => {
    const a = await phone(server, "pad.html" + hashOf(link), { of });
    await a.seen.until(open);
    a.p.close();
    return a.seen.you;
  };
  const was = await comes(one.link), now = await comes(again.link);
  assert.deepEqual([now.id, now.n], [was.id, 2]);
  assert.notEqual((await comes(other.link)).id, was.id);
});

test("a page that is hidden while it opens leaves its place to the one that is shown", async () => {
  const server = names(), { seen, at } = await screen(server), of = newBrowser(), a = await phone(server, at, { of });
  a.p.show(false);
  await seen.until(w => w.pages.length === 2);
  const b = await phone(server, at, { of });
  await b.seen.until(open);
  assert.deepEqual([b.seen.you.id, seen.pages.length], [seen.pages[1].id, 2]);
});

test("each listener gets what its name or pattern takes, and no more", async () => {
  const server = names(), a = await page(server, { at: OWN }), b = await page(server, { at: OWN }), heard = {};
  const sent = ["a", "a.b", "a.b.c", "x.b"], seen = watch(b, "a");
  for (const name of ["a", "a.b", "a.*", "a.>", "*.b", "*.*", "a.*.c", "*.>", ">"]) a.app.listen(name, (_, m) => { (heard[name] ??= []).push(m.name); });
  a.app.here("a"); // told after what it listens to
  await seen.until(w => w.pages.length === 1);
  for (const name of sent) b.app.send(name, 1);
  while (heard[">"]?.length !== 4) await new Promise(setImmediate);
  assert.deepEqual(heard, { "a": ["a"], "a.b": ["a.b"], "a.*": ["a.b"], "a.>": ["a.b", "a.b.c"], "*.b": ["a.b", "x.b"], "*.*": ["a.b", "x.b"],
    "a.*.c": ["a.b.c"], "*.>": ["a.b", "a.b.c", "x.b"], ">": sent });
});

test("a page waits while as many are here as it said, and comes in when one goes", async (t) => {
  const server = names(), { seen, at } = await screen(server);
  const a = await phone(server, at, { max: 3 }), b = await phone(server, at, { max: 3 });
  await Promise.all([a, b].map(x => x.seen.until(open)));
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const c = await phone(server, at, { max: 3 });
  await c.seen.until(w => w.status === "full");
  assert.deepEqual([c.seen.you, c.seen.pages.length], [undefined, 3]);
  assert.equal(c.p.app.send("wall.1.hello", 1), true, "it is invited, and has the names");
  const stop = a.p.app.here("wall.1");
  stop();
  await seen.until(w => w.pages.length === 2);
  await settled();
  t.mock.timers.tick(1000);
  await c.seen.until(open);
  assert.equal(c.seen.you.n, a.seen.you?.n ?? 2);
  // One that went away keeps its place at first.
  const d = await phone(server, at, { max: 3 });
  await d.seen.until(w => w.status === "full");
  b.p.close();
  await seen.until(w => w.pages.some(x => !x.connected));
  t.mock.timers.tick(1000);
  await settled();
  assert.equal(d.seen.status, "full");
  server.later(31);
  t.mock.timers.tick(1000);
  await d.seen.until(open);
});

test("a page that lost its connection reaches nobody, and is back with what it said meanwhile", async () => {
  const server = names(), { p, seen, at } = await screen(server);
  const a = await phone(server, at, { about: 1 });
  await a.seen.until(open);
  await seen.until(w => w.pages.length === 2);
  const { id } = seen.you, heard = [];
  p.app.listen("wall.1.steer", d => heard.push(d));
  await settled();
  for (const s of p.sockets) s.cut();
  assert.equal(seen.status, "connecting");
  assert.deepEqual(seen.pages.map(x => x.connected), [false, false]);
  assert.equal(p.app.send("wall.1.map", "lost"), false);
  p.app.here("wall.1", "again");
  a.p.app.here("wall.1", 2);
  await seen.until(w => w.status === "open" && w.you.connected);
  assert.deepEqual([seen.you.id, seen.pages.map(x => x.about)], [id, [2, "again"]]);
  await a.seen.until(w => w.pages[1].connected && w.pages[1].about === "again");
  a.p.app.send("wall.1.steer", 7);
  await settled();
  assert.deepEqual(heard, [7]);
});

test("a phone that slept finds out that its connection is gone", async (t) => {
  const server = names(), { at } = await screen(server), a = await phone(server, at);
  await a.seen.until(open);
  const { id } = a.seen.you;
  a.p.show(false);
  t.mock.timers.enable({ apis: ["setTimeout"] });
  server.slow = true;
  a.p.show(true);
  while (a.p.sockets[0].asked.at(-1).do !== "time") await new Promise(setImmediate);
  t.mock.timers.tick(4000);
  server.slow = false;
  t.mock.timers.tick(250);
  t.mock.timers.reset();
  await a.seen.until(w => w.status === "connecting");
  await a.seen.until(open);
  assert.deepEqual([a.p.sockets.length, a.seen.you.id], [2, id]);
});

test("an invitation is over once nobody has used it for a while, and works again when its page is back", async (t) => {
  const server = names(), { p, at, link, stop } = await screen(server);
  const a = await phone(server, at);
  await a.seen.until(open);
  // One that is no longer shown is still good for those who came by it, and for who comes while they are there.
  stop();
  await settled();
  server.later(121);
  const b = await phone(server, at);
  await b.seen.until(open);
  for (const x of [a, b, { p }]) x.p.close();
  server.later(121);
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: Date.now() });
  const late = await phone(server, at);
  await settled();
  assert.equal(late.seen.status, "connecting");
  for (let i = 0; i < 10; i++) {
    t.mock.timers.tick(2000);
    await settled();
  }
  assert.deepEqual([late.seen.status, late.seen.pages], ["closed", []]);
  assert.equal(late.p.app.send("wall.1.x", 1), false);
  // It still has names of its own, and may invite others to them.
  late.p.app.here("other", "me");
  const stood = [], given = linkOf(late.p, "other");
  late.p.app.who("other", (_, status) => stood.push(status));
  while (!stood.includes("open")) await settled();
  assert.deepEqual([...new Set(stood)], ["connecting", "open"]);
  const c = await phone(server, "pad.html" + hashOf((await given).link));
  await c.seen.until(w => open(w) && w.pages.length === 2);
  assert.deepEqual([c.seen.status, c.seen.pages.map(x => x.about)], ["open", ["me", null]]);
  const cut = await phone(server, "pad.html#webapps.join=cut-off").catch(e => e);
  assert.equal(cut.code, "invalid", "a link that was cut off is an invitation to nothing");

  const back = await page(server, { at: OWN, of: p.of, tab: p.tab });
  assert.equal((await linkOf(back)).link, link);
  for (let i = 0; i < 6; i++) {
    t.mock.timers.tick(2000);
    await settled();
  }
  assert.ok(open(late.seen), "by itself");
  assert.equal(late.p.app.send("wall.1.x", 1), true);
  t.mock.timers.reset();
  assert.deepEqual(late.p.errors, []);
});

test("a page whose address gets another invitation is loaded again", async () => {
  const server = names(), one = await screen(server), a = await phone(server, one.at);
  a.p.go("#/route");
  a.p.go(hashOf(one.link));
  assert.equal(a.p.reloads, 0);
  a.p.go("#webapps.join=wall.2:" + "a".repeat(22));
  assert.equal(a.p.reloads, 1);
});

test("names, what a page says and what it sends have limits", async () => {
  const server = names(), { p, at } = await screen(server), { app } = p;
  const code = (c) => (e) => e.code === c;
  for (const bad of ["", ".", "a.", "a b", "blåbær", "~x.a", "a.>.b", "x".repeat(201), undefined]) assert.throws(() => app.listen(bad, () => {}), code("invalid"), String(bad));
  for (const f of [n => app.send(n, 1), n => app.here(n), n => app.who(n, () => {}), n => app.invite(n, "", () => {})]) assert.throws(() => f("a.*"), code("invalid"));
  assert.throws(() => app.here("a", "x".repeat(8 << 10)), code("limit"));
  assert.throws(() => app.here("a", () => {}), code("invalid"));
  assert.throws(() => app.send("a", undefined), code("invalid"));
  assert.throws(() => app.send("a", new Uint8Array(5_000_001)), code("limit"));
  const { length } = p.sockets[0].raw;
  for (const to of [null, "", 1, "1", "unknown", "x".repeat(17), {}]) assert.throws(() => app.send("a", "for one page", { to }), code("invalid"), String(to));
  assert.equal(p.sockets[0].raw.length, length, "and not to all instead");
  assert.throws(() => app.invite("a", "https://elsewhere.example/", () => {}), code("invalid"));
  // What it says is what it was then, and its place is kept for 20 minutes at most.
  const me = { score: 1 };
  app.here("a", me, { keep: 1e9 });
  me.score = 2;
  await settled();
  const { about, keep } = p.sockets[0].asked.at(-1);
  assert.deepEqual([about, keep], [{ score: 1 }, 1200]);
  // A page that was invited passes on its own link, and no part of it.
  const a = await phone(server, at);
  await a.seen.until(open);
  assert.throws(() => a.p.app.invite("wall.1.steer", "", () => {}), code("invalid"));
  assert.equal(hashOf((await linkOf(a.p)).link), hashOf("https://x/" + at));
  const its = await linkOf(a.p, "mine"), b = await phone(server, "pad.html" + hashOf(its.link));
  assert.equal(b.p.app.invited, "mine");
  const seen = watch(a.p, "mine");
  await seen.until(w => w.pages.length === 1);
});

test("a function of the app's that fails is reported, and keeps nothing from the others", async () => {
  const server = names(), { p, seen, at } = await screen(server), heard = [], fails = (what) => () => { throw new Error(what); };
  p.app.listen("wall.1.>", fails("a pattern"));
  p.app.listen("wall.1.x", fails("a name"));
  p.app.listen("wall.1.x", d => heard.push(d));
  p.app.who("wall.1", fails("who"));
  const a = await phone(server, at);
  await a.seen.until(open);
  await seen.until(w => w.pages.length === 2);
  await settled();
  for (const n of [1, 2]) a.p.app.send("wall.1.x", n);
  while (p.errors.filter(e => e.message === "a name").length < 2) await new Promise(setImmediate);
  assert.deepEqual(heard, [1, 2]);
  assert.deepEqual([...new Set(p.errors.map(e => e.message))].sort(), ["a name", "a pattern", "who"]);
});

test("a page with no connection says so, and gets one when it can", async () => {
  const server = names();
  server.away = true;
  const p = await page(server, { at: OWN }), seen = watch(p, "wall.1");
  await seen.until(w => w.status === "connecting");
  assert.equal(p.app.send("wall.1", 1), false);
  await settled();
  server.away = false;
  await seen.until(w => w.status === "open");
  // One whose token no longer holds isn't a stranger that nobody hears.
  const lost = await page(server, { at: "#token=0ld" }), there = watch(lost, "wall.1");
  lost.app.here("wall.1");
  await settled();
  assert.deepEqual([there.status, lost.app.send("wall.1", 1), seen.pages.length], ["connecting", false, 0]);
});

test("what is sent as soon as a page is seen reaches it, and what no longer listens or is here is gone", async () => {
  const server = names(), { p, seen, at } = await screen(server);
  p.app.who("wall.1", pages => { for (const x of pages) if (!x.you && x.connected && !p.sent) p.sent = p.app.send("wall.1.map", "map", { to: x.id }); });
  const a = await page(server, { at });
  const stop = a.app.here("wall.1"); // said first, and still nothing is missed
  assert.deepEqual((await next(a, "wall.1.map"))[0], "map");
  const heard = [], off = a.app.listen("wall.1.map", d => heard.push(d));
  await settled();
  p.app.send("wall.1.map", 1);
  await settled();
  off();
  await settled();
  p.app.send("wall.1.map", 2);
  await settled();
  assert.deepEqual(heard, [1]);
  stop();
  await seen.until(w => w.pages.length === 1);
  seen.stop();
  await settled();
  const { told } = seen;
  a.app.here("wall.1");
  await settled();
  assert.equal(seen.told, told);
  assert.deepEqual([...p.errors, ...a.errors], []);
});

test("what a page says of itself is told before what it sends after, however fast", async () => {
  const server = names(), { p, at } = await screen(server), a = await phone(server, at, { about: 0 });
  await a.seen.until(open);
  const heard = [];
  let last = 0;
  p.app.who("wall.1", pages => { const { about } = pages.find(x => x.n === 2); if (about !== last) heard.push("is " + (last = about)); });
  p.app.listen("wall.1.hello", d => heard.push("said " + d));
  await settled();
  for (const n of [1, 2, 3]) {
    a.p.app.here("wall.1", n);
    a.p.app.send("wall.1.hello", n);
  }
  await settled();
  assert.deepEqual(heard, ["is 1", "said 1", "is 2", "said 2", "is 3", "said 3"]);
});

test("a hidden page that lost its connection leaves its place to the page that is shown", async () => {
  const server = names(), { seen, at } = await screen(server), of = newBrowser(), a = await phone(server, at, { of });
  await a.seen.until(open);
  const { id } = a.seen.you;
  a.p.show(false);
  for (const s of a.p.sockets) s.cut();
  const b = await phone(server, at, { of });
  await b.seen.until(open);
  await new Promise(r => setTimeout(r, 400)); // the first page would have connected again by now
  assert.deepEqual([b.seen.status, b.seen.you.id, a.seen.status, seen.pages.length], ["open", id, "connecting", 2]);
});

test("an invitation is read as the page loads, and passes on nothing of the page that gives it", async () => {
  const server = names(), p = await page(server, { at: OWN + "&view=map" });
  const { link } = await linkOf(p, "wall.1", p.location.href);
  assert.match(hashOf(link), /^#view=map&webapps\.join=/);
  const a = await page(server, { at: "pad.html" + hashOf(link) });
  const its = await linkOf(a, "its", a.location.href);
  assert.deepEqual(new URLSearchParams(hashOf(its.link).slice(1)).getAll("webapps.join").length, 1, "nor the one it came by");
  a.location.hash = "#/route";
  a.app.here(a.app.invited);
  await watch(p, "wall.1").until(w => w.pages.length === 1);
});

test("a namespace has one invitation, to any of the app's pages, which ends with the last that gives it", async () => {
  const server = names(), p = await page(server, { at: OWN }), pad = await linkOf(p), board = await linkOf(p, "wall.1", "board.html");
  assert.equal(board.link, pad.link.replace("pad.html", "board.html"));
  const off = () => p.sockets[0].asked.filter(a => a.do === "invite" && a.off).length;
  pad.stop();
  await settled();
  assert.equal(off(), 0);
  board.stop();
  await settled();
  assert.equal(off(), 1);
});

test("a browser that stores nothing, or has no locks, still has its place while the page is there", async () => {
  const server = names(), off = { getItem() { throw new Error("off"); }, setItem() { throw new Error("off"); } };
  const { seen, at } = await screen(server);
  const a = await phone(server, at, { tab: off, of: { ...newBrowser(), storage: off, locks: { of: () => undefined, drop() {} } } });
  await a.seen.until(open);
  const { id } = a.seen.you;
  a.p.show(false);
  for (const s of a.p.sockets) s.cut();
  a.p.show(true);
  await a.seen.until(w => w.status === "connecting");
  await a.seen.until(open);
  assert.equal(a.seen.you.id, id);
  await settled();
  assert.equal(seen.pages.length, 2);
  // The same page twice, as in a tab that was copied: the one that came first goes on as a new one.
  const of = { ...newBrowser(), locks: { of: () => undefined, drop() {} } }, b = await phone(server, at, { of });
  await b.seen.until(open);
  const was = b.seen.you.id, c = await phone(server, at, { of });
  await c.seen.until(open);
  await b.seen.until(w => open(w) && w.you.id !== was);
  assert.equal(c.seen.you.id, was);
});

test("many pages that change what they say all the time stay within what an app may send", async () => {
  const server = names(), { seen, at } = await screen(server), pads = [];
  for (let i = 0; i < 11; i++) {
    const a = await phone(server, at);
    await a.seen.until(open);
    pads.push(a.p);
  }
  await seen.until(w => w.pages.length === 12);
  const said = () => server.sockets.flatMap(s => s.asked).filter(a => a.do === "here").length;
  const before = said(), began = Date.now();
  let n = 0;
  while (Date.now() - began < 300) {
    n++;
    for (const [i, p] of pads.entries()) p.app.here("wall.1", { i, n });
    await new Promise(r => setTimeout(r, 2));
  }
  const changes = said() - before;
  assert.ok(changes * 13 / (Date.now() - began) * 1000 < 8192, `${changes} changes`);
  await seen.until(w => w.pages.slice(1).every(x => x.about?.n === n), "the latest");
});

// ---------------------------------------------------------- document ---

/** The shell's side of the document, as state.go keeps it, and of the folders and outside addresses. */
function shellOf() {
  const s = { text: "null", rev: 1, puts: 0, gets: 0, files: new Map(), asked: [] };
  s.tag = () => `"${s.rev}"`;
  s.save = (text) => { s.text = text; s.rev++; };
  s.fetch = async (url, init = {}) => {
    const headers = new Headers(init.headers), path = url.pathname, q = url.searchParams;
    assert.equal(init.redirect, "error");
    if (headers.get("Authorization") !== "Bearer t0k3n") return Response.json({ error: "who?" }, { status: 401 });
    s.asked.push([init.method ?? "GET", path + url.search]);
    if (path === "/shell/apps/demo/state") {
      if (init.method !== "PUT") {
        s.gets++;
        return new Response(s.text, { headers: { ETag: s.tag() } });
      }
      await s.before?.();
      if (headers.get("If-Match") !== s.tag()) return Response.json({ error: "stale" }, { status: 412 });
      if (s.full) return Response.json({ error: "The disk is nearly full." }, { status: 500 });
      s.puts++;
      s.save(init.body);
      return new Response(null, { status: 204, headers: { ETag: s.tag() } });
    }
    if (path === "/shell/apps/demo/https/weather")
      return Response.json({ method: init.method, key: headers.get("X-Authorization"), body: init.body ?? null }, { status: 418 });
    if (path === "/shell/apps/demo/https/down")
      return Response.json({ error: "couldn't reach the service" }, { status: 502, headers: { "X-Webapps-Shell": "refused" } });
    if (path === "/shell/apps/demo/https/big")
      return Response.json({ error: "at most 1 MiB" }, { status: 413, headers: { "X-Webapps-Shell": "refused" } });
    if (path === "/shell/apps/demo/https/other")
      return new Response("not in app.json", { status: 404, headers: { "X-Webapps-Shell": "refused" } });
    if (path === "/shell/folders/demo/my%20files") {
      const at = q.get("path");
      if (init.method === "DELETE") return s.files.size ? (s.files.clear(), new Response(null, { status: 204 })) : Response.json({ error: "no such folder" }, { status: 404 });
      if (q.get("op") === "write") return s.files.set(at, await new Response(init.body).text()), new Response(null, { status: 204 });
      if (q.get("op") === "read") return s.files.has(at) ? new Response(s.files.get(at)) : Response.json({ error: "not there" }, { status: 404 });
      return s.files.size ? Response.json([...s.files.keys()].map(name => ({ name, directory: false }))) : Response.json({ error: "no such folder" }, { status: 404 });
    }
    return Response.json({ error: "no" }, { status: 502 });
  };
  return s;
}

test("the document is {} at first, and a save goes over what another page saved, not away with it", async () => {
  const s = shellOf();
  const { app } = await page(null, { at: "#token=t0k3n", shell: s.fetch });
  assert.deepEqual(await app.load(), {});
  assert.deepEqual(await app.save({ best: 3 }), { best: 3 });
  assert.equal(s.text, '{"best":3}');
  // Another page saves between this one's reading and its saving.
  s.before = () => { s.before = null; s.save('{"best":9,"name":"Ada"}'); };
  const seen = [];
  const saved = await app.save((doc) => { seen.push(doc.best); doc.best = Math.max(doc.best, 7); });
  assert.deepEqual(seen, [3, 9]);
  assert.deepEqual(saved, { best: 9, name: "Ada" });
  assert.deepEqual(await app.save((doc) => ({ ...doc, name: "Bo" })), { best: 9, name: "Bo" });
  assert.deepEqual(await app.load(), { best: 9, name: "Bo" });
  // What a function that changes the document returns by the way is not the document.
  const invalid = (e) => e.code === "invalid";
  await assert.rejects(app.save((doc) => doc.best = 7), invalid);
  await assert.rejects(app.save((doc) => (doc.list = []).push(1)), invalid);
  assert.deepEqual(JSON.parse(s.text), { best: 9, name: "Bo" });
  assert.deepEqual(await app.save((doc) => { doc.best = 8; return doc; }), { best: 8, name: "Bo" });
  // The first to follow hears of it, also after a save.
  assert.deepEqual(await new Promise(r => app.follow(r)), { best: 8, name: "Bo" });
  // A value is the whole document, whatever another page saved.
  s.save('{"best":1}');
  await app.save([1, 2]);
  assert.equal(s.text, "[1,2]");
});

test("many saves at once keep their order and share requests, and one that fails is alone in it", async () => {
  const s = shellOf();
  const { app } = await page(null, { at: "#token=t0k3n", shell: s.fetch });
  const all = Array.from({ length: 100 }, (_, i) => app.save((doc) => { doc.list = [...(doc.list ?? []), i]; }));
  const bad = app.save(() => { throw new Error("mine"); }), none = app.save(undefined);
  const last = app.save(async (doc) => ({ ...doc, last: true }));
  await assert.rejects(bad, /mine/);
  await assert.rejects(none, (e) => e.code === "invalid");
  await Promise.all(all);
  const doc = await last;
  assert.deepEqual(doc.list, Array.from({ length: 100 }, (_, i) => i));
  assert.equal(doc.last, true);
  assert.ok(s.puts <= 2, `${s.puts} requests`);
  s.full = true;
  await assert.rejects(app.save({}), (e) => e.code === "refused" && e.message === "The disk is nearly full.");
  s.full = false;
  assert.deepEqual(await app.save({ again: 1 }), { again: 1 });
});

test("a page's token is the tab's: another of the app's pages has it, and it goes to no other origin", async () => {
  const s = shellOf(), of = newBrowser();
  const first = await page(null, { of, at: "#token=t0k3n", shell: s.fetch });
  await first.app.save({ a: 1 });
  const second = await page(null, { of, tab: first.tab, at: "more.html", shell: s.fetch });
  assert.deepEqual(await second.app.load(), { a: 1 });
  const r = await second.app.request("/shell/apps/demo/state");
  assert.equal(r.status, 200);
  await assert.rejects(second.app.request("https://elsewhere.example/"), (e) => e.code === "invalid");
  const lost = await page(null, { at: "#token=0ld", shell: s.fetch });
  await assert.rejects(lost.app.load(), (e) => e.code === "unavailable");
  const gone = await page(null, { at: "#token=t0k3n", shell: async () => { throw new TypeError("Failed to fetch"); } });
  await assert.rejects(gone.app.load(), (e) => e.code === "unavailable" && !/fetch/.test(e.message));
});

test("who follows after a failed read that nobody was left to wait for gets the document", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const s = shellOf();
  s.save('{"best":1}');
  let away = true;
  const { app } = await page(null, { at: "#token=t0k3n", shell: async (...a) => { if (away) throw new TypeError("Failed to fetch"); return s.fetch(...a); } });
  app.follow(() => assert.fail("no longer follows"))();
  await settled();
  t.mock.timers.tick(2000);
  await settled();
  away = false;
  const heard = [];
  app.follow(doc => heard.push(doc));
  await settled();
  assert.deepEqual(heard, [{ best: 1 }]);
});

test("without a token the document is this browser's own, and the rest isn't there", async () => {
  const of = newBrowser();
  const never = async () => assert.fail("no request");
  const one = await page(null, { of, shell: never }), two = await page(null, { of, shell: never });
  assert.deepEqual(await one.app.load(), {});
  const heard = [];
  let more;
  two.app.follow((doc) => { heard.push(doc); more?.(); });
  while (heard.length < 1) await new Promise(r => { more = r; });
  await one.app.save({ best: 4 });
  two.stored("webapps.document");
  while (heard.length < 2) await new Promise(r => { more = r; });
  assert.deepEqual(heard, [{}, { best: 4 }]);
  assert.deepEqual(await two.app.save((doc) => { doc.best++; }), { best: 5 });
  assert.deepEqual(heard.at(-1), { best: 5 }, "its own save too");
  assert.deepEqual(await one.app.save((doc) => { doc.best++; }), { best: 6 }, "over the other window's");
  await assert.rejects(one.app.folder("x").list(), (e) => e.code === "unavailable");
  await assert.rejects(one.app.outside("weather"), (e) => e.code === "unavailable");
});

test("an app the device keeps has no document while the computer is away, and what an invitation opened there has its own", async () => {
  const of = newBrowser(), never = async () => assert.fail("no request");
  const [, prefix] = /const STORED = "([^"]+)"/.exec(readFileSync(join(built, "keep-worker.js"), "utf8"));
  of.kept.push(prefix + "1a2b");
  const { app } = await page(null, { of, shell: never });
  await assert.rejects(app.load(), (e) => e.code === "unavailable");
  await assert.rejects(app.save({ best: 4 }), (e) => e.code === "unavailable");
  assert.equal(of.storage.getItem("webapps.document"), null);
  const phone = await page(null, { of, at: "phone.html#webapps.join=wall.1:s", shell: never });
  assert.deepEqual(await phone.app.save({ name: "Kari" }), { name: "Kari" });
  // Not even in a tab that has the app's token.
  const tab = new Storage();
  tab.setItem("webapps.token", '"t0k3n"');
  const same = await page(null, { of, tab, at: "phone.html#webapps.join=wall.1:s", shell: never });
  assert.deepEqual(await same.app.load(), { name: "Kari" });
});

test("folders and outside addresses are asked for by name", async () => {
  const s = shellOf();
  const { app } = await page(null, { at: "#token=t0k3n", shell: s.fetch });
  const files = app.folder("my files");
  assert.deepEqual(await files.list(), []);
  assert.equal(await files.read("a/b.txt"), null);
  await files.remove();
  await files.write("a/b.txt", "hello");
  assert.deepEqual(await files.list(), [{ name: "a/b.txt", directory: false }]);
  assert.equal(await (await files.read("a/b.txt")).text(), "hello");
  await files.remove();
  assert.equal(await files.read("a/b.txt"), null);

  let r = await app.outside("weather", { headers: { Authorization: "Bearer theirs" } });
  assert.equal(r.status, 418, "the service's own answer");
  assert.deepEqual(await r.json(), { method: "GET", key: "Bearer theirs", body: null });
  r = await app.outside("weather", { body: "{}" });
  assert.deepEqual(await r.json(), { method: "POST", key: null, body: "{}" });
  await assert.rejects(app.outside("down"), (e) => e.code === "refused");
  await assert.rejects(app.outside("big", { body: "x" }), (e) => e.code === "limit");
  await assert.rejects(app.outside("other"), (e) => e.code === "refused" && e.message === "not in app.json");
});
