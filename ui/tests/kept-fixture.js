// A device's home while the computer is away, from a list the device keeps. Loaded in place of the page's own module. Run
// through interface.mjs.
import { checkFrames } from "/frames.js";
const { w } = await import("/shell/js/words.js");
const query = (selector) => document.querySelector(selector);
function check(ok, why) {
  if (!ok) throw new Error(why);
  checkFrames();
}
const nextTask = () => new Promise((done) => {
  const { port1, port2 } = new MessageChannel();
  port1.onmessage = () => { port1.close(); port2.close(); done(); };
  port2.postMessage(1);
});
// What the device keeps is stored and read in the browser's own time. The page stays busy until then, or its virtual clock would run out.
async function until(condition, why) {
  for (let i = 0; i < 100_000; i++) {
    if (condition()) return check(true);
    await nextTask();
  }
  throw new Error(why);
}

let asked = 0;
window.fetch = async (path) => {
  check(path === "/shell/seat", "the kept home asked for " + path);
  asked++;
  return new Response("", { status: 503 }); // a gateway, for a computer that is away
};

async function keptHome() {
  const list = { build: "1", apps: [{ id: "a", name: "Atlas", page: location.origin + "/frame?a" }, { id: "b", name: "Birch", page: location.origin + "/frame?b" }] };
  let stored;
  void caches.open("webapps-kept-1").then((cache) => cache.put("/.webapps/keep", Response.json(list))).then(() => { stored = true; });
  await until(() => stored, "the test couldn't store the list");
  await import("/shell/js/kept.js");
  await until(() => query("#kept-apps a"), "no app that is kept");
  check([...document.querySelectorAll("#kept-apps .app-name")].map((name) => name.textContent).join() === "Atlas,Birch", "other apps than those kept");
  check(query("#kept-title").textContent === w("keptTitle"), "it doesn't say that the computer is away");
  const seen = () => document.dispatchEvent(new Event("visibilitychange"));
  seen();
  check(asked === 1, "it doesn't look for the computer when the person returns to it");
  query("#kept-apps a").click();
  await until(() => query("#kept-app .app-frame"), "a kept app didn't open");
  const opened = (app) => query(".app-frame").src === app.page && query("#kept-name").textContent === app.name &&
    query(".app-frame").getClientRects().length && !query("#kept-home").getClientRects().length;
  check(opened(list.apps[0]), "another app opened, or it is out of sight");
  seen();
  check(asked === 1, "it looks for the computer while an app is open, which would close the app");
  location.hash = "app=b";
  await until(() => query(".app-frame").src === list.apps[1].page, "the next app didn't open");
  check(opened(list.apps[1]) && document.querySelectorAll("iframe").length === 1, "the app before stayed");
  query("#kept-back").click();
  await until(() => !query("iframe"), "no way back to the kept apps");
  check(query("#kept-home").getClientRects().length && asked === 2, "the kept home isn't shown, or doesn't look for the computer again");
}

const result = document.createElement("pre");
result.id = "result";
try {
  await keptHome();
  result.textContent = "passed";
} catch (error) {
  result.textContent = String(error.stack || error);
}
document.body.replaceChildren(result);
