# Combined scan, 4 hours + daily: plan (built 24/12/26, v-4.4.68)

Eli asked on 24/12/26: a second scan of the EliChTrade strategy. It scans the daily and the 4-hour candles from the
open. A stock is a signal only when both have the same signal. Each 4-hour candle runs it again and adds the new
stocks. Each run is saved and gets the manual and the automatic rating.

## Rules (defaults)

- One run checks each stock of the strategy list on both candles: the daily candles (as the daily scan) and the
  4-hour candles from the store (as the 4-hour scan). It uses the same strategy code, `Strategy` and `applyState`.
- Same signal: a buy on both, or an exit on both. The kind of the buy (price cross or cloud break) can be different.
- Each side uses its own rules, as in its own scan: the cloud break is valid for 3 candles of that side, and a daily
  buy must have quality 3 or more (`scanner.minQuality`). The 4-hour side has no quality.
- The daily side during the day uses today's open candle (provisional), as the daily scan does now.
- Each run lists the stocks of that run. A stock found in an earlier run of the same day stays in the list of the
  day, with the time of the run that found it first.
- The exit of a held stock shows when both sides give an exit. When only one side gives it, it does not show here.
  The daily scan shows it.

## Times

Built: `first: 20m`, `every: 4h`, `afterClose: 25m` (the data is 16 minutes late; 5 minutes after the daily scan after the close). A normal day: 16:50, 20:50 and 23:25 Israel; a short day: 16:50 and 20:25. The run waits while another scan runs.

The 4-hour candles of a day: 9:30 to 13:30 and 13:30 to 16:00 New York time (16:30 to 20:30 and 20:30 to 23:00 in
Israel). The data is 16 minutes late.

- At the open: the first candles of the day (both open).
- 20 minutes after the first 4-hour candle closes: 13:50 New York, 20:50 Israel.
- 20 minutes after the close: 16:20 New York, 23:20 Israel. The two candles are closed.

On a short day (for example 24/12, close at 13:00 New York, 20:00 Israel) the 4-hour candles go on until the close
(Eli, 24/12/26): the first 4-hour candle ends at the close, and the run 20 minutes after the close (20:20 Israel)
checks it as a closed 4-hour candle. There is no run at 13:50. The open and the close of each day come from the Alpaca market calendar, as for the daily
scan. The times after them are a setting: `scanner.combined.schedule`.

## Saves and ratings

- The result: `data/scan-combined.json`. The history: `data/scan-history/<candle>-combined.json`, the key is the
  newest 4-hour candle.
- The manual rating (▲●▼ and reason) and the automatic rating (days 0, 1, 2 and 10) are the same as for the daily
  scan. The key of the rating gets a third kind, `combined`, beside daily and 4 hours.
- The entry price of the automatic rating is the price in the first run that showed the signal.

## Page

- A switch over the scan list: "יומי" / "משולב 4 שעות + יומי". The 4-hour scan of the daily kind stays by the chart time, as now. Each row also shows when a run of the day found it, and "האיתות כבר לא מתקיים" when the last run did not.
- The row shows both signals, for example "קנייה · יומי: פריצת ענן, איכות 4/5 · 4 שעות: חציית SMA 200".

## How it runs with the other scans

Only one scan runs at a time. The combined run waits until the daily automatic scan at the same time finishes, and
then runs. It does not replace the daily scan.

## Code (estimate)

- `internal/logic/scanner`: a `Combined` option, one run that gets the two candle sets for each chunk, and the
  schedule times.
- `outcomes` and `ratings`: the third kind in the key.
- API: `combined` in POST `/api/scan` and in the ratings and outcomes requests.
- Page: the switch and the two signals in the row. `scanner.js` is at 263 lines.

## Decisions (Eli, 24/12/26)

1. A buy on both sides is enough; the kind of the buy can be different.
2. The daily side during the day uses today's open candle.
3. A stock found earlier in the day stays in the list of the day.
4. Runs: from the open, every 4 hours, until the close (the run after the close included).
5. An exit shows only when both sides give an exit.
