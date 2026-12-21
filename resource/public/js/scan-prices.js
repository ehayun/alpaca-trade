// Live prices in the scanner list.
import { api, orderPrice } from './common.js';
import { change, tradeTime } from './quote.js';

const MAX_PRICES = 100; // symbols per price request

// The scan close is for display only. Only a successful trade lookup can set a stop.
const requests = new WeakMap();
export async function refreshPrices(rows) {
  const request = {};
  for (const tr of rows) {
    requests.set(tr, request);
    delete tr.dataset.quote;
  }
  for (let i = 0; i < rows.length; i += MAX_PRICES) {
    const group = rows.slice(i, i + MAX_PRICES);
    const symbols = group.map((tr) => tr.dataset.symbol).join(',');
    let prices;
    try {
      ({ prices } = await api(`/api/prices?symbols=${encodeURIComponent(symbols)}`));
    } catch (err) {
      console.warn('live prices:', err.message);
      continue;
    }
    for (const tr of group) {
      if (!tr.isConnected || requests.get(tr) !== request) continue;
      const q = prices[tr.dataset.symbol];
      if (!(q?.price > 0) || !Number.isFinite(Date.parse(q.time))) continue;
      const price = tr.querySelector('.scan-price');
      const value = price.querySelector('bdi');
      value.textContent = orderPrice(q.price);
      price.replaceChildren(value);
      tr.dataset.quote = q.price;
      const [text, cls] = change(q);
      for (const [t, c] of [[text, cls], [tradeTime(q), 'text-body-secondary']]) {
        const line = document.createElement('div');
        line.className = `small ${c}`;
        line.textContent = t;
        price.append(line);
      }
    }
  }
}
