import assert from "node:assert/strict";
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
  close(code = 1000, reason = "") {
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

  const result = call("add", { title: "milk" });
  const m = await host.next("call");
  assert.equal(m.h.n, 1);
  assert.equal(m.h.name, "demo.add");
  assert.equal(m.h.version, "2026-07-28");
  const req = JSON.parse(dec.decode(m.body));
  assert.equal(req.jsonrpc, "2.0");
  assert.equal(req.method, "tools/call");
  assert.equal(req.params.name, "demo.add");
  assert.equal(req.params.arguments.title, "milk");
  assert.match(req.params.arguments.idempotencyKey, /^[0-9a-f]{32}$/);
  assert.equal(req.params._meta["io.modelcontextprotocol/protocolVersion"], "2026-07-28");
  host.deliver({ n: 2, op: "result", id: m.h.id }, JSON.stringify({ jsonrpc: "2.0", id: req.id, result: { resultType: "complete", content: [], structuredContent: { count: 2 } } }));
  assert.deepEqual(await result, { count: 2 });

  // A result that doesn't match the output schema, a failure and an error.
  const bad = call("add", { title: "x", idempotencyKey: "k" });
  const b = await host.next("call");
  assert.equal(JSON.parse(dec.decode(b.body)).params.arguments.idempotencyKey, "k");
  host.deliver({ n: 3, op: "result", id: b.h.id }, JSON.stringify({ jsonrpc: "2.0", id: 1, result: { resultType: "complete", content: [], structuredContent: { count: 1.5 } } }));
  await assert.rejects(bad, e => e.code === "invalid");
  const nobody = call("demo.copy", {});
  host.deliver({ n: 4, op: "failed", id: (await host.next("call")).h.id, code: "nobody", text: "no page holds it" });
  await assert.rejects(nobody, e => e.code === "nobody");
  await assert.rejects(call("demo.missing", {}), e => e.code === "invalid");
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
  host.deliver({ n: 2, op: "serving", names: ["add"] });
  await serving;

  // The request's id goes back as it came, past 2^53 and with spacing.
  const run = async (n, id, args, rawID = "12345678901234567890") => {
    host.deliver({ n, op: "offer", id, name: "add" });
    assert.equal((await host.next("take")).h.id, id);
    host.deliver({ n: n + 1, op: "run", id, name: "demo.add", from: "stamp" },
      `{"jsonrpc":"2.0","id": ${rawID} ,"method":"tools/call","params":{"name":"demo.add","arguments":${JSON.stringify(args)}}}`);
    const r = await host.next("result");
    assert.equal(r.h.id, id);
    const text = dec.decode(r.body);
    assert.ok(text.startsWith(`{"jsonrpc":"2.0","id":${rawID},"result":`), text);
    return JSON.parse(text).result;
  };
  assert.deepEqual(await run(3, "h1", { title: "a", idempotencyKey: "k1" }), { resultType: "complete", content: [], structuredContent: { count: 1 } });
  assert.deepEqual((await run(5, "h2", { title: "b", idempotencyKey: "k1" }, `"a \\" {id}"`)).structuredContent, { count: 1 });
  assert.equal((await run(7, "h3", { title: "" , idempotencyKey: "k2" })).isError, true);
  assert.deepEqual(seen, [["a", "stamp"]]);

  // A request that names another operation than its subject.
  host.deliver({ n: 9, op: "offer", id: "h4", name: "add" });
  await host.next("take");
  host.deliver({ n: 10, op: "run", id: "h4", name: "demo.add" }, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"demo.copy","arguments":{}}}`);
  assert.equal(JSON.parse(dec.decode((await host.next("result")).body)).result.isError, true);
  assert.equal(seen.length, 1);
});

test("a lost connection resumes its session, and a new session loses its calls", async t => {
  t.after(end);
  const host = await connect();
  const first = call("demo.copy", {});
  const m = await host.next("call");
  const again = nextSocket();
  host.close(1006);
  const second = await again;
  const hello = await second.next("hello");
  assert.deepEqual(hello.h, { op: "hello", token: "t0k3n", session: "s1", got: 1 });
  second.deliver({ op: "welcome", session: "s1", got: 0 });
  const resent = await second.next("call");
  assert.deepEqual(resent.h, m.h);
  assert.deepEqual(resent.body, m.body);
  second.deliver({ n: 2, op: "result", id: m.h.id }, JSON.stringify({ jsonrpc: "2.0", id: 1, result: { resultType: "complete", content: [], structuredContent: {} } }));
  assert.deepEqual(await first, {});

  const lost = call("demo.copy", {});
  await second.next("call");
  const third = nextSocket();
  second.close(1006);
  const s3 = await third;
  await s3.next("hello");
  s3.deliver({ op: "welcome", session: "s2", got: 0 });
  await assert.rejects(lost, e => e.code === "lost");
});

test("a page that may not use them is told so", async t => {
  t.after(end);
  const host = await connect();
  const pending = call("demo.copy", {});
  await host.next("call");
  host.close(1008, "not allowed");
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
  const m = await host.next("call");
  assert.deepEqual(m.h.streams, ["in", "out"]);
  let n = 1, received = 0;
  for (;;) {
    const d = await host.next();
    if (d.h.op === "read") continue; // what the page read of the echo
    if (d.h.op === "end") break;
    assert.equal(d.h.op, "data");
    assert.ok(d.body.length <= 65536);
    received += d.body.length;
    // The page waits for room: tell it what was read, and echo it back.
    host.deliver({ n: ++n, op: "read", id: m.h.id, stream: "in", bytes: received });
    host.deliver({ n: ++n, op: "data", id: m.h.id, stream: "out" }, d.body);
  }
  assert.equal(received, data.length);
  host.deliver({ n: ++n, op: "end", id: m.h.id, stream: "out" });
  host.deliver({ n: ++n, op: "result", id: m.h.id }, JSON.stringify({ jsonrpc: "2.0", id: 1, result: { resultType: "complete", content: [], structuredContent: {} } }));
  await result;
  const joined = new Uint8Array(got.reduce((a, c) => a + c.length, 0));
  let at = 0;
  for (const c of got) {
    joined.set(c, at);
    at += c.length;
  }
  assert.deepEqual(joined, data);
});
