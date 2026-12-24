package scanner

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

func TestOutcomesConfig(t *testing.T) {
	a, err := gcfg.NewAdapterFile("../../../manifest/config/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	g.Cfg().SetAdapter(a)
	c := outcomesConfig(context.Background())
	if c.File != "data/scan-outcomes.json" || fmt.Sprint(c.Days, c.Lines) != "[0 1 2 10] [1 1 1 3]" {
		t.Errorf("%+v", c)
	}
	if MinQuality(context.Background()) != 3 {
		t.Error("minQuality")
	}
}
