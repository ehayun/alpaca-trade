// Package engine is the automatic trader on its own paper account (docs/auto-engine-plan.md): a regime radar,
// three strategy sleeves in a shadow book with purged walk-forward validation, an allocator, and an execution
// kernel with a circuit breaker. No LLM is in any of these paths.
//
// 30-day rollout (docs/auto-engine-plan.md):
//   - Days 1-10: radar, sleeves and shadow book only. engine.orders is false: the kernel sends no orders.
//   - Days 11-20 (phase 4, engine.orders: true): the kernel sends paper orders for the sleeves that passed validation.
//   - Days 21-30: compare the shadow book with the paper fills, costs and breaker events; Eli decides.
//
// Real money is not possible here: the account client has the paper URL fixed in the code (account.go).
package engine

import "time"

// Params are the limits of the engine, from config.yaml (engine:). Every field has a default in Defaults.
type Params struct {
	Dir    string // folder of the state files, the ledger and the lock
	Orders bool   // the kernel sends orders to the engine account (phase 4); off = the shadow book only

	RadarEvery time.Duration // the regime radar runs this often in trading hours
	SpikePct   float64       // and also when SPY moved more than this, in percent, since the last run
	Reconcile  time.Duration // the kernel compares the account with its own book this often

	YellowDayPct  float64 // the breaker: YELLOW at a loss of the day of this percent
	OrangeDayPct  float64 // ORANGE
	RedWeekPct    float64 // RED at a loss of the week of this percent
	SlipBps       float64 // ORANGE when the average slippage of the last fills is above this
	StaleFeed     time.Duration
	DesyncChecks  int     // RED after this many reconciliations in a row with a difference
	HealthMin     float64 // a sleeve below this live expectancy health ratio gets no weight
	SleeveMax     float64 // the most capital of one sleeve, a share of the equity
	KellyFraction float64 // the part of Kelly, from the lower confidence bound of the edge
	RiskMin       float64 // risk of one trade, a share of the equity: at least
	RiskMax       float64 // and at most
	CorrHaircut   float64 // sleeves whose returns correlate above this share their weight

	VixJumpPct float64 // radar: MACRO_EVENT_RISK when VIXY rose this much in 5 days, in percent
	ShockPct   float64 // radar: MACRO_EVENT_RISK when SPY moved this much in one day
	VolRatio   float64 // radar: VOL_EXPANSION when the volatility of 10 days is this many times that of 60 days
	TrendADX   float64 // radar: QUIET_TREND needs ADX 14 of SPY at least this, and a volatility ratio below 1.1
	Ticks      int     // radar: a new regime counts after this many runs in a row (hysteresis)

	MissRate float64 // shadow book: the share of limit orders that miss although the price traded through
	SlipMin  float64 // shadow book: the least slippage of a market or stop fill, in basis points
	Folds    int     // purged walk-forward: number of test folds
	Embargo  int     // purged walk-forward: candles left out after each test fold
	MinTrade int     // validation: a sleeve needs at least this many trades
}

// Defaults are the values of docs/auto-engine-plan.md.
var Defaults = Params{
	Dir:        "data/engine",
	RadarEvery: 4 * time.Hour, SpikePct: 1.5, Reconcile: 15 * time.Second,
	YellowDayPct: 2, OrangeDayPct: 4, RedWeekPct: 6, SlipBps: 15, StaleFeed: 2 * time.Minute, DesyncChecks: 3,
	HealthMin: 0.40, SleeveMax: 0.35, KellyFraction: 0.25, RiskMin: 0.005, RiskMax: 0.01, CorrHaircut: 0.5,
	VixJumpPct: 15, ShockPct: 2.5, VolRatio: 1.3, TrendADX: 20, Ticks: 2,
	MissRate: 0.2, SlipMin: 5, Folds: 5, Embargo: 20, MinTrade: 30,
}
