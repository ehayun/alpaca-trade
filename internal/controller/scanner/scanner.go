package scanner

import (
	"context"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	v1 "alpaca-app/api/scanner/v1"
	"alpaca-app/internal/logic/scanner"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 { return &ControllerV1{} }

func (c *ControllerV1) Start(ctx context.Context, req *v1.StartReq) (res *v1.StartRes, err error) {
	limit := req.MaxSpreadPct
	if limit == 0 {
		limit = DefaultMaxSpreadPct(ctx)
	}
	minVolume := DefaultMinVolume(ctx)
	if req.MinVolume != nil {
		minVolume = *req.MinVolume
	}
	s := scanner.Start(scanner.Options{
		MaxSpreadPct: limit, PriceClose: req.PriceClose, Weekly: req.Weekly, SMATurn: req.SMATurn,
		MACDConfirm: req.MACDConfirm, Window: req.Window, Strategy: req.Strategy, MinVolume: minVolume,
		ResultFile: resultFile(ctx), StatsFile: statsFile(ctx),
	})
	return &s, nil
}

func (c *ControllerV1) Saved(ctx context.Context, req *v1.SavedReq) (res *v1.SavedRes, err error) {
	s, err := scanner.Load(resultFile(ctx))
	if err != nil {
		return nil, gerror.Wrap(err, "load saved scan")
	}
	return s, nil
}

// DefaultMaxSpreadPct is the spread limit from config.yaml; the page shows it as the default.
func DefaultMaxSpreadPct(ctx context.Context) float64 {
	return g.Cfg().MustGet(ctx, "scanner.maxSpreadPct", 2).Float64()
}

// DefaultMinVolume is the volume limit of the strategy scan from config.yaml, in millions of dollars a day.
func DefaultMinVolume(ctx context.Context) float64 {
	return g.Cfg().MustGet(ctx, "scanner.minVolume", 5).Float64()
}

func resultFile(ctx context.Context) string {
	return g.Cfg().MustGet(ctx, "scanner.resultFile", "data/scan.json").String()
}

func statsFile(ctx context.Context) string {
	return g.Cfg().MustGet(ctx, "scanner.statsFile", "data/scan-stats.json").String()
}

func (c *ControllerV1) Stats(ctx context.Context, req *v1.StatsReq) (res *v1.StatsRes, err error) {
	stats, err := scanner.LoadStats(statsFile(ctx))
	if err != nil {
		return nil, gerror.Wrap(err, "load scan statistics")
	}
	return &v1.StatsRes{Stats: stats}, nil
}

// Schedule runs the automatic strategy scans with the times from config.yaml, until ctx ends.
func Schedule(ctx context.Context) {
	cfg := g.Cfg().MustGet(ctx, "scanner.schedule").MapStrVar()
	if !cfg["enabled"].Bool() {
		return
	}
	scanner.Schedule(ctx, scanner.Plan{
		First: cfg["first"].Duration(), Every: cfg["every"].Duration(), AfterClose: cfg["afterClose"].Duration(),
	}, scanner.Options{MinVolume: DefaultMinVolume(ctx), ResultFile: resultFile(ctx), StatsFile: statsFile(ctx)})
}

func (c *ControllerV1) Symbols(ctx context.Context, req *v1.SymbolsReq) (res *v1.SymbolsRes, err error) {
	return &v1.SymbolsRes{Symbols: scanner.Symbols()}, nil
}

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	s := scanner.Status()
	return &s, nil
}
