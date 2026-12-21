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
// On 4-hour candles it is minRedH4 candles, as 14 days are 10 daily candles.
const (
	minRedDays = 14
	minRedH4   = 10
)

// breakDays is how many candles a cloud break waits for MACD, the candle of the break included.
const breakDays = 3

// StrategyState is the state of the strategy on the last candle.
type StrategyState struct {
	Buy      bool   // buy signal on the last candle
	Exit     bool   // exit signal on the last candle, for the position the strategy itself opened
	Weak     bool   // an exit rule holds on the last candle, with or without a signal
	ArmDay   string // with Buy: the day SMA 200 turned blue; empty when a replacement rule gave the buy
	BreakDay string // with Buy: the day the price left the cloud upward, when the color rule and the price cross did not hold
}

// Strategy runs the rules of the TradingView script "EliChTrade Signals" (SMA200 + MACD + Ichimoku) over all
// candles, oldest first, as Pine does. The price cross and the cloud break are our additions; the script does not have them.
//   - SMA 200 that turns blue (rises) after minRedDays (or minRedH4) or more of red arms the strategy; a turn to red disarms it.
//   - Price cross, used when the color rule does not hold: the candle before is below SMA 200 or touches it, and
//     this candle is above it as a whole. It counts on this candle only.
//   - Cloud break, for a buy only, used when the two rules above do not hold: the candle before is in the cloud or
//     touches it, and this candle is above it as a whole. It counts for breakDays candles, as long as each close stays above
//     the cloud, so MACD can confirm it late. A buy of any rule uses it up.
//   - Buy: armed, a price cross or a cloud break, MACD above its signal line with a growing histogram, close
//     above the cloud. One buy for each time it is armed. An earlier buy without an exit does not
//     block a new one, which is different from the script.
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
	top, bottom := market.CloudEdges(candles)
	cloud, cloudBottom := tail(top, len(candles)), tail(bottom, len(candles))

	var armed, inPos, wasBlue bool
	var byCloud bool // the open position was bought on a cloud break, maybe below SMA 200
	var runStart, armDay string
	runFrom, h4 := first, market.IsH4(candles)
	var breakDay string // the cloud break that waits for a buy
	var breakAt int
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
			} else if h4 && i-runFrom >= minRedH4 || !h4 && daysBetween(runStart, c.Time) >= minRedDays {
				armed, armDay = true, c.Time
			}
			runStart, runFrom = c.Time, i
		}
		wasBlue = blue

		prev := candles[i-1]
		crossUp := prev.Low <= sma(i-1) && c.Low > sma(i)
		crossDown := prev.High >= sma(i-1) && c.High < sma(i)

		if prev.Low <= cloud(i-1) && prev.High >= cloudBottom(i-1) && c.Low > cloud(i) {
			breakDay, breakAt = c.Time, i
		} else if c.Close <= cloud(i) || i-breakAt >= breakDays {
			breakDay = ""
		}

		// A buy on a price cross can come while SMA 200 is red, so red alone is not weak when the candle is above it.
		s = StrategyState{Weak: c.Close < cloud(i) || c.High < sma(i) || !blue && c.Low <= sma(i)}
		if (armed || crossUp || breakDay != "") && hist(i) > 0 && hist(i) > hist(i-1) && c.Close > cloud(i) {
			s.Buy = true
			if armed {
				s.ArmDay = armDay
			}
			if !armed && !crossUp {
				s.BreakDay = breakDay
			}
			byCloud = s.BreakDay != "" || inPos && byCloud
			inPos, armed, breakDay = true, false, ""
		}
		if inPos && (changed && !blue || crossDown || c.Close < cloud(i)) {
			s.Exit, inPos = true, false
		}
		// After a cloud break the price can be below SMA 200 from the start, so that alone is not weak: the exit rules decide.
		if inPos && byCloud {
			s.Weak = false
		}
	}
	return s, true
}

// applyState sets the signal of a match. The signals of the last candle do not depend on held. In addition, a held
// stock gets an exit as long as an exit rule holds, so a scan that was missed does not hide it.
func applyState(m *model.ScanMatch, s StrategyState, held bool) {
	switch {
	case s.Exit, held && s.Weak && !s.Buy:
		m.Signal, m.Held = model.SignalExit, held
	case s.Buy:
		m.Signal, m.FlipDay, m.BreakDay = model.SignalBuy, s.ArmDay, s.BreakDay
		m.CloudBreak = s.BreakDay != ""
		m.PriceCross = s.ArmDay == "" && !m.CloudBreak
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
