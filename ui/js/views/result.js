import { attempt, button, confirm, copy, h, segments, toast } from "../dom.js";
import { call } from "../bridge.js";
import { drum, drumCaption, legend, lineChart } from "../charts.js";
import { bytes, clock, decimal, duration, integer, labels, plural } from "../format.js";
import { state } from "../state.js";
import { applyFix } from "./fixes.js";

export const usages = (items) =>
  h("div", { class: "box cols", style: { "--n": items.length } },
    items.map((u) => h("div", null, h("h3", null, u.title), h("p", { class: `level ${u.level}` }, h("span", { class: `dot ${u.level}` }), labels.level[u.level]), h("p", { class: "muted note" }, u.reason))));

export const advices = (items, sessionId, catalog) =>
  h("div", { class: "box" },
    items.map((a) => {
      const fix = catalog?.find((r) => r.id === a.remedyId);
      return h("div", { class: "advice" },
        h("div", null, h("h3", null, a.title), h("p", { class: "muted" }, a.why), h("ul", null, a.steps.map((step) => h("li", null, step)))),
        fix && button("Corrigir agora", (event) => applyFix(fix, { sessionId, source: event.currentTarget }), "main"));
    }));

export async function setView(view) {
  state.boot.settings = await call("settings.save", { ...state.boot.settings, view });
}

const stat = (title, value, unit, note, level) =>
  h("div", null, h("div", { class: "muted" }, title), h("span", { class: `big ${level ?? ""}` }, value, unit && h("small", null, unit)), note && h("p", { class: "muted note" }, note));

export function lidWithDrum(report, planned, live, header) {
  return h("div", { class: "lid" }, header, h("div", { style: { margin: "18px 0 14px" } }, drum(report, planned, live)), h("p", { class: "muted note", style: { "margin-top": "auto" } }, drumCaption(planned)));
}

export function summaryStrip(report) {
  const speed = report.speed.tests > 0;
  return h("div", { class: "box cols", style: { "--n": speed ? 5 : 4 } },
    stat("Nota da conexão", integer(report.score), "de 100", labels.grade[report.grade], labels.gradeLevel[report.grade]),
    stat("Instabilidades", integer(report.incidents?.length ?? 0), null, `${duration(report.badSeconds)} no total`),
    stat("Perda de pacotes", `${decimal(report.latency.lossPct)}%`, null, "dados que não chegaram"),
    stat("Resposta (ping)", integer(report.latency.median), "ms", `pior momento: ${integer(report.latency.max)} ms`),
    speed && stat("Velocidade média", integer(report.speed.downAvg), "Mbps", `${integer(report.speed.upAvg)} Mbps de envio`));
}

export function eventList(incidents) {
  if (!incidents?.length) return h("div", { class: "box" }, h("div", null, h("p", null, "Nenhuma instabilidade até aqui.")));
  return h("div", { class: "box rows" },
    incidents.map((i) => h("div", { class: "event" },
      h("div", null, h("time", null, clock(i.startedAt)), h("p", { class: "muted note" }, duration(i.seconds))),
      h("div", null, h("h3", null, i.title), h("p", { class: "muted" }, i.explanation)),
      h("div", { class: "muted" }, labels.origin[i.origin]))));
}

function appList(report) {
  const items = report.apps?.filter((a) => a.down + a.up > 0) ?? [];
  if (!items.length) {
    return h("div", { class: "box" }, h("div", null, h("p", { class: "muted" }, report.session.perApp ? "Nenhum programa usou a internet durante a medição." : "O consumo por programa só aparece quando o Sismo é aberto como administrador.")));
  }
  const rows = items.map((a) => h("div", { class: "app-row" },
    h("div", null, h("h3", null, a.app.name), h("p", { class: "muted note" }, a.app.kind === "system" ? "Parte do Windows" : a.app.publisher || "Fabricante não informado")),
    h("div", null, h("div", { class: "note" }, `${bytes(a.down)} recebidos, ${bytes(a.up)} enviados`), h("div", { class: "bar" }, h("i", { style: { width: `${Math.max(0.5, a.sharePct)}%` } }))),
    h("div", null, h("p", { class: `level ${labels.verdictLevel[a.verdict]}` }, h("span", { class: `dot ${labels.verdictLevel[a.verdict]}` }), labels.verdict[a.verdict]), h("p", { class: "muted note" }, a.explanation))));
  const visible = 6;
  const list = h("div", { class: "box rows" }, rows.slice(0, visible));
  if (rows.length > visible) {
    const more = h("div", null, button(`Mostrar mais ${plural(rows.length - visible, "programa", "programas")}`, () => more.replaceWith(...rows.slice(visible)), "small"));
    list.append(more);
  }
  return list;
}

const table = (columns, rows) =>
  h("div", { class: "box" }, h("div", { class: "scroll selectable" }, h("table", null,
    h("thead", null, h("tr", null, columns.map(([title, numeric]) => h("th", { class: numeric ? "n" : "" }, title)))),
    h("tbody", null, rows.map((row) => h("tr", null, row.map((cell, i) => h("td", { class: columns[i][1] ? "n" : "" }, cell))))))));

const ms = (v) => decimal(v);

function technical(report) {
  const { trace } = report;
  const start = new Date(report.session.startedAt).getTime();
  const step = trace.stepSeconds;
  const bands = report.incidents ?? [];
  const latency = [{ name: "Internet", values: trace.latency ?? [], color: "var(--ink)" }];
  if (trace.gateway?.some((v) => v !== null)) latency.push({ name: "Roteador", values: trace.gateway, color: "var(--second)" });
  const traffic = [{ name: "Download", values: trace.down ?? [], color: "var(--ink)" }, { name: "Upload", values: trace.up ?? [], color: "var(--second)" }];
  const chart = (title, note, series, options) => h("div", null, h("div", { class: "chart-head" }, h("div", null, h("h3", null, title), h("p", { class: "muted note" }, note)), legend(series)), lineChart({ series, start, step, bands, ...options }));
  const adapter = report.session.adapter;
  const wifi = adapter.wifi;
  const enough = trace.latency?.length > 1;
  return [
    enough && h("div", { class: "box" },
      chart("Latência (RTT)", `Maior valor a cada ${duration(step)}. Faixas avermelhadas são instabilidades.`, latency, { unit: "ms", threshold: { value: report.threshold, text: `limite ${integer(report.threshold)} ms` }, ceiling: Math.max(report.threshold * 1.5, report.latency.p99 * 1.6) }),
      chart("Uso da conexão", `Média a cada ${duration(step)}, sem contar os testes do Sismo.`, traffic, { unit: "Mbps", height: 180 }),
      trace.loss?.some((v) => v > 0) && chart("Perda de pacotes", "Sondas ICMP sem resposta.", [{ name: "Perda", values: trace.loss, color: "var(--bad)" }], { unit: "%", height: 140 })),
    h("h2", null, "Destinos medidos"),
    table([["Destino"], ["Endereço"], ["Enviados", 1], ["Perda", 1], ["Mín.", 1], ["Média", 1], ["Mediana", 1], ["p95", 1], ["p99", 1], ["Máx.", 1], ["Jitter", 1]],
      report.targets.map((t) => (t.responsive
        ? [t.target.label, t.target.address, integer(t.sent), `${decimal(t.lossPct)}%`, ms(t.min), ms(t.avg), ms(t.median), ms(t.p95), ms(t.p99), ms(t.max), ms(t.jitter)]
        : [t.target.label, t.target.address, integer(t.sent), "não responde", "", "", "", "", "", "", ""]))),
    h("div", { class: "box cols", style: { "--n": 4 } },
      stat("Disponibilidade", `${decimal(report.availabilityPct)}%`, null, `${duration(report.outageSeconds)} fora do ar`),
      stat("Qualidade de voz (MOS)", decimal(report.mos), null, "estimativa, de 1 a 4,5"),
      stat("DNS", integer(report.dns.median), "ms", `p95 de ${integer(report.dns.p95)} ms, ${decimal(report.dns.failedPct)}% de falhas em ${integer(report.dns.queries)}`),
      stat("Bufferbloat", report.speed.bloatGrade || "sem dados", null, report.speed.bloatGrade && `${integer(report.speed.idleMs)} ms parada, ${integer(report.speed.loadedMs)} ms em uso`)),
    report.speedTests?.length > 0 && [h("h2", null, "Testes de velocidade"),
      table([["Horário"], ["Servidor"], ["Download", 1], ["Upload", 1], ["Ping", 1], ["Ping baixando", 1], ["Ping enviando", 1], ["Perda", 1], ["Dados", 1]],
        report.speedTests.map((t) => [clock(t.startedAt), `${t.server}, ${t.location}`, `${decimal(t.downMbps)} Mbps`, `${decimal(t.upMbps)} Mbps`, `${ms(t.pingMs)} ms`, `${ms(t.loadedDownMs)} ms`, `${ms(t.loadedUpMs)} ms`, `${decimal(t.lossPct)}%`, bytes(t.bytesUsed)]))],
    bands.length > 0 && [h("h2", null, "Instabilidades"),
      table([["Início"], ["Duração", 1], ["Tipo"], ["Origem"], ["Pico", 1], ["Perda", 1], ["Conexão em uso", 1], ["Programa"]],
        bands.map((i) => [clock(i.startedAt), duration(i.seconds), i.title, labels.origin[i.origin], i.peakMs ? `${integer(i.peakMs)} ms` : "", `${decimal(i.lossPct)}%`, `${integer(i.linkUsagePct)}%`, i.appName ? `${i.appName} (${integer(i.appSharePct)}%)` : ""]))],
    report.apps?.length > 0 && [h("h2", null, "Programas"),
      table([["Programa"], ["Recebido", 1], ["Enviado", 1], ["Rede local", 1], ["Pico", 1], ["Tempo ativo", 1], ["Retransmissões TCP", 1], ["RTT ativo", 1], ["RTT ocioso", 1], ["Avaliação"]],
        report.apps.map((a) => [h("span", null, a.app.name, h("span", { class: "muted note path" }, a.app.path || a.app.key)), bytes(a.down), bytes(a.up), bytes(a.local), `${decimal(a.peakMbps)} Mbps`, duration(a.activeSeconds), integer(a.retransmits), a.activeSeconds ? `${ms(a.latencyActive)} ms` : "", `${ms(a.latencyInactive)} ms`, labels.verdict[a.verdict]]))],
    h("h2", null, "Equipamento"),
    table([["Item"], ["Valor"]], [
      ["Placa", adapter.description || adapter.name], ["Tipo", labels.adapter[adapter.kind] ?? "Outra"], ["Velocidade do enlace", adapter.linkMbps ? `${integer(adapter.linkMbps)} Mbps` : "não informada"],
      ["Endereço e roteador", `${adapter.address || "sem IPv4"}, ${adapter.gateway || "sem roteador"}`], ["Servidores DNS", adapter.dns?.join(", ") || "não informados"], ["Operadora", report.session.isp || "não identificada"],
      ...(wifi ? [["Wi-Fi", [wifi.ssid, wifi.standard, wifi.band, wifi.channel && `canal ${wifi.channel}`, `sinal de ${wifi.signal}%`].filter(Boolean).join(", ")]] : []),
      ["Referência e limite", `${ms(report.baseline)} ms de RTT típico, instabilidade a partir de ${ms(report.threshold)} ms`],
    ]),
  ];
}

function simple(report, catalog) {
  return [
    h("h2", null, "Para que ela serve hoje"),
    usages(report.usages),
    h("h2", null, "O que fazer"),
    advices(report.advice, report.session.id, catalog),
    h("h2", null, "Quem usou a internet"),
    appList(report),
    h("h2", null, "O que aconteceu"),
    eventList(report.incidents),
    (report.incidents ?? []).some((i) => i.origin === "isp") && [h("h2", null, "Texto pronto para a operadora"),
      h("div", { class: "box" }, h("div", null, h("p", { class: "copy" }, report.ispText), h("div", { class: "stretch" }, button("Copiar texto", () => copy(report.ispText)))))],
  ];
}

const save = (report, format) => async (event) => {
  const file = await attempt(() => call("report.export", { id: report.session.id, format }), event.currentTarget);
  if (file) toast(`Salvo em Documentos, na pasta Sismo.`, [["Abrir", () => attempt(() => call("report.open", { path: file.path }))], ["Ver na pasta", () => attempt(() => call("report.reveal", { path: file.path }))]]);
};

export function resultPage(report, { catalog, back, onDeleted }) {
  const page = h("div", { class: "page" });
  const draw = () => {
    const view = state.boot.settings.view;
    page.replaceChildren(
      h("div", { class: "head" },
        h("div", null, h("h1", null, report.headline), h("p", null, report.summary)),
        h("div", { class: "actions" }, segments("Modo de exibição", [["simple", "Simples"], ["technical", "Técnico"]], view, async (v) => {
          await attempt(() => setView(v));
          draw();
        }))),
      h("div", { class: "box" }, lidWithDrum(report, Math.max(report.seconds, 60), false,
        h("div", { class: "lid-head" }, h("span", null, `${labels.adapter[report.session.adapter.kind] ?? "Conexão"}${report.session.isp ? `, ${report.session.isp}` : ""}`), h("span", { class: "muted" }, `${new Date(report.session.startedAt).toLocaleDateString("pt-BR")}, ${duration(report.seconds)} de medição`)))),
      summaryStrip(report),
      ...[view === "technical" ? technical(report) : simple(report, catalog)].flat(3).filter(Boolean),
      h("h2", null, "Guardar ou enviar"),
      h("div", { class: "box" }, h("div", null, h("p", { class: "muted" }, state.boot.settings.redactReports ? "Os arquivos saem sem o nome do Wi-Fi e com os endereços da sua rede ocultos." : "Os arquivos incluem o nome do Wi-Fi e os endereços da sua rede."),
        h("div", { class: "stretch" }, button("Salvar PDF", save(report, "pdf"), "main"), button("Salvar página", save(report, "html")), button("Salvar planilha", save(report, "csv")),
          h("span", { style: { "margin-left": "auto" } }), back && button("Voltar", back), button("Excluir", async () => {
            if (!(await confirm({ title: "Excluir este diagnóstico?", text: "As medições somem do histórico. Os arquivos que você já salvou continuam no computador.", action: "Excluir", danger: true }))) return;
            if ((await attempt(() => call("session.delete", { id: report.session.id }))) !== undefined) onDeleted?.();
          }, "danger")))),
    );
  };
  draw();
  return page;
}
