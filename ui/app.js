'use strict';
const token = location.hash.slice(1), $ = id => document.getElementById(id);
const CHARS = ['Estelle','Joshua','Schera','Olivier','Kloe','Agate','Tita','Zin'];
const ELEMENTS = {1:['Earth','#c99a5b'],2:['Water','#5fa8ec'],3:['Fire','#ee7352'],4:['Wind','#5fc08a'],5:['Time','#a58be0'],6:['Space','#ecd16a'],7:['Mirage','#c8d2e6']};
const QUARTZ = 'quartz';
const TYPES = {1:'Normal attack',2:'Craft',3:'S-Craft',4:'Art',[QUARTZ]:'Quartz'};
const TIERS = ['', '15%', '30%', '45%'], MOVE_TIERS = ['', '2', '4', '6'];
// skills holds quartz too, marked with cat QUARTZ, so both share editing, presets and search.
let S = {}, skills = [], byKey = {}, vals = {}, group = 'c0', type = 0, opened = null;

const clone = v => structuredClone(v);
const el = (tag, props = {}, ...kids) => { const n = Object.assign(document.createElement(tag), props); n.append(...kids); return n; };
const plain = t => t.replace(/<[^>]*>/g, '').trim();
const color = s => ELEMENTS[s.element]?.[1] ?? 'var(--brass)';
const grade = p => { let g = S.grades?.[0]?.text ?? ''; for (const x of S.grades ?? []) if (p >= x.power) g = x.text; return g; };

function diff(v, o) {
  const d = {};
  for (const f of ['power','cost','cast','delay','stun']) if (v[f] !== o[f]) d[f] = v[f];
  v.elements?.forEach((n, i) => { if (n !== o.elements[i]) (d.elements ??= {})[i + 1] = n; });
  for (const k in v.effects) if (v.effects[k] !== o.effects[k]) (d.effects ??= {})[k] = v.effects[k];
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
    const { effects, elements, status, ...rest } = e; Object.assign(v, rest);
    for (const [n, x] of Object.entries(elements ?? {})) if (v.elements) v.elements[n - 1] = x;
    for (const [key, n] of Object.entries(effects ?? {})) if (key in v.effects) v.effects[key] = n;
  }
  render();
  return missing;
}

let toastTimer;
function toast(msg, bad) {
  const t = $('toast'); t.textContent = msg; t.className = 'show' + (bad ? ' bad' : '');
  if (t.matches(':popover-open')) t.hidePopover(); t.showPopover(); // keeps it above an open window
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
  S = state; skills = [...state.skills ?? [], ...(state.quartz ?? []).map(q => ({ ...q, cat: QUARTZ, kind: QUARTZ, char: -1, effects: [] }))]; byKey = Object.fromEntries(skills.map(s => [s.key, s]));
  $('editor').hidden = !state.found; $('setup').hidden = state.found || !!state.error;
  for (const id of ['presetsBtn', 'restoreBtn', 'discardBtn', 'applyBtn']) $(id).hidden = !state.found;
  const n = $('notice'); n.hidden = true; n.replaceChildren();
  if (state.error) { n.hidden = false; n.append(el('span', { textContent: state.error }), el('button', { textContent: 'Try again', onclick: start })); return; }
  if (!state.found) { $('status').textContent = ''; return; }
  if (!keep) for (const s of skills) vals[s.key] = clone(s.game);
  if (state.lost) {
    n.hidden = false;
    n.append(el('span', { textContent: 'Your edits are no longer in the game. A game update or a Steam file check probably removed them.' }),
      el('button', { textContent: 'Load my edits', onclick: () => { const m = loadEdits(state.lost); n.hidden = true; toast(m ? `Loaded. ${m} ${m === 1 ? 'entry' : 'entries'} could not be found in this version.` : 'Loaded. Choose Apply to game to put them back.'); } }),
      el('button', { textContent: 'Dismiss', onclick: async () => { if (await call('/api/forget', {})) n.hidden = true; } }));
  }
  if (state.staleRanks) {
    n.hidden = false;
    n.append(el('span', { textContent: 'Some edited skills still show their old rank in the game. Close the game, then update them.' }),
      el('button', { textContent: 'Update ranks', onclick: async () => { const j = await call('/api/apply', allEdits(s => s.game)); if (j) { take(j, true); toast('Ranks updated. Start the game to see them.'); } } }));
  }
  render();
}

const inGroup = s => group === QUARTZ ? s.cat === QUARTZ : group === 'all' ? s.cat !== QUARTZ : (group === 'edited' ? !same(vals[s.key], s.orig) : group[0] === 'c' ? s.char == group.slice(1) : s.cat === 4 && s.element == group.slice(1));
function shown() {
  const q = $('search').value.trim().toLowerCase();
  const byElement = group === QUARTZ && !q;
  return skills.filter(s => (q ? (s.name + ' ' + (CHARS[s.char] ?? '')).toLowerCase().includes(q) : inGroup(s)) && (!type || (byElement ? s.element : s.cat) === type));
}

function renderRail() {
  const btn = (id, label, c, n) => {
    const b = el('button', { onclick: () => { group = id; $('search').value = ''; type = 0; opened = null; render(); $('scroll').scrollTop = 0; } }, label);
    if (n !== undefined) b.append(el('span', { textContent: n }));
    b.style.setProperty('--c', c); if (group === id && !$('search').value) { b.className = 'on'; b.setAttribute('aria-current', 'true'); } return b;
  };
  const h = t => el('h2', { textContent: t });
  $('rail').replaceChildren(btn('all', 'All skills', 'var(--dim)'), ...(S.quartz?.length ? [btn(QUARTZ, 'Quartz', 'var(--dim)')] : []), btn('edited', 'Edited', 'var(--dim)', Object.keys(allEdits()).length),
    h('Party'), ...CHARS.map((c, i) => btn('c' + i, c, 'var(--brass)')),
    h('Arts'), ...Object.entries(ELEMENTS).filter(([k]) => skills.some(s => s.cat === 4 && s.element == k)).map(([k, [n, c]]) => btn('e' + k, n, c)));
}
function renderTypes() {
  const artsOnly = group[0] === 'e' && group !== 'edited' && !$('search').value, party = group[0] === 'c' && !$('search').value;
  const mixed = $('search').value || group === 'edited', byElement = group === QUARTZ && !$('search').value;
  const kinds = [[1, 'Attacks'], [2, 'Crafts'], [3, 'S-Crafts'], [4, 'Arts'], [QUARTZ, 'Quartz']].filter(([k]) => !(party && k === 4) && (k !== QUARTZ || (mixed && S.quartz?.length)));
  $('types').hidden = artsOnly;
  $('types').replaceChildren(...[[0, 'All'], ...(byElement ? Object.entries(ELEMENTS).map(([k, [n]]) => [+k, n]) : kinds)]
    .map(([k, l]) => { const b = el('button', { textContent: l, className: type === k ? 'on' : '', onclick: () => { type = k; opened = null; render(); } }); b.setAttribute('aria-pressed', type === k); return b; }));
}
// One slider with its number box. get and set work on the skill's current values.
function slider({ label, get, set, orig, max, step = 1, limit = 9999, unit = '', note, marks, show, was: before }) {
  const id = 'f' + Math.random().toString(36).slice(2), lab = el('label', { htmlFor: id, textContent: label });
  const range = el('input', { type: 'range', id, min: 0, max, step }), track = el('div', { className: 'track' }, range);
  const was = el('span', { className: 'was' }); was.style.setProperty('--o', Math.min(1, orig / max)); track.prepend(was);
  const num = show ? el('span', { className: 'tier' }) : el('input', { type: 'number', min: 0, max: limit, step: 'any', required: true });
  if (!show) num.setAttribute('aria-label', label);
  const text = el('p', { className: 'note' }), f = el('div', { className: 'field' });
  if (marks) { const m = el('div', { className: 'marks' }); for (const g of marks) { const i = el('i', { textContent: g.text }); i.style.setProperty('--p', g.power / max); m.append(i); } f.append(m); }
  f.append(lab, track, num, text);
  const paint = skip => {
    const v = get(), changed = v !== orig;
    if (range !== skip) range.value = v;
    range.style.setProperty('--v', Math.min(1, v / max)); was.hidden = !changed;
    if (show) { num.textContent = show(v); range.setAttribute('aria-valuetext', show(v)); } else if (num !== skip) num.value = v;
    const parts = [note?.(v), changed && `Original: ${before ?? (show ? show(orig) : orig + unit)}`].filter(Boolean);
    text.textContent = parts.join('. '); text.hidden = !parts.length; f.classList.toggle('changed', changed);
  };
  const apply = (n, skip) => { set(n); paint(skip); touched(); };
  range.oninput = () => apply(+range.value, range);
  if (!show) { num.oninput = () => { if (num.validity.valid) apply(+num.value, num); }; num.onblur = () => paint(); }
  paint();
  return f;
}

function sliders(s) {
  if (s.cat === QUARTZ) return quartzSliders(s);
  const v = vals[s.key], o = s.orig, basic = el('section'), single = el('section'), groups = [];
  const field = (label, key, max, extra) => basic.append(slider({ label, get: () => v[key], set: n => v[key] = n, orig: o[key], max, ...extra }));
  if (s.kind === 'damage') field('Power', 'power', 500, { step: 5, limit: 99999, marks: S.grades.filter(g => !g.text.includes('+') && g.power !== 80) });
  if (s.kind === 'heal') field('Healing power', 'power', o.power * 4, { step: 50, limit: 99999 });
  if (s.cat !== 1) field(s.cat === 4 ? 'EP cost' : 'CP cost', 'cost', s.cat === 4 ? 400 : 200, { step: 5 });
  if (s.cat === 4) field('Cast time', 'cast', 150, { note: n => n ? '' : 'Instant' });
  field('Recovery time', 'delay', 200, { step: 5 });
  if (s.kind === 'damage' || o.stun) field('Stun', 'stun', 500, { step: 10, limit: 99999 });
  for (const e of s.effects) {
    const arrow = e.group === 'up' ? '↑' : '↓', tiers = /^MOV/.test(e.name) ? MOVE_TIERS : TIERS;
    // An effect with one value fits on a line of its own. The rest get a heading.
    const alone = e.params.length === 1, box = alone ? single : el('section', {}, el('h3', { textContent: e.name }));
    if (!alone) groups.push(box);
    for (const p of e.params) {
      const orig = o.effects[p.key], base = { get: () => v.effects[p.key], set: n => v.effects[p.key] = n, orig };
      const kinds = {
        chance: { label: 'Chance', max: Math.max(100, orig), step: 5, limit: 999, unit: '%' },
        turns: { label: 'Turns', max: 10, limit: 99, note: n => n ? '' : 'Uses the game\'s default', was: orig ? undefined : 'game\'s default' },
        delay: { label: 'Amount', max: 150, step: 5, limit: 999 },
        percent: { label: 'Amount (%)', max: 100, step: 5, limit: 999, unit: '%' },
        cp: { label: 'CP', max: 200, step: 5, limit: 999 },
        shield: { label: 'Strength', max: 5000, step: 100, limit: 99999 },
        // The game treats tier 0 and 1 alike, so 0 is shown as 1 and kept as 0 unless it is changed.
        tier: { label: 'Strength', max: 3, show: n => `${arrow.repeat(n || 1)} ${tiers[n || 1]}`, get: () => v.effects[p.key] || 1, set: n => v.effects[p.key] = n <= 1 && !orig ? 0 : Math.max(1, n), orig: orig || 1 },
      };
      const k = kinds[p.kind], one = { chance: `${e.name} chance`, percent: `${e.name} (%)` };
      box.append(slider({ ...base, ...k, label: alone ? one[p.kind] ?? e.name : k.label }));
    }
  }
  return [basic, single, ...groups].filter(x => x.children.length);
}

function quartzSliders(s) {
  const v = vals[s.key].elements, o = s.orig.elements, cols = [el('section'), el('section')];
  Object.values(ELEMENTS).forEach(([label, c], i) => {
    const f = slider({ label, get: () => v[i], set: n => v[i] = Math.round(n), orig: o[i], max: 10, limit: 99 });
    f.style.setProperty('--c', c); cols[i < 4 ? 0 : 1].append(f);
  });
  return cols;
}

function summary(s) {
  const v = vals[s.key];
  if (s.cat === QUARTZ) return v.elements.map((n, i) => n ? `${ELEMENTS[i + 1][0]} ${n}` : '').filter(Boolean).join(', ') || 'No elements';
  return s.effects.map(e => {
    const x = Object.fromEntries(e.params.map(p => [p.kind, v.effects[p.key]]));
    if (e.group === 'up' || e.group === 'down') return e.name.replace(/ (up|down)$/, '') + ' ' + (e.group === 'up' ? '↑' : '↓').repeat(x.tier || 1);
    if (e.group === 'ailment') return `${e.name} ${x.chance}%`;
    return e.name;
  }).join(', ');
}

function makeRow(s) {
  const r = el('div', { className: 'skill' }); r.dataset.key = s.key; r.style.setProperty('--c', color(s));
  const own = group[0] === 'c' && !$('search').value, who = s.char >= 0 ? CHARS[s.char] : ELEMENTS[s.element]?.[0] ?? '';
  const head = el('button', { className: 'head', type: 'button', onclick: () => toggle(s.key) },
    el('span', {}, el('b', { textContent: s.name }), el('small', { textContent: own ? TYPES[s.cat] : `${who} ${TYPES[s.cat].toLowerCase()}` })),
    el('span', { className: 'sum' }), el('span', { className: 'pow' }), el('span', { className: 'grade' }));
  r.append(head);
  return r;
}
function paintRow(s) {
  const r = $('rows').querySelector(`[data-key="${s.key}"]`); if (!r) return;
  const v = vals[s.key], isOpen = opened === s.key;
  r.classList.toggle('edited', !same(v, s.orig)); r.classList.toggle('open', isOpen);
  r.querySelector('.head').setAttribute('aria-expanded', isOpen);
  r.querySelector('.sum').textContent = r.querySelector('.sum').title = summary(s);
  r.querySelector('.pow').textContent = v.power === undefined || s.kind === 'none' ? '' : v.power;
  r.querySelector('.grade').textContent = s.kind === 'damage' ? grade(v.power) : s.kind === 'heal' ? 'HP' : '';
  const reset = r.querySelector('.reset'); if (reset) reset.disabled = same(v, s.orig);
}
function openBody(key) {
  const s = byKey[key], r = $('rows').querySelector(`[data-key="${key}"]`); if (!r) return;
  r.querySelector('.body')?.remove();
  const b = el('div', { className: 'body' });
  if (plain(s.desc)) b.append(el('p', { className: 'desc', textContent: plain(s.desc) }));
  b.append(el('div', { className: 'cols' }, ...sliders(s)),
    el('button', { type: 'button', className: 'reset', textContent: `Reset this ${s.cat === QUARTZ ? 'quartz' : 'skill'}`, onclick: () => { vals[key] = clone(s.orig); openBody(key); touched(); } }));
  r.append(b);
}
function toggle(key) {
  const old = opened; opened = old === key ? null : key;
  if (old) { $('rows').querySelector(`[data-key="${old}"] .body`)?.remove(); if (byKey[old]) paintRow(byKey[old]); }
  if (!opened) return;
  openBody(key); paintRow(byKey[key]);
  $('rows').querySelector(`[data-key="${key}"]`).scrollIntoView({ block: 'nearest' });
}
// Refreshes everything outside the sliders after a value changes.
function touched() { if (byKey[opened]) paintRow(byKey[opened]); paintTop(); renderRail(); }

// Such as "2 skills and 1 quartz".
function tally(list) {
  const q = list.filter(s => s.cat === QUARTZ).length, n = list.length - q;
  return [n && `${n} ${n === 1 ? 'skill' : 'skills'}`, q && `${q} quartz`].filter(Boolean).join(' and ');
}
function paintTop() {
  const changed = skills.filter(s => !same(vals[s.key], s.game)), inGame = skills.filter(s => !same(s.game, s.orig));
  const pending = changed.length, live = inGame.length;
  $('status').textContent = pending ? `${tally(changed)} not applied yet` : live ? `${tally(inGame)} edited in the game` : 'The game has its original values';
  $('applyBtn').disabled = $('discardBtn').disabled = !pending;
  $('restoreBtn').disabled = !live;
  window.onbeforeunload = pending ? e => e.preventDefault() : null;
}
function render() {
  renderRail(); renderTypes();
  const list = shown(); if (!list.some(s => s.key === opened)) opened = null;
  $('rows').replaceChildren(...list.map(makeRow)); if (opened) openBody(opened); list.forEach(paintRow);
  $('empty').hidden = !!list.length;
  $('empty').textContent = $('search').value ? `Nothing matches "${$('search').value}".` : group === 'edited' ? 'Nothing edited yet. Change a skill or quartz and it appears here.' : 'No skills of this type here.';
  renderBulk(list); paintTop();
}
const BULK = { power: 'power', cast: 'cast time', delay: 'recovery time', cost: 'cost' };
const BULK_START = { power: 150, cast: 0, delay: 50, cost: 50 };
const bulkList = (list, f) => list.filter(s => s.cat === QUARTZ ? false : f === 'power' ? s.kind !== 'none' : s.orig[f] > 0);
function renderBulk(list) {
  const f = $('bulkField'), was = f.value || 'power', usable = Object.keys(BULK).filter(k => bulkList(list, k).length);
  $('bulk').hidden = !usable.length; if (!usable.length) return;
  f.replaceChildren(...usable.map(k => el('option', { value: k, textContent: BULK[k] })));
  f.value = usable.includes(was) ? was : usable[0];
  if (f.value !== was) setPct(BULK_START[f.value]);
  const n = bulkList(list, f.value).length;
  $('bulkLabel').textContent = n === 1 ? 'of 1 skill shown to' : `of ${n} skills shown to`;
  $('bulkHint').textContent = f.value === 'cast' ? '% of original (0 is instant)' : '% of original';
}
function renderPresets() {
  const p = Object.entries(S.presets ?? {});
  $('presetList').replaceChildren(...p.map(([name, e]) => el('li', {}, el('span', { textContent: name }),
    el('button', { textContent: 'Load', onclick: () => { const m = loadEdits(e); $('presets').close(); toast(m ? `Loaded ${name}. ${m} ${m === 1 ? 'entry' : 'entries'} could not be found in this version.` : `Loaded ${name}. Choose Apply to game to use it.`); } }),
    el('button', { textContent: 'Delete', onclick: async () => { const j = await call('/api/preset', { name, delete: true }); if (j) { take(j, true); renderPresets(); } } }))));
}

$('search').oninput = () => { opened = null; render(); };
$('bulk').onsubmit = e => {
  e.preventDefault(); const f = $('bulkField').value, pct = +$('pct').value, list = bulkList(shown(), f);
  for (const s of list) vals[s.key][f] = Math.min(f === 'power' ? 99999 : 9999, Math.round(s.orig[f] * pct / 100));
  render(); toast(`Set ${BULK[f]} of ${list.length} ${list.length === 1 ? 'skill' : 'skills'} to ${pct}% of original.`);
};
function setPct(n) { $('pct').value = $('pctRange').value = n; paintPct(); }
function paintPct() { $('pctRange').style.setProperty('--v', Math.min(1, $('pct').value / 300)); }
$('pctRange').oninput = () => setPct(+$('pctRange').value);
$('pct').oninput = () => { $('pctRange').value = $('pct').value; paintPct(); };
$('bulkField').onchange = () => { setPct(BULK_START[$('bulkField').value]); renderBulk(shown()); };
$('applyBtn').onclick = async () => {
  $('applyBtn').disabled = true; const j = await call('/api/apply', allEdits());
  if (j) { take(j); toast('Applied to the game. If it is open, restart it to see the changes.'); } else paintTop();
};
$('discardBtn').onclick = () => { for (const s of skills) vals[s.key] = clone(s.game); render(); toast('Changes discarded.'); };
$('restoreBtn').onclick = async () => {
  if (!await ask('Restore original values?', 'Every skill and quartz goes back to how it was before your first edit. Saved presets are kept.', 'Restore originals')) return;
  const j = await call('/api/restore', {}); if (j) { take(j); toast('Original values restored.'); }
};
$('presetsBtn').onclick = () => { renderPresets(); $('presets').showModal(); };
$('presetsClose').onclick = () => $('presets').close();
$('presetForm').onsubmit = async e => {
  e.preventDefault(); const name = $('presetName').value.trim(); if (!name) return;
  const j = await call('/api/preset', { name, edits: allEdits() }); if (j) { S.presets = j.presets; $('presetName').value = ''; renderPresets(); toast(`Saved ${name}.`); }
};
function renderSettings() {
  $('folder').value = S.path ?? ''; $('folderAuto').hidden = !S.customPath;
  $('gameVersion').textContent = S.gameVersion || (S.found ? 'Not stated in the game files' : 'Game not found');
  $('appVersion').textContent = S.appVersion; $('backupsPath').textContent = S.backups;
}
async function changeFolder(path) {
  if (S.found && skills.some(s => !same(vals[s.key], s.game))) { toast('Apply or discard your changes first, then change the folder.', true); return; }
  const j = await call('/api/path', { path });
  if (j) { take(j); renderSettings(); toast(j.found ? 'Game folder changed.' : 'Steam does not have the game. Enter its folder instead.', !j.found); }
}
$('settingsBtn').onclick = () => { renderSettings(); $('settings').showModal(); };
$('settingsClose').onclick = () => $('settings').close();
$('folderForm').onsubmit = e => { e.preventDefault(); changeFolder($('folder').value); };
$('folderAuto').onclick = () => changeFolder('');
$('openBackups').onclick = () => call('/api/open-backups', {});
$('pathForm').onsubmit = async e => { e.preventDefault(); const j = await call('/api/path', { path: $('path').value }); if (j) take(j); };
async function start() { const j = await call('/api/state'); if (j) take(j); }
paintPct();
new EventSource('/alive?t=' + token);
start();
