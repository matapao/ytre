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

export interface Frame {
  flags: number;
  bytes: Uint8Array;
}

function invalid(): never { throw new Error("invalid wire frame"); }

function check({ flags, bytes }: Frame): void {
  if (!(bytes instanceof Uint8Array)) invalid();
  switch (flags) {
    case Data: case Droppable:
      if (bytes.length > Window) invalid();
      return;
    case End:
      if (bytes.length) invalid();
      return;
    case WireError:
      if (!bytes.length || bytes.length > 256) invalid();
      new TextDecoder("utf-8", { fatal: true }).decode(bytes);
      return;
    default: invalid();
  }
}

function cost(f: Frame): number {
  return f.flags === End || f.flags === WireError ? 0 : Math.max(1024, f.bytes.length);
}

function uint(n: number): number[] {
  const out = [];
  while (n >= 128) {
    out.push((n & 127) | 128);
    n >>>= 7;
  }
  out.push(n);
  return out;
}

function encode(id: number, { flags, bytes }: Frame): Uint8Array<ArrayBuffer> {
  const header = [...uint(id), flags, ...uint(bytes.length)];
  const message = new Uint8Array(header.length + bytes.length);
  message.set(header);
  message.set(bytes, header.length);
  return message;
}

function decode(data: unknown) {
  if (!(data instanceof ArrayBuffer) || data.byteLength > Window + 9) invalid();
  const b = new Uint8Array(data);
  let i = 0;
  function number(): number {
    let n = 0;
    for (let shift = 0; shift <= 28; shift += 7) {
      const v = b[i++];
      if (v === undefined || (shift && v === 0) || (shift === 28 && v > 15)) invalid();
      n += (v & 127) * 2 ** shift;
      if (v < 128) return n;
    }
    return invalid();
  }

  const id = number();
  const flags = b[i++]!;
  const size = number();
  if (size !== b.length - i) invalid();
  if (flags === Credit) {
    const credit = number();
    if (!credit || i !== b.length) invalid();
    return { id, credit };
  }
  const frame = { flags, bytes: b.subarray(i) };
  check(frame);
  return { id, frame };
}

class Stream {
  readonly incoming: Frame[] = [];
  readonly outgoing: Frame[] = [];
  received = 0;
  queued = 0;
  sent = 0;
  grant = 0;
  readEnd = false;
  writeEnd = false;
  preferData = false;
  gone = false;
  wake?: () => void;

  // Alternate credit and data if both are pending on this wire.
  next(): Frame | undefined {
    const first = this.outgoing[0];
    const ready = first && this.sent + cost(first) <= Window;
    if (this.grant && (!this.preferData || !ready)) {
      const bytes = new Uint8Array(uint(this.grant));
      this.received -= this.grant;
      this.grant = 0;
      this.preferData = true;
      return { flags: Credit, bytes };
    }
    if (!ready) return;
    this.outgoing.shift();
    this.queued -= cost(first);
    this.sent += cost(first);
    this.preferData = false;
    return first;
  }
}

export class Wires {
  readonly #socket: WebSocket | PageStream;
  readonly #streams = new Map<number, Stream>();
  #ids: number[];
  /** What waits to hear whether its names were added, in the order asked. */
  readonly #adding: { ids: number[]; settle: (added: boolean) => void }[] = [];
  #last = 0;
  #next = 0;
  #scheduled = false;
  #returning: ReturnType<typeof setTimeout> | undefined;
  #closed = false;
  #why = "wire closed";

  constructor(socket: WebSocket | PageStream, ids: readonly number[]) {
    const stream = socket instanceof PageStream;
    if (socket.readyState !== WebSocket.OPEN || !stream && socket.protocol !== protocol) invalid();
    for (const id of ids) {
      if (!Number.isInteger(id) || id < 1 || id > 0xffffffff || this.#streams.has(id)) invalid();
      this.#streams.set(id, new Stream());
    }
    this.#ids = [...this.#streams.keys()];
    this.#last = Math.max(0, ...this.#ids);
    this.#socket = socket;
    if (!stream) {
      socket.binaryType = "arraybuffer";
      socket.onerror = () => this.close();
    }
    socket.onclose = ({ reason }: CloseEvent) => {
      if (reason && !this.#closed) this.#why += ": " + reason;
      this.close();
    };
    socket.onmessage = ({ data }: MessageEvent) => {
      if (this.#closed) return;
      try {
        if (typeof data === "string") return this.#added(data);
        const { id, credit, frame } = decode(data);
        // What was on its way as the page let the name go.
        if (id <= this.#last && !this.#streams.has(id) && !this.#adding.some(a => a.ids.includes(id))) return;
        const s = this.#stream(id);
        if (credit !== undefined) {
          if (credit > s.sent) invalid();
          s.sent -= credit;
          this.#schedule();
          return;
        }
        if (s.readEnd || s.received + cost(frame) > Window) invalid();
        s.received += cost(frame);
        s.readEnd = frame.flags === End || frame.flags === WireError;
        s.incoming.push(frame);
        s.wake?.();
      } catch {
        this.close();
      }
    };
  }

  #stream(id: number): Stream {
    return this.#streams.get(id) ?? invalid();
  }

  #added(answer: string): void {
    const asked = this.#adding.shift();
    if (!asked || answer !== "ok" && answer !== "no") invalid();
    if (answer === "ok") {
      for (const id of asked.ids) this.#streams.set(id, new Stream());
      this.#ids = [...this.#streams.keys()];
    }
    asked.settle(answer === "ok");
  }

  /** Listen and send to more names, all or none, while the others go on. Gives
   * their ids in order. What is sent to a name before it is added isn't had. */
  async add(names: readonly (string | Binding)[]): Promise<number[]> {
    const add = asked(names);
    if (this.#closed || this.#socket.readyState !== WebSocket.OPEN) throw new Error(this.#why);
    this.#socket.send(JSON.stringify({ add }));
    // Both ends count the ids alike, also of names that are refused.
    const ids = add.map(() => ++this.#last);
    const added = await new Promise<boolean>(settle => { this.#adding.push({ ids, settle }); });
    if (!added) throw new Error(this.#closed ? this.#why : "wire binding failed");
    return ids;
  }

  /** Let names go, while the others go on. What came and wasn't read is
   * dropped, and so is what waits to be sent. The last is left with close. */
  remove(...ids: number[]): void {
    const gone = new Set(ids);
    for (const id of gone) this.#stream(id);
    if (!gone.size) return;
    if (this.#closed || this.#socket.readyState !== WebSocket.OPEN) throw new Error(this.#why);
    if (gone.size === this.#streams.size) throw new Error("close the wires to let the last name go");
    this.#flush();
    if (this.#closed) throw new Error(this.#why);
    this.#socket.send(JSON.stringify({ remove: [...gone] }));
    for (const id of gone) {
      const s = this.#stream(id);
      this.#streams.delete(id);
      s.incoming.length = s.outgoing.length = 0;
      s.gone = true;
      s.wake?.();
    }
    this.#ids = [...this.#streams.keys()];
    this.#next = 0;
  }

  /** False means the queue is full. A terminal frame always fits. */
  send(id: number, bytes: Uint8Array, flags = Data): boolean {
    const s = this.#stream(id);
    if (this.#closed || this.#socket.readyState !== WebSocket.OPEN || s.writeEnd) throw new Error(this.#why);
    const f = { flags, bytes };
    check(f);
    const last = s.outgoing[s.outgoing.length - 1];
    const replace = flags === Droppable && last?.flags === Droppable;
    const extra = cost(f) - (replace ? cost(last) : 0);
    if (s.queued + extra > Window) return false;
    f.bytes = new Uint8Array(bytes);
    s.queued += extra;
    if (replace) s.outgoing.pop();
    s.outgoing.push(f);
    s.writeEnd = flags === End || flags === WireError;
    this.#schedule();
    return true;
  }

  /** One pending read per wire. End and WireError follow all prior data. */
  async read(id: number): Promise<Frame> {
    const s = this.#stream(id);
    if (s.wake) throw new Error("read already pending");
    if (!s.incoming.length && !s.readEnd && !this.#closed) {
      await new Promise<void>(resolve => { s.wake = resolve; });
      delete s.wake;
    }
    const f = s.incoming.shift();
    if (!f) throw new Error(s.gone ? "wire removed" : this.#why);
    s.grant += cost(f);
    if (s.grant >= Enough) this.#schedule();
    else if (s.grant) this.#returning ??= setTimeout(() => this.#schedule(), Soon);
    return f;
  }

  /** True once either end has closed it. Connect again for another. */
  get closed(): boolean { return this.#closed; }

  /** Close every wire, cancelling unsent data and releasing the bindings. */
  close(): void {
    if (this.#closed) return;
    this.#closed = true;
    clearTimeout(this.#returning);
    for (const s of this.#streams.values()) {
      s.outgoing.length = 0;
      s.wake?.();
    }
    for (const { settle } of this.#adding.splice(0)) settle(false);
    this.#socket.close(1000);
  }

  #schedule(): void {
    if (this.#scheduled || this.#closed) return;
    this.#scheduled = true;
    queueMicrotask(() => this.#flush());
  }

  #flush(): void {
    clearTimeout(this.#returning);
    this.#returning = undefined;
    if (this.#closed) return;
    if (this.#socket.readyState !== WebSocket.OPEN) return this.close();
    let idle = 0;
    while (idle < this.#ids.length) {
      // WebSocket has no drain event. Bound its buffer across all wires.
      if (this.#socket.bufferedAmount >= Window) {
        setTimeout(() => this.#flush(), 16);
        return;
      }
      const id = this.#ids[this.#next]!;
      this.#next = (this.#next + 1) % this.#ids.length;
      const f = this.#stream(id).next();
      if (!f) {
        idle++;
        continue;
      }
      try {
        this.#socket.send(encode(id, f));
      } catch {
        this.close();
        return;
      }
      idle = 0;
    }
    this.#scheduled = false;
  }
}

/** The local name, optionally exported, or backed by another app's resource. */
export interface Binding {
  name: string;
  export?: boolean;
  from?: string;
  resource?: string;
}

type Name = string | Binding;

function asked(names: readonly Name[]): Binding[] {
  if (!Array.isArray(names) || !names.length) invalid();
  return names.map(n => typeof n === "string" ? { name: n } : n);
}

/** Bind in order. The first name gets id 1, the next id 2. The same names meet on every device that has the app open.
 * token is the one in the page's address, or "" where a link opened the page on a paired device: the app's own names
 * alone, none exported or another app's. */
export async function connect(token: string, names: readonly Name[]): Promise<Wires> {
  const wrapped = wrappedPage();
  if (location.protocol !== "https:" &&
    (location.protocol !== "http:" || !/^([a-z0-9][a-z0-9-]{0,62}\.)+localhost(:\d+)?$/.test(location.host))) {
    throw new Error("wires need an app's own origin");
  }
  const url = new URL(PATH, location.origin);
  url.protocol = location.protocol === "https:" ? "wss:" : "ws:";
  if (typeof token !== "string") invalid();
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
    if (!(socket instanceof PageStream)) socket.onerror = fail;
    socket.onclose = fail;
    socket.onopen = () => {
      if (!(socket instanceof PageStream) && (socket.protocol !== protocol || socket.url !== url.href)) return fail();
      socket.onmessage = ({ data }: MessageEvent) => {
        if (data !== "ok" || socket.readyState !== WebSocket.OPEN) return fail();
        resolve(new Wires(socket, ids));
      };
      try { socket.send(binding); } catch { fail(); }
    };
  });
}

function silence(socket: WebSocket | PageStream): void {
  const none = () => undefined;
  if (!(socket instanceof PageStream)) socket.onerror = none;
  socket.onopen = socket.onclose = socket.onmessage = none;
}
