var __classPrivateFieldGet = (this && this.__classPrivateFieldGet) || function (receiver, state, kind, f) {
    if (kind === "a" && !f) throw new TypeError("Private accessor was defined without a getter");
    if (typeof state === "function" ? receiver !== state || !f : !state.has(receiver)) throw new TypeError("Cannot read private member from an object whose class did not declare it");
    return kind === "m" ? f : kind === "a" ? f.call(receiver) : f ? f.value : state.get(receiver);
};
var __classPrivateFieldSet = (this && this.__classPrivateFieldSet) || function (receiver, state, value, kind, f) {
    if (kind === "m") throw new TypeError("Private method is not writable");
    if (kind === "a" && !f) throw new TypeError("Private accessor was defined without a setter");
    if (typeof state === "function" ? receiver !== state || !f : !state.has(receiver)) throw new TypeError("Cannot write private member to an object whose class did not declare it");
    return (kind === "a" ? f.call(receiver, value) : f ? f.value = value : state.set(receiver, value)), value;
};
var _Wires_instances, _Wires_socket, _Wires_streams, _Wires_ids, _Wires_adding, _Wires_last, _Wires_next, _Wires_scheduled, _Wires_returning, _Wires_closed, _Wires_why, _Wires_stream, _Wires_added, _Wires_schedule, _Wires_flush;
// The owner authenticates the session and agrees on the bindings
// before handing this client an open, dedicated socket. The page may change
// its bindings while the socket lasts, in text beside the wires' messages.
import { PageStream, wrappedPage } from "./rooms.js";
const PATH = "/.webapps/wires";
export const protocol = "indre.wires.v1";
export const Data = 0, Droppable = 1, End = 2, WireError = 4;
const Credit = 8, Window = 65536;
// Credit is a message too, and through the hub a request of its own. It waits
// for more, until there is a quarter of a window of it or so many ms.
const Enough = Window / 4, Soon = 50;
function invalid() { throw new Error("invalid wire frame"); }
function check({ flags, bytes }) {
    if (!(bytes instanceof Uint8Array))
        invalid();
    switch (flags) {
        case Data:
        case Droppable:
            if (bytes.length > Window)
                invalid();
            return;
        case End:
            if (bytes.length)
                invalid();
            return;
        case WireError:
            if (!bytes.length || bytes.length > 256)
                invalid();
            new TextDecoder("utf-8", { fatal: true }).decode(bytes);
            return;
        default: invalid();
    }
}
function cost(f) {
    return f.flags === End || f.flags === WireError ? 0 : Math.max(1024, f.bytes.length);
}
function uint(n) {
    const out = [];
    while (n >= 128) {
        out.push((n & 127) | 128);
        n >>>= 7;
    }
    out.push(n);
    return out;
}
function encode(id, { flags, bytes }) {
    const header = [...uint(id), flags, ...uint(bytes.length)];
    const message = new Uint8Array(header.length + bytes.length);
    message.set(header);
    message.set(bytes, header.length);
    return message;
}
function decode(data) {
    if (!(data instanceof ArrayBuffer) || data.byteLength > Window + 9)
        invalid();
    const b = new Uint8Array(data);
    let i = 0;
    function number() {
        let n = 0;
        for (let shift = 0; shift <= 28; shift += 7) {
            const v = b[i++];
            if (v === undefined || (shift && v === 0) || (shift === 28 && v > 15))
                invalid();
            n += (v & 127) * 2 ** shift;
            if (v < 128)
                return n;
        }
        return invalid();
    }
    const id = number();
    const flags = b[i++];
    const size = number();
    if (size !== b.length - i)
        invalid();
    if (flags === Credit) {
        const credit = number();
        if (!credit || i !== b.length)
            invalid();
        return { id, credit };
    }
    const frame = { flags, bytes: b.subarray(i) };
    check(frame);
    return { id, frame };
}
class Stream {
    constructor() {
        this.incoming = [];
        this.outgoing = [];
        this.received = 0;
        this.queued = 0;
        this.sent = 0;
        this.grant = 0;
        this.readEnd = false;
        this.writeEnd = false;
        this.preferData = false;
        this.gone = false;
    }
    // Alternate credit and data if both are pending on this wire.
    next() {
        const first = this.outgoing[0];
        const ready = first && this.sent + cost(first) <= Window;
        if (this.grant && (!this.preferData || !ready)) {
            const bytes = new Uint8Array(uint(this.grant));
            this.received -= this.grant;
            this.grant = 0;
            this.preferData = true;
            return { flags: Credit, bytes };
        }
        if (!ready)
            return;
        this.outgoing.shift();
        this.queued -= cost(first);
        this.sent += cost(first);
        this.preferData = false;
        return first;
    }
}
export class Wires {
    constructor(socket, ids) {
        _Wires_instances.add(this);
        _Wires_socket.set(this, void 0);
        _Wires_streams.set(this, new Map());
        _Wires_ids.set(this, void 0);
        /** What waits to hear whether its names were added, in the order asked. */
        _Wires_adding.set(this, []);
        _Wires_last.set(this, 0);
        _Wires_next.set(this, 0);
        _Wires_scheduled.set(this, false);
        _Wires_returning.set(this, void 0);
        _Wires_closed.set(this, false);
        _Wires_why.set(this, "wire closed");
        const stream = socket instanceof PageStream;
        if (socket.readyState !== WebSocket.OPEN || !stream && socket.protocol !== protocol)
            invalid();
        for (const id of ids) {
            if (!Number.isInteger(id) || id < 1 || id > 0xffffffff || __classPrivateFieldGet(this, _Wires_streams, "f").has(id))
                invalid();
            __classPrivateFieldGet(this, _Wires_streams, "f").set(id, new Stream());
        }
        __classPrivateFieldSet(this, _Wires_ids, [...__classPrivateFieldGet(this, _Wires_streams, "f").keys()], "f");
        __classPrivateFieldSet(this, _Wires_last, Math.max(0, ...__classPrivateFieldGet(this, _Wires_ids, "f")), "f");
        __classPrivateFieldSet(this, _Wires_socket, socket, "f");
        if (!stream) {
            socket.binaryType = "arraybuffer";
            socket.onerror = () => this.close();
        }
        socket.onclose = ({ reason }) => {
            if (reason && !__classPrivateFieldGet(this, _Wires_closed, "f"))
                __classPrivateFieldSet(this, _Wires_why, __classPrivateFieldGet(this, _Wires_why, "f") + (": " + reason), "f");
            this.close();
        };
        socket.onmessage = ({ data }) => {
            var _a;
            if (__classPrivateFieldGet(this, _Wires_closed, "f"))
                return;
            try {
                if (typeof data === "string")
                    return __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_added).call(this, data);
                const { id, credit, frame } = decode(data);
                // What was on its way as the page let the name go.
                if (id <= __classPrivateFieldGet(this, _Wires_last, "f") && !__classPrivateFieldGet(this, _Wires_streams, "f").has(id) && !__classPrivateFieldGet(this, _Wires_adding, "f").some(a => a.ids.includes(id)))
                    return;
                const s = __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_stream).call(this, id);
                if (credit !== undefined) {
                    if (credit > s.sent)
                        invalid();
                    s.sent -= credit;
                    __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_schedule).call(this);
                    return;
                }
                if (s.readEnd || s.received + cost(frame) > Window)
                    invalid();
                s.received += cost(frame);
                s.readEnd = frame.flags === End || frame.flags === WireError;
                s.incoming.push(frame);
                (_a = s.wake) === null || _a === void 0 ? void 0 : _a.call(s);
            }
            catch (_b) {
                this.close();
            }
        };
    }
    /** Listen and send to more names, all or none, while the others go on. Gives
     * their ids in order. What is sent to a name before it is added isn't had. */
    async add(names) {
        const add = asked(names);
        if (__classPrivateFieldGet(this, _Wires_closed, "f") || __classPrivateFieldGet(this, _Wires_socket, "f").readyState !== WebSocket.OPEN)
            throw new Error(__classPrivateFieldGet(this, _Wires_why, "f"));
        __classPrivateFieldGet(this, _Wires_socket, "f").send(JSON.stringify({ add }));
        // Both ends count the ids alike, also of names that are refused.
        const ids = add.map(() => { var _a; return __classPrivateFieldSet(this, _Wires_last, (_a = __classPrivateFieldGet(this, _Wires_last, "f"), ++_a), "f"); });
        const added = await new Promise(settle => { __classPrivateFieldGet(this, _Wires_adding, "f").push({ ids, settle }); });
        if (!added)
            throw new Error(__classPrivateFieldGet(this, _Wires_closed, "f") ? __classPrivateFieldGet(this, _Wires_why, "f") : "wire binding failed");
        return ids;
    }
    /** Let names go, while the others go on. What came and wasn't read is
     * dropped, and so is what waits to be sent. The last is left with close. */
    remove(...ids) {
        var _a;
        const gone = new Set(ids);
        for (const id of gone)
            __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_stream).call(this, id);
        if (!gone.size)
            return;
        if (__classPrivateFieldGet(this, _Wires_closed, "f") || __classPrivateFieldGet(this, _Wires_socket, "f").readyState !== WebSocket.OPEN)
            throw new Error(__classPrivateFieldGet(this, _Wires_why, "f"));
        if (gone.size === __classPrivateFieldGet(this, _Wires_streams, "f").size)
            throw new Error("close the wires to let the last name go");
        __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_flush).call(this);
        if (__classPrivateFieldGet(this, _Wires_closed, "f"))
            throw new Error(__classPrivateFieldGet(this, _Wires_why, "f"));
        __classPrivateFieldGet(this, _Wires_socket, "f").send(JSON.stringify({ remove: [...gone] }));
        for (const id of gone) {
            const s = __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_stream).call(this, id);
            __classPrivateFieldGet(this, _Wires_streams, "f").delete(id);
            s.incoming.length = s.outgoing.length = 0;
            s.gone = true;
            (_a = s.wake) === null || _a === void 0 ? void 0 : _a.call(s);
        }
        __classPrivateFieldSet(this, _Wires_ids, [...__classPrivateFieldGet(this, _Wires_streams, "f").keys()], "f");
        __classPrivateFieldSet(this, _Wires_next, 0, "f");
    }
    /** False means the queue is full. A terminal frame always fits. */
    send(id, bytes, flags = Data) {
        const s = __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_stream).call(this, id);
        if (__classPrivateFieldGet(this, _Wires_closed, "f") || __classPrivateFieldGet(this, _Wires_socket, "f").readyState !== WebSocket.OPEN || s.writeEnd)
            throw new Error(__classPrivateFieldGet(this, _Wires_why, "f"));
        const f = { flags, bytes };
        check(f);
        const last = s.outgoing[s.outgoing.length - 1];
        const replace = flags === Droppable && (last === null || last === void 0 ? void 0 : last.flags) === Droppable;
        const extra = cost(f) - (replace ? cost(last) : 0);
        if (s.queued + extra > Window)
            return false;
        f.bytes = new Uint8Array(bytes);
        s.queued += extra;
        if (replace)
            s.outgoing.pop();
        s.outgoing.push(f);
        s.writeEnd = flags === End || flags === WireError;
        __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_schedule).call(this);
        return true;
    }
    /** One pending read per wire. End and WireError follow all prior data. */
    async read(id) {
        var _a;
        const s = __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_stream).call(this, id);
        if (s.wake)
            throw new Error("read already pending");
        if (!s.incoming.length && !s.readEnd && !__classPrivateFieldGet(this, _Wires_closed, "f")) {
            await new Promise(resolve => { s.wake = resolve; });
            delete s.wake;
        }
        const f = s.incoming.shift();
        if (!f)
            throw new Error(s.gone ? "wire removed" : __classPrivateFieldGet(this, _Wires_why, "f"));
        s.grant += cost(f);
        if (s.grant >= Enough)
            __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_schedule).call(this);
        else if (s.grant)
            __classPrivateFieldSet(this, _Wires_returning, (_a = __classPrivateFieldGet(this, _Wires_returning, "f")) !== null && _a !== void 0 ? _a : setTimeout(() => __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_schedule).call(this), Soon), "f");
        return f;
    }
    /** True once either end has closed it. Connect again for another. */
    get closed() { return __classPrivateFieldGet(this, _Wires_closed, "f"); }
    /** Close every wire, cancelling unsent data and releasing the bindings. */
    close() {
        var _a;
        if (__classPrivateFieldGet(this, _Wires_closed, "f"))
            return;
        __classPrivateFieldSet(this, _Wires_closed, true, "f");
        clearTimeout(__classPrivateFieldGet(this, _Wires_returning, "f"));
        for (const s of __classPrivateFieldGet(this, _Wires_streams, "f").values()) {
            s.outgoing.length = 0;
            (_a = s.wake) === null || _a === void 0 ? void 0 : _a.call(s);
        }
        for (const { settle } of __classPrivateFieldGet(this, _Wires_adding, "f").splice(0))
            settle(false);
        __classPrivateFieldGet(this, _Wires_socket, "f").close(1000);
    }
}
_Wires_socket = new WeakMap(), _Wires_streams = new WeakMap(), _Wires_ids = new WeakMap(), _Wires_adding = new WeakMap(), _Wires_last = new WeakMap(), _Wires_next = new WeakMap(), _Wires_scheduled = new WeakMap(), _Wires_returning = new WeakMap(), _Wires_closed = new WeakMap(), _Wires_why = new WeakMap(), _Wires_instances = new WeakSet(), _Wires_stream = function _Wires_stream(id) {
    var _a;
    return (_a = __classPrivateFieldGet(this, _Wires_streams, "f").get(id)) !== null && _a !== void 0 ? _a : invalid();
}, _Wires_added = function _Wires_added(answer) {
    const asked = __classPrivateFieldGet(this, _Wires_adding, "f").shift();
    if (!asked || answer !== "ok" && answer !== "no")
        invalid();
    if (answer === "ok") {
        for (const id of asked.ids)
            __classPrivateFieldGet(this, _Wires_streams, "f").set(id, new Stream());
        __classPrivateFieldSet(this, _Wires_ids, [...__classPrivateFieldGet(this, _Wires_streams, "f").keys()], "f");
    }
    asked.settle(answer === "ok");
}, _Wires_schedule = function _Wires_schedule() {
    if (__classPrivateFieldGet(this, _Wires_scheduled, "f") || __classPrivateFieldGet(this, _Wires_closed, "f"))
        return;
    __classPrivateFieldSet(this, _Wires_scheduled, true, "f");
    queueMicrotask(() => __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_flush).call(this));
}, _Wires_flush = function _Wires_flush() {
    clearTimeout(__classPrivateFieldGet(this, _Wires_returning, "f"));
    __classPrivateFieldSet(this, _Wires_returning, undefined, "f");
    if (__classPrivateFieldGet(this, _Wires_closed, "f"))
        return;
    if (__classPrivateFieldGet(this, _Wires_socket, "f").readyState !== WebSocket.OPEN)
        return this.close();
    let idle = 0;
    while (idle < __classPrivateFieldGet(this, _Wires_ids, "f").length) {
        // WebSocket has no drain event. Bound its buffer across all wires.
        if (__classPrivateFieldGet(this, _Wires_socket, "f").bufferedAmount >= Window) {
            setTimeout(() => __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_flush).call(this), 16);
            return;
        }
        const id = __classPrivateFieldGet(this, _Wires_ids, "f")[__classPrivateFieldGet(this, _Wires_next, "f")];
        __classPrivateFieldSet(this, _Wires_next, (__classPrivateFieldGet(this, _Wires_next, "f") + 1) % __classPrivateFieldGet(this, _Wires_ids, "f").length, "f");
        const f = __classPrivateFieldGet(this, _Wires_instances, "m", _Wires_stream).call(this, id).next();
        if (!f) {
            idle++;
            continue;
        }
        try {
            __classPrivateFieldGet(this, _Wires_socket, "f").send(encode(id, f));
        }
        catch (_a) {
            this.close();
            return;
        }
        idle = 0;
    }
    __classPrivateFieldSet(this, _Wires_scheduled, false, "f");
};
function asked(names) {
    if (!Array.isArray(names) || !names.length)
        invalid();
    return names.map(n => typeof n === "string" ? { name: n } : n);
}
/** Bind in order. The first name gets id 1, the next id 2. The same names meet on every device that has the app open.
 * token is the one in the page's address, or "" where a link opened the page on a paired device: the app's own names
 * alone, none exported or another app's. */
export async function connect(token, names) {
    const wrapped = wrappedPage();
    if (location.protocol !== "https:" &&
        (location.protocol !== "http:" || !/^([a-z0-9][a-z0-9-]{0,62}\.)+localhost(:\d+)?$/.test(location.host))) {
        throw new Error("wires need an app's own origin");
    }
    const url = new URL(PATH, location.origin);
    url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
    if (typeof token !== "string")
        invalid();
    const bindings = asked(names);
    const binding = JSON.stringify(names.every(n => typeof n === "string") ? { token, names } : { token, bindings });
    const ids = names.map((_, i) => i + 1);
    return new Promise((resolve, reject) => {
        const socket = wrapped ? new PageStream(PATH, (_, message) => new Error(message)) : new WebSocket(url.href, protocol);
        const fail = () => {
            silence(socket);
            socket.close(1000);
            reject(new Error("wire binding failed"));
        };
        if (!(socket instanceof PageStream))
            socket.onerror = fail;
        socket.onclose = fail;
        socket.onopen = () => {
            if (!(socket instanceof PageStream) && (socket.protocol !== protocol || socket.url !== url.href))
                return fail();
            socket.onmessage = ({ data }) => {
                if (data !== "ok" || socket.readyState !== WebSocket.OPEN)
                    return fail();
                resolve(new Wires(socket, ids));
            };
            try {
                socket.send(binding);
            }
            catch (_a) {
                fail();
            }
        };
    });
}
function silence(socket) {
    const none = () => undefined;
    if (!(socket instanceof PageStream))
        socket.onerror = none;
    socket.onopen = socket.onclose = socket.onmessage = none;
}
