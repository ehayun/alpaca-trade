// The Kell indicator on the price chart (docs/kell-indicator.md): EMA 10 and 20, and the marks of the price cycle.
// The server finds the marks (/api/bars with kell=true). Its row in the list of indicators is off by default.
import { chartTime } from './chart-time.js';
import { addIndicator, isShown } from './chart-indicators.js';

const LWC = window.LightweightCharts;
const BUY = '#2962FF';
const WEAK = 'rgba(41, 98, 255, 0.4)'; // a buy while QQQ is below its EMA 20
const EXIT = '#D32F2F';
const LINES = [
  { label: 'Kell EMA 10', color: '#332288', lineStyle: LWC.LineStyle.Solid, lineWidth: 1 },
  { label: 'Kell EMA 20', color: '#882255', lineStyle: LWC.LineStyle.Solid, lineWidth: 1 },
];
const HELP = [
  'קנייה (חץ כחול): WP = Wedge Pop, CB = EMA Crossback, BB = Base n\' Break. חץ בהיר: QQQ מתחת ל-EMA 20.',
  'EX1, EX2: התרחקות מ-EMA 10 (מימוש חלקי). WD = Wedge Drop: סגירה מתחת ל-EMA 20, ובגרף 4 שעות מתחת ל-EMA 10. אין WD כשקו MACD מעל קו ה-Signal, ואין קנייה כשהוא מתחתיו.',
].join(' ');
const help = document.getElementById('chart-kell-help');
help.textContent = HELP;

let series = [];
let markers = null;
let marks = [];

const style = (m) => {
  if (m.kind === 'WD') return { position: 'aboveBar', shape: 'arrowDown', color: EXIT };
  if (m.kind.startsWith('EX')) return { position: 'aboveBar', shape: 'circle', color: EXIT };
  return { position: 'belowBar', shape: 'arrowUp', color: m.weak ? WEAK : BUY };
};

function render() {
  markers?.setMarkers(marks.map((m) => ({ time: m.time, text: m.kind, ...style(m) })));
}

// initKell adds the lines and the row in the list; onToggle runs after a change there, to load the chart again.
export function initKell(chart, options, onToggle) {
  series = LINES.map(({ label, ...s }) => chart.addSeries(LWC.LineSeries, { ...options, ...s }));
  addIndicator('kell', () => 'Kell', (on, first) => {
    help.hidden = !on;
    if (!first) onToggle();
  }, localStorage.getItem('chart-kell') === '1'); // the old checkbox
}

// kellParam is the part of the /api/bars query.
export const kellParam = () => (isShown('kell') ? '&kell=true' : '');

// kellKeys are the legend items, while the indicator shows.
export const kellKeys = () => (isShown('kell') ? LINES.map(({ label, ...s }) => [label, s]) : []);

// setKell draws the indicator of /api/bars up to the last candle that shows; without it, nothing.
export function setKell(kell, candles, tf) {
  const last = candles.at(-1)?.time;
  const shown = (points = []) => points
    .map((p) => ({ ...p, time: tf === '4h' ? chartTime(p.time) : p.time }))
    .filter((p) => p.time <= last);
  series[0].setData(shown(kell?.ema10));
  series[1].setData(shown(kell?.ema20));
  marks = shown(kell?.marks);
  render();
}

// setKellSeries is called after each redraw with the new price series.
export function setKellSeries(s) {
  markers = LWC.createSeriesMarkers(s, []);
  render();
}
