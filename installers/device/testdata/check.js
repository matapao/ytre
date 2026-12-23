// The runtime check's page (runtime_test.go): what a runtime for app code must do, tried in the browser, and
// reported to the test's own server. Run 1 makes the device key; run 2, after a restart, signs with it again.
"use strict";

const params = new URLSearchParams(location.search);
const run = params.get("run"), role = params.get("role"), worker = params.get("worker");
const results = {};
let violations = 0;
document.addEventListener("securitypolicyviolation", () => violations++);

const b64 = (buf) => btoa(String.fromCharCode(...new Uint8Array(buf)));
const bytes = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
const note = (name, ok, detail = "") => { results[name] = { ok: !!ok, detail: String(detail) }; };
const attempt = async (name, f) => {
  try { await f(); } catch (e) { note(name, false, e && e.name + ": " + e.message); }
};

/** The device's key store: one object store, one key pair. */
function keys() {
  return new Promise((resolve, reject) => {
    const open = indexedDB.open("device", 1);
    open.onupgradeneeded = () => open.result.createObjectStore("keys");
    open.onsuccess = () => resolve(open.result);
    open.onerror = () => reject(open.error);
  });
}

function stored(db, mode, f) {
  return new Promise((resolve, reject) => {
    const tx = db.transaction("keys", mode, { durability: "strict" });
    const req = f(tx.objectStore("keys"));
    tx.oncomplete = () => resolve(req.result);
    tx.onerror = () => reject(tx.error);
  });
}

async function sign(privateKey, text) {
  const sig = await crypto.subtle.sign({ name: "ECDSA", hash: "SHA-256" }, privateKey, new TextEncoder().encode(text));
  return b64(sig);
}

async function first() {
  // Only the page's own files run: the inline script after this one never does.
  note("csp", window.inlineRan !== true && violations > 0, "inline ran: " + (window.inlineRan === true) + ", violations: " + violations);

  await attempt("worker", async () => {
    // The worker named by its digest answers fetches. The server answers "server" itself.
    await navigator.serviceWorker.register(worker, { scope: "/" });
    await navigator.serviceWorker.ready;
    if (!navigator.serviceWorker.controller) {
      await new Promise((resolve) => navigator.serviceWorker.addEventListener("controllerchange", resolve, { once: true }));
    }
    const answer = await (await fetch("/answer", { cache: "no-store" })).text();
    note("worker", answer === "worker " + worker, answer);
  });

  await attempt("key", async () => {
    const pair = await crypto.subtle.generateKey({ name: "ECDSA", namedCurve: "P-256" }, false, ["sign", "verify"]);
    const db = await keys();
    await stored(db, "readwrite", (store) => store.put(pair, "device"));
    db.close();
    let exported = true;
    try { await crypto.subtle.exportKey("pkcs8", pair.privateKey); } catch { exported = false; }
    results.pub = b64(await crypto.subtle.exportKey("spki", pair.publicKey));
    results.sig = await sign(pair.privateKey, "run 1");
    note("key", !exported && pair.privateKey.extractable === false, "exported: " + exported);
  });

  await attempt("socket", async () => {
    const sent = new Uint8Array(512);
    for (let i = 0; i < sent.length; i++) sent[i] = i % 256;
    // The test page of a server on 127.0.0.1, without TLS.
    // nosemgrep: javascript.lang.security.detect-insecure-websocket.detect-insecure-websocket
    const ws = new WebSocket("ws://" + location.host + "/socket");
    ws.binaryType = "arraybuffer";
    const got = await new Promise((resolve, reject) => {
      ws.onopen = () => ws.send(sent);
      ws.onmessage = (e) => resolve(e.data);
      ws.onerror = () => reject(new Error("the socket failed"));
    });
    ws.close();
    const echo = new Uint8Array(got);
    note("socket", got instanceof ArrayBuffer && echo.length === sent.length && echo.every((v, i) => v === sent[i]), echo.length);
  });

  await attempt("cipher", async () => {
    // Known input, so the test computes the same with Go's standard library.
    const ikm = await crypto.subtle.importKey("raw", bytes(params.get("ikm")), "HKDF", false, ["deriveKey"]);
    const key = await crypto.subtle.deriveKey(
      { name: "HKDF", hash: "SHA-256", salt: bytes(params.get("salt")), info: new TextEncoder().encode("ytre runtime check") },
      ikm, { name: "AES-GCM", length: 256 }, false, ["encrypt", "decrypt"]);
    const iv = bytes(params.get("iv"));
    const plain = new TextEncoder().encode("the same on every runtime");
    const sealed = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, key, plain);
    const opened = new Uint8Array(await crypto.subtle.decrypt({ name: "AES-GCM", iv }, key, sealed));
    results.sealed = b64(sealed);
    note("cipher", new TextDecoder().decode(opened) === "the same on every runtime");
  });

  await attempt("apart", async () => {
    // Another origin's page, in a frame: neither reaches the other's document or storage.
    localStorage.setItem("secret", "a");
    const frame = document.createElement("iframe"), there = new URL("/check.html?run=1&role=other", location.href);
    there.hostname = "b.localhost";
    frame.src = there.href;
    await new Promise((resolve) => { frame.onload = resolve; document.body.append(frame); });
    let reached = true;
    try { void frame.contentWindow.document.body; } catch { reached = false; }
    note("apart", frame.contentDocument === null && !reached, "reached: " + reached);
  });
}

async function other() {
  let reached = true;
  try { void parent.document.body; } catch { reached = false; }
  const names = (await indexedDB.databases()).map((d) => d.name);
  note("apart", !reached && !names.includes("device") && localStorage.getItem("secret") === null,
    "reached: " + reached + ", databases: " + names.join(",") + ", storage: " + localStorage.getItem("secret"));
}

async function again() {
  await attempt("key", async () => {
    const db = await keys();
    const pair = await stored(db, "readonly", (store) => store.get("device"));
    db.close();
    results.sig = await sign(pair.privateKey, "run 2");
    note("key", pair.privateKey.extractable === false);
  });
}

addEventListener("load", async () => {
  await attempt("page", role === "other" ? other : run === "1" ? first : again);
  await fetch("/report?run=" + run + "&role=" + role, { method: "POST", body: JSON.stringify(results) });
});
