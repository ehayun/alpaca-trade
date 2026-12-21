// Trading on the selected account: account summary, order form, positions, open orders.
// After each refresh, 'trades-changed' gives the positions and orders to the chart (chart-trades.js).
import { api, placeOrder, usd, orderPrice, num, dateTime, showMessage, hideMessage, cell, symbolCell, pickable, markShown, confirmOrder } from './common.js';
import { notesCell, editNoteCell, setSearch, filterRows, showTotal, NOTE_FAILED } from './notes.js';

const $ = (id) => document.getElementById(id);
const orderForm = $('order-form');
const orderMsg = $('order-msg');
const tradeMsg = $('trade-msg');

const SIDE = { buy: 'קנייה', sell: 'מכירה' };
const TYPE = { market: 'שוק', limit: 'לימיט', stop: 'סטופ' };
const LIMIT_PRECISION = 'במחיר לימיט מותרות עד שתי ספרות אחרי הנקודה, ובמחיר נמוך מדולר עד ארבע ספרות.';
let shown = ''; // symbol on the chart, highlighted in the tables
const selected = new Set(); // position symbols checked for "close selected"
const allBox = $('positions-all');
const closeBtn = $('close-selected');
const closeNote = $('close-note');
const allOrders = $('orders-show-all'); // past orders too
let closing = false;

// The checkboxes of the rows the search leaves.
const visibleBoxes = () => [...$('positions-body').querySelectorAll('tr:not([hidden]) input[type=checkbox]')];

// A row the search hides is not selected any more, so "close selected" never closes a position that does not show.
function filterPositions() {
  const body = $('positions-body');
  filterRows(body, $('positions-search'));
  for (const box of body.querySelectorAll('tr[hidden] input[type=checkbox]:checked')) {
    box.checked = false;
    selected.delete(box.closest('tr').dataset.symbol);
  }
  showTotal(body, $('positions-total'));
  syncSelection();
}

// Sync the "select all" box and the close button with the checked rows.
function syncSelection() {
  const boxes = visibleBoxes();
  const n = boxes.filter((b) => b.checked).length;
  allBox.checked = n > 0 && n === boxes.length;
  allBox.indeterminate = n > 0 && n < boxes.length;
  closeBtn.disabled = closing || n === 0;
  closeBtn.textContent = n ? `סגור ${n} נבחרות במחיר שוק` : 'סגור נבחרות במחיר שוק';
}

async function loadAccount() {
  const a = await api('/api/account');
  $('acc-equity').textContent = usd(a.equity);
  $('acc-cash').textContent = usd(a.cash);
  $('acc-buying').textContent = usd(a.buyingPower);
}

async function loadPositions() {
  const { positions } = await api('/api/positions');
  const body = $('positions-body');
  body.replaceChildren();
  const open = new Set(positions.map((p) => p.symbol));
  for (const s of selected) if (!open.has(s)) selected.delete(s); // drop closed positions
  for (const p of positions) {
    const pl = Number(p.unrealizedPl);
    const tr = document.createElement('tr');
    tr.dataset.pl = pl;
    setSearch(tr, p.symbol, p.notes.map((n) => n.text));
    pickable(tr, p.symbol);
    const boxCell = document.createElement('td');
    const box = document.createElement('input');
    box.type = 'checkbox';
    box.className = 'form-check-input';
    box.checked = selected.has(p.symbol);
    box.setAttribute('aria-label', `בחר ${p.symbol}`);
    box.addEventListener('click', (e) => e.stopPropagation()); // select only, do not open the symbol
    box.addEventListener('change', () => {
      if (box.checked) selected.add(p.symbol);
      else selected.delete(p.symbol);
      syncSelection();
    });
    boxCell.append(box);
    tr.append(
      boxCell,
      symbolCell(p.symbol),
      cell(num(p.qty), { ltr: true }),
      cell(usd(p.avgEntryPrice), { ltr: true }),
      cell(usd(p.currentPrice), { ltr: true }),
      cell(usd(p.marketValue), { ltr: true }),
      cell(usd(p.unrealizedPl), { ltr: true, cls: pl >= 0 ? 'text-up' : 'text-down' }),
      notesCell(p.notes),
    );
    body.append(tr);
  }
  markShown(body, shown);
  $('positions-foot').classList.toggle('d-none', positions.length === 0);
  $('positions-empty').classList.toggle('d-none', positions.length > 0);
  $('close-group').classList.toggle('d-none', positions.length === 0);
  allBox.disabled = positions.length === 0;
  filterPositions();
  return positions;
}

let ordersRequest = 0;
async function loadOrders() {
  const request = ++ordersRequest;
  const includePast = allOrders.checked;
  const { orders } = await api('/api/orders');
  const open = new Set(orders.map((o) => o.id));
  const rows = includePast ? (await api('/api/orders?status=all')).orders : orders;
  if (request !== ordersRequest) return null;
  if (includePast) {
    const listed = new Set(rows.map((o) => o.id));
    rows.push(...orders.filter((o) => !listed.has(o.id)));
  }
  const body = $('orders-body');
  body.replaceChildren();
  for (const o of rows) {
    const tr = document.createElement('tr');
    setSearch(tr, o.symbol, [o.note]);
    pickable(tr, o.symbol);
    const btnCell = document.createElement('td');
    const btn = document.createElement('button');
    btn.className = 'btn btn-sm btn-outline-danger';
    btn.textContent = 'ביטול';
    btn.addEventListener('click', (e) => {
      e.stopPropagation(); // cancel only, do not open the symbol
      const text = `לבטל: ${SIDE[o.side] || o.side} ${num(o.qty)} ${o.symbol}?`;
      if (confirmOrder(text, false)) cancelOrder(o.id, btn);
    });
    if (open.has(o.id)) btnCell.append(btn);
    tr.append(
      cell(dateTime(o.createdAt)),
      symbolCell(o.symbol),
      cell(SIDE[o.side] || o.side),
      cell(TYPE[o.type] || o.type),
      cell(num(o.qty), { ltr: true }),
      cell(orderPrice(o.limitPrice ?? o.stopPrice), { ltr: true }),
      cell(o.filledAvgPrice ? usd(o.filledAvgPrice) : '-', { ltr: true }),
      cell(o.status, { ltr: true }),
      editNoteCell(o, (text) => showMessage(tradeMsg, text)),
      btnCell,
    );
    body.append(tr);
  }
  markShown(body, shown);
  filterRows(body, $('orders-search'));
  $('orders-empty').classList.toggle('d-none', rows.length > 0);
  return orders; // the chart draws lines for open orders only
}

async function refresh() {
  hideMessage(tradeMsg);
  try {
    const [, positions, orders] = await Promise.all([loadAccount(), loadPositions(), loadOrders()]);
    if (!orders) return;
    document.dispatchEvent(new CustomEvent('trades-changed', { detail: { positions, orders } })); // chart lines
  } catch (err) {
    showMessage(tradeMsg, err.message);
  }
}

async function cancelOrder(id, btn) {
  btn.disabled = true;
  try {
    await api(`/api/orders/${encodeURIComponent(id)}`, { method: 'DELETE' });
    await refresh();
  } catch (err) {
    showMessage(tradeMsg, err.message);
    btn.disabled = false;
  }
}

allBox.addEventListener('change', () => {
  const on = allBox.checked; // read once: syncSelection() changes allBox during the loop
  for (const box of visibleBoxes()) {
    box.checked = on;
    box.dispatchEvent(new Event('change'));
  }
});

// Close each selected position with a market order. One failure does not stop the others.
closeBtn.addEventListener('click', async () => {
  if (closing) return;
  const symbols = [...selected];
  if (!symbols.length || !confirmOrder(`לסגור במחיר שוק: ${symbols.join(', ')}?`)) return;
  hideMessage(tradeMsg);
  closing = closeBtn.disabled = true;
  const results = await Promise.allSettled(
    symbols.map((s) => api(`/api/positions/${encodeURIComponent(s)}`, {
      method: 'DELETE', body: JSON.stringify({ note: closeNote.value.trim() }),
    })),
  );
  const errors = results.filter((r) => r.status === 'rejected').map((r) => r.reason.message);
  const noNote = results.filter((r) => r.value?.noteFailed).map((r) => r.value.symbol);
  if (noNote.length) errors.push(`${noNote.join(', ')}: ${NOTE_FAILED}`);
  if (!errors.length) closeNote.value = '';
  await refresh();
  closing = false;
  syncSelection();
  if (errors.length) showMessage(tradeMsg, errors.join('\n'));
});

orderForm.type.addEventListener('change', () => {
  const limit = orderForm.type.value === 'limit';
  $('limit-group').classList.toggle('d-none', !limit);
  orderForm.limitPrice.required = limit;
});

orderForm.addEventListener('submit', async (e) => {
  e.preventDefault();
  hideMessage(orderMsg);
  const f = orderForm;
  const limit = f.limitPrice.valueAsNumber;
  if (f.type.value === 'limit' && limit > 0 && limit !== Number(limit.toFixed(limit < 1 ? 4 : 2))) {
    showMessage(orderMsg, LIMIT_PRECISION);
    return;
  }
  const price = f.type.value === 'limit' ? `בלימיט ${orderPrice(f.limitPrice.value)}` : 'במחיר שוק';
  if (!confirmOrder(`${SIDE[f.side.value]} ${f.qty.value} ${f.symbol.value.trim().toUpperCase()} ${price}. לשלוח?`, false)) return;
  const btn = f.querySelector('button[type=submit]');
  btn.disabled = true;
  try {
    const o = await placeOrder({
      symbol: f.symbol.value.trim().toUpperCase(),
      side: f.side.value,
      type: f.type.value,
      qty: f.qty.value,
      limitPrice: f.type.value === 'limit' ? f.limitPrice.value : '',
      note: f.note.value.trim(),
    });
    if (o.noteFailed) showMessage(orderMsg, `${o.symbol}: ${NOTE_FAILED}`);
    else showMessage(orderMsg, `הפקודה נשלחה: ${SIDE[o.side]} ${num(o.qty)} ${o.symbol} (${o.status})`, 'success');
    f.note.value = ''; // the next order has its own reason
    await refresh();
  } catch (err) {
    showMessage(orderMsg, err.message);
  } finally {
    btn.disabled = false;
  }
});

// The order symbol follows the chart; it can still be edited before sending.
document.addEventListener('symbol-loaded', (e) => {
  orderForm.symbol.value = e.detail;
  shown = e.detail;
  markShown($('positions-body'), shown);
  markShown($('orders-body'), shown);
});

$('positions-search').addEventListener('input', filterPositions);
$('orders-search').addEventListener('input', () => filterRows($('orders-body'), $('orders-search')));
allOrders.addEventListener('change', refresh);
$('refresh-btn').addEventListener('click', refresh);
document.addEventListener('orders-changed', refresh); // orders sent from the scanner
refresh();
