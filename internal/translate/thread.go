// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package translate

import (
	"go/ast"
	"go/format"
	"go/parser"
	"go/scanner"
	"go/token"
	"sort"
	"strconv"
	"strings"

	"github.com/marcelocantos/jago/internal/frontend"
)

// bodyUse is what a method body does that bears on the thread token.
type bodyUse struct {
	modelThread bool          // calls a pack member marked thread: true
	callees     []*methodInfo // application methods and constructors it calls
	creates     []*classInfo  // local classes it instantiates
}

// scanUse walks trees (a method body, initialisers) without entering
// nested class bodies.
func (tr *translator) scanUse(roots ...*frontend.Node) *bodyUse {
	u := &bodyUse{}
	visit := func(s *frontend.Symbol) {
		if s == nil || (s.Kind != "METHOD" && s.Kind != "CONSTRUCTOR") {
			return
		}
		if owner := tr.classes[s.Owner]; owner != nil {
			if m := tr.findMethod(owner, s.Name, s.Desc); m != nil {
				u.callees = append(u.callees, m)
			}
			if s.Name == "<init>" && owner.isLocal {
				u.creates = append(u.creates, owner)
			}
			return
		}
		if mm, _, ok := tr.lookupMember(s.Owner, s.Name, s.Desc); ok {
			if mm.Thread {
				u.modelThread = true
			}
		} else if mm, _, _, ok := tr.lookupCovariant(s.Owner, s.Name, s.Desc); ok && mm.Thread {
			u.modelThread = true
		}
	}
	for _, r := range roots {
		if r == nil {
			continue
		}
		r.Walk(func(n *frontend.Node) bool {
			if classKind(n) && n != r {
				return false
			}
			switch n.Kind {
			case "METHOD_INVOCATION":
				s := n.Sym
				if s == nil {
					if sel := n.Child("methodSelect"); sel != nil {
						s = sel.Sym
					}
				}
				visit(s)
			case "NEW_CLASS", "MEMBER_REFERENCE":
				visit(n.Sym)
			case "DECONSTRUCTION_PATTERN":
				// A record pattern calls the accessors of the record.
				if c := tr.classes[parseType(n.Type).name]; c != nil && c.isRecord {
					for _, fi := range c.components() {
						if acc := tr.accessorOf(c, fi); acc != nil {
							u.callees = append(u.callees, acc)
						}
					}
				}
			case "SYNCHRONIZED":
				// Entering a monitor is by thread identity.
				u.modelThread = true
			case "LAMBDA_EXPRESSION":
				// A lambda for an application functional interface is a
				// call site of that interface's method as far as the
				// token goes: its body runs with the caller's token
				// unless the method itself takes one.
			}
			return true
		})
	}
	return u
}

// threads computes which methods take the thread token: the least
// set such that a method takes it when its body reaches a pack member
// marked thread: true, with every implementation of a virtual method
// agreeing. A local class captures the token instead of changing the
// signatures of the methods it overrides.
func (tr *translator) threads() {
	// Captures: a local class also needs the locals its local
	// superclass and the local classes it creates capture.
	for changed := true; changed; {
		changed = false
		for _, name := range tr.order {
			c := tr.classes[name]
			if !c.isLocal {
				continue
			}
			add := func(from *classInfo) {
				if from == nil || !from.isLocal || from == c {
					return
				}
				for _, cp := range from.captures {
					has := false
					for _, own := range c.captures {
						if own.id == cp.id {
							has = true
						}
					}
					// Only a variable declared outside c is captured.
					if !has && !declaresLocal(c.tree, cp.id) {
						c.captures = append(c.captures, &capture{id: cp.id, name: cp.name, typ: cp.typ})
						changed = true
					}
				}
			}
			add(c.super)
			for _, m := range c.methods {
				if m.tree != nil {
					for _, k := range tr.scanUse(m.tree).creates {
						add(k)
					}
				}
			}
			for _, in := range append(append([]*frontend.Node{}, c.inits...), c.statics...) {
				for _, k := range tr.scanUse(in).creates {
					add(k)
				}
			}
		}
	}
	for _, name := range tr.order {
		c := tr.classes[name]
		used := map[string]bool{}
		for _, cp := range c.captures {
			cp.goNm = "cap_" + memberIdent(cp.name)
			for i := 2; used[cp.goNm]; i++ {
				cp.goNm = "cap_" + memberIdent(cp.name) + "_" + strconv.Itoa(i)
			}
			used[cp.goNm] = true
		}
	}

	uses := map[*methodInfo]*bodyUse{}
	var methods []*methodInfo
	for _, name := range tr.order {
		c := tr.classes[name]
		if !tr.converted(name) {
			continue
		}
		for _, m := range c.methods {
			if m.tree == nil {
				if m.bridge {
					uses[m] = &bodyUse{callees: []*methodInfo{m.target}}
					methods = append(methods, m)
				}
				continue
			}
			roots := []*frontend.Node{m.tree.Child("body")}
			if m.isCtor {
				if _, call, _ := ctorParts(m.tree.Child("body")); call == nil || call.Child("methodSelect").Str("name") != "this" {
					roots = append(roots, c.inits...)
				}
			}
			uses[m] = tr.scanUse(roots...)
			if flagsOf(m.tree)["synchronized"] {
				uses[m].modelThread = true
			}
			methods = append(methods, m)
		}
	}
	for key := range tr.advised {
		i := strings.IndexByte(key, '.')
		j := strings.IndexByte(key, '(')
		if i < 0 || j < i {
			continue
		}
		c := tr.classes[key[:i]]
		if c == nil {
			continue
		}
		if m := tr.findMethod(c, key[i+1:j], key[j:]); m != nil && m.slot != nil {
			m.slot.advised = true
			m.slot.thread = true
		}
	}
	// A method the runtime calls with the token (it implements a pack
	// member marked thread: true) takes it whatever its body does.
	for _, name := range tr.order {
		for _, m := range tr.classes[name].methods {
			if m.forwardTh && m.slot != nil {
				m.slot.thread = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, m := range methods {
			u := uses[m]
			need := u.modelThread
			for _, k := range u.callees {
				if k.thread() || (k.isCtor && k.class.capTh) {
					need = true
				}
			}
			for _, k := range u.creates {
				if k.capTh {
					need = true
				}
			}
			if !need {
				continue
			}
			if !m.bodyTh {
				m.bodyTh = true
				changed = true
			}
			switch {
			case m.class.isLocal && (m.slot == nil || !m.slot.thread):
				if !m.class.capTh {
					m.class.capTh = true
					changed = true
				}
			case m.slot != nil && !m.slot.thread:
				m.slot.thread = true
				changed = true
			}
		}
	}
}

func declaresLocal(class *frontend.Node, id int) bool {
	found := false
	class.Walk(func(n *frontend.Node) bool {
		if n.Kind == "VARIABLE" && n.Sym != nil && isLocalSym(n.Sym) && n.Sym.ID == id {
			found = true
		}
		return !found
	})
	return found
}

// stdImports are the standard-library packages generated code may
// name.
var stdImports = map[string]string{"math": "math", "strconv": "strconv"}

// chunkMark begins a chunk of a file's body: the Go of one Java method
// (key "owner.name+descriptor") or of the declarations of one class
// ("class owner"). finishFile splits on these to parse each chunk on its
// own, and the type check maps a Go line back to the Java method.
const chunkMark = "//jago:chunk "

func chunk(key string) string { return chunkMark + key + "\n" }

// badChunk is a failure of the generated Go, located in a chunk.
type badChunk struct {
	key    string // a method key, or "class owner"
	kind   string // "parse" or "type-check"
	msg    string
	goFile string
	goLine int
}

// splitChunks cuts a body at its chunk marks. Text before the first
// mark has the key "".
func splitChunks(body string) (keys, texts []string) {
	cur := ""
	var sb strings.Builder
	flush := func() {
		if sb.Len() > 0 || cur != "" {
			keys = append(keys, cur)
			texts = append(texts, sb.String())
		}
		sb.Reset()
	}
	for _, line := range strings.SplitAfter(body, "\n") {
		if strings.HasPrefix(line, chunkMark) {
			flush()
			cur = strings.TrimSpace(strings.TrimPrefix(line, chunkMark))
			continue
		}
		sb.WriteString(line)
	}
	flush()
	return keys, texts
}

// finishFile assembles one generated file: header, package clause,
// the imports the code uses, and the declarations, formatted. Each
// chunk of the body is parsed on its own; one that does not parse is
// recorded in tr.bad and the file is still assembled. It returns the
// file and the same file with its chunk marks, which the type check
// reads.
func (tr *translator) finishFile(top *classInfo, body string) (src, marked []byte) {
	header := "// Code generated by jago from " + top.javaPath() + "; DO NOT EDIT.\n\npackage " + tr.pkg + "\n\n"
	fset := token.NewFileSet()
	keys, texts := splitChunks(body)
	parsed := true
	for i, t := range texts {
		if _, err := parser.ParseFile(token.NewFileSet(), top.fileName(), "package p\n"+t, parser.SkipObjectResolution); err != nil {
			parsed = false
			tr.bad = append(tr.bad, badChunk{key: keys[i], kind: "parse", msg: parseMessage(err), goFile: top.fileName()})
		}
	}
	plain := strings.Join(texts, "")
	file, err := parser.ParseFile(fset, top.fileName(), header+plain, parser.SkipObjectResolution)
	if err != nil {
		if parsed {
			// Chunks parse alone but not together: nothing to isolate.
			tr.bad = append(tr.bad, badChunk{key: "class " + top.name, kind: "parse", msg: parseMessage(err), goFile: top.fileName()})
		}
		return []byte(header + plain), []byte(header + body)
	}
	used := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				if _, known := tr.imports[id.Name]; known {
					used[id.Name] = true
				} else if _, std := stdImports[id.Name]; std {
					used[id.Name] = true
				}
			}
		}
		return true
	})
	var quals []string
	for q := range used {
		quals = append(quals, q)
	}
	sort.Strings(quals)
	var imports strings.Builder
	if len(quals) > 0 {
		imports.WriteString("import (\n")
		for _, q := range quals {
			if p, std := stdImports[q]; std {
				imports.WriteString("\t\"" + p + "\"\n")
				continue
			}
			path := tr.args.Module + "/" + tr.imports[q]
			if path[strings.LastIndexByte(path, '/')+1:] == q {
				imports.WriteString("\t\"" + path + "\"\n")
			} else {
				imports.WriteString("\t" + q + " \"" + path + "\"\n")
			}
		}
		imports.WriteString(")\n\n")
	}
	src = []byte(header + imports.String() + plain)
	marked = []byte(header + imports.String() + body)
	if out, err := format.Source(src); err == nil {
		src = out
	} else {
		tr.bad = append(tr.bad, badChunk{key: "class " + top.name, kind: "parse", msg: err.Error(), goFile: top.fileName()})
	}
	return src, marked
}

// parseMessage is the first error of a parse failure, without the
// position (which is in a chunk, not in the file anyone reads).
func parseMessage(err error) string {
	if list, ok := err.(scanner.ErrorList); ok && len(list) > 0 {
		return list[0].Msg
	}
	return err.Error()
}

// checkTypes type-checks the emitted package and records each error
// in tr.bad against the chunk whose Go holds it.
func (tr *translator) checkTypes(marked map[string][]byte) {
	errs, ok := tr.typeCheck(marked)
	if !ok {
		return
	}
	// Chunk of each line of each file.
	lines := map[string][]string{}
	for name, src := range marked {
		cur := ""
		var per []string
		for _, line := range strings.Split(string(src), "\n") {
			if strings.HasPrefix(line, chunkMark) {
				cur = strings.TrimSpace(strings.TrimPrefix(line, chunkMark))
			}
			per = append(per, cur)
		}
		lines[name] = per
	}
	seen := map[string]bool{}
	for _, e := range errs {
		key := ""
		if per := lines[e.file]; e.line >= 1 && e.line <= len(per) {
			key = per[e.line-1]
		}
		if key == "" {
			key = "class " + tr.classOfFile(e.file)
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		tr.bad = append(tr.bad, badChunk{key: key, kind: "type-check", msg: e.msg, goFile: e.file, goLine: e.line})
	}
}

// classOfFile is the top-level class a generated file holds.
func (tr *translator) classOfFile(file string) string {
	best := ""
	for _, name := range tr.order {
		c := tr.classes[name]
		if tr.emit[name] && c.top() == c && c.fileName() == file && (best == "" || name < best) {
			best = name
		}
	}
	return best
}
