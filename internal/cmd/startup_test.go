package cmd

import (
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"alpaca-app/internal/controller/market"
	"alpaca-app/internal/controller/scanner"
	"alpaca-app/internal/controller/trade"
	marketlogic "alpaca-app/internal/logic/market"
)

// The server must accept the methods of all the controllers as routes, or the app does not start.
func TestRoutes(t *testing.T) {
	marketlogic.H4Dir = t.TempDir()
	s := g.Server("routes")
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Group("/api", func(group *ghttp.RouterGroup) {
		group.Middleware(responseMiddleware)
		group.Bind(market.NewV1(), trade.NewV1(), scanner.NewV1())
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Shutdown()
	r, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/scan/h4", s.GetListenedPort()))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	body, _ := io.ReadAll(r.Body)
	if r.StatusCode != http.StatusOK {
		t.Errorf("%d %s", r.StatusCode, body)
	}
	t.Logf("%s", body)
}
