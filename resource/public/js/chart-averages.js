// The moving averages of the price chart and their settings: type, period, color and width of each line.
// The width of the MACD signal line is set here too.
// The settings are kept in this browser, for each chart apart (ctx.key). They change the chart only, not the scanner.
import { average } from './chart-renko.js';

const LWC = window.LightweightCharts;
const TYPES = ['EMA', 'SMA', 'MD']; // MD: McGinley Dynamic
const TYPE_NAME = { MD: 'McGinley' };
const PERIOD = { min: 2, max: 400 }; // the same limits as in the server
const WIDTH = { min: 1, max: 4 }; // what the chart library draws

const dark = matchMedia('(prefers-color-scheme: dark)').matches;

// The defaults of a chart; another chart can give its own (ctx.averages), with a `down` on the 4th only.
// `down` is the color while the line does not rise (Pine: sma > sma[1]); without it the line has one color.
const DEFAULTS = [
  { type: 'EMA', period: 20, width: 2, color: '#CC79A7' },
  { type: 'EMA', period: 100, width: 2, color: '#009E73' },
  { type: 'EMA', period: 200, width: 2, color: dark ? '#DEE2E6' : '#495057' },
  { type: 'EMA', period: 200, width: 4, color: '#2962FF', down: '#D32F2F' }, // EMA since v-4.4.99 (Eli); a saved SMA stays
];
// The dash of each line is fixed, so the lines stay apart without relying on color.
const DASH = [LWC.LineStyle.Solid, LWC.LineStyle.Dashed, LWC.LineStyle.Dotted, LWC.LineStyle.Solid];

const inRange = (v, { min, max }) => Number.isInteger(v) && v >= min && v <= max;
const isColor = (v) => /^#[0-9a-f]{6}$/i.test(v);

// A saved value that is not valid gets its default.
function read(key, defaults) {
  let saved = [];
  try {
    saved = JSON.parse(localStorage.getItem(key)) ?? [];
  } catch { /* not JSON: use the defaults */ }
  return defaults.map((d, i) => {
    const s = saved[i] ?? {};
    return {
      type: TYPES.includes(s.type) ? s.type : d.type,
      period: inRange(s.period, PERIOD) ? s.period : d.period,
      width: inRange(s.width, WIDTH) ? s.width : d.width,
      color: isColor(s.color) ? s.color : d.color,
      ...(d.down && { down: isColor(s.down) ? s.down : d.down }),
    };
  });
}


// createAverages makes the averages of one chart; ctx is the context of the chart (chart.js), ind its list of indicators.
export function createAverages(ctx, { isShown, addIndicator, renderIndicators }) {
  const SIGNAL_KEY = ctx.key('chart-signal-width');
  const KEY = ctx.key('chart-averages');
  function readSignal() {
    const v = Number(localStorage.getItem(SIGNAL_KEY));
    return inRange(v, WIDTH) ? v : 2;
  }

  let signal = readSignal();
  const signalWidth = () => signal;

  let settings = read(KEY, ctx.averages ?? DEFAULTS);
  let lines = []; // one series per average
  let points = settings.map(() => []);

  // averagesParam is the list for /api/bars, e.g. "EMA20,SMA200,MD14".
  const averagesParam = () => settings.map((s) => s.type + s.period).join(',');

  // averageKeys are the legend items.
  const name = (s) => `${TYPE_NAME[s.type] ?? s.type} ${s.period}`;
  const averageKeys = () => settings
    .map((s, i) => [name(s), { color: s.color, lineStyle: DASH[i], lineWidth: s.width }])
    .filter((_, i) => isShown(`average${i}`));

  function paint() {
    settings.forEach((s, i) => {
      lines[i].applyOptions({ color: s.color, lineWidth: s.width });
      // The library paints the segment that starts at a point in that point's color, and Pine the segment
      // that ends at it. So each point gets the color of the step to the next one (the last point starts no segment).
      lines[i].setData(!s.down ? points[i] : points[i].map((p, j, all) => ({ ...p, color: all[j + 1]?.value > p.value ? s.color : s.down })));
    });
  }

  // setAverages draws the averages of /api/bars, which are in the order of averagesParam.
  function setAverages(averages) {
    points = averages.map((a) => a.points);
    paint();
  }

  // setRenkoAverages draws the averages on the closes of Renko bricks (chart-renko.js).
  function setRenkoAverages(bricks) {
    points = settings.map((s) => average(bricks, s.type, s.period));
    paint();
  }

  const body = ctx.id('averages-list');

  function input(type, value, label, onChange, attrs = {}) {
    const el = document.createElement('input');
    Object.assign(el, { type, className: `form-control form-control-sm${type === 'color' ? ' form-control-color' : ' scan-qty'}`, dir: 'ltr', ...attrs });
    el.value = value;
    el.setAttribute('aria-label', label);
    el.addEventListener('change', () => {
      const ok = el.checkValidity();
      el.classList.toggle('is-invalid', !ok);
      if (ok) onChange(type === 'number' ? Number(el.value) : el.value);
    });
    return el;
  }

  function typeButtons(i, set) {
    const group = document.createElement('div');
    group.className = 'btn-group btn-group-sm';
    group.dir = 'ltr';
    for (const type of TYPES) {
      const radio = document.createElement('input');
      Object.assign(radio, { type: 'radio', className: 'btn-check', name: `${ctx.p}average-type-${i}`, id: `${ctx.p}average-${i}-${type}`, checked: settings[i].type === type });
      radio.addEventListener('change', () => set('type', type));
      const label = document.createElement('label');
      label.className = 'btn btn-outline-secondary';
      label.htmlFor = radio.id;
      label.textContent = type;
      if (TYPE_NAME[type]) label.title = 'McGinley Dynamic';
      group.append(radio, label);
    }
    return group;
  }

  // initAverages adds the lines to the chart and fills the settings panel. onStyle runs after a change of color or
  // width, onReload after a change that needs new values from the server.
  function initAverages(chart, options, { onStyle, onReload }) {
    lines = settings.map((s, i) => chart.addSeries(LWC.LineSeries, { ...options, lineStyle: DASH[i] }));
    paint();
    lines.forEach((line, i) => addIndicator(`average${i}`, () => name(settings[i]), (on) => line.applyOptions({ visible: on })));

    const changed = (reload) => {
      paint();
      renderIndicators();
      onStyle();
      if (reload) onReload();
    };
    const signalRow = () => {
      const tr = document.createElement('tr');
      const name = document.createElement('th');
      Object.assign(name, { scope: 'row', colSpan: 3, className: 'fw-normal', textContent: 'קו Signal (9) של MACD' });
      const td = document.createElement('td');
      td.append(input('number', signal, 'קו Signal, עובי', (v) => {
        signal = v;
        localStorage.setItem(SIGNAL_KEY, v);
        onStyle();
      }, { ...WIDTH, step: 1, required: true }));
      tr.append(name, td);
      return tr;
    };
    const render = () => body.replaceChildren(...settings.map((s, i) => {
      const set = (key, value) => {
        settings[i][key] = value;
        localStorage.setItem(KEY, JSON.stringify(settings));
        changed(key === 'type' || key === 'period');
      };
      const name = `ממוצע ${i + 1}`;
      const colors = document.createElement('div');
      colors.className = 'd-flex gap-1';
      colors.append(input('color', s.color, `${name}, צבע${s.down ? ' בעלייה' : ''}`, (v) => set('color', v), { title: s.down ? 'בעלייה' : 'צבע' }));
      if (s.down) colors.append(input('color', s.down, `${name}, צבע בירידה`, (v) => set('down', v), { title: 'בירידה' }));
      const tr = document.createElement('tr');
      for (const el of [
        typeButtons(i, set),
        input('number', s.period, `${name}, תקופה`, (v) => set('period', v), { ...PERIOD, step: 1, required: true }),
        colors,
        input('number', s.width, `${name}, עובי`, (v) => set('width', v), { ...WIDTH, step: 1, required: true }),
      ]) {
        const td = document.createElement('td');
        td.append(el);
        tr.append(td);
      }
      return tr;
    }), signalRow());
    render();

    ctx.id('averages-reset').addEventListener('click', () => {
      const before = averagesParam();
      localStorage.removeItem(KEY);
      localStorage.removeItem(SIGNAL_KEY);
      settings = read(KEY, ctx.averages ?? DEFAULTS);
      signal = readSignal();
      render();
      changed(averagesParam() !== before);
    });
  }

  return { signalWidth, averagesParam, averageKeys, setAverages, setRenkoAverages, initAverages };
}
