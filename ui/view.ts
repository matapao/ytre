// Draws what a View shows from its content alone: text, figures, tables and charts, with no script in the result.
// A web app made from a View gets a copy of this file, so it imports nothing and has its few words here.

export interface Figure { name: string; value: string }
export interface Series { name: string; values: (number | null)[] }
export interface Chart { type: "line" | "bar"; unit?: string; labels: string[]; series: Series[] }
export interface Table { columns: string[]; rows: string[][] }
/** A section has text, or figures, a chart or a table that the text explains. */
export interface Item { name: string; detail?: string; figures?: Figure[]; chart?: Chart; table?: Table }
export interface Content { title: string; items: Item[]; sources?: string[] }

const WORDS = {
  en: { numbers: "Show the numbers", sources: "Sources" },
  nb: { numbers: "Vis tallene", sources: "Kilder" },
};

/** How it draws in little width, for its whole window or for a picture of it. */
export const narrowStyle = `.more{display:none}.bars{grid-template-columns:minmax(0,1fr) auto;gap:3px 12px}.bars .label{grid-column:1/-1;margin-top:7px}`;

// The colours keep their order, which keeps neighbours apart for a colour-blind reader in both modes.
export const viewStyle = `:root{color-scheme:light dark;font:16px/1.5 system-ui,sans-serif;color:#202538;background:#fff;--soft:#5c6274;--line:#d9dce5;--tile:#f3f5fa;--ring:#3a4fbb;--note:#fff;--c1:#257de0;--c2:#f47230;--c3:#00b894;--c4:#f2a600;--c5:#ee7fac;--c6:#008a17}
@media (prefers-color-scheme:dark){:root{color:#f5f7fa;background:#191c25;--soft:#a9b0c0;--line:#4a5060;--tile:#242936;--ring:#b8caff;--note:#2f3647;--c1:#338ced;--c2:#e76624;--c3:#00a888;--c4:#d28e05;--c5:#e24d8b;--c6:#0aac23}}
body{margin:clamp(16px,6vw,56px) auto;padding:0 clamp(16px,5vw,48px);max-width:46rem;overflow-wrap:anywhere}
h1{font-size:clamp(22px,4vw,34px);line-height:1.15;letter-spacing:-.035em;margin:0 0 1em}
h2{font-size:1rem;margin:0 0 4px}
details.text,section{border-top:1px solid var(--line)}section{padding:18px 4px 24px}
summary{font-weight:600;cursor:pointer}details.text>summary{padding:15px 4px}
summary:focus-visible,.table:focus-visible{outline:3px solid var(--ring)}p{margin:0 4px 20px}section>p{margin:0 0 14px;color:var(--soft)}
.figures{display:grid;grid-template-columns:repeat(auto-fit,minmax(9.5rem,1fr));gap:10px;margin:10px 0 0}
.figures div{background:var(--tile);border-radius:14px;padding:12px 14px}.figures dt{color:var(--soft);font-size:.875rem}.figures dd{margin:2px 0 0;font-size:1.5rem;font-weight:600;line-height:1.2}
.s1{--c:var(--c1)}.s2{--c:var(--c2)}.s3{--c:var(--c3)}.s4{--c:var(--c4)}.s5{--c:var(--c5)}.s6{--c:var(--c6)}
figure{margin:12px 0 0}.unit{color:var(--soft);font-size:.8125rem;margin-bottom:8px}
.legend{display:flex;flex-wrap:wrap;gap:4px 16px;margin:0 0 10px;padding:0;list-style:none;font-size:.875rem}
.key::before{content:"";display:inline-block;width:14px;height:3px;border-radius:2px;background:var(--c);margin-inline-end:7px;vertical-align:.28em}.legend.block .key::before{height:10px;width:10px;border-radius:3px;vertical-align:-.02em}
.line{display:grid;grid-template-columns:auto minmax(0,1fr);gap:0 10px;direction:ltr}
.ticks{display:flex;flex-direction:column;justify-content:space-between;height:240px;font-size:.75rem;color:var(--soft);font-variant-numeric:tabular-nums;text-align:right}.ticks span{line-height:0}
.plot{position:relative;height:240px}.plot>i{position:absolute;left:0;right:0;border-top:1px solid var(--line);opacity:.7}
.plot svg{position:absolute;inset:0;width:100%;height:100%;overflow:visible}.plot path{fill:none;stroke:var(--c);stroke-width:2px;stroke-linejoin:round;stroke-linecap:round;vector-effect:non-scaling-stroke}
.at{position:absolute;top:0;bottom:0}.at>b,.at>span{display:none}.at:hover>b{display:block;position:absolute;top:0;bottom:0;left:50%;border-left:1px solid var(--soft)}
.at:hover>span{display:grid;position:absolute;z-index:1;top:4px;left:calc(50% + 8px);width:max-content;max-width:min(14rem,50vw);padding:8px 11px;border-radius:10px;background:var(--note);box-shadow:0 2px 14px rgb(0 0 0/.28);font-size:.8125rem}.at.far:hover>span{left:auto;right:calc(50% + 8px)}
.along{position:relative;height:1.6rem;grid-column:2;font-size:.75rem;color:var(--soft)}.along span{position:absolute;top:8px;white-space:nowrap;transform:translateX(-50%)}.along .first{transform:none}.along .last{transform:translateX(-100%)}
.bars{display:grid;grid-template-columns:fit-content(40%) minmax(0,1fr) auto;gap:9px 12px;align-items:center;font-size:.875rem}.bars>div{display:contents}
.track{position:relative;height:14px;border-left:1px solid var(--line)}.track.many{height:10px}.track i{position:absolute;top:0;bottom:0;min-width:1px;background:var(--c);border-radius:0 4px 4px 0}.track i.under{border-radius:4px 0 0 4px}
.value{text-align:right;font-variant-numeric:tabular-nums}.stack{display:grid;gap:4px}.stack .value{line-height:10px;font-size:.75rem}
.table{overflow-x:auto;margin-top:12px}table{border-collapse:collapse;width:100%;font-size:.875rem;overflow-wrap:normal}th,td{padding:7px 12px 7px 0;text-align:start;vertical-align:top;border-bottom:1px solid var(--line)}th{color:var(--soft);font-weight:600}.n{text-align:end;font-variant-numeric:tabular-nums}
.numbers{margin-top:12px;font-size:.875rem}.numbers>summary{color:var(--soft)}
footer{border-top:1px solid var(--line);padding:16px 4px 0;color:var(--soft);font-size:.8125rem}footer ul{margin:4px 0 0;padding:0;list-style:none}
@media (max-width:38rem){${narrowStyle}}
@media (forced-colors:active){.track i{background:CanvasText}.plot path{stroke:CanvasText}}`;

function el(tag: string, attrs: Readonly<Record<string, string>> = {}, ...children: (Node | string)[]): HTMLElement {
  const made = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs)) made.setAttribute(name, value);
  made.append(...children);
  return made;
}

interface Scale { ticks: number[]; at: (v: number) => number }

/** Round steps around the values. at gives a value's place from 0, the lowest step, to 100, the highest. */
export function scaleOf(values: readonly number[]): Scale {
  let min = Math.min(...values), max = Math.max(...values);
  // Start at zero unless the values lie so close together that they would draw as a flat line.
  if (min === max || max - min > 0.1 * Math.max(Math.abs(min), Math.abs(max))) {
    min = Math.min(0, min);
    max = Math.max(0, max);
  }
  if (min === max) max = min + 1;
  const rough = (max - min) / 5, power = 10 ** Math.floor(Math.log10(rough));
  const step = (([1, 2, 2.5, 5].find(s => s * power >= rough * 0.999) ?? 10) * power) || 1;
  const low = Math.floor(min / step + 1e-9), high = Math.ceil(max / step - 1e-9);
  const ticks = Array.from({ length: Math.min(high - low, 11) + 1 }, (_, i) => Number(((low + i) * step).toPrecision(12)));
  return { ticks, at: v => ((v / step - low) / (high - low)) * 100 };
}

const percent = (n: number): string => `${Number(n.toFixed(3))}%`;

function numberIn(lang: string): (v: number) => string {
  const whole = new Intl.NumberFormat(lang, { maximumFractionDigits: 2 });
  const small = new Intl.NumberFormat(lang, { maximumSignificantDigits: 3 });
  return v => (Math.abs(v) < 1 ? small : whole).format(v);
}

/** How many labels apart still leaves each one room, in a plot so many pixels wide. */
function spacing(labels: readonly string[], width: number): number {
  const longest = Math.max(...labels.map(label => label.length));
  return Math.ceil(labels.length / Math.max(2, Math.floor(width / (longest * 6.8 + 10))));
}

function tableOf(columns: readonly string[], rows: readonly (readonly string[])[], numeric: (column: number) => boolean): HTMLElement {
  const cell = (tag: string) => (value: string, i: number) => el(tag, { dir: "auto", ...(numeric(i) && { class: "n" }) }, value);
  return el("div", { class: "table", tabindex: "0" }, el("table", {},
    el("thead", {}, el("tr", {}, ...columns.map(cell("th")))),
    el("tbody", {}, ...rows.map(row => el("tr", {}, ...row.map(cell("td")))))));
}

function lineChart(name: string, { labels, series }: Chart, lang: string, words: (typeof WORDS)["en"]): Node[] {
  const write = numberIn(lang);
  const values = series.flatMap(s => s.values.filter(v => v !== null));
  const scale = scaleOf(values);
  const large = Math.max(...scale.ticks.map(Math.abs)) >= 10_000;
  const tick = new Intl.NumberFormat(lang, large ? { notation: "compact", maximumSignificantDigits: 3 } : { maximumSignificantDigits: 4 });
  const last = labels.length - 1;
  const across = (i: number): number => (last ? (i / last) * 100 : 50);
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 100 100");
  svg.setAttribute("preserveAspectRatio", "none");
  series.forEach(({ values: points }, s) => {
    let d = "", open = false;
    points.forEach((v, i) => {
      if (v !== null) d += `${open ? "L" : "M"}${across(i).toFixed(3)} ${(100 - scale.at(v)).toFixed(3)}`;
      // A value alone between gaps is a dot.
      if (v !== null && !open && (points[i + 1] ?? null) === null) d += "h0";
      open = v !== null;
    });
    const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
    path.setAttribute("class", `s${s + 1}`);
    path.setAttribute("d", d);
    svg.append(path);
  });
  const half = 50 / (last || 1);
  const readouts = labels.map((label, i) => el("div", {
    class: across(i) > 50 ? "at far" : "at", style: `left:${percent(across(i) - half)};width:${percent(half * 2)}`,
  }, el("b"), el("span", {}, el("strong", {}, label), ...series.flatMap(({ name: of, values: points }, s) => {
    const v = points[i] ?? null;
    return v === null ? [] : [el("span", { class: `key s${s + 1}` }, series.length > 1 ? `${write(v)} ${of}` : write(v))];
  }))));
  const wide = spacing(labels, 600), narrow = wide * Math.ceil(spacing(labels, 270) / wide);
  return [
    el("div", { class: "line" },
      el("div", { class: "ticks", "aria-hidden": "true" }, ...[...scale.ticks].reverse().map(v => el("span", {}, tick.format(v)))),
      el("div", { class: "plot", role: "img", "aria-label": name },
        ...scale.ticks.map(v => el("i", { style: `top:${percent(100 - scale.at(v))}` })), svg, ...readouts),
      el("div", { class: "along", "aria-hidden": "true" }, ...labels.flatMap((label, i) => i % wide ? [] : [el("span", {
        class: [i === 0 && last ? "first" : i === last && last ? "last" : "", i % narrow ? "more" : ""].join(" ").trim(), style: `left:${percent(across(i))}`,
      }, label)]))),
    el("details", { class: "numbers" }, el("summary", {}, words.numbers),
      tableOf(["", ...series.map(s => s.name)], labels.map((label, i) => [label, ...series.map(s => {
        const v = s.values[i] ?? null;
        return v === null ? "–" : write(v);
      })]), i => i > 0)),
  ];
}

function barChart({ labels, series }: Chart, lang: string): HTMLElement {
  const write = numberIn(lang);
  const all = [0, ...series.flatMap(s => s.values.filter(v => v !== null))];
  // Each bar has its number beside it, so the longest fills the width.
  const min = Math.min(...all), span = Math.max(...all) - min || 1;
  const place = (v: number): number => ((v - min) / span) * 100;
  const zero = place(0), many = series.length > 1;
  return el("div", { class: "bars" }, ...labels.map((label, i) => {
    const values = series.map(s => s.values[i] ?? null);
    const tracks = values.map((v, s) => {
      const end = v === null ? zero : place(v);
      return el("div", { class: many ? "track many" : "track" }, ...(v ? [el("i", {
        class: `s${s + 1}${v < 0 ? " under" : ""}`, style: `left:${percent(Math.min(zero, end))};width:${percent(Math.abs(end - zero))}`,
      })] : []));
    });
    const written = values.map(v => el("div", { class: "value" }, v === null ? "–" : write(v)));
    return el("div", {}, el("div", { class: "label", dir: "auto" }, label),
      ...(many ? [el("div", { class: "stack" }, ...tracks), el("div", { class: "stack" }, ...written)] : [...tracks, ...written]));
  }));
}

const numeral = /^[-+−]?[\d\s.,\u00a0\u202f]+\s?%?$/;

/** The whole View, in Norwegian for any Norwegian language and otherwise in English. */
export function drawView({ title, items, sources }: Content, language: string): HTMLElement {
  const lang = /^(nb|nn|no)\b/i.test(language) ? "nb" : "en", words = WORDS[lang];
  return el("main", {}, el("h1", { dir: "auto" }, title), ...items.map(({ name, detail, figures, chart, table }) => {
    if (!figures && !chart && !table) {
      return el("details", { class: "text", open: "" }, el("summary", { dir: "auto" }, name), el("p", { dir: "auto" }, detail ?? ""));
    }
    const section = el("section", {}, el("h2", { dir: "auto" }, name));
    if (detail) section.append(el("p", { dir: "auto" }, detail));
    if (figures) section.append(el("dl", { class: "figures" }, ...figures.map(f => el("div", {},
      el("dt", { dir: "auto" }, f.name), el("dd", { dir: "auto" }, f.value)))));
    if (table) section.append(tableOf(table.columns, table.rows, i =>
      table.rows.every(row => !row[i] || numeral.test(row[i])) && table.rows.some(row => row[i])));
    if (chart) {
      section.append(el("figure", {}, ...(chart.unit ? [el("div", { class: "unit", dir: "auto" }, chart.unit)] : []),
        ...(chart.series.length > 1 ? [el("ul", { class: chart.type === "bar" ? "legend block" : "legend" },
          ...chart.series.map((s, i) => el("li", { class: `key s${i + 1}`, dir: "auto" }, s.name)))] : []),
        ...(chart.type === "bar" ? [barChart(chart, lang)] : lineChart(name, chart, lang, words))));
    }
    return section;
  }), ...(sources?.length ? [el("footer", {}, words.sources, el("ul", {}, ...sources.map(s => el("li", { dir: "ltr" }, s))))] : []));
}
