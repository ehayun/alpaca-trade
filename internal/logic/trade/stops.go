package trade

import (
	"context"
	"errors"
	"time"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
)

const (
	cancelWait = 5 * time.Second        // the longest wait for Alpaca to cancel one stop
	cancelPoll = 200 * time.Millisecond // between two checks of it
)

// protective tells if an open order is the stop loss of a position that exists. The stop of an order that did not
// fill yet is "held"; it reserves nothing, and canceling it could cancel that order.
func protective(o alpaca.Order) bool {
	return o.Type == alpaca.Stop && o.OrderClass == alpaca.OTO && o.Status != "held"
}

// cancelStops cancels the stop losses of one symbol and waits until Alpaca releases their shares.
// canceled counts the accepted cancels, also with an error.
func cancelStops(ctx context.Context, symbol string) (canceled int, err error) {
	client := clientOf(ctx)
	os, err := client.GetOrders(alpaca.GetOrdersRequest{Status: "open", Limit: 500, Symbols: []string{symbol}})
	if err != nil {
		return 0, err
	}
	for _, o := range os {
		if !protective(o) {
			continue
		}
		if err := client.CancelOrder(o.ID); err != nil {
			return canceled, err
		}
		canceled++
		for end := time.Now().Add(cancelWait); ; time.Sleep(cancelPoll) {
			now, err := client.GetOrder(o.ID)
			if err != nil {
				return canceled, err
			}
			if now.Status == "canceled" {
				break
			}
			if now.Status == "filled" {
				return canceled, userErr("הסטופ של " + symbol + " התבצע בינתיים")
			}
			if time.Now().After(end) {
				return canceled, errors.New("stop order " + o.ID + " is still " + now.Status)
			}
		}
	}
	return canceled, nil
}
