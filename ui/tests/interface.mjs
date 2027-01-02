// The real page, a fresh browser profile and a synthetic API. Only the fixture
// server is reachable. No installed shell, model, catalogue or device is used.
import assert from "node:assert/strict";
import { execFile } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdtemp, readFile, readdir, rm } from "node:fs/promises";
import { createServer } from "node:http";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { promisify } from "node:util";

const browser = [process.env.CHROME_BIN, "/usr/bin/google-chrome", "/usr/bin/chromium",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"].find((path) => path && existsSync(path));

const page = new URL("../../internal/shell/page/", import.meta.url);
const identity = JSON.parse(await readFile(new URL("../../internal/identity/ytre.json", import.meta.url), "utf8"));
/** A file of the page as the shell serves it, with the names of the build filled in (internal/shell/page.go). */
const served = async (file) => (await readFile(new URL(file, page), "utf8"))
  .replaceAll("@NAME@", identity.name).replaceAll("@PROGRAM@", identity.program).replaceAll("@SITE@", "example.com").replaceAll("@PRIVACY@", "example.com/privacy");
const html = await served("index.html");
const setup = (await served("setup.html")).replace("/shell/js/setup-page.js", "/setup-fixture.js");
const kept = (await served("kept.html")).replace("/shell/js/kept.js", "/kept-fixture.js");

test("the installed shell can draw behind the status bar", async () => {
  const manifest = JSON.parse(await readFile(new URL("manifest.json", page), "utf8"));
  assert.equal(manifest.display, "standalone");
  assert.match(html, /name="viewport" content="[^"]*viewport-fit=cover/);
  assert.match(html, /name="apple-mobile-web-app-capable" content="yes"/);
  assert.match(html, /name="apple-mobile-web-app-status-bar-style" content="black-translucent"/);
});

test("the page speaks the language chosen in its tab, or the browser's first one it has words for, and writes dates as that one", async () => {
  const own = ["navigator", "document", "sessionStorage", "location"].map((name) => [name, Object.getOwnPropertyDescriptor(globalThis, name)]);
  const give = (name, value) => Object.defineProperty(globalThis, name, { configurable: true, value });
  const read = (languages) => {
    give("navigator", { languages: languages.split(",") });
    return import("../../internal/shell/page/js/words.js?" + languages + kept.size);
  };
  const kept = new Map();
  try {
    for (const [languages, lang, locale] of [["de-DE,en-GB,nb", "en", "en-GB"], ["nn-NO,en", "nb", "nb"], ["en-US@posix", "en", "en-US"], ["de-DE", "en", "en-GB"]]) {
      const words = await read(languages);
      assert.deepEqual([words.lang, words.locale], [lang, locale]);
    }
    let loaded = 0;
    give("document", { querySelector: () => null });
    give("sessionStorage", { getItem: (key) => kept.get(key) ?? null, setItem: (key, value) => kept.set(key, value) });
    give("location", { reload: () => { loaded++; } });
    for (const [languages, lang, locale] of [["en-US", "nb", "nb"], ["nb-NO", "en", "en-GB"], ["nn-NO,en-US", "en", "en-US"]]) {
      kept.clear();
      (await read(languages)).speak(lang);
      const words = await read(languages);
      assert.deepEqual([words.lang, words.locale, loaded--], [lang, locale, 1]);
    }
  } finally {
    for (const [name, was] of own) was ? Object.defineProperty(globalThis, name, was) : delete globalThis[name];
  }
});

test("device access, approvals, connectors, offers and installation changes in the browser",
    { skip: !browser && !process.env.CI ? "Set CHROME_BIN to run the browser fixtures" : false }, async (t) => {
  assert.ok(browser, "A Chrome or Chromium executable is required for the page checks");
  const css = await readFile(new URL("shell.css", page), "utf8");
  const files = new Map([
    ["/guest-view.js", ["text/javascript", await readFile(new URL("guest-view.js", import.meta.url))]],
    ["/fixture.js", ["text/javascript", await readFile(new URL("fixture.js", import.meta.url))]],
    ["/steer-fixture.js", ["text/javascript", await readFile(new URL("steer-fixture.js", import.meta.url))]],
    ["/names-fixture.js", ["text/javascript", await readFile(new URL("names-fixture.js", import.meta.url))]],
    ["/setup-fixture.js", ["text/javascript", await readFile(new URL("setup-fixture.js", import.meta.url))]],
    ["/kept-fixture.js", ["text/javascript", await readFile(new URL("kept-fixture.js", import.meta.url))]],
    ["/frames.js", ["text/javascript", await readFile(new URL("frames.js", import.meta.url))]],
    ["/computer.js", ["text/javascript", await readFile(new URL("computer.js", import.meta.url))]],
    ["/shell/icon.svg", ["image/svg+xml", await readFile(new URL("icon.svg", page))]],
    ["/frame", ["text/html", "<!doctype html><title>fixture</title>"]],
    ["/work-app", ["text/html", '<button>App</button><script type="module" src="/work-app.js"></script>']],
    ["/work-app.js", ["text/javascript", `
      import { registerActions } from "/shell/js/actions.js";
      const retire = registerActions([{ name: "identify", fields: [], description: "Return this app's name.",
        run: async () => location.hostname }]);
      addEventListener("message", ({ source, data }) => {
        if (source !== parent) return;
        if (data === "retire") retire();
        if (data === "join" || data === "join again") parent.postMessage({ type: "webapps.joining", again: data === "join again" }, "*");
        if (data.type === "webapps.joining") parent.postMessage("joined", "*");
      });
    `]],
  ]);
  for (const file of await readdir(new URL("js/", page))) {
    files.set("/shell/js/" + file, ["text/javascript", await readFile(new URL("js/" + file, page))]);
  }
  const server = createServer((req, res) => {
    // The fixture cancels this image after writing the result for --dump-dom.
    if (req.url === "/work-pending") return;
    // A paired phone's first launch leaves the frame blank. Retry asks its home again.
    if (req.url === "/.webapps/open/b") return res.writeHead(204).end();
    if (req.url.startsWith("/.webapps/open/b?")) return res.writeHead(303, { Location: "/frame?second" }).end();
    const [type, body] = files.get(req.url.split("?")[0]) ?? [];
    if (!type) return res.writeHead(404).end();
    // The controller URL belongs to another origin. Check the requested frame without loading it.
    const steering = ["/?en&display", "/?en&steer", "/?nb&mobile", "/?en&store", "/?en&installed"].includes(req.url);
    const work = req.url === "/?en&work";
    res.writeHead(200, {
      "Content-Type": type + ";charset=utf-8",
      "Content-Security-Policy": "default-src 'self'; connect-src 'none'; img-src 'self' data:; style-src 'self' 'unsafe-inline'" +
        (steering ? "; frame-src 'none'" : work ? `; frame-src http://a.localhost:${server.address().port} http://b.localhost:${server.address().port}` : ""),
    });
    res.end(body);
  });
  await new Promise((resolve) => server.listen(0, "127.0.0.1", resolve));
  t.after(() => server.close());
  const cases = ["en", "nb", "nn", "en&seat", "en&legacy", "en&offline", "en&pwa", "en&seat-pwa", "en&invited", "en&invited-pwa", "en&desktop", "en&work", "en&pair", "en&guest", "en&fresh", "nb&fresh",
    "en&setup", "nb&setup", "en&host", "en&manage", "en&site", "en&kept"];
  if (process.env.CI) cases.push("en&display", "en&steer", "nb&mobile", "en&store", "en&installed");
  // On a machine that never ran it, reading the browser from the disk can take most of a minute. No case is timed on that.
  await t.test("the browser starts", async () => {
    const profile = await mkdtemp(join(tmpdir(), "ytre-page-"));
    try {
      await promisify(execFile)(browser, ["--headless", "--use-mock-keychain", "--no-first-run", "--user-data-dir=" + profile, "--dump-dom", "about:blank"], { timeout: 120000 });
    } finally {
      await rm(profile, { recursive: true, force: true, maxRetries: 3 });
    }
  });
  for (const lang of cases) {
    await t.test(lang, async () => {
      const script = lang === "en&guest" ? "guest-view.js" : /&(host|manage|site)$/.test(lang) ? "setup-fixture.js" : "fixture.js";
      files.set("/", ["text/html", lang.endsWith("&setup") ? setup : lang.endsWith("&kept") ? kept : html.replace("/shell/js/shell.js", "/" + script)]);
      // Headless Chrome has no cutout. Give the installed phone profile a 48px status area.
      const pwa = lang === "en&pwa" || lang === "en&seat-pwa";
      files.set("/shell/shell.css", ["text/css", pwa ? css.replaceAll("env(safe-area-inset-top)", "48px") : css]);
      const profile = await mkdtemp(join(tmpdir(), "ytre-page-"));
      try {
        const { stdout } = await promisify(execFile)(browser, [
          "--headless", "--use-mock-keychain", "--disable-background-networking", "--disable-extensions", "--disable-component-update",
          "--no-first-run", "--no-default-browser-check", "--disable-sync", "--disable-default-apps", "--no-proxy-server",
          "--host-resolver-rules=MAP a.localhost 127.0.0.1,MAP b.localhost 127.0.0.1,MAP * ~NOTFOUND,EXCLUDE 127.0.0.1", "--user-data-dir=" + profile,
          ...(lang === "nb&mobile" ? ["--window-size=852,393"] : []),
          ...(["en&desktop", "en&display", "en&store", "en&installed"].includes(lang) ? ["--window-size=1280,900"] : []),
          ...(pwa || lang === "en&steer" ? ["--window-size=393,852"] : []),
          "--dump-dom", ...(lang === "en&work" ? [] : ["--virtual-time-budget=3000"]),
          "http://127.0.0.1:" + server.address().port + "/?" + lang,
        ], { timeout: 60000 });
        assert.ok(stdout, "the browser was stopped after a minute with nothing printed");
        assert.equal(stdout.match(/<pre id="result">([\s\S]*?)<\/pre>/)?.[1], "passed");
      } finally {
        await rm(profile, { recursive: true, force: true, maxRetries: 3 });
      }
    });
  }
});
