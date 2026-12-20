// The first page of Settings: what waits for the person, and what can reach this computer, its apps and the web
// now. Each line leads to the page where it is changed. Creator and the agent runtimes have their switches here
// (parts.ts), and the latest activity follows (activity.ts).

import { connectorSummary, type ConnectorSummary } from "./connectors.js";
import { byId as $, h } from "./dom.js";
import { onRemote, type RemoteSummary } from "./remote.js";
import { w } from "./words.js";

/** Keeps it up to date with the devices. What it returns shows it as it is now, and reads the connectors again. */
export function setupOverview(pending: () => number, withConnectors: boolean): () => Promise<void> {
  let remote: RemoteSummary | undefined;
  let connectors: ConnectorSummary | null | undefined;
  let request = 0;

  const row = (title: string, state: string, href: string): HTMLElement =>
    h("li", {}, h("a", { class: "overview-row", href }, h("span", {}, h("strong", { text: title }), h("span", { class: "muted", text: state }))));
  const names = (list: string[]): string => list.length ? list.join(", ") : w("overviewNone");

  function render(): void {
    const n = pending();
    const waiting = [
      ...(remote?.asking ?? []).map((a) => row(a.name, w(a.chat ? "aiEnterCode" : "remoteEnterCode"), "#settings=devices")),
      ...(n ? [row(w("overviewRequests"), w("overviewPending", String(n)), "#chat")] : []),
    ];
    const access: HTMLElement[] = [];
    if (remote?.present) {
      access.push(row(w("remoteTitle"), [w(remote.on ? "overviewOn" : "connOff"),
        remote.paired && w("overviewApproved", String(remote.paired)),
        remote.live.length && w("overviewLive", remote.live.join(", "))].filter(Boolean).join(" · "), "#settings=devices"));
      if (remote.chats !== undefined) {
        access.push(row(w("aiTitle"), remote.chats === null ? w("aiNeedsHub") : names(remote.chats), "#settings=devices"));
      }
    }
    if (connectors !== undefined) {
      access.push(row(w("connTitle"), connectors ? names(connectors.on) : w("overviewUnknown"), "#settings=connectors"),
        ...(connectors?.sources.length ? [row(w("sources"), names(connectors.sources), "#settings=connectors")] : []),
        row(w("overviewReach"), connectors ? names(connectors.reach) : w("overviewUnknown"), "#settings=connectors"));
    }
    const focused = document.activeElement?.closest("#overview-waiting, #overview-access") ? document.activeElement?.textContent : undefined;
    $("overview-waiting").replaceChildren(...waiting);
    $("overview-waiting-block").hidden = waiting.length === 0;
    $("overview-access").replaceChildren(...access);
    if (focused === undefined) return;
    // The same line keeps the keyboard, by its title when its state has changed.
    const rows = [...document.querySelectorAll<HTMLElement>(".overview-row")];
    (rows.find((r) => r.textContent === focused) ?? rows.find((r) => focused?.startsWith(r.querySelector("strong")?.textContent ?? "\n")))?.focus({ preventScroll: true });
  }

  onRemote((summary) => {
    remote = summary;
    render();
  });
  return async () => {
    render();
    if (!withConnectors) return;
    const mine = ++request;
    const got = await connectorSummary().catch(() => null);
    if (mine !== request) return;
    connectors = got;
    render();
  };
}
