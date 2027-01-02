package scanner

import (
	"context"
	"maps"
	"slices"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gres"

	v1 "alpaca-app/api/scanner/v1"
	"alpaca-app/internal/consts"
	userlists "alpaca-app/internal/logic/lists"
	"alpaca-app/internal/logic/market"
	"alpaca-app/internal/logic/outcomes"
	"alpaca-app/internal/logic/ratings"
	"alpaca-app/internal/logic/scanner"
	"alpaca-app/internal/logic/trade"
	"alpaca-app/internal/logic/trader"
	"alpaca-app/internal/model"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 { return &ControllerV1{} }

func (c *ControllerV1) Start(ctx context.Context, req *v1.StartReq) (res *v1.StartRes, err error) {
	opts, err := scanOptions(ctx, model.RepeatSettings{
		H4: req.H4, Frame: req.Frame, Combined: req.Combined, Trend: req.Trend, Momentum: req.Momentum, Activity: req.Activity,
		List: req.List, MinVolume: req.MinVolume, Account: trade.AccountID(ctx),
	})
	if err != nil {
		return nil, err
	}
	opts.Test, opts.AsOf = opts.Test || req.Test || req.AsOf != "", req.AsOf
	s := scanner.Start(opts)
	return &s, nil
}

// scanOptions are the options of a manual scan, or of a run of the repeated scan, with the settings s. A scan of a
// saved list has no volume limit and is a test.
func scanOptions(ctx context.Context, s model.RepeatSettings) (opts scanner.Options, err error) {
	minVolume := DefaultMinVolume(ctx)
	if s.MinVolume != nil {
		minVolume = *s.MinVolume
	}
	var symbols []string
	if s.List != "" {
		if symbols, err = listSymbols(ctx, s.List); err != nil {
			return opts, err
		}
		minVolume, opts.Test = 0, true
	}
	if s.Activity {
		s.Momentum = false
	}
	if s.Momentum || s.Activity {
		s.H4, s.Combined, s.Trend = false, false, false
	}
	if s.H4 || s.Combined || s.Trend || s.Momentum || s.Activity {
		s.Frame = 0 // the 1-hour and 15-minute candles are for the strategy scan only
	}
	if s.Frame == market.M15 && s.List == "" {
		return opts, gerror.NewCode(consts.CodeUser, "סריקה של 15 דקות רצה רק על רשימה שמורה")
	}
	opts.Symbols, opts.List, opts.Account, opts.MinVolume, opts.MinQuality = symbols, s.List, s.Account, minVolume, MinQuality(ctx)
	opts.H4, opts.Combined, opts.Trend = s.H4 && !s.Combined && !s.Trend, s.Combined && !s.Trend, s.Trend
	opts.Momentum, opts.Activity, opts.Frame = s.Momentum, s.Activity, s.Frame
	opts.ResultFile = resultFile(ctx, opts.Combined, s.Trend, s.Momentum, s.Activity)
	opts.StatsFile, opts.OutcomesFile = statsFile(ctx), outcomesConfig(ctx).File
	return opts, nil
}

func (c *ControllerV1) Saved(ctx context.Context, req *v1.SavedReq) (res *v1.SavedRes, err error) {
	if s, err := repeatSaved(ctx); err != nil || s != nil { // while the repeated scan is on: its last result, of any kind
		return s, err
	}
	s, err := scanner.Load(resultFile(ctx, req.Combined, req.Trend, req.Momentum, req.Activity))
	if err != nil {
		return nil, gerror.Wrap(err, "load saved scan")
	}
	return s, nil
}

// DefaultMinVolume is the volume limit of a scan from config.yaml, in millions of dollars a day.
func DefaultMinVolume(ctx context.Context) float64 {
	return g.Cfg().MustGet(ctx, "scanner.minVolume", 5).Float64()
}

// MinQuality is the lowest quality score of a daily buy of the strategy scan, from config.yaml.
func MinQuality(ctx context.Context) int {
	return g.Cfg().MustGet(ctx, "scanner.minQuality", 3).Int()
}

// resultFile is the last scan of the daily, the combined, the trend, the momentum or the active-trading scan.
func resultFile(ctx context.Context, combined, trend, momentum, activity bool) string {
	if activity {
		return g.Cfg().MustGet(ctx, "scanner.activity.resultFile", "data/scan-activity.json").String()
	}
	if momentum {
		return g.Cfg().MustGet(ctx, "scanner.momentum.resultFile", "data/scan-momentum.json").String()
	}
	if trend {
		return g.Cfg().MustGet(ctx, "scanner.trend.resultFile", "data/scan-trend.json").String()
	}
	if combined {
		return g.Cfg().MustGet(ctx, "scanner.combined.resultFile", "data/scan-combined.json").String()
	}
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

func (c *ControllerV1) H4(ctx context.Context, req *v1.H4Req) (res *v1.H4Res, err error) {
	p, err := scanner.H4Progress()
	if err != nil {
		return nil, gerror.Wrap(err, "4-hour candles")
	}
	return &p, nil
}

// KeepH4 keeps the 4-hour candles of all stocks, until ctx ends. It runs only in the packed binary, which is the
// server: a development run does not start a download of hours.
func KeepH4(ctx context.Context) {
	if !gres.IsEmpty() {
		scanner.KeepH4(ctx)
	}
}

// Schedule runs the automatic daily and combined scans with the times from config.yaml, until ctx ends.
func Schedule(ctx context.Context) {
	for _, combined := range []bool{false, true} {
		key := "scanner.schedule"
		if combined {
			key = "scanner.combined.schedule"
		}
		cfg := g.Cfg().MustGet(ctx, key).MapStrVar()
		if !cfg["enabled"].Bool() {
			continue
		}
		go scanner.Schedule(ctx, scanner.Plan{
			First: cfg["first"].Duration(), Every: cfg["every"].Duration(), AfterClose: cfg["afterClose"].Duration(),
		}, scanner.Options{Combined: combined, MinVolume: DefaultMinVolume(ctx), MinQuality: MinQuality(ctx), ResultFile: resultFile(ctx, combined, false, false, false),
			StatsFile: statsFile(ctx), OutcomesFile: outcomesConfig(ctx).File})
	}
}

func (c *ControllerV1) Symbols(ctx context.Context, req *v1.SymbolsReq) (res *v1.SymbolsRes, err error) {
	return &v1.SymbolsRes{Symbols: scanner.Symbols()}, nil
}

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	s := scanner.Status()
	return &s, nil
}

func ratingsFile(ctx context.Context) string {
	return g.Cfg().MustGet(ctx, "scanner.ratingsFile", "data/scan-ratings.json").String()
}

func (c *ControllerV1) Ratings(ctx context.Context, req *v1.RatingsReq) (res *v1.RatingsRes, err error) {
	r, err := ratings.Of(ratingsFile(ctx), req.Candle, req.H4)
	if err != nil {
		return nil, gerror.Wrap(err, "load ratings")
	}
	return &v1.RatingsRes{Ratings: r}, nil
}

func (c *ControllerV1) Rate(ctx context.Context, req *v1.RateReq) (res *v1.RateRes, err error) {
	err = ratings.Set(ratingsFile(ctx), ratings.Rating{
		Candle: req.Candle, H4: req.H4, Symbol: req.Symbol, Signal: req.Signal, Rating: req.Rating, Reason: req.Reason,
	})
	if err != nil {
		return nil, gerror.Wrap(err, "save rating")
	}
	return &v1.RateRes{}, nil
}

// outcomesConfig is scanner.outcomes from config.yaml; a missing or wrong value keeps the default.
func outcomesConfig(ctx context.Context) outcomes.Config {
	cfg := outcomes.Default
	if err := g.Cfg().MustGet(ctx, "scanner.outcomes").Struct(&cfg); err != nil || len(cfg.Days) != len(cfg.Lines) {
		g.Log().Errorf(ctx, "scanner.outcomes in config.yaml: %v, days and lines must have the same length", err)
		return outcomes.Default
	}
	return cfg
}

func (c *ControllerV1) Outcomes(ctx context.Context, req *v1.OutcomesReq) (res *v1.OutcomesRes, err error) {
	o, err := outcomes.Of(outcomesConfig(ctx).File, req.Candle, req.H4)
	if err != nil {
		return nil, gerror.Wrap(err, "load outcomes")
	}
	return &v1.OutcomesRes{Outcomes: o}, nil
}

// KeepOutcomes writes the check points of the strategy signals after each close, until ctx ends. Only the packed
// binary, which is the server, runs it.
func KeepOutcomes(ctx context.Context) {
	if gres.IsEmpty() {
		return
	}
	outcomes.Keep(ctx, outcomesConfig(ctx), func(ctx context.Context, symbols []string, days int) (map[string][]model.Candle, error) {
		out := map[string][]model.Candle{}
		for chunk := range slices.Chunk(symbols, 100) { // as many symbols in one request as the scan
			c, err := market.CandlesMulti(ctx, chunk, days, false)
			if err != nil {
				return nil, err
			}
			maps.Copy(out, c)
		}
		return out, nil
	})
}

func traderConfig(ctx context.Context) trader.Config {
	cfg := g.Cfg().MustGet(ctx, "trader").MapStrVar()
	return trader.Config{
		Dir: cfg["dir"].String(), AfterOpen: cfg["afterOpen"].Duration(), DailyShares: cfg["dailyShares"].Int(),
		H4Shares: cfg["h4Shares"].Int(), TakeProfitPct: cfg["takeProfitPct"].Float64(), StopLossPct: cfg["stopLossPct"].Float64(),
	}
}

// traderActive tells if the trader runs: it is enabled, its account has keys, and this is the packed binary (the
// server), so a development run sends no orders.
func traderActive(ctx context.Context) bool {
	return g.Cfg().MustGet(ctx, "trader.enabled").Bool() && trade.HasAccount(trade.AutoAccount) && !gres.IsEmpty()
}

// KeepTrader runs the automatic trader (docs/auto-trader-plan.md) until ctx ends, when traderActive.
func KeepTrader(ctx context.Context) {
	if traderActive(ctx) {
		trader.Schedule(ctx, traderConfig(ctx), scanner.Options{MinVolume: DefaultMinVolume(ctx), MinQuality: MinQuality(ctx)})
	}
}

func (c *ControllerV1) Trader(ctx context.Context, req *v1.TraderReq) (res *v1.TraderRes, err error) {
	log, err := trader.Log(traderConfig(ctx), 300)
	return &v1.TraderRes{Active: traderActive(ctx), Log: log}, err
}

// listSymbols returns the symbols of the saved list name (the tab of the lists).
func listSymbols(ctx context.Context, name string) ([]string, error) {
	all, err := userlists.Load(g.Cfg().MustGet(ctx, "lists.file", "data/lists.json").String())
	if err != nil {
		return nil, gerror.Wrap(err, "load lists")
	}
	items, ok := all[name]
	if !ok {
		return nil, gerror.NewCode(consts.CodeUser, userlists.MsgNoList)
	}
	symbols := make([]string, 0, len(items))
	for _, it := range items {
		symbols = append(symbols, it.Symbol)
	}
	return symbols, nil
}
