//go:build jpa_journey

// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package petclinic_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/internal/child"
)

func run(t *testing.T, dir string, env []string, code int, command string, args ...string) string {
	t.Helper()
	cmd := child.CommandContext(t.Context(), command, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		t.Fatalf("%s %v want exit %d, got %v\n%s", command, args, code, err, out)
	}
	return string(out)
}

func copyInput(t *testing.T, src, dest string) {
	t.Helper()
	data, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dest, data, 0600); err != nil {
		t.Fatal(err)
	}
}

type fault struct{ name, from, to, scenario, channel string }

// opName is the operation a selected path names: a bare path is a GET,
// "METHOD /path" a witnessed write.
func opName(path string) string {
	if strings.Contains(path, " ") {
		return path
	}
	return "GET " + path
}

// Compile a test-only runtime overlay. Neither the generator nor any
// emitted file is edited or told which defect the oracle is checking.
func variant(t *testing.T, out, dir string, f fault) string {
	file := "rt/jpa/read.go"
	if slices.Contains([]string{"field", "action", "locale", "messages", "links", "escape", "nullvalue", "linksuffix", "linkquery",
		"itersep", "nullname", "concatnull", "datefields", "evalescape", "eachorder", "linkbody",
		"sortkey", "sortsingle", "comparison", "sequence", "arithmetic", "unless"}, f.name) {
		file = "rt/jpa/view.go"
	}
	if f.name == "markup" {
		file = "rt/jpa/mvc.go"
	}
	if f.name == "pagecache" || f.name == "pageredirect" {
		file = "rt/jpa/pageview.go"
	}
	if f.name == "total" {
		file = "rt/jpa/page.go"
	}
	if strings.HasPrefix(f.name, "graph") {
		file = "rt/jpa/graph.go"
	}
	if f.name == "hexcase" {
		file = "rt/jpa/json.go"
	}
	if strings.HasPrefix(f.name, "write") {
		file = "rt/jpa/write.go"
	}
	data, err := os.ReadFile("../../" + file)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(data, []byte(f.from)) != 1 {
		t.Fatalf("lost %s fault location", f.name)
	}
	source := strings.ReplaceAll(string(data), "github.com/marcelocantos/jago/rt/", "generated/rt/")
	alt := filepath.Join(dir, f.name+".go")
	if err := os.WriteFile(alt, []byte(strings.Replace(source, f.from, f.to, 1)), 0600); err != nil {
		t.Fatal(err)
	}
	overlay := filepath.Join(dir, f.name+".json")
	config, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(out, file): alt}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(overlay, config, 0600); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, f.name+".bin")
	run(t, out, nil, 0, "go", "build", "-overlay", overlay, "-o", bin, ".")
	return bin
}

func TestStandaloneJPA(t *testing.T) {
	root := strings.TrimSpace(run(t, "", nil, 0, "scratch-root"))
	dir, err := os.MkdirTemp(root, "jago-read-")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("scratch: %s", dir)
	t.Cleanup(func() {
		if !t.Failed() {
			if err := os.RemoveAll(dir); err != nil {
				t.Error(err)
			}
		}
	})
	inputs := os.Getenv("JAGO_INPUTS")
	if inputs == "" {
		inputs = filepath.Join(root, "jago-census")
	}
	original := filepath.Join(inputs, "spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar")
	cli, oracle := filepath.Join(dir, "jago"), filepath.Join(dir, "oracle")
	run(t, "../..", nil, 0, "go", "build", "-o", cli, "./cmd/jago")
	run(t, "../..", nil, 0, "go", "build", "-o", oracle, "./oracle/cmd/jago-oracle")
	apps := []string{"roster", "catalog", "orders", "clinic", "stock"}
	legacy := os.Getenv("JAGO_LEGACY_JAR")
	if legacy != "" {
		apps = append(apps, "legacy")
	}
	for _, name := range apps {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			work := filepath.Join(dir, name)
			if err := os.Mkdir(work, 0700); err != nil {
				t.Fatal(err)
			}
			jar, paths := original, "/roster"
			blocked, why := "/unsupported", "unsupported selected query SimpleJpaQuery"
			faults := []fault{
				{"negotiation", "if read.JSONOnly {", "if false {", "sample", "http"},
				{"wrapper", "object{r.Wrapper: value}", "object{r.Wrapper+\"_wrong\": value}", "sample", "http"},
				{"order", "a[link.Sort].(string), b[link.Sort].(string)", "b[link.Sort].(string), a[link.Sort].(string)", "sample", "http"},
				{"ownerbind", "ps.SetIntArray(1, ids)", "wrong:=slices.Clone(ids); wrong[0],wrong[1]=wrong[1],wrong[0]; ps.SetIntArray(1, wrong)", "sample", "sql"},
				{"missing", "EagerBatches(keys,", "EagerBatches(keys[:0],", "singleton", "sql"},
				{"uncached", "r.cached.Store(&values)", "r.cached.Store(nil)", "sample", "sql"},
			}
			build := filepath.Join(work, "fixture")
			if err := os.Mkdir(build, 0700); err != nil {
				t.Fatal(err)
			}
			if name == "clinic" {
				paths = "/owners/{ownerId}/edit,/owners/{ownerId},/vets.html,/oups,/owners/find,/owners/new,/vets,/"
				blocked = "/owners"
				why = "view, not a response body"
				faults = []fault{
					{"errorview", "errorView := r.ErrorView", "errorView := (*View)(nil)", "clinic", "http"},
					{"errorstatus", "response.SendError(int32(r.View.Status),", "response.SendError(400,", "fault", "http"},
					{"field", "b.WriteString(part.Value)", `b.WriteString(strings.ReplaceAll(part.Value, " value=\"\"", " value=\"wrong\""))`, "new", "http"},
					{"action", "b.WriteString(part.Value)", `b.WriteString(strings.ReplaceAll(part.Value, " action=", " wrong="))`, "find", "http"},
					{"messages", "bundle[part.Value]", "bundle[part.Value]+\"!\"", "home", "http"},
					{"links", "b.WriteString(sessionURL(part.Value, suffix))", "b.WriteString(sessionURL(\"/wrong\", suffix))", "home", "http"},
					{"format", "c.SelectResponseMedia(r.media)", "web.MediaJSON", "clinic", "http"},
					{"markup", "xml.Root, rows", "xml.Root+\"wrong\", rows", "clinic", "http"},
					{"coldcache", "r.cached.Store(&values)", "r.cached.Store(nil)", "clinic", "sql"},
					{"batch", "EagerBatches(keys, link.Batch)", "EagerBatches(keys, 1)", "changed", "sql"},
					{"graphbind", "ps.SetIntArray(1, batch)", "ps.SetIntArray(1, append([]int32{batch[len(batch)-1]}, batch[:len(batch)-1]...))", "edit-changed", "sql"},
					{"graphbatch", "EagerBatches(keys, set.Batch)", "EagerBatches(keys, set.Batch+1)", "edit-changed", "sql"},
					{"graphtx", "def.SetReadOnly(true)", "def.SetReadOnly(false)", "edit", "tx"},
					{"graphmissing", `log.Printf("%s: no %s %d", g.Path, g.Graph.Model, id)`, "_ = log.Printf; g.View.render(w, c, object{g.Graph.Model: object{}}); return", "edit", "http"},
					{"grapherror", "view := g.ErrorViews[strconv.Itoa(status)]", `view := g.ErrorViews[strconv.Itoa(500)]`, "edit", "http"},
					{"escape", "b.WriteString(v.escapers[part.Escape].Replace(value))", "b.WriteString(value)", "edit-changed", "http"},
					{"nullvalue", "case nil:", `case nil: b.WriteString("null")`, "edit-changed", "http"},
					{"graphreload", "if model != nil && g.Graph.Reload {", "if false {", "owner", "sql"},
					{"graphcutover", "day >= 5 && day <= 14", "day < 0", "owner-changed", "http"},
					{"pagecache", "p.pages.put(request.number, page)", "p.pages.put(request.number+1, page)", "vets-html", "sql"},
					{"pageredirect", "number > max(total, 1)", "number > total", "vets-html-empty", "http"},
				}
			} else if name == "roster" {
				source, err := filepath.Abs("catalog/Roster.java")
				if err != nil {
					t.Fatal(err)
				}
				run(t, "", nil, 0, "catalog/build.sh", build, original, source)
				jar = filepath.Join(build, "app.jar")
			} else if name == "stock" {
				// Writes (🎯T29.4): persist, merge, dirty checking, delete,
				// deleteById and flush order meeting a unique constraint.
				run(t, "", nil, 0, "catalog/build.sh", build, original, "--stock")
				jar = filepath.Join(build, "app.jar")
				paths = "POST /items,PATCH /items/{id},PUT /items/{id},DELETE /items/{id},POST /items/{from}/copy,POST /items/{keep}/absorb/{drop}"
				blocked, why = "POST /items/{id}/restock", "unsupported instruction LDC in service body"
				faults = []fault{
					{"writeflushorder", "\tfor _, e := range c.entries {\n\t\tif e.removed", "\tfor _, e := range c.removals { c.mutate(w.Delete, func(ps *jdbc.PreparedStatement) { ps.SetInt(1, e.values[0].(int32)) }) }\n\tc.removals = nil\n\tfor _, e := range c.entries {\n\t\tif e.removed", "absorb", "tx"},
					{"writedirty", "slices.Equal(e.values, e.snapshot)", "slices.Equal(e.values[2:], e.snapshot[2:])", "rename", "sql"},
					{"writeretry", `if state == "23505" {`, "if false {", "rename", "sql"},
					{"writerollback", "\t\t\t\tw.tm.Rollback(th, status)", "\t\t\t\tw.tm.Commit(th, status)", "copy", "tx"},
					{"writestale", "if c.load(id) != nil {", "if false {", "replace", "sql"},
					{"writedeletemissing", "if e := c.find(args[s.Arg].(int32)); e != nil {", "if e := c.find(args[s.Arg].(int32)); true { if e == nil { e = &instance{values: []any{args[s.Arg].(int32)}} };", "remove", "sql"},
					{"writekey", "e.values[0] = rs.GetInt(rs.FindColumn(cols[0].SQL))", "e.values[0] = rs.GetInt(rs.FindColumn(cols[0].SQL)) + 1", "create", "http"},
				}
			} else if name == "orders" {
				run(t, "", nil, 0, "catalog/build.sh", build, original, "--orders")
				jar = filepath.Join(build, "app.jar")
				paths = "/projects,/counts,/tickets/{number},/effort/{hours},/status"
				why = "unsupported controller body"
				faults = []fault{
					{"vendor", "c.SelectResponseMedia(r.media)", "web.MediaJSON", "service", "http"},
					{"wide", "ps.SetLong(1, value)", "ps.SetLong(1, int64(int32(value)))", "wide", "sql"},
					{"bool", "ps.SetBoolean(1, value)", "ps.SetBoolean(1, !value)", "status", "sql"},
					{"path", "arg = web.PathVariable(c, &param, conv)", "arg = web.PathVariable(c, &param, conv); if p.Type==\"java.lang.Integer\" { *arg.(*int32)++ }", "lookup", "sql"},
					{"optional", "respond(w, http.StatusNotFound, nil, nil)", "respond(w, 200, nil, nil)", "lookup", "http"},
					{"typed", "scalar = rs.GetLong(index)", "scalar = int32(rs.GetLong(index))", "wide", "http"},
					{"identity", "if s.roots[id] == nil {", "if true {", "identity", "sql"},
					{"lazy", "s.load([]int32{id})", "if false { s.load([]int32{id}) }", "identity", "sql"},
					{"argument", "ids[i] = args[index].(int32)", "ids[i] = args[len(args)-1-index].(int32)", "identity", "sql"},
					{"rollback", "r.tm.Rollback(th, status)", "r.tm.Commit(th, status)", "identity", "tx"},
					{"missingrow", "respond(w, r.Service.MissingStatus, nil, nil)", "respond(w, 500, nil, nil)", "identity", "http"},
					{"outer", "def.SetReadOnly(true)", "def.SetReadOnly(false)", "identity", "tx"},
				}
			} else {
				if name == "legacy" {
					run(t, "", nil, 0, "catalog/build.sh", build, legacy, "--json")
				} else {
					run(t, "", nil, 0, "catalog/build.sh", build, original)
				}
				jar = filepath.Join(build, "app.jar")
				paths = "/albums,/album,/filter,/credits,/detached,/page,/named"

				faults = []fault{
					{"predicate", `case "derived":`, `case "derived": if args[0]!=nil{args[0]=args[0].(string)+"!"}`, "filter", "sql"},
					{"detached", "panic(lazyInitializationException{link.Role, ids[0]})", "return", "detached", "http"},
					{"charset", `respond(w, f.Status, object{`, `w.Header().Set("Content-Type", "application/json;charset=ISO-8859-1");respond(w, f.Status, object{`, "detached", "http"},
					{"declared", `case "jpql":`, `case "jpql": sql += " desc";`, "declared", "sql"},
					{"count", "if page.needsCount(len(values)) {", "if true {", "page", "sql"},
					{"total", `"totalElements": total`, `"totalElements": total+1`, "page", "http"},
					{"transaction", "def.SetReadOnly(true)", "def.SetReadOnly(false)", "library", "tx"},
				}
				if name == "legacy" {
					faults = []fault{{"generation", "if r.Hibernate6 {", "if !r.Hibernate6 {", "detached", "http"}}
				}
			}
			run(t, "", nil, 0, "../../internal/jparead/witness/run.sh", work, jar, "--spring.profiles.active=postgres")
			facts := filepath.Join(work, "mapping.json")
			out := filepath.Join(work, "candidate")
			if name == "roster" {
				run(t, "", nil, 0, cli, "jpa-read", "-witness", facts, "-paths", paths, "-out", out, jar)
			}
			refusal := run(t, "", nil, 1, cli, "jpa-read", "-witness", facts, "-paths", blocked, "-out", out, jar)
			if !strings.Contains(refusal, why) {
				t.Fatal(refusal)
			}
			if name != "roster" && name != "clinic" && name != "stock" {
				mismatch := run(t, "", nil, 1, cli, "jpa-read", "-witness", facts, "-paths", paths, "-out", out, original)
				if !strings.Contains(mismatch, "different jar") {
					t.Fatal(mismatch)
				}
			}
			brief := run(t, "", nil, 0, cli, "closure", "-brief", "-jpa-witness", facts, jar)
			t.Log(brief)
			if name != "roster" && name != "clinic" {
				raw := run(t, "", nil, 0, cli, "closure", "-jpa-witness", facts, jar)
				var results []struct {
					Operation        struct{ Path string }
					Classes, Methods []string
				}
				if json.Unmarshal([]byte(raw), &results) != nil {
					t.Fatal(raw)
				}
				for _, result := range results {
					if result.Operation.Path == "/filter" && (!slices.Contains(result.Classes, "sample/library/Album") || !slices.Contains(result.Classes, "sample/library/Artist") || !strings.Contains(strings.Join(result.Methods, " "), "Albums.findByGenreOrderByTitleDesc")) {
						t.Fatal(result)
					}
				}
			}
			for _, path := range strings.Split(paths+", "+blocked, ",") {
				path = strings.TrimSpace(path)
				found := false
				for line := range strings.Lines(brief) {
					if !strings.HasPrefix(line, opName(path)+" ") {
						continue
					}
					found = true
					if path == blocked {
						if !strings.Contains(line, why) {
							t.Fatal(line)
						}
					} else if !strings.HasSuffix(strings.TrimSpace(line), " closes") {
						t.Fatal(line)
					}
				}
				if !found {
					t.Fatalf("no closure for %s", path)
				}
			}
			good := filepath.Join(work, "read.bin")
			if name == "roster" {
				run(t, out, nil, 0, "go", "build", "-o", good, ".")
			} else {
				good = buildReads(t, work, cli, jar, facts, strings.Split(paths, ","), name == "clinic", opName(blocked))
			}
			// Keep all 25 original controls (6+11+7+1), plus the Orders
			// negotiation fault and twenty-one clinic replays. Locale is checked live.
			expected := map[string]int{"roster": 6, "orders": 12, "catalog": 7, "legacy": 1, "clinic": 21, "stock": 7}
			if len(faults) != expected[name] {
				t.Fatalf("%s: want %d controls, got %d", name, expected[name], len(faults))
			}
			bins := map[string]string{}
			for _, f := range faults {
				if bins[f.name] != "" {
					t.Fatalf("duplicate control %s", f.name)
				}
				bins[f.name] = variant(t, out, work, f)
			}
			suite := filepath.Join(work, "suite.yaml")
			if name != "roster" && name != "clinic" {
				source := "catalog"
				if name == "orders" || name == "stock" {
					source = name
				}
				copyInput(t, source+"/schema.sql", filepath.Join(work, "schema.sql"))
				copyInput(t, source+"/suite.yaml", suite)
			} else {
				file := "suite.yaml"
				if name == "clinic" {
					file = "vets.yaml"
				}
				copyInput(t, file, suite)
				for _, file := range []string{"schema.sql", "data.sql"} {
					data := run(t, "", nil, 0, "unzip", "-p", original, "BOOT-INF/classes/db/postgres/"+file)
					if err := os.WriteFile(filepath.Join(work, file), []byte(data), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}
			if name == "catalog" || name == "orders" {
				t.Run("failures", func(t *testing.T) {
					t.Parallel()
					errorJourney(t, work, jar, good, oracle, name)
				})
			}
			if name == "clinic" {
				t.Run("locale", func(t *testing.T) {
					t.Parallel()
					localeJourney(t, work, jar, out, good, oracle)
				})
				t.Run("startup", func(t *testing.T) {
					t.Parallel()
					startupJourney(t, work, out)
				})
				t.Run("bytes", func(t *testing.T) {
					t.Parallel()
					bytesJourney(t, work, jar, out, good, oracle)
				})
			}
			// One isolated database and one operation per recording group.
			// A fault replays only the operation it is designed to change.
			raw, err := os.ReadFile(suite)
			var fixture struct {
				Cases  []map[string]any `yaml:"cases"`
				Header map[string]any   `yaml:",inline"`
			}
			if err != nil || yaml.Unmarshal(raw, &fixture) != nil {
				t.Fatal("invalid fixture")
			}
			// Every declared fault must replay and be caught, not merely be
			// named by a case: a fault no group runs is a silent gap.
			// A group that -run filters out excuses its faults, nothing else.
			var mu sync.Mutex
			caught, ran, operation := map[string]bool{}, map[string]bool{}, map[string]string{}
			t.Cleanup(func() {
				for _, f := range faults {
					if !caught[f.name] && ran[operation[f.scenario]] && !t.Failed() {
						t.Errorf("fault %s never replayed", f.name)
					}
				}
			})
			groups := map[string][]map[string]any{}
			for _, scenario := range fixture.Cases {
				op := scenario["operation"].(string)
				groups[op] = append(groups[op], scenario)
				operation[scenario["name"].(string)] = op
			}
			for _, f := range faults {
				if !slices.ContainsFunc(fixture.Cases, func(s map[string]any) bool { return s["name"] == f.scenario }) {
					t.Fatalf("no case exercises %s", f.name)
				}
			}
			if len(groups) != len(strings.Split(paths, ",")) {
				t.Fatal("operation coverage mismatch", groups)
			}
			for _, path := range strings.Split(paths, ",") {
				scenarios := groups[opName(path)]
				if len(scenarios) < 2 {
					t.Fatalf("need two data sets for %s", path)
				}
				subset := fixture
				subset.Cases = scenarios
				data, err := yaml.Marshal(subset)
				if err != nil {
					t.Fatal(err)
				}
				group := strings.NewReplacer("/", "_", " ", "_", "{", "", "}", "").Replace(strings.TrimPrefix(path, "/"))
				if group == "" {
					group = "root"
				}
				suite := filepath.Join(work, group+".yaml")
				if err := os.WriteFile(suite, data, 0600); err != nil {
					t.Fatal(err)
				}
				t.Run(group, func(t *testing.T) {
					t.Parallel()
					mu.Lock()
					ran[opName(path)] = true
					mu.Unlock()
					work := filepath.Join(work, group)
					if err := os.Mkdir(work, 0700); err != nil {
						t.Fatal(err)
					}
					ref, noise := filepath.Join(work, "ref"), filepath.Join(work, "noise.json")
					env := []string{"APP_JAR=" + jar}
					t.Log(run(t, "", env, 0, oracle, "record", "--suite", suite, "--stand", "stand-jvm.yaml", "--out", ref))
					run(t, "", env, 0, oracle, "noise", "--suite", suite, "--stand", "stand-jvm.yaml", "--ref", ref, "--out", noise)
					var masks struct {
						Cases map[string]struct{ Entries []json.RawMessage }
					}
					data, err := os.ReadFile(noise)
					if err != nil || json.Unmarshal(data, &masks) != nil || len(masks.Cases) != len(scenarios) {
						t.Fatal("invalid noise evidence")
					}
					for scenario, result := range masks.Cases {
						if result.Entries == nil || len(result.Entries) > 0 {
							t.Fatalf("%s: unexpected noise %s", scenario, data)
						}
					}
					run(t, "", nil, 0, oracle, "selfcheck", "--suite", suite, "--ref", ref, "--noise", noise)
					replay := func(t *testing.T, bin string, exit int) string {
						file := filepath.Join(work, filepath.Base(bin)+".report.json")
						log := run(t, "", []string{"APP_GO=" + bin}, exit, oracle, "replay", "--suite", suite, "--stand", "stand-go.yaml", "--ref", ref, "--noise", noise, "--report", file)
						for line := range strings.Lines(log) {
							if strings.HasPrefix(line, "result:") {
								t.Log(strings.TrimSpace(line))
							}
						}
						return file
					}
					replay(t, good, 0)
					t.Logf("verified executable %s", strings.TrimSpace(run(t, "", nil, 0, good, "--jago.identity")))
					for _, f := range faults {
						if !slices.ContainsFunc(scenarios, func(s map[string]any) bool { return s["name"] == f.scenario }) {
							continue
						}
						// Replays share the immutable reference and noise file.
						// Each gets its own PostgreSQL instance, binary and report.
						t.Run(f.name, func(t *testing.T) {
							t.Parallel()
							report := replay(t, bins[f.name], 1)
							t.Logf("%s: %s", f.name, run(t, "", nil, 0, oracle, "expect", "--report", report, "--case", f.scenario, "--channel", f.channel))
							mu.Lock()
							caught[f.name] = true
							mu.Unlock()
						})
					}
				})
			}
		})
	}
}

func buildReads(t *testing.T, work, cli, jar, facts string, paths []string, clinic bool, blocked string) string {
	want, total := len(paths), len(paths)+1
	if clinic {
		total = 17
		if err := os.Symlink(jar, filepath.Join(work, "fixture", "app.jar")); err != nil {
			t.Fatal(err)
		}
	}
	t.Helper()
	manifest := filepath.Join(work, "jago.yaml")
	plan := filepath.Join(work, "plan.json")
	write := func(path, body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(manifest, `name: read
jar: fixture/app.jar
external_code: [none]
reference_configs: [{name: postgres}]
jpa_witness: mapping.json
output: candidate
go_module: generated
`)
	bad, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write(manifest, strings.Replace(string(bad), "name: postgres", "name: wrong", 1))
	if refusal := run(t, work, nil, 1, cli, "build", manifest); !strings.Contains(refusal, "profile") {
		t.Fatal(refusal)
	}
	write(manifest, string(bad))
	run(t, work, nil, 3, cli, "build", "-plan", plan, manifest)
	if _, err := os.Stat(filepath.Join(work, "candidate")); !os.IsNotExist(err) {
		t.Fatal("open question wrote output")
	}
	var p struct {
		Questions []struct{ ID, Fingerprint string }
		Identity  string `json:"build_identity"`
	}
	data, err := os.ReadFile(plan)
	if err != nil || json.Unmarshal(data, &p) != nil || len(p.Questions) != total-want {
		t.Fatalf("unexpected questions %s", data)
	}
	dec := filepath.Join(work, "decisions.yaml")
	var decisions strings.Builder
	decisions.WriteString("schema: 1\ndecisions:\n")
	for _, q := range p.Questions {
		if (!clinic && q.ID != "op:"+blocked) || !strings.HasPrefix(q.ID, "op:") || slices.ContainsFunc(paths, func(p string) bool { return "op:"+opName(p) == q.ID }) {
			t.Fatal(q)
		}
		decisions.WriteString("  - id: " + q.ID + "\n    kind: keep-on-java\n    by: test\n    reason: Unsupported operation\n    fingerprint: " + q.Fingerprint + "\n")
	}
	write(dec, decisions.String())
	t.Log(run(t, work, nil, 0, cli, "build", "-plan", plan, manifest))
	bin := filepath.Join(work, "candidate", "bin", "read")
	data, err = os.ReadFile(plan)
	if err != nil || json.Unmarshal(data, &p) != nil || p.Identity == "" || strings.TrimSpace(run(t, work, nil, 0, bin, "--jago.identity")) != p.Identity {
		t.Fatal("binary and plan identity differ")
	}
	check := func(expected int, args ...string) {
		raw := run(t, work, nil, 0, cli, append(append([]string{"try", "-json"}, args...), jar)...)
		var report struct {
			Version int
			Totals  struct {
				Count int `json:"would_convert"`
			}
			Operations []struct {
				Name     string
				Converts bool `json:"would_convert"`
			}
		}
		if json.Unmarshal([]byte(raw), &report) != nil || report.Version != 1 || report.Totals.Count != expected || len(report.Operations) != total {
			t.Fatal(raw)
		}
		for _, op := range report.Operations {
			if op.Converts != (expected > 0 && slices.ContainsFunc(paths, func(p string) bool { return opName(p) == op.Name })) {
				t.Fatal(op)
			}
		}
	}
	refusal := run(t, work, []string{"SPRING_PROFILES_ACTIVE=wrong"}, 1, bin)
	if !strings.Contains(refusal, "profile") {
		t.Fatal(refusal)
	}
	check(0)
	check(want, "-jpa-witness", facts)
	return bin
}

func TestRefuseUnsupported(t *testing.T) {
	root := strings.TrimSpace(run(t, "", nil, 0, "scratch-root"))
	dir, err := os.MkdirTemp(root, "jago-deny-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})
	jar := filepath.Join(root, "jago-census/spring-petclinic/src/target/spring-petclinic-4.0.0-SNAPSHOT.jar")
	cli := filepath.Join(dir, "jago")
	run(t, "../..", nil, 0, "go", "build", "-o", cli, "./cmd/jago")
	t.Run("CaffeineExpiry", func(t *testing.T) {
		t.Parallel()
		work := filepath.Join(dir, "expiration")
		if err := os.Mkdir(work, 0700); err != nil {
			t.Fatal(err)
		}
		run(t, "", nil, 0, "../../internal/jparead/witness/run.sh", work, jar, "--spring.profiles.active=postgres", "--spring.cache.caffeine.spec=expireAfterWrite=60s")
		why := run(t, "", nil, 1, cli, "jpa-read", "-witness", filepath.Join(work, "mapping.json"), "-paths", "/vets", "-out", filepath.Join(work, "out"), jar)
		if !strings.Contains(why, "Caffeine option expireAfterWriteNanos") {
			t.Fatal(why)
		}
	})
	// Configuration is default-deny: any key Boot binds and the read lane
	// has not classified, from arguments, the environment or Hibernate's
	// own classpath hibernate.properties, blocks every route by name.
	t.Run("Configuration", func(t *testing.T) {
		t.Parallel()
		work := filepath.Join(dir, "configuration")
		if err := os.Mkdir(work, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, "hibernate.properties"), []byte("hibernate.order_by.default_null_ordering=first\n"), 0600); err != nil {
			t.Fatal(err)
		}
		// Boot's documented spellings: environment variables with an
		// underscore for every dot and dash, SPRING_APPLICATION_JSON, a
		// profile file in the working directory, and a key under a Boot
		// namespace that no metadata declares.
		profile := "spring.web.locale=fr\nspring.jago.undeclared=1\n"
		if err := os.WriteFile(filepath.Join(work, "application-jagotest.properties"), []byte(profile), 0600); err != nil {
			t.Fatal(err)
		}
		env := []string{"SPRING_DATA_WEB_PAGEABLE_DEFAULT_PAGE_SIZE=5", "SPRING_WEB_LOCALE_RESOLVER=fixed", "SPRING_JPA_HIBERNATE_DDL_AUTO=create",
			`SPRING_APPLICATION_JSON={"spring":{"mvc":{"log-request-details":true}}}`}
		run(t, "", env, 0, "../../internal/jparead/witness/run.sh", work, jar,
			"--spring.profiles.active=postgres,jagotest", "--spring.web.locale-resolver=fixed")
		why := run(t, "", nil, 1, cli, "jpa-read", "-witness", filepath.Join(work, "mapping.json"), "-paths", "/vets", "-out", filepath.Join(work, "out"), jar)
		t.Log(why)
		for _, key := range []string{"hibernate.order_by.default_null_ordering", "spring.web.locale,", "spring.web.locale-resolver",
			"SPRING_DATA_WEB_PAGEABLE_DEFAULT_PAGE_SIZE", "SPRING_WEB_LOCALE_RESOLVER", "SPRING_JPA_HIBERNATE_DDL_AUTO", "SPRING_APPLICATION_JSON",
			"spring.mvc.log-request-details", "spring.jago.undeclared"} {
			if !strings.Contains(why, key) {
				t.Errorf("%s not refused: %s", key, why)
			}
		}
	})
	// A view over a loaded graph accepts only what SymbolicView models from
	// Thymeleaf's own parse; anything else is refused by name.
	t.Run("Templates", func(t *testing.T) {
		t.Parallel()
		original := run(t, "", nil, 0, "unzip", "-p", jar, "BOOT-INF/classes/templates/owners/ownerDetails.html")
		for name, edit := range map[string][2]string{
			"unescaped text":         {`<dd th:text="${pet.name}"></dd>`, `<dd th:utext="${pet.name}"></dd>`},
			"iteration status":       {`th:each="pet : ${owner.pets}"`, `th:each="pet, row : ${owner.pets}"`},
			"value that can be null": {`<dd th:text="${pet.type}"></dd>`, `<dd th:text="${pet.type.name}"></dd>`},
		} {
			t.Run(strings.ReplaceAll(name, " ", "-"), func(t *testing.T) {
				t.Parallel()
				work := filepath.Join(dir, "template-"+strings.ReplaceAll(name, " ", "-"))
				page := filepath.Join(work, "edit", "BOOT-INF", "classes", "templates", "owners")
				if err := os.MkdirAll(page, 0700); err != nil {
					t.Fatal(err)
				}
				if strings.Count(original, edit[0]) != 1 {
					t.Fatalf("lost template location %q", edit[0])
				}
				if err := os.WriteFile(filepath.Join(page, "ownerDetails.html"), []byte(strings.Replace(original, edit[0], edit[1], 1)), 0600); err != nil {
					t.Fatal(err)
				}
				app := filepath.Join(work, "app.jar")
				data, err := os.ReadFile(jar)
				if err != nil || os.WriteFile(app, data, 0600) != nil {
					t.Fatal("cannot copy the jar")
				}
				run(t, filepath.Join(work, "edit"), nil, 0, "zip", "-q", app, "BOOT-INF/classes/templates/owners/ownerDetails.html")
				witness := filepath.Join(work, "witness")
				if err := os.Mkdir(witness, 0700); err != nil {
					t.Fatal(err)
				}
				run(t, "", nil, 0, "../../internal/jparead/witness/run.sh", witness, app, "--spring.profiles.active=postgres")
				why := run(t, "", nil, 1, cli, "jpa-read", "-witness", filepath.Join(witness, "mapping.json"), "-paths", "/owners/{ownerId}", "-out", filepath.Join(work, "out"), app)
				if !strings.Contains(why, name) {
					t.Fatalf("%s not refused by name: %s", name, why)
				}
			})
		}
	})
	// An application Formatter for Integer would parse a page number or a
	// path variable in place of Spring's converter. The witness asks the
	// conversion service which converter it selects and refuses by name.
	t.Run("Conversion", func(t *testing.T) {
		t.Parallel()
		work := filepath.Join(dir, "conversion")
		classes := filepath.Join(work, "edit", "BOOT-INF", "classes")
		if err := os.MkdirAll(classes, 0700); err != nil {
			t.Fatal(err)
		}
		source := filepath.Join(work, "IntegerFormatter.java")
		if err := os.WriteFile(source, []byte(`package org.springframework.samples.petclinic.jagotest;
@org.springframework.stereotype.Component
public class IntegerFormatter implements org.springframework.format.Formatter<Integer> {
	public Integer parse(String text, java.util.Locale locale) { return Integer.valueOf(text.trim()); }
	public String print(Integer value, java.util.Locale locale) { return value.toString(); }
}
`), 0600); err != nil {
			t.Fatal(err)
		}
		run(t, work, nil, 0, "unzip", "-q", jar, "BOOT-INF/lib/*")
		run(t, work, nil, 0, "javac", "-proc:none", "-nowarn", "-cp", "BOOT-INF/lib/*", "-d", classes, source)
		app := filepath.Join(work, "app.jar")
		data, err := os.ReadFile(jar)
		if err != nil || os.WriteFile(app, data, 0600) != nil {
			t.Fatal("cannot copy the jar")
		}
		run(t, filepath.Join(work, "edit"), nil, 0, "zip", "-q", app, "BOOT-INF/classes/org/springframework/samples/petclinic/jagotest/IntegerFormatter.class")
		witness := filepath.Join(work, "witness")
		if err := os.Mkdir(witness, 0700); err != nil {
			t.Fatal(err)
		}
		run(t, "", nil, 0, "../../internal/jparead/witness/run.sh", witness, app, "--spring.profiles.active=postgres")
		var w struct{ Denied map[string]string }
		b, err := os.ReadFile(filepath.Join(witness, "mapping.json"))
		if err != nil || json.Unmarshal(b, &w) != nil {
			t.Fatal(err)
		}
		for path, target := range map[string]string{"/vets.html": "conversion to int through", "/owners/{ownerId}": "conversion to java.lang.Integer through",
			"/owners/{ownerId}/edit": "conversion to java.lang.Integer through"} {
			if !strings.Contains(w.Denied[path], target) || !strings.Contains(w.Denied[path], "IntegerFormatter") {
				t.Errorf("%s: expected refusal %q naming the formatter, got %q", path, target, w.Denied[path])
			}
		}
	})
	fixtures := []string{"Unsupported", "Inherited", "Mixins", "Discovered"}
	if os.Getenv("JAGO_LEGACY_JAR") != "" {
		fixtures = append(fixtures, "MixinsLegacy")
	}
	for _, file := range fixtures {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			work := filepath.Join(dir, file)
			build := filepath.Join(work, "app")
			if err := os.MkdirAll(build, 0700); err != nil {
				t.Fatal(err)
			}
			extra, err := filepath.Abs("catalog/" + strings.TrimSuffix(file, "Legacy") + ".java")
			if err != nil {
				t.Fatal(err)
			}
			if file == "MixinsLegacy" {
				libs := os.Getenv("JAGO_LEGACY_JAR")
				data, err := os.ReadFile(extra)
				if err != nil {
					t.Fatal(err)
				}
				extra = filepath.Join(work, "Mixins.java")
				if err := os.WriteFile(extra, bytes.ReplaceAll(data, []byte("JacksonMixin"), []byte("JsonMixin")), 0600); err != nil {
					t.Fatal(err)
				}
				run(t, "", nil, 0, "catalog/build.sh", build, libs, "--json", extra)
			} else {
				run(t, "", nil, 0, "catalog/build.sh", build, jar, extra)
			}
			app := filepath.Join(build, "app.jar")
			run(t, "", nil, 0, "../../internal/jparead/witness/run.sh", work, app)
			witness := filepath.Join(work, "mapping.json")
			var w struct {
				Denied map[string]string
				Routes map[string]json.RawMessage
			}
			b, err := os.ReadFile(witness)
			if err != nil || json.Unmarshal(b, &w) != nil {
				t.Fatal(err)
			}
			if file == "Discovered" {
				brief := run(t, "", nil, 0, cli, "closure", "-brief", "-jpa-witness", witness, app)
				for path, why := range map[string]string{"/trim": "InitBinder", "/parent": "ModelAttribute", "/interface": "ExceptionHandler", "/hidden": "JsonIgnoreProperties", "/sparse": "JsonInclude", "/ordered": "JsonPropertyOrder", "/overridden": "ConfigOverride"} {
					if w.Routes[path] != nil || !strings.Contains(w.Denied[path], why) || !strings.Contains(brief, "GET "+path+" ") {
						t.Log(brief)
						t.Errorf("%s: expected %s, got %q", path, why, w.Denied[path])
					}
				}
				if w.Routes["/albums"] == nil {
					t.Error(w.Denied)
				}
				t.Run("callbacks", func(t *testing.T) {
					t.Parallel()
					oracle := filepath.Join(work, "oracle")
					run(t, "../..", nil, 0, "go", "build", "-o", oracle, "./oracle/cmd/jago-oracle")
					suite, ref := filepath.Join(work, "discovered.yaml"), filepath.Join(work, "callbacks")
					copyInput(t, "catalog/discovered.yaml", suite)
					copyInput(t, "catalog/schema.sql", filepath.Join(work, "schema.sql"))
					run(t, "", []string{"APP_JAR=" + app}, 0, oracle, "record", "--stand", "stand-jvm.yaml", "--suite", suite, "--out", ref)
					for _, scenario := range []string{"trimmed", "model", "handler"} {
						var observed struct {
							HTTP []struct {
								Status  int
								Headers map[string]string
								Body    struct{ Value any }
							}
						}
						b, err := os.ReadFile(filepath.Join(ref, "cases", scenario+".json"))
						if err != nil || json.Unmarshal(b, &observed) != nil || len(observed.HTTP) == 0 {
							t.Fatal("invalid callback evidence", scenario)
						}
						first := observed.HTTP[0]
						switch scenario {
						case "trimmed":
							rows, _ := first.Body.Value.([]any)
							if len(rows) != 2 || len(observed.HTTP) != 2 || observed.HTTP[1].Status != 400 {
								t.Fatal("trim binder did not run")
							}
						case "model":
							if first.Headers["X-Model"] != "parent" {
								t.Fatal("inherited model method did not run")
							}
						case "handler":
							if first.Status != 226 {
								t.Fatal("default interface exception handler did not run")
							}
						}
					}
				})
				variant := filepath.Join(work, "config")
				if err := os.Mkdir(variant, 0700); err != nil {
					t.Fatal(err)
				}
				bad := []string{"spring.jpa.properties.hibernate.order_by.default_null_ordering=last", "spring.jpa.properties.hibernate.use_sql_comments=true", "spring.datasource.hikari.transaction-isolation=TRANSACTION_SERIALIZABLE", "spring.datasource.hikari.connection-init-sql=SELECT 1", "spring.datasource.hikari.auto-commit=false", "spring.mvc.problemdetails.enabled=true", "server.compression.enabled=true"}
				args := []string{variant, app}
				for _, prop := range bad {
					args = append(args, "--"+prop)
				}
				run(t, "", nil, 0, "../../internal/jparead/witness/run.sh", args...)
				data, err := os.ReadFile(filepath.Join(variant, "mapping.json"))
				var flagged struct{ Denied map[string]string }
				if err != nil || json.Unmarshal(data, &flagged) != nil {
					t.Fatal(err)
				}
				for _, prop := range bad {
					key, _, _ := strings.Cut(prop, "=")
					if !strings.Contains(flagged.Denied["/albums"], key) {
						t.Errorf("missing %s: %s", key, flagged.Denied["/albums"])
					}
				}
				return
			}
			if strings.HasPrefix(file, "Mixins") {
				writer := "json.write"
				if file == "MixinsLegacy" {
					writer = "generator"
					if !strings.Contains(w.Denied["/unconstrained"], "application/yaml") {
						t.Error(w.Denied)
					}
				}
				for option, reason := range map[string]string{"mapper.use-static-typing": "USE_STATIC_TYPING", writer + ".write-numbers-as-strings": "WRITE_NUMBERS_AS_STRINGS"} {
					t.Run(option, func(t *testing.T) {
						t.Parallel()
						variant := filepath.Join(work, option)
						if err := os.Mkdir(variant, 0700); err != nil {
							t.Fatal(err)
						}
						run(t, "", nil, 0, "../../internal/jparead/witness/run.sh", variant, app, "--spring.jackson."+option+"=true")
						data, err := os.ReadFile(filepath.Join(variant, "mapping.json"))
						var rejected struct{ Denied map[string]string }
						if err != nil || json.Unmarshal(data, &rejected) != nil || !strings.Contains(rejected.Denied["/albums"], reason) {
							t.Errorf("expected %s, got %s", reason, rejected.Denied["/albums"])
						}
					})
				}
				brief := run(t, "", nil, 0, cli, "closure", "-brief", "-jpa-witness", witness, app)
				if w.Routes["/albums"] == nil {
					t.Errorf("unaffected route blocked: %s", brief)
				}
				for path, reason := range map[string]string{"/mixin-super": "BaseMx", "/page": "Page"} {
					if w.Routes[path] != nil || !strings.Contains(w.Denied[path], reason) {
						t.Errorf("%s must name %s: %s", path, reason, brief)
						continue
					}
					refusal := run(t, "", nil, 1, cli, "jpa-read", "-witness", witness, "-paths", path, "-out", filepath.Join(work, "out"), app)
					if !strings.Contains(refusal, reason) {
						t.Error(refusal)
					}
				}
				return
			}
			if file == "Inherited" {
				for path, why := range map[string]string{"/write": "read-only REQUIRED", "/advised": "Cacheable", "/transformed": "unsupported service body", "/reversed": "unsupported controller body"} {
					if !strings.Contains(w.Denied[path], why) {
						t.Errorf("%s want %s got %q", path, why, w.Denied[path])
					}
				}
				if !strings.Contains(w.Denied["/page"], "CustomPage") {
					t.Error(w.Denied)
				}
				if !strings.Contains(w.Denied["/disjunction"], "JPQL requires scalar equality") || !strings.Contains(w.Denied["/native"], "NativeJpaQuery") {
					t.Fatal(w.Denied)
				}
				if w.Denied["/inherited"] == "" || w.Routes["/albums"] == nil || w.Routes["/other"] == nil {
					t.Fatal(w.Denied)
				}
				refusal := run(t, "", nil, 1, cli, "jpa-read", "-witness", witness, "-paths", "/other", "-out", filepath.Join(work, "out"), app)
				if !strings.Contains(refusal, "does not close") {
					t.Fatal(refusal)
				}
				return
			}
			brief := run(t, "", nil, 0, cli, "closure", "-brief", "-jpa-witness", witness, app)
			for path, want := range map[string]string{
				"/listener": "EntityListeners", "/life": "PostLoad", "/inclusion": "JsonInclude", "/converted": "converter", "/transform": "ColumnTransformer", "/scoped": "Filter", "/novel": "Unknown", "/graph": "EntityGraph", "/locked": "Lock", "/cached": "Cacheable",
			} {
				if !strings.Contains(w.Denied[path], want) {
					t.Errorf("%s want %s, denial %q", path, want, w.Denied[path])
				}
				for line := range strings.Lines(brief) {
					if strings.HasPrefix(line, "GET "+path+" ") && strings.Contains(line, " closes") {
						t.Error(line)
					}
				}
			}
		})
	}
}

// Cookie values are intentionally random. Compare each live response with
// the JVM after asserting the cookie format, the exact ID in rewritten URLs,
// and that returning and independent clients receive no replacement cookie.
func localeJourney(t *testing.T, work, jar, out, good, oracle string) {
	t.Helper()
	suite := filepath.Join(work, "locale.yaml")
	copyInput(t, "locale.yaml", suite)
	type response struct{ media, language, body string }
	type journey map[string][4]response
	record := func(name, stand, key, app string) journey {
		dir := filepath.Join(work, name)
		run(t, "", []string{key + "=" + app}, 0, oracle, "record", "--suite", suite, "--stand", "stand-"+stand+".yaml", "--out", dir)
		// Boot's JSON error time is generated during the request. Verify
		// its precise representation and request window on both stands.
		data, err := os.ReadFile(filepath.Join(dir, "cases", "error-json.json"))
		var failure struct {
			HTTP []struct {
				Status         int
				Headers        map[string]string
				Sent, Received time.Time
				Body           struct{ Value map[string]any }
			}
		}
		if err != nil || json.Unmarshal(data, &failure) != nil || len(failure.HTTP) != 2 {
			t.Fatal("invalid error recording")
		}
		for _, r := range failure.HTTP {
			v := r.Body.Value
			stamp, _ := v["timestamp"].(string)
			when, err := time.Parse("2006-01-02T15:04:05.000Z", stamp)
			if err != nil || when.Before(r.Sent.Truncate(time.Millisecond)) || when.After(r.Received) ||
				r.Status != 500 || r.Headers["Content-Type"] != "application/json" || len(v) != 4 ||
				v["status"] != float64(500) || v["error"] != "Internal Server Error" || v["path"] != "/oups" {
				t.Fatalf("%s: unexpected error JSON %v", name, r)
			}
		}
		result := journey{}
		for _, scenario := range []string{"locale", "translated", "translated-edit", "translated-owner", "translated-vets", "translated-odd", "translated-tags", "translated-legacy"} {
			data, err := os.ReadFile(filepath.Join(dir, "cases", scenario+".json"))
			var rec struct {
				HTTP []struct {
					Status  int
					Headers map[string]string
					Body    struct{ Value any }
				}
			}
			if err != nil || json.Unmarshal(data, &rec) != nil || len(rec.HTTP) != 4 {
				t.Fatal("invalid locale recording")
			}
			var steps [4]response
			for i, r := range rec.HTTP {
				cookie := r.Headers["Set-Cookie"]
				body, err := json.Marshal(r.Body.Value)
				if err != nil || r.Status != 200 {
					t.Fatal("locale response failed")
				}
				if i == 0 {
					id := regexp.MustCompile("^JSESSIONID=([A-F0-9]{32}); Path=/; HttpOnly$").FindStringSubmatch(cookie)
					if id == nil {
						t.Fatal("wrong session cookie format")
					}
					if strings.HasPrefix(scenario, "translated") {
						if !bytes.Contains(body, []byte(";jsessionid="+id[1])) {
							t.Fatal("no rewritten link for session")
						}
						body = bytes.ReplaceAll(body, []byte(";jsessionid="+id[1]), []byte(";jsessionid=ID"))
					}
				} else if cookie != "" || bytes.Contains(body, []byte(";jsessionid=")) {
					t.Fatal("unexpected session issuance")
				}
				steps[i] = response{r.Headers["Content-Type"], r.Headers["Content-Language"], string(body)}
			}
			result[scenario] = steps
		}
		// A redirect that creates a session carries its id before the
		// query, as encodeRedirectURL writes it; without one it has none.
		data, err = os.ReadFile(filepath.Join(dir, "cases", "redirect-vets.json"))
		var redirect struct {
			HTTP []struct {
				Status  int
				Headers map[string]string
			}
		}
		if err != nil || json.Unmarshal(data, &redirect) != nil || len(redirect.HTTP) != 2 {
			t.Fatal("invalid redirect recording")
		}
		var steps [4]response
		for i, r := range redirect.HTTP {
			location := r.Headers["Location"]
			if id := regexp.MustCompile("^JSESSIONID=([A-F0-9]{32}); Path=/; HttpOnly$").FindStringSubmatch(r.Headers["Set-Cookie"]); i == 0 && id != nil {
				location = strings.ReplaceAll(location, ";jsessionid="+id[1], ";jsessionid=ID")
			} else if i == 0 || r.Headers["Set-Cookie"] != "" {
				t.Fatal("unexpected redirect session")
			}
			steps[i] = response{location, r.Headers["Content-Language"], strconv.Itoa(r.Status)}
		}
		result["redirect-vets"] = steps
		return result
	}
	want := record("jvm-session", "jvm", "APP_JAR", jar)
	if r := want["redirect-vets"]; r[0].media != "/vets.html;jsessionid=ID?page=1" || r[1].media != "/vets.html?page=1" || r[0].body != "302" {
		t.Fatalf("JVM redirect changed: %v", r)
	}
	for _, scenario := range []string{"translated", "translated-edit", "translated-owner", "translated-vets"} {
		translated := want[scenario]
		if translated[0].language != "de" || translated[1].language != "de" || translated[2].language != "en" || translated[3].language != "en" || translated[1].body == translated[2].body {
			t.Fatalf("JVM did not translate, retain and reset %s", scenario)
		}
	}
	// Spring's parseLocale and the JDK's toLanguageTag on odd values.
	if odd := want["translated-odd"]; odd[0].language != "und-DE" || odd[1].language != "zh-x-lvariant-TW" || odd[2].language != "und" || odd[3].language != "und" {
		t.Fatalf("JVM locale tags changed: %v", odd)
	}
	// Extensions, private use, an lvariant sequence, legacy tags, a
	// repeated singleton and a compatibility variant are kept or mapped,
	// not dropped (rt/jpa/testdata/locale/corpus.tsv has the rest).
	if tags := want["translated-tags"]; tags[0].language != "de-CH-u-ca-buddhist-nu-thai" || tags[1].language != tags[0].language ||
		tags[2].language != "en-x-foo" || tags[3].language != "de-DE-POSIX" || tags[1].body != want["translated"][1].body {
		t.Fatalf("JVM extension tags changed: %v", tags)
	}
	if tags := want["translated-legacy"]; tags[0].language != "tlh" || tags[1].language != "en-x-i-default" ||
		tags[2].language != "en-a-bb" || tags[3].language != "ja-JP-u-ca-japanese-x-lvariant-JP" {
		t.Fatalf("JVM legacy tags changed: %v", tags)
	}
	translated := want["translated"]
	if !maps.Equal(record("go-session", "go", "APP_GO", good), want) {
		t.Fatal("session responses differ from JVM")
	}
	f := fault{name: "locale", from: ".(string); ok {", to: ".(string); ok && session.IsNew() {"}
	wrong := record("lost-session", "go", "APP_GO", variant(t, out, work, f))
	if wrong["translated"][1].language != "en" || wrong["translated"][1].body == translated[1].body {
		t.Fatal("lost locale escaped comparison")
	}
	t.Log("locale fault caught on returning client")
	// Links that embed loaded values carry the new session's id too.
	f = fault{name: "linksuffix", from: "b.WriteString(sessionURL(v.address(part, model, r), suffix))", to: "b.WriteString(v.address(part, model, r))"}
	if record("lost-suffix", "go", "APP_GO", variant(t, out, work, f))["translated-owner"][0] == want["translated-owner"][0] {
		t.Fatal("a value link without its session id escaped comparison")
	}
	t.Log("link suffix fault caught on the owner page")
	// The session id goes before a link's or redirect's query.
	f = fault{name: "linkquery", from: "return path + suffix + anchor + query", to: "return path + anchor + query + suffix"}
	if wrong := record("query-suffix", "go", "APP_GO", variant(t, out, work, f)); wrong["translated-vets"][0] == want["translated-vets"][0] || wrong["redirect-vets"][0] == want["redirect-vets"][0] {
		t.Fatal("a session id after the query escaped comparison")
	}
	t.Log("session id placement fault caught on the vets page and its redirect")
}

// A view over a loaded graph is verified when the binary starts: it must
// reproduce every sample the witness rendered through the app's own
// engine. Each fault in how the runtime evaluates or writes such a view
// must make the binary refuse to start, before any database or listener.
func startupJourney(t *testing.T, work, out string) {
	env := []string{"HTTP_ADDR=127.0.0.1:0", "JDBC_URL=jdbc:postgresql://127.0.0.1:1/none", "DB_USER=none", "DB_PASSWORD=none"}
	for _, f := range []fault{
		{name: "itersep", from: "b.WriteString(part.Sep)", to: "_ = part.Sep"},
		{name: "nullname", from: "if name := eval(e.Args[1], model); name != nil {", to: "if name := eval(e.Args[1], model); true {"},
		{name: "concatnull", from: `return "null"`, to: `return ""`},
		{name: "datefields", from: `"MM", iso[5:7], "dd", iso[8:10]`, to: `"MM", iso[8:10], "dd", iso[5:7]`},
		{name: "evalescape", from: "b.WriteString(v.escapers[escape].Replace(value))", to: "b.WriteString(value)"},
		{name: "eachorder", from: "scope[part.Value] = element", to: "scope[part.Value] = elements(eval(part.Expr, model))[0]; _ = element"},
		{name: "linkbody", from: "v.write(&b, part.Body, model, r)", to: "v.write(&b, part.Body[:1], model, r)"},
		// The page view (/vets.html).
		{name: "sortkey", from: "java.StringCompareTo(a[e.Value].(string), b[e.Value].(string))", to: "java.StringCompareTo(b[e.Value].(string), a[e.Value].(string))"},
		{name: "sortsingle", from: "if len(list) > 1 {", to: "if len(list) > 0 {"},
		{name: "comparison", from: "return a > b", to: "return a >= b"},
		{name: "sequence", from: "i*step <= to*step", to: "i*step < to*step"},
		{name: "arithmetic", from: "return intValue(eval(e.Args[0], model)) - intValue(eval(e.Args[1], model))", to: "return intValue(eval(e.Args[0], model)) + intValue(eval(e.Args[1], model))"},
		{name: "unless", from: "if eval(part.Expr, model).(bool) != (part.Value == \"unless\") {", to: "if eval(part.Expr, model).(bool) {"},
	} {
		refusal := run(t, "", env, 1, variant(t, out, work, f))
		if !strings.Contains(refusal, "differs from witnessed sample") {
			t.Fatalf("%s: %s", f.name, refusal)
		}
	}
	t.Log("thirteen view evaluation faults refused at startup")
}

func errorJourney(t *testing.T, work, jar, good, oracle, name string) {
	suite := filepath.Join(work, "errors.yaml")
	copyInput(t, name+"/errors.yaml", suite)
	for _, stand := range []string{"jvm", "go"} {
		dir := filepath.Join(work, "errors-"+stand)
		run(t, "", []string{"APP_JAR=" + jar, "APP_GO=" + good}, 0, oracle, "record", "--suite", suite, "--stand", "stand-"+stand+".yaml", "--out", dir)
		if name == "orders" {
			data, err := os.ReadFile(filepath.Join(dir, "cases", "html.json"))
			var rec struct {
				HTTP []struct {
					Status         int
					Headers        map[string]string
					Sent, Received time.Time
					Body           struct{ Value string }
				}
			}
			if err != nil || json.Unmarshal(data, &rec) != nil || len(rec.HTTP) != 2 {
				t.Fatalf("%s invalid HTML error recording", stand)
			}
			for i, r := range rec.HTTP {
				before, rest, found := strings.Cut(r.Body.Value, "<div id='created'>")
				stamp, after, _ := strings.Cut(rest, "</div>")
				when, err := time.ParseInLocation("Mon Jan 02 15:04:05 MST 2006", stamp, time.Local)
				want := []string{"Not Acceptable, status=406", "Bad Request, status=400"}[i]
				if !found || err != nil || stamp != when.In(time.Local).Format("Mon Jan 02 15:04:05 MST 2006") || when.Before(r.Sent.Truncate(time.Second)) || when.After(r.Received) ||
					r.Headers["Content-Type"] != "text/html;charset=UTF-8" ||
					before != "<html><body><h1>Whitelabel Error Page</h1><p>This application has no explicit mapping for /error, so you are seeing this as a fallback.</p>" ||
					after != "<div>There was an unexpected error (type="+want+").</div></body></html>" {
					t.Errorf("%s: unexpected error time or page %v", stand, r)
				}
			}
			continue
		}
		for scenario, path := range map[string]string{"invalid-page": "/page", "missing-row": "/credits"} {
			data, err := os.ReadFile(filepath.Join(dir, "cases", scenario+".json"))
			var rec struct {
				HTTP []struct {
					Status         int
					Sent, Received time.Time
					Headers        map[string]string
					Body           struct{ Value map[string]any }
				}
			}
			if err != nil || json.Unmarshal(data, &rec) != nil || len(rec.HTTP) == 0 {
				t.Fatalf("%s %s invalid recording: %v", stand, scenario, err)
			}
			for _, r := range rec.HTTP {
				v := r.Body.Value
				stamp, _ := v["timestamp"].(string)
				when, err := time.Parse("2006-01-02T15:04:05.000Z", stamp)
				if err != nil || when.Before(r.Sent.Truncate(time.Millisecond)) || when.After(r.Received) || r.Status != 500 || r.Headers["Content-Type"] != "application/json" || len(v) != 4 || v["status"] != float64(500) || v["error"] != "Internal Server Error" || v["path"] != path {
					t.Errorf("%s %s: unexpected error body %v", stand, scenario, r)
				}
			}
		}
	}
}

// The oracle compares JSON bodies as values, so it cannot see the bytes
// Jackson chose: whitespace, a trailing newline, or which characters it
// escaped. The recording keeps a SHA-256 of each body's bytes. Record the
// escape-heavy case on both stands and require the same bytes for every
// JSON answer, then show a body one byte longer is caught.
func bytesJourney(t *testing.T, work, jar, out, good, oracle string) {
	raw, err := os.ReadFile(filepath.Join(work, "suite.yaml"))
	var fixture struct {
		Cases  []map[string]any `yaml:"cases"`
		Header map[string]any   `yaml:",inline"`
	}
	if err != nil || yaml.Unmarshal(raw, &fixture) != nil {
		t.Fatal("invalid fixture")
	}
	fixture.Cases = slices.DeleteFunc(fixture.Cases, func(c map[string]any) bool { return c["name"] != "json-bytes" })
	data, err := yaml.Marshal(fixture)
	suite := filepath.Join(work, "bytes.yaml")
	if err != nil || len(fixture.Cases) != 1 || os.WriteFile(suite, data, 0600) != nil {
		t.Fatal("no json-bytes case")
	}
	digests := func(name, stand, key, app string) []string {
		dir := filepath.Join(work, name)
		run(t, "", []string{key + "=" + app}, 0, oracle, "record", "--suite", suite, "--stand", "stand-"+stand+".yaml", "--out", dir)
		data, err := os.ReadFile(filepath.Join(dir, "cases", "json-bytes.json"))
		var rec struct {
			HTTP []struct {
				Status     int
				Headers    map[string]string
				BodySHA256 string
			}
		}
		if err != nil || json.Unmarshal(data, &rec) != nil || len(rec.HTTP) == 0 {
			t.Fatalf("%s: invalid recording", name)
		}
		var result []string
		for _, r := range rec.HTTP {
			if r.Status != 200 || !strings.Contains(r.Headers["Content-Type"], "json") || r.BodySHA256 == "" {
				t.Fatalf("%s: not a JSON answer with a body %v", name, r)
			}
			result = append(result, r.Headers["Content-Length"]+" "+r.BodySHA256)
		}
		return result
	}
	want := digests("bytes-jvm", "jvm", "APP_JAR", jar)
	if got := digests("bytes-go", "go", "APP_GO", good); !slices.Equal(got, want) {
		t.Fatalf("JSON body bytes differ: JVM %v, Go %v", want, got)
	}
	f := fault{name: "newline", from: "body := js.appendValue(nil, result)", to: "body := append(js.appendValue(nil, result), '\\n')"}
	if got := digests("bytes-newline", "go", "APP_GO", variant(t, out, work, f)); slices.Equal(got, want) {
		t.Fatal("a trailing newline escaped the bytes check")
	}
	// Same length and the same JSON value: only the bytes differ.
	f = fault{name: "hexcase", from: "b = append(b, to...)", to: "for _, c := range []byte(to) {\n\t\t\t\t\tif c >= 'A' && c <= 'F' {\n\t\t\t\t\t\tc += 'a' - 'A'\n\t\t\t\t\t}\n\t\t\t\t\tb = append(b, c)\n\t\t\t\t}"}
	if got := digests("bytes-hexcase", "go", "APP_GO", variant(t, out, work, f)); slices.Equal(got, want) {
		t.Fatal("lower-case escape digits escaped the bytes check")
	}
	t.Logf("JSON bodies %v match byte for byte; newline and hexcase faults caught", want)
}
