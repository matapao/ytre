// The page's client of names over plain HTTP, run by seal_test.go against the Go side: node sealed.test.mjs WS-URL.
import assert from "node:assert/strict";

const KEY = Buffer.from("a key of thirty-two bytes, yes! ").toString("base64url"), kept = new Map();
Object.assign(globalThis, {
  location: new URL(`http://192.0.2.7:47101/apps/walls/index.html#webapps.seal=${KEY}`),
  localStorage: { setItem: (k, v) => kept.set(k, v), getItem: (k) => kept.get(k) ?? null },
});
Object.defineProperty(crypto, "subtle", { configurable: true, value: undefined });
const wire = [];
class Tapped extends WebSocket {
  constructor(...args) {
    super(...args);
    this.addEventListener("message", (e) => wire.push(Buffer.from(e.data)));
  }
  send(data) { wire.push(Buffer.from(data)); super.send(data); }
}
const js = "../shell/page/js/names.js";
const open = async (module, got) => {
  const names = new module.Names(process.argv[2], { got, who() {}, refused() {}, lost() {} }, Tapped);
  await names.start();
  await names.be(module.secret());
  return names;
};
const first = await import(js);
const heard = Promise.withResolvers(), big = new Uint8Array(2 << 20).fill(7);
const screen = await open(first, (m) => heard.resolve(m));
// Loaded again, its address may no longer have the key.
globalThis.location = new URL("http://192.0.2.7:47101/apps/walls/index.html");
const pad = await open(await import(js + "?again"), () => {});
const at = "~" + screen.me;
for (const c of [screen, pad]) c.seals.set(at, await first.readKey(KEY));
const invite = first.secret();
await screen.ask("invite", { at: at + ".wall", invite });
await pad.ask("enter", { at: at + ".wall", invite });
await screen.ask("listen", { names: [at + ".wall"] });
assert.ok(pad.send(at + ".wall", big));
assert.deepEqual((await heard.promise).data, big);
const all = Buffer.concat(wire);
assert.ok(wire.length > 8 && all.length > 4 << 20);
for (const readable of ["invite", "wall", screen.me, invite, KEY]) assert.ok(!all.includes(readable), readable + " can be read on the way");
screen.end();
pad.end();
console.log("passed");
