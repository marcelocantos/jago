//go:build jagoreview

package main

import (
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

type reviewFilter struct{}

func (reviewFilter) DoFilter(th *java.Thread, req security.HttpServletRequest, res security.HttpServletResponse, chain security.FilterChain) {
	res.AddHeader("X-R3-Dispatch", req.GetDispatcherType())
	chain.DoFilter(th, req, res)
}
func configureExtra(cfg *web.Config) error {
	for _, setting := range []struct {
		order, status int
		body          string
	}{{9, 409, "review-9"}, {20, 410, "review-20"}} {
		cfg.Advice = append(cfg.Advice, &web.Advice{Order: setting.order, Handlers: []*web.ExceptionHandler{{
			Matches: func(v any) bool { _, ok := v.(*java.IllegalStateException); return ok },
			Handle:  func(c *web.Ctx, _ *web.Raised) { c.Entity(web.EntityStatus(setting.status).Body(setting.body), nil) },
		}}})
	}
	var err error
	cfg.Filter, err = webjava.HookRegistered(webjava.Registered{Filter: reviewFilter{}, Registration: &webjava.Registration{
		Order: 12, URLPatterns: []string{"/dispatch", "/error"},
	}})
	return err
}
