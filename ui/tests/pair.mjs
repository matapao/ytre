// A screen and the phones that scan its picture, both ends as the public home has them, over names kept as internal/names
// keeps them (names-fixture.js). The time is the test's own.
import assert from "node:assert/strict";
import test from "node:test";
import { invitation, meet, pairing, sixDigits } from "../../internal/shell/page/js/pair.js";
import { names } from "./names-fixture.js";

globalThis.window = globalThis;
globalThis.location = new URL("https://home.example/?steer");
globalThis.history = { replaceState(_state, _title, path) { location.href = new URL(path, location).href; } };

const settled = async () => { for (let i = 0; i < 40; i++) await new Promise(setImmediate); };

/** What a phone that scanned link has of it. */
function scanned(link) {
  location.href = link;
  const join = invitation();
  assert.equal(location.href, "https://home.example/?steer", "the invitation stayed in the address");
  return join;
}

/** A screen, whose person decides by decide, and the pages at its public home. */
function home(t, { apps = { id: "", url: "" } } = {}) {
  t.mock.timers.enable({ apis: ["Date", "setTimeout"] });
  const server = names();
  globalThis.WebSocket = server.WebSocket;
  globalThis.document = Object.assign(new EventTarget(), { hidden: false });
  const me = {
    server, apps, link: undefined, digits: undefined, decide: undefined, received: [], told: [],
    sessions: pairing({
      picture(link) { me.link = link; },
      status(phones, failed) { me.told.push(failed ? "failed" : phones); },
      confirm(digits, decide) {
        Object.assign(me, { digits, decide });
        return () => Object.assign(me, { digits: undefined, decide: undefined });
      },
      update: () => me.apps,
      receive: data => me.received.push(data),
    }),
    /** A phone that scans the picture there is, or link. */
    async phone(link = me.link) {
      const heard = [], sockets = server.sockets.length;
      const it = meet(scanned(link), { said: data => heard.push(data), away: () => heard.push("away"), over: () => heard.push("over") });
      await settled();
      return { ...it, heard, get socket() { return server.sockets.filter(ws => ws.id === server.sockets[sockets].id).at(-1); } };
    },
    async pass(seconds) {
      server.later(seconds);
      t.mock.timers.tick(seconds * 1000);
      await settled();
    },
  };
  t.after(() => me.sessions.stop());
  return me;
}

test("the number to compare is drawn again rather than folded, so no number is likelier than another", t => {
  // 0xfffff is 1,048,575 (a million or more): drawn again. The next keeps
  // only its low twenty bits, 42.
  const draws = [0xfffff, 0xfff0002a];
  t.mock.method(crypto, "getRandomValues", bits => {
    bits[0] = draws.shift();
    return bits;
  });
  assert.equal(sixDigits(), "000042");
  assert.equal(draws.length, 0);
});

test("the number to compare is six digits", () => {
  for (let i = 0; i < 200; i++) assert.match(sixDigits(), /^\d{6}$/);
});

test("a phone takes a whole invitation with its key, and keeps none of it in its address", () => {
  const at = "~" + "a".repeat(16) + ".p1", invite = "b".repeat(22), seal = "C".repeat(43);
  assert.deepEqual(scanned(`https://home.example/?steer#webapps.join=${at}:${invite}:${seal}`), { at, screen: "a".repeat(16), invite, seal });
  for (const wrong of [`${at}:${invite}`, `${at}:${invite}:${seal}x`, `p1:${invite}:${seal}`, `${at}.x:${invite}:${seal}`, `${at}:${invite}:${seal}&app=a`, ""])
    assert.equal(scanned("https://home.example/?steer#webapps.join=" + wrong), undefined, wrong);
});

test("every phone needs its own timely approval, and until then nothing but a number passes", async t => {
  const h = home(t, { apps: { id: "a", url: "https://a.example/apps/a/pad/#sealed" } });
  h.sessions.show(true);
  await settled();
  const links = [];
  async function scan() {
    const link = h.link;
    assert.ok(link && !links.includes(link), "a picture is shown once");
    links.push(link);
    const phone = await h.phone();
    assert.equal(h.link, undefined, "the picture stayed once a phone came");
    h.sessions.publish();
    assert.equal(phone.tell("too early"), true);
    await settled();
    assert.deepEqual(phone.heard, [{ compare: h.digits }]);
    assert.match(h.digits, /^\d{6}$/);
    assert.deepEqual(h.received, []);
    return phone;
  }
  const refused = await scan(), stale = h.decide;
  h.decide(false);
  await settled();
  const expired = await scan();
  stale(true); // an answer to the phone before
  assert.ok(h.decide);
  await h.pass(60);
  const abandoned = await scan();
  h.sessions.show(false);
  await settled();
  for (const phone of [refused, expired, abandoned]) {
    assert.equal(phone.heard.at(-1), "over");
    assert.equal(phone.heard.length, 2);
    assert.equal(phone.tell("late"), false);
  }
  h.sessions.show(true);
  await settled();
  const phones = [];
  for (let i = 1; i <= 8; i++) {
    phones.push(await scan());
    h.decide(true);
    await settled();
    assert.deepEqual(phones.at(-1).heard.slice(1), [h.apps]);
    assert.equal(h.told.at(-1), i);
  }
  assert.equal(h.link, undefined, "a ninth phone was asked for");
  phones.forEach((phone, i) => phone.tell(i));
  await settled();
  // What each sends comes in its order, and theirs in any.
  assert.deepEqual(h.received.sort(), [0, 1, 2, 3, 4, 5, 6, 7]);
  // What changes goes to each, whole and once.
  h.apps = { id: "", url: "" };
  h.sessions.publish();
  h.sessions.publish();
  await settled();
  for (const phone of phones) assert.deepEqual(phone.heard.slice(2), [h.apps]);
  h.sessions.stop();
  for (const phone of phones) phone.tell("stopped");
  await settled();
  assert.equal(h.received.length, 8);
  assert.equal(h.told.at(-1), 0);
  for (const phone of phones) assert.equal(phone.heard.at(-1), "over");
});

test("a second phone with the same picture sees and does nothing", async t => {
  const h = home(t);
  h.sessions.show(true);
  await settled();
  const link = h.link, first = await h.phone();
  const second = await h.phone(link);
  assert.deepEqual(second.heard, ["over"]);
  h.decide(true);
  second.tell("mine");
  await settled();
  assert.deepEqual([first.heard.at(-1), second.heard, h.received], [h.apps, ["over"], []]);
  // Nor once the first has gone.
  first.end();
  await settled();
  assert.deepEqual((await h.phone(link)).heard, ["over"]);
});

test("nothing that passes the hub's side can be read there", async t => {
  const h = home(t, { apps: { id: "atlas", url: "https://a.example/apps/atlas/pad/#secret" } });
  h.sessions.show(true);
  await settled();
  const [, , seal] = h.link.split(":").slice(-3), phone = await h.phone();
  const digits = h.digits;
  h.decide(true);
  phone.tell({ id: "birch" });
  await settled();
  assert.deepEqual([phone.heard.at(-1), h.received], [h.apps, [{ id: "birch" }]]);
  const all = h.server.sockets.flatMap(ws => ws.raw).map(x => typeof x === "string" ? x : Buffer.from(x).toString("latin1")).join("\n");
  for (const text of [digits, "compare", "atlas", "birch", "secret", seal]) assert.ok(!all.includes(text), text + " was readable");
});

test("an approved phone and its screen find each other again after either lost its connection", async t => {
  const h = home(t);
  h.sessions.show(true);
  await settled();
  const phone = await h.phone();
  h.decide(true);
  await settled();
  phone.heard.length = 0;

  phone.socket.cut();
  assert.deepEqual(phone.heard, ["away"]);
  assert.equal(phone.tell("away"), false);
  await h.pass(1);
  assert.deepEqual(phone.heard, ["away", h.apps]);
  phone.tell("back");
  await settled();

  h.apps = { id: "a", url: "" };
  h.server.sockets[0].cut();
  await settled();
  assert.equal(phone.heard.at(-1), "away");
  h.sessions.publish();
  await h.pass(1);
  assert.deepEqual(phone.heard.at(-1), h.apps);
  phone.tell("there");
  await settled();
  assert.deepEqual(h.received, ["back", "there"]);

  // One that sleeps for longer has to scan again.
  h.server.away = true;
  phone.socket.cut();
  await h.pass(21);
  assert.equal(h.told.at(-1), 0);
  for (let i = 0; i < 8; i++) await h.pass(8);
  assert.equal(phone.heard.at(-1), "over");
});

test("a phone that slept finds out that its connection is gone", async t => {
  const h = home(t);
  h.sessions.show(true);
  await settled();
  const phone = await h.phone();
  h.decide(true);
  await settled();
  phone.heard.length = 0;
  h.server.slow = true;
  document.dispatchEvent(new Event("visibilitychange"));
  t.mock.timers.tick(3999);
  assert.deepEqual(phone.heard, []);
  t.mock.timers.tick(1);
  assert.deepEqual(phone.heard, ["away"]);
  h.server.slow = false;
  await h.pass(1);
  assert.deepEqual(phone.heard, ["away", h.apps]);
});

test("a screen that lost its connection draws a new picture by itself once the home is reached", async t => {
  const h = home(t);
  h.sessions.show(true);
  await settled();
  const first = h.link;
  h.server.sockets[0].cut();
  await settled();
  assert.deepEqual([h.link, h.told.at(-1)], [undefined, "failed"]);
  await h.pass(1);
  assert.ok(h.link && h.link !== first);
  // Tried less and less often while the home is away, but never longer than a minute apart.
  h.server.away = true;
  const tried = h.server.sockets.length;
  h.server.sockets.at(-1).cut();
  for (let i = 0; i < 600; i++) await h.pass(1);
  assert.ok(h.server.sockets.length - tried < 20, "tried " + (h.server.sockets.length - tried) + " times");
  h.server.away = false;
  await h.pass(60);
  assert.ok(h.link);
  // One that shows none doesn't try.
  h.server.away = true;
  h.server.sockets.at(-1).cut();
  h.sessions.show(false);
  const sockets = h.server.sockets.length;
  await h.pass(120);
  assert.equal(h.server.sockets.length, sockets);
});

test("a picture is replaced before it is over, and none is shown while the home isn't reached", async t => {
  const h = home(t);
  h.sessions.show(true);
  await settled();
  const first = h.link;
  await h.pass(105);
  assert.ok(h.link && h.link !== first);
  assert.deepEqual((await h.phone(first)).heard, ["over"]);
  assert.ok(h.link, "a phone with an old picture took the new one");
  h.server.away = true;
  h.server.sockets[0].cut();
  await settled();
  assert.deepEqual([h.link, h.told.at(-1)], [undefined, "failed"]);
  h.sessions.show(true);
  await settled();
  assert.deepEqual([h.link, h.told.at(-1)], [undefined, "failed"]);
  h.server.away = false;
  h.sessions.show(true);
  await settled();
  assert.ok(h.link);
  assert.equal(h.server.sockets.filter(ws => ws.readyState === 1).length, 1);
  h.sessions.show(false);
  await settled();
  assert.equal(h.server.sockets.filter(ws => ws.readyState === 1).length, 0, "a home that shows no picture keeps no connection");
});
