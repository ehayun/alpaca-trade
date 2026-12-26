package cmd

import (
	"context"
	"os"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcmd"

	"alpaca-app/internal/controller/engine"
	"alpaca-app/internal/controller/market"
	"alpaca-app/internal/controller/scanner"
	"alpaca-app/internal/controller/trade"
	marketlogic "alpaca-app/internal/logic/market"
	summarylogic "alpaca-app/internal/logic/summary"
	tradelogic "alpaca-app/internal/logic/trade"
)

var Main = gcmd.Command{
	Name:  "main",
	Usage: "main",
	Brief: "start http server",
	Func: func(ctx context.Context, parser *gcmd.Parser) (err error) {
		a, err := newAuth()
		if err != nil {
			return err
		}
		if err := tradelogic.Init(os.Getenv); err != nil {
			return err
		}
		marketlogic.H4Dir = g.Cfg().MustGet(ctx, "market.h4Dir", marketlogic.H4Dir).String()
		marketlogic.LoadSessions = tradelogic.Sessions
		summarylogic.SectorETFs = g.Cfg().MustGet(ctx, "summary.sectorETFs").Strings()
		s := g.Server()
		// Browsers must ask again for CSS/JS (a cheap 304 when unchanged), or an update shows the old page.
		s.BindHookHandler("/*", ghttp.HookBeforeServe, func(r *ghttp.Request) {
			r.Response.Header().Set("Cache-Control", "no-cache")
		})
		s.Group("/", func(group *ghttp.RouterGroup) {
			group.GET("/healthz", func(r *ghttp.Request) { r.Response.Write("ok") })
			group.GET("/login", a.loginPage)
			group.POST("/login", a.login)
		})
		s.Group("/", func(group *ghttp.RouterGroup) {
			group.Middleware(a.middleware)
			group.GET("/", func(r *ghttp.Request) {
				tpl := g.Map{"minVolume": scanner.DefaultMinVolume(r.Context()), "minQuality": scanner.MinQuality(r.Context()), "accounts": tradelogic.Accounts(), "hasAuto": tradelogic.HasAccount(tradelogic.AutoAccount)}
				if err := r.Response.WriteTpl("index.html", tpl); err != nil {
					g.Log().Errorf(r.Context(), "%+v", err)
				}
			})
			group.GET("/engine", func(r *ghttp.Request) {
				if err := r.Response.WriteTpl("engine.html"); err != nil {
					g.Log().Errorf(r.Context(), "%+v", err)
				}
			})
		})
		s.Group("/api", func(group *ghttp.RouterGroup) {
			group.Middleware(a.middleware, responseMiddleware, accountMiddleware)
			group.Bind(market.NewV1(), trade.NewV1(), scanner.NewV1(), engine.NewV1())
		})
		go scanner.Schedule(ctx)
		go scanner.KeepH4(ctx)
		go scanner.KeepOutcomes(ctx)
		go scanner.KeepTrader(ctx)
		engine.Start(ctx)
		s.Run()
		return nil
	},
}
