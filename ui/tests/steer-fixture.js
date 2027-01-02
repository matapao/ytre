// Two fresh public homes, a screen's and a phone's, each with the other as the page has it (pair.js). Only the names they
// meet by and the public catalogue are simulated.
import { names } from "/names-fixture.js";
import { meet, pairing } from "/shell/js/pair.js";
import { qrImage } from "/shell/js/qr.js";

function publicControls({ query, check }) {
  let element = null;
  const changed = next => {
    element = next;
    document.dispatchEvent(new Event("fullscreenchange"));
  };
  Object.defineProperties(document, {
    fullscreenEnabled: { value: true },
    fullscreenElement: { get: () => element },
    exitFullscreen: { value: () => changed(null) },
  });
  document.documentElement.requestFullscreen = () => changed(document.documentElement);
  return () => {
    const toggle = query("#to-fullscreen");
    const enter = toggle.getAttribute("aria-label");
    toggle.click();
    check(enter && toggle.getAttribute("aria-label") !== enter && query("#stage .stage-edge"), "no way home in fullscreen");
    toggle.click();
    check(!element && !query("#stage .stage-edge"), "could not exit fullscreen");
    toggle.click();
    changed(null); // Escape or a browser gesture.
    check(toggle.getAttribute("aria-label") === enter && !query("#stage .stage-edge"), "stale fullscreen state");
    document.documentElement.requestFullscreen = () => { throw new Error("blocked"); };
    toggle.click();
    check(query("#add-sheet[open] .sheet-lead"), "missing manual fullscreen help");
    query("#add-sheet .sheet-done").click();
  };
}

/** Stands in for the films, which not every browser under test can play: each one's address and element, whether it plays,
 *  and where it is. */
function filmed() {
  const films = [], of = (el) => films.find((film) => film.el === el);
  Object.defineProperties(HTMLMediaElement.prototype, {
    src: { set(url) { films.push({ url, el: this, plays: false, at: 0 }); } },
    play: { async value() { of(this).plays = true; of(this).at ||= 1; } },
    pause: { value() { of(this).plays = false; } },
    paused: { get() { return !of(this).plays; } },
    readyState: { get() { return of(this).ready ?? 0; } },
    currentTime: { get() { return of(this).at; }, set(at) { of(this).at = at; } },
  });
  return films;
}

export async function exerciseSteering(phone, { query, check, nextTask, afterReading, browser }) {
  // Sealing takes the browser's own time. Nothing is given up while it is under way.
  let sealing = 0, seal = "";
  for (const what of ["importKey", "encrypt", "decrypt"]) {
    const real = crypto.subtle[what].bind(crypto.subtle);
    crypto.subtle[what] = (...args) => {
      sealing++;
      return real(...args).finally(() => { sealing--; });
    };
  }
  async function until(is, why) {
    for (let idle = 0; idle < 100; idle += sealing ? 0 : 1) {
      if (is()) return check(true);
      await nextTask();
    }
    throw new Error(why);
  }
  // The key of a screen's picture is nowhere but in the picture.
  const random = crypto.getRandomValues.bind(crypto);
  crypto.getRandomValues = (bytes) => {
    if (random(bytes).length === 32) seal = btoa(String.fromCharCode(...bytes)).replaceAll("+", "-").replaceAll("/", "_").replace("=", "");
    return bytes;
  };
  const server = names();
  window.WebSocket = server.WebSocket;
  const invited = () => server.sockets.flatMap(ws => ws.asked).filter(a => a.do === "invite" && !a.off).at(-1);
  const app = { id: "a", name: "Atlas", url: "https://a.example/apps/a/" };
  const other = { id: "b", name: "Birch", url: "https://b.example/apps/b/" };
  const picture = "data:image/svg+xml,<svg xmlns='http://www.w3.org/2000/svg' width='8' height='8'/>";
  const all = selector => [...document.querySelectorAll(selector)];
  const alone = app.url + "film.mp4", said = "Maps of <b>places</b>.";
  const home = { id: "", url: "" };
  const unexpected = [];
  const mobile = location.search.endsWith("&mobile");
  const store = location.search.endsWith("&store");
  const installed = location.search.endsWith("&installed");
  if (installed) Object.defineProperty(navigator, "standalone", { value: true }); // as from a home screen
  if (mobile) Object.defineProperty(navigator, "userAgent", { value: "Android Mobile" });
  const link = () => `${location.origin}/?steer#webapps.join=${invited().at}:${invited().invite}:${seal}`;
  // The screen that the phone scanned: what it asked its person, and what the phone asked of it.
  const asked = [];
  const phones = [];
  let screen, digits, decide, shown = home;
  if (phone) {
    screen = pairing({ picture() {}, status: (n) => phones.push(n), update: () => shown, receive: data => asked.push(data),
      confirm(...args) { [digits, decide] = args; return () => {}; } });
    screen.show(true);
    await until(() => invited(), "no picture to scan");
    history.replaceState(null, "", link());
  } else history.replaceState(null, "", "/");
  // This public tab has no peer with a token. A phone tells its tabs apart by one.
  const tabs = [];
  window.BroadcastChannel = class {
    told = 0;
    constructor(name) {
      if (!phone || name !== "webapps.steer") throw new TypeError("no channel " + name);
      tabs.push(this);
    }
    postMessage() { this.told++; }
  };
  window.fetch = async (path, { method = "GET" } = {}) => {
    if (method === "GET" && path === "/shell/seat") return new Response(null, { status: 404 });
    if (method === "GET" && path === "/shell/public") return Response.json({
      apps: [{ ...app, icon: picture, description: said, shots: ["data:image/png,none", picture, picture + "#2"], video: alone, parts: { controller: 3, others: 6 }, people: 4, controller: picture + "#3", phone: picture + "#4" }, other], installers: [
        { system: "macos", arch: "universal", url: location.origin + "/ytre.dmg", version: "0.1.5", signing: "notarized" },
        { system: "linux", arch: "amd64", url: location.origin + "/ytre-linux-amd64.run", signing: "unsigned" },
        { system: "linux", arch: "arm64", url: location.origin + "/ytre-linux-arm64.run", signing: "unsigned" },
        ...(store ? [
          { system: "windows", url: "https://store.example/app", version: "1.0.0" },
          { system: "windows", arch: "x64", url: location.origin + "/ytre-windows-x64-setup.exe", version: "1.1.0", signing: "unsigned" },
          { system: "windows", arch: "arm64", url: location.origin + "/ytre-windows-arm64-setup.exe", version: "1.1.0", signing: "unsigned" },
        ] : [{ system: "windows" }]),
      ],
    });
    unexpected.push(path);
    return new Response(null, { status: 404 });
  };

  if (store) {
    const asks = window.matchMedia.bind(window);
    window.matchMedia = (what) => what.includes("reduced-motion") ? { matches: true } : asks(what);
  }
  const tools = !phone && publicControls({ query, check }), films = filmed();
  await import("/shell/js/shell.js");
  await until(() => query("#app-grid a"), "public home did not load");
  check(!query("#to-make, #to-add, #to-preview") && query("#to-settings").hidden, "private controls on public home");
  check(!query("#to-mcp, .mcp-guide"), "public home offered MCP setup");
  const language = query("#to-language");
  if (phone) check(!query(".see-app, .story, #to-language"), "more than the tiles on a phone that steers");
  else {
    check(language.textContent === (mobile ? "English" : "Norsk") && language.lang === (mobile ? "en" : "nb"), "the other language isn't offered in its own");
    check(films.every((film) => !film.plays) && !document.getAnimations().some((a) => a.effect.getTiming().iterations === Infinity), "something moves before anyone asks for it");
  }
  if (!phone && !installed) {
    const said = all(".story li").map((li) => [...li.querySelectorAll("h3, p")].map((el) => el.textContent).join(" ")), wifi = "Wi\u2011Fi";
    const starts = mobile ? ["Bruk den her. Se Atlas i bruk Trykk på en web app", "Telefon som kontroller. Se Atlas i bruk Åpne denne siden på en TV", `Eldre telefoner De kan også være kontrollere. De trenger ${wifi}`,
      "Sammen med andre. Se Atlas i bruk De skanner koden", "Delt skjerm På en større skjerm", "På egen datamaskin Åpne denne siden der"]
      : ["Use it here. See Atlas in use Press a web app", "Phone as controller. See Atlas in use Scan the code here", `Older phones They can be controllers too. They need ${wifi}`,
        "With others. See Atlas in use They scan the code", "Split screen Share one screen", "On your own computer Download ytre"];
    check(said.length === starts.length && starts.every((start, n) => said[n].startsWith(start)), "the ways to use the apps are others, or in another order: " + said);
    check(query("#home-nav").firstElementChild === language, "the other language isn't first of the buttons");
    check(all("nav").every((nav, n, navs) => navs.every((other) => other === nav || !nav.getClientRects().length || !other.getClientRects().length || (other.getAttribute("aria-label") ?? "") !== (nav.getAttribute("aria-label") ?? ""))), "two parts of the page lead somewhere, and nothing says which is which");
  }
  /** What is done, and then as long as it takes for a card to come or go. Says how long that is. */
  const resting = (act) => {
    const waits = [], later = window.setTimeout;
    window.setTimeout = (fn, ms, ...args) => {
      waits.push(ms);
      fn(...args);
      return 0;
    };
    act();
    window.setTimeout = later;
    return waits.join();
  };
  const over = (el, type, pointerType = "mouse") => el.dispatchEvent(new PointerEvent(type, { pointerType }));
  /** What comes and goes has done so. A dialog tells that it has closed when the browser draws the next frame. */
  const still = async () => {
    for (const a of document.getAnimations()) a.finish();
    await nextTask();
    const shut = query(".see-dialog:not([open])");
    if (shut) await browser(new Promise((done) => shut.addEventListener("close", done, { once: true })));
  };
  /** What is done leads back in the history, as Back does. */
  const back = async (act) => {
    const stepped = new Promise((done) => addEventListener("popstate", done, { once: true }));
    act();
    await browser(stepped);
    await still();
  };
  check(installed ? !query(".app-signs") : query('#app-grid a[data-app="a"] .app-signs').textContent === "1–4" && all(".app-signs .icon").length === 2, "how many can use it together, and that a phone can be its controller");
  await until(() => all(".app-tile .app-art").map((art) => art.classList.contains("has-image")).join() === "true,false", "an app's icon, or its letter without one");
  if (installed) {
    // Its apps, and little else: what the home says of them, and has to download, is for a browser.
    check(!query(".story, .see-app, #dock > *") && !films.length && !all("#home-foot *").some((el) => el.getClientRects().length), "more than the apps on a home that was installed");
    const tools = [...query("#home-nav").children].filter((el) => el.getClientRects().length).map((el) => el.id).join();
    check(tools === "to-split,to-steer,to-more", "other buttons at the top: " + tools);
    check(!resting(() => over(query('#app-grid a[data-app="a"]'), "pointerenter")) && !query(".glance"), "a card for an app there");
    await until(() => !server.sockets.length, "it meets phones before anyone asks for it");
    query("#to-more").click();
    check([...query("#more-pop.open").children].map((el) => el.id).join() === "to-language,privacy-line,terms-line,license-line" && query("#privacy-line").href === "https://example.com/privacy", "what is under More");
    query("#to-steer").click();
    await until(() => invited() && query("#steer-qr").src === qrImage(link()), "no code for a phone by its button");
    check(query("#steer-preview").hidden && !query("#more-pop.open"), "the code is in the corner too");
    location.hash = "app=a";
    await until(() => query("#stage .app-frame")?.src === app.url, "an app didn't open");
    check(query("#stage .stage-edge, #stage .stage-nav"), "no way home from an app");
  } else if (store) {
    const said = [...query("#dock-windows").children].map((e) => e.tagName + " " + [...e.childNodes].map((n) => n.textContent).join(" "));
    check(said[0] === "A Microsoft StoreRecommended 1.0.0" && /^P .*isn't signed.*More info.*Run anyway/.test(said[1]) &&
      said[2] === "A Intel or AMD 1.1.0" && said[3] === "A Arm 1.1.0" && said.length === 4, "the store first, and each version: " + said);
    check(query('#dock-windows a').getAttribute("href") === "https://store.example/app" && !query("#dock-linux p"), "the store's address");
    const here = query("#dock .here > span:not(.icon)")?.textContent;
    check(all("#dock .dock-item > span:not(.icon)").map((b) => b.textContent).join() ===
      [here, ...["Windows", "macOS", "Linux"].filter((name) => name !== here)].filter(Boolean).join(), "order of the systems");
    resting(() => over(query('#app-grid a[data-app="a"]'), "pointerenter"));
    const film = films.find(({ url }) => url === alone);
    check(query(".glance .shots") && !film.plays, "where less is to move, a card's film plays");
    query(".story button").click();
    await still();
    check(film.plays && !query(".glance"), "where less is to move, the film doesn't play when asked to");
    await back(() => query(".see-text .button").click());
  } else if (mobile) {
    check(!query("#dock a[download]") && query("#dock").textContent === "Legg til på Hjem-skjermen", "computer downloads on a phone");
    check(query("#to-split").hidden && query("#to-split").disabled, "split offered on a phone");
    check(!query("#steer-preview, #steer-pop, #to-steer") && !server.sockets.length, "phone offered a QR code");
    location.hash = "split=cols&p=a,b";
    await until(() => all(".app-frame").length === 2, "shared split link stopped working on a phone");
    check(query("#stage webapps-split").shadowRoot.querySelector(".line").title.startsWith("Dra "), "the split has another language than the page");
  } else if (!phone) {
    const mac = query('#dock a[download][href$="/ytre.dmg"]');
    check(mac?.textContent === "macOS" && mac.title.includes("0.1.5") && mac.querySelector(".icon") && mac.offsetWidth &&
      !query("#dock-macos") && all('#dock a[href$=".dmg"]').length === 1, "expected a single direct Mac download");
    const policy = query("#home-foot #privacy-line");
    check(policy?.href === "https://example.com/privacy" && policy.offsetWidth && query("#license-line").offsetWidth,
      "missing privacy policy at the foot of the public home");
    const soon = query("#dock button.soon"), note = query("#dock-windows");
    check(soon?.textContent === "Windows" && soon.querySelector(".icon") && note?.textContent === "Coming soon" &&
      !query("#dock a.soon") && !note.offsetWidth, "Windows should offer no download, and say why only when asked");
    const mouse = (type) => soon.dispatchEvent(new PointerEvent(type, { pointerType: "mouse" }));
    mouse("pointerenter");
    check(note.matches(".open"), "a mouse on Windows did not say it is coming");
    soon.click();
    check(note.matches(".open"), "a click hid what the mouse showed");
    mouse("pointerleave");
    check(!note.matches(".open"), "Windows still says it after the mouse left");
    soon.click();
    check(note.matches(".open"), "choosing Windows did not say it is coming");
    mouse("pointerleave");
    check(!/Notarized|Unsigned|127\.0\.0\.1|localhost|\b(?:MiB|MB)\b/i.test(query("#dock").textContent),
      "unexpected installer metadata or numeric address");
    check(query('#dock button[popovertarget="dock-linux"]')?.textContent === "Linux" &&
      query('#dock-linux [href$="/ytre-linux-amd64.run"][download]')?.textContent === "Intel or AMD" &&
      query('#dock-linux [href$="/ytre-linux-arm64.run"][download]')?.textContent === "Arm", "Linux processor menu");
    // The page follows a film from frame to frame, and each comes when this says: one that is drawn can take long, and the page
    // has only so much time by its clock (interface.mjs).
    const { requestAnimationFrame, cancelAnimationFrame } = window, due = new Map();
    let asked = 0;
    Object.assign(window, { requestAnimationFrame: (fn) => (due.set(++asked, fn), asked), cancelAnimationFrame: (id) => { due.delete(id); } });
    const frame = async () => {
      await nextTask();
      for (const [id, fn] of [...due]) if (due.delete(id)) fn(performance.now());
    };
    // What an app is shows before it is opened: beside its tile for a mouse and the keyboard, and larger from its button.
    const about = query('#app-grid a[data-app="a"]'), plain = query('#app-grid a[data-app="b"]'), see = query("#see-a");
    check(query("#" + about.getAttribute("aria-describedby")).textContent === said + " Alone, or up to 4 together. A phone can be its controller." && !about.title &&
      plain.title === "Birch" && !plain.hasAttribute("aria-describedby"), "what an app is isn't said of its tile");
    check(see.getAttribute("aria-label") === "See Atlas in use" && !query("#see-b"), "the button that shows an app in use");
    const shows = () => getComputedStyle(see).pointerEvents !== "none";
    check(!shows() && getComputedStyle(see).opacity === "0", "that button lies on the app's icon");
    see.focus({ focusVisible: true });
    check(shows(), "the keyboard comes to a button that doesn't show");
    see.blur();
    check(!resting(() => over(about, "pointerenter", "touch")) && !resting(() => over(plain, "pointerenter")) && !query(".glance"), "a card for a finger, or with nothing on it");
    check(resting(() => over(about, "pointerenter")) === "300" && query(".glance p").textContent === said && !query(".glance b"), "a mouse that rests on a tile shows nothing");
    const film = films.find(({ url }) => url === alone), card = query(".glance");
    check(query(".glance .people").textContent === "Alone, or up to 4 together" && !query(".glance figure, .glance button"), "how many it is for, and nothing that looks as if it could be pressed by itself");
    await until(() => query(".glance .shots img.now")?.src === picture, "its first picture that can be shown");
    check(film.el.muted && !film.el.loop && film.plays && !film.el.matches(".now"), "its film doesn't start with the card, without sound");
    film.el.dispatchEvent(new Event("playing"));
    check(film.el.matches(".glance .now"), "its film doesn't show once it plays");
    const box = card.getBoundingClientRect(), under = about.getBoundingClientRect();
    check(query(".glance .controller").getClientRects().length, "the card doesn't say that a phone can be its controller");
    const clear = (at) => at.left >= box.right || at.right <= box.left || at.top >= box.bottom || at.bottom <= box.top;
    check(box.left >= 0 && box.right <= innerWidth && box.top >= 0 && box.bottom <= innerHeight && clear(under), "the card lies over its tile, or outside the window");
    check(all(".app-tile, #home-nav > *").every((el) => clear(el.getBoundingClientRect())) && box.left < plain.getBoundingClientRect().right, "the card lies over the apps or the buttons, or beyond another app");
    // It can be pointed at, and has its first picture again once what it shows is over.
    const clears = window.clearTimeout, later = window.setTimeout;
    let kept;
    window.setTimeout = () => 7;
    window.clearTimeout = (id) => { kept = id === 7; };
    over(about, "pointerleave");
    over(card, "pointerenter");
    Object.assign(window, { setTimeout: later, clearTimeout: clears });
    check(kept, "the card goes before the mouse is there");
    await frame();
    check(film.plays, "the film stopped before its part was over");
    film.at = 3;
    await frame();
    check(query(".glance") === card && !film.plays && !film.el.matches(".now") && query(".glance img.now"), "the card went on to the next part, or stands still on the last picture of its film");
    check(resting(() => over(card, "pointerleave")) === "300" && card.matches(".going"), "the card stayed");
    await still();
    check(!query(".glance"), "the card is still there");
    check(resting(() => about.focus({ focusVisible: true })) === "300" && query(".glance"), "the keyboard shows nothing");
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await still();
    check(!query(".glance") && document.activeElement === about, "Escape doesn't take it away");
    about.blur(); // or its card would come back with the focus, each time something over it closes
    // Each way to use an app opens the larger view at that part of the film, which then waits for more to be asked for.
    const ways = ["Use it here", "Phone as controller", "With others"], sign = () => query(".see-sign"), starts = (at) => film.plays && (at ? film.at === at : film.at <= 1);
    const says = (n) => query(".see-ways [aria-current=step]").textContent === ways[n] && all(".see-says p").filter((p) => getComputedStyle(p).visibility === "visible").map((p) => p.id).join() ===
      query(".see-ways [aria-current=step]").getAttribute("aria-describedby");
    film.ready = 1;
    for (const [n, [from, to]] of [[0, 3], [3, 6], [6, 0]].entries()) {
      film.at = 9;
      all(".story button")[n].click();
      check(query(".see-dialog").contains(film.el) && !film.plays && film.at === from && says(n), "the larger view isn't at part " + n + ", or its film moves with it");
      await still();
      check(starts(from) && sign().getAttribute("aria-label") === "Pause", "the film doesn't start at part " + n);
      sign().click();
      check(!film.plays && sign().getAttribute("aria-label") === "Play" && film.at, "the film can't be stopped");
      sign().click();
      if (to) film.at = to;
      else film.el.dispatchEvent(new Event("ended"));
      await frame();
      check(!film.plays && sign().getAttribute("aria-label") === "See it again" && says(n) && query(".see-dialog").open, "part " + n + " went on into the next, or its words went with it");
      sign().click();
      check(starts(from) && says(n), "part " + n + " can't be seen again");
      all(".see-ways button")[1].click();
      check(starts(3) && says(1), "another part that is pressed isn't the one it goes to");
      await back(() => query(".see-text .button").click());
      check(!query(".see-dialog") && !film.plays && !location.hash, "it doesn't close");
    }
    see.click();
    const larger = query(".see-dialog");
    await still();
    check(larger.open && larger.contains(film.el) && starts(0) && says(0) && query("#see-name").textContent === "Atlas" && query(".see-about p").textContent === said && !query(".see-dialog figure"),
      "the button doesn't show the app in use, with what it is");
    film.el.dispatchEvent(new Event("error"));
    await until(() => all(".see-dialog .shots > *").length === 2 && all(".see-dialog img.now").length === 1, "without its film, its pictures");
    await back(() => history.back());
    check(!query(".see-dialog"), "Back doesn't close it");
    see.click();
    await back(() => query(".see-dialog").click());
    check(!query(".see-dialog"), "a press beside it doesn't close it");
    see.click();
    query(".see-text a").click();
    await still();
    await until(() => query("#stage .app-frame")?.src === app.url && location.hash === "#app=a" && !query(".see-dialog"), "the way into the app doesn't lead there");
    await back(() => history.back());
    await until(() => !query("#home").hidden && !location.hash, "Back doesn't lead home from there");
    Object.assign(window, { requestAnimationFrame, cancelAnimationFrame });
    // Each way is shown by an app whose film has it, and they take turns. One with no such film has nothing to press, and one app
    // can't be beside another.
    const { story } = await import("/shell/js/story.js"), parts = { controller: 3, others: 6, split: 9 }, film2 = (it) => ({ ...it, video: alone, parts });
    for (const [apps, downloads, cards, seen] of [[[film2(other), film2(app)], "here", 6, "Birch,Atlas,Birch,Atlas"], [[other, film2(app)], "there", 6, "Atlas,Atlas,Atlas,Atlas"],
      [[{ ...app, video: alone }, other], "", 5, ""], [[{ ...app, parts }], "here", 5, ""]]) {
      const shown = story(apps, true, downloads);
      check([...shown.querySelectorAll("button .visually-hidden")].map((el) => /See (\w+) in use/.exec(el.textContent)[1]).join() === seen && shown.querySelectorAll("li").length === cards,
        "ways to use an app, with something to see only where there is a film of them");
    }
    const pictured = () => invited() && query("#steer-preview img")?.src === qrImage(link());
    await until(pictured, "missing local QR preview");
    const [cards, dock, code] = [".story", "#dock", "#steer-preview"].map((it) => query(it).getBoundingClientRect());
    check(code.width && dock.width && cards.bottom < dock.top && (cards.right < code.left || cards.bottom < code.top) && dock.right < code.left,
      "the code or the downloads lie over the ways to use the apps, or over each other");
    tools();
    query("#steer-preview").click();
    await until(() => query("#steer-pop.open"), "QR preview did not open");
    check(query("#steer-qr").src === qrImage(link()) && query("#steer-stop"), "missing invitation or stop control");
    async function scan() {
      const heard = [], [, at, by, invite, key] = /=(~(.{16})\..+):(.+):(.+)$/.exec(link());
      const it = { heard, ...meet({ at, screen: by, invite, seal: key }, { said: data => heard.push(data), away() {}, over: () => heard.push("over") }) };
      await until(() => heard.length && query("dialog.pair-card[open]"), "the person was not asked about the phone");
      return it;
    }
    const denied = await scan(), digits = query(".pair-number").textContent;
    check(/^\d{6}$/.test(digits) && denied.heard.length === 1 && denied.heard[0].compare === digits, "missing comparison number");
    denied.tell({ id: app.id });
    for (let i = 0; i < 20; i++) await nextTask();
    check(!location.hash && !query("#steer-qr").hasAttribute("src"), "unapproved command or reusable QR");
    query("#pair-deny").click();
    await until(pictured, "QR did not renew on denial");
    const allowed = await scan();
    query("#pair-allow").click();
    await until(() => allowed.heard.length === 2, "approval did not reach the phone");
    check(denied.heard[1] === "over" && !query("dialog.pair-card") && allowed.heard[1].id === "" && !query(".story").getClientRects().length, "approval did not open the home, or left the phone in pictures there");
    allowed.tell({ id: app.id });
    await until(() => query("#stage .app-frame")?.src === app.url && allowed.heard.at(-1).id === app.id, "the phone did not open an app");
    allowed.tell({ id: "" });
    for (let i = 0; i < 20; i++) await nextTask();
    check(query("#stage .app-frame"), "a second command within a moment was taken");
    afterReading();
    allowed.tell({ id: "" });
    await until(() => !query("#home").hidden && allowed.heard.at(-1).id === "", "the phone did not return home");

    // Pick in reverse catalogue order. Each choice redraws the tiles and the mode bar.
    const order = [other, app];
    const tile = a => query(`#app-grid a[data-app="${a.id}"]`);
    const open = () => query("#mode-bar button.primary");
    check(!query("#to-split").hidden && !query("#to-split").disabled, "split picker unavailable");
    query("#to-split").click();
    check(open().disabled && order.every(a => tile(a).getAttribute("aria-pressed") === "false"), "preselected an app");
    check(query("#mode-bar").getBoundingClientRect().bottom <= tile(app).getBoundingClientRect().top && !resting(() => over(tile(app), "pointerenter")) && !query(".see-app") && !query(".story").getClientRects().length,
      "the chooser lies over the apps to choose from, or something else over the chooser");
    tile(other).click();
    check(open().disabled && tile(other).getAttribute("aria-pressed") === "true", "split allowed one app");
    tile(app).click();
    check(!open().disabled, "split refused two apps");
    open().click();
    const frames = () => all("#stage .slot .app-frame");
    await until(() => frames().length === 2, "missing split frames");
    const original = frames();
    check(order.every((a, i) => original[i].src === a.url), "lost split selection order");
    const menu = (selector) => query("#stage webapps-split").shadowRoot.querySelector(selector), press = (k) => menu(`dialog[open] [data-k="${k}"]`).click();
    menu(".handle").click();
    function split(layout, turned) {
      const now = frames();
      check(menu("dialog").open && now.length === 2 && original.every((frame, i) => now[i] === frame), "the menu closed as it was used, or an app was opened anew");
      check(order.every(a => menu(`[data-k="pane-${a.id}"]`).getAttribute("aria-label").includes(a.name)) &&
        menu('[data-k="turn"]').getAttribute("aria-pressed") === String(turned), "wrong panes in the menu");
      const [first, second] = now.map(frame => frame.closest(".slot")), turn = getComputedStyle(second).transform;
      check(getComputedStyle(first).transform === "none" && turn !== "none" === turned, "wrong pane turned");
      if (turned) {
        const matrix = new DOMMatrixReadOnly(turn);
        check(matrix.a === -1 && matrix.d === -1 && Math.abs(matrix.b) < 1e-6 && Math.abs(matrix.c) < 1e-6, "missing half turn");
      }
      const [a, b] = [first, second].map(slot => slot.getBoundingClientRect());
      check(layout === "cols" ? b.left > a.left && b.top === a.top : b.top > a.top && b.left === a.left, "wrong split axis");
    }
    press("pane-" + app.id);
    split("cols", false);
    press("turn");
    split("cols", true);
    for (const layout of ["rows", "cols"]) {
      press("place-" + layout);
      split(layout, true);
    }
    press("add");
    check(order.every(a => menu(`[data-k="add-${a.id}"]`)) && !menu('[data-k="add-creator"]'), "wrong apps to add");
    press("close");
    press("done");
    check(!menu("dialog").open, "the menu stayed open");
    location.hash = "";
    await until(() => !query("#home").hidden && !frames().length, "did not return to the public home");
  } else {
    await until(() => query(".pair-number"), "phone did not join");
    check(!location.hash, "the invitation remained in the address");
    const publish = (now) => {
      shown = now;
      screen.publish();
    };
    check(query(".pair-number").textContent === digits && query("#app-grid").inert, "phone skipped verification");
    query('#app-grid a[data-app="a"]').click();
    decide(true);
    await until(() => query(".pair-card").hidden && !query("#app-grid").inert, "phone stayed on the number");
    check(!asked.length, "unapproved phone sent a command");
    check(tabs.length === 1 && tabs[0].told === 1, "the phone's other tabs weren't told, once, that this one steers");
    const request = async (button, id) => {
      query(button).click();
      await until(() => asked.length, "missing steering command");
      check(asked.shift().id === id && !asked.length, "wrong app");
    };
    await request('#app-grid a[data-app="a"]', app.id);
    const url = app.url + "pad/#sealed";
    publish({ id: app.id, url });
    await until(() => query("iframe#steer-controller")?.src === url, "controller did not open");
    const pads = [{ id: app.id, url }, { id: other.id, url: other.url + "#sealed" }];
    publish({ pads });
    const choices = () => all("#steer-choose button");
    await until(() => choices().length === 2, "missing controller choices");
    check(choices()[0].textContent === app.name && choices()[1].textContent === other.name &&
      choices()[0].getAttribute("aria-pressed") === "true", "missing controller choices");
    choices()[1].click();
    check(choices()[1].getAttribute("aria-pressed") === "true" && choices()[0].getAttribute("aria-pressed") === "false" &&
      all("#steer-controller").length === 1 && query("#steer-controller").src === pads[1].url && !asked.length,
      "switching controllers changed the display or left the wrong controller open");
    await request("#steer-home", "");
    publish(home);
    await until(() => !query("#steer-controller"), "controller remained open at home");
    check(query("#dock").hidden && !query("#app-grid").hidden && !choices().length, "controller picker remained at home");
    // The same phone scans again, in another tab.
    publish({ id: app.id, url });
    await until(() => query("#steer-controller"), "controller did not open again");
    tabs[0].onmessage(new MessageEvent("message", { data: "" }));
    check(!query("#steer-controller") && query("#app-grid").inert, "the tab before went on steering");
    await until(() => phones.at(-1) === 0, "the screen still counts the tab before");
  }
  check(!unexpected.length, "unexpected public home request");
}
