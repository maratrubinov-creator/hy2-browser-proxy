import { decide } from './lib/rules.js';
import { parseLink } from './lib/parse.js';

const HOST = 'hy2host';
const CALL_TIMEOUT_MS = 10_000;

const DEFAULTS = {
  enabled: false, // user wants the proxy on
  activeId: null,
  mode: 'all', // "all" | "rules"
  rules: [],
  fallback: 'direct', // action for hosts matching no rule in "rules" mode
  failClosed: true, // enabled but core down => requests fail instead of leaking
};

// A SOCKS endpoint nobody listens on: used to fail closed.
const BLACKHOLE = { type: 'socks', host: '127.0.0.1', port: 1, proxyDNS: true };

let profiles = [];
let settings = { ...DEFAULTS };

let hostPort = null; // runtime.Port to the native host
let listen = null; // {host, port, username, password} while the core runs
let status = 'stopped'; // stopped | starting | running | error
let lastError = null;

let seq = 0;
const pending = new Map();

// ---------- storage ----------

function persist() {
  return browser.storage.local.set({ profiles, settings });
}

// ---------- native host ----------

function ensureHostPort() {
  if (hostPort) return hostPort;
  const p = browser.runtime.connectNative(HOST);
  p.onMessage.addListener(onHostMessage);
  p.onDisconnect.addListener((port) => {
    const msg = port.error ? port.error.message : 'native host disconnected';
    hostPort = null;
    listen = null;
    status = 'error';
    lastError = msg;
    for (const { reject, timer } of pending.values()) {
      clearTimeout(timer);
      reject(new Error(msg));
    }
    pending.clear();
  });
  hostPort = p;
  return p;
}

function onHostMessage(m) {
  if (m.event === 'core_exited') {
    listen = null;
    status = 'error';
    lastError = m.error || 'core exited';
    return;
  }
  const entry = pending.get(m.id);
  if (!entry) return;
  pending.delete(m.id);
  clearTimeout(entry.timer);
  if (m.ok) entry.resolve(m);
  else entry.reject(new Error(m.error || 'host error'));
}

function callHost(cmd, extra = {}) {
  return new Promise((resolve, reject) => {
    let p;
    try {
      p = ensureHostPort();
    } catch (e) {
      reject(e);
      return;
    }
    const id = ++seq;
    const timer = setTimeout(() => {
      pending.delete(id);
      reject(new Error(`host: timeout (${cmd})`));
    }, CALL_TIMEOUT_MS);
    pending.set(id, { resolve, reject, timer });
    p.postMessage({ id, cmd, ...extra });
  });
}

async function connect() {
  const profile = profiles.find((x) => x.id === settings.activeId);
  if (!profile) throw new Error('Профиль не выбран');
  status = 'starting';
  lastError = null;
  try {
    const res = await callHost('start', { profile });
    listen = res.listen;
    status = 'running';
  } catch (e) {
    listen = null;
    status = 'error';
    lastError = e.message;
    throw e;
  }
}

async function disconnect() {
  listen = null;
  status = 'stopped';
  lastError = null;
  if (hostPort) {
    try {
      await callHost('stop');
    } catch {
      /* host already gone */
    }
    hostPort.disconnect();
    hostPort = null;
  }
}

// ---------- proxy routing ----------

function pick(info) {
  if (!settings.enabled) return { type: 'direct' };
  let host;
  try {
    host = new URL(info.url).hostname;
  } catch {
    return { type: 'direct' };
  }
  if (decide(host, settings) === 'direct') return { type: 'direct' };
  if (!listen) return settings.failClosed ? BLACKHOLE : { type: 'direct' };
  return {
    type: 'socks', // SOCKS5
    host: listen.host,
    port: listen.port,
    username: listen.username,
    password: listen.password,
    proxyDNS: true, // resolve names on the proxy side: no DNS leaks
  };
}

// Wait for storage load (and the auto-reconnect attempt) before the first
// decision, so early requests don't slip through unproxied.
const ready = (async () => {
  const s = await browser.storage.local.get(['profiles', 'settings']);
  profiles = s.profiles || [];
  settings = { ...DEFAULTS, ...(s.settings || {}) };
  if (settings.enabled) await connect().catch(() => {});
})();

browser.proxy.onRequest.addListener(
  async (info) => {
    await ready;
    return pick(info);
  },
  { urls: ['<all_urls>'] },
);

browser.proxy.onError.addListener((err) => {
  console.error('proxy error:', err.message);
});

// ---------- messages from popup / options ----------

const publicProfile = ({ id, name, type, server, port }) => ({ id, name, type, server, port });

function state() {
  return {
    status,
    error: lastError,
    profiles: profiles.map(publicProfile),
    settings,
  };
}

const handlers = {
  getState: async () => state(),

  async addLink({ link }) {
    const profile = { id: crypto.randomUUID(), ...parseLink(link) };
    profiles.push(profile);
    if (!settings.activeId) settings.activeId = profile.id;
    await persist();
    return state();
  },

  async removeProfile({ id }) {
    profiles = profiles.filter((p) => p.id !== id);
    if (settings.activeId === id) {
      settings.activeId = profiles[0]?.id ?? null;
      if (settings.enabled) {
        settings.enabled = false;
        await disconnect();
      }
    }
    await persist();
    return state();
  },

  async setActive({ id }) {
    settings.activeId = id;
    await persist();
    if (settings.enabled) await connect(); // switch the running core
    return state();
  },

  async connect() {
    settings.enabled = true;
    await persist();
    try {
      await connect();
    } catch {
      /* the error is reflected in state() */
    }
    return state();
  },

  async disconnect() {
    settings.enabled = false;
    await persist();
    await disconnect();
    return state();
  },

  async setSettings({ patch }) {
    const allowed = ['mode', 'rules', 'fallback', 'failClosed'];
    for (const k of allowed) if (k in patch) settings[k] = patch[k];
    await persist();
    return state();
  },
};

browser.runtime.onMessage.addListener((msg) => {
  const fn = handlers[msg?.type];
  if (!fn) return undefined;
  return fn(msg).catch((e) => ({ error: e.message }));
});
