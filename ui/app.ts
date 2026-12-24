// What most apps use of WebApps, in one import:
// `import { load, save, room } from "/.webapps/app.js"`. The app's document and
// folders, the outside addresses its app.json names, and a room that joins this
// page with the pages it invites. It is made of what the shell and the other
// modules have, and it knows no app.

import { qrImage } from "./qr.js";
import { connect, offer, type Member as RoomsMember, type Rooms } from "./rooms.js";

// The codes an app can tell errors by: unavailable (this page has no token, or
// the computer doesn't answer), refused (WebApps said no, and its words why),
// limit (too large) and invalid.
const fail = (code: string, message: string): Error => Object.assign(new Error(message), { code });
const pause = (ms: number): Promise<void> => new Promise(r => setTimeout(r, ms));

// What this module keeps in the browser is an aid. One that keeps nothing
// loses what a page loaded again would have found.
type Store = () => Storage;
const tab: Store = () => sessionStorage, browser: Store = () => localStorage;

function kept<T>(store: Store, key: string): T | null {
  try {
    return JSON.parse(store().getItem(key) ?? "null") as T | null;
  } catch {
    return null;
  }
}

function keep(store: Store, key: string, value: unknown): void {
  try {
    store().setItem(key, JSON.stringify(value));
  } catch {
    // Off, or full.
  }
}

/** Calls each fn with what it is given. One that fails is reported, and stops no other. */
function tellAll<T>(fns: Iterable<(v: T) => void>, given: () => T): void {
  for (const fn of [...fns]) {
    try {
      fn(given());
    } catch (err) {
      setTimeout(() => { throw err; }, 0);
    }
  }
}

// ------------------------------------------------------------ requests ---

// An invitation, in the fragment of the page it opens: room, invite and key. It is read as the page loads, before a
// router can write its own there.
const JOIN = "webapps.join";
interface Invitation { room: string; invite: string; key: string }

function invited(): Invitation | null {
  const field = new URLSearchParams(location.hash.slice(1)).get(JOIN);
  if (field === null) return null;
  const [room = "", invite = "", key = ""] = field.split(".");
  return { room, invite, key };
}
let asked = invited();
addEventListener("hashchange", () => { asked = invited() ?? asked; });

const APP = /^\/apps\/([a-z0-9-]+)\//.exec(location.pathname)?.[1] ?? "";

// Only index.html is opened with the app's token. The tab keeps it for the
// app's other pages. A page at a public name, or opened by an invitation, has none.
const TOKEN = "webapps.token";
const given = new URLSearchParams(location.hash.slice(1)).get("token");
if (given && !asked) keep(tab, TOKEN, given);
const token = asked ? "" : given || kept<string>(tab, TOKEN) || "";

/** Asks this app's own origin for path as fetch does, with the app's token. */
export async function request(path: string, init: RequestInit = {}): Promise<Response> {
  const url = new URL(path, location.href);
  if (url.origin !== location.origin) throw fail("invalid", "A request goes to the app's own origin.");
  if (!token) throw fail("unavailable", "This page has no token: it is at a public address, or an invitation opened it.");
  const headers = new Headers(init.headers);
  headers.set("Authorization", "Bearer " + token);
  try {
    return await fetch(url.href, { redirect: "error", ...init, headers });
  } catch (err) {
    if (init.signal?.aborted) throw err;
    throw fail("unavailable", "The computer doesn't answer.");
  }
}

const OWN = "X-Webapps-Shell"; // on a refusal that is not the outside address's

async function refusal(r: Response): Promise<Error> {
  const text = await r.text().catch(() => "");
  let why = text.trim();
  try {
    why = String((JSON.parse(text) as { error?: unknown }).error ?? why);
  } catch {
    // Words as they are.
  }
  // 401 is a device that lost its access. 502 to 504 come from what is between it and the computer, unless marked as
  // the shell's own, which couldn't reach an outside address.
  const away = r.status === 401 || r.status >= 502 && !r.headers.has(OWN);
  return fail(r.status === 413 ? "limit" : away ? "unavailable" : "refused", why || `${r.status} ${r.statusText}`);
}

/** What an answer has. The connection can break halfway. */
function body<T>(got: Promise<T>): Promise<T> {
  return got.catch(() => { throw fail("unavailable", "The computer doesn't answer."); });
}

/** An answer that is one of the good ones, or also. */
async function ask(path: string, init?: RequestInit, also?: number): Promise<Response> {
  const r = await request(path, init);
  if (r.ok || r.status === also) return r;
  throw await refusal(r);
}

/** Asks for an outside address by its name in app.json, and is the service's
 * answer. Its Authorization is the page's to give. */
export async function outside(name: string, init: RequestInit = {}): Promise<Response> {
  const headers = new Headers(init.headers), theirs = headers.get("Authorization");
  if (theirs !== null) headers.set("X-Authorization", theirs);
  const r = await request(`/shell/apps/${APP}/https/${encodeURIComponent(name)}`,
    { ...init, headers, method: init.method ?? (init.body == null ? "GET" : "POST") });
  if (r.headers.get(OWN) === "refused") throw await refusal(r);
  return r;
}

// ------------------------------------------------------------- folders ---

/** What is in a folder. */
export interface Entry { name: string; directory: boolean }

/** A folder of the app's files. It is there from the first write. */
export interface Folder {
  /** What is in path, the folder itself without one: nothing where nothing is. */
  list(path?: string): Promise<Entry[]>;
  /** The file, or null where none is. */
  read(path: string): Promise<Blob | null>;
  /** Saves data as the file, over one that is there, and makes the folders in its path. */
  write(path: string, data: Exclude<BodyInit, ReadableStream>): Promise<void>;
  /** Deletes the folder and all in it. */
  remove(): Promise<void>;
}

const MAX_FILE = 512 << 20;

export function folder(name: string): Folder {
  const base = `/shell/folders/${APP}/${encodeURIComponent(name)}`;
  const at = (op: string, path: string) => `${base}?op=${op}&path=${encodeURIComponent(path)}`;
  return {
    async list(path = "") {
      const r = await ask(at("list", path), {}, 404);
      return r.ok ? await body(r.json() as Promise<Entry[]>) : [];
    },
    async read(path) {
      const r = await ask(at("read", path), {}, 404);
      return r.ok ? body(r.blob()) : null;
    },
    async write(path, data) {
      const size = data instanceof Blob ? data.size : typeof data === "string" ? data.length : (data as { byteLength?: number }).byteLength ?? 0;
      if (size > MAX_FILE) throw fail("limit", "A file has at most 512 MiB.");
      await ask(at("write", path), { method: "POST", body: data });
    },
    async remove() {
      await ask(base, { method: "DELETE" }, 404);
    },
  };
}

// ------------------------------------------------------------ document ---

// The document as its text, and its revision. Where the page has no token it is
// this browser's own, whose text is its revision.
interface Version { text: string; tag: string }

const DOCUMENT = "webapps.document";
const KEPT = "webapps-kept-"; // what keep-worker.ts calls the files of an app that this device keeps
const documentPath = `/shell/apps/${APP}/state`;
let latest: Version | undefined; // as last read or saved here, which the next save goes over

const documentOf = (v: Version): unknown => JSON.parse(v.text) as unknown ?? {};

/** Whether this is an app that the device keeps, opened while the computer is away. It has no token either, and a
 * document saved in this browser would never reach the computer. */
async function keptAway(): Promise<boolean> {
  if (asked || typeof caches === "undefined") return false;
  return (await caches.keys().catch(() => [])).some(name => name.startsWith(KEPT));
}

async function read(): Promise<Version> {
  if (token) {
    const r = await ask(documentPath);
    return { text: await body(r.text()), tag: r.headers.get("ETag") ?? "" };
  }
  if (await keptAway()) throw fail("unavailable", "The computer doesn't answer.");
  let text: string | null = null;
  try {
    text = localStorage.getItem(DOCUMENT);
  } catch {
    // This browser keeps nothing here.
  }
  return { text: text ?? "null", tag: text ?? "" };
}

/** Saves text over the revision tag names: the new one, or null when that is no longer the document's. */
async function write(text: string, tag: string): Promise<Version | null> {
  if (!token) {
    try {
      if ((localStorage.getItem(DOCUMENT) ?? "") !== tag) return null;
      localStorage.setItem(DOCUMENT, text);
    } catch {
      throw fail("limit", "This browser has no room for the document.");
    }
    return { text, tag: text };
  }
  const r = await ask(documentPath,
    { method: "PUT", body: text, headers: { "Content-Type": "application/json", "If-Match": tag } }, 412);
  return r.ok ? { text, tag: r.headers.get("ETag") ?? "" } : null;
}

/** The app's saved document: {} before the first save. */
export async function load(): Promise<unknown> {
  return documentOf(await read());
}

/** What a document becomes: a value, or a function that either gives it or changes the document it gets. */
export type Next = unknown;

interface Save { next: Next; done: (document: unknown) => void; failed: (err: unknown) => void }
let saves: Save[] = [];
let saving = false;

/** Saves the app's document, and is what was saved. A function is given the
 * document as it is now, and again when another page saved meanwhile, so what
 * the other one changed stays. */
export function save(next: Next): Promise<unknown> {
  return new Promise((done, failed) => {
    saves.push({ next, done, failed });
    if (!saving) void saveAll();
  });
}

// One request at a time carries everything asked for since the one before, in
// order: a page that saves faster than the computer answers fills nothing up.
async function saveAll(): Promise<void> {
  saving = true;
  while (saves.length) {
    let batch = saves;
    saves = [];
    try {
      for (;;) {
        const now = latest ?? await read();
        const good: Save[] = [];
        let text = now.text;
        for (const s of batch) {
          try {
            text = await change(s.next, text);
            good.push(s);
          } catch (err) {
            s.failed(err);
          }
        }
        batch = good;
        if (!batch.length) break;
        const before = told;
        latest = await write(text, now.tag) ?? undefined;
        if (latest) {
          for (const s of batch) s.done(documentOf(latest));
          // One told of meanwhile may be newer than this page's.
          if (told === before) announce(latest);
          else void look();
          break;
        }
      }
    } catch (err) {
      latest = undefined;
      for (const s of batch) s.failed(err);
    }
  }
  saving = false; // with nothing between: who heard of its save asks for the next right after
}

const MAX_DOCUMENT = 64 << 20;

async function change(next: Next, text: string): Promise<string> {
  let made = next;
  if (typeof next === "function") {
    const now = JSON.parse(text) as unknown ?? {}, before = JSON.stringify(now);
    made = await (next as (now: unknown) => unknown)(now);
    if (made === undefined) made = now;
    // As in save(d => d.best = 7), where 7 would be all that is left.
    else if (made !== now && JSON.stringify(now) !== before)
      throw fail("invalid", "The function changed the document and returned something else. Do one of them.");
  }
  const out = JSON.stringify(made) as string | undefined;
  if (out === undefined) throw fail("invalid", "The document is JSON.");
  if (out.length * 3 > MAX_DOCUMENT && encode(out).length > MAX_DOCUMENT) throw fail("limit", "The document has at most 64 MiB.");
  return out;
}

const followers = new Set<(document: unknown) => void>();
let known: Version | undefined; // as the followers last had it
let told = 0; // how many times they were told
let following = false, looking = false, again = false;

/** Calls fn with the app's document, and with each change to it from any page,
 * this one too. What it returns stops that. */
export function follow(fn: (document: any) => void): () => void {
  followers.add(fn);
  if (!following) {
    following = true;
    void listen();
    void look();
  } else if (known) {
    void Promise.resolve().then(() => { if (known && followers.has(fn)) tellAll([fn], () => documentOf(known!)); });
  }
  return () => { followers.delete(fn); };
}

function announce(v: Version): void {
  if (!following || known?.tag === v.tag) return;
  known = v;
  told++;
  tellAll(followers, () => documentOf(v));
}

// Reads the document until nothing was told meanwhile: an older one is never told after a newer.
async function look(): Promise<void> {
  again = true;
  if (looking) return;
  looking = true;
  while (again) {
    again = false;
    const before = told;
    try {
      const v = await read();
      if (told !== before) again = true;
      else announce(v);
    } catch {
      await pause(2000);
      again = followers.size > 0;
    }
  }
  looking = false;
}

async function listen(): Promise<void> {
  if (!token) {
    // Another window of this browser saved.
    addEventListener("storage", e => { if (e.key === DOCUMENT || e.key === null) void look(); });
    return;
  }
  // It isn't at a public address, so this module can't have it as a part. A browser keeps to a failure under its name.
  let operations: typeof import("./operations.js") | undefined;
  for (let n = 0; !operations; n++) {
    try {
      operations = await import("./operations.js" + (n ? "?again=" + n : "")) as typeof import("./operations.js");
    } catch {
      await pause(Math.min(10_000, 1000 * 2 ** n));
      void look();
    }
  }
  const hear = (e: { subject: string; data: unknown }) => {
    if (e.subject === "document" && (e.data as { etag?: unknown } | null)?.etag !== known?.tag) void look();
  };
  try {
    operations.follow(hear);
  } catch {
    operations.use(token); // this page's address has none
    operations.follow(hear);
  }
}

// ---------------------------------------------------------------- room ---

const PLACE = "webapps.place";
const MOST = 100; // of an app's 128 connections, so that a host that is loaded again and those who wait get one
const PLACES = 252; // the rooms take 253, the host among them, and keep those who are away too
const GRACE = 20 * 60; // seconds a page's place is kept: as long as its room is with nobody there
const AWAY = 30_000; // a guest away this long gives its number to one who waits
const ANSWER = 4000; // how long a connection may take to answer once the page is shown again
const MAX_STATE = 4 << 10;
const MAX_MESSAGE = 4 << 20;
const MAX_COPIES = 24 << 20; // of one message to everyone, of the 32 MiB that may wait in all of an app's rooms
const MAX_TEXT = 64 << 10; // JSON past this goes as bytes
const BYTES = 0, JSON_BYTES = 1; // the channels of what goes as bytes

export interface Member {
  /** 0 is the host. A guest has the lowest from 1 that was free. */
  readonly n: number;
  /** Whether what is sent reaches it now. */
  readonly connected: boolean;
  /** What its page last gave as its state. null before that. */
  readonly state: any;
}

export interface Message {
  from: number;
  /** JSON, or a Uint8Array. */
  data: any;
}

/** connecting; open; full: a guest waits for a place; ended: left, or the invitation no longer works. */
export type Status = "connecting" | "open" | "full" | "ended";

export interface Room {
  readonly status: Status;
  readonly host: Member;
  /** Those with a place, by number. One that went away stays until its place is given to another or is no longer kept. */
  readonly guests: readonly Member[];
  /** This page. null while it is a guest without a place. */
  readonly you: Member | null;
  /** This page's state, whole, for all in the room, also those who come later. */
  state(data: unknown): void;
  /** Sends JSON or bytes to everyone else, or to one member by its number: whether it went. A droppable one is left out for
   * those who are behind. */
  send(data: unknown, o?: { to?: number; droppable?: boolean }): boolean;
  /** Calls fn when anything above changed, other than by this page's own state, or with each message. What it returns stops that. */
  on(type: "change", fn: () => void): () => void;
  on(type: "message", fn: (m: Message) => void): () => void;
  /** Calls show with the link that opens page on another device as a guest here, and a picture of it to scan: now, and
   * whenever they change. Both are "" while no other device reaches the app. What it returns ends it. */
  invite(page: string, show: (link: string, picture: string) => void): () => void;
  /** Leaves for good. When the host does, the room ends. */
  leave(): void;
}

/** A page's place in a room, which takes it back. A host's has the room's owner. */
interface Place extends Invitation { resume: string; owner?: string }
/** A member's state in the rooms. The host gives each guest its number: seats[n - 1] is the guest's in the rooms. */
interface Told { data: unknown; seats?: number[]; waiting?: number[] }
type Person = { -readonly [K in keyof Member]: Member[K] };

const encode = (text: string): Uint8Array => new TextEncoder().encode(text);
const codeOf = (err: unknown): string => String((err as { code?: unknown } | null)?.code ?? "");
/** The answers that say a place or an invitation is over, and not that the room can't be reached now. */
const over = (err: unknown): boolean => ["gone", "expired", "forbidden", "invalid"].includes(codeOf(err));

/** Holds name for this page: what lets it go, or null while another page that is shown holds it. */
function hold(name: string): Promise<(() => void) | null> {
  const locks = navigator.locks as LockManager | undefined;
  if (!locks) return Promise.resolve(() => {});
  return new Promise(resolve => {
    locks.request(name, { ifAvailable: true }, lock => {
      if (!lock) return resolve(null);
      return new Promise<void>(release => resolve(release));
    }).catch(() => resolve(() => {}));
  });
}

/** Resolves once the page is shown. */
function shown(): Promise<void> {
  return new Promise(resolve => {
    const see = () => {
      if (document.hidden) return;
      document.removeEventListener("visibilitychange", see);
      resolve();
    };
    document.addEventListener("visibilitychange", see);
    see();
  });
}

let current: Room | undefined;
let left = false; // it was left, so the next is a new one

/** The room this page is in: a room of its own, as its host, or that of the
 * page whose invitation opened it, as a guest. It is there at once, connects by
 * itself, and connects again whenever it has to. A page is in one at a time. */
export function room(o: { guests?: number } = {}): Room {
  if (!current || current.status === "ended" && left) current = meet(Math.min(MOST, Math.max(1, Math.floor(o.guests ?? MOST))), left);
  left = false;
  return current;
}

/** fresh: no place of a room before is taken back. */
function meet(limit: number, fresh: boolean): Room {
  let invitation = asked;
  const changes = new Set<() => void>(), messages = new Set<(m: Message) => void>();
  const offers = new Set<{ start: () => void; end: () => void }>();
  const host: Person = { n: 0, connected: false, state: null };
  let guests: Person[] = [];
  let you: Person | null = invitation ? null : host;
  let status: Status = "connecting";

  let client: Rooms | null = null; // while this page is in the room
  let place: Place | null = null;
  let online = false, full = false, ended = false;
  let entering = false;
  let free: (() => void) | null = null; // lets another page have this one's place
  let holding = false; // it is being asked for
  const taken = new Set<string>(); // places that are over, or that pages shown beside this one took

  let mine: unknown = null, text = "null"; // this page's state
  let seats: number[] = [], waiting: number[] = []; // by the rooms' numbers, as the host gave them
  let people = new Map<number, Person>(); // the guests, by the rooms' numbers
  const away = new Map<number, number>(); // since when, for the host
  let telling: ReturnType<typeof setTimeout> | undefined, seating: ReturnType<typeof setTimeout> | undefined;

  // ---- who is here

  /** The host's in the rooms: the one participant. Every guest is an observer. */
  const lead = (): RoomsMember | undefined => client?.members.find(m => !m.observer);

  function see(): void {
    if (client && online) {
      const members = client.members, first = lead(), says = first?.state as Told | null | undefined;
      if (!invitation) seat(members.filter(m => m.observer));
      else if (says?.seats) ({ seats, waiting = [] } = says);
      host.connected = !!first?.connected;
      host.state = invitation ? says?.data ?? null : mine;
      const were = people, me = client.you?.n;
      people = new Map();
      guests = [];
      seats.forEach((number, i) => {
        const m = members.find(x => x.n === number && x.observer);
        if (!m) return;
        const was = were.get(number);
        const p = was?.n === i + 1 ? was : { n: i + 1, connected: false, state: null };
        p.connected = m.connected;
        p.state = number === me ? mine : (m.state as Told | null | undefined)?.data ?? null;
        people.set(number, p);
        guests.push(p);
      });
      if (invitation) you = people.get(me ?? 0) ?? null;
      full = !!invitation && waiting.includes(me ?? 0);
    } else {
      // Nobody reaches a page that is out of the room.
      for (const p of [host, ...guests]) p.connected = false;
    }
    status = ended ? "ended" : full ? "full" : online && you ? "open" : "connecting";
    tellAll(changes, () => {});
  }

  // Gives each guest who has none a number: one that is free, or that of the
  // guest who has been away the longest. The room keeps them with the host's
  // state, so a host that is loaded again goes on with the same.
  function seat(there: RoomsMember[]): void {
    const now = Date.now(), before = JSON.stringify([seats, waiting]);
    for (const n of [...away.keys()]) if (!there.some(m => m.n === n && !m.connected)) away.delete(n);
    for (const m of there) if (!m.connected && !away.has(m.n)) away.set(m.n, now);
    seats = seats.slice(0, limit).map(n => there.some(m => m.n === n) ? n : 0);
    waiting = [];
    for (const m of there) {
      if (!m.connected || seats.includes(m.n)) continue;
      let at = seats.indexOf(0);
      if (at < 0 && seats.length < limit) at = seats.length;
      if (at < 0) {
        const gone = seats.filter(n => now - (away.get(n) ?? now) >= AWAY).sort((a, b) => away.get(a)! - away.get(b)!)[0];
        if (gone !== undefined) at = seats.indexOf(gone);
      }
      if (at < 0) waiting.push(m.n);
      else seats[at] = m.n;
    }
    if (JSON.stringify([seats, waiting]) !== before) tell();
    clearTimeout(seating);
    if (waiting.length) seating = setTimeout(see, 1000);
  }

  // This member's state goes whole, so one that didn't go is made good by the next. Each goes to every page there, and all
  // of an app's together may be 8,192 a second: with more pages, each gives its latest less often.
  let toldAt = 0;
  function tell(): void {
    clearTimeout(telling);
    if (!client || !online) return;
    const here = client.members.filter(m => m.connected).length, between = here > 4 ? here ** 2 / 6 : 0, since = Date.now() - toldAt;
    if (since >= 0 && since < between) {
      telling = setTimeout(tell, between - since);
      return;
    }
    toldAt = Date.now();
    const state: Told = invitation ? { data: mine } : { data: mine, seats, waiting };
    try {
      client.state(state);
    } catch {
      telling = setTimeout(tell, 100);
    }
  }

  function hear(number: number, data: unknown): void {
    const from = number === lead()?.n ? 0 : people.get(number)?.n;
    if (from !== undefined) tellAll(messages, () => ({ from, data }));
  }

  // ---- in and out

  const where = () => invitation ? `${PLACE}.${invitation.room}` : `${PLACE} ${location.pathname.replace(/index\.html$/, "")}`;

  /** The places this browser had here, this tab's own first. */
  function places(): Place[] {
    const here = place && (invitation ? place.room === invitation.room : place.owner) ? place : null;
    if (fresh) return here ? [here] : [];
    const own = here ?? kept<Place>(tab, where()), all = kept<Place[]>(browser, where()) ?? [];
    return own ? [own, ...all.filter(p => p.resume !== own.resume)] : all;
  }

  function remember(p: Place): void {
    keep(tab, where(), p);
    keep(browser, where(), [p, ...(kept<Place[]>(browser, where()) ?? []).filter(x => x.resume !== p.resume)].slice(0, 8));
  }

  function forget(p: Place): void {
    taken.add(p.resume);
    if (kept<Place>(tab, where())?.resume === p.resume) keep(tab, where(), null);
    keep(browser, where(), (kept<Place[]>(browser, where()) ?? []).filter(x => x.resume !== p.resume));
  }

  async function enter(): Promise<void> {
    if (entering) return;
    entering = true;
    for (let wait = 250; !ended && !client; wait = Math.min(10_000, wait * 2)) {
      await shown();
      try {
        await join();
        break;
      } catch (err) {
        if (invitation && over(err)) ended = true;
        full = codeOf(err) === "full";
        see();
      }
      await pause(wait);
    }
    entering = false;
  }

  // Takes back a place this browser had, unless a page that is shown has it, or else a new one.
  async function join(): Promise<void> {
    const c = await connect();
    if (ended) return c.end(); // left before it was in
    let got: Place | undefined, letGo: (() => void) | null = null;
    try {
      const from = invitation;
      for (const p of places()) {
        if (taken.has(p.resume)) continue;
        letGo = await hold(PLACE + " " + p.resume);
        if (!letGo) continue;
        try {
          await c.join({ room: p.room, resume: p.resume, key: p.key });
          got = p;
          break;
        } catch (err) {
          letGo();
          letGo = null;
          if (!over(err)) throw err;
          forget(p);
        }
        // The room may still be there for its owner.
        if (p.owner) {
          const w = await c.join({ room: p.room, owner: p.owner, key: p.key }).catch((err: unknown) => {
            if (!over(err)) throw err;
          });
          if (w) got = { ...p, resume: w.resume };
          if (got) break;
        }
      }
      if (!got && from) {
        const w = await c.join({ ...from, observer: true });
        got = { ...from, resume: w.resume };
      } else if (!got) {
        const o = await c.open({ participants: 1, observers: PLACES, grace: GRACE, sealed: true });
        const w = await c.join({ room: o.room, owner: o.owner, key: o.key! });
        got = { room: o.room, invite: o.invite, key: o.key!, owner: o.owner, resume: w.resume };
      }
      if (ended) {
        letGo?.();
        void part(got, c);
        return;
      }
      if (from !== invitation) throw fail("closed", "This page went elsewhere.");
    } catch (err) {
      letGo?.();
      c.end();
      throw err;
    }
    if (got.room !== place?.room) {
      // The numbers are the room's own. A host that is back has them in its state there.
      seats = (c.you?.state as Told | null | undefined)?.seats ?? [];
      people = new Map();
      away.clear();
    }
    place = got;
    client = c;
    online = true;
    // What is sent to this page from now on is heard: nothing is waited for since it joined.
    listenTo(c);
    if (letGo) {
      remember(got);
      if (document.hidden) letGo();
      else free = letGo;
    } else {
      const mine = got;
      holding = true;
      void hold(PLACE + " " + mine.resume).then(release => {
        holding = false;
        if (!ended && place === mine) remember(mine);
        if (c === client && place === mine && !document.hidden) free = release;
        else release?.();
      });
    }
    // The page is new, or was out of the room: what the room has of it may be old.
    tell();
    see();
    for (const o of offers) o.start();
  }

  function listenTo(c: Rooms): void {
    const here = <E>(fn: (e: E) => void) => (e: E) => { if (c === client) fn(e); };
    c.on("members", here(see));
    c.on("state", here(e => { if (e.from !== c.you?.n) see(); }));
    c.on("message", here(e => hear(e.from, e.data)));
    c.on("bytes", here(e => {
      try {
        hear(e.from, e.channel === JSON_BYTES ? JSON.parse(new TextDecoder().decode(e.bytes)) : e.bytes.slice());
      } catch {
        // Not of this module.
      }
    }));
    c.on("refused", here(() => {
      clearTimeout(telling);
      telling = setTimeout(tell, 1000);
    }));
    c.on("closed", here(() => back()));
    c.on("connection", here(e => {
      online = e.connected;
      if (e.connected) tell();
      see();
      if (e.connected || e.code === 4002) return; // closed comes next
      if (!c.ended) {
        // It connects again by itself. A hidden page waits until it is shown: another may have its place by then.
        if (document.hidden) back();
        return;
      }
      // Another page took this one's place, or the connection broke. One that is shown goes on in a place of its own.
      if (document.hidden) return;
      if (e.code === 4001 && place) taken.add(place.resume);
      back(1000);
    }));
  }

  /** Gives p up for good, and ends the room if it is its owner's, as soon as the rooms can be reached. */
  async function part(p: Place, at: Rooms | null): Promise<void> {
    let c = at;
    for (let wait = 250; ; wait = Math.min(10_000, wait * 2)) {
      try {
        c ??= await connect();
        if (p.owner) await c.close(p.room, p.owner);
        else {
          if (!c.you) await c.join({ room: p.room, resume: p.resume, key: p.key });
          await c.leave();
        }
        break;
      } catch (err) {
        if (over(err)) break;
      }
      c?.end();
      c = null;
      await pause(wait);
    }
    c?.end();
    forget(p);
  }

  /** Out of the room, and in again. */
  function back(wait = 0): void {
    client?.end();
    client = null;
    online = false;
    free?.();
    free = null;
    if (ended) return;
    see();
    if (wait) setTimeout(() => void enter(), wait);
    else void enter();
  }

  // A place is the page's that is shown. One that is hidden goes on, but lets
  // another page of this browser have it, as when the same phone scans again.
  async function turned(): Promise<void> {
    if (ended) return;
    if (document.hidden) {
      free?.();
      free = null;
      if (client && !online && !client.ended) back();
      return;
    }
    const c = client;
    if (!c || !place || free || holding) return;
    const letGo = await hold(PLACE + " " + place.resume);
    if (c !== client || document.hidden) return letGo?.();
    if (!letGo || c.ended) {
      letGo?.();
      return back();
    }
    free = letGo;
    // A phone that slept may have a connection that is gone and doesn't know.
    const late = setTimeout(() => { if (c === client) back(); }, ANSWER);
    c.time().then(() => clearTimeout(late), () => clearTimeout(late));
  }

  // The page's address was given another invitation, which loads nothing.
  function moved(): void {
    const next = invited();
    if (!next || next.room === invitation?.room && next.invite === invitation.invite) return;
    invitation = asked = next;
    ended = false; // the one before may no longer have worked
    you = null;
    guests = [];
    back();
  }

  document.addEventListener("visibilitychange", turned);
  addEventListener("hashchange", moved);
  void enter();

  // ---- what the app does

  return {
    get status() { return status; },
    get host() { return host; },
    get guests() { return guests; },
    get you() { return you; },

    state(data) {
      const next = JSON.stringify(data) as string | undefined;
      if (next === undefined) throw fail("invalid", "A state is JSON.");
      if (encode(next).length > MAX_STATE) throw fail("limit", "A state has at most 4 KiB.");
      if (next === text) return;
      text = next;
      mine = JSON.parse(next);
      if (you) you.state = mine;
      tell();
    },

    send(data, { to, droppable = false } = {}) {
      const raw = ArrayBuffer.isView(data) ? new Uint8Array(data.buffer, data.byteOffset, data.byteLength) :
        data instanceof ArrayBuffer ? new Uint8Array(data) : null;
      const json = raw ? "" : JSON.stringify(data) as string | undefined;
      if (json === undefined) throw fail("invalid", "A message is JSON or bytes.");
      const bytes = raw ?? encode(json);
      if (bytes.length > MAX_MESSAGE) throw fail("limit", "A message has at most 4 MiB.");
      const others = to === undefined ? [host, ...guests].filter(m => m !== you && m.connected).length : 1;
      if (bytes.length * others > MAX_COPIES) throw fail("limit", "A message has at most 24 MiB in all its copies.");
      if (status !== "open" || !client) return false;
      let one: number | undefined;
      if (to !== undefined) {
        const m = to === 0 ? lead() : client.members.find(x => x.n === seats[to - 1]);
        if (!m?.connected) return false;
        one = m.n;
      }
      try {
        const address = one === undefined ? {} : { to: one };
        if (raw || droppable || bytes.length > MAX_TEXT)
          return client.sendBytes(bytes, { ...address, channel: raw ? BYTES : JSON_BYTES, droppable });
        client.send(data, address);
        return true;
      } catch {
        return false; // the connection is going, or too much waits
      }
    },

    on(type: "change" | "message", fn: (() => void) & ((m: Message) => void)) {
      const set: Set<typeof fn> = type === "change" ? changes as Set<typeof fn> : messages as Set<typeof fn>;
      set.add(fn);
      return () => { set.delete(fn); };
    },

    invite(page, show) {
      const url = new URL(page, location.href);
      if (url.origin !== location.origin) throw fail("invalid", "An invitation opens a page of this app.");
      // Not this page's token, nor an invitation it came by.
      const own = url.hash.slice(1).split("&").filter(f => f && !f.startsWith("token=") && !f.startsWith(JOIN + "=")).join("&");
      let offered = "", stop = () => {};
      const entry = {
        start(): void {
          if (!place || place.room === offered) return;
          offered = place.room;
          stop();
          url.hash = (own ? own + "&" : "") + `${JOIN}=${place.room}.${place.invite}.${place.key}`;
          stop = offer(url.href, link => show(link, link && qrImage(link, "#fff")));
        },
        end(): void {
          offers.delete(entry);
          stop();
        },
      };
      offers.add(entry);
      entry.start();
      return entry.end;
    },

    leave() {
      if (left && ended) return;
      const p = ended ? null : place, c = client;
      ended = left = true;
      full = false;
      client = null;
      online = false;
      clearTimeout(telling);
      clearTimeout(seating);
      free?.();
      free = null;
      for (const o of offers) o.end();
      if (p) void part(p, c);
      document.removeEventListener("visibilitychange", turned);
      removeEventListener("hashchange", moved);
      see();
    },
  };
}
