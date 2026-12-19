package scanner

import (
	_ "embed"
	"time"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// The stocks of the strategy scan: S&P 500, Russell 2000 and Nasdaq Composite.
//
//go:embed strategy-symbols.txt
var strategyList string

// StrategySymbols returns the stocks of the strategy scan, sorted.
func StrategySymbols() []string { return sortedSymbols(strategyList) }

// minRedDays is the shortest time SMA 200 must be red before a turn to blue counts, in calendar days.
const minRedDays = 14

// StrategyState is the state of the strategy on the last candle.
type StrategyState struct {
	Buy    bool   // buy signal on the last candle
	Exit   bool   // exit signal on the last candle, for the position the strategy itself opened
	Weak   bool   // an exit rule holds on the last candle, with or without a signal
	ArmDay string // with Buy: the day SMA 200 turned blue; empty when the price crossed SMA 200 instead
}

// Strategy runs the rules of the TradingView script "EliChTrade Signals" (SMA200 + MACD + Ichimoku) over all
// candles, oldest first, as Pine does. The price cross is our addition; the script does not have it.
//   - SMA 200 that turns blue (rises) after minRedDays or more of red arms the strategy; a turn to red disarms it.
//   - Price cross, used when the color rule does not hold: the candle before is below SMA 200 or touches it, and
//     this candle is above it as a whole. It counts on this candle only.
//   - Buy: armed or a price cross, no open position, MACD above its signal line with a growing histogram, close
//     above the cloud. One buy for each time it is armed.
//   - Exit: SMA 200 turns red, or else the price crosses it down (the mirror of the rule above), or the close is
//     below the top of the cloud.
//
// ok is false without enough candles to see a color change.
func Strategy(candles []model.Candle) (s StrategyState, ok bool) {
	const first = market.SMAPeriod // index of the first candle with two SMA values, so with a color
	if len(candles) < first+2 {
		return s, false
	}
	sma := tail(market.SMA(candles, market.SMAPeriod), len(candles))
	_, _, h := market.MACD(candles, market.MACDFast, market.MACDSlow, market.MACDSignal)
	hist := tail(h, len(candles))
	cloud := tail(market.CloudTop(candles), len(candles))

	var armed, inPos, wasBlue bool
	var runStart, armDay string
	for i := first; i < len(candles); i++ {
		c := candles[i]
		blue := sma(i) > sma(i-1)
		changed := i > first && blue != wasBlue
		if i == first {
			runStart = c.Time
		}
		if changed {
			if !blue {
				armed = false
			} else if daysBetween(runStart, c.Time) >= minRedDays {
				armed, armDay = true, c.Time
			}
			runStart = c.Time
		}
		wasBlue = blue

		prev := candles[i-1]
		crossUp := prev.Low <= sma(i-1) && c.Low > sma(i)
		crossDown := prev.High >= sma(i-1) && c.High < sma(i)

		// A buy on a price cross can come while SMA 200 is red, so red alone is not weak when the candle is above it.
		s = StrategyState{Weak: c.Close < cloud(i) || c.High < sma(i) || !blue && c.Low <= sma(i)}
		if (armed || crossUp) && !inPos && hist(i) > 0 && hist(i) > hist(i-1) && c.Close > cloud(i) {
			s.Buy = true
			if armed {
				s.ArmDay = armDay
			}
			inPos, armed = true, false
		}
		if inPos && (changed && !blue || crossDown || c.Close < cloud(i)) {
			s.Exit, inPos = true, false
		}
	}
	return s, true
}

// applyState sets the signal of a match. A held stock gets an exit as long as an exit rule holds, so a scan that
// was missed does not hide it, and no second buy.
func applyState(m *model.ScanMatch, s StrategyState, held bool) {
	switch {
	case held && s.Weak || !held && s.Exit:
		m.Signal, m.Held = model.SignalExit, held
	case s.Buy && !held:
		m.Signal, m.FlipDay, m.PriceCross = model.SignalBuy, s.ArmDay, s.ArmDay == ""
	}
}

// tail reads points that end on the last of n candles by the index of the candle.
func tail(pts []model.Point, n int) func(i int) float64 {
	return func(i int) float64 { return pts[i-(n-len(pts))].Value }
}

// daysBetween counts the calendar days between two YYYY-MM-DD days.
func daysBetween(from, to string) int {
	a, _ := time.Parse(time.DateOnly, from)
	b, _ := time.Parse(time.DateOnly, to)
	return int(b.Sub(a).Hours() / 24)
}
