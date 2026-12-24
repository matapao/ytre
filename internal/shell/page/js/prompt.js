// What to say in one's own AI chat to get a web app out of what it has: words to change and copy, with the address of the
// text on what a web app needs and can use.
import { w } from "./words.js";
import { h } from "./dom.js";
/** The words and their buttons, with that text at an address the chat can read. */
export function promptBox(reference) {
    const prompt = h("textarea", { id: "build-prompt", class: "prompt-text", rows: 5, spellcheck: "false", "aria-label": w("buildPrompt") });
    prompt.value = w("buildSay").replace("{reference}", reference);
    const copy = h("button", { class: "button", id: "build-copy", type: "button", "aria-live": "polite", text: w("buildCopy") });
    copy.onclick = async () => {
        try {
            await navigator.clipboard.writeText(prompt.value);
            copy.textContent = w("aiCopied");
        }
        catch {
            prompt.select();
            copy.textContent = w("buildSelected");
        }
    };
    prompt.oninput = () => { copy.textContent = w("buildCopy"); };
    const [whole, line] = textCopier(prompt);
    return [prompt, h("div", { class: "prompt-copies" }, copy, whole), line];
}
/** Copies the text itself, for a chat that can't open its address. It is fetched from this shell as
 * the words are shown: Safari copies only right after a press. Without it the button and its line go. */
export function textCopier(prompt) {
    let text = "";
    const copy = h("button", { class: "button", id: "build-text", type: "button", "aria-live": "polite", disabled: true, text: w("buildText") });
    const line = h("p", { class: "muted small", text: w("buildNoAddress") });
    copy.onclick = async () => {
        try {
            await navigator.clipboard.writeText(text);
            copy.textContent = w("aiCopied");
        }
        catch {
            if (!prompt.value.includes(text))
                prompt.value += "\n\n" + text;
            prompt.select();
            copy.textContent = w("buildSelected");
        }
    };
    fetch("/llms.txt").then(async (r) => {
        if (!r.ok)
            throw new Error(String(r.status));
        text = await r.text();
        copy.disabled = false;
    }).catch(() => { copy.remove(); line.remove(); });
    return [copy, line];
}
export function referenceLink(reference) {
    return h("p", { class: "sheet-other" }, w("buildReference") + " ", h("a", { id: "build-reference", href: reference, target: "_blank", rel: "noopener", text: "llms.txt" }));
}
