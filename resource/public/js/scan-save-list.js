// Save the stocks of a scan in a list of the Lists tab: the checked rows, or all rows the search shows. Each symbol
// gets the day of the scan, so the chart marks it, and its signal and quality. A name that is a list adds to it, another name makes a new one.
import { api, showMessage, hideMessage } from './common.js';
import { FRAME_NAME, frameOf } from './chart-time.js';

const TEXT = {
  noName: 'יש להזין שם לרשימה',
  none: 'אין מניות לשמירה',
  saved: (name, n, created) => `${n} מניות נשמרו ${created ? 'ברשימה החדשה' : 'ברשימה'} "${name}".`,
};
const $ = (id) => document.getElementById(id);
const box = $('scan-save-list');
const nameInput = $('scan-list-name');
const names = $('scan-list-names');
const msg = $('scan-msg');
const dayFmt = new Intl.DateTimeFormat('en-GB', { day: '2-digit', month: '2-digit', year: '2-digit', timeZone: 'UTC' });

let scan = null;

// showSaveList shows the form for a finished scan with results, with a name for it, e.g. "סריקה 24/12/26 משולב".
export function showSaveList(s, hasRows) {
  scan = s;
  box.hidden = !hasRows || !s.candle; // a scan without its candle has no day for the chart
  if (box.hidden) return;
  const day = s.candle.slice(0, 10);
  nameInput.value = `סריקה ${dayFmt.format(new Date(`${day}T00:00:00Z`))}${s.trend ? ' מגמה' : ''}${s.momentum ? ' מומנטום' : ''}${s.activity ? ' מסחר ער' : ''}${s.combined ? ' משולב' : s.h4 || s.frame ? ` ${FRAME_NAME[frameOf(s)]}` : ''}`;
  api('/api/lists').then(({ lists }) => {
    names.replaceChildren(...lists.map((l) => new Option(l.name)));
  }).catch((err) => console.warn('lists:', err.message));
}

const shownRows = () => [...$('scan-list').children].filter((tr) => !tr.hidden);

$('scan-save-list-btn').addEventListener('click', async () => {
  hideMessage(msg);
  const name = nameInput.value.trim();
  const rows = shownRows();
  const checked = rows.filter((tr) => tr.querySelector('.scan-select')?.checked);
  const chosen = checked.length ? checked : rows;
  if (!name || !chosen.length || !scan) return showMessage(msg, name ? TEXT.none : TEXT.noName);
  const day = scan.candle.slice(0, 10);
  const items = chosen.map((tr) => ({ symbol: tr.dataset.symbol, date: day, signal: tr.dataset.signal, quality: Number(tr.dataset.quality ?? 0) }));
  try {
    const { lists } = await api('/api/lists');
    const created = !lists.some((l) => l.name === name);
    await api(created ? '/api/lists' : '/api/lists/symbols', { method: 'POST', body: JSON.stringify({ name, text: '', items }) });
    document.dispatchEvent(new Event('lists-changed')); // lists.js
    showMessage(msg, TEXT.saved(name, chosen.length, created), 'success');
  } catch (err) {
    showMessage(msg, err.message);
  }
});
