package engine

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

func TestLoad(t *testing.T) {
	a, err := gcfg.NewAdapterFile("../../../manifest/config/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g.Cfg().SetAdapter(a)
	p, u, err := load(g.Cfg().MustGet(context.Background(), "engine").MapStrVar())
	if err != nil {
		t.Fatal(err)
	}
	if p.RadarEvery != 4*time.Hour || p.Reconcile != 15*time.Second || p.StaleFeed != 2*time.Minute || p.SleeveMax != 0.35 || p.Ticks != 2 {
		t.Errorf("params %+v", p)
	}
	if len(u.Symbols) < 90 || len(u.Pairs) == 0 || u.Pairs[0] != [2]string{"KO", "PEP"} {
		t.Errorf("universe %d %v", len(u.Symbols), u.Pairs)
	}
	if _, _, err := load(map[string]*g.Var{"symbols": g.NewVar([]string{"A"}), "pairs": g.NewVar([]string{"AB"})}); err == nil {
		t.Error("a pair without / must fail")
	}
}
