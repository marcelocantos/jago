// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
	"github.com/marcelocantos/jago/rt/wiring"
)

// corsWorld is a configuration with the CORS source bean of the
// corsorder recordings: an UrlBasedCorsConfigurationSource named
// corsConfigurationSource, declared as the interface unless declared
// is set.
func corsWorld(t *testing.T, declared bool) *world {
	t.Helper()
	if err := security.UseVersion("7.2.0"); err != nil {
		t.Fatal(err)
	}
	u := users()
	config, err := security.NewConfiguration(&security.ConfigurationArgs{
		UserDetailsService: u, CorsConfigurationSource: corsOrderSource(false),
		UrlBasedCorsConfigurationSource: true, UrlBasedCorsConfigurationSourceDeclared: declared,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &world{config: config, users: u}
}

// plainChain and corsChain are a corsOrderChain's filters as Spring
// built them on Boot 4.2 (Spring Security 7.2.0), without and with a
// CorsFilter: chains A and B of the co-iface-after recording.
var plainChain, corsChain = func() ([]string, []string) {
	chains, err := sectest.ReadChains(filepath.Join("testdata", "fixtures", "boot-4.2", "co-iface-after.chains.txt"))
	if err != nil || len(chains) != 3 {
		panic(fmt.Sprint("co-iface-after.chains.txt: ", err, len(chains)))
	}
	return chains[0], chains[1]
}()

func hasCorsFilter(c sfc) bool {
	for _, name := range c.(*security.DefaultSecurityFilterChain).FilterClassNames() {
		if strings.HasSuffix(name, ".CorsFilter") {
			return true
		}
	}
	return false
}

// TestProxyIsHeldToTheApplicationsChains: the proxy is built only from
// chains that have the filters the real application's chains have
// (S32).
func TestProxyIsHeldToTheApplicationsChains(t *testing.T) {
	refused := func(t *testing.T, args *security.FilterChainProxyArgs, want string) {
		t.Helper()
		_, err := security.NewFilterChainProxy(args)
		if _, ok := err.(*security.NotImplementedError); !ok || !strings.Contains(err.Error(), want) {
			t.Fatalf("want a refusal by name containing %q, got %v", want, err)
		}
	}

	t.Run("without the application's chains", func(t *testing.T) {
		w := corsWorld(t, true)
		refused(t, &security.FilterChainProxyArgs{Chains: []sfc{corsOrderChain(w, "/a/**", nil)}}, "FilterChainProxyArgs.SpringChains")
	})
	t.Run("a chain the application built with another filter", func(t *testing.T) {
		// The application's chain has a filter this configuration does
		// not account for: whatever put it there is not modelled.
		w := corsWorld(t, true)
		spring := append(append([]string{}, corsChain[:5]...), append([]string{"PreFlightRequestFilter"}, corsChain[5:]...)...)
		refused(t, &security.FilterChainProxyArgs{Chains: []sfc{corsOrderChain(w, "/a/**", nil)}, SpringChains: [][]string{spring}}, "PreFlightRequestFilter")
	})
	t.Run("another number of chains", func(t *testing.T) {
		w := corsWorld(t, true)
		refused(t, &security.FilterChainProxyArgs{Chains: []sfc{corsOrderChain(w, "/a/**", nil)}, SpringChains: [][]string{corsChain, corsChain}}, "the application built 2, this configuration builds 1")
	})
	t.Run("ignoring matchers the application does not have", func(t *testing.T) {
		w := corsWorld(t, true)
		ignored, err := security.NewPathPatternMatcher("", "/static/**")
		if err != nil {
			t.Fatal(err)
		}
		refused(t, &security.FilterChainProxyArgs{Chains: []sfc{corsOrderChain(w, "/a/**", nil)}, Ignoring: []security.RequestMatcher{ignored}, SpringChains: [][]string{corsChain}}, "web.ignoring()")
		if _, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []sfc{corsOrderChain(w, "/a/**", nil)}, Ignoring: []security.RequestMatcher{ignored}, SpringChains: [][]string{{}, corsChain}}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("declared as UrlBasedCorsConfigurationSource: every chain has cors", func(t *testing.T) {
		w := corsWorld(t, true)
		chain := corsOrderChain(w, "/a/**", nil)
		if !hasCorsFilter(chain) {
			t.Fatal("no CorsFilter on a chain of an application whose source bean is declared UrlBasedCorsConfigurationSource")
		}
		// The application's chain, qualified as the witness reports it.
		qualified := make([]string, len(corsChain))
		for i, name := range corsChain {
			qualified[i] = "org.example." + name
		}
		if _, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []sfc{chain}, SpringChains: [][]string{qualified}}); err != nil {
			t.Fatal(err)
		}
		refused(t, &security.FilterChainProxyArgs{Chains: []sfc{corsOrderChain(w, "/a/**", nil)}, SpringChains: [][]string{plainChain}}, "security filter chain 1 (/a/**)")
	})

	// Declared as the interface: Spring gives a chain the filter only if
	// the bean had been instantiated when the chain's HttpSecurity was
	// created.
	t.Run("undecided: no filters before the proxy settles it", func(t *testing.T) {
		w := corsWorld(t, false)
		chain := corsOrderChain(w, "/a/**", nil)
		for name, use := range map[string]func(){
			"GetFilters":       func() { chain.GetFilters() },
			"FilterClassNames": func() { chain.(*security.DefaultSecurityFilterChain).FilterClassNames() },
		} {
			if got := thrown(use); !strings.Contains(got, "(S32)") {
				t.Errorf("%s on an undecided chain: want a refusal naming S32, got %q", name, got)
			}
		}
	})
	t.Run("undecided: refused with no application to compare with", func(t *testing.T) {
		w := corsWorld(t, false)
		refused(t, &security.FilterChainProxyArgs{Chains: []sfc{corsOrderChain(w, "/a/**", nil)}, Unwitnessed: true}, "creation order of the application's beans")
	})
	t.Run("undecided: taken from the application's chains", func(t *testing.T) {
		w := corsWorld(t, false)
		// Go builds the chains in an order of its own; Spring's answer
		// for each does not follow it.
		a, b, c := corsOrderChain(w, "/a/**", nil), corsOrderChain(w, "/b/**", corsDefaults), corsOrderChain(w, "/c/**", nil)
		if _, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []sfc{a, b, c}, SpringChains: [][]string{corsChain, corsChain, plainChain}}); err != nil {
			t.Fatal(err)
		}
		if !hasCorsFilter(a) || !hasCorsFilter(b) || hasCorsFilter(c) {
			t.Errorf("CorsFilter on a, b, c: %v %v %v; the application has it on a and b", hasCorsFilter(a), hasCorsFilter(b), hasCorsFilter(c))
		}
	})
	t.Run("the chain's own cors settles it", func(t *testing.T) {
		w := corsWorld(t, false)
		on, off := corsOrderChain(w, "/a/**", corsDefaults), corsOrderChain(w, "/b/**", corsDisable)
		if !hasCorsFilter(on) || hasCorsFilter(off) {
			t.Fatalf("cors() gives %v, cors(disable) gives %v", hasCorsFilter(on), hasCorsFilter(off))
		}
		// Spring cannot have built them otherwise: a difference is refused.
		refused(t, &security.FilterChainProxyArgs{Chains: []sfc{on, off}, SpringChains: [][]string{plainChain, plainChain}}, "security filter chain 1 (/a/**)")
	})
	t.Run("both the chains and Unwitnessed", func(t *testing.T) {
		w := corsWorld(t, true)
		if _, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []sfc{corsOrderChain(w, "/a/**", nil)}, SpringChains: [][]string{corsChain}, Unwitnessed: true}); err == nil {
			t.Fatal("accepted")
		}
	})
}

type noProperties struct{}

func (noProperties) Get(string) (string, bool)   { return "", false }
func (noProperties) AcceptsProfiles(string) bool { return true }

// TestConfigurationFromContext: the lookups generated wiring does in
// the container are Spring Security's (S32): the CORS source by the
// name corsConfigurationSource, the declared type from the bean
// definitions, and a bean named corsFilter.
func TestConfigurationFromContext(t *testing.T) {
	const (
		sourceType = "org/springframework/web/cors/CorsConfigurationSource"
		urlType    = "org/springframework/web/cors/UrlBasedCorsConfigurationSource"
		filterType = "org/springframework/web/filter/CorsFilter"
	)
	cand := func(name, declared string, types ...string) *wiring.Candidate {
		return &wiring.Candidate{Name: name, Type: declared, Types: append([]string{declared}, types...), Source: "app/Config#" + name}
	}
	cases := []struct {
		name  string
		beans []*wiring.Candidate
		// one chain with no cors call, and one that calls cors():
		// "cors", "none", "undecided", or the refusal's text.
		plain, called string
	}{
		{"no CORS bean", nil, "none", "cors() without a corsConfigurationSource bean"},
		{"declared as the interface", []*wiring.Candidate{cand("corsConfigurationSource", sourceType)}, "undecided", "cors"},
		{"declared UrlBasedCorsConfigurationSource", []*wiring.Candidate{cand("corsConfigurationSource", urlType, sourceType)}, "cors", "cors"},
		{"declared as the interface under another name", []*wiring.Candidate{cand("appCors", sourceType)}, "none", "cors() without a corsConfigurationSource bean"},
		{"declared UrlBasedCorsConfigurationSource under another name", []*wiring.Candidate{cand("appCors", urlType, sourceType)},
			"cors() without a corsConfigurationSource bean", "cors() without a corsConfigurationSource bean"},
		{"two declared UrlBasedCorsConfigurationSource, one of them named", []*wiring.Candidate{cand("corsConfigurationSource", urlType, sourceType), cand("other", urlType, sourceType)}, "cors", "cors"},
		{"a bean named corsFilter", []*wiring.Candidate{cand("corsConfigurationSource", urlType, sourceType), cand("corsFilter", filterType)},
			"a bean named corsFilter", "a bean named corsFilter"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if err := security.UseVersion("7.2.0"); err != nil {
				t.Fatal(err)
			}
			ctx := &wiring.Context{Env: noProperties{}}
			if _, err := ctx.Evaluate(c.beans); err != nil {
				t.Fatal(err)
			}
			built := map[string]int{}
			factories := map[string]wiring.Factory{}
			for _, b := range c.beans {
				factories[b.Source] = func(*wiring.Container) (any, error) {
					built[b.Name]++
					return corsOrderSource(false), nil
				}
			}
			config, err := security.NewConfigurationFromContext(nil, wiring.NewContainer(ctx, factories))
			if err != nil {
				t.Fatal(err)
			}
			if built["appCors"]+built["other"]+built["corsFilter"] != 0 {
				t.Errorf("built %v: only the bean named corsConfigurationSource is looked up", built)
			}
			outcome := func(cors func(*security.CorsConfigurer)) (out string) {
				defer func() {
					if r := recover(); r != nil {
						refusal, ok := r.(*security.NotImplementedError)
						if !ok {
							panic(r)
						}
						out = refusal.Error()
					}
				}()
				h := config.HttpSecurity()
				h.AuthorizeHttpRequests(func(a *az) { a.AnyRequest().PermitAll() })
				if cors != nil {
					h.Cors(cors)
				}
				chain := h.Build()
				if got := thrown(func() { chain.FilterClassNames() }); strings.Contains(got, "(S32)") {
					return "undecided"
				}
				if hasCorsFilter(chain) {
					return "cors"
				}
				return "none"
			}
			if got := outcome(nil); !strings.Contains(got, c.plain) {
				t.Errorf("a chain that does not call cors(): want %q, got %q", c.plain, got)
			}
			if got := outcome(corsDefaults); !strings.Contains(got, c.called) {
				t.Errorf("a chain that calls cors(): want %q, got %q", c.called, got)
			}
		})
	}
}

type getOnlyEnv map[string]string

func (e getOnlyEnv) Get(key string) (string, bool) { v, ok := e[key]; return v, ok }

// TestEnvironmentMustListItsKeys: an environment that can only answer
// lookups would let a spring.security.* property the pack does not
// implement pass unseen, so it is refused by name (third review).
func TestEnvironmentMustListItsKeys(t *testing.T) {
	if err := security.UseVersion("7.2.0"); err != nil {
		t.Fatal(err)
	}
	property := "spring.security.oauth2.client.registration.google.client-id"
	_, err := security.NewConfiguration(&security.ConfigurationArgs{Env: getOnlyEnv{property: "x"}})
	if _, ok := err.(*security.NotImplementedError); !ok || !strings.Contains(err.Error(), "cannot list its keys") {
		t.Errorf("an environment without Keys: want the refusal by name, got %v", err)
	}
	_, err = security.NewConfiguration(&security.ConfigurationArgs{Env: mapEnv{property: "x"}})
	if _, ok := err.(*security.NotImplementedError); !ok || !strings.Contains(err.Error(), property) {
		t.Errorf("an environment with Keys: want the refusal of %s, got %v", property, err)
	}
}
