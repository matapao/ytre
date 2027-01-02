// The ways to use the web apps of a public home, each on a card. One that an app's film has a part for has a picture of it, and
// shows it larger when it is pressed. Two are drawn here: an older phone as the controller, and the person's own computer.
// Nothing of it moves by itself.

import { h, icon } from "./dom.js";
import { WAYS, partsOf, see, type Way } from "./glance.js";
import type { App } from "./home.js";
import { icons } from "./icons.js";
import { roomForCode } from "./steer.js";
import { w } from "./words.js";

/** A picture, a name and what is said of it. */
const card = (picture: HTMLElement, name: HTMLElement | string, says: HTMLElement | string): HTMLElement =>
  h("li", {}, picture, h("div", {}, h("h3", {}, name), h("p", {}, says)));

/** A device of no make in particular, with the sign of Wi-Fi over it, and on it what an app or the home has for it. */
const device = (kind: "phone" | "computer", ...shows: HTMLElement[]): HTMLElement =>
  h("span", { class: "story-picture story-" + kind }, icon(icons.wifi), h("span", {}, shows));

/** The app that shows a way in its film. Those that do take turns from one way to the next, so that more of them are seen. */
function showing(apps: readonly App[], way: Way): App | undefined {
  const able = apps.filter((app) => partsOf(app).some((part) => part.way === way));
  return able[WAYS.findIndex((it) => it.way === way) % able.length];
}

function wayCard(apps: readonly App[], way: Way, says: HTMLElement | string): HTMLElement {
  const { sign, name } = WAYS.find((it) => it.way === way)!, app = showing(apps, way);
  const shot = app && (app.shots?.[partsOf(app).findIndex((part) => part.way === way)] ?? app.shots?.[0]);
  const picture = h("span", { class: "story-picture" }, icon(sign), app ? icon(icons.play, "icon story-play") : null);
  // It lies over the sign, which is there without it.
  if (shot) picture.prepend(h("img", { src: shot, alt: "", onerror: (e) => (e.target as Element).remove() }));
  if (!app) return card(picture, w(name), says);
  // The button is as large as the card (shell.css), and says what it shows to whoever doesn't see the picture. The whole card
  // comes into view with the keys, where the browser would do with a part of it.
  const button: HTMLElement = h("button", { type: "button", "aria-haspopup": "dialog", onclick: () => see(app, way, it),
    onfocus: () => { if (button.matches(":focus-visible")) it.scrollIntoView({ block: "nearest", inline: "nearest" }); } },
  w(name), h("span", { class: "visually-hidden", text: ". " + w("seeApp", app.name || app.id) }));
  const it = card(picture, button, says);
  return it;
}

/** codes says whether phones can steer this home, as they can't where it is on a phone itself. downloads says whether it has
 *  ytre to download: here, below the cards, or only where it is opened on a computer. */
export function story(apps: readonly App[], codes: boolean, downloads: "here" | "there" | ""): HTMLElement {
  const room = roomForCode(), scan = h("span");
  const say = (): void => { scan.textContent = w(!codes ? "storyPhone" : room.matches ? "storyScan" : "storyShow"); };
  say();
  room.addEventListener("change", say);
  const pad = [showing(apps, "controller"), ...apps].find((app) => app?.controller)?.controller;
  return h("section", { class: "story", "aria-labelledby": "story-title" }, h("h2", { id: "story-title", text: w("storyTitle") }),
    h("ul", { role: "list" },
      wayCard(apps, "here", w("storyOpen")),
      wayCard(apps, "controller", scan),
      card(device("phone", pad ? h("img", { src: pad, alt: "" }) : icon(icons.controller)), w("storyOld"), w("storyOldSays")),
      wayCard(apps, "others", w("storyJoin")),
      apps.length > 1 ? wayCard(apps, "split", w(codes ? "storySplit" : "storySplitThere")) : null,
      downloads ? card(device("computer", ...apps.filter((app) => app.icon).slice(0, 3).map((app) => h("img", { src: app.icon, alt: "" }))),
        w("storyOwn"), w(downloads === "here" ? "storyOwnHere" : "storyOwnThere")) : null));
}
