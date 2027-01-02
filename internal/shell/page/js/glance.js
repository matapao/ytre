// An app before it is opened. A mouse that rests on its tile, and the keyboard, show a card beside the tile: the app in use,
// as a film or in pictures, its name, its description and how many can use it together. Larger, for whoever asks, it has the
// ways to use the app too, each with its own part of the film.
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
var _Show_instances, _Show_left, _Show_film, _Show_now, _Show_asked, _Show_end, _Show_turns, _Show_frame, _Show_filmed, _Show_next, _Show_first, _Show_room, _Show_begin, _Show_does, _Show_watch, _Show_turn;
import { h, icon } from "./dom.js";
import { icons } from "./icons.js";
import { w } from "./words.js";
/** How long a mouse rests on a tile before its card comes, so that one on its way past shows nothing, and on another tile
 *  while there is a card, so that it can cross that tile to reach the card. How long the card stays once the mouse has left. */
const REST = 300, NEXT = 200, LINGER = 300;
/** How long each picture shows. */
const EACH = 3600;
/** How many seconds before the next part of a film one part of it stops, so that nothing of the next shows. */
const SHORT = 0.1;
const GAP = 10, EDGE = 12;
/** How wide a card with pictures is, at most and at least. */
const WIDE = 440, NARROW = 280;
/** Of how many apps the first picture is fetched before anyone asks for it. */
const AHEAD = 12;
const calm = matchMedia("(prefers-reduced-motion: reduce)");
const sparing = () => !!navigator.connection?.saveData;
/** The kind of device that the page is on. */
const kind = !navigator.maxTouchPoints || matchMedia("(hover: hover)").matches ? "desktop" : Math.min(screen.width, screen.height) <= 600 ? "phone" : "tablet";
/** The ways to use an app: on one device, with a phone as its controller, with others, and in a split screen. */
export const WAYS = [
    { way: "here", sign: icons[kind], name: "wayHere", says: "wayHereSays" },
    { way: "controller", sign: icons.controller, name: "wayPhone", says: "wayPhoneSays" },
    { way: "others", sign: icons.people, name: "wayOthers", says: "wayOthersSays" },
    { way: "split", sign: icons.split, name: "waySplit", says: "waySplitSays" },
];
/** The parts of an app's film, from one second to another, each with the way to use the app that it shows. None where the app
 *  doesn't say what its film shows when. */
export function partsOf(app) {
    const found = WAYS.map((it) => ({ ...it, from: it.way === "here" ? 0 : app.parts?.[it.way] ?? 0 }))
        .filter(({ way, from }) => way === "here" || from > 0).sort((a, b) => a.from - b.from);
    return app.video && found.length > 1 ? found.map((it, n) => ({ ...it, to: found[n + 1]?.from ?? Infinity })) : [];
}
/** The first moment of a picture, which stands still. */
function still(img) {
    const canvas = h("canvas", { width: img.naturalWidth, height: img.naturalHeight });
    canvas.getContext("2d")?.drawImage(img, 0, 0);
    return canvas;
}
/** An app in use. The first of its pictures is there at once, and its film plays over it. Without a film, or where the browser
 *  can't play it, the pictures take turns. */
class Show {
    constructor(from, app) {
        _Show_instances.add(this);
        this.box = h("div", { class: "shots", "aria-hidden": "true" });
        _Show_left.set(this, void 0);
        _Show_film.set(this, void 0);
        _Show_now.set(this, "waits");
        /** Whether someone looks at it, and where in its film it stops. */
        _Show_asked.set(this, false);
        _Show_end.set(this, Infinity);
        _Show_turns.set(this, 0);
        _Show_frame.set(this, 0);
        this.from = from;
        __classPrivateFieldSet(this, _Show_left, [...app.shots ?? []], "f");
        this.moves = !!app.video || __classPrivateFieldGet(this, _Show_left, "f").length > 1;
        if (app.video)
            __classPrivateFieldSet(this, _Show_film, __classPrivateFieldGet(this, _Show_instances, "m", _Show_filmed).call(this, app.video), "f");
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_next).call(this);
    }
    /** Gets ready to play from one second of its film to another. Its pictures begin again where it has no film. */
    ready(from = 0, to = Infinity) {
        const film = __classPrivateFieldGet(this, _Show_film, "f");
        __classPrivateFieldSet(this, _Show_asked, true, "f");
        __classPrivateFieldSet(this, _Show_end, to - SHORT, "f");
        if (!film)
            return __classPrivateFieldGet(this, _Show_instances, "m", _Show_begin).call(this);
        // Where it already is there, as one part follows another, nothing is fetched or drawn again.
        const go = () => { if (Math.abs(film.currentTime - from) > 0.1)
            film.currentTime = from; };
        film.preload = "auto";
        if (film.readyState > 0)
            go();
        else
            film.addEventListener("loadedmetadata", go, { once: true });
    }
    play() {
        const film = __classPrivateFieldGet(this, _Show_film, "f");
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_does).call(this, "plays");
        if (!film)
            return __classPrivateFieldGet(this, _Show_instances, "m", _Show_turn).call(this);
        // Where the browser lets no film begin by itself, it waits to be asked. Its other errors are the film's own (onerror).
        film.play().then(() => __classPrivateFieldGet(this, _Show_instances, "m", _Show_watch).call(this), (e) => { if (e instanceof DOMException && e.name === "NotAllowedError")
            this.pause(); });
    }
    pause() {
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_does).call(this, "waits");
    }
    /** Back to its first picture, for the next time. */
    rest() {
        this.told = undefined;
        __classPrivateFieldSet(this, _Show_asked, false, "f");
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_does).call(this, "waits");
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_begin).call(this);
    }
}
_Show_left = new WeakMap(), _Show_film = new WeakMap(), _Show_now = new WeakMap(), _Show_asked = new WeakMap(), _Show_end = new WeakMap(), _Show_turns = new WeakMap(), _Show_frame = new WeakMap(), _Show_instances = new WeakSet(), _Show_filmed = function _Show_filmed(src) {
    const film = h("video", { playsinline: true, disableremoteplayback: true });
    film.muted = true;
    film.preload = matchMedia("(hover: hover)").matches && !sparing() ? "metadata" : "none";
    film.onplaying = film.onseeked = () => { if (__classPrivateFieldGet(this, _Show_asked, "f") && !film.seeking)
        film.classList.add("now"); };
    film.onended = () => __classPrivateFieldGet(this, _Show_instances, "m", _Show_does).call(this, "over");
    film.onerror = () => {
        film.remove();
        __classPrivateFieldSet(this, _Show_film, undefined, "f");
        if (__classPrivateFieldGet(this, _Show_now, "f") === "plays")
            this.play();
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
}, _Show_begin = function _Show_begin() {
    const first = __classPrivateFieldGet(this, _Show_instances, "m", _Show_first).call(this);
    for (const shot of this.box.children)
        shot.classList.toggle("now", shot === first);
}, _Show_does = function _Show_does(now) {
    __classPrivateFieldSet(this, _Show_now, now, "f");
    if (now !== "plays") {
        clearInterval(__classPrivateFieldGet(this, _Show_turns, "f"));
        __classPrivateFieldSet(this, _Show_turns, 0, "f");
        __classPrivateFieldGet(this, _Show_film, "f")?.pause();
    }
    this.told?.(now);
}, _Show_watch = function _Show_watch() {
    cancelAnimationFrame(__classPrivateFieldGet(this, _Show_frame, "f"));
    if (__classPrivateFieldGet(this, _Show_now, "f") !== "plays" || !__classPrivateFieldGet(this, _Show_film, "f"))
        return;
    if (__classPrivateFieldGet(this, _Show_film, "f").currentTime >= __classPrivateFieldGet(this, _Show_end, "f"))
        return __classPrivateFieldGet(this, _Show_instances, "m", _Show_does).call(this, "over");
    __classPrivateFieldSet(this, _Show_frame, requestAnimationFrame(() => __classPrivateFieldGet(this, _Show_instances, "m", _Show_watch).call(this)), "f");
}, _Show_turn = function _Show_turn() {
    clearInterval(__classPrivateFieldGet(this, _Show_turns, "f"));
    __classPrivateFieldSet(this, _Show_turns, window.setInterval(() => {
        const now = this.box.querySelector(".now"), then = now?.nextElementSibling;
        if (!then)
            return __classPrivateFieldGet(this, _Show_instances, "m", _Show_does).call(this, "over");
        now?.classList.remove("now");
        then.classList.add("now");
    }, EACH), "f");
    if (__classPrivateFieldGet(this, _Show_instances, "m", _Show_first).call(this))
        __classPrivateFieldGet(this, _Show_instances, "m", _Show_next).call(this);
};
/** How many can use an app together, and whether a phone can be its controller. */
const facts = (app) => [
    ...(app.people ?? 0) > 1 ? [{ kind: "people", sign: icons.people, short: "1–" + app.people, words: w("appPeople").replace("{n}", String(app.people)) }] : [],
    ...app.controller ? [{ kind: "controller", sign: icons.controller, short: "", words: w("appController") }] : [],
];
const described = (app) => app.description ? h("p", { dir: "auto", text: app.description }) : null;
const listed = (app) => facts(app).length ? h("p", { class: "facts" }, facts(app).map(({ kind, sign, words }) => h("span", { class: kind }, icon(sign), words))) : null;
/** The same under its name on a public home, in signs: the card has the words, and so has whoever doesn't see them. */
export const signs = (app) => facts(app).length ? h("span", { class: "app-signs", "aria-hidden": "true" }, facts(app).map(({ sign, short }) => h("span", {}, icon(sign), short))) : null;
/** A phone on its side, as the controller of an app and with a view of its own, in the app's own pictures. */
function phones(app) {
    const shown = [[app.controller, "appPhoneSteers"], [app.phone, "appPhoneViews"]].filter(([shot]) => shot);
    return shown.length ? h("div", { class: "phones" }, h("p", { text: w("appPhones") }), shown.map(([shot, words]) => h("figure", {}, h("span", {}, h("img", { src: shot, alt: "" })), h("figcaption", { text: w(words) })))) : null;
}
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
/** Once what moves of an element has come to rest, which is at once where nothing moves. */
const settled = (el) => Promise.allSettled(el.getAnimations().map((a) => a.finished));
/** Has an element go, as the stylesheet says, with the show that is still in it. */
function leaves(el, show, gone) {
    el.classList.add("going");
    if (show)
        show.told = undefined;
    show?.pause();
    void settled(el).then(() => {
        if (show && el.contains(show.box))
            show.rest();
        gone();
    });
}
let card;
let wait = 0;
const after = (ms, then) => {
    clearTimeout(wait);
    wait = window.setTimeout(then, ms);
};
function hide() {
    clearTimeout(wait);
    if (!card)
        return;
    const { box, show } = card;
    card = undefined;
    leaves(box, show, () => box.remove());
}
/** With larger, a press on the card shows the app larger. */
function present(tile, app, larger) {
    if (!tile.isConnected || card?.app === app.id)
        return;
    const before = card, show = showOf(app);
    before?.show?.rest();
    before?.box.remove();
    show?.rest();
    // What it says is said of the tile itself, for whoever doesn't see it.
    const box = h("div", { class: before ? "glance next" : "glance", "aria-hidden": "true", onpointerenter: () => clearTimeout(wait),
        onpointerleave: () => after(LINGER, hide), onmousedown: (e) => e.preventDefault(), onclick: larger ? () => see(app, "here", box) : null }, show?.box, larger ? icon(icons.larger, "icon glance-larger") : null, h("div", { class: "glance-text" }, h("strong", { dir: "auto", text: app.name || app.id }), described(app), listed(app)));
    document.body.append(box);
    card = { app: app.id, box, show };
    put(box, tile);
    if (!show?.moves || calm.matches || sparing())
        return;
    // It shows the app in use once, and then the picture it began with, for as long as the card is there.
    show.told = (now) => { if (now === "over")
        show.rest(); };
    show.ready(0, partsOf(app)[0]?.to);
    show.play();
}
/** Puts the card where it covers the least of what there is to choose, as large as it can be there. */
function put(box, tile) {
    let best;
    for (let wide = WIDE; wide >= NARROW && best?.cost !== 0; wide -= 40) {
        box.style.setProperty("--wide", wide + "px");
        const place = beside(tile, box.offsetWidth, box.offsetHeight);
        if (!best || place.cost < best.cost)
            best = { ...place, wide };
    }
    const { left, top, wide } = best;
    box.style.setProperty("--wide", wide + "px");
    box.style.left = left + "px";
    box.style.top = top + "px";
}
/** Where a card of that size covers the least of what there is to choose: the tiles, its own above all, and the buttons at the
 *  top. It may lie over what is below the tiles. With room it is beside them all, on the side with the fewest between it and
 *  its own, so that the mouse gets to it without another app's card coming. */
function beside(tile, width, height) {
    const boxes = (what) => [...document.querySelectorAll(what)].map((el) => el.getBoundingClientRect());
    const at = tile.getBoundingClientRect(), tiles = boxes(".app-tile"), others = boxes("#home-nav > *"), middle = at.left + at.width / 2 - width / 2;
    const row = tiles.filter((t) => t.top < at.bottom && t.bottom > at.top);
    const within = (from, size, room) => Math.max(EDGE, Math.min(room - EDGE - size, from));
    const after = Math.max(...tiles.map((t) => t.right)) + GAP, before = Math.min(...tiles.map((t) => t.left)) - GAP - width;
    const places = [
        [after, at.top], [before, at.top], [middle, at.bottom + GAP], [middle, at.top - GAP - height], [at.right + GAP, at.top], [at.left - GAP - width, at.top],
        [after, EDGE], [before, EDGE],
    ].map(([x, y]) => {
        const left = within(x, width, innerWidth), top = within(y, height, innerHeight);
        const covers = (b) => b.left < left + width && b.right > left && b.top < top + height && b.bottom > top;
        const between = (b) => b.left >= at.right && b.right <= left || b.right <= at.left && b.left >= left + width;
        return { left, top, cost: others.filter(covers).length + row.filter(between).length + tiles.filter(covers).length * 10 + (covers(at) ? 1000 : 0) };
    });
    return places.reduce((best, place) => place.cost < best.cost ? place : best);
}
for (const type of ["scroll", "pointerdown", "keydown", "blur", "hashchange"])
    addEventListener(type, (e) => {
        if (e.type !== "pointerdown" || !(e.target instanceof Node && card?.box.contains(e.target)))
            hide();
    }, { capture: true, passive: true });
/** Closes the larger view. With back it takes the step that opening it was in the history back too. */
let shut;
/** Takes away what shows of an app, as when the home gives way to something else. */
export function unsee() {
    hide();
    shut?.(false);
}
/** The app in use, larger, with the way into it and the ways to use it. Each shows its own part of the film, and then rests
 *  until someone asks for more. A film that someone asked for plays also where little else moves. It grows from near. */
export function see(app, first = "here", near) {
    const at = near?.getBoundingClientRect(), show = showOf(app), keys = !!document.activeElement?.matches(":focus-visible");
    unsee();
    show?.rest();
    let now = "plays", begun = false;
    const steps = partsOf(app).map((part) => ({
        ...part,
        button: h("button", { type: "button", "aria-describedby": "says-" + part.way, onclick: () => start(part.way) }, icon(part.sign), h("span", { text: w(part.name) })),
        words: h("p", { id: "says-" + part.way, text: ((part.way === "others" || part.way === "split") && app.people ? w("appPeople").replace("{n}", String(app.people)) + ". " : "") + w(part.says) }),
    }));
    let step = steps.find(({ way }) => way === first) ?? steps[0];
    /** Has the film where the chosen part begins, and says which that is. */
    const ready = () => {
        for (const each of steps) {
            each.words.classList.toggle("now", each === step);
            if (each === step)
                each.button.setAttribute("aria-current", "step");
            else
                each.button.removeAttribute("aria-current");
        }
        show?.ready(step?.from, step?.to);
    };
    const start = (way) => {
        begun = true;
        step = steps.find((each) => each.way === way) ?? step;
        ready();
        show?.play();
    };
    const sign = h("button", { class: "see-sign", type: "button", onclick: () => now === "plays" ? show?.pause() : now === "waits" ? show?.play() : start() });
    const told = (is) => {
        now = sign.dataset.now = is;
        sign.setAttribute("aria-label", w({ plays: "filmPause", waits: "filmPlay", over: "filmAgain" }[is]));
        sign.replaceChildren(icon({ plays: icons.pause, waits: icons.play, over: icons.reload }[is]));
    };
    const close = (back) => {
        if (shut !== close)
            return;
        shut = undefined;
        removeEventListener("popstate", stepped);
        if (back)
            history.back();
        leaves(dialog, show, () => dialog.close());
    };
    const stepped = () => close(false);
    const open = (e) => {
        const { metaKey, ctrlKey, shiftKey, altKey } = e;
        if (metaKey || ctrlKey || shiftKey || altKey)
            return;
        // The app takes this view's step in the history, so that Back leads home from it.
        e.preventDefault();
        close(false);
        location.replace("#app=" + encodeURIComponent(app.id));
    };
    const dialog = h("dialog", { class: "see-dialog", tabindex: -1, "aria-labelledby": "see-name",
        onclick: (e) => { if (e.target === dialog)
            close(true); },
        oncancel: (e) => {
            e.preventDefault();
            close(true);
        },
        onclose: () => {
            close(false);
            dialog.remove();
            // The browser gives the focus back to the button, unless the tiles were drawn again meanwhile.
            if (keys && document.activeElement === document.body)
                document.getElementById("see-" + app.id)?.focus();
        } }, show ? h("div", { class: "see-film" }, show.box, show.moves ? sign : null) : null, h("div", { class: "see-text" }, steps.length ? [h("div", { class: "see-ways" }, steps.map(({ button }) => button)), h("div", { class: "see-says" }, steps.map(({ words }) => words))] : null, h("div", { class: "see-about" }, h("div", {}, h("h2", { id: "see-name", dir: "auto", text: app.name || app.id }), described(app), steps.length ? null : listed(app)), steps.length ? null : phones(app), h("div", { class: "dialog-actions" }, h("button", { class: "button", type: "button", text: w("close"), onclick: () => close(true) }), h("a", { class: "button primary", href: "#app=" + encodeURIComponent(app.id), autofocus: keys, text: w("pickOpen"), onclick: open })))));
    document.body.append(dialog);
    dialog.showModal();
    if (!keys)
        dialog.focus(); // no control of it has a ring for a finger or a mouse
    if (at)
        dialog.style.transformOrigin = `${at.left + at.width / 2 - dialog.offsetLeft}px ${at.top + at.height / 2 - dialog.offsetTop}px`;
    history.pushState(history.state, "");
    addEventListener("popstate", stepped);
    shut = close;
    told(now);
    if (!show?.moves)
        return;
    show.told = told;
    ready();
    // The film waits until the view is there, so that not everything moves at once.
    void settled(dialog).then(() => { if (shut === close && !begun && now === "plays")
        start(); });
}
/** Has a tile show what its app is. Gives what belongs beside it: what the card says, which the page has whether it shows
 *  or not, and with button the one that shows the app larger, for the keyboard (shell.css). */
export function glance(tile, app, button) {
    const about = [app.description, ...facts(app).map(({ words }) => words + ".")].filter(Boolean).join(" "), larger = button && pictured(app);
    if (!about && !pictured(app))
        return [];
    tile.removeAttribute("title");
    const sign = larger ? h("button", { id: "see-" + app.id, class: "see-app", type: "button",
        "aria-label": w("seeApp", app.name || app.id), onclick: () => see(app, "here", sign) }, icon(icons.play)) : null;
    tile.addEventListener("pointerenter", (e) => {
        if (e.pointerType === "mouse")
            after(card ? NEXT : REST, () => present(tile, app, larger));
    });
    tile.addEventListener("pointerleave", () => after(LINGER, hide));
    tile.addEventListener("focus", () => { if (tile.matches(":focus-visible"))
        after(card ? NEXT : REST, () => present(tile, app, larger)); });
    if (!about)
        return [sign];
    const id = "about-" + app.id;
    tile.setAttribute("aria-describedby", id);
    return [h("span", { id, hidden: true, text: about }), sign];
}
