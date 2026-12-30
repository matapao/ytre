// The smallest app on several screens: four pages that anyone may write on. What it is about is all here, and
// nothing of screens, codes, places or devices.
import { openScreens } from "/.webapps/screens.js";

// On places.html each page belongs to whoever takes it. The tests use it.
const single = location.pathname.endsWith("/places.html");
const scenes = [1, 2, 3, 4].map((n) => ({ id: "page-" + n, mark: String(n), name: "Page " + n, single }));

// Each page is whole, with how often it was changed and by whom. The later one wins, so everyone ends up with the same.
const pages = Object.fromEntries(scenes.map(({ id }) => [id, { text: "", stars: 0, turn: 0, by: 0 }]));
const later = (a, b) => a.turn > b.turn || (a.turn === b.turn && a.by > b.by);

const parts = new Map();
const nameOf = (id) => scenes.find((s) => s.id === id).name;
function show(id) {
  const part = parts.get(id);
  if (!part) return;
  if (part.text.value !== pages[id].text) part.text.value = pages[id].text;
  part.stars.textContent = "★".repeat(pages[id].stars);
}
function change(id, change) {
  Object.assign(pages[id], change, { turn: pages[id].turn + 1, by: screens.n });
  show(id);
  screens.send({ [id]: pages[id] });
}
/** A page, to write on or to read, and on a device that steers one a button. */
function view(id, as) {
  const title = document.createElement("h1");
  if (as === "steer") {
    const steer = document.createElement("div");
    const star = document.createElement("button");
    title.textContent = nameOf(id);
    star.textContent = "Add a star";
    star.onclick = () => screens.steer({});
    steer.id = "steer";
    steer.append(title, star);
    return steer;
  }
  const section = document.createElement("section");
  const stars = document.createElement("span");
  const text = document.createElement("textarea");
  title.append(nameOf(id) + " ", stars);
  stars.className = "stars";
  text.setAttribute("aria-label", nameOf(id));
  text.placeholder = "Write here";
  text.readOnly = as === "look";
  text.oninput = () => change(id, { text: text.value });
  section.append(title, text);
  parts.set(id, { section, text, stars });
  show(id);
  return section;
}
function draw({ places }) {
  for (const { scene, by } of places) Object.assign(parts.get(scene).section.dataset, { scene, by: by.join(" ") });
}

let screens = { n: 0, send: () => false };
screens = await openScreens({ scenes, view, draw, steer: true, ...globalThis.sampleOptions });
screens.on("message", ({ data }) => {
  for (const [id, page] of Object.entries(data)) if (pages[id] && later(page, pages[id])) Object.assign(pages[id], page), show(id);
});
screens.on("steer", ({ scene }) => change(scene, { stars: pages[scene].stars + 1 }));
// Whoever comes is told everything, by whoever leads. A page that was away tells what it did meanwhile.
let known = "";
screens.on("members", ({ members }) => {
  const now = members.filter((m) => m.connected).map((m) => m.n).join();
  if (now !== known && now) screens.send(pages);
  known = now;
});
if (screens.n) screens.send(pages);
globalThis.sample = { screens, pages };
