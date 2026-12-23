// Run the worker as a device's browser does. Simulate the browser and the
// channel to the shell, whose answers each test gives.
import assert from "node:assert/strict"
import { createHash } from "node:crypto"
import { readFileSync } from "node:fs"
import { Script } from "node:vm"

const source = readFileSync(0, "utf8")
const script = new Script(source, { filename: "worker.js" })
const hash = createHash("sha256").update(source).digest("base64url")

function open(origin) {
  const handlers = {}, shell = { sent: [], answer: () => ({ status: 200 }) }
  const location = new URL("/sw-" + hash + ".js", origin)
  const self = { addEventListener: (type, handle) => { handlers[type] = handle }, clients: {} }
  const scope = { self, location, crypto, btoa, atob, TextEncoder, TextDecoder, URL, URLSearchParams, Headers, Response, ReadableStream, setTimeout, clearTimeout }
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
