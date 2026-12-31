// Texts of the scanner panel: the settings and state of a scan, and the signal of a row.
import { num, dateTime, cell, symbolCell, orderPrice } from './common.js';
import { noteDay } from './notes.js';
import { frameOf, FRAME_NAME } from './chart-time.js';

// The settings a scan ran with, e.g. "אסטרטגיית EliChTrade, סריקה אוטומטית".
export function settingsText(s) {
  return modeText(s) + (s.minVolume ? `, מחזור יומי מ-${num(s.minVolume)} מיליון $` : '');
}

function modeText(s) {
  const tf = s.h4 ? `${FRAME_NAME[frameOf(s)]}, ` : '';
  const open = s.provisional ? `, זמני: הנר ${s.h4 ? 'האחרון' : 'היומי'} עוד לא נסגר` : '';
  const kind = s.combined ? 'משולב 4 שעות + יומי, ' : '';
  return `${tf}${kind}${s.kell ? 'Kell' : s.wave3 ? 'גל 3' : s.trend ? 'מגמה שבועי + יומי' : 'אסטרטגיית EliChTrade'}${s.auto ? ', סריקה אוטומטית' : ''}${s.asOf && s.candle ? `, נכון ל-${noteDay(s.candle.slice(0, 10))}` : ''}${s.test ? ', בדיקה בלי שמירה' : ''}${open}`;
}

export function statusText(s) {
  if (s.running) return `סורק… ${num(s.done)} מתוך ${num(s.total)} מניות (${settingsText(s)})`;
  if (!s.finishedAt) return 'עדיין לא נסרק.';
  return `נסרקו ${num(s.scanned)} מניות · ${dateTime(s.finishedAt)} · נמצאו ${num(s.matches.length)} (${settingsText(s)})`;
}

export function matchCells(m, tf, kind = 'daily') {
  const symbol = symbolCell(m.symbol, 'fw-medium text-nowrap');
  if (m.avgVolume) symbol.append(volumeLine(m.avgVolume));
  if (m.relVolume) symbol.append(relVolumeLine(m.relVolume, tf));
  const price = cell(orderPrice(m.close), { ltr: true, cls: 'text-end scan-price' });
  return { symbol, price, signal: signalCell(m), kell: kind === 'kell' ? kellCells(m) : kind === 'wave3' ? wave3Cells(m) : [] };
}

// The columns of a wave 3 scan: how far the trigger (the high of wave 1) is above the close, and T1.
function wave3Cells(m) {
  const pct = (m.wave3.trigger / m.close - 1) * 100;
  return [cell(`גל ${m.wave3.wave || 3}`, { cls: 'small' }), cell(`${pct > 0 ? '+' : ''}${pct.toFixed(1)}%`, { ltr: true, cls: 'text-end small' }), cell(orderPrice(m.wave3.targets[0]), { ltr: true, cls: 'text-end small' })];
}

// The columns of a Kell scan: the distance of the close from EMA 20, and QQQ against its EMA 20.
function kellCells(m) {
  const pct = (m.close / m.ema20 - 1) * 100;
  const qqq = cell(m.weak ? 'מתחת' : 'מעל', { cls: `text-end small ${m.weak ? 'text-danger' : 'text-primary'}` });
  qqq.title = 'QQQ ביחס ל-EMA 20 שלו';
  return [cell(`גל ${m.wave3.wave || 3}`, { cls: 'small' }), cell(`${pct > 0 ? '+' : ''}${pct.toFixed(1)}%`, { ltr: true, cls: 'text-end small' }), qqq];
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
  line.title = REL_VOLUME[tf];
  line.textContent = `נפח פי ${times.toFixed(1)}`;
  return line;
}

const SIGNAL = { buy: 'קנייה', exit: 'מכירה' };
// The marks of a Kell scan (chart-kell.js).
const KELL = { WP: 'Wedge Pop', CB: 'EMA Crossback', BB: "Base n' Break", WD: 'Wedge Drop' };

// Blue for buy, red for exit, as the colors of the SMA 200 line. Under it: what made the signal.
function signalCell({ signal, held, priceCross, cloudBreak, breakDay, quality, foundAt, gone, h4Cross, h4BreakDay, kell, weak, wave3, trend }) {
  const badge = document.createElement('span');
  badge.className = `badge ${signal === 'buy' ? 'text-bg-primary' : 'text-bg-danger'}`;
  badge.textContent = SIGNAL[signal];
  const cell = document.createElement('td');
  cell.className = 'text-end';
  cell.append(badge);
  if (priceCross || cloudBreak || signal === 'exit') {
    const days = document.createElement('div');
    days.className = 'small text-body-secondary text-nowrap';
    days.textContent = signal === 'exit' ? (held ? 'מוחזקת' : 'לא מוחזקת')
      : priceCross ? 'חציית SMA 200' : `פריצת ענן${breakDay ? ` ${noteDay(breakDay)}` : ''}`;
    cell.append(days);
  }
  if (kell) cell.append(smallLine(`${kell} · ${KELL[kell] ?? 'מתוחה, שקול מימוש חלקי'}`));
  if (weak && signal === 'buy') cell.append(smallLine('שוק חלש: QQQ מתחת ל-EMA 20', 'text-danger'));
  if (wave3) cell.append(smallLine(wave3.crossed ? `גל ${wave3.wave || 3}: נחצה היום` : `ממתין לגל ${wave3.wave || 3} מ-${noteDay(wave3.from.slice(0, 10))}`, wave3.crossed ? 'text-primary' : ''));
  if (trend) cell.append(...trendLines(trend));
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

// smallLine is one more line of a signal cell, e.g. "4 שעות: חציית SMA 200".
function smallLine(text, cls = '') {
  const line = document.createElement('div');
  line.className = `small text-nowrap ${cls || 'text-body-secondary'}`;
  line.textContent = text;
  return line;
}
