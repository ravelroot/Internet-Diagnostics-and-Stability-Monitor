import { attempt, button, h, icon, toast } from "./dom.js";
import { call, on } from "./bridge.js";
import { countdown, integer, labels } from "./format.js";
import { state } from "./state.js";
import { applyTheme } from "./theme.js";
import { homeView } from "./views/home.js";
import { speedView } from "./views/speed.js";
import { diagnosisView } from "./views/diagnosis.js";
import { programsView } from "./views/programs.js";
import { fixesView } from "./views/fixes.js";
import { historyView } from "./views/history.js";
import { settingsView } from "./views/settings.js";

const pages = [
  ["home", "Início", "home", homeView],
  ["speed", "Teste rápido", "speed", speedView],
  ["diagnosis", "Diagnóstico", "pulse", diagnosisView],
  ["programs", "Programas", "apps", programsView],
  ["fixes", "Soluções", "fix", fixesView],
  ["history", "Histórico", "history", historyView],
  ["settings", "Ajustes", "settings", settingsView],
];

const view = document.getElementById("view");
let current = "";
let leave = null;

async function go(name, params) {
  leave?.();
  leave = null;
  current = name;
  drawMenu();
  view.scrollTop = 0;
  const page = pages.find(([id]) => id === name);
  const cleanup = await page[3](view, params, go);
  if (current === name) leave = cleanup ?? null;
  else cleanup?.();
  view.focus({ preventScroll: true });
}

function drawMenu() {
  document.getElementById("menu").replaceChildren(...pages.map(([id, title, shape]) =>
    h("button", { class: "item", type: "button", "aria-current": id === current ? "page" : null, onClick: () => go(id) },
      icon(shape), title, id === "diagnosis" && state.live && h("span", { class: "dot live pen", title: "Em andamento" }))));
}

function drawStatus() {
  const { adapter, version, elevated } = state.boot;
  const signal = adapter?.wifi?.signal ? `, sinal de ${integer(adapter.wifi.signal)}%` : "";
  document.getElementById("status").replaceChildren(
    state.live ? h("p", null, `Medindo, faltam ${countdown(state.live.remaining)}`) : h("p", null, adapter ? `${labels.adapter[adapter.kind] ?? "Conectado"}${signal}` : "Sem conexão"),
    h("p", null, `Versão ${version}${elevated ? "" : ", modo limitado"}`),
  );
}

on("session.live", (live) => {
  const started = !state.live;
  state.live = live;
  drawStatus();
  if (started) drawMenu();
});

on("session.done", (report) => {
  state.live = null;
  state.boot.last = report.session;
  drawStatus();
  drawMenu();
  if (current !== "diagnosis") toast("O diagnóstico terminou.", [["Ver resultado", () => go("diagnosis", { report })]]);
});

document.addEventListener("contextmenu", (event) => event.preventDefault());
matchMedia("(prefers-color-scheme: dark)").addEventListener("change", applyTheme);

async function start() {
  const boot = await attempt(() => call("boot"));
  if (!boot) {
    view.replaceChildren(h("div", { class: "page" }, h("h1", null, "O Sismo não conseguiu abrir"), h("p", null, "Feche e abra o programa de novo."), button("Tentar de novo", start, "main")));
    return;
  }
  state.boot = boot;
  state.live = boot.live;
  applyTheme();
  drawStatus();
  await go("home");
}

start();
