// The activity in Settings, the latest of it on the first page, refreshed only while either is visible.

import { api, errorMessage, errorStatus, listIn, soon } from "./api.js";
import { byId as $, h, refreshTimes, timeEl, timestamp } from "./dom.js";
import { isWord, w } from "./words.js";

/** Something that happened in the shell (shell.activity). */
interface ActivityItem {
  at: string;
  kind: string; // turn | decision | app
  app?: string;
  folder?: string;
  text: string;
  what?: string; // its sentence here, as act_<what>, and what that names
  with?: string[];
}

const KIND_LABEL: Record<string, string> = { turn: w("kindTurn"), decision: w("kindDecision"), app: w("kindApp") };

/** The shell's own names for who decided, who worked and where an app came from. */
const NAMED: Record<string, string> = { approver: w("byYou"), "the app's rule": w("byAppRule"), "the person's choice": w("byChoice"), expired: w("byExpired"),
  "the turn (stopped)": w("byStopped"), "the turn (no longer waiting)": w("byDone"), "the caller (cancelled)": w("byCaller"),
  "a file": w("fromFile"), Assistant: w("chat"), Creator: w("creator") };

/** What happened, in the page's language. A name this page doesn't know shows the shell's own text. */
function sentence(it: ActivityItem): string {
  const key = "act_" + (it.what ?? "");
  if (!isWord(key)) return it.text || "";
  // Only the last place can be one of the shell's names, or the only one when the Assistant or Creator replied.
  const names = it.with ?? [];
  const at = it.what === "replied" || it.what === "couldNotFinish" ? 0 : names.length - 1;
  const own = ["replied", "couldNotFinish", "installed", "requestApproved", "requestDeclined", "replyApproved", "replyDeclined", "changeDeclined"].includes(it.what ?? "");
  return w(key, ...names.map((name, i) => own && i === at ? NAMED[name] ?? (name.startsWith("rule ") ? w("byRule") : name) : name));
}

export function setupActivity(active: () => boolean): () => Promise<void> {
  const visible = (): boolean => active() && document.visibilityState === "visible";
  let timer = 0;
  let busy = false;
  let activitySig = "";

  async function poll(): Promise<void> {
    clearTimeout(timer);
    if (!visible() || busy) return;
    busy = true;
    try {
      const got = await api("/shell/activity", { signal: soon() });
      if (!visible()) return;
      renderActivity(listIn<ActivityItem>(got, "items"));
      $("activity-error").hidden = true;
    } catch (err) {
      if (visible() && errorStatus(err) !== 401) {
        $("activity-error").textContent = w("activityError") + errorMessage(err);
        $("activity-error").hidden = false;
      }
    } finally {
      busy = false;
      if (visible()) timer = setTimeout(poll, 3000);
    }
  }

  function item(it: ActivityItem): HTMLElement {
    const where = [it.app, it.folder].filter(Boolean).join(" / ");
    return h("li", { class: "activity-item kind-" + (it.kind || "other") },
      h("span", { class: "activity-dot", "aria-hidden": "true" }),
      h("div", { class: "activity-body" },
        h("div", { class: "activity-text", text: sentence(it) }),
        h("div", { class: "activity-meta" },
          h("span", { class: "kind", text: KIND_LABEL[it.kind] || it.kind || "" }),
          where ? h("span", { class: "where", text: where }) : null,
          timeEl(it.at))));
  }

  function renderActivity(items: readonly ActivityItem[]): void {
    const sorted = [...items].sort((a, b) => timestamp(b.at) - timestamp(a.at));
    const sig = JSON.stringify(sorted);
    const list = $("activity-list");
    const latest = $("overview-activity");
    if (sig !== activitySig) {
      activitySig = sig;
      list.replaceChildren(...sorted.map(item));
      latest.replaceChildren(...sorted.slice(0, 3).map(item));
    } else for (const el of [list, latest]) refreshTimes(el);
    $("overview-latest").hidden = sorted.length === 0;
    $("activity-empty").hidden = sorted.length > 0;
    $("activity-updated").textContent = w("activityEvery");
  }

  return poll;
}
