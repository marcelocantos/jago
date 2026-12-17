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
type View struct {
	Parts    []struct{ Kind, Value string }
	Messages map[string]map[string]string
}

const localeKey = "org.springframework.web.servlet.i18n.SessionLocaleResolver"

func (v *View) render(w http.ResponseWriter, c *web.Ctx) {
	request, _ := c.Servlet()
	tag, suffix := "en", ""
	if session := request.GetSession(false); session != nil {
		if language, ok := session.GetAttribute(localeKey + ".LOCALE").(string); ok {
			tag = strings.NewReplacer("_", "-", " ", "-").Replace(language)
		}
		if !request.IsRequestedSessionIdValid() {
			suffix = ";jsessionid=" + session.GetId()
		}
	}
	lang, region, _ := strings.Cut(tag, "-")
	lang = strings.ToLower(lang)
	tag = lang
	if region != "" {
		tag += "-" + strings.ToUpper(region)
	}
	bundle := v.Messages[lang]
	if bundle == nil {
		bundle = v.Messages[""]
	}
	w.Header().Set("Content-Type", "text/html;charset=UTF-8")
	w.Header().Set("Content-Language", tag)
	var b strings.Builder
	for _, part := range v.Parts {
		switch part.Kind {
		case "text":
			b.WriteString(part.Value)
		case "link":
			b.WriteString(part.Value + suffix)
		case "message":
			b.WriteString(bundle[part.Value])
		default:
			panic("unresolved template expression")
		}
	}
	if _, err := io.WriteString(w, b.String()); err != nil {
		log.Print(err)
	}
}
