// What to say in one's own AI chat to get a web app out of what it has: words to change and copy, with the address of the
// text on what a web app needs and can use.
import { w } from "./words.js";
import { h } from "./dom.js";
/** The words and their button, with that text at an address the chat can read. */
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
    return [prompt, copy];
}
export function referenceLink(reference) {
    return h("p", { class: "sheet-other" }, w("buildReference") + " ", h("a", { id: "build-reference", href: reference, target: "_blank", rel: "noopener", text: "llms.txt" }));
}
