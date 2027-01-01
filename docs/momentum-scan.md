# Momentum scan

The scan "מומנטום" in the strategy scanner (`internal/logic/scanner/momentum.go`, `momentum=true` in `POST /api/scan`). It uses closed daily candles only.

## Signal

- The close of the last closed day is at least 5% above the close of the day before.
- The volume of that day is more than 3 times the average volume of the 63 days before it.
- Not a plain stock by its name in the Alpaca asset list: funds, leveraged and inverse products, VIX products, warrants, rights and units are left out.

The stocks are those of the other scans: the whole market or a saved list ("סריקה על"), without the excluded stocks, with the same minimum volume. Manual only: no automatic scan, history, ratings or outcomes. Held stocks get no exit. The last scan is kept in `data/scan-momentum.json` (`scanner.momentum.resultFile`), and the statistics name it "momentum".

## Row

Under the buy signal: the change of the day, the volume against the 63-day average, the open of the signal day (the entry), a target of +8% and a stop of -20% from the close, and whether Alpaca has options of the stock. The buy button is that of the other scans.

## Backtest (01/01/27)

- 2021-2026, stocks over $5 with more than $10M traded and options: no version made a profit in every year. Profit factor 0.79 to 1.00.
- 2026 with +8% / -20%: an entry when the price came back to within 1% of the signal-day open, in the 3 days after the signal, was the best entry, at about 0% a trade before commissions. An entry at the signal close, or at 2% above it, lost.
- A stock already held gets no second buy in the backtest. The scan shows every signal.
