// Reads a QR code in a picture from a camera: one that qr.ts drew, which is text in bytes at error correction level M.
// Nothing leaves the device. It is part of the page a phone meets first (internal/pagehost), where no browser that page
// is for can be relied on to read a code itself.
import { blank, MASKS, times, version } from "./qr.js";
/** Dark and light, each point against what is around it: a screen's light is uneven, and so is a camera's. */
function inked(pixels, width, height) {
    const grey = new Uint8Array(width * height), sums = new Uint32Array((width + 1) * (height + 1)), ink = new Uint8Array(width * height);
    for (let y = 0; y < height; y++)
        for (let x = 0, row = 0; x < width; x++) {
            const at = (y * width + x) * 4;
            row += grey[at / 4] = (pixels[at] * 77 + pixels[at + 1] * 151 + pixels[at + 2] * 28) >> 8;
            sums[(y + 1) * (width + 1) + x + 1] = sums[y * (width + 1) + x + 1] + row;
        }
    const reach = Math.max(8, Math.min(width, height) >> 4);
    for (let y = 0; y < height; y++) {
        const top = Math.max(0, y - reach) * (width + 1), under = Math.min(height, y + reach + 1) * (width + 1);
        for (let x = 0; x < width; x++) {
            const left = Math.max(0, x - reach), right = Math.min(width, x + reach + 1);
            const sum = sums[under + right] - sums[under + left] - sums[top + right] + sums[top + left];
            ink[y * width + x] = grey[y * width + x] * (right - left) * (under - top) / (width + 1) < sum * 0.95 ? 1 : 0;
        }
    }
    return ink;
}
/** Whether five runs, dark first, are a corner's 1, 1, 3, 1 and 1 modules: the size of one, or 0. */
function ratio(runs) {
    const module = runs.reduce((a, b) => a + b, 0) / 7;
    return module >= 1 && runs.every((run, i) => Math.abs(run - module * (i === 2 ? 3 : 1)) < module * (i === 2 ? 1.2 : 0.7)) ? module : 0;
}
/** The corners in a picture, the most seen first. */
function corners(ink, width, height) {
    const found = [];
    /** The middle of a corner crossed at a point along a line, and its module there. */
    const across = (x, y, dx, dy) => {
        const runs = [0, 0, 0, 0, 0];
        const walk = (way) => {
            let step = way > 0 ? 1 : 0;
            for (let run = 2; run >= 0 && run <= 4; run += way) {
                for (;; step++) {
                    const px = x + dx * step * way, py = y + dy * step * way;
                    if (px < 0 || py < 0 || px >= width || py >= height || ink[py * width + px] !== (run % 2 ? 0 : 1))
                        break;
                    runs[run]++;
                }
                if (run === 2)
                    edge = step;
            }
            return edge;
        };
        let edge = 0;
        const back = walk(-1), on = walk(1), module = ratio(runs);
        return module ? { middle: (on - back) / 2, module } : null;
    };
    for (let y = 0; y < height; y += 2) {
        let runs = [], start = 0;
        for (let x = 1; x <= width; x++) {
            if (x < width && ink[y * width + x] === ink[y * width + x - 1])
                continue;
            runs = [...runs.slice(-4), x - start];
            start = x;
            if (!ink[y * width + x - 1] || runs.length < 5 || !ratio(runs))
                continue;
            const cx = Math.floor(x - runs[4] - runs[3] - runs[2] / 2);
            if (!ink[y * width + cx])
                continue;
            const down = across(cx, y, 0, 1);
            if (!down)
                continue;
            const cy = Math.floor(y + down.middle), level = ink[cy * width + cx] ? across(cx, cy, 1, 0) : null;
            if (!level)
                continue;
            const at = { x: cx + level.middle + 0.5, y: y + down.middle + 0.5 }, module = (down.module + level.module) / 2;
            const same = found.find((c) => Math.hypot(c.x - at.x, c.y - at.y) < c.module * 3);
            if (!same) {
                found.push(Object.assign(Object.assign({}, at), { module, seen: 1 }));
                continue;
            }
            const n = same.seen++;
            for (const [k, value] of [["x", at.x], ["y", at.y], ["module", module]])
                same[k] = (same[k] * n + value) / same.seen;
        }
    }
    return found.sort((a, b) => b.seen - a.seen).slice(0, 7);
}
/** Where a module of the code is in the picture, from four points of the code and where each of them is. */
function projection(from, to) {
    const rows = from.flatMap(({ x, y }, i) => {
        const { x: u, y: v } = to[i];
        return [[x, y, 1, 0, 0, 0, -u * x, -u * y, u], [0, 0, 0, x, y, 1, -v * x, -v * y, v]];
    });
    for (let i = 0; i < 8; i++) {
        let most = i;
        for (let j = i + 1; j < 8; j++)
            if (Math.abs(rows[j][i]) > Math.abs(rows[most][i]))
                most = j;
        [rows[i], rows[most]] = [rows[most], rows[i]];
        const row = rows[i].map((value) => value / rows[i][i]);
        for (let j = 0; j < 8; j++)
            rows[j] = j === i ? row : rows[j].map((value, k) => value - rows[j][i] * row[k]);
    }
    const [a, b, c, d, e, f, g, h] = rows.map((row) => row[8]);
    return (x, y) => ({ x: (a * x + b * y + c) / (g * x + h * y + 1), y: (d * x + e * y + f) / (g * x + h * y + 1) });
}
const POWERS = new Uint8Array(510), LOGS = new Uint8Array(256);
for (let i = 0, power = 1; i < 255; i++, power = times(power, 2)) {
    POWERS[i] = POWERS[i + 255] = power;
    LOGS[power] = i;
}
const over = (a, b) => a && POWERS[LOGS[a] + 255 - LOGS[b]];
/** The value at x of a polynomial, its lowest term first. */
const valueAt = (terms, x) => terms.reduceRight((sum, term) => times(sum, x) ^ term, 0);
/** Puts right the words of a block that were read wrong, up to half as many as its check words. Says whether it could. */
function corrected(block, check) {
    const syndromes = Array.from({ length: check }, (_, i) => block.reduce((sum, word) => times(sum, POWERS[i]) ^ word, 0));
    if (syndromes.every((s) => !s))
        return true;
    let locator = [1], before = [1], errors = 0, shift = 1, last = 1;
    syndromes.forEach((s, i) => {
        const off = locator.reduce((sum, term, k) => k && k <= errors ? sum ^ times(term, syndromes[i - k]) : sum, s);
        if (!off)
            return void shift++;
        const old = locator, by = over(off, last);
        locator = Array.from({ length: Math.max(old.length, before.length + shift) }, (_, k) => { var _a, _b; return ((_a = old[k]) !== null && _a !== void 0 ? _a : 0) ^ times((_b = before[k - shift]) !== null && _b !== void 0 ? _b : 0, by); });
        if (2 * errors > i)
            return void shift++;
        [errors, before, last, shift] = [i + 1 - errors, old, off, 1];
    });
    if (2 * errors > check)
        return false;
    const values = syndromes.map((_, i) => locator.reduce((sum, term, k) => k <= i ? sum ^ times(term, syndromes[i - k]) : sum, 0));
    const slope = locator.slice(1).map((term, k) => k % 2 ? 0 : term);
    let right = 0;
    block.forEach((_, i) => {
        const power = block.length - 1 - i, inverse = POWERS[255 - power];
        if (valueAt(locator, inverse))
            return;
        block[i] ^= times(POWERS[power], over(valueAt(values, inverse), valueAt(slope, inverse)));
        right++;
    });
    return right === errors;
}
/** The text of a code from its modules, or nothing if they aren't one. */
function reading(v, dark) {
    const { size, check, blocks, words } = version(v), { drawn, fixed, places, format } = blank(v);
    let mask = 0, least = Infinity, all = 0;
    for (let m = 0; m < 8; m++) {
        format(m);
        let off = all = 0;
        fixed.forEach((is, at) => {
            if (!is)
                return;
            all++;
            if (drawn[at] !== dark[at])
                off++;
        });
        if (off < least)
            [mask, least] = [m, off];
    }
    if (least > all / 5)
        return null;
    const read = Array.from({ length: blocks }, () => []);
    const room = words - check * blocks, short = Math.floor(room / blocks), shorts = blocks - room % blocks;
    for (let i = 0; i < words; i++) {
        let word = 0;
        for (const at of places.slice(i * 8, i * 8 + 8))
            word = word << 1 | dark[at] ^ (MASKS[mask](at % size, Math.floor(at / size)) === 0 ? 1 : 0);
        // Every block has a word in turn. The last of the data is the longer blocks' alone.
        read[i < short * blocks ? i % blocks : i < room ? shorts + i - short * blocks : (i - room) % blocks].push(word);
    }
    if (!read.every((block) => corrected(block, check)))
        return null;
    const data = read.flatMap((block) => block.slice(0, -check));
    if (data[0] >> 4 !== 4)
        return null;
    const bytes = data.map((word, i) => { var _a; return (word & 15) << 4 | ((_a = data[i + 1]) !== null && _a !== void 0 ? _a : 0) >> 4; });
    const [from, length] = v < 10 ? [1, bytes[0]] : [2, bytes[0] << 8 | bytes[1]];
    return from + length < data.length ? new TextDecoder().decode(Uint8Array.from(bytes.slice(from, from + length))) : null;
}
/** The text of the code in a picture, four bytes a pixel row by row, or nothing. */
export function scan(pixels, width, height) {
    const ink = inked(pixels, width, height);
    const dark = (x, y) => x >= 0 && y >= 0 && x < width && y < height ? ink[Math.floor(y) * width + Math.floor(x)] : 0;
    const all = corners(ink, width, height), apart = (a, b) => Math.hypot(a.x - b.x, a.y - b.y);
    for (const top of all)
        for (const right of all)
            for (const under of all) {
                // The code's own corner, the one to its right and the one under it, as they are seen from the front.
                const wide = apart(top, right), high = apart(top, under), module = (top.module + right.module + under.module) / 3;
                const turn = (right.x - top.x) * (under.y - top.y) - (right.y - top.y) * (under.x - top.x);
                if (turn < wide * high * 0.7 || Math.abs(wide - high) > (wide + high) / 4 ||
                    [top, right, under].some((c) => Math.abs(c.module - module) > module * 0.4))
                    continue;
                // A module was measured along the picture's edges, which cross a turned code aslant.
                const aslant = Math.max(Math.abs(right.x - top.x), Math.abs(right.y - top.y)) / wide;
                const near = ((wide / (top.module + right.module) + high / (top.module + under.module)) / aslant - 10) / 4;
                for (const v of [0, 1, -1, 2, -2].map((by) => Math.round(near) + by)) {
                    if (v < 1 || v > 40)
                        continue;
                    const { size } = version(v), far = size - 3.5;
                    const known = [{ x: 3.5, y: 3.5 }, { x: far, y: 3.5 }, { x: 3.5, y: far }], seen = [top, right, under];
                    // The smaller a corner is seen, the further off it is: its size falls with one to two powers of that.
                    const [a, b, c] = [top, right, under].map((at) => at.module ** (-2 / 3)), depth = b + c - a;
                    const guess = { x: (right.x * b + under.x * c - top.x * a) / depth, y: (right.y * b + under.y * c - top.y * a) / depth };
                    let place = projection([...known, { x: far, y: far }], [...seen, guess]);
                    if (v > 1) {
                        // The mark near the fourth corner says how the code leans. It is looked for around where it is with no lean.
                        const mark = size - 6.5, reach = Math.min(9, size / 6);
                        let most = 0, sum = { x: 0, y: 0, n: 0 };
                        for (let y = -reach; y <= reach; y += 0.34)
                            for (let x = -reach; x <= reach; x += 0.34) {
                                let fits = 0;
                                for (let i = -2; i <= 2; i++)
                                    for (let j = -2; j <= 2; j++) {
                                        const p = place(mark + x + j, mark + y + i);
                                        if (dark(p.x, p.y) === (Math.max(Math.abs(i), Math.abs(j)) === 1 ? 0 : 1))
                                            fits++;
                                    }
                                if (fits > most)
                                    [most, sum] = [fits, { x: 0, y: 0, n: 0 }];
                                if (fits === most)
                                    sum = { x: sum.x + x, y: sum.y + y, n: sum.n + 1 };
                            }
                        if (most > 21)
                            place = projection([...known, { x: mark, y: mark }], [...seen, place(mark + sum.x / sum.n, mark + sum.y / sum.n)]);
                    }
                    const modules = new Uint8Array(size * size);
                    for (let y = 0; y < size; y++)
                        for (let x = 0; x < size; x++) {
                            let ones = 0;
                            for (const [dx, dy] of [[0.5, 0.5], [0.3, 0.5], [0.7, 0.5], [0.5, 0.3], [0.5, 0.7]]) {
                                const p = place(x + dx, y + dy);
                                ones += dark(p.x, p.y);
                            }
                            modules[y * size + x] = ones > 2 ? 1 : 0;
                        }
                    const text = reading(v, modules);
                    if (text !== null)
                        return text;
                }
            }
    return null;
}
