// The ways to use an app of a public home: on the device itself, with a phone as its controller, and with others. Each has one
// line, which is always there. Where one of its apps has a film of all three, each opens what it says of them larger.

import { h, icon } from "./dom.js";
import { WAYS, partsOf, see } from "./glance.js";
import type { App } from "./home.js";
import { icons } from "./icons.js";
import { roomForCode } from "./steer.js";
import { w } from "./words.js";

/** codes is whether phones can steer this home, as they can't where it is on a phone itself. */
export function story(apps: readonly App[], codes: boolean): HTMLElement {
  const room = roomForCode(), scan = h("span"), shown = apps.find((app) => partsOf(app).length === WAYS.length);
  const say = (): void => { scan.textContent = w(codes && room.matches ? "storyScan" : "storyPhone"); };
  say();
  room.addEventListener("change", say);
  const lines = { here: h("span", { text: w("storyOpen") }), controller: scan, others: h("span", { text: w("storyJoin") }) };
  return h("section", { class: "story", "aria-labelledby": "story-title" }, h("h2", { id: "story-title", text: w("storyTitle") }),
    h("ul", {}, WAYS.map(({ way, sign, name }) => {
      const says = [icon(sign), h("span", {}, h("strong", { text: w(name) }), " ", lines[way])];
      if (!shown) return h("li", {}, h("div", {}, says));
      const button: HTMLElement = h("button", { type: "button", onclick: () => see(shown, way, button) }, says, icon(icons.play, "icon story-play"));
      return h("li", {}, button);
    })));
}
