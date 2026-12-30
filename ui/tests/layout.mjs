import assert from "node:assert/strict";
import test from "node:test";
import { SETTINGS, CREATOR, appIn, hashOf, invitedPage, makeKey, makeOf, paneFor, paneName, viewOf } from "../../internal/shell/page/js/layout.js";
import { LAYOUTS, arrange, sizesFor } from "../../internal/shell/page/js/split.js";

test("Creator has its own route even if an app is named create", () => {
  assert.equal(CREATOR, ":create");
  assert.equal(makeOf(CREATOR), "");
  for (const [hash, key] of [["create", CREATOR], ["app=create", "create"], ["make=create", makeKey("create")]]) {
    const view = viewOf("#" + hash);
    assert.deepEqual(view, { kind: "panes", layout: "cols", panes: [key], sizes: [100] });
    assert.equal(hashOf(view), hash);
  }
});

test("removing the launch parameter keeps the Creator route", () => {
  const params = new URLSearchParams("launch=example&create");
  params.delete("launch");
  assert.equal(params.toString(), "create=");
  assert.equal(hashOf(viewOf("#" + params)), "create");
  assert.deepEqual(viewOf("#create=&create"), { kind: "home" });
});

test("Creator retains the other pane and divider when resizing a split", () => {
  for (const panes of [["wall", CREATOR], [CREATOR, makeKey("demo")], [CREATOR, "wall", makeKey("demo"), "create"]]) {
    for (const layout of LAYOUTS) {
      const n = panes.length;
      const lines = arrange(layout, n, sizesFor(layout, n, [])).lines;
      for (const line of lines) for (const to of [-1, 37, 105]) {
        const view = viewOf(hashOf({ kind: "panes", panes, layout, sizes: line.move(to) }));
        assert.deepEqual(view.panes, panes);
        assert.equal(view.layout, layout);
        const { rects } = arrange(view.layout, n, view.sizes);
        assert.ok(rects.every(({ w, h }) => w >= 10 && h >= 10));
      }
    }
  }
});

test("each page of the settings has an address, and an unknown one opens the first", () => {
  assert.equal(hashOf({ kind: "settings", page: SETTINGS[0] }), "settings");
  for (const page of SETTINGS) assert.deepEqual(viewOf("#" + hashOf({ kind: "settings", page })), { kind: "settings", page });
  for (const route of ["settings=", "settings=other", "settings=overview"]) {
    assert.deepEqual(viewOf("#" + route), { kind: "settings", page: "overview" }, route);
  }
});

test("Creator rejects app or editor aliases, conflicting routes and invalid splits", () => {
  for (const route of [
    "app=:create", "make=:create", "create=demo", "create&app=demo", "create&settings",
    "split=cols&p=:create,:create", "split=cols&p=:make=:create,wall", "split=cols&p=:create,shell",
    "split=rows&p=:create,wall&s=5,95", "split=cols&p=:create,a,b,c,d",
  ]) assert.deepEqual(viewOf("#" + route), { kind: "home" }, route);
});

test("an app can be open more than once, each time as a pane of its own", () => {
  assert.deepEqual(["demo", "demo.2", makeKey("demo"), CREATOR].map(appIn), ["demo", "demo", "demo", CREATOR]);
  assert.equal(paneFor("demo", []), "demo");
  assert.equal(paneFor("demo", ["demo", "other", "demo.3"]), "demo.2");
  assert.equal(paneFor("demo", ["demo", "demo.2"]), "demo.3");
  assert.deepEqual([paneName("demo", "Demo"), paneName("demo.2", "Demo")], ["Demo", "Demo 2"]);
  const view = viewOf("#split=main-right&p=demo,demo.2,other&s=70,40,60");
  assert.deepEqual(view, { kind: "panes", layout: "main-right", panes: ["demo", "demo.2", "other"], sizes: [70, 40, 60] });
  assert.deepEqual(viewOf("#" + hashOf(view)), view);
  assert.deepEqual(viewOf("#app=demo.2").panes, ["demo.2"]);
  for (const bad of ["app=demo.1", "app=demo.10", "app=demo.", "split=cols&p=demo.2,demo.2", "split=cols&p=:make=demo.2,a", "make=demo.2", "split=cols&p=:create.2,a"])
    assert.deepEqual(viewOf("#" + bad), { kind: "home" }, bad);
});

test("an app's invitation opens a page of the indicated installation, with its own fragment and nothing else", () => {
  const origin = "https://a" + "b".repeat(26) + ".p.example.test";
  const hash = (page, fragment = "to=1&webapps.join=wall.1:secret", extra = "") => "#webapps.open=" + encodeURIComponent(page) +
    "&webapps.fragment=" + encodeURIComponent(fragment) + extra;
  const target = origin + "/apps/demo/board/?state=1";
  const got = invitedPage(hash(target));
  assert.equal(got.app, "demo");
  assert.equal(got.page.href, target + "#to=1&webapps.join=wall.1:secret");
  for (const bad of ["", "https://other.test/apps/demo/", target.replace("https:", "http:"),
    target.replace("https://", "https://user@"), target + "#token=bad", origin + "/shell/seat",
    origin + "/apps/demo/../../shell/", origin + "/apps/shell/"]) assert.equal(invitedPage(hash(bad)), undefined);
  for (const fragment of ["", "token=bad", "to=1&launch=bad"]) assert.equal(invitedPage(hash(target, fragment)), undefined);
  for (const extra of ["&token=no", "&app=different", "&webapps.fragment=two", "&webapps.open=two"]) {
    assert.equal(invitedPage(hash(target, "to=1", extra)), undefined);
  }
});
