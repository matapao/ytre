import assert from "node:assert/strict";
import { getEventListeners } from "node:events";
import { readFile } from "node:fs/promises";
import test from "node:test";

globalThis.location = new URL("http://demo.localhost:4721/apps/demo/#token=t0k3n");
const ops = await import("../../internal/shell/page/js/operations.js");
const { compile, check, call, serve, list, follow, use, end, OperationError } = ops;

const shared = JSON.parse(await readFile(new URL("../../internal/operations/testdata/schemas.json", import.meta.url), "utf8"));

test("the shared examples give the answers Go gives", () => {
  for (const ex of shared.schemas) {
    let s, err;
    try {
      s = compile(ex.schema);
    } catch (e) {
      err = e;
    }
    assert.equal(!err, ex.valid, `schema ${JSON.stringify(ex.schema)}: ${err?.message}`);
    if (!s) continue;
    for (const v of ex.values) {
      const why = check(s, v.value);
      assert.equal(why === null, v.valid, `schema ${JSON.stringify(ex.schema)}, value ${JSON.stringify(v.value)}: ${why}`);
    }
  }
});

// A host on the other end of the page's socket, as the test drives it.
const enc = new TextEncoder(), dec = new TextDecoder();
const sockets = [];
let socketWaiter = null;
class Host {
  binaryType = "blob";
  sent = [];
  closed = null;
  #waiter = null;
  constructor(url, protocol) {
    assert.equal(url, "ws://demo.localhost:4721/.webapps/operations");
    assert.equal(protocol, "webapps.operations.v1");
    sockets.push(this);
    socketWaiter?.(this);
    queueMicrotask(() => this.onopen?.());
  }
  send(b) {
    assert.ok(b instanceof Uint8Array);
    const i = b.indexOf(10);
    const m = { h: JSON.parse(dec.decode(b.subarray(0, i))), body: b.slice(i + 1) };
    this.sent.push(m);
    this.#waiter?.();
  }
  // close is the page's, which a browser lets use these codes only.
  close(code = 1000, reason = "") {
    if (code !== 1000 && !(code >= 3000 && code <= 4999)) throw new DOMException(`close(${code})`, "InvalidAccessError");
    this.gone(code, reason);
  }
  // gone ends the connection from the other side, or between the two.
  gone(code = 1006, reason = "") {
    if (this.closed) return;
    this.closed = { code, reason };
    queueMicrotask(() => this.onclose?.({ code, reason }));
  }
  deliver(h, body) {
    const line = enc.encode(JSON.stringify(h) + "\n");
    const b = typeof body === "string" ? enc.encode(body) : body ?? new Uint8Array();
    const out = new Uint8Array(line.length + b.length);
    out.set(line);
    out.set(b, line.length);
    this.onmessage?.({ data: out.buffer });
  }
  // next is the next message the page sent other than an ack.
  async next(op) {
    for (;;) {
      const i = this.sent.findIndex(m => m.h.op !== "ack");
      if (i >= 0) {
        const [m] = this.sent.splice(i, 1);
        if (op) assert.equal(m.h.op, op, JSON.stringify(m.h));
        return m;
      }
      await new Promise(resolve => { this.#waiter = resolve; });
      this.#waiter = null;
    }
  }
}
// The other page, sealing as operations.ts describes it, written apart from it.
const KEM = "ML-KEM-768";
const b64 = b => Buffer.from(b).toString("base64url");
class Peer {
  static async make() {
    const p = new Peer();
    p.pair = await crypto.subtle.generateKey({ name: "ECDH", namedCurve: "P-256" }, false, ["deriveBits"]);
    p.kem = await crypto.subtle.generateKey(KEM, false, ["encapsulateBits", "decapsulateBits"]);
    p.point = await crypto.subtle.exportKey("raw", p.pair.publicKey);
    p.key = b64(Buffer.concat([p.point, await crypto.subtle.exportKey("raw-public", p.kem.publicKey)].map((b) => Buffer.from(b)))); // as a caller
    return p;
  }
  // meet derives the four keys with the page's half. caller says whether this end calls.
  async meet(theirs, name, caller) {
    const got = Buffer.from(theirs, "base64url");
    let other;
    if (caller) other = await crypto.subtle.decapsulateBits(KEM, this.kem.privateKey, got.subarray(65));
    else {
      const to = await crypto.subtle.importKey("raw-public", got.subarray(65), KEM, false, ["encapsulateBits"]);
      const { sharedKey, ciphertext } = await crypto.subtle.encapsulateBits(KEM, to);
      other = sharedKey;
      this.key = b64(Buffer.concat([Buffer.from(this.point), Buffer.from(ciphertext)]));
    }
    const point = await crypto.subtle.importKey("raw", got.subarray(0, 65), { name: "ECDH", namedCurve: "P-256" }, false, []);
    const shared = await crypto.subtle.deriveBits({ name: "ECDH", public: point }, this.pair.privateKey, 256);
    const root = await crypto.subtle.importKey("raw", Buffer.concat([Buffer.from(shared), Buffer.from(other)]), "HKDF", false, ["deriveKey"]);
    const salt = await crypto.subtle.digest("SHA-256", enc.encode(["webapps.operations.v1", name, ...(caller ? [this.key, theirs] : [theirs, this.key])].join("\n")));
    this.ways = {};
    for (const way of ["request", "answer", "in", "out"]) {
      this.ways[way] = { n: 0, key: await crypto.subtle.deriveKey({ name: "HKDF", hash: "SHA-256", salt, info: enc.encode(way) }, root, { name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]) };
    }
    return this;
  }
  #algorithm(way, last) {
    const iv = Buffer.alloc(12);
    iv.writeUInt32BE(this.ways[way].n++, 7);
    iv[11] = last ? 1 : 0;
    return { name: "AES-GCM", iv };
  }
  async seal(way, plain, last = true) {
    return new Uint8Array(await crypto.subtle.encrypt(this.#algorithm(way, last), this.ways[way].key, typeof plain === "string" ? enc.encode(plain) : plain));
  }
  async open(way, sealed, last = true) {
    return new Uint8Array(await crypto.subtle.decrypt(this.#algorithm(way, last), this.ways[way].key, sealed));
  }
  async record(way, plain, last) {
    const sealed = await this.seal(way, plain, last), size = Buffer.alloc(4);
    size.writeUInt32BE(sealed.length);
    size[0] = last ? 1 : 0;
    return Buffer.concat([size, sealed]);
  }
  // records opens a whole stream: what was in it, once its last record came.
  async records(way, bytes) {
    const out = [];
    for (let at = 0, last = false; at < bytes.length;) {
      assert.equal(last, false, "bytes after the last record");
      last = bytes[at] === 1;
      const size = Buffer.from(bytes).readUInt32BE(at) & 0xffffff;
      out.push(await this.open(way, bytes.slice(at + 4, at + 4 + size), last));
      at += 4 + size;
      if (at === bytes.length) assert.equal(last, true, "no last record");
    }
    return Buffer.concat(out);
  }
}

// took is the call the page makes, taken by a page that seals it: its request, opened.
async function took(host, n) {
  const m = await host.next("call");
  assert.equal(m.body.length, 0, "a request was sent before a page took it");
  const peer = await (await Peer.make()).meet(m.h.key, m.h.name, false);
  host.deliver({ n, op: "taken", id: m.h.id, key: peer.key });
  const r = await host.next("request");
  assert.equal(r.h.id, m.h.id);
  return { h: m.h, sealed: r.body, body: await peer.open("request", r.body), peer };
}
const answered = structuredContent => JSON.stringify({ jsonrpc: "2.0", id: 1, result: { resultType: "complete", content: [], structuredContent } });

const settled = () => new Promise(resolve => setImmediate(resolve));
const nextSocket = () => new Promise(resolve => { socketWaiter = s => { socketWaiter = null; resolve(s); }; });

const tools = [
  { name: "demo.add", description: "Adds.", inputSchema: { type: "object", properties: { title: { type: "string", minLength: 1 }, idempotencyKey: { type: "string" } }, required: ["title", "idempotencyKey"], additionalProperties: false },
    outputSchema: { type: "object", properties: { count: { type: "integer" } }, required: ["count"] } },
  { name: "demo.copy", description: "Copies.", inputSchema: { type: "object" }, outputSchema: { type: "object" }, annotations: { readOnlyHint: true } },
];

// connect opens the page's link to a host that welcomes it to session.
async function connect(session = "s1") {
  const opened = nextSocket();
  use("t0k3n", { WebSocket: Host });
  const listed = list();
  const host = await opened;
  const hello = await host.next("hello");
  assert.deepEqual(hello.h, { op: "hello", token: "t0k3n", session: "", got: 0 });
  host.deliver({ op: "welcome", session, got: 0 });
  host.deliver({ n: 1, op: "declared" }, JSON.stringify(tools));
  assert.deepEqual((await listed).map(t => t.name), ["demo.add", "demo.copy"]);
  return host;
}

test("a call is checked, sent as one tools/call request, and its result checked", async t => {
  t.after(end);
  const host = await connect();
  await assert.rejects(call("add", { title: "" }), e => e instanceof OperationError && e.code === "invalid");

  const { signal } = new AbortController();
  const result = call("add", { title: "milk" }, { signal });
  const m = await took(host, 2);
  assert.equal(m.h.n, 1);
  assert.equal(getEventListeners(signal, "abort").length, 1);
  assert.ok(!dec.decode(m.sealed).includes("milk"));
  assert.equal(m.h.name, "demo.add");
  assert.equal(m.h.version, "2026-07-28");
  const req = JSON.parse(dec.decode(m.body));
  assert.equal(req.jsonrpc, "2.0");
  assert.equal(req.method, "tools/call");
  assert.equal(req.params.name, "demo.add");
  assert.equal(req.params.arguments.title, "milk");
  assert.match(req.params.arguments.idempotencyKey, /^[0-9a-f]{32}$/);
  assert.equal(req.params._meta["io.modelcontextprotocol/protocolVersion"], "2026-07-28");
  host.deliver({ n: 3, op: "result", id: m.h.id }, await m.peer.seal("answer", answered({ count: 2 })));
  assert.deepEqual(await result, { count: 2 });
  assert.equal(getEventListeners(signal, "abort").length, 0, "a signal that outlives the call keeps it");

  // A result that doesn't match the output schema, a failure and an error.
  const bad = call("add", { title: "x", idempotencyKey: "k" });
  const b = await took(host, 4);
  assert.equal(JSON.parse(dec.decode(b.body)).params.arguments.idempotencyKey, "k");
  host.deliver({ n: 5, op: "result", id: b.h.id }, await b.peer.seal("answer", answered({ count: 1.5 })));
  await assert.rejects(bad, e => e.code === "invalid");
  const nobody = call("demo.copy", {});
  host.deliver({ n: 6, op: "failed", id: (await host.next("call")).h.id, code: "nobody", text: "no page holds it" });
  await assert.rejects(nobody, e => e.code === "nobody");
  await assert.rejects(call("demo.missing", {}), e => e.code === "invalid");
});

test("a call to a page that can't seal goes as it is, and one that was sealed takes no other answer", async t => {
  t.after(end);
  const host = await connect();
  const plain = call("add", { title: "milk" });
  const m = await host.next("call");
  host.deliver({ n: 2, op: "taken", id: m.h.id });
  assert.equal(JSON.parse(dec.decode((await host.next("request")).body)).params.arguments.title, "milk");
  host.deliver({ n: 3, op: "result", id: m.h.id }, answered({ count: 1 }));
  assert.deepEqual(await plain, { count: 1 });

  const forged = call("add", { title: "milk" });
  const f = await took(host, 4);
  host.deliver({ n: 5, op: "result", id: f.h.id }, answered({ count: 1 }));
  await assert.rejects(forged, e => e.code === "failed" && /opened/.test(e.message));

  const wrong = call("add", { title: "milk" });
  host.deliver({ n: 6, op: "taken", id: (await host.next("call")).h.id, key: "A".repeat(1538) });
  await assert.rejects(wrong, e => e instanceof Error);
  assert.equal((await host.next()).h.op, "cancel", "a request was sent under a key that is none");
});

test("a call its caller stops waiting for is cancelled", async t => {
  t.after(end);
  const host = await connect();
  const stop = new AbortController();
  const given = call("add", { title: "milk" }, { signal: stop.signal });
  const { h } = await took(host, 2);
  stop.abort();
  await assert.rejects(given, e => e.code === "cancelled");
  assert.equal((await host.next("cancel")).h.id, h.id);
  await assert.rejects(call("add", { title: "milk" }, { signal: stop.signal }), e => e.code === "cancelled");
});

test("a call whose caller can't take its output is cancelled", async t => {
  t.after(end);
  const host = await connect();
  const given = call("demo.copy", {}, { output() { throw new Error("full"); } });
  const m = await took(host, 2);
  host.deliver({ n: 3, op: "data", id: m.h.id, stream: "out" }, new Uint8Array(await m.peer.record("out", enc.encode("one"), false)));
  await host.next("read");
  assert.equal((await host.next("cancel")).h.id, m.h.id);
  await assert.rejects(given, /full/);
});

test("a call ends in its time or when its caller says so, connected or not", async t => {
  t.after(end);
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const opened = nextSocket();
  use("t0k3n", { WebSocket: Host });
  const stop = new AbortController();
  const late = call("demo.copy", {}, { timeout: 1000 }), left = call("demo.copy", {}, { signal: stop.signal });
  const early = call("add", { title: "milk" });
  const host = await opened;
  await host.next("hello");
  stop.abort();
  await assert.rejects(left, e => e.code === "cancelled");
  t.mock.timers.tick(1000);
  await assert.rejects(late, e => e.code === "timeout");

  host.deliver({ op: "welcome", session: "s1", got: 0 });
  host.deliver({ n: 1, op: "declared" }, JSON.stringify(tools));
  const first = await took(host, 2);
  assert.equal(JSON.parse(dec.decode(first.body)).params.arguments.title, "milk");
  host.deliver({ n: 3, op: "result", id: first.h.id }, await first.peer.seal("answer", answered({ count: 1 })));
  assert.deepEqual(await early, { count: 1 });

  const sent = call("demo.copy", {}, { timeout: 1000 });
  const { h } = await host.next("call");
  assert.equal(h.deadline, 1000);
  t.mock.timers.tick(1000);
  await assert.rejects(sent, e => e.code === "timeout");
  assert.equal((await host.next("cancel")).h.id, h.id);
  assert.deepEqual(host.sent.filter(m => m.h.op !== "ack"), [], "a call that was over was sent");

  // Once it is answered, neither ends it: its output is taken first.
  const quit = new AbortController(), asked = Promise.withResolvers(), taken = Promise.withResolvers();
  const slow = call("demo.copy", {}, { timeout: 1000, signal: quit.signal, output() { asked.resolve(); return taken.promise; } });
  const m = await took(host, 4);
  host.deliver({ n: 5, op: "data", id: m.h.id, stream: "out" }, new Uint8Array(await m.peer.record("out", enc.encode("one"), true)));
  await asked.promise;
  host.deliver({ n: 6, op: "result", id: m.h.id }, await m.peer.seal("answer", answered({})));
  t.mock.timers.tick(1000);
  quit.abort();
  taken.resolve();
  assert.deepEqual(await slow, {});
});

test("a page that ended its connection opens none for what was under way", async t => {
  t.after(end);
  const host = await connect();
  const serving = serve("copy", () => ({}));
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  const stop = await serving;
  let more, over, pieces = 0;
  const waits = new Promise(resolve => { more = resolve; }), closed = new Promise(resolve => { over = resolve; });
  const input = (async function* () {
    try {
      for (; pieces < 9; pieces++) {
        if (pieces) await waits;
        yield new Uint8Array(3);
      }
    } finally {
      over();
    }
  })();
  const given = call("demo.copy", {}, { input });
  await took(host, 3);
  await host.next("data");
  const opened = sockets.length;
  stop();
  end();
  await assert.rejects(given, e => e.code === "cancelled");
  more();
  await closed;
  assert.equal(pieces, 1, "its input was read on");
  assert.equal(sockets.length, opened);
});

test("a page opens a sealed call and seals its answer and its streams", async t => {
  t.after(end);
  const host = await connect();
  let ran = 0;
  const serving = serve("copy", async (_args, { input, write }) => {
    ran++;
    for await (const b of input) await write(b);
    return { done: true };
  });
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  await serving;
  let n = 2;
  // begin is a call offered with a key and taken with one.
  const begin = async id => {
    const peer = await Peer.make();
    host.deliver({ n: ++n, op: "offer", id, name: "copy", key: peer.key });
    const m = await host.next("take");
    return peer.meet(m.h.key, "demo.copy", true);
  };
  const request = JSON.stringify({ jsonrpc: "2.0", id: 7, method: "tools/call", params: { name: "demo.copy", arguments: {} } });
  const finish = async (id, peer) => {
    const out = [];
    for (;;) {
      const m = await host.next();
      if (m.h.op === "data") out.push(Buffer.from(m.body));
      if (m.h.op === "result") return { out: Buffer.concat(out), result: JSON.parse(dec.decode(await peer.open("answer", m.body))).result };
    }
  };

  const peer = await begin("h1");
  host.deliver({ n: ++n, op: "run", id: "h1", name: "demo.copy", streams: ["in", "out"] }, await peer.seal("request", request));
  // The records don't follow the messages that carry them.
  const sent = Buffer.concat([await peer.record("in", enc.encode("one "), false), await peer.record("in", enc.encode("two"), false), await peer.record("in", new Uint8Array(), true)]);
  for (let at = 0; at < sent.length; at += 7) host.deliver({ n: ++n, op: "data", id: "h1", stream: "in" }, new Uint8Array(sent.subarray(at, at + 7)));
  host.deliver({ n: ++n, op: "end", id: "h1", stream: "in" });
  const whole = await finish("h1", peer);
  assert.ok(!whole.out.includes("one"));
  assert.equal(dec.decode(await peer.records("out", new Uint8Array(whole.out))), "one two");
  assert.deepEqual(whole.result.structuredContent, { done: true });

  // A stream that ends without its last record was cut short.
  const cut = await begin("h2");
  host.deliver({ n: ++n, op: "run", id: "h2", name: "demo.copy", streams: ["in", "out"] }, await cut.seal("request", request));
  host.deliver({ n: ++n, op: "data", id: "h2", stream: "in" }, new Uint8Array(await cut.record("in", enc.encode("one"), false)));
  host.deliver({ n: ++n, op: "end", id: "h2", stream: "in" });
  assert.equal((await finish("h2", cut)).result.isError, true);

  // A request nobody sealed isn't carried out, nor one cancelled while it is opened.
  const forged = await begin("h3");
  host.deliver({ n: ++n, op: "run", id: "h3", name: "demo.copy", streams: ["in", "out"] }, request);
  assert.equal((await finish("h3", forged)).result.isError, true);
  const gone = await begin("h4");
  const sealed = await gone.seal("request", request);
  host.deliver({ n: ++n, op: "run", id: "h4", name: "demo.copy", streams: ["in", "out"] }, sealed);
  host.deliver({ n: ++n, op: "cancel", id: "h4" });
  await begin("h5");
  assert.equal(ran, 2);
});

test("a page serves an operation: input and output are checked, and a key's result is kept", async t => {
  t.after(end);
  const host = await connect();
  const seen = [];
  const serving = serve("add", (args, ctx) => {
    seen.push([args.title, ctx.from]);
    return { count: seen.length };
  });
  const s = await host.next("serve");
  assert.deepEqual(s.h.names, ["add"]);
  host.deliver({ n: 2, op: "serving", names: ["add", ...Array(127).fill("a".repeat(63))] }); // as many as an app may declare
  await serving;

  // The request's id goes back as it came, past 2^53 and with spacing.
  const run = async (n, id, args, rawID = "12345678901234567890", from = "stamp") => {
    host.deliver({ n, op: "offer", id, name: "add" });
    assert.equal((await host.next("take")).h.id, id);
    host.deliver({ n: n + 1, op: "run", id, name: "demo.add", from },
      `{"jsonrpc":"2.0","id": ${rawID} ,"method":"tools/call","params":{"name":"demo.add","arguments":${JSON.stringify(args)}}}`);
    const r = await host.next("result");
    assert.equal(r.h.id, id);
    const text = dec.decode(r.body);
    assert.ok(text.startsWith(`{"jsonrpc":"2.0","id":${rawID},"result":`), text);
    return JSON.parse(text).result;
  };
  assert.deepEqual(await run(3, "h1", { title: "a", idempotencyKey: "k1" }), { resultType: "complete", content: [], structuredContent: { count: 1 } });
  assert.deepEqual((await run(5, "h2", { idempotencyKey: "k1", title: "a" }, `"a \\" {id}"`)).structuredContent, { count: 1 });
  assert.equal((await run(7, "h3", { title: "" , idempotencyKey: "k2" })).isError, true);
  assert.deepEqual(seen, [["a", "stamp"]]);
  // Another call with the same key isn't taken for the first, nor another caller's.
  assert.equal((await run(9, "h5", { title: "b", idempotencyKey: "k1" })).isError, true);
  assert.deepEqual((await run(11, "h6", { title: "b", idempotencyKey: "k1" }, 1, "other")).structuredContent, { count: 2 });
  assert.deepEqual(seen, [["a", "stamp"], ["b", "other"]]);

  // A request that names another operation than its subject.
  host.deliver({ n: 13, op: "offer", id: "h4", name: "add" });
  await host.next("take");
  host.deliver({ n: 14, op: "run", id: "h4", name: "demo.add" }, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"demo.copy","arguments":{}}}`);
  assert.equal(JSON.parse(dec.decode((await host.next("result")).body)).result.isError, true);
  assert.equal(seen.length, 2);
});

test("a write that fails fails the call, also when its handler doesn't wait for it", async t => {
  t.after(end);
  const host = await connect();
  const serving = serve("copy", async (_args, { write }) => {
    write(enc.encode("one"));
    write("two"); // not bytes
    write(enc.encode("three"));
    await settled();
    return { copied: 3 };
  });
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  await serving;
  host.deliver({ n: 3, op: "offer", id: "h1", name: "copy" });
  await host.next("take");
  host.deliver({ n: 4, op: "run", id: "h1", name: "demo.copy", streams: ["out"] },
    JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "demo.copy", arguments: {} } }));
  assert.equal(dec.decode((await host.next("data")).body), "one");
  await host.next("end");
  assert.equal(JSON.parse(dec.decode((await host.next("result")).body)).result.isError, true);
});

test("a page that no longer serves a call it took says so, and its caller hears that", async t => {
  t.after(end);
  const host = await connect();
  const serving = serve("copy", () => ({}));
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  const stop = await serving;
  host.deliver({ n: 3, op: "offer", id: "h1", name: "copy" });
  await host.next("take");
  stop();
  await host.next("serve");
  host.deliver({ n: 4, op: "run", id: "h1", name: "demo.copy", streams: ["out"] },
    JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "demo.copy", arguments: {} } }));
  const { result } = JSON.parse(dec.decode((await host.next("result")).body));
  assert.match(result.content[0].text, /no longer serves/);

  // The output of such a call ends before any of it came.
  const given = call("demo.copy", {}, { output() {} });
  const m = await took(host, 5);
  host.deliver({ n: 6, op: "end", id: m.h.id, stream: "out" });
  host.deliver({ n: 7, op: "result", id: m.h.id }, await m.peer.seal("answer", JSON.stringify({ jsonrpc: "2.0", id: 1, result })));
  await assert.rejects(given, e => e.message === result.content[0].text);
});

test("a lost connection resumes its session, and a new session loses the calls a page took", async t => {
  t.after(end);
  const host = await connect();
  const first = call("demo.copy", {});
  const m = await took(host, 2);
  const again = nextSocket();
  host.gone();
  const second = await again;
  const hello = await second.next("hello");
  assert.deepEqual(hello.h, { op: "hello", token: "t0k3n", session: "s1", got: 2 });
  second.deliver({ op: "welcome", session: "s1", got: 1 });
  const resent = await second.next("request");
  assert.equal(resent.h.id, m.h.id);
  assert.deepEqual(resent.body, m.sealed);
  second.deliver({ n: 3, op: "result", id: m.h.id }, await m.peer.seal("answer", answered({})));
  assert.deepEqual(await first, {});

  // A new session knows neither call. The one no page took is made again.
  const lost = call("demo.copy", {});
  await took(second, 4);
  const kept = call("add", { title: "milk" });
  const untaken = await second.next("call");
  const third = nextSocket();
  second.gone();
  const s3 = await third;
  await s3.next("hello");
  s3.deliver({ op: "welcome", session: "s2", got: 0 });
  await assert.rejects(lost, e => e.code === "lost");
  const made = await took(s3, 1);
  assert.deepEqual({ ...made.h, n: 0 }, { ...untaken.h, n: 0 });
  s3.deliver({ n: 2, op: "result", id: made.h.id }, await made.peer.seal("answer", answered({ count: 1 })));
  assert.deepEqual(await kept, { count: 1 });
});

test("a page that seals nothing makes a call again only if it never left", async t => {
  const plain = await (async () => {
    const real = Object.getOwnPropertyDescriptor(globalThis, "crypto");
    Object.defineProperty(globalThis, "crypto", { configurable: true, value: { getRandomValues: a => a } });
    try {
      return await import("../../internal/shell/page/js/operations.js?plain");
    } finally {
      Object.defineProperty(globalThis, "crypto", real);
    }
  })();
  t.after(plain.end);
  const opened = nextSocket();
  plain.use("t0k3n", { WebSocket: Host });
  const went = plain.call("demo.copy", {});
  const host = await opened;
  await host.next("hello");
  host.deliver({ op: "welcome", session: "s1", got: 0 });
  host.deliver({ n: 1, op: "declared" }, JSON.stringify(tools));
  assert.equal(JSON.parse(dec.decode((await host.next("call")).body)).params.name, "demo.copy");
  const again = nextSocket();
  host.gone();
  await settled();
  const waited = plain.call("add", { title: "milk" });
  const streams = plain.call("demo.copy", {}, { input: new Uint8Array(3) }); // part of its input is on its way already
  const second = await again;
  await second.next("hello");
  second.deliver({ op: "welcome", session: "s2", got: 0 });
  await assert.rejects(went, e => e.code === "lost");
  await assert.rejects(streams, e => e.code === "lost");
  const made = await second.next("call");
  assert.equal(JSON.parse(dec.decode(made.body)).params.arguments.title, "milk");
  second.deliver({ n: 1, op: "result", id: made.h.id }, answered({ count: 1 }));
  assert.deepEqual(await waited, { count: 1 });
});

test("what a page can't read ends its session, and it waits longer each time", async t => {
  t.after(end);
  const host = await connect();
  const pending = call("demo.copy", {});
  await took(host, 2);
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const tooLarge = new Uint8Array((1 << 20) + 17);
  host.deliver({ n: 3, op: "declared" }, tooLarge);
  assert.equal(host.closed?.code, 4000);
  await settled();
  const again = nextSocket();
  t.mock.timers.tick(320);
  const second = await again;
  assert.equal((await second.next("hello")).h.session, "");
  second.deliver({ op: "welcome", session: "s2", got: 0 });
  await assert.rejects(pending, e => e.code === "lost");
  second.deliver({ n: 1, op: "declared" }, tooLarge);
  await settled();
  const opened = sockets.length;
  t.mock.timers.tick(320);
  assert.equal(sockets.length, opened, "the page tried as soon as the first time");
  t.mock.timers.tick(320);
  assert.equal(sockets.length, opened + 1);
});

test("each serve waits for its own answer, on a new session too", async t => {
  t.after(end);
  const host = await connect();
  const first = serve("copy", () => ({}));
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  (await first)();
  const again = serve("copy", () => ({}));
  assert.deepEqual((await host.next("serve")).h.names, []);
  assert.deepEqual((await host.next("serve")).h.names, ["copy"]);
  host.deliver({ n: 3, op: "serving", names: [] });
  host.deliver({ n: 4, op: "serving", names: ["copy"] });
  await again;

  const asked = serve("add", () => ({ count: 1 }));
  assert.deepEqual((await host.next("serve")).h.names, ["copy", "add"]);
  const opened = nextSocket();
  host.gone();
  const second = await opened;
  await second.next("hello");
  second.deliver({ op: "welcome", session: "s2", got: 0 });
  assert.deepEqual((await second.next("serve")).h.names, ["copy", "add"]);
  second.deliver({ n: 1, op: "serving", names: ["copy", "add"] });
  await asked;
});

test("on a new session a page serves before it calls again, so it can answer itself", async t => {
  t.after(end);
  const host = await connect();
  const serving = serve("copy", () => ({ done: true }));
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  await serving;
  follow(() => {});
  await host.next("follow");
  const opened = nextSocket();
  host.gone();
  const answer = call("demo.copy", {});
  const second = await opened;
  await second.next("hello");
  second.deliver({ op: "welcome", session: "s2", got: 0 });
  assert.deepEqual((await second.next("serve")).h.names, ["copy"]);
  await second.next("follow");
  const m = await second.next("call");
  second.deliver({ n: 1, op: "offer", id: "h1", name: "copy", key: m.h.key });
  second.deliver({ n: 2, op: "taken", id: m.h.id, key: (await second.next("take")).h.key });
  second.deliver({ n: 3, op: "run", id: "h1", name: "demo.copy" }, (await second.next("request")).body);
  second.deliver({ n: 4, op: "result", id: m.h.id }, (await second.next("result")).body);
  assert.deepEqual(await answer, { done: true });
});

test("a page takes the calls of several callers at once, up to its limit", async t => {
  t.after(end);
  const host = await connect();
  const serving = serve("copy", () => ({}));
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  await serving;
  for (let i = 1; i <= 257; i++) host.deliver({ n: 2 + i, op: "offer", id: "h" + i, name: "copy" });
  assert.equal(host.sent.filter(m => m.h.op === "take").length, 256);
});

test("an answer still being sealed as its session ends never answers the next session's call", async t => {
  t.after(end);
  const host = await connect();
  const serving = serve("copy", args => args);
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  await serving;
  // begin is a call the page took, by the same id in each session: what sends its request comes back.
  const begin = async (at, n, who) => {
    const peer = await Peer.make();
    at.deliver({ n, op: "offer", id: "h1", name: "copy", key: peer.key });
    await peer.meet((await at.next("take")).h.key, "demo.copy", true);
    const sealed = await peer.seal("request", JSON.stringify({ jsonrpc: "2.0", id: 7, method: "tools/call", params: { name: "demo.copy", arguments: { who } } }));
    return { peer, run: () => at.deliver({ n: n + 1, op: "run", id: "h1", name: "demo.copy" }, sealed) };
  };
  const old = await begin(host, 3, "old");
  const seal = crypto.subtle.encrypt;
  t.after(() => { delete crypto.subtle.encrypt; });
  let release, over;
  const held = new Promise(resolve => { release = resolve; }), sent = new Promise(resolve => { over = resolve; });
  await new Promise(sealing => {
    crypto.subtle.encrypt = async function (...args) {
      delete crypto.subtle.encrypt;
      sealing();
      await held;
      const out = await seal.apply(this, args);
      setImmediate(over); // once the page has gone on with it
      return out;
    };
    old.run();
  });

  const again = nextSocket();
  host.gone();
  const second = await again;
  await second.next("hello");
  second.deliver({ op: "welcome", session: "s2", got: 0 });
  second.deliver({ n: 1, op: "declared" }, JSON.stringify(tools));
  await second.next("serve");
  const next = await begin(second, 2, "new");
  release();
  await sent;
  next.run();
  const { body } = await second.next("result");
  assert.deepEqual(JSON.parse(dec.decode(await next.peer.open("answer", body))).result.structuredContent, { who: "new" });
});

test("a page that may not use them is told so", async t => {
  t.after(end);
  const host = await connect();
  const pending = call("demo.copy", {});
  await host.next("call");
  host.gone(1008, "not allowed");
  await assert.rejects(pending, e => e.code === "refused");
});

test("a page follows its app's state", async t => {
  t.after(end);
  const host = await connect();
  const events = [];
  follow(e => events.push(e));
  await host.next("follow");
  host.deliver({ n: 2, op: "state" }, JSON.stringify({ specversion: "1.0", type: "webapps.state.changed", subject: "document", data: { etag: "\"1\"" } }));
  assert.deepEqual(events.map(e => e.data.etag), ["\"1\""]);
  // One that follows later gets the document as it is, first, and a change to a folder isn't it.
  host.deliver({ n: 3, op: "state" }, JSON.stringify({ specversion: "1.0", type: "webapps.state.changed", subject: "folders/x", data: {} }));
  const later = [];
  follow(e => later.push(e));
  await Promise.resolve();
  assert.deepEqual(later.map(e => e.subject), ["document"]);
});

test("a page that asked to follow before it had a token follows once it has one", async t => {
  const here = globalThis.location;
  globalThis.location = new URL("http://demo.localhost:4721/apps/demo/");
  const early = await import("../../internal/shell/page/js/operations.js?early");
  globalThis.location = here;
  t.after(early.end);
  const refused = [], heard = [];
  assert.throws(() => early.follow(e => refused.push(e)), e => e.code === "unavailable");
  const opened = nextSocket();
  early.use("t0k3n", { WebSocket: Host });
  early.follow(e => heard.push(e));
  const host = await opened;
  await host.next("hello");
  host.deliver({ op: "welcome", session: "s1", got: 0 });
  await host.next("follow");
  host.deliver({ n: 1, op: "state" }, JSON.stringify({ subject: "document" }));
  assert.equal(heard.length, 1);
  assert.equal(refused.length, 0, "a follower that was refused is told");
});

test("a call that is cancelled ends what its handler reads", async t => {
  t.after(end);
  const host = await connect();
  let ended;
  const over = new Promise(resolve => { ended = resolve; });
  const serving = serve("copy", async (_args, { input }) => {
    try {
      for await (const _ of input) { /* until it ends */ }
    } catch (e) {
      ended(e.code);
      throw e;
    }
    return {};
  });
  await host.next("serve");
  host.deliver({ n: 2, op: "serving", names: ["copy"] });
  await serving;
  host.deliver({ n: 3, op: "offer", id: "c1", name: "copy" });
  await host.next("take");
  host.deliver({ n: 4, op: "run", id: "c1", name: "demo.copy", streams: ["in"] },
    JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name: "demo.copy", arguments: {} } }));
  host.deliver({ n: 5, op: "data", id: "c1", stream: "in" }, new Uint8Array(3));
  await new Promise(resolve => setImmediate(resolve));
  host.deliver({ n: 6, op: "cancel", id: "c1" });
  assert.equal(await over, "cancelled");
});

test("streams go both ways within their window", async t => {
  t.after(end);
  const host = await connect();
  const data = new Uint8Array(700_000).map((_, i) => i % 251);
  const got = [];
  const result = call("demo.copy", {}, { input: data, output: chunk => { got.push(chunk); } });
  const m = await took(host, 2);
  assert.deepEqual(m.h.streams, ["in", "out"]);
  let n = 2, received = 0;
  const sent = [];
  for (;;) {
    const d = await host.next();
    if (d.h.op === "read") continue; // what the page read of the echo
    if (d.h.op === "end") break;
    assert.equal(d.h.op, "data");
    assert.ok(d.body.length <= 65536);
    received += d.body.length;
    sent.push(d.body);
    // The page waits for room: tell it what was read.
    host.deliver({ n: ++n, op: "read", id: m.h.id, stream: "in", bytes: received });
  }
  assert.deepEqual(new Uint8Array(await m.peer.records("in", new Uint8Array(Buffer.concat(sent)))), data);
  for (let i = 0; i < data.length; i += 60_000) {
    host.deliver({ n: ++n, op: "data", id: m.h.id, stream: "out" }, new Uint8Array(await m.peer.record("out", data.subarray(i, i + 60_000), false)));
  }
  host.deliver({ n: ++n, op: "data", id: m.h.id, stream: "out" }, new Uint8Array(await m.peer.record("out", new Uint8Array(), true)));
  host.deliver({ n: ++n, op: "end", id: m.h.id, stream: "out" });
  host.deliver({ n: ++n, op: "result", id: m.h.id }, await m.peer.seal("answer", answered({})));
  await result;
  const joined = new Uint8Array(got.reduce((a, c) => a + c.length, 0));
  let at = 0;
  for (const c of got) {
    joined.set(c, at);
    at += c.length;
  }
  assert.deepEqual(joined, data);
});
