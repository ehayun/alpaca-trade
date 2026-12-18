// Scanner side panel: choose close EMAs (spread limit, and whether the price must be close too)
// or an SMA 200 color change (buy / sell signal), start a scan,
// show progress, list the matches with live prices; a click loads the chart and info.
// On open, a saved scan (if any) is offered instead of a new scan.
import { api, showMessage, hideMessage, num, usd, dateTime, pickable, symbolCell, markShown } from './common.js';

const $ = (id) => document.getElementById(id);
const btn = $('scan-btn');
const statusEl = $('scan-status');
const msg = $('scan-msg');
const list = $('scan-list');
const saved = $('scan-saved');
const pctInput = $('scan-pct');
const priceClose = $('scan-price-close');
const allBox = $('scan-all');
const sendBtn = $('scan-send-selected');
const qtyAll = $('scan-qty-all');

const POLL_MS = 2000;
let listQty = qtyAll.defaultValue; // the last valid quantity for the whole list
let shown = ''; // symbol on the chart, highlighted in the list

// The settings a scan ran with, e.g. "עד 2% כולל המחיר".
function settingsText(s) {
  if (s.smaTurn) return `${s.weekly ? 'שבועי, ' : ''}שינוי צבע SMA 200`;
  return `${s.weekly ? 'שבועי, ' : ''}עד ${num(s.maxSpreadPct)}%${s.priceClose ? ' כולל המחיר' : ''}`;
}

function statusText(s) {
  if (s.running) return `סורק… ${num(s.done)} מתוך ${num(s.total)} מניות (${settingsText(s)})`;
  if (!s.finishedAt) return 'עדיין לא נסרק.';
  return `נסרקו ${num(s.scanned)} מניות · ${dateTime(s.finishedAt)} · נמצאו ${num(s.matches.length)} (${settingsText(s)})`;
}

function td(text, cls = '') {
  const cell = document.createElement('td');
  cell.className = cls;
  const b = document.createElement('bdi');
  b.textContent = text;
  cell.append(b);
  return cell;
}

// Blue for buy, red for sell, as the colors of the SMA 200 line.
function signalCell(signal) {
  const badge = document.createElement('span');
  badge.className = `badge ${signal === 'buy' ? 'text-bg-primary' : 'text-bg-danger'}`;
  badge.textContent = signal === 'buy' ? 'קנייה' : 'מכירה';
  const cell = document.createElement('td');
  cell.className = 'text-end';
  cell.append(badge);
  return cell;
}

// A row with a sell signal opens a short position; all other rows buy.
const isShort = (tr) => tr.dataset.signal === 'sell';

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
    send.disabled = true;
    await sendOrders([tr]);
    send.disabled = false;
  });

  const wrap = (el) => {
    const cell = document.createElement('td');
    cell.append(el);
    return cell;
  };
  tr.append(
    wrap(box),
    symbolCell(m.symbol, 'fw-medium'),
    wrap(qty),
    wrap(send),
    td(usd(m.close), 'text-end scan-price'), // close at scan time until the live price arrives
    m.signal ? signalCell(m.signal)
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

// The text of the bulk button: how many selected rows it buys and how many it sells short.
function bulkText(rows) {
  const shorts = rows.filter(isShort).length;
  const buys = rows.length - shorts;
  const parts = [];
  if (buys) parts.push(`קנה ${buys}`);
  if (shorts) parts.push(`מכור ${shorts} בשורט`);
  return `${parts.join(', ') || 'שלח נבחרות'} במחיר שוק`;
}

// Sync the "select all" box and the bulk button with the checked rows.
function syncSelection() {
  const all = boxes();
  const rows = selectedRows();
  allBox.checked = rows.length > 0 && rows.length === all.length;
  allBox.indeterminate = rows.length > 0 && rows.length < all.length;
  sendBtn.disabled = rows.length === 0;
  sendBtn.textContent = bulkText(rows);
}

// Send a market day order for each row, with the quantity in its field: a buy, or a short sale on a sell signal.
// One failure does not stop the others; the result of all orders shows in one message.
async function sendOrders(rows) {
  hideMessage(msg);
  const results = await Promise.allSettled(rows.map((tr) => api('/api/orders', {
    method: 'POST',
    body: JSON.stringify({
      symbol: tr.dataset.symbol, type: 'market', qty: tr.querySelector('.scan-qty').value,
      ...(isShort(tr) ? { side: 'sell', short: true } : { side: 'buy' }),
    }),
  })));
  const sent = (side) => results.filter((r) => r.status === 'fulfilled' && r.value.side === side)
    .map((r) => `${num(r.value.qty)} ${r.value.symbol}`);
  const buys = sent('buy');
  const shorts = sent('sell');
  const errors = results.flatMap((r, i) => (r.status === 'rejected' ? [`${rows[i].dataset.symbol}: ${r.reason.message}`] : []));
  if (buys.length || shorts.length) document.dispatchEvent(new Event('orders-changed')); // trade.js reloads positions and orders
  const lines = [];
  if (buys.length) lines.push(`נשלחה קנייה במחיר שוק: ${buys.join(', ')}`);
  if (shorts.length) lines.push(`נשלחה מכירה בשורט במחיר שוק: ${shorts.join(', ')}`);
  lines.push(...errors);
  showMessage(msg, lines.join('\n'), errors.length ? 'danger' : 'success');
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
  if (!rows.length || !confirm(lines.join('\n'))) return;
  sendBtn.disabled = true;
  await sendOrders(rows);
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

// Live prices for the listed symbols, in one request. On failure the scan-time close stays.
async function refreshPrices(matches) {
  if (!matches.length) return;
  try {
    const { prices } = await api(`/api/prices?symbols=${encodeURIComponent(matches.map((m) => m.symbol).join(','))}`);
    for (const tr of list.children) {
      const p = prices[tr.dataset.symbol];
      if (p !== undefined) tr.querySelector('.scan-price bdi').textContent = usd(p);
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
    list.replaceChildren(...s.matches.map((m) => row(m, s.priceClose)));
    $('scan-value-head').textContent = s.smaTurn ? 'איתות' : 'פער';
    $('scan-table').hidden = s.matches.length === 0;
    sendBtn.hidden = s.matches.length === 0;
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
}

const turnMode = () => $('scan-turn').checked;

// The spread settings show only in the mode that uses them.
function syncMode() {
  $('scan-spread-help').hidden = $('scan-spread-fields').hidden = turnMode();
  $('scan-turn-help').hidden = !turnMode();
}
$('scan-turn').addEventListener('change', syncMode);
syncMode(); // a browser can restore the checked box on reload

async function startScan() {
  if (!turnMode() && !pctInput.checkValidity()) {
    showMessage(msg, 'הפער חייב להיות בין 0.1% ל-20%');
    pctInput.focus();
    return;
  }
  saved.hidden = true;
  btn.disabled = true;
  const body = {
    ...(turnMode() ? { smaTurn: true } : { maxSpreadPct: Number(pctInput.value), priceClose: priceClose.checked }),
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
  $('scan-saved-text').textContent =
    `נמצאה סריקה שמורה מ-${dateTime(last.finishedAt)} (${num(last.matches.length)} מניות, ${settingsText(last)}).`;
  $('scan-saved-use').onclick = () => {
    saved.hidden = true;
    render(last);
  };
  statusEl.textContent = '';
  saved.hidden = false;
}

init().catch((err) => showMessage(msg, err.message));
