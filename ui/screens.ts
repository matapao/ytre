// One app on several screens: what an app's page imports, as
// `import { openScreens } from "/.webapps/screens.js"`. The app says which
// scenes it has, each a way to look at its content that any screen may show.
// Every screen chooses for itself which of them it shows, and lays them out as
// the shell lays out panes (layout.ts). It tells the others what it chose, and
// is never told. The screens meet in a namespace of their own (app.ts) from
// when the person first asks for it: until then a page says nothing of itself.
// It knows no app: what a scene holds and what an input does to it are the
// app's.

import { here, invite, invited, listen, type Page, send, type Status, who } from "./app.js";
import { arrange, MAX_PANES } from "./layout.js";
import { NamesError, over } from "./names.js";

/** Something the app can show, on any screen. */
export interface Scene {
  /** Up to 24 of a-z, 0-9 and dashes. */
  id: string;
  /** One or two characters, drawn on its mark. */
  mark: string;
  name: string;
  /** #rrggbb: the shell's own by default. */
  color?: string;
  /** One screen at a time acts in it, as a player's place in a game. Otherwise every screen that shows it does. */
  single?: boolean;
}

/** One of the things whoever takes a single scene picks among, such as a car or a figure. */
export interface Choice {
  /** Up to 24 of a-z, 0-9 and dashes. */
  id: string;
  name: string;
  /** Its picture's address. */
  picture?: string;
}

/** Where the app draws a scene, in the page's own pixels. */
export interface Place {
  scene: string;
  x: number;
  y: number;
  width: number;
  height: number;
  /** Whether this screen acts in it, or only looks on. */
  acts: boolean;
  /** What acts in it here: "here", "here:2" for the next at the same device, "pad:0" for the browser's gamepad 0, "device:3" for member 3. */
  by: string[];
  /** The one of Options.choices that whoever has it picked. */
  choice: string | null;
}

export interface Now {
  places: Place[];
  /** The scene this device steers on another screen, whose controls the app draws. It has no places then. */
  steers: string | null;
}

export interface Options {
  scenes: Scene[];
  /**
   * What each single scene is given one of, at once: the one last picked on
   * that device, or else the next nobody has. The sheet changes it.
   */
  choices?: Choice[];
  /** Called at once, and whenever a place, a scene or an input changes. */
  draw: (now: Now) => void;
  /** The app has controls to draw for a device that steers another screen. */
  steer?: boolean;
  /** Draw no button at first: Screens.button shows it, as an app does that needs its corner at times. */
  button?: boolean;
  /** False: who finds every place taken isn't offered to look on. */
  watch?: boolean;
  /** False: a second person can't act at the same keys or fingers, only with a gamepad or a device of their own. */
  share?: boolean;
  /** The least width and height, in pixels, a scene that this screen only looks at is worth showing in. */
  least?: number;
  /** The app's own words for some of the sheet's. */
  words?: Partial<Words>;
}

export interface ScreensEvents {
  /** What another screen's page sent. */
  message: { from: number; data: unknown };
  /** What a device that steers this screen sent, with the scene it steers. */
  steer: { from: number; scene: string; data: unknown };
  /** Who is there, or the state one of them set, changed. */
  members: { members: Other[] };
  /** This page joined others, was cut off from them, or is by itself: `left` when the person chose that. */
  connection: { connected: boolean; left?: boolean };
  /** The sheet lies over the app, or no longer does. */
  sheet: { open: boolean };
}

export interface Other {
  /** Its page, for what the app sends it by names of its own (Screens.namespace). */
  id: string;
  n: number;
  connected: boolean;
  /** What its page set with state(). */
  state: unknown;
}

const WORDS = {
  en: {
    title: "Screens", close: "Close", done: "Done", here: "Open here", hereAbout: "In a view of your own on this device",
    steer: "Use as a remote", steerAbout: "Look at the other screen, and steer it from here", watch: "Watch", watchAbout: "Every place is taken. Look on until one is free.",
    join: "Join", alone: "On my own", add: "Add someone here", all: "All", shows: "This screen shows", device: "This device",
    scan: "Scan to join", share: "Share link", copied: "Link copied", bigger: "Show the code larger", smaller: "Show the code smaller",
    noReach: "Other devices can’t reach this app yet. Turn them on under Settings, Other devices.", noJoin: "Other devices can’t join now.",
    again: "Try again", full: "Every place is taken", addPad: "Gamepad: press any button", addDevice: "Phone: scan the code", addHere: "Share this device",
    withDevice: "Steer it from a phone", remove: "Leave this place", before: "Previous", after: "Next", leave: "Leave", screen: "Screen",
    cut: "Connecting again …", ended: "The others are gone. You go on by yourself.", other: "on another screen", loading: "Making a code …",
  },
  nb: {
    title: "Skjermer", close: "Lukk", done: "Ferdig", here: "Åpne her", hereAbout: "I en egen visning på denne enheten",
    steer: "Bruk som fjernkontroll", steerAbout: "Se på den andre skjermen, og styr den herfra", watch: "Se på", watchAbout: "Alle plassene er tatt. Se på til en blir ledig.",
    join: "Bli med", alone: "For meg selv", add: "Legg til noen her", all: "Alle", shows: "Denne skjermen viser", device: "Denne enheten",
    scan: "Skann for å bli med", share: "Del lenke", copied: "Lenken er kopiert", bigger: "Vis koden større", smaller: "Vis koden mindre",
    noReach: "Andre enheter når ikke denne appen ennå. Slå dem på under Innstillinger, Andre enheter.", noJoin: "Andre enheter kan ikke bli med nå.",
    again: "Prøv igjen", full: "Alle plassene er tatt", addPad: "Spillkontroll: trykk på en knapp", addDevice: "Telefon: skann koden", addHere: "Del denne enheten",
    withDevice: "Styr den fra en telefon", remove: "Forlat plassen", before: "Forrige", after: "Neste", leave: "Forlat", screen: "Skjerm",
    cut: "Kobler til igjen …", ended: "De andre er borte. Du fortsetter alene.", other: "på en annen skjerm", loading: "Lager en kode …",
  },
};
export type Words = (typeof WORDS)["en"];
const COLORS = ["#6cb2ff", "#ffb24d", "#5fd99a", "#ff8fb8", "#c3a2ff", "#f2dc5d"];

// ---- What each screen tells the others: the whole of it, each time ----

interface Hold { scene: string; by: string; choice?: string }
interface Steers {
  scene: string;
  choice?: string;
  /** The member whose screen it steers. */
  of: number;
  /** Beside what acts in the scene there already. */
  beside: boolean;
}
/** A screen, as it tells of itself. */
export interface Screen {
  /** The scenes it shows beside those it holds, or all there are. */
  shows: string[] | "all";
  holds: Hold[];
  steers: Steers | null;
  /** Its shape: the width over the height. */
  shape: number;
  /** Somebody has used the app here, with keys, fingers or a pad. */
  used: boolean;
}
export interface Told {
  n: number;
  connected: boolean;
  screen: Screen | null;
}

const ID = /^[a-z0-9-]{1,24}$/;
const BY = /^(here(:[2-9])?|pad:\d{1,2})$/;
const MOST_SCENES = 32;
const record = (v: unknown): Record<string, unknown> => (typeof v === "object" && v !== null ? v as Record<string, unknown> : {});
const isID = (v: unknown): v is string => typeof v === "string" && ID.test(v);

/** A screen as another page told it, or null: it is that page's word, so only what fits is taken. */
export function screenOf(told: unknown): Screen | null {
  const { shows, holds, steers, shape, used } = record(told);
  if (shows !== "all" && !Array.isArray(shows) || !Array.isArray(holds)) return null;
  const s = record(steers);
  return {
    shows: shows === "all" ? "all" : (shows as unknown[]).filter(isID).slice(0, MOST_SCENES),
    holds: holds.map(record).filter((h): h is Record<string, unknown> & Hold => isID(h["scene"]) && typeof h["by"] === "string" && BY.test(h["by"]))
      .slice(0, MAX_PANES).map(({ scene, by, choice }) => ({ scene, by, ...(isID(choice) ? { choice } : {}) })),
    steers: isID(s["scene"]) && Number.isInteger(s["of"])
      ? { scene: s["scene"], of: s["of"] as number, beside: s["beside"] === true, ...(isID(s["choice"]) ? { choice: s["choice"] } : {}) } : null,
    shape: typeof shape === "number" && shape > 0.1 && shape < 10 ? shape : 1.6,
    used: used === true,
  };
}

/** The screen a member's inputs act on: its own, or the one it steers. One that went leaves the steering to the first that is there. */
function screenAt(all: readonly Told[], n: number): number {
  const of = all.find((m) => m.n === n)?.screen?.steers?.of;
  if (of === undefined) return n;
  const screens = all.filter((m) => m.screen && !m.screen.steers).map((m) => m.n);
  return screens.includes(of) ? of : screens[0] ?? 0;
}

/**
 * Who has each single scene: the member with the lowest number of those that
 * claim it. Every page finds the same from the same list, so two that took one
 * at the same moment agree on who gives it up, with nobody to ask.
 */
export function holders(all: readonly Told[], scenes: readonly Scene[]): Map<string, number> {
  const held = new Map<string, number>();
  const single = new Set(scenes.filter((s) => s.single).map((s) => s.id));
  for (const { n, screen } of [...all].sort((a, b) => a.n - b.n)) {
    const claims = [...screen?.holds.map((h) => h.scene) ?? [], ...(screen?.steers && !screen.steers.beside ? [screen.steers.scene] : [])];
    for (const id of claims) if (single.has(id) && !held.has(id)) held.set(id, n);
  }
  return held;
}

/** What whoever has each single scene picked for it. */
export function chosen(all: readonly Told[], scenes: readonly Scene[]): Map<string, string> {
  const picks = new Map<string, string>();
  for (const [scene, n] of holders(all, scenes)) {
    const screen = all.find((m) => m.n === n)?.screen;
    const choice = screen?.holds.find((h) => h.scene === scene)?.choice ?? (screen?.steers?.scene === scene ? screen.steers.choice : undefined);
    if (choice) picks.set(scene, choice);
  }
  return picks;
}

/** The next choice from one, that way round, that no other scene has. Where each is taken it is just the next. */
export function nextChoice(choices: readonly Choice[], from: string, way: 1 | -1, taken: ReadonlySet<string>): string {
  const at = choices.findIndex((c) => c.id === from);
  const round = choices.map((_, i) => choices[(at + way * (i + 1) + choices.length * 2) % choices.length]?.id ?? "").filter((id) => id !== from);
  return round.find((id) => !taken.has(id)) ?? round[0] ?? from;
}

/** The single scenes nobody has, in the app's order. */
export function freeScenes(all: readonly Told[], scenes: readonly Scene[]): string[] {
  const held = holders(all, scenes);
  return scenes.filter((s) => s.single && !held.has(s.id)).map((s) => s.id);
}

/** What acts in a scene on the screen of member n. */
export function inputs(all: readonly Told[], scenes: readonly Scene[], n: number, id: string): string[] {
  const scene = scenes.find((s) => s.id === id);
  if (!scene) return [];
  const held = holders(all, scenes);
  const has = held.get(id);
  const own = all.find((m) => m.n === n)?.screen;
  if (scene.single && (has === undefined || screenAt(all, has) !== n)) return [];
  const by = scene.single ? own?.holds.filter((h) => h.scene === id && has === n).map((h) => h.by) ?? [] : ["here"];
  for (const m of all) {
    const steers = m.screen?.steers;
    if (steers?.scene === id && screenAt(all, m.n) === n && (!scene.single || steers.beside || has === m.n)) by.push("device:" + m.n);
  }
  return by;
}

/** The scenes on the screen of member n, in the app's order: those it acts in first of all, as many as a split holds. */
export function shownOn(all: readonly Told[], scenes: readonly Scene[], n: number): string[] {
  const screen = all.find((m) => m.n === n)?.screen;
  if (!screen || screen.steers) return [];
  const held = holders(all, scenes);
  const acts = scenes.filter((s) => s.single && inputs(all, scenes, n, s.id).length).map((s) => s.id);
  // A single scene nobody has is an empty place: there is nothing to look at.
  const there = scenes.filter((s) => !s.single || held.has(s.id)).map((s) => s.id);
  const rest = there.filter((id) => !acts.includes(id) && (screen.shows === "all" || screen.shows.includes(id)));
  const some = new Set([...acts, ...rest].slice(0, MAX_PANES));
  return scenes.filter((s) => some.has(s.id)).map((s) => s.id);
}

/** The scene a screen has but nobody uses there, as on a television: a device that comes to steer takes it up. */
export function unused(all: readonly Told[], scenes: readonly Scene[], n: number): string {
  const screen = all.find((m) => m.n === n)?.screen;
  if (!screen || screen.used) return "";
  return screen.holds.find((h) => inputs(all, scenes, n, h.scene).join() === "here")?.scene ?? "";
}

/** Each scene's share of a screen of that shape, in percent, as the shell splits its own stage. */
export function split(count: number, shape: number): { x: number; y: number; w: number; h: number }[] {
  return count ? arrange(count > 2 ? "grid" : shape < 1 ? "rows" : "cols", count, []).rects : [];
}

// ---- The link to a screen: what it says beside the invitation in it (app.ts), which a page takes out of its address ----

/** `as`: what the one who comes is, without being asked. */
interface Way { of: number; scene: string; as: "" | "steer" }
const FIELD = "webapps.screens";

/** Reads which screen a link leads to, or null. */
export function wayIn(hash: string): Way | null {
  const [of = "", scene = "", as = "", ...more] = (new URLSearchParams(hash.replace(/^#/, "")).get(FIELD) ?? "").split("~");
  if (!/^\d{1,3}$/.test(of) || scene && !ID.test(scene) || as && as !== "steer" || more.length) return null;
  return { of: Number(of), scene, as: as === "steer" ? as : "" };
}
export const wayText = ({ of, scene, as }: Way): string => FIELD + "=" + [of, scene, ...(as ? [as] : [])].join("~");

/** Takes the way in out of this page's address, and leaves the rest of it. */
function takeWay(): Way | null {
  const way = wayIn(location.hash);
  const rest = location.hash.slice(1).split("&").filter((part) => part && !part.startsWith(FIELD + "="));
  if (location.hash.includes(FIELD + "="))
    history.replaceState(history.state, "", location.pathname + location.search + (rest.length ? "#" + rest.join("&") : ""));
  return way;
}

/** Where some screens are together: a namespace of theirs alone, under the one where all of the person's own say so. */
const ALL = "webapps.screens";
const GROUP = /^webapps\.screens\.[a-z0-9]{10}$/;
const newGroup = (): string => ALL + "." + Array.from(crypto.getRandomValues(new Uint8Array(10)), (b) => (b % 36).toString(36)).join("");

/** What this tab goes back to when it is loaded again. */
interface Kept { at: string; guest: boolean; screen: unknown }
const KEY = "webapps.screens";
function kept(): Kept | null {
  try {
    const { at, guest, screen } = record(JSON.parse(sessionStorage.getItem(KEY) ?? "null"));
    return typeof at === "string" && GROUP.test(at) ? { at, guest: guest === true, screen } : null;
  } catch {
    return null; // no storage, or something else's
  }
}
function keep(k: Kept | null): void {
  try {
    if (k) sessionStorage.setItem(KEY, JSON.stringify(k));
    else sessionStorage.removeItem(KEY);
  } catch {
    // Without storage a page loaded again starts by itself.
  }
}

/** The choice last made on this device, in this app. */
const LAST = () => KEY + ".choice:" + location.pathname;
function last(choice?: string): string {
  try {
    if (choice) localStorage.setItem(LAST(), choice);
    return choice ?? localStorage.getItem(LAST()) ?? "";
  } catch {
    return ""; // without storage the next that is free is given
  }
}

/** Screens together, with the devices that steer them. */
const MOST = 16;
/** Seconds the place of one that is away is kept: who sends a link from a phone leaves the page for a while. */
const GRACE = 120;
/** Milliseconds a page tries to reach the others, more than an invitation takes to be over (app.ts). */
const WAIT = 8000;
/** What the app says of its page: with what this module says there is room for 8 KiB. */
const STATE = 6 << 10;

/** The home round this page where anyone can open the app, or "" on the person's own devices. */
let home: Promise<string> | null = null;
const publicHome = (): Promise<string> => home ??= fetch(location.href, { method: "HEAD", cache: "no-store" })
  .then((answer) => answer.headers.get("WebApps-Home") ?? "", () => { home = null; return ""; });
type Pop = "code" | "add" | { scene: string } | null;

export class Screens {
  readonly #o: Options;
  readonly #sheet: Sheet;
  #scenes: Scene[] = [];
  /** The namespace this page is in with the others, or "" by itself. */
  #at = "";
  /** Everyone there as last told, this page among them: nobody before it is in. */
  #pages: readonly Page[] = [];
  /** What this page asked for there, to be stopped: what it says of itself, and the link it has shown, are changed. */
  #stops: (() => void)[] = [];
  #said: (() => void) | null = null;
  #offered: (() => void) | null = null;
  /** While it is on its way in: whether it got there, and what says so. */
  #entering: Promise<boolean> | null = null;
  #entered: ((is: boolean) => void) | null = null;
  #guest = false;
  /** It came by a link and has yet to say what this device is to be. */
  #asks: Way | null = null;
  #cut = false;
  #leading = true;
  /** Where others of the person's devices are together, found without a code. */
  #near = "";
  #looks: Promise<void> | null = null;
  #screen: Screen;
  #state: unknown = null;
  #sent = "";
  #drawn = "";
  #handlers = new Map<keyof ScreensEvents, Set<(e: never) => void>>();

  constructor(o: Options) {
    this.#o = o;
    this.#check(o.scenes);
    if (o.choices && (o.choices.length > MOST_SCENES || !o.choices.every((c) => ID.test(c.id))))
      throw new NamesError("invalid", "An app has up to 32 choices, each with an id of up to 24 of a-z, 0-9 and dashes.");
    this.#screen = { shows: [], holds: [], steers: null, shape: this.#shape(), used: false };
    this.#openHere();
    this.#sheet = new Sheet(this, { ...WORDS[language()], ...o.words }, o.button !== false);
    addEventListener("resize", () => {
      if (!innerWidth || !innerHeight) return; // hidden, as a pane behind another: it is laid out once it shows
      this.#screen.shape = this.#shape();
      this.#changed();
    });
    const used = (e: Event): void => {
      if (this.#screen.used || this.#sheet.has(e)) return;
      this.#screen.used = true;
      this.#changed();
    };
    for (const type of ["keydown", "pointerdown", "gamepadconnected"]) addEventListener(type, used, { capture: true, passive: true });
  }

  /** As the page loads: along with whoever sent its link, or back to where it was. */
  async start(): Promise<void> {
    const way = takeWay();
    const before = way ? null : kept();
    if (way) await this.#come(invited, way);
    else if (before) {
      const screen = screenOf(before.screen);
      if (screen) this.#screen = { ...screen, shape: this.#shape() };
      // It was loaded again before it was said what it is to be.
      else this.#asks = { of: 0, scene: "", as: "" };
      this.#guest = before.guest;
      if (!await this.#enter(before.at)) this.#alone();
    }
    this.#changed();
    void this.#announce();
    if (!this.n) void this.look();
  }

  /** The home round a public page shows its own phones the controls of the app that is open: the way to these. */
  async #announce(): Promise<void> {
    if (!this.#o.steer || this.#guest || parent === window) return;
    const to = await publicHome();
    if (!to || !await this.together()) return;
    const link = this.link("", "steer");
    if (link) this.#stops.push(invite(this.#at, link, (url) => { if (url) parent.postMessage({ type: "webapps.controller", url }, to); }));
  }

  /** Has it told whether others of the person's devices are together in this page of the app, from now on: resolves once it
   * is known. Among strangers only a link leads to anybody. */
  look(): Promise<void> {
    return this.#looks ??= publicHome().then((home) => home ? undefined : new Promise<void>((known) => {
      setTimeout(known, WAIT);
      who(ALL, (pages, status) => {
        const groups = new Map<string, number>();
        for (const { you, connected, about } of pages) {
          const { page, at } = record(about);
          if (!you && connected && page === location.pathname && typeof at === "string" && GROUP.test(at)) groups.set(at, (groups.get(at) ?? 0) + 1);
        }
        const near = [...groups].find(([, count]) => count < MOST)?.[0] ?? "";
        if (near !== this.#near) {
          this.#near = near;
          this.#sheet.draw();
        }
        if (status === "open") known();
      });
    }));
  }

  #check(scenes: Scene[]): void {
    if (!scenes.length || scenes.length > MOST_SCENES || new Set(scenes.map((s) => s.id)).size !== scenes.length || !scenes.every((s) => ID.test(s.id)))
      throw new NamesError("invalid", "An app has 1 to 32 scenes, each with an id of its own: up to 24 of a-z, 0-9 and dashes.");
    this.#scenes = scenes.map((s, i) => ({ ...s, color: s.color && /^#[0-9a-f]{6}$/i.test(s.color) ? s.color : COLORS[i % COLORS.length] ?? "#ffffff" }));
  }

  // ---- What the app uses ----

  /** The scenes there are now. */
  get scenes(): Scene[] { return this.#scenes; }
  set scenes(scenes: Scene[]) {
    this.#check(scenes);
    this.#changed();
  }
  /** This page's number among the screens, or 0 by itself. */
  get n(): number { return this.#pages.find((p) => p.you)?.n ?? 0; }
  /** Everyone there but this page. */
  get others(): Other[] {
    return this.#pages.filter((p) => !p.you).map(({ id, n, connected, about }) => ({ id, n, connected, state: record(about)["app"] ?? null }));
  }
  /** Names of the app's own among these screens begin with this, for send and listen of app.js: "" by itself. */
  get namespace(): string { return this.n ? this.#at + ".app" : ""; }
  /** The one page that decides where one has to: the screen that has been there the longest, never a device that steers.
   * Every page finds the same one. By itself it is this one. */
  get leading(): boolean { return this.#leading; }
  on<K extends keyof ScreensEvents>(type: K, fn: (e: ScreensEvents[K]) => void): () => void {
    const set = this.#handlers.get(type) ?? new Set();
    this.#handlers.set(type, set.add(fn));
    return () => set.delete(fn);
  }
  /** To every other page there, or to one. It says whether it was sent. */
  send(data: unknown, to: number | "all" = "all"): boolean { return this.#post("message", data, to); }
  /** From a device that steers, to the page of the screen it steers. */
  steer(data: unknown): boolean {
    const to = screenAt(this.all, this.n);
    return !!this.#screen.steers && !!to && this.#post("steer", data, to);
  }
  /** What the others hear of this page now and whoever joins later finds: at most 6 KiB of JSON. */
  state(data: unknown): void {
    if (over(JSON.stringify(data) as string | undefined ?? "", STATE)) throw new NamesError("limit", "What a page says of itself has at most 6 KiB.");
    this.#state = data;
    this.#tell();
  }
  /** Opens the sheet, and closes it. */
  open(): void { this.#sheet.open(); }
  close(): void { if (!this.#asks) this.#sheet.close(); }
  /** Whether the sheet's button is drawn. */
  get button(): boolean { return this.#sheet.button; }
  set button(shown: boolean) { this.#sheet.button = shown; }
  /** What this screen has first becomes another scene that is free, as when an app's places close up. */
  take(scene: string): boolean {
    const [hold] = this.#screen.holds;
    if (!hold || !this.free.includes(scene)) return false;
    hold.scene = scene;
    this.#changed();
    return true;
  }

  /** Picks one of the choices for a scene this device acts in, as the sheet does. The app calls it where it has a way of its own to pick. */
  choose(scene: string, choice: string): boolean {
    const { holds, steers } = this.#screen;
    if (!this.choices.some((c) => c.id === choice)) return false;
    const own = holds.find((h) => h.scene === scene) ?? (steers?.scene === scene && !steers.beside ? steers : null);
    if (own) own.choice = choice;
    // The scene is the other screen's: it is asked.
    else if (steers?.scene !== scene || !this.#post("choice", choice, screenAt(this.all, this.n))) return false;
    last(choice);
    this.#changed();
    return true;
  }

  /** The sheet lies over the app, or no longer does. */
  over(open: boolean): void { this.#emit("sheet", { open }); }

  #post(what: string, data: unknown, to: number | "all"): boolean {
    const page = this.#pages.find((p) => p.n === to);
    if (!this.n || to !== "all" && !page) return false;
    return send(`${this.#at}.${what}`, data, page ? { to: page.id } : {});
  }
  #emit<K extends keyof ScreensEvents>(type: K, e: ScreensEvents[K]): void {
    for (const fn of this.#handlers.get(type) ?? []) {
      try {
        (fn as (e: ScreensEvents[K]) => void)(e);
      } catch (err) {
        setTimeout(() => { throw err; }, 0);
      }
    }
  }

  // ---- What the sheet shows and does ----

  /** Every screen, this one as it is now. */
  get all(): Told[] {
    const others = this.#pages.filter((p) => !p.you).map(({ n, connected, about }) =>
      ({ n, connected, screen: screenOf(record(about)["screen"]) }));
    return [...others, { n: this.n, connected: true, screen: this.#asks ? null : this.#screen }].sort((a, b) => a.n - b.n);
  }
  get screen(): Screen { return this.#screen; }
  get asks(): boolean { return this.#asks !== null; }
  /** It is on its way in, and has been told what to be: there is nothing to ask. */
  get comes(): boolean { return this.#asks?.as === "steer" && !this.n; }
  get guest(): boolean { return this.#guest; }
  get cut(): boolean { return this.#cut; }
  /** Its app has controls for a device that steers, and there is a screen to steer. */
  get steers(): boolean {
    return !!this.#o.steer && this.all.some((m) => m.n !== this.n && m.screen && !m.screen.steers);
  }
  /** Another of the person's devices has the app open, and this page could join it. */
  get near(): boolean { return !!this.#near && !this.#at; }
  get watches(): boolean { return this.#o.watch !== false || this.#scenes.some((s) => !s.single); }
  get shares(): boolean { return this.#o.share !== false; }
  /** There is room to look at one more scene here. */
  get fits(): boolean { return this.#fits(shownOn(this.all, this.#scenes, this.n).length + 1); }
  #fits(count: number): boolean {
    const { least = 0 } = this.#o;
    return split(count, innerWidth / Math.max(1, innerHeight)).every((r) => r.w * innerWidth >= least * 100 && r.h * innerHeight >= least * 100);
  }
  /** Joins those that are near, as a code would. */
  come(): Promise<void> { return this.near ? this.#come(this.#near, { of: 0, scene: "", as: "" }) : Promise.resolve(); }
  /** Its app draws controls for a device that steers. */
  get steerable(): boolean { return !!this.#o.steer; }
  get free(): string[] { return freeScenes(this.all, this.#scenes); }
  /** There is a place for one more: a single scene that is free, or any that all may use. */
  get vacant(): boolean { return this.free.length > 0 || this.#scenes.some((s) => !s.single); }

  get choices(): Choice[] { return this.#o.choices ?? []; }
  /** The scenes this device acts in, each with something to pick. */
  get picks(): { scene: string; choice: string }[] {
    if (this.choices.length < 2 || this.#asks) return [];
    const picks = chosen(this.all, this.#scenes);
    const { holds, steers } = this.#screen;
    return (steers ? [steers] : holds).map(({ scene }) => ({ scene, choice: picks.get(scene) ?? "" })).filter((p) => p.choice);
  }
  #taken(scene: string): Set<string> {
    return new Set([...chosen(this.all, this.#scenes)].filter(([id]) => id !== scene).map(([, choice]) => choice));
  }
  /** The next choice that is free, one way or the other. */
  step(scene: string, way: 1 | -1): void {
    this.choose(scene, nextChoice(this.choices, chosen(this.all, this.#scenes).get(scene) ?? "", way, this.#taken(scene)));
  }

  /** Shows what this device opens on by itself. */
  #openHere(): void {
    const [free] = this.free;
    this.#screen.steers = null;
    if (free && !this.#screen.holds.length) this.#screen.holds = [{ scene: free, by: "here" }];
    const [first] = this.#scenes;
    if (!this.#screen.holds.length && !this.#screen.shows.length && first) this.#screen.shows = first.single ? "all" : [first.id];
  }
  /** This device is a screen of its own, or steers another. */
  be(what: "here" | "steer"): void {
    const way = this.#asks;
    let wants = "";
    if (what === "steer") {
      const { all } = this;
      const screens = all.filter((m) => m.n !== this.n && m.screen && !m.screen.steers).map((m) => m.n);
      const of = way && screens.includes(way.of) ? way.of : screens[0];
      if (of === undefined) return;
      const named = way?.scene && inputs(all, this.#scenes, of, way.scene).length ? way.scene : "";
      // The scene it had stays its own. One the link names is steered beside whoever has it.
      const idle = named || this.#screen.holds.length ? "" : unused(all, this.#scenes, of);
      const own = named || idle || this.#screen.holds[0]?.scene || this.free[0];
      const scene = own ?? shownOn(all, this.#scenes, of)[0];
      if (!scene) return;
      const { choice = "" } = this.#screen.holds[0] ?? {};
      this.#screen.steers = { scene, of, beside: !!named || !!idle || !own, ...(choice && own ? { choice } : {}) };
      this.#screen.holds = [];
      // Whoever takes up a place nobody used brings what they picked last.
      if (idle && last() && !this.#taken(scene).has(last())) wants = last();
    } else {
      const { steers } = this.#screen;
      if (steers && !steers.beside && this.#scenes.some((s) => s.id === steers.scene && s.single)) this.#screen.holds = [{ ...(steers.choice ? { choice: steers.choice } : {}), scene: steers.scene, by: "here" }];
      this.#screen.steers = null;
      if (!this.#screen.holds.length) this.#screen.shows = [];
      this.#asks = null;
      this.#openHere();
    }
    this.#asks = null;
    this.#changed();
    if (wants && this.#screen.steers) this.choose(this.#screen.steers.scene, wants);
  }
  /** Shows a scene here beside its own, no longer shows it, or shows all. */
  show(id: string | "all"): void {
    const s = this.#screen;
    const now = shownOn(this.all, this.#scenes, this.n);
    if (id === "all") s.shows = s.shows === "all" ? [] : "all";
    else if (now.includes(id)) s.shows = now.filter((one) => one !== id);
    else s.shows = [...now, id];
    // A screen shows something.
    if (!shownOn(this.all, this.#scenes, this.n).length) s.shows = now;
    this.#changed();
  }
  /** One more acts here, with an input of its own. */
  add(by: string): void {
    const [scene] = this.free;
    if (!scene || this.#screen.holds.length >= MAX_PANES || by !== "here" && this.#screen.holds.some((h) => h.by === by)) return;
    let at = by;
    for (let i = 2; by === "here" && this.#screen.holds.some((h) => h.by === at); i++) at = "here:" + i;
    this.#screen.holds.push({ scene, by: at });
    this.#changed();
  }
  /** What acts in a scene of this screen leaves it. */
  give(scene: string): void {
    this.#screen.holds = this.#screen.holds.filter((h) => h.scene !== scene);
    if (!this.#screen.holds.length && !this.#screen.shows.length) this.#screen.shows = "all";
    this.#changed();
  }
  /** The page another device is to open, or null while this one is by itself. It has no query, which is this device's own. */
  link(scene = "", as: Way["as"] = ""): string | null {
    const of = screenAt(this.all, this.n);
    return this.n && of ? location.pathname + "#" + wayText({ of, scene, as }) : null;
  }
  /** Has the link that leads others to that page shown, and a picture of it, now and as they change. It leads here for as
   * long as this page is there, as one that was sent to somebody may be opened later. */
  offer(page: string, show: (link: string, picture: string) => void): void {
    const before = this.#offered;
    this.#offered = invite(this.#at, page, show);
    before?.();
  }
  /** Lets others come, from the first time it is asked for: whether they can. */
  together(): Promise<boolean> { return this.n ? Promise.resolve(true) : this.#entering ?? this.#enter(newGroup()); }
  /** Away from the others, and by itself again. */
  leave(): void {
    this.#asks = null;
    this.#alone(true);
  }

  // ---- Among the others ----

  /** Along with others, once the person has said what this device is to be. */
  async #come(at: string, way: Way): Promise<void> {
    this.#screen.holds = [];
    this.#screen.shows = [];
    this.#asks = way;
    this.#guest = true;
    this.#changed();
    if (!GROUP.test(at) || !await this.#enter(at)) this.#alone();
  }
  /** Says where the others are that it is here, and hears of them: resolves with whether it got in, or true if the person
   * chose to go on by themselves meanwhile. */
  #enter(at: string): Promise<boolean> {
    this.#at = at;
    return this.#entering = new Promise((done) => {
      const late = setTimeout(() => this.#entered?.(false), WAIT);
      this.#entered = (is) => {
        clearTimeout(late);
        this.#entering = this.#entered = null;
        if (!is) this.#leave();
        done(is);
      };
      const from = (id: string): number => this.#pages.find((p) => p.id === id)?.n ?? 0;
      this.#stops = [
        listen(at + ".message", (data, m) => { if (from(m.from)) this.#emit("message", { from: from(m.from), data }); }),
        listen(at + ".steer", (data, m) => this.#steered(from(m.from), { data })),
        listen(at + ".choice", (choice, m) => this.#steered(from(m.from), { choice })),
        who(at, (pages, status) => this.#told(pages, status)),
        // The person's own devices find it here, and need no code. A page at a public address says it to nobody.
        here(ALL, { page: location.pathname, at }),
      ];
      this.#tell();
    });
  }
  /** Who is there, and whether this page is. */
  #told(pages: readonly Page[], status: Status): void {
    const is = status === "open" && pages.some((p) => p.you), entered = this.#entered;
    if (entered) {
      // A link that leads to nobody is an old one, and so is the way back of a tab that came by one.
      if (is && (!this.#guest && !this.#asks || pages.length > 1)) entered(true);
      else return is || status === "closed" || status === "full" ? entered(false) : undefined;
    } else if (status === "closed") return this.#lost();
    const changes = !!entered || this.#cut === is;
    this.#pages = pages;
    this.#cut = !is;
    this.#lead();
    if (changes) this.#emit("connection", { connected: is });
    this.#changed();
  }
  /** What a device that steers does. Which scene it steers is what it told everyone, never what the message says. */
  #steered(from: number, { data, choice }: { data?: unknown; choice?: unknown }): void {
    const scene = this.#scenes.find((s) => inputs(this.all, this.#scenes, this.n, s.id).includes("device:" + from));
    if (!scene) return;
    if (choice === undefined) return this.#emit("steer", { from, scene: scene.id, data });
    const own = this.choices.some((c) => c.id === choice) && this.#screen.holds.find((h) => h.scene === scene.id);
    if (!own) return;
    own.choice = choice as string;
    this.#changed();
  }
  #lost(): void {
    this.#alone();
    this.#sheet.say("ended");
    void this.#announce();
  }
  /** It is no longer there, nor hears of it. */
  #leave(): void {
    for (const stop of [...this.#stops.splice(0), this.#said, this.#offered]) stop?.();
    this.#said = this.#offered = null;
    this.#at = this.#sent = "";
    this.#pages = [];
    this.#cut = false;
    this.#leading = true;
    keep(null);
    this.#entered?.(true);
  }
  /** By itself, with what it had where it can. */
  #alone(left = false): void {
    const asked = this.#asks !== null;
    const was = this.n > 0;
    this.#leave();
    this.#asks = null;
    this.#guest = false;
    this.#screen.holds = [];
    this.#openHere();
    if (was) this.#emit("connection", { connected: false, left });
    this.#changed();
    if (asked) this.#sheet.say("noJoin");
  }

  // ---- What follows from a change, the person's or another's ----

  /** Whoever took a place at the same moment, and has it, keeps it: this page takes the next that is free. */
  #settle(): void {
    const s = this.#screen;
    if (this.#asks) {
      if (this.#asks.as === "steer" && this.steers) this.be("steer");
      return;
    }
    const held = holders(this.all, this.#scenes);
    const lost = (id: string): boolean => {
      const scene = this.#scenes.find((one) => one.id === id);
      return !scene || !scene.single || held.get(id) !== this.n;
    };
    for (const hold of s.holds.filter((h) => lost(h.scene))) {
      const [next] = this.free;
      if (next) hold.scene = next;
      else s.holds = s.holds.filter((h) => h !== hold);
    }
    if (s.steers && !s.steers.beside && lost(s.steers.scene)) {
      const [next] = this.free;
      if (next) s.steers.scene = next;
      else s.steers = null;
    }
    // What it steers beside somebody has moved to another scene there.
    if (s.steers?.beside && this.#scenes.some((one) => one.single && one.id === s.steers?.scene && !held.has(one.id))) {
      const at = s.steers.of;
      const [scene] = [...held].filter(([, n]) => n === at).map(([id]) => id);
      if (scene) s.steers.scene = scene;
    }
    // Every place is taken, and its app has nothing for who only looks on: the person says what this device is to be.
    if (!s.steers && !s.holds.length && this.n && !this.watches) {
      this.#asks = { of: 0, scene: "", as: "" };
      return;
    }
    if (!s.steers && !shownOn(this.all, this.#scenes, this.n).length) s.shows = "all";
    // Whoever has a place has a choice from the start.
    const { choices } = this;
    for (const own of s.steers ? s.steers.beside ? [] : [s.steers] : s.holds) {
      if (!choices.length || choices.some((c) => c.id === own.choice)) continue;
      const taken = this.#taken(own.scene);
      own.choice = [last(), ...choices.map((c) => c.id)].find((id) => choices.some((c) => c.id === id) && !taken.has(id))
        ?? choices[this.#scenes.findIndex((one) => one.id === own.scene) % choices.length]?.id ?? "";
    }
  }
  /** While this page is cut off it goes by what it knew. */
  #lead(): void {
    if (this.#cut) return;
    const { all } = this;
    const first = this.#pages.find((p) => p.connected && all.some((m) => m.n === p.n && m.screen && !m.screen.steers));
    this.#leading = !this.n || !!first?.you;
  }
  #tell(): void {
    if (!this.#at) return;
    const now = { screen: this.#asks ? null : this.#screen, app: this.#state };
    const text = JSON.stringify(now);
    if (text === this.#sent) return;
    this.#sent = text;
    keep({ at: this.#at, guest: this.#guest, screen: now.screen });
    this.#said = here(this.#at, now, { keep: GRACE, max: MOST });
  }
  #changed(): void {
    this.#settle();
    this.#lead();
    this.#tell();
    this.#emit("members", { members: this.others });
    const now = this.now();
    const text = JSON.stringify(now);
    if (text !== this.#drawn) {
      this.#drawn = text;
      this.#o.draw(now);
    }
    this.#sheet?.draw();
  }
  #shape(): number { return Math.round(innerWidth / Math.max(1, innerHeight) * 100) / 100; }

  /** What this page is to draw. */
  now(): Now {
    const { all, n } = this;
    const { steers } = this.#screen;
    if (this.#asks || steers) return { places: [], steers: this.#asks ? null : steers?.scene ?? null };
    const shown = shownOn(all, this.#scenes, n);
    // One that is only looked at goes where it would leave too little room.
    while (shown.length > 1 && !this.#fits(shown.length)) {
      const last = shown.map((id) => inputs(all, this.#scenes, n, id).length === 0).lastIndexOf(true);
      if (last < 0) break;
      shown.splice(last, 1);
    }
    // Whole pixels, with no gap where two places meet.
    const picks = chosen(all, this.#scenes);
    const px = (percent: number, of: number): number => Math.round(percent * of / 100);
    return {
      steers: null,
      places: split(shown.length, innerWidth / Math.max(1, innerHeight)).map((r, i) => {
        const scene = shown[i] ?? "";
        const by = inputs(all, this.#scenes, n, scene);
        const x = px(r.x, innerWidth), y = px(r.y, innerHeight);
        return { scene, x, y, width: px(r.x + r.w, innerWidth) - x, height: px(r.y + r.h, innerHeight) - y, acts: by.length > 0, by, choice: picks.get(scene) ?? null };
      }),
    };
  }
}

/** Shows the app's scenes on this screen, and on the others the person brings. */
export async function openScreens(o: Options): Promise<Screens> {
  const screens = new Screens(o);
  await screens.start();
  return screens;
}

// ---- The sheet: the same in every app ----

/** The browser's first language the sheet has words for. */
function language(): "en" | "nb" {
  const first = navigator.languages.map((l) => l.slice(0, 2).toLowerCase()).find((l) => ["en", "nb", "nn", "no"].includes(l));
  return first === undefined || first === "en" ? "en" : "nb";
}

const ICONS = {
  here: "M3 5h18v11H3zM9 20h6M12 16v4",
  pad: "M7 7h10c3 0 4 4 4 7s-3 4-5 1l-1-1H9l-1 1c-2 3-5 2-5-1s1-7 4-7zM8 10v2M7 11h2M16 11h.01",
  device: "M8 2h8a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM11 19h2",
  look: "M2 12s4-6.5 10-6.5S22 12 22 12s-4 6.5-10 6.5S2 12 2 12zM12 9.500a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5z",
  add: "M12 5v14M5 12h14",
  before: "M14.5 6L8.500 12l6 6",
  after: "M9.500 6l6 6-6 6",
  close: "M6 6l12 12M18 6L6 18",
  screens: "M3 5h12v9H3zM17 9h4v11h-6v-4M7 18h5",
};

const STYLE = `:host{all:initial}
*{box-sizing:border-box}
.open,dialog{font:500 15px/1.35 system-ui,-apple-system,"Segoe UI",sans-serif;color:#fff;-webkit-text-size-adjust:100%}
button{font:inherit;color:inherit;border:0;background:none;padding:0;cursor:pointer;touch-action:manipulation}
h2,p{margin:0;font:inherit}
[hidden]{display:none!important}
:focus-visible{outline:2px solid #fff;outline-offset:2px}
svg{width:18px;height:18px;flex:none;fill:none;stroke:currentColor;stroke-width:1.7;stroke-linecap:round;stroke-linejoin:round}
.open{position:fixed;z-index:2147483647;top:max(10px,env(safe-area-inset-top));right:max(10px,env(safe-area-inset-right));display:flex;align-items:center;gap:5px;min-width:44px;min-height:44px;justify-content:center;padding:0 13px;border-radius:99px;background:rgba(12,14,18,.62)}
.open:hover{background:rgba(12,14,18,.82)}
.open i{width:10px;height:10px;border-radius:50%;background:var(--c)}
dialog{position:fixed;top:0;right:0;bottom:0;left:0;margin:auto;padding:0;border:0;width:min(660px,calc(100vw - 32px));height:fit-content;max-height:calc(100vh - 24px);border-radius:22px;background:#16181e;box-shadow:0 18px 60px rgba(0,0,0,.4);overflow:hidden;flex-direction:column;gap:18px;padding:18px 22px 20px}
dialog[open]{display:flex}
@supports (height:100dvh){dialog{max-height:calc(100dvh - 24px)}}
dialog::backdrop{background:rgba(12,14,18,.42)}
dialog>*{flex:none}
.head{display:flex;align-items:center;gap:10px;min-height:26px}
h2{font-size:18px;font-weight:650}
.pick{display:flex;min-width:220px;align-items:center;justify-content:space-between;gap:4px;border-radius:12px;background:#262931}
.pick button{width:44px;height:44px;display:grid;place-items:center;flex:none;border-radius:12px}
.pick button:hover{background:#343843}
.pick>span{display:flex;align-items:center;justify-content:center;gap:8px;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pick img{height:32px;max-width:64px;object-fit:contain}
.dim{color:#a9afba;font-size:14px}
.x{margin:-10px -12px -10px auto;width:44px;height:44px;display:grid;place-items:center;border-radius:50%}
.x:hover,.opt:hover{background:rgba(255,255,255,.1)}
.body{flex:0 1 auto;min-height:0;overflow:auto;display:flex;gap:26px;align-items:flex-start;margin:-4px;padding:4px}
.screens{flex:1;min-width:0;display:flex;flex-wrap:wrap;gap:16px;align-items:flex-start}
.screen{display:flex;flex-direction:column;gap:9px;max-width:100%}
.mini{position:relative;border-radius:10px;overflow:hidden;background:#0c0e12}
.slot{position:absolute;display:flex;align-items:center;justify-content:center;gap:7px;background:#1f222a;border:1px solid #0c0e12;isolation:isolate}
.slot::before{content:"";position:absolute;z-index:-1;top:0;right:0;bottom:0;left:0;background:var(--c);opacity:.26}
.slot.far::before{opacity:.09}
button.slot:hover::before{opacity:.42}
button.slot:focus-visible{outline-offset:-3px}
.n{display:inline-grid;place-items:center;flex:none;min-width:24px;height:24px;padding:0 4px;border-radius:99px;background:var(--c);color:var(--t);font-weight:700;font-size:13px}
.wide{display:flex;align-items:center;justify-content:center;gap:7px;min-height:44px;padding:0 12px;border-radius:12px;background:#262931}
.wide:hover{background:#343843}
.seg{display:flex;flex-wrap:wrap;gap:3px;padding:3px;border-radius:12px;background:#262931}
.seg button{flex:1;display:flex;align-items:center;justify-content:center;gap:7px;min-width:42px;min-height:40px;padding:0 9px;border-radius:9px;color:#c3c8d1;font-size:14px}
.seg button:hover{background:#343843}
.seg button[aria-pressed=true]{background:#fff;color:#0c0e12}
.seg button[aria-pressed=false] .n{opacity:.45}
.join{width:132px;flex:none;display:flex;flex-direction:column;gap:10px;text-align:center}
.join .code{display:block;width:132px;height:132px;border-radius:12px;overflow:hidden;background:#fff}
.code img{display:block;width:100%;height:100%}
.none{display:grid;place-items:center;min-height:132px;padding:10px;border-radius:12px;background:#1f222a;color:#c3c8d1;font-size:14px}
.go{min-height:48px;border-radius:14px;background:#fff;color:#0c0e12;font-weight:650;font-size:16px}
.go:hover{background:#e4e7ec}
.way{display:flex;align-items:center;gap:14px;width:100%;min-height:84px;padding:12px 16px;border-radius:16px;text-align:left;background:#262931}
.way:hover{background:#343843}
.way svg{width:34px;height:34px;stroke-width:1.4}
.way b{display:block;font-size:17px;font-weight:650}
.opt{display:flex;align-items:center;gap:12px;width:100%;min-height:48px;padding:0 12px;border-radius:11px;text-align:left}
.list{display:flex;flex-direction:column;gap:4px}
.ask{display:flex;flex-direction:column;gap:12px}
.big{display:block;margin:auto;width:min(74vh,100%);aspect-ratio:1;border-radius:14px;overflow:hidden;background:#fff}
.big img{display:block;width:100%;height:100%}
input{width:100%;min-height:40px;padding:0 8px;border:1px solid #555b68;border-radius:9px;background:#0c0e12;color:#fff;font:inherit;font-size:16px}
@media (max-width:560px){
dialog{width:100vw;max-width:100vw;margin:auto 0 0;border-radius:22px 22px 0 0;padding:16px 18px max(18px,env(safe-area-inset-bottom))}
.body{flex-direction:column;align-items:stretch;gap:18px}
.screens{justify-content:center}.screen.me{align-items:center}
.join{width:auto;flex-direction:row;align-items:center;text-align:left}
.join .code{width:104px;height:104px;flex:none}.join>div:last-child{flex:1;display:flex;flex-direction:column;gap:10px}
.none{min-height:64px;flex:1}
}
@media (min-width:561px){.join>div:last-child{display:flex;flex-direction:column;gap:10px}}
@media (forced-colors:active){dialog,button,.none{border:1px solid}.n,.open i{forced-color-adjust:none}.seg button[aria-pressed=true]{background:Highlight;color:HighlightText;forced-color-adjust:none}}`;

type Attrs = Record<string, string | boolean | (() => void)>;
function el(tag: string, attrs: Attrs = {}, ...children: (Node | string | false | null | undefined)[]): HTMLElement {
  const made = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) {
    if (typeof value === "function") made.addEventListener("click", value);
    else if (value === true) made.setAttribute(name, "");
    else if (value !== false) made.setAttribute(name, value);
  }
  for (const child of children) if (child) made.append(child);
  return made;
}
function picture(name: keyof typeof ICONS): SVGElement {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("aria-hidden", "true");
  const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
  path.setAttribute("d", ICONS[name]);
  svg.append(path);
  return svg;
}
/** A scene's colour, and the ink that is read on it. */
function paint({ color = "#ffffff" }: Scene): string {
  const [r = 0, g = 0, b = 0] = [1, 3, 5].map((i) => parseInt(color.slice(i, i + 2), 16));
  return `--c:${color};--t:${r * 0.3 + g * 0.59 + b * 0.11 > 120 ? "#0c0e12" : "#ffffff"}`;
}

class Sheet {
  readonly #s: Screens;
  readonly #w: Words;
  readonly #root: ShadowRoot;
  readonly #button: HTMLElement;
  readonly #dialog: HTMLDialogElement;
  readonly #status = el("p", { role: "status", class: "dim", hidden: true });
  #pop: Pop = null;
  #failed = false;
  #link: string | null = null;
  #picture = "";
  #typed = false;
  /** The page the link opens. */
  #offered = "";
  #note: "" | "copied" | "ended" | "noJoin" = "";
  #pads = new Map<number, boolean>();
  #polling = 0;
  /** The person chose to go on by themselves, though there is another screen. */
  #apart = false;
  #told = false;

  constructor(screens: Screens, words: Words, button: boolean) {
    this.#s = screens;
    this.#w = words;
    const host = document.createElement("webapps-screens");
    this.#root = host.attachShadow({ mode: "closed" });
    this.#button = el("button", { class: "open", type: "button", "aria-haspopup": "dialog", hidden: !button, click: () => this.open() });
    this.#dialog = el("dialog", { "aria-label": words.title }) as HTMLDialogElement;
    // Escape, and a phone's Back, close what is on top.
    this.#dialog.addEventListener("cancel", (e) => {
      e.preventDefault();
      this.#back();
    });
    // A browser may close it all the same when Escape is pressed twice.
    this.#dialog.addEventListener("close", () => {
      this.#pop = null;
      this.draw();
    });
    this.#dialog.addEventListener("click", (e) => { if (e.target === this.#dialog && this.#outside(e)) this.#back(); });
    this.#dialog.addEventListener("keydown", (e) => {
      // The app under it hears none of what is typed here.
      e.stopPropagation();
      const way = ({ ArrowRight: [1, 0], ArrowLeft: [-1, 0], ArrowDown: [0, 1], ArrowUp: [0, -1] } as Record<string, [number, number]>)[e.key];
      if (!way || (e.target as Element).tagName === "INPUT") return;
      e.preventDefault();
      this.#move(...way);
    });
    this.#root.append(el("style", {}, STYLE), this.#button, this.#dialog);
    document.documentElement.append(host);
  }

  get button(): boolean { return !this.#button.hidden; }
  set button(shown: boolean) { this.#button.hidden = !shown; }
  /** Whether something happened in the sheet or on its button, and not in the app. */
  has(e: Event): boolean { return e.composedPath().includes(this.#root.host); }

  open(): void {
    this.#note = "";
    this.#pop = null;
    if (!this.#dialog.open) this.#dialog.showModal();
    void this.#gather();
    this.draw();
    this.#focus(".go");
    this.#poll();
  }
  say(note: "ended" | "noJoin"): void {
    this.#note = note;
    if (!this.#dialog.open) this.#dialog.showModal();
    this.draw();
    this.#poll();
  }
  async #gather(): Promise<void> {
    this.#failed = false;
    if (!this.#s.n && !this.#apart) {
      await this.#s.look();
      if (this.#s.near && this.#dialog.open) return this.#s.come();
    }
    this.#failed = !await this.#s.together();
    this.draw();
  }
  #back(): void {
    if (this.#pop) this.#pop = null;
    else if (this.#s.asks) return; // it has to be something
    else return this.close();
    this.draw();
  }
  close(): void {
    this.#pop = null;
    this.#note = "";
    this.#dialog.close();
    this.draw();
  }
  #outside({ clientX: x, clientY: y }: MouseEvent): boolean {
    const r = this.#dialog.getBoundingClientRect();
    return x < r.left || x > r.right || y < r.top || y > r.bottom;
  }
  #focus(to: string): void { this.#dialog.querySelector<HTMLElement>(to)?.focus({ preventScroll: true }); }

  /** Moves the focus as a remote's or a gamepad's cross would. */
  #move(dx: number, dy: number): void {
    const all = [...this.#dialog.querySelectorAll<HTMLElement>("button")];
    const from = this.#root.activeElement;
    const middle = (e: Element): [number, number] => {
      const r = e.getBoundingClientRect();
      return [r.x + r.width / 2, r.y + r.height / 2];
    };
    if (!from || !all.includes(from as HTMLElement)) return all[0]?.focus();
    const [x, y] = middle(from);
    let best: HTMLElement | null = null, least = Infinity;
    for (const one of all) {
      const [a, b] = middle(one);
      const ahead = (a - x) * dx + (b - y) * dy;
      const cost = ahead + 2 * (Math.abs((a - x) * dy) + Math.abs((b - y) * dx));
      if (one !== from && ahead > 4 && cost < least) [best, least] = [one, cost];
    }
    best?.focus();
  }

  /** Gamepads are asked only while the sheet is open: the app has them otherwise. */
  #poll(): void {
    cancelAnimationFrame(this.#polling);
    if (!this.#dialog.open) return this.#pads.clear();
    for (const pad of navigator.getGamepads?.() ?? []) {
      if (!pad) continue;
      const pressed = (i: number): boolean => pad.buttons[i]?.pressed ?? false;
      const any = pad.buttons.some((b) => b.pressed);
      const before = this.#pads.get(pad.index);
      this.#pads.set(pad.index, any);
      if (!any || before !== false) continue; // held since before the sheet opened, or since the last look
      if (this.#pop === "add") {
        if (this.#s.screen.holds.some((h) => h.by === "pad:" + pad.index)) continue;
        this.#pop = null;
        this.#s.add("pad:" + pad.index);
      } else if (pressed(12)) this.#move(0, -1);
      else if (pressed(13)) this.#move(0, 1);
      else if (pressed(14)) this.#move(-1, 0);
      else if (pressed(15)) this.#move(1, 0);
      else if (pressed(1)) this.#back();
      else if (pressed(0)) (this.#root.activeElement as HTMLElement | null)?.click();
    }
    this.#polling = requestAnimationFrame(() => this.#poll());
  }

  #scene(id: string): Scene { return this.#s.scenes.find((s) => s.id === id) ?? { id, mark: "?", name: id }; }
  #mark(scene: Scene): HTMLElement { return el("span", { class: "n", style: paint(scene) }, scene.mark.slice(0, 2)); }

  /** The link follows what it is for, and is first asked for when it is on the screen. */
  #offer(): void {
    const scene = typeof this.#pop === "object" && this.#pop ? this.#pop.scene : "";
    const page = this.#s.asks ? null : this.#s.link(scene);
    if (page && (page === this.#offered || !this.#dialog.open)) return;
    this.#offered = page ?? "";
    this.#link = null;
    this.#typed = false;
    if (page) this.#s.offer(page, (link, picture) => {
      this.#link = link;
      this.#picture = picture;
      this.draw();
    });
  }
  #share(): void {
    const url = this.#link;
    if (!url) return;
    const copy = async (): Promise<void> => {
      try {
        await navigator.clipboard.writeText(url);
        this.#note = "copied";
      } catch {
        this.#typed = true; // to be copied by hand
      }
      this.draw();
    };
    if (typeof navigator.share === "function" && navigator.maxTouchPoints > 0) {
      navigator.share({ url }).catch((err: unknown) => { if (!(err instanceof DOMException && err.name === "AbortError")) void copy(); });
    } else void copy();
  }

  draw(): void {
    const { all, scenes } = this.#s;
    const w = this.#w;
    const held = scenes.filter((s) => s.single && holders(all, scenes).has(s.id));
    const others = all.filter((m) => m.n !== this.#s.n && m.screen && !m.screen.steers).length;
    // The button has a dot for each place that is taken, or else for each screen there is.
    const joins = this.#s.near && !this.#apart;
    const dots = joins ? [el("span", {}, w.join)] : held.length > 1 ? held.map((s) => el("i", { style: paint(s) })) : others && !held.length ? [el("span", {}, String(others + 1))] : [];
    this.#button.setAttribute("aria-label", joins ? w.join : w.title + (dots.length ? ": " + (held.length || others + 1) : ""));
    this.#button.replaceChildren(picture("screens"), ...dots);
    if (this.#s.asks && !this.#s.comes && !this.#dialog.open) this.#dialog.showModal(), this.#poll();
    this.#offer();
    if (this.#told !== this.#dialog.open) this.#s.over(this.#told = this.#dialog.open);
    if (!this.#dialog.open) return;

    const note = this.#note ? w[this.#note] : this.#s.cut ? w.cut : "";
    this.#status.hidden = !note;
    if (this.#status.textContent !== note) this.#status.textContent = note;
    const at = (this.#root.activeElement as HTMLElement | null)?.dataset["k"];
    const inPop = this.#dialog.dataset["pop"] ?? "";
    this.#dialog.dataset["pop"] = this.#pop ? JSON.stringify(this.#pop) : this.#s.asks ? "asks" : "";
    this.#dialog.replaceChildren(...(this.#s.asks ? this.#asking() : this.#pop ? this.#popped(this.#pop) : this.#whole()));
    const same = at && inPop === this.#dialog.dataset["pop"] ? [...this.#dialog.querySelectorAll<HTMLElement>("[data-k]")].find((e) => e.dataset["k"] === at) : null;
    if (same) same.focus({ preventScroll: true });
    else if (!this.#root.activeElement || this.#root.activeElement === this.#dialog) this.#focus(this.#pop || this.#s.asks ? ".way,.opt,.big" : ".go");
  }

  #head(title: string, extra?: string): HTMLElement {
    return el("div", { class: "head" }, el("h2", {}, title), extra && el("span", { class: "dim" }, extra),
      !this.#s.asks && el("button", { class: "x", type: "button", "data-k": "close", "aria-label": this.#w.close, click: () => this.#back() }, picture("close")));
  }

  /** What somebody who came by a link chooses first. */
  #asking(): Node[] {
    const w = this.#w;
    const way = (what: "here" | "steer", art: keyof typeof ICONS, name: string, about: string): HTMLElement =>
      el("button", { class: "way", type: "button", "data-k": what, click: () => {
        this.#s.be(what);
        if (!this.#s.asks) this.close();
      } }, picture(art), el("span", {}, el("b", {}, name), el("span", { class: "dim" }, about)));
    const { vacant } = this.#s;
    const steer = this.#s.steers && vacant && way("steer", "device", w.steer, w.steerAbout);
    const here = vacant ? way("here", "here", w.here, w.hereAbout) : this.#s.watches && way("here", "look", w.watch, w.watchAbout);
    // A small one beside another screen is most often its remote. Small is this page, not the device: it may be one
    // pane of several, which no page is told.
    const small = Math.min(innerWidth, innerHeight) < 600;
    const waits = !this.#s.n;
    return [this.#head(document.title || w.join, vacant && this.#s.free[0] ? this.#scene(this.#s.free[0]).name : ""), this.#status,
      waits ? el("p", { class: "dim" }, "…") : el("div", { class: "ask" }, ...(small ? [steer, here] : [here, steer]).filter((one): one is HTMLElement => !!one),
        !here && el("p", { class: "none", style: "min-height:84px" }, w.full),
        el("button", { class: "wide", type: "button", "data-k": "alone", click: () => {
          this.#apart = true;
          this.#s.leave();
          this.close();
        } }, w.alone))];
  }

  #popped(pop: Exclude<Pop, null>): Node[] {
    const w = this.#w;
    if (pop === "code") return [this.#head(w.scan), this.#code(true)];
    const option = (key: string, art: keyof typeof ICONS, text: string, does: () => void): HTMLElement =>
      el("button", { class: "opt", type: "button", "data-k": key, click: () => {
        this.#pop = null;
        does();
        this.draw();
      } }, picture(art), text);
    if (pop === "add") {
      const [free] = this.#s.free;
      if (!free) return this.#whole();
      return [this.#head(this.#scene(free).name), this.#status, el("div", { class: "list" },
        el("p", { class: "opt" }, picture("pad"), w.addPad),
        option("device", "device", w.addDevice, () => { this.#pop = "code"; }),
        this.#s.shares && option("here", "here", w.addHere, () => this.#s.add("here")))];
    }
    const scene = this.#scene(pop.scene);
    const last = this.#s.screen.holds.length < 2 && !this.#s.guest;
    return [this.#head(scene.name), this.#status,
      ...(this.#s.steerable ? [el("p", { class: "dim" }, w.withDevice), this.#code(true)] : []),
      el("div", { class: "list" }, !last && option("remove", "close", w.remove, () => this.#s.give(scene.id)))];
  }

  #whole(): Node[] {
    const w = this.#w;
    const { screen, all, n, scenes } = this.#s;
    const screens = all.filter((m) => m.n !== n && m.screen && !m.screen.steers);
    const single = scenes.filter((s) => s.single);
    const taken = single.length - this.#s.free.length;
    const be = (what: "here" | "steer", name: string): HTMLElement =>
      el("button", { type: "button", "data-k": "be-" + what, "aria-pressed": String((what === "steer") === !!screen.steers), click: () => this.#s.be(what) }, name);
    return [
      this.#head(w.title, single.length ? `${taken}/${single.length}` : screens.length ? String(screens.length + 1) : ""),
      this.#status,
      ...(this.#s.guest && this.#s.steers && screen.holds.length < 2 ? [el("div", { class: "seg", role: "group", "aria-label": w.device }, be("here", w.here), be("steer", w.steer))] : []),
      el("div", { class: "body" },
        el("div", { class: "screens" }, screen.steers ? this.#picks().length > 0 && el("div", { class: "screen me" }, ...this.#picks()) : this.#mini({ n, connected: true, screen }, true), ...screens.map((m) => this.#mini(m, false))),
        this.#joining()),
      el("div", { style: "display:flex;gap:10px" },
        this.#s.guest && el("button", { class: "wide", type: "button", "data-k": "leave", click: () => {
          this.#s.leave();
          this.close();
        } }, w.leave),
        el("button", { class: "go", style: "flex:1", type: "button", "data-k": "go", click: () => this.close() }, w.done)),
    ];
  }

  /** What each player at this device has picked, with the way to another. */
  #picks(): HTMLElement[] {
    const w = this.#w;
    const { picks, choices } = this.#s;
    return picks.map(({ scene, choice }) => {
      const { name = choice, picture: image } = choices.find((c) => c.id === choice) ?? {};
      const arrow = (key: "before" | "after", way: 1 | -1): HTMLElement =>
        el("button", { type: "button", "data-k": key + "-" + scene, "aria-label": w[key], click: () => this.#s.step(scene, way) }, picture(key));
      return el("div", { class: "pick", role: "group", "aria-label": this.#scene(scene).name }, arrow("before", -1),
        el("span", { "aria-live": "polite" }, picks.length > 1 && this.#mark(this.#scene(scene)), image && el("img", { src: image, alt: "" }), name), arrow("after", 1));
    });
  }

  /** A screen drawn small, split as it is. */
  #mini(m: Told, me: boolean): HTMLElement {
    const w = this.#w;
    const { all, scenes, screen } = this.#s;
    const shape = m.screen?.shape ?? 1.6;
    const wide = Math.min(me ? 200 : 104, (me ? 124 : 72) * shape);
    const shown = shownOn(all, scenes, m.n);
    const slots = split(shown.length, shape).map((r, i) => {
      const scene = this.#scene(shown[i] ?? "");
      const by = inputs(all, scenes, m.n, scene.id);
      const art = !by.length ? "look" : by.some((b) => b.startsWith("device")) ? "device" : by[0]?.startsWith("pad") ? "pad" : "here";
      const own = me && !!scene.single && screen.holds.some((h) => h.scene === scene.id);
      return el(own ? "button" : "span", {
        class: by.length ? "slot" : "slot far", style: `${paint(scene)};left:${r.x}%;top:${r.y}%;width:${r.w}%;height:${r.h}%`,
        ...(own ? { type: "button", "data-k": "scene-" + scene.id, click: () => {
          this.#pop = { scene: scene.id };
          this.draw();
        } } : { role: "img" }),
        "aria-label": scene.name + (by.length ? "" : ", " + w.other),
      }, this.#mark(scene), me && wide / (shown.length > 1 ? 2 : 1) > 60 && picture(art));
    });
    const mini = el("div", { class: "mini", style: `width:${Math.round(wide)}px;height:${Math.round(wide / shape)}px` }, ...slots);
    if (!me) return el("div", { class: "screen" }, mini, el("p", { class: "dim" }, w.screen + (m.connected ? "" : " …")));
    // What there is to choose from: the scenes somebody has, and those that all may use.
    const held = holders(all, scenes);
    const choice = scenes.filter((s) => !s.single || held.has(s.id));
    const own = choice.filter((s) => s.single && inputs(all, scenes, m.n, s.id).length);
    const look = screen.shows === "all";
    return el("div", { class: "screen me" }, mini, ...this.#picks(),
      this.#s.free.length > 0 && screen.holds.length < MAX_PANES && el("button", { class: "wide", type: "button", "data-k": "add", click: () => {
        this.#pop = "add";
        this.draw();
      } }, picture("add"), w.add),
      choice.length > own.length && choice.length > 1 && (this.#s.fits || shown.length > own.length) && el("div", { class: "seg", role: "group", "aria-label": w.shows },
        (look || this.#s.fits) && el("button", { type: "button", "data-k": "show-all", "aria-pressed": String(look), click: () => this.#s.show("all") }, w.all),
        ...choice.filter((s) => !own.includes(s) && (this.#s.fits || shown.includes(s.id))).map((s) => el("button", { type: "button", "data-k": "show-" + s.id, "aria-label": s.name,
          "aria-pressed": String(shown.includes(s.id)), click: () => this.#s.show(s.id) }, this.#mark(s)))));
  }

  /** The code and the link, or why there is none. */
  #joining(): HTMLElement {
    const w = this.#w;
    if (this.#failed && !this.#s.n) return el("div", { class: "join" }, el("div", { class: "none" }, w.noJoin),
      el("div", {}, el("button", { class: "wide", style: "width:100%", type: "button", "data-k": "again", click: () => void this.#gather() }, w.again)));
    if (this.#link === "") return el("div", { class: "join" }, el("div", { class: "none" }, w.noReach));
    return el("div", { class: "join" }, this.#code(false), el("div", {},
      el("p", {}, this.#s.vacant ? w.scan : w.full),
      this.#link && el("button", { class: "wide", style: "width:100%", type: "button", "data-k": "share", click: () => this.#share() }, w.share),
      this.#typed && this.#field()));
  }
  #field(): HTMLElement {
    const field = el("input", { readonly: true, value: this.#link ?? "", "aria-label": this.#w.share, "data-k": "field" }) as HTMLInputElement;
    field.addEventListener("focus", () => field.select());
    return field;
  }
  #code(big: boolean): HTMLElement {
    const w = this.#w;
    if (!this.#link) return el("div", { class: "none" }, this.#link === "" ? w.noReach : this.#failed ? w.noJoin : w.loading);
    return el("button", { class: big ? "big" : "code", type: "button", "data-k": "code", "aria-label": big ? w.smaller : w.bigger, click: () => {
      this.#pop = big ? null : "code";
      this.draw();
    } }, el("img", { src: this.#picture, alt: "" }));
  }
}
