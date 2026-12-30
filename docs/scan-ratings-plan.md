# Your rating of scan results, kept for analysis later

## Goal
On each strategy scan, you rate the signals that you think have better or worse quality. The app keeps every scan
and every rating. Later we compare your ratings and the algorithm with what the price did, to find what the
algorithm must change.

## Built (24/12/26)
- **Scan history** (`internal/logic/scanner/history.go`): after each strategy scan, the app writes the whole result
  to `data/scan-history/<newest candle>-<daily|h4>.json`. Each daily and each 4-hour candle has one file, and a later
  scan of the same candle replaces it, so the scan after the close wins. The file holds every buy and exit with its
  type, quality score and its parts, close, ATR and volume. `model.ScanStatus.Candle` is the newest candle.
- **Ratings** (`internal/logic/ratings`): `data/scan-ratings.json` (`scanner.ratingsFile`), keyed by frame + candle +
  symbol. A rating is good, neutral or bad, with an optional reason (at most 300 characters). Buys and exits.
  - `GET /api/scan/ratings?candle=&h4=` returns the ratings of one scan by symbol.
  - `POST /api/scan/rating` saves one; an empty rating deletes it.
- **Scan page** (`resource/public/js/scanner-rating.js`): under the signal of each row of a strategy scan, three
  buttons (▲ good in blue, ● neutral, ▼ bad in red) and a reason field. A second click on the chosen button removes
  the rating. The ratings show again when the same scan is opened later.
- **Analysis**: no screen. On request, read the two files, get the candles after each signal and compare, by your
  rating and by the algorithm's score, the excess return over SPY after 5, 10, 21, 42 and 63 trading days, and the
  result with the strategy's exit rule.

## Broad check (24/12/26)
All signals of the strategy on daily candles, every trading day from 24/12/25 to 23/12/26, 4,460 stocks, the volume
filter of $5M. Candles to the close of 23/12/26. The rows are in `data/broad-2026-12-24.csv` (git-ignored).
"Excess" is the return of the stock minus the return of SPY on the same days.

The base line is every stock on every day, without a signal: the stocks of the list did worse than SPY this year.

| Group | Signals | 5d | 10d | 21d | 42d | 63d | Strategy exit |
|---|---|---|---|---|---|---|---|
| All stocks, every day (base line) | 553,130 | -0.25% | -0.46% | -0.93% | -1.72% | -2.66% | |
| All buys | 11,032 | -0.30% | -0.55% | -0.83% | -1.41% | -2.78% | -0.94%, 7 days |
| Cloud break | 7,273 | -0.21% | -0.36% | -0.68% | -0.90% | -2.13% | -0.88% |
| Price cross | 2,254 | -0.16% | -0.64% | -0.83% | -1.78% | -3.39% | -0.67% |
| Color change | 1,505 | -0.96% | -1.29% | -1.54% | -3.30% | -5.01% | -1.66% |
| Score 0 | 297 | -7.21% | -12.98% | -19.83% | -28.60% | -31.78% | -14.28% |
| Score 1 | 918 | +0.81% | -1.63% | -3.30% | -5.86% | -8.42% | -2.44% |
| Score 2 | 2,121 | +0.21% | +0.31% | -0.07% | -0.21% | -1.60% | -0.43% |
| Score 3 | 2,787 | -0.50% | -0.40% | -0.24% | -0.55% | -1.70% | -0.33% |
| Score 4 | 3,342 | -0.27% | -0.14% | +0.02% | -0.10% | -0.89% | -0.57% |
| Score 5 | 1,567 | -0.06% | +0.15% | +0.31% | +0.81% | -0.63% | -0.12% |
| Exits (after the exit) | 8,628 | -0.18% | -0.28% | -0.79% | -1.51% | -1.45% | |

Mean excess. The medians tell the same.

What it shows:
1. All buys together are the same as the base line: no edge.
2. The quality score works as a filter. Scores 0 and 1 are much worse than the base line. Scores 4 and 5 are about
   1.5 to 2.5 points better than the base line after 42 to 63 days.
3. A color change is the weakest type of signal.
4. The strategy's exit closes after a median of 7 days, and only 30% of the trades end above SPY. With scores 4 and 5,
   holding 42 days was better than the exit rule.
5. After an exit signal, the stocks did a little better than the base line, so the exit does not find stocks that
   will fall.

Without the color change (9,527 buys; the color buys are only left out, the rules are not run again): all buys -0.20%, -0.43%, -0.72%, -1.11%, -2.43% after 5 to 63 days, and -0.83% with the exit rule. Scores 4 and 5 together: +0.12% after 42 days and -0.77% after 63, which is 1.8 to 1.9 points better than the base line.

Not checked: the 4-hour signals (their candles are only on the server).

## Changed after the check (24/12/26)
- The color change of SMA 200 is no longer an entry of the strategy (daily and 4 hours). A turn of SMA 200 to red is
  still an exit. The separate SMA 200 turn scans and the chart line stay.
- A daily buy with a quality score below `scanner.minQuality` (default 3) is left out of the strategy scan. Exits
  always show. The 4-hour scan has no score, so it shows all its buys.
- The broad check again with the new rules (rules run again, not only filtered), mean excess over SPY:

| Group | Signals | 5d | 21d | 42d | 63d | Strategy exit |
|---|---|---|---|---|---|---|
| Base line | 553,130 | -0.25% | -0.93% | -1.72% | -2.66% | |
| All buys, new rules | 9,949 | -0.29% | -0.84% | -1.26% | -2.50% | -0.93% |
| Buys with score 3 and more | 7,153 | -0.33% | -0.06% | -0.02% | -0.93% | -0.39%, 8 days |
| Cloud break, score 3+ | 5,794 | -0.34% | -0.03% | +0.07% | -0.84% | -0.55% |
| Price cross, score 3+ | 1,359 | -0.29% | -0.15% | -0.41% | -1.30% | +0.32% |

## Automatic rating by the result (built 24/12/26: `internal/logic/outcomes`, `GET /api/scan/outcomes`)
You do not always have time to rate. The server rates each signal by what the price did, next to your rating.

- **Which signals:** every signal of every strategy scan in `data/scan-history` (manual and automatic, daily and
  4 hours). A signal that shows in many scans of one day counts once, from its first scan that day.
- **Entry price:** the price of the stock in the scan that first showed the signal (`close` in the history file).
- **When:** a job in the server, 30 minutes after each close (after the last automatic scan). It checks the signals
  of the last 3 weeks. One daily-candle request for each 100 symbols, plus SPY.
- **Check points:** the close of the signal day (day 0), 1 and 2 trading days after it, and 10 trading days (2 weeks).
  At each point: the return from the entry, the return of SPY in the same time, the highest high and the lowest low
  since the entry.
- **Result at each point,** by the return of the stock from the entry (not against SPY; SPY is kept for the analysis):
  ▲ success when the profit is at least the line, ● neutral for a smaller profit, ▼ a wrong signal for a loss. The line
  is 1% on days 0, 1 and 2, and 3% after 2 weeks (`scanner.outcomes` in config.yaml).
  For an exit the mirror: a fall of at least the line is a success (selling was right), a rise is a wrong signal.
- **Storage:** `data/scan-outcomes.json`, with the same key as your ratings (frame + candle + symbol), one entry
  for each check point. A point is written once and never changes.
- **On the page:** under your rating buttons, a short line with the points that are known, e.g. "0: +0.8% · 1: +1.9% ·
  2: -0.4%", in blue for a success and red for a wrong signal.
- **Analysis:** when you ask, I compare your rating, the quality score and the automatic grade.

### Open questions
1. Success: decided (24/12/26): the return of the stock alone.
2. The line between success and neutral: 1% on days 0-2 and 3% after 2 weeks (default)?
3. Show the results on the page (default), or only keep them for the analysis?
4. Two weeks = 10 trading days: right?

## The volume point on a jump (30/12/26)
After UPBD of 30/10/26 (a buy with 2.2 times the volume, so no volume point), the volume point is also given above
2 times the average when the day closed above the close before it and in the top quarter of its range. Eli asked for it
after the check below ("תוסיף בכל זאת").

The broad check with the new rule, daily buys from 24/12/25 to 29/12/26, candles to 29/12/26, 4,461 stocks, the volume
filter of $5M, mean excess over SPY (in brackets: the share above SPY):

| Group | Signals | 21d | 42d | 63d |
|---|---|---|---|---|
| Base line | 564,177 | -0.92% (46%) | -1.69% (43%) | -2.65% (41%) |
| Old rule, score 4+ | 4,857 | +0.02% (48%) | +0.06% (46%) | -0.79% (42%) |
| New rule, score 4+ | 5,012 | +0.05% (48%) | +0.17% (46%) | -0.78% (43%) |
| From 3 to 4 with the new rule | 155 | +0.95% (45%) | +3.71% (53%) | -0.37% (48%) |
| Volume above 2x, strong close | 519 | -1.46% (44%) | -2.49% (41%) | -6.11% (38%) |
| Volume above 2x, other close | 848 | -5.11% (40%) | -8.59% (35%) | -11.08% (32%) |

The change is small. A jump in volume is still the worst group, mostly without a strong close.

## The price cross on a jump in volume (30/12/26)
UPBD of 29/10/26 had a gap and +18% on 3.3 times the volume, but the candle was not above SMA 200 as a whole (low 17.63,
SMA 200 18.87), so the buy came only on 30/10. Now, on a jump in volume (above 2 times) with a strong close, the close
above SMA 200 is enough for a price cross (Eli: "מה הייתה משנה שהאיתות... כן היה נכנס... זה מה שתשנה").
UPBD of 29/10/26 is now a buy with score 4.

The broad check, the same data as above:

| Group | Signals | 5d | 21d | 42d | 63d |
|---|---|---|---|---|---|
| Base line | 564,177 | -0.25% (47%) | -0.92% (46%) | -1.69% (43%) | -2.65% (41%) |
| Before, score 3+ | 7,487 | -0.35% (46%) | -0.09% (48%) | -0.05% (46%) | -1.02% (42%) |
| After, score 3+ | 7,611 | -0.35% (45%) | -0.10% (48%) | -0.06% (46%) | -1.04% (42%) |
| Added, all scores | 226 | -1.38% (43%) | -4.25% (45%) | -8.25% (40%) | -10.13% (36%) |
| Added, score 3+ (shown) | 124 | -0.29% (44%) | -0.40% (45%) | -0.48% (48%) | -2.26% (40%) |
| Added, score 4+ | 61 | +1.58% (51%) | +2.95% (54%) | -0.58% (51%) | -2.47% (34%) |

No signal was removed. The added signals with score 3+ are about the same as the other buys, and better than the base
line. With a low score they are bad, but the scan does not show them.
