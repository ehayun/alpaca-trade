package valuation

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	v1 "alpaca-app/api/valuation/v1"
	"alpaca-app/internal/logic/fundamentals"
	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/logic/valuation"
	"alpaca-app/internal/model"
)

type ControllerV1 struct {
	runner *valuation.Runner
}

// NewV1 reads the limits from config.yaml. Without a key the screen works on the figures that are in the
// data file, and nothing refreshes them.
func NewV1(ctx context.Context, key string) (*ControllerV1, error) {
	var rules valuation.Rules
	if err := g.Cfg().MustGet(ctx, "valuation").Scan(&rules); err != nil {
		return nil, gerror.Wrap(err, "valuation rules in config.yaml")
	}
	if rules.MinIndustry < 1 || rules.MinScore < 1 {
		return nil, gerror.New("config.yaml has no valuation rules")
	}
	data := &fundamentals.Refresher{
		File:   g.Cfg().MustGet(ctx, "fundamentals.file", "data/fundamentals.json").String(),
		Listed: trade.Listed,
		Weekly: func(ctx context.Context, symbols []string, days int) (map[string][]model.Candle, error) {
			return market.CandlesMulti(ctx, symbols, days, true)
		},
	}
	if key != "" {
		data.Provider = fundamentals.EODHD{Key: key}
	}
	return &ControllerV1{&valuation.Runner{Rules: rules, Data: data, Candles: market.CandlesMulti}}, nil
}

// Refresh keeps the figures up to date until ctx ends. It is not a method: GoFrame takes every exported method of a
// controller for a handler.
func Refresh(ctx context.Context, c *ControllerV1) { c.runner.Data.Run(ctx) }

func (c *ControllerV1) Start(ctx context.Context, req *v1.StartReq) (res *v1.StartRes, err error) {
	s, err := c.runner.Start(ctx)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	s := c.runner.Status()
	return &s, nil
}

func (c *ControllerV1) Industries(ctx context.Context, req *v1.IndustriesReq) (res *v1.IndustriesRes, err error) {
	list, err := c.runner.Industries()
	if err != nil {
		return nil, gerror.Wrap(err, "list industries")
	}
	return &v1.IndustriesRes{Industries: list}, nil
}
