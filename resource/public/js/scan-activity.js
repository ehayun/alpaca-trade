// The sort of the active-trading scan: by dollar volume (as the server sends it), or by the daily range.
const sortBtn = document.getElementById('scan-activity-sort');
const TEXT = { dollars: 'מיין לפי טווח יומי', range: 'מיין לפי מחזור' };
let by = 'dollars';
let rows = () => [];

sortBtn.addEventListener('click', () => {
  by = by === 'dollars' ? 'range' : 'dollars';
  sortBtn.textContent = TEXT[by];
  const list = rows();
  list.sort((a, b) => b.value[by] - a.value[by]);
  list[0]?.tr.parentElement.append(...list.map((r) => r.tr));
});

// showActivity shows the button for a finished scan of this kind; list is the table body with a row per match.
export function showActivity(s, list) {
  by = 'dollars';
  sortBtn.textContent = TEXT[by];
  sortBtn.hidden = !s.activity || !s.matches.length;
  const bySymbol = Object.fromEntries(s.matches.filter((m) => m.activity).map((m) => [m.symbol, m.activity]));
  rows = () => [...list.children].filter((tr) => bySymbol[tr.dataset.symbol]).map((tr) => ({ tr, value: bySymbol[tr.dataset.symbol] }));
}

// A new scan, or another kind, clears the list.
const hide = () => { sortBtn.hidden = true; };
document.getElementById('scan-btn').addEventListener('click', hide);
document.querySelectorAll('[name=scan-kind]').forEach((r) => r.addEventListener('change', hide));
