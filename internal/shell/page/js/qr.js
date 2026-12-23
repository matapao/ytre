// A QR code of a text, drawn on this device: the key in a link's fragment never leaves it. Text in bytes of UTF-8 at
// error correction level M, as ISO/IEC 18004 lays it out.
/** At level M, by version: the check words of each block, and the number of blocks. */
const CHECK = [10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26, 26, ...Array(19).fill(28)];
const BLOCKS = [1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16, 17, 17, 18, 20, 21, 23, 25, 26, 28, 29, 31, 33, 35, 37, 38, 40, 43, 45, 47, 49];
/** The clear modules around a code. */
const CLEAR = 4;
export function version(v) {
    const size = 17 + 4 * v, align = [];
    let modules = (16 * v + 128) * v + 64;
    if (v > 1) {
        const n = Math.floor(v / 7) + 2, step = v === 32 ? 26 : Math.ceil((4 * v + 4) / (2 * n - 2)) * 2;
        for (let i = 0; i < n - 1; i++)
            align.unshift(size - 7 - i * step);
        align.unshift(6);
        modules -= (25 * n - 10) * n - 55 + (v > 6 ? 36 : 0);
    }
    return { size, align, words: modules >> 3, check: CHECK[v - 1], blocks: BLOCKS[v - 1] };
}
/** The product in the field of 256 elements, modulo x⁸+x⁴+x³+x²+1. */
export function times(a, b) {
    let product = 0;
    for (let bit = 7; bit >= 0; bit--) {
        product = (product << 1) ^ (product >> 7) * 0x11d;
        if (b >> bit & 1)
            product ^= a;
    }
    return product;
}
/** The Reed–Solomon check words of data: its remainder by (x − 2⁰)(x − 2¹)…, n factors. */
function checkWords(data, n) {
    var _a;
    const divisor = new Uint8Array(n);
    divisor[n - 1] = 1;
    for (let i = 0, root = 1; i < n; i++, root = times(root, 2)) {
        for (let j = 0; j < n; j++)
            divisor[j] = times(divisor[j], root) ^ ((_a = divisor[j + 1]) !== null && _a !== void 0 ? _a : 0);
    }
    const rest = new Uint8Array(n);
    for (const word of data) {
        const factor = word ^ rest[0];
        rest.copyWithin(0, 1);
        rest[n - 1] = 0;
        for (let j = 0; j < n; j++)
            rest[j] ^= times(divisor[j], factor);
    }
    return rest;
}
/** The words of a code in the order they are drawn, and the smallest version with room for them. */
function encode(text) {
    const bytes = new TextEncoder().encode(text);
    for (let v = 1; v <= 40; v++) {
        const of = version(v), room = of.words - of.check * of.blocks;
        // The mode takes half a byte, so everything after it is shifted by as much.
        const said = Uint8Array.from([...(v > 9 ? [bytes.length >> 8] : []), bytes.length & 255, ...bytes]);
        if (v < 10 && bytes.length > 255 || said.length + 1 > room)
            continue;
        const data = new Uint8Array(room);
        data[0] = 4 << 4;
        said.forEach((b, i) => {
            data[i] |= b >> 4;
            data[i + 1] = (b & 15) << 4;
        });
        for (let i = said.length + 1, pad = 0xec; i < room; i++, pad ^= 0xec ^ 0x11)
            data[i] = pad;
        const short = Math.floor(room / of.blocks), shorts = of.blocks - room % of.blocks;
        const blocks = [], checks = [];
        for (let i = 0, at = 0; i < of.blocks; i++) {
            const block = data.subarray(at, at += short + (i < shorts ? 0 : 1));
            blocks.push(block);
            checks.push(checkWords(block, of.check));
        }
        const words = [];
        for (const [parts, most] of [[blocks, short + 1], [checks, of.check]]) {
            for (let i = 0; i < most; i++)
                for (const part of parts)
                    if (i < part.length)
                        words.push(part[i]);
        }
        return { v, of, words: Uint8Array.from(words) };
    }
    throw new RangeError("The text is too long for a QR code.");
}
/** value followed by its check bits: the remainder by a generator of the given degree. */
function checked(value, generator, degree) {
    let rest = value;
    for (let i = 0; i < degree; i++)
        rest = (rest << 1) ^ (rest >> (degree - 1)) * generator;
    return value << degree | rest;
}
export const MASKS = [
    (x, y) => (x + y) % 2, (_, y) => y % 2, x => x % 3, (x, y) => (x + y) % 3,
    (x, y) => (Math.floor(x / 3) + Math.floor(y / 2)) % 2, (x, y) => x * y % 2 + x * y % 3,
    (x, y) => (x * y % 2 + x * y % 3) % 2, (x, y) => ((x + y) % 2 + x * y % 3) % 2,
];
/** How hard a code is to read, as the standard scores it: long runs, 2 by 2 blocks, what looks like a corner, and uneven ink. */
function penalty(dark, size) {
    var _a;
    var _b, _c;
    let score = 0, ink = 0;
    for (let a = 0; a < size; a++) {
        let row = "", column = "";
        for (let b = 0; b < size; b++) {
            const at = a * size + b, here = dark[at];
            row += here;
            column += dark[b * size + a];
            ink += here;
            if (a && b && here === dark[at - 1] && here === dark[at - size] && here === dark[at - size - 1])
                score += 3;
        }
        for (const line of [row, column]) {
            for (const run of (_b = line.match(/0{5,}|1{5,}/g)) !== null && _b !== void 0 ? _b : [])
                score += run.length - 2;
            score += 40 * ((_c = (_a = line.match(/(?=10111010000|00001011101)/g)) === null || _a === void 0 ? void 0 : _a.length) !== null && _c !== void 0 ? _c : 0);
        }
    }
    const all = size * size;
    return score + 10 * Math.floor(Math.abs(ink * 20 - all * 10) / all);
}
/** What every code of a version has, row by row: the modules that aren't words, set in fixed, and the places of the words'
 *  bits in the order they are drawn. format draws the mask a code is drawn with. */
export function blank(v) {
    const { size, align } = version(v);
    const drawn = new Uint8Array(size * size), fixed = new Uint8Array(size * size);
    const set = (x, y, on) => {
        if (x < 0 || y < 0 || x >= size || y >= size)
            return;
        drawn[y * size + x] = on ? 1 : 0;
        fixed[y * size + x] = 1;
    };
    /** Squares around a centre, dark in the rings given. */
    const rings = (cx, cy, reach, dark) => {
        for (let y = -reach; y <= reach; y++)
            for (let x = -reach; x <= reach; x++) {
                set(cx + x, cy + y, dark.includes(Math.max(Math.abs(x), Math.abs(y))));
            }
    };
    for (let i = 0; i < size; i++) {
        set(6, i, i % 2 === 0);
        set(i, 6, i % 2 === 0);
    }
    for (const [x, y] of [[3, 3], [size - 4, 3], [3, size - 4]])
        rings(x, y, 4, [0, 1, 3]);
    for (const x of align)
        for (const y of align) {
            const corner = (x === 6 && y === 6) || (x === 6 && y === size - 7) || (x === size - 7 && y === 6);
            if (!corner)
                rings(x, y, 2, [0, 2]);
        }
    if (v > 6) {
        const bits = checked(v, 0x1f25, 12);
        for (let i = 0; i < 18; i++) {
            const long = size - 11 + i % 3, short = Math.floor(i / 3);
            set(long, short, bits >> i & 1);
            set(short, long, bits >> i & 1);
        }
    }
    const format = (mask) => {
        // Level M is 00, so the mask alone is the value.
        const bits = checked(mask, 0x537, 10) ^ 0x5412;
        for (let i = 0; i < 15; i++) {
            const on = bits >> i & 1;
            if (i < 8)
                set(size - 1 - i, 8, on);
            else
                set(8, size - 15 + i, on);
            if (i < 6)
                set(8, i, on);
            else if (i < 8)
                set(8, i + 1, on);
            else if (i === 8)
                set(7, 8, on);
            else
                set(14 - i, 8, on);
        }
        set(8, size - 8, true);
    };
    format(0);
    const places = [];
    for (let right = size - 1; right > 0; right -= 2) {
        if (right === 6)
            right = 5; // the column of the timing pattern
        const up = (right + 1 & 2) === 0;
        for (let i = 0; i < size; i++)
            for (const x of [right, right - 1]) {
                const at = (up ? size - 1 - i : i) * size + x;
                if (!fixed[at])
                    places.push(at);
            }
    }
    return { drawn, fixed, places, format };
}
/** The modules of a code row by row, 1 where it is dark. */
export function qrModules(text) {
    const { v, of: { size }, words } = encode(text);
    const { drawn, places, format } = blank(v);
    let best = new Uint8Array(), least = Infinity;
    MASKS.forEach((mask, n) => {
        places.forEach((at, i) => {
            var _a;
            const bit = ((_a = words[i >> 3]) !== null && _a !== void 0 ? _a : 0) >> (7 - i % 8) & 1;
            drawn[at] = bit ^ (mask(at % size, Math.floor(at / size)) === 0 ? 1 : 0);
        });
        format(n);
        const score = penalty(drawn, size);
        if (score < least)
            [best, least] = [drawn.slice(), score];
    });
    return { size, dark: best };
}
/** The picture of a code, for an img. paper is the colour behind it, if it needs one of its own. */
export function qrImage(text, paper = "none") {
    const { size, dark } = qrModules(text);
    const all = size + 2 * CLEAR;
    let path = "";
    for (let y = 0; y < size; y++) {
        for (let x = 0, end; x < size; x = end) {
            end = x + 1;
            if (!dark[y * size + x])
                continue;
            while (end < size && dark[y * size + end])
                end++;
            path += `M${x + CLEAR},${y + CLEAR}h${end - x}v1h-${end - x}z`;
        }
    }
    return "data:image/svg+xml," + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${all} ${all}" width="${all * 8}" height="${all * 8}" shape-rendering="crispEdges">` +
        `<rect fill="${paper}" width="${all}" height="${all}"/><path fill="#101628" d="${path}"/></svg>`);
}
