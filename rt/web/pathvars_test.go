// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"bufio"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// TestPathVariableNames holds ParsePattern to the PathPatternParser of
// each Boot line's Spring (testdata/pathvars, written by
// PathVariables.java against the recorder builds): which names of
// captured variables it accepts (a Java identifier, hyphens allowed
// after the first character, so {item-id} is a name and {a.b} is a
// mapping Spring refuses to start with), what it says when it refuses,
// and the variables a path yields. Patterns without a leading slash are
// left out: Spring's request mapping adds the slash, not the parser.
func TestPathVariableNames(t *testing.T) {
	for _, line := range []string{"3.5", "4.0"} {
		f, err := os.Open("testdata/pathvars/boot-" + line + ".jsonl")
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			var row struct {
				Pattern, Path string
				OK            bool
				Matches       bool
				Vars          map[string]string
				Error         string
			}
			if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(row.Pattern, "/") {
				continue
			}
			n++
			p, err := ParsePattern(row.Pattern)
			if !row.OK {
				if err == nil || !strings.Contains(err.Error(), row.Error) {
					t.Errorf("Boot %s: Spring refuses %q (%s); got %v", line, row.Pattern, row.Error, err)
				}
				continue
			}
			if err != nil {
				t.Errorf("Boot %s: Spring accepts %q; got %v", line, row.Pattern, err)
				continue
			}
			path, _ := parsePath(row.Path)
			vars, ok := p.match(path)
			if ok != row.Matches {
				t.Errorf("Boot %s: %q against %q: Spring matches %v, got %v", line, row.Pattern, row.Path, row.Matches, ok)
				continue
			}
			if ok && !reflect.DeepEqual(nonNil(vars), nonNil(row.Vars)) {
				t.Errorf("Boot %s: %q against %q: Spring's variables %v, got %v", line, row.Pattern, row.Path, row.Vars, vars)
			}
		}
		f.Close()
		if n < 40 {
			t.Errorf("Boot %s: only %d patterns compared", line, n)
		}
	}
}

func nonNil(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
