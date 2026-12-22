// The "stop 1.5 ATR + risk 1%" option of the scanner: it sets the quantity of each row and shows the stop price.
// Each row also shows its amount (quantity × price), and the selected rows their total, with the option on or off.
import { api, num, usd, orderPrice, showMessage } from './common.js';
import { sizing, STOP_ATR } from './risk.js';

const $ = (id) => document.getElementById(id);
const box = $('scan-risk');
const list = $('scan-list');
const qtyAll = $('scan-qty-all');
const total = $('scan-total');
let equity = 0; // of the account the orders of this list go to; 0 = not known
let current = null; // the scan in the list

// riskOf is the stop and quantity of a row, or its error; null when the option is off.
export function riskOf(tr) {
  if (!box.checked) return null;
  return sizing({
    price: Number(tr.dataset.quote), atr: Number(tr.dataset.atr), equity, short: tr.dataset.signal === 'sell',
  });
}

// noStop tells if the option is on and the row has no stop; then it shows why in msg.
export function noStop(tr, msg) {
  const error = riskOf(tr)?.error;
  if (error) showMessage(msg, `${tr.dataset.symbol}: ${error}. הפקודה לא נשלחה.`);
  return !!error;
}

// The stop in the text of a confirm, e.g. ", סטופ 123.45 $".
export function stopText(tr) {
  const r = riskOf(tr);
  return r ? `, סטופ ${orderPrice(r.stop)}` : '';
}

// The stop in the automatic note of an order.
export function stopNote(r) {
  return `, סטופ ${r.stop} (${STOP_ATR} ATR, ATR ${num(r.atr)})`;
}

const amountOf = (tr) => Number(tr.querySelector('.scan-qty').value) * Number(tr.dataset.quote ?? tr.dataset.price);

// The amount of a row, under its quantity; hidden without a valid quantity.
function paintAmount(tr, qty) {
  let line = tr.querySelector('.scan-amount');
  if (!line) {
    line = document.createElement('div');
    line.className = 'small text-nowrap scan-amount';
    line.title = 'כמות × מחיר';
    qty.after(line);
  }
  const amount = amountOf(tr);
  line.hidden = !(amount > 0);
  line.textContent = `סכום ${usd(amount)}`;
}

function paint(tr) {
  const qty = tr.querySelector('.scan-qty');
  if (!qty) return; // an exit row closes the whole position
  const r = riskOf(tr);
  const line = tr.querySelector('.scan-stop');
  qty.readOnly = !!r;
  line.hidden = !r;
  if (r) qty.value = r.qty ?? '';
  paintAmount(tr, qty);
  if (!r) return;
  line.textContent = r.error ?? `סטופ ${orderPrice(r.stop)}`;
  line.title = r.error ? '' : `${STOP_ATR} ATR מהמחיר. ATR: ${num(r.atr)}`;
  line.classList.toggle('text-danger', !!r.error);
}

// The amounts of the selected rows that the search leaves, buys and short sales apart.
export function paintTotal() {
  const sums = { קנייה: 0, שורט: 0 };
  for (const b of list.querySelectorAll('tr:not([hidden]) .scan-select:checked')) {
    const tr = b.closest('tr');
    sums[tr.dataset.signal === 'sell' ? 'שורט' : 'קנייה'] += amountOf(tr);
  }
  const parts = Object.entries(sums).filter(([, v]) => v > 0).map(([k, v]) => `${k} ${usd(v)}`);
  total.hidden = !parts.length;
  total.textContent = `סכום הנבחרות: ${parts.join(' · ')}`;
}

export function paintRisk() {
  qtyAll.disabled = box.checked;
  for (const tr of list.children) paint(tr);
  paintTotal();
}

// paperOnly tells if the orders of a scan go to the paper account only: those of the two strategies.
export const paperOnly = (scan) => Boolean(scan?.strategy || scan?.trendBot);

// loadRisk reads the equity for the orders of a scan, then sets the rows. Without it no row gets a stop.
export async function loadRisk(scan) {
  current = scan;
  equity = 0;
  paintRisk();
  if (!box.checked || !scan?.matches.length) return;
  try {
    const a = await api(`/api/account${paperOnly(scan) ? '?paper=true' : ''}`); // the strategies trade on the paper account only
    if (scan !== current) return; // another scan came in the meantime
    equity = Number(a.equity);
  } catch (err) {
    console.warn('equity:', err.message);
  }
  paintRisk();
}

// initRisk calls onOff after the option is turned off, to bring the quantity of the list back.
export function initRisk(onOff) {
  box.addEventListener('change', () => {
    if (!box.checked) onOff();
    loadRisk(current);
  });
  for (const el of [list, qtyAll]) el.addEventListener('input', paintRisk); // a new quantity changes the amount
  paintRisk();
}
