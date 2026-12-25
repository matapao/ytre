// The owner sees a combined queue. App origins see only their own calls.
// Every decision still names one server-issued ID and its reviewed digest.

import { locale, product, w } from "./words.js";
import { api, apiText, errorMessage, errorStatus, exactReviewNumbers, listIn, objectOf, parseReview, soon, text } from "./api.js";
import { asked, comparison, said, type FileChange } from "./changes.js";
import { holdInConversations } from "./chat.js";
import { dropdown } from "./menu.js";
import { allowAll, openChoices, takeSuggested } from "./choices.js";
import { byId as $, fullTime, h, icon, notePlaces, reconcile, reveal, settled, timeEl, refreshTimes, timestamp } from "./dom.js";
import { icons } from "./icons.js";

/** Which box a call waits in: before it is sent, or before its answer is delivered. What an AI chat asks for comes from
 *  outside, so it waits in the inbox too, before it is done. */
type Box = "outbox" | "inbox";
type Status = "pending" | "approved" | "rejected";

/** Something the shell noticed about a call or its answer (gates.Flag). */
interface Flag {
  code?: string;
  count?: number;
  level: string; // warn | info
  text: string;
  match?: string;
}

/** An answer waiting to be delivered (gates.Received). */
interface Received {
  isError?: boolean;
  text: string;
  chars: number;
  json?: boolean;
  digest: string;
}

/** One of a request's arguments, for people (graph.Field). */
interface Field {
  name?: string;
  label: string;
  value: string;
  hint?: string;
}

/** What a call sends (graph.Request). */
interface CallRequest {
  node: string;
  title?: string;
  client: string;
  kind: string;
  line: string;
  payload: Record<string, unknown> | null;
  arguments?: Record<string, unknown>;
  owner?: string; // the app whose tool it is, or the shell
  incoming?: boolean; // an AI chat, its service, asks to have it done
  discover?: boolean;
  effect: string; // read | write | destructive write
  digest: string;
  service: string;
  action: string;
  summary?: string;
  fields?: Field[];
  askedBy?: string;
  chain?: string[];
}

/** A call in the outbox or the inbox (gates.BoxItem). */
interface BoxItem {
  id: string;
  borrowed?: boolean;
  box: Box;
  call: string;
  node: string;
  status: Status;
  auditFailed?: boolean;
  created: string;
  request: CallRequest | null;
  content?: Received;
  flags?: Flag[];
  app?: string;
  folder?: string;
  turn?: string;
}

type Scope = "identical" | "tool-reads" | "tool";
type Decide = (path: string, body: Record<string, unknown>) => () => Promise<void>;

const POLL_MS = 2000;

type Word = Parameters<typeof w>[0];
const ALWAYS: Record<Box, ReadonlyArray<readonly [scope: Scope, label: Word, hint: Word]>> = {
  outbox: [
    ["identical", "cardSameRequest", "cardSameRequestHint"],
    ["tool-reads", "cardLookups", "cardLookupsHint"],
    ["tool", "cardAllRequests", "cardAllRequestsHint"],
  ],
  inbox: [
    ["identical", "cardSameAnswer", "cardSameAnswerHint"],
    ["tool-reads", "cardReadAnswers", "cardReadAnswersHint"],
    ["tool", "cardAllAnswers", "cardAllAnswersHint"],
  ],
};

function actionOf(req: Partial<CallRequest>, box: Box): string {
  if (req.discover) return w("cardDiscover");
  if (req.action === "Send for processing") return w("cardProcess");
  if (req.action === "Ask") return w("cardAsk");
  switch (req.effect) {
    case "read": return w("cardRead");
    case "write": return w("cardWrite");
    case "destructive write": return w("cardDelete");
    default: return req.action || w(box === "inbox" ? "cardAnswer" : "kindCall");
  }
}

function flagWords(f: Flag, service = ""): string {
  const n = String(f.count ?? 0);
  switch (f.code) {
    case "instruction": return w("cardInstruction");
    case "secret": return w("cardSecret");
    case "service-error": return w("cardServiceError");
    case "links": return w("cardLinks", n);
    case "emails": return w("cardEmails", n);
    case "long": return w("cardLong", n);
    case "unread": return w("cardUnread", n);
    case "sending-secret": return w("cardSendingSecret", service);
    case "sending-emails": return w("cardSendingEmails", service).replace("{n}", n);
    case "destructive": return w("cardDestructive", service);
    default: return f.text;
  }
}

interface BoxesOptions {
  /** Whether the page is on screen. */
  visible: () => boolean;
  /** How many calls wait across the installation. */
  onPending: (n: number) => void;
  /** What the panel they show in is called now. */
  title: () => string;
  isStopped: () => boolean;
  /** What a card calls an app: never a name another app could take. */
  appName?: (id: string) => string;
}

interface Boxes {
  poll: () => Promise<void>;
  /** The page shows another view: the chat may have come on screen. */
  viewChanged: () => void;
}

export function setupBoxes({ visible, onPending, title, isStopped, appName = (id) => id }: BoxesOptions): Boxes {
  let pending: BoxItem[] = [];
  let busy = false;
  let timer = 0;
  let decisions = 0;
  let auditWarning = "";
  const cache = new Map<string, { sig: string; el: HTMLElement }>();
  const working = new Set<string>(); // ids with a decision on its way

  function showError(problem = ""): void {
    const line = $("held-error");
    const message = [auditWarning, problem].filter(Boolean).join(" ");
    if (line.textContent !== message) line.textContent = message;
    line.hidden = !message;
  }

  // One listener for the whole list. Individual cards come and go between polls.
  document.addEventListener("pointerdown", (e) => {
    for (const menu of $("held-cards").querySelectorAll<HTMLDetailsElement>("details.menu[open]")) {
      if (!(e.target instanceof Node) || !menu.contains(e.target)) menu.open = false;
    }
  });

  async function poll(): Promise<void> {
    if (busy || isStopped()) return;
    clearTimeout(timer);
    if (document.visibilityState === "visible") {
      busy = true;
      const before = decisions;
      try {
        const got = parseReview(await apiText("/boxes", { signal: soon() }));
        if (before === decisions) {
          pending = listIn<BoxItem>(got).filter((it) => it.status === "pending").sort(byCreated);
          showError();
        }
      } catch (err) {
        if (before === decisions) {
          pending = [];
          cache.clear();
          $("held-cards").replaceChildren();
          if (errorStatus(err) !== 401) showError(w("cardReadFailed") + errorMessage(err));
        }
      } finally {
        busy = false;
      }
      if (before !== decisions) return poll(); // Discard a snapshot from before a decision.
      update();
    }
    timer = setTimeout(poll, POLL_MS);
  }

  function update(): void {
    const n = pending.length;
    const label = w("waiting", String(n));
    $("held").setAttribute("aria-label", label);
    $("chat-drawer").setAttribute("aria-label", title()); // its name where there is no chat with a heading
    const heading = $("held").querySelector(".decided-head");
    if (heading) heading.textContent = label;
    const badge = $("badge-chat");
    badge.hidden = n === 0;
    badge.textContent = n > 99 ? "99+" : String(n);
    const link = $("to-chat");
    link.setAttribute("aria-label", n ? `${title()}, ${label}` : title());
    if (visible()) render();
    onPending(n);
  }

  function render(): void {
    const seen = new Set<string>();
    const els = pending.map((it) => {
      seen.add(it.id);
      const sig = signature(it);
      const had = cache.get(it.id);
      const el = had?.sig === sig ? had.el : card(it);
      el.inert = working.has(it.id);
      cache.set(it.id, { sig, el });
      return { turn: it.turn, el };
    });
    // A conversation on screen shows what its own turn waits for. The rest is under Activity.
    const rest = holdInConversations(els);
    reconcile($("held-cards"), rest);
    for (const id of cache.keys()) if (!seen.has(id)) cache.delete(id);
    $("held").hidden = rest.length === 0 && $("held-error").hidden;
    notePlaces(els.map(({ el }) => el));
    refreshTimes($("held"));
  }

  function signature(it: BoxItem): string {
    const names = [it.app, it.request?.owner].map((id) => id && appName(id)); // the list of apps may come after the first card
    return JSON.stringify([it.box, it.app, names, it.node, it.created, it.borrowed, it.request?.effect, it.request?.digest, it.content?.digest, it.flags]);
  }

  // ----------------------------------------------------------- a card ---

  function card(it: BoxItem): HTMLElement {
    const box = it.box;
    const req: Partial<CallRequest> = it.request || {};
    const flags = Array.isArray(it.flags) ? it.flags : [];
    const errLine = h("p", { class: "error-line small", role: "alert", hidden: true });

    const where = it.app ? [appName(it.app), it.folder].filter(Boolean).join(" / ") : "";
    const source = req.incoming && req.owner !== "shell" ? appName(req.owner ?? "") : it.app && it.app !== "shell" ? where : product;
    const service = req.service || req.client || it.node;
    const direction = (box === "outbox" ? [source, service] : [service, source]).join(" → ");
    const head = h(
      "header",
      { class: "card-head" },
      h(
        "div",
        { class: "card-what" },
        h("span", { class: "action action-" + effectClass(req), text: actionOf(req, box) }),
        h("span", { class: "dot", "aria-hidden": "true", text: "·" }),
        h("span", { class: "service", text: req.service || req.client || "" }),
      ),
      timeEl(it.created),
    );

    const beginsFor = req.owner === "shell" && it.node === "cloud_conversation" ? String(req.arguments?.app ?? "") : "";
    const summary = req.incoming ? askedFor(it).this : req.discover ? w("cardDiscoverHint", req.service)
      : beginsFor ? w("cardCloudHint", beginsFor === "shell" ? product : beginsFor)
      : req.action === "Ask" ? w("cardAskHint", req.service) : req.summary || req.title || req.node || it.node;
    const flagList = flags.length
      ? h(
          "ul",
          { class: "flags" + (box === "inbox" ? " prominent" : "") },
          flags.map((f) =>
            h("li", { class: "flag " + (f.level === "warn" ? "warn" : "info") }, icon(f.level === "warn" ? icons.warn : icons.info, "flag-icon"), h("span", { text: flagWords(f, req.service) }), f.match && f.code !== "secret" ? h("q", { class: "match", text: f.match }) : null),
          ),
        )
      : null;

    const told = req.incoming ? saidOf(req.arguments ?? {}) : Array.isArray(req.fields) ? req.fields : [];
    const fields = told.length
      ? h(
          "dl",
          { class: "fields" },
          told.map((f) => [h("dt", { text: req.action === "Ask" ? w(f.name === "body" ? "cardQuestion" : "cardPath") : f.label, title: f.hint || null }), h("dd", { text: f.value })]),
        )
      : null;

    let content: HTMLElement | null = null;
    if (box === "inbox" && it.content) content = contentBlock(it.content);

    // The person's own conversations aren't an app's: Assistant's, or Creator's on an app.
    const own = it.app === "shell" && it.folder ? w(it.folder.startsWith("make:") ? "creator" : "chat") : "";
    // An app's own call is asked by the app, as the line before already says.
    const self = it.folder ? `${it.app} (${it.folder})` : it.app;
    const askedBy = !own && req.askedBy !== self ? req.askedBy : "";
    const chain = Array.isArray(req.chain) && req.chain.length > 1 ? req.chain.join(" → ") : "";
    const meta = [
      own ? h("span", { text: own }) : where && it.app !== "shell" ? h("span", {}, h("span", { class: "k", text: w("kindApp") + " " }), where) : null,
      askedBy ? h("span", {}, h("span", { class: "k", text: w("cardAskedBy") + " " }), askedBy) : null,
      it.node ? h("span", {}, h("span", { class: "k", text: w("cardTool") + " " }), h("code", { text: it.node })) : null,
      chain ? h("span", { title: w("cardChainHint") }, h("span", { class: "k", text: w("cardChain") + " " }), chain) : null,
    ].filter(Boolean);

    const exact = req.incoming ? changesOf(it) : h(
      "details",
      { class: "exact" },
      h("summary", { text: w(box === "inbox" ? "cardAsked" : "cardSending") }),
      req.line ? h("pre", { class: "payload", text: req.line }) : null,
      req.payload ? h("pre", { class: "payload", text: JSON.stringify(req.payload, null, 2) }) : null,
      h(
        "p",
        { class: "muted small" },
        [req.kind && w("cardKind", req.kind), req.client && w("cardClient", req.client),
          req.effect && w("cardEffect", actionOf({ effect: req.effect }, box)), req.digest && w("cardDigest", String(req.digest).slice(0, 12))]
          .filter(Boolean)
          .join(" · "),
      ),
    );

    const el = h(
      "article",
      { class: `card ${it.status} ${box}`, tabindex: -1, "aria-label": `${actionOf(req, box)} ${req.service || ""}: ${summary || ""}`.trim() },
      h("p", { class: "card-route", dir: "ltr" }, w(box === "outbox" ? "queueOut" : "queueIn"), " · ", h("bdi", { text: direction })),
      head,
      summary ? h("p", { class: "summary", text: summary }) : null,
      box === "inbox" ? flagList : null,
      fields,
      box === "outbox" ? flagList : null,
      content,
      meta.length ? h("div", { class: "card-meta small" }, meta) : null,
      !exactReviewNumbers && req.payload && !req.incoming ? h("p", { class: "error-line", role: "alert", text: w("reviewNumbers") }) : null,
      exact,
    );

    el.append(actions(it, errLine), errLine);
    return reveal(el);
  }

  /** What an AI chat asks for, by the app's name here, or the one the chat gives it where it makes one. */
  const askedFor = ({ node, request: req }: BoxItem): ReturnType<typeof asked> =>
    asked(node, req?.owner ?? "", req?.owner === "shell" ? req.summary ?? "" : appName(req?.owner ?? ""), req?.service ?? "");

  /** What an AI chat's change would do to the app's files, read each time the person opens it: the app may change meanwhile. */
  function changesOf(it: BoxItem): HTMLElement {
    const n = Number(it.request?.arguments?.count) || 0;
    const body = h("div", { class: "card-files", tabindex: "0", role: "group", "aria-label": w("seeChanges") });
    const read = async (): Promise<void> => {
      body.replaceChildren(h("p", { class: "muted", role: "status", text: w("looking") }));
      let shown: HTMLElement[];
      try {
        shown = comparison(listIn<FileChange>(await api(`/shell/held/${encodeURIComponent(it.id)}/changes`), "files"));
      } catch (err) {
        shown = [h("p", { class: "error-line", role: "alert", text: w("cardChangesFailed") + errorMessage(err) })];
      }
      body.replaceChildren(...shown);
      reveal(body);
    };
    const el = h("details", { class: "card-changes" },
      h("summary", { text: `${w("seeChanges")} · ${n === 1 ? w("versionFile") : w("versionFiles", String(n))}` }), body);
    el.addEventListener("toggle", () => { if (el.open) void read(); });
    return el;
  }

  function contentBlock(c: Received): HTMLElement {
    // Keep the reviewed bytes visible. Parsing JSON here can round numbers or collapse repeated keys.
    const text = c.text || "";
    return h(
      "div",
      { class: "content" + (c.isError ? " is-error" : "") },
      h(
        "div",
        { class: "content-head small" },
        h("span", { text: w(c.isError ? "cardError" : "cardAnswer") }),
        h("span", { class: "muted", text: w("cardCharacters", (c.chars ?? text.length).toLocaleString(locale)) + (c.json ? " · JSON" : "") }),
      ),
      h("pre", { class: "content-text", tabindex: "0", text }),
    );
  }

  // --------------------------------------------------------- decisions ---

  function actions(it: BoxItem, errLine: HTMLElement): HTMLElement {
    const box = it.box;
    const row = h("div", { class: "card-actions" });
    const decide: Decide = (path, body) => async () => {
      const article = row.closest("article");
      if (!article || working.has(it.id) || !settled(article)) return;
      working.add(it.id);
      const place = article.parentElement ?? $("held-cards");
      const next = Math.max(0, [...place.children].indexOf(article));
      article.inert = true;
      errLine.hidden = true;
      try {
        const digest = it.content?.digest ?? it.request?.digest;
        const got = await api(`/boxes/${encodeURIComponent(it.id)}/${path}`, { method: "POST", body: { digest, ...body } });
        const fresh = objectOf<BoxItem>(got); // the item as it is now
        if (fresh?.id === it.id && (fresh.status === "approved" || fresh.status === "rejected")) {
          auditWarning = fresh.auditFailed ? w("cardAuditFailed") : "";
          showError();
          decisions++;
          pending = pending.filter((x) => x.id !== it.id);
        }
      } catch (err) {
        errLine.textContent = w("cardDecideFailed") + errorMessage(err);
        errLine.hidden = false;
      } finally {
        working.delete(it.id);
        article.inert = false;
      }
      update();
      refocus(place, next);
      void poll();
    };

    /** Chooses for all the app uses at once. The request goes on, unless it is one that still asks. */
    const chooseForApp = async (choose: (app: string) => Promise<unknown>): Promise<void> => {
      const article = row.closest("article");
      if (!it.app || !article || working.has(it.id) || !settled(article)) return;
      working.add(it.id);
      article.inert = true;
      errLine.hidden = true;
      try {
        await choose(it.app);
        decisions++;
      } catch (err) {
        errLine.textContent = w("cardDecideFailed") + errorMessage(err);
        errLine.hidden = false;
      } finally {
        working.delete(it.id);
        article.inert = false;
      }
      void poll();
    };

    const request = box === "outbox" || it.request?.incoming; // and not an answer to one
    const approve = h("button", { class: "button primary", type: "button", onclick: decide("approve", {}) }, w(request ? "remoteApprove" : "cardDeliver"));
    const reject = h("button", { class: "button", type: "button", onclick: decide("reject", {}) }, w(request ? "remoteDecline" : "cardWithhold"));
    row.append(approve, reject);

    if (box === "inbox" && it.content && !it.request?.discover) {
      const editor = h("div", { class: "editor", hidden: true });
      const area = h("textarea", { class: "edit-text", rows: 8, "aria-label": w("cardInstead"), spellcheck: "false" });
      area.value = it.content.text || "";
      const deliverEdited = h(
        "button",
        { class: "button primary", type: "button", onclick: () => decide("approve", { text: area.value })() },
        w("cardEditedDeliver"),
      );
      const cancel = h("button", { class: "button", type: "button", onclick: () => toggleEdit(false) }, w("cancel"));
      editor.append(area, h("div", { class: "card-actions" }, deliverEdited, cancel));
      const edit = h("button", { class: "button", type: "button", "aria-expanded": "false", onclick: () => toggleEdit(true) }, w("cardEdit"));
      const menu = alwaysMenu(it, decide, chooseForApp);
      function toggleEdit(on: boolean): void {
        editor.hidden = !on;
        edit.setAttribute("aria-expanded", String(on));
        approve.hidden = on;
        reject.hidden = on;
        edit.hidden = on;
        menu.hidden = on;
        if (on) area.focus();
        else edit.focus();
      }
      row.append(edit, menu);
      const wrap = h("div", { class: "card-decide" }, row, editor);
      return wrap;
    }
    row.append(alwaysMenu(it, decide, chooseForApp));
    return row;
  }

  function alwaysMenu(it: BoxItem, decide: Decide, chooseForApp: (choose: (app: string) => Promise<unknown>) => Promise<void>): HTMLDetailsElement {
    const warned = (it.flags || []).some((f) => f.level === "warn");
    const asks = it.box === "outbox" && it.request?.action === "Ask";
    const choices = it.request?.incoming ? [["tool", askedFor(it).each, w("cardAllAskedHint")] as const]
      : ALWAYS[it.box].filter(([scope]) => scope !== "tool-reads" || it.request?.effect === "read")
        .map(([scope, label, hint]) => asks && scope === "tool" ? [scope, w("cardAllAsks"), w("cardAllAsksHint")] as const : [scope, w(label), w(hint)] as const);
    const item = (label: string, hint: string, run: () => unknown): HTMLElement =>
      h(
        "button",
        {
          class: "menu-item",
          type: "button",
          role: "menuitem",
          tabindex: -1,
          onclick: () => {
            summary.closest("details")?.removeAttribute("open");
            void run();
          },
        },
        h("span", { class: "menu-label", text: label }),
        h("span", { class: "menu-hint", text: hint }),
      );
    // An app's work has the person's choices for the app. One tool lent to it is chosen there too.
    const app = it.app && it.app !== "shell" ? it.app : "";
    const list = h(
      "div",
      { class: "menu-list", role: "menu", "aria-label": w("cardAlways") },
      it.borrowed ? null : choices.map(([scope, label, hint]) => item(label, hint, decide("always", { scope }))),
      app ? [it.borrowed ? null : item(w("cardSuggested", appName(app)), w("cardSuggestedHint"), () => chooseForApp(takeSuggested)),
        item(w("cardAllApp", appName(app)), w("cardAllAppHint"), () => chooseForApp(allowAll)),
        item(w("cardChoose"), w("cardChooseHint", appName(app)), () => {
          summary.focus(); // where the keyboard is once the dialog closes
          openChoices(app, appName(app));
        })] : null,
      warned && it.box === "inbox" ? h("p", { class: "menu-foot", text: w("cardWarned") }) : null,
    );
    const summary = h("summary", { class: "button", "aria-haspopup": "menu" }, w("cardAlways"));
    return dropdown(summary, list);
  }

  /** After a decision: the next card where it was, and not its button, so that a key held down decides nothing more. Or
   *  else the conversation's own field, or where there is none, the button that closes the panel. */
  function refocus(place: Element, index: number): void {
    if (!visible()) return;
    const active = document.activeElement;
    if (active && active !== document.body && document.contains(active)) return;
    for (const el of [place.children[Math.min(index, place.children.length - 1)],
      place.closest(".conv")?.querySelector(".composer textarea"), document.getElementById("chat-input"), $("chat-close")]) {
      if (el instanceof HTMLElement) el.focus();
      if (document.activeElement === el) return;
    }
  }

  return {
    poll,
    viewChanged() {
      if (visible()) render();
    },
  };
}

/** What an AI chat says of its change, and the version it asks to take the app back to. */
function saidOf(args: Record<string, unknown>): Field[] {
  return [
    { label: w("cardSays"), value: text(args.note) },
    { label: w("cardVersion"), value: args.version ? `${said(text(args.version))}, ${fullTime(text(args.saved))}` : "" },
  ].filter((f) => f.value);
}

function byCreated(a: BoxItem, b: BoxItem): number {
  return timestamp(a.created) - timestamp(b.created);
}

function effectClass(req: Partial<CallRequest>): string {
  if (req.discover) return "discover";
  if (req.effect === "destructive write") return "destructive";
  if (req.effect === "write") return "write";
  return "read";
}
