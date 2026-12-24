// Adding apps from elsewhere (catalogue.go): the apps a catalogue offers (the shell's own, if it has one, or any site's), any
// address that leads to one or to a package, a file or folder picked or dropped (pack.ts), and what came after an installed app
// where it came from. Whatever brought it, the app is shown with where it came from and what it may reach, and
// installed only when the person says so. And an app shared: its package, as a file to send.

import { site, w } from "./words.js";
import { api, apiResponse, errorMessage, errorStatus, isRecord, listIn, objectOf, shellReason, text } from "./api.js";
import { download, h, hostOf, initial } from "./dom.js";
import { dropped, type Given, packageOf, picked } from "./pack.js";
import { promptBox } from "./prompt.js";

interface Listing {
  id: string;
  name: string;
  version?: string;
  description?: string;
  /** Its icon, as a data: address the shell fetched. */
  icon?: string;
  installed?: boolean;
  have?: string;
  here?: boolean;
  update?: boolean;
}

interface Catalogue {
  name?: string;
  from: string;
  apps: Listing[];
}

interface Offer {
  id: string;
  app: { id: string; name: string; version?: string; description?: string; editable?: boolean };
  icon?: string;
  site?: string;
  reaches: string[];
  /** What must change before a project that was no app works as one (plain.go). */
  needs?: string[];
  installed?: { name: string; version?: string; locked?: boolean; same?: boolean; update?: boolean };
}

interface Update {
  id: string;
  name: string;
  have?: string;
  version: string;
  from: string;
  app?: string;
}

interface AddOptions {
  /** The apps changed: one was installed. */
  appsChanged: () => Promise<void>;
  /** Opens the app id, once installed. */
  open: (id: string) => void;
}

/** Where the dialog starts: an address given (a link of the program's own scheme), an offer made, or what was dropped on the home. */
export interface AddStart {
  add?: string;
  offer?: string;
  given?: Given;
}

let dismiss: (() => void) | undefined;

/** What a web app needs and can use, where an AI chat elsewhere can read it, which it can't on this computer. */
const reference = `https://${site}/llms.txt`;

const NEEDS: Readonly<Record<string, Parameters<typeof w>[0]>> = { build: "needBuild", outside: "needOutside", root: "needRoot" };

/** What stops a project from working as it is, and the words that have an AI chat mend it. */
function needsOf(of: Offer): HTMLElement | null {
  const words = (of.needs ?? []).map((need) => NEEDS[need]).filter((word) => word !== undefined);
  if (!words.length) return null;
  return h("section", { class: "add-section add-needs" },
    h("h3", { text: w("needTitle") }),
    h("ul", { class: "add-reaches" }, words.map((word) => h("li", { text: w(word) }))),
    site ? [h("p", { class: "muted small", text: w("needChat") }), ...promptBox(reference)] : null);
}

function release(of: Offer): void {
  void api("/shell/offers/" + encodeURIComponent(of.id), { method: "DELETE" }).catch(() => undefined);
}

/** A letter on a colour, for an app whose icon is elsewhere: the catalogue's icons aren't fetched from its site. */
function letterArt(name: string): HTMLElement {
  return h("span", { class: "add-art", "aria-hidden": "true", text: initial(name) });
}

/** Show the same service list before installing a package or importing a backup. */
export function declaredServices(reaches: readonly string[]): HTMLElement {
  return h("section", { class: "add-section" },
    h("h3", { text: w("addReaches") }),
    reaches.length
      ? h("ul", { class: "add-reaches" }, reaches.map((r) => h("li", { text: r })))
      : null,
    h("p", { class: "muted small", text: w(reaches.length ? "addOwn" : "addReachesNone") + " " + w("addAsks") }));
}

/** Opens Add a web app. */
export function openAdd(o: AddOptions, start: AddStart = {}): void {
  dismiss?.();
  const d = h("dialog", { class: "make-dialog storage-dialog add-dialog", "aria-labelledby": "add-title" });
  const title = h("h2", { id: "add-title", text: w("addTitle"), tabindex: -1, autofocus: true });
  const body = h("div", { class: "storage-body" });
  const error = h("p", { class: "error-line", role: "alert", hidden: true });
  const close = h("button", { type: "button", class: "button", text: w("close"), onclick: () => d.close() });
  d.append(h("div", { class: "storage-frame" }, title, error, body, h("div", { class: "dialog-actions" }, close)));
  let shown: Offer | null = null;
  let given = ""; // the address last looked at, to correct where it led to nothing
  let sequence = 0;
  let installing = false;
  const discard = (): void => {
    sequence++;
    if (shown) release(shown);
    shown = null;
  };
  const finish = (): void => {
    if (dismiss !== finish) return;
    dismiss = undefined;
    discard();
    if (d.open) d.close();
    d.remove();
  };
  dismiss = finish;
  d.addEventListener("close", finish);
  // What is dropped on it is offered as what is picked.
  d.addEventListener("dragover", (e) => e.preventDefault());
  d.addEventListener("drop", (e) => {
    e.preventDefault();
    const given = dropped(e.dataTransfer);
    if (given && !installing) void fromFile(given);
  });
  document.body.append(d);
  d.showModal();

  const say = (msg: string, reason = ""): void => {
    error.textContent = msg;
    error.title = reason; // for those who look
    error.hidden = !msg;
  };

  /** Asks the shell for an offer, and shows it, or the catalogue it led to. */
  async function offerFrom(ask: () => Promise<unknown>, repeatable = true, message = ""): Promise<void> {
    if (!d.open) return;
    discard();
    const request = sequence;
    say(message);
    close.hidden = false;
    body.replaceChildren(h("p", { class: "note", role: "status", text: w("looking") }));
    title.focus();
    try {
      const got = await ask();
      const c = isRecord(got) ? objectOf<Catalogue>(got.catalogue) : null;
      const of = isRecord(got) ? objectOf<Offer>(got.offer) : null;
      if (!d.open || request !== sequence) {
        if (of) release(of);
        return;
      }
      if (of) showOffer(of, repeatable ? ask : null);
      else if (c) void showStart(c);
      else void showStart();
    } catch (err) {
      if (!d.open || request !== sequence) return;
      void showStart();
      say(w("addError") + errorMessage(err), shellReason(err));
    }
  }

  // What is wrong with a package itself is for its maker, as the shell says it.
  const fromFile = (from: Given): Promise<void> => offerFrom(async () =>
    api("/shell/offers?name=" + encodeURIComponent(from.name), { method: "POST", body: await packageOf(from), told: { 422: w("addNoPage") } }));
  const fromAddress = (from: string, id = ""): Promise<void> => {
    if (!id) given = from;
    return offerFrom(() => api("/shell/offers", { method: "POST", body: id ? { from, id } : { from }, told: { 502: w("addBadAddress") } }));
  };

  /** A catalogue's apps, each to add, or update where it came from here. */
  function listOf(c: Catalogue): HTMLElement {
    if (!c.apps.length) return h("p", { class: "muted small", text: w("addNone") });
    return h("ul", { class: "add-list" }, c.apps.map((l) => {
      const updates = l.here && l.update;
      const done = l.here && !updates;
      const action = w(done ? "addAdded" : updates ? "addUpdate" : "addIt");
      return h("li", { class: "add-row" },
        l.icon?.startsWith("data:image/") ? h("img", { class: "add-icon", src: l.icon, alt: "", width: 56, height: 56 }) : letterArt(l.name),
        h("span", { class: "add-names" },
          h("b", { text: l.name }),
          l.description ? h("span", { class: "muted small", text: l.description }) : null,
          l.version ? h("span", { class: "muted small", text: updates && l.have ? `${l.have} → ${l.version}` : l.version }) : null),
        h("button", { type: "button", class: "button" + (done ? "" : " primary"), disabled: done,
          text: action, "aria-label": action + " " + l.name, onclick: () => void fromAddress(c.from, l.id) }));
    }));
  }

  /** The start: updates, a catalogue (the shell's own, if it has one, or the one an address led to), an address, and a file. */
  async function showStart(c?: Catalogue): Promise<void> {
    discard();
    close.hidden = false;
    body.replaceChildren();
    const updates = h("section", { class: "add-section", hidden: true });
    const listed = h("section", { class: "add-section" }, h("p", { class: "note", text: w("looking") }));
    const address = h("input", { type: "text", id: "add-address", value: given, autocomplete: "off", spellcheck: "false", placeholder: w("addAddressHint") });
    const look = h("form", { class: "add-address" },
      h("label", { for: "add-address", class: "add-label", text: w("addAddress") }),
      h("span", { class: "add-address-row" }, address, h("button", { type: "submit", class: "button", text: w("addLook") })));
    look.addEventListener("submit", (e) => {
      e.preventDefault();
      if (address.value.trim()) void fromAddress(address.value.trim());
    });
    const picker = (id: string, label: string, more: Record<string, string | boolean>) => {
      const input = h("input", { type: "file", hidden: true, id, "aria-label": label, ...more });
      input.addEventListener("change", () => {
        const from = picked(input.files);
        if (from) void fromFile(from);
      });
      return [h("button", { type: "button", class: "button", text: label, onclick: () => input.click() }), input];
    };
    const file = h("section", { class: "add-section add-file" },
      h("span", { class: "add-label", text: w("addFile") }),
      h("span", { class: "add-address-row" },
        picker("add-file", w("addChoose"), { accept: ".webapp,.zip,.html,.htm" }),
        "webkitdirectory" in HTMLInputElement.prototype ? picker("add-folder", w("addFolder"), { webkitdirectory: true }) : null,
        h("span", { class: "muted small", text: w("addDrop") })));
    body.append(updates, listed, look, file);
    if (site) body.append(h("details", { class: "exact add-chat" }, h("summary", { text: w("addChat") }), h("p", { text: w("addChatHow") }), ...promptBox(reference)));
    title.focus();

    void api("/shell/updates").then((got) => {
      const list = listIn<Update>(got, "updates");
      if (!list.length) return;
      updates.hidden = false;
      updates.append(h("h3", { text: w("addUpdates") }), h("ul", { class: "add-list" }, list.map((u) =>
        h("li", { class: "add-row" }, letterArt(u.name),
          h("span", { class: "add-names" }, h("b", { text: u.name }), h("span", { class: "muted small", text: `${u.have ?? ""} → ${u.version}` })),
          h("button", { type: "button", class: "button primary", text: w("addUpdate"), "aria-label": w("addUpdate") + " " + u.name,
            onclick: () => void fromAddress(u.from, u.app ?? "") })))));
    }).catch(() => undefined);

    let cat = c;
    if (!cat) {
      try {
        cat = objectOf<Catalogue>(await api("/shell/catalogue", { told: { 502: w("addCatalogueAway") } })) ?? undefined;
      } catch (err) {
        listed.replaceChildren();
        listed.append(h("h3", { text: w("addCatalogue") }), h("p", { class: "muted small", text: w("addCatalogueOff") + errorMessage(err) }));
        return;
      }
    }
    if (!cat) {
      listed.remove();
      return;
    }
    listed.replaceChildren();
    listed.append(h("h3", { text: c ? w("addFrom", hostOf(cat.from)) : w("addCatalogue") }), listOf(cat));
    if (c) listed.append(h("button", { type: "button", class: "button add-back", text: w("back"), onclick: () => void showStart() }));
  }

  /** An app to install: what it is, where from, what it may reach, and what it replaces. */
  function showOffer(of: Offer, refresh: (() => Promise<unknown>) | null): void {
    shown = of;
    close.hidden = true;
    const a = of.app;
    const heading = h("h3", { class: "add-label", tabindex: -1, text: (a.version ? `${a.name} ${a.version}` : a.name) + " (" + a.id + ")" });
    const art = of.icon ? h("img", { class: "add-icon", src: of.icon, alt: "", width: 56, height: 56 }) : letterArt(a.name);
    const has = of.installed;
    let keep = Boolean(has && !has.same);
    const choice = has && !has.same
      ? h("fieldset", { class: "storage-places" },
          h("legend", { text: w("addHave", has.version ? `${has.name} ${has.version}` : has.name) }),
          has.locked ? null : h("label", { class: "storage-place" },
            h("input", { type: "radio", name: "add-keep", onchange: () => (keep = false) }), h("span", { text: w("addReplace") })),
          h("label", { class: "storage-place" },
            h("input", { type: "radio", name: "add-keep", checked: true, onchange: () => (keep = true) }), h("span", { text: w("addKeepBoth") })))
      : null;
    const blocked = Boolean(has?.same && has.locked);
    const again = Boolean(has?.same && has.version === a.version);
    const install = h("button", { type: "button", class: "button primary", disabled: blocked,
      text: w(blocked ? "locked" : has?.update ? "addUpdate" : again ? "addReinstall" : "install") });
    const cancel = h("button", { type: "button", class: "button", text: w("cancel"), onclick: () => {
      if (!installing && shown === of) void showStart();
    } });
    install.addEventListener("click", () => {
      if (!d.open || shown !== of || installing || blocked) return;
      const confirmReplace = Boolean(has && !has.same && !keep);
      if (confirmReplace && !confirm(w("addReplaceConfirm", has?.name ?? a.id))) return;
      // POST consumes the offer even on a conflict. Never resubmit that ID.
      shown = null;
      installing = true;
      cancel.disabled = install.disabled = true;
      void (async () => {
        try {
          const got = await api("/shell/offers/" + encodeURIComponent(of.id), { method: "POST", body: { keep, confirmReplace }, told: { 423: w("makeBusy") } });
          const id = isRecord(got) ? text(got.id) : "";
          await o.appsChanged();
          if (!d.open) return;
          finish();
          if (id) o.open(id);
        } catch (err) {
          const status = errorStatus(err), wrong = w("addError") + errorMessage(err);
          if (!status) release(of);
          if (!d.open) return;
          if (refresh && [404, 409, 423].includes(status)) {
            void offerFrom(refresh, true, status === 423 ? wrong : w("addReviewAgain"));
          } else {
            void showStart();
            say(wrong + " " + w("addReviewAgain"));
          }
        } finally {
          installing = false;
        }
      })();
    });
    body.replaceChildren(h("div", { class: "storage-body" },
      h("div", { class: "add-offer" }, art,
        h("div", { class: "add-names" }, heading,
          a.description ? h("span", { class: "muted small", text: a.description }) : null,
          h("span", { class: "muted small", text: of.site ? w("addFrom", of.site) : w("addFile") }))),
      needsOf(of),
      declaredServices(of.reaches),
      a.editable === false ? h("p", { class: "note", text: w("addFixed") }) : null,
      has?.same ? h("p", { class: "note",
        text: w(blocked ? "addLockedNote" : has.update ? "addSame" : again ? "addAgain" : "addOtherVersion",
          has.version ? `${has.name} ${has.version}` : has.name) }) : null,
      choice,
      h("div", { class: "dialog-actions" }, cancel, install),
    ));
    heading.focus();
  }

  if (start.offer) void offerFrom(() => api("/shell/offers/" + encodeURIComponent(start.offer ?? "")), false);
  else if (start.add) void fromAddress(start.add);
  else if (start.given) void fromFile(start.given);
  else void showStart();
}

/** Saves the app id as its package, a file to send: whoever has ytre adds it from Add a web app. */
export async function sharePackage(id: string): Promise<void> {
  const res = await apiResponse("/shell/apps/" + encodeURIComponent(id) + "/package");
  const name = /filename="?([^";]+)"?/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? id + ".webapp";
  // The computer may go while it is sent.
  download(await res.blob().catch(() => { throw new Error(w("noContact")); }), name);
}
