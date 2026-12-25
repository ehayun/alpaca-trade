// Excluded symbols: a symbol leaves all lists and the scanner does not scan it any more. It can be restored to the
// scans; the items that left the lists do not come back. The excluded symbols load the first time the Lists tab opens.
import { api, showMessage, hideMessage } from './common.js';

const TEXT = {
  confirm: (s) => `להוציא את ${s} מכל הרשימות ומהסריקה?\nהשורות של המניה יימחקו מכל הרשימות. החזרה לסריקה לא מחזירה אותן.`,
  excluded: (s) => `${s} הוצאה מכל הרשימות ומהסריקה.`,
  restored: (s) => `${s} תיסרק שוב.`,
  restoreLabel: (s) => `החזר את ${s} לסריקה`,
};
const $ = (id) => document.getElementById(id);
const msg = $('lists-msg');
const box = $('excluded-list');
const form = $('excluded-add');
let loaded = false;

function draw(symbols) {
  loaded = true;
  $('excluded-count').textContent = symbols.length;
  $('excluded-none').hidden = symbols.length > 0;
  box.replaceChildren(...symbols.map((s) => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'btn btn-sm btn-outline-secondary py-0';
    btn.dir = 'ltr';
    btn.textContent = `${s} ✕`;
    btn.title = btn.ariaLabel = TEXT.restoreLabel(s);
    btn.addEventListener('click', () => run(async () => {
      draw((await api(`/api/lists/excluded?${new URLSearchParams({ symbol: s })}`, { method: 'DELETE' })).symbols);
      showMessage(msg, TEXT.restored(s), 'info');
    }));
    return btn;
  }));
}

async function run(action) {
  hideMessage(msg);
  try {
    await action();
  } catch (err) {
    showMessage(msg, err.message);
  }
}

function exclude(symbol) {
  symbol = symbol.trim().toUpperCase();
  if (!symbol || !window.confirm(TEXT.confirm(symbol))) return;
  run(async () => {
    draw((await api('/api/lists/excluded', { method: 'POST', body: JSON.stringify({ symbol }) })).symbols);
    document.dispatchEvent(new Event('lists-changed')); // lists.js loads the lists again
    showMessage(msg, TEXT.excluded(symbol), 'info');
    form.reset();
  });
}

document.addEventListener('exclude-symbol', (e) => exclude(e.detail)); // a row of a list (lists.js)
form.addEventListener('submit', (e) => {
  e.preventDefault();
  exclude(form.elements.symbol.value);
});
$('tab-lists').addEventListener('click', () => {
  if (!loaded) run(async () => draw((await api('/api/lists/excluded')).symbols));
});
