// The parts of ytre the person can do without, in the settings: Creator, and the drivers that may work here:
// Claude Code and Codex, each run from the program at its path, and those in the cloud, which the same programs start. ytre installs none. Turned on without a path,
// a driver gets the program the shell finds in the usual places, and the person can give another.
// Work goes to the first one that is on and has its program; the person puts one first.
import { api, errorMessage, errorStatus, isRecord, listIn } from "./api.js";
import { byId as $, h } from "./dom.js";
import { w } from "./words.js";
/** The parts as the shell told them, or none. */
export function partsIn(got) {
    const p = isRecord(got) && isRecord(got.parts) ? got.parts : {};
    return { creator: p.creator === true, agents: Array.isArray(p.agents) && p.agents.length > 0 };
}
/** Their switches, and each driver's program. What it returns reads them again, as the settings show. fixed: no program can be
 * added to this computer, so only a driver whose program is there shows. */
export function setupParts(now, changed, fixed) {
    const error = $("parts-error");
    const rows = $("parts");
    let request = 0;
    /** missing: the program to name when the shell found none for what is turned on. */
    const change = async (body, missing = "") => {
        error.hidden = true;
        for (const input of rows.querySelectorAll("input, button"))
            input.disabled = true;
        try {
            changed(partsIn({ parts: await api("/shell/parts", { method: "PUT", body }) }));
        }
        catch (err) {
            error.textContent = missing && errorStatus(err) === 404 ? w("partNotFound", missing) : errorMessage(err);
            error.hidden = false;
        }
        await show();
        if (!error.hidden)
            error.scrollIntoView({ block: "nearest" });
    };
    const row = (id, on, usable, name, about, body, program = "") => {
        const input = h("input", { type: "checkbox", role: "switch", id, checked: on, disabled: !usable, "aria-describedby": id + "-about" });
        input.onchange = () => void change(body(input.checked), input.checked ? program : "");
        return h("label", { class: "switch-row" + (usable ? "" : " disabled") }, input, h("span", {}, h("strong", { text: name }), h("span", { class: "muted", id: id + "-about" }, about)));
    };
    const driver = (a, first) => {
        const about = a.cloud
            ? w(a.program ? "partCloud" : "partCloudNoPath", a.cloud) + (a.chat ? "" : " " + w("partCloudChat"))
            : w(a.found ? "partAgent" : a.program ? "partMissing" : "partNoPath", a.name);
        const sw = row("part-" + a.runtime, a.on, a.on || a.found || !fixed && (!a.saved || !!a.task), a.name, [about], (on) => ({ agents: { [a.runtime]: on } }), a.cloud ?? a.name);
        const goFirst = () => h("button", { type: "button", class: "button", text: w("partFirst"), onclick: () => void change({ first: a.runtime }) });
        if (a.saved && !fixed) {
            const id = "part-" + a.runtime + "-task";
            const link = h("input", { type: "url", id, value: a.task ?? "", dir: "ltr", spellcheck: false, autocomplete: "off", "aria-describedby": id + "-about" });
            link.onchange = () => void change({ tasks: { [a.runtime]: link.value.trim() } });
            const field = h("div", { class: "name-field" }, h("label", { for: id, text: w("partTask") }), link, h("p", { class: "muted", id: id + "-about", text: w("partTaskAbout") }));
            if (a.on && !first)
                field.append(goFirst());
            return h("div", { class: "part-driver" }, sw, field);
        }
        if (a.cloud)
            return a.on && !first && !fixed ? h("div", { class: "part-driver" }, sw, h("div", { class: "name-field" }, goFirst())) : sw;
        if (fixed)
            return sw;
        const id = "part-" + a.runtime + "-program";
        const path = h("input", { type: "text", id, value: a.program, dir: "ltr", spellcheck: false, autocomplete: "off",
            "aria-describedby": "part-" + a.runtime + "-about" });
        path.onchange = () => void change({ paths: { [a.runtime]: path.value.trim() } });
        const field = h("div", { class: "name-field" }, h("label", { for: id, text: w("partProgram") }), path);
        if (a.on && !first)
            field.append(goFirst());
        return h("div", { class: "part-driver" }, sw, field);
    };
    async function show() {
        const mine = ++request;
        let agents = [];
        try {
            agents = listIn(await api("/shell/runtimes"), "runtimes");
        }
        catch (err) {
            if (mine !== request)
                return;
            error.textContent = w("agentsError") + errorMessage(err);
            error.hidden = false;
        }
        if (mine !== request)
            return;
        const focused = rows.contains(document.activeElement) ? document.activeElement?.id : "";
        rows.replaceChildren(row("part-creator", now().creator, true, w("creator"), [w("partCreator")], (creator) => ({ creator })), ...agents.filter((a) => a.found || !fixed).map((a) => driver(a, a === agents.find((b) => b.on))));
        if (focused)
            document.getElementById(focused)?.focus({ preventScroll: true });
    }
    return () => {
        error.hidden = true;
        return show();
    };
}
