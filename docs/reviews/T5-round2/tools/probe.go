//go:build ignore

// Probe for the T5 round-2 review. Build constraints keep it out of
// ./... ; run it by naming the file:
//
//	GOWORK=off go run docs/reviews/T5-round2/tools/probe.go <classes-or-jar> <trees-dir|->
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/classfile"
	"github.com/marcelocantos/jago/internal/frontend"
	"github.com/marcelocantos/jago/internal/model"
)

func main() {
	app, err := appjar.Load(os.Args[1], nil)
	if err != nil {
		panic(err)
	}
	var units []*frontend.Unit
	if os.Args[2] != "-" {
		units, err = frontend.Load(os.Args[2])
		if err != nil {
			panic(err)
		}
	}
	m := model.Build(app, units)
	fmt.Printf("ERRORS %d DIAGS %d\n", m.Errors(), len(m.Diagnostics))
	for _, d := range m.Diagnostics {
		fmt.Printf("DIAG sev=%s file=%q line=%d class=%q msg=%s\n", d.Severity, d.File, d.Line, d.Class, d.Message)
	}
	checked, missing := m.CrossCheck()
	fmt.Printf("CROSS checked=%d missing=%d\n", checked, len(missing))
	for _, s := range missing {
		fmt.Printf("CROSSMISS %s\n", s)
	}
	codeErrs := 0
	for _, name := range app.AppClasses() {
		e := app.Classes[name]
		if e.Class == nil {
			continue
		}
		for _, md := range e.Class.Methods {
			if md.Code != nil && md.Code.Err != nil {
				codeErrs++
				fmt.Printf("CODEERR %s %s%s %s\n", name, md.Name, md.Descriptor, md.Code.Err)
			}
		}
	}
	fmt.Printf("CODEERRS %d\n", codeErrs)
	if units == nil {
		for _, name := range m.Names {
			c := m.Classes[name]
			for _, meth := range c.Methods {
				fmt.Printf("METH %s %s %s\n", name, meth.Decl.Name, meth.Decl.Descriptor)
				for _, call := range meth.Calls() {
					fmt.Printf("  CALL %s %s %s\n", call.Owner, call.Name, call.Desc)
				}
			}
		}
		return
	}
	annoWalk, annoFull := 0, 0
	for _, u := range units {
		u.Tree.Walk(func(n *frontend.Node) bool {
			if n.Kind == "TYPE_ANNOTATION" {
				annoWalk++
			}
			return true
		})
		walkAll(u.Tree, func(n *frontend.Node) {
			if n.Kind == "TYPE_ANNOTATION" {
				annoFull++
			}
		})
		reportAnys(u.Class, u.Tree)
	}
	fmt.Printf("TYPE_ANNOTATION walk=%d full=%d\n", annoWalk, annoFull)
	for _, name := range m.Names {
		c := m.Classes[name]
		for _, meth := range c.Methods {
			treeLine := 0
			if meth.Tree != nil {
				treeLine = meth.Tree.Line
			}
			fmt.Printf("METH %s %s %s tree=%d impl=%v inits=%d\n", name, meth.Decl.Name, meth.Decl.Descriptor, treeLine, meth.Implicit, len(meth.Inits))
			for _, init := range meth.Inits {
				fmt.Printf("  INIT %s line=%d isStatic=%v boolStatic=%v\n", init.Kind, init.Line, prop(init, "isStatic"), init.Bool("static"))
			}
			for _, call := range meth.Calls() {
				fmt.Printf("  CALL %s %s %s\n", call.Owner, call.Name, call.Desc)
			}
			for _, tag := range tags(meth) {
				fmt.Printf("  TAG %s\n", tag)
			}
			if meth.Decl.Name == "<init>" && meth.Tree != nil && meth.Tree.Sym != nil {
				fmt.Printf("  SRC %s tp=%s va=%v\n", meth.Tree.Sym.Desc, strings.Join(meth.Tree.Sym.TypeParams, ","), meth.Tree.Sym.Varargs)
			}
		}
		for _, f := range c.Fields {
			if f.Tree == nil || f.Tree.Sym == nil || len(f.Tree.Sym.Const) == 0 {
				continue
			}
			v, err := f.Tree.Sym.Constant()
			fmt.Printf("CONST %s %s go=%T val=%#v err=%v raw=%s\n", name, f.Decl.Name, v, v, err, string(f.Tree.Sym.Const))
		}
	}
	_ = classfile.AccStatic
}

func prop(n *frontend.Node, name string) any {
	if n == nil {
		return nil
	}
	return n.Props[name]
}

func tags(m *model.Method) []string {
	var out []string
	see := func(n *frontend.Node) {
		if n.Kind != "METHOD_INVOCATION" {
			return
		}
		sel := n.Child("methodSelect")
		if sel == nil || sel.Sym == nil || sel.Sym.Name != "tick" {
			return
		}
		for _, a := range n.Children("arguments") {
			if a.Kind == "STRING_LITERAL" {
				out = append(out, a.Str("value"))
			}
		}
	}
	for _, init := range m.Inits {
		walkAll(init, see)
	}
	if m.Tree != nil {
		walkAll(m.Tree, see)
	}
	return out
}

func walkAll(n *frontend.Node, f func(*frontend.Node)) {
	if n == nil {
		return
	}
	f(n)
	for _, v := range n.Props {
		switch x := v.(type) {
		case *frontend.Node:
			walkAll(x, f)
		case []*frontend.Node:
			for _, c := range x {
				walkAll(c, f)
			}
		case []any:
			walkAny(x, f)
		}
	}
}

func walkAny(xs []any, f func(*frontend.Node)) {
	for _, x := range xs {
		switch v := x.(type) {
		case *frontend.Node:
			walkAll(v, f)
		case []any:
			walkAny(v, f)
		case []*frontend.Node:
			for _, c := range v {
				walkAll(c, f)
			}
		}
	}
}

func reportAnys(class string, n *frontend.Node) {
	var rec func(*frontend.Node)
	rec = func(n *frontend.Node) {
		if n == nil {
			return
		}
		for k, v := range n.Props {
			xs, ok := v.([]any)
			if !ok {
				continue
			}
			fmt.Printf("ANY %s %s L%d prop=%s any=%d children=%d\n", class, n.Kind, n.Line, k, len(xs), len(n.Children(k)))
		}
		for _, v := range n.Props {
			switch x := v.(type) {
			case *frontend.Node:
				rec(x)
			case []*frontend.Node:
				for _, c := range x {
					rec(c)
				}
			case []any:
				walkAnyNodes(x, rec)
			}
		}
	}
	rec(n)
}

func walkAnyNodes(xs []any, rec func(*frontend.Node)) {
	for _, x := range xs {
		switch v := x.(type) {
		case *frontend.Node:
			rec(v)
		case []any:
			walkAnyNodes(v, rec)
		}
	}
}
