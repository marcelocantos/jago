// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"strings"
)

// MessageConverter is one HttpMessageConverter of the application, in the order
// Spring consults them, as the witness recorded it.
type MessageConverter struct {
	Class string
	// MediaTypes are getSupportedMediaTypes() of the converter.
	MediaTypes []string
	// Modelled is set for the converters this pack reproduces; the rest are
	// what a request may be routed to the Java service for.
	Modelled bool
}

// Converters is the converter list of the dump for Config.Converters, each
// converter marked modelled or not. The error is for a dump that lists no
// converters at all: that cannot be shown to be anything (re-record the
// witness). An unmodelled converter is not an error: the requests it may
// serve go to the Java service (README, "Message converters").
func (d *MVCDump) ConverterPlan() ([]MessageConverter, error) {
	if d.MessageConverters == nil {
		return nil, d.ConverterRefusal()
	}
	out := make([]MessageConverter, len(d.MessageConverters))
	for i, c := range d.MessageConverters {
		out[i] = MessageConverter{Class: c.Class, MediaTypes: c.MediaTypes, Modelled: modelledConverters[c.Class]}
	}
	return out, nil
}

// foreign returns the media types and class names of the unmodelled
// converters of a list.
func foreignOf(list []MessageConverter) (types []MediaType, names []string) {
	for _, c := range list {
		if c.Modelled {
			continue
		}
		names = append(names, c.Class)
		for _, m := range c.MediaTypes {
			if mt, err := ParseMediaType(m); err == nil {
				types = append(types, mt)
			}
		}
	}
	return types, names
}

// foreignConverter says why a request to a converted operation must go to
// the Java service although the operation is converted: an unmodelled
// converter may be the one Spring selects to read its body or to write
// its answer, and nothing the witness records rules that out. The
// decision is made before the handler runs, from what the request and the
// mapping say, as Spring's own is: an unmodelled converter is assumed to
// read and to write any type its media types allow. Empty when the
// request is this pack's.
//
// Reading: a body whose Content-Type is not one only this pack's
// converters read (JSON, and a form) or is also claimed by an unmodelled
// converter.
//
// Writing: an Accept (none is */*) that an unmodelled converter's media
// types are compatible with, among the types the mapping's produces
// condition leaves; or no acceptable type at all (the 406 lists the
// types of every converter).
func (a *App) foreignConverter(q *request, route *Route) string {
	compatible := func(m MediaType) bool {
		for _, f := range a.foreign {
			if m.CompatibleWith(f) {
				return true
			}
		}
		return false
	}
	names := strings.Join(a.foreignNames, ", ")
	if q.hasBody {
		ct := MediaOctet
		if q.contentType != nil {
			ct = *q.contentType
		}
		own := MediaJSON.Includes(ct) || MediaJSONPlus.Includes(ct)
		if q.badContent || !own || compatible(ct) {
			return "the message converter " + names + " may read this body"
		}
	}
	if q.badAccept {
		return "the message converter " + names + " is not shown to leave the Accept header's meaning alone"
	}
	acceptable := q.accept
	if len(acceptable) == 0 {
		acceptable = []MediaType{MediaAll}
	}
	producible := func(a MediaType) bool { return true }
	if route != nil && len(route.produces) > 0 {
		var types []MediaType
		for _, e := range route.produces {
			if !e.negated {
				types = append(types, e.media)
			}
		}
		producible = func(m MediaType) bool {
			for _, t := range types {
				if m.CompatibleWith(t) {
					return true
				}
			}
			return false
		}
	}
	any, json := false, false
	for _, m := range acceptable {
		if !producible(m) {
			continue
		}
		any = true
		if compatible(m) {
			return "the message converter " + names + " may write the answer for Accept " + m.String()
		}
		if m.CompatibleWith(MediaJSON) || m.CompatibleWith(MediaJSONPlus) {
			json = true
		}
	}
	if !any || !json {
		// What the pack cannot write is a 406 (or a 415), whose Accept
		// header lists the media types of every converter.
		return "an answer this pack cannot make would be a 406 naming the media types of " + names
	}
	return ""
}
