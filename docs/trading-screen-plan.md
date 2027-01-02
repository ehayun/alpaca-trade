# Trading screen: two charts, Renko and an order bar

Status: built (v-4.4.99, 02/01/27). The second chart is its own module (trade-chart.js) with its own controls; the main chart stays the first chart, with its settings and all its indicators.

Eli's request:
- A Renko chart type.
- A button that hides or shows the side panel (the scanner, the tabs), so the chart gets more width.
- A "מסחר" button next to the account switch. It opens a screen with 2 charts of the same stock. Each chart has its own candle type and its own indicators.
- EMA200 and not SMA200.
- Buy and sell outside the chart: quantity, market or limit. The limit price starts at the shown price and can be changed.

## How the screen looks

The normal screen does not change, except for the new button that hides the side panel (in RTL the side panel is on the right).

The trading screen (desktop):

```
┌──────────────────────────────────────────────────────────────────────────────┐
│ מניות ומסחר              [מסחר]  [דמו | אמיתי]   חשבון דמו                 │
├──────────────────────────────────────────────────────────────────────────────┤
│ סימול [TYL  ]  מחיר 412.30  (‏SIP, ‏15 דק' עיכוב)              [חזרה לגרף] │
│ [קנייה] [מכירה]   כמות [10 ]   (•) לימיט ( ) שוק   מחיר [412.30]   [שלח]    │
├───────────────────────────────────────┬──────────────────────────────────────┤
│ גרף 1                                 │ גרף 2                                │
│ זמן [15 דק' ▾]  סוג [רנקו ▾]          │ זמן [15 דק' ▾]  סוג [נרות ▾]         │
│ ☑EMA 5 ☑EMA 8 ☐EMA200 ☐MACD ...      │ ☑EMA 5 ☑EMA 8 ☑EMA200 ☑MACD ...     │
│ ┌───────────────────────────────────┐ │ ┌──────────────────────────────────┐ │
│ │            ▆▆                     │ │ │        ┃┃  ┃                     │ │
│ │          ▆▆  ▆▆                   │ │ │     ┃┃┃  ┃┃ ┃┃                   │ │
│ │  ▆▆    ▆▆      ▆▆                 │ │ │  ┃┃┃        ┃┃                  │ │
│ │▆▆  ▆▆▆▆                           │ │ │ ┃               ┃                │ │
│ └───────────────────────────────────┘ │ ├──────────────────────────────────┤ │
│                                       │ │ MACD                             │ │
│                                       │ └──────────────────────────────────┘ │
└───────────────────────────────────────┴──────────────────────────────────────┘
```

On a phone the 2 charts are one under the other. The order bar stays at the top.

## What I build

1. **Renko type.** A fourth choice "רנקו" beside candles, bars and line, in each chart.
   - The bricks are computed in the browser from the candles of the chosen time frame.
   - Traditional bricks on the close. A change of color needs 2 bricks, as in TradingView.
   - The box is ATR(14) of the candles, fixed for the whole chart, as in TradingView. A field "גודל לבנה" can set a fixed size instead. Empty = ATR.
   - Colors: blue up, red down.
   - Time axis: Lightweight Charts needs one time for each point. Many bricks can end in the same candle, so each brick gets its own sequential time, and the axis and the tooltip show the real time of the candle that closed it.
   - The indicators of a Renko chart (the moving averages) are computed on the bricks. MACD in a Renko chart is not possible; in the test Eli uses MACD of the regular chart, which is chart 2.
2. **Hide the side panel.** A small button at the edge of the chart card. When the panel is hidden, the chart column is the full width. The choice is kept in this browser.
3. **The trading screen.** The side panel stays beside the charts, narrow, with the same hide button (Eli, 02/01/27). A click on a stock in the scanner or in the positions loads it in both charts, so no list of stocks is added to the trading screen. The "מסחר" button in the top bar, next to דמו/אמיתי. Pressed again, or "חזרה לסורק", returns to the normal screen. The choice is kept in this browser.
   - The symbol field loads both charts.
   - Each chart keeps its own time frame, type and indicators in this browser (the keys of chart 1 and of chart 2 are apart). The normal screen uses the settings of chart 1.
   - The default: chart 1 is Renko 15 minutes with EMA 5 and EMA 8; chart 2 is candles 15 minutes with EMA 5, EMA 8 and MACD.
4. **EMA200.** The fourth moving average (the thick line, blue when it rises, red when it falls) changes from SMA 200 to EMA 200. The user can still change each line in the settings. A browser that saved SMA 200 keeps it until the user changes it (or: I reset it; see the questions).
5. **The order bar.** Outside the charts, above them:
   - קנייה / מכירה, כמות, שוק / לימיט, מחיר, שלח.
   - The limit price is the last price of the chart. It follows the price until the user edits the field.
   - The order goes to the account in the top bar, with the same confirm question as the order tab. A sell without a position opens a short, as in the order tab today.
   - The message after sending shows under the bar, and the positions and orders tabs refresh.

## Files

- `resource/public/js/chart.js` and the chart modules (`chart-averages.js`, `chart-indicators.js`, `chart-macd.js`, `chart-cloud.js`, `chart-vwap.js`, `chart-volume.js`, `chart-time.js`): today each one is bound to one chart and to fixed element ids. I change them to a function that makes a chart in a given box, with its own key prefix in the browser storage. The normal screen makes one, the trading screen makes 2. This is the largest part of the work.
- `resource/public/js/chart-renko.js` (new): the bricks and the box.
- `resource/public/js/trade-screen.js` (new): the trading screen, the 2 charts and the order bar. It uses `placeOrder` and `confirmOrder` that exist.
- `resource/public/js/layout.js` (new): hide and show the side panel.
- `resource/template/index.html`: the buttons, the trading screen, the texts; `?ver=` becomes v-4.4.99.
- `resource/public/css/`: the full-width column and the 2 charts.
- `README.md`.
- No server change: the candles API already gives 15m, 1h, 4h, daily and weekly candles.

## What does not change

- The scanner, the repeated scan, the order tab, the positions and the other tabs.
- The strategy EliChTrade in the scanner keeps SMA 200, unless Eli says otherwise.
- The chart-click order and the trades on the chart stay in the normal screen. The trading screen does not have them.

## Open questions

1. EMA200: on the chart only (my default), or also in the EliChTrade rules of the scanner (today "SMA 200 turned red")?
2. A browser that saved SMA 200: keep it (my default), or reset it to EMA 200?
3. The Renko box: ATR(14) with a fixed size field (my default). Is ATR(14) of the chart's own time frame right, as in your TradingView setup?
4. The defaults of the 2 charts: Renko 15m + candles 15m (my default), or other?
