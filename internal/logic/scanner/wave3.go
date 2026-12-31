package scanner

import (
	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// wave3Signal sets a buy when a setup of waves 1 and 2 (market.Wave3) holds on the last of the candles, which
// are closed: before wave 3 starts, or on the candle that starts it (the first close above wave 1).
func wave3Signal(m *model.ScanMatch, c []model.Candle) {
	if len(c) == 0 {
		return
	}
	waves := market.Wave3(c)
	if len(waves) == 0 {
		return
	}
	w := waves[len(waves)-1]
	if last := c[len(c)-1].Time; w.End == "" && (w.Crossed == "" || w.Crossed == last) {
		m.Signal, m.Wave3 = model.SignalBuy, &w
	}
}
