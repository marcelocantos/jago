// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package form_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/form"
	"github.com/marcelocantos/jago/rt/java"
	rtjson "github.com/marcelocantos/jago/rt/json"
)

type jvmError struct {
	Field          string   `json:"field"`
	Rejected       any      `json:"rejectedValue"`
	BindingFailure bool     `json:"bindingFailure"`
	Code           string   `json:"code"`
	Codes          []string `json:"codes"`
	Default        *string  `json:"defaultMessage"`
	Message        *string  `json:"message"`
}

type jvmEvent struct {
	Event          string         `json:"event"`
	Name           string         `json:"name"`
	Value          map[string]any `json:"value"`
	ObjectName     string         `json:"objectName"`
	AllowedFields  []string       `json:"allowedFields"`
	Locale         string         `json:"locale"`
	Beans          []map[string]any
	BindingResults []struct {
		ObjectName string     `json:"objectName"`
		Errors     []jvmError `json:"errors"`
		Suppressed []string   `json:"suppressedFields"`
	} `json:"bindingResults"`
}

type recording struct {
	Name    string
	Request struct {
		Method, Path string
		Body         *string
	}
	Status int
	Seen   struct {
		Headers [][2]string
		URIVars map[string]string
	}
	Events []jvmEvent
	page   string
}

func load(t testing.TB) ([]*recording, string) {
	t.Helper()
	var meta struct {
		Today string
		Cases int
	}
	read := func(path string, v any) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, v); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	read("testdata/petclinic/meta.json", &meta)
	files, err := filepath.Glob("testdata/petclinic/recorded/*.json")
	if err != nil || len(files) != meta.Cases {
		t.Fatalf("%d recorded cases, meta.json says %d: %v", len(files), meta.Cases, err)
	}
	var out []*recording
	for _, f := range files {
		r := &recording{Name: strings.TrimSuffix(filepath.Base(f), ".json")}
		read(f, r)
		if page, err := os.ReadFile(strings.TrimSuffix(f, ".json") + ".html"); err == nil {
			r.page = string(page)
		}
		out = append(out, r)
	}
	return out, meta.Today
}

func (r *recording) event(kind, name string) *jvmEvent {
	for i := range r.Events {
		e := &r.Events[i]
		if e.Event == kind && (name == "" || e.Name == name) {
			return e
		}
	}
	return nil
}

func (r *recording) input(t testing.TB) form.Input {
	t.Helper()
	_, query, _ := strings.Cut(r.Request.Path, "?")
	params, err := url.ParseQuery(query)
	if err != nil {
		t.Fatal(err)
	}
	if r.Request.Body != nil {
		body, err := url.ParseQuery(*r.Request.Body)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range body {
			params[k] = append(params[k], v...)
		}
	}
	in := form.Input{Params: params, URIVars: r.Seen.URIVars}
	for _, h := range r.Seen.Headers {
		// The recording holds the server's decoding; the binder takes
		// the bytes.
		raw := make([]byte, 0, len(h[1]))
		for _, c := range h[1] {
			if c > 0xFF {
				t.Fatalf("%s: header %s was not read as ISO-8859-1", r.Name, h[0])
			}
			raw = append(raw, byte(c))
		}
		in.Headers = append(in.Headers, form.Header{Name: h[0], Value: string(raw)})
		if strings.EqualFold(h[0], "content-type") {
			in.ContentType = h[1]
		}
	}
	return in
}

func text(m map[string]any, k string) *string {
	if s, ok := m[k].(string); ok {
		return &s
	}
	return nil
}

func number(m map[string]any, k string) *int {
	if f, ok := m[k].(float64); ok {
		n := int(f)
		return &n
	}
	return nil
}

func (a *app) owner(t testing.TB, m map[string]any) *Owner {
	o := &Owner{ID: number(m, "id"), FirstName: text(m, "firstName"), LastName: text(m, "lastName"),
		Address: text(m, "address"), City: text(m, "city"), Telephone: text(m, "telephone")}
	pets, _ := m["pets"].([]any)
	for _, p := range pets {
		o.Pets = append(o.Pets, a.pet(t, p.(map[string]any)))
	}
	return o
}

func (a *app) pet(t testing.TB, m map[string]any) *Pet {
	p := &Pet{ID: number(m, "id"), Name: text(m, "name")}
	if s := text(m, "birthDate"); s != nil {
		p.BirthDate = a.parseDate(t, *s)
	}
	if s := text(m, "type"); s != nil {
		p.Type = &PetType{*s}
	}
	return p
}

// snapshot is a model object as the recorder writes one.
func (a *app) snapshot(v any) map[string]any {
	m := map[string]any{}
	put := func(k string, v *string) {
		if v == nil {
			m[k] = nil
		} else {
			m[k] = *v
		}
	}
	id := func(v *int) {
		if v == nil {
			m["id"] = nil
		} else {
			m["id"] = float64(*v)
		}
	}
	switch x := v.(type) {
	case *Owner:
		m["class"] = pkg + "Owner"
		id(x.ID)
		put("firstName", x.FirstName)
		put("lastName", x.LastName)
		put("address", x.Address)
		put("city", x.City)
		put("telephone", x.Telephone)
		pets := []any{}
		for _, p := range x.Pets {
			pets = append(pets, a.snapshot(p))
		}
		m["pets"] = pets
	case *Pet:
		m["class"] = pkg + "Pet"
		id(x.ID)
		put("name", x.Name)
		m["birthDate"], m["type"] = nil, nil
		if x.BirthDate != nil {
			m["birthDate"] = a.dateText(x.BirthDate)
		}
		if x.Type != nil {
			m["type"] = x.Type.Name
		}
	case *Visit:
		m["class"] = pkg + "Visit"
		id(x.ID)
		put("description", x.Description)
		m["date"] = nil
		if x.Date != nil {
			m["date"] = a.dateText(x.Date)
		}
	}
	return m
}

func (a *app) dateText(d any) string {
	format, err := rtjson.CompilePattern("uuuu-MM-dd")
	if err != nil {
		panic(err)
	}
	s, derr := format.FormatDate(a.jdk.LocalDate.Parts(d))
	if derr != nil {
		panic(derr)
	}
	return s
}

// rejected is an error's rejected value as the recorder writes one.
func (a *app) rejected(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case string:
		return x
	case []string:
		return map[string]any{"class": "java.util.ArrayList", "text": "[" + strings.Join(x, ", ") + "]"}
	case *PetType:
		return map[string]any{"class": pkg + "PetType", "text": x.Name}
	default:
		return map[string]any{"class": "java.time.LocalDate", "text": a.dateText(x)}
	}
}

var beanCodes = []string{"NotBlank", "Size", "Pattern"}

// unordered sorts the Bean Validation errors among themselves: the JVM
// lists them in a different order from one request to the next.
func unordered(errs []string, code []string) []string {
	var at []int
	var held []string
	for i, c := range code {
		if slices.Contains(beanCodes, c) {
			at, held = append(at, i), append(held, errs[i])
		}
	}
	slices.Sort(held)
	for i, k := range at {
		errs[k] = held[i]
	}
	return errs
}

func canonical(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}

// compareErrors compares a Result with the JVM's BindingResult.
func (a *app) compareErrors(res *form.Result, want []jvmError) error {
	var got, exp, gotCodes, expCodes []string
	for _, e := range res.Errors {
		message, err := res.Message(e)
		if err != nil {
			return err
		}
		got = append(got, canonical(jvmError{Field: e.Field, Rejected: a.rejected(e.Rejected), BindingFailure: e.BindingFailure,
			Code: e.Code, Codes: e.Codes, Default: e.Default, Message: &message}))
		gotCodes = append(gotCodes, e.Code)
	}
	for _, e := range want {
		exp = append(exp, canonical(e))
		expCodes = append(expCodes, e.Code)
	}
	got, exp = unordered(got, gotCodes), unordered(exp, expCodes)
	if !slices.Equal(got, exp) {
		return fmt.Errorf("errors:\n go  %s\n jvm %s", strings.Join(got, "\n     "), strings.Join(exp, "\n     "))
	}
	return nil
}

// oddPaths are the recorded requests with a disallowed name Spring
// rewrites or omits in getSuppressedFields, which rt/form refuses.
var oddPaths = []string{"owner-new-name-b", "owner-new-name-c", "owner-new-name-d",
	"owner-new-name-j", "owner-new-name-k", "owner-new-name-l"}

// bound is one request replayed: the model objects and their results.
type bound struct {
	results []*form.Result
	objects []any
}

var petPath = regexp.MustCompile(`^/owners/\d+/pets/(new|\d+/edit)$`)

// replay runs the request through the translated handler, comparing at
// entry to the handler and on leaving it.
func (a *app) replay(t testing.TB, r *recording) (*bound, error) {
	t.Helper()
	enter, exit := r.event("enter", ""), r.event("exit", "")
	if enter == nil || exit == nil {
		return nil, errors.New("no handler ran")
	}
	if types := r.event("modelAttribute", "types"); types != nil {
		a.types = nil
		for _, n := range strings.Split(strings.Trim(types.Value["text"].(string), "[]"), ", ") {
			a.types = append(a.types, &PetType{n})
		}
	}
	allowed := map[string][]string{}
	for _, e := range r.Events {
		if e.Event == "initBinder" {
			allowed[e.ObjectName] = e.AllowedFields
		}
	}
	in := r.input(t)
	b := &bound{}
	bind := func(binder form.Binder, target any) (*form.Result, error) {
		if got := allowed[binder.Name]; got != nil && !slices.Equal(got, binder.Allowed) {
			return nil, fmt.Errorf("allowed fields of %s: go %v, jvm %v", binder.Name, binder.Allowed, got)
		}
		res, err := a.env.Bind(binder, target, in, enter.Locale)
		if err != nil {
			return nil, err
		}
		b.results, b.objects = append(b.results, res), append(b.objects, target)
		return res, nil
	}
	// The result the handler has a BindingResult parameter for is last.
	var handle func()
	path, _, _ := strings.Cut(r.Request.Path, "?")
	switch {
	case strings.HasSuffix(path, "/visits/new"):
		owner := a.owner(t, enter.Beans[0])
		if _, err := bind(form.Binder{Name: "owner", Class: a.classes["Owner"], Allowed: []string{"date", "description"}}, owner); err != nil {
			return nil, err
		}
		m := r.event("modelAttribute", "visit").Value
		visit := &Visit{ID: number(m, "id"), Description: text(m, "description")}
		if s := text(m, "date"); s != nil {
			visit.Date = a.parseDate(t, *s)
		}
		res, err := bind(a.visitBinder(), visit)
		if err != nil {
			return nil, err
		}
		handle = func() { a.processVisit(visit, res) }
	case petPath.MatchString(path):
		owner := a.owner(t, r.event("modelAttribute", "owner").Value)
		if _, err := bind(a.ownerBinder(false), owner); err != nil {
			return nil, err
		}
		if r.Request.Method == "GET" {
			handle = func() {}
			break
		}
		pet := a.pet(t, r.event("modelAttribute", "pet").Value)
		res, err := bind(a.petBinder(), pet)
		if err != nil {
			return nil, err
		}
		handle = func() {
			if strings.HasSuffix(path, "/new") {
				a.processPetCreation(owner, pet, res)
			} else {
				a.processPetUpdate(owner, pet, res)
			}
		}
	default:
		owner := a.owner(t, r.event("modelAttribute", "owner").Value)
		res, err := bind(a.ownerBinder(r.Request.Method == "POST"), owner)
		if err != nil {
			return nil, err
		}
		handle = func() {
			switch {
			case r.Request.Method == "GET":
				a.processFind(owner, res)
			case strings.HasSuffix(path, "/edit"):
				id, _ := strconv.Atoi(r.Seen.URIVars["ownerId"])
				a.processOwnerUpdate(owner, res, id)
			}
		}
	}

	check := func(at string, e *jvmEvent) error {
		if len(e.BindingResults) > 0 {
			res := b.results[len(b.results)-1]
			if res.Name != e.BindingResults[0].ObjectName {
				return fmt.Errorf("%s: object %s, jvm %s", at, res.Name, e.BindingResults[0].ObjectName)
			}
			if err := a.compareErrors(res, e.BindingResults[0].Errors); err != nil {
				return fmt.Errorf("%s: %w", at, err)
			}
			got, err := res.SuppressedFields()
			jvm := slices.Clone(e.BindingResults[0].Suppressed)
			slices.Sort(jvm)
			var refusal *form.NotImplementedError
			switch odd := slices.Contains(oddPaths, r.Name); {
			case odd && errors.As(err, &refusal):
				a.tally[at+": suppressed fields refused"]++
			case err != nil:
				return fmt.Errorf("%s: %w", at, err)
			case odd:
				return fmt.Errorf("%s: suppressed fields of an odd path not refused: %q", at, got)
			case !slices.Equal(got, jvm):
				return fmt.Errorf("%s: suppressed fields: go %q, jvm %q", at, got, jvm)
			default:
				a.tally[at+": suppressed lists compared"]++
			}
		} else if strings.Contains(path, "/pets/new") && r.Request.Method == "POST" {
			return fmt.Errorf("%s: no BindingResult recorded", at)
		}
		if at == "exit" {
			// By now a successful handler has saved: ids and new pets are
			// the persistence layer's doing.
			return nil
		}
		for _, want := range e.Beans {
			i := slices.IndexFunc(b.objects, func(o any) bool { return a.snapshot(o)["class"] == want["class"] })
			if i < 0 {
				continue // the handler's Pet of a GET is not bound
			}
			if got, exp := canonical(a.snapshot(b.objects[i])), canonical(want); got != exp {
				return fmt.Errorf("%s: bound object:\n go  %s\n jvm %s", at, got, exp)
			}
		}
		return nil
	}
	if err := check("enter", enter); err != nil {
		return nil, err
	}
	handle()
	return b, check("exit", exit)
}

var (
	inputValue = regexp.MustCompile(`<input[^>]*\sname="(\w+)" value="([^"]*)"`)
	inputTag   = regexp.MustCompile(`<input[^>]*>`)
	labelFor   = regexp.MustCompile(`<label for="(\w+)"`)
	helpSpan   = regexp.MustCompile(`(?s)<span class="help-inline">(.*?)</span>`)
	selected   = regexp.MustCompile(`<option value="([^"]*)" selected="selected">`)
	allErrors  = regexp.MustCompile(`<p>(.*?)</p>`)
)

// compareInputs holds every <input> of a compared page to its source:
// those of a labelled field to the Result (read already, in byLabel), the
// hidden *{id} to the Result's object, and the visit form's hidden petId,
// which is ${pet.id} and no business of the binder's, to the path.
func (a *app) compareInputs(res *form.Result, r *recording, byLabel map[string]bool) error {
	for _, tag := range inputTag.FindAllString(r.page, -1) {
		m := inputValue.FindStringSubmatch(tag)
		if m == nil {
			return fmt.Errorf("page: an input without name and value: %s", tag)
		}
		name, got, want := m[1], "", html.UnescapeString(m[2])
		switch {
		case byLabel[name]:
			a.tally["labelled inputs"]++
			continue
		case name == "id" && strings.Contains(tag, `type="hidden"`):
			got = res.ActualValue("id")
			a.tally["hidden id"]++
		case name == "petId" && strings.Contains(tag, `type="hidden"`):
			got = r.Seen.URIVars["petId"]
			a.tally["hidden petId (from the model, not rt/form)"]++
		default:
			return fmt.Errorf("page: nothing checks the input %s", tag)
		}
		if got != want {
			return fmt.Errorf("page: hidden %s: go %q, jvm %q", name, got, want)
		}
	}
	return nil
}

// comparePage compares what the template reads of a Result with what the
// JVM's page shows: each input's value, each field's error text, the
// selected option.
func (a *app) comparePage(b *bound, r *recording) (fields int, err error) {
	page, byLabel := r.page, map[string]bool{}
	res := b.results[len(b.results)-1]
	if find := strings.Contains(page, `id="search-owner-form"`); find {
		got, err := res.AllMessages()
		if err != nil {
			return 0, err
		}
		var want []string
		for _, m := range allErrors.FindAllStringSubmatch(page, -1) {
			want = append(want, html.UnescapeString(m[1]))
		}
		if !slices.Equal(got, want) {
			return 0, fmt.Errorf("page: all errors: go %q, jvm %q", got, want)
		}
		m := inputValue.FindStringSubmatch(page)
		if got, want := res.FieldValue("lastName"), html.UnescapeString(m[2]); got != want {
			return 0, fmt.Errorf("page: lastName value: go %q, jvm %q", got, want)
		}
		byLabel["lastName"] = true
		return 1, a.compareInputs(res, r, byLabel)
	}
	labels := labelFor.FindAllStringSubmatchIndex(page, -1)
	for i, l := range labels {
		name, end := page[l[2]:l[3]], len(page)
		if i+1 < len(labels) {
			end = labels[i+1][0]
		}
		block := page[l[0]:end]
		fields++
		var want []string
		if m := helpSpan.FindStringSubmatch(block); m != nil {
			for _, part := range strings.Split(m[1], "<br />") {
				want = append(want, html.UnescapeString(part))
			}
		}
		got, err := res.Messages(name)
		if err != nil {
			return 0, err
		}
		if !slices.ContainsFunc(res.Errors, func(e *form.Error) bool { return e.Field == name && !slices.Contains(beanCodes, e.Code) }) {
			slices.Sort(got)
			slices.Sort(want)
		}
		if !slices.Equal(got, want) {
			return 0, fmt.Errorf("page: errors of %s: go %q, jvm %q", name, got, want)
		}
		if strings.Contains(block, "<select") {
			want := ""
			if m := selected.FindStringSubmatch(block); m != nil {
				want = html.UnescapeString(m[1])
			}
			if got := res.ActualValue(name); got != want {
				return 0, fmt.Errorf("page: selected %s: go %q, jvm %q", name, got, want)
			}
			continue
		}
		m := inputValue.FindStringSubmatch(block)
		if m == nil || m[1] != name {
			return 0, fmt.Errorf("page: no input for %s", name)
		}
		if got, want := res.FieldValue(name), html.UnescapeString(m[2]); got != want {
			return 0, fmt.Errorf("page: value of %s: go %q, jvm %q", name, got, want)
		}
		byLabel[name] = true
	}
	if fields == 0 {
		return 0, errors.New("page: no form fields found")
	}
	return fields, a.compareInputs(res, r, byLabel)
}

// compare is one recorded case, whole.
func (a *app) compare(t testing.TB, r *recording) (fields int, err error) {
	// A parameter the server cannot decode: no handler runs, and the
	// binder refuses rather than binding it.
	if r.Status == 400 {
		var refusal *form.NotImplementedError
		if _, err := a.env.Bind(a.ownerBinder(true), &Owner{}, r.input(t), "en"); !errors.As(err, &refusal) {
			return 0, fmt.Errorf("status 400, but Bind gave %v", err)
		}
		return 0, nil
	}
	b, err := a.replay(t, r)
	if err != nil {
		return 0, err
	}
	// A GET of the pet form shows a Pet the request did not bind, and a
	// found-owners list is not a form.
	if r.Status != 200 || r.Request.Method == "GET" && (petPath.MatchString(strings.Split(r.Request.Path, "?")[0]) || !strings.Contains(r.page, `id="search-owner-form"`)) {
		a.tally["inputs on pages not compared"] += len(inputTag.FindAllString(r.page, -1))
		return 0, nil
	}
	return a.comparePage(b, r)
}

func TestPetClinicFormsMatchTheJVM(t *testing.T) {
	recordings, today := load(t)
	for name, spelling := range map[string]any{"nil": nil, "NullString": java.NullString} {
		t.Run("null String as "+name, func(t *testing.T) {
			null = spelling
			defer func() { null = nil }()
			a := newApp(t, config(newJDK()), today)
			matched, fields, errs, pages := 0, 0, 0, 0
			for _, r := range recordings {
				n, err := a.compare(t, r)
				if err != nil {
					t.Errorf("%s: %v", r.Name, err)
					continue
				}
				matched++
				fields += n
				if n > 0 {
					pages++
				}
				if exit := r.event("exit", ""); exit != nil {
					for _, br := range exit.BindingResults {
						errs += len(br.Errors)
					}
				}
			}
			t.Logf("%d of %d recorded requests match; %d field errors; %d fields on %d form pages",
				matched, len(recordings), errs, fields, pages)
			t.Logf("inputs and suppressed fields: %v", a.tally)
		})
	}
}

// Data-level faults: each must make some recorded case differ.
func TestSeededFaultsDiffer(t *testing.T) {
	recordings, today := load(t)
	// An apostrophe in a bundle is MessageFormat's business.
	quoted := func(cfg *form.Config, key, value string) {
		cfg.Classpath = overlay{cfg.Classpath, "messages/messages.properties", "\n" + key + "=" + value + "\n"}
	}
	faults := map[string]struct {
		cfg    func(*form.Config)
		schema func(*schema)
		app    func(*app)
	}{
		"a changed application message": {cfg: func(c *form.Config) { quoted(c, "required", "is needed") }},
		"another default locale":        {cfg: func(c *form.Config) { c.DefaultLocale = "de_DE" }},
		"a wider size limit": {schema: func(s *schema) {
			for _, c := range s.Validation.Types[pkg+"Owner"].Properties["firstName"].Constraints {
				if strings.HasSuffix(c.Annotation, "Size") {
					c.Attributes["max"] = 31.0
				}
			}
		}},
		"annotations in another order": {schema: func(s *schema) {
			p := s.Properties[pkg+"Pet"]["type"]
			p.Descriptor = "@jakarta.persistence.JoinColumn @jakarta.persistence.ManyToOne " + pkg + "PetType"
			s.Properties[pkg+"Pet"]["type"] = p
		}},
		"today one day later": {app: func(a *app) { a.today = a.parseDate(t, "2999-01-01") }},
		"a type missing from the formatter": {app: func(a *app) {
			c := a.classes["Pet"]
			for _, p := range c.Properties {
				if p.Name == "type" {
					p.Convert = form.Formatted(func(string, string) (any, error) { return nil, errors.New("none") },
						func(v any, _ string) string { return v.(*PetType).Name })
				}
			}
		}},
	}
	for name, f := range faults {
		cfg := config(newJDK())
		if f.cfg != nil {
			f.cfg(&cfg)
		}
		var mutate []func(*schema)
		if f.schema != nil {
			mutate = append(mutate, f.schema)
		}
		a := newApp(t, cfg, today, mutate...)
		if f.app != nil {
			f.app(a)
		}
		differ := 0
		for _, r := range recordings {
			if _, err := a.compare(t, r); err != nil {
				differ++
			}
		}
		if differ == 0 {
			t.Errorf("%s: every case still matched", name)
		}
		t.Logf("%s: %d cases differ", name, differ)
	}
}
