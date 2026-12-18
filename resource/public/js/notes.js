// Notes on orders: the note cells of the trade tables, the edit of one note, and the search by symbol or note.
import { api, usd } from './common.js';

const SIDE = { buy: 'קנייה', sell: 'מכירה' };
export const NOTE_FAILED = 'הפקודה נשלחה, אבל ההערה לא נשמרה. אפשר להוסיף אותה בלשונית "פקודות".';

// noteDay turns YYYY-MM-DD into DD/MM/YY.
export const noteDay = (day) => day.split('-').reverse().map((s) => s.slice(-2)).join('/');

// notesCell lists the notes of a row that sums many orders (a position or a past stock).
export function notesCell(notes) {
  const td = document.createElement('td');
  td.className = 'note-cell';
  td.append(...notes.map((n) => {
    const div = document.createElement('div');
    div.textContent = n.text;
    div.title = `${SIDE[n.side] || n.side} ${noteDay(n.day)}`;
    return div;
  }));
  return td;
}

// editNoteCell shows the note of one order; a click changes it. onError gets the message of a failed save.
export function editNoteCell(order, onError) {
  const td = document.createElement('td');
  td.className = 'note-cell';
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'btn btn-link btn-sm p-0 text-start';
  btn.textContent = order.note || 'הוסף הערה';
  btn.setAttribute('aria-label', `הערה לפקודה ${order.symbol}: ${order.note || 'אין'}`);
  btn.addEventListener('click', async (e) => {
    e.stopPropagation(); // edit only, do not open the symbol
    const note = prompt(`הערה לפקודה ${order.symbol} (ריק = מחיקה)`, order.note);
    if (note === null || note.trim() === order.note) return;
    btn.disabled = true;
    try {
      await api(`/api/orders/${encodeURIComponent(order.id)}/note`, { method: 'PUT', body: JSON.stringify({ note }) });
      document.dispatchEvent(new Event('orders-changed')); // trade.js reloads all the tables
    } catch (err) {
      onError(err.message);
      btn.disabled = false;
    }
  });
  td.append(btn);
  return td;
}

// setSearch keeps the text a row is found by: the symbol and its notes.
export function setSearch(tr, symbol, notes) {
  tr.dataset.search = [symbol, ...notes].join('\n').toLowerCase();
}

// filterRows hides the rows that do not contain the search text.
export function filterRows(body, search) {
  const q = search.value.trim().toLowerCase();
  for (const tr of body.children) tr.hidden = !tr.dataset.search.includes(q);
}

// showTotal sums the profit/loss (data-pl) of the rows the search leaves.
export function showTotal(body, el) {
  const total = [...body.children].reduce((sum, tr) => (tr.hidden ? sum : sum + Number(tr.dataset.pl)), 0);
  el.textContent = usd(total);
  el.className = total >= 0 ? 'text-up' : 'text-down';
}
