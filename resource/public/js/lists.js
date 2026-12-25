// Lists tab: the user's named lists of symbols, kept on the server. They load the first time the tab opens.
// An item can have a date, for example of an alert; the chart marks it (chart-alerts.js).
import { api, showMessage, hideMessage, symbolCell, cell, pickable, markShown } from './common.js';
import { dateText } from './chart-time.js';

const TEXT = {
  noName: 'יש להזין שם לרשימה',
  created: (name, n) => `הרשימה "${name}" נוצרה עם ${n} סימולים.`,
  added: (n) => `שורות שנוספו או עודכנו: ${n}.`,
  skipped: (values) => ` ${values.length} ערכים לא תקינים הושמטו: ${values.slice(0, 10).join(', ')}${values.length > 10 ? '...' : ''}`,
  confirmDelete: (name) => `למחוק את הרשימה "${name}"?`,
  remove: 'הסר',
  removeLabel: (symbol) => `הסר את ${symbol} מהרשימה`,
  exclude: 'הוצא',
  excludeLabel: (symbol) => `הוצא את ${symbol} מכל הרשימות ומהסריקה`,
  signal: { buy: 'קנייה', exit: 'מכירה' },
  quality: (q) => `איכות ${q}/5`,
};
const $ = (id) => document.getElementById(id);
const body = $('lists-body');
const msg = $('lists-msg');
const picker = $('lists-picker');
const newForm = $('lists-new');
const addForm = $('lists-add');
const file = $('lists-file');
const lists = new Map(); // name -> [{ symbol, date, signal, quality }]
let shown = ''; // symbol on the chart
let loaded = false;

// guard runs an action and shows its error.
async function guard(action) {
  hideMessage(msg);
  try {
    await action();
  } catch (err) {
    showMessage(msg, err.message);
  }
}

const send = (path, data) => api(path, { method: 'POST', body: JSON.stringify(data) });

// draw shows the lists in the picker and the symbols of the selected one.
function draw(selected = picker.value) {
  const names = [...lists.keys()].sort((a, b) => a.localeCompare(b, 'he'));
  picker.replaceChildren(...names.map((name) => new Option(name, name)));
  if (lists.has(selected)) picker.value = selected;
  $('lists-selected').hidden = !names.length;
  $('lists-none').hidden = names.length > 0;
  drawSymbols();
}

function drawSymbols() {
  const symbols = lists.get(picker.value) ?? [];
  body.replaceChildren(...symbols.map(row));
  markShown(body, shown);
  sendDates();
  $('lists-count').textContent = symbols.length;
  $('lists-empty').hidden = symbols.length > 0;
}

// signalCell shows the signal of a scan, as the scanner does: buy in blue, sell in red, and the quality of a buy.
function signalCell(signal, quality) {
  const td = document.createElement('td');
  if (!TEXT.signal[signal]) return td; // an item that did not come from a scan
  const badge = document.createElement('span');
  badge.className = `badge ${signal === 'buy' ? 'text-bg-primary' : 'text-bg-danger'}`;
  badge.textContent = TEXT.signal[signal];
  td.append(badge);
  if (quality) td.append(' ', TEXT.quality(quality));
  td.className = 'text-nowrap small';
  return td;
}

// sendDates tells the chart which dates the selected list has for the symbol on the chart.
function sendDates() {
  const detail = (lists.get(picker.value) ?? []).filter((i) => i.symbol === shown && i.date).map((i) => i.date);
  document.dispatchEvent(new CustomEvent('list-dates', { detail }));
}

function row({ symbol, date, signal, quality }) {
  const tr = document.createElement('tr');
  pickable(tr, symbol);
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'btn btn-sm btn-outline-danger py-0';
  btn.textContent = TEXT.remove;
  btn.setAttribute('aria-label', TEXT.removeLabel(symbol));
  btn.addEventListener('click', (e) => {
    e.stopPropagation(); // remove only, do not open the symbol
    remove(symbol, date);
  });
  const out = document.createElement('button');
  out.type = 'button';
  out.className = 'btn btn-sm btn-danger py-0 ms-1';
  out.textContent = TEXT.exclude;
  out.title = out.ariaLabel = TEXT.excludeLabel(symbol);
  out.addEventListener('click', (e) => {
    e.stopPropagation();
    document.dispatchEvent(new CustomEvent('exclude-symbol', { detail: symbol })); // lists-excluded.js
  });
  const td = document.createElement('td');
  td.className = 'text-end text-nowrap';
  td.append(btn, out);
  tr.append(symbolCell(symbol), cell(date ? dateText(date) : '', { ltr: true }), signalCell(signal, quality), td);
  return tr;
}

const load = () => guard(async () => {
  const res = await api('/api/lists');
  loaded = true;
  lists.clear();
  res.lists.forEach((l) => lists.set(l.name, l.symbols));
  draw();
});

const remove = (symbol, date = '') => guard(async () => {
  const name = picker.value;
  await api(`/api/lists/symbols?${new URLSearchParams({ name, symbol, date })}`, { method: 'DELETE' });
  lists.set(name, lists.get(name).filter((i) => i.symbol !== symbol || (i.date ?? '') !== date));
  drawSymbols();
});

// add adds the symbols of a text, typed or from a file, to the selected list.
async function add(name, text) {
  const key = (i) => `${i.symbol} ${i.date ?? ''}`;
  const before = new Set(lists.get(name).map(key));
  const { symbols, skipped } = await send('/api/lists/symbols', { name, text });
  lists.set(name, symbols);
  drawSymbols();
  showMessage(msg, TEXT.added(symbols.filter((i) => !before.has(key(i))).length) + (skipped.length ? TEXT.skipped(skipped) : ''), 'info');
}

newForm.addEventListener('submit', (e) => {
  e.preventDefault();
  guard(async () => {
    const name = newForm.name.value.trim();
    if (!name) throw new Error(TEXT.noName);
    const { symbols, skipped } = await send('/api/lists', { name, text: (await newForm.file.files[0]?.text()) ?? '' });
    lists.set(name, symbols);
    newForm.reset();
    draw(name);
    showMessage(msg, TEXT.created(name, symbols.length) + (skipped.length ? TEXT.skipped(skipped) : ''), 'info');
  });
});
addForm.addEventListener('submit', (e) => {
  e.preventDefault();
  const text = addForm.symbols.value.trim();
  if (!text) return;
  guard(async () => {
    await add(picker.value, text);
    addForm.reset();
  });
});
$('lists-upload').addEventListener('click', () => file.click());
file.addEventListener('change', () => guard(async () => {
  const name = picker.value;
  const chosen = file.files[0];
  if (!chosen) return;
  const text = await chosen.text();
  file.value = ''; // the same file can be selected again
  await add(name, text);
}));
$('lists-delete').addEventListener('click', () => {
  const name = picker.value;
  if (!confirm(TEXT.confirmDelete(name))) return;
  guard(async () => {
    await api(`/api/lists?${new URLSearchParams({ name })}`, { method: 'DELETE' });
    lists.delete(name);
    draw();
  });
});
picker.addEventListener('change', () => {
  hideMessage(msg);
  drawSymbols();
});
$('tab-lists').addEventListener('click', () => {
  if (!loaded) load();
});
document.addEventListener('lists-changed', () => { // a scan saved a list, or a symbol was excluded
  if (loaded) load();
});
document.addEventListener('symbol-loaded', (e) => {
  shown = e.detail;
  markShown(body, shown);
  sendDates();
});
