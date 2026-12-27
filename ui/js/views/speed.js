import { attempt, button, h, segments } from "../dom.js";
import { call, on } from "../bridge.js";
import { area } from "../charts.js";
import { bytes, date, decimal, integer, labels } from "../format.js";
import { state } from "../state.js";
import { advices, usages } from "./result.js";
import { catalog } from "./fixes.js";

const phases = { server: "Procurando o servidor mais próximo", ping: "Medindo a resposta", download: "Baixando", upload: "Enviando", done: "Pronto" };
let mode = "multi";
let running = null;
let curve = null;
let address = "";

const fresh = () => ({ phase: "server", down: [], up: [], ping: 0, mbps: 0, about: {}, downMbps: null, upMbps: null });

on("speed.progress", (p) => {
  running ??= fresh();
  if (p.phase === "upload" && running.phase === "download") running.downMbps = running.mbps;
  Object.assign(running, { phase: p.phase, mbps: p.mbps, ping: p.ping || running.ping });
  if (p.server) running.about = p;
  if (p.phase === "download") running.down.push(p.mbps);
  if (p.phase === "upload") running.up.push(p.mbps);
});
for (const end of ["speed.done", "speed.error", "speed.canceled"]) {
  on(end, () => {
    curve = end === "speed.done" ? running?.down : null;
    address = end === "speed.done" ? running?.about.address : "";
    running = null;
  });
}

export async function speedView(root, params, go) {
  const page = h("div", { class: "page" });
  root.replaceChildren(page);
  let result = state.speed;
  let failure = "";
  const fixes = await catalog();

  const start = async () => {
    result = null;
    failure = "";
    running = fresh();
    draw();
    try {
      await call("speed.start", { mode });
    } catch (error) {
      running = null;
      failure = error.message;
      draw();
    }
  };

  const metric = (title, value, unit, note) => h("div", null, h("div", { class: "muted" }, title), h("span", { class: "big" }, value, value !== "–" && h("small", null, unit)), note && h("p", { class: "muted note" }, note));

  const lid = () => {
    if (running) {
      const up = running.phase === "upload";
      const values = up ? running.up : running.down;
      const waiting = running.phase === "server" || running.phase === "ping";
      return h("div", { class: "lid" },
        h("div", { class: "lid-head" }, h("span", null, phases[running.phase]), h("span", { class: "muted" }, [running.about.server, running.about.location].filter(Boolean).join(", "))),
        h("span", { class: "big huge", style: { "margin-top": "34px" } }, waiting ? (running.ping ? integer(running.ping) : "–") : decimal(running.mbps), h("small", null, waiting ? "ms" : "Mbps")),
        h("div", { class: "chart", style: { "margin-top": "auto", "padding-top": "24px" } }, area(values, 1)));
    }
    if (result) {
      const t = result.test;
      return h("div", { class: "lid" },
        h("div", { class: "lid-head" }, h("span", null, "Download"), h("span", { class: "muted" }, date(t.startedAt))),
        h("span", { class: "big huge", style: { "margin-top": "34px" } }, decimal(t.downMbps), h("small", null, "Mbps")),
        h("p", { class: "muted", style: { "margin-top": "14px" } }, result.planPct ? `${integer(result.planPct)}% do que você contratou.` : `Um filme em alta definição (4 GB) baixa em cerca de ${filmTime(t.downMbps)}.`),
        curve && result === state.speed && h("div", { class: "chart", style: { "margin-top": "auto", "padding-top": "20px" } }, area(curve, 1, "var(--lid-support)", 90)),
        h("p", { class: "muted note", style: { "margin-top": curve ? "14px" : "auto" } }, [`Servidor: ${t.server}, ${t.location}`, t.isp, `${bytes(t.bytesUsed)} usados no teste`].filter(Boolean).join(". ")));
    }
    return h("div", { class: "lid" },
      h("span", null, failure ? "O teste não terminou" : "Pronto para medir"),
      h("p", { class: failure ? "" : "muted", style: { "margin-top": "12px" } }, failure || "Pause downloads e vídeos em outros aparelhos para o resultado ficar mais fiel."),
      h("div", { class: "stretch" }, button("Medir velocidade", start, "main")));
  };

  function draw() {
    const t = result?.test;
    const live = running;
    page.replaceChildren(...[
      h("div", { class: "head" }, h("div", null, h("h1", null, "Teste rápido"), h("p", null, "Mede download, upload, tempo de resposta, oscilação e perda de pacotes.")),
        h("div", { class: "actions" },
          running ? button("Cancelar", () => attempt(() => call("speed.cancel"))) : [
            segments("Tipo de teste", [["multi", "Várias conexões"], ["single", "Uma conexão"]], mode, (v) => { mode = v; draw(); }),
            (result || failure) && button("Medir de novo", start, "main")])),
      h("div", { class: "box hero" }, lid(),
        h("div", { class: "stack" },
          metric("Upload", t ? decimal(t.upMbps) : live?.phase === "upload" ? decimal(live.mbps) : "–", "Mbps", "Envio de fotos, vídeos e a sua imagem nas chamadas"),
          metric("Resposta (ping)", t ? integer(t.pingMs) : live?.ping ? integer(live.ping) : "–", "ms", t ? `Com a conexão em uso: ${integer(Math.max(t.loadedDownMs, t.loadedUpMs))} ms` : "Quanto menor, melhor"),
          metric("Perda de pacotes", t ? `${decimal(t.lossPct)}%` : "–", "", t ? `Oscilação (jitter) de ${decimal(t.jitterMs)} ms` : "O ideal é zero"))),
      result && h("h2", null, "Para que ela serve agora"),
      result && usages(result.usages),
      result?.advice?.length > 0 && h("h2", null, "O que fazer"),
      result?.advice?.length > 0 && advices(result.advice, 0, fixes),
      result && technical(result),
      result && h("div", { class: "notice", style: { "margin-top": "14px" } }, h("p", null, "Este teste mostra só o momento atual. Para pegar quedas e oscilações, use o diagnóstico completo."), button("Começar diagnóstico", () => go("diagnosis"))),
    ].filter(Boolean));
  }

  const technical = ({ test: t, bloat }) => h("details", { class: "box", style: { "margin-top": "14px" } },
    h("summary", { style: { cursor: "pointer" } }, "Detalhes técnicos"),
    h("div", { class: "scroll selectable" }, h("table", null, h("tbody", null, [
      ["RTT ocioso (mediana)", `${decimal(t.pingMs)} ms`], ["RTT durante o download", `${decimal(t.loadedDownMs)} ms`], ["RTT durante o upload", `${decimal(t.loadedUpMs)} ms`],
      ["Bufferbloat", bloat || "sem dados"], ["Jitter", `${decimal(t.jitterMs)} ms`], ["Conexões TCP", t.mode === "single" ? "1" : "6"], ["Interface", labels.adapter[t.connection] ?? "não identificada"],
      ["Provedor do teste", t.provider === "cloudflare" ? "Cloudflare" : "LibreSpeed"], ["Operadora", t.isp || "não identificada"],
      ...(address && result === state.speed ? [["Seu endereço público (não fica guardado)", address]] : []),
    ].map(([name, value]) => h("tr", null, h("td", null, name), h("td", { class: "n" }, value)))))));

  const stops = [
    on("speed.progress", () => draw()),
    on("speed.canceled", () => draw()),
    on("speed.error", ({ message }) => { failure = message; draw(); }),
    on("speed.done", (r) => { result = r; state.speed = r; draw(); }),
  ];
  draw();
  if (params?.run && !running) start();
  if (params?.id) {
    result = await attempt(() => call("speed.get", { id: params.id }));
    draw();
  }
  return () => stops.forEach((stop) => stop());
}

function filmTime(mbps) {
  const seconds = (4e9 * 8) / (mbps * 1e6);
  if (seconds < 60) return `${integer(seconds)} segundos`;
  if (seconds < 5400) return `${integer(seconds / 60)} minutos`;
  return `${integer(seconds / 3600)} horas`;
}
