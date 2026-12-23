// Package engine connects the automatic engine to the app: it starts it on the server and serves its state.
package engine

import (
	"context"
	"os"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gres"
	"github.com/gogf/gf/v2/util/gconv"

	v1 "alpaca-app/api/engine/v1"
	"alpaca-app/internal/logic/engine"
)

type ControllerV1 struct{}

func NewV1() *ControllerV1 { return &ControllerV1{} }

var running *engine.Engine // nil when the engine does not run here

// Start runs the engine until ctx ends: only in the packed binary (the server), and when config.yaml enables it.
func Start(ctx context.Context) {
	cfg := g.Cfg().MustGet(ctx, "engine").MapStrVar()
	if gres.IsEmpty() || !cfg["enabled"].Bool() {
		return
	}
	p, u, err := load(cfg)
	if err == nil {
		running, err = engine.New(p, u, os.Getenv)
	}
	if err != nil {
		g.Log().Errorf(ctx, "engine does not start: %+v", err)
		return
	}
	go running.Run(ctx)
}

// load reads the limits; a value that is missing keeps its default.
func load(cfg map[string]*g.Var) (engine.Params, engine.Universe, error) {
	p := engine.Defaults
	m := map[string]any{}
	for k, v := range cfg {
		m[k] = v.Val()
	}
	if err := gconv.Struct(m, &p); err != nil {
		return p, engine.Universe{}, err
	}
	u := engine.Universe{Symbols: cfg["symbols"].Strings()}
	for _, s := range cfg["pairs"].Strings() {
		a, b, ok := strings.Cut(s, "/")
		if !ok || a == "" || b == "" {
			return p, u, gerror.Newf("engine.pairs: %q is not A/B", s)
		}
		u.Pairs = append(u.Pairs, [2]string{a, b})
	}
	if len(u.Symbols) == 0 || p.Reconcile <= 0 || p.RadarEvery <= 0 {
		return p, u, gerror.New("engine: symbols, reconcile and radarEvery are needed")
	}
	return p, u, nil
}

func (c *ControllerV1) Status(ctx context.Context, req *v1.StatusReq) (res *v1.StatusRes, err error) {
	if running == nil {
		return &v1.StatusRes{}, nil
	}
	s := running.Status()
	return &v1.StatusRes{Running: true, Status: &s}, nil
}

func (c *ControllerV1) Release(ctx context.Context, req *v1.ReleaseReq) (res *v1.ReleaseRes, err error) {
	if running == nil {
		return nil, gerror.New("המנוע לא רץ כאן")
	}
	if err := running.Release(ctx); err != nil {
		return nil, err
	}
	return c.Status(ctx, nil)
}
