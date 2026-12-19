package trade

import (
	"context"
	"errors"

	"github.com/alpacahq/alpaca-trade-api-go/v3/alpaca"
)

// liveURL is the real money API. Only the account with the id "live" uses it, with its own keys.
const liveURL = "https://api.alpaca.markets"

type account struct {
	id     string
	client *alpaca.Client
}

// accounts are the accounts the user can see. The first is the paper account and the default; the live
// account is there only when its keys are in the environment.
var accounts = []account{newAccount("paper", "", "")}

// newAccount takes the URL from the id only. Without keys the SDK reads APCA_API_KEY_ID / APCA_API_SECRET_KEY.
func newAccount(id, key, secret string) account {
	url := PaperURL
	if id == "live" {
		url = liveURL
	}
	return account{id, alpaca.NewClient(alpaca.ClientOpts{APIKey: key, APISecret: secret, BaseURL: url})}
}

// Init reads the keys of the accounts from the environment.
func Init(getenv func(string) string) error {
	list := []account{newAccount("paper", getenv("APCA_API_KEY_ID"), getenv("APCA_API_SECRET_KEY"))}
	key, secret := getenv("APCA_LIVE_API_KEY_ID"), getenv("APCA_LIVE_API_SECRET_KEY")
	if (key == "") != (secret == "") { // the SDK would fill the empty one from the paper account
		return errors.New("the live account needs both APCA_LIVE_API_KEY_ID and APCA_LIVE_API_SECRET_KEY")
	}
	if key != "" {
		list = append(list, newAccount("live", key, secret))
	}
	accounts = list
	return nil
}

// HasLive tells if the live account is configured.
func HasLive() bool { return len(accounts) > 1 }

type accountKey struct{}

// WithAccount puts the account of a request into its context. An empty id is the paper account.
// An unknown id is an error and never the default: an order must go only to the account the page shows.
func WithAccount(ctx context.Context, id string) (context.Context, error) {
	if id == "" {
		return ctx, nil
	}
	for _, a := range accounts {
		if a.id == id {
			return context.WithValue(ctx, accountKey{}, a), nil
		}
	}
	return nil, userErr("החשבון לא נמצא, יש לרענן את הדף")
}

// PaperOnly puts the paper account into the context, also when the page shows the live account.
func PaperOnly(ctx context.Context) context.Context {
	return context.WithValue(ctx, accountKey{}, accounts[0])
}

// clientOf is the Alpaca client of the account of the request.
func clientOf(ctx context.Context) *alpaca.Client {
	if a, ok := ctx.Value(accountKey{}).(account); ok {
		return a.client
	}
	return accounts[0].client
}
