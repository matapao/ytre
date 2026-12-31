// An app's operations, from its pages (internal/operations). A page serves
// the operations its app declares in app.json, calls them, lists them and
// follows the app's state. Every operation is an MCP tool, and a call is one
// stateless MCP tools/call request, carried as its bytes to the page that
// holds the operation and back. Arguments are checked against the
// operation's input schema before a handler runs, and a result against its
// output schema before it is returned, with the rules ytre checks schemas by.
// Between two pages a request, its answer and its streams are sealed: ytre
// carries them and can't read them in passing.

import { encapsulate, PUBLIC, pair, type Pair } from "./mlkem.js";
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
  readonly code: string;
  constructor(code: string, message: string) {
    super(message);
    this.name = "OperationError";
    this.code = code;
  }
}
const fail = (code: string, message: string) => new OperationError(code, message);

// ------------------------------------------------------------- schemas ---
// The subset of JSON Schema 2020-12 operations use, read as
// internal/operations/schema.go reads it. Strings are measured in code
// points, numbers compared as doubles, and patterns use the u flag.

/** A compiled schema of the subset. */
export interface Schema {
  types?: string[];
  properties?: Map<string, Schema>;
  required?: string[];
  closed?: boolean;
  additional?: Schema;
  items?: Schema;
  enum?: unknown[];
  hasConst?: boolean;
  constant?: unknown;
  minimum?: number;
  maximum?: number;
  minLength: number;
  maxLength: number; // -1 for none
  pattern?: RegExp;
}

const TYPES = ["object", "array", "string", "number", "integer", "boolean", "null"];
const MAX_DEPTH = 32, MAX_NODES = 1024, MAX_ENUM = 256, MAX_PATTERN = 256, MAX_LENGTH = 2 ** 31;

const isObject = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
const has = (o: object, k: string): boolean => Object.prototype.hasOwnProperty.call(o, k);
const points = (s: string): number => Array.from(s).length;

/** Checks schema against the subset and compiles it. */
export function compile(schema: unknown): Schema {
  return compileAt(schema, "", 0, { n: 0 });
}

function compileAt(v: unknown, at: string, depth: number, nodes: { n: number }): Schema {
  if (++nodes.n > MAX_NODES || depth > MAX_DEPTH) throw fail("invalid", `${at}: too deep or too large`);
  if (!isObject(v)) throw fail("invalid", `${at}: a schema is an object`);
  const s: Schema = { minLength: 0, maxLength: -1 };
  const bad = (word: string, why: string) => fail("invalid", `${at}/${word}: ${why}`);
  for (const word of Object.keys(v).sort()) {
    const val = v[word];
    switch (word) {
      case "type": {
        const list = typeof val === "string" ? [val] : Array.isArray(val) ? val : null;
        if (!list || !list.length) throw bad(word, "a type name or a list of them");
        if (list.some((t, i) => typeof t !== "string" || list.indexOf(t) !== i)) throw bad(word, "a list of distinct type names");
        for (const t of list as string[]) if (!TYPES.includes(t)) throw bad(word, `unknown type ${JSON.stringify(t)}`);
        s.types = list as string[];
        break;
      }
      case "properties":
        if (!isObject(val)) throw bad(word, "an object of schemas");
        s.properties = new Map();
        for (const name of Object.keys(val)) s.properties.set(name, compileAt(val[name], `${at}/properties/${name}`, depth + 1, nodes));
        break;
      case "required":
        if (!Array.isArray(val) || val.some((x, i) => typeof x !== "string" || val.indexOf(x) !== i)) throw bad(word, "a list of distinct names");
        s.required = val as string[];
        break;
      case "additionalProperties":
        if (typeof val === "boolean") s.closed = !val;
        else s.additional = compileAt(val, `${at}/additionalProperties`, depth + 1, nodes);
        break;
      case "items":
        s.items = compileAt(val, `${at}/items`, depth + 1, nodes);
        break;
      case "enum":
        if (!Array.isArray(val) || !val.length || val.length > MAX_ENUM) throw bad(word, "a list of 1 to 256 values");
        s.enum = val;
        break;
      case "const":
        s.hasConst = true;
        s.constant = val;
        break;
      case "minimum":
      case "maximum":
        if (typeof val !== "number" || !Number.isFinite(val)) throw bad(word, "a number");
        s[word] = val;
        break;
      case "minLength":
      case "maxLength":
        if (typeof val !== "number" || !Number.isInteger(val) || val < 0 || val > MAX_LENGTH) throw bad(word, "a whole number, 0 or more");
        s[word] = val;
        break;
      case "pattern":
        if (typeof val !== "string" || points(val) > MAX_PATTERN) throw bad(word, "a pattern of at most 256 characters");
        s.pattern = pattern(val, why => bad(word, why));
        break;
      default:
        throw bad(word, "not in the subset of JSON Schema operations use");
    }
  }
  return s;
}

function typeOf(v: unknown): string {
  if (v === null) return "null";
  if (Array.isArray(v)) return "array";
  switch (typeof v) {
    case "object": return "object";
    case "string": return "string";
    case "boolean": return "boolean";
    case "number": return Number.isInteger(v) ? "integer" : "number";
  }
  return "";
}

/** Why value, as JSON.parse reads JSON, doesn't match schema, or null. */
export function check(schema: Schema, value: unknown, at = ""): string | null {
  const where = (why: string) => at ? `${at}: ${why}` : why;
  const t = typeOf(value);
  if (!t) return where("not a JSON value");
  if (typeof value === "number" && !Number.isFinite(value)) return where("a number out of range");
  const s = schema;
  if (s.types && !s.types.includes(t) && (t !== "integer" || !s.types.includes("number"))) return where(`must be ${s.types.join(" or ")}`);
  if (s.hasConst && !equal(value, s.constant)) return where("must be the one value allowed");
  if (s.enum && !s.enum.some(e => equal(value, e))) return where("must be one of the values allowed");
  if (typeof value === "number") {
    if (s.minimum !== undefined && value < s.minimum) return where("too small");
    if (s.maximum !== undefined && value > s.maximum) return where("too large");
  } else if (typeof value === "string") {
    const n = points(value);
    if (n < s.minLength) return where("too short");
    if (s.maxLength >= 0 && n > s.maxLength) return where("too long");
    if (s.pattern && !s.pattern.test(value)) return where("doesn't match its pattern");
  } else if (Array.isArray(value)) {
    if (s.items) {
      for (let i = 0; i < value.length; i++) {
        const why = check(s.items, value[i], `${at}/${i}`);
        if (why) return why;
      }
    }
  } else if (isObject(value)) {
    for (const name of s.required ?? []) if (!has(value, name)) return where(`missing ${name}`);
    for (const name of Object.keys(value).sort()) {
      const p = s.properties?.get(name);
      const why = p ? check(p, value[name], `${at}/${name}`)
        : s.closed ? where(`unexpected ${name}`)
        : s.additional ? check(s.additional, value[name], `${at}/${name}`) : null;
      if (why) return why;
    }
  }
  return null;
}

function equal(a: unknown, b: unknown): boolean {
  if (Array.isArray(a)) return Array.isArray(b) && a.length === b.length && a.every((x, i) => equal(x, b[i]));
  if (isObject(a)) {
    if (!isObject(b)) return false;
    const keys = Object.keys(a);
    return keys.length === Object.keys(b).length && keys.every(k => has(b, k) && equal(a[k], b[k]));
  }
  return a === b;
}

// pattern accepts what ytre's Go reads the same way: no lookarounds, named
// groups, backreferences, property or control escapes, nested classes, []
// or [^], ranges ending in \d, \w, \s or a dash, surrogate \u escapes,
// unmatched } or ], or repeats past 1000.
function pattern(src: string, bad: (why: string) => Error): RegExp {
  const r = [...src];
  let atom = false;
  for (let i = 0; i < r.length; i++) {
    const c = r[i];
    switch (c) {
      case "\\": {
        if (i + 1 === r.length) throw bad("a pattern can't end in \\");
        const n = escape(r, ++i, false);
        if (n < 0) throw bad(`unsupported escape \\${r[i]}`);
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
          if (r[i + 2] !== ":") throw bad("only (?: groups");
          i += 2;
        }
        atom = false;
        break;
      case "[": {
        const end = charClass(r, i);
        if (end < 0) throw bad("unsupported character class");
        i = end;
        atom = true;
        break;
      }
      case "*":
      case "+":
      case "?":
        if (!atom) throw bad("nothing to repeat");
        if (r[i + 1] === "?") i++;
        atom = false;
        break;
      case "{": {
        const end = quantifier(r, i);
        if (!atom || end < 0) throw bad("{ must be a repeat count after something");
        i = end;
        if (r[i + 1] === "?") i++;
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
  } catch {
    throw bad("invalid pattern");
  }
}

const HEX = /^[0-9a-fA-F]+$/;

// escape is how many more code points the escape at r[i] takes, or -1.
function escape(r: string[], i: number, inClass: boolean): number {
  const c = r[i] ?? "";
  if ("dDwWstnrfv".includes(c)) return 0;
  if (c === "b" || c === "B" || c === "S") return inClass ? -1 : 0;
  if (c === "u") {
    const h = r.slice(i + 1, i + 5).join("");
    if (h.length === 4 && HEX.test(h)) {
      const n = parseInt(h, 16);
      if (n < 0xd800 || n > 0xdfff) return 4;
    }
    return -1;
  }
  if (c === "x") {
    const h = r.slice(i + 1, i + 3).join("");
    return h.length === 2 && HEX.test(h) ? 2 : -1;
  }
  if (c === "-") return inClass ? 0 : -1;
  return c && "^$\\.*+?()[]{}|/".includes(c) ? 0 : -1;
}

// charClass is where the class at r[i] ends, or -1.
function charClass(r: string[], i: number): number {
  const items: { short: boolean; dash: boolean }[] = [];
  let j = i + 1;
  if (r[j] === "^") j++;
  for (; j < r.length && r[j] !== "]"; j++) {
    const c = r[j];
    if (c === "[") return -1;
    if (c === "\\") {
      if (j + 1 === r.length) return -1;
      const n = escape(r, j + 1, true);
      if (n < 0) return -1;
      items.push({ short: "dDwWs".includes(r[j + 1] ?? ""), dash: false });
      j += 1 + n;
    } else {
      items.push({ short: false, dash: c === "-" });
    }
  }
  if (j === r.length || !items.length) return -1;
  for (let k = 1; k < items.length - 1; k++) {
    const a = items[k - 1], it = items[k], z = items[k + 1];
    if (it?.dash && (a?.short || z?.short || a?.dash || z?.dash)) return -1;
  }
  return j;
}

// quantifier is where the {n}, {n,} or {n,m} at r[i] ends, or -1.
function quantifier(r: string[], i: number): number {
  const end = r.indexOf("}", i);
  if (end < 0) return -1;
  const [lo = "", hi, extra] = r.slice(i + 1, end).join("").split(",");
  const count = (s: string) => /^(0|[1-9][0-9]*)$/.test(s) && Number(s) <= 1000 ? Number(s) : -1;
  const a = count(lo);
  if (a < 0 || extra !== undefined) return -1;
  if (hi !== undefined && hi !== "" && count(hi) < a) return -1;
  return end;
}

// ---------------------------------------------------------------- tools ---

/** An operation, as app.json declares it: an MCP Tool. */
export interface Tool {
  name: string; // <app>.<operation>
  title?: string;
  description: string;
  inputSchema: Record<string, unknown>;
  outputSchema: Record<string, unknown>;
  annotations?: { readOnlyHint?: boolean; destructiveHint?: boolean; idempotentHint?: boolean; openWorldHint?: boolean };
}

interface Known {
  tool: Tool;
  input: Schema;
  output: Schema;
  changes: boolean;
  keyed: boolean; // its input requires an idempotency key
}

function know(tool: Tool): Known {
  const input = compile(tool.inputSchema);
  const required = Array.isArray(tool.inputSchema.required) ? tool.inputSchema.required : [];
  return {
    tool, input, output: compile(tool.outputSchema), changes: tool.annotations?.readOnlyHint !== true,
    keyed: required.includes(KEY) && input.properties?.get(KEY)?.types?.join() === "string",
  };
}

// ----------------------------------------------------------- messages ---

interface Head {
  n?: number;
  op: string;
  id?: string;
  name?: string;
  names?: string[];
  code?: string;
  text?: string;
  from?: string;
  deadline?: number;
  version?: string;
  streams?: string[];
  stream?: string;
  bytes?: number;
  got?: number;
  session?: string;
  token?: string;
  key?: string;
}

const encoder = new TextEncoder(), decoder = new TextDecoder();

function frame(h: Head, body?: Uint8Array): Uint8Array<ArrayBuffer> {
  const line = encoder.encode(JSON.stringify(h) + "\n");
  const out = new Uint8Array(line.length + (body?.length ?? 0));
  out.set(line);
  if (body) out.set(body, line.length);
  return out;
}

function unframe(b: Uint8Array): [Head, Uint8Array] | null {
  const i = b.indexOf(10);
  if (i < 0 || i > MAX_HEAD || b.length - i - 1 > MAX_BODY + SEAL) return null;
  try {
    const h: unknown = JSON.parse(decoder.decode(b.subarray(0, i)));
    return isObject(h) && typeof h.op === "string" ? [h as unknown as Head, b.slice(i + 1)] : null;
  } catch {
    return null;
  }
}

// rawMember is the text of the last member key of the JSON object text, as
// it is written: a request's id goes back in its answer unchanged.
function rawMember(text: string, key: string): string | undefined {
  const ws = (i: number) => {
    while (i < text.length && " \t\n\r".includes(text[i] ?? "")) i++;
    return i;
  };
  const str = (i: number) => {
    for (i++; i < text.length; i++) {
      if (text[i] === "\\") i++;
      else if (text[i] === '"') return i + 1;
    }
    return -1;
  };
  const value = (i: number) => {
    if (text[i] === '"') return str(i);
    if (text[i] === "{" || text[i] === "[") {
      for (let depth = 0; i < text.length; i++) {
        const c = text[i];
        if (c === '"') {
          i = str(i) - 1;
          if (i < 0) return -1;
        } else if (c === "{" || c === "[") depth++;
        else if ((c === "}" || c === "]") && --depth === 0) return i + 1;
      }
      return -1;
    }
    while (i < text.length && !",}] \t\n\r".includes(text[i] ?? "")) i++;
    return i;
  };
  let i = ws(0), found: string | undefined;
  if (text[i++] !== "{") return undefined;
  for (;;) {
    i = ws(i);
    if (text[i] !== '"') return found;
    const end = str(i);
    if (end < 0) return found;
    const name: unknown = JSON.parse(text.slice(i, end));
    i = ws(end);
    if (text[i] !== ":") return found;
    const start = ws(i + 1), stop = value(start);
    if (stop < 0) return found;
    if (name === key) found = text.slice(start, stop);
    i = ws(stop);
    if (text[i] !== ",") return found;
    i++;
  }
}

// ---------------------------------------------------------------- link ---

/** A WebSocket class: the page's own, or one in its place. */
export type WebSocketClass = new (url: string, protocols?: string | string[]) => WebSocket;

/** A numbered message, kept until the host acknowledges it. */
interface Kept {
  n: number;
  b: Uint8Array<ArrayBuffer>;
  went?: boolean; // out on a connection, whether or not it arrived
}

// Link is the page's connection to its app's operations. It numbers what
// it sends, keeps it until the host acknowledges it and sends it again on
// the next connection; one that comes back within a minute resumes the
// same session.
class Link {
  #token: string;
  #WS: WebSocketClass;
  #ws: WebSocket | PageStream | null = null;
  #session = "";
  #sent = 0;
  #got = 0;
  #acked = 0;
  #out: Kept[] = [];
  #outSize = 0;
  #open = false;
  #ackTimer: ReturnType<typeof setTimeout> | null = null;
  #retry: ReturnType<typeof setTimeout> | null = null;
  #tries = 0;
  ended = false;
  heard: (h: Head, body: Uint8Array) => void;
  started: (fresh: boolean) => void;
  stopped: (e: OperationError) => void;

  constructor(token: string, WS: WebSocketClass, heard: (h: Head, body: Uint8Array) => void,
    started: (fresh: boolean) => void, stopped: (e: OperationError) => void) {
    this.#token = token;
    this.#WS = WS;
    this.heard = heard;
    this.started = started;
    this.stopped = stopped;
    this.#connect();
  }

  send(h: Head, body?: Uint8Array): Kept {
    if (this.ended) throw fail("unavailable", "The connection to the app's operations ended.");
    if (this.#out.length >= MAX_UNACKED || this.#outSize > MAX_UNACKED_SIZE) throw fail("busy", "Too many messages are waiting.");
    const k: Kept = { n: ++this.#sent, b: frame({ ...h, n: this.#sent }, body) };
    this.#out.push(k);
    this.#outSize += k.b.length;
    if (this.#open) this.#put(k);
    return k;
  }

  #put(k: Kept): void {
    k.went = true;
    this.#write(k.b);
  }

  end(e: OperationError): void {
    if (this.ended) return;
    this.ended = true;
    if (this.#retry) clearTimeout(this.#retry);
    if (this.#ackTimer) clearTimeout(this.#ackTimer);
    const ws = this.#ws;
    this.#ws = null;
    ws?.close(1000);
    this.stopped(e);
  }

  #write(b: Uint8Array<ArrayBuffer>): void {
    try {
      this.#ws?.send(b);
    } catch {
      this.#ws?.close(CLOSED);
    }
  }

  // What can't be read, or comes out of its turn, would only come again: the next session starts anew.
  #fault(ws: WebSocket | PageStream): void {
    this.#session = "";
    ws.close(CLOSED);
  }

  #connect(): void {
    this.#open = false;
    let ws: WebSocket | PageStream;
    try {
      if (wrapped) {
        ws = new PageStream(PATH, fail);
      } else {
        const url = new URL(PATH, location.href);
        url.protocol = url.protocol === "https:" ? "wss:" : "ws:";
        ws = new this.#WS(url.href, PROTOCOL);
        ws.binaryType = "arraybuffer";
      }
    } catch {
      return this.#lost(1006, "");
    }
    this.#ws = ws;
    ws.onopen = () => this.#write(frame({ op: "hello", token: this.#token, session: this.#session, got: this.#got }));
    ws.onmessage = (ev: MessageEvent) => {
      if (this.#ws !== ws) return;
      const m = ev.data instanceof ArrayBuffer ? unframe(new Uint8Array(ev.data)) : null;
      if (!m) return this.#fault(ws);
      this.#heard(ws, m[0], m[1]);
    };
    ws.onclose = (ev: CloseEvent) => {
      if (this.#ws !== ws) return;
      this.#ws = null;
      this.#lost(ev.code, ev.reason);
    };
  }

  #heard(ws: WebSocket | PageStream, h: Head, body: Uint8Array): void {
    if (!this.#open) {
      if (h.op !== "welcome" || typeof h.session !== "string" || typeof h.got !== "number") return this.#fault(ws);
      this.#open = true;
      const fresh = h.session !== this.#session;
      if (fresh) {
        this.#session = h.session;
        this.#sent = this.#got = this.#acked = 0;
        this.#out = [];
        this.#outSize = 0;
      } else {
        this.#tries = 0;
        this.#drop(h.got);
        for (const k of this.#out) this.#put(k);
      }
      this.started(fresh);
      return;
    }
    if (h.op === "ack") {
      if (typeof h.got === "number") this.#drop(h.got);
      return;
    }
    if (typeof h.n !== "number" || h.n <= this.#got) return;
    if (h.n !== this.#got + 1) return this.#fault(ws);
    this.#got = h.n;
    this.#tries = 0;
    if (this.#got - this.#acked >= 32) this.#ack();
    else this.#ackTimer ??= setTimeout(() => this.#ack(), 100);
    this.heard(h, body);
  }

  #ack(): void {
    if (this.#ackTimer) clearTimeout(this.#ackTimer);
    this.#ackTimer = null;
    if (!this.#open || this.#got === this.#acked) return;
    this.#acked = this.#got;
    this.#write(frame({ op: "ack", got: this.#got }));
  }

  #drop(got: number): void {
    while (this.#out.length && (this.#out[0]?.n ?? Infinity) <= got) this.#outSize -= this.#out.shift()?.b.length ?? 0;
  }

  #lost(code: number, reason: string): void {
    this.#open = false;
    if (this.ended) return;
    if (code === 1008 && reason === "not allowed") return this.end(fail("refused", "This page may not use the app's operations: open it again from its home."));
    if (code === 1000 || code === 1008) this.#session = ""; // the session is over: start a new one
    const wait = Math.min(15000, 250 * 2 ** this.#tries++) * (0.75 + Math.random() / 2);
    this.#retry = setTimeout(() => {
      this.#retry = null;
      if (!this.ended) this.#connect();
    }, wait);
  }
}

// -------------------------------------------------------------- streams ---

// Credit is the room a stream's sender has: it may send a window ahead of
// what the other end read.
class Credit {
  sent = 0;
  read = 0;
  #wake: (() => void) | null = null;
  failed = false;

  update(read: number): void {
    if (read > this.read && read <= this.sent) this.read = read;
    this.#wake?.();
  }

  fail(): void {
    this.failed = true;
    this.#wake?.();
  }

  async room(): Promise<number> {
    while (!this.failed && this.sent - this.read >= WINDOW) await new Promise<void>(resolve => { this.#wake = resolve; });
    this.#wake = null;
    if (this.failed) throw fail("cancelled", "The stream ended.");
    return WINDOW - (this.sent - this.read);
  }
}

// Incoming is bytes the other end streams, read in order, with what was
// read told back as it is read.
class Incoming implements AsyncIterable<Uint8Array> {
  #chunks: Uint8Array[] = [];
  #ended: Error | true | null = null;
  #wake: (() => void) | null = null;
  #read = 0;
  #told = 0;
  tell: (read: number) => void;

  constructor(tell: (read: number) => void) {
    this.tell = tell;
  }

  put(b: Uint8Array): void {
    this.#chunks.push(b);
    this.#wake?.();
  }

  get over(): boolean {
    return this.#ended !== null;
  }

  end(e?: Error): void {
    this.#ended ??= e ?? true;
    this.#wake?.();
  }

  async *[Symbol.asyncIterator](): AsyncIterator<Uint8Array> {
    for (;;) {
      const b = this.#chunks.shift();
      if (b) {
        this.#read += b.length;
        if (this.#read - this.#told >= WINDOW / 4 || !this.#chunks.length) {
          this.#told = this.#read;
          this.tell(this.#read);
        }
        yield b;
        continue;
      }
      if (this.#ended === true) return;
      if (this.#ended) throw this.#ended;
      await new Promise<void>(resolve => { this.#wake = resolve; });
      this.#wake = null;
    }
  }
}

// send streams piece within the room credit gives.
async function send(id: string, stream: string, credit: Credit, piece: Uint8Array): Promise<void> {
  for (let at = 0; at < piece.length;) {
    const k = Math.min(piece.length - at, CHUNK, await credit.room());
    current?.send({ op: "data", id, stream }, piece.subarray(at, at + k));
    credit.sent += k;
    at += k;
  }
}

// pump streams all of source, then its end, for as long as its call lasts.
async function pump(id: string, stream: string, credit: Credit, source: AsyncIterable<Uint8Array> | Iterable<Uint8Array>): Promise<void> {
  try {
    for await (const piece of source) await send(id, stream, credit, piece);
    if (!credit.failed) current?.send({ op: "end", id, stream });
  } catch (e) {
    if (!credit.failed) current?.send({ op: "end", id, stream, text: "the stream failed" });
    throw e;
  }
}

// ------------------------------------------------------------- sealing ---
// Each call has keys of its own. Both pages make a P-256 key for it, the caller
// makes an ML-KEM-768 one too, and the page that takes the call answers that.
// HKDF makes four AES-256-GCM keys of the two secrets they then share, one for
// each thing sent, bound to the operation and both halves. A page with a plain address has no
// browser cryptography: a call to or from it isn't sealed.

const subtle = typeof crypto === "undefined" ? undefined : crypto.subtle as SubtleCrypto | undefined;
const CURVE = { name: "ECDH", namedCurve: "P-256" };

function join(a: Uint8Array, b: Uint8Array): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(a.length + b.length);
  out.set(a);
  out.set(b, a.length);
  return out;
}

/** What seals one direction: each message has the next number, and says whether it is the last. */
class Seal {
  #key: CryptoKey;
  #n = 0;

  constructor(key: CryptoKey) {
    this.#key = key;
  }

  #algorithm(last: boolean): AesGcmParams {
    const iv = new Uint8Array(12);
    new DataView(iv.buffer).setUint32(7, this.#n++);
    iv[11] = last ? 1 : 0;
    return { name: "AES-GCM", iv };
  }

  async seal(plain: Uint8Array, last = true): Promise<Uint8Array> {
    return new Uint8Array(await subtle!.encrypt(this.#algorithm(last), this.#key, plain as Uint8Array<ArrayBuffer>));
  }

  async open(sealed: Uint8Array, last = true): Promise<Uint8Array> {
    try {
      return new Uint8Array(await subtle!.decrypt(this.#algorithm(last), this.#key, sealed as Uint8Array<ArrayBuffer>));
    } catch {
      throw fail("failed", "What came could not be opened.");
    }
  }

  // A stream is records: a byte that is 1 for the last, the length in three
  // more, and what is sealed. One that ends without its last was cut short.
  async record(plain: Uint8Array, last: boolean): Promise<Uint8Array> {
    const sealed = await this.seal(plain, last);
    const size = new Uint8Array(4);
    new DataView(size.buffer).setUint32(0, sealed.length);
    size[0] = last ? 1 : 0;
    return join(size, sealed);
  }

  async *records(source: AsyncIterable<Uint8Array> | Iterable<Uint8Array>, ends = true): AsyncGenerator<Uint8Array> {
    const most = CHUNK - SEAL - 4;
    for await (const piece of source) {
      for (let at = 0; at < piece.length; at += most) yield await this.record(piece.subarray(at, at + most), false);
    }
    if (ends) yield await this.record(new Uint8Array(), true);
  }

  async *opened(source: AsyncIterable<Uint8Array>): AsyncGenerator<Uint8Array> {
    let held = new Uint8Array(), over = false;
    for await (const b of source) {
      held = join(held, b);
      while (held.length >= 4) {
        const last = held[0] === 1, size = new DataView(held.buffer, held.byteOffset).getUint32(0) & 0xffffff;
        if (over || size > CHUNK) throw fail("failed", "The stream could not be opened.");
        if (held.length < 4 + size) break;
        const plain = await this.open(held.subarray(4, 4 + size), last);
        held = held.slice(4 + size);
        over = last;
        if (plain.length) yield plain;
      }
    }
    if (!over || held.length) throw fail("failed", "The stream was cut short.");
  }
}

interface Seals {
  request: Seal;
  answer: Seal;
  in: Seal;
  out: Seal;
}

/** A page's own key for one call, and the half it sends. */
interface Half {
  own: CryptoKey;
  key: string;
}

const POINT = 65; // the length of a P-256 key

/** A half of a call: a P-256 key, and beside it the caller's ML-KEM key or what answers it. */
async function half(kem: Uint8Array): Promise<Half> {
  const { privateKey, publicKey } = await subtle!.generateKey(CURVE, false, ["deriveBits"]);
  return { own: privateKey, key: base64url(join(new Uint8Array(await subtle!.exportKey("raw", publicKey)), kem)) };
}

/** What seals a call: kem is the secret of ML-KEM. */
async function seals(own: CryptoKey, theirs: Uint8Array, kem: Uint8Array, name: string, caller: string, holder: string): Promise<Seals> {
  const point = await subtle!.importKey("raw", theirs.slice(0, POINT) as Uint8Array<ArrayBuffer>, CURVE, false, []);
  const shared = new Uint8Array(await subtle!.deriveBits({ name: "ECDH", public: point }, own, 256));
  const root = await subtle!.importKey("raw", join(shared, kem), "HKDF", false, ["deriveKey"]);
  const salt = await subtle!.digest("SHA-256", encoder.encode([PROTOCOL, name, caller, holder].join("\n")));
  const way = async (what: string) => new Seal(await subtle!.deriveKey(
    { name: "HKDF", hash: "SHA-256", salt, info: encoder.encode(what) },
    root, { name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]));
  const [request, answer, input, output] = await Promise.all([way("request"), way("answer"), way("in"), way("out")]);
  return { request, answer, in: input, out: output };
}

const base64url = (b: Uint8Array): string => btoa(String.fromCharCode(...b)).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
const fromBase64url = (t: string): Uint8Array<ArrayBuffer> => Uint8Array.from(atob(t.replace(/-/g, "+").replace(/_/g, "/")), c => c.charCodeAt(0));

// --------------------------------------------------------------- client ---

/** What a handler gets besides its arguments. */
export interface Context {
  /** Who called, as an opaque stamp: the same for the same caller. */
  from: string;
  /** Aborted when the call is cancelled or its time is up. */
  signal: AbortSignal;
  /** The caller's input stream, when it sends one. */
  input?: AsyncIterable<Uint8Array>;
  /** Writes to the caller's output stream, when it reads one. */
  write?: (chunk: Uint8Array) => Promise<void>;
}

/** Answers calls to an operation: its structured result. */
export type Handler = (args: Record<string, unknown>, context: Context) => unknown;

/** How a call is made. */
export interface CallOptions {
  signal?: AbortSignal;
  /** Milliseconds the answer may take to come, at most an hour. */
  timeout?: number;
  /** Bytes for the operation to read. */
  input?: AsyncIterable<Uint8Array> | Uint8Array;
  /** Takes the bytes the operation writes, in order. */
  output?: (chunk: Uint8Array) => void | Promise<void>;
}

/** A change to the app's state, as a CloudEvent. */
export interface StateEvent {
  type: string;
  subject: string;
  from?: string;
  data: unknown;
  [attribute: string]: unknown;
}

interface Pending extends Waiting<unknown> {
  known?: Known; // once the call is made
  again?: () => boolean; // makes it again, unless a page can have its request
  credit?: Credit; // the input stream's
  output?: Incoming;
  done?: Promise<void>; // the output's consumer
  taken?: (key?: string) => Promise<void>; // sends the request to the page that took it
  seals?: Seals;
}

interface Run {
  name: string;
  abort: AbortController;
  input?: Incoming;
  credit?: Credit; // the output stream's
  seals?: Seals;
}

const APP = typeof location === "undefined" ? "" : /^\/apps\/([a-z0-9-]+)\//.exec(location.pathname)?.[1] ?? "";

let token = typeof location === "undefined" ? "" : new URLSearchParams(location.hash.slice(1)).get("token") ?? "";
let WS: WebSocketClass | undefined;
let current: Link | null = null;
let tools: Map<string, Known> | null = null;
let declared = waiting<void>();
const handlers = new Map<string, Handler>();
const calls = new Map<string, Pending>();
const runs = new Map<string, Run>();
const memo = new Map<string, { asked: string; result: Promise<unknown> }>();
const followers = new Set<(e: StateEvent) => void>();
let following = false;
let state: StateEvent | undefined; // the document as last heard, which a later follower gets first
type Served = (names: string[]) => void;
let asking: Served[] = []; // who waits for the answer to the next serve message
let serving: Served[][] = []; // and to each one sent, in their order
let servePending = false;
let seq = 0;

/** What is to come, or the reason it won't. */
interface Waiting<T> {
  promise: Promise<T>;
  resolve: (v: T) => void;
  reject: (e: Error) => void;
}

function waiting<T>(): Waiting<T> {
  let resolve: (v: T) => void = () => {}, reject: (e: Error) => void = () => {};
  const promise = new Promise<T>((y, n) => { resolve = y; reject = n; });
  promise.catch(() => {});
  return { promise, resolve, reject };
}

/** Uses token, the page's token from its address, or ws in place of the
 * page's WebSocket. A page whose address carried its token needn't call it. */
export function use(t: string, o: { WebSocket?: WebSocketClass } = {}): void {
  if (typeof t !== "string" || !t || /\s/.test(t)) throw fail("invalid", "a token is required");
  token = t;
  WS = o.WebSocket;
  if (current) end();
}

// link is the page's connection, a new one if it has none: for what the page
// asks for. What a call already made or taken sends goes to current alone.
function link(): Link {
  if (current && !current.ended) return current;
  if (!token) throw fail("unavailable", "This page has no token: open it again from its home.");
  current = new Link(token, WS ?? WebSocket, heard, started, stopped);
  return current;
}

/** Ends the page's connection: open calls fail, and it serves and follows
 * nothing. */
export function end(): void {
  handlers.clear();
  followers.clear();
  following = false;
  state = undefined;
  memo.clear();
  current?.end(fail("cancelled", "The page ended its connection."));
  current = null;
}

/** Ends a call this page made, for why: it streams nothing more, and what it reads ends. */
function giveUp(id: string, why: Error): void {
  const p = calls.get(id);
  if (!p) return;
  calls.delete(id);
  p.credit?.fail();
  p.output?.end(why);
  p.reject(why);
}

/** Gives up a call the host may have under way. */
function cancel(id: string, why: Error): void {
  const made = calls.get(id)?.known;
  giveUp(id, why);
  try {
    if (made) current?.send({ op: "cancel", id });
  } catch {
    // Gone with the connection.
  }
}

/** Ends a call this page carries out: its handler hears it on the signal, and on the streams it reads and writes. */
function drop(id: string, why: OperationError): void {
  const r = runs.get(id);
  if (!r) return;
  runs.delete(id);
  r.abort.abort();
  r.input?.end(why);
  r.credit?.fail();
}

function stopped(e: OperationError): void {
  for (const id of calls.keys()) giveUp(id, e);
  for (const id of [...runs.keys()]) drop(id, e);
  for (const f of unserved()) f([]);
  tools = null;
  declared.reject(e);
  declared = waiting<void>();
}

// started: a connection is open. A new session knows nothing of the old one:
// the page says again what it serves and follows, first, as it may serve what
// it calls. Calls whose request no page can have are made again, the others
// are lost.
function started(fresh: boolean): void {
  if (!fresh) return;
  asking = unserved();
  if (handlers.size) sayServed();
  if (following) current?.send({ op: "follow" });
  const lost = fail("lost", "The connection was lost: whether the call was carried out is unknown.");
  for (const [id, p] of calls) if (p.again && !p.again()) giveUp(id, lost);
  for (const id of [...runs.keys()]) drop(id, lost);
}

function heard(h: Head, body: Uint8Array): void {
  switch (h.op) {
    case "declared": {
      const next = new Map<string, Known>();
      try {
        const list: unknown = JSON.parse(decoder.decode(body));
        if (Array.isArray(list)) for (const t of list as Tool[]) next.set(t.name, know(t));
      } catch {
        // A list the page can't read is no list.
      }
      tools = next;
      declared.resolve();
      break;
    }
    case "serving":
      for (const f of serving.shift() ?? []) f(h.names ?? []);
      break;
    case "state":
      try {
        const e = JSON.parse(decoder.decode(body)) as StateEvent;
        if (e.subject === "document") state = e;
        for (const f of followers) {
          try {
            f(e);
          } catch (err) {
            setTimeout(() => { throw err; }, 0);
          }
        }
      } catch {
        // Not an event.
      }
      break;
    case "result":
    case "failed":
      settle(h, body);
      break;
    case "offer":
      if (h.id && h.name && handlers.has(h.name) && runs.size < MAX_RUNS) {
        const r: Run = { name: h.name, abort: new AbortController() };
        runs.set(h.id, r);
        if (h.key && subtle) take(h.id, r, h.key).catch(() => { if (runs.get(h.id ?? "") === r) runs.delete(h.id ?? ""); });
        else current?.send({ op: "take", id: h.id });
      }
      break;
    case "taken":
      void calls.get(h.id ?? "")?.taken?.(h.key);
      break;
    case "run":
      void run(h, body);
      break;
    case "cancel":
      if (h.id) drop(h.id, fail("cancelled", "The call was cancelled."));
      break;
    case "data":
    case "end":
    case "read":
      stream(h, body);
      break;
  }
}

function stream(h: Head, body: Uint8Array): void {
  const id = h.id ?? "";
  const p = calls.get(id), r = runs.get(id);
  if (h.op === "read") {
    (p && h.stream === "in" ? p.credit : r && h.stream === "out" ? r.credit : undefined)?.update(h.bytes ?? 0);
    return;
  }
  const into = p && h.stream === "out" ? p.output : r && h.stream === "in" ? r.input : undefined;
  if (!into) return;
  if (h.op === "data") into.put(body);
  else into.end(h.text ? fail("failed", h.text) : undefined);
}

function settle(h: Head, body: Uint8Array): void {
  const id = h.id ?? "";
  if (h.op === "failed") return giveUp(id, fail(h.code ?? "failed", h.text ?? "The call failed."));
  const p = calls.get(id);
  if (!p?.known) return;
  const { output } = p.known;
  calls.delete(id);
  p.credit?.fail();
  p.output?.end();
  const outcome = async (): Promise<unknown> => {
    await p.done?.catch(() => {}); // the output comes first
    const text = decoder.decode(p.seals ? await p.seals.answer.open(body) : body);
    let answer: unknown;
    try {
      answer = JSON.parse(text);
    } catch {
      throw fail("failed", "The answer isn't JSON.");
    }
    if (!isObject(answer)) throw fail("failed", "The answer isn't a JSON-RPC response.");
    if (isObject(answer.error)) throw fail("failed", String(answer.error.message ?? "The call failed."));
    const result = answer.result;
    if (!isObject(result)) throw fail("failed", "The answer has no result.");
    if (result.isError === true) {
      const first = Array.isArray(result.content) ? result.content[0] : undefined;
      throw fail("failed", isObject(first) && typeof first.text === "string" ? first.text : "The operation failed.");
    }
    const why = check(output, result.structuredContent);
    if (why) throw fail("invalid", `The result doesn't match its schema: ${why}`);
    await p.done; // last: why a call failed says more than the output it cut short
    return result.structuredContent;
  };
  outcome().then(p.resolve, p.reject);
}

async function known(name: string): Promise<Known> {
  link();
  await declared.promise;
  const full = name.includes(".") ? name : `${APP}.${name}`;
  const k = tools?.get(full);
  if (!k) throw fail("invalid", `${full} isn't declared in the app's app.json.`);
  return k;
}

const randomKey = (): string => Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, "0")).join("");

/** The operations the page may call, as their MCP tools. */
export async function list(): Promise<Tool[]> {
  link();
  await declared.promise;
  return [...(tools?.values() ?? [])].map(k => k.tool);
}

/** Calls an operation, <app>.<operation> or the app's own by its name, and
 * is its structured result. An operation that changes something gets an
 * idempotency key when args has none, a new one for each call. To call again
 * without doing it twice, give the same one in args: the page that answered
 * gives its first result again, not the output, for as long as it is open. */
export async function call(name: string, args: Record<string, unknown> = {}, o: CallOptions = {}): Promise<unknown> {
  const n = ++seq, id = "p" + n.toString(36), p: Pending = waiting<unknown>();
  const deadline = o.timeout === undefined ? undefined : Math.max(1, Math.min(3600_000, Math.round(o.timeout)));
  const make = async () => {
    const k = await known(name);
    if (!isObject(args)) throw fail("invalid", "The arguments are an object.");
    if (k.keyed && !has(args, KEY)) args = { ...args, [KEY]: randomKey() };
    const text = JSON.stringify(args);
    const why = check(k.input, JSON.parse(text));
    if (why) throw fail("invalid", why);
    if ([...calls.values()].filter(c => c.known).length >= MAX_CALLS) throw fail("busy", "Too many calls are open.");
    const body = encoder.encode(`{"jsonrpc":"2.0","id":${n},"method":"tools/call","params":{"name":${JSON.stringify(k.tool.name)},` +
      `"arguments":${text},"_meta":{"io.modelcontextprotocol/protocolVersion":"${VERSION}","io.modelcontextprotocol/clientCapabilities":{}}}}`);
    if (body.length > MAX_BODY) throw fail("invalid", "The arguments are too large.");
    const streams: string[] = [];
    if (o.input) streams.push("in");
    if (o.output) streams.push("out");
    let kem: Pair | undefined, mine: Half | undefined;
    if (subtle) {
      kem = await pair();
      mine = await half(kem.key);
    }
    if (!calls.has(id)) return; // over by now
    p.known = k;
    if (o.input) p.credit = new Credit();
    if (o.output) p.output = new Incoming(read => { if (calls.has(id)) current?.send({ op: "read", id, stream: "out", bytes: read }); });
    // The streams begin once it is known what seals them, if anything does.
    const begin = () => {
      const { output, seals: by } = p, write = o.output;
      if (output && write) {
        p.done = (async () => { for await (const chunk of by ? by.out.opened(output) : output) await write(chunk); })();
        p.done.catch((e: Error) => { if (!output.over) cancel(id, e); }); // nobody reads the rest
      }
      if (o.input && p.credit) {
        const input = o.input instanceof Uint8Array ? [o.input] : o.input;
        pump(id, "in", p.credit, by ? by.in.records(input) : input).catch((e: Error) => giveUp(id, e));
      }
    };
    if (mine && kem) {
      const { own, key: ours } = mine, { open } = kem;
      p.taken = async key => {
        delete p.taken; // one page takes a call, once
        try {
          if (key) {
            const theirs = fromBase64url(key);
            p.seals = await seals(own, theirs, await open(theirs.slice(POINT)), k.tool.name, ours, key);
          }
          const request = p.seals ? await p.seals.request.seal(body) : body;
          if (!calls.has(id)) return;
          current?.send({ op: "request", id }, request);
          begin();
        } catch (e) {
          cancel(id, e as Error);
        }
      };
    }
    const send = () => link().send({ op: "call", id, name: k.tool.name, version: VERSION, ...(deadline ? { deadline } : {}),
      ...(streams.length ? { streams } : {}), ...(mine ? { key: mine.key } : {}) }, mine ? undefined : body);
    let sent = send();
    p.again = () => {
      // A sealed call's request goes once a page took it, another's with the call, and its input right after.
      if (mine ? !p.taken : sent.went || o.input) return false;
      sent = send();
      return true;
    };
    if (!mine) begin();
  };

  // Its time runs, and its caller may give it up, from now on, connected or not.
  calls.set(id, p);
  const over = new AbortController(); // the caller's signal may outlive many calls
  const stop = () => cancel(id, fail("cancelled", "The call was cancelled."));
  o.signal?.addEventListener("abort", stop, { signal: over.signal });
  if (o.signal?.aborted) stop();
  const timer = deadline && setTimeout(() => cancel(id, fail("timeout", "No answer came in time.")), deadline);
  make().catch((e: Error) => giveUp(id, e));
  return p.promise.finally(() => {
    clearTimeout(timer);
    over.abort();
  });
}

// unserved is everyone who waits for a serve message's answer, taken out.
function unserved(): Served[] {
  const all = [...serving.flat(), ...asking];
  serving = [];
  asking = [];
  return all;
}

function sayServed(): void {
  const asked = asking;
  asking = [];
  let sent: Kept | undefined;
  try {
    sent = current?.send({ op: "serve", names: [...handlers.keys()] });
  } catch {
    // Said again with the next session.
  }
  if (sent) serving.push(asked);
  else for (const f of asked) f([]);
}

// sendServe says it once for all that changes at the same time.
function sendServe(): void {
  if (servePending) return;
  servePending = true;
  void Promise.resolve().then(() => {
    servePending = false;
    sayServed();
  });
}

/** Serves an operation of this app, by its name, with handler: resolves
 * with what stops it once calls to it reach this page. */
export async function serve(name: string, handler: Handler): Promise<() => void> {
  const op = name.startsWith(APP + ".") ? name.slice(APP.length + 1) : name;
  const k = await known(op);
  if (typeof handler !== "function") throw fail("invalid", "A handler is a function.");
  handlers.set(op, handler);
  const names = await new Promise<string[]>(resolve => {
    asking.push(resolve);
    sendServe();
  });
  const stop = () => {
    if (handlers.get(op) !== handler) return;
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
export function follow(f: (e: StateEvent) => void): () => void {
  if (!following) {
    link().send({ op: "follow" });
    following = true;
  } else if (state) {
    const e = state;
    void Promise.resolve().then(() => { if (followers.has(f) && state === e) f(e); });
  }
  followers.add(f);
  return () => { followers.delete(f); };
}

// take takes a call its page seals, with this page's half of what seals it.
async function take(id: string, r: Run, theirs: string): Promise<void> {
  const caller = fromBase64url(theirs);
  if (caller.length !== POINT + PUBLIC) return;
  const { secret, ciphertext } = await encapsulate(caller.slice(POINT));
  const mine = await half(ciphertext);
  r.seals = await seals(mine.own, caller, secret, `${APP}.${r.name}`, theirs, mine.key);
  if (runs.get(id) === r) current?.send({ op: "take", id, key: mine.key });
}

// run carries out a call this page took: the request's own id goes back in
// its answer as it came.
async function run(h: Head, body: Uint8Array): Promise<void> {
  const id = h.id ?? "";
  const r = runs.get(id);
  if (!r) return;
  const by = r.seals;
  // Before anything is waited for: what is streamed comes right after.
  if (h.streams?.includes("in")) r.input = new Incoming(read => { if (runs.get(id) === r) current?.send({ op: "read", id, stream: "in", bytes: read }); });
  let text = "", unopened = "";
  try {
    text = decoder.decode(by ? await by.request.open(body) : body);
  } catch (e) {
    unopened = (e as Error).message;
  }
  if (runs.get(id) !== r) return; // cancelled meanwhile
  const rawID = rawMember(text, "id") ?? "null";
  const answer = async (result: Record<string, unknown>) => {
    if (runs.get(id) !== r) return;
    let reply = encoder.encode(`{"jsonrpc":"2.0","id":${rawID},"result":${JSON.stringify(result)}}`);
    if (reply.length > MAX_BODY) reply = encoder.encode(`{"jsonrpc":"2.0","id":${rawID},"result":${JSON.stringify(failed("The result is too large."))}}`);
    const sent = by ? await by.answer.seal(reply) : reply;
    if (runs.get(id) !== r) return; // cancelled meanwhile, or lost with its session: the next one's ids are the same
    runs.delete(id);
    current?.send({ op: "result", id }, sent);
  };
  if (unopened) return answer(failed(unopened));
  let request: unknown;
  try {
    request = JSON.parse(text);
  } catch {
    request = null;
  }
  const params = isObject(request) ? request.params : undefined;
  if (!isObject(request) || request.method !== "tools/call" || !isObject(params) || params.name !== h.name) {
    return answer(failed("The request names another operation, or none."));
  }
  const k = tools?.get(h.name ?? "");
  const handler = handlers.get(r.name);
  if (!k || !handler) return answer(failed("The page no longer serves this operation."));
  const args = params.arguments ?? {};
  const why = isObject(args) ? check(k.input, args) : "The arguments are an object.";
  if (why) return answer(failed(`Invalid arguments: ${why}`));
  const a = args as Record<string, unknown>;
  const key = k.changes && typeof a[KEY] === "string" ? JSON.stringify([r.name, h.from ?? "", a[KEY]]) : "";
  const asked = key && JSON.stringify(sorted(a));
  const before = memo.get(key);
  if (before && before.asked !== asked) return answer(failed(`The ${KEY} was used for a call with other arguments.`));
  const timer = h.deadline ? setTimeout(() => r.abort.abort(), h.deadline) : undefined;
  const ctx: Context = { from: h.from ?? "", signal: r.abort.signal, ...(r.input ? { input: by ? by.in.opened(r.input) : r.input } : {}) };
  let written: Promise<void> = Promise.resolve();
  if (h.streams?.includes("out")) {
    const credit = new Credit();
    r.credit = credit;
    // In the order the handler writes, whether or not it waits.
    ctx.write = chunk => {
      written = written.then(async () => {
        for await (const piece of by ? by.out.records([chunk], false) : [chunk]) await send(id, "out", credit, piece);
      });
      written.catch(() => {}); // the call fails with it, below
      return written;
    };
  }
  let result: Record<string, unknown>;
  try {
    let pending = before?.result;
    if (!pending) {
      pending = Promise.resolve().then(() => handler(a, ctx));
      if (key) remember(key, asked, pending);
    }
    const out = JSON.stringify(await pending);
    await written;
    const value: unknown = out === undefined ? undefined : JSON.parse(out);
    const bad = check(k.output, value);
    result = bad ? failed(`The result doesn't match its schema: ${bad}`) : { resultType: "complete", content: [], structuredContent: value };
  } catch (e) {
    result = failed(e instanceof Error ? e.message : String(e));
  }
  clearTimeout(timer);
  await written.catch(() => {});
  if (r.credit && runs.get(id) === r) {
    try {
      if (by) await send(id, "out", r.credit, await by.out.record(new Uint8Array(), true));
      current?.send({ op: "end", id, stream: "out" });
    } catch {
      // Gone with the connection.
    }
  }
  await answer(result);
}

/** A value whose objects have their names in order, to compare two by their text. */
function sorted(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(sorted);
  return isObject(v) ? Object.fromEntries(Object.keys(v).sort().map(k => [k, sorted(v[k])])) : v;
}

function remember(key: string, asked: string, result: Promise<unknown>): void {
  memo.set(key, { asked, result });
  result.catch(() => memo.delete(key));
  while (memo.size > MEMO) memo.delete(memo.keys().next().value as string);
}

const failed = (text: string): Record<string, unknown> => ({ resultType: "complete", isError: true, content: [{ type: "text", text }] });
