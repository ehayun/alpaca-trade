// Search by symbol in the scanner list.
import { filterRows, setSearch } from './notes.js';

const $ = (id) => document.getElementById(id);
const list = $('scan-list');
const search = $('scan-search');
let lastQuery = '';

// filterScan hides the rows that do not match. A hidden row is not selected any more, so "send selected"
// never sends an order that does not show.
export function filterScan() {
  for (const tr of list.children) setSearch(tr, tr.dataset.symbol, []);
  filterRows(list, search);
  for (const box of list.querySelectorAll('tr[hidden] .scan-select:checked')) box.checked = false;
  $('scan-search-empty').hidden = !list.children.length || !!list.querySelector('tr:not([hidden])');
  lastQuery = search.value;
}

// If an input event does not reach the field, check the value again on key release or commit.
export function initSearch(onChange) {
  function update() {
    if (search.value === lastQuery) return;
    filterScan();
    onChange();
  }
  for (const event of ['input', 'keyup', 'change', 'search']) search.addEventListener(event, update);
}
