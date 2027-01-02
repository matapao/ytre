// Pictures and status marks for apps and saved views on the home page.

import { h, initial, type AppIdentity } from "./dom.js";
import { appIn } from "./layout.js";
import { w } from "./words.js";

/** An installed app (shell.AppInfo). */
export interface App extends AppIdentity {
  version?: string;
  build?: string;
  starter?: boolean;
  description?: string;
  icon?: string;
  /** Pictures of it in use and a film of it, as addresses, and at what seconds of the film a phone becomes its controller,
   *  others join and the screen is split. */
  shots?: string[];
  video?: string;
  parts?: { controller?: number; others?: number; split?: number };
  /** How many can use it together, and pictures of a phone on its side with it: as its controller, and with its own view. */
  people?: number;
  controller?: string;
  phone?: string;
  url: string;
  /** On a device that keeps it: where, and the build of its files (keep.ts). */
  keep?: { origin: string; build: string };
  /** What the shell keeps of it: the person's lock, and the app it is a copy of. */
  locked?: boolean;
  maker?: boolean;
  changed?: boolean;
  copyOf?: string;
  /** What waits for the person, works or ended since they last opened it (the person's home only). */
  status?: AppStatus;
}

/** What an app's frame may do: fill the screen, take a gamepad, read how the device is held and moved, play sound, keep
 *  the screen on, copy to the clipboard and share, as it can in a tab of its own. */
const APP_ALLOW = "fullscreen; gamepad; accelerometer; gyroscope; autoplay; screen-wake-lock; clipboard-write; web-share";

/** The frame an app's page shows in, wherever that is. */
export const appFrame = (title: string, attrs: { class?: string; name?: string; src?: string; hidden?: boolean; dataset?: Record<string, string> } = {}): HTMLIFrameElement =>
  h("iframe", { class: "app-frame", title, allow: APP_ALLOW, ...attrs });

interface AppStatus {
  waiting?: number;
  working?: number;
  done?: boolean;
  failed?: boolean;
}

/** An app's status on its tile: one mark, the most pressing first, its words for whoever doesn't see it. */
export function statusOf(app: App): HTMLElement | null {
  const st = app.status;
  if (!st) return null;
  let kind = "";
  let text = "";
  let mark = "";
  if (st.waiting) {
    kind = "waiting";
    text = w("statusWaiting").replace("{n}", String(st.waiting));
    mark = String(st.waiting);
  } else if (st.working) {
    kind = "working";
    text = w("statusWorking");
  } else if (st.failed) {
    kind = "failed";
    text = w("statusFailed");
    mark = "!";
  } else if (st.done) {
    kind = "done";
    text = w("statusDone");
  } else return null;
  return h("span", { class: "app-status " + kind, title: text },
    h("span", { "aria-hidden": "true", text: mark }),
    h("span", { class: "visually-hidden", text: ", " + text }));
}

function hue(s: string): number {
  let n = 0;
  for (const c of s) n = (n * 31 + c.charCodeAt(0)) % 360;
  return n;
}

export function tileFor(app: App): HTMLElement {
  const letter = h("span", { class: "app-letter", text: initial(app.name || app.id) });
  const art = h("span", { class: "app-art", "aria-hidden": "true" }, letter);
  if (app.icon) {
    const img = h("img", { src: app.icon, alt: "", width: 64, height: 64, loading: "lazy", draggable: "false" });
    img.addEventListener("load", () => art.classList.add("has-image"));
    img.addEventListener("error", () => img.remove());
    art.prepend(img);
  }
  return art;
}

/** A tile's picture of apps saved together: each one's icon, or its letter on its colour. */
export function savedArt(panes: readonly string[], apps: ReadonlyMap<string, App>): HTMLElement {
  return h("span", { class: "app-art view-art", "aria-hidden": "true" },
    panes.map((key) => {
      const id = appIn(key), app = apps.get(id);
      const mini = h("span", { class: "view-mini", text: initial(app?.name || id) });
      mini.style.setProperty("--hue", String(hue(id)));
      if (app?.icon) {
        const img = h("img", { src: app.icon, alt: "", loading: "lazy", draggable: "false" });
        img.addEventListener("error", () => img.remove());
        mini.append(img);
      }
      return mini;
    }));
}
