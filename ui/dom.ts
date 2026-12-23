// Small DOM helpers. Text from the API is always set as text, never as HTML.

import { locale, product, w } from "./words.js";

/** A listener, for an attribute named on…. */
type Listener = (event: Event) => void;

/** What an attribute of h() may be: see h(). */
type AttrValue = string | number | boolean | null | undefined | Listener | Readonly<Record<string, string>>;

type Attrs = Readonly<Record<string, AttrValue>>;

/** What h() appends: nodes, text, and lists of them; null, undefined and false are skipped. */
type Child = Node | string | number | boolean | null | undefined | readonly Child[];

/**
 * h("div", {class: "x", onclick: fn}, child, "text", [more])
 * Attributes: on* become listeners, `text` becomes textContent,
 * booleans set or omit the attribute, null and undefined are skipped.
 */
export function h<K extends keyof HTMLElementTagNameMap>(tag: K, attrs: Attrs | null = {}, ...children: Child[]): HTMLElementTagNameMap[K] {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === null || v === undefined || v === false) continue;
    if (k.startsWith("on") && typeof v === "function") el.addEventListener(k.slice(2), v);
    else if (k === "text") el.textContent = String(v);
    else if (k === "dataset") {
      if (typeof v === "object") Object.assign(el.dataset, v);
    } else if (v === true) el.setAttribute(k, "");
    else el.setAttribute(k, String(v));
  }
  append(el, children);
  return el;
}

function append(el: HTMLElement, children: readonly Child[]): void {
  for (const c of children) {
    if (c === null || c === undefined || c === false) continue;
    if (Array.isArray(c)) append(el, c);
    else el.append(c instanceof Node ? c : String(c));
  }
}

/**
 * Tells the stylesheet which of some sizes a box is smaller than, in its data-under: w640 for 640 pixels across, h560
 * for 560 down. A pane beside another is narrower than the window, so a media query doesn't say.
 */
export function tellSize(box: HTMLElement, ...sizes: readonly `${"w" | "h"}${number}`[]): void {
  new ResizeObserver(([entry]) => {
    if (!entry) return;
    const { width, height } = entry.contentRect;
    box.dataset.under = sizes.filter((s) => (s[0] === "w" ? width : height) < Number(s.slice(1))).join(" ");
  }).observe(box);
}

/** An inline icon from icons.ts. */
export function icon(svg: string, cls = "icon"): HTMLSpanElement {
  const span = h("span", { class: cls, "aria-hidden": "true" });
  span.innerHTML = svg;
  return span;
}

/** Save a local file without asking the server to host it. */
export function download(blob: Blob, name: string): void {
  const url = URL.createObjectURL(blob);
  const a = h("a", { href: url, download: name });
  document.body.append(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}

/**
 * Gives a frame its page once the frame is laid out in its place. When that page goes on to another at once, Chrome may
 * otherwise make the second before it has heard that the frame is shown. It then never lays it out, and the frame stays empty.
 */
function loadFrame(frame: HTMLIFrameElement, src: string): void {
  frame.getBoundingClientRect();
  frame.src = src;
}

/** Puts el in the page with put. The frames in it get their pages there, not before. */
export function putFrames<T extends Element>(el: T, put: (el: T) => void): void {
  const pages = [el, ...el.querySelectorAll("iframe")].flatMap((frame) => {
    const src = frame instanceof HTMLIFrameElement && frame.getAttribute("src");
    return src ? [{ frame, src }] : [];
  });
  for (const { frame } of pages) frame.removeAttribute("src");
  put(el);
  for (const { frame, src } of pages) loadFrame(frame, src);
}

let frameVersion = 0;

/** Reload without losing the app's own fragment or query. */
export function reloadFrame(frame: HTMLIFrameElement, src: string): void {
  const url = new URL(src, location.href);
  url.searchParams.append("v", String(++frameVersion));
  loadFrame(frame, url.href);
}

export function hostOf(addr = ""): string {
  try {
    return new URL(addr).host;
  } catch {
    return addr;
  }
}

/** The page's element with this id, as the type it must be; throws when the page has none. */
export function byId(id: string): HTMLElement;
export function byId<T extends HTMLElement>(id: string, type: abstract new () => T): T;
export function byId(id: string, type: abstract new () => HTMLElement = HTMLElement): HTMLElement {
  const el = document.getElementById(id);
  if (!(el instanceof type)) throw new Error(`The page has no ${type.name} #${id}.`);
  return el;
}

/** Return a whole code point, including letters outside the BMP. */
export const initial = (name: string): string => [...name.trim()][0]?.toUpperCase() || "?";

export const timestamp = (iso?: string): number => Date.parse(iso ?? "") || 0;

const rtf = new Intl.RelativeTimeFormat(locale, { numeric: "auto" });
const timeFmt = new Intl.DateTimeFormat(locale, { hour: "2-digit", minute: "2-digit", second: "2-digit" });
const fullFmt = new Intl.DateTimeFormat(locale, { dateStyle: "medium", timeStyle: "medium" });

/** "2 minutes ago" for recent times, the clock time after an hour. */
function when(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const s = Math.round((d.getTime() - Date.now()) / 1000);
  if (Math.abs(s) < 10) return rtf.format(0, "second");
  if (Math.abs(s) < 60) return rtf.format(s, "second");
  if (Math.abs(s) < 3600) return rtf.format(Math.round(s / 60), "minute");
  if (Math.abs(s) < 86400) return timeFmt.format(d);
  return fullFmt.format(d);
}

export function fullTime(iso: string): string {
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? "" : fullFmt.format(d);
}

/** A <time> that says when, with the full time as its tooltip. */
export function timeEl(iso: string): HTMLTimeElement {
  return h("time", { datetime: iso, title: fullTime(iso), text: when(iso) });
}

/** Re-renders every <time> under root, so "just now" ages. */
export function refreshTimes(root: ParentNode): void {
  for (const t of root.querySelectorAll("time[datetime]")) {
    const text = when(t.getAttribute("datetime") ?? "");
    if (t.textContent !== text) t.textContent = text;
  }
}

export interface AppIdentity {
  id: string;
  name: string;
  installation?: string;
  /** Its pages can answer requests: app.json declares operations. In the settings of other devices. */
  answers?: boolean;
}

const asId = (name: string): string => name.trim().toLowerCase().replace(/\s+/g, "-");

/** Whether an app has the id a card or list gives the product itself, or the person's own conversations. */
const takesOwnName = (id: string): boolean => [product, w("chat"), w("creator")].some((s) => asId(s) === id);

/** Whether an app's name says which app it is: its id as ids are written, and not a name ytre goes by here. */
export const nameSaysId = (name: string, id: string): boolean => asId(name) === id && !takesOwnName(id);

/** An app's name, with its id where the name alone could be another's. */
export const appLabel = (app: AppIdentity): string =>
  !app.name ? app.id : nameSaysId(app.name, app.id) ? app.name : `${app.name} (${app.id})`;

/** An app on an approval card. An app names itself, so a name that isn't its id as ids are written stays off the card. */
export const cardApp = (id: string, name = ""): string =>
  takesOwnName(id) ? `${id} (${w("kindApp")})` : nameSaysId(name, id) ? name.trim() : id;

/** A grant is toggled against the last acknowledged list. The caller refreshes it after a save or conflict, and takes no
 *  press meanwhile. busy tells the person so, and leaves the keyboard where it is, which a disabled button doesn't. */
export function grantButtons(apps: readonly AppIdentity[], granted: readonly string[],
    change: (apps: string[]) => void, busy = false): HTMLElement {
  return h("span", { class: "conn-chips" }, apps.map((app) => {
    const allowed = granted.includes(app.id);
    return h("button", {
      type: "button", class: "conn-chip", "aria-disabled": busy && "true", "aria-pressed": String(allowed),
      text: appLabel(app),
      onclick: () => change(allowed ? granted.filter((id) => id !== app.id) : [...granted, app.id]),
    });
  }));
}

/** What a control is in a list drawn anew: its id, or else its row (data-row) with what its data says it is or its words. */
const keyOf = (el: HTMLElement): string => el.id || JSON.stringify([el.closest<HTMLElement>("[data-row]")?.dataset.row, el.tagName,
  Object.keys(el.dataset).length ? el.dataset : [el.className, el.textContent]]);

/** The fields a person types in, in a box. */
const fieldsIn = (box: HTMLElement): NodeListOf<HTMLInputElement> => box.querySelectorAll('input:not([type="checkbox"], [type="radio"])');

/** Whether nothing that shows has the keyboard. A control that is removed leaves it to the page, one in a dialog that has closed a moment later. */
const keyboardFree = (): boolean => document.activeElement === document.body || !document.activeElement?.getClientRects().length;

/**
 * For boxes whose contents are drawn anew: remembers what is typed in them, and which control has the keyboard. What it
 * returns gives both back once they are drawn, each to the same control: text only to a field drawn with what it had
 * before, and the keyboard only when nothing else has taken it. When its control is gone, instead(box) says what gets it.
 */
export function holdPlace(...boxes: HTMLElement[]): (instead?: (box: HTMLElement) => HTMLElement | null) => void {
  const active = document.activeElement;
  const held = boxes.map((box) => ({
    box,
    typed: new Map([...fieldsIn(box)].filter((el) => el.value !== el.defaultValue)
      .map((el) => [keyOf(el), { drawn: el.defaultValue, text: el.value }])),
    focused: active instanceof HTMLElement && box.contains(active) ? keyOf(active) : "",
  }));
  const field = active instanceof HTMLInputElement && active.selectionStart !== null ? active : null;
  const at = field && [field.selectionStart, field.selectionEnd, field.selectionDirection ?? undefined] as const;
  return (instead) => {
    for (const { box, typed, focused } of held) {
      for (const el of fieldsIn(box)) {
        const was = typed.get(keyOf(el));
        if (was && el.value === was.drawn) el.value = was.text;
      }
      if (!focused || !keyboardFree()) continue;
      const next = [...box.querySelectorAll<HTMLElement>("a, button, input, summary, [tabindex]")].find((el) => keyOf(el) === focused);
      next?.focus({ preventScroll: true });
      if (keyboardFree()) instead?.(box)?.focus();
      else if (at && next instanceof HTMLInputElement) next.setSelectionRange(...at);
    }
  };
}

/** Puts els into container in order, moving only what is out of place. */
export function reconcile(container: Element, els: readonly Element[]): void {
  const want = new Set<Element>(els);
  for (const child of [...container.children]) if (!want.has(child)) child.remove();
  els.forEach((el, i) => {
    if (container.children[i] !== el) container.insertBefore(el, container.children[i] || null);
  });
}

/** A request the person decides on: where it is among those beside it, and since when it has shown there. */
interface Place { parent: Element | null; index: number; since: number }
const places = new WeakMap<Element, Place>();

function placeOf(request: Element): Place | undefined {
  if (!request.getClientRects().length) {
    places.delete(request); // new to the person when it shows
    return undefined;
  }
  const had = places.get(request), parent = request.parentElement;
  let index = 0;
  for (let el = request.previousElementSibling; el; el = el.previousElementSibling) if (el.matches(".card, .ask-card")) index++;
  if (had?.parent === parent && had.index === index) return had;
  const place = { parent, index, since: performance.now() };
  places.set(request, place);
  return place;
}

/** Notes where requests are, once they are drawn or come on screen. */
export function notePlaces(requests: Iterable<Element>): void {
  for (const el of requests) placeOf(el);
}

/** Whether a request has been where it is for half a second. A press before that was meant for what was there before it,
 *  as the second of a double click is. */
export const settled = (request: Element): boolean => performance.now() - (placeOf(request)?.since ?? Infinity) >= 500;

/** What shows nothing by itself, or turns the text around it the other way: all but line ends. */
const UNSEEN = /(?![\t\n\r])[\p{Cc}\p{Cf}\p{Zl}\p{Zp}\p{Default_Ignorable_Code_Point}]/gu;

/** One of them as text is written with it: the style of an emoji, a joiner between two, and one beside a character of the
 *  scripts that have them, from Arabic to Sinhala. The form of an ideograph isn't among them: each could carry a letter. */
const WRITTEN = /^(?:(?![0-9#*])\p{Emoji}[\ufe0e\ufe0f]|[0-9#*]\ufe0f\u20e3|(?![0-9#*])[\p{Emoji}\ufe0f]\u200d(?![0-9#*])\p{Emoji}|[\u0600-\u0dff][\u200c\u200d]|[^\u200c\u200d][\u200c\u200d][\u0600-\u0dff])/u;

/** A text cut at each that isn't written so, as it could carry what nobody sees: every second part is one. */
export function unseen(text: string): string[] {
  const parts: string[] = [];
  let from = 0;
  for (const { 0: found, index: at } of text.matchAll(UNSEEN)) {
    const before = at > from ? [...text.slice(Math.max(0, at - 2), at)].pop() ?? "" : " ";
    if (WRITTEN.test(before + text.slice(at, at + 4))) continue;
    parts.push(text.slice(from, at), found);
    from = at + found.length;
  }
  return [...parts, text.slice(from)];
}

/** Shows each such character in a box's text by its number, so that what the person reads is what is sent. */
export function reveal<T extends Element>(box: T): T {
  const texts = document.createTreeWalker(box, NodeFilter.SHOW_TEXT), found: [Text, string[]][] = [];
  while (texts.nextNode()) {
    if (!(texts.currentNode instanceof Text)) continue;
    const parts = unseen(texts.currentNode.data);
    if (parts.length > 1) found.push([texts.currentNode, parts]);
  }
  for (const [node, parts] of found) {
    node.replaceWith(...parts.map((part, i) =>
      i % 2 ? h("mark", { text: "U+" + (part.codePointAt(0) ?? 0).toString(16).toUpperCase().padStart(4, "0") }) : part));
  }
  return box;
}
