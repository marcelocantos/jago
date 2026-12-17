// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/json"
)

// ---- what a handler adapter calls to write a result

// ResponseStatus applies a method's @ResponseStatus after it returned.
// With a reason Spring calls sendError and ignores the return value.
func (c *Ctx) ResponseStatus(code int, reason string) {
	if reason != "" {
		c.SendError(code, reason)
		c.res.handled = true
		return
	}
	c.setStatus(code)
}

// Text writes a String return value; a null String writes nothing.
func (c *Ctx) Text(s string) {
	if c.res.handled || s == NullString {
		return
	}
	c.write(s, nil)
}

// Body writes a @ResponseBody return value as type t; null writes nothing.
func (c *Ctx) Body(t *json.Type, v any) {
	if c.res.handled || c.app.cfg.JSON.IsNull(v) {
		return
	}
	c.write(v, t)
}

// Problem writes a ProblemDetail return value.
func (c *Ctx) Problem(p *ProblemDetail) {
	if c.res.handled || p == nil {
		return
	}
	// A ProblemDetail returned from a handler sets the response status.
	if p.Status != 0 {
		c.setStatus(p.Status)
	}
	c.entityBody = true
	defer func() { c.entityBody = false }()
	c.writeProblem(p)
}

// Entity writes a ResponseEntity return value: status, headers, then
// the body as type t (the entity's type argument; json.ObjectType when
// it is a wildcard or Object). A null entity writes nothing.
func (c *Ctx) Entity(e *ResponseEntity, t *json.Type) {
	if c.res.handled || e == nil {
		return
	}
	c.entityBody = true
	defer func() { c.entityBody = false }()
	// The entity's headers reach the response only when its body is
	// written (ServletServerHttpResponse.writeHeaders): a failure to
	// write it (406, no converter) leaves them behind.
	saved := c.res.header.Clone()
	// What isResourceNotModified leaves on the response: the validators,
	// set again by checkNotModified, survive a failure to write the body.
	var validators http.Header
	defer func() {
		if r := recover(); r != nil {
			if _, notAcceptable := r.(*HttpMediaTypeNotAcceptableException); notAcceptable && !c.app.spring71() {
				// Before Spring 7.1 the entity's headers reach the response when its
				// body is written, and a 406 leaves them behind; 7.1 sets them first.
				c.res.header = saved
				for name, values := range validators {
					c.res.header[name] = values
				}
			}
			panic(r)
		}
	}()
	e.Headers.Each(func(name string, values []string) {
		key := http.CanonicalHeaderKey(name)
		if key == "Vary" || c.out != nil {
			// ServletServerHttpResponse adds each value through the
			// response, a wrapper's included.
			for _, v := range values {
				c.addResponseHeader(key, v)
			}
			return
		}
		c.res.header[key] = append([]string{}, values...)
	})
	c.setStatus(e.Status)
	if e.Status == http.StatusOK && (c.Request.Method == http.MethodGet || c.Request.Method == http.MethodHead) {
		// HttpEntityMethodProcessor.isResourceNotModified: the entity's
		// validators leave its headers, and checkNotModified puts them back
		// (formatted, and for GET and HEAD) after it has judged the request.
		etag := c.res.header.Get("ETag")
		lastModified := lastModifiedOf(c.res.header.Get("Last-Modified"))
		c.res.header.Del("ETag")
		c.res.header.Del("Last-Modified")
		notModified := c.checkNotModified(etag, lastModified)
		validators = http.Header{}
		for _, name := range []string{"Etag", "Last-Modified"} {
			if v := c.res.header.Values(name); len(v) > 0 {
				validators[name] = v
			}
		}
		if notModified {
			return
		}
	}
	if e.Body == nil || c.app.cfg.JSON.IsNull(e.Body) {
		return
	}
	if p, ok := e.Body.(*ProblemDetail); ok {
		c.writeProblem(p)
		return
	}
	if t == nil {
		t = json.ObjectType
	}
	c.write(e.Body, t)
}

// ---- writeWithMessageConverters

var (
	stringProducible = []MediaType{MediaTextPlain, MediaAll, MediaJSON, MediaJSONPlus}
	bytesProducible  = []MediaType{MediaOctet, MediaAll, MediaJSON, MediaJSONPlus}
	jsonProducible   = []MediaType{MediaJSON, MediaJSONPlus}
	problemTypes     = []MediaType{MediaProblemJSON}
)

func jsonCompatible(m MediaType) bool {
	return MediaJSON.Includes(m) || MediaJSONPlus.Includes(m) || m.CompatibleWith(MediaJSON) && !m.Concrete()
}

// acceptable is the request's acceptable media types, most specific
// first; an unparsable Accept header raises 406.
func (c *Ctx) acceptable() []MediaType {
	if c.q.badAccept {
		value := strings.Join(c.Request.Header.Values("Accept"), ", ")
		_, err := ParseMediaTypes(value)
		msg := "Too many elements"
		if err != nil {
			msg = err.Error()
		}
		panic(newNotAcceptable(nil, "Could not parse 'Accept' header ["+value+"]: "+msg))
	}
	return c.q.accept
}

// SelectResponseMedia uses the ordinary MVC write path after a witnessed
// handler has produced a value. A 406 here occurs after its transaction.
func (c *Ctx) SelectResponseMedia(producible []MediaType) MediaType {
	return c.selectMediaType(bodyType{}, producible, nil)
}

// selectMediaType chooses the media type for a body given what the
// converters can produce for it.
func (c *Ctx) selectMediaType(b bodyType, producible []MediaType, fallback []MediaType) MediaType {
	c.foreignWrite(b)
	if ct := c.res.header.Get("Content-Type"); ct != "" {
		if m, err := ParseMediaType(ct); err == nil && m.Concrete() {
			return m
		}
	}
	acceptable := c.acceptable()
	// The mapping's produces condition restricts what its own result is
	// written as; an exception handler's result is free of it.
	if c.route != nil && len(c.route.produces) > 0 && !c.resolving {
		producible = nil
		for _, e := range c.route.produces {
			if !e.negated {
				producible = append(producible, e.media)
			}
		}
	}
	compatible := func(producible []MediaType) []MediaType {
		var out []MediaType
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
				if pq.moreSpecific(a) {
					out = append(out, pq)
				} else {
					out = append(out, a)
				}
			}
		}
		return out
	}
	types := compatible(producible)
	if len(types) == 0 && fallback != nil {
		types = compatible(fallback)
		if len(types) == 0 {
			types = fallback
		}
	}
	if len(types) == 0 {
		panic(newNotAcceptable(producible, ""))
	}
	sortBySpecificity(types)
	for _, t := range types {
		if t.Concrete() {
			return t.WithoutQuality()
		}
		if t.EqualsTypeAndSubtype(MediaAll) || (t.Type == "application" && t.Subtype == "*") {
			return MediaOctet
		}
	}
	panic(newNotAcceptable(producible, ""))
}

// write is AbstractMessageConverterMethodProcessor.writeWithMessageConverters
// for a non-null body: a String, a byte array, or a value for Jackson.
func (c *Ctx) write(v any, t *json.Type) {
	if s := c.res.status / 100; c.q.badAccept && (s == 4 || s == 5) {
		// An Accept header that does not parse: Spring leaves the body
		// of an error response out rather than fail again.
		return
	}
	switch x := v.(type) {
	case string:
		preset := c.res.header.Get("Content-Type") != ""
		m := c.selectMediaType(bodyType{kindString, typeString}, stringProducible, nil)
		if m.EqualsTypeAndSubtype(MediaOctet) && !preset {
			// AbstractHttpMessageConverter.addDefaultHeaders: a converter
			// writes its own default type where the negotiated one is
			// application/octet-stream (a String's is text/plain).
			m = MediaTextPlain
		}
		// StringHttpMessageConverter adds its charset to the type it
		// chose, except for JSON; a Content-Type the handler set stays.
		if _, has := m.Param("charset"); !has && !preset && !(MediaJSON.Includes(m) || m.Type == "application" && strings.HasSuffix(m.Subtype, "+json")) {
			m = m.WithCharset("UTF-8")
		}
		body := []byte(x)
		if cs, _ := m.Param("charset"); strings.EqualFold(cs, "ISO-8859-1") || strings.EqualFold(cs, "US-ASCII") {
			body = latin1(x)
		}
		c.commit(m, body)
		c.res.explicitLength = true
	case []int8:
		// ByteArrayHttpMessageConverter writes for any media type.
		m := c.selectMediaType(bodyType{kindBytes, typeBytes}, bytesProducible, nil)
		raw := make([]byte, len(x))
		for i, b := range x {
			raw[i] = byte(b)
		}
		c.commit(m, raw)
		c.res.explicitLength = true
	default:
		m := c.selectMediaType(bodyType{kindJSON, jsonTypeName(t)}, jsonProducible, nil)
		if !jsonCompatible(m) {
			panic(newNotWritable("No converter for ["+className(t)+"] with preset Content-Type '"+c.res.header.Get("Content-Type")+"'", nil))
		}
		c.writeJSON(m, v, t)
	}
}

// jsonTypeName is the declared type of a value Jackson writes, as the dump
// spells it, for an unmodelled converter's facts: the witness records them
// for the types of the handlers, the error body and ProblemDetail, and a
// type it has none for is written as one the converter may write.
func jsonTypeName(t *json.Type) string {
	if t == nil {
		return ""
	}
	return t.Java
}

func className(t *json.Type) string {
	if t == nil {
		return "class java.lang.Object"
	}
	return "class " + t.Class
}

func latin1(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		if r > 0xFF {
			out = append(out, '?')
		} else {
			out = append(out, byte(r))
		}
	}
	return out
}

// tomcatOutputBuffer is the size of Tomcat's response buffer: it commits
// the response (sends the status and headers) when more than this many
// bytes have been written.
const tomcatOutputBuffer = 8192

func (c *Ctx) writeJSON(m MediaType, v any, t *json.Type) {
	if t == nil {
		t = json.ObjectType
	}
	body, err := c.app.cfg.JSON.Write(t, v)
	if err != nil {
		if we, ok := err.(*json.WriteError); ok {
			if we.NotImplemented {
				// The JSON pack's own gap, not an exception of Jackson's:
				// no exception handler may answer for it.
				panic(packRefusal{we.Message})
			}
			if len(we.Partial) > tomcatOutputBuffer {
				// The generator had written more than Tomcat buffers before it
				// failed, so the response was committed: its status is the one
				// already sent (200), its body what was written, closed, and the
				// exception can no longer change either.
				c.commit(m, we.Partial)
				c.res.flushed = true
				if we.Class == json.ClassDefinition {
					// An HttpMessageConversionException is no handler's: it
					// reaches the container, whose error page (Boot's) writes
					// its body after what was sent, with the status already
					// sent (200: the error body says so), and the connection
					// is dropped with the chunked body unfinished.
					partial := c.res.body
					c.exception = newConversion("Type definition error: "+we.Message, err)
					c.app.renderError(c)
					c.res.body = append(append([]byte{}, partial...), c.res.body...)
					c.res.aborted = true
				}
				return
			}
			if we.Class == json.ClassDefinition {
				panic(newConversion("Type definition error: "+we.Message, err))
			}
			panic(newNotWritable("Could not write JSON: "+we.Message, err))
		}
		// A type this pack refuses (Type.Unwritable and its kin): the
		// pack's gap, not an exception of Jackson's.
		panic(packRefusal{err.Error()})
	}
	c.commit(m, body)
	c.jsonWritten()
}

// jsonWritten records how the Jackson converter delimited its body: Spring
// 7.1 (Boot 4.2) writes it into a buffer first, so its length is known and sent;
// before it the converter flushed after writing, and the response was
// committed chunked.
func (c *Ctx) jsonWritten() {
	// A ResponseEntity or a ProblemDetail is written by HttpEntityMethodProcessor,
	// which still commits it before the length is known (chunked); a body
	// the handler returned as itself is written by the buffering converter.
	if c.app.spring71() && !c.entityBody {
		// Neither flushed nor given a length by the converter: complete when the
		// handler returns, as any other body (Content-Length while it fits
		// Tomcat's buffer).
		return
	}
	c.res.flushed = true
}

// commit sets the content type and body, with the Content-Disposition
// Spring adds against reflected file download.
func (c *Ctx) commit(m MediaType, body []byte) {
	c.setContentType(m.String())
	c.contentDisposition()
	c.res.body = body
}

// safeExtensions are the extensions Spring serves without a
// Content-Disposition, and the ones whose media type is an image, audio
// or video type or ends in +xml (which it derives from the servlet
// container's MIME table; this is the part of that table in common use).
var safeExtensions = map[string]bool{
	"txt": true, "text": true, "yml": true, "properties": true, "csv": true,
	"json": true, "xml": true, "atom": true, "rss": true,
	"png": true, "jpe": true, "jpeg": true, "jpg": true, "gif": true, "wbmp": true, "bmp": true,
	"ico": true, "svg": true, "svgz": true, "webp": true, "tif": true, "tiff": true, "avif": true, "heic": true,
	"mp3": true, "wav": true, "ogg": true, "oga": true, "m4a": true, "aac": true, "flac": true, "mid": true, "midi": true,
	"mp4": true, "m4v": true, "mov": true, "avi": true, "mpeg": true, "mpg": true, "webm": true, "ogv": true, "mkv": true,
	"xhtml": true, "xsl": true, "xslt": true, "rdf": true, "mathml": true, "xul": true,
}

func (c *Ctx) contentDisposition() {
	if c.res.header.Get("Content-Disposition") != "" {
		return
	}
	if s := c.res.status; s < 200 || (s > 299 && s < 400) {
		return
	}
	path := c.q.rawPath
	file := path[strings.LastIndexByte(path, '/')+1:]
	params := ""
	if i := strings.IndexByte(file, ';'); i >= 0 {
		params, file = file[i:], file[:i]
	}
	safe := func(name string) bool {
		name, _ = percentDecode(name)
		i := strings.LastIndexByte(name, '.')
		if i < 0 || i == len(name)-1 {
			return true
		}
		ext := strings.ToLower(name[i+1:])
		if strings.TrimSpace(ext) == "" || safeExtensions[ext] {
			return true
		}
		if c.pattern != "" && strings.HasSuffix(c.pattern, "."+ext) {
			return true
		}
		if ext == "html" && c.route != nil {
			for _, e := range c.route.produces {
				if !e.negated && e.media.EqualsTypeAndSubtype(MediaTextHTML) {
					return true
				}
			}
		}
		return false
	}
	if !safe(file) || !safe(params) {
		c.res.header.Add("Content-Disposition", "inline;filename=f.txt")
	}
}

// ---- ProblemDetail

func boxInt(v int) *int32 {
	x := int32(v)
	return &x
}

// writeProblem writes an RFC 9457 body. Spring negotiates it against
// application/problem+json and falls back to that type whatever the
// client accepts.
func (c *Ctx) writeProblem(p *ProblemDetail) {
	c.entityBody = true // written by HttpEntityMethodProcessor
	defer func() { c.entityBody = false }()
	if s := c.res.status / 100; c.q.badAccept && (s == 4 || s == 5) {
		// An Accept header that does not parse: Spring leaves the body of
		// an error response out rather than fail again (see write).
		return
	}
	jdk := c.app.cfg.JSON.Config().JDK
	m := jdk.NewMap("java.util.LinkedHashMap")
	instance := p.Instance
	if instance == NullString && !c.app.boot42() {
		// Boot 4.2 leaves an unset instance out of the body;
		// before it the request path stood in.
		instance = c.uri
	}
	// ProblemDetail is written NON_EMPTY: an empty title or detail is
	// left out like a null one.
	title, detail := problemTitle(p), p.Detail
	hasTitle, hasDetail := title != NullString && title != "", detail != NullString && detail != ""
	if c.app.boot4 {
		// Jackson 3 orders the members by name, and Spring 7 has no
		// default type: an unset one is left out.
		if hasDetail {
			jdk.Put(m, "detail", detail)
		}
		if instance != NullString {
			jdk.Put(m, "instance", instance)
		}
		jdk.Put(m, "status", boxInt(p.Status))
		if hasTitle {
			jdk.Put(m, "title", title)
		}
		if p.Type != "" {
			jdk.Put(m, "type", p.Type)
		}
	} else {
		jdk.Put(m, "type", problemType(p))
		if hasTitle {
			jdk.Put(m, "title", title)
		}
		jdk.Put(m, "status", boxInt(p.Status))
		if hasDetail {
			jdk.Put(m, "detail", detail)
		}
		jdk.Put(m, "instance", instance)
	}
	for _, prop := range p.Properties {
		jdk.Put(m, prop.Name, prop.Value)
	}
	media := c.selectMediaType(bodyType{kindProblem, TypeProblemDetail}, problemTypes, problemTypes)
	c.writeJSON(media, m, json.ObjectType)
}

// ---- Boot's error handling (BasicErrorController, DefaultErrorAttributes)

func (c *Ctx) include(setting, param string) bool {
	switch setting {
	case "always":
		return true
	case "on_param":
		v, ok := c.param(param)
		return ok && !(len(v) > 0 && strings.EqualFold(v[0], "false"))
	}
	return false
}

// renderError writes the error response for a sendError or an
// unresolved exception: what Boot's /error mapping produces.
func (a *App) renderError(c *Ctx) {
	if c.Request.Method == http.MethodTrace && !a.boot4 {
		// The error dispatch keeps the method, and on Boot 3 the
		// DispatcherServlet does not dispatch TRACE: the response stays
		// empty. Boot 4 renders the error.
		return
	}
	if !a.boot4 && isPreFlight(c.Request) {
		// The error dispatch is a request Spring MVC maps again, to the
		// error controller, which has no CORS configuration: on Spring
		// Framework 6 a preflight request for such a handler is rejected
		// there (403 "Invalid CORS request", the chain's headers kept).
		// Framework 7 lets it through to the error page.
		if !c.processCors(nil) {
			return
		}
	}
	status := c.res.status
	hasMessage, errMessage, path := c.res.hasMessage, c.res.message, c.uri
	if c.in != nil {
		// The error mapping reads the error attributes through the
		// request the filters passed on, as Boot's does.
		if v, ok := c.errorAttribute(ErrorStatusCodeAttribute).(int32); ok {
			status = int(v)
		}
		hasMessage, errMessage = false, ""
		if v, ok := c.errorAttribute(ErrorMessageAttribute).(string); ok && v != "" {
			hasMessage, errMessage = true, v
		}
		if v, ok := c.errorAttribute(ErrorRequestURIAttribute).(string); ok {
			path = v
		}
	}
	direct := c.exception == nil && !hasMessage && c.q.rawPath == a.cfg.Error.Path && c.route == nil
	if direct && a.boot4 && isPreFlight(c.Request) {
		// Spring Framework 7 leaves a preflight request for a handler with
		// no CORS configuration to the servlet's OPTIONS: the mapping's
		// methods (the error controller maps all of them) and no body.
		c.res.status = http.StatusOK
		c.res.header.Set("Allow", "DELETE,GET,HEAD,OPTIONS,PATCH,POST,PUT")
		return
	}
	// BasicErrorController sets the status through the response (a
	// ResponseEntity's, or errorHtml's): the filters' wrapper sees it.
	c.setStatus(status)
	if status == http.StatusNoContent {
		return
	}
	// The error mapping is negotiated on its own: HTML when the client
	// prefers text/html, JSON otherwise.
	wantHTML := false
	accept := c.q.accept
	if !c.q.badAccept {
		for _, t := range accept {
			if t.EqualsTypeAndSubtype(MediaTextHTML) {
				wantHTML = true
				break
			}
			if t.EqualsTypeAndSubtype(MediaAll) {
				break
			}
			if MediaTextHTML.CompatibleWith(t) {
				wantHTML = true
				break
			}
		}
	}
	now := a.cfg.Now()
	e := &a.cfg.Error
	bodyStatus, errorText := status, ""
	if direct {
		bodyStatus, errorText = 999, "None"
	} else if phrase, ok := reasonPhrase(status); ok {
		errorText = phrase
	} else {
		errorText = fmt.Sprintf("Http Status %d", status)
	}
	message, exception := "", ""
	var result *BindingResult
	if c.exception != nil {
		class, msg, _, _ := a.describe(c.exception)
		exception = class
		if v, ok := c.exception.(*MethodArgumentNotValidException); ok {
			result = v.Result
		}
		switch {
		case result != nil:
			message = fmt.Sprintf("Validation failed for object='%s'. Error count: %d", result.ObjectName, len(result.Errors))
		case hasMessage:
			message = errMessage
		case msg != NullString && msg != "":
			message = msg
		default:
			message = "No message available"
		}
	} else if hasMessage {
		message = errMessage
	} else {
		message = "No message available"
	}
	showMessage := c.include(e.IncludeMessage, "message")
	showErrors := result != nil && c.include(e.IncludeBindingErrors, "errors")
	showPath := c.include(e.IncludePath, "path")

	// An OPTIONS request that found no handler: FrameworkServlet.doOptions
	// finds no Allow header after the dispatch and writes HttpServlet's,
	// with PATCH added. Boot 3's error mapping keeps it unless it writes
	// its JSON body, which leaves it out; Boot 4 never has it (recorded by
	// the generated requests).
	optionsAllow := func() {
		if !a.boot4 && c.q.method == http.MethodOptions && c.exception != nil {
			if class, _, _, _ := a.describe(c.exception); class == "org.springframework.web.servlet.resource.NoResourceFoundException" {
				c.res.header.Set("Allow", "GET, HEAD, POST, PUT, DELETE, OPTIONS, TRACE, PATCH")
			}
		}
	}
	if wantHTML && c.ErrorHTML != nil {
		if body, language, ok := c.ErrorHTML(bodyStatus); ok {
			optionsAllow()
			c.setContentType("text/html;charset=UTF-8")
			c.res.header.Set("Content-Language", language)
			c.res.body = []byte(body)
			return
		}
	}
	if wantHTML && e.Whitelabel {
		optionsAllow()
		var b strings.Builder
		b.WriteString("<html><body><h1>Whitelabel Error Page</h1><p>This application has no explicit mapping for /error, so you are seeing this as a fallback.</p>")
		b.WriteString("<div id='created'>" + now.In(a.cfg.ErrorLocation).Format("Mon Jan 02 15:04:05 MST 2006") + "</div>")
		fmt.Fprintf(&b, "<div>There was an unexpected error (type=%s, status=%d).</div>", html.EscapeString(errorText), bodyStatus)
		if showMessage {
			b.WriteString("<div>" + html.EscapeString(message) + "</div>")
		}
		b.WriteString("</body></html>")
		c.setContentType("text/html;charset=UTF-8")
		c.res.header.Set("Content-Language", a.locale(c))
		c.res.body = []byte(b.String())
		return
	}
	// Boot's error body is written by the converters Spring has, in the order
	// it has them: an unmodelled one may be the one that writes it.
	c.foreignWrite(bodyType{kindJSON, TypeErrorBody})
	// The JSON body, when the client accepts JSON at all.
	acceptsJSON := !c.q.badAccept
	if acceptsJSON {
		acceptsJSON = false
		for _, t := range accept {
			if t.CompatibleWith(MediaJSON) || t.CompatibleWith(MediaJSONPlus) {
				acceptsJSON = true
			}
		}
	}
	if !acceptsJSON {
		optionsAllow()
		c.res.body = nil
		return
	}
	jdk := a.cfg.JSON.Config().JDK
	// The error body's timestamp is a java.util.Date the application's
	// mapper writes: with a zero offset as Z by Jackson 3 (Boot 4), as
	// +00:00 by Jackson 2. A mapper configuration that does not say which
	// Jackson it is (Config.Jackson 0) is the Boot line's.
	mapper := a.cfg.JSON
	if mapper.Config().Jackson == 0 && a.boot4 {
		mapper = mapper.WithJackson(3)
	}
	m := jdk.NewMap("java.util.LinkedHashMap")
	jdk.Put(m, "timestamp", jdk.Date.Make(now.UnixMilli()))
	jdk.Put(m, "status", boxInt(bodyStatus))
	jdk.Put(m, "error", errorText)
	if e.IncludeException && exception != "" {
		jdk.Put(m, "exception", exception)
	}
	if showMessage {
		jdk.Put(m, "message", message)
	}
	if showErrors {
		jdk.Put(m, "errors", result.errorAttributes(jdk, a.boot4))
	}
	if showPath && !direct {
		jdk.Put(m, "path", path)
	}
	body, err := mapper.Write(json.ObjectType, m)
	if err != nil {
		// Boot's error body is maps, lists, strings and numbers of the
		// pack's own making, and Jackson writes those: a failure here is
		// the pack's, whatever its class.
		panic(packRefusal{"Boot's error body: " + err.Error()})
	}
	selected := MediaJSON
	for _, t := range accept {
		if t.Concrete() && (MediaJSON.Includes(t) || MediaJSONPlus.Includes(t)) {
			selected = t.WithoutQuality()
			break
		}
		if t.CompatibleWith(MediaJSON) {
			break
		}
	}
	c.commit(selected, body)
	// Boot's error body is written on the error dispatch, after sendError:
	// chunked on every line.
	c.res.flushed = true
}

// locale is the response locale as a language tag.
func (a *App) locale(c *Ctx) string {
	if al := c.Request.Header.Get("Accept-Language"); al != "" {
		first, _, _ := strings.Cut(al, ",")
		first, _, _ = strings.Cut(first, ";")
		if first = strings.TrimSpace(first); first != "" && first != "*" {
			return first
		}
	}
	return a.cfg.Locale
}

var _ = time.Now
