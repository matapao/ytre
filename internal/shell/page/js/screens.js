// One app on several screens: what an app's page imports, as
// `import { openScreens } from "/.webapps/screens.js"`. The app says which
// scenes it has, each a way to look at its content that any screen may show.
// Every screen chooses for itself which of them it shows and where, split as
// the shell splits its own stage (split.ts). It tells the others what it chose,
// and is never told. The screens meet in a namespace of their own (app.ts) from
// when the person first asks for it: until then a page says nothing of itself.
// It knows no app: what a scene holds and what an input does to it are the
// app's. An app that also runs without a shell can carry a copy of this and of
// split.ts. In a shell the copy leaves it to the shell's own, and elsewhere it
// is one device alone, split the same way.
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
var __rest = (this && this.__rest) || function (s, e) {
    var t = {};
    for (var p in s) if (Object.prototype.hasOwnProperty.call(s, p) && e.indexOf(p) < 0)
        t[p] = s[p];
    if (s != null && typeof Object.getOwnPropertySymbols === "function")
        for (var i = 0, p = Object.getOwnPropertySymbols(s); i < p.length; i++) {
            if (e.indexOf(p[i]) < 0 && Object.prototype.propertyIsEnumerable.call(s, p[i]))
                t[p[i]] = s[p[i]];
        }
    return t;
};
var _Screens_instances, _Screens_o, _Screens_shell, _Screens_split, _Screens_sheet, _Screens_scenes, _Screens_at, _Screens_pages, _Screens_stops, _Screens_said, _Screens_offered, _Screens_entering, _Screens_entered, _Screens_guest, _Screens_asks, _Screens_cut, _Screens_leading, _Screens_near, _Screens_looks, _Screens_screen, _Screens_views, _Screens_laid, _Screens_size, _Screens_laying, _Screens_state, _Screens_sent, _Screens_drawn, _Screens_handlers, _Screens_uses, _Screens_announce, _Screens_check, _Screens_post, _Screens_emit, _Screens_fits, _Screens_taken, _Screens_openHere, _Screens_come, _Screens_enter, _Screens_told, _Screens_steered, _Screens_lost, _Screens_leave, _Screens_alone, _Screens_settle, _Screens_lead, _Screens_tell, _Screens_lay, _Screens_see, _Screens_within, _Screens_keys, _Screens_changed, _Screens_draw, _Panel_instances, _Panel_s, _Panel_w, _Panel_root, _Panel_button, _Panel_sheet, _Panel_status, _Panel_pop, _Panel_failed, _Panel_link, _Panel_picture, _Panel_ways, _Panel_way, _Panel_typed, _Panel_offered, _Panel_note, _Panel_apart, _Panel_sizes, _Panel_told, _Panel_gather, _Panel_show, _Panel_scene, _Panel_mark, _Panel_offer, _Panel_turn, _Panel_share, _Panel_asking, _Panel_popped, _Panel_whole, _Panel_picks, _Panel_remote, _Panel_mine, _Panel_mini, _Panel_joining, _Panel_nearby, _Panel_field, _Panel_code;
import { ADD, arrange, CLOSE, drawing, el, fits, FLAT, head, isLayout, language, lay, MAX_PANES, named, openSplit, paint, Sheet, sizesFor, STYLE, suited } from "./split.js";
const SERVED = "/.webapps/", COPY = !new URL(import.meta.url).pathname.startsWith(SERVED);
const served = (name) => import(/* @vite-ignore */ SERVED + name);
/** The computer's own name for the app, which leads no other device to it. */
const ON_COMPUTER = /\.localhost$/.test(location.hostname);
/** A page that came over the computer's own network, as a code was scanned. */
const SCANNED = !ON_COMPUTER && location.protocol === "http:";
const fail = (code, text) => Object.assign(new Error(text), { code });
const WORDS = {
    en: {
        title: "Screens", close: "Close", done: "Done", here: "Join here", hereAbout: "{name} gets a view of its own, on this device",
        hereAny: "With a view of its own, on this device", steer: "Controller", steerAbout: "Steer {name} from here, and watch the other screen",
        ownAbout: "See and steer {name} here, on this device",
        watch: "Watch", watchAbout: "Every place is taken. Look on until one is free.", join: "Join", alone: "On my own", add: "Add someone here",
        all: "All", shows: "Show here", own: "Own view", mine: "This screen", screen: "Another screen", device: "This device", steering: "You steer {name} on the other screen",
        scan: "Scan to join", scanAbout: "With a view of its own, or as a controller", scanAny: "With a view of its own",
        share: "Share link", copied: "Link copied", bigger: "Show the code larger", smaller: "Show the code smaller",
        noReach: "Other devices can’t reach this app yet. This computer isn’t on a network.", noJoin: "Other devices can’t join now.",
        notYet: "Phones can’t join yet.", letIn: "Let phones join", paired: "Only devices you have paired can use this code.",
        onComputer: "The code on the computer lets others join.",
        sameNet: "On the same Wi-Fi or network as this computer", anyNet: "From anywhere, over the internet", otherWay: "Not opening? Try another code",
        again: "Try again", full: "Every place is taken", addPad: "Gamepad: press any button", addDevice: "Phone as controller: scan a code", addHere: "Share this device",
        withDevice: "Use a phone as controller", withDeviceAbout: "Scan with the phone. It steers {name}, shown on this screen.",
        remove: "Leave this place", before: "Previous", after: "Next", leave: "Leave",
        cut: "Connecting again …", ended: "The others are gone. You go on by yourself.", other: "on another screen", loading: "Making a code …",
    },
    nb: {
        title: "Skjermer", close: "Lukk", done: "Ferdig", here: "Bli med her", hereAbout: "{name} får en egen visning, på denne enheten",
        hereAny: "Med en egen visning, på denne enheten", steer: "Kontroller", steerAbout: "Styr {name} herfra, og se på den andre skjermen",
        ownAbout: "Se og styr {name} her, på denne enheten",
        watch: "Se på", watchAbout: "Alle plassene er tatt. Se på til en blir ledig.", join: "Bli med", alone: "For meg selv", add: "Legg til noen her",
        all: "Alle", shows: "Vis her", own: "Egen visning", mine: "Denne skjermen", screen: "En annen skjerm", device: "Denne enheten", steering: "Du styrer {name} på den andre skjermen",
        scan: "Skann for å bli med", scanAbout: "Med en egen visning, eller som kontroller", scanAny: "Med en egen visning",
        share: "Del lenke", copied: "Lenken er kopiert", bigger: "Vis koden større", smaller: "Vis koden mindre",
        noReach: "Andre enheter når ikke denne appen ennå. Datamaskinen er ikke på et nettverk.", noJoin: "Andre enheter kan ikke bli med nå.",
        notYet: "Telefoner kan ikke bli med ennå.", letIn: "La telefoner bli med", paired: "Bare enheter du har koblet til, kan bruke denne koden.",
        onComputer: "Koden på datamaskinen slipper inn andre.",
        sameNet: "På samme Wi-Fi eller nettverk som denne datamaskinen", anyNet: "Fra hvor som helst, over internett", otherWay: "Åpnes den ikke? Prøv en annen kode",
        again: "Prøv igjen", full: "Alle plassene er tatt", addPad: "Spillkontroll: trykk på en knapp", addDevice: "Telefon som kontroller: skann en kode", addHere: "Del denne enheten",
        withDevice: "Bruk en telefon som kontroller", withDeviceAbout: "Skann med telefonen. Den styrer {name}, som vises på denne skjermen.",
        remove: "Forlat plassen", before: "Forrige", after: "Neste", leave: "Forlat",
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
    const { shows, holds, steers, shape, used, split } = record(told);
    if (shows !== "all" && !Array.isArray(shows) || !Array.isArray(holds))
        return null;
    const s = record(steers), { layout, sizes, panes, one } = record(split);
    return Object.assign({ shows: shows === "all" ? "all" : shows.filter(isID).slice(0, MOST_SCENES), holds: holds.map(record).filter((h) => isID(h["scene"]) && typeof h["by"] === "string" && BY.test(h["by"]))
            .slice(0, MAX_PANES).map(({ scene, by, choice }) => (Object.assign({ scene, by }, (isID(choice) ? { choice } : {})))), steers: isID(s["scene"]) && Number.isInteger(s["of"])
            ? Object.assign({ scene: s["scene"], of: s["of"], beside: s["beside"] === true }, (isID(s["choice"]) ? { choice: s["choice"] } : {})) : null, shape: typeof shape === "number" && shape > 0.1 && shape < 10 ? shape : 1.6, used: used === true }, (isLayout(layout) && Array.isArray(sizes) && Array.isArray(panes) ? { split: Object.assign({ layout, sizes: sizes.slice(0, MAX_PANES).map(Number), panes: panes.filter(isID).slice(0, MAX_PANES) }, (one === true && { one })) } : {}));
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
    const every = [...acts, ...rest], seen = every.filter((id) => { var _a; return !((_a = scenes.find((s) => s.id === id)) === null || _a === void 0 ? void 0 : _a.empty); });
    const some = new Set((seen.length ? seen : every).slice(0, MAX_PANES));
    return scenes.filter((s) => some.has(s.id)).map((s) => s.id);
}
/** The scene a screen has that no other device or gamepad acts in: a device that comes to steer that screen has it too. */
export function lone(all, scenes, n) {
    var _a, _b;
    var _c;
    const screen = (_a = all.find((m) => m.n === n)) === null || _a === void 0 ? void 0 : _a.screen;
    return (_c = (_b = screen === null || screen === void 0 ? void 0 : screen.holds.find((h) => inputs(all, scenes, n, h.scene).join() === "here")) === null || _b === void 0 ? void 0 : _b.scene) !== null && _c !== void 0 ? _c : "";
}
/** The same where nobody uses the screen itself either, as on a television: any device that comes to steer takes it up. */
export function unused(all, scenes, n) {
    var _a, _b;
    return ((_b = (_a = all.find((m) => m.n === n)) === null || _a === void 0 ? void 0 : _a.screen) === null || _b === void 0 ? void 0 : _b.used) ? "" : lone(all, scenes, n);
}
/** The scenes on another's screen, in their order there, and how they lie. */
export function lying(shown, { shape, split }) {
    if (split && split.panes.length === shown.length && shown.every((id) => split.panes.includes(id)))
        return Object.assign(Object.assign({}, split), { sizes: sizesFor(split.layout, shown.length, split.sizes) });
    return { panes: [...shown], layout: suited(shown.length, shape), sizes: [] };
}
const FIELD = "webapps.screens";
/** Reads which screen a link leads to, or null. */
export function wayIn(hash) {
    var _a;
    const [of = "", scene = "", as = "", ...more] = ((_a = new URLSearchParams(hash.replace(/^#/, "")).get(FIELD)) !== null && _a !== void 0 ? _a : "").split("~");
    if (!/^\d{1,3}$/.test(of) || scene && !ID.test(scene) || as && as !== "steer" && as !== "first" || more.length)
        return null;
    return { of: Number(of), scene, as: as };
}
export const wayText = ({ of, scene, as }) => FIELD + "=" + [of, scene, ...(as ? [as] : [])].join("~");
/** Takes the way in out of this page's address, and leaves the rest of it. */
function takeWay() {
    const way = wayIn(location.hash);
    const rest = location.hash.slice(1).split("&").filter((part) => part && !part.startsWith(FIELD + "="));
    if (location.hash.includes(FIELD + "="))
        history.replaceState(history.state, "", location.pathname + location.search + (rest.length ? "#" + rest.join("&") : ""));
    return way;
}
/** Where some screens are together: a namespace of theirs alone, under the one where all of the person's own say so. */
const ALL = "webapps.screens";
const GROUP = /^webapps\.screens\.[a-z0-9]{10}$/;
const newGroup = () => ALL + "." + Array.from(crypto.getRandomValues(new Uint8Array(10)), (b) => (b % 36).toString(36)).join("");
const KEY = "webapps.screens";
/** The same app can be open more than once in a tab, and the shell calls its second frame app.2. */
const TAB = () => { var _a; var _b; return KEY + ((_b = (_a = /\.[2-9]$/.exec(window.name)) === null || _a === void 0 ? void 0 : _a[0]) !== null && _b !== void 0 ? _b : ""); };
function kept() {
    var _a;
    try {
        const { at, guest, screen } = record(JSON.parse((_a = sessionStorage.getItem(TAB())) !== null && _a !== void 0 ? _a : "null"));
        return typeof at === "string" && GROUP.test(at) ? { at, guest: guest === true, screen } : null;
    }
    catch (_b) {
        return null; // no storage, or something else's
    }
}
function keep(k) {
    try {
        if (k)
            sessionStorage.setItem(TAB(), JSON.stringify(k));
        else
            sessionStorage.removeItem(TAB());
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
const framed = (e) => (e === null || e === void 0 ? void 0 : e.localName) === "iframe" ? e : null;
/** Screens together, with the devices that steer them. */
const MOST = 16;
/** Seconds the place of one that is away is kept: who sends a link from a phone leaves the page for a while. */
const GRACE = 120;
/** Milliseconds a page tries to reach the others, more than an invitation takes to be over (app.ts). */
const WAIT = 8000;
/** What the app says of its page: with what this module says there is room for 8 KiB. */
const STATE = 6 << 10;
/** The home round this page where anyone can open the app, or "" on the person's own devices. */
let home = null;
const publicHome = () => home !== null && home !== void 0 ? home : (home = fetch(location.href, { method: "HEAD", cache: "no-store" })
    .then((answer) => { var _a; return (_a = answer.headers.get("WebApps-Home")) !== null && _a !== void 0 ? _a : ""; }, () => { home = null; return ""; }));
export class Screens {
    constructor(o, shell) {
        _Screens_instances.add(this);
        _Screens_o.set(this, void 0);
        _Screens_shell.set(this, void 0);
        _Screens_split.set(this, void 0);
        _Screens_sheet.set(this, void 0);
        _Screens_scenes.set(this, []);
        /** The namespace this page is in with the others, or "" by itself. */
        _Screens_at.set(this, "");
        /** Everyone there as last told, this page among them: nobody before it is in. */
        _Screens_pages.set(this, []);
        /** What this page asked for there, to be stopped: what it says of itself, and the link it has shown, are changed. */
        _Screens_stops.set(this, []);
        _Screens_said.set(this, null);
        _Screens_offered.set(this, null);
        /** While it is on its way in: whether it got there, and what says so. */
        _Screens_entering.set(this, null);
        _Screens_entered.set(this, null);
        _Screens_guest.set(this, false);
        /** It came by a link and has yet to say what this device is to be. */
        _Screens_asks.set(this, null);
        _Screens_cut.set(this, false);
        _Screens_leading.set(this, true);
        /** Where others of the person's devices are together, found without a code. */
        _Screens_near.set(this, "");
        _Screens_looks.set(this, null);
        _Screens_screen.set(this, void 0);
        /** The app's elements for the scenes here, by the scene and how this device has it (Options.view). */
        _Screens_views.set(this, new Map());
        /** Where the split has the scenes, in an area of that size. */
        _Screens_laid.set(this, []);
        _Screens_size.set(this, "");
        _Screens_laying.set(this, false);
        _Screens_state.set(this, null);
        _Screens_sent.set(this, "");
        _Screens_drawn.set(this, "");
        _Screens_handlers.set(this, new Map());
        __classPrivateFieldSet(this, _Screens_o, o, "f");
        __classPrivateFieldSet(this, _Screens_shell, shell, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_check).call(this, o.scenes);
        if (o.choices && (o.choices.length > MOST_SCENES || !o.choices.every((c) => ID.test(c.id))))
            throw fail("invalid", "An app has up to 32 choices, each with an id of up to 24 of a-z, 0-9 and dashes.");
        __classPrivateFieldSet(this, _Screens_screen, { shows: [], holds: [], steers: null, shape: 1.6, used: false }, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_openHere).call(this);
        __classPrivateFieldSet(this, _Screens_split, openSplit(Object.assign(Object.assign(Object.assign(Object.assign(Object.assign({}, (o.area && { area: o.area })), (o.turn && { turn: true })), (o.one && { one: true })), (o.least && { least: o.least })), { keep: "screens", acts: (pane) => __classPrivateFieldGet(this, _Screens_sheet, "f").acts(pane), menu: { open: () => __classPrivateFieldGet(this, _Screens_sheet, "f").open(true), draw: () => __classPrivateFieldGet(this, _Screens_sheet, "f").draw() }, draw: (laid) => {
                __classPrivateFieldSet(this, _Screens_laid, laid, "f");
                if (__classPrivateFieldGet(this, _Screens_laying, "f"))
                    return;
                if (__classPrivateFieldGet(this, _Screens_split, "f").size.join() === __classPrivateFieldGet(this, _Screens_size, "f"))
                    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_draw).call(this);
                else
                    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this); // another size may have room for more, or for less
            }, changed: () => __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this) })), "f");
        __classPrivateFieldSet(this, _Screens_sheet, new Panel(this, Object.assign(Object.assign({}, WORDS[language()]), o.words), o.button !== false), "f");
        __classPrivateFieldGet(this, _Screens_split, "f").handle = __classPrivateFieldGet(this, _Screens_sheet, "f").button;
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_uses).call(this, window, "keydown", "pointerdown", "gamepadconnected");
    }
    /** As the page loads: along with whoever sent its link, or back to where it was. */
    async start() {
        if (!__classPrivateFieldGet(this, _Screens_shell, "f"))
            return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        const way = takeWay();
        const before = way ? null : kept();
        if (way)
            await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_come).call(this, __classPrivateFieldGet(this, _Screens_shell, "f").invited, way);
        else if (before) {
            const screen = screenOf(before.screen);
            if (screen)
                __classPrivateFieldSet(this, _Screens_screen, screen, "f");
            // It was loaded again before it was said what it is to be.
            else
                __classPrivateFieldSet(this, _Screens_asks, { of: 0, scene: "", as: "" }, "f");
            __classPrivateFieldSet(this, _Screens_guest, before.guest, "f");
            if (!await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_enter).call(this, before.at))
                __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this);
        }
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        void __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_announce).call(this);
        if (!this.n)
            void this.look();
    }
    /** Has it told whether others of the person's devices are together in this page of the app, from now on: resolves once it
     * is known. Among strangers only a link leads to anybody. */
    look() {
        var _a;
        const shell = __classPrivateFieldGet(this, _Screens_shell, "f");
        if (!shell)
            return Promise.resolve();
        return (_a = __classPrivateFieldGet(this, _Screens_looks, "f")) !== null && _a !== void 0 ? _a : __classPrivateFieldSet(this, _Screens_looks, publicHome().then((home) => home ? undefined : new Promise((known) => {
            setTimeout(known, WAIT);
            shell.who(ALL, (pages, status) => {
                var _a;
                var _b, _c;
                const groups = new Map();
                for (const { you, connected, about } of pages) {
                    const { page, at } = record(about);
                    if (!you && connected && page === location.pathname && typeof at === "string" && GROUP.test(at))
                        groups.set(at, ((_b = groups.get(at)) !== null && _b !== void 0 ? _b : 0) + 1);
                }
                const near = (_c = (_a = [...groups].find(([, count]) => count < MOST)) === null || _a === void 0 ? void 0 : _a[0]) !== null && _c !== void 0 ? _c : "";
                if (near !== __classPrivateFieldGet(this, _Screens_near, "f")) {
                    __classPrivateFieldSet(this, _Screens_near, near, "f");
                    __classPrivateFieldGet(this, _Screens_sheet, "f").draw();
                }
                if (status === "open")
                    known();
            });
        })), "f");
    }
    // ---- What the app uses ----
    /** The scenes there are now. */
    get scenes() { return __classPrivateFieldGet(this, _Screens_scenes, "f"); }
    set scenes(scenes) {
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_check).call(this, scenes);
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    }
    /** This page's number among the screens, or 0 by itself. */
    get n() { var _a; var _b; return (_b = (_a = __classPrivateFieldGet(this, _Screens_pages, "f").find((p) => p.you)) === null || _a === void 0 ? void 0 : _a.n) !== null && _b !== void 0 ? _b : 0; }
    /** Everyone there but this page. */
    get others() {
        return __classPrivateFieldGet(this, _Screens_pages, "f").filter((p) => !p.you).map(({ id, n, connected, about }) => { var _a; return ({ id, n, connected, state: (_a = record(about)["app"]) !== null && _a !== void 0 ? _a : null }); });
    }
    /** Names of the app's own among these screens begin with this, for send and listen of app.js: "" by itself. */
    get namespace() { return this.n ? __classPrivateFieldGet(this, _Screens_at, "f") + ".app" : ""; }
    /** The one page that decides where one has to: the screen that has been there the longest, never a device that steers.
     * Every page finds the same one. By itself it is this one. */
    get leading() { return __classPrivateFieldGet(this, _Screens_leading, "f"); }
    on(type, fn) {
        var _a;
        const set = (_a = __classPrivateFieldGet(this, _Screens_handlers, "f").get(type)) !== null && _a !== void 0 ? _a : new Set();
        __classPrivateFieldGet(this, _Screens_handlers, "f").set(type, set.add(fn));
        return () => set.delete(fn);
    }
    /** To every other page there, or to one. It says whether it was sent. */
    send(data, to = "all") { return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_post).call(this, "message", data, to); }
    /** From a device that steers, to the page of the screen it steers. */
    steer(data) {
        const to = screenAt(this.all, this.n);
        return !!__classPrivateFieldGet(this, _Screens_screen, "f").steers && !!to && __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_post).call(this, "steer", data, to);
    }
    /** What the others hear of this page now and whoever joins later finds: at most 6 KiB of JSON. */
    state(data) {
        if (new TextEncoder().encode(JSON.stringify(data)).length > STATE)
            throw fail("limit", "What a page says of itself has at most 6 KiB.");
        __classPrivateFieldSet(this, _Screens_state, data, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_tell).call(this);
    }
    /** Opens the sheet, and closes it. */
    open() { __classPrivateFieldGet(this, _Screens_sheet, "f").open(); }
    close() { if (!__classPrivateFieldGet(this, _Screens_asks, "f"))
        __classPrivateFieldGet(this, _Screens_sheet, "f").close(); }
    /** Whether other devices can come: an app that is by itself has nothing they could find it by. */
    get reaches() { return __classPrivateFieldGet(this, _Screens_shell, "f") !== null; }
    /** What acts in a scene on this screen, as Place.by says it, also in one that is empty. */
    inputs(scene) { return inputs(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n, scene); }
    /** Whether the sheet's button is drawn, and the handle between scenes, which opens it too. */
    get button() { return __classPrivateFieldGet(this, _Screens_sheet, "f").button; }
    set button(shown) { __classPrivateFieldGet(this, _Screens_split, "f").handle = __classPrivateFieldGet(this, _Screens_sheet, "f").button = shown; }
    /** What the button takes of the page's top right corner: the width and height, in pixels. */
    get corner() { return __classPrivateFieldGet(this, _Screens_sheet, "f").corner; }
    /** Whether all the scenes here are in one picture, for an app that can draw it: every place has the whole area. Set, it is
     * as chosen in the sheet. */
    get one() { return __classPrivateFieldGet(this, _Screens_split, "f").one; }
    set one(on) { __classPrivateFieldGet(this, _Screens_split, "f").one = on; }
    /** What this screen has first becomes another scene that is free, as when an app's places close up. */
    take(scene) {
        const [hold] = __classPrivateFieldGet(this, _Screens_screen, "f").holds;
        if (!hold || !this.free.includes(scene))
            return false;
        hold.scene = scene;
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        return true;
    }
    /** One more acts here, by an input as Place.by says it, in the first scene that is free. Nothing comes of it where none is,
     * where 4 act already, or that input does. */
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
    /** Away from the others, and by itself again. */
    leave() {
        __classPrivateFieldSet(this, _Screens_asks, null, "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this, true);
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
        else if ((steers === null || steers === void 0 ? void 0 : steers.scene) !== scene || !__classPrivateFieldGet(this, _Screens_instances, "m", _Screens_post).call(this, "choice", choice, screenAt(this.all, this.n)))
            return false;
        last(choice);
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
        return true;
    }
    /** The sheet lies over the app, or no longer does. */
    over(open) {
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "sheet", { open });
        if (!open)
            __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_keys).call(this);
    }
    // ---- What the sheet shows and does ----
    /** Every screen, this one as it is now. */
    get all() {
        const others = __classPrivateFieldGet(this, _Screens_pages, "f").filter((p) => !p.you).map(({ n, connected, about }) => ({ n, connected, screen: screenOf(record(about)["screen"]) }));
        return [...others, { n: this.n, connected: true, screen: __classPrivateFieldGet(this, _Screens_asks, "f") ? null : __classPrivateFieldGet(this, _Screens_screen, "f") }].sort((a, b) => a.n - b.n);
    }
    get screen() { return __classPrivateFieldGet(this, _Screens_screen, "f"); }
    get asks() { return __classPrivateFieldGet(this, _Screens_asks, "f") !== null; }
    /** It is on its way in, and has been told what to be: there is nothing to ask. */
    get comes() { var _a; return !!((_a = __classPrivateFieldGet(this, _Screens_asks, "f")) === null || _a === void 0 ? void 0 : _a.as) && !this.n; }
    get guest() { return __classPrivateFieldGet(this, _Screens_guest, "f"); }
    get cut() { return __classPrivateFieldGet(this, _Screens_cut, "f"); }
    /** Its app has controls for a device that steers, and there is a screen to steer. */
    get steers() {
        return !!__classPrivateFieldGet(this, _Screens_o, "f").steer && this.all.some((m) => m.n !== this.n && m.screen && !m.screen.steers);
    }
    /** Another of the person's devices has the app open, and this page could join it. */
    get near() { return !!__classPrivateFieldGet(this, _Screens_near, "f") && !__classPrivateFieldGet(this, _Screens_at, "f"); }
    get watches() { return __classPrivateFieldGet(this, _Screens_o, "f").watch !== false || __classPrivateFieldGet(this, _Screens_scenes, "f").some((s) => !s.single); }
    get shares() { return __classPrivateFieldGet(this, _Screens_o, "f").share !== false; }
    /** There is room to look at one more scene here. */
    get fits() { return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_fits).call(this, shownOn(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n).length + 1); }
    /** The split's controls, for the sheet. */
    controls(room) { return __classPrivateFieldGet(this, _Screens_split, "f").controls(room); }
    /** Joins those that are near, as a code would. */
    come() { return this.near ? __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_come).call(this, __classPrivateFieldGet(this, _Screens_near, "f"), { of: 0, scene: "", as: "" }) : Promise.resolve(); }
    /** Its app draws controls for a device that steers. */
    get steerable() { return !!__classPrivateFieldGet(this, _Screens_o, "f").steer; }
    get free() { return freeScenes(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f")); }
    /** There is a place for one more: a single scene that is free, or any that all may use. */
    get vacant() { return this.free.length > 0 || __classPrivateFieldGet(this, _Screens_scenes, "f").some((s) => !s.single); }
    /** How many devices steer this screen, and the scene that one more would be given. */
    get steered() { return this.all.filter((m) => { var _a; return m.n !== this.n && ((_a = m.screen) === null || _a === void 0 ? void 0 : _a.steers) && screenAt(this.all, m.n) === this.n; }).length; }
    get next() { return unused(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n) || this.free[0] || ""; }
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
    /** What this device would steer, on which screen: the scene its link names, beside whoever has it; one that nobody uses
     * there; the one of the screen itself, for the first who comes to steer that; its own; or else one that is free. */
    toSteer() {
        const { all } = this, way = __classPrivateFieldGet(this, _Screens_asks, "f"), [own] = __classPrivateFieldGet(this, _Screens_screen, "f").holds;
        const screens = all.filter((m) => m.n !== this.n && m.screen && !m.screen.steers).map((m) => m.n);
        const of = way && screens.includes(way.of) ? way.of : screens[0];
        if (of === undefined)
            return null;
        const theirs = (way === null || way === void 0 ? void 0 : way.scene) && inputs(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), of, way.scene).length ? way.scene : "";
        const idle = theirs || own ? "" : unused(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), of);
        const first = theirs || own || (way === null || way === void 0 ? void 0 : way.as) !== "first" ? "" : lone(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), of);
        const free = theirs || idle || first || (own === null || own === void 0 ? void 0 : own.scene) || this.free[0], scene = free !== null && free !== void 0 ? free : shownOn(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), of)[0];
        return scene ? Object.assign({ scene, of, idle: !!idle, beside: !!theirs || !!idle || !!first || !free }, ((own === null || own === void 0 ? void 0 : own.choice) && free ? { choice: own.choice } : {})) : null;
    }
    /** This device is a screen of its own, or steers another. */
    be(what) {
        let wants = "";
        if (what === "steer") {
            const to = this.toSteer();
            if (!to)
                return;
            const { idle } = to, steers = __rest(to, ["idle"]);
            __classPrivateFieldGet(this, _Screens_screen, "f").steers = steers;
            __classPrivateFieldGet(this, _Screens_screen, "f").holds = [];
            // Whoever takes up a place nobody used brings what they picked last.
            if (idle && last() && !__classPrivateFieldGet(this, _Screens_instances, "m", _Screens_taken).call(this, steers.scene).has(last()))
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
    /** The page another device is to open, or null while this one is by itself. It has no query, which is this device's own. */
    link(scene = "", as = "") {
        const of = screenAt(this.all, this.n);
        return this.n && of ? location.pathname + "#" + wayText({ of, scene, as }) : null;
    }
    /** Has the link that leads others to that page shown, and a picture of it, now and as they change. It leads here for as
     * long as this page is there, as one that was sent to somebody may be opened later. */
    offer(page, show) {
        var _a;
        var _b;
        const before = __classPrivateFieldGet(this, _Screens_offered, "f");
        __classPrivateFieldSet(this, _Screens_offered, (_b = (_a = __classPrivateFieldGet(this, _Screens_shell, "f")) === null || _a === void 0 ? void 0 : _a.invite(__classPrivateFieldGet(this, _Screens_at, "f"), page, show)) !== null && _b !== void 0 ? _b : null, "f");
        before === null || before === void 0 ? void 0 : before();
    }
    /** Lets others come, from the first time it is asked for: whether they can. */
    together() { var _a; return this.n || !__classPrivateFieldGet(this, _Screens_shell, "f") ? Promise.resolve(this.n > 0) : (_a = __classPrivateFieldGet(this, _Screens_entering, "f")) !== null && _a !== void 0 ? _a : __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_enter).call(this, newGroup()); }
    /** What this page is to draw. */
    now() {
        var _a;
        var _b;
        const { all, n } = this, picks = chosen(all, __classPrivateFieldGet(this, _Screens_scenes, "f"));
        return {
            steers: __classPrivateFieldGet(this, _Screens_asks, "f") ? null : (_b = (_a = __classPrivateFieldGet(this, _Screens_screen, "f").steers) === null || _a === void 0 ? void 0 : _a.scene) !== null && _b !== void 0 ? _b : null,
            places: __classPrivateFieldGet(this, _Screens_split, "f").now.panes.map((scene) => {
                var _a, _b;
                const { x = 0, y = 0, width = 0, height = 0, turned = false } = (_a = __classPrivateFieldGet(this, _Screens_laid, "f").find((l) => l.id === scene)) !== null && _a !== void 0 ? _a : {}; // hidden, it is nowhere yet
                const by = inputs(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), n, scene);
                return { scene, x, y, width, height, turned, acts: by.length > 0, by, choice: (_b = picks.get(scene)) !== null && _b !== void 0 ? _b : null };
            }),
        };
    }
}
_Screens_o = new WeakMap(), _Screens_shell = new WeakMap(), _Screens_split = new WeakMap(), _Screens_sheet = new WeakMap(), _Screens_scenes = new WeakMap(), _Screens_at = new WeakMap(), _Screens_pages = new WeakMap(), _Screens_stops = new WeakMap(), _Screens_said = new WeakMap(), _Screens_offered = new WeakMap(), _Screens_entering = new WeakMap(), _Screens_entered = new WeakMap(), _Screens_guest = new WeakMap(), _Screens_asks = new WeakMap(), _Screens_cut = new WeakMap(), _Screens_leading = new WeakMap(), _Screens_near = new WeakMap(), _Screens_looks = new WeakMap(), _Screens_screen = new WeakMap(), _Screens_views = new WeakMap(), _Screens_laid = new WeakMap(), _Screens_size = new WeakMap(), _Screens_laying = new WeakMap(), _Screens_state = new WeakMap(), _Screens_sent = new WeakMap(), _Screens_drawn = new WeakMap(), _Screens_handlers = new WeakMap(), _Screens_instances = new WeakSet(), _Screens_uses = function _Screens_uses(page, ...types) {
    const used = (e) => {
        if (__classPrivateFieldGet(this, _Screens_screen, "f").used || __classPrivateFieldGet(this, _Screens_sheet, "f").has(e))
            return;
        __classPrivateFieldGet(this, _Screens_screen, "f").used = true;
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    };
    for (const type of types)
        page.addEventListener(type, used, { capture: true, passive: true });
}, _Screens_announce = 
/** The home round a public page shows its own phones the controls of the app that is open: the way to these. */
async function _Screens_announce() {
    if (!__classPrivateFieldGet(this, _Screens_shell, "f") || !__classPrivateFieldGet(this, _Screens_o, "f").steer || __classPrivateFieldGet(this, _Screens_guest, "f") || parent === window)
        return;
    const to = await publicHome();
    if (!to || !await this.together())
        return;
    const link = this.link("", "first");
    if (link)
        __classPrivateFieldGet(this, _Screens_stops, "f").push(__classPrivateFieldGet(this, _Screens_shell, "f").invite(__classPrivateFieldGet(this, _Screens_at, "f"), link, (url) => { if (url)
            parent.postMessage({ type: "webapps.controller", url }, to); }));
}, _Screens_check = function _Screens_check(scenes) {
    if (!scenes.length || scenes.length > MOST_SCENES || new Set(scenes.map((s) => s.id)).size !== scenes.length || !scenes.every((s) => ID.test(s.id)))
        throw fail("invalid", "An app has 1 to 32 scenes, each with an id of its own: up to 24 of a-z, 0-9 and dashes.");
    __classPrivateFieldSet(this, _Screens_scenes, scenes.map((s, i) => { var _a; return (Object.assign(Object.assign({}, s), { color: s.color && /^#[0-9a-f]{6}$/i.test(s.color) ? s.color : (_a = COLORS[i % COLORS.length]) !== null && _a !== void 0 ? _a : "#ffffff" })); }), "f");
}, _Screens_post = function _Screens_post(what, data, to) {
    const page = __classPrivateFieldGet(this, _Screens_pages, "f").find((p) => p.n === to);
    if (!this.n || to !== "all" && !page)
        return false;
    return !!__classPrivateFieldGet(this, _Screens_shell, "f") && __classPrivateFieldGet(this, _Screens_shell, "f").send(`${__classPrivateFieldGet(this, _Screens_at, "f")}.${what}`, data, page ? { to: page.id } : {});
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
    var _a;
    const { size, one } = __classPrivateFieldGet(this, _Screens_split, "f"), [width, height] = size;
    return one || fits(suited(count, width / Math.max(1, height)), count, size, (_a = __classPrivateFieldGet(this, _Screens_o, "f").least) !== null && _a !== void 0 ? _a : 0);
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
}, _Screens_come = 
// ---- Among the others ----
/** Along with others, once the person has said what this device is to be. */
async function _Screens_come(at, way) {
    __classPrivateFieldGet(this, _Screens_screen, "f").holds = [];
    __classPrivateFieldGet(this, _Screens_screen, "f").shows = [];
    __classPrivateFieldSet(this, _Screens_asks, way, "f");
    __classPrivateFieldSet(this, _Screens_guest, true, "f");
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    if (!GROUP.test(at) || !await __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_enter).call(this, at))
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this);
}, _Screens_enter = function _Screens_enter(at) {
    const shell = __classPrivateFieldGet(this, _Screens_shell, "f");
    if (!shell)
        return Promise.resolve(false);
    __classPrivateFieldSet(this, _Screens_at, at, "f");
    return __classPrivateFieldSet(this, _Screens_entering, new Promise((done) => {
        const late = setTimeout(() => { var _a; return (_a = __classPrivateFieldGet(this, _Screens_entered, "f")) === null || _a === void 0 ? void 0 : _a.call(this, false); }, WAIT);
        __classPrivateFieldSet(this, _Screens_entered, (is) => {
            clearTimeout(late);
            __classPrivateFieldSet(this, _Screens_entering, __classPrivateFieldSet(this, _Screens_entered, null, "f"), "f");
            if (!is)
                __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_leave).call(this);
            done(is);
        }, "f");
        const from = (id) => { var _a; var _b; return (_b = (_a = __classPrivateFieldGet(this, _Screens_pages, "f").find((p) => p.id === id)) === null || _a === void 0 ? void 0 : _a.n) !== null && _b !== void 0 ? _b : 0; };
        __classPrivateFieldSet(this, _Screens_stops, [
            shell.listen(at + ".message", (data, m) => { if (from(m.from))
                __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "message", { from: from(m.from), data }); }),
            shell.listen(at + ".steer", (data, m) => __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_steered).call(this, from(m.from), { data })),
            shell.listen(at + ".choice", (choice, m) => __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_steered).call(this, from(m.from), { choice })),
            shell.who(at, (pages, status) => __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_told).call(this, pages, status)),
            // The person's own devices find it here, and need no code. A page at a public address says it to nobody.
            shell.here(ALL, { page: location.pathname, at }),
        ], "f");
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_tell).call(this);
    }), "f");
}, _Screens_told = function _Screens_told(pages, status) {
    const is = status === "open" && pages.some((p) => p.you), entered = __classPrivateFieldGet(this, _Screens_entered, "f");
    if (entered) {
        // A link that leads to nobody is an old one, and so is the way back of a tab that came by one.
        if (is && (!__classPrivateFieldGet(this, _Screens_guest, "f") && !__classPrivateFieldGet(this, _Screens_asks, "f") || pages.length > 1))
            entered(true);
        else
            return is || status === "closed" || status === "full" ? entered(false) : undefined;
    }
    else if (status === "closed")
        return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_lost).call(this);
    const changes = !!entered || __classPrivateFieldGet(this, _Screens_cut, "f") === is;
    __classPrivateFieldSet(this, _Screens_pages, pages, "f");
    __classPrivateFieldSet(this, _Screens_cut, !is, "f");
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_lead).call(this);
    if (changes)
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "connection", { connected: is });
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
}, _Screens_steered = function _Screens_steered(from, { data, choice }) {
    const scene = __classPrivateFieldGet(this, _Screens_scenes, "f").find((s) => inputs(this.all, __classPrivateFieldGet(this, _Screens_scenes, "f"), this.n, s.id).includes("device:" + from));
    if (!scene)
        return;
    if (choice === undefined)
        return __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "steer", { from, scene: scene.id, data });
    const own = this.choices.some((c) => c.id === choice) && __classPrivateFieldGet(this, _Screens_screen, "f").holds.find((h) => h.scene === scene.id);
    if (!own)
        return;
    own.choice = choice;
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
}, _Screens_lost = function _Screens_lost() {
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_alone).call(this);
    __classPrivateFieldGet(this, _Screens_sheet, "f").say("ended");
    void __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_announce).call(this);
}, _Screens_leave = function _Screens_leave() {
    var _a;
    for (const stop of [...__classPrivateFieldGet(this, _Screens_stops, "f").splice(0), __classPrivateFieldGet(this, _Screens_said, "f"), __classPrivateFieldGet(this, _Screens_offered, "f")])
        stop === null || stop === void 0 ? void 0 : stop();
    __classPrivateFieldSet(this, _Screens_said, __classPrivateFieldSet(this, _Screens_offered, null, "f"), "f");
    __classPrivateFieldSet(this, _Screens_at, __classPrivateFieldSet(this, _Screens_sent, "", "f"), "f");
    __classPrivateFieldSet(this, _Screens_pages, [], "f");
    __classPrivateFieldSet(this, _Screens_cut, false, "f");
    __classPrivateFieldSet(this, _Screens_leading, true, "f");
    keep(null);
    (_a = __classPrivateFieldGet(this, _Screens_entered, "f")) === null || _a === void 0 ? void 0 : _a.call(this, true);
}, _Screens_alone = function _Screens_alone(left = false) {
    const asked = __classPrivateFieldGet(this, _Screens_asks, "f") !== null;
    const was = this.n > 0;
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_leave).call(this);
    __classPrivateFieldSet(this, _Screens_asks, null, "f");
    __classPrivateFieldSet(this, _Screens_guest, false, "f");
    __classPrivateFieldGet(this, _Screens_screen, "f").holds = [];
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_openHere).call(this);
    if (was)
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "connection", { connected: false, left });
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_changed).call(this);
    if (asked)
        __classPrivateFieldGet(this, _Screens_sheet, "f").say("noJoin");
}, _Screens_settle = function _Screens_settle() {
    var _a, _b;
    var _c, _d;
    const s = __classPrivateFieldGet(this, _Screens_screen, "f");
    if (__classPrivateFieldGet(this, _Screens_asks, "f")) {
        if (__classPrivateFieldGet(this, _Screens_asks, "f").as && this.steers)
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
        __classPrivateFieldSet(this, _Screens_asks, { of: 0, scene: "", as: "" }, "f");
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
        own.choice = (_d = (_c = [last(), ...choices.map((c) => c.id)].find((id) => choices.some((c) => c.id === id) && !taken.has(id))) !== null && _c !== void 0 ? _c : (_b = choices[__classPrivateFieldGet(this, _Screens_scenes, "f").findIndex((one) => one.id === own.scene) % choices.length]) === null || _b === void 0 ? void 0 : _b.id) !== null && _d !== void 0 ? _d : "";
    }
}, _Screens_lead = function _Screens_lead() {
    if (__classPrivateFieldGet(this, _Screens_cut, "f"))
        return;
    const { all } = this;
    const first = __classPrivateFieldGet(this, _Screens_pages, "f").find((p) => p.connected && all.some((m) => m.n === p.n && m.screen && !m.screen.steers));
    __classPrivateFieldSet(this, _Screens_leading, !this.n || !!(first === null || first === void 0 ? void 0 : first.you), "f");
}, _Screens_tell = function _Screens_tell() {
    var _a;
    var _b;
    if (!__classPrivateFieldGet(this, _Screens_at, "f"))
        return;
    const now = { screen: __classPrivateFieldGet(this, _Screens_asks, "f") ? null : __classPrivateFieldGet(this, _Screens_screen, "f"), app: __classPrivateFieldGet(this, _Screens_state, "f") };
    const text = JSON.stringify(now);
    if (text === __classPrivateFieldGet(this, _Screens_sent, "f"))
        return;
    __classPrivateFieldSet(this, _Screens_sent, text, "f");
    keep({ at: __classPrivateFieldGet(this, _Screens_at, "f"), guest: __classPrivateFieldGet(this, _Screens_guest, "f"), screen: now.screen });
    __classPrivateFieldSet(this, _Screens_said, (_b = (_a = __classPrivateFieldGet(this, _Screens_shell, "f")) === null || _a === void 0 ? void 0 : _a.here(__classPrivateFieldGet(this, _Screens_at, "f"), now, { keep: GRACE, max: MOST })) !== null && _b !== void 0 ? _b : null, "f");
}, _Screens_lay = function _Screens_lay() {
    const { all, n } = this, [width, height] = __classPrivateFieldGet(this, _Screens_split, "f").size;
    __classPrivateFieldSet(this, _Screens_size, __classPrivateFieldGet(this, _Screens_split, "f").size.join(), "f");
    if (width && height)
        __classPrivateFieldGet(this, _Screens_screen, "f").shape = Math.round(width / height * 100) / 100;
    const shown = __classPrivateFieldGet(this, _Screens_asks, "f") ? [] : shownOn(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), n);
    // One that is only looked at goes where it would leave too little room.
    while (shown.length > 1 && !__classPrivateFieldGet(this, _Screens_instances, "m", _Screens_fits).call(this, shown.length)) {
        const last = shown.map((id) => inputs(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), n, id).length === 0).lastIndexOf(true);
        if (last < 0)
            break;
        shown.splice(last, 1);
    }
    // While the person is asked what this device is to be, what it had waits under the sheet.
    const { steers } = __classPrivateFieldGet(this, _Screens_screen, "f"), views = __classPrivateFieldGet(this, _Screens_asks, "f") ? [] : __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_see).call(this, steers ? [[steers.scene, "steer"]]
        : shown.map((id) => [id, inputs(all, __classPrivateFieldGet(this, _Screens_scenes, "f"), n, id).length ? "act" : "look"]));
    __classPrivateFieldSet(this, _Screens_laying, true, "f");
    __classPrivateFieldGet(this, _Screens_split, "f").show(shown.map((id, i) => { var _a; return (Object.assign(Object.assign({}, __classPrivateFieldGet(this, _Screens_sheet, "f").pane(id)), { element: (_a = views[i]) !== null && _a !== void 0 ? _a : undefined })); }));
    __classPrivateFieldSet(this, _Screens_laying, false, "f");
    if (shown.length > 1)
        __classPrivateFieldGet(this, _Screens_screen, "f").split = __classPrivateFieldGet(this, _Screens_split, "f").now;
    else
        delete __classPrivateFieldGet(this, _Screens_screen, "f").split;
}, _Screens_see = function _Screens_see(now) {
    const { view, area = document.body } = __classPrivateFieldGet(this, _Screens_o, "f");
    if (!view)
        return [];
    const keys = now.map((one) => one.join(" "));
    for (const [key, element] of __classPrivateFieldGet(this, _Screens_views, "f"))
        if (!keys.includes(key)) {
            __classPrivateFieldGet(this, _Screens_views, "f").delete(key);
            element === null || element === void 0 ? void 0 : element.remove();
        }
    return now.map(([scene, as], i) => {
        const key = keys[i], had = __classPrivateFieldGet(this, _Screens_views, "f").get(key);
        if (had !== undefined)
            return had;
        const element = view(scene, as);
        __classPrivateFieldGet(this, _Screens_views, "f").set(key, element);
        if (!element)
            return null;
        if (as === "steer") {
            element.style.position = "absolute";
            lay(element, { x: 0, y: 0, w: 100, h: 100 });
        }
        const frame = framed(element);
        frame === null || frame === void 0 ? void 0 : frame.addEventListener("load", () => __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_within).call(this, frame, scene));
        area.append(element);
        return element;
    });
}, _Screens_within = function _Screens_within(frame, scene) {
    try {
        const page = frame.contentWindow;
        __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_uses).call(this, page, "keydown", "pointerdown");
        page.addEventListener("pointerup", () => { if (!this.inputs(scene).some((by) => by.startsWith("here")))
            __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_keys).call(this); });
    }
    catch (_a) { /* another site's page */ }
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_keys).call(this, true);
}, _Screens_keys = function _Screens_keys(idle = false) {
    var _a, _b, _c;
    var _d;
    const { holds, steers } = __classPrivateFieldGet(this, _Screens_screen, "f"), at = document.activeElement, own = (_d = steers === null || steers === void 0 ? void 0 : steers.scene) !== null && _d !== void 0 ? _d : (_a = holds.find((h) => h.by === "here")) === null || _a === void 0 ? void 0 : _a.scene;
    if (__classPrivateFieldGet(this, _Screens_sheet, "f").shown || (idle || !own) && at && at !== document.body)
        return;
    (_c = framed(__classPrivateFieldGet(this, _Screens_views, "f").get((own !== null && own !== void 0 ? own : (_b = __classPrivateFieldGet(this, _Screens_laid, "f")[0]) === null || _b === void 0 ? void 0 : _b.id) + (steers ? " steer" : " act")))) === null || _c === void 0 ? void 0 : _c.focus();
}, _Screens_changed = function _Screens_changed() {
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_settle).call(this);
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_lead).call(this);
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_lay).call(this);
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_tell).call(this);
    __classPrivateFieldGet(this, _Screens_sheet, "f").draw(); // with the button as it is now, which the app keeps clear of (corner)
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_emit).call(this, "members", { members: this.others });
    __classPrivateFieldGet(this, _Screens_instances, "m", _Screens_draw).call(this);
}, _Screens_draw = function _Screens_draw() {
    var _a, _b;
    const now = this.now(), text = JSON.stringify(now);
    if (text === __classPrivateFieldGet(this, _Screens_drawn, "f"))
        return;
    __classPrivateFieldSet(this, _Screens_drawn, text, "f");
    (_b = (_a = __classPrivateFieldGet(this, _Screens_o, "f")).draw) === null || _b === void 0 ? void 0 : _b.call(_a, now, this);
};
/** Shows the app's scenes on this screen, and on the others the person brings. */
export async function openScreens(o) {
    const own = COPY && location.pathname.startsWith("/apps/") && await served("screens.js").catch(() => null);
    if (own)
        return own.openScreens(o);
    const screens = new Screens(o, COPY ? null : await served("app.js"));
    await screens.start();
    return screens;
}
// ---- The sheet: the same in every app ----
const ICONS = {
    here: "M3 5h18v11H3zM9 20h6M12 16v4",
    pad: "M7 7h10c3 0 4 4 4 7s-3 4-5 1l-1-1H9l-1 1c-2 3-5 2-5-1s1-7 4-7zM8 10v2M7 11h2M16 11h.01",
    device: "M8 2h8a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM11 19h2",
    look: "M2 12s4-6.5 10-6.5S22 12 22 12s-4 6.5-10 6.5S2 12 2 12zM12 9.5a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5z",
    before: "M14.500 6L8.500 12l6 6",
    after: "M9.500 6l6 6-6 6",
    screens: "M3 5h12v9H3zM17 9h4v11h-6v-4M7 18h5",
};
const OWN = `
:host{--_wide:680px}
.open{position:fixed;z-index:2147483647;top:max(10px,env(safe-area-inset-top));right:max(10px,env(safe-area-inset-right));display:flex;align-items:center;gap:5px;min-width:44px;min-height:44px;justify-content:center;padding:0 13px;border-radius:99px;background:rgba(12,14,18,.62);color:#fff}
.open:hover{background:rgba(12,14,18,.82)}
.open i{width:10px;height:10px;border-radius:50%;background:var(--_c)}
.cols{flex-direction:row;gap:28px;align-items:flex-start}
.screens{flex:1;min-width:0;display:flex;flex-wrap:wrap;justify-content:center;gap:16px}
.screen{display:flex;flex-direction:column;gap:8px;max-width:100%}
.screen.me{flex:1 0 100%;gap:12px}
.screen>.dim{text-align:center}
@media ${FLAT}{:host{--_wide:820px}.screen.pair{display:grid;gap:12px 20px}}
.steering{display:flex;align-items:center;justify-content:center;gap:9px;min-height:64px}
.tile.far{opacity:.55}
.tile.far::before{opacity:.09}
.screen:not(.me) .tile{flex-direction:row}
.pick{display:flex;align-items:center;justify-content:space-between;gap:4px;border-radius:12px;background:var(--_raised)}
.pick button{width:44px;height:44px;display:grid;place-items:center;flex:none;border-radius:12px}
.pick button:hover{background:var(--_hover)}
.pick>span{display:flex;align-items:center;justify-content:center;gap:8px;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pick img{height:32px;max-width:64px;object-fit:contain}
.seg button[aria-pressed=false] .n{opacity:.45}
.seg button span:not(.n){min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.shows{display:flex;flex-direction:column;gap:6px}
.join{width:148px;flex:none;display:flex;flex-direction:column;gap:10px;text-align:center}
.join>div:last-child{display:flex;flex-direction:column;gap:8px}
.join .code{display:block;width:148px;height:148px;border-radius:12px;overflow:hidden;background:#fff}
.code img,.big img{display:block;width:100%;height:100%}
.none{display:grid;place-items:center;min-height:132px;padding:10px;border-radius:12px;background:var(--_raised);font-size:14px;text-align:center}
.way{display:flex;align-items:center;gap:14px;width:100%;min-height:84px;padding:12px 16px;border-radius:16px;text-align:left;background:var(--_raised)}
.way:hover{background:var(--_hover)}
.way svg{width:34px;height:34px;stroke-width:1.4}
.way b{display:block;font-size:17px;font-weight:650}
.big{display:block;flex:none;margin:auto;width:min(62vh,100%);aspect-ratio:1;border-radius:14px;overflow:hidden;background:#fff}
input:not([type]){width:100%;min-height:40px;padding:0 8px;border:1px solid var(--_line);border-radius:9px;background:var(--_well);color:var(--_ink);font:inherit;font-size:16px}
@media (max-width:560px){
.cols{flex-direction:column;align-items:stretch;gap:18px}
.screens{flex:none}
.join{width:auto;flex-direction:row;align-items:center;text-align:left}
.join .code{width:112px;height:112px;flex:none}.join>div:last-child{flex:1}
.none{min-height:64px;flex:1}
}
@media (forced-colors:active){.none{border:1px solid}.open i{forced-color-adjust:none}}`;
class Panel {
    constructor(screens, words, button) {
        _Panel_instances.add(this);
        _Panel_s.set(this, void 0);
        _Panel_w.set(this, void 0);
        _Panel_root.set(this, void 0);
        _Panel_button.set(this, void 0);
        _Panel_sheet.set(this, void 0);
        _Panel_status.set(this, el("p", { role: "status", class: "dim", hidden: true }));
        _Panel_pop.set(this, null);
        _Panel_failed.set(this, false);
        _Panel_link.set(this, null);
        _Panel_picture.set(this, "");
        /** The ways others have to that page, and which of them shows. */
        _Panel_ways.set(this, { codes: [] });
        _Panel_way.set(this, 0);
        _Panel_typed.set(this, false);
        /** The page the link opens. */
        _Panel_offered.set(this, "");
        _Panel_note.set(this, "");
        /** The person chose to go on by themselves, though there is another screen. */
        _Panel_apart.set(this, false);
        _Panel_sizes.set(this, false);
        _Panel_told.set(this, false);
        __classPrivateFieldSet(this, _Panel_s, screens, "f");
        __classPrivateFieldSet(this, _Panel_w, words, "f");
        const host = document.createElement("webapps-screens");
        __classPrivateFieldSet(this, _Panel_root, host.attachShadow({ mode: "open" }), "f");
        __classPrivateFieldSet(this, _Panel_button, el("button", { class: "open over", type: "button", "aria-haspopup": "dialog", hidden: !button, click: () => this.open() }), "f");
        __classPrivateFieldGet(this, _Panel_root, "f").append(el("style", {}, STYLE + OWN), __classPrivateFieldGet(this, _Panel_button, "f"));
        __classPrivateFieldSet(this, _Panel_sheet, new Sheet(__classPrivateFieldGet(this, _Panel_root, "f"), {
            label: words.title,
            draw: () => ({
                page: __classPrivateFieldGet(this, _Panel_pop, "f") ? JSON.stringify(__classPrivateFieldGet(this, _Panel_pop, "f")) : screens.asks ? "asks" : "",
                nodes: screens.asks ? __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_asking).call(this) : __classPrivateFieldGet(this, _Panel_pop, "f") ? __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_popped).call(this, __classPrivateFieldGet(this, _Panel_pop, "f")) : __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_whole).call(this),
                first: __classPrivateFieldGet(this, _Panel_pop, "f") || screens.asks ? ".way,.opt,.big" : ".go",
            }),
            back: () => {
                if (!__classPrivateFieldGet(this, _Panel_pop, "f"))
                    return !screens.asks; // it has to be something
                __classPrivateFieldSet(this, _Panel_pop, null, "f");
                this.draw(); // the link is the whole's again
                return false;
            },
            pad: (index) => {
                if (__classPrivateFieldGet(this, _Panel_pop, "f") !== "add")
                    return false;
                if (!screens.screen.holds.some((h) => h.by === "pad:" + index)) {
                    __classPrivateFieldSet(this, _Panel_pop, null, "f");
                    screens.add("pad:" + index);
                }
                return true;
            },
            closed: () => {
                __classPrivateFieldSet(this, _Panel_pop, null, "f");
                this.draw();
            },
        }), "f");
        document.documentElement.append(host);
    }
    get button() { return !__classPrivateFieldGet(this, _Panel_button, "f").hidden; }
    set button(shown) { __classPrivateFieldGet(this, _Panel_button, "f").hidden = !shown; }
    get corner() {
        const { left, right, bottom } = __classPrivateFieldGet(this, _Panel_button, "f").getBoundingClientRect(), room = 6;
        return right ? [Math.ceil(innerWidth - left) + room, Math.ceil(bottom) + room] : [0, 0];
    }
    get shown() { return __classPrivateFieldGet(this, _Panel_sheet, "f").open; }
    /** Whether something happened in the sheet or on its button, and not in the app. */
    has(e) { return e.composedPath().includes(__classPrivateFieldGet(this, _Panel_root, "f").host); }
    /** `sizes`: by a line between scenes, or their handle, and so with where that is. */
    open(sizes = false) {
        __classPrivateFieldSet(this, _Panel_sizes, sizes, "f");
        __classPrivateFieldSet(this, _Panel_note, "", "f");
        __classPrivateFieldSet(this, _Panel_pop, null, "f");
        __classPrivateFieldGet(this, _Panel_sheet, "f").show();
        void __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_gather).call(this);
        this.draw();
    }
    say(note) {
        __classPrivateFieldSet(this, _Panel_note, note, "f");
        __classPrivateFieldGet(this, _Panel_sheet, "f").show();
        this.draw();
    }
    close() {
        __classPrivateFieldSet(this, _Panel_pop, null, "f");
        __classPrivateFieldSet(this, _Panel_note, "", "f");
        __classPrivateFieldGet(this, _Panel_sheet, "f").close();
        this.draw();
    }
    /** A scene on this screen, as the split's picture shows it: with what acts in it. */
    pane(id) {
        var _a;
        const { name, mark, color } = __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, id), by = __classPrivateFieldGet(this, _Panel_s, "f").inputs(id);
        const art = !by.length ? "look" : by.some((b) => b.startsWith("device")) ? "device" : ((_a = by[0]) === null || _a === void 0 ? void 0 : _a.startsWith("pad")) ? "pad" : "here";
        return { id, name, mark, color, d: ICONS[art], about: by.length ? undefined : __classPrivateFieldGet(this, _Panel_w, "f").other };
    }
    /** What can be done with it. */
    acts({ id }) {
        const s = __classPrivateFieldGet(this, _Panel_s, "f"), w = __classPrivateFieldGet(this, _Panel_w, "f"), { holds } = s.screen;
        return [
            ...(s.steerable && s.reaches && s.inputs(id).length ? [{ id: "device-" + id, name: w.withDevice, d: ICONS.device, act: () => __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_show).call(this, { scene: id, had: s.steered }) }] : []),
            // The person's own device keeps a place.
            ...(holds.some((h) => h.scene === id) && (s.guest || holds.length > 1) ? [{ id: "remove-" + id, name: w.remove, d: CLOSE, act: () => s.give(id) }] : []),
        ];
    }
    draw() {
        const { all, scenes, screen, n, near, asks, comes, cut, steered } = __classPrivateFieldGet(this, _Panel_s, "f");
        const w = __classPrivateFieldGet(this, _Panel_w, "f");
        const held = scenes.filter((s) => s.single && holders(all, scenes).has(s.id));
        const others = all.filter((m) => m.n !== n && m.screen && !m.screen.steers).length;
        // The button has a dot for each place that is taken, or else for each screen there is. A device that steers has whom it steers.
        const joins = near && !__classPrivateFieldGet(this, _Panel_apart, "f"), steers = screen.steers && !asks ? __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, screen.steers.scene) : null;
        const dots = joins ? [el("span", {}, w.join)] : steers ? [__classPrivateFieldGet(this, _Panel_instances, "m", _Panel_mark).call(this, steers)] : held.length > 1 ? held.map((s) => el("i", { style: paint(s.color) }))
            : others && !held.length ? [el("span", {}, String(others + 1))] : [];
        __classPrivateFieldGet(this, _Panel_button, "f").setAttribute("aria-label", joins ? w.join : w.title + (steers ? ": " + named(w.steering, steers.name) : dots.length ? ": " + (held.length || others + 1) : ""));
        __classPrivateFieldGet(this, _Panel_button, "f").replaceChildren(drawing(ICONS.screens), ...dots);
        // The one its code was for has come.
        if (typeof __classPrivateFieldGet(this, _Panel_pop, "f") === "object" && __classPrivateFieldGet(this, _Panel_pop, "f") && steered > __classPrivateFieldGet(this, _Panel_pop, "f").had)
            __classPrivateFieldSet(this, _Panel_pop, null, "f");
        if (asks && !comes && !__classPrivateFieldGet(this, _Panel_sheet, "f").open)
            __classPrivateFieldGet(this, _Panel_sheet, "f").show();
        __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_offer).call(this);
        const { open } = __classPrivateFieldGet(this, _Panel_sheet, "f");
        if (__classPrivateFieldGet(this, _Panel_told, "f") !== open)
            __classPrivateFieldGet(this, _Panel_s, "f").over(__classPrivateFieldSet(this, _Panel_told, open, "f"));
        const note = __classPrivateFieldGet(this, _Panel_note, "f") ? w[__classPrivateFieldGet(this, _Panel_note, "f")] : cut ? w.cut : "";
        __classPrivateFieldGet(this, _Panel_status, "f").hidden = !note;
        if (__classPrivateFieldGet(this, _Panel_status, "f").textContent !== note)
            __classPrivateFieldGet(this, _Panel_status, "f").textContent = note;
        __classPrivateFieldGet(this, _Panel_sheet, "f").draw();
    }
}
_Panel_s = new WeakMap(), _Panel_w = new WeakMap(), _Panel_root = new WeakMap(), _Panel_button = new WeakMap(), _Panel_sheet = new WeakMap(), _Panel_status = new WeakMap(), _Panel_pop = new WeakMap(), _Panel_failed = new WeakMap(), _Panel_link = new WeakMap(), _Panel_picture = new WeakMap(), _Panel_ways = new WeakMap(), _Panel_way = new WeakMap(), _Panel_typed = new WeakMap(), _Panel_offered = new WeakMap(), _Panel_note = new WeakMap(), _Panel_apart = new WeakMap(), _Panel_sizes = new WeakMap(), _Panel_told = new WeakMap(), _Panel_instances = new WeakSet(), _Panel_gather = async function _Panel_gather() {
    if (!__classPrivateFieldGet(this, _Panel_s, "f").reaches)
        return;
    __classPrivateFieldSet(this, _Panel_failed, false, "f");
    if (!__classPrivateFieldGet(this, _Panel_s, "f").n && !__classPrivateFieldGet(this, _Panel_apart, "f")) {
        await __classPrivateFieldGet(this, _Panel_s, "f").look();
        if (__classPrivateFieldGet(this, _Panel_s, "f").near && __classPrivateFieldGet(this, _Panel_sheet, "f").open)
            return __classPrivateFieldGet(this, _Panel_s, "f").come();
    }
    __classPrivateFieldSet(this, _Panel_failed, !await __classPrivateFieldGet(this, _Panel_s, "f").together(), "f");
    this.draw();
}, _Panel_show = function _Panel_show(pop) {
    __classPrivateFieldSet(this, _Panel_pop, pop, "f");
    this.draw();
}, _Panel_scene = function _Panel_scene(id) { var _a; return (_a = __classPrivateFieldGet(this, _Panel_s, "f").scenes.find((s) => s.id === id)) !== null && _a !== void 0 ? _a : { id, mark: "?", name: id }; }, _Panel_mark = function _Panel_mark(scene) { return el("span", { class: "n", style: paint(scene.color) }, scene.mark.slice(0, 2)); }, _Panel_offer = function _Panel_offer() {
    const page = __classPrivateFieldGet(this, _Panel_s, "f").asks ? null : typeof __classPrivateFieldGet(this, _Panel_pop, "f") === "object" && __classPrivateFieldGet(this, _Panel_pop, "f") ? __classPrivateFieldGet(this, _Panel_s, "f").link(__classPrivateFieldGet(this, _Panel_pop, "f").scene, "steer") : __classPrivateFieldGet(this, _Panel_s, "f").link();
    if (page && (page === __classPrivateFieldGet(this, _Panel_offered, "f") || !__classPrivateFieldGet(this, _Panel_sheet, "f").open))
        return;
    __classPrivateFieldSet(this, _Panel_offered, page !== null && page !== void 0 ? page : "", "f");
    __classPrivateFieldSet(this, _Panel_link, null, "f");
    __classPrivateFieldSet(this, _Panel_typed, false, "f");
    if (page)
        __classPrivateFieldGet(this, _Panel_s, "f").offer(page, (_link, _picture, ways) => {
            __classPrivateFieldSet(this, _Panel_ways, ways, "f");
            __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_turn).call(this, __classPrivateFieldGet(this, _Panel_way, "f"));
        });
}, _Panel_turn = function _Panel_turn(way) {
    var _a;
    const { codes } = __classPrivateFieldGet(this, _Panel_ways, "f"), { link, picture } = (_a = codes[__classPrivateFieldSet(this, _Panel_way, way % (codes.length || 1), "f")]) !== null && _a !== void 0 ? _a : { link: "", picture: "" };
    __classPrivateFieldSet(this, _Panel_link, link, "f");
    __classPrivateFieldSet(this, _Panel_picture, picture, "f");
    this.draw();
}, _Panel_share = function _Panel_share() {
    const url = __classPrivateFieldGet(this, _Panel_link, "f");
    if (!url)
        return;
    const copy = async () => {
        try {
            await navigator.clipboard.writeText(url);
            __classPrivateFieldSet(this, _Panel_note, "copied", "f");
        }
        catch (_a) {
            __classPrivateFieldSet(this, _Panel_typed, true, "f"); // to be copied by hand
        }
        this.draw();
    };
    if (typeof navigator.share === "function" && navigator.maxTouchPoints > 0) {
        navigator.share({ url }).catch((err) => { if (!(err instanceof DOMException && err.name === "AbortError"))
            void copy(); });
    }
    else
        void copy();
}, _Panel_asking = function _Panel_asking() {
    const s = __classPrivateFieldGet(this, _Panel_s, "f"), w = __classPrivateFieldGet(this, _Panel_w, "f"), { vacant, free: [free] } = s, to = s.toSteer();
    const way = (what, art, name, about) => el("button", { class: "way", type: "button", "data-k": what, click: () => {
            s.be(what);
            if (!s.asks)
                this.close();
        } }, drawing(ICONS[art]), el("span", {}, el("b", {}, name), el("span", { class: "dim" }, about)));
    // A small one beside another screen is most often its controller. Small is this page, not the device: it may be one
    // pane of several, which no page is told.
    const small = Math.min(innerWidth, innerHeight) < 600, mine = small ? "device" : "here";
    const steer = s.steers && vacant && to && way("steer", "pad", w.steer, named(w.steerAbout, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, to.scene).name));
    // Beside the controller, which has its picture on the other screen, this is the picture and the controls on one device.
    const here = !vacant ? s.watches && way("here", "look", w.watch, w.watchAbout)
        : steer && free ? way("here", mine, w.own, named(w.ownAbout, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, free).name))
            : way("here", mine, w.here, free ? named(w.hereAbout, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, free).name) : w.hereAny);
    return [el("div", { class: "head" }, el("h2", {}, document.title || w.join)), __classPrivateFieldGet(this, _Panel_status, "f"),
        !s.n ? el("p", { class: "dim" }, "…") : el("div", { class: "body" }, ...(small ? [steer, here] : [here, steer]), !here && el("p", { class: "none", style: "min-height:84px" }, w.full), el("button", { class: "wide", type: "button", "data-k": "alone", click: () => {
                __classPrivateFieldSet(this, _Panel_apart, true, "f");
                s.leave();
                this.close();
            } }, w.alone))];
}, _Panel_popped = function _Panel_popped(pop) {
    const s = __classPrivateFieldGet(this, _Panel_s, "f"), w = __classPrivateFieldGet(this, _Panel_w, "f"), top = (title, extra) => head(title, w.close, () => __classPrivateFieldGet(this, _Panel_sheet, "f").back(), extra);
    if (pop === "code")
        return [top(w.scan), el("p", { class: "dim" }, s.steerable ? w.scanAbout : w.scanAny), el("div", { class: "body" }, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_code).call(this, true))];
    if (pop === "add") {
        const [free] = s.free;
        if (!free)
            return __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_whole).call(this);
        const option = (key, art, text, does) => el("button", { class: "opt", type: "button", "data-k": key, click: does }, drawing(ICONS[art]), text);
        return [top(w.add, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, free).name), __classPrivateFieldGet(this, _Panel_status, "f"), el("div", { class: "body list" }, el("p", { class: "opt" }, drawing(ICONS.pad), w.addPad), s.reaches && s.steerable && option("device", "device", w.addDevice, () => __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_show).call(this, { scene: "", had: s.steered })), s.shares && option("here", "here", w.addHere, () => {
                __classPrivateFieldSet(this, _Panel_pop, null, "f");
                s.add("here");
            }))];
    }
    const { name } = __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, pop.scene || s.next);
    return [top(name, w.steer), __classPrivateFieldGet(this, _Panel_status, "f"), el("p", { class: "dim" }, named(w.withDeviceAbout, name)), el("div", { class: "body" }, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_code).call(this, true))];
}, _Panel_whole = function _Panel_whole() {
    const s = __classPrivateFieldGet(this, _Panel_s, "f"), w = __classPrivateFieldGet(this, _Panel_w, "f"), { screen, all, n, scenes } = s;
    const screens = all.filter((m) => m.n !== n && m.screen && !m.screen.steers);
    const single = scenes.filter((c) => c.single), taken = single.length - s.free.length;
    const be = (what, name) => el("button", { type: "button", "data-k": "be-" + what, "aria-pressed": String((what === "steer") === !!screen.steers), click: () => s.be(what) }, name);
    return [
        head(w.title, w.close, () => __classPrivateFieldGet(this, _Panel_sheet, "f").back(), single.length ? `${taken}/${single.length}` : screens.length ? String(screens.length + 1) : ""),
        __classPrivateFieldGet(this, _Panel_status, "f"),
        s.guest && s.steers && screen.holds.length < 2 && el("div", { class: "seg", role: "group", "aria-label": w.device }, be("here", w.own), be("steer", w.steer)),
        el("div", { class: "body cols" }, el("div", { class: "screens" }, el("div", { class: screen.steers ? "screen me" : "screen me pair" }, ...(screen.steers ? __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_remote).call(this, screen.steers.scene) : __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_mine).call(this))), ...screens.map((m) => __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_mini).call(this, m))), s.reaches && __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_joining).call(this)),
        el("div", { class: "foot" }, s.guest && el("button", { class: "wide", type: "button", "data-k": "leave", click: () => {
                s.leave();
                this.close();
            } }, w.leave), el("button", { class: "go", type: "button", "data-k": "go", click: () => this.close() }, w.done)),
    ];
}, _Panel_picks = function _Panel_picks() {
    const w = __classPrivateFieldGet(this, _Panel_w, "f");
    const { picks, choices } = __classPrivateFieldGet(this, _Panel_s, "f");
    return picks.map(({ scene, choice }) => {
        var _a;
        const { name = choice, picture: image } = (_a = choices.find((c) => c.id === choice)) !== null && _a !== void 0 ? _a : {};
        const arrow = (key, way) => el("button", { type: "button", "data-k": key + "-" + scene, "aria-label": w[key], click: () => __classPrivateFieldGet(this, _Panel_s, "f").step(scene, way) }, drawing(ICONS[key]));
        return el("div", { class: "pick", role: "group", "aria-label": __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, scene).name }, arrow("before", -1), el("span", { "aria-live": "polite" }, picks.length > 1 && __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_mark).call(this, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, scene)), image && el("img", { src: image, alt: "" }), name), arrow("after", 1));
    });
}, _Panel_remote = function _Panel_remote(id) {
    const scene = __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, id);
    return [el("p", { class: "steering" }, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_mark).call(this, scene), named(__classPrivateFieldGet(this, _Panel_w, "f").steering, scene.name)), ...__classPrivateFieldGet(this, _Panel_instances, "m", _Panel_picks).call(this)];
}, _Panel_mine = function _Panel_mine() {
    const s = __classPrivateFieldGet(this, _Panel_s, "f"), w = __classPrivateFieldGet(this, _Panel_w, "f"), { screen, all, scenes, n, fits } = s;
    const { board, rest, sizes } = s.controls(matchMedia(FLAT).matches ? [Math.min(280, innerWidth / 2 - 136), innerHeight * 0.5]
        : [Math.min(340, innerWidth - 40), Math.min(190, innerHeight * 0.3)]);
    // What there is to choose from: the scenes somebody has, and those that all may use.
    const held = holders(all, scenes), shown = shownOn(all, scenes, n);
    const choice = scenes.filter((c) => !c.single || held.has(c.id)), own = choice.filter((c) => c.single && s.inputs(c.id).length);
    const more = choice.filter((c) => !own.includes(c) && !c.empty && (fits || shown.includes(c.id))), look = screen.shows === "all";
    return [el("p", { class: "dim" }, w.mine), board, el("div", { class: "side" }, ...__classPrivateFieldGet(this, _Panel_instances, "m", _Panel_picks).call(this), ...rest, s.free.length > 0 && screen.holds.length < MAX_PANES && el("button", { class: "wide", type: "button", "data-k": "add", click: () => __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_show).call(this, "add") }, drawing(ADD), w.add), more.length > 0 && choice.length > 1 && el("div", { class: "shows" }, el("p", { class: "dim" }, w.shows), el("div", { class: "seg", role: "group", "aria-label": w.shows }, (look || fits) && el("button", { type: "button", "data-k": "show-all", "aria-pressed": String(look), click: () => s.show("all") }, w.all), ...more.map((c) => el("button", { type: "button", "data-k": "show-" + c.id, "aria-label": c.name,
            "aria-pressed": String(shown.includes(c.id)), click: () => s.show(c.id) }, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_mark).call(this, c), more.length < 4 && el("span", {}, c.name)))))), ...(__classPrivateFieldGet(this, _Panel_sizes, "f") ? sizes : [])];
}, _Panel_mini = function _Panel_mini(m) {
    const { all, scenes } = __classPrivateFieldGet(this, _Panel_s, "f"), screen = m.screen, { layout, sizes, panes, one } = lying(shownOn(all, scenes, m.n), screen);
    const wide = Math.min(116, 76 * screen.shape), { rects } = arrange(layout, panes.length, sizes);
    return el("div", { class: "screen" }, el("div", { class: one ? "board one" : "board", style: `width:${Math.round(wide)}px;height:${Math.round(wide / screen.shape)}px` }, ...panes.map((id, i) => {
        const scene = __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_scene).call(this, id), by = inputs(all, scenes, m.n, id), { x, y, w, h } = rects[i];
        return el("span", { class: by.length ? "tile" : "tile far", role: "img", "aria-label": scene.name, style: `${paint(scene.color)};left:${x}%;top:${y}%;width:${w}%;height:${h}%` }, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_mark).call(this, scene), by.some((b) => b.startsWith("device")) && drawing(ICONS.device));
    })), el("p", { class: "dim" }, __classPrivateFieldGet(this, _Panel_w, "f").screen + (m.connected ? "" : " …")));
}, _Panel_joining = function _Panel_joining() {
    const s = __classPrivateFieldGet(this, _Panel_s, "f"), w = __classPrivateFieldGet(this, _Panel_w, "f");
    if (__classPrivateFieldGet(this, _Panel_failed, "f") && !s.n)
        return el("div", { class: "join" }, el("div", { class: "none" }, w.noJoin), el("div", {}, el("button", { class: "wide", type: "button", "data-k": "again", click: () => void __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_gather).call(this) }, w.again)));
    const ask = __classPrivateFieldGet(this, _Panel_ways, "f").ask;
    if (__classPrivateFieldGet(this, _Panel_link, "f") === "")
        return el("div", { class: "join" }, el("div", { class: "none" }, ask ? w.notYet : SCANNED ? w.onComputer : w.noReach), ask && el("div", {}, el("button", { class: "wide", type: "button", "data-k": "let", click: ask }, w.letIn)));
    return el("div", { class: "join" }, __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_code).call(this, false), el("div", {}, el("p", {}, s.vacant ? w.scan : w.full), s.vacant && el("p", { class: "dim" }, s.steerable ? w.scanAbout : w.scanAny), ...(__classPrivateFieldGet(this, _Panel_link, "f") ? __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_nearby).call(this) : []), ask && el("p", { class: "dim" }, w.paired), ask && el("button", { class: "wide", type: "button", "data-k": "let", click: ask }, w.letIn), __classPrivateFieldGet(this, _Panel_link, "f") && el("button", { class: "wide", type: "button", "data-k": "share", click: () => __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_share).call(this) }, w.share), __classPrivateFieldGet(this, _Panel_typed, "f") && __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_field).call(this)));
}, _Panel_nearby = function _Panel_nearby() {
    const w = __classPrivateFieldGet(this, _Panel_w, "f"), { codes, ask } = __classPrivateFieldGet(this, _Panel_ways, "f");
    return [
        !ask && ON_COMPUTER && el("p", { class: "dim" }, __classPrivateFieldGet(this, _Panel_link, "f").startsWith("http:") ? w.sameNet : w.anyNet),
        codes.length > 1 && el("button", { class: "wide", type: "button", "data-k": "way", click: () => __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_turn).call(this, __classPrivateFieldGet(this, _Panel_way, "f") + 1) }, w.otherWay),
    ];
}, _Panel_field = function _Panel_field() {
    var _a;
    const field = el("input", { readonly: true, value: (_a = __classPrivateFieldGet(this, _Panel_link, "f")) !== null && _a !== void 0 ? _a : "", "aria-label": __classPrivateFieldGet(this, _Panel_w, "f").share, "data-k": "field" });
    field.addEventListener("focus", () => field.select());
    return field;
}, _Panel_code = function _Panel_code(big) {
    const w = __classPrivateFieldGet(this, _Panel_w, "f");
    if (!__classPrivateFieldGet(this, _Panel_link, "f"))
        return el("div", { class: "none" }, __classPrivateFieldGet(this, _Panel_link, "f") === "" ? SCANNED ? w.onComputer : w.noReach : __classPrivateFieldGet(this, _Panel_failed, "f") ? w.noJoin : w.loading);
    return el("button", { class: big ? "big" : "code", type: "button", "data-k": "code", "aria-label": big ? w.smaller : w.bigger,
        click: () => big ? __classPrivateFieldGet(this, _Panel_sheet, "f").back() : __classPrivateFieldGet(this, _Panel_instances, "m", _Panel_show).call(this, "code") }, el("img", { src: __classPrivateFieldGet(this, _Panel_picture, "f"), alt: "" }));
};
