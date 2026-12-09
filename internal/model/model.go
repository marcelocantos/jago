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

// Diagnostic is one counted problem.
type Diagnostic struct {
	File    string `json:"file,omitempty"`
	Line    int    `json:"line,omitempty"`
	Class   string `json:"class,omitempty"`
	Message string `json:"message"`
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
	// lambda bodies, bridges, enum values/valueOf, record members,
	// static initialisers assembled from field initialisers.
	Implicit bool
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
	for _, name := range app.AppClasses() {
		e := app.Classes[name]
		c := &Class{Name: name, Decl: e.Class, Tree: trees[name], File: files[name]}
		m.Classes[name] = c
		m.Names = append(m.Names, name)
		byKey := map[string]*frontend.Node{}
		var ctors []*frontend.Node
		fieldTrees := map[string]*frontend.Node{}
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
				}
			}
		}
		for _, f := range e.Class.Fields {
			c.Fields = append(c.Fields, &Field{Class: c, Decl: f, Tree: fieldTrees[f.Name]})
		}
		for _, md := range e.Class.Methods {
			meth := &Method{Class: c, Decl: md, Tree: byKey[md.Name+md.Descriptor]}
			if meth.Tree == nil && md.Name == "<init>" {
				// Inner-class and enum constructors carry extra leading
				// parameters in the class file.
				for _, t := range ctors {
					inner := strings.TrimSuffix(strings.TrimPrefix(t.Sym.Desc, "("), ")V")
					if strings.HasSuffix(md.Descriptor, inner+")V") {
						meth.Tree = t
						break
					}
				}
			}
			if meth.Tree == nil {
				meth.Implicit = implicit(e.Class, md)
				if c.Tree != nil && !meth.Implicit {
					m.Diagnostics = append(m.Diagnostics, Diagnostic{File: c.File, Class: name, Message: "method " + md.Name + md.Descriptor + " has no source tree"})
				}
			}
			c.Methods = append(c.Methods, meth)
		}
		if c.Tree == nil && units != nil && !strings.Contains(name, "$") && !strings.HasSuffix(name, "package-info") {
			m.Diagnostics = append(m.Diagnostics, Diagnostic{Class: name, Message: "class has no source tree; using its class file"})
		}
	}
	sort.Slice(m.Diagnostics, func(i, j int) bool { return m.Diagnostics[i].String() < m.Diagnostics[j].String() })
	return m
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
		// Accessors and the canonical members a record declares
		// implicitly.
		return true
	}
	return false
}

// Calls returns the calls a method makes, from its source tree when it
// has one and from its bytecode otherwise.
func (m *Method) Calls() []Call {
	if m.Tree != nil {
		return SourceCalls(m.Tree)
	}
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
						have[callKey(Call{Name: h.Ref.Name, Desc: h.Ref.Descriptor})]++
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

// callKey ignores the owner (see Call.Key) and, for constructors, the
// descriptor: inner-class constructors gain parameters when compiled.
func callKey(c Call) string {
	if c.Name == "<init>" {
		return "<init>"
	}
	return c.Name + c.Desc
}
