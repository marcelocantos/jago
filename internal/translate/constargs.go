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

// regexRule refuses a call whose constant pattern (argument re) uses
// what the runtime's java.util.regex does not reproduce (D80); flags is
// the index of a flags argument, or -1. A pattern built at run time is
// refused when it is compiled.
func regexRule(re, flags int) func(f *fn, c *call) {
	return func(f *fn, c *call) {
		if re >= len(c.args) || c.args[re].node == nil {
			return
		}
		v, ok := f.constOf(c.args[re].node)
		if !ok || v.k != 's' {
			return
		}
		fl := int32(0)
		if flags >= 0 && flags < len(c.args) && c.args[flags].node != nil {
			if fv, ok := f.constOf(c.args[flags].node); ok && fv.k == 'I' {
				fl = int32(fv.i)
			}
		}
		if why := rtjava.RegexUnsupported(v.s, fl); why != "" {
			f.unsupported(c.n, "regex", "the pattern "+strconv.Quote(v.s)+": "+why)
		}
	}
}

func init() {
	for k, r := range map[string]func(f *fn, c *call){
		"java/util/regex/Pattern.compile(Ljava/lang/String;)Ljava/util/regex/Pattern;":          regexRule(0, -1),
		"java/util/regex/Pattern.compile(Ljava/lang/String;I)Ljava/util/regex/Pattern;":         regexRule(0, 1),
		"java/util/regex/Pattern.matches(Ljava/lang/String;Ljava/lang/CharSequence;)Z":          regexRule(0, -1),
		"java/lang/String.matches(Ljava/lang/String;)Z":                                         regexRule(0, -1),
		"java/lang/String.replaceAll(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;":   regexRule(0, -1),
		"java/lang/String.replaceFirst(Ljava/lang/String;Ljava/lang/String;)Ljava/lang/String;": regexRule(0, -1),
		"java/lang/String.split(Ljava/lang/String;)[Ljava/lang/String;":                         regexRule(0, -1),
		"java/lang/String.split(Ljava/lang/String;I)[Ljava/lang/String;":                        regexRule(0, -1),
	} {
		constArgRules[k] = r
	}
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
