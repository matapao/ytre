// What an app is, before it is opened: the app in use, as a film or in pictures, its name and its description. A mouse
// on its tile, and the keyboard, show it beside the tile. The tile's button, which a finger has too, shows it larger.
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
var _Show_instances, _Show_left, _Show_film, _Show_playing, _Show_turns, _Show_over, _Show_filmed, _Show_next, _Show_first, _Show_room, _Show_turn;
import { h, icon } from "./dom.js";
import { icons } from "./icons.js";
import { w } from "./words.js";
/** How long a mouse is on a tile first, so that one on its way past shows nothing. How long the card stays once it has
 *  left, so that the next tile's takes its place. How long each picture shows. */
const REST = 50, LINGER = 80, EACH = 3600;
const GAP = 10, EDGE = 12;
/** Of how many apps the first picture is fetched before anyone asks for it. */
const AHEAD = 12;
export const calm = matchMedia("(prefers-reduced-motion: reduce)");
export const sparing = () => !!navigator.connection?.saveData;
/** The first moment of a picture, which stands still. */
function still(img) {
    const canvas = h("canvas", { width: img.naturalWidth, height: img.naturalHeight });
    canvas.getContext("2d")?.drawImage(img, 0, 0);
    return canvas;
}
/** An app in use. The first of its pictures is there at once, and its film plays over it from its first moment. Without
 *  a film, or where the browser can't play it, the pictures take turns. */
export class Show {
    constructor(from, app) {
        _Show_instances.add(this);
        this.box = h("div", { class: "shots", "aria-hidden": "true" });
        _Show_left.set(this, void 0);
        _Show_film.set(this, void 0);
        _Show_playing.set(this, false);
        _Show_turns.set(this, 0);
        _Show_over.set(this, void 0);
        this.from = from;
        __classPrivateFieldSet(this, _Show_left, [...app.shots ?? []], "f");
        if (app.video)
            __classPrivateFieldSet(this, _Show_film, __classPrivateFieldGet(this, _Show_instances, "m", _Show_filmed).call(this, app.video), "f");
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_next).call(this);
    }
    /** Plays, or goes on from where it was: again and again, or once, and calls over then. */
    play(over) {
        __classPrivateFieldSet(this, _Show_playing, true, "f");
        __classPrivateFieldSet(this, _Show_over, over, "f");
        if (!__classPrivateFieldGet(this, _Show_film, "f"))
            return __classPrivateFieldGet(this, _Show_instances, "m", _Show_turn).call(this);
        __classPrivateFieldGet(this, _Show_film, "f").loop = !over;
        // Where the browser lets no film begin by itself, its picture stays.
        __classPrivateFieldGet(this, _Show_film, "f").play().catch(() => { if (over && __classPrivateFieldGet(this, _Show_playing, "f") && __classPrivateFieldGet(this, _Show_over, "f") === over)
            __classPrivateFieldGet(this, _Show_instances, "m", _Show_turn).call(this); });
    }
    pause() {
        __classPrivateFieldSet(this, _Show_playing, false, "f");
        clearInterval(__classPrivateFieldGet(this, _Show_turns, "f"));
        __classPrivateFieldSet(this, _Show_turns, 0, "f");
        __classPrivateFieldGet(this, _Show_film, "f")?.pause();
    }
    /** Back to the first moment, for the next time. */
    rest() {
        this.pause();
        for (const shot of this.box.children)
            shot.classList.remove("now");
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_first).call(this)?.classList.add("now");
        if (__classPrivateFieldGet(this, _Show_film, "f")?.currentTime)
            __classPrivateFieldGet(this, _Show_film, "f").currentTime = 0;
    }
}
_Show_left = new WeakMap(), _Show_film = new WeakMap(), _Show_playing = new WeakMap(), _Show_turns = new WeakMap(), _Show_over = new WeakMap(), _Show_instances = new WeakSet(), _Show_filmed = function _Show_filmed(src) {
    const film = h("video", { playsinline: true, disableremoteplayback: true });
    const shown = () => { if (__classPrivateFieldGet(this, _Show_playing, "f") && !film.seeking)
        film.classList.add("now"); };
    film.muted = true;
    film.preload = matchMedia("(hover: hover)").matches && !sparing() ? "metadata" : "none";
    film.onplaying = film.onseeked = shown;
    film.onended = () => __classPrivateFieldGet(this, _Show_over, "f")?.call(this);
    film.onerror = () => {
        film.remove();
        __classPrivateFieldSet(this, _Show_film, undefined, "f");
        if (__classPrivateFieldGet(this, _Show_playing, "f"))
            this.play(__classPrivateFieldGet(this, _Show_over, "f"));
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_room).call(this);
    };
    film.src = src;
    this.box.append(film);
    return film;
}, _Show_next = function _Show_next() {
    const src = __classPrivateFieldGet(this, _Show_left, "f").shift();
    if (src === undefined)
        return __classPrivateFieldGet(this, _Show_instances, "m", _Show_room).call(this);
    const img = h("img", { alt: "", decoding: "sync", fetchpriority: "low" });
    img.onload = () => {
        const shot = calm.matches ? still(img) : img;
        if (!__classPrivateFieldGet(this, _Show_instances, "m", _Show_first).call(this))
            shot.classList.add("now");
        this.box.append(shot);
        if (__classPrivateFieldGet(this, _Show_turns, "f"))
            __classPrivateFieldGet(this, _Show_instances, "m", _Show_next).call(this);
    };
    img.onerror = () => __classPrivateFieldGet(this, _Show_instances, "m", _Show_next).call(this);
    img.src = src;
}, _Show_first = function _Show_first() {
    return this.box.querySelector("img, canvas");
}, _Show_room = function _Show_room() {
    this.box.hidden = !__classPrivateFieldGet(this, _Show_left, "f").length && !this.box.childElementCount;
}, _Show_turn = function _Show_turn() {
    if (__classPrivateFieldGet(this, _Show_turns, "f") || (calm.matches && !__classPrivateFieldGet(this, _Show_over, "f")))
        return;
    __classPrivateFieldSet(this, _Show_turns, window.setInterval(() => {
        const now = this.box.querySelector(".now"), then = now?.nextElementSibling;
        if (!then && __classPrivateFieldGet(this, _Show_over, "f")) {
            this.pause();
            return __classPrivateFieldGet(this, _Show_over, "f").call(this);
        }
        now?.classList.remove("now");
        (then ?? this.box.firstElementChild)?.classList.add("now");
    }, EACH), "f");
    if (__classPrivateFieldGet(this, _Show_instances, "m", _Show_first).call(this))
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_next).call(this);
};
/** Each app's, kept while the tiles are drawn again. */
const shows = new Map();
export const pictured = (app) => !!(app.video || app.shots?.length);
export function showOf(app) {
    if (!pictured(app))
        return undefined;
    const from = [app.build, app.video, ...app.shots ?? []].join(" ");
    let show = shows.get(app.id);
    if (show?.from !== from)
        shows.set(app.id, show = new Show(from, app));
    return show;
}
/** Fetches what the tiles are to show, once the page has nothing else to do, so that it is there when someone asks. */
export function prepare(apps) {
    for (const id of shows.keys())
        if (!apps.some((a) => a.id === id))
            shows.delete(id);
    if (sparing())
        return;
    const fetched = () => { for (const app of apps.slice(0, AHEAD))
        showOf(app); };
    if ("requestIdleCallback" in window)
        requestIdleCallback(fetched, { timeout: 2000 });
    else
        setTimeout(fetched, 200);
}
let card;
let wait = 0;
let look = () => { };
/** Is told when an app shows beside its tile or larger, which takes it from wherever else it was, and when it no longer does. */
export function whenLooked(told) {
    look = told;
}
function hide() {
    clearTimeout(wait);
    if (!card)
        return;
    card.show?.rest();
    card.box.remove();
    card = undefined;
    look(false);
}
function present(tile, app) {
    clearTimeout(wait);
    if (!tile.isConnected || card?.app === app.id)
        return;
    const next = !!card, show = showOf(app);
    hide();
    look(true);
    show?.rest();
    // What it says is said of the tile itself, for whoever doesn't see it.
    const box = h("div", { class: next ? "glance next" : "glance", "aria-hidden": "true" }, show?.box, h("div", { class: "glance-text" }, h("strong", { dir: "auto", text: app.name || app.id }), app.version ? h("small", { text: app.version }) : null, app.description ? h("p", { dir: "auto", text: app.description }) : null));
    document.body.append(box);
    card = { app: app.id, box, show };
    const at = tile.getBoundingClientRect(), { offsetWidth: width, offsetHeight: height } = box;
    const middle = at.left + at.width / 2 - width / 2, under = at.bottom + GAP, over = at.top - GAP - height;
    const right = at.right + GAP, aside = right + width <= innerWidth - EDGE ? right : at.left - GAP - width;
    const fits = under + height <= innerHeight - EDGE || over >= EDGE;
    const within = (from, size, room) => Math.max(EDGE, Math.min(room - EDGE - size, from)) + "px";
    box.style.left = within(fits ? middle : aside, width, innerWidth);
    box.style.top = within(!fits ? at.top : under + height <= innerHeight - EDGE ? under : over, height, innerHeight);
    if (!calm.matches && !sparing())
        show?.play();
}
for (const type of ["scroll", "pointerdown", "keydown", "blur", "hashchange"])
    addEventListener(type, hide, { capture: true, passive: true });
/** The app in use, larger, with the way into it. It plays also where little else moves, as someone asked for it. */
function open(tile, app) {
    hide();
    look(true);
    const show = showOf(app), close = () => dialog.close(), keys = !!document.activeElement?.matches(":focus-visible");
    show?.rest();
    const dialog = h("dialog", { class: "see-dialog", tabindex: -1, "aria-labelledby": "see-name" }, show?.box, h("div", { class: "see-text" }, h("h2", { id: "see-name", dir: "auto" }, app.name || app.id, app.version ? h("small", { text: app.version }) : null), app.description ? h("p", { dir: "auto", text: app.description }) : null, h("div", { class: "dialog-actions" }, h("button", { class: "button", type: "button", text: w("close"), onclick: close }), h("a", { class: "button primary", href: tile.href, autofocus: keys, text: w("pickOpen"), onclick: close }))));
    dialog.onclick = (e) => { if (e.target === dialog)
        close(); };
    addEventListener("hashchange", close);
    dialog.onclose = () => {
        removeEventListener("hashchange", close);
        show?.rest();
        dialog.remove();
        look(false);
        // The browser gives the focus back to the button, unless the tiles were drawn again meanwhile.
        if (keys && document.activeElement === document.body)
            document.getElementById("see-" + app.id)?.focus();
    };
    document.body.append(dialog);
    dialog.showModal();
    if (!keys)
        dialog.focus(); // no control of it has a ring for a finger or a mouse
    show?.play();
}
/** Has a tile show what its app is. Gives what belongs beside it: the description, which the page has whether it shows or
 *  not, and with button the one that shows the app in use. */
export function glance(tile, app, button) {
    if (!app.description && !pictured(app))
        return [];
    tile.removeAttribute("title");
    const see = button && pictured(app) ? h("button", { id: "see-" + app.id, class: "see-app", type: "button",
        "aria-label": w("seeApp", app.name || app.id), onclick: () => open(tile, app) }, icon(icons.play)) : null;
    for (const el of [tile, see]) {
        el?.addEventListener("pointerenter", (e) => {
            if (e.pointerType !== "mouse")
                return;
            clearTimeout(wait);
            if (card)
                present(tile, app);
            else
                wait = window.setTimeout(present, REST, tile, app);
        });
        el?.addEventListener("pointerleave", () => {
            clearTimeout(wait);
            wait = window.setTimeout(hide, LINGER);
        });
    }
    tile.addEventListener("focus", () => { if (tile.matches(":focus-visible"))
        present(tile, app); });
    if (!app.description)
        return [see];
    const id = "about-" + app.id;
    tile.setAttribute("aria-describedby", id);
    return [h("span", { id, hidden: true, text: app.description }), see];
}
