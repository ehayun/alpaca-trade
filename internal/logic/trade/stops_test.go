package trade

import (
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/errors/gerror"

	"alpaca-app/internal/consts"
)

// A close cancels the stop loss of the position first, and only that one. Nothing here reaches the network.
func TestCloseCancelsStop(t *testing.T) {
	oldAccounts, oldTransport := accounts, http.DefaultTransport
	defer func() { accounts, http.DefaultTransport = oldAccounts, oldTransport }()

	closeStatus, stopStatus := 200, "canceled"
	var calls []string
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		call := r.Method + " " + strings.TrimPrefix(r.URL.Path, "/v2/")
		calls = append(calls, call)
		status, body := 200, `{}`
		switch call {
		case "GET orders":
			body = `[{"id":"stop","type":"stop","order_class":"oto","status":"new"},
				{"id":"waits","type":"stop","order_class":"oto","status":"held"},
				{"id":"own","type":"stop","order_class":"simple","status":"new"},
				{"id":"limit","type":"limit","order_class":"simple","status":"new"}]`
		case "GET orders/stop":
			body = `{"id":"stop","status":"` + stopStatus + `"}`
		case "DELETE positions/A":
			status = closeStatus
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}, Request: r}, nil
	})
	if err := Init(env(map[string]string{"APCA_API_KEY_ID": "pk", "APCA_API_SECRET_KEY": "ps"})); err != nil {
		t.Fatal(err)
	}

	want := []string{"GET orders", "DELETE orders/stop", "GET orders/stop", "DELETE positions/A"}
	if _, err := ClosePosition(context.Background(), "a"); err != nil || !slices.Equal(calls, want) {
		t.Fatalf("calls %v, %v", calls, err)
	}

	closeStatus = 500 // the user must know that the stop is gone, also when the reason is hidden
	if _, err := ClosePosition(context.Background(), "A"); gerror.Code(err) != consts.CodeUser || !strings.Contains(err.Error(), "ללא הגנה") {
		t.Fatalf("close failed: %v", err)
	}

	closeStatus, stopStatus, calls = 200, "filled", nil
	if _, err := ClosePosition(context.Background(), "A"); err == nil || slices.Contains(calls, "DELETE positions/A") {
		t.Fatalf("a stop that filled must end the close: %v, %v", calls, err)
	}
}
