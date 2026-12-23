// Hebrew texts of the engine page.

export const REGIME = {
  QUIET_TREND: 'מגמה שקטה',
  VOL_EXPANSION: 'התרחבות תנודתיות',
  MEAN_REVERT_CHOP: 'דשדוש וחזרה לממוצע',
  MACRO_EVENT_RISK: 'סיכון אירוע מאקרו',
};

export const LEVEL = {
  GREEN: { text: 'ירוק: מסחר רגיל', cls: 'text-bg-primary' },
  YELLOW: { text: 'צהוב: כניסות בחצי גודל', cls: 'text-bg-warning' },
  ORANGE: { text: 'כתום: אין כניסות חדשות', cls: 'engine-orange' },
  RED: { text: 'אדום: הכול נסגר, נעול', cls: 'text-bg-danger' },
};

export const TEXT = {
  notRunning: 'המנוע לא רץ כאן. הוא רץ רק בשרת.',
  noKeys: 'המפתחות של חשבון המנוע (APCA_ENGINE_API_KEY_ID ו-APCA_ENGINE_API_SECRET_KEY) לא בשרת. מצב השוק והספר המדומה רצים, בלי נתוני חשבון.',
  noOrders: 'שליחת פקודות כבויה (engine.orders): המנוע רק מחשב מה היה עושה.',
  orders: 'שליחת פקודות פעילה: המנוע שולח פקודות דמו לחשבון שלו, רק לאסטרטגיות עם משקל מעל 0.',
  state: { pending: 'ממתינה למילוי', open: 'פתוחה', exiting: 'ביציאה' },
  release: 'לשחרר את הנעילה ולהחזיר את המפסק לירוק?',
  waiting: 'עדיין לא רץ',
  passed: 'עבר',
  failed: 'לא עבר',
  long: 'קנייה',
  short: 'מכירה',
  none: 'אין',
  liveFew: (n) => `${n} עסקאות (צריך 10)`,
  since: (d) => `מאז ${d}`,
  candidate: (r, n, need) => `מועמד: ${r} (${n} מתוך ${need})`,
};

export const TELEMETRY = [
  ['spy', 'SPY', 'usd'],
  ['spyDayPct', 'שינוי יומי של SPY', 'pct'],
  ['volRatio', 'יחס תנודתיות 10/60', 'num'],
  ['vol60', 'תנודתיות 60 יום (שנתית)', 'pct'],
  ['adx', 'ADX 14 של SPY', 'num'],
  ['spyTrend', 'SPY מעל SMA 50', 'bool'],
  ['qqqTrend', 'QQQ מעל SMA 50', 'bool'],
  ['vixy5dPct', 'VIXY ב-5 ימים', 'pct'],
  ['breadthPct', 'מניות מעל SMA 50', 'pct'],
];
