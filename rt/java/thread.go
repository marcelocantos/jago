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

// Monitor is an object's monitor: re-entrant for its owner, with a
// wait set.
type Monitor struct {
	mu      sync.Mutex
	free    *sync.Cond
	owner   *Thread
	count   int32
	waiters []chan struct{}
}

func newMonitor() *Monitor {
	m := &Monitor{}
	m.free = sync.NewCond(&m.mu)
	return m
}

// monitor returns the object's monitor, created on first use.
func (o *Object) monitor() *Monitor {
	p := (*unsafe.Pointer)(unsafe.Pointer(&o.mon))
	if m := (*Monitor)(atomic.LoadPointer(p)); m != nil {
		return m
	}
	m := newMonitor()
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
	m, _ := otherMonitors.LoadOrStore(key, newMonitor())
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
	m.enter(th, 1)
	return m
}

func (m *Monitor) enter(th *Thread, count int32) {
	m.mu.Lock()
	for m.owner != nil && m.owner != th {
		m.free.Wait()
	}
	m.owner = th
	m.count += count
	m.mu.Unlock()
}

// Exit leaves the monitor.
func (m *Monitor) Exit(th *Thread) {
	m.mu.Lock()
	if m.owner != th {
		m.mu.Unlock()
		panic(New1((*IllegalMonitorStateException).InitM, "current thread is not owner"))
	}
	m.count--
	if m.count == 0 {
		m.owner = nil
		m.free.Signal()
	}
	m.mu.Unlock()
}

func (m *Monitor) owned(th *Thread) {
	if m.owner != th {
		m.mu.Unlock()
		panic(New1((*IllegalMonitorStateException).InitM, "current thread is not owner"))
	}
}

// Wait is Object.wait().
func Wait(th *Thread, x any) { WaitMillis(th, x, 0) }

// WaitMillis is Object.wait(long).
func WaitMillis(th *Thread, x any, millis int64) {
	if millis < 0 {
		panic(NewIllegalArgumentException("timeout value is negative"))
	}
	m := monitorOf(x)
	m.mu.Lock()
	m.owned(th)
	if th.interrupted.Swap(false) {
		m.mu.Unlock()
		panic(New0((*InterruptedException).Init0))
	}
	ch := make(chan struct{})
	m.waiters = append(m.waiters, ch)
	saved := m.count
	m.count, m.owner = 0, nil
	m.free.Signal()
	m.mu.Unlock()

	var timeout <-chan time.Time
	if millis > 0 {
		timer := time.NewTimer(time.Duration(millis) * time.Millisecond)
		defer timer.Stop()
		timeout = timer.C
	}
	interrupted := false
	select {
	case <-ch:
	case <-timeout:
	case <-th.wakeCh():
		interrupted = true
	}
	m.mu.Lock()
	for i, w := range m.waiters {
		if w == ch {
			m.waiters = append(m.waiters[:i], m.waiters[i+1:]...)
			break
		}
	}
	m.mu.Unlock()
	m.enter(th, saved)
	if interrupted {
		th.interrupted.Store(false)
		panic(New0((*InterruptedException).Init0))
	}
}

// Notify is Object.notify: it wakes the longest waiter.
func Notify(th *Thread, x any) {
	m := monitorOf(x)
	m.mu.Lock()
	m.owned(th)
	if len(m.waiters) > 0 {
		close(m.waiters[0])
		m.waiters = m.waiters[1:]
	}
	m.mu.Unlock()
}

// NotifyAll is Object.notifyAll.
func NotifyAll(th *Thread, x any) {
	m := monitorOf(x)
	m.mu.Lock()
	m.owned(th)
	for _, w := range m.waiters {
		close(w)
	}
	m.waiters = nil
	m.mu.Unlock()
}

// HoldsLock is Thread.holdsLock.
func HoldsLock(th *Thread, x any) bool {
	if x == nil {
		panic(NewNullPointerException(NullString))
	}
	m := monitorOf(x)
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.owner == th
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
