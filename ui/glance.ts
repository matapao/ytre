// What an app is, before it is opened: the app in use, as a film or in pictures, its name and its description, how many
// can use it together, and a phone as its controller and with its own view. A mouse on its tile, and the keyboard, show it
// beside the tile. For a finger the tile has a button, which shows it larger.

import type { App } from "./home.js";
import { h, icon } from "./dom.js";
import { icons } from "./icons.js";
import { w } from "./words.js";

/** How long a mouse is on a tile first, so that one on its way past shows nothing. How long the card stays once it has
 *  left, so that the next tile's takes its place. How long each picture shows. */
const REST = 50, LINGER = 80, EACH = 3600;
const GAP = 10, EDGE = 12;
/** How wide a card with pictures is, at most and at least, and from where it has room for phones. */
const WIDE = 520, NARROW = 280, ROOMY = 480;
/** Of how many apps the first picture is fetched before anyone asks for it. */
const AHEAD = 12;

export const calm = matchMedia("(prefers-reduced-motion: reduce)");
export const sparing = (): boolean => !!(navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData;

/** The first moment of a picture, which stands still. */
function still(img: HTMLImageElement): HTMLCanvasElement {
  const canvas = h("canvas", { width: img.naturalWidth, height: img.naturalHeight });
  canvas.getContext("2d")?.drawImage(img, 0, 0);
  return canvas;
}

/** An app in use. The first of its pictures is there at once, and its film plays over it from its first moment. Without
 *  a film, or where the browser can't play it, the pictures take turns. */
export class Show {
  readonly box = h("div", { class: "shots", "aria-hidden": "true" });
  /** What a phone can be to it, beside the device that shows it. */
  readonly phones: HTMLElement | null;
  readonly from: string;
  readonly #left: string[];
  #film: HTMLVideoElement | undefined;
  #playing = false;
  #turns = 0;
  #over: (() => void) | undefined;

  constructor(from: string, app: App, film = app.video) {
    this.from = from;
    this.phones = phones(app);
    this.#left = [...app.shots ?? []];
    if (film) this.#film = this.#filmed(film);
    this.#next();
  }

  /** How many seconds of its film it has shown, while that plays. */
  get at(): number | undefined {
    return this.#film && !this.#film.paused ? this.#film.currentTime : undefined;
  }

  #filmed(src: string): HTMLVideoElement {
    const film = h("video", { playsinline: true, disableremoteplayback: true });
    const shown = (): void => { if (this.#playing && !film.seeking) film.classList.add("now"); };
    film.muted = true;
    film.preload = matchMedia("(hover: hover)").matches && !sparing() ? "metadata" : "none";
    film.onplaying = film.onseeked = shown;
    film.onended = () => this.#over?.();
    film.onerror = () => {
      film.remove();
      this.#film = undefined;
      if (this.#playing) this.play(this.#over);
      this.#room();
    };
    film.src = src;
    this.box.append(film);
    return film;
  }

  /** Fetches the next picture. One that can't be shown is left out. */
  #next(): void {
    const src = this.#left.shift();
    if (src === undefined) return this.#room();
    const img = h("img", { alt: "", decoding: "sync", fetchpriority: "low" });
    img.onload = () => {
      const shot = calm.matches ? still(img) : img;
      if (!this.#first()) shot.classList.add("now");
      this.box.append(shot);
      if (this.#turns) this.#next();
    };
    img.onerror = () => this.#next();
    img.src = src;
  }

  #first(): Element | null {
    return this.box.querySelector("img, canvas");
  }

  /** With nothing to show there is no room for it. */
  #room(): void {
    this.box.hidden = !this.#left.length && !this.box.childElementCount;
  }

  /** Fetches all of its film, which is to play soon, so that it is there then. */
  ready(): void {
    if (this.#film) this.#film.preload = "auto";
  }

  /** Plays, or goes on from where it was: again and again, or once, and calls over then. */
  play(over?: () => void): void {
    this.#playing = true;
    this.#over = over;
    if (!this.#film) return this.#turn();
    this.#film.loop = !over;
    if (this.#film.readyState > 1 && !this.#film.seeking) this.#film.classList.add("now");
    // Where the browser lets no film begin by itself, its picture stays.
    this.#film.play().catch(() => { if (over && this.#playing && this.#over === over) this.#turn(); });
  }

  #turn(): void {
    if (this.#turns || (calm.matches && !this.#over)) return;
    this.#turns = window.setInterval(() => {
      const now = this.box.querySelector(".now"), then = now?.nextElementSibling;
      if (!then && this.#over) {
        this.pause();
        return this.#over();
      }
      now?.classList.remove("now");
      (then ?? this.box.firstElementChild)?.classList.add("now");
    }, EACH);
    if (this.#first()) this.#next();
  }

  pause(): void {
    this.#playing = false;
    clearInterval(this.#turns);
    this.#turns = 0;
    this.#film?.pause();
  }

  /** Back to the first moment, for the next time. */
  rest(): void {
    this.pause();
    for (const shot of this.box.children) shot.classList.remove("now");
    this.#first()?.classList.add("now");
    if (this.#film?.currentTime) this.#film.currentTime = 0;
  }
}

/** A phone on its side, as the controller of an app and with a view of its own, in the app's own pictures. */
function phones(app: App): HTMLElement | null {
  const ways = ([[app.controller, "appPhoneSteers"], [app.phone, "appPhoneViews"]] as const).filter(([shot]) => shot);
  return ways.length ? h("div", { class: "phones" }, h("p", { text: w("appPhones") }), ways.map(([shot, words]) =>
    h("figure", {}, h("span", {}, h("img", { src: shot, alt: "" })), h("figcaption", { text: w(words) })))) : null;
}

/** How many can use an app together, and whether a phone can be its controller. */
const facts = (app: App): { kind: string; sign: string; short: string; words: string }[] => [
  ...(app.people ?? 0) > 1 ? [{ kind: "people", sign: icons.people, short: "1–" + app.people, words: w("appPeople").replace("{n}", String(app.people)) }] : [],
  ...app.controller ? [{ kind: "controller", sign: icons.controller, short: "", words: w("appController") }] : [],
];

/** What there is to say of an app under its name, with the phones beside it where there is room. */
const told = (app: App, show: Show | undefined, name: (Node | string | null)[]): HTMLElement => h("div", { class: "told" },
  h("div", {}, name, app.description ? h("p", { dir: "auto", text: app.description }) : null,
    facts(app).length ? h("p", { class: "facts" }, facts(app).map(({ kind, sign, words }) => h("span", { class: kind }, icon(sign), words))) : null),
  show?.phones);

/** The same under its name on a public home, in signs: the card has the words, and so has whoever doesn't see them. */
export const signs = (app: App): HTMLElement | null => facts(app).length ? h("span", { class: "app-signs", "aria-hidden": "true" },
  facts(app).map(({ sign, short }) => h("span", {}, icon(sign), short))) : null;

/** Each app's, kept while the tiles are drawn again. */
const shows = new Map<string, Show>();

export const pictured = (app: App): boolean => !!(app.video || app.shots?.length);

export function showOf(app: App): Show | undefined {
  if (!pictured(app)) return undefined;
  const from = [app.build, app.video, ...app.shots ?? []].join(" ");
  let show = shows.get(app.id);
  if (show?.from !== from) shows.set(app.id, show = new Show(from, app));
  return show;
}

/** Fetches what the tiles are to show, once the page has nothing else to do, so that it is there when someone asks. */
export function prepare(apps: readonly App[]): void {
  for (const id of shows.keys()) if (!apps.some((a) => a.id === id)) shows.delete(id);
  if (sparing()) return;
  const fetched = (): void => { for (const app of apps.slice(0, AHEAD)) showOf(app); };
  if ("requestIdleCallback" in window) requestIdleCallback(fetched, { timeout: 2000 });
  else setTimeout(fetched, 200);
}

let card: { app: string; box: HTMLElement; show: Show | undefined } | undefined;
let wait = 0;

let look: (now: boolean) => void = () => { /* nobody asks */ };
/** Is told when an app shows beside its tile or larger, and when it no longer does. */
export function whenLooked(told: (now: boolean) => void): void {
  look = told;
}

function hide(): void {
  clearTimeout(wait);
  if (!card) return;
  card.show?.rest();
  card.box.remove();
  card = undefined;
  look(false);
}

function present(tile: HTMLElement, app: App): void {
  clearTimeout(wait);
  if (!tile.isConnected || card?.app === app.id) return;
  const next = !!card, show = showOf(app);
  hide();
  look(true);
  show?.rest();
  // What it says is said of the tile itself, for whoever doesn't see it.
  const box = h("div", { class: next ? "glance next" : "glance", "aria-hidden": "true" }, show?.box, h("div", { class: "glance-text" },
    told(app, show, [h("strong", { dir: "auto", text: app.name || app.id }), app.version ? h("small", { text: app.version }) : null])));
  document.body.append(box);
  card = { app: app.id, box, show };
  put(box, tile);
  if (!calm.matches && !sparing()) show?.play();
}

/** Puts the card where it covers the least of what there is to choose, as large as it can be there. */
function put(box: HTMLElement, tile: HTMLElement): void {
  let best: { left: number; top: number; cost: number; wide: number } | undefined;
  const as = (wide: number): void => {
    box.style.setProperty("--wide", wide + "px");
    box.classList.toggle("small", wide < ROOMY);
  };
  for (let wide = WIDE; wide >= NARROW && best?.cost !== 0; wide -= 40) {
    as(wide);
    const place = beside(tile, box.offsetWidth, box.offsetHeight);
    if (!best || place.cost < best.cost) best = { ...place, wide };
  }
  const { left, top, wide } = best!;
  as(wide);
  box.style.left = left + "px";
  box.style.top = top + "px";
}

/** Where a card of that size covers the least of what there is to choose, the home's code among it, and its own tile only
 *  where it must: under the tile, over it, beside it, or beside every tile. */
function beside(tile: HTMLElement, width: number, height: number): { left: number; top: number; cost: number } {
  const boxes = (what: string): DOMRect[] => [...document.querySelectorAll(what)].map((el) => el.getBoundingClientRect());
  const at = tile.getBoundingClientRect(), tiles = boxes(".app-tile"), others = boxes(".dock-item, #steer-preview:not([hidden])"), middle = at.left + at.width / 2 - width / 2;
  const within = (from: number, size: number, room: number): number => Math.max(EDGE, Math.min(room - EDGE - size, from));
  const places = ([
    [middle, at.bottom + GAP], [middle, at.top - GAP - height], [at.right + GAP, at.top], [at.left - GAP - width, at.top],
    [Math.max(...tiles.map((t) => t.right)) + GAP, at.top], [Math.min(...tiles.map((t) => t.left)) - GAP - width, at.top],
  ] as const).map(([x, y]) => {
    const left = within(x, width, innerWidth), top = within(y, height, innerHeight);
    const covers = (b: DOMRect): boolean => b.left < left + width && b.right > left && b.top < top + height && b.bottom > top;
    return { left, top, cost: [...tiles, ...others].filter(covers).length + (covers(at) ? 1000 : 0) };
  });
  return places.reduce((best, place) => place.cost < best.cost ? place : best);
}

for (const type of ["scroll", "pointerdown", "keydown", "blur", "hashchange"]) addEventListener(type, hide, { capture: true, passive: true });

/** The app in use, larger, with the way into it. It plays also where little else moves, as someone asked for it. */
function open(tile: HTMLAnchorElement, app: App): void {
  hide();
  look(true);
  const show = showOf(app), close = (): void => dialog.close(), keys = !!document.activeElement?.matches(":focus-visible");
  show?.rest();
  const dialog = h("dialog", { class: "see-dialog", tabindex: -1, "aria-labelledby": "see-name" }, show?.box,
    h("div", { class: "see-text" },
      told(app, show, [h("h2", { id: "see-name", dir: "auto" }, app.name || app.id, app.version ? h("small", { text: app.version }) : null)]),
      h("div", { class: "dialog-actions" },
        h("button", { class: "button", type: "button", text: w("close"), onclick: close }),
        h("a", { class: "button primary", href: tile.href, autofocus: keys, text: w("pickOpen"), onclick: close }))));
  dialog.onclick = (e) => { if (e.target === dialog) close(); };
  addEventListener("hashchange", close);
  dialog.onclose = () => {
    removeEventListener("hashchange", close);
    show?.rest();
    dialog.remove();
    look(false);
    // The browser gives the focus back to the button, unless the tiles were drawn again meanwhile.
    if (keys && document.activeElement === document.body) document.getElementById("see-" + app.id)?.focus();
  };
  document.body.append(dialog);
  dialog.showModal();
  if (!keys) dialog.focus(); // no control of it has a ring for a finger or a mouse
  show?.play();
}

/** Has a tile show what its app is. Gives what belongs beside it: what the card says, which the page has whether it shows
 *  or not, and with button the one that shows the app in use, where there is no mouse to do so (shell.css). */
export function glance(tile: HTMLAnchorElement, app: App, button: boolean): (HTMLElement | null)[] {
  const about = [app.description, ...facts(app).map(({ words }) => words + ".")].filter(Boolean).join(" ");
  if (!about && !pictured(app)) return [];
  tile.removeAttribute("title");
  const see = button && pictured(app) ? h("button", { id: "see-" + app.id, class: "see-app", type: "button",
    "aria-label": w("seeApp", app.name || app.id), onclick: () => open(tile, app) }, icon(icons.play)) : null;
  tile.addEventListener("pointerenter", (e) => {
    if (e.pointerType !== "mouse") return;
    clearTimeout(wait);
    if (card) present(tile, app);
    else wait = window.setTimeout(present, REST, tile, app);
  });
  tile.addEventListener("pointerleave", () => {
    clearTimeout(wait);
    wait = window.setTimeout(hide, LINGER);
  });
  tile.addEventListener("focus", () => { if (tile.matches(":focus-visible")) present(tile, app); });
  if (!about) return [see];
  const id = "about-" + app.id;
  tile.setAttribute("aria-describedby", id);
  return [h("span", { id, hidden: true, text: about }), see];
}
