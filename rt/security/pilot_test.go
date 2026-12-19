// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package security_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/jdbc/jdbctest"
	"github.com/marcelocantos/jago/rt/security"
	"github.com/marcelocantos/jago/rt/security/sectest"
)

// The pilot service's security configuration (spring-petclinic-rest's
// BasicAuthenticationConfig), in the shape the translator emits, held
// to what real Spring answered and to the SQL it sent PostgreSQL.

// roles is the pilot's Roles bean.
type roles struct {
	OWNER_ADMIN, VET_ADMIN, ADMIN string
}

var pilotRoles = &roles{OWNER_ADMIN: "ROLE_OWNER_ADMIN", VET_ADMIN: "ROLE_VET_ADMIN", ADMIN: "ROLE_ADMIN"}

// pilotVariables is what a generated proxy supplies to the rules: the
// fields of the roles bean the expressions read.
func pilotVariables(path string) any {
	switch path {
	case "@roles.OWNER_ADMIN":
		return java.SAny(pilotRoles.OWNER_ADMIN)
	case "@roles.VET_ADMIN":
		return java.SAny(pilotRoles.VET_ADMIN)
	}
	panic(java.NewIllegalStateException("no variable " + path))
}

type pilotApp struct {
	owners, vets, visits *security.MethodRule
	// advice is the service's @ExceptionHandler(Exception.class).
	advice bool
	who    *api
}

func newPilotApp(advice bool, boot string) (*pilotApp, error) {
	app := &pilotApp{advice: advice, who: &api{boot: boot}}
	for _, r := range []struct {
		rule **security.MethodRule
		expr string
	}{
		{&app.owners, "hasRole(@roles.OWNER_ADMIN)"},
		{&app.vets, "hasRole(@roles.VET_ADMIN)"},
		{&app.visits, "hasAnyRole(@roles.OWNER_ADMIN, @roles.VET_ADMIN)"},
	} {
		rule, err := security.NewMethodRule(&security.MethodRuleArgs{Method: r.expr, PreAuthorize: r.expr})
		if err != nil {
			return nil, err
		}
		*r.rule = rule
	}
	return app, nil
}

// handle is the pilot's controllers and its advice.
func (a *pilotApp) handle(th *java.Thread, request security.HttpServletRequest, response security.HttpServletResponse) {
	out := sectest.Output(request)
	if a.advice {
		// ExceptionControllerAdvice.handleGeneralException: every
		// exception a handler throws becomes a 500 problem document,
		// a denial by method security included.
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			t := java.Caught(r)
			if t == nil {
				panic(r)
			}
			url := request.GetScheme() + "://" + request.GetServerName() + request.GetRequestURI()
			stamp := time.Now().UTC().Format("2006-01-02T15:04:05.000000Z")
			title := java.GetClass(t.Self()).GetSimpleName()
			const detail = "An unexpected error occurred while processing your request"
			// The order Jackson writes a ProblemDetail's fields in, and
			// whether "instance" is among them, is each Boot line's own.
			var body string
			switch a.who.boot {
			case "3.5":
				body = fmt.Sprintf(`{"type":%q,"title":%q,"status":500,"detail":%q,"instance":%q,"timestamp":"%s","schemaValidationErrors":[]}`,
					url, title, detail, request.GetRequestURI(), stamp)
			case "4.0", "4.1":
				body = fmt.Sprintf(`{"detail":%q,"instance":%q,"status":500,"title":%q,"type":%q,"timestamp":"%s","schemaValidationErrors":[]}`,
					detail, request.GetRequestURI(), title, url, stamp)
			default:
				body = fmt.Sprintf(`{"detail":%q,"status":500,"title":%q,"type":%q,"timestamp":"%s","schemaValidationErrors":[]}`,
					detail, title, url, stamp)
			}
			response.SetStatus(500)
			out.WriteBody("application/problem+json", body)
		}()
	}
	path, method := request.GetServletPath(), request.GetMethod()
	current := func() security.Authentication { return security.GetContext(th).GetAuthentication() }
	text := func(s string) { out.WriteBody("text/plain;charset=UTF-8", s) }
	get := method == "GET" || method == "HEAD"
	switch {
	case path == "/api/owners" && method == "OPTIONS":
		if a.who.boot == "4.2" {
			response.SetHeader("Allow", "GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS,QUERY")
			response.SetHeader("Accept-Patch", "")
			response.SetHeader("Accept-Query", "")
		} else {
			response.SetHeader("Allow", "GET,HEAD,POST,PUT,PATCH,DELETE,OPTIONS")
			response.SetHeader("Accept-Patch", "")
		}
	case path == "/api/owners":
		a.owners.Before(th, pilotVariables)
		text(method + " owners " + describe(current()))
	case path == "/api/vets" && get:
		a.vets.Before(th, pilotVariables)
		text("vets " + describe(current()))
	case path == "/api/visits" && get:
		a.visits.Before(th, pilotVariables)
		text("visits")
	case strings.HasPrefix(path, "/api/"):
		a.who.handle(th, request, response)
	default:
		if a.who.boot == "3.5" {
			// Spring MVC 6's resource handler does its CORS processing first.
			for _, v := range []string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers"} {
				response.AddHeader("Vary", v)
			}
		}
		if a.advice {
			// NoResourceFoundException reaches the advice too.
			panic(java.New1((*noResourceFound).InitM, "No static resource "+strings.Trim(path, "/")+"."))
		}
		response.SendError(404, java.NullString)
	}
}

type noResourceFound struct{ java.Exception }

var noResourceFoundClass = java.JDKClass("org.springframework.web.servlet.resource.NoResourceFoundException")

func (e *noResourceFound) Class_() *java.Class { return noResourceFoundClass }

// buildPilot wires the pilot's beans as generated code would.
func buildPilot(db *sectest.Database, line bootLine, name string) (*sectest.Container, *security.DefaultSecurityFilterChain, error) {
	advice := name == "pilot"
	if err := useLine(line); err != nil {
		return nil, nil, err
	}
	// The data source is configured from properties as a generated
	// service configures it (the JDBC pack's test environment builds
	// the real rt/config Environment from them).
	ds, err := jdbc.NewDataSource(jdbctest.Env{
		"spring.datasource.url": db.JDBCURL(), "spring.datasource.username": db.User, "spring.datasource.password": db.Password,
	})
	if err != nil {
		return nil, nil, err
	}
	db.OnClose(func() { ds.Close() })
	// Boot's default user exists beside the application's configuration
	// and is not consulted: the global builder is configured.
	defaultUser := security.DefaultUserDetailsManager(mapEnv{"spring.security.user.name": "boot", "spring.security.user.password": "bootpw"}, nil)
	config, err := security.NewConfiguration(&security.ConfigurationArgs{
		UserDetailsService: defaultUser,
		// @Bean PasswordEncoder passwordEncoder() { return new BCryptPasswordEncoder(); }
		PasswordEncoder: security.NewBCryptPasswordEncoder(nil),
	})
	if err != nil {
		return nil, nil, err
	}
	// @Autowired configureGlobal(AuthenticationManagerBuilder auth)
	config.AuthenticationManagerBuilder().JdbcAuthentication().
		DataSource(ds).
		UsersByUsernameQuery("select username,password,enabled from users where username=?").
		AuthoritiesByUsernameQuery("select username,role from roles where username=?")
	// @Bean SecurityFilterChain filterChain(HttpSecurity http)
	http := config.HttpSecurity()
	http.Csrf(func(c *security.CsrfConfigurer) { c.Disable() }). // AbstractHttpConfigurer::disable
									AuthorizeHttpRequests(func(authz *az) { authz.AnyRequest().Authenticated() }).
									HttpBasic(security.WithDefaults[*security.HttpBasicConfigurer]())
	chain := http.Build()
	spring, err := sectest.ReadChains(filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".chains.txt"))
	if err != nil {
		return nil, nil, err
	}
	proxy, err := security.NewFilterChainProxy(&security.FilterChainProxyArgs{Chains: []sfc{chain}, SpringChains: spring})
	if err != nil {
		return nil, nil, err
	}
	app, err := newPilotApp(advice, line.boot)
	if err != nil {
		return nil, nil, err
	}
	return &sectest.Container{
		Filter: proxy, Handler: app.handle, ContextPath: "/petclinic",
		Tomcat11: line.major == "4", Boot4: line.major == "4", RelativeRedirects: line.boot == "4.2",
	}, chain, nil
}

// TestPilot replays the pilot configuration against PostgreSQL in
// Docker: every recorded exchange, and the statements each request
// made the server execute (text, bind values, order, connection).
func TestPilot(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	for _, line := range bootLines {
		for _, name := range []string{"pilot", "pilot-plain"} {
			path := filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".json")
			if _, err := os.Stat(path); err != nil {
				continue
			}
			t.Run(line.boot+"/"+name, func(t *testing.T) {
				db, err := sectest.StartDatabase(ctx, "testdata", "pilot")
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				container, chain, err := buildPilot(db, line, name)
				if err != nil {
					t.Fatal(err)
				}
				// The chain has the filters Spring logged for it.
				logged, err := os.ReadFile(filepath.Join("testdata", "fixtures", "boot-"+line.boot, name+".chains.txt"))
				if err != nil {
					t.Fatal(err)
				}
				var filters []string
				for _, full := range chain.FilterClassNames() {
					filters = append(filters, full[strings.LastIndexAny(full, ".$")+1:])
				}
				if got := strings.Join(filters, " "); got != strings.TrimSpace(string(logged)) {
					t.Errorf("filters:\n  spring %s\n  go     %s", strings.TrimSpace(string(logged)), got)
				}
				fixture, err := sectest.Load(path)
				if err != nil {
					t.Fatal(err)
				}
				list, err := sectest.ReadList(filepath.Join("testdata", "requests", name+".txt"))
				if err != nil {
					t.Fatal(err)
				}
				requests := list.For(line.major)
				if len(requests) != len(fixture.Exchange) {
					t.Fatalf("the list has %d requests and the fixture %d: re-record", len(requests), len(fixture.Exchange))
				}
				server := httptest.NewServer(container)
				defer server.Close()
				got, err := sectest.RunWith(server.Listener.Addr().String(), requests, db.Hooks())
				if err != nil {
					t.Fatal(err)
				}
				compared, containerLevel, statements := 0, 0, 0
				for i, want := range fixture.Exchange {
					if containerPage(want.Response.Body) {
						containerLevel++
						if got[i].Response.Status != want.Response.Status {
							t.Errorf("%s\n  status: tomcat %d, go %d", describeRequest(&requests[i]), want.Response.Status, got[i].Response.Status)
						}
						continue
					}
					compared++
					var diffs []string
					if got[i].Response.Status != want.Response.Status {
						diffs = append(diffs, fmt.Sprintf("status: spring %d, go %d", want.Response.Status, got[i].Response.Status))
					}
					wh, gh := comparableHeaders(want.Response.Headers), comparableHeaders(got[i].Response.Headers)
					if !reflect.DeepEqual(wh, gh) {
						diffs = append(diffs, "headers: spring "+headerText(wh)+"| go "+headerText(gh))
					}
					if string(got[i].Response.Body) != string(want.Response.Body) {
						diffs = append(diffs, fmt.Sprintf("body: spring %.200q | go %.200q", want.Response.Body, got[i].Response.Body))
					}
					statements += len(want.SQL)
					if !reflect.DeepEqual(got[i].SQL, want.SQL) {
						diffs = append(diffs, fmt.Sprintf("sql:\n    spring %+v\n    go     %+v", want.SQL, got[i].SQL))
					}
					if len(diffs) > 0 {
						t.Errorf("%s\n  %s", describeRequest(&requests[i]), strings.Join(diffs, "\n  "))
					}
				}
				t.Logf("%s on boot-%s: %d exchanges compared, %d SQL statements, %d answered by Tomcat itself", name, line.boot, compared, statements, containerLevel)
			})
		}
	}
}
