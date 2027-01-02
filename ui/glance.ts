// An app before it is opened. A mouse that rests on its tile, and the keyboard, show a card beside the tile: the app in use,
// as a film or in pictures, its name, its description and how many can use it together. Larger, for whoever asks, it has the
// ways to use the app too, each with its own part of the film.

import type { App } from "./home.js";
import { h, icon } from "./dom.js";
import { icons } from "./icons.js";
import { w } from "./words.js";

/** How long a mouse rests on a tile before its card comes, so that one on its way past shows nothing, and on another tile
 *  while there is a card, so that it can cross that tile to reach the card. How long the card stays once the mouse has left. */
const REST = 300, NEXT = 200, LINGER = 300;
/** How long each picture shows. */
const EACH = 3600;
/** How many seconds before the next part of a film one part of it stops, so that nothing of the next shows. */
const SHORT = 0.1;
const GAP = 10, EDGE = 12;
/** How wide a card with pictures is, at most and at least. */
const WIDE = 440, NARROW = 280;
/** Of how many apps the first picture is fetched before anyone asks for it. */
const AHEAD = 12;

const calm = matchMedia("(prefers-reduced-motion: reduce)");
const sparing = (): boolean => !!(navigator as Navigator & { connection?: { saveData?: boolean } }).connection?.saveData;

/** The kind of device that the page is on. */
const kind = !navigator.maxTouchPoints || matchMedia("(hover: hover)").matches ? "desktop" : Math.min(screen.width, screen.height) <= 600 ? "phone" : "tablet";

/** The ways to use an app: on one device, with a phone as its controller, with others, and in a split screen. */
export const WAYS = [
  { way: "here", sign: icons[kind], name: "wayHere", says: "wayHereSays" },
  { way: "controller", sign: icons.controller, name: "wayPhone", says: "wayPhoneSays" },
  { way: "others", sign: icons.people, name: "wayOthers", says: "wayOthersSays" },
  { way: "split", sign: icons.split, name: "waySplit", says: "waySplitSays" },
] as const;
export type Way = (typeof WAYS)[number]["way"];

/** The parts of an app's film, from one second to another, each with the way to use the app that it shows. None where the app
 *  doesn't say what its film shows when. */
export function partsOf(app: App): ((typeof WAYS)[number] & { from: number; to: number })[] {
  const found = WAYS.map((it) => ({ ...it, from: it.way === "here" ? 0 : app.parts?.[it.way] ?? 0 }))
    .filter(({ way, from }) => way === "here" || from > 0).sort((a, b) => a.from - b.from);
  return app.video && found.length > 1 ? found.map((it, n) => ({ ...it, to: found[n + 1]?.from ?? Infinity })) : [];
}

/** The first moment of a picture, which stands still. */
function still(img: HTMLImageElement): HTMLCanvasElement {
  const canvas = h("canvas", { width: img.naturalWidth, height: img.naturalHeight });
  canvas.getContext("2d")?.drawImage(img, 0, 0);
  return canvas;
}

/** What a show does: it plays, waits where it was stopped, or has shown what it was to. */
type Now = "plays" | "waits" | "over";

/** An app in use. The first of its pictures is there at once, and its film plays over it. Without a film, or where the browser
 *  can't play it, the pictures take turns. */
class Show {
  readonly box = h("div", { class: "shots", "aria-hidden": "true" });
  readonly from: string;
  /** Whether there is more to it than a picture. */
  readonly moves: boolean;
  readonly #left: string[];
  #film: HTMLVideoElement | undefined;
  #now: Now = "waits";
  /** Whether someone looks at it, and where in its film it stops. */
  #asked = false;
  #end = Infinity;
  #turns = 0;
  #frame = 0;
  /** Is told what it does, each time that changes. */
  told: ((now: Now) => void) | undefined;

  constructor(from: string, app: App) {
    this.from = from;
    this.#left = [...app.shots ?? []];
    this.moves = !!app.video || this.#left.length > 1;
    if (app.video) this.#film = this.#filmed(app.video);
    this.#next();
  }

  #filmed(src: string): HTMLVideoElement {
    const film = h("video", { playsinline: true, disableremoteplayback: true });
    film.muted = true;
    film.preload = matchMedia("(hover: hover)").matches && !sparing() ? "metadata" : "none";
    film.onplaying = film.onseeked = () => { if (this.#asked && !film.seeking) film.classList.add("now"); };
    film.onended = () => this.#does("over");
    film.onerror = () => {
      film.remove();
      this.#film = undefined;
      if (this.#now === "plays") this.play();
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

  /** Gets ready to play from one second of its film to another. Its pictures begin again where it has no film. */
  ready(from = 0, to = Infinity): void {
    const film = this.#film;
    this.#asked = true;
    this.#end = to - SHORT;
    if (!film) return this.#begin();
    // Where it already is there, as one part follows another, nothing is fetched or drawn again.
    const go = (): void => { if (Math.abs(film.currentTime - from) > 0.1) film.currentTime = from; };
    film.preload = "auto";
    if (film.readyState > 0) go();
    else film.addEventListener("loadedmetadata", go, { once: true });
  }

  play(): void {
    const film = this.#film;
    this.#does("plays");
    if (!film) return this.#turn();
    // Where the browser lets no film begin by itself, it waits to be asked. Its other errors are the film's own (onerror).
    film.play().then(() => this.#watch(), (e: unknown) => { if (e instanceof DOMException && e.name === "NotAllowedError") this.pause(); });
  }

  pause(): void {
    this.#does("waits");
  }

  /** Back to its first picture, for the next time. */
  rest(): void {
    this.told = undefined;
    this.#asked = false;
    this.#does("waits");
    this.#begin();
  }

  #begin(): void {
    const first = this.#first();
    for (const shot of this.box.children) shot.classList.toggle("now", shot === first);
  }

  #does(now: Now): void {
    this.#now = now;
    if (now !== "plays") {
      clearInterval(this.#turns);
      this.#turns = 0;
      this.#film?.pause();
    }
    this.told?.(now);
  }

  /** Stops where its part ends. The browser itself says only a few times a second how far a film has come. */
  #watch(): void {
    cancelAnimationFrame(this.#frame);
    if (this.#now !== "plays" || !this.#film) return;
    if (this.#film.currentTime >= this.#end) return this.#does("over");
    this.#frame = requestAnimationFrame(() => this.#watch());
  }

  #turn(): void {
    clearInterval(this.#turns);
    this.#turns = window.setInterval(() => {
      const now = this.box.querySelector(".now"), then = now?.nextElementSibling;
      if (!then) return this.#does("over");
      now?.classList.remove("now");
      then.classList.add("now");
    }, EACH);
    if (this.#first()) this.#next();
  }
}

/** How many can use an app together, and whether a phone can be its controller. */
const facts = (app: App): { kind: string; sign: string; short: string; words: string }[] => [
  ...(app.people ?? 0) > 1 ? [{ kind: "people", sign: icons.people, short: "1–" + app.people, words: w("appPeople").replace("{n}", String(app.people)) }] : [],
  ...app.controller ? [{ kind: "controller", sign: icons.controller, short: "", words: w("appController") }] : [],
];

const described = (app: App): HTMLElement | null => app.description ? h("p", { dir: "auto", text: app.description }) : null;

const listed = (app: App): HTMLElement | null => facts(app).length ? h("p", { class: "facts" }, facts(app).map(({ kind, sign, words }) => h("span", { class: kind }, icon(sign), words))) : null;

/** The same under its name on a public home, in signs: the card has the words, and so has whoever doesn't see them. */
export const signs = (app: App): HTMLElement | null => facts(app).length ? h("span", { class: "app-signs", "aria-hidden": "true" },
  facts(app).map(({ sign, short }) => h("span", {}, icon(sign), short))) : null;

/** A phone on its side, as the controller of an app and with a view of its own, in the app's own pictures. */
function phones(app: App): HTMLElement | null {
  const shown = ([[app.controller, "appPhoneSteers"], [app.phone, "appPhoneViews"]] as const).filter(([shot]) => shot);
  return shown.length ? h("div", { class: "phones" }, h("p", { text: w("appPhones") }), shown.map(([shot, words]) =>
    h("figure", {}, h("span", {}, h("img", { src: shot, alt: "" })), h("figcaption", { text: w(words) })))) : null;
}

/** Each app's, kept while the tiles are drawn again. */
const shows = new Map<string, Show>();

const pictured = (app: App): boolean => !!(app.video || app.shots?.length);

function showOf(app: App): Show | undefined {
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

/** Once what moves of an element has come to rest, which is at once where nothing moves. */
const settled = (el: HTMLElement): Promise<unknown> => Promise.allSettled(el.getAnimations().map((a) => a.finished));

/** Has an element go, as the stylesheet says, with the show that is still in it. */
function leaves(el: HTMLElement, show: Show | undefined, gone: () => void): void {
  el.classList.add("going");
  if (show) show.told = undefined;
  show?.pause();
  void settled(el).then(() => {
    if (show && el.contains(show.box)) show.rest();
    gone();
  });
}

let card: { app: string; box: HTMLElement; show: Show | undefined } | undefined;
let wait = 0;
const after = (ms: number, then: () => void): void => {
  clearTimeout(wait);
  wait = window.setTimeout(then, ms);
};

function hide(): void {
  clearTimeout(wait);
  if (!card) return;
  const { box, show } = card;
  card = undefined;
  leaves(box, show, () => box.remove());
}

/** With larger, a press on the card shows the app larger. */
function present(tile: HTMLElement, app: App, larger: boolean): void {
  if (!tile.isConnected || card?.app === app.id) return;
  const before = card, show = showOf(app);
  before?.show?.rest();
  before?.box.remove();
  show?.rest();
  // What it says is said of the tile itself, for whoever doesn't see it.
  const box: HTMLElement = h("div", { class: before ? "glance next" : "glance", "aria-hidden": "true", onpointerenter: () => clearTimeout(wait),
    onpointerleave: () => after(LINGER, hide), onmousedown: (e) => e.preventDefault(), onclick: larger ? () => see(app, "here", box) : null },
  show?.box, larger ? icon(icons.larger, "icon glance-larger") : null,
  h("div", { class: "glance-text" }, h("strong", { dir: "auto", text: app.name || app.id }), described(app), listed(app)));
  document.body.append(box);
  card = { app: app.id, box, show };
  put(box, tile);
  if (!show?.moves || calm.matches || sparing()) return;
  // It shows the app in use once, and then the picture it began with, for as long as the card is there.
  show.told = (now) => { if (now === "over") show.rest(); };
  show.ready(0, partsOf(app)[0]?.to);
  show.play();
}

/** Puts the card where it covers the least of what there is to choose, as large as it can be there. */
function put(box: HTMLElement, tile: HTMLElement): void {
  let best: { left: number; top: number; cost: number; wide: number } | undefined;
  for (let wide = WIDE; wide >= NARROW && best?.cost !== 0; wide -= 40) {
    box.style.setProperty("--wide", wide + "px");
    const place = beside(tile, box.offsetWidth, box.offsetHeight);
    if (!best || place.cost < best.cost) best = { ...place, wide };
  }
  const { left, top, wide } = best!;
  box.style.setProperty("--wide", wide + "px");
  box.style.left = left + "px";
  box.style.top = top + "px";
}

/** Where a card of that size covers the least of what there is to choose: the tiles, its own above all, and the buttons at the
 *  top. It may lie over what is below the tiles. With room it is beside them all, on the side with the fewest between it and
 *  its own, so that the mouse gets to it without another app's card coming. */
function beside(tile: HTMLElement, width: number, height: number): { left: number; top: number; cost: number } {
  const boxes = (what: string): DOMRect[] => [...document.querySelectorAll(what)].map((el) => el.getBoundingClientRect());
  const at = tile.getBoundingClientRect(), tiles = boxes(".app-tile"), others = boxes("#home-nav > *"), middle = at.left + at.width / 2 - width / 2;
  const row = tiles.filter((t) => t.top < at.bottom && t.bottom > at.top);
  const within = (from: number, size: number, room: number): number => Math.max(EDGE, Math.min(room - EDGE - size, from));
  const after = Math.max(...tiles.map((t) => t.right)) + GAP, before = Math.min(...tiles.map((t) => t.left)) - GAP - width;
  const places = ([
    [after, at.top], [before, at.top], [middle, at.bottom + GAP], [middle, at.top - GAP - height], [at.right + GAP, at.top], [at.left - GAP - width, at.top],
    [after, EDGE], [before, EDGE],
  ] as const).map(([x, y]) => {
    const left = within(x, width, innerWidth), top = within(y, height, innerHeight);
    const covers = (b: DOMRect): boolean => b.left < left + width && b.right > left && b.top < top + height && b.bottom > top;
    const between = (b: DOMRect): boolean => b.left >= at.right && b.right <= left || b.right <= at.left && b.left >= left + width;
    return { left, top, cost: others.filter(covers).length + row.filter(between).length + tiles.filter(covers).length * 10 + (covers(at) ? 1000 : 0) };
  });
  return places.reduce((best, place) => place.cost < best.cost ? place : best);
}

for (const type of ["scroll", "pointerdown", "keydown", "blur", "hashchange"]) addEventListener(type, (e) => {
  if (e.type !== "pointerdown" || !(e.target instanceof Node && card?.box.contains(e.target))) hide();
}, { capture: true, passive: true });

/** Closes the larger view. With back it takes the step that opening it was in the history back too. */
let shut: ((back: boolean) => void) | undefined;

/** Takes away what shows of an app, as when the home gives way to something else. */
export function unsee(): void {
  hide();
  shut?.(false);
}

/** The app in use, larger, with the way into it and the ways to use it. Each shows its own part of the film, and then rests
 *  until someone asks for more. A film that someone asked for plays also where little else moves. It grows from near. */
export function see(app: App, first: Way = "here", near?: Element): void {
  const at = near?.getBoundingClientRect(), show = showOf(app), keys = !!document.activeElement?.matches(":focus-visible");
  unsee();
  show?.rest();
  let now: Now = "plays", begun = false;
  const steps = partsOf(app).map((part) => ({
    ...part,
    button: h("button", { type: "button", "aria-describedby": "says-" + part.way, onclick: () => start(part.way) }, icon(part.sign), h("span", { text: w(part.name) })),
    words: h("p", { id: "says-" + part.way, text: ((part.way === "others" || part.way === "split") && app.people ? w("appPeople").replace("{n}", String(app.people)) + ". " : "") + w(part.says) }),
  }));
  let step = steps.find(({ way }) => way === first) ?? steps[0];
  /** Has the film where the chosen part begins, and says which that is. */
  const ready = (): void => {
    for (const each of steps) {
      each.words.classList.toggle("now", each === step);
      if (each === step) each.button.setAttribute("aria-current", "step");
      else each.button.removeAttribute("aria-current");
    }
    show?.ready(step?.from, step?.to);
  };
  const start = (way?: Way): void => {
    begun = true;
    step = steps.find((each) => each.way === way) ?? step;
    ready();
    show?.play();
  };
  const sign = h("button", { class: "see-sign", type: "button", onclick: () => now === "plays" ? show?.pause() : now === "waits" ? show?.play() : start() });
  const told = (is: Now): void => {
    now = sign.dataset.now = is;
    sign.setAttribute("aria-label", w(({ plays: "filmPause", waits: "filmPlay", over: "filmAgain" } as const)[is]));
    sign.replaceChildren(icon({ plays: icons.pause, waits: icons.play, over: icons.reload }[is]));
  };
  const close = (back: boolean): void => {
    if (shut !== close) return;
    shut = undefined;
    removeEventListener("popstate", stepped);
    if (back) history.back();
    leaves(dialog, show, () => dialog.close());
  };
  const stepped = (): void => close(false);
  const open = (e: Event): void => {
    const { metaKey, ctrlKey, shiftKey, altKey } = e as MouseEvent;
    if (metaKey || ctrlKey || shiftKey || altKey) return;
    // The app takes this view's step in the history, so that Back leads home from it.
    e.preventDefault();
    close(false);
    location.replace("#app=" + encodeURIComponent(app.id));
  };
  const dialog: HTMLDialogElement = h("dialog", { class: "see-dialog", tabindex: -1, "aria-labelledby": "see-name",
    onclick: (e) => { if (e.target === dialog) close(true); },
    oncancel: (e) => {
      e.preventDefault();
      close(true);
    },
    onclose: () => {
      close(false);
      dialog.remove();
      // The browser gives the focus back to the button, unless the tiles were drawn again meanwhile.
      if (keys && document.activeElement === document.body) document.getElementById("see-" + app.id)?.focus();
    } },
  show ? h("div", { class: "see-film" }, show.box, show.moves ? sign : null) : null,
  h("div", { class: "see-text" },
    steps.length ? [h("div", { class: "see-ways" }, steps.map(({ button }) => button)), h("div", { class: "see-says" }, steps.map(({ words }) => words))] : null,
    h("div", { class: "see-about" },
      h("div", {}, h("h2", { id: "see-name", dir: "auto", text: app.name || app.id }), described(app), steps.length ? null : listed(app)),
      steps.length ? null : phones(app),
      h("div", { class: "dialog-actions" },
        h("button", { class: "button", type: "button", text: w("close"), onclick: () => close(true) }),
        h("a", { class: "button primary", href: "#app=" + encodeURIComponent(app.id), autofocus: keys, text: w("pickOpen"), onclick: open })))));
  document.body.append(dialog);
  dialog.showModal();
  if (!keys) dialog.focus(); // no control of it has a ring for a finger or a mouse
  if (at) dialog.style.transformOrigin = `${at.left + at.width / 2 - dialog.offsetLeft}px ${at.top + at.height / 2 - dialog.offsetTop}px`;
  history.pushState(history.state, "");
  addEventListener("popstate", stepped);
  shut = close;
  told(now);
  if (!show?.moves) return;
  show.told = told;
  ready();
  // The film waits until the view is there, so that not everything moves at once.
  void settled(dialog).then(() => { if (shut === close && !begun && now === "plays") start(); });
}

/** Has a tile show what its app is. Gives what belongs beside it: what the card says, which the page has whether it shows
 *  or not, and with button the one that shows the app larger, for the keyboard (shell.css). */
export function glance(tile: HTMLAnchorElement, app: App, button: boolean): (HTMLElement | null)[] {
  const about = [app.description, ...facts(app).map(({ words }) => words + ".")].filter(Boolean).join(" "), larger = button && pictured(app);
  if (!about && !pictured(app)) return [];
  tile.removeAttribute("title");
  const sign: HTMLElement | null = larger ? h("button", { id: "see-" + app.id, class: "see-app", type: "button",
    "aria-label": w("seeApp", app.name || app.id), onclick: () => see(app, "here", sign!) }, icon(icons.play)) : null;
  tile.addEventListener("pointerenter", (e) => {
    if (e.pointerType === "mouse") after(card ? NEXT : REST, () => present(tile, app, larger));
  });
  tile.addEventListener("pointerleave", () => after(LINGER, hide));
  tile.addEventListener("focus", () => { if (tile.matches(":focus-visible")) after(card ? NEXT : REST, () => present(tile, app, larger)); });
  if (!about) return [sign];
  const id = "about-" + app.id;
  tile.setAttribute("aria-describedby", id);
  return [h("span", { id, hidden: true, text: about }), sign];
}
