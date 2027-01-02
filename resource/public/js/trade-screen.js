// The trading screen (docs/trading-screen-plan.md): the "מסחר" button shows 2 charts of the same stock and an order
// bar outside them; a button hides or shows the side panel. Both choices are kept in this browser.
import { placeOrder, confirmOrder, showMessage, hideMessage, num, orderPrice } from './common.js';

const $ = (id) => document.getElementById(id);
const modeBtn = $('trade-mode');
const panelBtn = $('panel-toggle');
const form = $('trade-bar');
const msg = $('quick-msg');
const SIDE = { buy: 'קנייה', sell: 'מכירה' };
const LIMIT_PRECISION = 'במחיר לימיט מותרות עד שתי ספרות אחרי הנקודה, ובמחיר נמוך מדולר עד ארבע ספרות.';

function setMode(on) {
  document.body.classList.toggle('trade-mode', on);
  modeBtn.setAttribute('aria-pressed', on);
  modeBtn.classList.toggle('active', on);
  localStorage.setItem('trade-mode', on ? '1' : '');
  if (on) document.dispatchEvent(new Event('trade-mode'));
}

function setPanel(hidden) {
  document.body.classList.toggle('panel-hidden', hidden);
  panelBtn.setAttribute('aria-pressed', hidden);
  panelBtn.textContent = hidden ? 'הצג את הצד' : 'הסתר את הצד';
  localStorage.setItem('panel-hidden', hidden ? '1' : '');
}

modeBtn.addEventListener('click', () => setMode(!document.body.classList.contains('trade-mode')));
panelBtn.addEventListener('click', () => setPanel(!document.body.classList.contains('panel-hidden')));
setMode(localStorage.getItem('trade-mode') === '1');
setPanel(localStorage.getItem('panel-hidden') === '1');

// The limit price follows the price of the chart until the user changes it; a new stock starts again.
let edited = false;
const round = (p) => Number(p.toFixed(p < 1 ? 4 : 2));
form.limitPrice.addEventListener('input', () => { edited = true; });
document.addEventListener('symbol-loaded', (e) => {
  form.symbol.value = e.detail;
  edited = false;
});
document.addEventListener('price-loaded', ({ detail: { symbol, price } }) => {
  if (symbol === form.symbol.value && !edited && price > 0) form.limitPrice.value = round(price);
});
const showLimit = () => {
  const limit = form.type.value === 'limit';
  form.limitPrice.disabled = !limit;
  form.limitPrice.required = limit;
};
form.querySelectorAll('[name=type]').forEach((r) => r.addEventListener('change', showLimit));
showLimit();

form.addEventListener('submit', async (e) => {
  e.preventDefault();
  hideMessage(msg);
  const side = e.submitter?.value;
  const symbol = form.symbol.value.trim().toUpperCase();
  if (!SIDE[side] || !symbol || !form.checkValidity()) {
    form.reportValidity();
    return;
  }
  const limit = form.type.value === 'limit';
  const p = form.limitPrice.valueAsNumber;
  if (limit && p !== round(p)) {
    showMessage(msg, LIMIT_PRECISION);
    return;
  }
  const price = limit ? `בלימיט ${orderPrice(form.limitPrice.value)}` : 'במחיר שוק';
  if (!confirmOrder(`${SIDE[side]} ${form.qty.value} ${symbol} ${price}. לשלוח?`, false)) return;
  const buttons = form.querySelectorAll('button[type=submit]');
  buttons.forEach((b) => { b.disabled = true; });
  try {
    const o = await placeOrder({
      symbol, side, type: form.type.value, qty: form.qty.value, limitPrice: limit ? form.limitPrice.value : '', note: '',
    });
    showMessage(msg, `הפקודה נשלחה: ${SIDE[o.side]} ${num(o.qty)} ${o.symbol} (${o.status})`, 'success');
    document.dispatchEvent(new Event('orders-changed')); // the positions and the orders tabs refresh
  } catch (err) {
    showMessage(msg, err.message);
  } finally {
    buttons.forEach((b) => { b.disabled = false; });
  }
});
