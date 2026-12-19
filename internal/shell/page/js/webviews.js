// A View is content, never an app identity. Only the shell owns its controls.
// Even a generated View supplies no markup, script, tool or storage key: view.ts draws it.
import { reviewable } from "./actions.js";
import { api, errorStatus, isRecord, listIn } from "./api.js";
import { h, icon } from "./dom.js";
import { icons } from "./icons.js";
import { drawView, viewStyle } from "./view.js";
import { lang, product, w } from "./words.js";
export const endpoint = "/shell/webviews";
const invalid = () => new Error(w("viewInvalid"));
// An address names a source without a sign-in, a query or a value in its fragment, which is where keys travel.
const guarded = /https?:\/\/(?:[^\s/@?#]+@|[^\s"'<>?#]*(?:\?[^\s"'<>#]|#[^\s"'<>]*=))/;
function field(s, max) {
    if (typeof s !== "string" || !s.trim() || s.length > 2 * max || [...s].length > max ||
        /[\p{Cc}\p{Bidi_Control}\u200b\u2028\u2029]/u.test(s) || !reviewable(s) || guarded.test(s))
        throw invalid();
    return s.trim();
}
/** A field a system may leave out, or leave empty. */
const absent = (v) => v === undefined || v === null || v === "";
/** The record, with no other fields than these. */
function fields(raw, ...names) {
    if (!isRecord(raw) || Object.keys(raw).some(key => !names.includes(key)))
        throw invalid();
    return raw;
}
function list(raw, min, max, each) {
    if (!Array.isArray(raw) || raw.length < min || raw.length > max)
        throw invalid();
    return raw.map(each);
}
// The same limits as webviews.go.
function chart(raw) {
    const { type, unit, labels, series } = fields(raw, "type", "unit", "labels", "series");
    if (type !== "line" && type !== "bar")
        throw invalid();
    const along = list(labels, 1, type === "line" ? 400 : 60, v => field(v, 60));
    return {
        type, ...(!absent(unit) && { unit: field(unit, 60) }), labels: along,
        series: list(series, 1, 6, one => {
            const { name, values } = fields(one, "name", "values");
            const numbers = list(values, along.length, along.length, v => {
                if (v !== null && (typeof v !== "number" || !Number.isFinite(v) || Math.abs(v) > 1e15))
                    throw invalid();
                return v;
            });
            if (numbers.every(v => v === null))
                throw invalid();
            return { name: field(name, 60), values: numbers };
        }),
    };
}
function table(raw) {
    const got = fields(raw, "columns", "rows");
    const columns = list(got.columns, 1, 12, v => field(v, 60));
    return { columns, rows: list(got.rows, 1, 200, row => list(row, columns.length, columns.length, v => v === "" ? "" : field(v, 200))) };
}
function item(raw) {
    const got = fields(raw, "name", "detail", "figures", "chart", "table");
    const shown = ["figures", "chart", "table"].filter(key => !absent(got[key]));
    if (shown.length > 1 || (!shown.length && absent(got.detail)))
        throw invalid();
    return {
        name: field(got.name, 100), ...(!absent(got.detail) && { detail: field(got.detail, 600) }),
        ...(shown[0] === "figures" && { figures: list(got.figures, 1, 12, v => {
                const { name, value } = fields(v, "name", "value");
                return { name: field(name, 60), value: field(value, 40) };
            }) }),
        ...(shown[0] === "chart" && { chart: chart(got.chart) }),
        ...(shown[0] === "table" && { table: table(got.table) }),
    };
}
export function content(raw) {
    const got = fields(raw, "title", "items", "sources");
    const items = list(got.items, 1, 64, item);
    const sources = absent(got.sources) ? [] : list(got.sources, 0, 16, v => field(v, 300));
    return { title: field(got.title, 80), items, ...(sources.length && { sources }) };
}
export function webView(raw) {
    if (!isRecord(raw) || typeof raw.id !== "string" || !/^[a-f0-9]{32}$/.test(raw.id))
        throw invalid();
    const { id, ...data } = raw;
    return { id, ...content(data) };
}
// Build HTML from text nodes only. The sandbox has an opaque origin and no
// exceptions, including scripts, same-origin, forms, links and new windows.
export function documentFrame(doc) {
    const frame = h("iframe", { class: "view-frame", title: doc.title, sandbox: "", referrerpolicy: "no-referrer" });
    frame.srcdoc = `<!doctype html><html lang="${lang}"><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'"><style>${viewStyle}</style>${drawView(doc, lang).outerHTML}</html>`;
    return frame;
}
/** The Assistant's way to a View. show says whether the View took the window, or waits on the home. */
export function showWebView(show) {
    const string = (maxLength, description) => ({ type: "string", minLength: 1, maxLength, ...(description && { description }) });
    const array = (minItems, maxItems, items) => ({ type: "array", minItems, maxItems, items });
    const object = (required, properties, description) => ({ type: "object", additionalProperties: false, required, properties, ...(description && { description }) });
    return {
        name: "show_webview",
        description: "Show the person a View in this window: a light page to look at once or for a while, such as a report, a comparison, " +
            "a checklist or a dashboard. It needs no app and no Creator. Give the content alone, and " + product + " draws it. No code, HTML or credentials. " +
            "Get the numbers first with your own tools, from the sources the person names or from open ones. Never make a number up: " +
            "say in detail what is missing or estimated. Say what a chart shows and how its numbers were worked out. " +
            "The person can save it, share it read-only or make a web app of it.",
        input: object(["title", "items"], {
            title: string(80),
            items: array(1, 64, object(["name"], {
                name: string(100, "The section's heading"),
                detail: string(600, "Its text. With figures, a chart or a table, what they show"),
                figures: { ...array(1, 12, object(["name", "value"], { name: string(60), value: string(40, "As it is read, with its unit") })), description: "Key figures" },
                chart: object(["type", "labels", "series"], {
                    type: { type: "string", enum: ["line", "bar"], description: "line over time, bar to compare things by name, largest first" },
                    unit: string(60, "What the numbers count, such as vehicles a day"),
                    labels: { ...array(1, 400, string(60)), description: "Along a line, up to 400 and short, such as Jan. A bar each, up to 60" },
                    series: array(1, 6, object(["name", "values"], {
                        name: string(60), values: { ...array(1, 400, { type: ["number", "null"] }), description: "A number for each label, null where there is none" },
                    })),
                }),
                table: object(["columns", "rows"], { columns: array(1, 12, string(60)), rows: array(1, 200, array(1, 12, { type: "string", maxLength: 200 })) }),
            }, "A section: detail alone, or one of figures, chart and table")),
            sources: { ...array(1, 16, string(300)), description: "Where the content came from: each source's name and address up to any ?, with the credit its terms ask for" },
        }),
        run: async (args) => show(content(args))
            ? "Displayed in this window. Only the person can save, share or convert the View."
            : "The person is on another page now. The View waits on their home, under Views. Only the person can save, share or convert it.",
    };
}
/** Fills the form for a new View: a request to the Assistant, or the content itself. */
export function newView(form, { close, show, ask }) {
    const error = h("p", { class: "error-line", role: "alert" });
    const actions = (...more) => h("div", { class: "dialog-actions" }, h("button", { type: "button", class: "button", text: w("cancel"), onclick: close }), more);
    /** Fields the person adds one by one, the first there from the start. */
    const several = (label, max, make) => {
        const rows = h("div", { class: "view-rows" });
        const more = h("button", { type: "button", class: "button", text: label });
        const add = () => {
            const row = make();
            if (rows.children.length)
                row.append(h("button", { type: "button", class: "icon-button", "aria-label": w("viewDropRow"),
                    onclick: () => { row.remove(); more.disabled = false; more.focus(); } }, icon(icons.cross)));
            rows.append(row);
            more.disabled = rows.children.length >= max;
            row.querySelector("input")?.focus();
        };
        more.onclick = add;
        add();
        return { rows, more };
    };
    const write = () => {
        const input = h("input", { required: true, maxlength: 80 });
        const { rows, more } = several(w("viewAddRow"), 64, () => h("fieldset", {}, h("label", {}, w("viewHeading"), h("input", { required: true, maxlength: 100 })), h("label", {}, w("viewDetail"), h("input", { required: true, maxlength: 600 }))));
        form.replaceChildren(h("label", {}, w("viewDocTitle"), input), rows, more, error, actions(h("button", { type: "submit", class: "button primary", text: w("viewPreview") })));
        form.onsubmit = e => {
            e.preventDefault();
            const items = Array.from(rows.children, row => {
                const [name, detail] = row.querySelectorAll("input");
                return { name: name?.value, detail: detail?.value };
            });
            try {
                const doc = content({ title: input.value, items });
                close();
                show(doc);
            }
            catch {
                error.textContent = w("viewInvalid");
            }
        };
        input.focus();
    };
    const askFor = (send) => {
        const what = h("textarea", { required: true, rows: 3, maxlength: 2000 });
        const { rows, more } = several(w("viewAddSource"), 16, () => h("div", { class: "view-source" }, h("input", { maxlength: 300, inputmode: "url", autocapitalize: "off", spellcheck: "false", placeholder: "https://", "aria-labelledby": "view-sources" })));
        form.replaceChildren(h("label", {}, w("viewAsk"), what), h("div", { id: "view-sources", text: w("viewSources") }), rows, more, h("p", { class: "muted small", text: w("viewAskHelp") }), error, actions(h("button", { type: "button", class: "button", text: w("viewWrite"), onclick: () => { error.textContent = ""; write(); } }), h("button", { type: "submit", class: "button primary", text: w("viewAskSend") })));
        form.onsubmit = e => {
            e.preventDefault();
            const sources = Array.from(rows.querySelectorAll("input"), input => input.value.trim()).filter(Boolean);
            // A key pasted with an address never reaches the chat.
            if (![what.value, ...sources].every(text => reviewable(text) && !/\/\/[^\s/@?#]+@/.test(text))) {
                error.textContent = w("viewNoKeys");
                return;
            }
            close();
            send([w("viewAskText", what.value.trim()), ...(sources.length ? [w("viewAskFrom"), ...sources.map(s => "- " + s)] : [])].join("\n"));
        };
        what.focus();
    };
    form.oninput = () => { error.textContent = ""; };
    if (ask)
        askFor(ask);
    else
        write();
}
const pictures = new Map();
let pictureStyle;
/** A small picture of a View for its tile: its first chart, or else how it begins. Its content never changes, so one drawing lasts as long as the page. */
export function viewPicture({ id, ...doc }) {
    let picture = pictures.get(id);
    if (!picture) {
        if (!pictureStyle) {
            pictureStyle = new CSSStyleSheet();
            pictureStyle.replaceSync(viewStyle.replace(":root", ":host") + "h1{display:none}details.text:first-of-type,section:first-of-type{border:0}");
        }
        const page = h("div", {});
        const root = page.attachShadow({ mode: "closed" });
        root.adoptedStyleSheets = [pictureStyle];
        const charts = doc.items.flatMap(({ name, chart }) => chart ? [{ name, chart }] : []);
        root.append(drawView({ title: doc.title, items: charts.length ? charts.slice(0, 1) : doc.items.slice(0, 4) }, lang));
        picture = h("span", { class: "view-picture", "aria-hidden": "true", inert: true }, page);
        pictures.set(id, picture);
    }
    return picture;
}
/** A guest never boots home, registers peers, or resolves a fragment. Clear
 * the document while hidden and fail closed on lost or revoked access. */
export function showGuest(id) {
    const host = h("main", { class: "web-view guest-view" });
    document.body.replaceChildren(host);
    let stopped = false;
    let timer = 0;
    let seq = 0;
    const clear = () => {
        ++seq;
        clearTimeout(timer);
        host.replaceChildren();
    };
    const poll = async () => {
        const n = ++seq;
        try {
            const got = listIn(await api(endpoint, { signal: AbortSignal.timeout(8000) }), "views");
            if (n !== seq)
                return;
            if (got.length !== 1 || got[0]?.id !== id)
                throw new Error();
            const doc = webView(got[0]);
            if (!host.querySelector("iframe"))
                host.replaceChildren(h("div", { class: "view-strip", text: w("viewGuest") }), documentFrame(doc));
        }
        catch (err) {
            if (n !== seq)
                return;
            host.replaceChildren(h("p", { role: "alert", text: w("viewGone") }));
            if ([401, 403, 404].includes(errorStatus(err)))
                stopped = true;
        }
        if (!stopped)
            timer = window.setTimeout(poll, 4000);
    };
    const refresh = () => { if (!stopped) {
        clear();
        if (!document.hidden)
            void poll();
    } };
    document.addEventListener("visibilitychange", refresh);
    window.addEventListener("pagehide", clear);
    window.addEventListener("pageshow", e => { if (e.persisted)
        refresh(); });
    refresh();
}
export function webViewPane(key, doc, host) {
    const { id, ...body } = doc, { title } = doc;
    const temporary = id.startsWith("t");
    const error = h("p", { class: "error-line", role: "alert", hidden: true });
    const bar = h("div", { class: "view-strip" }, h("span", { class: "muted small", text: temporary ? w("viewTemporary") : w("viewKind") + " · " + id.slice(0, 8) }));
    const panel = h("section", { class: "web-view", "aria-label": title }, bar, error, documentFrame(doc));
    let busy = false;
    function command(label, run, primary = false) {
        const button = h("button", { type: "button", class: primary ? "button primary" : "button", text: label });
        button.onclick = async () => {
            if (busy || !panel.isConnected)
                return;
            busy = true;
            error.hidden = true;
            bar.setAttribute("aria-busy", "true");
            try {
                await run();
            }
            catch (err) {
                const message = err instanceof Error ? err.message : "";
                error.textContent = [w("guestTLS"), w("guestUnavailable")].includes(message) ? message : w("viewFailed");
                error.hidden = false;
            }
            finally {
                busy = false;
                bar.removeAttribute("aria-busy");
            }
        };
        bar.append(button);
    }
    if (temporary)
        command(w("viewSave"), async () => {
            const saved = webView(await api(endpoint, { method: "POST", body }));
            host.saved(saved);
            host.remove(key);
        }, true);
    else
        command(w("viewShare"), () => host.share(id, title));
    command(w("viewConvert"), async () => {
        const got = await api(endpoint + "/convert", { method: "POST", body });
        if (!isRecord(got) || typeof got.id !== "string" || !/^task-[0-9a-f]{32}$/.test(got.id))
            throw new Error();
        await host.reload();
        if (panel.isConnected)
            host.change(key, got.id);
    });
    if (!temporary)
        command(w("viewDelete"), async () => {
            if (!confirm(w("viewRemoveAsk", title)))
                return;
            await api(endpoint + "/" + id, { method: "DELETE" });
            host.remove(key);
            host.change(key);
        });
    bar.append(h("button", { type: "button", class: "icon-button", "aria-label": w("close"), title: w("close"),
        onclick: () => {
            if (busy)
                return;
            if (temporary)
                host.remove(key);
            host.change(key);
        } }, icon(icons.cross)));
    return panel;
}
