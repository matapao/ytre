// WebCrypto against the actual Go handler. Simulate a gateway that can
// modify either HTTP leg, but has neither endpoint's private key.
import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
// The current client, or the one of devices paired earlier.
const { exchange } = await import(process.argv[2])
const first = process.argv[2] === "./client.js" ? 3 : 1

const { subtle } = crypto
const [url, pin] = readFileSync(0, "utf8").split("\n")
globalThis.location = { origin: "https://page.test" }
const server = new Uint8Array(Buffer.from(pin, "hex"))
const generate = () => subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"])
const device = await generate()
const point = async key => new Uint8Array(await subtle.exportKey("raw", key.publicKey))
const pub = await point(device)
const bytes = text => new TextEncoder().encode(text)
const marker = bytes("synthetic-private-channel-content")
const expect = new Uint8Array([...pub, ...marker])
const fetchHTTP = globalThis.fetch
const run = async (data = marker, key = server, pair = device, signal) => {
    const stream = await exchange(url, key, pair, data, signal)
    return new Uint8Array(await new Response(stream).arrayBuffer())
}

let tamper, recorded, secondPosts = 0
// How many of the next POSTs nobody answers, and those there were.
let silent = 0
const unanswered = []
globalThis.fetch = async (target, init) => {
    assert.equal(target, url)
    assert.equal(init.redirect, "error")
    assert.equal(init.credentials, "omit")
    assert.equal(init.referrerPolicy, "no-referrer")
    const body = init.body
    assert(!Buffer.from(body).includes(marker))
    assert(!Buffer.from(body).includes(pub))
    const opening = body[0] === first
    if (!opening) secondPosts++
    if (silent) {
        silent--
        unanswered.push(body[0])
        return new Promise((_, no) => {
            const end = () => no(init.signal.reason)
            if (init.signal.aborted) end()
            else init.signal.addEventListener("abort", end)
        })
    }
    const changeOrigin = tamper === (opening ? "hello origin" : "request origin")
    init.headers.Origin = changeOrigin ? "https://other.test" : location.origin
    if (!opening) {
        assert.equal(body[0], first + 1)
        if (tamper === "ciphertext") body[40] ^= 1
        if (tamper === "other version") body[0] = first === 3 ? 2 : 4
        if (tamper === "request tag") body[body.length - 1] ^= 1
        if (tamper === "selector") body[1] ^= 1
        if (tamper === "request path") target += "/other"
        if (tamper === "race") {
            const copies = await Promise.all(Array.from({ length: 12 }, () => fetchHTTP(target, init)))
            assert.equal(copies.filter(x => x.status === 400).length, 11)
            return copies.find(x => x.status === 200)
        }
    }
    const res = await fetchHTTP(target, init)
    if (!tamper || !res.ok) return res
    let b = new Uint8Array(await res.arrayBuffer())
    assert(!Buffer.from(b).includes(marker))
    assert(!Buffer.from(b).includes(pub))
    if (opening) {
        if (tamper === "hello signature") b[b.length - 1] ^= 1
        if (tamper === "record") recorded = b
        if (tamper === "replay hello") b = recorded
        if (tamper === "hello key") b[70] ^= 1
        if (tamper === "extra hello") b = new Uint8Array([...b, 0])
    } else {
        // The reply sends a device point, echo and authenticated EOF.
        const size = pub.length + 20
        if (tamper === "reply tag") b[size - 1] ^= 1
        if (tamper === "reply size") b[0] = 255
        if (tamper === "final tag") b[b.length - 1] ^= 1
        if (tamper === "truncated") b = b.slice(0, -20)
        if (tamper === "extra reply") b = new Uint8Array([...b, 0])
        if (tamper === "replayed record") b = new Uint8Array([...b.slice(0, size), ...b])
        if (tamper === "reordered") b = new Uint8Array([...b.slice(size, -20), ...b.slice(0, size), ...b.slice(-20)])
    }
    if (tamper === "fragmented") {
        return new Response(new ReadableStream({
            start(controller) {
                for (const value of b) controller.enqueue(Uint8Array.of(value))
                controller.close()
            },
        }), { headers: res.headers })
    }
    return new Response(b, { headers: res.headers })
}

for (tamper of ["record", "fragmented", "race"]) assert.deepEqual(await run(), expect)
const before = secondPosts
tamper = ""
await assert.rejects(run(marker, await point(await generate())))
for (tamper of ["hello signature", "hello key", "extra hello", "replay hello", "hello origin"]) {
    await assert.rejects(run(), undefined, tamper)
}
assert.equal(secondPosts, before, "no signed request until the server proves its identity")
tamper = ""
await assert.rejects(run(marker, server, { publicKey: (await generate()).publicKey, privateKey: device.privateKey }))
for (tamper of ["selector", "ciphertext", "other version", "request tag", "request path", "request origin", "reply tag", "reply size",
    "truncated", "extra reply", "final tag", "replayed record", "reordered"]) {
    await assert.rejects(run(), undefined, tamper)
}
tamper = ""
await assert.rejects(run(bytes("abort")))
await assert.rejects(run(new Uint8Array(64 * 1024 * 1024 + 32768 + 1)))
assert.deepEqual(await run(bytes("empty")), new Uint8Array())
await Promise.all(Array.from({ length: 20 }, async (_, i) => {
    const keys = await generate()
    const payload = new Uint8Array(131072 + i).fill(i)
    const output = await run(payload, server, keys)
    assert.deepEqual(output.slice(0, pub.length), await point(keys))
    assert.deepEqual(output.slice(pub.length), payload)
}))
const reader = (await exchange(url, server, device, bytes("wait"))).getReader()
assert.deepEqual((await reader.read()).value, pub)
await reader.cancel()

// The first POST changes nothing, so one that nobody answers in time is given
// up and made once more. The one with the request is made once, and waits.
if (first === 3) {
    const { setTimeout, clearTimeout } = globalThis
    const timers = new Map(), limits = []
    globalThis.setTimeout = (done, ms, ...rest) => {
        if (ms !== 10_000 && ms !== 20_000) return setTimeout(done, ms, ...rest)
        const timer = {} // it passes when the test says so
        timers.set(timer, done)
        limits.push(ms)
        return timer
    }
    globalThis.clearTimeout = timer => {
        timers.delete(timer)
        clearTimeout(timer)
    }
    const asked = async n => { while (unanswered.length < n) await new Promise(setImmediate) }
    const pass = () => { for (const done of timers.values()) done() }
    const start = (n, signal) => {
        silent = n
        unanswered.length = limits.length = 0
        const result = run(marker, server, device, signal)
        result.catch(() => {})
        return result
    }
    let result = start(1)
    await asked(1)
    pass()
    assert.deepEqual(await result, expect)
    assert.deepEqual(limits, [10_000, 20_000])
    result = start(2)
    await asked(1)
    pass()
    await asked(2)
    pass()
    await assert.rejects(result, { name: "AbortError" })
    // Who asked can leave before the time is up, and is asked for no more.
    const leaves = new AbortController()
    result = start(1, leaves.signal)
    let left = false
    result.catch(() => { left = true })
    await asked(1)
    leaves.abort()
    for (let i = 0; i < 100 && !left; i++) await new Promise(setImmediate)
    assert(left, "who left still waits")
    await assert.rejects(result, { name: "AbortError" })
    await assert.rejects(start(1, leaves.signal), { name: "AbortError" })
    assert.deepEqual(unanswered, [3])
    assert.equal(timers.size, 0, "a limit outlived its POST")
}
