// A computer that runs the shell and nothing else, as its setup page, its own screen and a device that manages it show
// it. Loaded in place of the page's own module. Run through interface.mjs.
import { computer } from "/computer.js";
const [locale, role] = location.search.slice(1).split("&");
Object.defineProperty(navigator, "languages", { value: [locale] });
const { w, product } = await import("/shell/js/words.js");
const query = (selector) => document.querySelector(selector);
const queryAll = (selector) => [...document.querySelectorAll(selector)];
const json = (x, status = 200) => Response.json(x, { status });
function check(ok, why) {
  if (!ok) throw new Error(why);
}
const nextTask = () => new Promise((done) => {
  const { port1, port2 } = new MessageChannel();
  port1.onmessage = () => { port1.close(); port2.close(); done(); };
  port2.postMessage(1);
});
let answering = 0; // what the computer takes its time to answer isn't counted: a password is stretched on purpose
async function until(condition, why) {
  for (let i = 0; i < 400; i += answering ? 0 : 1) {
    if (condition()) return;
    await nextTask();
  }
  throw new Error(why);
}

// What looks again after a while does so when the check says, never by the clock.
// The parts of the page have a timer each, and only the network's looks.
const waiting = new Map();
const wait = (fn) => { const id = -1 - waiting.size; waiting.set(id, fn); return id; };
const again = () => [...waiting].findLast(([, fn]) => fn && String(fn).includes("look()"));
const { setTimeout: later, clearTimeout: never, setInterval: each } = window;
window.setTimeout = (fn, delay, ...args) => delay === 3000 ? wait(fn) : later(fn, delay === 500 ? 0 : delay, ...args); // no other tab has a token
window.clearTimeout = (id) => id < 0 ? waiting.set(id, null) : never(id);
window.setInterval = (fn, delay, ...args) => delay === 3000 ? wait(fn) : each(fn, delay, ...args);
const look = () => {
  const [id, next] = again() || [];
  check(next, "nothing looks again");
  if (role !== "host") waiting.set(id, null);
  next();
};

let there = await computer();
let state = {
  step: "setup", key: there.key, hotspot: "Box 1A2B", radio: true, cable: false, chats: true, address: "box.local", country: "NO",
  countries: ["GB", "NO"], near: [{ name: "Hjemme", signal: 80, security: "wpa2" }, { name: 'Kafé <b>"', signal: 40 }],
};
const password = "my-own-password";
const sent = [];
const requests = [];
const manage = role === "manage";
window.fetch = (path, init) => {
  answering++;
  return answer(path, init).finally(() => answering--);
};
async function answer(path, { method = "GET", body } = {}) {
  requests.push(method + " " + path);
  const got = body ? JSON.parse(body) : null;
  switch (String(path).split("?")[0]) {
    case "/setup/state": return json(state);
    case "/setup": {
      const choice = await there.open(got);
      sent.push(choice);
      if (choice.password === "refused-password") return json({ error: "refused" }, 400);
      state = { ...state, joining: choice.wifi || state.hotspot };
      return new Response(null, { status: 202 });
    }
    case "/setup/claim":
      if (state.busy) return json({ error: "refused" }, 409);
      try {
        await there.open(got, password);
      } catch {
        return json({ error: "no" }, 403);
      }
      return json(await there.answer(got, { link: "https://box.local:1/pair#code", root: btoa("certificate") }, password));
    case "/shell/setup":
      if (method === "PUT") {
        sent.push(got);
        if (got.wifi === "Hjemme" && manage) return json({ error: "refused" }, 409);
        state = { ...state, joining: got.wifi };
        return new Response(null, { status: 202 });
      }
      return json({ ...state, password, joinCode: state.step === "setup" ? "WIFI:T:WPA;S:ytre;P:test;;" : undefined });
    case "/shell/seat": return manage ? json({ seat: "device", token: "fixture", edit: true, manage: true })
      : role === "site" ? json({}, 404) : new Response(null, { status: 204, headers: { "X-WebApps-Profile": "0123456789abcdef0123456789abcdef" } });
    case "/shell/launch": return json({ token: "fixture" });
    case "/shell/public": return role === "site" ? json({ name: "Site", apps: [],
      installers: [{ system: "raspberrypi", arch: "arm64", url: "https://example.invalid/card.img.xz", version: "1.0.0" }] }) : json({}, 404);
    case "/shell/name": return json({ name: "Box", named: true });
    case "/shell/apps":
    case "/shell/apps?status": return json({ apps: [{ id: "a", installation: "i", build: "b", name: "Notes", url: "/frame" }], ...(manage ? { edit: true } : { parts: { creator: false, agents: [] } }) });
    case "/shell/runtimes": return json({ runtimes: [{ runtime: "codex", name: "Codex", installed: false, signedIn: false }] });
    case "/shell/remote/events": return new Response(new ReadableStream({ start(c) {
      c.enqueue(new TextEncoder().encode("data: " + JSON.stringify({ direct: true, directTLS: true, joined: true, on: true, connected: true, ai: true, apps: [],
        devices: [{ id: "d", label: "Phone", direct: true, all: true, edit: true, manage: true, approved: true, revision: 1 }], assistants: [] }) + "\n\n"));
    } }));
    case "/shell/connectors": return json({ apps: [], connectors: [] });
    case "/boxes": return json([]);
    default: return json({});
  }
}

const pick = (name) => queryAll(".setup-network").find((l) => l.textContent.includes(name))?.querySelector("input").click();
const fill = (selector, value) => { query(selector).value = value; query(selector).dispatchEvent(new Event("input")); };
const button = (key) => queryAll("button").find((b) => b.textContent === w(key) && b.getClientRects().length);

async function setupPage() {
  await import("/shell/js/setup-page.js");
  await until(() => query(".setup-form"), "no form");
  check(query("h1").textContent === w("setupTitle", product), "wrong heading");
  check(queryAll(".setup-network").length === 4 && !query(".setup-network b"), "a network's name was read as markup");
  check(query("#setup-country").value === "NO", "the country of the time zone isn't chosen");
  check(/^[2-9a-z]{4}(-[2-9a-z]{4}){2}$/.test(query("#setup-password").value), "no password of its own");
  check(!query("#setup-chats").checked, "AI chats let in unasked");

  pick("Hjemme");
  check(!query("#setup-key").closest("p").hidden && query("#setup-key").required, "the network's password isn't asked for");
  pick("Kafé");
  check(query("#setup-key").closest("p").hidden, "an open network has a password");
  pick(w("setupOther"));
  check(!query("#setup-other").closest("p").hidden && query("#setup-other").required, "a network that isn't seen has no name");
  check(!query("form").checkValidity(), "sent without a name");

  pick("Hjemme");
  fill("#setup-key", "passordet på ruteren");
  check(!query("form").checkValidity() && query("#setup-key").validationMessage === w("setupSigns"), "a password that can't be isn't told");
  fill("#setup-key", "router password");
  fill("#setup-password", "refused-password");
  button("setupNext").click();
  check(query(".setup-steps strong")?.textContent === "http://box.local" && !sent.length, "the next steps come too late");
  button("setupJoin").click();
  await until(() => query(".error-line:not([hidden])")?.textContent === w("setupCheck"), "a choice it doesn't take isn't told");
  button("setupBack").click();
  pick("Hjemme");
  fill("#setup-key", "router password");
  fill("#setup-password", password);
  query("#setup-chats").click();
  button("setupNext").click();
  button("setupJoin").click();
  await until(() => query('[role="status"]')?.textContent === w("setupJoining", "Hjemme"), "it doesn't say that it joins");
  const got = sent.at(-1);
  check(got.wifi === "Hjemme" && got.key === "router password" && got.password === password && got.chats && !got.alone && got.country === "NO" && got.zone && Math.abs(got.now - Date.now() / 1000) < 60, "not what was chosen");
  check(query(".setup-steps"), "the next steps are gone while it joins");

  state = { ...state, joining: undefined, problem: "password", tried: "Hjemme" };
  look();
  await until(() => query(".error-line:not([hidden])")?.textContent === w("setupWrongPassword", "Hjemme"), "a wrong password isn't told");
  check(query(".setup-network input:checked")?.value === "wHjemme", "the network that was tried isn't chosen");

  fill("#setup-key", "another try");
  look();
  await nextTask();
  check(query("#setup-key").value === "another try", "what was typed is gone as it looks again");
  state = { ...state, step: "claim", problem: undefined, busy: true };
  await until(again, "it doesn't look again");
  look();
  await until(() => query("#claim-password"), "no one can manage it");
  fill("#claim-password", password);
  button("setupOpen").click();
  await until(() => query(".error-line:not([hidden])")?.textContent === w("setupClaimFailed"), "a refusal isn't told");
  state.busy = false;
  // The computer has started again, with another key.
  there = await computer();
  state.key = there.key;
  await until(again, "it doesn't look again");
  look();
  await until(again, "it doesn't look again");
  fill("#claim-password", "not it");
  button("setupOpen").click();
  await until(() => query(".error-line:not([hidden])")?.textContent === w("setupClaimWrong"), "a wrong password isn't told");
  fill("#claim-password", password);
  button("setupOpen").click();
  await until(() => query("a.button"), "no way in");
  check(query("a.button").href === "https://box.local:1/pair#code" && button("directDownload"), "the certificate or the link is missing");
  check(!requests.some((r) => r.includes(password)) && !document.cookie, "a password left the page open");
}

async function ownScreen() {
  history.replaceState(null, "", "#launch=ticket");
  await import("/shell/js/shell.js");
  await until(() => query(".setup-screen .setup-form"), "its own screen doesn't set it up");
  check(query(".setup-scan img") && query(".setup-scan").textContent.includes(password), "no code to scan, or no password");
  check(query("#setup-password").value === password, "another password than the one shown");
  const form = query(".setup-form");
  pick("Hjemme");
  look();
  await nextTask();
  check(query(".setup-form") === form && query(".setup-network input:checked"), "what was chosen is gone as it looks again");
  fill("#setup-key", "router password");
  button("setupNext").click();
  await until(() => query(".setup-screen [role=status]")?.textContent === w("setupJoining", "Hjemme"), "it doesn't say that it joins");
  check(sent[0].key === "router password" && sent[0].password === password, "not what was chosen");
}

async function managing() {
  state = { ...state, step: "done", wifi: "Hjemme" };
  await import("/shell/js/shell.js");
  await until(() => query("#to-add") && query("#app-grid .app-tile"), "no web apps");
  check(!query("#to-make") && !query("#to-settings").hidden, "Creator is offered, or the settings aren't");
  location.hash = "#settings";
  await until(() => button("networkChange"), "no network in the settings");
  check(query("#network").textContent.includes(w("networkOn", "Hjemme")), "the network isn't named");
  check(!query("#parts").getClientRects().length, "the computer's agent runtimes are offered");
  check(!queryAll("#settings-pages a").some((a) => a.hash === "#settings=connectors"), "connectors are offered");
  check(!requests.some((r) => r.includes("/shell/connectors") || r.includes("/shell/runtimes")), "it asks for what isn't its own");
  location.hash = "#settings=connectors";
  await until(() => !query("#network-block").closest("section").hidden, "connectors open by their address");
  location.hash = "#settings=devices";
  await until(() => query("#remote-devices li")?.textContent.includes(w("deviceManages")), "it isn't said who manages");
  check(query("#remote-direct-row").hidden && !query('#remote-menu [data-key="direct"]'), "it can cut its own way there");
  check(!queryAll("#remote-devices button").some((b) => b.textContent === w("changeApps")), "a device that manages has web apps to choose");
  query("#remote-add").click();
  check(query("#device-dialog .scope") && !query('#device-dialog input[value="guest"]'), "a saved View is offered");
  query("#device-dialog .dialog-actions button").click();

  location.hash = "#settings";
  button("networkChange").click();
  check(query(".setup-dialog form") && !query(".setup-dialog #setup-country"), "the country is asked for again");
  pick("Hjemme");
  fill("#setup-key", "router password");
  query(".setup-dialog form button").click();
  await until(() => query(".setup-dialog .error-line:not([hidden])")?.textContent === w("setupFailed", "Hjemme"), "a refusal isn't told");
  sent.length = 0;
  pick("Kafé");
  query(".setup-dialog form button").click();
  await until(() => query("#network").textContent.includes(w("setupJoining", 'Kafé <b>"')), "it doesn't say that it joins");
  check(!query(".setup-dialog[open]"), "the choice is still open");
  check(sent[0].password === "" && sent[0].country === "", "the password or the country was changed unasked");
  state = { ...state, joining: undefined, wifi: 'Kafé <b>"' };
  look();
  await until(() => query("#network").textContent.includes(w("networkOn", 'Kafé <b>"')), "the network it joined isn't shown");
}

/** The card among the downloads of a public home. */
async function site() {
  await import("/shell/js/shell.js");
  await until(() => query("#dock button"), "no download");
  query("#dock button").click();
  check(query("#add-sheet[open] #card-download")?.href === "https://example.invalid/card.img.xz", "no file to download");
  check(queryAll("#add-sheet li").length === 3 && query("#add-sheet").textContent.includes(w("cardMark")), "the steps or the trademark are missing");
}

const result = document.createElement("pre");
result.id = "result";
try {
  await ({ setup: setupPage, host: ownScreen, manage: managing, site })[role]();
  result.textContent = "passed";
} catch (error) {
  result.textContent = error.stack ?? String(error);
}
document.body.append(result);
