// Run the embedded Home loader. Its current worker reports the version
// authorized by the paired shell. Simulate the static host and browser.
import assert from "node:assert/strict"
import { createHash } from "node:crypto"
import { readFileSync } from "node:fs"
import { Script } from "node:vm"

const source = readFileSync(0, "utf8").split("<script>")[1].split("</script>")[0]
const loader = new Script(source, { filename: "index.html" })
const origin = "https://habcdefghijklmnopqrstuvwxyz.p.example.test"
const digest = bytes => createHash("sha256").update(bytes).digest("base64url")
const url = hash => origin + "/sw-" + hash + ".js"

// The oldest browsers don't count parameters.
class Parameters extends URLSearchParams {
  get size() { return undefined }
}

// takes is whether the shell takes the link's code from a device of this name.
async function open(from, to, { bytes = to, link, active = false, asleep = false, language = "en", takes = () => true } = {}) {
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
        port.postMessage(data.version ? !asleep && digest(to) : !data.link?.c || takes(data.label))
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
  const self = { indexedDB: {} }
  const location = new URL(origin)
  location.hash = link ? "n=gateway&k=pin&c=ABCDEFGH&h=" + link : "app=demo"
  const left = Promise.withResolvers()
  location.replace = path => {
    events.push(["navigate", path])
    left.resolve()
  }
  const form = { querySelector: () => ({}) }
  const status = {}, name = {}
  await loader.runInNewContext({
    self, top: self, location, crypto, btoa, URL, URLSearchParams: Parameters, MessageChannel, setTimeout, clearTimeout,
    navigator: { serviceWorker: sw, language },
    history: { replaceState() { location.hash = "" } },
    document: { documentElement: {}, querySelector: selector => selector === "form" ? form : selector === "#status" ? status : name },
    fetch(path, options) {
      events.push(["fetch", path, options.credentials, options.cache, options.redirect, options.referrerPolicy])
      return new Response(bytes)
    },
  })
  return { events, names, form, status: status.textContent, submit(value) {
    name.value = value
    form.onsubmit({ preventDefault() {} })
    return left.promise
  } }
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

// A new device gives a name, unless the person named and approved it as they made the code: no one may be at that one.
const paired = [preflight(b), ["register", b, "none"], ["controllerchange", b], ["start", b]]
{
  const { events, names } = await open(null, current, { link: digest(current) })
  assert.deepEqual([events, names], [[...paired, home], [""]])
}
{
  const { events, names, form, submit } = await open(null, current, { link: digest(current), takes: name => name !== "" })
  assert.deepEqual([events, names, form.hidden], [paired, [""], false])
  await submit(" My phone ")
  assert.deepEqual([events, names], [[...paired, ["start", b], home], ["", "My phone"]])
}
