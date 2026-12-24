package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/outcomes"
	"alpaca-app/internal/logic/ratings"
	"alpaca-app/internal/model"
)

type StartReq struct {
	g.Meta       `path:"/scan" method:"post" tags:"Scanner" summary:"Start an EMA or SMA 200 turn scan of the S&P 500, Nasdaq-100 and Dow 30"`
	MaxSpreadPct float64  `json:"maxSpreadPct" v:"between:0.1,20#הפער חייב להיות בין 0.1% ל-20%"`                   // 0 or missing = config default
	PriceClose   bool     `json:"priceClose"`                                                                       // the close must also be inside the limit
	Weekly       bool     `json:"weekly"`                                                                           // weekly candles, as on the chart
	H4           bool     `json:"h4"`                                                                               // candles of 4 hours, as on the chart; not with weekly
	SMATurn      bool     `json:"smaTurn"`                                                                          // find SMA 200 color changes that held for the last two bars, not close EMAs
	MACDConfirm  bool     `json:"macdConfirm"`                                                                      // with smaTurn: color changes that MACD confirmed on the last bar
	Window       int      `json:"window" d:"30" v:"between:2,200#חלון האישור חייב להיות בין 2 ל-200 נרות"`          // with macdConfirm: the most bars since the color change
	Strategy     bool     `json:"strategy"`                                                                         // signals of the SMA 200 + MACD + Ichimoku strategy; of the settings above it uses only h4
	TrendBot     bool     `json:"trendBot"`                                                                         // signals of the seven-indicator strategy (docs/trend-bot-strategy.md); of the settings above it uses weekly and h4
	MinVolume    *float64 `json:"minVolume" v:"between:0,1000#המחזור המינימלי חייב להיות בין 0 ל-1000 מיליון דולר"` // see model.ScanStatus; missing = config default, 0 = no limit
}

type StartRes = model.ScanStatus

type StatusReq struct {
	g.Meta `path:"/scan" method:"get" tags:"Scanner" summary:"Scan progress, or the result of the last scan"`
}

type StatusRes = model.ScanStatus

type SavedReq struct {
	g.Meta `path:"/scan/saved" method:"get" tags:"Scanner" summary:"The scan saved in the result file; null if there is none"`
}

type SavedRes = model.ScanStatus

type StatsReq struct {
	g.Meta `path:"/scan/stats" method:"get" tags:"Scanner" summary:"Statistics of the last scans, newest first"`
}

type StatsRes struct {
	Stats []model.ScanStat `json:"stats"`
}

type H4Req struct {
	g.Meta `path:"/scan/h4" method:"get" tags:"Scanner" summary:"How many stocks have their 4-hour candles in the store"`
}

type H4Res = model.H4Progress

type SymbolsReq struct {
	g.Meta `path:"/symbols" method:"get" tags:"Scanner" summary:"All symbols of the S&P 500, Nasdaq-100 and Dow 30, sorted"`
}

type SymbolsRes struct {
	Symbols []string `json:"symbols"`
}

type RatingsReq struct {
	g.Meta `path:"/scan/ratings" method:"get" tags:"Scanner" summary:"The user's ratings of the signals of one strategy scan"`
	Candle string `json:"candle" v:"required"` // model.ScanStatus.Candle
	H4     bool   `json:"h4"`
}

type RatingsRes struct {
	Ratings map[string]ratings.Rating `json:"ratings"` // by symbol
}

type RateReq struct {
	g.Meta `path:"/scan/rating" method:"post" tags:"Scanner" summary:"Save the user's rating of one signal; an empty rating deletes it"`
	Candle string `json:"candle" v:"required"`
	H4     bool   `json:"h4"`
	Symbol string `json:"symbol" v:"required"`
	Signal string `json:"signal" v:"required|in:buy,exit"`
	Rating string `json:"rating" v:"in:good,neutral,bad"`
	Reason string `json:"reason" v:"max-length:300#הסיבה ארוכה מדי"`
}

type RateRes struct{}

type OutcomesReq struct {
	g.Meta `path:"/scan/outcomes" method:"get" tags:"Scanner" summary:"The automatic rating of the signals of one strategy scan by what the price did after them"`
	Candle string `json:"candle" v:"required"`
	H4     bool   `json:"h4"`
}

type OutcomesRes struct {
	Outcomes map[string]outcomes.Signal `json:"outcomes"` // by symbol
}
