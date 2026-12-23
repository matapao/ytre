// What a browser is served works in Safari 15.5, Chrome 105, Firefox 121 and Samsung Internet 20 (ui/README.md): it uses
// none of the names here, which came later, but for what menu.ts stands in for.
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import test from "node:test";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../../", import.meta.url));
const files = execFileSync("git", ["ls-files", "--cached", "--others", "--exclude-standard", "internal", "distributions"], { cwd: root, encoding: "utf8" })
  .split("\n").filter(f => /\.(js|css|html|go)$/.test(f) && !/_test\.go$|\/testdata\//.test(f));

const SCRIPT = {
  "a copying array method": /\.(toSorted|toReversed|toSpliced|with)\(/,
  "a popover's method": /\b(show|hide|toggle)Popover\b/,
  "a constructed style sheet": /\b(replaceSync|adoptedStyleSheets|CSSStyleSheet)\b/,
  "a new Promise, Object or Array function": /\b(withResolvers|fromAsync|Promise\.try|(Object|Map)\.groupBy)\b/,
  "a Set method": /\.(union|intersection|difference|symmetricDifference|isSubsetOf|isSupersetOf|isDisjointFrom)\(/,
  "an iterator's helper": /(\.(values|keys|entries)\(\)|\.matchAll\([^()]*\))\.(map|filter|take|drop|flatMap|reduce|toArray|forEach|some|every|find)\(|\bIterator\.from\b/,
  "using": /^\s*(await )?using \w+ =/m,
  "a regular expression's v flag": /(?<=[=(,:[]\s*)\/(?![/*])(\\.|\[(\\.|[^\]\\\n])*\]|[^/\n\\[])+\/[dgimsuy]*v/,
  "a regular expression that looks behind": /\(\?<[=!]/,
  "a class's static block": /^\s*static \{/m,
  "Ed25519 or X25519": /\bX?(Ed)?25519\b/,
  "a time limit of the browser's own": /\bAbortSignal\.(timeout|any)\b/,
  "how many a link's values are": /\b(\w+) = new URLSearchParams\([^]*?\b\1\.size\b/,
};
const STYLE = {
  "color-mix()": /color-mix\(/,
  "light-dark()": /light-dark\(/,
  "a container query": /@container|container(-type)?:|\d(cqw|cqh|cqi|cqb)\b/,
  "@scope": /@scope\b/,
  "a media query with < or >": /@media[^{;]*[<>]=?\s*[\d.]/,
  "nesting": /\{[^{}]*;\s*&|\{\s*&/,
};

/** What came to a type after the type itself, too common a name to look for in the text. */
const MEMBERS = {
  Blob: ["bytes"], Body: ["bytes"], Headers: ["getSetCookie"], Response: ["json"], ReadableStream: ["[Symbol.asyncIterator]", "values"],
  URL: ["canParse", "parse"], URLSearchParams: ["size"],
  Clipboard: ["read", "write"], Navigator: ["permissions", "userActivation", "wakeLock"], Screen: ["orientation"], StorageManager: ["estimate"],
  Document: ["startViewTransition"], Element: ["checkVisibility", "getHTML", "setHTMLUnsafe"], PointerEvent: ["getCoalescedEvents"],
  Selection: ["direction", "getComposedRanges"], HTMLButtonElement: ["command", "commandForElement"], HTMLDetailsElement: ["name"],
  HTMLDialogElement: ["closedBy", "requestClose"], HTMLElement: ["attachInternals"], HTMLFormElement: ["requestSubmit"],
  HTMLImageElement: ["fetchPriority"], HTMLInputElement: ["showPicker"], HTMLSelectElement: ["showPicker"],
};

const source = (f) => readFileSync(root + f, "utf8");
/** A Go file's own text doesn't reach a browser, but its strings do. */
const served = (f) => f.endsWith(".go") ? (source(f).match(/`[^`]*`/g) ?? []).join("\n") : source(f);

test("no page, script or style uses what came after the oldest browser it is for", () => {
  assert.ok(files.length > 50 && files.includes("internal/shell/page/shell.css"));
  for (const f of files) {
    const text = served(f);
    for (const [what, later] of Object.entries({ ...(f.endsWith(".css") ? {} : SCRIPT), ...STYLE })) {
      if (f.endsWith("/menu.js") && what === "a popover's method") continue;
      const found = later.exec(text);
      assert.ok(!found, `${f} uses ${what}: ${text.slice(found?.index, (found?.index ?? 0) + 60).split("\n")[0]}`);
    }
  }
});

// The compiler knows each value's type. It is given the browser's library without those members.
test("no script in ui uses a member that came to its type after the oldest browser", (t) => {
  const tsc = (...args) => spawnSync(process.execPath, [root + "node_modules/typescript/bin/tsc", ...args], { cwd: root, encoding: "utf8" }).stdout;
  const library = tsc("-p", "ui", "--listFilesOnly").split(/\r?\n/).find((f) => f.endsWith("lib.dom.d.ts"));
  assert.ok(library, "the compiler named no library: run pnpm install");
  const work = mkdtempSync(join(tmpdir(), "ytre-floor-"));
  t.after(() => rmSync(work, { recursive: true, force: true }));
  const left = new Set(Object.entries(MEMBERS).flatMap(([type, names]) => names.map((name) => type + "." + name)));
  for (const kind of ["dom", "webworker"]) {
    let type = "";
    const older = readFileSync(library.replace(/dom(?=\.d\.ts$)/, kind), "utf8").split("\n").filter((line) => {
      type = /^(?:interface|declare var) (\w+)/.exec(line)?.[1] ?? type;
      const name = /^ {4}(?:readonly |get |set )?(\[?[\w.]+\]?)/.exec(line)?.[1];
      if (!MEMBERS[type]?.includes(name)) return true;
      left.delete(type + "." + name);
      return false;
    });
    const folder = join(work, "node_modules", "@typescript", "lib-" + kind);
    mkdirSync(folder, { recursive: true });
    writeFileSync(join(folder, "index.d.ts"), older.join("\n"));
  }
  assert.deepEqual([...left], [], "names the library doesn't have");
  for (const project of ["tsconfig.json", "tsconfig.rooms.json", "tsconfig.worker.json"]) {
    writeFileSync(join(work, "tsconfig.json"), JSON.stringify({ extends: root + "ui/" + project, compilerOptions: { libReplacement: true, noEmit: true } }));
    assert.equal(tsc("-p", work), "", project);
  }
});

test("a style has what the older browsers call it, beside the newer name", () => {
  const css = source("internal/shell/page/shell.css");
  for (const rule of css.match(/[^{}]*\{[^{}]*\}/g)) {
    for (const name of ["user-select", "backdrop-filter"]) {
      if (new RegExp(`(^|[\\s;{])${name}:`).test(rule)) assert.ok(rule.includes(`-webkit-${name}:`), rule);
    }
    if (/\ddvh/.test(rule)) assert.match(css.slice(0, css.indexOf(rule) + rule.length), /@supports \(height: 100dvh\) \{\s*:root \{[^}]*\}$/);
  }
});
