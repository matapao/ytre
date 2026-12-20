// Replace tsc's bare npm imports with self-contained browser modules.
import { readFileSync } from "node:fs";
import { build } from "esbuild";

const license = (file, name) => readFileSync(new URL(file, import.meta.resolve(name)), "utf8").trimEnd();
const uqr = license("../LICENSE", "uqr");
const noble = [...new Set(["ciphers/aes.js", "curves/ed25519.js", "hashes/sha2.js"].map(f => license("./LICENSE", "@noble/" + f)))].join("\n\n");
for (const [name, what, notice] of [["qr", "uqr", uqr], ["seal", "@noble/ciphers, @noble/curves and @noble/hashes", noble]]) {
  await build({
    absWorkingDir: import.meta.dirname,
    entryPoints: [name + ".ts"],
    outfile: `../internal/shell/page/js/${name}.js`,
    bundle: true,
    format: "esm",
    target: "es2023",
    minify: true,
    banner: { js: `/* Built by ui/build-bundled.mjs. Includes ${what}.\n\n${notice}\n*/` },
  });
}
