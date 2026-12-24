// What a person gives to add as an app, as the page sends it: a package as it is, or a ZIP it makes of a page or a folder.
import assert from "node:assert/strict";
import test from "node:test";
import { crc32 } from "node:zlib";
import { dropped, packageOf, picked } from "../../internal/shell/page/js/pack.js";
import { w } from "../../internal/shell/page/js/words.js";

const part = (path, text) => ({ path, file: new File([text], path.split("/").at(-1)) });
const given = (...parts) => ({ name: "x", parts: async () => parts });

/** The files in a ZIP, by its directory, each checked against its own header. */
async function unzip(blob) {
  const b = Buffer.from(await blob.arrayBuffer()), end = b.length - 22, files = {};
  assert.equal(b.readUInt32LE(end), 0x06054b50);
  let at = b.readUInt32LE(end + 16);
  assert.equal(at + b.readUInt32LE(end + 12), end);
  for (let n = b.readUInt16LE(end + 10); n; n--) {
    assert.equal(b.readUInt32LE(at), 0x02014b50);
    const size = b.readUInt32LE(at + 24), long = b.readUInt16LE(at + 28), from = b.readUInt32LE(at + 42);
    const name = b.toString("utf8", at + 46, at + 46 + long);
    assert.equal(b.readUInt32LE(from), 0x04034b50);
    assert.deepEqual(b.subarray(from + 4, from + 30), b.subarray(at + 6, at + 32), name + "'s two headers differ");
    assert.equal(b.toString("utf8", from + 30, from + 30 + long), name);
    const body = b.subarray(from + 30 + long, from + 30 + long + size);
    assert.equal(crc32(body), b.readUInt32LE(at + 16), name + "'s checksum");
    files[name] = body.toString();
    at += 46 + long;
  }
  return files;
}

test("a package goes as it is, and a page or a folder in a ZIP of its files", async () => {
  const pkg = part("demo.webapp", "PK\x03\x04 the rest");
  assert.equal(await packageOf(given(pkg)), pkg.file);
  assert.deepEqual(await unzip(await packageOf(given(part("Båt.html", "<title>Båt</title>")))), { "Båt.html": "<title>Båt</title>" });
  assert.deepEqual(await unzip(await packageOf(given(part("sim/index.html", "<p>"), part("sim/js/a.js", "1"), part("sim/empty.txt", ""),
    part("sim/.git/config", "-"), part("sim/node_modules/three/index.html", "-"), part("sim/.env", "-"), part("__MACOSX/sim/index.html", "-")))),
  { "sim/index.html": "<p>", "sim/js/a.js": "1", "sim/empty.txt": "" });
});

test("the shell reads the ZIP the page makes", async () => {
  // plain_test.go has the same ZIP. Change both.
  const zip = await packageOf(given(part("båt/index.html", "<title>Båt</title>"), part("båt/a.js", "1")));
  assert.equal(Buffer.from(await zip.arrayBuffer()).toString("base64"), "UEsDBBQAAAgAAAAAISjx9bmzEwAAABMAAAAPAAAAYsOldC9pbmRleC5odG1sPHRpdGxlPkLDpXQ8L3RpdGxlPlBLAwQUAAAIAAAAACEot+/cgwEAAAABAAAACQAAAGLDpXQvYS5qczFQSwECFAAUAAAIAAAAACEo8fW5sxMAAAATAAAADwAAAAAAAAAAAAAAAAAAAAAAYsOldC9pbmRleC5odG1sUEsBAhQAFAAACAAAAAAhKLfv3IMBAAAAAQAAAAkAAAAAAAAAAAAAAAAAQAAAAGLDpXQvYS5qc1BLBQYAAAAAAgACAHQAAABoAAAAAAA=");
});

test("what holds no page, or is more than an app may be, isn't sent", async () => {
  const says = (...words) => ({ message: w(...words) });
  await assert.rejects(packageOf(given()), says("addNotApp"));
  await assert.rejects(packageOf(given(part("notes.txt", "x"))), says("addNotApp"));
  await assert.rejects(packageOf(given(part("node_modules/a/index.html", "x"))), says("addNotApp"));
  await assert.rejects(packageOf(given(...Array.from({ length: 10001 }, (_, n) => part(n + ".html", "")))), says("addTooLarge"));
  const page = part("index.html", "x");
  await assert.rejects(packageOf(given(page, { path: "film.mp4", file: { size: 128 * 2 ** 20 } })), says("addTooLarge"));
});

test("files picked keep their paths, and give the app a name", async () => {
  assert.equal(picked(null), null);
  assert.equal(picked([]), null);
  const file = new File(["x"], "Flight sim.html");
  assert.equal(picked([file]).name, "Flight sim");
  assert.deepEqual(await picked([file]).parts(), [{ path: "Flight sim.html", file }]);
  const inner = Object.assign(new File(["x"], "index.html"), { webkitRelativePath: "sim/web/index.html" });
  assert.equal(picked([inner]).name, "sim");
  assert.deepEqual(await picked([inner]).parts(), [{ path: "sim/web/index.html", file: inner }]);
});

test("a folder dropped is read to its end, without what stays behind", async () => {
  const read = [];
  const leaf = (name, text = name) => ({ name, isFile: true, file: (ok) => { read.push(name); ok(new File([text], name)); } });
  const folder = (name, ...batches) => ({ name, isFile: false, createReader: () => ({ readEntries: (ok) => { read.push(name + "/"); ok(batches.shift() ?? []); } }) });
  const drop = (...entries) => ({ items: entries.map((entry) => ({ kind: "file", webkitGetAsEntry: () => entry })), files: [] });
  const sim = folder("sim", [leaf("index.html"), folder("js", [leaf("a.js")], [leaf("b.js")])], [folder("node_modules", [leaf("no.js")]), leaf(".env")]);
  const got = dropped(drop(sim, leaf("readme.html")));
  assert.equal(got.name, "sim");
  assert.deepEqual(read, [], "read before it is taken");
  assert.deepEqual((await got.parts()).map((p) => p.path), ["sim/index.html", "sim/js/a.js", "sim/js/b.js", "readme.html"]);
  assert.ok(!read.includes("no.js") && !read.includes(".env") && !read.includes("node_modules/"), "what stays behind was read");
  const gone = { name: "gone.html", isFile: true, file: (_, no) => { no(new Error("gone")); } };
  await assert.rejects(dropped(drop(gone)).parts(), /gone/);
  // Where the browser tells of no entries, its files are what was dropped, and text is nothing.
  const file = new File(["x"], "a.webapp");
  assert.equal(dropped({ items: [{ kind: "file", webkitGetAsEntry: () => null }], files: [file] }).name, "a");
  assert.equal(dropped({ items: [{ kind: "string" }], files: [] }), null);
  assert.equal(dropped(null), null);
});
