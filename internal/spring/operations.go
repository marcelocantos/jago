// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/classfile"
)

// Annotation types this package reads.
const (
	AnnComponent       = "org/springframework/stereotype/Component"
	AnnController      = "org/springframework/stereotype/Controller"
	AnnRestController  = "org/springframework/web/bind/annotation/RestController"
	AnnResponseBody    = "org/springframework/web/bind/annotation/ResponseBody"
	AnnRequestMapping  = "org/springframework/web/bind/annotation/RequestMapping"
	AnnControllerAdv   = "org/springframework/web/bind/annotation/ControllerAdvice"
	AnnExceptionHandle = "org/springframework/web/bind/annotation/ExceptionHandler"
	AnnScheduled       = "org/springframework/scheduling/annotation/Scheduled"
	AnnKafkaListener   = "org/springframework/kafka/annotation/KafkaListener"
	AnnRabbitListener  = "org/springframework/amqp/rabbit/annotation/RabbitListener"
	AnnJmsListener     = "org/springframework/jms/annotation/JmsListener"
	AnnTransactional   = "org/springframework/transaction/annotation/Transactional"
	AnnConfiguration   = "org/springframework/context/annotation/Configuration"
	AnnBean            = "org/springframework/context/annotation/Bean"
)

// Operation is one entry point of the application: a request mapping,
// a scheduled method or a message listener.
type Operation struct {
	// Name identifies the operation: "GET /owners/{id}",
	// "scheduled demo/Jobs.sweep", "kafka orders demo/Listener.on".
	Name string `json:"name"`
	Kind string `json:"kind"` // http, scheduled, listener
	// Class and Method are the handler (internal class name; method
	// name plus descriptor).
	Class  string `json:"class"`
	Method string `json:"method"`
	// HTTP only.
	HTTPMethod string   `json:"http_method,omitempty"`
	Path       string   `json:"path,omitempty"`
	Consumes   []string `json:"consumes,omitempty"`
	Produces   []string `json:"produces,omitempty"`
	Params     []string `json:"params,omitempty"`
	Headers    []string `json:"headers,omitempty"`
	// Body reports whether the handler's return value is the response
	// body (@ResponseBody or @RestController) and not a view name.
	Body bool `json:"response_body,omitempty"`
}

// Operations lists every entry point declared by the application's
// own classes, sorted by name.
func (ix *Index) Operations() []Operation {
	var out []Operation
	for _, name := range ix.App.AppClasses() {
		c := ix.App.Classes[name].Class
		if c.Access&(classfile.AccInterface|classfile.AccAbstract|classfile.AccAnnotation) != 0 {
			continue
		}
		classAnns := ix.ClassAnnotations(name)
		// Annotations on implemented interfaces count for mappings.
		typeAnns := append([]*classfile.Annotation{}, classAnns...)
		for _, s := range ix.Supers(name) {
			if e, ok := ix.App.Classes[s]; ok && e.Class.Access&classfile.AccInterface != 0 {
				typeAnns = append(typeAnns, e.Class.Annotations...)
			}
		}
		isController := ix.Has(typeAnns, AnnController)
		classMapping := ix.Find(typeAnns, AnnRequestMapping)
		classBody := ix.Has(typeAnns, AnnResponseBody)

		for _, m := range ix.declaredAndInherited(name) {
			anns := ix.MethodAnnotations(name, m)
			handler := m.Name + m.Descriptor
			if isController {
				for _, rm := range ix.FindAll(anns, AnnRequestMapping) {
					out = append(out, ix.httpOperations(name, handler, classMapping, rm, classBody || ix.Has(anns, AnnResponseBody))...)
				}
			}
			if ix.Has(anns, AnnScheduled) {
				out = append(out, Operation{Name: "scheduled " + name + "." + m.Name, Kind: "scheduled", Class: name, Method: handler})
			}
			for ann, kind := range map[string]string{AnnKafkaListener: "kafka", AnnRabbitListener: "rabbit", AnnJmsListener: "jms"} {
				for _, l := range ix.FindAll(anns, ann) {
					src := strings.Join(append(append(l.Attrs.Strings("topics"), l.Attrs.Strings("queues")...), l.Attrs.Strings("destination")...), ",")
					out = append(out, Operation{Name: strings.TrimSpace(kind + " " + src + " " + name + "." + m.Name), Kind: "listener", Class: name, Method: handler})
				}
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].Class+out[i].Method < out[j].Class+out[j].Method
	})
	return out
}

// declaredAndInherited returns a class's methods and those it inherits
// from application superclasses (a controller may inherit handlers),
// most-derived first, without overridden duplicates.
func (ix *Index) declaredAndInherited(name string) []*classfile.Member {
	var out []*classfile.Member
	seen := map[string]bool{}
	for e, ok := ix.App.Classes[name]; ok; e, ok = ix.App.Classes[e.Class.Super] {
		for _, m := range e.Class.Methods {
			if m.Name == "<init>" || m.Name == "<clinit>" || m.Access&(classfile.AccSynthetic|classfile.AccBridge|classfile.AccStatic) != 0 {
				continue
			}
			k := m.Name + m.Descriptor
			if !seen[k] {
				seen[k] = true
				out = append(out, m)
			}
		}
	}
	return out
}

func (ix *Index) httpOperations(class, handler string, classMapping, rm *Merged, body bool) []Operation {
	prefixes := []string{""}
	if classMapping != nil {
		if p := append(classMapping.Attrs.Strings("path"), classMapping.Attrs.Strings("value")...); len(p) > 0 {
			prefixes = dedupe(p)
		}
	}
	paths := dedupe(append(rm.Attrs.Strings("path"), rm.Attrs.Strings("value")...))
	if len(paths) == 0 {
		paths = []string{""}
	}
	methods := rm.Attrs.Enums("method")
	if len(methods) == 0 && classMapping != nil {
		methods = classMapping.Attrs.Enums("method")
	}
	if len(methods) == 0 {
		methods = []string{"*"}
	}
	var out []Operation
	for _, pre := range prefixes {
		for _, p := range paths {
			full := joinPath(pre, p)
			for _, hm := range methods {
				out = append(out, Operation{
					Name: hm + " " + full, Kind: "http", Class: class, Method: handler,
					HTTPMethod: hm, Path: full, Body: body,
					Consumes: rm.Attrs.Strings("consumes"), Produces: rm.Attrs.Strings("produces"),
					Params: rm.Attrs.Strings("params"), Headers: rm.Attrs.Strings("headers"),
				})
			}
		}
	}
	return out
}

func joinPath(a, b string) string {
	a = strings.TrimSuffix(a, "/")
	if a != "" && !strings.HasPrefix(a, "/") {
		a = "/" + a
	}
	if b != "" && !strings.HasPrefix(b, "/") {
		b = "/" + b
	}
	if a+b == "" {
		return "/"
	}
	return a + b
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
