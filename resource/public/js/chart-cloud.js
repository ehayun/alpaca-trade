// The Ichimoku cloud on the price chart: the area between span A and span B, without the lines.
const LWC = window.LightweightCharts;

// Blue when span A is on top, red when span B is (the usual green and red do not work for a color-blind user).
const A_ON_TOP = 'rgba(41, 98, 255, 0.18)';
const B_ON_TOP = 'rgba(211, 47, 47, 0.18)';
export const CLOUD_KEY = 'rgba(41, 98, 255, 0.35)'; // for the legend

function fill(ctx, color, points) {
  ctx.beginPath();
  points.forEach(([x, y]) => ctx.lineTo(x, y));
  ctx.closePath();
  ctx.fillStyle = color;
  ctx.fill();
}

// A custom series of the chart library; each item is {time, a, b}.
class CloudView {
  data = null;

  renderer() {
    return {
      draw: (target, toY) => target.useBitmapCoordinateSpace(({ context, horizontalPixelRatio: h, verticalPixelRatio: v }) => {
        const { bars, visibleRange } = this.data ?? {};
        if (!visibleRange) return;
        const at = ({ x, originalData: d }) => ({ x: x * h, a: toY(d.a) * v, b: toY(d.b) * v });
        // One more bar on each side, so the cloud reaches the edges.
        for (let i = Math.max(visibleRange.from, 1); i < Math.min(visibleRange.to + 1, bars.length); i++) {
          const p = at(bars[i - 1]);
          const q = at(bars[i]);
          const dp = p.b - p.a; // y grows down: positive when A is on top
          const dq = q.b - q.a;
          const color = (d) => (d >= 0 ? A_ON_TOP : B_ON_TOP);
          if (dp * dq >= 0) {
            fill(context, color(dp + dq), [[p.x, p.a], [q.x, q.a], [q.x, q.b], [p.x, p.b]]);
            continue;
          }
          const t = dp / (dp - dq); // the spans cross between the two bars, and the color changes there
          const cross = [p.x + (q.x - p.x) * t, p.a + (q.a - p.a) * t];
          fill(context, color(dp), [[p.x, p.a], cross, [p.x, p.b]]);
          fill(context, color(dq), [[q.x, q.a], cross, [q.x, q.b]]);
        }
      }),
    };
  }

  update(data) { this.data = data; }

  priceValueBuilder(d) { return [d.a, d.b]; }

  isWhitespace(d) { return d.a === undefined; }

  defaultOptions() { return LWC.customSeriesDefaultOptions; }
}

// addCloud adds the cloud to the price pane, and its row to the list of indicators (addIndicator of chart-indicators.js).
// Add it before the other series, so they draw over it.
export function addCloud(chart, addIndicator) {
  const series = chart.addCustomSeries(new CloudView(), { priceLineVisible: false, lastValueVisible: false });
  addIndicator('cloud', () => 'Ichimoku Cloud', (on) => series.applyOptions({ visible: on }));
  return series;
}
