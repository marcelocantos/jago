// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"context"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// PrintStream is java.io.PrintStream over a Go writer.
type PrintStream struct {
	Object
	mu  sync.Mutex
	w   *bufio.Writer
	raw io.Writer
}

// NewPrintStream wraps a writer. Output is buffered; Flush writes it.
func NewPrintStream(w io.Writer) *PrintStream {
	p := &PrintStream{w: bufio.NewWriterSize(w, 1<<16), raw: w}
	p.SetSelf(p)
	return p
}

// SystemOut is System.out and SystemErr is System.err.
var (
	SystemOut = NewPrintStream(os.Stdout)
	SystemErr = NewPrintStream(os.Stderr)
)

// Flush writes buffered standard output and error.
func Flush() {
	SystemOut.Flush()
	SystemErr.Flush()
}

// Flush is PrintStream.flush.
func (p *PrintStream) Flush() {
	p.mu.Lock()
	defer p.mu.Unlock()
	_ = p.w.Flush()
}

func (p *PrintStream) write(s string, newline bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if s == NullString {
		s = "null"
	}
	writeJavaText(p.w, s)
	if newline {
		_ = p.w.WriteByte('\n')
	}
	if p == SystemErr || (p == SystemOut && outImmediate.Load()) {
		_ = p.w.Flush()
	}
}

// outImmediate is set by a long-running program (a generated service):
// see StandardOutImmediate.
var outImmediate atomic.Bool

// StandardOutImmediate makes every write to System.out reach the
// process's standard output at once, as the JVM's does (measured: JDK
// 21 on a pipe, a print without a newline is readable before the next
// write). A batch program keeps the buffer and flushes at exit; a
// service, which is stopped rather than exiting, must not hold its
// output.
func StandardOutImmediate() {
	outImmediate.Store(true)
	SystemOut.Flush()
}

// writeJavaText writes a String as the JVM encodes it in UTF-8: an
// unpaired surrogate becomes '?'.
func writeJavaText(w *bufio.Writer, s string) {
	if isASCII(s) || !strings.Contains(s, "\xED") {
		_, _ = w.WriteString(s)
		return
	}
	for i := 0; i < len(s); {
		r, n := decodeUnit(s[i:])
		if r >= 0xD800 && r <= 0xDFFF {
			_ = w.WriteByte('?')
		} else {
			_, _ = w.WriteString(s[i : i+n])
		}
		i += n
	}
}

// Println is println().
func (p *PrintStream) Println() { p.write("", true) }

// PrintlnString is println(String).
func (p *PrintStream) PrintlnString(s string) { p.write(s, true) }

// PrintlnObject is println(Object): String.valueOf.
func (p *PrintStream) PrintlnObject(x any) { p.write(Str(x), true) }

// PrintlnInt is println(int).
func (p *PrintStream) PrintlnInt(v int32) { p.write(IntToString(v), true) }

// PrintlnLong is println(long).
func (p *PrintStream) PrintlnLong(v int64) { p.write(LongToString(v), true) }

// PrintlnChar is println(char).
func (p *PrintStream) PrintlnChar(v uint16) { p.write(CharToString(v), true) }

// PrintlnBoolean is println(boolean).
func (p *PrintStream) PrintlnBoolean(v bool) { p.write(BooleanToString(v), true) }

// PrintlnDouble is println(double).
func (p *PrintStream) PrintlnDouble(v float64) { p.write(DoubleToString(v), true) }

// PrintlnFloat is println(float).
func (p *PrintStream) PrintlnFloat(v float32) { p.write(FloatToString(v), true) }

// PrintlnChars is println(char[]).
func (p *PrintStream) PrintlnChars(v []uint16) { p.write(StringValueOfChars(v), true) }

// PrintString is print(String).
func (p *PrintStream) PrintString(s string) { p.write(s, false) }

// PrintObject is print(Object).
func (p *PrintStream) PrintObject(x any) { p.write(Str(x), false) }

// PrintInt is print(int).
func (p *PrintStream) PrintInt(v int32) { p.write(IntToString(v), false) }

// PrintLong is print(long).
func (p *PrintStream) PrintLong(v int64) { p.write(LongToString(v), false) }

// PrintChar is print(char).
func (p *PrintStream) PrintChar(v uint16) { p.write(CharToString(v), false) }

// PrintBoolean is print(boolean).
func (p *PrintStream) PrintBoolean(v bool) { p.write(BooleanToString(v), false) }

// PrintDouble is print(double).
func (p *PrintStream) PrintDouble(v float64) { p.write(DoubleToString(v), false) }

// PrintFloat is print(float).
func (p *PrintStream) PrintFloat(v float32) { p.write(FloatToString(v), false) }

// PrintChars is print(char[]).
func (p *PrintStream) PrintChars(v []uint16) { p.write(StringValueOfChars(v), false) }

// Printf is printf(String, Object...) and format(String, Object...).
func (p *PrintStream) Printf(format string, args []any) *PrintStream {
	needEnglishDefault("PrintStream.printf")
	f := &Formatter{out: func(s string) { p.write(s, false) }}
	f.format(format, args)
	return p
}

// CurrentTimeMillis is System.currentTimeMillis.
func CurrentTimeMillis() int64 {
	nondeterministic("System.currentTimeMillis")
	return time.Now().UnixMilli()
}

var nanoBase = time.Now()

// NanoTime is System.nanoTime.
func NanoTime() int64 {
	nondeterministic("System.nanoTime")
	return int64(time.Since(nanoBase))
}

// SystemExit is System.exit.
func SystemExit(status int32) {
	Flush()
	os.Exit(int(status))
}

// LineSeparator is System.lineSeparator.
func LineSeparator() string { return "\n" }

// SystemGetenv is System.getenv(String).
func SystemGetenv(name string) string {
	ProcessDefault("an environment variable")
	v, ok := os.LookupEnv(argString(name))
	if !ok {
		return NullString
	}
	return FromGo(v)
}

// SystemGetProperty is System.getProperty(String) for the few
// properties with a fixed meaning here.
func SystemGetProperty(name string) string {
	ProcessDefault("a system property")
	switch argString(name) {
	case "line.separator":
		return "\n"
	case "file.separator":
		return "/"
	case "path.separator":
		return ":"
	case "user.dir":
		if d, err := os.Getwd(); err == nil {
			return FromGo(d)
		}
	}
	return NullString
}

// SystemGetPropertyDefault is System.getProperty(String, String).
func SystemGetPropertyDefault(name, def string) string {
	if v := SystemGetProperty(name); v != NullString {
		return v
	}
	return def
}

// Thread is the logical-thread token (docs/design/encoding.md): what
// Java binds to the current thread. Translated code that can observe
// thread-bound state takes one as its first parameter. A token belongs
// to one goroutine at a time. It is also java.lang.Thread: a thread
// the program starts is a goroutine running with its own token
// (thread.go).
type Thread struct {
	Object
	ctx         context.Context
	slots       map[any]any  // same:ok: keyed by ThreadLocal pointers
	scoped      *scopedFrame // the ScopedValue bindings in force (scoped.go)
	interrupted atomic.Bool
	name        string
	id          int64

	// running marks a token made for a goroutine that already runs
	// (main, a request): such a thread is alive without being started.
	running bool
	// workflow marks a thread that runs a Temporal workflow's code
	// (BindWorkflow): the clock, randomness and new threads fail on it.
	workflow bool
	// For threads the program creates.
	target  Runnable
	daemon  bool
	imu     sync.Mutex // guards started, done and wake
	started bool
	done    chan struct{} // closed when run() has returned
	wake    chan struct{} // closed by interrupt()
}

var threadSeq atomic.Int64

// NewThread creates the token for a new logical thread. ctx carries
// request cancellation, which is separate from thread identity.
func NewThread(ctx context.Context, name string) *Thread {
	t := &Thread{running: true}
	t.SetSelf(t)
	t.init(ctx, name)
	return t
}

func (t *Thread) init(ctx context.Context, name string) {
	if ctx == nil {
		ctx = context.Background()
	}
	t.ctx, t.slots, t.name, t.id = ctx, map[any]any{}, name, threadSeq.Add(1) // same:ok
}

// Context returns the request's context.
func (t *Thread) Context() context.Context { return t.ctx }

// WithContext returns the same logical thread seen with another
// context: thread-bound state is shared, not copied.
func (t *Thread) SetContext(ctx context.Context) { t.ctx = ctx }

// Get returns the thread-bound value for key, or nil.
func (t *Thread) Get(key any) any { return t.slots[key] }

// Lookup returns the thread-bound value for key and whether one is
// bound.
func (t *Thread) Lookup(key any) (any, bool) {
	v, ok := t.slots[key]
	return v, ok
}

// Set binds a value to the thread.
func (t *Thread) Set(key, value any) { t.slots[key] = value }

// Remove unbinds a key.
func (t *Thread) Remove(key any) { delete(t.slots, key) }

// GetName is Thread.getName.
func (t *Thread) GetName() string { return t.name }

// SetName is Thread.setName.
func (t *Thread) SetName(name string) { t.name = argString(name) }

// GetId is Thread.getId.
func (t *Thread) GetId() int64 { return t.id }

// IsInterrupted is Thread.isInterrupted.
func (t *Thread) IsInterrupted() bool { return t.interrupted.Load() }

// Interrupted is the static Thread.interrupted: reads and clears.
func (t *Thread) Interrupted() bool { return t.interrupted.Swap(false) }

// ThreadSleep is Thread.sleep: it ends early with an
// InterruptedException when the thread is interrupted or its context
// is cancelled.
func ThreadSleep(t *Thread, millis int64) {
	nondeterministic("Thread.sleep")
	if millis < 0 {
		panic(NewIllegalArgumentException("timeout value is negative"))
	}
	if t.interrupted.Swap(false) {
		panic(New1((*InterruptedException).InitM, "sleep interrupted"))
	}
	timer := time.NewTimer(time.Duration(millis) * time.Millisecond)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-t.wakeCh():
		t.interrupted.Store(false)
		panic(New1((*InterruptedException).InitM, "sleep interrupted"))
	case <-t.ctx.Done():
		panic(New1((*InterruptedException).InitM, "sleep interrupted"))
	}
}

// ThreadLocal is java.lang.ThreadLocal: a key into the token's slots.
type ThreadLocal struct {
	Object
	initial Supplier
}

// NewThreadLocal is `new ThreadLocal<>()`.
func NewThreadLocal() *ThreadLocal {
	l := &ThreadLocal{}
	l.SetSelf(l)
	return l
}

// ThreadLocalWithInitial is ThreadLocal.withInitial.
func ThreadLocalWithInitial(s Supplier) *ThreadLocal {
	l := NewThreadLocal()
	l.initial = s
	return l
}

// Get is ThreadLocal.get.
func (l *ThreadLocal) Get(th *Thread) any {
	if v, ok := th.slots[l]; ok {
		return v
	}
	var v any
	if l.initial != nil {
		v = l.initial()
	}
	th.slots[l] = v
	return v
}

// Set is ThreadLocal.set.
func (l *ThreadLocal) Set(th *Thread, v any) { th.slots[l] = v }

// Remove is ThreadLocal.remove.
func (l *ThreadLocal) Remove(th *Thread) { delete(th.slots, l) }

// ClassInit is the initialisation state of one class (JLS 12.4.2):
// lazy, run once, re-entrant for the goroutine that is running it,
// and blocking for any other.
type ClassInit struct {
	state atomic.Int32 // 0 not started, 1 running, 2 done, 3 failed
	mu    sync.Mutex
	owner atomic.Int64
	// failure is what a later use of a class whose initialiser failed
	// sees as the cause of its NoClassDefFoundError: an
	// ExceptionInInitializerError made once, when the initialiser
	// failed, with the message HotSpot gives it.
	failure *ExceptionInInitializerError
}

const (
	initNone int32 = iota
	initRunning
	initDone
	initFailed
)

// Done reports whether initialisation has completed normally. It is
// the fast path generated code tests first.
func (c *ClassInit) Done() bool { return c.state.Load() == initDone }

// Run runs the initialiser unless it has run, is running on this
// goroutine, or failed.
func (c *ClassInit) Run(class string, init func()) {
	switch c.state.Load() {
	case initDone:
		return
	case initRunning:
		if c.owner.Load() == goroutineID() {
			return // recursive request by the initialising thread
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	switch c.state.Load() {
	case initDone:
		return
	case initFailed:
		e := New1((*NoClassDefFoundError).InitM, "Could not initialize class "+class)
		if c.failure != nil {
			e.cause, e.causeSet = c.failure, true
		}
		panic(e.Self())
	}
	c.owner.Store(goroutineID())
	c.state.Store(initRunning)
	defer func() {
		if r := recover(); r != nil {
			c.state.Store(initFailed)
			c.owner.Store(0)
			t := Caught(r)
			if t == nil {
				panic(r)
			}
			c.failure = initFailure(t)
			if _, isError := t.Self().(interface{ As_Error() *Error }); isError {
				panic(r)
			}
			panic(New1((*ExceptionInInitializerError).InitC, t).Self())
		}
	}()
	init()
	c.state.Store(initDone)
	c.owner.Store(0)
}

// initFailure is the ExceptionInInitializerError a later use of the
// class gets as the cause of its NoClassDefFoundError. HotSpot builds
// it from the failure's class and its stored message, not
// getMessage(): `Exception java.lang.IllegalStateException: boom [in
// thread "main"]`. A NullPointerException with a helpful message has
// none stored (the JVM computes that text on demand), so it names
// only its class.
func initFailure(t Throwable) *ExceptionInInitializerError {
	var b strings.Builder
	b.WriteString("Exception " + GetClass(t.Self()).name)
	msg := t.GetMessage()
	_, isNPE := t.Self().(interface{ As_NullPointerException() *NullPointerException })
	if msg != NullString && !(isNPE && strings.HasPrefix(msg, "Cannot ")) {
		b.WriteString(": " + msg)
	}
	b.WriteString(` [in thread "` + CurrentThread().GetName() + `"]`)
	e := New1((*ExceptionInInitializerError).InitM, b.String())
	return e
}

// goroutineID identifies the running goroutine. Go hides it on
// purpose; class initialisation needs it for the one case Java
// defines by thread identity (recursive initialisation), and only on
// the slow path while a class is still initialising.
func goroutineID() int64 {
	var buf [64]byte
	n := runtime.Stack(buf[:], false)
	s := strings.TrimPrefix(string(buf[:n]), "goroutine ")
	if i := strings.IndexByte(s, ' '); i > 0 {
		id, _ := strconv.ParseInt(s[:i], 10, 64)
		return id
	}
	return -1
}
