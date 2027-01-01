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

/** Stands in for a film, which not every browser under test can play: whether it plays, how often it began to, and where it is. */
function filmed() {
  const film = { plays: false, begun: 0, at: 0 };
  Object.defineProperties(HTMLMediaElement.prototype, {
    src: { set(url) { film.el = this; film.src = url; } },
    play: { value: async () => { film.plays = true; film.begun++; film.at ||= 1; } },
    pause: { value: () => { film.plays = false; } },
    currentTime: { get: () => film.at, set: (at) => { film.at = at; } },
  });
  return film;
}

/** The phone that shows what one can do there (story.ts). Each of its steps is an animation, and is done at once here. */
function phoneShown({ query, nextTask }) {
  const at = (selector) => query(selector).getBoundingClientRect();
  const steps = () => document.getAnimations().filter((step) => query(".story-stage").contains(step.effect.target));
  return {
    still: () => steps().every((step) => step.playState === "paused"),
    over(code) {
      const a = at(".story-phone"), b = at(code);
      return a.left < b.left && a.right > b.right && a.top < b.top && a.bottom > b.bottom;
    },
    async until(is, why) {
      for (let i = 0; i < 200; i++) {
        if (is()) return;
        for (const step of steps()) step.finish();
        await nextTask();
      }
      throw new Error(why);
    },
  };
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
  const home = { id: "", url: "" };
  const unexpected = [];
  const mobile = location.search.endsWith("&mobile");
  const store = location.search.endsWith("&store");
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
      apps: [{ ...app, icon: picture, description: "Maps of <b>places</b>.", shots: ["data:image/png,none", picture, picture + "#2"], video: "https://a.example/apps/a/film.mp4" }, other], installers: [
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
  const tools = !phone && publicControls({ query, check }), film = filmed(), held = phoneShown({ query, nextTask });
  await import("/shell/js/shell.js");
  await until(() => query("#app-grid a"), "public home did not load");
  check(!query("#to-make, #to-add, #to-preview") && query("#to-settings").hidden, "private controls on public home");
  check(!query("#to-mcp, .mcp-guide"), "public home offered MCP setup");
  if (phone) check(!query(".see-app, .story, #language-line"), "more than the tiles on a phone that steers");
  else check(query(".story-text p").textContent.startsWith(mobile ? "Åpne denne siden på en større skjerm" : "Scan the code with a phone") &&
    query("#language-line").textContent === (mobile ? "English" : "Norsk") && query("#language-line").lang === (mobile ? "en" : "nb"),
    "what a phone can do here, or the other language");
  await until(() => all(".app-tile .app-art").map((art) => art.classList.contains("has-image")).join() === "true,false", "an app's icon, or its letter without one");
  if (store) {
    const said = [...query("#dock-windows").children].map((e) => e.tagName + " " + [...e.childNodes].map((n) => n.textContent).join(" "));
    check(said[0] === "A Microsoft StoreRecommended 1.0.0" && /^P .*isn't signed.*More info.*Run anyway/.test(said[1]) &&
      said[2] === "A Intel or AMD 1.1.0" && said[3] === "A Arm 1.1.0" && said.length === 4, "the store first, and each version: " + said);
    check(query('#dock-windows a').getAttribute("href") === "https://store.example/app" && !query("#dock-linux p"), "the store's address");
    const here = query("#dock .here > span:not(.icon)")?.textContent;
    check(all("#dock .dock-item > span:not(.icon)").map((b) => b.textContent).join() ===
      [here, ...["Windows", "macOS", "Linux"].filter((name) => name !== here)].filter(Boolean).join(), "order of the systems");
    await until(() => query(".story-app canvas.now"), "where less is to move, the phone doesn't show an app in a picture");
    check(!film.plays && held.still() && query("#story-stop").getAttribute("aria-label") === "Show it in moving pictures", "it moves by itself all the same");
  } else if (mobile) {
    check(!query("#dock a[download], #launch-hint"), "computer downloads on a phone");
    check(query("#to-split").hidden && query("#to-split").disabled, "split offered on a phone");
    check(!query("#steer-preview, #steer-pop, #to-steer") && !server.sockets.length, "phone offered a QR code");
    query(".story-stage").scrollIntoView();
    await browser(new Promise(requestAnimationFrame));
    await held.until(() => held.over(".story-code") && getComputedStyle(query(".story-code")).opacity === "1", "the phone scans no code where the home has none");
    location.hash = "split=cols&p=a,b";
    await until(() => all(".app-frame").length === 2, "shared split link stopped working on a phone");
    check(query("#stage webapps-split").shadowRoot.querySelector(".line").title.startsWith("Dra "), "the split has another language than the page");
  } else if (!phone) {
    const mac = query('#dock a[download][href$="/ytre.dmg"]');
    check(mac?.querySelector("span:not(.icon)")?.textContent === "macOS" && mac.querySelector("small")?.textContent === "0.1.5" && mac.title.includes("0.1.5") && mac.querySelector(".icon") && mac.offsetWidth &&
      !query("#dock-macos") && all('#dock a[href$=".dmg"]').length === 1, "expected a single direct Mac download");
    const hint = query("#launch-hint");
    check(hint?.offsetWidth && /own window.*local address.*default browser/.test(hint.textContent) &&
      hint.getBoundingClientRect().top >= query("#dock").getBoundingClientRect().bottom,
      "missing window and browser guidance under the dock");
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
    const stop = query("#story-stop");
    stop.click();
    check(stop.getAttribute("aria-label") === "Show it in moving pictures" && held.still(), "the phone doesn't stop");
    // What an app is shows before it is opened: beside its tile for a mouse and the keyboard, and larger from its button.
    const about = query('#app-grid a[data-app="a"]'), plain = query('#app-grid a[data-app="b"]'), see = query("#see-a"), later = window.setTimeout;
    const over = (el, type, pointerType = "mouse") => el.dispatchEvent(new PointerEvent(type, { pointerType }));
    /** Has the mouse be somewhere for as long as it takes. Says how often that was waited for. */
    const resting = (...pointer) => {
      let rested = 0;
      window.setTimeout = (fn, ms, ...args) => { if (ms === 50 || ms === 80) { rested++; fn(...args); } return 0; };
      over(...pointer);
      window.setTimeout = later;
      return rested;
    };
    check(query("#" + about.getAttribute("aria-describedby")).textContent === "Maps of <b>places</b>." && !about.title && plain.title === "Birch" && !plain.hasAttribute("aria-describedby"), "what an app is isn't said of its tile");
    check(see.getAttribute("aria-label") === "See Atlas in use" && !query("#see-b"), "the button that shows an app in use");
    check(!resting(about, "pointerenter", "touch") && !resting(plain, "pointerenter") && !query(".glance"), "a card for a finger, or with nothing on it");
    check(resting(about, "pointerenter") === 1 && query(".glance p").textContent === "Maps of <b>places</b>." && !query(".glance b"), "a mouse on a tile shows nothing");
    await until(() => query(".glance img.now")?.src === picture, "its first picture that can be shown");
    check(film.src === "https://a.example/apps/a/film.mp4" && film.el.muted && film.el.loop && film.plays && !film.el.matches(".now"), "its film doesn't start with the card, without sound");
    film.el.dispatchEvent(new Event("playing"));
    check(film.el.matches(".glance .now"), "its film doesn't show once it plays");
    const box = query(".glance").getBoundingClientRect(), under = about.getBoundingClientRect();
    check(box.left >= 0 && box.right <= innerWidth && box.top >= 0 && box.bottom <= innerHeight && (box.top >= under.bottom || box.bottom <= under.top), "the card lies over its tile, or outside the window");
    const first = query(".glance");
    over(about, "pointerleave");
    over(see, "pointerenter");
    check(query(".glance") === first && film.begun === 1, "the card went on the way to the tile's button");
    check(resting(see, "pointerleave") === 1 && !query(".glance") && !film.plays && film.at === 0 && !film.el.matches(".now"), "the card stayed, or its film didn't go back to its start");
    about.focus({ focusVisible: true });
    check(query(".glance"), "the keyboard shows nothing");
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    check(!query(".glance") && document.activeElement === about, "Escape doesn't take it away");
    // The phone scans this home's own code, has the same apps, and opens the one tapped on it, in use.
    const pictured = () => invited() && query("#steer-preview img")?.src === qrImage(link()), slot = query(".story-app");
    await until(pictured, "missing local QR preview");
    stop.click();
    await held.until(() => held.over("#steer-preview img"), "the phone doesn't scan the home's code");
    check(slot.hidden && all(".story-tile small").map((name) => name.textContent).join() === "Atlas,Birch", "the phone hasn't the home's apps");
    await held.until(() => film.plays, "the app tapped on the phone doesn't open in use");
    check(slot.contains(film.el) && !film.el.loop && slot.getAttribute("href") === "#app=a", "the phone opened something else");
    stop.click();
    check(!film.plays && held.still(), "the film goes on after the phone is stopped");
    stop.click();
    check(film.plays, "the film doesn't go on with the phone");
    film.at = 5;
    resting(about, "pointerenter");
    check(query(".glance").contains(film.el) && film.plays && film.at === 1 && film.el.loop && held.still(), "the card hasn't the film from its start, or the phone goes on meanwhile");
    resting(about, "pointerleave");
    check(slot.contains(film.el) && film.plays && !film.el.loop, "the phone's app hasn't its film back");
    film.el.dispatchEvent(new Event("ended"));
    await held.until(() => slot.hidden && held.over("#steer-preview img"), "the phone doesn't scan again after the last film");
    await held.until(() => film.plays, "the app doesn't open again");
    film.el.dispatchEvent(new Event("ended"));
    await held.until(() => stop.getAttribute("aria-label") === "Show it in moving pictures", "the phone never rests");
    check(slot.contains(film.el) && !slot.hidden && held.still(), "the phone rests with nothing to see");
    see.click();
    const larger = query(".see-dialog");
    check(larger.open && larger.contains(film.el) && film.plays && query("#see-name").textContent.startsWith("Atlas") && query(".see-text p").textContent === "Maps of <b>places</b>." &&
      query(".see-text a").getAttribute("href").endsWith("#app=a"), "the button doesn't show the app in use, with the way into it");
    film.el.dispatchEvent(new Event("error"));
    await until(() => all(".see-dialog .shots > *").length === 2 && all(".see-dialog img.now").length === 1, "without its film, its pictures");
    larger.click();
    await browser(new Promise(requestAnimationFrame)); // which tells that it has closed
    check(!query(".see-dialog"), "a press beside it doesn't close it");
    about.blur();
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
