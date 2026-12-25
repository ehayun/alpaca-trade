package trade

import (
	"context"
	"maps"
	"slices"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	v1 "alpaca-app/api/trade/v1"
	"alpaca-app/internal/logic/lists"
)

func listsFile(ctx context.Context) string {
	return g.Cfg().MustGet(ctx, "lists.file", "data/lists.json").String()
}

func (c *ControllerV1) Lists(ctx context.Context, req *v1.ListsReq) (res *v1.ListsRes, err error) {
	all, err := lists.Load(listsFile(ctx))
	if err != nil {
		return nil, gerror.Wrap(err, "load lists")
	}
	res = &v1.ListsRes{Lists: []v1.SymbolList{}}
	for _, name := range slices.Sorted(maps.Keys(all)) {
		res.Lists = append(res.Lists, v1.SymbolList{Name: name, Symbols: all[name]})
	}
	return res, nil
}

func (c *ControllerV1) ListCreate(ctx context.Context, req *v1.ListCreateReq) (res *v1.ListCreateRes, err error) {
	symbols, skipped, err := lists.Create(listsFile(ctx), req.Name, req.Text, req.Items...)
	if err != nil {
		return nil, err
	}
	return &v1.ListCreateRes{Symbols: symbols, Skipped: skipped}, nil
}

func (c *ControllerV1) ListDelete(ctx context.Context, req *v1.ListDeleteReq) (res *v1.ListDeleteRes, err error) {
	return &v1.ListDeleteRes{}, lists.Delete(listsFile(ctx), req.Name)
}

func (c *ControllerV1) ListAdd(ctx context.Context, req *v1.ListAddReq) (res *v1.ListAddRes, err error) {
	symbols, skipped, err := lists.Add(listsFile(ctx), req.Name, req.Text, req.Items...)
	if err != nil {
		return nil, err
	}
	return &v1.ListAddRes{Symbols: symbols, Skipped: skipped}, nil
}

func (c *ControllerV1) ListRemove(ctx context.Context, req *v1.ListRemoveReq) (res *v1.ListRemoveRes, err error) {
	return &v1.ListRemoveRes{}, lists.Remove(listsFile(ctx), req.Name, lists.Item{Symbol: req.Symbol, Date: req.Date})
}

func (c *ControllerV1) Excluded(ctx context.Context, req *v1.ExcludedReq) (res *v1.ExcludedRes, err error) {
	symbols, err := lists.Excluded(lists.ExcludedFile(ctx))
	return &v1.ExcludedRes{Symbols: symbols}, err
}

func (c *ControllerV1) Exclude(ctx context.Context, req *v1.ExcludeReq) (res *v1.ExcludeRes, err error) {
	symbols, err := lists.Exclude(listsFile(ctx), lists.ExcludedFile(ctx), req.Symbol)
	return &v1.ExcludeRes{Symbols: symbols}, err
}

func (c *ControllerV1) Restore(ctx context.Context, req *v1.RestoreReq) (res *v1.RestoreRes, err error) {
	symbols, err := lists.Restore(lists.ExcludedFile(ctx), req.Symbol)
	return &v1.RestoreRes{Symbols: symbols}, err
}
