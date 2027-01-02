// Renko bricks from candles, as the traditional Renko of TradingView: a brick on the close, of a fixed box,
// and a change of color needs 2 boxes. The box is ATR(14) of all the candles, or a fixed size.
// The chart library needs one time for each point, and many bricks can end in the same candle, so each brick gets
// the time of its candle, one second later than the brick before it when they share one.

// seconds is a chart time as a number: intraday times are one already, a day is "YYYY-MM-DD".
const seconds = (t) => (typeof t === 'number' ? t : Date.UTC(t.slice(0, 4), t.slice(5, 7) - 1, t.slice(8, 10)) / 1000);

// atr is the ATR(14) of Wilder of the candles.
export function atr(candles, n = 14) {
  let a = 0;
  for (let i = 1; i < candles.length; i++) {
    const c = candles[i];
    const p = candles[i - 1].close;
    const tr = Math.max(c.high - c.low, Math.abs(c.high - p), Math.abs(c.low - p));
    a = i <= n ? a + tr / n : (a * (n - 1) + tr) / n;
  }
  return a;
}

// renko returns the bricks, as candles { time, open, high, low, close, source } (source: the time of the candle
// that closed it). box <= 0 or empty means ATR(14).
export function renko(candles, box) {
  const size = box > 0 ? box : atr(candles);
  const out = [];
  if (!candles.length || !(size > 0)) return { bricks: out, size };
  let top = candles[0].close;
  let bot = top;
  let dir = 0;
  let last = -Infinity;
  const add = (c, open, close) => {
    last = Math.max(seconds(c.time), last + 1);
    out.push({ time: last, open, close, high: Math.max(open, close), low: Math.min(open, close), source: c.time });
  };
  for (const c of candles) {
    for (;;) {
      if ((dir >= 0 && c.close >= top + size) || (dir < 0 && c.close >= bot + 2 * size)) {
        if (dir < 0) top = bot + size;
        add(c, top, top + size);
        top += size;
        bot = top - size;
        dir = 1;
      } else if ((dir <= 0 && c.close <= bot - size) || (dir > 0 && c.close <= top - 2 * size)) {
        if (dir > 0) bot = top - size;
        add(c, bot, bot - size);
        bot -= size;
        top = bot + size;
        dir = -1;
      } else break;
    }
  }
  return { bricks: out, size };
}

// average is an EMA or SMA of the closes of the bricks, as line points; McGinley is not computed on bricks.
export function average(bricks, type, period) {
  const out = [];
  let ema;
  let sum = 0;
  bricks.forEach((b, i) => {
    if (type === 'EMA') {
      ema = ema === undefined ? b.close : b.close * (2 / (period + 1)) + ema * (1 - 2 / (period + 1));
      if (i >= period - 1) out.push({ time: b.time, value: ema });
    } else if (type === 'SMA') {
      sum += b.close - (i >= period ? bricks[i - period].close : 0);
      if (i >= period - 1) out.push({ time: b.time, value: sum / period });
    }
  });
  return out;
}

// macd is the MACD (12, 26, 9) of the closes of the bricks, as the MACD of TradingView on a Renko chart, in the shape
// of /api/bars: { macd, signal, hist } line points.
export function macd(bricks) {
  const ema = (v, n) => { let e; return v.map((x) => (e = e === undefined ? x : x * (2 / (n + 1)) + e * (1 - 2 / (n + 1)))); };
  const closes = bricks.map((b) => b.close);
  const fast = ema(closes, 12);
  const slow = ema(closes, 26);
  const line = closes.map((_, i) => fast[i] - slow[i]);
  const signal = ema(line, 9);
  const at = (v) => bricks.map((b, i) => ({ time: b.time, value: v[i] })).slice(25); // after the warmup of the slow EMA
  return { macd: at(line), signal: at(signal), hist: at(line.map((x, i) => x - signal[i])) };
}
