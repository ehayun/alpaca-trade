// Alert dates on the price chart: a bell on the candle of each date that the selected list has for the symbol,
// and the dates in text above the chart. lists.js sends the dates with the event list-dates.
import { chartTime, dateText, intraday } from './chart-time.js';

const LWC = window.LightweightCharts;
const COLOR = '#D81B60'; // not used by a candle, a line or a trade
const TEXT = { title: 'תאריך ברשימה', outside: 'מחוץ לטווח הגרף' };
const newYork = new Intl.DateTimeFormat('en-CA', { timeZone: 'America/New_York', year: 'numeric', month: '2-digit', day: '2-digit' });


// createAlerts shows the alert dates on one chart; ctx is the context of the chart (chart.js).
export function createAlerts(ctx) {
  const box = ctx.id('chart-alerts');
  let markers = null; // markers plugin of the price series
  let times = []; // candle times, sorted; a marker must sit on one
  let frame = 'day'; // of the candles
  let next; // the time of the first hidden candle, when the chart is cut at a date
  let dates = [];

  // candleTime is the last candle that starts at or before the date: on a weekend it is the candle of Friday.
  // Undefined when the date is before the first candle or after the cut of the chart.
  function candleTime(date) {
    const isDay = date.length === 10;
    let at;
    if (intraday(frame)) at = chartTime(isDay ? `${date}T14:30` : date.slice(0, 16)); // a day without a time: its first candle
    else at = isDay ? date : newYork.format(new Date(date)); // the trading day in New York
    return at >= next ? undefined : times.findLast((t) => t <= at);
  }

  function render() {
    if (!markers) return;
    const points = dates.map((date) => ({ date, time: candleTime(date) }));
    markers.setMarkers(points.filter((p) => p.time !== undefined).map((p) => ({
      time: p.time, position: 'aboveBar', shape: 'circle', color: COLOR, text: '🔔',
    })));
    box.hidden = !points.length;
    box.replaceChildren(`🔔 ${TEXT.title}: `, ...points.flatMap((p, i) => {
      const b = document.createElement('bdi');
      b.className = 'fw-medium';
      b.textContent = dateText(p.date);
      return [i ? ' · ' : '', b, p.time === undefined ? ` (${TEXT.outside})` : ''];
    }));
  }

  // setAlertsSeries is called after each redraw with the new price series, its candles, their time frame and the
  // time of the first hidden candle.
  function setAlertsSeries(series, candles, tf, hidden) {
    markers = LWC.createSeriesMarkers(series, []);
    times = candles.map((c) => c.time);
    frame = tf;
    next = hidden;
    render();
  }

  document.addEventListener('list-dates', (e) => {
    dates = e.detail.toSorted();
    render();
  });

  return setAlertsSeries;
}
