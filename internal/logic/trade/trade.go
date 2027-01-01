// Package trade wraps the Alpaca trading API: paper by default, live only for the configured live account.
package trade

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/shopspring/decimal"

	"alpaca-app/internal/consts"
	"alpaca-app/internal/model"
)

// PaperURL is the default, hard-coded on purpose: the SDK defaults to the live (real money) API.
const PaperURL = "https://paper-api.alpaca.markets"

var newYork = mustLoad("America/New_York")

// userErr marks a Hebrew message as safe to show the user.
func userErr(msg string) error { return gerror.NewCode(consts.CodeUser, msg) }

func Account(ctx context.Context) (*model.Account, error) {
	a, err := clientOf(ctx).GetAccount()
	if err != nil {
		return nil, err
	}
	return &model.Account{Equity: a.Equity, Cash: a.Cash, BuyingPower: a.BuyingPower}, nil
}

// Asset returns company data; an unknown symbol is a user error.
func Asset(ctx context.Context, symbol string) (*model.Asset, error) {
	a, err := accounts[0].client.GetAsset(symbol) // company data, the same in all accounts
	var apiErr *alpaca.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
		return nil, userErr("הסימול " + symbol + " לא נמצא")
	}
	if err != nil {
		return nil, err
	}
	return &model.Asset{
		Name: a.Name, Exchange: a.Exchange, Tradable: a.Tradable, Shortable: a.Shortable, Fractionable: a.Fractionable, Options: slices.Contains(a.Attributes, "has_options"),
	}, nil
}

// Notes is the user's note per Alpaca order id (see package notes).
type Notes = map[string]string

func Positions(ctx context.Context, notes Notes) ([]model.Position, error) {
	ps, err := clientOf(ctx).GetPositions()
	if err != nil {
		return nil, err
	}
	var os []alpaca.Order
	if len(ps) > 0 && len(notes) > 0 {
		// ponytail: one page of the newest 500 orders; older notes do not show on the position.
		if os, err = clientOf(ctx).GetOrders(alpaca.GetOrdersRequest{Status: "all", Limit: 500, Direction: "desc"}); err != nil {
			return nil, err
		}
	}
	out := make([]model.Position, len(ps))
	for i, p := range ps {
		out[i] = model.Position{
			Notes:  positionNotes(os, p.Symbol, p.Qty, notes),
			Symbol: p.Symbol, Qty: p.Qty, AvgEntryPrice: p.AvgEntryPrice,
			CurrentPrice: p.CurrentPrice, MarketValue: p.MarketValue, UnrealizedPL: p.UnrealizedPL,
		}
	}
	return out, nil
}

// positionNotes returns the notes of the fills that built the open position, newest first. It goes back
// from the open quantity (negative for a short) until the position was zero; older fills belong to past trades.
// ponytail: a stock split changes the quantity, and then notes of past trades can show too.
func positionNotes(os []alpaca.Order, symbol string, qty decimal.Decimal, notes Notes) []model.OrderNote {
	fills := []alpaca.Order{}
	for _, o := range os {
		if o.Symbol == symbol && o.FilledAt != nil && o.FilledQty.IsPositive() {
			fills = append(fills, o)
		}
	}
	slices.SortStableFunc(fills, func(a, b alpaca.Order) int { return b.FilledAt.Compare(*a.FilledAt) })
	out := []model.OrderNote{}
	for _, o := range fills {
		if qty.IsZero() {
			break
		}
		if o.Side == alpaca.Buy {
			qty = qty.Sub(o.FilledQty)
		} else {
			qty = qty.Add(o.FilledQty)
		}
		out = appendNote(out, o, notes)
	}
	return out
}

// appendNote adds the note of a filled order, if it has one.
func appendNote(out []model.OrderNote, o alpaca.Order, notes Notes) []model.OrderNote {
	if notes[o.ID] == "" {
		return out
	}
	return append(out, model.OrderNote{
		Day: o.FilledAt.In(newYork).Format(time.DateOnly), Side: string(o.Side), Text: notes[o.ID],
	})
}

func openOrders(ctx context.Context, symbols ...string) ([]alpaca.Order, error) {
	a := accountOf(ctx)
	client := a.client
	req := alpaca.GetOrdersRequest{Status: "open", Limit: 500, Direction: "desc", Symbols: symbols}
	var orders []alpaca.Order
	seen := map[string]bool{}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, err := client.GetOrders(req)
		if err != nil {
			return nil, err
		}
		orders = append(orders, page...)
		if len(page) < req.Limit {
			return orders, nil
		}
		id := page[len(page)-1].ID
		if id == "" || seen[id] {
			return nil, errors.New("open order cursor did not advance")
		}
		seen[id] = true
		client = a.pageClient(id)
	}
}

// Orders returns all open orders or the newest 500 orders in any status.
func Orders(ctx context.Context, all bool, notes Notes) ([]model.Order, error) {
	var os []alpaca.Order
	var err error
	if all {
		os, err = clientOf(ctx).GetOrders(alpaca.GetOrdersRequest{Status: "all", Limit: 500, Direction: "desc"})
	} else {
		os, err = openOrders(ctx)
	}
	if err != nil {
		return nil, err
	}
	out := make([]model.Order, len(os))
	for i := range os {
		out[i] = toOrder(&os[i])
		out[i].Note = notes[os[i].ID]
	}
	return out, nil
}

// Fills returns the filled orders of one symbol in the last N days, oldest first.
// ponytail: one page of 500 closed orders; page with Until if a symbol gets more trades than that.
func Fills(ctx context.Context, symbol string, days int, notes Notes) ([]model.Fill, error) {
	os, err := clientOf(ctx).GetOrders(alpaca.GetOrdersRequest{
		Status: "closed", Limit: 500, Direction: "asc", Symbols: []string{strings.ToUpper(symbol)},
		After: time.Now().AddDate(0, 0, -days),
	})
	if err != nil {
		return nil, err
	}
	return toFills(os, notes), nil
}

// toFills keeps the orders that filled at least in part (a canceled order can have a partial fill).
func toFills(os []alpaca.Order, notes Notes) []model.Fill {
	out := []model.Fill{}
	for _, o := range os {
		if o.FilledAt == nil || o.FilledAvgPrice == nil || !o.FilledQty.IsPositive() {
			continue
		}
		out = append(out, model.Fill{
			Day: o.FilledAt.In(newYork).Format(time.DateOnly), At: o.FilledAt.UTC().Format("2006-01-02T15:04"), Side: string(o.Side), Qty: o.FilledQty, Price: *o.FilledAvgPrice, Note: notes[o.ID],
		})
	}
	return out
}

// Closed returns the stocks with no open position whose filled buys and sells are equal, last closed first.
// ponytail: one page of the newest 500 closed orders; page with Until if the account gets more trades than that.
func Closed(ctx context.Context, notes Notes) ([]model.Closed, error) {
	os, err := clientOf(ctx).GetOrders(alpaca.GetOrdersRequest{Status: "closed", Limit: 500, Direction: "desc"})
	if err != nil {
		return nil, err
	}
	ps, err := clientOf(ctx).GetPositions()
	if err != nil {
		return nil, err
	}
	open := map[string]bool{}
	for _, p := range ps {
		open[p.Symbol] = true
	}
	return toClosed(os, open, notes), nil
}

// toClosed groups the fills by symbol. A symbol whose buys and sells differ (still open, or older
// fills out of the page) has no true realized P/L, so it is left out.
func toClosed(os []alpaca.Order, open map[string]bool, notes Notes) []model.Closed {
	type sums struct {
		buyQty, buyCost, sellQty, sellCost decimal.Decimal
		day                                string
		notes                              []model.OrderNote
	}
	bySymbol := map[string]*sums{}
	for _, o := range os {
		if open[o.Symbol] || o.FilledAt == nil || o.FilledAvgPrice == nil || !o.FilledQty.IsPositive() {
			continue
		}
		s := bySymbol[o.Symbol]
		if s == nil {
			s = &sums{notes: []model.OrderNote{}}
			bySymbol[o.Symbol] = s
		}
		if day := o.FilledAt.In(newYork).Format(time.DateOnly); day > s.day {
			s.day = day
		}
		s.notes = appendNote(s.notes, o, notes)
		cost := o.FilledQty.Mul(*o.FilledAvgPrice)
		if o.Side == alpaca.Buy {
			s.buyQty, s.buyCost = s.buyQty.Add(o.FilledQty), s.buyCost.Add(cost)
		} else {
			s.sellQty, s.sellCost = s.sellQty.Add(o.FilledQty), s.sellCost.Add(cost)
		}
	}
	out := []model.Closed{}
	for sym, s := range bySymbol {
		if !s.buyQty.IsPositive() || !s.buyQty.Equal(s.sellQty) {
			continue
		}
		out = append(out, model.Closed{
			Symbol: sym, Qty: s.buyQty, Day: s.day,
			AvgBuy: s.buyCost.Div(s.buyQty).Round(4), AvgSell: s.sellCost.Div(s.sellQty).Round(4),
			RealizedPL: s.sellCost.Sub(s.buyCost), Notes: s.notes,
		})
	}
	slices.SortFunc(out, func(a, b model.Closed) int {
		if c := strings.Compare(b.Day, a.Day); c != 0 {
			return c
		}
		return strings.Compare(a.Symbol, b.Symbol)
	})
	return out
}

func PlaceOrder(ctx context.Context, in model.OrderInput) (*model.Order, error) {
	req, err := BuildOrder(in)
	if err != nil {
		return nil, err
	}
	if in.Short {
		if err := checkShort(ctx, req); err != nil {
			return nil, err
		}
	}
	client := clientOf(ctx)
	req.ClientOrderID = in.ClientOrderID
	if req.ClientOrderID == "" {
		req.ClientOrderID = rand.Text()
	}
	o, err := client.PlaceOrder(req)
	if err != nil {
		if !uncertain(err) {
			return nil, rejected(err, "הפקודה נדחתה")
		}
		// A lost reply is not a rejection. Look up the same order, never submit it again.
		o, err = client.GetOrderByClientOrderID(req.ClientOrderID)
		if err != nil || o.ID == "" || o.ClientOrderID != req.ClientOrderID {
			return nil, gerror.NewCode(consts.CodeOrderUnknown, consts.MsgOrderUnknown+" "+req.ClientOrderID)
		}
	}
	res := toOrder(o)
	return &res, nil
}

func uncertain(err error) bool {
	var apiErr *alpaca.APIError
	return !errors.As(err, &apiErr) || apiErr.StatusCode == 408 || apiErr.StatusCode >= 500
}

// checkShort reads the asset and the open position, and refuses an order that would not open a short.
func checkShort(ctx context.Context, req alpaca.PlaceOrderRequest) error {
	asset, err := clientOf(ctx).GetAsset(req.Symbol)
	if err != nil {
		return rejected(err, "הפקודה נדחתה")
	}
	pos, err := clientOf(ctx).GetPosition(req.Symbol)
	var apiErr *alpaca.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode == 404 {
		pos, err = nil, nil // no open position
	}
	if err != nil {
		return rejected(err, "הפקודה נדחתה")
	}
	return shortError(req, asset, pos)
}

// shortError holds the rules of a short sale: whole shares, a stock Alpaca can lend (easy to borrow),
// and no open long position, because the same order would then sell that position. pos is nil when there is none.
func shortError(req alpaca.PlaceOrderRequest, asset *alpaca.Asset, pos *alpaca.Position) error {
	switch {
	case req.Side != alpaca.Sell:
		return userErr("שורט אפשרי רק בפקודת מכירה")
	case !req.Qty.IsInteger():
		return userErr("בשורט הכמות חייבת להיות מספר שלם")
	case !asset.Tradable || !asset.Shortable || !asset.EasyToBorrow:
		return userErr("המניה לא זמינה לשורט ב-Alpaca")
	case pos != nil && pos.Qty.IsPositive():
		return userErr("יש פוזיציית לונג פתוחה, יש לסגור אותה לפני שורט")
	}
	return nil
}

func CancelOrder(ctx context.Context, id string) error {
	return rejected(clientOf(ctx).CancelOrder(id), "לא ניתן לבטל את הפקודה")
}

// ClosePosition closes the whole position with a market order (Alpaca sells a long, buys back a short).
// Its stop losses are canceled first: they reserve the shares, and Alpaca would refuse the close.
func ClosePosition(ctx context.Context, symbol string) (*model.Order, error) {
	symbol = strings.ToUpper(symbol)
	prefix := "לא ניתן לסגור את הפוזיציה " + symbol
	canceled, err := cancelStops(ctx, symbol)
	if canceled > 0 {
		prefix += " (הסטופ שלה בוטל, והיא ללא הגנה)"
	}
	if err != nil {
		return nil, closeFailed(ctx, err, prefix, canceled > 0)
	}
	o, err := clientOf(ctx).ClosePosition(symbol, alpaca.ClosePositionRequest{})
	if err != nil {
		if uncertain(err) {
			msg := symbol + " " + consts.MsgOrderUnknown
			if canceled > 0 {
				msg += " הסטופ בוטל והפוזיציה עלולה להישאר ללא הגנה."
			}
			return nil, gerror.NewCode(consts.CodeUser, msg)
		}
		return nil, closeFailed(ctx, err, prefix, canceled > 0)
	}
	res := toOrder(o)
	return &res, nil
}

// closeFailed is the error of a close. When a stop was canceled the user must know it, whatever the error is.
func closeFailed(ctx context.Context, err error, prefix string, noStop bool) error {
	err = rejected(err, prefix)
	if noStop && gerror.Code(err) != consts.CodeUser {
		g.Log().Errorf(ctx, "close position: %+v", err)
		return userErr(prefix)
	}
	return err
}

// BuildOrder turns user input into an SDK order request. Day orders, except an order with a stop loss: the stop
// gets the time in force of its order, and a day stop would leave the position without protection the next day.
func BuildOrder(in model.OrderInput) (alpaca.PlaceOrderRequest, error) {
	qty, err := decimal.NewFromString(strings.TrimSpace(in.Qty))
	if err != nil || !qty.IsPositive() {
		return alpaca.PlaceOrderRequest{}, userErr("הכמות חייבת להיות מספר חיובי")
	}
	req := alpaca.PlaceOrderRequest{
		Symbol:      strings.ToUpper(strings.TrimSpace(in.Symbol)),
		Qty:         &qty,
		Side:        alpaca.Side(in.Side),
		Type:        alpaca.OrderType(in.Type),
		TimeInForce: alpaca.Day,
	}
	if req.Side != alpaca.Buy && req.Side != alpaca.Sell {
		return alpaca.PlaceOrderRequest{}, userErr("כיוון פקודה לא נתמך")
	}
	switch req.Type {
	case alpaca.Market:
	case alpaca.Limit:
		price, err := decimal.NewFromString(strings.TrimSpace(in.LimitPrice))
		if err != nil || !price.IsPositive() {
			return alpaca.PlaceOrderRequest{}, userErr("בפקודת לימיט יש להזין מחיר חיובי")
		}
		req.LimitPrice = &price
	default:
		return alpaca.PlaceOrderRequest{}, userErr("סוג פקודה לא נתמך")
	}
	if in.StopPrice != "" {
		stop, err := decimal.NewFromString(strings.TrimSpace(in.StopPrice))
		if err != nil || !stop.IsPositive() {
			return alpaca.PlaceOrderRequest{}, userErr("מחיר הסטופ חייב להיות מספר חיובי")
		}
		if !qty.IsInteger() {
			return alpaca.PlaceOrderRequest{}, userErr("בפקודה עם סטופ הכמות חייבת להיות מספר שלם")
		}
		req.OrderClass, req.StopLoss, req.TimeInForce = alpaca.OTO, &alpaca.StopLoss{StopPrice: &stop}, alpaca.GTC
		if in.TakeProfit != "" {
			limit, err := decimal.NewFromString(strings.TrimSpace(in.TakeProfit))
			if err != nil || !limit.IsPositive() {
				return alpaca.PlaceOrderRequest{}, userErr("מחיר יעד הרווח חייב להיות מספר חיובי")
			}
			req.OrderClass, req.TakeProfit = alpaca.Bracket, &alpaca.TakeProfit{LimitPrice: &limit}
		}
	}
	return req, nil
}

// rejected turns an Alpaca 4xx (e.g. insufficient buying power) into a user error with Alpaca's reason.
// Other errors (network, 5xx, bad API keys) pass through and stay hidden from the user.
func rejected(err error, prefix string) error {
	var apiErr *alpaca.APIError
	if errors.As(err, &apiErr) && apiErr.StatusCode >= 400 && apiErr.StatusCode < 500 && apiErr.StatusCode != 401 {
		return userErr(prefix + ": " + apiErr.Message)
	}
	return err
}

func toOrder(o *alpaca.Order) model.Order {
	return model.Order{
		ID: o.ID, CreatedAt: o.CreatedAt, Symbol: o.Symbol, Side: string(o.Side), Type: string(o.Type),
		Qty: o.Qty, LimitPrice: o.LimitPrice, StopPrice: o.StopPrice, FilledAvgPrice: o.FilledAvgPrice, Status: o.Status,
	}
}

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}
