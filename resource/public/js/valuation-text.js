// Hebrew text of the valuation screen: points, warnings, reasons, and the lines above the tables.
import { noteDay } from './notes.js';

const pct = (v) => `${+(v * 100).toFixed(1)}%`;
const ils = new Intl.NumberFormat('he-IL');
export const count = (n) => ils.format(n);

// Short name of each point, and what it needs.
export const POINTS = {
  1: ['זולה מהתעשייה', (r) => `P/E נמוך מ-${r.cheapRatio} מחציון התעשייה`],
  2: ['זולה מהעבר שלה', () => 'P/E נמוך מהממוצע שלה ב-5 שנים'],
  3: ['רווח צומח', (r) => `Forward P/E עד ${r.growthRatio} מה-P/E, והרווח למניה גדל גם ברבעון וגם בשנה האחרונה`],
  4: ['PEG', (r) => `PEG עד ${r.peg}`],
  5: ['תזרים', (r) => `תשואת FCF של ${pct(r.fcfYield)} לפחות`],
};

export const WARNINGS = {
  cycle: 'חשד לשיא מחזור: ההשוואה לפי P/E מחזורי',
  oneOff: 'ייתכן רווח חד-פעמי: הרווח גבוה בהרבה מהתזרים, ולכן אין נקודה 1',
  finance: 'בנק, ביטוח או פיננסים: תזרים חופשי לא משקף את החברה היטב',
  smallGroup: 'מעט חברות רווחיות בתעשייה: השוואה להיסטוריה של החברה בלבד',
  noAverage: 'חסר ממוצע P/E ל-5 שנים',
  noForward: 'חסרה תחזית רווח: הירידה הצפויה ברווח לא נבדקה',
  noPEG: 'חסר PEG',
  noFCF: 'חסר תזרים חופשי',
  unconfirmed: 'התחזית גבוהה, אבל הרווח המדווח לא גדל',
  noGrowth: 'חסר רווח של השנה הקודמת: הצמיחה לא אומתה',
};

export const TRAPS = {
  cycle: 'חשד לשיא מחזור, וההכנסות ירדו מול הרבעון הקודם',
  oneOff: 'ייתכן רווח חד-פעמי: בלי הנקודה על המחיר הזול הציון נמוך מדי',
};

export const MISSING = {
  price: 'אין מחיר עדכני',
  industry: 'אין תעשייה',
  currency: 'הדוחות לא בדולרים (בעיקר ADR), וההמרה לא מאומתת',
  eps: 'אין רווח למניה ל-4 רבעונים רצופים',
  old: 'אין דוח עדכני',
  mismatch: 'הרווח למניה לא תואם בין שני חישובים (למשל יחס ADR)',
  split: 'היה פיצול אחרי עדכון הדוחות',
  cycle: 'חשד לשיא מחזור, וחסרים נתונים לבדיקה',
  revenue: 'חברה בהפסד בלי נתוני הכנסות ושולי רווח',
  peers: 'חברה בהפסד בתעשייה קטנה מדי להשוואה',
};

// dataText tells the state of the reported figures.
export function dataText(d) {
  if (d.running) return `מוריד נתוני דוחות: ${count(d.done)} מתוך ${count(d.total)} חברות.`;
  if (d.failed) return 'הורדת נתוני הדוחות נעצרה, ותמשיך לבד בתוך שעה.';
  if (!d.enabled) return d.companies ? 'אין מפתח EODHD בשרת, ולכן נתוני הדוחות לא מתעדכנים.' : 'אין מפתח EODHD בשרת, ולכן אין נתוני דוחות.';
  return d.companies ? '' : 'נתוני הדוחות עוד לא ירדו.';
}

// scopeText is the line above the tables: the scope, the dates and the sources.
export function scopeText(res, data, { names, all, minVolume, checked, total }) {
  const industries = all ? 'כל התעשיות' : names.length <= 5 ? `תעשיות: ${names.join(', ')}` : `${count(names.length)} תעשיות שנבחרו`;
  return [
    'מניות ו-ADR בבורסות ארה"ב, בלי סף שווי שוק',
    industries,
    minVolume ? `מחזור יומי מעל ${count(minVolume)} מיליון $` : '',
    `נבדקו ${count(checked)} מתוך ${count(total)} חברות`,
    `מחירים מ-${noteDay(res.priceDay)} (Alpaca)`,
    `נתוני דוחות שנמשכו מ-${noteDay(res.dataFrom.slice(0, 10))} (EODHD)`,
    data.completedAt ? '' : 'הנתונים חלקיים: ההורדה הראשונה לא הסתיימה, והחציונים עוד ישתנו',
  ].filter(Boolean).join(' · ');
}
