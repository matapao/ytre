// How an area is split between panes, and how a person moves them about: one way for the shell's own stage (stage.ts), for
// an app with several views of its own (`import { openSplit } from "/.webapps/split.js"`), and for one app on several
// screens (screens.ts). What a pane shows is for whoever uses it to say. It imports nothing, so an app that also runs
// without a shell can carry a copy of it.

// ---- Where the panes are: nothing here touches the DOM ----

/** Side by side, stacked, a grid, or one large pane with the rest beside it. The first pane is the large one. */
export const LAYOUTS = ["cols", "rows", "grid", "main", "main-right", "main-top", "main-bottom"] as const;
export type Layout = (typeof LAYOUTS)[number];
export const isLayout = (v: unknown): v is Layout => LAYOUTS.some((l) => l === v);

/** The most panes a split holds. */
export const MAX_PANES = 4;
/** The least share of the area a pane keeps, in percent. */
export const MIN_SHARE = 10;
/** The least share a pane keeps of the area's width, and of its height, where it needs more. */
type Least = readonly [number, number];
const leastShare = (size: readonly [number, number], least: number): Least => {
  const [wide, high] = size.map((of) => least ? Math.max(MIN_SHARE, least * 100 / of) : MIN_SHARE) as [number, number];
  return [wide, high];
};

/**
 * How panes lie: a layout, and its sizes in percent. cols and rows: each pane's share. grid: where the line between the
 * columns is, and the one between the rows. main and its like: the large pane's share, then each other's of the rest.
 */
export interface How {
  layout: Layout;
  sizes: readonly number[];
}

/** Where a pane is, in percent of the area. */
export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/**
 * A line between panes: vertical ("v", at x, from y for len) or horizontal ("h", at y, from x for len), in percent. Its
 * pane has a share of `size`, and can have from `min` to `max` without moving a second line. `resize` and `move` give the
 * sizes with the pane at another size, or the line at another place.
 */
export interface Line {
  dir: "v" | "h";
  x: number;
  y: number;
  len: number;
  pane: number;
  size: number;
  min: number;
  max: number;
  resize: (size: number) => number[];
  move: (at: number) => number[];
}

const isMain = (layout: Layout): boolean => layout.startsWith("main");
const inRange = (x: number): boolean => Number.isFinite(x) && x >= MIN_SHARE && x <= 100 - MIN_SHARE;
const clamp = (v: number, lo: number, hi: number): number => Math.min(hi, Math.max(lo, v));
const even = (n: number): number[] => Array<number>(n).fill(100 / n);

function defaultSizes(layout: Layout, n: number): number[] {
  if (n <= 1) return [100];
  if (layout === "grid") return [50, 50];
  return isMain(layout) ? [62, ...even(n - 1)] : even(n);
}

/** The sizes given, or null when they don't fit that layout of n panes. A rounding gap is filled without making a pane
 *  smaller than it may be. */
export function checkedSizes(layout: Layout, n: number, given: readonly number[]): number[] | null {
  if (!given.length || n <= 1) return defaultSizes(layout, n);
  if (layout === "grid") return given.length === 2 && given.every(inRange) ? [...given] : null;
  if (given.length !== n || !given.every((x) => Number.isFinite(x) && x >= MIN_SHARE)) return null;
  const main = isMain(layout), large = given[0] ?? 0;
  if (main && !inRange(large)) return null;
  const shares = given.slice(main ? 1 : 0);
  const gap = 100 - shares.reduce((x, y) => x + y, 0);
  if (Math.abs(gap) >= 1) return null;
  const largest = Math.max(...shares);
  shares[shares.indexOf(largest)] = largest + gap;
  return main ? [large, ...shares] : shares;
}

/** The sizes given, when they fit that layout of n panes; even ones when not. */
export const sizesFor = (layout: Layout, n: number, given: readonly number[]): number[] =>
  checkedSizes(layout, n, given) ?? defaultSizes(layout, n);

/** An area less high than this, in pixels, is low: a phone held sideways, or a strip of a window. */
const LOW = 480;
/** The layout for n panes in an area of that shape, its width over its height, until somebody chooses another. */
export const suited = (n: number, shape: number): Layout => n > 2 ? "grid" : shape < 1 ? "rows" : "cols";

/** The layouts to choose among for n panes, the one they have among them. */
export const offered = (n: number, now?: Layout): Layout[] =>
  LAYOUTS.filter((l) => l === now || n > 1 && (l === "cols" || l === "rows" || n > 3 || n > 2 && l !== "main-bottom"));

/** How they lie once there are more or fewer: as suits them, or as somebody chose. */
export function refitted({ layout }: How, from: number, to: number): How {
  const next = layout === suited(from, 2) || !offered(to).includes(layout) ? suited(to, 2) : layout;
  return { layout: next, sizes: sizesFor(next, to, []) };
}

/** Shares that are at least so much each, where there is room for that: what some lack, the others give. */
function raised(shares: readonly number[], least: number): number[] {
  const spare = shares.reduce((all, s) => all + s, 0) - least * shares.length;
  if (spare < 0 || shares.every((s) => s >= least)) return [...shares];
  const over = shares.reduce((all, s) => all + Math.max(0, s - least), 0);
  return shares.map((s) => least + Math.max(0, s - least) * spare / over);
}

/** `after`: the pane comes after its line, and grows as the line goes back. */
function line(dir: Line["dir"], pane: number, size: number, [cross, len]: readonly [number, number], least: Least,
  apply: (size: number) => number[], { start = 0, total = 100, after = false } = {}): Line {
  const at = after ? start + total - size : start + size, need = least[dir === "v" ? 0 : 1];
  // Where the two haven't room for that, the line goes as far as any.
  const min = need * 2 <= total ? need : MIN_SHARE, max = total - min;
  const resize = (n: number): number[] => apply(clamp(n, min, max));
  return {
    dir, pane, size, min, max, len, resize, x: dir === "v" ? at : cross, y: dir === "h" ? at : cross,
    move: (to) => resize(after ? start + total - to : to - start),
  };
}

/** Panes one after another across a band of the area. A line changes the two beside it, and no other. */
function run(dir: Line["dir"], shares: readonly number[], first: number, band: readonly [number, number], least: Least,
  apply: (shares: number[]) => number[]): { rects: Rect[]; lines: Line[] } {
  const rects: Rect[] = [], lines: Line[] = [];
  const [cross, len] = band;
  let at = 0;
  shares.forEach((size, i) => {
    rects.push(dir === "v" ? { x: at, y: cross, w: size, h: len } : { x: cross, y: at, w: len, h: size });
    const next = shares[i + 1];
    if (next !== undefined) lines.push(line(dir, first + i, size, band, least, (n) => {
      const changed = [...shares];
      changed[i] = n;
      changed[i + 1] = size + next - n;
      return apply(changed);
    }, { start: at, total: size + next }));
    at += size;
  });
  return { rects, lines };
}

/** Each pane's place and the lines between them, for a layout of n panes with its sizes. Where there is room for the least
 *  that each needs, none has less, and the lines stop there. */
export function arrange(layout: Layout, n: number, sizes: readonly number[], least: Least = [MIN_SHARE, MIN_SHARE]): { rects: Rect[]; lines: Line[] } {
  if (n <= 1) return { rects: [{ x: 0, y: 0, w: 100, h: 100 }], lines: [] };
  const [given = 50, ...others] = sizesFor(layout, n, sizes), [wide, high] = least;
  const share = (a: number, of: number): number => raised([a, 100 - a], of)[0] ?? a;
  if (layout === "cols") return run("v", raised([given, ...others], wide), 0, [0, 100], least, (s) => s);
  if (layout === "rows") return run("h", raised([given, ...others], high), 0, [0, 100], least, (s) => s);
  if (layout === "grid") {
    const x = share(given, wide), y = share(others[0] ?? 50, high);
    if (n === 2) return run("v", [x, 100 - x], 0, [0, 100], least, ([w = 50]) => [w, y]);
    const below: Rect[] = n === 3 ? [{ x: 0, y, w: 100, h: 100 - y }] : [{ x: 0, y, w: x, h: 100 - y }, { x, y, w: 100 - x, h: 100 - y }];
    return {
      rects: [{ x: 0, y: 0, w: x, h: y }, { x, y: 0, w: 100 - x, h: y }, ...below],
      lines: [line("v", 0, x, [0, n === 3 ? y : 100], least, (to) => [to, y]), line("h", 0, y, [0, 100], least, (to) => [x, to])],
    };
  }
  const v = layout === "main" || layout === "main-right", after = layout === "main-right" || layout === "main-bottom";
  const first = share(given, v ? wide : high), rest = raised(others, v ? high : wide), at = after ? 100 - first : 0;
  const beside = run(v ? "h" : "v", rest, 1, [after ? 0 : first, 100 - first], least, (s) => [first, ...s]);
  return {
    rects: [v ? { x: at, y: 0, w: first, h: 100 } : { x: 0, y: at, w: 100, h: first }, ...beside.rects],
    lines: [line(v ? "v" : "h", 0, first, [0, 100], least, (to) => [to, ...rest], { after }), ...beside.lines],
  };
}

/** Whether n panes that lie that way can each have so many pixels, across and down, of an area of that size. */
export const fits = (layout: Layout, n: number, size: readonly [number, number], least: number): boolean => {
  const [wide, high] = leastShare(size, least);
  return arrange(layout, n, [], [wide, high]).rects.every((r) => r.w > wide - 0.01 && r.h > high - 0.01); // a rounding gap
};

/** Where the handle is: where two lines meet, or else on a line, as near the middle as there is. It moves what meets there. */
export function handleAt(lines: readonly Line[]): { x: number; y: number; on: number[] } | null {
  const spots: { x: number; y: number; on: number[] }[] = [];
  const within = (at: number, from: number, len: number): boolean => at > from - 0.01 && at < from + len + 0.01;
  lines.forEach((v, i) => lines.forEach((l, j) => {
    if (v.dir === "v" && l.dir === "h" && within(v.x, l.x, l.len) && within(l.y, v.y, v.len)) spots.push({ x: v.x, y: l.y, on: [i, j] });
  }));
  if (!spots.length) lines.forEach((l, i) => spots.push({ x: l.dir === "v" ? l.x : l.x + l.len / 2, y: l.dir === "h" ? l.y : l.y + l.len / 2, on: [i] }));
  const off = ({ x, y }: { x: number; y: number }): number => Math.hypot(x - 50, y - 50);
  return spots.reduce<(typeof spots)[number] | null>((best, one) => !best || off(one) < off(best) - 0.01 ? one : best, null);
}

// ---- What is drawn over a page, in a shadow tree of its own ----

export const WORDS = {
  en: {
    title: "Split screen", close: "Close", done: "Done", add: "Add", place: "How they are placed", line: "Drag to resize, or press for more", one: "All in one view",
    cols: "Side by side", rows: "Stacked", grid: "Grid", main: "One large, on the left", "main-right": "One large, on the right",
    "main-top": "One large, at the top", "main-bottom": "One large, at the bottom",
    width: "Width of {name}", height: "Height of {name}", drag: "Drag to another place", swap: "Swap", swapWith: "Swap {name} with …", turn: "Turn",
  },
  nb: {
    title: "Delt skjerm", close: "Lukk", done: "Ferdig", add: "Legg til", place: "Hvordan de ligger", line: "Dra for å endre størrelsen, eller trykk for mer", one: "Alle i samme visning",
    cols: "Side om side", rows: "Over hverandre", grid: "Rutenett", main: "Én stor, til venstre", "main-right": "Én stor, til høyre",
    "main-top": "Én stor, øverst", "main-bottom": "Én stor, nederst",
    width: "Bredden på {name}", height: "Høyden på {name}", drag: "Dra til en annen plass", swap: "Bytt plass", swapWith: "Bytt {name} med …", turn: "Snu",
  },
};
export type Words = (typeof WORDS)["en"];

/** The browser's first language there are words for. */
export function language(): "en" | "nb" {
  const first = navigator.languages.map((l) => l.slice(0, 2).toLowerCase()).find((l) => ["en", "nb", "nn", "no"].includes(l));
  return first === undefined || first === "en" ? "en" : "nb";
}
/** A text with a name in it. */
export const named = (text: string, name: string): string => text.replace("{name}", () => name);

export type Child = Node | string | false | null | undefined;
type Attrs = Record<string, string | boolean | (() => void)>;
/** An element. An attribute that is a function is what a click on it does. */
export function el(tag: string, attrs: Attrs = {}, ...children: Child[]): HTMLElement {
  const made = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    if (typeof value === "function") made.addEventListener("click", value);
    else if (value === true) made.setAttribute(name, "");
    else if (value !== false) made.setAttribute(name, value);
  }
  for (const child of children) if (child) made.append(child);
  return made;
}
/** A line drawing, 24 by 24, in the colour of the text round it. */
export function drawing(d: string): SVGElement {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", d);
  svg.append(path);
  return svg;
}
export const CLOSE = "M6 6l12 12M18 6L6 18", ADD = "M12 5v14M5 12h14";
const DOTS = "M6 12h.01M12 12h.01M18 12h.01", SWAP = "M7 4L3 8l4 4M3 8h14M17 12l4 4-4 4M21 16H7", TURN = "M5 10a7 7 0 1 1 7 9H4m4-4l-4 4 4 4";

/** A colour (#rrggbb), and the ink that is read on it. */
export function paint(color = "#ffffff"): string {
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map((i) => parseInt(color.slice(i, i + 2), 16));
  return `--_c:${color};--_t:${r * 0.3 + g * 0.59 + b * 0.11 > 120 ? "#0c0e12" : "#ffffff"}`;
}

/** A window too low for the picture of a split and what goes with it one over the other: they are side by side there. */
export const FLAT = "(max-height:480px) and (min-width:561px)";
/** The style of what is drawn over a page. A page sets its colours with the --webapps- properties, from any of its own:
 *  those used here have names that no page has. */
export const STYLE = `:host{all:initial;--_paper:var(--webapps-paper,#16181e);--_ink:var(--webapps-ink,#fff);--_dim:var(--webapps-dim,#a9afba);--_raised:var(--webapps-raised,#262931);--_hover:var(--webapps-hover,#343843);--_well:var(--webapps-well,#0c0e12);--_on:var(--webapps-accent,#fff);--_on-ink:var(--webapps-accent-ink,#0c0e12);--_line:var(--webapps-line,rgba(255,255,255,.3))}
*{box-sizing:border-box}
[hidden]{display:none!important}
.over,dialog{font:500 15px/1.35 var(--webapps-font,system-ui,-apple-system,"Segoe UI",sans-serif);color:var(--_ink);-webkit-text-size-adjust:100%}
button{font:inherit;color:inherit;border:0;background:none;padding:0;cursor:pointer;touch-action:manipulation}
h2,p{margin:0;font:inherit}
:focus-visible{outline:2px solid var(--_on);outline-offset:2px}
svg{width:18px;height:18px;flex:none;fill:none;stroke:currentColor;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round}
dialog{pointer-events:auto;position:fixed;top:0;right:0;bottom:0;left:0;margin:auto;border:0;width:min(var(--_wide,400px),calc(100vw - 32px));height:fit-content;max-height:calc(100vh - 24px);border-radius:22px;background:var(--_paper);box-shadow:0 18px 60px rgba(0,0,0,.4);overflow:hidden;flex-direction:column;gap:16px;padding:18px 22px 20px}
dialog[open]{display:flex}
@supports (height:100dvh){dialog{max-height:calc(100dvh - 24px)}}
dialog::backdrop{background:rgba(12,14,18,.42)}
dialog>*{flex:none}
.body{flex:0 1 auto;min-height:0;overflow:auto;display:flex;flex-direction:column;gap:14px;margin:-5px;padding:5px}
.head{display:flex;align-items:center;gap:10px;min-height:26px}
h2{font-size:18px;font-weight:650;overflow-wrap:anywhere}
.dim{color:var(--_dim);font-size:14px}
.x{margin:-10px -12px -10px auto;width:44px;height:44px;flex:none;display:grid;place-items:center;border-radius:50%}
.x:hover,.opt:hover{background:var(--_raised)}
.n{display:inline-grid;place-items:center;flex:none;min-width:24px;height:24px;padding:0 4px;border-radius:99px;background:var(--_c,var(--_on));color:var(--_t,var(--_on-ink));font-weight:700;font-size:13px}
.wide{display:flex;align-items:center;justify-content:center;gap:7px;min-height:44px;padding:0 12px;border-radius:12px;background:var(--_raised);overflow-wrap:anywhere}
.wide:hover{background:var(--_hover)}
.seg{display:flex;flex-wrap:wrap;gap:3px;padding:3px;border-radius:12px;background:var(--_raised)}
.seg button{flex:1;display:flex;align-items:center;justify-content:center;gap:7px;min-width:42px;min-height:40px;padding:0 9px;border-radius:9px;font-size:14px}
.seg button:hover{background:var(--_hover)}
.seg button[aria-pressed=true]{background:var(--_on);color:var(--_on-ink)}
.go{min-height:48px;padding:0 18px;border-radius:14px;background:var(--_on);color:var(--_on-ink);font-weight:650;font-size:16px}
.go:hover{opacity:.9}
.foot{display:flex;gap:10px}.foot .go{flex:1}
.opt{display:flex;align-items:center;gap:12px;width:100%;min-height:48px;padding:0 12px;border-radius:11px;text-align:left}
.list{display:flex;flex-direction:column;gap:4px}
.face{width:32px;height:32px;flex:none;border-radius:8px;object-fit:cover}
.board{position:relative;flex:none;margin:0 auto;border-radius:12px;overflow:hidden;background:var(--_well);touch-action:none;-webkit-user-select:none;user-select:none}
.board.one .tile{border-color:transparent}
.tile{position:absolute;display:flex;flex-direction:column;align-items:center;justify-content:center;gap:5px;padding:4px;border:1px solid var(--_well);background:var(--_raised);overflow:hidden;isolation:isolate}
.tile::before{content:"";position:absolute;z-index:-1;top:0;right:0;bottom:0;left:0;background:var(--_c,transparent);opacity:.26}
button.tile{cursor:grab;touch-action:none}
button.tile:hover,.tile.over{background:var(--_hover)}
.tile[aria-pressed=true]{box-shadow:inset 0 0 0 2px var(--_on)}
.tile:focus-visible{outline-offset:-5px}
.tile.held{z-index:1;opacity:.9;cursor:grabbing;box-shadow:0 8px 24px rgba(0,0,0,.35)}
.tile .name{display:flex;align-items:center;gap:5px;max-width:100%;font-size:13px}
.name>span{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.tile svg{width:16px;height:16px;opacity:.8}
.places svg{width:24px;height:24px;stroke-width:1.5}
.side{display:flex;flex-direction:column;gap:12px;min-width:0}
.acts{display:flex;flex-direction:column;gap:6px}
.acts>div{display:flex;flex-wrap:wrap;gap:6px}
.act{flex:1 1 84px;min-width:0;display:flex;flex-direction:column;align-items:center;gap:4px;min-height:60px;padding:9px 4px 6px;border-radius:12px;background:var(--_raised);font-size:13px;line-height:1.2;text-align:center;overflow-wrap:anywhere}
.act:hover{background:var(--_hover)}
.act[aria-pressed=true]{background:var(--_on);color:var(--_on-ink)}
.tile.free{border:1.5px dashed var(--_line);background:none;color:var(--_dim)}
.tile.aim{outline:2px dashed var(--_on);outline-offset:-6px}
.size{display:grid;gap:4px;font-size:14px}
.size input{width:100%;min-height:32px;margin:0;accent-color:var(--_on)}
@media (max-width:560px){dialog{width:100vw;max-width:100vw;margin:auto 0 0;border-radius:22px 22px 0 0;padding:16px 18px max(18px,env(safe-area-inset-bottom))}}
@media ${FLAT}{.pair{display:grid;grid-template:auto auto auto 1fr/minmax(0,1fr) minmax(0,1fr);gap:12px 20px}.pair>*{grid-column:1}.pair>.side{grid-column:2;grid-row:1/span 4}}
@media (forced-colors:active){dialog,button{border:1px solid}.n{forced-color-adjust:none}.seg button[aria-pressed=true],.act[aria-pressed=true],.tile[aria-pressed=true]{background:Highlight;color:HighlightText;forced-color-adjust:none}}`;

/** Draws what root shows anew. The keyboard stays on what it was on, by its data-k. */
function redraw(root: ShadowRoot, at: Element, nodes: readonly Child[]): boolean {
  const k = (root.activeElement as HTMLElement | null)?.dataset["k"];
  at.replaceChildren(...nodes.filter((n): n is Node | string => !!n));
  const same = k ? [...at.querySelectorAll<HTMLElement>("[data-k]")].find((e) => e.dataset["k"] === k) : undefined;
  same?.focus({ preventScroll: true });
  return !!same;
}

export interface SheetOptions {
  label: string;
  /** What it shows now, which of its pages that is, and where the keyboard starts on it. */
  draw: () => { page: string; nodes: Child[]; first?: string };
  /** Escape, a phone's Back or a press beside it: whether that closes it. It may instead go back a page. */
  back?: () => boolean;
  /** A gamepad was pressed: whether that was for the page it shows. */
  pad?: (index: number) => boolean;
  closed?: () => void;
}

/** A dialog over the page, the same for a split and for screens. The arrow keys, a remote and a gamepad move about in it. */
export class Sheet {
  readonly #dialog: HTMLDialogElement;
  readonly #root: ShadowRoot;
  readonly #o: SheetOptions;
  readonly #pads = new Map<number, boolean>();
  #polling = 0;
  #page: string | null = null;
  /** Something in it is pressed or dragged. What changed meanwhile is drawn once that is let go of. */
  #held = false;
  #late = false;
  /** What opened it was pressed: the keys are the page's again once it closes. After a key they are where they were. */
  #pressed = false;

  constructor(root: ShadowRoot, o: SheetOptions) {
    this.#root = root;
    this.#o = o;
    const dialog = this.#dialog = el("dialog", { "aria-label": o.label }) as HTMLDialogElement;
    for (const type of ["pointerdown", "keydown"]) root.addEventListener(type, () => { if (!this.open) this.#pressed = type === "pointerdown"; }, true);
    dialog.addEventListener("cancel", (e) => {
      e.preventDefault();
      this.back();
    });
    // A browser may close it all the same when Escape is pressed twice.
    dialog.addEventListener("close", () => {
      cancelAnimationFrame(this.#polling);
      this.#pads.clear();
      if (this.#pressed) (root.activeElement as HTMLElement | null)?.blur();
      o.closed?.();
    });
    dialog.addEventListener("click", (e) => {
      const r = dialog.getBoundingClientRect();
      if (e.target === dialog && (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom)) this.back();
    });
    dialog.addEventListener("pointerdown", () => {
      this.#held = true;
      const ends = ["pointerup", "pointercancel"];
      const up = (): void => {
        for (const type of ends) removeEventListener(type, up, true);
        // After the click that comes of it.
        setTimeout(() => {
          this.#held = false;
          if (this.#late) this.draw();
        });
      };
      for (const type of ends) addEventListener(type, up, true);
    });
    dialog.addEventListener("keydown", (e) => {
      // The page under it hears none of what is typed here.
      e.stopPropagation();
      const way = ({ ArrowRight: [1, 0], ArrowLeft: [-1, 0], ArrowDown: [0, 1], ArrowUp: [0, -1] } as Record<string, [number, number]>)[e.key];
      if (!way || way[0] && (e.target as Element).tagName === "INPUT") return; // along a slider or a field is the browser's
      e.preventDefault();
      this.#move(...way);
    });
    root.append(dialog);
  }

  get open(): boolean { return this.#dialog.open; }
  show(): void {
    if (this.open) return this.draw();
    this.#page = null;
    this.#dialog.showModal();
    this.draw();
    this.#poll();
  }
  close(): void { this.#dialog.close(); }
  back(): void {
    if (this.#o.back?.() ?? true) this.close();
    else this.draw();
  }
  draw(): void {
    this.#late = this.#held;
    if (!this.open || this.#held) return;
    const { page, nodes, first = ".go" } = this.#o.draw();
    const turned = page !== this.#page;
    this.#page = page;
    if (!redraw(this.#root, this.#dialog, nodes) || turned) this.#dialog.querySelector<HTMLElement>(first)?.focus({ preventScroll: true });
  }

  /** Moves the keyboard as a remote's or a gamepad's cross would: along the row, or to the nearest one above or below. */
  #move(dx: number, dy: number): void {
    const all = [...this.#dialog.querySelectorAll<HTMLElement>("button,input")];
    const from = this.#root.activeElement as HTMLInputElement | null;
    if (!from || !all.includes(from)) return all[0]?.focus();
    // A gamepad's: with the keys the browser does it.
    if (dx && from.type === "range") {
      from.valueAsNumber += dx * 5;
      for (const type of ["input", "change"]) from.dispatchEvent(new Event(type));
      return;
    }
    const at = from.getBoundingClientRect();
    let best: HTMLElement | null = null, least = Infinity;
    for (const one of all) {
      const r = one.getBoundingClientRect();
      const ahead = dx > 0 ? r.left - at.right : dx ? at.left - r.right : dy > 0 ? r.top - at.bottom : at.top - r.bottom;
      // How far it is to the side: less than nothing where the two overlap.
      const aside = dx ? Math.max(r.top - at.bottom, at.top - r.bottom) : Math.max(r.left - at.right, at.left - r.right);
      const off = dx ? r.top + r.bottom - at.top - at.bottom : r.left + r.right - at.left - at.right;
      const cost = ahead + 3 * Math.max(0, aside) + Math.abs(off) / 100;
      if (one !== from && ahead > -4 && (dy || aside < -4) && cost < least) [best, least] = [one, cost];
    }
    best?.focus();
  }

  /** Gamepads are asked only while the sheet is open: the page has them otherwise. */
  #poll(): void {
    if (!this.open) return;
    for (const pad of navigator.getGamepads?.() ?? []) {
      if (!pad) continue;
      const pressed = (i: number): boolean => pad.buttons[i]?.pressed ?? false;
      const any = pad.buttons.some((b) => b.pressed), before = this.#pads.get(pad.index);
      this.#pads.set(pad.index, any);
      if (!any || before !== false) continue; // held since before the sheet opened, or since the last look
      if (this.#o.pad?.(pad.index)) continue;
      if (pressed(12)) this.#move(0, -1);
      else if (pressed(13)) this.#move(0, 1);
      else if (pressed(14)) this.#move(-1, 0);
      else if (pressed(15)) this.#move(1, 0);
      else if (pressed(1)) this.back();
      else if (pressed(0)) (this.#root.activeElement as HTMLElement | null)?.click();
    }
    this.#polling = requestAnimationFrame(() => this.#poll());
  }
}

/** The top of a sheet's page: what it is, and the way out of it. */
export const head = (title: string, close: string, out: () => void, extra?: string): HTMLElement =>
  el("div", { class: "head" }, el("h2", {}, title), extra && el("span", { class: "dim" }, extra),
    el("button", { class: "x", type: "button", "data-k": "close", "aria-label": close, click: out }, drawing(CLOSE)));

// ---- The picture of a split, and moving its panes in it ----

/** What fills one part of a split. */
export interface Pane {
  id: string;
  name: string;
  /** The page's own element for it, laid out by the split. Without one the page draws it where `draw` says. */
  element?: HTMLElement | undefined;
  /** In the small picture: an image's address, or else one or two characters, on a colour (#rrggbb). */
  picture?: string | undefined;
  mark?: string | undefined;
  color?: string | undefined;
  /** A drawing beside its name there, 24 by 24, such as what acts in it, and what that says to whoever can't see it. */
  d?: string | undefined;
  about?: string | undefined;
}

/** Something to do, as a button: `d` is its drawing, 24 by 24. */
export interface Act {
  id: string;
  name: string;
  d: string;
  act: () => void;
  pressed?: boolean;
}

export const lay = (e: HTMLElement, r: Rect): void => void Object.assign(e.style, { left: r.x + "%", top: r.y + "%", width: r.w + "%", height: r.h + "%" });
const button = (a: Act, kind = "wide"): HTMLElement => el("button", { class: kind, type: "button", "data-k": a.id, click: a.act,
  ...(a.pressed === undefined ? {} : { "aria-pressed": String(a.pressed) }) }, drawing(a.d), a.name);

/** A pane's picture, or its mark. */
export function face({ name, picture, mark, color }: Pane): HTMLElement {
  const letter = el("span", { class: "n", ...(color ? { style: paint(color) } : {}) }, [...(mark ?? name.trim())].slice(0, mark ? 2 : 1).join("").toUpperCase() || "?");
  if (!picture) return letter;
  const image = el("img", { class: "face", src: picture, alt: "", draggable: "false" });
  image.addEventListener("error", () => image.replaceWith(letter));
  return image;
}

/** A layout, drawn as it lays n panes out. */
const drawn = (layout: Layout, n: number): SVGElement => drawing("M3 5h18v14H3z" + arrange(layout, n, []).lines.map((l) =>
  `M${3 + l.x * 0.18} ${5 + l.y * 0.14}${l.dir === "v" ? "v" + l.len * 0.14 : "h" + l.len * 0.18}`).join(""));

export interface PictureOptions {
  words: Words;
  /** Two panes change places. */
  swap: (a: number, b: number) => void;
  lay: (layout: Layout) => void;
  /** They are all to be in one picture of the page's. */
  one?: (() => void) | undefined;
  /** What more can be done with a pane. */
  acts?: ((pane: Pane) => Act[]) | undefined;
  /** Another pane is chosen: it is to be drawn again. */
  again: () => void;
}

export interface Pictured {
  panes: readonly Pane[];
  how: How;
  /** The area's width over its height, and the most the picture may take, in pixels. */
  shape: number;
  room: readonly [number, number];
  /** The least share of it that a pane keeps, across and down. */
  least?: Least;
  /** The layouts to choose among: those for that many panes by default. */
  layouts?: readonly Layout[] | undefined;
  /** How many places it has at least. Those with no pane yet are drawn as free. */
  places?: number;
  /** Whether they are all in one picture of the page's, where it can draw one. How they lie is then how they would. */
  one?: boolean | undefined;
}

/** The split drawn small, in which its panes are moved about; the ways to lay them out; and what can be done with the pane
 *  that is chosen, one press each, for whoever can't drag. */
class Picture {
  readonly #o: PictureOptions;
  #chosen = "";
  /** The next pane that is pressed changes places with the one that is chosen. */
  #moves = false;

  constructor(o: PictureOptions) { this.#o = o; }

  choose(id: string): void {
    this.#chosen = id;
    this.#moves = false;
  }

  draw({ panes, how, shape, room: [most, tall], least, layouts = offered(panes.length, how.layout), places = 0, one }: Pictured): { board: HTMLElement; tiles: HTMLElement[]; rest: HTMLElement[] } {
    const { words: w, swap, lay: choose, one: join, acts, again } = this.#o, n = panes.length, all = Math.max(n, places);
    const width = Math.round(Math.min(most, tall * shape)), height = Math.round(width / shape);
    const { rects } = arrange(how.layout, all, how.sizes, least), at = Math.max(0, panes.findIndex((p) => p.id === this.#chosen)), pane = panes[at];
    // In one picture there is nothing to move about.
    const many = n > 1 && !one, moves = this.#moves && n > 2 && many;
    const over = (x: number, y: number): number => rects.slice(0, n).findIndex((r) => x >= r.x && x <= r.x + r.w && y >= r.y && y <= r.y + r.h);
    const press = (i: number): void => {
      const from = at, { id } = panes[i]!;
      if (!moves || i === from) this.choose(id);
      else {
        this.#moves = false;
        return swap(from, i);
      }
      again();
    };
    const tiles = panes.map((pane, i) => {
      const r = rects[i]!;
      let moved = false;
      const tile = el("button", { class: moves && i !== at ? "tile aim" : "tile", type: "button", "data-k": "pane-" + pane.id, title: many && w.drag,
        "aria-label": pane.name + (pane.about ? ", " + pane.about : ""), "aria-pressed": String(i === at), ...(pane.color ? { style: paint(pane.color) } : {}),
        click: () => { if (!moved) press(i); } },
        face(pane), r.w * width > 6400 && r.h * height > 6000 && el("span", { class: "name", dir: "auto" }, el("span", {}, pane.name), pane.d ? drawing(pane.d) : null));
      lay(tile, r);
      tile.onpointerdown = (e) => {
        moved = false;
        if (!many || e.button !== 0) return;
        const box = board.getBoundingClientRect();
        const to = (ev: PointerEvent): number => over((ev.clientX - box.left) * 100 / box.width, (ev.clientY - box.top) * 100 / box.height);
        tile.setPointerCapture(e.pointerId);
        tile.onpointermove = (ev) => {
          const x = ev.clientX - e.clientX, y = ev.clientY - e.clientY;
          if (!moved && Math.hypot(x, y) < 5) return;
          moved = true;
          tile.classList.add("held");
          tile.style.transform = `translate(${x}px,${y}px)`;
          tiles.forEach((one, j) => one.classList.toggle("over", j !== i && j === to(ev)));
        };
        tile.onpointerup = tile.onpointercancel = tile.onlostpointercapture = (ev) => {
          tile.onpointermove = tile.onpointerup = tile.onpointercancel = tile.onlostpointercapture = null;
          tile.classList.remove("held");
          tile.style.transform = "";
          for (const one of tiles) one.classList.remove("over");
          const other = ev.type === "pointerup" && moved ? to(ev) : -1;
          if (other >= 0 && other !== i) swap(i, other);
        };
      };
      return tile;
    });
    const free = rects.slice(n, all).map((r) => {
      const place = el("span", { class: "tile free" }, drawing(ADD));
      lay(place, r);
      return place;
    });
    const board = el("div", { class: one ? "board one" : "board", role: "group", "aria-label": w.title, style: `width:${width}px;height:${height}px` }, ...tiles, ...free);
    const way = (to: Layout | "one", is: boolean, art: SVGElement, does: () => void): HTMLElement =>
      el("button", { type: "button", "data-k": "place-" + to, title: w[to], "aria-label": w[to], "aria-pressed": String(is), click: does }, art);
    const can: Act[] = pane ? [
      ...(many ? [{ id: "swap", name: w.swap, d: SWAP, ...(n > 2 ? { pressed: moves } : {}), act: () => {
        if (n === 2) return swap(0, 1);
        this.#chosen = pane.id;
        this.#moves = !moves;
        again();
      } }] : []),
      ...acts?.(pane) ?? [],
    ] : [];
    return { board, tiles, rest: [
      ...(n > 1 && layouts.length + (join ? 1 : 0) > 1 ? [el("div", { class: "seg places", role: "group", "aria-label": w.place },
        join && way("one", !!one, drawn("cols", 1), join), ...layouts.map((l) => way(l, !one && l === how.layout, drawn(l, n), () => choose(l))))] : []),
      ...(pane && can.length > (n > 1 ? 0 : 1) ? [el("div", { class: "acts", role: "group", "aria-label": pane.name },
        n > 1 && el("p", { class: "dim", role: "status" }, moves ? named(w.swapWith, pane.name) : pane.name), el("div", {}, ...can.map((a) => button(a, "act"))))] : can.map((a) => button(a))),
    ] };
  }
}

// ---- The split itself ----

/** Where a pane is, in whole pixels of the area, with no gap where two meet. */
export interface Laid {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
  turned: boolean;
}

export interface SplitOptions {
  /** What is split. It is positioned. The whole page by default. */
  area?: HTMLElement;
  /** Called with where each pane is, as they are shown and whenever that changes. */
  draw?: (laid: Laid[]) => void;
  /** The person moved a line or a pane, or chose a layout: how it lies now. It is not called while a line is on its way. */
  changed?: (now: Lies) => void;
  /** Remember on this device what the person chose, under this name of the app's own: for each number of panes, held
   *  upright, low and neither. Without it that lasts as long as the page. */
  keep?: string;
  /** In an area this many pixels across, or less, panes that were put side by side elsewhere are stacked. */
  narrow?: number;
  /** The least width and height a pane needs, in pixels. Where the area has room for that, no pane has less, and the menu has
   *  no layout that would give it less. */
  least?: number;
  /** How n panes lie in an area of that shape, its width over its height, until the person chooses: `suited` by default. */
  suits?: (n: number, shape: number) => Layout;
  /** What more it can show, and showing it. */
  add?: { name: string; choices: () => Pane[]; pick: (id: string) => void };
  /** The page can draw all the panes in one picture too, and does until the person gives each a part of the area (Split.one). */
  one?: boolean;
  /** A pane can be turned upside down, for two at a table. */
  turn?: boolean;
  /** What else can be done with a pane, such as closing it, and what else is in the menu. */
  acts?: (pane: Pane) => Act[];
  more?: Act[];
  /** The menu lies over the page, or no longer does. */
  over?: (open: boolean) => void;
  /** For a page with a sheet of its own that has the split's controls in it: opens it, and draws them again. */
  menu?: { open: () => void; draw: () => void };
  words?: Partial<Words>;
}

/** How the panes lie, in their order: or how they would, while they are all in one picture. */
export type Lies = How & { panes: string[]; one?: true };

interface Kept {
  order: string[];
  how: Record<string, How>;
  one: boolean;
}

/** Splits an area between the panes it is shown. */
export class Split {
  readonly #o: SplitOptions;
  readonly #w: Words;
  readonly #host = document.createElement("webapps-split");
  readonly #root = this.#host.attachShadow({ mode: "open" });
  readonly #shield = el("div", { class: "shield", hidden: true });
  readonly #handle: HTMLElement;
  readonly #sheet: Sheet;
  /** The page hears that it has another size before the area does: what is in frames then gets its own in the same picture. */
  readonly #resized = (): void => { if (this.#area().join() !== this.#size) this.#place(); };
  readonly #sizes = new ResizeObserver(this.#resized);
  /** The area's, as the panes were last laid out in it. */
  #size = "";
  readonly #turned = new Set<string>();
  #panes: Pane[] = [];
  /** How whoever shows them says they lie, or null when that is this device's own to remember. */
  #given: How | null = null;
  /** Side by side was chosen in the narrow area itself. */
  #across = false;
  #kept: Kept;
  #lines: Line[] = [];
  #bars: HTMLElement[] = [];
  #on: number[] = [];
  #dragged = false;
  /** Lets go of the line that is being dragged: where it is now, unless its panes went. */
  #drop: ((keep: boolean) => void) | null = null;
  readonly #picture: Picture;
  #adding = false;
  #tiles: HTMLElement[] = [];
  #ranges = new Map<number, () => void>();

  constructor(o: SplitOptions) {
    this.#o = o;
    this.#w = { ...WORDS[language()], ...o.words };
    this.#kept = this.#recall();
    this.#picture = new Picture({
      words: this.#w, again: () => this.#redraw(),
      swap: (a, b) => {
        const panes = [...this.#panes];
        this.#picture.choose(panes[a]!.id);
        [panes[a], panes[b]] = [panes[b]!, panes[a]!];
        this.#panes = panes;
        const ids = panes.map((p) => p.id);
        this.#kept.order = [...ids, ...this.#kept.order.filter((id) => !ids.includes(id))].slice(0, 64);
        this.#set({});
      },
      lay: (layout) => this.lay(layout),
      ...(o.one && { one: () => { this.one = true; } }),
      acts: (pane) => [
        ...(o.turn && this.#panes.length > 1 && !this.one ? [{ id: "turn", name: this.#w.turn, d: TURN, pressed: this.#turned.has(pane.id), act: () => {
          if (!this.#turned.delete(pane.id)) this.#turned.add(pane.id);
          this.#set({});
        } }] : []),
        // What it did may be to be seen in the menu.
        ...(o.acts?.(pane) ?? []).map((a) => ({ ...a, act: () => { a.act(); this.#redraw(); } })),
      ],
    });
    if (!o.area) this.#host.setAttribute("whole", "");
    const { title } = this.#w;
    this.#handle = el("button", { class: "handle over", type: "button", title, "aria-label": title, "aria-haspopup": "dialog", hidden: true,
      click: () => { if (!this.#dragged) this.open(this.#handle); } }, drawing(DOTS));
    this.#handle.onpointerdown = (e) => this.#drag(this.#handle, e, handleAt(this.#lines)?.on ?? []);
    this.#root.append(el("style", {}, STYLE + OWN), this.#shield, this.#handle);
    this.#sheet = new Sheet(this.#root, {
      label: title,
      draw: () => this.#menu(),
      back: () => !this.#adding || (this.#adding = false),
      closed: () => {
        this.#adding = false;
        o.over?.(false);
      },
    });
    (o.area ?? document.documentElement).append(this.#host);
    this.#sizes.observe(this.#host);
    addEventListener("resize", this.#resized);
  }

  /** Shows these panes. With `how` they lie as it says; without, as the person last had that many of them here, or else as
   *  suits the area. */
  show(panes: readonly Pane[], how: How | null = null): void {
    const came = panes.find(({ id }) => !this.#panes.some((p) => p.id === id)), others = !!came || panes.length !== this.#panes.length;
    if (others) this.#drop?.(false);
    if (panes.every(({ id }) => !this.#panes.some((p) => p.id === id)) || panes.length !== this.#panes.length) this.#across = false;
    for (const id of this.#turned) if (!panes.some((p) => p.id === id)) this.#turned.delete(id);
    const at = ({ id }: Pane): number => (this.#kept.order.indexOf(id) + 1 || this.#kept.order.length + 1);
    this.#panes = how ? [...panes] : [...panes].sort((a, b) => at(a) - at(b));
    this.#given = how && { layout: how.layout, sizes: sizesFor(how.layout, panes.length, how.sizes) };
    this.#place();
    if (others) this.#on = handleAt(this.#lines)?.on ?? [];
    if (came && this.#sheet.open) this.#picture.choose(came.id);
    if (panes.length) this.#sheet.draw();
    else this.close();
  }

  /** Lays them out that way, as the menu does: for a page that has buttons of its own for it. */
  lay(layout: Layout): void {
    this.#across = layout === "cols";
    this.#kept.one = false;
    this.#set({ layout, sizes: sizesFor(layout, this.#panes.length, this.#how().sizes) });
  }

  /** How the panes lie, for show or an address. */
  get now(): Lies {
    const { layout, sizes } = this.#given ?? this.#how();
    return { layout, sizes: sizesFor(layout, this.#panes.length, sizes), panes: this.#panes.map((p) => p.id), ...(this.one && { one: true }) };
  }

  /** Whether the panes are all in one picture, for a page that can draw it: each has the whole area. Set, it is as chosen in the menu. */
  get one(): boolean { return !!this.#o.one && this.#kept.one; }
  set one(on: boolean) {
    if (on === this.one) return;
    this.#kept.one = on;
    this.#set({});
  }

  /** The width and height of what is split, in pixels: 0 while it is hidden. */
  get size(): readonly [number, number] { return this.#area(); }

  /** Whether its handle is shown. The lines move without it. */
  get handle(): boolean { return !this.#handle.classList.contains("off"); }
  set handle(shown: boolean) { this.#handle.classList.toggle("off", !shown); }
  /** Where the middle of its handle is, in pixels of the area, for what the page has round it: null without one. */
  get grip(): readonly [number, number] | null {
    const at = this.handle ? handleAt(this.#lines) : null, [width, height] = this.#area();
    return at && [at.x * width / 100, at.y * height / 100];
  }

  /** Opens the menu. Closed, it gives the keyboard back to `by`, if that has it. */
  open(by?: HTMLElement): void {
    this.#on = handleAt(this.#lines)?.on ?? [];
    this.#ask(by);
  }
  close(): void { if (this.#sheet.open) this.#sheet.close(); }

  /** Takes it out of the page. Its panes' elements are the page's own, and stay. */
  end(): void {
    this.close();
    this.#drop?.(false);
    this.#sizes.disconnect();
    removeEventListener("resize", this.#resized);
    this.#host.remove();
  }

  /** Its picture, what goes with it, and its lines' places, for a sheet of the page's own (`menu`). */
  controls(room: readonly [number, number]): { board: HTMLElement; rest: HTMLElement[]; sizes: HTMLElement[] } {
    const size = this.#area(), [width, height] = size, how = this.#how(), n = this.#panes.length, { least = 0 } = this.#o;
    const all = offered(n, how.layout), roomy = all.filter((l) => fits(l, n, size, least));
    const layouts = roomy.length ? all.filter((l) => l === how.layout || roomy.includes(l)) : all;
    const { board, tiles, rest } = this.#picture.draw({ panes: this.#panes, how, layouts, least: leastShare(size, least), one: this.one, shape: clamp(width / height || 1.6, 0.4, 3), room });
    this.#tiles = tiles;
    this.#ranges.clear();
    return { board, rest, sizes: this.#on.filter((i) => this.#lines[i]).map((i) => this.#range(i)) };
  }

  // ---- how they lie ----

  #area(): [number, number] { return [this.#host.clientWidth, this.#host.clientHeight]; }
  /** What it is remembered by: how many there are, and whether the area is upright, or low. */
  #key(): string {
    const [width, height] = this.#area();
    return this.#panes.length + (width < height ? "u" : height < LOW ? "l" : "w");
  }
  #how(): How {
    const [width, height] = this.#area(), n = this.#panes.length;
    if (!this.#given) return this.#kept.how[this.#key()] ?? { layout: (this.#o.suits ?? suited)(n, width / height), sizes: [] };
    return this.#given.layout === "cols" && !this.#across && width <= (this.#o.narrow ?? 0) ? { ...this.#given, layout: "rows" } : this.#given;
  }
  /** The person's own change, whole or on its way. */
  #set(how: Partial<How>, whole = true): void {
    if (this.#given) this.#given = { ...this.#given, ...how };
    else if (how.sizes) this.#kept.how[this.#key()] = { ...this.#how(), ...how };
    this.#place();
    if (how.layout) this.#on = handleAt(this.#lines)?.on ?? [];
    if (!whole) return;
    this.#save();
    this.#o.changed?.(this.now);
    this.#redraw();
  }
  #redraw(): void {
    if (this.#o.menu) this.#o.menu.draw();
    else this.#sheet.draw();
  }
  #recall(): Kept {
    const fresh: Kept = { order: [], how: {}, one: true };
    if (this.#o.keep === undefined) return fresh;
    try {
      const got = JSON.parse(localStorage.getItem(this.#store()) ?? "{}") as Partial<Kept>;
      if (Array.isArray(got.order)) fresh.order = got.order.filter((id) => typeof id === "string");
      fresh.one = got.one !== false;
      for (const [key, how] of Object.entries(got.how ?? {}))
        if (isLayout(how.layout) && Array.isArray(how.sizes) && how.sizes.every((s) => typeof s === "number")) fresh.how[key] = how;
    } catch { /* No storage, or something else's: as suits the area. */ }
    return fresh;
  }
  #save(): void {
    if (this.#o.keep === undefined || this.#given) return;
    try {
      localStorage.setItem(this.#store(), JSON.stringify(this.#kept));
    } catch { /* It lasts as long as the page. */ }
  }
  #store(): string { return "webapps.split:" + location.pathname + ":" + this.#o.keep; }

  /** Lays the panes out, and what lies between them. */
  #place(): void {
    const size = this.#area(), [width, height] = size, { layout, sizes } = this.#how(), n = this.#panes.length;
    const got = arrange(layout, n, sizes, leastShare(size, this.#o.least ?? 0)), one = this.one && n > 1, [whole] = arrange("cols", 1, []).rects;
    this.#size = size.join();
    this.#lines = n && !one ? got.lines : [];
    const px = (percent: number, of: number): number => Math.round(percent * of / 100);
    const laid = this.#panes.map(({ id, element }, i) => {
      const r = one ? whole! : got.rects[i]!, turned = !one && this.#turned.has(id), x = px(r.x, width), y = px(r.y, height);
      if (element) {
        lay(element, r);
        element.style.position = "absolute";
        element.style.transform = turned ? "rotate(180deg)" : "";
      }
      const tile = this.#tiles[i];
      if (tile) lay(tile, got.rects[i]!);
      return { id, x, y, width: px(r.x + r.w, width) - x, height: px(r.y + r.h, height) - y, turned };
    });
    this.#lines.forEach((l, i) => this.#bar(l, i));
    for (const bar of this.#bars.splice(this.#lines.length)) bar.remove();
    const at = handleAt(this.#lines);
    this.#handle.hidden = !at;
    if (at) Object.assign(this.#handle.style, { left: at.x + "%", top: at.y + "%" });
    for (const show of this.#ranges.values()) show();
    if (n && width && height) this.#o.draw?.(laid);
  }

  /** What a line is called, and its pane's share. */
  #told(l: Line): { name: string; value: string; min: string; max: string } {
    const short = (n: number): string => String(Math.round(n * 10) / 10);
    return { name: named(l.dir === "v" ? this.#w.width : this.#w.height, this.#panes[l.pane]?.name ?? ""), value: short(l.size), min: short(l.min), max: short(l.max) };
  }
  #bar(l: Line, i: number): void {
    let bar = this.#bars[i];
    if (!bar) {
      const made = bar = this.#bars[i] = el("div", { role: "separator", tabindex: "0", title: this.#w.line, "aria-haspopup": "dialog",
        click: () => { if (!this.#dragged) this.#openAt(i, made); } });
      made.onpointerdown = (e) => this.#drag(made, e, [i]);
      made.onkeydown = (e) => this.#pressed(e, i, made);
      this.#handle.before(made);
    }
    bar.className = "line " + l.dir;
    Object.assign(bar.style, { left: l.x + "%", top: l.y + "%", width: l.dir === "h" ? l.len + "%" : "", height: l.dir === "v" ? l.len + "%" : "" });
    const { name, value, min, max } = this.#told(l);
    for (const [key, text] of Object.entries({ label: name, orientation: l.dir === "v" ? "vertical" : "horizontal", valuemin: min, valuemax: max, valuenow: value, valuetext: value + "%" }))
      bar.setAttribute("aria-" + key, text);
  }

  // ---- moving a line ----

  #drag(grip: HTMLElement, e: PointerEvent, on: readonly number[]): void {
    if (e.button !== 0) return; // another finger may be on a pane meanwhile
    e.preventDefault();
    this.#drop?.(true);
    this.#dragged = false;
    grip.setPointerCapture(e.pointerId);
    const box = this.#host.getBoundingClientRect();
    const move = (ev: PointerEvent): void => {
      if (ev.pointerId !== e.pointerId || !this.#dragged && Math.hypot(ev.clientX - e.clientX, ev.clientY - e.clientY) < 5) return;
      if (!this.#dragged) {
        // Over the panes, whose own pages would otherwise take the pointer.
        this.#dragged = true;
        this.#shield.hidden = false;
        this.#shield.style.cursor = on.length > 1 ? "move" : this.#lines[on[0]!]?.dir === "v" ? "col-resize" : "row-resize";
      }
      for (const i of on) {
        const l = this.#lines[i];
        if (l) this.#set({ sizes: l.move(l.dir === "v" ? (ev.clientX - box.left) * 100 / box.width : (ev.clientY - box.top) * 100 / box.height) }, false);
      }
    };
    const up = (ev: PointerEvent): void => {
      if (ev.pointerId === e.pointerId) this.#drop?.(true);
    };
    const ends = ["pointerup", "pointercancel", "lostpointercapture"] as const;
    this.#drop = (keep) => {
      this.#drop = null;
      this.#shield.hidden = true;
      grip.removeEventListener("pointermove", move);
      for (const type of ends) grip.removeEventListener(type, up);
      if (grip.hasPointerCapture(e.pointerId)) grip.releasePointerCapture(e.pointerId);
      if (keep && this.#dragged) this.#set({});
      setTimeout(() => { this.#dragged = false; }); // after the click that comes of it
    };
    grip.addEventListener("pointermove", move);
    for (const type of ends) grip.addEventListener(type, up);
  }
  #pressed(e: KeyboardEvent, i: number, bar: HTMLElement): void {
    const l = this.#lines[i];
    if (!l || e.metaKey || e.altKey || e.ctrlKey) return;
    const at = l.dir === "v" ? l.x : l.y, step = e.shiftKey ? 10 : 2;
    let sizes: number[];
    if (e.key === (l.dir === "v" ? "ArrowLeft" : "ArrowUp")) sizes = l.move(at - step);
    else if (e.key === (l.dir === "v" ? "ArrowRight" : "ArrowDown")) sizes = l.move(at + step);
    else if (e.key === "Home") sizes = l.resize(l.min);
    else if (e.key === "End") sizes = l.resize(l.max);
    else if (e.key === "Enter" || e.key === " ") {
      e.preventDefault();
      return this.#openAt(i, bar);
    } else return;
    e.preventDefault();
    this.#set({ sizes });
  }

  // ---- its menu ----

  #openAt(i: number, by: HTMLElement): void {
    this.#on = [i];
    this.#ask(by);
  }
  #ask(by?: HTMLElement): void {
    if (this.#sheet.open) return;
    // A press that a drag may follow gives no focus, which a dialog gives back as it closes.
    by?.focus({ preventScroll: true });
    if (this.#o.menu) return this.#o.menu.open();
    this.#sheet.show();
    this.#o.over?.(true);
  }
  /** A line's place, for whoever can't drag it: what shows it as it is. */
  #range(i: number): HTMLElement {
    const range = el("input", { type: "range", step: "any", "data-k": "size-" + i }) as HTMLInputElement, text = el("span");
    const show = (): void => {
      const l = this.#lines[i];
      if (!l) return;
      const { name, value, min, max } = this.#told(l);
      range.min = min;
      range.max = max;
      range.value = value;
      range.setAttribute("aria-label", name);
      range.setAttribute("aria-valuetext", value + "%");
      text.textContent = name + " · " + value + "%";
    };
    range.oninput = () => {
      const l = this.#lines[i];
      if (l && Number.isFinite(range.valueAsNumber)) this.#set({ sizes: l.resize(range.valueAsNumber) }, false);
    };
    range.onchange = () => this.#set({});
    this.#ranges.set(i, show);
    show();
    return el("label", { class: "size" }, text, range);
  }
  #menu(): { page: string; nodes: Child[]; first?: string } {
    const { add, more = [] } = this.#o, w = this.#w, n = this.#panes.length;
    const choices = add && n < MAX_PANES ? add.choices() : [];
    const pick = (id: string) => () => {
      this.#adding = false;
      add?.pick(id);
      this.#sheet.draw();
    };
    if (add && this.#adding && choices.length) return { page: "add", first: ".opt", nodes: [head(add.name, w.close, () => this.#sheet.back()),
      el("div", { class: "body list" }, ...choices.map((p) => el("button", { class: "opt", type: "button", "data-k": "add-" + p.id, click: pick(p.id) }, face(p), p.name)))] };
    const [only] = choices, { board, rest, sizes } = this.controls(matchMedia(FLAT).matches ? [Math.min(280, innerWidth / 2 - 48), innerHeight * 0.5]
      : [Math.min(356, innerWidth - 36), Math.min(240, innerHeight * 0.34)]);
    return { page: "", nodes: [
      head(w.title, w.close, () => this.#sheet.close()),
      el("div", { class: "body pair" }, board, el("div", { class: "side" }, ...rest,
        add && only && button({ id: "add", name: add.name, d: ADD, act: choices.length > 1 ? () => {
          this.#adding = true;
          this.#sheet.draw();
        } : pick(only.id) })), ...sizes),
      el("div", { class: "foot" }, ...more.map((a) => button({ ...a, act: () => {
        this.#sheet.close();
        a.act();
      } })), el("button", { class: "go", type: "button", "data-k": "done", click: () => this.#sheet.close() }, w.done)),
    ] };
  }
}

const OWN = `
@media ${FLAT}{:host{--_wide:640px}}
:host{position:absolute;z-index:3;top:0;right:0;bottom:0;left:0;pointer-events:none}
:host([whole]){position:fixed;z-index:2147483646}
.shield{position:absolute;top:0;right:0;bottom:0;left:0;pointer-events:auto}
.line{position:absolute;pointer-events:auto;touch-action:none}
.line.v{width:9px;margin-left:-4px;cursor:col-resize}
.line.h{height:9px;margin-top:-4px;cursor:row-resize}
.line::after{content:"";position:absolute;background:var(--_line);transition:background .15s}
.line.v::after{top:0;right:4px;bottom:0;left:4px}
.line.h::after{top:4px;right:0;bottom:4px;left:0}
.line:hover::after,.line:focus-visible::after,.shield:not([hidden])~.line::after{background:var(--_on)}
.line:focus-visible{outline:none}
.line:focus-visible::after{box-shadow:0 0 0 2px var(--_on)}
.handle{position:absolute;display:grid;place-items:center;width:44px;height:44px;transform:translate(-50%,-50%);pointer-events:auto;touch-action:none}
.handle svg{width:32px;height:32px;padding:5px;stroke-width:3.2;border-radius:50%;background:var(--_paper);border:1px solid var(--_line);box-shadow:0 2px 10px rgba(0,0,0,.3)}
.handle:hover svg{background:var(--_raised)}
.handle.off{display:none}`;

/** Splits an area of the page between panes, or all of it. */
export function openSplit(o: SplitOptions = {}): Split { return new Split(o); }

/** The picture of a split by itself, for choosing how panes are to lie before they are opened. */
export function openPicture(o: Pick<PictureOptions, "swap" | "lay" | "acts"> & { words?: Partial<Words> }): { element: HTMLElement; show: (now: Pictured) => void } {
  const element = document.createElement("webapps-split-picture"), root = element.attachShadow({ mode: "open" });
  const at = el("div", { class: "over alone" });
  root.append(el("style", {}, STYLE + ":host{display:block}.alone{display:flex;align-items:center;gap:16px}.side{flex:1;gap:8px}.board{margin:0}"), at);
  let last: Pictured | null = null;
  const picture = new Picture({ ...o, words: { ...WORDS[language()], ...o.words }, again: () => { if (last) show(last); } });
  const show = (now: Pictured): void => {
    last = now;
    const { board, rest } = picture.draw(now);
    redraw(root, at, [board, el("div", { class: "side" }, ...rest)]);
  };
  return { element, show };
}
