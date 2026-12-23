// A code of qr.ts is read from pictures as a phone's camera takes them of a screen: turned, leaning, blurred, noisy and
// unevenly lit. The pictures are drawn here, the same each time.
import assert from "node:assert/strict";
import test from "node:test";
import { qrModules } from "../../internal/pagehost/qr.js";
import { scan } from "../../internal/pagehost/scan.js";

const link = "https://habcdefghijklmnopqrstuvwxyz.p.example.test/#c=ABCDEFGH&h=" + "Hh0_".repeat(11).slice(1) + "&k=" + "Kk1-".repeat(22).slice(1) + "&n=c" + "abcd2345".repeat(6) + ".gateway.example.test";

/** A picture of a code: how much of its height the code takes, its turn, how much it leans away, and the camera's faults. */
function picture(text, { width = 720, height = 720, part = 0.6, turn = 0, lean = 0, side = 0, blur = 0, noise = 0, light = 0, x: aside = 0, spoilt = 0 } = {}) {
  const { size, dark } = qrModules(text), pixels = new Uint8ClampedArray(width * height * 4).fill(255);
  let seed = 7;
  const random = () => (seed = seed * 48271 % 2147483647) / 2147483647;
  const grey = new Float64Array(width * height), whole = size + 8, scale = height * part / size;
  const cos = Math.cos(turn), sin = Math.sin(turn);
  for (let y = 0; y < height; y++) for (let x = 0; x < width; x++) {
    let ink = 0;
    for (const [sx, sy] of [[0.25, 0.25], [0.75, 0.25], [0.25, 0.75], [0.75, 0.75]]) {
      const px = (x + sx - width / 2 - aside) / scale, py = (y + sy - height / 2) / scale;
      const depth = 1 / (1 - lean * py / size - side * px / size);
      const u = (px * cos + py * sin) * depth + whole / 2, v = (py * cos - px * sin) * depth + whole / 2;
      if (u < 0 || v < 0 || u >= whole || v >= whole) ink += (x >> 5 ^ y >> 5) & 1 ? 0.6 : 0.3; // what is around the code
      else if (u >= 4 && v >= 4 && u < size + 4 && v < size + 4 && dark[Math.floor(v - 4) * size + Math.floor(u - 4)]) ink += 1;
    }
    grey[y * width + x] = 225 - ink * 45;
  }
  for (let pass = 0; pass < blur; pass++) for (const step of [1, width]) {
    const from = grey.slice();
    for (let i = step; i < grey.length - step; i++) grey[i] = (from[i - step] + from[i] * 2 + from[i + step]) / 4;
  }
  for (let i = 0; i < grey.length; i++) {
    const lit = grey[i] * (1 - light * (i % width) / width) + (random() - 0.5) * noise;
    pixels.fill(lit, i * 4, i * 4 + 3);
  }
  if (spoilt) for (let y = 0; y < spoilt; y++) pixels.fill(240, ((height / 2 + y) * width + width / 2) * 4, ((height / 2 + y) * width + width / 2 + spoilt) * 4);
  return [pixels, width, height];
}

const views = {
  "straight on": {}, "small": { part: 0.42 }, "filling the picture": { part: 0.84 }, "in a wide picture, to one side": { width: 1280, x: 230 },
  "turned a little": { turn: 0.2 }, "turned a quarter": { turn: Math.PI / 2 }, "upside down": { turn: Math.PI + 0.1 }, "turned aslant": { turn: 0.7 },
  "leaning back": { lean: 0.25 }, "from the side": { side: -0.25 }, "leaning and turned": { lean: 0.15, side: 0.15, turn: -0.3 },
  "out of focus": { blur: 6 }, "noisy": { noise: 70 }, "unevenly lit": { light: 0.6 }, "all of it": { lean: 0.12, side: -0.1, turn: 0.15, blur: 3, noise: 30, light: 0.4 },
  "with a reflection on it": { spoilt: 40 },
};

test("a pairing link is read as a camera sees it", async (t) => {
  assert.ok(link.length > 270 && link.length < 330, String(link.length));
  for (const [name, view] of Object.entries(views)) await t.test(name, () => assert.equal(scan(...picture(link, view)), link));
});

test("short and long texts are read, in any script", () => {
  for (const text of ["", "a", "blåbær æøå 漢字", "x".repeat(120), "y".repeat(700)]) assert.equal(scan(...picture(text, { part: 0.8 })), text);
});

test("nothing is read where there is no code, or too little of one", () => {
  const [pixels, width, height] = picture(link);
  assert.equal(scan(new Uint8ClampedArray(pixels.length).fill(128), width, height), null);
  assert.equal(scan(pixels.slice(0, width * 300 * 4), width, 300), null);
  assert.equal(scan(...picture(link, { spoilt: 260 })), null);
  let seed = 3;
  assert.equal(scan(pixels.map(() => (seed = seed * 48271 % 2147483647) & 255), width, height), null);
});
