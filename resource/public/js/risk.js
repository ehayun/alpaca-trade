// Stop loss and quantity of an order from the scanner, by the ATR of the stock. No page code here.
export const STOP_ATR = 1.5; // distance of the stop from the price, in ATRs
const RISK = 0.01; // part of the equity that is lost when the stop is hit
const MAX_POSITION = 0.2; // the largest position, as a part of the equity
const OVER_LIMIT = 'מניה אחת חורגת ממגבלת הסיכון או משווי הפוזיציה המרבי';
const NO_QUOTE = 'אין מחיר עדכני';

// sizing returns { qty, stop, atr }, or { error } when there is no safe order.
// The stop is text with the decimals Alpaca accepts: 2, or 4 below $1.
export function sizing({ price, atr, equity, short }) {
  if (!(atr > 0)) return { error: 'אין ATR, יש לסרוק מחדש' };
  if (!(price > 0) || !Number.isFinite(price)) return { error: NO_QUOTE };
  if (!(equity > 0)) return { error: 'שווי החשבון לא ידוע' };
  const distance = STOP_ATR * atr;
  const raw = short ? price + distance : price - distance;
  const stop = raw.toFixed(raw < 1 ? 4 : 2);
  const loss = Math.abs(price - Number(stop));
  if (!(Number(stop) > 0) || loss + Number.EPSILON * price < 0.01) return { error: 'ה-ATR לא מתאים לסטופ' };
  // A rounded stop can be farther from the price than the ATR distance.
  const qty = Math.floor(Math.min((RISK * equity) / Math.max(distance, loss), (MAX_POSITION * equity) / price));
  if (!Number.isSafeInteger(qty) || qty < 1) return { error: OVER_LIMIT };
  return { qty, stop, atr };
}
