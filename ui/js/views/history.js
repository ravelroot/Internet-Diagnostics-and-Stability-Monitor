import { attempt, button, h } from "../dom.js";
import { call } from "../bridge.js";
import { bars } from "../charts.js";
import { date, decimal, duration, integer, labels, plural } from "../format.js";

export async function historyView(root, _params, go) {
  const [sessions, speeds] = await Promise.all([attempt(() => call("session.list")), attempt(() => call("speed.list"))]);
  const page = h("div", { class: "page" });
  root.replaceChildren(page);
  const more = (list, method, draw) => list.length > 0 && list.length % 50 === 0 && button("Carregar mais antigos", async (event) => {
    const next = await attempt(() => call(method, { offset: list.length }), event.currentTarget);
    if (next) {
      list.push(...next);
      draw();
    }
  }, "small");

  const draw = () => page.replaceChildren(...[
    h("div", { class: "head" }, h("div", null, h("h1", null, "Histórico"), h("p", null, "Compare os dias e veja se a internet melhorou."))),
    h("h2", { style: { "margin-top": 0 } }, "Diagnósticos"),
    sessions?.length ? h("div", { class: "box rows" }, sessions.map((x) => h("div", { class: "event", style: { "grid-template-columns": "170px 1fr auto", "align-items": "center" } },
      h("div", null, date(x.startedAt), h("p", { class: "muted note" }, `${duration(x.elapsedSeconds)}${x.status === "completed" ? "" : `, ${labels.status[x.status].toLowerCase()}`}`)),
      h("div", null, h("p", { class: `level ${labels.gradeLevel[x.grade]}` }, h("span", { class: `dot ${labels.gradeLevel[x.grade]}` }), `${labels.grade[x.grade] ?? "Sem dados"}, nota ${x.score}`), h("p", { class: "muted note" }, `${plural(x.incidents, "instabilidade", "instabilidades")}${x.isp ? `, ${x.isp}` : ""}`)),
      button("Ver resultado", () => go("diagnosis", { id: x.id, from: "history" }), "small"))))
      : h("div", { class: "box" }, h("div", { class: "empty" }, h("h3", null, "Nenhum diagnóstico ainda"), h("p", { class: "muted", style: { margin: "4px 0 14px" } }, "Deixe o Sismo observar a sua internet por uma hora."), button("Começar diagnóstico", () => go("diagnosis"), "main"))),
    more(sessions ?? [], "session.list", draw),
    h("h2", null, "Testes de velocidade"),
    speeds?.length > 1 && h("div", { class: "box" }, h("div", null, h("h3", null, "Download, do mais antigo ao mais recente (Mbps)"), h("div", { style: { "margin-top": "14px" } }, bars(speeds.slice(0, 24).reverse().map((t) => ({ value: t.downMbps, label: date(t.startedAt) })), { unit: "Mbps" })))),
    speeds?.length ? h("div", { class: "box" }, h("div", { class: "scroll" }, h("table", null,
      h("thead", null, h("tr", null, ["Quando", "Servidor"].map((t) => h("th", null, t)), ["Download", "Upload", "Ping", "Perda"].map((t) => h("th", { class: "n" }, t)), h("th", null, h("span", { class: "sr" }, "Ações")))),
      h("tbody", null, speeds.map((t) => h("tr", null,
        h("td", null, date(t.startedAt), t.sessionId > 0 && h("span", { class: "muted note" }, "durante um diagnóstico")), h("td", null, `${t.server}, ${t.location}`),
        h("td", { class: "n" }, `${decimal(t.downMbps)} Mbps`), h("td", { class: "n" }, `${decimal(t.upMbps)} Mbps`), h("td", { class: "n" }, `${integer(t.pingMs)} ms`), h("td", { class: "n" }, `${decimal(t.lossPct)}%`),
        h("td", { class: "n" }, button("Abrir", () => go("speed", { id: t.id }), "small"))))))))
      : h("div", { class: "box" }, h("div", { class: "empty" }, h("h3", null, "Nenhum teste ainda"), h("p", { class: "muted", style: { margin: "4px 0 14px" } }, "O teste rápido leva meio minuto."), button("Medir velocidade", () => go("speed", { run: true })))),
    more(speeds ?? [], "speed.list", draw),
  ].filter(Boolean));
  draw();
}
