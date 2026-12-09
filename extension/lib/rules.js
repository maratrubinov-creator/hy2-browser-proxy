// Routing rules. Text format, one rule per line:
//
//   proxy example.com        # example.com and all its subdomains
//   direct *.corp.example    # "*." and a leading "." mean the same as a bare domain
//
// First matching rule wins; otherwise `fallback` applies.

const ACTIONS = ['proxy', 'direct'];

export function parseRules(text) {
  const rules = [];
  const lines = String(text).split(/\r?\n/);
  lines.forEach((raw, i) => {
    const line = raw.replace(/#.*/, '').trim();
    if (!line) return;
    const [action, pattern, ...rest] = line.split(/\s+/);
    if (!ACTIONS.includes(action) || !pattern || rest.length) {
      throw new Error(`Строка ${i + 1}: ожидается "proxy|direct домен"`);
    }
    rules.push({ action, pattern: pattern.toLowerCase() });
  });
  return rules;
}

export function stringifyRules(rules) {
  return rules.map((r) => `${r.action} ${r.pattern}`).join('\n');
}

const stripBrackets = (h) => h.replace(/^\[|\]$/g, '').toLowerCase();

export function hostMatches(host, pattern) {
  const h = stripBrackets(host).replace(/\.$/, '');
  const p = pattern.replace(/^\*?\./, '');
  return h === p || h.endsWith('.' + p);
}

// Addresses that must never go through the proxy.
export function isLocal(host) {
  const h = stripBrackets(host);
  if (h === 'localhost' || h.endsWith('.localhost') || h.endsWith('.local')) return true;
  if (!h.includes('.') && !h.includes(':')) return true; // intranet single-label name
  const v4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(h);
  if (v4) {
    const [a, b] = [Number(v4[1]), Number(v4[2])];
    return (
      a === 127 ||
      a === 10 ||
      (a === 192 && b === 168) ||
      (a === 172 && b >= 16 && b <= 31) ||
      (a === 169 && b === 254)
    );
  }
  if (h.includes(':')) {
    return h === '::1' || /^f[cd]/.test(h) || /^fe[89ab]/.test(h);
  }
  return false;
}

// Returns "proxy" or "direct" for a host given the current settings.
export function decide(host, { mode = 'all', rules = [], fallback = 'direct' } = {}) {
  if (isLocal(host)) return 'direct';
  if (mode === 'all') return 'proxy';
  for (const r of rules) {
    if (hostMatches(host, r.pattern)) return r.action;
  }
  return fallback;
}
