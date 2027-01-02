// A page's connection to the names its app's pages meet by, whether they are on this computer, on other devices or at a
// public address (internal/names): what it sends and listens to, who is here, and the links that open a page on another
// device. app.js is what an app uses of it. It knows no app, and loads aes.ts only where the browser has no Web Crypto.

import type { AES } from "./aes.js";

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
  readonly code: string;
  constructor(code: string, message: string) {
    super(message);
    this.code = code;
  }
}

// A page's connection where its worker encrypts fetches and so can't open a
// WebSocket: one streamed GET and ordered POSTs, used as a WebSocket is
// (internal/stream). The client of operations has it from here.

/** Makes the error a client throws: its code for why, and its words. */
export type Failure = (code: string, message: string) => Error;

// A WebSocket bypasses the browser's encrypted channel. A page served by
// the worker uses fetch in both directions and cannot fall back on reconnect.
function controlled(): boolean {
  if (typeof navigator === "undefined" || typeof location === "undefined") return false;
  const worker = navigator.serviceWorker?.controller?.scriptURL;
  return !!worker && worker.startsWith(location.origin + "/") && /^\/sw-[\w-]{43}\.js$/.test(worker.slice(location.origin.length));
}

/** Whether this page's fetches go through its device's encrypted channel,
 * where it can't open a WebSocket. */
export function wrappedPage(): boolean {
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
  readyState: number = WebSocket.CONNECTING;
  bufferedAmount = 0;
  onopen?: () => void;
  onclose?: (e: CloseEvent) => void;
  onmessage?: (e: MessageEvent) => void;
  #abort = new AbortController();
  #key = new Uint8Array(16);
  #next = 0;
  #writes: Uint8Array[] = [];
  #sending = false;

  #path: string;
  #error: Failure;

  /** A stream to path on this page's origin. Its errors are made with error. */
  constructor(path: string, error: Failure) {
    this.#path = path;
    this.#error = error;
    void this.#read().catch(() => this.close(1006));
  }

  #request(init: RequestInit): Promise<Response> {
    if (!controlled()) throw this.#error("disconnected", "The secure connection ended.");
    return fetch(this.#path, { ...init, signal: this.#abort.signal, mode: "same-origin", credentials: "omit",
      redirect: "error", cache: "no-store" });
  }

  async #read(): Promise<void> {
    const res = await this.#request({ headers: { Accept: "application/octet-stream" } });
    if (res.status !== 200 || !res.body || res.headers.get("Content-Type") !== "application/octet-stream")
      return this.close(1006);
    const reader = res.body.getReader();
    let chunk: Uint8Array = new Uint8Array();
    const take = async (n: number): Promise<Uint8Array<ArrayBuffer>> => {
      const out = new Uint8Array(n);
      for (let i = 0; i < n;) {
        if (!chunk.length) {
          const part = await reader.read();
          if (part.done) throw new Error("stream ended");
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
      while (!this.#abort.signal.aborted) {
        const head = await take(5);
        const kind = head[0], length = new DataView(head.buffer).getUint32(1);
        if (length > FRAME_LIMIT) return this.close(1009);
        const body = await take(length);
        if (this.#abort.signal.aborted) return;
        if (this.readyState === WebSocket.CONNECTING) {
          if (kind !== 0 || length !== this.#key.length) return this.close(1002);
          this.#key = body;
          this.readyState = WebSocket.OPEN;
          this.onopen?.();
        } else if (kind === 1 || kind === 2) {
          this.onmessage?.(new MessageEvent("message", { data: kind === 1 ? decode(body) : body.buffer }));
        } else if (kind === 3 && length >= 2) {
          return this.close(new DataView(body.buffer).getUint16(0), decode(body.subarray(2)));
        } else if (kind === 4 && !length) {
          this.#queue(kind, body);
        } else {
          return this.close(1002);
        }
      }
    } finally {
      await reader.cancel();
    }
  }

  send(data: string | Uint8Array): void {
    if (typeof data === "string") this.#queue(1, encode(data));
    else this.#queue(2, data);
  }

  #queue(kind: number, body: Uint8Array): void {
    const size = body.length + 5;
    if (body.length > FRAME_LIMIT || this.#writes.length >= MAX_WRITES || this.bufferedAmount + size > MAX_QUEUED)
      throw this.#error("unavailable", "Too many messages are waiting.");
    const frame = new Uint8Array(size);
    frame[0] = kind;
    new DataView(frame.buffer).setUint32(1, body.length);
    frame.set(body, 5);
    this.#writes.push(frame);
    this.bufferedAmount += size;
    if (!this.#sending) {
      this.#sending = true;
      void Promise.resolve().then(() => this.#send()).catch(() => this.close(1006));
    }
  }

  async #send(): Promise<void> {
    while (this.#writes.length) {
      let size = 0, count = 0;
      for (const frame of this.#writes) {
        if (count === 128 || size + frame.length > 8 << 20) break;
        size += frame.length;
        count++;
      }
      const body = new Uint8Array(20 + size);
      body.set(this.#key);
      new DataView(body.buffer).setUint32(16, this.#next++);
      let pos = 20;
      for (const frame of this.#writes.splice(0, count)) {
        body.set(frame, pos);
        pos += frame.length;
      }
      const r = await this.#request({ method: "POST", headers: { "Content-Type": "application/octet-stream" }, body });
      if (r.status !== 204) return this.close(1006);
      if (this.#abort.signal.aborted) return;
      this.bufferedAmount -= size;
    }
    this.#sending = false;
  }

  close(code: number, reason = ""): void {
    if (this.#abort.signal.aborted) return;
    this.readyState = WebSocket.CLOSED;
    this.#abort.abort();
    this.#writes.length = 0;
    this.bufferedAmount = 0;
    this.onclose?.(new CloseEvent("close", { code, reason }));
  }
}

// A page over plain HTTP on the computer's own network, which a scanned code opened. The code has a key that the computer
// knows and no request carries, and all that the socket carries is sealed with it, as internal/names/seal.go says.

const SEAL = "webapps.seal";

/** The key this page's socket is sealed with, from the link that opened it or as the browser kept it then. "" for a page
 * that came over HTTPS or is on the computer itself. Read as the page loads, before a router can write its own there. */
const socketKey = ((): string => {
  if (typeof location === "undefined" || location.protocol !== "http:" || onComputer(location.hostname)) return "";
  const given = new URLSearchParams(location.hash.slice(1)).get(SEAL);
  try {
    if (given) localStorage.setItem(SEAL, given);
    return given || localStorage.getItem(SEAL) || "";
  } catch {
    return given ?? ""; // a browser that keeps nothing
  }
})();

const PAGE_SIDE = 1, COMPUTER_SIDE = 2;

/** Such a socket, used as a WebSocket is. */
export class SealedSocket {
  readyState: number = WebSocket.CONNECTING;
  onopen?: () => void;
  onclose?: (e: CloseEvent) => void;
  onmessage?: (e: MessageEvent) => void;
  #ws: WebSocket;
  #hello = new Uint8Array(32);
  #sent = 0;
  #had = 0;

  constructor(url: string, key: AES, WS: WebSocketClass = WebSocket) {
    const ws = this.#ws = new WS(url, SEALED);
    ws.binaryType = "arraybuffer";
    ws.onopen = () => {
      const mine = crypto.getRandomValues(new Uint8Array(16));
      this.#hello.set(mine);
      ws.send(mine);
    };
    ws.onmessage = ({ data }: MessageEvent<unknown>) => {
      if (this.readyState > WebSocket.OPEN) return;
      const b = data instanceof ArrayBuffer ? new Uint8Array(data) : new Uint8Array();
      if (this.readyState === WebSocket.CONNECTING) {
        if (b.length !== 16) return this.close(4000);
        this.#hello.set(b, 16);
        this.readyState = WebSocket.OPEN;
        return this.onopen?.();
      }
      let plain: Uint8Array<ArrayBuffer>;
      try {
        plain = key.open(b.subarray(0, 12), b.subarray(12), this.#bound(COMPUTER_SIDE, this.#had++));
      } catch {
        return this.close(4000); // changed, repeated or left out on the way
      }
      this.onmessage?.(new MessageEvent("message", { data: plain[0] === 1 ? decode(plain.subarray(1)) : plain.slice(1).buffer }));
    };
    ws.onclose = e => {
      this.readyState = WebSocket.CLOSED;
      this.onclose?.(e);
    };
    this.send = (data: string | Uint8Array): void => {
      const iv = crypto.getRandomValues(new Uint8Array(12)), text = typeof data === "string";
      const plain = joined(Uint8Array.of(text ? 1 : 2), text ? encode(data) : data);
      ws.send(joined(iv, key.seal(iv, plain, this.#bound(PAGE_SIDE, this.#sent++))));
    };
  }

  readonly send: (data: string | Uint8Array) => void;

  get bufferedAmount(): number {
    return this.#ws.bufferedAmount;
  }

  /** What a message is bound to: who sent it, this connection and its place in the order. */
  #bound(from: number, n: number): Uint8Array<ArrayBuffer> {
    const out = new Uint8Array(41), view = new DataView(out.buffer);
    out[0] = from;
    out.set(this.#hello, 1);
    view.setUint32(33, Math.floor(n / 2 ** 32));
    view.setUint32(37, n >>> 0);
    return out;
  }

  close(code: number): void {
    if (this.readyState < WebSocket.CLOSING) this.readyState = WebSocket.CLOSING;
    this.#ws.close(code);
  }
}

// ---------------------------------------------------------- connection ---

/** A page that is here in a namespace. */
export interface Here {
  /** The page, as long as it keeps its key: also once it was loaded again, or was away. */
  id: string;
  /** The lowest from 1 that nobody here had. */
  n: number;
  /** Whether it can be reached now. One that is away is here for as long as its place is kept. */
  connected: boolean;
  /** What it says of itself: undefined for nothing, or for what this page can't open. */
  about?: unknown;
}

/** A message that came on a name. */
export interface Got {
  name: string;
  /** The page it is from. */
  from: string;
  data: Uint8Array<ArrayBuffer>;
  json: boolean;
  droppable: boolean;
  /** It was sent to this page and no other. */
  alone: boolean;
}

/** What a connection tells whoever has it. None of these throws. */
export interface Hears {
  got(m: Got): void;
  /** Who is here in a namespace this page follows, whoever came first before the rest. With now or was, the one that came,
   * changed or went. */
  who(at: string, pages: Map<string, Here>, now?: Here, was?: Here): void;
  /** A message on name reached nobody. */
  refused(name: string, why: NamesError): void;
  /** The connection went, with its close code: 4001 for the same page that connected again elsewhere, and 1008 for one
   * that broke the protocol. */
  lost(code: number, reason: string): void;
}

/** An answer. Which of these it has follows from what was asked for. */
export interface Answer {
  page?: string;
  own?: boolean;
  n?: number;
  of?: number;
  pages?: Here[];
  time?: number;
}

interface Said extends Omit<Answer, "page"> {
  re?: number;
  page?: string | Here;
  error?: string;
  message?: string;
  name?: string;
  who?: string;
  gone?: string;
}

interface Asked {
  at: string;
  done: (answer: Answer) => void;
  failed: (why: Error) => void;
}

/** What waits to go: sealed first, where it has a key. */
interface Write {
  size: number;
  key?: Key | undefined;
  plain?: Uint8Array<ArrayBuffer>;
  bound?: Uint8Array<ArrayBuffer>;
  go: (sealed: Uint8Array<ArrayBuffer>) => void;
  lost?: () => void;
}

/** One socket, with what waits to go and what waits to be heard on it. */
interface Session {
  ws: WebSocket | PageStream | SealedSocket;
  out: Write[];
  queued: number;
  in: Promise<unknown>;
  behind: number;
}

/** A WebSocket class: the page's own, or one in its place (a network simulator). */
export type WebSocketClass = new (url: string, protocols?: string | string[]) => WebSocket;

export const wrapped = wrappedPage();

const encoder = new TextEncoder(), decoder = new TextDecoder();
export const encode = (text: string): Uint8Array<ArrayBuffer> => encoder.encode(text);
export const decode = (bytes: Uint8Array): string => decoder.decode(bytes);
/** Whether text is over max bytes in UTF-8, where a character of it takes three at most. */
export const over = (text: string, max: number): boolean => text.length * 3 > max && encode(text).length > max;

const toB64 = (b: Uint8Array): string => {
  let t = "";
  for (let i = 0; i < b.length; i++) t += String.fromCharCode(b[i] ?? 0);
  return btoa(t).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
};
const fromB64 = (t: string): Uint8Array<ArrayBuffer> => {
  const s = atob(t.replace(/-/g, "+").replace(/_/g, "/"));
  const b = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) b[i] = s.charCodeAt(i);
  return b;
};

/** A secret of a page's own: its key, or an invitation's. */
export const secret = (): string => toB64(crypto.getRandomValues(new Uint8Array(16)));

// The names under a page's number are sealed: what is sent on them, and what pages say of themselves there, is encrypted
// with AES-256-GCM under a key that travels only in the fragment of that page's invitations. Each is bound to its name
// and the page it is from. The app's own names aren't: the computer they pass is the person's, and reads them.

/** What seals with a key: the browser's own cryptography, or aes.ts on a plain address, where a browser offers none. The
 * others can't tell which. */
export type Key = CryptoKey | AES;

/** A key as a link carries it: 32 bytes in base64url. */
export const newKey = (): string => toB64(crypto.getRandomValues(new Uint8Array(32)));

const plainKey = async (text: string): Promise<AES> => new (await import("./aes.js")).AES(fromB64(text));

export async function readKey(text: string): Promise<Key> {
  if (!/^[A-Za-z0-9_-]{43}$/.test(text)) throw new NamesError("invalid", "That isn't a key.");
  const subtle = crypto.subtle as SubtleCrypto | undefined;
  if (!subtle) return plainKey(text);
  return subtle.importKey("raw", fromB64(text), "AES-GCM", false, ["encrypt", "decrypt"]);
}

async function seal(key: Key, plain: Uint8Array<ArrayBuffer>, bound: Uint8Array<ArrayBuffer>): Promise<Uint8Array<ArrayBuffer>> {
  const iv = crypto.getRandomValues(new Uint8Array(12));
  return joined(iv, "seal" in key ? key.seal(iv, plain, bound) : new Uint8Array(await crypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData: bound }, key, plain)));
}

async function unseal(key: Key, sealed: Uint8Array<ArrayBuffer>, bound: Uint8Array<ArrayBuffer>): Promise<Uint8Array<ArrayBuffer>> {
  if ("open" in key) return key.open(sealed.subarray(0, 12), sealed.subarray(12), bound);
  return new Uint8Array(await crypto.subtle.decrypt({ name: "AES-GCM", iv: sealed.subarray(0, 12), additionalData: bound },
    key, sealed.subarray(12)));
}

const aboutOf = (at: string, page: string): Uint8Array<ArrayBuffer> => encode(`here ${at} ${page}`);

function joined(a: Uint8Array, b: Uint8Array): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(a.length + b.length);
  out.set(a);
  out.set(b, a.length);
  return out;
}

/** What comes before a message's data: its flags, a page or nobody, and its name. */
function header(flags: number, page: string, name: string): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(HEAD + name.length);
  out[0] = flags;
  if (page) out.set(fromB64(page).subarray(0, PAGE), 1);
  out[HEAD - 1] = name.length;
  for (let i = 0; i < name.length; i++) out[HEAD + i] = name.charCodeAt(i);
  return out;
}

// JSON.stringify writes half of a character pair as an escape, and the program takes none in a request.
const whole = (json: string): string => json.replace(/\\(\\|ud[89a-f][0-9a-f]{2})/g, (all, what: string) => what === "\\" ? all : "\\ufffd");

/** A page's connection to its app's names. It asks and sends in the order it was told to, and tells what it hears in the
 * order it came. Once it is lost, whoever has it starts it again. */
export class Names {
  /** This page's number, as the others know it, once it has said who it is. */
  me = "";
  /** The keys of what is sealed, by "~" and a page's number, or a namespace under that. */
  readonly seals = new Map<string, Key>();
  #url: string;
  #hears: Hears;
  #WS: WebSocketClass;
  #now: Session | null = null;
  #ended = false;
  #n = 0;
  #asked = new Map<number, Asked>();
  #lists = new Map<string, Map<string, Here>>();

  constructor(url: string, hears: Hears, WS: WebSocketClass = WebSocket) {
    this.#url = url;
    this.#hears = hears;
    this.#WS = WS;
  }

  /** Whether it has a socket, or one on its way. */
  get started(): boolean {
    return this.#now !== null;
  }

  get connected(): boolean {
    return this.#now?.ws.readyState === WebSocket.OPEN;
  }

  /** Bytes waiting to go, those still being encrypted among them. */
  get buffered(): number {
    return (this.#now?.ws.bufferedAmount ?? 0) + (this.#now?.queued ?? 0);
  }

  /** Connects: resolves once there is a socket to ask on. */
  async start(): Promise<void> {
    const sealed = socketKey && await plainKey(socketKey);
    if (this.#ended || this.#now) throw new NamesError("unavailable", "this connection can't be started");
    return new Promise((resolve, reject) => {
      const ws = sealed ? new SealedSocket(this.#url, sealed, this.#WS) : wrapped ? new PageStream(new URL(this.#url).pathname, (code, message) => new NamesError(code, message)) :
        new this.#WS(this.#url, PROTOCOL);
      const now: Session = this.#now = { ws, out: [], queued: 0, in: Promise.resolve(), behind: 0 };
      if ("binaryType" in ws) ws.binaryType = "arraybuffer";
      let opened = false;
      ws.onopen = () => {
        opened = true;
        resolve();
      };
      ws.onmessage = (ev: MessageEvent) => this.#heard(now, ev.data);
      ws.onclose = (ev: CloseEvent) => {
        // What was still being sealed or opened belongs to no other socket.
        this.#now = null;
        now.out.length = now.queued = 0;
        this.#lists.clear();
        const why = new NamesError(opened ? "disconnected" : "unreachable", ev.reason || (opened ? "the connection went" : "the computer can't be reached"));
        for (const a of this.#asked.values()) a.failed(why);
        this.#asked.clear();
        if (opened) this.#hears.lost(ev.code, ev.reason);
        else reject(why);
      };
    });
  }

  /** Closes the connection for good. */
  end(): void {
    this.#ended = true;
    this.#now?.ws.close(1000);
  }

  /** The key a name is sealed with, or undefined for one that isn't. */
  #keyOf(name: string): Key | undefined {
    if (name[0] !== "~") return undefined;
    for (let at = name; at; at = at.slice(0, Math.max(0, at.lastIndexOf(".")))) {
      const key = this.seals.get(at);
      if (key) return key;
    }
    throw new NamesError("invalid", "this page has no key for " + name);
  }

  // ---- out

  /** Says who this page is, before it asks for more: by a key it keeps, with the app's token if it has one, and whether it
   * was just loaded. Whether it may use the app's own names. */
  async be(key: string, token = "", loaded = false): Promise<boolean> {
    const { page = "", own = false } = await this.ask("page", { key, token, new: loaded });
    this.me = page;
    return own;
  }

  /** Asks for something, and is the answer (internal/names). */
  ask(what: string, fields: { at?: string | undefined; about?: unknown; [field: string]: unknown } = {}): Promise<Answer> {
    return new Promise((done, failed) => {
      const now = this.#now, id = ++this.#n, at = fields.at ?? "";
      if (!now || now.ws.readyState !== WebSocket.OPEN) return failed(new NamesError("disconnected", "not connected"));
      const { about, ...rest } = fields, says = what === "here" && about != null ? JSON.stringify(about) : "";
      if (over(says, ABOUT_LIMIT)) return failed(new NamesError("limit", "a page says too much of itself"));
      const text = (said: unknown) => whole(JSON.stringify({ id, do: what, ...rest, ...said == null ? {} : { about: said } }));
      let key: Key | undefined;
      try {
        if (says) key = this.#keyOf(at);
      } catch (err) {
        return failed(err as Error);
      }
      const plain = key ? "" : text(about);
      const lost = () => {
        this.#asked.delete(id);
        failed(new NamesError("unavailable", "too much is waiting to be sent"));
      };
      this.#asked.set(id, { at, done, failed });
      if (what === "who" && fields["off"]) this.#lists.delete(at);
      if (!this.#put(now, key ?
        { size: Math.ceil(says.length * 4 / 3), key, plain: encode(says), bound: aboutOf(at, this.me), lost,
          go: sealed => now.ws.send(text({ sealed: toB64(sealed) })) } :
        { size: plain.length, lost, go: () => now.ws.send(plain) })) lost();
    });
  }

  /** Sends data on a name to the pages that listen to it, or to one of them: whether it went. It didn't while the page
   * has no connection, too much waits, or it is droppable and the ones before still wait. */
  send(name: string, data: Uint8Array, o: { to?: string | undefined; json?: boolean; droppable?: boolean } = {}): boolean {
    const now = this.#now;
    if (!now || now.ws.readyState !== WebSocket.OPEN || o.droppable && this.buffered > BEHIND) return false;
    const flags = (o.droppable ? DROPPABLE : 0) | (o.json ? AS_JSON : 0), head = header(flags, o.to ?? "", name);
    const key = this.#keyOf(name);
    if (data.length + (key ? 28 : 0) > DATA_LIMIT) throw new NamesError("limit", "a message has at most 5 MiB");
    if (!key) {
      const frame = joined(head, data);
      return this.#put(now, { size: frame.length, go: () => now.ws.send(frame) });
    }
    // It is bound to what the reader gets before it.
    return this.#put(now, { size: head.length + data.length + 28, key, plain: new Uint8Array(data),
      bound: header(o.to ? flags | ALONE : flags, this.me, name), go: sealed => now.ws.send(joined(head, sealed)) });
  }

  #put(now: Session, w: Write): boolean {
    if (!now.out.length && !w.key) {
      try {
        w.go(new Uint8Array());
        return true;
      } catch {
        return false; // a stream with too much waiting
      }
    }
    if (now.out.length >= MAX_WRITES || now.queued + w.size > MAX_QUEUED) return false;
    now.queued += w.size;
    now.out.push(w);
    if (now.out.length === 1) void this.#flush(now);
    return true;
  }

  async #flush(now: Session): Promise<void> {
    while (now.out.length) {
      const w = now.out[0]!;
      try {
        const sealed = w.key ? await seal(w.key, w.plain!, w.bound!) : new Uint8Array();
        if (w === now.out[0] && now.ws.readyState === WebSocket.OPEN) w.go(sealed);
      } catch {
        // Skip this one. Never send it unsealed, or stall those after it.
        w.lost?.();
      }
      if (w !== now.out[0]) return;
      now.out.shift();
      now.queued -= w.size;
    }
  }

  // ---- in

  // What has to be opened first holds back what came after it, and no more than that.
  #heard(now: Session, raw: unknown): void {
    if (this.#ended) return;
    const take = () => now !== this.#now ? undefined : raw instanceof ArrayBuffer ? this.#message(now, new Uint8Array(raw)) : this.#said(now, String(raw));
    let later: Promise<unknown> | undefined;
    if (now.behind) later = now.in.then(take);
    else if (!(later = take())) return;
    now.behind++;
    now.in = later.catch(() => undefined).then(() => { now.behind--; });
  }

  #message(now: Session, b: Uint8Array<ArrayBuffer>): Promise<void> | undefined {
    const end = HEAD + (b[HEAD - 1] ?? 0), flags = b[0] ?? 0;
    if (b.length < end) return;
    const m: Got = { name: decode(b.subarray(HEAD, end)), from: toB64(b.subarray(1, 1 + PAGE)), data: b.subarray(end),
      json: (flags & AS_JSON) !== 0, droppable: (flags & DROPPABLE) !== 0, alone: (flags & ALONE) !== 0 };
    let key: Key | undefined;
    try {
      key = this.#keyOf(m.name);
    } catch {
      return;
    }
    if (!key) {
      this.#hears.got(m);
      return;
    }
    return unseal(key, m.data, b.subarray(0, end)).then(data => { if (now === this.#now) this.#hears.got({ ...m, data }); });
  }

  #said(now: Session, text: string): Promise<void> | undefined {
    let d: Said;
    try {
      d = JSON.parse(text) as Said;
    } catch {
      return;
    }
    const asked = d.re === undefined ? undefined : this.#asked.get(d.re);
    if (d.re !== undefined) this.#asked.delete(d.re);
    const at = d.who ?? asked?.at ?? "";
    if (d.error !== undefined) {
      const why = new NamesError(d.error, d.message ?? "refused");
      if (asked) asked.failed(why);
      else if (d.re === undefined) this.#hears.refused(d.name ?? "", why);
      return;
    }
    const tell = (): void => {
      if (now !== this.#now) return;
      if (d.pages && (asked || this.#lists.has(at))) this.#lists.set(at, new Map(d.pages.map(p => [p.id, p])));
      const list = this.#lists.get(at);
      if (d.who !== undefined && list) {
        const page = d.page as Here | undefined, was = list.get(page?.id ?? d.gone ?? "");
        if (page?.connected && !was?.connected) list.delete(page.id); // it comes last, also when it was away
        if (page) list.set(page.id, page);
        else if (was) list.delete(was.id);
        this.#hears.who(at, list, page, was);
      } else if (asked) {
        if (d.pages && list) this.#hears.who(at, list);
        asked.done(d as Answer);
      }
    };
    const pages = d.pages ?? (d.who !== undefined && d.page ? [d.page as Here] : []);
    if (at[0] !== "~" || !pages.some(p => p.about !== undefined)) {
      tell();
      return;
    }
    return Promise.all(pages.map(async p => {
      try {
        const { sealed } = p.about as { sealed: string };
        p.about = JSON.parse(decode(await unseal(this.#keyOf(at)!, fromB64(sealed), aboutOf(at, p.id)))) as unknown;
      } catch {
        delete p.about;
      }
    })).then(tell);
  }

  /** Who is here in a namespace this page follows, once it has been told. */
  pages(at: string): Map<string, Here> | undefined {
    return this.#lists.get(at);
  }
}

// --------------------------------------------------------------- links ---

// Share through Home so a device can prove access even before opening
// the app for the first time. Only the root path reaches the page host.
export async function homeLink(page: URL, fields: string): Promise<string> {
  const root = /^\/apps\/[a-z0-9-]+\//.exec(location.pathname)?.[0];
  if (!controlled() || page.origin !== location.origin || page.username || page.password ||
      !root || !page.pathname.startsWith(root)) throw new NamesError("invalid", "Open this link from the same app.");
  const address = await fetch("/.webapps/home", { credentials: "omit", redirect: "error", cache: "no-store", mode: "same-origin" });
  const home = new URL(await address.text());
  if (!address.ok || home.protocol !== "https:" || !/^h[a-z2-7]{26}\./.test(home.hostname) ||
      home.host.slice(27) !== location.host.slice(27)) throw new NamesError("unavailable", "Open the app again from its home.");
  page.hash = "";
  return home.origin + "/#webapps.open=" + encodeURIComponent(page.href) + "&" + fields;
}

// The computer's own name for an app leads no other device to it.
function onComputer(host: string): boolean {
  return /\.localhost$/.test(host);
}

/** The links that open a page on another device. */
export interface Links {
  /** One for each way there is now, the one to prefer first. None while no other device reaches the app. */
  links: string[];
  /** Only while the person could let devices in as they scan, and doesn't yet: until then the links are for those they
   * paired. It has the shell ask them, as it does by itself the first time. */
  ask?: () => void;
}

const list = (v: unknown): { app?: unknown; home?: unknown; welcome?: unknown; seal?: unknown }[] => Array.isArray(v) ? v as [] : [];

/** Where other devices find this computer's app now. */
async function reachLinks(href: string): Promise<Links> {
  const page = new URL(href, location.href);
  if (page.origin !== location.origin) throw new NamesError("invalid", "Open this link from the same app.");
  const answer = await fetch("/.webapps/reach", { credentials: "omit", redirect: "error", cache: "no-store", mode: "same-origin" });
  if (!answer.ok) return { links: [] };
  const { ways, ask } = await answer.json() as { ways?: unknown; ask?: unknown };
  const links: string[] = [];
  for (const { app, home, welcome, seal } of list(ways)) {
    if (typeof app !== "string" || !/^https?:/.test(app)) continue;
    const there = new URL(page.pathname + page.search + page.hash, app);
    // The person lets devices in to this app as they scan: the link says so, through the hub to the page host's page (index.html).
    const invites = typeof welcome === "string" && welcome;
    if (typeof home !== "string" || !home) {
      // The front page opens with a token for its fragment: by its name it opens as any other page, and keeps its own.
      if (there.pathname.endsWith("/")) there.pathname += "index.html";
      if (invites) there.searchParams.set("webapps.welcome", welcome);
      if (typeof seal === "string" && seal) there.hash += `${there.hash && "&"}${SEAL}=${seal}`;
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
const askToJoin = (again: boolean): void => {
  // The shell's page on this computer, by any of its names, as in actions.ts. Nobody else is told.
  const above = location.ancestorOrigins?.[0];
  for (const host of ["127.0.0.1", "localhost", "[::1]"]) {
    const shell = "http://" + host + (location.port && ":" + location.port);
    if (above === undefined || above === shell) parent.postMessage({ type: JOINING, again }, shell);
  }
};

/** How often a page on the computer asks whether other devices reach it another way. */
const REACH = 3000;

/** Offers one of the app's own pages to other devices, as a phone's controls
 * for a screen: show is given the links to put in a code, drawn as the app likes,
 * now and whenever they change. How they reach it, directly, through the hub or
 * at a public address, is the shell's matter, and so is asking the person to let
 * them in. The page needs a fragment. What it returns stops it. */
export function offer(href: string, show: (links: Links) => void): () => void {
  let last: string | undefined;
  let stopped = false, asked = false;
  const here = onComputer(location.hostname);
  const look = async (): Promise<void> => {
    if (last !== undefined && document.hidden) return;
    // A page that a scan opened over HTTP has nothing that lets another device in: the computer's code does.
    const found = await (here ? reachLinks(href) : socketKey ? Promise.resolve<Links>({ links: [] }) : pageLink(new URL(href, location.href).href).then((link): Links => ({ links: [link] })))
      .catch((): Links => ({ links: [] }));
    const now = JSON.stringify([found.links, !!found.ask]);
    if (stopped || now === last) return;
    last = now;
    show(found);
    if (found.ask && !asked) askToJoin(false);
    asked ||= !!found.ask;
  };
  const answered = (e: MessageEvent<unknown>): void => {
    if (e.source === parent && (e.data as { type?: unknown } | null)?.type === JOINING) void look();
  };
  void look();
  const timer = here ? setInterval(() => void look(), REACH) : undefined;
  if (here) addEventListener("message", answered);
  return () => {
    stopped = true;
    clearInterval(timer);
    if (here) removeEventListener("message", answered);
  };
}

/** Route an app's own invitation through the receiving device's Home.
 * On the computer and at a public address a page keeps its original URL and join protocol. */
export async function pageLink(href: string): Promise<string> {
  if (!wrapped) return href;
  const page = new URL(href, location.href);
  const fragment = page.hash.slice(1);
  const params = new URLSearchParams(fragment);
  if (!fragment || params.has("token") || params.has("launch")) throw new NamesError("invalid", "Expected an app invitation.");
  return homeLink(page, "webapps.fragment=" + encodeURIComponent(fragment));
}
