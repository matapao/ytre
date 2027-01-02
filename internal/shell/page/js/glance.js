// What an app is, before it is opened: the app in use, as a film or in pictures, its name and its description, how many
// can use it together, and a phone as its controller and with its own view. A mouse on its tile, and the keyboard, show it
// beside the tile. For a finger the tile has a button, which shows it larger.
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
/** How wide a card with pictures is, at most and at least, and from where it has room for phones. */
const WIDE = 520, NARROW = 280, ROOMY = 480;
/** Of how many apps the first picture is fetched before anyone asks for it. */
const AHEAD = 12;
const calm = matchMedia("(prefers-reduced-motion: reduce)");
const sparing = () => !!navigator.connection?.saveData;
/** The first moment of a picture, which stands still. */
function still(img) {
    const canvas = h("canvas", { width: img.naturalWidth, height: img.naturalHeight });
    canvas.getContext("2d")?.drawImage(img, 0, 0);
    return canvas;
}
/** What a film can show of an app, in this order: in use on one device, a phone as its controller, and others who join. */
export const PARTS = ["here", "controller", "others"];
/** At what second of the app's film a part begins. */
const begins = (app, part) => part === "here" ? 0 : app.parts?.[part];
/** Whether its film has all of those parts. */
export const parted = (app) => !!app.video && PARTS.every((part) => begins(app, part) !== undefined);
/** An app in use. The first of its pictures is there at once, and its film plays over it from its first moment. Without
 *  a film, or where the browser can't play it, the pictures take turns. */
class Show {
    constructor(from, app) {
        _Show_instances.add(this);
        this.box = h("div", { class: "shots", "aria-hidden": "true" });
        _Show_left.set(this, void 0);
        _Show_film.set(this, void 0);
        _Show_playing.set(this, false);
        _Show_turns.set(this, 0);
        _Show_over.set(this, void 0);
        this.from = from;
        this.phones = phones(app);
        __classPrivateFieldSet(this, _Show_left, [...app.shots ?? []], "f");
        if (app.video)
            __classPrivateFieldSet(this, _Show_film, __classPrivateFieldGet(this, _Show_instances, "m", _Show_filmed).call(this, app.video), "f");
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_next).call(this);
    }
    /** Goes to that second of its film. Before the browser knows how long the film is, that waits. */
    to(at) {
        const film = __classPrivateFieldGet(this, _Show_film, "f");
        if (!film)
            return;
        if (film.readyState > 0)
            film.currentTime = at;
        else
            film.addEventListener("loadedmetadata", () => { film.currentTime = at; }, { once: true });
    }
    /** Plays, or goes on from where it was: again and again, or once, and calls over then. */
    play(over) {
        __classPrivateFieldSet(this, _Show_playing, true, "f");
        __classPrivateFieldSet(this, _Show_over, over, "f");
        if (!__classPrivateFieldGet(this, _Show_film, "f"))
            return __classPrivateFieldGet(this, _Show_instances, "m", _Show_turn).call(this);
        __classPrivateFieldGet(this, _Show_film, "f").loop = !over;
        if (__classPrivateFieldGet(this, _Show_film, "f").readyState > 1 && !__classPrivateFieldGet(this, _Show_film, "f").seeking)
            __classPrivateFieldGet(this, _Show_film, "f").classList.add("now");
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
        this.moved?.(undefined);
    }
}
_Show_left = new WeakMap(), _Show_film = new WeakMap(), _Show_playing = new WeakMap(), _Show_turns = new WeakMap(), _Show_over = new WeakMap(), _Show_instances = new WeakSet(), _Show_filmed = function _Show_filmed(src) {
    const film = h("video", { playsinline: true, disableremoteplayback: true });
    const shown = () => { if (__classPrivateFieldGet(this, _Show_playing, "f") && !film.seeking)
        film.classList.add("now"); };
    film.muted = true;
    film.preload = matchMedia("(hover: hover)").matches && !sparing() ? "metadata" : "none";
    film.onplaying = film.onseeked = shown;
    film.ontimeupdate = () => { if (__classPrivateFieldGet(this, _Show_playing, "f"))
        this.moved?.(film.currentTime); };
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
/** A phone on its side, as the controller of an app and with a view of its own, in the app's own pictures. */
function phones(app) {
    if (parted(app))
        return null; // its film shows both
    const ways = [[app.controller, "appPhoneSteers"], [app.phone, "appPhoneViews"]].filter(([shot]) => shot);
    return ways.length ? h("div", { class: "phones" }, h("p", { text: w("appPhones") }), ways.map(([shot, words]) => h("figure", {}, h("span", {}, h("img", { src: shot, alt: "" })), h("figcaption", { text: w(words) })))) : null;
}
/** How many can use an app together, and whether a phone can be its controller. */
const facts = (app) => [
    ...(app.people ?? 0) > 1 ? [{ kind: "people", sign: icons.people, short: "1–" + app.people, words: w("appPeople").replace("{n}", String(app.people)) }] : [],
    ...app.controller ? [{ kind: "controller", sign: icons.controller, short: "", words: w("appController") }] : [],
];
/** What there is to say of an app under its name, with the phones beside it where there is room. */
const told = (app, show, name) => h("div", { class: "told" }, h("div", {}, name, app.description ? h("p", { dir: "auto", text: app.description }) : null, facts(app).length ? h("p", { class: "facts" }, facts(app).map(({ kind, sign, words }) => h("span", { class: kind }, icon(sign), words))) : null), show?.phones);
/** The parts of its film, with the one that shows marked. With press, each is a button that goes to it. */
function parts(app, show, press) {
    if (!show || !parted(app))
        return null;
    const words = { here: w("partHere"), controller: w("partController"), others: w("partOthers") };
    const all = PARTS.map((part) => press ? h("button", { type: "button", text: words[part], onclick: () => press(part) }) : h("span", { text: words[part] }));
    show.moved = (at) => {
        const now = at === undefined ? -1 : PARTS.filter((part) => begins(app, part) <= at).length - 1;
        all.forEach((el, n) => {
            if (n === now)
                el.setAttribute("aria-current", "step");
            else
                el.removeAttribute("aria-current");
        });
    };
    return h("div", { class: "parts" }, all);
}
/** The same under its name on a public home, in signs: the card has the words, and so has whoever doesn't see them. */
export const signs = (app) => facts(app).length ? h("span", { class: "app-signs", "aria-hidden": "true" }, facts(app).map(({ sign, short }) => h("span", {}, icon(sign), short))) : null;
/** Each app's, kept while the tiles are drawn again. */
const shows = new Map();
const pictured = (app) => !!(app.video || app.shots?.length);
function showOf(app) {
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
function hide() {
    clearTimeout(wait);
    if (!card)
        return;
    card.show?.rest();
    card.box.remove();
    card = undefined;
}
function present(tile, app) {
    clearTimeout(wait);
    if (!tile.isConnected || card?.app === app.id)
        return;
    const next = !!card, show = showOf(app);
    hide();
    show?.rest();
    // What it says is said of the tile itself, for whoever doesn't see it.
    const box = h("div", { class: next ? "glance next" : "glance", "aria-hidden": "true" }, show?.box, parts(app, show), h("div", { class: "glance-text" }, told(app, show, [h("strong", { dir: "auto", text: app.name || app.id }), app.version ? h("small", { text: app.version }) : null])));
    document.body.append(box);
    card = { app: app.id, box, show };
    put(box, tile);
    // With its film shown, the card goes.
    if (!calm.matches && !sparing())
        show?.play(app.video ? hide : undefined);
}
/** Puts the card where it covers the least of what there is to choose, as large as it can be there. */
function put(box, tile) {
    let best;
    const as = (wide) => {
        box.style.setProperty("--wide", wide + "px");
        box.classList.toggle("small", wide < ROOMY);
    };
    for (let wide = WIDE; wide >= NARROW && best?.cost !== 0; wide -= 40) {
        as(wide);
        const place = beside(tile, box.offsetWidth, box.offsetHeight);
        if (!best || place.cost < best.cost)
            best = { ...place, wide };
    }
    const { left, top, wide } = best;
    as(wide);
    box.style.left = left + "px";
    box.style.top = top + "px";
}
/** Where a card of that size covers the least of what there is to choose, the home's code among it, and its own tile only
 *  where it must: under the tile, over it, beside it, or beside every tile. */
function beside(tile, width, height) {
    const boxes = (what) => [...document.querySelectorAll(what)].map((el) => el.getBoundingClientRect());
    const at = tile.getBoundingClientRect(), tiles = boxes(".app-tile"), others = boxes(".dock-item, #steer-preview:not([hidden])"), middle = at.left + at.width / 2 - width / 2;
    const within = (from, size, room) => Math.max(EDGE, Math.min(room - EDGE - size, from));
    const places = [
        [middle, at.bottom + GAP], [middle, at.top - GAP - height], [at.right + GAP, at.top], [at.left - GAP - width, at.top],
        [Math.max(...tiles.map((t) => t.right)) + GAP, at.top], [Math.min(...tiles.map((t) => t.left)) - GAP - width, at.top],
    ].map(([x, y]) => {
        const left = within(x, width, innerWidth), top = within(y, height, innerHeight);
        const covers = (b) => b.left < left + width && b.right > left && b.top < top + height && b.bottom > top;
        return { left, top, cost: [...tiles, ...others].filter(covers).length + (covers(at) ? 1000 : 0) };
    });
    return places.reduce((best, place) => place.cost < best.cost ? place : best);
}
for (const type of ["scroll", "pointerdown", "keydown", "blur", "hashchange"])
    addEventListener(type, hide, { capture: true, passive: true });
/** The app in use, larger, with the way into it, from the start of its film or from a part of it. It plays once, also where
 *  little else moves, as someone asked for it. Then its first picture is there again. */
export function see(app, from = "here") {
    hide();
    const show = showOf(app), close = () => dialog.close(), keys = !!document.activeElement?.matches(":focus-visible");
    show?.rest();
    const play = (part) => {
        show?.to(begins(app, part) ?? 0);
        show?.play(app.video ? () => show.rest() : undefined);
    };
    const dialog = h("dialog", { class: "see-dialog", tabindex: -1, "aria-labelledby": "see-name" }, show?.box, parts(app, show, play), h("div", { class: "see-text" }, told(app, show, [h("h2", { id: "see-name", dir: "auto" }, app.name || app.id, app.version ? h("small", { text: app.version }) : null)]), h("div", { class: "dialog-actions" }, h("button", { class: "button", type: "button", text: w("close"), onclick: close }), h("a", { class: "button primary", href: "#app=" + encodeURIComponent(app.id), autofocus: keys, text: w("pickOpen"), onclick: close }))));
    dialog.onclick = (e) => { if (e.target === dialog)
        close(); };
    addEventListener("hashchange", close);
    dialog.onclose = () => {
        removeEventListener("hashchange", close);
        show?.rest();
        dialog.remove();
        // The browser gives the focus back to the button, unless the tiles were drawn again meanwhile.
        if (keys && document.activeElement === document.body)
            document.getElementById("see-" + app.id)?.focus();
    };
    document.body.append(dialog);
    dialog.showModal();
    if (!keys)
        dialog.focus(); // no control of it has a ring for a finger or a mouse
    play(from);
}
/** Has a tile show what its app is. Gives what belongs beside it: what the card says, which the page has whether it shows
 *  or not, and with button the one that shows the app in use, where there is no mouse to do so (shell.css). */
export function glance(tile, app, button) {
    const about = [app.description, ...facts(app).map(({ words }) => words + ".")].filter(Boolean).join(" ");
    if (!about && !pictured(app))
        return [];
    tile.removeAttribute("title");
    const larger = button && pictured(app) ? h("button", { id: "see-" + app.id, class: "see-app", type: "button",
        "aria-label": w("seeApp", app.name || app.id), onclick: () => see(app) }, icon(icons.play)) : null;
    tile.addEventListener("pointerenter", (e) => {
        if (e.pointerType !== "mouse")
            return;
        clearTimeout(wait);
        if (card)
            present(tile, app);
        else
            wait = window.setTimeout(present, REST, tile, app);
    });
    tile.addEventListener("pointerleave", () => {
        clearTimeout(wait);
        wait = window.setTimeout(hide, LINGER);
    });
    tile.addEventListener("focus", () => { if (tile.matches(":focus-visible"))
        present(tile, app); });
    if (!about)
        return [larger];
    const id = "about-" + app.id;
    tile.setAttribute("aria-describedby", id);
    return [h("span", { id, hidden: true, text: about }), larger];
}
