package valuation

import "time"

// Rules are the limits of the screen, from config.yaml.
type Rules struct {
	MinIndustry        int      `json:"minIndustry"`        // fewer companies have no industry median
	CheapRatio         float64  `json:"cheapRatio"`         // point 1: P/E / industry median
	GrowthRatio        float64  `json:"growthRatio"`        // point 3: forward P/E / P/E
	DeclineRatio       float64  `json:"declineRatio"`       // above it the profit should fall: out
	HighPE             float64  `json:"highPE"`             // above it the three limits below must hold
	HighForwardPE      float64  `json:"highForwardPE"`      //
	HighGrowth         float64  `json:"highGrowth"`         // revenue growth, 0.25 = 25%
	HighPEG            float64  `json:"highPEG"`            //
	LossGrowth         float64  `json:"lossGrowth"`         // revenue growth of a company with a loss
	PEG                float64  `json:"peg"`                // point 4
	FCFYield           float64  `json:"fcfYield"`           // point 5
	CycleRatio         float64  `json:"cycleRatio"`         // a cyclical company with P/E / 5-year average below it can be at a peak
	CyclicalSectors    []string `json:"cyclicalSectors"`    // every industry of these sectors is cyclical
	CyclicalIndustries []string `json:"cyclicalIndustries"` //
	OneOffRatio        float64  `json:"oneOffRatio"`        // net income / FCF of a one-off profit
	MinScore           int      `json:"minScore"`           // lower scores do not show
	MinHistory         int      `json:"minHistory"`         // quarters with a P/E that the 5-year average needs
	MaxReportAge       int      `json:"maxReportAge"`       // days since the end of the last quarter
	MaxPriceAge        int      `json:"maxPriceAge"`        // days since the last candle
	MaxEPSDisparity    float64  `json:"maxEpsDisparity"`    // our EPS / the provider's EPS, or the other way around
}

// Warnings of a row and reasons of the other lists. The page has their text (valuation-text.js).
const (
	WarnCycle       = "cycle"       // P/E far below its average in a cyclical industry: the cyclical P/E is used
	WarnOneOff      = "oneOff"      // the net income is far above the free cash flow: no point 1
	WarnFinance     = "finance"     // FCF says little about banks and insurers
	WarnSmall       = "smallGroup"  // no industry median
	WarnNoAverage   = "noAverage"   // no 5-year average P/E
	WarnNoForward   = "noForward"   // no estimate, so step 5 is not checked
	WarnNoPEG       = "noPEG"       //
	WarnNoFCF       = "noFCF"       //
	WarnUnconfirmed = "unconfirmed" // the estimate is higher, but the reported EPS did not grow
	WarnNoGrowth    = "noGrowth"    // the EPS of the year before is not known, so step 6 is not checked

	TrapCycle  = "cycle"  // at a possible peak and the revenue fell from the quarter before
	TrapOneOff = "oneOff" // below the lowest score only because of the one-off profit

	MissPrice    = "price"
	MissIndustry = "industry"
	MissCurrency = "currency" // not in dollars; the conversion is not verified
	MissEPS      = "eps"      // not 4 quarters in a row
	MissOld      = "old"      // no new report
	MissMismatch = "mismatch" // our EPS is far from the provider's
	MissCycle    = "cycle"    // a possible peak that cannot be checked
	MissRevenue  = "revenue"  // a company with a loss, without its revenue or margins
	MissSplit    = "split"    // a split after the figures were fetched
	MissPeers    = "peers"    // a company with a loss, without an industry median
)

// Listed is what every list shows of a company.
type Listed struct {
	Symbol   string  `json:"symbol"`
	Name     string  `json:"name"`
	Industry string  `json:"industry"`
	Price    float64 `json:"price"`
	Volume   float64 `json:"volume"` // average of 20 days, in dollars
}

// Row is a company of the main table.
type Row struct {
	Listed
	PE           float64  `json:"pe"`
	CyclicalPE   *float64 `json:"cyclicalPE"` // used in place of PE in steps 3 and 4
	MedianPE     *float64 `json:"medianPE"`
	AveragePE    *float64 `json:"averagePE"`
	ForwardPE    *float64 `json:"forwardPE"`
	ForwardRatio *float64 `json:"forwardRatio"`
	PEG          *float64 `json:"peg"`
	FCFYield     *float64 `json:"fcfYield"`
	Score        int      `json:"score"`
	Points       []int    `json:"points"` // 1 to 5
	Warnings     []string `json:"warnings"`
}

// Loss is a company with a loss that passed step 8.
type Loss struct {
	Listed
	PS           float64 `json:"ps"`
	MedianPS     float64 `json:"medianPS"`
	Growth       float64 `json:"growth"`
	MarginChange float64 `json:"marginChange"` // of the net margin, 0.01 is one percentage point
}

// Out is a company that a trap took out of the main table, or that could not be screened.
type Out struct {
	Listed
	Reason string `json:"reason"`
}

// Group is an industry in the data.
type Group struct {
	Count    int      `json:"count"`    // all companies, also those that could not be screened
	MedianPE *float64 `json:"medianPE"` // of the companies with a profit
	MedianPS *float64 `json:"medianPS"`
}

// Result is one screen of the whole market. The page shows the industries that the user chose.
type Result struct {
	PriceDay string            `json:"priceDay"` // day of the last close
	DataFrom time.Time         `json:"dataFrom"` // when the oldest figures came from the provider
	RunAt    time.Time         `json:"runAt"`
	Rules    Rules             `json:"rules"`
	Rows     []Row             `json:"rows"`
	Losses   []Loss            `json:"losses"`
	Traps    []Out             `json:"traps"`
	Missing  []Out             `json:"missing"`
	Groups   map[string]*Group `json:"groups"`
}

// Quote is the last close of a stock and its average volume.
type Quote struct {
	Price  float64
	Volume float64 // in dollars
	Day    string
	Split  bool // after the figures were fetched, so the shares in them are wrong
}
