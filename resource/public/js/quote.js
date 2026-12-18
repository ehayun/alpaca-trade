// Texts for the latest price (model.Quote), used by the chart header, the info tab and the scanner.
import { usd, dateTime } from './common.js';

// change is the move from the last regular close: text and CSS class.
// Arrow plus color, so the direction does not depend on color alone.
export function change(q) {
  if (q.change === null) return ['-', ''];
  const pct = `${q.changePct.toFixed(2)}%`;
  if (q.change > 0) return [`▲ ${usd(q.change)} (+${pct})`, 'text-up'];
  if (q.change < 0) return [`▼ ${usd(-q.change)} (${pct})`, 'text-down'];
  return [`${usd(0)} (${pct})`, ''];
}

// tradeTime is when the latest trade was, e.g. "18.12.2026, 08:43 · מחוץ לשעות המסחר".
export const tradeTime = (q) => (q.time ? dateTime(q.time) + (q.extended ? ' · מחוץ לשעות המסחר' : '') : '-');
