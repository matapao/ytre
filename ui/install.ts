// The launcher's window belongs to the browser, and has its icon. Installed, the page is an app of its own there, with
// this one's icon and name, and the launcher opens that one (installers/launcher). A browser installs only at a person's
// click. The installed app opens without the open page, so each window the launcher opens pairs its browser for it.

import { browserAccess, openedByLauncher, text } from "./api.js";
import { rememberBrowser } from "./browser.js";
import { byId as $, h } from "./dom.js";
import { w } from "./words.js";

/** What the browser hands a page it can install (Chromium's). */
interface InstallEvent extends Event {
  prompt(): Promise<{ outcome: string }>;
}

const LATER = "install-later";
let offered: InstallEvent | null = null;
let ready = false;
let named = false;

addEventListener("beforeinstallprompt", (e) => {
  e.preventDefault(); // the browser asks when the person clicks
  offered = e as InstallEvent;
  show();
});
addEventListener("appinstalled", () => {
  offered = null;
  show();
});

function dismissed(): boolean {
  try {
    return localStorage.getItem(LATER) !== null;
  } catch {
    return false;
  }
}

function show(): void {
  if (!ready || !named) return;
  const can = offered !== null;
  $("install").hidden = !can || dismissed();
  $("install-again").hidden = !can;
}

/** Pairs this browser with the session it has, for the installed app to go on with. */
async function pair(): Promise<void> {
  const started = await browserAccess({ op: "start" });
  await browserAccess({ op: "approve", code: text(started?.code), window: true });
  const paired = await browserAccess({ op: "poll", pending: text(started?.pending) });
  if (text(paired?.browser)) rememberBrowser(text(paired?.browser));
}

async function install(): Promise<void> {
  const event = offered;
  if (!event) return;
  for (const id of ["install-error", "install-again-error"]) $(id).hidden = true;
  try {
    await event.prompt();
    offered = null; // an event asks once; the browser sends another when it can
  } catch {
    for (const id of ["install-error", "install-again-error"]) {
      $(id).textContent = w("installFailed");
      $(id).hidden = false;
    }
    return;
  }
  show();
}

/** The first opening asks for the name first, and offers this after that. */
export function nameChosen(): void {
  named = true;
  show();
}

/** Offers it where the launcher opened this window and opens the installed app from then on. */
export function setupInstall(): void {
  if (!openedByLauncher() || !matchMedia("(display-mode: standalone)").matches) return;
  ready = true;
  const button = (primary: boolean) => h("button", { type: "button", class: "button" + (primary ? " primary" : ""), text: w("install"), onclick: () => void install() });
  $("install").append(h("h2", { id: "install-title", text: w("installTitle") }), h("p", { text: w("installAbout") }),
    h("span", { class: "name-field" }, button(true), h("button", { type: "button", class: "button", text: w("installLater"), onclick: () => {
      try { localStorage.setItem(LATER, "1"); } catch { /* It is offered again next time. */ }
      $("install").hidden = true;
    } })), h("p", { class: "error-line", id: "install-error", role: "alert", hidden: true }));
  $("install-again").append(h("div", { class: "name-row" }, h("span", {}, h("strong", { text: w("installTitle") }), h("span", { class: "muted", text: w("installAbout") })),
    h("span", { class: "name-field" }, button(false))), h("p", { class: "error-line", id: "install-again-error", role: "alert", hidden: true }));
  show();
  void pair().catch(() => { /* The launcher opens this window until one is paired. */ });
}
