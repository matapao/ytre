// What most apps use of WebApps, in one import:
// `import { load, save, room } from "/.webapps/app.js"`. The app's document and
// folders, the outside addresses its app.json names, and a room that joins this
// page with the pages it invites. It is made of what the shell and the other
// modules have, and it knows no app.
var _a;
var _b;
import { qrImage } from "./qr.js";
import { connect, offer } from "./rooms.js";
// The codes an app can tell errors by: unavailable (this page has no token, or
// the computer doesn't answer), refused (WebApps said no, and its words why),
// limit (too large) and invalid.
const fail = (code, message) => Object.assign(new Error(message), { code });
const pause = (ms) => new Promise(r => setTimeout(r, ms));
const tab = () => sessionStorage, browser = () => localStorage;
function kept(store, key) {
    var _a;
    try {
        return JSON.parse((_a = store().getItem(key)) !== null && _a !== void 0 ? _a : "null");
    }
    catch (_b) {
        return null;
    }
}
function keep(store, key, value) {
    try {
        store().setItem(key, JSON.stringify(value));
    }
    catch (_a) {
        // Off, or full.
    }
}
/** Calls each fn with what it is given. One that fails is reported, and stops no other. */
function tellAll(fns, given) {
    for (const fn of [...fns]) {
        try {
            fn(given());
        }
        catch (err) {
            setTimeout(() => { throw err; }, 0);
        }
    }
}
// ------------------------------------------------------------ requests ---
// An invitation, in the fragment of the page it opens: room, invite and key. It is read as the page loads, before a
// router can write its own there.
const JOIN = "webapps.join";
function invited() {
    const field = new URLSearchParams(location.hash.slice(1)).get(JOIN);
    if (field === null)
        return null;
    const [room = "", invite = "", key = ""] = field.split(".");
    return { room, invite, key };
}
let asked = invited();
addEventListener("hashchange", () => { var _a; asked = (_a = invited()) !== null && _a !== void 0 ? _a : asked; });
const APP = (_b = (_a = /^\/apps\/([a-z0-9-]+)\//.exec(location.pathname)) === null || _a === void 0 ? void 0 : _a[1]) !== null && _b !== void 0 ? _b : "";
// Only index.html is opened with the app's token. The tab keeps it for the
// app's other pages. A page at a public name, or opened by an invitation, has none.
const TOKEN = "webapps.token";
const given = new URLSearchParams(location.hash.slice(1)).get("token");
if (given && !asked)
    keep(tab, TOKEN, given);
const token = asked ? "" : given || kept(tab, TOKEN) || "";
/** Asks this app's own origin for path as fetch does, with the app's token. */
export async function request(path, init = {}) {
    var _a;
    const url = new URL(path, location.href);
    if (url.origin !== location.origin)
        throw fail("invalid", "A request goes to the app's own origin.");
    if (!token)
        throw fail("unavailable", "This page has no token: it is at a public address, or an invitation opened it.");
    const headers = new Headers(init.headers);
    headers.set("Authorization", "Bearer " + token);
    try {
        return await fetch(url.href, Object.assign(Object.assign({ redirect: "error" }, init), { headers }));
    }
    catch (err) {
        if ((_a = init.signal) === null || _a === void 0 ? void 0 : _a.aborted)
            throw err;
        throw fail("unavailable", "The computer doesn't answer.");
    }
}
const OWN = "X-Webapps-Shell"; // on a refusal that is not the outside address's
async function refusal(r) {
    var _a;
    const text = await r.text().catch(() => "");
    let why = text.trim();
    try {
        why = String((_a = JSON.parse(text).error) !== null && _a !== void 0 ? _a : why);
    }
    catch (_b) {
        // Words as they are.
    }
    // 401 is a device that lost its access. 502 to 504 come from what is between it and the computer, unless marked as
    // the shell's own, which couldn't reach an outside address.
    const away = r.status === 401 || r.status >= 502 && !r.headers.has(OWN);
    return fail(r.status === 413 ? "limit" : away ? "unavailable" : "refused", why || `${r.status} ${r.statusText}`);
}
/** What an answer has. The connection can break halfway. */
function body(got) {
    return got.catch(() => { throw fail("unavailable", "The computer doesn't answer."); });
}
/** An answer that is one of the good ones, or also. */
async function ask(path, init, also) {
    const r = await request(path, init);
    if (r.ok || r.status === also)
        return r;
    throw await refusal(r);
}
/** Asks for an outside address by its name in app.json, and is the service's
 * answer. Its Authorization is the page's to give. */
export async function outside(name, init = {}) {
    var _a;
    const headers = new Headers(init.headers), theirs = headers.get("Authorization");
    if (theirs !== null)
        headers.set("X-Authorization", theirs);
    const r = await request(`/shell/apps/${APP}/https/${encodeURIComponent(name)}`, Object.assign(Object.assign({}, init), { headers, method: (_a = init.method) !== null && _a !== void 0 ? _a : (init.body == null ? "GET" : "POST") }));
    if (r.headers.get(OWN) === "refused")
        throw await refusal(r);
    return r;
}
const MAX_FILE = 512 << 20;
export function folder(name) {
    const base = `/shell/folders/${APP}/${encodeURIComponent(name)}`;
    const at = (op, path) => `${base}?op=${op}&path=${encodeURIComponent(path)}`;
    return {
        async list(path = "") {
            const r = await ask(at("list", path), {}, 404);
            return r.ok ? await body(r.json()) : [];
        },
        async read(path) {
            const r = await ask(at("read", path), {}, 404);
            return r.ok ? body(r.blob()) : null;
        },
        async write(path, data) {
            var _a;
            const size = data instanceof Blob ? data.size : typeof data === "string" ? data.length : (_a = data.byteLength) !== null && _a !== void 0 ? _a : 0;
            if (size > MAX_FILE)
                throw fail("limit", "A file has at most 512 MiB.");
            await ask(at("write", path), { method: "POST", body: data });
        },
        async remove() {
            await ask(base, { method: "DELETE" }, 404);
        },
    };
}
const DOCUMENT = "webapps.document";
const KEPT = "webapps-kept-"; // what keep-worker.ts calls the files of an app that this device keeps
const documentPath = `/shell/apps/${APP}/state`;
let latest; // as last read or saved here, which the next save goes over
const documentOf = (v) => { var _a; return (_a = JSON.parse(v.text)) !== null && _a !== void 0 ? _a : {}; };
/** Whether this is an app that the device keeps, opened while the computer is away. It has no token either, and a
 * document saved in this browser would never reach the computer. */
async function keptAway() {
    if (asked || typeof caches === "undefined")
        return false;
    return (await caches.keys().catch(() => [])).some(name => name.startsWith(KEPT));
}
async function read() {
    var _a;
    if (token) {
        const r = await ask(documentPath);
        return { text: await body(r.text()), tag: (_a = r.headers.get("ETag")) !== null && _a !== void 0 ? _a : "" };
    }
    if (await keptAway())
        throw fail("unavailable", "The computer doesn't answer.");
    let text = null;
    try {
        text = localStorage.getItem(DOCUMENT);
    }
    catch (_b) {
        // This browser keeps nothing here.
    }
    return { text: text !== null && text !== void 0 ? text : "null", tag: text !== null && text !== void 0 ? text : "" };
}
/** Saves text over the revision tag names: the new one, or null when that is no longer the document's. */
async function write(text, tag) {
    var _a, _b;
    if (!token) {
        try {
            if (((_a = localStorage.getItem(DOCUMENT)) !== null && _a !== void 0 ? _a : "") !== tag)
                return null;
            localStorage.setItem(DOCUMENT, text);
        }
        catch (_c) {
            throw fail("limit", "This browser has no room for the document.");
        }
        return { text, tag: text };
    }
    const r = await ask(documentPath, { method: "PUT", body: text, headers: { "Content-Type": "application/json", "If-Match": tag } }, 412);
    return r.ok ? { text, tag: (_b = r.headers.get("ETag")) !== null && _b !== void 0 ? _b : "" } : null;
}
/** The app's saved document: {} before the first save. */
export async function load() {
    return documentOf(await read());
}
let saves = [];
let saving = false;
/** Saves the app's document, and is what was saved. A function is given the
 * document as it is now, and again when another page saved meanwhile, so what
 * the other one changed stays. */
export function save(next) {
    return new Promise((done, failed) => {
        saves.push({ next, done, failed });
        if (!saving)
            void saveAll();
    });
}
// One request at a time carries everything asked for since the one before, in
// order: a page that saves faster than the computer answers fills nothing up.
async function saveAll() {
    var _a;
    saving = true;
    while (saves.length) {
        let batch = saves;
        saves = [];
        try {
            for (;;) {
                const now = latest !== null && latest !== void 0 ? latest : await read();
                const good = [];
                let text = now.text;
                for (const s of batch) {
                    try {
                        text = await change(s.next, text);
                        good.push(s);
                    }
                    catch (err) {
                        s.failed(err);
                    }
                }
                batch = good;
                if (!batch.length)
                    break;
                const before = told;
                latest = (_a = await write(text, now.tag)) !== null && _a !== void 0 ? _a : undefined;
                if (latest) {
                    for (const s of batch)
                        s.done(documentOf(latest));
                    // One told of meanwhile may be newer than this page's.
                    if (told === before)
                        announce(latest);
                    else
                        void look();
                    break;
                }
            }
        }
        catch (err) {
            latest = undefined;
            for (const s of batch)
                s.failed(err);
        }
    }
    saving = false; // with nothing between: who heard of its save asks for the next right after
}
const MAX_DOCUMENT = 64 << 20;
async function change(next, text) {
    var _a;
    let made = next;
    if (typeof next === "function") {
        const now = (_a = JSON.parse(text)) !== null && _a !== void 0 ? _a : {}, before = JSON.stringify(now);
        made = await next(now);
        if (made === undefined)
            made = now;
        // As in save(d => d.best = 7), where 7 would be all that is left.
        else if (made !== now && JSON.stringify(now) !== before)
            throw fail("invalid", "The function changed the document and returned something else. Do one of them.");
    }
    const out = JSON.stringify(made);
    if (out === undefined)
        throw fail("invalid", "The document is JSON.");
    if (out.length * 3 > MAX_DOCUMENT && encode(out).length > MAX_DOCUMENT)
        throw fail("limit", "The document has at most 64 MiB.");
    return out;
}
const followers = new Set();
let known; // as the followers last had it
let told = 0; // how many times they were told
let following = false, looking = false, again = false;
/** Calls fn with the app's document, and with each change to it from any page,
 * this one too. What it returns stops that. */
export function follow(fn) {
    followers.add(fn);
    if (!following) {
        following = true;
        void listen();
        void look();
    }
    else if (known) {
        void Promise.resolve().then(() => { if (known && followers.has(fn))
            tellAll([fn], () => documentOf(known)); });
    }
    return () => { followers.delete(fn); };
}
function announce(v) {
    if (!following || (known === null || known === void 0 ? void 0 : known.tag) === v.tag)
        return;
    known = v;
    told++;
    tellAll(followers, () => documentOf(v));
}
// Reads the document until nothing was told meanwhile: an older one is never told after a newer.
async function look() {
    again = true;
    if (looking)
        return;
    looking = true;
    while (again) {
        again = false;
        const before = told;
        try {
            const v = await read();
            if (told !== before)
                again = true;
            else
                announce(v);
        }
        catch (_a) {
            await pause(2000);
            again = followers.size > 0;
        }
    }
    looking = false;
}
async function listen() {
    if (!token) {
        // Another window of this browser saved.
        addEventListener("storage", e => { if (e.key === DOCUMENT || e.key === null)
            void look(); });
        return;
    }
    // It isn't at a public address, so this module can't have it as a part. A browser keeps to a failure under its name.
    let operations;
    for (let n = 0; !operations; n++) {
        try {
            operations = await import("./operations.js" + (n ? "?again=" + n : ""));
        }
        catch (_a) {
            await pause(Math.min(10000, 1000 * 2 ** n));
            void look();
        }
    }
    const hear = (e) => {
        var _a;
        if (e.subject === "document" && ((_a = e.data) === null || _a === void 0 ? void 0 : _a.etag) !== (known === null || known === void 0 ? void 0 : known.tag))
            void look();
    };
    try {
        operations.follow(hear);
    }
    catch (_b) {
        operations.use(token); // this page's address has none
        operations.follow(hear);
    }
}
// ---------------------------------------------------------------- room ---
const PLACE = "webapps.place";
const MOST = 100; // of an app's 128 connections, so that a host that is loaded again and those who wait get one
const PLACES = 252; // the rooms take 253, the host among them, and keep those who are away too
const GRACE = 20 * 60; // seconds a page's place is kept: as long as its room is with nobody there
const AWAY = 30000; // a guest away this long gives its number to one who waits
const ANSWER = 4000; // how long a connection may take to answer once the page is shown again
const MAX_STATE = 4 << 10;
const MAX_MESSAGE = 4 << 20;
const MAX_COPIES = 24 << 20; // of one message to everyone, of the 32 MiB that may wait in all of an app's rooms
const MAX_TEXT = 64 << 10; // JSON past this goes as bytes
const BYTES = 0, JSON_BYTES = 1; // the channels of what goes as bytes
const encode = (text) => new TextEncoder().encode(text);
const codeOf = (err) => { var _a; return String((_a = err === null || err === void 0 ? void 0 : err.code) !== null && _a !== void 0 ? _a : ""); };
/** The answers that say a place or an invitation is over, and not that the room can't be reached now. */
const over = (err) => ["gone", "expired", "forbidden", "invalid"].includes(codeOf(err));
/** Holds name for this page: what lets it go, or null while another page that is shown holds it. */
function hold(name) {
    const locks = navigator.locks;
    if (!locks)
        return Promise.resolve(() => { });
    return new Promise(resolve => {
        locks.request(name, { ifAvailable: true }, lock => {
            if (!lock)
                return resolve(null);
            return new Promise(release => resolve(release));
        }).catch(() => resolve(() => { }));
    });
}
/** Resolves once the page is shown. */
function shown() {
    return new Promise(resolve => {
        const see = () => {
            if (document.hidden)
                return;
            document.removeEventListener("visibilitychange", see);
            resolve();
        };
        document.addEventListener("visibilitychange", see);
        see();
    });
}
let current;
let left = false; // it was left, so the next is a new one
/** The room this page is in: a room of its own, as its host, or that of the
 * page whose invitation opened it, as a guest. It is there at once, connects by
 * itself, and connects again whenever it has to. A page is in one at a time. */
export function room(o = {}) {
    var _a;
    if (!current || current.status === "ended" && left)
        current = meet(Math.min(MOST, Math.max(1, Math.floor((_a = o.guests) !== null && _a !== void 0 ? _a : MOST))), left);
    left = false;
    return current;
}
/** fresh: no place of a room before is taken back. */
function meet(limit, fresh) {
    let invitation = asked;
    const changes = new Set(), messages = new Set();
    const offers = new Set();
    const host = { n: 0, connected: false, state: null };
    let guests = [];
    let you = invitation ? null : host;
    let status = "connecting";
    let client = null; // while this page is in the room
    let place = null;
    let online = false, full = false, ended = false;
    let entering = false;
    let free = null; // lets another page have this one's place
    let holding = false; // it is being asked for
    const taken = new Set(); // places that are over, or that pages shown beside this one took
    let mine = null, text = "null"; // this page's state
    let seats = [], waiting = []; // by the rooms' numbers, as the host gave them
    let people = new Map(); // the guests, by the rooms' numbers
    const away = new Map(); // since when, for the host
    let telling, seating;
    // ---- who is here
    /** The host's in the rooms: the one participant. Every guest is an observer. */
    const lead = () => client === null || client === void 0 ? void 0 : client.members.find(m => !m.observer);
    function see() {
        var _a;
        var _b, _c;
        if (client && online) {
            const members = client.members, first = lead(), says = first === null || first === void 0 ? void 0 : first.state;
            if (!invitation)
                seat(members.filter(m => m.observer));
            else if (says === null || says === void 0 ? void 0 : says.seats)
                ({ seats, waiting = [] } = says);
            host.connected = !!(first === null || first === void 0 ? void 0 : first.connected);
            host.state = invitation ? (_b = says === null || says === void 0 ? void 0 : says.data) !== null && _b !== void 0 ? _b : null : mine;
            const were = people, me = (_a = client.you) === null || _a === void 0 ? void 0 : _a.n;
            people = new Map();
            guests = [];
            seats.forEach((number, i) => {
                var _a;
                var _b;
                const m = members.find(x => x.n === number && x.observer);
                if (!m)
                    return;
                const was = were.get(number);
                const p = (was === null || was === void 0 ? void 0 : was.n) === i + 1 ? was : { n: i + 1, connected: false, state: null };
                p.connected = m.connected;
                p.state = number === me ? mine : (_b = (_a = m.state) === null || _a === void 0 ? void 0 : _a.data) !== null && _b !== void 0 ? _b : null;
                people.set(number, p);
                guests.push(p);
            });
            if (invitation)
                you = (_c = people.get(me !== null && me !== void 0 ? me : 0)) !== null && _c !== void 0 ? _c : null;
            full = !!invitation && waiting.includes(me !== null && me !== void 0 ? me : 0);
        }
        else {
            // Nobody reaches a page that is out of the room.
            for (const p of [host, ...guests])
                p.connected = false;
        }
        status = ended ? "ended" : full ? "full" : online && you ? "open" : "connecting";
        tellAll(changes, () => { });
    }
    // Gives each guest who has none a number: one that is free, or that of the
    // guest who has been away the longest. The room keeps them with the host's
    // state, so a host that is loaded again goes on with the same.
    function seat(there) {
        const now = Date.now(), before = JSON.stringify([seats, waiting]);
        for (const n of [...away.keys()])
            if (!there.some(m => m.n === n && !m.connected))
                away.delete(n);
        for (const m of there)
            if (!m.connected && !away.has(m.n))
                away.set(m.n, now);
        seats = seats.slice(0, limit).map(n => there.some(m => m.n === n) ? n : 0);
        waiting = [];
        for (const m of there) {
            if (!m.connected || seats.includes(m.n))
                continue;
            let at = seats.indexOf(0);
            if (at < 0 && seats.length < limit)
                at = seats.length;
            if (at < 0) {
                const gone = seats.filter(n => { var _a; return now - ((_a = away.get(n)) !== null && _a !== void 0 ? _a : now) >= AWAY; }).sort((a, b) => away.get(a) - away.get(b))[0];
                if (gone !== undefined)
                    at = seats.indexOf(gone);
            }
            if (at < 0)
                waiting.push(m.n);
            else
                seats[at] = m.n;
        }
        if (JSON.stringify([seats, waiting]) !== before)
            tell();
        clearTimeout(seating);
        if (waiting.length)
            seating = setTimeout(see, 1000);
    }
    // This member's state goes whole, so one that didn't go is made good by the next. Each goes to every page there, and all
    // of an app's together may be 8,192 a second: with more pages, each gives its latest less often.
    let toldAt = 0;
    function tell() {
        clearTimeout(telling);
        if (!client || !online)
            return;
        const here = client.members.filter(m => m.connected).length, between = here > 4 ? here ** 2 / 6 : 0, since = Date.now() - toldAt;
        if (since >= 0 && since < between) {
            telling = setTimeout(tell, between - since);
            return;
        }
        toldAt = Date.now();
        const state = invitation ? { data: mine } : { data: mine, seats, waiting };
        try {
            client.state(state);
        }
        catch (_a) {
            telling = setTimeout(tell, 100);
        }
    }
    function hear(number, data) {
        var _a, _b;
        const from = number === ((_a = lead()) === null || _a === void 0 ? void 0 : _a.n) ? 0 : (_b = people.get(number)) === null || _b === void 0 ? void 0 : _b.n;
        if (from !== undefined)
            tellAll(messages, () => ({ from, data }));
    }
    // ---- in and out
    const where = () => invitation ? `${PLACE}.${invitation.room}` : `${PLACE} ${location.pathname.replace(/index\.html$/, "")}`;
    /** The places this browser had here, this tab's own first. */
    function places() {
        var _a;
        const here = place && (invitation ? place.room === invitation.room : place.owner) ? place : null;
        if (fresh)
            return here ? [here] : [];
        const own = here !== null && here !== void 0 ? here : kept(tab, where()), all = (_a = kept(browser, where())) !== null && _a !== void 0 ? _a : [];
        return own ? [own, ...all.filter(p => p.resume !== own.resume)] : all;
    }
    function remember(p) {
        var _a;
        keep(tab, where(), p);
        keep(browser, where(), [p, ...((_a = kept(browser, where())) !== null && _a !== void 0 ? _a : []).filter(x => x.resume !== p.resume)].slice(0, 8));
    }
    function forget(p) {
        var _a;
        var _b;
        taken.add(p.resume);
        if (((_a = kept(tab, where())) === null || _a === void 0 ? void 0 : _a.resume) === p.resume)
            keep(tab, where(), null);
        keep(browser, where(), ((_b = kept(browser, where())) !== null && _b !== void 0 ? _b : []).filter(x => x.resume !== p.resume));
    }
    async function enter() {
        if (entering)
            return;
        entering = true;
        for (let wait = 250; !ended && !client; wait = Math.min(10000, wait * 2)) {
            await shown();
            try {
                await join();
                break;
            }
            catch (err) {
                if (invitation && over(err))
                    ended = true;
                full = codeOf(err) === "full";
                see();
            }
            await pause(wait);
        }
        entering = false;
    }
    // Takes back a place this browser had, unless a page that is shown has it, or else a new one.
    async function join() {
        var _a, _b;
        var _c;
        const c = await connect();
        if (ended)
            return c.end(); // left before it was in
        let got, letGo = null;
        try {
            const from = invitation;
            for (const p of places()) {
                if (taken.has(p.resume))
                    continue;
                letGo = await hold(PLACE + " " + p.resume);
                if (!letGo)
                    continue;
                try {
                    await c.join({ room: p.room, resume: p.resume, key: p.key });
                    got = p;
                    break;
                }
                catch (err) {
                    letGo();
                    letGo = null;
                    if (!over(err))
                        throw err;
                    forget(p);
                }
                // The room may still be there for its owner.
                if (p.owner) {
                    const w = await c.join({ room: p.room, owner: p.owner, key: p.key }).catch((err) => {
                        if (!over(err))
                            throw err;
                    });
                    if (w)
                        got = Object.assign(Object.assign({}, p), { resume: w.resume });
                    if (got)
                        break;
                }
            }
            if (!got && from) {
                const w = await c.join(Object.assign(Object.assign({}, from), { observer: true }));
                got = Object.assign(Object.assign({}, from), { resume: w.resume });
            }
            else if (!got) {
                const o = await c.open({ participants: 1, observers: PLACES, grace: GRACE, sealed: true });
                const w = await c.join({ room: o.room, owner: o.owner, key: o.key });
                got = { room: o.room, invite: o.invite, key: o.key, owner: o.owner, resume: w.resume };
            }
            if (ended) {
                letGo === null || letGo === void 0 ? void 0 : letGo();
                void part(got, c);
                return;
            }
            if (from !== invitation)
                throw fail("closed", "This page went elsewhere.");
        }
        catch (err) {
            letGo === null || letGo === void 0 ? void 0 : letGo();
            c.end();
            throw err;
        }
        if (got.room !== (place === null || place === void 0 ? void 0 : place.room)) {
            // The numbers are the room's own. A host that is back has them in its state there.
            seats = (_c = (_b = (_a = c.you) === null || _a === void 0 ? void 0 : _a.state) === null || _b === void 0 ? void 0 : _b.seats) !== null && _c !== void 0 ? _c : [];
            people = new Map();
            away.clear();
        }
        place = got;
        client = c;
        online = true;
        // What is sent to this page from now on is heard: nothing is waited for since it joined.
        listenTo(c);
        if (letGo) {
            remember(got);
            if (document.hidden)
                letGo();
            else
                free = letGo;
        }
        else {
            const mine = got;
            holding = true;
            void hold(PLACE + " " + mine.resume).then(release => {
                holding = false;
                if (!ended && place === mine)
                    remember(mine);
                if (c === client && place === mine && !document.hidden)
                    free = release;
                else
                    release === null || release === void 0 ? void 0 : release();
            });
        }
        // The page is new, or was out of the room: what the room has of it may be old.
        tell();
        see();
        for (const o of offers)
            o.start();
    }
    function listenTo(c) {
        const here = (fn) => (e) => { if (c === client)
            fn(e); };
        c.on("members", here(see));
        c.on("state", here(e => { var _a; if (e.from !== ((_a = c.you) === null || _a === void 0 ? void 0 : _a.n))
            see(); }));
        c.on("message", here(e => hear(e.from, e.data)));
        c.on("bytes", here(e => {
            try {
                hear(e.from, e.channel === JSON_BYTES ? JSON.parse(new TextDecoder().decode(e.bytes)) : e.bytes.slice());
            }
            catch (_a) {
                // Not of this module.
            }
        }));
        c.on("refused", here(() => {
            clearTimeout(telling);
            telling = setTimeout(tell, 1000);
        }));
        c.on("closed", here(() => back()));
        c.on("connection", here(e => {
            online = e.connected;
            if (e.connected)
                tell();
            see();
            if (e.connected || e.code === 4002)
                return; // closed comes next
            if (!c.ended) {
                // It connects again by itself. A hidden page waits until it is shown: another may have its place by then.
                if (document.hidden)
                    back();
                return;
            }
            // Another page took this one's place, or the connection broke. One that is shown goes on in a place of its own.
            if (document.hidden)
                return;
            if (e.code === 4001 && place)
                taken.add(place.resume);
            back(1000);
        }));
    }
    /** Gives p up for good, and ends the room if it is its owner's, as soon as the rooms can be reached. */
    async function part(p, at) {
        let c = at;
        for (let wait = 250;; wait = Math.min(10000, wait * 2)) {
            try {
                c !== null && c !== void 0 ? c : (c = await connect());
                if (p.owner)
                    await c.close(p.room, p.owner);
                else {
                    if (!c.you)
                        await c.join({ room: p.room, resume: p.resume, key: p.key });
                    await c.leave();
                }
                break;
            }
            catch (err) {
                if (over(err))
                    break;
            }
            c === null || c === void 0 ? void 0 : c.end();
            c = null;
            await pause(wait);
        }
        c === null || c === void 0 ? void 0 : c.end();
        forget(p);
    }
    /** Out of the room, and in again. */
    function back(wait = 0) {
        client === null || client === void 0 ? void 0 : client.end();
        client = null;
        online = false;
        free === null || free === void 0 ? void 0 : free();
        free = null;
        if (ended)
            return;
        see();
        if (wait)
            setTimeout(() => void enter(), wait);
        else
            void enter();
    }
    // A place is the page's that is shown. One that is hidden goes on, but lets
    // another page of this browser have it, as when the same phone scans again.
    async function turned() {
        if (ended)
            return;
        if (document.hidden) {
            free === null || free === void 0 ? void 0 : free();
            free = null;
            if (client && !online && !client.ended)
                back();
            return;
        }
        const c = client;
        if (!c || !place || free || holding)
            return;
        const letGo = await hold(PLACE + " " + place.resume);
        if (c !== client || document.hidden)
            return letGo === null || letGo === void 0 ? void 0 : letGo();
        if (!letGo || c.ended) {
            letGo === null || letGo === void 0 ? void 0 : letGo();
            return back();
        }
        free = letGo;
        // A phone that slept may have a connection that is gone and doesn't know.
        const late = setTimeout(() => { if (c === client)
            back(); }, ANSWER);
        c.time().then(() => clearTimeout(late), () => clearTimeout(late));
    }
    // The page's address was given another invitation, which loads nothing.
    function moved() {
        const next = invited();
        if (!next || next.room === (invitation === null || invitation === void 0 ? void 0 : invitation.room) && next.invite === invitation.invite)
            return;
        invitation = asked = next;
        ended = false; // the one before may no longer have worked
        you = null;
        guests = [];
        back();
    }
    document.addEventListener("visibilitychange", turned);
    addEventListener("hashchange", moved);
    void enter();
    // ---- what the app does
    return {
        get status() { return status; },
        get host() { return host; },
        get guests() { return guests; },
        get you() { return you; },
        state(data) {
            const next = JSON.stringify(data);
            if (next === undefined)
                throw fail("invalid", "A state is JSON.");
            if (encode(next).length > MAX_STATE)
                throw fail("limit", "A state has at most 4 KiB.");
            if (next === text)
                return;
            text = next;
            mine = JSON.parse(next);
            if (you)
                you.state = mine;
            tell();
        },
        send(data, { to, droppable = false } = {}) {
            const raw = ArrayBuffer.isView(data) ? new Uint8Array(data.buffer, data.byteOffset, data.byteLength) :
                data instanceof ArrayBuffer ? new Uint8Array(data) : null;
            const json = raw ? "" : JSON.stringify(data);
            if (json === undefined)
                throw fail("invalid", "A message is JSON or bytes.");
            const bytes = raw !== null && raw !== void 0 ? raw : encode(json);
            if (bytes.length > MAX_MESSAGE)
                throw fail("limit", "A message has at most 4 MiB.");
            const others = to === undefined ? [host, ...guests].filter(m => m !== you && m.connected).length : 1;
            if (bytes.length * others > MAX_COPIES)
                throw fail("limit", "A message has at most 24 MiB in all its copies.");
            if (status !== "open" || !client)
                return false;
            let one;
            if (to !== undefined) {
                const m = to === 0 ? lead() : client.members.find(x => x.n === seats[to - 1]);
                if (!(m === null || m === void 0 ? void 0 : m.connected))
                    return false;
                one = m.n;
            }
            try {
                const address = one === undefined ? {} : { to: one };
                if (raw || droppable || bytes.length > MAX_TEXT)
                    return client.sendBytes(bytes, Object.assign(Object.assign({}, address), { channel: raw ? BYTES : JSON_BYTES, droppable }));
                client.send(data, address);
                return true;
            }
            catch (_a) {
                return false; // the connection is going, or too much waits
            }
        },
        on(type, fn) {
            const set = type === "change" ? changes : messages;
            set.add(fn);
            return () => { set.delete(fn); };
        },
        invite(page, show) {
            const url = new URL(page, location.href);
            if (url.origin !== location.origin)
                throw fail("invalid", "An invitation opens a page of this app.");
            // Not this page's token, nor an invitation it came by.
            const own = url.hash.slice(1).split("&").filter(f => f && !f.startsWith("token=") && !f.startsWith(JOIN + "=")).join("&");
            let offered = "", stop = () => { };
            const entry = {
                start() {
                    if (!place || place.room === offered)
                        return;
                    offered = place.room;
                    stop();
                    url.hash = (own ? own + "&" : "") + `${JOIN}=${place.room}.${place.invite}.${place.key}`;
                    stop = offer(url.href, link => show(link, link && qrImage(link, "#fff")));
                },
                end() {
                    offers.delete(entry);
                    stop();
                },
            };
            offers.add(entry);
            entry.start();
            return entry.end;
        },
        leave() {
            if (left && ended)
                return;
            const p = ended ? null : place, c = client;
            ended = left = true;
            full = false;
            client = null;
            online = false;
            clearTimeout(telling);
            clearTimeout(seating);
            free === null || free === void 0 ? void 0 : free();
            free = null;
            for (const o of offers)
                o.end();
            if (p)
                void part(p, c);
            document.removeEventListener("visibilitychange", turned);
            removeEventListener("hashchange", moved);
            see();
        },
    };
}
