// Search by symbol in the scanner list.
import { filterRows, setSearch } from './notes.js';

const $ = (id) => document.getElementById(id);
const list = $('scan-list');
const search = $('scan-search');

// filterScan hides the rows that do not match. A hidden row is not selected any more, so "send selected"
// never sends an order that does not show.
export function filterScan() {
  for (const tr of list.children) setSearch(tr, tr.dataset.symbol, []);
  filterRows(list, search);
  for (const box of list.querySelectorAll('tr[hidden] .scan-select:checked')) box.checked = false;
  $('scan-search-empty').hidden = !list.children.length || !!list.querySelector('tr:not([hidden])');
}

// initSearch calls onChange after each change of the search text.
export function initSearch(onChange) {
  search.addEventListener('input', () => {
    filterScan();
    onChange();
  });
}
