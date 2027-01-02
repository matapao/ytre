// Several screens of the sample app side by side, in frames, which meet by names kept as internal/names keeps them
// (names-fixture.js). A frame opened by its address is a page of the person's own. One opened by a link has nothing but
// the invitation in it, as a device that was let in by scanning, or a stranger's.
import { names } from "/names-fixture.js";

const OWN = "#token=t0k3n";
const frames = [];
/** The names all frames of one case meet by. */
let hub;
const meet = (o) => { hub = names(o); globalThis.Names = hub.WebSocket; };
/** What pages asked for so far, of one kind. */
const asked = (what) => hub.sockets.flatMap((s) => s.asked).filter((a) => a.do === what);

const until = async (what, is) => {
  for (const end = performance.now() + 5000; ; await new Promise((r) => setTimeout(r, 10))) {
    const got = await is();
    if (got === true) return;
    if (performance.now() > end) throw new Error(what + ": " + JSON.stringify(got));
  }
};
async function open(address, width = 900, height = 600) {
  const frame = document.createElement("iframe");
  Object.assign(frame, { width, height, src: /#|\?public/.test(address) ? address : address + OWN });
  document.body.append(frame);
  await until("a screen opens", () => !!frame.contentWindow.sample);
  const { sample, document: page } = frame.contentWindow;
  const root = () => page.querySelector("webapps-screens").shadowRoot;
  const one = {
    frame, page, screens: sample.screens, pages: sample.pages, root, names: frame.contentWindow.names,
    /** The namespace it is in with the others. */
    at: () => one.screens.namespace.replace(/\.app$/, ""),
    key: (k) => root().querySelector(`[data-k="${k}"]`),
    hit: async (k) => {
      await until("there is " + k, () => !!one.key(k));
      one.key(k).click();
    },
    shows: () => [...page.querySelectorAll("section")].map((s) => s.dataset.scene.slice(-1) + ":" + s.dataset.by).sort().join(" "),
    is: (want) => until("it shows " + want, () => one.shows() === want || one.shows()),
    /** Opens the sheet, and is the link its code has. */
    link: async () => {
      root().querySelector(".open").click();
      await until("there is a code", () => !!one.key("code"));
      return new Promise((resolve) => one.screens.offer(one.screens.link(), (link) => link && resolve(link)));
    },
    /** The link of the code the sheet has now, once that is the one for this: a scene, and what to be. */
    offer: async (scene, as) => {
      await until("there is a code", () => !!one.key("code"));
      return new Promise((resolve) => one.screens.offer(one.screens.link(scene, as), (link) => link && resolve(link)));
    },
    /** Its connection goes, and it doesn't know yet that it can have another. */
    cut: () => frame.contentWindow.sockets.at(-1).cut(),
    gone: () => {
      one.screens.leave();
      frame.remove();
    },
  };
  frames.push(one);
  return one;
}
/** As in a tab of its own: these frames are in one, and share its storage. A page that is there keeps who it is. */
const another = (...how) => {
  sessionStorage.clear();
  return open(...how);
};
/** Pages that take part and say nothing of what they show, by their sockets alone. */
async function crowd(count, at) {
  for (let i = 0; i < count; i++) await new Promise((there) => {
    const ws = new hub.WebSocket(), says = (o) => ws.send(JSON.stringify({ id: 1, ...o }));
    ws.onopen = () => {
      says({ do: "page", key: String(i).padEnd(22, "x"), token: "t0k3n" });
      says({ do: "here", at, keep: 60 });
      says({ do: "here", at: "webapps.screens", about: { page: "/apps/pages/places.html", at } });
      there();
    };
  });
}
const assert = (is, what) => { if (!is) throw new Error(what); };
const clear = () => { while (frames.length) frames.pop().frame.remove(); };

const cases = {
  async "each screen chooses what it shows"() {
    const one = await open("/apps/pages/?mine");
    await one.is("1:here");
    assert(!asked("here").length, "a page by itself said something of itself");
    assert(one.screens.namespace === "" && one.screens.leading, "it is by itself");
    const link = await one.link();
    const two = await open(link);
    assert(two.frame.contentWindow.location.search === "", "what one device's address asks for went along to another");
    assert(!two.frame.contentWindow.location.hash.includes("screens="), "which screen it leads to stayed in the address");
    assert(two.shows() === "", "it showed something before the person chose");
    await two.hit("here");
    await two.is("1:here");
    await one.hit("show-page-3");
    await one.is("1:here 3:here");
    await two.is("1:here");
    await two.link();
    await until("the other's drawing follows", () => two.root().querySelectorAll(".screen:not(.me) .tile").length === 2);
    await two.hit("show-all");
    await two.is("1:here 2:here 3:here 4:here");
    await one.is("1:here 3:here");
    // One that shows nothing isn't a screen.
    await one.hit("show-page-1");
    await one.is("3:here");
    await one.hit("show-page-3");
    await one.is("3:here");
    const text = one.page.querySelector("textarea");
    text.value = "<b>hello</b>";
    text.dispatchEvent(new Event("input"));
    await until("the content is shared", () => two.pages["page-3"].text === "<b>hello</b>");
    // An app has names of its own among them, for what it sends beside.
    let heard = "";
    one.names.listen(one.screens.namespace + ".map", (data, { from }) => { heard = data + from; });
    assert(two.screens.namespace === one.screens.namespace, "they have one namespace");
    await until("what one sends the other hears", () => {
      two.names.send(two.screens.namespace + ".map", 7, { to: two.screens.others[0].id });
      return heard === 7 + one.screens.others[0].id || heard;
    });
    assert(!one.screens.send("x", 9), "it was sent to one that isn't there");
    // Its link ends with it. Whoever came by it is still there.
    const off = () => asked("invite").filter((a) => a.off).length, before = off();
    one.screens.leave();
    await until("its invitation ends", () => off() > before);
    assert(two.screens.n === 2, "the other went too");
  },
  async "a device steers the screen whose code it scanned, as it told everyone"() {
    const one = await open("/apps/pages/"), phone = await open(await one.link(), 390, 700);
    await until("the ways in", () => !!phone.key("steer"));
    await phone.hit("steer");
    await one.is("1:here device:2");
    assert(phone.shows() === "" && phone.screens.now().steers === "page-1", "it shows the controls alone");
    assert(one.screens.leading && !phone.screens.leading, "a device that steers never leads");
    phone.page.querySelector("#steer button").click();
    await until("the star is there", () => one.pages["page-1"].stars === 1);
    // What a page says of itself in a message counts for nothing.
    await phone.link();
    await phone.hit("be-here");
    await one.is("1:here");
    assert(!phone.screens.steer({}), "a screen of its own steers no other");
    // What comes on their names is from a page that is there, and only one that steers does anything.
    const heard = [], other = await another("/apps/pages/"), at = one.at();
    for (const type of ["message", "steer"]) one.screens.on(type, ({ from }) => heard.push(type + from));
    await until("another page can send", () => other.names.send(at + ".message", {}));
    for (const by of [other, phone]) by.names.send(at + ".steer", {});
    phone.screens.send({});
    await until("the last is heard", () => heard.includes("message2"));
    assert(heard.join() === "message2" && one.pages["page-1"].stars === 1, heard.join());
  },
  async "a page goes by the space it has, whatever the device or the panes beside it"() {
    const one = await open("/apps/pages/", 1200, 700), link = await one.link();
    const order = (page) => [...page.root().querySelectorAll(".way")].map((b) => b.dataset.k).join();
    const pane = await open(link, 420, 330), whole = await open(link, 1200, 700);
    await until("the ways in", () => !!pane.key("here") && !!whole.key("here"));
    assert(order(pane) === "steer,here" && order(whole) === "here,steer", "a small page is offered the remote first");
    await whole.hit("here");
    await whole.link();
    await whole.hit("show-page-2");
    const [first, second] = whole.screens.now().places;
    assert(first.width === 600 && second.x === 600, "two lie side by side in a wide page");
    Object.assign(whole.frame, { width: 400, height: 700 });
    await until("and one above the other in a tall one", () => {
      const { places } = whole.screens.now();
      return places.every((p) => p.width === 400) && places[1].y === 350;
    });
    await until("the others are told its shape", () => one.screens.all.find((m) => m.n === whole.screens.n).screen.shape === 0.57);
    whole.frame.style.width = "0";
    await new Promise((r) => setTimeout(r, 60));
    assert(one.screens.all.find((m) => m.n === whole.screens.n).screen.shape === 0.57, "a hidden page keeps its shape");
  },
  async "another of the person's devices finds the screen that waits, with no code"() {
    const one = await open("/apps/pages/places.html");
    await one.link();
    const two = await another("/apps/pages/places.html"), button = two.root().querySelector(".open");
    await two.is("1:here");
    await until("it is offered to join", () => button.textContent === "Join" || button.textContent);
    button.click();
    await two.hit("here");
    await two.is("2:here");
    await one.is("1:here");
    // One that would go on by itself does, and is apart from them then.
    const three = await another("/apps/pages/places.html");
    await until("it is offered to join", () => three.root().querySelector(".open").textContent === "Join");
    three.root().querySelector(".open").click();
    await three.hit("alone");
    await three.is("1:here");
    assert(three.screens.n === 0 && !three.root().querySelector("dialog").open, "it is by itself, and nothing is in the way");
    await three.link();
    assert(three.screens.n === 1 && one.screens.others.length === 1, "it is apart from them");
    for (const gone of [one, two, three]) gone.frame.remove();
    // Nobody is found who is away, on another page of the app, or where no more can be.
    const near = async (address) => {
      const late = await another(address);
      await late.screens.look();
      return late.screens.near;
    };
    assert(!await near("/apps/pages/places.html"), "one that is away was found");
    const elsewhere = await another("/apps/pages/");
    await elsewhere.link();
    assert(!await near("/apps/pages/places.html"), "one on another page was found");
    assert(await near("/apps/pages/"), "the one on that page wasn't");
    meet();
    await crowd(16, "webapps.screens.0123456789");
    assert(!await near("/apps/pages/places.html"), "there is no room there");
  },
  async "with 16 there, or with no answer, a page that comes says so and goes on by itself"() {
    const one = await open("/apps/pages/places.html"), link = await one.link();
    const alone = async () => {
      const late = await open(link);
      await until("it says so", () => late.root().querySelector("[role=status]")?.textContent.includes("join") || "nothing");
      await late.is("1:here");
      assert(late.screens.n === 0, "it is there all the same");
    };
    await crowd(15, one.at());
    await until("all are there", () => one.screens.others.length === 15);
    await alone();
    hub.away = globalThis.hurry = true;
    await alone();
    globalThis.hurry = false;
  },
  async "the screen that has been there the longest leads, and none that comes or comes back takes it over"() {
    const one = await open("/apps/pages/places.html"), link = await one.link();
    const two = await open(link), three = await open(link);
    for (const next of [two, three]) await next.hit("here");
    const lead = (...want) => until("who leads: " + want, () => {
      const got = [one, two, three].map((s) => +s.screens.leading).join();
      return got === want.join() || got;
    });
    await lead(1, 0, 0);
    // While it is cut off it goes by what it knew. When it says that it is back, it knows who leads.
    const told = [];
    one.screens.on("connection", ({ connected }) => told.push([connected, one.screens.leading].join(" ")));
    one.cut();
    await lead(0, 1, 0);
    assert(told.join() === "false true,true false", told.join());
    one.gone();
    const late = await open(link);
    await late.hit("here");
    await until("it has the first number", () => late.screens.n === 1);
    assert(two.screens.leading && !late.screens.leading && !three.screens.leading, "the lead went to whoever came");
    two.screens.be("steer");
    await until("a device that steers leads no longer", () => three.screens.leading && !two.screens.leading && !late.screens.leading);
    // Nor does one that is away, or one that has yet to be told what it is.
    const idle = await open(link);
    three.frame.remove();
    await until("the next leads at once", () => late.screens.leading);
    late.frame.remove();
    await until("nobody is left to", () => !idle.screens.others.some((o) => o.connected && o.n !== two.screens.n));
    assert(!idle.screens.leading && !two.screens.leading, "one that is no screen leads");
    await idle.hit("here");
    await until("it is one now", () => idle.screens.leading);
  },
  async "a phone takes up the place nobody uses at a screen, and else a place of its own"() {
    const one = await open("/apps/pages/places.html"), link = await one.link();
    const phone = await open(link, 390, 700);
    await phone.hit("steer");
    await one.is("1:here device:2");
    const next = await open(link, 390, 700);
    await next.hit("steer");
    await one.is("1:here device:2 2:device:3");
    phone.gone();
    await one.is("1:here 2:device:3");
    one.frame.contentWindow.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }));
    const late = await open(link, 390, 700);
    await late.hit("steer");
    await one.is("1:here 2:device:3 3:device:2");
  },
  async "the code for one's own view makes a phone its controller, and the one for all lets a device choose"() {
    const one = await open("/apps/pages/places.html");
    one.frame.contentWindow.dispatchEvent(new KeyboardEvent("keydown", { key: "a" })); // somebody plays there
    const way = () => one.root().querySelector("dialog").textContent;
    one.root().querySelector(".open").click();
    await one.hit("device-page-1");
    await until("it says what the phone will be", () => way().includes("It steers Page 1, shown on this screen") || way());
    const phone = await open(await one.offer("page-1", "steer"), 390, 700);
    await one.is("1:here device:2");
    assert(phone.screens.now().steers === "page-1" && !phone.root().querySelector("dialog").open, "it was asked all the same");
    assert(phone.root().querySelector(".open").textContent === "1", "its button says whose view it steers");
    await until("the code goes once it has come", () => !!one.key("add") || way());
    // One more at that screen, by a phone of theirs.
    await one.hit("add");
    await one.hit("device");
    await until("and for the next place", () => way().includes("It steers Page 2, shown on this screen") || way());
    const next = await open(await one.offer("", "steer"), 390, 700);
    await one.is("1:here device:2 2:device:3");
    next.gone();
    // The code for everyone: each way says whose view it is, and where.
    const late = await open(await one.link(), 390, 700);
    await until("the ways in", () => !!late.key("steer") && !!late.key("here"));
    assert(late.key("steer").textContent === "ControllerSteer Page 2 from here, and watch the other screen", late.key("steer").textContent);
    assert(late.key("here").textContent === "Own viewSee and steer Page 2 here, on this device", late.key("here").textContent);
    await late.hit("here");
    await late.is("2:here");
    // A view of its own can have a controller too, and the device that has it can become one.
    late.root().querySelector(".open").click();
    await late.hit("device-page-2");
    const pad = await open(await late.offer("page-2", "steer"), 390, 700);
    await late.is("2:here device:4");
    assert(one.shows() === "1:here device:2", "it steers the other screen: " + one.shows());
    pad.gone();
    await late.hit("be-steer");
    await one.is("1:here device:2 2:device:3");
    await until("it says whom it steers", () => late.root().querySelector("dialog").textContent.includes("You steer Page 2 on the other screen"));
    await late.hit("be-here");
    await late.is("2:here");
  },
  async "how its scenes lie is each screen's own to choose, and stays so on that device"() {
    globalThis.optionsNext = { turn: true };
    const one = await open("/apps/pages/places.html", 1200, 700), two = await open(await one.link(), 1200, 700);
    await two.hit("here");
    await one.hit("show-all");
    await one.is("1:here 2:");
    const lies = (screen) => screen.screens.now().places.map((p) => [p.scene.slice(-1), p.x, p.y, p.width, p.height, ...(p.turned ? ["turned"] : [])].join(" ")).join(", ");
    assert(lies(one) === "1 0 0 600 700, 2 600 0 600 700", lies(one));
    await one.hit("place-rows");
    await one.hit("swap");
    await one.hit("turn");
    await until("it lies as was chosen", () => lies(one) === "2 0 0 1200 350, 1 0 350 1200 350 turned" || lies(one));
    // The others see it so, and lie as they did.
    await two.link();
    const drawn = () => [...two.root().querySelectorAll(".screen:not(.me) .tile")].map((t) => t.textContent + t.style.top).join();
    await until("the other's drawing follows", () => drawn() === "20%,150%" || drawn());
    assert(lies(two) === "2 0 0 1200 700", lies(two));
    // By the button there is what a screen shows; by the line between its scenes, also where that is.
    assert(!one.key("size-0"), "the sizes are in the way");
    one.screens.close();
    const line = one.page.querySelector("webapps-split").shadowRoot.querySelector(".line");
    line.click();
    await until("the line's place", () => !!one.key("size-0"));
    one.screens.close();
    assert(one.page.querySelector("webapps-split").shadowRoot.activeElement === line, "the keyboard is back on the line");
    line.dispatchEvent(new KeyboardEvent("keydown", { key: "End", bubbles: true, cancelable: true }));
    await until("the keys move it", () => lies(one) === "2 0 0 1200 630, 1 0 630 1200 70 turned" || lies(one));
    // The next time two are shown on this device, they lie as they did.
    one.gone();
    two.gone();
    const again = await another("/apps/pages/places.html", 1200, 700);
    await again.link();
    await again.hit("add");
    await again.hit("here");
    await until("as it was left", () => lies(again) === "2 0 0 1200 630, 1 0 630 1200 70" || lies(again));
    // An app that needs its corner has neither the button nor the handle.
    again.screens.button = false;
    assert(getComputedStyle(again.page.querySelector("webapps-split").shadowRoot.querySelector(".handle")).display === "none", "the handle is in the way");
    globalThis.optionsNext = undefined;
  },
  async "an app that can draws everyone here in one picture, until the person gives each a view"() {
    globalThis.optionsNext = { one: true, least: 500, scenes: [1, 2, 3].map((n) => ({ id: "page-" + n, mark: String(n), name: "Page " + n, single: true })) };
    const one = await open("/apps/pages/places.html"), link = await one.link();
    const at = (screen) => screen.screens.now().places.map((p) => [p.x, p.y, p.width, p.height].join());
    const [, tall] = one.screens.corner;
    assert(one.screens.corner[0] > 44 && tall > 44, "the button takes nothing of the corner: " + one.screens.corner);
    await one.hit("add");
    await one.hit("here");
    await one.is("1:here 2:here:2");
    assert(at(one).join(" ") === "0,0,900,600 0,0,900,600", "each has the whole of it: " + at(one));
    assert(one.screens.corner[0] > 64 && one.screens.corner[1] === tall, "two take more of the corner: " + one.screens.corner);
    // Another screen draws it as one, with a tile for each.
    const two = await open(link);
    await two.hit("here");
    await two.is("3:here");
    await two.link();
    const mini = () => [...two.root().querySelectorAll(".screen:not(.me) .tile")];
    await until("it is drawn small", () => mini().length === 2);
    assert(mini()[0].closest(".board.one") && mini()[1].style.left === "50%", "the two can't be told apart");
    await one.hit("place-cols");
    assert(!one.screens.one && at(one).join(" ") === "0,0,450,600 450,0,450,600", "each has a view: " + at(one));
    await until("the other screen hears of it", () => !mini()[0]?.closest(".board.one"));
    one.screens.one = true;
    assert(at(one)[1] === "0,0,900,600" && one.key("place-one").getAttribute("aria-pressed") === "true", "the app's own way to choose does something else");
    one.screens.button = false;
    assert(one.screens.corner.join() === "0,0", "there is no button");
    globalThis.optionsNext = undefined;
  },
  async "pages of the app's own show its scenes, in frames that go where the scenes do"() {
    const made = [];
    globalThis.optionsNext = {
      turn: true, least: 100, draw() {},
      view(scene, as) {
        const frame = document.createElement("iframe");
        frame.src = "view.html";
        frame.style.border = 0;
        made.push([scene.slice(-1) + " " + as, frame]);
        return frame;
      },
    };
    const at = (i) => {
      const { x, y, width, height } = made[i][1].getBoundingClientRect();
      return made[i][1].isConnected && [x, y, width, height].map(Math.round).join();
    };
    const one = await open("/apps/pages/places.html");
    const has = (want) => until("the views are " + want, () => made.map(([is]) => is).join() === want || made.map(([is]) => is).join());
    await has("1 act");
    assert(at(0) === "0,0,900,600", "it has the whole of the page: " + at(0));
    const inside = () => made[0][1].contentDocument.querySelector("button");
    await until("the keys are for the page in it", () => !!inside() && one.page.activeElement === made[0][1]);
    inside().dispatchEvent(new Event("pointerdown", { bubbles: true }));
    assert(one.screens.screen.used, "what is pressed in a frame isn't heard");
    inside().stays = true;
    const link = await one.link();
    await one.hit("add");
    await one.hit("here");
    await has("1 act,2 act");
    assert(at(0) + " " + at(1) === "0,0,450,600 450,0,450,600" && inside().stays, "each has its part, and the first is as it was: " + at(0) + " " + at(1));
    await one.hit("turn");
    assert(made[0][1].style.transform === "rotate(180deg)" && !made[1][1].style.transform, "the first is upside down");
    await one.hit("go");
    await until("the keys are the first one's again", () => one.page.activeElement === made[0][1]);
    // Another way to have a scene is another view of it.
    const two = await open(link);
    assert(made.length === 2, "it showed something before the person chose");
    await two.hit("here");
    await has("1 act,2 act,3 act");
    two.screens.open();
    await two.hit("show-page-1");
    await has("1 act,2 act,3 act,1 look");
    await two.hit("be-steer");
    await has("1 act,2 act,3 act,1 look," + two.screens.now().steers.slice(-1) + " steer");
    assert(at(4) === "0,0,900,600" && !at(2) && !at(3), "the controls alone are there: " + [at(2), at(3), at(4)]);
    globalThis.optionsNext = undefined;
  },
  async "an app that draws its scenes itself gives an element for its controls alone"() {
    const asked = [];
    globalThis.optionsNext = {
      draw() {},
      view(scene, as) {
        asked.push(scene.slice(-1) + " " + as);
        return as === "steer" ? document.createElement("hr") : null;
      },
    };
    const one = await open("/apps/pages/places.html"), link = await one.link();
    await one.hit("add");
    await one.hit("here");
    await until("it has two", () => one.screens.now().places.length === 2);
    const two = await open(link);
    await two.hit("steer");
    await until("it has the controls", () => !!two.page.querySelector("hr"));
    await until("they steer the first scene", () => two.screens.now().steers === "page-1");
    assert(asked.join() === "1 act,2 act,1 steer" && !one.page.querySelector("hr"), "each is asked for once: " + asked);
    globalThis.optionsNext = undefined;
  },
  async "with a copy of its own an app is one screen, split the same way, and with others where there is a shell"() {
    globalThis.optionsNext = { scenes: [1, 2, 3].map((n) => ({ id: "page-" + n, mark: String(n), name: "Page " + n, single: true })) };
    const one = await open("/copy/");
    await one.is("1:here");
    assert(one.screens.n === 0 && one.screens.leading && one.screens.link() === null, "it is with others");
    one.root().querySelector(".open").click();
    await one.hit("add");
    assert(!one.key("device"), "a phone could not reach it");
    await one.hit("here");
    await one.is("1:here 2:here:2");
    await one.hit("place-rows");
    assert(one.screens.now().places[1].y === 300, "they are one above the other");
    assert(!one.key("code") && !one.key("share") && !one.key("device-page-1"), "there is a code that leads nowhere");
    assert(!one.root().querySelector(".join"), "it has a place for one");
    assert(!hub.sockets.length, "it asked for the names of a shell");
    const two = await open("/apps/copy/");
    assert((await two.link()).includes("webapps.screens="), "it isn't the shell's own there");
    globalThis.optionsNext = undefined;
  },
  async "everyone has a choice of their own, and picks another in the sheet"() {
    globalThis.optionsNext = { choices: [["red", "Red"], ["blue", "Blue"], ["green", "Green"]].map(([id, name]) => ({ id, name, picture: "data:," + id })) };
    const one = await open("/apps/pages/places.html"), link = await one.link();
    const has = (screen, want) => until("the choices are " + want, () => {
      const got = screen.screens.now().places.map((p) => p.scene.slice(-1) + ":" + p.choice).join(" ");
      return got === want || got;
    });
    const name = (screen, scene) => screen.key("after-page-" + scene)?.closest(".pick").textContent;
    await has(one, "1:red");
    await one.hit("after-page-1");
    await has(one, "1:blue");
    await until("the sheet says which", () => name(one, 1) === "Blue" || name(one, 1));
    // The next to come has what is free, and the arrows pass over what is taken.
    const two = await open(link);
    await two.hit("here");
    await has(two, "2:red");
    await two.link();
    await two.hit("after-page-2");
    await has(two, "2:green");
    await one.hit("show-all");
    await has(one, "1:blue 2:green");
    // The app's own way to pick is told in the sheet, and may be what another has.
    assert(one.screens.choose("page-1", "green") && !one.screens.choose("page-1", "none") && !one.screens.choose("page-2", "red"), "a choice of its own, and no other");
    await has(one, "1:green 2:green");
    two.gone();
    // A phone with a place of its own picks for it, and one that shares a place picks for that.
    one.frame.contentWindow.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }));
    const phone = await open(link, 390, 700);
    await phone.hit("steer");
    await has(one, "1:green 2:red");
    await phone.link();
    await phone.hit("before-page-2");
    await has(one, "1:green 2:blue");
    phone.gone();
    globalThis.optionsNext = undefined;
  },
  async "who takes up a place nobody used brings what they picked last"() {
    globalThis.optionsNext = { choices: ["red", "blue"].map((id) => ({ id, name: id })) };
    const one = await open("/apps/pages/places.html"), link = await one.link();
    const has = (want) => until("the choice is " + want, () => one.screens.now().places[0].choice === want || one.screens.now().places[0].choice);
    await has("red");
    localStorage.setItem("webapps.screens.choice:/apps/pages/places.html", "blue");
    const phone = await open(link, 390, 700);
    await phone.hit("steer");
    await one.is("1:here device:2");
    await has("blue");
    await phone.link();
    await until("the phone has heard of it", () => phone.screens.picks[0]?.choice === "blue" || phone.screens.picks);
    await phone.hit("after-page-1");
    await has("red");
    // And nothing that isn't there to pick.
    localStorage.setItem("webapps.screens.choice:/apps/pages/places.html", "blue");
    let heard = false;
    one.screens.on("message", () => { heard = true; });
    phone.names.send(one.at() + ".choice", "none");
    phone.screens.send({});
    await until("it was heard", () => heard);
    await has("red");
    globalThis.optionsNext = undefined;
  },
  async "an app says what a screen is for: no looking on, no sharing, no scene too small to see"() {
    globalThis.optionsNext = { watch: false, share: false, least: 400 };
    const one = await open("/apps/pages/places.html", 900, 600), link = await one.link();
    let sheets = 0;
    one.screens.on("sheet", () => sheets++);
    await one.hit("add");
    await until("no second person at the same keys", () => !!one.key("device") && !one.key("here"));
    one.key("device").click();
    const others = [];
    for (let n = 2; n < 5; n++) others.push(await open(link, 700, 500)), await others.at(-1).hit("here");
    await one.link();
    await until("it is full", () => one.screens.free.length === 0);
    await one.hit("show-page-2");
    await one.is("1:here 2:");
    assert(!one.key("show-page-3"), "a third would be too small here");
    one.frame.width = 500;
    await one.is("1:here");
    const late = await open(link);
    await until("every place is taken", () => late.root().querySelector("dialog").textContent.includes("Every place is taken"));
    assert(!late.key("here"), "it isn't offered to look on");
    // Its places close up when the first goes.
    one.screens.button = false;
    assert(one.root().querySelector(".open").hidden, "the app needs its corner");
    one.gone();
    await until("the first is free", () => others[0].screens.free.includes("page-1"));
    assert(others[0].screens.take("page-1") && !others[0].screens.take("page-3"), "a place that is free, and no other");
    await others[0].is("1:here");
    assert(sheets === 0, "the sheet stayed open");
    globalThis.optionsNext = undefined;
  },
  async "an app adds who acts here by itself, lets them go, and leaves the others"() {
    const one = await open("/apps/pages/places.html"), two = await open(await one.link());
    await two.hit("here");
    await until("the first hears of it", () => one.screens.free.join() === "page-3,page-4");
    for (const by of ["pad:1", "pad:1"]) one.screens.add(by);
    await one.is("1:here 3:pad:1");
    await until("the others hear of it", () => two.screens.free.join() === "page-4");
    one.screens.give("page-3");
    await one.is("1:here");
    two.screens.leave();
    await until("it is by itself", () => two.screens.n === 0 && two.screens.leading);
    await two.is("1:here");
    await until("its place is free", () => one.screens.free.length === 3);
  },
  async "at a public home, its phones are told how to steer"() {
    meet({ token: "nobody's here" });
    const told = [], hear = ({ data }) => { if (data.type === "webapps.controller") told.push(data.url); };
    addEventListener("message", hear);
    const one = await open("/apps/pages/places.html?public");
    await until("it is told", () => told.length === 1);
    const [url] = told;
    assert(/^http:[/\w.:]+\/apps\/pages\/places\.html#webapps\.screens=1~~first&webapps\.join=~[\w-]{16}\.webapps\.screens\.\w{10}:[\w-]{22}:[\w-]{43}$/.test(url), url);
    // Somebody used it there before. The phone is no second one for that, and the next phone is.
    one.frame.contentWindow.dispatchEvent(new KeyboardEvent("keydown", { key: "a" }));
    assert(one.screens.screen.used, "the key wasn't heard");
    const phone = await open(url, 390, 700);
    await one.is("1:here device:2");
    const next = await open(url, 390, 700);
    await one.is("1:here device:2 2:device:3");
    next.gone();
    await one.is("1:here device:2");
    assert(phone.screens.now().steers === "page-1" && !phone.root().querySelector("dialog").open, "it steers without being asked");
    // Strangers see nobody but those who sent them a link, and nothing of it can be read on the way. The tab that came by
    // one is by itself at the app's own address.
    const other = await open("/apps/pages/places.html?public");
    await other.is("1:here");
    other.root().querySelector(".open").click();
    await until("it is by itself", () => other.screens.n === 1 && !other.screens.others.length);
    await other.screens.look();
    assert(!asked("who").some((a) => a.at.endsWith("webapps.screens")), "it looked for others");
    // One that came by a link says nothing of it to the home it is in, until it goes on by itself.
    await until("the other's home is told", () => told.length === 2 || told);
    const guest = await open("/apps/pages/places.html?public" + new URL(url).hash.replace("first", ""));
    await guest.hit("here");
    await guest.link();
    assert(told.length === 2, "the way to somebody else's screen was told");
    one.gone();
    hub.invitations.clear();
    guest.cut();
    const tries = asked("enter").length;
    await until("the invitation is tried", () => asked("enter").length > tries);
    guest.frame.contentWindow.skip(6000);
    await until("its own is told", () => told.length === 3 && !told.slice(0, 2).includes(told[2]));
    removeEventListener("message", hear);
    assert(!hub.sockets.flatMap((s) => s.raw).some((sent) => /page-1|steers/.test(typeof sent === "string" ? sent : new TextDecoder().decode(sent))), "it can be read on the way");
  },
  async "two that take the same place at once end up with one each"() {
    const one = await open("/apps/pages/places.html"), link = await one.link();
    await one.is("1:here");
    const [two, three] = [await open(link), await open(link)];
    await until("the ways in", () => !!two.key("here") && !!three.key("here"));
    two.key("here").click();
    three.key("here").click();
    await two.is("2:here");
    await three.is("3:here");
    await one.hit("show-all");
    await one.is("1:here 2: 3:");
    one.frame.contentWindow.dispatchEvent(new KeyboardEvent("keydown", { key: "a" })); // somebody plays there
    const phone = await open(link, 390, 700);
    await phone.hit("steer");
    await one.is("1:here 2: 3: 4:device:4");
    // Full: whoever comes now looks on, and takes a place once there is one.
    const late = await open(link);
    await late.hit("here");
    await late.is("1: 2: 3: 4:");
    two.gone();
    await late.is("1: 3: 4:");
    await late.link();
    await late.hit("add");
    await late.hit("here");
    await late.is("1: 2:here 3: 4:");
  },
  async "a page loaded again has its place and its choice"() {
    const one = await open("/apps/pages/places.html"), two = await open(await one.link());
    await two.hit("here");
    await two.link();
    await two.hit("show-all");
    await two.is("1: 2:here");
    // Its tab's storage is what it goes back by. These frames are in one tab and share it: this one changed last.
    one.frame.remove();
    two.frame.contentWindow.sample = undefined;
    two.frame.contentWindow.location.reload();
    await until("it is back", () => two.frame.contentWindow.sample?.screens.n === 2);
    two.page = two.frame.contentWindow.document;
    const shown = () => [...two.frame.contentWindow.document.querySelectorAll("section")].map((s) => s.dataset.scene.slice(-1) + ":" + s.dataset.by).sort().join(" ");
    await until("it shows what it did", () => shown() === "1: 2:here" || shown());
  },
  async "a screen that is cut off keeps its place, and one whose invitation is over goes on by itself"() {
    const one = await open("/apps/pages/places.html"), two = await open(await one.link());
    await two.hit("here");
    await one.hit("show-all");
    await one.is("1:here 2:");
    const told = [];
    two.screens.on("connection", ({ connected }) => told.push(connected));
    two.cut();
    assert(!two.screens.send({}) && two.screens.cut, "it says that it isn't sent");
    await two.is("2:here");
    await one.is("1:here 2:");
    await until("it is back by itself", () => !two.screens.cut && two.screens.n === 2);
    await one.is("1:here 2:");
    one.gone();
    await until("the other is gone", () => !two.screens.others.length);
    hub.invitations.clear();
    two.cut();
    await until("the invitation is tried", () => asked("enter").length > 2);
    two.frame.contentWindow.skip(6000);
    await two.is("1:here");
    assert(two.screens.n === 0 && two.screens.leading, "it is by itself");
    assert(told.join() === "false,true,false,false", told.join());
    await until("it says so", () => two.root().querySelector("[role=status]")?.textContent.includes("gone"));
    assert(!sessionStorage.getItem("webapps.screens"), "it doesn't go back there");
    // It may still ask others to it, though its address has the old invitation.
    const next = await open(await two.link());
    await next.hit("here");
    await next.is("2:here");
  },
  async "the sheet keeps the keys, closes with Escape and says when a link leads nowhere"() {
    const old = "&webapps.join=webapps.screens.0123456789:" + "a".repeat(22);
    const noted = (screen) => until("it says so", () => screen.root().querySelector("[role=status]")?.textContent.includes("join") || screen.root().querySelector("[role=status]")?.textContent);
    const opening = open("/apps/pages/#keep=1&webapps.screens=1~" + old);
    await until("the invitation is tried", () => asked("enter").length > 0);
    document.querySelector("iframe").contentWindow.skip(6000);
    const lost = await opening;
    await noted(lost);
    await lost.is("1:here");
    assert(lost.frame.contentWindow.location.hash === "#keep=1" + old, "the app's own part of the address went");
    // A device of the person's own needs no invitation, and finds nobody there.
    meet({ token: "" });
    const late = await open("/apps/pages/#webapps.screens=1~" + old);
    await noted(late);
    await late.is("1:here");
    assert(late.screens.n === 0, "it stayed where nobody is");
    meet();
    const one = await open("/apps/pages/places.html");
    await one.link();
    const dialog = one.root().querySelector("dialog");
    assert(dialog.open && dialog.matches(":modal"), "the sheet is a dialog above the page");
    assert(one.root().activeElement?.dataset.k === "go", "the focus starts on the way back");
    let heard = 0;
    one.frame.contentWindow.addEventListener("keydown", () => heard++);
    const press = (key) => one.root().activeElement.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, composed: true, cancelable: true }));
    press("ArrowUp");
    assert(one.root().activeElement.dataset.k !== "go", "arrows move the focus");
    press("w");
    assert(heard === 0, "the app heard a key of the sheet's");
    await one.hit("add");
    dialog.dispatchEvent(new Event("cancel", { cancelable: true }));
    assert(dialog.open && !!one.key("add"), "Escape goes one step back first");
    dialog.dispatchEvent(new Event("cancel", { cancelable: true }));
    assert(!dialog.open, "and then closes it");
    // A phone upright and sideways, a pane of two and of four on a small laptop and on a phone, and a whole screen.
    for (const [w, h] of [[320, 560], [740, 320], [640, 720], [512, 330], [360, 320], [195, 380], [1200, 700]]) {
      Object.assign(one.frame, { width: w, height: h });
      await one.link();
      await new Promise((r) => setTimeout(r, 30));
      const box = dialog.getBoundingClientRect(), done = one.key("go").getBoundingClientRect();
      assert(box.left >= 0 && box.right <= w && box.top >= 0 && done.bottom <= h, `the sheet leaves a screen of ${w} by ${h}`);
      for (const b of dialog.querySelectorAll("button")) assert(b.getBoundingClientRect().height >= 40, `${b.dataset.k} is too small to press`);
    }
  },
};

const result = document.createElement("pre");
result.id = "result";
let doing = "";
try {
  for (const [name, run] of Object.entries(cases)) {
    doing = name;
    sessionStorage.clear();
    localStorage.clear();
    meet();
    await run();
    clear();
  }
  result.textContent = "passed";
} catch (err) {
  result.textContent = doing + ": " + (err?.stack ?? err);
}
clear();
document.body.append(result);
document.getElementById("pending").src = "data:,"; // the page has loaded
