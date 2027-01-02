// A page's connection to its app's names, in the committed module: the stream it has where a WebSocket would bypass its
// worker, the links that open a page on another device, and what is sealed. app.mjs has what an app does with it.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import test from "node:test";
import { names, pageOf } from "./names-fixture.js";
import { settled } from "./settled.js";

const NAMES = "../../internal/shell/page/js/names.js";
const page = new URL("https://a" + "b".repeat(26) + ".example/apps/demo/"), plain = new URL("https://demo.example/apps/demo/");
const controller = { scriptURL: page.origin + "/sw-" + "a".repeat(43) + ".js" };
Object.defineProperty(navigator, "serviceWorker", { value: { controller: null } });
globalThis.location = plain;
const { Names, newKey, readKey, secret } = await import(NAMES + "?plain");
navigator.serviceWorker.controller = controller;
globalThis.location = page;
const inWorker = await import(NAMES);
const { invitedPage } = await import("../../internal/shell/page/js/layout.js");

/** What a connection tells, in the order it did: until resolves once it has told so many. */
function hears() {
  const told = [];
  let more = () => {};
  const tell = (what) => (...args) => { told.push([what, ...args]); more(); };
  return { told, got: tell("got"), who: (at, pages, now) => tell("who")(at, structuredClone([...pages.values()]), now?.id),
    refused: tell("refused"), lost: tell("lost"),
    async until(n) { while (told.length < n) await new Promise(resolve => { more = resolve; }); return told; } };
}

// ------------------------------------------------------------ stream ---

const key = Uint8Array.from({ length: 16 }, (_, i) => i);
const frame = (kind, data) => {
  const b = new Uint8Array(5 + data.length);
  b[0] = kind;
  new DataView(b.buffer).setUint32(1, data.length);
  b.set(data, 5);
  return b;
};
const said = (value) => frame(1, new TextEncoder().encode(JSON.stringify(value)));
const response = body => new Response(body, { headers: { "Content-Type": "application/octet-stream" } });
class NoSocket { constructor() { assert.fail("channel bypassed"); } }
const streamed = (h = hears()) => new inWorker.Names("wss://" + page.host + "/.webapps/names", h, NoSocket);

test("a page behind a worker handles arbitrary chunk boundaries and sends ordered, bounded batches", async t => {
  const posts = [];
  let stream, more = () => {};
  const until = async (n) => { while (posts.length < n) await new Promise(resolve => { more = resolve; }); };
  const body = new ReadableStream({ start(c) { stream = c; } });
  const fetch = t.mock.method(globalThis, "fetch", async (url, init) => {
    assert.equal(url, "/.webapps/names");
    assert.equal(init.credentials, "omit");
    assert.equal(init.mode, "same-origin");
    assert.equal(init.redirect, "error");
    if (!init.method) return response(body);
    assert.equal(init.method, "POST");
    const batch = init.body;
    assert.deepEqual(batch.slice(0, 16), key);
    assert.equal(new DataView(batch.buffer).getUint32(16), posts.length);
    posts.push(batch.subarray(20));
    more();
    return new Response(null, { status: 204 });
  });
  const h = hears(), c = streamed(h), start = c.start();
  for (const byte of frame(0, key)) stream.enqueue(Uint8Array.of(byte));
  await start;
  t.after(() => c.end());

  const from = Uint8Array.from({ length: 12 }, (_, i) => i + 1);
  const incoming = frame(2, [1, ...from, 1, 97, 4, 7]);
  stream.enqueue(incoming.slice(0, 7));
  stream.enqueue(incoming.slice(7));
  await h.until(1);
  assert.deepEqual(h.told, [["got", { name: "a", from: "AQIDBAUGBwgJCgsM", data: Uint8Array.of(4, 7), json: false, droppable: true, alone: false }]]);

  const time = c.ask("time");
  await until(1);
  assert.deepEqual(posts[0], said({ id: 1, do: "time" }));
  stream.enqueue(said({ re: 1, time: 5 }));
  assert.equal((await time).time, 5);
  stream.enqueue(frame(4, [])); // whether the page is still there
  await until(2);
  assert.deepEqual(posts[1], frame(4, []));

  await settled();
  for (let i = 0; i < 129; i++) assert.ok(c.send("a", Uint8Array.of(i)));
  await until(4);
  const none = Array(12).fill(0);
  assert.equal(posts[2].length, 128 * (5 + 14 + 1 + 1));
  assert.deepEqual(posts[2].slice(0, 21), frame(2, [0, ...none, 1, 97, 0]));
  assert.deepEqual(posts[3], frame(2, [0, ...none, 1, 97, 128]));
  stream.enqueue(frame(3, [0x0f, 0xa1, 65]));
  await h.until(2);
  assert.deepEqual(h.told[1], ["lost", 4001, "A"]);
  assert.equal(fetch.mock.callCount(), 5);
  assert.equal(c.buffered, 0);
});

test("a lost worker cannot send a batch outside the encrypted channel", async t => {
  let stream;
  const body = new ReadableStream({ start(c) { stream = c; } });
  const fetch = t.mock.method(globalThis, "fetch", async () => response(body));
  const h = hears(), c = streamed(h), start = c.start();
  stream.enqueue(frame(0, key));
  await start;
  t.after(() => { navigator.serviceWorker.controller = controller; });
  navigator.serviceWorker.controller = null;
  c.send("a", Uint8Array.of(1)); // only inside the channel
  await h.until(1);
  assert.deepEqual(h.told, [["lost", 1006, ""]]);
  await assert.rejects(streamed().start(), { code: "unreachable" });
  assert.equal(fetch.mock.callCount(), 1);
});

test("empty, truncated or oversized stream openings fail closed", async t => {
  const fetch = t.mock.method(globalThis, "fetch");
  for (const bad of [new Uint8Array(), frame(0, key).slice(0, -1), frame(2, key), Uint8Array.of(0, 255, 255, 255, 255)]) {
    fetch.mock.mockImplementationOnce(async () => response(bad));
    await assert.rejects(streamed().start(), { code: "unreachable" });
  }
});

// ------------------------------------------------------------- links ---

/** The module as a page at an address loads it, with no worker. The next test has the page back. */
async function at(t, href, as) {
  t.after(() => { globalThis.location = page; navigator.serviceWorker.controller = controller; });
  navigator.serviceWorker.controller = null;
  globalThis.location = new URL(href);
  return import(NAMES + "?" + as);
}

test("an app's invitation starts at Home with its whole private destination in the fragment", async t => {
  const home = "https://h" + "a".repeat(26) + ".example";
  const fetch = t.mock.method(globalThis, "fetch", async path => {
    assert.equal(path, "/.webapps/home");
    return new Response(home);
  });
  const href = page.href + "pad/?wall=private#webapps.join=wall.1:secret&to=1%2B2";
  const link = new URL(await inWorker.pageLink(href));
  assert.equal(link.origin, home);
  assert.equal(link.pathname, "/");
  assert.equal(link.search, "");
  const got = invitedPage(link.hash);
  assert.equal(got.app, "demo");
  assert.equal(got.page.href, href);
  for (const bad of [page.origin + "/apps/other/#a=1", "https://other.test/apps/demo/#a=1",
    page.href + "#token=private", page.href + "#launch=private", page.href]) await assert.rejects(inWorker.pageLink(bad));
  assert.equal(fetch.mock.callCount(), 1);
});

test("a local app ID that resembles a wrapped name keeps its links", async t => {
  const local = "http://a" + "b".repeat(26) + "." + "f".repeat(32) + ".localhost:4721/apps/demo/";
  const link = local + "#a=1";
  assert.equal(await (await at(t, local, "local")).pageLink(link), link);
  const offline = await at(t, page.href, "offline");
  await assert.rejects(offline.pageLink(page.href + "#a=1"), { code: "invalid" });
});

test("an app offers a page of its own, and is told its links however other devices reach the app", async t => {
  const { offer } = await at(t, "http://demo." + "f".repeat(32) + ".localhost:4721/apps/demo/", "offer");
  const { document: hadDocument, parent: hadParent, addEventListener: hadAdd, removeEventListener: hadRemove } = globalThis;
  t.after(() => Object.assign(globalThis, { document: hadDocument, parent: hadParent, addEventListener: hadAdd, removeEventListener: hadRemove, window: undefined }));
  const asked = [], answers = new Set(), shell = { postMessage: (data, to) => {
    assert.match(to, /^http:\/\/(127\.0\.0\.1|localhost|\[::1\])(:\d+)?$/, "only the shell's page is told");
    asked.push(data);
  } };
  Object.assign(globalThis, { document: { hidden: false }, window: {}, parent: shell,
    addEventListener: (_, f) => answers.add(f), removeEventListener: (_, f) => answers.delete(f) });
  t.mock.timers.enable({ apis: ["setInterval"] });
  let reach = { ways: [], ask: false };
  t.mock.method(globalThis, "fetch", async path => {
    assert.equal(path, "/.webapps/reach");
    if (!reach) throw new TypeError("offline");
    return Response.json(reach);
  });
  const told = [];
  let heard = Promise.withResolvers();
  const stop = offer("pad.html#to=1", links => { told.push(links); heard.resolve(); });
  const next = async (ways, ask = false, look = () => t.mock.timers.tick(3000)) => {
    reach = ways && { ways, ask };
    heard = Promise.withResolvers();
    look();
    await heard.promise;
    return told.at(-1).links;
  };
  await heard.promise;
  assert.deepEqual(told[0], { links: [] });
  const wifi = "http://192.0.2.7:47101", vpn = "http://198.51.100.7:47101";
  assert.deepEqual(await next([{ app: "https://192.0.2.7:47101" }]), ["https://192.0.2.7:47101/apps/demo/pad.html#to=1"]);
  assert.deepEqual(await next([{ app: wifi, welcome: "abc" }, { app: vpn, welcome: "abc" }]),
    [wifi + "/apps/demo/pad.html?webapps.welcome=abc#to=1", vpn + "/apps/demo/pad.html?webapps.welcome=abc#to=1"]);
  // Over HTTP the key that seals the socket goes in the fragment, which no request has.
  assert.deepEqual(await next([{ app: wifi, welcome: "abc", seal: "key" }]), [wifi + "/apps/demo/pad.html?webapps.welcome=abc#to=1&webapps.seal=key"]);
  await next([{ app: wifi, welcome: "abc" }]);
  // The app's front page is named: at its folder, the token it opens with takes the fragment's place.
  const front = [];
  heard = Promise.withResolvers();
  offer("?day=2#to=1", ({ links }) => { front.push(links[0]); heard.resolve(); });
  await heard.promise;
  assert.deepEqual(front, [wifi + "/apps/demo/index.html?day=2&webapps.welcome=abc#to=1"]);
  const app = "https://a" + "b".repeat(26) + ".example", home = "https://h" + "a".repeat(26) + ".example";
  const wrapped = new URL((await next([{ app, home }]))[0]);
  assert.equal(wrapped.origin, home);
  assert.equal(invitedPage(wrapped.hash).page.href, app + "/apps/demo/pad.html#to=1");
  // One that lets devices in through the hub: what does that is the page host's, and never the page's.
  const invited = new URL((await next([{ app, home, welcome: "c=CODE&h=hash&k=pin&n=gateway" }]))[0]);
  assert.match(invited.hash, /^#webapps\.open=[^&]+&webapps\.fragment=[^&]+&c=CODE&h=hash&k=pin&n=gateway$/);
  assert.equal(invitedPage(invited.hash).page.href, app + "/apps/demo/pad.html#to=1");
  assert.deepEqual(await next(null), []);

  // While the person could let devices in, the shell is asked once, and again only as the app has it asked.
  assert.deepEqual(asked, []);
  assert.deepEqual(await next([], true), []);
  assert.deepEqual(asked.filter(m => m.again), []);
  const before = asked.length;
  await next([{ app, home }], true);
  assert.equal(asked.length, before, "asked again by itself");
  told.at(-1).ask();
  assert.deepEqual(asked.at(-1), { type: "webapps.joining", again: true });
  // Answered, it looks at once. Nobody else's word counts.
  const answer = (source, data) => () => { for (const f of answers) f({ source, data }); };
  const joined = await next([{ app: wifi, welcome: "abc" }], false, () => {
    answer({}, { type: "webapps.joining" })();
    answer(shell, { type: "other" })();
    answer(shell, { type: "webapps.joining" })();
  });
  assert.deepEqual([joined, told.at(-1).ask], [[wifi + "/apps/demo/pad.html?webapps.welcome=abc#to=1"], undefined]);

  // It is told of what changes, and of nothing once it is stopped.
  const { length } = told;
  t.mock.timers.tick(3000);
  await settled();
  reach = { ways: [{ app: vpn }], ask: false };
  t.mock.timers.tick(3000);
  stop();
  await settled();
  assert.equal(told.length, length);
  assert.deepEqual(await new Promise(show => offer("https://elsewhere.example/#to=1", show)), { links: [] }, "another site's page");
});

test("a page at a public address offers its own", async t => {
  const { offer } = await at(t, plain.href, "public");
  assert.deepEqual(await new Promise(show => offer("pad.html#to=1", show)), { links: [plain.href + "pad.html#to=1"] });
});

test("the names' client loads another file only where there is no Web Crypto, so a host that passes on only /.webapps/names.js over HTTPS serves all of it", () => {
  const client = readFileSync(new URL(NAMES, import.meta.url), "utf8");
  assert.doesNotMatch(client, /^\s*(import|export)\s[^;]*?\bfrom\s*["']|^\s*import\s*["']/m);
  assert.deepEqual(client.match(/^.*\bimport\(.*$/gm), ['const plainKey = async (text) => new (await import("./aes.js")).AES(fromB64(text));']);
  assert.deepEqual(client.match(/^.*\bplainKey\(.*$/gm).map(line => line.trim()), ["return plainKey(text);", "const sealed = socketKey && await plainKey(socketKey);"]);
});

// ------------------------------------------------------------ sealed ---

/** A page at a public address, with a namespace of its own that it invites others to, and the key that seals it. */
async function inviter(server = names()) {
  const me = secret(), seal = newKey(), invite = secret(), by = "~" + pageOf(me), h = hears();
  const c = new Names("wss://demo.example/.webapps/names", h, server.WebSocket);
  const start = async () => {
    await c.start();
    assert.equal(await c.be(me), false);
    c.seals.set(by, await readKey(seal));
    await c.ask("invite", { at: by + ".wall", invite });
  };
  await start();
  return { server, c, h, start, by, at: by + ".wall", seal, invite, get ws() { return server.sockets.findLast(s => s.id === c.me); } };
}
/** One that came by the invitation. */
async function guest({ server, by, at, seal, invite }, sealed = seal) {
  const h = hears(), c = new Names("wss://demo.example/.webapps/names", h, server.WebSocket);
  await c.start();
  await c.be(secret());
  c.seals.set(by, await readKey(sealed));
  await c.ask("enter", { at, invite });
  return { c, h, get ws() { return server.sockets.find(s => s.id === c.me); } };
}
/** What a page sent, as the others get it. */
function passed(sent, from, flags = 0) {
  const out = sent.slice();
  out[0] |= flags;
  out.set(Uint8Array.from(atob(from.replaceAll("-", "+").replaceAll("_", "/")), c => c.charCodeAt(0)), 1);
  return out;
}
const HEAD = 14, IV = 12, TAG = 16;

test("only what its key made, for its name and from its page, is heard, and shown of who is here", async () => {
  const a = await inviter(), b = await guest(a), { at } = a;
  await b.c.ask("listen", { names: [at + ".>"] });
  a.c.send(at + ".steer", Uint8Array.of(7, 8));
  await b.h.until(1);
  const real = passed(a.ws.raw.at(-1), a.c.me), end = HEAD + at.length + ".steer".length;
  assert.equal(real.length, end + IV + 2 + TAG);
  const changed = (i, by = 1) => { const f = real.slice(); f[i] ^= by; return f; };
  for (const bad of [changed(real.length - 1), changed(end), changed(end + IV), changed(end - 1) /* another name */, changed(1) /* another page */,
    changed(0, 1), changed(0, 2), changed(0, 4) /* sent to it alone */, real.slice(0, end + 5), real.slice(0, end), Uint8Array.of(...real.slice(0, end), 7, 8)]) b.ws.tell(bad);
  // From the page itself, but on a name that has no key here.
  const elsewhere = real.slice();
  elsewhere[HEAD + 1] ^= 1;
  b.ws.tell(elsewhere);
  a.c.send(at + ".steer", Uint8Array.of(9), { to: b.c.me, droppable: true });
  await b.h.until(2);
  await settled();
  assert.deepEqual(b.h.told.map(([, m]) => [m.name, m.from, [...m.data], m.droppable, m.alone]),
    [[at + ".steer", a.c.me, [7, 8], false, false], [at + ".steer", a.c.me, [9], true, true]]);

  await b.c.ask("who", { at });
  await a.c.ask("here", { at, about: { x: 5 } });
  const { sealed } = a.ws.asked.at(-1).about;
  assert.match(sealed, /^[\w-]+$/);
  const other = "A".repeat(16), here = (id, about) => b.ws.tell({ who: at, page: { id, n: 1, connected: true, about } });
  here(a.c.me, { sealed: (sealed[0] === "A" ? "B" : "A") + sealed.slice(1) });
  here(a.c.me, { x: 9 });
  here(other, { sealed });
  here(a.c.me, { sealed });
  await b.h.until(8);
  assert.deepEqual(b.h.told.slice(3).map(([, , pages, now]) => pages.find(p => p.id === now).about), [{ x: 5 }, undefined, undefined, undefined, { x: 5 }]);
});

test("each page's names have their own key, and a name without one is never sent", async () => {
  const a = await inviter(), b = await guest(a, newKey()), { at } = a;
  await b.c.ask("listen", { names: [at] });
  a.c.send(at, Uint8Array.of(1));
  await settled();
  assert.deepEqual([a.ws.sent.length, b.h.told], [1, []], "another key opens nothing");
  const other = "~" + "A".repeat(16), before = a.ws.raw.length;
  assert.throws(() => a.c.send(other + ".x", Uint8Array.of(1)), { code: "invalid" });
  await assert.rejects(a.c.ask("here", { at: other + ".x", about: 1 }), { code: "invalid" });
  assert.equal(a.ws.raw.length, before);
  // The app's own names are the person's, and go as they are.
  a.c.send("score", Uint8Array.of(1));
  assert.deepEqual(a.ws.sent.at(-1).data, Uint8Array.of(1));
});

test("what is droppable counts what is still being sealed, and what the socket has", async () => {
  const a = await inviter(), bytes = new Uint8Array(32 << 10), droppable = true;
  const burst = Array.from({ length: 64 }, () => a.c.send(a.at, bytes, { droppable }));
  assert.equal(burst.filter(Boolean).length, 1);
  assert.equal(a.c.buffered, HEAD + a.at.length + IV + bytes.length + TAG);
  await a.ws.messages(1);
  a.ws.bufferedAmount = a.ws.raw.at(-1).length;
  assert.equal(a.c.buffered, a.ws.bufferedAmount);
  assert.equal(a.c.send(a.at, bytes, { droppable }), false);
  a.ws.bufferedAmount = 0;
  assert.equal(a.c.send(a.at, bytes, { droppable }), true);
  a.c.end();
  await settled();
  assert.equal(a.c.buffered, 0);
});

test("one that can't be sealed gives up its place and never goes as it is, and none crosses to another socket", async t => {
  const a = await inviter(), { c, at } = a, encrypt = t.mock.method(crypto.subtle, "encrypt");
  const fails = () => encrypt.mock.mockImplementationOnce(() => Promise.reject(new Error("failed")));
  const waits = () => {
    const held = Promise.withResolvers();
    encrypt.mock.mockImplementationOnce(() => held.promise);
    return () => held.resolve(new ArrayBuffer(16));
  };
  fails();
  c.send(at + ".a", Uint8Array.of(1));
  c.send(at + ".b", Uint8Array.of(2));
  assert.deepEqual((await a.ws.messages(1)).map(m => m.name), [at + ".b"]);
  assert.equal(c.buffered, 0);
  fails();
  await assert.rejects(c.ask("here", { at, about: "private" }), { code: "unavailable" });
  assert.ok(!a.ws.raw.some(sent => String(sent).includes("private")));

  let go = waits();
  const big = new Uint8Array(4 << 20);
  for (let i = 0; i < 3; i++) assert.equal(c.send(at, big), true);
  assert.equal(c.send(at, big), false);
  a.ws.cut();
  assert.equal(c.buffered, 0);
  await a.start();
  c.send(at + ".c", Uint8Array.of(3));
  go();
  assert.deepEqual((await a.ws.messages(1)).map(m => m.name), [at + ".c"]);
  assert.equal(c.buffered, 0);

  go = waits();
  for (let i = 0; i < 2048; i++) assert.equal(c.send(at, new Uint8Array()), true);
  assert.equal(c.send(at, new Uint8Array()), false);
  await assert.rejects(c.ask("time"), { code: "unavailable" });
  a.ws.cut(4001, "replaced");
  assert.equal(c.buffered, 0);
  await a.start();
  c.send(at + ".d", Uint8Array.of(4));
  go();
  await a.ws.messages(1);
  await settled();
  assert.deepEqual(a.ws.sent.map(m => m.name), [at + ".d"]);
});

test("what was still being opened when a connection went isn't heard on the next", async t => {
  const a = await inviter(), { c, at } = a, held = Promise.withResolvers(), started = Promise.withResolvers();
  t.mock.method(crypto.subtle, "decrypt", () => {
    started.resolve();
    return held.promise;
  });
  const bytes = (n) => Uint8Array.of(0, ...Array(12).fill(1), at.length, ...new TextEncoder().encode(at), ...Array(32).fill(n));
  a.ws.tell(bytes(1));
  a.ws.tell(bytes(2));
  await started.promise;
  a.ws.cut();
  await a.start();
  held.resolve(Uint8Array.of(7).buffer);
  await settled();
  assert.deepEqual(a.h.told, [["lost", 1006, ""]]);
  a.ws.tell(bytes(3));
  await a.h.until(2);
  assert.deepEqual(a.h.told[1][1].data, Uint8Array.of(7));
  assert.equal(a.h.told.length, 2);
  assert.ok(c.connected);
});

test("a limit holds for what the seal makes of a message, and the ones after it still go", async () => {
  const a = await inviter(), { c, at } = a;
  assert.throws(() => c.send(at, new Uint8Array((5 << 20) - 27)), { code: "limit" });
  assert.throws(() => c.send("score", new Uint8Array((5 << 20) + 1)), { code: "limit" });
  await assert.rejects(c.ask("here", { at, about: "x".repeat(9000) }), { code: "limit" });
  assert.equal(c.send(at, new Uint8Array((5 << 20) - 28)), true);
  assert.equal(c.send("score", new Uint8Array(5 << 20)), true);
  const sent = await a.ws.messages(2);
  assert.deepEqual(sent.map(m => m.data.length), [5 << 20, 5 << 20]);
  assert.equal(c.buffered, 0);
});

test("a page over plain HTTP, where the browser has no Web Crypto, and one that has it open what the other sealed", async t => {
  for (const bad of ["", "A".repeat(42), "A".repeat(44), "A".repeat(42) + "+"]) await assert.rejects(readKey(bad), { code: "invalid" });
  const a = await inviter(), { at } = a;
  t.after(() => { delete crypto.subtle; });
  Object.defineProperty(crypto, "subtle", { configurable: true, value: undefined });
  await assert.rejects(readKey("A".repeat(42)), { code: "invalid" });
  const b = await guest(a);
  delete crypto.subtle; // the other page's browser has it
  assert.ok(!(b.c.seals.get(a.by) instanceof CryptoKey) && a.c.seals.get(a.by) instanceof CryptoKey);
  await Promise.all([a, b].map(({ c }) => c.ask("listen", { names: [at + ".>"] })));
  a.c.send(at + ".steer", Uint8Array.of(7, 8));
  await b.h.until(1);
  b.c.send(at + ".steer", Uint8Array.of(9));
  await a.h.until(1);
  assert.deepEqual([b, a].map(({ h }) => [...h.told[0][1].data]), [[7, 8], [9]]);
  assert.equal(b.ws.raw.at(-1).length, HEAD + at.length + ".steer".length + IV + 1 + TAG);
  const changed = passed(a.ws.raw.at(-1), a.c.me);
  changed[changed.length - 1] ^= 1;
  b.ws.tell(changed);
  await settled();
  assert.equal(b.h.told.length, 1, "what was changed on the way is heard");
});

test("what was asked fails when its connection goes, and a message that reached nobody is told of", async () => {
  const a = await inviter(), { c, h } = a;
  a.ws.tell({ error: "limit", name: "a", message: "too much at once" });
  await h.until(1);
  assert.deepEqual([h.told[0][0], h.told[0][1], h.told[0][2].code], ["refused", "a", "limit"]);
  a.server.slow = true;
  const asked = ["time", "who"].map(what => assert.rejects(c.ask(what, { at: a.at }), { code: "disconnected" }));
  a.ws.cut();
  await Promise.all(asked);
});

test("a page says what it had as it said it, in characters the program takes", async () => {
  const a = await inviter(), b = await guest(a), bytes = Uint8Array.of(1), about = ["\ud800x", "\\ud800", "😀"];
  await b.c.ask("listen", { names: [a.at] });
  for (const n of [1, 2, 3]) {
    bytes[0] = n; // the one before may still wait to be sealed
    a.c.send(a.at, bytes);
  }
  await b.h.until(3);
  assert.deepEqual(b.h.told.map(([, m]) => m.data[0]), [1, 2, 3]);
  const own = new Names("wss://demo.example/.webapps/names", hears(), a.server.WebSocket);
  await own.start();
  assert.equal(await own.be(secret(), "t0k3n"), true);
  await own.ask("here", { at: "a", about });
  assert.deepEqual(a.server.here("a")[0].about, ["\ufffdx", "\\ud800", "😀"]);
});

test("what a page sends is never taken for an answer, and an answer only for what was asked", async () => {
  const a = await inviter(), { c } = a;
  a.server.slow = true;
  const time = c.ask("time"), { id } = a.ws.asked.at(-1), answer = { re: id, time: 1 };
  a.ws.tell(Uint8Array.of(2, ...Array(12).fill(1), 1, 97, ...new TextEncoder().encode(JSON.stringify(answer))));
  a.ws.tell({ ...answer, re: id + 1 });
  a.ws.tell({ who: "a", gone: "b" });
  await a.h.until(1);
  await settled();
  assert.deepEqual(a.h.told.map(([what, m]) => [what, m.name]), [["got", "a"]]);
  a.ws.tell({ ...answer, time: 2 });
  a.ws.tell({ ...answer, time: 3 });
  assert.equal((await time).time, 2);
});
