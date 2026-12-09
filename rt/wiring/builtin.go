// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package wiring

import "strings"

// Builtin returns the condition implementations that hold for every
// application: the ones jago itself introduces and the Boot conditions
// that are a plain function of configuration.
func Builtin() map[string]CustomCondition {
	return map[string]CustomCondition{
		// An auto-configuration is skipped when
		// spring.autoconfigure.exclude lists it.
		"jago/NotExcluded": func(ctx *Context, g *Guard) (bool, error) {
			v, ok := ctx.Env.Get("spring.autoconfigure.exclude")
			if !ok {
				return true, nil
			}
			for _, x := range strings.Split(v, ",") {
				if strings.TrimSpace(x) == g.Attrs["class"] {
					return false, nil
				}
			}
			return true, nil
		},
	}
}
