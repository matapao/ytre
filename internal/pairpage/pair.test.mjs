import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { runInNewContext } from "node:vm";

const script = await readFile(new URL("./pair.js", import.meta.url), "utf8");
const zone = "custom.private.test";
const host = "a".repeat(26) + ".host1234." + zone;
const path = "/.webapps/pair?code=ABCD2345";
const target = "https://" + host + path;

// A root as the shell makes it for host1234 under the zone (Go's x509, P-256):
// a critical name constraint that permits host1234.custom.private.test alone
// and excludes every IPv4 and IPv6 address.
const shellRoot = [
  "MIICKTCCAc-gAwIBAgIBATAKBggqhkjOPQQDAjA-MRswGQYDVQQKExJZb3VyIHdlYmFwcHMgc2hlbGwxHzAdBgNVBAMTFndlYmFwcHMgc2hlbG",
  "wgaG9zdDEyMzQwHhcNMjYxMjAxMDAwMDAwWhcNMzYxMjAxMDAwMDAwWjA-MRswGQYDVQQKExJZb3VyIHdlYmFwcHMgc2hlbGwxHzAdBgNVBAMT",
  "FndlYmFwcHMgc2hlbGwgaG9zdDEyMzQwWTATBgcqhkjOPQIBBggqhkjOPQMBBwNCAAQIIV5hyURJCSTCOjwixQrhUmIEIfOUbQyhp-MmcYJ18x",
  "1sF4xZo0LMTn7EWwd81exp_IxC8n273gMALhRyzoBBo4G9MIG6MA4GA1UdDwEB_wQEAwIBBjATBgNVHSUEDDAKBggrBgEFBQcDATASBgNVHRMB",
  "Af8ECDAGAQH_AgEBMB0GA1UdDgQWBBTcwutBW0hi4tGjTDHEAdT-7_BBTDBgBgNVHR4BAf8EVjBUoCAwHoIcaG9zdDEyMzQuY3VzdG9tLnByaX",
  "ZhdGUudGVzdKEwMAqHCAAAAAAAAAAAMCKHIAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAMAoGCCqGSM49BAMCA0gAMEUCIQCbgsco",
  "tFMfxylN8-otLE2dD1uGeNkzNrBRLiHVvwRBEQIgKhjaqeFKcPk8hmd_-b89cxg_slYCB-l1GRmLmQt1KcQ",
].join("");

// A certificate's frame for the rest: the page reads its extensions and
// checks no signature, which the device does as it installs it.
function der(tag, ...parts) {
  const body = Buffer.concat(parts.map(p => Buffer.from(p)));
  const n = body.length;
  return Buffer.concat([Buffer.from([tag, ...(n < 128 ? [n] : n < 256 ? [0x81, n] : [0x82, n >> 8, n & 255])]), body]);
}
const seq = (...parts) => der(0x30, ...parts);
const alg = seq(der(0x06, [0x2a, 0x86, 0x48, 0xce, 0x3d, 0x04, 0x03, 0x02]));
function certificate(...extensions) {
  const tbs = seq(der(0xa0, der(0x02, [2])), der(0x02, [1]), alg, seq(), seq(), seq(), seq(alg, der(0x03, [0, 4])),
    der(0xa3, seq(...extensions)));
  return seq(tbs, alg, der(0x03, [0])).toString("base64url");
}
// Name constraints: permitted DNS names, excluded address ranges (address and mask).
function limits({ permitted = ["host1234." + zone], excluded = [Buffer.alloc(8), Buffer.alloc(32)], critical = true } = {}) {
  const subtrees = (tag, names) => der(tag, ...names.map(name => seq(name)));
  const value = seq(subtrees(0xa0, permitted.map(p => der(0x82, Buffer.from(p)))), subtrees(0xa1, excluded.map(ip => der(0x87, ip))));
  return seq(der(0x06, [0x55, 0x1d, 0x1e]), ...(critical ? [der(0x01, [0xff])] : []), der(0x04, value));
}
const basic = seq(der(0x06, [0x55, 0x1d, 0x13]), der(0x01, [0xff]), der(0x04, seq(der(0x01, [0xff]))));

// Run the embedded client against a fragment only. No browser or network.
async function page(next, { suffix = zone, root = shellRoot, extra = "", legacy = false } = {}) {
  const nodes = { fp: {}, ios: {}, crt: {}, next: {} };
  const body = { dataset: { zone: suffix, name: "Arne & <Co>", stem: "arne", incomplete: "Incomplete." } };
  await runInNewContext(script, {
    document: { body, getElementById: id => nodes[id] },
    location: { hash: "#r=" + root + "&n=" + encodeURIComponent(next) + extra, hostname: "trust.test", host: "trust.test" },
    URL: class extends URL { static createObjectURL(blob) { return blob; } },
    URLSearchParams, Blob, atob, btoa,
    crypto: legacy ? { subtle: crypto.subtle, getRandomValues: b => crypto.getRandomValues(b) } : crypto,
  });
  return { ...nodes, bad: body.dataset.bad };
}

test("pairing preserves the selected zone and generates distinct profile identifiers", async () => {
  for (const legacy of [false, true]) {
    const p = await page(target, { legacy });
    assert.equal(p.next.href, target);
    const ids = [...(await p.ios.href.text()).matchAll(/PayloadUUID<\/key><string>([^<]+)/g)].map(m => m[1]);
    assert.equal(new Set(ids).size, 2);
    const profile = await p.ios.href.text();
    assert.equal(profile.split("<string>Arne &amp; &lt;Co></string>").length, 3);
    assert.match(profile, /<string>arne-root\.cer<\/string>/);
    // Installed profiles are found by these in every distribution.
    assert.match(profile, /<string>sh\.webapps\.root\.[0-9a-f]{16}<\/string>/);
    assert.match(profile, /<string>sh\.webapps\.profile\.[0-9a-f]{16}<\/string>/);
    for (const id of ids) assert.match(id, /^[0-9A-F]{8}-[0-9A-F]{4}-4[0-9A-F]{3}-[89AB][0-9A-F]{3}-[0-9A-F]{12}$/);
  }
  const other = target.replace(zone, "edge.example:8443");
  const edgeRoot = certificate(basic, limits({ permitted: ["host1234.edge.example"] }));
  assert.equal((await page(other, { suffix: "", root: edgeRoot })).next.href, other);
  assert.equal((await page(other, { root: edgeRoot })).bad, "1");
});

test("only a root that vouches for the link's own shell alone is offered", async () => {
  assert.equal((await page(target, { root: certificate(basic, limits()) })).bad, undefined);
  assert.equal((await page(target, { root: certificate(limits({ permitted: ["HOST1234.custom.private.test"] })) })).bad, undefined);
  const real = Buffer.from(shellRoot, "base64url");
  const v4 = Buffer.alloc(8), v6 = Buffer.alloc(32);
  for (const [why, root, next = target] of [
    ["another shell's link", shellRoot, target.replace("host1234", "host5678")],
    ["no limits: trusted for every site", certificate(basic)],
    ["limits not marked critical", certificate(basic, limits({ critical: false }))],
    ["another shell", certificate(limits({ permitted: ["host5678." + zone] }))],
    ["the whole zone", certificate(limits({ permitted: [zone] }))],
    ["another site as well", certificate(limits({ permitted: ["host1234." + zone, "bank.example"] }))],
    ["no permitted name", certificate(limits({ permitted: [] }))],
    ["IPv6 addresses left open", certificate(limits({ excluded: [v4] }))],
    ["IPv4 addresses left open", certificate(limits({ excluded: [v6, v6] }))],
    ["part of IPv4 left open", certificate(limits({ excluded: [Buffer.from([10, 0, 0, 0, 255, 0, 0, 0]), v6] }))],
    ["a name excluded beside the addresses", certificate(limits({ excluded: [v4, v6, Buffer.from("x")] }))],
    ["limits twice", certificate(limits(), limits({ permitted: ["bank.example"] }))],
    ["empty certificate", seq().toString("base64url")],
    ["empty extension", certificate(seq())],
    ["empty extension beside limits", certificate(seq(), limits())],
    ["duplicate limits", certificate(limits(), limits())],
    ["cut short", real.subarray(0, real.length - 9).toString("base64url")],
    ["something after it", Buffer.concat([real, Buffer.from([0x30, 0])]).toString("base64url")],
  ]) {
    const p = await page(next, { root });
    assert.equal(p.bad, "1", why);
    assert.equal(p.fp.textContent, "Incomplete.", why);
    assert.equal(p.ios.href, undefined, why);
    assert.equal(p.crt.href, undefined, why);
    assert.equal(p.next.href, undefined, why);
  }
});

test("malformed or foreign targets offer no navigation or certificate", async () => {
  for (const n of [
    "bad URL", target.replace("https:", "http:"), target.replace(host, "trust.test"),
    target.replace(host, "user:pass@" + host), target.replace(host, "@" + host),
    target.replace(host, host + "@elsewhere.example"), target.replace(host, host + ".elsewhere"),
    target.replace(host, "short.host1234." + zone), target.replace(host, host + ":0"),
    target.replace(host, host + ":99999"), target.replace(host, "127.0.0.1"),
    target.replace(host, host + "/wrong/.."), target + "#fragment",
    target.replace("/.webapps/pair", "/elsewhere"),
    target + "&code=ZZZZ2222", target.replace(path, "/.webapps/pair"), target.replace("ABCD2345", ""),
  ]) {
    const p = await page(n);
    assert.equal(p.bad, "1", n);
    assert.equal(p.next.href, undefined);
    assert.equal(p.ios.href, undefined);
    assert.equal(p.crt.href, undefined);
  }
  for (const options of [{ root: "!" }, { root: "" }, { extra: "&n=other" }, { extra: "&r=AAAA" }]) {
    assert.equal((await page(target, options)).bad, "1");
  }
});
