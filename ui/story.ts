// How one uses an app of a public home: on the device itself, with a phone as its controller, and with others. Nothing moves
// by itself. Where one of its apps has a film with those parts, each of the three is a button that shows that part of it.

import { h, icon } from "./dom.js";
import { PARTS, parted, see } from "./glance.js";
import type { App } from "./home.js";
import { icons } from "./icons.js";
import { roomForCode } from "./steer.js";
import { w } from "./words.js";

/** codes is whether phones can steer this home, as they can't where it is on a phone itself. */
export function story(apps: readonly App[], codes: boolean): HTMLElement {
  const room = roomForCode(), scan = h("p");
  const say = (): void => { scan.textContent = w(codes && room.matches ? "storyScan" : "storyPhone") + " " + w("storyControls"); };
  say();
  room.addEventListener("change", say);
  const shown = apps.find(parted);
  const ways = [
    { sign: icons.desktop, name: w("storyHere"), text: h("p", { text: w("storyOpen") }) },
    { sign: icons.controller, name: w("storySteer"), text: scan },
    { sign: icons.people, name: w("storyOthers"), text: h("p", { text: w("storyJoin") }) },
  ];
  return h("section", { class: "story", "aria-labelledby": "story-title" }, h("h2", { id: "story-title", text: w("storyTitle") }),
    h("ul", {}, ways.map(({ sign, name, text }, n) => h("li", {}, h("h3", {}, icon(sign), name), text,
      shown ? h("button", { type: "button", "aria-label": w("storySee") + ": " + name, onclick: () => see(shown, PARTS[n]) }, icon(icons.play), w("storySee")) : null))));
}
