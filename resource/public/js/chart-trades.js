// Trades on the price chart: fill markers, the position entry line and open order lines.
// A click on the chart (with קנייה / מכירה picked) puts that price into the order form as a limit order.
import { api, num, usd } from './common.js';
import { noteDay } from './notes.js';
import { chartTime, intraday } from './chart-time.js';

const LWC = window.LightweightCharts;
const BUY = '#0072B2'; // the colors of up / down candles
const SELL = '#E69F00';
const LABEL = { buy: 'קנייה', sell: 'מכירה' };


// createTrades shows the trades on one chart; ctx is the context of the chart (chart.js), dark sets the position line color.
export function createTrades(ctx, chart, dark) {
  let series = null; // the price series; chart.js replaces it on redraw
  let markers = null; // markers plugin of that series
  let lines = []; // price lines on that series
  let times = []; // candle days, sorted; a marker must sit on one
  let frame = 'day'; // of the candles
  let next; // the time of the first hidden candle, when the chart is cut at a date
  let symbol = '';
  let days = 0;
  let fills = [];
  let positions = [];
  let orders = [];
  const positionColor = dark ? '#dee2e6' : '#495057';

  // candleTime is the candle a fill sits on: of the same day, or on a weekly or intraday chart the last candle that
  // starts before it. Undefined when there is none, or when the fill is after the cut of the chart.
  function candleTime(fill) {
    if (frame === 'day') return times.includes(fill.day) ? fill.day : undefined;
    const at = intraday(frame) ? chartTime(fill.at) : fill.day;
    return at >= next ? undefined : times.findLast((t) => t <= at);
  }

  function render() {
    if (!series) return;
    markers.setMarkers(fills.map((f) => ({ ...f, time: candleTime(f) })).filter((f) => f.time).map((f) => ({
      time: f.time,
      position: f.side === 'buy' ? 'belowBar' : 'aboveBar',
      shape: f.side === 'buy' ? 'arrowUp' : 'arrowDown',
      color: f.side === 'buy' ? BUY : SELL,
      text: `${f.side === 'buy' ? '+' : '−'}${num(f.qty)} @ ${Number(f.price).toFixed(2)}`,
    })));
    for (const l of lines) series.removePriceLine(l);
    lines = [];
    const pos = positions.find((p) => p.symbol === symbol);
    if (pos) {
      lines.push(series.createPriceLine({
        price: Number(pos.avgEntryPrice), color: positionColor, lineWidth: 2,
        lineStyle: LWC.LineStyle.Solid, title: `פוזיציה ${num(pos.qty)}`,
      }));
    }
    for (const o of orders) {
      if (o.symbol !== symbol || !o.limitPrice) continue; // market orders have no price to draw
      lines.push(series.createPriceLine({
        price: Number(o.limitPrice), color: o.side === 'buy' ? BUY : SELL, lineWidth: 1,
        lineStyle: LWC.LineStyle.Dashed, title: `${LABEL[o.side] || o.side} ${num(o.qty)}`,
      }));
    }
  }

  // The notes of this symbol's filled orders, newest first, below the chart.
  function renderNotes() {
    const box = ctx.id('chart-notes'); // only under the first chart
    if (!box) return;
    const noted = fills.filter((f) => f.note).reverse();
    box.hidden = noted.length === 0;
    ctx.id('chart-notes-list').replaceChildren(...noted.map((f) => {
      const li = document.createElement('li');
      li.textContent = `${noteDay(f.day)} · ${LABEL[f.side] || f.side} ${num(f.qty)} ב-${usd(f.price)} · ${f.note}`;
      return li;
    }));
  }

  async function loadFills(days) {
    const want = symbol;
    try {
      const data = await api(`/api/fills?symbol=${encodeURIComponent(want)}&days=${encodeURIComponent(days)}`);
      if (want === symbol) fills = data.fills;
    } catch {
      if (want === symbol) fills = []; // the chart still works without markers; trade errors show in the side panel
    }
    render();
    renderNotes();
  }

  // the chart click, once
  {
    chart.subscribeClick((p) => {
      const side = document.querySelector(`[name="${ctx.p}chart-click"]:checked`)?.value;
      if (!side || !symbol || !series || !p.point || p.paneIndex !== 0) return; // not the MACD pane
      const price = series.coordinateToPrice(p.point.y);
      if (price === null || price <= 0) return;
      const f = document.getElementById('order-form');
      f.symbol.value = symbol;
      f.side.value = side;
      f.type.value = 'limit';
      f.type.dispatchEvent(new Event('change')); // shows the limit price field
      f.limitPrice.value = price.toFixed(price < 1 ? 4 : 2);
      document.getElementById('tab-order').click();
      f.qty.focus();
    });
  }

  // setTradesSeries is called after each redraw with the new price series, its candles, their time frame and the
  // time of the first hidden candle.
  function setTradesSeries(s, candles, tf, hidden) {
    if (s !== series) {
      series = s;
      markers = LWC.createSeriesMarkers(s, []);
      lines = []; // the old lines went away with the old series
    }
    times = candles.map((c) => c.time);
    frame = tf;
    next = hidden;
    render();
  }

  // loadTrades fetches the fills of a new chart symbol / day range.
  function loadTrades(sym, d) {
    symbol = sym;
    days = d;
    fills = [];
    loadFills(d);
  }

  // trade.js sends this after each refresh (page load, new order, cancel); a market order may have filled.
  document.addEventListener('trades-changed', (e) => {
    ({ positions, orders } = e.detail);
    if (symbol) loadFills(days);
    else render();
  });

  return { setTradesSeries, loadTrades };
}
