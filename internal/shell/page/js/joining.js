// An app's page that shows a code can have this page ask the person, over the app, whether devices that scan it get in
// (names.ts). The answer is given here alone: no app can give it, and it is for that app. Settings has the same switch
// (remote.ts), and the computer decides what a device that scanned reaches (internal/shell/welcome.go).
import { api, isRecord } from "./api.js";
import { appLabel, h, notePlaces, settled } from "./dom.js";
import { w } from "./words.js";
const JOINING = "webapps.joining";
/** Whether the person just pressed something, here or in an app in view. The oldest browsers don't say: then they did. */
const pressed = () => navigator.userActivation?.isActive !== false;
/** Listens to the apps in view. app gives one by its id, and only what is installed here. */
export function setupJoining(stage, app) {
    /** The installations the person said "Not now" for, until this page is loaded again. */
    const declined = new Set();
    let open;
    function ask(of, frame, origin) {
        const error = h("p", { class: "error-line", role: "alert", hidden: true });
        const close = () => {
            dialog.close();
            dialog.remove();
            open = undefined;
            frame.focus();
        };
        const later = () => {
            declined.add(of.id + "/" + of.installation);
            close();
        };
        const yes = h("button", { type: "button", class: "button primary", text: w("joinYes"), onclick: () => {
                if (settled(dialog))
                    void allow();
            } });
        async function allow() {
            yes.disabled = true;
            try {
                await api("/shell/remote/welcome/" + encodeURIComponent(of.id), { method: "PUT", body: { on: true, installation: of.installation } });
                close();
                if (frame.isConnected)
                    frame.contentWindow?.postMessage({ type: JOINING }, origin);
            }
            catch (err) {
                error.textContent = err instanceof Error ? err.message : String(err);
                error.hidden = false;
                yes.disabled = false;
            }
        }
        const dialog = h("dialog", { class: "pair-card joining", "aria-labelledby": "joining-title", "aria-describedby": "joining-what",
            oncancel: (e) => {
                e.preventDefault();
                later();
            } }, h("h2", { id: "joining-title", text: w("joinTitle", appLabel(of)) }), h("p", { id: "joining-what", text: w("joinWhat") }), h("p", { class: "muted small", text: w("joinSettings", w("remoteTitle")) }), error, h("div", {}, h("button", { type: "button", class: "button", text: w("joinLater"), onclick: () => { if (settled(dialog))
                later(); } }), yes));
        open = dialog;
        document.body.append(dialog);
        dialog.showModal();
        notePlaces([dialog]);
    }
    addEventListener("message", (event) => {
        if (!isRecord(event.data) || event.data.type !== JOINING || !event.source || open || document.querySelector("dialog[open]"))
            return;
        for (const frame of stage.querySelectorAll("iframe.app-frame")) {
            if (frame.contentWindow !== event.source || frame.closest("[hidden]"))
                continue;
            const of = app(frame.dataset.app ?? "");
            if (!of || event.origin === location.origin || event.origin === "null" || new URL(of.url, location.href).origin !== event.origin)
                return;
            // By itself an app is asked about once. Again takes a press in it, so that none can keep asking.
            const again = event.data.again === true && pressed();
            if (again || !declined.has(of.id + "/" + of.installation))
                ask(of, frame, event.origin);
            return;
        }
    });
}
