// What a person gives to add as an app: a file picked or dropped, several, or a folder. A package goes to the shell as it
// is. Anything else is put in a ZIP as it is, and the shell finds its page and makes it an app (plain.go).

import { w } from "./words.js";

/** A file, and its path in what was given. */
export interface Part {
  path: string;
  file: File;
}

/** What was given: its name, and its files, read when it is taken. */
export interface Given {
  name: string;
  parts: () => Promise<Part[]>;
}

/** As the shell has them (catalogue.go): a package's size, and its files. */
const MOST_BYTES = 128 * 2 ** 20, MOST_FILES = 10000;

/** Left behind: names that begin with a dot, and what a build brings along. */
const skipped = (path: string): boolean => path.split("/").some((part) => part.startsWith(".") || part === "node_modules" || part === "__MACOSX");
const bare = (name: string): string => name.replace(/\.(webapp|zip|html?)$/i, "");

/** Files picked, or a folder's (webkitdirectory), whose files have their paths in it. */
export function picked(files: FileList | null): Given | null {
  const parts = Array.from(files ?? []).map((file) => ({ path: file.webkitRelativePath || file.name, file }));
  const first = parts[0];
  return first ? { name: bare(first.path.split("/")[0] ?? ""), parts: () => Promise.resolve(parts) } : null;
}

/** What was dropped. The browser tells which are folders only during the drop, so call it there. */
export function dropped(data: DataTransfer | null): Given | null {
  const entries = Array.from(data?.items ?? []).map((item) => item.kind === "file" ? item.webkitGetAsEntry() : null).filter((e) => e !== null);
  const first = entries[0];
  if (!first) return picked(data?.files ?? null);
  return {
    name: bare(first.name),
    parts: async () => {
      const out: Part[] = [];
      for (const entry of entries) await walk(entry, entry.name, out);
      return out;
    },
  };
}

async function walk(entry: FileSystemEntry, path: string, out: Part[]): Promise<void> {
  if (skipped(path)) return;
  if (out.length > MOST_FILES) throw new Error(w("addTooLarge"));
  if (entry.isFile) {
    out.push({ path, file: await new Promise<File>((ok, no) => { (entry as FileSystemFileEntry).file(ok, no); }) });
    return;
  }
  const reader = (entry as FileSystemDirectoryEntry).createReader();
  for (;;) { // a browser gives them some at a time
    const some = await new Promise<FileSystemEntry[]>((ok, no) => { reader.readEntries(ok, no); });
    if (!some.length) return;
    for (const inner of some) await walk(inner, path + "/" + inner.name, out);
  }
}

/** What to send the shell: a package as it is, or a ZIP of the files. */
export async function packageOf(given: Given): Promise<Blob> {
  const parts = (await given.parts()).filter((p) => !skipped(p.path));
  const only = parts.length === 1 ? parts[0] : undefined;
  if (only && (await only.file.slice(0, 4).text()) === "PK\x03\x04") return only.file;
  if (!parts.some((p) => /\.html?$/i.test(p.path))) throw new Error(w("addNotApp"));
  if (parts.length > MOST_FILES || parts.reduce((sum, p) => sum + p.file.size, 0) > MOST_BYTES) throw new Error(w("addTooLarge"));
  return zip(parts);
}

let table: Uint32Array | undefined;

function crc32(bytes: Uint8Array): number {
  table ??= Uint32Array.from({ length: 256 }, (_, n) => {
    for (let k = 0; k < 8; k++) n = n & 1 ? (n >>> 1) ^ 0xedb88320 : n >>> 1;
    return n;
  });
  let crc = -1;
  for (const b of bytes) crc = (crc >>> 8) ^ (table[(crc ^ b) & 255] ?? 0);
  return ~crc >>> 0;
}

/** A ZIP that holds the files as they are, not compressed. */
async function zip(parts: readonly Part[]): Promise<Blob> {
  const body: BlobPart[] = [], directory: BlobPart[] = [];
  let at = 0, listed = 0;
  for (const { path, file } of parts) {
    const name = new TextEncoder().encode(path);
    const crc = crc32(new Uint8Array(await file.arrayBuffer()));
    // The fields a file's header and its entry in the directory share: version 2.0, UTF-8 names, stored, 1 January 2000.
    const shared = [[20, 2], [0x800, 2], [0, 2], [0, 2], [0x2821, 2], [crc, 4], [file.size, 4], [file.size, 4], [name.length, 2], [0, 2]] as const;
    const head = fields([0x04034b50, 4], ...shared);
    const entry = fields([0x02014b50, 4], [20, 2], ...shared, [0, 2], [0, 2], [0, 2], [0, 4], [at, 4]);
    body.push(head, name, file);
    directory.push(entry, name);
    at += head.length + name.length + file.size;
    listed += entry.length + name.length;
  }
  return new Blob([...body, ...directory,
    fields([0x06054b50, 4], [0, 2], [0, 2], [parts.length, 2], [parts.length, 2], [listed, 4], [at, 4], [0, 2])], { type: "application/zip" });
}

/** Numbers after each other, each in so many bytes, the smallest first. */
function fields(...values: readonly (readonly [number, 2 | 4])[]): Uint8Array<ArrayBuffer> {
  const out = new Uint8Array(values.reduce((sum, [, size]) => sum + size, 0));
  const view = new DataView(out.buffer);
  let at = 0;
  for (const [value, size] of values) {
    if (size === 2) view.setUint16(at, value, true);
    else view.setUint32(at, value, true);
    at += size;
  }
  return out;
}
