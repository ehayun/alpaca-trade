// The repeated scan (docs/scan-repeat-plan.md): it runs on the server with the settings of the moment it was
// turned on. The page asks for its state each minute, and shows a browser notification for its new signals.
import { api, dateTime, showMessage, hideMessage, openSymbol } from './common.js';
import { frameOf, scanFrame, FRAME_NAME } from './chart-time.js';
import { scanName } from './scanner-text.js';
import { scanList } from './scan-source.js';

const POLL_MS = 60000;
const SEEN = 'scan-repeat-seen'; // the ID of the last alert that this browser showed
const SIGNAL = { buy: 'קנייה', exit: 'מכירה' };
const btn = document.getElementById('scan-repeat');
const line = document.getElementById('scan-repeat-line');
const msg = document.getElementById('scan-msg');
let on = false;
// The permission of the browser; a browser without notifications (Safari on an iPhone) counts as refused.
const permission = () => ('Notification' in window ? Notification.permission : 'denied');

const kind = () => document.querySelector('[name=scan-kind]:checked').value;

// The settings of a scan now, as the body of "סרוק עכשיו" (scanner.js).
function settings() {
  const k = kind();
  return {
    minVolume: Number(document.getElementById('scan-min-volume').value),
    combined: k === 'combined', trend: k === 'trend', momentum: k === 'momentum', activity: k === 'activity',
    list: scanList(),
    ...scanFrame(k === 'daily'),
  };
}

// e.g. "מחזורית: שעה · אסטרטגיית EliChTrade · כל השוק · הבאה 05.01.2027, 17:47"
function text(st) {
  const s = st.settings;
  const name = s.combined ? 'משולב 4 שעות + יומי' : scanName(s);
  const tf = s.combined || s.trend || s.momentum || s.activity ? '' : `${FRAME_NAME[frameOf(s)]} · `;
  const next = st.next ? ` · הבאה ${dateTime(st.next)}` : '';
  const last = st.lastRun ? ` · אחרונה ${dateTime(st.lastRun)}` : '';
  return `מחזורית: ${tf}${name} · ${s.list || 'כל השוק'}${next}${last}`;
}

function render(st) {
  on = st.on;
  btn.classList.toggle('btn-primary', on);
  btn.classList.toggle('btn-outline-primary', !on);
  btn.setAttribute('aria-pressed', String(on));
  btn.textContent = on ? 'עצור סריקה מחזורית' : 'סריקה מחזורית';
  line.hidden = !on;
  if (on) line.textContent = text(st);
  if (permission() === 'denied' && on) line.textContent += ' · ההתראות חסומות: יש לאשר אותן בהגדרות האתר בדפדפן';
}

// notify shows the alerts that this browser did not show yet, in one notification. The first time it only
// remembers the last one, so an old list does not show.
function notify(st) {
  const seen = localStorage.getItem(SEEN);
  localStorage.setItem(SEEN, String(st.lastId));
  if (seen === null || permission() !== 'granted') return;
  const matches = st.alerts.filter((a) => a.id > Number(seen)).flatMap((a) => a.matches);
  if (!matches.length) return;
  const n = new Notification(`סריקה מחזורית: ${matches.length} איתותים חדשים`, {
    body: matches.map((m) => `${m.symbol} - ${SIGNAL[m.signal] ?? m.signal}`).join(', '),
    tag: 'scan-repeat',
  });
  n.onclick = () => {
    window.focus();
    openSymbol(matches[0].symbol);
  };
}

// poll does not use api(): at the end of the login it must not send a page that nobody uses to the login page.
// It stops, and tells it; the scan on the server goes on.
async function poll() {
  try {
    const res = await fetch('/api/scan/repeat');
    if (res.status === 401) {
      clearInterval(timer);
      line.hidden = false;
      line.textContent = 'ההתחברות הסתיימה, ולכן אין התראות. הסריקה המחזורית ממשיכה בשרת. התחברו מחדש כדי לקבל התראות.';
      return;
    }
    const body = await res.json();
    if (body.code !== 0) throw new Error(body.message);
    render(body.data);
    notify(body.data);
  } catch (err) {
    console.warn('repeated scan:', err.message);
  }
}

btn.addEventListener('click', async () => {
  btn.disabled = true;
  hideMessage(msg);
  try {
    if (!on && permission() === 'default') await Notification.requestPermission();
    const st = await api('/api/scan/repeat', { method: 'POST', body: JSON.stringify(on ? { on: false } : { on: true, ...settings() }) });
    localStorage.setItem(SEEN, String(st.lastId)); // the alerts before the start are old
    render(st);
  } catch (err) {
    showMessage(msg, err.message);
  } finally {
    btn.disabled = false;
  }
});

const timer = setInterval(poll, POLL_MS);
poll();
