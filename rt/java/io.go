// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"bufio"
	"io"
	"strings"
	"sync"
)

// The small part of java.io that service code writes text with:
// Writer, StringWriter and PrintWriter.

// Writer is java.io.Writer.
type Writer interface {
	WriteString(s string)
	Flush()
	Close()
}

var (
	stringWriterClass = jdkClass("java.io.StringWriter", KindClass)
	printWriterClass  = jdkClass("java.io.PrintWriter", KindClass)
)

// StringWriter is java.io.StringWriter.
type StringWriter struct {
	Object
	mu sync.Mutex
	b  strings.Builder
}

// NewStringWriter is `new StringWriter()`.
func NewStringWriter() *StringWriter {
	w := &StringWriter{}
	w.SetSelf(w)
	return w
}

func (w *StringWriter) Class_() *Class { return stringWriterClass }

func (w *StringWriter) WriteString(s string) {
	w.mu.Lock()
	w.b.WriteString(argString(s))
	w.mu.Unlock()
}

// WriteChar is write(int).
func (w *StringWriter) WriteChar(c int32) { w.WriteString(CharToString(uint16(c))) }

// Append is append(CharSequence).
func (w *StringWriter) Append(cs any) *StringWriter {
	w.WriteString(Str(cs))
	return w
}

func (w *StringWriter) Flush() {}
func (w *StringWriter) Close() {}

func (w *StringWriter) ToString() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return canonical(w.b.String())
}

// goWriter is a Writer over a Go io.Writer.
type goWriter struct {
	mu sync.Mutex
	w  *bufio.Writer
}

func (g *goWriter) WriteString(s string) {
	g.mu.Lock()
	writeJavaText(g.w, s)
	g.mu.Unlock()
}

func (g *goWriter) Flush() {
	g.mu.Lock()
	_ = g.w.Flush()
	g.mu.Unlock()
}

func (g *goWriter) Close() { g.Flush() }

// PrintWriter is java.io.PrintWriter.
type PrintWriter struct {
	Object
	out Writer
}

// NewPrintWriter is `new PrintWriter(Writer)`.
func NewPrintWriter(out Writer) *PrintWriter {
	if out == nil {
		panic(NewNullPointerException(NullString))
	}
	p := &PrintWriter{out: out}
	p.SetSelf(p)
	return p
}

// NewPrintWriterTo makes a PrintWriter over a Go writer: what a
// runtime pack returns for a response's writer.
func NewPrintWriterTo(w io.Writer) *PrintWriter {
	return NewPrintWriter(&goWriter{w: bufio.NewWriter(w)})
}

func (p *PrintWriter) Class_() *Class { return printWriterClass }

func (p *PrintWriter) text(s string) {
	if s == NullString {
		s = "null"
	}
	p.out.WriteString(s)
}

func (p *PrintWriter) WriteString(s string)    { p.out.WriteString(argString(s)) }
func (p *PrintWriter) WriteChar(c int32)       { p.text(CharToString(uint16(c))) }
func (p *PrintWriter) PrintString(s string)    { p.text(s) }
func (p *PrintWriter) PrintObject(x any)       { p.text(Str(x)) }
func (p *PrintWriter) PrintInt(v int32)        { p.text(IntToString(v)) }
func (p *PrintWriter) PrintLong(v int64)       { p.text(LongToString(v)) }
func (p *PrintWriter) PrintChar(v uint16)      { p.text(CharToString(v)) }
func (p *PrintWriter) PrintBoolean(v bool)     { p.text(BooleanToString(v)) }
func (p *PrintWriter) PrintDouble(v float64)   { p.text(DoubleToString(v)) }
func (p *PrintWriter) Println()                { p.text("\n") }
func (p *PrintWriter) PrintlnString(s string)  { p.text(s); p.text("\n") }
func (p *PrintWriter) PrintlnObject(x any)     { p.text(Str(x)); p.text("\n") }
func (p *PrintWriter) PrintlnInt(v int32)      { p.text(IntToString(v)); p.text("\n") }
func (p *PrintWriter) PrintlnLong(v int64)     { p.text(LongToString(v)); p.text("\n") }
func (p *PrintWriter) PrintlnChar(v uint16)    { p.text(CharToString(v)); p.text("\n") }
func (p *PrintWriter) PrintlnBoolean(v bool)   { p.text(BooleanToString(v)); p.text("\n") }
func (p *PrintWriter) PrintlnDouble(v float64) { p.text(DoubleToString(v)); p.text("\n") }
func (p *PrintWriter) Flush()                  { p.out.Flush() }
func (p *PrintWriter) Close()                  { p.out.Close() }

// Printf is printf(String, Object...) and format(String, Object...).
func (p *PrintWriter) Printf(format string, args []any) *PrintWriter {
	needEnglishDefault("PrintWriter.printf")
	f := &Formatter{out: p.text}
	f.format(format, args)
	return p
}

// Append is append(CharSequence).
func (p *PrintWriter) Append(cs any) *PrintWriter {
	p.text(Str(cs))
	return p
}
