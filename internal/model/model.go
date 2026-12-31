// Package model holds the data shapes shared by logic and the API.
package model

import (
	"time"

	"github.com/shopspring/decimal"
)

// Candle is one trading day, week or 4 hours, shaped for Lightweight Charts.
type Candle struct {
	Time        string  `json:"time"` // trading day, YYYY-MM-DD in New York; of a 4-hour candle its start in UTC, YYYY-MM-DDTHH:MM
	Open        float64 `json:"open"`
	High        float64 `json:"high"`
	Low         float64 `json:"low"`
	Close       float64 `json:"close"`
	Volume      uint64  `json:"volume"`
	Provisional bool    `json:"provisional,omitempty"` // its close is a trade outside regular hours
}

// Point is one value of a line on the chart.
type Point struct {
	Time  string  `json:"time"`
	Value float64 `json:"value"`
}

// Average is a moving average of the close, aligned with the candles.
type Average struct {
	Type   string  `json:"type"` // EMA, SMA or MD (McGinley Dynamic)
	Period int     `json:"period"`
	Points []Point `json:"points"`
}

// MACD is the MACD line (fast EMA - slow EMA of the close), its signal line (EMA of MACD)
// and the histogram (MACD - signal), aligned with the candles.
type MACD struct {
	MACD   []Point `json:"macd"`
	Signal []Point `json:"signal"`
	Hist   []Point `json:"hist"`
}

// CloudPoint is the Ichimoku cloud at one candle: the area between span A and span B.
type CloudPoint struct {
	Time string  `json:"time"`
	A    float64 `json:"a"`
	B    float64 `json:"b"`
}

// Chart is the data of the chart of one symbol.
type Chart struct {
	Candles  []Candle     `json:"candles"`
	Averages []Average    `json:"averages"` // in the order of the request
	MACD     MACD         `json:"macd"`
	Cloud    []CloudPoint `json:"cloud"`           // also for the candles to come
	Latest   *Quote       `json:"latest"`          // nil when there is no latest price
	Kell     *Kell        `json:"kell,omitempty"`  // only when asked for
	Wave3    []Wave3      `json:"wave3,omitempty"` // only when asked for
}

// Trend is a row of the trend scan.
type Trend struct {
	Weekly  string `json:"weekly"`            // up, down or none
	Daily   string `json:"daily"`             // up, down or none
	Trigger string `json:"trigger,omitempty"` // a buy: TriggerCross or TriggerCloud
	Day     string `json:"day,omitempty"`     // a buy: the day of the trigger
}

// Triggers of a buy of the trend scan.
const (
	TriggerCross = "cross" // the price crossed SMA 200
	TriggerCloud = "cloud" // the price left the cloud upward
)

// Wave3 is a setup of Elliott waves, up, for the start of wave 3 (waves 1 and 2 done) or of wave 5 (waves 1 to 4
// done) (market.Wave3).
type Wave3 struct {
	Wave    int        `json:"wave"`              // 3 or 5: the wave that the setup waits for
	Points  []Point    `json:"points"`            // the pivots 0, 1 and 2, or 0 to 4
	After   []Point    `json:"after,omitempty"`   // a crossed setup: the next pivots, 3 and 4 (wave 3) or 5 (wave 5), valid or not
	From    string     `json:"from"`              // the candle that confirmed the last pivot: the setup starts
	Crossed string     `json:"crossed,omitempty"` // the first close above the trigger: the wave starts
	End     string     `json:"end,omitempty"`     // the setup ended (see Failed); empty = it holds
	Failed  bool       `json:"failed,omitempty"`  // it ended on a close below the reset
	Trigger float64    `json:"trigger"`           // pivot 1 (wave 3) or pivot 3 (wave 5)
	Reset   float64    `json:"reset"`             // pivot 2 (wave 3) or pivot 1 (wave 5)
	Targets [3]float64 `json:"targets"`           // T1, T2, T3
}

// Kell is the indicator of Oliver Kell's price cycle: EMA 10 and 20, and marks on candles.
type Kell struct {
	EMA10 []Point    `json:"ema10"`
	EMA20 []Point    `json:"ema20"`
	Marks []KellMark `json:"marks"`
}

// KellMark is one signal: WP (wedge pop), CB (EMA crossback), BB (base n' break), EX1, EX2... (extension) or WD (wedge drop).
type KellMark struct {
	Time string `json:"time"`
	Kind string `json:"kind"`
	Weak bool   `json:"weak,omitempty"` // a buy while QQQ closes below its EMA 20
}

// ScanMatch is one signal of the strategy scan, with the last close and EMAs of the stock.
type ScanMatch struct {
	Symbol     string     `json:"symbol"`
	Close      float64    `json:"close"`
	EMA20      float64    `json:"ema20"`
	EMA100     float64    `json:"ema100"`
	EMA200     float64    `json:"ema200"`
	Signal     string     `json:"signal,omitempty"`     // SignalBuy or SignalExit
	Held       bool       `json:"held,omitempty"`       // strategy scan only, with SignalExit: a long position is open in the account the scan was started from
	PriceCross bool       `json:"priceCross,omitempty"` // buys of the strategy scan: the price crossed SMA 200, its color did not change
	CloudBreak bool       `json:"cloudBreak,omitempty"` // buys of the strategy scan: the price left the Ichimoku cloud upward instead
	BreakDay   string     `json:"breakDay,omitempty"`   // with cloudBreak: the day of the break; MACD can confirm it later
	Quality    *Quality   `json:"quality,omitempty"`    // buys of the strategy scan only
	H4Cross    bool       `json:"h4Cross,omitempty"`    // combined scan: the 4-hour buy is a price cross of SMA 200
	H4BreakDay string     `json:"h4BreakDay,omitempty"` // combined scan: the 4-hour buy is a cloud break of this day
	FoundAt    *time.Time `json:"foundAt,omitempty"`    // combined scan: the run of the day that found it first
	Gone       bool       `json:"gone,omitempty"`       // combined scan: an earlier run of the day found it, this run did not
	AvgVolume  float64    `json:"avgVolume,omitempty"`  // average daily volume in dollars
	RelVolume  float64    `json:"relVolume,omitempty"`  // volume of the last candle / average of the 20 days (weekly: 4 weeks; 4 hours: the same hours of 20 days) before it
	ATR        float64    `json:"atr,omitempty"`        // Wilder's ATR 14 of the closed daily candles, also in a weekly or 4-hour scan; 0 = not known
	Kell       string     `json:"kell,omitempty"`       // Kell scan: the mark of the last closed candle, WP, CB or BB (buy), or WD or EX1, EX2... (exit)
	Weak       bool       `json:"weak,omitempty"`       // Kell scan: QQQ closed below its EMA 20 (see market.KellWeak)
	Wave3      *Wave3     `json:"wave3,omitempty"`      // wave 3 scan: the setup that holds on the last closed candle
	Trend      *Trend     `json:"trend,omitempty"`      // trend scan: the trends, and the trigger of a buy
}

// Quality is the rating of a buy of the strategy: one point for each check that holds.
type Quality struct {
	Score  int  `json:"score"`  // 0 to 5
	Trend  bool `json:"trend"`  // the close is above SMA 200, and SMA 200 rises
	High   bool `json:"high"`   // the close is near the 52-week high
	Early  bool `json:"early"`  // the close is not far above the cloud
	Calm   bool `json:"calm"`   // the daily range is small
	Volume bool `json:"volume"` // the volume of the day is above the average, but not a jump
}

// Signals of the strategy scan.
const (
	SignalBuy  = "buy"
	SignalExit = "exit" // close the long position; not a short sale
)

// ScanStatus is the state of the scanner: progress while running, matches when done.
type ScanStatus struct {
	Running     bool        `json:"running"`
	Failed      bool        `json:"failed"`
	StartedAt   *time.Time  `json:"startedAt"`
	FinishedAt  *time.Time  `json:"finishedAt"`
	Total       int         `json:"total"`              // symbols in the index lists
	Done        int         `json:"done"`               // symbols fetched so far
	Scanned     int         `json:"scanned"`            // symbols with enough history for EMA 200
	H4          bool        `json:"h4"`                 // candles of 4 hours, not daily
	Combined    bool        `json:"combined,omitempty"` // daily signals that the 4-hour candles confirm; the list of the day
	Kell        bool        `json:"kell,omitempty"`     // the marks of the Kell indicator (docs/kell-indicator.md), not the strategy
	Trend       bool        `json:"trend,omitempty"`    // the weekly and daily trends, then a looser strategy (docs/trend-scan.md)
	Wave3       bool        `json:"wave3,omitempty"`    // the setups of Elliott waves 1 and 2 (docs/elliott-wave3.md), not the strategy
	Test        bool        `json:"test,omitempty"`     // a manual test scan: it was not saved, and its signals are not rated
	AsOf        string      `json:"asOf,omitempty"`     // a scan of a past day: the day that was asked for
	Strategy    bool        `json:"strategy"`           // always true; a scan saved before 24/12/26 can be of another mode
	MinVolume   float64     `json:"minVolume"`          // the lowest average daily volume of a match, in millions of dollars
	Provisional bool        `json:"provisional"`        // the last candle was still open
	Auto        bool        `json:"auto"`               // started by the schedule, not by the user
	Candle      string      `json:"candle,omitempty"`   // the time of the newest candle; a strategy scan is kept under it in the history
	Matches     []ScanMatch `json:"matches"`            // the best buys first, then by signal and symbol
}

// H4Progress tells how many stocks have their 4-hour candles in the store of the app.
type H4Progress struct {
	IndexReady int `json:"indexReady"` // of the S&P 500, Nasdaq-100 and Dow 30
	IndexTotal int `json:"indexTotal"`
	Ready      int `json:"ready"` // of all scans
	Total      int `json:"total"`
}

// Results of a scan in the statistics.
const (
	ScanOK      = "ok"
	ScanPartial = "partial" // some of the stocks failed
	ScanFailed  = "failed"
	ScanSkipped = "skipped" // an automatic scan that did not start, because another one was running
)

// ScanStat is the statistics of one scan.
type ScanStat struct {
	StartedAt time.Time   `json:"startedAt"`
	Seconds   float64     `json:"seconds"`
	Mode      string      `json:"mode"` // spread, turn, confirm or strategy
	Weekly    bool        `json:"weekly"`
	H4        bool        `json:"h4"`
	Auto      bool        `json:"auto"`
	Result    string      `json:"result"`
	Total     int         `json:"total"`   // stocks in the list
	Scanned   int         `json:"scanned"` // stocks checked against the rules
	NoData    int         `json:"noData"`  // stocks without candles in Alpaca
	Short     int         `json:"short"`   // stocks with too little history
	Matches   int         `json:"matches"` // rows in the result
	Buys      int         `json:"buys"`
	Exits     int         `json:"exits"` // exit or sell signals
	Errors    []ScanError `json:"errors"`
}

// ScanError is one error of a scan and the stocks it left out.
type ScanError struct {
	Symbols string `json:"symbols"` // first and last of the group; empty when the error is not about stocks
	Count   int    `json:"count"`
	Message string `json:"message"`
}

// Decimals marshal as JSON strings to keep exact values.

type Account struct {
	Equity      decimal.Decimal `json:"equity"`
	Cash        decimal.Decimal `json:"cash"`
	BuyingPower decimal.Decimal `json:"buyingPower"`
}

// OrderNote is the user's note on one filled order.
type OrderNote struct {
	Day  string `json:"day"` // day of the fill, YYYY-MM-DD in New York
	Side string `json:"side"`
	Text string `json:"text"`
}

type Position struct {
	Symbol        string           `json:"symbol"`
	Qty           decimal.Decimal  `json:"qty"`
	AvgEntryPrice decimal.Decimal  `json:"avgEntryPrice"`
	CurrentPrice  *decimal.Decimal `json:"currentPrice"`
	MarketValue   *decimal.Decimal `json:"marketValue"`
	UnrealizedPL  *decimal.Decimal `json:"unrealizedPl"`
	Notes         []OrderNote      `json:"notes"` // of the orders that built this position, newest first
}

type Order struct {
	ID             string           `json:"id"`
	CreatedAt      time.Time        `json:"createdAt"`
	Symbol         string           `json:"symbol"`
	Side           string           `json:"side"`
	Type           string           `json:"type"`
	Qty            *decimal.Decimal `json:"qty"`
	LimitPrice     *decimal.Decimal `json:"limitPrice"`
	StopPrice      *decimal.Decimal `json:"stopPrice"`
	Status         string           `json:"status"`
	FilledAvgPrice *decimal.Decimal `json:"filledAvgPrice"`
	Note           string           `json:"note"`
	NoteFailed     bool             `json:"noteFailed,omitempty"` // the order was sent, but its note was not saved
}

// Fill is a filled (or partly filled) order, drawn as a marker on the chart.
type Fill struct {
	Day   string          `json:"day"` // trading day, YYYY-MM-DD in New York, as Candle.Time
	At    string          `json:"at"`  // time of the fill in UTC, YYYY-MM-DDTHH:MM, as Candle.Time of 4-hour candles
	Side  string          `json:"side"`
	Qty   decimal.Decimal `json:"qty"`
	Price decimal.Decimal `json:"price"`
	Note  string          `json:"note"`
}

// Closed is a stock that was bought and sold in full, with no open position now.
type Closed struct {
	Symbol     string          `json:"symbol"`
	Qty        decimal.Decimal `json:"qty"`
	AvgBuy     decimal.Decimal `json:"avgBuy"`
	AvgSell    decimal.Decimal `json:"avgSell"`
	RealizedPL decimal.Decimal `json:"realizedPl"`
	Day        string          `json:"day"`   // last fill, YYYY-MM-DD in New York
	Notes      []OrderNote     `json:"notes"` // of all its filled orders, newest first
}

// OrderInput is a validated order from the user.
type OrderInput struct {
	ClientOrderID string
	Symbol        string
	Side          string // buy | sell
	Type          string // market | limit
	Qty           string
	LimitPrice    string
	StopPrice     string // not empty: attach a stop loss at this price
	TakeProfit    string // with StopPrice: also a take profit at this limit price (a bracket order)
	Short         bool   // the sell must open (or add to) a short position, never sell a long one
}

// StockInfo feeds the info tab: company, today's price and recent news.
type StockInfo struct {
	Symbol string `json:"symbol"`
	Asset  Asset  `json:"asset"`
	Quote  Quote  `json:"quote"`
	News   []News `json:"news"`
}

type Asset struct {
	Name         string `json:"name"`
	Exchange     string `json:"exchange"`
	Tradable     bool   `json:"tradable"`
	Shortable    bool   `json:"shortable"`
	Fractionable bool   `json:"fractionable"`
}

// Quote is the latest price, also outside regular hours, and the last day's data.
// Fields are nil when Alpaca has no data for them.
type Quote struct {
	Price     *float64   `json:"price"`
	Time      *time.Time `json:"time"`      // of the latest trade
	Extended  bool       `json:"extended"`  // the latest trade was outside regular hours
	PrevClose *float64   `json:"prevClose"` // last regular close before the latest trade
	Change    *float64   `json:"change"`
	ChangePct *float64   `json:"changePct"`
	Open      *float64   `json:"open"`
	High      *float64   `json:"high"`
	Low       *float64   `json:"low"`
	Volume    *uint64    `json:"volume"`
}

type News struct {
	Headline  string    `json:"headline"`
	Summary   string    `json:"-"` // only sent to Claude for the news summary
	URL       string    `json:"url"`
	CreatedAt time.Time `json:"createdAt"`
}
