// Creator belongs to the owner's window. It is never installed, assigned
// an app token or loaded in a frame. Its preview is the app's own frame.
import { h, holdPlace, icon, tellSize } from "./dom.js";
import { tileFor, type App } from "./home.js";
import { icons } from "./icons.js";
import { w } from "./words.js";

export function creatorMark(): HTMLElement {
  return h("span", { class: "creator-mark", "aria-hidden": "true" }, icon(icons.creator));
}

/** Shown in place of a start page nobody has changed, as the shell says. Never inspect an app's frame. */
export function starterPreview(app: App, open?: () => void, ask = true): HTMLElement {
  return h("div", { class: "preview-empty" }, tileFor(app), h("strong", { text: app.name || app.id }),
    h("span", { text: w(open ? "draftHint" : app.locked ? "previewLocked" : ask ? "previewSoon" : "previewFiles") }),
    open && h("button", { class: "button primary", type: "button", onclick: open, text: w("openCreator") }));
}

export function closePaneButton(close: () => void): HTMLButtonElement {
  return h("button", { class: "icon-button close-pane", type: "button", title: w("close"), "aria-label": w("close"), onclick: close }, icon(icons.cross));
}

export function creatorStart(close: () => void, create: () => void, edit: (id: string) => void) {
  const search = h("input", { type: "search", placeholder: w("findApp"), "aria-label": w("findApp"), autocomplete: "off" });
  const list = h("div", { class: "creator-list" });
  const empty = h("p", { class: "muted", text: w("noMatches"), hidden: true });
  const projects = h("section", { class: "creator-projects" },
    h("h2", { text: w("openProject") }), search, list, empty);
  tellSize(projects, "w240");
  const el = h("section", { class: "creator-start", "aria-label": w("creator") },
    closePaneButton(close),
    h("div", { class: "creator-content" },
      creatorMark(), h("h1", { text: w("creator") }),
      h("button", { class: "button primary creator-new", type: "button", onclick: create }, icon(icons.newChat), w("make")),
      projects));
  const filter = () => {
    const match = search.value.trim().toLowerCase();
    for (const row of list.querySelectorAll("button")) row.hidden = !row.textContent.toLowerCase().includes(match);
    empty.hidden = !!list.querySelector("button:not([hidden])");
  };
  search.oninput = filter;

  function refresh(apps: readonly App[]): void {
    const giveBack = holdPlace(list);
    projects.hidden = !apps.length;
    search.hidden = apps.length <= 6;
    if (search.hidden) search.value = "";
    list.replaceChildren(...apps.map((app) =>
      h("button", { type: "button", class: "creator-edit", dataset: { edit: app.id }, onclick: () => edit(app.id) },
        tileFor(app), h("span", { text: app.name || app.id }),
        app.locked && h("small", { class: "muted" }, icon(icons.lock), w("locked")),
        icon(icons.send))));
    filter();
    giveBack();
  }
  return { el, refresh };
}
