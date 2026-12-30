// An app's names for pages in a test, in Node or a browser, answered as internal/names answers: who is here, invitations,
// and what is sent on a name. Nothing passes by itself but messages: later(seconds) is that much time.

const PAGE = 12, HEAD = PAGE + 2, DROPPABLE = 1, AS_JSON = 2, ALONE = 4;
const textOf = (bytes) => new TextDecoder().decode(bytes);
const numberOf = (bytes) => btoa(String.fromCharCode(...bytes)).replaceAll("+", "-").replaceAll("/", "_");
const bytesOf = (number) => Uint8Array.from(atob(number.replaceAll("-", "+").replaceAll("_", "/")), c => c.charCodeAt(0));
/** The number of the page with a key: the start of the key, where the program has that of its hash. */
export const pageOf = (key) => key.slice(0, 16);
const nobody = numberOf(new Uint8Array(PAGE));
/** Runs fn once what is under way has gone on. */
const next = globalThis.setImmediate ?? ((fn) => {
  const { port1, port2 } = new MessageChannel();
  port1.onmessage = () => { port1.close(); fn(); };
  port2.postMessage(0);
});
const under = (name, at) => name === at || name.startsWith(at + ".");

function takes(pattern, name) {
  if (pattern === name) return true;
  const p = pattern.split("."), n = name.split(".");
  if (n[0][0] === "~" && p[0] !== n[0]) return false;
  for (let i = 0; i < p.length; i++) {
    if (p[i] === ">") return n.length > i;
    if (i >= n.length || p[i] !== "*" && p[i] !== n[i]) return false;
  }
  return p.length === n.length;
}

class Refusal extends Error {
  constructor(code, message = code) { super(message); this.code = code; }
}

/** The names of one app, whose own pages have token. A page's WebSocket is of its socket class, and sockets has each one
 * made, in order. */
export function names({ token = "t0k3n" } = {}) {
  const pages = new Map(), lists = new Map(), invitations = new Map(), sockets = [];
  const hub = {
    sockets, invitations, WebSocket: Socket,
    /** Whether a new socket is refused. */
    away: false,
    /** Whether what pages ask waits. Set to false, it is answered. */
    set slow(on) { waits = on; if (!on) for (const go of waiting.splice(0)) go(); },
    /** Every place away for over so many seconds goes, and every invitation unused for two minutes. */
    later(seconds) {
      now += seconds;
      for (const l of lists.values()) for (const p of [...l.places.values()]) if (!p.ws && now - p.since > p.keep) remove(l, p);
      for (const [invite, i] of [...invitations]) if (!sockets.some(ws => ws.in.has(invite)) && now - i.empty > 120) invitations.delete(invite);
    },
    /** Who is here in a namespace. */
    here: (at) => [...lists.get(at)?.places.values() ?? []].map(view),
  };
  let now = 0, waits = false;
  const waiting = [];

  const listAt = (at) => lists.get(at) ?? lists.set(at, { at, places: new Map(), follow: new Set() }).get(at);
  const view = ({ id, n, ws, again, about }) => ({ id, n, connected: !!ws || again, ...about === undefined ? {} : { about } });
  const told = (l, said) => { for (const ws of l.follow) ws.tell({ who: l.at, ...said }); };
  const remove = (l, p) => {
    if (l.places.delete(p.id)) told(l, { gone: p.id });
  };
  const goes = (p, l) => {
    p.ws = null;
    p.since = now;
    if (!p.keep) remove(l, p);
    else told(l, { page: view(p) });
  };

  const asks = {
    page(ws, { key, token: has, new: loaded }) {
      const id = pageOf(key), old = pages.get(id);
      if (old && old !== ws) old.cut(4001, "connected again", !loaded);
      pages.set(id, ws);
      ws.id = id;
      ws.own = has === token;
      return { page: id, own: ws.own };
    },
    listen(ws, { names, off }) {
      if (!off) for (const name of names) allowed(ws, name);
      for (const name of names) if (off) ws.names.delete(name); else ws.names.add(name);
    },
    here(ws, { at, about, keep = 0, max, off }) {
      allowed(ws, at);
      const l = listAt(at), was = l.places.get(ws.id);
      if (off) return void (was && remove(l, was));
      if (!was && max && l.places.size >= max) throw new Refusal("full");
      const p = was ?? { id: ws.id, n: 1 };
      while (!was && [...l.places.values()].some(x => x.n === p.n)) p.n++;
      if (!p.ws && !p.again) l.places.delete(ws.id); // it comes last, also when it was away
      l.places.set(ws.id, p);
      Object.assign(p, { ws, again: false, about, keep });
      ws.after(() => told(l, { page: view(p) }));
      return { n: p.n, of: l.places.size };
    },
    who(ws, { at, off }) {
      allowed(ws, at);
      const l = listAt(at);
      if (off) return void l.follow.delete(ws);
      ws.after(() => l.follow.add(ws));
      return { pages: [...l.places.values()].map(view) };
    },
    invite(ws, { at, invite, off }) {
      if (!owns(ws, at)) throw new Refusal("forbidden");
      if (off) return void ws.out(invite);
      invitations.set(invite, { at });
      ws.in.add(invite);
    },
    enter(ws, { at, invite }) {
      if (invitations.get(invite)?.at !== at) throw new Refusal("gone");
      ws.in.add(invite);
    },
    time: () => ({ time: Date.now() }),
  };

  const owns = (ws, name) => name[0] === "~" ? under(name, "~" + ws.id) : ws.own;
  function allowed(ws, name) {
    if (!ws.id) throw new Refusal("invalid", "a page says who it is first");
    if (!owns(ws, name) && ![...ws.in].some(invite => under(name, invitations.get(invite)?.at)))
      throw new Refusal("forbidden", "this page isn't invited to " + name);
  }

  /** A page's connection: all it sent, what it asked for and which messages, in order. */
  function Socket(url, protocol) {
    Object.assign(this, { url, protocol, readyState: 0, bufferedAmount: 0, raw: [], asked: [], sent: [], id: "", own: false,
      names: new Set(), in: new Set(), then: [], waiter: null });
    sockets.push(this);
    const refused = hub.away;
    next(() => {
      if (this.readyState) return;
      if (refused) this.cut();
      else {
        this.readyState = 1;
        this.onopen?.();
      }
    });
  }
  Object.assign(Socket, { CONNECTING: 0, OPEN: 1, CLOSING: 2, CLOSED: 3 });
  Object.assign(Socket.prototype, {
    send(data) {
      this.raw.push(typeof data === "string" ? data : data.slice());
      if (typeof data === "string") {
        const a = JSON.parse(data);
        this.asked.push(a);
        if (waits) waiting.push(() => this.answer(a));
        else this.answer(a);
      } else {
        const end = HEAD + data[HEAD - 1], to = numberOf(data.subarray(1, HEAD - 1)), name = textOf(data.subarray(HEAD, end));
        this.sent.push({ name, to: to === nobody ? "" : to, json: !!(data[0] & AS_JSON), droppable: !!(data[0] & DROPPABLE), data: data.slice(end) });
        this.pass(name, to, data);
      }
      this.waiter?.();
    },
    answer(a) {
      if (this.readyState !== 1) return;
      try {
        this.tell({ re: a.id, ...asks[a.do](this, a) });
      } catch (err) {
        if (!(err instanceof Refusal)) throw err;
        this.tell({ re: a.id, error: err.code, message: err.message });
      }
      for (const go of this.then.splice(0)) go();
    },
    after(go) { this.then.push(go); },
    pass(name, to, data) {
      try {
        allowed(this, name);
      } catch (err) {
        return this.tell({ error: err.code, name, message: err.message });
      }
      const out = data.slice();
      if (to !== nobody) out[0] |= ALONE;
      out.set(bytesOf(this.id), 1);
      for (const ws of sockets) {
        const heard = ws.readyState === 1 && [...ws.names].some(p => takes(p, name));
        if (heard && (to === nobody ? ws !== this : ws.id === to && pages.get(to) === ws)) ws.tell(out);
      }
    },
    /** Says something to the page, as itself: an object as text, or a message's bytes. */
    tell(said) {
      const data = ArrayBuffer.isView(said) ? said.slice().buffer : JSON.stringify(said);
      next(() => { if (this.readyState === 1) this.onmessage?.({ data }); });
    },
    /** It no longer gives an invitation, or is in by it. */
    out(invite) { if (this.in.delete(invite) && invitations.has(invite)) invitations.get(invite).empty = now; },
    /** The page's end closes it. */
    close(code = 1000) { next(() => this.cut(code)); this.gone(); this.readyState = 2; },
    /** It is gone, and the page hears so. */
    cut(code = 1006, reason = "", again = false) {
      if (this.readyState === 3) return;
      this.gone(again);
      this.readyState = 3;
      this.onclose?.({ code, reason });
    },
    gone(again) {
      for (const l of lists.values()) {
        l.follow.delete(this);
        for (const p of [...l.places.values()]) if (p.ws === this) if (again) Object.assign(p, { ws: null, again, since: now }); else goes(p, l);
      }
      this.names.clear();
      for (const invite of this.in) this.out(invite);
      if (pages.get(this.id) === this) pages.delete(this.id);
    },
    /** Resolves once the page has sent so many messages in all. */
    async messages(n) {
      while (this.sent.length < n) await new Promise(resolve => { this.waiter = resolve; });
      this.waiter = null;
      return this.sent;
    },
  });
  return hub;
}
