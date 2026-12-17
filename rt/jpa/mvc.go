// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"fmt"
	"log"
	"net/http"
	"slices"
	"strings"
	"unicode"

	"github.com/marcelocantos/jago/rt/web"
)

var xmlMedia = []web.MediaType{
	{Type: "application", Subtype: "xml"},
	{Type: "text", Subtype: "xml"},
	{Type: "application", Subtype: "*+xml"},
}

// JAXB RI's UTF-8 writer escapes element text, leaving quotes, tabs and
// newlines unchanged. Names and property order come from the JAXB model.
var escapeXML = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", "\r", "&#13;")

func writeXML(w http.ResponseWriter, xml *XML, rows []object) {
	data := marshalXML(xml.Root, rows, xml.Items)
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write([]byte(data)); err != nil {
		log.Print(err)
	}
}

func marshalXML(root string, rows []object, items XMLField) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString("<" + root)
	if len(rows) == 0 {
		b.WriteString("/>")
		return b.String()
	}
	b.WriteString(">")
	writeElements(&b, items, rows)
	b.WriteString("</" + root + ">")
	return b.String()
}

func writeElements(b *strings.Builder, item XMLField, rows []object) {
	for _, row := range rows {
		b.WriteString("<" + item.Name + ">")
		for _, field := range item.Children {
			v := row[field.Property]
			if v == nil {
				continue
			}
			if len(field.Children) > 0 {
				writeElements(b, field, v.([]object))
				continue
			}
			b.WriteString("<" + field.Name + ">")
			b.WriteString(escapeXML.Replace(fmt.Sprint(v)))
			b.WriteString("</" + field.Name + ">")
		}
		b.WriteString("</" + item.Name + ">")
	}
}

func isXML(media web.MediaType) bool { return slices.ContainsFunc(xmlMedia, media.CompatibleWith) }

// LocaleChangeInterceptor runs before binding. A reset never creates a
// session. A session locale accompanies requests between calls, but does
// not change the scalar, locale-independent values in these read plans.
func changeLocale(c *web.Ctx, param string) bool {
	request, _ := c.Servlet()
	value := request.GetParameter(param)
	if value == web.NullString {
		return true
	}
	if !validLocaleValue(value) {
		return false
	}
	if session := request.GetSession(value != ""); session != nil {
		if value == "" {
			session.RemoveAttribute(localeKey + ".LOCALE")
		} else {
			session.SetAttribute(localeKey+".LOCALE", value)
		}
		session.RemoveAttribute(localeKey + ".TIME_ZONE")
	}
	return true
}

// validLocaleValue is Spring's validateLocalePart over the whole value:
// letters, digits, space, '_', '-' and '#' (a char outside the BMP is two
// surrogates, neither a letter nor a digit). Anything else is an
// IllegalArgumentException, which the interceptor does not catch.
func validLocaleValue(value string) bool {
	for _, r := range value {
		if r > 0xffff || (!unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(" _-#", r)) {
			return false
		}
	}
	return true
}
