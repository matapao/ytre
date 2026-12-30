// What the page shows, as its address says it: the icons (with the chat open
// over them, or not), one app, an app's editor, the settings, or apps side by
// side (split.ts). Every view is an address (its fragment), so the browser's
// Back, Forward, bookmarks, new tabs and windows work on it; nothing here
// touches the DOM.

import { checkedSizes, isLayout, MAX_PANES, type How } from "./split.js";

/** The shell's start pane for a new app. It has no app ID or saved view. */
export const CREATOR = ":create";

/** WebViews are never app IDs. A temporary ID starts with t and belongs to one tab. */
const WEBVIEW = ":view=";
export const viewKey = (id: string): string => WEBVIEW + id;
export const isWebView = (key: string): boolean => /^:view=t?[a-f0-9]{32}$/.test(key);

const MAKE = ":make=";
export const makeKey = (app: string): string => MAKE + app;
/** The app a pane makes, or "" when it is no editor. */
export const makeOf = (key: string): string => (key.startsWith(MAKE) ? key.slice(MAKE.length) : "");

/** An app can be open several times: the second is app.2. */
const AGAIN = /\.([2-9])$/;
/** The app a pane shows or makes. */
export const appIn = (key: string): string => makeOf(key) || key.replace(AGAIN, "");
/** What a pane is called, from its app's name. */
export const paneName = (key: string, name: string): string => {
  const [, time] = AGAIN.exec(key) ?? [];
  return time ? name + " " + time : name;
};
/** The key of one more pane with app, beside those there are. */
export function paneFor(app: string, panes: readonly string[]): string {
  let key = app;
  for (let i = 2; panes.includes(key); i++) key = app + "." + i;
  return key;
}

const validID = (id: string): boolean => id !== "shell" && /^[a-z0-9][a-z0-9-]{0,62}$/.test(id);

/** How many fields an address has. Older browsers have no size for them. */
const count = (params: URLSearchParams): number => [...params].length;

/** The page an app's invitation opens (names.ts), in one installation. The app must also
 * be available to the paired device. Check its exact origin at launch. */
export function invitedPage(hash: string): { app: string; page: URL } | undefined {
  if (!hash.startsWith("#webapps.open=") || hash.length > 8192) return;
  const params = new URLSearchParams(hash.slice(1));
  const raw = params.get("webapps.open");
  if (!raw || params.getAll("webapps.open").length !== 1) return;
  let page: URL;
  try { page = new URL(raw); } catch { return; }
  const app = /^\/apps\/([^/]+)\//.exec(page.pathname)?.[1];
  if (!app || !validID(app) || page.protocol !== "https:" || page.username || page.password || page.hash ||
      !/^a[a-z2-7]{26}\./.test(page.hostname)) return;
  params.delete("webapps.open");
  // An invitation, which the page host's page has used or, one of an earlier build, passed on as it was.
  for (const key of ["n", "k", "h", "c"]) params.delete(key);
  const fragment = params.get("webapps.fragment");
  if (!fragment || count(params) !== 1) return;
  const fields = new URLSearchParams(fragment);
  if (fields.has("token") || fields.has("launch")) return;
  page.hash = fragment;
  return { app, page };
}

/** The pages of the settings. They open on the first. */
export const SETTINGS = ["overview", "devices", "connectors", "approvals", "activity", "general"] as const;

export type View =
  /** The icons; chat: with the chat open over them. */
  | { kind: "home"; chat?: boolean }
  | { kind: "settings"; page: (typeof SETTINGS)[number] }
  /** One pane or more, each an app (paneFor), an editor (makeKey), or CREATOR. */
  | How & { kind: "panes"; panes: string[] };

/** The view an address's fragment names. */
export function viewOf(hash: string): View {
  const fragment = hash.replace(/^#/, "");
  const home: View = { kind: "home" };
  // URLSearchParams silently skips empty fields and an initial "?". Match views.go.
  if (fragment.length > 1006 || /^[?&]|&&|&$/.test(fragment)) return home;
  const params = new URLSearchParams(fragment);
  if (count(params) === 1) {
    if (params.get("create") === "") return { kind: "panes", layout: "cols", panes: [CREATOR], sizes: [100] };
    const doc = viewKey(params.get("view") ?? "");
    if (isWebView(doc)) return { kind: "panes", layout: "cols", panes: [doc], sizes: [100] };
    if (params.has("settings")) return { kind: "settings", page: SETTINGS.find((p) => p === params.get("settings")) ?? "overview" };
    if (params.has("chat")) return { kind: "home", chat: true };
    const app = params.get("app") ?? "", made = params.get("make") ?? "";
    if (!makeOf(app) && validID(appIn(app)) || validID(made)) return { kind: "panes", layout: "cols", panes: [app || makeKey(made)], sizes: [100] };
  }
  // Creator is local to this tab. Other panes match saved views (views.go).
  const layout = params.get("split");
  const raw = params.get("s");
  if (!isLayout(layout) || !params.has("p") || count(params) !== (raw === null ? 2 : 3)) return home;
  const panes = (params.get("p") ?? "").split(",");
  if (panes.length < 2 || panes.length > MAX_PANES || new Set(panes).size !== panes.length ||
      !panes.every((k) => k === CREATOR || isWebView(k) || validID(appIn(k)))) return home;
  const parts = raw?.split(",") ?? [];
  if (!parts.every((s) => /^\d+(?:\.\d+)?$/.test(s))) return home;
  const sizes = checkedSizes(layout, panes.length, parts.map(Number));
  return sizes ? { kind: "panes", layout, panes, sizes } : home;
}

/** A view's fragment without its #. A single pane uses app=…, make=… or create. */
export function hashOf(v: View): string {
  if (v.kind === "home") return v.chat ? "chat" : "";
  if (v.kind === "settings") return v.page === "overview" ? "settings" : "settings=" + v.page;
  const [only] = v.panes;
  if (v.panes.length === 1 && only !== undefined) {
    if (isWebView(only)) return only.slice(1);
    if (only === CREATOR) return "create";
    if (makeOf(only)) return "make=" + encodeURIComponent(makeOf(only));
    return "app=" + encodeURIComponent(only);
  }
  const p = new URLSearchParams({ split: v.layout, p: v.panes.join(",") });
  if (v.sizes.length) p.set("s", v.sizes.map((n) => Math.round(n * 10) / 10).join(","));
  return p.toString().replace(/%2C/g, ",").replace(/%3A/g, ":").replace(/%3D/g, "=");
}
