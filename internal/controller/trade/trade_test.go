package trade

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcfg"

	v1 "alpaca-app/api/trade/v1"
	"alpaca-app/internal/logic/notes"
)

// The note routes, over HTTP. Nothing here calls Alpaca.
func TestNoteRoutes(t *testing.T) {
	path := t.TempDir() + "/notes.json"
	adapter, err := gcfg.NewAdapterContent(fmt.Sprintf("notes:\n  file: %q\n", path))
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
		group.Bind(NewV1().OrderNote)
		group.DELETE("/parse/{symbol}", func(r *ghttp.Request) { // the note of a close comes in the body of a DELETE
			var req v1.ClosePositionReq
			err := r.Parse(&req)
			r.Response.Write(req.Symbol, "|", req.Note, "|", err)
		})
		group.GET("/parse-orders", func(r *ghttp.Request) {
			var req v1.OrdersReq
			r.Response.Write("err=", r.Parse(&req))
		})
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Shutdown()
	send := func(method, url, body string) string {
		req, _ := http.NewRequest(method, fmt.Sprintf("http://127.0.0.1:%d%s", s.GetListenedPort(), url), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		return string(data)
	}

	const id = "61e69015-8549-4bfd-b9c3-01e75843f47d"
	put := func(note string) string {
		return send("PUT", "/orders/"+id+"/note", `{"note":"`+note+`"}`)
	}
	long := strings.Repeat("א", 500) // the limit counts letters, not bytes
	if got := put(long); !strings.Contains(got, `"code":0`) {
		t.Fatalf("500 letters: %s", got)
	}
	if got := put(long + "א"); strings.Contains(got, `"code":0`) {
		t.Fatalf("501 letters: %s", got)
	}
	if all, err := notes.Load(path); err != nil || all[id] != long {
		t.Fatalf("saved: %v, %v", len(all[id]), err)
	}
	put("")
	if all, _ := notes.Load(path); len(all) != 0 {
		t.Fatalf("an empty note must delete: %v", all)
	}
	if got := send("DELETE", "/parse/AAPL", `{"note":"יעד"}`); got != "AAPL|יעד|" {
		t.Fatalf("close: %q", got)
	}
	if got := send("GET", "/parse-orders", ""); got != "err=" {
		t.Fatalf("orders without a status: %q", got)
	}
}
