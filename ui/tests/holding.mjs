// What a device's home keeps open, with the clock and the answers the test gives. No browser or server.
import assert from "node:assert/strict";
import test from "node:test";
import { hold } from "../../internal/shell/page/js/holding.js";

/** Lets the turn that asked finish: its answer, and what it does with it. */
const settle = async () => {
  for (let i = 0; i < 5; i++) await Promise.resolve();
};

function home(t) {
  t.mock.timers.enable({ apis: ["setTimeout", "Date"], now: 0 });
  const log = [];
  const state = { serve: [], serving: [], fail: false, ready: true };
  const frames = {
    open: (app) => state.ready && log.push("open " + app) > 0,
    reload: (app) => log.push("reload " + app),
    close: (app) => log.push("close " + app),
  };
  const ask = async () => {
    if (state.fail) throw new Error("unreachable");
    return { serve: [...state.serve], serving: [...state.serving] };
  };
  return { log, state, frames, ask };
}

test("a device that may serve x has x's page open shortly after it starts, and again after that page is killed", async (t) => {
  const { log, state, frames, ask } = home(t);
  state.serve = ["x"];
  const stop = hold(frames, ask, 10_000, 30_000);
  await settle();
  assert.deepEqual(log, ["open x"]);

  // It serves: nothing more happens.
  state.serving = ["x"];
  for (let i = 0; i < 6; i++) {
    t.mock.timers.tick(10_000);
    await settle();
  }
  assert.deepEqual(log, ["open x"]);

  // Its page is killed: the next turn opens it again, and it gets its grace from then.
  state.serving = [];
  t.mock.timers.tick(10_000);
  await settle();
  assert.deepEqual(log, ["open x", "reload x"]);
  t.mock.timers.tick(10_000);
  await settle();
  t.mock.timers.tick(10_000);
  await settle();
  assert.deepEqual(log, ["open x", "reload x"]);
  t.mock.timers.tick(10_000);
  await settle();
  assert.deepEqual(log, ["open x", "reload x", "reload x"]);

  stop();
  assert.deepEqual(log.at(-1), "close x");
  t.mock.timers.tick(60_000);
  await settle();
  assert.equal(log.filter((l) => l.startsWith("open") || l.startsWith("reload")).length, 3);
});

test("a device that may serve nothing opens nothing, and what its grant drops it closes", async (t) => {
  const { log, state, frames, ask } = home(t);
  const stop = hold(frames, ask, 10_000, 30_000);
  await settle();
  t.mock.timers.tick(10_000);
  await settle();
  assert.deepEqual(log, []);

  state.serve = ["x", "y"];
  state.serving = ["x", "y"];
  t.mock.timers.tick(10_000);
  await settle();
  assert.deepEqual(log, ["open x", "open y"]);
  state.serve = ["y"];
  t.mock.timers.tick(10_000);
  await settle();
  assert.deepEqual(log, ["open x", "open y", "close x"]);
  stop();
});

test("an unreachable home, or an app not loaded yet, is asked again at the next turn", async (t) => {
  const { log, state, frames, ask } = home(t);
  state.serve = ["x"];
  state.fail = true;
  const stop = hold(frames, ask, 10_000, 30_000);
  await settle();
  assert.deepEqual(log, []);
  state.fail = false;
  state.ready = false;
  t.mock.timers.tick(10_000);
  await settle();
  assert.deepEqual(log, []);
  state.ready = true;
  t.mock.timers.tick(10_000);
  await settle();
  assert.deepEqual(log, ["open x"]);
  stop();
});
