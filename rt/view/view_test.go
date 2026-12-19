// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// The recordings under testdata/petclinic/recorded are responses of
// Spring PetClinic (corpus revision 1a87d298, Boot 4.2.0, Thymeleaf
// 3.1.7) on a JVM; testdata/petclinic/README.md says how they were
// made. The templates and messages beside them are that revision's.

const recorded = "testdata/petclinic/recorded"

func petclinic(t *testing.T) *Engine {
	t.Helper()
	e, err := Compile(os.DirFS("testdata/petclinic/classpath"), Options{
		MessagesBasename: "messages/messages",
		FallbackLocale:   "en_AU", // the recording JVM's default locale
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

var sessionCookie = regexp.MustCompile(`(?m)^Set-Cookie: JSESSIONID=([0-9A-F]+);`)

// jvmEncodeURL stands in for the two things the recorded application
// does to a URL a template writes, which belong to the web pack and
// are not part of this package: Spring's ResourceUrlEncodingFilter
// puts a webjar's version into its path, and Tomcat appends the
// session id while the session is new.
func jvmEncodeURL(sessionID string) func(string) string {
	webjars := map[string]string{"font-awesome": "4.7.0", "bootstrap": "5.3.9"}
	return func(url string) string {
		if rest, ok := strings.CutPrefix(url, "/webjars/"); ok {
			name, tail, _ := strings.Cut(rest, "/")
			if v, ok := webjars[name]; ok {
				url = "/webjars/" + name + "/" + v + "/" + tail
			}
		}
		if sessionID != "" {
			path, query, has := strings.Cut(url, "?")
			url = path + ";jsessionid=" + sessionID
			if has {
				url += "?" + query
			}
		}
		return url
	}
}

// errorModel is what Boot's BasicErrorController gives the error view
// for the two recorded failures.
func errorModel(status int64, reason, path string) map[string]any {
	return map[string]any{"status": status, "error": reason, "path": path}
}

// recordedPage is one response of testdata/petclinic/recorded: its
// locale, whether the request created a session, and its headers.
type recordedPage struct {
	body    []byte
	locale  string
	session string
}

func readRecorded(t *testing.T, dir, name string, status int) recordedPage {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(dir, name+".html"))
	if err != nil {
		t.Fatal(err)
	}
	hdr, err := os.ReadFile(filepath.Join(dir, name+".hdr"))
	if err != nil {
		t.Fatal(err)
	}
	if line, _, _ := strings.Cut(string(hdr), "\n"); strings.TrimSpace(line) != fmt.Sprintf("HTTP/1.1 %d", status) {
		t.Fatalf("%s: status line %q, want %d", name, line, status)
	}
	p := recordedPage{body: body}
	if m := sessionCookie.FindSubmatch(hdr); m != nil {
		p.session = string(m[1])
	}
	parts := strings.Split(name, ".")
	p.locale = parts[1]
	if p.locale == "none" {
		p.locale = "en"
	}
	return p
}

func compare(t *testing.T, e *Engine, view string, model map[string]any, rc RequestContext, want []byte) {
	t.Helper()
	var got bytes.Buffer
	if err := e.Render(&got, view, model, rc); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("differs from the JVM at byte %d:\n%s", firstDiff(got.Bytes(), want), context(got.Bytes(), want))
	}
}

// TestPetClinicPagesMatchTheJVM renders the welcome page and the error
// page (at 500 and at 404) for every recorded locale and session state
// and compares each with the JVM's response body, byte for byte. The
// cases are named here, so a recording cannot go missing unnoticed.
func TestPetClinicPagesMatchTheJVM(t *testing.T) {
	e := petclinic(t)
	states := []string{"none.first"}
	for _, locale := range []string{"de", "en", "es", "fa", "hi", "ja", "ko", "pt", "ru", "tr", "xx"} {
		states = append(states, locale+".first", locale+".next")
	}
	cases := 0
	for _, page := range []struct {
		name, view string
		status     int
		model      map[string]any
	}{
		{"welcome", "welcome", 200, nil},
		{"oups", "error", 500, errorModel(500, "Internal Server Error", "/oups")},
		{"notfound", "error", 404, errorModel(404, "Not Found", "/nosuch")},
	} {
		for _, state := range states {
			name := page.name + "." + state
			cases++
			t.Run(name, func(t *testing.T) {
				p := readRecorded(t, recorded, name, page.status)
				if (p.session != "") != (strings.HasSuffix(state, ".first") && state != "none.first") {
					t.Fatal("unexpected session state in the recording")
				}
				compare(t, e, page.view, page.model, RequestContext{Locale: p.locale, EncodeURL: jvmEncodeURL(p.session)}, p.body)
			})
		}
	}
	files, err := filepath.Glob(filepath.Join(recorded, "*.html"))
	if err != nil || len(files) != cases || cases != 69 {
		t.Fatalf("%d cases, %d recorded pages, want 69 of each (%v)", cases, len(files), err)
	}
}

const (
	edgeClasspath = "testdata/edge/classpath"
	edgeRecorded  = "testdata/edge/recorded"
)

// TestEdgeCasesMatchTheJVM compares templates written for the corners
// of the subset (testdata/edge) with what the real Thymeleaf, inside
// PetClinic, wrote for them: escaping in text and attributes, the two
// expression languages, attribute rewriting, switch, fragments, links
// and bundle fallback.
func TestEdgeCasesMatchTheJVM(t *testing.T) {
	e, err := Compile(os.DirFS(edgeClasspath), Options{
		MessagesBasename: "messages/messages",
		FallbackLocale:   "en_AU",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("page", func(t *testing.T) {
		const path = "/nosuch%26x%27y%22z%3Cw%3E"
		p := readRecorded(t, edgeRecorded, "page.en.next", 404)
		model := errorModel(404, "Not Found", path)
		model["message"] = "No static resource " + path[1:] + "."
		compare(t, e, "error", model, RequestContext{Locale: "en"}, p.body)
	})
	// owners/ownerDetails.html: loops, th:object, *{...}, inlining,
	// minimized tags and a close tag that closes nothing, over the model
	// recorded for the same request.
	models := map[string]map[string]any{}
	for _, c := range recordedViews(t) {
		models[c.name] = c.model
	}
	for name, step := range map[string]string{"owner.1.first": "en/owner-details", "owner.6.first": "en/owner-details-visits"} {
		t.Run(name, func(t *testing.T) {
			p := readRecorded(t, edgeRecorded, name, 200)
			compare(t, e, "owners/ownerDetails", models[step], RequestContext{Locale: "en"}, p.body)
		})
	}
	for _, name := range []string{
		"welcome.en.next", "welcome.en_US.first", "welcome.xx.first", "welcome.zh.first",
		"welcome.zh_HK.first", "welcome.zh_TW.first", "welcome.zh_TW_#Hant.first",
	} {
		t.Run(name, func(t *testing.T) {
			p := readRecorded(t, edgeRecorded, name, 200)
			compare(t, e, "welcome", nil, RequestContext{Locale: p.locale}, p.body)
		})
	}
}

// TestRefused lists what the subset does not model. Each template is
// refused when it is compiled, with its name and line, and renders
// nothing.
func TestRefused(t *testing.T) {
	for name, src := range map[string]string{
		"preprocessed fragment":       `<div th:replace="~{__${page}__ :: f}"></div>`,
		"preprocessed expression":     `<p th:text="${__${name}__}">x</p>`,
		"preprocessed literal":        `<p th:text="'__${name}__'">x</p>`,
		"upper case th:":              `<p TH:IF="false">x</p>`,
		"upper case th:utext":         `<p TH:UTEXT="${x}">x</p>`,
		"upper case element":          `<TH:BLOCK th:text="'x'">x</TH:BLOCK>`,
		"inlining in a comment":       `<!-- [[${n}]] -->`,
		"inlining in upper case":      `<SCRIPT>var x = [[${n}]];</SCRIPT>`,
		"subtraction":                 `<p th:text="1-2">x</p>`,
		"no-op token":                 `<p th:text="_">x</p>`,
		"leading zero":                `<p th:text="01">x</p>`,
		"quoted message key":          `<p th:text="#{'welcome'}">x</p>`,
		"plus null":                   `<p th:text="'a' + null">x</p>`,
		"lenient entity":              `<p th:text="'&copy 2'">x</p>`,
		"unknown entity":              `<p th:text="'&nosuch;'">x</p>`,
		"duplicate attribute":         `<p th:if="true" TH:IF="false">x</p>`,
		"undeclared fragment var":     `<div th:insert="${content}"></div>`,
		"recursion through itself":    `<div th:fragment="f"><div th:replace="~{:: f}"></div></div>`,
		"recursion through two":       `<div th:fragment="a"><p th:replace="~{:: b}"></p></div><div th:fragment="b"><p th:insert="~{:: a}"></p></div>`,
		"recursion through arguments": `<body th:fragment="l (c)"><div th:insert="${c}"></div></body><main><div th:insert="~{:: l (~{:: main})}"></div></main>`,
		"missing fragment":            `<div th:replace="~{:: nothing}"></div>`,
		"missing template":            `<div th:replace="~{nowhere :: x}"></div>`,
		"a th attribute on th:block":  `<th:block class="x" th:text="'y'"></th:block>`,
		"unsupported th:utext":        `<p th:utext="'x'">x</p>`,
		"unbalanced markup":           `<div><p></div></p>`,
		"iteration status":            `<p th:each="x, s : ${l}">x</p>`,
		"implicit status variable":    `<p th:each="x : ${l}" th:text="${xStat}">x</p>`,
		"iterated fragment":           `<p th:fragment="f" th:each="x : ${l}"></p><div th:replace="~{:: f}"></div>`,
		"field on a checkbox":         `<input type="checkbox" th:field="*{x}">`,
		"field on a textarea":         `<textarea th:field="*{x}"></textarea>`,
		"field on a multiple select":  `<select multiple th:field="*{x}"></select>`,
		"field with th:value":         `<input th:field="*{x}" th:value="'y'">`,
		"field of a variable":         `<input th:field="${x}">`,
		"object that is a selection":  `<div th:object="*{x}"></div>`,
		"object that is a property":   `<div th:object="${a.b}"></div>`,
		"errors not of a field":       `<p th:errors="${x}">x</p>`,
		"body in a void element":      `<input th:text="'x'">`,
		"unescaped inlining":          `<p>[(${x})]</p>`,
		"entity in inlining":          `<p>[[${x} + '&amp;']]</p>`,
		"unterminated inlining":       `<p>[[${x}</p>`,
		"unknown expression object":   `<p th:text="${#dates.format(x, 'yyyy')}">x</p>`,
		"wrong argument count":        `<p th:text="${#temporals.format(x)}">x</p>`,
		"method call":                 `<p th:text="${a.size()}">x</p>`,
		"index":                       `<p th:text="${a[0]}">x</p>`,
		"multiplication":              `<p th:text="${a * b}">x</p>`,
		"comparison outside ${}":      `<p th:if="1 > 0">x</p>`,
	} {
		t.Run(name, func(t *testing.T) {
			e, err := Compile(fstest.MapFS{"templates/v.html": {Data: []byte("\n" + src)}}, Options{})
			if err != nil {
				t.Fatal(err)
			}
			errs := e.Check("v")
			if len(errs) == 0 {
				t.Fatal("accepted")
			}
			if !regexp.MustCompile(`^v:\d+: `).MatchString(errs[0].Error()) {
				t.Errorf("no template and line: %v", errs[0])
			}
			var buf bytes.Buffer
			if err := e.Render(&buf, "v", nil, RequestContext{Locale: "en"}); err == nil || buf.Len() != 0 {
				t.Errorf("rendered %d bytes, err %v", buf.Len(), err)
			}
		})
	}
}

// TestPreprocessedValueIsText checks that a hole takes only plain
// text: a value that would change the parsed expression fails the
// rendering, and nothing is written.
func TestPreprocessedValueIsText(t *testing.T) {
	e, err := Compile(fstest.MapFS{"templates/v.html": {Data: []byte(`<a th:href="@{__${link}__}">x</a>`)}}, Options{})
	if err != nil || len(e.Check("v")) > 0 {
		t.Fatal(err, e.Check("v"))
	}
	for _, link := range []any{"/x(y=1)", "${secret}", "'/x'", "__x__", "javascript:alert(1)", "//host/x", nil} {
		var buf bytes.Buffer
		if err := e.Render(&buf, "v", map[string]any{"link": link}, RequestContext{Locale: "en"}); err == nil || buf.Len() != 0 {
			t.Errorf("%v: rendered %q, err %v", link, buf.String(), err)
		}
	}
}

func firstDiff(a, b []byte) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return i
		}
	}
	return min(len(a), len(b))
}

func context(got, want []byte) string {
	i := firstDiff(got, want)
	lo := max(0, i-120)
	cut := func(b []byte) string { return string(b[lo:min(len(b), i+120)]) }
	return "--- got\n" + cut(got) + "\n--- want\n" + cut(want)
}

// TestSupportedViews pins that all twelve of PetClinic's templates are
// inside the subset.
func TestSupportedViews(t *testing.T) {
	e := petclinic(t)
	want := []string{
		"error", "fragments/inputField", "fragments/layout", "fragments/selectField",
		"owners/createOrUpdateOwnerForm", "owners/findOwners", "owners/ownerDetails", "owners/ownersList",
		"pets/createOrUpdatePetForm", "pets/createOrUpdateVisitForm", "vets/vetList", "welcome",
	}
	if got := e.Templates(); !slices.Equal(got, want) {
		t.Fatalf("templates %v, want %v", got, want)
	}
	for _, name := range want {
		if errs := e.Check(name); len(errs) != 0 {
			t.Errorf("%s: refused: %v", name, errs)
		}
	}
}

// TestSeededFaultsDiffer changes one thing at a time in what the
// renderer is given and checks the page no longer equals the JVM's:
// the comparison notices each.
func TestSeededFaultsDiffer(t *testing.T) {
	want, err := os.ReadFile(filepath.Join(recorded, "welcome.de.next.html"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(dir string, into fstest.MapFS) {
		err := filepath.Walk(filepath.Join("testdata/petclinic/classpath", dir), func(p string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			data, err := os.ReadFile(p)
			rel, _ := filepath.Rel("testdata/petclinic/classpath", p)
			into[filepath.ToSlash(rel)] = &fstest.MapFile{Data: data}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	faults := map[string]struct {
		edit   func(fs fstest.MapFS)
		locale string
	}{
		"none": {func(fstest.MapFS) {}, "de"},
		"one space of whitespace": {func(fs fstest.MapFS) {
			f := fs["templates/fragments/layout.html"]
			f.Data = bytes.Replace(f.Data, []byte("<nav class"), []byte("<nav  class"), 1)
		}, "de"},
		"a message from another locale": {func(fstest.MapFS) {}, "es"},
		"a message changed": {func(fs fstest.MapFS) {
			f := fs["messages/messages_de.properties"]
			f.Data = bytes.Replace(f.Data, []byte("welcome="), []byte("welcome=x"), 1)
		}, "de"},
		"a markup character in a message": {func(fs fstest.MapFS) {
			f := fs["messages/messages_de.properties"]
			f.Data = bytes.Replace(f.Data, []byte("welcome="), []byte("welcome=<b>"), 1)
		}, "de"},
	}
	for name, fault := range faults {
		t.Run(name, func(t *testing.T) {
			fs := fstest.MapFS{}
			read("templates", fs)
			read("messages", fs)
			fault.edit(fs)
			e, err := Compile(fs, Options{MessagesBasename: "messages/messages", FallbackLocale: "en_AU"})
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := e.Render(&got, "welcome", nil, RequestContext{Locale: fault.locale, EncodeURL: jvmEncodeURL("")}); err != nil {
				t.Fatal(err)
			}
			if same := bytes.Equal(got.Bytes(), want); same != (name == "none") {
				t.Errorf("equal to the JVM's page: %v", same)
			}
			if name == "a markup character in a message" && !bytes.Contains(got.Bytes(), []byte("<h2>&lt;b&gt;")) {
				t.Errorf("th:text did not escape the message")
			}
		})
	}
}

func TestMessagesFallBack(t *testing.T) {
	fs := fstest.MapFS{
		"m.properties":    {Data: []byte("a=base a\nb = base b \nc:base\\u00e9\n# note\nd=one \\\n   two\n")},
		"m_de.properties": {Data: []byte("a=de a\n")},
		"m_en.properties": {Data: []byte("b=en b\n")},
	}
	for _, tc := range []struct{ fallback, key, locale, want string }{
		{"en_AU", "a", "de", "de a"},
		{"en_AU", "b", "de", "base b "},
		{"en_AU", "b", "de_AT", "base b "},
		{"en_AU", "b", "xx", "en b"},
		{"", "b", "xx", "base b "},
		{"en_AU", "c", "de", "baseé"},
		{"en_AU", "d", "de", "one two"},
		{"en_AU", "z", "de", "??z_de??"},
	} {
		m, err := loadMessages(fs, "m", tc.fallback)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := m.message(tc.key, tc.locale); err != nil || got != tc.want {
			t.Errorf("fallback %q, %s in %s: %q, want %q", tc.fallback, tc.key, tc.locale, got, tc.want)
		}
	}
}
