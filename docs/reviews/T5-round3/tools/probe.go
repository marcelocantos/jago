//go:build ignore

// Probe for the T5 round-3 review. Run by naming the file:
//
//	GOWORK=off go run docs/reviews/T5-round3/tools/probe.go <classes-or-jar> <trees-dir|->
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
	fmt.Printf("ERRORS %d DIAGS %d CLASSES %d\n", m.Errors(), len(m.Diagnostics), len(m.Names))
	fmt.Printf("SKIPPED %d DUPS %d MODULE %v\n", len(app.Skipped), len(app.Duplicates), app.ModuleInfo)
	for _, s := range app.Skipped {
		fmt.Printf("SKIP %s\n", s)
	}
	for _, s := range app.Duplicates {
		fmt.Printf("DUP %s\n", s)
	}
	for _, d := range m.Diagnostics {
		fmt.Printf("DIAG sev=%s file=%q line=%d class=%q msg=%s\n", d.Severity, d.File, d.Line, d.Class, d.Message)
	}
	checked, missing := m.CrossCheck()
	fmt.Printf("CROSS checked=%d missing=%d\n", checked, len(missing))
	for _, s := range missing {
		fmt.Printf("CROSSMISS %s\n", s)
	}
	if units != nil {
		annoWalk, annoFull := 0, 0
		for _, u := range units {
			u.Tree.Walk(func(n *frontend.Node) bool {
				if n.Kind == "TYPE_ANNOTATION" {
					annoWalk++
				}
				if n.Captured {
					fmt.Printf("CAP %s L%d %s\n", u.Class, n.Line, n.Type)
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
	}
	for _, name := range m.Names {
		c := m.Classes[name]
		fmt.Printf("CLASS %s file=%q tree=%v srcfile=%q\n", name, c.File, c.Tree != nil, c.Decl.SourceFile)
		for _, meth := range c.Methods {
			treeLine := 0
			srcDesc := ""
			if meth.Tree != nil {
				treeLine = meth.Tree.Line
				if meth.Tree.Sym != nil {
					srcDesc = meth.Tree.Sym.Desc
				}
			}
			fmt.Printf("METH %s %s %s tree=%d impl=%v inits=%d acc=0x%04x src=%s\n",
				name, meth.Decl.Name, meth.Decl.Descriptor, treeLine, meth.Implicit, len(meth.Inits), meth.Decl.Access, srcDesc)
			for _, init := range meth.Inits {
				fmt.Printf("  INIT %s line=%d isStatic=%v\n", init.Kind, init.Line, init.Bool("isStatic"))
			}
			for _, call := range meth.Calls() {
				fmt.Printf("  CALL %s %s %s\n", call.Owner, call.Name, call.Desc)
			}
			if meth.Tree != nil {
				for _, call := range model.SourceCalls(meth.Tree) {
					fmt.Printf("  SRCALL %s %s %s L%d\n", call.Owner, call.Name, call.Desc, call.Line)
				}
			}
			for _, init := range meth.Inits {
				for _, call := range model.SourceCalls(init) {
					fmt.Printf("  INITCALL %s %s %s L%d\n", call.Owner, call.Name, call.Desc, call.Line)
				}
			}
			if meth.Decl.Code != nil && meth.Decl.Code.Err != nil {
				fmt.Printf("  CODEERR %s\n", meth.Decl.Code.Err)
			}
		}
	}
	_ = classfile.AccStatic
	_ = strings.TrimSpace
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
