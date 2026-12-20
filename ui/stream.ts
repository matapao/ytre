// A page's connection where its worker encrypts fetches and so can't open a
// WebSocket: one streamed GET and ordered POSTs, used as a WebSocket is
// (internal/stream). The rooms' and operations' clients share it.

/** Bytes waiting to go, past which writes are refused. */
const MAX_WRITES = 2048;
const MAX_QUEUED = 16 << 20;

/** Makes the error a client throws: its code for why, and its words. */
export type Failure = (code: string, message: string) => Error;

const encode = (text: string): Uint8Array<ArrayBuffer> => new TextEncoder().encode(text);
const decode = (bytes: Uint8Array): string => new TextDecoder().decode(bytes);

// A WebSocket bypasses the browser's encrypted channel. A page served by
// the worker uses fetch in both directions and cannot fall back on reconnect.
export function controlled(): boolean {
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

const FRAME_LIMIT = 5 << 20;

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
