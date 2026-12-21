// The download of the 4-hour candles: how many stocks a 4-hour scan can check now. It shows only until all are there.
import { api, num } from './common.js';
import { frame } from './chart-time.js';

const POLL_MS = 30000;
const line = document.getElementById('scan-h4');
let timer = 0;

async function show() {
  clearTimeout(timer);
  if (frame() !== '4h') {
    line.hidden = true;
    return;
  }
  try {
    const p = await api('/api/scan/h4');
    const left = p.ready < p.total;
    line.hidden = !left || frame() !== '4h';
    line.textContent = `נתוני 4 שעות יורדים ברקע: ${num(p.ready)} מתוך ${num(p.total)} מניות. לשלושת המצבים הראשונים: ${num(p.indexReady)} מתוך ${num(p.indexTotal)}. הסריקה בודקת רק מניות שירדו.`;
    if (left && frame() === '4h') timer = setTimeout(show, POLL_MS);
  } catch (err) {
    console.warn('4-hour candles:', err.message);
  }
}

document.querySelectorAll('[name=chart-tf]').forEach((t) => t.addEventListener('change', show));
show();
