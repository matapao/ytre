// Exercise the shipped module. Only the browser side needs Node. The Go test
// supplies an ephemeral loopback socket to the public app through its edge.
import { readFileSync } from "node:fs";

const [socket, page, marker] = JSON.parse(readFileSync(0, "utf8"));
let key;
globalThis.WebSocket = class extends WebSocket {
  constructor(_url, protocol) { super(socket, protocol); }
  send(data) {
    // Check what goes before WebSocket masking. The hub can undo it.
    const text = typeof data === "string" ? data : Buffer.from(data).toString("latin1");
    if (text.includes(marker) || key && text.includes(key)) process.exit(3);
    super.send(data);
  }
};
class Storage {
  #all = new Map();
  getItem(k) { return this.#all.get(k) ?? null; }
  setItem(k, v) { this.#all.set(k, String(v)); }
}
/** The app's module, as the page at href has it. */
async function open(href, name) {
  globalThis.location = new URL(href);
  globalThis.document = Object.assign(new EventTarget(), { hidden: false });
  globalThis.addEventListener = () => {};
  for (const store of ["sessionStorage", "localStorage"]) Object.defineProperty(globalThis, store, { configurable: true, value: new Storage() });
  return import("../page/js/app.js?" + name);
}
const screen = await open(page, "screen");
const link = await new Promise(resolve => screen.invite("game", "", resolve));
key = link.split(":").at(-1);
const heard = new Promise(resolve => screen.listen("game.steer", resolve));
const pad = await open(link, "pad");
pad.here(pad.invited, { marker });
await new Promise(resolve => screen.who("game", pages => { if (pages[0]?.about.marker === marker) resolve(); }));
pad.send(pad.invited + ".steer", { marker });
if ((await heard).marker !== marker) process.exit(4);
// Return the throwaway key only to the parent, for its capture check.
process.stdout.write(key, () => process.exit(0));
