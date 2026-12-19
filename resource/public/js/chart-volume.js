// The volume bars at the bottom of the price pane, and the checkbox that hides them.
// The choice is kept in this browser.
const LWC = window.LightweightCharts;
const KEY = 'chart-volume-hidden';
const toggle = document.getElementById('chart-volume');

// addVolume adds the bars to the price pane, on a scale of their own that takes the lowest fifth of it.
// It returns a function that draws the volume of candles, in the colors of their direction.
export function addVolume(chart, up, down) {
  const series = chart.addSeries(LWC.HistogramSeries, {
    priceScaleId: 'volume', priceFormat: { type: 'volume' }, priceLineVisible: false, lastValueVisible: false,
  });
  series.priceScale().applyOptions({ scaleMargins: { top: 0.8, bottom: 0 } });

  toggle.checked = localStorage.getItem(KEY) === null;
  const sync = () => series.applyOptions({ visible: toggle.checked });
  sync();
  toggle.addEventListener('change', () => {
    if (toggle.checked) localStorage.removeItem(KEY);
    else localStorage.setItem(KEY, '1');
    sync();
  });

  return (candles) => series.setData(candles.map((c) => ({ time: c.time, value: c.volume, color: c.close >= c.open ? up : down })));
}
