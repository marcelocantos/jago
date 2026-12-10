// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"bytes"
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// The replay: every configuration the recorder has is built here by
// hand, in the shape the translator emits (calls to the pack's DSL),
// the committed requests are sent to it, and each response is compared
// with what real Spring Security answered.

// ignoredHeaders are framing headers the servlet container chooses;
// they are the web pack's to reproduce, not this pack's.
var ignoredHeaders = map[string]bool{"Content-Length": true, "Transfer-Encoding": true}

// limit is how many differing exchanges a configuration prints.
const limit = 8

// containerPage marks a response Tomcat itself produced before any
// filter ran (its HTML error page): a request the servlet container
// refuses, which is the web pack's to reproduce.
func containerPage(body []byte) bool {
	return bytes.HasPrefix(body, []byte("<!doctype html><html lang=\"en\"><head><title>HTTP Status"))
}

func comparableHeaders(h map[string][]string) map[string][]string {
	out := map[string][]string{}
	for k, v := range h {
		if !ignoredHeaders[k] {
			out[k] = v
		}
	}
	return out
}

func describeRequest(r *sectest.Request) string {
	var hs []string
	for _, h := range r.Headers {
		hs = append(hs, h[0]+": "+h[1])
	}
	flow := ""
	if r.Flow != "" {
		flow = " (flow " + r.Flow + ")"
	}
	return fmt.Sprintf("%s %s %s [%s]%s", r.ID, r.Method, r.Path, strings.Join(hs, "; "), flow)
}

func headerText(h map[string][]string) string {
	keys := make([]string, 0, len(h))
	for k := range h {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s=%q ", k, h[k])
	}
	return b.String()
}

func replay(t *testing.T, boot, major, name string, container *sectest.Container, db *sectest.Database) (compared, containerLevel int) {
	t.Helper()
	fixture, err := sectest.Load(filepath.Join("testdata", "fixtures", "boot-"+boot, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	list, err := sectest.ReadList(filepath.Join("testdata", "requests", name+".txt"))
	if err != nil {
		t.Fatal(err)
	}
	requests := list.For(major)
	if len(requests) != len(fixture.Exchange) {
		t.Fatalf("%s: the request list has %d requests and the fixture %d exchanges: re-record", name, len(requests), len(fixture.Exchange))
	}
	server := httptest.NewServer(container)
	defer server.Close()
	var hooks *sectest.Hooks
	if db != nil {
		hooks = db.Hooks()
	}
	got, err := sectest.RunWith(server.Listener.Addr().String(), requests, hooks)
	if err != nil {
		t.Fatal(err)
	}
	failures, webBodies := 0, 0
	for i, want := range fixture.Exchange {
		if want.Request.ID != requests[i].ID {
			t.Fatalf("%s: exchange %d is %s in the fixture and %s in the list: re-record", name, i, want.Request.ID, requests[i].ID)
		}
		if containerPage(want.Response.Body) {
			// The pack must at least not serve what Tomcat refused.
			containerLevel++
			if got[i].Response.Status < 400 {
				t.Errorf("%s\n  the servlet container refused this (%d); here it was served (%d)", describeRequest(&requests[i]), want.Response.Status, got[i].Response.Status)
			}
			continue
		}
		compared++
		var diffs []string
		if got[i].Response.Status != want.Response.Status {
			diffs = append(diffs, fmt.Sprintf("status: spring %d, go %d", want.Response.Status, got[i].Response.Status))
		}
		wh, gh := comparableHeaders(want.Response.Headers), comparableHeaders(got[i].Response.Headers)
		if requests[i].WebBody {
			webBodies++
			for _, h := range []string{"Content-Type", "Content-Language"} {
				delete(wh, h)
				delete(gh, h)
			}
			got[i].Response.Body = want.Response.Body
		}
		if !reflect.DeepEqual(wh, gh) {
			// Only the headers that differ.
			wd, gd := map[string][]string{}, map[string][]string{}
			for k, v := range wh {
				if !reflect.DeepEqual(gh[k], v) {
					wd[k] = v
				}
			}
			for k, v := range gh {
				if !reflect.DeepEqual(wh[k], v) {
					gd[k] = v
				}
			}
			diffs = append(diffs, "headers: spring "+headerText(wd)+"| go "+headerText(gd))
		}
		if !bytes.Equal(got[i].Response.Body, want.Response.Body) {
			diffs = append(diffs, fmt.Sprintf("body: spring %.160q | go %.160q", want.Response.Body, got[i].Response.Body))
		}
		if db != nil && !reflect.DeepEqual(got[i].SQL, want.SQL) {
			diffs = append(diffs, fmt.Sprintf("sql:\n    spring %+v\n    go     %+v", want.SQL, got[i].SQL))
		}
		if len(diffs) > 0 {
			failures++
			if failures <= limit {
				t.Errorf("%s\n  %s", describeRequest(&requests[i]), strings.Join(diffs, "\n  "))
			}
		}
	}
	if failures > limit {
		t.Errorf("%s: %d more differences", name, failures-limit)
	}
	if webBodies > 0 {
		t.Logf("%s: %d of them compared without the body Boot's error controller negotiates", name, webBodies)
	}
	return compared, containerLevel
}

// TestReplay replays every recorded Boot line: Spring Security 6.5
// (Boot 3.5), 7.0 (Boot 4.0) and 7.2 (Boot 4.2).
// JAGO_SECURITY_CONFIG and JAGO_SECURITY_BOOT narrow it.
func TestReplay(t *testing.T) {
	only, onlyBoot := os.Getenv("JAGO_SECURITY_CONFIG"), os.Getenv("JAGO_SECURITY_BOOT")
	names := make([]string, 0, len(configurations))
	for name := range configurations {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, line := range bootLines {
		if onlyBoot != "" && onlyBoot != line.boot {
			continue
		}
		total, containerTotal, count := 0, 0, 0
		for _, name := range names {
			if only != "" && only != name {
				continue
			}
			if _, err := os.Stat(filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".json")); err != nil {
				// A configuration this Boot line does not have (the
				// deprecated DSL under Spring Security 7).
				continue
			}
			if _, onWeb := webConfigurations[name]; onWeb {
				// Replayed on the shipping container (TestReplayOnWeb).
				continue
			}
			t.Run(line.boot+"/"+name, func(t *testing.T) {
				var db *sectest.Database
				if set := configurations[name].database; set != "" {
					ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
					defer cancel()
					var err error
					if db, err = sectest.StartDatabase(ctx, "testdata", set); err != nil {
						t.Fatal(err)
					}
					defer db.Close()
				}
				container, err := buildConfiguration(name, line, db)
				if want := corsRefused[name]; want != "" {
					// The application's chains have filters this
					// configuration cannot be shown to need (S32): refused
					// by name, and so not replayed.
					if err == nil || !strings.Contains(err.Error(), want) {
						t.Fatalf("expected the refusal %q, got %v", want, err)
					}
					t.Logf("refused as expected: %v", err)
					return
				}
				if want := boundRefused[line.boot+"/"+name]; want != "" {
					// Refused on this line's Framework (S28): the refusal
					// must name the pattern. The recorded exchanges do not
					// reach the bound, so they still hold the regex
					// semantics: replayed with the bound check off (a
					// Framework without it), and logged as such.
					if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "(S28)") {
						t.Fatalf("expected the regex-bound refusal of %s, got %v", want, err)
					}
					t.Logf("refused on Spring Framework %s as expected: %v", line.framework, err)
					unbounded := line
					unbounded.framework = "7.0.7"
					container, err = buildConfiguration(name, unbounded, db)
					t.Logf("replayed with the bound check off: regex semantics only")
				}
				if err != nil {
					t.Fatal(err)
				}
				compared, containerLevel := replay(t, line.boot, line.major, name, container, db)
				total += compared
				containerTotal += containerLevel
				count++
			})
		}
		t.Logf("boot-%s (Spring Security %s): %d configurations, %d exchanges compared with Spring's, %d answered by the servlet container itself",
			line.boot, line.security, count, total, containerTotal)
	}
}

// boundRefused are the configurations refused on a line because a
// pattern could reach Spring Framework's regex bound (S28), with the
// pattern the refusal must name.
var boundRefused = map[string]string{
	"4.2/text": `"/e/ci/{id:(?i)k}"`,
}

// corsRefused are the corsorder configurations refused by name on
// every line (S32), with what the refusal must say. In both, the
// application's only CORS source bean is not named
// corsConfigurationSource, so Spring's CorsConfigurer does not use it.
var corsRefused = map[string]string{
	// Once chain B has instantiated the bean, Spring applies cors() to
	// chain C by itself and gives it Spring MVC's CORS filter (a
	// CorsFilter on Security 6.5 and 7.0, a PreFlightRequestFilter on
	// 7.1 and 7.2); the bean definitions shown to the pack say nothing
	// of that, and the comparison with the application's chains
	// catches it.
	"co-name-iface": "security filter chain 3 (/c/**)",
	// Declared as UrlBasedCorsConfigurationSource, so every chain gets
	// cors(), whose filter comes from Spring MVC.
	"co-name-url": "cors() without a corsConfigurationSource bean",
}

// TestEveryFixtureIsReplayed fails when a recorded configuration has
// no hand-built counterpart here: a fixture nobody replays is not
// evidence.
func TestEveryFixtureIsReplayed(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "fixtures", "boot-*", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".json")
		_, replayed := configurations[name]
		_, refused := refusedConfigurations[name]
		// The pilot configurations are replayed by TestPilot, against a
		// database; review-login and pilot-form from the translator's
		// output by TestTranslatedFormReplay.
		pilot := name == "pilot" || name == "pilot-plain"
		translated := name == "review-login" || name == "pilot-form"
		if !replayed && !refused && !pilot && !translated {
			t.Errorf("fixture %s has no configuration in the replay", name)
		}
	}
}

// refusedConfigurations are recorded configurations the pack refuses
// by name instead of implementing: the fixture stays as the record of
// what Spring does, and the test holds the pack to the refusal.
var refusedConfigurations = map[string]func(w *world){
	// No SecurityFilterChain bean: Spring Boot's default chain, which
	// has formLogin.
	"default": func(w *world) {
		http := w.config.HttpSecurity()
		http.AuthorizeHttpRequests(func(auth *az) { auth.AnyRequest().Authenticated() })
		http.FormLogin(func(*security.FormLoginConfigurer) {})
		http.HttpBasic(basicDefaults)
		http.Build()
	},
}

func TestRefusedConfigurations(t *testing.T) {
	for name, build := range refusedConfigurations {
		if err := security.UseVersion("6.5.11"); err != nil {
			t.Fatal(err)
		}
		config, err := security.NewConfiguration(&security.ConfigurationArgs{UserDetailsService: users()})
		if err != nil {
			t.Fatal(err)
		}
		func() {
			defer func() {
				refusal, ok := recover().(*security.NotImplementedError)
				if !ok {
					t.Errorf("%s: built without the refusal", name)
					return
				}
				t.Logf("%s: %v", name, refusal)
			}()
			build(&world{config: config})
		}()
	}
}
