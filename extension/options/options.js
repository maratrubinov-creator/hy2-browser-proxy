import { parseRules, stringifyRules } from '../lib/rules.js';

const $ = (id) => document.getElementById(id);

function say(text, ok) {
  const el = $('msg');
  el.textContent = text;
  el.className = ok ? 'ok' : 'error';
}

async function load() {
  const st = await browser.runtime.sendMessage({ type: 'getState' });
  $('rules').value = stringifyRules(st.settings.rules);
  $('fallback').value = st.settings.fallback;
  $('failClosed').checked = st.settings.failClosed;
}

$('save').addEventListener('click', async () => {
  let rules;
  try {
    rules = parseRules($('rules').value);
  } catch (e) {
    say(e.message, false);
    return;
  }
  const res = await browser.runtime.sendMessage({
    type: 'setSettings',
    patch: {
      rules,
      fallback: $('fallback').value,
      failClosed: $('failClosed').checked,
    },
  });
  if (res?.error) say(res.error, false);
  else say('Сохранено', true);
});

load();
