package valuation

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"
)

// GoFrame stops the app when a controller has an exported method that is not a handler, so the routes are bound here too.
func TestRoutesWithoutKey(t *testing.T) {
	g.Cfg().GetAdapter().(*gcfg.AdapterFile).SetPath("../../../manifest/config")
	c, err := NewV1(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	s := g.Server("valuation-test")
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Group("/api", func(group *ghttp.RouterGroup) {
		group.Middleware(ghttp.MiddlewareHandlerResponse)
		group.Bind(c)
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Shutdown()
	for path, want := range map[string]string{"/api/valuation": `"enabled":false`, "/api/valuation/industries": `"id":"Semiconductors"`} {
		res, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d%s", s.GetListenedPort(), path))
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if !strings.Contains(string(body), want) {
			t.Errorf("%s: %.300s", path, body)
		}
	}
}
