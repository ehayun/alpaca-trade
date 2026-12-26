// Automatic trader tab: the log of the trader on its own account (docs/auto-trader-plan.md), the newest first.
// The positions and the orders of the account are in the other tabs, with the account "אוטומטי".
import { api, showMessage, hideMessage, symbolCell, cell, pickable, dateTime } from './common.js';

const TEXT = {
  active: 'פעיל: כל יום מסחר שעה אחרי הפתיחה ריצה יומית (2 מניות לאיתות), ומיד אחריה ריצת 4 שעות (מניה אחת). כל פוזיציה נסגרת ברווח של 5% או בהפסד של 5%.',
  inactive: 'לא פעיל: הוא רץ רק בשרת, כשיש מפתחות לחשבון.',
  run: { daily: 'יומי', h4: '4 שעות' },
  signal: { buy: 'קנייה', exit: 'מכירה' },
  sent: 'נשלחה',
  bracket: (target, stop) => `יעד ${target} · עצירה ${stop}`,
};
const $ = (id) => document.getElementById(id);
const body = $('trader-body');
const msg = $('trader-msg');

function row(e) {
  const tr = document.createElement('tr');
  if (!e.symbol) { // a line about the run
    const td = cell(e.note ?? '', { cls: 'fw-semibold small' });
    td.colSpan = 4;
    tr.append(cell(dateTime(e.time), { cls: 'small text-nowrap' }), cell(TEXT.run[e.run] ?? e.run, { cls: 'small' }), td);
    return tr;
  }
  pickable(tr, e.symbol);
  const action = document.createElement('td');
  const badge = document.createElement('span');
  badge.className = `badge ${e.signal === 'buy' ? 'text-bg-primary' : 'text-bg-danger'}`;
  badge.textContent = TEXT.signal[e.signal] ?? e.signal;
  action.append(badge, e.qty ? ` ${e.qty}` : '');
  const price = cell(e.price ? e.price.toFixed(2) : '', { ltr: true, cls: 'small' });
  if (e.target) {
    const line = document.createElement('div');
    line.className = 'text-body-secondary text-nowrap';
    line.textContent = TEXT.bracket(e.target, e.stop);
    price.append(line);
  }
  const result = cell(e.orderId ? TEXT.sent : e.skipped ?? '', { cls: `small ${e.orderId ? '' : 'text-body-secondary'}` });
  tr.append(cell(dateTime(e.time), { cls: 'small text-nowrap' }), cell(TEXT.run[e.run] ?? e.run, { cls: 'small' }), symbolCell(e.symbol), action, price, result);
  return tr;
}

async function load() {
  hideMessage(msg);
  try {
    const res = await api('/api/trader');
    $('trader-status').textContent = res.active ? TEXT.active : TEXT.inactive;
    body.replaceChildren(...res.log.map(row));
    $('trader-empty').hidden = res.log.length > 0;
  } catch (err) {
    showMessage(msg, err.message);
  }
}

$('tab-trader').addEventListener('click', load); // each time: the log changes during the day
