// Connectors in Settings (connectors.go): the person's own and each app's, each with the apps that may use it on their
// behalf; what each app uses and reaches; adding one by its address; and what the person's agent runtimes reach, added
// with a click where ytre can call it. Keys go to the shell and are never shown back. The person's sources are the
// simplest of their connectors, an address with no key (sources.ts), and have a list of their own.

import { w } from "./words.js";
import { api, errorMessage, installationsOf, isRecord, listIn, soon, text } from "./api.js";
import { h, grantButtons, hostOf, reconcile, type AppIdentity } from "./dom.js";
import { openChoices } from "./choices.js";
import { addSource, sourceFields } from "./sources.js";

const YOURS = "_you";

interface Tool {
  name: string;
}

interface Connector {
  app: string;
  id: string;
  revision: number;
  kind: string;
  title?: string;
  url?: string;
  base_url?: string;
  source?: string;
  headers: string[];
  enabled: boolean;
  discovering?: boolean;
  discoveryFailed?: boolean;
  tools: Tool[];
  grant?: string;
  signedIn: boolean;
  signingIn?: boolean;
  signInError?: string;
  from?: string;
  apps?: string[];
}

interface AppUse extends AppIdentity {
  own: string[];
  uses: string[];
  reaches: string[];
  services: string[];
  operations: number; // what the app offers itself
}

interface Found {
  from: string;
  name: string;
  where?: string;
  url?: string;
  usable: boolean;
  why?: string;
  added: boolean;
}

const FROM: Record<string, Parameters<typeof w>[0]> = {
  "": "connFromHere",
  assistant: "connFromAssistant",
  "claude-code": "connFromClaude",
  codex: "connFromCodex",
};

const WHY: Record<string, Parameters<typeof w>[0]> = { command: "connWhyCommand", sse: "connWhySse", address: "connWhyAddress" };

const nameOf = (c: Connector): string => c.title || c.id;
const path = (c: Connector, action: string): string =>
  "/shell/connectors/" + encodeURIComponent(c.app) + "/" + encodeURIComponent(c.id) + "/" + action;

export interface ConnectorSummary {
  on: string[];
  sources: string[];
  reach: string[];
}

/** The connectors and the sources that are on, and the apps whose pages reach websites without asking, by name. */
export async function connectorSummary(): Promise<ConnectorSummary> {
  const got = await api("/shell/connectors");
  const on = listIn<Connector>(got, "connectors").filter((c) => c.enabled);
  return {
    on: on.filter((c) => !c.source).map(nameOf),
    sources: on.filter((c) => c.source).map(nameOf),
    reach: listIn<AppUse>(got, "apps").filter((a) => a.reaches.length).map((a) => a.name),
  };
}

const pages = new WeakMap<HTMLElement, () => Promise<void>>();

/**
 * Shows the connectors in root as they are now. While the page is open it is read again when the person comes back to
 * it, and every three seconds while a connector's tools are searched for or it is being signed in to.
 */
export function showConnectors(root: HTMLElement): Promise<void> {
  const open = pages.get(root) ?? connectorsPage(root);
  pages.set(root, open);
  return open();
}

/** Makes the page in root. What it returns opens it, with nothing typed. */
function connectorsPage(root: HTMLElement): () => Promise<void> {
  const body = h("div", { class: "conn-body" });
  const error = h("p", { class: "error-line", role: "alert", hidden: true });
  const signIns = new Map<string, string>(); // the service's page for a sign-in begun here, by row
  let conns: Connector[] = [];
  let apps: AppUse[] = [];
  let shown = ""; // the answer the rows were drawn from
  let request = 0;
  let timer = 0;
  let busy = false;
  const away = (): boolean => document.hidden || root.closest("[hidden]") !== null;
  const appName = (id: string): string => apps.find((a) => a.id === id)?.name ?? id;

  /** Reads the connectors, and shows them if something is new. Unasked, it leaves the rows alone while a field in one is open. */
  const read = async (asked = true): Promise<void> => {
    const mine = ++request;
    clearTimeout(timer);
    try {
      const got = await api("/shell/connectors", { signal: soon() }).catch((err: unknown) => { if (mine === request) throw err; });
      if (mine !== request || !asked && body.querySelector(".conn-row .conn-key:not([hidden])")) return;
      const now = JSON.stringify(got);
      if (now === shown) return;
      shown = now;
      conns = listIn<Connector>(got, "connectors");
      apps = listIn<AppUse>(got, "apps");
      draw();
    } finally {
      if (mine === request && conns.some((c) => c.discovering || c.signingIn)) timer = setTimeout(again, 3000);
    }
  };
  /** A search or a sign-in ends by itself, and the person may have been elsewhere. What is shown stays if this fails. */
  const again = (): void => {
    if (!busy && !away()) void read(false).catch(() => undefined);
  };
  window.addEventListener("focus", again);
  document.addEventListener("visibilitychange", again);

  /** One change at a time. Then every row shows confirmed state, and what was typed stays only if it was refused. */
  const change = (run: () => Promise<unknown>): void => {
    if (busy) return;
    const active = document.activeElement instanceof HTMLElement && body.contains(document.activeElement) ? document.activeElement : null;
    busy = root.inert = true;
    error.hidden = true;
    let failed: unknown;
    const fail = (err: unknown): void => { failed ??= err; };
    void run().then(() => { shown = ""; }, fail).then(() => read()).catch(fail).then(() => {
      busy = root.inert = false;
      if (failed) error.textContent = w("connError") + errorMessage(failed);
      error.hidden = !failed;
      void look();
      if (!active || (document.activeElement !== document.body && document.activeElement !== active)) return;
      const first = active.closest(".source-new") ? "#source-address" : active.closest(".conn-add") ? "#conn-name"
        : active.closest(".conn-found") ? "#conn-agents" : "h3";
      const target = error.hidden ? inPlaceOf(active) ?? body.querySelector<HTMLElement>(first) : error;
      if (target?.matches("h3, p")) target.tabIndex = -1;
      target?.focus();
    });
  };

  /** What a control's row has in its place once it is drawn anew: the control of the same name, or its switch. */
  function inPlaceOf(control: HTMLElement): HTMLElement | null | undefined {
    const place = control.closest<HTMLElement>(".conn-row")?.dataset.row;
    const now = place && [...body.querySelectorAll<HTMLElement>(".conn-row")].find((el) => el.dataset.row === place);
    const name = (el: Element): string | null => el.getAttribute("aria-label") ?? el.textContent;
    return now ? [...now.querySelectorAll<HTMLElement>("button, a")].find((el) => !el.hidden && name(el) === name(control))
      ?? now.querySelector<HTMLElement>("input[role=switch]") : null;
  }

  function grants(c: Connector): HTMLElement {
    const others = apps.filter((a) => a.id !== c.app);
    if (!others.length) return h("span", { class: "muted small", text: w("connNoOtherApps") });
    const expected = c.apps ?? [];
    return grantButtons(others, expected, (next) => {
      const installations = installationsOf(others, next);
      change(() => post(c, "apps", { apps: next, expected, installations }));
    });
  }

  function post(c: Connector, action: string, fields = {}): Promise<unknown> {
    return api(path(c, action), { method: "POST", body: { ...fields, revision: c.revision } });
  }

  /** A source's name, to change. */
  function renaming(c: Connector): HTMLElement[] {
    const field = h("input", { type: "text", class: "conn-key", maxlength: 60, autocomplete: "off", value: nameOf(c),
      "aria-label": w("connName") + " · " + nameOf(c), hidden: true });
    const save = (): void => {
      if (field.value.trim()) change(() => post(c, "rename", { title: field.value }));
    };
    field.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.isComposing) save();
    });
    const keep = h("button", { type: "button", class: "button", text: w("save"), hidden: true, onclick: save });
    const open = h("button", { type: "button", class: "button", text: w("sourceRename"), "aria-label": w("sourceRename") + " · " + nameOf(c), onclick: () => {
      open.hidden = true;
      field.hidden = keep.hidden = false;
      field.focus();
      field.select();
    } });
    return [open, field, keep];
  }

  /** One connector: what it is, where it came from, on or off, its key or sign-in, and the apps that may use it. */
  function row(c: Connector): HTMLElement {
    const place = JSON.stringify([c.app, c.id]);
    const mine = c.app === YOURS;
    const source = mine ? w(FROM[c.from ?? ""] ?? "connFromHere") : w("connOwnBy", appName(c.app));
    let state = w("connOff");
    if (c.enabled) state = c.discovering ? w("connFinding") : c.tools.length === 1 ? w("connToolOne") : w("connTools", String(c.tools.length));
    const on = h("input", { type: "checkbox", role: "switch", checked: c.enabled, "aria-label": nameOf(c) });
    on.addEventListener("change", () => {
      const action = on.checked ? "enable" : "disable";
      on.checked = c.enabled;
      change(() => post(c, action));
    });
    // No app may use a source before there is one to choose.
    const use = c.source && !apps.length ? null : h("div", { class: "conn-use", role: "group", "aria-label": nameOf(c) + " · " + w("connMayUse") },
      h("span", { class: "muted small", text: w("connMayUse") }), grants(c));
    const actions = h("div", { class: "conn-actions" });
    if (c.enabled && c.discoveryFailed && !c.discovering) {
      actions.append(h("button", { type: "button", class: "button", text: w("retry"),
        onclick: () => change(() => post(c, "rediscover")) }));
    }
    if (c.signInError && !c.signedIn && !c.signingIn) actions.append(h("span", { class: "small", text: w("connSignInEnded") }));
    if (c.grant === "code" && !c.signedIn) {
      // A delayed popup can be blocked. Keep the same sign-in available without starting a second one.
      const begun = c.signingIn && signIns.get(place);
      actions.append(begun ? h("a", { class: "button", href: begun, target: "_blank", rel: "noopener noreferrer", text: w("connSignIn") })
        : h("button", { type: "button", class: "button", text: w("connSignIn"), onclick: () => change(async () => {
          const got = await post(c, "signin");
          const url = isRecord(got) ? text(got.url) : "";
          if (!/^https?:\/\//i.test(url)) throw new Error(w("connWhyAddress"));
          signIns.set(place, url);
          if (!away()) window.open(url, "_blank", "noopener,noreferrer");
        }) }));
    }
    if (c.source) actions.append(...renaming(c));
    if (mine && !c.grant && !c.source) {
      const key = h("input", { type: "password", class: "conn-key", autocomplete: "off", placeholder: w("connKey"),
        "aria-label": w("connKey") + " · " + nameOf(c), hidden: true });
      const save = h("button", { type: "button", class: "button", text: w("connSaveKey"), hidden: true,
        onclick: () => change(() => post(c, "key", { key: key.value })) });
      const open = h("button", { type: "button", class: "button", text: w("connSetKey"), onclick: () => {
        open.hidden = true;
        key.hidden = false;
        save.hidden = false;
        key.focus();
      } });
      actions.append(open, key, save);
    }
    if (mine) {
      actions.append(h("button", { type: "button", class: "button", text: w("connRemove"), "aria-label": w("connRemove") + " " + nameOf(c), onclick: () => {
        if (confirm(w(c.source ? "sourceRemoveAsk" : "connRemoveAsk", nameOf(c)))) change(() => post(c, "remove"));
      } }));
    }
    return h("li", { class: "conn-row", dataset: { row: place } },
      h("label", { class: "switch-row" }, on,
        h("span", {},
          h("strong", { text: nameOf(c) }),
          c.source ? h("span", { class: "muted small conn-at", dir: "ltr", text: c.source })
            : h("span", { class: "muted small", text: [hostOf(c.url || c.base_url), source, state].filter(Boolean).join(" · ") }))),
      use,
      actions.childElementCount ? actions : null);
  }

  const fields = sourceFields("source");
  const addOpen = h("form", { class: "conn-add source-new" },
    h("label", { for: fields.address.id, text: w("sourceAddress") }), fields.address,
    h("label", { for: fields.name.id, text: w("sourceName") }), fields.name,
    h("span", {}, h("button", { type: "submit", class: "button primary", text: w("sourceAdd") })));
  addOpen.addEventListener("submit", (e) => {
    e.preventDefault();
    if (fields.address.value.trim()) change(() => addSource(fields.name.value, fields.address.value).then(() => addOpen.reset()));
  });

  // Adding one by its address, with its key.
  const name = h("input", { type: "text", id: "conn-name", autocomplete: "off" });
  const address = h("input", { type: "url", id: "conn-address", autocomplete: "off", spellcheck: "false", placeholder: "https://…" });
  const key = h("input", { type: "password", id: "conn-key", autocomplete: "off" });
  const add = h("form", { class: "conn-add" },
    h("label", { for: "conn-name", text: w("connName") }), name,
    h("label", { for: "conn-address", text: w("connAddress") }), address,
    h("label", { for: "conn-key", text: w("connKey") }), key,
    h("span", {}, h("button", { type: "submit", class: "button primary", text: w("connAddIt") })));
  add.addEventListener("submit", (e) => {
    e.preventDefault();
    if (!address.value.trim()) return;
    change(() => api("/shell/connectors", { method: "POST", body: { title: name.value, url: address.value, key: key.value } }).then(() => add.reset()));
  });

  const agents = h("ul", { class: "conn-list" }, h("li", { class: "muted small", text: w("connAgentsLooking") }));
  let looking = 0;
  /** What the person's agent runtimes reach, and which of it is added. */
  async function look(): Promise<void> {
    const mine = ++looking;
    const found = await api("/shell/connectors/found").then((got) => listIn<Found>(got, "found").map(foundRow),
      (err: unknown) => [h("li", { class: "error-line", text: w("connError") + errorMessage(err) })]);
    if (mine === looking) agents.replaceChildren(...found.length ? found : [h("li", { class: "muted small", text: w("connAgentsNone") })]);
  }

  function foundRow(f: Found): HTMLElement {
    const where = f.where ? w("connInFolder", f.where.split(/[\\/]/).pop() ?? f.where) : "";
    return h("li", { class: "conn-row conn-found" },
      h("span", {},
        h("strong", { text: f.name }),
        h("span", { class: "muted small", text: [w(FROM[f.from] ?? "connFromHere"), where, hostOf(f.url)].filter(Boolean).join(" · ") }),
        f.usable ? null : h("span", { class: "muted small", text: w(WHY[f.why ?? ""] ?? "connWhyCommand") })),
      f.usable
        ? h("button", { type: "button", class: "button" + (f.added ? "" : " primary"), disabled: f.added, text: w(f.added ? "addAdded" : "connAddIt"),
            "aria-label": w(f.added ? "addAdded" : "connAddIt") + " " + f.name,
            onclick: () => change(() => api("/shell/connectors", { method: "POST", body: { from: f.from, name: f.name, where: f.where ?? "" } })) })
        : null);
  }

  /** Each app that uses a connector, brings a service, has actions of its own or reaches a website. The others aren't listed. */
  function appRows(): HTMLElement[] {
    const titleOf = (key: string): string => {
      const [owner, ...rest] = key.split(".");
      const c = conns.find((x) => x.app === owner && x.id === rest.join("."));
      return c ? nameOf(c) : key;
    };
    return apps.flatMap((a) => {
      const uses = [...a.own.map((id) => titleOf(a.id + "." + id)), ...a.uses.map(titleOf)];
      const line = (label: string, items: string[]): HTMLElement | null =>
        items.length ? h("span", { class: "muted small", text: label + ": " + [...new Set(items)].join(", ") }) : null;
      const lines = [line(w("connUses"), uses), line(w("connBrings"), a.services), line(w("connPageReaches"), a.reaches)]
        .filter((x) => x !== null);
      const choices = uses.length || a.services.length || a.operations
        ? h("div", { class: "conn-actions" }, h("button", { type: "button", class: "button", text: w("choices"), "aria-label": w("choicesOf", a.name),
          onclick: () => openChoices(a.id, a.name, a.installation) })) : null;
      return lines.length || choices ? [h("li", { class: "conn-row conn-app" }, h("strong", { text: a.name }), h("span", { class: "conn-lines" }, lines), choices)] : [];
    });
  }

  const note = (text: string): HTMLElement => h("p", { class: "muted small", text });
  const list = (): HTMLElement => h("ul", { class: "conn-list" });
  const sources = list(), yours = list(), theirs = list(), byApp = list();
  const noSources = note(w("sourcesNone")), noYours = note(w("connYoursNone"));
  const theirsTitle = h("h3", { text: w("connAppsOwn") }), byAppTitle = h("h3", { text: w("connByApp") });
  const intro = [h("p", { class: "muted", text: w("connIntro") }), error, h("h3", { text: w("sources") }), note(w("sourceHelp") + " " + w("sourceAsks"))];
  const between = [addOpen, h("h3", { text: w("connYours") })];
  const adding = [h("h3", { text: w("connAdd") }), add, note(w("connWebApi")),
    h("h3", { id: "conn-agents", text: w("connAgents") }), agents, note(w("connClaudeAi"))];

  /** Draws the rows anew. The rest stays as it is, and so does the keyboard's place. */
  function draw(): void {
    const active = document.activeElement;
    sources.replaceChildren(...conns.filter((c) => c.source).map(row));
    yours.replaceChildren(...conns.filter((c) => c.app === YOURS && !c.source).map(row));
    theirs.replaceChildren(...conns.filter((c) => c.app !== YOURS).map(row));
    byApp.replaceChildren(...appRows());
    const some = (rows: HTMLElement): boolean => rows.childElementCount > 0;
    reconcile(body, [...intro, some(sources) ? sources : noSources, ...between, some(yours) ? yours : noYours,
      ...some(theirs) ? [theirsTitle, theirs] : [], ...adding, ...some(byApp) ? [byAppTitle, byApp] : []]);
    if (body.parentNode !== root) root.replaceChildren(body);
    if (active instanceof HTMLElement && !active.isConnected) inPlaceOf(active)?.focus({ preventScroll: true });
  }

  return async () => {
    for (const form of [addOpen, add]) form.reset();
    error.hidden = true;
    shown = "";
    void look();
    await read().catch((err: unknown) => {
      root.replaceChildren(h("p", { class: "error-line", role: "alert", text: w("connError") + errorMessage(err) }));
    });
  };
}
