// An app's editor, a pane of the stage like any app: the app as it is now fills it, and on its right a panel
// holds the conversation with the person's own agent runtime, which works in the app's own folder, what a version
// changed in the app's files, and the app's versions, each to go back to. Every turn that changed the app is
// a version (the shell's revisions); the app reloads as one ends. ytre shapes nothing of the app: what it
// is and looks like is the person's and their runtime's.

import { sourceEditor } from "./source.js";
import { appFrame, tileFor, type App } from "./home.js";
import { w } from "./words.js";
import { api, errorMessage, isRecord, listIn, profileKey, text } from "./api.js";
import { h, icon, timeEl, refreshTimes, reloadFrame, tellSize } from "./dom.js";
import { icons } from "./icons.js";
import { Conversation, conversationDom, emptyConversation } from "./chat.js";
import { closePaneButton, starterPreview } from "./creator.js";
import { comparison, said, type FileChange } from "./changes.js";
import { dropdown } from "./menu.js";

interface Revision {
  hash: string;
  message: string;
  at: string;
  /** How many files it added, removed or changed. */
  files: number;
}

interface EditorOptions {
  /** Devices may manage versions, but never start or resume a turn. */
  agent: boolean;
  /** Whether an agent runtime is on, to talk with. Without one the person edits the files themselves. */
  ask: () => boolean;
  /** The app, as the shell said last. */
  app: () => App | undefined;
  /** An app's name by its id. */
  nameOf: (id: string) => string;
  isStopped: () => boolean;
  /** The apps changed here (a lock, a copy, a version): read them again. */
  appsChanged: () => Promise<void>;
  openCopy: (id: string) => void;
  close: () => void;
  /** Creator's list of apps, which an app's editor is opened from. */
  projects: () => void;
  /** Opens where an agent runtime is turned on. */
  settings: () => void;
  /** Opens where the app is kept besides this computer: this computer's alone, so none on a device. */
  storage?: () => void;
  /** Opens what the app's AI work may do without asking: the person's to choose where they decide the rest. */
  choices?: () => void;
  /** Saves the app as a file to send (catalogue.ts): this computer's alone, as storage is. */
  share?: () => Promise<void>;
}

export interface Editor {
  el: HTMLElement;
  dispose: () => void;
  /** It came on screen, or its app changed. */
  shown: () => void;
  /** Its app's files changed under it: the app and its versions are loaded anew. */
  changed: () => void;
  /** Puts text in its conversation's composer, for the person to write the rest and send. */
  draft: (text: string) => void;
}

const WIDTHS = [
  { key: "desktop", word: "widthFull", px: 0 },
  { key: "tablet", word: "widthTablet", px: 820 },
  { key: "phone", word: "widthPhone", px: 390 },
] as const;

const TABS = [
  { key: "chat", word: "conversation" },
  { key: "files", word: "projectFiles" },
  { key: "changes", word: "tabChanges" },
  { key: "history", word: "tabHistory" },
] as const;
type Tab = (typeof TABS)[number]["key"];

let editors = 0;

export function editorKey(id: string, installation = ""): string {
  return profileKey("make-" + id + (installation ? ":" + installation : ""));
}

export function makeEditor(id: string, o: EditorOptions): Editor {
  const n = ++editors;
  const uid = (part: string): string => `editor-${n}-${part}`;
  const app = (): App => o.app() ?? { id, name: id, url: "about:blank" };
  const installation = app().installation ?? "";
  const told = { 423: w("makeBusy") };
  const locked = (): boolean => Boolean(app().locked);
  let historyRequest = 0;
  let changesRequest = 0;
  let tab: Tab = !o.agent ? "history" : o.ask() ? "chat" : "files";
  let selected = ""; // when the version whose changes show was saved; "" the newest
  let versions: Revision[] = [];

  // ------------------------------------------------------------ the app ---

  let frame = appFrame("", { class: "editor-frame" });
  const frameBox = h("div", { class: "editor-frame-box" }, frame);
  let loads = 0;
  const reload = (): void => {
    if (frame.hidden) return;
    loads++;
    reloadFrame(frame, app().url);
  };
  const syncPreview = (): void => {
    const shown = frameBox.querySelector(".preview-empty");
    if (app().starter) {
      if (!frame.hidden) {
        // A new frame, so the page that was here ends.
        const empty = appFrame(frame.title, { class: "editor-frame", hidden: true });
        frame.replaceWith(empty);
        frame = empty;
      }
      const now = starterPreview(app(), undefined, o.ask());
      if (!shown) frameBox.append(now);
      else if (shown.textContent !== now.textContent) shown.replaceWith(now);
    } else if (frame.hidden) {
      frame.hidden = false;
      shown?.remove();
      reload();
    }
  };
  /** The app has changed: read what it is now, and load it once. */
  const renew = async (): Promise<void> => {
    const before = loads;
    await o.appsChanged();
    syncPreview();
    if (loads === before) reload();
  };
  const widths = h("div", { class: "segmented", role: "radiogroup", "aria-label": w("previewWidth") });
  for (const wd of WIDTHS) {
    const rid = uid("w-" + wd.key);
    widths.append(
      h("input", {
        type: "radio",
        name: uid("width"),
        id: rid,
        checked: wd.px === 0,
        onchange: () => {
          frameBox.style.setProperty("--frame-w", wd.px ? wd.px + "px" : "100%");
          frameBox.classList.toggle("framed", wd.px > 0);
        },
      }),
      h("label", { for: rid, title: w(wd.word) }, icon(icons[wd.key]),
        h("span", { class: "visually-hidden", text: w(wd.word) })),
    );
  }
  const side = h("aside", { class: "editor-side", id: uid("side"), "aria-label": w("panel") });
  // The app's name, in the panel's head or in the bar while the panel is closed.
  const title = h("h1", { class: "editor-title", id: uid("title") });
  const barName = h("div", { class: "editor-bar-name" });
  const panelButton = h("button", { class: "icon-button editor-toggle", type: "button",
    "aria-controls": side.id, "aria-expanded": "true", title: w("panel") },
    h("span", { class: "wide-toggle" }, icon(icons.panel), h("span", { class: "visually-hidden", text: w("panel") })),
    h("span", { class: "narrow-toggle" }, icon(icons.preview), w("preview")));
  panelButton.addEventListener("click", () => {
    const open = side.hidden;
    side.hidden = !open;
    panelButton.setAttribute("aria-expanded", String(open));
    panelButton.querySelector(".narrow-toggle")?.replaceChildren(
      icon(open ? icons.preview : o.agent ? icons.pencil : icons.panel), w(open ? "preview" : o.agent ? "edit" : "tabHistory"));
    (open ? names : barName).prepend(title);
    if (open && tab === "chat") conversation?.shown();
  });
  const bar = h(
    "div",
    { class: "editor-bar", role: "group", "aria-label": w("previewOf", app().name) },
    o.agent && h("button", { class: "editor-back", type: "button", title: w("backToList"), "aria-label": w("backToList"),
      onclick: o.projects }, icon(icons.back), h("span", { text: w("backToList") })),
    barName,
    widths,
    h("button", { class: "icon-button", type: "button", title: w("reloadPreview"), "aria-label": w("reloadPreview"), onclick: () => frame.hidden ? void o.appsChanged() : reload() }, icon(icons.reload)),
    h("span", { class: "editor-bar-gap" }),
    panelButton,
    closePaneButton(o.close),
  );
  const view = h("div", { class: "editor-view" }, bar, frameBox);

  // ---------------------------------------------------------- the panel ---

  const sub = h("p", { class: "editor-sub muted small" });
  const names = h("div", { class: "editor-names" }, title, sub);
  const art = h("span", { class: "editor-art" });
  let drawn = ""; // what its tile shows
  const headError = h("p", { class: "error-line", role: "alert", hidden: true });

  // What can be done with the app, by name. One that can't be used now can still be reached, and says why.
  const moreButton = h("summary", { class: "button", "aria-haspopup": "menu" }, icon(icons.more), w("more"));
  const action = (drawing: string, word: Parameters<typeof w>[0], act: () => void) => {
    const label = h("span", { class: "menu-label", text: w(word) }), why = h("span", { class: "menu-hint", hidden: true });
    const el = h("button", { class: "menu-item", type: "button", role: "menuitem", tabindex: -1, onclick: () => {
      if (el.getAttribute("aria-disabled") === "true") return;
      more.open = false;
      moreButton.focus(); // what it opens gives the keyboard back here
      headError.hidden = true;
      act();
    } }, icon(drawing), h("span", {}, label, why));
    return { el, name: (text: string) => { label.textContent = text; }, stop: (stopped: boolean, reason = "") => {
      el.setAttribute("aria-disabled", String(stopped));
      why.textContent = reason;
      why.hidden = !reason;
    } };
  };
  const lockAction = action(icons.lock, "lock", () => setLock(!locked()));
  const copyAction = action(icons.copy, "makeCopy", copy);
  const { choices, storage, share } = o;
  const choicesAction = choices && action(icons.shield, "choices", choices);
  const storageAction = storage && action(icons.storage, "storage", storage);
  const shareAction = share && action(icons.share, "share", () => void share().catch((err: unknown) => failed("", err)));
  const more: HTMLDetailsElement = dropdown(moreButton, h("div", { class: "menu-list", role: "menu", "aria-label": w("more") },
    [lockAction, copyAction, choicesAction, storageAction, shareAction].map((a) => a && a.el)));

  // Its lock, above everything the lock stops.
  const lockText = h("p", {});
  const unlockButton = h("button", { class: "button", type: "button", text: w("unlock"), onclick: () => setLock(false) });
  const lockBar = h("div", { class: "editor-lock", hidden: true }, icon(icons.lock), lockText, unlockButton);
  const head = h("header", { class: "editor-head" }, art, names, more, headError);

  const tabButtons = new Map<Tab, HTMLButtonElement>();
  const panels = new Map<Tab, HTMLElement>();
  const tablist = h("div", { class: "editor-tabs", role: "tablist", "aria-labelledby": title.id });
  const tabs = TABS.filter((t) => o.agent || (t.key !== "chat" && t.key !== "files"));
  for (const t of tabs) {
    const b = h("button", { class: "editor-tab", type: "button", role: "tab", id: uid("tab-" + t.key), "aria-controls": uid("panel-" + t.key), text: w(t.word) });
    b.addEventListener("click", () => showTab(t.key));
    b.addEventListener("keydown", (e) => {
      const i = tabs.indexOf(t);
      let to = -1;
      if (e.key === "ArrowRight") to = (i + 1) % tabs.length;
      else if (e.key === "ArrowLeft") to = (i - 1 + tabs.length) % tabs.length;
      else if (e.key === "Home") to = 0;
      else if (e.key === "End") to = tabs.length - 1;
      const next = tabs[to];
      if (!next) return;
      e.preventDefault();
      showTab(next.key);
      tabButtons.get(next.key)?.focus();
    });
    tabButtons.set(t.key, b);
    tablist.append(b);
    panels.set(t.key, h("div", { class: "editor-panel panel-" + t.key, role: "tabpanel", id: uid("panel-" + t.key), "aria-labelledby": b.id, tabindex: t.key === "chat" ? null : "0" }));
  }

  function showTab(t: Tab): void {
    tab = t;
    for (const [key, b] of tabButtons) {
      b.setAttribute("aria-selected", String(key === t));
      b.tabIndex = key === t ? 0 : -1;
    }
    for (const [key, p] of panels) p.hidden = key !== t;
    if (t === "chat" && !side.hidden) conversation?.shown();
    if (t === "files") files?.();
    if (t === "history") void loadVersions();
    if (t === "changes") void loadChanges();
  }

  const blocked = () => app().maker ? w("makerLockedNote", app().name) : locked() ? w("lockedNote", app().name) : "";
  const files = o.agent ? sourceEditor(panels.get("files")!, id, installation, blocked, async () => {
    selected = "";
    await renew();
  }) : null;

  // The conversation: the person's agent runtime, working in the app's own folder.
  let conversation: Conversation | null = null;
  // Without one, what the conversation is and what it needs.
  const talkOff = emptyConversation(w("talkOff"), w("talkOffMore"), "h2");
  talkOff.append(h("button", { class: "button", type: "button", text: w("openSettings"), onclick: o.settings }));
  const conv = conversationDom(uid("conv"));
  if (o.agent) {
    conversation = new Conversation(conv.els, {
      key: editorKey(id, installation),
      body: { make: id, installation },
      isStopped: o.isStopped,
      blocked,
      empty: () => emptyConversation(w("makeEmpty", app().name), w("makeEmptyMore"), "h2"),
      onDone: (end) => {
        // Whatever the turn did, the app as it is now.
        if (!end.revision) {
          reload();
          return;
        }
        conversation?.add("note", w("keptVersion"));
        selected = "";
        void renew();
        if (tab === "history") void loadVersions();
        if (tab === "changes") void loadChanges();
      },
    });
    panels.get("chat")?.append(talkOff, conv.root);
  }

  // ----------------------------------------------------------- versions ---

  async function loadVersions(onError = panels.get("history")): Promise<boolean> {
    const request = ++historyRequest;
    try {
      const got = await api(`/shell/apps/${encodeURIComponent(id)}/revisions`, { installation });
      if (request !== historyRequest) return false;
      versions = listIn<Revision>(got, "revisions");
      const history = panels.get("history");
      if (history) renderVersions(history);
      return true;
    } catch (err) {
      if (request === historyRequest) onError?.replaceChildren(h("p", { class: "error-line", role: "alert", text: w("historyError") + errorMessage(err) }));
      return false;
    }
  }

  function renderVersions(panel: HTMLElement): void {
    panel.replaceChildren();
    if (!versions.length) {
      panel.append(h("p", { class: "empty small", text: w("historyNone") }));
      return;
    }
    const list = h("ol", { class: "versions" });
    versions.forEach((v, i) => {
      const goBack = h("button", { class: "button", type: "button", text: w("goBack"), disabled: i === 0 || locked() });
      goBack.addEventListener("click", () => void back(v, goBack));
      list.append(
        h(
          "li",
          { class: "version" + (i === 0 ? " current" : "") },
          h("div", { class: "version-text" }, h("strong", { text: said(v.message) }), i === 0 ? h("span", { class: "tag", text: w("now") }) : null),
          h("div", { class: "version-meta muted small" }, timeEl(v.at),
            h("span", { text: v.files === 1 ? w("versionFile") : w("versionFiles", String(v.files)) })),
          h(
            "div",
            { class: "version-actions" },
            h("button", {
              class: "button",
              type: "button",
              text: w("seeChanges"),
              onclick: () => {
                selected = v.at;
                showTab("changes");
                tabButtons.get("changes")?.focus();
              },
            }),
            goBack,
          ),
        ),
      );
    });
    panel.append(list);
  }

  async function back(v: Revision, button: HTMLButtonElement): Promise<void> {
    button.disabled = true;
    try {
      await api(`/shell/apps/${encodeURIComponent(id)}/restore`, { method: "POST", installation, body: { hash: v.hash }, told });
      selected = "";
      await renew();
      await loadVersions();
    } catch (err) {
      button.disabled = false;
      panels.get("history")?.prepend(h("p", { class: "error-line", role: "alert", text: w("goBackError") + errorMessage(err) }));
    }
  }

  // ------------------------------------------------------------ changes ---

  async function loadChanges(): Promise<void> {
    const panel = panels.get("changes");
    if (!panel) return;
    const request = ++changesRequest;
    if ((!selected || !versions.length) && !(await loadVersions(panel))) return;
    if (request !== changesRequest) return;
    const v = versions.find((x) => x.at === selected) ?? versions[0];
    if (!v) {
      panel.replaceChildren(h("p", { class: "empty small", text: w("changesNone") }));
      return;
    }
    try {
      const files = listIn<FileChange>(await api(`/shell/apps/${encodeURIComponent(id)}/revisions/${v.hash}?at=${encodeURIComponent(v.at)}`, { installation }), "files");
      if (request !== changesRequest) return;
      const [lines, changed] = comparison(files);
      panel.replaceChildren(
        h("div", { class: "changes-head" }, h("h2", { text: w("changesIn", said(v.message)) }), h("div", { class: "muted small" }, timeEl(v.at), lines)),
        files.length ? changed : h("p", { class: "empty small", text: w("changesNone") }),
      );
    } catch (err) {
      if (request !== changesRequest) return;
      panel.replaceChildren(h("p", { class: "error-line", role: "alert", text: w("historyError") + errorMessage(err) }));
    }
  }

  // -------------------------------------------------------- lock, copy ---

  let changing = false; // its lock, or a copy of it being made

  function renderHead(): void {
    const a = app();
    title.textContent = a.name;
    if (drawn !== a.name + a.icon) art.replaceChildren(tileFor(a));
    drawn = a.name + a.icon;
    sub.textContent = a.copyOf ? w("aCopy", o.nameOf(a.copyOf)) : "";
    sub.hidden = !a.copyOf;
    lockAction.name(w(a.maker ? "makerLocked" : a.locked ? "unlock" : "lock"));
    lockAction.stop(changing || !!a.maker);
    copyAction.stop(changing || !!a.locked, a.locked ? w(a.maker ? "makerLocked" : "unlockFirst") : "");
    copyAction.el.title = w("makeCopyOf", a.name);
    if (choicesAction) choicesAction.el.title = w("choicesOf", a.name);
    if (storageAction) storageAction.el.title = w("storageOf", a.name);
    if (shareAction) shareAction.el.title = w("shareOf", a.name);
    lockText.textContent = a.maker ? blocked() : w("lockedHere");
    unlockButton.hidden = !!a.maker;
    unlockButton.disabled = changing;
    const unlocked = !blocked() && lockBar.contains(document.activeElement);
    lockBar.hidden = !blocked();
    if (unlocked) tabButtons.get(tab)?.focus();
    frame.title = w("previewOf", a.name);
    bar.setAttribute("aria-label", w("previewOf", a.name));
  }

  function failed(prefix: string, err: unknown): void {
    headError.textContent = prefix + errorMessage(err);
    headError.hidden = false;
  }

  function setLock(on: boolean): void {
    if (changing) return;
    headError.hidden = true;
    changing = true;
    lockAction.stop(true);
    api(`/shell/apps/${encodeURIComponent(id)}/lock`, { method: "PUT", installation, body: { locked: on }, told })
      .then(() => o.appsChanged())
      .catch((err: unknown) => failed(w("lockError"), err))
      .finally(() => {
        changing = false;
        renderHead();
      });
  }

  function copy(): void {
    if (changing) return;
    changing = true;
    copyAction.stop(true);
    api(`/shell/apps/${encodeURIComponent(id)}/copy`, { method: "POST", installation, body: { name: w("copyName", app().name) }, told })
      .then(async (got) => {
        await o.appsChanged();
        const newId = isRecord(got) ? text(got.id) : "";
        if (newId) o.openCopy(newId);
      })
      .catch((err: unknown) => failed(w("copyError"), err))
      .finally(() => {
        changing = false;
        renderHead();
      });
  }

  // An agent runtime may be turned on or off in the settings while this is kept.
  let started = false;
  function syncAgent(): void {
    const on = o.agent && o.ask();
    talkOff.hidden = on;
    conv.root.hidden = !on;
    if (!on || started) return;
    started = true;
    conversation?.start();
  }

  side.append(head, lockBar, tablist, ...panels.values());
  const el = h("section", { class: "app-editor", "aria-labelledby": title.id }, view, side);
  tellSize(el, "w350", "w430", "w640", "w720", "w860", "h560");
  renderHead();
  showTab(tab);
  syncPreview();
  reload();
  syncAgent();

  let shownLocked = locked();
  return {
    el,
    dispose() {
      conversation?.dispose();
      el.remove();
    },
    shown() {
      renderHead();
      syncPreview();
      syncAgent();
      if (started && o.ask()) conversation?.shown();
      if (shownLocked !== locked()) {
        shownLocked = locked();
        conversation?.refresh();
        if (tab === "files") files?.();
        if (tab === "history") renderVersions(panels.get("history") ?? h("div"));
      }
      refreshTimes(side);
    },
    changed() {
      selected = "";
      reload();
      if (tab === "changes") void loadChanges();
      else if (tab === "files") files?.();
      else void loadVersions();
    },
    draft: (text) => conversation?.draft(text),
  };
}
