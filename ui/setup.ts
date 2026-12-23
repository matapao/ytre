// The network of a computer that runs ytre and nothing else (setup.go), as the person chooses it: on the setup page, on
// the computer's own screen and in the settings. It joins a Wi-Fi network, or keeps to its own hotspot.

import { h } from "./dom.js";
import { lang, product, w } from "./words.js";

interface Wifi {
  name: string;
  signal: number;
  security?: string;
}

export interface Setup {
  step: "setup" | "wifi" | "claim" | "done";
  key: string;
  near: Wifi[];
  wifi?: string;
  alone?: boolean;
  hotspot: string;
  radio: boolean;
  cable: boolean;
  chats: boolean;
  joining?: string;
  problem?: string;
  tried?: string;
  address: string;
  country?: string;
  countries: string[];
  password?: string;
  joinCode?: string;
}

export interface Choice {
  wifi: string;
  key: string;
  alone: boolean;
  password: string;
  chats: boolean;
  country: string;
  zone: string;
  language: string;
  now: number;
}

/** The time here, in seconds: a computer on its own hotspot has no one else to ask. */
export const now = (): number => Math.floor(Date.now() / 1000);

export const zone = (): string => Intl.DateTimeFormat().resolvedOptions().timeZone;

/** Twelve letters and digits in groups of four, none of which reads as another, as the computer makes its own. */
function newPassword(): string {
  const letters = "23456789abcdefghjkmnpqrstuvwxyz";
  let out = "";
  while (out.length < 14) {
    if (out.length === 4 || out.length === 9) out += "-";
    const n = crypto.getRandomValues(new Uint8Array(1))[0] ?? 255;
    if (n < letters.length * 8) out += letters[n % letters.length];
  }
  return out;
}

/** What happened to the last try, or "" for nothing to say. */
export function problem(s: Setup): string {
  const name = s.tried || s.hotspot;
  switch (s.problem) {
    case "password": return w("setupWrongPassword", name);
    case "unseen": return w("setupUnseen", name);
    case undefined: case "": return "";
    default: return w("setupFailed", name);
  }
}

/** Why a choice wasn't taken, by the status of the answer, 0 for none. name is the network that was chosen. */
export const refused = (status: number, name: string): string =>
  w(status === 0 ? "setupNoAnswer" : status === 400 ? "setupCheck" : "setupFailed", name);

/**
 * The form. first: nothing is set up yet, so the hotspot's password, AI chats and the country are asked for too. Once
 * it is filled in, next gets the choice, and puts the form back with what it returns.
 */
export function networkForm(s: Setup, first: boolean, next: (choice: Choice, back: () => void) => void): HTMLFormElement {
  const other = h("input", { id: "setup-other", maxlength: 32, autocomplete: "off", autocapitalize: "none", spellcheck: "false" });
  const key = h("input", { id: "setup-key", type: "text", minlength: 8, maxlength: 63, autocomplete: "off", autocapitalize: "none", spellcheck: "false" });
  const password = h("input", { id: "setup-password", minlength: 8, maxlength: 63, required: first, autocomplete: "off", autocapitalize: "none",
    spellcheck: "false", value: first ? s.password || newPassword() : "" });
  const chats = h("input", { type: "checkbox", role: "switch", id: "setup-chats" });
  const names = new Intl.DisplayNames(lang, { type: "region" });
  const countries = s.countries.map((code) => ({ code, name: names.of(code) ?? code })).sort((a, b) => a.name.localeCompare(b.name, lang));
  const country = h("select", { id: "setup-country", required: true }, h("option", { value: "" }),
    countries.map((c) => h("option", { value: c.code, selected: c.code === s.country, text: c.name })));
  const otherRow = h("p", { class: "setup-field" }, h("label", { for: other.id, text: w("setupNetworkName") }), other);
  for (const input of [key, password]) {
    input.addEventListener("input", () => input.setCustomValidity(/[^ -~]/.test(input.value) ? w("setupSigns") : ""));
  }
  const keyLabel = h("label", { for: key.id });
  const keyRow = h("p", { class: "setup-field" }, keyLabel, key);

  // Each network's value is its name behind a letter, so no name can be taken for another choice.
  const choices = h("div", { class: "setup-networks" });
  const option = (value: string, name: string, about = "", checked = false): void => {
    choices.append(h("label", { class: "setup-network" },
      h("input", { type: "radio", name: "network", value, required: true, checked }),
      h("span", {}, h("strong", { text: name }), about ? h("span", { class: "muted", text: about }) : null)));
  };
  if (s.radio) {
    for (const n of s.near) {
      option("w" + n.name, n.name, n.security ? "" : w("setupOpenNetwork"), n.name === s.tried);
    }
    option("other", w("setupOther"));
  }
  if (s.cable) option("cable", w("setupCable"), w("setupCableAbout"), !s.radio);
  if (s.radio) option("alone", w("setupAlone"), w("setupAloneAbout"), s.alone === true);

  const picked = (): string => choices.querySelector<HTMLInputElement>("input:checked")?.value ?? "";
  const show = (): void => {
    const at = picked();
    const near = s.near.find((n) => at === "w" + n.name);
    otherRow.hidden = at !== "other";
    other.required = at === "other";
    keyRow.hidden = !(at === "other" || near?.security);
    key.required = !!near?.security;
    keyLabel.textContent = at === "other" ? w("setupNetworkKeyAny") : w("setupNetworkKey", near?.name);
  };
  choices.addEventListener("change", show);
  show();

  const field = (label: string, input: HTMLElement, about = ""): HTMLElement =>
    h("p", { class: "setup-field" }, h("label", { for: input.id, text: label }), input, about ? h("span", { class: "muted", text: about }) : null);
  const form = h("form", { class: "setup-form", novalidate: false },
    h("fieldset", {}, h("legend", { text: w("setupNetwork") }), choices, otherRow, keyRow),
    s.radio ? h("fieldset", {}, h("legend", { text: w("setupHotspot") }),
      field(first ? w("setupPassword") : w("setupNewPassword"), password, w("setupPasswordAbout", s.hotspot))) : null,
    first ? h("fieldset", {}, h("legend", { text: w("setupMore") }),
      s.chats ? h("label", { class: "switch-row" }, chats,
        h("span", {}, h("strong", { text: w("setupChats") }), h("span", { class: "muted", text: w("setupChatsAbout") }))) : null,
      field(w("setupCountry"), country, w("setupCountryAbout"))) : null,
    h("p", { class: "dialog-actions" }, h("button", { class: "button primary", text: w("setupNext") })));
  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const at = picked();
    const choice: Choice = {
      wifi: at === "other" ? other.value.trim() : at.startsWith("w") ? at.slice(1) : "",
      key: keyRow.hidden ? "" : key.value,
      alone: at === "alone",
      password: password.value.trim(),
      chats: chats.checked,
      country: first ? country.value : "",
      zone: first ? zone() : "",
      language: lang === "nb" ? "nb" : "en",
      now: now(),
    };
    next(choice, () => form.querySelector<HTMLInputElement>("input:checked")?.focus());
  });
  return form;
}

/** What the person does once the computer has left for its network. */
export function afterwards(s: Setup, choice: Choice, password: string): HTMLElement {
  const there = choice.alone ? s.hotspot : choice.wifi;
  const address = h("strong", { text: "http://" + (choice.alone ? "10.42.0.1" : s.address) });
  return h("ol", { class: "setup-steps" },
    there ? h("li", { text: choice.alone ? w("setupStepHotspot", there) : w("setupStepNetwork", there) }) : null,
    h("li", {}, w("setupStepOpen") + " ", address),
    h("li", {}, w("setupStepPassword") + " ", password ? h("strong", { class: "setup-secret", text: password }) : w("setupStepYours")));
}

export const heading = (): string => w("setupTitle", product);
