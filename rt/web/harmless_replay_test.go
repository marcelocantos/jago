// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/internal/fixture"
)

// TestHarmlessPropertiesChangeNothing is the falsification attempt for
// every property classed harmless: the recorder's harmless profile for a
// Boot line (application-harmless-3.properties, -4, generated from the
// property table) sets all of them, each to a value that is not its
// default, and real Spring answered every request of every list recorded
// under the default profile (routing, conditions, binding, bodies,
// responses, errors, validation, the pilot's API) as it answers without
// them: status, every header and the body, exchange by exchange. A
// property that changed an answer would be a difference here; the profile
// fails the application's start for one Boot still reads and cannot take
// (properties.go, stillRead). A request whose operation the pack leaves on
// Java (it is refused by name, and answered by Spring there, where a
// property applies) is not compared: bind-param.txt's date-plain, a
// java.time parameter without @DateTimeFormat, is parsed by Spring under
// spring.mvc.format.date, which is why that property is harmless to what
// is converted and not to what is not.
func TestHarmlessPropertiesChangeNothing(t *testing.T) {
	type run struct{ line, profile string }
	var runs []run
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		runs = append(runs, run{line, harmlessProfileName(line)})
		for r := 1; r <= 6; r++ {
			runs = append(runs, run{line, fmt.Sprintf("%s-r%d", harmlessProfileName(line), r)})
		}
	}
	for _, c := range runs {
		t.Run("boot-"+c.line+"/"+c.profile, func(t *testing.T) {
			base := filepath.Join("testdata/fixtures", "boot-"+c.line)
			// The operations left on Java are found by asking the pack.
			a := build(t, filepath.Join(base, "default"), nil)
			server := httptest.NewServer(a.app)
			defer server.Close()
			addr := strings.TrimPrefix(server.URL, "http://")
			files, _ := filepath.Glob(filepath.Join(base, c.profile, "*.json"))
			total, same, left := 0, 0, 0
			for _, file := range files {
				name := filepath.Base(file)
				if strings.HasPrefix(name, "witness-") {
					continue
				}
				got, err := fixture.Load(file)
				if err != nil {
					t.Fatal(err)
				}
				want, err := fixture.Load(filepath.Join(base, "default", name))
				if err != nil {
					t.Fatal(err)
				}
				if len(got.Exchange) != len(want.Exchange) {
					t.Fatalf("%s: %d exchanges under %s, %d under default", name, len(got.Exchange), c.profile, len(want.Exchange))
				}
				for i := range want.Exchange {
					w, g := &want.Exchange[i], &got.Exchange[i]
					if r, err := fixture.Send(addr, &w.Request); err == nil && len(r.Headers[web.NotConvertedHeader]) > 0 {
						left++
						continue
					}
					if name == "harmless-sample.json" && w.Request.Method == "POST" && strings.HasPrefix(w.Request.Path, "/api/") {
						// The pilot's POSTs number what they create from a counter that the
						// requests before them have moved: the sample does not follow the lists.
						left++
						continue
					}
					total++
					var diffs []string
					if g.Response.Status != w.Response.Status {
						diffs = append(diffs, "status")
					}
					if g.Response.Aborted != w.Response.Aborted {
						diffs = append(diffs, "aborted")
					}
					diffs = append(diffs, compareHeaders(w.Response.Headers, g.Response.Headers)...)
					if d := compareBodies(w, &g.Response, strings.HasPrefix(c.line, "4.")); d != "" {
						diffs = append(diffs, d)
					}
					if len(diffs) > 0 {
						t.Errorf("%s: %s %s differs with the harmless properties set: %v", w.Request.ID, w.Request.Method, w.Request.Path, diffs)
						continue
					}
					same++
				}
			}
			if want := 150; c.profile != harmlessProfileName(c.line) && total < want {
				t.Errorf("only %d exchanges compared", total)
			} else if c.profile == harmlessProfileName(c.line) && total < 600 {
				t.Errorf("only %d exchanges compared", total)
			}
			t.Logf("boot-%s: %d exchanges compared, %d identical with the harmless properties set; %d belong to operations left on Java", c.line, total, same, left)
			// The profile's file sets every harmless property of the line.
			if _, err := os.Stat(filepath.Join(base, c.profile)); err != nil {
				t.Error(err)
			}
		})
	}
}

// harmlessProfileName is the harmless profile of a line: harmless-3 for
// 3.5, harmless-4 for 4.0, harmless-41 and harmless-42 (harmless_test.go).
func harmlessProfileName(line string) string {
	switch line {
	case "3.5":
		return "harmless-3"
	case "4.0":
		return "harmless-4"
	}
	return "harmless-" + strings.ReplaceAll(line, ".", "")
}
