package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"alpaca-app/internal/consts"
	"alpaca-app/internal/controller/trade"
	tradelogic "alpaca-app/internal/logic/trade"
)

func TestResponseMiddleware(t *testing.T) {
	s := g.Server(t.Name())
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(responseMiddleware)
		group.GET("/ok", func(r *ghttp.Request) {})
		group.GET("/user", func(r *ghttp.Request) { r.SetError(gerror.NewCode(consts.CodeUser, "הודעה למשתמש")) })
		group.GET("/wrapped", func(r *ghttp.Request) {
			r.SetError(gerror.Wrap(gerror.NewCode(consts.CodeUser, "הודעה למשתמש"), "asset X"))
		})
		group.GET("/internal", func(r *ghttp.Request) { r.SetError(errors.New("db password=secret")) })
		group.GET("/panic", func(r *ghttp.Request) { panic("secret panic") })
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Shutdown()
	base := fmt.Sprintf("http://127.0.0.1:%d", s.GetListenedPort())

	cases := []struct {
		path string
		code int
		msg  string
	}{
		{"/ok", gcode.CodeOK.Code(), "OK"},
		{"/user", consts.CodeUser.Code(), "הודעה למשתמש"},
		{"/wrapped", consts.CodeUser.Code(), "הודעה למשתמש"},
		{"/internal", gcode.CodeInternalError.Code(), consts.MsgInternal},
		{"/panic", gcode.CodeInternalError.Code(), consts.MsgInternal},
	}
	for _, c := range cases {
		resp, err := http.Get(base + c.path)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		var body ghttp.DefaultHandlerResponse
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Fatalf("%s: not JSON: %s", c.path, raw)
		}
		if body.Code != c.code || body.Message != c.msg {
			t.Errorf("%s: got code=%d msg=%q, want code=%d msg=%q", c.path, body.Code, body.Message, c.code, c.msg)
		}
	}
}

func TestAccountMiddleware(t *testing.T) {
	s := g.Server(t.Name())
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	called := 0
	s.Group("/", func(group *ghttp.RouterGroup) {
		group.Middleware(responseMiddleware, accountMiddleware)
		group.GET("/x", func(r *ghttp.Request) { called++ })
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Shutdown()
	for _, c := range []struct {
		account string
		code    int
		called  int
	}{
		{"", gcode.CodeOK.Code(), 1},
		{"paper", gcode.CodeOK.Code(), 2},
		{"live", consts.CodeUser.Code(), 2}, // not configured: the handler must not run
	} {
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/x", s.GetListenedPort()), nil)
		req.Header.Set(accountHeader, c.account)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var body ghttp.DefaultHandlerResponse
		err = json.NewDecoder(resp.Body).Decode(&body)
		resp.Body.Close()
		if err != nil || body.Code != c.code || called != c.called {
			t.Errorf("account %q: code %d, calls %d, %v", c.account, body.Code, called, err)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// An order goes to the account in the header of its request, and to live only with "live". Nothing reaches the network.
func TestOrderAccount(t *testing.T) {
	env := map[string]string{"APCA_API_KEY_ID": "k1", "APCA_API_SECRET_KEY": "s1", "APCA_LIVE_API_KEY_ID": "k2", "APCA_LIVE_API_SECRET_KEY": "s2"}
	if err := tradelogic.Init(func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	const clientID = "0123456789abcdef0123456789abcdef"
	var key, sentID string
	old := http.DefaultTransport
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Hostname() == "127.0.0.1" {
			return old.RoundTrip(r)
		}
		key = r.Method + " " + r.URL.Host + r.URL.Path + " " + r.Header.Get("APCA-API-KEY-ID")
		var order struct {
			ID string `json:"client_order_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&order); err != nil {
			return nil, err
		}
		sentID = order.ID
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"id":"o1","symbol":"A"}`)), Header: http.Header{}, Request: r}, nil
	})
	defer func() { http.DefaultTransport = old }()

	s := g.Server(t.Name())
	s.SetAddr("127.0.0.1:0")
	s.SetDumpRouterMap(false)
	s.Group("/api", func(group *ghttp.RouterGroup) {
		group.Middleware(responseMiddleware, accountMiddleware)
		group.Bind(trade.NewV1())
	})
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	defer s.Shutdown()
	for account, want := range map[string]string{"": "k1", "paper": "k1", "live": "k2", "other": ""} {
		key, sentID = "", ""
		body := `{"symbol":"A","side":"buy","type":"market","qty":"1"}`
		if account == "live" {
			body = `{"symbol":"A","side":"sell","type":"limit","qty":"1","limitPrice":"0.1234","clientOrderId":"` + clientID + `"}`
		}
		req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/orders", s.GetListenedPort()),
			strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set(accountHeader, account)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		if want != "" {
			if sentID == "" || account == "live" && sentID != clientID {
				t.Errorf("account %q: wrong client order id", account)
			}
			host := "paper-api.alpaca.markets"
			if account == "live" {
				host = "api.alpaca.markets"
			}
			want = "POST " + host + "/v2/orders " + want
		}
		if key != want {
			t.Errorf("account %q: got %q, want %q", account, key, want)
		}
	}
}
