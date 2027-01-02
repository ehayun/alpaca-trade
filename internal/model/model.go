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
	Cloud    []CloudPoint `json:"cloud"`  // also for the candles to come
	Latest   *Quote       `json:"latest"` // nil when there is no latest price
}

// Activity is a row of the active-trading scan: averages of the last 20 closed daily candles.
type Activity struct {
	Dollars float64 `json:"dollars"` // dollar volume a day
	Shares  float64 `json:"shares"`  // shares a day
	Range   float64 `json:"range"`   // (high - low) / close, in %
}

// Momentum is a row of the momentum scan (docs/momentum-scan.md).
type Momentum struct {
	Change    float64 `json:"change"`    // % from the close of the day before
	RelVolume float64 `json:"relVolume"` // volume of the day / average of the 63 days before it
	Open      float64 `json:"open"`      // the open of the signal day: the entry of the best version of the backtest
	Options   *bool   `json:"options"`   // Alpaca has options of the stock; nil = not known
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
	Trend      *Trend     `json:"trend,omitempty"`      // trend scan: the trends, and the trigger of a buy
	Momentum   *Momentum  `json:"momentum,omitempty"`   // momentum scan: the jump of the day
	Activity   *Activity  `json:"activity,omitempty"`   // active-trading scan: the trading of the last 20 days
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
	Trend       bool        `json:"trend,omitempty"`    // the weekly and daily trends, then a looser strategy (docs/trend-scan.md)
	Momentum    bool        `json:"momentum,omitempty"` // a day of +5% with 3 times the volume (docs/momentum-scan.md)
	Activity    bool        `json:"activity,omitempty"` // the most traded stocks of the last 20 days (docs/timeframes-activity-scan-plan.md)
	Frame       int         `json:"frame,omitempty"`    // minutes of the candles of a 1-hour (60) or 15-minute (15) scan; 0 = daily, or H4
	Repeat      bool        `json:"repeat,omitempty"`   // a run of the repeated scan (docs/scan-repeat-plan.md)
	List        string      `json:"list,omitempty"`     // a scan of a saved list: its name; such a scan is a test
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
	Frame     int         `json:"frame,omitempty"` // as ScanStatus.Frame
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
	Options      bool   `json:"options"` // Alpaca has options of the stock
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

// RepeatSettings are the settings of the repeated scan, fixed when it is turned on (docs/scan-repeat-plan.md): as
// the request of a manual scan.
type RepeatSettings struct {
	H4        bool     `json:"h4"`
	Frame     int      `json:"frame"`
	Combined  bool     `json:"combined"`
	Trend     bool     `json:"trend"`
	Momentum  bool     `json:"momentum"`
	Activity  bool     `json:"activity"`
	List      string   `json:"list"`
	MinVolume *float64 `json:"minVolume"`
	Account   string   `json:"account"` // the held stocks are of this account
}

// RepeatAlert is the new signals of one run of the repeated scan.
type RepeatAlert struct {
	ID      int         `json:"id"` // counts up over the runs
	At      time.Time   `json:"at"`
	Matches []ScanMatch `json:"matches"`
}

// ScanRepeat is the state of the repeated scan.
type ScanRepeat struct {
	On        bool           `json:"on"`
	Settings  RepeatSettings `json:"settings"`
	StartedAt *time.Time     `json:"startedAt"`
	LastRun   *time.Time     `json:"lastRun"` // the end of the last run
	Next      *time.Time     `json:"next"`    // the next run; nil = not known yet
	Alerts    []RepeatAlert  `json:"alerts"`  // the newest last; the last 50
	LastID    int            `json:"lastId"`  // the ID of the newest alert
}
