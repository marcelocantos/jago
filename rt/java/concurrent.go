// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"math"
	"sync"
	"sync/atomic"
	"time"
)

// java.util.concurrent: TimeUnit, the atomic classes, locks and the
// synchronisers. Everything that blocks, or that Java defines by
// thread identity, takes the calling thread's token.

// TimeUnit is java.util.concurrent.TimeUnit.
type TimeUnit struct {
	Enum
	nanos int64
}

var timeUnits = rtEnum[TimeUnit]("NANOSECONDS", "MICROSECONDS", "MILLISECONDS", "SECONDS", "MINUTES", "HOURS", "DAYS")

var timeUnitClass = jdkEnumClass("java.util.concurrent.TimeUnit", enumAnys(timeUnits))

func init() {
	for i, n := range []int64{1, 1e3, 1e6, 1e9, 60e9, 3600e9, 86400e9} {
		timeUnits[i].nanos = n
	}
}

// The TimeUnit constants.
var (
	TimeUnitNanoseconds  = timeUnits[0]
	TimeUnitMicroseconds = timeUnits[1]
	TimeUnitMilliseconds = timeUnits[2]
	TimeUnitSeconds      = timeUnits[3]
	TimeUnitMinutes      = timeUnits[4]
	TimeUnitHours        = timeUnits[5]
	TimeUnitDays         = timeUnits[6]
)

func (u *TimeUnit) Class_() *Class { return timeUnitClass }

// TimeUnitValues is TimeUnit.values().
func TimeUnitValues() []*TimeUnit { return append([]*TimeUnit{}, timeUnits...) }

// convert converts d of unit u to units of to nanoseconds each,
// saturating as TimeUnit does.
func (u *TimeUnit) to(d int64, to int64) int64 {
	if u.nanos == to {
		return d
	}
	if u.nanos < to {
		return d / (to / u.nanos)
	}
	r := u.nanos / to
	if d > math.MaxInt64/r {
		return math.MaxInt64
	}
	if d < -(math.MaxInt64 / r) {
		return math.MinInt64
	}
	return d * r
}

func (u *TimeUnit) ToNanos(d int64) int64   { return u.to(d, 1) }
func (u *TimeUnit) ToMicros(d int64) int64  { return u.to(d, 1e3) }
func (u *TimeUnit) ToMillis(d int64) int64  { return u.to(d, 1e6) }
func (u *TimeUnit) ToSeconds(d int64) int64 { return u.to(d, 1e9) }
func (u *TimeUnit) ToMinutes(d int64) int64 { return u.to(d, 60e9) }
func (u *TimeUnit) ToHours(d int64) int64   { return u.to(d, 3600e9) }
func (u *TimeUnit) ToDays(d int64) int64    { return u.to(d, 86400e9) }

// Convert is TimeUnit.convert(long, TimeUnit).
func (u *TimeUnit) Convert(d int64, from *TimeUnit) int64 {
	return nonNullUnit(from).to(d, u.nanos)
}

// Sleep is TimeUnit.sleep.
func (u *TimeUnit) Sleep(th *Thread, d int64) {
	if d > 0 {
		ThreadSleep(th, u.ToMillis(d))
	}
}

// ToChronoUnit is TimeUnit.toChronoUnit.
func (u *TimeUnit) ToChronoUnit() *ChronoUnit {
	return []*ChronoUnit{ChronoUnitNanos, ChronoUnitMicros, ChronoUnitMillis, ChronoUnitSeconds, ChronoUnitMinutes, ChronoUnitHours, ChronoUnitDays}[u.Ordinal()]
}

func nonNullUnit(u *TimeUnit) *TimeUnit {
	if u == nil {
		panic(NewNullPointerException(NullString))
	}
	return u
}

// span is a timeout as a Go duration: 0 for a timeout that has
// already passed.
func span(d int64, u *TimeUnit) time.Duration {
	n := nonNullUnit(u).ToNanos(d)
	if n < 0 {
		return 0
	}
	return time.Duration(n)
}

// Atomics.

var (
	atomicIntegerClass   = jdkClass("java.util.concurrent.atomic.AtomicInteger", KindClass)
	atomicLongClass      = jdkClass("java.util.concurrent.atomic.AtomicLong", KindClass)
	atomicBooleanClass   = jdkClass("java.util.concurrent.atomic.AtomicBoolean", KindClass)
	atomicReferenceClass = jdkClass("java.util.concurrent.atomic.AtomicReference", KindClass)
	longAdderClass       = jdkClass("java.util.concurrent.atomic.LongAdder", KindClass)
	atomicIntArrayClass  = jdkClass("java.util.concurrent.atomic.AtomicIntegerArray", KindClass)
	atomicLongArrayClass = jdkClass("java.util.concurrent.atomic.AtomicLongArray", KindClass)
)

// AtomicInteger is java.util.concurrent.atomic.AtomicInteger.
type AtomicInteger struct {
	Object
	v atomic.Int32
}

// NewAtomicInteger is `new AtomicInteger(int)`.
func NewAtomicInteger(v int32) *AtomicInteger {
	a := &AtomicInteger{}
	a.SetSelf(a)
	a.v.Store(v)
	return a
}

func (a *AtomicInteger) Class_() *Class                { return atomicIntegerClass }
func (a *AtomicInteger) Get() int32                    { return a.v.Load() }
func (a *AtomicInteger) Set(v int32)                   { a.v.Store(v) }
func (a *AtomicInteger) GetAndSet(v int32) int32       { return a.v.Swap(v) }
func (a *AtomicInteger) IncrementAndGet() int32        { return a.v.Add(1) }
func (a *AtomicInteger) DecrementAndGet() int32        { return a.v.Add(-1) }
func (a *AtomicInteger) GetAndIncrement() int32        { return a.v.Add(1) - 1 }
func (a *AtomicInteger) GetAndDecrement() int32        { return a.v.Add(-1) + 1 }
func (a *AtomicInteger) AddAndGet(d int32) int32       { return a.v.Add(d) }
func (a *AtomicInteger) GetAndAdd(d int32) int32       { return a.v.Add(d) - d }
func (a *AtomicInteger) CompareAndSet(e, v int32) bool { return a.v.CompareAndSwap(e, v) }
func (a *AtomicInteger) ToString() string              { return IntToString(a.v.Load()) }
func (a *AtomicInteger) LongValue() int64              { return int64(a.v.Load()) }
func (a *AtomicInteger) IntValue() int32               { return a.v.Load() }
func (a *AtomicInteger) FloatValue() float32           { return float32(a.v.Load()) }
func (a *AtomicInteger) DoubleValue() float64          { return float64(a.v.Load()) }

// UpdateAndGet is updateAndGet(IntUnaryOperator).
func (a *AtomicInteger) UpdateAndGet(f IntUnaryOperator) int32 {
	for {
		old := a.v.Load()
		if next := f(old); a.v.CompareAndSwap(old, next) {
			return next
		}
	}
}

// GetAndUpdate is getAndUpdate(IntUnaryOperator).
func (a *AtomicInteger) GetAndUpdate(f IntUnaryOperator) int32 {
	for {
		old := a.v.Load()
		if a.v.CompareAndSwap(old, f(old)) {
			return old
		}
	}
}

// AccumulateAndGet is accumulateAndGet(int, IntBinaryOperator).
func (a *AtomicInteger) AccumulateAndGet(x int32, f IntBinaryOperator) int32 {
	return a.UpdateAndGet(func(old int32) int32 { return f(old, x) })
}

// GetAndAccumulate is getAndAccumulate(int, IntBinaryOperator).
func (a *AtomicInteger) GetAndAccumulate(x int32, f IntBinaryOperator) int32 {
	return a.GetAndUpdate(func(old int32) int32 { return f(old, x) })
}

// AtomicLong is java.util.concurrent.atomic.AtomicLong.
type AtomicLong struct {
	Object
	v atomic.Int64
}

// NewAtomicLong is `new AtomicLong(long)`.
func NewAtomicLong(v int64) *AtomicLong {
	a := &AtomicLong{}
	a.SetSelf(a)
	a.v.Store(v)
	return a
}

func (a *AtomicLong) Class_() *Class                { return atomicLongClass }
func (a *AtomicLong) Get() int64                    { return a.v.Load() }
func (a *AtomicLong) Set(v int64)                   { a.v.Store(v) }
func (a *AtomicLong) GetAndSet(v int64) int64       { return a.v.Swap(v) }
func (a *AtomicLong) IncrementAndGet() int64        { return a.v.Add(1) }
func (a *AtomicLong) DecrementAndGet() int64        { return a.v.Add(-1) }
func (a *AtomicLong) GetAndIncrement() int64        { return a.v.Add(1) - 1 }
func (a *AtomicLong) GetAndDecrement() int64        { return a.v.Add(-1) + 1 }
func (a *AtomicLong) AddAndGet(d int64) int64       { return a.v.Add(d) }
func (a *AtomicLong) GetAndAdd(d int64) int64       { return a.v.Add(d) - d }
func (a *AtomicLong) CompareAndSet(e, v int64) bool { return a.v.CompareAndSwap(e, v) }
func (a *AtomicLong) ToString() string              { return LongToString(a.v.Load()) }
func (a *AtomicLong) IntValue() int32               { return int32(a.v.Load()) }
func (a *AtomicLong) LongValue() int64              { return a.v.Load() }
func (a *AtomicLong) FloatValue() float32           { return float32(a.v.Load()) }
func (a *AtomicLong) DoubleValue() float64          { return float64(a.v.Load()) }

// UpdateAndGet is updateAndGet(LongUnaryOperator).
func (a *AtomicLong) UpdateAndGet(f LongUnaryOperator) int64 {
	for {
		old := a.v.Load()
		if next := f(old); a.v.CompareAndSwap(old, next) {
			return next
		}
	}
}

// GetAndUpdate is getAndUpdate(LongUnaryOperator).
func (a *AtomicLong) GetAndUpdate(f LongUnaryOperator) int64 {
	for {
		old := a.v.Load()
		if a.v.CompareAndSwap(old, f(old)) {
			return old
		}
	}
}

// AccumulateAndGet is accumulateAndGet(long, LongBinaryOperator).
func (a *AtomicLong) AccumulateAndGet(x int64, f LongBinaryOperator) int64 {
	return a.UpdateAndGet(func(old int64) int64 { return f(old, x) })
}

// GetAndAccumulate is getAndAccumulate(long, LongBinaryOperator).
func (a *AtomicLong) GetAndAccumulate(x int64, f LongBinaryOperator) int64 {
	return a.GetAndUpdate(func(old int64) int64 { return f(old, x) })
}

// AtomicBoolean is java.util.concurrent.atomic.AtomicBoolean.
type AtomicBoolean struct {
	Object
	v atomic.Bool
}

// NewAtomicBoolean is `new AtomicBoolean(boolean)`.
func NewAtomicBoolean(v bool) *AtomicBoolean {
	a := &AtomicBoolean{}
	a.SetSelf(a)
	a.v.Store(v)
	return a
}

func (a *AtomicBoolean) Class_() *Class               { return atomicBooleanClass }
func (a *AtomicBoolean) Get() bool                    { return a.v.Load() }
func (a *AtomicBoolean) Set(v bool)                   { a.v.Store(v) }
func (a *AtomicBoolean) GetAndSet(v bool) bool        { return a.v.Swap(v) }
func (a *AtomicBoolean) CompareAndSet(e, v bool) bool { return a.v.CompareAndSwap(e, v) }
func (a *AtomicBoolean) ToString() string             { return BooleanToString(a.v.Load()) }

// AtomicReference is java.util.concurrent.atomic.AtomicReference.
// compareAndSet compares references, as == does.
type AtomicReference struct {
	Object
	mu sync.Mutex
	v  any
}

// NewAtomicReference is `new AtomicReference<>(value)`.
func NewAtomicReference(v any) *AtomicReference {
	a := &AtomicReference{v: v}
	a.SetSelf(a)
	return a
}

func (a *AtomicReference) Class_() *Class { return atomicReferenceClass }

func (a *AtomicReference) Get() any {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.v
}

func (a *AtomicReference) Set(v any) {
	a.mu.Lock()
	a.v = v
	a.mu.Unlock()
}

func (a *AtomicReference) GetAndSet(v any) any {
	a.mu.Lock()
	defer a.mu.Unlock()
	old := a.v
	a.v = v
	return old
}

func (a *AtomicReference) CompareAndSet(e, v any) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !Same(a.v, e) {
		return false
	}
	a.v = v
	return true
}

// UpdateAndGet is updateAndGet(UnaryOperator): the function may run
// more than once when other threads interfere, as on the JVM.
func (a *AtomicReference) UpdateAndGet(f UnaryOperator) any {
	for {
		old := a.Get()
		if next := f(old); a.CompareAndSet(old, next) {
			return next
		}
	}
}

// GetAndUpdate is getAndUpdate(UnaryOperator).
func (a *AtomicReference) GetAndUpdate(f UnaryOperator) any {
	for {
		old := a.Get()
		if a.CompareAndSet(old, f(old)) {
			return old
		}
	}
}

// AccumulateAndGet is accumulateAndGet(x, BinaryOperator).
func (a *AtomicReference) AccumulateAndGet(x any, f BinaryOperator) any {
	return a.UpdateAndGet(func(old any) any { return f(old, x) })
}

// GetAndAccumulate is getAndAccumulate(x, BinaryOperator).
func (a *AtomicReference) GetAndAccumulate(x any, f BinaryOperator) any {
	return a.GetAndUpdate(func(old any) any { return f(old, x) })
}

func (a *AtomicReference) ToString() string { return Str(a.Get()) }

// LongAdder is java.util.concurrent.atomic.LongAdder.
type LongAdder struct {
	Object
	v atomic.Int64
}

// NewLongAdder is `new LongAdder()`.
func NewLongAdder() *LongAdder {
	a := &LongAdder{}
	a.SetSelf(a)
	return a
}

func (a *LongAdder) Class_() *Class       { return longAdderClass }
func (a *LongAdder) Add(d int64)          { a.v.Add(d) }
func (a *LongAdder) Increment()           { a.v.Add(1) }
func (a *LongAdder) Decrement()           { a.v.Add(-1) }
func (a *LongAdder) Sum() int64           { return a.v.Load() }
func (a *LongAdder) Reset()               { a.v.Store(0) }
func (a *LongAdder) SumThenReset() int64  { return a.v.Swap(0) }
func (a *LongAdder) IntValue() int32      { return int32(a.v.Load()) }
func (a *LongAdder) LongValue() int64     { return a.v.Load() }
func (a *LongAdder) FloatValue() float32  { return float32(a.v.Load()) }
func (a *LongAdder) DoubleValue() float64 { return float64(a.v.Load()) }
func (a *LongAdder) ToString() string     { return LongToString(a.v.Load()) }

// AtomicIntegerArray is java.util.concurrent.atomic.AtomicIntegerArray.
type AtomicIntegerArray struct {
	Object
	v []atomic.Int32
}

// NewAtomicIntegerArray is `new AtomicIntegerArray(int)`.
func NewAtomicIntegerArray(n int32) *AtomicIntegerArray {
	checkArrayLength(n)
	a := &AtomicIntegerArray{v: make([]atomic.Int32, n)}
	a.SetSelf(a)
	return a
}

// NewAtomicIntegerArrayOf is `new AtomicIntegerArray(int[])`.
func NewAtomicIntegerArrayOf(src []int32) *AtomicIntegerArray {
	if src == nil {
		panic(NewNullPointerException(NullString))
	}
	a := NewAtomicIntegerArray(int32(len(src)))
	for i, x := range src {
		a.v[i].Store(x)
	}
	return a
}

func (a *AtomicIntegerArray) at(i int32) *atomic.Int32 {
	if i < 0 || int(i) >= len(a.v) {
		panic(NewIndexOutOfBoundsException("index " + IntToString(i)))
	}
	return &a.v[i]
}

func (a *AtomicIntegerArray) Class_() *Class                   { return atomicIntArrayClass }
func (a *AtomicIntegerArray) Length() int32                    { return int32(len(a.v)) }
func (a *AtomicIntegerArray) Get(i int32) int32                { return a.at(i).Load() }
func (a *AtomicIntegerArray) Set(i, v int32)                   { a.at(i).Store(v) }
func (a *AtomicIntegerArray) GetAndSet(i, v int32) int32       { return a.at(i).Swap(v) }
func (a *AtomicIntegerArray) IncrementAndGet(i int32) int32    { return a.at(i).Add(1) }
func (a *AtomicIntegerArray) DecrementAndGet(i int32) int32    { return a.at(i).Add(-1) }
func (a *AtomicIntegerArray) GetAndIncrement(i int32) int32    { return a.at(i).Add(1) - 1 }
func (a *AtomicIntegerArray) GetAndDecrement(i int32) int32    { return a.at(i).Add(-1) + 1 }
func (a *AtomicIntegerArray) AddAndGet(i, d int32) int32       { return a.at(i).Add(d) }
func (a *AtomicIntegerArray) GetAndAdd(i, d int32) int32       { return a.at(i).Add(d) - d }
func (a *AtomicIntegerArray) CompareAndSet(i, e, v int32) bool { return a.at(i).CompareAndSwap(e, v) }

func (a *AtomicIntegerArray) ToString() string {
	out := make([]int32, len(a.v))
	for i := range a.v {
		out[i] = a.v[i].Load()
	}
	return ArraysToStringInts(out)
}

// AtomicLongArray is java.util.concurrent.atomic.AtomicLongArray.
type AtomicLongArray struct {
	Object
	v []atomic.Int64
}

// NewAtomicLongArray is `new AtomicLongArray(int)`.
func NewAtomicLongArray(n int32) *AtomicLongArray {
	checkArrayLength(n)
	a := &AtomicLongArray{v: make([]atomic.Int64, n)}
	a.SetSelf(a)
	return a
}

func (a *AtomicLongArray) at(i int32) *atomic.Int64 {
	if i < 0 || int(i) >= len(a.v) {
		panic(NewIndexOutOfBoundsException("index " + IntToString(i)))
	}
	return &a.v[i]
}

func (a *AtomicLongArray) Class_() *Class                   { return atomicLongArrayClass }
func (a *AtomicLongArray) Length() int32                    { return int32(len(a.v)) }
func (a *AtomicLongArray) Get(i int32) int64                { return a.at(i).Load() }
func (a *AtomicLongArray) Set(i int32, v int64)             { a.at(i).Store(v) }
func (a *AtomicLongArray) GetAndSet(i int32, v int64) int64 { return a.at(i).Swap(v) }
func (a *AtomicLongArray) IncrementAndGet(i int32) int64    { return a.at(i).Add(1) }
func (a *AtomicLongArray) DecrementAndGet(i int32) int64    { return a.at(i).Add(-1) }
func (a *AtomicLongArray) GetAndIncrement(i int32) int64    { return a.at(i).Add(1) - 1 }
func (a *AtomicLongArray) GetAndDecrement(i int32) int64    { return a.at(i).Add(-1) + 1 }
func (a *AtomicLongArray) AddAndGet(i int32, d int64) int64 { return a.at(i).Add(d) }
func (a *AtomicLongArray) GetAndAdd(i int32, d int64) int64 { return a.at(i).Add(d) - d }
func (a *AtomicLongArray) CompareAndSet(i int32, e, v int64) bool {
	return a.at(i).CompareAndSwap(e, v)
}

func (a *AtomicLongArray) ToString() string {
	out := make([]int64, len(a.v))
	for i := range a.v {
		out[i] = a.v[i].Load()
	}
	return ArraysToStringLongs(out)
}

// Locks.

// Lock is java.util.concurrent.locks.Lock.
type Lock interface {
	Lock(th *Thread)
	Unlock(th *Thread)
	TryLock(th *Thread) bool
	TryLockFor(th *Thread, d int64, u *TimeUnit) bool
	LockInterruptibly(th *Thread)
	NewCondition() *Condition
}

var (
	reentrantLockClass   = jdkClass("java.util.concurrent.locks.ReentrantLock", KindClass)
	readWriteLockClass   = jdkClass("java.util.concurrent.locks.ReentrantReadWriteLock", KindClass)
	countDownLatchClass  = jdkClass("java.util.concurrent.CountDownLatch", KindClass)
	semaphoreClass       = jdkClass("java.util.concurrent.Semaphore", KindClass)
	cyclicBarrierClass   = jdkClass("java.util.concurrent.CyclicBarrier", KindClass)
	brokenBarrierMessage = NullString
)

// ReentrantLock is java.util.concurrent.locks.ReentrantLock.
type ReentrantLock struct {
	Object
	l rlock
}

// NewReentrantLock is `new ReentrantLock()` (fairness makes no
// difference to what a program can rely on).
func NewReentrantLock() *ReentrantLock {
	l := &ReentrantLock{}
	l.SetSelf(l)
	return l
}

func (l *ReentrantLock) Class_() *Class { return reentrantLockClass }

func (l *ReentrantLock) Lock(th *Thread) { l.l.acquire(th, 1, -1, false) }

func (l *ReentrantLock) LockInterruptibly(th *Thread) {
	checkInterrupt(th)
	l.l.acquire(th, 1, -1, true)
}

func (l *ReentrantLock) TryLock(th *Thread) bool { return l.l.acquire(th, 1, 0, false) }

func (l *ReentrantLock) TryLockFor(th *Thread, d int64, u *TimeUnit) bool {
	checkInterrupt(th)
	return l.l.acquire(th, 1, span(d, u), true)
}

func (l *ReentrantLock) Unlock(th *Thread) {
	if !l.l.release(th) {
		panic(New0((*IllegalMonitorStateException).Init0))
	}
}

func (l *ReentrantLock) IsLocked() bool {
	l.l.mu.Lock()
	defer l.l.mu.Unlock()
	return l.l.owner != nil
}

func (l *ReentrantLock) IsHeldByCurrentThread(th *Thread) bool { return l.l.heldBy(th) }

func (l *ReentrantLock) GetHoldCount(th *Thread) int32 {
	l.l.mu.Lock()
	defer l.l.mu.Unlock()
	if l.l.owner != th {
		return 0
	}
	return l.l.count
}

func (l *ReentrantLock) NewCondition() *Condition {
	c := &Condition{l: &l.l}
	c.SetSelf(c)
	return c
}

// Condition is java.util.concurrent.locks.Condition.
type Condition struct {
	Object
	l  *rlock
	ws waitSet
}

// Await is Condition.await().
func (c *Condition) Await(th *Thread) {
	if _, ok := c.l.await(th, &c.ws, -1, true); !ok {
		panic(New0((*IllegalMonitorStateException).Init0))
	}
}

// AwaitFor is Condition.await(long, TimeUnit): false when the time
// passed without a signal.
func (c *Condition) AwaitFor(th *Thread, d int64, u *TimeUnit) bool {
	wait := span(d, u)
	if wait == 0 {
		if !c.l.heldBy(th) {
			panic(New0((*IllegalMonitorStateException).Init0))
		}
		checkInterrupt(th)
		return false
	}
	signalled, ok := c.l.await(th, &c.ws, wait, true)
	if !ok {
		panic(New0((*IllegalMonitorStateException).Init0))
	}
	return signalled
}

// AwaitUninterruptibly is Condition.awaitUninterruptibly.
func (c *Condition) AwaitUninterruptibly(th *Thread) {
	if _, ok := c.l.await(th, &c.ws, -1, false); !ok {
		panic(New0((*IllegalMonitorStateException).Init0))
	}
}

// Signal is Condition.signal.
func (c *Condition) Signal(th *Thread) {
	if !c.l.signal(th, &c.ws, false) {
		panic(New0((*IllegalMonitorStateException).Init0))
	}
}

// SignalAll is Condition.signalAll.
func (c *Condition) SignalAll(th *Thread) {
	if !c.l.signal(th, &c.ws, true) {
		panic(New0((*IllegalMonitorStateException).Init0))
	}
}

// ReentrantReadWriteLock is
// java.util.concurrent.locks.ReentrantReadWriteLock: any number of
// readers, or one writer, which may also read.
type ReentrantReadWriteLock struct {
	Object
	read, write rwLock
	mu          sync.Mutex
	writer      *Thread
	writes      int32
	readers     map[*Thread]int32
	changed     chan struct{}
	ws          []*Condition
}

// NewReentrantReadWriteLock is `new ReentrantReadWriteLock()`.
func NewReentrantReadWriteLock() *ReentrantReadWriteLock {
	l := &ReentrantReadWriteLock{readers: map[*Thread]int32{}}
	l.read.rw = l
	l.write = rwLock{rw: l, write: true}
	l.SetSelf(l)
	return l
}

func (l *ReentrantReadWriteLock) Class_() *Class { return readWriteLockClass }

// ReadLock is readLock().
func (l *ReentrantReadWriteLock) ReadLock() Lock { return &l.read }

// WriteLock is writeLock().
func (l *ReentrantReadWriteLock) WriteLock() Lock { return &l.write }

func (l *ReentrantReadWriteLock) wake() {
	if l.changed != nil {
		close(l.changed)
		l.changed = nil
	}
}

// take waits until can() holds and then runs it under the lock's
// mutex (can both tests and takes).
func (l *ReentrantReadWriteLock) take(th *Thread, d time.Duration, interruptible bool, can func() bool) bool {
	var deadline <-chan time.Time
	for {
		l.mu.Lock()
		if can() {
			l.mu.Unlock()
			return true
		}
		if d == 0 {
			l.mu.Unlock()
			return false
		}
		if l.changed == nil {
			l.changed = make(chan struct{})
		}
		ch := l.changed
		l.mu.Unlock()
		if d > 0 && deadline == nil {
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

type rwLock struct {
	rw    *ReentrantReadWriteLock
	write bool
}

func (k *rwLock) Class_() *Class {
	if k.write {
		return JDKClass("java.util.concurrent.locks.ReentrantReadWriteLock$WriteLock")
	}
	return JDKClass("java.util.concurrent.locks.ReentrantReadWriteLock$ReadLock")
}

func (k *rwLock) acquire(th *Thread, d time.Duration, interruptible bool) bool {
	l := k.rw
	if k.write {
		return l.take(th, d, interruptible, func() bool {
			if l.writer == th {
				l.writes++
				return true
			}
			if l.writer != nil || len(l.readers) > 0 {
				return false
			}
			l.writer, l.writes = th, 1
			return true
		})
	}
	return l.take(th, d, interruptible, func() bool {
		if l.writer != nil && l.writer != th {
			return false
		}
		l.readers[th]++
		return true
	})
}

func (k *rwLock) Lock(th *Thread) { k.acquire(th, -1, false) }

func (k *rwLock) LockInterruptibly(th *Thread) {
	checkInterrupt(th)
	k.acquire(th, -1, true)
}

func (k *rwLock) TryLock(th *Thread) bool { return k.acquire(th, 0, false) }

func (k *rwLock) TryLockFor(th *Thread, d int64, u *TimeUnit) bool {
	checkInterrupt(th)
	return k.acquire(th, span(d, u), true)
}

func (k *rwLock) Unlock(th *Thread) {
	l := k.rw
	l.mu.Lock()
	defer l.mu.Unlock()
	if k.write {
		if l.writer != th {
			panic(New0((*IllegalMonitorStateException).Init0))
		}
		if l.writes--; l.writes == 0 {
			l.writer = nil
			l.wake()
		}
		return
	}
	n := l.readers[th]
	if n == 0 {
		panic(New1((*IllegalMonitorStateException).InitM, "attempt to unlock read lock, not locked by current thread"))
	}
	if n == 1 {
		delete(l.readers, th)
		l.wake()
	} else {
		l.readers[th] = n - 1
	}
}

func (k *rwLock) NewCondition() *Condition {
	panic(NewUnsupportedOperationException(NullString))
}

// CountDownLatch is java.util.concurrent.CountDownLatch.
type CountDownLatch struct {
	Object
	mu    sync.Mutex
	count int64
	zero  chan struct{}
}

// NewCountDownLatch is `new CountDownLatch(int)`.
func NewCountDownLatch(n int32) *CountDownLatch {
	if n < 0 {
		panic(NewIllegalArgumentException("count < 0"))
	}
	l := &CountDownLatch{count: int64(n), zero: make(chan struct{})}
	l.SetSelf(l)
	if n == 0 {
		close(l.zero)
	}
	return l
}

func (l *CountDownLatch) Class_() *Class { return countDownLatchClass }

func (l *CountDownLatch) CountDown() {
	l.mu.Lock()
	if l.count > 0 {
		if l.count--; l.count == 0 {
			close(l.zero)
		}
	}
	l.mu.Unlock()
}

func (l *CountDownLatch) GetCount() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.count
}

// Await is await().
func (l *CountDownLatch) Await(th *Thread) {
	checkInterrupt(th)
	select {
	case <-l.zero:
	case <-th.wakeCh():
		th.interrupted.Store(false)
		panic(New0((*InterruptedException).Init0))
	}
}

// AwaitFor is await(long, TimeUnit).
func (l *CountDownLatch) AwaitFor(th *Thread, d int64, u *TimeUnit) bool {
	checkInterrupt(th)
	timer := time.NewTimer(span(d, u))
	defer timer.Stop()
	select {
	case <-l.zero:
		return true
	default:
	}
	select {
	case <-l.zero:
		return true
	case <-timer.C:
		return false
	case <-th.wakeCh():
		th.interrupted.Store(false)
		panic(New0((*InterruptedException).Init0))
	}
}

func (l *CountDownLatch) ToString() string {
	return "java.util.concurrent.CountDownLatch@" + IntToHexString(l.HashCode()) + "[Count = " + LongToString(l.GetCount()) + "]"
}

// Semaphore is java.util.concurrent.Semaphore.
type Semaphore struct {
	Object
	mu      sync.Mutex
	permits int32
	changed chan struct{}
}

// NewSemaphore is `new Semaphore(int)`.
func NewSemaphore(n int32) *Semaphore {
	s := &Semaphore{permits: n}
	s.SetSelf(s)
	return s
}

func (s *Semaphore) Class_() *Class { return semaphoreClass }

func (s *Semaphore) take(th *Thread, n int32, d time.Duration, interruptible bool) bool {
	if n < 0 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	var deadline <-chan time.Time
	for {
		s.mu.Lock()
		if s.permits >= n {
			s.permits -= n
			s.mu.Unlock()
			return true
		}
		if d == 0 {
			s.mu.Unlock()
			return false
		}
		if s.changed == nil {
			s.changed = make(chan struct{})
		}
		ch := s.changed
		s.mu.Unlock()
		if d > 0 && deadline == nil {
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

func (s *Semaphore) Acquire(th *Thread) { s.AcquireN(th, 1) }

func (s *Semaphore) AcquireN(th *Thread, n int32) {
	checkInterrupt(th)
	s.take(th, n, -1, true)
}

func (s *Semaphore) AcquireUninterruptibly(th *Thread) { s.take(th, 1, -1, false) }

func (s *Semaphore) TryAcquire(th *Thread) bool { return s.take(th, 1, 0, false) }

func (s *Semaphore) TryAcquireN(th *Thread, n int32) bool { return s.take(th, n, 0, false) }

func (s *Semaphore) TryAcquireFor(th *Thread, d int64, u *TimeUnit) bool {
	checkInterrupt(th)
	return s.take(th, 1, span(d, u), true)
}

func (s *Semaphore) Release() { s.ReleaseN(1) }

func (s *Semaphore) ReleaseN(n int32) {
	if n < 0 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	s.mu.Lock()
	s.permits += n
	if s.changed != nil {
		close(s.changed)
		s.changed = nil
	}
	s.mu.Unlock()
}

func (s *Semaphore) AvailablePermits() int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.permits
}

// DrainPermits is drainPermits.
func (s *Semaphore) DrainPermits() int32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.permits
	s.permits = 0
	return n
}

// CyclicBarrier is java.util.concurrent.CyclicBarrier, without
// breakage by timeout or interrupt: await blocks until the parties
// have arrived.
type CyclicBarrier struct {
	Object
	mu      sync.Mutex
	parties int32
	waiting int32
	action  Runnable
	gen     chan struct{}
}

// NewCyclicBarrier is `new CyclicBarrier(int)` and, with an action,
// `new CyclicBarrier(int, Runnable)`.
func NewCyclicBarrier(parties int32, action Runnable) *CyclicBarrier {
	if parties <= 0 {
		panic(New0((*IllegalArgumentException).Init0))
	}
	b := &CyclicBarrier{parties: parties, action: action, gen: make(chan struct{})}
	b.SetSelf(b)
	return b
}

func (b *CyclicBarrier) Class_() *Class    { return cyclicBarrierClass }
func (b *CyclicBarrier) GetParties() int32 { return b.parties }

// Await is await(): the arrival index, parties-1 for the first to
// arrive and 0 for the last.
func (b *CyclicBarrier) Await(th *Thread) int32 {
	checkInterrupt(th)
	b.mu.Lock()
	b.waiting++
	index := b.parties - b.waiting
	if index == 0 {
		// The last arrival runs the action and releases the others.
		defer b.mu.Unlock()
		if b.action != nil {
			b.action()
		}
		close(b.gen)
		b.gen = make(chan struct{})
		b.waiting = 0
		return 0
	}
	gen := b.gen
	b.mu.Unlock()
	<-gen
	return index
}
