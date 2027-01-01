// How an area is split between panes, and how a person moves them about: one way for the shell's own stage (stage.ts), for
// an app with several views of its own (`import { openSplit } from "/.webapps/split.js"`), and for one app on several
// screens (screens.ts). What a pane shows is for whoever uses it to say. It imports nothing, so an app that also runs
// without a shell can carry a copy of it.
var __classPrivateFieldSet = (this && this.__classPrivateFieldSet) || function (receiver, state, value, kind, f) {
    if (kind === "m") throw new TypeError("Private method is not writable");
    if (kind === "a" && !f) throw new TypeError("Private accessor was defined without a setter");
    if (typeof state === "function" ? receiver !== state || !f : !state.has(receiver)) throw new TypeError("Cannot write private member to an object whose class did not declare it");
    return (kind === "a" ? f.call(receiver, value) : f ? f.value = value : state.set(receiver, value)), value;
};
var __classPrivateFieldGet = (this && this.__classPrivateFieldGet) || function (receiver, state, kind, f) {
    if (kind === "a" && !f) throw new TypeError("Private accessor was defined without a getter");
    if (typeof state === "function" ? receiver !== state || !f : !state.has(receiver)) throw new TypeError("Cannot read private member from an object whose class did not declare it");
    return kind === "m" ? f : kind === "a" ? f.call(receiver) : f ? f.value : state.get(receiver);
};
var _Sheet_instances, _Sheet_dialog, _Sheet_root, _Sheet_o, _Sheet_pads, _Sheet_polling, _Sheet_page, _Sheet_held, _Sheet_late, _Sheet_pressed, _Sheet_move, _Sheet_poll, _Picture_o, _Picture_chosen, _Picture_moves, _Split_instances, _Split_o, _Split_w, _Split_host, _Split_root, _Split_shield, _Split_handle, _Split_sheet, _Split_resized, _Split_sizes, _Split_size, _Split_turned, _Split_panes, _Split_given, _Split_across, _Split_kept, _Split_lines, _Split_bars, _Split_on, _Split_dragged, _Split_drop, _Split_picture, _Split_adding, _Split_tiles, _Split_ranges, _Split_area, _Split_key, _Split_how, _Split_set, _Split_redraw, _Split_recall, _Split_save, _Split_store, _Split_place, _Split_told, _Split_bar, _Split_drag, _Split_pressed, _Split_openAt, _Split_ask, _Split_range, _Split_menu;
// ---- Where the panes are: nothing here touches the DOM ----
/** Side by side, stacked, a grid, or one large pane with the rest beside it. The first pane is the large one. */
export const LAYOUTS = ["cols", "rows", "grid", "main", "main-right", "main-top", "main-bottom"];
export const isLayout = (v) => LAYOUTS.some((l) => l === v);
/** The most panes a split holds. */
export const MAX_PANES = 4;
/** The least share of the area a pane keeps, in percent. */
export const MIN_SHARE = 10;
const leastShare = (size, least) => {
    const [wide, high] = size.map((of) => least ? Math.max(MIN_SHARE, least * 100 / of) : MIN_SHARE);
    return [wide, high];
};
const isMain = (layout) => layout.startsWith("main");
const inRange = (x) => Number.isFinite(x) && x >= MIN_SHARE && x <= 100 - MIN_SHARE;
const clamp = (v, lo, hi) => Math.min(hi, Math.max(lo, v));
const even = (n) => Array(n).fill(100 / n);
function defaultSizes(layout, n) {
    if (n <= 1)
        return [100];
    if (layout === "grid")
        return [50, 50];
    return isMain(layout) ? [62, ...even(n - 1)] : even(n);
}
/** The sizes given, or null when they don't fit that layout of n panes. A rounding gap is filled without making a pane
 *  smaller than it may be. */
export function checkedSizes(layout, n, given) {
    var _a;
    if (!given.length || n <= 1)
        return defaultSizes(layout, n);
    if (layout === "grid")
        return given.length === 2 && given.every(inRange) ? [...given] : null;
    if (given.length !== n || !given.every((x) => Number.isFinite(x) && x >= MIN_SHARE))
        return null;
    const main = isMain(layout), large = (_a = given[0]) !== null && _a !== void 0 ? _a : 0;
    if (main && !inRange(large))
        return null;
    const shares = given.slice(main ? 1 : 0);
    const gap = 100 - shares.reduce((x, y) => x + y, 0);
    if (Math.abs(gap) >= 1)
        return null;
    const largest = Math.max(...shares);
    shares[shares.indexOf(largest)] = largest + gap;
    return main ? [large, ...shares] : shares;
}
/** The sizes given, when they fit that layout of n panes; even ones when not. */
export const sizesFor = (layout, n, given) => { var _a; return (_a = checkedSizes(layout, n, given)) !== null && _a !== void 0 ? _a : defaultSizes(layout, n); };
/** An area less high than this, in pixels, is low: a phone held sideways, or a strip of a window. */
const LOW = 480;
/** The layout for n panes in an area of that shape, its width over its height, until somebody chooses another. */
export const suited = (n, shape) => n > 2 ? "grid" : shape < 1 ? "rows" : "cols";
/** The layouts to choose among for n panes, the one they have among them. */
export const offered = (n, now) => LAYOUTS.filter((l) => l === now || n > 1 && (l === "cols" || l === "rows" || n > 3 || n > 2 && l !== "main-bottom"));
/** How they lie once there are more or fewer: as suits them, or as somebody chose. */
export function refitted({ layout }, from, to) {
    const next = layout === suited(from, 2) || !offered(to).includes(layout) ? suited(to, 2) : layout;
    return { layout: next, sizes: sizesFor(next, to, []) };
}
/** Shares that are at least so much each, where there is room for that: what some lack, the others give. */
function raised(shares, least) {
    const spare = shares.reduce((all, s) => all + s, 0) - least * shares.length;
    if (spare < 0 || shares.every((s) => s >= least))
        return [...shares];
    const over = shares.reduce((all, s) => all + Math.max(0, s - least), 0);
    return shares.map((s) => least + Math.max(0, s - least) * spare / over);
}
/** `after`: the pane comes after its line, and grows as the line goes back. */
function line(dir, pane, size, [cross, len], least, apply, { start = 0, total = 100, after = false } = {}) {
    const at = after ? start + total - size : start + size, need = least[dir === "v" ? 0 : 1];
    // Where the two haven't room for that, the line goes as far as any.
    const min = need * 2 <= total ? need : MIN_SHARE, max = total - min;
    const resize = (n) => apply(clamp(n, min, max));
    return {
        dir, pane, size, min, max, len, resize, x: dir === "v" ? at : cross, y: dir === "h" ? at : cross,
        move: (to) => resize(after ? start + total - to : to - start),
    };
}
/** Panes one after another across a band of the area. A line changes the two beside it, and no other. */
function run(dir, shares, first, band, least, apply) {
    const rects = [], lines = [];
    const [cross, len] = band;
    let at = 0;
    shares.forEach((size, i) => {
        rects.push(dir === "v" ? { x: at, y: cross, w: size, h: len } : { x: cross, y: at, w: len, h: size });
        const next = shares[i + 1];
        if (next !== undefined)
            lines.push(line(dir, first + i, size, band, least, (n) => {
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
export function arrange(layout, n, sizes, least = [MIN_SHARE, MIN_SHARE]) {
    var _a;
    if (n <= 1)
        return { rects: [{ x: 0, y: 0, w: 100, h: 100 }], lines: [] };
    const [given = 50, ...others] = sizesFor(layout, n, sizes), [wide, high] = least;
    const share = (a, of) => { var _a; return (_a = raised([a, 100 - a], of)[0]) !== null && _a !== void 0 ? _a : a; };
    if (layout === "cols")
        return run("v", raised([given, ...others], wide), 0, [0, 100], least, (s) => s);
    if (layout === "rows")
        return run("h", raised([given, ...others], high), 0, [0, 100], least, (s) => s);
    if (layout === "grid") {
        const x = share(given, wide), y = share((_a = others[0]) !== null && _a !== void 0 ? _a : 50, high);
        if (n === 2)
            return run("v", [x, 100 - x], 0, [0, 100], least, ([w = 50]) => [w, y]);
        const below = n === 3 ? [{ x: 0, y, w: 100, h: 100 - y }] : [{ x: 0, y, w: x, h: 100 - y }, { x, y, w: 100 - x, h: 100 - y }];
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
export const fits = (layout, n, size, least) => {
    const [wide, high] = leastShare(size, least);
    return arrange(layout, n, [], [wide, high]).rects.every((r) => r.w > wide - 0.01 && r.h > high - 0.01); // a rounding gap
};
/** Where the handle is: where two lines meet, or else on a line, as near the middle as there is. It moves what meets there. */
export function handleAt(lines) {
    const spots = [];
    const within = (at, from, len) => at > from - 0.01 && at < from + len + 0.01;
    lines.forEach((v, i) => lines.forEach((l, j) => {
        if (v.dir === "v" && l.dir === "h" && within(v.x, l.x, l.len) && within(l.y, v.y, v.len))
            spots.push({ x: v.x, y: l.y, on: [i, j] });
    }));
    if (!spots.length)
        lines.forEach((l, i) => spots.push({ x: l.dir === "v" ? l.x : l.x + l.len / 2, y: l.dir === "h" ? l.y : l.y + l.len / 2, on: [i] }));
    const off = ({ x, y }) => Math.hypot(x - 50, y - 50);
    return spots.reduce((best, one) => !best || off(one) < off(best) - 0.01 ? one : best, null);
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
/** The browser's first language there are words for. */
export function language() {
    const first = navigator.languages.map((l) => l.slice(0, 2).toLowerCase()).find((l) => ["en", "nb", "nn", "no"].includes(l));
    return first === undefined || first === "en" ? "en" : "nb";
}
/** A text with a name in it. */
export const named = (text, name) => text.replace("{name}", () => name);
/** An element. An attribute that is a function is what a click on it does. */
export function el(tag, attrs = {}, ...children) {
    const made = document.createElement(tag);
    for (const [name, value] of Object.entries(attrs)) {
        if (typeof value === "function")
            made.addEventListener("click", value);
        else if (value === true)
            made.setAttribute(name, "");
        else if (value !== false)
            made.setAttribute(name, value);
    }
    for (const child of children)
        if (child)
            made.append(child);
    return made;
}
/** A line drawing, 24 by 24, in the colour of the text round it. */
export function drawing(d) {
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
export function paint(color = "#ffffff") {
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
function redraw(root, at, nodes) {
    var _a;
    const k = (_a = root.activeElement) === null || _a === void 0 ? void 0 : _a.dataset["k"];
    at.replaceChildren(...nodes.filter((n) => !!n));
    const same = k ? [...at.querySelectorAll("[data-k]")].find((e) => e.dataset["k"] === k) : undefined;
    same === null || same === void 0 ? void 0 : same.focus({ preventScroll: true });
    return !!same;
}
/** A dialog over the page, the same for a split and for screens. The arrow keys, a remote and a gamepad move about in it. */
export class Sheet {
    constructor(root, o) {
        _Sheet_instances.add(this);
        _Sheet_dialog.set(this, void 0);
        _Sheet_root.set(this, void 0);
        _Sheet_o.set(this, void 0);
        _Sheet_pads.set(this, new Map());
        _Sheet_polling.set(this, 0);
        _Sheet_page.set(this, null);
        /** Something in it is pressed or dragged. What changed meanwhile is drawn once that is let go of. */
        _Sheet_held.set(this, false);
        _Sheet_late.set(this, false);
        /** What opened it was pressed: the keys are the page's again once it closes. After a key they are where they were. */
        _Sheet_pressed.set(this, false);
        __classPrivateFieldSet(this, _Sheet_root, root, "f");
        __classPrivateFieldSet(this, _Sheet_o, o, "f");
        const dialog = __classPrivateFieldSet(this, _Sheet_dialog, el("dialog", { "aria-label": o.label }), "f");
        for (const type of ["pointerdown", "keydown"])
            root.addEventListener(type, () => { if (!this.open)
                __classPrivateFieldSet(this, _Sheet_pressed, type === "pointerdown", "f"); }, true);
        dialog.addEventListener("cancel", (e) => {
            e.preventDefault();
            this.back();
        });
        // A browser may close it all the same when Escape is pressed twice.
        dialog.addEventListener("close", () => {
            var _a, _b;
            cancelAnimationFrame(__classPrivateFieldGet(this, _Sheet_polling, "f"));
            __classPrivateFieldGet(this, _Sheet_pads, "f").clear();
            if (__classPrivateFieldGet(this, _Sheet_pressed, "f"))
                (_a = root.activeElement) === null || _a === void 0 ? void 0 : _a.blur();
            (_b = o.closed) === null || _b === void 0 ? void 0 : _b.call(o);
        });
        dialog.addEventListener("click", (e) => {
            const r = dialog.getBoundingClientRect();
            if (e.target === dialog && (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom))
                this.back();
        });
        dialog.addEventListener("pointerdown", () => {
            __classPrivateFieldSet(this, _Sheet_held, true, "f");
            const ends = ["pointerup", "pointercancel"];
            const up = () => {
                for (const type of ends)
                    removeEventListener(type, up, true);
                // After the click that comes of it.
                setTimeout(() => {
                    __classPrivateFieldSet(this, _Sheet_held, false, "f");
                    if (__classPrivateFieldGet(this, _Sheet_late, "f"))
                        this.draw();
                });
            };
            for (const type of ends)
                addEventListener(type, up, true);
        });
        dialog.addEventListener("keydown", (e) => {
            // The page under it hears none of what is typed here.
            e.stopPropagation();
            const way = { ArrowRight: [1, 0], ArrowLeft: [-1, 0], ArrowDown: [0, 1], ArrowUp: [0, -1] }[e.key];
            if (!way || way[0] && e.target.tagName === "INPUT")
                return; // along a slider or a field is the browser's
            e.preventDefault();
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, ...way);
        });
        root.append(dialog);
    }
    get open() { return __classPrivateFieldGet(this, _Sheet_dialog, "f").open; }
    show() {
        if (this.open)
            return this.draw();
        __classPrivateFieldSet(this, _Sheet_page, null, "f");
        __classPrivateFieldGet(this, _Sheet_dialog, "f").showModal();
        this.draw();
        __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_poll).call(this);
    }
    close() { __classPrivateFieldGet(this, _Sheet_dialog, "f").close(); }
    back() {
        var _a, _b;
        var _c;
        if ((_c = (_b = (_a = __classPrivateFieldGet(this, _Sheet_o, "f")).back) === null || _b === void 0 ? void 0 : _b.call(_a)) !== null && _c !== void 0 ? _c : true)
            this.close();
        else
            this.draw();
    }
    draw() {
        var _a;
        __classPrivateFieldSet(this, _Sheet_late, __classPrivateFieldGet(this, _Sheet_held, "f"), "f");
        if (!this.open || __classPrivateFieldGet(this, _Sheet_held, "f"))
            return;
        const { page, nodes, first = ".go" } = __classPrivateFieldGet(this, _Sheet_o, "f").draw();
        const turned = page !== __classPrivateFieldGet(this, _Sheet_page, "f");
        __classPrivateFieldSet(this, _Sheet_page, page, "f");
        if (!redraw(__classPrivateFieldGet(this, _Sheet_root, "f"), __classPrivateFieldGet(this, _Sheet_dialog, "f"), nodes) || turned)
            (_a = __classPrivateFieldGet(this, _Sheet_dialog, "f").querySelector(first)) === null || _a === void 0 ? void 0 : _a.focus({ preventScroll: true });
    }
}
_Sheet_dialog = new WeakMap(), _Sheet_root = new WeakMap(), _Sheet_o = new WeakMap(), _Sheet_pads = new WeakMap(), _Sheet_polling = new WeakMap(), _Sheet_page = new WeakMap(), _Sheet_held = new WeakMap(), _Sheet_late = new WeakMap(), _Sheet_pressed = new WeakMap(), _Sheet_instances = new WeakSet(), _Sheet_move = function _Sheet_move(dx, dy) {
    var _a;
    const all = [...__classPrivateFieldGet(this, _Sheet_dialog, "f").querySelectorAll("button,input")];
    const from = __classPrivateFieldGet(this, _Sheet_root, "f").activeElement;
    if (!from || !all.includes(from))
        return (_a = all[0]) === null || _a === void 0 ? void 0 : _a.focus();
    // A gamepad's: with the keys the browser does it.
    if (dx && from.type === "range") {
        from.valueAsNumber += dx * 5;
        for (const type of ["input", "change"])
            from.dispatchEvent(new Event(type));
        return;
    }
    const at = from.getBoundingClientRect();
    let best = null, least = Infinity;
    for (const one of all) {
        const r = one.getBoundingClientRect();
        const ahead = dx > 0 ? r.left - at.right : dx ? at.left - r.right : dy > 0 ? r.top - at.bottom : at.top - r.bottom;
        // How far it is to the side: less than nothing where the two overlap.
        const aside = dx ? Math.max(r.top - at.bottom, at.top - r.bottom) : Math.max(r.left - at.right, at.left - r.right);
        const off = dx ? r.top + r.bottom - at.top - at.bottom : r.left + r.right - at.left - at.right;
        const cost = ahead + 3 * Math.max(0, aside) + Math.abs(off) / 100;
        if (one !== from && ahead > -4 && (dy || aside < -4) && cost < least)
            [best, least] = [one, cost];
    }
    best === null || best === void 0 ? void 0 : best.focus();
}, _Sheet_poll = function _Sheet_poll() {
    var _a, _b, _c, _d;
    var _e;
    if (!this.open)
        return;
    for (const pad of (_e = (_a = navigator.getGamepads) === null || _a === void 0 ? void 0 : _a.call(navigator)) !== null && _e !== void 0 ? _e : []) {
        if (!pad)
            continue;
        const pressed = (i) => { var _a; var _b; return (_b = (_a = pad.buttons[i]) === null || _a === void 0 ? void 0 : _a.pressed) !== null && _b !== void 0 ? _b : false; };
        const any = pad.buttons.some((b) => b.pressed), before = __classPrivateFieldGet(this, _Sheet_pads, "f").get(pad.index);
        __classPrivateFieldGet(this, _Sheet_pads, "f").set(pad.index, any);
        if (!any || before !== false)
            continue; // held since before the sheet opened, or since the last look
        if ((_c = (_b = __classPrivateFieldGet(this, _Sheet_o, "f")).pad) === null || _c === void 0 ? void 0 : _c.call(_b, pad.index))
            continue;
        if (pressed(12))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, 0, -1);
        else if (pressed(13))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, 0, 1);
        else if (pressed(14))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, -1, 0);
        else if (pressed(15))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, 1, 0);
        else if (pressed(1))
            this.back();
        else if (pressed(0))
            (_d = __classPrivateFieldGet(this, _Sheet_root, "f").activeElement) === null || _d === void 0 ? void 0 : _d.click();
    }
    __classPrivateFieldSet(this, _Sheet_polling, requestAnimationFrame(() => __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_poll).call(this)), "f");
};
/** The top of a sheet's page: what it is, and the way out of it. */
export const head = (title, close, out, extra) => el("div", { class: "head" }, el("h2", {}, title), extra && el("span", { class: "dim" }, extra), el("button", { class: "x", type: "button", "data-k": "close", "aria-label": close, click: out }, drawing(CLOSE)));
export const lay = (e, r) => void Object.assign(e.style, { left: r.x + "%", top: r.y + "%", width: r.w + "%", height: r.h + "%" });
const button = (a, kind = "wide") => el("button", Object.assign({ class: kind, type: "button", "data-k": a.id, click: a.act }, (a.pressed === undefined ? {} : { "aria-pressed": String(a.pressed) })), drawing(a.d), a.name);
/** A pane's picture, or its mark. */
export function face({ name, picture, mark, color }) {
    const letter = el("span", Object.assign({ class: "n" }, (color ? { style: paint(color) } : {})), [...(mark !== null && mark !== void 0 ? mark : name.trim())].slice(0, mark ? 2 : 1).join("").toUpperCase() || "?");
    if (!picture)
        return letter;
    const image = el("img", { class: "face", src: picture, alt: "", draggable: "false" });
    image.addEventListener("error", () => image.replaceWith(letter));
    return image;
}
/** A layout, drawn as it lays n panes out. */
const drawn = (layout, n) => drawing("M3 5h18v14H3z" + arrange(layout, n, []).lines.map((l) => `M${3 + l.x * 0.18} ${5 + l.y * 0.14}${l.dir === "v" ? "v" + l.len * 0.14 : "h" + l.len * 0.18}`).join(""));
/** The split drawn small, in which its panes are moved about; the ways to lay them out; and what can be done with the pane
 *  that is chosen, one press each, for whoever can't drag. */
class Picture {
    constructor(o) {
        _Picture_o.set(this, void 0);
        _Picture_chosen.set(this, "");
        /** The next pane that is pressed changes places with the one that is chosen. */
        _Picture_moves.set(this, false);
        __classPrivateFieldSet(this, _Picture_o, o, "f");
    }
    choose(id) {
        __classPrivateFieldSet(this, _Picture_chosen, id, "f");
        __classPrivateFieldSet(this, _Picture_moves, false, "f");
    }
    draw({ panes, how, shape, room: [most, tall], least, layouts = offered(panes.length, how.layout), places = 0, one }) {
        var _a;
        const { words: w, swap, lay: choose, one: join, acts, again } = __classPrivateFieldGet(this, _Picture_o, "f"), n = panes.length, all = Math.max(n, places);
        const width = Math.round(Math.min(most, tall * shape)), height = Math.round(width / shape);
        const { rects } = arrange(how.layout, all, how.sizes, least), at = Math.max(0, panes.findIndex((p) => p.id === __classPrivateFieldGet(this, _Picture_chosen, "f"))), pane = panes[at];
        // In one picture there is nothing to move about.
        const many = n > 1 && !one, moves = __classPrivateFieldGet(this, _Picture_moves, "f") && n > 2 && many;
        const over = (x, y) => rects.slice(0, n).findIndex((r) => x >= r.x && x <= r.x + r.w && y >= r.y && y <= r.y + r.h);
        const press = (i) => {
            const from = at, { id } = panes[i];
            if (!moves || i === from)
                this.choose(id);
            else {
                __classPrivateFieldSet(this, _Picture_moves, false, "f");
                return swap(from, i);
            }
            again();
        };
        const tiles = panes.map((pane, i) => {
            const r = rects[i];
            let moved = false;
            const tile = el("button", Object.assign(Object.assign({ class: moves && i !== at ? "tile aim" : "tile", type: "button", "data-k": "pane-" + pane.id, title: many && w.drag, "aria-label": pane.name + (pane.about ? ", " + pane.about : ""), "aria-pressed": String(i === at) }, (pane.color ? { style: paint(pane.color) } : {})), { click: () => { if (!moved)
                    press(i); } }), face(pane), r.w * width > 6400 && r.h * height > 6000 && el("span", { class: "name", dir: "auto" }, el("span", {}, pane.name), pane.d ? drawing(pane.d) : null));
            lay(tile, r);
            tile.onpointerdown = (e) => {
                moved = false;
                if (!many || e.button !== 0)
                    return;
                const box = board.getBoundingClientRect();
                const to = (ev) => over((ev.clientX - box.left) * 100 / box.width, (ev.clientY - box.top) * 100 / box.height);
                tile.setPointerCapture(e.pointerId);
                tile.onpointermove = (ev) => {
                    const x = ev.clientX - e.clientX, y = ev.clientY - e.clientY;
                    if (!moved && Math.hypot(x, y) < 5)
                        return;
                    moved = true;
                    tile.classList.add("held");
                    tile.style.transform = `translate(${x}px,${y}px)`;
                    tiles.forEach((one, j) => one.classList.toggle("over", j !== i && j === to(ev)));
                };
                tile.onpointerup = tile.onpointercancel = tile.onlostpointercapture = (ev) => {
                    tile.onpointermove = tile.onpointerup = tile.onpointercancel = tile.onlostpointercapture = null;
                    tile.classList.remove("held");
                    tile.style.transform = "";
                    for (const one of tiles)
                        one.classList.remove("over");
                    const other = ev.type === "pointerup" && moved ? to(ev) : -1;
                    if (other >= 0 && other !== i)
                        swap(i, other);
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
        const way = (to, is, art, does) => el("button", { type: "button", "data-k": "place-" + to, title: w[to], "aria-label": w[to], "aria-pressed": String(is), click: does }, art);
        const can = pane ? [
            ...(many ? [Object.assign(Object.assign({ id: "swap", name: w.swap, d: SWAP }, (n > 2 ? { pressed: moves } : {})), { act: () => {
                        if (n === 2)
                            return swap(0, 1);
                        __classPrivateFieldSet(this, _Picture_chosen, pane.id, "f");
                        __classPrivateFieldSet(this, _Picture_moves, !moves, "f");
                        again();
                    } })] : []),
            ...(_a = acts === null || acts === void 0 ? void 0 : acts(pane)) !== null && _a !== void 0 ? _a : [],
        ] : [];
        return { board, tiles, rest: [
                ...(n > 1 && layouts.length + (join ? 1 : 0) > 1 ? [el("div", { class: "seg places", role: "group", "aria-label": w.place }, join && way("one", !!one, drawn("cols", 1), join), ...layouts.map((l) => way(l, !one && l === how.layout, drawn(l, n), () => choose(l))))] : []),
                ...(pane && can.length > (n > 1 ? 0 : 1) ? [el("div", { class: "acts", role: "group", "aria-label": pane.name }, n > 1 && el("p", { class: "dim", role: "status" }, moves ? named(w.swapWith, pane.name) : pane.name), el("div", {}, ...can.map((a) => button(a, "act"))))] : can.map((a) => button(a))),
            ] };
    }
}
_Picture_o = new WeakMap(), _Picture_chosen = new WeakMap(), _Picture_moves = new WeakMap();
/** Splits an area between the panes it is shown. */
export class Split {
    constructor(o) {
        var _a;
        _Split_instances.add(this);
        _Split_o.set(this, void 0);
        _Split_w.set(this, void 0);
        _Split_host.set(this, document.createElement("webapps-split"));
        _Split_root.set(this, __classPrivateFieldGet(this, _Split_host, "f").attachShadow({ mode: "open" }));
        _Split_shield.set(this, el("div", { class: "shield", hidden: true }));
        _Split_handle.set(this, void 0);
        _Split_sheet.set(this, void 0);
        /** The page hears that it has another size before the area does: what is in frames then gets its own in the same picture. */
        _Split_resized.set(this, () => { if (__classPrivateFieldGet(this, _Split_instances, "m", _Split_area).call(this).join() !== __classPrivateFieldGet(this, _Split_size, "f"))
            __classPrivateFieldGet(this, _Split_instances, "m", _Split_place).call(this); });
        _Split_sizes.set(this, new ResizeObserver(__classPrivateFieldGet(this, _Split_resized, "f")));
        /** The area's, as the panes were last laid out in it. */
        _Split_size.set(this, "");
        _Split_turned.set(this, new Set());
        _Split_panes.set(this, []);
        /** How whoever shows them says they lie, or null when that is this device's own to remember. */
        _Split_given.set(this, null);
        /** Side by side was chosen in the narrow area itself. */
        _Split_across.set(this, false);
        _Split_kept.set(this, void 0);
        _Split_lines.set(this, []);
        _Split_bars.set(this, []);
        _Split_on.set(this, []);
        _Split_dragged.set(this, false);
        /** Lets go of the line that is being dragged: where it is now, unless its panes went. */
        _Split_drop.set(this, null);
        _Split_picture.set(this, void 0);
        _Split_adding.set(this, false);
        _Split_tiles.set(this, []);
        _Split_ranges.set(this, new Map());
        __classPrivateFieldSet(this, _Split_o, o, "f");
        __classPrivateFieldSet(this, _Split_w, Object.assign(Object.assign({}, WORDS[language()]), o.words), "f");
        __classPrivateFieldSet(this, _Split_kept, __classPrivateFieldGet(this, _Split_instances, "m", _Split_recall).call(this), "f");
        __classPrivateFieldSet(this, _Split_picture, new Picture(Object.assign(Object.assign({ words: __classPrivateFieldGet(this, _Split_w, "f"), again: () => __classPrivateFieldGet(this, _Split_instances, "m", _Split_redraw).call(this), swap: (a, b) => {
                const panes = [...__classPrivateFieldGet(this, _Split_panes, "f")];
                __classPrivateFieldGet(this, _Split_picture, "f").choose(panes[a].id);
                [panes[a], panes[b]] = [panes[b], panes[a]];
                __classPrivateFieldSet(this, _Split_panes, panes, "f");
                const ids = panes.map((p) => p.id);
                __classPrivateFieldGet(this, _Split_kept, "f").order = [...ids, ...__classPrivateFieldGet(this, _Split_kept, "f").order.filter((id) => !ids.includes(id))].slice(0, 64);
                __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, {});
            }, lay: (layout) => this.lay(layout) }, (o.one && { one: () => { this.one = true; } })), { acts: (pane) => {
                var _a;
                var _b;
                return [
                    ...(o.turn && __classPrivateFieldGet(this, _Split_panes, "f").length > 1 && !this.one ? [{ id: "turn", name: __classPrivateFieldGet(this, _Split_w, "f").turn, d: TURN, pressed: __classPrivateFieldGet(this, _Split_turned, "f").has(pane.id), act: () => {
                                if (!__classPrivateFieldGet(this, _Split_turned, "f").delete(pane.id))
                                    __classPrivateFieldGet(this, _Split_turned, "f").add(pane.id);
                                __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, {});
                            } }] : []),
                    // What it did may be to be seen in the menu.
                    ...((_b = (_a = o.acts) === null || _a === void 0 ? void 0 : _a.call(o, pane)) !== null && _b !== void 0 ? _b : []).map((a) => (Object.assign(Object.assign({}, a), { act: () => { a.act(); __classPrivateFieldGet(this, _Split_instances, "m", _Split_redraw).call(this); } }))),
                ];
            } })), "f");
        if (!o.area)
            __classPrivateFieldGet(this, _Split_host, "f").setAttribute("whole", "");
        const { title } = __classPrivateFieldGet(this, _Split_w, "f");
        __classPrivateFieldSet(this, _Split_handle, el("button", { class: "handle over", type: "button", title, "aria-label": title, "aria-haspopup": "dialog", hidden: true,
            click: () => { if (!__classPrivateFieldGet(this, _Split_dragged, "f"))
                this.open(__classPrivateFieldGet(this, _Split_handle, "f")); } }, drawing(DOTS)), "f");
        __classPrivateFieldGet(this, _Split_handle, "f").onpointerdown = (e) => { var _a; var _b; return __classPrivateFieldGet(this, _Split_instances, "m", _Split_drag).call(this, __classPrivateFieldGet(this, _Split_handle, "f"), e, (_b = (_a = handleAt(__classPrivateFieldGet(this, _Split_lines, "f"))) === null || _a === void 0 ? void 0 : _a.on) !== null && _b !== void 0 ? _b : []); };
        __classPrivateFieldGet(this, _Split_root, "f").append(el("style", {}, STYLE + OWN), __classPrivateFieldGet(this, _Split_shield, "f"), __classPrivateFieldGet(this, _Split_handle, "f"));
        __classPrivateFieldSet(this, _Split_sheet, new Sheet(__classPrivateFieldGet(this, _Split_root, "f"), {
            label: title,
            draw: () => __classPrivateFieldGet(this, _Split_instances, "m", _Split_menu).call(this),
            back: () => !__classPrivateFieldGet(this, _Split_adding, "f") || (__classPrivateFieldSet(this, _Split_adding, false, "f")),
            closed: () => {
                var _a;
                __classPrivateFieldSet(this, _Split_adding, false, "f");
                (_a = o.over) === null || _a === void 0 ? void 0 : _a.call(o, false);
            },
        }), "f");
        ((_a = o.area) !== null && _a !== void 0 ? _a : document.documentElement).append(__classPrivateFieldGet(this, _Split_host, "f"));
        __classPrivateFieldGet(this, _Split_sizes, "f").observe(__classPrivateFieldGet(this, _Split_host, "f"));
        addEventListener("resize", __classPrivateFieldGet(this, _Split_resized, "f"));
    }
    /** Shows these panes. With `how` they lie as it says; without, as the person last had that many of them here, or else as
     *  suits the area. */
    show(panes, how = null) {
        var _a, _b;
        var _c;
        const came = panes.find(({ id }) => !__classPrivateFieldGet(this, _Split_panes, "f").some((p) => p.id === id)), others = !!came || panes.length !== __classPrivateFieldGet(this, _Split_panes, "f").length;
        if (others)
            (_a = __classPrivateFieldGet(this, _Split_drop, "f")) === null || _a === void 0 ? void 0 : _a.call(this, false);
        if (panes.every(({ id }) => !__classPrivateFieldGet(this, _Split_panes, "f").some((p) => p.id === id)) || panes.length !== __classPrivateFieldGet(this, _Split_panes, "f").length)
            __classPrivateFieldSet(this, _Split_across, false, "f");
        for (const id of __classPrivateFieldGet(this, _Split_turned, "f"))
            if (!panes.some((p) => p.id === id))
                __classPrivateFieldGet(this, _Split_turned, "f").delete(id);
        const at = ({ id }) => (__classPrivateFieldGet(this, _Split_kept, "f").order.indexOf(id) + 1 || __classPrivateFieldGet(this, _Split_kept, "f").order.length + 1);
        __classPrivateFieldSet(this, _Split_panes, how ? [...panes] : [...panes].sort((a, b) => at(a) - at(b)), "f");
        __classPrivateFieldSet(this, _Split_given, how && { layout: how.layout, sizes: sizesFor(how.layout, panes.length, how.sizes) }, "f");
        __classPrivateFieldGet(this, _Split_instances, "m", _Split_place).call(this);
        if (others)
            __classPrivateFieldSet(this, _Split_on, (_c = (_b = handleAt(__classPrivateFieldGet(this, _Split_lines, "f"))) === null || _b === void 0 ? void 0 : _b.on) !== null && _c !== void 0 ? _c : [], "f");
        if (came && __classPrivateFieldGet(this, _Split_sheet, "f").open)
            __classPrivateFieldGet(this, _Split_picture, "f").choose(came.id);
        if (panes.length)
            __classPrivateFieldGet(this, _Split_sheet, "f").draw();
        else
            this.close();
    }
    /** Lays them out that way, as the menu does: for a page that has buttons of its own for it. */
    lay(layout) {
        __classPrivateFieldSet(this, _Split_across, layout === "cols", "f");
        __classPrivateFieldGet(this, _Split_kept, "f").one = false;
        __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, { layout, sizes: sizesFor(layout, __classPrivateFieldGet(this, _Split_panes, "f").length, __classPrivateFieldGet(this, _Split_instances, "m", _Split_how).call(this).sizes) });
    }
    /** How the panes lie, for show or an address. */
    get now() {
        var _a;
        const { layout, sizes } = (_a = __classPrivateFieldGet(this, _Split_given, "f")) !== null && _a !== void 0 ? _a : __classPrivateFieldGet(this, _Split_instances, "m", _Split_how).call(this);
        return Object.assign({ layout, sizes: sizesFor(layout, __classPrivateFieldGet(this, _Split_panes, "f").length, sizes), panes: __classPrivateFieldGet(this, _Split_panes, "f").map((p) => p.id) }, (this.one && { one: true }));
    }
    /** Whether the panes are all in one picture, for a page that can draw it: each has the whole area. Set, it is as chosen in the menu. */
    get one() { return !!__classPrivateFieldGet(this, _Split_o, "f").one && __classPrivateFieldGet(this, _Split_kept, "f").one; }
    set one(on) {
        if (on === this.one)
            return;
        __classPrivateFieldGet(this, _Split_kept, "f").one = on;
        __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, {});
    }
    /** The width and height of what is split, in pixels: 0 while it is hidden. */
    get size() { return __classPrivateFieldGet(this, _Split_instances, "m", _Split_area).call(this); }
    /** Whether its handle is shown. The lines move without it. */
    get handle() { return !__classPrivateFieldGet(this, _Split_handle, "f").classList.contains("off"); }
    set handle(shown) { __classPrivateFieldGet(this, _Split_handle, "f").classList.toggle("off", !shown); }
    /** Where the middle of its handle is, in pixels of the area, for what the page has round it: null without one. */
    get grip() {
        const at = this.handle ? handleAt(__classPrivateFieldGet(this, _Split_lines, "f")) : null, [width, height] = __classPrivateFieldGet(this, _Split_instances, "m", _Split_area).call(this);
        return at && [at.x * width / 100, at.y * height / 100];
    }
    /** Opens the menu. Closed, it gives the keyboard back to `by`, if that has it. */
    open(by) {
        var _a;
        var _b;
        __classPrivateFieldSet(this, _Split_on, (_b = (_a = handleAt(__classPrivateFieldGet(this, _Split_lines, "f"))) === null || _a === void 0 ? void 0 : _a.on) !== null && _b !== void 0 ? _b : [], "f");
        __classPrivateFieldGet(this, _Split_instances, "m", _Split_ask).call(this, by);
    }
    close() { if (__classPrivateFieldGet(this, _Split_sheet, "f").open)
        __classPrivateFieldGet(this, _Split_sheet, "f").close(); }
    /** Takes it out of the page. Its panes' elements are the page's own, and stay. */
    end() {
        var _a;
        this.close();
        (_a = __classPrivateFieldGet(this, _Split_drop, "f")) === null || _a === void 0 ? void 0 : _a.call(this, false);
        __classPrivateFieldGet(this, _Split_sizes, "f").disconnect();
        removeEventListener("resize", __classPrivateFieldGet(this, _Split_resized, "f"));
        __classPrivateFieldGet(this, _Split_host, "f").remove();
    }
    /** Its picture, what goes with it, and its lines' places, for a sheet of the page's own (`menu`). */
    controls(room) {
        const size = __classPrivateFieldGet(this, _Split_instances, "m", _Split_area).call(this), [width, height] = size, how = __classPrivateFieldGet(this, _Split_instances, "m", _Split_how).call(this), n = __classPrivateFieldGet(this, _Split_panes, "f").length, { least = 0 } = __classPrivateFieldGet(this, _Split_o, "f");
        const all = offered(n, how.layout), roomy = all.filter((l) => fits(l, n, size, least));
        const layouts = roomy.length ? all.filter((l) => l === how.layout || roomy.includes(l)) : all;
        const { board, tiles, rest } = __classPrivateFieldGet(this, _Split_picture, "f").draw({ panes: __classPrivateFieldGet(this, _Split_panes, "f"), how, layouts, least: leastShare(size, least), one: this.one, shape: clamp(width / height || 1.6, 0.4, 3), room });
        __classPrivateFieldSet(this, _Split_tiles, tiles, "f");
        __classPrivateFieldGet(this, _Split_ranges, "f").clear();
        return { board, rest, sizes: __classPrivateFieldGet(this, _Split_on, "f").filter((i) => __classPrivateFieldGet(this, _Split_lines, "f")[i]).map((i) => __classPrivateFieldGet(this, _Split_instances, "m", _Split_range).call(this, i)) };
    }
}
_Split_o = new WeakMap(), _Split_w = new WeakMap(), _Split_host = new WeakMap(), _Split_root = new WeakMap(), _Split_shield = new WeakMap(), _Split_handle = new WeakMap(), _Split_sheet = new WeakMap(), _Split_resized = new WeakMap(), _Split_sizes = new WeakMap(), _Split_size = new WeakMap(), _Split_turned = new WeakMap(), _Split_panes = new WeakMap(), _Split_given = new WeakMap(), _Split_across = new WeakMap(), _Split_kept = new WeakMap(), _Split_lines = new WeakMap(), _Split_bars = new WeakMap(), _Split_on = new WeakMap(), _Split_dragged = new WeakMap(), _Split_drop = new WeakMap(), _Split_picture = new WeakMap(), _Split_adding = new WeakMap(), _Split_tiles = new WeakMap(), _Split_ranges = new WeakMap(), _Split_instances = new WeakSet(), _Split_area = function _Split_area() { return [__classPrivateFieldGet(this, _Split_host, "f").clientWidth, __classPrivateFieldGet(this, _Split_host, "f").clientHeight]; }, _Split_key = function _Split_key() {
    const [width, height] = __classPrivateFieldGet(this, _Split_instances, "m", _Split_area).call(this);
    return __classPrivateFieldGet(this, _Split_panes, "f").length + (width < height ? "u" : height < LOW ? "l" : "w");
}, _Split_how = function _Split_how() {
    var _a, _b, _c;
    const [width, height] = __classPrivateFieldGet(this, _Split_instances, "m", _Split_area).call(this), n = __classPrivateFieldGet(this, _Split_panes, "f").length;
    if (!__classPrivateFieldGet(this, _Split_given, "f"))
        return (_a = __classPrivateFieldGet(this, _Split_kept, "f").how[__classPrivateFieldGet(this, _Split_instances, "m", _Split_key).call(this)]) !== null && _a !== void 0 ? _a : { layout: ((_b = __classPrivateFieldGet(this, _Split_o, "f").suits) !== null && _b !== void 0 ? _b : suited)(n, width / height), sizes: [] };
    return __classPrivateFieldGet(this, _Split_given, "f").layout === "cols" && !__classPrivateFieldGet(this, _Split_across, "f") && width <= ((_c = __classPrivateFieldGet(this, _Split_o, "f").narrow) !== null && _c !== void 0 ? _c : 0) ? Object.assign(Object.assign({}, __classPrivateFieldGet(this, _Split_given, "f")), { layout: "rows" }) : __classPrivateFieldGet(this, _Split_given, "f");
}, _Split_set = function _Split_set(how, whole = true) {
    var _a, _b, _c;
    var _d;
    if (__classPrivateFieldGet(this, _Split_given, "f"))
        __classPrivateFieldSet(this, _Split_given, Object.assign(Object.assign({}, __classPrivateFieldGet(this, _Split_given, "f")), how), "f");
    else if (how.sizes)
        __classPrivateFieldGet(this, _Split_kept, "f").how[__classPrivateFieldGet(this, _Split_instances, "m", _Split_key).call(this)] = Object.assign(Object.assign({}, __classPrivateFieldGet(this, _Split_instances, "m", _Split_how).call(this)), how);
    __classPrivateFieldGet(this, _Split_instances, "m", _Split_place).call(this);
    if (how.layout)
        __classPrivateFieldSet(this, _Split_on, (_d = (_a = handleAt(__classPrivateFieldGet(this, _Split_lines, "f"))) === null || _a === void 0 ? void 0 : _a.on) !== null && _d !== void 0 ? _d : [], "f");
    if (!whole)
        return;
    __classPrivateFieldGet(this, _Split_instances, "m", _Split_save).call(this);
    (_c = (_b = __classPrivateFieldGet(this, _Split_o, "f")).changed) === null || _c === void 0 ? void 0 : _c.call(_b, this.now);
    __classPrivateFieldGet(this, _Split_instances, "m", _Split_redraw).call(this);
}, _Split_redraw = function _Split_redraw() {
    if (__classPrivateFieldGet(this, _Split_o, "f").menu)
        __classPrivateFieldGet(this, _Split_o, "f").menu.draw();
    else
        __classPrivateFieldGet(this, _Split_sheet, "f").draw();
}, _Split_recall = function _Split_recall() {
    var _a, _b;
    const fresh = { order: [], how: {}, one: true };
    if (__classPrivateFieldGet(this, _Split_o, "f").keep === undefined)
        return fresh;
    try {
        const got = JSON.parse((_a = localStorage.getItem(__classPrivateFieldGet(this, _Split_instances, "m", _Split_store).call(this))) !== null && _a !== void 0 ? _a : "{}");
        if (Array.isArray(got.order))
            fresh.order = got.order.filter((id) => typeof id === "string");
        fresh.one = got.one !== false;
        for (const [key, how] of Object.entries((_b = got.how) !== null && _b !== void 0 ? _b : {}))
            if (isLayout(how.layout) && Array.isArray(how.sizes) && how.sizes.every((s) => typeof s === "number"))
                fresh.how[key] = how;
    }
    catch (_c) { /* No storage, or something else's: as suits the area. */ }
    return fresh;
}, _Split_save = function _Split_save() {
    if (__classPrivateFieldGet(this, _Split_o, "f").keep === undefined || __classPrivateFieldGet(this, _Split_given, "f"))
        return;
    try {
        localStorage.setItem(__classPrivateFieldGet(this, _Split_instances, "m", _Split_store).call(this), JSON.stringify(__classPrivateFieldGet(this, _Split_kept, "f")));
    }
    catch (_a) { /* It lasts as long as the page. */ }
}, _Split_store = function _Split_store() { return "webapps.split:" + location.pathname + ":" + __classPrivateFieldGet(this, _Split_o, "f").keep; }, _Split_place = function _Split_place() {
    var _a, _b;
    var _c;
    const size = __classPrivateFieldGet(this, _Split_instances, "m", _Split_area).call(this), [width, height] = size, { layout, sizes } = __classPrivateFieldGet(this, _Split_instances, "m", _Split_how).call(this), n = __classPrivateFieldGet(this, _Split_panes, "f").length;
    const got = arrange(layout, n, sizes, leastShare(size, (_c = __classPrivateFieldGet(this, _Split_o, "f").least) !== null && _c !== void 0 ? _c : 0)), one = this.one && n > 1, [whole] = arrange("cols", 1, []).rects;
    __classPrivateFieldSet(this, _Split_size, size.join(), "f");
    __classPrivateFieldSet(this, _Split_lines, n && !one ? got.lines : [], "f");
    const px = (percent, of) => Math.round(percent * of / 100);
    const laid = __classPrivateFieldGet(this, _Split_panes, "f").map(({ id, element }, i) => {
        const r = one ? whole : got.rects[i], turned = !one && __classPrivateFieldGet(this, _Split_turned, "f").has(id), x = px(r.x, width), y = px(r.y, height);
        if (element) {
            lay(element, r);
            element.style.position = "absolute";
            element.style.transform = turned ? "rotate(180deg)" : "";
        }
        const tile = __classPrivateFieldGet(this, _Split_tiles, "f")[i];
        if (tile)
            lay(tile, got.rects[i]);
        return { id, x, y, width: px(r.x + r.w, width) - x, height: px(r.y + r.h, height) - y, turned };
    });
    __classPrivateFieldGet(this, _Split_lines, "f").forEach((l, i) => __classPrivateFieldGet(this, _Split_instances, "m", _Split_bar).call(this, l, i));
    for (const bar of __classPrivateFieldGet(this, _Split_bars, "f").splice(__classPrivateFieldGet(this, _Split_lines, "f").length))
        bar.remove();
    const at = handleAt(__classPrivateFieldGet(this, _Split_lines, "f"));
    __classPrivateFieldGet(this, _Split_handle, "f").hidden = !at;
    if (at)
        Object.assign(__classPrivateFieldGet(this, _Split_handle, "f").style, { left: at.x + "%", top: at.y + "%" });
    for (const show of __classPrivateFieldGet(this, _Split_ranges, "f").values())
        show();
    if (n && width && height)
        (_b = (_a = __classPrivateFieldGet(this, _Split_o, "f")).draw) === null || _b === void 0 ? void 0 : _b.call(_a, laid);
}, _Split_told = function _Split_told(l) {
    var _a;
    var _b;
    const short = (n) => String(Math.round(n * 10) / 10);
    return { name: named(l.dir === "v" ? __classPrivateFieldGet(this, _Split_w, "f").width : __classPrivateFieldGet(this, _Split_w, "f").height, (_b = (_a = __classPrivateFieldGet(this, _Split_panes, "f")[l.pane]) === null || _a === void 0 ? void 0 : _a.name) !== null && _b !== void 0 ? _b : ""), value: short(l.size), min: short(l.min), max: short(l.max) };
}, _Split_bar = function _Split_bar(l, i) {
    let bar = __classPrivateFieldGet(this, _Split_bars, "f")[i];
    if (!bar) {
        const made = bar = __classPrivateFieldGet(this, _Split_bars, "f")[i] = el("div", { role: "separator", tabindex: "0", title: __classPrivateFieldGet(this, _Split_w, "f").line, "aria-haspopup": "dialog",
            click: () => { if (!__classPrivateFieldGet(this, _Split_dragged, "f"))
                __classPrivateFieldGet(this, _Split_instances, "m", _Split_openAt).call(this, i, made); } });
        made.onpointerdown = (e) => __classPrivateFieldGet(this, _Split_instances, "m", _Split_drag).call(this, made, e, [i]);
        made.onkeydown = (e) => __classPrivateFieldGet(this, _Split_instances, "m", _Split_pressed).call(this, e, i, made);
        __classPrivateFieldGet(this, _Split_handle, "f").before(made);
    }
    bar.className = "line " + l.dir;
    Object.assign(bar.style, { left: l.x + "%", top: l.y + "%", width: l.dir === "h" ? l.len + "%" : "", height: l.dir === "v" ? l.len + "%" : "" });
    const { name, value, min, max } = __classPrivateFieldGet(this, _Split_instances, "m", _Split_told).call(this, l);
    for (const [key, text] of Object.entries({ label: name, orientation: l.dir === "v" ? "vertical" : "horizontal", valuemin: min, valuemax: max, valuenow: value, valuetext: value + "%" }))
        bar.setAttribute("aria-" + key, text);
}, _Split_drag = function _Split_drag(grip, e, on) {
    var _a;
    if (e.button !== 0)
        return; // another finger may be on a pane meanwhile
    e.preventDefault();
    (_a = __classPrivateFieldGet(this, _Split_drop, "f")) === null || _a === void 0 ? void 0 : _a.call(this, true);
    __classPrivateFieldSet(this, _Split_dragged, false, "f");
    grip.setPointerCapture(e.pointerId);
    const box = __classPrivateFieldGet(this, _Split_host, "f").getBoundingClientRect();
    const move = (ev) => {
        var _a;
        if (ev.pointerId !== e.pointerId || !__classPrivateFieldGet(this, _Split_dragged, "f") && Math.hypot(ev.clientX - e.clientX, ev.clientY - e.clientY) < 5)
            return;
        if (!__classPrivateFieldGet(this, _Split_dragged, "f")) {
            // Over the panes, whose own pages would otherwise take the pointer.
            __classPrivateFieldSet(this, _Split_dragged, true, "f");
            __classPrivateFieldGet(this, _Split_shield, "f").hidden = false;
            __classPrivateFieldGet(this, _Split_shield, "f").style.cursor = on.length > 1 ? "move" : ((_a = __classPrivateFieldGet(this, _Split_lines, "f")[on[0]]) === null || _a === void 0 ? void 0 : _a.dir) === "v" ? "col-resize" : "row-resize";
        }
        for (const i of on) {
            const l = __classPrivateFieldGet(this, _Split_lines, "f")[i];
            if (l)
                __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, { sizes: l.move(l.dir === "v" ? (ev.clientX - box.left) * 100 / box.width : (ev.clientY - box.top) * 100 / box.height) }, false);
        }
    };
    const up = (ev) => {
        var _a;
        if (ev.pointerId === e.pointerId)
            (_a = __classPrivateFieldGet(this, _Split_drop, "f")) === null || _a === void 0 ? void 0 : _a.call(this, true);
    };
    const ends = ["pointerup", "pointercancel", "lostpointercapture"];
    __classPrivateFieldSet(this, _Split_drop, (keep) => {
        __classPrivateFieldSet(this, _Split_drop, null, "f");
        __classPrivateFieldGet(this, _Split_shield, "f").hidden = true;
        grip.removeEventListener("pointermove", move);
        for (const type of ends)
            grip.removeEventListener(type, up);
        if (grip.hasPointerCapture(e.pointerId))
            grip.releasePointerCapture(e.pointerId);
        if (keep && __classPrivateFieldGet(this, _Split_dragged, "f"))
            __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, {});
        setTimeout(() => { __classPrivateFieldSet(this, _Split_dragged, false, "f"); }); // after the click that comes of it
    }, "f");
    grip.addEventListener("pointermove", move);
    for (const type of ends)
        grip.addEventListener(type, up);
}, _Split_pressed = function _Split_pressed(e, i, bar) {
    const l = __classPrivateFieldGet(this, _Split_lines, "f")[i];
    if (!l || e.metaKey || e.altKey || e.ctrlKey)
        return;
    const at = l.dir === "v" ? l.x : l.y, step = e.shiftKey ? 10 : 2;
    let sizes;
    if (e.key === (l.dir === "v" ? "ArrowLeft" : "ArrowUp"))
        sizes = l.move(at - step);
    else if (e.key === (l.dir === "v" ? "ArrowRight" : "ArrowDown"))
        sizes = l.move(at + step);
    else if (e.key === "Home")
        sizes = l.resize(l.min);
    else if (e.key === "End")
        sizes = l.resize(l.max);
    else if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        return __classPrivateFieldGet(this, _Split_instances, "m", _Split_openAt).call(this, i, bar);
    }
    else
        return;
    e.preventDefault();
    __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, { sizes });
}, _Split_openAt = function _Split_openAt(i, by) {
    __classPrivateFieldSet(this, _Split_on, [i], "f");
    __classPrivateFieldGet(this, _Split_instances, "m", _Split_ask).call(this, by);
}, _Split_ask = function _Split_ask(by) {
    var _a, _b;
    if (__classPrivateFieldGet(this, _Split_sheet, "f").open)
        return;
    // A press that a drag may follow gives no focus, which a dialog gives back as it closes.
    by === null || by === void 0 ? void 0 : by.focus({ preventScroll: true });
    if (__classPrivateFieldGet(this, _Split_o, "f").menu)
        return __classPrivateFieldGet(this, _Split_o, "f").menu.open();
    __classPrivateFieldGet(this, _Split_sheet, "f").show();
    (_b = (_a = __classPrivateFieldGet(this, _Split_o, "f")).over) === null || _b === void 0 ? void 0 : _b.call(_a, true);
}, _Split_range = function _Split_range(i) {
    const range = el("input", { type: "range", step: "any", "data-k": "size-" + i }), text = el("span");
    const show = () => {
        const l = __classPrivateFieldGet(this, _Split_lines, "f")[i];
        if (!l)
            return;
        const { name, value, min, max } = __classPrivateFieldGet(this, _Split_instances, "m", _Split_told).call(this, l);
        range.min = min;
        range.max = max;
        range.value = value;
        range.setAttribute("aria-label", name);
        range.setAttribute("aria-valuetext", value + "%");
        text.textContent = name + " · " + value + "%";
    };
    range.oninput = () => {
        const l = __classPrivateFieldGet(this, _Split_lines, "f")[i];
        if (l && Number.isFinite(range.valueAsNumber))
            __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, { sizes: l.resize(range.valueAsNumber) }, false);
    };
    range.onchange = () => __classPrivateFieldGet(this, _Split_instances, "m", _Split_set).call(this, {});
    __classPrivateFieldGet(this, _Split_ranges, "f").set(i, show);
    show();
    return el("label", { class: "size" }, text, range);
}, _Split_menu = function _Split_menu() {
    const { add, more = [] } = __classPrivateFieldGet(this, _Split_o, "f"), w = __classPrivateFieldGet(this, _Split_w, "f"), n = __classPrivateFieldGet(this, _Split_panes, "f").length;
    const choices = add && n < MAX_PANES ? add.choices() : [];
    const pick = (id) => () => {
        __classPrivateFieldSet(this, _Split_adding, false, "f");
        add === null || add === void 0 ? void 0 : add.pick(id);
        __classPrivateFieldGet(this, _Split_sheet, "f").draw();
    };
    if (add && __classPrivateFieldGet(this, _Split_adding, "f") && choices.length)
        return { page: "add", first: ".opt", nodes: [head(add.name, w.close, () => __classPrivateFieldGet(this, _Split_sheet, "f").back()),
                el("div", { class: "body list" }, ...choices.map((p) => el("button", { class: "opt", type: "button", "data-k": "add-" + p.id, click: pick(p.id) }, face(p), p.name)))] };
    const [only] = choices, { board, rest, sizes } = this.controls(matchMedia(FLAT).matches ? [Math.min(280, innerWidth / 2 - 48), innerHeight * 0.5]
        : [Math.min(356, innerWidth - 36), Math.min(240, innerHeight * 0.34)]);
    return { page: "", nodes: [
            head(w.title, w.close, () => __classPrivateFieldGet(this, _Split_sheet, "f").close()),
            el("div", { class: "body pair" }, board, el("div", { class: "side" }, ...rest, add && only && button({ id: "add", name: add.name, d: ADD, act: choices.length > 1 ? () => {
                    __classPrivateFieldSet(this, _Split_adding, true, "f");
                    __classPrivateFieldGet(this, _Split_sheet, "f").draw();
                } : pick(only.id) })), ...sizes),
            el("div", { class: "foot" }, ...more.map((a) => button(Object.assign(Object.assign({}, a), { act: () => {
                    __classPrivateFieldGet(this, _Split_sheet, "f").close();
                    a.act();
                } }))), el("button", { class: "go", type: "button", "data-k": "done", click: () => __classPrivateFieldGet(this, _Split_sheet, "f").close() }, w.done)),
        ] };
};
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
export function openSplit(o = {}) { return new Split(o); }
/** The picture of a split by itself, for choosing how panes are to lie before they are opened. */
export function openPicture(o) {
    const element = document.createElement("webapps-split-picture"), root = element.attachShadow({ mode: "open" });
    const at = el("div", { class: "over alone" });
    root.append(el("style", {}, STYLE + ":host{display:block}.alone{display:flex;align-items:center;gap:16px}.side{flex:1;gap:8px}.board{margin:0}"), at);
    let last = null;
    const picture = new Picture(Object.assign(Object.assign({}, o), { words: Object.assign(Object.assign({}, WORDS[language()]), o.words), again: () => { if (last)
            show(last); } }));
    const show = (now) => {
        last = now;
        const { board, rest } = picture.draw(now);
        redraw(root, at, [board, el("div", { class: "side" }, ...rest)]);
    };
    return { element, show };
}
