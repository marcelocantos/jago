// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// Package model is the typed model of an application's own code. Its
// shape is the same whether a class came with source or not:
// declarations, annotations and descriptors always come from the class
// file; a method's body is javac's attributed tree when source exists
// and the bytecode's references when it does not. Both kinds of body
// answer the same question, which calls and fields a method uses.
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
		if strings.HasPrefix(skipped, appjar.OriginApp+": ") {
			m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", Message: "class file could not be read: " + strings.TrimPrefix(skipped, appjar.OriginApp+": ")})
		}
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
		line := 0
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
				if mem.Bool("static") {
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
					m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", File: c.File, Line: line, Class: name, Message: "method " + md.Name + md.Descriptor + " has no source tree, or its tree could not be matched to it unambiguously"})
				}
			}
			c.Methods = append(c.Methods, meth)
		}
		switch {
		case units == nil || c.Tree != nil:
		case strings.HasSuffix(name, "package-info") || name == "module-info":
			m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "note", Class: name, Message: "no tree is exported for " + name[strings.LastIndexByte(name, '/')+1:] + "; its annotations are in the class file"})
		default:
			m.Diagnostics = append(m.Diagnostics, Diagnostic{Severity: "error", Class: name, Message: "class has no source tree: only its class file is in the model, so its method bodies cannot take the source lane"})
		}
	}
	sort.Slice(m.Diagnostics, func(i, j int) bool { return m.Diagnostics[i].String() < m.Diagnostics[j].String() })
	return m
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
		if md.Name == "<init>" {
			ctors = append(ctors, md)
		}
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
			return true
		}
		for _, f := range c.Fields {
			if f.Access&classfile.AccStatic == 0 && m.Name == f.Name && m.Descriptor == "()"+f.Descriptor {
				return true
			}
		}
	}
	return false
}

// Calls returns the calls a method makes, from its source when the
// class has one (the method's tree and the initialisers the compiler
// folds into it) and from its bytecode otherwise.
func (m *Method) Calls() []Call {
	if m.Tree == nil && (m.Class.Tree == nil || m.Decl.Name != "<clinit>") {
		return BytecodeCalls(m.Decl)
	}
	var out []Call
	for _, init := range m.Inits {
		out = append(out, SourceCalls(init)...)
	}
	if m.Tree != nil {
		out = append(out, SourceCalls(m.Tree)...)
	}
	return out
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
		for other, oc := range m.Classes {
			if other != name && !strings.HasPrefix(other, name+"$") {
				continue
			}
			for _, meth := range oc.Methods {
				for _, call := range BytecodeCalls(meth.Decl) {
					have[callKey(call)]++
				}
				// Method references compile to bootstrap arguments.
				_ = meth
			}
			for _, bm := range oc.Decl.Bootstrap {
				for _, a := range bm.Args {
					if h, ok := a.(classfile.MethodHandle); ok {
						have[callKey(Call{Owner: h.Ref.Owner, Name: h.Ref.Name, Desc: h.Ref.Descriptor})]++
					}
				}
			}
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
