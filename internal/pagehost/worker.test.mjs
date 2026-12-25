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

// The browser's Cache Storage, as much of it as is used. What a page of the shell's stored is a list and its files.
function cached(files) {
  const all = new Map(files ? [["webapps-kept-1", new Map(Object.entries({ "/.webapps/keep": "{}", ...files }))]] : [])
  return {
    all,
    keys: async () => [...all.keys()],
    open: async name => ({ match: async path => all.get(name).has(path) ? new Response(all.get(name).get(path)) : undefined }),
    delete: async name => all.delete(name),
  }
}

// kept is the browser's storage, for a worker that starts again there.
function open(origin, files, kept = storage()) {
  const handlers = {}, shell = { sent: [], answer: () => ({ status: 200 }) }
  const location = new URL("/sw-" + hash + ".js", origin)
  const caches = shell.caches = cached(files)
  const self = { addEventListener: (type, handle) => { handlers[type] = handle }, clients: { matchAll: async () => [] }, location }
  const scope = { self, location, crypto, btoa, atob, TextEncoder, TextDecoder, URL, URLSearchParams, Headers, Response, ReadableStream, caches,
    indexedDB: kept, setTimeout, clearTimeout }
  script.runInNewContext(scope)
  scope.exchange = async (url, key, keys, message) => {
    const [head, ...body] = new TextDecoder().decode(message).split("\n")
    const request = { ...JSON.parse(head), body: body.join("\n") }
    shell.sent.push(request)
    shell.used?.push(keys)
    const { status, headers = {} } = await shell.answer(request)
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

// An app's address opens for its own computer alone. One made for it says so (TestAppLabel has the same example), also
// where it wasn't opened before. An earlier one stays with the computer that opened it here first, also once the worker has started again.
{
  const home = "https://habcdefghijklmnopqrstuvwxyz.p.example.test"
  const own = { ...link, p: "0".repeat(64), b: "1".repeat(64), o: home, s: "abcdefghijklmnopqrstuvwxyz" }
  const answer = () => ({ status: 303, headers: { location: "/.webapps/launch" } })
  const { s, ...unsaid } = own
  const others = [{ ...own, k: "B".repeat(87) }, { ...own, o: home.replace("//ha", "//hb") }]
  const opens = async (origin, kept, link) => {
    const app = open(origin, undefined, kept)
    app.answer = answer
    const opened = await app.ask({ link })
    assert.equal(app.sent.length, opened ? 1 : 0) // refused, it asks no computer
    return opened
  }
  for (const other of [...others, { ...own, s: s.replace("a", "b") }, unsaid]) assert.equal(await opens("https://a2222h2l5tqhbcugh4c33lks4ge.p.example.test", undefined, other), false)
  assert.equal(await opens("https://a2222h2l5tqhbcugh4c33lks4ge.p.example.test", undefined, own), true)

  const kept = storage(), earlier = "https://aabcdefghijklmnopqrstuvwxyz.p.example.test"
  for (const [link, opened] of [[unsaid, true], ...others.map(other => [other, false]), [{ ...unsaid, n: "d" + unsaid.n.slice(1) }, false], [unsaid, true]]) {
    assert.equal(await opens(earlier, kept, link), opened)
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

// An app's own code, scanned, lets a device in with no name. One that is known asks with the key it has, and goes on to its home whatever the answer.
{
  const home = "https://habcdefghijklmnopqrstuvwxyz.p.example.test", c = "ABCDEFGH".repeat(4).slice(0, 26)
  const guest = open(home), invited = { ...link, c, invited: true }, keys = []
  guest.used = keys
  guest.answer = () => ({ status: 403 })
  assert.equal(await guest.ask({ link: invited, label: "" }), "used") // too old: it isn't known here
  guest.answer = () => ({ status: 303, headers: { location: "/" } })
  assert.equal(await guest.ask({ link: invited, label: "" }), true)
  assert.equal(await guest.ask({ link: { ...invited, c: c.replace("A", "Z") }, label: "" }), true)
  guest.answer = () => ({ status: 403 })
  assert.equal(await guest.ask({ link: { ...invited, c: c.replace("A", "Y") }, label: "" }), true)
  assert.deepEqual([keys[1] === keys[0], keys[2] === keys[1], keys[3] === keys[1]], [false, true, true])
  guest.answer = () => { throw new TypeError("no network") }
  assert.equal(await guest.ask({ link: { ...invited, c: c.replace("A", "X") }, label: "" }), "away")
}

// What a device keeps, stored by the shell's own page there, answers for a computer that is away, and for nothing else.
const away = () => { throw new TypeError("no network") }
const asks = (url, { mode = "cors", headers = {} } = {}) => ({ url, method: "GET", mode, headers: new Headers(headers), arrayBuffer: async () => new ArrayBuffer(0) })
{
  const origin = "https://aabcdefghijklmnopqrstuvwxyz.p.example.test", home = "https://habcdefghijklmnopqrstuvwxyz.p.example.test"
  const files = { "/apps/demo/": "page", "/apps/demo/a.js": "script" }
  // Its worker starts anew, with no key: nothing at this address can ask the computer.
  const app = open(origin, files)
  const get = async (path, options) => { const res = await app.fetch(asks(origin + path, options)); return res.type === "error" ? "error" : res.text() }
  assert.equal(await get("/apps/demo/", { mode: "navigate" }), "page")
  assert.equal(await get("/apps/demo/a.js"), "script")
  assert.equal(await get("/apps/demo/other.js"), "error")
  assert.equal(await get("/apps/demo/a.js", { headers: { "X-WebApps-Keep": "1" } }), "error") // asked for to be stored
  assert.equal(await get("/shell/apps/demo/state", { headers: { Authorization: "Bearer x" } }), "error")
  assert.match(await get("/", { mode: "navigate" }), /<title>/) // the start page is this script's own

  app.answer = () => ({ status: 303, headers: { location: "/.webapps/launch" } })
  assert.equal(await app.ask({ link: { ...link, p: "0".repeat(64), b: "1".repeat(64), o: home } }), true)
  app.answer = () => ({ status: 403 })
  assert.equal((await app.fetch(asks(origin + "/apps/demo/", { mode: "navigate" }))).status, 403) // the computer's no is its answer
  // It says no to an app's page and files by sending them to the home.
  app.answer = () => ({ status: 303, headers: { location: home + "/.webapps/open/demo" } })
  assert.equal((await app.fetch(asks(origin + "/apps/demo/", { mode: "navigate" }))).status, 403)
  assert.equal((await app.fetch(asks(origin + "/apps/demo/a.js"))).status, 403)
  // Any page can open the address to drop at.
  app.answer = ({ path }) => ({ status: path === "/.webapps/keep" ? 200 : 404 })
  assert.equal((await app.fetch(asks(origin + "/.webapps/drop", { mode: "navigate" }))).status, 204)
  assert.equal(app.caches.all.size, 1)
  app.answer = () => ({ status: 404 })
  assert.match(await get("/.webapps/drop", { mode: "navigate" }), /webapps:dropped/)
  assert.equal(app.caches.all.size, 0)
}
{
  const origin = "https://habcdefghijklmnopqrstuvwxyz.p.example.test"
  const device = open(origin, { "/": "kept home" }), other = open(origin)
  const code = { ...link, c: "ABCDEFGH" }
  for (const one of [device, other]) {
    one.answer = () => ({ status: 303, headers: { location: "/" } })
    assert.equal(await one.ask({ link: code, label: "" }), true)
    one.answer = away
  }
  assert.equal(await device.ask({ version: true }), "kept")
  assert.equal(await device.ask({ version: true, code: code.c }), "kept") // a home screen starts with it each time
  assert.equal(await device.ask({ version: true, code: "ABCDEFGJ" }), false) // a new code is from a computer that is there
  assert.equal(await other.ask({ version: true }), false)
  const visit = () => device.fetch(asks(origin + "/.webapps/home", { mode: "navigate" }))
  assert.equal(await (await visit()).text(), "kept home")
  device.answer = () => ({ status: 204, headers: { "x-webapps-worker": hash } })
  assert.equal(await device.ask({ version: true }), hash)
  device.answer = () => ({ status: 401 })
  // Its home screen may name an earlier worker, which knows nothing of what is kept: this one stays. A new link chooses.
  assert.deepEqual([await device.ask({ version: true, code: code.c }), await device.ask({ version: true, code: "ABCDEFGJ" }), await device.ask({ version: true })],
    [hash, true, true])
  assert.equal((await visit()).headers.get("location"), origin + "/#connect")
  assert.equal(device.caches.all.size, 0) // no longer known there, it opens nothing it kept
}
