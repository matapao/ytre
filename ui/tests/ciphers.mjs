// The page's own cryptography gives what the platform's does.
import assert from "node:assert/strict";
import test from "node:test";
import { AES } from "../../internal/shell/page/js/aes.js";
import { curve, hkdf, pbkdf2, sha256 } from "../../internal/shell/page/js/ciphers.js";

const random = (n) => crypto.getRandomValues(new Uint8Array(n));
const hex = (b) => Buffer.from(b).toString("hex");
const same = (mine, theirs) => assert.equal(hex(mine), hex(theirs));

test("SHA-256 of every length around a block's edge", async () => {
  assert.equal(hex(sha256(new TextEncoder().encode("abc"))), "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad");
  for (let n = 0; n < 200; n++) {
    const data = random(n);
    same(sha256(data), await crypto.subtle.digest("SHA-256", data));
  }
});

test("HKDF and PBKDF2 with keys shorter and longer than a block", async () => {
  for (const n of [1, 32, 64, 65, 200]) {
    const secret = random(n), salt = random(n), info = random(n);
    const bits = async (name, options) => crypto.subtle.deriveBits({ name, hash: "SHA-256", salt, ...options },
      await crypto.subtle.importKey("raw", secret, name, false, ["deriveBits"]), 256);
    same(hkdf(secret, salt, info), await bits("HKDF", { info }));
    same(pbkdf2(secret, salt, 50), await bits("PBKDF2", { iterations: 50 }));
  }
});

test("AES-256-GCM of every length around a block's edge, and nothing changed opens", async () => {
  for (let n = 0; n < 70; n++) {
    const raw = random(32), iv = random(12), plain = random(n);
    const key = await crypto.subtle.importKey("raw", raw, "AES-GCM", false, ["encrypt"]);
    const box = new AES(raw).seal(iv, plain);
    same(box, await crypto.subtle.encrypt({ name: "AES-GCM", iv }, key, plain));
    same(new AES(raw).open(iv, box), plain);
    box[n % box.length] ^= 1;
    assert.throws(() => new AES(raw).open(iv, box));
  }
  assert.throws(() => new AES(random(32)).open(random(12), random(15)));
  assert.throws(() => new AES(random(16)), /32 bytes/);
});

test("AES-256-GCM bound to what is sent apart, in parts of a larger memory", async () => {
  for (const [n, m] of [[0, 1], [5, 16], [16, 17], [1000, 40], [60000, 300]]) {
    const raw = random(32), iv = random(12), plain = random(n + 3).subarray(3), additionalData = random(m + 1).subarray(1);
    const key = await crypto.subtle.importKey("raw", raw, "AES-GCM", false, ["encrypt", "decrypt"]), aes = new AES(raw);
    const box = aes.seal(iv, plain, additionalData);
    same(box, await crypto.subtle.encrypt({ name: "AES-GCM", iv, additionalData }, key, plain));
    same(aes.open(iv, box, additionalData), plain);
    additionalData[m - 1] ^= 128;
    assert.throws(() => aes.open(iv, box, additionalData), /same key/);
    assert.throws(() => aes.open(iv, box), /same key/);
  }
});

test("ECDH on P-256 meets the platform's, and takes no point off the curve", async () => {
  const algorithm = { name: "ECDH", namedCurve: "P-256" };
  for (let i = 0; i < 20; i++) {
    const there = await crypto.subtle.generateKey(algorithm, true, ["deriveBits"]);
    const theirs = new Uint8Array(await crypto.subtle.exportKey("raw", there.publicKey));
    const own = curve.secret(), mine = curve.share(own);
    const peer = await crypto.subtle.importKey("raw", mine, algorithm, false, []);
    same(curve.shared(own, theirs), await crypto.subtle.deriveBits({ name: "ECDH", public: peer }, there.privateKey, 256));
    theirs[40] ^= 1;
    assert.throws(() => curve.shared(own, theirs), /no key/);
  }
  for (const bad of [new Uint8Array(65), random(32), new Uint8Array()]) assert.throws(() => curve.shared(1n, bad), /no key/);
});
