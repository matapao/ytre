// One app on several screens: what an app's page imports, as
// `import { openScreens } from "/.webapps/screens.js"`. The app says which
// scenes it has, each a way to look at its content that any screen may show.
// Every screen chooses for itself which of them it shows and where, split as
// the shell splits its own stage (split.ts). It tells the others what it chose,
// and is never told. The screens meet in a namespace of their own (app.ts) from
// when the person first asks for it: until then a page says nothing of itself.
// It knows no app: what a scene holds and what an input does to it are the
// app's. An app that also runs without a shell can carry a copy of this and of
// split.ts. In a shell the copy leaves it to the shell's own, and elsewhere it
// is one device alone, split the same way.

import type { Page, Status, Ways } from "./app.js";
import { type Act, ADD, arrange, type Child, CLOSE, drawing, el, fits, FLAT, head, isLayout, language, type Laid, lay, type Lies, MAX_PANES, named, openSplit, paint, type Pane, Sheet,
  sizesFor, type Split, STYLE, suited } from "./split.js";

/** What the shell serves beside this. A copy that an app carries has none, and no other device to reach. */
type Shell = typeof import("./app.js");
const SERVED = "/.webapps/", COPY = !new URL(import.meta.url).pathname.startsWith(SERVED);
const served = <T>(name: string): Promise<T> => import(/* @vite-ignore */ SERVED + name) as Promise<T>;
/** The computer's own name for the app, which leads no other device to it. */
const ON_COMPUTER = /\.localhost$/.test(location.hostname);
/** A page that came over the computer's own network, as a code was scanned. */
const SCANNED = !ON_COMPUTER && location.protocol === "http:";
const fail = (code: "invalid" | "limit", text: string): Error => Object.assign(new Error(text), { code });

/** Something the app can show, on any screen. */
export interface Scene {
  /** Up to 24 of a-z, 0-9 and dashes. */
  id: string;
  /** One or two characters, drawn on its mark. */
  mark: string;
  name: string;
  /** #rrggbb: the shell's own by default. */
  color?: string;
  /** One screen at a time acts in it. Otherwise every screen that shows it does. */
  single?: boolean;
  /** There is nothing to see in it now. It takes no part of a screen that has another, and whoever acts in it keeps it. */
  empty?: boolean;
}

/** One of the things whoever takes a single scene picks among, such as a figure. */
export interface Choice {
  /** Up to 24 of a-z, 0-9 and dashes. */
  id: string;
  name: string;
  /** Its picture's address. */
  picture?: string;
}

/** Where the app draws a scene, in pixels of the area. */
export interface Place {
  scene: string;
  x: number;
  y: number;
  width: number;
  height: number;
  /** It is to be drawn upside down, for whoever sits across the table. */
  turned: boolean;
  /** Whether this screen acts in it, or only looks on. */
  acts: boolean;
  /** What acts in it here: "here", "here:2" for the next at the same device, "pad:0" for the browser's gamepad 0, "device:3" for member 3. */
  by: string[];
  /** The one of Options.choices that whoever has it picked. */
  choice: string | null;
}

/** How a device has a scene: it acts in it, only looks on, or steers it on another screen. */
export type As = "act" | "look" | "steer";

export interface Now {
  places: Place[];
  /** The scene this device steers on another screen, whose controls the app draws. It has no places then. */
  steers: string | null;
}

export interface Options {
  scenes: Scene[];
  /** The element the scenes are drawn in, which is positioned: the whole page by default. */
  area?: HTMLElement;
  /**
   * What each single scene is given one of, at once: the one last picked on
   * that device, or else the next nobody has. The sheet changes it.
   */
  choices?: Choice[];
  /**
   * Makes the element that shows a scene on this device, such as a frame with
   * a page of the app's: one for each way to have it. It is put where the
   * scene's place is, or over the whole area on a device that steers, and is
   * taken away when that ends. Null, or without it, the app draws at the
   * place itself.
   */
  view?: (scene: string, as: As) => HTMLElement | null;
  /** Called at once, and whenever a place, a scene or an input changes. */
  draw?: (now: Now, screens: Screens) => void;
  /** The app has controls to draw for a device that steers another screen. */
  steer?: boolean;
  /** The app can draw a scene upside down (Place.turned). */
  turn?: boolean;
  /** The app can draw all its scenes here in one picture too, and does until the person gives each a part of the area (Screens.one). */
  one?: boolean;
  /** Draw no button at first: Screens.button shows it, as an app does that needs its corner at times. */
  button?: boolean;
  /** False: who finds every place taken isn't offered to look on. */
  watch?: boolean;
  /** False: a second person can't act at the same keys or fingers, only with a gamepad or a device of their own. */
  share?: boolean;
  /** The least width and height a scene needs, in pixels: the lines stop there where there is room for it, and one that this
   *  screen only looks at isn't shown in less. */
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
    title: "Screens", close: "Close", done: "Done", here: "Join here", hereAbout: "{name} gets a view of its own, on this device",
    hereAny: "With a view of its own, on this device", steer: "Controller", steerAbout: "Steer {name} from here, and watch the other screen",
    ownAbout: "See and steer {name} here, on this device",
    watch: "Watch", watchAbout: "Every place is taken. Look on until one is free.", join: "Join", alone: "On my own", add: "Add someone here",
    all: "All", shows: "Show here", own: "Own view", mine: "This screen", screen: "Another screen", device: "This device", steering: "You steer {name} on the other screen",
    scan: "Scan to join", scanAbout: "With a view of its own, or as a controller", scanAny: "With a view of its own",
    share: "Share link", copied: "Link copied", bigger: "Show the code larger", smaller: "Show the code smaller",
    noReach: "Other devices can’t reach this app yet. This computer isn’t on a network.", noJoin: "Other devices can’t join now.",
    notYet: "Phones can’t join yet.", letIn: "Let phones join", paired: "Only devices you have paired can use this code.",
    onComputer: "The code on the computer lets others join.",
    sameNet: "On the same Wi-Fi or network as this computer", anyNet: "From anywhere, over the internet", otherWay: "Not opening? Try another code",
    again: "Try again", full: "Every place is taken", addPad: "Gamepad: press any button", addDevice: "Phone as controller: scan a code", addHere: "Share this device",
    withDevice: "Use a phone as controller", withDeviceAbout: "Scan with the phone. It steers {name}, shown on this screen.",
    remove: "Leave this place", before: "Previous", after: "Next", leave: "Leave",
    cut: "Connecting again …", ended: "The others are gone. You go on by yourself.", other: "on another screen", loading: "Making a code …",
  },
  nb: {
    title: "Skjermer", close: "Lukk", done: "Ferdig", here: "Bli med her", hereAbout: "{name} får en egen visning, på denne enheten",
    hereAny: "Med en egen visning, på denne enheten", steer: "Kontroller", steerAbout: "Styr {name} herfra, og se på den andre skjermen",
    ownAbout: "Se og styr {name} her, på denne enheten",
    watch: "Se på", watchAbout: "Alle plassene er tatt. Se på til en blir ledig.", join: "Bli med", alone: "For meg selv", add: "Legg til noen her",
    all: "Alle", shows: "Vis her", own: "Egen visning", mine: "Denne skjermen", screen: "En annen skjerm", device: "Denne enheten", steering: "Du styrer {name} på den andre skjermen",
    scan: "Skann for å bli med", scanAbout: "Med en egen visning, eller som kontroller", scanAny: "Med en egen visning",
    share: "Del lenke", copied: "Lenken er kopiert", bigger: "Vis koden større", smaller: "Vis koden mindre",
    noReach: "Andre enheter når ikke denne appen ennå. Datamaskinen er ikke på et nettverk.", noJoin: "Andre enheter kan ikke bli med nå.",
    notYet: "Telefoner kan ikke bli med ennå.", letIn: "La telefoner bli med", paired: "Bare enheter du har koblet til, kan bruke denne koden.",
    onComputer: "Koden på datamaskinen slipper inn andre.",
    sameNet: "På samme Wi-Fi eller nettverk som denne datamaskinen", anyNet: "Fra hvor som helst, over internett", otherWay: "Åpnes den ikke? Prøv en annen kode",
    again: "Prøv igjen", full: "Alle plassene er tatt", addPad: "Spillkontroll: trykk på en knapp", addDevice: "Telefon som kontroller: skann en kode", addHere: "Del denne enheten",
    withDevice: "Bruk en telefon som kontroller", withDeviceAbout: "Skann med telefonen. Den styrer {name}, som vises på denne skjermen.",
    remove: "Forlat plassen", before: "Forrige", after: "Neste", leave: "Forlat",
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
  /** Which of its scenes is where, and how they lie: without it, as suits that many on such a screen. */
  split?: Lies;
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
  const { shows, holds, steers, shape, used, split } = record(told);
  if (shows !== "all" && !Array.isArray(shows) || !Array.isArray(holds)) return null;
  const s = record(steers), { layout, sizes, panes, one } = record(split);
  return {
    shows: shows === "all" ? "all" : (shows as unknown[]).filter(isID).slice(0, MOST_SCENES),
    holds: holds.map(record).filter((h): h is Record<string, unknown> & Hold => isID(h["scene"]) && typeof h["by"] === "string" && BY.test(h["by"]))
      .slice(0, MAX_PANES).map(({ scene, by, choice }) => ({ scene, by, ...(isID(choice) ? { choice } : {}) })),
    steers: isID(s["scene"]) && Number.isInteger(s["of"])
      ? { scene: s["scene"], of: s["of"] as number, beside: s["beside"] === true, ...(isID(s["choice"]) ? { choice: s["choice"] } : {}) } : null,
    shape: typeof shape === "number" && shape > 0.1 && shape < 10 ? shape : 1.6,
    used: used === true,
    ...(isLayout(layout) && Array.isArray(sizes) && Array.isArray(panes) ? { split: { layout, sizes: sizes.slice(0, MAX_PANES).map(Number), panes: panes.filter(isID).slice(0, MAX_PANES), ...(one === true && { one }) } } : {}),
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
  const every = [...acts, ...rest], seen = every.filter((id) => !scenes.find((s) => s.id === id)?.empty);
  const some = new Set((seen.length ? seen : every).slice(0, MAX_PANES));
  return scenes.filter((s) => some.has(s.id)).map((s) => s.id);
}

/** The scene a screen has that no other device or gamepad acts in: a device that comes to steer that screen has it too. */
export function lone(all: readonly Told[], scenes: readonly Scene[], n: number): string {
  const screen = all.find((m) => m.n === n)?.screen;
  return screen?.holds.find((h) => inputs(all, scenes, n, h.scene).join() === "here")?.scene ?? "";
}
/** The same where nobody uses the screen itself either, as on a television: any device that comes to steer takes it up. */
export function unused(all: readonly Told[], scenes: readonly Scene[], n: number): string {
  return all.find((m) => m.n === n)?.screen?.used ? "" : lone(all, scenes, n);
}

/** The scenes on another's screen, in their order there, and how they lie. */
export function lying(shown: readonly string[], { shape, split }: Pick<Screen, "shape" | "split">): Lies {
  if (split && split.panes.length === shown.length && shown.every((id) => split.panes.includes(id)))
    return { ...split, sizes: sizesFor(split.layout, shown.length, split.sizes) };
  return { panes: [...shown], layout: suited(shown.length, shape), sizes: [] };
}

// ---- The link to a screen: what it says beside the invitation in it (app.ts), which a page takes out of its address ----

/** `as`: what the one who comes is, without being asked. "first" steers the screen itself, also where somebody uses it. */
interface Way { of: number; scene: string; as: "" | "steer" | "first" }
const FIELD = "webapps.screens";

/** Reads which screen a link leads to, or null. */
export function wayIn(hash: string): Way | null {
  const [of = "", scene = "", as = "", ...more] = (new URLSearchParams(hash.replace(/^#/, "")).get(FIELD) ?? "").split("~");
  if (!/^\d{1,3}$/.test(of) || scene && !ID.test(scene) || as && as !== "steer" && as !== "first" || more.length) return null;
  return { of: Number(of), scene, as: as as Way["as"] };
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
/** The same app can be open more than once in a tab, and the shell calls its second frame app.2. */
const TAB = () => KEY + (/\.[2-9]$/.exec(window.name)?.[0] ?? "");
function kept(): Kept | null {
  try {
    const { at, guest, screen } = record(JSON.parse(sessionStorage.getItem(TAB()) ?? "null"));
    return typeof at === "string" && GROUP.test(at) ? { at, guest: guest === true, screen } : null;
  } catch {
    return null; // no storage, or something else's
  }
}
function keep(k: Kept | null): void {
  try {
    if (k) sessionStorage.setItem(TAB(), JSON.stringify(k));
    else sessionStorage.removeItem(TAB());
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

const framed = (e?: HTMLElement | null): HTMLIFrameElement | null => e?.localName === "iframe" ? e as HTMLIFrameElement : null;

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
/** What the sheet shows in place of the whole: the code to join by, the ways to add somebody here, or the code that makes a
 * phone the controller of a scene here, or of one more ("") until there are more than `had` that steer here. */
type Pop = "code" | "add" | { scene: string; had: number } | null;

export class Screens {
  readonly #o: Options;
  readonly #shell: Shell | null;
  readonly #split: Split;
  readonly #sheet: Panel;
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
  /** The app's elements for the scenes here, by the scene and how this device has it (Options.view). */
  readonly #views = new Map<string, HTMLElement | null>();
  /** Where the split has the scenes, in an area of that size. */
  #laid: readonly Laid[] = [];
  #size = "";
  #laying = false;
  #state: unknown = null;
  #sent = "";
  #drawn = "";
  #handlers = new Map<keyof ScreensEvents, Set<(e: never) => void>>();

  constructor(o: Options, shell: Shell | null) {
    this.#o = o;
    this.#shell = shell;
    this.#check(o.scenes);
    if (o.choices && (o.choices.length > MOST_SCENES || !o.choices.every((c) => ID.test(c.id))))
      throw fail("invalid", "An app has up to 32 choices, each with an id of up to 24 of a-z, 0-9 and dashes.");
    this.#screen = { shows: [], holds: [], steers: null, shape: 1.6, used: false };
    this.#openHere();
    this.#split = openSplit({
      ...(o.area && { area: o.area }), ...(o.turn && { turn: true }), ...(o.one && { one: true }), ...(o.least && { least: o.least }), keep: "screens", acts: (pane) => this.#sheet.acts(pane), menu: { open: () => this.#sheet.open(true), draw: () => this.#sheet.draw() },
      draw: (laid) => {
        this.#laid = laid;
        if (this.#laying) return;
        if (this.#split.size.join() === this.#size) this.#draw();
        else this.#changed(); // another size may have room for more, or for less
      },
      changed: () => this.#changed(),
    });
    this.#sheet = new Panel(this, { ...WORDS[language()], ...o.words }, o.button !== false);
    this.#split.handle = this.#sheet.button;
    this.#uses(window, "keydown", "pointerdown", "gamepadconnected");
  }
  /** Hears when somebody uses the app here. */
  #uses(page: Window, ...types: string[]): void {
    const used = (e: Event): void => {
      if (this.#screen.used || this.#sheet.has(e)) return;
      this.#screen.used = true;
      this.#changed();
    };
    for (const type of types) page.addEventListener(type, used, { capture: true, passive: true });
  }

  /** As the page loads: along with whoever sent its link, or back to where it was. */
  async start(): Promise<void> {
    if (!this.#shell) return this.#changed();
    const way = takeWay();
    const before = way ? null : kept();
    if (way) await this.#come(this.#shell.invited, way);
    else if (before) {
      const screen = screenOf(before.screen);
      if (screen) this.#screen = screen;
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
    if (!this.#shell || !this.#o.steer || this.#guest || parent === window) return;
    const to = await publicHome();
    if (!to || !await this.together()) return;
    const link = this.link("", "first");
    if (link) this.#stops.push(this.#shell.invite(this.#at, link, (url) => { if (url) parent.postMessage({ type: "webapps.controller", url }, to); }));
  }

  /** Has it told whether others of the person's devices are together in this page of the app, from now on: resolves once it
   * is known. Among strangers only a link leads to anybody. */
  look(): Promise<void> {
    const shell = this.#shell;
    if (!shell) return Promise.resolve();
    return this.#looks ??= publicHome().then((home) => home ? undefined : new Promise<void>((known) => {
      setTimeout(known, WAIT);
      shell.who(ALL, (pages, status) => {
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
      throw fail("invalid", "An app has 1 to 32 scenes, each with an id of its own: up to 24 of a-z, 0-9 and dashes.");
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
    if (new TextEncoder().encode(JSON.stringify(data)).length > STATE) throw fail("limit", "What a page says of itself has at most 6 KiB.");
    this.#state = data;
    this.#tell();
  }
  /** Opens the sheet, and closes it. */
  open(): void { this.#sheet.open(); }
  close(): void { if (!this.#asks) this.#sheet.close(); }
  /** Whether other devices can come: an app that is by itself has nothing they could find it by. */
  get reaches(): boolean { return this.#shell !== null; }
  /** What acts in a scene on this screen, as Place.by says it, also in one that is empty. */
  inputs(scene: string): string[] { return inputs(this.all, this.#scenes, this.n, scene); }
  /** Whether the sheet's button is drawn, and the handle between scenes, which opens it too. */
  get button(): boolean { return this.#sheet.button; }
  set button(shown: boolean) { this.#split.handle = this.#sheet.button = shown; }
  /** What the button takes of the page's top right corner: the width and height, in pixels. */
  get corner(): readonly [number, number] { return this.#sheet.corner; }
  /** Whether all the scenes here are in one picture, for an app that can draw it: every place has the whole area. Set, it is
   * as chosen in the sheet. */
  get one(): boolean { return this.#split.one; }
  set one(on: boolean) { this.#split.one = on; }
  /** What this screen has first becomes another scene that is free, as when an app's places close up. */
  take(scene: string): boolean {
    const [hold] = this.#screen.holds;
    if (!hold || !this.free.includes(scene)) return false;
    hold.scene = scene;
    this.#changed();
    return true;
  }

  /** One more acts here, by an input as Place.by says it, in the first scene that is free. Nothing comes of it where none is,
   * where 4 act already, or that input does. */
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
  /** Away from the others, and by itself again. */
  leave(): void {
    this.#asks = null;
    this.#alone(true);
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
  over(open: boolean): void {
    this.#emit("sheet", { open });
    if (!open) this.#keys();
  }

  #post(what: string, data: unknown, to: number | "all"): boolean {
    const page = this.#pages.find((p) => p.n === to);
    if (!this.n || to !== "all" && !page) return false;
    return !!this.#shell && this.#shell.send(`${this.#at}.${what}`, data, page ? { to: page.id } : {});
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
  get comes(): boolean { return !!this.#asks?.as && !this.n; }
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
    const { size, one } = this.#split, [width, height] = size;
    return one || fits(suited(count, width / Math.max(1, height)), count, size, this.#o.least ?? 0);
  }
  /** The split's controls, for the sheet. */
  controls(room: readonly [number, number]): ReturnType<Split["controls"]> { return this.#split.controls(room); }
  /** Joins those that are near, as a code would. */
  come(): Promise<void> { return this.near ? this.#come(this.#near, { of: 0, scene: "", as: "" }) : Promise.resolve(); }
  /** Its app draws controls for a device that steers. */
  get steerable(): boolean { return !!this.#o.steer; }
  get free(): string[] { return freeScenes(this.all, this.#scenes); }
  /** There is a place for one more: a single scene that is free, or any that all may use. */
  get vacant(): boolean { return this.free.length > 0 || this.#scenes.some((s) => !s.single); }
  /** How many devices steer this screen, and the scene that one more would be given. */
  get steered(): number { return this.all.filter((m) => m.n !== this.n && m.screen?.steers && screenAt(this.all, m.n) === this.n).length; }
  get next(): string { return unused(this.all, this.#scenes, this.n) || this.free[0] || ""; }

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
  /** What this device would steer, on which screen: the scene its link names, beside whoever has it; one that nobody uses
   * there; the one of the screen itself, for the first who comes to steer that; its own; or else one that is free. */
  toSteer(): Steers & { idle: boolean } | null {
    const { all } = this, way = this.#asks, [own] = this.#screen.holds;
    const screens = all.filter((m) => m.n !== this.n && m.screen && !m.screen.steers).map((m) => m.n);
    const of = way && screens.includes(way.of) ? way.of : screens[0];
    if (of === undefined) return null;
    const theirs = way?.scene && inputs(all, this.#scenes, of, way.scene).length ? way.scene : "";
    const idle = theirs || own ? "" : unused(all, this.#scenes, of);
    const first = theirs || own || way?.as !== "first" ? "" : lone(all, this.#scenes, of);
    const free = theirs || idle || first || own?.scene || this.free[0], scene = free ?? shownOn(all, this.#scenes, of)[0];
    return scene ? { scene, of, idle: !!idle, beside: !!theirs || !!idle || !!first || !free, ...(own?.choice && free ? { choice: own.choice } : {}) } : null;
  }
  /** This device is a screen of its own, or steers another. */
  be(what: "here" | "steer"): void {
    let wants = "";
    if (what === "steer") {
      const to = this.toSteer();
      if (!to) return;
      const { idle, ...steers } = to;
      this.#screen.steers = steers;
      this.#screen.holds = [];
      // Whoever takes up a place nobody used brings what they picked last.
      if (idle && last() && !this.#taken(steers.scene).has(last())) wants = last();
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
  /** The page another device is to open, or null while this one is by itself. It has no query, which is this device's own. */
  link(scene = "", as: Way["as"] = ""): string | null {
    const of = screenAt(this.all, this.n);
    return this.n && of ? location.pathname + "#" + wayText({ of, scene, as }) : null;
  }
  /** Has the link that leads others to that page shown, and a picture of it, now and as they change. It leads here for as
   * long as this page is there, as one that was sent to somebody may be opened later. */
  offer(page: string, show: (link: string, picture: string, ways: Ways) => void): void {
    const before = this.#offered;
    this.#offered = this.#shell?.invite(this.#at, page, show) ?? null;
    before?.();
  }
  /** Lets others come, from the first time it is asked for: whether they can. */
  together(): Promise<boolean> { return this.n || !this.#shell ? Promise.resolve(this.n > 0) : this.#entering ?? this.#enter(newGroup()); }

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
    const shell = this.#shell;
    if (!shell) return Promise.resolve(false);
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
        shell.listen(at + ".message", (data, m) => { if (from(m.from)) this.#emit("message", { from: from(m.from), data }); }),
        shell.listen(at + ".steer", (data, m) => this.#steered(from(m.from), { data })),
        shell.listen(at + ".choice", (choice, m) => this.#steered(from(m.from), { choice })),
        shell.who(at, (pages, status) => this.#told(pages, status)),
        // The person's own devices find it here, and need no code. A page at a public address says it to nobody.
        shell.here(ALL, { page: location.pathname, at }),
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
      if (this.#asks.as && this.steers) this.be("steer");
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
    this.#said = this.#shell?.here(this.#at, now, { keep: GRACE, max: MOST }) ?? null;
  }
  /** Has the split show what this screen does. */
  #lay(): void {
    const { all, n } = this, [width, height] = this.#split.size;
    this.#size = this.#split.size.join();
    if (width && height) this.#screen.shape = Math.round(width / height * 100) / 100;
    const shown = this.#asks ? [] : shownOn(all, this.#scenes, n);
    // One that is only looked at goes where it would leave too little room.
    while (shown.length > 1 && !this.#fits(shown.length)) {
      const last = shown.map((id) => inputs(all, this.#scenes, n, id).length === 0).lastIndexOf(true);
      if (last < 0) break;
      shown.splice(last, 1);
    }
    // While the person is asked what this device is to be, what it had waits under the sheet.
    const { steers } = this.#screen, views = this.#asks ? [] : this.#see(steers ? [[steers.scene, "steer"]]
      : shown.map((id) => [id, inputs(all, this.#scenes, n, id).length ? "act" : "look"]));
    this.#laying = true;
    this.#split.show(shown.map((id, i) => ({ ...this.#sheet.pane(id), element: views[i] ?? undefined })));
    this.#laying = false;
    if (shown.length > 1) this.#screen.split = this.#split.now;
    else delete this.#screen.split;
  }
  /** The elements for what this device has now: those it had stay, and what it no longer has goes first. */
  #see(now: readonly (readonly [string, As])[]): (HTMLElement | null)[] {
    const { view, area = document.body } = this.#o;
    if (!view) return [];
    const keys = now.map((one) => one.join(" "));
    for (const [key, element] of this.#views)
      if (!keys.includes(key)) {
        this.#views.delete(key);
        element?.remove();
      }
    return now.map(([scene, as], i) => {
      const key = keys[i]!, had = this.#views.get(key);
      if (had !== undefined) return had;
      const element = view(scene, as);
      this.#views.set(key, element);
      if (!element) return null;
      if (as === "steer") {
        element.style.position = "absolute";
        lay(element, { x: 0, y: 0, w: 100, h: 100 });
      }
      const frame = framed(element);
      frame?.addEventListener("load", () => this.#within(frame, scene));
      area.append(element);
      return element;
    });
  }
  /** What is pressed in a frame never reaches this page: it hears it from a frame with one of the app's own. */
  #within(frame: HTMLIFrameElement, scene: string): void {
    try {
      const page = frame.contentWindow!;
      this.#uses(page, "keydown", "pointerdown");
      page.addEventListener("pointerup", () => { if (!this.inputs(scene).some((by) => by.startsWith("here"))) this.#keys(); });
    } catch { /* another site's page */ }
    this.#keys(true);
  }
  /** Where frames show the scenes, the keys are for the one that this device's own act in. `idle`: unless something has them. */
  #keys(idle = false): void {
    const { holds, steers } = this.#screen, at = document.activeElement, own = steers?.scene ?? holds.find((h) => h.by === "here")?.scene;
    if (this.#sheet.shown || (idle || !own) && at && at !== document.body) return;
    framed(this.#views.get((own ?? this.#laid[0]?.id) + (steers ? " steer" : " act")))?.focus();
  }
  #changed(): void {
    this.#settle();
    this.#lead();
    this.#lay();
    this.#tell();
    this.#sheet.draw(); // with the button as it is now, which the app keeps clear of (corner)
    this.#emit("members", { members: this.others });
    this.#draw();
  }
  #draw(): void {
    const now = this.now(), text = JSON.stringify(now);
    if (text === this.#drawn) return;
    this.#drawn = text;
    this.#o.draw?.(now, this);
  }

  /** What this page is to draw. */
  now(): Now {
    const { all, n } = this, picks = chosen(all, this.#scenes);
    return {
      steers: this.#asks ? null : this.#screen.steers?.scene ?? null,
      places: this.#split.now.panes.map((scene) => {
        const { x = 0, y = 0, width = 0, height = 0, turned = false } = this.#laid.find((l) => l.id === scene) ?? {}; // hidden, it is nowhere yet
        const by = inputs(all, this.#scenes, n, scene);
        return { scene, x, y, width, height, turned, acts: by.length > 0, by, choice: picks.get(scene) ?? null };
      }),
    };
  }
}

/** Shows the app's scenes on this screen, and on the others the person brings. */
export async function openScreens(o: Options): Promise<Screens> {
  const own = COPY && location.pathname.startsWith("/apps/") && await served<{ openScreens: typeof openScreens }>("screens.js").catch(() => null);
  if (own) return own.openScreens(o);
  const screens = new Screens(o, COPY ? null : await served<Shell>("app.js"));
  await screens.start();
  return screens;
}


// ---- The sheet: the same in every app ----

const ICONS = {
  here: "M3 5h18v11H3zM9 20h6M12 16v4",
  pad: "M7 7h10c3 0 4 4 4 7s-3 4-5 1l-1-1H9l-1 1c-2 3-5 2-5-1s1-7 4-7zM8 10v2M7 11h2M16 11h.01",
  device: "M8 2h8a1 1 0 0 1 1 1v18a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1V3a1 1 0 0 1 1-1zM11 19h2",
  look: "M2 12s4-6.5 10-6.5S22 12 22 12s-4 6.5-10 6.5S2 12 2 12zM12 9.5a2.500 2.500 0 1 0 0 5 2.500 2.500 0 0 0 0-5z",
  before: "M14.500 6L8.500 12l6 6",
  after: "M9.500 6l6 6-6 6",
  screens: "M3 5h12v9H3zM17 9h4v11h-6v-4M7 18h5",
};

const OWN = `
:host{--_wide:680px}
.open{position:fixed;z-index:2147483647;top:max(10px,env(safe-area-inset-top));right:max(10px,env(safe-area-inset-right));display:flex;align-items:center;gap:5px;min-width:44px;min-height:44px;justify-content:center;padding:0 13px;border-radius:99px;background:rgba(12,14,18,.62);color:#fff}
.open:hover{background:rgba(12,14,18,.82)}
.open i{width:10px;height:10px;border-radius:50%;background:var(--_c)}
.cols{flex-direction:row;gap:28px;align-items:flex-start}
.screens{flex:1;min-width:0;display:flex;flex-wrap:wrap;justify-content:center;gap:16px}
.screen{display:flex;flex-direction:column;gap:8px;max-width:100%}
.screen.me{flex:1 0 100%;gap:12px}
.screen>.dim{text-align:center}
@media ${FLAT}{:host{--_wide:820px}.screen.pair{display:grid;gap:12px 20px}}
.steering{display:flex;align-items:center;justify-content:center;gap:9px;min-height:64px}
.tile.far{opacity:.55}
.tile.far::before{opacity:.09}
.screen:not(.me) .tile{flex-direction:row}
.pick{display:flex;align-items:center;justify-content:space-between;gap:4px;border-radius:12px;background:var(--_raised)}
.pick button{width:44px;height:44px;display:grid;place-items:center;flex:none;border-radius:12px}
.pick button:hover{background:var(--_hover)}
.pick>span{display:flex;align-items:center;justify-content:center;gap:8px;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pick img{height:32px;max-width:64px;object-fit:contain}
.seg button[aria-pressed=false] .n{opacity:.45}
.seg button span:not(.n){min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.shows{display:flex;flex-direction:column;gap:6px}
.join{width:148px;flex:none;display:flex;flex-direction:column;gap:10px;text-align:center}
.join>div:last-child{display:flex;flex-direction:column;gap:8px}
.join .code{display:block;width:148px;height:148px;border-radius:12px;overflow:hidden;background:#fff}
.code img,.big img{display:block;width:100%;height:100%}
.none{display:grid;place-items:center;min-height:132px;padding:10px;border-radius:12px;background:var(--_raised);font-size:14px;text-align:center}
.way{display:flex;align-items:center;gap:14px;width:100%;min-height:84px;padding:12px 16px;border-radius:16px;text-align:left;background:var(--_raised)}
.way:hover{background:var(--_hover)}
.way svg{width:34px;height:34px;stroke-width:1.4}
.way b{display:block;font-size:17px;font-weight:650}
.big{display:block;flex:none;margin:auto;width:min(62vh,100%);aspect-ratio:1;border-radius:14px;overflow:hidden;background:#fff}
input:not([type]){width:100%;min-height:40px;padding:0 8px;border:1px solid var(--_line);border-radius:9px;background:var(--_well);color:var(--_ink);font:inherit;font-size:16px}
@media (max-width:560px){
.cols{flex-direction:column;align-items:stretch;gap:18px}
.screens{flex:none}
.join{width:auto;flex-direction:row;align-items:center;text-align:left}
.join .code{width:112px;height:112px;flex:none}.join>div:last-child{flex:1}
.none{min-height:64px;flex:1}
}
@media (forced-colors:active){.none{border:1px solid}.open i{forced-color-adjust:none}}`;

class Panel {
  readonly #s: Screens;
  readonly #w: Words;
  readonly #root: ShadowRoot;
  readonly #button: HTMLElement;
  readonly #sheet: Sheet;
  readonly #status = el("p", { role: "status", class: "dim", hidden: true });
  #pop: Pop = null;
  #failed = false;
  #link: string | null = null;
  #picture = "";
  /** The ways others have to that page, and which of them shows. */
  #ways: Ways = { codes: [] };
  #way = 0;
  #typed = false;
  /** The page the link opens. */
  #offered = "";
  #note: "" | "copied" | "ended" | "noJoin" = "";
  /** The person chose to go on by themselves, though there is another screen. */
  #apart = false;
  #sizes = false;
  #told = false;

  constructor(screens: Screens, words: Words, button: boolean) {
    this.#s = screens;
    this.#w = words;
    const host = document.createElement("webapps-screens");
    this.#root = host.attachShadow({ mode: "open" });
    this.#button = el("button", { class: "open over", type: "button", "aria-haspopup": "dialog", hidden: !button, click: () => this.open() });
    this.#root.append(el("style", {}, STYLE + OWN), this.#button);
    this.#sheet = new Sheet(this.#root, {
      label: words.title,
      draw: () => ({
        page: this.#pop ? JSON.stringify(this.#pop) : screens.asks ? "asks" : "",
        nodes: screens.asks ? this.#asking() : this.#pop ? this.#popped(this.#pop) : this.#whole(),
        first: this.#pop || screens.asks ? ".way,.opt,.big" : ".go",
      }),
      back: () => {
        if (!this.#pop) return !screens.asks; // it has to be something
        this.#pop = null;
        this.draw(); // the link is the whole's again
        return false;
      },
      pad: (index) => {
        if (this.#pop !== "add") return false;
        if (!screens.screen.holds.some((h) => h.by === "pad:" + index)) {
          this.#pop = null;
          screens.add("pad:" + index);
        }
        return true;
      },
      closed: () => {
        this.#pop = null;
        this.draw();
      },
    });
    document.documentElement.append(host);
  }

  get button(): boolean { return !this.#button.hidden; }
  set button(shown: boolean) { this.#button.hidden = !shown; }
  get corner(): readonly [number, number] {
    const { left, right, bottom } = this.#button.getBoundingClientRect(), room = 6;
    return right ? [Math.ceil(innerWidth - left) + room, Math.ceil(bottom) + room] : [0, 0];
  }
  get shown(): boolean { return this.#sheet.open; }
  /** Whether something happened in the sheet or on its button, and not in the app. */
  has(e: Event): boolean { return e.composedPath().includes(this.#root.host); }

  /** `sizes`: by a line between scenes, or their handle, and so with where that is. */
  open(sizes = false): void {
    this.#sizes = sizes;
    this.#note = "";
    this.#pop = null;
    this.#sheet.show();
    void this.#gather();
    this.draw();
  }
  say(note: "ended" | "noJoin"): void {
    this.#note = note;
    this.#sheet.show();
    this.draw();
  }
  async #gather(): Promise<void> {
    if (!this.#s.reaches) return;
    this.#failed = false;
    if (!this.#s.n && !this.#apart) {
      await this.#s.look();
      if (this.#s.near && this.#sheet.open) return this.#s.come();
    }
    this.#failed = !await this.#s.together();
    this.draw();
  }
  close(): void {
    this.#pop = null;
    this.#note = "";
    this.#sheet.close();
    this.draw();
  }
  #show(pop: Pop): void {
    this.#pop = pop;
    this.draw();
  }

  #scene(id: string): Scene { return this.#s.scenes.find((s) => s.id === id) ?? { id, mark: "?", name: id }; }
  #mark(scene: Scene): HTMLElement { return el("span", { class: "n", style: paint(scene.color) }, scene.mark.slice(0, 2)); }

  /** A scene on this screen, as the split's picture shows it: with what acts in it. */
  pane(id: string): Pane {
    const { name, mark, color } = this.#scene(id), by = this.#s.inputs(id);
    const art = !by.length ? "look" : by.some((b) => b.startsWith("device")) ? "device" : by[0]?.startsWith("pad") ? "pad" : "here";
    return { id, name, mark, color, d: ICONS[art], about: by.length ? undefined : this.#w.other };
  }
  /** What can be done with it. */
  acts({ id }: Pane): Act[] {
    const s = this.#s, w = this.#w, { holds } = s.screen;
    return [
      ...(s.steerable && s.reaches && s.inputs(id).length ? [{ id: "device-" + id, name: w.withDevice, d: ICONS.device, act: () => this.#show({ scene: id, had: s.steered }) }] : []),
      // The person's own device keeps a place.
      ...(holds.some((h) => h.scene === id) && (s.guest || holds.length > 1) ? [{ id: "remove-" + id, name: w.remove, d: CLOSE, act: () => s.give(id) }] : []),
    ];
  }

  /** The link follows what it is for, and is first asked for when it is on the screen. */
  #offer(): void {
    const page = this.#s.asks ? null : typeof this.#pop === "object" && this.#pop ? this.#s.link(this.#pop.scene, "steer") : this.#s.link();
    if (page && (page === this.#offered || !this.#sheet.open)) return;
    this.#offered = page ?? "";
    this.#link = null;
    this.#typed = false;
    if (page) this.#s.offer(page, (_link, _picture, ways) => {
      this.#ways = ways;
      this.#turn(this.#way);
    });
  }
  /** Shows the code for one of the ways to the page, which stays the one as they change. */
  #turn(way: number): void {
    const { codes } = this.#ways, { link, picture } = codes[this.#way = way % (codes.length || 1)] ?? { link: "", picture: "" };
    this.#link = link;
    this.#picture = picture;
    this.draw();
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
    const { all, scenes, screen, n, near, asks, comes, cut, steered } = this.#s;
    const w = this.#w;
    const held = scenes.filter((s) => s.single && holders(all, scenes).has(s.id));
    const others = all.filter((m) => m.n !== n && m.screen && !m.screen.steers).length;
    // The button has a dot for each place that is taken, or else for each screen there is. A device that steers has whom it steers.
    const joins = near && !this.#apart, steers = screen.steers && !asks ? this.#scene(screen.steers.scene) : null;
    const dots = joins ? [el("span", {}, w.join)] : steers ? [this.#mark(steers)] : held.length > 1 ? held.map((s) => el("i", { style: paint(s.color) }))
      : others && !held.length ? [el("span", {}, String(others + 1))] : [];
    this.#button.setAttribute("aria-label", joins ? w.join : w.title + (steers ? ": " + named(w.steering, steers.name) : dots.length ? ": " + (held.length || others + 1) : ""));
    this.#button.replaceChildren(drawing(ICONS.screens), ...dots);
    // The one its code was for has come.
    if (typeof this.#pop === "object" && this.#pop && steered > this.#pop.had) this.#pop = null;
    if (asks && !comes && !this.#sheet.open) this.#sheet.show();
    this.#offer();
    const { open } = this.#sheet;
    if (this.#told !== open) this.#s.over(this.#told = open);
    const note = this.#note ? w[this.#note] : cut ? w.cut : "";
    this.#status.hidden = !note;
    if (this.#status.textContent !== note) this.#status.textContent = note;
    this.#sheet.draw();
  }

  /** What somebody who came by a link chooses first. Each way says whose view it is, and where. */
  #asking(): Child[] {
    const s = this.#s, w = this.#w, { vacant, free: [free] } = s, to = s.toSteer();
    const way = (what: "here" | "steer", art: keyof typeof ICONS, name: string, about: string): HTMLElement =>
      el("button", { class: "way", type: "button", "data-k": what, click: () => {
        s.be(what);
        if (!s.asks) this.close();
      } }, drawing(ICONS[art]), el("span", {}, el("b", {}, name), el("span", { class: "dim" }, about)));
    // A small one beside another screen is most often its controller. Small is this page, not the device: it may be one
    // pane of several, which no page is told.
    const small = Math.min(innerWidth, innerHeight) < 600, mine = small ? "device" : "here";
    const steer = s.steers && vacant && to && way("steer", "pad", w.steer, named(w.steerAbout, this.#scene(to.scene).name));
    // Beside the controller, which has its picture on the other screen, this is the picture and the controls on one device.
    const here = !vacant ? s.watches && way("here", "look", w.watch, w.watchAbout)
      : steer && free ? way("here", mine, w.own, named(w.ownAbout, this.#scene(free).name))
      : way("here", mine, w.here, free ? named(w.hereAbout, this.#scene(free).name) : w.hereAny);
    return [el("div", { class: "head" }, el("h2", {}, document.title || w.join)), this.#status,
      !s.n ? el("p", { class: "dim" }, "…") : el("div", { class: "body" }, ...(small ? [steer, here] : [here, steer]),
        !here && el("p", { class: "none", style: "min-height:84px" }, w.full),
        el("button", { class: "wide", type: "button", "data-k": "alone", click: () => {
          this.#apart = true;
          s.leave();
          this.close();
        } }, w.alone))];
  }

  #popped(pop: Exclude<Pop, null>): Child[] {
    const s = this.#s, w = this.#w, top = (title: string, extra?: string): HTMLElement => head(title, w.close, () => this.#sheet.back(), extra);
    if (pop === "code") return [top(w.scan), el("p", { class: "dim" }, s.steerable ? w.scanAbout : w.scanAny), el("div", { class: "body" }, this.#code(true))];
    if (pop === "add") {
      const [free] = s.free;
      if (!free) return this.#whole();
      const option = (key: string, art: keyof typeof ICONS, text: string, does: () => void): HTMLElement =>
        el("button", { class: "opt", type: "button", "data-k": key, click: does }, drawing(ICONS[art]), text);
      return [top(w.add, this.#scene(free).name), this.#status, el("div", { class: "body list" },
        el("p", { class: "opt" }, drawing(ICONS.pad), w.addPad),
        s.reaches && s.steerable && option("device", "device", w.addDevice, () => this.#show({ scene: "", had: s.steered })),
        s.shares && option("here", "here", w.addHere, () => {
          this.#pop = null;
          s.add("here");
        }))];
    }
    const { name } = this.#scene(pop.scene || s.next);
    return [top(name, w.steer), this.#status, el("p", { class: "dim" }, named(w.withDeviceAbout, name)), el("div", { class: "body" }, this.#code(true))];
  }

  #whole(): Child[] {
    const s = this.#s, w = this.#w, { screen, all, n, scenes } = s;
    const screens = all.filter((m) => m.n !== n && m.screen && !m.screen.steers);
    const single = scenes.filter((c) => c.single), taken = single.length - s.free.length;
    const be = (what: "here" | "steer", name: string): HTMLElement =>
      el("button", { type: "button", "data-k": "be-" + what, "aria-pressed": String((what === "steer") === !!screen.steers), click: () => s.be(what) }, name);
    return [
      head(w.title, w.close, () => this.#sheet.back(), single.length ? `${taken}/${single.length}` : screens.length ? String(screens.length + 1) : ""),
      this.#status,
      s.guest && s.steers && screen.holds.length < 2 && el("div", { class: "seg", role: "group", "aria-label": w.device }, be("here", w.own), be("steer", w.steer)),
      el("div", { class: "body cols" },
        el("div", { class: "screens" }, el("div", { class: screen.steers ? "screen me" : "screen me pair" }, ...(screen.steers ? this.#remote(screen.steers.scene) : this.#mine())), ...screens.map((m) => this.#mini(m))),
        s.reaches && this.#joining()),
      el("div", { class: "foot" },
        s.guest && el("button", { class: "wide", type: "button", "data-k": "leave", click: () => {
          s.leave();
          this.close();
        } }, w.leave),
        el("button", { class: "go", type: "button", "data-k": "go", click: () => this.close() }, w.done)),
    ];
  }

  /** What each who acts at this device has picked, with the way to another. */
  #picks(): HTMLElement[] {
    const w = this.#w;
    const { picks, choices } = this.#s;
    return picks.map(({ scene, choice }) => {
      const { name = choice, picture: image } = choices.find((c) => c.id === choice) ?? {};
      const arrow = (key: "before" | "after", way: 1 | -1): HTMLElement =>
        el("button", { type: "button", "data-k": key + "-" + scene, "aria-label": w[key], click: () => this.#s.step(scene, way) }, drawing(ICONS[key]));
      return el("div", { class: "pick", role: "group", "aria-label": this.#scene(scene).name }, arrow("before", -1),
        el("span", { "aria-live": "polite" }, picks.length > 1 && this.#mark(this.#scene(scene)), image && el("img", { src: image, alt: "" }), name), arrow("after", 1));
    });
  }

  /** A device that steers: whose view that is, and what they picked. */
  #remote(id: string): Child[] {
    const scene = this.#scene(id);
    return [el("p", { class: "steering" }, this.#mark(scene), named(this.#w.steering, scene.name)), ...this.#picks()];
  }

  /** This screen: what it shows and where, what each on it has picked, and what more it can show. */
  #mine(): Child[] {
    const s = this.#s, w = this.#w, { screen, all, scenes, n, fits } = s;
    const { board, rest, sizes } = s.controls(matchMedia(FLAT).matches ? [Math.min(280, innerWidth / 2 - 136), innerHeight * 0.5]
      : [Math.min(340, innerWidth - 40), Math.min(190, innerHeight * 0.3)]);
    // What there is to choose from: the scenes somebody has, and those that all may use.
    const held = holders(all, scenes), shown = shownOn(all, scenes, n);
    const choice = scenes.filter((c) => !c.single || held.has(c.id)), own = choice.filter((c) => c.single && s.inputs(c.id).length);
    const more = choice.filter((c) => !own.includes(c) && !c.empty && (fits || shown.includes(c.id))), look = screen.shows === "all";
    return [el("p", { class: "dim" }, w.mine), board, el("div", { class: "side" }, ...this.#picks(), ...rest,
      s.free.length > 0 && screen.holds.length < MAX_PANES && el("button", { class: "wide", type: "button", "data-k": "add", click: () => this.#show("add") }, drawing(ADD), w.add),
      more.length > 0 && choice.length > 1 && el("div", { class: "shows" }, el("p", { class: "dim" }, w.shows), el("div", { class: "seg", role: "group", "aria-label": w.shows },
        (look || fits) && el("button", { type: "button", "data-k": "show-all", "aria-pressed": String(look), click: () => s.show("all") }, w.all),
        ...more.map((c) => el("button", { type: "button", "data-k": "show-" + c.id, "aria-label": c.name,
          "aria-pressed": String(shown.includes(c.id)), click: () => s.show(c.id) }, this.#mark(c), more.length < 4 && el("span", {}, c.name)))))), ...(this.#sizes ? sizes : [])];
  }

  /** Another's screen, drawn small as it is there. */
  #mini(m: Told): HTMLElement {
    const { all, scenes } = this.#s, screen = m.screen!, { layout, sizes, panes, one } = lying(shownOn(all, scenes, m.n), screen);
    const wide = Math.min(116, 76 * screen.shape), { rects } = arrange(layout, panes.length, sizes);
    return el("div", { class: "screen" }, el("div", { class: one ? "board one" : "board", style: `width:${Math.round(wide)}px;height:${Math.round(wide / screen.shape)}px` }, ...panes.map((id, i) => {
      const scene = this.#scene(id), by = inputs(all, scenes, m.n, id), { x, y, w, h } = rects[i]!;
      return el("span", { class: by.length ? "tile" : "tile far", role: "img", "aria-label": scene.name, style: `${paint(scene.color)};left:${x}%;top:${y}%;width:${w}%;height:${h}%` },
        this.#mark(scene), by.some((b) => b.startsWith("device")) && drawing(ICONS.device));
    })), el("p", { class: "dim" }, this.#w.screen + (m.connected ? "" : " …")));
  }

  /** The code and the link, or why there is none. */
  #joining(): HTMLElement {
    const s = this.#s, w = this.#w;
    if (this.#failed && !s.n) return el("div", { class: "join" }, el("div", { class: "none" }, w.noJoin),
      el("div", {}, el("button", { class: "wide", type: "button", "data-k": "again", click: () => void this.#gather() }, w.again)));
    const ask = this.#ways.ask;
    if (this.#link === "") return el("div", { class: "join" }, el("div", { class: "none" }, ask ? w.notYet : SCANNED ? w.onComputer : w.noReach),
      ask && el("div", {}, el("button", { class: "wide", type: "button", "data-k": "let", click: ask }, w.letIn)));
    return el("div", { class: "join" }, this.#code(false), el("div", {},
      el("p", {}, s.vacant ? w.scan : w.full), s.vacant && el("p", { class: "dim" }, s.steerable ? w.scanAbout : w.scanAny),
      ...(this.#link ? this.#nearby() : []), ask && el("p", { class: "dim" }, w.paired),
      ask && el("button", { class: "wide", type: "button", "data-k": "let", click: ask }, w.letIn),
      this.#link && el("button", { class: "wide", type: "button", "data-k": "share", click: () => this.#share() }, w.share),
      this.#typed && this.#field()));
  }
  /** Where the device has to be, and a code for another way there, as it may be on another network or none. */
  #nearby(): Child[] {
    const w = this.#w, { codes, ask } = this.#ways;
    return [
      !ask && ON_COMPUTER && el("p", { class: "dim" }, this.#link!.startsWith("http:") ? w.sameNet : w.anyNet),
      codes.length > 1 && el("button", { class: "wide", type: "button", "data-k": "way", click: () => this.#turn(this.#way + 1) }, w.otherWay),
    ];
  }
  #field(): HTMLElement {
    const field = el("input", { readonly: true, value: this.#link ?? "", "aria-label": this.#w.share, "data-k": "field" }) as HTMLInputElement;
    field.addEventListener("focus", () => field.select());
    return field;
  }
  #code(big: boolean): HTMLElement {
    const w = this.#w;
    if (!this.#link) return el("div", { class: "none" }, this.#link === "" ? SCANNED ? w.onComputer : w.noReach : this.#failed ? w.noJoin : w.loading);
    return el("button", { class: big ? "big" : "code", type: "button", "data-k": "code", "aria-label": big ? w.smaller : w.bigger,
      click: () => big ? this.#sheet.back() : this.#show("code") }, el("img", { src: this.#picture, alt: "" }));
  }
}
