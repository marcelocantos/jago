// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"bytes"
	stdjson "encoding/json"
	"fmt"
	"net/http"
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
	boot  string
}

// build wires the recorder application for one fixture directory.
func build(t *testing.T, dir string, adjust func(cfg *web.Config)) *application {
	t.Helper()
	a, err := tryBuild(t, dir, adjust)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// tryBuild is build for a profile whose registration may be refused:
// the error is the refusal.
func tryBuild(t *testing.T, dir string, adjust func(cfg *web.Config)) (*application, error) {
	t.Helper()
	jdk := jsontest.JDK()
	acc := jsonrecorder.Accessors()
	dump, err := witness.Load(filepath.Join(dir, "witness-json.json"))
	if err != nil {
		t.Fatal(err)
	}
	built, err := witness.Build(dump, jdk, acc)
	if err != nil && strings.Contains(err.Error(), "a feature this pack has no record of") && isJackson31Line(dir) {
		// Boot 4.1 and 4.2 hold Jackson 3.1, whose nine new features
		// rt/json has no recording of: it is held to 3.0.4. Their
		// profiles here record the container (the session cookie,
		// redirects, a filter's wrappers, mapping selection), and are
		// replayed with the 4.0 profile's mapper; a JSON body that
		// differed would fail the replay.
		dump, err = witness.Load(filepath.Join("testdata/fixtures/boot-4.0", filepath.Base(dir), "witness-json.json"))
		if err != nil {
			t.Fatal(err)
		}
		built, err = witness.Build(dump, jdk, acc)
	}
	if err != nil {
		t.Fatal(err)
	}
	mapper, err := json.NewMapper(built.Config)
	if err != nil {
		return nil, err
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
	boot := strings.TrimPrefix(filepath.Base(filepath.Dir(dir)), "boot-")
	cfg, err := web.ConfigFromProperties(boot, properties(t, filepath.Base(dir)))
	if err != nil {
		return nil, err
	}
	cfg.JSON, cfg.Java, cfg.ResponseStatus = mapper, recorder.Java(), recorder.ResponseStatus
	if cfg.Converters, err = mvc.ConverterPlan(); err != nil {
		return nil, err
	}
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
	if cfg.Advice, err = world.AdviceChecked(mvc); err != nil {
		return nil, err
	}
	if adjust != nil {
		adjust(cfg)
	}
	app, err := web.New(cfg)
	if err != nil {
		return nil, err
	}
	world.Register(app, mvc)
	return &application{app: app, world: world, boot: cfg.Boot}, nil
}

func isJackson31Line(dir string) bool {
	line := filepath.Base(filepath.Dir(dir))
	return line == "boot-4.1" || line == "boot-4.2"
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

// What differs between two runs of a session cookie: the id and the
// date Expires gives (the clock plus Max-Age, checked on its own in
// TestSessionCookieExpires).
var (
	cookieID      = regexp.MustCompile(`=[0-9A-F]{32}`)
	cookieExpires = regexp.MustCompile(`Expires=[A-Z][a-z]{2}, \d\d [A-Z][a-z]{2} \d{4} \d\d:\d\d:\d\d GMT`)
)

func maskCookies(h map[string][]string) map[string][]string {
	cookies, ok := h["Set-Cookie"]
	if !ok {
		return h
	}
	out := make(map[string][]string, len(h))
	for k, v := range h {
		out[k] = v
	}
	masked := make([]string, len(cookies))
	for i, c := range cookies {
		masked[i] = cookieExpires.ReplaceAllString(cookieID.ReplaceAllString(c, "=<id>"), "Expires=<date>")
	}
	out["Set-Cookie"] = masked
	return out
}

func compareHeaders(want, got map[string][]string) []string {
	want, got = maskCookies(want), maskCookies(got)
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

var errorClock = regexp.MustCompile(`"timestamp":"\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}(?:\+00:00|Z)"`)

var (
	whitelabelDate = regexp.MustCompile(`<div id='created'>[^<]*</div>`)
	isoTimestamp   = regexp.MustCompile(`^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d\.\d{3}(\+00:00|Z)$`)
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
	// The clock inside text that is not JSON as a whole (an error body
	// appended to a committed response).
	text = errorClock.ReplaceAllFunc(text, func(m []byte) []byte {
		// The clock goes; the form stays: Jackson 2 writes +00:00, Jackson 3 Z.
		if bytes.HasSuffix(m, []byte(`Z"`)) {
			return []byte(`"timestamp":"<timestamp Z>"`)
		}
		return []byte(`"timestamp":"<timestamp +00:00>"`)
	})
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

// A JSON body is compared as text. Where a run of the same Spring
// application gives different text (the clock, lists Spring builds from
// hash sets), both sides are parsed with the order of their keys kept,
// those parts are replaced or sorted, and the canonical texts compared.

// member is one key of a JSON object, in the order written.
type member struct {
	key   string
	value any
}

type object []member

func (o object) get(key string) (any, bool) {
	for _, m := range o {
		if m.key == key {
			return m.value, true
		}
	}
	return nil, false
}

func parseValue(dec *stdjson.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch d := tok.(type) {
	case stdjson.Delim:
		switch d {
		case '{':
			o := object{}
			for dec.More() {
				k, err := dec.Token()
				if err != nil {
					return nil, err
				}
				v, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				o = append(o, member{k.(string), v})
			}
			_, err := dec.Token()
			return o, err
		case '[':
			a := []any{}
			for dec.More() {
				v, err := parseValue(dec)
				if err != nil {
					return nil, err
				}
				a = append(a, v)
			}
			_, err := dec.Token()
			return a, err
		}
	}
	return tok, nil
}

func parse(body []byte) (any, bool) {
	dec := stdjson.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	v, err := parseValue(dec)
	if err != nil || dec.More() {
		return nil, false
	}
	return v, true
}

func render(b *bytes.Buffer, v any) {
	switch x := v.(type) {
	case object:
		b.WriteByte('{')
		for i, m := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			k, _ := stdjson.Marshal(m.key)
			b.Write(k)
			b.WriteByte(':')
			render(b, m.value)
		}
		b.WriteByte('}')
	case []any:
		b.WriteByte('[')
		for i, e := range x {
			if i > 0 {
				b.WriteByte(',')
			}
			render(b, e)
		}
		b.WriteByte(']')
	case stdjson.Number:
		b.WriteString(x.String())
	default:
		t, _ := stdjson.Marshal(x)
		b.Write(t)
	}
}

func text(v any) string {
	var b bytes.Buffer
	render(&b, v)
	return b.String()
}

// normalizer replaces what varies between runs. changed is set when it
// did: only then may the texts differ byte for byte.
type normalizer struct {
	// jackson3 masks the text of Jackson's messages, which rt/json words
	// as Jackson 2 does (rt/json/testdata/jackson3-wording.txt).
	jackson3 bool
	changed  bool
}

func (n *normalizer) value(v any) any {
	switch x := v.(type) {
	case object:
		_, isError := x.get("status")
		for i := range x {
			m := &x[i]
			m.value = n.value(m.value)
			switch {
			case m.key == "timestamp" && isError:
				// The clock, in each form a mapper configuration gives it.
				switch ts := m.value.(type) {
				case string:
					if isoTimestamp.MatchString(ts) || len(ts) == len("2026-01-02 03:04:05") {
						// The clock goes; the form of an ISO timestamp stays.
						form := ""
						if strings.HasSuffix(ts, "Z") {
							form = " Z"
						} else if strings.HasSuffix(ts, "+00:00") {
							form = " +00:00"
						}
						m.value, n.changed = "<timestamp"+form+">", true
					}
				case stdjson.Number:
					m.value, n.changed = "<timestamp>", true
				}
			case m.key == "errors" || m.key == "schemaValidationErrors":
				errs, ok := m.value.([]any)
				if !ok {
					break
				}
				if m.key == "errors" && !n.jackson3 {
					// Jackson 2 writes the members of a binding error and
					// of its arguments in the order reflection lists the
					// getters, which differs between JVM runs. Jackson 3
					// sorts them.
					for i := range errs {
						errs[i] = sortMembers(errs[i])
					}
					n.changed = true
				}
				// Hibernate Validator reports violations from a hash set.
				if len(errs) > 1 {
					sort.SliceStable(errs, func(i, j int) bool { return text(errs[i]) < text(errs[j]) })
					n.changed = true
				}
			case m.key == "specific" && n.jackson3:
				m.value, n.changed = "<the innermost cause's message>", true
			}
		}
		return x
	case []any:
		for i, e := range x {
			x[i] = n.value(e)
		}
		return x
	case string:
		if n.jackson3 && strings.Contains(x, "JSON parse error: ") {
			n.changed = true
			return x[:strings.Index(x, "JSON parse error: ")] + "JSON parse error: <Jackson 3's wording>"
		}
	}
	return v
}

// sortMembers orders the members of every object in v by name.
func sortMembers(v any) any {
	switch x := v.(type) {
	case object:
		for i := range x {
			x[i].value = sortMembers(x[i].value)
		}
		sort.SliceStable(x, func(i, j int) bool { return x[i].key < x[j].key })
	case []any:
		for i := range x {
			x[i] = sortMembers(x[i])
		}
	}
	return v
}

func isJSON(headers map[string][]string) bool {
	for _, ct := range headers["Content-Type"] {
		if strings.Contains(ct, "json") {
			return true
		}
	}
	return false
}

func compareBodies(e *fixture.Exchange, got *fixture.Response, jackson3 bool) string {
	want := stable(e.Response.Body)
	have := stable(got.Body)
	if bytes.Equal(want, have) {
		return ""
	}
	if isJSON(e.Response.Headers) {
		w, ok1 := parse(want)
		g, ok2 := parse(have)
		if ok1 && ok2 {
			nw, ng := &normalizer{jackson3: jackson3}, &normalizer{jackson3: jackson3}
			if text(nw.value(w)) == text(ng.value(g)) && nw.changed {
				return ""
			}
		}
	}
	return fmt.Sprintf("body:\n  want %s\n  got  %s", e.Response.Body, got.Body)
}

// refused are the recorder's operations the pack declines to convert,
// with the reason it must give. Their exchanges are not compared: in a
// generated service they are proxied to Java.
var refused = map[string]string{
	"recorder.web.BindController.paramDatePlain": "a java.time parameter without @DateTimeFormat",
	// A @Controller whose methods return a view name (and whose own
	// @ExceptionHandler does): every operation of it stays on Java.
	"recorder.rv.ViewController.string":    "view resolution",
	"recorder.rv.ViewController.redirect":  "view resolution",
	"recorder.rv.ViewController.forward":   "view resolution",
	"recorder.rv.ViewController.model":     "view resolution",
	"recorder.rv.ViewController.plainVoid": "view resolution",
	"recorder.rv.ViewController.state":     "view resolution",
	"recorder.rv.ViewController.target":    "view resolution",
	// Asynchronous results.
	"recorder.rv.AsyncController.callable": "asynchronous handling",
	"recorder.rv.AsyncController.deferred": "asynchronous handling",
	"recorder.rv.AsyncController.future":   "asynchronous handling",
	"recorder.rv.AsyncController.stream":   "asynchronous handling",
	"recorder.rv.AsyncController.sse":      "asynchronous handling",
	// Mappings that consume or produce XML: registered without a handler,
	// so that Spring's choice among mappings, and its 405, 406 and 415
	// answers, stay as they are; an exchange that Spring answers with one
	// of them is left on Java.
	"recorder.rv.XmlRouteController.consXml":  "XML",
	"recorder.rv.XmlRouteController.consTwo":  "XML",
	"recorder.rv.XmlRouteController.consPlus": "XML",
	"recorder.rv.XmlRouteController.prodXml":  "XML",
	"recorder.rv.XmlRouteController.mixed":    "XML",
	"recorder.rv.XmlRouteController.onlyXml":  "XML",
}

// residue is what Go's HTTP server answers, before any handler, to the
// requests Tomcat answers itself in another way (README.md, "Declared
// residue"): the answer is pinned so that it cannot change unnoticed.
// Each name is a request in testdata/requests/container.txt marked
// @ residue=<name>, whose Tomcat answer is recorded beside it.
var residue = map[string]struct {
	status int
	body   string
}{
	"bad-percent":      {400, "400 Bad Request"},
	"bad-percent-path": {400, "400 Bad Request"},
	"no-version":       {400, "400 Bad Request"},
	"nul-raw":          {400, "400 Bad Request"},
}

// refusedProfiles are the recorded profiles whose configuration or
// registration the pack refuses as a whole, by name: what real Spring
// did under them is recorded, and the pack must stop with this text.
var refusedProfiles = map[string]string{
	// The advice's String is a view name to Spring.
	"viewadvice": "recorder.rv.Advice$View.onState",
	// Features the pack does not implement.
	"compress":   "server.compression.enabled=true",
	"whitelabel": "whitelabel.enabled=false",
	"latin":      "encoding.charset=ISO-8859-1",
	// Jackson 2's WRITE_DATES_WITH_ZONE_ID, which rt/json refuses.
	"jackson-zone": "WRITE_DATES_WITH_ZONE_ID",
	// The SameSite attribute of the session cookie.
	"session-samesite": "server.servlet.session.cookie.same-site=lax",
}

// replayedElsewhere are the recorded profiles another test replays
// (they need a filter, which this one does not install).
var replayedElsewhere = map[string]string{
	"wrap":     "rt/web/webjava TestFilterWrappers",
	"dispatch": "rt/web/webjava TestFilterDispatch",
	"corserr":  "rt/web/webjava TestCorsErrorDispatch",
}

// TestFixtures replays every recorded exchange of every recorded profile.
func TestFixtures(t *testing.T) {
	for _, dir := range fixtureDirs(t) {
		profile := filepath.Base(filepath.Dir(dir)) + "/" + filepath.Base(dir)
		t.Run(profile, func(t *testing.T) {
			if by, ok := replayedElsewhere[filepath.Base(dir)]; ok {
				t.Skipf("replayed by %s", by)
			}
			// The profile with converters this pack does not model has an
			// upstream standing in for Java: what the pack does not answer
			// reaches it, and says so.
			var adjust func(cfg *web.Config)
			var unmodelled []web.MediaType
			if filepath.Base(dir) == "converters" {
				standIn := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("X-Stand-In", "java")
				}))
				defer standIn.Close()
				adjust = func(cfg *web.Config) { cfg.Upstream = standIn.URL }
				mvc, err := web.LoadMVCDump(filepath.Join(dir, "witness-mvc.json"))
				if err != nil {
					t.Fatal(err)
				}
				plan, _ := mvc.ConverterPlan()
				for _, c := range plan {
					if !c.Modelled {
						for _, m := range c.MediaTypes {
							if mt, err := web.ParseMediaType(m); err == nil {
								unmodelled = append(unmodelled, mt)
							}
						}
					}
				}
			}
			a, err := tryBuild(t, dir, adjust)
			if want, ok := refusedProfiles[filepath.Base(dir)]; ok {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("the profile is refused by name with %q: got %v", want, err)
				}
				t.Logf("%s refused: %v", profile, err)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			for key, err := range a.world.Refused {
				if want, ok := refused[key]; !ok || !strings.Contains(err.Error(), want) {
					t.Errorf("%s is not converted: %v", key, err)
				}
			}
			// Served behind web.Listen, as a generated service is: the request
			// heads are kept as they arrive (the header-size limit is measured
			// from them) and every request takes its head in order.
			server := httptest.NewUnstartedServer(a.app)
			server.Listener = web.Listen(server.Listener)
			server.Start()
			defer server.Close()
			addr := strings.TrimPrefix(server.URL, "http://")
			files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
			total, failed, skipped, forwarded, refusedByConverter := 0, 0, 0, 0, 0
			perList := map[string][3]int{} // exchanges, forwarded, refused as written by a converter
			for _, file := range files {
				if strings.HasPrefix(filepath.Base(file), "witness-") {
					continue
				}
				f, err := fixture.Load(file)
				if err != nil {
					t.Fatal(err)
				}
				listName := filepath.Base(file)
				for i := range f.Exchange {
					e := &f.Exchange[i]
					total++
					n := perList[listName]
					n[0]++
					perList[listName] = n
					got, err := fixture.Send(addr, &e.Request)
					if err != nil {
						failed++
						t.Errorf("%s: %v", e.Request.ID, err)
						continue
					}
					if name := e.Request.Options["refused"]; name != "" {
						// A request the pack refuses by name (a multipart body to
						// a converted handler): answered 501, or proxied.
						if got.Status != http.StatusNotImplemented || len(got.Headers[web.NotConvertedHeader]) == 0 ||
							!strings.Contains(string(got.Body), name) {
							failed++
							t.Errorf("%s: a %s request should be refused by name: got %d %q", e.Request.ID, name, got.Status, got.Body)
						}
						skipped++
						continue
					}
					if name := e.Request.Options["residue"]; name != "" {
						want, ok := residue[name]
						if !ok || got.Status != want.status || string(got.Body) != want.body {
							failed++
							t.Errorf("%s: declared residue %q: Go answered %d %q, the README pins %+v", e.Request.ID, name, got.Status, got.Body, want)
						}
						skipped++
						continue
					}
					if len(got.Headers["X-Stand-In"]) > 0 {
						// Forwarded to Java. That is always allowed; what is not is
						// answering what an unmodelled converter answered.
						forwarded++
						n := perList[listName]
						n[1]++
						perList[listName] = n
						continue
					}
					if filepath.Base(dir) == "converters" && len(got.Headers[web.NotConvertedHeader]) > 0 && strings.Contains(string(got.Body), "message converter") {
						// An answer an unmodelled converter would write, which the
						// handler's own run (an error it raised, a Content-Type it
						// set) decided: refused by name, not handed to Java.
						refusedByConverter++
						n := perList[listName]
						n[2]++
						perList[listName] = n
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
					if got.Aborted != e.Response.Aborted {
						diffs = append(diffs, fmt.Sprintf("aborted: want %v, got %v", e.Response.Aborted, got.Aborted))
					}
					diffs = append(diffs, compareHeaders(e.Response.Headers, got.Headers)...)
					if want := e.Response.Framing; want != "" {
						if got.Framing != want || got.Framing == "length" && got.ContentLength != e.Response.ContentLength {
							diffs = append(diffs, fmt.Sprintf("framing: want %s %d, got %s %d", want, e.Response.ContentLength, got.Framing, got.ContentLength))
						}
					}
					if d := compareBodies(e, got, strings.HasPrefix(a.boot, "4.")); d != "" {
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
			if filepath.Base(dir) == "converters" {
				for _, name := range []string{"converters.json", "converters2.json"} {
					n := perList[name]
					t.Logf("%s/%s: %d requests: %d answered here, %d forwarded to Java, %d refused as written by an unmodelled converter", profile, name, n[0], n[0]-n[1]-n[2], n[1], n[2])
				}
			}
			t.Logf("%s: %d exchanges, %d differ, %d belong to operations left on Java, %d forwarded to the stand-in for Java, %d refused as written by an unmodelled converter", profile, total, failed, skipped, forwarded, refusedByConverter)
		})
	}
}
