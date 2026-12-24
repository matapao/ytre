// A menu by its button: the browser's popover, and the same by hand in a browser without it. An open one has the
// class "open" in both.
const native = typeof HTMLElement === "undefined" || typeof HTMLElement.prototype.togglePopover === "function";
/** What a menu's beforetoggle and toggle events say. */
export const opening = (event) => event.newState === "open";
export const isOpen = (menu) => menu.classList.contains("open");
export function show(menu, open = true) {
    if (native)
        menu.togglePopover(open);
    else
        change(menu, open);
}
const buttonOf = (menu) => document.querySelector(`[popovertarget="${CSS.escape(menu.id)}"]`);
const openMenus = () => [...document.querySelectorAll("[popover].open")];
function change(menu, open) {
    if (isOpen(menu) === open)
        return;
    if (open)
        for (const other of openMenus())
            change(other, false);
    const newState = open ? "open" : "closed";
    menu.dispatchEvent(Object.assign(new Event("beforetoggle"), { newState }));
    const focused = menu.contains(document.activeElement);
    menu.classList.toggle("open", open);
    const button = buttonOf(menu);
    button?.setAttribute("aria-expanded", String(open));
    if (focused)
        button?.focus();
    menu.dispatchEvent(Object.assign(new Event("toggle"), { newState }));
}
if (native) {
    globalThis.document?.addEventListener("beforetoggle", (event) => {
        const menu = event.target;
        if (menu instanceof HTMLElement && menu.hasAttribute("popover"))
            menu.classList.toggle("open", opening(event));
    }, true);
}
else {
    // A press outside closes it. Safari sends no click for what can't be clicked.
    document.addEventListener("pointerdown", (event) => {
        const at = event.target;
        if (!(at instanceof Node))
            return;
        for (const menu of openMenus())
            if (!menu.contains(at) && !buttonOf(menu)?.contains(at))
                change(menu, false);
    });
    document.addEventListener("keydown", (event) => {
        if (event.key === "Escape")
            for (const menu of openMenus())
                change(menu, false);
    });
    document.addEventListener("click", (event) => {
        const button = event.target instanceof Element ? event.target.closest("[popovertarget]") : null;
        const menu = button && document.getElementById(button.getAttribute("popovertarget") ?? "");
        if (menu)
            change(menu, button.getAttribute("popovertargetaction") === "show" || !isOpen(menu));
    });
}
/** A list of buttons under its own, where it is in the page: summary opens list, and the arrows go through its buttons. */
export function dropdown(summary, list) {
    const details = document.createElement("details");
    details.className = "menu";
    details.append(summary, list);
    const btns = [...list.querySelectorAll("button")];
    details.addEventListener("toggle", () => {
        if (!details.open)
            return;
        if (!list.contains(document.activeElement))
            (list.querySelector("[aria-checked=true]") ?? btns[0])?.focus();
        list.scrollIntoView({ block: "nearest" });
    });
    details.addEventListener("focusout", (e) => {
        if (e.relatedTarget instanceof Node && !details.contains(e.relatedTarget))
            details.open = false;
    });
    details.addEventListener("keydown", (e) => {
        if (details.open && (e.key === "Escape" || e.key === "Tab")) {
            if (e.key === "Escape")
                e.preventDefault();
            details.open = false;
            summary.focus();
            return;
        }
        const i = btns.findIndex((b) => b === document.activeElement);
        const next = e.key === "ArrowDown" ? btns[i + 1] ?? btns[0]
            : e.key === "ArrowUp" ? btns[i - 1] ?? btns.at(-1)
                : details.open && e.key === "Home" ? btns[0] : details.open && e.key === "End" ? btns.at(-1) : null;
        if (!next)
            return;
        e.preventDefault();
        details.open = true;
        next.focus();
    });
    return details;
}
