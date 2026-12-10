// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"sync"
	"time"
)

// CopyOnWriteArraySet, LinkedBlockingQueue, ThreadFactory and
// ScheduledExecutorService.

var (
	cowSetClass       = jdkClass("java.util.concurrent.CopyOnWriteArraySet", KindClass)
	linkedBlockingCls = jdkClass("java.util.concurrent.LinkedBlockingQueue", KindClass)
	scheduledPoolCls  = jdkClass("java.util.concurrent.ScheduledThreadPoolExecutor", KindClass)
	scheduledTaskCls  = jdkClass("java.util.concurrent.ScheduledThreadPoolExecutor$ScheduledFutureTask", KindClass)
)

// ThreadFactory is java.util.concurrent.ThreadFactory.
type ThreadFactory = func(r Runnable) *Thread

// CopyOnWriteArraySet is java.util.concurrent.CopyOnWriteArraySet: a
// set in insertion order whose iterators read the array as it was when
// they were made and cannot remove.
type CopyOnWriteArraySet struct {
	Object
	mu    sync.Mutex
	elems []any
}

// NewCopyOnWriteArraySet is `new CopyOnWriteArraySet<>()`.
func NewCopyOnWriteArraySet() *CopyOnWriteArraySet {
	s := &CopyOnWriteArraySet{}
	s.SetSelf(s)
	return s
}

// NewCopyOnWriteArraySetOf is `new CopyOnWriteArraySet<>(Collection)`:
// the elements, duplicates dropped.
func NewCopyOnWriteArraySetOf(c Collection) *CopyOnWriteArraySet {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	s := NewCopyOnWriteArraySet()
	for it := c.Iterator(); it.HasNext(); {
		s.Add(it.Next())
	}
	return s
}

func (s *CopyOnWriteArraySet) Class_() *Class { return cowSetClass }

func (s *CopyOnWriteArraySet) snapshot() []any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.elems
}

func (s *CopyOnWriteArraySet) indexOf(o any) int {
	for i, e := range s.elems {
		if ObjectsEquals(o, e) {
			return i
		}
	}
	return -1
}

func (s *CopyOnWriteArraySet) Size() int32   { return int32(len(s.snapshot())) }
func (s *CopyOnWriteArraySet) IsEmpty() bool { return len(s.snapshot()) == 0 }
func (s *CopyOnWriteArraySet) Contains(o any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.indexOf(o) >= 0
}

// Add is addIfAbsent.
func (s *CopyOnWriteArraySet) Add(e any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.indexOf(e) >= 0 {
		return false
	}
	next := make([]any, len(s.elems)+1)
	copy(next, s.elems)
	next[len(s.elems)] = e
	s.elems = next
	return true
}

func (s *CopyOnWriteArraySet) Remove(o any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.indexOf(o)
	if i < 0 {
		return false
	}
	next := make([]any, 0, len(s.elems)-1)
	next = append(next, s.elems[:i]...)
	next = append(next, s.elems[i+1:]...)
	s.elems = next
	return true
}

func (s *CopyOnWriteArraySet) AddAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	changed := false
	for _, e := range toArray(c) {
		if s.Add(e) {
			changed = true
		}
	}
	return changed
}

func (s *CopyOnWriteArraySet) removeWhere(match func(any) bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	var next []any
	for _, e := range s.elems {
		if !match(e) {
			next = append(next, e)
		}
	}
	if len(next) == len(s.elems) {
		return false
	}
	s.elems = next
	return true
}

func (s *CopyOnWriteArraySet) RemoveAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return s.removeWhere(c.Contains)
}

func (s *CopyOnWriteArraySet) RetainAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return s.removeWhere(func(e any) bool { return !c.Contains(e) })
}

func (s *CopyOnWriteArraySet) RemoveIf(p Predicate) bool {
	needFn(p == nil)
	return s.removeWhere(p)
}

func (s *CopyOnWriteArraySet) ContainsAll(c Collection) bool { return containsAll(s, c) }

func (s *CopyOnWriteArraySet) Clear() {
	s.mu.Lock()
	s.elems = nil
	s.mu.Unlock()
}

type cowIterator struct {
	elems []any
	i     int
}

func (it *cowIterator) HasNext() bool { return it.i < len(it.elems) }
func (it *cowIterator) Next() any {
	if it.i >= len(it.elems) {
		panic(noSuchElement())
	}
	e := it.elems[it.i]
	it.i++
	return e
}
func (it *cowIterator) Remove() { panic(unsupported()) }

func (s *CopyOnWriteArraySet) Iterator() Iterator { return &cowIterator{elems: s.snapshot()} }
func (s *CopyOnWriteArraySet) ToArray() []any {
	return append([]any(nil), s.snapshot()...)
}
func (s *CopyOnWriteArraySet) Stream() *Stream    { return streamOfIterable(s) }
func (s *CopyOnWriteArraySet) ForEach(f Consumer) { forEach(s, f) }
func (s *CopyOnWriteArraySet) Equals(o any) bool  { return o == any(s) || setEquals(s, o) }
func (s *CopyOnWriteArraySet) HashCode() int32    { return setHashCode(s) }
func (s *CopyOnWriteArraySet) ToString() string   { return collectionToString(s) }

// LinkedBlockingQueue is java.util.concurrent.LinkedBlockingQueue: a
// FIFO queue with an optional bound whose take and put block. It stands
// in the runtime's Queue (the Deque interface), whose deque-only
// operations it refuses with UnsupportedOperationException.
type LinkedBlockingQueue struct {
	Object
	mu       sync.Mutex
	elems    []any
	capacity int
	changed  chan struct{}
}

// NewLinkedBlockingQueue is `new LinkedBlockingQueue<>()`.
func NewLinkedBlockingQueue() *LinkedBlockingQueue {
	q := &LinkedBlockingQueue{capacity: 1<<31 - 1}
	q.SetSelf(q)
	return q
}

// NewLinkedBlockingQueueCap is `new LinkedBlockingQueue<>(int)`.
func NewLinkedBlockingQueueCap(n int32) *LinkedBlockingQueue {
	if n <= 0 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	q := NewLinkedBlockingQueue()
	q.capacity = int(n)
	return q
}

func (q *LinkedBlockingQueue) Class_() *Class { return linkedBlockingCls }

// signal wakes every waiter. q.mu is held.
func (q *LinkedBlockingQueue) signal() {
	if q.changed != nil {
		close(q.changed)
		q.changed = nil
	}
}

// wait blocks until the queue changes, d passes (d < 0: never) or the
// thread is interrupted. q.mu is held on entry and on return.
func (q *LinkedBlockingQueue) wait(th *Thread, deadline <-chan time.Time) (timedOut bool) {
	if q.changed == nil {
		q.changed = make(chan struct{})
	}
	ch := q.changed
	q.mu.Unlock()
	defer q.mu.Lock()
	select {
	case <-ch:
		return false
	case <-deadline:
		return true
	case <-th.wakeCh():
		th.interrupted.Store(false)
		panic(New0((*InterruptedException).Init0))
	}
}

// Put is BlockingQueue.put.
func (q *LinkedBlockingQueue) Put(th *Thread, e any) {
	nonNullArg(e)
	checkInterrupt(th)
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.elems) >= q.capacity {
		q.wait(th, nil)
	}
	q.elems = append(q.elems, e)
	q.signal()
}

// Take is BlockingQueue.take.
func (q *LinkedBlockingQueue) Take(th *Thread) any {
	checkInterrupt(th)
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.elems) == 0 {
		q.wait(th, nil)
	}
	return q.pop()
}

// pop removes the head. q.mu is held and the queue is not empty.
func (q *LinkedBlockingQueue) pop() any {
	e := q.elems[0]
	q.elems = q.elems[1:]
	q.signal()
	return e
}

// Offer is Queue.offer: false when the queue is full.
func (q *LinkedBlockingQueue) Offer(e any) bool {
	nonNullArg(e)
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.elems) >= q.capacity {
		return false
	}
	q.elems = append(q.elems, e)
	q.signal()
	return true
}

// OfferFor is BlockingQueue.offer(e, timeout, unit).
func (q *LinkedBlockingQueue) OfferFor(th *Thread, e any, d int64, u *TimeUnit) bool {
	nonNullArg(e)
	checkInterrupt(th)
	timer := time.NewTimer(span(d, u))
	defer timer.Stop()
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.elems) >= q.capacity {
		if q.wait(th, timer.C) {
			return false
		}
	}
	q.elems = append(q.elems, e)
	q.signal()
	return true
}

// Add is Collection.add: IllegalStateException("Queue full") when full.
func (q *LinkedBlockingQueue) Add(e any) bool {
	if !q.Offer(e) {
		panic(NewIllegalStateException("Queue full"))
	}
	return true
}

// Poll is Queue.poll: null when empty.
func (q *LinkedBlockingQueue) Poll() any {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.elems) == 0 {
		return nil
	}
	return q.pop()
}

// PollFor is BlockingQueue.poll(timeout, unit).
func (q *LinkedBlockingQueue) PollFor(th *Thread, d int64, u *TimeUnit) any {
	checkInterrupt(th)
	timer := time.NewTimer(span(d, u))
	defer timer.Stop()
	q.mu.Lock()
	defer q.mu.Unlock()
	for len(q.elems) == 0 {
		if q.wait(th, timer.C) {
			return nil
		}
	}
	return q.pop()
}

func (q *LinkedBlockingQueue) Peek() any {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.elems) == 0 {
		return nil
	}
	return q.elems[0]
}

func (q *LinkedBlockingQueue) Element() any {
	if e := q.Peek(); e != nil {
		return e
	}
	panic(noSuchElement())
}

// RemoveHead is Queue.remove().
func (q *LinkedBlockingQueue) RemoveHead() any {
	if e := q.Poll(); e != nil {
		return e
	}
	panic(noSuchElement())
}

func (q *LinkedBlockingQueue) Size() int32 {
	q.mu.Lock()
	defer q.mu.Unlock()
	return int32(len(q.elems))
}

// RemainingCapacity is BlockingQueue.remainingCapacity.
func (q *LinkedBlockingQueue) RemainingCapacity() int32 {
	q.mu.Lock()
	defer q.mu.Unlock()
	return int32(q.capacity - len(q.elems))
}

func (q *LinkedBlockingQueue) IsEmpty() bool { return q.Size() == 0 }

func (q *LinkedBlockingQueue) snapshot() []any {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]any(nil), q.elems...)
}

func (q *LinkedBlockingQueue) Contains(o any) bool {
	for _, e := range q.snapshot() {
		if ObjectsEquals(o, e) {
			return true
		}
	}
	return false
}

func (q *LinkedBlockingQueue) Remove(o any) bool {
	if o == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, e := range q.elems {
		if ObjectsEquals(o, e) {
			q.elems = append(q.elems[:i:i], q.elems[i+1:]...)
			q.signal()
			return true
		}
	}
	return false
}

func (q *LinkedBlockingQueue) Clear() {
	q.mu.Lock()
	q.elems = nil
	q.signal()
	q.mu.Unlock()
}

// DrainTo is BlockingQueue.drainTo(Collection).
func (q *LinkedBlockingQueue) DrainTo(c Collection) int32 {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	if c == Collection(q) {
		panic(New0((*IllegalArgumentException).Init0))
	}
	q.mu.Lock()
	taken := q.elems
	q.elems = nil
	q.signal()
	q.mu.Unlock()
	for _, e := range taken {
		c.Add(e)
	}
	return int32(len(taken))
}

func (q *LinkedBlockingQueue) AddAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	if c == Collection(q) {
		panic(New0((*IllegalArgumentException).Init0))
	}
	changed := false
	for _, e := range toArray(c) {
		q.Add(e)
		changed = true
	}
	return changed
}

func (q *LinkedBlockingQueue) removeWhere(match func(any) bool) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	var next []any
	for _, e := range q.elems {
		if !match(e) {
			next = append(next, e)
		}
	}
	if len(next) == len(q.elems) {
		return false
	}
	q.elems = next
	q.signal()
	return true
}

func (q *LinkedBlockingQueue) RemoveAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return q.removeWhere(c.Contains)
}
func (q *LinkedBlockingQueue) RetainAll(c Collection) bool {
	if c == nil {
		panic(NewNullPointerException(NullString))
	}
	return q.removeWhere(func(e any) bool { return !c.Contains(e) })
}
func (q *LinkedBlockingQueue) RemoveIf(p Predicate) bool {
	needFn(p == nil)
	return q.removeWhere(p)
}
func (q *LinkedBlockingQueue) ContainsAll(c Collection) bool { return containsAll(q, c) }
func (q *LinkedBlockingQueue) Iterator() Iterator            { return &cowIterator{elems: q.snapshot()} }
func (q *LinkedBlockingQueue) ToArray() []any                { return q.snapshot() }
func (q *LinkedBlockingQueue) Stream() *Stream               { return streamOfIterable(q) }
func (q *LinkedBlockingQueue) ForEach(f Consumer)            { forEach(q, f) }
func (q *LinkedBlockingQueue) Equals(o any) bool             { return o == any(q) }
func (q *LinkedBlockingQueue) HashCode() int32               { return identityHash(q) }
func (q *LinkedBlockingQueue) ToString() string              { return collectionToString(q) }

// The Deque operations a queue does not have.
func (q *LinkedBlockingQueue) Push(any)                     { panic(unsupported()) }
func (q *LinkedBlockingQueue) Pop() any                     { panic(unsupported()) }
func (q *LinkedBlockingQueue) AddFirst(any)                 { panic(unsupported()) }
func (q *LinkedBlockingQueue) AddLast(any)                  { panic(unsupported()) }
func (q *LinkedBlockingQueue) OfferFirst(any) bool          { panic(unsupported()) }
func (q *LinkedBlockingQueue) OfferLast(any) bool           { panic(unsupported()) }
func (q *LinkedBlockingQueue) PollFirst() any               { panic(unsupported()) }
func (q *LinkedBlockingQueue) PollLast() any                { panic(unsupported()) }
func (q *LinkedBlockingQueue) PeekFirst() any               { panic(unsupported()) }
func (q *LinkedBlockingQueue) PeekLast() any                { panic(unsupported()) }
func (q *LinkedBlockingQueue) GetFirst() any                { panic(unsupported()) }
func (q *LinkedBlockingQueue) GetLast() any                 { panic(unsupported()) }
func (q *LinkedBlockingQueue) RemoveFirst() any             { panic(unsupported()) }
func (q *LinkedBlockingQueue) RemoveLast() any              { panic(unsupported()) }
func (q *LinkedBlockingQueue) DescendingIterator() Iterator { panic(unsupported()) }

// Thread factories for the pools.

// NewFixedThreadPoolF is Executors.newFixedThreadPool(int, ThreadFactory).
func NewFixedThreadPoolF(n int32, f ThreadFactory) *ExecutorService {
	needFn(f == nil)
	e := NewFixedThreadPool(n)
	e.factory = f
	return e
}

// NewSingleThreadExecutorF is Executors.newSingleThreadExecutor(ThreadFactory).
func NewSingleThreadExecutorF(f ThreadFactory) *ExecutorService {
	needFn(f == nil)
	e := NewSingleThreadExecutor()
	e.factory = f
	return e
}

// NewCachedThreadPoolF is Executors.newCachedThreadPool(ThreadFactory).
func NewCachedThreadPoolF(f ThreadFactory) *ExecutorService {
	needFn(f == nil)
	e := NewCachedThreadPool()
	e.factory = f
	return e
}

// ScheduledExecutor is java.util.concurrent.ScheduledExecutorService
// (a single worker thread). A scheduled task waits on a goroutine of
// its own for its time, runs on the worker, and a periodic one waits
// for its run to end before it computes the next start: runs never
// overlap. A periodic task that throws is not run again, and its
// future reports the exception.
type ScheduledExecutor struct {
	*ExecutorService
	smu    sync.Mutex
	tasks  map[*ScheduledTask]bool
	closed bool
	idle   chan struct{} // closed when shut down and no task is left
}

// ScheduledTask is a ScheduledFuture.
type ScheduledTask struct {
	Object
	pool      *ScheduledExecutor
	call      Callable
	delayNs   int64 // nanoseconds from creation to the first run
	periodNs  int64 // > 0 fixed rate, < 0 fixed delay, 0 once
	start     time.Time
	next      time.Time
	mu        sync.Mutex
	done      chan struct{}
	stop      chan struct{}
	cancelled bool
	started   bool
	value     any
	thrown    Throwable
	runner    *Thread
}

func newScheduledExecutor(base *ExecutorService) *ScheduledExecutor {
	return &ScheduledExecutor{ExecutorService: base, tasks: map[*ScheduledTask]bool{}, idle: make(chan struct{})}
}

// NewSingleThreadScheduledExecutor is
// Executors.newSingleThreadScheduledExecutor().
func NewSingleThreadScheduledExecutor() *ScheduledExecutor {
	return newScheduledExecutor(newExecutor(1, -1))
}

// NewSingleThreadScheduledExecutorF is the ThreadFactory form.
func NewSingleThreadScheduledExecutorF(f ThreadFactory) *ScheduledExecutor {
	needFn(f == nil)
	e := newExecutor(1, -1)
	e.factory = f
	return newScheduledExecutor(e)
}

func (p *ScheduledExecutor) Class_() *Class { return scheduledPoolCls }
func (t *ScheduledTask) Class_() *Class     { return scheduledTaskCls }

func (p *ScheduledExecutor) schedule(call Callable, delay, period int64, u *TimeUnit) *ScheduledTask {
	needFn(call == nil)
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	t := &ScheduledTask{pool: p, call: call, done: make(chan struct{}), stop: make(chan struct{})}
	t.SetSelf(t)
	t.start = time.Now()
	t.delayNs = u.ToNanos(delay)
	if t.delayNs < 0 {
		t.delayNs = 0
	}
	t.periodNs = u.ToNanos(period)
	t.next = t.start.Add(time.Duration(t.delayNs))
	p.smu.Lock()
	if p.closed {
		p.smu.Unlock()
		panic(New0((*RejectedExecutionException).Init0))
	}
	p.tasks[t] = true
	p.smu.Unlock()
	go t.loop()
	return t
}

func (t *ScheduledTask) loop() {
	for {
		timer := time.NewTimer(time.Until(t.next))
		select {
		case <-timer.C:
		case <-t.stop:
			timer.Stop()
			return
		}
		ran := make(chan struct{})
		var v any
		var thrown Throwable
		t.mu.Lock()
		t.started = true
		t.mu.Unlock()
		t.pool.ExecutorService.Execute(func() {
			t.mu.Lock()
			t.runner = CurrentThread()
			t.mu.Unlock()
			thrown = try(func() { v = t.call() })
			t.mu.Lock()
			t.runner = nil
			t.mu.Unlock()
			close(ran)
		})
		select {
		case <-ran:
		case <-t.stop:
			return
		}
		if t.periodNs == 0 || thrown != nil {
			t.mu.Lock()
			if !t.cancelled {
				t.value, t.thrown = v, thrown
				close(t.done)
			}
			t.mu.Unlock()
			t.pool.forget(t)
			return
		}
		if t.periodNs > 0 {
			t.next = t.next.Add(time.Duration(t.periodNs))
		} else {
			t.next = time.Now().Add(time.Duration(-t.periodNs))
		}
	}
}

// forget drops a finished task and, when the pool is shut down and has
// none left, ends it.
func (p *ScheduledExecutor) forget(t *ScheduledTask) {
	p.smu.Lock()
	delete(p.tasks, t)
	finish := p.closed && len(p.tasks) == 0
	p.smu.Unlock()
	if finish {
		p.ExecutorService.Shutdown()
	}
}

// Schedule is schedule(Runnable, long, TimeUnit).
func (p *ScheduledExecutor) Schedule(r Runnable, delay int64, u *TimeUnit) *ScheduledTask {
	needFn(r == nil)
	return p.schedule(func() any { r(); return nil }, delay, 0, u)
}

// ScheduleCallable is schedule(Callable, long, TimeUnit).
func (p *ScheduledExecutor) ScheduleCallable(c Callable, delay int64, u *TimeUnit) *ScheduledTask {
	return p.schedule(c, delay, 0, u)
}

// ScheduleAtFixedRate is scheduleAtFixedRate.
func (p *ScheduledExecutor) ScheduleAtFixedRate(r Runnable, initial, period int64, u *TimeUnit) *ScheduledTask {
	needFn(r == nil)
	if period <= 0 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	return p.schedule(func() any { r(); return nil }, initial, period, u)
}

// ScheduleWithFixedDelay is scheduleWithFixedDelay.
func (p *ScheduledExecutor) ScheduleWithFixedDelay(r Runnable, initial, delay int64, u *TimeUnit) *ScheduledTask {
	needFn(r == nil)
	if delay <= 0 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	return p.schedule(func() any { r(); return nil }, initial, -delay, u)
}

// Shutdown is shutdown(): a periodic task is cancelled, a delayed
// one still runs.
func (p *ScheduledExecutor) Shutdown() {
	p.smu.Lock()
	p.closed = true
	var periodic []*ScheduledTask
	for t := range p.tasks {
		if t.periodNs != 0 {
			periodic = append(periodic, t)
		}
	}
	p.smu.Unlock()
	for _, t := range periodic {
		t.Cancel(false)
	}
	p.smu.Lock()
	empty := len(p.tasks) == 0
	p.smu.Unlock()
	if empty {
		p.ExecutorService.Shutdown()
	}
}

// ShutdownNow is shutdownNow(): every task is cancelled; the ones that
// had not started are returned.
func (p *ScheduledExecutor) ShutdownNow() List {
	p.smu.Lock()
	p.closed = true
	var all []*ScheduledTask
	for t := range p.tasks {
		all = append(all, t)
	}
	p.smu.Unlock()
	out := NewArrayList()
	for _, t := range all {
		t.mu.Lock()
		started := t.started
		t.mu.Unlock()
		t.Cancel(true)
		if !started {
			out.Add(t)
		}
	}
	p.ExecutorService.ShutdownNow()
	return out
}

func (p *ScheduledExecutor) IsShutdown() bool {
	p.smu.Lock()
	defer p.smu.Unlock()
	return p.closed
}

func (p *ScheduledExecutor) IsTerminated() bool { return p.ExecutorService.IsTerminated() }

func (p *ScheduledExecutor) AwaitTermination(th *Thread, d int64, u *TimeUnit) bool {
	return p.ExecutorService.AwaitTermination(th, d, u)
}

func (p *ScheduledExecutor) Close(th *Thread) {
	p.Shutdown()
	awaitDone(th, p.ExecutorService.terminated, -1)
}

// Cancel is ScheduledFuture.cancel.
func (t *ScheduledTask) Cancel(mayInterrupt bool) bool {
	t.mu.Lock()
	if t.cancelled {
		t.mu.Unlock()
		return false
	}
	select {
	case <-t.done:
		t.mu.Unlock()
		return false
	default:
	}
	t.cancelled = true
	close(t.done)
	close(t.stop)
	if mayInterrupt && t.runner != nil {
		t.runner.Interrupt()
	}
	t.mu.Unlock()
	t.pool.forget(t)
	return true
}

func (t *ScheduledTask) IsDone() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

func (t *ScheduledTask) IsCancelled() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.cancelled
}

func (t *ScheduledTask) report() any {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.cancelled {
		panic(New0((*CancellationException).Init0))
	}
	if t.thrown != nil {
		panic(New1((*ExecutionException).InitC, t.thrown))
	}
	return t.value
}

func (t *ScheduledTask) Get(th *Thread) any {
	awaitDone(th, t.done, -1)
	return t.report()
}

func (t *ScheduledTask) GetFor(th *Thread, d int64, u *TimeUnit) any {
	if !awaitDone(th, t.done, span(d, u)) {
		panic(New0((*TimeoutException).Init0))
	}
	return t.report()
}

// GetDelay is Delayed.getDelay: the time to the next run in the unit.
func (t *ScheduledTask) GetDelay(u *TimeUnit) int64 {
	return u.Convert(int64(time.Until(t.next)), timeUnits[0])
}

// BlockingQueue is java.util.concurrent.BlockingQueue.
type BlockingQueue interface {
	Deque
	Put(th *Thread, e any)
	Take(th *Thread) any
	OfferFor(th *Thread, e any, d int64, u *TimeUnit) bool
	PollFor(th *Thread, d int64, u *TimeUnit) any
	RemainingCapacity() int32
	DrainTo(c Collection) int32
}
