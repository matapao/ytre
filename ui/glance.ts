// What an app is, before it is opened: the app in use, as a film or in pictures, its name and its description. A mouse
// on its tile, and the keyboard, show it beside the tile. The tile's button, which a finger has too, shows it larger.

import type { App } from "./home.js";
import { h, icon } from "./dom.js";
import { icons } from "./icons.js";
import { w } from "./words.js";

/** How long a mouse is on a tile first, so that one on its way past shows nothing. How long the card stays once it has
 *  left, so that the next tile's takes its place. How long each picture shows. */
const REST = 50, LINGER = 80, EACH = 3600;
const GAP = 10, EDGE = 12;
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
  readonly from: string;
  readonly #left: string[];
  #film: HTMLVideoElement | undefined;
  #playing = false;
  #turns = 0;
  #over: (() => void) | undefined;

  constructor(from: string, app: App) {
    this.from = from;
    this.#left = [...app.shots ?? []];
    if (app.video) this.#film = this.#filmed(app.video);
    this.#next();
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

  /** Plays, or goes on from where it was: again and again, or once, and calls over then. */
  play(over?: () => void): void {
    this.#playing = true;
    this.#over = over;
    if (!this.#film) return this.#turn();
    this.#film.loop = !over;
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
/** Is told when an app shows beside its tile or larger, which takes it from wherever else it was, and when it no longer does. */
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
  const box = h("div", { class: next ? "glance next" : "glance", "aria-hidden": "true" }, show?.box,
    h("div", { class: "glance-text" },
      h("strong", { dir: "auto", text: app.name || app.id }), app.version ? h("small", { text: app.version }) : null,
      app.description ? h("p", { dir: "auto", text: app.description }) : null));
  document.body.append(box);
  card = { app: app.id, box, show };
  const at = tile.getBoundingClientRect(), { offsetWidth: width, offsetHeight: height } = box;
  const middle = at.left + at.width / 2 - width / 2, under = at.bottom + GAP, over = at.top - GAP - height;
  const right = at.right + GAP, aside = right + width <= innerWidth - EDGE ? right : at.left - GAP - width;
  const fits = under + height <= innerHeight - EDGE || over >= EDGE;
  const within = (from: number, size: number, room: number): string => Math.max(EDGE, Math.min(room - EDGE - size, from)) + "px";
  box.style.left = within(fits ? middle : aside, width, innerWidth);
  box.style.top = within(!fits ? at.top : under + height <= innerHeight - EDGE ? under : over, height, innerHeight);
  if (!calm.matches && !sparing()) show?.play();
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
      h("h2", { id: "see-name", dir: "auto" }, app.name || app.id, app.version ? h("small", { text: app.version }) : null),
      app.description ? h("p", { dir: "auto", text: app.description }) : null,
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

/** Has a tile show what its app is. Gives what belongs beside it: the description, which the page has whether it shows or
 *  not, and with button the one that shows the app in use. */
export function glance(tile: HTMLAnchorElement, app: App, button: boolean): (HTMLElement | null)[] {
  if (!app.description && !pictured(app)) return [];
  tile.removeAttribute("title");
  const see = button && pictured(app) ? h("button", { id: "see-" + app.id, class: "see-app", type: "button",
    "aria-label": w("seeApp", app.name || app.id), onclick: () => open(tile, app) }, icon(icons.play)) : null;
  for (const el of [tile, see] as (HTMLElement | null)[]) {
    el?.addEventListener("pointerenter", (e) => {
      if (e.pointerType !== "mouse") return;
      clearTimeout(wait);
      if (card) present(tile, app);
      else wait = window.setTimeout(present, REST, tile, app);
    });
    el?.addEventListener("pointerleave", () => {
      clearTimeout(wait);
      wait = window.setTimeout(hide, LINGER);
    });
  }
  tile.addEventListener("focus", () => { if (tile.matches(":focus-visible")) present(tile, app); });
  if (!app.description) return [see];
  const id = "about-" + app.id;
  tile.setAttribute("aria-describedby", id);
  return [h("span", { id, hidden: true, text: app.description }), see];
}
