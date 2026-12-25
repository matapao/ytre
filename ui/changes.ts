// What a version did to a web app's files, or an AI chat's change would do to them, as Creator and a request show it
// (editor.ts, cards.ts): each file with its lines, and in the page's words what a version was saved as and what a chat
// asks for.

import { diff, type Diff } from "./diff.js";
import { fullTime, h } from "./dom.js";
import { w } from "./words.js";

/** A file that changed, with its text before and after, which the page compares (diff.ts). */
export interface FileChange {
  path: string;
  /** Moved from, the same file. */
  from?: string;
  status: "added" | "removed" | "changed";
  size: number;
  binary?: boolean;
  /** Too large to show. */
  large?: boolean;
  before?: string;
  after?: string;
}

/** A version's line as the person reads it: the shell's own (revisions.go, assistants.go) in the page's words, theirs as written. */
export function said(message: string): string {
  const m = /^(Made|Installed|A copy of|Back to:|From the folder:|Assistant:|Creator:) (.+)$/s.exec(message);
  if (message === "As it was" || message === "Before deployment") return w("vAsWas");
  if (message === "Before going back") return w("vBeforeBack");
  if (message === "Creator") return w("creator");
  if (!m) return message;
  const rest = m[2] ?? "";
  if (m[1] === "Assistant:") return w("chat") + ": " + rest;
  if (m[1] === "Creator:") return w("creator") + ": " + rest;
  if (m[1] === "Made") return w("vMade", rest);
  if (m[1] === "Installed") return w("vInstalled", rest);
  if (m[1] === "A copy of") return w("aCopy", rest);
  if (m[1] === "From the folder:") return w("vFromFolder", fullTime(rest));
  return w("vBack", said(rest));
}

/** What an AI chat asks for (chatchanges.go): itself, and all that is allowed when each such one is. An app's name is the
 *  one the chat gives it where it makes one, which the shell then is the owner of. */
export function asked(node: string, owner: string, name: string, chat: string): { this: string; each: string } {
  const [one, each] = owner === "shell" ? ["cardNewApp", "cardNewApps"] as const
    : node === "restore_version" ? ["cardOldVersion", "cardOldVersions"] as const : ["cardNewVersion", "cardNewVersions"] as const;
  return { this: w(one, name), each: w(each, name, chat) };
}

function counts(added: number, removed: number): HTMLElement {
  const label = w("linesAddedRemoved").replace("{added}", String(added)).replace("{removed}", String(removed));
  return h("span", { class: "counts", title: label }, h("span", { class: "visually-hidden", text: label }), h("span", { class: "plus", "aria-hidden": "true", text: "+" + added }), h("span", { class: "minus", "aria-hidden": "true", text: "−" + removed }));
}

const STATUS_WORD = { added: "fileAdded", removed: "fileRemoved", changed: "fileChanged" } as const;

/** What changed in a file's text, compared here; none for a file that isn't text, is too large or only moved. */
function compared(f: FileChange): Diff | undefined {
  return f.binary || f.large ? undefined : diff(f.before ?? "", f.after ?? "");
}

function fileEl(f: FileChange, d: Diff | undefined): HTMLElement {
  const summary = h(
    "summary",
    { class: "file-sum" },
    h("span", { class: "file-status status-" + f.status, text: w(STATUS_WORD[f.status]) }),
    h("span", { class: "file-path", text: f.path }),
    f.from ? h("span", { class: "muted small", text: w("fileFrom", f.from) }) : null,
    d ? counts(d.added, d.removed) : null,
  );
  const note = f.binary ? "fileBinary" : f.large ? "fileLarge" : "";
  const body = note ? h("p", { class: "muted small file-note", text: w(note) }) : d?.hunks.length ? diffEl(d) : null;
  return h("details", { class: "file", open: !d || d.added + d.removed <= 400 }, summary, body);
}

/** A file's changes, its lines marked as added, removed or kept; each keeps its + or − too. */
function diffEl(d: Diff): HTMLElement {
  const pre = h("pre", { class: "diff" });
  for (const hunk of d.hunks) {
    pre.append(h("span", { class: "diff-line hunk", text: `@@ -${hunk.from},${hunk.fromCount} +${hunk.to},${hunk.toCount} @@\n` }));
    for (const line of hunk.lines) {
      const cls = line.op === "+" ? "add" : line.op === "-" ? "del" : "ctx";
      pre.append(h("span", { class: "diff-line " + cls }, line.op + line.text,
        line.noEnd ? h("span", { class: "muted", text: " " + w("noLineEnd") }) : null, "\n"));
    }
  }
  return pre;
}

/** How many lines files gained and lost in all, and each file with its own. */
export function comparison(files: readonly FileChange[]): [lines: HTMLElement, files: HTMLElement] {
  const diffs = files.map(compared);
  const all = (of: "added" | "removed"): number => diffs.reduce((n, d) => n + (d?.[of] ?? 0), 0);
  return [counts(all("added"), all("removed")), h("div", { class: "files" }, files.map((f, i) => fileEl(f, diffs[i])))];
}
