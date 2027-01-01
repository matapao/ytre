// The stage: one app (or an app's editor) filling the page, or several, split
// as any page here splits an area (split.ts). Browser tabs keep their own
// navigation. Installed windows share navigation across all panes.

import { profileKey, requireHomeWorker, soon } from "./api.js";
import { byId as $, h, icon, initial, putFrames, reloadFrame } from "./dom.js";
import { starterPreview } from "./creator.js";
import { icons } from "./icons.js";
import { CREATOR, appIn, invitedPage, isWebView, makeOf, paneName, viewOf, type View } from "./layout.js";
import { appFrame, type App } from "./home.js";
import { keptPage } from "./keep.js";
import { hearLaunches, launchPage } from "./launch.js";
import { openSplit, type Pane, type SplitOptions, WORDS } from "./split.js";
import { lang, w } from "./words.js";

type Panes = Extract<View, { kind: "panes" }>;

interface StageOptions {
  app: (id: string) => App | undefined;
  home: () => void;
  /** The person moved a line or an app, or chose a layout: this history entry says so, and nothing is opened anew. */
  resized: (v: Panes) => void;
  /** What else can be shown beside what is, and what can be done with a pane (split.ts). */
  add?: Required<SplitOptions>["add"];
  acts?: Required<SplitOptions>["acts"];
  /** A public home shows each app by its letter alone. */
  letters?: boolean;
  /** An app's editor, kept while the page is. */
  editor: (app: string) => HTMLElement;
  /** Paired devices reopen an app through their home for a fresh pass. */
  paired?: boolean;
  /** Only the owner's shell supplies its new-app pane. */
  creator?: () => HTMLElement;
  webView?: (key: string) => HTMLElement;
  viewTitle?: (key: string) => string | undefined;
  /** Open Creator beside the running app without leaving the stage. */
  openCreator?: (app: string) => void;
  /** Whether Creator is on: the person turns it on and off in the settings. */
  creatorOn?: () => boolean;
  editStarter?: (key: string) => void;
}

/** The same name in the tab title and the split controls. */
export function paneLabel(key: string, { app, viewTitle }: Pick<StageOptions, "app" | "viewTitle">): string {
  if (key === CREATOR) return w("creator");
  if (isWebView(key)) return viewTitle?.(key) ?? w("viewKind");
  const id = appIn(key), name = app(id)?.name || id;
  return makeOf(key) ? w("making", name) : paneName(key, name);
}

/** A pane as the split's small picture shows it. */
export function paneOf(key: string, o: Pick<StageOptions, "app" | "viewTitle" | "letters">): Pane {
  const name = paneLabel(key, o);
  return { id: key, name, mark: initial(name), picture: o.letters ? undefined : o.app(appIn(key))?.icon };
}

export interface Stage {
  show: (v: Panes) => void;
  hide: () => void;
  fullscreen: (active: boolean) => void;
  /** Remove every frame of an app that was replaced, including its editor. */
  forget: (app: string) => void;
  /** Loads an app's pane anew: it changed under it. */
  reload: (app: string) => void;
  /** An app's code changed. Its pane shows that at once, or offers it where the person has used the app. */
  changed: (app: string) => void;
}

/** A narrow screen, as a phone's held upright: apps side by side there stack, each the screen's width. */
export const NARROW = 640;
const narrow = matchMedia(`(max-width: ${NARROW}px)`);

// Capture the launch mode before an app enters native fullscreen.
export const standalone = matchMedia("(display-mode: standalone)").matches ||
  matchMedia("(display-mode: window-controls-overlay)").matches ||
  (navigator as Navigator & { standalone?: boolean }).standalone === true;

/** Back steps through the browser's joint history, including cross-origin frames.
 *  All apps always goes directly to the overview. No child message grants navigation. */
function navigation(stage: HTMLElement, home: () => void, actions: readonly HTMLElement[]) {
  // A standalone deep link may have no earlier entry. Add the overview once.
  if (standalone && viewOf(location.hash).kind === "panes" && !history.state?.fromHome) {
    const target = location.href;
    history.replaceState(null, "", location.pathname + location.search);
    history.pushState({ fromHome: true }, "", target);
  }
  const label = w("stageNavigation");
  const edge = h("button", { type: "button", class: "stage-edge", title: label,
    "aria-label": label, "aria-haspopup": "dialog" });
  const close = h("button", { type: "button", "aria-label": w("close"), onclick: () => menu.close() }, icon(icons.cross));
  const menu: HTMLDialogElement = h("dialog", { class: "stage-nav", "aria-label": label });
  const title = h("span", { class: "stage-title", dir: "auto" });
  const controls = h("nav", { class: "stage-controls", "aria-label": label },
    h("button", { type: "button", class: "stage-back", text: w("back"),
      onclick: () => { menu.close(); history.back(); } }),
    h("button", { type: "button", class: "stage-home",
      onclick: () => { menu.close(); home(); } }, icon(icons.grid), w("stageHome")),
    title, ...actions, close);
  menu.onclick = (e) => { if (e.target === menu) menu.close(); };
  stage.append(edge, menu);

  // One set of controls, in the window bar on desktop and a swipe menu
  // on smaller displays. Moving them never reloads a running app.
  function arrangeControls(): void {
    const bar = standalone && !narrow.matches;
    menu.close();
    edge.hidden = bar;
    close.hidden = bar;
    title.hidden = !bar;
    stage.classList.toggle("with-nav", bar);
    if (bar) stage.prepend(controls);
    else menu.append(controls);
  }
  arrangeControls();
  if (standalone) narrow.addEventListener("change", arrangeControls);

  // Listen only on this small target. The app keeps its gestures everywhere else.
  let start: PointerEvent | undefined;
  let dragged = false;
  edge.onpointerdown = (e) => {
    if (!e.isPrimary || e.button !== 0) return;
    start = e;
    dragged = false;
    edge.setPointerCapture(e.pointerId);
  };
  edge.onpointerup = (e) => {
    if (start?.pointerId !== e.pointerId) return;
    const dx = e.clientX - start.clientX;
    const dy = Math.abs(e.clientY - start.clientY);
    start = undefined;
    dragged = Math.abs(dx) > 10 || dy > 10;
    if (dx >= 60 && dx > dy * 2) history.back();
  };
  edge.onlostpointercapture = () => { start = undefined; };
  edge.onclick = (e) => {
    if (!dragged || e.detail === 0) menu.showModal();
  };
  return { menu, edge, title };
}

/** A frame hides TLS and network errors from Home. Follow the same route
 *  without an app credential before navigating. An opaque response means
 *  the other address answered. The real launch still checks every grant.
 *  An app kept on this device opens from it when nothing answers. */
async function openOnDevice(slot: HTMLElement, frame: HTMLIFrameElement, invited?: URL): Promise<void> {
  const status = h("div", { class: "app-opening", role: "status" }, w("openingApp", frame.title));
  slot.replaceChildren(status);
  let message = w("appUnreachable");
  const failed = (): void => status.replaceChildren(h("strong", { text: frame.title }), h("span", { text: message }),
    h("button", { type: "button", class: "button", text: w("retry"), onclick: () => void openOnDevice(slot, frame, invited) }));
  const kept = invited ? undefined : keptPage(frame.dataset.app ?? "");
  let slow = 0;
  let early: HTMLIFrameElement | undefined;
  if (kept) slow = window.setTimeout(() => {
    if (!status.isConnected) return;
    // Its own copy meanwhile. If the computer answers after all, and nobody has used the copy, it opens as it does there.
    const copy = frame.cloneNode() as HTMLIFrameElement;
    copy.src = kept;
    putFrames(copy, () => status.replaceWith(copy));
    early = copy;
  }, 4000);
  try {
    requireHomeWorker();
    const response = await fetch(frame.src, {
      method: "HEAD", mode: "no-cors", credentials: "same-origin", cache: "no-store",
      referrerPolicy: "no-referrer", signal: soon(undefined, 15_000),
    });
    // A gateway answers for a computer that is away.
    const away = response.status >= 502 && response.status <= 504;
    if (early) {
      if (away || !early.isConnected || document.activeElement === early) return;
      early.replaceWith(status);
      early = undefined;
    }
    if (response.type === "opaque" || response.status === 204) {
      const target = response.headers.get("X-WebApps-Page");
      if (!status.isConnected) return;
      requireHomeWorker();
      if (target && (!invited || invited.origin === target)) {
        // The page host's page calls the one it goes on to room.
        launchPage(status, frame, target, failed, target + (invited ? "/#" + new URLSearchParams({ room: invited.href, home: location.origin }) : "/.webapps/launch"));
      } else if (invited) failed();
      else putFrames(frame, () => status.replaceWith(frame));
      return;
    }
    if (away) throw new Error("away");
    if (response.status === 403 || response.status === 404) message = w("viewGone");
  } catch {
    // Away, or the browser cannot disclose whether DNS, TLS or the connection failed.
    if (early) return;
    if (kept && status.isConnected) {
      frame.src = kept;
      putFrames(frame, () => status.replaceWith(frame));
      return;
    }
  } finally {
    clearTimeout(slow);
  }
  failed();
}

const frameOf = (key: string, app?: App): HTMLIFrameElement =>
  appFrame(paneName(key, app?.name || appIn(key)), { src: app?.url ?? "about:blank", dataset: { app: appIn(key), pane: key },
    ...(key !== appIn(key) && { name: key }) }); // by which the page of a second window knows itself from the first's (app.ts)

/** Opens app's page in slot as the stage of a device's home opens it, for the home to hold (holding.ts). Once more,
 *  it opens the page again. */
export function heldFrame(slot: HTMLElement, app: App): void {
  void openOnDevice(slot, frameOf(app.id, app));
}

/** Says that what is shown has a newer version, and loads it only when the person asks. */
export function newerNotice(said: string, loads: string, load: () => void): HTMLElement {
  const notice = h("div", { class: "new-version", role: "status" },
    h("span", { text: said }),
    h("button", { type: "button", class: "button primary", text: loads, onclick: load }),
    h("button", { type: "button", class: "button", text: w("newVersionLater"), onclick: () => notice.remove() }));
  return notice;
}

/** The invitation that led this tab to a page of an app. The tab keeps it instead of the address, which shows, so that
 *  the same page opens when the tab is loaded again. At the home the tab lets go of it, and the app's tile opens the app. */
function takeInvitation(): ReturnType<typeof invitedPage> {
  const asked = invitedPage(location.hash);
  if (asked) {
    try {
      sessionStorage.setItem(profileKey("invitation"), location.hash);
    } catch { /* Loaded again, it opens the app. */ }
    history.replaceState(history.state, "", "/#app=" + asked.app);
    return asked;
  }
  let before: ReturnType<typeof invitedPage>;
  try {
    before = invitedPage(sessionStorage.getItem(profileKey("invitation")) ?? "");
  } catch { /* It kept none. */ }
  const at = viewOf(location.hash);
  if (before && at.kind === "panes" && at.panes.includes(before.app)) return before;
  dropInvitation();
  return undefined;
}

function dropInvitation(): void {
  try {
    sessionStorage.removeItem(profileKey("invitation"));
  } catch { /* It kept none. */ }
}

export function setupStage(o: StageOptions): Stage {
  const stage = $("stage");
  let invitation = o.paired ? takeInvitation() : undefined;
  if (o.paired) hearLaunches();
  const appAction = o.paired && standalone
    ? h("button", { type: "button", class: "stage-retry", hidden: true }, w("retry"))
    : o.creator && o.openCreator
      ? h("button", { type: "button", class: "stage-creator", hidden: true }, icon(icons.creator), w("openCreator"))
      : null;
  const splitAction = h("button", { type: "button", class: "stage-split", hidden: true }, icon(icons.split), w("splitTools"));
  const actions = [splitAction, ...(appAction ? [appAction] : [])];
  let nav = standalone ? navigation(stage, o.home, actions) : null;
  const slots = new Map<string, HTMLElement>();
  let view: Panes | null = null;
  const split = openSplit({
    area: stage, narrow: NARROW, turn: true, words: WORDS[lang], ...(o.add && { add: o.add }), ...(o.acts && { acts: o.acts }),
    more: [{ id: "home", name: w("stageHome"), d: "M4 4h6v6H4zM14 4h6v6h-6zM4 14h6v6H4zM14 14h6v6h-6z", act: o.home }],
    changed: ({ layout, sizes, panes }) => { if (view) o.resized(view = { ...view, layout, sizes, panes }); },
  });
  splitAction.onclick = () => {
    nav?.menu.close();
    split.open(splitAction);
  };

  // The apps used since they loaded: what was typed there may be lost if they load again. Their pages are on other
  // origins and say nothing of it here, but the focus goes to their frame.
  const used = new WeakSet<Element>();
  let watching = 0;
  function noteUse(): void {
    const at = document.activeElement;
    if (at?.matches("iframe.app-frame")) used.add(at);
  }

  function singleApp(): string | undefined {
    const key = view?.panes.length === 1 ? view.panes[0] : undefined;
    return key && !makeOf(key) && o.app(appIn(key)) ? appIn(key) : undefined;
  }
  if (appAction) appAction.onclick = () => {
    const app = singleApp();
    if (!app || !nav || (!nav.edge.hidden && !nav.menu.open)) return;
    nav.menu.close();
    if (o.paired) shown.reload(app);
    else o.openCreator?.(app);
  };

  function openPaired(slot: HTMLElement, frame: HTMLIFrameElement, key: string): void {
    const invited = invitation?.app === key ? invitation.page : undefined;
    if (invited) used.add(frame); // loaded again, it would be away from the others for a while
    void openOnDevice(slot, frame, invited);
  }

  function slotFor(key: string): HTMLElement {
    let slot = slots.get(key);
    const app = o.app(appIn(key));
    const edit = o.creatorOn?.() ? o.editStarter : undefined;
    const starter = !!(app?.starter && edit);
    if (slot && slot.classList.contains("starter") === starter) return slot;
    slot?.remove();
    const made = makeOf(key);
    if (key === CREATOR) {
      slot = h("div", { class: "slot" }, o.creator?.());
    } else if (isWebView(key)) {
      slot = h("div", { class: "slot" }, o.webView?.(key));
    } else if (made) {
      slot = h("div", { class: "slot" }, o.editor(made));
    } else if (app?.starter && edit) {
      slot = h("div", { class: "slot starter" }, starterPreview(app.name, () => edit(key)));
    } else {
      const frame = frameOf(key, app);
      slot = h("div", { class: "slot" });
      if (o.paired && app) openPaired(slot, frame, key);
      else slot.append(frame);
    }
    slots.set(key, slot);
    putFrames(slot, (pane) => stage.append(pane));
    return slot;
  }

  /** An app's panes. Its editor is none of them. */
  const panesOf = (app: string): [string, HTMLElement][] => [...slots].filter(([key]) => !makeOf(key) && appIn(key) === app);

  function reload(key: string, slot: HTMLElement): void {
    const url = o.app(appIn(key))?.url;
    if (!url) return;
    const frame = slot.querySelector<HTMLIFrameElement>("iframe.app-frame");
    if (!frame) {
      slot.querySelector<HTMLButtonElement>(".app-opening button")?.click();
      return;
    }
    slot.querySelector(".new-version")?.remove();
    if (document.activeElement === frame) frame.blur();
    used.delete(frame);
    if (o.paired) frame.remove();
    reloadFrame(frame, url);
    if (o.paired) openPaired(slot, frame, key);
  }

  const shown: Stage = {
    // The home entered fullscreen, hiding the browser's Back button.
    fullscreen(active) {
      if (standalone || active === !!nav) return;
      nav?.menu.close();
      nav?.menu.remove();
      nav?.edge.remove();
      nav = active ? navigation(stage, o.home, actions) : null;
    },
    show(v) {
      if (nav && !history.state?.fromHome) history.replaceState({ fromHome: true }, "");
      view = v;
      watching ||= window.setInterval(noteUse, 1000);
      if (appAction) appAction.hidden = !singleApp() || (!o.paired && !o.creatorOn?.());
      splitAction.hidden = v.panes.length < 2 && !o.add?.choices().length;
      if (nav) nav.title.textContent = v.panes.map((key) => paneLabel(key, o)).join(" · ");
      stage.hidden = false;
      for (const [key, slot] of slots) {
        if (v.panes.includes(key)) continue;
        slot.remove();
        slots.delete(key);
      }
      split.show(v.panes.map((key) => ({ ...paneOf(key, o), element: slotFor(key) })), v);
    },
    hide() {
      if (view && invitation) { // and not while the list of apps is waited for
        invitation = undefined;
        dropInvitation();
      }
      nav?.menu.close();
      split.show([]);
      view = null;
      clearInterval(watching);
      watching = 0;
      stage.hidden = true;
      for (const slot of slots.values()) slot.remove();
      slots.clear();
    },
    forget(app) {
      nav?.menu.close();
      split.close();
      for (const [key, slot] of slots) {
        if (appIn(key) !== app) continue;
        slot.remove();
        slots.delete(key);
      }
    },
    reload(app) {
      for (const [key, slot] of panesOf(app)) reload(key, slot);
    },
    changed(app) {
      noteUse();
      for (const [key, slot] of panesOf(app)) {
        const frame = slot.querySelector("iframe.app-frame");
        if (!frame || !used.has(frame)) reload(key, slot);
        else if (!slot.querySelector(".new-version"))
          slot.append(newerNotice(w("newVersion", o.app(app)?.name ?? app), w("newVersionShow"), () => reload(key, slot)));
      }
    },
  };
  return shown;
}
