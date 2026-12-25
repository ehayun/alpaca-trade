package trade

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"

	"alpaca-app/internal/logic/lists"
)

// The list routes, over HTTP. Nothing here calls Alpaca.
func TestListRoutes(t *testing.T) {
	adapter, err := gcfg.NewAdapterContent(fmt.Sprintf("lists:\n  file: %q\n", t.TempDir()+"/lists.json"))
	if err != nil {
		t.Fatal(err)
	}
	old := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	defer g.Cfg().SetAdapter(old)

	s := g.Server(t.Name())
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(ghttp.MiddlewareHandlerResponse)
		c := NewV1()
		group.Bind(c.Lists, c.ListCreate, c.ListDelete, c.ListAdd, c.ListRemove)
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Shutdown()

	ctx := context.Background()
	client := g.Client().ContentJson().SetPrefix(fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort()))
	const name = "הרשימה שלי / 1"
	q := "?name=" + url.QueryEscape(name)
	for _, c := range []struct{ method, path, body, want string }{
		{"GET", "/lists", "", `"lists":[]`},
		{"POST", "/lists", `{"name":" ` + name + ` ","text":""}`, `"symbols":[]`},
		{"POST", "/lists", `{"name":"` + name + `","text":"KO"}`, lists.MsgExists},
		{"POST", "/lists", `{"name":" ","text":"VZ"}`, lists.MsgNoName},
		{"POST", "/lists/symbols", `{"name":"` + name + `","text":"NASDAQ:AAPL,VZ,12"}`, `"skipped":["12"]`},
		{"POST", "/lists/symbols", `{"name":"` + name + `","text":"Symbol\nVZ\nKO\n"}`, `"symbols":[{"symbol":"AAPL"},{"symbol":"VZ"},{"symbol":"KO"}]`},
		{"POST", "/lists/symbols", `{"name":"` + name + `","text":"1 2"}`, lists.MsgNoSymbols},
		{"POST", "/lists/symbols", `{"name":"x","text":"VZ"}`, lists.MsgNoList},
		{"POST", "/lists/symbols", `{"name":"` + name + `","text":"KO,2026-12-18 15:00\nKO,2026-12-19"}`, `{"symbol":"KO","date":"2026-12-18T13:00:00Z"},{"symbol":"KO","date":"2026-12-19"}`},
		{"DELETE", "/lists/symbols" + q + "&symbol=KO&date=2026-12-18T13:00:00Z", "", `"code":0`}, // the other date stays
		{"DELETE", "/lists/symbols" + q + "&symbol=VZ", "", `"code":0`},
		{"GET", "/lists", "", `"lists":[{"name":"` + name + `","symbols":[{"symbol":"AAPL"},{"symbol":"KO","date":"2026-12-19"}]}]`},
		{"DELETE", "/lists" + q, "", `"code":0`},
		{"GET", "/lists", "", `"lists":[]`},
	} {
		got := client.RequestContent(ctx, c.method, c.path, c.body)
		if !strings.Contains(got, c.want) {
			t.Errorf("%s %s %s: got %s, want %s", c.method, c.path, c.body, got, c.want)
		}
	}
}
