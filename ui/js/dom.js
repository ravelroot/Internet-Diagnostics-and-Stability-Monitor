const SVG = "http://www.w3.org/2000/svg";

function fill(node, props, children) {
  for (const [key, value] of Object.entries(props ?? {})) {
    if (value === undefined || value === null || value === false) continue;
    if (key.startsWith("on")) node.addEventListener(key.slice(2).toLowerCase(), value);
    else if (key === "style") for (const [name, v] of Object.entries(value)) node.style.setProperty(name, v);
    else if (["checked", "value", "disabled"].includes(key)) node[key] = value;
    else node.setAttribute(key, value === true ? "" : value);
  }
  node.append(...children.flat(3).filter((c) => c !== undefined && c !== null && c !== false).map((c) => (c instanceof Node ? c : String(c))));
  return node;
}

export const h = (tag, props, ...children) => fill(document.createElement(tag), props, children);
export const s = (tag, props, ...children) => fill(document.createElementNS(SVG, tag), props, children);

const shapes = {
  home: ["M3 9.5 10 4l7 5.5V16a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1z", "M8 17v-5h4v5"],
  speed: ["M3.5 14.5a7 7 0 1 1 13 0", "M10 11.5 13.5 7"],
  pulse: ["M2 10h4l2-4 4 8 2-4h4"],
  apps: ["M3.5 3.5h5v5h-5z", "M11.5 3.5h5v5h-5z", "M3.5 11.5h5v5h-5z", "M11.5 11.5h5v5h-5z"],
  fix: ["M12.8 3.6a4 4 0 0 0-4.9 5.1L3 13.6 6.4 17l4.9-4.9a4 4 0 0 0 5.1-4.9l-2.5 2.5-3-.8-.8-3z"],
  history: ["M10 5.5V10l3 2", "M3.2 8.2A7 7 0 1 1 3 11", "M3 4.5v4h4"],
  settings: ["M4 6h7", "M15 6h1", "M4 14h1", "M9 14h7", "M13 4v4", "M7 12v4"],
};

export const icon = (name, size = 20) =>
  s("svg", { width: size, height: size, viewBox: "0 0 20 20", fill: "none", stroke: "currentColor", "stroke-width": 1.5, "stroke-linecap": "round", "stroke-linejoin": "round", "aria-hidden": "true" },
    shapes[name].map((d) => s("path", { d })));

export const button = (text, onClick, kind = "", extra = {}) => h("button", { class: `btn ${kind}`, type: "button", onClick, ...extra }, text);

export const segments = (label, options, current, onPick) =>
  h("div", { class: "segments", role: "group", "aria-label": label },
    options.map(([value, text]) => h("button", { type: "button", "aria-pressed": String(value === current), onClick: () => onPick(value) }, text)));

const dialog = document.getElementById("dialog");

export function confirm({ title, text, action, danger }) {
  return new Promise((resolve) => {
    const close = (answer) => {
      dialog.close();
      resolve(answer);
    };
    dialog.oncancel = (event) => {
      event.preventDefault();
      close(false);
    };
    dialog.replaceChildren(
      h("h2", null, title),
      [text].flat().filter(Boolean).map((t) => h("p", { class: "muted" }, t)).reduce((box, p) => (box.append(p), box), h("div")),
      h("div", { class: "actions" }, button("Cancelar", () => close(false)), button(action, () => close(true), danger ? "danger" : "main")),
    );
    dialog.showModal();
  });
}

export function toast(text, actions = []) {
  const box = h("div", { class: "toast" }, h("span", null, text), actions.map(([label, run]) => h("button", { type: "button", onClick: run }, label)));
  document.getElementById("toasts").append(box);
  setTimeout(() => box.remove(), actions.length ? 12000 : 5000);
}

export async function attempt(work, busy) {
  if (busy) busy.disabled = true;
  try {
    return await work();
  } catch (error) {
    toast(error.message);
    return undefined;
  } finally {
    if (busy) busy.disabled = false;
  }
}

export async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    const field = h("textarea", { value: text, "aria-hidden": "true", style: { position: "fixed", opacity: 0 } });
    document.body.append(field);
    field.select();
    document.execCommand("copy");
    field.remove();
  }
  toast("Texto copiado.");
}
