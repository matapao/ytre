// The worker at the address of an app a device keeps, and at the device's home. The computer answers first. Only when it
// can't be reached, or takes too long to, does the worker answer with the file stored here (keeping.ts), and never for
// anything else: not the API, nor an answer that says no.
// It runs as a classic script, which is what every browser here can run as a worker. At an address of the page host, whose
// worker has to be its own, that one (internal/pagehost/worker.js) has this script in it and answers with it.

const scope = self as unknown as ServiceWorkerGlobalScope;
const STORED = "webapps-kept-";
const LISTED = "/.webapps/keep";
const DROP = "/.webapps/drop";
const STORING = "X-WebApps-Keep"; // on what keeping.ts asks for, which only the computer answers
/** How long the computer has to begin its answer. */
const PATIENCE = 3000;
/** For how long after the computer was found away the stored files are answered without waiting: a page's come together. */
const LULL = 10_000;
let away = 0;
/** The pages that came from the computer, known for as long as the browser keeps this worker running. Their files wait
 *  for it too, however long it takes: one stored here may be of another build. */
const fromComputer = new Set<string>();

/** One spelling of a path, however its page escaped it. */
function plain(path: string): string {
  try {
    return path.split("/").map((part) => encodeURIComponent(decodeURIComponent(part))).join("/");
  } catch {
    return path;
  }
}

async function stored(path: string): Promise<Response | undefined> {
  for (const name of await caches.keys()) {
    if (!name.startsWith(STORED)) continue;
    const cache = await caches.open(name);
    if (!(await cache.match(LISTED))) continue; // not whole yet
    const found = await cache.match(plain(path), { ignoreVary: true });
    if (found) return found;
  }
  return undefined;
}

/** The part of a file asked for: a browser may play sound and video only from an answer in parts. */
async function part(file: Response, range: string | null): Promise<Response> {
  const asked = /^bytes=(\d+)-(\d*)$/.exec(range ?? "");
  if (!asked) return file;
  const all = await file.blob();
  const first = Number(asked[1]);
  const last = Math.min(asked[2] ? Number(asked[2]) : all.size - 1, all.size - 1);
  const headers = new Headers(file.headers);
  if (first > last) {
    headers.set("Content-Range", `bytes */${all.size}`);
    return new Response(null, { status: 416, headers });
  }
  headers.set("Content-Range", `bytes ${first}-${last}/${all.size}`);
  headers.set("Content-Length", String(last - first + 1));
  return new Response(all.slice(first, last + 1), { status: 206, headers });
}

/** What the computer answers, or nothing when it is away: a gateway between it and the device says so, or it does as it stops. */
function own<T extends { status: number }>(network: Promise<T>): Promise<T | undefined> {
  return network.then((res) => (res.status >= 502 && res.status <= 504 ? undefined : res), () => undefined);
}

/** The same, or nothing when it takes too long to begin. */
function soon<T extends { status: number }>(network: Promise<T>): Promise<T | undefined> {
  return Promise.race([own(network), new Promise<undefined>((late) => setTimeout(() => late(undefined), PATIENCE))]);
}

/** What answers path: ask is the computer. */
async function answer({ request, clientId, resultingClientId }: FetchEvent, path: string, ask: () => Promise<Response>): Promise<Response> {
  const looking = stored(path);
  const range = request.headers.get("Range");
  const page = request.mode === "navigate";
  const waits = fromComputer.has(clientId);
  if (!page && !waits && Date.now() < away) {
    const file = await looking;
    if (file) return part(file, range);
  }
  const network = ask();
  const reached = waits ? own(network) : soon(network);
  const file = await looking;
  if (file) {
    if (!(await reached)) {
      away = Date.now() + LULL;
      return part(file, range);
    }
    away = 0;
  }
  if (resultingClientId) fromComputer.add(resultingClientId);
  return network;
}

async function forget(): Promise<void> {
  for (const name of await caches.keys()) if (name.startsWith(STORED)) await caches.delete(name);
}

/** Drops all that is kept here. Any page can open this address, so what the computer still lists here stays, and the
 *  answer is the computer's own to it, which has nothing to drop. */
async function drop(list: Promise<{ status: number }>): Promise<Response> {
  if ((await soon(list))?.status === 200) return new Response(null, { status: 204 });
  await forget();
  return new Response('<!doctype html><script>parent.postMessage("webapps:dropped", "*")</script>',
    { headers: { "Content-Type": "text/html; charset=utf-8" } });
}

/** Whether what is asked for may be answered from here: a page or a file, never the API. */
function storable(request: Request, path: string): boolean {
  return request.method === "GET" && !request.headers.has("Authorization") && !request.headers.has(STORING) &&
    (path === "/" || /^\/(apps|shell\/js|\.webapps\/icon)\//.test(path) || /^\/shell\/[^/]+\.\w+$|^\/\.webapps\/\w+\.js$/.test(path));
}

if (scope.location.pathname === "/.webapps/keep.js") {
  scope.addEventListener("install", () => void scope.skipWaiting());
  scope.addEventListener("fetch", (event) => {
    const { request } = event;
    const { origin, pathname } = new URL(request.url);
    if (origin !== scope.location.origin) return;
    if (pathname === DROP && request.method === "GET") {
      event.respondWith(drop(fetch(LISTED, { cache: "no-store", redirect: "error" })).then(async (res) => {
        if (res.status === 200) await scope.registration.unregister();
        return res;
      }));
    } else if (storable(request, pathname)) event.respondWith(answer(event, pathname, () => fetch(request)));
  });
}
