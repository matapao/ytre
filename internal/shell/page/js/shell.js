// The shell's page: its icons (home), and tiles of apps saved together, with
// the assistant over them when it is open; one app or an app's editor filling
// the page, or apps side by side; and
// the settings, each at an address of its own (layout.ts), so the browser's
// history, tabs, windows and bookmarks do the rest. Installed windows have
// their own navigation handle because the browser toolbar is absent.
import { lang, privacy, product, site, speak, terms, w } from "./words.js";
import { openLocalBrowser, setupBrowsers } from "./browser.js";
import { nameChosen, setupInstall } from "./install.js";
import { isKept, keepUp } from "./keep.js";
import { setupJoining } from "./joining.js";
import { setupRemote, showDeviceCode, showGuestCode } from "./remote.js";
import { api, requireHomeWorker, wrappedHome, errorMessage, errorStatus, isRecord, listIn, text, takeToken, useProfile, useToken, onUnauthorised, soon, askPeers, answerPeers } from "./api.js";
import { appLabel, byId as $, cardApp, h, holdPlace, icon } from "./dom.js";
import { icons } from "./icons.js";
import * as menu from "./menu.js";
import { agentsChanged, forgetConversation, setupChat } from "./chat.js";
import { setupActivity } from "./activity.js";
import { glance, prepare, signs, unsee } from "./glance.js";
import { story } from "./story.js";
import { savedArt, statusOf, tileFor } from "./home.js";
import { setupWork } from "./work.js";
import { partsIn, setupParts } from "./parts.js";
import { setupBoxes } from "./cards.js";
import { endpoint, newView, showGuest, showWebView, viewPicture, webView, webViewPane } from "./webviews.js";
import { SETTINGS, CREATOR, appIn, isWebView, viewKey, hashOf, makeKey, makeOf, paneFor, viewOf } from "./layout.js";
import { creatorMark, creatorStart } from "./creator.js";
import { screen, phone } from "./steer.js";
import { offered, openPicture, refitted, sizesFor, suited, MAX_PANES, WORDS } from "./split.js";
import { heldFrame, NARROW, newerNotice, paneLabel, paneOf, setupStage, standalone } from "./stage.js";
import { hold } from "./holding.js";
import { makeEditor, editorKey } from "./editor.js";
import { setupTour } from "./tour.js";
import { assistantFunctions } from "./assistant.js";
import { openStorage } from "./storage.js";
import { openChoices, showApprovals } from "./choices.js";
import { sourceLines, sourcePicker } from "./sources.js";
import { openAdd, sharePackage } from "./catalogue.js";
import { dropped } from "./pack.js";
import { promptBox, referenceLink } from "./prompt.js";
import { showConnectors } from "./connectors.js";
import { setupOverview } from "./overview.js";
import { firstSetup, hostSetup, setupNetwork } from "./network.js";
const prefs = {
    /** The preference saved under key, or undefined when there is none. */
    get(key) {
        try {
            const v = localStorage.getItem("webapps-shell-" + key);
            return v === null ? undefined : JSON.parse(v);
        }
        catch {
            return undefined;
        }
    },
    set(key, value) {
        try {
            localStorage.setItem("webapps-shell-" + key, JSON.stringify(value));
        }
        catch {
            // private mode: preferences last for this page only
        }
    },
};
// ------------------------------------------------------------------ token ---
let stopped = false;
/** A public home: the apps a web server offers anyone, and nothing of a person's (no chat, settings or sign-in). */
let publicMode = false;
/**
 * A device's seat, at its home (seat.go): the apps it reaches, alone, side by side or saved together; and with edit,
 * managing their versions and locks. The devices and the settings are the computer's, and a device's that manages it
 * (managing.go). Null on the computer itself.
 */
let seat = null;
/** Whether the settings, the requests and adding apps are here: on the computer, and on a device that manages it. */
const owns = () => !publicMode && (seat === null || seat.manage);
/** Whether this page may make and change apps, with the person's own agent runtime. */
// The device home has no editor. Individual apps can run their own tasks there.
const canEdit = () => !publicMode && seat === null;
/** The parts the person has on, as they were here last until the shell tells them with the apps. */
let parts = partsIn({ parts: prefs.get("parts") });
const canMake = () => canEdit() && parts.creator;
const canAsk = () => canEdit() && parts.agents;
/** What the assistant's panel is called: without an agent runtime it shows only what waits for the person. */
const panelTitle = () => w(canAsk() ? "chat" : "activity");
let chat = null;
let chatStarted = false;
/** The home's buttons, for the parts that are on. What waits for the person is always theirs to open. */
function showParts() {
    const ask = $("to-chat");
    ask.hidden = !canAsk() && !pending;
    ask.title = panelTitle();
    if (!pending)
        ask.setAttribute("aria-label", panelTitle());
    const make = document.getElementById("to-make");
    if (make)
        make.hidden = !canMake() && !canAsk();
    $("apps-how").textContent = w(!canEdit() ? "appsHere" : parts.creator ? "makeFirst" : "addFirst");
}
function takeParts(next) {
    const asked = canAsk();
    parts = next;
    prefs.set("parts", { creator: parts.creator, agents: parts.agents ? ["on"] : [] });
    showParts();
    if (asked !== canAsk())
        work?.agentsChanged();
    if (!canAsk() || chatStarted)
        return;
    chatStarted = true;
    chat?.start();
}
function closeHomeMenus() {
    unsee();
    for (const open of document.querySelectorAll("#home [popover]"))
        menu.show(open, false);
}
function showNoToken() {
    if (stopped)
        return;
    stopped = true;
    work?.close();
    void work?.refresh();
    for (const d of document.querySelectorAll("dialog[open]"))
        d.close();
    stage?.hide();
    closeHomeMenus();
    $("home").hidden = true;
    $("settings").hidden = true;
    if (wrappedHome()) {
        $("no-token-title").textContent = w("remoteTitle");
        $("no-token-why").textContent = w("reconnectDevice");
        $("no-token-how").replaceChildren(h("button", { type: "button", class: "button primary",
            text: w("retry"), onclick: () => location.replace("/") }));
        $("no-token").hidden = false;
        return;
    }
    $("no-token-title").textContent = w("noTokenTitle");
    $("no-token-why").textContent = w("noTokenWhy");
    $("no-token-how").textContent = w("noTokenHow");
    $("no-token").hidden = false;
    window.addEventListener("hashchange", () => {
        const params = new URLSearchParams(location.hash.slice(1));
        if (params.has("token") || params.has("launch"))
            location.reload();
    });
}
// ---------------------------------------------------------------- views ---
let apps = [];
let byID = new Map();
const appOf = (id) => byID.get(id);
let appsLoaded = false;
/** The last read of the list failed: the home says so, and the poll reads it again. */
let appsFailed = false;
/** Apps saved together, each a tile on the home after the apps'. */
let saved = [];
const documents = new Map();
const viewTitle = (key) => documents.get(key)?.title;
let view = { kind: "home" };
let stage = null;
const viewListeners = [];
function address(v, replace) {
    const hash = hashOf(v);
    const url = location.pathname + location.search + (hash ? "#" + hash : "");
    if (url !== location.pathname + location.search + location.hash) {
        if (replace)
            history.replaceState(history.state, "", url);
        else
            history.pushState(null, "", url);
    }
}
function go(v, replace = false) {
    address(v, replace);
    route();
}
function resized(v) {
    view = v;
    address(v, true);
}
function route() {
    if (stopped)
        return;
    let v = viewOf(location.hash);
    if (!owns() && v.kind === "settings")
        v = { kind: "home" };
    if (seat && v.kind === "settings" && v.page === "connectors")
        v = { kind: "settings", page: "overview" };
    if (v.kind === "panes") {
        const known = v.panes.filter((k) => {
            if (isWebView(k))
                return canEdit() && documents.has(k);
            const open = view.kind === "panes" && view.panes.includes(k); // turned off in another window meanwhile
            if (k === CREATOR)
                return canEdit() && (parts.creator || open) && appsLoaded;
            // A public home makes no app, nor a device that changes nothing.
            const made = makeOf(k);
            if (made && !(canEdit() ? parts.creator || open : seat?.edit))
                return false;
            return byID.has(appIn(k));
        });
        if (known.length < v.panes.length) {
            if (appsLoaded) {
                // An app that is no longer installed: the rest of the view, or the icons.
                v = known.length ? { ...v, panes: known, sizes: [] } : { kind: "home" };
                go(viewOf(hashOf(v)), true);
                return;
            }
            if (!appsFailed)
                return; // the list hasn't arrived yet
            v = { kind: "home" }; // the address waits for it
        }
    }
    // A public home has no chat, nor a device that changes nothing. Without an agent runtime the panel opens while something
    // waits, and stays until it is closed.
    const asks = owns() && (parts.agents || pending > 0 || !appsLoaded || $("chat-drawer", HTMLDialogElement).open);
    if (!asks && v.kind === "home" && v.chat)
        return go({ kind: "home" }, true);
    const previous = view.kind === "panes" ? view.panes : [];
    const cameHome = v.kind === "home" && view.kind !== "home";
    const cameToSettings = view.kind !== "settings";
    // The chat opened from the home is closed by going back to it: so Back closes it too.
    if (v.kind !== "home" || !v.chat)
        chatPushed = false;
    else if (view.kind === "home" && !view.chat)
        chatPushed = !$("home").hidden;
    if (v.kind !== "home") {
        closeHomeMenus();
        setMode("none");
    }
    if (v.kind === "panes")
        markSeen(v.panes);
    if (v.kind === "settings" && cameToSettings)
        settingsBack(view);
    view = v;
    if (v.kind !== "panes" || !v.panes.includes(CREATOR))
        chooser = undefined;
    // Back on the home: the apps as they are now, one installed meanwhile too.
    if (cameHome && appsLoaded)
        void loadApps();
    $("home").hidden = v.kind !== "home";
    showChat((v.kind === "home" && v.chat === true) || (v.kind === "panes" &&
        previous.join() === v.panes.join() && $("chat-drawer", HTMLDialogElement).open));
    $("settings").hidden = v.kind !== "settings";
    if (v.kind === "panes") {
        stage?.show(v);
        for (const k of v.panes)
            if (makeOf(k))
                editors.get(makeOf(k))?.shown();
        if (chooser && previous.includes(CREATOR) && previous.join() !== v.panes.join())
            refreshChooser();
        const entered = v.panes.find((k) => !previous.includes(k) && (k === CREATOR || makeOf(k)));
        if (entered) {
            const pane = entered === CREATOR ? chooser?.el : editors.get(makeOf(entered))?.el;
            // Back at the list: at the app that was left.
            const left = entered === CREATOR ? previous.map(makeOf).find((id) => id && !v.panes.includes(makeKey(id))) : "";
            const row = left ? pane?.querySelector(`[data-edit="${CSS.escape(left)}"]`) : null;
            (row ?? pane?.querySelector(".creator-new, .editor-tab[aria-selected=true]"))?.focus({ preventScroll: !row });
        }
    }
    else {
        stage?.hide();
        if (cameHome && v.kind === "home" && !v.chat && previous.some((k) => k === CREATOR || makeOf(k)))
            document.getElementById("to-creator")?.focus();
    }
    updateTour();
    if (v.kind === "settings") {
        if (cameToSettings) {
            const input = $("name-input", HTMLInputElement);
            input.setCustomValidity("");
            input.value = shellName;
            $("name-saved").textContent = "";
        }
        showSettings(v.page);
    }
    setTitle();
    for (const fn of viewListeners)
        fn();
}
/** The settings' way out: back to the editor they were opened from, or the home. */
function settingsBack(from) {
    const app = from.kind === "panes" ? from.panes.map(makeOf).find(Boolean) : "";
    const link = $("settings-home", HTMLAnchorElement);
    link.setAttribute("href", "#" + (app ? hashOf(from) : ""));
    link.querySelector(".icon")?.remove();
    link.prepend(icon(app ? icons.back : icons.grid));
    $("settings-home-label").textContent = app ? w("backTo", appOf(app)?.name ?? app) : w("apps");
}
/** Where an agent runtime is turned on, with the keyboard at the first. */
async function openRuntimes() {
    go({ kind: "settings", page: "overview" });
    await partsRead;
    if (view.kind !== "settings" || document.activeElement !== document.body)
        return;
    const first = document.querySelectorAll("#parts [role=switch]")[1];
    first?.focus();
    first?.scrollIntoView({ block: "center" });
}
/** One page of the settings, read as it is now. */
function showSettings(page) {
    for (const part of document.querySelectorAll("#settings [data-page]"))
        part.hidden = part.dataset.page !== page;
    for (const link of document.querySelectorAll("#settings-pages a")) {
        if (link.hash === "#" + hashOf({ kind: "settings", page }))
            link.setAttribute("aria-current", "page");
        else
            link.removeAttribute("aria-current");
    }
    $("settings").scrollTop = 0;
    if (page === "connectors")
        void showConnectors($("connectors"));
    if (page === "approvals")
        void showApprovals($("approvals"));
    if (page === "overview") {
        partsRead = readParts?.();
        void readOverview?.();
        void readNetwork?.();
    }
}
/** What the person calls the shell on this computer (/shell/name), and whether they have named it yet. */
let shellName = product;
let named = false;
function showName() {
    $("home-title").textContent = shellName;
    $("welcome").hidden = named || seat !== null;
    if (named)
        nameChosen();
    $("welcome-keep").textContent = w("keep", shellName);
    setTitle();
    updateTour();
}
async function loadName() {
    try {
        const got = (await api("/shell/name"));
        if (typeof got?.name === "string" && got.name)
            shellName = got.name;
        named = got?.named !== false;
        $("welcome-name", HTMLInputElement).value = shellName;
    }
    catch {
        // The name stays the build's until it can be read.
        named = true;
    }
    showName();
}
/** Names it, and says in errorEl why its icon on the computer didn't take the name, if it didn't. */
async function putName(name, errorEl) {
    errorEl.hidden = true;
    errorEl.title = "";
    try {
        const got = (await api("/shell/name", { method: "PUT", body: { name }, told: { 422: w("nameBad") } }));
        if (typeof got?.name === "string")
            shellName = got.name;
        named = true;
        if (typeof got?.error === "string" && got.error) {
            errorEl.textContent = w("renameIcon");
            errorEl.title = got.error; // for those who look
            errorEl.hidden = false;
        }
        showName();
        return true;
    }
    catch (err) {
        errorEl.textContent = w("renameFailed") + errorMessage(err);
        errorEl.hidden = false;
        return false;
    }
}
async function saveName() {
    const input = $("name-input", HTMLInputElement);
    const name = input.value;
    $("name-saved").textContent = "";
    if (await putName(name, $("name-error")) && input.value === name) {
        input.value = shellName;
        $("name-saved").textContent = w("saved");
    }
}
/** The tab's title and icon: the app's own when one app fills the page. */
function setTitle() {
    let base = shellName;
    let favicon = "/shell/icon.svg";
    if (view.kind === "settings")
        base = w("settings");
    else if (view.kind === "panes") {
        const panes = view.panes;
        base = panes.map((key) => paneLabel(key, { app: appOf, viewTitle })).join(" · ");
        const only = panes.length === 1 ? appOf(appIn(panes[0] ?? "")) : undefined;
        if (only?.icon)
            favicon = only.icon;
    }
    const pendingTotal = pending;
    document.title = pendingTotal ? `(${pendingTotal}) ${base}` : base;
    const link = $("favicon", HTMLLinkElement);
    if (link.getAttribute("href") !== favicon)
        link.href = favicon;
}
// The owner's /boxes already includes work from individual apps.
let pending = 0;
function setPendingTotal(n) {
    const changed = n !== pending;
    pending = n;
    showParts();
    work?.pending(n);
    if (changed && view.kind === "settings" && view.page === "overview")
        void readOverview?.();
    setTitle();
}
// ----------------------------------------------------------------- chat ---
/** Whether the chat was opened from the home in this tab, so closing it is going back. */
let chatPushed = false;
let work;
/** Reads the settings' switches for the parts again. */
let readParts;
let partsRead;
/** Shows the settings' first page as it is now. */
let readOverview;
/** Reads the network again, on a computer that runs ytre and nothing else. */
let readNetwork;
function showChat(open) {
    const drawer = $("chat-drawer", HTMLDialogElement);
    if (drawer.hidden === !open)
        return;
    $("to-chat").setAttribute("aria-expanded", String(open));
    if (open) {
        closeHomeMenus();
        drawer.hidden = false;
        drawer.showModal();
        work?.shown();
    }
    else {
        drawer.close();
        drawer.hidden = true;
        work?.close();
        if (view.kind === "home")
            ($("to-chat").hidden ? $("to-settings") : $("to-chat")).focus();
        showParts();
    }
}
function closeChat() {
    if (view.kind === "panes")
        showChat(false);
    else if (chatPushed)
        history.back();
    else
        go({ kind: "home" }, true);
}
// ----------------------------------------------------------------- tour ---
let tour = null;
function updateTour() {
    if (!tour)
        return;
    if (!stopped && view.kind === "home" && !view.chat && named && appsLoaded && prefs.get("tour") === undefined)
        tour.start();
    else
        tour.stop();
}
// ----------------------------------------------------------------- home ---
/** The home's tiles told how each app is now, in place: nothing else of them changes, nor where focus is. */
function showStatus() {
    for (const tile of $("app-grid").querySelectorAll("a.app-tile[data-app]")) {
        const app = byID.get(tile.dataset.app ?? "");
        if (!app)
            continue;
        tile.querySelector(".app-status")?.remove();
        const mark = statusOf(app);
        if (mark)
            tile.append(mark);
    }
}
// A preview is local to this tab. Reuse the private app list poll. A code
// change reaches just that frame, never an editor, document change or replacement.
// An app the person has used waits for them, unless they chose to see each change at once.
let livePreview = false;
function previewUpdates(next) {
    for (const app of apps) {
        const update = next.get(app.id);
        if (!update?.build || !sameInstallation(app, update) || app.build === update.build)
            continue;
        if (app.build && !publicMode) {
            if (livePreview)
                stage?.reload(app.id);
            else
                stage?.changed(app.id);
        }
        app.build = update.build;
    }
}
let statusTimer = 0;
let statusBusy = false;
/** Refresh status on the home and retire replaced frames even in an open editor. */
async function pollStatus() {
    clearTimeout(statusTimer);
    if (stopped || publicMode || statusBusy || document.visibilityState !== "visible")
        return;
    if (view.kind !== "settings" || !appsLoaded) {
        statusBusy = true;
        try {
            const before = apps;
            const got = await api("/shell/apps?status", { signal: soon() });
            const now = indexApps(listIn(got, "apps"));
            pageChanged(got);
            if (before === apps) {
                previewUpdates(now);
                if (appsFailed || editChanged(got) || partsChanged(got) || now.size !== apps.length || apps.some((a) => !sameInstallation(a, now.get(a.id)) || a.starter !== now.get(a.id)?.starter)) {
                    await loadApps();
                }
                else if (view.kind === "home") {
                    for (const app of apps) {
                        const st = now.get(app.id)?.status;
                        if (st)
                            app.status = st;
                        else
                            delete app.status;
                    }
                    showStatus();
                }
            }
        }
        catch {
            // The next one tries again.
        }
        finally {
            statusBusy = false;
        }
    }
    void work?.refresh();
    statusTimer = window.setTimeout(() => void pollStatus(), 4000);
}
/** The person opened these apps: how their last turns ended is seen. */
function markSeen(panes) {
    if (publicMode || seat)
        return;
    const previous = new Set(view.kind === "panes" ? view.panes.map(appIn) : []);
    for (const id of new Set(panes.map(appIn))) {
        if (id === CREATOR || isWebView(id) || previous.has(id))
            continue;
        const app = appOf(id);
        if (app?.status) {
            app.status.done = false;
            app.status.failed = false;
        }
        void api("/shell/apps/" + encodeURIComponent(id) + "/seen", { method: "POST" }).catch(() => undefined);
    }
}
async function saveView(name, v) {
    await api("/shell/views", { method: "POST", body: { name, view: hashOf(v) } });
    await loadApps();
}
async function removeView(id) {
    await api("/shell/views/" + encodeURIComponent(id), { method: "DELETE" });
    await loadApps();
}
/** The dialog that names apps chosen side by side, and saves them together on the home. */
function openSaveDialog(v) {
    const dialog = $("view-dialog", HTMLDialogElement);
    $("view-name", HTMLInputElement).value = "";
    $("view-error").hidden = true;
    dialog.onsubmit = (e) => {
        e.preventDefault();
        const name = $("view-name", HTMLInputElement).value.trim();
        if (!name)
            return;
        void saveView(name, v).then(() => {
            dialog.close();
            setMode("none");
        }, (err) => {
            $("view-error").textContent = w("viewError") + errorMessage(err);
            $("view-error").hidden = false;
        });
    };
    dialog.showModal();
}
let mode = "none";
let picked = [];
/** The way to lay them out that the person chose, while they still can. */
let pickLayout;
const picking = () => pickLayout && offered(picked.length).includes(pickLayout) ? pickLayout : suited(picked.length, 2);
/** Where each of those chosen will be, to be moved about before any is open. */
const picture = openPicture({
    words: WORDS[lang],
    swap: (a, b) => {
        [picked[a], picked[b]] = [picked[b], picked[a]];
        renderApps();
    },
    lay: (layout) => {
        pickLayout = layout;
        renderApps();
    },
    acts: ({ id }) => [
        ...(picked.length < MAX_PANES ? onceMore(id, () => picked, (key) => { picked.push(key); renderApps(); }) : []),
        { id: "drop-" + id, name: w("paneClose"), d: "M6 6l12 12M18 6L6 18", act: () => {
                picked = picked.filter((k) => k !== id);
                renderApps();
            } },
    ],
});
/** The same app beside itself. Creator and a View are there once. */
const onceMore = (key, panes, open) => appOf(appIn(key)) && !makeOf(key)
    ? [{ id: "again-" + key, name: w("paneAgain"), d: "M12 5v14M5 12h14", act: () => open(paneFor(appIn(key), panes())) }] : [];
function setMode(m) {
    if (m === mode)
        return;
    mode = m;
    picked = [];
    pickLayout = undefined;
    $("home").dataset["mode"] = m;
    $("to-split").setAttribute("aria-pressed", String(m === "split"));
    $("to-edit").setAttribute("aria-pressed", String(m === "edit"));
    renderApps();
}
/** The bar under the home's, while it chooses: what to do, and its buttons. */
function renderModeBar() {
    const bar = $("mode-bar");
    bar.hidden = mode === "none";
    if (mode === "none") {
        bar.replaceChildren();
        return;
    }
    const done = h("button", { type: "button", class: "button", text: mode === "edit" ? w("done") : w("cancel"), onclick: () => setMode("none") });
    if (mode === "edit") {
        bar.replaceChildren(h("p", { text: w(canMake() || seat?.manage ? "manageHint" : canEdit() ? "deleteHint" : "editHint") }), h("span", { class: "mode-actions" }, done));
        return;
    }
    const narrow = innerWidth <= NARROW;
    const chosen = () => {
        const layout = picking();
        return { kind: "panes", layout, panes: [...picked], sizes: sizesFor(layout, picked.length, []) };
    };
    // A public home keeps nothing of a visitor's: no arrangement saved.
    const save = publicMode || picked.includes(CREATOR) || picked.some(isWebView) ? null : h("button", { type: "button", class: "button", text: w("pickSave"), disabled: picked.length < 2, onclick: () => openSaveDialog(chosen()) });
    const open = h("button", { type: "button", class: "button primary", text: w("pickOpen"), disabled: picked.length < 2, onclick: () => {
            const v = chosen();
            setMode("none");
            go(v);
        } });
    const text = picked.length ? w("pickCount").replace("{n}", String(picked.length)).replace("{m}", String(MAX_PANES)) : w("pickHint");
    // The picture stays where it is as the rest is drawn anew, with the keyboard or a finger in it.
    if (picture.element.parentElement !== bar)
        bar.replaceChildren(h("p"), picture.element, h("span", { class: "mode-actions" }));
    bar.querySelector("p").textContent = text;
    bar.querySelector(".mode-actions").replaceChildren(...[done, save, open].filter((b) => b !== null));
    // Side by side is stacked on a narrow screen (stage.ts), and is no choice there.
    picture.show({
        panes: picked.map((key) => paneOf(key, { app: appOf, viewTitle, letters: publicMode })),
        how: { layout: narrow && picking() === "cols" ? "rows" : picking(), sizes: [] },
        layouts: offered(picked.length).filter((l) => !narrow || l !== "cols"),
        shape: Math.min(2, Math.max(0.6, innerWidth / innerHeight)), room: [220, 140], places: 2,
    });
}
function pick(id) {
    if (picked.some((k) => appIn(k) === id))
        picked = picked.filter((k) => appIn(k) !== id);
    else if (picked.length < MAX_PANES)
        picked.push(id);
    renderApps();
    $("app-grid").querySelector(id === CREATOR ? "#pick-creator" : '[data-app="' + CSS.escape(id) + '"]')?.focus();
}
/** Which of those chosen this is, or these are when it was chosen more than once. */
function pickMark(id) {
    const at = picked.flatMap((k, i) => appIn(k) === id ? [i + 1] : []);
    return at.length ? h("span", { class: "pick-mark", "aria-hidden": "true", text: at.join(" ") }) : null;
}
function renderApps() {
    const grid = $("app-grid"), viewGrid = $("view-grid");
    const giveBack = holdPlace(grid, viewGrid, $("mode-bar"));
    grid.replaceChildren();
    viewGrid.replaceChildren();
    for (const app of apps) {
        // A plain link: a click opens the app in this tab, Cmd or Ctrl and click (or the middle button) in a new one,
        // and the browser's own menu offers a new window, copying the address, and the rest. Choosing, it is the choice.
        const chosen = picked.some((k) => appIn(k) === app.id);
        const change = mode === "edit" && (canMake() || !canEdit());
        const href = change ? "#make=" + encodeURIComponent(app.id) : "#app=" + encodeURIComponent(app.id);
        const link = h("a", { class: "app-tile" + (chosen ? " picked" : ""), href, title: app.version ? `${app.name} ${app.version}` : app.name,
            "aria-pressed": mode === "split" ? String(chosen) : null, role: mode === "split" ? "button" : null }, tileFor(app), h("span", { class: "app-name", text: app.name || app.id }), publicMode && !standalone ? signs(app) : null, pickMark(app.id), change ? h("span", { class: "edit-mark" }, icon(icons.pencil), w("changeShort")) : null, app.locked ? h("span", { class: "visually-hidden", text: ", " + w("locked") }) : null, app.changed ? h("span", { class: "app-changed", text: w("changedOutside") }) : null, statusOf(app), isKept(app) ? h("span", { class: "app-kept", title: w("keptHere") }, icon(icons.download), h("span", { class: "visually-hidden", text: ", " + w("keptHere") })) : null);
        link.dataset.app = app.id;
        if (mode === "split") {
            link.addEventListener("keydown", (e) => {
                if (e.key === " ") {
                    e.preventDefault();
                    if (!e.repeat)
                        link.click();
                }
            });
            link.addEventListener("click", (e) => {
                e.preventDefault();
                pick(app.id);
            });
        }
        const remove = mode === "edit" && owns() && h("button", {
            id: "delete-tile-" + app.id, class: "delete-app", type: "button", title: w("deleteApp"),
            "aria-label": w("deleteNamedApp", appLabel(app)), onclick: () => confirmDeleteApp(app),
        }, icon(icons.trash));
        grid.append(h("li", {}, link, mode !== "none" || appsAlone() ? null : glance(link, app, !steering()), remove));
    }
    if (!appsAlone())
        prepare(apps);
    if (canEdit() && mode !== "edit") {
        const choosing = mode === "split";
        for (const [key, doc] of documents) {
            const chosen = picked.includes(key);
            const label = doc.id.startsWith("t") ? w("viewTemporary") : w("viewKind") + " · " + doc.id.slice(0, 8);
            viewGrid.append(h("li", {}, h("button", {
                type: "button", class: "doc-tile" + (chosen ? " picked" : ""),
                dataset: { view: doc.id }, title: doc.title + " · " + label, "aria-pressed": choosing ? String(chosen) : null,
                onclick: () => choosing ? pick(key) : go(viewOf("#view=" + doc.id)),
            }, viewPicture(doc), h("span", { class: "app-name", dir: "auto", text: doc.title }), doc.id.startsWith("t") ? h("span", { class: "muted small", text: w("viewUnsaved") }) : null, pickMark(key))));
        }
        const selected = picked.includes(CREATOR);
        if (canMake())
            grid.append(h("li", {}, h("button", {
                class: "app-tile creator-tile" + (selected ? " picked" : ""), type: "button",
                id: choosing ? "pick-creator" : "to-creator", "aria-pressed": choosing ? String(selected) : null,
                onclick: () => choosing ? pick(CREATOR) : go(viewOf("#create")),
            }, h("span", { class: "app-art" }, creatorMark()), h("span", { class: "app-name", text: w("creator") }), pickMark(CREATOR))));
    }
    // Apps saved together, as long as each is installed: opened as they were arranged, or in Edit, removed.
    if (mode !== "split") {
        for (const s of saved) {
            const v = viewOf("#" + s.view);
            if (v.kind !== "panes" || !v.panes.every((k) => byID.has(appIn(k)) && (!makeOf(k) || canMake() || !canEdit())))
                continue;
            const link = h("a", { class: "app-tile view-tile", href: "#" + s.view, title: s.name }, savedArt(v.panes, byID), h("span", { class: "app-name", text: s.name }), mode === "edit" ? h("span", { class: "edit-mark remove-mark" }, icon(icons.cross), w("viewRemove")) : null);
            const remove = (e) => {
                e.preventDefault();
                void removeView(s.id).catch((err) => {
                    $("apps-error").textContent = errorMessage(err);
                    $("apps-error").hidden = false;
                });
            };
            if (mode === "edit")
                link.addEventListener("click", remove);
            // A device without Edit still owns the layouts it saved.
            const button = seat && !seat.edit ? h("button", { class: "button", type: "button",
                "aria-label": w("viewRemove") + " " + s.name, text: w("viewRemove"), onclick: remove }) : null;
            grid.append(h("li", {}, link, button));
        }
    }
    // Two kinds on the home once there are Views: each then has its heading.
    const both = viewGrid.children.length > 0;
    $("views").hidden = !both;
    $("apps-title").classList.toggle("visually-hidden", !both);
    if (owns())
        $("dock").hidden = mode === "split";
    $("apps-empty").hidden = !appsLoaded || apps.length > 0;
    // The owner can use Creator beside the first app.
    const split = $("to-split", HTMLButtonElement);
    split.disabled = apps.length + documents.size < (canMake() ? 1 : 2) || (publicMode && phoneScreen);
    if (publicMode)
        split.hidden = split.disabled;
    renderModeBar();
    giveBack();
}
/** Confirm the exact installation and build shown, even if Home refreshes while the dialog is open. */
function confirmDeleteApp(app) {
    if (!owns() || stopped || mode !== "edit")
        return;
    const cancel = h("button", { type: "button", class: "button", text: w("cancel"), autofocus: true });
    const remove = h("button", { type: "submit", class: "button delete-confirm", text: w("deleteApp") });
    const error = h("p", { role: "alert" });
    const form = h("form", {}, h("h2", { id: "delete-title", text: w("deleteTitle", app.name || app.id) }), h("code", { id: "delete-id", dir: "ltr", text: app.id }), h("p", { id: "delete-details", text: w("deleteDetails") }), error, h("div", { class: "dialog-actions" }, cancel, remove));
    const dialog = h("dialog", {
        id: "delete-app-dialog", class: "make-dialog", "aria-labelledby": "delete-title", "aria-describedby": "delete-id delete-details",
    }, form);
    const close = () => {
        dialog.close();
        dialog.remove();
        if (view.kind === "home")
            (document.getElementById("delete-tile-" + app.id) ?? $("to-edit")).focus();
    };
    cancel.onclick = close;
    dialog.oncancel = e => {
        e.preventDefault();
        if (!cancel.disabled)
            close();
    };
    form.onsubmit = async (e) => {
        e.preventDefault();
        if (!dialog.open || remove.disabled || stopped || !owns())
            return;
        cancel.disabled = remove.disabled = true;
        try {
            const result = await api("/shell/apps/" + encodeURIComponent(app.id), {
                method: "DELETE", installation: app.installation ?? "", body: { build: app.build, confirm: true },
            });
            if (isRecord(result) && result.cleanupPending)
                error.textContent = w("deletePending");
        }
        catch (err) {
            error.textContent = errorStatus(err) === 409 ? w("deleteChanged") : w("deleteFailed");
        }
        if (error.textContent) {
            remove.hidden = true;
            cancel.textContent = w("close");
            cancel.disabled = false;
            cancel.focus();
            void loadApps();
            return;
        }
        await loadApps();
        close();
    };
    document.body.append(dialog);
    dialog.showModal();
}
// ------------------------------------------------------------------ add ---
/** Add a web app: from a catalogue, an address, a file; or where the page was opened to start (#add=, #offer=). */
function showAdd(start = {}) {
    openAdd({ appsChanged: loadApps, open: (id) => go({ kind: "panes", layout: "cols", panes: [id], sizes: [100] }) }, start);
}
/** What the program's open command was given (a .webapp file, a link of its scheme), taken from the address: shown in Add a web app. */
function takeAddStart() {
    const params = new URLSearchParams(location.hash.slice(1));
    const add = params.get("add");
    const offer = params.get("offer");
    if (!add && !offer)
        return null;
    params.delete("add");
    params.delete("offer");
    const rest = params.toString();
    history.replaceState(null, "", location.pathname + location.search + (rest ? "#" + rest : ""));
    return offer ? { offer } : { add: add ?? "" };
}
// ----------------------------------------------------------------- make ---
// Replace only the editor the person used. An app in another slot keeps
// its document, even when a new project is created or a copy opens.
function changePane(from, to = "") {
    if (stopped || view.kind !== "panes" || !view.panes.includes(from))
        return;
    const replace = to && !view.panes.includes(to);
    const panes = replace ? view.panes.map((key) => key === from ? to : key) : view.panes.filter((key) => key !== from);
    if (!panes.length)
        return go({ kind: "home" });
    go({ ...view, panes, ...(!replace && refitted(view, view.panes.length, panes.length)) });
}
/** Shows one more beside what is open. */
function addPane(key) {
    if (stopped || view.kind !== "panes" || view.panes.length >= MAX_PANES)
        return;
    const panes = [...view.panes, paneFor(key, view.panes)];
    go({ kind: "panes", panes, ...refitted(view, view.panes.length, panes.length) });
}
/** What the split's menu can add, and do with a pane. An app can be there more than once. */
const paneChoices = () => [...byID.keys(), ...(canEdit() ? documents.keys() : []), ...(canMake() ? [CREATOR] : [])]
    .filter((key) => byID.has(key) || view.kind === "panes" && !view.panes.includes(key))
    .map((key) => paneOf(key, { app: appOf, viewTitle, letters: publicMode }));
const splitTools = {
    add: { name: w("paneAdd"), choices: paneChoices, pick: addPane },
    acts: ({ id }) => view.kind !== "panes" ? [] : [
        ...(view.panes.length < MAX_PANES ? onceMore(id, () => view.kind === "panes" ? view.panes : [], addPane) : []),
        ...(view.panes.length > 1 ? [{ id: "close-" + id, name: w("paneClose"), d: "M6 6l12 12M18 6L6 18", act: () => changePane(id) }] : []),
    ],
};
let chooser;
/** Opens a View that isn't saved. One the person didn't just write themselves opens over the home alone, and from
 *  elsewhere waits there. Says whether it opened. */
function previewDocument(doc, written = false) {
    if (stopped || !canEdit() || !appsLoaded)
        throw new Error(w("viewGone"));
    const id = "t" + crypto.randomUUID().replaceAll("-", "");
    documents.set(viewKey(id), { ...doc, id });
    renderApps();
    if (view.kind !== "home" && !written)
        return false;
    go(viewOf("#view=" + id));
    return true;
}
/** The message is the person's own: they see it in the Assistant, and it goes at once when the Assistant is ready. */
function askAssistant(message) {
    go({ kind: "home", chat: true });
    chat?.ask(message);
}
function openDocument(key) {
    const doc = documents.get(key);
    if (!doc)
        return h("p", { text: w("viewGone") });
    return webViewPane(key, doc, {
        change: changePane, reload: loadApps, share: showGuestCode,
        remove: k => { documents.delete(k); renderApps(); },
        saved: saved => {
            const next = viewKey(saved.id);
            documents.set(next, saved);
            changePane(key, next);
        },
    });
}
function refreshChooser() {
    if (!chooser || view.kind !== "panes")
        return;
    const { panes } = view;
    chooser.refresh(apps.filter((a) => !panes.includes(makeKey(a.id))));
}
function creatorFor() {
    chooser = creatorStart(() => changePane(CREATOR), openMake, (id) => changePane(CREATOR, makeKey(id)));
    refreshChooser();
    return chooser.el;
}
/** The dialog for something new: a web app, with Creator on, or a View. */
function openMake() {
    if (stopped || !canEdit())
        return;
    const dialog = $("make-dialog", HTMLDialogElement);
    const input = $("make-name", HTMLInputElement);
    input.value = "";
    input.setCustomValidity("");
    $("make-error").hidden = true;
    $("make-kind").hidden = !canMake();
    // Chosen before it shows, so it opens as it stays.
    chooseKind(canMake() ? "app" : "view");
    dialog.showModal();
    dialog.querySelector("form:not([hidden]) :is(input, textarea)")?.focus();
}
/** The sources to pick for a new web app, while its form shows. */
let appSources;
function chooseKind(kind) {
    const dialog = $("make-dialog", HTMLDialogElement), form = $("view-make", HTMLFormElement);
    $("make-kind-" + kind, HTMLInputElement).checked = true;
    $("make-about").textContent = w(kind === "app" ? "appAbout" : "viewAbout");
    $("make-form").hidden = kind !== "app";
    form.hidden = kind !== "view";
    form.replaceChildren();
    // Only a runtime reads them. One form's fields are there at a time.
    appSources = kind === "app" && canAsk() ? sourcePicker("app-source") : undefined;
    $("make-sources").replaceChildren(...(appSources ? [appSources.el] : []));
    if (kind === "app")
        $("make-name").focus();
    else
        newView(form, { close: () => dialog.close(), show: (doc) => void previewDocument(doc, true), ask: canAsk() ? askAssistant : undefined });
}
async function makeApp() {
    const name = $("make-name", HTMLInputElement).value.trim();
    const dialog = $("make-dialog", HTMLDialogElement);
    const start = $("make-start", HTMLButtonElement);
    if (!name || !canEdit() || stopped || !dialog.open || start.disabled)
        return;
    const from = location.hash;
    start.disabled = true;
    try {
        const sources = appSources ? await appSources.picked() : [];
        if (!sources || stopped || !dialog.open)
            return;
        const got = await api("/shell/apps/new", { method: "POST", body: { name } });
        const id = isRecord(got) ? text(got.id) : "";
        await loadApps();
        if (stopped || !dialog.open)
            return;
        dialog.close();
        if (!id || from !== location.hash || !appOf(id))
            return;
        if (sources.length) {
            editorFor(id);
            editors.get(id)?.draft(sourceLines(sources));
        }
        if (view.kind === "panes")
            changePane(CREATOR, makeKey(id));
        else
            go({ kind: "panes", layout: "cols", panes: [makeKey(id)], sizes: [100] });
    }
    catch (err) {
        $("make-error").textContent = w("makeError") + errorMessage(err);
        $("make-error").hidden = false;
    }
    finally {
        start.disabled = false;
    }
}
const editors = new Map();
/** An app's editor, made the first time it shows and kept while the page is. */
function editorFor(id) {
    let m = editors.get(id);
    if (!m) {
        const installation = appOf(id)?.installation ?? "";
        m = makeEditor(id, {
            agent: canEdit(),
            ask: canAsk,
            app: () => appOf(id),
            nameOf: (other) => appOf(other)?.name || other,
            isStopped: () => stopped,
            appsChanged: loadApps,
            openCopy: (copy) => changePane(makeKey(id), makeKey(copy)),
            close: () => changePane(makeKey(id)),
            projects: () => changePane(makeKey(id), CREATOR),
            settings: () => void openRuntimes(),
            // Where it is kept besides this computer is this computer's to choose.
            ...(seat
                ? {}
                : {
                    storage: () => openStorage(id, appOf(id)?.name ?? id, installation, (copied) => {
                        if (!copied) {
                            stage?.reload(id);
                            editors.get(id)?.changed();
                        }
                        void loadApps();
                    }),
                    choices: () => openChoices(id, appOf(id)?.name ?? id, installation),
                    share: () => sharePackage(id),
                }),
        });
        editors.set(id, m);
    }
    return m.el;
}
function indexApps(list) {
    return new Map(list.map((a) => [a.id, a]));
}
function sameInstallation(a, b) {
    return !!b && a.id === b.id && a.installation === b.installation && a.url === b.url;
}
function editChanged(got) {
    return !!seat && isRecord(got) && typeof got.edit === "boolean" && got.edit !== seat.edit;
}
function partsChanged(got) {
    const now = partsIn(got);
    return canEdit() && (now.creator !== parts.creator || now.agents !== parts.agents);
}
/** The build of the page the shell serves, as its list says. Once it is another, this window still runs the one it loaded. */
let pageBuild = "";
function pageChanged(got) {
    const now = isRecord(got) ? text(got.page) : "";
    if (!now || now === pageBuild)
        return;
    if (pageBuild) {
        document.querySelector("body > .new-version")?.remove();
        document.body.append(newerNotice(w("shellUpdated"), w("reload"), () => location.reload()));
    }
    pageBuild = now;
}
let loading = 0;
async function loadApps() {
    const request = ++loading;
    const signal = soon();
    try {
        const [got, views, docs] = await Promise.all([
            api(publicMode ? "/shell/public" : "/shell/apps", { signal }),
            publicMode ? null : api("/shell/views", { signal }).catch(() => null),
            canEdit() ? api(endpoint, { signal }).catch(() => null) : null,
        ]);
        if (request !== loading)
            return;
        pageChanged(got);
        const next = listIn(got, "apps");
        const indexed = indexApps(next);
        if (seat && editChanged(got)) {
            seat.edit = got.edit;
            $("to-edit").hidden = !seat.edit;
            if (!seat.edit) {
                if (mode === "edit")
                    setMode("none");
                for (const editor of editors.values())
                    editor.dispose();
                editors.clear();
            }
        }
        previewUpdates(indexed);
        for (const old of apps) {
            if (sameInstallation(old, indexed.get(old.id)))
                continue;
            stage?.forget(old.id);
            editors.get(old.id)?.dispose();
            editors.delete(old.id);
            picked = picked.filter((id) => id !== old.id);
            forgetConversation(editorKey(old.id, old.installation));
        }
        apps = next;
        byID = indexed;
        if (chooser?.el.isConnected)
            refreshChooser();
        if (canEdit())
            takeParts(partsIn(got));
        if (views)
            saved = listIn(views, "views");
        if (docs) {
            for (const [key, doc] of documents)
                if (!doc.id.startsWith("t"))
                    documents.delete(key);
            for (const raw of listIn(docs, "views")) {
                try {
                    const doc = webView(raw);
                    documents.set(viewKey(doc.id), doc);
                }
                catch { /* A malformed document cannot hide the other apps. */ }
            }
            picked = picked.filter(key => !isWebView(key) || documents.has(key));
        }
        appsLoaded = true;
        appsFailed = false;
        if (seat && isRecord(got))
            void keepUp(apps, text(got.keep), renderApps);
        $("apps-error").hidden = true;
    }
    catch (err) {
        if (request !== loading || errorStatus(err) === 401)
            return;
        appsFailed = true;
        $("apps-error").textContent = w("appsError") + errorMessage(err);
        $("apps-error").hidden = false;
    }
    renderApps();
    route();
}
// ----------------------------------------------------------------- start ---
/** The manifest the page is added to a home screen or installed with. Apple's browsers give what is added a storage of its
 *  own, where the device isn't known, so there it starts with a code that lets it in (homescreen.go). Every other browser
 *  shares its own, and is never given one. A browser reads the first manifest of a page alone, so index.html links none. */
function linkManifest(device) {
    const own = device && !standalone && navigator.vendor.startsWith("Apple");
    document.head.append(h("link", { rel: "manifest", crossorigin: "use-credentials", href: "/shell/manifest.json" + (own ? "?start" : "") }));
}
async function start() {
    document.documentElement.lang = lang;
    if (location.pathname === "/.webapps/home" && wrappedHome() || new URLSearchParams(location.search).has("start")) {
        history.replaceState(history.state, "", "/" + location.hash);
    }
    onUnauthorised(() => {
        useToken("");
        if (!seat?.guestView)
            showNoToken();
    });
    // A device at its home is given its token there, by its page alone.
    const current = await deviceSeat();
    linkManifest(!!current);
    if (current === undefined) {
        showNoToken();
        return;
    }
    seat = current;
    if (seat?.guestView) {
        showGuest(seat.guestView);
        return;
    }
    if (seat) {
        onUnauthorised(() => location.reload()); // forgotten, or no longer approved: its home says what to do
    }
    // A tab opened from another (Cmd or Ctrl and click) asks that one for the token.
    // A failed or replayed launch must not silently become a fresh owner session.
    const params = new URLSearchParams(location.hash.slice(1));
    const local = !seat && location.protocol === "http:" && location.hostname === "127.0.0.1";
    const tok = (await takeToken()) || (await askPeers());
    if (!tok && (await startPublic()))
        return;
    if (!tok && !(local && !params.has("launch") && !params.has("token") && await openLocalBrowser())) {
        if ($("no-token").hidden)
            showNoToken();
        return;
    }
    answerPeers();
    renderTopLine();
    if (seat) {
        $("welcome").hidden = true;
        for (const id of ["to-settings", "to-remote", "to-chat"])
            $(id).hidden = !owns();
        if (!seat.edit)
            $("to-edit").hidden = true;
        holdServed();
    }
    if (owns()) {
        if (local) {
            setupBrowsers();
            setupInstall();
        }
        const host = await hostSetup().catch(() => null);
        if (host?.step === "setup") {
            firstSetup(host);
            return;
        }
        if (host) {
            $("network-title").textContent = w("networkTitle");
            $("network-block").hidden = false;
            readNetwork = setupNetwork(host);
        }
        // Creator, the agent runtimes and the connectors are the computer's own screen's alone.
        if (seat)
            for (const id of ["parts", "connectors"]) {
                const block = $(id).closest("section");
                block?.removeAttribute("data-page");
                block?.toggleAttribute("hidden", true);
            }
        readOverview = setupOverview(() => pending, !seat);
        setupRemote(!!seat);
        const dock = $("dock");
        dock.setAttribute("aria-label", w("apps"));
        if (!seat)
            dock.append(h("button", { class: "dock-item", id: "to-make", type: "button", onclick: openMake }, icon(icons.newChat), w("make")));
        dock.append(h("button", { class: "dock-item", id: "to-add", type: "button", onclick: () => showAdd() }, icon(icons.download), w("addTitle")));
    }
    $("settings-title").textContent = w("settings");
    const pageWords = { overview: "overview", devices: "remoteTitle", connectors: "connTitle", approvals: "choices", activity: "activity", general: "general" };
    $("settings-pages").setAttribute("aria-label", w("settings"));
    $("settings-pages").append(...SETTINGS.filter((page) => !seat || page !== "connectors" && page !== "approvals").map((page) => h("a", { href: "#" + hashOf({ kind: "settings", page }), text: w(pageWords[page]) })));
    $("apps-title").textContent = w("apps");
    $("views-title").textContent = w("views");
    for (const [id, key] of [
        ["name-title", "nameTitle"], ["name-label", "nameLabel"], ["name-help", "nameHelp"], ["name-save", "save"],
        ["tour-again-title", "tourAgainTitle"], ["tour-again-help", "tourAgainHelp"], ["tour-again", "tourAgain"],
        ["parts-title", "partsTitle"], ["overview-waiting-title", "overviewWaiting"], ["overview-access-title", "overviewAccess"],
        ["overview-latest-title", "overviewLatest"], ["overview-all", "overviewAll"], ["activity-title", "activity"], ["activity-empty", "activityNone"], ["connectors-title", "connTitle"], ["approvals-title", "choices"],
    ])
        $(id).textContent = w(key);
    $("apps-none").textContent = w("appsNone");
    const pages = [...(site ? [h("a", { class: "muted", id: "site-line", href: "https://" + site, target: "_blank", rel: "noopener noreferrer" }, w("siteLine", site))] : []),
        ...textLinks("muted", "_blank")];
    $("settings-foot").append(...pages);
    $("settings-foot").hidden = pages.length === 0;
    showParts();
    // HTML maxlength counts UTF-16 units. The server accepts 60 Unicode code points.
    for (const id of ["welcome-name", "name-input", "view-name", "make-name"]) {
        const input = $(id, HTMLInputElement);
        input.addEventListener("input", () => {
            const length = [...input.value.trim()].length;
            input.setCustomValidity(length > 0 && length <= 60 ? "" : w("makeNameLength"));
        });
        input.form?.closest("dialog")?.addEventListener("close", () => input.setCustomValidity(""));
    }
    $("make-title").textContent = w("make");
    for (const [kind, key] of [["app", "kindApp"], ["view", "viewKind"]]) {
        document.querySelector('label[for="make-kind-' + kind + '"]')?.replaceChildren(w(key));
        $("make-kind-" + kind).addEventListener("change", () => chooseKind(kind));
    }
    $("make-name-label").textContent = w("makeName");
    $("make-start").textContent = w("makeStart");
    $("make-cancel").textContent = w("cancel");
    $("make-cancel").addEventListener("click", () => $("make-dialog", HTMLDialogElement).close());
    $("view-title").textContent = w("viewTitle");
    $("view-help").textContent = w("viewHelp");
    $("view-name-label").textContent = w("nameTitle");
    $("view-save").textContent = w("save");
    $("view-cancel").textContent = w("cancel");
    $("view-cancel").addEventListener("click", () => $("view-dialog", HTMLDialogElement).close());
    $("make-form").addEventListener("submit", (e) => {
        e.preventDefault();
        void makeApp();
    });
    $("welcome-title").textContent = w("welcome");
    $("welcome-text").textContent = w("nameIt");
    $("welcome-save").textContent = w("save");
    $("chat-close").append(icon(icons.cross));
    $("chat-close").title = w("close");
    $("chat-close").setAttribute("aria-label", w("close"));
    $("chat-close").addEventListener("click", closeChat);
    const assistant = $("chat-drawer", HTMLDialogElement);
    assistant.oncancel = (e) => { e.preventDefault(); closeChat(); };
    assistant.onclick = (e) => {
        if (e.target !== assistant)
            return;
        const box = assistant.getBoundingClientRect();
        if (e.clientX < box.left || e.clientX > box.right || e.clientY < box.top || e.clientY > box.bottom)
            closeChat();
    };
    document.addEventListener("keydown", (e) => {
        if (e.key !== "Escape" || e.defaultPrevented || document.querySelector("dialog[open]"))
            return;
        if (mode !== "none")
            setMode("none");
    });
    tour = setupTour(() => prefs.set("tour", "done"), () => !canEdit() || parts.creator);
    if (canEdit())
        readParts = setupParts(() => parts, (next) => {
            takeParts(next);
            renderApps();
            agentsChanged();
            if (view.kind !== "settings")
                route(); // left before the answer came: Creator shows it too
        }, !!readNetwork);
    $("tour-again").addEventListener("click", showTour);
    settingsBack({ kind: "home" });
    $("welcome").addEventListener("submit", (e) => {
        e.preventDefault();
        void putName($("welcome-name", HTMLInputElement).value, $("welcome-error"));
    });
    $("welcome-keep").addEventListener("click", () => void putName(shellName, $("welcome-error")));
    $("name-form").addEventListener("submit", (e) => {
        e.preventDefault();
        void saveName();
    });
    stage = setupStage({ app: appOf, resized, home: () => go({ kind: "home" }), editor: editorFor, paired: !!seat, ...splitTools,
        ...(canEdit() && {
            creator: creatorFor, webView: openDocument, viewTitle,
            openCreator: (app) => go({ kind: "panes", layout: "cols", panes: [app, CREATOR], sizes: [50, 50] }),
            editStarter: (key) => changePane(key, makeKey(appIn(key))),
            creatorOn: canMake,
        }) });
    if (!seat && !publicMode)
        setupJoining($("stage"), (id) => apps.find((a) => a.id === id));
    const chatVisible = () => !stopped && assistant.open && document.visibilityState === "visible";
    // Only the owner may see a combined queue across apps.
    const boxes = !owns() ? null : setupBoxes({ visible: () => !stopped && document.visibilityState === "visible", onPending: setPendingTotal, title: panelTitle, isStopped: () => stopped,
        appName: (id) => cardApp(id, apps.find((a) => a.id === id)?.name) });
    const computer = seat
        ? {}
        : {
            rename: async (name) => {
                const error = h("p", {});
                if (!(await putName(name, error)))
                    throw new Error(error.textContent || "It couldn't be renamed.");
                return shellName;
            },
            addDevice: (scope) => showDeviceCode(scope, apps),
        };
    chat = canEdit()
        ? setupChat({
            isStopped: () => stopped,
            onAppSaved: async (id) => {
                const before = byID;
                await loadApps();
                return byID !== before ? appOf(id) : undefined;
            },
            functions: [
                ...assistantFunctions({ apps: () => apps, loadApps, views: () => saved, current: () => view, go, saveView, removeView, tour: showTour, ...computer }),
                showWebView((doc) => previewDocument(doc)),
            ],
        })
        : null;
    if (chat)
        work = setupWork(appOf, () => stopped, canAsk, () => {
            showChat(true);
            boxes?.viewChanged();
            chat?.shown();
        }, closeChat, () => boxes?.viewChanged());
    const pollActivity = setupActivity(() => !stopped && view.kind === "settings" && (view.page === "overview" || view.page === "activity"));
    viewListeners.push(() => {
        void pollActivity();
        void work?.refresh();
        boxes?.viewChanged();
        if (chatVisible() && canAsk())
            chat?.shown();
    });
    document.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "visible") {
            void pollActivity();
            void pollStatus();
            void boxes?.poll();
        }
    });
    window.addEventListener("hashchange", route);
    window.addEventListener("focus", () => {
        if (view.kind !== "settings")
            void loadApps();
        else if (view.page === "overview")
            void readParts?.(); // an agent runtime may have been installed or signed in meanwhile
    });
    const adding = seat ? null : takeAddStart();
    // What is dropped on the home is offered as what is chosen in Add a web app.
    if (owns()) {
        document.addEventListener("dragover", (e) => {
            if (view.kind === "home" && e.dataTransfer?.types.includes("Files"))
                e.preventDefault();
        });
        document.addEventListener("drop", (e) => {
            if (view.kind !== "home" || document.querySelector("dialog[open]"))
                return;
            const given = dropped(e.dataTransfer);
            if (!given)
                return;
            e.preventDefault();
            showAdd({ given });
        });
    }
    route();
    if (adding)
        showAdd(adding);
    const previous = shellName;
    void loadName().then(() => {
        const input = $("name-input", HTMLInputElement);
        if (view.kind === "settings" && input.value === previous)
            input.value = shellName;
    });
    void loadApps().then(() => pollStatus());
    void boxes?.poll();
}
/** On a device's home: keeps open the page of each app the device may serve, out of sight (holding.ts). */
function holdServed() {
    const box = h("div", { class: "holding", hidden: true, "aria-hidden": "true" });
    document.body.append(box);
    const slots = new Map();
    const strings = (got, key) => {
        const list = isRecord(got) ? got[key] : undefined;
        return Array.isArray(list) ? list.filter((v) => typeof v === "string") : [];
    };
    hold({
        open(id) {
            const app = byID.get(id);
            if (!app?.url)
                return false;
            const slot = h("div", { class: "slot" });
            slots.set(id, slot);
            box.append(slot);
            heldFrame(slot, app);
            return true;
        },
        reload(id) {
            const app = byID.get(id), slot = slots.get(id);
            if (app?.url && slot)
                heldFrame(slot, app);
        },
        close(id) {
            slots.get(id)?.remove();
            slots.delete(id);
        },
    }, async () => {
        const got = await api("/shell/serving", { signal: soon() });
        return { serve: strings(got, "serve"), serving: strings(got, "serving") };
    });
}
/** Identify the home first. An unavailable home must never resume a previous profile's session. */
async function deviceSeat() {
    try {
        requireHomeWorker();
        const res = await fetch("/shell/seat", { credentials: "same-origin", cache: "no-store", redirect: "error" });
        if (wrappedHome() && res.status !== 200)
            return undefined;
        if (res.status === 404)
            return null; // Public home or an older shell.
        if (res.status === 204) {
            const id = res.headers.get("X-WebApps-Profile");
            if (!id || !/^[a-f0-9]{32}$/.test(id))
                return undefined;
            useProfile(id);
            return null;
        }
        if (!res.ok)
            return undefined;
        const got = await res.json();
        if (!isRecord(got) || got.seat !== "device" || !text(got.token))
            return undefined;
        useToken(text(got.token));
        return { edit: got.edit === true, manage: got.manage === true, guestView: text(got.guestView) };
    }
    catch {
        return undefined;
    }
}
/** The tour again, on the home: from the settings, or as the assistant shows it. */
function showTour() {
    try {
        localStorage.removeItem("webapps-shell-tour");
    }
    catch {
        // private mode: it shows again on this page all the same
    }
    go({ kind: "home" });
}
const SYSTEMS = { windows: "Windows", macos: "macOS", linux: "Linux", raspberrypi: "Raspberry Pi" };
/** The system this browser runs on, as the installers name it, or ios or android on a phone or tablet. */
function systemHere() {
    const ua = navigator.userAgent;
    if (/iPhone|iPad|iPod/.test(ua) || (/Macintosh/.test(ua) && navigator.maxTouchPoints > 1))
        return "ios";
    if (/Android/.test(ua))
        return "android";
    if (/Windows/.test(ua))
        return "windows";
    if (/Macintosh|Mac OS X/.test(ua))
        return "macos";
    if (/Linux|X11/.test(ua) && !/CrOS/.test(ua))
        return "linux";
    return "";
}
/** A public home's dock, as a computer's: ytre for each system, this one's first; on a phone, how to add this page
 *  to its home screen, as an app of its own under any name. */
function renderDock(installers) {
    const dock = $("dock");
    dock.replaceChildren();
    const here = systemHere();
    if (here === "ios" || here === "android") {
        dock.setAttribute("aria-label", w("addHome"));
        dock.append(h("button", { class: "dock-item", type: "button", onclick: () => openAddSheet(here) }, icon(icons.addHome), h("span", { text: w("addHome") })));
    }
    else {
        // Only an available download moves to the front on its own platform.
        const systems = Object.keys(SYSTEMS).filter((k) => installers.some((i) => i.system === k));
        if (installers.some((i) => i.system === here && i.url)) {
            systems.sort((a, b) => Number(b === here) - Number(a === here));
        }
        for (const sys of systems) {
            const name = SYSTEMS[sys] ?? sys;
            const of = installers.filter((i) => i.system === sys && typeof i.url === "string" && i.url !== "");
            const cls = "dock-item" + (sys === here ? " here" : "");
            if (of.length === 0) {
                // Coming soon: said over the button when a mouse is on it, or once it's chosen.
                const note = h("div", { class: "dock-menu dock-note", id: "dock-" + sys, popover: "", text: w("soon") });
                const button = h("button", { class: "dock-item soon", type: "button", popovertarget: note.id, popovertargetaction: "show",
                    "aria-describedby": note.id }, icon(icons.info), h("span", { text: name }));
                aboveIt(button, note);
                button.addEventListener("pointerenter", (event) => { if (event.pointerType === "mouse")
                    menu.show(note); });
                button.addEventListener("pointerleave", (event) => { if (event.pointerType === "mouse")
                    menu.show(note, false); });
                dock.append(button);
                dock.after(note);
                continue;
            }
            const label = [icon(icons.download), h("span", { text: name })];
            const version = of.every((i) => i.version === of[0]?.version) ? of[0]?.version : "";
            const title = w("getFor").replace("{os}", name) + (version ? " · " + version : "");
            if (sys === "raspberrypi") {
                dock.append(h("button", { class: cls, type: "button", title, onclick: () => openCardSheet(of[0]?.url ?? "") }, ...label));
                continue;
            }
            if (of.length === 1) {
                dock.append(h("a", { class: cls, href: of[0]?.url, download: "", title }, ...label));
                continue;
            }
            const builds = h("div", { class: "dock-menu", id: "dock-" + sys, popover: "" }, ...of.filter((i) => !i.arch).map((i) => h("a", { class: "store", href: i.url }, h("span", {}, w("fromStore"), h("em", { text: w("recommended") })), h("small", { text: i.version ?? "" }))), of.some((i) => !i.arch) && of.some((i) => i.signing === "unsigned") ? h("p", {}, ...marked(w("unsigned"))) : null, ...of.filter((i) => i.arch).map((i) => h("a", { href: i.url, download: "" }, h("span", { text: w(i.arch === "arm64" ? "archArm" : "archX64") }), h("small", { text: i.version ?? "" }))));
            const button = h("button", { class: cls, type: "button", title, popovertarget: builds.id }, ...label);
            aboveIt(button, builds);
            dock.append(button);
            dock.after(builds);
        }
        if (systems.length)
            dock.setAttribute("aria-label", w("getProduct"));
    }
    dock.hidden = dock.childElementCount === 0;
}
/** A dock's menu opens over its button, as a dock's menus do. It isn't in the dock, whose blur would hold it there
 *  in a browser without popovers. */
function aboveIt(button, over) {
    function place() {
        const at = button.getBoundingClientRect();
        over.style.setProperty("--button-center", `${at.left + at.width / 2}px`);
        over.style.bottom = `${window.innerHeight - at.top + 16}px`;
        over.style.maxHeight = `${Math.max(0, at.top - 28)}px`;
    }
    over.addEventListener("beforetoggle", (e) => {
        if (!menu.opening(e)) {
            window.removeEventListener("resize", place);
            return;
        }
        place();
        window.addEventListener("resize", place);
    });
}
/** At the foot of a public home: how to build a web app, and what it has to say of itself. */
function renderFoot() {
    $("home-foot").append(h("p", { class: "foot-links" }, h("button", { class: "foot-line", id: "build-line", type: "button", text: w("buildLine"), onclick: openBuildSheet }), ...aboutLinks("foot-line")));
}
/** Links to the distribution's privacy policy and terms, if it has them, and to ytre's license (license.html). */
const aboutLinks = (look) => [...textLinks(look), h("a", { class: look, id: "license-line", href: "/shell/license.html" }, w("licenseLine"))];
/** Links to the distribution's privacy policy and terms, those it has. */
function textLinks(look, tab) {
    return [[privacy, "privacy-line", "privacyLine"], [terms, "terms-line", "termsLine"]].filter(([at]) => at)
        .map(([at, id, word]) => h("a", { class: look, id, href: "https://" + at, target: tab, rel: "noopener noreferrer" }, w(word)));
}
/** A step's words, with what the screen shows (between asterisks) in bold. */
function marked(words) {
    return words.split("*").map((part, i) => (i % 2 ? h("strong", { text: part }) : part));
}
/** How to add this page to the home screen, on the phone's own system: a sheet from the foot of the screen. */
function openAddSheet(here, lead = w("addLead")) {
    const steps = here === "ios" ? ["addIos1", "addIos2", "addIos3"] : ["addAndroid1", "addAndroid2", "addAndroid3"];
    openSheet(w("addHome"), lead, h("ol", { class: "sheet-steps" }, steps.map((k) => h("li", {}, h("span", {}, ...marked(w(k)))))), h("p", { class: "sheet-other", text: w("addOther") }));
}
/** How to get a web app out of a project in one's own AI chat. */
function openBuildSheet() {
    const reference = location.origin + "/llms.txt";
    openSheet(w("buildTitle"), w("buildLead"), ...promptBox(reference), h("ol", { class: "sheet-steps" }, ["build1", "build2", "build3"].map((k) => h("li", {}, h("span", {}, ...marked(w(k)))))), referenceLink(reference));
}
/** How to put the download on a Raspberry Pi's memory card. */
function openCardSheet(url) {
    openSheet(w("cardTitle"), w("cardLead"), h("ol", { class: "sheet-steps" }, h("li", {}, h("a", { class: "button", id: "card-download", href: url, download: "", text: w("card1") })), ["card2", "card3"].map((k) => h("li", {}, h("span", {}, ...marked(w(k)))))), h("p", { class: "sheet-other", text: w("cardMark") }));
}
function openSheet(title, lead, ...body) {
    const sheet = $("add-sheet");
    sheet.replaceChildren(h("h2", { class: "sheet-head", id: "sheet-title", text: title }), h("p", { class: "sheet-lead", text: lead }), ...body, h("button", { class: "button primary sheet-done", type: "button", text: w("done"), onclick: () => sheet.close() }));
    sheet.onclick = (e) => {
        if (e.target === sheet)
            sheet.close();
    };
    sheet.showModal();
    sheet.scrollTop = 0;
}
/** Older iPads expose the prefixed API. Follow the browser's state, including Escape and system gestures. */
function fullscreenButton() {
    if (standalone)
        return null;
    const root = document.documentElement;
    const doc = document;
    const standard = doc.fullscreenEnabled && typeof root.requestFullscreen === "function" && typeof doc.exitFullscreen === "function";
    const prefixed = !standard && doc.webkitFullscreenEnabled !== false &&
        typeof root.webkitRequestFullscreen === "function" && typeof doc.webkitExitFullscreen === "function";
    const button = h("button", { class: "pill", id: "to-fullscreen", type: "button" });
    const active = () => (standard ? doc.fullscreenElement : doc.webkitFullscreenElement) === root;
    const update = () => {
        const on = active();
        button.title = w(on ? "exitFullscreen" : "fullscreen");
        button.setAttribute("aria-label", button.title);
        button.replaceChildren(icon(on ? icons.exitFullscreen : icons.fullscreen));
        stage?.fullscreen(on);
    };
    const help = () => {
        const here = systemHere();
        if (!active() && (here === "ios" || here === "android"))
            openAddSheet(here, w("fullscreenHome"));
        else
            openSheet(w("fullscreen"), w("fullscreenManual"));
    };
    button.onclick = async () => {
        try {
            if (standard)
                await (active() ? doc.exitFullscreen() : root.requestFullscreen());
            else if (!prefixed)
                help();
            else if (active())
                doc.webkitExitFullscreen?.();
            else
                root.webkitRequestFullscreen?.();
        }
        catch {
            help();
        }
    };
    doc.addEventListener(prefixed ? "webkitfullscreenchange" : "fullscreenchange", update);
    if (prefixed)
        doc.addEventListener("webkitfullscreenerror", help);
    update();
    return button;
}
/** Where ytre's own code is, open to read: the public home links to it. */
const CODE = "https://github.com/matapao/ytre";
/** A phone that steers a public home's screen: it came by the screen's code (?steer). */
const steering = () => new URLSearchParams(location.search).has("steer");
/** A sign on the top line, as a computer's menu bar has: a small icon that shows what it does when chosen. */
function barSign(id, glyph, label, ...body) {
    const pop = h("div", { class: "bar-pop", id: id + "-pop", popover: true }, ...body);
    const button = h("button", { class: "pill", id: "to-" + id, type: "button", title: label, "aria-label": label, popovertarget: id + "-pop" }, icon(glyph));
    pop.addEventListener("beforetoggle", (e) => {
        if (!menu.opening(e))
            return;
        const r = button.getBoundingClientRect();
        pop.style.inset = `${r.bottom + 8}px ${Math.max(12, innerWidth - Math.max(312, r.right))}px auto auto`;
    });
    $("home").append(pop);
    return button;
}
/** A phone stays a phone in landscape. A narrow pane on a tablet can still be a display. */
const shortSide = Math.min(window.screen.width, window.screen.height) || Math.min(innerWidth, innerHeight);
const phoneScreen = /iPhone|iPod|Android.*Mobile/.test(navigator.userAgent) ||
    (navigator.maxTouchPoints > 0 && shortSide <= 600);
/** A public home that was installed, or added to a home screen, has its apps and little else. What it says of them, and what it
 *  has to download, is for whoever opens it in a browser. */
const appsAlone = () => publicMode && standalone;
/** Both homes share the split and fullscreen controls. Only a public home offers the other language, and steering. */
function renderTopLine() {
    const nav = $("home-nav");
    const sign = (id, glyph, label) => {
        const button = $(id);
        button.title = label;
        button.setAttribute("aria-label", label);
        button.prepend(icon(glyph));
        return button;
    };
    sign("to-split", icons.split, w("sideBySide")).onclick = () => setMode(mode === "split" ? "none" : "split");
    if (publicMode) {
        if (steering()) {
            $("home-title").after(h("p", { class: "bar-tagline", id: "bar-tagline" }, h("span", { class: "steer-dot", "aria-hidden": "true" }), w("steerReaching")));
            return;
        }
        publicTools(nav);
    }
    else {
        sign("to-chat", icons.assistant, w("chat"));
        sign("to-settings", icons.settings, w("settings"));
        sign("to-edit", icons.pencil, w("edit")).onclick = () => setMode(mode === "edit" ? "none" : "edit");
        const preview = h("input", { type: "checkbox", id: "live-preview", autocomplete: "off" });
        const button = barSign("preview", icons.preview, w("livePreview"), h("label", { class: "preview-option" }, preview, w("livePreview"), h("span", { class: "muted", text: w("previewWarning") })));
        button.setAttribute("aria-pressed", "false");
        preview.onchange = () => {
            livePreview = preview.checked;
            button.setAttribute("aria-pressed", String(livePreview));
        };
        nav.append(button);
    }
    const fullscreen = fullscreenButton();
    if (fullscreen)
        nav.append(fullscreen);
}
function publicTools(nav) {
    const other = lang === "nb" ? "en" : "nb", look = standalone ? "bar-item" : "pill worded";
    const language = h("button", { class: look, id: "to-language", type: "button", lang: other, text: other === "nb" ? "Norsk" : "English", onclick: () => speak(other) });
    if (!standalone)
        nav.prepend(language);
    if (!phoneScreen)
        nav.append(barSign("steer", icons.qr, w("wayPhone"), h("figure", { class: "steer-qr", hidden: true }, h("img", { id: "steer-qr", alt: w("wayPhone"), width: 228, height: 228 })), h("h2", { text: w("wayPhone") }), h("p", { text: w("steerHow") }), h("p", { class: "steer-state", id: "steer-state", role: "status" }), h("button", { class: "button", id: "steer-stop", type: "button", hidden: true, text: w("steerStop") })));
    if (standalone)
        nav.append(barSign("more", icons.more, w("more"), language, ...aboutLinks(look)));
    else if (!phoneScreen)
        nav.append(barSign("assistant", icons.assistant, w("chat"), h("h2", { text: w("chat") }), h("p", { text: w("chatHow") })), h("a", { class: "pill", id: "to-code", href: CODE, target: "_blank", rel: "noopener noreferrer", title: w("code"), "aria-label": w("code") }, icon(icons.github)));
}
/** A public home, when this is one (/shell/public answers): its apps' icons, each opening on the stage. */
async function startPublic() {
    let got;
    try {
        requireHomeWorker();
        const res = await fetch("/shell/public", { credentials: "omit" });
        if (!res.ok)
            return false;
        got = await res.json();
    }
    catch {
        return false;
    }
    publicMode = true;
    document.body.classList.add("public");
    document.body.classList.toggle("steering", steering());
    document.body.classList.toggle("installed", standalone && !steering());
    for (const id of ["to-chat", "to-settings", "to-remote", "to-split", "to-edit", "welcome"])
        $(id).hidden = true;
    const name = got.name;
    if (typeof name === "string" && name)
        shellName = name;
    $("home-title").textContent = shellName;
    renderTopLine();
    $("apps-title").textContent = w("apps");
    $("views-title").textContent = w("views");
    $("apps-none").textContent = w("appsNone");
    stage = setupStage({ app: appOf, resized, home: () => go({ kind: "home" }), editor: () => h("div", {}), letters: true, ...(!phoneScreen && splitTools) });
    apps = listIn(got, "apps");
    byID = indexApps(apps);
    appsLoaded = true;
    renderApps();
    if (steering()) {
        $("home").hidden = false;
        phone(appOf);
        return true;
    }
    if (!standalone) {
        const installers = listIn(got, "installers"), on = systemHere();
        $("home-foot").before(story(apps, !phoneScreen, !installers.some((i) => i.url) ? "" : on === "ios" || on === "android" ? "there" : "here"));
        renderDock(installers);
        renderFoot();
    }
    if (!phoneScreen)
        viewListeners.push(screen(appOf, () => view.kind === "panes" ? view.panes : [], id => go(id ? { kind: "panes", layout: "cols", panes: [id], sizes: [100] } : { kind: "home" }), !standalone));
    window.addEventListener("hashchange", route);
    route();
    return true;
}
void start();
