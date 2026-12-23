import assert from "node:assert/strict";
import test from "node:test";

// As much of a page as the install button needs.
class Element extends EventTarget {
  hidden = false;
  dataset = {};
  children = [];
  setAttribute(name, value) { this[name] = value === "" ? true : value; }
  append(...parts) { this.children.push(...parts); }
}
const store = new Map(), byId = new Map(), page = new EventTarget();
const storage = { getItem: (k) => store.get(k) ?? null, setItem: (k, v) => store.set(k, v), removeItem: (k) => store.delete(k) };
Object.assign(globalThis, {
  Node: Element,
  HTMLElement: Element,
  location: new URL("http://127.0.0.1:4721/"),
  localStorage: storage,
  sessionStorage: storage,
  matchMedia: () => ({ matches: true }),
  addEventListener: page.addEventListener.bind(page),
  document: {
    createElement: () => new Element(),
    getElementById: (id) => byId.get(id) ?? byId.set(id, new Element()).get(id),
    querySelector: () => null,
  },
});

// The shell, with the window's one pairing.
let asked = [], made = 0, held = "";
globalThis.fetch = async (path, { body }) => {
  if (path === "/shell/launch") return Response.json({ token: "t0k3n", installs: true });
  const { op, window } = JSON.parse(body);
  asked.push(window ? op + " window" : op);
  if (op === "start" && window) held = "";
  if (op === "poll") return Response.json({ ticket: "t", browser: held = "key-" + ++made });
  return Response.json(op === "start" ? { code: "12345678", pending: "p" } : { ok: true });
};
const { redeemLaunch } = await import("../../internal/shell/page/js/api.js");
const { nameChosen, setupInstall } = await import("../../internal/shell/page/js/install.js");
const remembered = () => store.get("webapps-shell-browser");

const answered = async (outcome) => {
  const event = new Event("beforeinstallprompt");
  // The browser opens the installed app and tells this page of it, in its own time.
  event.prompt = async () => {
    if (outcome === "accepted") page.dispatchEvent(new Event("appinstalled"));
    return { outcome };
  };
  page.dispatchEvent(event);
  byId.get("install").children.flatMap((c) => c.children).find((c) => c.class === "button primary").dispatchEvent(new Event("click"));
  for (let i = 0; i < 20; i++) await new Promise(setImmediate);
};

test("the window pairs once for the app installed from it, and ends that pairing if it wasn't installed", async () => {
  await redeemLaunch("ticket");
  setupInstall();
  nameChosen();
  assert.deepEqual(asked, []);

  await answered("dismissed");
  assert.deepEqual(asked, ["start", "approve window", "poll", "start window"]);
  assert.equal(held, "");
  assert.equal(remembered(), undefined);

  asked = [];
  await answered("accepted");
  assert.deepEqual(asked, ["start", "approve window", "poll"], "it paired anew while the app signs in");
  assert.equal(remembered(), held);
});
