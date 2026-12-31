// The "גל 3" indicator on the price chart (docs/elliott-wave3.md): the setups of Elliott waves 1 and 2 (for wave 3)
// and 1 to 4 (for wave 5), past ones too, and their levels. The server finds them (/api/bars with wave3=true). Its row is off by default.
import { chartTime } from './chart-time.js';
import { addIndicator, isShown } from './chart-indicators.js';

const LWC = window.LightweightCharts;
const BLUE = '#2962FF';
const RED = '#D32F2F';
const GRAY = '#9E9E9E';
const LEVELS = [ // the dashed lines of a setup, from its start to its end
  { key: (w) => w.trigger, color: BLUE, lineStyle: LWC.LineStyle.Dashed },
  { key: (w) => w.targets[0], color: 'rgba(41, 98, 255, 0.55)', lineStyle: LWC.LineStyle.Dotted },
  { key: (w) => w.targets[1], color: 'rgba(41, 98, 255, 0.55)', lineStyle: LWC.LineStyle.Dotted },
  { key: (w) => w.targets[2], color: 'rgba(41, 98, 255, 0.55)', lineStyle: LWC.LineStyle.Dotted },
  { key: (w) => w.reset, color: RED, lineStyle: LWC.LineStyle.Dashed },
];
const help = document.getElementById('chart-wave3-help');
help.textContent = 'גלי אליוט: 0-1 = גל 1, 1-2 = גל 2 (תיקון של 38.2% עד 78.6%, בלי לרדת מתחת ל-0). '
  + 'קו כחול מקווקו = Trigger (השיא של גל 1), "→3" = סגירה מעליו. קווים מנוקדים = T1, T2, T3 (השפל של גל 2 ועוד פי 1, 1.618, 2.618 מגל 1). '
  + 'קו אדום = Reset (השפל של גל 2), ✕ = סגירה מתחתיו. '
  + '2-3 = גל 3 (מעל השיא של גל 1 וארוך מגל 1), 3-4 = גל 4 (תיקון של 23.6% עד 50% מגל 3, מעל השיא של גל 1). '
  + 'לגל 5: Trigger = השיא של גל 3 ("→5" = סגירה מעליו), T1-T3 = השפל של גל 4 ועוד פי 0.618, 1, 1.618 מגל 1, Reset = השיא של גל 1. '
  + 'אחרי "→3" הקו ממשיך ל-3 ול-4, ואחרי "→5" ל-5. 3 ו-4 באפור = גל 4 לא עומד בכללים, ואין ספירה לגל 5. '
  + 'נקודת מפנה מסומנת רק 6 נרות אחריה.';

let chart = null;
let options = {};
let added = []; // the series of the last setups
let markers = null;
let marks = [];

// initWave3 adds the row in the list; onToggle runs after a change there, to load the chart again.
export function initWave3(c, opts, onToggle) {
  chart = c;
  options = opts;
  addIndicator('wave3', () => 'גל 3', (on, first) => {
    help.hidden = !on;
    if (!first) onToggle();
  }, false);
}

// wave3Param is the part of the /api/bars query.
export const wave3Param = () => (isShown('wave3') ? '&wave3=true' : '');

// setWave3 draws the setups of /api/bars up to the last candle that shows; without them, nothing.
export function setWave3(waves, candles, tf) {
  added.forEach((s) => chart.removeSeries(s));
  added = [];
  marks = [];
  const times = candles.map((c) => c.time);
  const last = times.at(-1);
  const t = (time) => (time && tf === '4h' ? chartTime(time) : time);
  for (const w of waves ?? []) {
    const from = t(w.from);
    if (!last || from > last || from < times[0]) continue; // a setup that starts before the chart crowds its left edge
    const end = t(w.end) && t(w.end) <= last ? t(w.end) : null;
    const line = chart.addSeries(LWC.LineSeries, { ...options, color: BLUE, lineWidth: 2 });
    const pts = w.points.map((p, i) => ({ time: t(p.time), value: p.value, i })).filter((p) => p.time >= times[0]); // no pivot left of the chart
    line.setData(pts.map(({ time, value }) => ({ time, value })));
    LWC.createSeriesMarkers(line, pts.map(({ time, i }) => ({
      time, text: String(i), color: BLUE,
      position: i % 2 ? 'aboveBar' : 'belowBar', shape: i % 2 ? 'arrowDown' : 'arrowUp',
    })));
    added.push(line);
    const shown = (x) => x.wave === 5 && x.points[0].time === w.points[0].time; // a setup for wave 5 draws 3 and 4 itself
    if (w.after?.length && (w.wave === 5 || !waves.some(shown))) drawAfter(w, t, last);
    const span = times.filter((x) => x >= from && (!end || x <= end));
    for (const l of LEVELS) {
      const level = chart.addSeries(LWC.LineSeries, {
        ...options, color: l.color, lineStyle: l.lineStyle, lineWidth: 1, autoscaleInfoProvider: () => null, // far targets keep the scale
      });
      level.setData(span.map((time) => ({ time, value: l.key(w) })));
      added.push(level);
    }
    const crossed = t(w.crossed);
    if (crossed && crossed <= last) marks.push({ time: crossed, text: `→${w.wave || 3}`, position: 'belowBar', shape: 'arrowUp', color: BLUE });
    if (end && w.failed) marks.push({ time: end, text: '✕', position: 'aboveBar', shape: 'circle', color: RED });
  }
  render();
}

// drawAfter draws the pivots after a crossed setup: 5 in blue; 3 and 4 in gray, as no setup for wave 5 holds them.
function drawAfter(w, t, last) {
  const color = w.wave === 5 ? BLUE : GRAY;
  const pts = [w.points.at(-1), ...w.after].map((p) => ({ time: t(p.time), value: p.value })).filter((p) => p.time <= last);
  const line = chart.addSeries(LWC.LineSeries, { ...options, color, lineWidth: 2, autoscaleInfoProvider: () => null });
  line.setData(pts);
  LWC.createSeriesMarkers(line, pts.slice(1).map((p, i) => {
    const n = w.points.length + i;
    return { time: p.time, text: String(n), color, position: n % 2 ? 'aboveBar' : 'belowBar', shape: n % 2 ? 'arrowDown' : 'arrowUp' };
  }));
  added.push(line);
}

function render() {
  markers?.setMarkers(marks.toSorted((a, b) => a.time - b.time || String(a.time).localeCompare(String(b.time))));
}

// setWave3Series is called after each redraw with the new price series.
export function setWave3Series(s) {
  markers = LWC.createSeriesMarkers(s, []);
  render();
}
