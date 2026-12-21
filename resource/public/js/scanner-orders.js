// Orders from the scanner list: a buy, or a short sale on a row with a sell signal, each with a note.
import { api, num, showMessage, hideMessage } from './common.js';
import { NOTE_FAILED } from './notes.js';
import { frameOf, FRAME_NAME } from './chart-time.js';
import { riskOf, stopNote, stopText } from './scan-risk.js';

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
  if (scan.strategy) return `אסטרטגיית EliChTrade${scan.h4 ? ' 4 שעות' : ''}, קנייה, ${dayFmt.format(new Date(scan.finishedAt))}`;
  const rule = scan.smaTurn
    ? `SMA 200${scan.macdConfirm ? ' + MACD' : ''}, איתות ${isShort(tr) ? 'מכירה' : 'קנייה'}`
    : `ממוצעים קרובים עד ${num(scan.maxSpreadPct)}%${scan.priceClose ? ' כולל המחיר' : ''}`;
  return `${rule}, ${FRAME_NAME[frameOf(scan)]}, ${dayFmt.format(new Date(scan.finishedAt))}`;
}

// Send a market order for each row, with the quantity in its field, and with its stop loss when that option is on. All get the same note;
// without one, each gets the automatic note of its scan.
// One failure does not stop the others; the result of all orders shows in one message.
export async function sendOrders(rows, scan, note, msg) {
  hideMessage(msg);
  const results = await Promise.allSettled(rows.map((tr) => api('/api/orders', {
    method: 'POST',
    body: JSON.stringify({
      symbol: tr.dataset.symbol, type: 'market', qty: tr.querySelector('.scan-qty').value,
      note: note.trim() || autoNote(scan, tr),
      ...(isShort(tr) ? { side: 'sell', short: true } : { side: 'buy' }),
      ...(riskOf(tr) && { stopPrice: riskOf(tr).stop }),
      ...(scan.strategy && { paper: true }), // never the live account
    }),
  })));
  const ok = results.filter((r) => r.status === 'fulfilled').map((r) => r.value);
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

// sendSelected asks once, then sends the selected rows. A row without a stop, when the stop option is on, is not sent.
export async function sendSelected(all, scan, note, msg, ask) {
  const rows = all.filter((tr) => !riskOf(tr)?.error);
  const noStop = all.filter((tr) => riskOf(tr)?.error).map((tr) => tr.dataset.symbol).join(', ');
  const summary = (list) => list.map((tr) => `${tr.querySelector('.scan-qty').value} ${tr.dataset.symbol}${stopText(tr)}`)
    .join(riskOf(all[0]) ? '\n' : ', ');
  const buys = rows.filter((tr) => !isShort(tr));
  const shorts = rows.filter(isShort);
  const lines = ['לשלוח במחיר שוק?'];
  if (buys.length) lines.push(`קנייה: ${summary(buys)}`);
  if (shorts.length) lines.push(`מכירה בשורט: ${summary(shorts)}`);
  if (noStop) lines.push(`לא יישלחו, אין סטופ: ${noStop}`);
  if (!rows.length) {
    if (noStop) showMessage(msg, `אין סטופ, הפקודות לא נשלחו: ${noStop}`);
    return;
  }
  if (ask(lines.join('\n'))) await sendOrders(rows, scan, note, msg);
}

// closeHeld closes a whole position of the paper account, for an exit signal of the strategy.
// It returns true when the order was sent.
export async function closeHeld(symbol, scan, note, msg) {
  hideMessage(msg);
  try {
    const o = await api(`/api/positions/${encodeURIComponent(symbol)}`, {
      method: 'DELETE',
      body: JSON.stringify({
        paper: true,
        note: note.trim() || `אסטרטגיית EliChTrade${scan.h4 ? ' 4 שעות' : ''}, מכירה, ${dayFmt.format(new Date(scan.finishedAt))}`,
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
