// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"os"
	"reflect"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// Threads. A Java thread is a goroutine running with its own token.
// The token reaches translated code as a parameter; code that is
// handed to another thread as a plain func (a Runnable given to an
// executor) cannot receive it that way, so the goroutines this
// package starts are also bound to their tokens in a registry, and
// such code asks the registry (Cur).

var (
	bound     sync.Map // goroutine id → *Thread
	boundEver atomic.Int32
	// multi is set once a second token has been bound: until then the
	// token in hand is the only one there can be, and Cur is free.
	multi atomic.Bool
)

// Bind binds a token to the running goroutine until unbind is called.
// Runtime packs that run translated code on goroutines of their own
// bind the token they pass, so that funcs created on one thread and
// run on another see the right one.
func Bind(th *Thread) (unbind func()) {
	id := goroutineID()
	prev, had := bound.Swap(id, th)
	if boundEver.Add(1) > 1 {
		multi.Store(true)
	}
	return func() {
		if had {
			bound.Store(id, prev)
		} else {
			bound.Delete(id)
		}
	}
}

// Cur returns the token of the running goroutine: the one bound to
// it, or th (the token the code was created with) when none is.
func Cur(th *Thread) *Thread {
	if !multi.Load() {
		return th
	}
	if t, ok := bound.Load(goroutineID()); ok {
		return t.(*Thread)
	}
	return th
}

// BindWorkflow binds th to the running goroutine as Bind does and
// marks it as running a Temporal workflow's code (rt/temporal.Run):
// until unbind is called, the system clock, randomness, sleeping and
// starting threads fail on it with a named fault that translated code
// cannot catch. jago refuses these calls in a workflow's closure
// statically (docs/design/temporal.md section 5); this is the check
// behind that list, so a gap in it is a named failure and never a
// workflow that replays differently.
func BindWorkflow(th *Thread) (unbind func()) {
	th.workflow = true
	workflowThreads.Add(1)
	u := Bind(th)
	return func() {
		u()
		workflowThreads.Add(-1)
	}
}

// workflowThreads counts the threads BindWorkflow has bound: while it
// is zero, nondeterministic costs one atomic load.
var workflowThreads atomic.Int32

// nondeterministic panics when the running goroutine runs a Temporal
// workflow's code. The panic is a Go value, not a Java exception, so no
// catch in translated code takes it; the Go SDK fails the workflow
// task with it, and the workflow waits, as for any workflow fault.
func nondeterministic(what string) {
	if workflowThreads.Load() == 0 {
		return
	}
	if t, ok := bound.Load(goroutineID()); ok && t.(*Thread).workflow {
		panic(NondeterministicCall{What: what})
	}
}

// NondeterministicCall is the fault nondeterministic raises.
type NondeterministicCall struct{ What string }

func (n NondeterministicCall) Error() string {
	return "rt/java: " + n.What + " on a Temporal workflow thread: workflow code must be deterministic (docs/design/temporal.md section 5)"
}

// CurrentThread returns the token bound to the running goroutine. It
// serves code the runtime calls without a token (a toString that
// takes a lock). On a goroutine nothing was bound to, it returns a
// fresh token each time: bind tokens to avoid that.
func CurrentThread() *Thread {
	if t, ok := bound.Load(goroutineID()); ok {
		return t.(*Thread)
	}
	return NewThread(nil, "unbound")
}

var threadClass = jdkClass("java.lang.Thread", KindClass)

func (t *Thread) Class_() *Class     { return threadClass }
func (t *Thread) As_Thread() *Thread { return t }

var threadNumber atomic.Int32

func nextThreadName() string { return "Thread-" + IntToString(threadNumber.Add(1)-1) }

// Init0 is `new Thread()`; the Init methods are java.lang.Thread's
// constructors, for `new Thread(...)` and for subclasses.
func (t *Thread) Init0() { t.init(nil, nextThreadName()) }

// InitR is `new Thread(Runnable)`.
func (t *Thread) InitR(r Runnable) {
	t.init(nil, nextThreadName())
	t.target = r
}

// InitRN is `new Thread(Runnable, String)`.
func (t *Thread) InitRN(r Runnable, name string) {
	t.init(nil, argNamedValue(name))
	t.target = r
}

// InitN is `new Thread(String)`.
func (t *Thread) InitN(name string) { t.init(nil, argNamedValue(name)) }

func argNamedValue(name string) string {
	if name == NullString {
		panic(NewNullPointerException("name cannot be null"))
	}
	return name
}

// Run is Thread.run: the target's run. A subclass overrides it.
func (t *Thread) Run() {
	if t.target != nil {
		t.target()
	}
}

// live counts the started threads that are not daemons: the process
// ends when main has returned and none is left.
var live struct {
	mu sync.Mutex
	n  int
	c  *sync.Cond
}

func init() { live.c = sync.NewCond(&live.mu) }

func liveAdd(d int) {
	live.mu.Lock()
	live.n += d
	if live.n == 0 {
		live.c.Broadcast()
	}
	live.mu.Unlock()
}

func liveWait() {
	live.mu.Lock()
	for live.n > 0 {
		live.c.Wait()
	}
	live.mu.Unlock()
}

// Start is Thread.start.
func (t *Thread) Start() {
	nondeterministic("Thread.start")
	t.imu.Lock()
	if t.started {
		t.imu.Unlock()
		panic(New0((*IllegalThreadStateException).Init0))
	}
	t.started = true
	t.done = make(chan struct{})
	daemon := t.daemon
	t.imu.Unlock()
	if !daemon {
		liveAdd(1)
	}
	run := func() {
		if r, ok := t.Self().(interface{ Run() }); ok {
			r.Run()
			return
		}
		t.Run()
	}
	go func() {
		unbind := Bind(t)
		defer func() {
			r := recover()
			if r != nil {
				uncaught(t, r)
			}
			unbind()
			close(t.done)
			if !daemon {
				liveAdd(-1)
			}
		}()
		run()
	}()
}

// uncaught reports a throwable that ended a thread, as the default
// uncaught-exception handler does. A Go panic that is not a Java
// throwable ends the process.
func uncaught(t *Thread, r any) {
	th := Caught(r)
	if th == nil {
		Flush()
		panic(r)
	}
	SystemErr.Flush()
	w := bufio.NewWriter(os.Stderr)
	writeTrace(w, th, "Exception in thread \""+t.name+"\" ")
	w.Flush()
}

// IsAlive is Thread.isAlive.
func (t *Thread) IsAlive() bool {
	t.imu.Lock()
	done := t.done
	t.imu.Unlock()
	if done == nil {
		return t.running
	}
	select {
	case <-done:
		return false
	default:
		return true
	}
}

// SetDaemon is Thread.setDaemon.
func (t *Thread) SetDaemon(on bool) {
	t.imu.Lock()
	defer t.imu.Unlock()
	if t.started {
		panic(New0((*IllegalThreadStateException).Init0))
	}
	t.daemon = on
}

// IsDaemon is Thread.isDaemon.
func (t *Thread) IsDaemon() bool { return t.daemon }

// Join is Thread.join(): cur is the calling thread.
func (t *Thread) Join(cur *Thread) { t.JoinMillis(cur, 0) }

// JoinMillis is Thread.join(long).
func (t *Thread) JoinMillis(cur *Thread, millis int64) {
	if millis < 0 {
		panic(NewIllegalArgumentException("timeout value is negative"))
	}
	t.imu.Lock()
	done := t.done
	t.imu.Unlock()
	checkInterrupt(cur)
	if done == nil {
		return
	}
	var timeout <-chan time.Time
	if millis > 0 {
		timer := time.NewTimer(time.Duration(millis) * time.Millisecond)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-done:
	case <-timeout:
	case <-cur.wakeCh():
		cur.interrupted.Store(false)
		panic(New0((*InterruptedException).Init0))
	}
}

// Interrupt is Thread.interrupt: it sets the flag and wakes the
// thread from a blocking call.
func (t *Thread) Interrupt() {
	t.imu.Lock()
	t.interrupted.Store(true)
	if t.wake != nil {
		close(t.wake)
		t.wake = nil
	}
	t.imu.Unlock()
}

var closedCh = func() chan struct{} { c := make(chan struct{}); close(c); return c }()

// wakeCh is ready when the thread has been interrupted.
func (t *Thread) wakeCh() <-chan struct{} {
	t.imu.Lock()
	defer t.imu.Unlock()
	if t.interrupted.Load() {
		return closedCh
	}
	if t.wake == nil {
		t.wake = make(chan struct{})
	}
	return t.wake
}

// checkInterrupt throws InterruptedException when the flag is set, as
// a blocking method does on entry.
func checkInterrupt(t *Thread) {
	if t.interrupted.Swap(false) {
		panic(New0((*InterruptedException).Init0))
	}
}

// ThreadYield is Thread.yield.
func ThreadYield() { runtime.Gosched() }

// ThreadOnSpinWait is Thread.onSpinWait.
func ThreadOnSpinWait() { runtime.Gosched() }

// RunMainThread is RunMain for a main method that takes the token: it
// creates the main thread's token and binds it.
func RunMainThread(main func(th *Thread)) {
	th := NewThread(nil, "main")
	defer Bind(th)()
	RunMain(func() { main(th) })
}

// Monitors.

// rlock is a lock owned by a logical thread and re-entrant for it:
// the core of object monitors and of ReentrantLock. Waiting for it
// can be timed and interrupted.
type rlock struct {
	mu       sync.Mutex
	owner    *Thread
	count    int32
	released chan struct{} // closed when the lock becomes free; nil when nobody waits
}

// acquire takes the lock count times. d < 0 waits without limit,
// d == 0 only tries; it reports whether the lock was taken. When
// interruptible, an interrupt ends the wait with InterruptedException.
func (l *rlock) acquire(th *Thread, count int32, d time.Duration, interruptible bool) bool {
	var deadline <-chan time.Time
	for {
		l.mu.Lock()
		if l.owner == nil || l.owner == th {
			l.owner = th
			l.count += count
			l.mu.Unlock()
			return true
		}
		if d == 0 {
			l.mu.Unlock()
			return false
		}
		if l.released == nil {
			l.released = make(chan struct{})
		}
		ch := l.released
		l.mu.Unlock()
		if d > 0 && deadline == nil {
			nondeterministic("a timed wait for a lock")
			timer := time.NewTimer(d)
			defer timer.Stop()
			deadline = timer.C
		}
		var wake <-chan struct{}
		if interruptible {
			wake = th.wakeCh()
		}
		select {
		case <-ch:
		case <-deadline:
			return false
		case <-wake:
			th.interrupted.Store(false)
			panic(New0((*InterruptedException).Init0))
		}
	}
}

// freeLocked marks the lock free and wakes the threads waiting for
// it. l.mu is held.
func (l *rlock) freeLocked() {
	l.owner, l.count = nil, 0
	if l.released != nil {
		close(l.released)
		l.released = nil
	}
}

// release undoes one acquisition; it reports false when th is not the
// owner.
func (l *rlock) release(th *Thread) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.owner != th {
		return false
	}
	if l.count--; l.count == 0 {
		l.freeLocked()
	}
	return true
}

func (l *rlock) heldBy(th *Thread) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.owner == th
}

// waitSet is the threads waiting on a monitor or a Condition. It is
// guarded by the lock's mu.
type waitSet struct{ waiters []chan struct{} }

// await releases the lock, waits to be signalled (or for d, when
// d > 0, or for an interrupt), and takes the lock again. It reports
// whether the thread was signalled; ok is false when th does not own
// the lock.
func (l *rlock) await(th *Thread, ws *waitSet, d time.Duration, interruptible bool) (signalled, ok bool) {
	l.mu.Lock()
	if l.owner != th {
		l.mu.Unlock()
		return false, false
	}
	if interruptible && th.interrupted.Swap(false) {
		l.mu.Unlock()
		panic(New0((*InterruptedException).Init0))
	}
	ch := make(chan struct{})
	ws.waiters = append(ws.waiters, ch)
	saved := l.count
	l.freeLocked()
	l.mu.Unlock()

	var timeout <-chan time.Time
	if d > 0 {
		nondeterministic("a timed wait")
		timer := time.NewTimer(d)
		defer timer.Stop()
		timeout = timer.C
	}
	var wake <-chan struct{}
	if interruptible {
		wake = th.wakeCh()
	}
	interrupted := false
	select {
	case <-ch:
	case <-timeout:
	case <-wake:
		interrupted = true
	}
	l.mu.Lock()
	select {
	case <-ch:
		signalled = true
	default:
		for i, w := range ws.waiters {
			if w == ch {
				ws.waiters = append(ws.waiters[:i], ws.waiters[i+1:]...)
				break
			}
		}
	}
	l.mu.Unlock()
	l.acquire(th, saved, -1, false)
	if interrupted && !signalled {
		th.interrupted.Store(false)
		panic(New0((*InterruptedException).Init0))
	}
	return signalled, true
}

// signal wakes the longest waiter, or all of them.
func (l *rlock) signal(th *Thread, ws *waitSet, all bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.owner != th {
		return false
	}
	for len(ws.waiters) > 0 {
		close(ws.waiters[0])
		ws.waiters = ws.waiters[1:]
		if !all {
			break
		}
	}
	return true
}

// Monitor is an object's monitor: re-entrant for its owner, with a
// wait set.
type Monitor struct {
	rlock
	ws waitSet
}

// monitor returns the object's monitor, created on first use.
func (o *Object) monitor() *Monitor {
	p := &o.mon
	if m := (*Monitor)(atomic.LoadPointer(p)); m != nil {
		return m
	}
	m := &Monitor{}
	if atomic.CompareAndSwapPointer(p, nil, unsafe.Pointer(m)) {
		return m
	}
	return (*Monitor)(atomic.LoadPointer(p))
}

// otherMonitors holds the monitors of values that have no object
// header (strings, boxes, arrays, runtime collections). They are
// never freed.
var otherMonitors sync.Map

func monitorOf(x any) *Monitor {
	if h, ok := x.(interface{ monitor() *Monitor }); ok {
		return h.monitor()
	}
	var key any = x
	switch v := reflect.ValueOf(x); v.Kind() {
	case reflect.Slice, reflect.Func, reflect.Map:
		key = v.Pointer()
	}
	if m, ok := otherMonitors.Load(key); ok {
		return m.(*Monitor)
	}
	m, _ := otherMonitors.LoadOrStore(key, &Monitor{})
	return m.(*Monitor)
}

// MonitorEnter enters x's monitor for a synchronized block or method
// and returns it for the matching Exit. msg is the message of the
// NullPointerException for a null x.
func MonitorEnter(th *Thread, x any, msg string) *Monitor {
	if x == nil {
		panic(NewNullPointerException(msg))
	}
	if s, ok := x.(string); ok && s == NullString {
		panic(NewNullPointerException(msg))
	}
	m := monitorOf(x)
	m.acquire(th, 1, -1, false)
	return m
}

// Exit leaves the monitor.
func (m *Monitor) Exit(th *Thread) {
	if !m.release(th) {
		panic(notOwner())
	}
}

func notOwner() Throwable {
	return New1((*IllegalMonitorStateException).InitM, "current thread is not owner")
}

// Wait is Object.wait().
func Wait(th *Thread, x any) { WaitMillis(th, x, 0) }

// WaitMillis is Object.wait(long).
func WaitMillis(th *Thread, x any, millis int64) {
	if millis < 0 {
		panic(NewIllegalArgumentException("timeout value is negative"))
	}
	m := monitorOf(x)
	if _, ok := m.await(th, &m.ws, time.Duration(millis)*time.Millisecond, true); !ok {
		panic(notOwner())
	}
}

// Notify is Object.notify: it wakes the longest waiter.
func Notify(th *Thread, x any) {
	m := monitorOf(x)
	if !m.signal(th, &m.ws, false) {
		panic(notOwner())
	}
}

// NotifyAll is Object.notifyAll.
func NotifyAll(th *Thread, x any) {
	m := monitorOf(x)
	if !m.signal(th, &m.ws, true) {
		panic(notOwner())
	}
}

// HoldsLock is Thread.holdsLock.
func HoldsLock(th *Thread, x any) bool {
	if x == nil {
		panic(NewNullPointerException(NullString))
	}
	return monitorOf(x).heldBy(th)
}

// Volatile fields. Go has no volatile; a volatile field is read and
// written under one of a fixed set of locks chosen by its address,
// which gives the accesses of different goroutines a total order.
var volatileLocks [256]struct {
	sync.Mutex
	_ [56]byte
}

func volatileLock(p unsafe.Pointer) *sync.Mutex {
	h := uintptr(p)
	return &volatileLocks[(h>>3^h>>11)&255].Mutex
}

// VGet reads a volatile field.
func VGet[T any](p *T) T {
	l := volatileLock(unsafe.Pointer(p))
	l.Lock()
	v := *p
	l.Unlock()
	return v
}

// VSet writes a volatile field.
func VSet[T any](p *T, v T) {
	l := volatileLock(unsafe.Pointer(p))
	l.Lock()
	*p = v
	l.Unlock()
}
