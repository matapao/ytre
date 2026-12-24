// What the home a web app is installed in offers it, in one file. Copy it into the app and import what you need. Where
// there is no such home, as on an ordinary web server, everything here does nothing and the app plays on.
const lib = (name) => import(/* @vite-ignore */ `/.webapps/${name}.js`).catch(() => null);
const words = new URLSearchParams(location.hash.slice(1));
const id = /^\/apps\/([a-z0-9-]+)\//.exec(location.pathname)?.[1];
const store = {
  get: (k) => { try { return JSON.parse(sessionStorage.getItem(k)); } catch { return null; } },
  set: (k, v) => { try { sessionStorage.setItem(k, JSON.stringify(v)); } catch { /* only for a page loaded again */ } },
};
if (words.get("token")) store.set("webapps-token", words.get("token"));
const token = words.get("token") || store.get("webapps-token");

// ---- Saving: one JSON document for the app, kept on the person's computer ----

let tag = "";
const document_ = (method, body) => fetch(`/shell/apps/${id}/state`, {
  method, body, headers: { Authorization: "Bearer " + token, ...(method === "PUT" && { "If-Match": tag, "Content-Type": "application/json" }) },
});
/** The saved document; null when nothing is saved, undefined when it can't be read here (then use localStorage). */
export async function load() {
  if (!id || !token) return undefined;
  const answer = await document_("GET").catch(() => null);
  if (!answer?.ok) return undefined;
  tag = answer.headers.get("ETag") ?? "";
  return answer.json();
}
/** Saves change(document), read again if another page saved first. False: it wasn't saved, so tell the person. */
export async function save(change) {
  for (let i = 0; i < 4; i++) {
    const now = await load();
    if (now === undefined) return false;
    const answer = await document_("PUT", JSON.stringify(change(now))).catch(() => null);
    if (answer?.ok) { tag = answer.headers.get("ETag") ?? tag; return true; }
    if (answer?.status !== 412) return false;
  }
  return false;
}

// ---- Rooms: messages between the app's pages on several devices ----

/** A room this page opens, or comes back to after a reload, and the address that lets others in to it. */
async function room(page, size, on) {
  const [api, qr] = await Promise.all([lib("rooms"), lib("qr")]);
  if (!api) return null;
  const kept = "webapps-room " + page;
  let rooms, stopOffer, shown;
  async function connect() {
    rooms = await api.connect();
    rooms.on("message", ({ from, data }) => on.message?.(from, data));
    rooms.on("members", () => on.members?.(rooms));
    rooms.on("connection", ({ connected }) => on.connection?.(connected));
    rooms.on("closed", () => { store.set(kept, null); setTimeout(() => start().catch(() => {}), 1000); });
  }
  async function start() {
    await connect();
    let door = store.get(kept);
    if (door) {
      try { door.resume = (await rooms.join({ room: door.room, resume: door.resume, key: door.key })).resume; }
      catch { door = null; rooms.end(); await connect(); }
    }
    if (!door) {
      const { room, owner, invite, key } = await rooms.open({ ...size, sealed: api.canSeal() });
      const { resume } = await rooms.join({ room, owner });
      door = { room, invite, key, resume };
    }
    store.set(kept, door);
    if (shown !== undefined) rooms.state(shown);
    const url = new URL(page, location.href);
    url.hash = new URLSearchParams({ room: door.room, invite: door.invite, ...(door.key && { key: door.key }) });
    stopOffer?.();
    // "" while no other device can reach the app. The link can change, so draw it each time.
    stopOffer = api.offer(url.href, (link) => on.code?.(link && qr ? qr.qrImage(link, "#fff") : "", link));
    on.members?.(rooms);
    on.open?.(url.href);
  }
  await start();
  return { get rooms() { return rooms; }, state(value) { shown = value; rooms.state(value); } };
}
/** Joins the room this page's address names; null when it names none. */
async function guest(as, on) {
  const door = Object.fromEntries(["room", "invite", "key"].map((k) => [k, words.get(k) ?? undefined]));
  if (!door.room || !door.invite) return null;
  const api = await lib("rooms");
  if (!api) return null;
  const rooms = await api.connect();
  rooms.on("message", ({ from, data }) => on.message?.(from, data));
  rooms.on("members", () => on.members?.(rooms));
  rooms.on("state", ({ from, data }) => on.state?.(from, data));
  rooms.on("connection", ({ connected }) => on.connection?.(connected));
  rooms.on("closed", () => on.closed?.());
  await rooms.join({ ...door, ...as });
  on.members?.(rooms);
  return rooms;
}

// ---- Phones that steer this screen ----

/** On the screen. onCode(image, link): show image (an <img> src) as the code to scan, and hide it when it is "".
 *  onInput(phone, {axes, buttons}): what a phone holds now; phone is 0 for the first. onPhones(count): how many are there.
 *  Null where that isn't offered. show(layout) says what the phones draw, now and whenever it changes. */
export async function phones({ onCode, onInput, onPhones, layout, page = "controls.html", most = 8 }) {
  const seats = [];
  const none = { axes: [0, 0, 0, 0], buttons: [] };
  const letGo = () => seats.forEach((n, i) => n && onInput(i, none));
  const line = await room(page, { participants: 1, observers: Math.max(16, most) }, {
    code: onCode,
    message(from, data) {
      const seat = seats.indexOf(from);
      if (seat >= 0 && Array.isArray(data?.axes) && Array.isArray(data.buttons)) onInput(seat, data);
    },
    members(rooms) {
      const here = rooms.members.filter((m) => m.observer && m.connected).map((m) => m.n);
      seats.forEach((n, i) => { if (n && !here.includes(n)) { seats[i] = 0; onInput(i, none); } });
      for (const n of here) {
        if (seats.includes(n)) continue;
        const free = seats.indexOf(0);
        if (free >= 0) seats[free] = n;
        else if (seats.length < most) seats.push(n);
      }
      onPhones?.(seats.filter(Boolean).length);
    },
    connection: (up) => up || letGo(),
    // A public home, such as webapps.sh, shows these controls on the phones it has paired itself.
    async open(url) {
      const home = (await fetch(location.href, { method: "HEAD" }).catch(() => null))?.headers.get("WebApps-Home");
      if (home && parent !== self) parent.postMessage({ type: "webapps.controller", url }, home);
    },
  });
  if (line && layout) line.state(layout);
  return line && { show: (next) => line.state(next) };
}
/** On the phone (controls.html has it). onLayout(layout) is what the screen asks for. Null: scan the code again. */
export async function steering({ onLayout, onState }) {
  const screen = (rooms) => rooms.members.find((m) => !m.observer);
  const look = (rooms) => { const m = screen(rooms); if (m?.state) onLayout(m.state); onState(m?.connected ? "on" : "waiting"); };
  const rooms = await guest({ observer: true }, {
    members: look, state: (_, data) => data && onLayout(data),
    connection: (up) => up || onState("waiting"), closed: () => onState("ended"),
  });
  return rooms && { send(input) { const m = screen(rooms); if (m?.connected) try { rooms.send(input, { to: m.n }); } catch { /* it is away */ } } };
}

// ---- Several screens in one game ----

/** The first page opens a room. Another device opens the same page by the code, and joins. onData(player, data) is what
 *  another player shared; onPlayers(list, me, leading). share(data) goes to everyone else: send the whole pose or state,
 *  10 to 20 times a second at most. The leader decides what has to be decided once (time, scores, who starts). */
export async function together({ onCode, onData, onPlayers, most = 4, page = "index.html" }) {
  let line;
  const on = { code: onCode, message: onData, members: (r) => onPlayers?.(r.members.filter((m) => m.connected).map((m) => m.n), r.you?.n, r.leading) };
  const joined = await guest({}, on);
  if (!joined) line = await room(page, { participants: most, observers: 0 }, on);
  const rooms = () => joined ?? line?.rooms;
  if (!rooms()) return null;
  return { share(data) { try { rooms().send(data, { to: "all" }); } catch { /* away for a moment */ } }, get leading() { return rooms().leading; } };
}

// ---- Ways in to a game that is already written: give either of them each input from phones() ----

/** The game reads gamepads: phone i becomes one the browser lists, beside those that are really there. */
export function asGamepad() {
  const real = navigator.getGamepads?.bind(navigator) ?? (() => []);
  const pads = [];
  Object.defineProperty(navigator, "getGamepads", { configurable: true, value: () => [...pads.filter(Boolean), ...[...real()].filter(Boolean)].map((p, index) => (p.phone ? { ...p, index } : p)) });
  return (i, { axes, buttons }) => {
    const fresh = !pads[i];
    pads[i] = { phone: true, id: "Phone " + (i + 1), index: i, connected: true, mapping: "standard", timestamp: performance.now(), axes,
      buttons: Array.from({ length: 17 }, (_, k) => ({ value: buttons[k] ?? 0, pressed: (buttons[k] ?? 0) > 0.5, touched: (buttons[k] ?? 0) > 0 })) };
    if (fresh) window.dispatchEvent(Object.assign(new Event("gamepadconnected"), { gamepad: pads[i] }));
  };
}
/** The game reads the keyboard: keys are held as the phone holds its sticks and buttons. map: {"axis0-": "KeyA", "axis0+": "KeyD",
 *  "button0": "Space"}, by KeyboardEvent.code. A half-pushed stick taps the key in proportion, so steering stays gentle. */
export function asKeys(map, target = document.body) {
  const KEY = { Space: " ", ShiftLeft: "Shift", ShiftRight: "Shift", ControlLeft: "Control", Enter: "Enter", Escape: "Escape", Tab: "Tab" };
  const CODE = { " ": 32, Shift: 16, Control: 17, Enter: 13, Escape: 27, Tab: 9, ArrowLeft: 37, ArrowUp: 38, ArrowRight: 39, ArrowDown: 40 };
  const held = new Set(), want = {};
  const press = (code, down) => {
    if (down === held.has(code)) return;
    held[down ? "add" : "delete"](code);
    const key = KEY[code] ?? code.replace(/^(Key|Digit)/, "").toLowerCase();
    const keyCode = CODE[key] ?? key.toUpperCase().charCodeAt(0);
    target.dispatchEvent(new KeyboardEvent(down ? "keydown" : "keyup", { code, key, keyCode, which: keyCode, bubbles: true, cancelable: true }));
  };
  const tick = () => {
    const at = (performance.now() % 100) / 100;
    for (const [code, amount] of Object.entries(want)) press(code, amount > 0.9 || (amount > 0.12 && at < amount));
  };
  setInterval(tick, 16);
  return (_phone, { axes, buttons }) => {
    for (const code of Object.values(map)) want[code] = 0;
    for (const [from, code] of Object.entries(map)) {
      const [, kind, n, sign] = /^(axis|button)(\d+)([+-]?)$/.exec(from);
      const value = kind === "button" ? buttons[n] ?? 0 : Math.max(0, (axes[n] ?? 0) * (sign === "-" ? -1 : 1));
      want[code] = Math.max(want[code], value);
    }
    tick();
  };
}
