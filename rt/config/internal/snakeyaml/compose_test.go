// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package snakeyaml

import (
	"errors"
	"strings"
	"testing"
)

func mustCompose(t *testing.T, in string, opts *Options) []*Node {
	t.Helper()
	docs, err := ComposeAll([]byte(in), opts)
	if err != nil {
		t.Fatalf("%q: %v", in, err)
	}
	return docs
}

func TestAliasSharesNode(t *testing.T) {
	docs := mustCompose(t, "a: &x [1]\nb: *x\nc: &r {self: *r}\n", nil)
	m := docs[0]
	if m.Pairs[0].Value != m.Pairs[1].Value {
		t.Error("alias is not the anchor's node")
	}
	if m.Pairs[0].Value.Anchor != "x" || m.Pairs[0].Value.TwoSteps {
		t.Errorf("anchor node: %+v", m.Pairs[0].Value)
	}
	r := m.Pairs[2].Value
	if r.Pairs[0].Value != r || !r.TwoSteps {
		t.Errorf("recursive alias: %+v", r)
	}
}

func TestEmptyDocuments(t *testing.T) {
	if docs := mustCompose(t, "", nil); len(docs) != 0 {
		t.Errorf("empty input: %d documents", len(docs))
	}
	if docs := mustCompose(t, "# only a comment\n", nil); len(docs) != 0 {
		t.Errorf("comment only: %d documents", len(docs))
	}
	docs := mustCompose(t, "---\n---\n", nil)
	if len(docs) != 2 {
		t.Fatalf("two empty documents: got %d", len(docs))
	}
	for _, d := range docs {
		if d.Kind != ScalarNode || d.Tag != "tag:yaml.org,2002:null" || d.Value != "" || d.Style != 0 {
			t.Errorf("empty document: %+v", d)
		}
	}
}

func TestSurrogateEscapes(t *testing.T) {
	docs := mustCompose(t, `["😀", "\uD83D", "\uDE00", "\uD83Dx"]`, nil)
	var got []string
	for _, n := range docs[0].Items {
		got = append(got, n.Value)
	}
	want := []string{"😀", "�", "�", "�x"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPartialResultsAndErrorType(t *testing.T) {
	docs, err := ComposeAll([]byte("a: 1\n---\nb: *nope\n"), nil)
	var e *Error
	if !errors.As(err, &e) || e.Class != "ComposerException" || e.Problem != "found undefined alias nope" {
		t.Fatalf("error: %v", err)
	}
	if !e.HasProblemMark || e.Line != 2 || e.Column != 3 {
		t.Errorf("mark: %+v", e)
	}
	if len(docs) != 1 || docs[0].Pairs[0].Key.Value != "a" {
		t.Errorf("documents before the error: %v", docs)
	}
}

func TestResolverTags(t *testing.T) {
	const prefix = "tag:yaml.org,2002:"
	cases := []struct{ in, tag string }{
		{"x", "str"}, {"~", "null"}, {"null", "null"}, {"", "null"}, {"yes", "bool"}, {"Off", "bool"}, {"0", "int"},
		{"0x1F", "int"}, {"0b_1", "int"}, {"1:30", "int"}, {"1_000", "int"}, {"1.5", "float"}, {".inf", "float"},
		{".NaN", "float"}, {"1e3", "float"}, {"<<", "merge"}, {"=", "str"}, {"2001-12-14", "str"},
	}
	for _, c := range cases {
		docs := mustCompose(t, "- "+c.in+"\n", nil)
		if got := docs[0].Items[0].Tag; got != prefix+c.tag {
			t.Errorf("%q resolved to %s, want %s", c.in, got, c.tag)
		}
	}
	// With the standard resolver timestamps resolve; Boot's drops them.
	if got := mustCompose(t, "2001-12-14", &Options{ImplicitTimestamps: true})[0].Tag; got != prefix+"timestamp" {
		t.Errorf("timestamp: %s", got)
	}
	if got := mustCompose(t, "2001-12-14", nil)[0].Tag; got != prefix+"str" {
		t.Errorf("no timestamp: %s", got)
	}
	// Quoted scalars are never resolved; "!" forces resolution.
	if got := mustCompose(t, `["1", ! "1"]`, nil)[0]; got.Items[0].Tag != prefix+"str" || got.Items[1].Tag != prefix+"int" {
		t.Errorf("quoted: %+v %+v", got.Items[0], got.Items[1])
	}
}

// TestDefaultLimits pins the zero Options to SnakeYAML's LoaderOptions
// defaults. The expected texts were produced by SnakeYAML 2.7 (the
// "defaults" dumper profile and the one-off 3 MB runs in README.md).
func TestDefaultLimits(t *testing.T) {
	deep := func(n int) string { return strings.Repeat("[", n) + strings.Repeat("]", n) }
	if _, err := ComposeAll([]byte(deep(51)), nil); err != nil {
		t.Errorf("51 nested: %v", err)
	}
	_, err := ComposeAll([]byte(deep(52)), nil)
	if err == nil || err.(*Error).Problem != "Nesting Depth exceeded max 50" {
		t.Errorf("52 nested: %v", err)
	}

	const limit = 3 * 1024 * 1024
	if _, err := ComposeAll([]byte("a: "+strings.Repeat("x", limit-100)+"\n"), nil); err != nil {
		t.Errorf("just under the code point limit: %v", err)
	}
	_, err = ComposeAll([]byte("a: "+strings.Repeat("x", limit+10)+"\n"), nil)
	if err == nil || err.(*Error).Problem != "The incoming YAML document exceeds the limit: 3145728 code points." {
		t.Errorf("over the code point limit: %v", err)
	}
	// The count restarts with each document.
	multi := strings.Repeat("---\na: "+strings.Repeat("x", 2*1024*1024)+"\n", 3)
	if docs, err := ComposeAll([]byte(multi), nil); err != nil || len(docs) != 3 {
		t.Errorf("three 2 MB documents: %d, %v", len(docs), err)
	}

	aliases := "z: &a [x]\n" + strings.Repeat("k: *a\n", 50)
	if _, err := ComposeAll([]byte(aliases), nil); err != nil {
		t.Errorf("50 collection aliases: %v", err)
	}
	_, err = ComposeAll([]byte(aliases+"j: *a\n"), nil)
	if err == nil || err.(*Error).Problem != "Number of aliases for non-scalar nodes exceeds the specified max=50" {
		t.Errorf("51 collection aliases: %v", err)
	}
}
