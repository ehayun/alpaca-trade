package fundamentals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// EODHD reads https://eodhd.com. One company costs 10 of the 100,000 calls a day.
type EODHD struct {
	Key  string
	Base string // empty = the real site
}

const eodhdURL = "https://eodhd.com/api"

var httpClient = &http.Client{Timeout: time.Minute}

// get decodes one answer. No error has the URL in it, because the key is a part of the URL.
func (e EODHD) get(ctx context.Context, path string, out any) error {
	base := e.Base
	if base == "" {
		base = eodhdURL
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path+"?"+url.Values{"api_token": {e.Key}, "fmt": {"json"}}.Encode(), nil)
	if err != nil {
		return fmt.Errorf("eodhd %s: bad request", path)
	}
	for try := 0; ; try++ {
		res, err := httpClient.Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return fmt.Errorf("eodhd %s: %w", path, err)
		}
		if res.StatusCode == http.StatusTooManyRequests && try < 3 { // the limit of one minute
			res.Body.Close()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(20 * time.Second):
			}
			continue
		}
		defer res.Body.Close()
		switch res.StatusCode {
		case http.StatusOK:
			data, err := io.ReadAll(res.Body)
			if err != nil {
				return fmt.Errorf("eodhd %s: %w", path, err)
			}
			if err := json.Unmarshal(data, out); err != nil {
				return fmt.Errorf("eodhd %s: %w", path, err)
			}
			return nil
		case http.StatusNotFound:
			return ErrNoData
		case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusTooManyRequests:
			return fmt.Errorf("eodhd %s: %w: status %d", path, ErrStop, res.StatusCode)
		}
		return fmt.Errorf("eodhd %s: status %d", path, res.StatusCode)
	}
}

func (e EODHD) Symbols(ctx context.Context) ([]string, error) {
	var list []struct{ Code, Type string }
	if err := e.get(ctx, "/exchange-symbol-list/US", &list); err != nil {
		return nil, err
	}
	var out []string
	for _, s := range list {
		if s.Type == "Common Stock" || strings.Contains(s.Type, "ADR") || strings.Contains(s.Type, "Depositary") {
			out = append(out, strings.ReplaceAll(s.Code, "-", "."))
		}
	}
	return out, nil
}

// number is a figure that can be a number, a text or null; anything else counts as not known.
type number struct{ v *float64 }

func (n *number) UnmarshalJSON(b []byte) error {
	n.v = nil
	if f, err := strconv.ParseFloat(strings.Trim(string(b), `"`), 64); err == nil {
		n.v = &f
	}
	return nil
}

// loose is a part of the answer that can have another shape when it is empty, e.g. [] and not {}.
type loose[T any] struct{ v T }

func (l *loose[T]) UnmarshalJSON(b []byte) error {
	var v T
	if json.Unmarshal(b, &v) == nil {
		l.v = v
	}
	return nil
}

type eodhdCompany struct {
	General    struct{ Name, Sector, Industry string }
	Highlights loose[struct {
		EarningsShare, PEGRatio number
	}]
	Earnings loose[struct {
		History loose[map[string]struct {
			ReportDate string `json:"reportDate"`
		}]
		Trend loose[map[string]struct {
			Period string `json:"period"`
			EPS    number `json:"earningsEstimateAvg"`
		}]
	}]
	Shares loose[struct {
		Quarterly loose[map[string]struct {
			Date   string `json:"dateFormatted"`
			Shares number `json:"shares"`
		}] `json:"quarterly"`
	}] `json:"outstandingShares"`
	Financials loose[struct {
		Income loose[struct {
			Currency  string `json:"currency_symbol"`
			Quarterly loose[map[string]struct {
				Filing    string `json:"filing_date"`
				Revenue   number `json:"totalRevenue"`
				NetIncome number `json:"netIncome"`
			}] `json:"quarterly"`
		}] `json:"Income_Statement"`
		Cash loose[struct {
			Quarterly loose[map[string]struct {
				FCF number `json:"freeCashFlow"`
			}] `json:"quarterly"`
		}] `json:"Cash_Flow"`
	}]
}

func (e EODHD) Company(ctx context.Context, symbol string) (*Company, error) {
	var in eodhdCompany
	if err := e.get(ctx, "/fundamentals/"+url.PathEscape(strings.ReplaceAll(symbol, ".", "-"))+".US", &in); err != nil {
		return nil, err
	}
	return in.company(symbol, time.Now()), nil
}

func (in eodhdCompany) company(symbol string, now time.Time) *Company {
	income, earnings := in.Financials.v.Income.v, in.Earnings.v
	c := &Company{
		Symbol: symbol, Name: in.General.Name, Sector: in.General.Sector, Industry: cleanIndustry(in.General.Industry),
		Currency: income.Currency, EPS: in.Highlights.v.EarningsShare.v, PEG: in.Highlights.v.PEGRatio.v, FetchedAt: now,
	}
	if c.PEG != nil && *c.PEG <= 0 {
		c.PEG = nil // the provider writes 0 when it has no value, and a negative PEG has no meaning
	}

	estimates := map[string]float64{}
	for day, t := range earnings.Trend.v {
		if strings.HasSuffix(t.Period, "y") && t.EPS.v != nil {
			estimates[day] = *t.EPS.v
		}
	}
	c.ForwardEPS = forwardEPS(estimates, now)

	shares := map[string]*float64{}
	for _, s := range in.Shares.v.Quarterly.v {
		if s.Shares.v != nil && *s.Shares.v > 0 {
			shares[s.Date] = s.Shares.v
		}
	}
	days := slices.Sorted(maps.Keys(income.Quarterly.v))
	slices.Reverse(days)
	for _, day := range days[:min(len(days), keepQuarters)] {
		q := income.Quarterly.v[day]
		report := earnings.History.v[day].ReportDate
		if _, err := time.Parse(time.DateOnly, report); err != nil {
			report = q.Filing
		}
		if _, err := time.Parse(time.DateOnly, report); err != nil {
			report = ""
		}
		c.Quarters = append(c.Quarters, Quarter{
			End: day, Report: report, Revenue: q.Revenue.v, NetIncome: q.NetIncome.v,
			FCF: in.Financials.v.Cash.v.Quarterly.v[day].FCF.v, Shares: shares[day],
		})
	}
	return c
}

// cleanIndustry writes every dash as " - ", so a name has one spelling.
func cleanIndustry(s string) string {
	s = strings.NewReplacer("—", " - ", "–", " - ").Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

// forwardEPS is the estimate for the next 12 months: the current and the next fiscal year, each by its part
// of these 12 months. estimates has the last day of the fiscal year as its key.
func forwardEPS(estimates map[string]float64, now time.Time) *float64 {
	today := now.Format(time.DateOnly)
	var days []string
	for day := range estimates {
		if day > today {
			days = append(days, day)
		}
	}
	slices.Sort(days)
	if len(days) == 0 {
		return nil
	}
	end, err := time.Parse(time.DateOnly, days[0])
	if err != nil {
		return nil
	}
	part := min(1, end.Sub(now).Hours()/24/365)
	eps := estimates[days[0]]
	if part < 1 {
		if len(days) < 2 {
			return nil
		}
		eps = part*eps + (1-part)*estimates[days[1]]
	}
	return &eps
}
