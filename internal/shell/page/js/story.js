// How one uses an app of a public home, in words and in moving pictures of one that has pictures: the first with a film of
// it on several devices too, or else the first. Its tile on the home is pressed and it opens there, in use. Meanwhile a
// phone comes and scans the home's code (steer.ts). Its glass is clear, so a camera reads the code through it. With the
// app's controls on it, it lies down where the film has the same phone from then on: it takes over there, and others join.
// Each step is an animation that the next waits for, so that all of it can stand still.
import { h, icon } from "./dom.js";
import { calm, pictured, Show, sparing, whenLooked } from "./glance.js";
import { icons } from "./icons.js";
import { roomForCode } from "./steer.js";
import { w } from "./words.js";
/** The phone's size in pixels, and where its camera has the code then: how wide, how far below its middle. */
const WIDE = 208, HIGH = 458.5, SEEN = 168, BELOW = 62;
/** When the phone comes, in seconds of the film, and from when the film has it: on its side at the lower left, LIES of the
 *  film's width long and EDGE of it from both sides. */
const COMES = 1.6, THERE = 3.8, LIES = 400 / 960, EDGE = 20 / 960;
/** A code to look at, where the home has none to scan. No camera reads it. */
const DRAWN = '<svg viewBox="0 0 13 13" fill="currentColor"><path fill-rule="evenodd" d="M0 0h5v5H0zM1 1v3h3V1zM8 0h5v5H8zM9 1v3h3V1zM0 8h5v5H0zM1 9v3h3V9z"/>' +
    '<path d="M2 2h1v1H2zM10 2h1v1h-1zM2 10h1v1H2zM6 0h1v2H6zM6 3h1v2H6zM0 6h2v1H0zM3 6h3v1H3zM7 6h1v1H7zM9 6h2v1H9zM12 6h1v2h-1zM6 8h2v1H6zM9 8h1v2H9zM11 9h2v1h-2zM6 10h1v3H6zM8 11h2v1H8zM11 11h1v2h-1z"/></svg>';
/** Whether the page was loaded again or come back to. The browser knows, so nothing is kept of who has seen what. */
const again = () => {
    const [how] = performance.getEntriesByType("navigation");
    return how?.type === "reload" || how?.type === "back_forward";
};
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
    const section = h("section", { class: "story", "aria-labelledby": "story-title" }, h("div", { class: "story-text" }, h("div", { class: "story-title" }, h("h2", { id: "story-title", text: w("storyTitle") }), stop), h("p", { text: w("storyHere") }), how, h("p", { text: w("storyJoin") }), h("p", { text: w("storyController") })));
    const able = apps.filter(pictured), shown = able.find((app) => app.together) ?? able[0];
    if (!shown) {
        stop.remove();
        return section;
    }
    const show = new Show("", shown, shown.together), steered = shown.together && shown.controller;
    const marks = h("div", { class: "story-marks" }), link = h("span", { class: "story-link", text: location.host });
    const pad = h("img", { class: "story-pad", src: steered, alt: "" }), held = h("div", { class: "story-phone" }, marks, link, pad);
    const drawn = icon(DRAWN, "story-code"), finger = h("span", { class: "story-finger" });
    const slot = h("a", { class: "story-app", href: "#app=" + encodeURIComponent(shown.id), tabindex: -1 }, show.box);
    const stage = h("div", { class: "story-stage", "aria-hidden": "true" }, slot, drawn, held, finger);
    section.append(stage);
    /** What moves now. It goes on only while someone wants it, it is in sight and no app is looked at elsewhere. */
    const moving = new Set();
    let wanted = !calm.matches && !sparing() && !again(), seen = false, looking = false, going = false, telling = false;
    /** Has the film that is open play, or go on, until it has been shown. */
    let film;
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
    /** With a code in the middle of what its camera sees. */
    const over = (code) => {
        const at = code.getBoundingClientRect(), of = stage.getBoundingClientRect(), size = at.width / SEEN;
        return { x: at.left + at.width / 2 - of.left, y: at.top + at.height / 2 - of.top - BELOW * size, size, turn: 0 };
    };
    const under = (code) => {
        const at = over(code);
        return { ...at, y: at.y + HIGH * at.size * 0.8, turn: 9 };
    };
    const corner = () => {
        const { width, height } = stage.getBoundingClientRect(), size = width * LIES / HIGH;
        return { x: width * (EDGE + LIES / 2), y: height - width * EDGE - WIDE * size / 2, size, turn: -90 };
    };
    const placed = ({ x, y, size, turn }) => `translate(${x}px, ${y}px) rotate(${turn}deg) scale(${size})`;
    let place = corner;
    function go(to, ms, easing) {
        const from = placed(place());
        place = to;
        held.style.transform = placed(to());
        return run(held, [{ transform: from }, { transform: placed(to()) }], ms, easing);
    }
    /** The app's own tile on the home, pressed: it opens from there. Gives the end of its film, or of its pictures. */
    async function open() {
        const own = document.querySelector(`#app-grid [data-app="${shown.id}"] .app-art`);
        let from = { opacity: 0 };
        if (own) {
            const at = own.getBoundingClientRect(), of = stage.getBoundingClientRect(), left = at.left - of.left, top = at.top - of.top;
            finger.style.left = left + at.width / 2 + "px";
            finger.style.top = top + at.height / 2 + "px";
            await run(finger, [{ opacity: 0, transform: "translate(34px, 120px)" }, { opacity: 1, offset: 0.35 }, { opacity: 1, transform: "none" }], 620, "cubic-bezier(0.3, 0, 0.2, 1)");
            void run(own, [{ transform: "none" }, { transform: "scale(0.86)", offset: 0.45 }, { transform: "none" }], 260);
            await run(finger, [{ opacity: 1, transform: "none" }, { opacity: 1, transform: "scale(0.78)", offset: 0.5 }, { opacity: 0, transform: "scale(1.2)" }], 260);
            from = { opacity: 0, transform: `translate(${left}px, ${top}px) scale(${at.width / of.width})` };
        }
        const ended = new Promise((done) => { film = () => show.play(done); });
        slot.hidden = false;
        if (going)
            film?.();
        await run(slot, [from, { opacity: 1, offset: 0.2 }, { opacity: 1, transform: "none" }], 620, "cubic-bezier(0.4, 0.1, 0.2, 1)");
        return { ended };
    }
    /** Waits until the film has come so far. Where none plays, it is as long. */
    async function until(seconds) {
        for (let waited = 0; (show.at ?? waited) < seconds; waited += 0.04)
            await wait(40);
    }
    /** A phone scans the home's code and lies down as the controller of the app that is open, where the film has it then. Where
     *  no film plays, it stays. */
    async function takeOver() {
        await until(COMES);
        const own = document.querySelector("#steer-preview:not([hidden]) img"), code = own ?? drawn;
        if (!own)
            void fade(drawn, 1);
        place = () => under(code);
        void fade(held, 1);
        await go(() => over(code), 700, "cubic-bezier(0.2, 0.7, 0.2, 1)");
        marks.style.opacity = "1";
        await run(marks, [{ opacity: 0.5, transform: "scale(1.14)" }, { opacity: 1, transform: "scale(0.96)", offset: 0.6 }, { opacity: 1, transform: "none" }], 260);
        await fade(link, 1, 140);
        await wait(240);
        if (!own)
            void fade(drawn, 0);
        void fade(pad, 1);
        await go(corner, 800, "cubic-bezier(0.5, 0, 0.2, 1)");
        marks.style.opacity = link.style.opacity = "";
        await until(THERE);
        if (show.at !== undefined)
            void fade(held, 0);
    }
    /** All of it, once. */
    async function tell() {
        if (!slot.hidden)
            await fade(slot, 0);
        slot.hidden = true;
        slot.style.opacity = held.style.opacity = pad.style.opacity = "";
        show.rest();
        show.ready();
        await wait(700);
        const { ended } = await open();
        if (steered)
            await takeOver();
        await ended;
        film = undefined;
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
        if (on)
            film?.();
        else
            show.pause();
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
        settle();
    });
    slot.hidden = wanted;
    settle();
    return section;
}
