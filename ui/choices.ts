// What an app's AI work asks about (choices.go): for each service it uses, and for its own actions, what waits on its
// way out and what waits on its way in, for all of it or one tool at a time. The app's maker suggests, and the person
// decides: the app has no way to see or change it. Settings has all apps on one page, Approvals.

import { w } from "./words.js";
import { api, errorMessage, isRecord, listIn } from "./api.js";
import { asked } from "./changes.js";
import { cardApp, h, holdPlace } from "./dom.js";
import { dropdown } from "./menu.js";

type Word = Parameters<typeof w>[0];

interface Flow {
  out: boolean; // goes without asking
  in: boolean; // comes in without asking
}

interface Tool extends Flow {
  key: string;
  name: string;
  description?: string;
  effect: string; // read | write | destructive write
  suggested?: Flow;
}

interface Source extends Flow {
  key: string;
  name?: string;
  own: boolean;
  tools: Tool[];
}

interface AppChoices {
  id: string;
  name: string;
  installation?: string;
  sources: Source[];
}

interface Rule {
  id: string;
  box: string;
  decision: string;
  node?: string;
  service?: string;
  summary?: string;
  effect?: string;
  digest?: string;
  answer?: string;
  caller?: string; // whom it is for alone, such as chat:<id>
  owner?: string; // the app whose tool it is, or the shell
  fixed?: boolean;
}

const EFFECT: Record<string, Word> = { read: "effectRead", write: "effectWrite", "destructive write": "effectDelete" };

/** What asks, from most to least. */
const ASKS = [
  ["asksBothAbout", "asksBoth", { out: false, in: false }],
  ["asksSendAbout", "asksSend", { out: false, in: true }],
  ["asksAnswerAbout", "asksAnswer", { out: true, in: false }],
  ["asksNothingAbout", "asksNothing", { out: true, in: true }],
] as const satisfies readonly (readonly [Word, Word, Flow])[];

const asksOf = (f: Flow): (typeof ASKS)[number] => ASKS.find(([, , a]) => a.out === f.out && a.in === f.in) ?? ASKS[0];
const same = (a: Flow, b: Flow): boolean => a.out === b.out && a.in === b.in;
const differs = (t: Tool): boolean => t.suggested !== undefined && !same(t, t.suggested);

const path = (app: string): string => `/shell/apps/${encodeURIComponent(app)}/choices`;
const put = (app: string, body: Record<string, unknown>): Promise<unknown> => api(path(app), { method: "PUT", body });

/** Lets all the app uses now send and get answers without asking. */
export const allowAll = (app: string): Promise<unknown> => put(app, { all: true, out: true, in: true });

/** Has the app ask as its maker suggests, for the tools of its own. */
export const takeSuggested = (app: string): Promise<unknown> => put(app, { suggested: true });

/** How many of tools ask about what, such as "Ask before sending: 3". */
function counts(tools: readonly Flow[]): string {
  return ASKS.map(([, word, f]) => [w(word), tools.filter((t) => same(t, f)).length] as const)
    .filter(([, n]) => n > 0).map(([word, n]) => `${word}: ${String(n)}`).join(" · ");
}

/** The way of a call, with the two places where it can wait. */
function way(): HTMLElement {
  const step = (title: string, about: string, box = false): HTMLElement =>
    h("li", { class: box ? "way-box" : null }, h("strong", { text: title }), h("span", { class: "muted small", text: about }));
  return h("ol", { class: "way" }, step(w("wayAI"), w("wayAIAbout")), step(w("wayOut"), w("wayOutAbout"), true),
    step(w("wayTool"), w("wayToolAbout")), step(w("wayIn"), w("wayInAbout"), true));
}

let dialog: HTMLDialogElement | null = null;

/** Opens the choices for the app id, named name, as it is installed now. */
export function openChoices(id: string, name: string, installation?: string, changed?: () => void): void {
  dialog?.close();
  const back = document.activeElement;
  const title = h("h2", { id: "choices-title", text: w("choicesOf", name), tabindex: -1, autofocus: true });
  const error = h("p", { class: "error-line", role: "alert", hidden: true });
  const body = h("div", { class: "storage-body" }, h("p", { class: "note", role: "status", text: w("looking") }));
  const d = h("dialog", { class: "make-dialog storage-dialog choices-dialog", "aria-labelledby": "choices-title" },
    h("div", { class: "storage-frame" }, title, error, body,
      h("div", { class: "dialog-actions" }, h("button", { type: "button", class: "button", text: w("close"), onclick: () => d.close() }))));
  dialog = d;
  d.addEventListener("close", () => {
    if (dialog === d) dialog = null;
    d.remove();
    if (back instanceof HTMLElement && back.isConnected) back.focus();
  });
  document.body.append(d);
  d.showModal();
  let shown: unknown;

  /** Asks for the choices, or with a change makes it, and shows them as they are then. */
  async function load(change?: Record<string, unknown>): Promise<void> {
    const at = document.activeElement instanceof HTMLElement ? document.activeElement.dataset.at : "";
    body.inert = true;
    error.hidden = true;
    try {
      shown = await api(path(id), change ? { method: "PUT", body: change, ...(installation === undefined ? {} : { installation }) } : {});
      if (change) changed?.();
      if (d.open) render(shown);
    } catch (err) {
      error.textContent = w("connError") + errorMessage(err);
      error.hidden = false;
      if (change) render(shown);
      else body.replaceChildren();
    }
    body.inert = false;
    if (at) ([...body.querySelectorAll<HTMLElement>("[data-at]")].find((el) => el.dataset.at === at) ?? title).focus();
  }

  /** What asks of what key names, or of a source whose tools differ, that they do. */
  function pick(key: string, f: Flow, about: string, mixed = false): HTMLElement {
    const now = w(mixed ? "asksMixed" : asksOf(f)[1]);
    const summary = h("summary", { class: "button", "data-at": key, "aria-haspopup": "menu", "aria-label": `${about}: ${now}` }, now);
    return dropdown(summary, h("div", { class: "menu-list", role: "menu", "aria-label": about }, ASKS.map(([hint, word, to]) =>
      h("button", { class: "menu-item", type: "button", role: "menuitemradio", tabindex: -1, "aria-checked": String(!mixed && same(f, to)), onclick: () => {
        summary.focus(); // where the keyboard is once it is drawn anew
        void load({ key, ...to });
      } }, h("span", { class: "menu-label", text: w(word) }), h("span", { class: "menu-hint", text: w(hint) })))));
  }

  function render(got: unknown): void {
    const open = new Set([...body.querySelectorAll<HTMLElement>(".choice-tools[open]")].map((el) => el.dataset.key));
    const sources = listIn<Source>(got, "sources");
    if (!sources.length) {
      body.replaceChildren(h("p", { text: w("choicesNone", name) }));
      return;
    }
    const own = sources.flatMap((s) => s.tools).filter((t) => t.suggested !== undefined);
    const suggestion = own.length ? h("section", { class: "choice-source choice-suggested" },
      h("h3", { text: w("choicesSuggested", name) }),
      h("p", { text: counts(own.flatMap((t) => t.suggested ?? [])) }),
      own.some(differs)
        ? h("button", { type: "button", class: "button primary", "data-at": "suggested", text: w("choicesTake"), onclick: () => void load({ suggested: true }) })
        : h("p", { class: "muted small", text: w("choicesTaken") })) : null;
    const rows = sources.map((s) => {
      const of = s.name || w("choicesOwn", name);
      const mixed = s.tools.some((t) => !same(t, s) && !(t.effect === "destructive write" && s.out && !t.out && t.in === s.in));
      return h("section", { class: "choice-source", "aria-label": of },
        h("div", { class: "choice-head" },
          h("div", {}, h("h3", { text: of }), s.own ? null : h("p", { class: "muted small", text: w("choicesShared") })),
          pick(s.key, s, of, mixed)),
        h("details", { class: "choice-tools", open: open.has(s.key), "data-key": s.key },
          h("summary", { text: s.tools.length === 1 ? w("connToolOne") : w("connTools", String(s.tools.length)) }),
          h("ul", {}, s.tools.map((t) => h("li", { class: "choice-head" },
            h("div", {},
              h("p", {}, h("strong", { text: t.name }), " ", h("span", { class: "tag effect-" + (t.effect.split(" ")[0] ?? ""), text: w(EFFECT[t.effect] ?? "effectWrite") })),
              h("p", { class: "small", text: t.description || w("choicesUndescribed") }),
              t.suggested && differs(t) ? h("p", { class: "muted small", text: w("choicesSuggests", w(asksOf(t.suggested)[1])) }) : null),
            pick(t.key, t, of + ", " + t.name))))));
    });
    const inApp = isRecord(got) && got.inApp === true;
    body.replaceChildren(h("p", { text: w("choicesIntro", name) }), way(), ...suggestion ? [suggestion] : [], ...rows, h("p", { class: "muted small", text: w("choicesStill") }),
      h("label", { class: "switch-row" },
        h("input", { type: "checkbox", role: "switch", checked: inApp, "data-at": "inApp", onchange: () => void load({ inApp: !inApp }) }),
        h("span", {}, h("strong", { text: w("choicesInApp", name) }), h("span", { class: "muted", text: w("choicesInAppHint", name) }))));
  }

  void load();
}

/** Draws the page Approvals in Settings: every app's choices in short, the person's own standing ones, and what never waits. */
export async function showApprovals(root: HTMLElement): Promise<void> {
  const error = h("p", { class: "error-line", role: "alert", hidden: true });
  const failed = (err: unknown): void => {
    error.textContent = w("connError") + errorMessage(err);
    error.hidden = false;
  };
  const again = (): void => void showApprovals(root);
  let apps: AppChoices[] = [], rules: Rule[] = [];
  try {
    const [got, standing] = await Promise.all([api("/shell/choices"), api("/rules")]);
    apps = listIn<AppChoices>(got, "apps");
    rules = Array.isArray(standing) ? standing as Rule[] : [];
  } catch (err) {
    failed(err);
  }
  const block = (title: string, ...of: (HTMLElement | null)[]): HTMLElement => h("section", { class: "approvals-block" }, h("h3", { text: title }), of);
  const about = (title: string, text: string): HTMLElement => h("li", {}, h("strong", { text: title }), h("span", { class: "muted small", text }));

  const appRow = (a: AppChoices): HTMLElement => h("li", { class: "conn-row conn-app" },
    h("strong", { text: a.name }),
    h("span", { class: "conn-lines" }, a.sources.map((s) => h("span", { class: "muted small", text: `${s.name || w("choicesOwn", a.name)}. ${counts(s.tools)}` })),
      a.sources.some((s) => s.tools.some(differs)) ? h("span", { class: "small", text: w("approvalsSuggests") }) : null),
    h("div", { class: "conn-actions" }, h("button", { type: "button", class: "button", "data-key": a.id, text: w("cardChoose"), "aria-label": w("choicesOf", a.name),
      onclick: () => openChoices(a.id, a.name, a.installation, again) })));

  const ruleRow = (r: Rule): HTMLElement => {
    const chat = r.caller?.startsWith("chat:");
    const what = chat ? [asked(r.node ?? "", r.owner ?? "", cardApp(r.owner ?? "", r.summary), r.service ?? "").each]
      : [r.service, r.node && r.node !== "*" ? r.summary || r.node : w("ruleAll"), r.effect ? w(EFFECT[r.effect] ?? "effectWrite") : "", r.digest || r.answer ? w("ruleExact") : ""];
    const says = w(chat ? "ruleApprove" : r.decision === "deny" ? (r.box === "inbox" ? "ruleDenyIn" : "ruleDenyOut") : r.box === "inbox" ? "ruleAllowIn" : "ruleAllowOut");
    return h("li", { class: "conn-row" },
      h("span", {}, h("strong", { text: says }), h("span", { class: "muted small", text: what.filter(Boolean).join(" · ") })),
      r.fixed ? null : h("button", { type: "button", class: "button", text: w("ruleRemove"), "aria-label": `${w("ruleRemove")}: ${says}, ${what.filter(Boolean).join(", ")}`,
        onclick: () => void api("/rules/" + encodeURIComponent(r.id), { method: "DELETE" }).then(again, failed) }));
  };

  const giveBack = holdPlace(root);
  root.replaceChildren(h("p", { class: "muted", text: w("approvalsIntro") }), error, way(),
    block(w("apps"), apps.length ? h("ul", { class: "conn-list" }, apps.map(appRow)) : h("p", { class: "muted small", text: w("approvalsNoApps") })),
    block(w("approvalsOthers"), h("ul", { class: "approvals-list" },
      about(w("approvalsOwnTalk"), w("approvalsOwnTalkAbout")), about(w("approvalsChats"), w("approvalsChatsAbout")))),
    block(w("approvalsRules"), rules.length ? h("ul", { class: "conn-list" }, rules.map(ruleRow)) : h("p", { class: "muted small", text: w("approvalsNoRules") })),
    block(w("approvalsAlways"), h("ul", { class: "approvals-list" },
      about(w("approvalsWarned"), w("approvalsWarnedAbout")), about(w("approvalsDeletes"), w("approvalsDeletesAbout")), about(w("approvalsApp"), w("approvalsAppAbout")))),
    block(w("approvalsNever"), h("ul", { class: "approvals-list" },
      about(w("approvalsYou"), w("approvalsYouAbout")), about(w("approvalsPages"), w("approvalsPagesAbout")), about(w("approvalsGiven"), w("approvalsGivenAbout")))));
  giveBack();
}
