// AES-256 (FIPS 197) in Galois/Counter Mode (NIST SP 800-38D), with a nonce of 12 bytes and a tag of 16, as Web Crypto
// has it. Only for a page with a plain address, where a browser offers none: the setup page (seal.ts), and an app's
// page on a phone that scanned its code on the same network (names.ts). JavaScript takes a time that depends on the
// values, so a key in here is for one message, or for the meeting its link was made for.

const byte = (word: number, n: number): number => word >>> 24 - 8 * n & 255;
const double = (b: number): number => (b << 1 ^ (b >> 7) * 0x11b) & 255;

/** The substitution of a byte: its inverse in the field of 256 elements, and then a fixed mix of its bits. */
const SUBSTITUTE = new Uint8Array(256);
for (let i = 0, power = 1, inverse = 1; i < 255; i++) {
  SUBSTITUTE[power] = inverse ^ inverse << 1 ^ inverse << 2 ^ inverse << 3 ^ inverse << 4 ^
    (inverse >> 7) ^ (inverse >> 6) ^ (inverse >> 5) ^ (inverse >> 4) ^ 0x63;
  power ^= double(power); // times 3, and the inverse by 3
  inverse ^= inverse << 1;
  inverse ^= inverse << 2;
  inverse ^= inverse << 4;
  inverse = (inverse ^ (inverse >> 7 & 1) * 0x09) & 255;
}
SUBSTITUTE[0] = 0x63;

/** What a byte of each row gives its column: substituted, and mixed into all four. */
const MIX = [0, 1, 2, 3].map((row) => Uint32Array.from(SUBSTITUTE, (s) => {
  const word = double(s) << 24 | s << 16 | s << 8 | double(s) ^ s;
  return row ? word >>> 8 * row | word << 32 - 8 * row : word;
}));

const substituted = (a: number, b: number, c: number, d: number): number =>
  SUBSTITUTE[byte(a, 0)]! << 24 | SUBSTITUTE[byte(b, 1)]! << 16 | SUBSTITUTE[byte(c, 2)]! << 8 | SUBSTITUTE[byte(d, 3)]!;

/** What four bits that leave a product in GCM's field at its low end bring in again at its high end. */
const BACK = Uint32Array.from({ length: 16 }, (_, bits) => {
  let out = 0;
  for (let i = 0; i < 4; i++) if (bits >> i & 1) out ^= 0xe1000000 >>> 3 - i;
  return out >>> 0;
});

const words = (b: Uint8Array): DataView => new DataView(b.buffer, b.byteOffset, b.byteLength);

export class AES {
  readonly #keys = new Uint32Array(60);
  /** The products of the hash's own key and each four bits, as four words each. */
  readonly #products = new Uint32Array(64);
  readonly #block = new Uint32Array(4);

  constructor(key: Uint8Array) {
    if (key.length !== 32) throw new Error("A key has 32 bytes.");
    const keys = this.#keys, given = words(key);
    for (let i = 0; i < 8; i++) keys[i] = given.getUint32(4 * i);
    for (let i = 8, round = 1; i < 60; i++) {
      let word = keys[i - 1]!;
      if (i % 8 === 0) {
        word = word << 8 | word >>> 24;
        word = substituted(word, word, word, word) ^ round << 24;
        round = double(round);
      } else if (i % 8 === 4) word = substituted(word, word, word, word);
      keys[i] = keys[i - 8]! ^ word;
    }
    this.#encrypt(0, 0, 0, 0);
    const p = this.#products, v = this.#block.slice();
    // In this field the first bit is the highest: 8 is the key itself, and 4, 2 and 1 are it once, twice and three times over.
    for (let bits = 8; bits; bits >>= 1) {
      p.set(v, 4 * bits);
      const out = v[3]! & 1;
      for (let i = 3; i > 0; i--) v[i] = v[i]! >>> 1 | v[i - 1]! << 31;
      v[0] = v[0]! >>> 1 ^ (out ? 0xe1000000 : 0);
    }
    for (let bits = 3; bits < 16; bits++) {
      const high = 1 << 31 - Math.clz32(bits);
      if (bits !== high) for (let i = 0; i < 4; i++) p[4 * bits + i] = p[4 * high + i]! ^ p[4 * (bits ^ high) + i]!;
    }
  }

  /** Encrypts four words, into #block. */
  #encrypt(a: number, b: number, c: number, d: number): void {
    const k = this.#keys, [m0, m1, m2, m3] = MIX as [Uint32Array, Uint32Array, Uint32Array, Uint32Array];
    a ^= k[0]!; b ^= k[1]!; c ^= k[2]!; d ^= k[3]!;
    for (let i = 4; i < 56; i += 4) {
      const w = m0[a >>> 24]! ^ m1[b >>> 16 & 255]! ^ m2[c >>> 8 & 255]! ^ m3[d & 255]! ^ k[i]!;
      const x = m0[b >>> 24]! ^ m1[c >>> 16 & 255]! ^ m2[d >>> 8 & 255]! ^ m3[a & 255]! ^ k[i + 1]!;
      const y = m0[c >>> 24]! ^ m1[d >>> 16 & 255]! ^ m2[a >>> 8 & 255]! ^ m3[b & 255]! ^ k[i + 2]!;
      d = m0[d >>> 24]! ^ m1[a >>> 16 & 255]! ^ m2[b >>> 8 & 255]! ^ m3[c & 255]! ^ k[i + 3]!;
      a = w; b = x; c = y;
    }
    const out = this.#block;
    out[0] = substituted(a, b, c, d) ^ k[56]!;
    out[1] = substituted(b, c, d, a) ^ k[57]!;
    out[2] = substituted(c, d, a, b) ^ k[58]!;
    out[3] = substituted(d, a, b, c) ^ k[59]!;
  }

  /** data with the key's stream over it, which both hides and shows it. */
  #stream(nonce: Uint8Array, data: Uint8Array): Uint8Array<ArrayBuffer> {
    const n = words(nonce), a = n.getUint32(0), b = n.getUint32(4), c = n.getUint32(8);
    const out = new Uint8Array(data.length), mask = this.#block;
    for (let at = 0, count = 2; at < data.length; at += 16, count++) {
      this.#encrypt(a, b, c, count);
      for (let i = at; i < data.length && i < at + 16; i++) out[i] = data[i]! ^ byte(mask[i - at >> 2]!, i & 3);
    }
    return out;
  }

  /** sum with data in it, filled up to whole blocks with zeros. */
  #hash(sum: Uint32Array, data: Uint8Array): void {
    const p = this.#products;
    for (let at = 0; at < data.length; at += 16) {
      for (let i = at; i < data.length && i < at + 16; i++) sum[i - at >> 2]! ^= data[i]! << 24 - 8 * (i & 3);
      let a = 0, b = 0, c = 0, d = 0;
      for (let n = 31; n >= 0; n--) {
        const back = BACK[d & 15]!, one = 4 * (sum[n >> 3]! >>> 28 - 4 * (n & 7) & 15);
        d = (d >>> 4 | c << 28) ^ p[one + 3]!;
        c = (c >>> 4 | b << 28) ^ p[one + 2]!;
        b = (b >>> 4 | a << 28) ^ p[one + 1]!;
        a = a >>> 4 ^ back ^ p[one]!;
      }
      sum[0] = a; sum[1] = b; sum[2] = c; sum[3] = d;
    }
  }

  #tag(nonce: Uint8Array, hidden: Uint8Array, bound: Uint8Array): Uint8Array {
    const sum = new Uint32Array(4), sizes = new Uint8Array(16), n = words(nonce), out = new Uint8Array(16);
    words(sizes).setUint32(4, bound.length * 8);
    words(sizes).setUint32(12, hidden.length * 8);
    for (const part of [bound, hidden, sizes]) this.#hash(sum, part);
    this.#encrypt(n.getUint32(0), n.getUint32(4), n.getUint32(8), 1);
    sum.forEach((word, i) => words(out).setUint32(4 * i, word ^ this.#block[i]!));
    return out;
  }

  /** plain hidden, with the tag after it. bound is sent apart, and has to be the same to open it. */
  seal(nonce: Uint8Array, plain: Uint8Array, bound = new Uint8Array()): Uint8Array<ArrayBuffer> {
    const out = new Uint8Array(plain.length + 16), hidden = this.#stream(nonce, plain);
    out.set(hidden);
    out.set(this.#tag(nonce, hidden, bound), hidden.length);
    return out;
  }

  open(nonce: Uint8Array, box: Uint8Array, bound = new Uint8Array()): Uint8Array<ArrayBuffer> {
    const hidden = box.subarray(0, -16), tag = box.subarray(-16);
    const differs = tag.length !== 16 || this.#tag(nonce, hidden, bound).reduce((d, b, i) => d | b ^ tag[i]!, 0);
    if (differs) throw new Error("This was not sealed with the same key.");
    return this.#stream(nonce, hidden);
  }
}
