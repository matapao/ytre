// The person's sources (sources.go): open web addresses Assistant and Creator read without asking, kept with a name.
// New lists them to pick from and adds one by hand. Settings has them under Connectors (connectors.ts).

import { api, errorMessage, errorStatus, isRecord, listIn, text } from "./api.js";
import { h } from "./dom.js";
import { w } from "./words.js";

export interface Source {
  title: string;
  source: string;
}

/** Keeps an address under a name, or under its host's. One that is there already is the one returned. */
export async function addSource(title: string, source: string): Promise<Source> {
  try {
    const got = await api("/shell/connectors", { method: "POST", body: { title, source } });
    return { title: isRecord(got) ? text(got.title) : title, source: isRecord(got) ? text(got.source) : source };
  } catch (err) {
    throw new Error(errorStatus(err) === 400 ? w("sourceBad") : w("sourceFailed") + errorMessage(err));
  }
}

/** The fields for a new source, named by what they are for. */
export function sourceFields(id: string): { address: HTMLInputElement; name: HTMLInputElement } {
  return {
    address: h("input", { type: "text", id: id + "-address", maxlength: 2000, inputmode: "url", autocomplete: "off", autocapitalize: "off",
      spellcheck: "false", placeholder: "https://" }),
    name: h("input", { type: "text", id: id + "-name", maxlength: 60, autocomplete: "off" }),
  };
}

/** How a request names the sources picked for it. */
export const sourceLines = (picked: Source[]): string =>
  picked.length ? [w("sourceUse"), ...picked.map((s) => "- " + s.title + ": " + s.source)].join("\n") : "";

export interface SourcePicker {
  el: HTMLElement;
  /** Those ticked, with an address that was typed and not added yet. It says what is wrong with one, and returns none. */
  picked: () => Promise<Source[] | undefined>;
}

/** The sources that are on, each to tick, and one to add. id tells one form's fields from another's. */
export function sourcePicker(id: string): SourcePicker {
  const list = h("ul", { class: "source-list", hidden: true });
  const error = h("p", { class: "error-line", role: "alert", hidden: true });
  const { address, name } = sourceFields(id);
  const named = h("label", { hidden: true }, w("sourceName"), name);
  const add = h("button", { type: "button", class: "button", text: w("sourceAdd"), disabled: true });
  const say = (message = ""): void => {
    error.textContent = message;
    error.hidden = !message;
  };

  const show = (s: Source, ticked: boolean): void => {
    const there = [...list.querySelectorAll("input")].find((box) => box.value === s.source);
    if (there) {
      there.checked ||= ticked;
      return;
    }
    list.append(h("li", {}, h("label", {}, h("input", { type: "checkbox", value: s.source, checked: ticked, dataset: { title: s.title } }),
      h("span", {}, h("strong", { text: s.title }), h("span", { class: "muted small", dir: "ltr", text: s.source })))));
    list.hidden = false;
  };

  const typed = (): void => {
    add.disabled = !address.value.trim();
    named.hidden = add.disabled && !name.value;
  };
  let adding: Promise<boolean> | undefined;
  const addIt = async (): Promise<boolean> => {
    say();
    add.disabled = true;
    try {
      show(await addSource(name.value, address.value), true);
      address.value = name.value = "";
      return true;
    } catch (err) {
      say(errorMessage(err));
      return false;
    } finally {
      adding = undefined;
      typed();
    }
  };
  /** Whether what was typed is a source now. Nothing typed is. */
  const keep = async (): Promise<boolean> => adding ? adding : !address.value.trim() || (adding = addIt());
  const addTyped = (): void => void keep().then(() => address.focus());
  add.onclick = addTyped;
  for (const input of [address, name]) {
    input.addEventListener("input", () => { say(); typed(); });
    input.addEventListener("keydown", (e) => {
      // Enter adds what is typed here. With nothing typed it sends the form, as in any field.
      if (e.key !== "Enter" || e.isComposing || !address.value.trim()) return;
      e.preventDefault();
      addTyped();
    });
  }

  // One turned off in Settings isn't offered. Without the list, one can still be added.
  void api("/shell/connectors").then((got) => {
    for (const c of listIn<{ title?: string; source?: string; enabled: boolean }>(got, "connectors")) {
      if (c.source && c.enabled) show({ title: c.title || c.source, source: c.source }, false);
    }
  }, () => undefined);

  return {
    el: h("fieldset", { class: "source-picker" }, h("legend", { text: w("sourcesPick") }), list,
      h("div", { class: "source-add" }, h("label", { class: "visually-hidden", for: address.id, text: w("sourceAddress") }), address, add),
      named, error, h("p", { class: "muted small", text: w("sourceHelp") })),
    picked: async () => await keep()
      ? [...list.querySelectorAll("input")].filter((box) => box.checked).map((box) => ({ title: box.dataset.title ?? "", source: box.value }))
      : undefined,
  };
}
