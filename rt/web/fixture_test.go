// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"bytes"
	stdjson "encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	jsonrecorder "github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/internal/fixture"
	"github.com/marcelocantos/jago/rt/web/webtest"
	"github.com/marcelocantos/jago/rt/web/webtest/recorder"
)

// The fixtures under testdata/fixtures are exchanges recorded from the
// recorder application on real Spring Boot (README.md). For each
// recorded profile the tests build the application's Go side from the
// witness dumps recorded with it, the way generated code does, and
// replay every exchange.

// properties reads the recorder's configuration for a profile.
func properties(t *testing.T, profile string) func(string) (string, bool) {
	props := map[string]string{}
	files := []string{"application.properties"}
	if profile != "default" {
		files = append(files, "application-"+profile+".properties")
	}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join("testdata/recorder/src/main/resources", name))
		if os.IsNotExist(err) && name != "application.properties" {
			// A profile that only selects beans has no properties file.
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(k, "#") {
				props[k] = v
			}
		}
	}
	return func(key string) (string, bool) {
		v, ok := props[key]
		return v, ok
	}
}

type application struct {
	app   *web.App
	world *webtest.World
}

// build wires the recorder application for one fixture directory.
func build(t *testing.T, dir string, adjust func(cfg *web.Config)) *application {
	t.Helper()
	jdk := jsontest.JDK()
	acc := jsonrecorder.Accessors()
	dump, err := witness.Load(filepath.Join(dir, "witness-json.json"))
	if err != nil {
		t.Fatal(err)
	}
	built, err := witness.Build(dump, jdk, acc)
	if err != nil {
		t.Fatal(err)
	}
	mapper, err := json.NewMapper(built.Config)
	if err != nil {
		t.Fatal(err)
	}
	vdump, err := web.LoadValidationDump(filepath.Join(dir, "witness-validation.json"))
	if err != nil {
		t.Fatal(err)
	}
	getter := func(class, property string) func(bean any) any {
		bean := acc.Beans[class]
		if bean == nil {
			return nil
		}
		goType := bean.GoType
		if goType.Kind() == reflect.Pointer {
			goType = goType.Elem()
		}
		field, ok := goType.FieldByName(strings.ToUpper(property[:1]) + property[1:])
		if !ok {
			return nil
		}
		return func(b any) any { return reflect.ValueOf(b).Elem().FieldByIndex(field.Index).Interface() }
	}
	vargs := &web.ValidatorArgs{JDK: jdk, Getter: getter, Custom: recorder.CustomValidators}
	validators, err := web.BuildValidators(vdump, vargs)
	if err != nil {
		t.Fatal(err)
	}
	mvc, err := web.LoadMVCDump(filepath.Join(dir, "witness-mvc.json"))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := web.ConfigFromProperties(properties(t, filepath.Base(dir)))
	if err != nil {
		t.Fatal(err)
	}
	cfg.JSON, cfg.Java, cfg.ResponseStatus = mapper, recorder.Java(), recorder.ResponseStatus
	world := &webtest.World{
		JDK:        jdk,
		Type:       func(java string) *json.Type { return built.Types[java] },
		Validators: validators, ValidatorArgs: vargs,
		Enums: map[string]map[string]any{},
		Arrays: map[string]func([]any) any{
			"java.lang.String": func(elems []any) any {
				out := make([]string, len(elems))
				for i, e := range elems {
					out[i] = e.(string)
				}
				return out
			},
			"int": func(elems []any) any {
				out := make([]int32, len(elems))
				for i, e := range elems {
					out[i] = e.(int32)
				}
				return out
			},
		},
		Methods: recorder.Methods(), Handlers: recorder.Handlers(), InstanceOf: recorder.InstanceOf,
	}
	for class, e := range acc.Enums {
		world.Enums[class] = e.Constants
	}
	cfg.Advice = world.Advice(mvc)
	if adjust != nil {
		adjust(cfg)
	}
	app, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	world.Register(app, mvc)
	return &application{app: app, world: world}
}

func fixtureDirs(t *testing.T) []string {
	dirs, err := filepath.Glob("testdata/fixtures/boot-*/*")
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no fixtures: %v", err)
	}
	sort.Strings(dirs)
	return dirs
}

// The response headers that describe the transfer rather than the answer.
var transfer = map[string]bool{"Content-Length": true, "Transfer-Encoding": true}

// Spring builds these header values from hash sets: their order varies
// from run to run of the same application.
var unordered = map[string]bool{"Allow": true, "Accept": true, "Accept-Patch": true}

func tokens(values []string) string {
	var out []string
	for _, v := range values {
		for _, tok := range strings.Split(v, ",") {
			out = append(out, strings.TrimSpace(tok))
		}
	}
	sort.Strings(out)
	return strings.Join(out, ",")
}

func compareHeaders(want, got map[string][]string) []string {
	var diffs []string
	names := map[string]bool{}
	for k := range want {
		names[k] = true
	}
	for k := range got {
		names[k] = true
	}
	for _, k := range fixture.SortedKeys(names) {
		if transfer[k] {
			continue
		}
		w, g := want[k], got[k]
		if unordered[k] {
			if tokens(w) != tokens(g) || (w == nil) != (g == nil) {
				diffs = append(diffs, fmt.Sprintf("header %s: want %q, got %q", k, w, g))
			}
			continue
		}
		if !reflect.DeepEqual(w, g) {
			diffs = append(diffs, fmt.Sprintf("header %s: want %q, got %q", k, w, g))
		}
	}
	return diffs
}

var (
	whitelabelDate = regexp.MustCompile(`<div id='created'>[^<]*</div>`)
	isoTimestamp   = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}\+00:00$`)
)

// Spring lists the producible media types of a 406 from a hash map of
// mappings: the order varies between runs.
var representations = regexp.MustCompile(`Acceptable representations: \[[^\]]*\]`)

// The unmet params conditions of a 400 come from the same hash map, and
// a String[] prints with its identity hash.
var (
	conditions = regexp.MustCompile(`Parameter conditions (.*) not met for actual`)
	// The violations of a ConstraintViolationException come from a hash set.
	violations = regexp.MustCompile(`\w+\.\w+: [^,"]+(?:, \w+\.\w+: [^,"]+)+`)
	arrayID    = regexp.MustCompile(`\[Ljava\.lang\.String;@[0-9a-f]+`)
)

// stable removes what varies between runs of the same Spring application.
func stable(text []byte) []byte {
	text = whitelabelDate.ReplaceAll(text, []byte("<created>"))
	text = representations.ReplaceAllFunc(text, sortList)
	text = arrayID.ReplaceAll(text, []byte("[Ljava.lang.String;@<identity>"))
	text = violations.ReplaceAllFunc(text, func(m []byte) []byte {
		items := strings.Split(string(m), ", ")
		sort.Strings(items)
		return []byte(strings.Join(items, ", "))
	})
	return conditions.ReplaceAllFunc(text, func(m []byte) []byte {
		list := strings.TrimSuffix(strings.TrimPrefix(string(m), "Parameter conditions "), " not met for actual")
		// The text may sit inside a JSON string: its quotes are escaped.
		sep := " OR "
		items := strings.Split(list, sep)
		sort.Strings(items)
		return []byte("Parameter conditions " + strings.Join(items, sep) + " not met for actual")
	})
}

func sortList(text []byte) []byte {
	open, shut := bytes.IndexByte(text, '['), bytes.LastIndexByte(text, ']')
	items := strings.Split(string(text[open+1:shut]), ", ")
	sort.Strings(items)
	return []byte(string(text[:open+1]) + strings.Join(items, ", ") + "]")
}

// normalize replaces the clock's contribution to a JSON body: the
// timestamp of Boot's error attributes, in each form a mapper
// configuration gives it.
func normalize(v any, sortErrors bool) any {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			x[k] = normalize(e, sortErrors)
		}
		if ts, ok := x["timestamp"]; ok {
			if _, isError := x["status"]; isError {
				switch s := ts.(type) {
				case string:
					if isoTimestamp.MatchString(s) || len(s) == len("2026-01-02 03:04:05") {
						x["timestamp"] = "<timestamp>"
					}
				case stdjson.Number:
					x["timestamp"] = "<timestamp>"
				}
			}
		}
		// Hibernate Validator reports violations from a hash set: the
		// order of binding errors varies between runs.
		errs, ok := x["errors"].([]any)
		if !ok {
			// The pilot-shaped advice lists the same binding errors.
			errs, ok = x["schemaValidationErrors"].([]any)
		}
		if ok {
			sort.SliceStable(errs, func(i, j int) bool {
				a, _ := stdjson.Marshal(errs[i])
				b, _ := stdjson.Marshal(errs[j])
				return bytes.Compare(a, b) < 0
			})
		}
	case []any:
		for i, e := range x {
			x[i] = normalize(e, sortErrors)
		}
	}
	return v
}

func parse(body []byte) (any, bool) {
	dec := stdjson.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, false
	}
	return v, true
}

func isJSON(headers map[string][]string) bool {
	for _, ct := range headers["Content-Type"] {
		if strings.Contains(ct, "json") {
			return true
		}
	}
	return false
}

func compareBodies(e *fixture.Exchange, got *fixture.Response) string {
	want := e.Response.Body
	if isJSON(e.Response.Headers) {
		w, ok1 := parse(stable(want))
		g, ok2 := parse(stable(got.Body))
		if ok1 && ok2 {
			w, g = normalize(w, true), normalize(g, true)
			if reflect.DeepEqual(w, g) {
				// The structure agrees; the text must too, apart from the
				// clock and the order of binding errors.
				if bytes.Equal(stable(want), stable(got.Body)) || bytes.Contains(want, []byte(`"timestamp"`)) || bytes.Contains(want, []byte(`"errors"`)) ||
					bytes.Contains(want, []byte(`"schemaValidationErrors"`)) {
					return ""
				}
			}
			return fmt.Sprintf("body:\n  want %s\n  got  %s", want, got.Body)
		}
	}
	w, g := stable(want), stable(got.Body)
	if !bytes.Equal(w, g) {
		return fmt.Sprintf("body:\n  want %q\n  got  %q", want, got.Body)
	}
	return ""
}

// refused are the recorder's operations the pack declines to convert,
// with the reason it must give. Their exchanges are not compared: in a
// generated service they are proxied to Java.
var refused = map[string]string{
	"recorder.web.BindController.paramDatePlain": "a java.time parameter without @DateTimeFormat",
}

// TestFixtures replays every recorded exchange of every recorded profile.
func TestFixtures(t *testing.T) {
	for _, dir := range fixtureDirs(t) {
		profile := filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		t.Run(profile, func(t *testing.T) {
			a := build(t, dir, nil)
			for key, err := range a.world.Refused {
				if want, ok := refused[key]; !ok || !strings.Contains(err.Error(), want) {
					t.Errorf("%s is not converted: %v", key, err)
				}
			}
			server := httptest.NewServer(a.app)
			defer server.Close()
			addr := strings.TrimPrefix(server.URL, "http://")
			files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
			total, failed, skipped := 0, 0, 0
			for _, file := range files {
				if strings.HasPrefix(filepath.Base(file), "witness-") {
					continue
				}
				f, err := fixture.Load(file)
				if err != nil {
					t.Fatal(err)
				}
				for i := range f.Exchange {
					e := &f.Exchange[i]
					total++
					got, err := fixture.Send(addr, &e.Request)
					if err != nil {
						failed++
						t.Errorf("%s: %v", e.Request.ID, err)
						continue
					}
					if method := got.Headers[web.NotConvertedHeader]; len(method) > 0 {
						if _, ok := refused[webtest.Key(method[0])]; !ok {
							failed++
							t.Errorf("%s: answered as not converted (%s)", e.Request.ID, method[0])
						}
						skipped++
						continue
					}
					var diffs []string
					if got.Status != e.Response.Status {
						diffs = append(diffs, fmt.Sprintf("status: want %d, got %d", e.Response.Status, got.Status))
					}
					diffs = append(diffs, compareHeaders(e.Response.Headers, got.Headers)...)
					if d := compareBodies(e, got); d != "" {
						diffs = append(diffs, d)
					}
					if len(diffs) > 0 {
						failed++
						if failed <= 400 {
							t.Errorf("%s: %s %s %v\n  %s", e.Request.ID, e.Request.Method, e.Request.Path, e.Request.Headers, strings.Join(diffs, "\n  "))
						}
					}
				}
			}
			t.Logf("%s: %d exchanges, %d differ, %d belong to operations left on Java", profile, total, failed, skipped)
		})
	}
}
