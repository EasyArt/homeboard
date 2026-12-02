'use strict';
/* Homeboard – Frontend (ohne Build-Schritt) */

// ---------- Helfer ----------
const ICONS = {
  plus: 'M12 5v14M5 12h14', x: 'M18 6 6 18M6 6l12 12',
  pencil: 'M12 20h9M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4Z',
  trash: 'M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6M10 11v6M14 11v6',
  sliders: 'M4 21v-7M4 10V3M12 21v-9M12 8V3M20 21v-5M20 12V3M1 14h6M9 8h6M17 16h6',
  grip: 'M9 5h.01M9 12h.01M9 19h.01M15 5h.01M15 12h.01M15 19h.01',
  search: 'M11 19a8 8 0 1 0 0-16 8 8 0 0 0 0 16ZM21 21l-4.3-4.3',
  sun: 'M12 17a5 5 0 1 0 0-10 5 5 0 0 0 0 10ZM12 1v2M12 21v2M4.2 4.2l1.4 1.4M18.4 18.4l1.4 1.4M1 12h2M21 12h2M4.2 19.8l1.4-1.4M18.4 5.6l1.4-1.4',
  moon: 'M21 12.8A9 9 0 1 1 11.2 3a7 7 0 0 0 9.8 9.8Z',
  logout: 'M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9',
  login: 'M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4M10 17l5-5-5-5M15 12H3',
  chev: 'm6 9 6 6 6-6', up: 'm18 15-6-6-6 6', check: 'M20 6 9 17l-5-5',
  upload: 'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M17 8l-5-5-5 5M12 3v12',
  edit: 'M12 20h9M16.5 3.5a2.121 2.121 0 0 1 3 3L7 19l-4 1 1-4Z',
};
function ico(name, cls) {
  const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  s.setAttribute('viewBox', '0 0 24 24'); s.setAttribute('class', 'i ' + (cls || name));
  const p = document.createElementNS('http://www.w3.org/2000/svg', 'path');
  p.setAttribute('d', ICONS[name] || ''); s.appendChild(p); return s;
}
const PROPS = new Set(['value', 'checked', 'disabled', 'selected', 'draggable', 'hidden', 'innerText']);
function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v == null || v === false) continue;
    if (k === 'class') el.className = v;
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (PROPS.has(k)) el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  const add = (c) => { if (c == null || c === false) return; if (Array.isArray(c)) c.forEach(add); else el.append(c.nodeType ? c : document.createTextNode(String(c))); };
  kids.forEach(add);
  return el;
}
const $ = (s, r = document) => r.querySelector(s);
const clone = (o) => JSON.parse(JSON.stringify(o));
const debounce = (fn, ms) => { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => fn(...a), ms); }; };

function toast(msg, type) {
  const t = h('div', { class: 'toast ' + (type || '') }, msg);
  $('#toasts').append(t); setTimeout(() => t.remove(), type === 'error' ? 6000 : 3000);
}

async function api(method, path, body) {
  const init = { method, headers: { 'X-Requested-With': 'homeboard' }, credentials: 'same-origin' };
  if (body instanceof FormData) init.body = body;
  else if (body !== undefined) { init.headers['Content-Type'] = 'application/json'; init.body = JSON.stringify(body); }
  const res = await fetch(path, init);
  const txt = await res.text(); let data = null;
  try { data = txt ? JSON.parse(txt) : null; } catch { /* kein JSON */ }
  if (!res.ok) { const e = new Error((data && data.error) || ('Fehler ' + res.status)); e.status = res.status; throw e; }
  return data;
}

// ---------- Zustand ----------
const state = { data: null, live: null, edit: false, query: '', timer: null, refs: { svc: {}, info: {} } };
let queue = Promise.resolve();

function commit(mutator) {
  const run = async () => {
    const d = state.data;
    const draft = { settings: clone(d.settings), groups: clone(d.groups), bookmarks: clone(d.bookmarks), info: clone(d.info) };
    mutator(draft);
    const r = await api('PUT', '/api/config', draft);
    Object.assign(d, r); applyTheme(); renderApp(); refreshLive();
  };
  const p = queue.catch(() => {}).then(run); queue = p; return p;
}

function applyTheme() {
  const s = effSettings(); let t = s.theme;
  if (t === 'auto') t = matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
  document.documentElement.dataset.theme = t;
  document.documentElement.style.setProperty('--accent', s.accent);
  document.title = state.data.settings.title;
  const bg = $('#bgfx'); bg.className = ''; bg.style.cssText = '';
  document.body.className = '';
  if (s.background.type === 'preset') { bg.classList.add('preset'); document.body.classList.add('bg-' + s.background.value); }
  else if (s.background.type === 'color') { bg.style.background = s.background.value; }
  else if (s.background.type === 'image') { bg.classList.add('image'); bg.style.backgroundImage = `url("${s.background.value}")`; }
}
matchMedia('(prefers-color-scheme: light)').addEventListener('change', () => { if (state.data && effSettings().theme === 'auto') applyTheme(); });

// ---------- Icons ----------
function iconSrc(ic) {
  if (!ic || !ic.value) return '';
  if (ic.type === 'dashboard') return ICON_CDN + '/png/' + encodeURIComponent(ic.value) + '.png';
  return ic.value;
}
function normIconName(s) { return String(s || '').trim().toLowerCase().replace(/[\s_]+/g, '-').replace(/\.(png|svg|webp)$/, '').replace(/[^a-z0-9._-]/g, ''); }
function colorFor(name) {
  let x = 0; for (const c of name) x = (x * 31 + c.charCodeAt(0)) >>> 0;
  return `hsl(${x % 360} 55% 48%)`;
}
function letterIcon(name) { const d = h('div', { class: 'ico letter' }, (name || '?').trim().charAt(0).toUpperCase()); d.style.background = colorFor(name || '?'); return d; }
const ICON_CDN = 'https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons';
function iconBox(ic, name, cls) {
  const src = iconSrc(ic);
  if (!src) return letterIcon(name);
  const box = h('div', { class: 'ico' });
  const img = h('img', { src, alt: '', loading: 'lazy' });
  img.onerror = () => { box.replaceWith(letterIcon(name)); };
  box.append(img); return box;
}

// ---------- Modal ----------
const modals = [];
function openModal({ title, body, wide, actions, onClose }) {
  const close = () => { const i = modals.indexOf(m); if (i >= 0) modals.splice(i, 1); back.remove(); onClose && onClose(); };
  const err = h('span', { class: 'err' });
  const foot = h('div', { class: 'mfoot' }, err, actions ? actions({ close, setError: (t) => { err.textContent = t || ''; } }) : null);
  const modal = h('div', { class: 'modal' + (wide ? ' wide' : ''), role: 'dialog', 'aria-modal': 'true' },
    h('div', { class: 'mhead' }, h('h3', null, title), h('button', { class: 'tinybtn', onclick: close, title: 'Schließen' }, ico('x'))),
    h('div', { class: 'mbody' }, body), foot);
  const back = h('div', { class: 'backdrop' }, modal);
  let down = false;
  back.addEventListener('mousedown', (e) => { down = e.target === back; });
  back.addEventListener('mouseup', (e) => { if (down && e.target === back) close(); });
  const m = { close }; modals.push(m); document.body.append(back);
  const first = modal.querySelector('input:not([type=file]):not([type=checkbox]),textarea'); if (first) setTimeout(() => first.focus(), 30);
  return m;
}
document.addEventListener('keydown', (e) => {
  if (e.key === 'Escape' && modals.length) { modals[modals.length - 1].close(); return; }
  if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'f' && !modals.length) { // Strg+F → Dashboard-Suche statt Browsersuche
    const sf = $('#q'); if (sf) { e.preventDefault(); sf.focus(); sf.select(); return; }
  }
  const tag = (document.activeElement || {}).tagName;
  if (e.key === '/' && !modals.length && tag !== 'INPUT' && tag !== 'TEXTAREA' && tag !== 'SELECT') { const s = $('#q'); if (s) { e.preventDefault(); s.focus(); s.select(); } return; }
  // Einfach lostippen: Zeichen landen direkt in der Suche
  const ed = document.activeElement;
  if (modals.length || e.ctrlKey || e.metaKey || e.altKey || e.key.length !== 1 || e.key === ' ' || e.isComposing) return;
  if (ed && (ed.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(ed.tagName))) return;
  const sq = $('#q'); if (sq) sq.focus();
});
function confirmBox(text, label) {
  return new Promise((res) => {
    let done = false;
    openModal({ title: 'Bitte bestätigen', body: h('p', { style: 'margin:0' }, text), onClose: () => { if (!done) res(false); },
      actions: ({ close }) => [h('button', { class: 'btn', onclick: close }, 'Abbrechen'),
        h('button', { class: 'btn primary danger', onclick: () => { done = true; res(true); close(); } }, label || 'Löschen')] });
  });
}

// ---------- Formularelemente ----------
function field(label, input, help) { return h('div', { class: 'fld' }, label ? h('label', null, label) : null, input, help ? h('div', { class: 'help' }, help) : null); }
function textIn(value, o) { o = o || {}; return h('input', { class: 'in', type: o.type || 'text', value: value || '', placeholder: o.ph || '', maxlength: o.max, autocomplete: 'off', oninput: o.on && ((e) => o.on(e.target.value)) }); }
function checkIn(label, checked, on) { return h('label', { class: 'check' }, h('input', { type: 'checkbox', checked: !!checked, onchange: (e) => on(e.target.checked) }), label); }
function selectIn(value, options, on) {
  const s = h('select', { class: 'in', onchange: (e) => on(e.target.value) }, options.map((o) => h('option', { value: o[0], selected: o[0] === value }, o[1])));
  return s;
}

// ---------- Icon-Auswahl (Dashboard Icons: Live-Suche, Name, Link, Upload) ----------
function iconPicker(initial, onChange) {
  let cur = initial && initial.value ? { ...initial } : { type: '', value: '' };
  const preview = h('div', { class: 'box' }); const meta = h('div', { class: 'meta' });
  const clear = h('button', { class: 'btn sm', type: 'button', onclick: () => set({ type: '', value: '' }) }, 'Entfernen');
  const body = h('div');
  const tabs = [['name', 'Dashboard Icons'], ['url', 'Link'], ['upload', 'Upload']];
  let tab = 'name';
  const tabBar = h('div', { class: 'tabs' });
  const nameIn = textIn('', { ph: 'Name des Icons, z. B. nextcloud oder nextcloud-white' }); const nameMsg = h('div', { class: 'msg' });
  const urlIn = textIn('', { ph: 'https://beispiel.de/logo.png', type: 'url' });
  const fileIn = h('input', { type: 'file', accept: 'image/png,image/jpeg,image/gif,image/webp,image/svg+xml,image/x-icon', class: 'hidden' });
  const upMsg = h('div', { class: 'msg' });

  function set(ic, silent) {
    cur = ic; preview.replaceChildren();
    const src = iconSrc(ic);
    if (src) { const img = h('img', { src, alt: '' }); img.onerror = () => { meta.textContent = 'Bild konnte nicht geladen werden'; }; preview.append(img); }
    meta.textContent = !src ? 'Kein Icon gewählt' : ic.type === 'dashboard' ? 'Dashboard Icons · ' + ic.value : ic.type === 'upload' ? 'Eigenes Upload' : ic.value;
    clear.classList.toggle('hidden', !src);
    if (!silent) onChange(ic);
  }
  // Der Browser lädt das PNG direkt von jsDelivr: <ICON_CDN>/png/<name>.png
  function resolveName() {
    const n = normIconName(nameIn.value); if (!n) { nameMsg.className = 'msg'; nameMsg.textContent = ''; return; }
    nameMsg.className = 'msg'; nameMsg.textContent = 'Prüfe …';
    const img = new Image();
    img.onload = () => { if (normIconName(nameIn.value) !== n) return; nameMsg.className = 'msg ok'; nameMsg.textContent = 'Gefunden: ' + n; set({ type: 'dashboard', value: n }); };
    img.onerror = () => { if (normIconName(nameIn.value) !== n) return; nameMsg.className = 'msg bad'; nameMsg.textContent = 'Kein Icon „' + n + '“ gefunden (Namen siehe dashboardicons.com).'; };
    img.src = ICON_CDN + '/png/' + encodeURIComponent(n) + '.png';
  }
  nameIn.addEventListener('input', debounce(resolveName, 350));
  nameIn.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); resolveName(); } });

  urlIn.addEventListener('input', () => { const v = urlIn.value.trim(); if (/^https?:\/\/\S+$/i.test(v)) set({ type: 'url', value: v }); });

  async function upload(file) {
    if (!file) return;
    const fd = new FormData(); fd.append('file', file); upMsg.className = 'msg'; upMsg.textContent = 'Lade hoch …';
    try { const r = await api('POST', '/api/upload', fd); upMsg.className = 'msg ok'; upMsg.textContent = 'Hochgeladen'; set({ type: 'upload', value: r.path }); }
    catch (e) { upMsg.className = 'msg bad'; upMsg.textContent = e.message; }
  }
  fileIn.addEventListener('change', () => upload(fileIn.files[0]));
  const drop = h('div', { class: 'drop', onclick: () => fileIn.click() }, ico('upload'), h('div', null, 'Logo hierher ziehen oder klicken'), h('div', { class: 'msg' }, 'PNG, JPG, SVG, WebP, GIF, ICO · max. 5 MB'));
  drop.addEventListener('dragover', (e) => { e.preventDefault(); drop.classList.add('over'); });
  drop.addEventListener('dragleave', () => drop.classList.remove('over'));
  drop.addEventListener('drop', (e) => { e.preventDefault(); drop.classList.remove('over'); upload(e.dataTransfer.files[0]); });

  const panels = { name: [field(null, nameIn, 'Name wie auf dashboardicons.com (Dateiname ohne .png), z. B. nextcloud, nextcloud-white, portainer.'), nameMsg], url: [field(null, urlIn, 'Direkter Link zu einem Bild.')], upload: [drop, fileIn, upMsg] };
  function draw() {
    tabBar.replaceChildren(...tabs.map(([k, l]) => h('button', { type: 'button', class: k === tab ? 'on' : '', onclick: () => { tab = k; draw(); } }, l)));
    body.replaceChildren(...panels[tab]);
  }
  draw(); set(cur, true); if (cur.type === 'dashboard') nameIn.value = cur.value;
  const root = h('div', { class: 'ipick' }, h('div', { class: 'iprev' }, preview, meta, clear), tabBar, body);
  root.suggest = (name) => { // Beim Eintippen des Dienstnamens automatisch passendes Icon vorschlagen
    if (cur.value || !name) return;
    const n = normIconName(name); if (!n) return;
    const img = new Image();
    img.onload = () => { if (!cur.value) { set({ type: 'dashboard', value: n }); nameIn.value = n; nameMsg.className = 'msg ok'; nameMsg.textContent = 'Passendes Icon gefunden: ' + n; } };
    img.src = ICON_CDN + '/png/' + encodeURIComponent(n) + '.png';
  };
  root.get = () => cur;
  return root;
}

// ---------- Widget-Formular ----------
const KEEP = '__KEEP__';
function catalogDef(type) { return (state.data.catalog || []).find((d) => d.type === type); }

function widgetForm(kind, type, config, id) {
  const def = catalogDef(type);
  const box = h('div', { class: 'sect' });
  if (!def) return box;
  box.append(h('h4', null, def.name), h('div', { class: 'msg' }, def.desc));
  for (const f of def.fields) {
    if (config[f.key] === undefined && f.default) config[f.key] = f.default;
    const had = config[f.key] === KEEP; let input;
    const ph = had ? 'gespeichert – leer lassen zum Beibehalten' : (f.placeholder || '');
    const setv = (v) => { config[f.key] = (v === '' && had) ? KEEP : v; };
    if (f.type === 'bool') { box.append(checkIn(f.label, config[f.key] === 'true', (v) => { config[f.key] = v ? 'true' : 'false'; })); if (f.help) box.append(h('div', { class: 'help msg', style: 'margin-top:-8px' }, f.help)); continue; }
    if (f.type === 'select') input = selectIn(config[f.key] || f.default || '', f.options.map((o) => [o.value, o.label]), (v) => { config[f.key] = v; });
    else if (f.type === 'textarea') { input = h('textarea', { placeholder: ph, value: had ? '' : (config[f.key] || ''), oninput: (e) => setv(e.target.value), rows: 4 }); }
    else input = textIn(had ? '' : config[f.key], { ph, type: f.type === 'password' ? 'password' : (f.type === 'number' ? 'number' : 'text'), on: setv });
    if (f.type === 'password') input.autocomplete = 'new-password';
    box.append(field(f.label + (f.required ? ' *' : ''), input, f.help));
  }
  if (def.kind === 'service' || def.type === 'resources' || def.type === 'weather') {
    const out = h('div', { class: 'testres' });
    const btn = h('button', { class: 'btn sm', type: 'button', onclick: async () => {
      btn.disabled = true; out.replaceChildren(h('span', { class: 'msg' }, 'Teste Verbindung …'));
      try {
        const r = await api('POST', '/api/widgets/test', { id: id || '', type, kind, config });
        if (r.error) out.replaceChildren(h('span', { class: 'bad' }, '✕ ' + r.error));
        else out.replaceChildren(h('div', { class: 'ok' }, '✓ Verbindung erfolgreich'), statsEl({ stats: r.stats }));
      } catch (e) { out.replaceChildren(h('span', { class: 'bad' }, '✕ ' + e.message)); }
      btn.disabled = false;
    } }, 'Verbindung testen');
    box.append(h('div', null, btn), out);
  }
  return box;
}

function statsEl(res) {
  if (!res) return null;
  if (res.error) return h('div', { class: 'w-error', title: res.error }, '⚠ ' + res.error);
  const wrap = h('div', { class: 'stats' });
  for (const st of res.stats || []) {
    wrap.append(h('div', { class: 'stat ' + (st.tone || ''), title: st.sub || '' }, h('div', { class: 'sv' }, st.value), h('div', { class: 'sl' }, st.label),
      st.pct != null ? h('div', { class: 'bar' }, h('i', { class: st.tone || '', style: 'width:' + st.pct + '%' })) : null));
  }
  return wrap;
}

// ---------- Dialoge: Dienst / Gruppe ----------
function normUrl(v) { v = (v || '').trim(); if (v && !/^https?:\/\//i.test(v)) v = 'http://' + v; return v; }

function serviceModal(gid, svc) {
  const isNew = !svc;
  const s = svc ? clone(svc) : { id: '', name: '', description: '', href: '', target: '_blank', icon: { type: '', value: '' }, status: { enabled: true, url: '', skipTLS: false }, container: '', widget: null };
  const cache = {}; let wType = s.widget ? s.widget.type : '';
  if (s.widget) cache[wType] = s.widget.config || {};
  let target = gid;
  const picker = iconPicker(s.icon, (ic) => { s.icon = ic; });
  const nameIn = textIn(s.name, { ph: 'z. B. Portainer', on: (v) => { s.name = v; } });
  nameIn.addEventListener('blur', () => picker.suggest(nameIn.value));
  const hrefIn = textIn(s.href, { ph: 'https://portainer.example.com', on: (v) => { s.href = v; } });
  const wBox = h('div'); const wSel = h('select', { class: 'in', onchange: (e) => { wType = e.target.value; drawW(); } });
  const groups = {};
  wSel.append(h('option', { value: '' }, 'Kein Widget'));
  for (const d of state.data.catalog.filter((d) => d.kind === 'service')) { (groups[d.group] = groups[d.group] || []).push(d); }
  for (const [g, list] of Object.entries(groups)) wSel.append(h('optgroup', { label: g }, list.map((d) => h('option', { value: d.type, selected: d.type === wType }, d.name))));
  wSel.value = wType;
  function drawW() { wBox.replaceChildren(); if (wType) { cache[wType] = cache[wType] || {}; wBox.append(widgetForm('service', wType, cache[wType], s.id)); } }
  drawW();
  const statusOn = h('div'); const urlBox = h('div', { class: 'two' });
  function drawStatus() {
    urlBox.replaceChildren(field('Eigene Prüf-URL (optional)', textIn(s.status.url, { ph: 'Standard: Dienst-URL', on: (v) => { s.status.url = v; } })), field('Docker-Container (optional)', textIn(s.container, { ph: 'Containername', on: (v) => { s.container = v; } }), 'Zeigt den Container-Zustand über den Docker-Socket'));
    urlBox.classList.toggle('hidden', false);
  }
  drawStatus();
  const groupSel = selectIn(gid, state.data.groups.map((g) => [g.id, g.name]), (v) => { target = v; });
  const body = [
    h('div', { class: 'two' }, field('Name *', nameIn), field('Gruppe', groupSel)),
    field('URL *', hrefIn),
    field('Beschreibung', textIn(s.description, { ph: 'Optional', on: (v) => { s.description = v; } })),
    h('div', { class: 'sect' }, h('h4', null, 'Icon'), picker),
    h('div', { class: 'sect' }, h('h4', null, 'Status'),
      checkIn('Erreichbarkeit prüfen (Statuspunkt)', s.status.enabled, (v) => { s.status.enabled = v; }),
      checkIn('TLS-Zertifikat bei der Prüfung ignorieren', s.status.skipTLS, (v) => { s.status.skipTLS = v; }), urlBox),
    field('Link öffnen in', selectIn(s.target, [['_blank', 'Neuem Tab'], ['_self', 'Gleichem Tab']], (v) => { s.target = v; })),
    h('div', { class: 'sect' }, h('h4', null, 'Widget'), wSel, wBox),
  ];
  openModal({ title: isNew ? 'Dienst hinzufügen' : 'Dienst bearbeiten', body, wide: true,
    actions: ({ close, setError }) => {
      const save = h('button', { class: 'btn primary', onclick: async () => {
        s.name = nameIn.value.trim(); s.href = normUrl(hrefIn.value); s.icon = picker.get();
        if (!s.name) return setError('Bitte einen Namen angeben.');
        if (!s.href) return setError('Bitte eine URL angeben.');
        if (s.status.url) s.status.url = normUrl(s.status.url);
        s.widget = wType ? { type: wType, config: cache[wType] || {} } : null;
        save.disabled = true; setError('');
        try {
          await commit((d) => {
            if (!isNew) { const gi = d.groups.findIndex((g) => g.services.some((x) => x.id === s.id)); const si = d.groups[gi].services.findIndex((x) => x.id === s.id);
              if (d.groups[gi].id === target) { d.groups[gi].services[si] = s; return; } d.groups[gi].services.splice(si, 1); }
            d.groups.find((g) => g.id === target).services.push(s);
          });
          close(); toast(isNew ? 'Dienst hinzugefügt' : 'Gespeichert', 'ok');
        } catch (e) { setError(e.message); save.disabled = false; }
      } }, 'Speichern');
      return [h('button', { class: 'btn', onclick: close }, 'Abbrechen'), save];
    } });
}

function groupModal(g) {
  const isNew = !g; const o = g ? clone(g) : { id: '', name: '', icon: { type: '', value: '' }, services: [], collapsed: false, tab: '', columns: 1 };
  const nameIn = textIn(o.name, { ph: 'z. B. Medien' });
  const existingTabs = [...new Set(state.data.groups.map((x) => x.tab).filter(Boolean))];
  const tabIn = textIn(o.tab || '', { ph: 'Reiter wählen oder neu eingeben (leer = kein Reiter)', max: 40 });
  const tabList = h('div', { class: 'combolist hidden' });
  let hi = -1;
  const tabItems = () => [...tabList.children];
  function drawTabs() {
    const q = tabIn.value.trim().toLowerCase();
    const hits = existingTabs.filter((t) => !q || t.toLowerCase().includes(q));
    hi = -1;
    tabList.replaceChildren(...hits.map((t) => h('div', { class: 'comboitem', onmousedown: (e) => { e.preventDefault(); tabIn.value = t; tabList.classList.add('hidden'); } }, t)));
    if (q && !existingTabs.some((t) => t.toLowerCase() === q)) tabList.append(h('div', { class: 'comboitem new', onmousedown: (e) => { e.preventDefault(); tabList.classList.add('hidden'); } }, '+ Neuer Reiter: ' + tabIn.value.trim()));
    tabList.classList.toggle('hidden', !tabList.children.length);
  }
  function mark(i) { const it = tabItems(); it.forEach((x, k) => x.classList.toggle('on', k === i)); hi = i; if (it[i]) it[i].scrollIntoView({ block: 'nearest' }); }
  tabIn.addEventListener('focus', drawTabs); tabIn.addEventListener('input', drawTabs);
  tabIn.addEventListener('blur', () => setTimeout(() => tabList.classList.add('hidden'), 120));
  tabIn.addEventListener('keydown', (e) => {
    const it = tabItems();
    if (e.key === 'ArrowDown') { e.preventDefault(); if (tabList.classList.contains('hidden')) drawTabs(); else mark(Math.min(hi + 1, it.length - 1)); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); mark(Math.max(hi - 1, 0)); }
    else if (e.key === 'Enter' && hi >= 0 && it[hi] && !tabList.classList.contains('hidden')) { e.preventDefault(); e.stopPropagation(); it[hi].dispatchEvent(new MouseEvent('mousedown', { cancelable: true })); }
    else if (e.key === 'Escape' && !tabList.classList.contains('hidden')) { e.stopPropagation(); tabList.classList.add('hidden'); }
  });
  const tabBox = h('div', { class: 'combo' }, tabIn, ico('chev'), tabList);
  const getTab = () => tabIn.value.trim();
  const colSel = selectIn(String(o.columns || 1), [['1', '1 Spalte (Dienste untereinander)'], ['2', '2 Spalten'], ['3', '3 Spalten'], ['4', '4 Spalten'], ['5', '5 Spalten'], ['6', '6 Spalten']], (v) => { o.columns = +v; }); const picker = iconPicker(o.icon, (ic) => { o.icon = ic; });
  openModal({ title: isNew ? 'Gruppe hinzufügen' : 'Gruppe bearbeiten', body: [field('Name *', nameIn), field('Reiter / Kategorie', tabBox),field('Raster der Dienste', colSel), h('div', { class: 'sect' }, h('h4', null, 'Icon (optional)'), picker)],
    actions: ({ close, setError }) => [h('button', { class: 'btn', onclick: close }, 'Abbrechen'), h('button', { class: 'btn primary', onclick: async () => {
      o.name = nameIn.value.trim(); if (!o.name) return setError('Bitte einen Namen angeben.'); o.icon = picker.get(); o.tab = getTab();
      try { await commit((d) => { if (isNew) d.groups.push(o); else { const x = d.groups.find((k) => k.id === o.id); x.name = o.name; x.icon = o.icon; x.tab = o.tab; x.columns = o.columns; } }); close(); } catch (e) { setError(e.message); }
    } }, 'Speichern')] });
}

async function deleteService(s) { if (await confirmBox(`Dienst „${s.name}“ wirklich löschen?`)) commit((d) => { d.groups.forEach((g) => { g.services = g.services.filter((x) => x.id !== s.id); }); }).catch((e) => toast(e.message, 'error')); }
async function deleteGroup(g) { if (await confirmBox(`Gruppe „${g.name}“ mit ${g.services.length} Dienst(en) löschen?`)) commit((d) => { d.groups = d.groups.filter((x) => x.id !== g.id); }).catch((e) => toast(e.message, 'error')); }

// ---------- Einstellungen ----------
const ACCENTS = ['#6366f1', '#3b82f6', '#06b6d4', '#14b8a6', '#22c55e', '#eab308', '#f97316', '#ef4444', '#ec4899', '#a855f7'];
const PRESET_NAMES = { aurora: 'Aurora', midnight: 'Mitternacht', sunset: 'Sonnenuntergang', forest: 'Wald', ocean: 'Ozean', graphite: 'Graphit' };
const PRESET_CSS = { aurora: ['#6366f1', '#ec4899', '#14b8a6'], midnight: ['#3b82f6', '#8b5cf6', '#0ea5e9'], sunset: ['#f97316', '#e11d48', '#a855f7'], forest: ['#22c55e', '#14b8a6', '#84cc16'], ocean: ['#06b6d4', '#3b82f6', '#6366f1'], graphite: ['#64748b', '#475569', '#94a3b8'] };

// ---------- Import: Homepage (gethomepage.dev) services.json ----------
const HP_WIDGETS = ['pihole', 'adguard', 'traefik', 'npm', 'sonarr', 'radarr', 'lidarr', 'prowlarr', 'jellyfin', 'plex', 'overseerr', 'qbittorrent', 'docker', 'portainer', 'dockhand', 'proxmox', 'uptimekuma', 'glances', 'nextcloud', 'homeassistant', 'customapi'];
const HP_ALIAS = { jellyseerr: 'overseerr', emby: 'jellyfin', nginxproxymanager: 'npm', adguardhome: 'adguard' };
function hpIcon(ic) {
  ic = String(ic || '').trim(); if (!ic) return { type: '', value: '' };
  if (/^https?:\/\//i.test(ic)) return { type: 'url', value: ic };
  if (/^(mdi|si)-/i.test(ic) || ic.startsWith('/')) return { type: '', value: '' }; // nicht übertragbar
  const n = normIconName(ic.replace(/^sh-/i, ''));
  return n ? { type: 'dashboard', value: n } : { type: '', value: '' };
}
// Kleiner YAML-Leser für das, was Homepage in services.yaml verwendet (Maps, Listen, Skalare, Kommentare, Flow-Syntax, | und >).
function parseYaml(src) {
  const quoteStart = (s, i) => i === 0 || /[\s[{,]/.test(s[i - 1]);
  function stripComment(s) {
    let q = null;
    for (let i = 0; i < s.length; i++) {
      const c = s[i];
      if (q) { if (c === '\\' && q === '"') i++; else if (c === q) q = null; continue; }
      if ((c === '"' || c === "'") && quoteStart(s, i)) { q = c; continue; }
      if (c === '#' && (i === 0 || /\s/.test(s[i - 1]))) return s.slice(0, i);
    }
    return s;
  }
  function findColon(t) {
    let q = null, depth = 0;
    for (let i = 0; i < t.length; i++) {
      const c = t[i];
      if (q) { if (c === '\\' && q === '"') i++; else if (c === q) q = null; continue; }
      if ((c === '"' || c === "'") && quoteStart(t, i)) { q = c; continue; }
      if (c === '[' || c === '{') depth++;
      else if (c === ']' || c === '}') depth--;
      else if (c === ':' && depth <= 0 && (i === t.length - 1 || t[i + 1] === ' ')) return i;
    }
    return -1;
  }
  function splitTop(s) {
    const out = []; let cur = '', q = null, depth = 0;
    for (let i = 0; i < s.length; i++) {
      const c = s[i];
      if (q) { cur += c; if (c === q) q = null; continue; }
      if ((c === '"' || c === "'") && quoteStart(s, i)) { q = c; cur += c; continue; }
      if (c === '[' || c === '{') depth++; else if (c === ']' || c === '}') depth--;
      if (c === ',' && depth === 0) { out.push(cur); cur = ''; } else cur += c;
    }
    if (cur.trim()) out.push(cur);
    return out;
  }
  function unq(k) { return /^(".*"|'.*')$/.test(k) ? k.slice(1, -1) : k; }
  function scalar(s) {
    s = s.trim();
    if (s.startsWith('{{')) return s; // Homepage-Variablen wie {{HOMEPAGE_VAR_X}}
    if (s[0] === '"') { const m = s.match(/^"((?:[^"\\]|\\.)*)"/); return m ? m[1].replace(/\\(.)/g, (_, c) => ({ n: '\n', t: '\t' }[c] || c)) : s; }
    if (s[0] === "'") { const m = s.match(/^'((?:[^']|'')*)'/); return m ? m[1].replace(/''/g, "'") : s; }
    if (s[0] === '[') return splitTop(s.slice(1, s.lastIndexOf(']'))).map(scalar);
    if (s[0] === '{') { const o = {}; for (const p of splitTop(s.slice(1, s.lastIndexOf('}')))) { const c = findColon(p); if (c >= 0) o[unq(p.slice(0, c).trim())] = scalar(p.slice(c + 1)); } return o; }
    if (s === '~' || /^null$/i.test(s)) return null;
    return s; // Zahlen und Booleans bleiben Text (Widget-Felder sind ohnehin Strings)
  }
  const lines = [];
  for (const raw of src.replace(/^﻿/, '').split(/\r?\n/)) {
    const t = stripComment(raw.replace(/\t/g, '  '));
    const tr = t.trim(); if (!tr || tr === '---' || tr === '...') continue;
    lines.push({ indent: t.length - t.trimStart().length, text: tr });
  }
  let pos = 0;
  const isDash = (t) => t === '-' || t.startsWith('- ');
  function block() { const l = lines[pos]; if (!l) return null; return isDash(l.text) ? seq(l.indent) : map(l.indent); }
  function seq(indent) {
    const out = [];
    while (pos < lines.length && lines[pos].indent === indent && isDash(lines[pos].text)) {
      const rest = lines[pos].text.slice(1), content = rest.trimStart();
      if (!content) { pos++; out.push(pos < lines.length && lines[pos].indent > indent ? block() : null); continue; }
      lines[pos] = { indent: indent + 1 + (rest.length - content.length), text: content }; // Inhalt des Listeneintrags wie eine eingerückte Zeile behandeln
      if (isDash(content) || findColon(content) >= 0) out.push(block()); else { pos++; out.push(scalar(content)); }
    }
    return out;
  }
  function map(indent) {
    const out = {};
    while (pos < lines.length && lines[pos].indent === indent && !isDash(lines[pos].text)) {
      const l = lines[pos], c = findColon(l.text);
      if (c < 0) { pos++; continue; }
      const key = unq(l.text.slice(0, c).trim()), rest = l.text.slice(c + 1).trim();
      pos++;
      if (!rest) { const n = lines[pos]; out[key] = n && (n.indent > indent || (n.indent === indent && isDash(n.text))) ? block() : null; }
      else if (/^[|>][+-]?$/.test(rest)) { const parts = []; while (pos < lines.length && lines[pos].indent > indent) parts.push(lines[pos++].text); out[key] = parts.join(rest[0] === '|' ? '\n' : ' '); }
      else out[key] = scalar(rest);
    }
    return out;
  }
  return block();
}
function convertHomepage(data) {
  const res = { groups: [], count: 0, skipped: [], noWidget: [] };
  const isObj = (v) => v && typeof v === 'object' && !Array.isArray(v);
  const url = (v) => (typeof v === 'string' && /^https?:\/\//i.test(v.trim()) ? v.trim() : '');
  function service(name, v) {
    v = isObj(v) ? v : {};
    const w = isObj(v.widget) ? v.widget : null;
    const href = url(v.href) || url(v.siteMonitor) || (w && url(w.url)) || '';
    if (!href) { res.skipped.push(name); return null; }
    const s = { id: '', name: String(name), description: String(v.description || ''), href, target: v.target === '_self' ? '_self' : '_blank',
      icon: hpIcon(v.icon), status: { enabled: false, url: '', skipTLS: false }, container: String(v.container || '') };
    if (v.siteMonitor) s.status = { enabled: true, url: url(v.siteMonitor), skipTLS: false };
    else if (v.ping) s.status = { enabled: true, url: '', skipTLS: false };
    if (w && w.type) {
      let t = String(w.type).toLowerCase(); t = HP_ALIAS[t] || t;
      if (!HP_WIDGETS.includes(t)) res.noWidget.push(String(w.type));
      else {
        const config = {};
        for (const [k, val] of Object.entries(w)) if (k !== 'type' && val !== null && typeof val !== 'object') config[k] = String(val);
        if (t === 'proxmox') { config.tokenid = config.username || ''; config.tokensecret = config.password || ''; }
        s.widget = { type: t, config };
      }
    }
    res.count++; return s;
  }
  // Liste von { Name: [ ... ] } (Gruppe) bzw. { Name: { ... } } (Dienst)
  function walk(list, tab) {
    for (const entry of Array.isArray(list) ? list : [list]) {
      if (!isObj(entry)) continue;
      for (const [name, val] of Object.entries(entry)) {
        if (!Array.isArray(val)) continue;
        const g = { id: '', name: String(name), icon: { type: '', value: '' }, collapsed: false, tab: tab || '', columns: 2, services: [] };
        const subs = [];
        for (const e of val) {
          if (!isObj(e)) continue;
          for (const [n, v] of Object.entries(e)) {
            if (Array.isArray(v)) subs.push({ [n]: v });
            else { const s = service(n, v); if (s) g.services.push(s); }
          }
        }
        if (g.services.length || !subs.length) res.groups.push(g);
        if (subs.length) { if (g.services.length) g.tab = g.tab || String(name); walk(subs, tab || String(name)); }
      }
    }
  }
  walk(data, '');
  res.groups = res.groups.filter((g) => g.services.length);
  return res;
}

function settingsModal(startTab) {
  const d = state.data; const set = clone(d.settings); const info = clone(d.info);
  let tab = startTab || 'general';
  const tabs = [['general', 'Allgemein'], ['bg', 'Hintergrund'], ['info', 'Info-Widgets'], ['users', 'Benutzer'], ['backup', 'Backup']];
  const bar = h('div', { class: 'tabs' }); const content = h('div', { style: 'display:flex;flex-direction:column;gap:14px' });

  function general() {
    const accentIn = h('input', { type: 'color', value: set.accent, style: 'width:42px;height:34px;border:0;background:none;padding:0;cursor:pointer', oninput: (e) => { set.accent = e.target.value; document.documentElement.style.setProperty('--accent', set.accent); } });
    return [
      h('div', { class: 'two' }, field('Titel', textIn(set.title, { on: (v) => { set.title = v; }, max: 60 })), field('Untertitel', textIn(set.subtitle, { on: (v) => { set.subtitle = v; }, max: 120 }))),
      field('Farbschema', selectIn(set.theme, [['dark', 'Dunkel'], ['light', 'Hell'], ['auto', 'Automatisch (System)']], (v) => { set.theme = v; }), 'Design-Werte (Farbschema, Akzent, Hintergrund, Anzeige) sind Standardwerte; Besucher können sie über den Pfeil neben Hell/Dunkel für sich ändern.'),
      field('Akzentfarbe', h('div', { class: 'swatches' }, ACCENTS.map((c) => { const b = h('div', { class: 'sw' + (c === set.accent ? ' on' : ''), style: 'background:' + c, onclick: () => { set.accent = c; accentIn.value = c; document.documentElement.style.setProperty('--accent', c); content.replaceChildren(...general()); } }); return b; }), accentIn)),
      h('div', { class: 'two' }, field('Aktualisierung (Sekunden)', textIn(String(set.refresh), { type: 'number', on: (v) => { set.refresh = +v; } }), 'Status und Widgets, 10–600'),
        field('Suchmaschine (Enter ohne Treffer)', selectIn(set.searchEngine, [['duckduckgo', 'DuckDuckGo'], ['google', 'Google'], ['bing', 'Bing'], ['brave', 'Brave'], ['startpage', 'Startpage'], ['ecosia', 'Ecosia']], (v) => { set.searchEngine = v; }))),
      checkIn('Dashboard ohne Login ansehen (nur Bearbeiten erfordert Anmeldung)', set.publicView, (v) => { set.publicView = v; }),
    ];
  }
  function bgTab() {
    const redraw = () => content.replaceChildren(...bgTab());
    const tiles = Object.keys(PRESET_NAMES).map((k) => { const c = PRESET_CSS[k]; const t = h('div', { class: 'bgt' + (set.background.type === 'preset' && set.background.value === k ? ' on' : ''),
      style: `background:radial-gradient(at 15% 10%,${c[0]},transparent 60%),radial-gradient(at 85% 20%,${c[1]},transparent 60%),radial-gradient(at 50% 110%,${c[2]},transparent 60%),#0b0d14`,
      onclick: () => { set.background = { type: 'preset', value: k }; redraw(); } }, h('span', null, PRESET_NAMES[k])); return t; });
    const colorIn = h('input', { type: 'color', value: set.background.type === 'color' ? set.background.value : '#101420', style: 'width:60px;height:38px;border:0;background:none;padding:0', onchange: (e) => { set.background = { type: 'color', value: e.target.value }; redraw(); } });
    const file = h('input', { type: 'file', accept: 'image/*', class: 'hidden', onchange: async () => { try { const fd = new FormData(); fd.append('file', file.files[0]); const r = await api('POST', '/api/upload', fd); set.background = { type: 'image', value: r.path }; redraw(); } catch (e) { toast(e.message, 'error'); } } });
    const urlIn = textIn(set.background.type === 'image' && !set.background.value.startsWith('/uploads/') ? set.background.value : '', { ph: 'https://…/bild.jpg', on: (v) => { if (/^https?:\/\/\S+$/i.test(v)) set.background = { type: 'image', value: v }; } });
    return [field('Verlauf', h('div', { class: 'bgs' }, tiles)), h('div', { class: 'two' }, field('Einfarbig', colorIn), field('Eigenes Bild', h('div', { style: 'display:flex;gap:8px;align-items:center' }, h('button', { class: 'btn sm', type: 'button', onclick: () => file.click() }, ico('upload'), 'Hochladen'), file, set.background.type === 'image' ? h('span', { class: 'msg ok' }, 'Bild aktiv') : null))), field('…oder Bild-Link', urlIn)];
  }
  function infoTab() {
    const list = h('div', { class: 'list' });
    const draw = () => {
      list.replaceChildren(...info.map((w, i) => { const def = catalogDef(w.type) || { name: w.type };
        return h('div', { class: 'li' }, h('div', { class: 'grow' }, def.name), h('button', { class: 'tinybtn', disabled: i === 0, onclick: () => { info.splice(i - 1, 0, info.splice(i, 1)[0]); draw(); }, title: 'Nach vorn' }, ico('up')),
          h('button', { class: 'tinybtn', disabled: i === info.length - 1, onclick: () => { info.splice(i + 1, 0, info.splice(i, 1)[0]); draw(); }, title: 'Nach hinten' }, ico('chev')),
          def.fields && def.fields.length ? h('button', { class: 'tinybtn', onclick: () => infoEdit(w, draw), title: 'Bearbeiten' }, ico('pencil')) : null,
          h('button', { class: 'tinybtn del', onclick: () => { info.splice(i, 1); draw(); }, title: 'Entfernen' }, ico('trash'))); }));
      if (!info.length) list.append(h('div', { class: 'msg' }, 'Noch keine Info-Widgets. Füge Begrüßung, Uhr, Wetter oder Systemressourcen hinzu.'));
    };
    draw();
    const defs = d.catalog.filter((x) => x.kind === 'info'); const sel = h('select', null, defs.map((x) => h('option', { value: x.type }, x.name + ' – ' + x.desc)));
    return [list, h('div', { style: 'display:flex;gap:8px' }, h('div', { class: 'fld', style: 'flex:1' }, sel), h('button', { class: 'btn', type: 'button', onclick: () => { const w = { id: '', type: sel.value, config: {} }; info.push(w); infoEdit(w, draw); draw(); } }, ico('plus'), 'Hinzufügen'))];
  }
  function infoEdit(w, redraw) {
    const def = catalogDef(w.type); w.config = w.config || {};
    openModal({ title: def.name, body: [widgetForm('info', w.type, w.config, w.id)], actions: ({ close }) => [h('button', { class: 'btn primary', onclick: () => { redraw(); close(); } }, 'Fertig')] });
  }
  function usersTab() {
    const box = h('div', { class: 'list' });
    const draw = async () => {
      try { const us = await api('GET', '/api/users'); box.replaceChildren(...us.map((u) => h('div', { class: 'li' }, h('div', { class: 'grow' }, u.username, u.username === d.user ? h('span', { class: 'msg' }, ' (du)') : null),
        h('button', { class: 'btn sm', onclick: () => pwModal(u) }, 'Passwort ändern'),
        u.username === d.user ? null : h('button', { class: 'btn sm danger', onclick: async () => { if (await confirmBox(`Benutzer „${u.username}“ löschen?`)) { try { await api('DELETE', '/api/users/' + u.id); draw(); } catch (e) { toast(e.message, 'error'); } } } }, ico('trash'))))); }
      catch (e) { box.replaceChildren(h('div', { class: 'msg bad' }, e.message)); }
    };
    draw();
    const nu = textIn('', { ph: 'Benutzername' }); const np = textIn('', { ph: 'Passwort (min. 8 Zeichen)', type: 'password' }); np.autocomplete = 'new-password'; const msg = h('div', { class: 'msg' });
    return [box, h('div', { class: 'sect' }, h('h4', null, 'Neuen Benutzer anlegen'), h('div', { class: 'two' }, nu, np), msg,
      h('div', null, h('button', { class: 'btn', onclick: async () => { try { await api('POST', '/api/users', { username: nu.value.trim(), password: np.value }); nu.value = ''; np.value = ''; msg.className = 'msg ok'; msg.textContent = 'Benutzer angelegt'; draw(); } catch (e) { msg.className = 'msg bad'; msg.textContent = e.message; } } }, ico('plus'), 'Anlegen')))];
  }
  function pwModal(u) {
    const p = textIn('', { type: 'password', ph: 'Neues Passwort (min. 8 Zeichen)' }); p.autocomplete = 'new-password';
    openModal({ title: 'Passwort für ' + u.username, body: [field('Neues Passwort', p)], actions: ({ close, setError }) => [h('button', { class: 'btn', onclick: close }, 'Abbrechen'),
      h('button', { class: 'btn primary', onclick: async () => { try { await api('POST', `/api/users/${u.id}/password`, { password: p.value }); toast('Passwort geändert', 'ok'); close(); } catch (e) { setError(e.message); } } }, 'Ändern')] });
  }
  function backupTab() {
    const hpFile = h('input', { type: 'file', accept: '.yaml,.yml,.json', class: 'hidden', onchange: async () => {
      const f = hpFile.files[0]; hpFile.value = ''; if (!f) return;
      try {
        const text = await f.text(), t0 = text.trimStart()[0];
        const r = convertHomepage(/\.json$/i.test(f.name) || t0 === '[' || t0 === '{' ? JSON.parse(text) : parseYaml(text));
        if (!r.groups.length) throw new Error('Keine Gruppen oder Dienste gefunden – ist das eine services.yaml bzw. services.json von Homepage?');
        const info = `${r.groups.length} Gruppe(n) mit ${r.count} Dienst(en)`;
        if (!(await confirmBox(`ALLE bisherigen Gruppen und Dienste werden gelöscht und durch den Import ersetzt (${info}). Fortfahren?`, 'Löschen und importieren'))) return;
        await commit((d) => { d.groups = r.groups; });
        let msg = 'Importiert: ' + info + '.';
        if (r.skipped.length) msg += ` ${r.skipped.length} ohne gültige URL übersprungen (${r.skipped.slice(0, 5).join(', ')}${r.skipped.length > 5 ? ' …' : ''}).`;
        if (r.noWidget.length) msg += ` Widget nicht unterstützt: ${[...new Set(r.noWidget)].join(', ')}.`;
        toast(msg, r.skipped.length || r.noWidget.length ? 'info' : 'ok');
      } catch (e) { toast('Import fehlgeschlagen: ' + e.message, 'error'); }
    } });
    const hpSection = h('div', { class: 'sect' }, h('h4', null, 'Import aus Homepage (gethomepage.dev)'),
      h('div', { class: 'msg' }, 'Wähle die services.yaml (oder services.json) von Homepage. Alle bisherigen Gruppen und Dienste werden dabei gelöscht. Übernommen werden Gruppen, Namen, Links, Beschreibung, Icons, Container, Statusprüfung (siteMonitor/ping) und unterstützte Widgets. Verschachtelte Gruppen werden zu Reitern.'),
      h('div', null, h('button', { class: 'btn', onclick: () => hpFile.click() }, ico('upload'), 'services.yaml importieren'), hpFile));
    const file = h('input', { type: 'file', accept: 'application/json', class: 'hidden', onchange: async () => {
      try { const data = JSON.parse(await file.files[0].text()); if (!(await confirmBox('Die aktuelle Konfiguration (Gruppen, Dienste, Einstellungen) wird ersetzt. Fortfahren?', 'Importieren'))) return;
        await api('POST', '/api/import', data); toast('Backup importiert', 'ok'); location.reload(); } catch (e) { toast('Import fehlgeschlagen: ' + e.message, 'error'); } } });
    return [h('div', { class: 'sect' }, h('h4', null, 'Backup'), h('div', { class: 'msg' }, 'Enthält Gruppen, Dienste, Widgets (inkl. gespeicherter Zugangsdaten) und Einstellungen – sicher aufbewahren. Benutzer sind nicht enthalten.'),
      h('div', { style: 'display:flex;gap:8px;flex-wrap:wrap' },
        h('button', { class: 'btn', onclick: async () => { try { const r = await fetch('/api/export', { credentials: 'same-origin' }); const b = await r.blob(); const a = h('a', { href: URL.createObjectURL(b), download: 'homeboard-backup.json' }); document.body.append(a); a.click(); a.remove(); } catch (e) { toast(e.message, 'error'); } } }, ico('upload', 'dl'), 'Exportieren'),
        h('button', { class: 'btn', onclick: () => file.click() }, ico('upload'), 'Importieren'), file)), hpSection];
  }
  function draw() {
    bar.replaceChildren(...tabs.map(([k, l]) => h('button', { type: 'button', class: k === tab ? 'on' : '', onclick: () => { tab = k; draw(); } }, l)));
    content.replaceChildren(...({ general, bg: bgTab, info: infoTab, users: usersTab, backup: backupTab }[tab])());
  }
  draw();
  openModal({ title: 'Einstellungen', wide: true, body: [bar, content], onClose: () => applyTheme(),
    actions: ({ close, setError }) => [h('button', { class: 'btn', onclick: close }, 'Abbrechen'), h('button', { class: 'btn primary', onclick: async () => {
      try { await commit((x) => { x.settings = set; x.info = info; }); close(); toast('Einstellungen gespeichert', 'ok'); } catch (e) { setError(e.message); } } }, 'Speichern')] });
}

// ---------- Anmeldung / Einrichtung ----------
function authForm(mode, onDone) {
  const u = textIn('', { ph: 'Benutzername' }); const p = textIn('', { type: 'password', ph: 'Passwort' });
  p.autocomplete = mode === 'setup' ? 'new-password' : 'current-password'; u.autocomplete = 'username';
  const err = h('div', { class: 'msg bad' }); const btn = h('button', { class: 'btn primary', style: 'justify-content:center;height:46px', type: 'submit' }, mode === 'setup' ? 'Administrator anlegen' : 'Anmelden');
  const form = h('form', { style: 'display:flex;flex-direction:column;gap:14px', onsubmit: async (e) => {
    e.preventDefault(); btn.disabled = true; err.textContent = '';
    try { await api('POST', mode === 'setup' ? '/api/setup' : '/api/login', { username: u.value.trim(), password: p.value }); onDone(); }
    catch (x) { err.textContent = x.message; btn.disabled = false; }
  } }, field('Benutzername', u), field('Passwort', p, mode === 'setup' ? 'Mindestens 8 Zeichen' : null), err, btn);
  return form;
}

function renderAuth(mode) {
  const s = state.data.settings;
  $('#app').replaceChildren(h('div', { class: 'authwrap' }, h('div', { class: 'auth' },
    h('img', { class: 'logo', src: '/favicon.svg', alt: '' }), h('h1', null, mode === 'setup' ? 'Willkommen bei ' + s.title : s.title),
    h('p', null, mode === 'setup' ? 'Lege den ersten Administrator an, um dein Dashboard einzurichten.' : 'Bitte melde dich an, um das Dashboard zu öffnen.'),
    authForm(mode, boot))));
}

function loginModal() {
  openModal({ title: 'Anmelden', body: [authForm('login', () => location.reload())], actions: () => null });
}

// ---------- Dashboard ----------
const ENGINES = { duckduckgo: 'https://duckduckgo.com/?q=', google: 'https://www.google.com/search?q=', bing: 'https://www.bing.com/search?q=', brave: 'https://search.brave.com/search?q=', startpage: 'https://www.startpage.com/do/search?q=', ecosia: 'https://www.ecosia.org/search?q=' };
// ---------- Persönliches Design (Cookie) ----------

function readDesign() {
  try {
    const m = document.cookie.split('; ').find((c) => c.startsWith('hb_design='));
    if (!m) return {};
    const j = JSON.parse(decodeURIComponent(m.slice(10))); const o = {};
    if (['dark', 'light', 'auto'].includes(j.theme)) o.theme = j.theme;
    if (/^#[0-9a-fA-F]{6}$/.test(j.accent || '')) o.accent = j.accent;
    const b = j.background;
    if (b && ((b.type === 'preset' && PRESET_NAMES[b.value]) || (b.type === 'color' && /^#[0-9a-fA-F]{6}$/.test(b.value)) || (b.type === 'image' && /^https?:\/\/\S{1,800}$/.test(b.value)))) o.background = { type: b.type, value: b.value };
    return o;
  } catch { return {}; }
}
let userDesign = readDesign();
function saveDesign() {
  try {
    if (!Object.keys(userDesign).length) document.cookie = 'hb_design=; path=/; max-age=0; SameSite=Lax';
    else document.cookie = 'hb_design=' + encodeURIComponent(JSON.stringify(userDesign)) + '; path=/; max-age=31536000; SameSite=Lax';
  } catch { /* ignorieren */ }
}
function effSettings() { return Object.assign({}, state.data.settings, userDesign, { showStatus: true, showDesc: true, showFooter: true }); }
function currentTheme() { return document.documentElement.dataset.theme; }
function setDesign(k, v) { if (v === undefined) delete userDesign[k]; else userDesign[k] = v; saveDesign(); }
function toggleTheme() { setDesign('theme', currentTheme() === 'dark' ? 'light' : 'dark'); applyTheme(); renderApp(); }

function designMenu() {
  const wrap = h('div', { class: 'dmenu' });
  const draw = () => {
    const s = effSettings(); const def = state.data.settings;
    const apply = () => { applyTheme(); draw(); };
    const accentIn = h('input', { type: 'color', value: s.accent, style: 'width:42px;height:34px;border:0;background:none;padding:0;cursor:pointer', oninput: (e) => { setDesign('accent', e.target.value); applyTheme(); }, onchange: () => draw() });
    const tiles = Object.keys(PRESET_NAMES).map((k) => { const c = PRESET_CSS[k];
      return h('div', { class: 'bgt' + (s.background.type === 'preset' && s.background.value === k ? ' on' : ''),
        style: `background:radial-gradient(at 15% 10%,${c[0]},transparent 60%),radial-gradient(at 85% 20%,${c[1]},transparent 60%),radial-gradient(at 50% 110%,${c[2]},transparent 60%),#0b0d14`,
        onclick: () => { setDesign('background', { type: 'preset', value: k }); apply(); } }, h('span', null, PRESET_NAMES[k])); });
    const colorIn = h('input', { type: 'color', value: s.background.type === 'color' ? s.background.value : '#101420', style: 'width:60px;height:38px;border:0;background:none;padding:0', onchange: (e) => { setDesign('background', { type: 'color', value: e.target.value }); apply(); } });
    const urlIn = textIn(s.background.type === 'image' && !s.background.value.startsWith('/uploads/') ? s.background.value : '', { ph: 'https://…/bild.jpg', on: (v) => { if (/^https?:\/\/\S{1,800}$/i.test(v)) { setDesign('background', { type: 'image', value: v }); applyTheme(); } } });

    wrap.replaceChildren(
      h('div', { class: 'dhead' }, h('b', null, 'Design'), h('span', { class: 'help' }, 'Gilt nur für diesen Browser')),
      field('Farbschema', selectIn(s.theme, [['dark', 'Dunkel'], ['light', 'Hell'], ['auto', 'Automatisch (System)']], (v) => { setDesign('theme', v); applyTheme(); renderApp(); })),
      field('Akzentfarbe', h('div', { class: 'swatches' }, ACCENTS.map((c) => h('div', { class: 'sw' + (c === s.accent ? ' on' : ''), style: 'background:' + c, onclick: () => { setDesign('accent', c); apply(); } })), accentIn)),
      field('Hintergrund', h('div', { class: 'bgs' }, tiles)),
      h('div', { class: 'two' }, field('Einfarbig', colorIn), field('Bild-Link', urlIn)),
      h('button', { class: 'btn', type: 'button', onclick: () => { userDesign = {}; saveDesign(); applyTheme(); renderApp(); toast('Design auf Standard zurückgesetzt', 'ok'); } }, 'Design auf Standard zurücksetzen'));
  };
  draw(); return wrap;
}
document.addEventListener('click', (e) => { if (state.dmenu && !e.target.closest('.dwrap')) { state.dmenu = false; const m = document.querySelector('.dmenu'); if (m) m.remove(); } });
document.addEventListener('keydown', (e) => { if (e.key === 'Escape' && state.dmenu) { state.dmenu = false; const m = document.querySelector('.dmenu'); if (m) m.remove(); } });

function greetingText(name) {
  const hr = new Date().getHours();
  const g = hr < 5 ? 'Gute Nacht' : hr < 11 ? 'Guten Morgen' : hr < 17 ? 'Guten Tag' : hr < 22 ? 'Guten Abend' : 'Gute Nacht';
  return name ? `${g}, ${name}` : g;
}
function tick() {
  const now = new Date();
  for (const c of state.refs.clock) {
    if (!c.el.isConnected) continue;
    if (c.type === 'greeting') c.el.textContent = greetingText(c.cfg.name);
    else {
      const o = { hour: '2-digit', minute: '2-digit', hour12: c.cfg.hour12 === 'true' }; if (c.cfg.seconds === 'true') o.second = '2-digit';
      c.time.textContent = now.toLocaleTimeString('de-DE', o);
      if (c.date) c.date.textContent = now.toLocaleDateString('de-DE', { weekday: 'long', day: 'numeric', month: 'long' });
    }
  }
}
setInterval(tick, 1000);

function infoWidgetEl(w) {
  const cfg = w.config || {};
  if (w.type === 'greeting') { const el = h('div', { class: 'big' }); state.refs.clock.push({ type: 'greeting', el, cfg }); return h('div', { class: 'iw' }, el); }
  if (w.type === 'datetime') { const time = h('div', { class: 'big' }); const date = cfg.date === 'false' ? null : h('div', { class: 'sub' });
    state.refs.clock.push({ type: 'datetime', el: time, time, date, cfg }); return h('div', { class: 'iw' }, h('div', null, time, date)); }
  const el = h('div', { class: 'iw' + (w.type === 'resources' ? ' res' : ''), 'data-w': w.id }, h('span', { class: 'sub' }, '…'));
  state.refs.info[w.id] = { el, type: w.type }; return el;
}

function applyInfoLive() {
  const live = state.live; if (!live) return;
  for (const [id, r] of Object.entries(state.refs.info)) {
    const res = live.info[id]; if (!res) continue;
    r.el.replaceChildren();
    if (res.error) { r.el.append(h('span', { class: 'err' }, '⚠ ' + res.error)); continue; }
    if (r.type === 'weather') { const st = res.stats[0]; r.el.append(h('span', { class: 'emoji' }, st.icon), h('div', null, h('div', { class: 'big' }, st.value), h('div', { class: 'sub', title: st.sub }, st.label))); }
    else for (const st of res.stats) {
      if (st.pct != null) r.el.append(h('div', { class: 'meter', title: st.sub || '' }, h('div', { class: 'lbl' }, st.label, h('b', null, st.value)), h('div', { class: 'bar' }, h('i', { class: st.tone, style: 'width:' + st.pct + '%' }))));
      else r.el.append(h('div', { class: 'meter' }, h('div', { class: 'lbl' }, st.label), h('div', { class: 'big', style: 'font-size:15px' }, st.value)));
    }
  }
}

function applyLive() {
  const live = state.live; if (!live) return;
  const sh = effSettings();
  for (const [id, r] of Object.entries(state.refs.svc)) {
    const st = live.status[id];
    if (r.dot) {
      if (st && sh.showStatus) {
        r.dot.className = 'dot ' + (st.state === 'up' ? 'up' : st.state === 'down' ? 'down' : '');
        const parts = [st.state === 'up' ? 'Online' : st.state === 'down' ? 'Nicht erreichbar' : 'Unbekannt']; if (st.ms) parts.push(st.ms + ' ms'); if (st.code) parts.push('HTTP ' + st.code); if (st.container) parts.push('Container: ' + st.container);
        r.dot.title = parts.join(' · ');
      } else r.dot.className = 'dot hide';
    }
    const res = live.widgets[id];
    if (res) { const el = statsEl(res); if (r.stats) r.stats.replaceWith(el); else r.card.append(el); r.stats = el; }
  }
  applyInfoLive();
}

async function refreshLive() {
  const d = state.data; if (!d || d.needsSetup || d.locked || document.hidden) return;
  try { state.live = await api('GET', '/api/live'); applyLive(); }
  catch (e) { if (e.status === 401) location.reload(); }
}
function startLive() { clearInterval(state.timer); refreshLive(); state.timer = setInterval(refreshLive, Math.max(10, state.data.settings.refresh) * 1000); }
document.addEventListener('visibilitychange', () => { if (!document.hidden) refreshLive(); });

// Drag & Drop (Bearbeitungsmodus)
let drag = null;
function clearDrop() { document.querySelectorAll('.dropbefore,.dropafter,.dropbeforev,.dropafterv,.dropswap,.dragover').forEach((x) => x.classList.remove('dropbefore', 'dropafter', 'dropbeforev', 'dropafterv', 'dropswap', 'dragover')); }
// Zone unter dem Mauszeiger: Rand = davor/danach einfügen, Mitte = Plätze tauschen
function zoneOf(e, el, kind) {
  const r = el.getBoundingClientRect();
  if (kind === 'grp') { const edge = Math.min(56, r.height * 0.25), y = e.clientY - r.top; return y < edge ? 'before' : y > r.height - edge ? 'after' : 'swap'; }
  const multi = el.parentElement.classList.contains('multi');
  const fy = (e.clientY - r.top) / r.height;
  if (!multi) return fy < 0.25 ? 'before' : fy > 0.75 ? 'after' : 'swap';
  const fx = (e.clientX - r.left) / r.width; // im Raster: links/rechts = seitlich einfügen, oben/unten = Platz zwischen den Zeilen
  if (fx < 0.2) return 'before'; if (fx > 0.8) return 'after';
  return fy < 0.28 ? 'beforev' : fy > 0.72 ? 'afterv' : 'swap';
}
function swapService(a, b) {
  commit((d) => {
    let la, lb; d.groups.forEach((g) => g.services.forEach((s, i) => { if (s.id === a) la = [g, i]; if (s.id === b) lb = [g, i]; }));
    if (!la || !lb) return; const t = la[0].services[la[1]]; la[0].services[la[1]] = lb[0].services[lb[1]]; lb[0].services[lb[1]] = t;
  }).catch((e) => toast(e.message, 'error'));
}
function swapGroup(a, b) {
  commit((d) => { const i = d.groups.findIndex((g) => g.id === a), j = d.groups.findIndex((g) => g.id === b); if (i < 0 || j < 0) return; [d.groups[i], d.groups[j]] = [d.groups[j], d.groups[i]]; }).catch((e) => toast(e.message, 'error'));
}
function moveService(id, toGid, beforeId, after) {
  commit((d) => {
    let svc; for (const g of d.groups) { const i = g.services.findIndex((s) => s.id === id); if (i >= 0) { svc = g.services.splice(i, 1)[0]; break; } }
    const tg = d.groups.find((g) => g.id === toGid); if (!svc || !tg) return;
    let idx = tg.services.length; if (beforeId) { const i = tg.services.findIndex((s) => s.id === beforeId); if (i >= 0) idx = after ? i + 1 : i; }
    tg.services.splice(idx, 0, svc);
  }).catch((e) => toast(e.message, 'error'));
}
function moveGroup(id, refId, after) {
  commit((d) => { const i = d.groups.findIndex((g) => g.id === id); const g = d.groups.splice(i, 1)[0]; let j = d.groups.findIndex((x) => x.id === refId); if (j < 0) j = d.groups.length - 1; d.groups.splice(after ? j + 1 : j, 0, g); }).catch((e) => toast(e.message, 'error'));
}

// ---- Live-Verschieben: die Kachel wandert beim Ziehen sofort an die neue Stelle, die anderen rutschen animiert zur Seite ----
function flip(selector, mutate) {
  const els = [...document.querySelectorAll(selector)];
  const first = new Map(els.map((x) => [x, x.getBoundingClientRect()]));
  mutate();
  for (const x of els) {
    if (x === drag.el) continue;
    const a = first.get(x), b = x.getBoundingClientRect(), dx = a.left - b.left, dy = a.top - b.top;
    if (dx || dy) x.animate([{ transform: `translate(${dx}px,${dy}px)` }, { transform: 'none' }], { duration: 220, easing: 'cubic-bezier(.2,.8,.2,1)' });
  }
  drag.t = performance.now();
}
function liveDragEnd(el) {
  const d = drag; el.classList.remove('dragging'); clearDrop();
  if (d && !d.done && d.origParent) flip(d.kind === 'svc' ? '.svc' : '.group[data-g]', () => d.origParent.insertBefore(d.el, d.origNext)); // abgebrochen: zurück an den Ursprung
  drag = null;
}
// Hysterese gegen Hin-und-her-Flackern: erst weiterschieben, wenn der Zeiger deutlich in die Nachbarkachel eingetaucht ist
function pastEdge(e, el, other, forward) {
  const er = el.getBoundingClientRect(), r = other.getBoundingClientRect();
  const vertical = Math.abs(r.top - er.top) > er.height * 0.5;
  const f = vertical ? (e.clientY - r.top) / r.height : (e.clientX - r.left) / r.width;
  return forward ? f > 0.3 : f < 0.7;
}
document.addEventListener('dragover', (e) => {
  if (!drag || !drag.el) return;
  e.preventDefault(); if (e.dataTransfer) e.dataTransfer.dropEffect = 'move';
  if (performance.now() - drag.t < 110) return;
  const t = e.target instanceof Element ? e.target : null; if (!t) return;
  const el = drag.el;
  if (drag.kind === 'svc') {
    const card = t.closest('.svc');
    if (card && card !== el) {
      let after;
      if (card.parentElement === el.parentElement) { after = !!(el.compareDocumentPosition(card) & Node.DOCUMENT_POSITION_FOLLOWING); if (!pastEdge(e, el, card, after)) return; }
      else { const r = card.getBoundingClientRect(); after = card.parentElement.classList.contains('multi') ? e.clientX > r.left + r.width / 2 : e.clientY > r.top + r.height / 2; }
      flip('.svc', () => card.parentElement.insertBefore(el, after ? card.nextSibling : card));
    } else if (!card) {
      const body = t.closest('.gbody'); if (!body) return;
      const btn = body.querySelector(':scope > .addsvc');
      const last = btn ? btn.previousElementSibling : body.lastElementChild;
      if (last !== el) flip('.svc', () => body.insertBefore(el, btn || null));
    }
  } else if (drag.kind === 'grp') {
    const grp = t.closest('.group[data-g]');
    if (grp && grp !== el) {
      const after = !!(el.compareDocumentPosition(grp) & Node.DOCUMENT_POSITION_FOLLOWING);
      if (!pastEdge(e, el, grp, after)) return;
      flip('.group[data-g]', () => grp.parentElement.insertBefore(el, after ? grp.nextSibling : grp));
    }
  }
});
document.addEventListener('drop', (e) => {
  if (!drag || !drag.el || drag.done) return;
  e.preventDefault(); const d = drag, el = d.el; d.done = true;
  if (d.kind === 'svc') {
    const gid = el.closest('.group').dataset.g; let nx = el.nextElementSibling; while (nx && !nx.classList.contains('svc')) nx = nx.nextElementSibling;
    moveService(d.id, gid, nx ? nx.dataset.id : null, false);
  } else {
    let nx = el.nextElementSibling; while (nx && !(nx.dataset && nx.dataset.g)) nx = nx.nextElementSibling;
    if (nx) moveGroup(d.id, nx.dataset.g, false);
    else { const ps = [...el.parentElement.children].filter((x) => x !== el && x.dataset && x.dataset.g); moveGroup(d.id, ps.length ? ps[ps.length - 1].dataset.g : d.id, true); }
  }
});

function serviceCard(g, s, edit) {
  const sh = effSettings();
  const dot = h('span', { class: 'dot hide' });
  const row = h('div', { class: 'row' }, edit ? h('span', { class: 'svcgrip', title: 'Ziehen zum Verschieben' }, ico('grip')) : null, iconBox(s.icon, s.name), h('div', { class: 'txt' }, h('div', { class: 'nm' }, s.name), sh.showDesc && s.description ? h('div', { class: 'ds' }, s.description) : null),
    (s.status.enabled || s.container) ? dot : null,
    edit ? h('div', { class: 'ctl' }, h('button', { class: 'tinybtn', title: 'Bearbeiten', onclick: () => serviceModal(g.id, s) }, ico('pencil')), h('button', { class: 'tinybtn del', title: 'Löschen', onclick: () => deleteService(s) }, ico('trash'))) : null);
  const attrs = { class: 'svc', 'data-s': [s.name, s.description, s.href, g.name].join(' ').toLowerCase(), 'data-id': s.id };
  let card;
  if (edit) {
    card = h('div', { ...attrs, draggable: true });
    card.addEventListener('dragstart', (e) => { e.stopPropagation(); drag = { kind: 'svc', id: s.id, el: card, origParent: card.parentElement, origNext: card.nextElementSibling, t: 0 }; e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', s.id); setTimeout(() => card.classList.add('dragging'), 0); });
    card.addEventListener('dragend', () => liveDragEnd(card));
  } else card = h('a', { ...attrs, href: s.href, target: s.target || '_blank', rel: 'noopener noreferrer' });
  card.append(row);
  state.refs.svc[s.id] = { card, dot: (s.status.enabled || s.container) ? dot : null, stats: null };
  if (s.widget && s.widget.type) { /* Werte kommen per Live-Abfrage */ }
  return card;
}

function groupEl(g, edit) {
  const body = h('div', { class: 'gbody' + (g.columns > 1 ? ' multi' : ''), style: `--gcols:${g.columns || 1}` }, g.services.map((s) => serviceCard(g, s, edit)));
  if (edit) {
    body.append(h('button', { class: 'btn addsvc', onclick: () => serviceModal(g.id) }, ico('plus'), 'Dienst hinzufügen'));
  }
  const grip = edit ? h('span', { class: 'tinybtn grab', title: 'Gruppe verschieben' }, ico('grip')) : null;
  const head = h('div', { class: 'ghead' }, grip,
    g.icon && g.icon.value ? h('img', { class: 'gi', src: iconSrc(g.icon), alt: '', onerror: (e) => e.target.remove() }) : null,
    h('h2', null, g.name), h('span', { class: 'cnt' }, String(g.services.length)),
    edit ? [h('button', { class: 'tinybtn', title: 'Gruppe bearbeiten', onclick: () => groupModal(g) }, ico('pencil')), h('button', { class: 'tinybtn del', title: 'Gruppe löschen', onclick: () => deleteGroup(g) }, ico('trash'))] : null,
    h('span', { class: 'chev', title: 'Ein-/ausklappen', onclick: () => { el.classList.toggle('collapsed'); const c = el.classList.contains('collapsed'); g.collapsed = c; try { localStorage.setItem('hb_c_' + g.id, c ? '1' : ''); } catch { /* ignorieren */ } } }, ico('chev')));
  let collapsed = g.collapsed; try { const l = localStorage.getItem('hb_c_' + g.id); if (l !== null) collapsed = l === '1'; } catch { /* ignorieren */ }
  const el = h('section', { class: 'group' + (collapsed ? ' collapsed' : ''), 'data-g': g.id }, head, body);
  if (edit) {
    grip.addEventListener('mousedown', () => { el.draggable = true; });
    el.addEventListener('dragstart', (e) => { if (e.target !== el) return; drag = { kind: 'grp', id: g.id, el, origParent: el.parentElement, origNext: el.nextElementSibling, t: 0 }; e.dataTransfer.effectAllowed = 'move'; e.dataTransfer.setData('text/plain', g.id); setTimeout(() => el.classList.add('dragging'), 0); });
    el.addEventListener('dragend', () => { el.draggable = false; liveDragEnd(el); });
  }
  return el;
}

function applyFilter() {
  const q = state.query.trim().toLowerCase(); let visible = 0;
  document.querySelectorAll('[data-s]').forEach((c) => { const m = !q || c.dataset.s.includes(q); const row = c.closest('.linkrow') || c; row.classList.toggle('hidden', !m); if (m) visible++; });
  document.querySelectorAll('.group[data-g],.group[data-bg]').forEach((g) => { const any = g.querySelectorAll('[data-s]:not(.hidden)').length; const total = g.querySelectorAll('[data-s]').length; g.classList.toggle('hidden', !!q && total > 0 && !any); });
  return visible;
}

// Gleitende Markierung hinter dem aktiven Reiter (startet an der Position des vorherigen)
function placeTabIndicator() {
  const bar = document.querySelector('.ctabs'); if (!bar) return;
  const ind = bar.querySelector('.ctind'), on = bar.querySelector('button.on'); if (!ind || !on) return;
  const from = state.tabFrom; state.tabFrom = null;
  const put = (x, w) => { ind.style.width = w + 'px'; ind.style.transform = `translateX(${x}px)`; };
  if (from) { ind.style.transition = 'none'; put(from.x, from.w); ind.getBoundingClientRect(); ind.style.transition = ''; }
  else ind.style.transition = 'none';
  put(on.offsetLeft, on.offsetWidth);
  if (!from) requestAnimationFrame(() => { ind.style.transition = ''; });
  on.scrollIntoView({ block: 'nearest', inline: 'nearest' });
}
window.addEventListener('resize', () => placeTabIndicator());

function renderApp() {
  const d = state.data, s = d.settings, edit = state.edit && d.authed;
  state.refs = { svc: {}, info: {}, clock: [] };
  const infos = h('div', { class: 'infos' }, d.info.map(infoWidgetEl));
  const top = h('div', { class: 'top' }, h('div', { class: 'brand' }, h('h1', null, s.title), s.subtitle ? h('p', null, s.subtitle) : null), infos);
  const q = h('input', { id: 'q', type: 'search', placeholder: 'Dienste durchsuchen oder im Web suchen …', autocomplete: 'off', value: state.query });
  // Beim Wechsel zwischen „leer“ und „Suche aktiv“ neu zeichnen (alle Reiter bzw. nur aktiver Reiter)
  const setQuery = (v) => { const was = !!state.query.trim(); state.query = v; if (was !== !!v.trim()) { renderApp(); refreshLive(); } else applyFilter(); };
  q.addEventListener('input', () => setQuery(q.value));
  q.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') { q.value = ''; setQuery(''); const nq = $('#q'); if (nq) nq.blur(); }
    if (e.key === 'Enter' && q.value.trim()) { const first = document.querySelector('a.svc:not(.hidden)'); if (first) window.open(first.href, first.target || '_blank', 'noopener'); else window.open(ENGINES[s.searchEngine] + encodeURIComponent(q.value.trim()), '_blank', 'noopener'); }
  });
  const tools = h('div', { class: 'tools' }, h('div', { class: 'search' }, ico('search'), q, h('kbd', null, '/')), h('div', { class: 'spacer' }),
    edit ? [h('button', { class: 'btn', onclick: () => groupModal() }, ico('plus'), h('span', { class: 't' }, 'Gruppe')), h('button', { class: 'btn icon', title: 'Einstellungen', onclick: () => settingsModal() }, ico('sliders'))] : null,
    d.authed ? h('button', { class: 'btn' + (edit ? ' on' : ''), onclick: () => { state.edit = !state.edit; renderApp(); refreshLive(); } }, ico('pencil'), h('span', { class: 't' }, edit ? 'Fertig' : 'Bearbeiten')) : null,
    h('div', { class: 'dwrap' }, h('div', { class: 'dsplit' },
      h('button', { class: 'btn icon', title: 'Hell/Dunkel', onclick: toggleTheme }, ico(currentTheme() === 'dark' ? 'sun' : 'moon')),
      h('button', { class: 'btn icon dsarrow' + (state.dmenu ? ' on' : ''), title: 'Design-Einstellungen', onclick: (e) => {
        e.stopPropagation(); state.dmenu = !state.dmenu; const w = e.currentTarget.closest('.dwrap'); const m = w.querySelector('.dmenu');
        if (m) m.remove(); if (state.dmenu) w.append(designMenu()); e.currentTarget.classList.toggle('on', state.dmenu); } }, ico('chev'))),
      state.dmenu ? designMenu() : null),
    d.authed ? h('button', { class: 'btn icon', title: 'Abmelden (' + d.user + ')', onclick: async () => { await api('POST', '/api/logout'); location.reload(); } }, ico('logout'))
             : h('button', { class: 'btn', onclick: loginModal }, ico('login'), h('span', { class: 't' }, 'Anmelden')));
  const tabNames = [...new Set(d.groups.map((g) => g.tab).filter(Boolean))];
  const hasUntabbed = d.groups.some((g) => !g.tab);
  if (hasUntabbed && tabNames.length) tabNames.unshift('Allgemein');
  if (tabNames.length) { let saved = ''; try { saved = localStorage.getItem('hb_tab') || ''; } catch { /* ignorieren */ } if (!tabNames.includes(state.tab)) state.tab = tabNames.includes(saved) ? saved : tabNames[0]; }
  const searching = !!state.query.trim(); // Suche läuft über alle Reiter
  const shown = tabNames.length && !searching ? d.groups.filter((g) => (g.tab || 'Allgemein') === state.tab) : d.groups;
  const anim = state.tabAnim; state.tabAnim = undefined; // nur beim Reiterwechsel animieren
  const groups = h('div', { class: 'groups' + (anim === undefined ? '' : anim > 0 ? ' slide-r' : anim < 0 ? ' slide-l' : ' slide-f') }, shown.map((g) => groupEl(g, edit)));
  const tabBar = tabNames.length && !searching ? h('div', { class: 'ctabs' }, h('span', { class: 'ctind' }), tabNames.map((t) => h('button', { type: 'button', class: t === state.tab ? 'on' : '', onclick: () => { if (t === state.tab) return; const old = document.querySelector('.ctabs button.on'); state.tabFrom = old ? { x: old.offsetLeft, w: old.offsetWidth } : null; state.tabAnim = tabNames.indexOf(t) > tabNames.indexOf(state.tab) ? 1 : -1; state.tab = t; try { localStorage.setItem('hb_tab', t); } catch { /* ignorieren */ } const hs = '#' + encodeURIComponent(t); if (location.hash !== hs) history.pushState(null, '', hs); renderApp(); refreshLive(); } }, t))) : null;
  let main;
  if (!d.groups.length) main = h('div', { class: 'empty' }, h('h3', null, 'Noch nichts hier'), h('p', null, d.authed ? 'Lege deine erste Gruppe an und füge Dienste hinzu.' : 'Melde dich an, um Dienste hinzuzufügen.'),
    d.authed ? h('button', { class: 'btn primary', onclick: () => groupModal() }, ico('plus'), 'Erste Gruppe anlegen') : null);
  else main = h('div', null, tabBar, edit ? h('div', { class: 'edithint' }, ico('grip'), 'Zum Verschieben Einträge oder Gruppen anfassen und ziehen: Die anderen rutschen beim Darüberfahren zur Seite, loslassen setzt die Kachel ab, Esc bricht ab.') : null, groups);
  const foot = effSettings().showFooter ? h('div', { class: 'foot' }, `Homeboard ${d.version} · `, h('a', { href: 'https://github.com/easyart', target: '_blank', rel: 'noopener noreferrer' }, 'GitHub')) : null;
  const sy = window.scrollY, sx = window.scrollX; // Scrollposition beim Neuzeichnen beibehalten
  const qHadFocus = document.activeElement && document.activeElement.id === 'q';
  $('#app').replaceChildren(h('div', { class: 'wrap' }, top, tools, main, foot));
  window.scrollTo(sx, sy);
  if (qHadFocus) { const nq = $('#q'); if (nq) { nq.focus(); nq.setSelectionRange(nq.value.length, nq.value.length); } }
  if (d.groups.length) applyFilter();
  placeTabIndicator();
  tick(); applyLive();
}

async function boot() {
  try {
    state.data = await api('GET', '/api/state'); applyTheme();
    for (const k of ['groups', 'bookmarks', 'info']) if (!Array.isArray(state.data[k])) state.data[k] = [];
    if (state.data.needsSetup) return renderAuth('setup');
    if (state.data.locked) return renderAuth('login');
    try { state.tab = decodeURIComponent(location.hash.slice(1)); } catch { state.tab = ''; } // Direktlink auf einen Reiter (#Name)
    renderApp(); startLive();
  } catch (e) { $('#app').replaceChildren(h('div', { class: 'authwrap' }, h('div', { class: 'auth' }, h('h1', null, 'Verbindungsfehler'), h('p', null, e.message)))); }
}
window.addEventListener('hashchange', () => { // Zurück-Taste / manuell geänderte Adresse
  if (!state.data || state.data.needsSetup || state.data.locked) return;
  try { state.tab = decodeURIComponent(location.hash.slice(1)); } catch { return; }
  state.tabAnim = 0;
  renderApp(); refreshLive();
});
boot();
