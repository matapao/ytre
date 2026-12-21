// The page's comparison of a file's text before and after a version. No browser or server.
import assert from "node:assert/strict";
import test from "node:test";
import { diff, linesOf } from "../../internal/shell/page/js/diff.js";

/** The hunks as a unified diff's lines. */
const unified = (d) => d.hunks.flatMap((h) => [`@@ -${h.from},${h.fromCount} +${h.to},${h.toCount} @@`,
  ...h.lines.map((l) => l.op + l.text + (l.noEnd ? " ⏎" : ""))]);

test("Diff: the same text has no hunks", () => {
  assert.deepEqual(diff("a\nb\n", "a\nb\n"), { hunks: [], added: 0, removed: 0 });
  assert.deepEqual(diff("", ""), { hunks: [], added: 0, removed: 0 });
});

test("Diff: a changed line, with three kept lines around it", () => {
  const before = "1\n2\n3\n4\n5\n6\n7\n8\n9\n", after = "1\n2\n3\n4\nfive\n6\n7\n8\n9\n";
  const d = diff(before, after);
  assert.equal(d.added, 1);
  assert.equal(d.removed, 1);
  assert.deepEqual(unified(d), ["@@ -2,7 +2,7 @@", " 2", " 3", " 4", "-5", "+five", " 6", " 7", " 8"]);
});

test("Diff: changes far apart are two hunks, near ones one", () => {
  const lines = Array.from({ length: 30 }, (_, i) => String(i + 1));
  const after = lines.slice();
  after[2] = "three";
  after[25] = "twenty-six";
  assert.equal(diff(lines.join("\n") + "\n", after.join("\n") + "\n").hunks.length, 2);
  after[25] = "26";
  after[8] = "nine";
  assert.equal(diff(lines.join("\n") + "\n", after.join("\n") + "\n").hunks.length, 1);
});

test("Diff: a file added, removed, and a last line's end", () => {
  assert.deepEqual(unified(diff("", "a\nb\n")), ["@@ -0,0 +1,2 @@", "+a", "+b"]);
  assert.deepEqual(unified(diff("a\n", "")), ["@@ -1,1 +0,0 @@", "-a"]);
  assert.deepEqual(unified(diff("<p>demo</p>", "<p>demo</p>\n")), ["@@ -1,1 +1,1 @@", "-<p>demo</p> ⏎", "+<p>demo</p>"]);
  assert.deepEqual(linesOf("a\nb"), ["a", "b\u0000"]);
});

/** Builds the text after from the text before and the hunks. */
function apply(before, d) {
  const a = linesOf(before), out = [];
  let at = 0;
  for (const h of d.hunks) {
    const start = h.fromCount ? h.from - 1 : h.from;
    while (at < start) out.push(a[at++]);
    for (const l of h.lines) {
      if (l.op !== "-") out.push(l.text + (l.noEnd ? "\u0000" : ""));
      if (l.op !== "+") at++;
    }
  }
  while (at < a.length) out.push(a[at++]);
  return out;
}

/** The length of the longest common subsequence of two line lists. */
function lcs(a, b) {
  let row = new Array(b.length + 1).fill(0);
  for (const x of a) {
    const next = [0];
    for (let j = 0; j < b.length; j++) next.push(x === b[j] ? row[j] + 1 : Math.max(row[j + 1], next[j]));
    row = next;
  }
  return row[b.length];
}

test("Diff: the hunks make the text after, with the fewest edits", () => {
  let seed = 7;
  const random = (n) => (seed = (seed * 1103515245 + 12345) % 2147483648) % n;
  const text = () => Array.from({ length: random(12) }, () => "abc"[random(3)]).join("\n") + (random(2) ? "\n" : "");
  for (let run = 0; run < 2000; run++) {
    const before = text(), after = text(), d = diff(before, after);
    assert.deepEqual(apply(before, d), linesOf(after), JSON.stringify([before, after]));
    const a = linesOf(before), b = linesOf(after), common = lcs(a, b);
    assert.equal(d.removed, a.length - common, JSON.stringify([before, after]));
    assert.equal(d.added, b.length - common, JSON.stringify([before, after]));
  }
});

test("Diff: texts different throughout are removed and added whole", () => {
  const a = Array.from({ length: 3000 }, (_, i) => "a" + i).join("\n") + "\n";
  const b = Array.from({ length: 3000 }, (_, i) => "b" + i).join("\n") + "\n";
  const d = diff(a, b);
  assert.equal(d.removed, 3000);
  assert.equal(d.added, 3000);
  assert.equal(d.hunks.length, 1);
});
