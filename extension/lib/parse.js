// Parsers for share links: hysteria2:// (hy2://) and vless://.
// They return a plain profile object understood by the native host.

function dec(s) {
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
}

function parseUrl(link) {
  let u;
  try {
    u = new URL(link);
  } catch {
    throw new Error(
      'Не удалось разобрать ссылку (диапазоны портов / port hopping пока не поддерживаются)',
    );
  }
  const server = u.hostname.replace(/^\[|\]$/g, '');
  if (!server) throw new Error('В ссылке нет адреса сервера');
  const port = u.port ? Number(u.port) : 443;
  const name = dec(u.hash.replace(/^#/, ''));
  return { u, server, port, name, q: u.searchParams };
}

const truthy = (v) => v === '1' || v === 'true';

function parseHysteria2(link) {
  const { u, server, port, name, q } = parseUrl(link);
  const password = u.password
    ? `${dec(u.username)}:${dec(u.password)}`
    : dec(u.username);
  if (!password) throw new Error('hysteria2: в ссылке нет пароля');

  const profile = {
    type: 'hysteria2',
    name: name || `${server}:${port}`,
    server,
    port,
    password,
  };
  if (q.get('sni')) profile.sni = q.get('sni');
  if (truthy(q.get('insecure'))) profile.insecure = true;
  if (q.get('alpn')) profile.alpn = q.get('alpn').split(',');

  const obfs = q.get('obfs');
  if (obfs) {
    if (obfs !== 'salamander') throw new Error(`hysteria2: obfs "${obfs}" не поддерживается`);
    const pw = q.get('obfs-password');
    if (!pw) throw new Error('hysteria2: нет obfs-password');
    profile.obfs = pw;
  }
  return profile;
}

function parseVless(link) {
  const { u, server, port, name, q } = parseUrl(link);
  const uuid = dec(u.username);
  if (!uuid) throw new Error('vless: в ссылке нет UUID');

  const transport = q.get('type') || 'tcp';
  if (transport !== 'tcp' && transport !== 'ws') {
    throw new Error(`vless: транспорт "${transport}" пока не поддерживается`);
  }
  const security = q.get('security') || 'none';
  if (!['none', 'tls', 'reality'].includes(security)) {
    throw new Error(`vless: security "${security}" не поддерживается`);
  }

  const profile = {
    type: 'vless',
    name: name || `${server}:${port}`,
    server,
    port,
    uuid,
    security,
    transport,
  };
  if (q.get('flow')) profile.flow = q.get('flow');
  if (q.get('sni')) profile.sni = q.get('sni');
  if (q.get('fp')) profile.fingerprint = q.get('fp');
  if (q.get('pbk')) profile.publicKey = q.get('pbk');
  if (q.get('sid')) profile.shortId = q.get('sid');
  if (q.get('alpn')) profile.alpn = q.get('alpn').split(',');
  if (truthy(q.get('allowInsecure')) || truthy(q.get('insecure'))) profile.insecure = true;
  if (transport === 'ws') {
    if (q.get('path')) profile.path = q.get('path');
    if (q.get('host')) profile.hostHeader = q.get('host');
  }
  if (security === 'reality' && !profile.publicKey) {
    throw new Error('vless/reality: нет pbk (public key)');
  }
  return profile;
}

export function parseLink(input) {
  const link = String(input).trim();
  const m = /^([a-z0-9]+):\/\//i.exec(link);
  if (!m) throw new Error('Ожидается ссылка вида hysteria2://… или vless://…');
  const scheme = m[1].toLowerCase();
  if (scheme === 'hysteria2' || scheme === 'hy2') return parseHysteria2(link);
  if (scheme === 'vless') return parseVless(link);
  throw new Error(`Схема "${scheme}" не поддерживается`);
}
