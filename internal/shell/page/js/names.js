// A page's connection to the names its app's pages meet by, whether they are on this computer, on other devices or at a
// public address (internal/names): what it sends and listens to, who is here, and the links that open a page on another
// device. app.js is what an app uses of it. It knows no app, and loads aes.ts only where the browser has no Web Crypto.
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
var _PageStream_instances, _PageStream_abort, _PageStream_key, _PageStream_next, _PageStream_writes, _PageStream_sending, _PageStream_path, _PageStream_error, _PageStream_request, _PageStream_read, _PageStream_queue, _PageStream_send, _SealedSocket_instances, _SealedSocket_ws, _SealedSocket_hello, _SealedSocket_sent, _SealedSocket_had, _SealedSocket_bound, _Names_instances, _Names_url, _Names_hears, _Names_WS, _Names_now, _Names_ended, _Names_n, _Names_asked, _Names_lists, _Names_keyOf, _Names_put, _Names_flush, _Names_heard, _Names_message, _Names_said;
/** The WebSocket subprotocol, and what a message says of itself before its name. */
const PROTOCOL = "webapps.names.v1";
const SEALED = "webapps.names.sealed.v1";
const PAGE = 12, HEAD = 1 + PAGE + 1;
const DROPPABLE = 1, AS_JSON = 2, ALONE = 4;
/** Bytes waiting to go, past which a droppable message isn't sent. */
const BEHIND = 16 << 10;
// Hold at most one connection's burst while waiting for encryption (indre/group).
const MAX_WRITES = 2048;
const MAX_QUEUED = 16 << 20;
/** What a page says of itself, before it is sealed. */
const ABOUT_LIMIT = 9000;
/** A failure, with its code for why. */
export class NamesError extends Error {
    constructor(code, message) {
        super(message);
        this.code = code;
    }
}
// A WebSocket bypasses the browser's encrypted channel. A page served by
// the worker uses fetch in both directions and cannot fall back on reconnect.
function controlled() {
    var _a, _b;
    if (typeof navigator === "undefined" || typeof location === "undefined")
        return false;
    const worker = (_b = (_a = navigator.serviceWorker) === null || _a === void 0 ? void 0 : _a.controller) === null || _b === void 0 ? void 0 : _b.scriptURL;
    return !!worker && worker.startsWith(location.origin + "/") && /^\/sw-[\w-]{43}\.js$/.test(worker.slice(location.origin.length));
}
/** Whether this page's fetches go through its device's encrypted channel,
 * where it can't open a WebSocket. */
export function wrappedPage() {
    return controlled() || (typeof location !== "undefined" && location.protocol === "https:" &&
        /^a[a-z2-7]{26}\./.test(location.hostname));
}
/** What a message has at most (internal/names), and a frame that carries one. */
const DATA_LIMIT = 5 << 20;
const FRAME_LIMIT = HEAD + 255 + DATA_LIMIT;
// The streaming GET starts with a random capability. Every POST carries it
// and the next batch number. Both directions frame messages with a kind
// byte and a four-byte big-endian size, independent of network chunking.
export class PageStream {
    /** A stream to path on this page's origin. Its errors are made with error. */
    constructor(path, error) {
        _PageStream_instances.add(this);
        this.readyState = WebSocket.CONNECTING;
        this.bufferedAmount = 0;
        _PageStream_abort.set(this, new AbortController());
        _PageStream_key.set(this, new Uint8Array(16));
        _PageStream_next.set(this, 0);
        _PageStream_writes.set(this, []);
        _PageStream_sending.set(this, false);
        _PageStream_path.set(this, void 0);
        _PageStream_error.set(this, void 0);
        __classPrivateFieldSet(this, _PageStream_path, path, "f");
        __classPrivateFieldSet(this, _PageStream_error, error, "f");
        void __classPrivateFieldGet(this, _PageStream_instances, "m", _PageStream_read).call(this).catch(() => this.close(1006));
    }
    send(data) {
        if (typeof data === "string")
            __classPrivateFieldGet(this, _PageStream_instances, "m", _PageStream_queue).call(this, 1, encode(data));
        else
            __classPrivateFieldGet(this, _PageStream_instances, "m", _PageStream_queue).call(this, 2, data);
    }
    close(code, reason = "") {
        var _a;
        if (__classPrivateFieldGet(this, _PageStream_abort, "f").signal.aborted)
            return;
        this.readyState = WebSocket.CLOSED;
        __classPrivateFieldGet(this, _PageStream_abort, "f").abort();
        __classPrivateFieldGet(this, _PageStream_writes, "f").length = 0;
        this.bufferedAmount = 0;
        (_a = this.onclose) === null || _a === void 0 ? void 0 : _a.call(this, new CloseEvent("close", { code, reason }));
    }
}
_PageStream_abort = new WeakMap(), _PageStream_key = new WeakMap(), _PageStream_next = new WeakMap(), _PageStream_writes = new WeakMap(), _PageStream_sending = new WeakMap(), _PageStream_path = new WeakMap(), _PageStream_error = new WeakMap(), _PageStream_instances = new WeakSet(), _PageStream_request = function _PageStream_request(init) {
    if (!controlled())
        throw __classPrivateFieldGet(this, _PageStream_error, "f").call(this, "disconnected", "The secure connection ended.");
    return fetch(__classPrivateFieldGet(this, _PageStream_path, "f"), Object.assign(Object.assign({}, init), { signal: __classPrivateFieldGet(this, _PageStream_abort, "f").signal, mode: "same-origin", credentials: "omit", redirect: "error", cache: "no-store" }));
}, _PageStream_read = async function _PageStream_read() {
    var _a, _b;
    const res = await __classPrivateFieldGet(this, _PageStream_instances, "m", _PageStream_request).call(this, { headers: { Accept: "application/octet-stream" } });
    if (res.status !== 200 || !res.body || res.headers.get("Content-Type") !== "application/octet-stream")
        return this.close(1006);
    const reader = res.body.getReader();
    let chunk = new Uint8Array();
    const take = async (n) => {
        const out = new Uint8Array(n);
        for (let i = 0; i < n;) {
            if (!chunk.length) {
                const part = await reader.read();
                if (part.done)
                    throw new Error("stream ended");
                chunk = part.value;
            }
            const count = Math.min(n - i, chunk.length);
            out.set(chunk.subarray(0, count), i);
            chunk = chunk.subarray(count);
            i += count;
        }
        return out;
    };
    try {
        while (!__classPrivateFieldGet(this, _PageStream_abort, "f").signal.aborted) {
            const head = await take(5);
            const kind = head[0], length = new DataView(head.buffer).getUint32(1);
            if (length > FRAME_LIMIT)
                return this.close(1009);
            const body = await take(length);
            if (__classPrivateFieldGet(this, _PageStream_abort, "f").signal.aborted)
                return;
            if (this.readyState === WebSocket.CONNECTING) {
                if (kind !== 0 || length !== __classPrivateFieldGet(this, _PageStream_key, "f").length)
                    return this.close(1002);
                __classPrivateFieldSet(this, _PageStream_key, body, "f");
                this.readyState = WebSocket.OPEN;
                (_a = this.onopen) === null || _a === void 0 ? void 0 : _a.call(this);
            }
            else if (kind === 1 || kind === 2) {
                (_b = this.onmessage) === null || _b === void 0 ? void 0 : _b.call(this, new MessageEvent("message", { data: kind === 1 ? decode(body) : body.buffer }));
            }
            else if (kind === 3 && length >= 2) {
                return this.close(new DataView(body.buffer).getUint16(0), decode(body.subarray(2)));
            }
            else if (kind === 4 && !length) {
                __classPrivateFieldGet(this, _PageStream_instances, "m", _PageStream_queue).call(this, kind, body);
            }
            else {
                return this.close(1002);
            }
        }
    }
    finally {
        await reader.cancel();
    }
}, _PageStream_queue = function _PageStream_queue(kind, body) {
    const size = body.length + 5;
    if (body.length > FRAME_LIMIT || __classPrivateFieldGet(this, _PageStream_writes, "f").length >= MAX_WRITES || this.bufferedAmount + size > MAX_QUEUED)
        throw __classPrivateFieldGet(this, _PageStream_error, "f").call(this, "unavailable", "Too many messages are waiting.");
    const frame = new Uint8Array(size);
    frame[0] = kind;
    new DataView(frame.buffer).setUint32(1, body.length);
    frame.set(body, 5);
    __classPrivateFieldGet(this, _PageStream_writes, "f").push(frame);
    this.bufferedAmount += size;
    if (!__classPrivateFieldGet(this, _PageStream_sending, "f")) {
        __classPrivateFieldSet(this, _PageStream_sending, true, "f");
        void Promise.resolve().then(() => __classPrivateFieldGet(this, _PageStream_instances, "m", _PageStream_send).call(this)).catch(() => this.close(1006));
    }
}, _PageStream_send = async function _PageStream_send() {
    var _a, _b;
    while (__classPrivateFieldGet(this, _PageStream_writes, "f").length) {
        let size = 0, count = 0;
        for (const frame of __classPrivateFieldGet(this, _PageStream_writes, "f")) {
            if (count === 128 || size + frame.length > 8 << 20)
                break;
            size += frame.length;
            count++;
        }
        const body = new Uint8Array(20 + size);
        body.set(__classPrivateFieldGet(this, _PageStream_key, "f"));
        new DataView(body.buffer).setUint32(16, (__classPrivateFieldSet(this, _PageStream_next, (_b = __classPrivateFieldGet(this, _PageStream_next, "f"), _a = _b++, _b), "f"), _a));
        let pos = 20;
        for (const frame of __classPrivateFieldGet(this, _PageStream_writes, "f").splice(0, count)) {
            body.set(frame, pos);
            pos += frame.length;
        }
        const r = await __classPrivateFieldGet(this, _PageStream_instances, "m", _PageStream_request).call(this, { method: "POST", headers: { "Content-Type": "application/octet-stream" }, body });
        if (r.status !== 204)
            return this.close(1006);
        if (__classPrivateFieldGet(this, _PageStream_abort, "f").signal.aborted)
            return;
        this.bufferedAmount -= size;
    }
    __classPrivateFieldSet(this, _PageStream_sending, false, "f");
};
// A page over plain HTTP on the computer's own network, which a scanned code opened. The code has a key that the computer
// knows and no request carries, and all that the socket carries is sealed with it, as internal/names/seal.go says.
const SEAL = "webapps.seal";
/** The key this page's socket is sealed with, from the link that opened it or as the browser kept it then. "" for a page
 * that came over HTTPS or is on the computer itself. Read as the page loads, before a router can write its own there. */
const socketKey = (() => {
    if (typeof location === "undefined" || location.protocol !== "http:" || onComputer(location.hostname))
        return "";
    const given = new URLSearchParams(location.hash.slice(1)).get(SEAL);
    try {
        if (given)
            localStorage.setItem(SEAL, given);
        return given || localStorage.getItem(SEAL) || "";
    }
    catch (_a) {
        return given !== null && given !== void 0 ? given : ""; // a browser that keeps nothing
    }
})();
const PAGE_SIDE = 1, COMPUTER_SIDE = 2;
/** Such a socket, used as a WebSocket is. */
export class SealedSocket {
    constructor(url, key, WS = WebSocket) {
        _SealedSocket_instances.add(this);
        this.readyState = WebSocket.CONNECTING;
        _SealedSocket_ws.set(this, void 0);
        _SealedSocket_hello.set(this, new Uint8Array(32));
        _SealedSocket_sent.set(this, 0);
        _SealedSocket_had.set(this, 0);
        const ws = __classPrivateFieldSet(this, _SealedSocket_ws, new WS(url, SEALED), "f");
        ws.binaryType = "arraybuffer";
        ws.onopen = () => {
            const mine = crypto.getRandomValues(new Uint8Array(16));
            __classPrivateFieldGet(this, _SealedSocket_hello, "f").set(mine);
            ws.send(mine);
        };
        ws.onmessage = ({ data }) => {
            var _a, _b;
            var _c, _d;
            if (this.readyState > WebSocket.OPEN)
                return;
            const b = data instanceof ArrayBuffer ? new Uint8Array(data) : new Uint8Array();
            if (this.readyState === WebSocket.CONNECTING) {
                if (b.length !== 16)
                    return this.close(4000);
                __classPrivateFieldGet(this, _SealedSocket_hello, "f").set(b, 16);
                this.readyState = WebSocket.OPEN;
                return (_a = this.onopen) === null || _a === void 0 ? void 0 : _a.call(this);
            }
            let plain;
            try {
                plain = key.open(b.subarray(0, 12), b.subarray(12), __classPrivateFieldGet(this, _SealedSocket_instances, "m", _SealedSocket_bound).call(this, COMPUTER_SIDE, (__classPrivateFieldSet(this, _SealedSocket_had, (_d = __classPrivateFieldGet(this, _SealedSocket_had, "f"), _c = _d++, _d), "f"), _c)));
            }
            catch (_e) {
                return this.close(4000); // changed, repeated or left out on the way
            }
            (_b = this.onmessage) === null || _b === void 0 ? void 0 : _b.call(this, new MessageEvent("message", { data: plain[0] === 1 ? decode(plain.subarray(1)) : plain.slice(1).buffer }));
        };
        ws.onclose = e => {
            var _a;
            this.readyState = WebSocket.CLOSED;
            (_a = this.onclose) === null || _a === void 0 ? void 0 : _a.call(this, e);
        };
        this.send = (data) => {
            var _a, _b;
            const iv = crypto.getRandomValues(new Uint8Array(12)), text = typeof data === "string";
            const plain = joined(Uint8Array.of(text ? 1 : 2), text ? encode(data) : data);
            ws.send(joined(iv, key.seal(iv, plain, __classPrivateFieldGet(this, _SealedSocket_instances, "m", _SealedSocket_bound).call(this, PAGE_SIDE, (__classPrivateFieldSet(this, _SealedSocket_sent, (_b = __classPrivateFieldGet(this, _SealedSocket_sent, "f"), _a = _b++, _b), "f"), _a)))));
        };
    }
    get bufferedAmount() {
        return __classPrivateFieldGet(this, _SealedSocket_ws, "f").bufferedAmount;
    }
    close(code) {
        if (this.readyState < WebSocket.CLOSING)
            this.readyState = WebSocket.CLOSING;
        __classPrivateFieldGet(this, _SealedSocket_ws, "f").close(code);
    }
}
_SealedSocket_ws = new WeakMap(), _SealedSocket_hello = new WeakMap(), _SealedSocket_sent = new WeakMap(), _SealedSocket_had = new WeakMap(), _SealedSocket_instances = new WeakSet(), _SealedSocket_bound = function _SealedSocket_bound(from, n) {
    const out = new Uint8Array(41), view = new DataView(out.buffer);
    out[0] = from;
    out.set(__classPrivateFieldGet(this, _SealedSocket_hello, "f"), 1);
    view.setUint32(33, Math.floor(n / 2 ** 32));
    view.setUint32(37, n >>> 0);
    return out;
};
export const wrapped = wrappedPage();
const encoder = new TextEncoder(), decoder = new TextDecoder();
export const encode = (text) => encoder.encode(text);
export const decode = (bytes) => decoder.decode(bytes);
/** Whether text is over max bytes in UTF-8, where a character of it takes three at most. */
export const over = (text, max) => text.length * 3 > max && encode(text).length > max;
const toB64 = (b) => {
    var _a;
    let t = "";
    for (let i = 0; i < b.length; i++)
        t += String.fromCharCode((_a = b[i]) !== null && _a !== void 0 ? _a : 0);
    return btoa(t).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
};
const fromB64 = (t) => {
    const s = atob(t.replace(/-/g, "+").replace(/_/g, "/"));
    const b = new Uint8Array(s.length);
    for (let i = 0; i < s.length; i++)
        b[i] = s.charCodeAt(i);
    return b;
};
/** A secret of a page's own: its key, or an invitation's. */
export const secret = () => toB64(crypto.getRandomValues(new Uint8Array(16)));
/** A key as a link carries it: 32 bytes in base64url. */
export const newKey = () => toB64(crypto.getRandomValues(new Uint8Array(32)));
const plainKey = async (text) => new (await import("./aes.js")).AES(fromB64(text));
export async function readKey(text) {
    if (!/^[A-Za-z0-9_-]{43}$/.test(text))
        throw new NamesError("invalid", "That isn't a key.");
    const subtle = crypto.subtle;
    if (!subtle)
        return plainKey(text);
    return subtle.importKey("raw", fromB64(text), "AES-GCM", false, ["encrypt", "decrypt"]);
}
async function seal(key, plain, bound) {
    const iv = crypto.getRandomValues(new Uint8Array(12));
    return joined(iv, "seal" in key ? key.seal(iv, plain, bound) : new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: bound }, key, plain)));
}
async function unseal(key, sealed, bound) {
    if ("open" in key)
        return key.open(sealed.subarray(0, 12), sealed.subarray(12), bound);
    return new Uint8Array(await crypto.subtle.decrypt({ name: "AES-GCM", iv: sealed.subarray(0, 12), additionalData: bound }, key, sealed.subarray(12)));
}
const aboutOf = (at, page) => encode(`here ${at} ${page}`);
function joined(a, b) {
    const out = new Uint8Array(a.length + b.length);
    out.set(a);
    out.set(b, a.length);
    return out;
}
/** What comes before a message's data: its flags, a page or nobody, and its name. */
function header(flags, page, name) {
    const out = new Uint8Array(HEAD + name.length);
    out[0] = flags;
    if (page)
        out.set(fromB64(page).subarray(0, PAGE), 1);
    out[HEAD - 1] = name.length;
    for (let i = 0; i < name.length; i++)
        out[HEAD + i] = name.charCodeAt(i);
    return out;
}
// JSON.stringify writes half of a character pair as an escape, and the program takes none in a request.
const whole = (json) => json.replace(/\\(\\|ud[89a-f][0-9a-f]{2})/g, (all, what) => what === "\\" ? all : "\\ufffd");
/** A page's connection to its app's names. It asks and sends in the order it was told to, and tells what it hears in the
 * order it came. Once it is lost, whoever has it starts it again. */
export class Names {
    constructor(url, hears, WS = WebSocket) {
        _Names_instances.add(this);
        /** This page's number, as the others know it, once it has said who it is. */
        this.me = "";
        /** The keys of what is sealed, by "~" and a page's number, or a namespace under that. */
        this.seals = new Map();
        _Names_url.set(this, void 0);
        _Names_hears.set(this, void 0);
        _Names_WS.set(this, void 0);
        _Names_now.set(this, null);
        _Names_ended.set(this, false);
        _Names_n.set(this, 0);
        _Names_asked.set(this, new Map());
        _Names_lists.set(this, new Map());
        __classPrivateFieldSet(this, _Names_url, url, "f");
        __classPrivateFieldSet(this, _Names_hears, hears, "f");
        __classPrivateFieldSet(this, _Names_WS, WS, "f");
    }
    /** Whether it has a socket, or one on its way. */
    get started() {
        return __classPrivateFieldGet(this, _Names_now, "f") !== null;
    }
    get connected() {
        var _a;
        return ((_a = __classPrivateFieldGet(this, _Names_now, "f")) === null || _a === void 0 ? void 0 : _a.ws.readyState) === WebSocket.OPEN;
    }
    /** Bytes waiting to go, those still being encrypted among them. */
    get buffered() {
        var _a, _b;
        var _c, _d;
        return ((_c = (_a = __classPrivateFieldGet(this, _Names_now, "f")) === null || _a === void 0 ? void 0 : _a.ws.bufferedAmount) !== null && _c !== void 0 ? _c : 0) + ((_d = (_b = __classPrivateFieldGet(this, _Names_now, "f")) === null || _b === void 0 ? void 0 : _b.queued) !== null && _d !== void 0 ? _d : 0);
    }
    /** Connects: resolves once there is a socket to ask on. */
    async start() {
        const sealed = socketKey && await plainKey(socketKey);
        if (__classPrivateFieldGet(this, _Names_ended, "f") || __classPrivateFieldGet(this, _Names_now, "f"))
            throw new NamesError("unavailable", "this connection can't be started");
        return new Promise((resolve, reject) => {
            const ws = sealed ? new SealedSocket(__classPrivateFieldGet(this, _Names_url, "f"), sealed, __classPrivateFieldGet(this, _Names_WS, "f")) : wrapped ? new PageStream(new URL(__classPrivateFieldGet(this, _Names_url, "f")).pathname, (code, message) => new NamesError(code, message)) :
                new (__classPrivateFieldGet(this, _Names_WS, "f"))(__classPrivateFieldGet(this, _Names_url, "f"), PROTOCOL);
            const now = __classPrivateFieldSet(this, _Names_now, { ws, out: [], queued: 0, in: Promise.resolve(), behind: 0 }, "f");
            if ("binaryType" in ws)
                ws.binaryType = "arraybuffer";
            let opened = false;
            ws.onopen = () => {
                opened = true;
                resolve();
            };
            ws.onmessage = (ev) => __classPrivateFieldGet(this, _Names_instances, "m", _Names_heard).call(this, now, ev.data);
            ws.onclose = (ev) => {
                // What was still being sealed or opened belongs to no other socket.
                __classPrivateFieldSet(this, _Names_now, null, "f");
                now.out.length = now.queued = 0;
                __classPrivateFieldGet(this, _Names_lists, "f").clear();
                const why = new NamesError(opened ? "disconnected" : "unreachable", ev.reason || (opened ? "the connection went" : "the computer can't be reached"));
                for (const a of __classPrivateFieldGet(this, _Names_asked, "f").values())
                    a.failed(why);
                __classPrivateFieldGet(this, _Names_asked, "f").clear();
                if (opened)
                    __classPrivateFieldGet(this, _Names_hears, "f").lost(ev.code, ev.reason);
                else
                    reject(why);
            };
        });
    }
    /** Closes the connection for good. */
    end() {
        var _a;
        __classPrivateFieldSet(this, _Names_ended, true, "f");
        (_a = __classPrivateFieldGet(this, _Names_now, "f")) === null || _a === void 0 ? void 0 : _a.ws.close(1000);
    }
    // ---- out
    /** Says who this page is, before it asks for more: by a key it keeps, with the app's token if it has one, and whether it
     * was just loaded. Whether it may use the app's own names. */
    async be(key, token = "", loaded = false) {
        const { page = "", own = false } = await this.ask("page", { key, token, new: loaded });
        this.me = page;
        return own;
    }
    /** Asks for something, and is the answer (internal/names). */
    ask(what, fields = {}) {
        return new Promise((done, failed) => {
            var _a;
            var _b;
            const now = __classPrivateFieldGet(this, _Names_now, "f"), id = __classPrivateFieldSet(this, _Names_n, (_b = __classPrivateFieldGet(this, _Names_n, "f"), ++_b), "f"), at = (_a = fields.at) !== null && _a !== void 0 ? _a : "";
            if (!now || now.ws.readyState !== WebSocket.OPEN)
                return failed(new NamesError("disconnected", "not connected"));
            const { about } = fields, rest = __rest(fields, ["about"]), says = what === "here" && about != null ? JSON.stringify(about) : "";
            if (over(says, ABOUT_LIMIT))
                return failed(new NamesError("limit", "a page says too much of itself"));
            const text = (said) => whole(JSON.stringify(Object.assign(Object.assign({ id, do: what }, rest), said == null ? {} : { about: said })));
            let key;
            try {
                if (says)
                    key = __classPrivateFieldGet(this, _Names_instances, "m", _Names_keyOf).call(this, at);
            }
            catch (err) {
                return failed(err);
            }
            const plain = key ? "" : text(about);
            const lost = () => {
                __classPrivateFieldGet(this, _Names_asked, "f").delete(id);
                failed(new NamesError("unavailable", "too much is waiting to be sent"));
            };
            __classPrivateFieldGet(this, _Names_asked, "f").set(id, { at, done, failed });
            if (what === "who" && fields["off"])
                __classPrivateFieldGet(this, _Names_lists, "f").delete(at);
            if (!__classPrivateFieldGet(this, _Names_instances, "m", _Names_put).call(this, now, key ?
                { size: Math.ceil(says.length * 4 / 3), key, plain: encode(says), bound: aboutOf(at, this.me), lost,
                    go: sealed => now.ws.send(text({ sealed: toB64(sealed) })) } :
                { size: plain.length, lost, go: () => now.ws.send(plain) }))
                lost();
        });
    }
    /** Sends data on a name to the pages that listen to it, or to one of them: whether it went. It didn't while the page
     * has no connection, too much waits, or it is droppable and the ones before still wait. */
    send(name, data, o = {}) {
        var _a;
        const now = __classPrivateFieldGet(this, _Names_now, "f");
        if (!now || now.ws.readyState !== WebSocket.OPEN || o.droppable && this.buffered > BEHIND)
            return false;
        const flags = (o.droppable ? DROPPABLE : 0) | (o.json ? AS_JSON : 0), head = header(flags, (_a = o.to) !== null && _a !== void 0 ? _a : "", name);
        const key = __classPrivateFieldGet(this, _Names_instances, "m", _Names_keyOf).call(this, name);
        if (data.length + (key ? 28 : 0) > DATA_LIMIT)
            throw new NamesError("limit", "a message has at most 5 MiB");
        if (!key) {
            const frame = joined(head, data);
            return __classPrivateFieldGet(this, _Names_instances, "m", _Names_put).call(this, now, { size: frame.length, go: () => now.ws.send(frame) });
        }
        // It is bound to what the reader gets before it.
        return __classPrivateFieldGet(this, _Names_instances, "m", _Names_put).call(this, now, { size: head.length + data.length + 28, key, plain: new Uint8Array(data),
            bound: header(o.to ? flags | ALONE : flags, this.me, name), go: sealed => now.ws.send(joined(head, sealed)) });
    }
    /** Who is here in a namespace this page follows, once it has been told. */
    pages(at) {
        return __classPrivateFieldGet(this, _Names_lists, "f").get(at);
    }
}
_Names_url = new WeakMap(), _Names_hears = new WeakMap(), _Names_WS = new WeakMap(), _Names_now = new WeakMap(), _Names_ended = new WeakMap(), _Names_n = new WeakMap(), _Names_asked = new WeakMap(), _Names_lists = new WeakMap(), _Names_instances = new WeakSet(), _Names_keyOf = function _Names_keyOf(name) {
    if (name[0] !== "~")
        return undefined;
    for (let at = name; at; at = at.slice(0, Math.max(0, at.lastIndexOf(".")))) {
        const key = this.seals.get(at);
        if (key)
            return key;
    }
    throw new NamesError("invalid", "this page has no key for " + name);
}, _Names_put = function _Names_put(now, w) {
    if (!now.out.length && !w.key) {
        try {
            w.go(new Uint8Array());
            return true;
        }
        catch (_a) {
            return false; // a stream with too much waiting
        }
    }
    if (now.out.length >= MAX_WRITES || now.queued + w.size > MAX_QUEUED)
        return false;
    now.queued += w.size;
    now.out.push(w);
    if (now.out.length === 1)
        void __classPrivateFieldGet(this, _Names_instances, "m", _Names_flush).call(this, now);
    return true;
}, _Names_flush = async function _Names_flush(now) {
    var _a;
    while (now.out.length) {
        const w = now.out[0];
        try {
            const sealed = w.key ? await seal(w.key, w.plain, w.bound) : new Uint8Array();
            if (w === now.out[0] && now.ws.readyState === WebSocket.OPEN)
                w.go(sealed);
        }
        catch (_b) {
            // Skip this one. Never send it unsealed, or stall those after it.
            (_a = w.lost) === null || _a === void 0 ? void 0 : _a.call(w);
        }
        if (w !== now.out[0])
            return;
        now.out.shift();
        now.queued -= w.size;
    }
}, _Names_heard = function _Names_heard(now, raw) {
    if (__classPrivateFieldGet(this, _Names_ended, "f"))
        return;
    const take = () => now !== __classPrivateFieldGet(this, _Names_now, "f") ? undefined : raw instanceof ArrayBuffer ? __classPrivateFieldGet(this, _Names_instances, "m", _Names_message).call(this, now, new Uint8Array(raw)) : __classPrivateFieldGet(this, _Names_instances, "m", _Names_said).call(this, now, String(raw));
    let later;
    if (now.behind)
        later = now.in.then(take);
    else if (!(later = take()))
        return;
    now.behind++;
    now.in = later.catch(() => undefined).then(() => { now.behind--; });
}, _Names_message = function _Names_message(now, b) {
    var _a, _b;
    const end = HEAD + ((_a = b[HEAD - 1]) !== null && _a !== void 0 ? _a : 0), flags = (_b = b[0]) !== null && _b !== void 0 ? _b : 0;
    if (b.length < end)
        return;
    const m = { name: decode(b.subarray(HEAD, end)), from: toB64(b.subarray(1, 1 + PAGE)), data: b.subarray(end),
        json: (flags & AS_JSON) !== 0, droppable: (flags & DROPPABLE) !== 0, alone: (flags & ALONE) !== 0 };
    let key;
    try {
        key = __classPrivateFieldGet(this, _Names_instances, "m", _Names_keyOf).call(this, m.name);
    }
    catch (_c) {
        return;
    }
    if (!key) {
        __classPrivateFieldGet(this, _Names_hears, "f").got(m);
        return;
    }
    return unseal(key, m.data, b.subarray(0, end)).then(data => { if (now === __classPrivateFieldGet(this, _Names_now, "f"))
        __classPrivateFieldGet(this, _Names_hears, "f").got(Object.assign(Object.assign({}, m), { data })); });
}, _Names_said = function _Names_said(now, text) {
    var _a, _b, _c, _d, _e;
    let d;
    try {
        d = JSON.parse(text);
    }
    catch (_f) {
        return;
    }
    const asked = d.re === undefined ? undefined : __classPrivateFieldGet(this, _Names_asked, "f").get(d.re);
    if (d.re !== undefined)
        __classPrivateFieldGet(this, _Names_asked, "f").delete(d.re);
    const at = (_b = (_a = d.who) !== null && _a !== void 0 ? _a : asked === null || asked === void 0 ? void 0 : asked.at) !== null && _b !== void 0 ? _b : "";
    if (d.error !== undefined) {
        const why = new NamesError(d.error, (_c = d.message) !== null && _c !== void 0 ? _c : "refused");
        if (asked)
            asked.failed(why);
        else if (d.re === undefined)
            __classPrivateFieldGet(this, _Names_hears, "f").refused((_d = d.name) !== null && _d !== void 0 ? _d : "", why);
        return;
    }
    const tell = () => {
        var _a, _b;
        if (now !== __classPrivateFieldGet(this, _Names_now, "f"))
            return;
        if (d.pages && (asked || __classPrivateFieldGet(this, _Names_lists, "f").has(at)))
            __classPrivateFieldGet(this, _Names_lists, "f").set(at, new Map(d.pages.map(p => [p.id, p])));
        const list = __classPrivateFieldGet(this, _Names_lists, "f").get(at);
        if (d.who !== undefined && list) {
            const page = d.page, was = list.get((_b = (_a = page === null || page === void 0 ? void 0 : page.id) !== null && _a !== void 0 ? _a : d.gone) !== null && _b !== void 0 ? _b : "");
            if ((page === null || page === void 0 ? void 0 : page.connected) && !(was === null || was === void 0 ? void 0 : was.connected))
                list.delete(page.id); // it comes last, also when it was away
            if (page)
                list.set(page.id, page);
            else if (was)
                list.delete(was.id);
            __classPrivateFieldGet(this, _Names_hears, "f").who(at, list, page, was);
        }
        else if (asked) {
            if (d.pages && list)
                __classPrivateFieldGet(this, _Names_hears, "f").who(at, list);
            asked.done(d);
        }
    };
    const pages = (_e = d.pages) !== null && _e !== void 0 ? _e : (d.who !== undefined && d.page ? [d.page] : []);
    if (at[0] !== "~" || !pages.some(p => p.about !== undefined)) {
        tell();
        return;
    }
    return Promise.all(pages.map(async (p) => {
        try {
            const { sealed } = p.about;
            p.about = JSON.parse(decode(await unseal(__classPrivateFieldGet(this, _Names_instances, "m", _Names_keyOf).call(this, at), fromB64(sealed), aboutOf(at, p.id))));
        }
        catch (_a) {
            delete p.about;
        }
    })).then(tell);
};
// --------------------------------------------------------------- links ---
// Share through Home so a device can prove access even before opening
// the app for the first time. Only the root path reaches the page host.
export async function homeLink(page, fields) {
    var _a;
    const root = (_a = /^\/apps\/[a-z0-9-]+\//.exec(location.pathname)) === null || _a === void 0 ? void 0 : _a[0];
    if (!controlled() || page.origin !== location.origin || page.username || page.password ||
        !root || !page.pathname.startsWith(root))
        throw new NamesError("invalid", "Open this link from the same app.");
    const address = await fetch("/.webapps/home", { credentials: "omit", redirect: "error", cache: "no-store", mode: "same-origin" });
    const home = new URL(await address.text());
    if (!address.ok || home.protocol !== "https:" || !/^h[a-z2-7]{26}\./.test(home.hostname) ||
        home.host.slice(27) !== location.host.slice(27))
        throw new NamesError("unavailable", "Open the app again from its home.");
    page.hash = "";
    return home.origin + "/#webapps.open=" + encodeURIComponent(page.href) + "&" + fields;
}
// The computer's own name for an app leads no other device to it.
function onComputer(host) {
    return /\.localhost$/.test(host);
}
const list = (v) => Array.isArray(v) ? v : [];
/** Where other devices find this computer's app now. */
async function reachLinks(href) {
    const page = new URL(href, location.href);
    if (page.origin !== location.origin)
        throw new NamesError("invalid", "Open this link from the same app.");
    const answer = await fetch("/.webapps/reach", { credentials: "omit", redirect: "error", cache: "no-store", mode: "same-origin" });
    if (!answer.ok)
        return { links: [] };
    const { ways, ask } = await answer.json();
    const links = [];
    for (const { app, home, welcome, seal } of list(ways)) {
        if (typeof app !== "string" || !/^https?:/.test(app))
            continue;
        const there = new URL(page.pathname + page.search + page.hash, app);
        // The person lets devices in to this app as they scan: the link says so, through the hub to the page host's page (index.html).
        const invites = typeof welcome === "string" && welcome;
        if (typeof home !== "string" || !home) {
            // The front page opens with a token for its fragment: by its name it opens as any other page, and keeps its own.
            if (there.pathname.endsWith("/"))
                there.pathname += "index.html";
            if (invites)
                there.searchParams.set("webapps.welcome", welcome);
            if (typeof seal === "string" && seal)
                there.hash += `${there.hash && "&"}${SEAL}=${seal}`;
            links.push(there.href);
            continue;
        }
        const fragment = there.hash.slice(1);
        there.hash = "";
        links.push(home + "/#webapps.open=" + encodeURIComponent(there.href) + "&webapps.fragment=" + encodeURIComponent(fragment) + (invites ? "&" + welcome : ""));
    }
    return ask === true && parent !== window ? { links, ask: () => askToJoin(true) } : { links };
}
/** What an app's page and the shell's say to each other of letting devices in as they scan: that it is to be asked, and
 * that it was answered (joining.ts). */
const JOINING = "webapps.joining";
/** Has the shell ask the person, over the app, whether devices that scan its code get in. Unless they press for it again,
 * it asks once. An app can't answer, and one in a window of its own has no shell to ask. */
const askToJoin = (again) => {
    var _a;
    // The shell's page on this computer, by any of its names, as in actions.ts. Nobody else is told.
    const above = (_a = location.ancestorOrigins) === null || _a === void 0 ? void 0 : _a[0];
    for (const host of ["127.0.0.1", "localhost", "[::1]"]) {
        const shell = "http://" + host + (location.port && ":" + location.port);
        if (above === undefined || above === shell)
            parent.postMessage({ type: JOINING, again }, shell);
    }
};
/** How often a page on the computer asks whether other devices reach it another way. */
const REACH = 3000;
/** Offers one of the app's own pages to other devices, as a phone's controls
 * for a screen: show is given the links to put in a code, drawn as the app likes,
 * now and whenever they change. How they reach it, directly, through the hub or
 * at a public address, is the shell's matter, and so is asking the person to let
 * them in. The page needs a fragment. What it returns stops it. */
export function offer(href, show) {
    let last;
    let stopped = false, asked = false;
    const here = onComputer(location.hostname);
    const look = async () => {
        if (last !== undefined && document.hidden)
            return;
        // A page that a scan opened over HTTP has nothing that lets another device in: the computer's code does.
        const found = await (here ? reachLinks(href) : socketKey ? Promise.resolve({ links: [] }) : pageLink(new URL(href, location.href).href).then((link) => ({ links: [link] })))
            .catch(() => ({ links: [] }));
        const now = JSON.stringify([found.links, !!found.ask]);
        if (stopped || now === last)
            return;
        last = now;
        show(found);
        if (found.ask && !asked)
            askToJoin(false);
        asked || (asked = !!found.ask);
    };
    const answered = (e) => {
        var _a;
        if (e.source === parent && ((_a = e.data) === null || _a === void 0 ? void 0 : _a.type) === JOINING)
            void look();
    };
    void look();
    const timer = here ? setInterval(() => void look(), REACH) : undefined;
    if (here)
        addEventListener("message", answered);
    return () => {
        stopped = true;
        clearInterval(timer);
        if (here)
            removeEventListener("message", answered);
    };
}
/** Route an app's own invitation through the receiving device's Home.
 * On the computer and at a public address a page keeps its original URL and join protocol. */
export async function pageLink(href) {
    if (!wrapped)
        return href;
    const page = new URL(href, location.href);
    const fragment = page.hash.slice(1);
    const params = new URLSearchParams(fragment);
    if (!fragment || params.has("token") || params.has("launch"))
        throw new NamesError("invalid", "Expected an app invitation.");
    return homeLink(page, "webapps.fragment=" + encodeURIComponent(fragment));
}
