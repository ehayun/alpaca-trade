package scanner

import (
	"context"
	"fmt"
	"regexp"

	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/model"
)

// The momentum scan (docs/momentum-scan.md): the last closed day rose at least momentumJump from the close before,
// with more than momentumVolume times the average volume of the momentumDays days before it. Manual only.
const (
	momentumJump   = 0.05
	momentumVolume = 3.0
	momentumDays   = 63 // about 3 months
)

// notStock finds, by the name in the Alpaca asset list, what is not a plain stock.
// ponytail: names only; a fund without one of these words gets through.
var notStock = regexp.MustCompile(`(?i)\b(etf|etn|fund|\d(\.\d+)?x|ultra\w*|leverage\w*|daily|weeklypay|inverse|bull|bear|short|vix|volatility|warrants?|rights?|units?)\b`)

// momentumSignal gives the buy of the momentum scan from the closed daily candles c.
func momentumSignal(symbol string, c []model.Candle) (model.ScanMatch, bool) {
	n := len(c)
	if n <= momentumDays || c[n-2].Close <= 0 {
		return model.ScanMatch{}, false
	}
	day, prev := c[n-1], c[n-2]
	change := day.Close/prev.Close - 1
	rel := relVolume(c, momentumDays)
	if change < momentumJump || rel <= momentumVolume {
		return model.ScanMatch{}, false
	}
	return model.ScanMatch{
		Symbol: symbol, Close: day.Close, Signal: model.SignalBuy,
		Momentum: &model.Momentum{Change: change * 100, RelVolume: rel, Open: day.Open},
	}, true
}

// momentumAssets removes the matches that are not plain stocks, and sets if Alpaca has options of each. After an
// error the match stays, and its options are not known.
func momentumAssets(ctx context.Context, matches []model.ScanMatch, addError func([]string, error)) []model.ScanMatch {
	out := matches[:0]
	for _, m := range matches {
		a, err := trade.Asset(ctx, m.Symbol)
		if err != nil {
			addError([]string{m.Symbol}, fmt.Errorf("asset: %w", err))
			out = append(out, m)
			continue
		}
		if notStock.MatchString(a.Name) {
			continue
		}
		m.Momentum.Options = &a.Options
		out = append(out, m)
	}
	return out
}
