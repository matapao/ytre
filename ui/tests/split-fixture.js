// A split in a page, with what a person does to it: dragging a line and the handle, moving panes in the menu's picture,
// and the same with the keys alone.
import { openPicture, openSplit } from "/split.js";

const assert = (is, what) => { if (!is) throw new Error(what); };
const same = (got, want, what) => assert(JSON.stringify(got) === JSON.stringify(want), `${what}: ${JSON.stringify(got)}, not ${JSON.stringify(want)}`);
const soon = () => new Promise((r) => setTimeout(r, 40));
const NAMES = ["a", "b", "c", "d", "e"];
let area;
/** Panes with an element each, as an app's or the shell's own. */
const panes = (...ids) => ids.map((id) => {
  let element = document.getElementById("pane-" + id);
  if (!element) {
    element = document.createElement("div");
    element.id = "pane-" + id;
    area.append(element);
  }
  return { id, name: "Pane " + id.toUpperCase(), element };
});
/** A split of an area of that size, and what it told of itself. */
function open({ width = 800, height = 400, ...o } = {}) {
  area = document.createElement("div");
  Object.assign(area.style, { position: "relative", width: width + "px", height: height + "px" });
  document.body.append(area);
  const told = { laid: [], changed: [] }, before = document.querySelectorAll("webapps-split").length;
  const split = openSplit({ area, draw: (laid) => told.laid.push(laid), changed: (now) => told.changed.push(now), ...o });
  const root = document.querySelectorAll("webapps-split")[before].shadowRoot;
  const one = {
    split, told, root, area, line: (i = 0) => root.querySelectorAll(".line")[i], handle: root.querySelector(".handle"), dialog: root.querySelector("dialog"),
    key: (k) => root.querySelector(`[data-k="${k}"]`),
    hit: (k) => { assert(one.key(k), "there is no " + k); one.key(k).click(); },
    /** Where each pane is: from the left, the top, its width and height. */
    lies: () => (told.laid.at(-1) ?? []).map((l) => [l.id, l.x, l.y, l.width, l.height, ...(l.turned ? ["turned"] : [])].join(" ")),
  };
  return one;
}
// A pointer of the page's own can't be captured, as only the browser has those it knows.
Element.prototype.setPointerCapture = Element.prototype.releasePointerCapture = () => {};
Element.prototype.hasPointerCapture = () => false;
/** Presses an element, goes to places in its area, in percent of it, and lets go. `held`: what is so on the way. */
function drag(on, over, ...places) {
  const held = typeof places.at(-1) === "function" ? places.pop() : () => {};
  const box = over.getBoundingClientRect(), from = on.getBoundingClientRect();
  // Another finger may be on the page already: this one isn't the first.
  const at = (type, x, y) => on.dispatchEvent(new PointerEvent(type, { bubbles: true, composed: true, cancelable: true, isPrimary: false, pointerId: 2, button: 0, clientX: x, clientY: y }));
  at("pointerdown", from.x + from.width / 2, from.y + from.height / 2);
  for (const [x, y] of places) at("pointermove", box.x + box.width * x / 100, box.y + box.height * y / 100);
  held();
  const [x, y] = places.at(-1);
  at("pointerup", box.x + box.width * x / 100, box.y + box.height * y / 100);
}
const press = (on, key, o = {}) => on.dispatchEvent(new KeyboardEvent("keydown", { key, bubbles: true, composed: true, cancelable: true, ...o }));

const cases = {
  "panes lie to the pixel where the page is told, and their elements with them"() {
    const { split, lies, told, handle, line } = open({ width: 801 });
    assert(handle.hidden && !line(), "one alone has a line");
    split.show(panes("a"));
    same(lies(), ["a 0 0 801 400"], "one fills it");
    assert(handle.hidden && !line(), "one alone has a line");
    split.show(panes("a", "b", "c"), { layout: "cols", sizes: [33.3, 33.3, 33.4] });
    same(lies(), ["a 0 0 267 400", "b 267 0 266 400", "c 533 0 268 400"], "with no gap where two meet");
    const box = document.getElementById("pane-b").getBoundingClientRect();
    assert(Math.abs(box.width - 266.7) < 0.2 && box.height === 400, "its element is there");
    same(split.now, { layout: "cols", sizes: [33.3, 33.3, 33.4], panes: ["a", "b", "c"] }, "how they lie");
    split.show([]);
    assert(told.laid.length === 2 && handle.hidden, "nothing is nowhere");
  },
  "a line follows the pointer over what is under it, and is told of once it is let go"() {
    const { split, told, area, line, root, lies } = open();
    split.show(panes("a", "b"));
    const shield = root.querySelector(".shield");
    drag(line(), area, [40, 50], [30, 20], () => {
      assert(!shield.hidden && shield.getBoundingClientRect().width === 800, "a pane under it would take the pointer");
      same(told.changed, [], "it is on its way");
      same(lies(), ["a 0 0 240 400", "b 240 0 560 400"], "it follows");
    });
    assert(shield.hidden, "the panes are covered");
    same(told.changed, [{ layout: "cols", sizes: [30, 70], panes: ["a", "b"] }], "told once");
    drag(line(), area, [-20, 50]);
    same(split.now.sizes, [10, 90], "a pane keeps some of it");
    // A press that goes nowhere opens the menu, and one that moved doesn't.
    const { dialog } = { dialog: root.querySelector("dialog") };
    line().click();
    assert(!dialog.open, "the drag opened the menu");
    drag(line(), area, [10.2, 50]);
    line().click();
    assert(dialog.open && root.querySelector("[type=range]").value === "10", "a press didn't");
    split.close();
    // A pane that goes meanwhile ends it.
    drag(line(), area, [40, 50], () => split.show(panes("a")));
    assert(shield.hidden && told.changed.length === 2, "it was told of a line that went");
  },
  async "after a line was moved, its handle still answers the keyboard"() {
    const { split, area, handle, dialog } = open();
    split.show(panes("a", "b"));
    drag(handle, area, [30, 50]);
    handle.click();
    assert(!dialog.open, "the drag opened the menu");
    await soon();
    handle.click(); // as Enter does
    assert(dialog.open, "it does nothing any more");
  },
  "a line stops where a pane would have less than the app needs, and the menu has no such layout"() {
    const { split, area, line, key, hit } = open({ width: 800, height: 900, least: 320, one: true });
    split.one = false;
    split.show(panes("a", "b"));
    drag(line(), area, [3, 50]);
    same([split.now.layout, split.now.sizes, line().getAttribute("aria-valuemin")], ["rows", [50, 50], "35.6"], "they are stacked in an upright area");
    split.lay("cols");
    drag(line(), area, [3, 50]);
    same([split.now.sizes, line().getAttribute("aria-valuemin")], [[40, 60], "40"], "320 of 800");
    press(line(), "Home");
    same(split.now.sizes, [40, 60], "the keys go no further");
    split.show(panes("a", "b", "c"));
    split.open();
    same(["one", "cols", "rows", "grid", "main-top"].map((l) => !!key("place-" + l)), [true, false, false, true, true], "three across have 267, and three down 300");
    hit("done");
    area.style.height = "500px";
    split.show(panes("a", "b"));
    split.lay("cols");
    split.open();
    same(["one", "cols", "rows"].map((l) => !!key("place-" + l)), [true, true, false], "one way, and all in one picture");
    split.close();
    area.style.width = "500px";
    split.show(panes("a", "b"));
    drag(line(), area, [3, 50]);
    split.open();
    same([split.now.sizes, key("place-cols") && key("place-rows") && true], [[10, 90], true], "an area with room for neither way has both");
    split.close();
    area.style.width = "1000px";
    split.show(panes("a", "b"));
    same([line().style.left, split.now.sizes], ["32%", [10, 90]], "with room for it again each has what it needs, and what was chosen is kept");
  },
  async "the page is told when the menu lies over it, and has the keys again unless they opened it"() {
    const over = [], { split, handle, line, root, hit } = open({ over: (is) => over.push(is) });
    split.show(panes("a", "b"));
    // The browser knows what was pressed last by its own events alone, and here there are none.
    const matches = Element.prototype.matches;
    for (const [typed, on] of [[false, handle], [true, line()]]) {
      Element.prototype.matches = function (what) { return what === ":focus-visible" ? typed : matches.call(this, what); };
      on.click();
      hit("done");
      await soon();
      assert(root.activeElement === (typed ? on : null), typed ? "the keyboard is lost" : "Space would open it again");
    }
    Element.prototype.matches = matches;
    same(over, [true, false, true, false], "it is told each time");
  },
  "where the handle is, for what a page has round it"() {
    const { split, area, handle } = open();
    split.show(panes("a"));
    same(split.grip, null, "one alone has none");
    split.show(panes("a", "b", "c", "d"));
    drag(handle, area, [25, 75]);
    same(split.grip, [200, 300], "in pixels");
    split.handle = false;
    same(split.grip, null, "it isn't shown");
  },
  "the panes have their new size as the page hears of its own"() {
    const { split, area, lies, told } = open();
    split.show(panes("a", "b"));
    const before = told.laid.length;
    dispatchEvent(new Event("resize"));
    same(told.laid.length, before, "nothing changed");
    area.style.width = "600px";
    dispatchEvent(new Event("resize"));
    same(lies(), ["a 0 0 300 400", "b 300 0 300 400"], "a frame would be a picture late");
    split.end();
    area.style.width = "500px";
    dispatchEvent(new Event("resize"));
    same(told.laid.length, before + 1, "it is gone");
  },
  "the handle moves the lines that meet in it"() {
    const { split, area, handle, lies } = open();
    split.show(panes("a", "b", "c", "d"));
    same(split.now.layout, "grid", "four lie in a grid");
    drag(handle, area, [25, 75]);
    same(lies(), ["a 0 0 200 300", "b 200 0 600 300", "c 0 300 200 100", "d 200 300 600 100"], "both went");
    assert(handle.style.left === "25%" && handle.style.top === "75%", "it is where they meet");
  },
  "the keys move a line, and open the menu with where it is"() {
    const { split, line, root, dialog, key, hit, told } = open();
    split.show(panes("a", "b"));
    line().focus();
    press(line(), "ArrowRight");
    press(line(), "ArrowRight", { shiftKey: true });
    same(split.now.sizes, [62, 38], "two and ten");
    press(line(), "End");
    press(line(), "ArrowUp");
    press(line(), "Home", { metaKey: true });
    same(split.now.sizes, [90, 10], "as far as it goes, and nothing by a key that isn't its own");
    same([...["valuenow", "valuemin", "valuemax", "valuetext", "orientation", "label"]].map((n) => line().getAttribute("aria-" + n)), ["90", "10", "90", "90%", "vertical", "Width of Pane A"], "it says what it is");
    press(line(), "Enter");
    const range = root.querySelector("[type=range]");
    assert(dialog.open && range.value === "90", "the menu has it");
    const before = told.changed.length;
    range.focus();
    range.value = "20";
    range.dispatchEvent(new Event("input"));
    assert(split.now.sizes[0] === 20 && told.changed.length === before, "it is told while it moves");
    range.dispatchEvent(new Event("change"));
    assert(told.changed.length === before + 1 && root.activeElement === key("size-0"), "it wasn't told, or the keyboard went from it");
    hit("done");
    assert(!dialog.open && root.activeElement === line(), "the keyboard is lost");
  },
  async "a pane is moved in the picture by dragging it onto another, or by Swap"() {
    const { split, hit, key, root, lies, told } = open();
    split.show(panes("a", "b"));
    split.open();
    drag(key("pane-a"), root.querySelector(".board"), [80, 50], () => assert(key("pane-b").classList.contains("over"), "where it would go isn't shown"));
    same(split.now.panes, ["b", "a"], "they changed places");
    same(lies(), ["b 0 0 400 400", "a 400 0 400 400"], "and lie so");
    await soon();
    hit("swap");
    same(split.now.panes, ["a", "b"], "with two there is but one to swap with");
    split.show(panes("a", "b", "c"));
    drag(key("pane-a"), root.querySelector(".board"), [250, 50]);
    same(split.now.panes, ["a", "b", "c"], "beside the picture is nowhere");
    await soon();
    hit("pane-b");
    hit("swap");
    assert(root.querySelectorAll(".aim").length === 2 && root.textContent.includes("Swap Pane B with …"), "it doesn't say that another is to be pressed");
    hit("pane-c");
    same(split.now.panes, ["a", "c", "b"], "the next that is pressed");
    assert(key("pane-b").getAttribute("aria-pressed") === "true" && !root.querySelector(".aim"), "it is chosen still, and nothing waits");
    hit("swap");
    hit("swap");
    hit("pane-a");
    same(split.now.panes, ["a", "c", "b"], "pressed again, Swap is off");
    same(told.changed.at(-1), { layout: "grid", sizes: [50, 50], panes: ["a", "c", "b"] }, "it is told");
  },
  async "the menu is not drawn anew while something in it is held"() {
    const { split, key, root, dialog } = open();
    split.show(panes("a", "b"));
    split.open();
    const tile = key("pane-a");
    drag(tile, root.querySelector(".board"), [30, 50], () => {
      split.show(panes("a", "b", "c"));
      assert(key("pane-a") === tile, "it went from under the finger");
    });
    await soon();
    assert(key("pane-c") && dialog.open, "what changed meanwhile isn't there");
  },
  async "each device keeps how a person has so many panes, upright, low and neither, under the app's own name for it"() {
    const first = open({ keep: "board" });
    first.split.show(panes("a", "b"));
    first.split.open();
    first.hit("place-rows");
    first.hit("swap");
    drag(first.line(), first.area, [50, 25]);
    first.split.show(panes("a", "b", "c"));
    same(first.split.now, { layout: "grid", sizes: [50, 50], panes: ["b", "a", "c"] }, "three have a way of their own, in the order they were put");
    first.split.end();
    assert(!first.area.querySelector("webapps-split") && document.getElementById("pane-a"), "its panes are the page's own");
    const again = open({ keep: "board" }), other = open({ keep: "other" }), none = open();
    for (const { split } of [again, other, none]) split.show(["a", "b"].map((id) => ({ id, name: id })));
    same(again.split.now, { layout: "rows", sizes: [25, 75], panes: ["b", "a"] }, "as it was left");
    for (const { split } of [other, none]) same(split.now, { layout: "cols", sizes: [50, 50], panes: ["a", "b"] }, "another's");
    again.area.style.width = "300px";
    await soon();
    same([again.split.now.layout, again.split.now.sizes], ["rows", [50, 50]], "upright is another matter");
    Object.assign(again.area.style, { width: "800px", height: "600px" });
    await soon();
    same(again.split.now.layout, "cols", "and so is an area that isn't low");
    for (const text of ["no", "null", '{"order":1,"how":{"2l":{"layout":"spiral","sizes":[]}}}', '{"how":{"2l":{"layout":"rows","sizes":["50","50"]}}}']) {
      localStorage.setItem("webapps.split:/:board", text);
      const late = open({ keep: "board" });
      late.split.show(["a", "b"].map((id) => ({ id, name: id })));
      same(late.split.now, { layout: "cols", sizes: [50, 50], panes: ["a", "b"] }, "something else's");
    }
  },
  "a page says how so many panes lie at first, and has its own names for its own colours"() {
    const { split, hit, handle } = open({ keep: "suits", suits: (n, shape) => n === 3 && shape > 1.5 ? "cols" : "rows" });
    split.show(panes("a", "b"));
    same(split.now.layout, "rows", "two");
    split.show(panes("a", "b", "c"));
    same(split.now.layout, "cols", "three");
    split.open();
    hit("place-main");
    split.show(panes("a", "b"));
    split.show(panes("a", "b", "c"));
    same(split.now.layout, "main", "what the person chose goes before it");
    const style = document.createElement("style");
    style.textContent = ":root{--paper:rgb(1,2,3)}webapps-split{--webapps-paper:var(--paper)}";
    document.head.append(style);
    same(getComputedStyle(handle.querySelector("svg")).backgroundColor, "rgb(1, 2, 3)", "the page's own colour");
    style.remove();
  },
  "a page's own button for a layout does what the menu's does"() {
    const { split, told } = open({ keep: "own" });
    split.show(panes("a", "b"));
    split.lay("rows");
    same(told.changed, [{ layout: "rows", sizes: [50, 50], panes: ["a", "b"] }], "it is told");
    same(JSON.parse(localStorage.getItem("webapps.split:/:own")).how, { "2l": { layout: "rows", sizes: [50, 50] } }, "and kept");
  },
  "a page that can draws them all in one picture, until a person gives each a part of the area"() {
    const { split, hit, key, lies, line, handle, root, told } = open({ one: true, keep: "one", turn: true });
    split.show(panes("a", "b"));
    same(lies(), ["a 0 0 800 400", "b 0 0 800 400"], "each has the whole of it");
    assert(split.one && !line() && handle.hidden, "there is a line in the picture");
    split.open();
    same(["one", "cols", "rows"].map((l) => key("place-" + l).getAttribute("aria-pressed")), ["true", "false", "false"], "the menu says so");
    assert(!key("swap") && !key("turn"), "there is something to move about");
    assert(key("pane-a").getBoundingClientRect().right <= key("pane-b").getBoundingClientRect().left + 1, "one of them can't be chosen");
    hit("place-rows");
    same(lies(), ["a 0 0 800 200", "b 0 200 800 200"], "each has its part");
    same(told.changed, [{ layout: "rows", sizes: [50, 50], panes: ["a", "b"] }], "it is told");
    assert(line() && !handle.hidden && key("swap") && key("turn"), "they can't be moved about");
    split.show(panes("a", "b", "c"));
    assert(!split.one && line(), "one more brings the one picture back");
    hit("place-one");
    same(told.changed.at(-1), { layout: "grid", sizes: [50, 50], panes: ["a", "b", "c"], one: true }, "how they would lie is told too");
    split.lay("cols");
    split.one = true;
    split.one = true;
    same([told.changed.length, split.now.layout], [4, "cols"], "the page's own way to choose is told once");
    split.show(panes("a"));
    same(lies(), ["a 0 0 800 400"], "one alone");
    const [again, other] = [{ one: true }, {}].map((o) => open({ ...o, keep: "one" }));
    for (const { split } of [again, other]) split.show(["a", "b"].map((id) => ({ id, name: id })));
    assert(again.split.one && !again.line(), "it isn't as it was left");
    assert(!other.split.one && other.line(), "a page that can't draw one is asked to");
  },
  "told how they lie, it remembers nothing of its own"() {
    const { split, hit, line, area } = open({ keep: "told" });
    split.show(panes("b", "a"), { layout: "rows", sizes: [20, 80] });
    same(split.now, { layout: "rows", sizes: [20, 80], panes: ["b", "a"] }, "as it was told");
    split.open();
    hit("place-cols");
    drag(line(), area, [30, 50]);
    same(split.now, { layout: "cols", sizes: [30, 70], panes: ["b", "a"] }, "as the person has it now");
    assert(!localStorage.getItem("webapps.split:/:told"), "it kept it");
    split.show(panes("b", "a"), { layout: "rows", sizes: [5, 95] });
    same(split.now.sizes, [50, 50], "no pane is too small to see");
  },
  async "in a narrow area panes put side by side elsewhere are stacked, unless that is chosen there"() {
    const { split, area, hit, lies } = open({ width: 400, height: 800, narrow: 640 });
    const how = { layout: "cols", sizes: [50, 50] };
    split.show(panes("a", "b"), how);
    same(lies(), ["a 0 0 400 400", "b 0 400 400 400"], "they are stacked");
    same(split.now.layout, "cols", "what is told of them is as it was");
    area.style.width = "900px";
    await soon();
    same(lies(), ["a 0 0 450 800", "b 450 0 450 800"], "in a wide one they aren't");
    area.style.width = "400px";
    await soon();
    split.open();
    hit("place-cols");
    same(lies(), ["a 0 0 200 800", "b 200 0 200 800"], "it was chosen here");
  },
  "what a page's own act did to a pane is seen in the menu at once"() {
    let on = false;
    const { split, hit, key } = open({ acts: () => [{ id: "flag", name: "Flag", d: "", pressed: on, act: () => { on = !on; } }] });
    split.show(panes("a", "b"));
    split.open();
    hit("flag");
    assert(on && key("flag").getAttribute("aria-pressed") === "true", "it is as it was");
  },
  "one more is added from the menu, as many as there is room for, and a pane can be turned or have acts of its own"() {
    const shown = ["a"], put = [];
    const one = open({ turn: true, acts: ({ id }) => [{ id: "close-" + id, name: "Close", d: "", act: () => { shown.splice(shown.indexOf(id), 1); one.split.show(panes(...shown)); } }],
      more: [{ id: "home", name: "Home", d: "", act: () => put.push("home") }],
      add: { name: "Add an app", choices: () => NAMES.filter((id) => !shown.includes(id)).map((id) => ({ id, name: "Pane " + id })), pick: (id) => { shown.push(id); one.split.show(panes(...shown)); } } });
    const { split, hit, key, dialog, lies } = one;
    split.show(panes("a"));
    split.open();
    assert(!key("turn") && !key("swap") && !key("place-cols"), "there is nothing to lay out yet");
    hit("add");
    assert(key("add-b") && !key("add-a"), "what there is to add");
    dialog.dispatchEvent(new Event("cancel", { cancelable: true }));
    assert(dialog.open && key("add"), "back goes back a page");
    hit("add");
    hit("add-c");
    same(shown, ["a", "c"], "it is shown");
    assert(key("pane-c").getAttribute("aria-pressed") === "true", "the one that came is chosen");
    hit("turn");
    same(lies(), ["a 0 0 400 400", "c 400 0 400 400 turned"], "it is turned");
    assert(document.getElementById("pane-c").style.transform === "rotate(180deg)" && key("turn").getAttribute("aria-pressed") === "true", "and its element");
    for (const id of ["b", "d"]) hit("add"), hit("add-" + id);
    assert(!key("add"), "a fifth has no room");
    hit("pane-c");
    hit("close-c");
    same(shown, ["a", "b", "d"], "it is closed");
    assert(key("add"), "there is room for another");
    hit("home");
    assert(!dialog.open && put.join() === "home", "the page's own act closes the menu");
    split.show([]);
  },
  "with one to add there is nothing to choose"() {
    const added = [], one = open({ add: { name: "Add a sheet", choices: () => [{ id: "b", name: "B" }], pick: (id) => added.push(id) } });
    one.split.show(panes("a"));
    one.split.open();
    one.hit("add");
    same(added, ["b"], "it is there at once");
  },
  "the arrow keys go from one button to the next in the menu, and the page hears none of what is pressed there"() {
    const { split, root, key, dialog } = open();
    split.show(panes("a", "b", "c", "d"));
    let heard = 0;
    const hear = () => heard++;
    addEventListener("keydown", hear);
    split.open();
    assert(root.activeElement === key("done"), "it starts on the way out");
    key("pane-a").focus();
    press(root.activeElement, "ArrowRight");
    assert(root.activeElement === key("pane-b"), "to the right");
    press(root.activeElement, "ArrowDown");
    assert(root.activeElement === key("pane-d"), "and down");
    root.activeElement.click();
    assert(root.activeElement === key("pane-d") && key("pane-d").getAttribute("aria-pressed") === "true", "drawn anew, it keeps the keyboard");
    removeEventListener("keydown", hear);
    assert(heard === 0, "the page heard it");
    split.lay("rows");
    const at = [];
    key("pane-d").focus();
    for (const way of ["ArrowDown", "ArrowDown", "ArrowRight", "ArrowDown", "ArrowDown", "ArrowUp"]) {
      press(root.activeElement, way);
      at.push(root.activeElement.dataset.k.replace(/-.*/, ""));
    }
    same(at, ["place", "swap", "swap", "size", "done", "size"], "a row at a time, and along none that has no more");
    dialog.dispatchEvent(new Event("cancel", { cancelable: true }));
    assert(!dialog.open, "Escape closes it");
  },
  async "a gamepad goes about in the menu, moves a line there and goes back"() {
    const { split, root, key, dialog } = open();
    split.show(panes("a", "b"));
    let held = -1;
    const buttons = Array.from({ length: 16 }, (_, i) => ({ get pressed() { return i === held; } }));
    Object.defineProperty(navigator, "getGamepads", { configurable: true, value: () => [{ index: 0, buttons }] });
    const tap = async (i) => {
      held = i;
      await soon();
      held = -1;
      await soon();
    };
    split.open();
    await soon();
    await tap(12);
    assert(root.activeElement === key("size-0"), "up is the line's place");
    await tap(15);
    same(split.now.sizes, [55, 45], "to the right it goes there");
    await tap(1);
    assert(!dialog.open, "back closes it");
    delete navigator.getGamepads;
  },
  "a page with a sheet of its own has the split's controls in it"() {
    const opened = [], one = open({ menu: { open: () => opened.push("open"), draw: () => opened.push("draw") } });
    one.split.show(panes("a", "b"));
    one.line().click();
    assert(opened.join() === "open" && !one.dialog.open, "it opened its own");
    const { board, rest, sizes } = one.split.controls([200, 100]);
    document.body.append(board, ...rest, ...sizes);
    assert(board.style.width === "200px" && board.style.height === "100px" && sizes.length === 1, "the picture has the area's shape");
    rest[0].querySelector('[data-k="place-rows"]').click();
    same([one.split.now.layout, opened.at(-1)], ["rows", "draw"], "it is asked to draw them again");
    for (const e of [board, ...rest, ...sizes]) e.remove();
  },
  "the handle can be out of the way, and the lines are there all the same"() {
    const { split, handle, line } = open();
    split.show(panes("a", "b"));
    split.handle = false;
    assert(!handle.getClientRects().length && line().getClientRects().length && !split.handle, "it is shown");
    split.handle = true;
    assert(handle.getClientRects().length, "it stays away");
  },
  "a picture by itself shows the places that are free, and moves what is chosen for the others"() {
    const chosen = ["a"], laid = [];
    const show = () => picture.show({ panes: chosen.map((id) => ({ id, name: "Pane " + id })), how: { layout: laid.at(-1) ?? "cols", sizes: [] }, shape: 2, room: [220, 140], places: 2 });
    const picture = openPicture({ swap: (a, b) => { [chosen[a], chosen[b]] = [chosen[b], chosen[a]]; show(); }, lay: (l) => { laid.push(l); show(); } });
    document.body.append(picture.element);
    show();
    const { shadowRoot: root } = picture.element, key = (k) => root.querySelector(`[data-k="${k}"]`);
    assert(root.querySelectorAll(".free").length === 1 && root.querySelector(".board").style.width === "220px" && !key("place-cols"), "one more has a place");
    chosen.push("b", "c");
    show();
    assert(!root.querySelector(".free") && key("place-main-top"), "all are taken");
    drag(key("pane-a"), root.querySelector(".board"), [80, 50]);
    same(chosen, ["c", "b", "a"], "they changed places");
    key("place-main").click();
    same(laid, ["main"], "it says which layout");
    picture.element.remove();
  },
};

const result = document.createElement("pre");
result.id = "result";
let doing = "";
try {
  for (const [name, run] of Object.entries(cases)) {
    doing = name;
    localStorage.clear();
    await run();
    for (const gone of document.querySelectorAll("body > div")) gone.remove();
  }
  result.textContent = "passed";
} catch (err) {
  result.textContent = doing + ": " + (err?.stack ?? err);
}
document.body.append(result);
document.getElementById("pending").src = "data:,"; // the page has loaded
