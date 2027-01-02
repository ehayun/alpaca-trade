// A double-click on a candle opens a dialog of actions on it. For now one action: show the candles until this date.
import { noteDay } from './notes.js';
import { timeText } from './chart-time.js';

const TEXT = { until: 'נרות עד', all: 'הצג הכל' };
const CLOUD_AHEAD = 25; // candles; cloudShift in internal/logic/market/market.go
const dayText = (time) => (typeof time === 'number' ? timeText(time) : noteDay(time)); // a number: a 4-hour candle

// cutData returns the chart data as it was at the candle of `time`, with `next`, the time of the first hidden candle.
// The data does not change when there is no such candle, or no candle after it.
export function cutData(data, time) {
  const i = data.candles.findIndex((c) => c.time === time);
  if (i < 0 || i === data.candles.length - 1) return data;
  const until = (points) => points.filter((p) => p.time <= time);
  const last = data.candles.at(-1).time;
  // The cloud reaches past the last candle, from values that were known at that candle.
  const cloudEnd = [...data.candles, ...data.cloud.filter((p) => p.time > last)][i + CLOUD_AHEAD]?.time;
  return {
    ...data,
    candles: data.candles.slice(0, i + 1),
    averages: data.averages.map((a) => ({ ...a, points: until(a.points) })),
    macd: Object.fromEntries(Object.entries(data.macd).map(([key, points]) => [key, until(points)])),
    cloud: cloudEnd === undefined ? data.cloud : data.cloud.filter((p) => p.time <= cloudEnd),
    latest: null, // a price of today, after the last candle that shows
    next: data.candles[i + 1].time,
  };
}

// createCut makes the cut of one chart; ctx is the context of the chart (chart.js).
export function createCut(ctx) {
  const dialog = ctx.id('candle-dialog');
  const clear = ctx.id('chart-cut');

  // renderCut shows the button that brings all the candles back; without a time it hides it.
  function renderCut(time) {
    clear.hidden = time === null;
    if (time === null) return;
    const day = document.createElement('bdi');
    day.textContent = dayText(time);
    clear.replaceChildren(`${TEXT.until} `, day, ` · ${TEXT.all}`);
  }

  // initCut hooks the double-click. isCandle tells if a time has a candle, and onCut gets the time to cut at, or null for all.
  function initCut(chart, { isCandle, onCut }) {
    let picked = null;
    chart.subscribeDblClick((p) => {
      if (p.time === undefined || !isCandle(p.time)) return;
      picked = p.time;
      ctx.id('candle-dialog-date').textContent = dayText(picked);
      dialog.showModal();
    });
    ctx.id('candle-until').addEventListener('click', () => {
      dialog.close();
      onCut(picked);
    });
    clear.addEventListener('click', () => onCut(null));
  }

  return { renderCut, initCut };
}
