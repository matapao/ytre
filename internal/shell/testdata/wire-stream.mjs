// A page here on a socket, and one on a device on its approved stream, on loopback.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { connect } from "../page/js/wires.js";

const [base, origin, local, token, deviceToken] = readFileSync(0, "utf8").split("\n");
const PATH = "/.webapps/wires";
const Native = WebSocket;
globalThis.WebSocket = class extends Native {
  constructor(url, protocol) {
    assert.equal(url, local.replace("http:", "ws:") + PATH);
    super(base.replace("http:", "ws:") + PATH, protocol);
  }
  get url() { return local.replace("http:", "ws:") + PATH; }
};
globalThis.location = new URL(local + "/apps/demo/");
const here = await connect(token, ["screen", "pad.1"]);

globalThis.WebSocket = class { static OPEN = 1; static CONNECTING = 0; constructor() { throw Error("unwrapped socket"); } };
globalThis.location = new URL(origin + "/apps/demo/");
Object.defineProperty(navigator, "serviceWorker", { value: { controller: { scriptURL: origin + "/sw-" + "a".repeat(43) + ".js" } } });
const request = fetch;
globalThis.fetch = (path, init) => {
  assert.equal(path, PATH);
  assert.equal(init.credentials, "omit");
  assert.equal(init.redirect, "error");
  return request(base + path, init);
};
await assert.rejects(connect(token, ["screen"]), /binding failed/); // the app's token isn't a device's
const there = await connect(deviceToken, ["pad.1"]);
try {
  there.send(1, Uint8Array.of(7));
  assert.deepEqual([...(await here.read(2)).bytes], [7]);
  const [screen] = await there.add(["screen"]);
  const full = new Uint8Array(65536).fill(3);
  here.send(1, full);
  assert.deepEqual((await there.read(screen)).bytes, full);
  there.remove(1);
  here.send(2, Uint8Array.of(8)); // nobody has it now
  here.send(1, Uint8Array.of(9));
  assert.deepEqual([...(await there.read(screen)).bytes], [9]);
  const revoked = there.read(screen);
  process.stdout.write("connected\n");
  await assert.rejects(revoked, /closed/);
  assert.equal(there.closed, true);
  assert.equal(here.closed, false);
} finally {
  there.close();
  here.close();
}
