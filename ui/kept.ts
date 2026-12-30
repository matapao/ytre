// A device's home while the computer is away: the apps kept on the device (keep.ts), and nothing else. The worker answers
// with this page in place of the home's own, and it asks for the computer now and then, to go back to that.

import { byId as $, h, icon, putFrames } from "./dom.js";
import { appFrame, tileFor } from "./home.js";
import { icons } from "./icons.js";
import { kept } from "./keeping.js";
import { appIn, viewOf } from "./layout.js";
import { lang, w } from "./words.js";

interface KeptApp {
  id: string;
  name: string;
  icon?: string;
  page: string;
}

let apps: KeptApp[] = [];
let open = "";

/** What the address says: an app, or the apps. */
function route(): void {
  const view = viewOf(location.hash);
  const app = view.kind === "panes" ? apps.find((a) => a.id === appIn(view.panes[0] ?? "")) : undefined;
  if (open === (app?.id ?? "")) return;
  open = app?.id ?? "";
  $("kept-home").hidden = !!app;
  $("kept-app").hidden = !app;
  $("kept-name").textContent = app?.name ?? "";
  $("kept-app").querySelector("iframe")?.remove();
  if (app) {
    putFrames(appFrame(app.name, { src: app.page }), (frame) => $("kept-app").append(frame));
  } else void look();
}

/** Any answer of the computer's own is its home's to handle, also one that says this device is no longer known. */
async function look(): Promise<void> {
  if (open || document.hidden) return;
  const limit = new AbortController();
  setTimeout(() => limit.abort(), 10_000); // it is asked again after 15
  try {
    const res = await fetch("/shell/seat", { cache: "no-store", credentials: "same-origin", redirect: "error", signal: limit.signal });
    if ((res.status < 502 || res.status > 504) && !open) location.reload();
  } catch { /* still away */ }
}

async function start(): Promise<void> {
  document.documentElement.lang = lang;
  $("kept-title").textContent = w("keptTitle");
  $("kept-help").textContent = w("keptHelp");
  $("kept-back").replaceChildren(icon(icons.grid), w("stageHome"));
  const retry = $("kept-retry", HTMLButtonElement);
  retry.textContent = w("retry");
  retry.onclick = () => location.reload();
  apps = (await kept<{ apps?: KeptApp[] }>())?.apps ?? [];
  $("kept-apps").replaceChildren(...apps.map((app) => h("li", {},
    h("a", { class: "app-tile", href: "#app=" + encodeURIComponent(app.id) }, tileFor({ ...app, url: app.page }, false),
      h("span", { class: "app-name", text: app.name })))));
  addEventListener("hashchange", route);
  route();
  setInterval(() => void look(), 15_000);
  document.addEventListener("visibilitychange", () => void look());
}

void start();
