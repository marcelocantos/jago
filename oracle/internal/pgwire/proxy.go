// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package pgwire

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Param is one bind value as it crossed the wire.
type Param struct {
	Format int16  // 0 text, 1 binary
	Data   []byte // nil when Null
	Null   bool
}

// Statement is one statement the application executed: an Execute in the
// extended protocol or a simple Query.
type Statement struct {
	Seq        int       // global order in which the proxy saw it sent
	Conn       int       // connection number, in accept order
	Sent       time.Time // when the proxy forwarded it
	SQL        string    // text as sent (with $n placeholders)
	Name       string    // prepared statement name, "" for unnamed
	Simple     bool      // sent with the simple query protocol
	ParamOIDs  []uint32  // declared by Parse, else described by the server; 0 = unknown
	Params     []Param
	Tags       []string // command tags; one per statement in a simple query
	Rows       int      // data rows returned
	ErrCode    string   // SQLSTATE when the statement failed
	ErrMessage string
	Skipped    bool // not run: an earlier message in its batch failed
	Incomplete bool // the connection ended before the server answered
	Tx         int  // transaction id; 0 for none (tx control outside a transaction)
	// Interference is set when the oracle dropped or held this statement.
	Interference string
	// Fetches counts the Executes of a portal read in chunks (a JDBC fetch
	// size); the chunks are one logical statement. Information only.
	Fetches int
	// Partial: the portal was closed before all its rows were read.
	Partial   bool
	suspended bool
}

// Outcome of a transaction.
const (
	OutcomeCommit   = "commit"
	OutcomeRollback = "rollback"
	OutcomePrepared = "prepared" // PREPARE TRANSACTION
	// OutcomeDisconnected: the connection closed with the transaction
	// open, so the server rolled it back.
	OutcomeDisconnected = "disconnected"
	// OutcomeOpen: still open when the recording was taken.
	OutcomeOpen = "open"
)

// Tx is a transaction derived from the protocol.
type Tx struct {
	ID         int
	Conn       int
	BeginSeq   int    // Seq of the statement that opened it
	Implicit   bool   // an autocommit statement outside BEGIN/COMMIT
	Isolation  string // effective: as requested, else the session's, else "read committed"
	ReadOnly   bool
	Outcome    string
	Statements []int // Seq of each statement in it, in order
	failed     bool
}

// Moment names a point in a transaction's life at which a trigger fires.
type Moment string

const (
	// BeforeCommit: the application has sent COMMIT; it has not reached
	// the database.
	BeforeCommit Moment = "before-commit"
	// AfterEnd: the database has ended the transaction (commit or
	// rollback); the application has not yet been told.
	AfterEnd Moment = "after-end"
)

// Action is what a trigger does when it fires.
type Action string

const (
	// ActionCall runs Call, then lets the message through.
	ActionCall Action = "call"
	// ActionHold waits until Release, then lets the message through.
	ActionHold Action = "hold"
	// ActionDrop closes the connection instead of forwarding the COMMIT
	// (BeforeCommit only): the database rolls back.
	ActionDrop Action = "drop"
	// ActionDropAck forwards the COMMIT, swallows the database's
	// answer and closes the connection (BeforeCommit only): the database
	// has committed but the application never hears so.
	ActionDropAck Action = "drop-ack"
)

// Trigger fires once, on the first transaction that matches.
type Trigger struct {
	Moment Moment
	Action Action
	// Table, if set, matches only transactions with a write statement
	// that names this table. Otherwise any transaction with a write or
	// locking statement matches.
	Table string
	// Skip ignores this many matching transactions first.
	Skip int
	// Call runs for ActionCall with the matched transaction's state.
	Call func(ctx context.Context, outcome string)

	fired   chan struct{}
	release chan struct{}
	used    bool
	firedAt int // Seq when fired
	conn    int
	// also are the further call triggers that matched the same moment of
	// the same transaction: every observation armed for a moment runs.
	also []*Trigger
}

// call runs a call trigger and every other one that matched with it, in
// the order they were armed.
func (t *Trigger) call(ctx context.Context, outcome string) {
	t.Call(ctx, outcome)
	for _, o := range t.also {
		o.Call(ctx, outcome)
	}
}

// NewTrigger prepares a trigger. Arm it with Proxy.Arm.
func NewTrigger(t Trigger) *Trigger {
	t.fired = make(chan struct{})
	t.release = make(chan struct{})
	return &t
}

// Fired is closed when the trigger has fired.
func (t *Trigger) Fired() <-chan struct{} { return t.fired }

// Release lets a held message through. Safe to call more than once.
func (t *Trigger) Release() {
	select {
	case <-t.release:
	default:
		close(t.release)
	}
}

// Anomaly is something the proxy could not account for. A recording with
// anomalies cannot be trusted on the SQL channels.
type Anomaly struct {
	Conn    int
	Seq     int
	Message string
}

// Proxy listens for application connections and relays them to one
// upstream PostgreSQL server.
type Proxy struct {
	ln       net.Listener
	upstream string
	// HoldLimit bounds how long a held message waits; expiry is recorded
	// as an anomaly, which makes the case an error.
	HoldLimit time.Duration

	mu         sync.Mutex
	seq        int
	nextConn   int
	nextTx     int
	statements []*Statement
	txs        []*Tx
	conns      map[int]*conn
	triggers   []*Trigger
	anomalies  []Anomaly
	sessions   []Session
	wg         sync.WaitGroup
	closed     bool
}

// Session is one client connection's startup parameters.
type Session struct {
	Conn     int
	User     string
	Database string
	Params   map[string]string
}

// Listen starts a proxy on addr (use "127.0.0.1:0" for a free port)
// relaying to upstream (host:port).
func Listen(addr, upstream string) (*Proxy, error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}
	p := &Proxy{ln: ln, upstream: upstream, conns: map[int]*conn{}, HoldLimit: DefaultHoldLimit}
	p.wg.Add(1)
	go p.accept()
	return p, nil
}

// Addr is the address applications connect to.
func (p *Proxy) Addr() *net.TCPAddr { return p.ln.Addr().(*net.TCPAddr) }

// Seq returns the sequence number the next statement will get. Use it to
// mark the boundaries of a step.
func (p *Proxy) Seq() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.seq + 1
}

// LastActivity reports the Seq of the last statement seen and how many
// statements are still waiting for an answer.
func (p *Proxy) LastActivity() (seq int, pending int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, c := range p.conns {
		for _, it := range c.pending {
			if it.kind == pendExecute || it.kind == pendQuery {
				pending++
			}
		}
	}
	return p.seq, pending
}

// Arm installs a trigger.
func (p *Proxy) Arm(t *Trigger) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.triggers = append(p.triggers, t)
}

// Disarm removes triggers that have not fired and releases held ones.
func (p *Proxy) Disarm() {
	p.mu.Lock()
	ts := p.triggers
	p.triggers = nil
	p.mu.Unlock()
	for _, t := range ts {
		t.Release()
	}
}

// Disarm1 removes one trigger if it has not fired, and releases it.
func (p *Proxy) Disarm1(t *Trigger) {
	p.mu.Lock()
	for i, x := range p.triggers {
		if x == t {
			p.triggers = append(p.triggers[:i], p.triggers[i+1:]...)
			break
		}
	}
	p.mu.Unlock()
	t.Release()
}

// Close stops accepting, closes every connection and waits for the
// relays to finish.
func (p *Proxy) Close() error {
	p.mu.Lock()
	p.closed = true
	for _, c := range p.conns {
		c.closeBoth()
	}
	p.mu.Unlock()
	err := p.ln.Close()
	p.Disarm()
	p.wg.Wait()
	return err
}

// Snapshot is a copy of everything recorded so far.
type Snapshot struct {
	Statements []Statement
	// Executing holds each confirmed explicit transaction's first
	// unanswered statement, skipping protocol setup for that statement.
	Executing []Statement
	Txs       []Tx
	Anomalies []Anomaly
	Sessions  []Session
}

// Snapshot copies the record. Open transactions are reported as open.
func (p *Proxy) Snapshot() Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	var s Snapshot
	for _, st := range p.statements {
		c := *st
		c.Params = append([]Param(nil), st.Params...)
		c.Tags = append([]string(nil), st.Tags...)
		c.ParamOIDs = append([]uint32(nil), st.ParamOIDs...)
		s.Statements = append(s.Statements, c)
	}
	for _, tx := range p.txs {
		c := *tx
		c.Statements = append([]int(nil), tx.Statements...)
		if c.Outcome == "" {
			c.Outcome = OutcomeOpen
		}
		s.Txs = append(s.Txs, c)
	}
	for _, c := range p.conns {
		if c.curTx == nil {
			continue
		}
		for i := range c.pending {
			item := &c.pending[i]
			// PostgreSQL can buffer these responses until Execute completes.
			// The first submitted SQL statement is already attributable
			// to the open transaction, even if its parse fails and the
			// server skips execution. A queued SQL or Sync is a boundary.
			switch item.kind {
			case pendParse, pendBind, pendDescribe, pendClose:
				continue
			case pendExecute, pendQuery:
				if item.kind == pendExecute || item.cur < len(item.sts) {
					st := item.current()
					if st != nil && st.Tx == 0 {
						cp := *st
						cp.Tx = c.curTx.ID
						cp.Incomplete = true
						s.Executing = append(s.Executing, cp)
					}
				}
			}
			break
		}
	}
	s.Anomalies = append(s.Anomalies, p.anomalies...)
	s.Sessions = append(s.Sessions, p.sessions...)
	return s
}

func (p *Proxy) accept() {
	defer p.wg.Done()
	for {
		cc, err := p.ln.Accept()
		if err != nil {
			return
		}
		p.wg.Add(1)
		go func() {
			defer p.wg.Done()
			p.serve(cc)
		}()
	}
}

func (p *Proxy) anomaly(c *conn, format string, args ...any) {
	p.anomalies = append(p.anomalies, Anomaly{Conn: c.id, Seq: p.seq, Message: fmt.Sprintf(format, args...)})
}

// pending is what the proxy expects the server to answer, in order.
type pendKind int

const (
	pendParse pendKind = iota
	pendBind
	pendDescribe
	pendExecute
	pendClose
	pendSync
	pendQuery
	pendFunction
)

type pendItem struct {
	kind   pendKind
	st     *Statement   // execute
	sts    []*Statement // query: one per statement of the string
	cur    int          // query: the statement being answered
	ps     *prepared    // describe 'S', parse
	portal string       // execute
}

// current is the statement a server answer belongs to.
func (it *pendItem) current() *Statement {
	if it.kind == pendQuery {
		return it.sts[min(it.cur, len(it.sts)-1)]
	}
	return it.st
}

type prepared struct {
	sql       string
	declared  []uint32
	described []uint32
}

type portal struct {
	ps     *prepared
	params []Param
}

type conn struct {
	p      *Proxy
	id     int
	client net.Conn
	server net.Conn
	cw     *bufio.Writer // to client; only the server pump writes
	sw     *bufio.Writer // to server; only the client pump writes

	stmts   map[string]*prepared
	portals map[string]*portal
	// suspended holds a portal's statement while it is read in chunks.
	suspended map[string]*Statement
	pending   []pendItem

	curTx *Tx
	// implicit is the transaction PostgreSQL wraps around autocommit
	// statements up to the next Sync (or around one simple query).
	implicit   *Tx
	sessionIso string
	sessionRO  bool
	// dropAck: swallow the next COMMIT/ROLLBACK answer and close.
	dropAck bool
	// closing is written from Proxy.Close and from the serve pumps.
	// Those do not share p.mu, so a plain bool races.
	closing atomic.Bool
}

func (c *conn) closeBoth() {
	c.closing.Store(true)
	if c.client != nil {
		c.client.Close()
	}
	if c.server != nil {
		c.server.Close()
	}
}

func (p *Proxy) serve(client net.Conn) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		client.Close()
		return
	}
	p.nextConn++
	c := &conn{p: p, id: p.nextConn, client: client, stmts: map[string]*prepared{}, portals: map[string]*portal{},
		suspended: map[string]*Statement{}}
	p.conns[c.id] = c
	p.mu.Unlock()

	defer func() {
		p.mu.Lock()
		c.finish()
		delete(p.conns, c.id)
		p.mu.Unlock()
	}()

	cr := bufio.NewReader(client)
	c.cw = bufio.NewWriter(client)
	// Startup: refuse TLS and GSS encryption so the stream stays readable.
	var startup []byte
	for {
		raw, code, err := readStartup(cr)
		if err != nil {
			client.Close()
			return
		}
		switch code {
		case codeSSLRequest, codeGSSENC:
			if _, err := client.Write([]byte{'N'}); err != nil {
				client.Close()
				return
			}
			continue
		case codeCancel:
			// Relay the cancel on its own connection, as the client did.
			if s, err := net.DialTimeout("tcp", p.upstream, 5*time.Second); err == nil {
				s.Write(raw)
				s.Close()
			}
			client.Close()
			return
		case codeProtocol3:
			startup = raw
		default:
			client.Write(errorResponse("08P01", fmt.Sprintf("jago-oracle proxy: unsupported startup code %d", code)))
			client.Close()
			return
		}
		break
	}
	server, err := net.DialTimeout("tcp", p.upstream, 10*time.Second)
	if err != nil {
		client.Write(errorResponse("08001", "jago-oracle proxy: cannot reach database: "+err.Error()))
		client.Close()
		return
	}
	params := startupParams(startup)
	p.mu.Lock()
	c.server = server
	p.sessions = append(p.sessions, Session{Conn: c.id, User: params["user"], Database: params["database"], Params: params})
	if p.closed {
		c.closeBoth()
	}
	p.mu.Unlock()
	c.sw = bufio.NewWriter(server)
	if _, err := server.Write(startup); err != nil {
		c.closeBoth()
		return
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		c.serverPump(bufio.NewReader(server))
		c.closeBoth()
	}()
	c.clientPump(cr)
	c.closeBoth()
	<-done
}

// clientPump relays application → database.
func (c *conn) clientPump(r *bufio.Reader) {
	for {
		typ, body, raw, err := readMessage(r)
		if err != nil {
			return
		}
		act, trig := c.onClient(typ, body)
		switch act {
		case clientHold:
			select {
			case <-trig.release:
			case <-time.After(c.p.HoldLimit):
				c.p.mu.Lock()
				c.p.anomaly(c, "a held commit was released after %s without an explicit release (timeouts.holdLimit)", c.p.HoldLimit)
				c.p.mu.Unlock()
			}
		case clientCall:
			trig.call(context.Background(), "")
		case clientDrop:
			c.p.mu.Lock()
			c.closeBoth()
			c.p.mu.Unlock()
			return
		}
		if _, err := c.sw.Write(raw); err != nil {
			return
		}
		if r.Buffered() == 0 {
			if err := c.sw.Flush(); err != nil {
				return
			}
		}
	}
}

// DefaultHoldLimit bounds how long a held commit waits for its release
// when the proxy's HoldLimit is not set.
const DefaultHoldLimit = 120 * time.Second

// serverPump relays database → application.
func (c *conn) serverPump(r *bufio.Reader) {
	for {
		typ, body, raw, err := readMessage(r)
		if err != nil {
			return
		}
		forward, after := c.onServer(typ, body)
		if after != nil {
			after()
		}
		if !forward {
			c.p.mu.Lock()
			c.closeBoth()
			c.p.mu.Unlock()
			return
		}
		if _, err := c.cw.Write(raw); err != nil {
			return
		}
		if r.Buffered() == 0 {
			if err := c.cw.Flush(); err != nil {
				return
			}
		}
	}
}

type clientAction int

const (
	clientForward clientAction = iota
	clientHold
	clientCall
	clientDrop
)

func (c *conn) newStatement(sql string, simple bool) *Statement {
	p := c.p
	p.seq++
	st := &Statement{Seq: p.seq, Conn: c.id, Sent: time.Now(), SQL: sql, Simple: simple}
	p.statements = append(p.statements, st)
	return st
}

func (c *conn) onClient(typ byte, body []byte) (clientAction, *Trigger) {
	p := c.p
	p.mu.Lock()
	defer p.mu.Unlock()
	m := &buf{b: body}
	switch typ {
	case 'Q':
		// A simple query may hold several statements; the server answers
		// each in turn, and pgjdbc sends the same string as separate
		// statements, so record them separately.
		sql := m.cstring()
		parts := SplitStatements(sql)
		if len(parts) == 0 {
			parts = []string{sql}
		}
		it := pendItem{kind: pendQuery}
		for _, part := range parts {
			it.sts = append(it.sts, c.newStatement(part, true))
		}
		c.pending = append(c.pending, it)
		for _, st := range it.sts {
			if isCommit(st.SQL) {
				return c.beforeCommit(st)
			}
		}
	case 'P':
		name := m.cstring()
		sql := m.cstring()
		n := int(m.int16())
		oids := make([]uint32, 0, max(n, 0))
		for i := 0; i < n; i++ {
			oids = append(oids, uint32(m.int32()))
		}
		ps := &prepared{sql: sql, declared: oids}
		c.stmts[name] = ps
		c.pending = append(c.pending, pendItem{kind: pendParse, ps: ps})
	case 'B':
		portalName := m.cstring()
		stmtName := m.cstring()
		nf := int(m.int16())
		fmts := make([]int16, 0, max(nf, 0))
		for i := 0; i < nf; i++ {
			fmts = append(fmts, m.int16())
		}
		np := int(m.int16())
		params := make([]Param, 0, max(np, 0))
		for i := 0; i < np; i++ {
			var f int16
			switch {
			case nf == 1:
				f = fmts[0]
			case nf > i:
				f = fmts[i]
			}
			l := m.int32()
			if l < 0 {
				params = append(params, Param{Format: f, Null: true})
				continue
			}
			params = append(params, Param{Format: f, Data: m.bytes(int(l))})
		}
		ps := c.stmts[stmtName]
		if ps == nil {
			p.anomaly(c, "bind to unknown statement %q", stmtName)
			ps = &prepared{}
		}
		c.portals[portalName] = &portal{ps: ps, params: params}
		c.endSuspended(portalName)
		c.pending = append(c.pending, pendItem{kind: pendBind})
	case 'D':
		kind := m.byte1()
		name := m.cstring()
		it := pendItem{kind: pendDescribe}
		if kind == 'S' {
			it.ps = c.stmts[name]
		}
		c.pending = append(c.pending, it)
	case 'E':
		name := m.cstring()
		if st := c.suspended[name]; st != nil {
			// The next chunk of a portal read with a fetch size: the same
			// logical statement.
			st.Fetches++
			c.pending = append(c.pending, pendItem{kind: pendExecute, st: st, portal: name})
			break
		}
		pt := c.portals[name]
		if pt == nil {
			p.anomaly(c, "execute of unknown portal %q", name)
			pt = &portal{ps: &prepared{}}
		}
		st := c.newStatement(pt.ps.sql, false)
		st.Params = pt.params
		st.ParamOIDs = paramOIDs(pt.ps, len(pt.params))
		for n, ps := range c.stmts {
			if ps == pt.ps {
				st.Name = n
				break
			}
		}
		c.pending = append(c.pending, pendItem{kind: pendExecute, st: st, ps: pt.ps, portal: name})
		if isCommit(pt.ps.sql) {
			return c.beforeCommit(st)
		}
	case 'C':
		kind := m.byte1()
		name := m.cstring()
		if kind == 'S' {
			delete(c.stmts, name)
		} else {
			delete(c.portals, name)
			c.endSuspended(name)
		}
		c.pending = append(c.pending, pendItem{kind: pendClose})
	case 'S':
		c.pending = append(c.pending, pendItem{kind: pendSync})
	case 'F':
		// A function call (pgjdbc's large-object API, fastpath) carries
		// its own arguments and result outside any statement: it cannot be
		// compared, so the case cannot be judged (as for COPY).
		p.anomaly(c, "the function-call protocol is not recorded")
		c.pending = append(c.pending, pendItem{kind: pendFunction})
	}
	if m.err != nil {
		p.anomaly(c, "malformed client message %q", typ)
	}
	return clientForward, nil
}

// paramOIDs gives the best known type for each parameter: declared by
// Parse, else as described by the server.
func paramOIDs(ps *prepared, n int) []uint32 {
	out := make([]uint32, n)
	for i := range out {
		if i < len(ps.declared) && ps.declared[i] != 0 {
			out[i] = ps.declared[i]
		} else if i < len(ps.described) {
			out[i] = ps.described[i]
		}
	}
	return out
}

var commitRE = regexp.MustCompile(`(?is)^\s*(commit|end)(\s+(work|transaction))?\s*;?\s*$`)

func isCommit(sql string) bool { return commitRE.MatchString(sql) }

// txMatches reports whether a transaction is one a trigger targets. Write
// statements still in flight are classified by their text.
func (c *conn) txMatches(t *Trigger, tx *Tx) bool {
	if tx == nil {
		return false
	}
	p := c.p
	check := func(st *Statement) bool {
		k := Classify(st.SQL, firstTag(st))
		if k != KindWrite && k != KindLock && k != KindDDL {
			return false
		}
		return t.Table == "" || mentionsTable(st.SQL, t.Table)
	}
	for _, seq := range tx.Statements {
		if check(p.statements[seq-1]) {
			return true
		}
	}
	for _, it := range c.pending {
		for _, st := range append([]*Statement{it.st}, it.sts...) {
			if st != nil && st.Tx == 0 && check(st) {
				return true
			}
		}
	}
	return false
}

func firstTag(st *Statement) string {
	if len(st.Tags) > 0 {
		return st.Tags[0]
	}
	return ""
}

func mentionsTable(sql, table string) bool {
	re, err := regexp.Compile(`(?i)\b` + regexp.QuoteMeta(table) + `\b`)
	if err != nil {
		return false
	}
	return re.MatchString(sql)
}

// matchTrigger finds and consumes the first armed trigger for this moment
// and transaction; when it is a call, every further call armed for the
// same moment and transaction is consumed with it (t.also). Caller holds
// p.mu.
func (c *conn) matchTrigger(m Moment, tx *Tx) *Trigger {
	p := c.p
	var first *Trigger
	for _, t := range p.triggers {
		if t.used || t.Moment != m || !c.txMatches(t, tx) {
			continue
		}
		if first != nil && (first.Action != ActionCall || t.Action != ActionCall) {
			continue
		}
		if t.Skip > 0 {
			t.Skip--
			continue
		}
		t.used = true
		t.firedAt = p.seq
		t.conn = c.id
		close(t.fired)
		if first == nil {
			first = t
		} else {
			first.also = append(first.also, t)
		}
	}
	return first
}

func (c *conn) beforeCommit(st *Statement) (clientAction, *Trigger) {
	t := c.matchTrigger(BeforeCommit, c.curTx)
	if t == nil {
		return clientForward, nil
	}
	switch t.Action {
	case ActionHold:
		st.Interference = "held before commit"
		return clientHold, t
	case ActionCall:
		return clientCall, t
	case ActionDrop:
		st.Interference = "connection dropped before the commit reached the database"
		return clientDrop, t
	case ActionDropAck:
		st.Interference = "commit forwarded; its acknowledgement dropped"
		c.dropAck = true
		return clientForward, nil
	}
	return clientForward, nil
}

func (c *conn) front() *pendItem {
	if len(c.pending) == 0 {
		return nil
	}
	return &c.pending[0]
}

func (c *conn) pop() { c.pending = c.pending[1:] }

// onServer updates state for one server message. It returns whether to
// forward it and an optional function to run (without the lock) before
// forwarding.
func (c *conn) onServer(typ byte, body []byte) (forward bool, after func()) {
	p := c.p
	p.mu.Lock()
	defer p.mu.Unlock()
	f := c.front()
	switch typ {
	case '1':
		c.expect(f, pendParse)
	case '2':
		c.expect(f, pendBind)
	case '3':
		c.expect(f, pendClose)
	case 't':
		if f == nil || f.kind != pendDescribe {
			p.anomaly(c, "parameter description without describe")
			break
		}
		m := &buf{b: body}
		n := int(m.int16())
		oids := make([]uint32, 0, max(n, 0))
		for i := 0; i < n; i++ {
			oids = append(oids, uint32(m.int32()))
		}
		if f.ps != nil {
			f.ps.described = oids
		}
	case 'T':
		if f != nil && f.kind == pendDescribe {
			c.pop()
		}
	case 'n':
		c.expect(f, pendDescribe)
	case 'D':
		if f != nil && (f.kind == pendExecute || f.kind == pendQuery) {
			f.current().Rows++
		}
	case 'C', 'I':
		tag := ""
		if typ == 'C' {
			m := &buf{b: body}
			tag = m.cstring()
		}
		if f == nil || (f.kind != pendExecute && f.kind != pendQuery) {
			p.anomaly(c, "command completion %q without a statement", tag)
			break
		}
		st := f.current()
		if f.kind == pendExecute {
			c.pop()
			if st.Fetches > 0 {
				// The last chunk's tag counts only its own rows.
				tag = totalTag(tag, st.Rows)
				delete(c.suspended, f.portal)
				st.suspended = false
			}
		} else {
			if f.cur >= len(f.sts) {
				p.anomaly(c, "more answers than statements in a simple query")
			}
			f.cur++
		}
		return c.completed(st, tag, nil)
	case 's':
		if f == nil || f.kind != pendExecute {
			p.anomaly(c, "portal suspended without execute")
			break
		}
		st := f.st
		c.pop()
		if !st.suspended {
			st.suspended = true
			st.Fetches++
			c.suspended[f.portal] = st
			c.assign(st)
		}
		return true, nil
	case 'E':
		e := parseError(body)
		if f == nil {
			// Connection-level error (for example during startup or a
			// FATAL shutdown); not tied to a statement.
			break
		}
		if f.kind == pendQuery {
			// The server abandons the rest of the string.
			st := f.current()
			for _, rest := range f.sts[min(f.cur+1, len(f.sts)):] {
				rest.Skipped = true
			}
			f.cur = len(f.sts)
			fwd, after := c.completed(st, "", &e)
			for _, rest := range f.sts {
				if rest.Skipped {
					c.assign(rest)
				}
			}
			return fwd, after
		}
		// Extended protocol: the server skips everything up to Sync.
		var failed *Statement
		var parseSQL string
		for len(c.pending) > 0 && c.pending[0].kind != pendSync {
			it := c.pending[0]
			c.pop()
			switch it.kind {
			case pendExecute:
				if failed == nil {
					failed = it.st
				} else {
					it.st.Skipped = true
					c.assign(it.st)
				}
			case pendParse:
				if failed == nil && parseSQL == "" && it.ps != nil {
					parseSQL = it.ps.sql
				}
			}
		}
		if failed == nil {
			// A Parse or Describe failed with no Execute behind it (for
			// example pgx preparing a statement). Record it: the app saw
			// a database error.
			failed = c.newStatement(parseSQL, false)
		}
		return c.completed(failed, "", &e)
	case 'Z':
		status := byte('I')
		if len(body) > 0 {
			status = body[0]
		}
		for len(c.pending) > 0 {
			it := c.pending[0]
			c.pop()
			if it.kind == pendExecute {
				it.st.Skipped = true
				c.assign(it.st)
			}
			if it.kind == pendQuery {
				for _, st := range it.sts {
					if len(st.Tags) == 0 && st.ErrCode == "" && !st.Skipped {
						c.p.anomaly(c, "no answer for statement %q of a simple query", st.SQL)
					}
				}
			}
			if it.kind == pendSync || it.kind == pendQuery || it.kind == pendFunction {
				break
			}
		}
		c.reconcile(status)
	case 'V':
		c.expect(f, pendFunction)
	case 'G', 'H', 'W':
		p.anomaly(c, "COPY is not recorded")
	}
	return true, nil
}

func (c *conn) expect(f *pendItem, k pendKind) {
	if f == nil || f.kind != k {
		c.p.anomaly(c, "unexpected server answer (wanted kind %d)", k)
		return
	}
	c.pop()
}

var (
	isoRE      = regexp.MustCompile(`(?i)isolation\s+level\s+(serializable|repeatable\s+read|read\s+committed|read\s+uncommitted)`)
	readOnlyRE = regexp.MustCompile(`(?i)\bread\s+only\b`)
	readWrite  = regexp.MustCompile(`(?i)\bread\s+write\b`)
	sessionRE  = regexp.MustCompile(`(?i)^\s*set\s+session\s+characteristics\s+as\s+transaction\b`)
	setTxRE    = regexp.MustCompile(`(?i)^\s*set\s+transaction\b`)
	savepointR = regexp.MustCompile(`(?i)^\s*(rollback|abort)\s+(work\s+|transaction\s+)?to\b`)
)

func isolationOf(sql string) string {
	m := isoRE.FindStringSubmatch(sql)
	if m == nil {
		return ""
	}
	return strings.Join(strings.Fields(strings.ToLower(m[1])), " ")
}

// completed records a statement's answer and tracks transactions.
func (c *conn) completed(st *Statement, tag string, e *pgError) (bool, func()) {
	p := c.p
	if e != nil {
		st.ErrCode = e.Code
		st.ErrMessage = e.Message
	} else {
		st.Tags = append(st.Tags, tag)
	}
	verb := strings.ToUpper(firstWord(tag))
	forward := true
	var after func()
	switch {
	case e != nil:
		c.assign(st)
		if c.curTx != nil {
			c.curTx.failed = true
		}
	case verb == "BEGIN" || tag == "START TRANSACTION":
		if c.curTx != nil {
			p.anomaly(c, "BEGIN inside a transaction")
			c.assign(st)
			break
		}
		c.endImplicit()
		p.nextTx++
		tx := &Tx{ID: p.nextTx, Conn: c.id, BeginSeq: st.Seq, Isolation: c.isolation(), ReadOnly: c.sessionRO}
		if iso := isolationOf(st.SQL); iso != "" {
			tx.Isolation = iso
		}
		if readOnlyRE.MatchString(st.SQL) {
			tx.ReadOnly = true
		} else if readWrite.MatchString(st.SQL) {
			tx.ReadOnly = false
		}
		p.txs = append(p.txs, tx)
		c.curTx = tx
		c.assign(st)
	case (verb == "COMMIT" || verb == "ROLLBACK") && !savepointR.MatchString(st.SQL):
		tx := c.curTx
		c.assign(st)
		if tx == nil {
			break // COMMIT outside a transaction: a warning, no effect
		}
		tx.Outcome = OutcomeCommit
		if verb == "ROLLBACK" {
			tx.Outcome = OutcomeRollback
		}
		c.curTx = nil
		if c.dropAck {
			// The database has answered; the application will not hear.
			c.dropAck = false
			forward = false
		}
		if t := c.matchTrigger(AfterEnd, tx); t != nil {
			outcome := tx.Outcome
			switch t.Action {
			case ActionCall:
				after = func() { t.call(context.Background(), outcome) }
			case ActionHold:
				after = func() {
					select {
					case <-t.release:
					case <-time.After(c.p.HoldLimit):
						c.p.mu.Lock()
						c.p.anomaly(c, "a held transaction end was released after %s without an explicit release (timeouts.holdLimit)", c.p.HoldLimit)
						c.p.mu.Unlock()
					}
				}
			}
		}
	case verb == "PREPARE" && strings.HasPrefix(strings.ToUpper(tag), "PREPARE TRANSACTION"):
		tx := c.curTx
		c.assign(st)
		if tx != nil {
			tx.Outcome = OutcomePrepared
			c.curTx = nil
		}
	case verb == "SET":
		c.assign(st)
		switch {
		case sessionRE.MatchString(st.SQL):
			if iso := isolationOf(st.SQL); iso != "" {
				c.sessionIso = iso
			}
			if readOnlyRE.MatchString(st.SQL) {
				c.sessionRO = true
			} else if readWrite.MatchString(st.SQL) {
				c.sessionRO = false
			}
		case setTxRE.MatchString(st.SQL) && c.curTx != nil:
			if iso := isolationOf(st.SQL); iso != "" {
				c.curTx.Isolation = iso
			}
			if readOnlyRE.MatchString(st.SQL) {
				c.curTx.ReadOnly = true
			}
		}
	default:
		c.assign(st)
	}
	return forward, after
}

// assign puts a finished statement in the current transaction or, when
// there is none, in the implicit transaction that lasts until the next
// Sync: a pipelined batch of autocommit statements commits or rolls back
// as one.
func (c *conn) assign(st *Statement) {
	if st.Tx != 0 {
		return
	}
	p := c.p
	if c.curTx != nil {
		st.Tx = c.curTx.ID
		c.curTx.Statements = append(c.curTx.Statements, st.Seq)
		return
	}
	k := Classify(st.SQL, firstTag(st))
	if k == KindTx || k == KindHousekeeping {
		return
	}
	if c.implicit == nil {
		p.nextTx++
		c.implicit = &Tx{ID: p.nextTx, Conn: c.id, BeginSeq: st.Seq, Implicit: true, Isolation: c.isolation(), ReadOnly: c.sessionRO}
		p.txs = append(p.txs, c.implicit)
	}
	c.implicit.Statements = append(c.implicit.Statements, st.Seq)
	st.Tx = c.implicit.ID
	if st.Skipped || st.ErrCode != "" {
		c.implicit.failed = true
	}
}

// defaultIsolation is PostgreSQL's default_transaction_isolation. The
// oracle's containers do not change it.
const defaultIsolation = "read committed"

func (c *conn) isolation() string {
	if c.sessionIso != "" {
		return c.sessionIso
	}
	return defaultIsolation
}

// endSuspended finishes a portal that was read in chunks and is now
// closed or rebound before its last row.
func (c *conn) endSuspended(portal string) {
	st := c.suspended[portal]
	if st == nil {
		return
	}
	delete(c.suspended, portal)
	st.suspended = false
	st.Partial = true
	st.Tags = append(st.Tags, fmt.Sprintf("SELECT %d", st.Rows))
}

// totalTag rewrites a SELECT or FETCH tag to count every row the portal
// returned across its chunks.
func totalTag(tag string, rows int) string {
	f := strings.Fields(tag)
	if len(f) == 2 && (f[0] == "SELECT" || f[0] == "FETCH") {
		return fmt.Sprintf("%s %d", f[0], rows)
	}
	return tag
}

// endImplicit closes the implicit transaction at a Sync boundary.
func (c *conn) endImplicit() {
	if c.implicit == nil {
		return
	}
	c.implicit.Outcome = OutcomeCommit
	if c.implicit.failed {
		c.implicit.Outcome = OutcomeRollback
	}
	c.implicit = nil
}

// reconcile checks the server's own transaction status against ours.
func (c *conn) reconcile(status byte) {
	c.endImplicit()
	switch status {
	case 'I':
		if c.curTx != nil {
			c.p.anomaly(c, "server idle but transaction %d still open", c.curTx.ID)
			c.curTx.Outcome = OutcomeRollback
			if !c.curTx.failed {
				c.curTx.Outcome = "ended-unexplained"
			}
			c.curTx = nil
		}
	case 'T', 'E':
		if c.curTx == nil {
			c.p.anomaly(c, "server in a transaction the proxy did not see begin")
		}
	}
}

// finish closes the books on a connection that has ended.
func (c *conn) finish() {
	var unanswered []*Statement
	for _, it := range c.pending {
		if it.kind == pendQuery {
			unanswered = append(unanswered, it.sts...)
		} else if it.st != nil {
			unanswered = append(unanswered, it.st)
		}
	}
	for _, st := range unanswered {
		it := struct{ st *Statement }{st}
		if it.st.Tx == 0 && len(it.st.Tags) == 0 && it.st.ErrCode == "" {
			it.st.Incomplete = true
			for _, tx := range []*Tx{c.curTx, c.implicit} {
				if tx != nil {
					it.st.Tx = tx.ID
					tx.Statements = append(tx.Statements, it.st.Seq)
					break
				}
			}
		}
	}
	c.pending = nil
	for _, tx := range []*Tx{c.curTx, c.implicit} {
		if tx != nil {
			tx.Outcome = OutcomeDisconnected
		}
	}
	c.curTx, c.implicit = nil, nil
}

func firstWord(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t\n"); i >= 0 {
		return s[:i]
	}
	return s
}
