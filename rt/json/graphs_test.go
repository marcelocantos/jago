// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package json_test

import (
	stdjson "encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/jsontest"
	"github.com/marcelocantos/jago/rt/json/jsontest/recorder"
	"github.com/marcelocantos/jago/rt/json/witness"
)

// graph is an object graph the recorder builds itself (graphs.txt) and
// writes through Spring's converter: one that refers to itself, or is
// deeper than the nesting limit. They cannot come from JSON, so the Go
// side builds the same graphs here.
func graph(name string) (typ string, v any) {
	cyc := func(n string) *recorder.Cyc { return &recorder.Cyc{Name: n} }
	switch name {
	case "self":
		a := cyc("a")
		a.Self = a
		return "recorder.json.Cyc", a
	case "self-below":
		root, a := cyc("root"), cyc("a")
		a.Self = a
		root.Next = a
		return "recorder.json.Cyc", root
	case "self-below-2":
		root, mid, a := cyc("root"), cyc("mid"), cyc("a")
		a.Self = a
		mid.Next = a
		root.Next = mid
		return "recorder.json.Cyc", root
	case "two-cycle":
		a, b := cyc("a"), cyc("b")
		a.Next, b.Next = b, a
		return "recorder.json.Cyc", a
	case "three-cycle":
		a, b, c := cyc("a"), cyc("b"), cyc("c")
		a.Next, b.Next, c.Next = b, c, a
		return "recorder.json.Cyc", a
	case "map-cycle":
		m := jsontest.LinkedMap("k", jsontest.Ptr(int32(1)))
		m.Put("self", m)
		return "java.util.Map<java.lang.String,java.lang.Object>", m
	case "map-holds-cycle":
		a := cyc("a")
		a.Self = a
		return "java.util.Map<java.lang.String,java.lang.Object>", jsontest.LinkedMap("first", jsontest.Ptr(int32(1)), "bean", a)
	case "list-cycle":
		l := jsontest.List("x")
		l.Elems = append(l.Elems, l)
		return "java.util.List<java.lang.Object>", l
	case "node-self-in-list":
		n := &recorder.Node{Name: "n"}
		n.Children = jsontest.List(n)
		return "recorder.json.Node", n
	case "node-self-in-list-deep":
		root, n := &recorder.Node{Name: "root"}, &recorder.Node{Name: "n"}
		n.Children = jsontest.List(n)
		root.Children = jsontest.List(&recorder.Node{}, n)
		return "recorder.json.Node", root
	}
	if rest, ok := strings.CutPrefix(name, "chain-"); ok {
		var n int
		for _, c := range rest {
			n = n*10 + int(c-'0')
		}
		var head *recorder.Cyc
		for i := 0; i < n; i++ {
			head = &recorder.Cyc{Name: "n" + strconv.Itoa(i), Next: head}
		}
		return "recorder.json.Cyc", head
	}
	panic("no graph " + name)
}

type graphOutcome struct {
	OK           bool    `json:"ok"`
	Text         string  `json:"text"`
	Exception    string  `json:"exception"`
	Message      string  `json:"message"`
	Cause        *string `json:"cause"`
	CauseMessage *string `json:"causeMessage"`
	Root         string  `json:"root"`
	RootMessage  string  `json:"rootMessage"`
}

// TestGraphsFailAsJacksonDoes: the self-referencing and the too-deep
// graphs fail the write with Jackson's exception: its class, its
// message (the reference chain included), the class and message of its
// root, and what Spring makes of it, on Jackson 2 and Jackson 3.
func TestGraphsFailAsJacksonDoes(t *testing.T) {
	dirs, _ := filepath.Glob("testdata/fixtures/boot-*/graphs")
	if len(dirs) < 2 {
		t.Fatalf("graph recordings: %v", dirs)
	}
	for _, dir := range dirs {
		line := filepath.Base(filepath.Dir(dir))
		t.Run(line, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(dir, "graphs.json"))
			if err != nil {
				t.Fatal(err)
			}
			var f struct {
				Graphs []struct {
					ID    string       `json:"id"`
					Graph string       `json:"graph"`
					Write graphOutcome `json:"write"`
				} `json:"graphs"`
			}
			if err := stdjson.Unmarshal(data, &f); err != nil {
				t.Fatal(err)
			}
			dump, err := witness.Load(filepath.Join(dir, "witness-json.json"))
			if err != nil {
				t.Fatal(err)
			}
			built, err := witness.Build(dump, jsontest.JDK(), recorder.Accessors())
			if err != nil {
				t.Fatal(err)
			}
			mapper, err := json.NewMapper(built.Config)
			if err != nil {
				t.Fatal(err)
			}
			failures := 0
			for _, g := range f.Graphs {
				typ, v := graph(g.Graph)
				out, err := mapper.Write(built.Types[typ], v)
				want := g.Write
				if want.OK {
					if err != nil || string(out) != want.Text {
						t.Errorf("%s: Jackson writes %.60s...; got %q, %v", g.Graph, want.Text, truncate(string(out)), err)
					}
					continue
				}
				failures++
				we, ok := err.(*json.WriteError)
				if !ok {
					t.Errorf("%s: Jackson fails (%s); got %q, %v", g.Graph, deref(want.CauseMessage), truncate(string(out)), err)
					continue
				}
				spring := "Could not write JSON: " + we.Message
				if we.Class == json.ClassDefinition {
					spring = "Type definition error: " + we.Message
				}
				switch {
				case we.JacksonClass() != deref(want.Cause):
					t.Errorf("%s: Jackson throws %s; got %s", g.Graph, deref(want.Cause), we.JacksonClass())
				case we.JacksonMessage() != deref(want.CauseMessage):
					t.Errorf("%s: Jackson's message\n  %s\ngot\n  %s", g.Graph, truncate(deref(want.CauseMessage)), truncate(we.JacksonMessage()))
				case we.RootClass() != want.Root || we.RootMessage() != want.RootMessage:
					t.Errorf("%s: Jackson's root is %s: %s\ngot %s: %s", g.Graph, want.Root, truncate(want.RootMessage), we.RootClass(), truncate(we.RootMessage()))
				case spring != want.Message:
					t.Errorf("%s: Spring's message %q; got %q", g.Graph, want.Message, spring)
				}
			}
			t.Logf("%s: %d graphs, %d fail", line, len(f.Graphs), failures)
		})
	}
}

func truncate(s string) string {
	if len(s) > 300 {
		return s[:150] + " ... " + s[len(s)-150:]
	}
	return s
}
