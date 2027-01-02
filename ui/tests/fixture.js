// Loaded in place of the shell module. Run through interface.mjs.
import { checkFrames } from "/frames.js";
// A page that an invitation opened loses its query, and is loaded again here.
const [locale, role] = (sessionStorage.getItem("fixture") ?? location.search.slice(1)).split("&");
// Keep load pending until both cross-origin renderers have finished. The
// parent's virtual clock can otherwise advance past their messages.
const loading = role === "work" ? new Image() : null;
if (loading) loading.src = "/work-pending";
const invited = role === "invited" || role === "invited-pwa";
const standalone = role === "pwa" || role === "seat-pwa" || role === "invited-pwa" || role === "desktop";
if (standalone) Object.defineProperty(navigator, "standalone", { value: true });
// Apple's browser on a phone, in a tab and on its home screen, and on the computer itself. The rest are as Chrome.
if (role === undefined || role === "seat" || role === "seat-pwa") Object.defineProperty(navigator, "vendor", { value: "Apple Computer, Inc." });
const rawJSON = JSON.rawJSON;
if (role === "legacy") {
  const parse = JSON.parse;
  JSON.parse = (s, reviver) => parse(s, reviver && ((key, value) => reviver(key, value)));
  delete JSON.rawJSON;
  // As in a browser without popovers: a button's press opens nothing by itself, and no style of the browser's hides one.
  for (const name of ["showPopover", "hidePopover", "togglePopover"]) delete HTMLElement.prototype[name];
  addEventListener("click", (event) => { if (event.target.closest?.("[popovertarget]")) event.preventDefault(); }, true);
  const open = new CSSStyleSheet();
  open.replaceSync("[popover].open { display: block }");
  document.adoptedStyleSheets = [open];
  for (const name of ["toSorted", "toReversed", "toSpliced", "with"]) delete Array.prototype[name];
  delete URLSearchParams.prototype.size;
}
// Chosen on the page before, in a browser that speaks another language.
if (role === "mobile") sessionStorage.setItem("webapps-shell-language", locale);
Object.defineProperty(navigator, "languages", { value: [role === "mobile" ? "en" : locale] });
const { w, lang, product, program } = await import("/shell/js/words.js");
const { qrImage } = await import("/shell/js/qr.js");
const { showDeviceCode } = await import("/shell/js/remote.js");
const { setupBoxes } = await import("/shell/js/cards.js");
const { showConnectors } = await import("/shell/js/connectors.js");
const { appLabel, cardApp, fullTime, timeEl } = await import("/shell/js/dom.js");
// An app's id shows only where its name alone could be another app's.
for (const [name, id, want] of [["Steeper", "steeper", "Steeper"], ["Tea  timer", "tea-timer", "Tea  timer"], ["Steeper", "x", "Steeper (x)"],
  ["St\u0435eper", "steeper", "St\u0435eper (steeper)"], ["", "steeper", "steeper"]]) {
  if (appLabel({ id, name }) !== want) throw new Error("app label of " + name + " and " + id);
}
// An approval card takes no name but the id's own: not another alphabet, another direction or another app.
for (const [name, id, want] of [["Note taker", "note-taker", "Note taker"], ["St\u0435eper", "steeper", "steeper"],
  ["\u202eNotes", "notes", "notes"], ["Notes \u2192 Mail", "evil", "evil"], [undefined, "gone", "gone"],
  ...[product, w("chat"), w("creator")].map((own) => [own, own.toLowerCase(), own.toLowerCase() + " (" + w("kindApp") + ")"])]) {
  if (cardApp(id, name) !== want) throw new Error("card's app of " + name + " and " + id);
}
// Whether an element of root names text whole, alone or among others listed with " · " or ", ".
const labelled = (root, text) => [...root.querySelectorAll("*")].some((e) => !e.childElementCount &&
  e.textContent.split(/ · |, /).some((part) => part.trim() === text));
const { openAdd } = await import("/shell/js/catalogue.js");
const { editorKey } = await import("/shell/js/editor.js");
const { openStorage } = await import("/shell/js/storage.js");
const { openChoices, showApprovals } = await import("/shell/js/choices.js");
const { Conversation, conversationDom, holdInConversations } = await import("/shell/js/chat.js");
const { actionFields } = await import("/shell/js/work.js");
const query = (selector) => document.querySelector(selector);
function check(ok, why) {
  if (!ok) throw new Error(why);
  checkFrames();
}

// A request is decided only once it has been there for half a second. The page's clock moves on instead of waiting.
const clock = performance.now.bind(performance);
let read = 0;
performance.now = () => clock() + read;
const afterReading = () => { read += 1000; };

// Wait on queued browser tasks, never on elapsed time.
function nextTask() {
  return new Promise((done) => {
    const { port1, port2 } = new MessageChannel();
    port1.onmessage = () => { port1.close(); port2.close(); done(); };
    port2.postMessage(1);
  });
}

// The next frame, or a file that is read, comes in the browser's own time. Queued tasks keep the page busy until then, or its virtual clock would run out.
async function browser(work) {
  let done = false;
  void work.then(() => { done = true; });
  while (!done) await nextTask();
}

async function until(condition, why) {
  for (let i = 0; i < 100; i++) {
    if (condition()) return check(true);
    await nextTask();
  }
  throw new Error(why);
}

// The shell queues the frame, but the loopback server supplies its document.
// The browser can finish all the queued tasks before the response arrives.
async function loadedApp(why) {
  await until(() => query("#stage .app-frame"), why);
  const frame = query("#stage .app-frame");
  if (frame.contentDocument?.title !== "fixture" || frame.contentDocument.readyState !== "complete") {
    await new Promise(resolve => frame.addEventListener("load", resolve, { once: true }));
  }
  check(frame.isConnected && frame.contentDocument?.title === "fixture", why);
  return frame;
}

// Going back in the history is done by the browser's own process, in its own time: no number of queued tasks waits for it.
async function wentBack(leave) {
  const went = new Promise((done) => window.addEventListener("popstate", done, { once: true }));
  leave();
  await went;
}
const closeAssistant = () => wentBack(() => query("#chat-close").click());

const shows = (selector) => !!query(selector)?.getClientRects().length;
const json = (x, status = 200) => Response.json(x, { status });
const seat = role === "seat" || role === "seat-pwa" || invited;
const profile = "0123456789abcdef0123456789abcdef";
const prefix = "webapps-shell-" + (role === "legacy" || seat ? "" : profile + "-");
const channels = [];
window.BroadcastChannel = class extends BroadcastChannel {
  constructor(name) { super(name); channels.push(name); }
};
let edit = false;
let pageBuild; // of the page the shell serves
let offlineApp = role === "seat-pwa";
let awayApp = false;
let answeredApp; // how the computer answers for an app instead, if it does
const app = (id, installation) => ({ id, installation, build: "original", name: id.toUpperCase(), url: "/frame?" + installation });
let apps = [app("a", "first"), app("b", "second")];
if (role === "seat-pwa") apps[1].url = location.origin + "/.webapps/open/b";
// ytre as it is first opened: no app, no Creator and no agent.
const fresh = role === "fresh";
if (fresh) apps = [];
let parts = fresh ? { creator: false, agents: [] } : { creator: true, agents: ["claude-code", "codex"] };
let refusing;
let replaced = false;
const working = { error: "a turn of the app already works in that folder" };
const refusedSaves = [423, 409];
let missing = false;
let siteAway = false;
let kept; // what the shell says of the folder an app is kept in
let programs = {};
let listAway = role === "desktop"; // the computer doesn't answer yet
let lost = ""; // what is asked for here gets no answer, and nothing says so
let views = [];
const requests = [];
const body = (path, method = "POST") => requests.find((r) => r.path === path && r.method === method)?.body;
let push;
const events = new ReadableStream({ start(c) {
  push = (data) => c.enqueue(new TextEncoder().encode("data: " + JSON.stringify(data) + "\n\n"));
} });
let offer;
let setting;
let discovery = {};
let sources = [];
let cards = [];
let deciding;
let savingDevice;
let granting;
let switchingHub;
let directCert;
let directLink;
let renaming;
let deleting;
let delayedAnswers;
let stopping;
const older = Promise.withResolvers();
const inFiveMinutes = () => new Date(Date.now() + 300000).toISOString();
let reaches = ["fixture.invalid"];
const storagePath = "/shell/apps/a/storage";
const choicesPath = "/shell/apps/a/choices";
const asking = { out: false, in: false }, bySending = { out: false, in: true }, free = { out: true, in: true };
let chosen = { id: "a", name: "A", inApp: false, sources: [
  { key: "own", own: true, ...asking, tools: [{ key: "look", name: "Look", description: "Shows the list.", effect: "read", ...asking, suggested: free },
    { key: "wipe", name: "Wipe", effect: "destructive write", ...asking, suggested: bySending }] },
  { key: "mail", name: "Mail", own: false, out: true, in: false, tools: [] }] };
let standing = [{ id: "r-1", box: "outbox", decision: "allow", node: "mail_send", service: "Mail", effect: "write" },
  { id: "r-2", box: "inbox", decision: "allow", node: "deploy_app", caller: "chat:c", owner: "b", service: "Claude", summary: "B" }];
let choicesRefused = false;
window.fetch = async (path, { method, body, headers, signal } = {}) => {
  requests.push({ path, method, headers, signal, body: typeof body === "string" ? JSON.parse(body) : body });
  if (seat && method === "HEAD") {
    check(!headers?.Authorization && signal && path.startsWith(location.origin + "/"), "unsafe app connection check, or one without a limit");
    if (offlineApp) throw new TypeError("connection failed");
    if (awayApp) return new Response("", { status: 503 }); // a gateway, for a computer that is away
    return answeredApp ?? new Response(null, { status: 204 });
  }
  if (path.startsWith("/shell/setup?")) return json({}, 404); // this computer's network is its system's
  if (lost && path.startsWith(lost)) return new Promise((_, fail) => signal?.addEventListener("abort", () => fail(new DOMException("aborted", "AbortError"))));
  switch (path) {
    case "/shell/browser": {
      const data = JSON.parse(body);
      check(method === "POST" && headers["X-WebApps-Browser"] === "1", "missing browser guard");
      if (data.op === "resume") return json({}, 401);
      if (data.op === "start") return json({ pending: "private", code: "00001234" });
      if (data.op === "poll") {
        check(data.pending === "private" && query("#browser-code")?.textContent === "0000 1234", "wrong challenge");
        return json({ ticket: "single", browser: "remembered" });
      }
      check(headers.Authorization === "Bearer fixture", "missing pairing authority");
      if (data.op === "approve" && data.code !== "00001234") return json({}, 401);
      return json({ ok: true });
    }
    case "/shell/public": return json({}, 404);
    case "/llms.txt": return new Response("What it needs.");
    case "/shell/launch":
      check(headers.Authorization === "Bearer single", "wrong launch ticket");
      return json({ token: "fixture" });
    case "/shell/seat":
      if (seat) return json({ seat: "device", token: "fixture", edit });
      if (role === "legacy") return new Response(null, { status: 404 });
      if (role === "offline") throw new Error("offline");
      return new Response(null, { status: 204, headers: { "X-WebApps-Profile": profile } });
    case "/shell/webviews": return json({ views: [] });
    case "/shell/apps":
    case "/shell/apps?status":
      return listAway ? json({ error: "starting" }, 503) : json(seat ? { apps, edit, page: pageBuild } : { apps, parts, page: pageBuild });
    case "/shell/parts": {
      if (refusing) return json({ error: refusing }, 409);
      if (missing) return json({ error: "Codex wasn't found on this computer" }, 404);
      const { creator = parts.creator, agents = {}, paths = {} } = JSON.parse(body);
      if (Object.values(paths).some((p) => !p.startsWith("/"))) return json({ error: "give the full path of its program" }, 400);
      programs = { ...programs, ...paths };
      parts = { creator, agents: [...parts.agents.filter((name) => !(name in agents)), ...Object.keys(agents).filter((name) => agents[name])] };
      return json(parts);
    }
    case "/shell/apps/c": return deleting.promise;
    case "/shell/turns": return json({ turns: [] });
    case "/shell/turns/answer":
      if (delayedAnswers) await delayedAnswers.promise;
      return new Response(null, { status: 204 });
    case "/shell/turns/stop": return stopping.promise;
    case "/shell/name": return method === "PUT" ? renaming?.promise ?? json({ name: "New", error: "icon failed" }) : json({ name: "Fixture", named: seat || fresh });
    case "/shell/runtimes": return json(fresh ? { runtimes: [
      { runtime: "claude-code", name: "Claude Code", program: "/opt/claude/claude", found: true, on: parts.agents.includes("claude-code") },
      { runtime: "codex", name: "Codex", program: programs.codex ?? "", found: !!programs.codex, on: parts.agents.includes("codex") },
    ], available: parts.agents.includes("claude-code") } : { runtimes: [
      { runtime: "codex", name: "Codex", program: "/opt/codex/missing", found: false, on: true },
    ], available: false });
    case "/shell/activity": return json({ items: [
      { at: "2026-01-01", kind: "app", text: "first", what: "installed", with: ["Notes 1.0", "a file"] },
      { at: "2026-01-01T12:00", kind: "decision", text: "declined", what: "requestDeclined", with: ["mail_send", "the turn (stopped)"] },
      { at: "2026-01-01T11:00", kind: "decision", text: "approved", what: "requestApproved", with: ["mail_read", "rule r-3"] },
      { at: "2026-01-01T10:00", kind: "decision", text: "declined", what: "changeDeclined", with: ["Claude", "Notes", "approver"] },
      { at: "2026-01-02", kind: "turn", text: "second" },
    ] });
    case "/shell/apps/b/lock": return replaced ? json({ error: "the app was replaced, reload it" }, 409) : json(working, 423);
    case "/shell/apps/b/package": return new Response(new ReadableStream({ pull(c) { c.error(new TypeError("network error")); } })); // cut off
    case storagePath: if (method === "PUT" && JSON.parse(body).folder === "/gone") return json({ error: "there's no folder at /gone" }, 400);
      if (method === "PUT" && JSON.parse(body).folder === "/busy") return json(working, 423);
      return json({ folder: "/current", last: kept, kept: [
      { name: "legacy", here: true, foreign: true, appName: "Old app", at: "2026-01-01" },
      { name: "local", here: true, at: "2026-01-02" },
    ] });
    case "/shell/choices": return json({ apps: [chosen] });
    case "/rules": return json(standing);
    case "/rules/r-1": case "/rules/r-2": standing = standing.filter(({ id }) => !path.endsWith(id)); return json({});
    case choicesPath:
      if (method === "PUT") {
        if (choicesRefused) return json({ error: "refused" }, 409);
        const { inApp = chosen.inApp, suggested, key, all, ...flow } = JSON.parse(body);
        chosen = { ...chosen, inApp, sources: chosen.sources.map((s) => ({ ...s, ...all || s.key === key ? flow : {},
          tools: s.tools.map((t) => suggested && t.suggested ? { ...t, ...t.suggested } : all || [s.key, t.key].includes(key) ? { ...t, ...flow } : t) })) };
      }
      return json(chosen);
    case storagePath + "/review": return json({ name: "Old app", reaches, digest: "reviewed" });
    case storagePath + "/back": return kept ? json({ error: "not all of it is in the folder yet" }, 409) : json({ revision: "new", id: "copy" });
    case "/shell/apps/b/source?path=index.html": return json({ fingerprint: "starter", paths: ["index.html", "app.json"], text: "<body>\r\n</body>\r\n" });
    case "/shell/apps/b/source": return json({ error: "refused" }, refusedSaves.shift());
    case "/shell/apps/a/revisions": return json({ revisions: [
      { hash: "new", message: "latest" }, { hash: "hand", message: "Creator" }, { hash: "asked", message: "Assistant: a chart" },
      { hash: "outside", message: "Before deployment" }, { hash: "old", message: "older" },
    ] });
    case "/shell/apps/a/revisions/old": return older.promise;
    case "/shell/apps/a/revisions/new": return json({ files: [] });
    case "/shell/views":
      if (method === "POST") views = [{ ...JSON.parse(body), id: "v" }];
      return json({ views });
    case "/shell/views/v":
      if (method === "DELETE") views = [];
      return json({});
    case "/shell/remote/events": return new Response(events);
    case "/shell/remote": return switchingHub.promise;
    case "/shell/remote/devices/d": return savingDevice?.promise ?? json({});
    case "/shell/remote/devices/d/approve": return json({ error: "refused" }, 409);
    case "/shell/remote/devices/phone/approve": return json({ error: "not its code" }, 403);
    case "/shell/remote/code": {
      const scope = JSON.parse(body);
      const links = [{ way: "relay", link: "fixture"}];
      if (directLink) links.push({ way: "direct", link: directLink });
      return json({ scope, until: inFiveMinutes(), root: scope.all ? "ab1290ef".repeat(8) : undefined, code: "demo", links, directCert,
        directRoot: directCert && "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" });
    }
    case "/shell/remote/assistants": return json({ id: "fallback", url: "https://example.invalid/legacy" });
    case "/shell/remote/assistants/kept/apps": return granting.promise;
    case "/shell/connectors/_you/cars/rename":
      sources = [{ ...sources[0], title: JSON.parse(body).title, revision: 2 }];
      return json(sources[0]);
    case "/shell/connectors":
      if (method === "POST") {
        const { title, source, url } = JSON.parse(body);
        if (url) return url.includes("refused") ? json({ error: "refused" }, 400) : json({});
        if (source.includes("key")) return json({ error: "no keys" }, 400);
        sources = [{ app: "_you", id: "cars", title: title || "example.invalid", source, enabled: true, kind: "http", revision: 1, tools: [], headers: [] }];
        return json(sources[0]);
      }
      return json({ apps: apps.map((a) => ({ ...a, own: [], uses: [], services: [], reaches: [] })), connectors: [
      { app: "_you", id: "demo", enabled: true, kind: "mcp", revision: 4, tools: [], headers: [], grant: "code", ...discovery }, ...sources,
    ] });
    case "/shell/connectors/_you/demo/rediscover":
      discovery = { discovering: true };
      return json({});
    case "/shell/connectors/_you/demo/disable": return setting.promise;
    case "/shell/connectors/_you/demo/signin":
      discovery = { signingIn: true };
      return json({ url: "https://fixture.invalid/signin" });
    case "/shell/offers": case "/shell/offers?name=chosen": return offer.promise;
    case "/shell/offers/current": return json({ error: "conflict" }, 409);
    case "/shell/offers/busy": return json(working, 423);
    case "/shell/catalogue": return siteAway ? json({ error: "the catalogue could not be reached" }, 502) : json(null);
    case "/boxes": return cards ? json(cards) : json({ error: "offline" }, 503);
    case "/boxes/inbox/approve": return deciding.promise;
    case "/shell/held/change/changes": return json({ files: [
      { path: "index.html", status: "changed", size: 9, before: "old\nkept\n", after: "new\u200b\nkept\n" }, { path: "b.png", status: "added", size: 2, binary: true }] });
    case "/shell/held/make/changes": return json({ error: "refused" }, 409);
    default: {
      const [, id, decision] = /^\/boxes\/(\w+)\/(approve|reject|always)$/.exec(path) ?? [];
      return json(id ? { id, status: decision === "reject" ? "rejected" : "approved" } : {});
    }
  }
};

async function hubSwitch() {
  const on = query("#remote-on"), status = query("#remote-status"), error = query("#remote-error");
  const menu = () => query('#remote-menu [data-key="on"]');
  const changes = () => requests.filter(r => r.path === "/shell/remote" && r.method === "PUT").map(r => r.body.on);
  const ready = { direct: false, joined: false, canJoin: true };
  push({ direct: false, joined: false });
  await until(() => on.disabled && status.textContent === w("remoteNotJoined"), "missing unconfigured hub hint");
  check(!status.textContent.includes(program), "settings required a command");
  push(ready);
  const about = () => query("#remote-about-hub").textContent;
  await until(() => !on.disabled && status.textContent === w("hubWhat"), "hub switch unavailable");
  check(!query("#remote-master").hidden && query("#remote-on-label").textContent === w("hubName") &&
    !query("#remote-about").hidden && about().includes(w("hubSealed")), "missing privacy information before joining");
  switchingHub = Promise.withResolvers();
  on.click();
  push({ ...ready, direct: true });
  await until(() => query("#remote-direct").checked, "missing update during enrollment");
  on.click();
  check(on.disabled && on.checked && status.textContent === w("remoteJoining") && changes().length === 1,
    "state update permitted a duplicate join");
  switchingHub.resolve(json({ error: "private connection detail" }, 502));
  await until(() => !on.disabled && !on.checked, "could not retry enrollment");
  check(!error.hidden && error.textContent === w("remoteHubFailed"), "missing safe hub error");
  switchingHub = Promise.withResolvers();
  on.click();
  const joined = { direct: true, joined: true };
  push({ ...joined, on: true, connected: true });
  await until(() => menu(), "joined hub missing from menu");
  menu().click();
  check(on.disabled && menu().disabled && changes().length === 2, "menu bypassed pending switch");
  switchingHub.resolve(new Response(null, { status: 204 }));
  await until(() => !on.disabled && status.textContent === w("hubWhat") && about().includes(w("hubFingerprint")), "hub retry failed");
  check(error.hidden && on.checked && menu().checked, "hub did not reflect successful enrollment");
  switchingHub = Promise.withResolvers();
  menu().click();
  check(on.disabled && !on.checked && status.textContent === w("remoteDisconnecting"), "disconnect not reflected");
  push({ ...joined, on: false });
  switchingHub.resolve(new Response(null, { status: 204 }));
  await until(() => !on.disabled && !on.checked && status.textContent === w("hubWhat"), "hub did not turn off");
  check(changes().join() === "true,true,false" && query("#remote-direct").checked, "unexpected switch changes");

  push({ ...ready, reconnect: "updated" });
  await until(() => status.textContent === w("remoteReconnect") && menu(), "missing hub update");
  const confirm = window.confirm;
  let message;
  window.confirm = text => { message = text; return false; };
  menu().click();
  check(message === w("remoteReconnectAsk") && !on.checked && !menu().checked && changes().length === 3,
    "cancelled hub update changed remote access");
  window.confirm = () => true;
  switchingHub = Promise.withResolvers();
  on.click();
  window.confirm = confirm;
  check(on.disabled && requests.at(-1).body.reconnect === "updated", "missing confirmation for this hub update");
  push({ ...joined, on: true, connected: true, wrappedRelay: true });
  switchingHub.resolve(new Response(null, { status: 204 }));
  await until(() => about().includes(w("hubWrapped")) && status.textContent === w("hubWhat") && !on.disabled, "hub did not reconnect");
}

async function device() {
  const state = (ids, revision, approved = true) => ({
    apps, devices: [{ id: "d", label: "Device", direct: true, apps: ids, revision, approved }],
    direct: true, joined: true, on: true, ai: true,
    assistants: [{ id: "chat", label: "Chat", version: revision, asked: true }],
  });
  push(state(["a", "b"], 1));
  await until(() => query("#remote-devices button"), "no device");
  query("#remote-devices button").click();
  query("#remote-ai .conn-chip").click();
  push(state(["b"], 2));
  await until(() => query("#device-dialog .error-line").textContent === w("scopeChanged"), "picker was stale");
  query("#device-dialog .scope-edit input").click();
  query("#device-dialog .primary").click();
  await until(() => !query("#device-dialog").open, "scope not saved");
  const update = body("/shell/remote/devices/d", "PUT");
  check(update.revision === 2 && update.edit && update.apps.join() === "b", "restored stale access");
  savingDevice = Promise.withResolvers();
  query("#remote-devices button").click();
  const oldSave = query("#device-dialog .primary");
  oldSave.click();
  query("#device-dialog .dialog-actions button").click();
  query("#remote-devices button").click();
  savingDevice.resolve(json({}));
  await until(() => !oldSave.disabled, "save still pending");
  check(query("#device-dialog").open, "old save closed a new device editor");
  query("#device-dialog .dialog-actions button").click();
  query("#remote-ai .primary").click();
  const approval = body("/shell/remote/assistants/chat/approve");
  check(approval.version === 2 && !approval.manage?.length, "stale chat approval draft");
  savingDevice = Promise.withResolvers();
  query("#remote-devices button").click();
  const save = query("#device-dialog .primary");
  save.click();
  push(state(["b"], 3));
  await until(() => !save.isConnected, "missing device refresh before save response");
  savingDevice.resolve(new Response(null, { status: 204 }));
  await until(() => !query("#device-dialog").open, "own device refresh left the editor open");
  await showDeviceCode({ all: false, apps: ["a"] });
  const pairing = body("/shell/remote/code");
  check(pairing.installations.a === "first" && !pairing.installations.b && !pairing.edit, "stale pairing target");
  check(labelled(query("#device-dialog"), "A"), "selected apps absent at pairing");
  check(!query("#device-dialog").textContent.includes(w("codeRoot")), "no certificate to install");
  await showDeviceCode({ all: true, apps: [] });
  const code = query("#device-dialog").textContent;
  check([w("scopeAll"), w("deviceRelaySealed"), w("deviceNoEdit")].every((s) => code.includes(s)), "incomplete QR scope");
  check(code.includes(w("codeRoot")) && code.includes("AB12 90EF ".repeat(8).trim()), "missing certificate fingerprint");
  closeCode();
  push(state(["b"], 3, false));
  await until(() => query("#remote-menu .asking"), "no quick approval");
  for (const selector of ["#remote-menu .asking", "#remote-devices .waiting"]) {
    const text = query(selector).textContent;
    check([w("deviceDirect"), w("deviceNoEdit")].every((s) => text.includes(s)) && labelled(query(selector), "B"), "approval omitted scope");
  }
  query("#remote-menu .asking input").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", isComposing: true }));
  check(!body("/shell/remote/devices/d/approve"), "submitted an unfinished code");
  query("#remote-menu .asking .primary").click();
  check(body("/shell/remote/devices/d/approve").revision === 3, "unversioned device approval");
  await until(() => query("#remote-error").textContent.includes("refused"), "no approval error");
  push(state(["b"], 4, false));
  await until(() => query("#remote-menu .asking input").dataset.device === "d:4", "no device refresh");
  check(query("#remote-error").textContent.includes("refused"), "device refresh cleared the failed decision");
}

/** Closes the pairing code, before any device has used it. */
function closeCode() {
  const buttons = document.querySelectorAll("#device-dialog .dialog-actions button");
  check(buttons.length === 1 && buttons[0].textContent === w("close"), "a code not used yet looked finished");
  buttons[0].click();
}

// From the code to the approval in the same dialog, whatever the stream brings.
async function pairing() {
  const dialog = query("#device-dialog");
  const asked = { id: "d", label: "Tablet", revision: 4, apps: ["b"], approved: false };
  const phone = (revision, approved = false) => ({ id: "phone", label: "Phone", revision, apps: ["a"], approved });
  const state = (devices, code) => ({ apps, devices, code, direct: true, joined: true, on: true, ai: true });
  const badge = () => query("#to-remote .badge").textContent;
  push(state([asked]));
  await until(() => badge() === "1", "no earlier request");
  await showDeviceCode({ all: false, apps: ["a"] });
  push({ ...state([asked]), direct: false });
  await until(() => !query("#remote-direct").checked, "no earlier state");
  check(dialog.querySelector(".remote-qr"), "a state from before the code ended it");
  push(state([asked], "demo"));
  await until(() => query("#remote-direct").checked, "no live code");
  push(state([asked, phone(1)]));
  await until(() => dialog.querySelector(".remote-confirm"), "the dialog didn't ask for the device's code");
  check(dialog.open && !dialog.querySelector(".remote-qr") && dialog.textContent.includes(w("pairEnter", "Phone")) &&
    labelled(dialog, "A") && !dialog.textContent.includes("Tablet"), "wrong device in the dialog");
  const input = dialog.querySelector(".remote-confirm");
  check(document.activeElement === input && input.dataset.device === "phone:1", "the device's code had no focus");
  input.value = "123 45";
  push(state([{ ...asked, revision: 5 }, phone(1)]));
  await until(() => query('#remote-devices [data-row="d:5"]'), "no refresh while typing");
  check(input.isConnected && input.value === "123 45" && document.activeElement === input &&
    !query('#remote-devices [data-row="phone:1"] input').value, "a refresh disturbed the code being typed");
  dialog.querySelector(".primary").click();
  const error = () => dialog.querySelector(".error-line");
  await until(() => !error().hidden, "a wrong code wasn't reported in the dialog");
  check(error().textContent === w("remoteWrongCode") && dialog.open && !query("#remote-error").textContent.includes(w("remoteWrongCode")) &&
    body("/shell/remote/devices/phone/approve").code === "123 45", "the wrong code was reported elsewhere");
  push(state([asked, phone(2)]));
  await until(() => dialog.querySelector(".remote-confirm").dataset.device === "phone:2", "stale request in the dialog");
  check(!dialog.querySelector(".remote-confirm").value, "a code moved to another request");
  push(state([asked, phone(3, true)]));
  await until(() => dialog.textContent.includes(w("pairAdded", "Phone")), "the dialog didn't say the device is added");
  check(dialog.open && !dialog.querySelector("input"), "an added device was asked for its code");
  dialog.querySelector(".primary").click();
  check(!dialog.open, "the finished dialog stayed open");

  await showDeviceCode({ all: false, apps: ["a"] });
  push(state([asked], "demo"));
  await until(() => !query('#remote-devices [data-row="phone"]'), "no second code");
  push(state([asked], "another"));
  await until(() => dialog.textContent.includes(w("pairOver")), "a dead code stayed on screen");
  check(dialog.open && !dialog.querySelector(".remote-qr, .remote-letters"), "a dead code could be scanned");
  const before = requests.length;
  dialog.querySelector(".primary").click();
  await until(() => dialog.querySelector(".remote-qr"), "no new code");
  check(requests[before].path === "/shell/remote/code" && requests[before].body.apps.join() === "a", "the new code reached other apps");
  push(state([asked, phone(1)]));
  await until(() => dialog.querySelector(".remote-confirm"), "a device was missed before the code was seen live");
  const buttons = dialog.querySelectorAll(".remote-device-actions button");
  buttons[buttons.length - 1].click();
  check(body("/shell/remote/devices/phone", "DELETE").revision === 1, "unversioned refusal");
  push(state([asked]));
  await until(() => !dialog.open, "a refused device stayed in the dialog");
  check(badge() === "1", "the earlier request was lost");
}

async function welcoming() {
  const card = query("#remote-welcome");
  const chips = () => [...card.querySelectorAll(".conn-chip")];
  const apps = [{ id: "a", name: "A", installation: "one" }, { id: "b", name: "B", installation: "two" }];
  const state = (more) => ({ apps, devices: [], welcome: ["a"], direct: true, directTLS: true, ...more });
  push(state());
  await until(() => chips().length === 2, "no choice of the apps that let devices in");
  check(chips().map((c) => c.getAttribute("aria-pressed")).join() === "true,false" && card.textContent.includes(w("welcomeHelp")), "wrong apps let devices in");
  chips()[1].click();
  let sent = body("/shell/remote/welcome/b", "PUT");
  check(sent.on === true && sent.installation === "two", "the app wasn't switched on");
  chips()[0].click();
  sent = body("/shell/remote/welcome/a", "PUT");
  check(sent.on === false && sent.installation === "one", "the app wasn't switched off");
  await showDeviceCode({ all: false, apps: ["a"] });
  const visitor = { id: "v", label: "Scanned device 1", revision: 1, apps: ["a"], approved: true, direct: true, welcomed: true };
  push(state({ devices: [visitor], code: "demo" }));
  await until(() => query('#remote-devices [data-row="v"]'), "a device let in isn't listed");
  push(state({ devices: [visitor, { ...visitor, id: "v2" }] }));
  await until(() => query('#remote-devices [data-row="v2"]'), "a second device let in isn't listed");
  check(!query("#device-dialog").textContent.includes("Scanned device"), "a device let in took the pairing code's place");
  const row = query('#remote-devices [data-row="v"]');
  check(row.textContent.includes(w("welcomed")) && row.querySelectorAll("button").length === 1, "a device let in offers more than Forget");
  query("#device-dialog").close();
  // On the computer's own network it takes neither direct access nor the hub.
  push(state({ direct: false, devices: [{ ...visitor, scanned: true }] }));
  await until(() => query('#remote-devices [data-row="v"]').textContent.includes(w("deviceScanned")), "a device on this network isn't said to be");
  check(!card.hidden, "not offered with direct access off");
  push(state({ apps: [] }));
  await until(() => card.hidden, "offered with no apps");
}

async function directPairing() {
  const status = () => query("#remote-direct-status").textContent;
  const dialog = query("#device-dialog");
  const scope = { all: true, apps: [] };
  const about = (way) => query("#remote-about-" + way).textContent;
  check(status() === w("directPlain") && about("direct").includes(w("directLegacy")),
    "missing legacy warning");
  directLink = "http://127.0.0.1/pair";
  await showDeviceCode(scope);
  check(dialog.textContent.includes(w("deviceDirect")) && !dialog.querySelector(".remote-code button"), "legacy device needs no certificate");
  closeCode();
  push({ direct: false, directTLS: false, joined: true });
  await until(() => status() === w("directWhat") && about("direct").includes(w("directUpgrade")), "missing upgrade warning");
  const confirm = window.confirm;
  let prompt;
  window.confirm = (text) => { prompt = text; return false; };
  query("#remote-direct").click();
  check(prompt === w("directUpgrade") && !query("#remote-direct").checked && !body("/shell/remote/direct", "PUT"),
    "cancelled re-pairing changed direct access");
  window.confirm = () => true;
  query('#remote-menu [data-key="direct"]').click();
  window.confirm = confirm;
  check(body("/shell/remote/direct", "PUT")?.on, "no HTTPS upgrade");
  push({ direct: true, directTLS: true, joined: true, on: true, connected: true, ai: true,
    devices: [{ id: "d", label: "Device", all: true, revision: 1, approved: false }] });
  await until(() => about("direct").includes(w("directOn")), "incorrect HTTPS status");
  check(status() === w("directWhat") && about("hub").includes(w("hubSealed")) && about("hub").includes(w("hubFingerprint")) &&
    query("#remote-menu .asking").textContent.includes(w("deviceRelaySealed")), "incorrect sealed relay status");

  async function refused(why) {
    const error = await showDeviceCode(scope).catch((err) => err.message);
    check(!dialog.open && error === w("directInvalid"), why);
  }
  await refused("silently fell back to HTTP");
  directLink = "https://127.0.0.1/pair";
  await refused("accepted a missing certificate");
  directCert = btoa("abc");
  await showDeviceCode(scope);
  const [relay, direct] = dialog.querySelectorAll(".remote-code");
  check(dialog.textContent.includes(w("deviceDirectTLS")) && direct.querySelector("img").alt === w("pairQR") &&
    direct.querySelector("img").src === qrImage(directLink, "#fff") && relay.querySelector("img").src === qrImage("fixture", "#fff") &&
    direct.textContent.includes(w("directTrust")) && direct.textContent.includes("BA78 16BF") &&
    relay.textContent.includes(w("codeRoot")) && relay.textContent.includes("AB12 90EF") && !relay.querySelector("button"),
    "mixed up the direct and relay certificates");
  const click = HTMLAnchorElement.prototype.click;
  let file;
  HTMLAnchorElement.prototype.click = function () { file = this; };
  dialog.querySelector(".remote-code button").click();
  HTMLAnchorElement.prototype.click = click;
  check(file?.download === product + ".cer" && file.href.startsWith("blob:"), "no local certificate download");
  closeCode();
  directCert = btoa("wrong");
  await refused("accepted a mismatched certificate");
  directCert = undefined;
  directLink = undefined;
  // What a new device may keep is asked where its browser can store it: at any HTTPS address, through any hub.
  const keepAsked = () => {
    query("#remote-add").click();
    [...dialog.querySelectorAll(".scope-choice input")].at(-1).click(); // every app
    const keep = [...dialog.querySelectorAll(".scope-serve")].find(e => e.getAttribute("aria-label") === w("scopeKeep"));
    const asked = !keep.hidden;
    check([...keep.querySelectorAll("input")].every(box => !box.checked), "an app to keep was chosen already");
    dialog.querySelector(".dialog-actions button").click();
    return asked;
  };
  push({ apps, direct: true, ai: true });
  await until(() => !query("#remote-on").checked, "the hub is still on");
  check(!keepAsked(), "offered to keep apps over HTTP");
  const wrapped = { joined: true, on: true, connected: true, wrappedRelay: true, ai: true };
  push({ ...wrapped, apps });
  await until(() => about("hub").includes(w("hubWrapped")), "missing wrapped status");
  check(keepAsked(), "no choice to keep apps through the hub");
  push(wrapped);
  await showDeviceCode({ all: false, apps: ["a"] });
  check(!dialog.querySelector(".remote-letters") && dialog.textContent.includes(w("scanLink")) &&
    dialog.querySelector(".remote-qr button")?.textContent === w("copyPair") &&
    dialog.querySelector(".remote-qr img").alt === w("pairQR") && !dialog.textContent.includes("fixture"),
    "wrapped pairing exposed the link, showed a local code or omitted the copy action");
  closeCode();
  await welcoming();
  push({ direct: true, directTLS: true, joined: true, on: true, connected: true, ai: true });
  await until(() => about("hub").includes(w("hubFingerprint")), "sealed mode did not return");
  await guestPairing();
}

async function guestPairing() {
  const { showGuestCode } = await import("/shell/js/remote.js");
  const first = "a".repeat(32), second = "b".repeat(32), shared = "c".repeat(32);
  const title = "Weekend", detail = "private task detail";
  const original = window.fetch;
  const codes = [];
  let mixed = false, legacy = false;
  window.fetch = async (path, init) => {
    if (path === "/shell/webviews") return json({ views: [first, second, shared].map(id =>
      ({ id, title: id === shared ? "Notes" : title, items: [{ name: "Task", detail }] })) });
    if (path !== "/shell/remote/code") return original(path, init);
    const request = JSON.parse(init.body);
    codes.push(request);
    return json({ scope: { ...request, all: mixed, apps: null, edit: false }, code: "demo", until: inFiveMinutes(),
      links: [{ way: legacy ? "direct" : "relay", link: legacy ? "http://127.0.0.1/pair" : "https://example.invalid/pair" }] });
  };
  const dialog = query("#device-dialog");
  const submit = () => dialog.querySelector(".primary").click();
  try {
    query("#remote-add").click();
    check(!dialog.querySelector("input:checked"), "new device inherited grants");
    const radios = dialog.querySelectorAll('[type="radio"]');
    radios[radios.length - 1].click();
    dialog.querySelector(".scope-edit input").click();
    dialog.querySelector('[value="guest"]').click();
    const select = dialog.querySelector(".scope-guest select");
    await until(() => !select.disabled, "no saved WebViews");
    check(!select.value && select.options[1].text !== select.options[2].text && !dialog.textContent.includes(detail),
      "ambiguous, preselected or overexposed WebView");
    submit();
    check(!codes.length && dialog.querySelector(".error-line").textContent === w("guestPick"), "empty guest choice sent");
    select.value = second;
    submit();
    await until(() => dialog.querySelector("#device-scope"), "guest pairing code missing");
    check(JSON.stringify(codes[0]) === JSON.stringify({ guestView: second }), "guest code included app access");
    check([w("scopeGuest"), title, second.slice(0, 8)].every(s => dialog.textContent.includes(s)) &&
      !dialog.textContent.includes(w("scopeEditHelp")), "guest code omitted its scope");
    closeCode();
    await showGuestCode(shared, "Notes");
    check(codes[1].guestView === shared && dialog.textContent.includes("Notes"), "Share opened another WebView");
    closeCode();
    mixed = true;
    check(await showGuestCode(shared, "Notes").catch(e => e.message) === w("scopeChanged") && !dialog.open, "guest code allowed all apps");
    mixed = false;
    legacy = true;
    check(await showGuestCode(shared, "Notes").catch(e => e.message) === w("guestTLS") && !dialog.open, "guest used plain HTTP");
  } finally {
    window.fetch = original;
  }
  const guest = { id: "guest", label: "Tablet", revision: 1, guestView: second, guestTitle: title };
  const state = { joined: true, on: true, connected: true, ai: true };
  push({ ...state, devices: [{ ...guest, approved: false }] });
  await until(() => query('#remote-devices [data-row="guest:1"]'), "missing guest request");
  for (const where of ["#remote-devices .waiting", "#remote-menu .asking"]) {
    check([w("scopeGuest"), title, second.slice(0, 8)].every(s => query(where).textContent.includes(s)), "guest approval omitted its scope");
  }
  push({ ...state, devices: [{ ...guest, approved: true, revision: 2 }] });
  await until(() => query('#remote-devices [data-row="guest"]'), "missing approved guest");
  const buttons = document.querySelectorAll("#remote-devices button");
  check(buttons.length === 1 && buttons[0].textContent === w("remoteForget") && buttons[0].ariaLabel.includes(title),
    "guest could be upgraded or revoked without identifying the view");
  buttons[0].click();
  check(body("/shell/remote/devices/guest", "DELETE")?.revision === 2, "unversioned guest revocation");
}

async function chatSignIn() {
  const path = "/shell/remote/assistants/connect";
  const label = query("#remote-ai .ai-add input");
  label.value = "Chat";
  label.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", isComposing: true }));
  check(!body(path), "unfinished label opened sign-in");
  label.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
  check(body(path)?.label === "Chat" && !body("/shell/remote/assistants"), "Enter opened a legacy address");
  const first = { id: "first", label: "First chat", version: 2, approved: true, manage: ["a"], create: true };
  const state = { direct: true, joined: true, on: true, ai: true, apps, assistants: [first] };
  const connecting = { url: "https://example.invalid/mcp", code: "123 456", until: new Date(Date.now() + 300000).toISOString() };
  push({ ...state, connecting });
  await until(() => query("#remote-ai .ai-code"), "missing sign-in code");
  check(query("#remote-ai .ai-url").textContent === connecting.url && !query("#remote-ai .ai-add"), "unexpected sign-in address");
  query("#remote-ai [data-connecting] button:last-child").click();
  check(requests.some(r => r.path === path && r.method === "DELETE"), "did not close sign-in");
  push({ ...state, connecting: { ...connecting, until: new Date(0).toISOString() } });
  await until(() => query("#remote-ai .ai-add") && !query("#remote-ai .ai-code"), "expired sign-in still open");
  query("#remote-ai .ai-add input").value = "Second chat";
  query("#remote-ai .ai-add button").click();
  const second = requests.find(r => r.path === path && r.body?.label === "Second chat");
  check(second && !second.body.manage?.length && !second.body.create, "new chat requested existing grants");
  push({ ...state, connecting: { ...connecting, code: "654 321" } });
  await until(() => query("#remote-ai .ai-code")?.textContent === "654 321", "missing second code");
  const accepted = { url: connecting.url, until: connecting.until, signed: true };
  push({ ...state, connecting: accepted });
  await until(() => query("#remote-ai .ai-address strong")?.textContent === w("aiConnectSigned"), "missing code acknowledgement");
  const firstGrant = () => query('#remote-ai [data-row="ai:first"] .conn-chips [aria-pressed=true]');
  check(firstGrant() && !query("#remote-ai .ai-code"), "code acceptance changed an existing chat or kept its code");
  push({ ...state, connecting: accepted, assistants: [first, { id: "second", label: "Second chat", version: 1, approved: true }] });
  const row = () => query('#remote-ai [data-row="ai:second"]');
  await until(row, "new chat missing after sign-in");
  check(firstGrant() && row().querySelectorAll(".conn-chip[aria-pressed=false]").length === apps.length + 2,
    "new chat inherited app, creation or turn rights");
  query("#remote-ai .ai-by-address button").click();
  check(body("/shell/remote/assistants"), "legacy address unavailable");
  await until(() => query("#remote-ai .ai-url")?.textContent === "https://example.invalid/legacy", "legacy address missing");
}

async function connector() {
  setting = Promise.withResolvers();
  const root = query("#connectors");
  await showConnectors(root);
  const retry = () => [...root.querySelectorAll(".conn-actions button")].find((button) => button.textContent === w("retry"));
  check(!retry(), "retry offered without a discovery failure");
  const ended = () => root.textContent.includes(w("connSignInEnded"));
  check(!ended(), "a sign-in that never was has ended");
  for (const [state, want] of [[{ signInError: "ended" }, true], [{ signInError: "ended", signingIn: true }, false], [{ signInError: "ended", signedIn: true }, false]]) {
    discovery = state;
    await showConnectors(root);
    check(ended() === want, "an ended sign-in shown wrongly: " + JSON.stringify(state));
  }
  discovery = { discoveryFailed: true };
  await showConnectors(root);
  check(retry(), "missing discovery retry");
  retry().click();
  check(body("/shell/connectors/_you/demo/rediscover")?.revision === 4, "unversioned discovery retry");
  await until(() => !root.inert && !retry() && root.textContent.includes(w("connFinding")), "retry did not refresh discovery");
  discovery = {};
  const toggle = () => root.querySelector('input[role="switch"]');
  toggle().click();
  toggle().click();
  const changes = requests.filter((r) => r.path.endsWith("/disable"));
  check(changes.length === 1 && changes[0].body.revision === 4, "duplicate or unversioned disable");
  setting.resolve(json({ error: "failed" }, 409));
  await until(() => root.querySelector(".error-line").textContent.includes("failed"), "connector failure hidden");
  check(toggle().checked, "connector falsely shown off");
  await until(() => !root.inert, "connector stayed busy");
  root.querySelector(".conn-chip").click();
  const grant = body("/shell/connectors/_you/demo/apps");
  check(grant.revision === 4 && grant.apps.join() === "a" && grant.installations.a === "first" && !grant.installations.b,
    "connector grant did not identify the selected installation");
  await until(() => !root.inert, "grant stayed busy");
  const open = window.open;
  window.open = () => null;
  try {
    root.querySelector(".conn-actions button").click();
    await until(() => root.querySelector(".conn-actions a")?.href === "https://fixture.invalid/signin", "blocked sign-in has no fallback");
  } finally {
    window.open = open;
  }
}

// The page follows what goes on elsewhere, and takes nothing from the person's hands.
async function connectorsFollow() {
  const root = query("#connectors");
  const says = (...words) => root.textContent.includes(w(...words));
  const button = (word) => [...root.querySelectorAll(".conn-row button")].find((b) => b.textContent === w(word));
  const { setTimeout, open } = window;
  const later = [];
  window.setTimeout = (run, ms, ...args) => ms === 3000 ? -later.push(run) : setTimeout(run, ms, ...args);
  const tick = () => later.splice(0).forEach((run) => run());
  const back = () => window.dispatchEvent(new Event("focus"));
  let opened;
  window.open = (url) => { opened = url; };
  try {
    discovery = { discovering: true };
    location.hash = "settings=connectors";
    await until(() => shows("#conn-name") && says("connFinding"), "no search shown");
    const name = query("#conn-name");
    name.focus();
    name.value = "Half a na";
    tick();
    await until(() => later.length, "stopped following a search");
    discovery = { tools: [{ name: "one" }, { name: "two" }] };
    tick();
    await until(() => says("connTools", "2"), "the tools found aren't shown");
    check(query("#conn-name") === name && name.value === "Half a na" && document.activeElement === name, "took the field being filled in");
    check(!later.length, "went on asking with nothing to follow");
    button("connRemove").focus();
    discovery = { discoveryFailed: true };
    back();
    await until(() => button("retry"), "a failed search isn't shown");
    check(document.activeElement === button("connRemove"), "lost the keyboard's place");
    button("connSignIn").focus();
    button("connSignIn").click();
    await until(() => !root.inert && root.querySelector(".conn-actions a"), "no link to a sign-in under way");
    check(opened === root.querySelector(".conn-actions a").href && document.activeElement === root.querySelector(".conn-actions a"),
      "the sign-in didn't open, or lost the keyboard's place");
    discovery = { signedIn: true, tools: [{ name: "one" }] };
    tick();
    await until(() => says("connToolOne") && !root.querySelector(".conn-actions a") && !button("connSignIn"), "still asks for a sign-in that is done");
    discovery = { grant: "" };
    back();
    await until(() => button("connSetKey"), "no key to set");
    button("connSetKey").click();
    const key = root.querySelector(".conn-row input.conn-key");
    key.value = "half a key";
    discovery = { grant: "", tools: [{ name: "one" }] };
    const asked = requests.length;
    back();
    await until(() => requests.length > asked, "not asked again");
    await nextTask();
    await nextTask();
    check(key.isConnected && !key.hidden && key.value === "half a key", "took the key being typed");
    location.hash = "";
    await until(() => !shows("#connectors"), "did not leave the connectors");
    const left = requests.filter((r) => r.path === "/shell/connectors").length;
    back();
    await nextTask();
    check(requests.filter((r) => r.path === "/shell/connectors").length === left, "read the connectors out of sight");
  } finally {
    Object.assign(window, { setTimeout, open });
    discovery = {};
  }
}

// What the shell refuses stays in the form, and what it took doesn't.
async function connectorForm() {
  const root = query("#connectors");
  await showConnectors(root);
  const typed = () => ["name", "address", "key"].map((id) => query("#conn-" + id).value).join();
  const add = (address) => {
    for (const [id, value] of [["name", "Orders"], ["address", address], ["key", "demo-key"]]) query("#conn-" + id).value = value;
    query(".conn-add:not(.source-new)").requestSubmit();
  };
  add("https://refused.invalid/mcp");
  await until(() => !root.inert && root.querySelector(".error-line").textContent.includes("refused"), "a refused connector is hidden");
  check(typed() === "Orders,https://refused.invalid/mcp,demo-key", "a refused connector took what was typed: " + typed());
  add("https://fixture.invalid/mcp");
  await until(() => !root.inert && root.querySelector(".error-line").hidden, "a connector wasn't added");
  check(typed() === ",,", "the form kept a connector that was added: " + typed());
}

async function catalogue() {
  const options = { appsChanged: async () => {}, open() {} };
  const ask = () => {
    offer = Promise.withResolvers();
    openAdd(options, { add: "https://example.invalid" });
    return (id, installed) => offer.resolve(json({ offer: { id, reaches: [], app: app("a", "new"), installed } }));
  };
  const go = () => query(".add-dialog .dialog-actions .primary");
  const late = ask();
  query(".add-dialog").close();
  late("late");
  await until(() => requests.some((r) => r.path.endsWith("/late") && r.method === "DELETE"), "late offer retained");
  ask()("locked", { same: true, version: "2", locked: true });
  await until(go, "missing locked preview");
  check(go().disabled && go().textContent !== w("addUpdate"), "locked downgrade offered");
  ask()("current", { same: true, update: true, version: "1" });
  await until(() => go()?.textContent === w("addUpdate"), "missing eligible update");
  check(requests.some((r) => r.path.endsWith("/locked") && r.method === "DELETE"), "superseded offer retained");
  const old = go();
  offer = Promise.withResolvers();
  old.click();
  await until(() => requests.filter((r) => r.path === "/shell/offers").length === 4, "preview not refreshed");
  offer.resolve(json({ offer: { id: "fresh", reaches: [], app: app("b", "new") } }));
  await until(go, "fresh preview missing");
  old.click();
  check(requests.filter((r) => r.path.endsWith("/current")).length === 1, "offer reused");
  const says = () => query(".add-dialog .error-line:not([hidden])")?.textContent;
  ask()("busy", { same: true, update: true, version: "1" });
  await until(() => go()?.textContent === w("addUpdate"), "missing update of an app that is worked on");
  offer = Promise.withResolvers();
  go().click();
  await until(says, "an app that is worked on went unseen");
  check(says() === w("addError") + w("makeBusy"), "wrong words for an app that is worked on: " + says());
  offer.resolve(json({ offer: { id: "later", reaches: [], app: app("a", "new") } }));
  await until(go, "an app that was worked on can't be tried again");
  query(".add-dialog").close();

  // What a person meets is said in the page's words. What is wrong with a package is for its maker, as the shell says it.
  const refused = (start, error, status = 400) => {
    offer = Promise.withResolvers();
    offer.resolve(json({ error }, status));
    openAdd(options, start);
  };
  siteAway = true;
  refused({ add: "http://example.invalid" }, "only https addresses (and http on this computer)", 502);
  await until(says, "a refused address went unseen");
  check(says() === w("addError") + w("addBadAddress"), "wrong words for an address without an app: " + says());
  check(query(".add-dialog .error-line").title === "only https addresses (and http on this computer)", "the shell's own reason is gone");
  check(query("#add-address").value === "http://example.invalid", "a refused address has to be written again");
  await until(() => query(".add-dialog").textContent.includes(w("addCatalogueOff") + w("addCatalogueAway")), "wrong words for a site that doesn't answer");
  siteAway = false;
  refused({ add: "https://example.invalid" }, "the package isn't the one its catalogue lists");
  await until(says, "a refused package went unseen");
  check(says() === w("addError") + "the package isn't the one its catalogue lists", "a package from an address is told as a bad address: " + says());
  // What the page does with a file comes once the browser has read it, in its own time.
  const afterFile = async (condition) => { while (!condition()) await nextTask(); };
  const chosen = async (text, error) => {
    const file = new File([text], "chosen.webapp");
    refused({ given: { name: "chosen", parts: async () => [{ path: file.name, file }] } }, error);
    await afterFile(says);
  };
  await chosen("a letter", "not a package");
  check(says() === w("addError") + w("addNotApp"), "wrong words for a file that isn't an app: " + says());
  await chosen("PK\x03\x04", "a package has its app.json at its root");
  check(says() === w("addError") + "a package has its app.json at its root", "a package's maker isn't told what is wrong: " + says());
  query(".add-dialog").close();

  // A page that was no app yet is sent as one, and beside the offer is what must change, with words for the person's AI chat.
  offer = Promise.withResolvers();
  openAdd(options);
  check(query("#add-file").accept.includes(".html") && query("#add-folder").webkitdirectory, "a page or a folder can't be chosen");
  check(query(".add-chat textarea").value.includes("https://example.com/llms.txt"), "the words for a chat don't lead to what a web app needs");
  await until(() => query(".add-chat #build-text")?.disabled === false, "what a web app needs can't be copied from Add a web app");
  const data = new DataTransfer(), sent = requests.length;
  data.items.add(new File(["<title>Sim</title>"], "chosen.html"));
  query(".add-dialog").dispatchEvent(new DragEvent("drop", { dataTransfer: data, bubbles: true, cancelable: true }));
  const posted = () => requests.slice(sent).find((r) => r.path === "/shell/offers?name=chosen");
  await afterFile(posted);
  const start = posted().body.slice(0, 4).text();
  await browser(start);
  check((await start) === "PK\x03\x04", "a page was sent as it is");
  offer.resolve(json({ offer: { id: "plain", reaches: [], app: app("sim"), needs: ["outside", "root", "unheard of"] } }));
  await until(() => query(".add-needs"), "what must change went unsaid");
  check([...query(".add-needs").querySelectorAll("li")].map((li) => li.textContent).join() === [w("needOutside"), w("needRoot")].join(), "wrong words for what must change: " + query(".add-needs").textContent);
  check(query(".add-needs textarea").value.includes("https://example.com/llms.txt") && go() && !go().disabled, "it can't be mended by a chat, or added as it is");
  query(".add-dialog").close();
  const two = ["a.html", "b.html"].map((path) => ({ path, file: new File([path], path) }));
  refused({ given: { name: "chosen", parts: async () => two } }, "there is no index.html", 422);
  await afterFile(says);
  check(says() === w("addError") + w("addNoPage"), "wrong words for a project without a page to open: " + says());
  query(".add-dialog").close();
}

// The text itself can be copied for a chat that can't open its address, also where the clipboard refuses.
async function wholeText() {
  const { textCopier } = await import("/shell/js/prompt.js");
  const original = window.fetch, clipboard = Object.getOwnPropertyDescriptor(navigator, "clipboard");
  const prompt = document.createElement("textarea"), box = document.createElement("div");
  prompt.value = "Make it.";
  document.body.append(prompt, box);
  let copied = "", refuse = false;
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: async (text) => {
    if (refuse) throw new DOMException("no", "NotAllowedError");
    copied = text;
  } } });
  try {
    window.fetch = async (path) => new Response(path === "/llms.txt" ? "What it needs." : "Another.");
    box.append(...textCopier(prompt));
    const copy = box.querySelector("#build-text");
    check(copy.disabled, "the text can be copied before it is there");
    await until(() => !copy.disabled, "the text can't be copied");
    copy.click();
    await until(() => copy.textContent === w("aiCopied"), "the copy went unsaid");
    check(copied === "What it needs." && prompt.value === "Make it.", "the wrong text was copied");
    refuse = true;
    for (let i = 0; i < 2; i++) {
      copy.textContent = "";
      copy.click();
      await until(() => copy.textContent === w("buildSelected"), "a clipboard that refuses went unsaid");
      check(prompt.value === "Make it.\n\nWhat it needs." && prompt.selectionStart === 0 && prompt.selectionEnd === prompt.value.length,
        "the text isn't there to copy by hand: " + prompt.value);
    }
    box.replaceChildren();
    window.fetch = async () => new Response("", { status: 500 });
    box.append(...textCopier(prompt));
    await until(() => !box.childElementCount, "a text that isn't there is offered");
  } finally {
    window.fetch = original;
    if (clipboard) Object.defineProperty(navigator, "clipboard", clipboard); else delete navigator.clipboard;
    prompt.remove();
    box.remove();
  }
}

async function approvals() {
  const held = ["inbox", "outbox"].map((box) => ({
    id: box, box, status: "pending", created: "2026-01-01", node: "fixture",
    request: { effect: "read", action: "Look up", digest: "a", payload: { ref: rawJSON("9007199254740993") } },
    flags: [{ level: "warn", code: "secret" }],
    content: box === "inbox" ? { text: "demo", digest: "b" } : undefined,
  }));
  let open = true;
  const drawer = query("#chat-drawer");
  const limit = limits();
  lost = "/shell/turns";
  query("#to-chat").click();
  await until(() => drawer.matches(":modal"), "the panel for requests didn't open");
  query(".work-activity").click();
  await until(() => shows("#work-feed"), "requests from elsewhere have no place");
  await until(() => limit.begun.length, "the turns were read without a limit");
  limit.end();
  await until(() => query(".work-runs").textContent === w("noContact"), "turns that never came went unsaid: " + query(".work-runs").textContent);
  lost = "";
  limit.letGo();
  let listed = false;
  const boxes = setupBoxes({ visible: () => open, onPending() {}, title: () => w("chat"), isStopped: () => false, appName: (id) => listed ? "App " + id.toUpperCase() : id });
  // An app's own call says the app once, by its name; someone else asking for it is named.
  cards = [["own", "a", "", "a"], ["found", "b", "goal-1", "the person"]].map(([id, app, folder, askedBy]) => ({
    id, box: "outbox", status: "pending", created: "2026-01-01", node: "fixture", app, folder,
    request: { effect: "write", digest: id, askedBy } }));
  await boxes.poll();
  await until(() => query("#held-cards").querySelectorAll(".card-meta").length === 2, "app calls not shown: " + query("#held-cards").textContent);
  listed = true; // the apps' names come after the first requests
  await boxes.poll();
  const metas = [...query("#held-cards").querySelectorAll(".card-meta")].map((m) => m.textContent);
  check(metas.length === 2 && metas[0].includes("App A") && !metas[0].includes(w("cardAskedBy")),
    "an app's own call named its app twice or by its id: " + JSON.stringify(metas));
  check(metas[1].includes("App B / goal-1") && metas[1].includes(w("cardAskedBy") + " the person"), "lost who asked: " + metas[1]);
  // All the app uses can be allowed at once, or each by itself. A tool lent to the app has only these.
  cards = [{ id: "lent", box: "outbox", status: "pending", created: "2026-01-01", node: "mail_send", app: "a", borrowed: true,
    request: { effect: "write", digest: "l", service: "Mail" } }];
  const before = chosen;
  await boxes.poll();
  await until(() => query("#held-cards .menu-item"), "no choices on the card");
  check(query("#held-cards").querySelectorAll(".menu-item").length === 2, "a tool lent to the app can be allowed by itself from its card");
  afterReading();
  query("#held-cards .menu-item").click();
  await until(() => chosen.sources.every((s) => s.out && s.in) && !query("#held-cards .card").inert, "not all allowed");
  query("#held-cards .menu-item:last-of-type").click();
  await until(() => query("[data-at='mail']")?.textContent === w("asksNothing"), "the card doesn't open the choices");
  await closeChoices();
  chosen = before;
  cards = held;
  await boxes.poll();
  const shown = query("#held").textContent;
  if (role === "legacy") check(shown.includes(w("reviewNumbers")), "rounded request number without warning");
  else check(shown.includes("9007199254740993"), "rounded request number");
  for (const key of ["remoteApprove", "cardDeliver", "remoteDecline", "cardWithhold", "cardEditedDeliver", "cardEdit",
    "cancel", "cardAlways", "cardWarned", "cardRead", "cardSecret", "cardSameRequest", "cardLookups",
    "cardAllRequests", "cardSameAnswer", "cardReadAnswers", "cardAllAnswers"]) {
    check(shown.includes(w(key)), "missing translated action " + key);
  }
  if (locale !== "en") check(!/Always allow|This exact|Look up|Deliver edited/.test(shown), "mixed language approval");
  const menu = query("#held .menu");
  menu.open = true;
  const escape = new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true });
  menu.querySelector("button").dispatchEvent(escape);
  check(!menu.open && escape.defaultPrevented, "Escape closes the whole drawer from a menu");

  for (const effect of ["write", "destructive write"]) {
    for (const item of cards) item.request.effect = effect;
    await boxes.poll();
    const text = query("#held").textContent;
    check(!text.includes(w("cardLookups")) && !text.includes(w("cardReadAnswers")), "read-only rule offered for " + effect);
    check(text.includes(w("cardAllRequests")), "all requests option lost");
  }
  const pending = cards;
  cards = null;
  open = false;
  await boxes.poll();
  open = true;
  boxes.viewChanged();
  check(!query("#held").hidden && !query("#held-error").hidden && !query("#held button"), "failed poll hidden or stale");
  cards = [];
  await boxes.poll();
  check(query("#held").hidden && query("#held-error").hidden, "poll error stuck");
  cards = pending;
  await boxes.poll();
  const edit = query("#held .edit-text");
  edit.value = "reviewed";
  deciding = Promise.withResolvers();
  afterReading();
  query("#held .editor .primary").click();
  await boxes.poll();
  deciding.resolve(json({ error: "refused" }, 409));
  await until(() => query("#held .inbox .error-line:last-child")?.textContent.includes("refused"), "decision error lost during poll");
  check(edit.isConnected && edit.value === "reviewed" && body("/boxes/inbox/approve").text === "reviewed", "editor lost");
  deciding = Promise.withResolvers();
  query("#held .editor .primary").click();
  cards = [];
  deciding.resolve(json({ id: "inbox", status: "approved", auditFailed: true }));
  await until(() => !edit.isConnected, "decided card left visible");
  await boxes.poll();
  check(!query("#held").hidden && !query("#held-error").hidden && query("#held-error").textContent === w("cardAuditFailed"),
    "lost the warning about an unsaved decision");

  // A press within half a second of a request coming there was meant for what was there before it: the second of a double
  // click decides nothing more, and a key held down has no button to press. What would not show is shown by its number.
  const list = query("#held-cards");
  const show = async (items, why) => {
    cards = items;
    for (let i = 0; i < 20 && list.childElementCount !== items.length; i++) { // a read already on its way has the list before
      await boxes.poll();
      await nextTask();
    }
    check(list.childElementCount === items.length, why);
  };
  const decided = () => requests.filter((r) => /^\/boxes\/(one|two|outbox)\//.test(r.path)).length;
  const press = () => list.querySelector(".primary").click();
  const two = ["one", "two"].map((id, i) => ({ id, box: "outbox", status: "pending", created: "2026-01-0" + (i + 1), node: "fixture", app: "a",
    request: { effect: "write", digest: id, fields: [{ label: "File", value: "invoice\u202egpj.exe" }], payload: {} } }));
  await show(two, "two requests not shown");
  check(list.querySelector("dd").textContent === "invoiceU+202Egpj.exe", "a direction override is drawn instead of shown");
  press();
  check(!decided(), "a request was decided as it appeared");
  afterReading();
  press();
  await show(two.slice(1), "a decided request is still there");
  press();
  check(decided() === 1 && document.activeElement === list.firstElementChild, "a second press decided the next request");
  afterReading();
  press();
  await show([], "the next request couldn't be decided");
  check(decided() === 2, "the next request wasn't decided");
  // Without a conversation to go to, as on a device that manages the computer, the keyboard goes to the panel's own button.
  await show(held.slice(1), "no request shown");
  const input = query("#chat-input");
  input.disabled = true;
  afterReading();
  press();
  await show([], "the request is still there");
  check(document.activeElement === query("#chat-close") && drawer.getAttribute("aria-label") === w("chat"), "the keyboard or the panel's name was lost");
  input.disabled = false;
  // The shell's own request is told in the page's language, by the app it is for.
  await show([{ id: "cloud", box: "outbox", status: "pending", created: "2026-01-01", node: "cloud_conversation", app: "shell",
    request: { owner: "shell", effect: "write", digest: "c", service: "Fixture", summary: "in English", arguments: { app: "b" }, payload: {} } }], "no request shown");
  const cloud = list.textContent;
  check(cloud.includes(w("cardCloudHint", "b")) && !cloud.includes("in English") && !cloud.includes(w("kindApp") + " shell"), "wrong words for a cloud conversation: " + cloud);
  await show([], "the request is still there");
  // What an AI chat asks for comes in, and waits there before it is done. The files it would change are compared once the person looks.
  const asks = (id, node, owner, summary, args) => ({ id, box: "inbox", status: "pending", created: "2026-01-01", node,
    request: { node, owner, incoming: true, effect: "write", digest: id, service: "Claude", summary, arguments: args, payload: { arguments: args } } });
  await show([asks("change", "deploy_app", "b", "B", { app: "b", note: "bigger\u202e", count: 2 }), asks("make", "deploy_app", "shell", "Plants", { name: "Plants", count: 1 }),
    asks("back", "restore_version", "b", "B", { app: "b", revision: "asked", version: "Assistant: a chart", saved: "2026-01-02T10:00:00Z", count: 1 })], "what an AI chat asks for isn't shown");
  const [change, make, back] = list.children, texts = (root, what) => [...root.querySelectorAll(what)].map((e) => e.textContent);
  for (const [request, route, summary, each, fields] of [
    [change, "Claude → App B", w("cardNewVersion", "App B"), w("cardNewVersions", "App B", "Claude"), w("cardSays") + "biggerU+202E"],
    [make, "Claude → " + product, w("cardNewApp", "Plants"), w("cardNewApps", "Plants", "Claude"), ""],
    [back, "Claude → App B", w("cardOldVersion", "App B"), w("cardOldVersions", "App B", "Claude"), w("cardVersion") + w("chat") + ": a chart, " + fullTime("2026-01-02T10:00:00Z")]]) {
    const got = [texts(request, ".card-route bdi"), texts(request, ".summary"), texts(request, ".menu-label"), texts(request, ".fields").join(), texts(request, ".card-actions > button")];
    check(JSON.stringify(got) === JSON.stringify([[route], [summary], [each], fields, [w("remoteApprove"), w("remoteDecline")]]), "wrong words for what an AI chat asks: " + JSON.stringify(got));
    check(!request.querySelector(".error-line:not([hidden])") && request.querySelectorAll("details:not(.menu)").length === 1, "a warning, or more to open, on what an AI chat asks");
  }
  const files = change.querySelector(".card-changes"), refused = make.querySelector(".card-changes");
  check(files.querySelector("summary").textContent === `${w("seeChanges")} · ${w("versionFiles", "2")}` && !requests.some((r) => r.path.startsWith("/shell/held/")),
    "the files were compared before the person looked: " + files.textContent);
  files.open = refused.open = true;
  await until(() => files.querySelector(".diff") && refused.querySelector(".error-line"), "what an AI chat would change isn't shown: " + files.textContent + refused.textContent);
  check(texts(files, ".add, .del").join("") === "-old\n+newU+200B\n" && texts(files, ".file-path").join() === "index.html,b.png" && files.textContent.includes(w("fileBinary")) &&
    texts(files, ".card-files > .counts .plus").join() === "+1", "a wrong comparison: " + files.textContent);
  check(refused.textContent.includes(w("cardChangesFailed") + "refused"), "why there is nothing to compare went unsaid: " + refused.textContent);
  await boxes.poll();
  check(change.isConnected && files.open, "what the person looks at closed as the list was read again");
  afterReading();
  change.querySelector(".menu-item").click();
  back.querySelector(".primary").click();
  make.querySelector(".primary + .button").click();
  await show([], "what an AI chat asked for is still there");
  const said = ["change/always", "back/approve", "make/reject"].map((path) => body("/boxes/" + path));
  check(JSON.stringify(said) === JSON.stringify([{ digest: "change", scope: "tool" }, { digest: "back" }, { digest: "make" }]), "wrong decisions on what an AI chat asks: " + JSON.stringify(said));
  open = false;
  await closeAssistant();
}

/** Closes the choices, once the keyboard is back where it was. */
async function closeChoices() {
  const dialog = query(".choices-dialog"), closed = new Promise((done) => dialog.addEventListener("close", done));
  dialog.close();
  await browser(closed);
}

async function choices() {
  openChoices("a", "A", "first");
  await until(() => query("[data-at='own']"), "choices missing");
  const dialog = query(".choices-dialog"), value = (at) => query(`[data-at='${at}']`).textContent;
  for (const text of [w("choicesOwn", "A"), w("choicesShared"), w("effectDelete"), "Shows the list.", w("choicesUndescribed"), w("choicesSuggests", w("asksNothing"))]) {
    check(dialog.textContent.includes(text), "not told: " + text);
  }
  check(value("own") === w("asksBoth") && value("mail") === w("asksAnswer"), "wrong choices shown");
  const choose = async (at, to) => {
    const menu = query(`[data-at='${at}']`).parentElement;
    menu.open = true;
    [...menu.querySelectorAll("button")].find((b) => b.querySelector(".menu-label").textContent === w(to)).click();
    await until(() => !query(".choices-dialog .storage-body").inert, "a choice not taken");
    return requests.findLast((r) => r.path === choicesPath && r.method === "PUT");
  };
  for (const list of dialog.querySelectorAll(".choice-tools")) list.open = true;
  const put = await choose("look", "asksAnswer");
  check(put.body.key === "look" && put.body.out === true && put.body.in === false && put.headers["X-WebApps-Installation"] === "first", "wrong choice sent: " + JSON.stringify(put));
  check(value("look") === w("asksAnswer") && value("own") === w("asksMixed"), "tools that differ aren't shown to");
  check(document.activeElement === query("[data-at='look']"), "the keyboard's place was lost");
  query("[data-at='suggested']").click();
  await until(() => !query("[data-at='suggested']"), "what is suggested wasn't taken");
  check(value("look") === w("asksNothing") && value("wipe") === w("asksSend") && value("mail") === w("asksAnswer") && dialog.textContent.includes(w("choicesTaken")), "wrong suggestion shown");
  choicesRefused = true;
  await choose("wipe", "asksNothing");
  check(!dialog.querySelector(".error-line").hidden && value("wipe") === w("asksSend"), "a refused choice shows as made, or goes unsaid");
  choicesRefused = false;
  await closeChoices();
  // The page in Settings: each app in short, and the standing ones, which can go.
  const page = document.createElement("div");
  document.body.append(page);
  await showApprovals(page);
  check(page.textContent.includes(`${w("asksSend")}: 1 · ${w("asksNothing")}: 1`) && page.textContent.includes(w("ruleAllowOut")), "not in short: " + page.textContent);
  check(page.textContent.includes(w("ruleApprove") + w("cardNewVersions", "B", "Claude")), "what an AI chat may always do isn't said: " + page.textContent);
  page.querySelector("[data-key='a']").click();
  await until(() => query("[data-at='own']"), "the page doesn't open the choices");
  await closeChoices();
  const standingOnes = () => [...page.querySelectorAll("button")].filter((b) => b.textContent === w("ruleRemove"));
  standingOnes()[0].click();
  await until(() => standingOnes().length === 1, "the first standing one is still there");
  standingOnes()[0].click();
  await until(() => page.textContent.includes(w("approvalsNoRules")), "the standing one is still there");
  page.remove();
}

async function storage() {
  let copied;
  openStorage("a", "A", "first", (copy) => { copied = copy; });
  await until(() => query("#storage-path"), "storage missing");
  const other = query("#storage-path");
  other.value = "   ";
  query(".storage-form").requestSubmit();
  check(!body(storagePath, "PUT") && !query(".storage-form .error-line").hidden, "blank folder disables backups");
  const copy = query(".storage-kept-list button");
  check(copy.textContent === w("storageCopy"), "different installation looks like ordinary restore");
  copy.click();
  await until(() => query(".storage-review")?.textContent.includes("fixture.invalid"), "missing service review");
  check(!body(storagePath + "/back"), "copied without confirmation");
  query(".storage-dialog .storage-review .primary").click();
  await until(() => copied && query(".storage-form") && !query(".storage-review"), "copy not completed");
  const request = requests.find((r) => r.path === storagePath + "/back");
  check(request.body.copy === "reviewed" && request.body.name === "legacy" && request.headers["X-WebApps-Installation"] === "first", "unbound copy");
  reaches = [];
  query(".storage-kept-list button").click();
  await until(() => query(".storage-review")?.textContent.includes(w("addReachesNone")), "empty service list not shown");
  query(".storage-review button:not(.primary)").click();
  await until(() => query(".storage-form"), "could not cancel review");
  query(".storage-kept-list li:last-child button").click();
  await until(() => copied === false && query(".storage-dialog[open]").textContent.includes(w("storageBackDone")), "ordinary restore failed");
  const restores = requests.filter((r) => r.path === storagePath + "/back");
  check(restores.length === 2 && restores[1].body.name === "local" && !restores[1].body.copy, "unexpected copy");
  query('.storage-form input[value=""]').click();
  query(".storage-form").requestSubmit();
  check(body(storagePath, "PUT")?.folder === "", "explicit local-only choice lost");
  // A folder that is gone, one it can't be kept in and one that is still being filled are told in the page's words.
  const wrong = () => query(".storage-dialog[open] .error-line:not([hidden])");
  kept = { at: "2026-01-02", error: "there's no folder at /current" };
  await until(() => wrong(), "a folder that is gone went unseen");
  check(wrong().textContent === w("storageFailed") + w("storageCheck") && wrong().title === kept.error, "wrong words for a folder that is gone: " + wrong().textContent);
  query('.storage-form input[value="other"]').click();
  query("#storage-path").value = "/gone";
  query(".storage-form").requestSubmit();
  await until(() => wrong()?.closest(".storage-form"), "a refused folder went unseen");
  check(wrong().textContent === w("storageFailed") + w("storageCheck"), "wrong words for a refused folder: " + wrong().textContent);
  query("#storage-path").value = "/busy";
  query(".storage-form").requestSubmit();
  await until(() => wrong()?.textContent === w("storageFailed") + w("makeBusy"), "wrong words while the app is worked on");
  query(".storage-kept-list li:last-child button").click();
  await until(() => query(".restore-error"), "a refused restore went unseen");
  check(query(".restore-error").textContent === w("storageError") + w("storageNotYet"), "wrong words for a folder that isn't filled: " + query(".restore-error").textContent);
  kept = undefined;
  query(".storage-form").closest("dialog").close();
}

async function composer() {
  const input = query("#chat-input");
  input.value = "draft";
  input.dispatchEvent(new Event("input"));
  input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
  query("#composer").requestSubmit();
  check(query("#chat-send").disabled && !body("/shell/turns") && input.value === "draft", "unready send discarded draft");
  const key = "quota-test";
  const running = { turn: "test", lastId: "1" };
  sessionStorage.setItem(key, JSON.stringify({ running }));
  let calls = 0;
  const create = () => new Conversation(conversationDom(key).els, {
    key, body: {}, empty: () => document.createElement("p"), isStopped: () => false,
    functions: [{ name: "save", run: async () => { calls++; return "done"; } }],
  });
  const chat = create();
  const ask = chat.askCard({ id: "permission", tool: "fixture", input: { amount: 2 } });
  check(ask.textContent.includes(w("reviewNumbers")) === (role === "legacy"), "wrong permission number warning");
  const set = Storage.prototype.setItem;
  Storage.prototype.setItem = () => { throw new DOMException("full", "QuotaExceededError"); };
  try {
    chat.state.running.lastId = "2";
    await chat.answerPage(chat.state.running, "write", "save", {});
  } finally {
    Storage.prototype.setItem = set;
  }
  const reloaded = create();
  check(!reloaded.state.running && !calls && body("/shell/turns/answer").error, "unsafe replay after quota failure");
  chat.dispose();
  reloaded.dispose();

  sessionStorage.setItem(key, JSON.stringify({ running }));
  const limited = create();
  Storage.prototype.setItem = function (name, value) {
    if (name === key + "/messages") throw new DOMException("full", "QuotaExceededError");
    set.call(this, name, value);
  };
  try {
    limited.state.running.lastId = "3";
    limited.add("user", "history");
    check(!limited.storageWarning.hidden, "lost history without a word");
    await limited.answerPage(limited.state.running, "recorded", "save", {});
  } finally {
    Storage.prototype.setItem = set;
  }
  const resumed = create();
  check(calls === 1 && resumed.state.running?.lastId === "3" && !resumed.state.running.replies?.length, "history blocked the checkpoint");
  limited.dispose();
  resumed.dispose();
  await permissionHistory(create, key);
  for (const runtime of ["codex", "claude-code"]) await dialogue(runtime);
  heldInConversation();
  await genConversation();
  await runtimeChoice();
  await laterWindow();
}

// A window opened after another was closed has nothing stored: Creator shows the app's last conversation again,
// with the turn that still runs, and leaves out other apps, other installations and earlier conversations.
async function laterWindow() {
  const { Conversation } = await import("/shell/js/chat.js?later");
  const original = window.fetch, key = "later-test", read = [];
  const turn = (id, folder, installation, session, prompt, endedAt) => ({ turn: id, app: "shell", folder, installation, session, prompt, endedAt, startedAt: new Date().toISOString() });
  const at = new Date().toISOString();
  const turns = [turn("a", "make:demo", "one", "old", "Earlier", at), turn("b", "make:demo", "one", "s", "Build it", at),
    turn("f", "make:demo", "one", "old", "Earlier again", at), turn("c", "make:other", "two", "s", "Another app", at), turn("d", "make:demo", "gone", "s", "Removed", at), turn("e", "make:demo", "one", "s", "Go on")];
  let last, kept = null, ends = 0;
  window.fetch = async (path, init) => {
    if (path === "/shell/runtimes") return json({ runtimes: [], available: true });
    if (path === "/shell/turns?app=shell") return json({ turns });
    const id = String(path).match(/^\/shell\/turns\?turn=(\w)&after=0$/)?.[1];
    if (!id) return original(path, init);
    read.push(id);
    return new Response(new ReadableStream({ start(controller) {
      const emit = (n, event, data) => controller.enqueue(new TextEncoder().encode("event: " + event + "\nid: " + n + "\ndata: " + JSON.stringify(data) + "\n\n"));
      emit(1, "turn", { turn: id });
      const end = () => { emit(2, "done", { ok: true, text: "Did " + id, session: "s" }); controller.close(); };
      if (id === "e") last = end;
      else {
        kept ||= sessionStorage.getItem(key);
        end();
      }
    } }));
  };
  sessionStorage.removeItem(key);
  const { root, els } = conversationDom(key);
  const chat = new Conversation(els, { key, body: { make: "demo", installation: "one" }, isStopped: () => false, empty: () => document.createElement("p"), onDone: () => ends++ });
  document.body.append(root);
  try {
    chat.start();
    await until(() => last, "the turn that runs was not read");
    check(read.join() === "b,e" && els.newButton.disabled && ends === 0, "wrong turns shown again: " + read);
    check(!kept && sessionStorage.getItem(key), "a reload in the middle would lose the rest");
    last();
    await until(() => !els.newButton.disabled, "conversation remained locked");
    const shown = els.messages.textContent;
    check(["Build it", "Did b", "Go on", "Did e"].every((t) => shown.includes(t)) && !/Earlier|Another app|Removed/.test(shown) && ends === 1, "the conversation did not come back: " + shown);
  } finally {
    window.fetch = original;
    chat.dispose();
    sessionStorage.removeItem(key);
    sessionStorage.removeItem(key + "/messages");
    root.remove();
  }
}

// With two runtimes that can run, the person chooses who answers before anything is sent. The conversation then
// goes on with that one, and the next new one starts with it chosen.
async function runtimeChoice() {
  const { Conversation } = await import("/shell/js/chat.js?choice");
  const original = window.fetch, key = "choice-test", sent = [];
  const could = [["claude-code", "Claude Code", true], ["codex", "Codex", true], ["other", "Other", false]];
  let output, refuse = false;
  window.fetch = async (path, init) => {
    if (path === "/shell/runtimes") return json({ runtimes: could.map(([runtime, name, found]) => ({ runtime, name, on: true, found })), available: true });
    if (path !== "/shell/turns") return original(path, init);
    sent.push(JSON.parse(init.body));
    if (refuse) return json({ error: "off" }, 400);
    return new Response(new ReadableStream({ start(controller) { output = controller; } }));
  };
  const { root, els } = conversationDom(key);
  const chat = new Conversation(els, { key, body: { folder: "chat" }, isStopped: () => false, empty: () => document.createElement("p") });
  document.body.append(root);
  const picks = () => [...root.querySelectorAll(".runtime-pick:not([hidden]) button")];
  const emit = (event, data) => output.enqueue(new TextEncoder().encode("event: " + event + "\ndata: " + JSON.stringify(data) + "\n\n"));
  const type = () => { els.input.value = "Help"; els.input.dispatchEvent(new Event("input")); };
  try {
    chat.start();
    await until(() => picks().length === 2, "no choice between the runtimes that can run");
    type();
    check(els.send.disabled && !picks().some((b) => b.getAttribute("aria-pressed") === "true"), "sent, or chose, before the person did");
    picks()[1].click();
    check(!els.send.disabled && picks()[1].getAttribute("aria-pressed") === "true" && els.input.placeholder === w("askAgent", "Codex"), "the choice did not take");
    els.send.click();
    check(sent.length === 1 && sent[0].runtime === "codex" && !sent[0].session, "sent without the choice");
    check(!picks().length, "still asked who answers while the answer was under way");
    emit("turn", { turn: key });
    emit("done", { ok: true, text: "Ready.", session: "s" });
    output.close();
    await until(() => !els.newButton.disabled, "conversation remained locked");
    check(!picks().length && els.input.placeholder === w("askAgent", "Codex"), "offered to change who answers in the middle");
    type();
    els.send.click();
    check(sent[1].session === "s" && !("runtime" in sent[1]), "the session lost its runtime");
    emit("done", { ok: true, text: "Ready.", session: "s" });
    output.close();
    await until(() => !els.newButton.disabled, "conversation remained locked");
    els.newButton.click();
    check(picks()[1]?.getAttribute("aria-pressed") === "true", "the choice was forgotten");
    could[1][2] = false; // Turned off in another window.
    refuse = true;
    type();
    els.send.click();
    await until(() => !picks().length && !els.newButton.disabled, "still offered a runtime that no longer runs");
    refuse = false;
    type();
    els.send.click();
    check(sent.length === 4 && sent[3].runtime === "claude-code", "did not go to the runtime shown");
    emit("done", { ok: true, text: "Ready." });
    output.close();
    await until(() => !els.newButton.disabled, "conversation remained locked");
  } finally {
    window.fetch = original;
    localStorage.removeItem(prefix + "runtime");
    chat.dispose();
    root.remove();
  }
}

// With no more than one runtime a conversation offers no choice and names none, and
// goes on in its one session, which keeps its turns with the driver that answered the first.
async function genConversation() {
  // A fresh module, so the unavailable composer above stays as it was.
  const { Conversation } = await import("/shell/js/chat.js?gen");
  const original = window.fetch, key = "gen-test";
  let root, els, chat, request, output, body, turns = 0;
  window.fetch = async (path, init) => {
    if (path === "/shell/runtimes") return json({ runtimes: [], available: true });
    if (path !== "/shell/turns") return original(path, init);
    turns++;
    request = JSON.parse(init.body);
    return new Response(new ReadableStream({ start(controller) { output = controller; } }));
  };
  const open = async (target, restored) => {
    chat?.dispose();
    root?.remove();
    if (restored) sessionStorage.setItem(key, JSON.stringify(restored));
    body = target;
    ({ root, els } = conversationDom(key));
    chat = new Conversation(els, { key, body, isStopped: () => false, empty: () => document.createElement("p") });
    document.body.append(root);
    chat.start();
    check(els.input.placeholder === w("askAgent", w("agent")), "the composer named a driver");
    check(!root.querySelector('[role="radiogroup"], .team-switch'), "offered a choice of driver");
  };
  const emit = (event, data) => output.enqueue(new TextEncoder().encode("event: " + event + "\ndata: " + JSON.stringify(data) + "\n\n"));
  const run = async (before, after, subagents = false) => {
    const count = turns, replies = () => els.messages.querySelectorAll(".msg.agent");
    const prior = replies().length;
    els.input.value = "Help";
    els.input.dispatchEvent(new Event("input"));
    await until(() => !els.send.disabled, "gen not available");
    els.send.click();
    check(turns === count + 1 && !("runtime" in request) && !("helper" in request) && request.session === before &&
      request.app === (body.app || "shell") && request.make === body.make && request.installation === body.installation &&
      request.keep === !body.app && !!request.reviewNetwork === !body.app, "wrong session or target, or named a driver");
    check(els.newButton.disabled, "a new conversation during a turn");
    emit("turn", { turn: key });
    if (subagents) {
      const agents = activeAgents => emit("progress", { event: "item.completed", name: "collab_tool_call", kind: "tool",
        state: "completed", details: { agent: true }, activeAgents });
      agents(2);
      await until(() => els.statusText.textContent.includes(w("agentsRunning", "2")), "missing subagent count");
      check(els.messages.textContent.includes(w("agentsRunning", "2")), "missing subagent progress");
      agents(1);
      await until(() => els.statusText.textContent.includes(w("oneAgentRunning")), "stale subagent count");
      agents(0);
      await until(() => !els.statusText.textContent.includes(w("oneAgentRunning")), "completed subagent still running");
    }
    emit("progress", { kind: "message", text: "Ready." });
    emit("done", { ok: true, text: "Ready.", session: after });
    output.close();
    await until(() => !els.newButton.disabled, "conversation remained locked");
    const meta = replies()[prior]?.querySelector(".msg-meta").textContent ?? "";
    check(replies().length === prior + 1 && meta.includes(w("agent")), "reply duplicated, or attributed to one driver");
  };
  try {
    const assistant = { folder: "chat" };
    // Kept by an earlier version, with a session for each driver: none of them goes on.
    await open(assistant, { runtime: "claude-code", sessions: { "claude-code": "a", codex: "b" } });
    await run(undefined, "a", true);
    await run("a", "a1");
    const saved = JSON.parse(sessionStorage.getItem(key));
    check(!("runtime" in saved) && !("sessions" in saved) && saved.session === "a1", "kept a driver, or lost the session");

    await open({ app: "a", folder: "work-chat", installation: "first" });
    await run(undefined);
    check(!sessionStorage.getItem(key) && !sessionStorage.getItem(key + "/messages"), "live app conversation persisted");

    await open({ make: "b", installation: "second" });
    await run(undefined, "project");
    await run("project", "other");
    els.newButton.click();
    check(!els.messages.querySelector(".msg.agent"), "new conversation retained messages");
    await run(undefined);

    await open(assistant, saved);
    await run("a1");
  } finally {
    window.fetch = original;
    chat?.dispose();
    root?.remove();
  }
}

async function permissionHistory(create, key) {
  sessionStorage.setItem(key, JSON.stringify({ running: { turn: "review" } }));
  const chat = create(), list = chat.els.messages, start = requests.length;
  const root = list.parentElement;
  document.body.append(root);
  const review = (tool, input) => chat.askCard({ id: "review", tool, input });
  const command = review("Bash", { command: "echo ok", description: "Test", timeout: 90000 });
  check(!command.querySelector("details").open && command.textContent.includes("90 s") &&
    command.querySelector(".primary").textContent === w("allowOnce"), "ordinary command review");
  const files = [{ path: "index.html", text: "example" }, { path: "js/app.js", text: "" }];
  const save = review("mcp__webapps__deploy_app", { app: "demo", files });
  check([...save.querySelectorAll(".ask-path")].map((el) => el.textContent).join() === "index.html,js/app.js", "missing edit targets");
  const remove = review("mcp__webapps__deploy_app", { app: "demo", files, remove: ["old.js"] });
  check(remove.textContent.includes("old.js") && !remove.querySelector("details:not([open])"), "hidden file deletion");
  const end = Promise.withResolvers();
  let emit;
  const stream = chat.follow((send) => { emit = send; return end.promise; });
  emit({ event: "turn", data: { turn: "review" } });
  const ask = (id) => {
    const input = { command: "echo '<b>review-only-" + id + "</b>'\necho done", token: "[redacted]" };
    emit({ event: "call", data: { id, name: "permission", arguments: { tool_name: "Bash", input } } });
    const card = list.querySelector(".ask-card:last-child"), command = card.querySelector(".ask-command");
    check(command?.textContent === input.command && command.checkVisibility() && !command.querySelector("b"), "command hidden or changed");
    check(JSON.stringify(JSON.parse(card.querySelector(".ask-detail").textContent)) === JSON.stringify(input), "wrong permission details");
    return card;
  };
  const decide = async (card, allow) => {
    const decision = card.querySelector(allow ? ".ask-actions .primary" : ".ask-actions button:nth-of-type(2)");
    check(!decision.disabled, "permission not available");
    afterReading();
    decision.click();
    await nextTask();
    check(card.isConnected && decision.disabled, "permission settled before its receipt");
    emit({ event: "call_end", data: { id: card.dataset.ask, state: allow ? "allowed" : "denied" } });
    await until(() => !card.isConnected, "permission still pending");
  };
  const first = ask("a"), more = first.querySelector(".ask-detail").closest("details");
  check(more.open, "unexpected command field hidden");
  const button = first.querySelector(".ask-actions .primary");
  button.focus();
  const second = ask("b");
  check(first.isConnected && more.open && document.activeElement === button, "another ask interrupted review");
  await decide(second, true);
  check(first.isConnected && more.open && document.activeElement === button, "a decision replaced another pending card");
  await decide(first, true);
  await decide(ask("c"), false);
  const answers = requests.slice(start).filter((r) => r.path === "/shell/turns/answer").map((r) => r.body);
  check(answers.map(({ id, result }) => id + ":" + result.behavior).join() === "b:allow,a:allow,c:deny", "crossed permission answers");
  const history = (messages, groups) => {
    const all = messages.querySelectorAll("details.ask-history");
    check(all.length === groups && !messages.querySelector(".msg.note"), "wrong decision groups");
    const summary = all[0].querySelector("summary").textContent;
    const rows = [...all[0].querySelectorAll("li")];
    check(summary.includes("2") && summary.includes("1") && rows.length === 3 &&
      ["allowed", "allowed", "denied"].every((action, i) => rows[i].textContent.includes(w(action, "Bash"))), "wrong decision counts");
    if (groups === 2) check(all[1].querySelectorAll("li").length === 2 && all[1].textContent.includes(w("denied", "Bash")), "lost later denial");
  };
  history(list, 1);
  chat.add("user", "**Keep this literal**");
  const pending = ask("d"), beforeStop = requests.length;
  stopping = Promise.withResolvers();
  chat.els.stop.click();
  const arriving = ask("e");
  for (const card of [pending, arriving]) {
    card.querySelector(".primary").click();
    check(!card.querySelector("button:enabled"), "permission enabled during Stop");
  }
  check(chat.els.statusText.textContent === w("stopping") && requests[beforeStop]?.path === "/shell/turns/stop" &&
    requests.slice(beforeStop).every((r) => r.path !== "/shell/turns/answer"),
    "late request interrupted Stop");
  stopping.resolve(json({ error: "stop failed" }, 503));
  await until(() => !chat.els.stop.disabled && root.textContent.includes("stop failed"), "failed Stop hidden");
  await decide(pending, false);
  arriving.querySelector(".primary").click();
  check(!arriving.querySelector(".primary").disabled && requests.at(-1).body.id === "d", "a second press decided the next request");
  await decide(arriving, false);
  const text = "**Result** with `code`\n\n- item\n\n```js\nconst n = 1;\n```\n\n[link](https://example.invalid) <img> <script></script>";
  emit({ event: "done", data: { ok: true, text } });
  end.resolve();
  await stream;
  const agent = list.querySelector(".msg.agent");
  check(["strong", "ul li", "pre"].every((tag) => agent.querySelector(tag)) && agent.querySelector("code")?.textContent === "code" &&
    !agent.querySelector("a, img, script") && !list.querySelector(".msg.user strong"), "unsafe or missing message formatting");
  const saved = sessionStorage.getItem(key + "/messages");
  check(!saved.includes("review-only") && !saved.includes("[redacted]"), "stored a permission input in history");
  const resumed = create();
  resumed.renderMessages();
  history(resumed.els.messages, 2);
  resumed.add("note", w("allowed", "Edit"), { allowed: true });
  resumed.add("note", w("allowed", "Read"), { allowed: true });
  resumed.add("note", w("appSaved", "Demo"));
  check(resumed.els.messages.querySelector(".ask-history:last-of-type ol")?.childElementCount === 2 &&
    resumed.els.messages.lastElementChild.matches(".msg.note"), "older approvals hid a separate save confirmation");
  root.remove();
  chat.dispose();
  resumed.dispose();
}

async function dialogue(runtime) {
  const key = "questions-" + runtime, claude = runtime === "claude-code";
  sessionStorage.setItem(key, JSON.stringify({ running: { turn: key, lastId: "0" } }));
  const { root, els } = conversationDom(key);
  root.style.cssText = "position:fixed;inset:0 auto auto 0;width:min(420px,100%);height:380px";
  document.body.append(root);
  const options = { key, body: {}, isStopped: () => false, empty: () => document.createElement("p") };
  const chat = new Conversation(els, options);
  const end = Promise.withResolvers(), start = requests.length;
  let send, cursor = 0;
  const stream = chat.follow((emit) => { send = emit; return end.promise; });
  const emit = (event, data) => send({ event, id: String(++cursor), data });
  emit("turn", { turn: key });
  const progress = (kind, event, fields) => emit("progress", { kind, event, at: "2026-01-01T00:00:00Z", state: "completed", ...fields });
  const message = (id, text) => progress("message", claude ? "assistant" : "item.completed", { id, text });
  const named = claude ? "Claude Code" : "Codex", begun = claude ? "init" : "turn.started";
  progress("status", begun, { name: begun, state: "started", details: { runtime: named } });
  const ask = (id, args, native = false) => {
    emit("call", { id, name: native ? "permission" : "ask_user",
      arguments: native ? { tool_name: "AskUserQuestion", input: args } : args });
    const card = root.querySelector('.question-card.ask-card[data-ask="' + id + '"]');
    check(card && !card.querySelector("img") && card.querySelector(".primary").textContent === w("answerQuestion"),
      runtime + " question missing or rendered as a permission");
    return card;
  };
  const reply = async (card, skip = false) => {
    afterReading();
    card.querySelector(skip ? '.ask-actions button[type="button"]' : ".ask-actions .primary").click();
    emit("call_end", { id: card.dataset.ask, state: skip ? "skipped" : "answered" });
    await until(() => !card.isConnected, runtime + " answer not accepted");
  };

  const long = "Reviewing a long timer description. ".repeat(80) + "\nSecond line <img>";
  message("first", long);
  check(els.messages.querySelector(".msg.agent .msg-text")?.textContent === long, "truncated live reply");
  check(els.messages.querySelector(".msg.agent .msg-meta > span:not(.icon)")?.textContent === named, runtime + " reply not named by its runtime");
  els.messages.scrollTop = 0;
  const first = ask("a", { question: "What to time?", options: ["Tea", "Dinner"], multiple: true });
  check(first.querySelector(".question-source")?.textContent === named + " · " + w("questionForYou"), runtime + " question not named by its runtime");
  const jump = root.querySelector(".jump-request");
  check(jump?.checkVisibility(), "missing shortcut to the question");
  jump.click();
  check(first.contains(document.activeElement), "shortcut did not focus the pending question");
  const checked = first.querySelector("input[type=checkbox]"), draft = first.querySelector("textarea");
  first.querySelector(".primary").click();
  check(document.activeElement === draft && draft.getAttribute("aria-invalid") === "true" &&
    document.getElementById(draft.getAttribute("aria-describedby"))?.textContent === w("answerRequired"), "missing blank answer feedback");
  checked.click();
  check(!draft.hasAttribute("aria-describedby") && draft.validity.valid, "error persisted after choosing an answer");
  draft.focus();
  draft.value = "Cake <img>";
  draft.dispatchEvent(new Event("input", { bubbles: true }));
  const second = ask("b", claude ? { questions: [
    { question: "Sound?", header: "Timer", options: [{ label: "Bell", description: "Ring once" }, { label: "Chime" }] },
    { question: "Colors?", options: [{ label: "Blue" }, { label: "Teal" }], multiSelect: true },
  ] } : { question: "Sound?", options: ["Bell", "Chime"] }, claude);
  if (claude) {
    // Opened before its input is written, the row stays open as the full record takes it.
    progress("tool", "stream_event", { id: "read", state: "started", name: "read_app" });
    [...root.querySelectorAll(".progress-row details")].at(-1).open = true;
  }
  progress("tool", claude ? "assistant" : "item.started",
    { id: "read", state: "started", name: "read_app", details: { path: "index.html" } });
  check(document.activeElement === draft && [...root.querySelectorAll(".progress-row")].some((row) => row.textContent.includes("index.html")),
    "progress interrupted the pending answer");
  check([...root.querySelectorAll(".progress-row")].filter((row) => row.textContent.includes(w("stepRead"))).length === 1,
    runtime + " tool shown twice as it started");
  if (claude) {
    const row = [...root.querySelectorAll(".progress-row")].find((r) => r.textContent.includes(w("stepRead")));
    check(row.querySelector("details").open, "the step closed as its input came");
  }
  check(els.input.placeholder === w("askAgent", w("agent")), "the composer named a runtime before the turn had a session");
  second.querySelector("input[type=radio]").click();
  for (const choice of second.querySelectorAll("input[type=checkbox]")) choice.click();
  // The runtime can receive the answer and finish before the POST returns.
  delayedAnswers = Promise.withResolvers();
  await reply(second);
  check(first.isConnected && draft.value === "Cake <img>" && checked.checked && jump.checkVisibility(), "second answer reset the first card");
  await reply(first);
  check(!jump.checkVisibility(), "request shortcut still visible without questions");
  const skip = ask("c", claude ? { questions: [
    { question: "Anything else?", options: [{ label: "A" }, { label: "B" }] },
  ] } : { question: "Anything else?" }, claude);
  await reply(skip, true);
  ask("d", { question: "Timed out?" });
  emit("call_end", { id: "d", state: "expired" });
  check(!jump.checkVisibility(), "expired question still waiting");
  const answers = requests.slice(start).filter((r) => r.path === "/shell/turns/answer").map((r) => r.body);
  check(answers.map((a) => a.id).join() === "b,a,c" && answers[1].result === "Tea, Cake <img>", "crossed question answers");
  const sound = answers[0].result;
  if (claude) {
    check(sound.behavior === "allow" && !sound.updatedInput && sound.answers["Sound?"] === "Bell" &&
      sound.answers["Colors?"] === "Blue, Teal" && answers[2].result.behavior === "deny", "wrong native answers");
  } else check(sound === "Bell" && answers[2].error && !answers[2].result, "wrong shared answers");

  for (const allow of [true, false]) {
    const id = "net-" + allow;
    progress("tool", "start", { id, name: "deploy_app", state: "started" });
    emit("call", { id, name: "review_network", arguments: { app: "timer", addresses: [{ method: "POST", host: "api.example.test" }] } });
    const card = root.querySelector(".network-review");
    check(els.statusText.textContent.includes(w("approvalNeeded")) && card?.dataset.ask === id && card.textContent.includes(w("networkReview", "timer")) &&
      labelled(card, "POST  https://api.example.test") && card.querySelector(".primary").textContent === w("networkApprove"),
      "persistent access shown as an ordinary request");
    const decision = card.querySelector(allow ? ".primary" : "button:not(.primary)");
    const context = decision.getAttribute("aria-describedby")?.split(" ").map((id) => document.getElementById(id)?.textContent);
    check(context?.some((text) => text?.includes("POST") && text.includes("api.example.test")), "approval lacks the network destination");
    decision.focus();
    afterReading();
    decision.click();
    const answer = requests.at(-1);
    check(answer.path === "/shell/turns/answer" && answer.body.id === id && answer.body.result === allow,
      "network answer was not a boolean");
    emit("call_end", { id, state: allow ? "allowed" : "denied" });
    check(document.activeElement === els.input, "approval receipt lost the keyboard");
    progress("tool", "end", { id, name: "deploy_app", state: allow ? "completed" : "failed" });
    check(!card.isConnected && els.messages.textContent.includes(w(allow ? "networkAllowed" : "networkDenied", "timer")),
      "network decision not recorded");
  }

  const final = claude ? ["Timer ready.", "Enjoy your tea."] : ["Timer ready."];
  for (const block of final) message("last", block);
  emit("done", { ok: true, text: final.join("\n\n"), durationMs: 12000 });
  end.resolve();
  await stream;
  const verify = (list) => {
    const history = list.querySelectorAll(".question-history");
    const replies = [...list.querySelectorAll(".question-answer")].map((el) => el.textContent);
    const expected = claude ? ["Bell", "Blue, Teal", "Tea, Cake <img>"] : ["Bell", "Tea, Cake <img>"];
    check(history.length === 4 && history[0].textContent.includes("Sound?") && history[1].textContent.includes("What to time?") &&
      history[2].textContent.includes(w("questionSkipped")) && history[3].textContent.includes(w("requestEnded")) &&
      replies.length === expected.length && expected.every((text, i) => replies[i].endsWith(text)) &&
      !list.querySelector("img, .ask-card"), "lost or unsafe question history");
    check(list.lastElementChild.textContent.includes("0:12"), "missing elapsed time");
    for (const receipt of list.querySelectorAll('.progress-row[data-kind="network"]')) {
      check(receipt.nextElementSibling?.dataset.kind === "tool", "save appeared before network review");
    }
    const messages = [...list.querySelectorAll(".msg.agent .msg-text")].map((el) => el.textContent);
    check(messages.length === final.length + 1 && messages[0] === long && final.every((text, i) => messages[i + 1] === text),
      "lost or duplicated agent reply");
  };
  verify(els.messages);
  delayedAnswers.resolve();
  delayedAnswers = undefined;
  await nextTask();
  verify(els.messages);
  const resumed = new Conversation(conversationDom(key).els, options);
  resumed.renderMessages();
  verify(resumed.els.messages);
  chat.dispose();
  resumed.dispose();
  root.remove();
}

async function welcome() {
  query("#welcome-keep").click();
  await until(() => query("#welcome").hidden, "name not saved");
  check(!query("#welcome-error").closest("[hidden]") && query("#welcome-error").textContent === w("renameIcon") &&
    query("#welcome-error").title === "icon failed", "wrong words for an icon that kept its name");
  check(query("#apps-how").textContent === w("makeFirst"), "the empty home doesn't say how to begin");
  query("#to-edit").click();
  query("#to-make").click();
  check(query("#make-dialog").open, "New web app did not open");
  const name = query("#make-name");
  name.value = "🚀".repeat(60);
  name.dispatchEvent(new Event("input"));
  check(name.checkValidity() && (name.maxLength === -1 || name.maxLength >= 120), "valid name rejected");
  name.value = "ø".repeat(61);
  name.dispatchEvent(new Event("input"));
  check(!name.checkValidity(), "too-long name accepted");
  query("#make-cancel").click();
  query("#to-edit").click();
}

/** A View from New: made by hand, drawn without a script, and a picture on the home under its own heading. */
async function viewsFromNew() {
  const { drawView } = await import("/shell/js/view.js");
  const markup = "<img src=x onerror=alert(1)>";
  const drawn = drawView({ title: markup, sources: ["https://example.invalid/data"], items: [
    { name: markup, chart: { type: "line", unit: markup, labels: ["Jan", "Feb", "Mar", "Apr"], series: [{ name: markup, values: [1, null, 3, 4] }, { name: "b", values: [4, 3, 2, 1] }] } },
    { name: "Roads", chart: { type: "bar", labels: ["E18", markup], series: [{ name: "a", values: [50, -25] }] } },
    { name: "Table", table: { columns: ["Road", "Count"], rows: [["E18", "1 200"], [markup, ""]] } }] }, "nn-NO");
  const bars = [...drawn.querySelectorAll(".track i")].map((bar) => bar.getAttribute("style"));
  check(!drawn.querySelector("img, script, a, [onerror]") && drawn.querySelector("h1").textContent === markup, "content drawn as markup");
  check(drawn.querySelectorAll(".plot path").length === 2 && drawn.querySelector(".plot path").getAttribute("d").match(/M/g).length === 2, "a gap drawn as a value");
  check(bars.join(" ") === "left:33.333%;width:66.667% left:0%;width:33.333%", "bars: " + bars);
  check(drawn.querySelectorAll("td.n").length === 2 + 8 && drawn.querySelector(".numbers summary").textContent === "Vis tallene", "numbers not told as a table");

  check(query("#views").hidden && query("#apps-title").classList.contains("visually-hidden"), "a heading for no Views");
  query("#to-make").click();
  check(shows("#make-form") && !shows("#view-make") && query("#make-kind-app").checked, "New did not begin with a web app");
  query("#make-kind-view").click();
  check(!shows("#make-form") && shows("#view-make textarea") && query("#make-about").textContent === w("viewAbout"), "no View to ask for");
  const press = (word) => [...document.querySelectorAll("#view-make button")].find((b) => b.textContent === w(word)).click();
  query("#view-make textarea").value = "Traffic https://me:word@example.invalid";
  press("viewAskSend");
  check(query("#make-dialog").open && query("#view-make > .error-line").textContent === w("viewNoKeys"), "a key went to the chat");
  query("#view-make textarea").value = "Traffic";
  const type = (field, value) => {
    query("#view-source-" + field).value = value;
    query("#view-source-" + field).dispatchEvent(new Event("input"));
  };
  check(!shows("#view-source-name"), "a name asked for before there is an address");
  type("address", "https://example.invalid/?key=test-value");
  press("viewAskSend");
  await until(() => query(".source-picker .error-line").textContent === w("sourceBad"), "a refused source is hidden");
  check(query("#make-dialog").open && !sources.length, "a refused source went to the chat");
  type("address", "https://example.invalid/cars");
  type("name", "Cars <img>");
  query("#view-source-name").dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true }));
  await until(() => query(".source-list input:checked"), "a source wasn't added");
  check(sources[0].title === "Cars <img>" && !query(".source-list img") && !query("#view-source-address").value && !query(".source-picker .error-line").textContent,
    "wrong source, or left in its field");
  press("viewAskSend");
  await until(() => !query("#make-dialog").open, "a View wasn't asked for");
  const sent = [w("viewAskText", "Traffic"), w("sourceUse"), "- Cars <img>: https://example.invalid/cars"].join("\n");
  check(query("#chat-input").value.endsWith(sent), "the request lost its sources: " + query("#chat-input").value);
  query("#chat-input").value = "";
  location.hash = "";
  await until(() => !query("#chat-drawer").open, "Assistant stayed open");
  query("#to-make").click();
  await until(() => query("#make-sources .source-list li"), "a saved source isn't offered to a web app");
  check(!query("#make-sources input:checked"), "a saved source chosen by itself");
  query("#make-kind-view").click();
  check(!query("#make-sources").childElementCount, "two lists of sources");
  press("viewWrite");
  const fields = document.querySelectorAll("#view-make input");
  for (const [i, value] of ["Packing", markup, "Socks"].entries()) fields[i].value = value;
  press("preview");
  await until(() => query("#stage iframe.view-frame"), "the View did not open");
  const frame = query("#stage iframe.view-frame");
  check(frame.getAttribute("sandbox") === "" && !/<script|<img/.test(frame.srcdoc) && frame.srcdoc.includes("Socks"), "the View could run something");
  location.hash = "";
  await until(() => shows("#views") && query("#view-grid .doc-tile"), "no View on the home");
  check(!query("#apps-title").classList.contains("visually-hidden") && query("#view-grid .app-name").textContent === "Packing" &&
    !query("#app-grid .doc-tile") && query("#view-grid .view-picture").inert, "the two kinds are mixed");
  query("#view-grid .doc-tile").click();
  await until(() => query("#stage .view-strip"), "the tile did not open its View");
  query("#stage .view-strip .icon-button").click();
  await until(() => !query("#home").hidden && query("#views").hidden, "a closed temporary View stayed");
}

async function sourcesInSettings() {
  const root = query("#connectors");
  await showConnectors(root);
  check(!root.querySelector(".conn-at") && root.textContent.includes(w("sourcesNone")), "a source before any was added");
  query("#source-address").value = "https://example.invalid/?key=test-value";
  query(".source-new").requestSubmit();
  await until(() => root.querySelector(".error-line").textContent.includes(w("sourceBad")), "a refused source is hidden");
  check(query("#source-address").value.includes("test-value"), "a refused source took what was typed");
  query("#source-address").value = "https://example.invalid/cars?year=1";
  query(".source-new").requestSubmit();
  await until(() => root.querySelector(".conn-at")?.textContent === "https://example.invalid/cars?year=1", "a source without its address");
  const row = () => root.querySelector(".conn-at").closest(".conn-row");
  const button = (word) => [...row().querySelectorAll("button")].find((b) => b.textContent === w(word));
  check(!button("connSetKey") && button("connRemove"), "a source asks for a key");
  button("sourceRename").click();
  const field = row().querySelector("input.conn-key");
  check(field.value === "example.invalid", "no name to change");
  field.value = "Cars";
  button("save").click();
  await until(() => row().querySelector("strong").textContent === "Cars", "not renamed");
  const renamed = body("/shell/connectors/_you/cars/rename");
  check(renamed.title === "Cars" && renamed.revision === 1, "unversioned name");
  sources = [];
}

// A conversation shows what its own turn waits for, and the rest is left to Activity.
function heldInConversation() {
  const key = "held-test";
  sessionStorage.setItem(key, JSON.stringify({ running: { turn: key, lastId: "0" } }));
  const { root, els } = conversationDom(key);
  document.body.append(root);
  const chat = new Conversation(els, { key, body: {}, isStopped: () => false, empty: () => document.createElement("p") });
  const cards = [key, "another", undefined].map((turn) => ({ turn, el: document.createElement("article") }));
  const rest = holdInConversations(cards);
  check(rest.length === 2 && rest[0] === cards[1].el && cards[0].el.parentElement === els.held && els.held.checkVisibility(), "shown in the wrong place");
  check(els.statusText.textContent === w("approvalNeeded"), "waiting, and not said");
  root.hidden = true;
  check(holdInConversations(cards).length === 3 && !els.held.childElementCount, "held where nobody sees it");
  root.hidden = false;
  holdInConversations(cards);
  chat.finish({ ok: true, text: "Done" });
  check(els.held.hidden && !els.held.childElementCount, "a card outlived its turn");
  root.remove();
  chat.dispose();
}

async function settings() {
  location.hash = "settings";
  await until(() => query(".activity-text"), "no activity");
  check(query("#activity-list li:last-child .activity-text").textContent === w("act_installed", "Notes 1.0", w("fromFile")), "an installation not told in the page's language");
  check(query("#activity-list li:nth-child(2) .activity-text").textContent === w("act_requestDeclined", "mail_send", w("byStopped")), "a stopped task's request not told in the page's language");
  check(query("#activity-list li:nth-child(3) .activity-text").textContent === w("act_requestApproved", "mail_read", w("byRule")), "what a rule decided is not told in the page's language");
  check(query("#activity-list li:nth-child(4) .activity-text").textContent === w("act_changeDeclined", "Claude", "Notes", w("byYou")), "an AI chat's change that was declined is not told in the page's language");
  check(query(".activity-text").textContent === "second" && query(".activity-item .kind").textContent === w("kindTurn"),
    "wrong activity order or language");
  const input = query("#name-input");
  input.value = "X".repeat(61);
  input.dispatchEvent(new Event("input"));
  check(!input.checkValidity(), "long name accepted");
  location.hash = "";
  await until(() => !query("#home").hidden, "did not leave settings");
  location.hash = "settings";
  await until(() => !query("#settings").hidden, "did not return to settings");
  check(input.checkValidity() && input.value === "New", "invalid draft persisted across visits");
  renaming = Promise.withResolvers();
  input.value = "First edit";
  query("#name-form").requestSubmit();
  input.value = "Next edit";
  input.dispatchEvent(new Event("input"));
  renaming.resolve(json({ name: "First edit" }));
  await until(() => query("#home-title").textContent === "First edit", "name was not saved");
  check(input.value === "Next edit" && !query("#name-saved").textContent, "saved over a newer name");
  renaming = Promise.withResolvers();
  renaming.resolve(json({ error: "the name starts or ends with a dot" }, 422));
  input.value = "Next.";
  query("#name-form").requestSubmit();
  await until(() => !query("#name-error").hidden, "a refused name went unseen");
  check(query("#name-error").textContent === w("renameFailed") + w("nameBad"), "wrong words for a refused name: " + query("#name-error").textContent);
  location.hash = "";
  await until(() => !query("#home").hidden, "did not close settings");
}

// The first page says what waits and what has access. Every line leads to the page where it is changed.
async function settingsPages() {
  const shown = () => [...document.querySelectorAll("#settings [data-page]")].filter((el) => !el.hidden).map((el) => el.dataset.page);
  const open = async (hash, page) => {
    location.hash = hash;
    await until(() => shown().length && shown().every((p) => p === page), "no page " + page);
    check(query("#settings-pages a[aria-current]").hash === (page === "overview" ? "#settings" : "#settings=" + page), "wrong page marked");
  };
  const line = (title) => [...document.querySelectorAll(".overview-row")].find((el) => el.querySelector("strong").textContent === title);
  const says = (title) => line(title)?.querySelector(".muted").textContent;
  const device = { id: "x", label: "Kitchen", revision: 1, apps: ["a"], approved: true, connected: true };
  const state = { apps, joined: true, on: true, connected: true, ai: true, direct: false };
  push({ ...state, on: false, devices: [device] });
  await open("settings", "overview");
  await until(() => shows("#overview-access") && says(w("remoteTitle"))?.startsWith(w("connOff")), "devices that are off look on");
  check(says(w("aiTitle")) === w("aiNeedsHub"), "AI chats are hidden without a reason");
  line(w("remoteTitle")).focus();
  push({ ...state, devices: [device, { ...device, id: "y", label: "Guest", approved: false, connected: false }],
    assistants: [{ id: "c", label: "Chat", version: 1, approved: true }, { id: "n", label: "New chat", version: 1, asked: true }] });
  await until(() => says("Guest") === w("remoteEnterCode") && says("New chat") === w("aiEnterCode"), "requests missing from the first page");
  check(document.activeElement === line(w("remoteTitle")), "a line lost the keyboard when its state changed");
  check(says(w("remoteTitle")) === [w("overviewOn"), w("overviewApproved", "1"), w("overviewLive", "Kitchen")].join(" · ") &&
    says(w("aiTitle")) === "Chat" && shows("#overview-waiting-block"), "wrong access on the first page");
  await until(() => says(w("connTitle")) === "demo" && says(w("overviewReach")) === w("overviewNone"), "wrong connectors on the first page");
  check(document.querySelectorAll("#overview-activity .activity-item").length === 3, "latest activity missing");
  line("Guest").click();
  await until(() => shown().every((p) => p === "devices") && shows("#remote-devices"), "a line did not lead to its page");
  push(state);
  await open("settings=connectors", "connectors");
  await until(() => query("#connectors .conn-add"), "no connectors");
  check(query("#site-line").href === "https://example.com/" && query("#site-line").textContent === w("siteLine", "example.com"), "no way to the website");
  check(!query("#connectors .conn-app") && !query("#connectors").textContent.includes(w("connByApp")), "listed apps that use nothing");
  await open("settings", "overview");
  await until(() => !shows("#overview-waiting-block"), "an answered request stayed");
  location.hash = "";
  await until(() => !query("#home").hidden, "did not close settings");
}

/** The devices and AI chats are drawn anew each time something about them changes. What has the keyboard keeps it. */
async function keptPlace() {
  location.hash = "settings=devices";
  await until(() => shows("#remote-devices"), "no devices");
  const state = (revision, ids, more = []) => push({ apps, joined: true, on: true, connected: true, ai: true, direct: true, devices: [...more,
    { id: "x", label: "Kitchen", revision, apps: ids, approved: true }],
    assistants: [{ id: "kept", label: "Chat", version: revision, approved: true, manage: ids }] });
  const kitchen = () => query("#remote-devices li:last-child"), change = () => kitchen().querySelector("button");
  const drawn = async (...now) => {
    const row = kitchen();
    state(...now);
    await until(() => !row.isConnected && kitchen().querySelector("button"), "the devices were not drawn anew");
  };
  const at = (el, why) => check(document.activeElement === el, why + ": " + document.activeElement?.outerHTML.slice(0, 200));
  await drawn(1, ["a"]);
  // A device's apps, changed and saved, with the news of it before the answer; then left as they were.
  const phone = { id: "phone", label: "Phone", revision: 1, apps: ["a"], approved: true };
  for (const [press, revision] of [[".primary", 2], [".button", 3]]) {
    change().focus();
    change().click();
    check(query("#device-dialog").open, "a device's apps could not be changed");
    await drawn(revision, ["b"], [phone]);
    query("#device-dialog .dialog-actions " + press).click();
    await until(() => !query("#device-dialog").open, "the dialog stayed open");
    await browser(new Promise(requestAnimationFrame)); // which tells that it has closed
    at(change(), "the keyboard left the device with its dialog");
  }
  // What a chat may do, turned on.
  const chip = () => query("#remote-ai .conn-chip:nth-child(2)");
  granting = Promise.withResolvers();
  chip().focus();
  check(chip().getAttribute("aria-pressed") === "true", "wrong apps for a chat");
  chip().click();
  chip().click();
  at(chip(), "a choice lost the keyboard while it was saved");
  check(requests.filter((r) => r.path === "/shell/remote/assistants/kept/apps").length === 1, "a second choice was sent before the first was saved");
  await drawn(4, ["a"]);
  granting.resolve(json({}));
  await until(() => chip().getAttribute("aria-pressed") === "false" && !chip().ariaDisabled, "a choice wasn't shown as saved");
  at(chip(), "a choice lost the keyboard once it was saved");
  // A device forgotten elsewhere leaves the keyboard by the list.
  change().focus();
  push({ apps, joined: true, on: true, connected: true, ai: true, direct: true, devices: [], assistants: [] });
  await until(() => query("#remote-devices .remote-none"), "a forgotten device stayed");
  at(query("#remote-add"), "a forgotten device took the keyboard with it");
  location.hash = "";
  await until(() => !query("#home").hidden, "did not close settings");
}

/** A menu by its button opens over the page, one at a time, and closes by the button or a press beside it. */
async function menus() {
  location.hash = "";
  await until(() => !query("#home").hidden, "no home for the menus");
  const button = query("#to-remote"), menu = query("#remote-menu");
  check(!button.hidden || seat, "no sign for the menu");
  if (seat) return;
  const open = () => menu.matches(".open") && menu.getClientRects().length > 0;
  check(!open(), "a menu was open before it was asked for");
  button.click();
  await until(open, "a menu did not open");
  const at = menu.getBoundingClientRect();
  check(menu.contains(document.elementFromPoint(at.left + at.width / 2, at.top + 12)), "the page lies over its menu");
  button.click();
  await until(() => !open(), "a menu's button did not close it");
  if (role !== "legacy") return; // the browser's own takes only a real press and key
  button.click();
  check(open() && button.getAttribute("aria-expanded") === "true", "a menu does not say it is open");
  menu.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
  check(open(), "a press in a menu closed it");
  query("#home").dispatchEvent(new PointerEvent("pointerdown", { bubbles: true }));
  check(!open() && button.getAttribute("aria-expanded") === "false", "a press beside a menu left it open");
  button.click();
  menu.querySelector("input").focus();
  document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
  check(!open() && document.activeElement === button, "Escape left a menu open or lost the keyboard's place");
}

/** What the split draws over the panes, and in the bar where they are chosen: its lines, its menu and its picture. */
const splitPart = (selector) => query("#stage webapps-split")?.shadowRoot.querySelector(selector);
const picturePart = (k) => query("#mode-bar webapps-split-picture")?.shadowRoot.querySelector(`[data-k="${k}"]`);

async function resize() {
  const seen = () => requests.filter((r) => r.path.endsWith("/seen")).length;
  const preview = query("#live-preview");
  check(!preview.checked, "live preview must start off");
  query("#to-preview").click();
  check(query("#preview-pop.open .muted")?.getClientRects().length, "preview warning hidden");
  preview.click();
  check(query("#to-preview").getAttribute("aria-pressed") === "true", "preview status missing");
  location.hash = "split=cols&p=a,b";
  await until(() => splitPart(".line"), "no divider");
  check(!query("#preview-pop.open"), "preview menu stayed over the apps");
  const first = seen();
  check(first === (seat ? 0 : 2), "wrong /seen count");
  const [a, b] = document.querySelectorAll("#stage .app-frame");
  const before = b.src;
  apps[0].build = "edited";
  window.dispatchEvent(new Event("focus"));
  await until(() => new URL(a.src).searchParams.has("v"), "preview missed the published change");
  check(b.isConnected && before === b.src, "preview refreshed the other app");
  preview.click();
  // Without it, an app nobody has used shows its change by itself. One that was used waits for the person.
  const loads = (frame) => new URL(frame.src).searchParams.get("v");
  apps[1].build = "edited";
  window.dispatchEvent(new Event("focus"));
  await until(() => loads(b), "an unused app kept its old code");
  const shown = loads(a);
  a.focus();
  check(document.activeElement === a, "the app took no focus");
  apps[0].build = "edited again";
  window.dispatchEvent(new Event("focus"));
  await until(() => query(".new-version"), "a used app said nothing of its new version");
  const notice = query(".new-version");
  check(loads(a) === shown && notice.parentElement === a.parentElement && notice.textContent.includes(apps[0].name), "a used app was loaded again, or the wrong one told");
  notice.querySelectorAll("button")[1].click();
  check(!query(".new-version") && loads(a) === shown, "Not now loaded it");
  apps[0].build = "edited once more";
  window.dispatchEvent(new Event("focus"));
  await until(() => query(".new-version"), "the next version wasn't offered");
  query(".new-version .primary").click();
  check(!query(".new-version") && loads(a) !== shown && document.activeElement !== a, "the new version didn't load");
  const divider = splitPart(".line"), focused = () => divider.getRootNode().activeElement === divider;
  divider.focus();
  divider.dispatchEvent(new KeyboardEvent("keydown", { key: divider.classList.contains("v") ? "ArrowRight" : "ArrowDown" }));
  check(focused() && divider.getAttribute("aria-valuenow") === "52" && seen() === first, "resize navigated away");
  const old = location.hash;
  divider.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter" }));
  const range = splitPart("dialog[open] .size input");
  check(range?.value === "52" && range.getAttribute("aria-label") === divider.getAttribute("aria-label"), "wrong split range");
  range.value = "68";
  range.dispatchEvent(new Event("input"));
  check(divider.getAttribute("aria-valuenow") === "68" && location.hash === old, "slider navigated while dragging");
  range.dispatchEvent(new Event("change"));
  splitPart('[data-k="done"]').click();
  check(location.hash !== old && focused() && seen() === first, "slider did not commit and restore focus");
  location.hash = "";
  await until(() => !query("#home").hidden, "home not restored");
}

/** Apps get their places before they open, one of them twice, and are moved, closed and added once they have. */
async function arranging() {
  const panes = () => location.hash.replace(/&s=.*/, ""), open = () => query("#mode-bar .button.primary");
  const app = (id) => query('#app-grid [data-app="' + id + '"]'), frame = (key) => query('#stage .app-frame[data-pane="' + key + '"]');
  query("#to-split").click();
  check(query("#mode-bar webapps-split-picture") && open().disabled, "no picture of what is chosen");
  app("a").click();
  check(open().disabled && document.activeElement === app("a"), "one app was a split, or the keyboard is lost");
  picturePart("again-a").click();
  check(app("a").querySelector(".pick-mark").textContent === "1 2" && !open().disabled, "the same app can't be chosen twice");
  app("b").click();
  picturePart("pane-b").click();
  picturePart("swap").click();
  picturePart("pane-a").click();
  picturePart("place-main-right").click();
  check(app("b").querySelector(".pick-mark").textContent === "1", "an app isn't where it was put");
  open().click();
  await until(() => document.querySelectorAll("#stage .app-frame").length === 3, "the apps didn't open");
  check(panes() === "#split=main-right&p=b,a.2,a", "they lie otherwise: " + panes());
  check(frame("a.2").name === "a.2" && !frame("a").name && frame("a.2").title !== frame("a").title && frame("a.2").dataset.app === "a" &&
    new URL(frame("a.2").src).pathname === new URL(frame("a").src).pathname, "the second window of an app isn't one");
  const b = frame("b"), history = globalThis.history.length;
  splitPart(".handle").click();
  splitPart('[data-k="pane-b"]').click();
  splitPart('[data-k="swap"]').click();
  splitPart('[data-k="pane-a"]').click();
  check(panes() === "#split=main-right&p=a,a.2,b" && globalThis.history.length === history && frame("b") === b, "moving an app opened it anew, or is a page of its own in Back");
  splitPart('[data-k="pane-a.2"]').click();
  splitPart('[data-k="close-a.2"]').click();
  await until(() => !frame("a.2"), "it wasn't closed");
  check(panes() === "#split=cols&p=a,b" && frame("b") === b, "closing one changed another: " + panes());
  splitPart('[data-k="add"]').click();
  splitPart('[data-k="add-b"]').click();
  await until(() => frame("b.2"), "it wasn't added");
  check(panes() === "#split=grid&p=a,b,b.2" && frame("b") === b, "adding one changed another: " + panes());
  splitPart('[data-k="home"]').click();
  await until(() => !query("#home").hidden, "All apps did not leave the apps");
  check(!query("#stage .app-frame") && !splitPart("dialog").open, "the apps or their menu stayed");
}

async function assistantPanel() {
  const open = query("#to-chat");
  open.click();
  const drawer = query("#chat-drawer");
  await until(() => drawer.matches(":modal"), "Assistant did not open");
  check(document.activeElement === query("#chat-input") && drawer.querySelector(".conv .composer") &&
    !drawer.querySelector('[href="#create"], .creator-start, .app-editor'), "Assistant and Creator mixed");
  const rect = drawer.getBoundingClientRect();
  check(innerWidth - rect.right <= 20 && (innerWidth <= 660 || rect.left > 70), "Assistant left the right edge");
  const form = query("#work-form");
  const action = { name: "note", fields: ["task_id", "text"] };
  const manual = actionFields(action);
  const note = "\nFirst line\n" + "x".repeat(15000) + "\n  <last>  ";
  const inputs = manual.el.querySelectorAll("textarea");
  inputs[0].value = "one";
  inputs[1].value = note;
  const args = manual.read();
  const proposal = actionFields(action, args);
  args.text = "changed";
  form.replaceChildren(proposal.el);
  form.hidden = false;
  const last = form.querySelector("dd:last-child pre");
  check(!form.querySelector("textarea") && form.querySelector("dt").textContent === "task id" &&
    last.textContent === note && proposal.read().text === note && proposal.read().task_id === "one", "action review omitted or changed input");
  check(last.clientHeight > 0 && last.scrollHeight <= last.clientHeight + 1 && form.scrollHeight > form.clientHeight &&
    form.scrollWidth <= form.clientWidth + 1, "action review clipped values or scrolled inside a field");
  form.hidden = true;
  form.replaceChildren();
  await closeAssistant();
  await until(() => !drawer.open && document.activeElement === open, "Assistant did not return focus");
}

async function focusedWork() {
  const frame = (id) => query('iframe.app-frame[data-app="' + id + '"]');
  const launcher = (id) => frame(id)?.parentElement.querySelector("#open-work");
  const drawer = query("#chat-drawer");
  // Local tasks can all finish before the other renderer replies over
  // its port. Observe the resulting UI, including changes of focus target.
  function changed(condition, why) {
    if (condition()) return;
    return new Promise((resolve, reject) => {
      const observer = new MutationObserver(() => {
        if (!condition()) return;
        observer.disconnect();
        clearTimeout(deadline);
        resolve();
      });
      const deadline = setTimeout(() => {
        observer.disconnect();
        reject(new Error(why));
      }, 5000);
      observer.observe(document.body, { childList: true, subtree: true, attributes: true, characterData: true });
    });
  }
  function open(hash, id) {
    return new Promise((resolve) => {
      function ready(e) {
        const app = frame(id);
        if (!app || e.data !== "webapps.actions.ready" || e.source !== app.contentWindow ||
          e.origin !== new URL(app.src).origin) return;
        window.removeEventListener("message", ready);
        resolve();
      }
      window.addEventListener("message", ready);
      location.hash = hash;
    });
  }
  await open("app=a", "a");
  await changed(() => launcher("a"), "single app actions unavailable");
  // At an address of its own too: a phone steers by how it is held.
  const { featurePolicy } = frame("a");
  for (const use of ["accelerometer", "gyroscope", "gamepad", "fullscreen", "autoplay", "screen-wake-lock"]) {
    check(featurePolicy.allowsFeature(use), "an app's page can't use " + use);
  }
  check(!featurePolicy.allowsFeature("camera") && !featurePolicy.allowsFeature("microphone"), "an app's page was given a camera or microphone");
  // With a call waiting, the handle says so and opens on it.
  cards = [{ id: "held-a", box: "outbox", status: "pending", created: "2026-01-01", node: "fixture", app: "a",
    request: { effect: "write", action: "Send", digest: "a", payload: {} }, flags: [] }];
  document.dispatchEvent(new Event("visibilitychange"));
  await changed(() => launcher("a").getAttribute("aria-label").endsWith(w("waiting", "1")), "the handle didn't say a call waits");
  launcher("a").click();
  await changed(() => drawer.open && !query("#work-feed").hidden, "the panel opened away from what waits");
  cards = [];
  document.dispatchEvent(new Event("visibilitychange"));
  query("#chat-close").click();
  await changed(() => !drawer.open && !launcher("a").getAttribute("aria-label").includes(w("waiting", "1")), "the decided call still waits");
  const pick = query("#pick-work");
  const choice = (id) => query('#work-picker[open] button[data-app="' + id + '"]');
  check(pick.hidden, "single app asked for a destination");
  // Focus the child window, not the iframe element. A change between child
  // windows does not dispatch a focusin event to the parent.
  frame("a").contentWindow.focus();
  await open("split=cols&p=a,b", "b");
  check(launcher("a"), "background registration stole the launcher");
  splitPart(".line").focus();
  await changed(() => !pick.hidden, "no Assistant in an unfocused split");
  pick.focus();
  pick.click();
  await changed(() => choice("a") && choice("b"), "registered split apps missing from picker");
  check(!drawer.open && !query("#open-work"), "split chose a destination without a click");
  choice("a").click();
  check(drawer.open && query("#chat-title").textContent.includes("A") && query("#pane-chat").hidden,
    "picker opened the wrong conversation");
  const conversationA = drawer.querySelector(":scope > .conv:not([hidden])");
  query(".work-bar [aria-controls=work-form]").click();
  query("#work-form [type=submit]").click();
  await changed(() => query("#work-form [role=status]")?.textContent === '"a.localhost"', "picker crossed apps");
  query("#chat-close").click();
  check(document.activeElement === pick && !query("#open-work"), "picker lost focus or chose another app");
  frame("b").contentWindow.focus();
  await changed(() => launcher("b"), "launcher did not follow focus");
  launcher("b").focus();
  launcher("b").click();
  check(drawer.open && query("#chat-title").textContent.includes("B") && query("#pane-chat").hidden &&
    !query(".work-target"), "app drawer offered another destination");
  check(conversationA.hidden && drawer.querySelector(":scope > .conv:not([hidden])") &&
    !query("#work-form").textContent, "a different app inherited the previous conversation or result");
  query(".work-bar [aria-controls=work-form]").click();
  query("#work-form [type=submit]").click();
  await changed(() => query("#work-form [role=status]")?.textContent === '"b.localhost"', "wrong app handled the action");
  query("#chat-close").click();
  check(document.activeElement === launcher("b"), "launcher did not regain focus");
  launcher("b").click();
  frame("b").contentWindow.postMessage("retire", new URL(frame("b").src).origin);
  await changed(() => !drawer.open && !query("#open-work"), "retired app left the drawer or switched to another app");
  for (let i = 0; i < 3; i++) {
    frame("a").contentWindow.focus();
    await changed(() => launcher("a"), "other app lost its registration");
    frame("b").contentWindow.focus();
    await changed(() => !query("#open-work"), "unregistered app offered the other app's actions");
  }
  pick.click();
  check(choice("a") && !choice("b") && !drawer.open, "the remaining app was selected implicitly");
  const stale = choice("a");
  frame("a").contentWindow.postMessage("retire", new URL(frame("a").src).origin);
  await changed(() => !query("#work-picker[open]") && pick.hidden, "empty picker stayed open");
  stale.click();
  check(!drawer.open && !query("#open-work"), "a stale choice reopened the retired app");
  await joining(frame, changed);
  check(!body("/shell/turns"), "opening an app drawer started an agent");
}

/** An app has the person asked whether phones get in. Only they answer, for that app, and it hears that they did. */
async function joining(frame, changed) {
  const dialog = () => query("dialog.joining"), path = "/shell/remote/welcome/";
  const say = (id, text) => frame(id).contentWindow.postMessage(text, new URL(frame(id).src).origin);
  const put = (id) => requests.filter((r) => r.path === path + id && r.method === "PUT");
  const press = (i) => dialog().querySelectorAll("button")[i].click();
  window.postMessage({ type: "webapps.joining", again: true }, location.origin); // no app
  say("a", "join");
  await changed(dialog, "the person wasn't asked");
  check(dialog().textContent.includes(w("joinTitle", "A")) && dialog().contains(document.activeElement), "asked about another app, or out of the keyboard's way");
  press(1);
  check(dialog() && !put("a").length, "a press meant for the app answered");
  afterReading();
  press(0);
  check(!dialog() && !put("a").length, "Not now let devices in");
  // By itself it isn't asked about again, and a page that says it was pressed isn't believed.
  say("a", "join");
  say("a", "join again");
  say("b", "join");
  await changed(dialog, "the other app wasn't asked about");
  check(dialog().textContent.includes(w("joinTitle", "B")), "asked again after Not now");
  const heard = new Promise((resolve) => addEventListener("message", ({ source, data }) => {
    if (source === frame("b").contentWindow && data === "joined") resolve();
  }));
  afterReading();
  press(1);
  await heard;
  check(!dialog() && put("b").length === 1 && put("b")[0].body.on === true && put("b")[0].body.installation === apps[1].installation, "the app's switch wasn't set");
  check(document.activeElement === frame("b"), "the app lost the keyboard");
}

async function blankStarter() {
  apps[1].starter = true;
  window.dispatchEvent(new Event("focus"));
  await until(() => query('[data-app="b"]'), "no second app");
  location.hash = "app=b";
  await until(() => query(".starter .preview-empty button"), "reopened draft showed an empty page");
  check(!query(".app-frame") && query(".preview-empty").textContent.includes(w("draftHint")), "draft without explanation");
  query(".starter button").click();
  await until(() => query(".app-editor .preview-empty") && query(".editor-frame").hidden, "draft did not open in Creator");
  check(query(".editor-tab[aria-selected=true]").textContent === w("conversation") &&
    !query(".app-editor .messages").textContent.includes("current") && query("#messages").textContent.includes("current"), "mixed chat histories");
  query('.editor-tab[id$="-files"]').click();
  const editor = query(".panel-files textarea");
  await until(() => editor.value === "<body>\n</body>\n", "no starter file");
  const bodyText = "<h1>Hello</h1>\n" + " ".repeat(20000);
  editor.value = bodyText;
  editor.dispatchEvent(new Event("input"));
  query('.editor-tab[id$="-chat"]').click();
  query('.editor-tab[id$="-files"]').click();
  check(editor.value === bodyText, "draft lost when switching tabs");
  for (const why of ["fileBusy", "fileConflict"]) {
    query(".panel-files .primary").click();
    await until(() => query(".panel-files [role=status]").textContent === w(why), "refused save not reported: " + why);
    check(!query(".panel-files .primary").disabled, "a refused save can't be tried again: " + why);
  }
  const sent = requests.find((r) => r.path === "/shell/apps/b/source");
  check(sent.headers["X-WebApps-Installation"] === "second" && sent.body.fingerprint === "starter" &&
    editor.value === bodyText, "stale save lost text or identity");
  check(sent.body.edits.files[0].text === bodyText.replace("\n", "\r\n"), "a save changed how the file ends its lines");
  query('.editor-tab[id$="-chat"]').click();
  delete apps[1].starter;
  window.dispatchEvent(new Event("focus"));
  await until(() => !query(".preview-empty") && !query(".editor-frame").hidden, "draft hid a saved page");
  // Back at the starter the page before it is gone, not hidden, and what comes after is loaded once.
  const loaded = query(".editor-frame");
  apps[1].starter = true;
  window.dispatchEvent(new Event("focus"));
  await until(() => query(".app-editor .preview-empty"), "starter's preview missing");
  check(query(".editor-frame").hidden && query(".editor-frame") !== loaded && !query(".editor-frame").src, "the page before the starter stayed in its frame");
  delete apps[1].starter;
  window.dispatchEvent(new Event("focus"));
  await until(() => !query(".app-editor .preview-empty") && query(".editor-frame").src, "the page after the starter isn't shown");
  check(Number(new URL(query(".editor-frame").src).searchParams.get("v")) === Number(new URL(loaded.src).searchParams.get("v")) + 1, "the page was loaded more than once");
  // A locked app says so above what the lock stops, with the way to unlock it there, and never as an empty form.
  apps[1].locked = apps[1].starter = true;
  window.dispatchEvent(new Event("focus"));
  await until(() => shows(".editor-lock"), "the lock isn't said");
  check(query(".editor-lock p").textContent === w("lockedHere") && shows(".editor-lock button") &&
    query(".app-editor .preview-empty").textContent.includes(w("previewLocked")), "a locked app without the reason or the way out");
  query('.editor-tab[id$="-files"]').click();
  check(shows(".panel-files textarea") && query(".panel-files textarea").readOnly && query(".panel-files [role=status]").textContent === w("filesLocked"),
    "a lock hid what was read, or lets it be changed");
  const copy = editorAction("makeCopy"), posts = () => requests.filter((r) => r.path.endsWith("/copy")).length;
  check(copy.getAttribute("aria-disabled") === "true" && !copy.disabled && copy.textContent.includes(w("unlockFirst")), "a copy that can't be made doesn't say why");
  copy.click();
  check(!posts(), "a locked app was copied");
  query(".editor-lock button").focus();
  delete apps[1].locked;
  delete apps[1].starter;
  window.dispatchEvent(new Event("focus"));
  await until(() => !shows(".editor-lock"), "the lock stayed");
  check(document.activeElement === query(".editor-tab[aria-selected=true]") && !query(".panel-files textarea").readOnly &&
    query(".panel-files [role=status]").textContent !== w("filesLocked"), "unlocking lost the keyboard or left the files shut");
  // The name stays on screen without the panel.
  query(".editor-toggle").click();
  check(shows(".editor-bar h1") && query(".editor-side").hidden, "no heading without the panel");
  query(".editor-toggle").click();
  check(shows(".editor-head h1") && !query(".editor-bar h1"), "the heading did not come back");
  // Back is to the list, at the app that was left; the cross closes.
  check(query(".editor-bar button").textContent === w("backToList"), "the way back isn't first, or has another name");
  query(".editor-back").click();
  await until(() => location.hash === "#create" && document.activeElement === query('.creator-edit[data-edit="b"]'), "back did not lead to the app in the list");
  query('.creator-edit[data-edit="b"]').click();
  await until(() => shows(".app-editor"), "the app did not open again");
  query(".app-editor .close-pane").click();
  await until(() => document.activeElement === query("#to-creator"), "Creator did not return focus");
}

/** One of the actions under More in an app's editor. */
const editorAction = (word) => [...document.querySelectorAll('.editor-head [role="menuitem"]')].find((el) => el.querySelector(".menu-label").textContent === w(word));

async function creatorSplit() {
  query("button#to-creator").click();
  await until(() => location.hash === "#create" && query("#stage .creator-start"), "home did not open Creator");
  check(!query("#stage iframe") && document.activeElement === query(".creator-new"), "standalone Creator opened an app or lost focus");
  const listed = query('.creator-edit[data-edit="b"]');
  listed.focus();
  window.dispatchEvent(new Event("focus"));
  await until(() => !listed.isConnected, "Creator's list was not drawn anew");
  check(document.activeElement === query('.creator-edit[data-edit="b"]'), "Creator's list lost the keyboard");
  // Even a single installation can run beside its own editor.
  const installed = apps;
  apps = [installed[1]];
  location.hash = "";
  await until(() => !query("#home").hidden && !query('#app-grid [data-app="a"]') && query('#app-grid [data-app="b"]'), "single app not loaded");
  const split = query("#to-split");
  check(!split.disabled && !split.hidden, "one installation could not open Creator beside it");
  split.click();
  const creator = query("button#pick-creator");
  check(creator && !creator.hasAttribute("data-app") && creator.getAttribute("aria-pressed") === "false", "Creator presented as an installed app");
  creator.click();
  check(query("#pick-creator").getAttribute("aria-pressed") === "true" && query("#mode-bar button.primary").disabled,
    "Creator alone enabled a split");
  query('#app-grid [data-app="b"]').click();
  query("#mode-bar button.primary").click();
  const wall = await loadedApp("app missing from Creator split"), page = wall.contentDocument;
  check(query("#stage .creator-start"), "Creator did not open alongside the app");
  const panes = () => new URLSearchParams(location.hash.slice(1)).get("p");
  check(panes() === ":create,b" && query("#stage .creator-start .creator-new:enabled") &&
    document.querySelectorAll("#stage iframe").length === 1 && !requests.some((r) => decodeURIComponent(r.path).includes(":create")),
    "Creator missing actions or treated as an app");
  query(".creator-new").click();
  check(query("#make-dialog").open, "Creator did not offer a new app");
  query("#make-cancel").click();
  check(!query("#make-dialog").open && panes() === ":create,b" && wall.contentDocument === page, "cancelling left the split");
  query('.creator-start .creator-edit[data-edit="b"]').click();
  await until(() => query("#stage .app-editor .editor-frame"), "Creator did not open the editor");
  check(panes() === ":make=b,b" && !query(".creator-start") && new URL(query(".editor-frame").src).searchParams.has("second") &&
    query("#stage .app-frame") === wall && wall.contentDocument === page, "editing replaced or reloaded the running app");
  check(wall.allow.includes("fullscreen") && query(".editor-frame").allow === wall.allow, "the preview may do less than the app");
  query(".editor-head summary").click();
  editorAction("lock").click();
  check(!query(".editor-head details").open && document.activeElement === query(".editor-head summary"), "the menu stayed open, or lost the keyboard");
  await until(() => !query(".editor-head .error-line").hidden, "a refused lock went unseen");
  check(query(".editor-head .error-line").textContent === w("lockError") + w("makeBusy"), "wrong words while the app is worked on: " + query(".editor-head .error-line").textContent);
  replaced = true;
  await until(() => editorAction("lock").getAttribute("aria-disabled") === "false", "the lock can't be tried again");
  editorAction("lock").click();
  await until(() => !query(".editor-head .error-line").hidden, "a lock refused again went unseen");
  check(query(".editor-head .error-line").textContent === w("lockError") + "the app was replaced, reload it", "an app that was replaced is told as worked on: " + query(".editor-head .error-line").textContent);
  editorAction("share").click();
  await until(() => query(".editor-head .error-line").textContent === w("noContact"), "wrong words for a package that was cut off");
  apps = installed;
  location.hash = "";
  await until(() => !query("#home").hidden && query('#app-grid [data-app="a"]'), "apps not restored after Creator");
}

async function freshHome() {
  const asked = () => requests.some((r) => r.path === "/shell/runtimes");
  const refresh = () => window.dispatchEvent(new Event("focus"));
  const poll = () => document.dispatchEvent(new Event("visibilitychange"));
  await until(() => shows("#apps-empty"), "new home not ready");
  check(!shows("#to-chat") && !shows("#to-make") && !query("#to-creator") && shows("#to-add"), "a part shows before it is turned on");
  check(query("#apps-how").textContent === w("addFirst"), "the empty home names something that isn't there");
  // The tour names only what is there.
  const steps = [];
  for (let next = query("#tour .primary"); next?.isConnected && shows("#tour"); next = query("#tour .primary")) {
    steps.push(query("#tour-title").textContent + ": " + query("#tour-text").textContent);
    next.click();
  }
  check(steps.join("\n") === [w("addTitle") + ": " + w("addFirst"), w("edit") + ": " + w("deleteHint"),
    w("settings") + ": " + w("tourSettingsMore")].join("\n"), "tour: " + steps.join("\n"));
  for (const hash of ["create", "chat"]) {
    location.hash = hash;
    await nextTask();
    check(shows("#home") && !query(".creator-start") && !query("#chat-drawer").open, hash + " opened by its address");
  }
  // What waits for the person shows without an agent.
  cards = [{ id: "held", box: "outbox", status: "pending", created: "2026-01-01", node: "fixture",
    request: { effect: "write", action: "Send", digest: "a", payload: {} }, flags: [] }];
  poll();
  await until(() => shows("#to-chat"), "a waiting request was hidden");
  check(query("#to-chat").title === w("activity") && query("#to-chat").getAttribute("aria-label").startsWith(w("activity")), "named an assistant that is off");
  query("#to-chat").click();
  await until(() => query("#chat-drawer").matches(":modal"), "waiting request did not open");
  await until(() => shows("#held-cards > *"), "waiting request missing from its panel");
  check(!shows("#composer") && !shows(".work-activity") && query("#chat-title").textContent === w("activity"), "a conversation without an agent");
  cards = [];
  poll();
  await until(() => query("#badge-chat").hidden, "the decided request still waits");
  check(query("#chat-drawer").open, "the panel closed by itself");
  await closeAssistant();
  await until(() => !query("#chat-drawer").open && !shows("#to-chat") && document.activeElement === query("#to-settings"), "the panel did not go with its last request");
  check(!asked(), "looked for agents before the settings opened");
  // Creator, in the settings.
  const back = async (hash, selector) => {
    location.hash = hash;
    await until(() => shows(selector), "no " + selector);
  };
  await back("settings", "#part-codex");
  check(!query("#part-creator").checked && !query("#part-claude-code").checked && !query("#part-claude-code").disabled, "wrong switches");
  check(!query("#part-codex").disabled && query("#part-codex-about").textContent === w("partNoPath", "Codex"), "wrong words for an agent without a path");
  missing = true;
  query("#part-codex").focus();
  query("#part-codex").click();
  await until(() => !query("#parts-error").hidden && !query("#part-codex").checked, "an agent that isn't here shows as on");
  check(document.activeElement === query("#part-codex"), "a switch lost the keyboard when it was used");
  check(query("#parts-error").textContent === w("partNotFound", "Codex"), "wrong words for a program that wasn't found");
  missing = false;
  let used = query("#part-creator");
  used.click();
  await until(() => !used.isConnected && query("#part-creator").checked, "Creator stayed off");
  check(JSON.stringify(requests.findLast((r) => r.path === "/shell/parts" && r.method === "PUT")?.body) === '{"creator":true}', "another part was changed");
  await heldPress();
  apps = [app("a", "first")];
  await back("", "#to-creator");
  check(shows("#to-make") && !shows("#to-chat"), "Creator did not show by itself");
  refresh();
  await until(() => query('[data-app="a"]'), "app missing");
  await back("make=a", ".panel-files");
  const tab = (name) => query('.editor-tab[id*="tab-' + name + '"]');
  check(shows("#" + tab("chat").id) && tab("files").getAttribute("aria-selected") === "true", "Creator opened on a conversation without an agent, or hid it");
  tab("files").dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowLeft", bubbles: true }));
  check(document.activeElement === tab("chat") && shows(".panel-chat > .chat-empty") && !shows(".panel-chat .composer") &&
    query(".panel-chat > .chat-empty").textContent.includes(w("talkOff")), "a conversation that is off isn't explained");
  query(".panel-chat > .chat-empty button").click();
  await until(() => document.activeElement === query("#part-codex") || document.activeElement === query("#part-claude-code"), "the settings did not open at the agents");
  check(location.hash === "#settings" && query("#settings-home").textContent === w("backTo", "A") && query("#settings-home").hash === "#make=a", "no way back from the settings");
  query("#settings-home").click();
  await until(() => location.hash === "#make=a" && document.activeElement === tab("chat"), "the settings did not lead back to the conversation");
  // The agent the person has. The other one isn't offered.
  await back("settings", "#part-claude-code");
  await until(() => !query("#part-claude-code").disabled, "agent unavailable");
  refusing = "Claude Code is working. Let it finish or stop it first";
  query("#part-claude-code").click();
  await until(() => !query("#parts-error").hidden && !query("#part-claude-code").checked, "a refusal went unseen, or shows as made");
  check(query("#parts-error").textContent === w("partWorking", "Claude Code") && !parts.agents.length, "wrong words for a refusal: " + query("#parts-error").textContent);
  refusing = "";
  used = query("#part-claude-code");
  used.click();
  await until(() => !used.isConnected && query("#part-claude-code").checked && parts.agents.length, "agent stayed off");
  check(query("#parts-error").hidden, "an old error stayed");
  await back("make=a", ".editor-tabs");
  check(shows(".panel-chat .composer") && !shows(".panel-chat > .chat-empty"), "the conversation stayed off with an agent on");
  await back("", "#to-chat");
  await back("settings", "#settings-home");
  check(query("#settings-home").textContent === w("apps") && query("#settings-home").getAttribute("href") === "#", "the settings lead somewhere else than the home");
  await back("", "#to-chat");
  check(query("#to-chat").title === w("chat"), "the assistant kept the other name");
  query("#to-chat").click();
  await until(() => shows("#composer") && query("#chat-input").placeholder === w("askAgent", "Claude Code") && query("#chat-note").hidden, "no assistant");
  check(!query('#pane-chat [role="radiogroup"]'), "offered a choice of driver");
  await closeAssistant();
  // Off in another window: gone here as well.
  parts = { creator: false, agents: [] };
  refresh();
  await until(() => !shows("#to-chat") && !query("#to-creator") && !shows("#to-make"), "a part stayed after it was turned off");
  query("#to-edit").click();
  check(query('[data-app="a"]').getAttribute("href") === "#app=a" && query("#delete-tile-a") && !query(".edit-mark") &&
    query("#mode-bar").textContent.includes(w("deleteHint")), "Edit offers a change without Creator");
}

/** Leaving a program's path by pressing a switch sends the path. The switch is still there when the press ends, and what it says is sent next. */
async function heldPress() {
  const read = () => requests.filter((r) => r.path === "/shell/runtimes").length;
  const sent = () => requests.filter((r) => r.path === "/shell/parts" && r.method === "PUT").map((r) => JSON.stringify(r.body));
  const path = query("#part-codex-program"), creator = query("#part-creator");
  const press = (type) => creator.dispatchEvent(new PointerEvent(type, { bubbles: true }));
  const reads = read(), sends = sent().length;
  path.focus();
  path.value = "/opt/codex";
  press("pointerdown");
  path.dispatchEvent(new Event("change"));
  creator.focus();
  await until(() => read() > reads, "the path was not saved");
  await nextTask();
  press("pointerup");
  creator.click();
  await until(() => query("#part-codex-program").value === "/opt/codex" && !query("#part-codex-program").isSameNode(path), "the saved path was not shown");
  check(sent().slice(sends).join() === '{"paths":{"codex":"/opt/codex"}},{"creator":false}', "a press while a path was saved was lost: " + sent().slice(sends));
  check(!query("#part-creator").checked && document.activeElement === query("#part-creator"), "the pressed switch lost its state or the keyboard");
  // A path pasted from the menu of a right click: on a Mac nothing says that the button was let go.
  const pasted = query("#part-codex-program");
  pasted.dispatchEvent(new PointerEvent("pointerdown", { bubbles: true, button: 2 }));
  pasted.dispatchEvent(new MouseEvent("contextmenu", { bubbles: true, button: 2 }));
  pasted.value = "/opt/pasted";
  pasted.dispatchEvent(new Event("change"));
  await until(() => !pasted.isConnected && query("#part-codex-program").value === "/opt/pasted", "a pasted path was not shown as saved");
  // What is typed in a field stays when the list is read again, as when the window is shown again.
  query("#part-codex-program").focus();
  query("#part-codex-program").value = "/opt/co";
  const again = read(), field = query("#part-codex-program");
  window.dispatchEvent(new Event("focus"));
  await until(() => read() > again && !field.isConnected, "the parts were not read again");
  check(query("#part-codex-program").value === "/opt/co" && document.activeElement === query("#part-codex-program"), "a path being typed was lost");
  query("#part-codex-program").dispatchEvent(new Event("change"));
  await until(() => query("#part-codex-program").value === "/opt/co", "the path was not saved again");
  const last = query("#part-creator");
  last.click();
  await until(() => !last.isConnected && query("#part-creator").checked, "Creator stayed off after the presses");
  query("#part-codex-program").value = "codex";
  query("#part-codex-program").dispatchEvent(new Event("change"));
  await until(() => !query("#parts-error").hidden, "a refused path went unseen");
  check(query("#parts-error").textContent === w("partBadPath"), "wrong words for a refused path: " + query("#parts-error").textContent);
}

async function noCreator() {
  check(!query("#to-creator"), "non-owner received Creator on the home");
  query("#to-split").click();
  check(!query("#mode-bar").hidden && !query("#pick-creator"), "non-owner received Creator");
  location.hash = "split=cols&p=a,:create";
  await until(() => location.hash === "#app=a" && query("#stage .app-frame"), "non-owner retained a Creator route");
  check(!query("#stage .creator-start, #stage .app-editor") && document.querySelectorAll("#stage iframe").length === 1,
    "non-owner opened Creator by address");
}

async function deleteApp() {
  const target = { ...app("c", role === "legacy" ? undefined : "third"), name: "Locked C", locked: true };
  const key = editorKey(target.id, target.installation);
  const tile = () => query('#app-grid [data-app="c"]');
  const remove = () => tile()?.parentElement.querySelector("button.delete-app");
  const sent = () => requests.filter(r => r.path === "/shell/apps/c" && r.method === "DELETE");
  apps.push(target);
  window.dispatchEvent(new Event("focus"));
  await until(tile, "locked app missing");
  sessionStorage.setItem(key, "{}");
  sessionStorage.setItem(key + "/messages", JSON.stringify([{ role: "user", text: "private draft" }]));
  check(!query(".delete-app"), "delete outside Edit");
  query("#to-edit").click();
  const controls = document.querySelectorAll(".delete-app");
  check(controls.length === apps.length && [...controls].every(b => b.previousElementSibling?.matches(".app-tile[data-app]"))
    && remove()?.getAttribute("aria-label")?.includes(target.name), "delete missing or offered for a built-in");
  const open = () => {
    remove().click();
    const dialog = query("#delete-app-dialog[open]");
    check(dialog?.textContent.includes(target.name) && !dialog.querySelector("input"), "delete target unclear");
    const cancel = dialog.querySelector("button[type=button]");
    check(cancel && document.activeElement === cancel, "cancel was not focused");
    return { dialog, cancel, confirm: dialog.querySelector("button[type=submit]") };
  };
  open().cancel.click();
  check(!query("#delete-app-dialog[open]") && !sent().length && sessionStorage.getItem(key), "cancel deleted the app or chat");
  deleting = Promise.withResolvers();
  const stale = open();
  stale.confirm.click();
  stale.confirm.click();
  await until(() => sent().length, "delete not submitted");
  const [request] = sent();
  check(sent().length === 1 && request.headers["X-WebApps-Installation"] === (target.installation ?? "") &&
    request.body.build === target.build && request.body.confirm === true && Object.keys(request.body).length === 2,
    "duplicate or unscoped delete");
  deleting.resolve(json({ error: "private server detail" }, 409));
  await until(() => stale.dialog.querySelector("[role=alert]")?.textContent, "stale delete went unreported");
  check(stale.dialog.open && stale.confirm.disabled && !document.body.textContent.includes("private server detail") &&
    tile() && sessionStorage.getItem(key), "stale delete leaked details or removed the app or chat");
  stale.cancel.click();
  target.name = "Updated C";
  target.build = "updated";
  window.dispatchEvent(new Event("focus"));
  await until(() => tile()?.textContent.includes(target.name), "changed app not refreshed");
  deleting = Promise.withResolvers();
  open().confirm.click();
  await until(() => sent().length === 2, "fresh confirmation ignored");
  check(sent()[1].body.build === target.build, "delete retained stale build");
  apps.pop();
  if (role === "legacy") {
    deleting.resolve(json({ cleanupPending: true }, 202));
    await until(() => !tile() && query("#delete-app-dialog[open] [role=alert]")?.textContent, "cleanup warning missing");
    query("#delete-app-dialog button[type=button]").click();
  } else {
    deleting.resolve(new Response(null, { status: 204 }));
  }
  await until(() => !query("#delete-app-dialog[open]") && !tile(), "delete did not refresh the grid");
  check(!sessionStorage.getItem(key) && query('#app-grid [data-app="a"]'), "delete kept chat or removed another app");
  if (query("#to-edit").getAttribute("aria-pressed") === "true") query("#to-edit").click();
}

async function layoutOrReplacement() {
  if (seat) {
    check(query("#to-edit").hidden && !query(".delete-app"), "Edit available to a read-only device");
    query("#to-split").click();
    check(!query("#pick-creator"), "read-only device received Creator");
    query('[data-app="a"]').click();
    query('[data-app="b"]').click();
    [...document.querySelectorAll("#mode-bar .mode-actions > button")].find((button) => button.textContent === w("pickSave")).click();
    check(query("#view-dialog").open, "view name dialog missing");
    query("#view-name").value = "Together";
    query("#view-save").click();
    await until(() => query(".view-tile + button"), "no removal beside saved layout");
    const tile = query(".view-tile");
    tile.focus();
    window.dispatchEvent(new Event("focus"));
    await until(() => !tile.isConnected, "the home was not drawn anew");
    check(document.activeElement === query(".view-tile"), "a saved layout lost the keyboard");
    query(".view-tile + button").click();
    await until(() => !query(".view-tile") && !views.length, "could not remove layout");
    edit = true;
    window.dispatchEvent(new Event("focus"));
    await until(() => !query("#to-edit").hidden, "device did not gain Edit");
    query("#to-edit").click();
    check(query("#app-grid .edit-mark") && !query(".delete-app"), "editing device gained delete");
    query("#to-edit").click();
    await noCreator();
    location.hash = "make=a";
    await until(() => query(".editor-frame"), "device could not open the editor");
    check(!query(".panel-files, #open-work, .work-target, #work-feed"), "device gained owner actions");
    edit = false;
    window.dispatchEvent(new Event("focus"));
    await until(() => query("#to-edit").hidden && !query(".editor-frame") && !query("#home").hidden, "editor survived revocation");
  } else {
    await blankStarter();
    await creatorSplit();
    const key = editorKey("a", "first");
    check(key === prefix + "make-a:first", "editor storage belongs to another profile");
    sessionStorage.setItem(key, "{}");
  sessionStorage.setItem(key + "/messages", JSON.stringify([{ role: "user", text: "old message" }]));
    await deleteApp();
    location.hash = "make=a";
    await until(() => query(".app-editor .messages")?.textContent.includes("old message"), "editor not loaded");
    query('.editor-tab[id$="-history"]').click();
    await until(() => query(".version"), "no versions");
    const named = [...document.querySelectorAll(".version-text strong")].map((el) => el.textContent).join("|");
    check(named === ["latest", w("creator"), w("chat") + ": a chart", w("vAsWas"), "older"].join("|"), "a version has the shell's words: " + named);
    query(".version:last-child button").click();
    query('.editor-tab[id$="-history"]').click();
    query(".version:first-child button").click();
    await until(() => query(".changes-head")?.textContent.includes("latest"), "no latest changes");
    for (const request of requests.filter(({ path }) => path.startsWith("/shell/apps/a/revisions")))
      check(request.headers["X-WebApps-Installation"] === "first", "editor history omitted its installation");
    older.resolve({ ok: true, text: async () => '{"files":[]}' });
    await nextTask();
    check(query(".changes-head").textContent.includes("latest"), "stale changes replaced current selection");
    const old = query(".editor-frame");
    apps[0] = app("a", "replacement");
    window.dispatchEvent(new Event("focus"));
    await until(() => query(".editor-frame")?.src.includes("replacement"), "frame retained previous URL");
    check(!old.isConnected && !sessionStorage.getItem(key) && !query(".app-editor .messages").textContent.includes("old message"),
      "previous installation's editor retained");
    apps[0] = { ...apps[0], url: "/frame?new-origin" };
    window.dispatchEvent(new Event("focus"));
    await until(() => query(".editor-frame")?.src.includes("new-origin"), "frame retained previous origin");
  }
}

/** Ends what the page gives up in time when the test says so, until it is let go. */
function limits() {
  const { setTimeout } = window;
  const begun = [];
  window.setTimeout = (run, ms, ...rest) => ms === 30_000 ? begun.push(run) : setTimeout(run, ms, ...rest);
  return { begun, end() { for (const run of begun.splice(0)) run(); }, letGo() { window.setTimeout = setTimeout; } };
}

/** The page opened by an app's address before the list of apps can be read, and a later read that fails. */
async function lateList() {
  const poll = () => document.dispatchEvent(new Event("visibilitychange"));
  await until(() => shows("#apps-error"), "a list that couldn't be read left the page empty");
  check(shows("#home") && !shows("#apps-empty") && location.hash === "#app=a", "no apps claimed, or the address lost");
  await until(() => requests.some((r) => r.path === "/shell/apps?status"), "the list was not asked for again");
  await nextTask(); // that one failed too
  listAway = false;
  poll();
  await loadedApp("the app did not open once the list could be read");
  listAway = true;
  location.hash = "";
  await until(() => shows("#apps-error") && query('[data-app="a"]'), "a failed read went unseen, or took the apps with it");
  listAway = false;
  poll();
  await until(() => !shows("#apps-error"), "the error stayed after the list was read");

  // An answer that never comes is given up, and the list is asked for again.
  const lists = () => requests.filter((r) => r.path === "/shell/apps?status").length;
  const limit = limits();
  lost = "/shell/apps";
  await until(() => { poll(); return limit.begun.length; }, "the list was read without a limit");
  const asked = lists();
  poll();
  check(lists() === asked, "the list was asked for twice at once");
  lost = "";
  limit.end();
  await until(() => { poll(); return lists() > asked; }, "an answer that never came kept the list from being asked for again");
  limit.letGo();
}

/** The shell updated while this window is open: a window that loaded again by itself would end the test. */
async function updatedShell() {
  location.hash = "";
  await until(() => shows("#home"), "home not restored");
  const told = () => query("body > .new-version");
  const lists = () => requests.filter((r) => r.path === "/shell/apps?status").length;
  const answered = async () => {
    const before = lists();
    await until(() => {
      document.dispatchEvent(new Event("visibilitychange")); // unheard while an answer is awaited
      return lists() > before;
    }, "the list was not asked for again");
    for (let i = 0; i < 5; i++) await nextTask();
  };
  pageBuild = "first";
  await answered();
  check(!told(), "an update told of before there was one");
  pageBuild = "second";
  await answered();
  check(told()?.textContent.includes(w("shellUpdated")), "a window left open over an update said nothing of it");
  const [again, later] = told().querySelectorAll("button");
  check(again.textContent === w("reload"), "no way to load the window again");
  later.click();
  await answered();
  check(!told(), "Not now did not last");
  pageBuild = "third";
  await answered();
  check(document.querySelectorAll("body > .new-version").length === 1, "the next update went unsaid");
  told().querySelectorAll("button")[1].click();
}

/** A device that an invitation led to a page of an app: it opens there, and again when it is loaded again. Once it has
 *  been at the home, the app's tile opens the app, also when it is loaded again. */
const invitedAt = "https://a" + "b".repeat(26) + ".pages.invalid";
async function invitedDevice() {
  const load = Number(sessionStorage.getItem("load"));
  const again = () => {
    sessionStorage.setItem("load", load + 1);
    location.reload();
    return new Promise(() => {});
  };
  const opened = async () => {
    await until(() => query("iframe[data-page]"), "the app was not asked for a page");
    window.dispatchEvent(new MessageEvent("message", { data: "webapps:opened", origin: invitedAt, source: query("iframe[data-page]").contentWindow }));
    return new URL(query('.app-frame[data-app="a"]').src);
  };
  const home = async () => {
    if (standalone) await wentBack(() => history.back());
    else location.hash = "";
    await until(() => shows("#home"), "no way from the app to the home");
  };
  const tile = async () => {
    await until(() => query('[data-app="a"]'), "home not ready");
    query('[data-app="a"]').click();
  };
  if (load === 2) await tile();
  const page = await opened();
  check(location.hash === "#app=a" && !location.search, "the invitation shows in the address");
  if (load > 1) check(page.href === invitedAt + "/.webapps/launch", load > 2 ? "loaded again, the app opened the invitation" : "the app's tile opened the invitation");
  else check(page.origin === invitedAt && new URLSearchParams(page.hash.slice(1)).get("room") === invitedAt + "/apps/a/phone.html#space=1&key=2",
    load ? "loaded again, the device left the invitation's page" : "the invitation opened another page");
  if (load === 1) {
    await home();
    await tile();
    check((await opened()).href === invitedAt + "/.webapps/launch", "after the home, the app's tile opened the invitation");
    await home();
  }
  if (load < 3) return again();
}

async function pairedWindow() {
  query('[data-app="b"]').click();
  await until(() => query(".app-opening button"), "failed connection did not offer Retry");
  check(!query(".app-frame") && query(".app-opening").textContent.includes(w("appUnreachable")), "failed launch was blank");
  offlineApp = false;
  query(".app-opening button").click();
  await until(() => query('.app-frame[data-app="b"]'), "device did not open the selected app");
  const frame = query(".app-frame");
  const edge = query(".stage-edge");
  const menu = query(".stage-nav");
  check(frame.src === apps[1].url && edge.getClientRects().length && !query(".stage-creator"), "wrong device controls");
  edge.click();
  const retry = menu.querySelector(".stage-retry");
  check(menu.open && retry?.getClientRects().length && retry.textContent === w("retry"), "no Retry on a blank app");
  retry.click();
  check(await loadedApp("Retry did not reopen the app") === frame, "Retry replaced the selected frame");
  check(!menu.open && frame.contentWindow.location.search === "?second", "Retry opened another app");
  edge.click();
  query(".stage-home").click();
  check(!query("#home").hidden && !menu.open && !query(".app-frame"), "device could not return to All apps");
  awayApp = true;
  localStorage.setItem("webapps-kept", JSON.stringify({ b: { origin: location.origin, build: "1" } }));
  query('[data-app="b"]').click();
  await until(() => query('.app-frame[data-app="b"]'), "a kept app did not open while a gateway said its computer was away");
  check(query(".app-frame").src === location.origin + "/apps/b/", "a kept app opened from elsewhere");
  awayApp = false;
  const home = async () => {
    await wentBack(() => history.back());
    await until(() => !query("#home").hidden, "did not return from the app");
  };
  await home();
  // Its copy opens after four seconds without an answer, and gives way to the app when the computer answers.
  const { setTimeout } = window;
  window.setTimeout = (run, ms, ...rest) => setTimeout(run, ms === 4000 ? 0 : ms, ...rest);
  let answer;
  answeredApp = new Promise((done) => { answer = done; });
  query('[data-app="b"]').click();
  await until(() => query('.app-frame[data-app="b"]')?.src === location.origin + "/apps/b/", "a kept app waited for a slow computer");
  window.setTimeout = setTimeout;
  answer(Object.defineProperty(new Response(null), "type", { value: "opaque" }));
  await until(() => query('.app-frame[data-app="b"]').src === apps[1].url, "the copy stayed when the computer answered");
  await home();
  // So it does for an app at an address of its own, and for one that the computer says isn't there.
  const slowly = async (reply) => {
    window.setTimeout = (run, ms, ...rest) => setTimeout(run, ms === 4000 ? 0 : ms, ...rest);
    answeredApp = new Promise((done) => { answer = done; });
    query('[data-app="b"]').click();
    await until(() => query('.app-frame[data-app="b"]')?.src === location.origin + "/apps/b/", "a kept app waited for a slow computer");
    window.setTimeout = setTimeout;
    answer(reply);
  };
  await slowly(new Response(null, { status: 204, headers: { "X-WebApps-Page": location.origin } }));
  await until(() => query("iframe[data-page][hidden]") && !query(".app-frame"), "the copy stayed when the computer answered through a hub");
  window.dispatchEvent(new MessageEvent("message", { data: "webapps:opened", origin: location.origin, source: query("iframe[data-page]").contentWindow }));
  check(query('.app-frame[data-app="b"]').src === location.origin + "/.webapps/launch", "the app did not take its copy's place");
  await home();
  await slowly(new Response(null, { status: 404 }));
  await until(() => query(".app-opening")?.textContent.includes(w("viewGone")) && !query(".app-frame"), "a copy stood in for a refusal");
  localStorage.removeItem("webapps-kept");
  await home();
  // An app at an address of its own opens once the page beside it, which the device doesn't show, says it can.
  answeredApp = new Response(null, { status: 204, headers: { "X-WebApps-Page": location.origin } });
  query('[data-app="b"]').click();
  await until(() => query("iframe[data-page][hidden]"), "nothing opens an app at its own address");
  check(query(".app-opening") && !query(".app-frame"), "the app was shown before it could open");
  window.dispatchEvent(new MessageEvent("message", { data: "webapps:opened", origin: location.origin, source: query("iframe[data-page]").contentWindow }));
  check(query('.app-frame[data-app="b"]').src === location.origin + "/.webapps/launch" && !query(".app-opening"), "the app did not open at its own address");
  answeredApp = undefined;
  await home();
  location.hash = "split=rows&p=a,b";
  await until(() => document.querySelectorAll(".app-frame").length === 2, "no device split");
  edge.click();
  check(menu.open && retry.hidden, "ambiguous Retry on a split");
}

async function installedWindow() {
  check(["#home .bar", "#settings .bar", "#chat-drawer"].every((s) =>
    parseFloat(getComputedStyle(query(s)).paddingTop) >= 48), "header controls under status bar");
  const edge = query(".stage-edge");
  const menu = query(".stage-nav");
  check(edge && !edge.getClientRects().length, "handle visible on overview");
  const open = async () => {
    query('[data-app="a"]').click();
    const frame = await loadedApp("app did not load");
    check(frame.getBoundingClientRect().top === 0, "stage inset twice");
    check(edge.getClientRects().length && !menu.open, "edge missing or menu open");
    return frame.contentWindow;
  };
  const frame = await open();
  frame.history.pushState(null, "", "/frame?detail");
  edge.click();
  check(menu.open && !query(".stage-retry"), "wrong owner navigation menu");
  query(".stage-back").click();
  await until(() => frame.location.search === "?first", "Back missed the app history");
  check(query("#home").hidden && !menu.open, "Back left the app");
  edge.click();
  query(".stage-back").click();
  await until(() => !query("#home").hidden, "Back missed the overview");
  const nested = await open();
  nested.history.pushState(null, "", "/frame?deep");
  const original = nested.document;
  edge.click();
  check(!query(".stage-creator").hidden, "no way to open Creator during play");
  query(".stage-creator").click();
  check(query(".creator-new") && query(".app-frame")?.contentDocument === original && !menu.open,
    "opening Creator restarted the app");
  query(".creator-start .close-pane").click();
  check(query(".app-frame")?.contentDocument === original && nested.location.search === "?deep", "closing Creator interrupted the app");
  edge.click();
  query(".stage-home").click();
  check(!query("#home").hidden && !menu.open && !query(".app-frame"), "All apps did not leave the app");
  location.hash = "split=rows&p=a,b";
  await until(() => document.querySelectorAll(".app-frame").length === 2, "no split");
  check(document.querySelectorAll(".stage-edge").length === 1, "one handle per app");
  edge.click();
  location.hash = "";
  await until(() => !query("#home").hidden && !menu.open, "navigation menu stranded");
  query("#to-edit").click();
  // As wide as on the narrowest phone, as Chrome's window stops at 500 px, and with letters as wide as a phone's: a
  // Linux desktop's own can be wider.
  Object.assign(query("#app-grid").style, { width: "284px", fontFamily: "Arial" });
  const word = document.createRange();
  check([...document.querySelectorAll(".edit-mark")].every((mark) => {
    word.selectNodeContents(mark.lastChild);
    return word.getClientRects().length === 1;
  }), "a word under an app was broken in two");
}

async function exercise() {
  check(lang === (locale === "nn" ? "nb" : locale), "wrong language");
  check(timeEl(new Date(Date.now() - 125000).toISOString()).textContent === new Intl.RelativeTimeFormat(lang).format(-2, "minute"),
    "a time told in another language than the page's");
  if (["display", "steer", "mobile", "store", "installed"].includes(role)) {
    const { exerciseSteering } = await import("/steer-fixture.js");
    await exerciseSteering(role === "steer", { query, check, nextTask, afterReading, browser });
    if (role === "display") await noCreator();
    return;
  }
  sessionStorage.setItem("webapps-shell-token", "previous");
  sessionStorage.setItem("webapps-shell-chat", JSON.stringify({
    sessions: { codex: "previous" }, messages: [{ role: "user", text: "previous" }],
    running: { turn: "previous", replies: [{ id: "previous", result: "previous" }] },
  }));
  sessionStorage.setItem(prefix + "token", "fixture");
  sessionStorage.setItem(prefix + "chat", "{}");
  sessionStorage.setItem(prefix + "chat/messages", JSON.stringify([{ role: "user", text: "current" }]));
  if (!fresh) localStorage.setItem("webapps-shell-tour", '"done"');
  if (role === "pair") {
    sessionStorage.removeItem(prefix + "token");
    localStorage.setItem(prefix + "browser", "expired");
    const schedule = window.setTimeout;
    // Run the peer timeout and pairing poll as queued tasks.
    window.setTimeout = (fn, ms, ...args) => {
      if (ms !== 500 && ms !== 1500) return schedule(fn, ms, ...args);
      if (ms === 1500) window.setTimeout = schedule;
      void nextTask().then(() => fn(...args));
      return 0;
    };
  }
  if (role === "work") {
    for (const a of apps) a.url = `http://${a.id}.localhost:${location.port}/work-app`;
  }
  if (listAway) location.hash = "app=a";
  if (invited && !sessionStorage.getItem("fixture")) {
    sessionStorage.setItem("fixture", locale + "&" + role);
    history.replaceState(null, "", "#webapps.open=" + encodeURIComponent(invitedAt + "/apps/a/phone.html") + "&webapps.fragment=" + encodeURIComponent("space=1&key=2"));
  }
  if (invited) answeredApp = new Response(null, { status: 204, headers: { "X-WebApps-Page": invitedAt } });
  await import("/shell/js/shell.js");
  if (invited) return invitedDevice();
  if (listAway) await lateList();
  if (role === "offline") {
    await until(() => !query("#no-token").hidden, "used stored credentials without identifying the profile");
    check(requests.length === 1 && !channels.length, "replayed a session during a connection failure");
    return;
  }
  if (fresh) return freshHome();
  await until(() => query('[data-app="a"]'), "home not ready");
  check(getComputedStyle(query("#home")).backgroundImage.includes("radial-gradient"), "missing home wallpaper");
  check(!query("#steer-preview, #to-code, #dock a[download]"), "public controls in private home");
  check([...document.querySelectorAll("link[rel=manifest]")].map((l) => l.getAttribute("href") + l.crossOrigin).join() ===
    "/shell/manifest.json" + (role === "seat" ? "?start" : "") + "use-credentials", "wrong manifest for the home screen");
  check(!!query("#to-fullscreen") === !standalone, "unexpected fullscreen controls");
  for (const control of document.querySelectorAll("#home-nav .pill:not([hidden])")) {
    check(control.title && control.getAttribute("aria-label") === control.title, "unnamed home control");
  }
  if (seat) {
    check(query("#dock").hidden && !query("#to-make, #to-add, #to-creator"), "device received the computer's dock");
  } else {
    check(!query("#dock").hidden && query("#dock #to-make") && query("#dock #to-add"), "missing app controls");
    query("#to-add").click();
    check(query(".add-dialog")?.open, "Add a web app did not open");
    query(".add-dialog").close();
  }
  check(requests.find((r) => r.path === "/shell/apps")?.headers.Authorization === "Bearer fixture", "sent another profile's token");
  if (role === "pair") {
    check(localStorage.getItem(prefix + "browser") === "remembered" && query("#no-token").hidden &&
      !location.hash && !JSON.stringify(localStorage).includes("single"), "unscoped or visible grant");
    check(requests.filter((r) => r.path === "/shell/browser").map((r) => r.body.op).join() === "resume,start,poll",
      "pairing sequence wrong");
    query("#to-settings").click();
    const field = query("#pair-code");
    await until(() => !query("#settings").hidden, "settings unavailable");
    const status = () => field.form.querySelector('[role=status]').textContent;
    field.value = "12345678";
    field.form.requestSubmit();
    await until(() => status() === w("browserInvalid"), "wrong code had no feedback");
    check(query("#no-token").hidden, "a wrong browser code logged out the owner");
    field.value = "0000 1234";
    field.form.requestSubmit();
    await until(() => status() === w("browserPaired"), "valid code not approved");
    window.confirm = () => true;
    field.form.querySelector('[type=button]').click();
    await until(() => status() === w("browserForgot"), "pairing not revoked");
    check(!localStorage.getItem(prefix + "browser"), "forgotten grant retained");
    return;
  }
  if (role === "seat-pwa") return pairedWindow();
  if (role === "pwa") return installedWindow();
  if (role === "desktop") {
    query('[data-app="a"]').click();
    const frame = await loadedApp("desktop app missing");
    const bar = query(".stage > .stage-controls");
    check(bar && bar.getBoundingClientRect().bottom === frame.getBoundingClientRect().top &&
      query(".stage-edge").hidden && bar.querySelector(".stage-home").offsetHeight >= 44, "overlapping desktop controls");
    frame.contentWindow.history.pushState(null, "", "/frame?detail");
    bar.querySelector(".stage-back").click();
    await until(() => frame.contentWindow.location.search === "?first", "desktop Back missed app history");
    bar.querySelector(".stage-creator").click();
    check(query(".creator-new") && query(".app-frame") === frame && query(".stage-creator").hidden, "Creator replaced active pane");
    bar.querySelector(".stage-home").click();
    check(!query("#home").hidden && !bar.getClientRects().length, "desktop did not go home");
    return;
  }
  if (role === "work") return focusedWork();
  check(!query(".stage-edge"), "browser tab got a second Back button");
  if (!seat) {
    check(channels[0] === prefix + "token", "unscoped token channel");
    check(query("#messages").textContent.includes("current") && !requests.some((r) => r.path.startsWith("/shell/turns")),
      "restored another profile's conversation");
    await hubSwitch();
    await device();
    await pairing();
    await directPairing();
    await chatSignIn();
    await connector();
    await connectorsFollow();
    await connectorForm();
    await sourcesInSettings();
    await catalogue();
    await wholeText();
    await approvals();
    await storage();
    await choices();
    await assistantPanel();
    await composer();
    await welcome();
    await viewsFromNew();
    await settings();
    await settingsPages();
    await keptPlace();
  }
  await updatedShell();
  // What is read again and again has a limit.
  for (const path of ["/shell/apps?status", ...(seat ? ["/shell/serving"] : ["/boxes", "/shell/activity"])]) {
    const reads = requests.filter((r) => r.path === path);
    check(reads.length && reads.every((r) => r.signal), path + " was read without a limit, or never");
  }
  await menus();
  await resize();
  await arranging();
  await layoutOrReplacement();
}

const result = document.createElement("pre");
result.id = "result";
try {
  await exercise();
  result.textContent = "passed";
} catch (error) {
  result.textContent = String(error.stack || error);
}
document.body.replaceChildren(result);
loading?.removeAttribute("src");
