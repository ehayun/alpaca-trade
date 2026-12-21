package trade

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	v1 "alpaca-app/api/trade/v1"
	"alpaca-app/internal/logic/notes"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/model"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 { return &ControllerV1{} }

func notesFile(ctx context.Context) string {
	return g.Cfg().MustGet(ctx, "notes.file", "data/notes.json").String()
}

// loadNotes returns all notes. A notes file that cannot be read must not hide the orders and positions,
// so the error goes to the log and the lists show without notes.
func loadNotes(ctx context.Context) trade.Notes {
	all, err := notes.Load(notesFile(ctx))
	if err != nil {
		g.Log().Errorf(ctx, "load notes: %+v", err)
	}
	return all
}

// saveNote saves the note of an order that Alpaca already accepted. A failure is only marked on the order:
// an error would look like a failed order, and the user could send it again.
func saveNote(ctx context.Context, o *model.Order, text string) {
	if text == "" {
		return
	}
	if err := notes.Set(notesFile(ctx), o.ID, text); err != nil {
		g.Log().Errorf(ctx, "save note of order %s: %+v", o.ID, err)
		o.NoteFailed = true
		return
	}
	o.Note = text
}

func (c *ControllerV1) Account(ctx context.Context, req *v1.AccountReq) (res *v1.AccountRes, err error) {
	if req.Paper {
		ctx = trade.PaperOnly(ctx)
	}
	a, err := trade.Account(ctx)
	if err != nil {
		return nil, err
	}
	return (*v1.AccountRes)(a), nil
}

func (c *ControllerV1) Positions(ctx context.Context, req *v1.PositionsReq) (res *v1.PositionsRes, err error) {
	ps, err := trade.Positions(ctx, loadNotes(ctx))
	if err != nil {
		return nil, err
	}
	return &v1.PositionsRes{Positions: ps}, nil
}

func (c *ControllerV1) Orders(ctx context.Context, req *v1.OrdersReq) (res *v1.OrdersRes, err error) {
	os, err := trade.Orders(ctx, req.Status == "all", loadNotes(ctx))
	if err != nil {
		return nil, err
	}
	return &v1.OrdersRes{Orders: os}, nil
}

func (c *ControllerV1) Fills(ctx context.Context, req *v1.FillsReq) (res *v1.FillsRes, err error) {
	fs, err := trade.Fills(ctx, req.Symbol, req.Days, loadNotes(ctx))
	if err != nil {
		return nil, err
	}
	return &v1.FillsRes{Fills: fs}, nil
}

func (c *ControllerV1) Closed(ctx context.Context, req *v1.ClosedReq) (res *v1.ClosedRes, err error) {
	cs, err := trade.Closed(ctx, loadNotes(ctx))
	if err != nil {
		return nil, err
	}
	return &v1.ClosedRes{Closed: cs}, nil
}

func (c *ControllerV1) PlaceOrder(ctx context.Context, req *v1.PlaceOrderReq) (res *v1.PlaceOrderRes, err error) {
	if req.Paper {
		ctx = trade.PaperOnly(ctx)
	}
	o, err := trade.PlaceOrder(ctx, model.OrderInput{
		ClientOrderID: req.ClientOrderID,
		Symbol:        req.Symbol, Side: req.Side, Type: req.Type, Qty: req.Qty, LimitPrice: req.LimitPrice, StopPrice: req.StopPrice, Short: req.Short,
	})
	if err != nil {
		return nil, err
	}
	saveNote(ctx, o, req.Note)
	return (*v1.PlaceOrderRes)(o), nil
}

func (c *ControllerV1) OrderNote(ctx context.Context, req *v1.OrderNoteReq) (res *v1.OrderNoteRes, err error) {
	if err := notes.Set(notesFile(ctx), req.Id, req.Note); err != nil {
		return nil, gerror.Wrap(err, "save note")
	}
	return &v1.OrderNoteRes{}, nil
}

func (c *ControllerV1) CancelOrder(ctx context.Context, req *v1.CancelOrderReq) (res *v1.CancelOrderRes, err error) {
	if err := trade.CancelOrder(ctx, req.Id); err != nil {
		return nil, err
	}
	return &v1.CancelOrderRes{}, nil
}

func (c *ControllerV1) ClosePosition(ctx context.Context, req *v1.ClosePositionReq) (res *v1.ClosePositionRes, err error) {
	if req.Paper {
		ctx = trade.PaperOnly(ctx)
	}
	o, err := trade.ClosePosition(ctx, req.Symbol)
	if err != nil {
		return nil, err
	}
	saveNote(ctx, o, req.Note)
	return (*v1.ClosePositionRes)(o), nil
}

func (c *ControllerV1) Watchlist(ctx context.Context, req *v1.WatchlistReq) (res *v1.WatchlistRes, err error) {
	symbols, err := trade.Watchlist(ctx, trade.WatchlistName)
	if err != nil {
		return nil, err
	}
	return &v1.WatchlistRes{Symbols: symbols}, nil
}

func (c *ControllerV1) WatchlistAdd(ctx context.Context, req *v1.WatchlistAddReq) (res *v1.WatchlistAddRes, err error) {
	symbols, err := trade.WatchlistAdd(ctx, trade.WatchlistName, req.Symbol)
	if err != nil {
		return nil, err
	}
	return &v1.WatchlistAddRes{Symbols: symbols}, nil
}

func (c *ControllerV1) WatchlistRemove(ctx context.Context, req *v1.WatchlistRemoveReq) (res *v1.WatchlistRemoveRes, err error) {
	return &v1.WatchlistRemoveRes{}, trade.WatchlistRemove(ctx, trade.WatchlistName, req.Symbol)
}

func (c *ControllerV1) Favorites(ctx context.Context, req *v1.FavoritesReq) (res *v1.FavoritesRes, err error) {
	symbols, err := trade.Watchlist(ctx, trade.FavoritesName)
	if err != nil {
		return nil, err
	}
	return &v1.FavoritesRes{Symbols: symbols}, nil
}

func (c *ControllerV1) FavoriteAdd(ctx context.Context, req *v1.FavoriteAddReq) (res *v1.FavoriteAddRes, err error) {
	_, err = trade.WatchlistAdd(ctx, trade.FavoritesName, req.Symbol)
	return &v1.FavoriteAddRes{}, err
}

func (c *ControllerV1) FavoriteRemove(ctx context.Context, req *v1.FavoriteRemoveReq) (res *v1.FavoriteRemoveRes, err error) {
	return &v1.FavoriteRemoveRes{}, trade.WatchlistRemove(ctx, trade.FavoritesName, req.Symbol)
}
