// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"fmt"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"strings"
)

// Throwable is the Go type of every expression whose static type is a
// JDK throwable class (Throwable, Exception, RuntimeException, ...).
// The dynamic class is tested through the As_X methods, which the
// embedding chain promotes exactly as Java's hierarchy inherits.
type Throwable interface {
	Selfer
	As_Throwable() *ThrowableObject
	GetMessage() string
	GetLocalizedMessage() string
	GetCause() Throwable
	InitCause(cause Throwable) Throwable
	AddSuppressed(t Throwable)
	GetSuppressed() []Throwable
	GetStackTrace() []*StackTraceElement
	SetStackTrace(st []*StackTraceElement)
	FillInStackTrace() Throwable
	PrintStackTrace()
	ToString() string
	Class_() *Class
}

// ThrowableObject is java.lang.Throwable's state. Every exception
// class embeds it through its superclass chain.
type ThrowableObject struct {
	Object
	message    string
	cause      Throwable
	causeSet   bool
	suppressed []Throwable
}

// As_Throwable is the instanceof Throwable test.
func (t *ThrowableObject) As_Throwable() *ThrowableObject { return t }

// As_ThrowableObject is the same test under the name the embedding
// convention derives from the struct (As_<struct name>).
func (t *ThrowableObject) As_ThrowableObject() *ThrowableObject { return t }

// Class_ is the class of a plain Throwable.
func (t *ThrowableObject) Class_() *Class { return throwableClass }

// Init0 is Throwable().
func (t *ThrowableObject) Init0() { t.message = NullString }

// InitM is Throwable(String).
func (t *ThrowableObject) InitM(message string) { t.message = message }

// InitMC is Throwable(String, Throwable).
func (t *ThrowableObject) InitMC(message string, cause Throwable) {
	t.message = message
	t.cause = cause
	t.causeSet = true
}

// InitC is Throwable(Throwable): the message is the cause's toString.
func (t *ThrowableObject) InitC(cause Throwable) {
	t.message = NullString
	if cause != nil {
		t.message = cause.ToString()
	}
	t.cause = cause
	t.causeSet = true
}

// InitMCSW is the protected Throwable(String, Throwable, boolean,
// boolean).
func (t *ThrowableObject) InitMCSW(message string, cause Throwable, enableSuppression, writableStackTrace bool) {
	t.InitMC(message, cause)
}

// GetMessage is Throwable.getMessage.
func (t *ThrowableObject) GetMessage() string { return t.message }

// GetLocalizedMessage is Throwable.getLocalizedMessage: getMessage,
// dispatched virtually.
func (t *ThrowableObject) GetLocalizedMessage() string {
	return t.self.(Throwable).GetMessage()
}

// GetCause is Throwable.getCause.
func (t *ThrowableObject) GetCause() Throwable { return t.cause }

// InitCause is Throwable.initCause.
func (t *ThrowableObject) InitCause(cause Throwable) Throwable {
	if t.causeSet {
		causeText := "a null"
		if cause != nil {
			causeText = cause.ToString()
		}
		panic(New2((*IllegalStateException).InitMC, "Can't overwrite cause with "+causeText, t.self.(Throwable)))
	}
	if cause != nil && Same(cause.Self(), t.self) {
		panic(New2((*IllegalArgumentException).InitMC, "Self-causation not permitted", t.self.(Throwable)))
	}
	t.cause = cause
	t.causeSet = true
	return t.self.(Throwable)
}

// AddSuppressed is Throwable.addSuppressed.
func (t *ThrowableObject) AddSuppressed(s Throwable) {
	if s == nil {
		panic(NewNullPointerException("Cannot suppress a null exception."))
	}
	if Same(s.Self(), t.self) {
		panic(New2((*IllegalArgumentException).InitMC, "Self-suppression not permitted", s))
	}
	t.suppressed = append(t.suppressed, s)
}

// GetSuppressed is Throwable.getSuppressed.
func (t *ThrowableObject) GetSuppressed() []Throwable {
	return append([]Throwable{}, t.suppressed...)
}

// StackTraceElement is java.lang.StackTraceElement. Translated code
// has no Java stack: traces are empty.
type StackTraceElement struct{ Object }

// GetStackTrace is Throwable.getStackTrace: always empty.
func (t *ThrowableObject) GetStackTrace() []*StackTraceElement { return []*StackTraceElement{} }

// SetStackTrace is Throwable.setStackTrace.
func (t *ThrowableObject) SetStackTrace(st []*StackTraceElement) {}

// FillInStackTrace is Throwable.fillInStackTrace.
func (t *ThrowableObject) FillInStackTrace() Throwable { return t.self.(Throwable) }

// ToString is Throwable.toString: the class name, then ": " and the
// localized message when there is one.
func (t *ThrowableObject) ToString() string {
	self := t.self.(Throwable)
	name := self.Class_().GetName()
	if m := self.GetLocalizedMessage(); m != NullString {
		return name + ": " + m
	}
	return name
}

// PrintStackTrace is Throwable.printStackTrace: the throwable and its
// causes on standard error, without frames.
func (t *ThrowableObject) PrintStackTrace() {
	Flush()
	w := bufio.NewWriter(os.Stderr)
	defer w.Flush()
	writeTrace(w, t.self.(Throwable), "")
}

func writeTrace(w *bufio.Writer, t Throwable, caption string) {
	seen := map[any]bool{} // same:ok: Throwable pointers
	for t != nil && !seen[t.Self()] {
		seen[t.Self()] = true
		w.WriteString(caption + t.ToString() + "\n")
		for _, s := range t.GetSuppressed() {
			w.WriteString("\tSuppressed: " + s.ToString() + "\n")
		}
		t = t.GetCause()
		caption = "Caused by: "
	}
}

// Error makes a throwable usable as a Go error at a pack boundary.
func (t *ThrowableObject) Error() string { return t.self.(Throwable).ToString() }

// New0 allocates a runtime or pack class and runs a no-argument
// constructor: New0((*java.RuntimeException).Init0).
func New0[T any, P interface {
	*T
	SetSelf(any)
}](init func(P)) P {
	p := P(new(T))
	p.SetSelf(p)
	init(p)
	return p
}

// New1 is New0 for a one-argument constructor.
func New1[T any, P interface {
	*T
	SetSelf(any)
}, A any](init func(P, A), a A) P {
	p := P(new(T))
	p.SetSelf(p)
	init(p, a)
	return p
}

// New2 is New0 for a two-argument constructor.
func New2[T any, P interface {
	*T
	SetSelf(any)
}, A, B any](init func(P, A, B), a A, b B) P {
	p := P(new(T))
	p.SetSelf(p)
	init(p, a, b)
	return p
}

// New3 is New0 for a three-argument constructor.
func New3[T any, P interface {
	*T
	SetSelf(any)
}, A, B, C any](init func(P, A, B, C), a A, b B, c C) P {
	p := P(new(T))
	p.SetSelf(p)
	init(p, a, b, c)
	return p
}

// New4 is New0 for a four-argument constructor.
func New4[T any, P interface {
	*T
	SetSelf(any)
}, A, B, C, D any](init func(P, A, B, C, D), a A, b B, c C, d D) P {
	p := P(new(T))
	p.SetSelf(p)
	init(p, a, b, c, d)
	return p
}

// The JDK exception classes. Each embeds its superclass, so the As_X
// methods are inherited as Java inherits the types.

var throwableClass = jdkClass("java.lang.Throwable", KindClass)

type Exception struct{ ThrowableObject }

var exceptionClass = jdkClass("java.lang.Exception", KindClass)

func (e *Exception) As_Exception() *Exception { return e }
func (e *Exception) Class_() *Class           { return exceptionClass }

type Error struct{ ThrowableObject }

var errorClass = jdkClass("java.lang.Error", KindClass)

func (e *Error) As_Error() *Error { return e }
func (e *Error) Class_() *Class   { return errorClass }

type RuntimeException struct{ Exception }

var runtimeExceptionClass = jdkClass("java.lang.RuntimeException", KindClass)

func (e *RuntimeException) As_RuntimeException() *RuntimeException { return e }
func (e *RuntimeException) Class_() *Class                         { return runtimeExceptionClass }

type IllegalArgumentException struct{ RuntimeException }

var illegalArgumentExceptionClass = jdkClass("java.lang.IllegalArgumentException", KindClass)

func (e *IllegalArgumentException) As_IllegalArgumentException() *IllegalArgumentException { return e }
func (e *IllegalArgumentException) Class_() *Class {
	return illegalArgumentExceptionClass
}

type IllegalStateException struct{ RuntimeException }

var illegalStateExceptionClass = jdkClass("java.lang.IllegalStateException", KindClass)

func (e *IllegalStateException) As_IllegalStateException() *IllegalStateException { return e }
func (e *IllegalStateException) Class_() *Class                                   { return illegalStateExceptionClass }

type NullPointerException struct{ RuntimeException }

var nullPointerExceptionClass = jdkClass("java.lang.NullPointerException", KindClass)

func (e *NullPointerException) As_NullPointerException() *NullPointerException { return e }
func (e *NullPointerException) Class_() *Class                                 { return nullPointerExceptionClass }

type ArithmeticException struct{ RuntimeException }

var arithmeticExceptionClass = jdkClass("java.lang.ArithmeticException", KindClass)

func (e *ArithmeticException) As_ArithmeticException() *ArithmeticException { return e }
func (e *ArithmeticException) Class_() *Class                               { return arithmeticExceptionClass }

type ClassCastException struct{ RuntimeException }

var classCastExceptionClass = jdkClass("java.lang.ClassCastException", KindClass)

func (e *ClassCastException) As_ClassCastException() *ClassCastException { return e }
func (e *ClassCastException) Class_() *Class                             { return classCastExceptionClass }

type IndexOutOfBoundsException struct{ RuntimeException }

var indexOutOfBoundsExceptionClass = jdkClass("java.lang.IndexOutOfBoundsException", KindClass)

func (e *IndexOutOfBoundsException) As_IndexOutOfBoundsException() *IndexOutOfBoundsException {
	return e
}
func (e *IndexOutOfBoundsException) Class_() *Class { return indexOutOfBoundsExceptionClass }

// InitI is IndexOutOfBoundsException(int).
func (e *IndexOutOfBoundsException) InitI(index int32) {
	e.InitM("Index out of range: " + IntToString(index))
}

type ArrayIndexOutOfBoundsException struct{ IndexOutOfBoundsException }

var arrayIndexOutOfBoundsExceptionClass = jdkClass("java.lang.ArrayIndexOutOfBoundsException", KindClass)

func (e *ArrayIndexOutOfBoundsException) As_ArrayIndexOutOfBoundsException() *ArrayIndexOutOfBoundsException {
	return e
}
func (e *ArrayIndexOutOfBoundsException) Class_() *Class { return arrayIndexOutOfBoundsExceptionClass }

// InitI is ArrayIndexOutOfBoundsException(int).
func (e *ArrayIndexOutOfBoundsException) InitI(index int32) {
	e.InitM("Array index out of range: " + IntToString(index))
}

type StringIndexOutOfBoundsException struct{ IndexOutOfBoundsException }

var stringIndexOutOfBoundsExceptionClass = jdkClass("java.lang.StringIndexOutOfBoundsException", KindClass)

func (e *StringIndexOutOfBoundsException) As_StringIndexOutOfBoundsException() *StringIndexOutOfBoundsException {
	return e
}
func (e *StringIndexOutOfBoundsException) Class_() *Class {
	return stringIndexOutOfBoundsExceptionClass
}

// InitI is StringIndexOutOfBoundsException(int).
func (e *StringIndexOutOfBoundsException) InitI(index int32) {
	e.InitM("String index out of range: " + IntToString(index))
}

type NegativeArraySizeException struct{ RuntimeException }

var negativeArraySizeExceptionClass = jdkClass("java.lang.NegativeArraySizeException", KindClass)

func (e *NegativeArraySizeException) As_NegativeArraySizeException() *NegativeArraySizeException {
	return e
}
func (e *NegativeArraySizeException) Class_() *Class { return negativeArraySizeExceptionClass }

type ArrayStoreException struct{ RuntimeException }

var arrayStoreExceptionClass = jdkClass("java.lang.ArrayStoreException", KindClass)

func (e *ArrayStoreException) As_ArrayStoreException() *ArrayStoreException { return e }
func (e *ArrayStoreException) Class_() *Class                               { return arrayStoreExceptionClass }

type UnsupportedOperationException struct{ RuntimeException }

var unsupportedOperationExceptionClass = jdkClass("java.lang.UnsupportedOperationException", KindClass)

func (e *UnsupportedOperationException) As_UnsupportedOperationException() *UnsupportedOperationException {
	return e
}
func (e *UnsupportedOperationException) Class_() *Class { return unsupportedOperationExceptionClass }

type NumberFormatException struct{ IllegalArgumentException }

var numberFormatExceptionClass = jdkClass("java.lang.NumberFormatException", KindClass)

func (e *NumberFormatException) As_NumberFormatException() *NumberFormatException { return e }
func (e *NumberFormatException) Class_() *Class                                   { return numberFormatExceptionClass }

type NoSuchElementException struct{ RuntimeException }

var noSuchElementExceptionClass = jdkClass("java.util.NoSuchElementException", KindClass)

func (e *NoSuchElementException) As_NoSuchElementException() *NoSuchElementException { return e }
func (e *NoSuchElementException) Class_() *Class                                     { return noSuchElementExceptionClass }

type ConcurrentModificationException struct{ RuntimeException }

var concurrentModificationExceptionClass = jdkClass("java.util.ConcurrentModificationException", KindClass)

func (e *ConcurrentModificationException) As_ConcurrentModificationException() *ConcurrentModificationException {
	return e
}
func (e *ConcurrentModificationException) Class_() *Class {
	return concurrentModificationExceptionClass
}

type EmptyStackException struct{ RuntimeException }

var emptyStackExceptionClass = jdkClass("java.util.EmptyStackException", KindClass)

func (e *EmptyStackException) As_EmptyStackException() *EmptyStackException { return e }
func (e *EmptyStackException) Class_() *Class                               { return emptyStackExceptionClass }

type DateTimeException struct{ RuntimeException }

var dateTimeExceptionClass = jdkClass("java.time.DateTimeException", KindClass)

func (e *DateTimeException) As_DateTimeException() *DateTimeException { return e }
func (e *DateTimeException) Class_() *Class                           { return dateTimeExceptionClass }

type ZoneRulesException struct{ DateTimeException }

var zoneRulesExceptionClass = jdkClass("java.time.zone.ZoneRulesException", KindClass)

func (e *ZoneRulesException) As_ZoneRulesException() *ZoneRulesException { return e }
func (e *ZoneRulesException) Class_() *Class                             { return zoneRulesExceptionClass }

type DateTimeParseException struct{ DateTimeException }

var dateTimeParseExceptionClass = jdkClass("java.time.format.DateTimeParseException", KindClass)

func (e *DateTimeParseException) As_DateTimeParseException() *DateTimeParseException { return e }
func (e *DateTimeParseException) Class_() *Class                                     { return dateTimeParseExceptionClass }

type UnsupportedTemporalTypeException struct{ DateTimeException }

var unsupportedTemporalTypeExceptionClass = jdkClass("java.time.temporal.UnsupportedTemporalTypeException", KindClass)

func (e *UnsupportedTemporalTypeException) As_UnsupportedTemporalTypeException() *UnsupportedTemporalTypeException {
	return e
}
func (e *UnsupportedTemporalTypeException) Class_() *Class {
	return unsupportedTemporalTypeExceptionClass
}

type IOException struct{ Exception }

var ioExceptionClass = jdkClass("java.io.IOException", KindClass)

func (e *IOException) As_IOException() *IOException { return e }
func (e *IOException) Class_() *Class               { return ioExceptionClass }

type UncheckedIOException struct{ RuntimeException }

var uncheckedIOExceptionClass = jdkClass("java.io.UncheckedIOException", KindClass)

func (e *UncheckedIOException) As_UncheckedIOException() *UncheckedIOException { return e }
func (e *UncheckedIOException) Class_() *Class                                 { return uncheckedIOExceptionClass }

type InterruptedException struct{ Exception }

var interruptedExceptionClass = jdkClass("java.lang.InterruptedException", KindClass)

func (e *InterruptedException) As_InterruptedException() *InterruptedException { return e }
func (e *InterruptedException) Class_() *Class                                 { return interruptedExceptionClass }

type IllegalMonitorStateException struct{ RuntimeException }

var illegalMonitorStateExceptionClass = jdkClass("java.lang.IllegalMonitorStateException", KindClass)

func (e *IllegalMonitorStateException) As_IllegalMonitorStateException() *IllegalMonitorStateException {
	return e
}
func (e *IllegalMonitorStateException) Class_() *Class { return illegalMonitorStateExceptionClass }

type IllegalThreadStateException struct{ IllegalArgumentException }

var illegalThreadStateExceptionClass = jdkClass("java.lang.IllegalThreadStateException", KindClass)

func (e *IllegalThreadStateException) As_IllegalThreadStateException() *IllegalThreadStateException {
	return e
}
func (e *IllegalThreadStateException) Class_() *Class { return illegalThreadStateExceptionClass }

type CloneNotSupportedException struct{ Exception }

var cloneNotSupportedExceptionClass = jdkClass("java.lang.CloneNotSupportedException", KindClass)

func (e *CloneNotSupportedException) As_CloneNotSupportedException() *CloneNotSupportedException {
	return e
}
func (e *CloneNotSupportedException) Class_() *Class { return cloneNotSupportedExceptionClass }

type TimeoutException struct{ Exception }

var timeoutExceptionClass = jdkClass("java.util.concurrent.TimeoutException", KindClass)

func (e *TimeoutException) As_TimeoutException() *TimeoutException { return e }
func (e *TimeoutException) Class_() *Class                         { return timeoutExceptionClass }

type ExecutionException struct{ Exception }

var executionExceptionClass = jdkClass("java.util.concurrent.ExecutionException", KindClass)

func (e *ExecutionException) As_ExecutionException() *ExecutionException { return e }
func (e *ExecutionException) Class_() *Class                             { return executionExceptionClass }

type AssertionError struct{ Error }

var assertionErrorClass = jdkClass("java.lang.AssertionError", KindClass)

func (e *AssertionError) As_AssertionError() *AssertionError { return e }
func (e *AssertionError) Class_() *Class                     { return assertionErrorClass }

// InitO is AssertionError(Object): the detail's string form, and the
// detail as cause when it is a throwable.
func (e *AssertionError) InitO(detail any) {
	e.InitM(Str(detail))
	if t, ok := detail.(Throwable); ok {
		e.cause = t
		e.causeSet = true
	}
}

type LinkageError struct{ Error }

var linkageErrorClass = jdkClass("java.lang.LinkageError", KindClass)

func (e *LinkageError) As_LinkageError() *LinkageError { return e }
func (e *LinkageError) Class_() *Class                 { return linkageErrorClass }

type ExceptionInInitializerError struct{ LinkageError }

var exceptionInInitializerErrorClass = jdkClass("java.lang.ExceptionInInitializerError", KindClass)

func (e *ExceptionInInitializerError) As_ExceptionInInitializerError() *ExceptionInInitializerError {
	return e
}
func (e *ExceptionInInitializerError) Class_() *Class { return exceptionInInitializerErrorClass }

// InitC is ExceptionInInitializerError(Throwable): no message.
func (e *ExceptionInInitializerError) InitC(cause Throwable) {
	e.message = NullString
	e.cause = cause
	e.causeSet = true
}

type NoClassDefFoundError struct{ LinkageError }

var noClassDefFoundErrorClass = jdkClass("java.lang.NoClassDefFoundError", KindClass)

func (e *NoClassDefFoundError) As_NoClassDefFoundError() *NoClassDefFoundError { return e }
func (e *NoClassDefFoundError) Class_() *Class                                 { return noClassDefFoundErrorClass }

type MatchException struct{ RuntimeException }

var matchExceptionClass = jdkClass("java.lang.MatchException", KindClass)

func (e *MatchException) As_MatchException() *MatchException { return e }
func (e *MatchException) Class_() *Class                     { return matchExceptionClass }

type StackOverflowError struct{ Error }

var stackOverflowErrorClass = jdkClass("java.lang.StackOverflowError", KindClass)

func (e *StackOverflowError) As_StackOverflowError() *StackOverflowError { return e }
func (e *StackOverflowError) Class_() *Class                             { return stackOverflowErrorClass }

type OutOfMemoryError struct{ Error }

var outOfMemoryErrorClass = jdkClass("java.lang.OutOfMemoryError", KindClass)

func (e *OutOfMemoryError) As_OutOfMemoryError() *OutOfMemoryError { return e }
func (e *OutOfMemoryError) Class_() *Class                         { return outOfMemoryErrorClass }

// NewOutOfMemoryError is the OutOfMemoryError the JDK throws for a
// length past its limits (not for running out of heap).
func NewOutOfMemoryError(msg string) *OutOfMemoryError {
	return New1((*OutOfMemoryError).InitM, msg)
}

// Constructors for the exceptions the runtime itself raises.

func NewNullPointerException(msg string) *NullPointerException {
	return New1((*NullPointerException).InitM, msg)
}

func NewArithmeticException(msg string) *ArithmeticException {
	return New1((*ArithmeticException).InitM, msg)
}

func NewIllegalArgumentException(msg string) *IllegalArgumentException {
	return New1((*IllegalArgumentException).InitM, msg)
}

func NewIllegalStateException(msg string) *IllegalStateException {
	return New1((*IllegalStateException).InitM, msg)
}

func NewIndexOutOfBoundsException(msg string) *IndexOutOfBoundsException {
	return New1((*IndexOutOfBoundsException).InitM, msg)
}

func NewNumberFormatException(msg string) *NumberFormatException {
	return New1((*NumberFormatException).InitM, msg)
}

func NewUnsupportedOperationException(msg string) *UnsupportedOperationException {
	return New1((*UnsupportedOperationException).InitM, msg)
}

func NewNoSuchElementException(msg string) *NoSuchElementException {
	return New1((*NoSuchElementException).InitM, msg)
}

func NewNegativeArraySizeException(msg string) *NegativeArraySizeException {
	return New1((*NegativeArraySizeException).InitM, msg)
}

func NewDateTimeException(msg string) *DateTimeException {
	return New1((*DateTimeException).InitM, msg)
}

func newConcurrentModification() *ConcurrentModificationException {
	return New0((*ConcurrentModificationException).Init0)
}

func newStringIndexOutOfBounds(msg string) *IndexOutOfBoundsException {
	e := New1((*StringIndexOutOfBoundsException).InitM, msg)
	return &e.IndexOutOfBoundsException
}

// classCast builds the JVM's ClassCastException for value x and target
// class.
func classCast(x any, target *Class) Throwable {
	from := GetClass(x)
	var b strings.Builder
	b.WriteString("class " + from.name + " cannot be cast to class " + target.name + " (")
	if from.module() == target.module() {
		b.WriteString(from.name + " and " + target.name + " are in " + from.module())
	} else {
		b.WriteString(from.name + " is in " + from.module() + "; " + target.name + " is in " + target.module())
	}
	b.WriteString(")")
	return New1((*ClassCastException).InitM, b.String())
}

// Null checks. Translated code checks every dereference so the
// NullPointerException carries the JVM's helpful message, which the
// translator computes from the expression.

// NN checks a pointer or interface value.
func NN[T comparable](v T, msg string) T {
	var zero T
	if Same(v, zero) {
		panic(NewNullPointerException(msg))
	}
	return v
}

// NNS checks a String.
func NNS(s string, msg string) string {
	if s == NullString {
		panic(NewNullPointerException(msg))
	}
	return s
}

// NNA checks an array.
func NNA[T any](a []T, msg string) []T {
	if a == nil {
		panic(NewNullPointerException(msg))
	}
	return a
}

// NNF checks a functional-interface value.
func NNF[F any](f F, msg string) F {
	if v := reflect.ValueOf(f); !v.IsValid() || v.IsNil() {
		panic(NewNullPointerException(msg))
	}
	return f
}

// Throw is the operand of a throw statement: the most-derived object,
// or the NullPointerException Java raises for `throw null`.
func Throw(t Throwable, msg string) any {
	if t == nil {
		return NewNullPointerException(msg).Self()
	}
	return t.Self()
}

// Caught converts a recovered panic value to the Java throwable a
// catch clause tests. A Go run-time panic becomes the exception the
// JVM would have thrown at that point. Any other value (a Go-level
// failure, a NotTranslated stub) is not a Java throwable: Caught
// returns nil and the caller panics again with the original value.
func Caught(r any) Throwable {
	switch v := r.(type) {
	case Throwable:
		return v
	case *runtime.TypeAssertionError:
		return New1((*ClassCastException).InitM, strings.TrimPrefix(v.Error(), "interface conversion: "))
	case runtime.Error:
		msg := v.Error()
		switch {
		case strings.Contains(msg, "nil pointer dereference"), strings.Contains(msg, "nil map"):
			return New0((*NullPointerException).Init0)
		case strings.Contains(msg, "divide by zero"):
			return NewArithmeticException("/ by zero")
		case strings.Contains(msg, "out of range"):
			return New1((*ArrayIndexOutOfBoundsException).InitM, boundsMessage(msg))
		case strings.Contains(msg, "makeslice"):
			return NewNegativeArraySizeException(NullString)
		case strings.Contains(msg, "stack overflow"):
			return New0((*StackOverflowError).Init0)
		}
	}
	return nil
}

// boundsMessage rewrites Go's "index out of range [5] with length 3"
// as the JVM's "Index 5 out of bounds for length 3".
func boundsMessage(msg string) string {
	i := strings.Index(msg, "[")
	j := strings.Index(msg, "]")
	if i < 0 || j < i {
		return NullString
	}
	index := msg[i+1 : j]
	if _, err := strconv.Atoi(index); err != nil {
		return NullString
	}
	out := "Index " + index + " out of bounds for length "
	if k := strings.Index(msg, "with length "); k >= 0 {
		return out + msg[k+len("with length "):]
	}
	return out + "?"
}

// Close is the deferred close of a try-with-resources resource. It
// must be the deferred function itself. When the body is unwinding
// with an exception, an exception from close is added to it as
// suppressed; otherwise close's own exception propagates.
func Close(closeFn func()) {
	p := recover()
	if p == nil {
		closeFn()
		return
	}
	primary := Caught(p)
	func() {
		defer func() {
			x := recover()
			if x == nil {
				return
			}
			if s := Caught(x); s != nil && primary != nil {
				primary.AddSuppressed(s)
				return
			}
			panic(x)
		}()
		closeFn()
	}()
	if primary != nil {
		panic(primary.Self())
	}
	panic(p)
}

// RunMain runs a translated main method the way the java launcher
// does: an uncaught throwable is reported on standard error and the
// process exits with status 1.
func RunMain(main func()) {
	if err := CheckDefaultLocale(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(ExitUnsupportedLocale)
	}
	status := func() (status int) {
		defer func() {
			r := recover()
			if r == nil {
				return
			}
			t := Caught(r)
			Flush()
			if t == nil {
				panic(r)
			}
			w := bufio.NewWriter(os.Stderr)
			writeTrace(w, t, "Exception in thread \"main\" ")
			w.Flush()
			status = 1
		}()
		main()
		return 0
	}()
	// The JVM ends when the last thread that is not a daemon has.
	liveWait()
	Flush()
	if status != 0 {
		os.Exit(status)
	}
}
