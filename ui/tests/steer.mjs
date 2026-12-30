import assert from "node:assert/strict";
import test from "node:test";
import { announcement, command, controls } from "../../internal/shell/page/js/steer.js";

const a = { id: "a", url: "https://a.example/apps/a/" };
const b = { id: "b", url: "https://b.example/apps/b/" };
const app = id => [a, b].find(item => item.id === id);
const url = a.url + "pad/#sealed";
const frame = { src: a.url, contentWindow: {} };
const event = { origin: "https://a.example", source: frame.contentWindow, data: { type: "webapps.controller", url } };
globalThis.location = new URL("https://home.example/?steer");

test("a controller belongs to the current frame, its origin and its own public directory", () => {
  assert.equal(announcement(a, frame, event), url);
  assert.equal(announcement(a, frame, { ...event, data: { ...event.data, url: "" } }), "");
  for (const wrong of [{ origin: "null" }, { origin: "https://b.example" }, { source: {} }, { source: null },
      { data: { type: "open", url } }, { data: null }]) assert.equal(announcement(a, frame, { ...event, ...wrong }), undefined);
  assert.equal(announcement(a, { ...frame, src: b.url }, event), undefined);
  for (const bad of [null, {}, "javascript:void(0)", "//a.example/apps/a/#x", b.url + "pad/#x",
      "https://a.example/apps/b/#x", "https://a.example@evil.example/apps/a/#x", "http://a.example/apps/a/#x",
      a.url + "../../shell/settings#x", a.url + "%2e%2e/b/#x", a.url + "pad/?key=x#y", a.url + "pad/",
      a.url + "pad\\#x", a.url + "pad/#" + "x".repeat(1024)]) {
    assert.equal(announcement(a, frame, { ...event, data: { ...event.data, url: bad } }), undefined);
    assert.equal(controls({ id: "a", url: bad }, app), undefined);
  }
});

test("phones check the public listing again and keep split controllers separate", () => {
  const first = { id: "a", url }, second = { id: "b", url: b.url + "control.html#key" };
  assert.deepEqual(controls({ id: "", url: "" }, app), []);
  assert.deepEqual(controls(first, app), [first]);
  assert.deepEqual(controls({ pads: [first, second] }, app), [first, second]);
  for (const state of [null, {}, { ...first, id: "unknown" }, { pads: [first, first] },
      { pads: [first, { ...second, url }] }]) assert.equal(controls(state, app), undefined);
});

test("a phone can return home or open a listed app by ID, and nothing else", () => {
  assert.equal(command({ id: "" }, app), "");
  assert.equal(command({ id: "a" }, app), "a");
  for (const id of ["settings", ":make=a", "__proto__", url, null, {}, 1]) assert.equal(command({ id }, app), undefined);
  for (const data of [undefined, null, "a", ["a"]]) assert.equal(command(data, app), undefined);
});
