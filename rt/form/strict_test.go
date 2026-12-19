// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package form_test

// What Spring and Hibernate do with input PetClinic's recording never
// sends: each case is either what the JVM does or a refusal by name.
// The expectations come from probing Spring 7.1's WebDataBinder, JDK 21
// and Hibernate Validator 9.1.6.

import (
	"errors"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/rt/form"
)

// patternErrors binds telephone=value onto an Owner whose telephone has
// @Pattern(regexp = expr), and counts the Pattern errors.
func patternErrors(t *testing.T, today, expr, value string) (int, error) {
	t.Helper()
	a := newApp(t, config(newJDK()), today, func(s *schema) {
		for _, c := range s.Validation.Types[pkg+"Owner"].Properties["telephone"].Constraints {
			if strings.HasSuffix(c.Annotation, ".Pattern") {
				c.Attributes["regexp"] = expr
			}
		}
	})
	res, err := a.env.Bind(a.ownerBinder(true), &Owner{}, form.Input{Params: url.Values{"telephone": {value}}}, "en")
	if err != nil {
		return 0, err
	}
	n := 0
	for _, e := range res.Errors {
		if e.Field == "telephone" && e.Code == "Pattern" {
			n++
		}
	}
	return n, nil
}

// The expressions of hibernatePatterns that are outside the subset
// proven to mean the same in Go.
var unprovenPatterns = []string{
	"[[:alpha:]]", `\p{L}+`, `\p{Lu}`, `\bx\b`, "(?i)a", "(?s)a.b", "[a-z&&[^x]]", "[a[b]]", "[]a]", "[^]a]",
	"a{,3}", "a{1001}", "a{2,1}b", "a}", "a]", "^a|^b", "a$|b", "a^b", `\Q.\E`, `\x41`, `[\b]`, "(?<n>a)", `[a-\d]`,
	`[\d-z]`, "[a-z-9]", "[--a]", "[!--]", `\v`, `[\pL]`, `\z`,
}

func TestPatternsAsHibernate(t *testing.T) {
	_, today := load(t)
	for _, c := range hibernatePatterns {
		n, err := patternErrors(t, today, c.expr, c.value)
		if slices.Contains(unprovenPatterns, c.expr) {
			continue
		}
		if err != nil {
			t.Errorf("%q on %q: %v", c.expr, c.value, err)
		} else if (n == 0) != c.valid {
			t.Errorf("%q on %q: valid %v, Hibernate %v", c.expr, c.value, n == 0, c.valid)
		}
	}
}

func TestUnprovenPatternsRefused(t *testing.T) {
	_, today := load(t)
	for _, expr := range unprovenPatterns {
		// Go cannot compile some; those BuildValidators already refuses.
		if !compiles(expr) {
			continue
		}
		_, err := patternErrors(t, today, expr, "a")
		var n *form.NotImplementedError
		if !errors.As(err, &n) || !strings.Contains(err.Error(), "@Pattern") || !strings.Contains(err.Error(), "Owner.telephone") {
			t.Errorf("%q: not refused by name: %v", expr, err)
		}
	}
}

// binding is one request onto an Owner under an allowed-fields list, and
// what it came to.
type binding struct {
	allowed []string
	in      form.Input
}

func bindOwner(a *app, b binding) (*Owner, *form.Result, error) {
	o := &Owner{}
	was := "was"
	o.FirstName = &was
	binder := a.ownerBinder(false)
	binder.Allowed = b.allowed
	res, err := a.env.Bind(binder, o, b.in, "en")
	return o, res, err
}

func param(name string) form.Input { return form.Input{Params: url.Values{name: {"v"}}} }

func firstName(o *Owner) string {
	if o.FirstName == nil {
		return "<null>"
	}
	return *o.FirstName
}

// refusedNaming checks that each binding is refused, naming mention.
func refusedNaming(t *testing.T, a *app, mention string, b binding) {
	t.Helper()
	_, _, err := bindOwner(a, b)
	var n *form.NotImplementedError
	if !errors.As(err, &n) || !strings.Contains(err.Error(), mention) {
		t.Errorf("allowed %v, %v %v %v: not refused naming %q: %v", b.allowed, b.in.Params, b.in.Headers, b.in.URIVars, mention, err)
	}
}

// dropped checks that each binding does nothing and says nothing.
func dropped(t *testing.T, a *app, b binding) {
	t.Helper()
	o, res, err := bindOwner(a, b)
	if err != nil || res.HasErrors() || firstName(o) != "was" {
		t.Errorf("allowed %v, %v: want nothing bound, got %v, firstName %q", b.allowed, b.in.Params, err, firstName(o))
	}
}

func TestNestedPathsRefused(t *testing.T) {
	_, today := load(t)
	a := newApp(t, config(newJDK()), today)
	// Spring 7.1 binds address.city for each of these.
	names := []string{"address.city", "!address.city", "_address.city", "address.city[]"}
	nested := []string{"firstName", "address.city"}
	for _, name := range names {
		for _, allowed := range [][]string{nil, nested} {
			refusedNaming(t, a, "address.city", binding{allowed, param(name)})
		}
		dropped(t, a, binding{[]string{"firstName"}, param(name)})
		refusedNaming(t, a, "address.city", binding{nested, form.Input{URIVars: map[string]string{name: "v"}}})
		if !strings.Contains(name, "[") { // not an HTTP token
			refusedNaming(t, a, "address.city", binding{nested, form.Input{Headers: []form.Header{{Name: name, Value: "v"}}}})
		}
		// A marked or repeated spelling beside a plain field changes nothing.
		both := param(name)
		both.Params.Set("firstName", "v")
		refusedNaming(t, a, "address.city", binding{nil, both})
	}
	// Spring canonicalises the quotes before asking the list.
	for _, name := range []string{"address['city']", `address["city"]`, "address[city]", "!address['city']"} {
		refusedNaming(t, a, "address", binding{[]string{"address[city]"}, param(name)})
		refusedNaming(t, a, "address", binding{nil, param(name)})
		dropped(t, a, binding{[]string{"firstName"}, param(name)})
	}
	for _, name := range []string{"lastName.x", "!pet.name", "_a.b", "a.b[]", "nope[0]"} {
		dropped(t, a, binding{nested, param(name)})
	}
}

// Spring finds a property when only the first letter's case differs.
func TestNamesSpringMatchesRefused(t *testing.T) {
	_, today := load(t)
	a := newApp(t, config(newJDK()), today)
	for _, name := range []string{"FirstName", "!FirstName", "_FirstName", "FirstName[]"} {
		refusedNaming(t, a, `"FirstName"`, binding{nil, param(name)})
		refusedNaming(t, a, `"FirstName"`, binding{[]string{"firstName", "FirstName"}, param(name)})
		dropped(t, a, binding{[]string{"firstName"}, param(name)}) // the list is case-sensitive
	}
	for _, name := range []string{"firstname", "FIRSTNAME", "first name"} {
		dropped(t, a, binding{nil, param(name)})
	}
	// A path variable that is not UTF-8 is not the server's bytes to bind.
	refusedNaming(t, a, "UTF-8", binding{nil, form.Input{URIVars: map[string]string{"city": "\xff"}}})
}

// setAllowedFields canonicalises its own list, so a list that quotes a
// key permits every spelling of it: Spring 7.1 binds each of these.
func TestQuotedAllowedFields(t *testing.T) {
	_, today := load(t)
	a := newApp(t, config(newJDK()), today)
	for _, list := range []string{"address['city']", `address["city"]`, "address[city]"} {
		allowed := []string{"firstName", list}
		for _, name := range []string{"address[city]", "address['city']", `address["city"]`, "!address[city]"} {
			refusedNaming(t, a, "address[city]", binding{allowed, param(name)})
		}
	}
	// Spring strips one [] and binds the path that is left.
	for _, list := range []string{"address[]", "address['']"} {
		refusedNaming(t, a, "address[]", binding{[]string{list}, param("address[][]")})
		dropped(t, a, binding{[]string{"firstName"}, param("address[][]")})
	}
	// Spring keeps a quote that is part of the key, so these are two
	// fields to it, and neither permits the other.
	dropped(t, a, binding{[]string{"address['ci]ty']"}, param("address[ci]")})
	// The caller's list is not rewritten under it.
	list := []string{"address['city']"}
	bindOwner(a, binding{list, param("x")})
	if list[0] != "address['city']" {
		t.Errorf("the caller's list became %q", list)
	}
}

// getSuppressedFields: the canonical name, and nothing for a name that is
// no property path (Spring 7.1's WebDataBinder, allowing only firstName).
func TestSuppressedFields(t *testing.T) {
	_, today := load(t)
	a := newApp(t, config(newJDK()), today)
	_, res, err := bindOwner(a, binding{[]string{"firstName"}, form.Input{
		Params:  url.Values{"zip": {"1"}, "FirstName": {"v"}, "_city": {""}, "!id": {"1"}, "o'b": {"v"}, "": {"v"}},
		URIVars: map[string]string{"ownerId": "1"},
		Headers: []form.Header{{Name: "User-Agent", Value: "x"}, {Name: "Accept", Value: "x"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := res.SuppressedFields(), []string{"", "FirstName", "o'b", "ownerId", "userAgent", "zip"}; !slices.Equal(got, want) {
		t.Errorf("suppressed %q, Spring %q", got, want)
	}
	for name, want := range map[string]string{
		"pets[0].name": "pets[0].name", "firstName.x": "firstName.x", "address[city]": "address[city]",
		"address['city']": "address[city]", `address["city"]`: "address[city]", "address['']": "address[]",
		"address['a']['b']": "address[a][b]", "x['a'].y['b']": "x[a].y[b]", "['city']": "[city]",
		"address['a]b']": "address['a]b']", "a[x[y]]": "a[x[y]]",
		// No property path: dropped, and not recorded.
		"address['city']x": "-", "address['city]": "-", "address[city']": "-", "address[']": "-",
		"a['b'": "-", "a['b']]": "-", "a.": "-", "a[": "-", "city.": "-", "a..b": "-", ".a": "-", "a]": "-",
		"!address[city]": "-", "!address['city']": "-", "_address['city']": "-",
	} {
		_, res, err := bindOwner(a, binding{[]string{"firstName"}, param(name)})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		got := "-"
		if s := res.SuppressedFields(); len(s) > 0 {
			got = strings.Join(s, ",")
		}
		if got != want {
			t.Errorf("%s: suppressed %s, Spring %s", name, got, want)
		}
	}
}

// @DateTimeFormat's year takes up to 19 digits after a sign (JDK 21).
func TestLongSignedYear(t *testing.T) {
	_, today := load(t)
	a := newApp(t, config(newJDK()), today)
	for _, c := range []struct{ text, shows, code string }{
		{"+000000000000000001-01-01", "0001-01-01", ""},
		{"+0000000000000000001-01-01", "0001-01-01", ""},
		{"-0000000000000000001-01-01", "-0001-01-01", ""},
		{"+00000000000000000001-01-01", "+00000000000000000001-01-01", "typeMismatch"},
		{"+9999999999999999999-01-01", "+9999999999999999999-01-01", "typeMismatch"},
	} {
		res, err := a.env.Bind(a.petBinder(), &Pet{ID: new(int)},
			form.Input{Params: url.Values{"name": {"Rex"}, "birthDate": {c.text}}}, "en")
		if err != nil {
			t.Errorf("%s: %v", c.text, err)
			continue
		}
		code := ""
		if len(res.Errors) > 0 {
			code = res.Errors[0].Code
		}
		if got := res.FieldValue("birthDate"); got != c.shows || code != c.code {
			t.Errorf("%s: shows %q with code %q, want %q with %q", c.text, got, code, c.shows, c.code)
		}
	}
}

// Rejected is what rt/view asks of a BindingResult.
func TestRejected(t *testing.T) {
	_, today := load(t)
	a := newApp(t, config(newJDK()), today)
	res, err := a.env.Bind(a.petBinder(), &Pet{ID: new(int)},
		form.Input{Params: url.Values{"birthDate": {"soon"}}}, "en")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		field           string
		value           any
		unconverted, ok bool
	}{
		{"birthDate", "soon", true, true},
		{"name", nil, false, true},
		{"type", nil, false, false},
	} {
		value, unconverted, ok := res.Rejected(c.field)
		if value != c.value || unconverted != c.unconverted || ok != c.ok {
			t.Errorf("%s: %v %v %v", c.field, value, unconverted, ok)
		}
	}
}

// compiles reports whether rt/web accepts expr at all.
func compiles(expr string) bool {
	_, err := regexp.Compile("^(?:" + expr + ")$")
	return err == nil
}
