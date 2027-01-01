// The source of a scan: the whole market, or a saved list of the lists tab (all its stocks, no volume limit, not
// saved). The choice, the kind of the scan and whether the explanation shows are kept in this browser.
import { api } from './common.js';

const KEY = 'scan-source';
const HELP_KEY = 'scan-help';
const select = document.getElementById('scan-source');
const volume = document.getElementById('scan-min-volume');

function saved() {
  try {
    return JSON.parse(localStorage.getItem(KEY)) ?? {};
  } catch {
    return {}; // not JSON: the defaults
  }
}
const keep = () => localStorage.setItem(KEY, JSON.stringify({
  kind: document.querySelector('[name=scan-kind]:checked').value, list: select.value,
}));
const sync = () => { volume.disabled = select.value !== ''; };

// scanList is the name of the chosen list; empty = the whole market.
export const scanList = () => select.value;

// loadLists fills the choice with the saved lists; a list that is gone falls back to the whole market.
async function loadLists(want = select.value) {
  const { lists } = await api('/api/lists');
  const names = lists.map((l) => l.name).join('\n');
  if (names === select.dataset.names && want === select.value) return; // no change: an open choice stays open
  select.dataset.names = names;
  select.replaceChildren(new Option('כל השוק', ''), ...lists.map(({ name }) => new Option(name, name)));
  select.value = lists.some((l) => l.name === want) ? want : '';
  sync();
}

// initSource sets the kept kind of the scan, before the saved scan of that kind is offered.
export function initSource() {
  const { kind, list } = saved();
  const radio = document.getElementById(`scan-kind-${kind}`);
  if (radio) radio.checked = true; // a kind that was removed falls back to the default
  document.querySelectorAll('[name=scan-kind]').forEach((r) => r.addEventListener('change', keep));
  select.addEventListener('change', () => { sync(); keep(); });
  select.addEventListener('focus', () => loadLists().catch(() => {})); // lists made since the page opened
  loadLists(list).catch(() => {});
  initHelp();
}

// initHelp hides the explanation of the strategy, and its button shows it; hidden by default.
function initHelp() {
  const panel = document.getElementById('panel-scan');
  const toggle = document.getElementById('scan-help-toggle');
  const show = (on) => {
    panel.classList.toggle('hide-help', !on);
    toggle.textContent = on ? 'הסתר הסבר' : 'הצג הסבר';
    toggle.setAttribute('aria-expanded', on);
  };
  show(localStorage.getItem(HELP_KEY) === '1');
  toggle.addEventListener('click', () => {
    const on = panel.classList.contains('hide-help');
    localStorage.setItem(HELP_KEY, on ? '1' : '0');
    show(on);
  });
}
