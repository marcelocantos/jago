// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package model is the typed model of an application's own code. Its
// shape is the same whether a class came with source or not:
// declarations, annotations, descriptors and each method's calls
// always come from the class file. A class with source also carries
// javac's attributed trees, which the faithful source lane translates.
package model

import (
	"fmt"
	"sort"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/frontend"
)

// Model is every class of the application plus its class path.
type Model struct {
	App     *appjar.App
	Classes map[string]*Class // the application's own classes
	Names   []string          // sorted keys of Classes
	// Diagnostics are the things the model could not attach, each with
	// file and line where known. Never silently dropped.
	Diagnostics []Diagnostic
}

// Diagnostic is one counted problem. An error is something the model
// could not attach or read; a note is something a consumer should know
// and that loses nothing.
type Diagnostic struct {
	Severity string `json:"severity"` // error, note
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Class    string `json:"class,omitempty"`
	Message  string `json:"message"`
}

// Errors counts the diagnostics that are errors.
func (m *Model) Errors() int {
	n := 0
	for _, d := range m.Diagnostics {
		if d.Severity == "error" {
			n++
		}
	}
	return n
}

func (d Diagnostic) String() string {
	loc := d.File
	if loc == "" {
		loc = d.Class
	}
	return fmt.Sprintf("%s:%d: %s", loc, d.Line, d.Message)
}

// Class is one application class.
type Class struct {
	Name    string
	Decl    *classfile.Class
	File    string         // source file, "" when there is no source
	Tree    *frontend.Node // CLASS node, nil when there is no source
	Methods []*Method
	Fields  []*Field
}

// Field is one declared field.
type Field struct {
	Class *Class
	Decl  *classfile.Member
	Tree  *frontend.Node // VARIABLE node, nil without source
}

// Method is one declared method or constructor.
type Method struct {
	Class *Class
	Decl  *classfile.Member
	// Tree is the METHOD node; nil when there is no source or the
	// compiler generated the method (see Implicit).
	Tree *frontend.Node
	// Implicit is set for methods the compiler writes without a tree:
	// lambda bodies, bridges, enum values/valueOf, a record's implicit
	// members, and the static initialiser.
	Implicit bool
	// Inits are the initialisers the compiler folds into this method:
	// for a constructor, the instance field initialisers and instance
	// blocks (unless it delegates to this(...)); for the static
	// initialiser, the static ones. Each is a VARIABLE or BLOCK node.
	Inits []*frontend.Node
}

// Call is one use of a method or constructor by a method body.
type Call struct {
	Owner, Name, Desc string
	Line              int
}

// Key identifies the callee without its owner. Source names the
// declaring class and bytecode the receiver's static type, so the
// owner differs for inherited members.
func (c Call) Key() string { return c.Name + c.Desc }

// Build joins the loaded application with the exported source trees.
// units may be nil: every class is then bytecode-only.
func Build(app *appjar.App, units []*frontend.Unit) *Model {
	m := &Model{App: app, Classes: map[string]*Class{}}
	trees := map[string]*frontend.Node{}
	files := map[string]string{}
	for _, u := range units {
		u.Tree.Walk(func(n *frontend.Node) bool {
			switch n.Kind {
			case "CLASS", "INTERFACE", "ENUM", "RECORD", "ANNOTATION_TYPE":
				if n.Sym != nil && n.Sym.Owner != "" {
					trees[n.Sym.Owner] = n
					files[n.Sym.Owner] = u.File
				}
			}
			return true
		})
	}
	for _, skipped := range app.Skipped {
		if rest, ok := strings.CutPrefix(skipped, appjar.OriginApp+": "); ok {
			file, why, _ := strings.Cut(rest, ": ")
			m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", File: file, Message: "class file could not be read: " + why})
		}
	}
	for _, dup := range app.Duplicates {
		m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", File: dup, Message: "class file names a class that an earlier entry already defines; the earlier one is used and this one is not in the model"})
	}
	if app.ModuleInfo {
		m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "note", File: "module-info.class", Message: "the module descriptor is not part of the model"})
	}
	for name, tree := range trees {
		if _, ok := app.Classes[name]; !ok || app.Classes[name].Origin != appjar.OriginApp {
			m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", File: files[name], Line: tree.Line, Class: name, Message: "source class has no class file in the application: its tree is not in the model"})
		}
	}
	for _, name := range app.AppClasses() {
		e := app.Classes[name]
		c := &Class{Name: name, Decl: e.Class, Tree: trees[name], File: files[name]}
		m.Classes[name] = c
		m.Names = append(m.Names, name)
		line := classLine(e.Class)
		if c.Tree != nil {
			line = c.Tree.Line
		}
		byKey := map[string]*frontend.Node{}
		var ctors []*frontend.Node
		fieldTrees := map[string]*frontend.Node{}
		var instInits, staticInits []*frontend.Node
		for _, mem := range c.Tree.Children("members") {
			switch mem.Kind {
			case "METHOD":
				if mem.Sym == nil {
					continue
				}
				byKey[mem.Sym.Name+mem.Sym.Desc] = mem
				if mem.Sym.Name == "<init>" {
					ctors = append(ctors, mem)
				}
			case "VARIABLE":
				if mem.Sym != nil {
					fieldTrees[mem.Sym.Name] = mem
					if mem.Child("initializer") != nil {
						if mem.Sym.Static {
							staticInits = append(staticInits, mem)
						} else {
							instInits = append(instInits, mem)
						}
					}
				}
			case "BLOCK":
				if mem.Bool("isStatic") {
					staticInits = append(staticInits, mem)
				} else {
					instInits = append(instInits, mem)
				}
			}
		}
		for _, f := range e.Class.Fields {
			c.Fields = append(c.Fields, &Field{Class: c, Decl: f, Tree: fieldTrees[f.Name]})
		}
		ctorTree := matchConstructors(e.Class, ctors)
		for _, md := range e.Class.Methods {
			meth := &Method{Class: c, Decl: md}
			if md.Code != nil && md.Code.Err != nil {
				m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", File: classFile(e.Class), Line: methodLine(md), Class: name, Message: "bytecode of " + md.Name + md.Descriptor + " could not be decoded: " + md.Code.Err.Error() + noLine(methodLine(md))})
			}
			switch md.Name {
			case "<init>":
				meth.Tree = ctorTree[md]
				if meth.Tree != nil && !delegates(meth.Tree) {
					meth.Inits = instInits
				}
			case "<clinit>":
				meth.Inits = staticInits
			default:
				meth.Tree = byKey[md.Name+md.Descriptor]
			}
			if meth.Tree == nil {
				meth.Implicit = implicit(e.Class, md)
				if c.Tree != nil && !meth.Implicit {
					m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", File: c.File, Line: methodLine(md), Class: name, Message: "method " + md.Name + md.Descriptor + " has no source tree, or its tree could not be matched to it unambiguously" + noLine(methodLine(md))})
				}
			}
			c.Methods = append(c.Methods, meth)
		}
		switch {
		case units == nil || c.Tree != nil:
		case strings.HasSuffix(name, "package-info") || name == "module-info":
			m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "note", File: classFile(e.Class), Line: 1, Class: name, Message: "no tree is exported for " + name[strings.LastIndexByte(name, '/')+1:] + "; its annotations are in the class file"})
		case e.Class.Access&classfile.AccSynthetic != 0:
			// A class the compiler made up (an enum switch map): there
			// is no source for it to lack.
		default:
			m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", File: classFile(e.Class), Line: line, Class: name, Message: "class has no source tree: only its class file is in the model, so its method bodies cannot take the source lane" + noLine(line)})
		}
	}
	sort.Slice(m.Diagnostics, func(i, j int) bool { return m.Diagnostics[i].String() < m.Diagnostics[j].String() })
	return m
}

// classFile names the source file a class file says it came from, by
// its package path: the only location a class with no tree has. There
// is no line to give.
func classFile(c *classfile.Class) string {
	if c.SourceFile == "" {
		return c.Name + ".class"
	}
	if i := strings.LastIndexByte(c.Name, '/'); i >= 0 {
		return c.Name[:i+1] + c.SourceFile
	}
	return c.SourceFile
}

// classLine is the first source line any method of a class file maps
// to: where a class with no tree can be found in its source file.
func classLine(c *classfile.Class) int {
	line := 0
	for _, m := range c.Methods {
		if m.Code != nil && m.Code.FirstLine > 0 && (line == 0 || m.Code.FirstLine < line) {
			line = m.Code.FirstLine
		}
	}
	return line
}

// methodLine is the first line a compiled method maps to, or 0. The
// class's line is not a substitute: it does not contain the method.
func methodLine(m *classfile.Member) int {
	if m.Code != nil {
		return m.Code.FirstLine
	}
	return 0
}

// noLine explains a diagnostic that carries no line.
func noLine(line int) string {
	if line > 0 {
		return ""
	}
	return " (the class file has no line numbers for it)"
}

// delegates reports whether a constructor's body starts with this(...).
func delegates(ctor *frontend.Node) bool {
	stmts := ctor.Child("body").Children("statements")
	if len(stmts) == 0 {
		return false
	}
	call := stmts[0].Child("expression")
	if call == nil || call.Kind != "METHOD_INVOCATION" {
		return false
	}
	sel := call.Child("methodSelect")
	return sel != nil && sel.Kind == "IDENTIFIER" && sel.Str("name") == "this"
}

// matchConstructors pairs each class-file constructor with its source
// tree. A compiled constructor may carry parameters the source does
// not write: the enum name and ordinal, the outer instance of an inner
// class, the captured variables of a local class. A pairing is made
// only when it is the single one that fits both ways; anything else is
// left unmatched for the caller to report.
func matchConstructors(c *classfile.Class, trees []*frontend.Node) map[*classfile.Member]*frontend.Node {
	out := map[*classfile.Member]*frontend.Node{}
	static, local, member := true, false, false
	for _, ic := range c.InnerClasses {
		if ic.Inner == c.Name {
			member = true
			static = ic.Access&classfile.AccStatic != 0
			local = ic.Outer == ""
		}
	}
	prefix := 0
	switch {
	case c.Access&classfile.AccEnum != 0:
		prefix = 2
	case member && !static && !local:
		prefix = 1
	}
	fits := func(md *classfile.Member, t *frontend.Node) bool {
		have, _ := classfile.SplitDescriptor(md.Descriptor)
		want, _ := classfile.SplitDescriptor(t.Sym.Desc)
		if !local {
			if len(have) != prefix+len(want) {
				return false
			}
			for i, w := range want {
				if have[prefix+i] != w {
					return false
				}
			}
			return true
		}
		// A local or anonymous class: an optional outer instance first,
		// captured variables last.
		for _, skip := range []int{0, 1} {
			if len(have) < skip+len(want) {
				continue
			}
			ok := true
			for i, w := range want {
				ok = ok && have[skip+i] == w
			}
			if ok {
				return true
			}
		}
		return false
	}
	var ctors []*classfile.Member
	for _, md := range c.Methods {
		if md.Name == "<init>" && md.Access&classfile.AccSynthetic == 0 {
			ctors = append(ctors, md)
		}
	}
	if local {
		// Every constructor of a local class carries the same extras:
		// an optional outer instance first and the same captured
		// variables last. Find the one (outer, captured) shape under
		// which each compiled constructor has exactly one tree.
		// An enum constant with a body is an anonymous class whose
		// constructor also carries the constant's name and ordinal.
		for skip := 0; skip <= 3; skip++ {
			for captured := 0; captured <= 64; captured++ {
				pairing := map[*classfile.Member]*frontend.Node{}
				used := map[*frontend.Node]bool{}
				ok := len(ctors) > 0
				for _, md := range ctors {
					have, _ := classfile.SplitDescriptor(md.Descriptor)
					var hit *frontend.Node
					n := 0
					for _, t := range trees {
						want, _ := classfile.SplitDescriptor(t.Sym.Desc)
						if len(have) != skip+len(want)+captured {
							continue
						}
						same := true
						for i, w := range want {
							same = same && have[skip+i] == w
						}
						if same {
							hit = t
							n++
						}
					}
					if n != 1 || used[hit] {
						ok = false
						break
					}
					used[hit] = true
					pairing[md] = hit
				}
				if ok {
					return pairing
				}
			}
		}
		return out
	}
	for _, md := range ctors {
		var cand []*frontend.Node
		for _, t := range trees {
			if fits(md, t) {
				cand = append(cand, t)
			}
		}
		if len(cand) != 1 {
			continue
		}
		// The tree must not fit another constructor as well.
		others := 0
		for _, other := range ctors {
			if other != md && fits(other, cand[0]) {
				others++
			}
		}
		if others == 0 {
			out[md] = cand[0]
		}
	}
	return out
}

func implicit(c *classfile.Class, m *classfile.Member) bool {
	if m.Access&(classfile.AccSynthetic|classfile.AccBridge) != 0 {
		return true
	}
	switch {
	case m.Name == "<clinit>":
		return true
	case c.Access&classfile.AccEnum != 0 && (m.Name == "values" || m.Name == "valueOf" || m.Name == "$values"):
		return true
	case c.Record:
		// What a record declares implicitly: the canonical
		// constructor, an accessor per component, and equals, hashCode
		// and toString. Any other method without a tree is a mismatch.
		switch m.Name + m.Descriptor {
		case "equals(Ljava/lang/Object;)Z", "hashCode()I", "toString()Ljava/lang/String;":
			return true
		}
		if m.Name == "<init>" {
			// Only the canonical constructor: one parameter per
			// component, in order.
			canonical := "("
			for _, f := range c.Fields {
				if f.Access&classfile.AccStatic == 0 {
					canonical += f.Descriptor
				}
			}
			return m.Descriptor == canonical+")V"
		}
		for _, f := range c.Fields {
			if f.Access&classfile.AccStatic == 0 && m.Name == f.Name && m.Descriptor == "()"+f.Descriptor {
				return true
			}
		}
	}
	return false
}

// Calls returns the calls the method's compiled body makes. It reads
// the class file, which every class has, so the answer has the same
// meaning with and without source: the calls of this method alone
// (lambda bodies and nested classes are their own methods), including
// the ones the compiler inserts (boxing, string conversion, iteration).
// What the source wrote is SourceCalls on the method's tree.
func (m *Method) Calls() []Call {
	return BytecodeCalls(m.Decl)
}

// SourceCalls lists the calls written in a tree, including those in
// lambdas and local classes nested in it.
func SourceCalls(tree *frontend.Node) []Call {
	var out []Call
	tree.Walk(func(n *frontend.Node) bool {
		var s *frontend.Symbol
		switch n.Kind {
		case "METHOD_INVOCATION":
			if sel := n.Child("methodSelect"); sel != nil {
				s = sel.Sym
			}
		case "NEW_CLASS", "MEMBER_REFERENCE":
			s = n.Sym
		}
		// An array constructor reference (int[]::new) names no method:
		// javac gives it a placeholder symbol and compiles an array
		// allocation.
		if s != nil && s.Name == "<init>" && s.Owner == "Array" {
			s = nil
		}
		if s != nil && (s.Kind == "METHOD" || s.Kind == "CONSTRUCTOR") {
			out = append(out, Call{Owner: s.Owner, Name: s.Name, Desc: s.Desc, Line: n.Line})
		}
		return true
	})
	return out
}

// BytecodeCalls lists the calls in a compiled method body.
func BytecodeCalls(m *classfile.Member) []Call {
	if m.Code == nil {
		return nil
	}
	var out []Call
	for i := range m.Code.Refs {
		r := &m.Code.Refs[i]
		if r.IsInvoke() && r.Dynamic == nil {
			out = append(out, Call{Owner: r.Member.Owner, Name: r.Member.Name, Desc: r.Member.Descriptor, Line: r.Line})
		}
	}
	return out
}

// CrossCheck compares, for every method that has both a source tree
// and bytecode, the calls written in the source with the calls in the
// compiled class (the method's own body plus the lambda bodies and
// nested classes javac split out of it). Every source call must appear
// in the bytecode. It returns the calls that do not.
func (m *Model) CrossCheck() (checked int, missing []string) {
	for _, name := range m.Names {
		c := m.Classes[name]
		if c.Tree == nil || strings.Contains(name, "$") {
			continue
		}
		// Bytecode calls of the top-level class and everything nested
		// in it, as a multiset keyed by name and descriptor.
		have := map[string]int{}
		accessors := map[string][]Call{}
		var pending []Call
		for other, oc := range m.Classes {
			if other != name && !strings.HasPrefix(other, name+"$") {
				continue
			}
			// Before nestmates (release 8 and earlier), javac routes a
			// call to a private member of another class in the nest
			// through a synthetic accessor: each call of the accessor
			// stands for one call of what it wraps.
			accessor := map[string][]Call{}
			for _, meth := range oc.Methods {
				d := meth.Decl
				if d.Access&classfile.AccSynthetic != 0 && d.Access&classfile.AccStatic != 0 && strings.HasPrefix(d.Name, "access$") {
					accessor[other+"."+d.Name+d.Descriptor] = BytecodeCalls(d)
				}
			}
			for k, v := range accessor {
				accessors[k] = v
			}
			for _, meth := range oc.Methods {
				d := meth.Decl
				if d.Access&classfile.AccSynthetic != 0 && d.Access&classfile.AccStatic != 0 && strings.HasPrefix(d.Name, "access$") {
					continue
				}
				for _, call := range BytecodeCalls(d) {
					pending = append(pending, call)
				}
			}
			// Method references compile to bootstrap arguments. Count
			// them per call site: javac shares one bootstrap entry
			// between identical references.
			for _, meth := range oc.Methods {
				if meth.Decl.Code == nil {
					continue
				}
				for i := range meth.Decl.Code.Refs {
					r := &meth.Decl.Code.Refs[i]
					if r.Dynamic == nil || r.Dynamic.Bootstrap >= len(oc.Decl.Bootstrap) {
						continue
					}
					for _, a := range oc.Decl.Bootstrap[r.Dynamic.Bootstrap].Args {
						if h, ok := a.(classfile.MethodHandle); ok {
							have[callKey(Call{Owner: h.Ref.Owner, Name: h.Ref.Name, Desc: h.Ref.Descriptor})]++
						}
					}
				}
			}
		}
		for _, call := range pending {
			if wrapped, ok := accessors[call.Owner+"."+call.Name+call.Desc]; ok {
				for _, w := range wrapped {
					have[callKey(w)]++
				}
				continue
			}
			have[callKey(call)]++
		}
		for _, call := range SourceCalls(c.Tree) {
			checked++
			k := callKey(call)
			if have[k] > 0 {
				have[k]--
				continue
			}
			missing = append(missing, fmt.Sprintf("%s:%d: %s.%s%s", c.File, call.Line, call.Owner, call.Name, call.Desc))
		}
	}
	sort.Strings(missing)
	return checked, missing
}

// callKey ignores the owner of a method (see Call.Key). A constructor
// is keyed by the class it constructs: its descriptor gains parameters
// when compiled, its owner does not change.
func callKey(c Call) string {
	if c.Name == "<init>" {
		return "<init> " + c.Owner
	}
	return c.Name + c.Desc
}
