// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"strconv"

	rtjava "github.com/marcelocantos/jago/rt/java"
)

// Members whose arguments decide, at translation, whether the runtime
// can reproduce the call (D60): an argument that selects a behaviour the
// runtime does not have is refused where it is written when it is a
// constant, instead of being dropped or failing at run time.
var constArgRules = map[string]func(f *fn, c *call){
	// Fair locks and semaphores grant in arrival order; the runtime's do
	// not. Only the constant false (the default) is accepted.
	"java/util/concurrent/locks/ReentrantLock.<init>(Z)V":          refuseUnlessFalse(0, "fair-lock"),
	"java/util/concurrent/locks/ReentrantReadWriteLock.<init>(Z)V": refuseUnlessFalse(0, "fair-lock"),
	"java/util/concurrent/Semaphore.<init>(IZ)V":                   refuseUnlessFalse(1, "fair-lock"),
	// A constant pattern with a letter or section the runtime does not
	// implement is refused here; a pattern computed at run time throws
	// UnsupportedOperationException when it is built.
	"java/time/format/DateTimeFormatter.ofPattern(Ljava/lang/String;)Ljava/time/format/DateTimeFormatter;": func(f *fn, c *call) {
		if len(c.args) != 1 || c.args[0].node == nil {
			return
		}
		if v, ok := f.constOf(c.args[0].node); ok && v.k == 's' {
			if why := rtjava.DateTimePatternUnsupported(v.s); why != "" {
				f.unsupported(c.n, "time-pattern", "DateTimeFormatter.ofPattern("+strconv.Quote(v.s)+"): "+why)
			}
		}
	},
}

func refuseUnlessFalse(i int, construct string) func(f *fn, c *call) {
	return func(f *fn, c *call) {
		if i >= len(c.args) || c.args[i].node == nil {
			return
		}
		if v, ok := f.constOf(c.args[i].node); ok && v.k == 'Z' && v.i == 0 {
			return
		}
		f.unsupported(c.n, construct, dotted(c.sym.Owner)+" with a fairness argument that is not the constant false: the runtime does not grant in arrival order")
	}
}

// checkConstArgs applies the rule of the member a call names, if any.
func (f *fn) checkConstArgs(c *call) {
	if rule := constArgRules[c.sym.Owner+"."+c.sym.Name+c.sym.Desc]; rule != nil {
		rule(f, c)
	}
}
