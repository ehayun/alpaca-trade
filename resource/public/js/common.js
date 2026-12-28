// Shared helpers: API calls and Hebrew/US formatting.

// The account this page shows: paper, or live (real money), or the account of the automatic trader, when the server
// has their keys. It goes with each request. The choice is kept per tab, so a new tab always starts on the paper account.
const accountInputs = [...document.querySelectorAll('[name=account]')]; // empty with the paper account only
const account = accountInputs.find((i) => i.value === sessionStorage.getItem('account')) ?? accountInputs[0];
const real = account?.dataset.paper === 'false'; // real money
if (account) {
  account.checked = true;
  document.getElementById('badge-paper').hidden = real;
  document.getElementById('badge-live').hidden = !real;
}
accountInputs.forEach((i) => i.addEventListener('change', () => {
  sessionStorage.setItem('account', i.value);
  sessionStorage.setItem('accountSwitched', '1'); // after the reload: the positions tab of the new account
  location.reload();
}));
if (sessionStorage.getItem('accountSwitched')) {
  sessionStorage.removeItem('accountSwitched');
  addEventListener('DOMContentLoaded', () => document.getElementById('tab-positions').click()); // after all modules, with their listeners
}

// confirmOrder asks before an order, a cancel or a close. On the live account it always asks, and says that it is
// real money; on the paper account only when onPaper is true.
export function confirmOrder(text, onPaper = true) {
  if (real) return confirm(`כסף אמיתי! הפעולה תתבצע בחשבון האמיתי.\n\n${text}`);
  return !onPaper || confirm(text);
}

// api calls a JSON endpoint wrapped by GoFrame's {code, message, data} envelope.
export async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { 'Content-Type': 'application/json', ...(account && { 'X-Account': account.value }) },
    ...options,
  });
  if (res.status === 401) {
    location.href = '/login'; // the 60-minute login cookie expired
    throw Object.assign(new Error('נדרשת התחברות'), { code: 401 });
  }
  let body;
  try {
    body = await res.json();
  } catch {
    throw new Error('שגיאת שרת, נסו שוב');
  }
  if (body.code !== 0) throw Object.assign(new Error(body.message || 'שגיאה לא צפויה'), { code: body.code });
  return body.data;
}

const submitting = new Set();
const IN_PROGRESS = 'פקודה למניה זו כבר נשלחת';
const UNKNOWN_ORDER = 'לא ידוע אם הפקודה התקבלה. יש לבדוק מול Alpaca לפני שליחה נוספת.';
const CHECKED_ORDER = 'בדקת את מצב הפקודה מול Alpaca וברצונך לשלוח פקודה חדשה?';

// Keep the order ID across a lost browser response or a reload in this tab.
export async function placeOrder(order) {
  const target = order.paper ? 'paper' : account?.value ?? 'paper';
  const key = `pending-order:${target}:${order.symbol}:${order.side}`;
  if (submitting.has(key)) throw new Error(IN_PROGRESS);
  const previous = sessionStorage.getItem(key);
  if (previous && !confirm(`${order.symbol} · ${previous}\n${CHECKED_ORDER}`)) {
    throw new Error(`${UNKNOWN_ORDER} ${previous}`);
  }
  const clientOrderId = Array.from(crypto.getRandomValues(new Uint8Array(16)), (v) => v.toString(16).padStart(2, '0')).join('');
  sessionStorage.setItem(key, clientOrderId);
  submitting.add(key);
  try {
    const result = await api('/api/orders', { method: 'POST', body: JSON.stringify({ ...order, clientOrderId }) });
    sessionStorage.removeItem(key);
    return result;
  } catch (err) {
    if ([401, 51, 1001].includes(err.code)) {
      sessionStorage.removeItem(key); // authentication, validation or a known rejection
      throw err;
    }
    throw new Error(`${UNKNOWN_ORDER} ${clientOrderId}`);
  } finally {
    submitting.delete(key);
  }
}

const usdFmt = new Intl.NumberFormat('he-IL', { style: 'currency', currency: 'USD' });
const subDollarFmt = new Intl.NumberFormat('he-IL', { style: 'currency', currency: 'USD', maximumFractionDigits: 4 });
const numFmt = new Intl.NumberFormat('he-IL', { maximumFractionDigits: 4 });
const dateTimeFmt = new Intl.DateTimeFormat('he-IL', {
  timeZone: 'Asia/Jerusalem',
  day: '2-digit', month: '2-digit', year: 'numeric', hour: '2-digit', minute: '2-digit',
});

export const usd = (v) => (v === null || v === undefined || v === '' ? '-' : usdFmt.format(Number(v)));
export const orderPrice = (v) => (Number(v) > 0 && Number(v) < 1 ? subDollarFmt.format(v) : usd(v));
export const num = (v) => (v === null || v === undefined || v === '' ? '-' : numFmt.format(Number(v)));
export const dateTime = (s) => dateTimeFmt.format(new Date(s));

// showMessage puts text into a Bootstrap alert element and reveals it.
export function showMessage(el, text, kind = 'danger') {
  el.className = `alert alert-${kind} alert-dismissible`;
  el.textContent = text;
  // Bootstrap's JS is not loaded, so the close button gets its own handler.
  const close = document.createElement('button');
  close.type = 'button';
  close.className = 'btn-close';
  close.setAttribute('aria-label', 'סגירה');
  close.addEventListener('click', () => hideMessage(el));
  el.append(close);
  clearTimeout(hideTimers.get(el)); // a new message gets the full 10 seconds
  hideTimers.set(el, setTimeout(() => hideMessage(el), 10_000));
}
const hideTimers = new WeakMap(); // message element -> auto-hide timer

export function hideMessage(el) {
  el.className = 'alert d-none';
  el.textContent = '';
}

// showTab shows the panel of a tab and hides the other panels of its tab list.
function showTab(tab) {
  tab.closest('[role=tablist]').querySelectorAll('[role=tab]').forEach((t) => {
    const on = t === tab;
    t.classList.toggle('active', on);
    t.setAttribute('aria-selected', on);
    document.getElementById(t.getAttribute('aria-controls')).hidden = !on;
  });
}
// One listener for all tab lists on the page (side panel tabs and chart/info tabs).
document.addEventListener('click', (e) => {
  const tab = e.target.closest('[role=tab]');
  if (tab) showTab(tab);
});

// openSymbol loads a symbol into the chart (and so the info tabs and the order form).
export function openSymbol(symbol) {
  const form = document.getElementById('bars-form');
  form.symbol.value = symbol;
  form.requestSubmit();
  // Bring the chart into view when the row that was clicked is far from it.
  const top = form.getBoundingClientRect().top;
  if (top < 0 || top > innerHeight) form.scrollIntoView({ behavior: 'smooth' });
}

// pickable makes a table row open its symbol on click, Enter or Space.
export function pickable(tr, symbol) {
  tr.dataset.symbol = symbol;
  tr.tabIndex = 0;
  tr.classList.add('row-pick');
  tr.addEventListener('click', () => openSymbol(symbol));
  tr.addEventListener('keydown', (e) => {
    if (e.target === tr && (e.key === 'Enter' || e.key === ' ')) {
      e.preventDefault();
      openSymbol(symbol);
    }
  });
}

// Up/Down arrows move between the rows of a list; the chart follows when the key stops (no request per row).
let arrowTimer;
document.addEventListener('keydown', (e) => {
  const tr = e.target;
  if ((e.key !== 'ArrowDown' && e.key !== 'ArrowUp') || !tr.classList?.contains('row-pick')) return;
  let next = tr;
  do next = e.key === 'ArrowDown' ? next.nextElementSibling : next.previousElementSibling;
  while (next && next.hidden); // skip rows the search filter hides
  e.preventDefault(); // no page scroll
  if (!next) return;
  next.focus();
  clearTimeout(arrowTimer);
  arrowTimer = setTimeout(() => openSymbol(next.dataset.symbol), 250);
});

// markShown highlights the rows of the symbol that is on the chart.
export function markShown(body, symbol) {
  for (const tr of body.children) {
    const on = tr.dataset.symbol === symbol;
    tr.classList.toggle('table-primary', on);
    if (on) tr.setAttribute('aria-current', 'true');
    else tr.removeAttribute('aria-current');
  }
}

// cell builds a <td>; numbers and symbols are isolated so they don't flip inside RTL text.
export function cell(text, { ltr = false, cls = '' } = {}) {
  const td = document.createElement('td');
  if (cls) td.className = cls;
  if (ltr) {
    const b = document.createElement('bdi');
    b.textContent = text;
    td.append(b);
  } else {
    td.textContent = text;
  }
  return td;
}

// Favorites: a star on each symbol row of each list. The symbols are kept in an Alpaca watchlist.
const favorites = new Set();
const favError = (err) => showMessage(document.getElementById('trade-msg'), err.message);
const favChanged = () => document.dispatchEvent(new Event('favorites-changed')); // fav.js draws the favorites tab

// favoriteSymbols returns the favorite symbols, in the order they were marked.
export const favoriteSymbols = () => [...favorites];

function paintStar(btn) {
  const on = favorites.has(btn.dataset.fav);
  btn.textContent = on ? '★' : '☆';
  btn.setAttribute('aria-pressed', on);
}

// paintStars updates the stars of one symbol in all lists (all symbols when there is no argument).
function paintStars(symbol) {
  document.querySelectorAll('.fav-btn').forEach((btn) => {
    if (!symbol || btn.dataset.fav === symbol) paintStar(btn);
  });
}

// Rows made before this answer show an empty star; paintStars corrects them.
api('/api/favorites').then(({ symbols }) => {
  symbols.forEach((s) => favorites.add(s));
  paintStars();
  favChanged();
}).catch(favError);

// favStar builds the star button that marks a symbol as favorite, or removes the mark.
export function favStar(symbol) {
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'btn btn-link fav-btn';
  btn.dataset.fav = symbol;
  btn.setAttribute('aria-label', `מועדף: ${symbol}`);
  paintStar(btn);
  btn.addEventListener('click', async (e) => {
    e.stopPropagation(); // mark only, do not open the symbol
    const on = favorites.has(symbol);
    btn.disabled = true;
    try {
      if (on) await api(`/api/favorites/${encodeURIComponent(symbol)}`, { method: 'DELETE' });
      else await api('/api/favorites', { method: 'POST', body: JSON.stringify({ symbol }) });
      if (on) favorites.delete(symbol);
      else favorites.add(symbol);
      paintStars(symbol);
      favChanged();
    } catch (err) {
      favError(err);
    } finally {
      btn.disabled = false;
    }
  });
  return btn;
}

// symbolCell builds the symbol <td> of a list row: the favorite star, then the symbol.
export function symbolCell(symbol, cls = '') {
  const td = cell(symbol, { ltr: true, cls });
  td.prepend(favStar(symbol), ' ');
  return td;
}
