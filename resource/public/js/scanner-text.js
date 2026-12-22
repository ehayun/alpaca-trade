// Texts of the scanner panel: the settings and state of a scan, and the signal of a row.
import { num, dateTime, cell, symbolCell, orderPrice } from './common.js';
import { noteDay } from './notes.js';
import { frameOf, FRAME_NAME } from './chart-time.js';

// The settings a scan ran with, e.g. "עד 2% כולל המחיר".
export function settingsText(s) {
  return modeText(s) + (s.minVolume ? `, מחזור יומי מ-${num(s.minVolume)} מיליון $` : '');
}

function modeText(s) {
  const tf = s.weekly || s.h4 ? `${FRAME_NAME[frameOf(s)]}, ` : '';
  const open = s.h4 && s.provisional ? ', זמני: הנר האחרון עוד לא נסגר' : (s.strategy || s.trendBot) && s.provisional ? ', זמני: הנר היומי עוד לא נסגר' : '';
  if (s.trendBot) return `${tf}7 אינדיקטורים${open}`;
  if (s.strategy) return `${tf}אסטרטגיית EliChTrade${s.auto ? ', סריקה אוטומטית' : ''}${open}`;
  if (s.smaTurn) return `${tf}שינוי צבע SMA 200${s.macdConfirm ? ` + MACD, חלון ${num(s.window)} נרות` : ''}${open}`;
  return `${tf}עד ${num(s.maxSpreadPct)}%${s.priceClose ? ' כולל המחיר' : ''}${open}`;
}

export function statusText(s) {
  if (s.running) return `סורק… ${num(s.done)} מתוך ${num(s.total)} מניות (${settingsText(s)})`;
  if (!s.finishedAt) return 'עדיין לא נסרק.';
  return `נסרקו ${num(s.scanned)} מניות · ${dateTime(s.finishedAt)} · נמצאו ${num(s.matches.length)} (${settingsText(s)})`;
}

export function matchCells(m, withPrice, tf) {
  const symbol = symbolCell(m.symbol, 'fw-medium text-nowrap');
  if (m.avgVolume) symbol.append(volumeLine(m.avgVolume));
  if (m.relVolume) symbol.append(relVolumeLine(m.relVolume, tf));
  const price = cell(orderPrice(m.close), { ltr: true, cls: 'text-end scan-price' });
  const spread = withPrice ? m.priceSpreadPct : m.spreadPct;
  const signal = m.signal ? signalCell(m) : cell(`${spread.toFixed(2)}%`, { ltr: true, cls: 'text-end text-body-secondary' });
  return { symbol, price, signal };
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
  volume: 'מחזור היום: פי 1 עד פי 2 מהממוצע',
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
  week: 'נפח השבוע האחרון ביחס לממוצע 4 השבועות שלפניו',
  '4h': 'נפח הנר האחרון ביחס לממוצע של אותן שעות ב-20 ימי המסחר שלפניו',
};

function relVolumeLine(times, tf) {
  const line = document.createElement('div');
  line.className = 'small text-body-secondary';
  line.title = REL_VOLUME[tf];
  line.textContent = `נפח פי ${times.toFixed(1)}`;
  return line;
}

const SIGNAL = { buy: 'קנייה', sell: 'מכירה', exit: 'מכירה' };

// Blue for buy, red for sell and exit, as the colors of the SMA 200 line.
// A confirmed signal also shows the day of the color change and the day MACD crossed.
function signalCell({ signal, flipDay, crossDay, held, priceCross, cloudBreak, breakDay, quality, bot, close }) {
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
      : priceCross ? 'חציית SMA 200' : cloudBreak ? `פריצת ענן${breakDay ? ` ${noteDay(breakDay)}` : ''}` : [`צבע ${noteDay(flipDay)}`, crossDay && `MACD ${noteDay(crossDay)}`].filter(Boolean).join(' · ');
    cell.append(days);
  }
  if (quality) cell.append(qualityLine(quality));
  if (bot) cell.append(...botLines(bot, close, signal));
  return cell;
}


// The indicators of the seven-indicator strategy on the last candle: blue when one points to a buy, red when it
// points to a sell. ADX and the width of the Bollinger bands have no direction: blue when they pass their limit.
function botLines(b, close, signal) {
  const value = (name, v, buy, title) => {
    const el = document.createElement('span');
    el.className = buy ? 'text-primary' : 'text-danger';
    el.title = title;
    el.textContent = `${name} ${v}`;
    return el;
  };
  const line = (...items) => {
    const el = document.createElement('div');
    el.className = 'small text-nowrap';
    el.dir = 'ltr';
    items.forEach((item, i) => el.append(...(i ? [' · ', item] : [item])));
    return el;
  };
  const exit = document.createElement('div');
  exit.className = 'small text-body-secondary text-nowrap';
  exit.title = 'יציאה לפי Donchian 20: סגירה מעבר לשפל (בשורט: לשיא) של 20 הנרות הקודמים';
  exit.textContent = signal === 'sell' ? `יציאה מעל ${b.exitHigh.toFixed(2)}` : `יציאה מתחת ל-${b.exitLow.toFixed(2)}`;
  return [
    line(
      value('MD', b.mcGinley.toFixed(2), close > b.mcGinley, 'McGinley Dynamic: מעל הקו - לונג, מתחת - שורט'),
      value('ST', b.supertrend.toFixed(2), b.supertrendUp, `Supertrend ${b.supertrendUp ? 'למעלה' : 'למטה'}`),
      value('RSI', b.rsi.toFixed(0), b.rsi > 50, 'RSI: מעל 50 מאשר לונג, מתחת ל-50 שורט'),
    ),
    line(
      value('ADX', b.adx.toFixed(0), b.adx >= b.adxMin, `ADX: מתחת ל-${b.adxMin} אין כניסה`),
      value('BBW', `${b.bbWidth.toFixed(1)}%`, b.bbWidth > b.bbWidthAvg, `רוחב רצועות בולינגר, הממוצע שלו: ${b.bbWidthAvg.toFixed(1)}%`),
    ),
    exit,
  ];
}
