// The parts of ytre the person can do without, in the settings: Creator, and the drivers that may work here, each run
// from the program at its path, and those in the cloud, which the same programs start. ytre installs none. Turned on
// without a path, a driver gets the program the shell finds in the usual places, and the person can give another.
// Work goes to the first one that is on and has its program; the person puts one first.

import { api, errorMessage, isRecord, listIn } from "./api.js";
import { byId as $, h, holdPlace } from "./dom.js";
import { w } from "./words.js";

export interface Parts {
  creator: boolean;
  /** Whether any driver may work here. Without one there is no assistant. */
  agents: boolean;
}

/** A driver as Settings shows it (shell.runtimeStatus), in the person's order: those that are on first. */
interface Agent {
  runtime: string;
  name: string;
  program: string;
  /** For one in the cloud, the name of the driver whose program starts it. */
  cloud?: string;
  /** And whether an AI chat may take part in its turns. */
  chat?: boolean;
  /** Whether it begins by a task the person saved in the cloud, and the link to it they gave. */
  saved?: boolean;
  task?: string;
  found: boolean;
  on: boolean;
}

/** The parts as the shell told them, or none. */
export function partsIn(got: unknown): Parts {
  const p = isRecord(got) && isRecord(got.parts) ? got.parts : {};
  return { creator: p.creator === true, agents: Array.isArray(p.agents) && p.agents.length > 0 };
}

/** Their switches, and each driver's program. What it returns reads them again, as the settings show. fixed: no program can be
 * added to this computer, so only a driver whose program is there shows. */
export function setupParts(now: () => Parts, changed: (parts: Parts) => void, fixed: boolean): () => Promise<void> {
  const error = $("parts-error");
  const rows = $("parts");
  let request = 0;

  // Pressing a switch may first leave a path's field, which sends the path. The rows stay as they are until the press
  // has ended, or it would miss what it began on.
  let pressing: Promise<void> | undefined, released: (() => void) | undefined;
  rows.addEventListener("pointerdown", () => { pressing ??= new Promise((done) => { released = done; }); });
  for (const end of ["pointerup", "pointercancel", "contextmenu"]) { // a menu takes over the press that opens it
    window.addEventListener(end, () => setTimeout(() => { // after its click
      pressing = undefined;
      released?.();
    }));
  }

  const asked: { body: Record<string, unknown>; told: Record<number, string> }[] = [];
  let saving = false;
  /** Makes the changes asked for, one after another, then draws the rows. told: what a refusal means, by its status. */
  const change = async (body: Record<string, unknown>, told: Record<number, string> = {}): Promise<void> => {
    asked.push({ body, told });
    if (saving) return;
    saving = true;
    error.hidden = true;
    for (let next = asked.shift(); next; next = asked.shift()) {
      try {
        changed(partsIn({ parts: await api("/shell/parts", { method: "PUT", ...next }) }));
      } catch (err) {
        error.textContent = errorMessage(err);
        error.hidden = false;
      }
      await pressing; // it may ask for more
    }
    saving = false;
    await show();
    if (!error.hidden) error.scrollIntoView({ block: "nearest" });
  };

  const row = (id: string, on: boolean, usable: boolean, name: string, about: (string | HTMLElement)[], body: (on: boolean) => Record<string, unknown>, program = "") => {
    const input = h("input", { type: "checkbox", role: "switch", id, checked: on, disabled: !usable, "aria-describedby": id + "-about" });
    input.onchange = () => void change(body(input.checked), { 404: w("partNotFound", program), 409: w("partWorking", name) });
    return h("label", { class: "switch-row" + (usable ? "" : " disabled") }, input,
      h("span", {}, h("strong", { text: name }), h("span", { class: "muted", id: id + "-about" }, about)));
  };

  const driver = (a: Agent, first: boolean): HTMLElement => {
    const about = a.cloud
      ? w(a.program ? "partCloud" : "partCloudNoPath", a.cloud) + (a.chat ? "" : " " + w("partCloudChat"))
      : w(a.found ? "partAgent" : a.program ? "partMissing" : "partNoPath", a.name);
    const sw = row("part-" + a.runtime, a.on, a.on || a.found || !fixed && (!a.saved || !!a.task), a.name, [about], (on) => ({ agents: { [a.runtime]: on } }), a.cloud ?? a.name);
    const goFirst = (): HTMLElement => h("button", { type: "button", class: "button", id: "part-" + a.runtime + "-first", text: w("partFirst"), onclick: () => void change({ first: a.runtime }) });
    if (a.saved && !fixed) {
      const id = "part-" + a.runtime + "-task";
      const link = h("input", { type: "url", id, value: a.task ?? "", dir: "ltr", spellcheck: false, autocomplete: "off", "aria-describedby": id + "-about" });
      link.onchange = () => void change({ tasks: { [a.runtime]: link.value.trim() } }, { 400: w("partBadTask") });
      const field = h("div", { class: "name-field" }, h("label", { for: id, text: w("partTask") }), link,
        h("p", { class: "muted", id: id + "-about", text: w("partTaskAbout") }));
      if (a.on && !first) field.append(goFirst());
      return h("div", { class: "part-driver" }, sw, field);
    }
    if (a.cloud) return a.on && !first && !fixed ? h("div", { class: "part-driver" }, sw, h("div", { class: "name-field" }, goFirst())) : sw;
    if (fixed) return sw;
    const id = "part-" + a.runtime + "-program";
    const path = h("input", { type: "text", id, value: a.program, dir: "ltr", spellcheck: false, autocomplete: "off",
      "aria-describedby": "part-" + a.runtime + "-about" });
    path.onchange = () => void change({ paths: { [a.runtime]: path.value.trim() } }, { 400: w("partBadPath") });
    const field = h("div", { class: "name-field" }, h("label", { for: id, text: w("partProgram") }), path);
    if (a.on && !first) field.append(goFirst());
    return h("div", { class: "part-driver" }, sw, field);
  };

  async function show(): Promise<void> {
    const mine = ++request;
    let agents: Agent[] = [];
    try {
      agents = listIn<Agent>(await api("/shell/runtimes"), "runtimes");
    } catch (err) {
      if (mine !== request) return;
      error.textContent = w("agentsError") + errorMessage(err);
      error.hidden = false;
    }
    await pressing;
    if (mine !== request || saving) return; // what comes after draws them
    // A path that was refused doesn't stand as if it were used, once its field is left.
    for (const el of rows.querySelectorAll<HTMLInputElement>("input:not([type=checkbox])")) if (el !== document.activeElement) el.value = el.defaultValue;
    const giveBack = holdPlace(rows);
    rows.replaceChildren(
      row("part-creator", now().creator, true, w("creator"), [w("partCreator")], (creator) => ({ creator })),
      ...agents.filter((a) => a.found || !fixed).map((a) => driver(a, a === agents.find((b) => b.on))),
    );
    // The driver put first has no button for it any more.
    giveBack(() => rows.querySelectorAll<HTMLElement>("[role=switch]")[1] ?? null);
  }
  return () => {
    error.hidden = true;
    return show();
  };
}
