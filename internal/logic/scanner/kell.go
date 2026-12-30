package scanner

import (
	"strings"
	"time"

	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/model"
)

// The Kell scan: the marks of the Kell indicator of the chart (market/kell.go) on the last closed candle.
// A buy is WP, CB or BB; an exit is WD or EX (an extension: a partial sale), of a held stock only.

// closedCandles leaves out the last candle while it is open: the daily candle of openDay, or a 4-hour candle
// before its end.
func closedCandles(c []model.Candle, h4 bool, openDay string, now time.Time) []model.Candle {
	n := len(c)
	if n == 0 {
		return c
	}
	if h4 && market.H4Open(c[n-1].Time, now.Add(-dataDelay)) || !h4 && c[n-1].Time == openDay {
		return c[:n-1]
	}
	return c
}

// kellSignal sets the signal of a match from the marks of the last of the candles, and the state of QQQ (daily
// candles) on it.
func kellSignal(m *model.ScanMatch, c, qqq []model.Candle, h4, held bool) {
	if len(c) == 0 {
		return
	}
	weak := market.KellWeak(c, qqq, h4, false)
	m.Weak = weak(len(c) - 1)
	marks := market.KellMarks(c, market.KellExit(h4), weak)
	if len(marks) == 0 || marks[len(marks)-1].Time != c[len(c)-1].Time {
		return
	}
	k := marks[len(marks)-1] // a buy comes after an extension of the same candle
	switch {
	case k.Kind == "WP" || k.Kind == "CB" || k.Kind == "BB":
		m.Signal, m.Kell = model.SignalBuy, k.Kind
	case held && (k.Kind == "WD" || strings.HasPrefix(k.Kind, "EX")):
		m.Signal, m.Held, m.Kell = model.SignalExit, true, k.Kind
	}
}
