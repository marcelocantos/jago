// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/security"
)

// TestBootLinesMatchFixtures holds bootLines to what each line's
// fixtures were recorded with.
func TestBootLinesMatchFixtures(t *testing.T) {
	for _, line := range bootLines {
		data, err := os.ReadFile(filepath.Join("testdata", "fixtures", "boot-"+line.boot, "RECORDED.txt"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"spring-security-web: " + line.security, "spring-webmvc: " + line.framework} {
			if !strings.Contains(string(data), want+"\n") {
				t.Errorf("boot-%s/RECORDED.txt does not say %q", line.boot, want)
			}
		}
	}
}

// TestRegexBoundRefusal: on a Spring Framework that bounds a path
// matcher's regex work (S28), a pattern a segment of which could reach
// the bound is refused by name when it is built; one that cannot is
// accepted; and on a Framework without the bound nothing is refused.
func TestRegexBoundRefusal(t *testing.T) {
	refusedWhenBounded := []string{
		"/a/*x*y",              // two runs that can fail
		"/a/{p}-{q}.txt",       // two variables mixed with text
		"/a/{id:(a+)+}",        // a group
		"/a/{id:a|b}",          // alternation
		"/a/{id:[0-9]+}{x}z",   // a constraint run and a variable that can fail
		"/a/{id:\\p{L}+}",      // a property class
		"/a/{id:[a-z]{2,5}}",   // a repetition range
	}
	acceptedWhenBounded := []string{
		"/a/b", "/a/**", "/a/*", "/a/?x?", "/a/{id}", "/a/{id:[0-9]+}", "/a/{id:\\d+}",
		"/a/*.json", "/a/file-*", "/a/*.*", "/a/x{id}", "/a/{name}.{ext}",
		"/a/{id:[a-f0-9]{8}}",
	}
	ant := func(p string) (err error) {
		defer func() {
			if r := recover(); r != nil {
				if n, ok := r.(*security.NotImplementedError); ok {
					err = n
					return
				}
				panic(r)
			}
		}()
		_, err = security.NewAntPathRequestMatcher("GET", p)
		return err
	}
	pathPattern := func(p string) (err error) {
		defer func() {
			if r := recover(); r != nil {
				if n, ok := r.(*security.NotImplementedError); ok {
					err = n
					return
				}
				panic(r)
			}
		}()
		_, err = security.NewPathPatternMatcher("GET", p)
		return err
	}
	if err := security.UseVersion("7.2.0"); err != nil {
		t.Fatal(err)
	}
	for _, fw := range []string{"7.1.0", "7.0.10", "6.2.19", "7.0.7", "6.2.18"} {
		if err := security.UseFrameworkVersion(fw); err != nil {
			t.Fatal(err)
		}
		antBound := fw != "7.0.7" && fw != "6.2.18"
		ppBound := fw == "7.1.0"
		for _, p := range refusedWhenBounded {
			if err := ant(p); (err != nil) != antBound {
				t.Errorf("Framework %s, Ant %s: %v (bounded: %t)", fw, p, err, antBound)
			} else if err != nil && !strings.Contains(err.Error(), "AntPathRequestMatcher") {
				t.Errorf("Framework %s, Ant %s: the refusal does not name the member: %v", fw, p, err)
			}
			if strings.Contains(p, "*x*y") {
				// '*' mixed with text: a regex element in PathPattern too.
			}
			if err := pathPattern(p); (err != nil) != ppBound {
				t.Errorf("Framework %s, PathPattern %s: %v (bounded: %t)", fw, p, err, ppBound)
			}
		}
		for _, p := range acceptedWhenBounded {
			if err := ant(p); err != nil {
				t.Errorf("Framework %s, Ant %s: %v", fw, p, err)
			}
			if err := pathPattern(p); err != nil {
				t.Errorf("Framework %s, PathPattern %s: %v", fw, p, err)
			}
		}
	}
	if err := security.UseFrameworkVersion("7.0"); err == nil {
		t.Error("a version without a patch number was accepted")
	}
}
