const $ = (id) => document.getElementById(id);

const STATUS_TEXT = {
  stopped: 'Отключено',
  starting: 'Подключение…',
  running: 'Подключено',
  error: 'Ошибка',
};

async function send(msg) {
  const res = await browser.runtime.sendMessage(msg);
  if (res?.error) showError(res.error);
  return res;
}

function showError(text) {
  $('error').textContent = text || '';
}

function render(st) {
  if (!st || !st.profiles) return; // an {error} reply: nothing to render
  const el = $('status');
  el.className = `status ${st.status}`;
  el.textContent = STATUS_TEXT[st.status] ?? st.status;

  const sel = $('profile');
  sel.replaceChildren();
  for (const p of st.profiles) {
    const opt = document.createElement('option');
    opt.value = p.id;
    opt.textContent = `${p.name} (${p.type})`;
    opt.selected = p.id === st.settings.activeId;
    sel.append(opt);
  }
  sel.disabled = st.profiles.length === 0;

  const on = st.settings.enabled;
  const toggle = $('toggle');
  toggle.textContent = on ? 'Отключить' : 'Подключить';
  toggle.disabled = st.profiles.length === 0;
  $('mode').value = st.settings.mode;
  $('remove').disabled = st.profiles.length === 0;

  // Only show the core/host error if there is no more specific one pending.
  if (st.error && !$('error').textContent) showError(st.error);
}

async function refresh() {
  render(await send({ type: 'getState' }));
}

$('toggle').addEventListener('click', async () => {
  showError('');
  const st = await send({ type: 'getState' });
  render(await send({ type: st.settings.enabled ? 'disconnect' : 'connect' }));
});

$('profile').addEventListener('change', async (e) => {
  showError('');
  render(await send({ type: 'setActive', id: e.target.value }));
});

$('mode').addEventListener('change', async (e) => {
  render(await send({ type: 'setSettings', patch: { mode: e.target.value } }));
});

$('add').addEventListener('click', async () => {
  showError('');
  const link = $('link').value.trim();
  if (!link) return;
  const st = await send({ type: 'addLink', link });
  if (!st?.error) {
    $('link').value = '';
    render(st);
  }
});

$('remove').addEventListener('click', async () => {
  showError('');
  const id = $('profile').value;
  if (id) render(await send({ type: 'removeProfile', id }));
});

$('opts').addEventListener('click', (e) => {
  e.preventDefault();
  browser.runtime.openOptionsPage();
  window.close();
});

refresh();
