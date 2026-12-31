# Wave 3 (Elliott waves 1 and 2)

The chart indicator "גל 3" and the scan "גל 3 (לפי זמן הגרף)" find setups of Elliott waves 1 and 2, up moves only, and mark the start of wave 3. The server finds them (`internal/logic/market/elliott.go`, `wave3=true` in `/api/bars`). There is no fit score and no down (short) version.

## Rules

- **Pivot:** a candle whose high is above the highs of the 6 candles before it and not below the 6 after it (a pivot high), or the same for the low (a pivot low). A pivot shows only 6 candles after it. A pivot of the same side as the last one replaces it when it goes further. A pivot of the other side counts only when the swing from the last pivot is at least 0.45 × ATR 14.
- **Wave 1:** a pivot low (0) and the next pivot high (1).
- **Wave 2:** the next pivot low (2). It is above 0, and it gives back 38.2% to 78.6% of wave 1.
- **The setup** starts on the candle that confirms pivot 2 (6 candles after it).
- **Trigger:** the high of wave 1. The first close above it starts wave 3 (the mark "3").
- **Targets:** T1, T2, T3 = the low of wave 2 + 1, 1.618 and 2.618 × wave 1.
- **Reset:** the low of wave 2. A close below it ends the setup (the mark "✕").
- A setup also ends when the next pivot shows, or when pivot 2 is replaced by a lower low.

The rules work on the candles of the chart: daily, weekly or 4 hours.

## Chart

All the setups since the first candle of the chart, the ones that ended too: a blue line through 0, 1 and 2 with their labels, and, from the start of the setup to its end, the trigger (blue, dashed), T1 to T3 (light blue, dotted) and the reset (red, dashed). Off by default in the list of indicators.

## Scan

The scan uses the last closed candle of each stock, daily or 4 hours as on the chart. A row is a stock whose setup holds and has not crossed the trigger yet, or crossed it on that candle ("נחצה היום"). The columns show how far the trigger is above the close, and T1. The stocks, the minimum volume, the test-only option and the scan date are those of the strategy scan. Manual only: no automatic scan, history, ratings or outcomes. The last scan is kept in `data/scan-wave3.json` (`scanner.wave3.resultFile`), and the statistics name it "wave3".

## Waves 4 and 5

- **Wave 3:** after wave 3 starts, the next pivot high (3). It must be above the high of wave 1 and longer than wave 1.
- **Wave 4:** the next pivot low (4). It stays above the high of wave 1 and gives back 23.6% to 50% of wave 3.
- **Setup for wave 5:** trigger = a close above 3; targets = 4 plus 0.618, 1 and 1.618 times wave 1; reset = a close below 1. It ends like a wave 3 setup.
- The chart draws 0 to 4 and marks the first close above the trigger "→3" or "→5". A setup that starts before the first candle of the chart is not drawn, and pivots before that candle are left out.
- The scan shows the setups for wave 5 with those for wave 3; the signal line gives the wave ("ממתין לגל 5"; `wave` in the JSON: 3 or 5).
- After a crossed setup, the line goes on to the next pivots: 3 and 4 after "→3", 5 after "→5" (`after` in the JSON). When no setup for wave 5 holds 3 and 4 (wave 4 breaks a rule), they are gray, with no lines for wave 5.
