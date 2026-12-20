import assert from "node:assert/strict";
import test from "node:test";
import { seal } from "../../internal/shell/page/js/seal.js";
import { computer } from "./computer.js";

test("the computer opens what its setup page sealed, and nothing in it is readable on the way", async () => {
  const there = await computer();
  const { sealed } = seal(there.key, { wifi: "Hjemme æøå", key: "riktig passord" });
  assert.deepEqual(Object.keys(sealed), ["from", "box"]);
  assert.doesNotMatch(atob(sealed.box), /passord|Hjemme/);
  assert.deepEqual(await there.open(sealed), { wifi: "Hjemme æøå", key: "riktig passord" });
});

test("a message sealed without the computer's password isn't opened, nor is one sealed to another computer", async () => {
  const there = await computer();
  await assert.rejects(there.open(seal(there.key, {}, "wrong").sealed, "right"));
  await assert.rejects(there.open(seal(there.key, {}).sealed, "right"));
  await assert.rejects((await computer()).open(seal(there.key, {}, "right").sealed, "right"));
  assert.deepEqual(await there.open(seal(there.key, {}, "right").sealed, "right"), {});
});

test("the page opens only the answer to its own message, from a computer that knows the password", async () => {
  const there = await computer();
  const mine = seal(there.key, {}, "right"), other = seal(there.key, {}, "right");
  const { box } = await there.answer(mine.sealed, { link: "https://example.test" }, "right");
  assert.deepEqual(mine.open(box), { link: "https://example.test" });
  assert.throws(() => other.open(box));
  assert.throws(() => mine.open(mine.sealed.box));
  const wrong = await there.answer(mine.sealed, {}, "wrong");
  assert.throws(() => mine.open(wrong.box));
});

test("each message has a key and a nonce of its own", async () => {
  const there = await computer();
  const a = seal(there.key, {}).sealed, b = seal(there.key, {}).sealed;
  assert.notEqual(a.from, b.from);
  assert.notEqual(a.box, b.box);
});
