//go:build jagoreview

// Command drive compares the review2 Spring application with rt/web and
// rt/json at the frozen commit. It does not change the pack.
//
//	drive -spring http://127.0.0.1:port -boot 3.5 -out results.json
package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	rtjson "github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/web"
)

func main() {
	spring := flag.String("spring", "", "base URL of the review application")
	boot := flag.String("boot", "3.5", "Boot line, 3.5 or 4.0")
	out := flag.String("out", "", "results JSON path")
	flag.Parse()
	if *spring == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "need -spring and -out")
		os.Exit(2)
	}
	rep := &report{Boot: *boot}
	body, err := get(*spring + "/__rec/mvc/describe")
	if err != nil {
		fail(err)
	}
	mvcPath, err := writeTemp(body)
	if err != nil {
		fail(err)
	}
	mvc, err := web.LoadMVCDump(mvcPath)
	if err != nil {
		fail(err)
	}
	rep.Registration = registration(mvc)
	rep.JSON = jsonCases(*spring, bodyTypes())
	rep.HTTP = httpCases(*spring)
	if err := os.WriteFile(*out, mustJSON(rep), 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("wrote %s routes=%d json=%d http=%d\n", *out, len(rep.Registration), len(rep.JSON), len(rep.HTTP))
}

type report struct {
	Boot         string    `json:"boot"`
	Registration []regRow  `json:"registration"`
	JSON         []jsonRow `json:"json"`
	HTTP         []httpRow `json:"http"`
}

type regRow struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Result string `json:"result"`
	Reason string `json:"reason,omitempty"`
}

type jsonRow struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Input       string `json:"input"`
	SpringRead  string `json:"springRead"`
	SpringWrite string `json:"springWrite,omitempty"`
	GoRead      string `json:"goRead"`
	GoWrite     string `json:"goWrite,omitempty"`
	Outcome     string `json:"outcome"`
}

type httpRow struct {
	Name    string            `json:"name"`
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body"`
}

func registration(d *web.MVCDump) []regRow {
	var rows []regRow
	for i := range d.Advice {
		a := &d.Advice[i]
		if a.Handlers == nil {
			continue
		}
		err := a.ReturnRefusal()
		rows = append(rows, reg("advice", a.Class, err))
		for j := range a.Handlers {
			h := &a.Handlers[j]
			rows = append(rows, reg("advice-method", h.Method, h.ReturnRefusal(a.Class, nil)))
		}
	}
	seen := map[string]bool{}
	for i := range d.Routes {
		r := &d.Routes[i]
		if !seen[r.Controller] {
			seen[r.Controller] = true
			rows = append(rows, reg("controller", r.Controller, d.ControllerReturnRefusal(r.Controller)))
		}
		rows = append(rows, reg("route", r.Method, r.ReturnRefusal(d)))
	}
	return rows
}

func reg(kind, name string, err error) regRow {
	if err == nil {
		return regRow{Kind: kind, Name: name, Result: "accepted"}
	}
	return regRow{Kind: kind, Name: name, Result: "refused", Reason: err.Error()}
}

func bodyTypes() []string {
	names := []string{
		"InitBean", "CtorBean", "Rec", "CreatorProps", "CreatorDelegating",
		"AccessBean", "IncludeNonNull", "IncludeNonEmpty", "FormatBean",
		"ValueBean", "Inner", "UnwrappedBean", "AliasBean", "IgnoreBean",
		"Shape", "Circle", "Square", "Dto", "OptBean", "NumBean", "TimeBean",
		"MapBean", "NullBean", "Node",
	}
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "review2.JsonBeans$" + n
	}
	out = append(out, "review2.JsonBeans$FormatBean$Kind")
	return out
}

type jcase struct {
	name, typ, in string
}

func cases() []jcase {
	t := func(short string) string { return "review2.JsonBeans$" + short }
	return []jcase{
		{"init-empty", t("InitBean"), `{}`},
		{"init-alpha", t("InitBean"), `{"alpha":"x"}`},
		{"init-count", t("InitBean"), `{"count":9}`},
		{"init-unknown", t("InitBean"), `{"nope":1}`},
		{"ctor-empty", t("CtorBean"), `{}`},
		{"ctor-name", t("CtorBean"), `{"name":"n","n":4}`},
		{"ctor-boom", t("CtorBean"), `{"name":"boom"}`},
		{"rec", t("Rec"), `{"id":"a","n":3}`},
		{"rec-missing", t("Rec"), `{}`},
		{"props-b-null", t("CreatorProps"), `{"a":"x"}`},
		{"props-both", t("CreatorProps"), `{"a":"x","b":"y"}`},
		{"delegating", t("CreatorDelegating"), `"hello"`},
		{"access-read", t("AccessBean"), `{}`},
		{"access-write", t("AccessBean"), `{"hidden":"H","writeOnly":"W","shown":"S"}`},
		{"nonnull-omit", t("IncludeNonNull"), `{"a":null,"b":"b"}`},
		{"nonempty-omit", t("IncludeNonEmpty"), `{"a":"","items":[]}`},
		{"nonempty-keep", t("IncludeNonEmpty"), `{"a":"a","items":["x"]}`},
		{"format-day", t("FormatBean"), `{"day":"2020-01-02","code":7,"kind":"Yes"}`},
		{"format-kind-case", t("FormatBean"), `{"kind":"yes"}`},
		{"value", t("ValueBean"), `"ab"`},
		{"unwrapped", t("UnwrappedBean"), `{"name":"n","x":"p","y":1}`},
		{"alias-nm", t("AliasBean"), `{"nm":"t"}`},
		{"alias-title", t("AliasBean"), `{"title":"t"}`},
		{"ignore-secret", t("IgnoreBean"), `{"name":"n","secret":"s","nope":1}`},
		{"poly-circle", t("Shape"), `{"kind":"circle","color":"red","r":2}`},
		{"opt-present", t("OptBean"), `{"label":"L","n":3}`},
		{"opt-null", t("OptBean"), `{"label":null}`},
		{"num-plain", t("NumBean"), `{"dec":"1.2300","big":"9007199254740993","f":0.1,"d":0.1,"wide":9007199254740993,"ch":"q","raw":"AQI","id":"00112233-4455-6677-8899-aabbccddeeff"}`},
		{"num-sci", t("NumBean"), `{"dec":"1e+2"}`},
		{"time-all", t("TimeBean"), `{"date":"2020-01-02","dateTime":"2020-01-02T03:04:05","offset":"2020-01-02T03:04:05Z","instant":"2020-01-02T03:04:05Z"}`},
		{"map-order", t("MapBean"), `{"str":{"b":"2","a":"1"}}`},
		{"map-int-key", t("MapBean"), `{"ints":{"1":"a"}}`},
		{"null-prim", t("NullBean"), `{"n":null,"flag":null,"items":null,"s":null}`},
		{"null-list", t("NullBean"), `{"items":["a",null]}`},
		{"dup-key", t("InitBean"), `{"alpha":"a","alpha":"b"}`},
		{"malformed", t("InitBean"), `{"alpha":`},
		{"deep", t("Node"), deep(40)},
		{"cycle-self", t("Node"), `{"name":"n","self":{"name":"n"}}`},
		{"node-next", t("Node"), `{"name":"a","next":{"name":"b"}}`},
		{"empty-list-field", t("NullBean"), `{"items":[]}`},
		{"char-empty", t("NumBean"), `{"ch":""}`},
		{"long-neg", t("NumBean"), `{"wide":-9223372036854775808}`},
		{"float-int", t("NumBean"), `{"f":1}`},
		{"include-absent", t("IncludeNonNull"), `{}`},
	}
}

func deep(n int) string {
	s := `{"name":"leaf"}`
	for i := 0; i < n; i++ {
		s = `{"name":"n","next":` + s + `}`
	}
	return s
}

func jsonCases(spring string, types []string) []jsonRow {
	desc, err := post(spring+"/__rec/json/describe", mustJSON(types))
	if err != nil {
		return []jsonRow{{Name: "describe", Outcome: "error", GoRead: err.Error()}}
	}
	path, err := writeTemp(desc)
	if err != nil {
		return []jsonRow{{Name: "describe", Outcome: "error", GoRead: err.Error()}}
	}
	dump, err := witness.Load(path)
	if err != nil {
		return []jsonRow{{Name: "describe", Outcome: "error", GoRead: err.Error()}}
	}
	built, err := witness.Build(dump, jsontest.JDK(), reviewAccessors())
	var buildErr string
	if err != nil {
		buildErr = err.Error()
	}
	var mapper *rtjson.Mapper
	if built != nil {
		mapper, err = rtjson.NewMapper(built.Config)
		if err != nil && buildErr == "" {
			buildErr = err.Error()
		}
	}
	var rows []jsonRow
	if buildErr != "" {
		rows = append(rows, jsonRow{Name: "build", Outcome: "refused", GoRead: buildErr})
	}
	for _, c := range cases() {
		row := jsonRow{Name: c.name, Type: c.typ, Input: c.in}
		sread, swrite := springRound(spring, c.typ, c.in)
		row.SpringRead, row.SpringWrite = sread, swrite
		if mapper == nil || built == nil || built.Types[c.typ] == nil {
			row.GoRead = "not built"
			row.Outcome = outcome(row)
			rows = append(rows, row)
			continue
		}
		t := built.Types[c.typ]
		var v any
		var rerr error
		var written []byte
		var werr error
		if panicked := catch(func() {
			v, rerr = mapper.Read(t, []byte(c.in))
			if rerr == nil {
				written, werr = mapper.Write(t, v)
			}
		}); panicked != "" {
			row.GoRead = "panic: " + panicked
		} else if rerr != nil {
			row.GoRead = rerr.Error()
		} else {
			row.GoRead = "ok"
			if werr != nil {
				row.GoWrite = "error: " + werr.Error()
			} else {
				row.GoWrite = string(written)
			}
		}
		row.Outcome = outcome(row)
		rows = append(rows, row)
	}
	rows = append(rows, cycleWrite(built, mapper))
	return rows
}

// cycleWrite is the object-graph cycle Jackson rejects as a direct
// self-reference. The JSON text cases above are trees, so they never
// reach it.
func cycleWrite(built *witness.Built, mapper *rtjson.Mapper) jsonRow {
	row := jsonRow{Name: "cycle-graph", Type: "review2.JsonBeans$Node", Input: "self-reference"}
	if mapper == nil || built == nil || built.Types[row.Type] == nil {
		row.GoRead = "not built"
		row.Outcome = "error"
		return row
	}
	n := &nodeBean{Name: "n"}
	n.Self = n
	var out []byte
	var err error
	if panicked := catch(func() {
		out, err = mapper.Write(built.Types[row.Type], n)
	}); panicked != "" {
		row.GoWrite = "panic: " + panicked
	} else if err != nil {
		row.GoWrite = "error: " + err.Error()
	} else {
		row.GoWrite = string(out)
	}
	row.Outcome = "measured"
	return row
}

func catch(fn func()) (panicked string) {
	defer func() {
		if rec := recover(); rec != nil {
			panicked = fmt.Sprint(rec)
		}
	}()
	fn()
	return ""
}

func springRound(spring, typ, in string) (read, write string) {
	body := mustJSON(map[string]string{
		"type":       typ,
		"jsonBase64": base64.StdEncoding.EncodeToString([]byte(in)),
	})
	raw, err := post(spring+"/__rec/json/roundtrip", body)
	if err != nil {
		return "error: " + err.Error(), ""
	}
	var parsed struct {
		Read struct {
			Ok        bool   `json:"ok"`
			Exception string `json:"exception"`
			Message   string `json:"message"`
			Root      string `json:"root"`
		} `json:"read"`
		Write struct {
			Ok        bool   `json:"ok"`
			Text      string `json:"text"`
			Exception string `json:"exception"`
			Message   string `json:"message"`
		} `json:"write"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "bad witness: " + err.Error(), string(raw)
	}
	if !parsed.Read.Ok {
		return parsed.Read.Exception + ": " + parsed.Read.Message, ""
	}
	if !parsed.Write.Ok {
		return "ok", parsed.Write.Exception + ": " + parsed.Write.Message
	}
	return "ok", parsed.Write.Text
}

func outcome(r jsonRow) string {
	if strings.HasPrefix(r.SpringRead, "error:") || r.GoRead == "not built" {
		return "error"
	}
	sOK := r.SpringRead == "ok"
	gOK := r.GoRead == "ok"
	if sOK != gOK {
		if !gOK && (strings.Contains(r.GoRead, "not implemented") || strings.Contains(r.GoRead, "no accessor")) {
			return "refused"
		}
		return "mismatch"
	}
	if !sOK {
		return "match-fail"
	}
	if r.SpringWrite == r.GoWrite {
		return "match"
	}
	if strings.HasPrefix(r.GoWrite, "error:") || strings.Contains(r.SpringWrite, ":") && !strings.HasPrefix(r.SpringWrite, "{") && !strings.HasPrefix(r.SpringWrite, "[") && !strings.HasPrefix(r.SpringWrite, `"`) {
		return "mismatch"
	}
	return "mismatch"
}

type hcase struct {
	name, method, path, body, content string
}

func httpCases(spring string) []httpRow {
	list := []hcase{
		{"view-mav", "GET", "/r2/view/mav", "", ""},
		{"view-view", "GET", "/r2/view/view", "", ""},
		{"view-void", "GET", "/r2/view/void", "", ""},
		{"view-void-res", "GET", "/r2/view/void-res", "", ""},
		{"view-string", "GET", "/r2/view/string", "", ""},
		{"view-redirect", "GET", "/r2/view/redirect", "", ""},
		{"view-landed", "GET", "/r2/view/landed", "", ""},
		{"ret-re-void", "GET", "/r2/ret/re-void", "", ""},
		{"ret-re-str", "GET", "/r2/ret/re-str", "", ""},
		{"ret-entity", "GET", "/r2/ret/http-entity", "", ""},
		{"ret-callable", "GET", "/r2/ret/callable", "", ""},
		{"ret-deferred", "GET", "/r2/ret/deferred", "", ""},
		{"ret-future", "GET", "/r2/ret/future", "", ""},
		{"ret-emitter", "GET", "/r2/ret/emitter", "", ""},
		{"ret-sse", "GET", "/r2/ret/sse", "", ""},
		{"ret-stream", "GET", "/r2/ret/stream", "", ""},
		{"ret-resource", "GET", "/r2/ret/resource", "", ""},
		{"ret-bytes", "GET", "/r2/ret/bytes", "", ""},
		{"ret-opt", "GET", "/r2/ret/opt-present", "", ""},
		{"ret-opt-empty", "GET", "/r2/ret/opt-empty", "", ""},
		{"ret-map", "GET", "/r2/ret/map", "", ""},
		{"arg-model", "GET", "/r2/arg/model", "", ""},
		{"arg-principal", "GET", "/r2/arg/principal", "", ""},
		{"arg-locale", "GET", "/r2/arg/locale", "", ""},
		{"arg-zone", "GET", "/r2/arg/zone", "", ""},
		{"arg-stream", "POST", "/r2/arg/stream", "abc", "text/plain"},
		{"arg-reader", "POST", "/r2/arg/reader", "xyz", "text/plain"},
		{"arg-matrix", "GET", "/r2/arg/matrix/v;q=1", "", ""},
		{"arg-cookie", "GET", "/r2/arg/cookie", "", ""},
		{"arg-cookie-set", "GET", "/r2/arg/cookie", "", ""},
		{"arg-session", "GET", "/r2/arg/session", "", ""},
		{"arg-rattr", "GET", "/r2/arg/rattr", "", ""},
		{"arg-uri", "GET", "/r2/arg/uri", "", ""},
		{"arg-method", "GET", "/r2/arg/method", "", ""},
		{"arg-web", "GET", "/r2/arg/web?q=z", "", ""},
		{"arg-servlet", "GET", "/r2/arg/servlet", "", ""},
		{"neg-both-json", "GET", "/r2/neg/both", "", ""},
		{"neg-both-text", "GET", "/r2/neg/both", "", ""},
		{"neg-json", "GET", "/r2/neg/json", "", ""},
		{"neg-text", "GET", "/r2/neg/text", "", ""},
		{"neg-eat-json", "POST", "/r2/neg/eat-json", `{"a":1}`, "application/json"},
		{"neg-eat-text-as-json", "POST", "/r2/neg/eat-text", `x`, "application/json"},
		{"neg-str", "GET", "/r2/neg/str", "", ""},
		{"neg-options", "OPTIONS", "/r2/neg/allow", "", ""},
		{"neg-head", "HEAD", "/r2/neg/str", "", ""},
		{"neg-slash", "GET", "/r2/neg/slash/", "", ""},
		{"neg-dot", "GET", "/r2/neg/dot/a.b", "", ""},
		{"neg-re-ok", "GET", "/r2/neg/re/12", "", ""},
		{"neg-re-bad", "GET", "/r2/neg/re/ab", "", ""},
		{"neg-enc", "GET", "/r2/neg/enc/a%2Fb", "", ""},
		{"neg-q-absent", "GET", "/r2/neg/q", "", ""},
		{"neg-q-set", "GET", "/r2/neg/q?a=1&c=2", "", ""},
		{"neg-int-bad", "GET", "/r2/neg/int?n=no", "", ""},
		{"neg-long", "GET", "/r2/neg/long?n=9007199254740993", "", ""},
		{"neg-bool", "GET", "/r2/neg/bool?n=true", "", ""},
		{"neg-double", "GET", "/r2/neg/double?n=1.5", "", ""},
		{"neg-list", "GET", "/r2/neg/list?v=a&v=b", "", ""},
		{"neg-list-comma", "GET", "/r2/neg/list?v=a,b", "", ""},
		{"neg-date", "GET", "/r2/neg/date?d=2020-01-02", "", ""},
		{"neg-date-raw", "GET", "/r2/neg/date-raw?d=2020-01-02", "", ""},
		{"neg-enum", "GET", "/r2/neg/enum?c=Red", "", ""},
		{"neg-enum-case", "GET", "/r2/neg/enum?c=red", "", ""},
		{"neg-enum-blue", "GET", "/r2/neg/enum?c=blue", "", ""},
		{"neg-valid", "POST", "/r2/neg/valid", `{"name":"","age":0,"code":"abcde","email":"nope","kids":[{"name":"k","age":2,"code":"ab","email":"k@e.com"}]}`, "application/json"},
		{"err-status-ex", "GET", "/r2/err/status-ex", "", ""},
		{"err-status-method", "GET", "/r2/err/status-method", "", ""},
		{"err-rse", "GET", "/r2/err/rse", "", ""},
		{"err-mismatch", "GET", "/r2/err/mismatch?n=no", "", ""},
		{"ext-ping", "GET", "/r2/ext/ping", "", ""},
		{"ext-patterns", "GET", "/r2/ext/patterns", "", ""},
		{"ext-boom", "GET", "/r2/ext/boom", "", ""},
		{"ext-high", "GET", "/r2/ext/high", "", ""},
		{"ext-cors", "GET", "/r2/cors/x", "", ""},
		{"neg-accept-xml", "GET", "/r2/neg/str", "", ""},
		{"neg-accept-q", "GET", "/r2/neg/both", "", ""},
		{"wide-census", "GET", "/r2/wide/census", "", ""},
		{"wide-reason", "GET", "/r2/wide/reason", "", ""},
		{"wide-name", "GET", "/r2/wide/name", "", ""},
		{"wide-valueof", "GET", "/r2/wide/valueof", "", ""},
		{"wide-ok", "GET", "/r2/wide/ok", "", ""},
		{"wide-created", "GET", "/r2/wide/created", "", ""},
		{"wide-nocontent", "GET", "/r2/wide/nocontent", "", ""},
		{"wide-bad", "GET", "/r2/wide/bad", "", ""},
		{"wide-missing", "GET", "/r2/wide/missing", "", ""},
		{"wide-accepted", "GET", "/r2/wide/accepted", "", ""},
		{"wide-unprocessable", "GET", "/r2/wide/unprocessable", "", ""},
		{"wide-ctor", "GET", "/r2/wide/ctor", "", ""},
		{"wide-problem", "GET", "/r2/wide/problem", "", ""},
		{"wide-headers", "GET", "/r2/wide/headers", "", ""},
		{"wide-uri", "GET", "/r2/wide/uri", "", ""},
		{"wide-req", "GET", "/r2/wide/req?q=1", "", ""},
		{"wide-note", "GET", "/r2/wide/note", "", ""},
		{"wide-cycle", "GET", "/r2/wide/cycle", "", ""},
	}
	var rows []httpRow
	for _, c := range list {
		row := httpRow{Name: c.name, Method: c.method, Path: c.path}
		req, err := http.NewRequest(c.method, spring+c.path, strings.NewReader(c.body))
		if err != nil {
			row.Body = err.Error()
			rows = append(rows, row)
			continue
		}
		if c.content != "" {
			req.Header.Set("Content-Type", c.content)
		}
		switch c.name {
		case "arg-cookie-set":
			req.Header.Set("Cookie", "sid=abc")
		case "neg-both-json":
			req.Header.Set("Accept", "application/json")
		case "neg-both-text":
			req.Header.Set("Accept", "text/plain")
		case "neg-q-set":
			req.Header.Set("X-A", "va")
			req.Header.Set("X-C", "vc")
		case "ext-ping":
			req.Header.Set("Origin", "https://one.example")
		case "ext-patterns":
			req.Header.Set("Origin", "https://two.example")
		case "ext-cors":
			req.Header.Set("Origin", "https://app.example")
		case "neg-accept-xml":
			req.Header.Set("Accept", "application/xml")
		case "neg-accept-q":
			req.Header.Set("Accept", "text/plain;q=0.5, application/json;q=0.9")
		case "wide-req":
			req.Header.Set("X-In", "vee")
		}
		resp, err := client().Do(req)
		if err != nil {
			row.Body = err.Error()
			rows = append(rows, row)
			continue
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		row.Status = resp.StatusCode
		row.Body = string(b)
		row.Headers = map[string]string{}
		for _, h := range []string{"Content-Type", "Allow", "Location", "Accept", "Vary", "Access-Control-Allow-Origin", "X-Gate", "X-Mark", "X-Body-Advice"} {
			if v := resp.Header.Get(h); v != "" {
				row.Headers[h] = v
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func client() *http.Client {
	return &http.Client{Timeout: 30 * time.Second}
}

func get(url string) ([]byte, error) {
	resp, err := client().Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GET %s: %d %s", url, resp.StatusCode, b)
	}
	return b, nil
}

func post(url string, body []byte) ([]byte, error) {
	resp, err := client().Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("POST %s: %d %s", url, resp.StatusCode, truncate(b))
	}
	return b, nil
}

func truncate(b []byte) string {
	s := string(b)
	if len(s) > 300 {
		return s[:300]
	}
	return s
}

func writeTemp(b []byte) (string, error) {
	f, err := os.CreateTemp("", "jago-review-*.json")
	if err != nil {
		return "", err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return "", err
	}
	f.Close()
	return f.Name(), nil
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
