import { attempt, button, confirm, h, segments, toast } from "../dom.js";
import { call } from "../bridge.js";
import { state } from "../state.js";
import { applyTheme } from "../theme.js";

export async function settingsView(root) {
  const page = h("div", { class: "page" });
  root.replaceChildren(page);
  const save = async (change) => {
    const saved = await attempt(() => call("settings.save", { ...state.boot.settings, ...change }));
    if (saved) state.boot.settings = saved;
    applyTheme();
    draw();
  };
  const field = (title, note, control, id) => h("div", { class: "field" }, h("div", null, id ? h("label", { for: id }, h("h3", null, title)) : h("h3", null, title), h("p", { class: "muted" }, note)), control);
  const toggle = (id, value, change) => h("input", { id, class: "switch", type: "checkbox", role: "switch", checked: value, onChange: (event) => change(event.currentTarget.checked) });
  const speed = (id, value, key) => h("div", { class: "actions" }, h("input", { id, type: "number", min: 0, max: 100000, step: 1, value: value || "", placeholder: "não sei", onChange: (event) => save({ [key]: Math.max(0, Number(event.currentTarget.value) || 0) }) }), "Mbps");

  function draw() {
    const x = state.boot.settings;
    page.replaceChildren(
      h("div", { class: "head" }, h("h1", null, "Ajustes")),
      h("div", { class: "box" },
        field("Aparência", "O automático segue o Windows.", segments("Aparência", [["system", "Automática"], ["light", "Clara"], ["dark", "Escura"]], x.theme, (theme) => save({ theme }))),
        field("Como mostrar os resultados", "O modo técnico traz gráficos, percentis e tabelas.", segments("Resultados", [["simple", "Simples"], ["technical", "Técnico"]], x.view, (view) => save({ view })))),
      h("h2", null, "Seu plano de internet"),
      h("div", { class: "box" },
        field("Download contratado", "Está na conta da operadora. O Sismo compara com o que chega até você.", speed("down", x.planDown, "planDown"), "down"),
        field("Upload contratado", "Costuma ser menor que o download.", speed("up", x.planUp, "planUp"), "up")),
      h("h2", null, "Diagnóstico e privacidade"),
      h("div", { class: "box" },
        field("Medir a velocidade no meio do diagnóstico", "Desligue se a sua internet tem limite de dados.", toggle("mid", x.midTests, (midTests) => save({ midTests })), "mid"),
        field("Ocultar dados pessoais nos relatórios", "Tira o nome do Wi-Fi e os endereços da sua rede dos arquivos salvos.", toggle("redact", x.redactReports, (redactReports) => save({ redactReports })), "redact"),
        field("Guardar o histórico por", "O que passar disso é apagado quando o Sismo abre.", h("select", { id: "days", onChange: (event) => save({ retentionDays: Number(event.currentTarget.value) }) },
          [[30, "30 dias"], [90, "90 dias"], [180, "6 meses"], [365, "1 ano"]].map(([days, text]) => h("option", { value: days, selected: days === x.retentionDays }, text))), "days"),
        field("Apagar todo o histórico", "Remove diagnósticos e testes. As correções que ainda podem ser desfeitas ficam.", button("Apagar histórico", async () => {
          if (!(await confirm({ title: "Apagar todo o histórico?", text: "Não dá para recuperar depois.", action: "Apagar histórico", danger: true }))) return;
          if ((await attempt(() => call("data.clear"))) !== undefined) {
            state.speed = null;
            toast("Histórico apagado.");
          }
        }, "danger"))),
      h("p", { class: "muted note", style: { "margin-top": "18px" } }, `Sismo ${state.boot.version}. As medições ficam só neste computador. Os testes de velocidade usam servidores da Cloudflare ou, se eles falharem, do LibreSpeed.`),
    );
  }
  draw();
}
