# Trend scan (weekly + daily)

The scan "מגמה שבועי + יומי" checks the trend of the weekly and of the daily candles first. Only when both go the same way does it run the strategy on the daily candles, with looser rules (`internal/logic/scanner/trend.go`, `trend=true` in `POST /api/scan`). It uses closed candles only.

## Trends

- **Weekly up:** the weekly close is above EMA 30 of the weekly closes, and the EMA is above its value 4 weeks before. Weekly down is the mirror. The weekly candles are made of the daily candles of the scan (a week starts on Monday).
- **Daily up:** the close is above the top of the Ichimoku cloud, and SMA 200 rises (blue). Daily down: the close is below the bottom of the cloud, and SMA 200 does not rise (red).
- Any other case is no trend, and the stock gives no signal.

## Signals

- **Both up, a buy:**
  - a trigger of the strategy in the last 5 candles, the last one included: a price cross of SMA 200 (with the volume exception), or else a cloud break (`docs/strategy-scanner.md`);
  - MACD above its signal line; the histogram does not need to grow;
  - the close above the top of the cloud;
  - a quality of at least 2 (the strategy scan asks for 3).
- **Both down, a sell:** a held stock whose exit rules of the strategy hold. No shorts.

Each row shows the two trends, the trigger and its day, and the quality. The stocks, the minimum volume, the test-only option, the scan date and the orders are those of the strategy scan. Manual only: no automatic scan, history, ratings or outcomes. The last scan is kept in `data/scan-trend.json` (`scanner.trend.resultFile`), and the statistics name it "trend".
