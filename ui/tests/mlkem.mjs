// The page's own ML-KEM-768 gives what the platform's does, from the same seeds and in both directions.
import assert from "node:assert/strict";
import test from "node:test";
import { CIPHERTEXT, PUBLIC, encapsulate, encapsulateHere, pair, pairHere } from "../../internal/shell/page/js/mlkem.js";

const random = (n) => crypto.getRandomValues(new Uint8Array(n));
const hex = (b) => Buffer.from(b).toString("hex");
const { subtle } = crypto, name = "ML-KEM-768";

test("a key made here from a seed is the platform's, and opens what the platform sends, changed or not", async () => {
  for (let n = 0; n < 40; n++) {
    const seed = random(64), mine = pairHere(seed);
    const secret = await subtle.importKey("raw-seed", seed, name, true, ["decapsulateBits"]);
    const to = await subtle.importKey("raw-public", mine.key, name, true, ["encapsulateBits"]);
    const { sharedKey, ciphertext } = await subtle.encapsulateBits(name, to);
    const sent = new Uint8Array(ciphertext);
    assert.equal(hex(mine.open(sent)), hex(sharedKey));
    // One changed bit gives the platform's other secret, which is neither end's.
    sent[n * 27] ^= 1 << n % 8;
    const other = hex(mine.open(sent));
    assert.equal(other, hex(await subtle.decapsulateBits(name, secret, sent)));
    assert.notEqual(other, hex(sharedKey));
  }
});

test("the platform opens what is made here", async () => {
  for (let n = 0; n < 40; n++) {
    const { publicKey, privateKey } = await subtle.generateKey(name, false, ["encapsulateBits", "decapsulateBits"]);
    const { secret, ciphertext } = encapsulateHere(new Uint8Array(await subtle.exportKey("raw-public", publicKey)));
    assert.equal(ciphertext.length, CIPHERTEXT);
    assert.equal(hex(secret), hex(await subtle.decapsulateBits(name, privateKey, ciphertext)));
  }
});

test("what is no key is refused", async () => {
  const { key, open } = pairHere();
  for (const bad of [key.slice(1), new Uint8Array(PUBLIC).fill(255)]) {
    assert.throws(() => encapsulateHere(bad));
    await assert.rejects(encapsulate(bad));
  }
  assert.throws(() => open(new Uint8Array(CIPHERTEXT - 1)));
});

test("a browser with none uses the one here, and one with its own that", async (t) => {
  const meet = async (from, to) => {
    const owner = await from(pair), { secret, ciphertext } = await to(() => encapsulate(owner.key));
    assert.equal(hex(await from(() => owner.open(ciphertext))), hex(secret));
  };
  const has = (make) => make();
  const none = async (make) => {
    const kept = globalThis.crypto;
    Object.defineProperty(globalThis, "crypto", { configurable: true, value: { getRandomValues: (b) => kept.getRandomValues(b) } });
    try {
      return await make();
    } finally {
      Object.defineProperty(globalThis, "crypto", { configurable: true, value: kept });
    }
  };
  for (const a of [has, none]) for (const b of [has, none]) await meet(a, b);
  const native = t.mock.method(Object.getPrototypeOf(subtle), "encapsulateBits");
  await encapsulate(pairHere().key);
  assert.equal(native.mock.callCount(), 1);
});
