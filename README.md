# Alpaca stock app

Hebrew (RTL) web app for US stocks: daily price charts and **paper** trading through Alpaca.

- Price history: enter a symbol and a number of days (1 to 3650); candlestick chart by default, with OHLC bars and line as alternatives. Four moving averages of the close are drawn on every chart type: by default EMA 20, 100 and 200, and SMA 200 as a thick line (blue when rising, red when not). The type (EMA or SMA), period, color and width of each, and the width of the MACD signal line, are set above the chart, kept in the browser, and can go back to the defaults; the scanner does not use them. The chart also shows the Ichimoku cloud (9, 26, 52, shift 26) without its lines: blue when span A is on top, red when span B is, also 25 candles ahead; the server fetches ~4 years of extra history so the EMAs match a full-history calculation. Volume bars (blue on a rise, orange on a fall) show at the bottom of the price pane. A pane below the price shows MACD (12, 26, 9): MACD line, signal line and histogram. The list "אינדיקטורים" under the chart has a checkbox for each of the four averages, the cloud, the volume and MACD, to show or hide it; the browser keeps the choices. A hidden MACD removes its pane.
- Paper trading: account summary, market and limit day orders, open positions, open and past orders, cancel of open orders. Closing a position cancels its stop loss first.
- Live account (real money), optional: with its keys in the environment, the top bar switches between the paper and the live account. The account summary, positions, orders, past stocks and trading are those of the selected account. Everything else is shared: charts, scanner, notes, watchlist and favorites. On the live account each order, cancel and close asks for a confirmation. The choice is kept per browser tab; a new tab starts on paper.
- Notes on orders: each order can have a note, which can be changed later; an order from the scanner without a note gets an automatic one. Positions, orders and past stocks show the notes and have a search by symbol or note. The notes are in `notes.file` (default `data/notes.json`, git-ignored): back it up.
- Lists tab: named lists of symbols. Create a list (empty or from a file), add symbols to a list by hand or from a file, remove symbols, delete a list. A file has symbols with commas, spaces or new lines between them (`NYSE:A` gives `A`), or is a CSV with a `Ticker` or `Symbol` column, such as a TradingView export. A symbol can have a date after it (`AAA,2026-12-18 15:00`, in Israel time when there is no zone), or from a `Time` or `Date` column, as in the TradingView alerts log; each symbol and date is a row, and a date first fills a row of the symbol that has none. When the chart shows a symbol that has dates in the selected list, a bell marks the candle of each date. Values that are not a symbol or a date are left out and shown. The app does not check that Alpaca knows a symbol. The lists are in `lists.file` (default `data/lists.json`, git-ignored): back it up.
- Latest price: the chart (header and dashed line), the info tab and the scanner rows show the newest trade of three Alpaca feeds (`delayed_sip`, `iex`, `overnight`), also outside regular hours, with its time and the change from the last regular close. The last candle of the chart (daily or weekly) has that price too: an after-hours trade changes the candle of the day, and a night or pre-market trade adds a candle for the next trading day, with all the trading since the last regular close. Such a candle is provisional (purple), until Alpaca's daily bar, which has regular hours only, replaces it. The averages and MACD on the chart include it; scans use the daily bars only.
- Candle prices: a line above the chart shows the date, open, high, low, close and volume of the candle under the mouse, or of the last candle.
- Info tab: company data, today's price and the 5 latest headlines for the charted symbol, plus an on-demand Hebrew news summary by Claude (`claude-opus-5-5`, cached 15 minutes per symbol).
- Scanner (side panel): it has one scan, the strategy scan below. The other scan modes (close EMAs, SMA 200 color change, color change + MACD, seven indicators) were removed on 24/12/26. One quantity field sets the quantity of all rows. With the option "סטופ 1.5 ATR + סיכון 1% מההון" (on by default) the scanner checks the latest trade again before sending. It sets the stop 1.5 ATR (Wilder, 14 closed daily candles) from that price. It limits each order to 1% of equity in estimated risk at the rounded stop and 20% of equity in value. It skips the order if it cannot get the price or one share exceeds either limit. The order is an Alpaca OTO order, good till canceled, so the stop stays after the day. A row without a stop price is not sent. Each row shows its amount, quantity × price, under the quantity; the total of the selected rows shows under the button that sends them, buys and short sales apart. The scan leaves out a stock whose average daily volume of the last 20 trading days is below a limit in dollars (set in the panel per scan; the default comes from `scanner.minVolume`, 5 million; 0 = no limit). A search field filters the results by symbol; a hidden row is never sent. Click a symbol to load its chart and info. Prices are split-adjusted. Each row shows the live price and the volume of the last candle against the average of the 20 days before it. The last successful scan is saved to `scanner.resultFile` (default `data/scan.json`, git-ignored); when the page opens and that file exists, it asks whether to use the saved scan (with its date) or scan again.
- Strategy scan: runs the TradingView script "EliChTrade Signals" (SMA 200 + MACD + Ichimoku, daily) on the S&P 500, Russell 2000 and Nasdaq Composite (`internal/logic/scanner/strategy-symbols.txt`, ~4,460 stocks, ~2 minutes, at most 150 requests a minute). The color change of SMA 200 is not an entry: the broad check of all signals of a year found it the weakest (`docs/scan-ratings-plan.md`); a turn to red is still an exit. A buy is a price cross of SMA 200 (the candle before below or on the line, this candle above it as a whole; the mirror for an exit) or, when that does not hold, a break of the Ichimoku cloud takes its place (the candle before in the cloud or touching it, this candle above it as a whole); a break waits up to 3 trading days for MACD, while the closes stay above the cloud. The TradingView script does not have these two rules. It lists every stock where the rules hold on the last candle, whether or not it is held or the strategy bought it before; the script gives no second buy before an exit. The exit of a held stock shows also below the volume limit. Each buy has a quality of 0 to 5, one point for each check that holds (`internal/logic/scanner/quality.go`; limits and results on past signals in `docs/strategy-scanner.md`), and the best buys are first. A daily buy below `scanner.minQuality` (default 3) is left out; the 4-hour scan has no quality, so it shows all. It also lists exits; a stock held in the account the scan was started from shows an exit as long as an exit rule holds. It runs on demand and, while the app runs, at the times in `scanner.schedule`: at the open, then every 30 minutes until the close (included), and 20 minutes after the close. Before the close the signals are provisional. Its orders go to the account the page shows. No order is sent without a click.
- Combined scan (switch "משולב 4 שעות + יומי", `combined: true` in POST `/api/scan`): the strategy on the daily and the 4-hour candles; a stock shows only when both give the same signal (a buy of either kind, or an exit). The list is of the day (`scanner.combined.resultFile`, default `data/scan-combined.json`): each run adds the new stocks, and a stock found earlier stays, marked when the last run did not find it. It runs on demand and at `scanner.combined.schedule`: 20 minutes after the open, every 4 hours, and 25 minutes after the close. The manual and the automatic ratings work as for the daily scan; the candle of the list is `<day>-combined`. Plan and rules: `docs/combined-scan-plan.md`.
- The chart can draw McGinley Dynamic (`MD14` in `averages`).
- Scan of a saved list: the choice "סריקה על" in the scanner is the whole market (the default) or a list of the lists tab (`list` in POST `/api/scan`). A list scan checks all its stocks with the chosen strategy, with no volume limit; excluded stocks and held stocks are as in a market scan. It is a test: nothing is saved, and the combined scan does not add it to the list of the day. The browser keeps the kind of the scan and the list. The automatic scans scan the whole market.
- Trend scan "מגמה שבועי + יומי" in the scanner: the weekly trend (EMA 30) and the daily trend (cloud and SMA 200) first; when both go up, a looser buy of the strategy, and when both go down, the exits of held stocks. Rules: `docs/trend-scan.md`.
- Momentum scan "מומנטום" in the scanner: a closed day of +5% or more with more than 3 times the 63-day average volume, without funds, warrants, rights and units. Each row shows the entry at the signal-day open, +8% / -20%, and the options. Rules: `docs/momentum-scan.md`.
- VWAP 20 on the chart: a rolling VWAP of the last 20 candles, in the list of indicators.
- Time frames of the chart in one dropdown: 15 minutes, 1 hour, 4 hours, daily and weekly. The 1-hour candles come from the 30-minute store; the 15-minute candles come from Alpaca on each request (at most 90 days). The strategy scan "לפי זמן הגרף" runs on the frame of the chart; 15 minutes on a saved list only.
- Active-trading scan "מסחר ער": the 30 stocks with the most dollar volume over the last 20 closed days, with shares a day and the average daily range, and a sort by the range. Plan: `docs/timeframes-activity-scan-plan.md`.
- Repeated scan "סריקה מחזורית": it runs on the server with the settings of the moment it was turned on, 17 minutes after each candle of its frame closes, on trading days only. Its last result is the saved scan while it is on. The open page shows a browser notification for new signals. Plan: `docs/scan-repeat-plan.md`.
- Trading screen (button "מסחר" next to the account switch, `docs/trading-screen-plan.md`): the main chart and a second chart of the same stock: one chart component made twice, with the same controls (days, time frame, type, averages settings, indicators, trade markers, cut at a date), each with its own settings, and an order bar outside the charts (buy or sell, quantity, limit or market; the limit price starts at the last price). The button "הסתר את הצד" hides the side panel. Both charts have the type "רנקו": traditional Renko bricks on the close, the box ATR(14) of the candles or a fixed size; the averages and MACD are computed on the bricks, as TradingView does. The fourth average of the chart is EMA 200 (it was SMA 200); the scanner keeps SMA 200.
- No automatic scans and no automatic trader since 02/01/27 (Eli): the repeated scan is the only scan that the server starts. The keys `APCA_AUTO_*` do nothing.
- 4-hour candles: the chart and every scan mode can use candles of 4 hours, two for each trading day (9:30-13:30 and 13:30-16:00 in New York, regular hours only), built from 30-minute bars. Alpaca returns few intraday bars for each request, so the server keeps a year of candles in `market.h4Dir` (default `data/h4`, git-ignored, a file for each stock). Only the packed binary downloads them, in the background: hours the first time, then the missing days only. Until then a 4-hour scan checks the stocks that are there, and the panel shows the progress. The automatic scans stay daily; the strategy has no quality on 4 hours, and stops use the daily ATR. Details: `docs/4h-timeframe.md`.
- Scan statistics: duration, stocks scanned and left out, signals and errors of the last 200 scans (`scanner.statsFile`, default `data/scan-stats.json`, git-ignored).
- Your rating of the signals of a strategy scan: a good / neutral / weak mark with an optional reason under each buy and exit (`scanner.ratingsFile`, default `data/scan-ratings.json`). Each strategy scan is kept under its newest candle in `data/scan-history/` (one file per daily or 4-hour candle; the last scan of a candle wins), for the analysis of the algorithm later. Both are git-ignored. The server also rates each signal by the price (`scanner.outcomes`, `data/scan-outcomes.json`): 30 minutes after each close it writes the return from the price of the first scan that showed it, on the signal day and 1, 2 and 10 trading days after it. A profit of at least 1% (3% after 10 days) is a success, a smaller profit is neutral, a loss is a wrong signal; an exit is the mirror. The page shows the known points under the rating buttons.
- Shareable links: `/?symbol=AAPL&days=90&chart=bars` opens with that chart loaded (`chart` = candles, bars, line).

**Trading goes to `https://paper-api.alpaca.markets` by default.** The URL is hard-coded in
`internal/logic/trade/trade.go`, because the SDK otherwise defaults to the live (real money) API.
Only the live account, with its own keys, uses the live API (`internal/logic/trade/accounts.go`).

## Stack

- Go, [GoFrame v2](https://goframe.org/docs) (standard router, templates, validation)
- [alpaca-trade-api-go v3](https://github.com/alpacahq/alpaca-trade-api-go): `marketdata` for prices, `alpaca` for trading
- Bootstrap 5.3 RTL, Heebo font, [Lightweight Charts](https://tradingview.github.io/lightweight-charts/) 5 (all from CDN)
- [anthropic-sdk-go](https://github.com/anthropics/anthropic-sdk-go) for the news summary
- No database: Alpaca holds orders and positions; the notes on orders are in a JSON file

## Run

```sh
cp .env.example .env    # fill in your Alpaca PAPER keys
set -a; . ./.env; set +a
make run                # http://localhost:8000
```

| Env var | Purpose |
|---|---|
| `APCA_API_KEY_ID` | Alpaca paper API key ID |
| `APCA_API_SECRET_KEY` | Alpaca paper API secret |
| `APCA_LIVE_API_KEY_ID`, `APCA_LIVE_API_SECRET_KEY` | Keys of the live account, REAL MONEY (optional, both or none) |
| `APP_USER` | Login user name for the web page (required) |
| `APP_PASSWORD` | Login password (required). The login cookie is good for 60 minutes |
| `ANTHROPIC_API_KEY` | Claude API key for the news summary (optional; without it the summary button shows an error) |

The port and other server settings live in `manifest/config/config.yaml`. No secrets go in that file.

## Test and build

```sh
make test     # go vet + go test
make build    # bin/alpaca-app, a self-contained binary
```

`make build` packs `manifest/config` and `resource/` into the binary with GoFrame's `gres`
(`hack/pack`, the same result as `gf pack` but without installing the CLI), then builds with `-tags packed`.
`make run` reads templates and static files from disk, so edits show up without repacking.

## Layout

```
api/{market,trade,scanner}/v1 request/response structs, routes, validation (Hebrew messages)
internal/cmd               server setup, routes, response middleware
internal/controller        thin handlers: request → logic → response
internal/logic             Alpaca calls and business rules (market, trade); Claude news summary (summary);
                           scanner + index lists (scanner/symbols/*.txt and scanner/strategy-symbols.txt, update by hand when an index changes)
internal/model             shared data shapes
internal/consts            error codes and messages
resource/template          index.html
resource/public            css/, js/ (chart.js, info.js, scanner.js, trade.js, common.js)
manifest/config            config.yaml
hack/pack                  resource packer for production builds
```

## API

All JSON responses use the shape `{code, message, data}`. `code` 0 means OK, 51 is a validation error,
and 1001 is a user-facing error, for example an order Alpaca rejected. Code 1002 means that the order status is unknown. Check with Alpaca before sending another order. Any other error is logged
server-side, and the client only gets a generic Hebrew message.

| Method | Path | |
|---|---|---|
| GET | `/api/bars?symbol=AAPL&days=30&averages=EMA20,SMA200` | daily candles, the moving averages (default EMA 20/100/200 and SMA 200), Ichimoku cloud, MACD and the latest price |
| GET | `/api/info?symbol=AAPL` | company, today's price, 5 latest headlines |
| GET | `/api/news-summary?symbol=AAPL` | Hebrew news summary by Claude (paid API call, cached 15 min) |
| POST | `/api/scan` | `{h4?, combined?, test?, asOf?, minVolume?}`; start a strategy scan (`test`: nothing is saved, no statistics, last scan, history or outcomes; `asOf` YYYY-MM-DD: only the candles until that day, the next trading day when it is not one; always a test) in the background (no-op while one runs) |
| GET | `/api/scan` | scan progress, or the last result (kept in memory) |
| GET | `/api/scan/saved?combined=` | the scan saved in the result file (of the combined scan with `combined=true`), or `null` |
| GET | `/api/scan/h4` | how many stocks have their 4-hour candles in the store |
| GET | `/api/scan/stats` | statistics of the last 200 scans: duration, stocks, signals, errors |
| GET | `/api/scan/ratings?candle=&h4=` | your ratings of the signals of one strategy scan, by symbol |
| POST | `/api/scan/rating` | save the rating of one signal: `{candle, h4, symbol, signal, rating, reason}`; an empty rating deletes it |
| GET | `/api/scan/outcomes?candle=&h4=` | the automatic rating of the signals of one strategy scan: the return from the entry on the signal day and 1, 2 and 10 trading days after it |
| GET | `/api/prices?symbols=WRB,DASH` | latest price for up to 100 symbols, with its time, `extended` (outside regular hours) and the change from the last regular close |
| GET | `/api/account` | equity, cash, buying power; `paper=true` always reads the paper account |
| GET | `/api/positions` | open positions |
| GET | `/api/orders?status=all` | the newest 500 orders; without `status`, open orders only |
| PUT | `/api/orders/{id}/note` | `{note}`; set the note of an order, empty deletes it |
| POST | `/api/orders` | `{symbol, side: buy\|sell, type: market\|limit, qty, limitPrice?, stopPrice?, short?, note?, clientOrderId?}`; `stopPrice` attaches a stop loss (whole shares, good till canceled); `short` with a sell opens a short position (refused when a long one is open); `paper: true` always uses the paper account. The optional 32-digit lowercase hexadecimal `clientOrderId` identifies the order if the reply is lost |
| DELETE | `/api/orders/{id}` | cancel an order |
| GET | `/api/lists` | the named lists of symbols |
| POST | `/api/lists` | `{name, text?, items?}`; create a list; `text` is symbols or the content of a file; `items` are `{symbol, date, signal (buy/exit), quality}` from a scan. Returns the symbols and the `skipped` values |
| DELETE | `/api/lists?name=` | delete a list |
| POST | `/api/lists/symbols` | `{name, text?, items?}`; add symbols to a list (as in create). Returns the whole list and the `skipped` values |
| DELETE | `/api/lists/symbols?name=&symbol=&date=` | remove a symbol with this date (or without a date) from a list |
| GET | `/api/lists/excluded` | the symbols that the scanner does not scan |
| POST | `/api/lists/excluded` | `{symbol}`; remove the symbol from all lists and from the scans (a held symbol is still scanned, for an exit) |
| DELETE | `/api/lists/excluded?symbol=` | scan the symbol again; its list items do not come back |
| GET | `/healthz` | liveness |
