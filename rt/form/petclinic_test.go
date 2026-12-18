// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package form_test

// PetClinic's model classes, validator, formatter and handlers, written
// as the translator would emit them: what stands between the binder and
// the recording.

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf16"

	"github.com/marcelocantos/jago/rt/form"
	"github.com/marcelocantos/jago/rt/java"
	rtjson "github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

const pkg = "org.springframework.samples.petclinic.owner."

type Owner struct {
	ID                                            *int
	FirstName, LastName, Address, City, Telephone *string
	Pets                                          []*Pet
}

type Pet struct {
	ID        *int
	Name      *string
	BirthDate *java.LocalDate
	Type      *PetType
}

type PetType struct{ Name string }

type Visit struct {
	ID          *int
	Date        *java.LocalDate
	Description *string
}

// null is how the getters spell a null String: nil, or as translated
// code holds one.
var null any

func str(p *string) any {
	if p == nil {
		return null
	}
	return *p
}

func setStr(p **string, v any) {
	if v == nil {
		*p = nil
		return
	}
	s := v.(string)
	*p = &s
}

func idValue(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func date(p *java.LocalDate) any {
	if p == nil {
		return nil
	}
	return p
}

func setDate(p **java.LocalDate, v any) {
	if v == nil {
		*p = nil
		return
	}
	*p = v.(*java.LocalDate)
}

// getPet is Owner.getPet(name, ignoreNew).
func (o *Owner) getPet(name string, ignoreNew bool) *Pet {
	for _, p := range o.Pets {
		if p.Name != nil && java.StringEqualsIgnoreCase(*p.Name, name) && (!ignoreNew || p.ID != nil) {
			return p
		}
	}
	return nil
}

var accessors = map[string]struct {
	get func(any) any
	set func(any, any)
}{
	"Owner.id":        {func(b any) any { return idValue(b.(*Owner).ID) }, nil},
	"Owner.firstName": {func(b any) any { return str(b.(*Owner).FirstName) }, func(b, v any) { setStr(&b.(*Owner).FirstName, v) }},
	"Owner.lastName":  {func(b any) any { return str(b.(*Owner).LastName) }, func(b, v any) { setStr(&b.(*Owner).LastName, v) }},
	"Owner.address":   {func(b any) any { return str(b.(*Owner).Address) }, func(b, v any) { setStr(&b.(*Owner).Address, v) }},
	"Owner.city":      {func(b any) any { return str(b.(*Owner).City) }, func(b, v any) { setStr(&b.(*Owner).City, v) }},
	"Owner.telephone": {func(b any) any { return str(b.(*Owner).Telephone) }, func(b, v any) { setStr(&b.(*Owner).Telephone, v) }},
	"Pet.id":          {func(b any) any { return idValue(b.(*Pet).ID) }, nil},
	"Pet.name":        {func(b any) any { return str(b.(*Pet).Name) }, func(b, v any) { setStr(&b.(*Pet).Name, v) }},
	"Pet.birthDate":   {func(b any) any { return date(b.(*Pet).BirthDate) }, func(b, v any) { setDate(&b.(*Pet).BirthDate, v) }},
	"Pet.type": {func(b any) any {
		if t := b.(*Pet).Type; t != nil {
			return t
		}
		return nil
	}, func(b, v any) { b.(*Pet).Type, _ = v.(*PetType) }},
	"Visit.id":          {func(b any) any { return idValue(b.(*Visit).ID) }, nil},
	"Visit.date":        {func(b any) any { return date(b.(*Visit).Date) }, func(b, v any) { setDate(&b.(*Visit).Date, v) }},
	"Visit.description": {func(b any) any { return str(b.(*Visit).Description) }, func(b, v any) { setStr(&b.(*Visit).Description, v) }},
}

// app is the translated application over one locale's environment.
type app struct {
	env     *form.Env
	jdk     *rtjson.JDK
	classes map[string]*form.Class
	types   []*PetType
	today   *java.LocalDate
	// tally counts the page inputs compared, by what they were held to.
	tally map[string]int
}

// schema is what the recorder's witness reported of the model classes.
type schema struct {
	Validation web.ValidationDump `json:"validation"`
	Properties map[string]map[string]struct {
		Type       string `json:"type"`
		Descriptor string `json:"descriptor"`
	} `json:"properties"`
}

func config(jdk *rtjson.JDK) form.Config {
	return form.Config{
		JDK: jdk, Classpath: os.DirFS("../view/testdata/petclinic/classpath"), Basename: "messages/messages",
		Validator: os.DirFS("testdata/petclinic/hibernate-validator"), ValidatorVersion: "9.1.6.Final",
		DefaultLocale: "en_AU",
	}
}

func newApp(t testing.TB, cfg form.Config, today string, mutate ...func(*schema)) *app {
	t.Helper()
	data, err := os.ReadFile("testdata/petclinic/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var s schema
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	for _, m := range mutate {
		m(&s)
	}
	env, err := form.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{env: env, jdk: cfg.JDK, classes: map[string]*form.Class{}, tally: map[string]int{}}
	validators, err := web.BuildValidators(&s.Validation, &web.ValidatorArgs{JDK: cfg.JDK, Getter: func(class, property string) func(any) any {
		return accessors[strings.TrimPrefix(class, pkg)+"."+property].get
	}})
	if err != nil {
		t.Fatal(err)
	}
	dates, err := form.Date(cfg.JDK, "yyyy-MM-dd")
	if err != nil {
		t.Fatal(err)
	}
	// PetTypeFormatter.
	petTypes := form.Formatted(
		func(text, _ string) (any, error) {
			for _, pt := range a.types {
				if pt.Name == text {
					return pt, nil
				}
			}
			return nil, errors.New("type not found: " + text)
		},
		func(v any, _ string) string { return v.(*PetType).Name })
	for class, props := range s.Properties {
		c := &form.Class{Name: class, Constraints: validators[class]}
		for name, p := range props {
			acc, ok := accessors[strings.TrimPrefix(class, pkg)+"."+name]
			if !ok {
				t.Fatalf("no accessor for %s.%s", class, name)
			}
			prop := &form.Property{Name: name, JavaType: p.Type, Descriptor: p.Descriptor, Get: acc.get, Set: acc.set}
			switch p.Type {
			case "java.lang.String":
				prop.Convert = form.Text()
			case "java.time.LocalDate":
				prop.Convert = dates
			case pkg + "PetType":
				prop.Convert = petTypes
			}
			if name == "id" {
				prop.Set = func(any, any) { panic("id is not an allowed field") }
			}
			c.Properties = append(c.Properties, prop)
		}
		a.classes[strings.TrimPrefix(class, pkg)] = c
	}
	a.today = a.parseDate(t, today)
	return a
}

func (a *app) parseDate(t testing.TB, s string) *java.LocalDate {
	t.Helper()
	conv := web.Temporal(a.jdk, rtjson.KindLocalDate, &web.DateFormat{Pattern: "yyyy-MM-dd"})
	v, null, fail := conv.Convert(s)
	if null || fail != nil {
		t.Fatalf("bad date %q", s)
	}
	return v.(*java.LocalDate)
}

func (a *app) after(x, y *java.LocalDate) bool {
	p, q := a.jdk.LocalDate.Parts(x), a.jdk.LocalDate.Parts(y)
	return p.EpochDay() > q.EpochDay()
}

// The binders of the three controllers' @InitBinder methods.
func (a *app) ownerBinder(valid bool) form.Binder {
	return form.Binder{Name: "owner", Class: a.classes["Owner"], Valid: valid,
		Allowed: []string{"firstName", "lastName", "address", "city", "telephone"}}
}

func (a *app) petBinder() form.Binder {
	return form.Binder{Name: "pet", Class: a.classes["Pet"], Valid: true,
		Allowed: []string{"name", "birthDate", "type"}, Validator: a.validatePet}
}

func (a *app) visitBinder() form.Binder {
	return form.Binder{Name: "visit", Class: a.classes["Visit"], Valid: true, Allowed: []string{"date", "description"}}
}

func hasText(s *string) bool {
	return s != nil && strings.ContainsFunc(*s, func(r rune) bool { return !java.IsWhitespaceCodePoint(r) })
}

// validatePet is PetValidator.validate.
func (a *app) validatePet(target any, errs *form.Result) {
	pet := target.(*Pet)
	if !hasText(pet.Name) {
		errs.RejectValue("name", "required", "required")
	} else if len(utf16.Encode([]rune(*pet.Name))) > 30 {
		errs.RejectValue("name", "size", "Name must be no more than 30 characters")
	}
	if pet.ID == nil && pet.Type == nil {
		errs.RejectValue("type", "required", "required")
	}
	if pet.BirthDate == nil {
		errs.RejectValue("birthDate", "required", "required")
	}
}

// The handlers' own checks, after binding.

func (a *app) processOwnerUpdate(owner *Owner, result *form.Result, ownerID int) {
	if result.HasErrors() {
		return
	}
	if owner.ID == nil || *owner.ID != ownerID {
		result.RejectValue("id", "mismatch", "The owner ID in the form does not match the URL.")
	}
}

// seeded are the last names data.sql inserts.
var seeded = []string{"Franklin", "Davis", "Rodriquez", "Davis", "McTavish", "Coleman", "Black", "Escobito", "Schroeder", "Estaban"}

func (a *app) processFind(owner *Owner, result *form.Result) {
	lastName := ""
	if owner.LastName != nil {
		lastName = strings.TrimFunc(*owner.LastName, java.IsWhitespaceCodePoint)
	}
	if !slices.ContainsFunc(seeded, func(s string) bool {
		return strings.HasPrefix(strings.Map(unicode.ToLower, s), strings.Map(unicode.ToLower, lastName))
	}) {
		result.RejectValue("lastName", "notFound", "not found")
	}
}

func (a *app) processPetCreation(owner *Owner, pet *Pet, result *form.Result) {
	if hasText(pet.Name) && pet.ID == nil && owner.getPet(*pet.Name, true) != nil {
		result.RejectValue("name", "duplicate", "already exists")
	}
	if pet.BirthDate != nil && a.after(pet.BirthDate, a.today) {
		result.RejectValue("birthDate", "typeMismatch.birthDate")
	}
}

func (a *app) processPetUpdate(owner *Owner, pet *Pet, result *form.Result) {
	if hasText(pet.Name) {
		if existing := owner.getPet(*pet.Name, false); existing != nil && (pet.ID == nil || *existing.ID != *pet.ID) {
			result.RejectValue("name", "duplicate", "already exists")
		}
	}
	if pet.BirthDate != nil && a.after(pet.BirthDate, a.today) {
		result.RejectValue("birthDate", "typeMismatch.birthDate")
	}
}

func (a *app) processVisit(visit *Visit, result *form.Result) {
	if visit.Date != nil && !a.after(visit.Date, a.today) {
		result.RejectValue("date", "typeMismatch.visitDate")
	}
}

func newJDK() *rtjson.JDK { return webjava.JDK() }
