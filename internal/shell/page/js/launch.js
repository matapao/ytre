// Opening an app's address through the page host. Its fixed launch page gets the app's worker a pass from this home, and
// then the frame opens the page wanted there.
import { requireHomeWorker } from "./api.js";
import { h, putFrames } from "./dom.js";
// The fixed launch page stays alongside the frame. It can ask Home for a
// new pass if the browser evicts the worker. It cannot choose a target.
const launches = new WeakMap();
/** Launches the app that frame's address is the home's own for, at origin, and opens page there in frame, in place of status. */
export function launchPage(status, frame, origin, failed, page) {
    const source = frame.src;
    const helper = h("iframe", { hidden: true, "aria-hidden": "true", tabindex: -1, dataset: { page: origin }, src: source });
    let opening = true;
    const timer = window.setTimeout(() => {
        if (opening && helper.isConnected) {
            helper.remove();
            failed();
        }
    }, 30000);
    launches.set(helper, message => {
        try {
            requireHomeWorker();
        }
        catch {
            helper.remove();
            failed();
            return;
        }
        if (message === "webapps:ready")
            helper.contentWindow?.postMessage("webapps:frame", origin);
        if (message === "webapps:opened" && opening) {
            clearTimeout(timer);
            opening = false;
            frame.src = page;
            putFrames(frame, () => status.replaceWith(frame));
        }
        if (message === "webapps:renew" && !opening && frame.isConnected) {
            helper.contentWindow?.location.replace(source);
        }
    });
    status.after(helper);
}
/** Hears the launch pages. Only acknowledge the expected origin in the frame opened for this app.
 *  No credentials or commands cross the window boundary. */
export function hearLaunches() {
    window.addEventListener("message", event => {
        if (!event.source || typeof event.data !== "string" || !event.data.startsWith("webapps:"))
            return;
        // The stage's frames, those a device's home holds (heldFrame), and those that store an app (keep.ts).
        for (const frame of document.querySelectorAll("iframe[data-page]")) {
            if (frame.contentWindow === event.source && frame.dataset.page === event.origin) {
                launches.get(frame)?.(event.data);
                return;
            }
        }
    });
}
