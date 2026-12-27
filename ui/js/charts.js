import { h, s } from "./dom.js";
import { clock, decimal, integer, time, duration } from "./format.js";

const rowLengths = [60, 120, 300, 600, 1200];
const maxRows = 9;

export function drumScale(seconds) {
  const length = rowLengths.find((l) => Math.ceil(seconds / l) <= maxRows) ?? rowLengths.at(-1);
  return { length, rows: Math.max(1, Math.ceil(seconds / length)) };
}

const amplitude = (value, baseline) => Math.min(1, Math.log1p(Math.max(0, Math.abs(value - baseline) - 3) / 10) / Math.log1p(45));

const colors = { trace: "var(--lid-ink)", alert: "var(--lid-alert)", muted: "var(--lid-muted)" };

export function drum(report, planned, live = false, width = 1000) {
  const left = 50;
  const { length, rows } = drumScale(planned);
  const row = Math.max(38, Math.min(64, 330 / rows));
  const height = rows * row;
  const inner = width - left - 6;
  const scale = inner / length;
  const { latency = [], testing = [], loss = [], stepSeconds: step = 1 } = report.trace;
  const kinds = new Array(latency?.length ?? 0).fill("");
  for (const inc of report.incidents ?? []) {
    for (let i = Math.floor(inc.from / step); i <= Math.floor(inc.to / step) && i < kinds.length; i++) {
      if (kinds[i] !== "outage") kinds[i] = inc.kind;
    }
  }
  const start = new Date(report.session.startedAt).getTime();
  const parts = [];
  let head = null;
  for (let r = 0; r < rows; r++) {
    const middle = row * (r + 0.5);
    parts.push(s("text", { x: left - 10, y: middle + 4, "text-anchor": "end" }, time(start + r * length * 1000)));
    parts.push(s("line", { x1: left, x2: left + inner, y1: middle, y2: middle, stroke: "var(--lid-wall)", "stroke-width": 1 }));
    let points = [];
    let color = "trace";
    const flush = () => {
      if (points.length > 1) parts.push(s("polyline", { points: points.join(" "), fill: "none", stroke: colors[color], "stroke-width": 1.5, "stroke-linejoin": "round" }));
      points = [];
    };
    const last = Math.min(latency?.length ?? 0, Math.floor(((r + 1) * length) / step));
    for (let i = Math.floor((r * length) / step); i < last; i++) {
      const x = left + (i * step - r * length) * scale;
      if (kinds[i] === "outage") {
        flush();
        const from = i;
        while (i + 1 < last && kinds[i + 1] === "outage") i++;
        parts.push(s("rect", { x, y: middle - row * 0.3, width: Math.max(3, (i - from + 1) * step * scale), height: row * 0.6, fill: colors.alert }));
        head = { x: x + (i - from + 1) * step * scale, y: middle };
        continue;
      }
      if (latency[i] === null) {
        flush();
        continue;
      }
      const next = testing[i] ? "muted" : kinds[i] ? "alert" : "trace";
      const sway = amplitude(latency[i], report.baseline) * row * 0.62 * (testing[i] ? 0.25 : 1) * (i % 2 ? 1 : -1);
      if (next !== color) {
        const bridge = points.at(-1);
        flush();
        if (bridge) points.push(bridge);
        color = next;
      }
      points.push(`${x.toFixed(1)},${(middle + sway).toFixed(1)}`);
      head = { x, y: middle + sway };
      if (loss[i] > 0 && !testing[i]) parts.push(s("rect", { x, y: middle + row * 0.34, width: Math.max(2, step * scale * 0.8), height: 3, fill: colors.alert }));
    }
    flush();
  }
  if (live && head) parts.push(s("circle", { class: "pen", cx: head.x, cy: head.y, r: 5, fill: "var(--lid-ink)" }));
  const drawing = s("svg", { viewBox: `0 0 ${width} ${height}`, role: "img", "aria-label": "Tremores da conexão ao longo do tempo" }, parts);
  const box = h("div", { class: "chart" }, drawing);
  hover(box, drawing, (x, y) => {
    const r = Math.max(0, Math.min(rows - 1, Math.floor((y * height) / row)));
    const second = r * length + (x * width - left) / scale;
    const i = Math.floor(second / step);
    if (x * width < left || i < 0 || i >= (latency?.length ?? 0)) return null;
    const value = testing[i] ? "Teste de velocidade" : latency[i] === null ? "Sem resposta" : `${decimal(latency[i])} ms`;
    return { x: (left + (i * step - r * length) * scale) / width, y: (row * (r + 0.5)) / height, lines: [clock(start + i * step * 1000), value, loss[i] > 0 && !testing[i] ? `${decimal(loss[i])}% de perda` : null] };
  });
  return box;
}

export const drumCaption = (planned) => `Cada linha tem ${duration(drumScale(planned).length)}. Linha reta é conexão estável; tremor é instabilidade; bloco cheio é queda.`;

function hover(box, drawing, find) {
  let tip = null;
  const clear = () => {
    tip?.remove();
    tip = null;
  };
  drawing.addEventListener("pointermove", (event) => {
    const area = drawing.getBoundingClientRect();
    const found = find((event.clientX - area.left) / area.width, (event.clientY - area.top) / area.height);
    if (!found) return clear();
    tip ??= box.appendChild(h("div", { class: "tip" }));
    tip.replaceChildren(...found.lines.filter(Boolean).map((line) => h("div", null, line)));
    tip.style.left = `${Math.max(8, Math.min(92, found.x * 100))}%`;
    tip.style.top = `${found.y * 100}%`;
  });
  drawing.addEventListener("pointerleave", clear);
}

function niceMax(value) {
  if (value <= 0) return 1;
  const power = 10 ** Math.floor(Math.log10(value));
  return [1, 1.5, 2, 3, 4, 5, 6, 8, 10].map((m) => m * power).find((m) => m >= value);
}

export function lineChart({ series, start, step, unit, bands = [], threshold, height = 220, ceiling }) {
  const width = 1000;
  const left = 46;
  const right = 8;
  const bottom = 24;
  const count = Math.max(...series.map((x) => x.values.length));
  const peak = Math.max(threshold?.value ?? 0, ...series.flatMap((x) => x.values.filter((v) => v !== null)));
  const max = niceMax(Math.min(peak, ceiling ?? Infinity));
  const x = (i) => left + (i / Math.max(1, count - 1)) * (width - left - right);
  const y = (v) => 8 + (1 - Math.min(v, max) / max) * (height - bottom - 8);
  const parts = [];
  for (const b of bands) {
    const from = x(b.from / step);
    parts.push(s("rect", { x: from, y: 8, width: Math.max(3, x(b.to / step) - from), height: height - bottom - 8, fill: "var(--band)" }));
  }
  for (const f of [0, 0.5, 1]) {
    parts.push(s("line", { x1: left, x2: width - right, y1: y(max * f), y2: y(max * f), stroke: "var(--wall)" }));
    parts.push(s("text", { x: left - 8, y: y(max * f) + 4, "text-anchor": "end" }, decimal(max * f)));
  }
  for (const f of [0, 0.25, 0.5, 0.75, 1]) {
    parts.push(s("text", { x: x(f * (count - 1)), y: height - 4, "text-anchor": f === 0 ? "start" : f === 1 ? "end" : "middle" }, time(start + f * (count - 1) * step * 1000)));
  }
  if (threshold && threshold.value <= max) {
    parts.push(s("line", { x1: left, x2: width - right, y1: y(threshold.value), y2: y(threshold.value), stroke: "var(--support)", "stroke-dasharray": "4 4" }));
    parts.push(s("text", { x: width - right, y: y(threshold.value) - 6, "text-anchor": "end" }, threshold.text));
  }
  for (const line of series) {
    let d = "";
    let open = false;
    line.values.forEach((v, i) => {
      if (v === null) {
        open = false;
        return;
      }
      d += `${open ? "L" : "M"}${x(i).toFixed(1)} ${y(v).toFixed(1)}`;
      open = true;
    });
    parts.push(s("path", { d, fill: "none", stroke: line.color, "stroke-width": 2, "stroke-linejoin": "round" }));
  }
  const cursor = s("line", { y1: 8, y2: height - bottom, stroke: "var(--ink)", "stroke-width": 1, visibility: "hidden" });
  const drawing = s("svg", { viewBox: `0 0 ${width} ${height}`, role: "img", "aria-label": series.map((l) => l.name).join(" e ") }, parts, cursor);
  const box = h("div", { class: "chart" }, drawing);
  hover(box, drawing, (px) => {
    const i = Math.round(((px * width - left) / (width - left - right)) * (count - 1));
    if (i < 0 || i >= count) return null;
    cursor.setAttribute("x1", x(i));
    cursor.setAttribute("x2", x(i));
    cursor.setAttribute("visibility", "visible");
    return { x: x(i) / width, y: 0.2, lines: [clock(start + i * step * 1000), ...series.map((l) => `${l.name}: ${l.values[i] === null ? "sem resposta" : `${decimal(l.values[i])} ${unit}`}`)] };
  });
  drawing.addEventListener("pointerleave", () => cursor.setAttribute("visibility", "hidden"));
  return box;
}

export const legend = (series) => (series.length < 2 ? null : h("div", { class: "legend" }, series.map((l) => h("span", null, h("i", { style: { background: l.color } }), l.name))));

export function area(values, max, color = "var(--lid-ink)", height = 130) {
  const width = 1000;
  const top = niceMax(Math.max(max, ...values, 1));
  const total = Math.max(values.length, 60);
  const point = (v, i) => `${((i / (total - 1)) * width).toFixed(1)},${(height - (v / top) * (height - 4)).toFixed(1)}`;
  const line = values.map(point);
  return s("svg", { viewBox: `0 0 ${width} ${height}`, preserveAspectRatio: "none", "aria-hidden": "true", style: { height: `${height}px` } },
    s("line", { x1: 0, x2: width, y1: height - 1, y2: height - 1, stroke: "var(--lid-wall)" }),
    line.length > 1 && s("polygon", { points: `0,${height} ${line.join(" ")} ${((line.length - 1) / (total - 1)) * width},${height}`, fill: color, opacity: 0.16 }),
    line.length > 1 && s("polyline", { points: line.join(" "), fill: "none", stroke: color, "stroke-width": 2, "vector-effect": "non-scaling-stroke" }));
}

export function bars(items, { unit, height = 150 }) {
  const width = 1000;
  const max = niceMax(Math.max(...items.map((i) => i.value)));
  const slot = Math.min(42, width / items.length);
  const drawing = s("svg", { viewBox: `0 0 ${width} ${height}`, role: "img", "aria-label": "Histórico" },
    s("line", { x1: 0, x2: width, y1: height - 1, y2: height - 1, stroke: "var(--wall)" }),
    items.map((item, i) => {
      const size = Math.max(2, (item.value / max) * (height - 22));
      return [
        s("path", { d: `M${i * slot + 2} ${height - 1}v${-size + 4}q0 -4 4 -4h${slot - 14}q4 0 4 4v${size - 4}z`, fill: "var(--ink)" }),
        (i === items.length - 1 || items.length <= 12) && s("text", { x: i * slot + slot / 2 - 1, y: height - size - 7, "text-anchor": "middle" }, integer(item.value)),
      ];
    }));
  const box = h("div", { class: "chart" }, drawing);
  hover(box, drawing, (x) => {
    const i = Math.floor((x * width) / slot);
    if (i < 0 || i >= items.length) return null;
    return { x: (i * slot + slot / 2) / width, y: 0.3, lines: [items[i].label, `${decimal(items[i].value)} ${unit}`] };
  });
  return box;
}

export function spark(values, color = "var(--ink)") {
  const max = Math.max(...values, 0.05);
  return s("svg", { viewBox: "0 0 120 26", width: 120, height: 26, "aria-hidden": "true" },
    s("polyline", { points: values.map((v, i) => `${(120 - (values.length - 1 - i) * 2).toFixed(1)},${(24 - (v / max) * 22).toFixed(1)}`).join(" "), fill: "none", stroke: color, "stroke-width": 1.5 }));
}
