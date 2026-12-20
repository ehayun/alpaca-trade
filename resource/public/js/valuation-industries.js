// The industry list of the valuation screen: choose by industry or by sector, with an explanation of each one.
// The choice stays in the browser; the default is all industries.
import { api } from './common.js';
import { count } from './valuation-text.js';

const KEY = 'valuation-industries'; // the chosen ids; no key = all
const $ = (id) => document.getElementById(id);
const list = $('value-industry-list');
const search = $('value-industry-search');

let industries = [];
let chosen = new Set();

export const isAll = () => chosen.size === industries.length;
export const isChosen = (id) => chosen.has(id) || (id === '' && isAll()); // a company without an industry shows with all
export const chosenNames = () => industries.filter((i) => chosen.has(i.id)).map((i) => i.name);
const names = new Map();
export const industryName = (id) => names.get(id) ?? id;

function changed() {
  if (isAll()) localStorage.removeItem(KEY);
  else localStorage.setItem(KEY, JSON.stringify([...chosen]));
  paint();
  document.dispatchEvent(new Event('industries-changed')); // valuation.js
}

// paint shows the choice in the checkboxes and in the title.
function paint() {
  $('value-industry-summary').textContent = isAll() ? `תעשיות: הכל (${count(industries.length)})`
    : `תעשיות: ${count(chosen.size)} מתוך ${count(industries.length)}`;
  for (const group of list.children) {
    const boxes = [...group.querySelectorAll('[data-industry]')];
    for (const b of boxes) b.checked = chosen.has(b.dataset.industry);
    const on = boxes.filter((b) => b.checked).length;
    const sector = group.querySelector('.value-sector');
    sector.checked = on === boxes.length;
    sector.indeterminate = on > 0 && on < boxes.length;
  }
}

function el(tag, cls, text = '') {
  const e = document.createElement(tag);
  e.className = cls;
  e.textContent = text;
  return e;
}

// check builds a checkbox with its label; toggle gets the new state.
function check(id, text, cls, toggle) {
  const wrap = el('div', 'form-check');
  const box = el('input', 'form-check-input');
  box.type = 'checkbox';
  box.id = id;
  box.addEventListener('change', () => {
    toggle(box.checked);
    changed();
  });
  const label = el('label', `form-check-label ${cls}`, text);
  label.htmlFor = id;
  wrap.append(box, label);
  return { wrap, box, label };
}

const set = (ids, on) => ids.forEach((id) => (on ? chosen.add(id) : chosen.delete(id)));

function industryItem(i, n) {
  const { wrap, box, label } = check(`value-industry-${n}`, i.name, '', (on) => set([i.id], on));
  box.dataset.industry = i.id;
  wrap.dataset.search = `${i.name} ${i.id} ${i.text}`.toLowerCase();
  if (i.cyclical) {
    const badge = el('span', 'badge text-bg-secondary ms-1', 'מחזורית');
    badge.title = 'הרווח עולה ויורד עם המחזור. P/E נמוך מאוד מהרגיל יכול להיות שיא, ולא מציאה, ולכן הוא נבדק לפי רווח ממוצע של 5 שנים.';
    label.append(badge);
  }
  if (i.text) wrap.append(el('div', 'small text-body-secondary', i.text));
  const facts = el('div', 'small text-body-secondary');
  facts.dataset.facts = i.id;
  wrap.append(facts);
  return wrap;
}

function draw() {
  const sectors = Map.groupBy(industries, (i) => i.sectorName);
  let n = 0;
  list.replaceChildren(...[...sectors].map(([name, items], s) => {
    const group = el('div', 'mb-2');
    const { wrap, box } = check(`value-sector-${s}`, name, 'fw-medium', (on) => set(items.map((i) => i.id), on));
    box.classList.add('value-sector');
    const body = el('div', 'ms-4');
    body.append(...items.map((i) => industryItem(i, n++)));
    group.append(wrap, body);
    return group;
  }));
  showFacts(null);
}

// showFacts writes the number of companies, and after a screen the medians, under each industry.
export function showFacts(result) {
  const byId = new Map(industries.map((i) => [i.id, i]));
  for (const div of list.querySelectorAll('[data-facts]')) {
    const id = div.dataset.facts;
    const g = result?.groups[id];
    const companies = g?.count ?? byId.get(id).count;
    const parts = companies ? [`${count(companies)} חברות`] : [];
    if (g) {
      parts.push(g.medianPE ? `חציון P/E ${g.medianPE.toFixed(1)}` : 'מעט חברות רווחיות: השוואה להיסטוריה של החברה בלבד');
      if (g.medianPS) parts.push(`חציון P/S ${g.medianPS.toFixed(1)}`);
    }
    div.textContent = parts.join(' · ');
  }
}

// loadIndustries gets the list; call it again when the data changed.
export async function loadIndustries() {
  ({ industries } = await api('/api/valuation/industries'));
  industries.forEach((i) => names.set(i.id, i.name));
  const known = new Set(industries.map((i) => i.id));
  let stored = null;
  try {
    stored = JSON.parse(localStorage.getItem(KEY));
  } catch { /* a broken value counts as no choice */ }
  chosen = Array.isArray(stored) ? new Set(stored.filter((id) => known.has(id))) : known;
  draw();
  paint();
}

search.addEventListener('input', () => {
  const q = search.value.trim().toLowerCase();
  for (const group of list.children) {
    const items = [...group.querySelectorAll('[data-search]')];
    for (const i of items) i.hidden = !i.dataset.search.includes(q);
    group.hidden = items.every((i) => i.hidden);
  }
});

// The buttons work on the industries that the search leaves.
const visible = () => [...list.querySelectorAll('[data-search]:not([hidden]) [data-industry]')].map((b) => b.dataset.industry);
$('value-industry-all').addEventListener('click', () => { set(visible(), true); changed(); });
$('value-industry-none').addEventListener('click', () => { set(visible(), false); changed(); });
