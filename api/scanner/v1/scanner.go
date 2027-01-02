package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/outcomes"
	"alpaca-app/internal/logic/ratings"
	"alpaca-app/internal/logic/trader"
	"alpaca-app/internal/model"
)

type StartReq struct {
	g.Meta    `path:"/scan" method:"post" tags:"Scanner" summary:"Start a scan of the SMA 200 + MACD + Ichimoku strategy"`
	H4        bool     `json:"h4"`                                                                               // candles of 4 hours, as on the chart, not daily
	Combined  bool     `json:"combined"`                                                                         // daily signals that the 4-hour candles confirm (docs/combined-scan-plan.md); not with h4
	Trend     bool     `json:"trend"`                                                                            // the weekly and daily trends, then a looser strategy (docs/trend-scan.md); daily candles; not with the others
	Momentum  bool     `json:"momentum"`                                                                         // a day of +5% with 3 times the volume (docs/momentum-scan.md); closed daily candles; not with the others
	Activity  bool     `json:"activity"`                                                                         // the most traded stocks of the last 20 days; closed daily candles; not with the others
	Frame     int      `json:"frame" v:"in:0,15,60#זמן הסריקה לא תקין"`                                          // the strategy scan on candles of 60 or 15 minutes (15: a saved list only); 0 = daily, or h4
	Test      bool     `json:"test"`                                                                             // a test: nothing is saved (statistics, last scan, history, outcomes)
	AsOf      string   `json:"asOf" v:"date-format:Y-m-d#תאריך הסריקה אינו תקין"`                                // YYYY-MM-DD: scan as of this day; always a test
	List      string   `json:"list" v:"max-length:100"`                                                          // the name of a saved list to scan instead of the index lists: no volume limit, not saved
	MinVolume *float64 `json:"minVolume" v:"between:0,1000#המחזור המינימלי חייב להיות בין 0 ל-1000 מיליון דולר"` // see model.ScanStatus; missing = config default, 0 = no limit
}

type StartRes = model.ScanStatus

type StatusReq struct {
	g.Meta `path:"/scan" method:"get" tags:"Scanner" summary:"Scan progress, or the result of the last scan"`
}

type StatusRes = model.ScanStatus

type SavedReq struct {
	g.Meta   `path:"/scan/saved" method:"get" tags:"Scanner" summary:"The scan saved in the result file; null if there is none"`
	Combined bool `json:"combined"` // the saved combined scan, not the daily one
	Trend    bool `json:"trend"`    // the saved trend scan
	Momentum bool `json:"momentum"` // the saved momentum scan
	Activity bool `json:"activity"` // the saved active-trading scan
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

type TraderReq struct {
	g.Meta `path:"/trader" method:"get" tags:"Scanner" summary:"The log of the automatic trader on its own account"`
}

type TraderRes struct {
	Active bool           `json:"active"` // the account has keys, and the trader runs (the packed binary only)
	Log    []trader.Entry `json:"log"`    // the newest first
}

type RepeatReq struct {
	g.Meta `path:"/scan/repeat" method:"get" tags:"Scanner" summary:"The state of the repeated scan, and its new signals"`
}

type RepeatRes = model.ScanRepeat

type SetRepeatReq struct {
	g.Meta    `path:"/scan/repeat" method:"post" tags:"Scanner" summary:"Turn the repeated scan on with the settings of a scan, or off"`
	On        bool     `json:"on"`
	H4        bool     `json:"h4"`
	Frame     int      `json:"frame" v:"in:0,15,60#זמן הסריקה לא תקין"`
	Combined  bool     `json:"combined"`
	Trend     bool     `json:"trend"`
	Momentum  bool     `json:"momentum"`
	Activity  bool     `json:"activity"`
	List      string   `json:"list" v:"max-length:100"`
	MinVolume *float64 `json:"minVolume" v:"between:0,1000#המחזור המינימלי חייב להיות בין 0 ל-1000 מיליון דולר"`
}

type SetRepeatRes = model.ScanRepeat
