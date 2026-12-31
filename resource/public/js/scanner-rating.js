// Your rating of each signal of a strategy scan. The server keeps it with the scan, for the analysis of the algorithm later.
import { api, showMessage } from './common.js';

const RATINGS = [
  { value: 'good', mark: '▲', cls: 'btn-outline-primary', label: 'איתות איכותי' },
  { value: 'neutral', mark: '●', cls: 'btn-outline-secondary', label: 'איתות רגיל' },
  { value: 'bad', mark: '▼', cls: 'btn-outline-danger', label: 'איתות חלש' },
];
const REASON = 'סיבה (לא חובה)';
// The check points of the automatic rating (scanner.outcomes): the trading days after the signal day.
const POINT = { 0: 'יום האיתות', 1: 'יום אחרי', 2: 'יומיים אחרי', 10: 'שבועיים אחרי' };
const OUTCOME = 'תוצאה';
const OUTCOME_HELP = 'דירוג אוטומטי לפי הרווח מהמחיר בסריקה הראשונה שהראתה את האיתות. כחול: הצלחה, אדום: איתות שגוי, אפור: רווח קטן';
const GRADE_CLS = { good: 'text-primary', neutral: 'text-body-secondary', bad: 'text-danger' };

// addRatings adds the rating under the signal of each row of a strategy scan and shows the saved ratings. Old scans of other modes and test scans get none.
export async function addRatings(s, list, msg) {
  if (!s.strategy || s.kell || s.wave3 || s.trend || !s.candle || s.test) return; // a test scan is not saved, so it is not rated; nor is a Kell scan
  const scan = { candle: s.candle, h4: s.h4 };
  const cells = new Map();
  for (const tr of list.children) {
    const cell = ratingCell(scan, tr.dataset.symbol, tr.dataset.signal, msg);
    cells.set(tr.dataset.symbol, cell);
    tr.lastElementChild.append(cell.box);
  }
  const query = `candle=${encodeURIComponent(s.candle)}&h4=${s.h4}`;
  try {
    const [{ ratings }, { outcomes }] = await Promise.all([api(`/api/scan/ratings?${query}`), api(`/api/scan/outcomes?${query}`)]);
    for (const [symbol, r] of Object.entries(ratings ?? {})) cells.get(symbol)?.show(r.rating, r.reason ?? '');
    for (const [symbol, o] of Object.entries(outcomes ?? {})) cells.get(symbol)?.box.append(outcomeLine(o));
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

// outcomeLine shows the known check points of a signal, e.g. "תוצאה: +0.8% · +1.9%"; the tooltip names each point.
function outcomeLine(o) {
  const line = document.createElement('div');
  line.className = 'small text-nowrap mt-1';
  line.title = OUTCOME_HELP;
  const known = Object.entries(o.points ?? {}).sort(([a], [b]) => a - b);
  if (!known.length) return line;
  line.append(`${OUTCOME}: `);
  known.forEach(([days, p], i) => {
    if (i) line.append(' · ');
    const span = document.createElement('bdi');
    span.className = GRADE_CLS[p.grade] ?? '';
    span.textContent = `${p.return >= 0 ? '+' : ''}${p.return.toFixed(1)}%`;
    span.title = `${POINT[days] ?? `${days} ימים אחרי`}: סגירה ${p.close.toFixed(2)}, שיא ${p.high.toFixed(1)}%, שפל ${p.low.toFixed(1)}%`;
    line.append(span);
  });
  return line;
}
