// What the setup page sends, sealed to the computer (setup.go): on a hotspot without a password anyone near can listen.
// The page has a plain address, where the browser's own cryptography isn't offered.

import { AES, curve, hkdf, pbkdf2, sha256 } from "./ciphers.js";

const bytes = (b64: string): Uint8Array => Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
const base64 = (b: Uint8Array): string => btoa(String.fromCharCode(...b));
const join = (...parts: Uint8Array[]): Uint8Array => {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const p of parts) {
    out.set(p, at);
    at += p.length;
  }
  return out;
};

export interface Sealed {
  from: string;
  box: string;
}

/** Seals message to the computer's key. Who knows no secret can't seal to a computer that asks for one, nor read its
 *  answer, which open gives. */
export function seal(key: string, message: unknown, secret = ""): { sealed: Sealed; open: (box: string) => unknown } {
  const own = curve.secret(), from = curve.share(own);
  const to = bytes(key);
  const salt = sha256(join(from, to));
  // For one who posed as the computer, each guess at the secret costs as much as this does.
  const shared = join(curve.shared(own, to), secret ? pbkdf2(new TextEncoder().encode(secret), salt, 100_000) : new Uint8Array());
  const keyFor = (way: string): AES => new AES(hkdf(shared, salt, new TextEncoder().encode("ytre setup v1 " + way)));
  const nonce = crypto.getRandomValues(new Uint8Array(12));
  const box = join(nonce, keyFor("to the computer").seal(nonce, new TextEncoder().encode(JSON.stringify(message))));
  return {
    sealed: { from: base64(from), box: base64(box) },
    open: (answer) => {
      const b = bytes(answer);
      return JSON.parse(new TextDecoder().decode(keyFor("to the page").open(b.slice(0, 12), b.slice(12))));
    },
  };
}
