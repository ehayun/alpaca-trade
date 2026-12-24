// Scanner side panel. Orders go to the account the page shows.
import { api, showMessage, hideMessage, num, dateTime, pickable, markShown, confirmOrder } from './common.js';
import { isShort, bulkText, submitRows, closeHeld } from './scanner-orders.js';
import { settingsText, statusText, matchCells } from './scanner-text.js';
import { refreshPrices } from './scan-prices.js';
import { initRisk, loadRisk, paintRisk, paintTotal } from './scan-risk.js';
import { filterScan, initSearch } from './scanner-search.js';
import { frame, frameOf } from './chart-time.js';
import { addRatings } from './scanner-rating.js';

const $ = (id) => document.getElementById(id);
const btn = $('scan-btn');
const statusEl = $('scan-status');
const msg = $('scan-msg');
const list = $('scan-list');
const saved = $('scan-saved');
const pctInput = $('scan-pct');
const windowInput = $('scan-window');
const volumeInput = $('scan-min-volume');
const priceClose = $('scan-price-close');
const allBox = $('scan-all');
const sendBtn = $('scan-send-selected');
const qtyAll = $('scan-qty-all');
const noteInput = $('scan-note'); // stays for all orders of one scan; empty = automatic note

const POLL_MS = 2000;
let listQty = qtyAll.defaultValue; // the last valid quantity for the whole list
let scan = null; // the scan in the list
let offered = ''; // finishedAt of the last scan the page offered
let shown = ''; // symbol on the chart, highlighted in the list

let sending = false;

// The last cell is the signal of a turn scan, or the spread the scan used: with the close as a fourth value when the price rule was on.
function row(m, withPrice, tf) {
  const tr = document.createElement('tr');
  tr.dataset.signal = m.signal ?? '';
  tr.dataset.price = m.close; // until the live price arrives
  tr.dataset.atr = m.atr ?? 0;
  tr.title = `EMA 20: ${m.ema20.toFixed(2)} · EMA 100: ${m.ema100.toFixed(2)} · EMA 200: ${m.ema200.toFixed(2)}`
    + ` · סגירה: ${m.close.toFixed(2)}`;
  const stop = (el) => el.addEventListener('click', (e) => e.stopPropagation()); // do not open the symbol

  const box = document.createElement('input');
  box.type = 'checkbox';
  box.className = 'form-check-input scan-select';
  box.setAttribute('aria-label', `בחר ${m.symbol}`);
  box.addEventListener('change', syncSelection);
  stop(box);

  const qty = document.createElement('input');
  qty.type = 'number';
  qty.className = 'form-control form-control-sm scan-qty';
  qty.dir = 'ltr';
  qty.min = '0';
  qty.step = isShort(tr) ? '1' : 'any'; // Alpaca shorts whole shares only
  qty.value = listQty;
  qty.setAttribute('aria-label', `כמות ${m.symbol}`);
  stop(qty);

  const stopLine = document.createElement('div'); // scan-risk.js fills it
  stopLine.className = 'small text-nowrap scan-stop';
  stopLine.hidden = true;

  const send = document.createElement('button');
  send.type = 'button';
  send.className = `btn btn-sm scan-send ${isShort(tr) ? 'btn-outline-danger' : 'btn-outline-primary'}`;
  send.disabled = sending;
  send.textContent = isShort(tr) ? 'מכור' : 'קנה';
  if (isShort(tr)) send.title = 'פותח פוזיציית שורט';
  send.addEventListener('click', (e) => {
    e.stopPropagation();
    submit([tr], false);
  });

  const close = document.createElement('button'); // an exit closes the whole position, it never sells short
  close.type = 'button';
  close.className = 'btn btn-sm btn-outline-danger';
  close.textContent = 'סגור';
  close.addEventListener('click', async (e) => {
    e.stopPropagation();
    if (!scan || !list.contains(tr) || !confirmOrder(`לסגור את כל הפוזיציה ב-${m.symbol} במחיר שוק?`)) return;
    close.disabled = true;
    close.disabled = await closeHeld(m.symbol, scan, noteInput.value, msg); // closed once is enough
  });

  const wrap = (el) => {
    const cell = document.createElement('td');
    if (el) cell.append(el);
    return cell;
  };
  const exit = m.signal === 'exit';
  const qtyCell = wrap(!exit && qty);
  if (!exit) qtyCell.append(stopLine);
  const { symbol, price, signal } = matchCells(m, withPrice, tf);
  tr.append(wrap(!exit && box), symbol, qtyCell, wrap(exit ? m.held && close : send), price, signal);
  pickable(tr, m.symbol);
  return tr;
}

const highlight = () => markShown(list, shown);

const boxes = () => [...list.querySelectorAll('tr:not([hidden]) .scan-select')]; // the rows the search leaves
const selectedRows = () => boxes().filter((b) => b.checked).map((b) => b.closest('tr'));

// Sync the "select all" box and the bulk button with the checked rows.
function syncSelection() {
  const all = boxes();
  const rows = selectedRows();
  allBox.checked = rows.length > 0 && rows.length === all.length;
  allBox.indeterminate = rows.length > 0 && rows.length < all.length;
  sendBtn.disabled = sending || rows.length === 0;
  sendBtn.textContent = bulkText(rows);
  paintTotal();
}

initSearch(syncSelection);

allBox.addEventListener('change', () => {
  for (const b of boxes()) b.checked = allBox.checked;
  syncSelection();
});

async function submit(rows, bulk) {
  if (sending || !scan || !rows.length || rows.some((r) => !list.contains(r))) return;
  sending = sendBtn.disabled = true;
  const controls = [btn, $('scan-risk'), ...list.querySelectorAll('.scan-send')];
  for (const el of controls) el.disabled = true;
  try {
    await submitRows(rows, scan, noteInput.value, msg, bulk);
  } catch (err) {
    showMessage(msg, err.message);
  } finally {
    for (const el of controls) el.disabled = false;
    sending = false;
    syncSelection();
  }
}
sendBtn.addEventListener('click', () => submit(selectedRows(), true));

// The list quantity goes to every row; a row can still be changed after that. A wrong value changes nothing.
qtyAll.addEventListener('input', () => {
  const ok = qtyAll.checkValidity();
  qtyAll.classList.toggle('is-invalid', !ok);
  if (!ok) return;
  listQty = qtyAll.value;
  fillQty();
});
const fillQty = () => list.querySelectorAll('.scan-qty').forEach((q) => { q.value = listQty; });
initRisk(fillQty);

const modeOf = (s) => s.strategy ? 'strategy' : s.trendBot ? 'trendbot' : !s.smaTurn ? 'spread' : s.macdConfirm ? 'confirm' : 'turn';
function clearResults() {
  scan = null;
  list.replaceChildren();
  sendBtn.hidden = $('scan-table').hidden = $('scan-search').hidden = $('scan-search-empty').hidden = true;
  statusEl.textContent = '';
  syncSelection();
}

function render(s) {
  btn.disabled = s.running;
  statusEl.textContent = statusText(s);
  if (s.failed) showMessage(msg, 'הסריקה נכשלה, נסו שוב');
  else hideMessage(msg);
  if (!s.running) {
    scan = s;
    if (s.finishedAt) $('scan-mode-' + modeOf(s)).checked = true;
    syncMode();
    list.replaceChildren(...s.matches.map((m) => row(m, s.priceClose, frameOf(s))));
    $('scan-value-head').textContent = s.smaTurn || s.strategy || s.trendBot ? 'איתות' : 'פער';
    $('scan-table').hidden = $('scan-search').hidden = s.matches.length === 0;
    sendBtn.hidden = !list.querySelector('.scan-select');
    filterScan();
    syncSelection();
    highlight();
    addRatings(s, list, msg);
    loadRisk(s);
    refreshPrices([...list.children]).then(paintRisk);
  }
}

// Poll until the scan finishes; the server keeps scanning even if the page is closed.
async function follow(s) {
  render(s);
  while (s.running) {
    await new Promise((r) => setTimeout(r, POLL_MS));
    try {
      s = await api('/api/scan');
    } catch (err) {
      showMessage(msg, err.message);
      btn.disabled = false;
      return;
    }
    render(s);
  }
  document.dispatchEvent(new Event('scan-finished')); // scan-stats.js
}

const mode = () => document.querySelector('[name=scan-mode]:checked').value; // spread, turn, confirm, strategy or trendbot

// Each mode shows its own explanation and settings.
function syncMode() {
  if (scan?.finishedAt && modeOf(scan) !== mode()) clearResults();
  $('scan-spread-help').hidden = $('scan-spread-fields').hidden = mode() !== 'spread';
  $('scan-turn-help').hidden = mode() !== 'turn';
  $('scan-confirm-help').hidden = mode() !== 'confirm';
  $('scan-strategy-help').hidden = mode() !== 'strategy';
  $('scan-trendbot-help').hidden = mode() !== 'trendbot';
}
document.querySelectorAll('[name=scan-mode]').forEach((r) => r.addEventListener('change', syncMode));
syncMode(); // a browser can restore the choice on reload

// The settings of the chosen mode, for POST /api/scan.
const settings = {
  spread: () => ({ maxSpreadPct: Number(pctInput.value), priceClose: priceClose.checked }),
  turn: () => ({ smaTurn: true }),
  confirm: () => ({ smaTurn: true, macdConfirm: true, window: Number(windowInput.value) }),
  strategy: () => ({ strategy: true }),
  trendbot: () => ({ trendBot: true }),
};

async function startScan() {
  if (btn.disabled || sending) return;
  const checks = {
    spread: [pctInput, 'הפער חייב להיות בין 0.1% ל-20%'],
    confirm: [windowInput, 'חלון האישור חייב להיות מספר שלם בין 2 ל-200 נרות'],
  };
  const volume = [volumeInput, 'המחזור המינימלי חייב להיות בין 0 ל-1000 מיליון דולר']; // for every mode
  const [field, error] = [checks[mode()], volume].find((c) => c && !c[0].checkValidity()) ?? [];
  if (field) {
    showMessage(msg, error);
    field.focus();
    return;
  }
  noteInput.value = '';
  clearResults();
  saved.hidden = true;
  btn.disabled = true;
  const body = {
    ...settings[mode()](),
    minVolume: Number(volumeInput.value),
    weekly: frame() === 'week', h4: frame() === '4h', // same as the chart
  };
  try {
    follow(await api('/api/scan', { method: 'POST', body: JSON.stringify(body) }));
  } catch (err) {
    showMessage(msg, err.message);
    btn.disabled = false;
  }
}

btn.addEventListener('click', startScan);
$('scan-saved-rescan').addEventListener('click', startScan);

document.addEventListener('symbol-loaded', (e) => {
  shown = e.detail;
  highlight();
});

// On open: follow a running scan; otherwise offer the saved scan, if there is one.
async function init() {
  const s = await api('/api/scan');
  if (btn.disabled) return;
  if (s.running) return follow(s);
  const last = await api('/api/scan/saved');
  if (btn.disabled) return;
  if (!last) return render(s);
  offer(last);
  statusEl.textContent = '';
}

// offer asks if to show a scan that is not in the list.
function offer(last) {
  offered = last.finishedAt;
  $('scan-saved-text').textContent =
    `נמצאה סריקה שמורה מ-${dateTime(last.finishedAt)} (${num(last.matches.length)} מניות, ${settingsText(last)}).`;
  $('scan-saved-use').onclick = () => {
    if (btn.disabled) return;
    saved.hidden = true;
    render(last);
  };
  saved.hidden = false;
}

// Back in the window: offer the result of an automatic scan that finished in the meantime. No timer, because it
// would send a page that nobody uses to the login when the cookie ends.
addEventListener('focus', async () => {
  if (btn.disabled) return; // a scan of this page is running
  try {
    const s = await api('/api/scan');
    if (btn.disabled || s.running || s.failed || !s.auto || s.finishedAt === offered || s.finishedAt === scan?.finishedAt) return;
    offer(s);
    document.dispatchEvent(new Event('scan-finished'));
  } catch (err) {
    console.warn('automatic scan:', err.message);
  }
});

init().catch((err) => showMessage(msg, err.message));
