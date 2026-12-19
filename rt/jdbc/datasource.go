// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package jdbc reproduces what a Spring service's JDBC stack does
// against PostgreSQL: Spring JDBC's programming model (JdbcTemplate,
// NamedParameterJdbcTemplate, JdbcClient, exception translation), a
// HikariCP-like pool configured from spring.datasource.*, pgjdbc's
// parameter binding and result conversion, and the data source
// transaction manager for rt/tx.
package jdbc

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
)

// DefaultZone is the JVM default time zone of the service: pgjdbc
// sends it as the session TimeZone and java.sql.Timestamp, Date and
// Time are interpreted in it.
var DefaultZone = time.Local

// defaultZone reads DefaultZone: a process default.
func defaultZone() *time.Location {
	java.ProcessDefault("the default time zone")
	return DefaultZone
}

// zoneName is TimeZone.getDefault().getID() for a Go location.
func zoneName(loc *time.Location) string {
	if name := loc.String(); name != "Local" {
		return name
	}
	java.ProcessDefault("the default time zone")
	if tz := os.Getenv("TZ"); tz != "" {
		return strings.TrimPrefix(tz, ":")
	}
	if link, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(link, "zoneinfo/"); i >= 0 {
			return link[i+len("zoneinfo/"):]
		}
	}
	return "UTC"
}

// dataSourceKeys is what the pack knows below spring.datasource.
var dataSourceKeys = &keyTable{
	prefix: "spring.datasource",
	implemented: []string{
		"url", "username", "password", "driver-class-name", "type",
		"hikari.jdbc-url", "hikari.username", "hikari.password", "hikari.driver-class-name",
		"hikari.maximum-pool-size", "hikari.connection-timeout", "hikari.validation-timeout", "hikari.pool-name",
		"hikari.auto-commit", "hikari.read-only", "hikari.transaction-isolation", "hikari.connection-init-sql",
		"hikari.schema", "hikari.initialization-fail-timeout",
		// The pool's own name unless hikari.pool-name is set
		// (DataSourceConfiguration.Hikari).
		"name",
		// Connection lifetimes (internal/pgwire/pool_lifecycle.go).
		"hikari.minimum-idle", "hikari.idle-timeout", "hikari.max-lifetime", "hikari.keepalive-time",
		// Boot 4.2: lazy wraps the pool in LazyConnectionDataSourceProxy,
		// which is not implemented; eager is the default.
		"connection-fetch",
		// Accepted only with the value that is the pack's behaviour.
		"hikari.register-mbeans", "hikari.allow-pool-suspension", "hikari.isolate-internal-queries",
	},
	// Accepted with no effect a service or the database can observe
	// (rt/jdbc/README.md lists each with its reason).
	noEffect: []string{
		// Names an embedded database; there is none.
		"generate-unique-name",
		// A warning in HikariCP's log.
		"hikari.leak-detection-threshold",
		// HikariCP ignores it before the pool has started.
		"hikari.login-timeout",
	},
	refused: []string{
		"jndi-name", "embedded-database-connection", "xa.data-source-class-name", "xa.properties",
		"hikari.catalog", "hikari.data-source-class-name", "hikari.data-source-j-n-d-i", "hikari.metric-registry",
		"hikari.metrics-tracker-factory", "hikari.health-check-registry", "hikari.exception-override-class-name",
		"hikari.exception-override", "hikari.scheduled-executor", "hikari.thread-factory",
		"hikari.credentials-provider-class-name", "hikari.credentials", "hikari.credentials-provider", "hikari.connection-test-query", "hikari.health-check-properties",
	},
	// The settings of other pools, which Boot binds only onto the pool
	// spring.datasource.type selects and ignores with HikariCP.
	maps: []string{"hikari.data-source-properties", "dbcp2", "tomcat", "oracleucp"},
}

var poolSeq atomic.Int32

// DataSource is the pooled javax.sql.DataSource Spring Boot would
// configure: HikariCP over pgjdbc.
type DataSource struct {
	java.Object
	pool *pgwire.Pool
	opts *pgwire.Options
	zone *time.Location
	// holderKey is the key connection holders are bound to the thread
	// under.
}

var dataSourceClass = java.JDKClass("com.zaxxer.hikari.HikariDataSource")

func (ds *DataSource) Class_() *java.Class { return dataSourceClass }

// ToString is HikariDataSource.toString.
func (ds *DataSource) ToString() string { return "HikariDataSource (" + ds.pool.Name() + ")" }

// DataSourceArgs configures NewDataSourceArgs.
type DataSourceArgs struct {
	// Env supplies spring.datasource.* and spring.datasource.hikari.*.
	Env Properties
	// Zone is the service's default time zone; nil means DefaultZone.
	Zone *time.Location
}

// NewDataSource builds the data source from the same properties the
// Java service uses. It opens no connection: HikariCP under Spring
// Boot starts its pool on first use. A property it does not implement
// is an error naming the key.
func NewDataSource(env Properties) (*DataSource, error) {
	return NewDataSourceArgs(&DataSourceArgs{Env: env})
}

// NewDataSourceArgs is NewDataSource with a time zone.
func NewDataSourceArgs(args *DataSourceArgs) (*DataSource, error) {
	if args.Env == nil {
		return nil, fmtError("the data source needs a configuration (spring.datasource.url)")
	}
	conf, err := dataSourceKeys.bind(args.Env)
	if err != nil {
		return nil, err
	}
	get := conf.get
	props := conf.maps["hikari.data-source-properties"]

	// Boot builds the pool from spring.datasource.url
	// (DataSourceProperties.determineUrl fails without it and without an
	// embedded database) and then binds spring.datasource.hikari.* onto
	// it, so hikari.jdbc-url replaces the URL but cannot stand for it.
	if u, ok := get("url"); !ok || strings.TrimSpace(u) == "" {
		return nil, fmt.Errorf("rt/jdbc: spring.datasource.url is not set (an embedded database is not supported)")
	}
	rawURL, _ := get("hikari.jdbc-url", "url")
	if typ, ok := get("type"); ok && typ != "com.zaxxer.hikari.HikariDataSource" {
		return nil, fmt.Errorf("rt/jdbc: spring.datasource.type=%s is not supported (only com.zaxxer.hikari.HikariDataSource)", typ)
	}
	if driver, ok := get("hikari.driver-class-name", "driver-class-name"); ok && driver != "org.postgresql.Driver" {
		return nil, fmt.Errorf("rt/jdbc: spring.datasource.driver-class-name=%s is not supported (only org.postgresql.Driver)", driver)
	}
	u, err := pgwire.ParseURL(rawURL)
	if err != nil {
		return nil, fmt.Errorf("rt/jdbc: %w", err)
	}
	for k, v := range props {
		// HikariCP hands data source properties to the driver, where
		// the URL's own take precedence.
		if _, set := u.Props[k]; !set {
			u.Props[k] = v
		}
	}
	opts, err := u.DriverOptions()
	if err != nil {
		return nil, fmt.Errorf("rt/jdbc: %w", err)
	}
	if v, ok := get("hikari.username", "username"); ok {
		opts.User = v
	}
	if v, ok := get("hikari.password", "password"); ok {
		opts.Password = v
	}
	if opts.User == "" {
		return nil, fmt.Errorf("rt/jdbc: spring.datasource.username is not set")
	}
	database := u.Database
	if database == "" {
		database = opts.User
	}

	zone := args.Zone
	if zone == nil {
		zone = defaultZone()
	}
	startup := map[string]string{
		"client_encoding":  "UTF8",
		"DateStyle":        "ISO",
		"TimeZone":         postgresZone(zoneName(zone)),
		"application_name": opts.ApplicationName,
	}
	if opts.CurrentSchema != "" {
		startup["search_path"] = opts.CurrentSchema
	}
	if opts.ServerOptions != "" {
		startup["options"] = opts.ServerOptions
	}

	// binaryTransfer=false keeps every result in text form; statements
	// are still server-prepared after the threshold, which decides how
	// a batch syncs (pgwire/querycache.go).
	binaryOIDs := pgwire.DefaultBinaryOIDs()
	if !opts.BinaryTransfer {
		binaryOIDs = map[uint32]bool{}
	}
	cfg := &pgwire.PoolConfig{
		Conn: &pgwire.ConnConfig{PrepareThreshold: opts.PrepareThreshold, Host: u.Host, Port: u.Port, Database: database, User: opts.User, Password: opts.Password,
			SSLMode: opts.SSLMode, SSLRootCert: opts.SSLRootCert, SSLCert: opts.SSLCert, SSLKey: opts.SSLKey,
			Startup: startup, ConnectTimeout: opts.ConnectTimeout, CacheQueries: opts.CacheQueries,
			CacheSizeMiB: pgwire.DefaultCacheSizeMiB, BinaryOIDs: binaryOIDs},
		MaxSize:           10,
		ConnectionTimeout: 30 * time.Second,
		ValidationTimeout: 5 * time.Second,
		AutoCommit:        true,
	}
	intKey := func(key string, min int64) (int64, bool, error) {
		n, ok, err := conf.integer(key)
		if err != nil || !ok {
			return 0, false, err
		}
		if n < min {
			return 0, false, fmt.Errorf("rt/jdbc: spring.datasource.%s cannot be less than %d", key, min)
		}
		return n, true, nil
	}
	boolKey := conf.boolean
	if n, ok, err := intKey("hikari.maximum-pool-size", 1); err != nil {
		return nil, err
	} else if ok {
		cfg.MaxSize = int(n)
	}
	if n, ok, err := intKey("hikari.connection-timeout", 250); err != nil {
		return nil, err
	} else if ok {
		cfg.ConnectionTimeout = time.Duration(n) * time.Millisecond
	}
	// validation-timeout bounds the alive check of a connection that
	// does not answer; no fixture measures another value than the
	// default, so another value is refused.
	if n, ok, err := intKey("hikari.validation-timeout", 250); err != nil {
		return nil, err
	} else if ok && n != 5000 {
		return nil, fmt.Errorf("rt/jdbc: spring.datasource.hikari.validation-timeout=%d is not supported (only 5000)", n)
	}
	if v, ok := get("connection-fetch"); ok && uniform(strings.TrimSpace(v)) != "eager" {
		return nil, fmt.Errorf("rt/jdbc: spring.datasource.connection-fetch=%s is not supported (only eager)", v)
	}
	if cfg.AutoCommit, err = boolKey("hikari.auto-commit", true); err != nil {
		return nil, err
	}
	if cfg.ReadOnly, err = boolKey("hikari.read-only", false); err != nil {
		return nil, err
	}
	for _, off := range []string{"hikari.register-mbeans", "hikari.allow-pool-suspension", "hikari.isolate-internal-queries"} {
		if on, err := boolKey(off, false); err != nil {
			return nil, err
		} else if on {
			return nil, fmt.Errorf("rt/jdbc: spring.datasource.%s=true is not supported", off)
		}
	}
	if v, ok := get("hikari.transaction-isolation"); ok {
		levels := map[string]int{"TRANSACTION_READ_UNCOMMITTED": 1, "TRANSACTION_READ_COMMITTED": 2,
			"TRANSACTION_REPEATABLE_READ": 4, "TRANSACTION_SERIALIZABLE": 8, "1": 1, "2": 2, "4": 4, "8": 8}
		level, ok := levels[strings.ToUpper(strings.TrimSpace(v))]
		if !ok {
			return nil, fmt.Errorf("rt/jdbc: spring.datasource.hikari.transaction-isolation=%s is not supported", v)
		}
		cfg.Isolation = level
	}
	// HikariCP sets the schema (pgjdbc's setSchema) and then runs the
	// init SQL, each as a statement of its own. Fixture:
	// jdbc/review-datasource-pool-options.
	// Without loginTimeout in the URL the driver uses
	// DriverManager's, which HikariCP sets from its connection
	// timeout: at least a second (PoolBase.setLoginTimeout).
	cfg.Conn.LoginTimeout = opts.LoginTimeout
	if cfg.Conn.LoginTimeout == 0 {
		cfg.Conn.LoginTimeout = max(time.Second, (cfg.ConnectionTimeout + 500*time.Millisecond).Truncate(time.Second))
	}
	cfg.Schema, _ = get("hikari.schema")
	cfg.InitSQL, _ = get("hikari.connection-init-sql")
	// initializationFailTimeout: negative means the pool does not try
	// a connection when it starts, so an unreachable database shows as
	// a connection timeout instead of a failed pool start.
	// Zero tries once and lets the pool start on failure, which is the
	// negative case once that attempt has failed; 1 (the default)
	// fails the first getConnection. A longer timeout retries the
	// first connection for that long, which is not implemented.
	cfg.InitializationFailTimeout = 1
	if n, ok, err := conf.integer("hikari.initialization-fail-timeout"); err != nil {
		return nil, err
	} else if ok && n <= 1 {
		cfg.InitializationFailTimeout = n
	} else if ok && n > 1 {
		return nil, fmt.Errorf("rt/jdbc: spring.datasource.hikari.initialization-fail-timeout=%d is not supported (only 1, 0 or a negative value)", n)
	}
	// Boot names the pool after spring.datasource.name, and binding
	// spring.datasource.hikari.pool-name afterwards replaces it
	// (fixture: the round-three review's datasource-name-timeout).
	name, named := get("hikari.pool-name")
	if !named || name == "" {
		name, named = get("name")
	}
	cfg.Name = name
	if !named || cfg.Name == "" {
		cfg.Name = "HikariPool-" + strconv.Itoa(int(poolSeq.Add(1)))
	}

	// The connection lifetimes, as HikariConfig validates them.
	// HikariConfig refuses a negative minimumIdle or idleTimeout.
	minIdle := -1
	if n, ok, err := conf.integer("hikari.minimum-idle"); err != nil {
		return nil, err
	} else if ok {
		if n < 0 {
			return nil, fmt.Errorf("rt/jdbc: spring.datasource.hikari.minimum-idle=%d: minimumIdle cannot be negative", n)
		}
		minIdle = int(n)
	}
	lifetimes := map[string]time.Duration{"hikari.idle-timeout": pgwire.DefaultIdleTimeout,
		"hikari.max-lifetime": pgwire.DefaultMaxLifetime, "hikari.keepalive-time": pgwire.DefaultKeepaliveTime}
	for key := range lifetimes {
		n, ok, err := conf.integer(key)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if n < 0 && key == "hikari.idle-timeout" {
			return nil, fmt.Errorf("rt/jdbc: spring.datasource.hikari.idle-timeout=%d: idleTimeout cannot be negative", n)
		}
		lifetimes[key] = time.Duration(n) * time.Millisecond
	}
	cfg.MinIdle, cfg.IdleTimeout, cfg.MaxLifetime, cfg.KeepaliveTime = pgwire.ValidateNumerics(cfg.MaxSize, minIdle,
		lifetimes["hikari.idle-timeout"], lifetimes["hikari.max-lifetime"], lifetimes["hikari.keepalive-time"])

	ds := &DataSource{pool: pgwire.NewPool(cfg), opts: opts, zone: zone}
	ds.SetSelf(ds)
	return ds, nil
}

// postgresZone is pgjdbc's createPostgresTimeZone: a "GMT+hh" id is
// sent with its sign reversed, as POSIX zone names read.
func postgresZone(id string) string {
	if len(id) <= 3 || !strings.HasPrefix(id, "GMT") {
		return id
	}
	switch id[3] {
	case '+':
		return "GMT-" + id[4:]
	case '-':
		return "GMT+" + id[4:]
	}
	return id
}

// Close closes the pool, as HikariDataSource.close does at shutdown.
func (ds *DataSource) Close() error {
	ds.pool.Close()
	return nil
}

// GetConnection is DataSource.getConnection. It throws SQLException.
func (ds *DataSource) GetConnection(th *java.Thread) *Connection {
	pc, err := ds.pool.Get(th.Context(), th)
	if err != nil {
		throwSQL(err)
	}
	c := &Connection{ds: ds, pc: pc, ctx: th.Context(), open: &openStatements{}}
	c.SetSelf(c)
	return c
}

// openStatements are the statements a connection has handed out and
// not yet closed: HikariCP's ProxyConnection closes them when the
// connection is closed (closeStatements), which gives each prepared
// statement's query back to pgjdbc's statement cache.
type openStatements struct{ list []*Statement }

func (o *openStatements) track(s *Statement) {
	if o != nil {
		o.list = append(o.list, s)
	}
}

func (o *openStatements) untrack(s *Statement) {
	if o == nil {
		return
	}
	for i, x := range o.list {
		if x == s {
			o.list = append(o.list[:i], o.list[i+1:]...)
			return
		}
	}
}

// HikariPoolMXBean is com.zaxxer.hikari.HikariPoolMXBean, the pool's
// counters and eviction.
type HikariPoolMXBean struct {
	java.Object
	pool *pgwire.Pool
}

var hikariPoolMXBeanClass = java.JDKClass("com.zaxxer.hikari.pool.HikariPool")

func (m *HikariPoolMXBean) Class_() *java.Class { return hikariPoolMXBeanClass }

// GetHikariPoolMXBean is HikariDataSource.getHikariPoolMXBean.
func (ds *DataSource) GetHikariPoolMXBean() *HikariPoolMXBean {
	m := &HikariPoolMXBean{pool: ds.pool}
	m.SetSelf(m)
	return m
}

// GetMaximumPoolSize is HikariDataSource.getMaximumPoolSize.
func (ds *DataSource) GetMaximumPoolSize() int32 { return int32(ds.pool.MaxSize()) }

// GetMinimumIdle is HikariDataSource.getMinimumIdle, after HikariCP has
// applied its default (minimumIdle defaults to maximumPoolSize).
func (ds *DataSource) GetMinimumIdle() int32 { return int32(ds.pool.MinIdle()) }

func (m *HikariPoolMXBean) GetTotalConnections() int32 {
	t, _, _, _ := m.pool.Counts()
	return int32(t)
}

func (m *HikariPoolMXBean) GetActiveConnections() int32 {
	_, a, _, _ := m.pool.Counts()
	return int32(a)
}

func (m *HikariPoolMXBean) GetIdleConnections() int32 {
	_, _, i, _ := m.pool.Counts()
	return int32(i)
}

func (m *HikariPoolMXBean) GetThreadsAwaitingConnection() int32 {
	_, _, _, w := m.pool.Counts()
	return int32(w)
}

// SoftEvictConnections is softEvictConnections. HikariCP takes each
// idle connection off the calling thread's own list as it closes it,
// so the thread is passed.
func (m *HikariPoolMXBean) SoftEvictConnections(th *java.Thread) { m.pool.SoftEvict(th) }

// Connection is a java.sql.Connection borrowed from the pool.
type Connection struct {
	java.Object
	ds  *DataSource
	pc  *pgwire.PooledConn
	ctx context.Context
	// For the proxy a ConnectionCallback receives: close does nothing
	// and every statement created gets the template's settings.
	suppressClose bool
	onStatement   func(st *Statement)
	// open is shared with the proxies made of this connection.
	open *openStatements
}

var connectionClass = java.JDKClass("com.zaxxer.hikari.pool.HikariProxyConnection")

func (c *Connection) Class_() *java.Class { return connectionClass }

// sessionZone is the zone pgjdbc's TimestampUtils prints binary
// timestamptz and timetz values in: the session TimeZone the server
// last reported (QueryExecutorImpl.receiveParameterStatus), which
// starts as the JVM default zone pgjdbc sent.
func (c *Connection) sessionZone() *time.Location {
	if name := c.pc.ParameterStatus("TimeZone"); name != "" {
		if loc, err := time.LoadLocation(name); err == nil {
			return loc
		}
		// TimeZone.getTimeZone of an unknown id is GMT.
		return time.FixedZone("GMT", 0)
	}
	return c.ds.zone
}

func check(err *pgwire.SQLError) {
	if err != nil {
		throwSQL(err)
	}
}

// Close is Connection.close by the thread that borrowed the
// connection: back to the pool.
func (c *Connection) Close() { c.closeBy(nil) }

// CloseOn is Connection.close called on a given thread: HikariCP keeps
// the returned connection on that thread's own list, whichever thread
// borrowed it.
func (c *Connection) CloseOn(th *java.Thread) { c.closeBy(th) }

func (c *Connection) closeBy(th *java.Thread) {
	if c.suppressClose {
		return
	}
	if c.open != nil {
		for _, st := range append([]*Statement(nil), c.open.list...) {
			st.Close()
		}
	}
	if th == nil {
		check(c.pc.Close(c.ctx))
		return
	}
	check(c.pc.CloseBy(c.ctx, th))
}

// IsClosed is isClosed.
func (c *Connection) IsClosed() bool {
	if c.suppressClose {
		return false
	}
	return c.pc.IsClosed()
}

// GetAutoCommit is getAutoCommit.
func (c *Connection) GetAutoCommit() bool { return c.pc.AutoCommit() }

// SetAutoCommit is setAutoCommit.
func (c *Connection) SetAutoCommit(on bool) { check(c.pc.SetAutoCommit(c.ctx, on)) }

// IsReadOnly is isReadOnly.
func (c *Connection) IsReadOnly() bool { return c.pc.ReadOnly() }

// SetReadOnly is setReadOnly.
func (c *Connection) SetReadOnly(on bool) { check(c.pc.SetReadOnly(on)) }

// GetTransactionIsolation is getTransactionIsolation.
func (c *Connection) GetTransactionIsolation() int32 {
	level, err := c.pc.TransactionIsolation(c.ctx)
	check(err)
	return int32(level)
}

// SetTransactionIsolation is setTransactionIsolation.
func (c *Connection) SetTransactionIsolation(level int32) {
	check(c.pc.SetTransactionIsolation(c.ctx, int(level)))
}

// Commit is commit.
func (c *Connection) Commit() { check(c.pc.Commit(c.ctx)) }

// Rollback is rollback.
func (c *Connection) Rollback() { check(c.pc.Rollback(c.ctx)) }

// Savepoint is a java.sql.Savepoint (pgjdbc's PSQLSavepoint).
type Savepoint struct {
	java.Object
	named    bool
	name     string
	id       int32
	released bool
}

func (s *Savepoint) check() {
	if s.released {
		psql("Cannot reference a savepoint after it has been released.", "3B000")
	}
}

// GetSavepointName is getSavepointName.
func (s *Savepoint) GetSavepointName() string {
	s.check()
	if !s.named {
		psql("Cannot retrieve the name of an unnamed savepoint.", "42809")
	}
	return s.name
}

// GetSavepointId is getSavepointId.
func (s *Savepoint) GetSavepointId() int32 {
	s.check()
	if s.named {
		psql("Cannot retrieve the id of a named savepoint.", "42809")
	}
	return s.id
}

// pgName is the savepoint's name in SQL.
func (s *Savepoint) pgName() string {
	s.check()
	if s.named {
		return pgwire.EscapeIdentifier(s.name)
	}
	return "JDBC_SAVEPOINT_" + strconv.Itoa(int(s.id))
}

// SetSavepoint is setSavepoint(name).
func (c *Connection) SetSavepoint(name string) *Savepoint {
	s := &Savepoint{named: true, name: name}
	s.SetSelf(s)
	check(c.pc.SetSavepoint(c.ctx, s.pgName()))
	return s
}

// SetSavepointUnnamed is setSavepoint(): the driver numbers it.
func (c *Connection) SetSavepointUnnamed() *Savepoint {
	if c.pc.AutoCommit() {
		psql("Cannot establish a savepoint in auto-commit mode.", "25P01")
	}
	id, err := c.pc.NextSavepointID()
	check(err)
	s := &Savepoint{id: int32(id)}
	s.SetSelf(s)
	check(c.pc.SetSavepoint(c.ctx, s.pgName()))
	return s
}

// RollbackToSavepoint is rollback(Savepoint).
func (c *Connection) RollbackToSavepoint(s *Savepoint) {
	check(c.pc.RollbackToSavepoint(c.ctx, s.pgName()))
}

// ReleaseSavepoint is releaseSavepoint. The savepoint cannot be used
// afterwards.
func (c *Connection) ReleaseSavepoint(s *Savepoint) {
	check(c.pc.ReleaseSavepoint(c.ctx, s.pgName()))
	s.released = true
}

// Statement.RETURN_GENERATED_KEYS and NO_GENERATED_KEYS.
const (
	ReturnGeneratedKeys int32 = 1
	NoGeneratedKeys     int32 = 2
)

// PrepareStatement is prepareStatement(sql).
func (c *Connection) PrepareStatement(sql string) *PreparedStatement {
	return c.prepare(sql, nil)
}

// PrepareStatementKeys is prepareStatement(sql, autoGeneratedKeys).
func (c *Connection) PrepareStatementKeys(sql string, autoGeneratedKeys int32) *PreparedStatement {
	if autoGeneratedKeys == ReturnGeneratedKeys {
		return c.prepare(sql, []string{"*"})
	}
	return c.prepare(sql, nil)
}

// PrepareStatementColumns is prepareStatement(sql, columnNames).
func (c *Connection) PrepareStatementColumns(sql string, columns []string) *PreparedStatement {
	if len(columns) == 0 {
		return c.prepare(sql, nil)
	}
	return c.prepare(sql, columns)
}

// CreateStatement is createStatement.
func (c *Connection) CreateStatement() *Statement {
	s := &Statement{con: c, st: pgwire.NewStatement(c.pc), updateCount: -1}
	s.SetSelf(s)
	c.open.track(s)
	if c.onStatement != nil {
		c.onStatement(s)
	}
	return s
}

func requireNoEscapes(sql string) {
	if pgwire.HasJDBCEscape(sql) {
		throwJava(java.NewUnsupportedOperationException("rt/jdbc: JDBC escape syntax ({fn ...}, {d ...}, {call ...}) is not implemented: " + sql))
	}
}

func (c *Connection) prepare(sql string, returning []string) *PreparedStatement {
	if sql == java.NullString {
		throwJava(java.NewNullPointerException(java.NullString))
	}
	requireNoEscapes(sql)
	p := &PreparedStatement{}
	p.con = c
	p.updateCount = -1
	p.sql = sql
	p.st = pgwire.Prepare(c.pc, sql, returning)
	p.SetSelf(p)
	c.open.track(&p.Statement)
	if c.onStatement != nil {
		c.onStatement(&p.Statement)
	}
	return p
}
