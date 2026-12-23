// The launcher's window belongs to the browser, and has its icon. Installed, the page is an app of its own there, with
// this one's icon and name, and the launcher opens that one (installers/launcher). A browser installs only at a person's
// click. The installed app opens without the open page, so its browser is paired, and anew in each window the launcher
// opens: only once it is installed, as the pairing's key stays in the browser.

import { browserAccess, openedByLauncher, text } from "./api.js";
import { rememberBrowser } from "./browser.js";
import { byId as $, h } from "./dom.js";
import { w } from "./words.js";

/** What the browser hands a page it can install (Chromium's). */
interface InstallEvent extends Event {
  prompt(): Promise<{ outcome: string }>;
}

const LATER = "install-later";
const INSTALLED = "installed";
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
  if (ready) keepPaired();
});

function stored(name: string): boolean {
  try {
    return localStorage.getItem(name) !== null;
  } catch {
    return false;
  }
}

function store(name: string): void {
  try {
    localStorage.setItem(name, "1");
  } catch { /* It is asked or done again next time. */ }
}

function show(): void {
  if (!ready || !named) return;
  const can = offered !== null;
  $("install").hidden = !can || stored(LATER);
  $("install-again").hidden = !can;
}

let pairing: Promise<void> | null = null;

/** Pairs this browser with the session it has, for the installed app to go on with. Once in this page: another pairing
 *  takes the place of the one the app may be signing in with. */
function pair(): Promise<void> {
  return pairing ??= (async () => {
    const started = await browserAccess({ op: "start" });
    await browserAccess({ op: "approve", code: text(started?.code), window: true });
    const paired = await browserAccess({ op: "poll", pending: text(started?.pending) });
    if (!text(paired?.browser)) throw new Error("not paired");
    rememberBrowser(text(paired?.browser));
  })().catch((err: unknown) => {
    pairing = null;
    throw err;
  });
}

function keepPaired(): void {
  store(INSTALLED);
  void pair().catch(() => { /* The launcher opens this window until one is paired. */ });
}

/** Ends what pair did. */
async function unpair(): Promise<void> {
  pairing = null;
  rememberBrowser("");
  await browserAccess({ op: "start", window: true });
}

async function install(): Promise<void> {
  const event = offered;
  if (!event) return;
  for (const id of ["install-error", "install-again-error"]) $(id).hidden = true;
  try {
    await pair().catch(() => { /* Tried again once it is installed. */ }); // the browser opens the app at once
    const { outcome } = await event.prompt();
    if (outcome === "accepted") store(INSTALLED);
    else void unpair().catch(() => { /* The next pairing takes its place. */ });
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
      store(LATER);
      $("install").hidden = true;
    } })), h("p", { class: "error-line", id: "install-error", role: "alert", hidden: true }));
  $("install-again").append(h("div", { class: "name-row" }, h("span", {}, h("strong", { text: w("installTitle") }), h("span", { class: "muted", text: w("installAbout") })),
    h("span", { class: "name-field" }, button(false))), h("p", { class: "error-line", id: "install-again-error", role: "alert", hidden: true }));
  show();
  if (stored(INSTALLED)) keepPaired();
}
