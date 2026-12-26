# Automatic trader on its own account: plan

Status: built, 26/12/26 (Eli: "סע"). Commit only; it runs on the server after a deploy, when the keys are there.

## What Eli asked (26/12/26)
- A new trading account that the app manages fully automatically.
- 1 hour after the open: a strategy scan (EliChTrade) on all stocks, on daily candles.
  - Each buy signal buys 2 shares, only if the account does not have the stock yet.
  - Each sell signal sells short 2 shares, only if the account did not sell it yet.
- A 4-hour scan: each signal does the same as a daily signal, but with 1 share.
- A position that has a profit of 5% closes. A position that has a loss of 5% closes.
- The records and the history are separate from the records of the other scans.

## Design (the defaults)
- **Account:** an account of its own, with the id `auto`. It trades the account of the keys that Eli gives, paper or live (Eli, 26/12/26). The keys tell which: Alpaca paper keys start with "PK", so they go to the paper URL, and other keys go to the live URL. The page shows which one it is. Keys `APCA_AUTO_API_KEY_ID` and `APCA_AUTO_API_SECRET_KEY`, on the server only. Eli puts them in the server's `.env`. When the keys are not there, the trader does not run.
  - It is not the account of the engine (`docs/auto-engine-plan.md`), and it is not the paper or the live account of the page.
  - The account switcher of the page shows it, so the existing tabs (positions, orders, chart) show what it does. Manual orders on it stay possible.
- **Scans:** the existing scanner (`scanner.Start`) runs with a new option `Trader: true`:
  - It runs as a test scan (`Test`): it writes nothing to the statistics, history or outcomes of the page.
  - It writes its own result and history to `data/auto/` (`scan-<day>.json`, `scan-<day>-h4-<time>.json`).
  - Its held positions come from the `auto` account.
  - It skips the excluded symbols, and it uses the same filters as the page: minimum volume and minimum quality (≥ 3 for a daily buy).
- **Times:** only 2 runs a day on this account (Eli, 26/12/26):
  - Daily: 1 hour after the open (10:30 New York), once a day. It uses today's open candle, as the page does.
  - 4 hours: right after the daily run ends, on the same day. The 4-hour candles are one series over the days; the start of the day does not matter (Eli, 26/12/26). The run uses the same 4-hour candles as the chart: a series from a fixed start (Eli's choice on 26/12/26, which replaces his earlier choice of rolling candles). See the last section. The run decides on the last closed 4-hour candle; the open one is not used, because it can still change.
  - A run waits when another scan runs (`waitForScan`).
- **Orders:**
  - A market order, day, with a bracket: take profit at entry +5% and stop loss at entry −5% (a short: −5% and +5%). Alpaca keeps the bracket; the server does not have to watch the price.
    - The bracket prices come from the last price before the order.
  - client_order_id: `auto-<day>-<daily|h4>-<symbol>`, so a second run on the same day does not buy again.
  - "Not bought yet" = there is no open position and no open order on the symbol in the `auto` account.
  - **One position for each stock (Eli, 26/12/26):** when the account has the stock, long or short, the trader ignores every signal on it, buy or sell, daily or 4 hours. An exit signal does not close a position; only the bracket (+5% / −5%) closes it.
  - A sell signal (the exit signal of the strategy) on a stock that the account does not have opens a short: 2 shares from the daily run, 1 from the 4-hour run.
  - A short only when Alpaca says that the stock is shortable and easy to borrow; else it writes "not shortable" to the log and skips.
- **Log:** `data/auto/log.jsonl`, one line for each decision: time, scan (daily or 4h), symbol, signal, shares, the order id or the reason it was skipped.
- **Screen:** a section "מסחר אוטומטי" in the side panel: the last runs and the log of decisions. The positions and the orders come from the existing tabs with the `auto` account.
- **Switch:** `trader.enabled` in `config.yaml`, and the trader runs only in the packed binary (on the server), as the other jobs do.

## Open questions
1. ~~Sell signal~~ and 2. ~~Daily and 4 hours on the same stock~~: answered, see "One position for each stock".
Answered on 26/12/26:
3. A position that closed at +5% or −5% can open again on a signal of a later day, not on the same day.
4. No limits on the account: no maximum of positions or orders, and no stop on a loss of the account. Only the profit or loss of each stock counts (the +5% / −5% bracket).
5. The account is the account of the keys; Eli gives a paper account.

## Files
- `internal/logic/trader/` (new): the run after each scan, the decisions, the orders and the log, with tests.
- `internal/logic/trade/accounts.go`: the `auto` account.
- `internal/logic/scanner/`: the `Trader` option and its result directory.
- `internal/controller/trader/` (new): `GET /api/trader/log`, and the schedule at startup.
- `manifest/config/config.yaml`: `trader: {enabled, dir, afterOpen: "60m", shares: {daily: 2, h4: 1}, takeProfitPct: 5, stopLossPct: 5}`.
- `resource/template/index.html`, a new `trader.js`: the section of the screen.
- README: the API and the keys.

## The 4-hour candles of the chart and the scanner (Eli, 26/12/26: "גם בגרף זה צריך להיות רצף")
Now (`docs/4h-timeframe.md`): 2 candles a day, 9:30-13:30 and 13:30-16:00. The store `data/h4` keeps these candles, not the 30-minute bars.

A series over the days: each candle is 8 half-hours of the regular session in a row (6.5 hours a day = 13 half-hours), so a candle can start on one day and end on the next.
- **Eli's choice (26/12/26): a series from a fixed start.** The candles are counted from a fixed half-hour (the open of 2 January 2025, 9:30 New York): candle n is the half-hours 8n to 8n+7 of the regular session after it. A closed candle does not change, and an old signal stays as it was. The last candle is not complete until its 8 half-hours end, so a run does not always get a candle that ends at the time of the run.
- The open candle shows on the chart as a temporary candle, as now.
- Short days: a short day has fewer half-hours; the count goes on over them.
- Old records (the 4-hour history, outcomes and ratings of before the change) stay as they are; their candle times are of the old candles.
- The store must keep the 30-minute bars, not the 4-hour candles: a new download of all stocks, about 2 to 3 hours in the background (as in the first download).
- The chart, the 4-hour scan, the combined scan and the automatic trader then use the same candles.

Files for this part: `internal/logic/market/h4.go` (the store keeps 30-minute bars, and the candles come from the count), `docs/4h-timeframe.md`, and the tests of the count over a change of day and a short day.
