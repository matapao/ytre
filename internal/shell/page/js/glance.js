// What an app is, before it is opened: its shots and its description, beside its tile while a mouse is on it or the
// keyboard has it. A finger has no such moment.
import { h } from "./dom.js";
/** How long a mouse rests on a tile first, and how long each shot shows. */
const REST = 350, EACH = 3600;
const GAP = 10, EDGE = 12;
let card;
let wait = 0, turn = 0;
function hide() {
    clearTimeout(wait);
    clearInterval(turn);
    card?.remove();
    card = undefined;
}
/** The first moment of a picture, which stands still. */
function still(img) {
    const canvas = h("canvas", { width: img.naturalWidth, height: img.naturalHeight });
    canvas.getContext("2d")?.drawImage(img, 0, 0);
    return canvas;
}
/** The shots, one after another. Each is fetched once the one before is there. One that can't be shown is left out, and
 *  with none there is no room for them. */
function shotsOf(app) {
    if (!app.shots?.length)
        return null;
    const calm = matchMedia("(prefers-reduced-motion: reduce)").matches;
    const box = h("div", { class: "glance-shots" });
    const [...left] = app.shots;
    const next = () => {
        const src = left.shift();
        if (src === undefined) {
            if (!box.childElementCount)
                box.remove();
            return;
        }
        const img = h("img", { alt: "" });
        img.addEventListener("load", () => {
            const shot = calm ? still(img) : img;
            if (!box.childElementCount)
                shot.classList.add("now");
            box.append(shot);
            if (!calm && box.isConnected)
                next();
        });
        img.addEventListener("error", next);
        img.src = src;
    };
    next();
    turn = window.setInterval(() => {
        const now = box.querySelector(".now"), then = now?.nextElementSibling ?? box.firstElementChild;
        now?.classList.remove("now");
        then?.classList.add("now");
    }, EACH);
    return box;
}
function show(tile, app) {
    hide();
    if (!tile.isConnected)
        return;
    // What it says is said of the tile itself, for whoever doesn't see it (describe).
    card = h("div", { class: "glance", "aria-hidden": "true" }, shotsOf(app), h("div", { class: "glance-text" }, h("strong", { dir: "auto", text: app.name || app.id }), app.version ? h("small", { text: app.version }) : null, app.description ? h("p", { dir: "auto", text: app.description }) : null));
    document.body.append(card);
    const at = tile.getBoundingClientRect(), { offsetWidth: width, offsetHeight: height } = card;
    const middle = at.left + at.width / 2 - width / 2, under = at.bottom + GAP, over = at.top - GAP - height;
    const right = at.right + GAP, aside = right + width <= innerWidth - EDGE ? right : at.left - GAP - width;
    const fits = under + height <= innerHeight - EDGE || over >= EDGE;
    const within = (from, size, room) => Math.max(EDGE, Math.min(room - EDGE - size, from)) + "px";
    card.style.left = within(fits ? middle : aside, width, innerWidth);
    card.style.top = within(!fits ? at.top : under + height <= innerHeight - EDGE ? under : over, height, innerHeight);
}
for (const type of ["scroll", "pointerdown", "keydown", "blur", "hashchange"])
    addEventListener(type, hide, { capture: true, passive: true });
/** Has a tile show what its app is. The description is in the page for its tile, whether it shows or not. */
export function glance(tile, app) {
    if (!app.description && !app.shots?.length)
        return null;
    tile.removeAttribute("title");
    tile.addEventListener("pointerenter", (e) => {
        if (e.pointerType !== "mouse")
            return;
        clearTimeout(wait);
        wait = window.setTimeout(show, REST, tile, app);
    });
    tile.addEventListener("pointerleave", hide);
    tile.addEventListener("focus", () => { if (tile.matches(":focus-visible"))
        show(tile, app); });
    tile.addEventListener("blur", hide);
    if (!app.description)
        return null;
    const id = "about-" + app.id;
    tile.setAttribute("aria-describedby", id);
    return h("span", { id, hidden: true, text: app.description });
}
