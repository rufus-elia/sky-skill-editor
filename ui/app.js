'use strict';
const token = location.hash.slice(1), $ = id => document.getElementById(id);
const CHARS = ['Estelle','Joshua','Schera','Olivier','Kloe','Agate','Tita','Zin'];
const ELEMENTS = {1:['Earth','#c99a5b'],2:['Water','#5fa8ec'],3:['Fire','#ee7352'],4:['Wind','#5fc08a'],5:['Time','#a58be0'],6:['Space','#ecd16a'],7:['Mirage','#c8d2e6']};
const QUARTZ = 'quartz';
const TYPES = {1:'Normal attack',2:'Craft',3:'S-Craft',4:'Art',[QUARTZ]:'Quartz'};
const PER_CENT = ['ACC', 'EVA', 'AEV', 'CRT'];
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
  if (v.slots && sorted(v.slots) !== sorted(o.slots)) d.slots = filled(v.slots);
  v.flats?.forEach((n, i) => { if (n !== o.flats[i]) (d.flats ??= {})[flatStats()[i].name] = n; });
  for (const k in v.effects) if (v.effects[k] !== o.effects[k]) (d.effects ??= {})[k] = v.effects[k];
  return d;
}
// The effects of a quartz: ID and three values each. An ID of 0 is a free slot.
const filled = slots => slots.filter(e => e[0]);
const sorted = slots => String(filled(slots).sort((a, b) => a[0] - b[0])); // their order makes no difference
const flatStats = () => S.quartzChoices?.stats ?? [];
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
    const { effects, elements, slots, flats, status, ...rest } = e; Object.assign(v, rest);
    if (slots && S.quartzChoices && v.slots) v.slots = clone(slots);
    flatStats().forEach((f, i) => { if (flats?.[f.name] !== undefined && v.flats) v.flats[i] = flats[f.name]; });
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
function slider({ label, get, set, orig, max, min = 0, step = 1, limit = 9999, unit = '', note, marks, show, was: before }) {
  const part = v => Math.max(0, Math.min(1, (v - min) / (max - min)));
  const id = 'f' + Math.random().toString(36).slice(2), lab = el('label', { htmlFor: id, textContent: label });
  const range = el('input', { type: 'range', id, min, max, step }), track = el('div', { className: 'track' }, range);
  const was = el('span', { className: 'was' }); was.style.setProperty('--o', part(orig ?? 0)); track.prepend(was);
  const num = show ? el('span', { className: 'tier' }) : el('input', { type: 'number', min, max: limit, step: 'any', required: true });
  if (!show) num.setAttribute('aria-label', label);
  const text = el('p', { className: 'note' }), f = el('div', { className: 'field' });
  if (marks) { const m = el('div', { className: 'marks' }); for (const g of marks) { const i = el('i', { textContent: g.text }); i.style.setProperty('--p', g.power / max); m.append(i); } f.append(m); }
  f.append(lab, track, num, text);
  const paint = skip => {
    const v = get(), changed = orig !== undefined && v !== orig; // no original: it was added
    if (range !== skip) range.value = v;
    range.style.setProperty('--v', part(v)); was.hidden = !changed;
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
    // How long the game lets an ailment last if no turns are set (t_condition_info.tbl).
    const usual = e.group === 'ailment' ? `, ${e.name === 'Poison' ? 6 : 2} turns` : '';
    for (const p of e.params) {
      const orig = o.effects[p.key], base = { get: () => v.effects[p.key], set: n => v.effects[p.key] = n, orig };
      const kinds = {
        chance: { label: 'Chance', max: Math.max(100, orig), step: 5, limit: 999, unit: '%' },
        turns: { label: 'Turns', max: 10, limit: 99, note: n => n ? '' : `Uses the game's default${usual}`, was: orig ? undefined : `game's default${usual}` },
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
  return [...cols, ...(S.quartzChoices ? quartzEffects(s) : [])];
}

// What a quartz does: a section per effect it has, and one per flat stat.
function quartzEffects(s) {
  const v = vals[s.key], o = s.orig, limits = S.quartzChoices.limits;
  const box = (name, own, remove, fields) => {
    const b = el('button', { type: 'button', className: 'remove', textContent: 'Remove', onclick: () => { remove(); openBody(s.key); touched(); } });
    b.setAttribute('aria-label', `Remove ${name}`);
    return el('section', {}, el('div', { className: 'effect' + (own ? '' : ' added') }, el('h3', { textContent: name }), ...(own ? [] : [el('small', { textContent: 'Added' })]), b), ...fields);
  };
  const effects = filled(v.slots).map(e => {
    const def = S.quartzChoices.effects.find(x => x.id === e[0]), was = o.slots.find(x => x[0] === e[0]), name = def?.name ?? `Effect ${e[0]}`;
    const usual = /^Inflict/.test(name) ? `, ${/Poison/.test(name) ? 6 : 2} turns` : '';
    const kinds = {
      percent: { label: 'Amount (%)', max: 100, step: 5, unit: '%' },
      chance: { label: 'Chance', max: 100, step: 5, unit: '%' },
      turns: { label: 'Turns', max: 10, note: n => n ? '' : `Uses the game's default${usual}`, was: was && !was[2] ? `game's default${usual}` : undefined },
      delay: { label: 'Amount', max: 100, step: 5 },
      normal: { label: 'Of normal (%)', max: 100, step: 5, unit: '%', note: n => n ? '' : 'Instant' },
      less: { label: 'Less (%)', max: 100, step: 5, unit: '%', note: n => n === 100 ? 'Arts are free' : '' },
      meters: { label: 'Range (m)', max: 20, unit: ' m' },
      bp: { label: 'Amount', max: 1000, step: 10, note: n => `${n / 100}% of the maximum each time`, was: was && `${was[1] / 100}%` },
      seconds: { label: 'Every (seconds)', max: 30 },
      tier: { label: 'Strength', max: 3, show: n => `${'↑'.repeat(n || 1)} ${(/^MOV/.test(name) ? MOVE_TIERS : TIERS)[n || 1]}`, get: () => e[3] || 1, set: n => e[3] = n <= 1 && !was?.[3] ? 0 : Math.max(1, n), orig: was && (was[3] || 1) },
    };
    return box(name, was, () => { v.slots = filled(v.slots).filter(x => x !== e); }, (def?.params ?? []).map(p => slider({ get: () => e[p.index], set: n => e[p.index] = Math.round(n),
      orig: was?.[p.index], min: limits[p.kind][0], limit: limits[p.kind][1], ...kinds[p.kind], max: Math.max(kinds[p.kind].max, was?.[p.index] ?? 0, p.start) })));
  });
  const stats = flatStats().map((f, i) => v.flats[i] ? box(f.name, o.flats[i], () => { v.flats[i] = 0; }, [slider({ label: PER_CENT.includes(f.name) ? 'Amount (%)' : 'Amount',
    get: () => v.flats[i], set: n => { v.flats[i] = Math.round(n); }, orig: o.flats[i] || undefined, max: { HP: 5000, EP: 500, STR: 500, DEF: 500, ATS: 500, ADF: 500, MOV: 10 }[f.name] ?? 100, step: /^(HP|EP)$/.test(f.name) ? 10 : 1, limit: f.max })]) : null).filter(Boolean);
  return [...effects, ...stats];
}

// The list to add an effect from.
function effectAdder(s) {
  const v = vals[s.key], c = S.quartzChoices, has = new Set(filled(v.slots).map(e => e[0])), free = c.slots - has.size;
  const pick = el('select', {}, el('option', { value: '', textContent: 'Add effect' })); pick.setAttribute('aria-label', 'Add an effect to this quartz');
  const groups = c.effects.reduce((g, e) => ((g[e.group] ??= []).push(e), g), {});
  for (const [name, list] of Object.entries(groups)) pick.append(el('optgroup', { label: free ? name : `${name} (no slot free)` }, ...list.filter(e => !has.has(e.id)).map(e => el('option', { value: e.id, textContent: e.name, disabled: !free }))));
  pick.append(el('optgroup', { label: 'Fixed amounts (need no slot)' }, ...flatStats().map((f, i) => [f, i]).filter(([, i]) => !v.flats[i]).map(([f, i]) => el('option', { value: `flat${i}`, textContent: f.name }))));
  pick.onchange = () => {
    const flat = pick.value.match(/^flat(\d+)$/);
    if (flat) { const f = flatStats()[flat[1]]; v.flats[flat[1]] = s.orig.flats[flat[1]] || { HP: 500, EP: 50, MOV: 1, SPD: 5, ACC: 5, EVA: 5, AEV: 5, CRT: 5 }[f.name] || 25; }
    else {
      const e = c.effects.find(x => x.id === +pick.value), was = s.orig.slots.find(x => x[0] === e.id), n = [e.id, 0, 0, 0];
      for (const p of e.params) n[p.index] = p.start;
      v.slots = [...filled(v.slots), was ? clone(was) : n];
    }
    openBody(s.key); touched();
    $('rows').querySelector(`[data-key="${s.key}"] .cols section:last-child`)?.scrollIntoView({ block: 'nearest' });
  };
  return el('div', { className: 'adder' }, pick, el('span', { textContent: free ? `${free} of ${c.slots} slots free` : 'All slots are used. Remove an effect to add another.' }));
}
// Stats are only counted when something changes, everything else works at once.
const COUNTED = [1001, 1002, 1004, 1005, 1006, 1007, 1008, 1010];
function statsChanged(s) {
  const pickStats = v => sorted(v.slots.filter(e => COUNTED.includes(e[0]))) + '|' + v.flats;
  return pickStats(vals[s.key]) !== pickStats(s.orig);
}

function summary(s) {
  const v = vals[s.key];
  if (s.cat === QUARTZ) return [v.elements.map((n, i) => n ? `${ELEMENTS[i + 1][0]} ${n}` : '').filter(Boolean).join(', ') || 'No elements',
    ...(S.quartzChoices ? [...filled(v.slots).map(e => S.quartzChoices.effects.find(x => x.id === e[0])?.name), ...flatStats().map((f, i) => v.flats[i] && `${f.name} +${v.flats[i]}`)] : [])].filter(Boolean).join(', ');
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
  const hint = r.querySelector('.recount'); if (hint) hint.hidden = !statsChanged(s);
}
function openBody(key) {
  const s = byKey[key], r = $('rows').querySelector(`[data-key="${key}"]`); if (!r) return;
  r.querySelector('.body')?.remove();
  const b = el('div', { className: 'body' });
  if (plain(s.desc)) b.append(el('p', { className: 'desc', textContent: plain(s.desc) }));
  const effects = s.cat === QUARTZ && S.quartzChoices;
  b.append(el('div', { className: 'cols' }, ...sliders(s)), ...(effects ? [effectAdder(s), el('p', { className: 'recount', hidden: true, textContent: 'If someone already wears this quartz, take it out and put it back in. The game only counts HP, STR, SPD and other stats again then.' })] : []),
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
