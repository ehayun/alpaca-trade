package scanner

import (
	"math"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// BotParams are the periods and limits of the seven-indicator strategy (docs/trend-bot-strategy.md). The values
// come from config.yaml, scanner.trendBot.
type BotParams struct {
	McGinley   int     // period of the McGinley Dynamic, the baseline
	ADX        int     // period of ADX
	ADXMin     float64 // no entry below this ADX
	Supertrend int     // ATR period of Supertrend
	Factor     float64 // ATR factor of Supertrend
	RSI        int     // period of RSI; above 50 confirms a long, below 50 a short
	BB         int     // period of the Bollinger bands
	BBMult     float64 // standard deviations of the bands
	BBAvg      int     // the width must be above its simple average of this many candles
	Donchian   int     // the exit: a close beyond the low (long) or high (short) of this many candles before
}

// DefaultBot are the values of the strategy as Eli gave it.
var DefaultBot = BotParams{McGinley: 14, ADX: 14, ADXMin: 25, Supertrend: 10, Factor: 3, RSI: 14, BB: 20, BBMult: 2, BBAvg: 20, Donchian: 20}

// botSeries are the indicators of all candles; long and short tell where all the entry rules hold.
type botSeries struct {
	md, adx, rsi, st, bbw, bbwAvg, low, high []float64
	stUp, long, short                        []bool
}

func botIndicators(c []model.Candle, p BotParams) botSeries {
	n := len(c)
	s := botSeries{
		md:  market.Values(market.McGinley(c, p.McGinley), n),
		adx: market.ADX(c, p.ADX), rsi: market.RSI(c, p.RSI), bbw: market.BBWidth(c, p.BB, p.BBMult),
		long: make([]bool, n), short: make([]bool, n),
	}
	s.st, s.stUp = market.Supertrend(c, p.Supertrend, p.Factor)
	s.bbwAvg = market.SMAOf(s.bbw, p.BBAvg)
	s.low, s.high = market.Donchian(c, p.Donchian)
	for i, x := range c {
		if math.IsNaN(s.md[i] + s.adx[i] + s.rsi[i] + s.st[i] + s.bbwAvg[i]) {
			continue
		}
		strong := s.adx[i] >= p.ADXMin && s.bbw[i] > s.bbwAvg[i]
		s.long[i] = strong && x.Close > s.md[i] && s.stUp[i] && s.rsi[i] > 50
		s.short[i] = strong && x.Close < s.md[i] && !s.stUp[i] && s.rsi[i] < 50
	}
	return s
}

// TrendBot gives the signal of the seven-indicator strategy on the last candle: a buy or a short sale on the
// first candle where all the entry rules hold, and for a held long position an exit when the close is below the
// Donchian low. The values of the last candle are always set. ok is false without enough candles.
func TrendBot(m *model.ScanMatch, c []model.Candle, p BotParams, held bool) (ok bool) {
	if len(c) < 2 {
		return false
	}
	s, i := botIndicators(c, p), len(c)-1
	if math.IsNaN(s.bbwAvg[i] + s.md[i] + s.adx[i] + s.rsi[i] + s.low[i]) {
		return false
	}
	m.Bot = &model.BotValues{
		McGinley: s.md[i], ADX: s.adx[i], ADXMin: p.ADXMin, RSI: s.rsi[i], Supertrend: s.st[i], SupertrendUp: s.stUp[i],
		BBWidth: s.bbw[i], BBWidthAvg: s.bbwAvg[i], ExitLow: s.low[i], ExitHigh: s.high[i],
	}
	switch {
	case held && c[i].Close < s.low[i]:
		m.Signal, m.Held = model.SignalExit, true
	case s.long[i] && !s.long[i-1]:
		m.Signal = model.SignalBuy
	case s.short[i] && !s.short[i-1]:
		m.Signal = model.SignalSell
	}
	return true
}
