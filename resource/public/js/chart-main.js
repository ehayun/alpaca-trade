// The 2 charts of the page: one component (chart.js), made twice. Chart 1 has the ids and the saved settings of
// before; chart 2 (ids with "c2-") shows only in the trading screen, with the symbol of chart 1.
import { createChart, DAYS } from './chart.js';

// Shareable links: ?symbol=AAPL&days=90&chart=bars&tf=week loads chart 1 on open.
const chart1 = createChart('', {
  onSubmit: (symbol, days, tf) => history.replaceState(null, '',
    `?symbol=${encodeURIComponent(symbol)}&days=${encodeURIComponent(days)}${tf === 'day' ? '' : `&tf=${tf}`}`),
  onLoaded: (data) => document.dispatchEvent(new CustomEvent('symbol-loaded', { detail: data.symbol })),
});

// Chart 2 keeps its time frame, days and type in this browser; the first time: 15 minutes with EMA 5, 8, 20, 200.
const KEY = 'c2-chart';
const chart2 = createChart('c2-', {
  averages: [
    { type: 'EMA', period: 5, width: 2, color: '#CC79A7' },
    { type: 'EMA', period: 8, width: 2, color: '#009E73' },
    { type: 'EMA', period: 20, width: 2, color: '#56B4E9' },
    { type: 'EMA', period: 200, width: 4, color: '#2962FF', down: '#D32F2F' },
  ],
  onSubmit: (symbol, days, tf) => localStorage.setItem(KEY, JSON.stringify({ ...saved(), days, tf })),
  // the limit price of the order bar (trade-screen.js) follows the price of chart 2
  onLoaded: (data) => document.dispatchEvent(new CustomEvent('price-loaded', {
    detail: { symbol: data.symbol, price: data.latest?.price ?? data.candles.at(-1)?.close },
  })),
});

function saved() {
  try {
    return JSON.parse(localStorage.getItem(KEY)) ?? {};
  } catch {
    return {};
  }
}

// start sets the type, the time frame and the days of a chart (p: the prefix of its ids) before the first load.
function start(p, chart, type, tf, days) {
  const typeInput = document.querySelector(`[name="${p}chart-type"][value="${CSS.escape(type || '')}"]`);
  if (typeInput) typeInput.checked = true;
  if (Object.hasOwn(DAYS, tf) && tf !== 'day') chart.tfSelect.value = tf;
  chart.form.days.value = days || DAYS[chart.tfSelect.value || 'day'];
}

const params = new URLSearchParams(location.search);
start('', chart1, params.get('chart'), params.get('tf'), params.get('days'));
if (params.get('symbol')) {
  chart1.form.symbol.value = params.get('symbol').toUpperCase();
  chart1.load(chart1.form.symbol.value, chart1.form.days.value);
}

const s = saved();
start('c2-', chart2, s.type, s.tf ?? '15m', s.days);
document.querySelectorAll('[name="c2-chart-type"]').forEach((t) => t.addEventListener('change', () => {
  localStorage.setItem(KEY, JSON.stringify({ ...saved(), type: t.value }));
}));

// Chart 2 loads only in the trading screen: with each symbol of chart 1, and when the screen opens.
function load2() {
  const symbol = chart1.form.symbol.value.trim().toUpperCase();
  if (!symbol || !document.body.classList.contains('trade-mode')) return;
  chart2.form.symbol.value = symbol;
  chart2.submit();
}
document.addEventListener('symbol-loaded', load2);
document.addEventListener('trade-mode', load2);
