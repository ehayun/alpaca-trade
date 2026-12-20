package v1

import (
	"github.com/gogf/gf/v2/frame/g"

	"alpaca-app/internal/logic/valuation"
)

type StartReq struct {
	g.Meta `path:"/valuation" method:"post" tags:"Valuation" summary:"Screen all US stocks by their multiples, in the background"`
}

type StartRes = valuation.Status

type StatusReq struct {
	g.Meta `path:"/valuation" method:"get" tags:"Valuation" summary:"Progress of the screen and of the weekly refresh, or the last result"`
}

type StatusRes = valuation.Status

type IndustriesReq struct {
	g.Meta `path:"/valuation/industries" method:"get" tags:"Valuation" summary:"All industries with a Hebrew name and an explanation"`
}

type IndustriesRes struct {
	Industries []valuation.Industry `json:"industries"`
}
