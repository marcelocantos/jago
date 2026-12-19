// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"sync"
	"sync/atomic"
	"time"
)

// Executors, futures and CompletableFuture. A pool's workers are
// java.lang.Thread objects, each a goroutine bound to its own token,
// named as the JDK's default thread factory names them.

var (
	executorServiceClass       = jdkClass("java.util.concurrent.ThreadPoolExecutor", KindClass)
	futureTaskClass            = jdkClass("java.util.concurrent.FutureTask", KindClass)
	completableFutureClass     = jdkClass("java.util.concurrent.CompletableFuture", KindClass)
	completionExceptionClass   = jdkClass("java.util.concurrent.CompletionException", KindClass)
	cancellationExceptionClass = jdkClass("java.util.concurrent.CancellationException", KindClass)
	rejectedExecutionClass     = jdkClass("java.util.concurrent.RejectedExecutionException", KindClass)
)

// CompletionException is java.util.concurrent.CompletionException.
type CompletionException struct{ RuntimeException }

func (e *CompletionException) As_CompletionException() *CompletionException { return e }
func (e *CompletionException) Class_() *Class                               { return completionExceptionClass }

// CancellationException is java.util.concurrent.CancellationException.
type CancellationException struct{ IllegalStateException }

func (e *CancellationException) As_CancellationException() *CancellationException { return e }
func (e *CancellationException) Class_() *Class                                   { return cancellationExceptionClass }

// RejectedExecutionException is
// java.util.concurrent.RejectedExecutionException.
type RejectedExecutionException struct{ RuntimeException }

func (e *RejectedExecutionException) As_RejectedExecutionException() *RejectedExecutionException {
	return e
}
func (e *RejectedExecutionException) Class_() *Class { return rejectedExecutionClass }

// try runs f and returns the Java throwable it threw, if any. A Go
// panic that is not a Java throwable keeps unwinding.
func try(f func()) (thrown Throwable) {
	defer func() {
		if r := recover(); r != nil {
			if thrown = Caught(r); thrown == nil {
				panic(r)
			}
		}
	}()
	f()
	return nil
}

// Executor is java.util.concurrent.Executor.
type Executor interface {
	Execute(r Runnable)
}

// ExecutorFn is a lambda for Executor.
type ExecutorFn func(r Runnable)

func (f ExecutorFn) Execute(r Runnable) { f(r) }

// Future is java.util.concurrent.Future.
type Future interface {
	Get(th *Thread) any
	GetFor(th *Thread, d int64, u *TimeUnit) any
	IsDone() bool
	IsCancelled() bool
	Cancel(mayInterrupt bool) bool
}

// FutureTask is java.util.concurrent.FutureTask: what submit returns.
type FutureTask struct {
	Object
	mu        sync.Mutex
	call      Callable
	done      chan struct{}
	started   bool
	cancelled bool
	value     any
	thrown    Throwable
	runner    *Thread
}

// NewFutureTask is `new FutureTask<>(Callable)`.
func NewFutureTask(c Callable) *FutureTask {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	f := &FutureTask{call: c, done: make(chan struct{})}
	f.SetSelf(f)
	return f
}

// NewFutureTaskRunnable is `new FutureTask<>(Runnable, V)`.
func NewFutureTaskRunnable(r Runnable, result any) *FutureTask {
	if r == nil {
		panic(NewNullPointerException(NullString))
	}
	return NewFutureTask(func() any { r(); return result })
}

func (f *FutureTask) Class_() *Class { return futureTaskClass }

// Run is FutureTask.run: it runs the task unless it has run or been
// cancelled, and keeps what it returned or threw.
func (f *FutureTask) Run() {
	f.mu.Lock()
	if f.started || f.cancelled {
		f.mu.Unlock()
		return
	}
	f.started = true
	if multi.Load() {
		f.runner = CurrentThread()
	}
	f.mu.Unlock()
	var v any
	thrown := try(func() { v = f.call() })
	f.mu.Lock()
	f.runner = nil
	if !f.cancelled {
		f.value, f.thrown = v, thrown
		close(f.done)
	}
	f.mu.Unlock()
}

func (f *FutureTask) IsDone() bool {
	select {
	case <-f.done:
		return true
	default:
		return false
	}
}

func (f *FutureTask) IsCancelled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cancelled
}

func (f *FutureTask) Cancel(mayInterrupt bool) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancelled || f.IsDone() {
		return false
	}
	f.cancelled = true
	close(f.done)
	if mayInterrupt && f.runner != nil {
		f.runner.Interrupt()
	}
	return true
}

func (f *FutureTask) report() any {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.cancelled {
		panic(New0((*CancellationException).Init0))
	}
	if f.thrown != nil {
		panic(New1((*ExecutionException).InitC, f.thrown))
	}
	return f.value
}

// Get is Future.get().
func (f *FutureTask) Get(th *Thread) any {
	awaitDone(th, f.done, -1)
	return f.report()
}

// GetFor is Future.get(long, TimeUnit).
func (f *FutureTask) GetFor(th *Thread, d int64, u *TimeUnit) any {
	if !awaitDone(th, f.done, span(d, u)) {
		panic(New0((*TimeoutException).Init0))
	}
	return f.report()
}

// awaitDone waits for done, for d (d < 0: without limit) or for an
// interrupt, which throws InterruptedException. It reports whether
// done is ready.
func awaitDone(th *Thread, done <-chan struct{}, d time.Duration) bool {
	checkInterrupt(th)
	select {
	case <-done:
		return true
	default:
	}
	var timeout <-chan time.Time
	if d >= 0 {
		timer := time.NewTimer(d)
		defer timer.Stop()
		timeout = timer.C
	}
	select {
	case <-done:
		return true
	case <-timeout:
		return false
	case <-th.wakeCh():
		th.interrupted.Store(false)
		panic(New0((*InterruptedException).Init0))
	}
}

// ExecutorService is java.util.concurrent.ExecutorService: the pools
// the Executors factory makes.
type ExecutorService struct {
	Object
	mu         sync.Mutex
	max        int           // most workers; 0: one per task as needed
	keepAlive  time.Duration // how long an idle worker waits; < 0: for ever
	daemon     bool
	perTask    bool // a new thread for every task (virtual threads)
	name       func(n int32) string
	queue      []Runnable
	workers    int
	idle       int
	threadSeq  int32
	threads    map[*Thread]bool
	changed    chan struct{}
	shutdown   bool
	terminated chan struct{}
	// factory makes the worker threads, when a ThreadFactory was given.
	factory ThreadFactory
	// sch is set for a ScheduledExecutorService (blocking.go).
	sch *scheduler
}

var poolNumber atomic.Int32

func newExecutor(max int, keepAlive time.Duration) *ExecutorService {
	pool := poolNumber.Add(1)
	e := &ExecutorService{max: max, keepAlive: keepAlive, threads: map[*Thread]bool{}, terminated: make(chan struct{})}
	e.name = func(n int32) string { return "pool-" + IntToString(pool) + "-thread-" + IntToString(n) }
	e.SetSelf(e)
	return e
}

// NewFixedThreadPool is Executors.newFixedThreadPool.
func NewFixedThreadPool(n int32) *ExecutorService {
	if n <= 0 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	return newExecutor(int(n), -1)
}

// NewSingleThreadExecutor is Executors.newSingleThreadExecutor.
func NewSingleThreadExecutor() *ExecutorService { return newExecutor(1, -1) }

// NewCachedThreadPool is Executors.newCachedThreadPool: idle threads
// end after a minute.
func NewCachedThreadPool() *ExecutorService { return newExecutor(0, 60*time.Second) }

// NewVirtualThreadPerTaskExecutor is
// Executors.newVirtualThreadPerTaskExecutor: a new thread per task.
// Virtual threads are daemons and have no name.
func NewVirtualThreadPerTaskExecutor() *ExecutorService {
	e := &ExecutorService{perTask: true, daemon: true, threads: map[*Thread]bool{}, terminated: make(chan struct{})}
	e.name = func(int32) string { return "" }
	e.SetSelf(e)
	return e
}

var (
	commonPoolOnce sync.Once
	commonPool     *ExecutorService
)

// CommonPool is ForkJoinPool.commonPool(), where CompletableFuture's
// async methods run by default: daemon threads.
func CommonPool() *ExecutorService {
	commonPoolOnce.Do(func() {
		e := &ExecutorService{keepAlive: 60 * time.Second, daemon: true, threads: map[*Thread]bool{}, terminated: make(chan struct{})}
		e.name = func(n int32) string { return "ForkJoinPool.commonPool-worker-" + IntToString(n) }
		e.SetSelf(e)
		commonPool = e
	})
	return commonPool
}

func (e *ExecutorService) Class_() *Class { return executorServiceClass }

func (e *ExecutorService) wake() {
	if e.changed != nil {
		close(e.changed)
		e.changed = nil
	}
}

// startWorker starts a worker thread with its first task. e.mu is
// held.
func (e *ExecutorService) startWorker(first Runnable) {
	e.workers++
	e.threadSeq++
	if e.factory != nil {
		var ft *Thread
		ft = e.factory(func() { e.work(ft, first) })
		if ft == nil {
			panic(New0((*NullPointerException).Init0))
		}
		e.threads[ft] = true
		ft.Start()
		return
	}
	t := NewThread(nil, e.name(e.threadSeq))
	t.running = false
	t.daemon = e.daemon
	e.threads[t] = true
	t.target = func() { e.work(t, first) }
	t.Start()
}

// work is a worker's loop: run the first task, then tasks from the
// queue until the pool is shut down and drained, or the worker has
// been idle for the keep-alive time.
func (e *ExecutorService) work(t *Thread, task Runnable) {
	for {
		if task != nil {
			if thrown := try(task); thrown != nil {
				// A task given to execute() that throws ends its thread,
				// as on the JVM; the pool replaces it when work remains.
				uncaught(t, thrown.Self())
				e.mu.Lock()
				e.exitWorker(t)
				if len(e.queue) > 0 {
					next := e.queue[0]
					e.queue = e.queue[1:]
					e.startWorker(next)
				}
				e.mu.Unlock()
				return
			}
			// The interrupt of a cancelled task does not reach the next.
			t.interrupted.Store(false)
			task = nil
		}
		e.mu.Lock()
		var idleSince <-chan time.Time
		for len(e.queue) == 0 {
			if e.shutdown || e.perTask {
				e.exitWorker(t)
				e.mu.Unlock()
				return
			}
			if e.changed == nil {
				e.changed = make(chan struct{})
			}
			ch := e.changed
			e.idle++
			e.mu.Unlock()
			if e.keepAlive >= 0 && idleSince == nil {
				timer := time.NewTimer(e.keepAlive)
				defer timer.Stop()
				idleSince = timer.C
			}
			expired := false
			select {
			case <-ch:
			case <-idleSince:
				expired = true
			}
			e.mu.Lock()
			e.idle--
			if expired && len(e.queue) == 0 {
				e.exitWorker(t)
				e.mu.Unlock()
				return
			}
		}
		task = e.queue[0]
		e.queue = e.queue[1:]
		e.mu.Unlock()
	}
}

// exitWorker records the end of a worker. e.mu is held.
func (e *ExecutorService) exitWorker(t *Thread) {
	e.workers--
	delete(e.threads, t)
	if e.shutdown && e.workers == 0 && len(e.queue) == 0 {
		select {
		case <-e.terminated:
		default:
			close(e.terminated)
		}
	}
}

// Execute is Executor.execute.
func (e *ExecutorService) Execute(r Runnable) {
	if r == nil {
		panic(NewNullPointerException(NullString))
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.shutdown {
		panic(New1((*RejectedExecutionException).InitM, "Task rejected from an executor that has been shut down"))
	}
	switch {
	case e.perTask, e.max > 0 && e.workers < e.max, e.max == 0 && e.idle <= len(e.queue):
		e.startWorker(r)
	default:
		e.queue = append(e.queue, r)
		e.wake()
	}
}

// SubmitCallable is submit(Callable).
func (e *ExecutorService) SubmitCallable(c Callable) Future {
	f := NewFutureTask(c)
	e.Execute(f.Run)
	return f
}

// SubmitRunnable is submit(Runnable).
func (e *ExecutorService) SubmitRunnable(r Runnable) Future {
	f := NewFutureTaskRunnable(r, nil)
	e.Execute(f.Run)
	return f
}

// SubmitRunnableResult is submit(Runnable, T).
func (e *ExecutorService) SubmitRunnableResult(r Runnable, result any) Future {
	f := NewFutureTaskRunnable(r, result)
	e.Execute(f.Run)
	return f
}

// InvokeAll is invokeAll(Collection): every task has completed when
// it returns.
func (e *ExecutorService) InvokeAll(th *Thread, tasks Collection) List {
	if tasks == nil {
		panic(NewNullPointerException(NullString))
	}
	out := NewArrayList()
	var futures []*FutureTask
	for it := tasks.Iterator(); it.HasNext(); {
		c, _ := it.Next().(Callable)
		f := NewFutureTask(c)
		futures = append(futures, f)
		out.Add(f)
		e.Execute(f.Run)
	}
	for _, f := range futures {
		awaitDone(th, f.done, -1)
	}
	return out
}

// Shutdown is shutdown(): queued tasks still run.
func (e *ExecutorService) Shutdown() {
	if e.sch != nil {
		e.schedShutdown()
		return
	}
	e.poolShutdown()
}

func (e *ExecutorService) poolShutdown() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.shutdown = true
	if e.workers == 0 && len(e.queue) == 0 {
		select {
		case <-e.terminated:
		default:
			close(e.terminated)
		}
	}
	e.wake()
}

// ShutdownNow is shutdownNow(): the queued tasks are returned and the
// running ones interrupted.
func (e *ExecutorService) ShutdownNow() List {
	if e.sch != nil {
		return e.schedShutdownNow()
	}
	return e.poolShutdownNow()
}

func (e *ExecutorService) poolShutdownNow() List {
	e.mu.Lock()
	pending := e.queue
	e.queue = nil
	for t := range e.threads {
		t.Interrupt()
	}
	e.mu.Unlock()
	e.poolShutdown()
	out := NewArrayList()
	for _, r := range pending {
		out.Add(r)
	}
	return out
}

func (e *ExecutorService) IsShutdown() bool {
	if e.sch != nil {
		e.sch.mu.Lock()
		defer e.sch.mu.Unlock()
		return e.sch.closed
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.shutdown
}

func (e *ExecutorService) IsTerminated() bool {
	select {
	case <-e.terminated:
		return true
	default:
		return false
	}
}

// AwaitTermination is awaitTermination(long, TimeUnit).
func (e *ExecutorService) AwaitTermination(th *Thread, d int64, u *TimeUnit) bool {
	return awaitDone(th, e.terminated, span(d, u))
}

// Close is ExecutorService.close(): shutdown, then wait.
func (e *ExecutorService) Close(th *Thread) {
	e.Shutdown()
	awaitDone(th, e.terminated, -1)
}

// CompletableFuture is java.util.concurrent.CompletableFuture. The
// order in which dependent stages run and the way exceptions are
// wrapped follow the JDK's implementation.
type CompletableFuture struct {
	Object
	mu     sync.Mutex
	done   chan struct{}
	set    bool
	value  any
	thrown Throwable   // the stored exception, as the JDK's AltResult holds it
	stack  *completion // dependents, most recent first
}

// completion is a dependent action: fire runs it once its source is
// complete and returns the stage it completed.
type completion struct {
	next *completion
	fire func() *CompletableFuture
	once atomic.Bool
}

// NewCompletableFuture is `new CompletableFuture<>()`.
func NewCompletableFuture() *CompletableFuture {
	f := &CompletableFuture{done: make(chan struct{})}
	f.SetSelf(f)
	return f
}

func (f *CompletableFuture) Class_() *Class                          { return completableFutureClass }
func (f *CompletableFuture) ToCompletableFuture() *CompletableFuture { return f }

// result reads the outcome; ok is false while incomplete.
func (f *CompletableFuture) result() (v any, thrown Throwable, ok bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.value, f.thrown, f.set
}

// finish sets the outcome if none is set.
func (f *CompletableFuture) finish(v any, thrown Throwable) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.set {
		return false
	}
	f.set, f.value, f.thrown = true, v, thrown
	close(f.done)
	return true
}

func isCompletion(t Throwable) bool {
	_, ok := t.Self().(interface {
		As_CompletionException() *CompletionException
	})
	return ok
}

func isCancellation(t Throwable) bool {
	_, ok := t.Self().(interface {
		As_CancellationException() *CancellationException
	})
	return ok
}

// wrapped is the JDK's encodeThrowable: a CompletionException around
// x unless x is one.
func wrapped(x Throwable) Throwable {
	if isCompletion(x) {
		return x
	}
	return New1((*CompletionException).InitC, x)
}

// push adds a dependent, or fires it now when f is already complete.
func (f *CompletableFuture) push(fire func() *CompletableFuture) {
	c := &completion{fire: fire}
	f.mu.Lock()
	if !f.set {
		c.next = f.stack
		f.stack = c
		f.mu.Unlock()
		return
	}
	f.mu.Unlock()
	if d := c.run(); d != nil {
		d.postComplete()
	}
}

func (c *completion) run() *CompletableFuture {
	if !c.once.CompareAndSwap(false, true) {
		return nil
	}
	return c.fire()
}

func (f *CompletableFuture) pop() *completion {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.stack
	if c != nil {
		f.stack = c.next
	}
	return c
}

func (f *CompletableFuture) hasStack() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stack != nil
}

// postComplete runs the dependents of a completed stage in the JDK's
// order: the most recently added first, and the dependents of a
// stage completed on the way moved onto this stage's stack.
func (f *CompletableFuture) postComplete() {
	cur := f
	for {
		h := cur.pop()
		if h == nil {
			if cur == f {
				return
			}
			cur = f
			continue
		}
		if h.next != nil && cur != f {
			f.mu.Lock()
			h.next = f.stack
			f.stack = h
			f.mu.Unlock()
			continue
		}
		h.next = nil
		if d := h.run(); d != nil && d.hasStack() {
			cur = d
		} else {
			cur = f
		}
	}
}

// Complete is complete(value).
func (f *CompletableFuture) Complete(v any) bool {
	ok := f.finish(v, nil)
	f.postComplete()
	return ok
}

// CompleteExceptionally is completeExceptionally(Throwable).
func (f *CompletableFuture) CompleteExceptionally(x Throwable) bool {
	if x == nil {
		panic(NewNullPointerException(NullString))
	}
	ok := f.finish(nil, x)
	f.postComplete()
	return ok
}

// Cancel is cancel(boolean).
func (f *CompletableFuture) Cancel(mayInterrupt bool) bool {
	ok := f.finish(nil, New0((*CancellationException).Init0))
	f.postComplete()
	return ok || f.IsCancelled()
}

func (f *CompletableFuture) IsDone() bool {
	_, _, ok := f.result()
	return ok
}

func (f *CompletableFuture) IsCancelled() bool {
	_, x, ok := f.result()
	return ok && x != nil && isCancellation(x)
}

func (f *CompletableFuture) IsCompletedExceptionally() bool {
	_, x, ok := f.result()
	return ok && x != nil
}

// Join is join().
func (f *CompletableFuture) Join() any {
	<-f.done
	v, x, _ := f.result()
	if x == nil {
		return v
	}
	if isCancellation(x) || isCompletion(x) {
		panic(x.Self())
	}
	panic(New1((*CompletionException).InitC, x))
}

func (f *CompletableFuture) reportGet() any {
	v, x, _ := f.result()
	if x == nil {
		return v
	}
	if isCancellation(x) {
		panic(x.Self())
	}
	if isCompletion(x) {
		if cause := x.GetCause(); cause != nil {
			x = cause
		}
	}
	panic(New1((*ExecutionException).InitC, x))
}

// Get is get().
func (f *CompletableFuture) Get(th *Thread) any {
	awaitDone(th, f.done, -1)
	return f.reportGet()
}

// GetFor is get(long, TimeUnit).
func (f *CompletableFuture) GetFor(th *Thread, d int64, u *TimeUnit) any {
	if !awaitDone(th, f.done, span(d, u)) {
		panic(New0((*TimeoutException).Init0))
	}
	return f.reportGet()
}

// GetNow is getNow(valueIfAbsent).
func (f *CompletableFuture) GetNow(absent any) any {
	if !f.IsDone() {
		return absent
	}
	return f.Join()
}

// CompletedFuture is CompletableFuture.completedFuture.
func CompletedFuture(v any) *CompletableFuture {
	f := NewCompletableFuture()
	f.finish(v, nil)
	return f
}

// FailedFuture is CompletableFuture.failedFuture.
func FailedFuture(x Throwable) *CompletableFuture {
	if x == nil {
		panic(NewNullPointerException(NullString))
	}
	f := NewCompletableFuture()
	f.finish(nil, x)
	return f
}

func asyncPool(e Executor) Executor {
	if e == nil {
		panic(NewNullPointerException(NullString))
	}
	return e
}

// SupplyAsync is supplyAsync(Supplier) on the common pool.
func SupplyAsync(s Supplier) *CompletableFuture { return SupplyAsyncOn(s, CommonPool()) }

// SupplyAsyncOn is supplyAsync(Supplier, Executor).
func SupplyAsyncOn(s Supplier, e Executor) *CompletableFuture {
	if s == nil {
		panic(NewNullPointerException(NullString))
	}
	d := NewCompletableFuture()
	asyncPool(e).Execute(func() {
		var v any
		if x := try(func() { v = s() }); x != nil {
			d.finish(nil, wrapped(x))
		} else {
			d.finish(v, nil)
		}
		d.postComplete()
	})
	return d
}

// RunAsync is runAsync(Runnable) on the common pool.
func RunAsync(r Runnable) *CompletableFuture { return RunAsyncOn(r, CommonPool()) }

// RunAsyncOn is runAsync(Runnable, Executor).
func RunAsyncOn(r Runnable, e Executor) *CompletableFuture {
	if r == nil {
		panic(NewNullPointerException(NullString))
	}
	return SupplyAsyncOn(func() any { r(); return nil }, e)
}

// then adds a stage that depends on f. step computes the new stage's
// outcome from f's; with an executor it runs there, otherwise on the
// thread that completes f (or the caller's, when f is complete).
func (f *CompletableFuture) then(e Executor, step func(v any, x Throwable, d *CompletableFuture)) *CompletableFuture {
	d := NewCompletableFuture()
	f.push(func() *CompletableFuture {
		v, x, _ := f.result()
		if e != nil {
			e.Execute(func() {
				step(v, x, d)
				d.postComplete()
			})
			return nil
		}
		step(v, x, d)
		return d
	})
	return d
}

// apply is the shared body of the stages that run a function on a
// normal result and pass an exception on.
func apply(fn func(v any) any) func(v any, x Throwable, d *CompletableFuture) {
	return func(v any, x Throwable, d *CompletableFuture) {
		if x != nil {
			d.finish(nil, wrapped(x))
			return
		}
		var out any
		if thrown := try(func() { out = fn(v) }); thrown != nil {
			d.finish(nil, wrapped(thrown))
			return
		}
		d.finish(out, nil)
	}
}

func (f *CompletableFuture) ThenApply(fn Function) *CompletableFuture {
	needFn(fn == nil)
	return f.then(nil, apply(fn))
}

func (f *CompletableFuture) ThenApplyAsync(fn Function) *CompletableFuture {
	needFn(fn == nil)
	return f.then(CommonPool(), apply(fn))
}

func (f *CompletableFuture) ThenApplyAsyncOn(fn Function, e Executor) *CompletableFuture {
	needFn(fn == nil)
	return f.then(asyncPool(e), apply(fn))
}

func (f *CompletableFuture) ThenAccept(fn Consumer) *CompletableFuture {
	needFn(fn == nil)
	return f.then(nil, apply(func(v any) any { fn(v); return nil }))
}

func (f *CompletableFuture) ThenAcceptAsync(fn Consumer) *CompletableFuture {
	needFn(fn == nil)
	return f.then(CommonPool(), apply(func(v any) any { fn(v); return nil }))
}

func (f *CompletableFuture) ThenRun(fn Runnable) *CompletableFuture {
	needFn(fn == nil)
	return f.then(nil, apply(func(any) any { fn(); return nil }))
}

func (f *CompletableFuture) ThenRunAsync(fn Runnable) *CompletableFuture {
	needFn(fn == nil)
	return f.then(CommonPool(), apply(func(any) any { fn(); return nil }))
}

// Exceptionally is exceptionally(Function): the function sees the
// stored exception.
func (f *CompletableFuture) Exceptionally(fn Function) *CompletableFuture {
	needFn(fn == nil)
	return f.then(nil, func(v any, x Throwable, d *CompletableFuture) {
		if x == nil {
			d.finish(v, nil)
			return
		}
		var out any
		if thrown := try(func() { out = fn(x.Self()) }); thrown != nil {
			d.finish(nil, wrapped(thrown))
			return
		}
		d.finish(out, nil)
	})
}

func handle(fn BiFunction) func(v any, x Throwable, d *CompletableFuture) {
	return func(v any, x Throwable, d *CompletableFuture) {
		var ex any
		if x != nil {
			ex = x.Self()
		}
		var out any
		if thrown := try(func() { out = fn(v, ex) }); thrown != nil {
			d.finish(nil, wrapped(thrown))
			return
		}
		d.finish(out, nil)
	}
}

// Handle is handle(BiFunction).
func (f *CompletableFuture) Handle(fn BiFunction) *CompletableFuture {
	needFn(fn == nil)
	return f.then(nil, handle(fn))
}

// HandleAsync is handleAsync(BiFunction).
func (f *CompletableFuture) HandleAsync(fn BiFunction) *CompletableFuture {
	needFn(fn == nil)
	return f.then(CommonPool(), handle(fn))
}

// WhenComplete is whenComplete(BiConsumer): the outcome passes
// through unless the action throws on a normal result.
func (f *CompletableFuture) WhenComplete(fn BiConsumer) *CompletableFuture {
	needFn(fn == nil)
	return f.then(nil, func(v any, x Throwable, d *CompletableFuture) {
		var ex any
		if x != nil {
			ex = x.Self()
		}
		thrown := try(func() { fn(v, ex) })
		switch {
		case x == nil && thrown == nil:
			d.finish(v, nil)
		case x == nil:
			d.finish(nil, wrapped(thrown))
		default:
			if thrown != nil && !Same(thrown.Self(), x.Self()) {
				x.AddSuppressed(thrown)
			}
			d.finish(nil, wrapped(x))
		}
	})
}

// relay completes d with g's outcome, as the JDK's completeRelay.
func relay(g, d *CompletableFuture) {
	v, x, _ := g.result()
	if x != nil {
		d.finish(nil, wrapped(x))
		return
	}
	d.finish(v, nil)
}

// ThenCompose is thenCompose(Function).
func (f *CompletableFuture) ThenCompose(fn Function) *CompletableFuture {
	needFn(fn == nil)
	d := NewCompletableFuture()
	f.push(func() *CompletableFuture {
		v, x, _ := f.result()
		if x != nil {
			d.finish(nil, wrapped(x))
			return d
		}
		var g *CompletableFuture
		if thrown := try(func() {
			g, _ = fn(v).(*CompletableFuture)
			if g == nil {
				panic(NewNullPointerException(NullString))
			}
		}); thrown != nil {
			d.finish(nil, wrapped(thrown))
			return d
		}
		if g.IsDone() {
			relay(g, d)
			return d
		}
		g.push(func() *CompletableFuture {
			relay(g, d)
			return d
		})
		return nil
	})
	return d
}

// both adds a stage that depends on f and other.
func (f *CompletableFuture) both(other *CompletableFuture, fn func(a, b any) any) *CompletableFuture {
	if other == nil {
		panic(NewNullPointerException(NullString))
	}
	d := NewCompletableFuture()
	fire := func() *CompletableFuture {
		a, ax, aok := f.result()
		b, bx, bok := other.result()
		if !aok || !bok {
			return nil
		}
		if d.IsDone() {
			return nil
		}
		switch {
		case ax != nil:
			d.finish(nil, wrapped(ax))
		case bx != nil:
			d.finish(nil, wrapped(bx))
		default:
			var out any
			if thrown := try(func() { out = fn(a, b) }); thrown != nil {
				d.finish(nil, wrapped(thrown))
			} else {
				d.finish(out, nil)
			}
		}
		return d
	}
	// The action is registered with both sources and runs when the
	// second completes.
	var once sync.Mutex
	guarded := func() *CompletableFuture {
		once.Lock()
		defer once.Unlock()
		return fire()
	}
	f.push(guarded)
	if other != f {
		other.push(guarded)
	}
	return d
}

// ThenCombine is thenCombine(CompletionStage, BiFunction).
func (f *CompletableFuture) ThenCombine(other *CompletableFuture, fn BiFunction) *CompletableFuture {
	needFn(fn == nil)
	return f.both(other, fn)
}

// ThenAcceptBoth is thenAcceptBoth(CompletionStage, BiConsumer).
func (f *CompletableFuture) ThenAcceptBoth(other *CompletableFuture, fn BiConsumer) *CompletableFuture {
	needFn(fn == nil)
	return f.both(other, func(a, b any) any { fn(a, b); return nil })
}

// RunAfterBoth is runAfterBoth(CompletionStage, Runnable).
func (f *CompletableFuture) RunAfterBoth(other *CompletableFuture, fn Runnable) *CompletableFuture {
	needFn(fn == nil)
	return f.both(other, func(a, b any) any { fn(); return nil })
}

// AllOf is CompletableFuture.allOf: complete when all are, with the
// first exception in argument order.
func AllOf(fs []*CompletableFuture) *CompletableFuture {
	d := NewCompletableFuture()
	if len(fs) == 0 {
		d.finish(nil, nil)
		return d
	}
	var mu sync.Mutex
	fire := func() *CompletableFuture {
		mu.Lock()
		defer mu.Unlock()
		if d.IsDone() {
			return nil
		}
		var first Throwable
		for _, f := range fs {
			_, x, ok := f.result()
			if !ok {
				return nil
			}
			if x != nil && first == nil {
				first = x
			}
		}
		if first != nil {
			d.finish(nil, wrapped(first))
		} else {
			d.finish(nil, nil)
		}
		return d
	}
	for _, f := range fs {
		if f == nil {
			panic(NewNullPointerException(NullString))
		}
		f.push(fire)
	}
	return d
}

// AnyOf is CompletableFuture.anyOf: the outcome of the first to
// complete.
func AnyOf(fs []*CompletableFuture) *CompletableFuture {
	d := NewCompletableFuture()
	for _, f := range fs {
		if f == nil {
			panic(NewNullPointerException(NullString))
		}
		f := f
		f.push(func() *CompletableFuture {
			if d.IsDone() {
				return nil
			}
			relay(f, d)
			return d
		})
	}
	return d
}

// OrTimeout is orTimeout(long, TimeUnit).
func (f *CompletableFuture) OrTimeout(d int64, u *TimeUnit) *CompletableFuture {
	nondeterministic("CompletableFuture.orTimeout")
	timer := time.AfterFunc(span(d, u), func() {
		f.CompleteExceptionally(New0((*TimeoutException).Init0))
	})
	f.push(func() *CompletableFuture { timer.Stop(); return nil })
	return f
}

// CompleteOnTimeout is completeOnTimeout(value, long, TimeUnit).
func (f *CompletableFuture) CompleteOnTimeout(v any, d int64, u *TimeUnit) *CompletableFuture {
	nondeterministic("CompletableFuture.completeOnTimeout")
	timer := time.AfterFunc(span(d, u), func() { f.Complete(v) })
	f.push(func() *CompletableFuture { timer.Stop(); return nil })
	return f
}
