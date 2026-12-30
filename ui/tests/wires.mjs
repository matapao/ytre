import test from "node:test";
import assert from "node:assert/strict";
import { Wires, connect, protocol, Data, Droppable, End, WireError } from "../../internal/shell/page/js/wires.js";

class Socket {
  protocol = protocol;
  readyState = WebSocket.OPEN;
  bufferedAmount = 0;
  sent = [];
  send(message) { this.sent.push(message); }
  receive(bytes) { this.onmessage({ data: Uint8Array.from(bytes).buffer }); }
  close(reason = "") { this.readyState = WebSocket.CLOSED; this.onclose?.({ reason }); }
}

const bytes = (...values) => Uint8Array.of(...values);
const session = (...ids) => {
  const s = new Socket();
  return [new Wires(s, ids), s];
};

test("wire 300 matches the spec, credit follows consumption, end is directional", async test => {
  test.mock.timers.enable({ apis: ["setTimeout"] });
  const [a, s] = session(300);
  const [b, t] = session(300);
  const data = bytes(97, 98);
  a.send(300, data);
  data.fill(0);
  a.send(300, bytes(), End);
  await Promise.resolve();
  assert.deepEqual(s.sent, [bytes(0xac, 2, 0, 2, 97, 98), bytes(0xac, 2, 2, 0)]);
  for (const msg of s.sent) t.receive(msg);
  await Promise.resolve();
  assert.equal(t.sent.length, 0);
  assert.deepEqual(await b.read(300), { flags: Data, bytes: bytes(97, 98) });
  test.mock.timers.tick(49);
  await Promise.resolve();
  assert.equal(t.sent.length, 0);
  test.mock.timers.tick(1);
  await Promise.resolve();
  assert.deepEqual(t.sent, [bytes(0xac, 2, 8, 2, 0x80, 8)]);
  s.receive(t.sent[0]);
  assert.equal((await b.read(300)).flags, End);
  await assert.rejects(b.read(300), /closed/);
  assert.throws(() => a.send(300, bytes()), /closed/);
  assert.equal(b.send(300, bytes()), true);
  assert.equal(s.readyState, WebSocket.OPEN);
  t.receive(s.sent[0]);
  assert.equal(t.readyState, WebSocket.CLOSED);
});

test("300 wires take turns, including uint32 maximum, and errors arrive in order", async () => {
  const ids = Array.from({ length: 300 }, (_, i) => i + 1);
  ids[299] = 0xffffffff;
  const [a, s] = session(...ids);
  const [b, t] = session(...ids);
  for (const id of ids) {
    a.send(id, bytes(1), Droppable);
    a.send(id, bytes(2), Droppable);
    a.send(id, bytes(3));
    a.send(id, bytes(4), Droppable);
    a.send(id, bytes(97), WireError);
  }
  await Promise.resolve();
  assert.equal(s.sent.length, 4 * ids.length);
  let i = 0;
  for (const [flags, value] of [[Droppable, 2], [Data, 3], [Droppable, 4], [WireError, 97]]) {
    for (const id of ids) {
      t.receive(s.sent[i++]);
      assert.deepEqual(await b.read(id), { flags, bytes: bytes(value) });
    }
  }
});

test("a stalled wire holds its error behind accepted data and cannot borrow credit", async test => {
  test.mock.timers.enable({ apis: ["setTimeout"] });
  const [a, s] = session(1, 2);
  const [b, t] = session(1, 2);
  const full = new Uint8Array(65536);
  assert.equal(a.send(1, full), true);
  assert.equal(a.send(1, bytes()), false);
  await Promise.resolve();
  t.receive(s.sent.shift());
  assert.equal(a.send(1, full), true);
  assert.equal(a.send(1, bytes(97), WireError), true);
  a.send(2, bytes(17));
  await Promise.resolve();
  assert.deepEqual(s.sent, [bytes(2, Data, 1, 17)]);
  t.receive(s.sent.shift());
  await b.read(2);
  test.mock.timers.tick(50);
  await Promise.resolve();
  s.receive(t.sent.shift());
  await Promise.resolve();
  assert.equal(s.sent.length, 0);
  await b.read(1);
  s.receive(t.sent.shift());
  await Promise.resolve();
  assert.equal(s.sent.length, 2);
  for (const msg of s.sent) t.receive(msg);
  assert.deepEqual((await b.read(1)).bytes, full);
  assert.equal((await b.read(1)).flags, WireError);
});

test("credit for many small messages goes back together, and a quarter of a window of it at once", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const [a, s] = session(1, 2);
  for (let i = 0; i < 20; i++) s.receive([1, 1, 1, i]);
  for (let i = 0; i < 15; i++) await a.read(1);
  await Promise.resolve();
  assert.equal(s.sent.length, 0);
  await a.read(1);
  await Promise.resolve();
  assert.deepEqual(s.sent, [bytes(1, 8, 3, 0x80, 0x80, 1)]);
  await a.read(1);
  // What the page sends anyway takes it along, and nothing is given back twice.
  a.send(2, bytes(7));
  await Promise.resolve();
  assert.deepEqual(s.sent.slice(1), [bytes(2, 0, 1, 7), bytes(1, 8, 2, 0x80, 8)]);
  t.mock.timers.tick(50);
  await Promise.resolve();
  assert.equal(s.sent.length, 3);
  await a.read(1);
  a.close();
  t.mock.timers.tick(50);
  assert.equal(s.sent.length, 3);
});

test("empty frames cost credit, terminal always fits and excess closes the session", async () => {
  const [a, s] = session(1);
  for (let i = 0; i < 64; i++) assert.equal(a.send(1, bytes()), true);
  assert.equal(a.send(1, bytes()), false);
  assert.equal(a.send(1, bytes(), End), true);
  await Promise.resolve();
  assert.equal(s.sent.length, 65);
  for (const msg of s.sent.slice(0, 64)) s.receive(msg);
  assert.equal(s.readyState, WebSocket.OPEN);
  const consumed = a.read(1);
  s.receive(s.sent[0]); // Grant queued, but the peer has not received it yet.
  await consumed;
  assert.equal(s.readyState, WebSocket.CLOSED);
});

test("only a negotiated socket with fixed bindings accepts valid, canonical binary frames", () => {
  assert.equal(protocol, "indre.wires.v1");
  const s = new Socket();
  s.protocol = "webapps.names.v1";
  assert.throws(() => new Wires(s, [1]));
  for (const ids of [[0], [-1], [1.5], [1, 1], [2 ** 32]]) assert.throws(() => session(...ids));
  const [a] = session(1);
  assert.throws(() => a.send(2, bytes()));
  assert.throws(() => a.send(1, bytes(1), End));
  assert.throws(() => a.send(1, new Uint8Array(65537)));
  assert.throws(() => a.send(1, new Uint8Array(257), WireError));
  for (const msg of [
    [], [1], [2, 0, 0], [0x81, 0, 0, 0], [0x81, 128, 128, 128, 16, 0, 0],
    [1, 0, 128, 0], [1, 0, 1], [1, 0, 0, 2], [1, 3, 0], [1, 2, 1, 1],
    [1, 4, 0], [1, 4, 1, 0xff], [1, 8, 1, 0], [1, 8, 1, 1], [1, 8, 2, 1, 1],
  ]) {
    const [, bad] = session(1);
    bad.receive(msg);
    assert.equal(bad.readyState, WebSocket.CLOSED);
  }
  const [, text] = session(1);
  text.onmessage({ data: "text" });
  assert.equal(text.readyState, WebSocket.CLOSED);
});

test("socket loss releases pending reads and preserves earlier frames", async () => {
  const [a, s] = session(1, 2);
  const pending = a.read(1);
  await assert.rejects(a.read(1), /pending/);
  s.receive([2, 0, 1, 42]);
  assert.equal(a.closed, false);
  s.close("too much at once");
  assert.equal(a.closed, true);
  await assert.rejects(pending, /^Error: wire closed: too much at once$/);
  assert.deepEqual((await a.read(2)).bytes, bytes(42));
  await assert.rejects(a.read(2), /closed/);
});

test("socket backpressure holds data without losing a turn", async t => {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const [a, s] = session(1, 2);
  s.bufferedAmount = 65536;
  a.send(1, bytes(1));
  a.send(1, bytes(2));
  a.send(2, bytes(3));
  await Promise.resolve();
  assert.equal(s.sent.length, 0);
  s.bufferedAmount = 0;
  t.mock.timers.runAll();
  assert.deepEqual(s.sent.map(m => m[3]), [1, 3, 2]);
});

function sockets(t) {
  const Native = WebSocket;
  let ws;
  globalThis.WebSocket = class extends Socket {
    static OPEN = Native.OPEN;
    static CLOSED = Native.CLOSED;
    constructor(url, offered) {
      super();
      assert.equal(offered, protocol);
      this.url = url;
      ws = this;
    }
  };
  t.after(() => { globalThis.WebSocket = Native; delete globalThis.location; });
  return () => ws;
}

test("only local apps bind after negotiation, names assign ids in order", async t => {
  const current = sockets(t);
  for (const url of ["http://a.example", "http://localhost", "http://127.0.0.1", "http://a.localhost.example"]) {
    globalThis.location = new URL(url);
    await assert.rejects(connect("test", ["a"]), /own origin/);
  }
  assert.equal(current(), undefined);
  globalThis.location = new URL("http://a.123.localhost:4711/apps/a/?x=1#token=test");
  const wrong = connect("test", ["a"]);
  let ws = current();
  ws.protocol = "webapps.names.v1";
  ws.onopen();
  await assert.rejects(wrong, /binding failed/);
  assert.deepEqual(ws.sent, []);
  const denied = connect("test", ["a"]);
  ws = current();
  ws.onopen();
  ws.onmessage({ data: "denied" });
  await assert.rejects(denied, /binding failed/);
  assert.equal(ws.readyState, WebSocket.CLOSED);
  const names = ["a", "b"];
  const ready = connect("test", names);
  ws = current();
  names.reverse();
  const url = new URL(ws.url);
  assert.equal(url.protocol, "ws:");
  assert.equal(url.host, location.host);
  assert.equal(url.pathname, "/.webapps/wires");
  assert.equal(url.search + url.hash, "");
  assert.deepEqual(ws.sent, []);
  ws.onopen();
  assert.deepEqual(JSON.parse(ws.sent.shift()), { token: "test", names: ["a", "b"] });
  ws.onmessage({ data: "ok" });
  const w = await ready;
  w.send(2, bytes(10));
  await Promise.resolve();
  assert.deepEqual(ws.sent, [bytes(2, 0, 1, 10)]);
  assert.throws(() => w.send(3, bytes()));
  w.close();
  assert.equal(ws.readyState, WebSocket.CLOSED);
});

test("mixed local, exported and imported bindings retain their assigned ids", async t => {
  const current = sockets(t);
  globalThis.location = new URL("http://a.localhost:4711/apps/a/");
  const shared = { name: "score", export: true };
  const imported = { name: "theirScore", from: "other", resource: "score" };
  const ready = connect("test", ["chat", shared, imported]);
  const ws = current();
  ws.onopen();
  assert.deepEqual(JSON.parse(ws.sent.shift()), {
    token: "test", bindings: [{ name: "chat" }, shared, imported],
  });
  ws.onmessage({ data: "ok" });
  const w = await ready;
  ws.receive([3, Data, 1, 7]);
  assert.deepEqual((await w.read(3)).bytes, bytes(7));
  w.close();
});

test("names come and go while the others go on", async () => {
  const [w, s] = session(1, 2);
  const text = () => s.sent.filter(m => typeof m === "string").map(m => JSON.parse(m));
  const answer = data => s.onmessage({ data });
  const first = w.add(["a", { name: "b", export: true }]);
  const refused = w.add(["c"]);
  const last = w.add(["d"]);
  assert.deepEqual(text(), [{ add: [{ name: "a" }, { name: "b", export: true }] }, { add: [{ name: "c" }] }, { add: [{ name: "d" }] }]);
  answer("ok");
  s.receive([4, Data, 1, 7]); // before the page has looked
  answer("no");
  answer("ok");
  assert.deepEqual(await first, [3, 4]);
  await assert.rejects(refused, /binding failed/);
  assert.deepEqual(await last, [6]); // both ends count the refused one
  assert.deepEqual((await w.read(4)).bytes, bytes(7));
  assert.throws(() => w.send(5, bytes(1)));

  s.sent.length = 0;
  w.send(3, bytes(9));
  const pending = w.read(3);
  w.remove(3, 1);
  // What it sent goes first, and so does the credit for what it read.
  assert.deepEqual(s.sent, [bytes(3, Data, 1, 9), bytes(4, 8, 2, 0x80, 8), JSON.stringify({ remove: [3, 1] })]);
  await assert.rejects(pending, /wire removed/);
  s.receive([3, Data, 1, 1]); // was on its way
  s.receive([1, 8, 1, 1]);
  assert.equal(w.closed, false);
  assert.throws(() => w.send(3, bytes(1)));
  assert.throws(() => w.remove(3));
  assert.throws(() => w.remove(2, 4, 6), /close/);
  s.receive([2, Data, 1, 5]);
  assert.deepEqual((await w.read(2)).bytes, bytes(5));
  await assert.rejects(w.add([]));
  s.receive([7, Data, 1, 1]); // never given
  assert.equal(w.closed, true);
});

test("a lost connection refuses what waits to be added, and so does an answer nobody asked for", async () => {
  const [w, s] = session(1);
  const waiting = w.add(["a"]);
  s.close("bye");
  await assert.rejects(waiting, /wire closed: bye/);
  await assert.rejects(w.add(["b"]), /wire closed/);
  const [x, y] = session(1);
  y.onmessage({ data: "ok" });
  assert.equal(x.closed, true);
});

test("a page on a device binds over wss, and nothing else does over http", async t => {
  const current = sockets(t);
  globalThis.location = new URL("https://demo.example:8443/apps/a/#token=test");
  const ready = connect("test", ["a"]);
  const ws = current();
  assert.equal(ws.url, "wss://demo.example:8443/.webapps/wires");
  ws.onopen();
  ws.onmessage({ data: "ok" });
  (await ready).close();
  const linked = connect("", ["a"]); // a link opened it: whether it may is the computer's to say
  current().onopen();
  assert.deepEqual(JSON.parse(current().sent.shift()), { token: "", names: ["a"] });
  current().onmessage({ data: "ok" });
  (await linked).close();
  await assert.rejects(connect(undefined, ["a"]));
});
