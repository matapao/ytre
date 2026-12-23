// The computer's end of what its setup page seals (setup.go), with the platform's own cryptography.
const bytes = (text) => Uint8Array.from(atob(text), (c) => c.charCodeAt(0));
const base64 = (b) => btoa(String.fromCharCode(...b));
const join = (...parts) => Uint8Array.from(parts.flatMap((p) => [...p]));
const utf8 = (text) => new TextEncoder().encode(text);
const KEM = "ML-KEM-768";
const P256 = { name: "ECDH", namedCurve: "P-256" };

export async function computer() {
  const pair = await crypto.subtle.generateKey(P256, false, ["deriveBits"]);
  const kem = await crypto.subtle.generateKey(KEM, false, ["encapsulateBits", "decapsulateBits"]);
  const own = join(new Uint8Array(await crypto.subtle.exportKey("raw", pair.publicKey)), new Uint8Array(await crypto.subtle.exportKey("raw-public", kem.publicKey)));
  const keyFor = async (from, secret, way, use) => {
    const peer = await crypto.subtle.importKey("raw", from.slice(0, 65), P256, false, []);
    const shared = new Uint8Array(await crypto.subtle.deriveBits({ name: "ECDH", public: peer }, pair.privateKey, 256));
    const other = new Uint8Array(await crypto.subtle.decapsulateBits(KEM, kem.privateKey, from.slice(65)));
    const salt = await crypto.subtle.digest("SHA-256", join(from, own));
    const stretched = !secret ? [] : new Uint8Array(await crypto.subtle.deriveBits({ name: "PBKDF2", hash: "SHA-256", salt, iterations: 100_000 },
      await crypto.subtle.importKey("raw", utf8(secret), "PBKDF2", false, ["deriveBits"]), 256));
    const material = await crypto.subtle.importKey("raw", join(shared, other, stretched), "HKDF", false, ["deriveKey"]);
    return crypto.subtle.deriveKey({ name: "HKDF", hash: "SHA-256", salt, info: utf8("ytre setup v2 " + way) }, material,
      { name: "AES-GCM", length: 256 }, false, [use]);
  };
  return {
    key: base64(own),
    /** The message, if it was sealed by someone who knows secret. */
    async open({ from, box }, secret = "") {
      const b = bytes(box);
      const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: b.slice(0, 12) }, await keyFor(bytes(from), secret, "to the computer", "decrypt"), b.slice(12));
      return JSON.parse(new TextDecoder().decode(plain));
    },
    async answer({ from }, message, secret = "") {
      const iv = crypto.getRandomValues(new Uint8Array(12));
      const box = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, await keyFor(bytes(from), secret, "to the page", "encrypt"), utf8(JSON.stringify(message)));
      return { box: base64(join(iv, new Uint8Array(box))) };
    },
  };
}
