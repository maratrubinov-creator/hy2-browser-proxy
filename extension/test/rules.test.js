import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseRules, stringifyRules, hostMatches, isLocal, decide } from '../lib/rules.js';

test('parseRules: comments, blanks, normalisation', () => {
  const rules = parseRules('# header\n\nproxy Example.COM  # trailing\ndirect *.corp.example\n');
  assert.deepEqual(rules, [
    { action: 'proxy', pattern: 'example.com' },
    { action: 'direct', pattern: '*.corp.example' },
  ]);
  assert.equal(stringifyRules(rules), 'proxy example.com\ndirect *.corp.example');
});

test('parseRules: errors name the line', () => {
  assert.throws(() => parseRules('proxy a.com\nblock b.com'), /Строка 2/);
  assert.throws(() => parseRules('proxy'), /Строка 1/);
  assert.throws(() => parseRules('proxy a.com b.com'), /Строка 1/);
});

test('hostMatches: apex and subdomains, not lookalikes', () => {
  assert.ok(hostMatches('example.com', 'example.com'));
  assert.ok(hostMatches('a.b.example.com', 'example.com'));
  assert.ok(hostMatches('a.example.com', '*.example.com'));
  assert.ok(hostMatches('a.example.com', '.example.com'));
  assert.ok(hostMatches('example.com.', 'example.com'));
  assert.ok(!hostMatches('notexample.com', 'example.com'));
  assert.ok(!hostMatches('example.com.evil.net', 'example.com'));
});

test('isLocal', () => {
  for (const h of ['localhost', 'a.localhost', 'printer.local', 'nas', '127.0.0.1', '10.1.2.3',
    '192.168.0.5', '172.16.0.1', '172.31.255.1', '169.254.1.1', '[::1]', 'fd00::1', 'fe80::1']) {
    assert.ok(isLocal(h), h);
  }
  for (const h of ['example.com', '8.8.8.8', '172.32.0.1', '172.15.0.1', '2001:db8::1']) {
    assert.ok(!isLocal(h), h);
  }
});

test('decide', () => {
  const s = {
    mode: 'rules',
    rules: [
      { action: 'direct', pattern: 'intranet.example.com' },
      { action: 'proxy', pattern: 'example.com' },
    ],
    fallback: 'direct',
  };
  assert.equal(decide('intranet.example.com', s), 'direct'); // first match wins
  assert.equal(decide('www.example.com', s), 'proxy');
  assert.equal(decide('other.org', s), 'direct'); // fallback
  assert.equal(decide('other.org', { ...s, fallback: 'proxy' }), 'proxy');
  assert.equal(decide('other.org', { mode: 'all' }), 'proxy');
  assert.equal(decide('127.0.0.1', { mode: 'all' }), 'direct'); // local never proxied
});
