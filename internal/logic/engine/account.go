package engine

import (
	"errors"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
	"github.com/alpacahq/alpaca-trade-api-go/v3/marketdata"

	"alpaca-app/internal/logic/trade"
)

// The environment of the engine account. Eli puts the keys on the server only.
const (
	EnvKey    = "APCA_ENGINE_API_KEY_ID"
	EnvSecret = "APCA_ENGINE_API_SECRET_KEY"
)

// ErrNoKeys means the engine account is not configured; the engine then runs its shadow book only.
var ErrNoKeys = errors.New("no keys for the engine account")

// newClient makes the only clients the engine has. The URL is the paper API and is not configurable, so the engine
// cannot trade real money. Its keys must be its own: not those of the app's paper account or of the live account.
func newClient(getenv func(string) string) (*alpaca.Client, *marketdata.Client, error) {
	key, secret := getenv(EnvKey), getenv(EnvSecret)
	if key == "" && secret == "" {
		return nil, nil, ErrNoKeys
	}
	if key == "" || secret == "" { // the SDK would fill the empty one from the app's account
		return nil, nil, errors.New("the engine account needs both " + EnvKey + " and " + EnvSecret)
	}
	for _, other := range []string{"APCA_API_KEY_ID", "APCA_LIVE_API_KEY_ID", "APCA_API_SECRET_KEY", "APCA_LIVE_API_SECRET_KEY"} {
		if v := getenv(other); v != "" && (v == key || v == secret) {
			return nil, nil, errors.New("the engine account must have its own keys, not those of " + other)
		}
	}
	// The quotes of the kernel are IEX: real time and free, on the key of the engine, so they do not use the
	// request limit of the app.
	quotes := marketdata.NewClient(marketdata.ClientOpts{APIKey: key, APISecret: secret, Feed: marketdata.IEX})
	return alpaca.NewClient(alpaca.ClientOpts{APIKey: key, APISecret: secret, BaseURL: trade.PaperURL}), quotes, nil
}
