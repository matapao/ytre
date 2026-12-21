// What changed in a file between two versions, line by line, as the page shows it: the shell sends each file's text
// before and after (versions.go), and the page compares them. Myers's difference algorithm, the shortest edit, with
// a bound on how different two texts may be; past it, the text before is removed and the text after added whole.

/** A line kept, removed or added. */
export type Op = " " | "-" | "+";

export interface Line {
  op: Op;
  text: string;
  /** The text has no line end after this line: its last, without one. */
  noEnd?: boolean;
}

/** Changed lines with what is kept around them: from the line before and to the line after, counted from 1. */
export interface Hunk {
  from: number;
  fromCount: number;
  to: number;
  toCount: number;
  lines: Line[];
}

export interface Diff {
  hunks: Hunk[];
  added: number;
  removed: number;
}

/** How many kept lines show around a change. */
const CONTEXT = 3;
/** The most edits looked for before the texts count as different throughout. */
const MAX_EDITS = 1000;
/** Marks a last line without a line end, so it differs from the same line with one; text has no NUL. */
const NO_END = "\u0000";

/** The lines of text, its last one marked when no line end follows it. */
export function linesOf(text: string): string[] {
  if (text === "") return [];
  const lines = text.split("\n");
  if (lines[lines.length - 1] === "") lines.pop();
  else lines[lines.length - 1] += NO_END;
  return lines;
}

/** The shortest edit from a to b, as one op for each line, or undefined past MAX_EDITS. */
function edits(a: string[], b: string[]): Op[] | undefined {
  const n = a.length, m = b.length, most = Math.min(n + m, MAX_EDITS), off = most + 1;
  // v[off + k] is how far along a the furthest path on diagonal k reaches; trace keeps, as each round d began,
  // the diagonals -d-1 to d+1 of it.
  const v = new Int32Array(2 * most + 3);
  const trace: Int32Array[] = [];
  for (let d = 0; d <= most; d++) {
    trace.push(v.slice(off - d - 1, off + d + 2));
    for (let k = -d; k <= d; k += 2) {
      const down = k === -d || (k !== d && (v[off + k - 1] ?? 0) < (v[off + k + 1] ?? 0));
      let x = down ? (v[off + k + 1] ?? 0) : (v[off + k - 1] ?? 0) + 1;
      let y = x - k;
      while (x < n && y < m && a[x] === b[y]) {
        x++;
        y++;
      }
      v[off + k] = x;
      if (x >= n && y >= m) return back(trace, n, m);
    }
  }
  return undefined;
}

/** The ops of the path trace found, from its end to its start. */
function back(trace: Int32Array[], n: number, m: number): Op[] {
  const ops: Op[] = [];
  let x = n, y = m;
  for (let d = trace.length - 1; d >= 0; d--) {
    const t = trace[d] ?? new Int32Array(0);
    const at = (k: number): number => t[k + d + 1] ?? 0;
    const k = x - y;
    const down = k === -d || (k !== d && at(k - 1) < at(k + 1));
    const pk = down ? k + 1 : k - 1;
    const px = at(pk), py = px - pk;
    while (x > px && y > py) {
      ops.push(" ");
      x--;
      y--;
    }
    if (d > 0) ops.push(x === px ? "+" : "-");
    x = px;
    y = py;
  }
  return ops.reverse();
}

/** What changed from before to after, in hunks with CONTEXT kept lines around each change. */
export function diff(before: string, after: string): Diff {
  const a = linesOf(before), b = linesOf(after);
  let start = 0;
  while (start < a.length && start < b.length && a[start] === b[start]) start++;
  let end = 0;
  while (end < a.length - start && end < b.length - start && a[a.length - 1 - end] === b[b.length - 1 - end]) end++;
  const midA = a.slice(start, a.length - end), midB = b.slice(start, b.length - end);
  const middle = edits(midA, midB) ?? [...midA.map((): Op => "-"), ...midB.map((): Op => "+")];
  const ops: Op[] = [...Array<Op>(start).fill(" "), ...middle, ...Array<Op>(end).fill(" ")];

  // Each op with the line it is about, and where it stands in either text.
  const rows: { op: Op; text: string; i: number; j: number }[] = [];
  let i = 0, j = 0, added = 0, removed = 0;
  for (const op of ops) {
    if (op === "+") {
      rows.push({ op, text: b[j] ?? "", i, j });
      j++;
      added++;
    } else {
      rows.push({ op, text: a[i] ?? "", i, j });
      if (op === "-") removed++;
      else j++;
      i++;
    }
  }
  const hunks: Hunk[] = [];
  let at = 0;
  while (at < rows.length) {
    let first = at;
    while (first < rows.length && rows[first]?.op === " ") first++;
    if (first === rows.length) break;
    let last = first;
    for (let n = first + 1; n < rows.length && n - last <= 2 * CONTEXT; n++) if (rows[n]?.op !== " ") last = n;
    const lo = Math.max(0, first - CONTEXT), hi = Math.min(rows.length, last + CONTEXT + 1);
    const part = rows.slice(lo, hi);
    const top = part[0] ?? { i: 0, j: 0 };
    let fromCount = 0, toCount = 0;
    for (const r of part) {
      if (r.op !== "+") fromCount++;
      if (r.op !== "-") toCount++;
    }
    hunks.push({
      from: fromCount ? top.i + 1 : top.i,
      fromCount,
      to: toCount ? top.j + 1 : top.j,
      toCount,
      lines: part.map((r) => {
        const noEnd = r.text.endsWith(NO_END);
        return noEnd ? { op: r.op, text: r.text.slice(0, -1), noEnd } : { op: r.op, text: r.text };
      }),
    });
    at = hi;
  }
  return { hunks, added, removed };
}
