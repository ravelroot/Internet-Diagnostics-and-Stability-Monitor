import { attempt, button, confirm, h, toast } from "../dom.js";
import { call } from "../bridge.js";
import { date, integer, labels } from "../format.js";
import { state } from "../state.js";

let catalogCache = null;

export async function catalog() {
  catalogCache ??= (await call("remedy.list")).catalog;
  return catalogCache;
}

const effects = {
  none: "A internet continua funcionando durante a correção.",
  blink: "A internet cai por alguns segundos e volta sozinha.",
  restart: "Só termina depois de reiniciar o computador.",
};

export async function applyFix(fix, { sessionId = 0, pid = 0, process = "", source, title } = {}) {
  if (fix.admin && !state.boot.elevated) {
    if (await confirm({ title: "O Sismo precisa de permissão", text: "Essa correção muda uma configuração do Windows. O Sismo vai fechar e abrir de novo como administrador.", action: "Reabrir como administrador" })) await attempt(() => call("app.elevate"));
    return null;
  }
  if (!(await confirm({ title: title ?? `${fix.title}?`, text: [fix.what, fix.caution, effects[fix.effect]], action: fix.id === "close-app" ? "Fechar programa" : "Corrigir agora" }))) return null;
  const label = source?.textContent;
  if (source) source.replaceChildren(h("span", { class: "spin" }), "Corrigindo");
  const run = await attempt(() => call("remedy.run", { id: fix.id, sessionId, pid, process }), source);
  if (source) source.replaceChildren(label);
  if (run) toast(run.message);
  return run;
}

export async function fixesView(root) {
  const page = h("div", { class: "page" });
  root.replaceChildren(page);
  const draw = async () => {
    const data = await attempt(() => call("remedy.list"));
    if (!data) return;
    const names = Object.fromEntries(data.catalog.map((r) => [r.id, r.title]));
    page.replaceChildren(...[
      h("div", { class: "head" }, h("div", null, h("h1", null, "Soluções"), h("p", null, "Correções que o Sismo faz por você. Antes e depois de cada uma, ele mede a conexão para mostrar se adiantou."))),
      h("div", { class: "box rows" }, data.catalog.filter((r) => r.id !== "close-app").map((r) =>
        h("div", { class: "advice" },
          h("div", null, h("h3", null, r.title), h("p", null, r.what), h("p", { class: "muted note" }, `Use quando: ${r.when.charAt(0).toLowerCase()}${r.when.slice(1)}${r.undoable ? " Dá para desfazer." : ""}`)),
          button("Corrigir agora", async (event) => {
            if (await applyFix(r, { source: event.currentTarget })) draw();
          })))),
      data.runs.length > 0 && h("h2", null, "O que já foi feito"),
      data.runs.length > 0 && h("div", { class: "box rows" }, data.runs.map((r) =>
        h("div", { class: "advice" },
          h("div", null, h("h3", null, names[r.remedyId] ?? r.remedyId),
            h("p", { class: "muted" }, r.message || labels.outcome[r.outcome]),
            h("p", { class: "muted note" }, `${date(r.startedAt)}${r.outcome === "done" && r.beforeMs && r.afterMs ? `, resposta de ${integer(r.beforeMs)} ms antes e ${integer(r.afterMs)} ms depois` : ""}${new Date(r.undoneAt).getFullYear() > 1 ? ", desfeita" : ""}`)),
          r.undoable && button("Desfazer", async (event) => {
            const undone = await attempt(() => call("remedy.undo", { id: r.id }), event.currentTarget);
            if (!undone) return;
            toast("Desfeita. O ajuste voltou a ser como era.");
            draw();
          })))),
    ].filter(Boolean));
  };
  await draw();
}
