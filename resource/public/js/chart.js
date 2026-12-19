// Price chart: daily (default) or weekly; candles (default), bars or close-price line, with EMA 20/100/200, SMA 200,
// the Ichimoku cloud, and MACD (12, 26, 9) in a pane below, from /api/bars.
import { api, showMessage, hideMessage, usd } from './common.js';
import { change, tradeTime } from './quote.js';
import { noteDay } from './notes.js';
import { addCloud, CLOUD_KEY } from './chart-cloud.js';
import { initTrades, setTradesSeries, loadTrades } from './chart-trades.js';

const LWC = window.LightweightCharts;
const form = document.getElementById('bars-form');
const msg = document.getElementById('bars-msg');
const title = document.getElementById('chart-title');
const priceBox = document.getElementById('chart-price');
const candleBox = document.getElementById('chart-candle');
const box = document.getElementById('chart');
const toggles = document.querySelectorAll('[name=chart-type]');
const tfToggles = document.querySelectorAll('[name=chart-tf]');
const weekly = () => document.querySelector('[name=chart-tf]:checked').value === 'week';

const dark = matchMedia('(prefers-color-scheme: dark)').matches;
const chart = LWC.createChart(box, {
  autoSize: true,
  layout: {
    background: { color: 'transparent' },
    textColor: dark ? '#dee2e6' : '#212529',
    fontFamily: 'Heebo, system-ui, sans-serif',
  },
  grid: {
    vertLines: { color: dark ? '#343a40' : '#e9ecef' },
    horzLines: { color: dark ? '#343a40' : '#e9ecef' },
  },
  localization: { locale: 'he-IL', dateFormat: 'dd/MM/yyyy' },
  timeScale: { borderVisible: false },
  rightPriceScale: { borderVisible: false },
});

initTrades(chart, dark);

let candles = [];
let candlesWeekly = false; // what the loaded candles are, not what the toggle shows now
let latest = null; // the latest price of the loaded symbol (model.Quote), also outside regular hours
let series = null; // the price series; the only one replaced on redraw

const MACD_PANE = 1;
const MACD_HEIGHT = 140; // px

// Color-blind safe (Okabe-Ito): blue up, orange down. Up candles are hollow as a non-color cue.
const UP = '#0072B2';
const DOWN = '#E69F00';

// EMA lines differ in color and dash, so they stay apart without relying on color.
const EMA_STYLE = {
  20: { color: '#CC79A7', lineStyle: LWC.LineStyle.Solid },
  100: { color: '#009E73', lineStyle: LWC.LineStyle.Dashed },
  200: { color: dark ? '#dee2e6' : '#495057', lineStyle: LWC.LineStyle.Dotted },
};
// SMA 200 is a thick solid line: blue when it rises, red when it does not (Pine: sma > sma[1]).
const SMA_UP = '#2962FF';
const SMA_DOWN = '#D32F2F';
const SMA_STYLE = { color: SMA_UP, lineStyle: LWC.LineStyle.Solid, lineWidth: 4 };
// MACD: the MACD line solid, the signal line dashed, in colors not used by the price pane.
const MACD_STYLE = {
  macd: { color: '#56B4E9', lineStyle: LWC.LineStyle.Solid, label: 'MACD (12, 26)' },
  signal: { color: '#D55E00', lineStyle: LWC.LineStyle.Dashed, label: 'Signal (9)' },
};
// Histogram bars: blue above 0, orange below (as the candles); the side of the 0 line also shows the sign.
const HIST_UP = 'rgba(0, 114, 178, 0.55)';
const HIST_DOWN = 'rgba(230, 159, 0, 0.65)';
const LATEST_COLOR = dark ? '#B794F4' : '#6F42C1'; // purple: not used by another line
const CSS_DASH = { [LWC.LineStyle.Solid]: 'solid', [LWC.LineStyle.Dashed]: 'dashed', [LWC.LineStyle.Dotted]: 'dotted' };

const legend = document.getElementById('chart-legend');
function legendItem(text, s) {
  const item = document.createElement('span');
  item.className = 'ema-key';
  item.style.setProperty('--ema-color', s.color);
  item.style.setProperty('--ema-dash', CSS_DASH[s.lineStyle]);
  item.style.setProperty('--ema-width', `${s.lineWidth ?? 2}px`);
  item.textContent = text;
  legend.append(item);
}
for (const [period, s] of Object.entries(EMA_STYLE)) legendItem(`EMA ${period}`, s);
legendItem('SMA 200', SMA_STYLE);
legendItem('Ichimoku Cloud', { color: CLOUD_KEY, lineStyle: LWC.LineStyle.Solid, lineWidth: 10 });
for (const s of Object.values(MACD_STYLE)) legendItem(s.label, s);

// Indicator lines are created once and only get new data. Lightweight Charts deletes a pane when its
// last series is removed (the MACD pane would then move up into the price pane), so the EMA
// lines keep the price pane alive while the price series is swapped.
const LINE = { lineWidth: 2, priceLineVisible: false, lastValueVisible: false, crosshairMarkerVisible: false };
const cloudSeries = addCloud(chart); // first, so all the lines and the candles draw over it
let cloudAhead = 0; // cloud points after the last candle
const emaSeries = Object.fromEntries(
  Object.entries(EMA_STYLE).map(([period, style]) => [period, chart.addSeries(LWC.LineSeries, { ...style, ...LINE })]),
);
const smaSeries = chart.addSeries(LWC.LineSeries, { ...LINE, ...SMA_STYLE });
// MACD pane: histogram first, so the two lines draw over the bars; a dotted line at 0.
const histSeries = chart.addSeries(LWC.HistogramSeries, { priceLineVisible: false, lastValueVisible: false }, MACD_PANE);
const macdSeries = Object.fromEntries(['macd', 'signal'].map((key) => {
  const { label, ...style } = MACD_STYLE[key];
  return [key, chart.addSeries(LWC.LineSeries, { ...style, ...LINE }, MACD_PANE)];
}));
macdSeries.macd.createPriceLine({
  price: 0, color: dark ? '#6c757d' : '#adb5bd', lineWidth: 1, lineStyle: LWC.LineStyle.Dotted, axisLabelVisible: false,
});
macdSeries.macd.priceScale().applyOptions({ scaleMargins: { top: 0.1, bottom: 0.1 } });
chart.panes()[MACD_PANE].setHeight(MACD_HEIGHT);

function setIndicators(data) {
  cloudSeries.setData(data.cloud);
  const last = data.candles.at(-1)?.time ?? '';
  cloudAhead = data.cloud.filter((p) => p.time > last).length;
  for (const e of data.emas) emaSeries[e.period]?.setData(e.points);
  // The library paints the segment that starts at a point in that point's color, and Pine the segment
  // that ends at it. So each point gets the color of the step to the next one (the last point starts no segment).
  smaSeries.setData(data.sma200.map((p, i, all) => ({ ...p, color: all[i + 1]?.value > p.value ? SMA_UP : SMA_DOWN })));
  macdSeries.macd.setData(data.macd.macd);
  macdSeries.signal.setData(data.macd.signal);
  histSeries.setData(data.macd.hist.map((p) => ({ ...p, color: p.value >= 0 ? HIST_UP : HIST_DOWN })));
}

// A provisional candle is purple, hollow when it rises as the other candles.
const provisional = (c) => (c.provisional ? {
  ...c, color: c.close >= c.open ? 'transparent' : LATEST_COLOR, borderColor: LATEST_COLOR, wickColor: LATEST_COLOR,
} : c);

function draw() {
  if (series) chart.removeSeries(series);
  const type = document.querySelector('[name=chart-type]:checked').value;
  if (type === 'line') {
    series = chart.addSeries(LWC.LineSeries, { color: '#2a78d6', lineWidth: 2 });
    series.setData(candles.map((c) => ({ time: c.time, value: c.close })));
  } else if (type === 'bars') {
    series = chart.addSeries(LWC.BarSeries, { upColor: UP, downColor: DOWN });
    series.setData(candles.map((c) => (c.provisional ? { ...c, color: LATEST_COLOR } : c)));
  } else {
    series = chart.addSeries(LWC.CandlestickSeries, {
      upColor: 'transparent', downColor: DOWN,
      borderUpColor: UP, borderDownColor: DOWN,
      wickUpColor: UP, wickDownColor: DOWN,
    });
    series.setData(candles.map(provisional));
  }
  setTradesSeries(series, candles, candlesWeekly);
  drawLatest();
  // Show all candles plus a margin after the last one, for the cloud ahead (5% of the range, at least 2 bars).
  const n = candles.length;
  chart.timeScale().setVisibleLogicalRange({ from: -0.5, to: n - 0.5 + Math.max(2, cloudAhead + 1, Math.round(n * 0.05)) });
}

function drawLatest() {
  if (!latest) return;
  series.applyOptions({ lastValueVisible: false, priceLineVisible: false }); // the same price, drawn by the library
  series.createPriceLine({
    // No title: the library draws it inside the chart, over the last candles.
    price: latest.price, color: LATEST_COLOR, lineWidth: 1, lineStyle: LWC.LineStyle.Dashed,
  });
}

// The latest price above the chart, with a key for the provisional candle when there is one.
function renderLatest() {
  priceBox.hidden = !latest;
  if (!latest) return;
  const price = document.createElement('bdi');
  price.className = 'fw-bold';
  price.textContent = usd(latest.price);
  const move = document.createElement('bdi');
  const [text, cls] = change(latest);
  move.className = cls;
  move.textContent = text;
  priceBox.replaceChildren(price, ' ', move, ` מהסגירה · ${tradeTime(latest)}`);
  if (candles.at(-1)?.provisional) {
    const key = document.createElement('span');
    key.className = 'ema-key ms-3 small';
    key.style.setProperty('--ema-color', LATEST_COLOR);
    key.style.setProperty('--ema-dash', 'solid');
    key.style.setProperty('--ema-width', '8px');
    key.textContent = 'נר זמני, כולל מסחר מחוץ לשעות';
    priceBox.append(key);
  }
}

// The prices of the candle under the mouse, or of the last candle when the mouse is not on one.
function showCandle(time) {
  const c = candles.find((x) => x.time === time) ?? candles.at(-1);
  candleBox.hidden = !c;
  if (!c) return;
  const items = [
    [candlesWeekly ? 'שבוע' : 'תאריך', noteDay(c.time)],
    ['פתיחה', usd(c.open)], ['גבוה', usd(c.high)], ['נמוך', usd(c.low)], [c.provisional ? 'אחרון' : 'סגירה', usd(c.close)],
  ].map(([label, value]) => {
    const item = document.createElement('span');
    const b = document.createElement('bdi');
    b.className = 'fw-medium';
    b.textContent = value;
    item.append(`${label}: `, b);
    return item;
  });
  if (c.provisional) items.push('נר זמני');
  candleBox.replaceChildren(...items);
}
chart.subscribeCrosshairMove((p) => showCandle(p.time));

let loadId = 0; // a slow answer must not replace a newer symbol
async function load(symbol, days) {
  const id = ++loadId;
  const wk = weekly();
  hideMessage(msg);
  form.querySelector('button').disabled = true;
  try {
    const data = await api(`/api/bars?symbol=${encodeURIComponent(symbol)}&days=${encodeURIComponent(days)}${wk ? '&weekly=true' : ''}`);
    if (id !== loadId) return;
    candles = data.candles;
    latest = data.latest;
    renderLatest();
    candlesWeekly = wk;
    loadTrades(data.symbol, days);
    setIndicators(data);
    const sym = document.createElement('bdi');
    sym.textContent = data.symbol;
    title.replaceChildren(sym, ` · ${days} ימים · ${candles.length} ${wk ? 'שבועות מסחר' : 'ימי מסחר'}`);
    draw();
    showCandle();
    document.dispatchEvent(new CustomEvent('symbol-loaded', { detail: data.symbol }));
  } catch (err) {
    showMessage(msg, err.message);
  } finally {
    form.querySelector('button').disabled = false;
  }
}

function submit() {
  const symbol = form.symbol.value.trim().toUpperCase();
  history.replaceState(null, '', `?symbol=${encodeURIComponent(symbol)}&days=${encodeURIComponent(form.days.value)}${weekly() ? '&tf=week' : ''}`);
  load(symbol, form.days.value);
}

form.addEventListener('submit', (e) => {
  e.preventDefault();
  submit();
});
// Weekly candles come from the server, so a switch reloads the chart.
// The days field gets the default of the new timeframe.
const DAYS = { day: 350, week: 1000 };
tfToggles.forEach((t) => t.addEventListener('change', () => {
  form.days.value = weekly() ? DAYS.week : DAYS.day;
  if (form.symbol.value.trim()) submit();
}));
toggles.forEach((t) => t.addEventListener('change', () => candles.length && draw()));

// Shareable links: ?symbol=AAPL&days=90&chart=bars&tf=week loads the chart on open.
const params = new URLSearchParams(location.search);
const typeInput = document.querySelector(`[name=chart-type][value="${CSS.escape(params.get('chart') || '')}"]`);
if (typeInput) typeInput.checked = true;
if (params.get('tf') === 'week') {
  document.getElementById('chart-tf-week').checked = true;
  form.days.value = DAYS.week;
}
if (params.get('symbol')) {
  form.symbol.value = params.get('symbol').toUpperCase();
  if (params.get('days')) form.days.value = params.get('days');
  load(form.symbol.value, form.days.value);
}
