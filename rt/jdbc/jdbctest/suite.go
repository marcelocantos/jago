// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package jdbctest

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/marcelocantos/jago/rt/config"
	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc"
	"github.com/marcelocantos/jago/rt/tx"
)

// BootLine is the Spring Boot line whose fixtures the tests replay.
// JAGO_JDBC_BOOT_LINE selects another recorded line.
func BootLine() string {
	if line := os.Getenv("JAGO_JDBC_BOOT_LINE"); line != "" {
		return line
	}
	return "3.5"
}

// SkipEnv is the environment variable that lets a machine without
// Docker skip the fixture tests. Without it, a missing Docker fails
// them.
const SkipEnv = "JAGO_SKIP_DOCKER_TESTS"

// Env is the configuration the Go side is built from: the shared
// datasource.properties plus the container's URL and credentials.
type Env map[string]string

// Get is Environment.getProperty.
func (e Env) Get(key string) (string, bool) { return e.Load().Get(key) }

// Bind lists the names set below a prefix.
func (e Env) Bind(prefix string) (map[string]string, error) { return e.Load().Bind(prefix) }

// Load turns the pairs into the Environment the real rt/config builds
// from an application.properties file holding them, so that the packs
// are configured in the tests the way a generated service configures
// them. Extra arguments are KEY=VALUE environment variables.
func (e Env) Load(environ ...string) *config.Environment {
	dir, err := os.MkdirTemp("", "jago-jdbc-env-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	keys := make([]string, 0, len(e))
	for k := range e {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(propertiesEscape(k, true) + "=" + propertiesEscape(e[k], false) + "\n")
	}
	if err := os.WriteFile(filepath.Join(dir, "application.properties"), []byte(b.String()), 0o644); err != nil {
		panic(err)
	}
	env, err := config.Load(&config.Args{Dir: dir, Environ: environ})
	if err != nil {
		panic(fmt.Sprintf("jdbctest: rt/config could not load %v: %v", e, err))
	}
	return env
}

// propertiesEscape writes text for a .properties file.
func propertiesEscape(text string, key bool) string {
	var b strings.Builder
	for i, r := range text {
		switch {
		case r == '\\':
			b.WriteString(`\\\\`)
		case r == '\n':
			b.WriteString(`\\n`)
		case r == '\t':
			b.WriteString(`\\t`)
		case r == ' ' && (key || i == 0):
			b.WriteString(`\\ `)
		case key && (r == '=' || r == ':'):
			b.WriteString(`\\` + string(r))
		case (r == '#' || r == '!') && i == 0:
			b.WriteString(`\\` + string(r))
		case r > 0x7e:
			for _, u := range utf16.Encode([]rune{r}) {
				fmt.Fprintf(&b, `\\u%04x`, u)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// LibraryVersions reads, from the provenance file of the fixtures
// being replayed, the versions of Spring Framework and pgjdbc they
// were recorded from.
func LibraryVersions() (*jdbc.LibraryVersions, error) {
	data, err := os.ReadFile(filepath.Join(FixtureDir("jdbc", BootLine()), "RECORDED.txt"))
	if err != nil {
		return nil, err
	}
	v := &jdbc.LibraryVersions{}
	for _, line := range strings.Split(string(data), "\n") {
		if rest, ok := strings.CutPrefix(line, "spring-jdbc: "); ok {
			v.SpringFramework = strings.TrimSpace(rest)
		}
		if rest, ok := strings.CutPrefix(line, "postgresql: "); ok {
			v.PgJDBC = strings.TrimSpace(rest)
		}
	}
	return v, nil
}

// LoadEnv reads testdata/datasource.properties and adds the database
// location.
func LoadEnv(pg *Postgres) (Env, error) {
	env := Env{
		"spring.datasource.url":      pg.JDBCURL(),
		"spring.datasource.username": pg.User,
		"spring.datasource.password": pg.Password,
	}
	f, err := os.Open(filepath.Join(TestdataDir(), "datasource.properties"))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		env[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return env, sc.Err()
}

// Ctx is what a Go scenario works with: the counterpart of the
// recorder's Ctx.java.
type Ctx struct {
	Th     *java.Thread
	DS     *jdbc.DataSource
	JDBC   *jdbc.Template
	Named  *jdbc.NamedTemplate
	Client *jdbc.Client
	TM     *tx.Manager

	// Suite is the suite the scenario runs in: its database, for a
	// scenario that builds pools of its own.
	Suite *Suite

	t     *testing.T
	peer  *Peer
	steps []Step
}

// Scenario is one scenario, the twin of a recorder scenario of the
// same name.
type Scenario func(c *Ctx)

// thrown runs a body and returns what it threw. A panic that is not a
// Java throwable is a bug in the packs or the scenario and fails the
// test with its stack.
func (c *Ctx) thrown(name string, body func()) (ex *Exception) {
	defer func() {
		if r := recover(); r != nil {
			ex = EncodeException(r)
			if ex == nil {
				c.t.Fatalf("step %q: Go panic that is not a Java throwable: %v\n%s", name, r, debug.Stack())
			}
		}
	}()
	body()
	return nil
}

// Step runs the body and records its result, or the exception it
// threw. It returns the result, nil when it threw.
func (c *Ctx) Step(name string, body func() any) any {
	var result any
	step := Step{Name: name}
	if ex := c.thrown(name, func() { result = body() }); ex != nil {
		step.Exception = ex
	} else {
		v := Encode(result)
		step.Value = &v
	}
	c.steps = append(c.steps, step)
	return result
}

// Run runs a body with no result.
func (c *Ctx) Run(name string, body func()) {
	step := Step{Name: name}
	if ex := c.thrown(name, body); ex != nil {
		step.Exception = ex
	} else {
		step.Value = Void()
	}
	c.steps = append(c.steps, step)
}

// Note records a value the scenario observed.
func (c *Ctx) Note(name string, value any) {
	v := Encode(value)
	c.steps = append(c.steps, Step{Name: name, Value: &v})
}

// Peer records what a second connection sees now.
func (c *Ctx) Peer(name, sql string) {
	step := Step{Name: name}
	rows, err := c.peer.Query(context.Background(), sql)
	if err != nil {
		step.PeerError = err.Error()
	} else {
		step.Peer = rows
	}
	c.steps = append(c.steps, step)
}

// OnNewThread runs a body on another logical thread and waits for it.
func (c *Ctx) OnNewThread(body func(th *java.Thread)) {
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		body(java.NewThread(context.Background(), "other"))
	}()
	if r := <-done; r != nil {
		panic(java.Throw(java.NewIllegalStateException("thread body threw"), ""))
	}
}

// Throw throws a Java throwable.
func Throw(t java.Throwable) { panic(java.Throw(t, "")) }

// Suite is a PostgreSQL container and the Go beans built over it, for
// running scenarios against their fixtures.
type Suite struct {
	pg *Postgres
	ds *jdbc.DataSource
	tm *tx.Manager
	// last are scenarios Replay runs after all the others, in this
	// order, as the recorder did.
	last []string
}

// RunLast makes Replay run the named scenarios after all the others,
// as the recorder did: a scenario that leaves a connection checked out
// with its transaction open (as JpaTransactionManager does after a
// beforeCommit callback throws a TransactionException) holds locks the
// scenarios after it would wait for.
func (s *Suite) RunLast(names ...string) { s.last = append(s.last, names...) }

// Start starts the database and builds the data source and transaction
// manager from the shared configuration. Docker missing is a failure,
// unless SkipEnv is set.
func Start(t *testing.T) *Suite { return start(t, false) }

// StartJPA is Start with the transaction manager Spring Boot registers
// when JPA is on the class path (jdbc.NewJpaTransactionManager),
// configured as the JPA recorder is (spring.jpa.open-in-view=false), for
// the txjpa fixtures.
func StartJPA(t *testing.T) *Suite { return start(t, true) }

func start(t *testing.T, jpa bool) *Suite {
	t.Helper()
	if os.Getenv(SkipEnv) != "" {
		t.Skipf("%s is set: skipping tests that need Docker", SkipEnv)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	pg, err := StartPostgres(ctx)
	if err != nil {
		t.Fatalf("these tests need Docker (set %s=1 to skip them): %v", SkipEnv, err)
	}
	t.Cleanup(pg.Close)
	env, err := LoadEnv(pg)
	if err != nil {
		t.Fatal(err)
	}
	zone, err := time.LoadLocation(Zone)
	if err != nil {
		t.Fatal(err)
	}
	// The recording JVM ran with this default zone.
	jdbc.DefaultZone = zone
	// The packs reproduce the library generation of the fixtures.
	versions, err := LibraryVersions()
	if err != nil {
		t.Fatal(err)
	}
	if err := jdbc.UseLibraryVersions(versions); err != nil {
		t.Fatal(err)
	}
	ds, err := jdbc.NewDataSourceArgs(&jdbc.DataSourceArgs{Env: env, Zone: zone})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ds.Close() })
	// Fill the pool before the first scenario, as the recorder does,
	// so that no connection is opened in the middle of one.
	warm := java.NewThread(ctx, "warm-up")
	var cons []*jdbc.Connection
	for i := 0; i < 4; i++ {
		cons = append(cons, patientConnection(ds, warm))
	}
	for _, con := range cons {
		con.Close()
	}
	var tm *tx.Manager
	if jpa {
		env["spring.jpa.hibernate.ddl-auto"] = "none"
		env["spring.jpa.open-in-view"] = "false"
		tm, err = jdbc.NewJpaTransactionManager(ds, env)
	} else {
		tm, err = jdbc.NewTransactionManager(ds, env)
	}
	if err != nil {
		t.Fatal(err)
	}
	return &Suite{pg: pg, ds: ds, tm: tm}
}

// Postgres returns the suite's database.
func (s *Suite) Postgres() *Postgres { return s.pg }

// Replay runs every scenario and compares it with its fixture. Every
// recorded fixture of the pack must have a scenario, and every scenario
// a fixture: nothing recorded goes unreplayed.
func (s *Suite) Replay(t *testing.T, pack string, scenarios map[string]Scenario) {
	t.Helper()
	recorded, err := Recorded(pack, BootLine())
	if err != nil {
		t.Fatalf("fixtures of %s: %v", pack, err)
	}
	have := map[string]bool{}
	for _, name := range recorded {
		have[name] = true
		if scenarios[name] == nil {
			t.Errorf("fixture %s has no Go scenario", name)
		}
	}
	names := make([]string, 0, len(scenarios))
	for name := range scenarios {
		names = append(names, name)
		if !have[name] {
			t.Errorf("scenario %s has no recorded fixture", name)
		}
	}
	sort.Strings(names)
	for _, last := range s.last {
		if i := slices.Index(names, last); i >= 0 {
			names = append(slices.Delete(names, i, i+1), last)
		}
	}
	only := os.Getenv("JAGO_JDBC_ONLY")
	ledger := readRefusals(pack)
	refused := map[string]bool{}
	ran := map[string]bool{}
	for _, name := range names {
		if !have[name] || (only != "" && !strings.Contains(name, only)) {
			continue
		}
		ran[name] = true
		t.Run(strings.TrimPrefix(name, pack+"/"), func(t *testing.T) {
			want, err := ReadFixture(name, BootLine())
			if err != nil {
				t.Fatal(err)
			}
			got := s.RunScenario(t, name, scenarios[name])
			for _, line := range acceptRefusals(name, want, got) {
				refused[line] = true
			}
			if dir := os.Getenv("JAGO_JDBC_DUMP"); dir != "" {
				// For inspecting a mismatch: what the Go side did, in
				// the fixture's own form.
				data, _ := json.MarshalIndent(got, "", "  ")
				os.MkdirAll(filepath.Join(dir, pack), 0o755)
				os.WriteFile(filepath.Join(dir, name+".json"), data, 0o644)
			}
			diffs := Diff(want, got)
			for i, d := range diffs {
				if i == 12 {
					t.Errorf("... and %d more differences", len(diffs)-i)
					break
				}
				t.Error(d)
			}
		})
	}
	checkRefusals(t, pack, ledger, refused, ran)
}

// A step the packs refuse by name (an UnsupportedOperationException
// whose message begins "rt/jdbc:" or "rt/tx:") stands in for whatever
// Spring did, but only when it is listed in the pack's refusal ledger,
// REFUSED.txt in the fixture directory: one line per refused step,
// "scenario<TAB>step<TAB>message". A refusal that is not listed fails
// the test, and so does a listed one that no longer happens, so the
// set changes only by a deliberate commit. JAGO_JDBC_WRITE_REFUSALS=1
// rewrites the ledger from a run of every scenario.

func refusalsPath(pack string) string {
	return filepath.Join(FixtureDir(pack, BootLine()), "REFUSED.txt")
}

func readRefusals(pack string) map[string]bool {
	out := map[string]bool{}
	data, err := os.ReadFile(refusalsPath(pack))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			out[line] = true
		}
	}
	return out
}

// acceptRefusals replaces each refused step of got with the recorded
// one and returns the ledger lines of the refusals.
func acceptRefusals(scenario string, want, got *Fixture) []string {
	var lines []string
	for i := range got.Steps {
		ex := got.Steps[i].Exception
		if ex == nil || ex.Message == nil || ex.Class != "java.lang.UnsupportedOperationException" ||
			!(strings.HasPrefix(*ex.Message, "rt/jdbc:") || strings.HasPrefix(*ex.Message, "rt/tx:")) {
			continue
		}
		if i >= len(want.Steps) || want.Steps[i].Name != got.Steps[i].Name {
			continue
		}
		lines = append(lines, scenario+"\t"+got.Steps[i].Name+"\t"+*ex.Message)
		got.Steps[i] = want.Steps[i]
	}
	return lines
}

func checkRefusals(t *testing.T, pack string, ledger, refused, ran map[string]bool) {
	t.Helper()
	if os.Getenv("JAGO_JDBC_WRITE_REFUSALS") != "" {
		var lines []string
		for line := range refused {
			lines = append(lines, line)
		}
		sort.Strings(lines)
		text := "# Steps the pack refuses by name where Spring gave a result, by scenario and step.\n" +
			"# Checked by jdbctest.Replay; rewritten with JAGO_JDBC_WRITE_REFUSALS=1.\n" + strings.Join(lines, "\n") + "\n"
		if err := os.WriteFile(refusalsPath(pack), []byte(text), 0o644); err != nil {
			t.Error(err)
		}
		return
	}
	for line := range refused {
		if !ledger[line] {
			t.Errorf("refusal not in %s: %s", refusalsPath(pack), line)
		}
	}
	for line := range ledger {
		scenario, _, _ := strings.Cut(line, "\t")
		if ran[scenario] && !refused[line] {
			t.Errorf("refusal listed in %s no longer happens: %s", refusalsPath(pack), line)
		}
	}
	if len(refused) > 0 {
		t.Logf("%d steps refused by name (%s)", len(refused), refusalsPath(pack))
	}
}

// RunScenario runs one scenario through the packs and returns what
// happened in the same form the recorder writes.
func (s *Suite) RunScenario(t *testing.T, name string, scenario Scenario) *Fixture {
	t.Helper()
	ctx := context.Background()
	if err := s.pg.Reset(ctx); err != nil {
		t.Fatal(err)
	}
	peer, err := s.pg.NewPeer(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	main := java.NewThread(ctx, "main")
	s.resetPool(main)
	c := &Ctx{Th: main, DS: s.ds, JDBC: jdbc.NewTemplate(s.ds), TM: s.tm, Suite: s, t: t, peer: peer}
	c.Named = jdbc.NewNamedTemplate(c.JDBC)
	c.Client = jdbc.NewClient(c.JDBC)
	if err := s.pg.Begin(ctx); err != nil {
		t.Fatal(err)
	}
	if ex := c.thrown("<escaped>", func() { scenario(c) }); ex != nil {
		c.steps = append(c.steps, Step{Name: "<escaped>", Exception: ex})
	}
	transcript, err := s.pg.End(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := s.pg.Dump(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return &Fixture{Scenario: name, Steps: c.steps, Tables: tables, Transcript: transcript}
}

// resetPool puts the pool in the state the recorder puts HikariCP in
// before every scenario, before the log is read
// (RecorderApplication.resetPool): the thread that runs the scenario
// borrows as many connections as the pool has room for, clears the
// session state scenarios leave behind, and returns them in the order
// the server started them.
// patientConnection is GetConnection retried past the pool's short
// connection timeout, for the harness's own work outside any scenario,
// as the recorder does: a loaded machine opens connections slowly.
func patientConnection(ds *jdbc.DataSource, th *java.Thread) *jdbc.Connection {
	for attempt := 1; ; attempt++ {
		var con *jdbc.Connection
		thrown := func() (r any) {
			defer func() { r = recover() }()
			con = ds.GetConnection(th)
			return nil
		}()
		if thrown == nil {
			return con
		}
		if _, ok := java.Caught(thrown).(*jdbc.SQLTransientConnectionException); !ok || attempt == 60 {
			panic(thrown)
		}
	}
}

func (s *Suite) resetPool(th *java.Thread) {
	pool := s.ds.GetHikariPoolMXBean()
	free := s.ds.GetMaximumPoolSize() - pool.GetActiveConnections()
	type held struct {
		con     *jdbc.Connection
		started string
	}
	var cons []held
	for i := int32(0); i < free; i++ {
		con := patientConnection(s.ds, th)
		st := con.CreateStatement()
		for _, sql := range []string{"RESET jago.tag", "RESET work_mem", "DISCARD TEMP", "SELECT pg_advisory_unlock_all()"} {
			st.Execute(sql)
		}
		rs := st.ExecuteQuery("SELECT to_char(backend_start, 'YYYYMMDDHH24MISSUS') || lpad(pid::text, 10, '0') FROM pg_stat_activity WHERE pid = pg_backend_pid()")
		rs.Next()
		cons = append(cons, held{con, rs.GetString(1)})
		st.Close()
	}
	sort.Slice(cons, func(i, j int) bool { return cons[i].started < cons[j].started })
	for _, h := range cons {
		h.con.Close()
	}
}

// The advised methods of the recorder's TxService, as the attributes a
// generated proxy would pass to tx.Run.
var (
	Required            = &tx.Attributes{Method: "jago.recorder.TxService.required"}
	RequiresNew         = &tx.Attributes{Method: "jago.recorder.TxService.requiresNew", Propagation: tx.PropagationRequiresNew}
	Supports            = &tx.Attributes{Method: "jago.recorder.TxService.supports", Propagation: tx.PropagationSupports}
	Mandatory           = &tx.Attributes{Method: "jago.recorder.TxService.mandatory", Propagation: tx.PropagationMandatory}
	NotSupported        = &tx.Attributes{Method: "jago.recorder.TxService.notSupported", Propagation: tx.PropagationNotSupported}
	Never               = &tx.Attributes{Method: "jago.recorder.TxService.never", Propagation: tx.PropagationNever}
	Nested              = &tx.Attributes{Method: "jago.recorder.TxService.nested", Propagation: tx.PropagationNested}
	ReadOnly            = &tx.Attributes{Method: "jago.recorder.TxService.readOnly", ReadOnly: true}
	RequiresNewReadOnly = &tx.Attributes{Method: "jago.recorder.TxService.requiresNewReadOnly", Propagation: tx.PropagationRequiresNew, ReadOnly: true}
	SupportsReadOnly    = &tx.Attributes{Method: "jago.recorder.TxService.supportsReadOnly", Propagation: tx.PropagationSupports, ReadOnly: true}
	Serializable        = &tx.Attributes{Method: "jago.recorder.TxService.serializable", Isolation: tx.IsolationSerializable}
	RepeatableReadRO    = &tx.Attributes{Method: "jago.recorder.TxService.repeatableReadReadOnly", Isolation: tx.IsolationRepeatableRead, ReadOnly: true}
	ReadCommitted       = &tx.Attributes{Method: "jago.recorder.TxService.readCommitted", Isolation: tx.IsolationReadCommitted}
	ReadUncommitted     = &tx.Attributes{Method: "jago.recorder.TxService.readUncommitted", Isolation: tx.IsolationReadUncommitted}
	RollbackForChecked  = &tx.Attributes{Method: "jago.recorder.TxService.rollbackForChecked",
		RollbackFor: []string{"jago.recorder.TxService$CheckedProblem"}}
	NoRollbackForRuntime = &tx.Attributes{Method: "jago.recorder.TxService.noRollbackForRuntime",
		NoRollbackFor: []string{"jago.recorder.TxService$AppRuntimeProblem"}}
	RollbackForExceptionExceptSub = &tx.Attributes{Method: "jago.recorder.TxService.rollbackForExceptionExceptSub",
		RollbackFor: []string{"java.lang.Exception"}, NoRollbackFor: []string{"jago.recorder.TxService$SubCheckedProblem"}}
	RollbackForPattern = &tx.Attributes{Method: "jago.recorder.TxService.rollbackForPattern",
		RollbackForClassName: []string{"CheckedProblem"}}
	NoRollbackForPattern = &tx.Attributes{Method: "jago.recorder.TxService.noRollbackForPattern",
		NoRollbackForClassName: []string{"SpecialProblem"}}
	TimeoutOneSecond = &tx.Attributes{Method: "jago.recorder.TxService.timeoutOneSecond", Timeout: 1}
)

// Tx runs a body the way a call through the TxService proxy does.
func (c *Ctx) Tx(attrs *tx.Attributes, body func() any) any {
	return tx.Run(c.Th, c.TM, attrs, body)
}

// The recorder's exception classes.

type CheckedProblem struct{ java.Exception }

var checkedProblemClass = java.NewClass("jago.recorder.TxService$CheckedProblem", "CheckedProblem", java.KindClass)

func (e *CheckedProblem) As_CheckedProblem() *CheckedProblem { return e }
func (e *CheckedProblem) Class_() *java.Class                { return checkedProblemClass }

type SubCheckedProblem struct{ CheckedProblem }

var subCheckedProblemClass = java.NewClass("jago.recorder.TxService$SubCheckedProblem", "SubCheckedProblem", java.KindClass)

func (e *SubCheckedProblem) As_SubCheckedProblem() *SubCheckedProblem { return e }
func (e *SubCheckedProblem) Class_() *java.Class                      { return subCheckedProblemClass }

type AppRuntimeProblem struct{ java.RuntimeException }

var appRuntimeProblemClass = java.NewClass("jago.recorder.TxService$AppRuntimeProblem", "AppRuntimeProblem", java.KindClass)

func (e *AppRuntimeProblem) As_AppRuntimeProblem() *AppRuntimeProblem { return e }
func (e *AppRuntimeProblem) Class_() *java.Class                      { return appRuntimeProblemClass }

type SpecialProblem struct{ AppRuntimeProblem }

var specialProblemClass = java.NewClass("jago.recorder.TxService$SpecialProblem", "SpecialProblem", java.KindClass)

func (e *SpecialProblem) As_SpecialProblem() *SpecialProblem { return e }
func (e *SpecialProblem) Class_() *java.Class                { return specialProblemClass }

type AppError struct{ java.Error }

var appErrorClass = java.NewClass("jago.recorder.TxService$AppError", "AppError", java.KindClass)

func (e *AppError) As_AppError() *AppError { return e }
func (e *AppError) Class_() *java.Class    { return appErrorClass }

// New builds one of the exceptions above (or any class with the
// throwable constructors) with a message.
func New[T any, P interface {
	*T
	SetSelf(any)
	InitM(string)
	java.Throwable
}](message string) P {
	e := P(new(T))
	e.SetSelf(e)
	e.InitM(message)
	return e
}

// Sprint is a formatting helper for scenarios.
func Sprint(args ...any) string { return fmt.Sprint(args...) }
