import { attempt, button, h } from "../dom.js";
import { call } from "../bridge.js";
import { drum, drumCaption } from "../charts.js";
import { date, decimal, integer, labels, plural } from "../format.js";
import { state } from "../state.js";

export const elevationNotice = () =>
  !state.boot.elevated && h("div", { class: "notice" },
    h("p", null, "O Sismo está em modo limitado: não mostra quanto cada programa usa e não aplica todas as correções."),
    button("Reabrir como administrador", (event) => attempt(() => call("app.elevate"), event.currentTarget)));

export async function homeView(root, _params, go) {
  state.boot = { ...(await call("boot")) };
  const { adapter, last, speed } = state.boot;
  const test = speed?.[0];
  const report = state.live ? state.live.report : last ? await attempt(() => call("session.get", { id: last.id })) : null;
  const planned = state.live ? report.session.plannedSeconds : Math.max(60, report?.seconds ?? 3600);
  const blank = { trace: {}, session: { startedAt: new Date().toISOString() }, baseline: 0 };
  const fact = (title, value, unit, note) => h("div", null, h("div", { class: "muted" }, title), h("span", { class: "big" }, value, unit && h("small", null, unit)), h("p", { class: "muted note" }, note));

  root.replaceChildren(h("div", { class: "page" },
    h("div", { class: "head" }, h("div", null,
      h("h1", null, state.live ? "Diagnóstico em andamento" : report ? report.headline : "Como está a sua internet?"),
      h("p", null, state.live ? "Pode usar o computador normalmente enquanto o Sismo mede." : report ? `${date(last.startedAt)}. ${report.summary}` : "Faça um teste rápido ou deixe o Sismo observar a conexão por uma hora."))),
    elevationNotice(),
    h("div", { class: "box hero" },
      h("div", { class: "lid" },
        h("div", { class: "lid-head" }, h("span", null, state.live ? "Medindo agora" : report ? "Último diagnóstico" : "Aqui aparece o traço da sua conexão"),
          report && !state.live && button("Ver resultado", () => go("diagnosis", { report }), "small")),
        h("div", { style: { margin: "18px 0 14px" } }, drum(report ?? blank, planned, Boolean(state.live), 660)),
        h("p", { class: "muted note", style: { "margin-top": "auto" } }, drumCaption(planned))),
      h("div", { class: "stack" },
        h("div", null, h("h3", null, "Teste rápido"), h("p", { class: "muted" }, "Velocidade, ping e perda de pacotes em meio minuto."),
          h("div", { class: "stretch" }, button("Medir velocidade", () => go("speed", { run: true }), "", { disabled: Boolean(state.live) }))),
        h("div", null, h("h3", null, "Diagnóstico completo"), h("p", { class: "muted" }, "Observa a conexão por uma hora, anota cada instabilidade e mostra quem causou."),
          h("div", { class: "stretch" }, button(state.live ? "Acompanhar" : "Começar diagnóstico", () => go("diagnosis"), "main"))))),
    h("div", { class: "box cols", style: { "--n": 4 } },
      fact("Conexão", adapter ? labels.adapter[adapter.kind] ?? "Ativa" : "Sem rede", null, adapter?.wifi ? [adapter.wifi.band, adapter.wifi.signal && `sinal de ${adapter.wifi.signal}%`].filter(Boolean).join(", ") : adapter?.linkMbps ? `placa de ${integer(adapter.linkMbps)} Mbps` : "Confira o cabo ou o Wi-Fi"),
      fact("Download", test ? decimal(test.downMbps) : "–", test && "Mbps", test ? date(test.startedAt) : "ainda não medido"),
      fact("Upload", test ? decimal(test.upMbps) : "–", test && "Mbps", test ? `${test.server}, ${test.location}` : "ainda não medido"),
      fact("Instabilidades", last ? integer(last.incidents) : "–", null, last ? `${labels.grade[last.grade]}, nota ${last.score}` : plural(0, "diagnóstico", "diagnósticos"))),
  ));
}
