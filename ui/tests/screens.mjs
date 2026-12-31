// One app on several screens (ui/screens.ts): the rules in Node, and the sample app in screens/ on several screens in
// headless Chrome, with the names they meet by kept in the page round them.
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { promisify } from "node:util";

// The module reads the address of the page it is in.
globalThis.location = new URL("http://demo.localhost:4721/apps/demo/");
globalThis.addEventListener = () => {};
const { chosen, freeScenes, holders, inputs, lone, lying, nextChoice, screenOf, shownOn, unused, wayIn, wayText } = await import("../../internal/shell/page/js/screens.js");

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
  // One with nothing to see in it now leaves the room to the others, and keeps who acts in it.
  const empty = seats.map((s) => ({ ...s, empty: s.id === "b" })), two = [at(1, hold("a", "b")), at(2, { shows: "all" })];
  assert.deepEqual([shownOn(two, empty, 1), shownOn(two, empty, 2), inputs(two, empty, 1, "b")], [["a"], ["a"], ["pad:1"]]);
  assert.deepEqual(shownOn([at(1, hold("b"))], empty, 1), ["b"], "a screen shows something");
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
  assert.equal(lone([at(1, { ...hold("a"), used: true })], seats, 1), "a");
  assert.equal(lone([at(1, { ...hold("a"), used: true }), at(2, { steers: { scene: "a", of: 1, beside: true } })], seats, 1), "");
  assert.equal(unused([tv, at(2, { steers: { scene: "a", of: 1, beside: true } })], seats, 1), "");
  assert.equal(unused([at(1, { holds: [{ scene: "a", by: "pad:0" }] })], seats, 1), "");
  assert.equal(unused([at(1)], seats, 1), "");
});

test("each place has the choice of whoever has it, and the next is one that nobody has", () => {
  const pick = (scene, choice, by = "here") => ({ holds: [{ scene, by, choice }] });
  const phone = { steers: { scene: "b", of: 1, beside: false, choice: "red" } };
  const all = [at(1, pick("a", "blue")), at(2, phone), at(3, pick("a", "green")), at(4, { steers: { scene: "a", of: 1, beside: true, choice: "green" } })];
  assert.deepEqual([...chosen(all, seats)].sort(), [["a", "blue"], ["b", "red"]]);
  const figures = ["red", "blue", "green"].map((id) => ({ id, name: id }));
  assert.equal(nextChoice(figures, "blue", 1, new Set(["red"])), "green");
  assert.equal(nextChoice(figures, "blue", -1, new Set(["red"])), "green");
  assert.equal(nextChoice(figures, "green", 1, new Set()), "red");
  assert.equal(nextChoice(figures, "green", 1, new Set(["red", "blue"])), "red", "all are taken: just the next");
  assert.equal(nextChoice(figures, "", 1, new Set()), "red");
  assert.equal(nextChoice(figures.slice(0, 1), "red", 1, new Set()), "red");
});

test("what another page tells of itself is taken only where it fits", () => {
  for (const bad of [undefined, null, 1, "x", [], {}, { shows: "some", holds: [] }, { shows: [], holds: {} }]) assert.equal(screenOf(bad), null);
  assert.deepEqual(screenOf({
    shows: ["a", 1, "<b>", "a".repeat(25)], shape: -1, more: true,
    holds: [{ scene: "a", by: "here", x: 1, choice: "<b>" }, { scene: "b", by: "pad:1;" }, { scene: "../", by: "here" }, null],
    steers: { scene: "a", of: "2" },
  }), { shows: ["a"], holds: [{ scene: "a", by: "here" }], steers: null, shape: 1.6, used: false });
  assert.equal(screenOf({ shows: "all", holds: Array(99).fill({ scene: "a", by: "here" }) }).holds.length, 4);
  const lies = (split) => screenOf({ shows: "all", holds: [], split }).split;
  assert.deepEqual(lies({ layout: "rows", sizes: [40, "60"], panes: ["a", "<b>", "b"], more: 1 }), { layout: "rows", sizes: [40, 60], panes: ["a", "b"] });
  for (const bad of [undefined, 1, {}, { layout: "spiral", sizes: [], panes: [] }, { layout: "rows", sizes: 1, panes: [] }]) assert.equal(lies(bad), undefined);
});

test("a link says which screen it leads to, whole or not at all, beside what else the address has", () => {
  const way = { of: 12, scene: "a", as: "" };
  assert.deepEqual(wayIn("#x=1&" + wayText(way) + "&webapps.join=a:b"), way);
  for (const other of [{ ...way, scene: "" }, { ...way, as: "steer" }, { ...way, scene: "", as: "steer" }, { ...way, scene: "", as: "first" }])
    assert.deepEqual(wayIn("#" + wayText(other)), other);
  for (const bad of ["", "#token=1", "#webapps.screens=", "#webapps.screens=x~", "#webapps.screens=~a", "#webapps.screens=1234~", "#webapps.screens=1~a~watch",
    "#webapps.screens=1~A B", "#webapps.screens=1~a~~more", "#webapps.screens=r~i~k~1~"]) assert.equal(wayIn(bad), null, bad);
});

test("another's screen is drawn as it says its scenes lie, or else as suits its shape", () => {
  const split = { layout: "main", sizes: [70, 100], panes: ["b", "a"] };
  assert.deepEqual(lying(["a", "b"], { shape: 1.6, split }), split);
  // What it says is of other scenes, or of a size there is none of.
  assert.deepEqual(lying(["a", "c"], { shape: 1.6, split }), { layout: "cols", sizes: [], panes: ["a", "c"] });
  assert.deepEqual(lying(["a", "b", "c"], { shape: 0.5, split }).layout, "grid");
  assert.deepEqual(lying(["a", "b"], { shape: 0.5 }).layout, "rows");
  assert.deepEqual(lying(["a", "b"], { shape: 1, split: { ...split, sizes: [99, 100] } }).sizes, [62, 100]);
  assert.equal(lying(["a", "b"], { shape: 1, split: { ...split, one: true } }).one, true);
});

const browser = [process.env.CHROME_BIN, "/usr/bin/google-chrome", "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"].find((path) => path && existsSync(path));

test("the sample app on several screens", { skip: !browser && !process.env.CI ? "Set CHROME_BIN to run the browser fixtures" : false }, async (t) => {
  assert.ok(browser, "A Chrome or Chromium executable is required for the page checks");
  const read = (file) => readFile(new URL(file, import.meta.url), "utf8");
  // The frames meet by the names of the page round them. A socket goes with its page, and what it hears is of the page's
  // own kind. skip(ms) is that much time, and with hurry what waits does so for less.
  const between = `<script>
    globalThis.sockets = [];
    globalThis.WebSocket = class extends parent.Names {
      constructor(...o) { super(...o); sockets.push(this); }
      set onmessage(hear) { this.hear = hear; }
      get onmessage() { return ({ data }) => this.hear?.({ data: typeof data === "string" ? data : Uint8Array.from(new Uint8Array(data)).buffer }); }
    };
    Object.assign(WebSocket, { CONNECTING: 0, OPEN: 1, CLOSING: 2, CLOSED: 3 });
    addEventListener("pagehide", () => { for (const s of sockets) s.cut(); });
    const now = Date.now;
    let skipped = 0;
    globalThis.skip = (ms) => { skipped += ms; };
    Date.now = () => now() + skipped;
    const later = setTimeout;
    globalThis.setTimeout = (fn, ms) => later(fn, parent.hurry ? ms / 50 : ms);
    globalThis.sampleOptions = parent.optionsNext;</script>
    <script type="module">globalThis.names = await import("/.webapps/app.js");</script>`;
  const files = new Map([
    ["/", ["text/html", '<!doctype html><title>screens</title><body><img id="pending" src="/pending" alt=""><script type="module" src="/fixture.js"></script>']],
    ["/fixture.js", ["text/javascript", await read("screens-fixture.js")]],
    ["/names-fixture.js", ["text/javascript", await read("names-fixture.js")]],
    ["/apps/pages/", ["text/html", (await read("screens/index.html")).replace("<body>", "<body>" + between)]],
    ["/apps/pages/places.html", ["text/html", (await read("screens/places.html")).replace("<body>", "<body>" + between)]],
    ["/apps/pages/pages.js", ["text/javascript", await read("screens/pages.js")]],
    ["/apps/pages/view.html", ["text/html", "<!doctype html><title>view</title><body><button>Press</button>"]],
    ["/apps/pages/pages.css", ["text/css", await read("screens/pages.css")]],
  ]);
  // The same app with copies of the modules among its own files: on any other web server, and in a shell.
  for (const at of ["/copy/", "/apps/copy/"]) {
    files.set(at, files.get("/apps/pages/"));
    files.set(at + "pages.js", ["text/javascript", (await read("screens/pages.js")).replace("/.webapps/screens.js", "./screens.js")]);
    files.set(at + "pages.css", files.get("/apps/pages/pages.css"));
    for (const name of ["screens", "split"]) files.set(`${at}${name}.js`, ["text/javascript", await read(`../../internal/shell/page/js/${name}.js`)]);
  }
  for (const name of ["screens", "split", "qr", "app", "names"]) files.set(`/.webapps/${name}.js`, ["text/javascript", await read(`../../internal/shell/page/js/${name}.js`)]);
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
