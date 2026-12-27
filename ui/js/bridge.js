const pending = new Map();
const listeners = new Map();
let next = 1;

window.sismoReceive = (message) => {
  if (message.event) {
    for (const listener of [...(listeners.get(message.event) ?? [])]) listener(message.data);
    return;
  }
  const waiting = pending.get(message.id);
  if (!waiting) return;
  pending.delete(message.id);
  if (message.error) waiting.reject(new Error(message.error));
  else waiting.resolve(message.data);
};

export function call(method, params = {}) {
  return new Promise((resolve, reject) => {
    const id = next++;
    pending.set(id, { resolve, reject });
    window.chrome.webview.postMessage(JSON.stringify({ id, method, params }));
  });
}

export function on(event, listener) {
  if (!listeners.has(event)) listeners.set(event, new Set());
  listeners.get(event).add(listener);
  return () => listeners.get(event).delete(listener);
}
