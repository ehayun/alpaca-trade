package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/model"
)

type BarsReq struct {
	g.Meta   `path:"/bars" method:"get" tags:"Market" summary:"Daily, weekly or 4-hour candles for the last N days"`
	Symbol   string `json:"symbol" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
	Days     int    `json:"days" d:"300" v:"between:1,3650#מספר הימים חייב להיות בין 1 ל-3650"`
	Weekly   bool   `json:"weekly"`
	H4       bool   `json:"h4"`                                      // candles of 4 hours; days: at most 730
	Kell     bool   `json:"kell"`                                    // add the Kell indicator
	Wave3    bool   `json:"wave3"`                                   // add the setups of Elliott waves 1 and 2
	Averages string `json:"averages" d:"EMA20,EMA100,EMA200,SMA200"` // moving averages: type and period (2 to 400)
}

type BarsRes struct {
	Symbol string `json:"symbol"`
	model.Chart
}

type InfoReq struct {
	g.Meta `path:"/info" method:"get" tags:"Market" summary:"Company data, today's price and recent news"`
	Symbol string `json:"symbol" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
}

type InfoRes = model.StockInfo

type NewsSummaryReq struct {
	g.Meta `path:"/news-summary" method:"get" tags:"Market" summary:"Short Hebrew summary of recent news, by Claude"`
	Symbol string `json:"symbol" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
}

type NewsSummaryRes struct {
	Symbol  string `json:"symbol"`
	Summary string `json:"summary"`
}

type PricesReq struct {
	g.Meta  `path:"/prices" method:"get" tags:"Market" summary:"Latest price for up to 100 symbols, also outside regular hours"`
	Symbols string `json:"symbols" v:"required|regex:^[A-Za-z.]{1,10}(,[A-Za-z.]{1,10}){0,99}$#יש להזין סימולים|רשימת הסימולים לא תקינה"`
}

type PricesRes struct {
	Prices map[string]model.Quote `json:"prices"`
}
