// Exercise browser cryptography and the real gateway. Only the dial target
// is replaced. A browser supplies the Origin header itself.
import assert from "node:assert/strict"
import { readFileSync } from "node:fs"
import { createInterface } from "node:readline"
import { runInNewContext } from "node:vm"
import { exchange } from "../../channel/client.js"

const events = createInterface({input:process.stdin})[Symbol.asyncIterator]()
const next = async () => JSON.parse((await events.next()).value)
const [proxy, link, localCode] = await next()
const home = new URL(link)
const f = new URLSearchParams(home.hash.slice(1))
const key = Uint8Array.from(Buffer.from(f.get("k"),"base64url"))
const endpoint = "https://" + f.get("n") + "/.webapps/channel"
const pair = () => crypto.subtle.generateKey({name:"ECDSA", namedCurve:"P-256"}, false, ["sign","verify"])
const owner = await pair(), child = await pair(), stranger = await pair()
const network = fetch
globalThis.fetch = (url, init) => {
  assert.equal(url,endpoint)
  return network(proxy, {...init, headers:{...init.headers, Origin: location.origin}})
}
const request = (page, keys) => async (path, method = "GET", headers = {}, body = "") => {
  globalThis.location = page
  const raw = new TextEncoder().encode(JSON.stringify({method, path, headers})+"\n"+body)
  const stream = await exchange(endpoint,key,keys,raw)
  const reader = stream.getReader()
  const meta = JSON.parse(new TextDecoder().decode((await reader.read()).value))
  assert.equal(meta.headers["Set-Cookie"],undefined)
  const chunks = []
  for (;;) {
    const {done,value} = await reader.read()
    if (done) break
    chunks.push(value)
  }
  return {...meta,body:Buffer.concat(chunks).toString()}
}
const main = request(home,owner)
const redeem = (code, name = "private-marker") => main("/.webapps/pair","POST",{"content-type":"application/x-www-form-urlencoded"},"name="+name+"&code="+code)
assert.equal((await redeem(localCode)).status,403)
assert.equal((await redeem(f.get("c"),"")).status,400) // the page asks for a name then
assert.equal((await redeem(f.get("c"))).status,303)
for (const name of [undefined,""]) assert.equal((await redeem(f.get("c"),name)).status,403) // no name helps a used one
assert.equal((await main("/shell/seat")).status,403)
assert.equal((await main("/.webapps/worker")).status,401)
console.log("approve")
assert(await next())
const version = await main("/.webapps/worker")
assert.equal(version.status,204)
assert.equal(version.headers["X-WebApps-Worker"],f.get("h"))
assert.equal((await request(home,stranger)("/.webapps/worker")).status,401)
const seat = JSON.parse((await main("/shell/seat")).body)
assert.equal(seat.seat,"device")
assert.equal((await request(home,stranger)("/shell/seat")).status,401)
const appList = await main("/shell/apps","GET",{authorization:"Bearer "+seat.token})
assert.deepEqual(JSON.parse(appList.body).apps.map(a => a.id),["demo"])
assert.equal((await main("/.webapps/open/other","HEAD")).status,404)
const pass = new URL((await main("/.webapps/open/demo")).headers.Location)
assert.notEqual(pass.origin,home.origin)
assert.equal(pass.pathname,"/")
assert.equal(pass.search,"")
const fields = new URLSearchParams(pass.hash.slice(1))
assert.equal(fields.get("o"),home.origin)
// By the link, the device can tell that the app's address is this computer's.
const belongs = runInNewContext(readFileSync(new URL("../../pagehost/address.js",import.meta.url),"utf8")+";belongs",{location:pass,crypto,TextEncoder})
assert.equal(await belongs(Object.fromEntries(fields)),true)
assert.equal(await belongs({...Object.fromEntries(fields),k:"another"}),false)
const app = request(pass,child)
const enter = "/.webapps/enter?pass="+fields.get("p")
assert.equal((await app(enter)).status,303)
assert.equal((await app(enter)).status,403)
const launch = "/.webapps/launch"
assert.equal((await request(pass,owner)(launch)).status,401)
assert.equal((await request(home,child)("/shell/seat")).status,401)
const token = (await app(launch)).headers.Location.split("#token=")[1]
assert.match(token,/^[a-f0-9]{64}$/)
assert.equal((await app(new URL("/apps/demo/Photo (1).svg",pass).pathname)).status,200)
// The worker answers for the app's own pages alone. One in a sandbox of its own would ask the page host for its files.
const policy = async path => (await app(path)).headers["Content-Security-Policy"]
assert.match(await policy("/apps/demo/game/"),/^sandbox allow-scripts .*, default-src 'unsafe-inline' 'wasm-unsafe-eval' data: blob:$/)
assert.doesNotMatch(await policy("/apps/demo/"),/sandbox|,/)
const auth = {authorization:"Bearer "+token}
const path = "/shell/apps/demo/state"
assert.equal((await app(path,"GET",{authorization:"Bearer "+seat.token})).status,401)
const rev = (await app(path,"GET",auth)).headers.ETag
const put = () => app(path,"PUT",{...auth,"content-type":"application/json","if-match":rev},'{"value":"private-marker"}')
assert.equal((await put()).status,204)
assert.equal((await put()).status,412)
const reads = await Promise.all(Array.from({length:16}, () => app(path,"GET",auth)))
assert(reads.every(r => r.status===200 && JSON.parse(r.body).value==="private-marker"))
for (const url of ["/shell/apps/other/state","/shell/remote","/shell/seat","/mcp","/oauth/token"]) {
  assert((await app(url,"GET",auth)).status >= 400)
}
// What the person chose to keep on the device comes the same way: the page that stores it, and what there is to store.
assert.equal((await app("/.webapps/keep")).status,404)
console.log("keep")
assert(await next())
const list = JSON.parse((await app("/.webapps/keep")).body)
assert.equal(list.files["/apps/demo/"],"/apps/demo/index.html")
assert.equal((await app("/.webapps/keeping")).status,200)
assert.notEqual((await request(pass,stranger)("/.webapps/keep")).status,200)
const [kept] = JSON.parse((await main("/shell/apps","GET",{authorization:"Bearer "+seat.token})).body).apps
assert.deepEqual([kept.keep.origin,kept.keep.build],[pass.origin,list.build])
const homeList = JSON.parse((await main("/.webapps/keep")).body)
assert.equal(homeList.apps[0].page,pass.origin+"/apps/demo/")
console.log("forget")
assert(await next())
assert.equal((await main("/shell/seat")).status,401)
assert.equal((await app(path,"GET",auth)).status,401)
process.stdin.destroy()
