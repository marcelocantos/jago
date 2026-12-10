// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command gen writes a request list (rt/web/testdata/requests format)
// of generated requests against the recorder's controllers: method, path,
// query, Accept, Content-Type, headers and body drawn at random, from a
// fixed seed, over the mappings the witness recorded (the paths, methods,
// params, headers, consumes and produces conditions of the profile's
// own MVC dump). The list is recorded from real Spring by the recorder
// driver and replayed against the Go runtime by TestFixtures: what the
// two answer, status, headers and body, is compared; nothing is written
// by hand.
//
//	go run ./internal/gen -dump testdata/fixtures/boot-3.5/default/witness-mvc.json \
//	   -profile default -seed 20261211 -count 4000 -out testdata/requests/gen-default.txt
//
// With -scalars every handler parameter takes a value of the input classes
// of scalars.go (digits of every script, whitespace of every kind, signs,
// radix prefixes, overflow, boolean and enum spellings), for the routes of
// the controllers that bind such parameters.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"sort"
	"strings"
)

type route struct {
	Controller string      `json:"controller"`
	Paths      []string    `json:"paths"`
	Methods    []string    `json:"methods"`
	Params     []string    `json:"params"`
	Headers    []string    `json:"headers"`
	Consumes   []string    `json:"consumes"`
	Produces   []string    `json:"produces"`
	Parameters []parameter `json:"parameters"`
}

var (
	// Values a path variable takes, whether the template wants them or not.
	varValues = []string{"1", "42", "0", "-1", "abc", "a.b", "a%20b", "caf%C3%A9", "12.5", "x;m=1", "007", "9999999999", "true", "Red", "red", "2024-02-29", "%7E", "a+b", "ü"}
	// The pool of Accept headers; routes add their own produces types.
	accepts = []string{
		"", "*/*", "application/json", "text/plain", "text/html", "application/xml", "application/*", "text/*", "image/png",
		"application/json, text/plain", "text/plain, application/json", "application/xml, application/json;q=0.5",
		"application/json;q=0.2, text/plain;q=0.9", "text/html, application/xhtml+xml, application/xml;q=0.9, */*;q=0.8",
		"application/json;q=0", "application/vnd.api+json", "application/problem+json", "application/*+json", "text/plain;charset=UTF-8",
		"not a type", "application/json;q=abc", "*/json", "text/plain; q=0.5, text/plain; q=0.9", "application/octet-stream",
	}
	contentTypes = []string{
		"", "application/json", "application/json;charset=UTF-8", "application/json; charset=iso-8859-1", "text/plain", "text/plain;charset=UTF-8",
		"application/xml", "text/xml", "application/x-www-form-urlencoded", "application/x-www-form-urlencoded;charset=UTF-8", "application/octet-stream", "application/vnd.api+json", "application/*", "*/*", "not a type", "application/json;q=1", "APPLICATION/JSON",
	}
	bodies = []string{
		"", "{}", `{"name":"x"}`, `{"name":"Ann","age":30,"active":true,"tags":["a","b"]}`, `{"name":null}`, `[]`, `[1,2,3]`, `"text"`, `42`, `true`, `null`,
		`{"name":`, `{"name":"x",}`, "plain text", "a=1&b=2", "a=1&a=2&b=%20", "ü", `{"age":"thirty"}`, `{"unknown":1}`, `{"name":"x","name":"y"}`,
		`{"firstName":"A","lastName":"B"}`, `{"id":1}`, `{"amount":12.5}`,
	}
	methods   = []string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}
	oddMethod = []string{"PURGE", "TRACE", "LINK", "PROPFIND"}
	extra     = []string{"", "", "", "", "Origin: https://app.example", "Origin: https://other.example", "If-None-Match: \"v1\"", "Accept-Language: fr", "X-Test: 1",
		"Access-Control-Request-Method: POST", "Cookie: a=b", "Authorization: Bearer x", "Range: bytes=0-3", "If-Modified-Since: Wed, 21 Oct 2015 07:28:00 GMT"}
)

func main() {
	dump := flag.String("dump", "", "the profile's witness-mvc.json")
	profile := flag.String("profile", "default", "the recorder profile the list is recorded under")
	seed := flag.Int64("seed", 1, "random seed")
	count := flag.Int("count", 1000, "how many requests")
	prefix := flag.String("prefix", "", "path prefix (the profile's context path)")
	out := flag.String("out", "", "output file")
	scalars := flag.Bool("scalars", false, "scalar mode: every parameter takes a value of the input classes (scalars.go), over the routes of controllers with bound parameters")
	only := flag.String("controllers", "", "comma-separated controller classes to draw from (default: all)")
	flag.Parse()
	data, err := os.ReadFile(*dump)
	if err != nil {
		fatal(err)
	}
	var d struct {
		Routes []route `json:"routes"`
	}
	if err := json.Unmarshal(data, &d); err != nil {
		fatal(err)
	}
	routes := d.Routes
	if *only != "" {
		keep := map[string]bool{}
		for _, c := range strings.Split(*only, ",") {
			keep[c] = true
		}
		routes = nil
		for _, r := range d.Routes {
			if keep[r.Controller] {
				routes = append(routes, r)
			}
		}
	}
	if len(routes) == 0 {
		fatal(fmt.Errorf("no routes"))
	}
	if *scalars {
		// The routes with a parameter bound from the request.
		var bound []route
		for _, r := range routes {
			if strings.Contains(strings.Join(r.Paths, " "), "/entity/status") {
				// Its parameter is a status code, not a scalar: a 1xx code is
				// informational to Go's server (README, "Declared residue").
				continue
			}
			for _, p := range r.Parameters {
				if isAnnotated(p, "PathVariable") || isAnnotated(p, "RequestParam") || isAnnotated(p, "RequestHeader") || isAnnotated(p, "CookieValue") || isAnnotated(p, "RequestBody") {
					bound = append(bound, r)
					break
				}
			}
		}
		routes = bound
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "# GENERATED by rt/web/internal/gen (seed %d, %d requests) from %s; recorded from real Spring, replayed by TestFixtures.\n", *seed, *count, *dump)
	fmt.Fprintf(&sb, "@@ profiles=%s\n", *profile)
	rng := rand.New(rand.NewSource(*seed))
	for i := 0; i < *count; i++ {
		sb.WriteString("\n")
		if *scalars {
			sb.WriteString(scalarRequest(rng, routes[rng.Intn(len(routes))], *prefix))
		} else {
			sb.WriteString(request(rng, routes, *prefix))
		}
	}
	if *out == "" {
		fmt.Print(sb.String())
		return
	}
	if err := os.WriteFile(*out, []byte(sb.String()), 0o644); err != nil {
		fatal(err)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "gen:", err)
	os.Exit(1)
}

func pick[T any](rng *rand.Rand, list []T) T { return list[rng.Intn(len(list))] }

func chance(rng *rand.Rand, percent int) bool { return rng.Intn(100) < percent }

// fill makes a request path of a mapping pattern.
func fill(rng *rand.Rand, pattern string) string {
	var b strings.Builder
	for i := 0; i < len(pattern); {
		switch pattern[i] {
		case '{':
			j := strings.IndexByte(pattern[i:], '}')
			// A variable may carry a regex that holds braces: find the matching close.
			depth := 0
			for k := i; k < len(pattern); k++ {
				if pattern[k] == '{' {
					depth++
				} else if pattern[k] == '}' {
					depth--
					if depth == 0 {
						j = k - i
						break
					}
				}
			}
			spec := pattern[i+1 : i+j]
			i += j + 1
			if strings.HasPrefix(spec, "*") {
				b.WriteString(pick(rng, []string{"a", "a/b", "a/b/c.txt", "", "x%20y"}))
				continue
			}
			if name, re, ok := strings.Cut(spec, ":"); ok {
				_ = name
				switch {
				case strings.Contains(re, "0-9"), strings.Contains(re, `\d`):
					b.WriteString(pick(rng, []string{"1", "42", "007", "abc", "1x"}))
				case strings.Contains(re, "a-z"):
					b.WriteString(pick(rng, []string{"abc", "ab", "ABC", "a1", "xyz"}))
				default:
					b.WriteString(pick(rng, varValues))
				}
				continue
			}
			b.WriteString(pick(rng, varValues))
		case '*':
			if strings.HasPrefix(pattern[i:], "**") {
				b.WriteString(pick(rng, []string{"a", "a/b", "a/b/c", ""}))
				i += 2
			} else {
				b.WriteString(pick(rng, []string{"w", "abc", "a.b", ""}))
				i++
			}
		case '?':
			b.WriteString(pick(rng, []string{"x", "b", "%20"}))
			i++
		default:
			b.WriteByte(pattern[i])
			i++
		}
	}
	return b.String()
}

func request(rng *rand.Rand, routes []route, prefix string) string {
	r := routes[rng.Intn(len(routes))]
	pattern := "/"
	if len(r.Paths) > 0 {
		pattern = pick(rng, r.Paths)
	}
	path := fill(rng, pattern)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	// The path, sometimes not quite the template's.
	switch rng.Intn(12) {
	case 0:
		path += "/"
	case 1:
		path = strings.ToUpper(path)
	case 2:
		path += "/extra"
	case 3:
		path = strings.Replace(path, "/", "//", 1)
	case 4:
		path += ";jsessionid=1"
	case 5:
		path += ".json"
	case 6:
		path = strings.TrimSuffix(path, "/")
		if i := strings.LastIndexByte(path, '/'); i > 0 {
			path = path[:i]
		}
	}
	if path == "" {
		path = "/"
	}
	// The query: the route's params conditions sometimes, random pairs otherwise.
	var q []string
	for _, p := range r.Params {
		if chance(rng, 70) {
			name, value, ok := strings.Cut(p, "=")
			name = strings.TrimPrefix(name, "!")
			if ok {
				q = append(q, name+"="+strings.TrimPrefix(value, "!"))
			} else {
				q = append(q, name+"="+pick(rng, []string{"1", "x", ""}))
			}
		}
	}
	for n := rng.Intn(3); n > 0; n-- {
		q = append(q, pick(rng, []string{"a", "b", "name", "id", "q", "page", "size", "lang", "x"})+"="+pick(rng, []string{"1", "v", "", "a%20b", "ü", "%zz", "x&y", "true", "12.5", "a,b", "2024-01-02"}))
	}
	if chance(rng, 6) {
		q = append(q, pick(rng, []string{"flag", "a[]=1", "a=1&a=2", "=v"}))
	}
	method := ""
	switch {
	case len(r.Methods) > 0 && chance(rng, 70):
		method = pick(rng, r.Methods)
	case chance(rng, 6):
		method = pick(rng, oddMethod)
	default:
		method = pick(rng, methods)
	}
	target := prefix + path
	if method == "HEAD" {
		// Known limit (README.md, "Declared residue"): a HEAD request with a
		// malformed percent escape in its query on Boot 4 reads the
		// parameter in a place this pack does not model; none is generated.
		for i, x := range q {
			q[i] = strings.ReplaceAll(x, "%zz", "%7A")
		}
	}
	if len(q) > 0 {
		target += "?" + strings.Join(q, "&")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s\n", method, target)
	// Accept: the pool, or what the route produces.
	acc := pick(rng, accepts)
	if len(r.Produces) > 0 && chance(rng, 55) {
		acc = pick(rng, r.Produces)
		if chance(rng, 30) {
			acc += ", " + pick(rng, accepts)
		}
	}
	if acc != "" {
		fmt.Fprintf(&b, "Accept: %s\n", acc)
	}
	hasBody := method == "POST" || method == "PUT" || method == "PATCH" || chance(rng, 5)
	if hasBody {
		ct := pick(rng, contentTypes)
		for strings.HasPrefix(strings.ToLower(ct), "multipart/") {
			ct = pick(rng, contentTypes)
		}
		if len(r.Consumes) > 0 && chance(rng, 60) {
			ct = pick(rng, r.Consumes)
		}
		if ct != "" {
			fmt.Fprintf(&b, "Content-Type: %s\n", ct)
		}
	}
	for _, h := range r.Headers {
		if chance(rng, 60) && !strings.HasPrefix(h, "!") {
			name, value, ok := strings.Cut(h, "=")
			if !ok {
				value = "1"
			}
			fmt.Fprintf(&b, "%s: %s\n", name, strings.TrimPrefix(value, "!"))
		}
	}
	if e := pick(rng, extra); e != "" {
		b.WriteString(e + "\n")
	}
	if hasBody {
		body := pick(rng, bodies)
		if body != "" {
			// A body line can not hold a newline: use the quoted form for those.
			fmt.Fprintf(&b, ">> %q\n", body)
		}
	}
	return b.String()
}

var _ = sort.Strings
