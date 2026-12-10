//go:build jagoreview

package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"reflect"
	"strings"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/json/witness"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

type invoice struct{ unitPrice, batchNumber any }

func main() {
	dump := flag.String("dump", "", "live application mapper witness")
	boot := flag.String("boot", "", "Boot version")
	addr := flag.String("addr", "127.0.0.1:0", "listen address")
	prop := flag.String("prop", "", "one Boot property assignment")
	extra := flag.Bool("extra", false, "register the additional filter and advice")
	noFilter := flag.Bool("no-filter", false, "omit the optional filter")
	mvcPath := flag.String("mvc", "", "path to the application MVC witness")
	flag.Parse()
	if *mvcPath != "" {
		m, err := web.LoadMVCDump(*mvcPath)
		if err != nil {
			log.Fatal(err)
		}
		if err = m.ConverterRefusal(); err != nil {
			log.Fatal(err)
		}
	}
	k, v, set := strings.Cut(*prop, "=")
	cfg, err := web.ConfigFromSource(*boot, &web.PropertySource{Get: func(name string) (string, bool) { return v, set && name == k }, Keys: func() []string {
		if set {
			return []string{k}
		}
		return nil
	}})
	if err != nil {
		log.Fatal(err)
	}
	d, err := witness.Load(*dump)
	if err != nil {
		log.Fatal(err)
	}
	acc := &witness.BeanAccessors{
		GoType:   reflect.TypeOf((*invoice)(nil)),
		Creators: map[string]func([]any) any{"constructor:(java.math.BigDecimal,java.util.Optional)": func(a []any) any { return &invoice{a[0], a[1]} }},
		Getters: map[string]func(any) any{
			"method:unitPrice":   func(v any) any { return v.(*invoice).unitPrice },
			"method:batchNumber": func(v any) any { return v.(*invoice).batchNumber },
			"field:unitPrice":    func(v any) any { return v.(*invoice).unitPrice },
			"field:batchNumber":  func(v any) any { return v.(*invoice).batchNumber },
		},
	}
	built, err := witness.Build(d, webjava.JDK(), &witness.Accessors{Beans: map[string]*witness.BeanAccessors{"review3.ReviewApp$Invoice": acc}})
	if err != nil {
		log.Fatal(err)
	}
	cfg.JSON, err = json.NewMapper(built.Config)
	if err != nil {
		log.Fatal(err)
	}
	cfg.Java = webjava.Java()
	if *extra {
		if err := configureExtra(cfg); err != nil {
			log.Fatal(err)
		}
	}
	if *noFilter {
		cfg.Filter = nil
	}
	app, err := web.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	route := func(path, method string, produces []string, handler func(*web.Ctx)) {
		err := app.Register(&web.Route{Controller: &web.Controller{Class: "review3.ReviewApp"}, Method: path, Paths: []string{path}, Methods: []string{method}, Produces: produces, Handler: handler})
		if err != nil {
			log.Fatal(err)
		}
	}
	route("/entity", "GET", nil, func(c *web.Ctx) {
		c.Entity(web.EntityStatus(200).ETag("\"rev,7\"").Header("Last-Modified", "Wed, 01 Jan 2020 00:00:00 GMT").Body("edition"), built.Type("java.lang.String"))
	})
	param := func(name string) *web.Param { return &web.Param{Name: name, Required: true, Type: "int"} }
	route("/number/{id}", "GET", nil, func(c *web.Ctx) { c.Text(fmt.Sprint(web.PathVariable(c, param("id"), web.Int))) })
	route("/sum", "GET", nil, func(c *web.Ctx) {
		n := web.RequestParam(c, param("n"), web.Int).(int32)
		count := web.RequestHeader(c, param("X-Count"), web.Int).(int32)
		c.Text(fmt.Sprint(n + count))
	})
	route("/media", "GET", []string{"text/plain;version=2"}, func(c *web.Ctx) { c.Text("review") })
	route("/session", "GET", nil, func(c *web.Ctx) { r, _ := c.Servlet(); c.Text(fmt.Sprint(r.GetSession(true).GetMaxInactiveInterval())) })
	route("/redirect", "GET", nil, func(c *web.Ctx) { _, r := c.Servlet(); r.SendRedirect("edition") })
	bodies := map[string]string{"/decimal": "java.math.BigDecimal", "/integer": "java.lang.Integer", "/day": "java.time.LocalDate", "/invoice": "review3.ReviewApp$Invoice"}
	if *extra {
		route("/dispatch", "GET", nil, func(c *web.Ctx) { _, s := c.Servlet(); s.SendError(418, "edition") })
		route("/advice", "GET", nil, func(c *web.Ctx) { panic(java.NewIllegalStateException("edition")) })
		bodies["/list"] = "java.util.List<java.lang.String>"
		bodies["/map"] = "java.util.Map<java.lang.String,java.lang.Object>"
	}
	for path, name := range bodies {
		t := built.Type(name)
		if t.Unreadable != nil || t.Unwritable != nil {
			log.Printf("route %s: read %v, write %v", path, t.Unreadable, t.Unwritable)
			route(path, "POST", nil, nil)
			continue
		}
		route(path, "POST", nil, func(c *web.Ctx) { c.Body(t, web.RequestBody(c, &web.BodyArg{Type: t, Required: true})) })
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(listener.Addr())
	log.Fatal(http.Serve(web.Listen(listener), app))
}
