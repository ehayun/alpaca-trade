// The list of indicators under the chart: a checkbox for each, to show or hide it.
// The choices are kept in this browser. They change the chart only, not the scanner.
const KEY = 'chart-indicators';
const box = document.getElementById('chart-indicators');
const items = []; // { id, label, on, apply }
// the order of the list; the modules add their rows in the order they load
const ORDER = ['average0', 'average1', 'average2', 'average3', 'cloud', 'volume', 'macd', 'kell', 'wave3'];
let onChange = () => {};

function read() {
  try {
    return JSON.parse(localStorage.getItem(KEY)) ?? {};
  } catch {
    return {}; // not JSON: the defaults
  }
}
const saved = read();

// isShown tells if the indicator with this id shows.
export const isShown = (id) => items.find((x) => x.id === id)?.on ?? false;

// addIndicator adds a row to the list. label is a function, for a name that can change; apply(on) shows or hides
// it, now and after each change; byDefault is the choice when the browser has none.
export function addIndicator(id, label, apply, byDefault = true) {
  const item = { id, label, apply, on: typeof saved[id] === 'boolean' ? saved[id] : byDefault };
  items.push(item);
  items.sort((a, b) => ORDER.indexOf(a.id) - ORDER.indexOf(b.id));
  apply(item.on, true);
  renderIndicators();
}

// onIndicators runs after a checkbox changes, e.g. to draw the legend again.
export function onIndicators(f) {
  onChange = f;
}

// renderIndicators draws the list again, for names that changed.
export function renderIndicators() {
  box.replaceChildren(...items.map((x) => {
    const div = document.createElement('div');
    div.className = 'form-check form-check-inline mb-0';
    const input = document.createElement('input');
    Object.assign(input, { type: 'checkbox', className: 'form-check-input', id: `indicator-${x.id}`, checked: x.on });
    input.addEventListener('change', () => {
      x.on = input.checked;
      localStorage.setItem(KEY, JSON.stringify(Object.fromEntries(items.map((y) => [y.id, y.on]))));
      x.apply(x.on, false);
      onChange();
    });
    const label = document.createElement('label');
    Object.assign(label, { className: 'form-check-label', htmlFor: input.id, textContent: x.label() });
    div.append(input, label);
    return div;
  }));
}
