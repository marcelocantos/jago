// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jpa

import (
	"crypto/sha256"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

// Serve starts the generated read module for the witnessed library line.
func Serve(reads []Read, identity string) error {
	if len(os.Args) == 2 && os.Args[1] == "--jago.identity" {
		if identity != "" {
			fmt.Println(identity)
			return nil
		}
		file, err := os.Executable()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		fmt.Printf("%x\n", sha256.Sum256(b))
		return nil
	}
	if len(reads) == 0 {
		return fmt.Errorf("no JPA reads")
	}
	if len(os.Args) > 1 {
		return fmt.Errorf("JPA read module does not accept configuration arguments")
	}
	d := reads[0].JVMDefaults
	log.Printf("jpa: reproduces a JVM with default locale %s, zone %s and charset %s", d["locale"], d["zone"], d["charset"])
	if profile := os.Getenv("SPRING_PROFILES_ACTIVE"); profile != "" && profile != reads[0].Profile {
		return fmt.Errorf("unwitnessed JPA profile %q", profile)
	}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(key, "SPRING_") && key != "SPRING_PROFILES_ACTIVE" {
			return fmt.Errorf("unwitnessed configuration key %s", key)
		}
	}
	// The 42.7.15 read path matches 42.7.14. No batch writes are admitted.
	versions := jdbc.LibraryVersions{SpringFramework: "7.1.0", PgJDBC: "42.7.14"}
	if reads[0].Hibernate6 {
		versions.SpringFramework = "6.2.19"
	}
	if err := jdbc.UseLibraryVersions(&versions); err != nil {
		return err
	}
	for _, key := range []string{"HTTP_ADDR", "JDBC_URL", "DB_USER", "DB_PASSWORD"} {
		if os.Getenv(key) == "" {
			return fmt.Errorf("missing %s", key)
		}
	}
	// A view over a loaded graph must reproduce the witnessed renders
	// before anything else starts.
	for _, read := range reads {
		if read.Graph != nil && read.Graph.Reload {
			read.View.compile()
			if err := read.View.verify(read.Graph.Model, &read.Graph.Root); err != nil {
				return err
			}
		}
		if read.PageView != nil {
			read.View.compile()
			if err := read.verifyPage(); err != nil {
				return err
			}
		}
	}
	env, err := config.Load(&config.Args{Defaults: map[string]string{
		"spring.datasource.url":      os.Getenv("JDBC_URL"),
		"spring.datasource.username": os.Getenv("DB_USER"),
		"spring.datasource.password": os.Getenv("DB_PASSWORD"),
		"spring.jpa.open-in-view":    "false", "spring.jpa.hibernate.ddl-auto": "none",
		"spring.config.location": "optional:classpath:/",
	}})
	if err != nil {
		return err
	}
	ds, err := jdbc.NewDataSource(env)
	if err != nil {
		return err
	}
	defer func() {
		if err := ds.Close(); err != nil {
			log.Print(err)
		}
	}()
	tm, err := jdbc.NewJpaTransactionManager(ds, env)
	if err != nil {
		return err
	}
	boot := "4.2"
	if reads[0].Hibernate6 {
		boot = "3.5"
	}
	mapper, err := json.NewMapper(json.BootDefaults(webjava.JDK()))
	if err != nil {
		return err
	}
	app, err := web.New(&web.Config{Boot: boot, ErrorLocation: time.Local, JSON: mapper, Upstream: os.Getenv("JAGO_UPSTREAM_URL")})
	if err != nil {
		return err
	}
	// The existing MVC listener handles requests for the Java lane,
	// including the original request bytes on reused connections.
	register := func(path, method string, produces []string, handle handler) error {
		return app.Register(&web.Route{Paths: []string{path}, Methods: []string{"GET"}, Method: method, Produces: produces, Handler: func(c *web.Ctx) {
			_, response := c.Servlet()
			handle(servletWriter{response, c.Header()}, c)
		}})
	}
	if err := registerReads(register, jdbc.NewTemplate(ds), tm, reads); err != nil {
		return err
	}
	if err := register("/_jago/ready", "ready", nil, func(w http.ResponseWriter, _ *web.Ctx) { w.WriteHeader(200) }); err != nil {
		return err
	}
	ln, err := net.Listen("tcp", os.Getenv("HTTP_ADDR"))
	if err != nil {
		return err
	}
	server := http.Server{Handler: app, ReadHeaderTimeout: 5 * time.Second}
	return server.Serve(web.Listen(ln))
}

type servletWriter struct {
	response *web.ServletResponse
	header   http.Header
}

func (w servletWriter) Header() http.Header  { return w.header }
func (w servletWriter) WriteHeader(code int) { w.response.SetStatus(int32(code)) }
func (w servletWriter) Write(data []byte) (int, error) {
	w.response.WriteBytes(data)
	return len(data), nil
}
