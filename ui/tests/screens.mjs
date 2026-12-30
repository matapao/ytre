// One app on several screens (ui/screens.ts): the rules in Node, and the sample app in screens/ on several screens in
// headless Chrome, with a made-up room between them.
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { promisify } from "node:util";
import { chosen, freeScenes, holders, inputs, nextChoice, screenOf, shownOn, split, unused, wayIn, wayText } from "../../internal/shell/page/js/screens.js";
import { arrange } from "../../internal/shell/page/js/layout.js";

const seats = ["a", "b", "c", "d", "e"].map((id) => ({ id, mark: id, name: id, single: true }));
const pages = ["p", "q"].map((id) => ({ id, mark: id, name: id }));
const at = (n, o = {}) => ({ n, connected: true, screen: { shows: [], holds: [], steers: null, shape: 1.6, used: false, ...o } });
const hold = (...ids) => ({ holds: ids.map((scene, i) => ({ scene, by: i ? "pad:" + i : "here" })) });

test("every page finds the same holder of a place, in whatever order it hears of them", () => {
  const all = [at(3, hold("a", "b")), at(2, hold("a")), at(5, hold("b"))];
  for (const list of [all, [...all].reverse()]) {
    assert.deepEqual([...holders(list, seats)].sort(), [["a", 2], ["b", 3]]);
    assert.deepEqual(freeScenes(list, seats), ["c", "d", "e"]);
    assert.deepEqual(inputs(list, seats, 3, "a"), []);
    assert.deepEqual(inputs(list, seats, 3, "b"), ["pad:1"]);
  }
});

test("a screen shows what it acts in and what it chose, and no empty place", () => {
  const all = [at(1, { ...hold("b"), shows: "all" }), at(2, { ...hold("a"), shows: ["b", "d", "nowhere"] }), at(3)];
  assert.deepEqual(shownOn(all, seats, 1), ["a", "b"]);
  assert.deepEqual(shownOn(all, seats, 2), ["a", "b"]);
  assert.deepEqual(shownOn(all, seats, 3), []);
  // Five play, and a split holds four: its own are never the ones left out.
  const five = [at(1, { ...hold("e"), shows: "all" }), at(2, hold("a", "b", "c", "d"))];
  assert.deepEqual(shownOn(five, seats, 1), ["a", "b", "c", "e"]);
  assert.deepEqual(shownOn([at(1, { shows: ["q", "p"] })], pages, 1), ["p", "q"]);
});

test("a device steers on the screen it named, and on another once that is gone", () => {
  const phone = at(4, { steers: { scene: "b", of: 2, beside: false } });
  const all = [at(1, hold("a")), at(2, hold("c")), phone];
  assert.deepEqual(inputs(all, seats, 2, "b"), ["device:4"]);
  assert.deepEqual(shownOn(all, seats, 2), ["b", "c"]);
  assert.deepEqual(shownOn(all, seats, 4), []);
  assert.deepEqual(inputs([all[0], phone], seats, 1, "b"), ["device:4"]);
  // Beside whoever has the place: with it, and never in its stead.
  const beside = [at(1, hold("a")), at(4, { steers: { scene: "a", of: 1, beside: true } })];
  assert.deepEqual(inputs(beside, seats, 1, "a"), ["here", "device:4"]);
  assert.deepEqual([...holders(beside, seats)], [["a", 1]]);
  // Two that took one place at once: the later one's inputs count for nothing.
  const both = [at(1, hold("a")), phone, at(5, { steers: { scene: "b", of: 1, beside: false } })];
  assert.deepEqual(inputs(both, seats, 1, "b"), ["device:4"]);
});

test("a device that comes to steer takes up the place nobody uses, and no other", () => {
  const tv = at(1, hold("a"));
  assert.equal(unused([tv], seats, 1), "a");
  assert.equal(unused([at(1, { ...hold("a"), used: true })], seats, 1), "");
  assert.equal(unused([tv, at(2, { steers: { scene: "a", of: 1, beside: true } })], seats, 1), "");
  assert.equal(unused([at(1, { holds: [{ scene: "a", by: "pad:0" }] })], seats, 1), "");
  assert.equal(unused([at(1)], seats, 1), "");
});

test("each place has the choice of whoever has it, and the next is one that nobody has", () => {
  const pick = (scene, choice, by = "here") => ({ holds: [{ scene, by, choice }] });
  const phone = { steers: { scene: "b", of: 1, beside: false, choice: "red" } };
  const all = [at(1, pick("a", "blue")), at(2, phone), at(3, pick("a", "green")), at(4, { steers: { scene: "a", of: 1, beside: true, choice: "green" } })];
  assert.deepEqual([...chosen(all, seats)].sort(), [["a", "blue"], ["b", "red"]]);
  const cars = ["red", "blue", "green"].map((id) => ({ id, name: id }));
  assert.equal(nextChoice(cars, "blue", 1, new Set(["red"])), "green");
  assert.equal(nextChoice(cars, "blue", -1, new Set(["red"])), "green");
  assert.equal(nextChoice(cars, "green", 1, new Set()), "red");
  assert.equal(nextChoice(cars, "green", 1, new Set(["red", "blue"])), "red", "all are taken: just the next");
  assert.equal(nextChoice(cars, "", 1, new Set()), "red");
  assert.equal(nextChoice(cars.slice(0, 1), "red", 1, new Set()), "red");
});

test("what another page tells of itself is taken only where it fits", () => {
  for (const bad of [undefined, null, 1, "x", [], {}, { shows: "some", holds: [] }, { shows: [], holds: {} }]) assert.equal(screenOf(bad), null);
  assert.deepEqual(screenOf({
    shows: ["a", 1, "<b>", "a".repeat(25)], shape: -1, more: true,
    holds: [{ scene: "a", by: "here", x: 1, choice: "<b>" }, { scene: "b", by: "pad:1;" }, { scene: "../", by: "here" }, null],
    steers: { scene: "a", of: "2" },
  }), { shows: ["a"], holds: [{ scene: "a", by: "here" }], steers: null, shape: 1.6, used: false });
  assert.equal(screenOf({ shows: "all", holds: Array(99).fill({ scene: "a", by: "here" }) }).holds.length, 4);
});

test("a link's way in is read whole or not at all, beside what else the address has", () => {
  const way = { room: "r-1", invite: "in_2", key: "K".repeat(43), of: 12, scene: "a", as: "" };
  assert.deepEqual(wayIn("#x=1&" + wayText(way)), way);
  for (const other of [{ ...way, key: "", scene: "" }, { ...way, invite: "", key: "" }, { ...way, scene: "", as: "steer" }])
    assert.deepEqual(wayIn("#" + wayText(other)), other);
  for (const bad of ["", "#token=1", "#webapps.screens=", "#webapps.screens=r~i~k", "#webapps.screens=r~i~k~x~", "#webapps.screens=~i~k~1~", "#webapps.screens=r~i~k~1~a~watch",
    "#webapps.screens=r~i~k~1~A B", "#webapps.screens=r~i~k~1~a~more", "#webapps.screens=r~" + "i".repeat(65) + "~k~1~"]) assert.equal(wayIn(bad), null, bad);
});

test("scenes are split as the shell splits its panes", () => {
  assert.deepEqual(split(0, 1), []);
  assert.deepEqual(split(1, 1), arrange("cols", 1, []).rects);
  assert.deepEqual(split(2, 1.6), arrange("cols", 2, []).rects);
  assert.deepEqual(split(2, 0.5), arrange("rows", 2, []).rects);
  for (const n of [3, 4]) assert.deepEqual(split(n, 1), arrange("grid", n, []).rects);
});

const browser = [process.env.CHROME_BIN, "/usr/bin/google-chrome", "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"].find((path) => path && existsSync(path));

test("the sample app on several screens", { skip: !browser && !process.env.CI ? "Set CHROME_BIN to run the browser fixtures" : false }, async (t) => {
  assert.ok(browser, "A Chrome or Chromium executable is required for the page checks");
  const read = (file) => readFile(new URL(file, import.meta.url), "utf8");
  // The frames meet in the room of the page round them, and let it see into the sheet.
  const between = `<script>globalThis.WebSocket = Object.assign(parent.RoomSocket, { OPEN: 1, CONNECTING: 0 });
    globalThis.sampleOptions = parent.optionsNext;
    const attach = Element.prototype.attachShadow;
    Element.prototype.attachShadow = function (o) { return attach.call(this, { ...o, mode: "open" }); };</script>`;
  const files = new Map([
    ["/", ["text/html", '<!doctype html><title>screens</title><body><img id="pending" src="/pending" alt=""><script type="module" src="/fixture.js"></script>']],
    ["/fixture.js", ["text/javascript", await read("screens-fixture.js")]],
    ["/apps/pages/", ["text/html", (await read("screens/index.html")).replace("<body>", "<body>" + between)]],
    ["/apps/pages/places.html", ["text/html", (await read("screens/places.html")).replace("<body>", "<body>" + between)]],
    ["/apps/pages/pages.js", ["text/javascript", await read("screens/pages.js")]],
    ["/apps/pages/pages.css", ["text/css", await read("screens/pages.css")]],
  ]);
  for (const name of ["screens", "layout", "qr", "rooms"]) files.set(`/.webapps/${name}.js`, ["text/javascript", await read(`../../internal/shell/page/js/${name}.js`)]);
  const server = createServer((req, res) => {
    if (req.url === "/pending") return; // the page counts as loading until the fixture is done
    const [type, body] = files.get(req.url.split("?")[0]) ?? [];
    if (!type) return res.writeHead(404).end();
    // A public address names the home round it.
    const home = req.method === "HEAD" && req.url.includes("?public") ? { "WebApps-Home": "http://" + req.headers.host } : {};
    res.writeHead(200, { "Content-Type": type + ";charset=utf-8", ...home }).end(req.method === "HEAD" ? "" : body);
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  t.after(() => { server.closeAllConnections(); server.close(); });
  const profile = await mkdtemp(join(tmpdir(), "ytre-screens-"));
  try {
    const { stdout } = await promisify(execFile)(browser, [
      "--headless", "--use-mock-keychain", "--disable-background-networking", "--disable-extensions", "--disable-component-update",
      "--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-default-apps", "--no-proxy-server",
      "--host-resolver-rules=MAP * ~NOTFOUND,EXCLUDE 127.0.0.1", "--user-data-dir=" + profile, "--window-size=1280,900", "--lang=en",
      "--dump-dom", "http://127.0.0.1:" + server.address().port + "/",
    ], { timeout: 45000 });
    assert.equal(stdout.match(/<pre id="result">([\s\S]*?)<\/pre>/)?.[1], "passed");
  } finally {
    await rm(profile, { recursive: true, force: true, maxRetries: 3 });
  }
});
