// Live prices in the scanner list.
import { api, usd } from './common.js';
import { change, tradeTime } from './quote.js';

const MAX_PRICES = 100; // symbols per price request

// Live prices for the rows of the scanner list. On failure the scan-time close stays.
export async function refreshPrices(list, matches) {
  if (!matches.length) return;
  try {
    const prices = {};
    for (let i = 0; i < matches.length; i += MAX_PRICES) {
      const symbols = matches.slice(i, i + MAX_PRICES).map((m) => m.symbol).join(',');
      Object.assign(prices, (await api(`/api/prices?symbols=${encodeURIComponent(symbols)}`)).prices);
    }
    for (const tr of list.children) {
      const q = prices[tr.dataset.symbol];
      if (!q) continue;
      const price = tr.querySelector('.scan-price');
      price.querySelector('bdi').textContent = usd(q.price);
      tr.dataset.price = q.price; // scan-risk.js sets the stop from it
      const [text, cls] = change(q);
      for (const [t, c] of [[text, cls], [tradeTime(q), 'text-body-secondary']]) {
        const line = document.createElement('div');
        line.className = `small ${c}`;
        line.textContent = t;
        price.append(line);
      }
    }
  } catch (err) {
    console.warn('live prices:', err.message);
  }
}
