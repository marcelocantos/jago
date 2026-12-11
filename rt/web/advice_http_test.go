// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web_test

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	rtjson "github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// adviceMessage is the application bean an advice puts in
// schemaValidationErrors: one declared property and a @JsonAnyGetter map.
type adviceMessage struct {
	message string
	extra   [][2]string
}

const adviceBeanClass = "org.springframework.samples.petclinic.rest.dto.ValidationMessageDto"

const (
	beanSerializer = "com.fasterxml.jackson.databind.ser.BeanSerializer"
	beanWriter     = "com.fasterxml.jackson.databind.ser.BeanPropertyWriter"
	anyWriter      = "com.fasterxml.jackson.databind.ser.AnyGetterWriter"
)

// TestAdviceProblemDetailMatchesTheRecording: an advice returns
// ResponseEntity<ProblemDetail> from a mapping that declares produces
// application/json. The client sends Accept: application/json. Each
// line is compared with the pilot recording of that advice: a
// validation failure whose errors are an any-getter bean, and the
// general handler, including a throwable whose superclass is not a
// fact of this runtime.
func TestAdviceProblemDetailMatchesTheRecording(t *testing.T) {
	mapper := adviceMapper(t, true)
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run(line, func(t *testing.T) {
			invalid := pilotExchange(t, line, 400, func(body map[string]any) bool {
				errs, _ := body["schemaValidationErrors"].([]any)
				if len(errs) != 1 {
					return false
				}
				one, _ := errs[0].(map[string]any)
				return one["message"] == "Field 'firstName' must not be null (rejected value: null)"
			})
			general := pilotExchange(t, line, 500, func(body map[string]any) bool {
				errs, ok := body["schemaValidationErrors"].([]any)
				return ok && len(errs) == 0 && body["title"] == "HttpMessageNotReadableException"
			})
			srv := adviceServer(t, line, mapper, invalid.body, general.body)
			resp, raw := advicePost(t, srv, "")
			compareProblem(t, resp, raw, invalid.status, invalid.raw, "")
			resp, raw = advicePost(t, srv, "unreadable")
			compareProblem(t, resp, raw, general.status, general.raw, "")
			resp, raw = advicePost(t, srv, "denied")
			compareProblem(t, resp, raw, general.status, general.raw, "AuthorizationDeniedException")
		})
	}
}

type pilotHit struct {
	status int
	raw    string
	body   map[string]any
}

func pilotExchange(t *testing.T, line string, status int, match func(map[string]any) bool) pilotHit {
	t.Helper()
	data, err := os.ReadFile("testdata/fixtures/boot-" + line + "/pilot/pilot.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Exchanges []struct {
			Request struct {
				Path string `json:"path"`
			} `json:"request"`
			Response struct {
				Status int    `json:"status"`
				Body   string `json:"body"`
			} `json:"response"`
		} `json:"exchanges"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for _, ex := range file.Exchanges {
		if ex.Response.Status != status || ex.Request.Path != "/petclinic/api/things" {
			continue
		}
		var body map[string]any
		if json.Unmarshal([]byte(ex.Response.Body), &body) != nil || !match(body) {
			continue
		}
		return pilotHit{status: status, raw: ex.Response.Body, body: body}
	}
	t.Fatalf("boot %s: no pilot exchange", line)
	return pilotHit{}
}

// TestAGapOfTheJSONPackIsRefusedByName: the same advice, and a mapper
// that has no description of the bean it writes (the witness was not
// told of it: the fourth oracle replay of petclinic). Jackson would
// have written the value, so this is not an exception of Jackson's and
// no resolver may answer for it: before, exception resolution dropped
// it and went on with the original exception (in petclinic the client
// then received Boot's error page; with this test's exception, which
// carries no status, the server failed). The request is refused by
// name.
func TestAGapOfTheJSONPackIsRefusedByName(t *testing.T) {
	mapper := adviceMapper(t, false)
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run(line, func(t *testing.T) {
			invalid := pilotExchange(t, line, 400, func(body map[string]any) bool {
				errs, _ := body["schemaValidationErrors"].([]any)
				return len(errs) == 1
			})
			srv := adviceServer(t, line, mapper, invalid.body, invalid.body)
			resp, raw := advicePost(t, srv, "")
			if resp.StatusCode != http.StatusNotImplemented {
				t.Fatalf("status %d, body %s", resp.StatusCode, raw)
			}
			if resp.Header.Get(web.NotConvertedHeader) == "" {
				t.Errorf("no %s header", web.NotConvertedHeader)
			}
			for _, want := range []string{"not implemented", "adviceMessage", "describe"} {
				if !strings.Contains(string(raw), want) {
					t.Errorf("the refusal does not say %q: %s", want, raw)
				}
			}
		})
	}
}

// adviceMapper is a mapper for the advice's answers; withBean says
// whether it has a description of the bean in schemaValidationErrors.
func adviceMapper(t *testing.T, withBean bool) *rtjson.Mapper {
	t.Helper()
	d, err := witness.Load("../json/testdata/fixtures/boot-4.0/gen/witness-json.json")
	if err != nil {
		t.Fatal(err)
	}
	dump := &witness.Dump{Format: d.Format, Jackson: d.Jackson, Mapper: d.Mapper, Types: map[string]*witness.TypeInfo{}}
	for _, k := range []string{"java.lang.String", "java.lang.Object", "java.util.Map<java.lang.String,java.lang.Object>"} {
		if d.Types[k] == nil {
			t.Fatalf("fixture lacks %s", k)
		}
		dump.Types[k] = d.Types[k]
	}
	stringSer := d.Types["java.lang.String"].Serializer
	shape := "ANY"
	ser := &stringSer
	if !withBean {
		built, err := witness.Build(dump, webjava.JDK(), &witness.Accessors{})
		if err != nil {
			t.Fatal(err)
		}
		mapper, err := rtjson.NewMapper(built.Config)
		if err != nil {
			t.Fatal(err)
		}
		return mapper
	}
	dump.Types[adviceBeanClass] = &witness.TypeInfo{
		Java: "`" + adviceBeanClass + "`", Raw: adviceBeanClass, Kind: "bean", Serializer: beanSerializer,
		Ser: &witness.BeanSer{Shape: &shape, Properties: []witness.SerProperty{
			{Name: "message", Writer: beanWriter, Type: "java.lang.String", Serializer: ser, Suppress: "none",
				Member: &witness.Member{Kind: "method", Class: adviceBeanClass, Name: "getMessage", Params: []string{}}},
			{Name: "additionalProperties", Writer: anyWriter, Type: "java.util.Map<java.lang.String,java.lang.Object>", Suppress: "none",
				Member: &witness.Member{Kind: "method", Class: adviceBeanClass, Name: "getAdditionalProperties", Params: []string{}}},
		}},
	}
	acc := &witness.Accessors{Beans: map[string]*witness.BeanAccessors{
		adviceBeanClass: {
			GoType: reflect.TypeOf((*adviceMessage)(nil)),
			Getters: map[string]func(any) any{
				"method:getMessage": func(o any) any { return o.(*adviceMessage).message },
				"method:getAdditionalProperties": func(o any) any {
					m := java.NewLinkedHashMap()
					for _, kv := range o.(*adviceMessage).extra {
						m.Put(kv[0], kv[1])
					}
					return m
				},
			},
		},
	}}
	built, err := witness.Build(dump, webjava.JDK(), acc)
	if err != nil {
		t.Fatal(err)
	}
	mapper, err := rtjson.NewMapper(built.Config)
	if err != nil {
		t.Fatal(err)
	}
	return mapper
}

func adviceServer(t *testing.T, boot string, mapper *rtjson.Mapper, invalid, general map[string]any) *httptest.Server {
	t.Helper()
	cfg, err := web.ConfigFromProperties(boot, func(string) (string, bool) { return "", false })
	if err != nil {
		t.Fatal(err)
	}
	cfg.JSON = mapper
	cfg.Java = webjava.Java()
	decoy := "org.springframework.dao.DataIntegrityViolationException"
	specific := web.TestingNotValid().JavaClass()
	cfg.Advice = []*web.Advice{{
		Class: "org.springframework.samples.petclinic.rest.advice.ExceptionControllerAdvice",
		Handlers: []*web.ExceptionHandler{
			{Matches: func(ex any) bool { return web.ExceptionInstanceOf(ex, decoy) }, Handle: func(*web.Ctx, *web.Raised) { panic("the decoy handler ran") }},
			{Matches: func(ex any) bool { return web.ExceptionInstanceOf(ex, specific) }, Handle: func(c *web.Ctx, x *web.Raised) { writeAdvice(c, invalid, x.Matched) }},
			{Matches: func(ex any) bool { return web.ExceptionInstanceOf(ex, "java.lang.Exception") }, Handle: func(c *web.Ctx, x *web.Raised) { writeAdvice(c, general, x.Matched) }},
		},
	}}
	app, err := web.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	app.Handle(&web.Route{
		Method: "OwnerController.addOwner()", Methods: []string{"POST"}, Paths: []string{"/petclinic/api/things"},
		Produces: []string{"application/json"},
		Handler: func(c *web.Ctx) {
			switch c.Request.Header.Get("X-Case") {
			case "denied":
				panic(java.New1((*security.AuthorizationDeniedException).InitM, "denied"))
			case "unreadable":
				panic(web.TestingNotReadable())
			default:
				panic(web.TestingNotValid())
			}
		},
	})
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	return srv
}

func writeAdvice(c *web.Ctx, recorded map[string]any, ex any) {
	status := int(recorded["status"].(float64))
	p := web.ProblemForStatus(status)
	p.Type, _ = recorded["type"].(string)
	p.Title = simpleName(thrownClass(ex))
	p.Detail, _ = recorded["detail"].(string)
	if text, ok := recorded["timestamp"].(string); ok {
		ts, err := time.Parse(time.RFC3339Nano, text)
		if err != nil {
			panic(err)
		}
		p.SetProperty("timestamp", java.InstantOfEpochSecondNanos(ts.Unix(), int64(ts.Nanosecond())))
	}
	if errs, ok := recorded["schemaValidationErrors"].([]any); ok {
		list := java.NewArrayList()
		for _, e := range errs {
			list.Add(messageFrom(e.(map[string]any)))
		}
		p.SetProperty("schemaValidationErrors", list)
	}
	if w, ok := recorded["where"].(string); ok {
		p.SetProperty("where", w)
	}
	c.Entity(web.EntityStatus(status).Body(p), nil)
}

func thrownClass(ex any) string {
	if e, ok := ex.(web.Exception); ok {
		return e.JavaClass()
	}
	if t := java.Caught(ex); t != nil {
		return java.GetClass(t).GetName()
	}
	return ""
}

func simpleName(javaType string) string {
	if i := strings.LastIndexAny(javaType, ".$"); i >= 0 {
		return javaType[i+1:]
	}
	return javaType
}

func messageFrom(obj map[string]any) *adviceMessage {
	b := &adviceMessage{message: obj["message"].(string)}
	var keys []string
	for k := range obj {
		if k != "message" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.extra = append(b.extra, [2]string{k, obj[k].(string)})
	}
	return b
}

func advicePost(t *testing.T, srv *httptest.Server, mode string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/petclinic/api/things", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if mode != "" {
		req.Header.Set("X-Case", mode)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, body
}

func compareProblem(t *testing.T, resp *http.Response, body []byte, status int, recorded, title string) {
	t.Helper()
	if resp.StatusCode != status {
		t.Fatalf("status %d, body %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type %q, body %s", ct, body)
	}
	var got, want map[string]any
	if err := json.Unmarshal(body, &got); err != nil {
		t.Fatalf("%v: %s", err, body)
	}
	if err := json.Unmarshal([]byte(recorded), &want); err != nil {
		t.Fatal(err)
	}
	if title != "" {
		if got["title"] != title {
			t.Fatalf("title %v, body %s", got["title"], body)
		}
		want["title"] = title
	}
	if _, ok := want["instance"]; ok {
		if got["instance"] != "/petclinic/api/things" {
			t.Fatalf("instance %v, body %s", got["instance"], body)
		}
		delete(got, "instance")
		delete(want, "instance")
	} else if _, ok := got["instance"]; ok {
		t.Fatalf("instance %v was not in the recording", got["instance"])
	}
	if !reflect.DeepEqual(got, want) {
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(want)
		t.Fatalf("body\n got %s\nwant %s", gj, wj)
	}
}

// TestATypeThePackRefusesIsRefusedByName: a type the JSON pack marks as
// one it cannot write or read (Type.Unwritable, Type.Unreadable: a
// serializer it does not implement, @JsonAnySetter) fails with an error
// that is not Jackson's. It used to be raised as
// HttpMessageNotWritableException or HttpMessageConversionException,
// which an exception handler answers (docs/reviews/j47-review.md,
// required change 1). Here the advice would answer any exception with a
// 200; the request is refused by name instead.
func TestATypeThePackRefusesIsRefusedByName(t *testing.T) {
	refused := &rtjson.Type{Java: "com.example.Custom", Class: "com.example.Custom", Kind: rtjson.KindBean,
		Unwritable: errors.New("json: not implemented for com.example.Custom: serializer com.example.CustomSerializer"),
		Unreadable: errors.New("json: not implemented for com.example.Custom: @JsonAnySetter")}
	for _, line := range []string{"3.5", "4.0", "4.1", "4.2"} {
		t.Run(line, func(t *testing.T) {
			cfg, err := web.ConfigFromProperties(line, func(string) (string, bool) { return "", false })
			if err != nil {
				t.Fatal(err)
			}
			cfg.JSON = adviceMapper(t, false)
			cfg.Java = webjava.Java()
			cfg.Advice = []*web.Advice{{
				Class: "com.example.Advice",
				Handlers: []*web.ExceptionHandler{{
					Matches: func(any) bool { return true },
					Handle:  func(c *web.Ctx, _ *web.Raised) { c.Text("the advice answered") },
				}},
			}}
			app, err := web.New(cfg)
			if err != nil {
				t.Fatal(err)
			}
			app.Handle(&web.Route{
				Method: "Things.write()", Methods: []string{"GET"}, Paths: []string{"/things"},
				Handler: func(c *web.Ctx) { c.Body(refused, struct{}{}) },
			})
			app.Handle(&web.Route{
				Method: "Things.read()", Methods: []string{"POST"}, Paths: []string{"/things"},
				Handler: func(c *web.Ctx) {
					web.RequestBody(c, &web.BodyArg{Type: refused, Required: true})
					c.Text("read")
				},
			})
			srv := httptest.NewServer(app)
			defer srv.Close()
			for name, req := range map[string]func() (*http.Request, error){
				"write": func() (*http.Request, error) { return http.NewRequest(http.MethodGet, srv.URL+"/things", nil) },
				"read": func() (*http.Request, error) {
					r, err := http.NewRequest(http.MethodPost, srv.URL+"/things", strings.NewReader(`{}`))
					if err == nil {
						r.Header.Set("Content-Type", "application/json")
					}
					return r, err
				},
			} {
				r, err := req()
				if err != nil {
					t.Fatal(err)
				}
				resp, err := http.DefaultClient.Do(r)
				if err != nil {
					t.Fatalf("%s: %v", name, err)
				}
				raw, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				if resp.StatusCode != http.StatusNotImplemented || resp.Header.Get(web.NotConvertedHeader) == "" {
					t.Errorf("%s: status %d, %s %q, body %s", name, resp.StatusCode, web.NotConvertedHeader, resp.Header.Get(web.NotConvertedHeader), raw)
				}
				if !strings.Contains(string(raw), "com.example.Custom") {
					t.Errorf("%s: the refusal does not name the type: %s", name, raw)
				}
			}
		})
	}
}
