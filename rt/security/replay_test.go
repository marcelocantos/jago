// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"bytes"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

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

func replay(t *testing.T, boot, major, name string, container *sectest.Container) (compared, containerLevel int) {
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
	got, err := sectest.Run(server.Listener.Addr().String(), requests)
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

func TestReplayBoot35(t *testing.T) {
	only := os.Getenv("JAGO_SECURITY_CONFIG")
	names := make([]string, 0, len(configurations))
	for name := range configurations {
		names = append(names, name)
	}
	sort.Strings(names)
	total, containerTotal := 0, 0
	for _, name := range names {
		if only != "" && only != name {
			continue
		}
		t.Run(name, func(t *testing.T) {
			container, err := buildConfiguration(name, security.Generation6)
			if err != nil {
				t.Fatal(err)
			}
			compared, containerLevel := replay(t, "3.5", "3", name, container)
			t.Logf("%s: %d exchanges compared, %d answered by the servlet container itself", name, compared, containerLevel)
			total += compared
			containerTotal += containerLevel
		})
	}
	t.Logf("boot-3.5: %d exchanges compared with Spring's, %d answered by the servlet container itself", total, containerTotal)
}

// TestEveryFixtureIsReplayed fails when a recorded configuration has
// no hand-built counterpart here: a fixture nobody replays is not
// evidence.
func TestEveryFixtureIsReplayed(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("testdata", "fixtures", "boot-3.5", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		name := strings.TrimSuffix(filepath.Base(p), ".json")
		_, replayed := configurations[name]
		_, refused := refusedConfigurations[name]
		if !replayed && !refused {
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
		config, err := security.NewConfiguration(&security.ConfigurationArgs{Generation: security.Generation6, UserDetailsService: users()})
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
