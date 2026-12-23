// The network of a computer that runs ytre and nothing else (setup.go), for the person: on its own screen the first
// time, and in the settings. Any other computer's network is its system's to set.
import { api, errorStatus, soon } from "./api.js";
import { byId as $, h } from "./dom.js";
import { qrImage } from "./qr.js";
import { heading, networkForm, problem, refused, zone } from "./setup.js";
import { product, w } from "./words.js";
const path = "/shell/setup";
const read = async () => (await api(path + "?zone=" + encodeURIComponent(zone()), { signal: soon() }));
const send = (choice) => api(path, { method: "PUT", body: choice });
/** The computer's network, or null where the system has it. */
export async function hostSetup() {
    try {
        return await read();
    }
    catch (err) {
        if (errorStatus(err) === 404)
            return null;
        throw err;
    }
}
const hotspotCode = (s) => s.joinCode
    ? h("figure", { class: "remote-qr" }, h("img", { src: qrImage(s.joinCode, "#fff"), alt: w("setupScan"), width: 200, height: 200 })) : null;
/** Fills the screen until the computer is set up, from a phone or here. */
export function firstSetup(s) {
    const main = h("main", { class: "setup setup-screen" });
    document.body.append(main);
    // The form is left alone while nothing has changed, so it can be filled in.
    let shown = "";
    const show = (now) => {
        const what = [now.joining, now.problem, now.tried, now.joinCode, now.near.length > 0].join("\n");
        if (what === shown)
            return;
        shown = what;
        const error = h("p", { class: "error-line", role: "alert", hidden: !now.problem, text: problem(now) });
        main.replaceChildren(h("h1", { text: heading() }));
        if (now.joining) {
            main.append(h("p", { role: "status", text: w("setupJoining", now.joining) }));
            return;
        }
        main.append(h("section", { class: "setup-scan" }, hotspotCode(now), h("div", {}, h("h2", { text: w("setupScan") }), h("p", { text: w("setupScanAbout", now.hotspot) }), now.password ? h("p", {}, w("setupPassword") + ": ", h("strong", { class: "setup-secret", text: now.password })) : null)), error, h("h2", { text: w("setupHere") }), networkForm(now, true, (choice) => {
            error.hidden = true;
            void send(choice).then(look, (err) => {
                error.textContent = refused(errorStatus(err), choice.wifi || now.hotspot);
                error.hidden = false;
            });
        }));
    };
    const look = async () => {
        try {
            const now = await read();
            if (now.step !== "setup")
                return location.reload();
            show(now);
        }
        catch {
            // The next one tries again.
        }
    };
    show(s);
    setInterval(() => void look(), 3000);
}
/** Its lines in the settings. What it returns reads them again. */
export function setupNetwork(s) {
    const block = $("network");
    let again = 0;
    const show = (now) => {
        const on = now.alone ? w("networkAlone", now.hotspot) : now.wifi ? w("networkOn", now.wifi) : now.cable ? w("networkCable") : w("networkNone", now.hotspot);
        const say = problem(now);
        block.replaceChildren(h("div", { class: "name-row" }, h("span", {}, h("strong", { text: now.joining ? w("setupJoining", now.joining) : on }), h("span", { class: "muted", text: "http://" + now.address }), say ? h("span", { class: "error-line", role: "alert", text: say }) : null), now.password ? h("details", {}, h("summary", { text: w("networkPassword") }), h("strong", { class: "setup-secret", text: now.password }), h("p", { class: "muted", text: w("setupClaimPassword", now.hotspot) })) : null, h("span", {}, h("button", { class: "button", type: "button", text: w("networkChange"), onclick: () => change(now) }))));
    };
    // While it changes networks it may be out of reach, and is asked again until it is done.
    const look = async () => {
        clearTimeout(again);
        let joining = true;
        try {
            const now = await read();
            joining = !!now.joining;
            show(now);
        }
        catch {
            // The next one tries again.
        }
        if (joining)
            again = window.setTimeout(() => void look(), 3000);
    };
    const change = (now) => {
        const error = h("p", { class: "error-line", role: "alert", hidden: true });
        const dialog = h("dialog", { class: "make-dialog setup-dialog", "aria-label": w("networkChange") }, h("h2", { text: w("networkChange") }), h("p", { class: "muted", text: w("networkLeave", product) }), networkForm(now, false, (choice) => {
            void send(choice).then(() => {
                dialog.close();
                return look();
            }, (err) => {
                error.textContent = refused(errorStatus(err), choice.wifi || now.hotspot);
                error.hidden = false;
            });
        }), error, h("p", { class: "dialog-actions" }, h("button", { class: "button", type: "button", text: w("cancel"), onclick: () => dialog.close() })));
        dialog.addEventListener("close", () => dialog.remove());
        document.body.append(dialog);
        dialog.showModal();
    };
    show(s);
    return look;
}
