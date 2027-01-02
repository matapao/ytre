// A screen gives each phone a namespace of its own, sealed, and what a phone does there waits for the person at the screen
// (pair.ts). Only the active app supplies its controller. The home never handles the controller's input.
import { isRecord } from "./api.js";
import { byId as $, h, icon, putFrames } from "./dom.js";
import { icons } from "./icons.js";
import * as menu from "./menu.js";
import { appIn, paneName } from "./layout.js";
import { qrImage } from "./qr.js";
import { MAX_PANES } from "./split.js";
import { invitation, meet, pairing } from "./pair.js";
import { w } from "./words.js";
const dot = () => h("span", { class: "steer-dot", "aria-hidden": "true" });
function announce(el, text) {
    if (el.textContent !== text)
        el.replaceChildren(dot(), text);
}
// Check the exact installed public origin and directory on BOTH devices. Only a fragment
// carries the invitation. No cross-app URLs, credentials, queries, or encoded path tricks.
function controllerURL(app, value) {
    if (value === "")
        return "";
    if (typeof value !== "string" || value.length > 1024 || !value.startsWith(app.url))
        return;
    try {
        const url = new URL(value);
        if (url.protocol !== "https:" || url.origin === location.origin || url.href !== value ||
            app.url !== url.origin + "/apps/" + app.id + "/" || !url.hash)
            return;
        if (/^(?:[\w-]+\/)*(?:[\w-]+(?:\.html)?)?#[!-~]+$/.test(value.slice(app.url.length)))
            return value;
    }
    catch { /* An invalid app message changes nothing. */ }
    return undefined;
}
export function announcement(app, frame, event) {
    if (!event.source || event.source !== frame.contentWindow || frame.src !== app.url ||
        event.origin !== new URL(app.url).origin || !isRecord(event.data) || event.data.type !== "webapps.controller")
        return;
    return controllerURL(app, event.data.url);
}
export function command(data, app) {
    if (!isRecord(data) || typeof data.id !== "string")
        return;
    return data.id === "" || app(data.id) ? data.id : undefined;
}
/** Whether the window has room for this home's code: beside the cards (story.ts) or, on an upright tablet, under them. */
export const roomForCode = () => matchMedia("(min-width: 900px) and (min-height: 530px), (min-width: 740px) and (min-height: 1000px)");
/** With corner the code is in view on the home where there is room for it, and else only by its button. */
export function screen(app, panes, open, corner) {
    const pop = $("steer-pop");
    const large = $("steer-qr", HTMLImageElement);
    const state = $("steer-state");
    const stop = $("steer-stop", HTMLButtonElement);
    const small = h("img", { alt: "", width: 144, height: 144 });
    const caption = h("span", { text: w("wayPhone") });
    const preview = h("button", { type: "button", id: "steer-preview", popovertarget: pop.id, hidden: true }, small, caption);
    $("home").append(preview);
    const room = roomForCode(), inCorner = () => corner && room.matches;
    const controllers = new WeakMap();
    let paused = false;
    let nextAction = 0;
    /** The app in a pane, and the frame it shows its own page in. */
    function shown(key) {
        const a = app(appIn(key));
        const frame = a && [...$("stage").querySelectorAll("iframe.app-frame")].find(f => f.dataset.pane === key && f.src === a.url);
        return frame && { a, frame };
    }
    function picture(url) {
        const src = url && qrImage(url);
        for (const image of [large, small]) {
            if (src)
                image.src = src;
            else
                image.removeAttribute("src");
            image.hidden = !src;
        }
        preview.hidden = !src || !inCorner();
        if (large.parentElement)
            large.parentElement.hidden = !src;
    }
    function confirm(digits, decide) {
        menu.show(pop, false);
        const dialog = h("dialog", { class: "pair-card", "aria-labelledby": "pair-title", "aria-describedby": "pair-digits pair-access", oncancel: () => decide(false) }, h("h2", { id: "pair-title", text: w("pairTitle") }), ...number(digits), h("p", { id: "pair-access", text: w("pairAccess") }), h("div", {}, h("button", { class: "button", id: "pair-deny", text: w("deny"), autofocus: true, onclick: () => decide(false) }), h("button", { class: "button primary", id: "pair-allow", text: w("allow"), onclick: () => decide(true) })));
        document.body.append(dialog);
        dialog.showModal();
        return () => {
            dialog.close();
            dialog.remove();
        };
    }
    function update() {
        const pads = panes().flatMap(id => {
            const pane = shown(id);
            return pane ? [{ id, url: controllers.get(pane.frame) ?? "" }] : [];
        });
        return pads.length > 1 ? { pads } : pads[0] ?? { id: "", url: "" };
    }
    const sessions = pairing({
        picture, confirm, update,
        status(phones, failed) {
            const label = w(phones === 1 ? "steerOne" : phones ? "steerMany" : failed ? "steerUnavailable" : "steerNone")
                .replace("{n}", String(phones));
            announce(state, label);
            caption.textContent = phones ? label : w("wayPhone");
            document.body.classList.toggle("steer-live", !!phones);
            stop.hidden = !phones && !large.hasAttribute("src");
        },
        receive(data) {
            if (performance.now() < nextAction)
                return;
            const id = command(data, app);
            if (id === undefined || (id && panes().length))
                return;
            nextAction = performance.now() + 200;
            if (id || panes().length)
                open(id);
        },
    });
    window.addEventListener("message", (event) => {
        // The home and opaque sandboxed frames cannot be an app's public origin.
        if (event.origin === location.origin || event.origin === "null")
            return;
        for (const id of panes()) {
            const pane = shown(id);
            const url = pane && announcement(pane.a, pane.frame, event);
            if (url === undefined)
                continue;
            controllers.set(pane.frame, url);
            sessions.publish();
            return;
        }
    });
    function changed() {
        const home = !panes().length && !document.hidden;
        if (!home)
            menu.show(pop, false);
        sessions.show(home && !paused && (inCorner() || menu.isOpen(pop)));
        preview.hidden = !inCorner() || !large.hasAttribute("src");
        sessions.publish();
    }
    stop.onclick = () => {
        paused = true;
        sessions.stop();
        menu.show(pop, false);
    };
    pop.addEventListener("beforetoggle", e => {
        if (!menu.opening(e))
            return;
        paused = false;
        sessions.show(true);
        if (preview.hidden)
            return;
        // The code in the corner grows where it is.
        const { right, bottom } = preview.getBoundingClientRect();
        pop.style.inset = `auto ${innerWidth - right}px ${innerHeight - bottom}px auto`;
    });
    pop.addEventListener("toggle", () => {
        if (!inCorner() && !document.querySelector(".pair-card"))
            changed();
    });
    window.addEventListener("pagehide", () => sessions.stop());
    window.addEventListener("pageshow", e => { if (e.persisted)
        changed(); });
    document.addEventListener("visibilitychange", changed);
    room.addEventListener("change", changed);
    picture();
    return changed;
}
export function controls(data, app) {
    if (!isRecord(data))
        return;
    const list = Array.isArray(data.pads) ? data.pads : [data];
    if (!list.length || list.length > MAX_PANES)
        return;
    const pads = [];
    for (const value of list) {
        if (!isRecord(value) || typeof value.id !== "string")
            return;
        if (list.length === 1 && value.id === "" && value.url === "")
            return [];
        const a = app(appIn(value.id));
        const url = a && controllerURL(a, value.url);
        if (url === undefined || pads.some(p => p.id === value.id))
            return;
        pads.push({ id: value.id, url });
    }
    return pads;
}
function number(digits) {
    // Read all six digits individually, including leading zeroes.
    return [h("strong", { class: "pair-number", dir: "ltr", "aria-hidden": "true", text: digits }),
        h("span", { class: "visually-hidden", id: "pair-digits", text: digits.split("").join(" ") })];
}
export function phone(app) {
    const join = invitation();
    let screen;
    const grid = $("app-grid");
    const status = $("bar-tagline");
    status.setAttribute("role", "status");
    const match = h("div", { class: "pair-card", role: "status", hidden: true });
    grid.before(match);
    let panel;
    const choose = h("div", { id: "steer-choose" });
    const home = h("button", { type: "button", id: "steer-home", class: "dock-item", onclick: () => send("") }, icon(icons.grid), w("steerHome"));
    $("dock").replaceChildren(home, choose);
    $("dock").hidden = true;
    $("to-split").hidden = true;
    // A phone that scans again has a new tab, and the one before may still be there. It is one phone: the last tab it was
    // let in with steers.
    const tabs = new BroadcastChannel("webapps.steer");
    let steers = false;
    let live = false;
    let active = "";
    let current = "";
    let available = [];
    const nameOf = (key) => paneName(key, app(appIn(key))?.name ?? appIn(key));
    function show(pads, id) {
        const focused = document.activeElement;
        const pad = pads.find(p => p.id === id) ?? pads[0];
        active = pad?.id ?? "";
        $("dock").hidden = !pad;
        if (available.length !== pads.length || pads.some((p, i) => p.id !== available[i]?.id)) {
            choose.replaceChildren();
            if (pads.length > 1)
                for (const p of pads) {
                    choose.append(h("button", { type: "button", class: "dock-item", text: nameOf(p.id),
                        onclick: () => show(available, p.id) }));
                }
        }
        available = pads;
        for (const [i, button] of choose.querySelectorAll("button").entries())
            button.setAttribute("aria-pressed", String(pads[i] === pad));
        if (live)
            announce(status, pad && !pad.url ? nameOf(pad.id) : w("steering"));
        grid.hidden = !!pad || !live;
        if (pad && (grid.contains(focused) || (focused && !focused.isConnected)))
            home.focus();
        if (live && !pad && (focused === home || focused === panel || !focused?.isConnected))
            grid.querySelector("a")?.focus();
        if ((pad?.url ?? "") === current)
            return;
        current = pad?.url ?? "";
        panel?.remove();
        panel = undefined;
        if (!current)
            return;
        panel = h("iframe", {
            id: "steer-controller", src: current, title: nameOf(active), referrerpolicy: "no-referrer",
            sandbox: "allow-same-origin allow-scripts", allow: "accelerometer; gyroscope; autoplay; screen-wake-lock",
        });
        putFrames(panel, (frame) => $("home").append(frame));
    }
    function wait(ended) {
        live = false;
        match.hidden = true;
        grid.inert = true;
        document.body.classList.remove("steer-live");
        show([], "");
        announce(status, w(ended ? "steerLost" : "steerReaching"));
    }
    function send(id) {
        if (live && !screen?.tell({ id }))
            wait(false);
    }
    grid.addEventListener("click", event => {
        event.preventDefault();
        const id = event.target instanceof Element && event.target.closest("[data-app]")?.dataset.app;
        if (id && app(id))
            send(id);
    });
    /** Shows what the screen says: the number to compare, and once its person has allowed this phone, what is on it. */
    function refresh(value) {
        if (!live && isRecord(value) && typeof value.compare === "string" && /^[0-9]{6}$/.test(value.compare)) {
            match.replaceChildren(h("h2", { text: w("pairTitle") }), ...number(value.compare), h("p", { text: w("pairWait") }));
            match.hidden = false;
            announce(status, w("pairPending"));
            return;
        }
        match.hidden = true;
        const pads = controls(value, app);
        if (!pads)
            return wait(false);
        if (!steers)
            tabs.postMessage("");
        steers = true;
        live = true;
        grid.inert = false;
        document.body.classList.add("steer-live");
        show(pads, active);
    }
    wait(!join);
    if (!join)
        return;
    screen = meet(join, { said: refresh, away: () => wait(false), over: () => wait(true) });
    const end = () => {
        screen.end();
        wait(true);
    };
    tabs.onmessage = end;
    window.addEventListener("pagehide", end);
}
