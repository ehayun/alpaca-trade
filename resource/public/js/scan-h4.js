// The download of the 4-hour candles: how many stocks a 4-hour scan can check now. It shows only until all are there.
import { api, num } from './common.js';
import { frame } from './chart-time.js';

const POLL_MS = 30000;
const line = document.getElementById('scan-h4');
let timer = 0;
let active;

async function show() {
  clearTimeout(timer);
  active?.abort();
  if (frame() !== '4h') {
    line.hidden = true;
    return;
  }
  // Schedule the next check before the request so a failure or a slow response cannot stop updates.
  active = new AbortController();
  const { signal } = active;
  timer = setTimeout(show, POLL_MS);
  try {
    const p = await api('/api/scan/h4', { signal });
    if (signal.aborted) return;
    line.hidden = p.ready >= p.total;
    if (line.hidden) {
      clearTimeout(timer);
      return;
    }
    line.textContent = `נתוני 4 שעות יורדים ברקע: ${num(p.ready)} מתוך ${num(p.total)} מניות. לשלושת המצבים הראשונים: ${num(p.indexReady)} מתוך ${num(p.indexTotal)}. הסריקה בודקת רק מניות שירדו.`;
  } catch (err) {
    if (signal.aborted) return;
    if (err.code === 401) clearTimeout(timer);
    console.warn('4-hour candles:', err.message);
  }
}

document.querySelectorAll('[name=chart-tf]').forEach((t) => t.addEventListener('change', show));
show();
