// VWAP on the price chart: the average price weighted by volume, (high + low + close) / 3 of each candle,
// over the last 20 candles of the time frame that shows.
// ponytail: a rolling VWAP from the chart candles; a VWAP that starts again each day needs intraday bars.
const LWC = window.LightweightCharts;
const BARS = 20;
export const VWAP_STYLE = { color: '#CC79A7', lineStyle: LWC.LineStyle.Solid, lineWidth: 2 }; // Okabe-Ito purple
export const VWAP_LABEL = `VWAP ${BARS}`;

// addVwap adds the line to the price pane, hidden by default, with its row of addIndicator (chart-indicators.js).
// It returns a function that draws it for candles.
export function addVwap(chart, line, addIndicator) {
  const series = chart.addSeries(LWC.LineSeries, { ...line, ...VWAP_STYLE });
  addIndicator('vwap', () => VWAP_LABEL, (on) => series.applyOptions({ visible: on }), false);
  return (candles) => {
    const points = [];
    let pv = 0, v = 0;
    candles.forEach((c, i) => {
      pv += (c.high + c.low + c.close) / 3 * c.volume;
      v += c.volume;
      if (i >= BARS) {
        const o = candles[i - BARS];
        pv -= (o.high + o.low + o.close) / 3 * o.volume;
        v -= o.volume;
      }
      if (i >= BARS - 1 && v > 0) points.push({ time: c.time, value: pv / v });
    });
    series.setData(points);
  };
}
