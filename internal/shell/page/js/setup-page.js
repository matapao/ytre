// The setup page (setup.html), at the computer's plain address: the network is chosen here, and then the first device
// that shows it has the password gets its link. Nothing is sent as it is typed (seal.ts).
import { fromBase64, isRecord, soon, text } from "./api.js";
import { byId as $, download, h } from "./dom.js";
import { seal } from "./seal.js";
import { afterwards, heading, networkForm, now, problem, refused, zone } from "./setup.js";
import { lang, product, w } from "./words.js";
const body = $("setup");
let shown = "";
let linked = false;
let key = ""; // the computer's, which it makes anew as it starts
async function state() {
    const res = await fetch("/setup/state?zone=" + encodeURIComponent(zone()), { cache: "no-store", signal: soon() ?? null });
    if (!res.ok)
        throw new Error(String(res.status));
    const s = (await res.json());
    key = s.key;
    return s;
}
async function send(path, message, secret = "") {
    const { sealed, open } = seal(key, message, secret);
    const res = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(sealed) });
    const got = res.status === 202 || res.status === 204 ? null : await res.json();
    return { status: res.status, answer: res.status === 200 && isRecord(got) ? open(text(got.box)) : got };
}
const error = (say = "") => h("p", { class: "error-line", role: "alert", hidden: !say, text: say });
function put(...parts) {
    body.replaceChildren(h("h1", { text: heading() }), ...parts.filter((p) => p !== null));
}
/** Waits for the computer, which may be gone for a while: its hotspot closes as it joins the network. */
function again() {
    setTimeout(() => void look(), 3000);
}
async function look() {
    let s;
    try {
        s = await state();
    }
    catch {
        if (!shown)
            put(h("p", { text: w("setupNoAnswer") }));
        return again();
    }
    if (linked)
        return; // the certificate and the link are shown once
    // What is being filled in stays while nothing has changed.
    const at = s.joining ? "joining" : s.step + (s.problem ?? "");
    if (at !== shown) {
        shown = at;
        if (s.joining) {
            if (!document.querySelector(".setup-steps"))
                put(h("p", { text: w("setupJoining", s.joining) }));
        }
        else if (s.step === "setup" || s.step === "wifi")
            showForm(s);
        else if (s.step === "claim")
            showClaim(s);
        else
            showDone(s);
    }
    again();
}
function showForm(s) {
    const first = s.step === "setup";
    const say = problem(s);
    put(h("p", { text: say ? "" : first ? w("setupAbout", product) : w("setupLost", s.wifi) }), error(say), networkForm(s, first, (choice) => confirm(s, choice)));
}
/** What comes next is read before the hotspot closes, which takes this page with it. */
function confirm(s, choice) {
    const failed = error();
    const join = h("button", { class: "button primary", type: "button", text: w("setupJoin") });
    const back = h("button", { class: "button", type: "button", text: w("setupBack"), onclick: () => showForm(s) });
    const buttons = h("p", { class: "dialog-actions" }, back, join);
    join.addEventListener("click", () => {
        join.disabled = back.disabled = true;
        const name = choice.wifi || s.hotspot;
        void send("/setup", choice).then(({ status }) => status, () => 0).then((status) => {
            if (status === 202) {
                buttons.replaceWith(h("p", { role: "status", text: w("setupJoining", name) }));
                shown = "joining";
                return;
            }
            failed.textContent = refused(status, name);
            failed.hidden = false;
            join.disabled = back.disabled = false;
        });
    });
    put(h("p", { text: w("setupNextSteps") }), afterwards(s, choice, choice.password), failed, buttons);
}
function showClaim(s) {
    const failed = error();
    const password = h("input", { id: "claim-password", required: true, autocomplete: "off", autocapitalize: "none", spellcheck: "false" });
    const button = h("button", { class: "button primary", text: w("setupOpen") });
    const form = h("form", { class: "setup-form" }, h("p", { class: "setup-field" }, h("label", { for: password.id, text: w("setupPassword") }), password, h("span", { class: "muted", text: w("setupClaimPassword", s.hotspot) })), failed, h("p", { class: "dialog-actions" }, button));
    form.addEventListener("submit", (e) => {
        e.preventDefault();
        button.disabled = true;
        failed.hidden = true;
        void send("/setup/claim", { now: now() }, password.value.trim()).catch(() => ({ status: 0, answer: null })).then(({ status, answer }) => {
            const got = status === 200 && isRecord(answer) ? answer : {};
            const link = text(got.link);
            if (link.startsWith("https://"))
                return showLink(link, text(got.root));
            failed.textContent = w(status === 0 ? "setupNoAnswer" : status === 403 ? "setupClaimWrong" : status === 429 ? "setupClaimWait" : "setupClaimFailed");
            failed.hidden = false;
            button.disabled = false;
        });
    });
    put(h("p", { text: w("setupClaim") }), form);
}
/** The link works once. Without the hub the device needs this computer's certificate first. */
function showLink(link, root) {
    linked = true;
    if (!root) {
        location.assign(link);
        return;
    }
    const save = h("button", { class: "button", type: "button", text: w("directDownload"), onclick: () => {
            download(new Blob([fromBase64(root)], { type: "application/x-x509-ca-cert" }), product + ".crt");
        } });
    put(h("ol", { class: "setup-steps" }, h("li", {}, w("setupCertificate"), h("p", {}, save)), h("li", {}, w("setupThenOpen"), h("p", {}, h("a", { class: "button primary", href: link, text: w("setupOpen") })))));
}
function showDone(s) {
    put(h("p", { text: w("setupDone", s.address) }), h("p", { class: "muted", text: w("setupStartOver") }));
}
document.documentElement.lang = lang;
document.title = heading();
void look();
