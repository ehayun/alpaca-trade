package valuation

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"slices"
)

//go:embed industries.json
var industriesJSON []byte

// Industry is one choice of the industry list. An industry without a text in industries.json has its English name.
type Industry struct {
	ID         string `json:"id"` // the name at the provider
	Name       string `json:"name"`
	Text       string `json:"text"`
	SectorName string `json:"sectorName"`
	Cyclical   bool   `json:"cyclical"`
	Count      int    `json:"count"` // companies in the data
}

// Industries lists the industries in the data, by sector and name; without data, all the known ones.
func (r *Runner) Industries() ([]Industry, error) {
	var texts struct {
		Sectors    map[string]string
		Industries map[string]struct{ Sector, Name, Text string }
	}
	if err := json.Unmarshal(industriesJSON, &texts); err != nil {
		return nil, err
	}
	companies, err := r.Data.Companies()
	if err != nil {
		return nil, err
	}
	found := map[string]*Industry{}
	add := func(id, sector string) *Industry {
		if found[id] == nil {
			t := texts.Industries[id]
			found[id] = &Industry{
				ID: id, Name: cmp.Or(t.Name, id), Text: t.Text, SectorName: cmp.Or(texts.Sectors[sector], sector, "אחר"),
				Cyclical: r.Rules.Cyclical(sector, id),
			}
		}
		return found[id]
	}
	for _, c := range companies {
		if c.Industry != "" {
			add(c.Industry, cmp.Or(texts.Industries[c.Industry].Sector, c.Sector)).Count++
		}
	}
	if len(companies) == 0 {
		for id, t := range texts.Industries {
			add(id, t.Sector)
		}
	}
	out := make([]Industry, 0, len(found))
	for _, i := range found {
		out = append(out, *i)
	}
	slices.SortFunc(out, func(a, b Industry) int {
		return cmp.Or(cmp.Compare(a.SectorName, b.SectorName), cmp.Compare(a.Name, b.Name))
	})
	return out, nil
}
