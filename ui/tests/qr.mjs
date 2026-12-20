import assert from "node:assert/strict";
import test from "node:test";
import { qrImage, qrModules } from "../../internal/shell/page/js/qr.js";

function image(text) {
  const url = qrImage(text);
  const prefix = "data:image/svg+xml,";
  assert.ok(url.startsWith(prefix));
  return decodeURIComponent(url.slice(prefix.length));
}

test("a 240-byte invite uses a version 11 QR at level M with four clear modules on each edge", () => {
  const link = "https://example.test/?game=demo#join.key=".padEnd(240, "x");
  const svg = image(link);
  // Version 11 has 61 modules. The clear border adds eight.
  assert.match(svg, /viewBox="0 0 69 69"/);
  assert.match(svg, /<rect fill="none" width="69" height="69"\/>/);
  // Each stroke is a run of dark modules, the first the top of the first corner.
  assert.match(svg, /d="M4,4h7v1h-7z/);
  for (const [, x, y, run] of svg.matchAll(/M(\d+),(\d+)h(\d+)v1h-\3z/g)) {
    assert.ok(Number(x) >= 4 && Number(x) + Number(run) <= 65 && Number(y) >= 4 && Number(y) < 65);
  }
});

test("the fragment changes the QR without inserting caller text or markup into the image", () => {
  const link = "https://example.test/#";
  const svg = image(link + '<script>alert("private")</script>');
  assert.notEqual(svg, image(link));
  assert.doesNotMatch(svg, /example|private|script/i);
  assert.deepEqual([...svg.matchAll(/<(\w+)/g)].map(match => match[1]), ["svg", "rect", "path"]);
});

/** The text of a code, read from its modules as a camera would: its mask, the words, and their check. */
function read({ size, dark }) {
  const at = (x, y) => dark[y * size + x];
  let format = 0;
  for (let i = 0; i < 15; i++) {
    const [x, y] = i < 6 ? [8, i] : i < 8 ? [8, i + 1] : i === 8 ? [7, 8] : [14 - i, 8];
    format |= at(x, y) << i;
    const [x2, y2] = i < 8 ? [size - 1 - i, 8] : [8, size - 15 + i];
    assert.equal(at(x2, y2), at(x, y), "both copies of the format say the same");
  }
  const mask = (format ^ 0x5412) >> 10;
  assert.ok(mask < 8, "level M");
  const v = (size - 17) / 4;
  const centres = v === 1 ? [] : ALIGNED[v] ?? assert.fail("no table for this version");
  const isFixed = (x, y) => x === 6 || y === 6 || (x < 9 && y < 9) || (x >= size - 8 && y < 9) || (x < 9 && y >= size - 8) ||
    (v > 6 && ((x >= size - 11 && y < 6) || (y >= size - 11 && x < 6))) ||
    centres.some(cx => centres.some(cy => Math.abs(cx - x) < 3 && Math.abs(cy - y) < 3 &&
      !(cx === 6 && cy === 6) && !(cx === 6 && cy === size - 7) && !(cx === size - 7 && cy === 6)));
  const flips = [(x, y) => (x + y) % 2, (_, y) => y % 2, x => x % 3, (x, y) => (x + y) % 3, (x, y) => ((x / 3 | 0) + (y / 2 | 0)) % 2,
    (x, y) => x * y % 2 + x * y % 3, (x, y) => (x * y % 2 + x * y % 3) % 2, (x, y) => ((x + y) % 2 + x * y % 3) % 2][mask];
  const words = [];
  let word = 0, bits = 0, up = true;
  for (let right = size - 1; right > 0; right -= 2, up = !up) {
    if (right === 6) right--;
    for (let i = 0; i < size; i++) for (const x of [right, right - 1]) {
      const y = up ? size - 1 - i : i;
      if (isFixed(x, y)) continue;
      word = word << 1 | at(x, y) ^ (flips(x, y) === 0 ? 1 : 0);
      if (++bits === 8) [bits, word] = [0, (words.push(word), 0)];
    }
  }
  const [blocks, check] = LAYOUT[v];
  const each = Math.floor(words.length / blocks), longer = words.length % blocks;
  const read = Array.from({ length: blocks }, () => []);
  for (let i = 0; i <= each - check; i++) for (let b = 0; b < blocks; b++) if (i < each - check || b >= blocks - longer) read[b].push(words.shift());
  const data = read.flat();
  for (let i = 0; i < check; i++) for (let b = 0; b < blocks; b++) read[b].push(words.shift());
  const times = (a, b) => { let p = 0; for (; b; b >>= 1, a = a << 1 ^ (a >> 7) * 0x11d) if (b & 1) p ^= a; return p; };
  for (const block of read) for (let i = 0, root = 1; i < check; i++, root = times(root, 2)) {
    assert.equal(block.reduce((sum, w) => times(sum, root) ^ w, 0), 0, "a block's check words fit it");
  }
  const bytes = data.map((w, i) => (w & 15) << 4 | (data[i + 1] ?? 0) >> 4);
  assert.equal(data[0] >> 4, 4, "bytes");
  const length = v < 10 ? bytes[0] : bytes[0] << 8 | bytes[1];
  return new TextDecoder().decode(Uint8Array.from(bytes.slice(v < 10 ? 1 : 2).slice(0, length)));
}
// From the standard's tables, by version: the centres of the alignment patterns, and the blocks with their check words.
const ALIGNED = { 2: [6, 18], 6: [6, 34], 7: [6, 22, 38], 10: [6, 28, 50], 14: [6, 26, 46, 66], 22: [6, 26, 50, 74, 98], 32: [6, 34, 60, 86, 112, 138], 40: [6, 30, 58, 86, 114, 142, 170] };
const LAYOUT = { 1: [1, 10], 2: [1, 16], 6: [4, 16], 7: [4, 18], 10: [5, 26], 14: [9, 24], 22: [17, 28], 32: [33, 28], 40: [49, 28] };

test("a code reads back as its text, from the smallest to the largest", () => {
  for (const [v, length] of [[1, 0], [1, 14], [2, 26], [6, 106], [7, 122], [10, 213], [14, 362], [22, 779], [32, 1538], [40, 2331]]) {
    const text = "https://example.test/æøå#".padEnd(length, "kode 123").slice(0, length - (length > 24 ? 3 : 0));
    const code = qrModules(text);
    assert.equal(code.size, 17 + 4 * v, `${length} bytes take version ${v}`);
    assert.equal(read(code), text);
  }
  assert.throws(() => qrModules("x".repeat(2332)), RangeError);
});
