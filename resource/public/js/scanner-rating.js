// Your rating of each signal of a strategy scan. The server keeps it with the scan, for the analysis of the algorithm later.
import { api, showMessage } from './common.js';

const RATINGS = [
  { value: 'good', mark: '▲', cls: 'btn-outline-primary', label: 'איתות איכותי' },
  { value: 'neutral', mark: '●', cls: 'btn-outline-secondary', label: 'איתות רגיל' },
  { value: 'bad', mark: '▼', cls: 'btn-outline-danger', label: 'איתות חלש' },
];
const REASON = 'סיבה (לא חובה)';

// addRatings adds the rating under the signal of each row of a strategy scan and shows the saved ratings. Other scans get none.
export async function addRatings(s, list, msg) {
  if (!s.strategy || !s.candle) return;
  const scan = { candle: s.candle, h4: s.h4 };
  const cells = new Map();
  for (const tr of list.children) {
    const cell = ratingCell(scan, tr.dataset.symbol, tr.dataset.signal, msg);
    cells.set(tr.dataset.symbol, cell);
    tr.lastElementChild.append(cell.box);
  }
  try {
    const { ratings } = await api(`/api/scan/ratings?candle=${encodeURIComponent(s.candle)}&h4=${s.h4}`);
    for (const [symbol, r] of Object.entries(ratings ?? {})) cells.get(symbol)?.show(r.rating, r.reason ?? '');
  } catch (err) {
    showMessage(msg, err.message);
  }
}

function ratingCell(scan, symbol, signal, msg) {
  const box = document.createElement('div');
  box.className = 'mt-1';
  box.addEventListener('click', (e) => e.stopPropagation()); // do not open the symbol
  const group = document.createElement('div');
  group.className = 'btn-group btn-group-sm';
  group.setAttribute('role', 'group');
  const reason = document.createElement('input');
  reason.type = 'text';
  reason.className = 'form-control form-control-sm mt-1';
  reason.maxLength = 300;
  reason.placeholder = reason.ariaLabel = REASON;
  let rating = '';

  const show = (value, text) => {
    rating = value;
    for (const b of group.children) b.classList.toggle('active', b.dataset.value === value);
    reason.hidden = !value;
    if (text !== undefined) reason.value = text;
  };
  const save = async (value) => {
    const before = rating;
    show(value);
    try {
      await api('/api/scan/rating', {
        method: 'POST',
        body: JSON.stringify({ ...scan, symbol, signal, rating: value, reason: value ? reason.value : '' }),
      });
    } catch (err) {
      show(before);
      showMessage(msg, err.message);
    }
  };

  for (const r of RATINGS) {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = `btn ${r.cls}`;
    b.dataset.value = r.value;
    b.textContent = r.mark;
    b.title = b.ariaLabel = r.label;
    b.addEventListener('click', () => save(rating === r.value ? '' : r.value)); // a second click removes it
    group.append(b);
  }
  reason.addEventListener('change', () => rating && save(rating));
  show('', '');
  box.append(group, reason);
  return { box, show };
}
