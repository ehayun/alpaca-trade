# Kell indicator on the chart

The chart can show the price cycle of Oliver Kell ("Victory in Stock Trading"). The row "Kell" in the list of indicators under the chart turns it on. It is off by default, and the browser keeps the choice. It works on the daily, weekly and 4-hour charts. It changes the chart only, not the scanner or the automatic trader.

The server finds the marks (`internal/logic/market/kell.go`), over all the history of the chart, with the same rules as the backtest of 30/12/26. `/api/bars?kell=true` returns them in `kell`, with EMA 10 and EMA 20.

## Lines

- EMA 10 and EMA 20 of the close, thin.

## Marks

| Mark | Where | Rule |
|---|---|---|
| WP, Wedge Pop | blue arrow below | 5 closes below EMA 20, then a close above EMA 10 and EMA 20 |
| CB, EMA Crossback | blue arrow below | at most 15 candles after a WP, with all closes above EMA 20: a candle whose low touches EMA 10, then a candle with a higher high. The mark is on the second candle |
| BB, Base n' Break | blue arrow below | 8 candles with closes above EMA 20 and a high at most 15% above the low, then a close above that high |
| EX1, EX2... | red circle above | while a buy holds: the close is more than 2 ATR (14, Wilder) above EMA 10. One mark for each run of such candles |
| WD, Wedge Drop | red arrow above | while a buy holds: a close below EMA 20 (daily, weekly) or below EMA 10 (4 hours) |

- MACD (12, 26, 9) of the same candles filters the marks. While the MACD line is above its signal line (histogram above 0) there is no WD: the buy holds until a close below the EMA on a candle where MACD is not above its signal. While it is below (histogram below 0) there is no WP, CB or BB. (The rule of the scanner, histogram above 0 and growing, changed almost no marks.)
- A buy holds from its mark until the WD. While it holds, a mark of the same kind does not repeat.
- A buy arrow is light when QQQ closed below its EMA 20: on the day of the candle (daily), on the day before (4 hours, the last closed day), or on the last day of the week (weekly).
- The provisional candle counts like the other candles, so its marks can change until it closes.

## Scan

The kind "Kell (לפי זמן הגרף)" of the scanner (`kell=true` in `POST /api/scan`) finds the marks on the last closed candle of each stock: daily, or 4 hours when the chart shows 4 hours. A WP, CB or BB is a buy, marked "שוק חלש" when QQQ closed below its EMA 20. A WD is an exit, of a held stock only, and so is an EX ("מתוחה, שקול מימוש חלקי"). Two more columns show the distance of the close from EMA 20 and whether QQQ is above or below its EMA 20. An open candle is left out. The stocks and the minimum volume are those of the strategy scan; there is no quality score. Manual only: no automatic scan, history, ratings or outcomes. The last scan is kept in `data/scan-kell.json` (`scanner.kell.resultFile`), and the statistics name it "kell".

## Backtest of 30/12/26

4,461 stocks, price above $10, at least 1 million shares a day, signals from 30/12/25. The Kell entries alone gave no edge (average per trade from -0.35% to +0.23%). The best results came from the exit rule on the EliChTrade buys:

| Frame | Exit | Average per trade | Over SPY | CAGR, 10 positions | Max drawdown |
|---|---|---|---|---|---|
| Daily | bracket 5% | -0.04% | -0.14% | 0% | 17% |
| Daily | close below EMA 20 | +0.33% | +0.24% | +32% | 11% |
| 4 hours | bracket 5% | -0.36% | +0.11% | +11% | 9% |
| 4 hours | close below EMA 10, QQQ above EMA 20 | +0.56% | +1.01% | +43% | 5% |

One year only, today's list of stocks (survivorship bias), and many combinations tested: the differences can be partly chance.
