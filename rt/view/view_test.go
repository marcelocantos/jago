// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"sort"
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
			url += ";jsessionid=" + sessionID
		}
		return url
	}
}

// TestPetClinicPagesMatchTheJVM renders the welcome page and the error
// page for every recorded locale and session state and compares each
// with the JVM's response body, byte for byte.
func TestPetClinicPagesMatchTheJVM(t *testing.T) {
	e := petclinic(t)
	pages, err := filepath.Glob(filepath.Join(recorded, "*.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 47 {
		t.Fatalf("%d recorded pages, want 47", len(pages))
	}
	for _, page := range pages {
		name := strings.TrimSuffix(filepath.Base(page), ".html")
		t.Run(name, func(t *testing.T) {
			parts := strings.Split(name, ".") // page, locale, first|next
			want, err := os.ReadFile(page)
			if err != nil {
				t.Fatal(err)
			}
			hdr, err := os.ReadFile(strings.TrimSuffix(page, ".html") + ".hdr")
			if err != nil {
				t.Fatal(err)
			}
			view, model := "welcome", map[string]any(nil)
			switch parts[0] {
			case "oups":
				view, model = "error", map[string]any{"status": int64(500), "error": "Internal Server Error", "path": "/oups"}
			case "notfound":
				view, model = "error", map[string]any{"status": int64(404), "error": "Not Found", "path": "/nosuch"}
			}
			rc := RequestContext{Locale: parts[1]}
			if rc.Locale == "none" {
				rc.Locale = "en"
			}
			if !bytes.Contains(hdr, []byte("Content-Language: "+rc.Locale+"\n")) {
				t.Fatalf("the recording's Content-Language is not %s:\n%s", rc.Locale, hdr)
			}
			session := ""
			if m := sessionCookie.FindSubmatch(hdr); m != nil {
				session = string(m[1])
			}
			if (session != "") != (parts[2] == "first" && parts[1] != "none") {
				t.Fatalf("unexpected session state in the recording:\n%s", hdr)
			}
			rc.EncodeURL = jvmEncodeURL(session)
			var got bytes.Buffer
			if err := e.Render(&got, view, model, rc); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Errorf("differs from the JVM at byte %d:\n%s", firstDiff(got.Bytes(), want), context(got.Bytes(), want))
			}
		})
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

// TestSupportedViews pins which of PetClinic's views are inside the
// subset: the two that need no model object, and no other. The rest
// are refused by name, with the construct and its line.
func TestSupportedViews(t *testing.T) {
	e := petclinic(t)
	if n := len(e.Templates()); n != 12 {
		t.Fatalf("%d templates, want 12: %v", n, e.Templates())
	}
	var ok []string
	for _, name := range e.Templates() {
		errs := e.Check(name)
		if len(errs) == 0 {
			ok = append(ok, name)
			continue
		}
		for _, err := range errs {
			if !strings.Contains(err.Error(), "not supported") && !strings.Contains(err.Error(), "unsupported") {
				t.Errorf("%s: a refusal that does not say what is unsupported: %v", name, err)
			}
			if !regexp.MustCompile(`^[\w/]+:\d+: `).MatchString(err.Error()) {
				t.Errorf("%s: a refusal without template and line: %v", name, err)
			}
		}
		t.Logf("%s: refused, %d reasons, first: %v", name, len(errs), errs[0])
		var buf bytes.Buffer
		if err := e.Render(&buf, name, nil, RequestContext{Locale: "en"}); err == nil || buf.Len() != 0 {
			t.Errorf("%s: a refused view rendered (%d bytes, err %v)", name, buf.Len(), err)
		}
	}
	sort.Strings(ok)
	if got, want := strings.Join(ok, " "), "error fragments/layout welcome"; got != want {
		t.Errorf("supported templates: %s, want %s", got, want)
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
		if got := m.message(tc.key, tc.locale); got != tc.want {
			t.Errorf("fallback %q, %s in %s: %q, want %q", tc.fallback, tc.key, tc.locale, got, tc.want)
		}
	}
}
