// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Command courtsearch is the Go candidate for the pinned FACT oracle fixture.
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/json"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/web"
	"github.com/marcelocantos/jago/rt/web/webjava"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "--jago.identity" {
		name, err := os.Executable()
		if err != nil {
			return err
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		fmt.Printf("%x\n", h.Sum(nil))
		return nil
	}

	addr, dsn := os.Getenv("HTTP_ADDR"), os.Getenv("DB_URL")
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" || port == "" || dsn == "" {
		return errors.New("courtsearch needs the oracle's loopback HTTP_ADDR and DB_URL")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return err
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeExec
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())

	handler, err := newServer(conn)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(web.Listen(listener)) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

type server struct {
	conn *pgx.Conn
	mu   sync.Mutex
	app  *web.App
}

func newServer(conn *pgx.Conn) (*server, error) {
	if err := security.UseVersion("6.5.11"); err != nil {
		return nil, err
	}
	config, err := security.NewConfiguration(&security.ConfigurationArgs{})
	if err != nil {
		return nil, err
	}
	httpSecurity := config.HttpSecurity()
	httpSecurity.AuthorizeHttpRequests(func(auth *security.AuthorizeHttpRequestsConfigurer) {
		auth.RequestMatchersMethod(http.MethodGet, []string{"/courts/all"}).Authenticated().
			AnyRequest().PermitAll()
	})
	// SecurityConfiguration uses the OAuth2 resource-server entry point.
	// The fixture admits anonymous requests only. The request cache and
	// servlet session still handle the denial and issue the cookie.
	httpSecurity.ExceptionHandling(func(configurer *security.ExceptionHandlingConfigurer) {
		configurer.AuthenticationEntryPoint(security.AuthenticationEntryPointFunc(
			func(_ *java.Thread, _ security.HttpServletRequest, w security.HttpServletResponse, _ *security.AuthenticationException) {
				w.SetHeader("WWW-Authenticate", "Bearer")
				w.SetStatus(http.StatusUnauthorized)
			}))
	})
	proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{
		Chains:      []security.SecurityFilterChain{httpSecurity.Build()},
		Unwitnessed: true, // Hand-authored stand. HTTP is judged by the JVM replay.
	})
	if err != nil {
		return nil, err
	}
	jdk := webjava.JDK()
	mapper, err := json.NewMapper(json.BootDefaults(jdk))
	if err != nil {
		return nil, err
	}
	app, err := web.New(&web.Config{
		Boot: "3.5.16", JSON: mapper, Java: webjava.Java(), Filter: webjava.Hook(proxy),
	})
	if err != nil {
		return nil, err
	}
	validation, err := web.BuildMethodValidation("getCourtsBySearch", &web.MVCMethodValidation{
		Mode: "aop",
		Parameters: []web.MVCValidatedParam{{
			Name: "prefix", Type: "java.lang.String",
			Constraints: []web.ConstraintInfo{
				{Annotation: "jakarta.validation.constraints.Size", Message: "{jakarta.validation.constraints.Size.message}", Attributes: map[string]any{"min": int64(1), "max": int64(1)}},
				{Annotation: "jakarta.validation.constraints.NotBlank", Message: "{jakarta.validation.constraints.NotBlank.message}"},
			},
		}},
	}, &web.ValidatorArgs{JDK: jdk})
	if err != nil {
		return nil, err
	}
	s := &server{conn: conn, app: app}
	app.Handle(&web.Route{
		Method: "getCourtsBySearch", Paths: []string{"/courts/search"}, Methods: []string{http.MethodGet},
		Handler: func(c *web.Ctx) {
			prefix := web.RequestParam(c, &web.Param{Name: "prefix", Type: "java.lang.String", Required: true}, web.String).(string)
			validation.Check(c, []any{prefix})
			s.search(c, jdk, prefix)
		},
	})
	app.Handle(&web.Route{
		Method: "getAllCourts", Paths: []string{"/courts/all"}, Methods: []string{http.MethodGet},
		Handler: func(c *web.Ctx) {
			// Only the anonymous denial of this mapping is in scope.
			c.SendError(http.StatusNotImplemented, "authenticated court listing is outside the fixture")
		},
	})
	return s, nil
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet && r.URL.Path == "/health" {
		w.WriteHeader(http.StatusOK)
		return
	}
	if r.Method != http.MethodGet || r.URL.RawPath != "" || r.ContentLength != 0 ||
		r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" ||
		r.Header.Get("Accept-Language") != "" ||
		(r.Header.Get("Accept") != "" && r.Header.Get("Accept") != "*/*" &&
			r.Header.Get("Accept") != "application/json") {
		http.Error(w, "request outside the FACT court-search fixture", http.StatusNotImplemented)
		return
	}
	switch r.URL.Path {
	case "/courts/all":
		if r.URL.RawQuery != "" {
			http.Error(w, "query outside the FACT court-search fixture", http.StatusNotImplemented)
			return
		}
	case "/courts/search":
		query, err := url.ParseQuery(r.URL.RawQuery)
		prefixes, hasPrefix := query["prefix"]
		if err != nil || len(query) > 0 && (!hasPrefix || len(query) != 1 || len(prefixes) != 1) {
			http.Error(w, "query outside the FACT court-search fixture", http.StatusNotImplemented)
			return
		}
	default:
		http.Error(w, "request outside the FACT court-search fixture", http.StatusNotImplemented)
		return
	}
	s.app.ServeHTTP(w, r)
}

func (s *server) search(c *web.Ctx, jdk *json.JDK, prefix string) {
	// One pgx connection serves the fixture. Oracle cases themselves each
	// run in a separate process with a fresh database.
	s.mu.Lock()
	courts, err := findCourtByNameStartingWithIgnoreCaseAndDisplayedOrderByNameAsc(c.Context(), s.conn, prefix, true)
	s.mu.Unlock()
	if err != nil {
		log.Printf("court search: %v", err)
		c.SendError(http.StatusInternalServerError, "")
		return
	}
	references := jdk.NewCollection("java.util.ArrayList")
	for _, court := range courts {
		var date any
		if court.UpdatedAt != nil {
			date = court.UpdatedAt.Local().Format("02 Jan 2006")
		}
		record := jdk.NewMap("java.util.LinkedHashMap")
		jdk.Put(record, "name", nullableString(court.Name))
		jdk.Put(record, "slug", nullableString(court.Slug))
		jdk.Put(record, "updated_at", date)
		jdk.Put(record, "displayed", court.Displayed)
		jdk.Put(record, "region", court.RegionID)
		jdk.Add(references, record)
	}
	c.Body(json.ObjectType, references)
}

func nullableString(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}
