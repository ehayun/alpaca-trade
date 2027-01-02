// Statistics of the last scans: one row per scan, newest first, with its errors.
import { api, cell, dateTime, num } from './common.js';
import { frameOf, FRAME_NAME } from './chart-time.js';

const $ = (id) => document.getElementById(id);

const MODE = { spread: 'ממוצעים קרובים', turn: 'היפוך צבע', confirm: 'היפוך צבע + MACD', strategy: 'אסטרטגיה', trendbot: '7 אינדיקטורים', combined: 'משולב 4 שעות + יומי', trend: 'מגמה שבועי + יומי', momentum: 'מומנטום', activity: 'מסחר ער' };
const RESULT = { ok: 'הצליחה', partial: 'הצליחה חלקית', failed: 'נכשלה', skipped: 'דולגה, סריקה אחרת רצה' };

const duration = (seconds) => {
  const s = Math.round(seconds);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};

// A cell with a main line and small lines below it.
function lines(main, ...small) {
  const td = cell(main);
  td.append(...small.filter(Boolean).map((text) => {
    const div = document.createElement('div');
    div.className = 'small text-body-secondary';
    div.textContent = text;
    return div;
  }));
  return td;
}

function errorText(e) {
  const where = e.symbols ? `${num(e.count)} מניות (${e.symbols}): ` : '';
  return where + e.message;
}

function row(s) {
  const tr = document.createElement('tr');
  const skipped = s.result === 'skipped';
  const result = lines(RESULT[s.result] ?? s.result, ...s.errors.map(errorText));
  if (s.result === 'failed' || s.result === 'partial') result.classList.add('text-danger');
  tr.append(
    lines(dateTime(s.startedAt), `${MODE[s.mode] ?? s.mode}${s.weekly || s.h4 || s.frame ? `, ${FRAME_NAME[frameOf(s)]}` : ''}`, s.auto ? 'אוטומטית' : 'ידנית'),
    cell(skipped ? '-' : duration(s.seconds), { ltr: true }),
    skipped ? cell('-') : lines(`${num(s.scanned)} מתוך ${num(s.total)}`,
      s.noData && `בלי נתונים: ${num(s.noData)}`, s.short && `היסטוריה קצרה: ${num(s.short)}`),
    skipped ? cell('-') : lines(num(s.matches),
      s.buys && `קנייה: ${num(s.buys)}`, s.exits && `מכירה: ${num(s.exits)}`),
    result,
  );
  return tr;
}

async function load() {
  const msg = $('scan-stats-empty');
  try {
    const { stats } = await api('/api/scan/stats');
    $('scan-stats-list').replaceChildren(...stats.map(row));
    $('scan-stats-table').hidden = stats.length === 0;
    msg.hidden = stats.length > 0;
    msg.textContent = 'עדיין אין סטטיסטיקות.';
  } catch (err) {
    msg.hidden = false;
    msg.textContent = err.message;
  }
}

$('scan-stats').addEventListener('toggle', (e) => { if (e.target.open) load(); });
document.addEventListener('scan-finished', () => { if ($('scan-stats').open) load(); });
