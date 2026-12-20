// Stop loss and quantity of an order from the scanner, by the ATR of the stock. No page code here.
export const STOP_ATR = 1.5; // distance of the stop from the price, in ATRs
const RISK = 0.01; // part of the equity that is lost when the stop is hit
const MAX_POSITION = 0.2; // the largest position, as a part of the equity

// sizing returns { qty, stop, atr }, or { error } when there is no safe order.
// The stop is text with the decimals Alpaca accepts: 2, or 4 below $1.
export function sizing({ price, atr, equity, short }) {
  if (!(atr > 0)) return { error: 'אין ATR, יש לסרוק מחדש' };
  if (!(price > 0)) return { error: 'אין מחיר' };
  if (!(equity > 0)) return { error: 'שווי החשבון לא ידוע' };
  const distance = STOP_ATR * atr;
  const raw = short ? price + distance : price - distance;
  const stop = raw.toFixed(raw < 1 ? 4 : 2);
  if (!(Number(stop) > 0) || Math.abs(price - stop) < 0.01) return { error: 'ה-ATR לא מתאים לסטופ' };
  const qty = Math.max(1, Math.floor(Math.min((RISK * equity) / distance, (MAX_POSITION * equity) / price)));
  return { qty, stop, atr };
}
