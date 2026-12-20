// The valuation mode of the scanner: starts a screen of all US stocks by their multiples and shows the last result
// under the chart. The server screens the whole market; the page picks the industries and the volume.
import { api, showMessage, hideMessage, usd, pickable, symbolCell, cell, markShown } from './common.js';
import { setSearch, filterRows } from './notes.js';
import { POINTS, WARNINGS, TRAPS, MISSING, count, dataText, scopeText } from './valuation-text.js';
import { loadIndustries, showFacts, isAll, isChosen, chosenNames, industryName } from './valuation-industries.js';

const $ = (id) => document.getElementById(id);
const btn = $('value-btn');
const msg = $('value-msg');
const statusEl = $('value-status');
const volumeInput = $('value-min-volume');
const search = $('value-search');
const bodies = ['value-rows', 'value-losses', 'value-traps'].map($);

const POLL_MS = 2000;
const DATA_POLL_MS = 30_000; // the weekly refresh takes many minutes
const NONE = 'חסר';

let state = null; // the last answer of the server
let result = null; // the result in the tables
let shown = ''; // symbol on the chart
let following = false;

const active = () => $('scan-mode-value').checked;
const fixed = (v, digits = 1) => (v === null || v === undefined ? NONE : v.toFixed(digits));
const percent = (v) => (v === null || v === undefined ? NONE : `${(v * 100).toFixed(1)}%`);
const ltr = (text) => cell(text, { ltr: text !== NONE, cls: 'text-end' });

// lines puts each text on its own line of a cell.
function lines(items) {
  const td = cell('', { cls: 'small value-text' });
  td.append(...items.map(([text, title]) => {
    const div = document.createElement('div');
    div.textContent = text;
    if (title) div.title = title;
    return div;
  }));
  return td;
}

function tr(m, cells) {
  const row = document.createElement('tr');
  const symbol = symbolCell(m.symbol, 'fw-medium text-nowrap');
  symbol.title = m.name;
  row.append(symbol, ...cells);
  pickable(row, m.symbol);
  setSearch(row, m.symbol, [m.name]);
  return row;
}

function mainRow(m) {
  const pe = ltr(fixed(m.pe));
  if (m.cyclicalPE) {
    const div = document.createElement('div');
    div.className = 'small text-body-secondary text-nowrap';
    div.textContent = `מחזורי ${m.cyclicalPE.toFixed(1)}`;
    pe.append(div);
  }
  const score = cell('');
  const badge = document.createElement('span');
  badge.className = `badge ${m.score >= 4 ? 'text-bg-primary' : 'text-bg-secondary'}`;
  badge.textContent = m.score;
  const label = document.createElement('div');
  label.className = 'small';
  label.textContent = m.score >= 4 ? 'לבדיקה מעמיקה' : 'רשימת מעקב';
  score.append(badge, label);
  return tr(m, [
    cell(m.name, { ltr: true, cls: 'value-text' }), cell(industryName(m.industry), { cls: 'value-text' }), ltr(usd(m.price)), pe,
    ltr(fixed(m.medianPE)), ltr(fixed(m.averagePE)), ltr(fixed(m.forwardPE)), ltr(fixed(m.forwardRatio, 2)), ltr(fixed(m.peg, 2)),
    ltr(percent(m.fcfYield)), score,
    lines(m.points.map((p) => [`${p}. ${POINTS[p][0]}`, POINTS[p][1](result.rules)])),
    lines(m.warnings.map((w) => [WARNINGS[w]])),
  ]);
}

const lossRow = (m) => tr(m, [
  ltr(fixed(m.ps, 2)), ltr(fixed(m.medianPS, 2)), ltr(percent(m.growth)), ltr(`+${(m.marginChange * 100).toFixed(1)}%`),
]);
const trapRow = (m) => tr(m, [cell(m.name, { ltr: true, cls: 'value-text' }), cell(TRAPS[m.reason], { cls: 'value-text' })]);

function missingList(missing) {
  const groups = Map.groupBy(missing, (m) => m.reason);
  $('value-missing-title').textContent = `לא סוננו כי חסר נתון: ${count(missing.length)}`;
  $('value-missing').replaceChildren(...[...groups].map(([reason, list]) => {
    const p = document.createElement('p');
    const b = document.createElement('strong');
    b.textContent = `${MISSING[reason]} (${count(list.length)}): `;
    const symbols = document.createElement('bdi');
    symbols.textContent = list.map((m) => m.symbol).join(', ');
    p.append(b, symbols);
    return p;
  }));
}

// draw fills the tables from the result, with the industries and the volume that are chosen now.
function draw() {
  const volumeOK = volumeInput.checkValidity();
  volumeInput.classList.toggle('is-invalid', !volumeOK);
  const none = chosenNames().length === 0;
  $('value-results').hidden = !active() || !result || none || !volumeOK;
  if (none) showMessage(msg, 'לא נבחרה אף תעשייה. בחרו לפחות אחת.');
  if ($('value-results').hidden) return;
  hideMessage(msg);
  const minVolume = Number(volumeInput.value);
  const inIndustry = (m) => isChosen(m.industry);
  const keep = (m) => inIndustry(m) && m.volume >= minVolume * 1e6;
  const missing = result.missing.filter(inIndustry);
  const total = Object.entries(result.groups).reduce((sum, [id, g]) => (isChosen(id) ? sum + g.count : sum), 0);
  $('value-scope').textContent = scopeText(result, state.data, {
    names: chosenNames(), all: isAll(), minVolume, total, checked: total - missing.length,
  });
  [[result.rows, mainRow], [result.losses, lossRow], [result.traps, trapRow]].forEach(([items, row], i) => {
    const rows = items.filter(keep).map(row);
    bodies[i].replaceChildren(...rows);
    bodies[i].closest('.value-table').hidden = rows.length === 0;
    $(`${bodies[i].id}-empty`).hidden = rows.length > 0;
    $(`${bodies[i].id}-count`).textContent = count(rows.length);
  });
  missingList(missing);
  find();
  highlight();
}

// find filters all the tables, and tells why a stock is not in them when its figures are missing.
function find() {
  bodies.forEach((b) => filterRows(b, search));
  const q = search.value.trim().toUpperCase();
  const found = !q || bodies.some((b) => [...b.children].some((r) => !r.hidden));
  const miss = result.missing.find((m) => m.symbol === q);
  $('value-search-empty').hidden = found;
  $('value-search-empty').textContent = miss ? `${q} לא סוננה: ${MISSING[miss.reason]}.`
    : 'לא נמצאת בתוצאות: לא עמדה בכללים, הציון נמוך, או שהיא מחוץ לתעשיות ולמחזור שנבחרו.';
}

const highlight = () => bodies.forEach((b) => markShown(b, shown));

function render(s) {
  state = s;
  btn.disabled = s.running || !s.data.companies;
  statusEl.textContent = s.running ? `מביא מחירים: ${count(s.done)} מתוך ${count(s.total)} חברות.` : dataText(s.data) || (s.result ? 'הסינון הסתיים. התוצאות מתחת לגרף.' : '');
  if (s.failed) showMessage(msg, 'הסינון נכשל, נסו שוב');
  if (s.running || s.result?.runAt === result?.runAt) return;
  result = s.result;
  showFacts(result);
  draw();
}

const wait = (ms) => new Promise((r) => setTimeout(r, ms));

// follow asks for the status until the screen and the refresh of the figures end, while the mode is open.
async function follow() {
  if (following) return;
  following = true;
  try {
    let s = await api('/api/valuation');
    const companies = s.data.companies;
    render(s);
    while (active() && (s.running || s.data.running)) {
      await wait(s.running ? POLL_MS : DATA_POLL_MS);
      s = await api('/api/valuation');
      render(s);
    }
    if (s.data.companies !== companies) {
      await loadIndustries();
      showFacts(result);
      draw();
    }
  } catch (err) {
    showMessage(msg, err.message);
    btn.disabled = false;
  } finally {
    following = false;
  }
}

btn.addEventListener('click', async () => {
  if (!volumeInput.checkValidity()) {
    showMessage(msg, 'המחזור המינימלי חייב להיות בין 0 ל-1000 מיליון דולר');
    return;
  }
  if (chosenNames().length === 0) {
    showMessage(msg, 'לא נבחרה אף תעשייה. בחרו לפחות אחת.');
    return;
  }
  hideMessage(msg);
  btn.disabled = true;
  try {
    render(await api('/api/valuation', { method: 'POST' }));
    follow();
  } catch (err) {
    showMessage(msg, err.message);
    btn.disabled = false;
  }
});

// The other modes share one panel; this mode has its own.
let opened = false;
async function syncMode() {
  $('value-panel').hidden = !active();
  $('scan-common').hidden = $('scan-btn').hidden = active();
  $('value-results').hidden = !active() || !result;
  if (!active()) return;
  try {
    if (!opened) await loadIndustries();
    opened = true;
    if (result) draw();
    await follow();
  } catch (err) {
    showMessage(msg, err.message);
  }
}
document.querySelectorAll('[name=scan-mode]').forEach((r) => r.addEventListener('change', syncMode));
syncMode(); // a browser can restore the choice on reload

document.addEventListener('industries-changed', draw);
volumeInput.addEventListener('input', draw);
search.addEventListener('input', find);
document.addEventListener('symbol-loaded', (e) => {
  shown = e.detail;
  highlight();
});
