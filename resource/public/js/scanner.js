// Scanner side panel: choose close EMAs (spread limit, and whether the price must be close too),
// an SMA 200 color change (buy / sell signal) or a color change that MACD confirmed, start a scan,
// show progress, list the matches with live prices; a click loads the chart and info.
// The strategy mode lists buy and exit signals; its orders always go to the paper account.
// On open, a saved scan (if any) is offered instead of a new scan.
import { api, showMessage, hideMessage, num, usd, dateTime, pickable, symbolCell, markShown, confirmOrder } from './common.js';
import { isShort, bulkText, sendOrders, closeHeld } from './scanner-orders.js';
import { settingsText, statusText, signalCell } from './scanner-text.js';
import { change, tradeTime } from './quote.js';

const $ = (id) => document.getElementById(id);
const btn = $('scan-btn');
const statusEl = $('scan-status');
const msg = $('scan-msg');
const list = $('scan-list');
const saved = $('scan-saved');
const pctInput = $('scan-pct');
const windowInput = $('scan-window');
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

function td(text, cls = '') {
  const cell = document.createElement('td');
  cell.className = cls;
  const b = document.createElement('bdi');
  b.textContent = text;
  cell.append(b);
  return cell;
}

// confirmSend asks before orders from the list. Orders of the strategy go to the paper account, whatever the page shows.
function confirmSend(text, onPaper) {
  if (!scan.strategy) return confirmOrder(text, onPaper);
  return !onPaper || confirm(`חשבון דמו.\n\n${text}`);
}

// The last cell is the signal of a turn scan, or the spread the scan used: with the close as a fourth value when the price rule was on.
function row(m, withPrice) {
  const tr = document.createElement('tr');
  tr.dataset.signal = m.signal ?? '';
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

  const send = document.createElement('button');
  send.type = 'button';
  send.className = `btn btn-sm ${isShort(tr) ? 'btn-outline-danger' : 'btn-outline-primary'}`;
  send.textContent = isShort(tr) ? 'מכור' : 'קנה';
  if (isShort(tr)) send.title = 'פותח פוזיציית שורט';
  send.addEventListener('click', async (e) => {
    e.stopPropagation();
    const text = `${isShort(tr) ? 'מכירה בשורט' : 'קנייה'}: ${qty.value} ${m.symbol} במחיר שוק. לשלוח?`;
    if (!confirmSend(text, false)) return;
    send.disabled = true;
    await sendOrders([tr], scan, noteInput.value, msg);
    send.disabled = false;
  });

  const close = document.createElement('button'); // an exit closes the whole paper position, it never sells short
  close.type = 'button';
  close.className = 'btn btn-sm btn-outline-danger';
  close.textContent = 'סגור';
  close.addEventListener('click', async (e) => {
    e.stopPropagation();
    if (!confirmSend(`לסגור את כל הפוזיציה ב-${m.symbol} במחיר שוק?`, true)) return;
    close.disabled = true;
    close.disabled = await closeHeld(m.symbol, scan, noteInput.value, msg); // closed once is enough
  });

  const wrap = (el) => {
    const cell = document.createElement('td');
    if (el) cell.append(el);
    return cell;
  };
  const exit = m.signal === 'exit';
  tr.append(
    wrap(!exit && box),
    symbolCell(m.symbol, 'fw-medium text-nowrap'),
    wrap(!exit && qty),
    wrap(exit ? m.held && close : send),
    td(usd(m.close), 'text-end scan-price'), // close at scan time until the live price arrives
    m.signal ? signalCell(m)
      : td(`${(withPrice ? m.priceSpreadPct : m.spreadPct).toFixed(2)}%`, 'text-end text-body-secondary'),
  );
  pickable(tr, m.symbol);
  return tr;
}

function highlight() {
  markShown(list, shown);
}

const boxes = () => [...list.querySelectorAll('.scan-select')];
const selectedRows = () => boxes().filter((b) => b.checked).map((b) => b.closest('tr'));

// Sync the "select all" box and the bulk button with the checked rows.
function syncSelection() {
  const all = boxes();
  const rows = selectedRows();
  allBox.checked = rows.length > 0 && rows.length === all.length;
  allBox.indeterminate = rows.length > 0 && rows.length < all.length;
  sendBtn.disabled = rows.length === 0;
  sendBtn.textContent = bulkText(rows);
}

allBox.addEventListener('change', () => {
  for (const b of boxes()) b.checked = allBox.checked;
  syncSelection();
});

sendBtn.addEventListener('click', async () => {
  const rows = selectedRows();
  const summary = (list) => list.map((tr) => `${tr.querySelector('.scan-qty').value} ${tr.dataset.symbol}`).join(', ');
  const buys = rows.filter((tr) => !isShort(tr));
  const shorts = rows.filter(isShort);
  const lines = ['לשלוח במחיר שוק?'];
  if (buys.length) lines.push(`קנייה: ${summary(buys)}`);
  if (shorts.length) lines.push(`מכירה בשורט: ${summary(shorts)}`);
  if (!rows.length || !confirmSend(lines.join('\n'), true)) return;
  sendBtn.disabled = true;
  await sendOrders(rows, scan, noteInput.value, msg);
  syncSelection();
});

// The list quantity goes to every row; a row can still be changed after that. A wrong value changes nothing.
qtyAll.addEventListener('input', () => {
  const ok = qtyAll.checkValidity();
  qtyAll.classList.toggle('is-invalid', !ok);
  if (!ok) return;
  listQty = qtyAll.value;
  for (const q of list.querySelectorAll('.scan-qty')) q.value = listQty;
});

const MAX_PRICES = 100; // symbols per price request

// Live prices for the listed symbols. On failure the scan-time close stays.
async function refreshPrices(matches) {
  if (!matches.length) return;
  try {
    const prices = {};
    for (let i = 0; i < matches.length; i += MAX_PRICES) {
      const symbols = matches.slice(i, i + MAX_PRICES).map((m) => m.symbol).join(',');
      Object.assign(prices, (await api(`/api/prices?symbols=${encodeURIComponent(symbols)}`)).prices);
    }
    for (const tr of list.children) {
      const q = prices[tr.dataset.symbol];
      if (!q) continue;
      const price = tr.querySelector('.scan-price');
      price.querySelector('bdi').textContent = usd(q.price);
      const [text, cls] = change(q);
      for (const [t, c] of [[text, cls], [tradeTime(q), 'text-body-secondary']]) {
        const line = document.createElement('div');
        line.className = `small ${c}`;
        line.textContent = t;
        price.append(line);
      }
    }
  } catch (err) {
    console.warn('live prices:', err.message);
  }
}

function render(s) {
  btn.disabled = s.running;
  statusEl.textContent = statusText(s);
  if (s.failed) showMessage(msg, 'הסריקה נכשלה, נסו שוב');
  else hideMessage(msg);
  if (!s.running) {
    scan = s;
    list.replaceChildren(...s.matches.map((m) => row(m, s.priceClose)));
    $('scan-value-head').textContent = s.smaTurn || s.strategy ? 'איתות' : 'פער';
    $('scan-table').hidden = s.matches.length === 0;
    sendBtn.hidden = boxes().length === 0;
    syncSelection();
    highlight();
    refreshPrices(s.matches);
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

const mode = () => document.querySelector('[name=scan-mode]:checked').value; // spread, turn, confirm or strategy

// Each mode shows its own explanation and settings.
function syncMode() {
  $('scan-spread-help').hidden = $('scan-spread-fields').hidden = mode() !== 'spread';
  $('scan-turn-help').hidden = mode() !== 'turn';
  $('scan-confirm-help').hidden = mode() !== 'confirm';
  $('scan-strategy-help').hidden = mode() !== 'strategy';
}
document.querySelectorAll('[name=scan-mode]').forEach((r) => r.addEventListener('change', syncMode));
syncMode(); // a browser can restore the choice on reload

// The settings of the chosen mode, for POST /api/scan.
const settings = {
  spread: () => ({ maxSpreadPct: Number(pctInput.value), priceClose: priceClose.checked }),
  turn: () => ({ smaTurn: true }),
  confirm: () => ({ smaTurn: true, macdConfirm: true, window: Number(windowInput.value) }),
  strategy: () => ({ strategy: true }),
};

async function startScan() {
  const [field, error] = {
    spread: [pctInput, 'הפער חייב להיות בין 0.1% ל-20%'],
    confirm: [windowInput, 'חלון האישור חייב להיות מספר שלם בין 2 ל-200 נרות'],
  }[mode()] ?? [];
  if (field && !field.checkValidity()) {
    showMessage(msg, error);
    field.focus();
    return;
  }
  noteInput.value = '';
  saved.hidden = true;
  btn.disabled = true;
  const body = {
    ...settings[mode()](),
    weekly: document.querySelector('[name=chart-tf]:checked').value === 'week', // same as the chart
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
  if (s.running) return follow(s);
  const last = await api('/api/scan/saved');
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
    if (s.running || s.failed || !s.auto || s.finishedAt === offered || s.finishedAt === scan?.finishedAt) return;
    offer(s);
    document.dispatchEvent(new Event('scan-finished'));
  } catch (err) {
    console.warn('automatic scan:', err.message);
  }
});

init().catch((err) => showMessage(msg, err.message));
