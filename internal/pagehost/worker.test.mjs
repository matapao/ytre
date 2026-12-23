// Run the worker as a device's browser does. Simulate the browser's storage
// and the channel to the shell, whose answers each test gives.
import assert from "node:assert/strict"
import { createHash } from "node:crypto"
import { readFileSync } from "node:fs"
import { Script } from "node:vm"

const source = readFileSync(0, "utf8")
const script = new Script(source, { filename: "worker.js" })
const hash = createHash("sha256").update(source).digest("base64url")

// As much of the browser's storage as the worker uses: one store of one value.
function storage() {
  let kept
  const store = tx => ({
    get() {
      const got = {}
      queueMicrotask(() => {
        got.result = kept
        got.onsuccess?.()
        tx.oncomplete()
      })
      return got
    },
    put(value) { kept = value },
  })
  const transaction = () => {
    const tx = { objectStore: () => store(tx) }
    return tx
  }
  return { open() {
    const opening = { result: { transaction, close() {} } }
    queueMicrotask(() => opening.onsuccess())
    return opening
  } }
}

function open(origin) {
  const handlers = {}, shell = { sent: [], answer: () => ({ status: 200 }) }
  const location = new URL("/sw-" + hash + ".js", origin)
  const self = { addEventListener: (type, handle) => { handlers[type] = handle }, clients: {} }
  const scope = { self, location, crypto, btoa, atob, TextEncoder, TextDecoder, URL, URLSearchParams, Headers, Response, ReadableStream,
    indexedDB: storage(), setTimeout, clearTimeout }
  script.runInNewContext(scope)
  scope.exchange = async (url, key, keys, message) => {
    const [head, ...body] = new TextDecoder().decode(message).split("\n")
    const request = { ...JSON.parse(head), body: body.join("\n") }
    shell.sent.push(request)
    const { status, headers = {} } = shell.answer(request)
    return new Response(JSON.stringify({ status, headers })).body
  }
  // The start page's message to the worker, and its answer.
  shell.ask = data => new Promise(answer => handlers.message({ data, origin, source: { type: "window", url: origin + "/" },
    ports: [{ postMessage: answer }], waitUntil() {} }))
  // What a page there asks for, and what it gets.
  shell.fetch = request => new Promise(answer => handlers.fetch({ request, clientId: "page", respondWith: answer }))
  return shell
}

const link = { n: "c".repeat(34) + ".gateway.example.test", k: "A".repeat(87), h: hash }

// What a page sends arrives whole, also from a browser whose requests have no
// stream of their body.
{
  const app = open("https://aabcdefghijklmnopqrstuvwxyz.p.example.test")
  app.answer = () => ({ status: 303, headers: { location: "/.webapps/launch" } })
  assert.equal(await app.ask({ link: { ...link, p: "0".repeat(64), b: "1".repeat(64), o: "https://habcdefghijklmnopqrstuvwxyz.p.example.test" } }), true)
  app.answer = () => ({ status: 204 })
  const put = (body, streams) => {
    const request = new Request("https://aabcdefghijklmnopqrstuvwxyz.p.example.test/shell/apps/demo/state", { method: "PUT", body })
    if (!streams) Object.defineProperty(request, "body", { value: undefined })
    return app.fetch(request)
  }
  for (const streams of [true, false]) {
    app.sent = []
    assert.equal((await put('{"value":"kept"}', streams)).status, 204)
    assert.deepEqual(app.sent.map(r => [r.method, r.path, r.body]), [["PUT", "/shell/apps/demo/state", '{"value":"kept"}']])
    app.sent = []
    assert.equal((await put(new Uint8Array(64 * 1024 * 1024 + 1), streams)).type, "error")
    assert.deepEqual(app.sent, [])
  }
}

// The shell says whether a code needs a name. Once it is used, its link takes
// the device that used it on to its home, and no other.
{
  const home = "https://habcdefghijklmnopqrstuvwxyz.p.example.test"
  const device = open(home), other = open(home)
  const code = { ...link, c: "ABCDEFGH" }
  device.answer = ({ path, body }) => ({ status: path !== "/.webapps/pair" ? 404 : new URLSearchParams(body).get("name") ? 303 : 400, headers: { location: "/" } })
  assert.equal(await device.ask({ link: code, label: "" }), "name")
  assert.equal(await device.ask({ link: code, label: "Phone" }), true)
  assert.deepEqual(device.sent.map(r => r.body), ["name=&code=ABCDEFGH", "name=Phone&code=ABCDEFGH"])
  device.answer = other.answer = () => ({ status: 403 })
  assert.deepEqual([await device.ask({ link: code, label: "" }), await other.ask({ link: code, label: "" })], [true, "used"])
  assert.equal(device.sent.length, 2) // it knows its own code, and doesn't ask with it again
  assert.equal(await device.ask({ link: { ...link, c: "ABCDEFGJ" }, label: "" }), true) // another used one: its home says the rest
  other.answer = () => { throw new TypeError("no network") }
  assert.equal(await other.ask({ link: code, label: "" }), "away")
  other.answer = () => ({ status: 303, headers: { location: "/" } })
  for (const c of ["ABCDEFGHJ", "abcdefgh"]) assert.equal(await other.ask({ link: { ...link, c }, label: "" }), false)
  assert.equal(await other.ask({ link: { ...link, c: "ABCDEFGH".repeat(4).slice(0, 26) }, label: "" }), true) // a home screen's

  // A device the shell doesn't know, once its earlier key is no use either, is sent to connect again.
  const visit = () => other.fetch({ url: home + "/.webapps/home", method: "GET", mode: "navigate", headers: new Headers(), arrayBuffer: async () => new ArrayBuffer(0) })
  other.answer = () => ({ status: 401 })
  const answer = await visit()
  assert.deepEqual([answer.status, answer.headers.get("location")], [303, home + "/#connect"])
}
