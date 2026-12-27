const whole = new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 0 });
const one = new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 1 });
const two = new Intl.NumberFormat("pt-BR", { maximumFractionDigits: 2 });
const day = new Intl.DateTimeFormat("pt-BR", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" });
const hour = new Intl.DateTimeFormat("pt-BR", { hour: "2-digit", minute: "2-digit" });
const exact = new Intl.DateTimeFormat("pt-BR", { hour: "2-digit", minute: "2-digit", second: "2-digit" });

export const integer = (v) => whole.format(v);
export const decimal = (v) => (Math.abs(v) >= 100 ? whole : Math.abs(v) < 1 ? two : one).format(v);
export const date = (v) => day.format(new Date(v)).replace(".", "").replace(",", " às");
export const time = (v) => hour.format(new Date(v));
export const clock = (v) => exact.format(new Date(v));
export const plural = (n, single, many) => `${integer(n)} ${n === 1 ? single : many}`;

export function bytes(n) {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  while (n >= 1000 && i < units.length - 1) {
    n /= 1000;
    i++;
  }
  return `${i ? decimal(n) : integer(n)} ${units[i]}`;
}

export function duration(seconds) {
  const h = Math.floor(seconds / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  const s = Math.round(seconds % 60);
  const parts = [];
  if (h) parts.push(`${h} h`);
  if (m) parts.push(`${m} min`);
  if ((s && !h) || !parts.length) parts.push(`${s} s`);
  return parts.join(" ");
}

export const countdown = (seconds) => {
  const pad = (v) => String(v).padStart(2, "0");
  const h = Math.floor(seconds / 3600);
  return `${h ? `${h}:` : ""}${pad(Math.floor((seconds % 3600) / 60))}:${pad(seconds % 60)}`;
};

export const labels = {
  grade: { stable: "Estável", good: "Boa, com pequenos tremores", unstable: "Instável", bad: "Muito instável" },
  gradeLevel: { stable: "good", good: "good", unstable: "fair", bad: "bad" },
  level: { good: "Funciona bem", fair: "Pode falhar", bad: "Vai falhar" },
  origin: { local: "Dentro da sua casa", congestion: "Conexão cheia", isp: "Operadora", route: "Depois da operadora", dns: "Serviço de nomes (DNS)", unknown: "Não identificada" },
  verdict: { culprit: "Causou instabilidade", suspect: "Pode estar atrapalhando", heavy: "Usa bastante, sem atrapalhar", clear: "Não atrapalhou" },
  verdictLevel: { culprit: "bad", suspect: "fair", heavy: "good", clear: "good" },
  adapter: { ethernet: "Cabo", wifi: "Wi-Fi", mobile: "Rede móvel", vpn: "VPN", other: "Outra" },
  status: { completed: "Concluído", stopped: "Encerrado antes", interrupted: "Interrompido", running: "Em andamento" },
  outcome: { done: "Aplicada", failed: "Não funcionou", restart: "Falta reiniciar", running: "Aplicando" },
};
