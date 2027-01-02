# Plan: active-trading scan, 1-hour and 15-minute charts, scans by the chart time frame

Status: built on 02/01/27 (v-4.4.96), with the defaults of the plan (Eli: "לך עם ההנחות שלך וסע"). The badge "קנייה" does not show on the rows of the active-trading scan.

## 1. Scan "מסחר ער" (active trading)

A fifth scan type. It gives the same table as the S&P 500 check of 02/01/27.

- For each stock, over the last 20 closed daily candles: the average dollar volume, the average share volume, the average daily range ((high - low) / close, in %), and the last close.
- A stock is in the list when its dollar volume is at least the minimum volume of the scanner (the existing field, in millions of dollars a day).
- The list is sorted by dollar volume. A sort button in the table header changes it to the daily range.
- It shows the top 30.
- The stocks are the whole market or a saved list ("סריקה על"), as in the other scans. The S&P 500 is not a separate choice; save it as a list if you need it.
- Daily candles only, manual only, no ratings, no signal. The buy button is as in the other scans.
- The data is the daily candles that the scan already loads, so it needs no new download.

## 2. Chart: 1 hour and 15 minutes, in a dropdown

- The three buttons "יומי / שבועי / 4 שעות" change to one dropdown: 15 דקות, שעה, 4 שעות, יומי, שבועי. It is a Bootstrap `form-select`, as "סריקה על". The choice is kept in the browser, as now.
- **1 hour:** built from the 30-minute store that the 4-hour candles already use (`data/h4-30m`: 4,464 stocks, one year, 763 MB on the server). Two 30-minute candles make one hour, from the open, in regular hours only. No new download.
- **15 minutes:** there is no 15-minute store. The chart gets the 15-minute bars from Alpaca when you open the stock: 60 trading days, about 1,560 candles, a few calls, about 2 to 3 seconds. They are not kept.
- The provisional candle and the latest price work as in the 4-hour chart.
- The Alpaca data of the last 15 minutes is late (SIP, free plan). On a 15-minute chart this means that the last candle or two are missing, or are shown as provisional. The chart says this under the candles.

## 3. Scans by the chart time frame

"לפי זמן הגרף" scans with the time frame of the chart:

| Scan | Daily | 4 hours | 1 hour | 15 minutes |
|---|---|---|---|---|
| Strategy (EliChTrade) | yes | yes (now) | yes | yes, lists only |
| 4 hours + daily combined | daily and 4 hours only, no change | | | |
| Weekly + daily trend | daily only, no change | | | |
| Momentum | daily only, no change | | | |
| Active trading | daily only | | | |

- **1 hour on the whole market:** from the 30-minute store, as the 4-hour scan. The time is as a 4-hour scan now.
- **15 minutes on a saved list only.** The whole market needs a 15-minute store: a download of about 5 to 6 hours at 150 calls a minute, and about 1.5 GB. For a list of up to 100 stocks the scan gets the bars when it runs (about 1 to 2 minutes).
- **Quality score:** daily only, as now. 1-hour and 15-minute buys show no quality, as the 4-hour buys.
- **The 16-minute data delay:** a 15-minute scan sees the candle before the last one as the last closed candle. The scan text says this.
- The automatic scans and the automatic trader do not change: daily and combined, paper account.

## Files

- `internal/logic/market/`: 1-hour candles from the 30-minute store (as `toH4`); 15-minute bars from Alpaca for one stock and for a list.
- `internal/logic/market/market.go`, `internal/controller/market/market.go`, `api/market/v1/market.go`: a time frame field (`tf`: 15m, 1h, 4h, day, week) in place of `weekly` and `h4`. The old fields stay for saved links.
- `internal/logic/scanner/scanner.go`, `internal/controller/scanner/scanner.go`, `api/scanner/v1/scanner.go`: the time frame of the scan; `activity.go` (new) with its test.
- `internal/model/model.go`: `ScanMatch.Activity` (dollar volume, shares, range) and `ScanStatus.Activity`, `ScanStatus.Frame`.
- `resource/template/index.html`: the dropdown, the fifth scan type and its help text, and the version bump.
- `resource/public/js/chart.js`, `chart-time.js`, `scanner.js` (at 300 lines: the time-frame code moves out to `scan-frame.js`), `scanner-text.js`, and a new `scan-activity.js` for the columns and the sort.
- `docs/` and `README.md`.

## Open questions

1. Active trading: 20 days, the top 30, and the scanner minimum volume as the filter. Are these right?
2. 15 minutes: a scan of saved lists only (my recommendation), or a 15-minute store for the whole market (5 to 6 hours of download, about 1.5 GB)?
3. The 15-minute chart: 60 trading days. Is this enough?
