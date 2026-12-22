// Orders from the scanner list: a buy, or a short sale on a row with a sell signal, each with a note.
import { api, placeOrder, num, showMessage, hideMessage, confirmOrder } from './common.js';
import { NOTE_FAILED } from './notes.js';
import { frameOf, FRAME_NAME } from './chart-time.js';
import { riskOf, stopNote, stopText, paintRisk, noStop, paperOnly } from './scan-risk.js';
import { refreshPrices } from './scan-prices.js';

const BOT = '7 אינדיקטורים';
const dayFmt = new Intl.DateTimeFormat('en-GB', {
  timeZone: 'Asia/Jerusalem', day: '2-digit', month: '2-digit', year: '2-digit',
});

// A row with a sell signal opens a short position; all other rows buy.
export const isShort = (tr) => tr.dataset.signal === 'sell';

// The text of the bulk button: how many selected rows it buys and how many it sells short.
export function bulkText(rows) {
  const shorts = rows.filter(isShort).length;
  const buys = rows.length - shorts;
  const parts = [];
  if (buys) parts.push(`קנה ${buys}`);
  if (shorts) parts.push(`מכור ${shorts} בשורט`);
  return `${parts.join(', ') || 'שלח נבחרות'} במחיר שוק`;
}

// autoNote tells which scan an order came from, e.g. "SMA 200, איתות קנייה, יומי, 18/12/26" (the day of the scan).
function autoNote(scan, tr) {
  const risk = riskOf(tr);
  return scanNote(scan, tr) + (risk ? stopNote(risk) : '');
}

function scanNote(scan, tr) {
  if (scan.trendBot) return `${BOT}, ${isShort(tr) ? 'מכירה בשורט' : 'קנייה'}, ${FRAME_NAME[frameOf(scan)]}, ${dayFmt.format(new Date(scan.finishedAt))}`;
  if (scan.strategy) return `אסטרטגיית EliChTrade${scan.h4 ? ' 4 שעות' : ''}, קנייה, ${dayFmt.format(new Date(scan.finishedAt))}`;
  const rule = scan.smaTurn
    ? `SMA 200${scan.macdConfirm ? ' + MACD' : ''}, איתות ${isShort(tr) ? 'מכירה' : 'קנייה'}`
    : `ממוצעים קרובים עד ${num(scan.maxSpreadPct)}%${scan.priceClose ? ' כולל המחיר' : ''}`;
  return `${rule}, ${FRAME_NAME[frameOf(scan)]}, ${dayFmt.format(new Date(scan.finishedAt))}`;
}

// Send a market order for each row, with the quantity in its field, and with its stop loss when that option is on. All get the same note;
// without one, each gets the automatic note of its scan.
// One failure does not stop the others; the result of all orders shows in one message.
async function sendOrders(rows, scan, note, msg) {
  hideMessage(msg);
  const results = await Promise.allSettled(rows.map((tr) => placeOrder({
    symbol: tr.dataset.symbol, type: 'market', qty: tr.querySelector('.scan-qty').value,
    note: note.trim() || autoNote(scan, tr),
    ...(isShort(tr) ? { side: 'sell', short: true } : { side: 'buy' }),
    ...(riskOf(tr) && { stopPrice: riskOf(tr).stop }),
    ...(paperOnly(scan) && { paper: true }), // never the live account
  })));
  const ok = results.filter((r) => r.status === 'fulfilled').map((r) => r.value);
  results.forEach((r, i) => {
    if (r.status === 'fulfilled') rows[i].querySelector('.scan-select').checked = false;
  });
  const sent = (side) => ok.filter((o) => o.side === side).map((o) => `${num(o.qty)} ${o.symbol}`).join(', ');
  const errors = results.flatMap((r, i) => (r.status === 'rejected' ? [`${rows[i].dataset.symbol}: ${r.reason.message}`] : []));
  const noNote = ok.filter((o) => o.noteFailed).map((o) => o.symbol);
  if (noNote.length) errors.push(`${noNote.join(', ')}: ${NOTE_FAILED}`);
  if (ok.length) document.dispatchEvent(new Event('orders-changed')); // trade.js reloads positions and orders
  const lines = [];
  if (sent('buy')) lines.push(`נשלחה קנייה במחיר שוק: ${sent('buy')}`);
  if (sent('sell')) lines.push(`נשלחה מכירה בשורט במחיר שוק: ${sent('sell')}`);
  showMessage(msg, [...lines, ...errors].join('\n'), errors.length ? 'danger' : 'success');
}

// Check the price before confirmation. Selection and visibility can change during the request.
export async function submitRows(all, scan, note, msg, bulk) {
  if (riskOf(all[0])) {
    await refreshPrices(all);
    paintRisk();
  }
  all = all.filter((tr) => tr.isConnected && !tr.hidden && (!bulk || tr.querySelector('.scan-select').checked));
  if (!all.length) return;
  const ask = (text) => paperOnly(scan) ? !bulk || confirm(`חשבון דמו.\n\n${text}`) : confirmOrder(text, bulk);
  if (!bulk) {
    const [tr] = all;
    if (noStop(tr, msg)) return;
    const qty = tr.querySelector('.scan-qty').value;
    const text = `${isShort(tr) ? 'מכירה בשורט' : 'קנייה'}: ${qty} ${tr.dataset.symbol} במחיר שוק${stopText(tr)}. לשלוח?`;
    if (ask(text)) await sendOrders(all, scan, note, msg);
    return;
  }
  const rows = all.filter((tr) => !riskOf(tr)?.error);
  const omitted = all.filter((tr) => riskOf(tr)?.error).map((tr) => tr.dataset.symbol).join(', ');
  const summary = (list) => list.map((tr) => `${tr.querySelector('.scan-qty').value} ${tr.dataset.symbol}${stopText(tr)}`)
    .join(riskOf(all[0]) ? '\n' : ', ');
  const buys = rows.filter((tr) => !isShort(tr));
  const shorts = rows.filter(isShort);
  const lines = ['לשלוח במחיר שוק?'];
  if (buys.length) lines.push(`קנייה: ${summary(buys)}`);
  if (shorts.length) lines.push(`מכירה בשורט: ${summary(shorts)}`);
  if (omitted) lines.push(`לא יישלחו, אין סטופ: ${omitted}`);
  if (!rows.length) {
    if (omitted) showMessage(msg, `אין סטופ, הפקודות לא נשלחו: ${omitted}`);
    return;
  }
  if (ask(lines.join('\n'))) await sendOrders(rows, scan, note, msg);
}

// closeHeld closes a whole position of the paper account, for an exit signal of a strategy.
// It returns true when the order was sent.
export async function closeHeld(symbol, scan, note, msg) {
  hideMessage(msg);
  try {
    const o = await api(`/api/positions/${encodeURIComponent(symbol)}`, {
      method: 'DELETE',
      body: JSON.stringify({
        paper: true,
        note: note.trim() || `${scan.trendBot ? `${BOT}, יציאה` : `אסטרטגיית EliChTrade${scan.h4 ? ' 4 שעות' : ''}, מכירה`}, ${dayFmt.format(new Date(scan.finishedAt))}`,
      }),
    });
    document.dispatchEvent(new Event('orders-changed'));
    const sent = `נשלחה סגירה במחיר שוק: ${symbol}`;
    showMessage(msg, o.noteFailed ? `${sent}\n${NOTE_FAILED}` : sent, o.noteFailed ? 'danger' : 'success');
    return true;
  } catch (err) {
    showMessage(msg, err.message);
    return false;
  }
}
