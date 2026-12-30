// How an area is split between panes (ui/split.ts): where they lie, in Node, and moving them about, in headless Chrome.
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { promisify } from "node:util";
import { LAYOUTS, MIN_SHARE, arrange, checkedSizes, fits, handleAt, offered, refitted, sizesFor, suited } from "../../internal/shell/page/js/split.js";

test("the panes fill the area, and no two lie over each other", () => {
  for (const layout of LAYOUTS) for (let n = 1; n <= 4; n++) for (const sizes of [[], layout === "grid" ? [30, 70] : n === 4 ? [40, 20, 30, 50] : []]) {
    const { rects } = arrange(layout, n, sizes);
    assert.equal(rects.length, n);
    assert.ok(Math.abs(rects.reduce((all, { w, h }) => all + w * h, 0) - 10000) < 1e-6, layout + n);
    for (const [i, a] of rects.entries()) {
      assert.ok(a.x >= 0 && a.y >= 0 && a.x + a.w < 100 + 1e-6 && a.y + a.h < 100 + 1e-6);
      for (const b of rects.slice(i + 1)) assert.ok(a.x + a.w < b.x + 1e-6 || b.x + b.w < a.x + 1e-6 || a.y + a.h < b.y + 1e-6 || b.y + b.h < a.y + 1e-6, layout + n);
    }
  }
});

test("the large pane is the first, on the side its layout says", () => {
  for (const [layout, large] of [["main", [0, 0, 62, 100]], ["main-right", [38, 0, 62, 100]], ["main-top", [0, 0, 100, 62]], ["main-bottom", [0, 38, 100, 62]]]) {
    const [first, second, third] = arrange(layout, 3, []).rects;
    assert.deepEqual(Object.values(first), large, layout);
    assert.ok(layout === "main" || layout === "main-right" ? second.y < third.y && second.x === third.x : second.x < third.x && second.y === third.y, "the others follow in their order");
  }
});

test("divider ranges describe the named pane and match drag limits", () => {
  for (const layout of LAYOUTS) for (let n = 2; n <= 4; n++) {
    const { lines, rects } = arrange(layout, n, []);
    for (const [i, line] of lines.entries()) {
      const dimension = line.dir === "v" ? "w" : "h";
      assert.equal(line.size, rects[line.pane][dimension]);
      // A pane that lies after its line grows as the line goes back.
      const back = i === 0 && (layout === "main-right" || layout === "main-bottom");
      for (const [size, position] of [[MIN_SHARE, back ? 100 : 0], [line.max, back ? 0 : 100]]) {
        const next = line.resize(size);
        assert.deepEqual(next, line.move(position));
        const moved = arrange(layout, n, next);
        assert.ok(Math.abs(moved.rects[line.pane][dimension] - size) < 1e-6);
        assert.ok(Math.abs(moved.lines[i].size - size) < 1e-6);
      }
    }
  }
});

test("a middle divider changes only adjacent panes and reports their available space", () => {
  const { lines } = arrange("cols", 4, [15, 25, 35, 25]);
  assert.deepEqual(lines.map(l => [l.pane, l.size, l.max]), [[0, 15, 30], [1, 25, 50], [2, 35, 50]]);
  assert.deepEqual(lines[1].resize(50), [15, 50, 10, 25]);
  assert.deepEqual(lines[1].resize(10), [15, 10, 50, 25]);
  assert.deepEqual(lines[1].resize(27), lines[1].move(42));
});

test("a line stops at the least its panes need, across and down", () => {
  const [across] = arrange("cols", 2, [], [40, 10]).lines, [down] = arrange("rows", 2, [], [40, 10]).lines;
  assert.deepEqual([across.min, across.max, across.move(5), down.min, down.max], [40, 60, [40, 60], 10, 90]);
  const [, second] = arrange("cols", 3, [30, 35, 35], [30, 30]).lines;
  assert.deepEqual([second.min, second.max, second.resize(0)], [30, 40, [30, 30, 40]], "the two beside it alone");
  assert.deepEqual(arrange("cols", 3, [20, 20, 60], [40, 40]).lines[0].move(5), [10, 30, 60], "where they have no room for it, it goes as far as any");
  assert.deepEqual(arrange("cols", 2, [], [Infinity, Infinity]).lines[0].move(5), [10, 90], "in an area that isn't shown");
  assert.deepEqual([fits("cols", 2, [600, 400], 320), fits("cols", 2, [640, 400], 320), fits("rows", 2, [640, 400], 320), fits("main", 3, [900, 700], 320)], [false, true, false, true]);
});

test("no pane has less than it needs where there is room for that, however they lay before", () => {
  const across = (layout, n, sizes, least) => arrange(layout, n, sizes, least).rects.map((r) => Math.round(r.w * 10) / 10);
  assert.deepEqual(across("cols", 2, [20, 80], [30, 10]), [30, 70]);
  assert.deepEqual(across("cols", 3, [10, 30, 60], [25, 10]), [25, 28.1, 46.9], "the others give, each by what it has over");
  assert.deepEqual(across("main", 3, [85, 50, 50], [30, 10]), [70, 30, 30]);
  assert.deepEqual(across("grid", 4, [15, 50], [40, 40]), [40, 60, 40, 60]);
  assert.deepEqual(across("cols", 2, [20, 80], [60, 10]), [20, 80], "with room for neither they stay");
  for (const layout of LAYOUTS) for (const n of [2, 3, 4]) for (const wide of [10, 22, 25]) for (const high of [10, 24]) for (const first of [10, 45, 90]) {
    const sizes = sizesFor(layout, n, layout === "grid" ? [first, 90] : layout.startsWith("main") ? [first, ...n > 3 ? [15, 15, 70] : n > 2 ? [15, 85] : [100]] : n === 2 ? [first, 100 - first] : []);
    const { rects } = arrange(layout, n, sizes, [wide, high]);
    assert(rects.every((r) => r.w > wide - 0.01 && r.h > high - 0.01), `${layout} ${n} ${sizes}`);
    assert(Math.abs(rects.reduce((all, r) => all + r.w * r.h, 0) - 10000) < 0.01, "they fill the area");
  }
});

test("the ways to lie are those that differ for so many panes, and a new number of them is laid out as suits it", () => {
  assert.deepEqual(offered(1), []);
  assert.deepEqual(offered(2), ["cols", "rows"]);
  assert.deepEqual(offered(2, "main"), ["cols", "rows", "main"], "the one they have is among them");
  assert.deepEqual(offered(3), LAYOUTS.filter((l) => l !== "main-bottom"));
  assert.deepEqual(offered(4), [...LAYOUTS]);
  assert.deepEqual([suited(1, 2), suited(2, 2), suited(2, 0.5), suited(3, 2), suited(4, 0.5)], ["cols", "cols", "rows", "grid", "grid"]);
  assert.deepEqual(refitted({ layout: "cols", sizes: [70, 30] }, 2, 3), { layout: "grid", sizes: [50, 50] });
  assert.deepEqual(refitted({ layout: "rows", sizes: [70, 30] }, 2, 3).layout, "rows", "somebody chose it");
  assert.deepEqual(refitted({ layout: "main-top", sizes: [] }, 3, 2), { layout: "cols", sizes: [50, 50] });
  assert.deepEqual(refitted({ layout: "grid", sizes: [] }, 4, 1), { layout: "cols", sizes: [100] });
});

test("sizes are those of the layout, or even ones", () => {
  assert.deepEqual(checkedSizes("cols", 3, [33.3, 33.3, 33.3]).reduce((a, b) => a + b), 100);
  for (const [layout, n, bad] of [["cols", 2, [95, 5]], ["cols", 2, [50, 30]], ["cols", 2, [50]], ["grid", 3, [50]], ["grid", 4, [5, 50]], ["main", 3, [95, 50, 50]], ["main-top", 3, [60, 50, 60]], ["rows", 2, [NaN, 50]]]) {
    assert.equal(checkedSizes(layout, n, bad), null, layout + bad);
    assert.deepEqual(sizesFor(layout, n, bad), sizesFor(layout, n, []));
  }
});

test("the handle is where lines meet, or else on the one nearest the middle, and moves what meets there", () => {
  const at = (layout, n, sizes = []) => handleAt(arrange(layout, n, sizes).lines);
  assert.equal(at("cols", 1), null);
  assert.deepEqual(at("cols", 2, [30, 70]), { x: 30, y: 50, on: [0] });
  assert.deepEqual(at("rows", 3, [20, 40, 40]), { x: 50, y: 60, on: [1] });
  assert.deepEqual(at("grid", 4, [30, 60]), { x: 30, y: 60, on: [0, 1] });
  assert.deepEqual(at("main-right", 3), { x: 38, y: 50, on: [0, 1] });
});

const browser = [process.env.CHROME_BIN, "/usr/bin/google-chrome", "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"].find((path) => path && existsSync(path));

test("a person moves the lines and the panes about", { skip: !browser && !process.env.CI ? "Set CHROME_BIN to run the browser fixtures" : false }, async (t) => {
  assert.ok(browser, "A Chrome or Chromium executable is required for the page checks");
  const files = new Map([
    ["/", ["text/html", '<!doctype html><title>split</title><body style="margin:0"><img id="pending" src="/pending" alt=""><script type="module" src="/fixture.js"></script>']],
    ["/fixture.js", ["text/javascript", await readFile(new URL("split-fixture.js", import.meta.url), "utf8")]],
    ["/split.js", ["text/javascript", await readFile(new URL("../../internal/shell/page/js/split.js", import.meta.url), "utf8")]],
  ]);
  const server = createServer((req, res) => {
    if (req.url === "/pending") return; // the page counts as loading until the fixture is done
    const [type, body] = files.get(req.url) ?? [];
    if (!type) return res.writeHead(404).end();
    res.writeHead(200, { "Content-Type": type + ";charset=utf-8" }).end(body);
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  t.after(() => { server.closeAllConnections(); server.close(); });
  const profile = await mkdtemp(join(tmpdir(), "ytre-split-"));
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
