'use strict';
const token = location.hash.slice(1), $ = id => document.getElementById(id);
const CHARS = ['Estelle','Joshua','Schera','Olivier','Kloe','Agate','Tita','Zin'];
const ELEMENTS = {1:['Earth','#c99a5b'],2:['Water','#5fa8ec'],3:['Fire','#ee7352'],4:['Wind','#5fc08a'],5:['Time','#a58be0'],6:['Space','#ecd16a'],7:['Mirage','#c8d2e6']};
const TYPES = {1:'Normal attack',2:'Craft',3:'S-Craft',4:'Art'};
const MAX = 500;
let S = {}, skills = [], byKey = {}, vals = {}, group = 'c0', type = 0, sel = null;

const clone = v => structuredClone(v);
const el = (tag, props = {}, ...kids) => { const n = Object.assign(document.createElement(tag), props); n.append(...kids); return n; };
const plain = t => t.replace(/<[^>]*>/g, '').trim();
const color = s => ELEMENTS[s.element]?.[1] ?? 'var(--brass)';
const grade = p => { let g = S.grades?.[0]?.text ?? ''; for (const x of S.grades ?? []) if (p >= x.power) g = x.text; return g; };

function diff(v, o) {
  const d = {};
  for (const f of ['power','cost','cast','delay','stun']) if (v[f] !== o[f]) d[f] = v[f];
  v.status.forEach((x, i) => { if (x.value !== o.status[i].value) (d.status ??= {})[x.slot] = x.value; });
  return d;
}
const same = (a, b) => !Object.keys(diff(a, b)).length;
function allEdits(from = s => vals[s.key]) {
  const out = {};
  for (const s of skills) { const d = diff(from(s), s.orig); if (Object.keys(d).length) out[s.key] = d; }
  return out;
}
function loadEdits(edits) {
  let missing = 0;
  for (const s of skills) vals[s.key] = clone(s.orig);
  for (const [k, e] of Object.entries(edits ?? {})) {
    const v = vals[k]; if (!v) { missing++; continue; }
    const { status, ...rest } = e; Object.assign(v, rest);
    for (const [slot, n] of Object.entries(status ?? {})) { const x = v.status.find(x => x.slot == slot); if (x) x.value = n; }
  }
  render();
  return missing;
}

let toastTimer;
function toast(msg, bad) {
  const t = $('toast'); t.textContent = msg; t.className = 'show' + (bad ? ' bad' : '');
  clearTimeout(toastTimer); toastTimer = setTimeout(() => t.className = bad ? 'bad' : '', bad ? 9000 : 3500);
}
async function call(path, body) {
  let r, j;
  try {
    r = await fetch(path, { method: body === undefined ? 'GET' : 'POST', headers: { 'X-Token': token }, body: body === undefined ? undefined : JSON.stringify(body) });
    j = await r.json();
  } catch { toast('The app has closed. Start Sky Skill Editor again.', true); return null; }
  if (!r.ok) { toast(j.error, true); return null; }
  return j;
}
function ask(title, text, yes) {
  const d = $('confirm'); d.querySelector('h2').textContent = title; d.querySelector('p').textContent = text;
  const [no, ok] = d.querySelectorAll('button'); ok.textContent = yes; d.returnValue = 'no'; d.showModal();
  return new Promise(res => { no.onclick = () => d.close('no'); ok.onclick = () => d.close('yes'); d.onclose = () => res(d.returnValue === 'yes'); });
}

function take(state, keep) {
  $('toast').className = '';
  S = state; skills = state.skills ?? []; byKey = Object.fromEntries(skills.map(s => [s.key, s]));
  $('editor').hidden = !state.found; $('setup').hidden = state.found || !!state.error;
  document.querySelector('.top .actions').hidden = !state.found;
  const n = $('notice'); n.hidden = true; n.replaceChildren();
  if (state.error) { n.hidden = false; n.append(el('span', { textContent: state.error }), el('button', { textContent: 'Try again', onclick: start })); return; }
  if (!state.found) { $('status').textContent = ''; return; }
  if (!keep) for (const s of skills) vals[s.key] = clone(s.game);
  if (state.lost) {
    n.hidden = false;
    n.append(el('span', { textContent: 'Your edits are no longer in the game. A game update or a Steam file check probably removed them.' }),
      el('button', { textContent: 'Load my edits', onclick: () => { const m = loadEdits(state.lost); n.hidden = true; toast(m ? `Loaded. ${m} skills no longer exist in this version.` : 'Loaded. Choose Apply to game to put them back.'); } }),
      el('button', { textContent: 'Dismiss', onclick: async () => { if (await call('/api/forget', {})) n.hidden = true; } }));
  }
  if (!byKey[sel]) sel = null;
  render();
}

const inGroup = s => group === 'all' || (group === 'edited' ? !same(vals[s.key], s.orig) : group[0] === 'c' ? s.char == group.slice(1) : s.cat === 4 && s.element == group.slice(1));
function shown() {
  const q = $('search').value.trim().toLowerCase();
  return skills.filter(s => (q ? (s.name + ' ' + (CHARS[s.char] ?? '')).toLowerCase().includes(q) : inGroup(s)) && (!type || s.cat === type));
}

function renderRail() {
  const btn = (id, label, c, n) => {
    const b = el('button', { onclick: () => { group = id; $('search').value = ''; type = 0; sel = null; render(); $('scroll').scrollTop = 0; } }, label);
    if (n !== undefined) b.append(el('span', { textContent: n }));
    b.style.setProperty('--c', c); if (group === id && !$('search').value) { b.className = 'on'; b.setAttribute('aria-current', 'true'); } return b;
  };
  const h = t => el('h2', { textContent: t });
  $('rail').replaceChildren(btn('all', 'All skills', 'var(--dim)'), btn('edited', 'Edited', 'var(--dim)', Object.keys(allEdits()).length),
    h('Party'), ...CHARS.map((c, i) => btn('c' + i, c, 'var(--brass)')),
    h('Arts'), ...Object.entries(ELEMENTS).filter(([k]) => skills.some(s => s.cat === 4 && s.element == k)).map(([k, [n, c]]) => btn('e' + k, n, c)));
}
function renderTypes() {
  const artsOnly = group[0] === 'e' && group !== 'edited' && !$('search').value, party = group[0] === 'c' && !$('search').value;
  $('types').hidden = artsOnly;
  $('types').replaceChildren(...[[0, 'All'], [1, 'Attacks'], [2, 'Crafts'], [3, 'S-Crafts'], [4, 'Arts']].filter(([k]) => !(party && k === 4))
    .map(([k, l]) => { const b = el('button', { textContent: l, className: type === k ? 'on' : '', onclick: () => { type = k; sel = null; render(); } }); b.setAttribute('aria-pressed', type === k); return b; }));
}
const pos = (p, max) => Math.min(1, p / max);
const sliderMax = s => s.kind === 'heal' ? s.orig.power * 4 : MAX;

function makeRow(s) {
  const v = vals[s.key], r = el('div', { className: 'row skill' }); r.dataset.key = s.key; r.style.setProperty('--c', color(s));
  const who = s.char >= 0 ? CHARS[s.char] : ELEMENTS[s.element]?.[0] ?? '';
  const name = el('div', { className: 'name', title: s.name }, el('b', { textContent: s.name }), el('small', { textContent: group[0] === 'c' && !$('search').value ? TYPES[s.cat] : `${who} ${TYPES[s.cat].toLowerCase()}` }));
  r.append(name);
  r.onclick = () => select(s.key);
  if (s.kind === 'none') { r.append(el('span', { className: 'none', textContent: 'No power value. Edit its cost and timing on the right.' })); return r; }
  const max = sliderMax(s), t = el('div', { className: 'track' });
  if (s.kind === 'damage') for (const g of S.grades.filter(g => !g.text.includes('+'))) { const i = el('i'); i.style.setProperty('--p', g.power / MAX); t.append(i); }
  const was = el('span', { className: 'was', title: `Original: ${s.orig.power}` }); was.style.setProperty('--o', pos(s.orig.power, max));
  const range = el('input', { type: 'range', min: 0, max, step: s.kind === 'heal' ? 50 : 5 }); range.setAttribute('aria-label', s.name + ' power');
  t.append(was, range);
  const num = el('input', { type: 'number', min: 0, max: 99999, step: 1, required: true }); num.setAttribute('aria-label', s.name + ' power');
  range.oninput = () => { v.power = +range.value; select(s.key); changed(s.key); };
  num.onfocus = () => select(s.key);
  num.oninput = () => { if (num.validity.valid) { v.power = +num.value; changed(s.key, num); } };
  num.onblur = () => changed(s.key);
  r.append(t, num, el('span', { className: 'grade' }));
  return r;
}
function paintRow(s, skip) {
  const r = $('rows').querySelector(`[data-key="${s.key}"]`); if (!r) return;
  const v = vals[s.key];
  r.classList.toggle('on', sel === s.key); r.classList.toggle('edited', !same(v, s.orig));
  if (s.kind === 'none') return;
  const range = r.querySelector('[type=range]'), num = r.querySelector('[type=number]');
  range.value = v.power; range.style.setProperty('--v', pos(v.power, sliderMax(s)));
  if (num !== skip) num.value = v.power;
  r.querySelector('.grade').textContent = s.kind === 'damage' ? grade(v.power) : 'HP';
}
function paintTop() {
  const pending = skills.filter(s => !same(vals[s.key], s.game)).length;
  const live = skills.filter(s => !same(s.game, s.orig)).length;
  $('status').textContent = pending ? `${pending} ${pending === 1 ? 'skill' : 'skills'} not applied yet` : live ? `${live} edited ${live === 1 ? 'skill' : 'skills'} in the game` : 'The game has its original values';
  $('applyBtn').disabled = $('discardBtn').disabled = !pending;
  $('restoreBtn').disabled = !live;
  window.onbeforeunload = pending ? e => e.preventDefault() : null;
}
function select(key) {
  if (sel === key) return; const old = sel; sel = key;
  for (const k of [old, key]) if (byKey[k]) paintRow(byKey[k], document.activeElement);
  renderDetail();
}
function changed(key, skip) {
  paintRow(byKey[key], skip); paintTop(); renderRail();
  if (!$('detail').contains(document.activeElement)) renderDetail(); else paintDetail();
}
let fields = [];
function renderDetail() {
  const s = byKey[sel], d = $('detail'); fields = [];
  if (!s) { d.replaceChildren(el('p', { className: 'sub', textContent: 'Choose a skill to edit its cost, timing, stun and status chances.' })); return; }
  const v = vals[s.key], unit = s.cat === 4 ? 'EP' : 'CP';
  const add = (label, get, set, max, note = '') => {
    const id = 'f' + fields.length, inp = el('input', { type: 'number', id, min: 0, max, step: label === 'Stun' ? 'any' : 1, required: true });
    const small = el('small'), f = el('div', { className: 'field' }, el('label', { htmlFor: id, textContent: label }), inp, small);
    inp.oninput = () => { if (inp.validity.valid) { set(v, +inp.value); changed(s.key); } };
    inp.onblur = () => { inp.value = get(v); };
    fields.push({ inp, small, f, get, o: get(s.orig), note }); return f;
  };
  const list = [];
  if (s.kind !== 'none') list.push(add(s.kind === 'heal' ? 'Healing power' : 'Power', x => x.power, (x, n) => x.power = n, 99999));
  list.push(add(unit + ' cost', x => x.cost, (x, n) => x.cost = n, 9999));
  if (s.cat === 4) list.push(add('Cast time', x => x.cast, (x, n) => x.cast = n, 9999, 'lower is faster'));
  list.push(add('Delay after use', x => x.delay, (x, n) => x.delay = n, 9999, 'lower is faster'));
  if (s.kind === 'damage' || s.orig.stun) list.push(add('Stun', x => x.stun, (x, n) => x.stun = n, 99999));
  s.orig.status.forEach((st, i) => list.push(add(st.name + ' chance %', x => x.status[i].value, (x, n) => x.status[i].value = n, 999)));
  const who = s.char >= 0 ? `${CHARS[s.char]}'s ${TYPES[s.cat].toLowerCase()}` : `${ELEMENTS[s.element]?.[0] ?? ''} art. Enemies have their own versions, so they aren't affected.`;
  d.replaceChildren(el('h2', { textContent: s.name }), el('p', { className: 'sub', textContent: who }), ...(plain(s.desc) ? [el('p', { className: 'desc', textContent: plain(s.desc) })] : []), ...list,
    el('button', { id: 'resetOne', textContent: 'Reset this skill', onclick: () => { vals[s.key] = clone(s.orig); render(); } }));
  paintDetail();
}
function paintDetail() {
  const s = byKey[sel]; if (!s) return; const v = vals[s.key];
  for (const x of fields) {
    const n = x.get(v), ch = n !== x.o; if (x.inp !== document.activeElement) x.inp.value = n;
    x.f.classList.toggle('changed', ch); x.small.textContent = ch ? `Original ${x.o}` : x.note || 'Original';
  }
  $('resetOne').disabled = same(v, s.orig);
}
function render() {
  renderRail(); renderTypes();
  const list = shown(); if (!list.some(s => s.key === sel)) sel = list[0]?.key ?? null;
  $('rows').replaceChildren(...list.map(makeRow)); list.forEach(s => paintRow(s));
  $('ruler').hidden = !list.length; $('empty').hidden = !!list.length;
  $('empty').textContent = $('search').value ? `No skills match "${$('search').value}".` : group === 'edited' ? 'No edited skills yet. Change a skill and it appears here.' : 'No skills of this type here.';
  renderBulk(list);
  $('marks').replaceChildren(...S.grades.filter(g => !g.text.includes('+')).map(g => { const i = el('i', { textContent: g.text, title: `${g.text} starts at ${g.power}` }); i.style.setProperty('--p', g.power / MAX); return i; }));
  paintTop(); renderDetail();
}
const BULK = { power: 'power', cast: 'cast time', delay: 'delay', cost: 'cost' };
const BULK_START = { power: 150, cast: 0, delay: 50, cost: 50 };
const bulkList = (list, f) => list.filter(s => f === 'power' ? s.kind !== 'none' : s.orig[f] > 0);
function renderBulk(list) {
  const f = $('bulkField'), was = f.value || 'power', usable = Object.keys(BULK).filter(k => bulkList(list, k).length);
  $('bulk').hidden = !usable.length; if (!usable.length) return;
  f.replaceChildren(...usable.map(k => el('option', { value: k, textContent: BULK[k] })));
  f.value = usable.includes(was) ? was : usable[0];
  if (f.value !== was) $('pct').value = BULK_START[f.value];
  const n = bulkList(list, f.value).length;
  $('bulkLabel').textContent = n === 1 ? 'of 1 skill shown to' : `of ${n} skills shown to`;
  $('bulkHint').textContent = f.value === 'cast' ? '% of original (0 is instant)' : '% of original';
}
function renderPresets() {
  const p = Object.entries(S.presets ?? {});
  $('presetList').replaceChildren(...p.map(([name, e]) => el('li', {}, el('span', { textContent: name }),
    el('button', { textContent: 'Load', onclick: () => { const m = loadEdits(e); $('presets').close(); toast(m ? `Loaded ${name}. ${m} skills no longer exist in this version.` : `Loaded ${name}. Choose Apply to game to use it.`); } }),
    el('button', { textContent: 'Delete', onclick: async () => { const j = await call('/api/preset', { name, delete: true }); if (j) { take(j, true); renderPresets(); } } }))));
}

$('search').oninput = () => { sel = null; render(); };
$('bulk').onsubmit = e => {
  e.preventDefault(); const f = $('bulkField').value, pct = +$('pct').value, list = bulkList(shown(), f);
  for (const s of list) vals[s.key][f] = Math.min(f === 'power' ? 99999 : 9999, Math.round(s.orig[f] * pct / 100));
  render(); toast(`Set ${BULK[f]} of ${list.length} ${list.length === 1 ? 'skill' : 'skills'} to ${pct}% of original.`);
};
$('bulkField').onchange = () => { $('pct').value = BULK_START[$('bulkField').value]; renderBulk(shown()); };
$('applyBtn').onclick = async () => {
  $('applyBtn').disabled = true; const j = await call('/api/apply', allEdits());
  if (j) { take(j); toast('Applied to the game. If it is open, restart it to see the changes.'); } else paintTop();
};
$('discardBtn').onclick = () => { for (const s of skills) vals[s.key] = clone(s.game); render(); toast('Changes discarded.'); };
$('restoreBtn').onclick = async () => {
  if (!await ask('Restore original values?', 'Every skill goes back to how it was before your first edit. Saved presets are kept.', 'Restore originals')) return;
  const j = await call('/api/restore', {}); if (j) { take(j); toast('Original values restored.'); }
};
$('presetsBtn').onclick = () => { renderPresets(); $('presets').showModal(); };
$('presetsClose').onclick = () => $('presets').close();
$('presetForm').onsubmit = async e => {
  e.preventDefault(); const name = $('presetName').value.trim(); if (!name) return;
  const j = await call('/api/preset', { name, edits: allEdits() }); if (j) { S.presets = j.presets; $('presetName').value = ''; renderPresets(); toast(`Saved ${name}.`); }
};
$('pathForm').onsubmit = async e => { e.preventDefault(); const j = await call('/api/path', { path: $('path').value }); if (j) take(j); };
async function start() { const j = await call('/api/state'); if (j) take(j); }
new EventSource('/alive?t=' + token);
start();
