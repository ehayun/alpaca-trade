// Price chart: daily (default), weekly, 4 hours, 1 hour or 15 minutes; candles (default), bars or close-price line, with moving averages (chart-averages.js),
// the Ichimoku cloud, VWAP (chart-vwap.js), volume bars (chart-volume.js), MACD (12, 26, 9) in a pane below (chart-macd.js),
// from /api/bars. The list of indicators (chart-indicators.js) shows or hides each.
// createChart makes one chart in the elements whose ids start with p (chart-main.js makes 2); its settings in this
// browser have keys that start with p too.
import { api, showMessage, hideMessage, usd, num, favStar } from './common.js';
import { change, tradeTime } from './quote.js';
import { noteDay } from './notes.js';
import { createAverages } from './chart-averages.js';
import { renko, macd } from './chart-renko.js';
import { addCloud, CLOUD_KEY } from './chart-cloud.js';
import { addVolume } from './chart-volume.js';
import { addVwap, VWAP_STYLE, VWAP_LABEL } from './chart-vwap.js';
import { createTrades } from './chart-trades.js';
import { createAlerts } from './chart-alerts.js';
import { cutData, createCut } from './chart-cut.js';
import { intraday, timeText, withChartTimes } from './chart-time.js';
import { createMacd } from './chart-macd.js';
import { createIndicators } from './chart-indicators.js';

const LWC = window.LightweightCharts;
const dark = matchMedia('(prefers-color-scheme: dark)').matches;
// Color-blind safe (Okabe-Ito): blue up, orange down. Up candles are hollow as a non-color cue.
const UP = '#0072B2';
const DOWN = '#E69F00';
const LATEST_COLOR = dark ? '#B794F4' : '#6F42C1'; // purple: not used by another line
const CSS_DASH = { [LWC.LineStyle.Solid]: 'solid', [LWC.LineStyle.Dashed]: 'dashed', [LWC.LineStyle.Dotted]: 'dotted' };
// The days field gets the default of a new timeframe.
export const DAYS = { day: 350, week: 1000, '4h': 90, '1h': 90, '15m': 90 };

// opts: onSubmit(symbol, days, frame) before a load from the form, onLoaded(data) after a load, averages: the defaults.
export function createChart(p, opts = {}) {
  const ctx = { p, id: (name) => document.getElementById(p + name), key: (k) => p + k, averages: opts.averages };
  const form = ctx.id('bars-form');
  const msg = ctx.id('bars-msg');
  const title = ctx.id('chart-title');
  const favBox = ctx.id('chart-fav');
  const priceBox = ctx.id('chart-price');
  const candleBox = ctx.id('chart-candle');
  const box = ctx.id('chart');
  const toggles = document.querySelectorAll(`[name="${p}chart-type"]`);
  const tfSelect = ctx.id('chart-tf');
  const boxInput = ctx.id('chart-renko-box'); // the size of a Renko brick; empty = ATR(14)

  const chart = LWC.createChart(box, {
    autoSize: true,
    layout: {
      background: { color: 'transparent' },
      textColor: dark ? '#dee2e6' : '#212529',
      fontFamily: 'Heebo, system-ui, sans-serif',
      attributionLogo: false, // the footer of the page has the credit and the link that the license requires
    },
    grid: { vertLines: { color: dark ? '#343a40' : '#e9ecef' }, horzLines: { color: dark ? '#343a40' : '#e9ecef' } },
    localization: { locale: 'he-IL', dateFormat: 'dd/MM/yyyy' },
    timeScale: { borderVisible: false },
    rightPriceScale: { borderVisible: false },
  });

  const ind = createIndicators(ctx), { isShown, onIndicators } = ind;
  const avg = createAverages(ctx, ind), { initAverages, setAverages, setRenkoAverages, averagesParam, averageKeys } = avg;
  const { setTradesSeries, loadTrades } = createTrades(ctx, chart, dark);
  const setAlertsSeries = createAlerts(ctx);
  const { renderCut, initCut } = createCut(ctx);
  const shownFrame = () => tfSelect.value || 'day'; // the frame that the select shows

  let full = null; // the loaded data, all the candles
  let cut = null; // the time of the last candle to show, null for all
  let candles = [], next; // the candles that show, and the time of the first one that the cut hides
  let candlesFrame = 'day'; // what the loaded candles are, not what the toggle shows now
  let latest = null; // the latest price of the loaded symbol (model.Quote), also outside regular hours
  let series = null; // the price series; the only one replaced on redraw
  let bricks = []; // the Renko bricks that show, with the time of the candle that closed each

  const legend = ctx.id('chart-legend');
  function legendItem(text, s) {
    const item = document.createElement('span');
    item.className = 'ema-key';
    item.style.setProperty('--ema-color', s.color);
    item.style.setProperty('--ema-dash', CSS_DASH[s.lineStyle]);
    item.style.setProperty('--ema-width', `${s.lineWidth ?? 2}px`);
    item.textContent = text;
    legend.append(item);
  }
  function renderLegend() {
    legend.replaceChildren();
    for (const [text, s] of averageKeys()) legendItem(text, s);
    if (isShown('cloud')) legendItem('Ichimoku Cloud', { color: CLOUD_KEY, lineStyle: LWC.LineStyle.Solid, lineWidth: 10 });
    if (isShown('vwap')) legendItem(VWAP_LABEL, VWAP_STYLE);
    for (const [text, s] of macdKeys()) legendItem(text, s);
  }

  // Indicator lines are created once and only get new data. Lightweight Charts deletes a pane when its
  // last series is removed (the MACD pane would then move up into the price pane), so the
  // averages keep the price pane alive while the price series is swapped.
  const LINE = { lineWidth: 2, priceLineVisible: false, lastValueVisible: false, crosshairMarkerVisible: false };
  const cloudSeries = addCloud(chart, ind.addIndicator); // first, so all the lines and the candles draw over it
  const setVolume = addVolume(chart, 'rgba(0, 114, 178, 0.35)', 'rgba(230, 159, 0, 0.45)', ind.addIndicator,
    localStorage.getItem(ctx.key('chart-volume-hidden')) === null); // blue up, orange down, as the candles
  const setVwap = addVwap(chart, LINE, ind.addIndicator);
  let cloudAhead = 0; // cloud points after the last candle
  initAverages(chart, LINE, { onStyle: restyle, onReload: () => candles.length && submit() });
  const { setMacd, restyleMacd, macdKeys } = createMacd(chart, LINE, dark, ind, avg.signalWidth);
  onIndicators(renderLegend);
  renderLegend();

  // restyle runs after a change in the line settings.
  function restyle() {
    restyleMacd();
    renderLegend();
  }

  function setIndicators(data) {
    cloudSeries.setData(data.cloud);
    setVolume(data.candles);
    setVwap(data.candles);
    const last = data.candles.at(-1)?.time ?? '';
    cloudAhead = data.cloud.filter((p) => p.time > last).length;
    setAverages(data.averages);
    setMacd(data.macd);
  }

  // A provisional candle is purple, hollow when it rises as the other candles.
  const provisional = (c) => (c.provisional ? {
    ...c, color: c.close >= c.open ? 'transparent' : LATEST_COLOR, borderColor: LATEST_COLOR, wickColor: LATEST_COLOR,
  } : c);

  // drawRenko shows the bricks, with the averages on them; MACD too; the other indicators have the times of the candles, so they are empty.
  function drawRenko() {
    const r = renko(candles, boxInput.valueAsNumber);
    bricks = r.bricks;
    boxInput.placeholder = `ATR ${r.size.toFixed(2)}`;
    series = chart.addSeries(LWC.CandlestickSeries, { upColor: UP, downColor: DOWN, borderUpColor: UP, borderDownColor: DOWN, wickVisible: false });
    series.setData(bricks);
    cloudSeries.setData([]); setVolume([]); setVwap([]); setMacd(macd(bricks));
    setRenkoAverages(bricks);
    cloudAhead = 0;
  }

  function draw() {
    if (series) chart.removeSeries(series);
    const type = document.querySelector(`[name="${p}chart-type"]:checked`).value;
    boxInput.closest('.renko-box').hidden = type !== 'renko';
    bricks = [];
    if (type === 'renko') {
      drawRenko();
    } else if (type === 'line') {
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
    const shown = bricks.length ? [] : candles; // a marker must sit on a point of the series
    setTradesSeries(series, shown, candlesFrame, next);
    setAlertsSeries(series, shown, candlesFrame, next);
    drawLatest();
    // Show all candles plus a margin after the last one, for the cloud ahead (5% of the range, at least 2 bars).
    const n = bricks.length || candles.length;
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

  // The prices and the volume of the candle under the mouse, or of the last candle when the mouse is not on one.
  function showCandle(time) {
    const at = bricks.find((b) => b.time === time)?.source ?? time; // a brick shows the candle that closed it
    const c = candles.find((x) => x.time === at) ?? candles.at(-1);
    candleBox.hidden = !c;
    if (!c) return;
    const items = [
      intraday(candlesFrame) ? ['מ', timeText(c.time)] : [candlesFrame === 'week' ? 'שבוע' : 'תאריך', noteDay(c.time)],
      ['פתיחה', usd(c.open)], ['גבוה', usd(c.high)], ['נמוך', usd(c.low)], [c.provisional ? 'אחרון' : 'סגירה', usd(c.close)], ['נפח', num(c.volume)],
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

  const FRAME_QUERY = { day: '', week: '&weekly=true', '4h': '&h4=true', '1h': '&frame=60', '15m': '&frame=15' };
  const FRAME_UNIT = { day: 'ימי מסחר', week: 'שבועות מסחר', '4h': 'נרות של 4 שעות', '1h': 'נרות של שעה', '15m': 'נרות של 15 דקות' };
  let loaded = ''; // the symbol on the chart

  // show draws the loaded data, until the cut when there is one.
  function show() {
    const data = cutData(full, cut);
    if (data === full) cut = null; // the cut candle is not in this data, or it is the last one
    ({ candles, latest, next } = data);
    renderCut(cut);
    renderLatest();
    setIndicators(data);
    ctx.id('chart-count').textContent = `${candles.length} ${FRAME_UNIT[candlesFrame]}`;
    draw();
    showCandle();
  }
  initCut(chart, {
    isCandle: (time) => candles.some((c) => c.time === time),
    onCut: (time) => { cut = time; show(); },
  });

  let loadId = 0; // a slow answer must not replace a newer symbol
  async function load(symbol, days) {
    const id = ++loadId;
    const tf = shownFrame();
    hideMessage(msg);
    form.querySelector('button').disabled = true;
    try {
      let data = await api(`/api/bars?symbol=${encodeURIComponent(symbol)}&days=${encodeURIComponent(days)}&averages=${averagesParam()}${FRAME_QUERY[tf]}`);
      if (id !== loadId) return;
      if (intraday(tf)) data = withChartTimes(data);
      if (data.symbol !== loaded || tf !== candlesFrame) cut = null; // a reload of the same chart keeps the cut
      loaded = data.symbol;
      full = data;
      candlesFrame = tf;
      chart.timeScale().applyOptions({ timeVisible: intraday(tf) });
      loadTrades(data.symbol, days);
      const sym = document.createElement('bdi');
      sym.className = 'fw-bold text-body';
      sym.textContent = data.symbol;
      const name = document.createElement('bdi');
      name.id = `${p}chart-company`;
      const count = document.createElement('span');
      count.id = `${p}chart-count`;
      favBox.replaceChildren(favStar(data.symbol));
      title.replaceChildren(sym, ' ', name, ` · ${days} ימים · `, count);
      show();
      opts.onLoaded?.(data);
    } catch (err) {
      showMessage(msg, err.message);
    } finally {
      form.querySelector('button').disabled = false;
    }
  }

  // The company name comes with the data of the info tab.
  document.addEventListener('info-loaded', ({ detail: { symbol, asset } }) => {
    if (symbol === loaded) ctx.id('chart-company').textContent = asset.name;
  });

  function submit() {
    const symbol = form.symbol.value.trim().toUpperCase();
    opts.onSubmit?.(symbol, form.days.value, shownFrame());
    load(symbol, form.days.value);
  }

  form.addEventListener('submit', (e) => { e.preventDefault(); submit(); });
  // The candles come from the server, so a switch reloads the chart.
  tfSelect.addEventListener('change', () => {
    form.days.value = DAYS[shownFrame()];
    if (form.symbol.value.trim()) submit();
  });
  toggles.forEach((t) => t.addEventListener('change', () => candles.length && show())); // after Renko the indicators get their data again
  boxInput.addEventListener('change', () => candles.length && boxInput.checkValidity() && draw());

  return { load, submit, form, tfSelect };
}
