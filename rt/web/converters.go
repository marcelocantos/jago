// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"net/http"
	"strconv"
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
	// CanWrite and CanRead are the witness's answers for the types of the
	// handlers (MVCConverter); nil says nothing (the converter is then
	// assumed to read and to write any type its media types allow).
	CanWrite, CanRead map[string]MVCConverterType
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
		out[i] = MessageConverter{Class: c.Class, MediaTypes: c.MediaTypes, Modelled: modelledConverters[c.Class], CanWrite: c.CanWrite, CanRead: c.CanRead}
	}
	return out, nil
}

// foreignOf returns the unmodelled converters of a list, and their class
// names.
func foreignOf(list []MessageConverter) (foreign []MessageConverter, names []string) {
	for _, c := range list {
		if !c.Modelled {
			foreign = append(foreign, c)
			names = append(names, c.Class)
		}
	}
	return foreign, names
}

// ---- what converters read and write, as Spring decides it

// bodyKind is what a body is, for the converters this pack models: they
// read and write a String, a byte array, a form, and (Jackson) anything.
type bodyKind int

const (
	kindString bodyKind = iota + 1
	kindBytes
	kindJSON
	kindProblem
	kindForm
)

// bodyType is a body's kind and its declared type as the dump spells it
// (MVCRoute.returns, the type of a @RequestBody parameter), the key of an
// unmodelled converter's facts.
type bodyType struct {
	kind bodyKind
	typ  string
}

// The types the witness may state facts for beside the handlers' own: the
// body of Boot's error controller and Spring's ProblemDetail.
const (
	TypeProblemDetail = "org.springframework.http.ProblemDetail"
	TypeErrorBody     = "java.util.Map<java.lang.String, java.lang.Object>"
	typeString        = "java.lang.String"
	typeBytes         = "byte[]"
)

// BodyAny is a Route.BodyType for a mapping whose body may be read through
// the converters as a type the facts cannot name.
const BodyAny = "*"

func isJacksonConverter(c MessageConverter) bool {
	switch simpleName(c.Class) {
	case "MappingJackson2HttpMessageConverter", "JacksonJsonHttpMessageConverter":
		return true
	}
	return false
}

func mediaList(list []string) []MediaType {
	var out []MediaType
	for _, m := range list {
		if mt, err := ParseMediaType(m); err == nil {
			out = append(out, mt)
		}
	}
	return out
}

// writes is canWrite(type, null) of a converter for a body and the media
// types it then contributes to the producible ones. A converter this pack models is
// answered from what it is; an unmodelled one from the witness's facts for
// the declared type, or, with none, as one that writes anything its media
// types allow.
func (c MessageConverter) writes(b bodyType, assume bool) (can bool, types []MediaType) {
	if c.Modelled {
		switch {
		case simpleName(c.Class) == "ByteArrayHttpMessageConverter":
			return b.kind == kindBytes, mediaList(c.MediaTypes)
		case simpleName(c.Class) == "StringHttpMessageConverter":
			return b.kind == kindString, mediaList(c.MediaTypes)
		case isJacksonConverter(c):
			if b.kind == kindProblem {
				// MappingJackson2HttpMessageConverter and JacksonJsonHttpMessageConverter
				// override getMediaTypesForProblemDetail with application/problem+json
				// (6.2.19 line 98; 7.0.3, 7.0.10 and 7.1.0 line 119).
				return true, []MediaType{MediaProblemJSON}
			}
			return b.kind != kindForm, mediaList(c.MediaTypes)
		}
		return false, mediaList(c.MediaTypes)
	}
	if b.kind == kindProblem && omitsProblemDetail(c) {
		return false, nil
	}
	return c.fact(c.CanWrite, b, assume)
}

// omitsProblemDetail is a converter that contributes nothing a ProblemDetail
// can be written as. getProducibleMediaTypes adds getSupportedMediaTypes(valueClass)
// only from a converter that can write the class (AbstractMessageConverterMethodProcessor:
// 6.2.19 lines 421-443, 7.0.3 and 7.0.10 lines 421-443, 7.1.0 lines 543-566).
// AbstractJackson2HttpMessageConverter.getSupportedMediaTypes (6.2.19 line 209) and
// AbstractJacksonHttpMessageConverter.getSupportedMediaTypes (7.0.3, 7.0.10 and 7.1.0
// line 245) return getMediaTypesForProblemDetail for a ProblemDetail, and that base
// method returns an empty list (6.2.19 line 221; 7.0.3, 7.0.10 and 7.1.0 line 257).
// The YAML converters do not override it. Jaxb2RootElementHttpMessageConverter.canWrite
// (6.2.19 line 126, 7.1.0 line 125) is false: ProblemDetail has no @XmlRootElement. A witness fact that
// says one of these writes a ProblemDetail is canWrite(type, null) against the
// class-less media types. The class-specific list is empty, and every recorded line
// writes the ProblemDetail as application/problem+json.
func omitsProblemDetail(c MessageConverter) bool {
	switch simpleName(c.Class) {
	case "JacksonYamlHttpMessageConverter", "MappingJackson2YamlHttpMessageConverter",
		"Jaxb2RootElementHttpMessageConverter":
		return true
	}
	return false
}

// supported is getSupportedMediaTypes(type) of an unmodelled converter: the
// list of the converter's media types if it can read or write the type,
// none otherwise (HttpMessageConverter.getSupportedMediaTypes(Class)). It is
// what a 406 or a 415 lists. The witness's fact for the type answers it; with
// none the converter is assumed to read and write it.
func (c MessageConverter) supported(b bodyType, assume bool) []MediaType {
	if b.kind == kindProblem && omitsProblemDetail(c) {
		return nil
	}
	w, wok := c.CanWrite[b.typ]
	r, rok := c.CanRead[b.typ]
	if b.typ == "" || !wok && !rok {
		if assume {
			return mediaList(c.MediaTypes)
		}
		return nil
	}
	for _, f := range []struct {
		fact MVCConverterType
		ok   bool
	}{{w, wok}, {r, rok}} {
		if f.ok && f.fact.Supported {
			if len(f.fact.MediaTypes) > 0 {
				return mediaList(f.fact.MediaTypes)
			}
			return mediaList(c.MediaTypes)
		}
	}
	return nil
}

// reads is canRead(type, null) and getSupportedMediaTypes(type).
func (c MessageConverter) reads(b bodyType, assume bool) (can bool, types []MediaType) {
	if c.Modelled {
		switch {
		case simpleName(c.Class) == "ByteArrayHttpMessageConverter":
			return b.kind == kindBytes, mediaList(c.MediaTypes)
		case simpleName(c.Class) == "StringHttpMessageConverter":
			return b.kind == kindString, mediaList(c.MediaTypes)
		case isJacksonConverter(c):
			return b.kind != kindForm, mediaList(c.MediaTypes)
		case strings.HasSuffix(simpleName(c.Class), "FormHttpMessageConverter"):
			return b.kind == kindForm, mediaList(c.MediaTypes)
		}
		return false, mediaList(c.MediaTypes)
	}
	return c.fact(c.CanRead, b, assume)
}

// fact is the witness's answer for a type, or, where it has none, assume:
// whether the converter is taken to read or write it. A caller that does not
// know takes both (the verdicts below).
func (c MessageConverter) fact(facts map[string]MVCConverterType, b bodyType, assume bool) (bool, []MediaType) {
	types := mediaList(c.MediaTypes)
	if f, ok := facts[b.typ]; ok && b.typ != "" {
		if len(f.MediaTypes) > 0 {
			types = mediaList(f.MediaTypes)
		}
		return f.Supported, types
	}
	return assume, types
}

// knows is whether the witness answered for the type.
func knows(facts map[string]MVCConverterType, typ string) bool {
	_, ok := facts[typ]
	return ok && typ != ""
}

// canWriteAs is canWrite(type, selected): the converter can write the type
// and one of its media types is compatible with the selected one.
func (c MessageConverter) canWriteAs(b bodyType, selected MediaType, assume bool) bool {
	can, _ := c.writes(b, assume)
	return can && compatibleWithAny(mediaList(c.MediaTypes), selected)
}

func (c MessageConverter) canReadAs(b bodyType, ct MediaType, assume bool) bool {
	can, _ := c.reads(b, assume)
	return can && compatibleWithAny(mediaList(c.MediaTypes), ct)
}

func compatibleWithAny(types []MediaType, m MediaType) bool {
	for _, t := range types {
		if t.CompatibleWith(m) {
			return true
		}
	}
	return false
}

// determineCompatibleMediaTypes is AbstractMessageConverterMethodProcessor's:
// each producible type some acceptable one is compatible with, as the more
// specific of the two (with the acceptable one's quality), without repeats.
func determineCompatibleMediaTypes(acceptable, producible []MediaType) []MediaType {
	var out []MediaType
	seen := map[string]bool{}
	for _, a := range acceptable {
		for _, p := range producible {
			if !a.CompatibleWith(p) {
				continue
			}
			// getMostSpecificMediaType: the producible type takes the
			// acceptable one's quality; the acceptable one wins a tie.
			pq := p
			if q, ok := a.Param("q"); ok {
				pq = p.WithoutQuality()
				pq.Params = append(pq.Params, [2]string{"q", q})
			}
			m := a
			if pq.moreSpecific(a) {
				m = pq
			}
			if k := m.String(); !seen[k] {
				seen[k] = true
				out = append(out, m)
			}
		}
	}
	return out
}

// writeOutcome is what Spring's writeWithMessageConverters does about a
// body, as far as the converters this pack does not model are concerned.
type writeOutcome struct {
	// sig says what the answer is, for comparing worlds: the selected media
	// type and the converter that writes it, or the failure.
	sig string
	// writer is the unmodelled converter that writes the answer.
	writer *MessageConverter
	// listed is an unmodelled converter whose media types a 406 lists
	// (the exception names the media types of every converter).
	listed *MessageConverter
}

// negotiateWrite is writeWithMessageConverters for a body of type b: the
// content type the handler set, else the acceptable types of the request
// against the producible ones (the mapping's produces condition, or else
// those of the converters that can write the type), the first concrete of
// their compatible intersection by specificity and quality, then the first
// converter in order that can write that type. The text is the Framework's
// (6.2.19, 7.0.3, 7.0.10, 7.1.0 carry the same method).
func (a *App) negotiateWrite(acceptable []MediaType, b bodyType, produces []MediaType, preset *MediaType, world uint64) writeOutcome {
	var selected MediaType
	haveSelected := false
	if preset != nil && preset.Concrete() {
		selected, haveSelected = *preset, true
	} else {
		producible := produces
		fromConverters := len(producible) == 0
		var contributor *MessageConverter
		if fromConverters {
			seen := map[string]bool{}
			for i := range a.converters {
				c := &a.converters[i]
				can, types := c.writes(b, world>>uint(i)&1 == 1)
				if !can {
					continue
				}
				if !c.Modelled && contributor == nil && len(types) > 0 {
					contributor = c
				}
				for _, t := range types {
					if k := t.String(); !seen[k] {
						seen[k] = true
						producible = append(producible, t)
					}
				}
			}
			if len(producible) == 0 {
				producible = []MediaType{MediaAll}
			}
		}
		compatible := determineCompatibleMediaTypes(acceptable, producible)
		if len(compatible) == 0 && b.kind == kindProblem {
			compatible = determineCompatibleMediaTypes([]MediaType{MediaProblemJSON, {Type: "application", Subtype: "problem+xml"}}, producible)
		}
		if len(compatible) == 0 {
			// HttpMediaTypeNotAcceptableException(producibleTypes).
			return writeOutcome{sig: "406", listed: contributor}
		}
		sortBySpecificity(compatible)
		for _, m := range compatible {
			if m.Concrete() {
				selected, haveSelected = m, true
				break
			}
			if m.EqualsTypeAndSubtype(MediaAll) || m.Type == "application" && m.Subtype == "*" {
				selected, haveSelected = MediaOctet, true
				break
			}
		}
	}
	if haveSelected {
		selected = selected.WithoutQuality()
		for i := range a.converters {
			if c := &a.converters[i]; c.canWriteAs(b, selected, world>>uint(i)&1 == 1) {
				if !c.Modelled {
					return writeOutcome{writer: c}
				}
				return writeOutcome{sig: "write " + selected.String() + " by " + strconv.Itoa(i)}
			}
		}
	}
	if preset != nil || len(produces) > 0 {
		return writeOutcome{sig: "not writable"} // HttpMessageNotWritableException
	}
	// HttpMediaTypeNotAcceptableException(getSupportedMediaTypes(body.getClass())):
	// the media types of every converter, whether it can write the type.
	for i := range a.converters {
		if c := &a.converters[i]; !c.Modelled {
			if len(c.supported(b, world>>uint(i)&1 == 1)) > 0 {
				return writeOutcome{sig: "406", listed: c}
			}
		}
	}
	return writeOutcome{sig: "406"}
}

// worlds are the possible worlds of the converters the witness has no fact
// for about a type: each taken to read or write it, or not. Spring's answer
// is the one of the world there is; this pack's is one it can give only if
// it is the same in all of them, and goes through no unmodelled converter in
// any.
func (a *App) worlds(known func(c MessageConverter) bool) []uint64 {
	var unknown []int
	for i, c := range a.converters {
		if !c.Modelled && !known(c) {
			unknown = append(unknown, i)
		}
	}
	worlds := make([]uint64, 1<<uint(len(unknown)))
	for w := range worlds {
		for j, i := range unknown {
			if w>>uint(j)&1 == 1 {
				worlds[w] |= 1 << uint(i)
			}
		}
	}
	return worlds
}

// writeVerdict is negotiateWrite in every possible world: why the answer
// is not this pack's, or "".
func (a *App) writeVerdict(acceptable []MediaType, b bodyType, produces []MediaType, preset *MediaType) string {
	first := ""
	for n, w := range a.worlds(func(c MessageConverter) bool { return knows(c.CanWrite, b.typ) }) {
		o := a.negotiateWrite(acceptable, b, produces, preset, w)
		switch {
		case o.writer != nil:
			return "the message converter " + o.writer.Class + " may write the answer"
		case o.listed != nil:
			return "the 406 would list the media types of the message converter " + o.listed.Class
		case n == 0:
			first = o.sig
		case o.sig != first:
			return "what the message converters this pack does not model can write decides the answer (" + first + ", or " + o.sig + ")"
		}
	}
	return ""
}

// returnKinds are the kinds of body a handler's return type may be written
// as; none for a handler that returns nothing.
func returnKinds(returns string) []bodyType {
	t := returns
	for {
		inner, ok := nestedType(t, "org.springframework.http.ResponseEntity", "org.springframework.http.HttpEntity")
		if !ok {
			break
		}
		t = inner
	}
	switch t {
	case "void", "java.lang.Void":
		return nil
	case typeString, "java.lang.CharSequence":
		return []bodyType{{kindString, typeString}}
	case typeBytes:
		return []bodyType{{kindBytes, typeBytes}}
	case TypeProblemDetail:
		return []bodyType{{kindProblem, t}}
	case "", "?", "java.lang.Object":
		// Written as what the value is at run time.
		return []bodyType{{kindString, typeString}, {kindBytes, typeBytes}, {kindJSON, ""}, {kindProblem, TypeProblemDetail}}
	}
	if len(t) == 1 && t[0] >= 'A' && t[0] <= 'Z' {
		return returnKinds("")
	}
	return []bodyType{{kindJSON, t}}
}

// readKinds are the kinds a @RequestBody parameter's type may be read as.
func readKinds(typ string) []bodyType {
	t := typ
	for {
		inner, ok := nestedType(t, "java.util.Optional", "org.springframework.http.HttpEntity", "org.springframework.http.RequestEntity")
		if !ok {
			break
		}
		t = inner
	}
	switch {
	case t == typeString:
		return []bodyType{{kindString, typeString}}
	case t == typeBytes:
		return []bodyType{{kindBytes, typeBytes}}
	case strings.HasPrefix(t, "org.springframework.util.MultiValueMap"):
		return []bodyType{{kindForm, t}}
	case t == "" || t == BodyAny || t == "?" || t == "java.lang.Object":
		return []bodyType{{kindString, typeString}, {kindBytes, typeBytes}, {kindJSON, ""}, {kindForm, ""}}
	}
	return []bodyType{{kindJSON, t}}
}

// nestedType is the type argument of a parameterized type of one of the
// named classes.
func nestedType(t string, classes ...string) (string, bool) {
	for _, c := range classes {
		if strings.HasPrefix(t, c+"<") && strings.HasSuffix(t, ">") {
			return strings.TrimSpace(t[len(c)+1 : len(t)-1]), true
		}
	}
	return "", false
}

// foreignConverter says why a request to a converted operation must go to
// the Java service although the operation is converted: an unmodelled
// converter may be the one Spring selects to read its body or to write the
// handler's answer, or its media types are in an answer's list (a 406 or a
// 415). It is decided before the handler runs, from what the request and
// the mapping say (the types the dump records, the produces and consumes
// conditions, the Accept and Content-Type headers), by the steps Spring
// takes (negotiateWrite, negotiateRead). What the handler decides at run
// time (a Content-Type it sets, the error it raises) is checked where the
// answer is written (Ctx.foreignWrite), which can only refuse it by name:
// the handler has run. Empty when the request is this pack's.
func (a *App) foreignConverter(q *request, route *Route) string {
	if route == nil {
		return ""
	}
	if why := a.foreignRead(q, route); why != "" {
		return why
	}
	if q.badAccept {
		// The 406 for an Accept header that does not parse names no media type.
		return ""
	}
	var produces []MediaType
	for _, e := range route.produces {
		if !e.negated {
			produces = append(produces, e.media)
		}
	}
	for _, b := range returnKinds(route.Returns) {
		if why := a.writeVerdict(q.accept, b, produces, nil); why != "" {
			return why
		}
	}
	return ""
}

// readOutcome is readWithMessageConverters for a body of type b: the
// request's Content-Type (octet-stream when it has none) against the
// converters in order; the first that can read it reads it.
type readOutcome struct {
	sig      string
	reader   *MessageConverter // an unmodelled converter that reads the body
	listed   *MessageConverter // one named in the 415
	noReader bool
}

func (a *App) negotiateRead(q *request, b bodyType, world uint64) readOutcome {
	if q.badContent {
		// HttpMediaTypeNotSupportedException(message, getSupportedMediaTypes(type)).
		return a.read415(b, world, "415 bad type")
	}
	ct := MediaOctet
	if q.contentType != nil {
		ct = *q.contentType
	}
	for i := range a.converters {
		c := &a.converters[i]
		if !c.canReadAs(b, ct, world>>uint(i)&1 == 1) {
			continue
		}
		if !c.Modelled {
			if q.hasBody {
				return readOutcome{reader: c}
			}
			return readOutcome{sig: "empty"} // an empty body is handled without the converter
		}
		if !q.hasBody {
			return readOutcome{sig: "empty"}
		}
		return readOutcome{sig: "read by " + strconv.Itoa(i)}
	}
	if q.contentType == nil && !q.hasBody || !a.readsMethod(q.method) {
		return readOutcome{sig: "null"}
	}
	return a.read415(b, world, "415")
}

func (a *App) read415(b bodyType, world uint64, sig string) readOutcome {
	for i := range a.converters {
		if c := &a.converters[i]; !c.Modelled && len(c.supported(b, world>>uint(i)&1 == 1)) > 0 {
			return readOutcome{sig: sig, listed: c}
		}
	}
	return readOutcome{sig: sig}
}

// foreignRead is negotiateRead in every possible world.
func (a *App) foreignRead(q *request, route *Route) string {
	typ := route.BodyType
	if typ == "" {
		if route.Returns != "" {
			return "" // the mapping reads no body through a converter
		}
		typ = BodyAny
	}
	for _, b := range readKinds(typ) {
		first := ""
		for n, w := range a.worlds(func(c MessageConverter) bool { return knows(c.CanRead, b.typ) }) {
			o := a.negotiateRead(q, b, w)
			switch {
			case o.reader != nil:
				return "the message converter " + o.reader.Class + " may read this body"
			case o.listed != nil:
				return "the 415 would list the media types of the message converter " + o.listed.Class
			case n == 0:
				first = o.sig
			case o.sig != first:
				return "what the message converters this pack does not model can read decides the answer (" + first + ", or " + o.sig + ")"
			}
		}
	}
	return ""
}

// readsMethod is SUPPORTED_METHODS of AbstractMessageConverterMethodArgumentResolver:
// a request of another method with no matching converter reads null; Framework
// 7.1 (Boot 4.2) adds QUERY.
func (a *App) readsMethod(m string) bool {
	switch m {
	case http.MethodPost, http.MethodPut, http.MethodPatch:
		return true
	case "QUERY":
		return a.boot42()
	}
	return false
}

// foreignRefusal is what writing an answer panics with when an unmodelled
// converter would write it, or be named in its 406, and the request was not
// handed to Java before the handler ran (the handler set a Content-Type,
// or raised the error being written): refused by name.
type foreignRefusal struct{ why string }

// foreignWrite is negotiateWrite at the point an answer is written, from
// what the handler and the exception handlers did: the Content-Type they
// set, and no produces condition for an error. The request is then not
// forwarded (the handler has run); it is refused by name.
func (c *Ctx) foreignWrite(b bodyType) {
	a := c.app
	if len(a.foreign) == 0 || c.q.badAccept {
		return
	}
	var preset *MediaType
	if ct := c.res.header.Get("Content-Type"); ct != "" {
		if m, err := ParseMediaType(ct); err == nil {
			preset = &m
		}
	}
	inError := c.req != nil && c.req.dispatch == DispatchError
	var produces []MediaType
	if c.route != nil && !c.resolving && !inError {
		// The mapping's own answer: its declared type is the key of the facts.
		for _, rk := range returnKinds(c.route.Returns) {
			if rk.kind == b.kind {
				b.typ = rk.typ
				break
			}
		}
		for _, e := range c.route.produces {
			if !e.negated {
				produces = append(produces, e.media)
			}
		}
	}
	if why := a.writeVerdict(c.q.accept, b, produces, preset); why != "" {
		panic(foreignRefusal{why})
	}
}
