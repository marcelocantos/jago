// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package view

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// testdata/petclinic/views holds, for each step of cases.json in each of
// its locales, what PetClinic on a JVM did: the view it chose, the model
// it gave the view, the errors it bound and the response it sent. The
// recorder is internal/witness/views.go.

const viewsRecorded = "testdata/petclinic/views"

type viewRecord struct {
	View       string                     `json:"view"`
	Locale     string                     `json:"locale"`
	NewSession bool                       `json:"new_session"`
	Model      map[string]any             `json:"model"`
	Errors     map[string][]recordedError `json:"errors"`
}

type recordedError struct {
	Field          string   `json:"field"`
	Rejected       any      `json:"rejected"`
	BindingFailure bool     `json:"binding_failure"`
	Codes          []string `json:"codes"`
	Arguments      int      `json:"arguments"`
	Default        *string  `json:"default"`
}

// recordedBean is an application object as the recorder wrote it.
type recordedBean struct {
	str      string
	props    map[string]any
	patterns map[string]string
	printed  *string
}

func (b *recordedBean) Property(name string) (any, bool) {
	v, ok := b.props[name]
	return v, ok
}

func (b *recordedBean) String() string { return b.str }

func (b *recordedBean) DatePattern(property string) (string, bool) {
	p, ok := b.patterns[property]
	return p, ok
}

func (b *recordedBean) Print() (string, bool) {
	if b.printed == nil {
		return "", false
	}
	return *b.printed, true
}

// opaque is a model value the recorder could not take apart; rendering
// refuses one it reads.
type opaque string

func modelValue(t *testing.T, v any) any {
	t.Helper()
	switch v := v.(type) {
	case nil, string, bool:
		return v
	case json.Number:
		n, err := strconv.ParseInt(v.String(), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	case map[string]any:
		if d, ok := v["date"].(string); ok {
			parts := strings.Split(d, "-")
			n := [3]int{}
			for i := range n {
				n[i], _ = strconv.Atoi(parts[i])
			}
			return LocalDate{n[0], n[1], n[2]}
		}
		if l, ok := v["list"].([]any); ok {
			out := make([]any, len(l))
			for i, x := range l {
				out[i] = modelValue(t, x)
			}
			return out
		}
		if class, ok := v["opaque"].(string); ok {
			return opaque(class)
		}
		if _, ok := v["bean"].(string); ok {
			b := &recordedBean{str: v["str"].(string), props: map[string]any{}, patterns: map[string]string{}}
			for name, x := range v["props"].(map[string]any) {
				b.props[name] = modelValue(t, x)
			}
			patterns, _ := v["patterns"].(map[string]any)
			for name, x := range patterns {
				b.patterns[name] = x.(string)
			}
			if s, ok := v["printed"].(string); ok {
				b.printed = &s
			}
			return b
		}
	}
	t.Fatalf("a recorded value %#v", v)
	return nil
}

// viewCase is one recorded response that carries a view.
type viewCase struct {
	name   string // locale/step
	record viewRecord
	model  map[string]any
	rc     RequestContext
	body   []byte
}

func recordedViews(t *testing.T) []viewCase {
	t.Helper()
	var steps struct {
		Locales []string
		Steps   []struct{ Name string }
	}
	data, err := os.ReadFile("testdata/petclinic/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &steps); err != nil {
		t.Fatal(err)
	}
	var out []viewCase
	for _, locale := range steps.Locales {
		dir := filepath.Join(viewsRecorded, locale)
		session := ""
		for _, step := range steps.Steps {
			name := locale + "/" + step.Name
			hdr, err := os.ReadFile(filepath.Join(dir, step.Name+".hdr"))
			if err != nil {
				t.Fatal(err)
			}
			if m := sessionCookie.FindSubmatch(hdr); m != nil {
				session = string(m[1])
			}
			// A redirect sends no page.
			if status := strings.Fields(string(hdr))[1]; status == "302" {
				continue
			}
			c := viewCase{name: name}
			data, err := os.ReadFile(filepath.Join(dir, step.Name+".json"))
			if err != nil {
				t.Fatal(err)
			}
			d := json.NewDecoder(bytes.NewReader(data))
			d.UseNumber()
			if err := d.Decode(&c.record); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			if c.body, err = os.ReadFile(filepath.Join(dir, step.Name+".html")); err != nil {
				t.Fatal(err)
			}
			c.model = map[string]any{}
			for k, v := range c.record.Model {
				c.model[k] = modelValue(t, v)
			}
			for object, errs := range c.record.Errors {
				br := &BindingResult{}
				for _, e := range errs {
					var rejected any
					if e.Rejected != nil {
						rejected = modelValue(t, e.Rejected)
					}
					br.Errors = append(br.Errors, BindingError{
						Field: e.Field, Rejected: rejected, BindingFailure: e.BindingFailure,
						Codes: e.Codes, Arguments: e.Arguments, Default: e.Default,
					})
				}
				c.model[BindingResultPrefix+object] = br
			}
			id := ""
			if c.record.NewSession {
				id = session
			}
			c.rc = RequestContext{Locale: c.record.Locale, EncodeURL: jvmEncodeURL(id)}
			out = append(out, c)
		}
	}
	return out
}

// TestRecordedViewsMatchTheJVM renders every model recorded from
// PetClinic and compares each with the response the JVM sent, byte for
// byte. How many pages each view has is pinned, so a recording cannot go
// missing unnoticed.
func TestRecordedViewsMatchTheJVM(t *testing.T) {
	e := petclinic(t)
	views := map[string]int{}
	for _, c := range recordedViews(t) {
		views[c.record.View]++
		t.Run(c.name, func(t *testing.T) {
			compare(t, e, c.record.View, c.model, c.rc, c.body)
		})
	}
	want := map[string]int{
		"error": 6, "owners/createOrUpdateOwnerForm": 18, "owners/findOwners": 9,
		"owners/ownerDetails": 15, "owners/ownersList": 9, "pets/createOrUpdatePetForm": 24,
		"pets/createOrUpdateVisitForm": 18, "vets/vetList": 6, "welcome": 3,
	}
	if !maps.Equal(views, want) {
		t.Errorf("recorded pages per view %v, want %v", slices.Collect(maps.Keys(views)), want)
		t.Log(views)
	}
}
