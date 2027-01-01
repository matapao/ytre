// What a phone can do on a public home, in words, and a phone that shows it: it lies over the home's code (steer.ts) and
// scans it, has the same apps then, and the one tapped on it opens around it, in use (glance.ts). Its glass is clear, so a
// camera reads the code through it. Each step is an animation that the next waits for, so that all of it can stand still.
import { h, icon } from "./dom.js";
import { calm, pictured, showOf, sparing, whenLooked } from "./glance.js";
import { tileFor } from "./home.js";
import { icons } from "./icons.js";
import { roomForCode } from "./steer.js";
import { w } from "./words.js";
/** The phone's height in pixels at its full size, and where its camera has the code there: how wide, how far below its middle. */
const HIGH = 416, SEEN = 168, BELOW = 30;
/** How much of the stage's height it has. An app's film can begin with the same phone, just there. */
const TALL = 0.92;
/** How many apps it has room for, and how often it shows them before it rests. */
const MOST = 6, ROUNDS = 2;
/** A code to look at, where the home has none to scan. No camera reads it. */
const DRAWN = '<svg viewBox="0 0 13 13" fill="currentColor"><path fill-rule="evenodd" d="M0 0h5v5H0zM1 1v3h3V1zM8 0h5v5H8zM9 1v3h3V1zM0 8h5v5H0zM1 9v3h3V9z"/>' +
    '<path d="M2 2h1v1H2zM10 2h1v1h-1zM2 10h1v1H2zM6 0h1v2H6zM6 3h1v2H6zM0 6h2v1H0zM3 6h3v1H3zM7 6h1v1H7zM9 6h2v1H9zM12 6h1v2h-1zM6 8h2v1H6zM9 8h1v2H9zM11 9h2v1h-2zM6 10h1v3H6zM8 11h2v1H8zM11 11h1v2h-1z"/></svg>';
/** codes is whether phones can steer this home, as they can't where it is on a phone itself. */
export function story(apps, codes) {
    const room = roomForCode(), coded = () => codes && room.matches;
    const how = h("p"), say = () => { how.textContent = w(coded() ? "storyScan" : "storyPhone"); };
    say();
    room.addEventListener("change", say);
    const stop = h("button", { class: "story-stop", id: "story-stop", type: "button", onclick: () => {
            wanted = !wanted;
            settle();
        } });
    const section = h("section", { class: "story", "aria-labelledby": "story-title" }, h("div", { class: "story-text" }, h("div", { class: "story-title" }, h("h2", { id: "story-title", text: w("storyTitle") }), stop), how, h("p", { text: w("storyJoin") })));
    const some = apps.slice(0, MOST), shown = some.filter(pictured), [first] = shown;
    if (!first) {
        stop.remove();
        return section;
    }
    const tiles = new Map(some.map((app) => [app, tileFor(app)]));
    const finger = h("span", { class: "story-finger" }), marks = h("div", { class: "story-marks" }), link = h("span", { class: "story-link", text: location.host });
    const home = h("div", { class: "story-home" }, ...some.map((app) => h("span", { class: "story-tile" }, tiles.get(app), h("small", { text: app.name || app.id }))), finger);
    const held = h("div", { class: "story-phone" }, marks, link, home);
    const drawn = icon(DRAWN, "story-code"), slot = h("a", { class: "story-app", tabindex: -1, hidden: true });
    const stage = h("div", { class: "story-stage", "aria-hidden": "true" }, drawn, held, slot);
    section.append(stage);
    /** What moves now. It goes on only while someone wants it, it is in sight and no app is looked at elsewhere. */
    const moving = new Set();
    let wanted = !calm.matches && !sparing(), seen = false, looking = false, going = false, telling = false;
    /** The app that is open, and what comes after its film, until it has been shown. */
    let open;
    async function run(el, frames, duration, easing = "ease") {
        const one = el.animate(frames, { duration, easing });
        moving.add(one);
        if (!going)
            one.pause();
        await one.finished;
        moving.delete(one);
    }
    const wait = (ms) => run(stage, [], ms);
    function fade(el, to, ms = 240) {
        const from = getComputedStyle(el).opacity;
        el.style.opacity = String(to);
        return run(el, [{ opacity: from }, { opacity: to }], ms);
    }
    const middle = () => ({ x: stage.clientWidth / 2, y: stage.clientHeight / 2, size: stage.clientHeight * TALL / HIGH });
    /** With a code in the middle of what its camera sees. */
    const over = (code) => {
        const at = code.getBoundingClientRect(), of = stage.getBoundingClientRect(), size = at.width / SEEN;
        return { x: at.left + at.width / 2 - of.left, y: at.top + at.height / 2 - of.top - BELOW * size, size };
    };
    const placed = ({ x, y, size }) => `translate(${x}px, ${y}px) scale(${size})`;
    let place = middle;
    function go(to, ms) {
        const from = placed(place());
        place = to;
        held.style.transform = placed(to());
        return run(held, [{ transform: from }, { transform: placed(to()) }], ms, "cubic-bezier(0.5, 0, 0.2, 1)");
    }
    async function scan() {
        await wait(600);
        // The home's own code comes once the home is connected.
        const own = () => document.querySelector("#steer-preview:not([hidden]) img");
        for (let n = 0; n < 10 && coded() && !own(); n++)
            await wait(300);
        const code = own() ?? drawn;
        if (code === drawn)
            await fade(drawn, 1);
        await go(() => over(code), 950);
        marks.style.opacity = "1";
        await run(marks, [{ opacity: 0.5, transform: "scale(1.14)" }, { opacity: 1, transform: "scale(0.96)", offset: 0.6 }, { opacity: 1, transform: "none" }], 300);
        await fade(link, 1, 160);
        await wait(520);
        await fade(home, 1);
        marks.style.opacity = link.style.opacity = "";
        if (code === drawn)
            void fade(drawn, 0);
        await go(middle, 850);
    }
    /** A part of the stage, as what is cut from each side of it. */
    function cut(part) {
        const at = part.getBoundingClientRect(), of = stage.getBoundingClientRect();
        return `inset(${at.top - of.top}px ${of.right - at.right}px ${of.bottom - at.bottom}px ${at.left - of.left}px round ${at.width * 0.24}px)`;
    }
    /** All of it, and its shadow. */
    const WHOLE = "inset(-80px -80px -80px -80px round 80px)";
    function put(app) {
        const show = showOf(app);
        open = { app, show };
        slot.href = "#app=" + encodeURIComponent(app.id);
        slot.replaceChildren(show.box);
        slot.hidden = false;
        return show;
    }
    async function use(app) {
        const tile = tiles.get(app);
        finger.style.left = tile.offsetLeft + tile.offsetWidth / 2 + "px";
        finger.style.top = tile.offsetTop + tile.offsetHeight / 2 + "px";
        await wait(260);
        await run(finger, [{ opacity: 0, transform: "translate(34px, 120px)" }, { opacity: 1, offset: 0.35 }, { opacity: 1, transform: "none" }], 620, "cubic-bezier(0.3, 0, 0.2, 1)");
        void run(tile, [{ transform: "none" }, { transform: "scale(0.86)", offset: 0.45 }, { transform: "none" }], 260);
        await run(finger, [{ opacity: 1, transform: "none" }, { opacity: 1, transform: "scale(0.78)", offset: 0.5 }, { opacity: 0, transform: "scale(1.2)" }], 260);
        const show = put(app), now = open;
        const ended = new Promise((done) => {
            now.over = () => {
                now.over = undefined;
                done();
            };
        });
        if (going)
            show.play(now.over);
        await run(slot, [{ clipPath: cut(tile), opacity: 0 }, { opacity: 1, offset: 0.14 }, { clipPath: WHOLE, opacity: 1 }], 620, "cubic-bezier(0.4, 0.1, 0.2, 1)");
        held.style.opacity = "0";
        await ended;
    }
    async function close() {
        if (!open)
            return;
        const { app, show } = open;
        held.style.opacity = "";
        await run(slot, [{ clipPath: WHOLE, opacity: 1 }, { opacity: 1, offset: 0.84 }, { clipPath: cut(tiles.get(app)), opacity: 0 }], 460, "cubic-bezier(0.5, 0, 0.5, 1)");
        slot.hidden = true;
        open = undefined;
        show.rest();
    }
    async function tell() {
        home.style.opacity = "1";
        for (let round = 0; round < ROUNDS; round++) {
            await close();
            await fade(home, 0);
            await scan();
            // From the second on: the first is the one most have tried already.
            for (const app of [...shown.slice(1), first]) {
                await close();
                await use(app);
            }
        }
    }
    function settle() {
        stop.replaceChildren(icon(wanted ? icons.pause : icons.play));
        stop.setAttribute("aria-label", w(wanted ? "storyStop" : "storyPlay"));
        const on = wanted && seen && !looking && !document.hidden;
        if (on === going)
            return;
        going = on;
        for (const one of moving)
            if (on && one.playState === "paused")
                one.play();
            else if (!on)
                one.pause();
        if (!on)
            open?.show.pause();
        else if (open?.over)
            open.show.play(open.over);
        if (!on || telling)
            return;
        telling = true;
        void tell().then(() => {
            telling = wanted = false;
            settle();
        });
    }
    new ResizeObserver(() => { held.style.transform = placed(place()); }).observe(stage);
    new IntersectionObserver(([entry]) => {
        seen = !!entry?.isIntersecting;
        settle();
    }).observe(stage);
    document.addEventListener("visibilitychange", settle);
    whenLooked((now) => {
        looking = now;
        if (!now && open)
            slot.append(open.show.box);
        settle();
    });
    if (!wanted)
        put(first);
    settle();
    return section;
}
