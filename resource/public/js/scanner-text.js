// Texts of the scanner panel: the settings and state of a scan, and the signal of a row.
import { num, dateTime, cell, symbolCell, orderPrice } from './common.js';
import { noteDay } from './notes.js';
import { frameOf, FRAME_NAME } from './chart-time.js';

// scanName is the name of the scan in texts and order notes.
export const scanName = (s) => (s.activity ? 'מסחר ער' : s.momentum ? 'מומנטום' : s.trend ? 'מגמה שבועי + יומי' : 'אסטרטגיית EliChTrade');

// The settings a scan ran with, e.g. "אסטרטגיית EliChTrade, סריקה אוטומטית".
export function settingsText(s) {
  return modeText(s) + (s.minVolume ? `, מחזור יומי מ-${num(s.minVolume)} מיליון $` : '');
}

function modeText(s) {
  const tf = s.h4 || s.frame ? `${FRAME_NAME[frameOf(s)]}, ` : '';
  const open = s.provisional ? `, זמני: הנר ${s.h4 || s.frame ? 'האחרון' : 'היומי'} עוד לא נסגר` : '';
  const kind = s.combined ? 'משולב 4 שעות + יומי, ' : '';
  return `${tf}${kind}${scanName(s)}${s.auto ? ', סריקה אוטומטית' : ''}${s.list ? `, רשימה: ${s.list}` : ''}${s.asOf && s.candle ? `, נכון ל-${noteDay(s.candle.slice(0, 10))}` : ''}${s.test ? ', בדיקה בלי שמירה' : ''}${s.repeat ? ', סריקה מחזורית' : ''}${open}`;
}

export function statusText(s) {
  if (s.running) return `סורק… ${num(s.done)} מתוך ${num(s.total)} מניות (${settingsText(s)})`;
  if (!s.finishedAt) return 'עדיין לא נסרק.';
  return `נסרקו ${num(s.scanned)} מניות · ${dateTime(s.finishedAt)} · נמצאו ${num(s.matches.length)} (${settingsText(s)})`;
}

export function matchCells(m, tf) {
  const symbol = symbolCell(m.symbol, 'fw-medium text-nowrap');
  if (m.avgVolume) symbol.append(volumeLine(m.avgVolume));
  if (m.relVolume) symbol.append(relVolumeLine(m.relVolume, tf));
  const price = cell(orderPrice(m.close), { ltr: true, cls: 'text-end scan-price' });
  return { symbol, price, signal: signalCell(m) };
}

// The average daily volume under the symbol, e.g. "מחזור 6.5M $".
function volumeLine(dollars) {
  const line = document.createElement('div');
  line.className = 'small text-body-secondary';
  line.title = 'מחזור יומי ממוצע ב-20 ימי המסחר האחרונים';
  const m = dollars / 1e6;
  line.textContent = `מחזור ${m.toFixed(m < 1 ? 2 : 1)}M $`;
  return line;
}

// The checks of the quality of a strategy buy (quality.go), in the order of the tooltip.
const QUALITY = {
  trend: 'מגמה: המחיר מעל SMA 200 והקו עולה',
  high: 'המחיר עד 20% מתחת לשיא של 52 שבועות',
  early: 'לא מאוחר: עד 2.5 טווחים יומיים מעל הענן',
  calm: 'תנודתיות: טווח יומי ממוצע עד 5%',
  volume: 'מחזור היום: פי 1 עד פי 2 מהממוצע, או יותר ביום עולה שנסגר ברבע העליון של הטווח',
};

// The quality under the signal, e.g. "איכות 4/5"; the tooltip tells which checks hold.
function qualityLine(q) {
  const line = document.createElement('div');
  line.className = 'small text-nowrap';
  line.append('איכות ');
  const score = document.createElement('bdi');
  score.className = 'fw-medium';
  score.textContent = `${q.score}/5`;
  line.append(score);
  line.title = Object.entries(QUALITY).map(([key, text]) => `${q[key] ? '✓' : '✗'} ${text}`).join('\n');
  return line;
}

// The volume of the last candle against the average, e.g. "נפח פי 4.6".
const REL_VOLUME = {
  day: 'נפח היום האחרון ביחס לממוצע 20 ימי המסחר שלפניו',
  '4h': 'נפח הנר האחרון ביחס לממוצע 20 הנרות שלפניו',
};

function relVolumeLine(times, tf) {
  const line = document.createElement('div');
  line.className = 'small text-body-secondary';
  line.title = REL_VOLUME[tf] ?? REL_VOLUME['4h']; // the intraday frames
  line.textContent = `נפח פי ${times.toFixed(1)}`;
  return line;
}

const SIGNAL = { buy: 'קנייה', exit: 'מכירה' };

// Blue for buy, red for exit, as the colors of the SMA 200 line. Under it: what made the signal.
function signalCell({ signal, held, priceCross, cloudBreak, breakDay, quality, foundAt, gone, h4Cross, h4BreakDay, trend, momentum, activity, close }) {
  const badge = document.createElement('span');
  badge.className = `badge ${signal === 'buy' ? 'text-bg-primary' : 'text-bg-danger'}`;
  badge.textContent = SIGNAL[signal];
  const cell = document.createElement('td');
  cell.className = 'text-end';
  if (!activity) cell.append(badge); // the active-trading scan has no signal
  if (priceCross || cloudBreak || signal === 'exit') {
    const days = document.createElement('div');
    days.className = 'small text-body-secondary text-nowrap';
    days.textContent = signal === 'exit' ? (held ? 'מוחזקת' : 'לא מוחזקת')
      : priceCross ? 'חציית SMA 200' : `פריצת ענן${breakDay ? ` ${noteDay(breakDay)}` : ''}`;
    cell.append(days);
  }
  if (trend) cell.append(...trendLines(trend));
  if (momentum) cell.append(...momentumLines(momentum, close));
  if (activity) cell.append(smallLine(`${(activity.shares / 1e6).toFixed(1)}M מניות ליום · טווח ${activity.range.toFixed(1)}%`));
  if (quality) cell.append(qualityLine(quality));
  if (h4Cross || h4BreakDay) cell.append(smallLine(`4 שעות: ${h4Cross ? 'חציית SMA 200' : `פריצת ענן ${noteDay(h4BreakDay)}`}`));
  if (foundAt) cell.append(smallLine(`${gone ? 'האיתות כבר לא מתקיים · ' : ''}נמצאה ${dateTime(foundAt)}`, gone ? 'text-danger' : ''));
  return cell;
}


// The lines of a row of the trend scan: the two trends, and the trigger of a buy.
const TREND = { up: 'עולה', down: 'יורדת', none: 'אין' };
function trendLines({ weekly, daily, trigger, day }) {
  const lines = [smallLine(`מגמה: שבועי ${TREND[weekly]} · יומי ${TREND[daily]}`)];
  if (trigger) lines.push(smallLine(`${trigger === 'cross' ? 'חציית SMA 200' : 'פריצת ענן'} ${noteDay(day)}`));
  return lines;
}

// The lines of a row of the momentum scan: the jump, the entry and the exits of the backtest, and the options.
const OPTIONS = { true: 'יש', false: 'אין', null: 'לא ידוע' };
function momentumLines({ change, relVolume, open, options }, close) {
  return [
    smallLine(`+${change.toFixed(1)}% · נפח פי ${relVolume.toFixed(1)} מממוצע 63 ימים`),
    smallLine(`כניסה בפתיחה ${orderPrice(open)} · יעד ${orderPrice(close * 1.08)} · סטופ ${orderPrice(close * 0.8)}`),
    smallLine(`אופציות: ${OPTIONS[options ?? null]}`),
  ];
}

// smallLine is one more line of a signal cell, e.g. "4 שעות: חציית SMA 200".
function smallLine(text, cls = '') {
  const line = document.createElement('div');
  line.className = `small text-nowrap ${cls || 'text-body-secondary'}`;
  line.textContent = text;
  return line;
}
