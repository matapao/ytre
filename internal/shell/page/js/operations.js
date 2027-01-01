// An app's operations, from its pages (internal/operations). A page serves
// the operations its app declares in app.json, calls them, lists them and
// follows the app's state. Every operation is an MCP tool, and a call is one
// stateless MCP tools/call request, carried as its bytes to the page that
// holds the operation and back. Arguments are checked against the
// operation's input schema before a handler runs, and a result against its
// output schema before it is returned, with the rules ytre checks schemas by.
// Between two pages a request, its answer and its streams are sealed: ytre
// carries them and can't read them in passing.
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
var __await = (this && this.__await) || function (v) { return this instanceof __await ? (this.v = v, this) : new __await(v); }
var __asyncGenerator = (this && this.__asyncGenerator) || function (thisArg, _arguments, generator) {
    if (!Symbol.asyncIterator) throw new TypeError("Symbol.asyncIterator is not defined.");
    var g = generator.apply(thisArg, _arguments || []), i, q = [];
    return i = Object.create((typeof AsyncIterator === "function" ? AsyncIterator : Object).prototype), verb("next"), verb("throw"), verb("return", awaitReturn), i[Symbol.asyncIterator] = function () { return this; }, i;
    function awaitReturn(f) { return function (v) { return Promise.resolve(v).then(f, reject); }; }
    function verb(n, f) { if (g[n]) { i[n] = function (v) { return new Promise(function (a, b) { q.push([n, v, a, b]) > 1 || resume(n, v); }); }; if (f) i[n] = f(i[n]); } }
    function resume(n, v) { try { step(g[n](v)); } catch (e) { settle(q[0][3], e); } }
    function step(r) { r.value instanceof __await ? Promise.resolve(r.value.v).then(fulfill, reject) : settle(q[0][2], r); }
    function fulfill(value) { resume("next", value); }
    function reject(value) { resume("throw", value); }
    function settle(f, v) { if (f(v), q.shift(), q.length) resume(q[0][0], q[0][1]); }
};
var __asyncValues = (this && this.__asyncValues) || function (o) {
    if (!Symbol.asyncIterator) throw new TypeError("Symbol.asyncIterator is not defined.");
    var m = o[Symbol.asyncIterator], i;
    return m ? m.call(o) : (o = typeof __values === "function" ? __values(o) : o[Symbol.iterator](), i = {}, verb("next"), verb("throw"), verb("return"), i[Symbol.asyncIterator] = function () { return this; }, i);
    function verb(n) { i[n] = o[n] && function (v) { return new Promise(function (resolve, reject) { v = o[n](v), settle(resolve, reject, v.done, v.value); }); }; }
    function settle(resolve, reject, d, v) { Promise.resolve(v).then(function(v) { resolve({ value: v, done: d }); }, reject); }
};
var _a;
var _b, _c;
var _Link_instances, _Link_token, _Link_WS, _Link_ws, _Link_session, _Link_sent, _Link_got, _Link_acked, _Link_out, _Link_outSize, _Link_open, _Link_ackTimer, _Link_retry, _Link_tries, _Link_put, _Link_write, _Link_fault, _Link_connect, _Link_heard, _Link_ack, _Link_drop, _Link_lost, _Credit_wake, _Incoming_chunks, _Incoming_ended, _Incoming_wake, _Incoming_read, _Incoming_told, _Seal_instances, _Seal_key, _Seal_n, _Seal_algorithm;
import { encapsulate, PUBLIC, pair } from "./mlkem.js";
import { PageStream, wrappedPage } from "./names.js";
const wrapped = wrappedPage();
const PATH = "/.webapps/operations";
const PROTOCOL = "webapps.operations.v1";
/** The MCP revision calls are made in. */
export const VERSION = "2026-07-28";
const MAX_HEAD = 16 << 10;
const MAX_BODY = 1 << 20;
const SEAL = 16; // what sealing adds
const CHUNK = 64 << 10; // stream bytes in one message
const WINDOW = 256 << 10; // stream bytes sent ahead of what was read
const MAX_UNACKED = 1024; // messages sent and not yet acknowledged
const MAX_UNACKED_SIZE = 16 << 20;
const MAX_CALLS = 64; // calls it makes open at once
const MAX_RUNS = 4 * MAX_CALLS; // and calls it answers: more than one caller can have
const MEMO = 256; // results remembered by their idempotency key
const KEY = "idempotencyKey";
const CLOSED = 4000; // the code it closes a failed connection with: a browser takes 1000, and 3000 to 4999
/** Why something failed: a code and words. Codes: invalid, unavailable,
 * nobody, refused, busy, timeout, cancelled, lost, failed. */
export class OperationError extends Error {
    constructor(code, message) {
        super(message);
        this.name = "OperationError";
        this.code = code;
    }
}
const fail = (code, message) => new OperationError(code, message);
const TYPES = ["object", "array", "string", "number", "integer", "boolean", "null"];
const MAX_DEPTH = 32, MAX_NODES = 1024, MAX_ENUM = 256, MAX_PATTERN = 256, MAX_LENGTH = 2 ** 31;
const isObject = (v) => typeof v === "object" && v !== null && !Array.isArray(v);
const has = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
const points = (s) => Array.from(s).length;
/** Checks schema against the subset and compiles it. */
export function compile(schema) {
    return compileAt(schema, "", 0, { n: 0 });
}
function compileAt(v, at, depth, nodes) {
    if (++nodes.n > MAX_NODES || depth > MAX_DEPTH)
        throw fail("invalid", `${at}: too deep or too large`);
    if (!isObject(v))
        throw fail("invalid", `${at}: a schema is an object`);
    const s = { minLength: 0, maxLength: -1 };
    const bad = (word, why) => fail("invalid", `${at}/${word}: ${why}`);
    for (const word of Object.keys(v).sort()) {
        const val = v[word];
        switch (word) {
            case "type": {
                const list = typeof val === "string" ? [val] : Array.isArray(val) ? val : null;
                if (!list || !list.length)
                    throw bad(word, "a type name or a list of them");
                if (list.some((t, i) => typeof t !== "string" || list.indexOf(t) !== i))
                    throw bad(word, "a list of distinct type names");
                for (const t of list)
                    if (!TYPES.includes(t))
                        throw bad(word, `unknown type ${JSON.stringify(t)}`);
                s.types = list;
                break;
            }
            case "properties":
                if (!isObject(val))
                    throw bad(word, "an object of schemas");
                s.properties = new Map();
                for (const name of Object.keys(val))
                    s.properties.set(name, compileAt(val[name], `${at}/properties/${name}`, depth + 1, nodes));
                break;
            case "required":
                if (!Array.isArray(val) || val.some((x, i) => typeof x !== "string" || val.indexOf(x) !== i))
                    throw bad(word, "a list of distinct names");
                s.required = val;
                break;
            case "additionalProperties":
                if (typeof val === "boolean")
                    s.closed = !val;
                else
                    s.additional = compileAt(val, `${at}/additionalProperties`, depth + 1, nodes);
                break;
            case "items":
                s.items = compileAt(val, `${at}/items`, depth + 1, nodes);
                break;
            case "enum":
                if (!Array.isArray(val) || !val.length || val.length > MAX_ENUM)
                    throw bad(word, "a list of 1 to 256 values");
                s.enum = val;
                break;
            case "const":
                s.hasConst = true;
                s.constant = val;
                break;
            case "minimum":
            case "maximum":
                if (typeof val !== "number" || !Number.isFinite(val))
                    throw bad(word, "a number");
                s[word] = val;
                break;
            case "minLength":
            case "maxLength":
                if (typeof val !== "number" || !Number.isInteger(val) || val < 0 || val > MAX_LENGTH)
                    throw bad(word, "a whole number, 0 or more");
                s[word] = val;
                break;
            case "pattern":
                if (typeof val !== "string" || points(val) > MAX_PATTERN)
                    throw bad(word, "a pattern of at most 256 characters");
                s.pattern = pattern(val, why => bad(word, why));
                break;
            default:
                throw bad(word, "not in the subset of JSON Schema operations use");
        }
    }
    return s;
}
function typeOf(v) {
    if (v === null)
        return "null";
    if (Array.isArray(v))
        return "array";
    switch (typeof v) {
        case "object": return "object";
        case "string": return "string";
        case "boolean": return "boolean";
        case "number": return Number.isInteger(v) ? "integer" : "number";
    }
    return "";
}
/** Why value, as JSON.parse reads JSON, doesn't match schema, or null. */
export function check(schema, value, at = "") {
    var _a;
    var _b;
    const where = (why) => at ? `${at}: ${why}` : why;
    const t = typeOf(value);
    if (!t)
        return where("not a JSON value");
    if (typeof value === "number" && !Number.isFinite(value))
        return where("a number out of range");
    const s = schema;
    if (s.types && !s.types.includes(t) && (t !== "integer" || !s.types.includes("number")))
        return where(`must be ${s.types.join(" or ")}`);
    if (s.hasConst && !equal(value, s.constant))
        return where("must be the one value allowed");
    if (s.enum && !s.enum.some(e => equal(value, e)))
        return where("must be one of the values allowed");
    if (typeof value === "number") {
        if (s.minimum !== undefined && value < s.minimum)
            return where("too small");
        if (s.maximum !== undefined && value > s.maximum)
            return where("too large");
    }
    else if (typeof value === "string") {
        const n = points(value);
        if (n < s.minLength)
            return where("too short");
        if (s.maxLength >= 0 && n > s.maxLength)
            return where("too long");
        if (s.pattern && !s.pattern.test(value))
            return where("doesn't match its pattern");
    }
    else if (Array.isArray(value)) {
        if (s.items) {
            for (let i = 0; i < value.length; i++) {
                const why = check(s.items, value[i], `${at}/${i}`);
                if (why)
                    return why;
            }
        }
    }
    else if (isObject(value)) {
        for (const name of (_b = s.required) !== null && _b !== void 0 ? _b : [])
            if (!has(value, name))
                return where(`missing ${name}`);
        for (const name of Object.keys(value).sort()) {
            const p = (_a = s.properties) === null || _a === void 0 ? void 0 : _a.get(name);
            const why = p ? check(p, value[name], `${at}/${name}`)
                : s.closed ? where(`unexpected ${name}`)
                    : s.additional ? check(s.additional, value[name], `${at}/${name}`) : null;
            if (why)
                return why;
        }
    }
    return null;
}
function equal(a, b) {
    if (Array.isArray(a))
        return Array.isArray(b) && a.length === b.length && a.every((x, i) => equal(x, b[i]));
    if (isObject(a)) {
        if (!isObject(b))
            return false;
        const keys = Object.keys(a);
        return keys.length === Object.keys(b).length && keys.every(k => has(b, k) && equal(a[k], b[k]));
    }
    return a === b;
}
// pattern accepts what ytre's Go reads the same way: no lookarounds, named
// groups, backreferences, property or control escapes, nested classes, []
// or [^], ranges ending in \d, \w, \s or a dash, surrogate \u escapes,
// unmatched } or ], or repeats past 1000.
function pattern(src, bad) {
    const r = [...src];
    let atom = false;
    for (let i = 0; i < r.length; i++) {
        const c = r[i];
        switch (c) {
            case "\\": {
                if (i + 1 === r.length)
                    throw bad("a pattern can't end in \\");
                const n = escape(r, ++i, false);
                if (n < 0)
                    throw bad(`unsupported escape \\${r[i]}`);
                atom = r[i] !== "b" && r[i] !== "B";
                i += n;
                break;
            }
            case ".":
            case ")":
                atom = true;
                break;
            case "(":
                if (r[i + 1] === "?") {
                    if (r[i + 2] !== ":")
                        throw bad("only (?: groups");
                    i += 2;
                }
                atom = false;
                break;
            case "[": {
                const end = charClass(r, i);
                if (end < 0)
                    throw bad("unsupported character class");
                i = end;
                atom = true;
                break;
            }
            case "*":
            case "+":
            case "?":
                if (!atom)
                    throw bad("nothing to repeat");
                if (r[i + 1] === "?")
                    i++;
                atom = false;
                break;
            case "{": {
                const end = quantifier(r, i);
                if (!atom || end < 0)
                    throw bad("{ must be a repeat count after something");
                i = end;
                if (r[i + 1] === "?")
                    i++;
                atom = false;
                break;
            }
            case "}":
            case "]":
                throw bad(`unmatched ${c}`);
            case "^":
            case "$":
            case "|":
                atom = false;
                break;
            default:
                atom = true;
        }
    }
    try {
        // Only what is checked above gets here, and it runs in the page of the app that wrote it.
        // nosemgrep: javascript.lang.security.audit.detect-non-literal-regexp.detect-non-literal-regexp
        return new RegExp(src, "u");
    }
    catch (_a) {
        throw bad("invalid pattern");
    }
}
const HEX = /^[0-9a-fA-F]+$/;
// escape is how many more code points the escape at r[i] takes, or -1.
function escape(r, i, inClass) {
    var _a;
    const c = (_a = r[i]) !== null && _a !== void 0 ? _a : "";
    if ("dDwWstnrfv".includes(c))
        return 0;
    if (c === "b" || c === "B" || c === "S")
        return inClass ? -1 : 0;
    if (c === "u") {
        const h = r.slice(i + 1, i + 5).join("");
        if (h.length === 4 && HEX.test(h)) {
            const n = parseInt(h, 16);
            if (n < 0xd800 || n > 0xdfff)
                return 4;
        }
        return -1;
    }
    if (c === "x") {
        const h = r.slice(i + 1, i + 3).join("");
        return h.length === 2 && HEX.test(h) ? 2 : -1;
    }
    if (c === "-")
        return inClass ? 0 : -1;
    return c && "^$\\.*+?()[]{}|/".includes(c) ? 0 : -1;
}
// charClass is where the class at r[i] ends, or -1.
function charClass(r, i) {
    var _a;
    const items = [];
    let j = i + 1;
    if (r[j] === "^")
        j++;
    for (; j < r.length && r[j] !== "]"; j++) {
        const c = r[j];
        if (c === "[")
            return -1;
        if (c === "\\") {
            if (j + 1 === r.length)
                return -1;
            const n = escape(r, j + 1, true);
            if (n < 0)
                return -1;
            items.push({ short: "dDwWs".includes((_a = r[j + 1]) !== null && _a !== void 0 ? _a : ""), dash: false });
            j += 1 + n;
        }
        else {
            items.push({ short: false, dash: c === "-" });
        }
    }
    if (j === r.length || !items.length)
        return -1;
    for (let k = 1; k < items.length - 1; k++) {
        const a = items[k - 1], it = items[k], z = items[k + 1];
        if ((it === null || it === void 0 ? void 0 : it.dash) && ((a === null || a === void 0 ? void 0 : a.short) || (z === null || z === void 0 ? void 0 : z.short) || (a === null || a === void 0 ? void 0 : a.dash) || (z === null || z === void 0 ? void 0 : z.dash)))
            return -1;
    }
    return j;
}
// quantifier is where the {n}, {n,} or {n,m} at r[i] ends, or -1.
function quantifier(r, i) {
    const end = r.indexOf("}", i);
    if (end < 0)
        return -1;
    const [lo = "", hi, extra] = r.slice(i + 1, end).join("").split(",");
    const count = (s) => /^(0|[1-9][0-9]*)$/.test(s) && Number(s) <= 1000 ? Number(s) : -1;
    const a = count(lo);
    if (a < 0 || extra !== undefined)
        return -1;
    if (hi !== undefined && hi !== "" && count(hi) < a)
        return -1;
    return end;
}
function know(tool) {
    var _a, _b, _c, _d;
    const input = compile(tool.inputSchema);
    const required = Array.isArray(tool.inputSchema.required) ? tool.inputSchema.required : [];
    return {
        tool, input, output: compile(tool.outputSchema), changes: ((_a = tool.annotations) === null || _a === void 0 ? void 0 : _a.readOnlyHint) !== true,
        keyed: required.includes(KEY) && ((_d = (_c = (_b = input.properties) === null || _b === void 0 ? void 0 : _b.get(KEY)) === null || _c === void 0 ? void 0 : _c.types) === null || _d === void 0 ? void 0 : _d.join()) === "string",
    };
}
const encoder = new TextEncoder(), decoder = new TextDecoder();
function frame(h, body) {
    var _a;
    const line = encoder.encode(JSON.stringify(h) + "\n");
    const out = new Uint8Array(line.length + ((_a = body === null || body === void 0 ? void 0 : body.length) !== null && _a !== void 0 ? _a : 0));
    out.set(line);
    if (body)
        out.set(body, line.length);
    return out;
}
function unframe(b) {
    const i = b.indexOf(10);
    if (i < 0 || i > MAX_HEAD || b.length - i - 1 > MAX_BODY + SEAL)
        return null;
    try {
        const h = JSON.parse(decoder.decode(b.subarray(0, i)));
        return isObject(h) && typeof h.op === "string" ? [h, b.slice(i + 1)] : null;
    }
    catch (_a) {
        return null;
    }
}
// rawMember is the text of the last member key of the JSON object text, as
// it is written: a request's id goes back in its answer unchanged.
function rawMember(text, key) {
    const ws = (i) => {
        var _a;
        while (i < text.length && " \t\n\r".includes((_a = text[i]) !== null && _a !== void 0 ? _a : ""))
            i++;
        return i;
    };
    const str = (i) => {
        for (i++; i < text.length; i++) {
            if (text[i] === "\\")
                i++;
            else if (text[i] === '"')
                return i + 1;
        }
        return -1;
    };
    const value = (i) => {
        var _a;
        if (text[i] === '"')
            return str(i);
        if (text[i] === "{" || text[i] === "[") {
            for (let depth = 0; i < text.length; i++) {
                const c = text[i];
                if (c === '"') {
                    i = str(i) - 1;
                    if (i < 0)
                        return -1;
                }
                else if (c === "{" || c === "[")
                    depth++;
                else if ((c === "}" || c === "]") && --depth === 0)
                    return i + 1;
            }
            return -1;
        }
        while (i < text.length && !",}] \t\n\r".includes((_a = text[i]) !== null && _a !== void 0 ? _a : ""))
            i++;
        return i;
    };
    let i = ws(0), found;
    if (text[i++] !== "{")
        return undefined;
    for (;;) {
        i = ws(i);
        if (text[i] !== '"')
            return found;
        const end = str(i);
        if (end < 0)
            return found;
        const name = JSON.parse(text.slice(i, end));
        i = ws(end);
        if (text[i] !== ":")
            return found;
        const start = ws(i + 1), stop = value(start);
        if (stop < 0)
            return found;
        if (name === key)
            found = text.slice(start, stop);
        i = ws(stop);
        if (text[i] !== ",")
            return found;
        i++;
    }
}
// Link is the page's connection to its app's operations. It numbers what
// it sends, keeps it until the host acknowledges it and sends it again on
// the next connection; one that comes back within a minute resumes the
// same session.
class Link {
    constructor(token, WS, heard, started, stopped) {
        _Link_instances.add(this);
        _Link_token.set(this, void 0);
        _Link_WS.set(this, void 0);
        _Link_ws.set(this, null);
        _Link_session.set(this, "");
        _Link_sent.set(this, 0);
        _Link_got.set(this, 0);
        _Link_acked.set(this, 0);
        _Link_out.set(this, []);
        _Link_outSize.set(this, 0);
        _Link_open.set(this, false);
        _Link_ackTimer.set(this, null);
        _Link_retry.set(this, null);
        _Link_tries.set(this, 0);
        this.ended = false;
        __classPrivateFieldSet(this, _Link_token, token, "f");
        __classPrivateFieldSet(this, _Link_WS, WS, "f");
        this.heard = heard;
        this.started = started;
        this.stopped = stopped;
        __classPrivateFieldGet(this, _Link_instances, "m", _Link_connect).call(this);
    }
    send(h, body) {
        var _a;
        if (this.ended)
            throw fail("unavailable", "The connection to the app's operations ended.");
        if (__classPrivateFieldGet(this, _Link_out, "f").length >= MAX_UNACKED || __classPrivateFieldGet(this, _Link_outSize, "f") > MAX_UNACKED_SIZE)
            throw fail("busy", "Too many messages are waiting.");
        const k = { n: __classPrivateFieldSet(this, _Link_sent, (_a = __classPrivateFieldGet(this, _Link_sent, "f"), ++_a), "f"), b: frame(Object.assign(Object.assign({}, h), { n: __classPrivateFieldGet(this, _Link_sent, "f") }), body) };
        __classPrivateFieldGet(this, _Link_out, "f").push(k);
        __classPrivateFieldSet(this, _Link_outSize, __classPrivateFieldGet(this, _Link_outSize, "f") + k.b.length, "f");
        if (__classPrivateFieldGet(this, _Link_open, "f"))
            __classPrivateFieldGet(this, _Link_instances, "m", _Link_put).call(this, k);
        return k;
    }
    end(e) {
        if (this.ended)
            return;
        this.ended = true;
        if (__classPrivateFieldGet(this, _Link_retry, "f"))
            clearTimeout(__classPrivateFieldGet(this, _Link_retry, "f"));
        if (__classPrivateFieldGet(this, _Link_ackTimer, "f"))
            clearTimeout(__classPrivateFieldGet(this, _Link_ackTimer, "f"));
        const ws = __classPrivateFieldGet(this, _Link_ws, "f");
        __classPrivateFieldSet(this, _Link_ws, null, "f");
        ws === null || ws === void 0 ? void 0 : ws.close(1000);
        this.stopped(e);
    }
}
_Link_token = new WeakMap(), _Link_WS = new WeakMap(), _Link_ws = new WeakMap(), _Link_session = new WeakMap(), _Link_sent = new WeakMap(), _Link_got = new WeakMap(), _Link_acked = new WeakMap(), _Link_out = new WeakMap(), _Link_outSize = new WeakMap(), _Link_open = new WeakMap(), _Link_ackTimer = new WeakMap(), _Link_retry = new WeakMap(), _Link_tries = new WeakMap(), _Link_instances = new WeakSet(), _Link_put = function _Link_put(k) {
    k.went = true;
    __classPrivateFieldGet(this, _Link_instances, "m", _Link_write).call(this, k.b);
}, _Link_write = function _Link_write(b) {
    var _a, _b;
    try {
        (_a = __classPrivateFieldGet(this, _Link_ws, "f")) === null || _a === void 0 ? void 0 : _a.send(b);
    }
    catch (_c) {
        (_b = __classPrivateFieldGet(this, _Link_ws, "f")) === null || _b === void 0 ? void 0 : _b.close(CLOSED);
    }
}, _Link_fault = function _Link_fault(ws) {
    __classPrivateFieldSet(this, _Link_session, "", "f");
    ws.close(CLOSED);
}, _Link_connect = function _Link_connect() {
    __classPrivateFieldSet(this, _Link_open, false, "f");
    let ws;
    try {
        if (wrapped) {
            ws = new PageStream(PATH, fail);
        }
        else {
            const url = new URL(PATH, location.href);
            url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
            ws = new (__classPrivateFieldGet(this, _Link_WS, "f"))(url.href, PROTOCOL);
            ws.binaryType = "arraybuffer";
        }
    }
    catch (_a) {
        return __classPrivateFieldGet(this, _Link_instances, "m", _Link_lost).call(this, 1006, "");
    }
    __classPrivateFieldSet(this, _Link_ws, ws, "f");
    ws.onopen = () => __classPrivateFieldGet(this, _Link_instances, "m", _Link_write).call(this, frame({ op: "hello", token: __classPrivateFieldGet(this, _Link_token, "f"), session: __classPrivateFieldGet(this, _Link_session, "f"), got: __classPrivateFieldGet(this, _Link_got, "f") }));
    ws.onmessage = (ev) => {
        if (__classPrivateFieldGet(this, _Link_ws, "f") !== ws)
            return;
        const m = ev.data instanceof ArrayBuffer ? unframe(new Uint8Array(ev.data)) : null;
        if (!m)
            return __classPrivateFieldGet(this, _Link_instances, "m", _Link_fault).call(this, ws);
        __classPrivateFieldGet(this, _Link_instances, "m", _Link_heard).call(this, ws, m[0], m[1]);
    };
    ws.onclose = (ev) => {
        if (__classPrivateFieldGet(this, _Link_ws, "f") !== ws)
            return;
        __classPrivateFieldSet(this, _Link_ws, null, "f");
        __classPrivateFieldGet(this, _Link_instances, "m", _Link_lost).call(this, ev.code, ev.reason);
    };
}, _Link_heard = function _Link_heard(ws, h, body) {
    var _a;
    if (!__classPrivateFieldGet(this, _Link_open, "f")) {
        if (h.op !== "welcome" || typeof h.session !== "string" || typeof h.got !== "number")
            return __classPrivateFieldGet(this, _Link_instances, "m", _Link_fault).call(this, ws);
        __classPrivateFieldSet(this, _Link_open, true, "f");
        const fresh = h.session !== __classPrivateFieldGet(this, _Link_session, "f");
        if (fresh) {
            __classPrivateFieldSet(this, _Link_session, h.session, "f");
            __classPrivateFieldSet(this, _Link_sent, __classPrivateFieldSet(this, _Link_got, __classPrivateFieldSet(this, _Link_acked, 0, "f"), "f"), "f");
            __classPrivateFieldSet(this, _Link_out, [], "f");
            __classPrivateFieldSet(this, _Link_outSize, 0, "f");
        }
        else {
            __classPrivateFieldSet(this, _Link_tries, 0, "f");
            __classPrivateFieldGet(this, _Link_instances, "m", _Link_drop).call(this, h.got);
            for (const k of __classPrivateFieldGet(this, _Link_out, "f"))
                __classPrivateFieldGet(this, _Link_instances, "m", _Link_put).call(this, k);
        }
        this.started(fresh);
        return;
    }
    if (h.op === "ack") {
        if (typeof h.got === "number")
            __classPrivateFieldGet(this, _Link_instances, "m", _Link_drop).call(this, h.got);
        return;
    }
    if (typeof h.n !== "number" || h.n <= __classPrivateFieldGet(this, _Link_got, "f"))
        return;
    if (h.n !== __classPrivateFieldGet(this, _Link_got, "f") + 1)
        return __classPrivateFieldGet(this, _Link_instances, "m", _Link_fault).call(this, ws);
    __classPrivateFieldSet(this, _Link_got, h.n, "f");
    __classPrivateFieldSet(this, _Link_tries, 0, "f");
    if (__classPrivateFieldGet(this, _Link_got, "f") - __classPrivateFieldGet(this, _Link_acked, "f") >= 32)
        __classPrivateFieldGet(this, _Link_instances, "m", _Link_ack).call(this);
    else
        (_a = __classPrivateFieldGet(this, _Link_ackTimer, "f")) !== null && _a !== void 0 ? _a : __classPrivateFieldSet(this, _Link_ackTimer, setTimeout(() => __classPrivateFieldGet(this, _Link_instances, "m", _Link_ack).call(this), 100), "f");
    this.heard(h, body);
}, _Link_ack = function _Link_ack() {
    if (__classPrivateFieldGet(this, _Link_ackTimer, "f"))
        clearTimeout(__classPrivateFieldGet(this, _Link_ackTimer, "f"));
    __classPrivateFieldSet(this, _Link_ackTimer, null, "f");
    if (!__classPrivateFieldGet(this, _Link_open, "f") || __classPrivateFieldGet(this, _Link_got, "f") === __classPrivateFieldGet(this, _Link_acked, "f"))
        return;
    __classPrivateFieldSet(this, _Link_acked, __classPrivateFieldGet(this, _Link_got, "f"), "f");
    __classPrivateFieldGet(this, _Link_instances, "m", _Link_write).call(this, frame({ op: "ack", got: __classPrivateFieldGet(this, _Link_got, "f") }));
}, _Link_drop = function _Link_drop(got) {
    var _a, _b;
    var _c, _d;
    while (__classPrivateFieldGet(this, _Link_out, "f").length && ((_c = (_a = __classPrivateFieldGet(this, _Link_out, "f")[0]) === null || _a === void 0 ? void 0 : _a.n) !== null && _c !== void 0 ? _c : Infinity) <= got)
        __classPrivateFieldSet(this, _Link_outSize, __classPrivateFieldGet(this, _Link_outSize, "f") - ((_d = (_b = __classPrivateFieldGet(this, _Link_out, "f").shift()) === null || _b === void 0 ? void 0 : _b.b.length) !== null && _d !== void 0 ? _d : 0), "f");
}, _Link_lost = function _Link_lost(code, reason) {
    var _a, _b;
    __classPrivateFieldSet(this, _Link_open, false, "f");
    if (this.ended)
        return;
    if (code === 1008 && reason === "not allowed")
        return this.end(fail("refused", "This page may not use the app's operations: open it again from its home."));
    if (code === 1000 || code === 1008)
        __classPrivateFieldSet(this, _Link_session, "", "f"); // the session is over: start a new one
    const wait = Math.min(15000, 250 * 2 ** (__classPrivateFieldSet(this, _Link_tries, (_b = __classPrivateFieldGet(this, _Link_tries, "f"), _a = _b++, _b), "f"), _a)) * (0.75 + Math.random() / 2);
    __classPrivateFieldSet(this, _Link_retry, setTimeout(() => {
        __classPrivateFieldSet(this, _Link_retry, null, "f");
        if (!this.ended)
            __classPrivateFieldGet(this, _Link_instances, "m", _Link_connect).call(this);
    }, wait), "f");
};
// -------------------------------------------------------------- streams ---
// Credit is the room a stream's sender has: it may send a window ahead of
// what the other end read.
class Credit {
    constructor() {
        this.sent = 0;
        this.read = 0;
        _Credit_wake.set(this, null);
        this.failed = false;
    }
    update(read) {
        var _a;
        if (read > this.read && read <= this.sent)
            this.read = read;
        (_a = __classPrivateFieldGet(this, _Credit_wake, "f")) === null || _a === void 0 ? void 0 : _a.call(this);
    }
    fail() {
        var _a;
        this.failed = true;
        (_a = __classPrivateFieldGet(this, _Credit_wake, "f")) === null || _a === void 0 ? void 0 : _a.call(this);
    }
    async room() {
        while (!this.failed && this.sent - this.read >= WINDOW)
            await new Promise(resolve => { __classPrivateFieldSet(this, _Credit_wake, resolve, "f"); });
        __classPrivateFieldSet(this, _Credit_wake, null, "f");
        if (this.failed)
            throw fail("cancelled", "The stream ended.");
        return WINDOW - (this.sent - this.read);
    }
}
_Credit_wake = new WeakMap();
// Incoming is bytes the other end streams, read in order, with what was
// read told back as it is read.
class Incoming {
    constructor(tell) {
        _Incoming_chunks.set(this, []);
        _Incoming_ended.set(this, null);
        _Incoming_wake.set(this, null);
        _Incoming_read.set(this, 0);
        _Incoming_told.set(this, 0);
        this.tell = tell;
    }
    put(b) {
        var _a;
        __classPrivateFieldGet(this, _Incoming_chunks, "f").push(b);
        (_a = __classPrivateFieldGet(this, _Incoming_wake, "f")) === null || _a === void 0 ? void 0 : _a.call(this);
    }
    get over() {
        return __classPrivateFieldGet(this, _Incoming_ended, "f") !== null;
    }
    end(e) {
        var _a;
        var _b;
        (_b = __classPrivateFieldGet(this, _Incoming_ended, "f")) !== null && _b !== void 0 ? _b : __classPrivateFieldSet(this, _Incoming_ended, e !== null && e !== void 0 ? e : true, "f");
        (_a = __classPrivateFieldGet(this, _Incoming_wake, "f")) === null || _a === void 0 ? void 0 : _a.call(this);
    }
    [(_Incoming_chunks = new WeakMap(), _Incoming_ended = new WeakMap(), _Incoming_wake = new WeakMap(), _Incoming_read = new WeakMap(), _Incoming_told = new WeakMap(), Symbol.asyncIterator)]() {
        return __asyncGenerator(this, arguments, function* _a() {
            for (;;) {
                const b = __classPrivateFieldGet(this, _Incoming_chunks, "f").shift();
                if (b) {
                    __classPrivateFieldSet(this, _Incoming_read, __classPrivateFieldGet(this, _Incoming_read, "f") + b.length, "f");
                    if (__classPrivateFieldGet(this, _Incoming_read, "f") - __classPrivateFieldGet(this, _Incoming_told, "f") >= WINDOW / 4 || !__classPrivateFieldGet(this, _Incoming_chunks, "f").length) {
                        __classPrivateFieldSet(this, _Incoming_told, __classPrivateFieldGet(this, _Incoming_read, "f"), "f");
                        this.tell(__classPrivateFieldGet(this, _Incoming_read, "f"));
                    }
                    yield yield __await(b);
                    continue;
                }
                if (__classPrivateFieldGet(this, _Incoming_ended, "f") === true)
                    return yield __await(void 0);
                if (__classPrivateFieldGet(this, _Incoming_ended, "f"))
                    throw __classPrivateFieldGet(this, _Incoming_ended, "f");
                yield __await(new Promise(resolve => { __classPrivateFieldSet(this, _Incoming_wake, resolve, "f"); }));
                __classPrivateFieldSet(this, _Incoming_wake, null, "f");
            }
        });
    }
}
// send streams piece within the room credit gives.
async function send(id, stream, credit, piece) {
    for (let at = 0; at < piece.length;) {
        const k = Math.min(piece.length - at, CHUNK, await credit.room());
        current === null || current === void 0 ? void 0 : current.send({ op: "data", id, stream }, piece.subarray(at, at + k));
        credit.sent += k;
        at += k;
    }
}
// pump streams all of source, then its end, for as long as its call lasts.
async function pump(id, stream, credit, source) {
    var _a, e_1, _b, _c;
    try {
        try {
            for (var _d = true, source_1 = __asyncValues(source), source_1_1; source_1_1 = await source_1.next(), _a = source_1_1.done, !_a; _d = true) {
                _c = source_1_1.value;
                _d = false;
                const piece = _c;
                await send(id, stream, credit, piece);
            }
        }
        catch (e_1_1) { e_1 = { error: e_1_1 }; }
        finally {
            try {
                if (!_d && !_a && (_b = source_1.return)) await _b.call(source_1);
            }
            finally { if (e_1) throw e_1.error; }
        }
        if (!credit.failed)
            current === null || current === void 0 ? void 0 : current.send({ op: "end", id, stream });
    }
    catch (e) {
        if (!credit.failed)
            current === null || current === void 0 ? void 0 : current.send({ op: "end", id, stream, text: "the stream failed" });
        throw e;
    }
}
// ------------------------------------------------------------- sealing ---
// Each call has keys of its own. Both pages make a P-256 key for it, the caller
// makes an ML-KEM-768 one too, and the page that takes the call answers that.
// HKDF makes four AES-256-GCM keys of the two secrets they then share, one for
// each thing sent, bound to the operation and both halves. A page with a plain address has no
// browser cryptography: a call to or from it isn't sealed.
const subtle = typeof crypto === "undefined" ? undefined : crypto.subtle;
const CURVE = { name: "ECDH", namedCurve: "P-256" };
function join(a, b) {
    const out = new Uint8Array(a.length + b.length);
    out.set(a);
    out.set(b, a.length);
    return out;
}
/** What seals one direction: each message has the next number, and says whether it is the last. */
class Seal {
    constructor(key) {
        _Seal_instances.add(this);
        _Seal_key.set(this, void 0);
        _Seal_n.set(this, 0);
        __classPrivateFieldSet(this, _Seal_key, key, "f");
    }
    async seal(plain, last = true) {
        return new Uint8Array(await subtle.encrypt(__classPrivateFieldGet(this, _Seal_instances, "m", _Seal_algorithm).call(this, last), __classPrivateFieldGet(this, _Seal_key, "f"), plain));
    }
    async open(sealed, last = true) {
        try {
            return new Uint8Array(await subtle.decrypt(__classPrivateFieldGet(this, _Seal_instances, "m", _Seal_algorithm).call(this, last), __classPrivateFieldGet(this, _Seal_key, "f"), sealed));
        }
        catch (_a) {
            throw fail("failed", "What came could not be opened.");
        }
    }
    // A stream is records: a byte that is 1 for the last, the length in three
    // more, and what is sealed. One that ends without its last was cut short.
    async record(plain, last) {
        const sealed = await this.seal(plain, last);
        const size = new Uint8Array(4);
        new DataView(size.buffer).setUint32(0, sealed.length);
        size[0] = last ? 1 : 0;
        return join(size, sealed);
    }
    records(source_2) {
        return __asyncGenerator(this, arguments, function* records_1(source, ends = true) {
            var _a, e_2, _b, _c;
            const most = CHUNK - SEAL - 4;
            try {
                for (var _d = true, source_3 = __asyncValues(source), source_3_1; source_3_1 = yield __await(source_3.next()), _a = source_3_1.done, !_a; _d = true) {
                    _c = source_3_1.value;
                    _d = false;
                    const piece = _c;
                    for (let at = 0; at < piece.length; at += most)
                        yield yield __await(yield __await(this.record(piece.subarray(at, at + most), false)));
                }
            }
            catch (e_2_1) { e_2 = { error: e_2_1 }; }
            finally {
                try {
                    if (!_d && !_a && (_b = source_3.return)) yield __await(_b.call(source_3));
                }
                finally { if (e_2) throw e_2.error; }
            }
            if (ends)
                yield yield __await(yield __await(this.record(new Uint8Array(), true)));
        });
    }
    opened(source) {
        return __asyncGenerator(this, arguments, function* opened_1() {
            var _a, e_3, _b, _c;
            let held = new Uint8Array(), over = false;
            try {
                for (var _d = true, source_2 = __asyncValues(source), source_2_1; source_2_1 = yield __await(source_2.next()), _a = source_2_1.done, !_a; _d = true) {
                    _c = source_2_1.value;
                    _d = false;
                    const b = _c;
                    held = join(held, b);
                    while (held.length >= 4) {
                        const last = held[0] === 1, size = new DataView(held.buffer, held.byteOffset).getUint32(0) & 0xffffff;
                        if (over || size > CHUNK)
                            throw fail("failed", "The stream could not be opened.");
                        if (held.length < 4 + size)
                            break;
                        const plain = yield __await(this.open(held.subarray(4, 4 + size), last));
                        held = held.slice(4 + size);
                        over = last;
                        if (plain.length)
                            yield yield __await(plain);
                    }
                }
            }
            catch (e_3_1) { e_3 = { error: e_3_1 }; }
            finally {
                try {
                    if (!_d && !_a && (_b = source_2.return)) yield __await(_b.call(source_2));
                }
                finally { if (e_3) throw e_3.error; }
            }
            if (!over || held.length)
                throw fail("failed", "The stream was cut short.");
        });
    }
}
_Seal_key = new WeakMap(), _Seal_n = new WeakMap(), _Seal_instances = new WeakSet(), _Seal_algorithm = function _Seal_algorithm(last) {
    var _a, _b;
    const iv = new Uint8Array(12);
    new DataView(iv.buffer).setUint32(7, (__classPrivateFieldSet(this, _Seal_n, (_b = __classPrivateFieldGet(this, _Seal_n, "f"), _a = _b++, _b), "f"), _a));
    iv[11] = last ? 1 : 0;
    return { name: "AES-GCM", iv };
};
const POINT = 65; // the length of a P-256 key
/** A half of a call: a P-256 key, and beside it the caller's ML-KEM key or what answers it. */
async function half(kem) {
    const { privateKey, publicKey } = await subtle.generateKey(CURVE, false, ["deriveBits"]);
    return { own: privateKey, key: base64url(join(new Uint8Array(await subtle.exportKey("raw", publicKey)), kem)) };
}
/** What seals a call: kem is the secret of ML-KEM. */
async function seals(own, theirs, kem, name, caller, holder) {
    const point = await subtle.importKey("raw", theirs.slice(0, POINT), CURVE, false, []);
    const shared = new Uint8Array(await subtle.deriveBits({ name: "ECDH", public: point }, own, 256));
    const root = await subtle.importKey("raw", join(shared, kem), "HKDF", false, ["deriveKey"]);
    const salt = await subtle.digest("SHA-256", encoder.encode([PROTOCOL, name, caller, holder].join("\n")));
    const way = async (what) => new Seal(await subtle.deriveKey({ name: "HKDF", hash: "SHA-256", salt, info: encoder.encode(what) }, root, { name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]));
    const [request, answer, input, output] = await Promise.all([way("request"), way("answer"), way("in"), way("out")]);
    return { request, answer, in: input, out: output };
}
const base64url = (b) => btoa(String.fromCharCode(...b)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const fromBase64url = (t) => Uint8Array.from(atob(t.replace(/-/g, "+").replace(/_/g, "/")), c => c.charCodeAt(0));
const APP = typeof location === "undefined" ? "" : (_b = (_a = /^\/apps\/([a-z0-9-]+)\//.exec(location.pathname)) === null || _a === void 0 ? void 0 : _a[1]) !== null && _b !== void 0 ? _b : "";
let token = typeof location === "undefined" ? "" : (_c = new URLSearchParams(location.hash.slice(1)).get("token")) !== null && _c !== void 0 ? _c : "";
let WS;
let current = null;
let tools = null;
let declared = waiting();
const handlers = new Map();
const calls = new Map();
const runs = new Map();
const memo = new Map();
const followers = new Set();
let following = false;
let state; // the document as last heard, which a later follower gets first
let asking = []; // who waits for the answer to the next serve message
let serving = []; // and to each one sent, in their order
let servePending = false;
let seq = 0;
function waiting() {
    let resolve = () => { }, reject = () => { };
    const promise = new Promise((y, n) => { resolve = y; reject = n; });
    promise.catch(() => { });
    return { promise, resolve, reject };
}
/** Uses token, the page's token from its address, or ws in place of the
 * page's WebSocket. A page whose address carried its token needn't call it. */
export function use(t, o = {}) {
    if (typeof t !== "string" || !t || /\s/.test(t))
        throw fail("invalid", "a token is required");
    token = t;
    WS = o.WebSocket;
    if (current)
        end();
}
// link is the page's connection, a new one if it has none: for what the page
// asks for. What a call already made or taken sends goes to current alone.
function link() {
    if (current && !current.ended)
        return current;
    if (!token)
        throw fail("unavailable", "This page has no token: open it again from its home.");
    current = new Link(token, WS !== null && WS !== void 0 ? WS : WebSocket, heard, started, stopped);
    return current;
}
/** Ends the page's connection: open calls fail, and it serves and follows
 * nothing. */
export function end() {
    handlers.clear();
    followers.clear();
    following = false;
    state = undefined;
    memo.clear();
    current === null || current === void 0 ? void 0 : current.end(fail("cancelled", "The page ended its connection."));
    current = null;
}
/** Ends a call this page made, for why: it streams nothing more, and what it reads ends. */
function giveUp(id, why) {
    var _a, _b;
    const p = calls.get(id);
    if (!p)
        return;
    calls.delete(id);
    (_a = p.credit) === null || _a === void 0 ? void 0 : _a.fail();
    (_b = p.output) === null || _b === void 0 ? void 0 : _b.end(why);
    p.reject(why);
}
/** Gives up a call the host may have under way. */
function cancel(id, why) {
    var _a;
    const made = (_a = calls.get(id)) === null || _a === void 0 ? void 0 : _a.known;
    giveUp(id, why);
    try {
        if (made)
            current === null || current === void 0 ? void 0 : current.send({ op: "cancel", id });
    }
    catch (_b) {
        // Gone with the connection.
    }
}
/** Ends a call this page carries out: its handler hears it on the signal, and on the streams it reads and writes. */
function drop(id, why) {
    var _a, _b;
    const r = runs.get(id);
    if (!r)
        return;
    runs.delete(id);
    r.abort.abort();
    (_a = r.input) === null || _a === void 0 ? void 0 : _a.end(why);
    (_b = r.credit) === null || _b === void 0 ? void 0 : _b.fail();
}
function stopped(e) {
    for (const id of calls.keys())
        giveUp(id, e);
    for (const id of [...runs.keys()])
        drop(id, e);
    for (const f of unserved())
        f([]);
    tools = null;
    declared.reject(e);
    declared = waiting();
}
// started: a connection is open. A new session knows nothing of the old one:
// the page says again what it serves and follows, first, as it may serve what
// it calls. Calls whose request no page can have are made again, the others
// are lost.
function started(fresh) {
    if (!fresh)
        return;
    asking = unserved();
    if (handlers.size)
        sayServed();
    if (following)
        current === null || current === void 0 ? void 0 : current.send({ op: "follow" });
    const lost = fail("lost", "The connection was lost: whether the call was carried out is unknown.");
    for (const [id, p] of calls)
        if (p.again && !p.again())
            giveUp(id, lost);
    for (const id of [...runs.keys()])
        drop(id, lost);
}
function heard(h, body) {
    var _a, _b;
    var _c, _d, _e;
    switch (h.op) {
        case "declared": {
            const next = new Map();
            try {
                const list = JSON.parse(decoder.decode(body));
                if (Array.isArray(list))
                    for (const t of list)
                        next.set(t.name, know(t));
            }
            catch (_f) {
                // A list the page can't read is no list.
            }
            tools = next;
            declared.resolve();
            break;
        }
        case "serving":
            for (const f of (_c = serving.shift()) !== null && _c !== void 0 ? _c : [])
                f((_d = h.names) !== null && _d !== void 0 ? _d : []);
            break;
        case "state":
            try {
                const e = JSON.parse(decoder.decode(body));
                if (e.subject === "document")
                    state = e;
                for (const f of followers) {
                    try {
                        f(e);
                    }
                    catch (err) {
                        setTimeout(() => { throw err; }, 0);
                    }
                }
            }
            catch (_g) {
                // Not an event.
            }
            break;
        case "result":
        case "failed":
            settle(h, body);
            break;
        case "offer":
            if (h.id && h.name && handlers.has(h.name) && runs.size < MAX_RUNS) {
                const r = { name: h.name, abort: new AbortController() };
                runs.set(h.id, r);
                if (h.key && subtle)
                    take(h.id, r, h.key).catch(() => { var _a, _b; if (runs.get((_a = h.id) !== null && _a !== void 0 ? _a : "") === r)
                        runs.delete((_b = h.id) !== null && _b !== void 0 ? _b : ""); });
                else
                    current === null || current === void 0 ? void 0 : current.send({ op: "take", id: h.id });
            }
            break;
        case "taken":
            void ((_b = (_a = calls.get((_e = h.id) !== null && _e !== void 0 ? _e : "")) === null || _a === void 0 ? void 0 : _a.taken) === null || _b === void 0 ? void 0 : _b.call(_a, h.key));
            break;
        case "run":
            void run(h, body);
            break;
        case "cancel":
            if (h.id)
                drop(h.id, fail("cancelled", "The call was cancelled."));
            break;
        case "data":
        case "end":
        case "read":
            stream(h, body);
            break;
    }
}
function stream(h, body) {
    var _a;
    var _b, _c;
    const id = (_b = h.id) !== null && _b !== void 0 ? _b : "";
    const p = calls.get(id), r = runs.get(id);
    if (h.op === "read") {
        (_a = (p && h.stream === "in" ? p.credit : r && h.stream === "out" ? r.credit : undefined)) === null || _a === void 0 ? void 0 : _a.update((_c = h.bytes) !== null && _c !== void 0 ? _c : 0);
        return;
    }
    const into = p && h.stream === "out" ? p.output : r && h.stream === "in" ? r.input : undefined;
    if (!into)
        return;
    if (h.op === "data")
        into.put(body);
    else
        into.end(h.text ? fail("failed", h.text) : undefined);
}
function settle(h, body) {
    var _a, _b;
    var _c, _d, _e;
    const id = (_c = h.id) !== null && _c !== void 0 ? _c : "";
    if (h.op === "failed")
        return giveUp(id, fail((_d = h.code) !== null && _d !== void 0 ? _d : "failed", (_e = h.text) !== null && _e !== void 0 ? _e : "The call failed."));
    const p = calls.get(id);
    if (!(p === null || p === void 0 ? void 0 : p.known))
        return;
    const { output } = p.known;
    calls.delete(id);
    (_a = p.credit) === null || _a === void 0 ? void 0 : _a.fail();
    (_b = p.output) === null || _b === void 0 ? void 0 : _b.end();
    const outcome = async () => {
        var _a;
        var _b;
        await ((_a = p.done) === null || _a === void 0 ? void 0 : _a.catch(() => { })); // the output comes first
        const text = decoder.decode(p.seals ? await p.seals.answer.open(body) : body);
        let answer;
        try {
            answer = JSON.parse(text);
        }
        catch (_c) {
            throw fail("failed", "The answer isn't JSON.");
        }
        if (!isObject(answer))
            throw fail("failed", "The answer isn't a JSON-RPC response.");
        if (isObject(answer.error))
            throw fail("failed", String((_b = answer.error.message) !== null && _b !== void 0 ? _b : "The call failed."));
        const result = answer.result;
        if (!isObject(result))
            throw fail("failed", "The answer has no result.");
        if (result.isError === true) {
            const first = Array.isArray(result.content) ? result.content[0] : undefined;
            throw fail("failed", isObject(first) && typeof first.text === "string" ? first.text : "The operation failed.");
        }
        const why = check(output, result.structuredContent);
        if (why)
            throw fail("invalid", `The result doesn't match its schema: ${why}`);
        await p.done; // last: why a call failed says more than the output it cut short
        return result.structuredContent;
    };
    outcome().then(p.resolve, p.reject);
}
async function known(name) {
    link();
    await declared.promise;
    const full = name.includes(".") ? name : `${APP}.${name}`;
    const k = tools === null || tools === void 0 ? void 0 : tools.get(full);
    if (!k)
        throw fail("invalid", `${full} isn't declared in the app's app.json.`);
    return k;
}
const randomKey = () => Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, "0")).join("");
/** The operations the page may call, as their MCP tools. */
export async function list() {
    var _a;
    link();
    await declared.promise;
    return [...((_a = tools === null || tools === void 0 ? void 0 : tools.values()) !== null && _a !== void 0 ? _a : [])].map(k => k.tool);
}
/** Calls an operation, <app>.<operation> or the app's own by its name, and
 * is its structured result. An operation that changes something gets an
 * idempotency key when args has none, a new one for each call. To call again
 * without doing it twice, give the same one in args: the page that answered
 * gives its first result again, not the output, for as long as it is open. */
export async function call(name, args = {}, o = {}) {
    var _a, _b;
    const n = ++seq, id = "p" + n.toString(36), p = waiting();
    const deadline = o.timeout === undefined ? undefined : Math.max(1, Math.min(3600000, Math.round(o.timeout)));
    const make = async () => {
        const k = await known(name);
        if (!isObject(args))
            throw fail("invalid", "The arguments are an object.");
        if (k.keyed && !has(args, KEY))
            args = Object.assign(Object.assign({}, args), { [KEY]: randomKey() });
        const text = JSON.stringify(args);
        const why = check(k.input, JSON.parse(text));
        if (why)
            throw fail("invalid", why);
        if ([...calls.values()].filter(c => c.known).length >= MAX_CALLS)
            throw fail("busy", "Too many calls are open.");
        const body = encoder.encode(`{"jsonrpc":"2.0","id":${n},"method":"tools/call","params":{"name":${JSON.stringify(k.tool.name)},` +
            `"arguments":${text},"_meta":{"io.modelcontextprotocol/protocolVersion":"${VERSION}","io.modelcontextprotocol/clientCapabilities":{}}}}`);
        if (body.length > MAX_BODY)
            throw fail("invalid", "The arguments are too large.");
        const streams = [];
        if (o.input)
            streams.push("in");
        if (o.output)
            streams.push("out");
        let kem, mine;
        if (subtle) {
            kem = await pair();
            mine = await half(kem.key);
        }
        if (!calls.has(id))
            return; // over by now
        p.known = k;
        if (o.input)
            p.credit = new Credit();
        if (o.output)
            p.output = new Incoming(read => { if (calls.has(id))
                current === null || current === void 0 ? void 0 : current.send({ op: "read", id, stream: "out", bytes: read }); });
        // The streams begin once it is known what seals them, if anything does.
        const begin = () => {
            const { output, seals: by } = p, write = o.output;
            if (output && write) {
                p.done = (async () => { var _a, e_4, _b, _c; try {
                    for (var _d = true, _e = __asyncValues(by ? by.out.opened(output) : output), _f; _f = await _e.next(), _a = _f.done, !_a; _d = true) {
                        _c = _f.value;
                        _d = false;
                        const chunk = _c;
                        await write(chunk);
                    }
                }
                catch (e_4_1) { e_4 = { error: e_4_1 }; }
                finally {
                    try {
                        if (!_d && !_a && (_b = _e.return)) await _b.call(_e);
                    }
                    finally { if (e_4) throw e_4.error; }
                } })();
                p.done.catch((e) => { if (!output.over)
                    cancel(id, e); }); // nobody reads the rest
            }
            if (o.input && p.credit) {
                const input = o.input instanceof Uint8Array ? [o.input] : o.input;
                pump(id, "in", p.credit, by ? by.in.records(input) : input).catch((e) => giveUp(id, e));
            }
        };
        if (mine && kem) {
            const { own, key: ours } = mine, { open } = kem;
            p.taken = async (key) => {
                delete p.taken; // one page takes a call, once
                try {
                    if (key) {
                        const theirs = fromBase64url(key);
                        p.seals = await seals(own, theirs, await open(theirs.slice(POINT)), k.tool.name, ours, key);
                    }
                    const request = p.seals ? await p.seals.request.seal(body) : body;
                    if (!calls.has(id))
                        return;
                    current === null || current === void 0 ? void 0 : current.send({ op: "request", id }, request);
                    begin();
                }
                catch (e) {
                    cancel(id, e);
                }
            };
        }
        const send = () => link().send(Object.assign(Object.assign(Object.assign({ op: "call", id, name: k.tool.name, version: VERSION }, (deadline ? { deadline } : {})), (streams.length ? { streams } : {})), (mine ? { key: mine.key } : {})), mine ? undefined : body);
        let sent = send();
        p.again = () => {
            // A sealed call's request goes once a page took it, another's with the call, and its input right after.
            if (mine ? !p.taken : sent.went || o.input)
                return false;
            sent = send();
            return true;
        };
        if (!mine)
            begin();
    };
    // Its time runs, and its caller may give it up, from now on, connected or not.
    calls.set(id, p);
    const over = new AbortController(); // the caller's signal may outlive many calls
    const stop = () => cancel(id, fail("cancelled", "The call was cancelled."));
    (_a = o.signal) === null || _a === void 0 ? void 0 : _a.addEventListener("abort", stop, { signal: over.signal });
    if ((_b = o.signal) === null || _b === void 0 ? void 0 : _b.aborted)
        stop();
    const timer = deadline && setTimeout(() => cancel(id, fail("timeout", "No answer came in time.")), deadline);
    make().catch((e) => giveUp(id, e));
    return p.promise.finally(() => {
        clearTimeout(timer);
        over.abort();
    });
}
// unserved is everyone who waits for a serve message's answer, taken out.
function unserved() {
    const all = [...serving.flat(), ...asking];
    serving = [];
    asking = [];
    return all;
}
function sayServed() {
    const asked = asking;
    asking = [];
    let sent;
    try {
        sent = current === null || current === void 0 ? void 0 : current.send({ op: "serve", names: [...handlers.keys()] });
    }
    catch (_a) {
        // Said again with the next session.
    }
    if (sent)
        serving.push(asked);
    else
        for (const f of asked)
            f([]);
}
// sendServe says it once for all that changes at the same time.
function sendServe() {
    if (servePending)
        return;
    servePending = true;
    void Promise.resolve().then(() => {
        servePending = false;
        sayServed();
    });
}
/** Serves an operation of this app, by its name, with handler: resolves
 * with what stops it once calls to it reach this page. */
export async function serve(name, handler) {
    const op = name.startsWith(APP + ".") ? name.slice(APP.length + 1) : name;
    const k = await known(op);
    if (typeof handler !== "function")
        throw fail("invalid", "A handler is a function.");
    handlers.set(op, handler);
    const names = await new Promise(resolve => {
        asking.push(resolve);
        sendServe();
    });
    const stop = () => {
        if (handlers.get(op) !== handler)
            return;
        handlers.delete(op);
        sendServe();
    };
    if (!names.includes(op)) {
        stop();
        throw fail("invalid", `${k.tool.name} can't be served now.`);
    }
    return stop;
}
/** Calls f with each change to the app's state, the state as it is first:
 * what stops it. */
export function follow(f) {
    if (!following) {
        link().send({ op: "follow" });
        following = true;
    }
    else if (state) {
        const e = state;
        void Promise.resolve().then(() => { if (followers.has(f) && state === e)
            f(e); });
    }
    followers.add(f);
    return () => { followers.delete(f); };
}
// take takes a call its page seals, with this page's half of what seals it.
async function take(id, r, theirs) {
    const caller = fromBase64url(theirs);
    if (caller.length !== POINT + PUBLIC)
        return;
    const { secret, ciphertext } = await encapsulate(caller.slice(POINT));
    const mine = await half(ciphertext);
    r.seals = await seals(mine.own, caller, secret, `${APP}.${r.name}`, theirs, mine.key);
    if (runs.get(id) === r)
        current === null || current === void 0 ? void 0 : current.send({ op: "take", id, key: mine.key });
}
// run carries out a call this page took: the request's own id goes back in
// its answer as it came.
async function run(h, body) {
    var _a, _b;
    var _c, _d, _e, _f, _g, _h;
    const id = (_c = h.id) !== null && _c !== void 0 ? _c : "";
    const r = runs.get(id);
    if (!r)
        return;
    const by = r.seals;
    // Before anything is waited for: what is streamed comes right after.
    if ((_a = h.streams) === null || _a === void 0 ? void 0 : _a.includes("in"))
        r.input = new Incoming(read => { if (runs.get(id) === r)
            current === null || current === void 0 ? void 0 : current.send({ op: "read", id, stream: "in", bytes: read }); });
    let text = "", unopened = "";
    try {
        text = decoder.decode(by ? await by.request.open(body) : body);
    }
    catch (e) {
        unopened = e.message;
    }
    if (runs.get(id) !== r)
        return; // cancelled meanwhile
    const rawID = (_d = rawMember(text, "id")) !== null && _d !== void 0 ? _d : "null";
    const answer = async (result) => {
        if (runs.get(id) !== r)
            return;
        let reply = encoder.encode(`{"jsonrpc":"2.0","id":${rawID},"result":${JSON.stringify(result)}}`);
        if (reply.length > MAX_BODY)
            reply = encoder.encode(`{"jsonrpc":"2.0","id":${rawID},"result":${JSON.stringify(failed("The result is too large."))}}`);
        const sent = by ? await by.answer.seal(reply) : reply;
        if (runs.get(id) !== r)
            return; // cancelled meanwhile, or lost with its session: the next one's ids are the same
        runs.delete(id);
        current === null || current === void 0 ? void 0 : current.send({ op: "result", id }, sent);
    };
    if (unopened)
        return answer(failed(unopened));
    let request;
    try {
        request = JSON.parse(text);
    }
    catch (_j) {
        request = null;
    }
    const params = isObject(request) ? request.params : undefined;
    if (!isObject(request) || request.method !== "tools/call" || !isObject(params) || params.name !== h.name) {
        return answer(failed("The request names another operation, or none."));
    }
    const k = tools === null || tools === void 0 ? void 0 : tools.get((_e = h.name) !== null && _e !== void 0 ? _e : "");
    const handler = handlers.get(r.name);
    if (!k || !handler)
        return answer(failed("The page no longer serves this operation."));
    const args = (_f = params.arguments) !== null && _f !== void 0 ? _f : {};
    const why = isObject(args) ? check(k.input, args) : "The arguments are an object.";
    if (why)
        return answer(failed(`Invalid arguments: ${why}`));
    const a = args;
    const key = k.changes && typeof a[KEY] === "string" ? JSON.stringify([r.name, (_g = h.from) !== null && _g !== void 0 ? _g : "", a[KEY]]) : "";
    const asked = key && JSON.stringify(sorted(a));
    const before = memo.get(key);
    if (before && before.asked !== asked)
        return answer(failed(`The ${KEY} was used for a call with other arguments.`));
    const timer = h.deadline ? setTimeout(() => r.abort.abort(), h.deadline) : undefined;
    const ctx = Object.assign({ from: (_h = h.from) !== null && _h !== void 0 ? _h : "", signal: r.abort.signal }, (r.input ? { input: by ? by.in.opened(r.input) : r.input } : {}));
    let written = Promise.resolve();
    if ((_b = h.streams) === null || _b === void 0 ? void 0 : _b.includes("out")) {
        const credit = new Credit();
        r.credit = credit;
        // In the order the handler writes, whether or not it waits.
        ctx.write = chunk => {
            written = written.then(async () => {
                var _a, e_5, _b, _c;
                try {
                    for (var _d = true, _e = __asyncValues(by ? by.out.records([chunk], false) : [chunk]), _f; _f = await _e.next(), _a = _f.done, !_a; _d = true) {
                        _c = _f.value;
                        _d = false;
                        const piece = _c;
                        await send(id, "out", credit, piece);
                    }
                }
                catch (e_5_1) { e_5 = { error: e_5_1 }; }
                finally {
                    try {
                        if (!_d && !_a && (_b = _e.return)) await _b.call(_e);
                    }
                    finally { if (e_5) throw e_5.error; }
                }
            });
            written.catch(() => { }); // the call fails with it, below
            return written;
        };
    }
    let result;
    try {
        let pending = before === null || before === void 0 ? void 0 : before.result;
        if (!pending) {
            pending = Promise.resolve().then(() => handler(a, ctx));
            if (key)
                remember(key, asked, pending);
        }
        const out = JSON.stringify(await pending);
        await written;
        const value = out === undefined ? undefined : JSON.parse(out);
        const bad = check(k.output, value);
        result = bad ? failed(`The result doesn't match its schema: ${bad}`) : { resultType: "complete", content: [], structuredContent: value };
    }
    catch (e) {
        result = failed(e instanceof Error ? e.message : String(e));
    }
    clearTimeout(timer);
    await written.catch(() => { });
    if (r.credit && runs.get(id) === r) {
        try {
            if (by)
                await send(id, "out", r.credit, await by.out.record(new Uint8Array(), true));
            current === null || current === void 0 ? void 0 : current.send({ op: "end", id, stream: "out" });
        }
        catch (_k) {
            // Gone with the connection.
        }
    }
    await answer(result);
}
/** A value whose objects have their names in order, to compare two by their text. */
function sorted(v) {
    if (Array.isArray(v))
        return v.map(sorted);
    return isObject(v) ? Object.fromEntries(Object.keys(v).sort().map(k => [k, sorted(v[k])])) : v;
}
function remember(key, asked, result) {
    memo.set(key, { asked, result });
    result.catch(() => memo.delete(key));
    while (memo.size > MEMO)
        memo.delete(memo.keys().next().value);
}
const failed = (text) => ({ resultType: "complete", isError: true, content: [{ type: "text", text }] });
