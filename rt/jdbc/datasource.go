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
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/marcelocantos/jago/rt/java"
	"github.com/marcelocantos/jago/rt/jdbc/internal/pgwire"
)

// Properties is the configuration the data source reads: Spring's
// Environment.getProperty. rt/config's Environment is one.
type Properties interface {
	Get(key string) (string, bool)
}

// subProperties is the optional relaxed-binding view of a prefix
// (rt/config's Environment.Sub). With it, the data source sees every
// key under spring.datasource and refuses those it does not implement;
// without it, it probes the keys it knows in kebab-case and camelCase.
type subProperties interface {
	Sub(prefix string) map[string]string
}

// DefaultZone is the JVM default time zone of the service: pgjdbc
// sends it as the session TimeZone and java.sql.Timestamp, Date and
// Time are interpreted in it.
var DefaultZone = time.Local

// zoneName is TimeZone.getDefault().getID() for a Go location.
func zoneName(loc *time.Location) string {
	if name := loc.String(); name != "Local" {
		return name
	}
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

// Keys under spring.datasource (canonical kebab-case) that are
// accepted and have no effect a service or the database can observe:
// pool housekeeping the Go pool does differently.
var noEffectKeys = map[string]bool{
	"name": true, "generate-unique-name": true,
	"hikari.minimum-idle": true, "hikari.idle-timeout": true, "hikari.max-lifetime": true,
	"hikari.keepalive-time": true, "hikari.leak-detection-threshold": true,
	"hikari.initialization-fail-timeout": true, "hikari.connection-test-query": true,
	"hikari.isolate-internal-queries": true, "hikari.login-timeout": true,
}

// Keys this pack knows of and does not implement.
var unsupportedKeys = []string{
	"jndi-name", "embedded-database-connection", "xa.data-source-class-name",
	"hikari.catalog", "hikari.data-source-class-name", "hikari.data-source-j-n-d-i", "hikari.metric-registry",
	"hikari.metrics-tracker-factory", "hikari.health-check-registry", "hikari.exception-override-class-name",
	"hikari.exception-override", "hikari.scheduled-executor", "hikari.thread-factory", "hikari.credentials-provider-class-name",
	"dbcp2.url", "tomcat.url", "oracleucp.url",
}

var knownKeys = []string{
	"url", "username", "password", "driver-class-name", "type",
	"hikari.jdbc-url", "hikari.username", "hikari.password", "hikari.driver-class-name",
	"hikari.maximum-pool-size", "hikari.connection-timeout", "hikari.validation-timeout", "hikari.pool-name",
	"hikari.auto-commit", "hikari.read-only", "hikari.transaction-isolation", "hikari.connection-init-sql",
	"hikari.schema", "hikari.register-mbeans", "hikari.allow-pool-suspension",
}

func camel(kebab string) string {
	parts := strings.Split(kebab, "-")
	for i := 1; i < len(parts); i++ {
		if parts[i] != "" {
			parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
		}
	}
	return strings.Join(parts, "")
}

// settings collects spring.datasource.* as canonical kebab-case keys.
func settings(env Properties) (map[string]string, error) {
	out := map[string]string{}
	if sub, ok := env.(subProperties); ok {
		for k, v := range sub.Sub("spring.datasource") {
			out[k] = v
		}
		return out, nil
	}
	probe := func(key string) {
		for _, form := range []string{key, camel(key)} {
			if v, ok := env.Get("spring.datasource." + form); ok {
				out[key] = v
				return
			}
		}
	}
	for _, k := range knownKeys {
		probe(k)
	}
	for k := range noEffectKeys {
		probe(k)
	}
	for _, k := range unsupportedKeys {
		probe(k)
	}
	return out, nil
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
	s, err := settings(args.Env)
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(s))
	for k := range s {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	known := map[string]bool{}
	for _, k := range knownKeys {
		known[k] = true
	}
	props := map[string]string{} // hikari.data-source-properties.*
	for _, k := range keys {
		switch {
		case known[k], noEffectKeys[k]:
		case strings.HasPrefix(k, "hikari.data-source-properties."):
			props[strings.TrimPrefix(k, "hikari.data-source-properties.")] = s[k]
		default:
			return nil, fmt.Errorf("rt/jdbc: configuration key spring.datasource.%s is not supported", k)
		}
	}
	get := func(keys ...string) (string, bool) {
		for _, k := range keys {
			if v, ok := s[k]; ok {
				return v, true
			}
		}
		return "", false
	}

	rawURL, ok := get("hikari.jdbc-url", "url")
	if !ok || rawURL == "" {
		return nil, fmt.Errorf("rt/jdbc: spring.datasource.url is not set (an embedded database is not supported)")
	}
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
		zone = DefaultZone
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

	cfg := &pgwire.PoolConfig{
		Conn: &pgwire.ConnConfig{Host: u.Host, Port: u.Port, Database: database, User: opts.User, Password: opts.Password,
			SSLMode: opts.SSLMode, SSLRootCert: opts.SSLRootCert, SSLCert: opts.SSLCert, SSLKey: opts.SSLKey,
			Startup: startup, ConnectTimeout: opts.ConnectTimeout},
		MaxSize:           10,
		ConnectionTimeout: 30 * time.Second,
		ValidationTimeout: 5 * time.Second,
		AutoCommit:        true,
	}
	intKey := func(key string, min int64) (int64, bool, error) {
		v, ok := get(key)
		if !ok {
			return 0, false, nil
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return 0, false, fmt.Errorf("rt/jdbc: spring.datasource.%s=%s is not a number", key, v)
		}
		if n < min {
			return 0, false, fmt.Errorf("rt/jdbc: spring.datasource.%s cannot be less than %d", key, min)
		}
		return n, true, nil
	}
	boolKey := func(key string, def bool) (bool, error) {
		v, ok := get(key)
		if !ok {
			return def, nil
		}
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "true", "on", "yes", "1":
			return true, nil
		case "false", "off", "no", "0":
			return false, nil
		}
		return false, fmt.Errorf("rt/jdbc: spring.datasource.%s=%s is not a boolean", key, v)
	}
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
	if n, ok, err := intKey("hikari.validation-timeout", 250); err != nil {
		return nil, err
	} else if ok {
		cfg.ValidationTimeout = time.Duration(n) * time.Millisecond
	}
	if cfg.AutoCommit, err = boolKey("hikari.auto-commit", true); err != nil {
		return nil, err
	}
	if cfg.ReadOnly, err = boolKey("hikari.read-only", false); err != nil {
		return nil, err
	}
	for _, off := range []string{"hikari.register-mbeans", "hikari.allow-pool-suspension"} {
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
	cfg.InitSQL, _ = get("hikari.connection-init-sql")
	if schema, ok := get("hikari.schema"); ok && schema != "" {
		// pgjdbc's setSchema.
		init := "SET SESSION search_path TO '" + pgwire.EscapeLiteral(schema) + "'"
		if cfg.InitSQL != "" {
			init += "; " + cfg.InitSQL
		}
		cfg.InitSQL = init
	}
	cfg.Name, ok = get("hikari.pool-name")
	if !ok || cfg.Name == "" {
		cfg.Name = "HikariPool-" + strconv.Itoa(int(poolSeq.Add(1)))
	}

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
	pc, err := ds.pool.Get(th.Context())
	if err != nil {
		throwSQL(err)
	}
	c := &Connection{ds: ds, pc: pc, ctx: th.Context()}
	c.SetSelf(c)
	return c
}

// Connection is a java.sql.Connection borrowed from the pool.
type Connection struct {
	java.Object
	ds  *DataSource
	pc  *pgwire.PooledConn
	ctx context.Context
}

var connectionClass = java.JDKClass("com.zaxxer.hikari.pool.HikariProxyConnection")

func (c *Connection) Class_() *java.Class { return connectionClass }

func check(err *pgwire.SQLError) {
	if err != nil {
		throwSQL(err)
	}
}

// Close is Connection.close: back to the pool.
func (c *Connection) Close() { check(c.pc.Close(c.ctx)) }

// IsClosed is isClosed.
func (c *Connection) IsClosed() bool { return c.pc.IsClosed() }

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

// Savepoint is a java.sql.Savepoint.
type Savepoint struct {
	java.Object
	name string
}

// GetSavepointName is getSavepointName.
func (s *Savepoint) GetSavepointName() string { return s.name }

// SetSavepoint is setSavepoint(name).
func (c *Connection) SetSavepoint(name string) *Savepoint {
	check(c.pc.SetSavepoint(c.ctx, name))
	s := &Savepoint{name: name}
	s.SetSelf(s)
	return s
}

// RollbackToSavepoint is rollback(Savepoint).
func (c *Connection) RollbackToSavepoint(s *Savepoint) {
	check(c.pc.RollbackToSavepoint(c.ctx, s.name))
}

// ReleaseSavepoint is releaseSavepoint.
func (c *Connection) ReleaseSavepoint(s *Savepoint) { check(c.pc.ReleaseSavepoint(c.ctx, s.name)) }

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
	s := &Statement{con: c, st: pgwire.NewStatement(c.pc)}
	s.SetSelf(s)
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
	p.sql = sql
	p.st = pgwire.Prepare(c.pc, sql, returning)
	p.SetSelf(p)
	return p
}
