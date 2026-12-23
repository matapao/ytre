// What a device's home keeps on the device: the apps the person chose for it, each stored at its own address by a page
// this one frames there out of sight (keeping.ts), and a home of its own that opens them while the computer is away
// (kept.ts). The shell says the whole of it with the apps, and the device converges: it stores what is new or
// changed, and drops what is no longer there.
import { wrappedHome } from "./api.js";
import { h } from "./dom.js";
import { drop, kept, store } from "./keeping.js";
import { launchPage } from "./launch.js";
const KEY = "webapps-kept";
function record() {
    try {
        const got = JSON.parse(localStorage.getItem(KEY) ?? "{}");
        return got && typeof got === "object" ? got : {};
    }
    catch {
        return {};
    }
}
function note(id, at) {
    const all = record();
    if (at)
        all[id] = at;
    else
        delete all[id];
    localStorage.setItem(KEY, JSON.stringify(all));
}
/** Whether the app as it is now is on this device. */
export function isKept(app) {
    const here = app.keep && record()[app.id];
    return !!here && here.origin === app.keep?.origin && here.build === app.keep.build;
}
/** Where the app opens from this device alone, if it is there. */
export function keptPage(id) {
    const here = record()[id];
    return here?.build ? here.origin + "/apps/" + id + "/" : undefined;
}
/** Opens a page at an app's address out of sight, until it says it is done. Undefined when it said nothing. With launch,
 *  the app at an address of the page host, which has to be launched before it has any page of the shell's. */
function ask(origin, path, done, launch) {
    return new Promise((resolve) => {
        const frame = h("iframe", { hidden: true, "aria-hidden": "true", tabindex: -1, src: launch ? "/.webapps/open/" + launch : origin + path });
        const box = launch ? h("div", { hidden: true }) : frame;
        const end = (said) => {
            clearTimeout(timer);
            removeEventListener("message", heard);
            box.remove();
            resolve(said);
        };
        const heard = (event) => {
            if (event.source !== frame.contentWindow || event.origin !== origin || typeof event.data !== "string")
                return;
            if (event.data === "webapps:keeping") { // it is there, and a large app takes a while
                clearTimeout(timer);
                timer = setTimeout(end, 10 * 60_000);
            }
            else if (event.data.startsWith(done))
                end(event.data.slice(done.length).trim());
        };
        let timer = setTimeout(end, launch ? 45_000 : 15_000);
        addEventListener("message", heard);
        document.body.append(box);
        if (launch) {
            const opening = h("span", {});
            box.append(opening);
            launchPage(opening, frame, origin, end, origin + path);
        }
    });
}
/** What this page has seen to: each build of an app once, and tried again when the home next opens, so one that can't be
 *  stored isn't tried without end. */
const seen = new Set();
let homeSeen;
let last = Promise.resolve();
/** Converges on what the shell says is kept: of apps, and in now, the build of the home that opens them, "" for none.
 *  After the build comes each app that is kept and can't be read now: what is here of it stays, and so does a home here
 *  that opens it. changed is called as an app is there, or no longer is. */
export function keepUp(apps, now, changed) {
    if (typeof caches === "undefined" || !navigator.serviceWorker || !navigator.locks)
        return Promise.resolve();
    const [home = "", ...unread] = now.split(" ");
    last = last.then(async () => {
        const wanted = new Map(apps.flatMap((app) => app.keep ? [[app.id, app.keep]] : []));
        for (const [id, { origin }] of Object.entries(record())) {
            if (wanted.get(id)?.origin === origin || unread.includes(id))
                continue;
            // One without a worker says nothing: nothing is kept there.
            await ask(origin, "/.webapps/drop", "webapps:dropped");
            note(id);
            for (const at of seen)
                if (at.startsWith(id + "\n"))
                    seen.delete(at);
            changed();
        }
        // The home first: an app nothing opens is of no use. The new one doesn't know the apps that can't be read now.
        if (home !== homeSeen && !(unread.length && (await kept())?.apps?.some(({ id }) => unread.includes(id)))) {
            homeSeen = home;
            if (home)
                await store().catch(() => { homeSeen = undefined; }); // the next time the apps load, it tries again
            else if (await kept())
                await drop();
        }
        for (const [id, keep] of wanted) {
            const at = id + "\n" + keep.build;
            if (seen.has(at))
                continue;
            seen.add(at);
            const before = record()[id]?.build ?? "";
            note(id, { origin: keep.origin, build: before });
            const build = await ask(keep.origin, "/.webapps/keeping", "webapps:kept", wrappedHome() ? id : undefined);
            if (build)
                note(id, { origin: keep.origin, build });
            if (build && build !== before)
                changed();
        }
    }).catch(() => { });
    return last;
}
