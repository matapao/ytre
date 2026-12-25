// Run the embedded Home loader. Its current worker reports the version
// authorized by the paired shell. Simulate the static host and browser.
import assert from "node:assert/strict"
import { createHash } from "node:crypto"
import { readFileSync } from "node:fs"
import { Script } from "node:vm"
import { qrModules } from "./qr.js"

const source = readFileSync(0, "utf8").split("<script>")[1].split("</script>")[0]
const loader = new Script(source, { filename: "index.html" })
const origin = "https://habcdefghijklmnopqrstuvwxyz.p.example.test"
const digest = bytes => createHash("sha256").update(bytes).digest("base64url")
const url = hash => origin + "/sw-" + hash + ".js"

// The oldest browsers don't count parameters.
class Parameters extends URLSearchParams {
  get size() { return undefined }
}

// takes is what the worker says of the link's code from a device of this name. sees is the code before the camera.
// An app opens at its own address, in a frame of the home it says, in a browser that has known this computer there.
async function open(from, to, { bytes = to, link, fragment, active = false, asleep = false, keeps = false, kept, language = "en", takes = () => true, sees, app, known } = {}) {
  const events = [], names = []
  const sw = new EventTarget()
  function control(worker) {
    sw.controller = worker
    events.push(["controllerchange", worker.scriptURL])
    sw.dispatchEvent(new Event("controllerchange"))
  }
  function worker(scriptURL) {
    return {
      scriptURL,
      postMessage(data, [port]) {
        events.push([data.version ? "version" : data.claim ? "claim" : "start", scriptURL])
        if (data.claim) control(this)
        if (data.link?.c) names.push(data.label)
        port.postMessage(data.version ? (keeps ? "kept" : !asleep && digest(to)) : !data.link?.c || takes(data.label))
      },
    }
  }
  if (from) sw.controller = worker(url(digest(from)))
  sw.register = async (path, options) => {
    events.push(["register", path, options.updateViaCache])
    // Another tab may already have activated the requested worker.
    if (active) return { active: worker(path) }
    setImmediate(() => control(worker(path)))
    return { active: sw.controller }
  }
  const indexedDB = { open() {
    const get = () => {
      const got = {}
      queueMicrotask(() => { got.result = known; tx.oncomplete() })
      return got
    }
    const tx = { objectStore: () => ({ get }) }, opening = { result: { transaction: () => tx, close() {} } }
    queueMicrotask(() => opening.onsuccess())
    return opening
  } }
  const self = { indexedDB }
  const location = new URL(app?.origin ?? origin)
  location.hash = fragment ?? (link ? "n=gateway&k=pin&c=ABCDEFGH&h=" + link : "app=demo")
  const left = Promise.withResolvers()
  location.replace = path => {
    events.push(["navigate", path])
    left.resolve()
  }
  location.reload = () => {
    events.push(["reload", location.hash])
    left.resolve()
  }
  const form = { querySelector: () => ({}) }
  const status = {}, name = {}, act = { hidden: true }
  const track = { stop() { events.push(["camera off"]) } }
  const video = { hidden: true, play() {}, videoWidth: 640, videoHeight: 480 }
  const canvas = { getContext: () => ({ drawImage() {}, getImageData: (x, y, width, height) => ({ data: picture(sees, width, height) }) }) }
  const notes = new Map(kept ? [["webapps-kept", JSON.stringify(kept.places)]] : []), heard = []
  const parent = app ? { postMessage(data, to) {
    events.push(["home", data])
    if (data === "webapps:ready" && to === app.home) for (const hear of heard) hear({ source: parent, origin: to, data: "webapps:frame" })
  } } : self
  await loader.runInNewContext({
    caches: self.caches = { keys: async () => kept?.home ? ["webapps-kept-1"] : [] },
    localStorage: { getItem: key => notes.get(key) ?? null, setItem: (key, value) => { notes.set(key, value) } },
    addEventListener: (type, hear) => { if (type === "message") heard.push(hear) }, removeEventListener() {},
    self, top: app ? parent : self, parent, indexedDB, location, crypto, btoa, URL, URLSearchParams: Parameters, MessageChannel, setTimeout, clearTimeout,
    navigator: { serviceWorker: sw, language, mediaDevices: sees !== undefined && { getUserMedia: async () => {
      if (!sees) throw new Error("not allowed")
      return { active: true, getTracks: () => [track] }
    } } },
    matchMedia: () => ({ matches: true }), Uint8ClampedArray, TextDecoder, TextEncoder,
    history: { replaceState(state, title, to) { location.hash = to.slice(1) } },
    document: { documentElement: {}, body: { append: frame => {
      events.push(["frame", frame.src])
      for (const hear of heard) hear({ data: "webapps:dropped", origin: new URL(frame.src).origin })
    } }, createElement: name => name === "iframe" ? {} : canvas, querySelector: selector => ({ form, video, "#status": status, "#act": act })[selector] ?? name },
    fetch(path, options) {
      events.push(["fetch", path, options.credentials, options.cache, options.redirect, options.referrerPolicy])
      return new Response(bytes)
    },
  })
  await new Promise(setImmediate)
  return { events, notes, names, form, act, video, left: left.promise, said: () => status.textContent, status: status.textContent, submit(value) {
    name.value = value
    form.onsubmit({ preventDefault() {} })
    return left.promise
  } }
}
/** A code as large as fits, straight on. */
function picture(text, width, height) {
  const { size, dark } = qrModules(text), pixels = new Uint8ClampedArray(width * height * 4).fill(255), each = Math.floor(width / (size + 8))
  dark.forEach((on, i) => {
    if (on) for (let y = 0; y < each; y++) pixels.fill(0, (((Math.floor(i / size) + 4) * each + y) * width + (i % size + 4) * each) * 4, (((Math.floor(i / size) + 4) * each + y) * width + (i % size + 5) * each) * 4)
  })
  return pixels
}
const steps = async (...given) => (await open(...given)).events

const previous = "// previous"
const current = "// current"
const a = url(digest(previous))
const b = url(digest(current))
const preflight = target => ["fetch", target, "omit", "no-store", "error", "no-referrer"]
const resume = ["navigate", "/.webapps/home#app=demo"]

assert.deepEqual(await steps(previous, current), [
  ["version", a], preflight(b), ["register", b, "none"],
  ["controllerchange", b], ["start", b], resume,
])
assert.deepEqual(await steps(current, previous, { active: true }), [
  ["version", b], preflight(a), ["register", a, "none"],
  ["claim", a], ["controllerchange", a], ["start", a], resume,
])
assert.deepEqual(await steps(current, current), [["version", b], ["start", b], resume])
assert.deepEqual(await steps(previous, current, { bytes: "altered" }), [["version", a], preflight(b)])

// A link that names another worker than the shell's was made before its last update. The device goes on to its home.
const home = ["navigate", "/.webapps/home"]
for (const [from, before] of [[current, [["version", b]]], [previous, [["version", a], preflight(b), ["register", b, "none"], ["controllerchange", b]]]]) {
  const { events, names } = await open(from, current, { link: digest(previous) })
  assert.deepEqual([events, names], [[...before, ["start", b], home], []])
}

// A paired device whose computer doesn't answer is told so, and not to pair again.
for (const [language, words] of [["en", /doesn't answer/], ["nb", /svarer ikke/], ["nn", /svarer ikke/]]) {
  const { events, form, status } = await open(current, current, { asleep: true, language })
  assert.deepEqual(events, [["version", b]])
  assert.equal(form.hidden, true)
  assert.match(status, words)
}
// Nor does one that opens for the first time from a home screen lose what it starts with.
{
  const { events, form, act, status } = await open(null, current, { link: digest(current), takes: () => "away" })
  assert.deepEqual([form.hidden, act.hidden, act.textContent], [true, false, "Try again"])
  assert.match(status, /doesn't answer/)
  act.onclick()
  assert.deepEqual(events.at(-1), ["reload", "#n=gateway&k=pin&c=ABCDEFGH&h=" + digest(current)])
}
// One that isn't known any more, or has a code that was used, connects again: by a pasted link, or by the camera.
for (const given of [{ from: current, fragment: "connect" }, { from: null, link: digest(current), takes: () => "used" }, { from: null, fragment: "" }]) {
  const { events, form, act, status } = await open(given.from, current, { sees: "", ...given })
  assert.equal(events.some(([step]) => step === "navigate"), false)
  assert.deepEqual([form.hidden, act.hidden, act.textContent], [false, false, "Scan the QR code"])
  assert.match(status, /^Connect this device/)
}
{
  const link = "/#c=ABCDEFGH&h=" + digest(current) + "&k=pin&n=gateway"
  const at = await open(current, current, { fragment: "connect", sees: origin + link })
  at.act.onclick()
  await at.left
  assert.deepEqual(at.events, [["camera off"], ["reload", link.slice(1)]])
  assert.equal(at.video.hidden, true)
  for (const [sees, words] of [["", /can't be used/], ["https://habcdefghijklmnopqrstuvwxya.p.example.test" + link, /another address/], ["hello", /another address/]]) {
    const { act, form, said } = await open(current, current, { fragment: "connect", sees })
    await act.onclick()
    assert.match(said(), words)
    assert.deepEqual([form.hidden, act.disabled, act.textContent], [false, false, "Scan the QR code"])
  }
}
// With no camera there is the link alone.
assert.equal((await open(current, current, { fragment: "connect" })).act.hidden, true)


// A new device gives a name, unless the person named and approved it as they made the code: no one may be at that one.
const paired = [preflight(b), ["register", b, "none"], ["controllerchange", b], ["start", b]]
{
  const { events, names } = await open(null, current, { link: digest(current) })
  assert.deepEqual([events, names], [[...paired, home], [""]])
}
{
  // An earlier worker says only that it didn't work.
  for (const lacks of ["name", false]) {
    const { events, names, form, submit } = await open(null, current, { link: digest(current), takes: name => name !== "" || lacks })
    assert.deepEqual([events, names, form.hidden], [paired, [""], false])
    await submit(" My phone ")
    assert.deepEqual([events, names], [[...paired, ["start", b], home], ["", "My phone"]])
  }
}

// An app's own code lets the device in and leads on to the app, without what let it in. One that is paired goes the same way.
{
  const target = "webapps.open=" + encodeURIComponent("https://aabcdefghijklmnopqrstuvwxyz.p.example.test/apps/demo/pad/") + "&webapps.fragment=" + encodeURIComponent("space=1&key=2")
  const fragment = target + "&n=gateway&k=pin&c=ABCDEFGH&h=" + digest(current), on = ["navigate", "/.webapps/home#" + target]
  const { events, names } = await open(null, current, { fragment })
  assert.deepEqual([events, names], [[...paired, on], [""]])
  assert.deepEqual(await steps(current, current, { fragment }), [["version", b], ["start", b], on])
  assert.deepEqual(await steps(current, current, { fragment, keeps: true }), [["version", b], on])
  const late = await open(null, current, { fragment, takes: () => "used" })
  assert.equal(late.events.some(([step]) => step === "navigate"), false)
  assert.match(late.status, /no longer good/)
  assert.deepEqual((await open(null, current, { fragment: fragment.replace("&k=pin", "") })).events, [])
}

// An app's page fetches the worker and starts for its own computer alone (worker.test.mjs has what it asks), in the frame
// of its home. For another it does nothing but say that the app can't open here.
{
  const home = origin, other = home.replace("//ha", "//hb"), pin = "A".repeat(87)
  const said = { n: "gateway", k: pin, h: digest(current), p: "pass", b: "binding", o: home }, salt = { s: "abcdefghijklmnopqrstuvwxyz" }
  const app = async (at, link, known) => {
    const { events, status } = await open(null, current, { app: { origin: at, home: link.o }, fragment: new URLSearchParams(link).toString(), known })
    assert.equal(/^Open this app again/.test(status), !events.length)
    return events
  }
  const opened = at => [["home", "webapps:ready"], ["fetch", at + "/sw-" + digest(current) + ".js", ...preflight("").slice(2)],
    ["register", at + "/sw-" + digest(current) + ".js", "none"], ["controllerchange", at + "/sw-" + digest(current) + ".js"],
    ["start", at + "/sw-" + digest(current) + ".js"], ["home", "webapps:opened"]]
  const own = "https://a2222h2l5tqhbcugh4c33lks4ge.p.example.test", earlier = "https://aabcdefghijklmnopqrstuvwxyz.p.example.test"
  assert.deepEqual(await app(own, { ...said, ...salt }), opened(own))
  for (const link of [said, { ...said, ...salt, k: "B" + pin.slice(1) }, { ...said, ...salt, o: other }]) assert.deepEqual(await app(own, link), [])
  const first = { pin, name: "gateway", parent: home }
  assert.deepEqual([await app(earlier, said), await app(earlier, said, first)], [opened(earlier), opened(earlier)])
  for (const link of [{ ...said, k: "B" + pin.slice(1) }, { ...said, n: "another" }, { ...said, o: other }]) assert.deepEqual(await app(earlier, link, first), [])
}

// Its computer is away, and the device keeps a home of its own: that opens, where it was to go.
assert.deepEqual(await steps(current, current, { keeps: true }), [["version", b], resume])
assert.deepEqual(await steps(current, current, { keeps: true, link: digest(current) }), [["version", b], ["navigate", "/.webapps/home"]])

// No longer known, it has each app's address drop what it keeps, once the worker has dropped the home's.
{
  const places = { a: { origin: "https://a1.p.example.test", build: "1" }, b: { origin: "https://a2.p.example.test", build: "1" } }
  const gone = await open(current, current, { fragment: "connect", kept: { places } })
  assert.deepEqual(gone.events, [["frame", "https://a1.p.example.test/.webapps/drop"], ["frame", "https://a2.p.example.test/.webapps/drop"]])
  assert.equal(gone.notes.get("webapps-kept"), "{}")
  assert.deepEqual((await open(current, current, { fragment: "connect", kept: { places, home: true } })).events, [])
}
