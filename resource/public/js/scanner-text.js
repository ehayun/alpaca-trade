// Texts of the scanner panel: the settings and state of a scan, and the signal of a row.
import { num, dateTime } from './common.js';
import { noteDay } from './notes.js';

// The settings a scan ran with, e.g. "עד 2% כולל המחיר".
export function settingsText(s) {
  return modeText(s) + (s.minVolume ? `, מחזור יומי מ-${num(s.minVolume)} מיליון $` : '');
}

function modeText(s) {
  if (s.strategy) return `אסטרטגיית EliChTrade${s.auto ? ', סריקה אוטומטית' : ''}${s.provisional ? ', זמני: הנר היומי עוד לא נסגר' : ''}`;
  if (s.smaTurn) return `${s.weekly ? 'שבועי, ' : ''}שינוי צבע SMA 200${s.macdConfirm ? ` + MACD, חלון ${num(s.window)} נרות` : ''}`;
  return `${s.weekly ? 'שבועי, ' : ''}עד ${num(s.maxSpreadPct)}%${s.priceClose ? ' כולל המחיר' : ''}`;
}

export function statusText(s) {
  if (s.running) return `סורק… ${num(s.done)} מתוך ${num(s.total)} מניות (${settingsText(s)})`;
  if (!s.finishedAt) return 'עדיין לא נסרק.';
  return `נסרקו ${num(s.scanned)} מניות · ${dateTime(s.finishedAt)} · נמצאו ${num(s.matches.length)} (${settingsText(s)})`;
}

// The average daily volume under the symbol, e.g. "מחזור 6.5M $".
export function volumeLine(dollars) {
  const line = document.createElement('div');
  line.className = 'small text-body-secondary';
  line.title = 'מחזור יומי ממוצע ב-20 ימי המסחר האחרונים';
  const m = dollars / 1e6;
  line.textContent = `מחזור ${m.toFixed(m < 1 ? 2 : 1)}M $`;
  return line;
}

const SIGNAL = { buy: 'קנייה', sell: 'מכירה', exit: 'מכירה' };

// Blue for buy, red for sell and exit, as the colors of the SMA 200 line.
// A confirmed signal also shows the day of the color change and the day MACD crossed.
export function signalCell({ signal, flipDay, crossDay, held, priceCross, cloudBreak }) {
  const badge = document.createElement('span');
  badge.className = `badge ${signal === 'buy' ? 'text-bg-primary' : 'text-bg-danger'}`;
  badge.textContent = SIGNAL[signal];
  const cell = document.createElement('td');
  cell.className = 'text-end';
  cell.append(badge);
  if (flipDay || priceCross || cloudBreak || signal === 'exit') {
    const days = document.createElement('div');
    days.className = 'small text-body-secondary text-nowrap';
    days.textContent = signal === 'exit' ? (held ? 'מוחזקת בדמו' : 'לא מוחזקת')
      : priceCross ? 'חציית SMA 200' : cloudBreak ? 'פריצת ענן' : [`צבע ${noteDay(flipDay)}`, crossDay && `MACD ${noteDay(crossDay)}`].filter(Boolean).join(' · ');
    cell.append(days);
  }
  return cell;
}

