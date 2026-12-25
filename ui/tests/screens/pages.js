// The smallest app on several screens: four pages that anyone may write on. What it is about is all here, and
// nothing of screens, codes, places or devices.
import { openScreens } from "/.webapps/screens.js";

// On places.html the same pages belong to whoever takes one, as the places in a game do. The tests use it.
const single = location.pathname.endsWith("/places.html");
const scenes = [1, 2, 3, 4].map((n) => ({ id: "page-" + n, mark: String(n), name: "Page " + n, single }));

// Each page is whole, with how often it was changed and by whom. The later one wins, so everyone ends up with the same.
const pages = Object.fromEntries(scenes.map(({ id }) => [id, { text: "", stars: 0, turn: 0, by: 0 }]));
const later = (a, b) => a.turn > b.turn || (a.turn === b.turn && a.by > b.by);

const parts = new Map();
const steer = document.getElementById("steer");
let steers = null;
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
function draw(now) {
  steers = now.steers;
  steer.hidden = !steers;
  if (steers) steer.querySelector("h1").textContent = scenes.find((s) => s.id === steers).name;
  for (const [id, part] of parts) if (!now.places.some((p) => p.scene === id)) part.section.remove(), parts.delete(id);
  for (const place of now.places) {
    let part = parts.get(place.scene);
    if (!part) {
      const section = document.createElement("section");
      const title = document.createElement("h1");
      const stars = document.createElement("span");
      const text = document.createElement("textarea");
      title.append(scenes.find((s) => s.id === place.scene).name + " ", stars);
      stars.className = "stars";
      text.setAttribute("aria-label", title.textContent);
      text.placeholder = "Write here";
      text.oninput = () => change(place.scene, { text: text.value });
      section.append(title, text);
      document.body.append(section);
      parts.set(place.scene, part = { section, text, stars });
    }
    for (const [side, px] of [["left", place.x], ["top", place.y], ["width", place.width], ["height", place.height]]) part.section.style[side] = px + "px";
    part.text.readOnly = !place.acts;
    part.section.dataset.by = place.by.join(" ");
    part.section.dataset.scene = place.scene;
    show(place.scene);
  }
}

let screens = { n: 0, send: () => false };
screens = await openScreens({ scenes, draw, steer: true, ...globalThis.sampleOptions });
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
steer.querySelector("button").onclick = () => screens.steer({});
globalThis.sample = { screens, pages };
