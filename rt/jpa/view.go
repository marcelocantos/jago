// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/marcelocantos/jago/rt/web"
)

// View contains a static fragment graph with deferred message and URL slots.
// Message values are already escaped for the witnessed HTML text context.
// A value slot reads a model property and applies the escape table the
// witness measured for that output context.
type View struct {
	Status   int
	Parts    []Part
	Messages map[string]map[string]string
	Escapes  map[string]map[string]string
	escapers map[string]*strings.Replacer
}

type Part struct{ Kind, Value, Escape string }

const localeKey = "org.springframework.web.servlet.i18n.SessionLocaleResolver"

// compile builds one replacer per measured table. Every key is one character.
func (v *View) compile() {
	v.escapers = map[string]*strings.Replacer{}
	for name, table := range v.Escapes {
		var pairs []string
		for from, to := range table {
			pairs = append(pairs, from, to)
		}
		v.escapers[name] = strings.NewReplacer(pairs...)
	}
}

// bundle is ResourceBundleMessageSource's choice for a locale when every
// bundle is a plain language: the root locale reads the base bundle, a
// language with its own bundle reads it, and anything else falls back as
// the witness measured ("*").
func (v *View) bundle(l jlocale) map[string]string {
	if l == (jlocale{}) {
		return v.Messages[""]
	}
	if bundle := v.Messages[l.language]; bundle != nil && l.language != "" && l.language != "*" {
		return bundle
	}
	return v.Messages["*"]
}

func (v *View) render(w http.ResponseWriter, c *web.Ctx, model object) {
	body, tag := v.content(c, model)
	w.Header().Set("Content-Type", "text/html;charset=UTF-8")
	w.Header().Set("Content-Language", tag)
	if _, err := io.WriteString(w, body); err != nil {
		log.Print(err)
	}
}

func (v *View) content(c *web.Ctx, model object) (string, string) {
	request, _ := c.Servlet()
	// The resolver's default locale is Locale.ENGLISH (witnessed).
	tag, bundle, suffix := "en", v.Messages["en"], ""
	if session := request.GetSession(false); session != nil {
		if value, ok := session.GetAttribute(localeKey + ".LOCALE").(string); ok {
			// changeLocale stored only values validLocaleValue accepts.
			l := parseLocale(value)
			tag, bundle = l.tag(), v.bundle(l)
		}
		if !request.IsRequestedSessionIdValid() {
			suffix = ";jsessionid=" + session.GetId()
		}
	}
	var b strings.Builder
	for _, part := range v.Parts {
		switch part.Kind {
		case "text":
			b.WriteString(part.Value)
		case "link":
			b.WriteString(part.Value + suffix)
		case "message":
			b.WriteString(bundle[part.Value])
		case "value":
			name, property, _ := strings.Cut(part.Value, ".")
			switch value := model[name].(object)[property].(type) {
			case nil:
			case string:
				b.WriteString(v.escapers[part.Escape].Replace(value))
			default:
				panic("unresolved view value " + part.Value)
			}
		default:
			panic("unresolved template expression")
		}
	}
	return b.String(), tag
}
