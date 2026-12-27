import { attempt, button, h } from "../dom.js";
import { call, on } from "../bridge.js";
import { spark } from "../charts.js";
import { bytes, decimal, plural } from "../format.js";
import { state } from "../state.js";
import { elevationNotice } from "./home.js";
import { applyFix, catalog } from "./fixes.js";

const points = 60;
const idleTicks = 30;

export async function programsView(root) {
  const fixes = await catalog();
  const close = fixes.find((r) => r.id === "close-app");
  const known = new Map();
  const rows = h("tbody");
  const total = h("p", null, "Lendo a rede.");
  const box = h("div", { class: "box" }, h("div", { class: "scroll" }, h("table", null,
    h("thead", null, h("tr", null, h("th", null, "Programa"), h("th", null, "Último minuto"), h("th", { class: "n" }, "Baixando"), h("th", { class: "n" }, "Enviando"), h("th", { class: "n" }, "Desde que abriu"), h("th", { class: "n" }, "Conexões"), h("th", null, h("span", { class: "sr" }, "Ações")))),
    rows)));
  root.replaceChildren(h("div", { class: "page" }, h("div", { class: "head" }, h("div", null, h("h1", null, "Programas"), total)), elevationNotice(), box,
    h("p", { class: "muted note", style: { "margin-top": "14px" } }, "Valores em megabits por segundo. O tráfego do próprio Sismo não entra na conta.")));

  const speed = (v) => (v > 0 ? decimal(v) : "–");
  const draw = (perApp) => {
    if (rows.contains(document.activeElement) || rows.matches(":hover")) return update(perApp);
    const items = [...known.values()].filter((a) => a.idle < idleTicks || a.connections > 0).sort((a, b) => b.recent - a.recent || b.total - a.total || a.name.localeCompare(b.name)).slice(0, 40);
    rows.replaceChildren(...items.map((a) => {
      a.row = h("tr", null,
        h("td", null, a.name, h("span", { class: "muted note" }, a.system ? "Parte do Windows" : a.publisher)),
        h("td"), h("td", { class: "n" }), h("td", { class: "n" }), h("td", { class: "n" }), h("td", { class: "n" }),
        h("td", { class: "n" }, !a.system && a.key.endsWith(".exe") && button("Fechar", (event) => applyFix(close, { pid: a.pid, process: a.key, source: event.currentTarget, title: `Fechar ${a.name}?` }), "small")));
      return a.row;
    }));
    if (!items.length) rows.replaceChildren(h("tr", null, h("td", { colspan: 7, class: "muted" }, "Nenhum programa está usando a internet agora.")));
    update(perApp);
  };
  const update = (perApp) => {
    for (const a of known.values()) {
      if (!a.row?.isConnected) continue;
      const cells = a.row.children;
      cells[1].replaceChildren(perApp ? spark(a.history) : "");
      cells[2].textContent = perApp ? speed(a.down) : "–";
      cells[3].textContent = perApp ? speed(a.up) : "–";
      cells[4].textContent = perApp ? bytes(a.total) : "–";
      cells[5].textContent = a.connections || "–";
    }
  };

  const stop = on("traffic", ({ down, up, perApp, usages }) => {
    const seen = new Set();
    for (const u of usages) {
      const key = u.app.key;
      seen.add(key);
      const saved = state.traffic.get(key) ?? 0;
      state.traffic.set(key, saved + u.down + u.up);
      const a = known.get(key) ?? { key, history: new Array(points).fill(0), idle: 0 };
      Object.assign(a, { name: u.app.name, publisher: u.app.publisher, system: u.app.kind === "system", pid: u.pid, down: (u.down * 8) / 1e6, up: (u.up * 8) / 1e6, connections: u.connections, total: state.traffic.get(key) });
      known.set(key, a);
    }
    for (const a of known.values()) {
      if (!seen.has(a.key)) Object.assign(a, { down: 0, up: 0, connections: 0 });
      a.history = [...a.history.slice(1), a.down + a.up];
      a.recent = a.history.slice(-10).reduce((sum, v) => sum + v, 0);
      a.idle = a.down + a.up > 0 ? 0 : a.idle + 1;
    }
    total.textContent = `Agora: ${decimal(down)} Mbps baixando e ${decimal(up)} Mbps enviando, com ${plural(usages.filter((u) => u.connections > 0 || u.down + u.up > 0).length, "programa conectado", "programas conectados")}.`;
    draw(perApp);
  });
  await attempt(() => call("traffic.start"));
  return () => {
    stop();
    call("traffic.stop").catch(() => {});
  };
}
