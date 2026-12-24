// An app's editor, a pane of the stage like any app: the app as it is now fills it, and on its right a panel
// holds the conversation with the person's own agent runtime, which works in the app's own folder, what a version
// changed in the app's files, and the app's versions, each to go back to. Every turn that changed the app is
// a version (the shell's revisions); the app reloads as one ends. ytre shapes nothing of the app: what it
// is and looks like is the person's and their runtime's.
import { sourceEditor } from "./source.js";
import { appFrame } from "./home.js";
import { w } from "./words.js";
import { api, errorMessage, isRecord, listIn, profileKey, text } from "./api.js";
import { h, icon, timeEl, refreshTimes, fullTime, reloadFrame, tellSize } from "./dom.js";
import { icons } from "./icons.js";
import { Conversation, conversationDom, emptyConversation } from "./chat.js";
import { closePaneButton, creatorMark, starterPreview } from "./creator.js";
import { diff } from "./diff.js";
const WIDTHS = [
    { key: "desktop", word: "widthFull", px: 0 },
    { key: "tablet", word: "widthTablet", px: 820 },
    { key: "phone", word: "widthPhone", px: 390 },
];
const TABS = [
    { key: "chat", word: "conversation" },
    { key: "files", word: "projectFiles" },
    { key: "changes", word: "tabChanges" },
    { key: "history", word: "tabHistory" },
];
/** A version's line as the person reads it: the shell's own (revisions.go, assistants.go) in the page's words, theirs as written. */
function said(message) {
    const m = /^(Made|Installed|A copy of|Back to:|From the folder:|Assistant:|Creator:) (.+)$/s.exec(message);
    if (message === "As it was" || message === "Before deployment")
        return w("vAsWas");
    if (message === "Before going back")
        return w("vBeforeBack");
    if (message === "Creator")
        return w("creator");
    if (!m)
        return message;
    const rest = m[2] ?? "";
    if (m[1] === "Assistant:")
        return w("chat") + ": " + rest;
    if (m[1] === "Creator:")
        return w("creator") + ": " + rest;
    if (m[1] === "Made")
        return w("vMade", rest);
    if (m[1] === "Installed")
        return w("vInstalled", rest);
    if (m[1] === "A copy of")
        return w("aCopy", rest);
    if (m[1] === "From the folder:")
        return w("vFromFolder", fullTime(rest));
    return w("vBack", said(rest));
}
function counts(added, removed) {
    const label = w("linesAddedRemoved").replace("{added}", String(added)).replace("{removed}", String(removed));
    return h("span", { class: "counts", title: label }, h("span", { class: "visually-hidden", text: label }), h("span", { class: "plus", "aria-hidden": "true", text: "+" + added }), h("span", { class: "minus", "aria-hidden": "true", text: "−" + removed }));
}
const STATUS_WORD = { added: "fileAdded", removed: "fileRemoved", changed: "fileChanged" };
/** What changed in a file's text, compared here; none for a file that isn't text, is too large or only moved. */
function compared(f) {
    return f.binary || f.large ? undefined : diff(f.before ?? "", f.after ?? "");
}
function fileEl(f, d) {
    const summary = h("summary", { class: "file-sum" }, h("span", { class: "file-status status-" + f.status, text: w(STATUS_WORD[f.status]) }), h("span", { class: "file-path", text: f.path }), f.from ? h("span", { class: "muted small", text: w("fileFrom", f.from) }) : null, d ? counts(d.added, d.removed) : null);
    const note = f.binary ? "fileBinary" : f.large ? "fileLarge" : "";
    const body = note ? h("p", { class: "muted small file-note", text: w(note) }) : d?.hunks.length ? diffEl(d) : null;
    return h("details", { class: "file", open: !d || d.added + d.removed <= 400 }, summary, body);
}
/** A file's changes, its lines marked as added, removed or kept; each keeps its + or − too. */
function diffEl(d) {
    const pre = h("pre", { class: "diff" });
    for (const hunk of d.hunks) {
        pre.append(h("span", { class: "diff-line hunk", text: `@@ -${hunk.from},${hunk.fromCount} +${hunk.to},${hunk.toCount} @@\n` }));
        for (const line of hunk.lines) {
            const cls = line.op === "+" ? "add" : line.op === "-" ? "del" : "ctx";
            pre.append(h("span", { class: "diff-line " + cls }, line.op + line.text, line.noEnd ? h("span", { class: "muted", text: " " + w("noLineEnd") }) : null, "\n"));
        }
    }
    return pre;
}
let editors = 0;
export function editorKey(id, installation = "") {
    return profileKey("make-" + id + (installation ? ":" + installation : ""));
}
export function makeEditor(id, o) {
    const n = ++editors;
    const uid = (part) => `editor-${n}-${part}`;
    const app = () => o.app() ?? { id, name: id, url: "about:blank" };
    const installation = app().installation ?? "";
    const told = { 423: w("makeBusy") };
    const locked = () => Boolean(app().locked);
    let historyRequest = 0;
    let changesRequest = 0;
    let tab = !o.agent ? "history" : o.ask() ? "chat" : "files";
    let selected = ""; // when the version whose changes show was saved; "" the newest
    let versions = [];
    // ------------------------------------------------------------ the app ---
    let frame = appFrame("", { class: "editor-frame" });
    const frameBox = h("div", { class: "editor-frame-box" }, frame);
    let loads = 0;
    const reload = () => {
        if (frame.hidden)
            return;
        loads++;
        reloadFrame(frame, app().url);
    };
    const syncPreview = () => {
        if (frame.hidden === !!app().starter)
            return;
        if (app().starter) {
            // A new frame, so the page that was here ends.
            const empty = appFrame(frame.title, { class: "editor-frame", hidden: true });
            frame.replaceWith(empty);
            frame = empty;
            frameBox.append(starterPreview(app().name, undefined, o.ask()));
        }
        else {
            frame.hidden = false;
            frameBox.querySelector(".preview-empty")?.remove();
            reload();
        }
    };
    /** The app has changed: read what it is now, and load it once. */
    const renew = async () => {
        const before = loads;
        await o.appsChanged();
        syncPreview();
        if (loads === before)
            reload();
    };
    const widths = h("div", { class: "segmented", role: "radiogroup", "aria-label": w("previewWidth") });
    for (const wd of WIDTHS) {
        const rid = uid("w-" + wd.key);
        widths.append(h("input", {
            type: "radio",
            name: uid("width"),
            id: rid,
            checked: wd.px === 0,
            onchange: () => {
                frameBox.style.setProperty("--frame-w", wd.px ? wd.px + "px" : "100%");
                frameBox.classList.toggle("framed", wd.px > 0);
            },
        }), h("label", { for: rid, title: w(wd.word) }, icon(icons[wd.key]), h("span", { class: "visually-hidden", text: w(wd.word) })));
    }
    const side = h("aside", { class: "editor-side", id: uid("side"), "aria-label": w("panel") });
    const panelButton = h("button", { class: "icon-button editor-toggle", type: "button",
        "aria-controls": side.id, "aria-expanded": "true", title: w("panel") }, h("span", { class: "wide-toggle" }, icon(icons.panel), h("span", { class: "visually-hidden", text: w("panel") })), h("span", { class: "narrow-toggle" }, icon(icons.preview), w("preview")));
    panelButton.addEventListener("click", () => {
        const open = side.hidden;
        side.hidden = !open;
        panelButton.setAttribute("aria-expanded", String(open));
        panelButton.querySelector(".narrow-toggle")?.replaceChildren(icon(open ? icons.preview : icons.panel), w(open ? "preview" : o.agent ? "creator" : "tabHistory"));
        if (open && tab === "chat")
            conversation?.shown();
    });
    const bar = h("div", { class: "editor-bar", role: "group", "aria-label": w("previewOf", app().name) }, closePaneButton(o.close), o.agent && h("button", { class: "editor-projects", type: "button", title: w("openCreator"), "aria-label": w("openCreator"),
        onclick: o.projects }, creatorMark(), h("span", { text: w("creator") })), h("span", { class: "editor-bar-gap" }), widths, h("button", { class: "icon-button", type: "button", title: w("reload"), "aria-label": w("reload"), onclick: () => frame.hidden ? void o.appsChanged() : reload() }, icon(icons.reload)), h("span", { class: "editor-bar-gap" }), panelButton);
    const view = h("div", { class: "editor-view" }, bar, frameBox);
    // ---------------------------------------------------------- the panel ---
    const title = h("h2", { class: "editor-title", id: uid("title") });
    const sub = h("p", { class: "editor-sub muted small" });
    const lockButton = h("button", { class: "button", type: "button" });
    const copyButton = h("button", { class: "button", type: "button" });
    const storage = o.storage;
    const storageButton = storage
        ? h("button", { class: "button", type: "button", onclick: storage, "aria-label": w("storage") }, icon(icons.storage))
        : null;
    const choices = o.choices;
    const choicesButton = choices
        ? h("button", { class: "button", type: "button", onclick: choices, title: w("choicesOf", app().name), "aria-label": w("choices") }, icon(icons.shield))
        : null;
    const headError = h("p", { class: "error-line", role: "alert", hidden: true });
    const share = o.share;
    const shareButton = share
        ? h("button", { class: "button", type: "button", title: w("shareOf", app().name), "aria-label": w("share"), onclick: () => {
                void share().catch((err) => {
                    headError.textContent = errorMessage(err);
                    headError.hidden = false;
                });
            } }, icon(icons.share))
        : null;
    const head = h("header", { class: "editor-head" }, h("div", { class: "editor-names" }, title, sub), h("div", { class: "editor-actions" }, lockButton, copyButton, choicesButton, storageButton, shareButton), headError);
    const tabButtons = new Map();
    const panels = new Map();
    const tablist = h("div", { class: "editor-tabs", role: "tablist", "aria-labelledby": title.id });
    const tabs = TABS.filter((t) => o.agent || (t.key !== "chat" && t.key !== "files"));
    for (const t of tabs) {
        const b = h("button", { class: "editor-tab", type: "button", role: "tab", id: uid("tab-" + t.key), "aria-controls": uid("panel-" + t.key), text: w(t.word) });
        b.addEventListener("click", () => showTab(t.key));
        b.addEventListener("keydown", (e) => {
            const here = tabs.filter((x) => !tabButtons.get(x.key)?.hidden);
            const i = here.findIndex((x) => x.key === t.key);
            let to = -1;
            if (e.key === "ArrowRight")
                to = (i + 1) % here.length;
            else if (e.key === "ArrowLeft")
                to = (i - 1 + here.length) % here.length;
            else if (e.key === "Home")
                to = 0;
            else if (e.key === "End")
                to = here.length - 1;
            const next = here[to];
            if (!next)
                return;
            e.preventDefault();
            showTab(next.key);
            tabButtons.get(next.key)?.focus();
        });
        tabButtons.set(t.key, b);
        tablist.append(b);
        panels.set(t.key, h("div", { class: "editor-panel panel-" + t.key, role: "tabpanel", id: uid("panel-" + t.key), "aria-labelledby": b.id, tabindex: t.key === "chat" ? null : "0" }));
    }
    function showTab(t) {
        tab = t;
        for (const [key, b] of tabButtons) {
            b.setAttribute("aria-selected", String(key === t));
            b.tabIndex = key === t ? 0 : -1;
        }
        for (const [key, p] of panels)
            p.hidden = key !== t;
        if (t === "chat" && !side.hidden)
            conversation?.shown();
        if (t === "files")
            files?.();
        if (t === "history")
            void loadVersions();
        if (t === "changes")
            void loadChanges();
    }
    const blocked = () => app().maker ? w("makerLockedNote", app().name) : locked() ? w("lockedNote", app().name) : "";
    const files = o.agent ? sourceEditor(panels.get("files"), id, installation, blocked, async () => {
        selected = "";
        await renew();
    }) : null;
    // The conversation: the person's agent runtime, working in the app's own folder.
    let conversation = null;
    if (o.agent) {
        const conv = conversationDom(uid("conv"));
        conversation = new Conversation(conv.els, {
            key: editorKey(id, installation),
            body: { make: id, installation },
            isStopped: o.isStopped,
            blocked,
            empty: () => emptyConversation(w("makeEmpty", app().name), w("makeEmptyMore")),
            onDone: (end) => {
                // Whatever the turn did, the app as it is now.
                if (!end.revision) {
                    reload();
                    return;
                }
                conversation?.add("note", w("keptVersion"));
                selected = "";
                void renew();
                if (tab === "history")
                    void loadVersions();
                if (tab === "changes")
                    void loadChanges();
            },
        });
        panels.get("chat")?.append(conv.root);
    }
    // ----------------------------------------------------------- versions ---
    async function loadVersions(onError = panels.get("history")) {
        const request = ++historyRequest;
        try {
            const got = await api(`/shell/apps/${encodeURIComponent(id)}/revisions`, { installation });
            if (request !== historyRequest)
                return false;
            versions = listIn(got, "revisions");
            const history = panels.get("history");
            if (history)
                renderVersions(history);
            return true;
        }
        catch (err) {
            if (request === historyRequest)
                onError?.replaceChildren(h("p", { class: "error-line", role: "alert", text: w("historyError") + errorMessage(err) }));
            return false;
        }
    }
    function renderVersions(panel) {
        panel.replaceChildren();
        if (!versions.length) {
            panel.append(h("p", { class: "empty small", text: w("historyNone") }));
            return;
        }
        const list = h("ol", { class: "versions" });
        versions.forEach((v, i) => {
            const goBack = h("button", { class: "button", type: "button", text: w("goBack"), disabled: i === 0 || locked() });
            goBack.addEventListener("click", () => void back(v, goBack));
            list.append(h("li", { class: "version" + (i === 0 ? " current" : "") }, h("div", { class: "version-text" }, h("strong", { text: said(v.message) }), i === 0 ? h("span", { class: "tag", text: w("now") }) : null), h("div", { class: "version-meta muted small" }, timeEl(v.at), h("span", { text: v.files === 1 ? w("versionFile") : w("versionFiles", String(v.files)) })), h("div", { class: "version-actions" }, h("button", {
                class: "button",
                type: "button",
                text: w("seeChanges"),
                onclick: () => {
                    selected = v.at;
                    showTab("changes");
                    tabButtons.get("changes")?.focus();
                },
            }), goBack)));
        });
        panel.append(list);
    }
    async function back(v, button) {
        button.disabled = true;
        try {
            await api(`/shell/apps/${encodeURIComponent(id)}/restore`, { method: "POST", installation, body: { hash: v.hash }, told });
            selected = "";
            await renew();
            await loadVersions();
        }
        catch (err) {
            button.disabled = false;
            panels.get("history")?.prepend(h("p", { class: "error-line", role: "alert", text: w("goBackError") + errorMessage(err) }));
        }
    }
    // ------------------------------------------------------------ changes ---
    async function loadChanges() {
        const panel = panels.get("changes");
        if (!panel)
            return;
        const request = ++changesRequest;
        if ((!selected || !versions.length) && !(await loadVersions(panel)))
            return;
        if (request !== changesRequest)
            return;
        const v = versions.find((x) => x.at === selected) ?? versions[0];
        if (!v) {
            panel.replaceChildren(h("p", { class: "empty small", text: w("changesNone") }));
            return;
        }
        try {
            const files = listIn(await api(`/shell/apps/${encodeURIComponent(id)}/revisions/${v.hash}?at=${encodeURIComponent(v.at)}`, { installation }), "files");
            if (request !== changesRequest)
                return;
            const diffs = files.map(compared);
            const added = diffs.reduce((n, d) => n + (d?.added ?? 0), 0), removed = diffs.reduce((n, d) => n + (d?.removed ?? 0), 0);
            panel.replaceChildren(h("div", { class: "changes-head" }, h("h3", { text: w("changesIn", said(v.message)) }), h("div", { class: "muted small" }, timeEl(v.at), counts(added, removed))), files.length ? h("div", { class: "files" }, files.map((f, i) => fileEl(f, diffs[i]))) : h("p", { class: "empty small", text: w("changesNone") }));
        }
        catch (err) {
            if (request !== changesRequest)
                return;
            panel.replaceChildren(h("p", { class: "error-line", role: "alert", text: w("historyError") + errorMessage(err) }));
        }
    }
    // -------------------------------------------------------- lock, copy ---
    function renderHead() {
        const a = app();
        title.textContent = w("making", a.name);
        sub.textContent = a.copyOf ? w("aCopy", o.nameOf(a.copyOf)) : "";
        sub.hidden = !a.copyOf;
        const lockLabel = w(a.maker ? "makerLocked" : a.locked ? "locked" : "lock");
        lockButton.replaceChildren(icon(icons.lock));
        lockButton.setAttribute("aria-label", lockLabel);
        lockButton.setAttribute("aria-pressed", String(Boolean(a.locked)));
        lockButton.disabled = Boolean(a.maker);
        lockButton.title = a.maker ? w("makerLockedNote", a.name) : lockLabel;
        copyButton.replaceChildren(icon(icons.copy));
        copyButton.setAttribute("aria-label", w("makeCopy"));
        copyButton.title = w("makeCopyOf", a.name);
        copyButton.disabled = Boolean(a.locked);
        if (storageButton)
            storageButton.title = w("storageOf", a.name);
        frame.title = w("previewOf", a.name);
        bar.setAttribute("aria-label", w("previewOf", a.name));
    }
    function failed(prefix, err) {
        headError.textContent = prefix + errorMessage(err);
        headError.hidden = false;
    }
    lockButton.addEventListener("click", () => {
        headError.hidden = true;
        lockButton.disabled = true;
        api(`/shell/apps/${encodeURIComponent(id)}/lock`, { method: "PUT", installation, body: { locked: !locked() }, told })
            .then(() => o.appsChanged())
            .catch((err) => failed(w("lockError"), err))
            .finally(() => {
            lockButton.disabled = Boolean(app().maker);
        });
    });
    copyButton.addEventListener("click", () => {
        headError.hidden = true;
        copyButton.disabled = true;
        api(`/shell/apps/${encodeURIComponent(id)}/copy`, { method: "POST", installation, body: { name: w("copyName", app().name) }, told })
            .then(async (got) => {
            await o.appsChanged();
            const newId = isRecord(got) ? text(got.id) : "";
            if (newId)
                o.openCopy(newId);
        })
            .catch((err) => failed(w("copyError"), err))
            .finally(() => {
            copyButton.disabled = locked();
        });
    });
    // An agent runtime may be turned on or off in the settings while this is kept.
    let started = false;
    function syncAgent() {
        const on = o.agent && o.ask();
        const chat = tabButtons.get("chat");
        if (chat && chat.hidden === on) {
            chat.hidden = !on;
            frameBox.querySelector(".preview-empty")?.replaceWith(starterPreview(app().name, undefined, on));
        }
        if (!on && tab === "chat")
            showTab("files");
        if (!on || started)
            return;
        started = true;
        conversation?.start();
    }
    side.append(head, tablist, ...panels.values());
    const el = h("section", { class: "app-editor", "aria-labelledby": title.id }, view, side);
    tellSize(el, "w350", "w430", "w640", "w720", "w860", "h560");
    renderHead();
    showTab(tab);
    syncPreview();
    reload();
    syncAgent();
    let shownLocked = locked();
    return {
        el,
        dispose() {
            conversation?.dispose();
            el.remove();
        },
        shown() {
            renderHead();
            syncPreview();
            syncAgent();
            if (started && o.ask())
                conversation?.shown();
            if (shownLocked !== locked()) {
                shownLocked = locked();
                conversation?.refresh();
                if (tab === "files")
                    files?.();
                if (tab === "history")
                    renderVersions(panels.get("history") ?? h("div"));
            }
            refreshTimes(side);
        },
        changed() {
            selected = "";
            reload();
            if (tab === "changes")
                void loadChanges();
            else if (tab === "files")
                files?.();
            else
                void loadVersions();
        },
        draft: (text) => conversation?.draft(text),
    };
}
