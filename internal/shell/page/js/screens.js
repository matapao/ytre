// One app on several screens: what an app's page imports, as
// `import { openScreens } from "/.webapps/screens.js"`. The app says which
// scenes it has, each a way to look at its content that any screen may show.
// Every screen chooses for itself which of them it shows, and lays them out as
// the shell lays out panes (layout.ts). It tells the others what it chose, and
// is never told. The screens meet in a room (rooms.ts), which is opened when
// the person first asks for it: until then nothing is sent, and an app that is
// never shared needs no connection. It knows no app: what a scene holds and
// what an input does to it are the app's.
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
var _Screens_instances, _Screens_o, _Screens_sheet, _Screens_scenes, _Screens_rooms, _Screens_opening, _Screens_way, _Screens_guest, _Screens_asks, _Screens_cut, _Screens_turn, _Screens_near, _Screens_screen, _Screens_state, _Screens_sent, _Screens_drawn, _Screens_handlers, _Screens_announce, _Screens_check, _Screens_post, _Screens_emit, _Screens_fits, _Screens_taken, _Screens_openHere, _Screens_open, _Screens_join, _Screens_enter, _Screens_resume, _Screens_heard, _Screens_lost, _Screens_alone, _Screens_settle, _Screens_tell, _Screens_changed, _Screens_shape, _Sheet_instances, _Sheet_s, _Sheet_w, _Sheet_root, _Sheet_button, _Sheet_dialog, _Sheet_status, _Sheet_pop, _Sheet_failed, _Sheet_link, _Sheet_typed, _Sheet_offered, _Sheet_stop, _Sheet_note, _Sheet_pads, _Sheet_polling, _Sheet_apart, _Sheet_told, _Sheet_gather, _Sheet_back, _Sheet_outside, _Sheet_focus, _Sheet_move, _Sheet_poll, _Sheet_scene, _Sheet_mark, _Sheet_offer, _Sheet_share, _Sheet_head, _Sheet_asking, _Sheet_popped, _Sheet_whole, _Sheet_picks, _Sheet_mini, _Sheet_joining, _Sheet_field, _Sheet_code;
import { arrange, MAX_PANES } from "./layout.js";
import { qrImage } from "./qr.js";
import { canSeal, connect, offer, RoomsError } from "./rooms.js";
const WORDS = {
    en: {
        title: "Screens", close: "Close", done: "Done", here: "Open here", hereAbout: "In a view of your own on this device",
        steer: "Use as a remote", steerAbout: "Look at the other screen, and steer it from here", watch: "Watch", watchAbout: "Every place is taken. Look on until one is free.",
        join: "Join", alone: "On my own", add: "Add someone here", all: "All", shows: "This screen shows", device: "This device",
        scan: "Scan to join", share: "Share link", copied: "Link copied", bigger: "Show the code larger", smaller: "Show the code smaller",
        noReach: "Other devices can’t reach this app yet. Turn them on under Settings, Other devices.", noRoom: "Other devices can’t join now.",
        again: "Try again", full: "Every place is taken", addPad: "Gamepad: press any button", addDevice: "Phone: scan the code", addHere: "Share this device",
        withDevice: "Steer it from a phone", remove: "Leave this place", before: "Previous", after: "Next", leave: "Leave", screen: "Screen",
        cut: "Connecting again …", ended: "The others are gone. You go on by yourself.", other: "on another screen", loading: "Making a code …",
    },
    nb: {
        title: "Skjermer", close: "Lukk", done: "Ferdig", here: "Åpne her", hereAbout: "I en egen visning på denne enheten",
        steer: "Bruk som fjernkontroll", steerAbout: "Se på den andre skjermen, og styr den herfra", watch: "Se på", watchAbout: "Alle plassene er tatt. Se på til en blir ledig.",
        join: "Bli med", alone: "For meg selv", add: "Legg til noen her", all: "Alle", shows: "Denne skjermen viser", device: "Denne enheten",
        scan: "Skann for å bli med", share: "Del lenke", copied: "Lenken er kopiert", bigger: "Vis koden større", smaller: "Vis koden mindre",
        noReach: "Andre enheter når ikke denne appen ennå. Slå dem på under Innstillinger, Andre enheter.", noRoom: "Andre enheter kan ikke bli med nå.",
        again: "Prøv igjen", full: "Alle plassene er tatt", addPad: "Spillkontroll: trykk på en knapp", addDevice: "Telefon: skann koden", addHere: "Del denne enheten",
        withDevice: "Styr den fra en telefon", remove: "Forlat plassen", before: "Forrige", after: "Neste", leave: "Forlat", screen: "Skjerm",
        cut: "Kobler til igjen …", ended: "De andre er borte. Du fortsetter alene.", other: "på en annen skjerm", loading: "Lager en kode …",
    },
};
const COLORS = ["#6cb2ff", "#ffb24d", "#5fd99a", "#ff8fb8", "#c3a2ff", "#f2dc5d"];
const ID = /^[a-z0-9-]{1,24}$/;
const BY = /^(here(:[2-9])?|pad:\d{1,2})$/;
const MOST_SCENES = 32;
const record = (v) => (typeof v === "object" && v !== null ? v : {});
const isID = (v) => typeof v === "string" && ID.test(v);
/** A screen as another page told it, or null: it is that page's word, so only what fits is taken. */
export function screenOf(told) {
    const { shows, holds, steers, shape, used } = record(told);
    if (shows !== "all" && !Array.isArray(shows) || !Array.isArray(holds))
        return null;
    const s = record(steers);
    return {
        shows: shows === "all" ? "all" : shows.filter(isID).slice(0, MOST_SCENES),
        holds: holds.map(record).filter((h) => isID(h["scene"]) && typeof h["by"] === "string" && BY.test(h["by"]))
            .slice(0, MAX_PANES).map(({ scene, by, choice }) => (Object.assign({ scene, by }, (isID(choice) ? { choice } : {})))),
        steers: isID(s["scene"]) && Number.isInteger(s["of"])
            ? Object.assign({ scene: s["scene"], of: s["of"], beside: s["beside"] === true }, (isID(s["choice"]) ? { choice: s["choice"] } : {})) : null,
        shape: typeof shape === "number" && shape > 0.1 && shape < 10 ? shape : 1.6,
        used: used === true,
    };
}
/** The screen a member's inputs act on: its own, or the one it steers. One that went leaves the steering to the first that is there. */
function screenAt(all, n) {
    var _a, _b, _c;
    var _d;
    const of = (_c = (_b = (_a = all.find((m) => m.n === n)) === null || _a === void 0 ? void 0 : _a.screen) === null || _b === void 0 ? void 0 : _b.steers) === null || _c === void 0 ? void 0 : _c.of;
    if (of === undefined)
        return n;
    const screens = all.filter((m) => m.screen && !m.screen.steers).map((m) => m.n);
    return screens.includes(of) ? of : (_d = screens[0]) !== null && _d !== void 0 ? _d : 0;
}
/**
 * Who has each single scene: the member with the lowest number of those that
 * claim it. Every page finds the same from the same list, so two that took one
 * at the same moment agree on who gives it up, with nobody to ask.
 */
export function holders(all, scenes) {
    var _a;
    const held = new Map();
    const single = new Set(scenes.filter((s) => s.single).map((s) => s.id));
    for (const { n, screen } of [...all].sort((a, b) => a.n - b.n)) {
        const claims = [...(_a = screen === null || screen === void 0 ? void 0 : screen.holds.map((h) => h.scene)) !== null && _a !== void 0 ? _a : [], ...((screen === null || screen === void 0 ? void 0 : screen.steers) && !screen.steers.beside ? [screen.steers.scene] : [])];
        for (const id of claims)
            if (single.has(id) && !held.has(id))
                held.set(id, n);
    }
    return held;
}
/** What whoever has each single scene picked for it. */
export function chosen(all, scenes) {
    var _a, _b, _c;
    var _d;
    const picks = new Map();
    for (const [scene, n] of holders(all, scenes)) {
        const screen = (_a = all.find((m) => m.n === n)) === null || _a === void 0 ? void 0 : _a.screen;
        const choice = (_d = (_b = screen === null || screen === void 0 ? void 0 : screen.holds.find((h) => h.scene === scene)) === null || _b === void 0 ? void 0 : _b.choice) !== null && _d !== void 0 ? _d : (((_c = screen === null || screen === void 0 ? void 0 : screen.steers) === null || _c === void 0 ? void 0 : _c.scene) === scene ? screen.steers.choice : undefined);
        if (choice)
            picks.set(scene, choice);
    }
    return picks;
}
/** The next choice from one, that way round, that no other scene has. Where each is taken it is just the next. */
export function nextChoice(choices, from, way, taken) {
    var _a, _b;
    const at = choices.findIndex((c) => c.id === from);
    const round = choices.map((_, i) => { var _a; var _b; return (_b = (_a = choices[(at + way * (i + 1) + choices.length * 2) % choices.length]) === null || _a === void 0 ? void 0 : _a.id) !== null && _b !== void 0 ? _b : ""; }).filter((id) => id !== from);
    return (_b = (_a = round.find((id) => !taken.has(id))) !== null && _a !== void 0 ? _a : round[0]) !== null && _b !== void 0 ? _b : from;
}
/** The single scenes nobody has, in the app's order. */
export function freeScenes(all, scenes) {
    const held = holders(all, scenes);
    return scenes.filter((s) => s.single && !held.has(s.id)).map((s) => s.id);
}
/** What acts in a scene on the screen of member n. */
export function inputs(all, scenes, n, id) {
    var _a, _b;
    var _c;
    const scene = scenes.find((s) => s.id === id);
    if (!scene)
        return [];
    const held = holders(all, scenes);
    const has = held.get(id);
    const own = (_a = all.find((m) => m.n === n)) === null || _a === void 0 ? void 0 : _a.screen;
    if (scene.single && (has === undefined || screenAt(all, has) !== n))
        return [];
    const by = scene.single ? (_c = own === null || own === void 0 ? void 0 : own.holds.filter((h) => h.scene === id && has === n).map((h) => h.by)) !== null && _c !== void 0 ? _c : [] : ["here"];
    for (const m of all) {
        const steers = (_b = m.screen) === null || _b === void 0 ? void 0 : _b.steers;
        if ((steers === null || steers === void 0 ? void 0 : steers.scene) === id && screenAt(all, m.n) === n && (!scene.single || steers.beside || has === m.n))
            by.push("device:" + m.n);
    }
    return by;
}
/** The scenes on the screen of member n, in the app's order: those it acts in first of all, as many as a split holds. */
export function shownOn(all, scenes, n) {
    var _a;
    const screen = (_a = all.find((m) => m.n === n)) === null || _a === void 0 ? void 0 : _a.screen;
    if (!screen || screen.steers)
        return [];
    const held = holders(all, scenes);
    const acts = scenes.filter((s) => s.single && inputs(all, scenes, n, s.id).length).map((s) => s.id);
    // A single scene nobody has is an empty place: there is nothing to look at.
    const there = scenes.filter((s) => !s.single || held.has(s.id)).map((s) => s.id);
    const rest = there.filter((id) => !acts.includes(id) && (screen.shows === "all" || screen.shows.includes(id)));
    const some = new Set([...acts, ...rest].slice(0, MAX_PANES));
    return scenes.filter((s) => some.has(s.id)).map((s) => s.id);
}
/** The scene a screen has but nobody uses there, as on a television: a device that comes to steer takes it up. */
export function unused(all, scenes, n) {
    var _a, _b;
    var _c;
    const screen = (_a = all.find((m) => m.n === n)) === null || _a === void 0 ? void 0 : _a.screen;
    if (!screen || screen.used)
        return "";
    return (_c = (_b = screen.holds.find((h) => inputs(all, scenes, n, h.scene).join() === "here")) === null || _b === void 0 ? void 0 : _b.scene) !== null && _c !== void 0 ? _c : "";
}
/** Each scene's share of a screen of that shape, in percent, as the shell splits its own stage. */
export function split(count, shape) {
    return count ? arrange(count > 2 ? "grid" : shape < 1 ? "rows" : "cols", count, []).rects : [];
}
const FIELD = "webapps.screens";
const PART = /^[\w-]{0,64}$/;
/** Reads a link's way in, or null. */
export function wayIn(hash) {
    var _a;
    const [room = "", invite = "", key = "", of = "", scene = "", as = "", ...more] = ((_a = new URLSearchParams(hash.replace(/^#/, "")).get(FIELD)) !== null && _a !== void 0 ? _a : "").split("~");
    if (!room || as && as !== "steer" || more.length || ![room, invite, key].every((p) => PART.test(p)) || !/^\d{1,3}$/.test(of) || scene && !ID.test(scene))
        return null;
    return { room, invite, key, of: Number(of), scene, as: as === "steer" ? as : "" };
}
export const wayText = ({ room, invite, key, of, scene, as }) => FIELD + "=" + [room, invite, key, of, scene, ...(as ? [as] : [])].join("~");
/** Takes the way in out of this page's address, and leaves the rest of it. */
function takeWay() {
    const way = wayIn(location.hash);
    const rest = location.hash.slice(1).split("&").filter((part) => part && !part.startsWith(FIELD + "="));
    if (location.hash.includes(FIELD + "="))
        history.replaceState(history.state, "", location.pathname + location.search + (rest.length ? "#" + rest.join("&") : ""));
    return way;
}
const KEY = "webapps.screens";
function kept() {
    var _a;
    try {
        const k = record(JSON.parse((_a = sessionStorage.getItem(KEY)) !== null && _a !== void 0 ? _a : "null"));
        return [k["room"], k["invite"], k["key"], k["resume"]].every((v) => typeof v === "string") ? k : null;
    }
    catch (_b) {
        return null; // no storage, or something else's
    }
}
function keep(k) {
    try {
        if (k)
            sessionStorage.setItem(KEY, JSON.stringify(k));
        else
            sessionStorage.removeItem(KEY);
    }
    catch (_a) {
        // Without storage a page loaded again starts by itself.
    }
}
/** The choice last made on this device, in this app. */
const LAST = () => KEY + ".choice:" + location.pathname;
function last(choice) {
    var _a;
    try {
        if (choice)
            localStorage.setItem(LAST(), choice);
        return (_a = choice !== null && choice !== void 0 ? choice : localStorage.getItem(LAST())) !== null && _a !== void 0 ? _a : "";
    }
    catch (_b) {
        return ""; // without storage the next that is free is given
    }
}
/** Screens in one room, with the devices that steer them. */
const MOST = 16;
/** Seconds the place of one that is away is kept: who sends a link from a phone leaves the page for a while. */
const GRACE = 120;
/** The home round this page where anyone can open the app, or "" on the person's own devices. */
let home = null;
const publicHome = () => home !== null && home !== void 0 ? home : (home = fetch(location.href, { method: "HEAD", cache: "no-store" })
    .then((answer) => { var _a; return (_a = answer.headers.get("WebApps-Home")) !== null && _a !== void 0 ? _a : ""; }, () => { home = null; return ""; }));
export class Screens {
    constructor(o) {
        _Screens_instances.add(this);
        _Screens_o.set(this, void 0);
        _Screens_sheet.set(this, void 0);
        _Screens_scenes.set(this, []);
        _Screens_rooms.set(this, null);
        _Screens_opening.set(this, null);
        _Screens_way.set(this, null);
        _Screens_guest.set(this, false);
        /** It came by a link and has yet to say what this device is to be. */
        _Screens_asks.set(this, null);
        _Screens_cut.set(this, false);
        /** Goes up as this page leaves. */
        _Screens_turn.set(this, 0);
        /** A room of another of the person's devices, found without a code. */
        _Screens_near.set(this, "");
        _Screens_screen.set(this, void 0);
        _Screens_state.set(this, null);
        _Screens_sent.set(this, "");
        _Screens_drawn.set(this, "");
        _Screens_handlers.set(this, new Map());
        _Screens_resume.set(this, "");
        __classPrivateFieldSet(this, _Screens_o, o, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_check).call(this, o.scenes);
        if (o.choices && (o.choices.length > MOST_SCENES || !o.choices.every((c) => ID.test(c.id))))
            throw new RoomsError("invalid", "An app has up to 32 choices, each with an id of up to 24 of a-z, 0-9 and dashes.");
        __classPrivateFieldSet(this, _Screens_screen, { shows: [], holds: [], steers: null, shape: __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_shape).call(this), used: false }, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_openHere).call(this);
        __classPrivateFieldSet(this, _Screens_sheet, new Sheet(this, Object.assign(Object.assign({}, WORDS[language()]), o.words), o.button !== false), "f");
        addEventListener("resize", () => {
            if (!innerWidth || !innerHeight)
                return; // hidden, as a pane behind another: it is laid out once it shows
            __classPrivateFieldGet(this, _Screens_screen, "f").shape = __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_shape).call(this);
            __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        });
        const used = (e) => {
            if (__classPrivateFieldGet(this, _Screens_screen, "f").used || __classPrivateFieldGet(this, _Screens_sheet, "f").has(e))
                return;
            __classPrivateFieldGet(this, _Screens_screen, "f").used = true;
            __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        };
        for (const type of ["keydown", "pointerdown", "gamepadconnected"])
            addEventListener(type, used, { capture: true, passive: true });
    }
    /** As the page loads: along with whoever sent its link, or back to the room it was in. */
    async start() {
        const way = takeWay();
        const before = way ? null : kept();
        if (way) {
            __classPrivateFieldGet(this, _Screens_screen, "f").holds = [];
            __classPrivateFieldGet(this, _Screens_screen, "f").shows = [];
            __classPrivateFieldSet(this, _Screens_asks, way, "f");
            __classPrivateFieldSet(this, _Screens_guest, true, "f");
            __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
            if (!await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_join).call(this, way))
                __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this);
        }
        else if (before) {
            const screen = screenOf(before.screen);
            if (screen)
                __classPrivateFieldSet(this, _Screens_screen, Object.assign(Object.assign({}, screen), { shape: __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_shape).call(this) }), "f");
            // It was loaded again before it was said what it is to be.
            else
                __classPrivateFieldSet(this, _Screens_asks, Object.assign(Object.assign({}, before), { of: 0, scene: "", as: "" }), "f");
            __classPrivateFieldSet(this, _Screens_guest, before.guest, "f");
            if (!await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_join).call(this, before, before.resume) && !await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_join).call(this, before))
                __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this);
        }
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        void __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_announce).call(this);
        if (!this.n)
            void this.look();
    }
    /** Whether another of the person's devices has the app open for more. Among strangers only a link leads to anybody. */
    async look() {
        var _a;
        var _b;
        if (this.n || await publicHome())
            return;
        let rooms = null;
        let near = "";
        try {
            rooms = await connect();
            near = (_b = (_a = (await rooms.list()).find((r) => r.open && r.players > 0 && r.players < r.participants
                && record(r.meta)["screens"] === location.pathname)) === null || _a === void 0 ? void 0 : _a.room) !== null && _b !== void 0 ? _b : "";
        }
        catch (_c) {
            // Then there is nobody to be found.
        }
        rooms === null || rooms === void 0 ? void 0 : rooms.end();
        if (this.n || near === __classPrivateFieldGet(this, _Screens_near, "f"))
            return;
        __classPrivateFieldSet(this, _Screens_near, near, "f");
        __classPrivateFieldGet(this, _Screens_sheet, "f").draw();
    }
    // ---- What the app uses ----
    /** The scenes there are now. */
    get scenes() { return __classPrivateFieldGet(this, _Screens_scenes, "f"); }
    set scenes(scenes) {
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_check).call(this, scenes);
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    }
    /** This page's number among the screens, or 0 by itself. */
    get n() { var _a, _b; var _c; return (_c = (_b = (_a = __classPrivateFieldGet(this, _Screens_rooms, "f")) === null || _a === void 0 ? void 0 : _a.you) === null || _b === void 0 ? void 0 : _b.n) !== null && _c !== void 0 ? _c : 0; }
    /** Everyone there but this page. */
    get others() {
        var _a;
        var _b;
        return ((_b = (_a = __classPrivateFieldGet(this, _Screens_rooms, "f")) === null || _a === void 0 ? void 0 : _a.members) !== null && _b !== void 0 ? _b : []).filter((m) => m.n !== this.n)
            .map(({ n, connected, state }) => { var _a; return ({ n, connected, state: (_a = record(state)["app"]) !== null && _a !== void 0 ? _a : null }); });
    }
    /** The one page that decides where one has to, never a device that steers. Every page finds the same one. By itself it is this one. */
    get leading() {
        var _a;
        if (!((_a = __classPrivateFieldGet(this, _Screens_rooms, "f")) === null || _a === void 0 ? void 0 : _a.you))
            return true;
        const screens = this.all.filter((m) => m.connected && m.screen && !m.screen.steers).map((m) => m.n);
        return (screens.includes(__classPrivateFieldGet(this, _Screens_rooms, "f").leader) ? __classPrivateFieldGet(this, _Screens_rooms, "f").leader : screens[0]) === this.n;
    }
    on(type, fn) {
        var _a;
        const set = (_a = __classPrivateFieldGet(this, _Screens_handlers, "f").get(type)) !== null && _a !== void 0 ? _a : new Set();
        __classPrivateFieldGet(this, _Screens_handlers, "f").set(type, set.add(fn));
        return () => set.delete(fn);
    }
    /** To every other page there, or to one. It says whether it was sent. */
    send(data, to = "all") { return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_post).call(this, { app: data }, to); }
    /** From a device that steers, to the page of the screen it steers. */
    steer(data) {
        const to = screenAt(this.all, this.n);
        return !!__classPrivateFieldGet(this, _Screens_screen, "f").steers && !!to && __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_post).call(this, { steer: data }, to);
    }
    /** What the others hear of this page now and whoever joins later finds: at most 6 KiB of JSON. */
    state(data) {
        __classPrivateFieldSet(this, _Screens_state, data, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_tell).call(this);
    }
    /** Opens the sheet, and closes it. */
    open() { __classPrivateFieldGet(this, _Screens_sheet, "f").open(); }
    close() { if (!__classPrivateFieldGet(this, _Screens_asks, "f"))
        __classPrivateFieldGet(this, _Screens_sheet, "f").close(); }
    /** Whether the sheet's button is drawn. */
    get button() { return __classPrivateFieldGet(this, _Screens_sheet, "f").button; }
    set button(shown) { __classPrivateFieldGet(this, _Screens_sheet, "f").button = shown; }
    /** What this screen has first becomes another scene that is free, as when an app's places close up. */
    take(scene) {
        const [hold] = __classPrivateFieldGet(this, _Screens_screen, "f").holds;
        if (!hold || !this.free.includes(scene))
            return false;
        hold.scene = scene;
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        return true;
    }
    /** Picks one of the choices for a scene this device acts in, as the sheet does. The app calls it where it has a way of its own to pick. */
    choose(scene, choice) {
        var _a;
        const { holds, steers } = __classPrivateFieldGet(this, _Screens_screen, "f");
        if (!this.choices.some((c) => c.id === choice))
            return false;
        const own = (_a = holds.find((h) => h.scene === scene)) !== null && _a !== void 0 ? _a : ((steers === null || steers === void 0 ? void 0 : steers.scene) === scene && !steers.beside ? steers : null);
        if (own)
            own.choice = choice;
        // The scene is the other screen's: it is asked.
        else if ((steers === null || steers === void 0 ? void 0 : steers.scene) !== scene || !__classPrivateFieldGet(this, _Screens_instances, "m", _Screens_post).call(this, { choice }, screenAt(this.all, this.n)))
            return false;
        last(choice);
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        return true;
    }
    /** The sheet lies over the app, or no longer does. */
    over(open) { __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "sheet", { open }); }
    // ---- What the sheet shows and does ----
    /** Every screen, this one as it is now. */
    get all() {
        var _a;
        var _b;
        const { n } = this;
        const others = ((_b = (_a = __classPrivateFieldGet(this, _Screens_rooms, "f")) === null || _a === void 0 ? void 0 : _a.members) !== null && _b !== void 0 ? _b : []).filter((m) => m.n !== n)
            .map((m) => ({ n: m.n, connected: m.connected, screen: screenOf(record(m.state)["screen"]) }));
        return [...others, { n, connected: true, screen: __classPrivateFieldGet(this, _Screens_asks, "f") ? null : __classPrivateFieldGet(this, _Screens_screen, "f") }].sort((a, b) => a.n - b.n);
    }
    get screen() { return __classPrivateFieldGet(this, _Screens_screen, "f"); }
    get asks() { return __classPrivateFieldGet(this, _Screens_asks, "f") !== null; }
    /** It is on its way in, and has been told what to be: there is nothing to ask. */
    get comes() { var _a; return ((_a = __classPrivateFieldGet(this, _Screens_asks, "f")) === null || _a === void 0 ? void 0 : _a.as) === "steer" && !this.n; }
    get guest() { return __classPrivateFieldGet(this, _Screens_guest, "f"); }
    get cut() { return __classPrivateFieldGet(this, _Screens_cut, "f"); }
    /** Its app has controls for a device that steers, and there is a screen to steer. */
    get steers() {
        return !!__classPrivateFieldGet(this, _Screens_o, "f").steer && this.all.some((m) => m.n !== this.n && m.screen && !m.screen.steers);
    }
    /** Another of the person's devices has the app open, and this page could join it. */
    get near() { return !!__classPrivateFieldGet(this, _Screens_near, "f") && !this.n; }
    get watches() { return __classPrivateFieldGet(this, _Screens_o, "f").watch !== false || __classPrivateFieldGet(this, _Screens_scenes, "f").some((s) => !s.single); }
    get shares() { return __classPrivateFieldGet(this, _Screens_o, "f").share !== false; }
    /** There is room to look at one more scene here. */
    get fits() { return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_fits).call(this, shownOn(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n).length + 1); }
    /** Joins the one that is near, as a code would. */
    async come() {
        const way = { room: __classPrivateFieldGet(this, _Screens_near, "f"), invite: "", key: "", of: 0, scene: "", as: "" };
        __classPrivateFieldSet(this, _Screens_near, "", "f");
        if (!way.room || this.n)
            return;
        __classPrivateFieldGet(this, _Screens_screen, "f").holds = [];
        __classPrivateFieldGet(this, _Screens_screen, "f").shows = [];
        __classPrivateFieldSet(this, _Screens_asks, way, "f");
        __classPrivateFieldSet(this, _Screens_guest, true, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        if (!await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_join).call(this, way))
            __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this);
    }
    /** Its app draws controls for a device that steers. */
    get steerable() { return !!__classPrivateFieldGet(this, _Screens_o, "f").steer; }
    get free() { return freeScenes(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f")); }
    /** There is a place for one more: a single scene that is free, or any that all may use. */
    get room() { return this.free.length > 0 || __classPrivateFieldGet(this, _Screens_scenes, "f").some((s) => !s.single); }
    get choices() { var _a; return (_a = __classPrivateFieldGet(this, _Screens_o, "f").choices) !== null && _a !== void 0 ? _a : []; }
    /** The scenes this device acts in, each with something to pick. */
    get picks() {
        if (this.choices.length < 2 || __classPrivateFieldGet(this, _Screens_asks, "f"))
            return [];
        const picks = chosen(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"));
        const { holds, steers } = __classPrivateFieldGet(this, _Screens_screen, "f");
        return (steers ? [steers] : holds).map(({ scene }) => { var _a; return ({ scene, choice: (_a = picks.get(scene)) !== null && _a !== void 0 ? _a : "" }); }).filter((p) => p.choice);
    }
    /** The next choice that is free, one way or the other. */
    step(scene, way) {
        var _a;
        this.choose(scene, nextChoice(this.choices, (_a = chosen(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f")).get(scene)) !== null && _a !== void 0 ? _a : "", way, __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_taken).call(this, scene)));
    }
    /** This device is a screen of its own, or steers another. */
    be(what) {
        var _a;
        var _b;
        const way = __classPrivateFieldGet(this, _Screens_asks, "f");
        let wants = "";
        if (what === "steer") {
            const { all } = this;
            const screens = all.filter((m) => m.n !== this.n && m.screen && !m.screen.steers).map((m) => m.n);
            const of = way && screens.includes(way.of) ? way.of : screens[0];
            if (of === undefined)
                return;
            const named = (way === null || way === void 0 ? void 0 : way.scene) && inputs(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), of, way.scene).length ? way.scene : "";
            // The scene it had stays its own. One the link names is steered beside whoever has it.
            const idle = named || __classPrivateFieldGet(this, _Screens_screen, "f").holds.length ? "" : unused(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), of);
            const own = named || idle || ((_a = __classPrivateFieldGet(this, _Screens_screen, "f").holds[0]) === null || _a === void 0 ? void 0 : _a.scene) || this.free[0];
            const scene = own !== null && own !== void 0 ? own : shownOn(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), of)[0];
            if (!scene)
                return;
            const { choice = "" } = (_b = __classPrivateFieldGet(this, _Screens_screen, "f").holds[0]) !== null && _b !== void 0 ? _b : {};
            __classPrivateFieldGet(this, _Screens_screen, "f").steers = Object.assign({ scene, of, beside: !!named || !!idle || !own }, (choice && own ? { choice } : {}));
            __classPrivateFieldGet(this, _Screens_screen, "f").holds = [];
            // Whoever takes up a place nobody used brings what they picked last.
            if (idle && last() && !__classPrivateFieldGet(this, _Screens_instances, "m", _Screens_taken).call(this, scene).has(last()))
                wants = last();
        }
        else {
            const { steers } = __classPrivateFieldGet(this, _Screens_screen, "f");
            if (steers && !steers.beside && __classPrivateFieldGet(this, _Screens_scenes, "f").some((s) => s.id === steers.scene && s.single))
                __classPrivateFieldGet(this, _Screens_screen, "f").holds = [Object.assign(Object.assign({}, (steers.choice ? { choice: steers.choice } : {})), { scene: steers.scene, by: "here" })];
            __classPrivateFieldGet(this, _Screens_screen, "f").steers = null;
            if (!__classPrivateFieldGet(this, _Screens_screen, "f").holds.length)
                __classPrivateFieldGet(this, _Screens_screen, "f").shows = [];
            __classPrivateFieldSet(this, _Screens_asks, null, "f");
            __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_openHere).call(this);
        }
        __classPrivateFieldSet(this, _Screens_asks, null, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        if (wants && __classPrivateFieldGet(this, _Screens_screen, "f").steers)
            this.choose(__classPrivateFieldGet(this, _Screens_screen, "f").steers.scene, wants);
    }
    /** Shows a scene here beside its own, no longer shows it, or shows all. */
    show(id) {
        const s = __classPrivateFieldGet(this, _Screens_screen, "f");
        const now = shownOn(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n);
        if (id === "all")
            s.shows = s.shows === "all" ? [] : "all";
        else if (now.includes(id))
            s.shows = now.filter((one) => one !== id);
        else
            s.shows = [...now, id];
        // A screen shows something.
        if (!shownOn(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n).length)
            s.shows = now;
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    }
    /** One more acts here, with an input of its own. */
    add(by) {
        const [scene] = this.free;
        if (!scene || __classPrivateFieldGet(this, _Screens_screen, "f").holds.length >= MAX_PANES || by !== "here" && __classPrivateFieldGet(this, _Screens_screen, "f").holds.some((h) => h.by === by))
            return;
        let at = by;
        for (let i = 2; by === "here" && __classPrivateFieldGet(this, _Screens_screen, "f").holds.some((h) => h.by === at); i++)
            at = "here:" + i;
        __classPrivateFieldGet(this, _Screens_screen, "f").holds.push({ scene, by: at });
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    }
    /** What acts in a scene of this screen leaves it. */
    give(scene) {
        __classPrivateFieldGet(this, _Screens_screen, "f").holds = __classPrivateFieldGet(this, _Screens_screen, "f").holds.filter((h) => h.scene !== scene);
        if (!__classPrivateFieldGet(this, _Screens_screen, "f").holds.length && !__classPrivateFieldGet(this, _Screens_screen, "f").shows.length)
            __classPrivateFieldGet(this, _Screens_screen, "f").shows = "all";
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    }
    /** Where another device is to come, or null while there is no room for it: this page, without a query, which is this device's own. */
    link(scene = "", as = "") {
        const way = __classPrivateFieldGet(this, _Screens_way, "f");
        const of = screenAt(this.all, this.n);
        return way && this.n && of ? location.pathname + "#" + wayText(Object.assign(Object.assign({}, way), { of, scene, as })) : null;
    }
    /** Opens a room, if there is none yet. */
    together() {
        var _a;
        if (this.n)
            return Promise.resolve(true);
        return __classPrivateFieldSet(this, _Screens_opening, (_a = __classPrivateFieldGet(this, _Screens_opening, "f")) !== null && _a !== void 0 ? _a : __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_open).call(this).finally(() => { __classPrivateFieldSet(this, _Screens_opening, null, "f"); }), "f");
    }
    /** Out of the room, and by itself again. */
    leave() {
        var _a;
        const rooms = __classPrivateFieldGet(this, _Screens_rooms, "f");
        __classPrivateFieldSet(this, _Screens_rooms, __classPrivateFieldSet(this, _Screens_asks, null, "f"), "f");
        __classPrivateFieldSet(this, _Screens_turn, (_a = __classPrivateFieldGet(this, _Screens_turn, "f"), _a++, _a), "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this, true);
        void (rooms === null || rooms === void 0 ? void 0 : rooms.leave().catch(() => undefined).finally(() => rooms.end()));
    }
    /** What this page is to draw. */
    now() {
        var _a;
        const { all, n } = this;
        const { steers } = __classPrivateFieldGet(this, _Screens_screen, "f");
        if (__classPrivateFieldGet(this, _Screens_asks, "f") || steers)
            return { places: [], steers: __classPrivateFieldGet(this, _Screens_asks, "f") ? null : (_a = steers === null || steers === void 0 ? void 0 : steers.scene) !== null && _a !== void 0 ? _a : null };
        const shown = shownOn(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), n);
        // One that is only looked at goes where it would leave too little room.
        while (shown.length > 1 && !__classPrivateFieldGet(this, _Screens_instances, "m", _Screens_fits).call(this, shown.length)) {
            const last = shown.map((id) => inputs(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), n, id).length === 0).lastIndexOf(true);
            if (last < 0)
                break;
            shown.splice(last, 1);
        }
        // Whole pixels, with no gap where two places meet.
        const picks = chosen(all, __classPrivateFieldGet(this, _Screens_scenes, "f"));
        const px = (percent, of) => Math.round(percent * of / 100);
        return {
            steers: null,
            places: split(shown.length, innerWidth / Math.max(1, innerHeight)).map((r, i) => {
                var _a, _b;
                const scene = (_a = shown[i]) !== null && _a !== void 0 ? _a : "";
                const by = inputs(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), n, scene);
                const x = px(r.x, innerWidth), y = px(r.y, innerHeight);
                return { scene, x, y, width: px(r.x + r.w, innerWidth) - x, height: px(r.y + r.h, innerHeight) - y, acts: by.length > 0, by, choice: (_b = picks.get(scene)) !== null && _b !== void 0 ? _b : null };
            }),
        };
    }
}
_Screens_o = new WeakMap(), _Screens_sheet = new WeakMap(), _Screens_scenes = new WeakMap(), _Screens_rooms = new WeakMap(), _Screens_opening = new WeakMap(), _Screens_way = new WeakMap(), _Screens_guest = new WeakMap(), _Screens_asks = new WeakMap(), _Screens_cut = new WeakMap(), _Screens_turn = new WeakMap(), _Screens_near = new WeakMap(), _Screens_screen = new WeakMap(), _Screens_state = new WeakMap(), _Screens_sent = new WeakMap(), _Screens_drawn = new WeakMap(), _Screens_handlers = new WeakMap(), _Screens_resume = new WeakMap(), _Screens_instances = new WeakSet(), _Screens_announce = 
/** The home round a public page shows its own phones the controls of the app that is open: the way to these. */
async function _Screens_announce() {
    if (!__classPrivateFieldGet(this, _Screens_o, "f").steer || __classPrivateFieldGet(this, _Screens_guest, "f") || parent === window)
        return;
    const to = await publicHome();
    if (!to || !await this.together())
        return;
    const link = this.link("", "steer");
    if (link)
        parent.postMessage({ type: "webapps.controller", url: new URL(link, location.href).href }, to);
}, _Screens_check = function _Screens_check(scenes) {
    if (!scenes.length || scenes.length > MOST_SCENES || new Set(scenes.map((s) => s.id)).size !== scenes.length || !scenes.every((s) => ID.test(s.id)))
        throw new RoomsError("invalid", "An app has 1 to 32 scenes, each with an id of its own: up to 24 of a-z, 0-9 and dashes.");
    __classPrivateFieldSet(this, _Screens_scenes, scenes.map((s, i) => { var _a; return (Object.assign(Object.assign({}, s), { color: s.color && /^#[0-9a-f]{6}$/i.test(s.color) ? s.color : (_a = COLORS[i % COLORS.length]) !== null && _a !== void 0 ? _a : "#ffffff" })); }), "f");
}, _Screens_post = function _Screens_post(data, to) {
    var _a;
    if (!((_a = __classPrivateFieldGet(this, _Screens_rooms, "f")) === null || _a === void 0 ? void 0 : _a.you) || __classPrivateFieldGet(this, _Screens_cut, "f"))
        return false;
    try {
        __classPrivateFieldGet(this, _Screens_rooms, "f").send(data, { to });
        return true;
    }
    catch (_b) {
        return false; // between two connections
    }
}, _Screens_emit = function _Screens_emit(type, e) {
    var _a;
    for (const fn of (_a = __classPrivateFieldGet(this, _Screens_handlers, "f").get(type)) !== null && _a !== void 0 ? _a : []) {
        try {
            fn(e);
        }
        catch (err) {
            setTimeout(() => { throw err; }, 0);
        }
    }
}, _Screens_fits = function _Screens_fits(count) {
    const { least = 0 } = __classPrivateFieldGet(this, _Screens_o, "f");
    return split(count, innerWidth / Math.max(1, innerHeight)).every((r) => r.w * innerWidth >= least * 100 && r.h * innerHeight >= least * 100);
}, _Screens_taken = function _Screens_taken(scene) {
    return new Set([...chosen(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"))].filter(([id]) => id !== scene).map(([, choice]) => choice));
}, _Screens_openHere = function _Screens_openHere() {
    const [free] = this.free;
    __classPrivateFieldGet(this, _Screens_screen, "f").steers = null;
    if (free && !__classPrivateFieldGet(this, _Screens_screen, "f").holds.length)
        __classPrivateFieldGet(this, _Screens_screen, "f").holds = [{ scene: free, by: "here" }];
    const [first] = __classPrivateFieldGet(this, _Screens_scenes, "f");
    if (!__classPrivateFieldGet(this, _Screens_screen, "f").holds.length && !__classPrivateFieldGet(this, _Screens_screen, "f").shows.length && first)
        __classPrivateFieldGet(this, _Screens_screen, "f").shows = first.single ? "all" : [first.id];
}, _Screens_open = 
// ---- The room ----
async function _Screens_open() {
    let rooms = null;
    try {
        rooms = await connect();
        // The person's own devices find it and need no invite, which makes for a code that is easy to scan. Among strangers
        // the link alone leads there, and only who has it reads what is said.
        const open = !await publicHome();
        const { room, owner, invite, key = "" } = await rooms.open(Object.assign({ participants: MOST, observers: 1, grace: GRACE }, (open ? { open, listed: true, meta: { screens: location.pathname } } : { sealed: canSeal() })));
        return await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_enter).call(this, rooms, { room, owner }, { room, invite: open ? "" : invite, key });
    }
    catch (_a) {
        rooms === null || rooms === void 0 ? void 0 : rooms.end();
        return false;
    }
}, _Screens_join = async function _Screens_join({ room, invite, key }, resume = "") {
    let rooms = null;
    try {
        rooms = await connect();
        return await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_enter).call(this, rooms, Object.assign(Object.assign({ room }, (resume ? { resume } : invite ? { invite } : {})), (key ? { key } : {})), { room, invite, key });
    }
    catch (_a) {
        rooms === null || rooms === void 0 ? void 0 : rooms.end();
        return false;
    }
}, _Screens_enter = async function _Screens_enter(rooms, how, way) {
    const turn = __classPrivateFieldGet(this, _Screens_turn, "f");
    const { resume, you } = await rooms.join(how);
    // The person has chosen to go on by themselves meanwhile.
    if (turn !== __classPrivateFieldGet(this, _Screens_turn, "f")) {
        void rooms.leave().catch(() => undefined).finally(() => rooms.end());
        return true;
    }
    // With every place taken the room lets a page in only to look on.
    if (you.observer) {
        rooms.end();
        return false;
    }
    __classPrivateFieldSet(this, _Screens_rooms, rooms, "f");
    __classPrivateFieldSet(this, _Screens_way, way, "f");
    __classPrivateFieldSet(this, _Screens_cut, false, "f");
    __classPrivateFieldSet(this, _Screens_sent, "", "f");
    const ours = () => rooms === __classPrivateFieldGet(this, _Screens_rooms, "f");
    rooms.on("members", () => { if (ours())
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this); });
    rooms.on("state", () => { if (ours())
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this); });
    rooms.on("leader", () => { if (ours())
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this); });
    rooms.on("message", ({ from, data }) => { if (ours())
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_heard).call(this, from, record(data)); });
    rooms.on("connection", ({ connected, code }) => {
        if (!ours())
            return;
        __classPrivateFieldSet(this, _Screens_cut, !connected, "f");
        // This tab's place was taken by a copy of it, or the room refused what it sent.
        if (rooms.ended && (code === 4001 || code === 1008))
            return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_lost).call(this);
        if (connected)
            __classPrivateFieldSet(this, _Screens_sent, "", "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "connection", { connected });
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    });
    rooms.on("closed", () => { if (ours())
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_lost).call(this); });
    __classPrivateFieldSet(this, _Screens_resume, resume, "f");
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "connection", { connected: true });
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    return true;
}, _Screens_heard = function _Screens_heard(from, data) {
    if ("app" in data)
        return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "message", { from, data: data["app"] });
    // Which scene a device steers is what the room has of it, never what the message says.
    const scene = __classPrivateFieldGet(this, _Screens_scenes, "f").find((s) => inputs(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n, s.id).includes("device:" + from));
    const own = "choice" in data && this.choices.some((c) => c.id === data["choice"]) && __classPrivateFieldGet(this, _Screens_screen, "f").holds.find((h) => h.scene === (scene === null || scene === void 0 ? void 0 : scene.id));
    if (own) {
        own.choice = data["choice"];
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    }
    else if (scene && "steer" in data)
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "steer", { from, scene: scene.id, data: data["steer"] });
}, _Screens_lost = function _Screens_lost() {
    __classPrivateFieldSet(this, _Screens_rooms, null, "f");
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this);
    __classPrivateFieldGet(this, _Screens_sheet, "f").say("ended");
    void __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_announce).call(this);
}, _Screens_alone = function _Screens_alone(left = false) {
    var _a;
    const asked = __classPrivateFieldGet(this, _Screens_asks, "f") !== null;
    const was = this.n || __classPrivateFieldGet(this, _Screens_way, "f") !== null;
    (_a = __classPrivateFieldGet(this, _Screens_rooms, "f")) === null || _a === void 0 ? void 0 : _a.end();
    __classPrivateFieldSet(this, _Screens_rooms, __classPrivateFieldSet(this, _Screens_way, __classPrivateFieldSet(this, _Screens_asks, null, "f"), "f"), "f");
    __classPrivateFieldSet(this, _Screens_guest, __classPrivateFieldSet(this, _Screens_cut, false, "f"), "f");
    __classPrivateFieldGet(this, _Screens_screen, "f").holds = [];
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_openHere).call(this);
    keep(null);
    if (was)
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "connection", { connected: false, left });
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    if (asked)
        __classPrivateFieldGet(this, _Screens_sheet, "f").say("noRoom");
}, _Screens_settle = function _Screens_settle() {
    var _a, _b;
    var _c, _d, _e;
    const s = __classPrivateFieldGet(this, _Screens_screen, "f");
    if (__classPrivateFieldGet(this, _Screens_asks, "f")) {
        if (__classPrivateFieldGet(this, _Screens_asks, "f").as === "steer" && this.steers)
            this.be("steer");
        return;
    }
    const held = holders(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"));
    const lost = (id) => {
        const scene = __classPrivateFieldGet(this, _Screens_scenes, "f").find((one) => one.id === id);
        return !scene || !scene.single || held.get(id) !== this.n;
    };
    for (const hold of s.holds.filter((h) => lost(h.scene))) {
        const [next] = this.free;
        if (next)
            hold.scene = next;
        else
            s.holds = s.holds.filter((h) => h !== hold);
    }
    if (s.steers && !s.steers.beside && lost(s.steers.scene)) {
        const [next] = this.free;
        if (next)
            s.steers.scene = next;
        else
            s.steers = null;
    }
    // What it steers beside somebody has moved to another scene there.
    if (((_a = s.steers) === null || _a === void 0 ? void 0 : _a.beside) && __classPrivateFieldGet(this, _Screens_scenes, "f").some((one) => { var _a; return one.single && one.id === ((_a = s.steers) === null || _a === void 0 ? void 0 : _a.scene) && !held.has(one.id); })) {
        const at = s.steers.of;
        const [scene] = [...held].filter(([, n]) => n === at).map(([id]) => id);
        if (scene)
            s.steers.scene = scene;
    }
    // Every place is taken, and its app has nothing for who only looks on: the person says what this device is to be.
    if (!s.steers && !s.holds.length && this.n && !this.watches) {
        __classPrivateFieldSet(this, _Screens_asks, Object.assign(Object.assign({}, ((_c = __classPrivateFieldGet(this, _Screens_way, "f")) !== null && _c !== void 0 ? _c : { room: "", invite: "", key: "" })), { of: 0, scene: "", as: "" }), "f");
        return;
    }
    if (!s.steers && !shownOn(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n).length)
        s.shows = "all";
    // Whoever has a place has a choice from the start.
    const { choices } = this;
    for (const own of s.steers ? s.steers.beside ? [] : [s.steers] : s.holds) {
        if (!choices.length || choices.some((c) => c.id === own.choice))
            continue;
        const taken = __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_taken).call(this, own.scene);
        own.choice = (_e = (_d = [last(), ...choices.map((c) => c.id)].find((id) => choices.some((c) => c.id === id) && !taken.has(id))) !== null && _d !== void 0 ? _d : (_b = choices[__classPrivateFieldGet(this, _Screens_scenes, "f").findIndex((one) => one.id === own.scene) % choices.length]) === null || _b === void 0 ? void 0 : _b.id) !== null && _e !== void 0 ? _e : "";
    }
}, _Screens_tell = function _Screens_tell() {
    const rooms = __classPrivateFieldGet(this, _Screens_rooms, "f");
    if (!(rooms === null || rooms === void 0 ? void 0 : rooms.you))
        return;
    if (__classPrivateFieldGet(this, _Screens_way, "f"))
        keep(Object.assign(Object.assign({}, __classPrivateFieldGet(this, _Screens_way, "f")), { resume: __classPrivateFieldGet(this, _Screens_resume, "f"), guest: __classPrivateFieldGet(this, _Screens_guest, "f"), screen: __classPrivateFieldGet(this, _Screens_asks, "f") ? null : __classPrivateFieldGet(this, _Screens_screen, "f") }));
    const now = { screen: __classPrivateFieldGet(this, _Screens_asks, "f") ? null : __classPrivateFieldGet(this, _Screens_screen, "f"), app: __classPrivateFieldGet(this, _Screens_state, "f") };
    const text = JSON.stringify(now);
    if (__classPrivateFieldGet(this, _Screens_cut, "f") || text === __classPrivateFieldGet(this, _Screens_sent, "f"))
        return;
    try {
        rooms.state(now);
        __classPrivateFieldSet(this, _Screens_sent, text, "f");
    }
    catch (_a) {
        // Between two connections: it is told again once there is one.
    }
}, _Screens_changed = function _Screens_changed() {
    var _a;
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_settle).call(this);
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_tell).call(this);
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "members", { members: this.others });
    const now = this.now();
    const text = JSON.stringify(now);
    if (text !== __classPrivateFieldGet(this, _Screens_drawn, "f")) {
        __classPrivateFieldSet(this, _Screens_drawn, text, "f");
        __classPrivateFieldGet(this, _Screens_o, "f").draw(now);
    }
    (_a = __classPrivateFieldGet(this, _Screens_sheet, "f")) === null || _a === void 0 ? void 0 : _a.draw();
}, _Screens_shape = function _Screens_shape() { return Math.round(innerWidth / Math.max(1, innerHeight) * 100) / 100; };
/** Shows the app's scenes on this screen, and on the others the person brings. */
export async function openScreens(o) {
    const screens = new Screens(o);
    await screens.start();
    return screens;
}
// ---- The sheet: the same in every app ----
/** The browser's first language the sheet has words for. */
function language() {
    const first = navigator.languages.map((l) => l.slice(0, 2).toLowerCase()).find((l) => ["en", "nb", "nn", "no"].includes(l));
    return first === undefined || first === "en" ? "en" : "nb";
}
const ICONS = {
    here: "M3 5h18v11H3zM9 20h6M12 16v4",
    pad: "M7 7h10c3 0 4 4 4 7s-3 4-5 1l-1-1H9l-1 1c-2 3-5 2-5-1s1-7 4-7zM8 10v2M7 11h2M16 11h.01",
    device: "M8 2h8a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM11 19h2",
    look: "M2 12s4-6.5 10-6.5S22 12 22 12s-4 6.5-10 6.5S2 12 2 12zM12 9.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5z",
    add: "M12 5v14M5 12h14",
    before: "M14.5 6L8.500 12l6 6",
    after: "M9.500 6l6 6-6 6",
    close: "M6 6l12 12M18 6L6 18",
    screens: "M3 5h12v9H3zM17 9h4v11h-6v-4M7 18h5",
};
const STYLE = `:host{all:initial}
*{box-sizing:border-box}
.open,dialog{font:500 15px/1.35 system-ui,-apple-system,"Segoe UI",sans-serif;color:#fff;-webkit-text-size-adjust:100%}
button{font:inherit;color:inherit;border:0;background:none;padding:0;cursor:pointer;touch-action:manipulation}
h2,p{margin:0;font:inherit}
[hidden]{display:none!important}
:focus-visible{outline:2px solid #fff;outline-offset:2px}
svg{width:18px;height:18px;flex:none;fill:none;stroke:currentColor;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round}
.open{position:fixed;z-index:2147483647;top:max(10px,env(safe-area-inset-top));right:max(10px,env(safe-area-inset-right));display:flex;align-items:center;gap:5px;min-width:44px;min-height:44px;justify-content:center;padding:0 13px;border-radius:99px;background:rgba(12,14,18,.62)}
.open:hover{background:rgba(12,14,18,.82)}
.open i{width:10px;height:10px;border-radius:50%;background:var(--c)}
dialog{position:fixed;top:0;right:0;bottom:0;left:0;margin:auto;padding:0;border:0;width:min(660px,calc(100vw - 32px));height:fit-content;max-height:calc(100vh - 24px);border-radius:22px;background:#16181e;box-shadow:0 18px 60px rgba(0,0,0,.4);overflow:hidden;flex-direction:column;gap:18px;padding:18px 22px 20px}
dialog[open]{display:flex}
@supports (height:100dvh){dialog{max-height:calc(100dvh - 24px)}}
dialog::backdrop{background:rgba(12,14,18,.42)}
dialog>*{flex:none}
.head{display:flex;align-items:center;gap:10px;min-height:26px}
h2{font-size:18px;font-weight:650}
.pick{display:flex;min-width:220px;align-items:center;justify-content:space-between;gap:4px;border-radius:12px;background:#262931}
.pick button{width:44px;height:44px;display:grid;place-items:center;flex:none;border-radius:12px}
.pick button:hover{background:#343843}
.pick>span{display:flex;align-items:center;justify-content:center;gap:8px;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pick img{height:32px;max-width:64px;object-fit:contain}
.dim{color:#a9afba;font-size:14px}
.x{margin:-10px -12px -10px auto;width:44px;height:44px;display:grid;place-items:center;border-radius:50%}
.x:hover,.opt:hover{background:rgba(255,255,255,.1)}
.body{flex:0 1 auto;min-height:0;overflow:auto;display:flex;gap:26px;align-items:flex-start;margin:-4px;padding:4px}
.screens{flex:1;min-width:0;display:flex;flex-wrap:wrap;gap:16px;align-items:flex-start}
.screen{display:flex;flex-direction:column;gap:9px;max-width:100%}
.mini{position:relative;border-radius:10px;overflow:hidden;background:#0c0e12}
.slot{position:absolute;display:flex;align-items:center;justify-content:center;gap:7px;background:#1f222a;border:1px solid #0c0e12;isolation:isolate}
.slot::before{content:"";position:absolute;z-index:-1;top:0;right:0;bottom:0;left:0;background:var(--c);opacity:.26}
.slot.far::before{opacity:.09}
button.slot:hover::before{opacity:.42}
button.slot:focus-visible{outline-offset:-3px}
.n{display:inline-grid;place-items:center;flex:none;min-width:24px;height:24px;padding:0 4px;border-radius:99px;background:var(--c);color:var(--t);font-weight:700;font-size:13px}
.wide{display:flex;align-items:center;justify-content:center;gap:7px;min-height:44px;padding:0 12px;border-radius:12px;background:#262931}
.wide:hover{background:#343843}
.seg{display:flex;flex-wrap:wrap;gap:3px;padding:3px;border-radius:12px;background:#262931}
.seg button{flex:1;display:flex;align-items:center;justify-content:center;gap:7px;min-width:42px;min-height:40px;padding:0 9px;border-radius:9px;color:#c3c8d1;font-size:14px}
.seg button:hover{background:#343843}
.seg button[aria-pressed=true]{background:#fff;color:#0c0e12}
.seg button[aria-pressed=false] .n{opacity:.45}
.join{width:132px;flex:none;display:flex;flex-direction:column;gap:10px;text-align:center}
.join .code{display:block;width:132px;height:132px;border-radius:12px;overflow:hidden;background:#fff}
.code img{display:block;width:100%;height:100%}
.none{display:grid;place-items:center;min-height:132px;padding:10px;border-radius:12px;background:#1f222a;color:#c3c8d1;font-size:14px}
.go{min-height:48px;border-radius:14px;background:#fff;color:#0c0e12;font-weight:650;font-size:16px}
.go:hover{background:#e4e7ec}
.way{display:flex;align-items:center;gap:14px;width:100%;min-height:84px;padding:12px 16px;border-radius:16px;text-align:left;background:#262931}
.way:hover{background:#343843}
.way svg{width:34px;height:34px;stroke-width:1.4}
.way b{display:block;font-size:17px;font-weight:650}
.opt{display:flex;align-items:center;gap:12px;width:100%;min-height:48px;padding:0 12px;border-radius:11px;text-align:left}
.list{display:flex;flex-direction:column;gap:4px}
.ask{display:flex;flex-direction:column;gap:12px}
.big{display:block;margin:auto;width:min(74vh,100%);aspect-ratio:1;border-radius:14px;overflow:hidden;background:#fff}
.big img{display:block;width:100%;height:100%}
input{width:100%;min-height:40px;padding:0 8px;border:1px solid #555b68;border-radius:9px;background:#0c0e12;color:#fff;font:inherit;font-size:16px}
@media (max-width:560px){
dialog{width:100vw;max-width:100vw;margin:auto 0 0;border-radius:22px 22px 0 0;padding:16px 18px max(18px,env(safe-area-inset-bottom))}
.body{flex-direction:column;align-items:stretch;gap:18px}
.screens{justify-content:center}.screen.me{align-items:center}
.join{width:auto;flex-direction:row;align-items:center;text-align:left}
.join .code{width:104px;height:104px;flex:none}.join>div:last-child{flex:1;display:flex;flex-direction:column;gap:10px}
.none{min-height:64px;flex:1}
}
@media (min-width:561px){.join>div:last-child{display:flex;flex-direction:column;gap:10px}}
@media (forced-colors:active){dialog,button,.none{border:1px solid}.n,.open i{forced-color-adjust:none}.seg button[aria-pressed=true]{background:Highlight;color:HighlightText;forced-color-adjust:none}}`;
function el(tag, attrs = {}, ...children) {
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
function picture(name) {
    const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
    svg.setAttribute("viewBox", "0 0 24 24");
    svg.setAttribute("aria-hidden", "true");
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("d", ICONS[name]);
    svg.append(path);
    return svg;
}
/** A scene's colour, and the ink that is read on it. */
function paint({ color = "#ffffff" }) {
    const [r = 0, g = 0, b = 0] = [1, 3, 5].map((i) => parseInt(color.slice(i, i + 2), 16));
    return `--c:${color};--t:${r * 0.3 + g * 0.59 + b * 0.11 > 120 ? "#0c0e12" : "#ffffff"}`;
}
class Sheet {
    constructor(screens, words, button) {
        _Sheet_instances.add(this);
        _Sheet_s.set(this, void 0);
        _Sheet_w.set(this, void 0);
        _Sheet_root.set(this, void 0);
        _Sheet_button.set(this, void 0);
        _Sheet_dialog.set(this, void 0);
        _Sheet_status.set(this, el("p", { role: "status", class: "dim", hidden: true }));
        _Sheet_pop.set(this, null);
        _Sheet_failed.set(this, false);
        _Sheet_link.set(this, null);
        _Sheet_typed.set(this, false);
        _Sheet_offered.set(this, "");
        _Sheet_stop.set(this, null);
        _Sheet_note.set(this, "");
        _Sheet_pads.set(this, new Map());
        _Sheet_polling.set(this, 0);
        /** The person chose to go on by themselves, though there is another screen. */
        _Sheet_apart.set(this, false);
        _Sheet_told.set(this, false);
        __classPrivateFieldSet(this, _Sheet_s, screens, "f");
        __classPrivateFieldSet(this, _Sheet_w, words, "f");
        const host = document.createElement("webapps-screens");
        __classPrivateFieldSet(this, _Sheet_root, host.attachShadow({ mode: "closed" }), "f");
        __classPrivateFieldSet(this, _Sheet_button, el("button", { class: "open", type: "button", "aria-haspopup": "dialog", hidden: !button, click: () => this.open() }), "f");
        __classPrivateFieldSet(this, _Sheet_dialog, el("dialog", { "aria-label": words.title }), "f");
        // Escape, and a phone's Back, close what is on top.
        __classPrivateFieldGet(this, _Sheet_dialog, "f").addEventListener("cancel", (e) => {
            e.preventDefault();
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_back).call(this);
        });
        // A browser may close it all the same when Escape is pressed twice.
        __classPrivateFieldGet(this, _Sheet_dialog, "f").addEventListener("close", () => {
            __classPrivateFieldSet(this, _Sheet_pop, null, "f");
            this.draw();
        });
        __classPrivateFieldGet(this, _Sheet_dialog, "f").addEventListener("click", (e) => { if (e.target === __classPrivateFieldGet(this, _Sheet_dialog, "f") && __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_outside).call(this, e))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_back).call(this); });
        __classPrivateFieldGet(this, _Sheet_dialog, "f").addEventListener("keydown", (e) => {
            // The app under it hears none of what is typed here.
            e.stopPropagation();
            const way = { ArrowRight: [1, 0], ArrowLeft: [-1, 0], ArrowDown: [0, 1], ArrowUp: [0, -1] }[e.key];
            if (!way || e.target.tagName === "INPUT")
                return;
            e.preventDefault();
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, ...way);
        });
        __classPrivateFieldGet(this, _Sheet_root, "f").append(el("style", {}, STYLE), __classPrivateFieldGet(this, _Sheet_button, "f"), __classPrivateFieldGet(this, _Sheet_dialog, "f"));
        document.documentElement.append(host);
    }
    get button() { return !__classPrivateFieldGet(this, _Sheet_button, "f").hidden; }
    set button(shown) { __classPrivateFieldGet(this, _Sheet_button, "f").hidden = !shown; }
    /** Whether something happened in the sheet or on its button, and not in the app. */
    has(e) { return e.composedPath().includes(__classPrivateFieldGet(this, _Sheet_root, "f").host); }
    open() {
        __classPrivateFieldSet(this, _Sheet_note, "", "f");
        __classPrivateFieldSet(this, _Sheet_pop, null, "f");
        if (!__classPrivateFieldGet(this, _Sheet_dialog, "f").open)
            __classPrivateFieldGet(this, _Sheet_dialog, "f").showModal();
        void __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_gather).call(this);
        this.draw();
        __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_focus).call(this, ".go");
        __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_poll).call(this);
    }
    say(note) {
        __classPrivateFieldSet(this, _Sheet_note, note, "f");
        if (!__classPrivateFieldGet(this, _Sheet_dialog, "f").open)
            __classPrivateFieldGet(this, _Sheet_dialog, "f").showModal();
        this.draw();
        __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_poll).call(this);
    }
    close() {
        __classPrivateFieldSet(this, _Sheet_pop, null, "f");
        __classPrivateFieldSet(this, _Sheet_note, "", "f");
        __classPrivateFieldGet(this, _Sheet_dialog, "f").close();
        this.draw();
    }
    draw() {
        var _a;
        var _b;
        const { all, scenes } = __classPrivateFieldGet(this, _Sheet_s, "f");
        const w = __classPrivateFieldGet(this, _Sheet_w, "f");
        const held = scenes.filter((s) => s.single && holders(all, scenes).has(s.id));
        const others = all.filter((m) => m.n !== __classPrivateFieldGet(this, _Sheet_s, "f").n && m.screen && !m.screen.steers).length;
        // The button has a dot for each place that is taken, or else for each screen there is.
        const joins = __classPrivateFieldGet(this, _Sheet_s, "f").near && !__classPrivateFieldGet(this, _Sheet_apart, "f");
        const dots = joins ? [el("span", {}, w.join)] : held.length > 1 ? held.map((s) => el("i", { style: paint(s) })) : others && !held.length ? [el("span", {}, String(others + 1))] : [];
        __classPrivateFieldGet(this, _Sheet_button, "f").setAttribute("aria-label", joins ? w.join : w.title + (dots.length ? ": " + (held.length || others + 1) : ""));
        __classPrivateFieldGet(this, _Sheet_button, "f").replaceChildren(picture("screens"), ...dots);
        if (__classPrivateFieldGet(this, _Sheet_s, "f").asks && !__classPrivateFieldGet(this, _Sheet_s, "f").comes && !__classPrivateFieldGet(this, _Sheet_dialog, "f").open)
            __classPrivateFieldGet(this, _Sheet_dialog, "f").showModal(), __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_poll).call(this);
        __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_offer).call(this);
        if (__classPrivateFieldGet(this, _Sheet_told, "f") !== __classPrivateFieldGet(this, _Sheet_dialog, "f").open)
            __classPrivateFieldGet(this, _Sheet_s, "f").over(__classPrivateFieldSet(this, _Sheet_told, __classPrivateFieldGet(this, _Sheet_dialog, "f").open, "f"));
        if (!__classPrivateFieldGet(this, _Sheet_dialog, "f").open)
            return;
        const note = __classPrivateFieldGet(this, _Sheet_note, "f") ? w[__classPrivateFieldGet(this, _Sheet_note, "f")] : __classPrivateFieldGet(this, _Sheet_s, "f").cut ? w.cut : "";
        __classPrivateFieldGet(this, _Sheet_status, "f").hidden = !note;
        if (__classPrivateFieldGet(this, _Sheet_status, "f").textContent !== note)
            __classPrivateFieldGet(this, _Sheet_status, "f").textContent = note;
        const at = (_a = __classPrivateFieldGet(this, _Sheet_root, "f").activeElement) === null || _a === void 0 ? void 0 : _a.dataset["k"];
        const inPop = (_b = __classPrivateFieldGet(this, _Sheet_dialog, "f").dataset["pop"]) !== null && _b !== void 0 ? _b : "";
        __classPrivateFieldGet(this, _Sheet_dialog, "f").dataset["pop"] = __classPrivateFieldGet(this, _Sheet_pop, "f") ? JSON.stringify(__classPrivateFieldGet(this, _Sheet_pop, "f")) : __classPrivateFieldGet(this, _Sheet_s, "f").asks ? "asks" : "";
        __classPrivateFieldGet(this, _Sheet_dialog, "f").replaceChildren(...(__classPrivateFieldGet(this, _Sheet_s, "f").asks ? __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_asking).call(this) : __classPrivateFieldGet(this, _Sheet_pop, "f") ? __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_popped).call(this, __classPrivateFieldGet(this, _Sheet_pop, "f")) : __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_whole).call(this)));
        const same = at && inPop === __classPrivateFieldGet(this, _Sheet_dialog, "f").dataset["pop"] ? [...__classPrivateFieldGet(this, _Sheet_dialog, "f").querySelectorAll("[data-k]")].find((e) => e.dataset["k"] === at) : null;
        if (same)
            same.focus({ preventScroll: true });
        else if (!__classPrivateFieldGet(this, _Sheet_root, "f").activeElement || __classPrivateFieldGet(this, _Sheet_root, "f").activeElement === __classPrivateFieldGet(this, _Sheet_dialog, "f"))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_focus).call(this, __classPrivateFieldGet(this, _Sheet_pop, "f") || __classPrivateFieldGet(this, _Sheet_s, "f").asks ? ".way,.opt,.big" : ".go");
    }
}
_Sheet_s = new WeakMap(), _Sheet_w = new WeakMap(), _Sheet_root = new WeakMap(), _Sheet_button = new WeakMap(), _Sheet_dialog = new WeakMap(), _Sheet_status = new WeakMap(), _Sheet_pop = new WeakMap(), _Sheet_failed = new WeakMap(), _Sheet_link = new WeakMap(), _Sheet_typed = new WeakMap(), _Sheet_offered = new WeakMap(), _Sheet_stop = new WeakMap(), _Sheet_note = new WeakMap(), _Sheet_pads = new WeakMap(), _Sheet_polling = new WeakMap(), _Sheet_apart = new WeakMap(), _Sheet_told = new WeakMap(), _Sheet_instances = new WeakSet(), _Sheet_gather = async function _Sheet_gather() {
    __classPrivateFieldSet(this, _Sheet_failed, false, "f");
    if (!__classPrivateFieldGet(this, _Sheet_s, "f").n && !__classPrivateFieldGet(this, _Sheet_apart, "f")) {
        await __classPrivateFieldGet(this, _Sheet_s, "f").look();
        if (__classPrivateFieldGet(this, _Sheet_s, "f").near && __classPrivateFieldGet(this, _Sheet_dialog, "f").open)
            return __classPrivateFieldGet(this, _Sheet_s, "f").come();
    }
    __classPrivateFieldSet(this, _Sheet_failed, !await __classPrivateFieldGet(this, _Sheet_s, "f").together(), "f");
    this.draw();
}, _Sheet_back = function _Sheet_back() {
    if (__classPrivateFieldGet(this, _Sheet_pop, "f"))
        __classPrivateFieldSet(this, _Sheet_pop, null, "f");
    else if (__classPrivateFieldGet(this, _Sheet_s, "f").asks)
        return; // it has to be something
    else
        return this.close();
    this.draw();
}, _Sheet_outside = function _Sheet_outside({ clientX: x, clientY: y }) {
    const r = __classPrivateFieldGet(this, _Sheet_dialog, "f").getBoundingClientRect();
    return x < r.left || x > r.right || y < r.top || y > r.bottom;
}, _Sheet_focus = function _Sheet_focus(to) { var _a; (_a = __classPrivateFieldGet(this, _Sheet_dialog, "f").querySelector(to)) === null || _a === void 0 ? void 0 : _a.focus({ preventScroll: true }); }, _Sheet_move = function _Sheet_move(dx, dy) {
    var _a;
    const all = [...__classPrivateFieldGet(this, _Sheet_dialog, "f").querySelectorAll("button")];
    const from = __classPrivateFieldGet(this, _Sheet_root, "f").activeElement;
    const middle = (e) => {
        const r = e.getBoundingClientRect();
        return [r.x + r.width / 2, r.y + r.height / 2];
    };
    if (!from || !all.includes(from))
        return (_a = all[0]) === null || _a === void 0 ? void 0 : _a.focus();
    const [x, y] = middle(from);
    let best = null, least = Infinity;
    for (const one of all) {
        const [a, b] = middle(one);
        const ahead = (a - x) * dx + (b - y) * dy;
        const cost = ahead + 2 * (Math.abs((a - x) * dy) + Math.abs((b - y) * dx));
        if (one !== from && ahead > 4 && cost < least)
            [best, least] = [one, cost];
    }
    best === null || best === void 0 ? void 0 : best.focus();
}, _Sheet_poll = function _Sheet_poll() {
    var _a, _b;
    var _c;
    cancelAnimationFrame(__classPrivateFieldGet(this, _Sheet_polling, "f"));
    if (!__classPrivateFieldGet(this, _Sheet_dialog, "f").open)
        return __classPrivateFieldGet(this, _Sheet_pads, "f").clear();
    for (const pad of (_c = (_a = navigator.getGamepads) === null || _a === void 0 ? void 0 : _a.call(navigator)) !== null && _c !== void 0 ? _c : []) {
        if (!pad)
            continue;
        const pressed = (i) => { var _a; var _b; return (_b = (_a = pad.buttons[i]) === null || _a === void 0 ? void 0 : _a.pressed) !== null && _b !== void 0 ? _b : false; };
        const any = pad.buttons.some((b) => b.pressed);
        const before = __classPrivateFieldGet(this, _Sheet_pads, "f").get(pad.index);
        __classPrivateFieldGet(this, _Sheet_pads, "f").set(pad.index, any);
        if (!any || before !== false)
            continue; // held since before the sheet opened, or since the last look
        if (__classPrivateFieldGet(this, _Sheet_pop, "f") === "add") {
            if (__classPrivateFieldGet(this, _Sheet_s, "f").screen.holds.some((h) => h.by === "pad:" + pad.index))
                continue;
            __classPrivateFieldSet(this, _Sheet_pop, null, "f");
            __classPrivateFieldGet(this, _Sheet_s, "f").add("pad:" + pad.index);
        }
        else if (pressed(12))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, 0, -1);
        else if (pressed(13))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, 0, 1);
        else if (pressed(14))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, -1, 0);
        else if (pressed(15))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_move).call(this, 1, 0);
        else if (pressed(1))
            __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_back).call(this);
        else if (pressed(0))
            (_b = __classPrivateFieldGet(this, _Sheet_root, "f").activeElement) === null || _b === void 0 ? void 0 : _b.click();
    }
    __classPrivateFieldSet(this, _Sheet_polling, requestAnimationFrame(() => __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_poll).call(this)), "f");
}, _Sheet_scene = function _Sheet_scene(id) { var _a; return (_a = __classPrivateFieldGet(this, _Sheet_s, "f").scenes.find((s) => s.id === id)) !== null && _a !== void 0 ? _a : { id, mark: "?", name: id }; }, _Sheet_mark = function _Sheet_mark(scene) { return el("span", { class: "n", style: paint(scene) }, scene.mark.slice(0, 2)); }, _Sheet_offer = function _Sheet_offer() {
    var _a;
    var _b;
    const scene = typeof __classPrivateFieldGet(this, _Sheet_pop, "f") === "object" && __classPrivateFieldGet(this, _Sheet_pop, "f") ? __classPrivateFieldGet(this, _Sheet_pop, "f").scene : "";
    const href = __classPrivateFieldGet(this, _Sheet_dialog, "f").open && !__classPrivateFieldGet(this, _Sheet_s, "f").asks ? (_b = __classPrivateFieldGet(this, _Sheet_s, "f").link(scene)) !== null && _b !== void 0 ? _b : "" : "";
    if (href === __classPrivateFieldGet(this, _Sheet_offered, "f"))
        return;
    (_a = __classPrivateFieldGet(this, _Sheet_stop, "f")) === null || _a === void 0 ? void 0 : _a.call(this);
    __classPrivateFieldSet(this, _Sheet_stop, null, "f");
    __classPrivateFieldSet(this, _Sheet_offered, href, "f");
    __classPrivateFieldSet(this, _Sheet_link, null, "f");
    __classPrivateFieldSet(this, _Sheet_typed, false, "f");
    if (href)
        __classPrivateFieldSet(this, _Sheet_stop, offer(href, (link) => {
            if (href !== __classPrivateFieldGet(this, _Sheet_offered, "f"))
                return;
            __classPrivateFieldSet(this, _Sheet_link, link, "f");
            this.draw();
        }), "f");
}, _Sheet_share = function _Sheet_share() {
    const url = __classPrivateFieldGet(this, _Sheet_link, "f");
    if (!url)
        return;
    const copy = async () => {
        try {
            await navigator.clipboard.writeText(url);
            __classPrivateFieldSet(this, _Sheet_note, "copied", "f");
        }
        catch (_a) {
            __classPrivateFieldSet(this, _Sheet_typed, true, "f"); // to be copied by hand
        }
        this.draw();
    };
    if (typeof navigator.share === "function" && navigator.maxTouchPoints > 0) {
        navigator.share({ url }).catch((err) => { if (!(err instanceof DOMException && err.name === "AbortError"))
            void copy(); });
    }
    else
        void copy();
}, _Sheet_head = function _Sheet_head(title, extra) {
    return el("div", { class: "head" }, el("h2", {}, title), extra && el("span", { class: "dim" }, extra), !__classPrivateFieldGet(this, _Sheet_s, "f").asks && el("button", { class: "x", type: "button", "data-k": "close", "aria-label": __classPrivateFieldGet(this, _Sheet_w, "f").close, click: () => __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_back).call(this) }, picture("close")));
}, _Sheet_asking = function _Sheet_asking() {
    const w = __classPrivateFieldGet(this, _Sheet_w, "f");
    const way = (what, art, name, about) => el("button", { class: "way", type: "button", "data-k": what, click: () => {
            __classPrivateFieldGet(this, _Sheet_s, "f").be(what);
            if (!__classPrivateFieldGet(this, _Sheet_s, "f").asks)
                this.close();
        } }, picture(art), el("span", {}, el("b", {}, name), el("span", { class: "dim" }, about)));
    const { room } = __classPrivateFieldGet(this, _Sheet_s, "f");
    const steer = __classPrivateFieldGet(this, _Sheet_s, "f").steers && room && way("steer", "device", w.steer, w.steerAbout);
    const here = room ? way("here", "here", w.here, w.hereAbout) : __classPrivateFieldGet(this, _Sheet_s, "f").watches && way("here", "look", w.watch, w.watchAbout);
    // A small one beside another screen is most often its remote. Small is the room this page has, not the device:
    // it may be one pane of several, which no page is told.
    const small = Math.min(innerWidth, innerHeight) < 600;
    const waits = !__classPrivateFieldGet(this, _Sheet_s, "f").n;
    return [__classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_head).call(this, document.title || w.join, room && __classPrivateFieldGet(this, _Sheet_s, "f").free[0] ? __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_scene).call(this, __classPrivateFieldGet(this, _Sheet_s, "f").free[0]).name : ""), __classPrivateFieldGet(this, _Sheet_status, "f"),
        waits ? el("p", { class: "dim" }, "…") : el("div", { class: "ask" }, ...(small ? [steer, here] : [here, steer]).filter((one) => !!one), !here && el("p", { class: "none", style: "min-height:84px" }, w.full), el("button", { class: "wide", type: "button", "data-k": "alone", click: () => {
                __classPrivateFieldSet(this, _Sheet_apart, true, "f");
                __classPrivateFieldGet(this, _Sheet_s, "f").leave();
                this.close();
            } }, w.alone))];
}, _Sheet_popped = function _Sheet_popped(pop) {
    const w = __classPrivateFieldGet(this, _Sheet_w, "f");
    if (pop === "code")
        return [__classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_head).call(this, w.scan), __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_code).call(this, true)];
    const option = (key, art, text, does) => el("button", { class: "opt", type: "button", "data-k": key, click: () => {
            __classPrivateFieldSet(this, _Sheet_pop, null, "f");
            does();
            this.draw();
        } }, picture(art), text);
    if (pop === "add") {
        const [free] = __classPrivateFieldGet(this, _Sheet_s, "f").free;
        if (!free)
            return __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_whole).call(this);
        return [__classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_head).call(this, __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_scene).call(this, free).name), __classPrivateFieldGet(this, _Sheet_status, "f"), el("div", { class: "list" }, el("p", { class: "opt" }, picture("pad"), w.addPad), option("device", "device", w.addDevice, () => { __classPrivateFieldSet(this, _Sheet_pop, "code", "f"); }), __classPrivateFieldGet(this, _Sheet_s, "f").shares && option("here", "here", w.addHere, () => __classPrivateFieldGet(this, _Sheet_s, "f").add("here")))];
    }
    const scene = __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_scene).call(this, pop.scene);
    const last = __classPrivateFieldGet(this, _Sheet_s, "f").screen.holds.length < 2 && !__classPrivateFieldGet(this, _Sheet_s, "f").guest;
    return [__classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_head).call(this, scene.name), __classPrivateFieldGet(this, _Sheet_status, "f"),
        ...(__classPrivateFieldGet(this, _Sheet_s, "f").steerable ? [el("p", { class: "dim" }, w.withDevice), __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_code).call(this, true)] : []),
        el("div", { class: "list" }, !last && option("remove", "close", w.remove, () => __classPrivateFieldGet(this, _Sheet_s, "f").give(scene.id)))];
}, _Sheet_whole = function _Sheet_whole() {
    const w = __classPrivateFieldGet(this, _Sheet_w, "f");
    const { screen, all, n, scenes } = __classPrivateFieldGet(this, _Sheet_s, "f");
    const screens = all.filter((m) => m.n !== n && m.screen && !m.screen.steers);
    const single = scenes.filter((s) => s.single);
    const taken = single.length - __classPrivateFieldGet(this, _Sheet_s, "f").free.length;
    const be = (what, name) => el("button", { type: "button", "data-k": "be-" + what, "aria-pressed": String((what === "steer") === !!screen.steers), click: () => __classPrivateFieldGet(this, _Sheet_s, "f").be(what) }, name);
    return [
        __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_head).call(this, w.title, single.length ? `${taken}/${single.length}` : screens.length ? String(screens.length + 1) : ""),
        __classPrivateFieldGet(this, _Sheet_status, "f"),
        ...(__classPrivateFieldGet(this, _Sheet_s, "f").guest && __classPrivateFieldGet(this, _Sheet_s, "f").steers && screen.holds.length < 2 ? [el("div", { class: "seg", role: "group", "aria-label": w.device }, be("here", w.here), be("steer", w.steer))] : []),
        el("div", { class: "body" }, el("div", { class: "screens" }, screen.steers ? __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_picks).call(this).length > 0 && el("div", { class: "screen me" }, ...__classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_picks).call(this)) : __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_mini).call(this, { n, connected: true, screen }, true), ...screens.map((m) => __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_mini).call(this, m, false))), __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_joining).call(this)),
        el("div", { style: "display:flex;gap:10px" }, __classPrivateFieldGet(this, _Sheet_s, "f").guest && el("button", { class: "wide", type: "button", "data-k": "leave", click: () => {
                __classPrivateFieldGet(this, _Sheet_s, "f").leave();
                this.close();
            } }, w.leave), el("button", { class: "go", style: "flex:1", type: "button", "data-k": "go", click: () => this.close() }, w.done)),
    ];
}, _Sheet_picks = function _Sheet_picks() {
    const w = __classPrivateFieldGet(this, _Sheet_w, "f");
    const { picks, choices } = __classPrivateFieldGet(this, _Sheet_s, "f");
    return picks.map(({ scene, choice }) => {
        var _a;
        const { name = choice, picture: image } = (_a = choices.find((c) => c.id === choice)) !== null && _a !== void 0 ? _a : {};
        const arrow = (key, way) => el("button", { type: "button", "data-k": key + "-" + scene, "aria-label": w[key], click: () => __classPrivateFieldGet(this, _Sheet_s, "f").step(scene, way) }, picture(key));
        return el("div", { class: "pick", role: "group", "aria-label": __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_scene).call(this, scene).name }, arrow("before", -1), el("span", { "aria-live": "polite" }, picks.length > 1 && __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_mark).call(this, __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_scene).call(this, scene)), image && el("img", { src: image, alt: "" }), name), arrow("after", 1));
    });
}, _Sheet_mini = function _Sheet_mini(m, me) {
    var _a;
    var _b;
    const w = __classPrivateFieldGet(this, _Sheet_w, "f");
    const { all, scenes, screen } = __classPrivateFieldGet(this, _Sheet_s, "f");
    const shape = (_b = (_a = m.screen) === null || _a === void 0 ? void 0 : _a.shape) !== null && _b !== void 0 ? _b : 1.6;
    const wide = Math.min(me ? 200 : 104, (me ? 124 : 72) * shape);
    const shown = shownOn(all, scenes, m.n);
    const slots = split(shown.length, shape).map((r, i) => {
        var _a;
        var _b;
        const scene = __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_scene).call(this, (_b = shown[i]) !== null && _b !== void 0 ? _b : "");
        const by = inputs(all, scenes, m.n, scene.id);
        const art = !by.length ? "look" : by.some((b) => b.startsWith("device")) ? "device" : ((_a = by[0]) === null || _a === void 0 ? void 0 : _a.startsWith("pad")) ? "pad" : "here";
        const own = me && !!scene.single && screen.holds.some((h) => h.scene === scene.id);
        return el(own ? "button" : "span", Object.assign(Object.assign({ class: by.length ? "slot" : "slot far", style: `${paint(scene)};left:${r.x}%;top:${r.y}%;width:${r.w}%;height:${r.h}%` }, (own ? { type: "button", "data-k": "scene-" + scene.id, click: () => {
                __classPrivateFieldSet(this, _Sheet_pop, { scene: scene.id }, "f");
                this.draw();
            } } : { role: "img" })), { "aria-label": scene.name + (by.length ? "" : ", " + w.other) }), __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_mark).call(this, scene), me && wide / (shown.length > 1 ? 2 : 1) > 60 && picture(art));
    });
    const mini = el("div", { class: "mini", style: `width:${Math.round(wide)}px;height:${Math.round(wide / shape)}px` }, ...slots);
    if (!me)
        return el("div", { class: "screen" }, mini, el("p", { class: "dim" }, w.screen + (m.connected ? "" : " …")));
    // What there is to choose from: the scenes somebody has, and those that all may use.
    const held = holders(all, scenes);
    const choice = scenes.filter((s) => !s.single || held.has(s.id));
    const own = choice.filter((s) => s.single && inputs(all, scenes, m.n, s.id).length);
    const look = screen.shows === "all";
    return el("div", { class: "screen me" }, mini, ...__classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_picks).call(this), __classPrivateFieldGet(this, _Sheet_s, "f").free.length > 0 && screen.holds.length < MAX_PANES && el("button", { class: "wide", type: "button", "data-k": "add", click: () => {
            __classPrivateFieldSet(this, _Sheet_pop, "add", "f");
            this.draw();
        } }, picture("add"), w.add), choice.length > own.length && choice.length > 1 && (__classPrivateFieldGet(this, _Sheet_s, "f").fits || shown.length > own.length) && el("div", { class: "seg", role: "group", "aria-label": w.shows }, (look || __classPrivateFieldGet(this, _Sheet_s, "f").fits) && el("button", { type: "button", "data-k": "show-all", "aria-pressed": String(look), click: () => __classPrivateFieldGet(this, _Sheet_s, "f").show("all") }, w.all), ...choice.filter((s) => !own.includes(s) && (__classPrivateFieldGet(this, _Sheet_s, "f").fits || shown.includes(s.id))).map((s) => el("button", { type: "button", "data-k": "show-" + s.id, "aria-label": s.name,
        "aria-pressed": String(shown.includes(s.id)), click: () => __classPrivateFieldGet(this, _Sheet_s, "f").show(s.id) }, __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_mark).call(this, s)))));
}, _Sheet_joining = function _Sheet_joining() {
    const w = __classPrivateFieldGet(this, _Sheet_w, "f");
    if (__classPrivateFieldGet(this, _Sheet_failed, "f") && !__classPrivateFieldGet(this, _Sheet_s, "f").n)
        return el("div", { class: "join" }, el("div", { class: "none" }, w.noRoom), el("div", {}, el("button", { class: "wide", style: "width:100%", type: "button", "data-k": "again", click: () => void __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_gather).call(this) }, w.again)));
    if (__classPrivateFieldGet(this, _Sheet_link, "f") === "")
        return el("div", { class: "join" }, el("div", { class: "none" }, w.noReach));
    return el("div", { class: "join" }, __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_code).call(this, false), el("div", {}, el("p", {}, __classPrivateFieldGet(this, _Sheet_s, "f").room ? w.scan : w.full), __classPrivateFieldGet(this, _Sheet_link, "f") && el("button", { class: "wide", style: "width:100%", type: "button", "data-k": "share", click: () => __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_share).call(this) }, w.share), __classPrivateFieldGet(this, _Sheet_typed, "f") && __classPrivateFieldGet(this, _Sheet_instances, "m", _Sheet_field).call(this)));
}, _Sheet_field = function _Sheet_field() {
    var _a;
    const field = el("input", { readonly: true, value: (_a = __classPrivateFieldGet(this, _Sheet_link, "f")) !== null && _a !== void 0 ? _a : "", "aria-label": __classPrivateFieldGet(this, _Sheet_w, "f").share, "data-k": "field" });
    field.addEventListener("focus", () => field.select());
    return field;
}, _Sheet_code = function _Sheet_code(big) {
    const w = __classPrivateFieldGet(this, _Sheet_w, "f");
    if (!__classPrivateFieldGet(this, _Sheet_link, "f"))
        return el("div", { class: "none" }, __classPrivateFieldGet(this, _Sheet_link, "f") === "" ? w.noReach : __classPrivateFieldGet(this, _Sheet_failed, "f") ? w.noRoom : w.loading);
    return el("button", { class: big ? "big" : "code", type: "button", "data-k": "code", "aria-label": big ? w.smaller : w.bigger, click: () => {
            __classPrivateFieldSet(this, _Sheet_pop, big ? null : "code", "f");
            this.draw();
        } }, el("img", { src: qrImage(__classPrivateFieldGet(this, _Sheet_link, "f"), "#fff"), alt: "" }));
};
