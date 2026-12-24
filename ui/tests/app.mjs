// The module most apps import, as the pages of one app have it: each page here has its own tab, sockets and visibility, a
// browser's pages share what it keeps, and all meet in rooms kept as internal/rooms keeps them.
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test, { after } from "node:test";
import { fileURLToPath, pathToFileURL } from "node:url";

const built = fileURLToPath(new URL("../../internal/shell/page/js/", import.meta.url));
const FILES = ["app.js", "rooms.js", "qr.js", "operations.js", "mlkem.js"].map(f => [f, readFileSync(join(built, f), "utf8")]);
const NAMES = ["document", "location", "navigator", "sessionStorage", "localStorage", "addEventListener", "removeEventListener", "WebSocket", "fetch",
  "setTimeout", "setInterval", "caches"];
const folder = mkdtempSync(join(tmpdir(), "app-"));
const pages = globalThis.pages = [];
after(() => {
  for (const p of pages) p.close();
  rmSync(folder, { recursive: true, force: true });
});

const PATH = "/apps/demo/";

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

const newBrowser = () => ({ storage: new Storage(), locks: new Locks(), pages: new Set(), kept: [] });

/** A page of the app: its module, and what a browser does to it. */
async function page(server, { of = newBrowser(), at = "", tab = new Storage(), shell } = {}) {
  const n = pages.length, events = new EventTarget(), doc = new EventTarget(), sockets = new Set();
  const href = new URL(at, "http://demo.localhost:4721" + PATH);
  const timers = new Set();
  let closed = false;
  const timed = (start) => (fn, ms) => {
    if (closed) return;
    const timer = start(fn, ms);
    timers.add(timer);
    return timer;
  };
  const me = {
    tab, of, sockets,
    document: Object.assign(doc, { hidden: false }),
    location: href,
    navigator: { locks: of.locks.of(n) },
    sessionStorage: tab,
    localStorage: of.storage,
    caches: { keys: async () => of.kept },
    addEventListener: (type, fn) => events.addEventListener(type, fn),
    removeEventListener: (type, fn) => events.removeEventListener(type, fn),
    fetch: (url, init) => shell(new URL(url, href), init),
    setTimeout: timed(setTimeout),
    setInterval: timed(setInterval),
    WebSocket: class extends Socket { constructor(url, protocol) { super(server, url, protocol); sockets.add(this); } },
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
      of.pages.delete(me);
      for (const s of sockets) s.drop();
      of.locks.drop(n);
    },
  };
  of.pages.add(me);
  pages.push(me);
  const dir = join(folder, String(n));
  mkdirSync(dir);
  writeFileSync(join(dir, "package.json"), '{"type":"module"}');
  for (const [name, text] of FILES) writeFileSync(join(dir, name), `const { ${NAMES.join(", ")} } = globalThis.pages[${n}];\n${text}`);
  me.app = await import(pathToFileURL(join(dir, "app.js")).href);
  return me;
}

/** A page's socket to the rooms. */
class Socket {
  static CONNECTING = 0;
  static OPEN = 1;
  static CLOSED = 3;
  readyState = 0;
  bufferedAmount = 0;
  constructor(server, url, protocol) {
    assert.equal(url, "ws://demo.localhost:4721/.webapps/rooms");
    assert.equal(protocol, "webapps.rooms.v1");
    this.server = server;
    queueMicrotask(() => {
      if (server.away) return this.drop();
      this.readyState = 1;
      this.onopen?.();
    });
  }
  send(data) {
    this.server.wire.push(data);
    queueMicrotask(() => { if (this.readyState === 1) this.server.heard(this, data); });
  }
  give(data) {
    queueMicrotask(() => { if (this.readyState === 1) this.onmessage?.({ data: typeof data === "string" ? data : data.slice().buffer }); });
  }
  close() { this.drop(1000); }
  drop(code = 1006, reason = "") {
    if (this.readyState === 3) return;
    this.readyState = 3;
    this.server.left(this);
    queueMicrotask(() => this.onclose?.({ code, reason }));
  }
}

/** The rooms, as internal/rooms keeps them. */
class Server {
  rooms = new Map();
  wire = []; // all that pages sent
  asked = []; // the types, in order
  away = false;
  #n = 0;
  #secret = (what) => `${what}${(++this.#n).toString().padStart(3, "0")}`;
  #say(ws, type, data, more = {}) { ws.give(JSON.stringify({ specversion: "1.0", type, source: PATH.slice(0, -1) + "/rooms", id: this.#secret("e"), data, ...more })); }
  #all(r, type, data, more) { for (const m of r.members.values()) if (m.ws) this.#say(m.ws, type, data, more); }
  #view = (m) => ({ n: m.n, name: "", observer: m.observer || undefined, connected: !!m.ws, state: m.state });
  #list = (r) => ({ members: [...r.members.values()].sort((a, b) => a.n - b.n).map(this.#view), leader: r.leader });

  heard(ws, data) {
    if (typeof data !== "string") {
      const [channel, to, flags] = data, r = ws.me?.room;
      const out = new Uint8Array(data);
      out[1] = ws.me.n;
      assert.ok(flags === 0 || flags === 1);
      for (const m of r.members.values()) if (m.ws && m !== ws.me && (!to || m.n === to)) m.ws.give(out);
      return void channel;
    }
    const e = JSON.parse(data), d = e.data ?? {};
    this.asked.push(e.type);
    const answer = (type, more) => this.#say(ws, type, more, { inreplyto: e.id });
    const refuse = (code) => answer("webapps.room.error", { code, message: code });
    const me = ws.me, r = me?.room;
    switch (e.type) {
      case "webapps.room.open": {
        assert.deepEqual(d, { participants: 1, observers: 252, grace: 1200 });
        const room = { id: this.#secret("room"), owner: this.#secret("owner"), invite: this.#secret("invite"), observers: d.observers, members: new Map(), leader: 0 };
        this.rooms.set(room.id, room);
        return answer("webapps.room.opened", { room: room.id, owner: room.owner, invite: room.invite, code: "" });
      }
      case "webapps.room.join": {
        const room = this.rooms.get(d.room);
        assert.ok(!("key" in d), "the key stays with the page");
        if (!room) return refuse("gone");
        let m;
        if (d.resume) {
          m = [...room.members.values()].find(x => x.resume === d.resume);
          if (!m) return refuse("expired");
        } else {
          if (d.invite !== room.invite && d.owner !== room.owner) return refuse("forbidden");
          const observer = !!d.observer || [...room.members.values()].some(x => !x.observer);
          if (observer && [...room.members.values()].filter(x => x.observer).length >= room.observers) return refuse("full");
          let n = 1;
          while (room.members.has(n)) n++;
          m = { n, observer, resume: this.#secret("resume"), room };
          room.members.set(n, m);
        }
        const old = m.ws;
        m.ws = ws;
        ws.me = m;
        if (old) {
          old.me = null;
          old.drop(4001, "connected again");
        }
        if (!m.observer) room.leader = m.n;
        answer("webapps.room.welcome", { room: room.id, code: "", meta: null, resume: m.resume, you: this.#view(m), ...this.#list(room) });
        return this.#all(room, "webapps.room.members", this.#list(room));
      }
      case "webapps.room.state":
        assert.ok(data.length < 8 << 10, "within what the rooms take");
        me.state = d;
        return this.#all(r, "webapps.room.state", d, { from: me.n });
      case "webapps.room.send":
        for (const m of r.members.values())
          if (m.ws && m !== me && (e.to === undefined || String(m.n) === e.to)) this.#say(m.ws, "webapps.room.message", d, { from: me.n, to: e.to ?? "all" });
        return;
      case "webapps.room.leave":
        r.members.delete(me.n);
        ws.me = null;
        answer("webapps.room.ok");
        return this.#all(r, "webapps.room.members", this.#list(r));
      case "webapps.room.close":
        if (this.rooms.get(d.room)?.owner !== d.owner) return refuse("forbidden");
        answer("webapps.room.ok");
        return this.end(d.room);
      case "webapps.time":
        return this.silent || answer("webapps.time", { time: Date.now() });
      default:
        assert.fail(e.type);
    }
  }
  left(ws) {
    const m = ws.me;
    ws.me = null;
    if (!m) return;
    m.ws = null;
    this.#all(m.room, "webapps.room.members", this.#list(m.room));
  }
  /** Lets go of a member who was away for longer than its place is kept. */
  lapse(room, n) {
    this.rooms.get(room).members.delete(n);
    this.#all(this.rooms.get(room), "webapps.room.members", this.#list(this.rooms.get(room)));
  }
  end(room) {
    const r = this.rooms.get(room);
    this.rooms.delete(room);
    this.#all(r, "webapps.room.closed", { reason: "closed" });
    for (const m of r.members.values()) {
      const ws = m.ws;
      m.ws = null;
      if (!ws) continue;
      ws.me = null;
      setImmediate(() => ws.drop(4002, "closed"));
    }
  }
}

/** Resolves once is holds, looked at with each change of the room. */
function until(room, is) {
  if (is()) return Promise.resolve();
  return new Promise(resolve => {
    const stop = room.on("change", () => {
      if (!is()) return;
      stop();
      resolve();
    });
  });
}
const next = (room) => new Promise(resolve => { const stop = room.on("message", m => { stop(); resolve(m); }); });
/** The next link an invitation gives. */
function linkOf(room, to = "pad.html") {
  return new Promise(resolve => {
    const stop = room.invite(to, (link, picture) => queueMicrotask(() => { stop(); resolve({ link, picture }); }));
  });
}
const hashOf = (link) => new URL(link).hash;
const reach = async (url) => url.pathname === "/.webapps/reach" ? Response.json({ app: "https://demo.example" }) : new Response("", { status: 404 });

/** A screen that is open for phones, and what their address has. */
async function screen(server, o = {}) {
  const host = await page(server, { shell: reach, ...o.page });
  const room = host.app.room(o.guests ? { guests: o.guests } : undefined);
  await until(room, () => room.status === "open");
  const { link, picture } = await linkOf(room);
  return { host, room, link, picture, at: "pad.html" + hashOf(link) };
}
async function phone(server, at, o = {}) {
  const p = await page(server, { at, ...o });
  return { ...p, page: p, room: p.app.room() };
}

// ------------------------------------------------------------- rooms ---

test("phones that scan are guests by number, and each side has the other's state and messages", async () => {
  const server = new Server();
  const { room, link, picture, at } = await screen(server);
  assert.equal(room.you, room.host);
  assert.deepEqual([room.host.n, room.host.connected, room.guests.length], [0, true, 0]);
  assert.match(link, /^https:\/\/demo\.example\/apps\/demo\/pad\.html#webapps\.join=/);
  assert.match(picture, /^data:image\/svg\+xml/);

  const a = await phone(server, at);
  assert.deepEqual([a.room.status, a.room.you, a.room.host.connected], ["connecting", null, false], "there at once");
  await until(a.room, () => a.room.status === "open");
  const b = await phone(server, at);
  await until(b.room, () => b.room.status === "open");
  assert.deepEqual([a.room.you.n, b.room.you.n], [1, 2]);
  await until(room, () => room.guests.length === 2 && room.guests.every(g => g.connected));
  assert.deepEqual(room.guests.map(g => [g.n, g.state]), [[1, null], [2, null]]);

  a.room.state({ forward: true });
  await until(room, () => room.guests[0].state?.forward === true);
  assert.equal(room.guests[1].state, null);
  room.state({ left: 90 });
  await until(b.room, () => b.room.host.state?.left === 90);
  await until(b.room, () => b.room.guests[0].state?.forward === true);

  let heard = next(room);
  assert.equal(b.room.send("horn", { to: 0 }), true);
  assert.deepEqual(await heard, { from: 2, data: "horn" });
  heard = next(a.room);
  assert.equal(room.send({ crash: 1 }, { to: 1 }), true);
  assert.deepEqual(await heard, { from: 0, data: { crash: 1 } });
  heard = Promise.all([next(a.room), next(b.room)]);
  assert.equal(room.send([1, 2]), true);
  assert.deepEqual(await heard, [{ from: 0, data: [1, 2] }, { from: 0, data: [1, 2] }]);
  heard = next(room);
  a.room.send(new Uint8Array([1, 2, 3]), { to: 0 });
  assert.deepEqual((await heard).data, new Uint8Array([1, 2, 3]));
  heard = next(room);
  const long = { text: "x".repeat(200_000) };
  a.room.send(long, { to: 0 });
  assert.deepEqual((await heard).data, long, "JSON too long for a message of the rooms");
  heard = next(room);
  assert.equal(a.room.send({ x: 1 }, { to: 0, droppable: true }), true);
  assert.deepEqual((await heard).data, { x: 1 });
  assert.equal(room.send("to nobody", { to: 3 }), false);

  const sent = server.wire.map(d => typeof d === "string" ? d : new TextDecoder("latin1").decode(d)).join("\n");
  for (const word of ["forward", "horn", "crash", "left", "xxxxxxxx", at.split(".").at(-1)]) assert.ok(!sent.includes(word), `the rooms can read ${word}`);
});

test("a page that is loaded again has the same place, and what it gave before is gone", async () => {
  const server = new Server();
  const { host, room, at } = await screen(server);
  const a = await phone(server, at), b = await phone(server, at);
  await Promise.all([a, b].map(p => until(p.room, () => p.room.status === "open")));
  const [first, second] = a.room.you.n === 1 ? [a, b] : [b, a];
  first.room.state({ forward: true });
  await until(room, () => room.guests[0].state?.forward === true);

  first.page.close();
  await until(room, () => !room.guests[0].connected);
  assert.deepEqual(room.guests[0].state, { forward: true }, "what it gave last");
  assert.equal(room.guests.length, 2);
  const again = await phone(server, at, { of: first.of, tab: first.tab });
  await until(again.room, () => again.room.status === "open");
  assert.equal(again.room.you.n, 1);
  await until(room, () => room.guests[0].connected && room.guests[0].state === null);

  // The screen too: the same room, so the phones stay, and by the same numbers.
  host.close();
  await until(second.room, () => !second.room.host.connected);
  assert.equal(second.room.status, "open");
  const back = await page(server, { of: host.of, tab: host.tab, shell: reach });
  const same = back.app.room();
  await until(same, () => same.guests.length === 2 && same.guests.every(g => g.connected));
  assert.deepEqual(same.guests.map(g => g.n), [1, 2]);
  await until(second.room, () => second.room.host.connected);
  assert.equal(server.rooms.size, 1);
  second.room.state("here");
  await until(same, () => same.guests[1].state === "here");

  // In another tab of the browser as well, once this one is gone.
  back.close();
  const other = await page(server, { of: host.of, shell: reach });
  const third = other.app.room();
  await until(third, () => third.guests.length === 2 && third.guests[1].connected);
  assert.equal(server.rooms.size, 1);
  assert.equal(third.guests[1].state, "here");
});

test("a phone that scans again goes on in the page that is shown, and two windows side by side are two guests", async () => {
  const server = new Server();
  const { room, at } = await screen(server);
  const of = newBrowser();
  const old = await phone(server, at, { of });
  await until(old.room, () => old.room.status === "open");
  old.page.show(false);
  const now = await phone(server, at, { of });
  await until(now.room, () => now.room.status === "open");
  assert.equal(now.room.you.n, 1);
  await until(old.room, () => old.room.status === "connecting");
  assert.equal(room.guests.length, 1);

  // Back in the first tab, it is that one's again.
  now.page.show(false);
  old.page.show(true);
  await until(old.room, () => old.room.status === "open");
  assert.equal(old.room.you.n, 1);
  await until(now.room, () => now.room.status === "connecting");

  // Shown together, each has a place.
  now.page.show(true);
  await until(now.room, () => now.room.status === "open");
  assert.deepEqual([old.room.you.n, now.room.you.n], [1, 2]);
  await until(room, () => room.guests.length === 2 && room.guests.every(g => g.connected));
});

test("when all places are taken a guest waits, and gets that of one who left or was away for long", async (t) => {
  const server = new Server();
  const { room, at } = await screen(server, { guests: 2 });
  const a = await phone(server, at);
  await until(a.room, () => a.room.status === "open");
  const b = await phone(server, at);
  await until(b.room, () => b.room.status === "open");
  const c = await phone(server, at);
  await until(c.room, () => c.room.status === "full");
  assert.equal(c.room.you, null);
  assert.equal(c.room.send("hello"), false);
  assert.equal(room.guests.length, 2);

  a.room.leave();
  assert.equal(a.room.status, "ended");
  await until(c.room, () => c.room.status === "open");
  assert.equal(c.room.you.n, 1);
  assert.deepEqual(room.guests.map(g => g.n), [1, 2]);

  // One who only went away keeps its place at first.
  const d = await phone(server, at);
  await until(d.room, () => d.room.status === "full");
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: Date.now() });
  b.page.close();
  await until(room, () => !room.guests[1].connected);
  t.mock.timers.tick(20_000);
  assert.equal(d.room.status, "full");
  t.mock.timers.tick(11_000);
  await until(d.room, () => d.room.status === "open");
  assert.equal(d.room.you.n, 2);
  t.mock.timers.reset();

  // And then waits itself, with nobody away.
  const e = await phone(server, at, { of: b.of, tab: b.tab });
  await until(e.room, () => e.room.status === "full");
});

test("a page that lost its connection reaches nobody, and is back with what it gave meanwhile", async () => {
  const server = new Server();
  const { host, room, at } = await screen(server);
  const a = await phone(server, at);
  await until(a.room, () => a.room.status === "open");
  a.room.state({ forward: true });
  await until(room, () => room.guests[0].state?.forward === true);

  for (const s of host.sockets) s.drop();
  await until(room, () => room.status === "connecting");
  assert.deepEqual([room.host.connected, room.guests.length, room.guests[0].connected], [false, 1, false]);
  assert.equal(room.send("lost"), false);
  room.state({ left: 12 });
  a.room.state({ forward: false });
  await until(room, () => room.status === "open" && room.guests[0].connected);
  assert.deepEqual(room.guests[0].state, { forward: false });
  await until(a.room, () => a.room.host.connected && a.room.host.state?.left === 12);
});

test("a phone that slept finds out that its connection is gone", async (t) => {
  const server = new Server();
  const { room, at } = await screen(server);
  const a = await phone(server, at);
  await until(a.room, () => a.room.status === "open");
  const before = a.sockets.size;
  a.page.show(false);
  t.mock.timers.enable({ apis: ["setTimeout"] });
  server.silent = true;
  a.page.show(true);
  while (server.asked.at(-1) !== "webapps.time") await new Promise(setImmediate);
  t.mock.timers.tick(4000);
  t.mock.timers.reset();
  await until(a.room, () => a.room.status === "connecting");
  await until(a.room, () => a.room.status === "open");
  assert.equal(a.sockets.size, before + 1);
  assert.equal(a.room.you.n, 1);
  await until(room, () => room.guests.length === 1 && room.guests[0].connected);
});

test("the room ends when its host leaves, and an invitation to it no longer works", async () => {
  const server = new Server();
  const { host, room, at } = await screen(server);
  const a = await phone(server, at);
  await until(a.room, () => a.room.status === "open");
  room.leave();
  await until(a.room, () => a.room.status === "ended");
  assert.equal(server.rooms.size, 0);
  const late = await phone(server, at);
  await until(late.room, () => late.room.status === "ended");
  assert.equal((await phone(server, "pad.html#webapps.join=cut-off")).room.status, "connecting");

  // The screen opens another when it asks for one, and a phone that is given its link goes there.
  const other = host.app.room();
  assert.notEqual(other, room);
  assert.equal(host.app.room(), other, "one at a time");
  await until(other, () => other.status === "open");
  const { link } = await linkOf(other);
  assert.notEqual(hashOf(link), hashOf(at.replace("pad.html", "http://x/")));
  const b = await phone(server, at.replace(/room\d+/, "room000"));
  await until(b.room, () => b.room.status === "ended");
  const c = await phone(server, "pad.html" + hashOf(link));
  await until(c.room, () => c.room.status === "open");
});

test("a page whose address gets another invitation goes to that room", async () => {
  const server = new Server();
  const one = await screen(server), two = await screen(server);
  const a = await phone(server, one.at);
  await until(a.room, () => a.room.status === "open");
  await until(one.room, () => one.room.guests.length === 1);
  a.page.go(hashOf(two.link));
  await until(two.room, () => two.room.guests.length === 1 && two.room.guests[0].connected);
  await until(a.room, () => a.room.status === "open");
  await until(one.room, () => !one.room.guests[0].connected);
});

test("a host whose room ended opens another, and offers its link", async () => {
  const server = new Server();
  const { room, link } = await screen(server);
  const links = [];
  let more;
  room.invite("pad.html", (l) => { links.push(l); more?.(); });
  while (!links.length) await new Promise(r => { more = r; });
  assert.equal(links[0], link);
  server.end([...server.rooms.keys()][0]);
  while (links.length < 2) await new Promise(r => { more = r; });
  assert.notEqual(links[1], link);
  await until(room, () => room.status === "open");
});

test("a host that was away for longer than its place is kept is the host again", async () => {
  const server = new Server();
  const { host, room, at } = await screen(server);
  const a = await phone(server, at);
  await until(a.room, () => a.room.status === "open");
  const id = [...server.rooms.keys()][0];
  host.close();
  await until(a.room, () => !a.room.host.connected);
  server.lapse(id, 1);
  const back = await page(server, { of: host.of, tab: host.tab, shell: reach });
  const same = back.app.room();
  await until(same, () => same.guests.length === 1 && same.guests[0].connected);
  assert.deepEqual([...server.rooms.keys()], [id]);
  await until(a.room, () => a.room.host.connected && a.room.status === "open");
  let heard = next(same);
  a.room.send("still", { to: 0 });
  assert.deepEqual(await heard, { from: 1, data: "still" });
  void room;
});

test("a state and a message have limits, and are JSON or bytes", async () => {
  const server = new Server();
  const { room } = await screen(server);
  const code = (c) => (e) => e.code === c;
  assert.throws(() => room.state("x".repeat(4096)), code("limit"));
  assert.throws(() => room.state(undefined), code("invalid"));
  assert.throws(() => room.send(() => {}), code("invalid"));
  assert.throws(() => room.send(new Uint8Array((4 << 20) + 1)), code("limit"));
  assert.throws(() => room.invite("https://elsewhere.example/", () => {}), code("invalid"));
  await settled();
  const before = server.wire.length;
  room.state({ a: 1 });
  await until(room, () => room.host.state?.a === 1);
  room.state({ a: 1 });
  while (server.wire.length === before) await new Promise(setImmediate);
  await settled();
  assert.equal(server.wire.length, before + 1, "the same state again isn't sent");
});

test("a page with no connection says so, and gets one when it can", async () => {
  const server = new Server();
  server.away = true;
  const host = await page(server, { shell: reach });
  const room = host.app.room();
  await until(room, () => host.sockets.size === 1 && room.status === "connecting");
  server.away = false;
  await until(room, () => room.status === "open");
});

const settled = async () => { for (let i = 0; i < 20; i++) await new Promise(setImmediate); };

test("what the host sends as soon as it sees a guest reaches it, also at its first visit", async () => {
  const server = new Server();
  const { room, at } = await screen(server);
  room.on("change", () => { if (room.guests[0]?.connected && !room.sent) room.sent = room.send("map", { to: 1 }); });
  const p = await page(server, { at }), pad = p.app.room();
  assert.deepEqual(await next(pad), { from: 0, data: "map" });
});

test("a room opened after an earlier one was found over is this window's own", async () => {
  const server = new Server(), of = newBrowser();
  const old = await screen(server, { page: { of } });
  old.host.close();
  server.rooms.clear();
  const one = await page(server, { of, shell: reach }), first = one.app.room();
  await until(first, () => first.status === "open");
  await settled();
  const two = await page(server, { of, shell: reach }), second = two.app.room();
  await until(second, () => second.status === "open");
  await settled();
  assert.equal(server.rooms.size, 2);
  assert.equal(first.status, "open");
});

test("a hidden page that lost its connection leaves its place to the page that is shown", async () => {
  const server = new Server();
  const { room, at } = await screen(server);
  const of = newBrowser(), a = await phone(server, at, { of });
  await until(a.room, () => a.room.status === "open");
  a.page.show(false);
  for (const s of a.sockets) s.drop();
  const b = await phone(server, at, { of });
  await until(b.room, () => b.room.status === "open");
  await new Promise(r => setTimeout(r, 400)); // the first page would have connected again by now
  assert.deepEqual([b.room.status, b.room.you.n, a.room.status, room.guests.length], ["open", 1, "connecting", 1]);
});

test("a host that leaves while it has no connection still ends the room, and offers its link no more", async () => {
  const server = new Server();
  const { host, room, at } = await screen(server);
  const a = await phone(server, at);
  await until(a.room, () => a.room.status === "open");
  const links = [];
  room.invite("pad.html", l => links.push(l));
  await settled();
  const had = links.length;
  for (const s of host.sockets) s.drop();
  await until(room, () => room.status === "connecting");
  room.leave();
  const other = host.app.room();
  await until(a.room, () => a.room.status === "ended");
  await until(other, () => other.status === "open");
  assert.equal(server.rooms.size, 1);
  assert.equal(links.length, had);

  // One that left before it was in the room gives its number back.
  const { link } = await linkOf(other);
  const b = await phone(server, "pad.html" + hashOf(link));
  b.room.leave();
  const again = b.page.app.room();
  await until(again, () => again.status === "open");
  await until(other, () => other.guests.length === 1);
  assert.equal(again.you.n, 1);
});

test("an invitation is read as the page loads, and passes on nothing of the page that gives it", async () => {
  const server = new Server();
  const host = await page(server, { at: "#token=t0k3n&view=map", shell: reach }), room = host.app.room();
  await until(room, () => room.status === "open");
  const { link } = await linkOf(room, host.location.href);
  assert.match(hashOf(link), /^#view=map&webapps\.join=/);
  const p = await page(server, { at: "pad.html" + hashOf(link) });
  p.location.hash = "#/route";
  const pad = p.app.room();
  await until(pad, () => pad.status === "open");
  assert.equal(room.guests.length, 1);
});

test("a browser that stores nothing still has its place while the page is there", async () => {
  const server = new Server(), off = { getItem() { throw new Error("off"); }, setItem() { throw new Error("off"); } };
  const { room, at } = await screen(server);
  const a = await phone(server, at, { tab: off, of: { ...newBrowser(), storage: off } });
  await until(a.room, () => a.room.status === "open");
  a.page.show(false);
  for (const s of a.sockets) s.drop();
  a.page.show(true);
  await until(a.room, () => a.room.status === "open");
  assert.equal(a.room.you.n, 1);
  assert.equal(room.guests.length, 1);
});

test("many pages that give states all the time stay within what an app's rooms carry", async () => {
  const server = new Server();
  const { room, at } = await screen(server);
  const pads = [];
  for (let i = 0; i < 11; i++) {
    const p = await phone(server, at);
    await until(p.room, () => p.room.status === "open");
    pads.push(p.room);
  }
  await until(room, () => room.guests.length === 11);
  const before = server.asked.length, began = Date.now();
  let n = 0;
  while (Date.now() - began < 300) {
    n++;
    for (const [i, p] of pads.entries()) p.state({ i, n });
    await new Promise(r => setTimeout(r, 2));
  }
  const states = server.asked.slice(before).filter(type => type === "webapps.room.state").length;
  assert.ok(states * 13 / (Date.now() - began) * 1000 < 8192, `${states} states`);
  await until(room, () => room.guests.every((g, i) => g.state?.n === n), "the latest");
  assert.throws(() => room.send(new Uint8Array(4 << 20)), (e) => e.code === "limit");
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
  const phone = await page(null, { of, at: "phone.html#webapps.join=r.i.k", shell: never });
  assert.deepEqual(await phone.app.save({ name: "Kari" }), { name: "Kari" });
  // Not even in a tab that has the app's token.
  const tab = new Storage();
  tab.setItem("webapps.token", '"t0k3n"');
  const same = await page(null, { of, tab, at: "phone.html#webapps.join=r.i.k", shell: never });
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
