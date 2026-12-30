package scanner

import (
	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// The limits of the quality checks of a strategy buy. Each check that holds gives one point.
// docs/strategy-scanner.md has the results of these limits on past signals.
const (
	slopeDays    = 20   // trend: SMA 200 is higher than this many days ago
	yearDays     = 252  // high: trading days of the 52-week high
	highShare    = 0.80 // high: the close is at least this part of the 52-week high
	rangeDays    = 14   // days of the average daily range (high - low)
	earlyRanges  = 2.5  // early: the close is at most this many daily ranges above the cloud
	calmRange    = 0.05 // calm: the daily range is at most this part of the close
	volumeDays   = 20   // volume: days of the average volume, the signal day not included
	minRelVolume = 1.0  // volume: at least the average
	maxRelVolume = 2.0  // volume: and not a jump, which is often news,
	strongClose  = 0.75 // unless the day closed up and in its top quarter (Eli, 30/12/26, after UPBD of 30/10/26)
)

// Quality rates a buy of the strategy on the last candle. The candles must be enough for Strategy.
// ponytail: while the day is open its volume is partial, so the volume check can fail early in the day.
func Quality(candles []model.Candle) *model.Quality {
	last := len(candles) - 1
	c := candles[last]
	sma := market.SMA(candles, market.SMAPeriod)
	top, _ := market.CloudEdges(candles)

	high, dayRange, volume := 0.0, 0.0, relVolume(candles, volumeDays)
	for _, x := range candles[max(0, last+1-yearDays):] {
		high = max(high, x.High)
	}
	for _, x := range candles[last+1-rangeDays:] {
		dayRange += (x.High - x.Low) / rangeDays
	}

	now := sma[len(sma)-1].Value
	before := sma[max(0, len(sma)-1-slopeDays)].Value // a short history has fewer days
	q := &model.Quality{
		Trend:  c.Close > now && now > before,
		High:   c.Close >= high*highShare,
		Early:  c.Close-top[len(top)-1].Value <= dayRange*earlyRanges,
		Calm:   dayRange <= c.Close*calmRange,
		Volume: volume >= minRelVolume && (volume <= maxRelVolume || strong(candles)),
	}
	for _, ok := range []bool{q.Trend, q.High, q.Early, q.Calm, q.Volume} {
		if ok {
			q.Score++
		}
	}
	return q
}

// strong tells if the last candle closed above the close before it and in the top quarter of its range.
func strong(candles []model.Candle) bool {
	c, before := candles[len(candles)-1], candles[len(candles)-2]
	return c.Close > before.Close && c.High > c.Low && c.Close-c.Low >= strongClose*(c.High-c.Low)
}

// relVolume is the volume of the last candle against the average of the n candles before it; 0 when that is not known.
func relVolume(candles []model.Candle, n int) float64 {
	last := len(candles) - 1
	sum := 0.0
	for _, c := range candles[max(0, last-n):last] {
		sum += float64(c.Volume)
	}
	if sum == 0 {
		return 0
	}
	return float64(candles[last].Volume) * float64(min(n, last)) / sum
}
