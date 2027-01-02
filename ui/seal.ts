// What the setup page sends, sealed to the computer (setup.go): on a hotspot without a password anyone near can listen.
// The page has a plain address, where the browser's own cryptography isn't offered.

import { fromBase64 as bytes } from "./api.js";
import { AES } from "./aes.js";
import { concat as join, curve, hkdf, pbkdf2, sha256 } from "./ciphers.js";
import { encapsulateHere } from "./mlkem.js";

const base64 = (b: Uint8Array): string => btoa(String.fromCharCode(...b));

interface Sealed {
  from: string;
  box: string;
}

/** Seals message to the computer's keys, one of P-256 and one of ML-KEM. Who knows no secret can't seal to a computer that asks for one, nor read its
 *  answer, which open gives. */
export function seal(key: string, message: unknown, secret = ""): { sealed: Sealed; open: (box: string) => unknown } {
  const own = curve.secret(), to = bytes(key);
  const { secret: other, ciphertext } = encapsulateHere(to.slice(65));
  const from = join(curve.share(own), ciphertext);
  const salt = sha256(join(from, to));
  // For one who posed as the computer, each guess at the secret costs as much as this does.
  const shared = join(curve.shared(own, to.subarray(0, 65)), other, secret ? pbkdf2(new TextEncoder().encode(secret), salt, 100_000) : new Uint8Array());
  const keyFor = (way: string): AES => new AES(hkdf(shared, salt, new TextEncoder().encode("ytre setup v2 " + way)));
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
