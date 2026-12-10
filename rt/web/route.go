// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package web

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// Route is one handler mapping of the application: a @RequestMapping
// method as Spring registered it. Every mapping is registered, also the
// ones that stay on Java (Handler nil), because which mapping Spring
// selects for a request depends on all of them.
type Route struct {
	// Method is the handler method as Method.toGenericString() prints
	// it. Spring's messages quote it.
	Method string
	// Controller carries what exception resolution needs to know about
	// the controller class.
	Controller *Controller
	// The mapping's conditions, as the annotations give them.
	Methods  []string // empty: every method
	Paths    []string
	Params   []string // "name", "!name", "name=value", "name!=value"
	Headers  []string
	Consumes []string // media types, "!type" to negate
	Produces []string
	// Cors is the mapping's CORS configuration (@CrossOrigin), or nil.
	Cors *Cors
	// BodyOptional is set when the method's @RequestBody is not
	// required: a request without a body then matches any consumes
	// condition.
	BodyOptional bool
	// Returns is the handler's generic return type and BodyType the type of
	// its @RequestBody parameter, as the dump spells them (MVCRoute.Returns,
	// MVCParameter.Type): the witness's per-type facts about unmodelled
	// converters are looked up by them. Empty Returns says the mapping's
	// types are not known.
	Returns  string
	BodyType string // BodyAny when the type that is read is not known
	// Handler binds the arguments, calls the translated method and
	// writes its result. Nil keeps the operation on Java.
	Handler func(c *Ctx)

	patterns []*PathPattern
	params   []nameValue
	headers  []nameValue
	consumes []mediaExpr
	produces []mediaExpr
}

// Controller is a controller class as exception resolution sees it.
type Controller struct {
	// Class is the binary class name; Package its package.
	Class string
	// Assignable lists the class, its superclasses and its interfaces,
	// for advice selected by assignableTypes; Annotations lists its
	// annotation types, for advice selected by annotations.
	Assignable  []string
	Annotations []string
	// Handlers are the class's @ExceptionHandler methods, each most
	// specific exception type first.
	Handlers []*ExceptionHandler
}

type nameValue struct {
	name    string
	value   string
	has     bool // an expression with a value: name=value
	negated bool
}

func parseNameValue(expr string) nameValue {
	nv := nameValue{}
	if i := strings.Index(expr, "="); i >= 0 {
		nv.has = true
		nv.value = expr[i+1:]
		name := expr[:i]
		if strings.HasSuffix(name, "!") {
			nv.negated = true
			name = name[:len(name)-1]
		}
		nv.name = name
		return nv
	}
	if strings.HasPrefix(expr, "!") {
		nv.negated = true
		expr = expr[1:]
	}
	nv.name = expr
	return nv
}

type mediaExpr struct {
	media   MediaType
	negated bool
}

func parseMediaExprs(exprs []string) ([]mediaExpr, error) {
	var out []mediaExpr
	for _, e := range exprs {
		neg := strings.HasPrefix(e, "!")
		if neg {
			e = e[1:]
		}
		m, err := ParseMediaType(e)
		if err != nil {
			return nil, err
		}
		out = append(out, mediaExpr{m, neg})
	}
	return out, nil
}

func (r *Route) compile() error {
	if len(r.Paths) == 0 {
		r.Paths = []string{""}
	}
	for _, p := range r.Paths {
		pp, err := ParsePattern(p)
		if err != nil {
			return err
		}
		r.patterns = append(r.patterns, pp)
	}
	for _, e := range r.Params {
		r.params = append(r.params, parseNameValue(e))
	}
	for _, e := range r.Headers {
		nv := parseNameValue(e)
		// Content-Type and Accept header conditions become consumes and
		// produces conditions in Spring.
		switch strings.ToLower(nv.name) {
		case "content-type", "accept":
			return fmt.Errorf("web: not implemented: a headers condition on %s (%s)", nv.name, r.Method)
		}
		r.headers = append(r.headers, nv)
	}
	var err error
	if r.consumes, err = parseMediaExprs(r.Consumes); err != nil {
		return fmt.Errorf("web: %s: consumes: %v", r.Method, err)
	}
	if r.produces, err = parseMediaExprs(r.Produces); err != nil {
		return fmt.Errorf("web: %s: produces: %v", r.Method, err)
	}
	sort.SliceStable(r.consumes, func(i, j int) bool { return r.consumes[i].media.moreSpecific(r.consumes[j].media) })
	sort.SliceStable(r.produces, func(i, j int) bool { return r.produces[i].media.moreSpecific(r.produces[j].media) })
	return nil
}

// request is what the conditions are matched against.
type request struct {
	method  string
	path    []segment
	rawPath string
	// preflight marks a CORS preflight request: it is matched by the
	// method it asks about, and by path alone otherwise.
	preflight bool
	params    func(name string) ([]string, bool)
	header    http.Header
	// badParam is Tomcat 11's exception for a query that does not decode,
	// raised by the first read of a parameter.
	badParam    any
	contentType *MediaType // nil when absent
	badContent  bool       // a Content-Type that does not parse
	accept      []MediaType
	badAccept   bool
	hasBody     bool
}

func (r *Route) methodMatches(q *request) bool {
	method := q.method
	if q.preflight {
		// A preflight request is matched by the method it asks about.
		if len(r.Methods) == 0 {
			return true
		}
		method = q.header.Get("Access-Control-Request-Method")
	}
	if len(r.Methods) == 0 {
		return method != http.MethodOptions
	}
	for _, m := range r.Methods {
		if m == method || (method == http.MethodHead && m == http.MethodGet) {
			return true
		}
	}
	return false
}

func nameValuesMatch(exprs []nameValue, get func(name string) ([]string, bool), fold bool) bool {
	for _, e := range exprs {
		vals, present := get(e.name)
		var ok bool
		switch {
		case e.has:
			ok = present && len(vals) > 0 && vals[0] == e.value
			if e.negated {
				ok = !ok
			}
		default:
			ok = present != e.negated
		}
		if !ok {
			return false
		}
	}
	return true
}

func (r *Route) consumesMatches(q *request) bool {
	if len(r.consumes) == 0 {
		return true
	}
	if q.badContent {
		return false
	}
	if !q.hasBody && r.BodyOptional {
		return true
	}
	ct := MediaOctet
	if q.contentType != nil {
		ct = *q.contentType
	}
	for _, e := range r.consumes {
		if e.media.Includes(ct) != e.negated {
			return true
		}
	}
	return false
}

func (r *Route) producesMatches(q *request) bool {
	if len(r.produces) == 0 {
		return true
	}
	if q.badAccept {
		return false
	}
	for _, e := range r.produces {
		for _, a := range q.accept {
			if (e.media.CompatibleWith(a) && producesParametersMatch(e.media, a)) != e.negated {
				return true
			}
		}
	}
	return false
}

// producesParametersMatch is ProduceMediaTypeExpression.matchParameters:
// a parameter both the expression and the accepted type carry (the
// charset, say) must have the same value.
func producesParametersMatch(produced, accepted MediaType) bool {
	for _, p := range produced.Params {
		if p[0] == "q" || p[1] == "" {
			continue
		}
		if v, ok := accepted.Param(p[0]); ok && v != "" && !strings.EqualFold(v, p[1]) {
			return false
		}
	}
	return true
}

// match is one mapping that matches a request.
type match struct {
	route   *Route
	pattern *PathPattern
	vars    map[string]string
}

func (r *Route) matchPath(q *request) (*PathPattern, map[string]string) {
	var best *PathPattern
	var bestVars map[string]string
	for _, p := range r.patterns {
		vars, ok := p.match(q.path)
		if !ok {
			continue
		}
		if best == nil || compareSpecificity(p, best) < 0 {
			best, bestVars = p, vars
		}
	}
	return best, bestVars
}

// matchingProduces is the produces condition as it matched the request:
// the expressions that match, or */* for a mapping without the
// condition (ProducesRequestCondition.getMatchingCondition and
// getExpressionsToCompare).
func (r *Route) matchingProduces(q *request) []MediaType {
	var out []MediaType
	for _, e := range r.produces {
		for _, a := range q.accept {
			if e.media.CompatibleWith(a) != e.negated {
				out = append(out, e.media)
				break
			}
		}
	}
	if len(out) == 0 {
		return []MediaType{MediaAll}
	}
	return out
}

// compareMime is MimeType.compareTo: by type, subtype, then parameters.
func compareMime(a, b MediaType) int {
	if d := strings.Compare(strings.ToLower(a.Type), strings.ToLower(b.Type)); d != 0 {
		return d
	}
	if d := strings.Compare(strings.ToLower(a.Subtype), strings.ToLower(b.Subtype)); d != 0 {
		return d
	}
	if d := len(a.Params) - len(b.Params); d != 0 {
		return d
	}
	sorted := func(m MediaType) [][2]string {
		ps := append([][2]string{}, m.Params...)
		sort.Slice(ps, func(i, j int) bool { return strings.ToLower(ps[i][0]) < strings.ToLower(ps[j][0]) })
		return ps
	}
	pa, pb := sorted(a), sorted(b)
	for i := range pa {
		if d := strings.Compare(strings.ToLower(pa[i][0]), strings.ToLower(pb[i][0])); d != 0 {
			return d
		}
		if d := strings.Compare(pa[i][1], pb[i][1]); d != 0 {
			return d
		}
	}
	return 0
}

// compareProduces is ProducesRequestCondition.compareTo, as written:
// for each acceptable type in order, the conditions are compared by
// the index of the expression equal to it, then of the one it includes.
func compareProduces(a, b *Route, q *request) int {
	if len(a.produces) == 0 && len(b.produces) == 0 {
		return 0
	}
	ea, eb := a.matchingProduces(q), b.matchingProduces(q)
	index := func(exprs []MediaType, test func(e MediaType) bool) int {
		for i, e := range exprs {
			if test(e) {
				return i
			}
		}
		return -1
	}
	compare := func(i1, i2 int) int {
		if i1 != i2 {
			return i2 - i1
		}
		if i1 == -1 {
			return 0
		}
		m1, m2 := ea[i1], eb[i2]
		switch {
		case m1.moreSpecific(m2):
			return -1
		case m2.moreSpecific(m1):
			return 1
		}
		return compareMime(m1, m2)
	}
	for _, acc := range q.accept {
		equal := func(e MediaType) bool { return e.EqualsTypeAndSubtype(acc) }
		if d := compare(index(ea, equal), index(eb, equal)); d != 0 {
			return d
		}
		included := func(e MediaType) bool { return acc.Includes(e) }
		if d := compare(index(ea, included), index(eb, included)); d != 0 {
			return d
		}
	}
	return 0
}

// compareMatches is RequestMappingInfo.compareTo: negative when a is
// the better match.
func compareMatches(a, b *match, q *request) int {
	if q.method == http.MethodHead {
		if d := compareMethods(a.route, b.route); d != 0 {
			return d
		}
	}
	if d := compareSpecificity(a.pattern, b.pattern); d != 0 {
		return d
	}
	if d := len(b.route.params) - len(a.route.params); d != 0 {
		return d
	}
	if d := len(b.route.headers) - len(a.route.headers); d != 0 {
		return d
	}
	switch {
	case len(a.route.consumes) == 0 && len(b.route.consumes) == 0:
	case len(a.route.consumes) == 0:
		return 1
	case len(b.route.consumes) == 0:
		return -1
	default:
		x, y := a.route.consumes[0].media, b.route.consumes[0].media
		if x.moreSpecific(y) {
			return -1
		}
		if y.moreSpecific(x) {
			return 1
		}
	}
	if d := compareProduces(a.route, b.route, q); d != 0 {
		return d
	}
	return compareMethods(a.route, b.route)
}

func compareMethods(a, b *Route) int {
	if d := len(b.Methods) - len(a.Methods); d != 0 {
		return d
	}
	if len(a.Methods) == 1 {
		switch {
		case a.Methods[0] == http.MethodHead && b.Methods[0] != http.MethodHead:
			return -1
		case b.Methods[0] == http.MethodHead && a.Methods[0] != http.MethodHead:
			return 1
		}
	}
	return 0
}

// lookup is what AbstractHandlerMethodMapping decided for a request.
type lookup struct {
	match *match
	// When there is no match, at most one of these explains why.
	ambiguous  []*Route
	allowed    []string    // 405: the methods the path supports
	options    bool        // an OPTIONS request Spring answers itself
	patch      []MediaType // Accept-Patch for that answer
	query      []MediaType // Accept-Query, on Boot 4.2 and later
	consumed   []MediaType // 415: what could have been consumed
	producible []MediaType // 406
	params     [][]string  // 400: the unmet params conditions
	pathMatch  bool        // some mapping matched the path
	// paramFailure is what reading a parameter raised while the params
	// conditions were evaluated.
	paramFailure any
}

// find is lookup, with what evaluating the mappings' params conditions
// read: on Tomcat 11 a query that does not decode fails the first read of
// a parameter, and Spring evaluates the params condition of every mapping
// whose method matches (the methods condition first, the path last)
// before it has a handler: a lookup that gets that far fails, whichever
// mapping it would have chosen.
func (a *App) find(q *request) *lookup {
	var failure any
	lk := a.lookup(q, &failure)
	lk.paramFailure = failure
	return lk
}

// lookup is AbstractHandlerMethodMapping.lookupHandlerMethod with
// RequestMappingInfoHandlerMapping.handleNoMatch.
func (a *App) lookup(q *request, failure *any) *lookup {
	var matches []*match
	collect := func(routes []*Route) {
		for _, r := range routes {
			if !r.methodMatches(q) {
				continue
			}
			if len(r.params) > 0 && q.badParam != nil && *failure == nil {
				*failure = q.badParam
			}
			if !nameValuesMatch(r.params, q.params, false) {
				continue
			}
			// The headers, consumes and produces conditions let a
			// preflight request through: it carries none of those.
			if !q.preflight && (!nameValuesMatch(r.headers, func(n string) ([]string, bool) { v, ok := q.header[http.CanonicalHeaderKey(n)]; return v, ok }, true) ||
				!r.consumesMatches(q) || !r.producesMatches(q)) {
				continue
			}
			if p, vars := r.matchPath(q); p != nil {
				matches = append(matches, &match{route: r, pattern: p, vars: vars})
			}
		}
	}
	// Mappings whose pattern is the path itself are tried first, and
	// alone if any of them matches.
	collect(a.direct[removeSemicolonContent(q.rawPath)])
	if len(matches) == 0 {
		collect(a.routes)
	}
	if len(matches) > 0 {
		sort.SliceStable(matches, func(i, j int) bool { return compareMatches(matches[i], matches[j], q) < 0 })
		if len(matches) > 1 && compareMatches(matches[0], matches[1], q) == 0 {
			return &lookup{ambiguous: []*Route{matches[0].route, matches[1].route}, pathMatch: true}
		}
		return &lookup{match: matches[0], pathMatch: true}
	}
	// No match: find out what the mappings that match the path lack.
	var partial []*Route
	for _, r := range a.routes {
		if p, _ := r.matchPath(q); p != nil {
			partial = append(partial, r)
		}
	}
	res := &lookup{pathMatch: len(partial) > 0}
	if len(partial) == 0 {
		return res
	}
	// PartialMatchHelper evaluates every condition of every mapping the
	// path matched, the params one included.
	for _, r := range partial {
		if len(r.params) > 0 && q.badParam != nil && *failure == nil {
			*failure = q.badParam
		}
	}
	keep := func(in []*Route, ok func(*Route) bool) []*Route {
		var out []*Route
		for _, r := range in {
			if ok(r) {
				out = append(out, r)
			}
		}
		return out
	}
	byMethod := keep(partial, func(r *Route) bool { return r.methodMatches(q) })
	if len(byMethod) == 0 {
		seen := map[string]bool{}
		for _, r := range partial {
			for _, m := range r.Methods {
				if !seen[m] {
					seen[m] = true
					res.allowed = append(res.allowed, m)
				}
			}
		}
		if q.method == http.MethodOptions {
			res.options = true
			for _, r := range partial {
				patches, queries := false, false
				for _, m := range r.Methods {
					patches = patches || m == http.MethodPatch
					queries = queries || m == "QUERY"
				}
				for _, e := range r.consumes {
					if e.negated {
						continue
					}
					if patches {
						res.patch = append(res.patch, e.media)
					}
					if queries {
						res.query = append(res.query, e.media)
					}
				}
			}
		}
		return res
	}
	byConsumes := keep(byMethod, func(r *Route) bool { return r.consumesMatches(q) })
	if len(byConsumes) == 0 {
		res.consumed = []MediaType{}
		for _, r := range byMethod {
			for _, e := range r.consumes {
				if !e.negated {
					res.consumed = append(res.consumed, e.media)
				}
			}
		}
		return res
	}
	byProduces := keep(byConsumes, func(r *Route) bool { return r.producesMatches(q) })
	if len(byProduces) == 0 {
		res.producible = []MediaType{}
		for _, r := range byConsumes {
			for _, e := range r.produces {
				if !e.negated {
					res.producible = append(res.producible, e.media)
				}
			}
		}
		return res
	}
	byParams := keep(byProduces, func(r *Route) bool { return nameValuesMatch(r.params, q.params, false) })
	if len(byParams) == 0 {
		for _, r := range byProduces {
			res.params = append(res.params, r.Params)
		}
		return res
	}
	// Only the headers conditions failed: Spring reports no handler.
	return res
}

// allowHeader is the Allow header of Spring's own OPTIONS answer.
func allowHeader(declared []string, query bool) []string {
	if len(declared) == 0 {
		if query {
			// Spring 7.1 knows the QUERY method.
			return []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "QUERY"}
		}
		return []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}
	}
	out := append([]string{}, declared...)
	has := func(m string) bool {
		for _, x := range out {
			if x == m {
				return true
			}
		}
		return false
	}
	if has("GET") && !has("HEAD") {
		out = append(out, "HEAD")
	}
	if !has("OPTIONS") {
		out = append(out, "OPTIONS")
	}
	return out
}

// removeSemicolonContent is UrlPathHelper.removeSemicolonContent: the
// path parameters of every segment (";name=value") are dropped, which
// is the path Spring looks a mapping up by directly.
func removeSemicolonContent(path string) string {
	if !strings.Contains(path, ";") {
		return path
	}
	var b strings.Builder
	for i := 0; i < len(path); {
		j := strings.IndexByte(path[i:], ';')
		if j < 0 {
			b.WriteString(path[i:])
			break
		}
		b.WriteString(path[i : i+j])
		k := strings.IndexByte(path[i+j:], '/')
		if k < 0 {
			break
		}
		i += j + k
	}
	return b.String()
}

// BodyAny is a Route.BodyType for a mapping whose body may be read through
// the converters as a type the facts cannot name.
const BodyAny = "*"
