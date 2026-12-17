// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package runner records a suite against one stand: for every case it
// gives the implementation a fresh database, fresh stubs and a clean
// broker position, drives the steps, and writes what every channel saw.
package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/marcelocantos/jago/oracle/internal/deps"
	"github.com/marcelocantos/jago/oracle/internal/kafkarec"
	"github.com/marcelocantos/jago/oracle/internal/model"
	"github.com/marcelocantos/jago/oracle/internal/pgcat"
	"github.com/marcelocantos/jago/oracle/internal/pgwire"
	"github.com/marcelocantos/jago/oracle/internal/stub"
	"github.com/marcelocantos/jago/oracle/internal/suite"
	"github.com/marcelocantos/jago/oracle/internal/temporal"
)

// Tool names the oracle in the files it writes.
var Tool = "jago-oracle"

// Args configures a recording run.
type Args struct {
	Suite *suite.Suite
	Stand *suite.Stand
	Out   string
	// Cases limits the run to these case names; empty runs all.
	Cases []string
	// CheckExpect applies the suite's expect clauses (reference and
	// control runs). Replays do not.
	CheckExpect bool
	// Reference supplies complete cases against which a monotonic
	// transaction difference can stop a replay early.
	Reference map[string]*model.Case
	Log       io.Writer
}

// env is what a run shares across cases.
type env struct {
	args    *Args
	runID   string
	pg      *pgServer
	kafka   *kafkarec.Broker
	kfwd    *deps.Forwarder
	kc      *deps.Container
	logf    func(format string, a ...any)
	caseIdx int
}

// Record runs the suite and writes the recording to args.Out.
func Record(ctx context.Context, args *Args) (*model.Manifest, error) {
	s := args.Suite
	logw := args.Log
	if logw == nil {
		logw = io.Discard
	}
	e := &env{
		args:  args,
		runID: fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano()),
		logf: func(format string, a ...any) {
			fmt.Fprintf(logw, "jago-oracle: "+format+"\n", a...)
		},
	}
	if ids, err := deps.Orphans(ctx); err != nil {
		e.logf("sweeping leftover containers: %v", err)
	} else if len(ids) > 0 {
		if err := deps.Remove(ctx, ids); err != nil {
			e.logf("removing leftover containers: %v", err)
		}
	}
	for _, sub := range []string{"cases", "logs"} {
		if err := os.RemoveAll(filepath.Join(args.Out, sub)); err != nil {
			return nil, err
		}
	}
	os.Remove(filepath.Join(args.Out, "manifest.json"))
	if err := os.MkdirAll(filepath.Join(args.Out, "cases"), 0o755); err != nil {
		return nil, err
	}
	defer func() {
		// Keep the dependencies' own logs with the recording: a crash
		// must be explainable after the containers are gone. Diagnostics
		// have their own short budget even if startup already expired.
		logCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if e.pg != nil && e.pg.c != nil {
			os.MkdirAll(filepath.Join(args.Out, "logs"), 0o755)
			os.WriteFile(filepath.Join(args.Out, "logs", "postgres.log"), []byte(e.pg.c.LogsTail(logCtx, 0)+"\n"), 0o644)
		}
		if e.kc != nil {
			os.MkdirAll(filepath.Join(args.Out, "logs"), 0o755)
			os.WriteFile(filepath.Join(args.Out, "logs", "broker.log"), []byte(e.kc.LogsTail(logCtx, 0)+"\n"), 0o644)
		}
		if err := deps.RemoveRun(e.runID); err != nil {
			e.logf("removing containers of run %s: %v", e.runID, err)
		}
	}()
	defer func() {
		if e.kafka != nil {
			e.kafka.Close()
		}
		if e.kfwd != nil {
			e.kfwd.Close()
		}
	}()

	if s.Postgres != nil {
		e.logf("starting %s", s.Postgres.Image)
		pg, err := startPostgres(ctx, e.runID, s.Postgres, s)
		e.pg = pg
		if err != nil {
			return nil, fmt.Errorf("postgres: %w", err)
		}
	}
	if s.Kafka != nil {
		if err := e.startKafka(ctx); err != nil {
			return nil, fmt.Errorf("kafka: %w", err)
		}
	}

	m := &model.Manifest{Tool: Tool, Suite: s.Name, Stand: args.Stand.Name, Created: time.Now().UTC().Format(time.RFC3339)}
	recs := map[string]*model.Case{}
	want := map[string]bool{}
	for _, c := range args.Cases {
		want[c] = true
	}
	filter := len(want) > 0
	for _, c := range s.Cases {
		if filter && !want[c.Name] {
			continue
		}
		delete(want, c.Name)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		e.caseIdx++
		start := time.Now()
		rec := e.runCase(ctx, c)
		status := "ok"
		if rec.Error != "" {
			status = "ERROR: " + firstLine(rec.Error)
		} else if rec.TxStopStep != nil {
			status = "FAIL: extra transaction start"
		}
		e.logf("%-32s %5.1fs %s", c.Name, time.Since(start).Seconds(), status)
		if err := model.WriteJSON(model.CasePath(args.Out, c.Name), rec); err != nil {
			return nil, err
		}
		recs[c.Name] = rec
		m.Cases = append(m.Cases, c.Name)
	}
	if len(want) > 0 {
		return nil, fmt.Errorf("unknown cases: %s", strings.Join(sortedKeys(want), ", "))
	}
	if err := model.WriteJSON(filepath.Join(args.Out, "manifest.json"), m); err != nil {
		return nil, err
	}
	summary, exErr := ledgerExerciseProblem(s.Name, !filter, args.CheckExpect, recs)
	if summary != "" {
		e.logf("exercise: %s", summary)
	}
	if exErr != nil {
		return nil, exErr
	}
	return m, nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func (e *env) startKafka(ctx context.Context) (err error) {
	k := e.args.Suite.Kafka
	limit := time.Duration(e.args.Suite.Timeouts.BrokerStart)
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	defer func() {
		if err != nil && ctx.Err() != nil {
			err = fmt.Errorf("broker startup (timeouts.brokerStart %s): %w", limit, ctx.Err())
		}
	}()
	image := k.Image
	if image == "" {
		image = "docker.redpanda.com/redpandadata/redpanda:v24.3.6"
	}
	// The broker advertises the forwarder's address, so every client
	// (the application's and ours) goes through it and the oracle can
	// make the broker unavailable.
	fwd, err := deps.Forward("127.0.0.1:0", "127.0.0.1:1")
	if err != nil {
		return err
	}
	e.kfwd = fwd
	e.logf("starting %s", image)
	c, err := deps.Run(ctx, &deps.RunArgs{
		RunID: e.runID,
		Image: image,
		Ports: []string{"9092/tcp"},
		Cmd: []string{"redpanda", "start", "--mode", "dev-container", "--smp", "1", "--memory", "1G",
			"--overprovisioned", "--node-id", "0", "--check=false",
			"--kafka-addr", "PLAINTEXT://0.0.0.0:9092",
			"--advertise-kafka-addr", "PLAINTEXT://" + fwd.Addr()},
	})
	if err != nil {
		return err
	}
	e.kc = c
	hp, err := c.HostPort(ctx, "9092/tcp")
	if err != nil {
		return err
	}
	fwd.SetTarget(hp)
	b, err := kafkarec.Connect(fwd.Addr())
	if err != nil {
		return err
	}
	e.kafka = b
	if err := b.Ping(ctx); err != nil {
		return fmt.Errorf("the broker did not answer: %w", err)
	}
	for _, t := range k.Topics {
		if err := b.CreateTopic(ctx, t.Name, t.Partitions); err != nil {
			return err
		}
	}
	return nil
}

// caseRun is the state of one case.
type caseRun struct {
	e       *env
	c       *suite.Case
	rec     *model.Case
	proxy   *pgwire.Proxy
	direct  *direct
	stubs   map[string]*stub.Server
	calls   *stub.Recorder
	drv     *driver
	step    atomic.Int64
	mu      sync.Mutex
	peers   []model.PeerObservation
	induced []model.Induced
	// firstSeq is the first statement of the first step; earlier ones ran
	// while the service started.
	firstSeq int
	// kStart is the broker's end offsets when the case started.
	kStart kafkarec.Offsets
	// temporal is this case's dev server, nil when the suite has none.
	temporal *temporal.Server
	// hung is set when a request of the case timed out on a replay: the
	// rest of the case is not sent, and the service is stopped without
	// waiting for its work.
	hung *atomic.Bool
}

func (e *env) runCase(ctx context.Context, c *suite.Case) *model.Case {
	s := e.args.Suite
	r := &caseRun{e: e, c: c, stubs: map[string]*stub.Server{}, hung: &atomic.Bool{}}
	r.rec = &model.Case{
		Case: c.Name, Operation: c.Operation, SQLMode: s.SQLModeFor(c), Stand: e.args.Stand.Name,
		HTTP: []model.Exchange{}, SQL: []model.Statement{}, Tx: []model.Tx{}, Messages: []model.Message{},
		Outbound: []model.OutboundCall{}, State: map[string]*model.Table{}, Peer: []model.PeerObservation{},
	}
	r.step.Store(-1)
	if err := r.run(ctx); err != nil {
		r.rec.Error = err.Error()
	}
	return r.rec
}

func (r *caseRun) run(ctx context.Context) (err error) {
	e, s, c := r.e, r.e.args.Suite, r.c
	vars := map[string]string{
		"STAND_DIR": e.args.Stand.FileDir,
		"SUITE_DIR": s.Dir,
		"CASE":      c.Name,
	}
	res, err := deps.ReservePort()
	if err != nil {
		return err
	}
	defer res.Release()
	port := res.Port
	vars["HTTP_PORT"] = strconv.Itoa(port)
	vars["HTTP_ADDR"] = fmt.Sprintf("127.0.0.1:%d", port)
	vars["HTTP_BASE"] = fmt.Sprintf("http://127.0.0.1:%d", port)

	if e.pg != nil {
		dbName := fmt.Sprintf("case_%03d", e.caseIdx)
		if err := e.pg.createCaseDB(ctx, dbName, c.Setup); err != nil {
			return fmt.Errorf("database: %w", err)
		}
		conn, err := e.pg.waitAccepting(ctx, dbName)
		if err != nil {
			return fmt.Errorf("database: %w", err)
		}
		catConn, err := e.pg.waitAccepting(ctx, dbName)
		if err != nil {
			conn.Close(ctx)
			return fmt.Errorf("database: %w", err)
		}
		r.direct = &direct{conn: conn, desc: map[string][]uint32{}, catConn: catConn, cat: pgcat.New(catConn)}
		defer r.direct.close()
		r.proxy, err = pgwire.Listen("127.0.0.1:0", e.pg.addr)
		if err != nil {
			return err
		}
		r.proxy.HoldLimit = time.Duration(s.Timeouts.HoldLimit)
		defer r.proxy.Close()
		pp := r.proxy.Addr().Port
		pg := s.Postgres
		vars["DB_HOST"] = "127.0.0.1"
		vars["DB_PORT"] = strconv.Itoa(pp)
		vars["DB_NAME"] = dbName
		vars["DB_USER"] = pg.User
		vars["DB_PASSWORD"] = pg.Password
		vars["JDBC_URL"] = fmt.Sprintf("jdbc:postgresql://127.0.0.1:%d/%s", pp, dbName)
		vars["DB_URL"] = fmt.Sprintf("postgres://%s:%s@127.0.0.1:%d/%s?sslmode=disable", pg.User, pg.Password, pp, dbName)
	}

	r.calls = &stub.Recorder{Step: func() int { return int(r.step.Load()) }}
	for _, name := range sortedKeys(s.Stubs) {
		def := s.Stubs[name]
		routes, down := def.Routes, def.Down
		if o, ok := c.Stubs[name]; ok {
			if o.Routes != nil {
				routes = o.Routes
			}
			down = o.Down
		}
		st, err := stub.Start(&stub.StartArgs{Name: name, Routes: routes, Down: down, Recorder: r.calls})
		if err != nil {
			return err
		}
		defer st.Close()
		r.stubs[name] = st
		vars[suite.StubVar(name)] = st.URL()
	}

	if s.Temporal != nil {
		if s.Temporal.Image != "" && s.Temporal.Image != temporal.Image() {
			return fmt.Errorf("temporal image %s: the oracle uses %s (server %s)", s.Temporal.Image, temporal.Image(), temporal.ServerVersion())
		}
		limit := time.Duration(s.Timeouts.TemporalStart)
		tctx, cancel := context.WithTimeout(ctx, limit)
		srv, err := temporal.Start(tctx, e.runID, s.Temporal.Namespace)
		timedOut := tctx.Err() != nil
		cancel()
		if err != nil {
			if timedOut {
				return fmt.Errorf("temporal startup (timeouts.temporalStart %s): %w", limit, err)
			}
			return fmt.Errorf("temporal: %w", err)
		}
		r.temporal = srv
		r.rec.Temporal = true
		defer srv.Stop()
		vars["TEMPORAL_TARGET"] = srv.Target
		vars["TEMPORAL_NAMESPACE"] = srv.Namespace
		e.logf("temporal %s at %s", temporal.ServerVersion(), srv.Target)
	}

	var kStart kafkarec.Offsets
	if e.kafka != nil {
		vars["KAFKA_BOOTSTRAP"] = e.kfwd.Addr()
		kStart, err = e.kafka.Ends(ctx)
		if err != nil {
			return fmt.Errorf("kafka offsets: %w", err)
		}
		r.kStart = kStart
	}

	logPath := filepath.Join(e.args.Out, "logs", c.Name+".log")
	r.rec.Log = filepath.Join("logs", c.Name+".log")
	r.rec.Clock = &model.Clock{}
	var dbClock []clockSample
	if r.direct != nil {
		dbClock = append(dbClock, r.direct.clockSamples(ctx, clockSamplesEach)...)
	}
	if len(e.args.Stand.Identity) > 0 {
		id, ierr := readIdentity(ctx, e.args.Stand, vars)
		if ierr != nil {
			return ierr
		}
		defer func() {
			// The identity is read again once the service has stopped, so a
			// build replaced during the case is not attributed to either.
			if err != nil {
				return
			}
			after, aerr := readIdentity(ctx, e.args.Stand, vars)
			switch {
			case aerr != nil:
				err = fmt.Errorf("after the case: %w", aerr)
			case after != id:
				err = fmt.Errorf("the implementation's build identity changed during the case (%s before, %s after)", id, after)
			default:
				r.rec.CandidateIdentity = id
			}
		}()
	}
	var extras []*proc
	stopExtras := func() {
		for _, extra := range extras {
			extra.stop(time.Duration(e.args.Stand.Stop.Timeout))
		}
	}
	defer stopExtras()
	for i, a := range e.args.Stand.Alongside {
		extraPath := filepath.Join(e.args.Out, "logs", fmt.Sprintf("%s.alongside-%d.log", c.Name, i))
		extra, err := startAlongside(e.args.Stand, a, vars, extraPath)
		if err != nil {
			return err
		}
		extras = append(extras, extra)
		if a.ReadyLog != "" {
			timeout := time.Duration(a.ReadyTimeout)
			if timeout == 0 {
				timeout = 60 * time.Second
			}
			if err := waitLog(ctx, extra, a.ReadyLog, timeout); err != nil {
				return err
			}
		}
	}

	r.rec.Started = stamp(time.Now())
	p, err := startProc(e.args.Stand, vars, logPath)
	if err != nil {
		return err
	}
	stopped := false
	killed := false
	stopProc := func() {
		if !stopped {
			stopped = true
			killed = p.stop(time.Duration(e.args.Stand.Stop.Timeout))
		}
	}
	defer stopProc()
	if err := p.waitReady(ctx, e.args.Stand, vars["HTTP_BASE"]); err != nil {
		return err
	}
	// The port was reserved against other oracle runs, not against every
	// process on the machine: check the answer comes from ours.
	if owned, known, owners := deps.ListenerOwned(port, p.cmd.Pgid()); known && !owned {
		return fmt.Errorf("port %d answers, but its listener (pid %v) is not the implementation's process", port, owners)
	} else if !known {
		r.rec.Notes = append(r.rec.Notes, "the listener of the HTTP port could not be checked (no lsof)")
	} else {
		// The process answering runs on this machine, in the process group
		// the oracle started: it reads the same kernel clock.
		r.rec.Clock.Service = fmt.Sprintf("host: listener pid %v is in the implementation's process group", owners)
	}
	if err := checkLoopback(p.cmd.Process.Pid); err != nil {
		return err
	}
	var watch *offsetWatch
	if e.kafka != nil {
		watch = startOffsetWatch(ctx, e.kafka)
		defer watch.stop()
	}
	r.drv = newDriver(vars["HTTP_BASE"], s.Defaults, time.Duration(s.RequestTimeout))
	defer r.drv.close()

	firstSeq := r.seq()
	var stepErr error
	for i, st := range c.Steps {
		info := model.StepInfo{Index: i, SeqStart: r.seq(), Start: stamp(time.Now())}
		r.step.Store(int64(i))
		stepCtx := ctx
		finish := func() bool { return false }
		if st.Request != nil || st.Group != nil {
			stepCtx, finish = r.watchTxStarts(ctx, info)
		}
		switch {
		case st.Request != nil:
			info.Kind, info.Name = "request", st.Request.Name
			stepErr = r.request(stepCtx, st.Request, i, "", nil)
		case st.Group != nil:
			info.Kind, info.Name, info.Parallel = "group", st.Group.Name, st.Group.Schedule.Parallel
			stepErr = r.group(stepCtx, st.Group, i)
		case st.Peer != nil && r.hung.Load():
			info.Kind, info.Name = "peer", st.Peer.Name
			r.mu.Lock()
			r.peers = append(r.peers, model.PeerObservation{Step: i, Name: st.Peer.Name, At: "now", SQL: st.Peer.SQL, Rows: [][]string{},
				Error: "not run: an earlier request of this case timed out (requestTimeout)"})
			r.mu.Unlock()
		case st.Peer != nil:
			info.Kind, info.Name = "peer", st.Peer.Name
			r.observe(ctx, i, st.Peer, "")
		case st.Pause != 0:
			info.Kind = "pause"
			if !r.hung.Load() {
				waitContext(ctx, time.Duration(st.Pause))
			}
		}
		r.rec.Steps = append(r.rec.Steps, info)
		if finish() {
			r.rec.TxStopStep = &i
			break
		}
		if stepErr != nil {
			break
		}
		if p.exited() {
			stepErr = fmt.Errorf("the implementation exited during step %d (%v); log: %s", i, p.waitErr, logPath)
			break
		}
		if r.temporal != nil && stepErr == nil && !r.hung.Load() {
			if werr := r.readWorkflows(ctx, i); werr != nil {
				stepErr = werr
				break
			}
		}
	}
	var settleErr error
	if r.rec.TxStopStep != nil {
		r.rec.Notes = append(r.rec.Notes, "stopped after observing an extra transaction start")
	} else if r.hung.Load() {
		pending := 0
		if r.proxy != nil {
			_, pending = r.proxy.LastActivity()
		}
		r.rec.Notes = append(r.rec.Notes, fmt.Sprintf("a request timed out (requestTimeout %s); the later requests were not sent and the service was stopped without waiting for its work (%d statements in flight)",
			time.Duration(s.RequestTimeout), pending))
	} else {
		settleErr = r.settle(ctx)
		if settleErr == nil && r.temporal != nil {
			settleErr = r.finishWorkflows(ctx)
		}
	}
	end := r.seq()
	endTime := stamp(time.Now())
	for i := range r.rec.Steps {
		if i+1 < len(r.rec.Steps) {
			r.rec.Steps[i].SeqEnd = r.rec.Steps[i+1].SeqStart
			r.rec.Steps[i].End = r.rec.Steps[i+1].Start
		} else {
			r.rec.Steps[i].SeqEnd = end
			r.rec.Steps[i].End = endTime
		}
	}
	r.firstSeq = firstSeq
	if r.rec.TxStopStep != nil {
		// Release the database sessions before asking the service to stop.
		// A graceful shutdown can otherwise wait for the blocked handler.
		r.proxy.Close()
	}
	stopProc()
	if watch != nil {
		watch.stop()
	}
	if settleErr != nil {
		return settleErr
	}
	if r.temporal != nil && !r.hung.Load() && r.rec.TxStopStep == nil {
		if err := r.failLateWorkflows(ctx); err != nil {
			return err
		}
		if len(r.rec.Workflow) == 0 {
			// A health check, a read, or a rejected request can rightly
			// start none. The recording notes that; comparison judges it.
			r.rec.Notes = append(r.rec.Notes, "no workflow recorded")
		}
	}
	if killed && (r.hung.Load() || r.rec.TxStopStep != nil) {
		r.rec.Notes = append(r.rec.Notes, fmt.Sprintf("the implementation did not stop within %s of SIGTERM and was killed", time.Duration(e.args.Stand.Stop.Timeout)))
	} else if killed {
		return fmt.Errorf("the implementation did not stop within %s of SIGTERM and was killed, so work it had not finished (an unsent message, an unflushed write) may be missing; log: %s",
			time.Duration(e.args.Stand.Stop.Timeout), logPath)
	}
	if r.proxy != nil {
		if r.rec.TxStopStep == nil {
			r.proxy.Close()
		}
		if err := r.collectSQL(ctx); err != nil {
			return err
		}
	}
	if r.rec.TxStopStep != nil {
		if e.kafka != nil {
			// Fence late broker records from this service before the next
			// case takes its starting offsets on the shared broker.
			drainCtx, cancel := context.WithTimeout(ctx, time.Duration(s.Timeouts.MessagesMax))
			defer cancel()
			_, err := r.brokerQuiet(drainCtx)
			return err
		}
		return nil
	}
	r.collectOutbound()
	r.mu.Lock()
	r.rec.Peer = append(r.rec.Peer, r.peers...)
	r.mu.Unlock()
	sort.SliceStable(r.rec.Peer, func(i, j int) bool { return r.rec.Peer[i].Step < r.rec.Peer[j].Step })
	if e.kafka != nil {
		ends, err := r.brokerQuiet(ctx)
		if err != nil {
			return err
		}
		recs, err := e.kafka.ReadSince(ctx, kStart, ends, time.Duration(s.Timeouts.MessagesMax))
		if err != nil {
			return fmt.Errorf("kafka: %w", err)
		}
		read := time.Now()
		for _, k := range recs {
			seen := read
			if watch != nil {
				if t, ok := watch.seen(k.Topic, k.Partition, kStart[k.Topic][k.Partition]+k.Index); ok {
					seen = t
				}
			}
			msg := model.Message{Topic: k.Topic, Partition: k.Partition, Index: k.Index, Value: bodyOf(k.Value, ""),
				Timestamp: stamp(k.Timestamp), Seen: stamp(seen)}
			if k.Key != nil {
				ks := string(k.Key)
				msg.Key = &ks
			}
			for _, h := range k.Headers {
				msg.Headers = append(msg.Headers, model.Header{Key: h.Key, Value: string(h.Value)})
			}
			r.rec.Messages = append(r.rec.Messages, msg)
		}
	}
	if r.direct != nil {
		st, err := r.direct.dumpState(ctx)
		if err != nil {
			return e.pg.failure("state", err)
		}
		r.rec.State = st
		r.rec.Dumped = stamp(time.Now())
		dbClock = append(dbClock, r.direct.clockSamples(ctx, clockSamplesEach)...)
		if err := setDBClock(r.rec.Clock, dbClock); err != nil {
			return err
		}
	}
	r.mu.Lock()
	r.rec.Induced = append(r.rec.Induced, r.induced...)
	r.mu.Unlock()
	sort.SliceStable(r.rec.Induced, func(i, j int) bool { return r.rec.Induced[i].Step < r.rec.Induced[j].Step })
	if len(r.induced) > 0 {
		for _, f := range r.induced {
			if !f.Fired && e.args.CheckExpect {
				return fmt.Errorf("induced failure %s at step %d never fired: the case does not exercise what it says", f.Kind, f.Step)
			}
		}
	}
	return stepErr
}

// readWorkflows waits until every execution started so far has closed
// and records each history. An execution already recorded with the
// same events keeps the step that first saw it.
func (r *caseRun) readWorkflows(ctx context.Context, step int) error {
	limit := time.Duration(r.e.args.Suite.Timeouts.WorkflowClose)
	wctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if err := r.temporal.WaitClosed(wctx); err != nil {
		return fmt.Errorf("workflow close (timeouts.workflowClose %s): %w", limit, err)
	}
	execs, err := r.temporal.Executions(ctx)
	if err != nil {
		return fmt.Errorf("workflow history: %w", err)
	}
	prev := map[string]model.WorkflowExecution{}
	for _, e := range r.rec.Workflow {
		prev[e.WorkflowID+"\x00"+e.RunID] = e
	}
	out := make([]model.WorkflowExecution, 0, len(execs))
	for _, e := range execs {
		events := e.History.Events
		if events == nil {
			events = []map[string]any{}
		}
		st := step
		if old, ok := prev[e.WorkflowID+"\x00"+e.RunID]; ok && len(old.Events) == len(events) {
			st = old.Step
		}
		out = append(out, model.WorkflowExecution{
			Step: st, WorkflowID: e.WorkflowID, RunID: e.RunID,
			WorkflowType: e.WorkflowType, TaskQueue: e.TaskQueue,
			Events: events, From: stamp(e.History.From), To: stamp(e.History.To),
		})
	}
	r.rec.Workflow = out
	return nil
}

// finishWorkflows reads the histories once more after settle, before
// the service is stopped.
func (r *caseRun) finishWorkflows(ctx context.Context) error {
	step := 0
	if n := len(r.rec.Steps); n > 0 {
		step = n - 1
	}
	return r.readWorkflows(ctx, step)
}

// visibilityLag is how long a start can take to appear in a listing
// after the server has accepted it. 59ms was measured; 100ms covers it.
const visibilityLag = 100 * time.Millisecond

// failLateWorkflows fails the case when an execution appears, or a
// recorded history grows, after the final read and the service stop.
// One listing straight after stop can miss a start during shutdown, so
// the listing waits out that visibility lag once.
func (r *caseRun) failLateWorkflows(ctx context.Context) error {
	waitContext(ctx, visibilityLag)
	if err := ctx.Err(); err != nil {
		return err
	}
	execs, err := r.temporal.Executions(ctx)
	if err != nil {
		return fmt.Errorf("workflow history after stop: %w", err)
	}
	prev := map[string]int{}
	for _, e := range r.rec.Workflow {
		prev[e.WorkflowID+"\x00"+e.RunID] = len(e.Events)
	}
	var late []string
	for _, e := range execs {
		key := e.WorkflowID + "\x00" + e.RunID
		n, ok := prev[key]
		if !ok {
			late = append(late, e.WorkflowID)
			continue
		}
		if len(e.History.Events) != n {
			late = append(late, e.WorkflowID)
		}
	}
	if len(late) > 0 {
		return fmt.Errorf("workflow: execution appeared after the final read: %s", strings.Join(late, ", "))
	}
	return nil
}

// seq is the proxy's next statement number (0 without a database).
func (r *caseRun) seq() int {
	if r.proxy == nil {
		return 0
	}
	return r.proxy.Seq()
}

// stamp writes a time for a recording.
func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// settle waits until the service has been quiet for timeouts.settleQuiet:
// no statement in flight, no new statement, no stub call, no new
// broker record, and no running or newly started Temporal execution.
// Still active at timeouts.settleMax is an error naming what was still
// moving.
func (r *caseRun) settle(ctx context.Context) error {
	t := r.e.args.Suite.Timeouts
	quiet, limit := time.Duration(t.SettleQuiet), time.Now().Add(time.Duration(t.SettleMax))
	type snapshot struct {
		seq, pending       int
		call               time.Time
		broker             int64
		workflows, running int
	}
	read := func() (snapshot, error) {
		var s snapshot
		if r.proxy != nil {
			s.seq, s.pending = r.proxy.LastActivity()
		}
		s.call = r.calls.Last()
		if r.e.kafka != nil {
			ends, err := r.e.kafka.Ends(ctx)
			if err != nil {
				return s, fmt.Errorf("broker offsets while settling: %w", err)
			}
			s.broker = ends.Total()
		}
		if r.temporal != nil {
			total, running, err := r.temporal.Counts(ctx)
			if err != nil {
				return s, fmt.Errorf("temporal executions while settling: %w", err)
			}
			s.workflows, s.running = total, running
		}
		return s, nil
	}
	last, err := read()
	if err != nil {
		return err
	}
	stableSince := time.Now()
	for ctx.Err() == nil {
		time.Sleep(50 * time.Millisecond)
		cur, err := read()
		if err != nil {
			return err
		}
		if cur != last || cur.pending > 0 || cur.running > 0 {
			var moving []string
			switch {
			case cur.pending > 0:
				moving = append(moving, fmt.Sprintf("%d statements in flight", cur.pending))
			case cur.seq != last.seq:
				moving = append(moving, "new SQL statements")
			}
			if !cur.call.Equal(last.call) {
				moving = append(moving, "stub calls")
			}
			if cur.broker != last.broker {
				moving = append(moving, "new broker records")
			}
			if cur.workflows != last.workflows || cur.running > 0 {
				moving = append(moving, "Temporal executions")
			}
			last = cur
			stableSince = time.Now()
			if time.Now().After(limit) {
				return fmt.Errorf("the service was still active after %s (timeouts.settleMax): %s", time.Duration(t.SettleMax), strings.Join(moving, ", "))
			}
			continue
		}
		if time.Since(stableSince) >= quiet {
			return nil
		}
	}
	return ctx.Err()
}

// brokerQuiet waits, after the service has stopped, until the broker's end
// offsets have not moved for timeouts.messagesQuiet, and returns them.
func (r *caseRun) brokerQuiet(ctx context.Context) (kafkarec.Offsets, error) {
	t := r.e.args.Suite.Timeouts
	quiet, limit := time.Duration(t.MessagesQuiet), time.Now().Add(time.Duration(t.MessagesMax))
	last, err := r.e.kafka.Ends(ctx)
	if err != nil {
		return nil, fmt.Errorf("kafka offsets: %w", err)
	}
	since := time.Now()
	for {
		if time.Since(since) >= quiet {
			return last, nil
		}
		if time.Now().After(limit) {
			return nil, fmt.Errorf("broker records were still arriving %s after the service stopped (timeouts.messagesMax)", time.Duration(t.MessagesMax))
		}
		time.Sleep(100 * time.Millisecond)
		cur, err := r.e.kafka.Ends(ctx)
		if err != nil {
			return nil, fmt.Errorf("kafka offsets: %w", err)
		}
		if cur.Total() != last.Total() {
			last, since = cur, time.Now()
		}
	}
}

func (r *caseRun) addExchange(ex model.Exchange) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.rec.HTTP = append(r.rec.HTTP, ex)
}

// request runs one request with its observations and induced failure.
func (r *caseRun) request(ctx context.Context, req *suite.Request, step int, group string, stopGroup context.CancelFunc) (err error) {
	if r.hung.Load() {
		r.addExchange(model.Exchange{Step: step, Name: req.Name, Group: group, Method: strings.ToUpper(req.Method), Path: req.Path,
			RequestBody: model.Body{Kind: "empty"}, TransportError: notSentHung})
		return nil
	}
	var triggers []*pgwire.Trigger
	var peerObs []*model.PeerObservation
	for _, pd := range req.During {
		if r.proxy == nil {
			return fmt.Errorf("request %s: during needs a database", req.Name)
		}
		obs := &model.PeerObservation{Step: step, Name: pd.Name, At: pd.At, SQL: pd.SQL, Rows: [][]string{}}
		peerObs = append(peerObs, obs)
		pd := pd
		if pd.Messages > 0 {
			obs.SQL = messagesSQL(pd)
		}
		t := pgwire.NewTrigger(pgwire.Trigger{
			Moment: pgwire.Moment(pd.At), Action: pgwire.ActionCall, Table: pd.Table,
			Call: func(_ context.Context, outcome string) {
				qctx, cancel := context.WithTimeout(ctx, time.Duration(r.e.args.Suite.Timeouts.PeerQuery)+time.Duration(pd.Messages))
				defer cancel()
				cols, rows, err := r.peerQuery(qctx, pd)
				r.mu.Lock()
				defer r.mu.Unlock()
				obs.Time = stamp(time.Now())
				obs.Fired = true
				obs.Outcome = outcome
				obs.Columns = cols
				if rows != nil {
					obs.Rows = rows
				}
				if err != nil {
					obs.Error = sqlState(err)
				}
			},
		})
		r.proxy.Arm(t)
		triggers = append(triggers, t)
	}
	var failTrig *pgwire.Trigger
	var induced *model.Induced
	if f := req.Fail; f != nil {
		induced = &model.Induced{Step: step}
		switch {
		case f.Commit != "":
			if r.proxy == nil {
				return fmt.Errorf("request %s: commit failure needs a database", req.Name)
			}
			induced.Kind = f.Commit
			action := pgwire.ActionDrop
			if f.Commit == suite.FailDropCommitAck {
				action = pgwire.ActionDropAck
			}
			failTrig = pgwire.NewTrigger(pgwire.Trigger{Moment: pgwire.BeforeCommit, Action: action, Table: f.Table})
			r.proxy.Arm(failTrig)
		case f.StubDown != "":
			induced.Kind = "stub-down:" + f.StubDown
			induced.Fired = true
			if err := r.stubs[f.StubDown].SetDown(true); err != nil {
				return err
			}
			downUntil := time.Now().Add(time.Duration(f.DownFor))
			defer func() {
				if !r.hung.Load() {
					waitContext(ctx, time.Until(outageEnd(downUntil, f)))
				}
				r.stubs[f.StubDown].SetDown(false)
			}()
		case f.BrokerDown:
			induced.Kind = "broker-down"
			induced.Fired = true
			if r.e.kfwd == nil {
				return fmt.Errorf("request %s: brokerDown without a broker forwarder", req.Name)
			}
			r.e.kfwd.SetDown(true)
			downUntil := time.Now().Add(time.Duration(f.DownFor))
			defer func() {
				if !r.hung.Load() {
					if werr := r.endBrokerOutage(ctx, step, time.Now(), downUntil, f); werr != nil && err == nil {
						err = werr
					}
				}
				r.e.kfwd.SetDown(false)
			}()
		}
	}
	ex, err := r.drv.do(ctx, req, step, group)
	var mc *MissingCapture
	if errors.As(err, &mc) && !r.e.args.CheckExpect {
		// On a replay this is the candidate's doing: an earlier answer
		// lacked what the reference gave. Record and carry on; the
		// comparison names the earlier difference.
		ex.TransportError = "not sent: " + mc.Error()
		err = nil
	}
	if !r.e.args.CheckExpect && ex.TransportError == "timed out" {
		// The reference answered (a reference that times out is an
		// error): the case already differs, and every later request would
		// wait out requestTimeout on a service that is stuck.
		r.hung.Store(true)
		if stopGroup != nil {
			stopGroup()
		}
	}
	r.addExchange(ex)
	if r.proxy != nil {
		for i, t := range triggers {
			r.proxy.Disarm1(t)
			if err != nil || ctx.Err() != nil || !r.e.args.CheckExpect {
				continue
			}
			pd := req.During[i]
			select {
			case <-t.Fired():
				if pd.ExpectAbsent {
					err = fmt.Errorf("request %s: observation %s at %s fired, expected it to be absent", req.Name, pd.Name, pd.At)
				}
			default:
				if !pd.ExpectAbsent {
					err = fmt.Errorf("request %s: observation %s at %s never came: the case does not exercise what it says",
						req.Name, pd.Name, pd.At)
				}
			}
		}
		if failTrig != nil {
			r.proxy.Disarm1(failTrig)
			select {
			case <-failTrig.Fired():
				induced.Fired = true
			default:
			}
		}
	}
	r.mu.Lock()
	for _, o := range peerObs {
		r.peers = append(r.peers, *o)
	}
	if induced != nil {
		r.induced = append(r.induced, *induced)
	}
	r.mu.Unlock()
	if err == nil && r.e.args.CheckExpect && req.Expect != nil && req.Expect.Status != 0 && ex.Status != req.Expect.Status {
		err = fmt.Errorf("request %s answered %d, expected %d (%s): the case does not exercise what it says",
			req.Name, ex.Status, req.Expect.Status, describeBody(ex))
	}
	return err
}

// outageEnd is when an induced outage ends: downFor after the request
// started, or downAfter after its answer arrived (this is called once it
// has), whichever is later. Timed from the answer, an outage outlasts
// work the service does after answering, such as a producer's delivery,
// however slowly the request ran (D21).
func outageEnd(fromStart time.Time, f *suite.Fail) time.Time {
	if after := time.Now().Add(time.Duration(f.DownAfter)); after.After(fromStart) {
		return after
	}
	return fromStart
}

// waitContext is a cancellable pause for a schedule or an induced outage.
func waitContext(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// notSentHung marks a request a replay did not send because an earlier
// one timed out.
const notSentHung = "not sent: an earlier request of this case timed out (requestTimeout)"

func describeBody(ex model.Exchange) string {
	if ex.TransportError != "" {
		return ex.TransportError
	}
	s := fmt.Sprint(ex.Body.Value)
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}

// observe runs a peer query now.
func (r *caseRun) observe(ctx context.Context, step int, pd *suite.Peer, at string) {
	obs := model.PeerObservation{Step: step, Name: pd.Name, At: "now", SQL: pd.SQL, Fired: true, Rows: [][]string{}}
	if pd.Messages > 0 {
		obs.SQL = messagesSQL(pd)
	}
	if r.direct == nil && pd.Messages == 0 {
		obs.Error = "no database"
	} else {
		qctx, cancel := context.WithTimeout(ctx, time.Duration(r.e.args.Suite.Timeouts.PeerQuery)+time.Duration(pd.Messages))
		cols, rows, err := r.peerQuery(qctx, pd)
		cancel()
		obs.Time = stamp(time.Now())
		obs.Columns = cols
		if rows != nil {
			obs.Rows = rows
		}
		if err != nil {
			obs.Error = sqlState(err)
		}
	}
	r.mu.Lock()
	r.peers = append(r.peers, obs)
	r.mu.Unlock()
}

// messagesSQL is what a broker observation records in place of its query.
func messagesSQL(pd *suite.Peer) string {
	return fmt.Sprintf("(records produced since the case started, once the broker was still for %s)", time.Duration(pd.Messages))
}

// peerQuery runs a peer observation: its SQL on the oracle's own
// connection, or a count of the records produced so far.
func (r *caseRun) peerQuery(ctx context.Context, pd *suite.Peer) ([]string, [][]string, error) {
	if pd.Messages == 0 {
		return r.direct.query(ctx, pd.SQL, pd.Params)
	}
	if r.e.kafka == nil {
		return nil, nil, fmt.Errorf("no broker")
	}
	quiet := time.Duration(pd.Messages)
	last, err := r.e.kafka.Ends(ctx)
	if err != nil {
		return nil, nil, err
	}
	since := time.Now()
	for time.Since(since) < quiet {
		select {
		case <-ctx.Done():
			return nil, nil, fmt.Errorf("the broker was not still for %s within the peer's time limit", quiet)
		case <-time.After(25 * time.Millisecond):
		}
		cur, err := r.e.kafka.Ends(ctx)
		if err != nil {
			return nil, nil, err
		}
		if cur.Total() != last.Total() {
			last, since = cur, time.Now()
		}
	}
	return []string{"records"}, [][]string{{fmt.Sprintf("int:%d", last.Total()-r.kStart.Total())}}, nil
}

func sqlState(err error) string {
	var pe interface{ SQLState() string }
	if errors.As(err, &pe) {
		return "SQLSTATE " + pe.SQLState()
	}
	return err.Error()
}

// group runs requests concurrently under a schedule.
func (r *caseRun) group(ctx context.Context, g *suite.Group, step int) error {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	byName := map[string]*suite.Request{}
	for _, q := range g.Requests {
		byName[q.Name] = q
	}
	results := map[string]chan error{}
	// Each request records its own exchange; collect them, then put them
	// in declared order.
	var exMu sync.Mutex
	exchanges := map[string]model.Exchange{}
	launch := func(name string, gate <-chan struct{}) {
		ch := make(chan error, 1)
		results[name] = ch
		go func() {
			if gate != nil {
				<-gate
			}
			sub := &caseRun{e: r.e, c: r.c, rec: &model.Case{}, proxy: r.proxy, direct: r.direct, stubs: r.stubs, calls: r.calls, drv: r.drv,
				kStart: r.kStart, hung: r.hung}
			err := sub.request(ctx, byName[name], step, g.Name, stop)
			exMu.Lock()
			if len(sub.rec.HTTP) > 0 {
				exchanges[name] = sub.rec.HTTP[0]
			}
			exMu.Unlock()
			r.mu.Lock()
			r.peers = append(r.peers, sub.peers...)
			r.induced = append(r.induced, sub.induced...)
			r.mu.Unlock()
			ch <- err
		}()
	}
	holds := map[string]*pgwire.Trigger{}
	var firstErr error
	if g.Schedule.Parallel {
		gate := make(chan struct{})
		for _, q := range g.Requests {
			launch(q.Name, gate)
		}
		close(gate)
	} else {
		for _, op := range g.Schedule.Ops {
			if ctx.Err() != nil {
				break
			}
			switch {
			case op.Start != "":
				launch(op.Start, nil)
			case op.Hold != nil:
				if r.proxy == nil {
					return fmt.Errorf("group %s: hold needs a database", g.Name)
				}
				t := pgwire.NewTrigger(pgwire.Trigger{Moment: pgwire.Moment(op.Hold.At), Action: pgwire.ActionHold, Table: op.Hold.Table})
				holds[op.Hold.ID] = t
				r.proxy.Arm(t)
			case op.AwaitHeld != "":
				t := holds[op.AwaitHeld]
				fired := false
				select {
				case <-t.Fired():
					fired = true
				case <-time.After(time.Duration(r.e.args.Suite.Timeouts.HoldWait)):
				case <-ctx.Done():
				}
				r.mu.Lock()
				r.induced = append(r.induced, model.Induced{Step: step, Kind: "hold:" + op.AwaitHeld, Fired: fired})
				r.mu.Unlock()
			case op.Release != "":
				holds[op.Release].Release()
			case op.Await != "":
				select {
				case err := <-results[op.Await]:
					results[op.Await] <- err // keep it for the final wait
					if err != nil && firstErr == nil {
						firstErr = err
					}
				case <-ctx.Done():
				}
			case op.Settle != 0:
				waitContext(ctx, time.Duration(op.Settle))
			case op.AwaitLockWait != 0:
				seen := r.awaitLockWait(ctx, op.AwaitLockWait)
				r.mu.Lock()
				r.induced = append(r.induced, model.Induced{Step: step, Kind: fmt.Sprintf("lock-wait:%d", op.AwaitLockWait), Fired: seen})
				r.mu.Unlock()
			}
		}
	}
	if ctx.Err() != nil {
		for _, t := range holds {
			t.Release()
		}
	}
	for _, q := range g.Requests {
		ch, ok := results[q.Name]
		if !ok {
			continue
		}
		if err := <-ch; err != nil && firstErr == nil {
			firstErr = err
		}
	}
	for _, t := range holds {
		t.Release()
		if r.proxy != nil {
			r.proxy.Disarm1(t)
		}
	}
	for _, q := range g.Requests {
		if ex, ok := exchanges[q.Name]; ok {
			r.addExchange(ex)
		}
	}
	return firstErr
}

// collectSQL turns the proxy's record into the case's SQL and
// transaction channels.
func (r *caseRun) collectSQL(ctx context.Context) error {
	snap := r.proxy.Snapshot()
	stepOf := func(seq int) int {
		for _, s := range r.rec.Steps {
			if seq >= s.SeqStart && seq < s.SeqEnd {
				return s.Index
			}
		}
		return -1
	}
	for _, a := range snap.Anomalies {
		r.rec.Anomalies = append(r.rec.Anomalies, fmt.Sprintf("conn %d after statement %d: %s", a.Conn, a.Seq, a.Message))
	}
	for _, s := range snap.Sessions {
		m := map[string]string{"conn": strconv.Itoa(s.Conn)}
		for k, v := range s.Params {
			m[k] = v
		}
		r.rec.Sessions = append(r.rec.Sessions, m)
	}
	describe := func(sql string, declared []uint32) []uint32 { return r.direct.describe(ctx, sql, declared) }
	for _, st := range snap.Statements {
		var params []string
		if r.rec.TxStopStep == nil {
			var err error
			params, err = pgwire.CanonicalParams(&st, describe, r.direct.cat)
			if err != nil {
				r.rec.Anomalies = append(r.rec.Anomalies, err.Error())
			}
		}
		ms := model.Statement{
			Seq: st.Seq, Step: stepOf(st.Seq), Conn: st.Conn, Tx: st.Tx,
			Kind: string(pgwire.Classify(st.SQL, first(st.Tags))), SQL: pgwire.Normalize(st.SQL),
			Tags: st.Tags, Rows: st.Rows, Error: st.ErrCode, ErrorMessage: st.ErrMessage,
			Skipped: st.Skipped, Incomplete: st.Incomplete, Simple: st.Simple, Name: st.Name,
			Interference: st.Interference, Params: params, Fetches: st.Fetches, Partial: st.Partial,
			At: stamp(st.Sent),
		}
		if ms.Kind == string(pgwire.KindHousekeeping) {
			r.rec.Housekeeping = append(r.rec.Housekeeping, ms)
			continue
		}
		r.rec.SQL = append(r.rec.SQL, ms)
	}
	for _, tx := range snap.Txs {
		r.rec.Tx = append(r.rec.Tx, model.Tx{
			ID: tx.ID, Step: stepOf(tx.BeginSeq), Conn: tx.Conn, Implicit: tx.Implicit,
			Isolation: tx.Isolation, ReadOnly: tx.ReadOnly, Outcome: tx.Outcome, Statements: tx.Statements,
		})
	}
	sort.SliceStable(r.rec.Tx, func(i, j int) bool { return txStart(r.rec.Tx[i]) < txStart(r.rec.Tx[j]) })
	return nil
}

func txStart(t model.Tx) int {
	if len(t.Statements) == 0 {
		return 1 << 30
	}
	return t.Statements[0]
}

func first(s []string) string {
	if len(s) > 0 {
		return s[0]
	}
	return ""
}

func (r *caseRun) collectOutbound() {
	for _, c := range r.calls.Calls() {
		r.rec.Outbound = append(r.rec.Outbound, model.OutboundCall{
			Stub: c.Stub, Step: c.Step, Method: c.Method, Path: c.Path, Query: c.Query,
			Headers: flatHeaders(c.Headers), Body: bodyOf(c.Body, c.Headers.Get("Content-Type")),
			Status: c.Status, Unmatched: c.Unmatched, At: stamp(c.At),
		})
	}
}
