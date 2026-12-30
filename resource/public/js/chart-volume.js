// The volume bars at the bottom of the price pane, with their row in the list of indicators.
import { addIndicator } from './chart-indicators.js';

const LWC = window.LightweightCharts;

// addVolume adds the bars to the price pane, on a scale of their own that takes the lowest fifth of it.
// It returns a function that draws the volume of candles, in the colors of their direction.
export function addVolume(chart, up, down) {
  const series = chart.addSeries(LWC.HistogramSeries, {
    priceScaleId: 'volume', priceFormat: { type: 'volume' }, priceLineVisible: false, lastValueVisible: false,
  });
  series.priceScale().applyOptions({ scaleMargins: { top: 0.8, bottom: 0 } });
  addIndicator('volume', () => 'נפח מסחר', (on) => series.applyOptions({ visible: on }),
    localStorage.getItem('chart-volume-hidden') === null); // the old checkbox
  return (candles) => series.setData(candles.map((c) => ({ time: c.time, value: c.volume, color: c.close >= c.open ? up : down })));
}
