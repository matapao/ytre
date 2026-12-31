// What a test in Node waits with, where nothing tells it that a page is done.

// How much of the browser's cryptography is under way: it is done outside the page's own turns, in as long as it takes.
let ciphering = 0;
for (const name of ["decrypt", "deriveBits", "deriveKey", "digest", "encrypt", "exportKey", "generateKey", "importKey", "sign", "verify"]) {
  const real = SubtleCrypto.prototype[name];
  SubtleCrypto.prototype[name] = async function (...args) {
    ciphering++;
    try { return await real.apply(this, args); } finally { ciphering--; }
  };
}
/** Once all that was begun is done, whatever the computer's speed, and with the test's own clock standing still. */
export async function settled() {
  for (let still = 0; still < 40; still++) {
    await new Promise(setImmediate);
    if (ciphering) still = 0;
  }
}
