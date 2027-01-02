// MACD (12, 26, 9) in a pane below the price: the MACD line, the signal line and the histogram.
// Hidden, its series are removed, so the library removes the pane too; shown, they are added again.
const LWC = window.LightweightCharts;
const PANE = 1;
const HEIGHT = 140; // px
// Histogram bars: blue above 0, orange below (as the candles); the side of the 0 line also shows the sign.
const HIST_UP = 'rgba(0, 114, 178, 0.55)';
const HIST_DOWN = 'rgba(230, 159, 0, 0.65)';

// createMacd adds the MACD of one chart, with the options of all the lines, and its row in the list of indicators.
// ind: the list (chart-indicators.js); signalWidth: of the settings (chart-averages.js).
export function createMacd(chart, line, dark, ind, signalWidth) {
  // The MACD line solid, the signal line dashed, in colors not used by the price pane.
  const STYLE = {
    macd: { color: '#56B4E9', lineStyle: LWC.LineStyle.Solid, label: 'MACD (12, 26)' },
    signal: { color: '#D55E00', lineStyle: LWC.LineStyle.Dashed, lineWidth: signalWidth(), label: 'Signal (9)' },
  };
  const zero = dark ? '#6c757d' : '#adb5bd';
  let series = null; // { hist, macd, signal } while it shows
  let data = { macd: [], signal: [], hist: [] };

  function fill() {
    if (!series) return;
    series.macd.setData(data.macd);
    series.signal.setData(data.signal);
    series.hist.setData(data.hist.map((p) => ({ ...p, color: p.value >= 0 ? HIST_UP : HIST_DOWN })));
  }

  function show(on) {
    if (!on) {
      if (series) Object.values(series).forEach((s) => chart.removeSeries(s));
      series = null;
      return;
    }
    if (series) return;
    // the histogram first, so the two lines draw over the bars; a dotted line at 0
    const hist = chart.addSeries(LWC.HistogramSeries, { priceLineVisible: false, lastValueVisible: false }, PANE);
    const [macd, signal] = ['macd', 'signal'].map((key) => {
      const { label, ...style } = STYLE[key];
      return chart.addSeries(LWC.LineSeries, { ...line, ...style }, PANE);
    });
    macd.createPriceLine({ price: 0, color: zero, lineWidth: 1, lineStyle: LWC.LineStyle.Dotted, axisLabelVisible: false });
    macd.priceScale().applyOptions({ scaleMargins: { top: 0.1, bottom: 0.1 } });
    chart.panes()[PANE].setHeight(HEIGHT);
    series = { hist, macd, signal };
    fill();
  }

  ind.addIndicator('macd', () => 'MACD', show);

  return {
    // setMacd draws the MACD of /api/bars (or of Renko bricks, chart-renko.js).
    setMacd(macd) {
      data = macd;
      fill();
    },
    // restyleMacd sets the width of the signal line after a change in the settings.
    restyleMacd() {
      STYLE.signal.lineWidth = signalWidth();
      series?.signal.applyOptions({ lineWidth: signalWidth() });
    },
    // macdKeys are the legend items, while it shows.
    macdKeys: () => (series ? Object.values(STYLE).map((s) => [s.label, s]) : []),
  };
}
