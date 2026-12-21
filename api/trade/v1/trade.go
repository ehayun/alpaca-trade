package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/model"
)

type AccountReq struct {
	g.Meta `path:"/account" method:"get" tags:"Trade" summary:"Account summary"`
	Paper  bool `json:"paper"` // as in PlaceOrderReq
}

type AccountRes model.Account

type PositionsReq struct {
	g.Meta `path:"/positions" method:"get" tags:"Trade" summary:"Open positions"`
}

type PositionsRes struct {
	Positions []model.Position `json:"positions"`
}

type OrdersReq struct {
	g.Meta `path:"/orders" method:"get" tags:"Trade" summary:"Open orders, or with status=all the newest 500 orders"`
	Status string `json:"status" v:"in:open,all#סטטוס לא נתמך"`
}

type OrdersRes struct {
	Orders []model.Order `json:"orders"`
}

type FillsReq struct {
	g.Meta `path:"/fills" method:"get" tags:"Trade" summary:"Filled orders of one symbol in the last N days"`
	Symbol string `json:"symbol" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
	Days   int    `json:"days" v:"required|between:1,3650#יש להזין מספר ימים|מספר הימים חייב להיות בין 1 ל-3650"`
}

type FillsRes struct {
	Fills []model.Fill `json:"fills"`
}

type ClosedReq struct {
	g.Meta `path:"/closed" method:"get" tags:"Trade" summary:"Stocks bought and sold in full, with no open position"`
}

type ClosedRes struct {
	Closed []model.Closed `json:"closed"`
}

type PlaceOrderReq struct {
	g.Meta        `path:"/orders" method:"post" tags:"Trade" summary:"Place a day order (market or limit)"`
	ClientOrderID string `json:"clientOrderId" v:"regex:^[0-9a-f]{32}$#מזהה הפקודה לא תקין"`
	Symbol        string `json:"symbol" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
	Side          string `json:"side" v:"required|in:buy,sell#יש לבחור קנייה או מכירה|יש לבחור קנייה או מכירה"`
	Type          string `json:"type" v:"required|in:market,limit#יש לבחור סוג פקודה|סוג פקודה לא נתמך"`
	Qty           string `json:"qty" v:"required#יש להזין כמות"`
	LimitPrice    string `json:"limitPrice" v:"required-if:type,limit#בפקודת לימיט יש להזין מחיר"`
	StopPrice     string `json:"stopPrice"` // attach a stop loss at this price; the order is then good till canceled
	Short         bool   `json:"short"`     // with side sell: open a short position; refused when a long position is open
	Note          string `json:"note" v:"max-length:500#ההערה ארוכה מדי (עד 500 תווים)"`
	Paper         bool   `json:"paper"` // always use the paper account, also when the page shows the live one (strategy scan)
}

type PlaceOrderRes model.Order

type OrderNoteReq struct {
	g.Meta `path:"/orders/{id}/note" method:"put" tags:"Trade" summary:"Set the note of an order; an empty note deletes it"`
	Id     string `json:"id" in:"path" v:"required|regex:^[0-9a-fA-F-]{36}$#חסר מזהה פקודה|מזהה פקודה לא תקין"`
	Note   string `json:"note" v:"max-length:500#ההערה ארוכה מדי (עד 500 תווים)"`
}

type OrderNoteRes struct{}

type CancelOrderReq struct {
	g.Meta `path:"/orders/{id}" method:"delete" tags:"Trade" summary:"Cancel an open order"`
	Id     string `json:"id" in:"path" v:"required|regex:^[0-9a-fA-F-]{36}$#חסר מזהה פקודה|מזהה פקודה לא תקין"`
}

type CancelOrderRes struct{}

type ClosePositionReq struct {
	g.Meta `path:"/positions/{symbol}" method:"delete" tags:"Trade" summary:"Close a whole position at market price"`
	Symbol string `json:"symbol" in:"path" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
	Note   string `json:"note" v:"max-length:500#ההערה ארוכה מדי (עד 500 תווים)"` // why it was closed
	Paper  bool   `json:"paper"`                                                  // as in PlaceOrderReq
}

type ClosePositionRes model.Order

type WatchlistReq struct {
	g.Meta `path:"/watchlist" method:"get" tags:"Trade" summary:"Symbols of the user's watchlist"`
}

type WatchlistRes struct {
	Symbols []string `json:"symbols"`
}

type WatchlistAddReq struct {
	g.Meta `path:"/watchlist" method:"post" tags:"Trade" summary:"Add a symbol to the watchlist"`
	Symbol string `json:"symbol" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
}

type WatchlistAddRes struct {
	Symbols []string `json:"symbols"`
}

type WatchlistRemoveReq struct {
	g.Meta `path:"/watchlist/{symbol}" method:"delete" tags:"Trade" summary:"Remove a symbol from the watchlist"`
	Symbol string `json:"symbol" in:"path" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
}

type WatchlistRemoveRes struct{}

type FavoritesReq struct {
	g.Meta `path:"/favorites" method:"get" tags:"Trade" summary:"Symbols the user marked as favorite"`
}

type FavoritesRes struct {
	Symbols []string `json:"symbols"`
}

type FavoriteAddReq struct {
	g.Meta `path:"/favorites" method:"post" tags:"Trade" summary:"Mark a symbol as favorite"`
	Symbol string `json:"symbol" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
}

type FavoriteAddRes struct{}

type FavoriteRemoveReq struct {
	g.Meta `path:"/favorites/{symbol}" method:"delete" tags:"Trade" summary:"Remove the favorite mark of a symbol"`
	Symbol string `json:"symbol" in:"path" v:"required|regex:^[A-Za-z.]{1,10}$#יש להזין סימול מניה|סימול המניה לא תקין"`
}

type FavoriteRemoveRes struct{}
