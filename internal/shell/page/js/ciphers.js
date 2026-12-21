// The cryptography of the setup page (seal.ts), as Web Crypto has it: SHA-256, HKDF, PBKDF2, AES-256-GCM and ECDH on
// P-256. Only for a page with a plain address, where a browser offers none of it. JavaScript takes a time that depends
// on the values, so a key in here is made for one message and is gone with the page.
var __classPrivateFieldGet = (this && this.__classPrivateFieldGet) || function (receiver, state, kind, f) {
    if (kind === "a" && !f) throw new TypeError("Private accessor was defined without a getter");
    if (typeof state === "function" ? receiver !== state || !f : !state.has(receiver)) throw new TypeError("Cannot read private member from an object whose class did not declare it");
    return kind === "m" ? f : kind === "a" ? f.call(receiver) : f ? f.value : state.get(receiver);
};
var __classPrivateFieldSet = (this && this.__classPrivateFieldSet) || function (receiver, state, value, kind, f) {
    if (kind === "m") throw new TypeError("Private method is not writable");
    if (kind === "a" && !f) throw new TypeError("Private accessor was defined without a setter");
    if (typeof state === "function" ? receiver !== state || !f : !state.has(receiver)) throw new TypeError("Cannot write private member to an object whose class did not declare it");
    return (kind === "a" ? f.call(receiver, value) : f ? f.value = value : state.set(receiver, value)), value;
};
var _AES_instances, _AES_keys, _AES_hash, _AES_block, _AES_stream, _AES_tag;
const view = (b) => new DataView(b.buffer, b.byteOffset, b.byteLength);
export function concat(...parts) {
    const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0));
    let at = 0;
    for (const part of parts) {
        out.set(part, at);
        at += part.length;
    }
    return out;
}
// SHA-256 (FIPS 180-4). Its constants are the first 32 bits of the fractions of the roots of the first primes.
const primes = [];
for (let n = 2; primes.length < 64; n++)
    if (primes.every(p => n % p))
        primes.push(n);
/** The first 32 bits of the fraction of the degree-th root of n, found in whole numbers. */
function rootBits(n, degree) {
    const target = BigInt(n) << 32n * degree;
    let low = 0n, high = 1n << 40n;
    while (high - low > 1n) {
        const middle = low + high >> 1n;
        if (middle ** degree <= target)
            low = middle;
        else
            high = middle;
    }
    return Number(low & 0xffffffffn);
}
const START = Uint32Array.from(primes.slice(0, 8), p => rootBits(p, 2n));
const ROUNDS = Uint32Array.from(primes, p => rootBits(p, 3n));
const turn = (x, n) => x >>> n | x << 32 - n;
const schedule = new Uint32Array(64);
function compress(state, block, at) {
    for (let i = 0; i < 16; i++)
        schedule[i] = block.getUint32(at + 4 * i);
    for (let i = 16; i < 64; i++) {
        const x = schedule[i - 15], y = schedule[i - 2];
        schedule[i] = schedule[i - 16] + schedule[i - 7] + (turn(x, 7) ^ turn(x, 18) ^ x >>> 3) + (turn(y, 17) ^ turn(y, 19) ^ y >>> 10);
    }
    let a = state[0], b = state[1], c = state[2], d = state[3], e = state[4], f = state[5], g = state[6], h = state[7];
    for (let i = 0; i < 64; i++) {
        const t = h + (turn(e, 6) ^ turn(e, 11) ^ turn(e, 25)) + (e & f ^ ~e & g) + ROUNDS[i] + schedule[i] | 0;
        const u = (turn(a, 2) ^ turn(a, 13) ^ turn(a, 22)) + (a & b ^ a & c ^ b & c) | 0;
        h = g;
        g = f;
        f = e;
        e = d + t | 0;
        d = c;
        c = b;
        b = a;
        a = t + u | 0;
    }
    state[0] += a;
    state[1] += b;
    state[2] += c;
    state[3] += d;
    state[4] += e;
    state[5] += f;
    state[6] += g;
    state[7] += h;
}
/** Hashes data after what the state has taken in already, before bytes of it. */
function finish(from, before, data) {
    const state = from.slice(), padded = new Uint8Array((data.length + 72 >> 6) * 64);
    padded.set(data);
    padded[data.length] = 0x80;
    const blocks = view(padded);
    blocks.setUint32(padded.length - 8, Math.floor((before + data.length) / 0x20000000));
    blocks.setUint32(padded.length - 4, (before + data.length) * 8 >>> 0);
    for (let at = 0; at < padded.length; at += 64)
        compress(state, blocks, at);
    const out = new Uint8Array(32);
    state.forEach((word, i) => view(out).setUint32(4 * i, word));
    return out;
}
export const sha256 = (data) => finish(START, 0, data);
/** HMAC (RFC 2104) with one key, whose two blocks are hashed once. */
function hmac(key) {
    const block = new Uint8Array(64);
    block.set(key.length > 64 ? sha256(key) : key);
    const [inner, outer] = [0x36, 0x5c].map(pad => {
        const state = START.slice();
        compress(state, view(block.map(b => b ^ pad)), 0);
        return state;
    });
    return data => finish(outer, 64, finish(inner, 64, data));
}
/** 32 bytes from a shared secret (RFC 5869). */
export const hkdf = (secret, salt, info) => hmac(hmac(salt)(secret))(concat(info, Uint8Array.of(1)));
/** 32 bytes from a password (RFC 8018), which take as long to find as the rounds say. */
export function pbkdf2(password, salt, rounds) {
    const mac = hmac(password);
    let last = mac(concat(salt, Uint8Array.of(0, 0, 0, 1)));
    const out = last.slice();
    for (let i = 1; i < rounds; i++) {
        last = mac(last);
        for (let j = 0; j < 32; j++)
            out[j] ^= last[j];
    }
    return out;
}
// AES-256 (FIPS 197) in Galois/Counter Mode (NIST SP 800-38D), with a nonce of 12 bytes and a tag of 16.
const double = (b) => (b << 1 ^ (b >> 7) * 0x11b) & 255;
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
export class AES {
    constructor(key) {
        _AES_instances.add(this);
        _AES_keys.set(this, new Uint8Array(240));
        _AES_hash.set(this, void 0);
        const keys = __classPrivateFieldGet(this, _AES_keys, "f");
        keys.set(key);
        for (let i = 32, round = 1; i < 240; i += 4) {
            let word = keys.slice(i - 4, i);
            if (i % 32 === 0) {
                word = Uint8Array.of(word[1], word[2], word[3], word[0]).map(b => SUBSTITUTE[b]);
                word[0] ^= round;
                round = double(round);
            }
            else if (i % 32 === 16)
                word = word.map(b => SUBSTITUTE[b]);
            for (let j = 0; j < 4; j++)
                keys[i + j] = keys[i + j - 32] ^ word[j];
        }
        __classPrivateFieldSet(this, _AES_hash, whole(__classPrivateFieldGet(this, _AES_instances, "m", _AES_block).call(this, new Uint8Array(16))), "f");
    }
    seal(nonce, plain) {
        const hidden = __classPrivateFieldGet(this, _AES_instances, "m", _AES_stream).call(this, nonce, plain);
        return concat(hidden, __classPrivateFieldGet(this, _AES_instances, "m", _AES_tag).call(this, nonce, hidden));
    }
    open(nonce, box) {
        const hidden = box.slice(0, -16), tag = box.slice(-16);
        const differs = tag.length !== 16 || __classPrivateFieldGet(this, _AES_instances, "m", _AES_tag).call(this, nonce, hidden).reduce((d, b, i) => d | b ^ tag[i], 0);
        if (differs)
            throw new Error("This was not sealed with the same key.");
        return __classPrivateFieldGet(this, _AES_instances, "m", _AES_stream).call(this, nonce, hidden);
    }
}
_AES_keys = new WeakMap(), _AES_hash = new WeakMap(), _AES_instances = new WeakSet(), _AES_block = function _AES_block(input) {
    const keys = __classPrivateFieldGet(this, _AES_keys, "f");
    let state = input.map((b, i) => b ^ keys[i]);
    for (let round = 1; round < 15; round++) {
        // Each byte substituted, and each row turned by its number.
        const moved = state.map((_, i) => SUBSTITUTE[state[(i + 4 * (i % 4)) % 16]]);
        state = moved.map((b, i) => {
            const column = i - i % 4, next = moved[column + (i + 1) % 4];
            const mixed = round === 14 ? b
                : double(b ^ next) ^ next ^ moved[column + (i + 2) % 4] ^ moved[column + (i + 3) % 4];
            return mixed ^ keys[16 * round + i];
        });
    }
    return state;
}, _AES_stream = function _AES_stream(nonce, data) {
    const counter = concat(nonce, new Uint8Array(4)), out = data.slice();
    for (let at = 0; at < data.length; at += 16) {
        view(counter).setUint32(12, at / 16 + 2);
        const mask = __classPrivateFieldGet(this, _AES_instances, "m", _AES_block).call(this, counter);
        for (let i = at; i < data.length && i < at + 16; i++)
            out[i] ^= mask[i - at];
    }
    return out;
}, _AES_tag = function _AES_tag(nonce, hidden) {
    const padded = new Uint8Array((hidden.length + 15 >> 4) * 16 + 16);
    padded.set(hidden);
    view(padded).setUint32(padded.length - 4, hidden.length * 8);
    let sum = 0n;
    for (let at = 0; at < padded.length; at += 16)
        sum = multiply(sum ^ whole(padded.subarray(at, at + 16)), __classPrivateFieldGet(this, _AES_hash, "f"));
    const mask = __classPrivateFieldGet(this, _AES_instances, "m", _AES_block).call(this, concat(nonce, Uint8Array.of(0, 0, 0, 1)));
    return sized(sum, 16).map((b, i) => b ^ mask[i]);
};
const whole = (b) => b.reduce((n, byte) => n << 8n | BigInt(byte), 0n);
function sized(n, length) {
    const out = new Uint8Array(length);
    for (let i = length - 1; i >= 0; i--, n >>= 8n)
        out[i] = Number(n & 255n);
    return out;
}
/** The product in GCM's field, whose first bit is the highest. */
function multiply(a, b) {
    let product = 0n;
    for (let bit = 127n; bit >= 0n; bit--) {
        if (a >> bit & 1n)
            product ^= b;
        b = b >> 1n ^ (b & 1n ? 0xe1n << 120n : 0n);
    }
    return product;
}
// Diffie–Hellman on P-256 (NIST SP 800-186 and 800-56A).
const P = 2n ** 256n - 2n ** 224n + 2n ** 192n + 2n ** 96n - 1n;
const ORDER = 0xffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551n;
const B = 0x5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604bn;
const BASE = [
    0x6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296n,
    0x4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5n,
];
const mod = (n) => (n % P + P) % P;
function divide(a, b) {
    let [r, next, x, y] = [P, mod(b), 0n, 1n];
    while (next)
        [r, next, x, y] = [next, r % next, y, x - r / next * y];
    return mod(a * x);
}
/** The sum of two points. None is the point at infinity. */
function add(a, b) {
    if (!a || !b)
        return a ?? b;
    if (a[0] === b[0] && mod(a[1] + b[1]) === 0n)
        return undefined;
    const slope = a[0] === b[0] ? divide(3n * a[0] * a[0] - 3n, 2n * a[1]) : divide(b[1] - a[1], b[0] - a[0]);
    const x = mod(slope * slope - a[0] - b[0]);
    return [x, mod(slope * (a[0] - x) - a[1])];
}
function multiple(point, n) {
    let sum, power = point;
    for (; n; n >>= 1n) {
        if (n & 1n)
            sum = add(sum, power);
        power = add(power, power);
    }
    if (!sum)
        throw new Error("This is no key.");
    return sum;
}
export const curve = {
    secret() {
        for (;;) {
            const n = whole(crypto.getRandomValues(new Uint8Array(32)));
            if (n > 0n && n < ORDER)
                return n;
        }
    },
    /** The public half: a point, as a 4 and its two coordinates. */
    share(secret) {
        const [x, y] = multiple(BASE, secret);
        return concat(Uint8Array.of(4), sized(x, 32), sized(y, 32));
    },
    shared(secret, share) {
        const x = whole(share.subarray(1, 33)), y = whole(share.subarray(33));
        if (share.length !== 65 || share[0] !== 4 || x >= P || y >= P || mod(y * y - x * x * x + 3n * x - B))
            throw new Error("This is no key.");
        return sized(multiple([x, y], secret)[0], 32);
    },
};
