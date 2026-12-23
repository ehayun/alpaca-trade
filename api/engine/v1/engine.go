package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/engine"
)

type StatusReq struct {
	g.Meta `path:"/engine" method:"get" tags:"Engine" summary:"State of the automatic engine: account, regime, sleeves, breaker and ledger"`
}

type StatusRes struct {
	Running bool `json:"running"` // false on a machine that does not run the engine (not the server)
	*engine.Status
}

type ReleaseReq struct {
	g.Meta `path:"/engine/release" method:"post" tags:"Engine" summary:"Remove the lock of RED and bring the breaker back to GREEN"`
}

type ReleaseRes = StatusRes
