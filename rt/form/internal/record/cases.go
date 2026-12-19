// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"net/url"
	"strings"
	"time"
)

// A request case. Body is nil for a GET.
type testCase struct {
	Name    string
	Method  string
	Path    string
	Body    *string
	Headers [][2]string
}

// form encodes name, value pairs in the order given.
func form(pairs ...string) string {
	var out []string
	for i := 0; i+1 < len(pairs); i += 2 {
		out = append(out, url.QueryEscape(pairs[i])+"="+url.QueryEscape(pairs[i+1]))
	}
	return strings.Join(out, "&")
}

// with replaces or appends fields of a base form.
func with(base []string, over ...string) string {
	b := append([]string(nil), base...)
	for i := 0; i+1 < len(over); i += 2 {
		found := false
		for j := 0; j+1 < len(b); j += 2 {
			if b[j] == over[i] {
				b[j+1], found = over[i+1], true
				break
			}
		}
		if !found {
			b = append(b, over[i], over[i+1])
		}
	}
	return form(b...)
}

func without(base []string, name string) string {
	var b []string
	for i := 0; i+1 < len(base); i += 2 {
		if base[i] != name {
			b = append(b, base[i], base[i+1])
		}
	}
	return form(b...)
}

var (
	owner = []string{"firstName", "Jo", "lastName", "Bloggs", "address", "1 High St", "city", "Sydney", "telephone", "0123456789"}
	pet   = []string{"id", "", "name", "Rex", "birthDate", "2020-01-05", "type", "dog"}
	visit = []string{"date", "2999-01-01", "description", "checkup", "petId", "7"}

	locales = []string{"en", "de", "es", "fa", "hi", "ja", "ko", "pt", "ru", "tr", "xx"}
)

// cases is the whole recording. today is the JVM's local date: the two
// cases about "today" and "tomorrow" need it.
func cases(today time.Time) []testCase {
	var out []testCase
	post := func(name, path, body string, headers ...[2]string) {
		out = append(out, testCase{Name: name, Method: "POST", Path: path, Body: &body, Headers: headers})
	}
	get := func(name, path string, headers ...[2]string) {
		out = append(out, testCase{Name: name, Method: "GET", Path: path, Headers: headers})
	}
	day := func(add int) string { return today.AddDate(0, 0, add).Format("2006-01-02") }
	x := strings.Repeat

	// ---- owner: create
	const on = "/owners/new"
	post("owner-new-valid", on, form(owner...))
	post("owner-new-blank", on, with(owner, "firstName", "", "lastName", "", "address", "", "city", "", "telephone", ""))
	post("owner-new-empty-body", on, "")
	post("owner-new-whitespace", on, with(owner, "firstName", "  ", "lastName", "\t", "address", " \n ", "city", " ", "telephone", "          "))
	post("owner-new-nbsp", on, with(owner, "firstName", "\u00a0", "lastName", "\u3000"))
	post("owner-new-at-limits", on, with(owner, "firstName", x("a", 30), "lastName", x("b", 30), "address", x("c", 255), "city", x("d", 80)))
	post("owner-new-over-limits", on, with(owner, "firstName", x("a", 31), "lastName", x("b", 31), "address", x("c", 256), "city", x("d", 81)))
	post("owner-new-emoji-length", on, with(owner, "firstName", x("\U0001F600", 15), "lastName", x("\U0001F600", 16)))
	for i, tel := range []string{"123456789", "01234567890", "abcdefghij", " 0123456789", "0123456789 ",
		"012345678\u0661", "\u0661\u0662\u0663\u0664\u0665\u0666\u0667\u0668\u0669\u0660", "0123456789\n", "\n0123456789",
		"012-345-6789", "+0123456789", "0123456789\u0000"} {
		post("owner-new-telephone-"+string(rune('a'+i)), on, with(owner, "telephone", tel))
	}
	post("owner-new-markup", on, with(owner, "firstName", `<b>&'"`, "lastName", "", "telephone", `{0}'x`))
	post("owner-new-unicode", on, with(owner, "firstName", "Zo\u00eb", "lastName", "\u5c71\u7530", "city", ""))
	post("owner-new-extra-fields", on, with(owner, "id", "99", "foo", "bar", "FirstName", "Other", "pets[0].name", "X",
		"firstName.x", "y", "firstName[0]", "z", "new", "false", "class.name", "n"))
	post("owner-new-only-unknown", on, form("foo", "bar", "id", "99"))
	post("owner-new-repeated", on, form("firstName", "a", "firstName", "b", "lastName", "Bloggs", "address", "1", "city", "",
		"city", "Perth", "telephone", "0123456789", "telephone", "0123456789"))
	post("owner-new-repeated-blank", on, form("firstName", "", "firstName", "", "lastName", "Bloggs", "address", "1",
		"city", "c", "telephone", "0123456789"))
	post("owner-new-default-marker", on, without(owner, "lastName")+"&"+form("!lastName", "Deflt"))
	post("owner-new-default-marker-loses", on, form(owner...)+"&"+form("!lastName", "Deflt"))
	post("owner-new-field-marker", on, without(owner, "city")+"&"+form("_city", "on"))
	post("owner-new-field-marker-present", on, form(owner...)+"&"+form("_city", "on"))
	post("owner-new-unknown-markers", on, form(owner...)+"&"+form("_foo", "on", "!foo", "1", "_", "1", "!id", "5"))
	post("owner-new-query-and-body", on+"?firstName=FromQuery&city=", with(owner, "firstName", "FromBody"))
	post("owner-new-header-city", on, without(owner, "city"), [2]string{"City", "Headerville"})
	post("owner-new-header-loses", on, form(owner...), [2]string{"City", "Headerville"})
	post("owner-new-header-hyphenated", on, without(owner, "firstName"), [2]string{"First-Name", "Hyphen"})
	post("owner-new-header-repeated", on, without(owner, "address"), [2]string{"Address", "one"}, [2]string{"Address", "two"})
	post("owner-new-header-blank", on, without(owner, "telephone"), [2]string{"Telephone", "bad"})
	for _, l := range locales {
		post("owner-new-errors-"+l, on+"?lang="+l, with(owner, "firstName", "", "lastName", x("b", 31), "telephone", "12"))
	}

	// ---- owner: edit
	const oe = "/owners/1/edit"
	post("owner-edit-valid", oe, with(owner, "firstName", "George", "lastName", "Franklin"))
	post("owner-edit-blank", oe, with(owner, "firstName", "", "lastName", "", "address", "", "city", "", "telephone", ""))
	post("owner-edit-empty-body", oe, "")
	post("owner-edit-partial", oe, form("city", "Perth"))
	post("owner-edit-one-bad", oe, form("telephone", "x"))
	post("owner-edit-id-ignored", oe, form("id", "5", "ownerId", "5", "city", "Perth"))
	post("owner-edit-marker-nulls", oe, form("_city", "on", "_telephone", "on"))
	post("owner-edit-errors-de", oe+"?lang=de", form("telephone", "x", "city", ""))

	// ---- owner: find
	get("owner-find-none", "/owners?lastName=Zzz")
	get("owner-find-none-de", "/owners?lastName=Zzz&lang=de")
	get("owner-find-none-ja", "/owners?lastName=Zzz&lang=ja")
	get("owner-find-none-xx", "/owners?lastName=Zzz&lang=xx")
	get("owner-find-none-markup", "/owners?"+form("lastName", `<b>&'"`))
	get("owner-find-one", "/owners?lastName=Franklin")
	get("owner-find-strip", "/owners?"+form("lastName", "  Franklin  "))
	get("owner-find-many", "/owners?lastName=Davis")
	get("owner-find-all", "/owners")
	get("owner-find-empty", "/owners?lastName=")
	get("owner-find-extra", "/owners?lastName=Zzz&id=3&foo=bar&page=1")
	get("owner-find-repeated", "/owners?lastName=Zz&lastName=Yy")
	get("owner-find-header", "/owners", [2]string{"Lastname", "Franklin"})

	// ---- pet: create
	const pn = "/owners/1/pets/new"
	post("pet-new-blank", pn, with(pet, "name", "", "birthDate", "", "type", ""))
	post("pet-new-empty-body", pn, "")
	post("pet-new-whitespace", pn, with(pet, "name", "   ", "birthDate", "  ", "type", "  "))
	post("pet-new-duplicate", pn, with(pet, "name", "Leo"))
	post("pet-new-duplicate-case", pn, with(pet, "name", "lEO"))
	post("pet-new-duplicate-spaced", pn, with(pet, "name", "Leo ", "birthDate", ""))
	post("pet-new-future", pn, with(pet, "birthDate", "2999-01-01"))
	post("pet-new-tomorrow", pn, with(pet, "birthDate", day(1)))
	post("pet-new-today", pn, with(pet, "name", "Today", "birthDate", day(0)))
	for i, d := range []string{"abc", "2020-13-01", "2020-02-30", "2019-02-29", "2020-1-5", "01/02/2020", "20200105",
		" 2020-01-05", "2020-01-05 ", "2020-01-05T00:00:00", "2020-01-05Z", "2020-01-05+01:00", "-0001-01-01",
		"+10000-01-01", "10000-01-01", "+2020-01-05", "999-01-05", "0000-01-01", `{0}`, `it's`, `{`, `<b>&'"`,
		x("9", 150), "2020-00-10", "\u0662\u0660\u0662\u0660-01-05"} {
		post("pet-new-date-"+string(rune('a'+i)), pn, with(pet, "name", "", "birthDate", d))
	}
	for i, d := range []string{"0001-01-01", "1900-02-28", "2020-02-29"} {
		post("pet-new-date-ok-"+string(rune('a'+i)), pn, with(pet, "name", "", "birthDate", d))
	}
	for i, ty := range []string{"Dog", "dragon", " dog", "dog ", "{0}", "{1}", "{0} and {0}", "it's", "a''b", "{", "}", "{x}",
		"<b>", `"`, x("z", 150), "1"} {
		post("pet-new-type-"+string(rune('a'+i)), pn, with(pet, "name", "", "type", ty))
	}
	post("pet-new-name-30", pn, with(pet, "name", x("n", 30), "birthDate", ""))
	post("pet-new-name-31", pn, with(pet, "name", x("n", 31)))
	post("pet-new-name-emoji", pn, with(pet, "name", x("\U0001F600", 16)))
	post("pet-new-name-markup", pn, with(pet, "name", `<b>&'"`, "birthDate", ""))
	post("pet-new-name-duplicate-and-future", pn, with(pet, "name", "Leo", "birthDate", "2999-01-01"))
	post("pet-new-repeated-name", pn, form("name", "a", "name", "b", "birthDate", "", "type", "dog"))
	post("pet-new-repeated-date", pn, form("name", "", "birthDate", "2020-01-05", "birthDate", "2021-01-05", "type", "dog"))
	post("pet-new-repeated-date-bad", pn, form("name", "", "birthDate", "x", "birthDate", "y", "type", "dog"))
	post("pet-new-repeated-date-blank", pn, form("name", "", "birthDate", "", "birthDate", "2021-01-05", "type", "dog"))
	post("pet-new-repeated-type", pn, form("name", "", "birthDate", "2020-01-05", "type", "cat", "type", "dog"))
	post("pet-new-repeated-type-bad", pn, form("name", "", "birthDate", "2020-01-05", "type", "x", "type", "y"))
	post("pet-new-extra-fields", pn, with(pet, "name", "", "id", "1", "visits", "x", "type.name", "cat", "owner.firstName", "Z", "foo", "bar"))
	post("pet-new-owner-field", pn, with(pet, "name", "", "firstName", "Changed", "lastName", ""))
	post("pet-new-header-name", pn, without(pet, "name"), [2]string{"Name", "Leo"})
	post("pet-new-header-date", pn, without(pet, "birthDate")+"&x=1", [2]string{"Birthdate", "2020-01-01"})
	post("pet-new-header-type", pn, form("name", "", "birthDate", "2020-01-05"), [2]string{"Type", "dragon"})
	post("pet-new-marker-type", pn, form("name", "", "birthDate", "2020-01-05", "_type", "on"))
	post("pet-new-default-date", pn, form("name", "", "type", "dog", "!birthDate", "nope"))
	for _, l := range locales {
		post("pet-new-errors-"+l, pn+"?lang="+l, with(pet, "name", "", "birthDate", "nope", "type", ""))
		post("pet-new-handler-errors-"+l, pn+"?lang="+l, with(pet, "name", "Leo", "birthDate", "2999-01-01"))
	}
	get("pet-new-form", pn+"?name=Preset&type=cat&birthDate=bad")

	// ---- pet: edit (owner 6 has Max and Samantha)
	const pe = "/owners/6/pets/7/edit"
	samantha := []string{"id", "7", "name", "Samantha", "birthDate", "2012-09-04", "type", "cat"}
	post("pet-edit-blank", pe, with(samantha, "name", "", "birthDate", "", "type", ""))
	post("pet-edit-empty-body", pe, "")
	post("pet-edit-duplicate", pe, with(samantha, "name", "max"))
	post("pet-edit-same-name-new-case", pe, with(samantha, "name", "SAMANTHA", "birthDate", ""))
	post("pet-edit-bad-date", pe, with(samantha, "birthDate", "31/12/2012"))
	post("pet-edit-blank-date", pe, with(samantha, "birthDate", ""))
	post("pet-edit-future", pe, with(samantha, "birthDate", "2999-01-01"))
	post("pet-edit-bad-type", pe, with(samantha, "type", "dragon"))
	post("pet-edit-blank-type", pe, with(samantha, "type", "", "name", ""))
	post("pet-edit-name-31", pe, with(samantha, "name", x("n", 31)))
	post("pet-edit-id-ignored", pe, with(samantha, "id", "8", "name", "max"))
	post("pet-edit-errors-de", pe+"?lang=de", with(samantha, "name", "Max", "birthDate", "x", "type", "dragon"))

	// ---- visit
	const vn = "/owners/6/pets/7/visits/new"
	post("visit-blank", vn, with(visit, "date", "", "description", ""))
	post("visit-empty-body", vn, "")
	post("visit-today", vn, with(visit, "date", day(0)))
	post("visit-yesterday", vn, with(visit, "date", day(-1), "description", ""))
	post("visit-past", vn, with(visit, "date", "2000-01-01"))
	post("visit-tomorrow-blank", vn, with(visit, "date", day(1), "description", ""))
	for i, d := range []string{"abc", "2999-02-30", "2999-1-1", " ", "  2999-01-01", "01/01/2999", `it's {0}`} {
		post("visit-date-"+string(rune('a'+i)), vn, with(visit, "date", d, "description", ""))
	}
	post("visit-description-255", vn, with(visit, "date", "x", "description", x("d", 255)))
	post("visit-description-256", vn, with(visit, "description", x("d", 256)))
	post("visit-description-long-blank", vn, with(visit, "description", x(" ", 256)))
	post("visit-description-markup", vn, with(visit, "date", "2000-01-01", "description", `<b>&'"`))
	post("visit-extra-fields", vn, with(visit, "description", "", "petId", "8", "id", "1", "firstName", "Z", "name", "n", "foo", "bar"))
	post("visit-repeated", vn, form("date", "2999-01-01", "date", "x", "description", "", "description", ""))
	post("visit-header-description", vn, without(visit, "description"), [2]string{"Description", "from a header"})
	post("visit-header-date", vn, without(visit, "date"), [2]string{"Date", "Mon, 05 Jan 2026 00:00:00 GMT"})
	post("visit-marker-date", vn, form("_date", "on", "description", "d"))
	post("visit-marker-description", vn, form("_description", "on"))
	for _, l := range locales {
		post("visit-errors-"+l, vn+"?lang="+l, with(visit, "date", "2000-01-01", "description", ""))
		post("visit-type-errors-"+l, vn+"?lang="+l, with(visit, "date", "x", "description", x("d", 256)))
	}

	// ---- names and headers that are nearly a field's
	for i, n := range []string{"city[]", "city.", ".city", "['city']", "'city'", " city", "city ", "CITY", "city[0]", "city['']", "city[", "[city]"} {
		post("owner-new-name-"+string(rune('a'+i)), on, without(owner, "city")+"&"+form(n, "Perth"))
	}
	post("owner-new-array-suffix-loses", on, form(owner...)+"&"+form("city[]", "Perth"))
	post("pet-new-array-suffix", pn, form("name[]", "", "birthDate[]", "nope", "type[]", "dragon"))
	post("pet-new-markers-all", pn, form("_name", "on", "_birthDate", "on", "_type", "on"))
	post("pet-new-default-name", pn, form("!name", "Leo", "birthDate", "2020-01-05", "type", "dog"))
	post("owner-new-header-lowercase", on, without(owner, "city"), [2]string{"city", "lower"})
	post("owner-new-header-hyphen-lowercase", on, without(owner, "firstName"), [2]string{"first-name", "lower"})
	post("owner-new-header-hyphen-mixed", on, without(owner, "lastName"), [2]string{"last-Name", "Mixed"})
	post("owner-new-header-capital", on, without(owner, "city"), [2]string{"CITY", "Upper"})
	post("owner-new-header-empty", on, without(owner, "city"), [2]string{"City", ""})
	post("pet-new-header-birth-date", pn, without(pet, "birthDate"), [2]string{"Birth-Date", "2999-01-01"})
	post("pet-new-header-birth-date-twice", pn, without(pet, "birthDate"), [2]string{"Birth-Date", "x"}, [2]string{"Birth-Date", "y"})
	post("pet-new-header-type-twice", pn, without(pet, "type"), [2]string{"Type", "x"}, [2]string{"Type", "y"})
	post("pet-new-header-name-twice", pn, without(pet, "name"), [2]string{"Name", "a"}, [2]string{"Name", "b"})

	post("owner-new-header-latin1", on, without(owner, "city"), [2]string{"City", "Z\u00fcrich \u5c71"})
	post("owner-new-bad-utf8", on, without(owner, "city")+"&city=%FF%FEx")

	// ---- saves last: they change the database
	post("zz-owner-new-saved", on, with(owner, "firstName", "Saved", "lastName", "Person"))
	post("zz-owner-edit-saved", "/owners/2/edit", form("city", "Perth"))
	post("zz-pet-new-saved", "/owners/3/pets/new", with(pet, "name", "Newpet"))
	post("zz-pet-edit-saved", "/owners/4/pets/5/edit", form("id", "5", "name", "Renamed", "birthDate", "2001-01-01", "type", "dog"))
	post("zz-visit-saved", "/owners/6/pets/8/visits/new", form("date", "2999-01-01", "description", "saved"))
	return out
}
