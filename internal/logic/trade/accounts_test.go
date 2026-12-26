package trade

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"alpaca-app/internal/consts"
	"alpaca-app/internal/model"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLostOrderReply(t *testing.T) {
	oldAccounts, oldTransport := accounts, http.DefaultTransport
	defer func() { accounts, http.DefaultTransport = oldAccounts, oldTransport }()
	if err := Init(func(k string) string { return "test-" + k }); err != nil {
		t.Fatal(err)
	}
	ctx, err := WithAccount(t.Context(), "live")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name               string
		post, lookup, code int
	}{
		{"lost reply", 0, 200, 0},
		{"server error", 502, 200, 0},
		{"timeout and not found", 408, 404, consts.CodeOrderUnknown.Code()},
		{"both calls fail", 0, 503, consts.CodeOrderUnknown.Code()},
		{"rejected", 422, 0, consts.CodeUser.Code()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var posts, reads int
			const id = "abcd0123456789abcd0123456789abcd"
			http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.Host != "api.alpaca.markets" {
					t.Fatal("wrong account")
				}
				status, body := tc.post, `{"message":"declined"}`
				switch r.Method + " " + r.URL.Path {
				case "POST /v2/orders":
					posts++
					var in struct {
						ID string `json:"client_order_id"`
					}
					if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.ID != id {
						t.Fatalf("submitted id %q, %v", in.ID, err)
					}
					if status == 0 {
						return nil, errors.New("lost response")
					}
				case "GET /v2/orders:by_client_order_id":
					reads++
					if r.URL.Query().Get("client_order_id") != id {
						t.Fatal("wrong lookup id")
					}
					status = tc.lookup
					if status == 200 {
						body = `{"id":"found","client_order_id":"` + id + `"}`
					}
				default:
					t.Fatalf("unexpected request %s", r.URL.Path)
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
			})
			o, err := PlaceOrder(ctx, model.OrderInput{Symbol: "AAA", Qty: "1", Type: "market", Side: "sell", ClientOrderID: id})
			if posts != 1 || reads != min(1, tc.lookup) {
				t.Fatalf("%d submissions, %d lookups", posts, reads)
			}
			if tc.code == 0 {
				if err != nil || o == nil || o.ID != "found" {
					t.Fatalf("lookup: %v, %v", o, err)
				}
			} else if err == nil || gerror.Code(err).Code() != tc.code || o != nil {
				t.Fatalf("want code %d, got %v, %v", tc.code, o, err)
			}
		})
	}
}

func TestOpenOrderPages(t *testing.T) {
	oldAccounts, oldTransport := accounts, http.DefaultTransport
	defer func() { accounts, http.DefaultTransport = oldAccounts, oldTransport }()
	if err := Init(func(k string) string { return "test-" + k }); err != nil {
		t.Fatal(err)
	}
	ctx, err := WithAccount(t.Context(), "live")
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	repeat := false
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		q := r.URL.Query()
		if r.URL.Host != "api.alpaca.markets" || r.Method != "GET" || q.Get("status") != "open" || q.Get("limit") != "500" || q.Get("direction") != "desc" {
			t.Fatalf("wrong order request %s", r.URL)
		}
		var page []string
		switch q.Get("before_order_id") {
		case "499":
			if !repeat {
				page = []string{`{"id":"500"}`}
				break
			}
			fallthrough
		case "":
			for i := range 500 {
				page = append(page, fmt.Sprintf(`{"id":"%d","submitted_at":"2026-12-18T14:30:00Z"}`, i))
			}
		default:
			t.Fatal("wrong order cursor")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[" + strings.Join(page, ",") + "]")), Header: http.Header{}, Request: r}, nil
	})
	got, err := Orders(ctx, false, Notes{"500": "last"})
	if err != nil || calls != 2 || len(got) != 501 || got[500].Note != "last" {
		t.Fatalf("%d orders in %d calls: %v", len(got), calls, err)
	}
	repeat = true
	if _, err := Orders(ctx, false, nil); err == nil || calls != 4 {
		t.Fatalf("repeated page: %d calls, %v", calls, err)
	}
}

// Nothing here reaches the network: the transport only records the requests.
func TestAccounts(t *testing.T) {
	oldAccounts, oldTransport := accounts, http.DefaultTransport
	defer func() { accounts, http.DefaultTransport = oldAccounts, oldTransport }()
	var last string
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		last = r.Method + " " + r.URL.Scheme + "://" + r.URL.Host + " " + r.Header.Get("APCA-API-KEY-ID") + " " + r.Header.Get("APCA-API-SECRET-KEY")
		body := `{}`
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/orders") {
			body = `[]` // a close reads the open orders first
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
	})
	t.Setenv("APCA_API_BASE_URL", "https://api.alpaca.markets") // must have no effect on the paper account

	keys := map[string]string{"APCA_API_KEY_ID": "pk", "APCA_API_SECRET_KEY": "ps"}
	if err := Init(env(keys)); err != nil || HasAccount("live") {
		t.Fatalf("paper only: live %v, %v", HasAccount("live"), err)
	}
	if _, err := WithAccount(context.Background(), "live"); gerror.Code(err) != consts.CodeUser {
		t.Fatalf("live without keys: want a user error, got %v", err)
	}

	keys["APCA_AUTO_API_KEY_ID"], keys["APCA_AUTO_API_SECRET_KEY"] = "AKa", "as" // not a paper key: the live URL
	if err := Init(env(keys)); err != nil || !HasAccount(AutoAccount) || Accounts()[1].Paper {
		t.Fatalf("auto with a live key: %+v, %v", Accounts(), err)
	}
	keys["APCA_LIVE_API_KEY_ID"], keys["APCA_LIVE_API_SECRET_KEY"] = "lk", "ls"
	keys["APCA_AUTO_API_KEY_ID"] = "PKa"
	if err := Init(env(keys)); err != nil || !HasAccount("live") || len(Accounts()) != 3 || !Accounts()[2].Paper {
		t.Fatalf("with live and auto: %+v, %v", Accounts(), err)
	}
	order := model.OrderInput{Symbol: "A", Side: "buy", Type: "market", Qty: "1"}
	short := model.OrderInput{Symbol: "A", Side: "sell", Type: "market", Qty: "1", Short: true}
	changes := map[string]func(context.Context) error{
		"order":  func(ctx context.Context) error { _, err := PlaceOrder(ctx, order); return err },
		"short":  func(ctx context.Context) error { _, err := PlaceOrder(ctx, short); return err },
		"cancel": func(ctx context.Context) error { return CancelOrder(ctx, "id") },
		"close":  func(ctx context.Context) error { _, err := ClosePosition(ctx, "A"); return err },
	}
	for id, want := range map[string]string{"": "https://paper-api.alpaca.markets pk ps", "paper": "https://paper-api.alpaca.markets pk ps", "live": "https://api.alpaca.markets lk ls", AutoAccount: "https://paper-api.alpaca.markets PKa as"} {
		ctx, err := WithAccount(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Account(ctx); err != nil || last != "GET "+want {
			t.Errorf("read %q: got %q, %v", id, last, err)
		}
		for name, change := range changes {
			last = ""
			err := change(ctx)
			if name != "short" && err != nil || !strings.HasSuffix(last, want) {
				t.Errorf("%s on %q: got %q, %v", name, id, last, err)
			}
		}
		// The watchlist and the favorites are shared: always in the paper account.
		if _, _ = Watchlist(ctx, WatchlistName); !strings.Contains(last, "paper-api") {
			t.Errorf("watchlist: %q", last)
		}
	}
	for _, half := range []string{"APCA_LIVE_API_KEY_ID", "APCA_LIVE_API_SECRET_KEY"} {
		if err := Init(env(map[string]string{half: "x"})); err == nil {
			t.Errorf("only %s: want an error", half)
		}
	}
}
