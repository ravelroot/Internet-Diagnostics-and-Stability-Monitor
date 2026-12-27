import { attempt, button, confirm, h, segments } from "../dom.js";
import { call, on } from "../bridge.js";
import { countdown, decimal, duration, integer, labels, plural } from "../format.js";
import { state } from "../state.js";
import { elevationNotice } from "./home.js";
import { catalog } from "./fixes.js";
import { eventList, lidWithDrum, resultPage } from "./result.js";

const lengths = [[900, "15 min"], [1800, "30 min"], [3600, "1 hora"], [10800, "3 horas"]];
let chosen = 3600;

export async function diagnosisView(root, params, go) {
  const fixes = await catalog();
  const show = (report) => root.replaceChildren(resultPage(report, { catalog: fixes, back: params?.from ? () => go(params.from) : null, onDeleted: () => go("history") }));
  if (params?.report) {
    show(params.report);
    return null;
  }
  if (params?.id) {
    const report = await attempt(() => call("session.get", { id: params.id }));
    if (report) show(report);
    else go("history");
    return null;
  }

  const setup = () => {
    const page = h("div", { class: "page" });
    const step = (title, text) => h("div", null, h("h3", null, title), h("p", { class: "muted" }, text));
    const draw = () => page.replaceChildren(...[
      h("div", { class: "head" }, h("div", null, h("h1", null, "Diagnóstico completo"), h("p", null, "O Sismo fica de olho na conexão e registra cada queda, oscilação e lentidão. Rode no horário em que o problema costuma aparecer."))),
      elevationNotice(),
      h("div", { class: "box" }, h("div", { class: "field" },
        h("div", null, h("h3", null, "Por quanto tempo?"), h("p", { class: "muted" }, "Uma hora costuma bastar. Problemas que aparecem de vez em quando pedem três.")),
        h("div", { class: "actions" }, segments("Duração", lengths, chosen, (v) => { chosen = v; draw(); }), button("Começar agora", begin, "main")))),
      h("div", { class: "box cols", style: { "--n": 3 } },
        step("Separa onde falha", "Testa a cada segundo o roteador, a operadora e a internet para saber de quem é o problema."),
        step("Vê quem usa a internet", "Mede cada programa e serviço do Windows e compara com as instabilidades."),
        step("Mede a velocidade", state.boot.settings.midTests && chosen >= 1500 ? "Faz quatro testes curtos ao longo da medição. Eles usam dados da sua internet." : "Faz um teste curto no começo e outro no fim.")),
      h("p", { class: "muted", style: { "margin-top": "18px" } }, "Pode usar o computador normalmente. O Sismo impede que ele durma durante a medição, mas a tampa do notebook precisa ficar aberta."),
    ].filter(Boolean));
    draw();
    root.replaceChildren(page);
  };

  const begin = async (event) => {
    const source = event.currentTarget;
    source.replaceChildren(h("span", { class: "spin" }), "Preparando");
    const session = await attempt(() => call("session.start", { seconds: chosen }), source);
    if (!session) return setup();
    waiting(session);
  };

  const waiting = (session) => root.replaceChildren(h("div", { class: "page" }, h("div", { class: "head" }, h("div", null, h("h1", null, "Começando a medir"), h("p", null, `O diagnóstico vai durar ${duration(session.plannedSeconds)}.`)))));

  const live = ({ report, remaining, testing }) => {
    const planned = report.session.plannedSeconds;
    const stat = (title, value, unit, note) => h("div", null, h("div", { class: "muted" }, title), h("span", { class: "big" }, value, unit && h("small", null, unit)), h("p", { class: "muted note" }, note));
    const top = report.apps?.filter((a) => a.down + a.up > 0)[0];
    const count = report.incidents?.length ?? 0;
    const latest = (report.trace.latency ?? []).filter((v) => v !== null).at(-1);
    const scroll = root.scrollTop;
    root.replaceChildren(h("div", { class: "page" },
      h("div", { class: "head" },
        h("div", null, h("h1", null, count ? plural(count, "instabilidade até agora", "instabilidades até agora") : "Tudo estável até agora"), h("p", null, testing ? "Medindo a velocidade neste momento." : "Pode usar o computador normalmente.")),
        h("div", { class: "actions" }, button("Encerrar agora", async (event) => {
          const source = event.currentTarget;
          if (await confirm({ title: "Encerrar o diagnóstico?", text: "O resultado sai com o que já foi medido.", action: "Encerrar" })) await attempt(() => call("session.stop"), source);
        }))),
      h("div", { class: "box" }, lidWithDrum(report, planned, true, h("div", { class: "lid-head" }, h("span", null, `Faltam ${countdown(remaining)}`), h("span", { class: "muted" }, report.session.isp || labels.adapter[report.session.adapter.kind] || "")))),
      h("div", { class: "box cols", style: { "--n": 4 } },
        stat("Resposta agora", latest === undefined ? "–" : integer(latest), "ms", `normal: ${integer(report.baseline)} ms`),
        stat("Perda de pacotes", `${decimal(report.latency.lossPct)}%`, null, "desde o começo"),
        stat("Tempo instável", duration(report.badSeconds), null, `de ${duration(report.seconds)} medidos`),
        stat("Quem mais usa", top ? top.app.name : "–", null, top ? `${integer(top.sharePct)}% do tráfego` : report.session.perApp ? "nenhum programa ativo" : "só no modo administrador")),
      h("h2", null, "O que aconteceu"),
      eventList([...(report.incidents ?? [])].reverse())));
    root.scrollTop = scroll;
  };

  const stops = [on("session.live", live), on("session.done", show)];
  if (state.live) live(state.live);
  else setup();
  return () => stops.forEach((stop) => stop());
}
