// The activity in Settings, the latest of it on the first page, refreshed only while either is visible.

import { api, errorMessage, errorStatus, listIn } from "./api.js";
import { byId as $, h, refreshTimes, timeEl, timestamp } from "./dom.js";
import { w } from "./words.js";

/** Something that happened in the shell (shell.activity). */
interface ActivityItem {
  at: string;
  kind: string; // turn | decision | call
  app?: string;
  folder?: string;
  text: string;
}

const KIND_LABEL: Record<string, string> = { turn: w("kindTurn"), decision: w("kindDecision"), call: w("kindCall"), app: w("kindApp") };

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
      const got = await api("/shell/activity");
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
        h("div", { class: "activity-text", text: it.text || "" }),
        h("div", { class: "activity-meta" },
          h("span", { class: "kind", text: KIND_LABEL[it.kind] || it.kind || "" }),
          where ? h("span", { class: "where", text: where }) : null,
          timeEl(it.at))));
  }

  function renderActivity(items: readonly ActivityItem[]): void {
    const sorted = items.toSorted((a, b) => timestamp(b.at) - timestamp(a.at));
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
