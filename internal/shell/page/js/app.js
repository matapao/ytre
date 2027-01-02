// What most apps use of WebApps, in one import:
// `import { load, save, send, listen } from "/.webapps/app.js"`. The app's
// document and folders, the outside addresses its app.json names, and the names
// its pages meet by, on any device. It is made of what the shell and the other
// modules have, and it knows no app.
var _a, _b, _c;
var _d, _e, _f, _g;
import { decode, encode, Names, newKey, offer, over, readKey, secret } from "./names.js";
import { qrImage } from "./qr.js";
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
/** Reports what went wrong as the browser reports a page's errors. */
const report = (err) => { setTimeout(() => { throw err; }, 0); };
/** Calls each fn. One that fails is reported, and stops no other. */
function tellAll(fns, call) {
    for (const fn of [...fns]) {
        try {
            call(fn);
        }
        catch (err) {
            report(err);
        }
    }
}
// ------------------------------------------------------------ requests ---
// An invitation, in the fragment of the page it opens: a namespace and a secret. Where the names are the inviting page's
// own, "~" and its number come first, and the key that seals them last. It is read as the page loads, before a router
// can write its own there.
const JOIN = "webapps.join";
function invitation() {
    var _a;
    const field = new URLSearchParams(location.hash.slice(1)).get(JOIN);
    if (field === null)
        return null;
    const [, by = "", at = "", secret = "", seal = ""] = (_a = /^(?:(~[\w-]{16})\.)?([^:]*):([^:]*)(?::(.*))?$/.exec(field)) !== null && _a !== void 0 ? _a : [];
    return { field, by, at, secret, seal };
}
const asked = invitation();
addEventListener("hashchange", () => {
    const next = invitation();
    if (next && next.field !== (asked === null || asked === void 0 ? void 0 : asked.field))
        location.reload();
});
const APP = (_d = (_a = /^\/apps\/([a-z0-9-]+)\//.exec(location.pathname)) === null || _a === void 0 ? void 0 : _a[1]) !== null && _d !== void 0 ? _d : "";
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
    if (over(out, MAX_DOCUMENT))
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
        void hearOfSaves();
        void look();
    }
    else if (!known) {
        void look(); // the first read may have failed, and nobody was left to read again for
    }
    else {
        void Promise.resolve().then(() => { if (known && followers.has(fn))
            tellAll([fn], f => f(documentOf(known))); });
    }
    return () => { followers.delete(fn); };
}
function announce(v) {
    if (!following || (known === null || known === void 0 ? void 0 : known.tag) === v.tag)
        return;
    known = v;
    told++;
    tellAll(followers, fn => fn(documentOf(v)));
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
async function hearOfSaves() {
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
// --------------------------------------------------------------- names ---
const MAX_NAME = 200; // of the 255 a name has, before the number of the page whose it is
const MAX_ABOUT = 8 << 10;
const MAX_MESSAGE = 5000000;
const KEEP = 30; // seconds a page that went away stays among those who are here
const AGAIN = 20 * 60; // seconds a page that opens is the one that was there before, at most
const ANSWER = 4000; // how long a connection may take to answer once the page is shown again
const OVER = 5000; // how long an invitation is tried before it is over: the page that gave it may be on its way back
/** The namespace that the invitation this page was opened by is to. "" for any other page. */
export const invited = (_e = asked === null || asked === void 0 ? void 0 : asked.at) !== null && _e !== void 0 ? _e : "";
const under = (name, namespace) => name === namespace || name.startsWith(namespace + ".");
const wild = (name) => /[*>]/.test(name);
/** The name, if it is one: words of letters, digits, "-" and "_" with dots between. In a pattern "*" stands for a word, and a last ">" for all that follow. */
function checked(name, pattern = false) {
    if (typeof name !== "string" || name.length > MAX_NAME || !(pattern ? /^([\w-]+|\*)(\.([\w-]+|\*))*(\.>)?$|^>$/ : /^[\w-]+(\.[\w-]+)*$/).test(name))
        throw fail("invalid", `"${String(name)}" isn't a name: words of letters, digits, "-" and "_" with dots between, ${MAX_NAME} characters at most.`);
    return name;
}
function takes(pattern, name) {
    const words = name.split(".");
    return pattern.split(".").every((w, i, all) => w === ">" ? words.length > i :
        (w === "*" ? i < words.length : w === words[i]) && (i < all.length - 1 || words.length === all.length));
}
function jsonOf(value, what) {
    const text = JSON.stringify(value);
    if (text === undefined)
        throw fail("invalid", `${what} is JSON.`);
    return text;
}
const PLACE = "webapps.page " + (asked ? `${asked.by}.${asked.at}` : location.pathname.replace(/index\.html$/, "")) // whoever's invitation it is
    + ((_g = (_c = /\.[2-9]$/.exec((_f = (_b = globalThis.window) === null || _b === void 0 ? void 0 : _b.name) !== null && _f !== void 0 ? _f : "")) === null || _c === void 0 ? void 0 : _c[0]) !== null && _g !== void 0 ? _g : ""); // the shell calls an app's second frame in a tab app.2
let self = null;
let free = null; // lets another page of this browser be it
const taken = new Set(); // those that other pages are, though this one was shown
let turn = Promise.resolve(); // one lock at a time is asked for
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
const there = (p) => p !== null && Date.now() - p.at < AGAIN * 1000;
const others = (key = "") => { var _a; return ((_a = kept(browser, PLACE)) !== null && _a !== void 0 ? _a : []).filter(p => there(p) && p.key !== key); };
function remember(me) {
    me.at = Date.now();
    keep(tab, PLACE, me);
    keep(browser, PLACE, [me, ...others(me.key)].slice(0, 8));
}
/** Is a page this browser had here, this tab's own first, unless one that is shown is that now. Else it is a new one. */
async function become() {
    if (self && free)
        return self;
    const was = self !== null && self !== void 0 ? self : kept(tab, PLACE), mine = self || there(was) ? was : null;
    for (const me of [...mine ? [mine] : [], ...others(mine === null || mine === void 0 ? void 0 : mine.key), { key: secret(), seal: newKey(), invites: {}, at: 0 }]) {
        const got = taken.has(me.key) ? null : await hold("webapps.page " + me.key);
        if (!got)
            continue;
        if (document.hidden)
            got();
        else
            free = got;
        self = me;
        break;
    }
    remember(self);
    return self;
}
function letGo() {
    free === null || free === void 0 ? void 0 : free();
    free = null;
}
// ---- in and out
let client = null; // while this page is connected
let own = false; // it may use the app's own names
let inside = false; // and those it was invited to
let closed = false; // the invitation no longer works
let entering = false, since = 0, wait = 250;
/** Whether a name is in the namespace this page was invited to. */
const theirs = (name) => asked !== null && under(name, asked.at);
/** A name as the computer has it. A page of the person's own has the app's names. Any other has those of the namespace it
 * was invited to, and the rest are its own, by its number. */
function full(name) {
    if (theirs(name) && asked.by)
        return `${asked.by}.${name}`;
    return own || theirs(name) ? name : `~${client.me}.${name}`;
}
const short = (name) => name[0] === "~" ? name.slice(18) : name;
async function enter() {
    if (entering)
        return;
    entering = true;
    while (!client) {
        await shown();
        const c = new Names(location.origin.replace(/^http/, "ws") + "/.webapps/names", {
            got: m => { if (c === client)
                hear(m); },
            who: at => { if (c === client)
                see(short(at)); },
            refused: (name, why) => { if (c === client)
                report(fail(why.code, `Nobody got what was sent on ${short(name)}: ${why.message}.`)); },
            lost: code => {
                if (c !== client)
                    return;
                // Another page is this one, though this one is shown: it goes on as a new one.
                if (code === 4001 && self && !document.hidden) {
                    taken.add(self.key);
                    letGo();
                    self = null;
                }
                back();
            },
        });
        try {
            const me = await (turn = turn.then(become, become));
            await c.start();
            own = await c.be(me.key, token, !since);
            // A page of the person's own never goes on as a stranger: its token no longer holds.
            if (token && !own)
                throw fail("unavailable", "This page has to be loaded again.");
            if (!own)
                c.seals.set("~" + c.me, await readKey(me.seal));
            if (!c.connected)
                throw fail("unavailable", "The connection went.");
            client = c;
            since = Date.now();
        }
        catch (_a) {
            c.end();
            await pause(wait);
            wait = Math.min(10000, wait * 2);
        }
    }
    entering = false;
    for (const all of Object.values(heard))
        all.clear();
    for (const p of places.values())
        Object.assign(p, { said: "", asked: 0 });
    inside = !(asked === null || asked === void 0 ? void 0 : asked.at) || own && !asked.by;
    settle();
    if (!inside)
        void admit(client, asked);
}
/** Has this page let in by its invitation. The page that gave it may be on its way back, so it is tried again. After a
 * while it is over until then, and the names of this page's own are there all the time. */
async function admit(c, { by, at, secret, seal }) {
    const began = Date.now();
    for (let wait = 250; c === client; wait = Math.min(10000, wait * 2)) {
        try {
            if (by)
                c.seals.set(by, await readKey(seal));
            await c.ask("enter", { at: by ? `${by}.${at}` : at, invite: secret });
            if (c !== client)
                return;
            inside = true;
            closed = false;
            return settle();
        }
        catch (_a) {
            // It doesn't hold now, or the connection went.
        }
        const left = began + OVER - Date.now();
        if (c === client && !closed && left <= 0) {
            closed = true;
            seeAll();
        }
        await pause(closed ? wait : Math.min(wait, left));
    }
}
/** Out, and in again. */
function back() {
    client === null || client === void 0 ? void 0 : client.end();
    client = null;
    seeAll();
    // One that breaks as soon as it is made is made less and less often.
    if (Date.now() - since > 10000)
        wait = 250;
    if (entering)
        return;
    setTimeout(() => void enter(), wait);
    wait = Math.min(10000, wait * 2);
}
// This page is the one that is shown. One that is hidden goes on, but lets another page of this browser be it, as when
// the same phone scans again.
function turned() {
    if (document.hidden) {
        if (self && free)
            remember(self);
        return letGo();
    }
    const c = client;
    if (!c)
        return;
    turn = turn.then(async () => {
        if (c !== client || document.hidden || free)
            return;
        const got = await hold("webapps.page " + self.key);
        if (c !== client || document.hidden)
            return got === null || got === void 0 ? void 0 : got();
        if (!got)
            return back();
        free = got;
        // A phone that slept may have a connection that is gone and doesn't know.
        const late = setTimeout(() => { if (c === client)
            back(); }, ANSWER);
        c.ask("time").catch(() => { }).then(() => clearTimeout(late));
    });
}
// ---- what the app asked for, and what the computer was told of it on this connection
const listening = new Map(), seeing = new Map();
const places = new Map();
const offers = new Set();
const heard = { names: new Set(), lists: new Set(), invites: new Set() };
let started = false, settling = false;
/** Has the computer told what changed, once whoever calls has gone on or sends something. */
function settle() {
    if (!started) {
        started = true;
        document.addEventListener("visibilitychange", turned);
        setInterval(() => { if (self && free)
            remember(self); }, 60000);
        void enter();
    }
    if (settling)
        return;
    settling = true;
    void Promise.resolve().then(tell);
}
/** Tells the computer what changed: names first, so that nothing is missed of those who hear that this page is here. */
function tell() {
    if (!settling)
        return;
    settling = false;
    const c = client;
    if (!c)
        return;
    const has = (names) => [...names].filter(n => inside || !theirs(n));
    const ask = (what, fields) => c.ask(what, fields).catch((err) => { if (c === client)
        report(err); });
    changed(heard.names, has(listening.keys()), (names, off) => { void ask("listen", { names: names.map(full), off }); });
    changed(heard.lists, has(seeing.keys()), (all, off) => {
        for (const at of all) {
            if (off)
                were.delete(at);
            void ask("who", { at: full(at), off });
        }
    });
    changed(heard.invites, has([...offers].map(o => o.namespace)), (all, off) => { for (const at of all)
        void give(c, at, off); });
    for (const at of has(places.keys()))
        say(at, places.get(at));
}
/** Tells of what is wanted now and was not, or the other way. */
function changed(had, want, tell) {
    const now = new Set(want), more = [...now].filter(n => !had.has(n)), less = [...had].filter(n => !now.has(n));
    if (less.length)
        tell(less, true);
    if (more.length)
        tell(more, false);
    for (const n of less)
        had.delete(n);
    for (const n of more)
        had.add(n);
}
/** Says what this page says of itself, whole, so what didn't go is made good by the next. Each goes to every page there, and
 * all of an app's together may be 8,192 a second: with more pages, each says it less often. */
function say(at, p) {
    const c = client;
    if (!c || places.get(at) !== p || p.said === p.text || p.waits || p.asked > 7)
        return;
    p.said = p.text;
    p.asked++;
    const wait = (ms) => {
        p.waits = true;
        setTimeout(() => { p.waits = false; say(at, p); }, ms);
    };
    c.ask("here", { at: full(at), about: p.about, keep: p.keep, max: p.max }).then(({ of = 1 }) => {
        if (c !== client)
            return;
        Object.assign(p, { asked: p.asked - 1, every: of > 4 ? of ** 2 / 6 : 0, full: false });
        say(at, p);
    }, (err) => {
        if (c !== client)
            return;
        p.asked--;
        if (!["full", "limit"].includes(String(err.code)))
            return report(err);
        const was = p.full;
        Object.assign(p, { said: "", full: true });
        if (!was)
            see(at);
        if (!p.waits)
            wait(1000);
    });
    if (p.every)
        wait(p.every);
}
/** Lets in who has the secret of an invitation to a namespace, and has the link shown. With off, no longer. */
async function give(c, at, off) {
    var _a;
    let field = (asked === null || asked === void 0 ? void 0 : asked.at) === at ? asked.field : "";
    if (!field) {
        const me = self, invite = (_a = me.invites[at]) !== null && _a !== void 0 ? _a : secret();
        if (!me.invites[at]) {
            me.invites = Object.fromEntries([...Object.entries(me.invites).slice(-7), [at, invite]]);
            remember(me);
        }
        try {
            await c.ask("invite", { at: full(at), invite, off });
        }
        catch (err) {
            if (c === client)
                report(err);
            return;
        }
        field = own ? `${at}:${invite}` : `~${c.me}.${at}:${invite}:${me.seal}`;
    }
    if (!off)
        for (const o of offers)
            if (o.namespace === at)
                o.start(field);
}
// ---- what the app hears
function hear(m) {
    const name = short(m.name);
    let data;
    try {
        data = m.json ? JSON.parse(decode(m.data)) : m.data.slice();
    }
    catch (_a) {
        return; // not of this module
    }
    for (const [pattern, fns] of listening)
        if (pattern === name || wild(pattern) && takes(pattern, name))
            tellAll(fns, fn => fn(data, { name, from: m.from }));
}
const were = new Map(); // who was here, for while this page has no connection
function see(at, only) {
    var _a;
    var _b;
    const fns = only !== null && only !== void 0 ? only : seeing.get(at);
    if (!fns)
        return;
    const c = client, now = c === null || c === void 0 ? void 0 : c.pages(full(at)), waits = places.get(at), over = closed && theirs(at);
    if (now)
        were.set(at, [...now.values()].map(({ id, n, connected, about = null }) => ({ id, n, connected, about, you: id === c.me })));
    else if (over)
        were.set(at, []);
    else
        were.set(at, ((_b = were.get(at)) !== null && _b !== void 0 ? _b : []).map(p => (Object.assign(Object.assign({}, p), { connected: false }))));
    const pages = were.get(at);
    const status = now ? (waits === null || waits === void 0 ? void 0 : waits.full) ? "full" : waits && !((_a = now.get(c.me)) === null || _a === void 0 ? void 0 : _a.connected) ? "connecting" : "open" : over ? "closed" : "connecting";
    tellAll(fns, fn => fn(pages, status));
}
function seeAll() {
    for (const at of seeing.keys())
        see(at);
}
// ---- what the app does
function add(to, key, fn) {
    var _a;
    const fns = (_a = to.get(key)) !== null && _a !== void 0 ? _a : new Set();
    to.set(key, fns.add(fn));
    settle();
    return () => {
        if (fns.delete(fn) && !fns.size && to.get(key) === fns)
            to.delete(key);
        settle();
    };
}
/** Sends JSON or bytes on a name, to every other page that listens to it or to one of them, by its id: whether it went. It
 * doesn't while this page has no connection. A droppable one is left out for those who are behind. */
export function send(name, data, { to, droppable = false } = {}) {
    checked(name);
    if (to !== undefined && !(typeof to === "string" && /^[\w-]{16}$/.test(to)))
        throw fail("invalid", "A message goes to one page by its id.");
    const raw = ArrayBuffer.isView(data) ? new Uint8Array(data.buffer, data.byteOffset, data.byteLength) :
        data instanceof ArrayBuffer ? new Uint8Array(data) : null;
    const bytes = raw !== null && raw !== void 0 ? raw : encode(jsonOf(data, "What isn't bytes"));
    if (bytes.length > MAX_MESSAGE)
        throw fail("limit", "A message has at most 5 MB.");
    if (!started)
        settle();
    tell(); // what this page said before it is told before it
    return client !== null && (inside || !theirs(name)) && client.send(full(name), bytes, { to, json: !raw, droppable });
}
/** Calls fn with each message on a name from now on: a Uint8Array for bytes, and else what was sent. In the name "*" stands
 * for one word, and a last ">" for all that follow. What it returns stops that. */
export function listen(name, fn) {
    return add(listening, checked(name, true), fn);
}
/** Says that this page is here in a namespace, and what it says of itself: JSON that everyone who follows who is there gets,
 * also those who come later. Again changes what it says. A page that goes away stays for keep seconds, 20 minutes at most.
 * With max, this page waits while as many are there. What it returns takes it away. */
export function here(namespace, about = null, { keep = KEEP, max = 0 } = {}) {
    var _a;
    checked(namespace);
    const said = jsonOf(about, "What a page says of itself");
    if (over(said, MAX_ABOUT))
        throw fail("limit", "What a page says of itself has at most 8 KiB.");
    keep = Math.min(AGAIN, keep);
    const p = (_a = places.get(namespace)) !== null && _a !== void 0 ? _a : { about: null, text: "", keep, max, said: "", asked: 0, every: 0, waits: false, full: false };
    p.about = JSON.parse(said);
    p.text = JSON.stringify([said, keep, max]);
    p.keep = keep;
    p.max = max;
    places.set(namespace, p);
    settle();
    return () => {
        if (places.get(namespace) !== p)
            return;
        places.delete(namespace);
        if (client)
            void client.ask("here", { at: full(namespace), off: true }).catch(() => { });
        see(namespace);
    };
}
/** Calls fn with who is here in a namespace, and how this page stands there: now, and with each change. Whoever has been
 * connected the longest comes first, for every page. What it returns stops that. */
export function who(namespace, fn) {
    const stop = add(seeing, checked(namespace), fn);
    void Promise.resolve().then(() => { var _a; if ((_a = seeing.get(namespace)) === null || _a === void 0 ? void 0 : _a.has(fn))
        see(namespace, new Set([fn])); });
    return stop;
}
/** Lets others use a namespace. show is called with the link that opens a page of the app for them, and a picture of it to
 * scan: now, and whenever they change. Both are "" while no other device reaches the app. The link works until what this
 * returns is called, and then for as long as anyone who came by it is there, and two minutes more. On the computer, the
 * shell asks the person the first time whether devices that scan get in to the app. ways has the others, as
 * one on another network takes another link. */
export function invite(namespace, page, show) {
    checked(namespace);
    if (theirs(namespace) && namespace !== invited)
        throw fail("invalid", "A page that was invited passes on that invitation alone.");
    const url = new URL(page, location.href);
    if (url.origin !== location.origin)
        throw fail("invalid", "An invitation opens a page of this app.");
    // Not this page's token, nor an invitation it came by.
    const rest = url.hash.slice(1).split("&").filter(f => f && !f.startsWith("token=") && !f.startsWith(JOIN + "=")).join("&");
    let had = "", stop = () => { };
    const mine = {
        namespace,
        start(field) {
            if (field === had)
                return;
            had = field;
            stop();
            url.hash = `${rest && rest + "&"}${JOIN}=${field}`;
            stop = offer(url.href, links => {
                var _a;
                const ways = Object.assign({ codes: links.links.map(link => ({ link, picture: qrImage(link, "#fff") })) }, links.ask && { ask: links.ask });
                const { link, picture } = (_a = ways.codes[0]) !== null && _a !== void 0 ? _a : { link: "", picture: "" };
                tellAll([show], fn => fn(link, picture, ways));
            });
        },
    };
    offers.add(mine);
    heard.invites.delete(namespace); // a second one is shown the link as well
    settle();
    return () => {
        offers.delete(mine);
        stop();
        settle();
    };
}
