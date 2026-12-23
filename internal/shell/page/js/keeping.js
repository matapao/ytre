// Keeps what the shell lists at this address in the browser's own storage, for the worker (keep-worker.ts) to answer
// with while the computer is away. The page at /.webapps/keeping runs it at an app's address, in a frame of the
// device's home (keep.ts), and the home runs it for itself. The list is the whole of what is kept, and its build changes
// with it. A build is stored beside the one before, and takes its place once all of it is there.
const STORE = "webapps-kept-";
const LIST = "/.webapps/keep";
const WORKER = "/.webapps/keep.js";
/** Marks what is asked for to be stored: the worker leaves it to the computer. */
const STORING = "X-WebApps-Keep";
/** One spelling of a path, however its page escaped it, as the worker has it too. */
function plain(path) {
    try {
        return path.split("/").map((part) => encodeURIComponent(decodeURIComponent(part))).join("/");
    }
    catch {
        return path;
    }
}
async function listed() {
    const res = await fetch(LIST, { cache: "no-store", credentials: "same-origin", redirect: "error" });
    if (!res.ok)
        throw new Error("nothing is kept here");
    return res.json();
}
async function stores() {
    return (await caches.keys()).filter((name) => name.startsWith(STORE));
}
/** Two tabs of the home don't store or drop at once. */
const alone = (run) => navigator.locks.request("webapps-kept", run);
/** The list kept here, or none: it is stored last, so one that is there is whole. */
export async function kept() {
    for (const name of await stores()) {
        const list = await (await caches.open(name)).match(LIST);
        if (list)
            return list.json();
    }
    return undefined;
}
/** Stores what is listed here, unless it is there already. Returns its build. */
export function store() {
    return alone(async () => {
        const list = await listed();
        const name = STORE + list.build;
        if (!(await caches.has(name)) || !(await (await caches.open(name)).match(LIST))) {
            await caches.delete(name); // begun before, and not finished
            const cache = await caches.open(name);
            try {
                const left = Object.entries(list.files);
                const take = async () => {
                    for (let next = left.pop(); next; next = left.pop()) {
                        // The worker of the build before answers for this page too: a file it has stored is none of this build.
                        const res = await fetch(next[1], { cache: "no-store", credentials: "same-origin", redirect: "error", headers: { [STORING]: "1" } });
                        if (res.status !== 200)
                            throw new Error(next[1] + ": " + res.status);
                        await cache.put(plain(next[0]), res);
                    }
                };
                await Promise.all(Array.from({ length: 6 }, take));
                if ((await listed()).build !== list.build)
                    throw new Error("it changed meanwhile");
                await cache.put(LIST, new Response(JSON.stringify(list), { headers: { "Content-Type": "application/json" } }));
            }
            catch (err) {
                await caches.delete(name);
                throw err;
            }
        }
        for (const old of await stores())
            if (old !== name)
                await caches.delete(old);
        // At an address of the page host, its worker answers with what is stored here.
        if (!navigator.serviceWorker.controller?.scriptURL.startsWith(location.origin + "/sw-")) {
            await navigator.serviceWorker.register(WORKER, { scope: "/" });
        }
        return list.build;
    });
}
/** Drops what is kept here, and the worker that answered with it. */
export function drop() {
    return alone(async () => {
        for (const name of await stores())
            await caches.delete(name);
        const worker = await navigator.serviceWorker.getRegistration("/");
        if (worker?.active?.scriptURL === location.origin + WORKER)
            await worker.unregister();
    });
}
// At an app's address, in the home's frame. The messages say only which build is there, so any page may read them.
if (typeof location !== "undefined" && location.pathname === "/.webapps/keeping" && parent !== window) {
    // nosemgrep: javascript.browser.security.wildcard-postmessage-configuration.wildcard-postmessage-configuration
    parent.postMessage("webapps:keeping", "*");
    // nosemgrep: javascript.browser.security.wildcard-postmessage-configuration.wildcard-postmessage-configuration
    store().then((build) => parent.postMessage("webapps:kept " + build, "*"), () => parent.postMessage("webapps:kept ", "*"));
}
