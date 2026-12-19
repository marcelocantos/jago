// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package harness observes a scenario from outside whatever runs it. It
// starts a PostgreSQL in Docker, resets it before a scenario, and
// afterwards reads what the server saw (its statement log, per
// connection) and what the tables contain.
//
// The same harness observes both sides: the recorder driver
// (rt/jdbc/testdata/recorder/driver) uses it around a scenario run by
// real Spring, and the Go tests (through rt/jdbc/jdbctest) use it
// around the same scenario run through the packs. Everything it
// reports comes from the server, over a connection of its own, so
// neither implementation can influence it. It imports neither rt/jdbc
// nor rt/java: recording does not depend on the packs building.
package harness

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/marcelocantos/jago/internal/child"
)

const (
	// Label marks every container this harness starts.
	Label = "jago-jdbc"
	// OwnerLabel carries the pid of the process that started the
	// container, so a later start can tell it was abandoned.
	OwnerLabel = "jago-jdbc.owner-pid"
	// Image is the PostgreSQL the fixtures are recorded against.
	Image = "postgres:16"
	// Zone is the default time zone of the JVM that recorded the
	// fixtures. pgjdbc sends it as the session TimeZone, and
	// java.sql.Timestamp values are interpreted in it.
	Zone = "America/New_York"

	// AdminApp and PeerApp are the application names of the
	// harness's own connections. Their statements are not part of a
	// transcript.
	AdminApp = "jago-admin"
	PeerApp  = "jago-peer"

	user     = "jago"
	password = "jago-secret"
	database = "jago"
)

// Tables are dumped after every scenario, in this order.
var Tables = []string{"account", "entry", "deferred_ref", "typed", "audit", "person",
	"types", "owners", "pets", "visits", "gadget", "side.gadget", "side.only_here"}

// Postgres is one running PostgreSQL container.
type Postgres struct {
	Container string
	Host      string
	Port      int
	User      string
	Password  string
	Database  string

	admin   *pgconn.PgConn
	logFile string
	offset  int64
	nonce   int
	mark    string
}

// TestdataDir is rt/jdbc/testdata, found from this source file.
func TestdataDir() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		panic("jdbctest: cannot locate its own source file")
	}
	return filepath.Join(filepath.Dir(filepath.Dir(filepath.Dir(file))), "testdata")
}

// StartPostgres runs a fresh PostgreSQL container with statement logging on and
// applies the schema. The caller must call Close.
// ExtraLabels are further labels for the containers StartPostgres
// starts: another pack that borrows this harness marks its own.
var ExtraLabels []string

func StartPostgres(ctx context.Context) (*Postgres, error) {
	if _, err := exec.LookPath("docker"); err != nil {
		return nil, fmt.Errorf("jdbctest: docker is required: %w", err)
	}
	// A run killed before Close (a test timeout, a cancelled job) leaves
	// its container running; --rm only acts when the container stops.
	// Every container carries its owner's pid, and each start removes
	// the containers whose owner has gone.
	sweepStale(ctx)
	run := []string{"run", "-d", "--rm", "--label", Label, "--label", OwnerLabel + "=" + strconv.Itoa(os.Getpid())}
	for _, l := range ExtraLabels {
		run = append(run, "--label", l)
	}
	out, err := child.CommandContext(ctx, "docker", append(run,
		"-e", "POSTGRES_USER="+user, "-e", "POSTGRES_PASSWORD="+password, "-e", "POSTGRES_DB="+database,
		"-p", "127.0.0.1::5432",
		Image,
		"-c", "logging_collector=on", "-c", "log_destination=jsonlog",
		"-c", "log_directory=log", "-c", "log_filename=pg.log",
		"-c", "log_rotation_age=0", "-c", "log_rotation_size=0",
		"-c", "log_statement=all", "-c", "log_min_error_statement=panic",
		"-c", "max_connections=50",
	)...).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("jdbctest: docker run: %v: %s", err, out)
	}
	p := &Postgres{Container: strings.TrimSpace(string(out)), Host: "127.0.0.1", User: user, Password: password, Database: database}
	fail := func(err error) (*Postgres, error) {
		p.Close()
		return nil, err
	}
	out, err = child.CommandContext(ctx, "docker", "port", p.Container, "5432/tcp").CombinedOutput()
	if err != nil {
		return fail(fmt.Errorf("jdbctest: docker port: %v: %s", err, out))
	}
	line := strings.TrimSpace(strings.Split(string(out), "\n")[0])
	p.Port, err = strconv.Atoi(line[strings.LastIndex(line, ":")+1:])
	if err != nil {
		return fail(fmt.Errorf("jdbctest: docker port printed %q", line))
	}

	// The image starts the server once to initialise the database and
	// again for real, so a first successful connection may be cut.
	deadline := time.Now().Add(90 * time.Second)
	schema, err := os.ReadFile(filepath.Join(TestdataDir(), "schema.sql"))
	if err != nil {
		return fail(err)
	}
	for {
		err = p.connectAdmin(ctx)
		if err == nil {
			_, err = p.admin.Exec(ctx, "SELECT 1 FROM pg_stat_file(pg_current_logfile('jsonlog'))").ReadAll()
		}
		if err == nil {
			// The init-time server listens on a socket only, so a TCP
			// connection means the real server.
			_, err = p.admin.Exec(ctx, string(schema)).ReadAll()
			if err != nil {
				return fail(fmt.Errorf("jdbctest: schema.sql: %w", err))
			}
			break
		}
		if time.Now().After(deadline) {
			return fail(fmt.Errorf("jdbctest: PostgreSQL did not become ready: %w", err))
		}
		select {
		case <-ctx.Done():
			return fail(ctx.Err())
		case <-time.After(300 * time.Millisecond):
		}
	}
	rows, err := p.admin.Exec(ctx, "SELECT pg_current_logfile('jsonlog')").ReadAll()
	if err != nil {
		return fail(err)
	}
	p.logFile = string(rows[0].Rows[0][0])
	return p, nil
}

func (p *Postgres) connectAdmin(ctx context.Context) error {
	if p.admin != nil {
		p.admin.Close(ctx)
		p.admin = nil
	}
	conn, err := p.Connect(ctx, AdminApp)
	if err != nil {
		return err
	}
	p.admin = conn
	return nil
}

// Connect opens a plain connection with the given application name.
func (p *Postgres) Connect(ctx context.Context, app string) (*pgconn.PgConn, error) {
	cfg, err := pgconn.ParseConfig(fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable&application_name=%s",
		p.User, p.Password, p.Host, p.Port, p.Database, app))
	if err != nil {
		return nil, err
	}
	cfg.ConnectTimeout = 5 * time.Second
	return pgconn.ConnectConfig(ctx, cfg)
}

// JDBCURL is the URL a Spring service would be configured with.
func (p *Postgres) JDBCURL() string {
	return fmt.Sprintf("jdbc:postgresql://%s:%d/%s", p.Host, p.Port, p.Database)
}

// Close removes the container.
func (p *Postgres) Close() {
	if p.admin != nil {
		p.admin.Close(context.Background())
		p.admin = nil
	}
	if p.Container != "" {
		child.Command("docker", "rm", "-f", "-v", p.Container).Run()
		p.Container = ""
	}
}

// Reset restores the seed rows. Called before each scenario.
func (p *Postgres) Reset(ctx context.Context) error {
	seed, err := os.ReadFile(filepath.Join(TestdataDir(), "seed.sql"))
	if err != nil {
		return err
	}
	if _, err := p.admin.Exec(ctx, string(seed)).ReadAll(); err != nil {
		return fmt.Errorf("jdbctest: seed.sql: %w", err)
	}
	return nil
}

// Begin marks the start of a scenario in the server log.
func (p *Postgres) Begin(ctx context.Context) error {
	p.nonce++
	p.mark = fmt.Sprintf("jago-mark-%d-%d", os.Getpid(), p.nonce)
	_, err := p.admin.Exec(ctx, "SELECT '"+p.mark+"-begin'").ReadAll()
	return err
}

// End marks the end of the scenario and returns what the server logged
// between the marks, from every connection but the harness's own.
func (p *Postgres) End(ctx context.Context) (*Transcript, error) {
	if _, err := p.admin.Exec(ctx, "SELECT '"+p.mark+"-end'").ReadAll(); err != nil {
		return nil, err
	}
	beginMark, endMark := "statement: SELECT '"+p.mark+"-begin'", "statement: SELECT '"+p.mark+"-end'"
	deadline := time.Now().Add(20 * time.Second)
	var pending []byte
	var lines []logLine
	began := false
	for {
		chunk, err := p.readLog(ctx)
		if err != nil {
			return nil, err
		}
		pending = append(pending, chunk...)
		for {
			nl := strings.IndexByte(string(pending), '\n')
			if nl < 0 {
				break
			}
			raw := pending[:nl]
			pending = pending[nl+1:]
			var l logLine
			if err := json.Unmarshal(raw, &l); err != nil {
				return nil, fmt.Errorf("jdbctest: server log line %q: %w", raw, err)
			}
			switch {
			case l.Message == beginMark:
				began = true
			case l.Message == endMark:
				if !began {
					return nil, errors.New("jdbctest: end mark without begin mark in the server log")
				}
				return buildTranscript(lines), nil
			case began:
				lines = append(lines, l)
			}
		}
		if time.Now().After(deadline) {
			return nil, errors.New("jdbctest: the end mark did not reach the server log")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// readLog returns the bytes appended to the server log since the last
// call.
func (p *Postgres) readLog(ctx context.Context) ([]byte, error) {
	res := p.admin.ExecParams(ctx,
		"SELECT encode(pg_read_binary_file($1, $2::bigint, (pg_stat_file($1)).size - $2::bigint), 'hex')",
		[][]byte{[]byte(p.logFile), []byte(strconv.FormatInt(p.offset, 10))}, nil, nil, nil).Read()
	if res.Err != nil {
		return nil, fmt.Errorf("jdbctest: reading the server log: %w", res.Err)
	}
	data, err := hex.DecodeString(string(res.Rows[0][0]))
	if err != nil {
		return nil, err
	}
	// Keep whole lines only; a partial last line is read again.
	if nl := strings.LastIndexByte(string(data), '\n'); nl >= 0 {
		data = data[:nl+1]
	} else {
		data = nil
	}
	p.offset += int64(len(data))
	return data, nil
}

// Dump returns every row of every table as the server renders it
// (row_to_json), in primary-key order.
func (p *Postgres) Dump(ctx context.Context) (map[string][]string, error) {
	out := map[string][]string{}
	for _, table := range Tables {
		res, err := p.admin.Exec(ctx, "SELECT row_to_json(t)::text FROM "+table+" t ORDER BY id").ReadAll()
		if err != nil {
			return nil, fmt.Errorf("jdbctest: dump %s: %w", table, err)
		}
		rows := []string{}
		for _, r := range res[0].Rows {
			rows = append(rows, string(r[0]))
		}
		out[table] = rows
	}
	return out, nil
}

// Peer is a second connection in auto-commit, for observing what other
// sessions see while a scenario is in a transaction.
type Peer struct {
	conn *pgconn.PgConn
}

// NewPeer opens a peer connection.
func (p *Postgres) NewPeer(ctx context.Context) (*Peer, error) {
	conn, err := p.Connect(ctx, PeerApp)
	if err != nil {
		return nil, err
	}
	return &Peer{conn: conn}, nil
}

// Query returns the first column of every row, as text.
func (p *Peer) Query(ctx context.Context, sql string) ([]string, error) {
	res, err := p.conn.Exec(ctx, sql).ReadAll()
	if err != nil {
		return nil, err
	}
	rows := []string{}
	for _, r := range res[len(res)-1].Rows {
		rows = append(rows, string(r[0]))
	}
	return rows, nil
}

// Close closes the peer connection.
func (p *Peer) Close() { p.conn.Close(context.Background()) }

// sweepStale removes containers this harness started whose owning
// process no longer exists. Containers without an owner label (started
// by an older harness) are left alone, as are those whose owner lives.
func sweepStale(ctx context.Context) {
	out, err := child.CommandContext(ctx, "docker", "ps", "-a", "--filter", "label="+Label,
		"--format", `{{.ID}} {{.Label "`+OwnerLabel+`"}}`).Output()
	if err != nil {
		return
	}
	var dead []string
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		if pid, err := strconv.Atoi(f[1]); err == nil && !processAlive(pid) {
			dead = append(dead, f[0])
		}
	}
	if len(dead) > 0 {
		child.CommandContext(ctx, "docker", append([]string{"rm", "-f", "-v"}, dead...)...).Run()
	}
}

func processAlive(pid int) bool {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = proc.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}
