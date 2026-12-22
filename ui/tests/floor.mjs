// What a browser is served works in Safari 15.5, Chrome 105, Firefox 121 and Samsung Internet 20 (ui/README.md): none of
// it uses a name that came later, but for what menu.ts stands in for.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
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
  "a time limit without ?.": /AbortSignal\.(timeout|any)\(/,
};
const STYLE = {
  "color-mix()": /color-mix\(/,
  "light-dark()": /light-dark\(/,
  "a container query": /@container|container(-type)?:|\d(cqw|cqh|cqi|cqb)\b/,
  "@scope": /@scope\b/,
  "a media query with < or >": /@media[^{;]*[<>]=?\s*[\d.]/,
  "nesting": /\{[^{}]*;\s*&|\{\s*&/,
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

test("a style has what the older browsers call it, beside the newer name", () => {
  const css = source("internal/shell/page/shell.css");
  for (const rule of css.match(/[^{}]*\{[^{}]*\}/g)) {
    for (const name of ["user-select", "backdrop-filter"]) {
      if (new RegExp(`(^|[\\s;{])${name}:`).test(rule)) assert.ok(rule.includes(`-webkit-${name}:`), rule);
    }
    if (/\ddvh/.test(rule)) assert.match(css.slice(0, css.indexOf(rule) + rule.length), /@supports \(height: 100dvh\) \{\s*:root \{[^}]*\}$/);
  }
});
