# Seven-indicator trend strategy: plan

Status: removed from the app on 24/12/26 (v-4.4.67): the strategy scan is the only scan. This file stays as the record of the rules and the backtest.

## What Eli asked
A fifth scan mode, beside the strategy (EliChTrade), with these rules:

| # | Indicator | Role | Rule |
|---|---|---|---|
| 1 | McGinley Dynamic | baseline | close above the line: long only; below: short only |
| 2 | ATR | stop and size | stop = 1.5 x ATR; quantity from a fixed risk (1%) |
| 3 | ADX | trend strength | below 25: no entry |
| 4 | Supertrend | direction | must agree with McGinley |
| 5 | RSI | momentum | above 50 confirms long, below 50 confirms short (no 70/30) |
| 6 | Bollinger Band Width | volatility | entry only when the width is above its own average |
| 7 | Donchian Channel | exit | long: close below the low of the last 20 candles; short: close above the high |

## Rules as code will read them
Long entry on a closed candle when all are true:
- close > McGinley(14)
- Supertrend(10, 3) is up
- RSI(14) > 50
- ADX(14) >= 25
- BBW(20, 2) > SMA(BBW, 20)

Short entry: the mirror (close < McGinley, Supertrend down, RSI < 50, same ADX and BBW).

Exit of a long: close < the lowest low of the 20 candles before this one. Exit of a short: close > the highest high of those 20 candles.

Stop and quantity: what the scanner already does (1.5 x daily ATR, 1% risk of the account, at most 20% of the account in one position). Nothing new.

## Where it goes
| Part | Change |
|---|---|
| `internal/logic/market/indicators.go` (new) | McGinley, RSI, ADX, Supertrend, Bollinger width, Donchian. Each with a test against values of TradingView |
| `internal/logic/scanner/trendbot.go` (new) | the rules above; entry signal, exit signal for held positions |
| `internal/logic/scanner/scanner.go`, `api/scanner/v1`, controller | mode `trendbot`, as `strategy`; daily, weekly and 4 hours |
| `resource/template/index.html`, scanner JS | a fifth button in the scan modes, help text, buy and short rows, note text on the order, `?ver=` |
| chart | McGinley as a third type in "הגדרת ממוצעים נעים" (the question from 22/12/26) |
| `README.md`, this file | docs and the backtest result |

No database, no SQL, no new library.

## Backtest before deploy
As for the 4-hour strategy: every entry against the average of all stocks on the same candle, after 5, 10 and 20 candles, both halves of the period, longs and shorts apart, and the trade result from entry to the Donchian exit or the stop. The honest result goes here and to Eli.

## Default values (used unless Eli says otherwise)
McGinley 14 (TradingView formula), Supertrend ATR 10 x 3, RSI 14, ADX 14 with the limit 25, Bollinger 20 / 2 and its width average 20, Donchian 20. They go in `manifest/config/config.yaml`, not in the code.

## Decisions (Eli, 22/12/26)
1. A signal only on the first candle where all the conditions hold, or on every candle while they hold? Yes: the first candle only.
2. Which stocks: the strategy list (S&P 500, Russell 2000, Nasdaq Composite, ~4,460) or the short list (518)? Yes: the strategy list.
3. Shorts too, or longs only? Yes: both.
4. Decided 22/12/26: the chart shows only McGinley. The scan row shows the value of each indicator, in blue when it points to a buy (long) and in red when it points to a sell (short). ADX and the Bollinger width have no direction: blue when they pass their limit, red when not.
5. Automatic scans: also run this mode on the schedule of the strategy? Yes: manual only, until a backtest shows an advantage.
6. Orders go to the account the page shows (paper or live), as in every scan mode (Eli, 22/12/26).
7. An exit shows only for a long position held in the account the scan was started from, paper for an automatic scan (`trade.Held` gives long positions only). For a short, the row shows the Donchian level of its exit.

## Backtest result (22/12/26)
Every entry signal on the strategy list, stocks with at least $5M a day, against the average of all stocks on the same candle. For a short the sign is turned, so a positive number is a good short. "Trade" is entry at the close of the signal candle and exit at the Donchian exit or at the stop of 1.5 x ATR 14 of the same candles, without fees.

Daily candles, 4,144 stocks, 15/01/25 to 22/12/26 (Alpaca data of ~1000 days, of which the first 200 candles are warmup):

| | after 5 | after 10 | after 20 | trades |
|---|---|---|---|---|
| longs (12,709) | -0.49% | -0.41% | -0.54% | average -0.74%, 19% in profit |
| shorts (11,640) | -0.15% | -0.17% | -0.14% | average -3.35%, 20% in profit |

4-hour candles, 4,173 stocks, 18/05/26 to 18/12/26:

| | after 6 | after 12 | after 30 | trades |
|---|---|---|---|---|
| longs (7,815) | -0.36% | -0.55% | -1.19% | average -2.63%, 17% in profit |
| shorts (7,756) | -0.26% | -0.46% | -0.01% | average -2.06%, 20% in profit |

Both halves of each period show the same: no advantage over the average stock. The standard error by month is 0.2%-0.7%, so the small gaps are not certain, but there is no sign of an edge. Only about one trade in five ends in profit.
