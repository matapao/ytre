// Several screens of the sample app side by side, in frames, and a room between them. The room is as much of
// internal/rooms as they use: who is there, their states, who leads, and messages passed on as they came.
const rooms = new Map();
const frames = [];
globalThis.RoomSocket = class {
  readyState = 1;
  bufferedAmount = 0;
  constructor() { queueMicrotask(() => this.onopen()); }
  tell(type, data, more = {}) {
    if (this.readyState === 1) queueMicrotask(() => this.onmessage?.({ data: JSON.stringify({ specversion: "1.0", type: "webapps.room." + type, data, ...more }) }));
  }
  all(type, more) { for (const m of this.room.members.values()) if (m.socket !== this) m.socket?.tell(type, undefined, more); }
  list() {
    const { members, leader } = this.room;
    return { leader, members: [...members.values()].map(({ n, socket, state }) => ({ n, name: "", connected: !!socket, ...(state === undefined ? {} : { state }) })) };
  }
  changed() { for (const m of this.room.members.values()) m.socket?.tell("members", this.list()); }
  send(text) {
    const e = JSON.parse(text), type = e.type.replace("webapps.room.", "");
    const answer = (to, data) => this.tell(to, data, { inreplyto: e.id, source: "/apps/pages/rooms" });
    if (type === "open") {
      const room = "room" + (rooms.size + 1);
      rooms.set(room, { members: new Map(), leader: 0, ...e.data });
      answer("opened", { room, owner: "owner", invite: "invite", code: "" });
    } else if (type === "list") {
      answer("rooms", { rooms: [...rooms].filter(([, r]) => r.listed).map(([room, r]) => ({ room, open: r.open, meta: r.meta, participants: r.participants,
        players: [...r.members.values()].filter((m) => m.socket).length })) });
    } else if (type === "join") {
      const room = rooms.get(e.data.room);
      const back = room && [...room.members.values()].find((m) => m.resume === e.data.resume);
      if (!room || e.data.resume && !back || !e.data.resume && !room.open && e.data.owner !== "owner" && e.data.invite !== "invite") return answer("error", { code: "gone", message: "no such room" });
      this.room = room;
      let n = back?.n ?? 1;
      while (!back && room.members.has(n)) n++;
      this.me = back ?? { n, resume: "place" + n };
      this.me.socket = this;
      room.members.set(n, this.me);
      room.leader ||= n;
      const { members, leader } = this.list();
      answer("welcome", { room: e.data.room, code: "", meta: null, leader, members, resume: this.me.resume, you: members.find((m) => m.n === n) });
      this.changed();
    } else if (type === "state") {
      this.me.state = e.data;
      this.all("state", { from: this.me.n, data: e.data });
    } else if (type === "send") {
      const more = { from: this.me.n, to: e.to ?? "all", data: e.data };
      if (e.to) this.room.members.get(Number(e.to))?.socket?.tell("message", undefined, more);
      else this.all("message", more);
    } else if (type === "leave") {
      this.room.members.delete(this.me.n);
      this.room.leader = Math.min(...this.room.members.keys());
      this.changed();
      answer("ok");
    }
  }
  close() { this.readyState = 3; }
};

const until = async (what, is) => {
  for (const end = performance.now() + 5000; ; await new Promise((r) => setTimeout(r, 10))) {
    const got = await is();
    if (got === true) return;
    if (performance.now() > end) throw new Error(what + ": " + JSON.stringify(got));
  }
};
async function open(address, width = 900, height = 600) {
  const frame = document.createElement("iframe");
  Object.assign(frame, { width, height, src: address });
  document.body.append(frame);
  await until("a screen opens", () => !!frame.contentWindow.sample);
  const { sample, document: page } = frame.contentWindow;
  const root = () => page.querySelector("webapps-screens").shadowRoot;
  const one = {
    frame, page, screens: sample.screens, pages: sample.pages, root,
    key: (k) => root().querySelector(`[data-k="${k}"]`),
    hit: async (k) => {
      await until("there is " + k, () => !!one.key(k));
      one.key(k).click();
    },
    shows: () => [...page.querySelectorAll("section")].map((s) => s.dataset.scene.slice(-1) + ":" + s.dataset.by).sort().join(" "),
    is: (want) => until("it shows " + want, () => one.shows() === want || one.shows()),
    link: async () => {
      page.querySelector("webapps-screens").shadowRoot.querySelector(".open").click();
      await until("a room opens", () => !!one.screens.link());
      return one.screens.link();
    },
    gone: () => {
      one.screens.leave();
      frame.remove();
    },
  };
  frames.push(one);
  return one;
}
/** As in a tab of its own: these frames are in one, and share its storage. */
const another = (...how) => {
  sessionStorage.clear();
  return open(...how);
};
const assert = (is, what) => { if (!is) throw new Error(what); };
const clear = () => { while (frames.length) frames.pop().frame.remove(); };

const cases = {
  async "each screen chooses what it shows"() {
    const one = await open("/apps/pages/?mine");
    await one.is("1:here");
    assert(rooms.size === 0, "a page by itself opened a room");
    const link = await one.link();
    const two = await open(link);
    assert(two.frame.contentWindow.location.search === "", "what one device's address asks for went along to another");
    assert(!two.frame.contentWindow.location.hash, "the way in stayed in the address");
    assert(two.shows() === "", "it showed something before the person chose");
    await two.hit("here");
    await two.is("1:here");
    await one.hit("show-page-3");
    await one.is("1:here 3:here");
    await two.is("1:here");
    await two.link();
    await until("the other's drawing follows", () => two.root().querySelectorAll(".screen:not(.me) .slot").length === 2);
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
  },
  async "a device steers the screen whose code it scanned, as the room has it"() {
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
  },
  async "a page goes by the room it has, whatever the device or the panes beside it"() {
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
    // One that would go on by itself does, and has a room of its own then.
    const three = await another("/apps/pages/places.html");
    await until("it is offered to join", () => three.root().querySelector(".open").textContent === "Join");
    three.root().querySelector(".open").click();
    await three.hit("alone");
    await three.is("1:here");
    assert(three.screens.n === 0 && !three.root().querySelector("dialog").open, "it is by itself, and nothing is in the way");
    await three.link();
    assert(rooms.size === 2 && one.screens.others.length === 1, "it has a room of its own");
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
  async "everyone has something of their own to play as, and picks another in the sheet"() {
    globalThis.optionsNext = { choices: [["red", "Red car"], ["blue", "Blue car"], ["green", "Green car"]].map(([id, name]) => ({ id, name, picture: "data:," + id })) };
    const one = await open("/apps/pages/places.html"), link = await one.link();
    const has = (screen, want) => until("the choices are " + want, () => {
      const got = screen.screens.now().places.map((p) => p.scene.slice(-1) + ":" + p.choice).join(" ");
      return got === want || got;
    });
    const name = (screen, scene) => screen.key("after-page-" + scene)?.closest(".pick").textContent;
    await has(one, "1:red");
    await one.hit("after-page-1");
    await has(one, "1:blue");
    await until("the sheet says which", () => name(one, 1) === "Blue car" || name(one, 1));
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
    await phone.hit("after-page-1");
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
  async "at a public home, its phones are told how to steer"() {
    const heard = new Promise((done) => addEventListener("message", ({ data }) => data.type === "webapps.controller" && done(data.url), { once: true }));
    const one = await open("/apps/pages/places.html?public");
    const url = await Promise.race([heard, new Promise((r) => setTimeout(r, 3000, "nothing was told"))]);
    assert(/\/apps\/pages\/places\.html#webapps\.screens=[!-~]+~steer$/.test(url), url);
    const phone = await open(url, 390, 700);
    await one.is("1:here device:2");
    assert(phone.screens.now().steers === "page-1" && !phone.root().querySelector("dialog").open, "it steers without being asked");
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
    // Its tab's storage is what it goes back by. These frames are in one tab and share it, so the other page is gone first.
    one.gone();
    await until("it keeps its place", () => JSON.parse(sessionStorage.getItem("webapps.screens"))?.resume === "place2");
    two.frame.contentWindow.sample = undefined;
    two.frame.contentWindow.location.reload();
    await until("it is back", () => two.frame.contentWindow.sample?.screens.n === 2);
    two.page = two.frame.contentWindow.document;
    const shown = () => [...two.frame.contentWindow.document.querySelectorAll("section")].map((s) => s.dataset.scene.slice(-1) + ":" + s.dataset.by).sort().join(" ");
    await until("it shows what it did", () => shown() === "2:here" || shown());
  },
  async "a screen that is cut off keeps its place, and one whose room ended goes on by itself"() {
    const one = await open("/apps/pages/places.html"), two = await open(await one.link());
    await two.hit("here");
    await one.hit("show-all");
    await one.is("1:here 2:");
    const { me, room } = two.screens.n && [...rooms.values()].map((r) => ({ room: r, me: r.members.get(2) }))[0];
    const { socket } = me;
    me.socket = null;
    socket.close();
    socket.onclose({ code: 1006, reason: "" });
    for (const m of room.members.values()) m.socket?.tell("members", one.screens && socket.list.call({ room }));
    assert(!two.screens.send({}) && two.screens.cut, "it says that it isn't sent");
    await two.is("2:here");
    await one.is("1:here 2:");
    await until("it is back by itself", () => !two.screens.cut && two.screens.n === 2);
    await one.is("1:here 2:");
    me.socket.close();
    me.socket.onclose({ code: 4002, reason: "ended" });
    await two.is("1:here");
    assert(two.screens.n === 0 && two.screens.leading, "it is by itself");
    await until("it says so", () => two.root().querySelector("[role=status]")?.textContent.includes("gone"));
    assert(!sessionStorage.getItem("webapps.screens")?.includes("place2"), "it doesn't go back there");
  },
  async "the sheet keeps the keys, closes with Escape and says when a link leads nowhere"() {
    const lost = await open("/apps/pages/#keep=1&webapps.screens=none~invite~~1~");
    await until("it says so", () => lost.root().querySelector("[role=status]")?.textContent.includes("join") || lost.root().querySelector("[role=status]")?.textContent);
    await lost.is("1:here");
    assert(lost.frame.contentWindow.location.hash === "#keep=1", "the app's own part of the address went");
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
    await run();
    clear();
    rooms.clear();
  }
  result.textContent = "passed";
} catch (err) {
  result.textContent = doing + ": " + (err?.stack ?? err);
}
clear();
document.body.append(result);
document.getElementById("pending").src = "data:,"; // the page has loaded
