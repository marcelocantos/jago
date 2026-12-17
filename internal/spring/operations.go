// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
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
	AnnRabbitHandler   = "org/springframework/amqp/rabbit/annotation/RabbitHandler"
	AnnKafkaHandler    = "org/springframework/kafka/annotation/KafkaHandler"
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
	// Temporal workflow and activity candidates only: the namespace,
	// task queue and worker package the packaged inputs decide.
	Temporal           *TemporalFacts `json:"temporal,omitempty"`
	handlerAnnotations []*classfile.Annotation
}

// HandlerAnnotations includes the declarations Spring merges for an HTTP handler.
func (op Operation) HandlerAnnotations() []*classfile.Annotation { return op.handlerAnnotations }

// Operations lists every entry point declared by the application's
// own classes, sorted by name.

// controllerTypeAnnotations includes the implemented interface mappings
// that Spring can use when it examines a concrete controller.
func (ix *Index) controllerTypeAnnotations(name string) []*classfile.Annotation {
	anns := append([]*classfile.Annotation{}, ix.ClassAnnotations(name)...)
	for _, sup := range ix.Supers(name) {
		if e := ix.App.Classes[sup]; e != nil && e.Class.Access&classfile.AccInterface != 0 {
			anns = append(anns, e.Class.Annotations...)
		}
	}
	return anns
}

func (ix *Index) Operations() []Operation {
	var out []Operation
	for _, name := range ix.App.AppClasses() {
		c := ix.App.Classes[name].Class
		if c.Access&(classfile.AccInterface|classfile.AccAbstract|classfile.AccAnnotation|classfile.AccEnum) != 0 {
			continue
		}
		typeAnns := ix.controllerTypeAnnotations(name)
		isController := ix.Has(typeAnns, AnnController)
		classMapping := ix.Find(typeAnns, AnnRequestMapping)
		classBody := ix.Has(typeAnns, AnnResponseBody)

		// A listener annotation on the class makes its handler methods
		// the entry points; a WebSocket endpoint's are its message
		// callbacks.
		classListener := map[string]*Merged{AnnRabbitHandler: ix.Find(typeAnns, AnnRabbitListener), AnnKafkaHandler: ix.Find(typeAnns, AnnKafkaListener)}
		var endpoint *Merged
		for _, ann := range serverEndpoints {
			if e := ix.Find(typeAnns, ann); e != nil {
				endpoint = e
			}
		}
		// Callbacks the application implements for a framework that
		// delivers messages: the method is the entry point.
		for iface, method := range messageCallbacks {
			if !ix.IsA(name, iface) {
				continue
			}
			for _, m := range ix.callbackMethods(name, iface, method) {
				out = append(out, Operation{Name: "message " + name + "." + m.Name, Kind: "listener", Class: name, Method: m.Name + m.Descriptor})
			}
		}

		methods := ix.declaredAndInherited(name)
		var mappings httpHandlers
		if isController {
			mappings = ix.httpHandlerMethods(name, methods)
		}
		for _, m := range methods {
			anns := ix.MethodAnnotations(name, m)
			handler := m.Name + m.Descriptor
			if isController {
				// A method that carries two mapping annotations gets one
				// mapping: Spring takes the first and logs the other.
				mapped := mappings.annotations[m]
				if mapping := ix.Find(mapped, AnnRequestMapping); mapping != nil {
					routes := ix.httpOperations(name, handler, classMapping, mapping, classBody || ix.Has(mapped, AnnResponseBody))
					for i := range routes {
						routes[i].handlerAnnotations = mapped
					}
					out = append(out, routes...)
				}
			}
			for handlerAnn, listener := range classListener {
				if listener != nil && ix.Has(anns, handlerAnn) {
					src := strings.Join(append(listener.Attrs.Strings("topics"), listener.Attrs.Strings("queues")...), ",")
					kind := "rabbit"
					if handlerAnn == AnnKafkaHandler {
						kind = "kafka"
					}
					out = append(out, Operation{Name: strings.TrimSpace(kind + " " + src + " " + name + "." + m.Name), Kind: "listener", Class: name, Method: handler})
				}
			}
			if endpoint != nil {
				for _, ann := range endpointMessages {
					if ix.Has(anns, ann) {
						out = append(out, Operation{Name: strings.TrimSpace("websocket " + strings.Join(endpoint.Attrs.Strings("value"), ",") + " " + name + "." + m.Name), Kind: "listener", Class: name, Method: handler})
					}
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
	// One entry point found by two rules (a handler that implements two
	// callback interfaces naming the same method) is one operation.
	unique := out[:0]
	for i, op := range out {
		if i > 0 && op.Name == out[i-1].Name && op.Class == out[i-1].Class && op.Method == out[i-1].Method {
			continue
		}
		unique = append(unique, op)
	}
	return unique
}

// serverEndpoints are the annotations that make a class a WebSocket
// endpoint, and endpointMessages those that mark its message callback.
var (
	serverEndpoints  = []string{"jakarta/websocket/server/ServerEndpoint", "javax/websocket/server/ServerEndpoint"}
	endpointMessages = []string{"jakarta/websocket/OnMessage", "javax/websocket/OnMessage"}
)

// messageCallbacks maps an interface a message framework calls to the
// method it calls.
var messageCallbacks = map[string]string{
	"org/springframework/data/redis/connection/MessageListener":       "onMessage",
	"org/apache/rocketmq/spring/core/RocketMQListener":                "onMessage",
	"org/springframework/amqp/core/MessageListener":                   "onMessage",
	"org/springframework/kafka/listener/MessageListener":              "onMessage",
	"jakarta/jms/MessageListener":                                     "onMessage",
	"javax/jms/MessageListener":                                       "onMessage",
	"org/springframework/web/socket/WebSocketHandler":                 "handleMessage",
	"org/springframework/web/socket/handler/TextWebSocketHandler":     "handleTextMessage",
	"org/springframework/web/socket/handler/BinaryWebSocketHandler":   "handleBinaryMessage",
	"org/springframework/web/socket/handler/AbstractWebSocketHandler": "handleTextMessage",
	"org/springframework/messaging/MessageHandler":                    "handleMessage",
	"org/eclipse/paho/client/mqttv3/MqttCallback":                     "messageArrived",
}

// callbackMethods returns the methods of an application class that a
// framework calls through one method of an interface. Only code the
// application wrote is an entry point: a concrete method inherited from
// a framework class (TextWebSocketHandler.handleMessage, which
// dispatches to handleTextMessage) is the framework's. Of several
// methods of that name, the one with the interface method's own
// descriptor is the one called; a typed overload beside it is a
// template the callback calls, not a second entry point. Where no
// method has the interface's descriptor (a generic interface, whose
// erased method the class implements through a bridge), the methods
// with as many parameters as the interface's method stand for it.
func (ix *Index) callbackMethods(class, iface, method string) []*classfile.Member {
	var named []*classfile.Member
	seen := map[string]bool{}
	for e, ok := ix.App.Classes[class]; ok && e.Origin == appjar.OriginApp; e, ok = ix.App.Classes[e.Class.Super] {
		for _, m := range e.Class.Methods {
			if m.Name != method || m.Access&(classfile.AccAbstract|classfile.AccSynthetic|classfile.AccBridge|classfile.AccStatic) != 0 || seen[m.Descriptor] {
				continue
			}
			seen[m.Descriptor] = true
			named = append(named, m)
		}
	}
	declared := map[string]bool{}
	arity := map[int]bool{}
	if e, ok := ix.App.Classes[iface]; ok {
		for _, m := range e.Class.Methods {
			if m.Name == method {
				declared[m.Descriptor] = true
				arity[len(parameters(m.Descriptor))] = true
			}
		}
	}
	if len(declared) == 0 {
		return named
	}
	var exact, sameArity []*classfile.Member
	for _, m := range named {
		if declared[m.Descriptor] {
			exact = append(exact, m)
		} else if arity[len(parameters(m.Descriptor))] {
			sameArity = append(sameArity, m)
		}
	}
	if len(exact) > 0 {
		return exact
	}
	return sameArity
}

// parameters splits a method descriptor's parameter list into its
// field descriptors.
func parameters(desc string) []string {
	var out []string
	i := strings.IndexByte(desc, '(') + 1
	for i < len(desc) && desc[i] != ')' {
		start := i
		for desc[i] == '[' {
			i++
		}
		if desc[i] == 'L' {
			i += strings.IndexByte(desc[i:], ';')
		}
		i++
		out = append(out, desc[start:i])
	}
	return out
}

// declaredAndInherited returns a class's methods, those it inherits
// from application superclasses (a controller may inherit handlers)
// and the default methods of the application interfaces it implements
// (a mapping may be declared once on an interface default), most
// derived first, without overridden duplicates.
func (ix *Index) declaredAndInherited(name string) []*classfile.Member {
	var out []*classfile.Member
	seen := map[string]bool{}
	take := func(c *classfile.Class, defaultsOnly bool) {
		for _, m := range c.Methods {
			if m.Name == "<init>" || m.Name == "<clinit>" || m.Access&(classfile.AccSynthetic|classfile.AccBridge|classfile.AccStatic) != 0 {
				continue
			}
			if defaultsOnly && m.Access&classfile.AccAbstract != 0 {
				continue
			}
			k := m.Name + m.Descriptor
			if !seen[k] {
				seen[k] = true
				out = append(out, m)
			}
		}
	}
	for e, ok := ix.App.Classes[name]; ok; e, ok = ix.App.Classes[e.Class.Super] {
		take(e.Class, false)
	}
	for _, sup := range ix.Supers(name) {
		if e, ok := ix.App.Classes[sup]; ok && e.Class.Access&classfile.AccInterface != 0 {
			take(e.Class, true)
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
