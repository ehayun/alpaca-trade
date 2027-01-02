// The second chart of the trading screen (docs/trading-screen-plan.md): the stock of the main chart, with its own
// time frame, type and indicators, kept in this browser. It loads only while the trading screen shows.
import { api, showMessage, hideMessage } from './common.js';
import { intraday, withChartTimes } from './chart-time.js';
import { renko, average } from './chart-renko.js';

const LWC = window.LightweightCharts;
const KEY = 'chart2';
const $ = (id) => document.getElementById(id);
const box = $('chart2');
const tf = $('chart2-tf');
const type = $('chart2-type');
const boxInput = $('chart2-renko-box');
const msg = $('chart2-msg');
const checks = $('chart2-indicators');

const UP = '#0072B2'; // as the main chart: blue up, orange down
const DOWN = '#E69F00';
const DAYS = { day: 350, week: 1000, '4h': 90, '1h': 90, '15m': 90 };
const QUERY = { day: '', week: '&weekly=true', '4h': '&h4=true', '1h': '&frame=60', '15m': '&frame=15' };
const AVERAGES = [ // the colors of the main chart's lines; 5 and 8 apart from them
  { id: 'ema5', label: 'EMA 5', period: 5, color: '#D55E00', on: true },
  { id: 'ema8', label: 'EMA 8', period: 8, color: '#56B4E9', on: true },
  { id: 'ema20', label: 'EMA 20', period: 20, color: '#CC79A7', on: false },
  { id: 'ema200', label: 'EMA 200', period: 200, color: '#2962FF', on: true },
];
const OTHER = [{ id: 'macd', label: 'MACD', on: true }, { id: 'volume', label: 'נפח מסחר', on: false }];

function read() {
  try {
    return JSON.parse(localStorage.getItem(KEY)) ?? {};
  } catch {
    return {};
  }
}
const saved = read();
const on = Object.fromEntries([...AVERAGES, ...OTHER].map((x) => [x.id, typeof saved[x.id] === 'boolean' ? saved[x.id] : x.on]));
tf.value = DAYS[saved.tf] ? saved.tf : '15m';
type.value = ['candles', 'bars', 'line', 'renko'].includes(saved.type) ? saved.type : 'candles';
const save = () => localStorage.setItem(KEY, JSON.stringify({ ...on, tf: tf.value, type: type.value }));

const dark = matchMedia('(prefers-color-scheme: dark)').matches;
const chart = LWC.createChart(box, {
  autoSize: true,
  layout: { background: { color: 'transparent' }, textColor: dark ? '#dee2e6' : '#212529', fontFamily: 'Heebo, system-ui, sans-serif', attributionLogo: false },
  grid: { vertLines: { color: dark ? '#343a40' : '#e9ecef' }, horzLines: { color: dark ? '#343a40' : '#e9ecef' } },
  localization: { locale: 'he-IL', dateFormat: 'dd/MM/yyyy' },
  timeScale: { borderVisible: false },
  rightPriceScale: { borderVisible: false },
});
const LINE = { lineWidth: 2, priceLineVisible: false, lastValueVisible: false, crosshairMarkerVisible: false };
const volume = chart.addSeries(LWC.HistogramSeries, { priceScaleId: 'volume', priceFormat: { type: 'volume' }, priceLineVisible: false, lastValueVisible: false });
volume.priceScale().applyOptions({ scaleMargins: { top: 0.8, bottom: 0 } });
const lines = AVERAGES.map((a) => chart.addSeries(LWC.LineSeries, { ...LINE, color: a.color }));
let price = null;
let macd = null; // { hist, macd, signal } while it shows; removed with its pane otherwise
let data = null; // the last /api/bars answer, with chart times

function macdSeries(show) {
  if (!show) {
    if (macd) Object.values(macd).forEach((s) => chart.removeSeries(s));
    macd = null;
    return null;
  }
  if (!macd) {
    const hist = chart.addSeries(LWC.HistogramSeries, { priceLineVisible: false, lastValueVisible: false }, 1);
    macd = {
      hist,
      macd: chart.addSeries(LWC.LineSeries, { ...LINE, color: '#56B4E9' }, 1),
      signal: chart.addSeries(LWC.LineSeries, { ...LINE, color: '#D55E00', lineStyle: LWC.LineStyle.Dashed }, 1),
    };
    chart.panes()[1].setHeight(120);
  }
  return macd;
}

// draw shows the loaded data with the type and the indicators of now.
function draw() {
  if (!data) return;
  if (price) chart.removeSeries(price);
  const bricks = type.value === 'renko' ? renko(data.candles, boxInput.valueAsNumber) : null;
  $('chart2-renko').hidden = !bricks;
  let points = data.candles;
  if (bricks) {
    boxInput.placeholder = `ATR ${bricks.size.toFixed(2)}`;
    points = bricks.bricks;
    price = chart.addSeries(LWC.CandlestickSeries, { upColor: UP, downColor: DOWN, borderUpColor: UP, borderDownColor: DOWN, wickVisible: false });
  } else if (type.value === 'line') {
    price = chart.addSeries(LWC.LineSeries, { color: '#2a78d6', lineWidth: 2 });
    points = data.candles.map((c) => ({ time: c.time, value: c.close }));
  } else if (type.value === 'bars') {
    price = chart.addSeries(LWC.BarSeries, { upColor: UP, downColor: DOWN });
  } else {
    price = chart.addSeries(LWC.CandlestickSeries, { upColor: 'transparent', downColor: DOWN, borderUpColor: UP, borderDownColor: DOWN, wickUpColor: UP, wickDownColor: DOWN });
  }
  price.setData(points);
  AVERAGES.forEach((a, i) => {
    lines[i].applyOptions({ visible: on[a.id] });
    lines[i].setData(bricks ? average(bricks.bricks, 'EMA', a.period) : data.averages[i].points);
  });
  volume.setData(on.volume && !bricks ? data.candles.map((c) => ({ time: c.time, value: c.volume, color: c.close >= c.open ? 'rgba(0, 114, 178, 0.35)' : 'rgba(230, 159, 0, 0.45)' })) : []);
  const m = macdSeries(on.macd && !bricks); // MACD has the times of the candles, not of the bricks
  if (m) {
    m.macd.setData(data.macd.macd);
    m.signal.setData(data.macd.signal);
    m.hist.setData(data.macd.hist.map((p) => ({ ...p, color: p.value >= 0 ? 'rgba(0, 114, 178, 0.55)' : 'rgba(230, 159, 0, 0.65)' })));
  }
  chart.timeScale().fitContent();
}

let symbol = '';
let loadId = 0;
async function load() {
  if (!symbol || !document.body.classList.contains('trade-mode')) return;
  const id = ++loadId;
  hideMessage(msg);
  try {
    const params = AVERAGES.map((a) => `EMA${a.period}`).join(',');
    let d = await api(`/api/bars?symbol=${encodeURIComponent(symbol)}&days=${DAYS[tf.value]}&averages=${params}${QUERY[tf.value]}`);
    if (id !== loadId) return;
    if (intraday(tf.value)) d = withChartTimes(d);
    data = d;
    const price = d.latest?.price ?? d.candles.at(-1)?.close; // for the limit price of the order bar
    document.dispatchEvent(new CustomEvent('price-loaded', { detail: { symbol, price } }));
    chart.timeScale().applyOptions({ timeVisible: intraday(tf.value) });
    draw();
  } catch (err) {
    showMessage(msg, err.message);
  }
}

checks.replaceChildren(...[...AVERAGES, ...OTHER].map((x) => {
  const div = document.createElement('div');
  div.className = 'form-check form-check-inline mb-0';
  const input = document.createElement('input');
  Object.assign(input, { type: 'checkbox', className: 'form-check-input', id: `chart2-${x.id}`, checked: on[x.id] });
  input.addEventListener('change', () => {
    on[x.id] = input.checked;
    save();
    draw();
  });
  const label = document.createElement('label');
  Object.assign(label, { className: 'form-check-label', htmlFor: input.id, textContent: x.label });
  div.append(input, label);
  return div;
}));

tf.addEventListener('change', () => { save(); load(); });
type.addEventListener('change', () => { save(); draw(); });
boxInput.addEventListener('change', () => boxInput.checkValidity() && draw());
document.addEventListener('symbol-loaded', (e) => { symbol = e.detail; load(); });
document.addEventListener('trade-mode', load); // the screen opens with the stock of the main chart
