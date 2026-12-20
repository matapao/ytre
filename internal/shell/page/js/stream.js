// A page's connection where its worker encrypts fetches and so can't open a
// WebSocket: one streamed GET and ordered POSTs, used as a WebSocket is
// (internal/stream). The rooms' and operations' clients share it.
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
var _PageStream_instances, _PageStream_abort, _PageStream_key, _PageStream_next, _PageStream_writes, _PageStream_sending, _PageStream_path, _PageStream_error, _PageStream_request, _PageStream_read, _PageStream_queue, _PageStream_send;
/** Bytes waiting to go, past which writes are refused. */
const MAX_WRITES = 2048;
const MAX_QUEUED = 16 << 20;
const encode = (text) => new TextEncoder().encode(text);
const decode = (bytes) => new TextDecoder().decode(bytes);
// A WebSocket bypasses the browser's encrypted channel. A page served by
// the worker uses fetch in both directions and cannot fall back on reconnect.
export function controlled() {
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
const FRAME_LIMIT = 5 << 20;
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
