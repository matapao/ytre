// Where a request's text is cut to show, by its number, a character that shows nothing by itself. No browser or server.
import assert from "node:assert/strict";
import test from "node:test";
import { unseen } from "../../internal/shell/page/js/dom.js";

/** The text as the person reads it. */
const read = (text) => unseen(text).map((part, i) => i % 2 ? `<${part.codePointAt(0).toString(16)}>` : part).join("");

test("Unseen: what letters and emoji are written with is left as it is", () => {
  for (const text of [
    "", "one\r\n\ttwo", "\u2764\ufe0f", "\u260e\ufe0e", "1\ufe0f\u20e3 #\ufe0f\u20e3",
    "\u{1f469}\u200d\u{1f469}\u200d\u{1f467}", "\u2764\ufe0f\u200d\u{1f525}", "\u{1f3f3}\ufe0f\u200d\u{1f308}", "\u{1f575}\u{1f3fd}\u200d\u2642\ufe0f",
    "\u0645\u06cc\u200c\u062e\u0648\u0627\u0647\u0645", "PDF\u200c\u0647\u0627", "\u06f5\u200c\u0627\u0645", "\u0647\u200d", // Persian, Arabic
    "\u0915\u094d\u200d\u0937", "\u09b0\u200d\u09cd\u09af", "\u0dc1\u0dca\u200d\u0dbb\u0dd3", // Hindi, Bengali, Sinhala
  ]) assert.equal(read(text), text);
});

test("Unseen: anything else is shown", () => {
  for (const [text, want] of [
    ["invoice\u202egpj.exe", "invoice<202e>gpj.exe"], ["a\u200bb\u00adc\u034fd", "a<200b>b<ad>c<34f>d"], ["\u{1f3f4}\u{e0067}", "\u{1f3f4}<e0067>"],
    ["ok\ufe0f", "ok<fe0f>"], ["1\ufe0f", "1<fe0f>"], ["\u{1f600}\ufe0f\ufe0f", "\u{1f600}\ufe0f<fe0f>"], ["\u{1f600}\ufe00", "\u{1f600}<fe00>"],
    ["\u{1f600}\u{e0100}", "\u{1f600}<e0100>"], ["\u845b\u{e0100}\u57ce\u{e01ef}", "\u845b<e0100>\u57ce<e01ef>"], ["a\u{e0100}\u{e01ef}", "a<e0100><e01ef>"],
    ["pay\u200dpal", "pay<200d>pal"], ["\u200dpal", "<200d>pal"], ["\u06cc\u200c\u200c\u062e", "\u06cc\u200c<200c>\u062e"], ["a\ufe0f\u200db", "a<fe0f><200d>b"],
    ["\u3042\u200d\u30a4\u200c\u845b\u200d\u57ce", "\u3042<200d>\u30a4<200c>\u845b<200d>\u57ce"], ["\u05d0\u200d\u05d1", "\u05d0<200d>\u05d1"], // scripts with no use for them
    ["\u{1f600}\u200d\u{1f600}\u200c\u{1f600}\u200dok", "\u{1f600}\u200d\u{1f600}<200c>\u{1f600}<200d>ok"], ["\u{1f600}\u200d", "\u{1f600}<200d>"],
  ]) assert.equal(read(text), want);
});
