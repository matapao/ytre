// ML-KEM-768 (FIPS 203): a secret two ends share that a quantum computer isn't known to find. The browser's own where it
// has one, else the one written here. It is only ever used beside P-256, whose secret is mixed in too, so a fault in
// here leaves what P-256 gives. JavaScript takes a time that may depend on the values: a key is made for one exchange.

/** The sizes in bytes of a public key and of what is sent back to it. */
export const PUBLIC = 1184, CIPHERTEXT = 1088;

type Bytes = Uint8Array<ArrayBuffer>;
const K = 3, N = 256, Q = 3329;

function join(...parts: readonly Uint8Array[]): Bytes {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
  let at = 0;
  for (const part of parts) {
    out.set(part, at);
    at += part.length;
  }
  return out;
}

// Keccak (FIPS 202). A lane of 64 bits is two words, the low one first.

const ROUNDS: number[] = [];
for (let i = 0, bits = 1; i < 24; i++) {
  let low = 0, high = 0;
  for (let j = 0; j < 7; j++) {
    const at = (1 << j) - 1;
    if (bits & 1) {
      if (at < 32) low |= 1 << at;
      else high |= 1 << at - 32;
    }
    bits = bits & 0x80 ? bits << 1 ^ 0x171 : bits << 1;
  }
  ROUNDS.push(low, high);
}

function permute(s: Uint32Array): void {
  const c = new Uint32Array(10), row = new Uint32Array(10);
  for (let round = 0; round < 48; round += 2) {
    for (let x = 0; x < 10; x++) c[x] = s[x]! ^ s[x + 10]! ^ s[x + 20]! ^ s[x + 30]! ^ s[x + 40]!;
    for (let x = 0; x < 10; x += 2) {
      const a = (x + 8) % 10, b = (x + 2) % 10;
      const low = c[a]! ^ (c[b]! << 1 | c[b + 1]! >>> 31), high = c[a + 1]! ^ (c[b + 1]! << 1 | c[b]! >>> 31);
      for (let y = 0; y < 50; y += 10) {
        s[x + y]! ^= low;
        s[x + y + 1]! ^= high;
      }
    }
    // Each lane turned, and put in the place of the next.
    let x = 1, y = 0, low = s[2]!, high = s[3]!;
    for (let t = 1, turned = 0; t <= 24; t++) {
      turned = (turned + t) % 64;
      [x, y] = [y, (2 * x + 3 * y) % 5];
      const at = 2 * (x + 5 * y), by = turned % 32;
      let a = low, b = high;
      if (turned >= 32) [a, b] = [b, a];
      if (by) [a, b] = [a << by | b >>> 32 - by, b << by | a >>> 32 - by];
      low = s[at]!;
      high = s[at + 1]!;
      s[at] = a;
      s[at + 1] = b;
    }
    for (let from = 0; from < 50; from += 10) {
      for (let i = 0; i < 10; i++) row[i] = s[from + i]!;
      for (let i = 0; i < 10; i++) s[from + i] = row[i]! ^ ~row[(i + 2) % 10]! & row[(i + 4) % 10]!;
    }
    s[0]! ^= ROUNDS[round]!;
    s[1]! ^= ROUNDS[round + 1]!;
  }
}

/** Takes data in, and gives what comes out, a block of rate bytes at a time. */
function sponge(rate: number, ending: number, data: Uint8Array): () => Uint8Array {
  const state = new Uint32Array(50);
  const padded = new Uint8Array((Math.floor(data.length / rate) + 1) * rate);
  padded.set(data);
  padded[data.length] = ending;
  padded[padded.length - 1]! |= 0x80;
  for (let at = 0; at < padded.length; at += rate) {
    if (at) permute(state);
    for (let i = 0; i < rate; i++) state[i >> 2]! ^= padded[at + i]! << 8 * (i % 4);
  }
  return () => {
    permute(state);
    return Uint8Array.from({ length: rate }, (_, i) => state[i >> 2]! >>> 8 * (i % 4));
  };
}
const sha3 = (size: 32 | 64, data: Uint8Array): Uint8Array => sponge(200 - 2 * size, 6, data)().slice(0, size);
const shake256 = (size: number, data: Uint8Array): Uint8Array => sponge(136, 0x1f, data)().slice(0, size); // at most 136

// Polynomials of 256 numbers below Q, and their transform.

type Poly = Uint16Array;
const poly = (at: (i: number) => number): Poly => Uint16Array.from({ length: N }, (_, i) => at(i));
const each = (make: (i: number) => Poly): Poly[] => Array.from({ length: K }, (_, i) => make(i));
const add = (a: Poly, b: Poly): Poly => a.map((x, i) => (x + b[i]!) % Q);
const subtract = (a: Poly, b: Poly): Poly => a.map((x, i) => (x + Q - b[i]!) % Q);

/** 17 to the power of i, with the seven bits of i turned round. */
const POWERS = Uint16Array.from({ length: 128 }, (_, i) => {
  let power = 1;
  for (let bit = 0; bit < 7; bit++) for (let n = i >> bit & 1 ? 1 << 6 - bit : 0; n; n--) power = power * 17 % Q;
  return power;
});

function forward(p: Poly): Poly {
  const f = p.slice();
  for (let length = 128, i = 1; length >= 2; length >>= 1) {
    for (let start = 0; start < N; start += 2 * length) {
      const power = POWERS[i++]!;
      for (let j = start; j < start + length; j++) {
        const t = power * f[j + length]! % Q;
        f[j + length] = (f[j]! + Q - t) % Q;
        f[j] = (f[j]! + t) % Q;
      }
    }
  }
  return f;
}

function back(p: Poly): Poly {
  const f = p.slice();
  for (let length = 2, i = 127; length <= 128; length <<= 1) {
    for (let start = 0; start < N; start += 2 * length) {
      const power = POWERS[i--]!;
      for (let j = start; j < start + length; j++) {
        const t = f[j]!;
        f[j] = (t + f[j + length]!) % Q;
        f[j + length] = power * (f[j + length]! + Q - t) % Q;
      }
    }
  }
  return f.map(x => x * 3303 % Q);
}

/** The sum of the products of two rows, transformed. */
function product(a: readonly Poly[], b: readonly Poly[]): Poly {
  const sum = new Uint16Array(N);
  a.forEach((x, k) => {
    const y = b[k]!;
    for (let i = 0; i < N; i += 2) {
      const power = POWERS[i >> 1]!, square = power * power % Q * 17 % Q;
      sum[i] = (sum[i]! + x[i]! * y[i]! + x[i + 1]! * y[i + 1]! % Q * square) % Q;
      sum[i + 1] = (sum[i + 1]! + x[i]! * y[i + 1]! + x[i + 1]! * y[i]!) % Q;
    }
  });
  return sum;
}

/** The numbers of p, each in so many bits. */
function pack(p: Poly, bits: number): Uint8Array {
  const out = new Uint8Array(32 * bits);
  p.forEach((x, i) => {
    for (let b = 0; b < bits; b++) out[i * bits + b >> 3]! |= (x >> b & 1) << (i * bits + b) % 8;
  });
  return out;
}
const unpack = (b: Uint8Array, bits: number): Poly => poly(i => {
  let x = 0;
  for (let j = 0; j < bits; j++) x |= (b[i * bits + j >> 3]! >> (i * bits + j) % 8 & 1) << j;
  return x;
});
const squeeze = (p: Poly, bits: number): Uint8Array => pack(p.map(x => Math.floor(((x << bits) + 1664) / Q) & (1 << bits) - 1), bits);
const spread = (b: Uint8Array, bits: number): Poly => unpack(b, bits).map(x => x * Q + (1 << bits - 1) >> bits);

/** The public square of numbers that rho stands for, already transformed. */
function square(rho: Uint8Array, turned: boolean): Poly[][] {
  return Array.from({ length: K }, (_, i) => each(j => {
    const next = sponge(168, 0x1f, join(rho, Uint8Array.of(...(turned ? [i, j] : [j, i]))));
    const out = new Uint16Array(N);
    for (let n = 0; n < N;) {
      const b = next();
      for (let at = 0; at < b.length && n < N; at += 3) {
        const one = b[at]! | (b[at + 1]! & 15) << 8, two = b[at + 1]! >> 4 | b[at + 2]! << 4;
        if (one < Q) out[n++] = one;
        if (two < Q && n < N) out[n++] = two;
      }
    }
    return out;
  }));
}

/** Small numbers from a seed: two bits less two others. */
function small(seed: Uint8Array, n: number): Poly {
  const b = shake256(128, join(seed, Uint8Array.of(n)));
  const bit = (i: number) => b[i >> 3]! >> i % 8 & 1;
  return poly(i => (bit(4 * i) + bit(4 * i + 1) - bit(4 * i + 2) - bit(4 * i + 3) + Q) % Q);
}

function hide(key: Uint8Array, message: Uint8Array, seed: Uint8Array): Bytes {
  const t = each(i => unpack(key.subarray(384 * i, 384 * i + 384), 12));
  const y = each(i => forward(small(seed, i))), a = square(key.subarray(384 * K), true);
  const u = each(i => add(back(product(a[i]!, y)), small(seed, K + i)));
  const v = add(add(back(product(t, y)), small(seed, 2 * K)), spread(message, 1));
  return join(...u.map(p => squeeze(p, 10)), squeeze(v, 4));
}

/** What a public key and 32 random bytes give: the secret, and what the key's owner finds it from. */
export function encapsulateHere(key: Uint8Array, random = crypto.getRandomValues(new Uint8Array(32))): { secret: Bytes; ciphertext: Bytes } {
  if (key.length !== PUBLIC || each(i => unpack(key.subarray(384 * i, 384 * i + 384), 12)).some(p => p.some(x => x >= Q))) throw new Error("This is no key.");
  const both = sha3(64, join(random, sha3(32, key)));
  return { secret: join(both.subarray(0, 32)), ciphertext: hide(key, random, both.subarray(32)) };
}

/** A key of its owner's: the public one, and the way to the secret in what is sent to it. */
export interface Pair {
  key: Bytes;
  open: (ciphertext: Uint8Array) => Bytes | Promise<Bytes>;
}

/** A pair from 64 random bytes. */
export function pairHere(random = crypto.getRandomValues(new Uint8Array(64))): Pair {
  const seeds = sha3(64, join(random.subarray(0, 32), Uint8Array.of(K)));
  const rho = seeds.subarray(0, 32), sigma = seeds.subarray(32), a = square(rho, false);
  const s = each(i => forward(small(sigma, i)));
  const key = join(...each(i => add(product(a[i]!, s), forward(small(sigma, K + i)))).map(p => pack(p, 12)), rho);
  const hash = sha3(32, key);
  return {
    key,
    open: ciphertext => {
      if (ciphertext.length !== CIPHERTEXT) throw new Error("This was not sent to a key.");
      const u = each(i => forward(spread(ciphertext.subarray(320 * i, 320 * i + 320), 10)));
      const message = squeeze(subtract(spread(ciphertext.subarray(320 * K), 4), back(product(s, u))), 1);
      const both = sha3(64, join(message, hash)), again = hide(key, message, both.subarray(32));
      // What wasn't made as it should be gives a secret nobody else has, and says nothing.
      const other = shake256(32, join(random.subarray(32), ciphertext));
      const keep = again.reduce((d, b, i) => d | b ^ ciphertext[i]!, 0) - 1 >> 31;
      return Uint8Array.from(other, (b, i) => b & ~keep | both[i]! & keep);
    },
  };
}

// The browser's own, which TypeScript doesn't know yet.

const ALGORITHM = "ML-KEM-768";
interface Native {
  generateKey(algorithm: string, extractable: boolean, uses: string[]): Promise<CryptoKeyPair>;
  importKey(format: string, key: Uint8Array, algorithm: string, extractable: boolean, uses: string[]): Promise<CryptoKey>;
  exportKey(format: string, key: CryptoKey): Promise<ArrayBuffer>;
  encapsulateBits(algorithm: string, key: CryptoKey): Promise<{ sharedKey: ArrayBuffer; ciphertext: ArrayBuffer }>;
  decapsulateBits(algorithm: string, key: CryptoKey, ciphertext: Uint8Array): Promise<ArrayBuffer>;
}
const native = (): Native | undefined => {
  const subtle = (crypto as { subtle?: unknown }).subtle as Native | undefined;
  return typeof subtle?.encapsulateBits === "function" ? subtle : undefined;
};

export async function encapsulate(key: Uint8Array): Promise<{ secret: Bytes; ciphertext: Bytes }> {
  const own = native();
  let to: CryptoKey | undefined;
  try {
    to = await own?.importKey("raw-public", key, ALGORITHM, false, ["encapsulateBits"]);
  } catch {
    // It has other sizes only, or this is no key, which is found out here.
  }
  if (!own || !to) return encapsulateHere(key);
  const { sharedKey, ciphertext } = await own.encapsulateBits(ALGORITHM, to);
  return { secret: new Uint8Array(sharedKey), ciphertext: new Uint8Array(ciphertext) };
}

export async function pair(): Promise<Pair> {
  const own = native();
  let made: CryptoKeyPair | undefined;
  try {
    made = await own?.generateKey(ALGORITHM, false, ["encapsulateBits", "decapsulateBits"]);
  } catch {
    // It has other sizes only.
  }
  if (!own || !made) return pairHere();
  const { publicKey, privateKey } = made;
  return {
    key: new Uint8Array(await own.exportKey("raw-public", publicKey)),
    open: async ciphertext => new Uint8Array(await own.decapsulateBits(ALGORITHM, privateKey, ciphertext)),
  };
}
