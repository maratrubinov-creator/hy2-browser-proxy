import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseLink } from '../lib/parse.js';

test('hysteria2: full link', () => {
  const p = parseLink(
    'hysteria2://s3cret@example.com:8443/?sni=cdn.example.com&insecure=1&obfs=salamander&obfs-password=xyz#My%20server',
  );
  assert.deepEqual(p, {
    type: 'hysteria2',
    name: 'My server',
    server: 'example.com',
    port: 8443,
    password: 's3cret',
    sni: 'cdn.example.com',
    insecure: true,
    obfs: 'xyz',
  });
});

test('hysteria2: hy2 scheme, default port, user:pass auth', () => {
  const p = parseLink('hy2://user:pass@host.example');
  assert.equal(p.password, 'user:pass');
  assert.equal(p.port, 443);
  assert.equal(p.name, 'host.example:443');
});

test('hysteria2: IPv6 host', () => {
  const p = parseLink('hysteria2://pw@[2001:db8::1]:443');
  assert.equal(p.server, '2001:db8::1');
});

test('hysteria2: percent-encoded password', () => {
  assert.equal(parseLink('hysteria2://p%40ss%2Fword@h.example:443').password, 'p@ss/word');
});

test('hysteria2: errors', () => {
  assert.throws(() => parseLink('hysteria2://@h.example:443'), /пароля/);
  assert.throws(() => parseLink('hysteria2://pw@h.example:20000-30000'), /port hopping/);
  assert.throws(() => parseLink('hysteria2://pw@h.example:443/?obfs=foo&obfs-password=x'), /obfs/);
  assert.throws(() => parseLink('hysteria2://pw@h.example:443/?obfs=salamander'), /obfs-password/);
});

test('vless: reality over tcp', () => {
  const p = parseLink(
    'vless://11111111-2222-3333-4444-555555555555@1.2.3.4:443?type=tcp&security=reality&sni=www.example.com&fp=chrome&pbk=PUB&sid=ab12&flow=xtls-rprx-vision#node',
  );
  assert.deepEqual(p, {
    type: 'vless',
    name: 'node',
    server: '1.2.3.4',
    port: 443,
    uuid: '11111111-2222-3333-4444-555555555555',
    security: 'reality',
    transport: 'tcp',
    flow: 'xtls-rprx-vision',
    sni: 'www.example.com',
    fingerprint: 'chrome',
    publicKey: 'PUB',
    shortId: 'ab12',
  });
});

test('vless: tls over ws', () => {
  const p = parseLink('vless://uuid@h.example:443?type=ws&security=tls&path=%2Fws&host=cdn.example.com');
  assert.equal(p.transport, 'ws');
  assert.equal(p.path, '/ws');
  assert.equal(p.hostHeader, 'cdn.example.com');
});

test('vless: errors', () => {
  assert.throws(() => parseLink('vless://uuid@h:443?type=grpc'), /grpc/);
  assert.throws(() => parseLink('vless://uuid@h:443?security=reality'), /pbk/);
  assert.throws(() => parseLink('vless://@h:443'), /UUID/);
});

test('unsupported / garbage input', () => {
  assert.throws(() => parseLink('ss://abc@h:1'), /не поддерживается/);
  assert.throws(() => parseLink('not a link'), /Ожидается/);
});
